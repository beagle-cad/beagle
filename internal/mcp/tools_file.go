package mcp

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"beagle/internal/editor"
)

var kinds = map[string]editor.DrawingKind{".sch": editor.Schematic, ".brd": editor.Board, ".lbr": editor.Library}

// --- open -----------------------------------------------------------------------

type openArgs struct {
	Path   string `json:"path"`
	Create bool   `json:"create"`
}

var openTool = def("open", "Open a drawing",
	"Opens a schematic (.sch), board (.brd) or library (.lbr). A schematic opens with its board of the same name "+
		"(and the reverse); both stay open and are kept consistent by forward and back annotation. "+
		"With create: true a missing file starts a new, empty drawing; nothing is written until save. "+
		"Returns the drawing's summary.",
	false,
	map[string]any{
		"path":   str("The file (.sch, .brd or .lbr), absolute or relative to the working directory."),
		"create": boolean("Start a new drawing when the file does not exist (default false)."),
	}, []string{"path"},
	func(s *Server, a *openArgs) (any, error) {
		p, err := s.resolve(a.Path)
		if err != nil {
			return nil, err
		}
		kind, ok := kinds[strings.ToLower(filepath.Ext(p))]
		if !ok {
			return nil, &toolError{msg: "not a schematic, board or library: " + p, hint: "use a .sch, .brd or .lbr file"}
		}
		if d := s.docs[docKey(p)]; d != nil {
			return s.openResult(d), nil
		}
		var e *editor.Editor
		if _, serr := os.Stat(p); serr == nil {
			e, err = editor.OpenProject(p)
			if err != nil {
				return nil, err
			}
		} else {
			if !a.Create {
				return nil, &toolError{msg: "no such file: " + p, hint: "pass create: true to start a new drawing"}
			}
			// A board beside a schematic of its name is that schematic's
			// board: made from it, not from nothing.
			if kind == editor.Board {
				sch := strings.TrimSuffix(p, filepath.Ext(p)) + ".sch"
				_, onDisk := os.Stat(sch)
				if s.docs[docKey(sch)] != nil || onDisk == nil {
					return nil, &toolError{msg: "a schematic of this name exists: " + sch,
						hint: "make its board with create_board (open the schematic first), or choose another name for a board without a schematic"}
				}
			}
			e, err = editor.New(editor.NewDrawing(kind), p)
			if err != nil {
				return nil, err
			}
		}
		s.adopt(e)
		return s.openResult(s.docs[docKey(p)]), nil
	})

func (s *Server) openResult(d *doc) map[string]any {
	r := map[string]any{"summary": d.ed.Summary()}
	if d.ed.Pair != nil {
		r["partner"] = d.ed.Pair.Path
		r["linked"] = true
	} else if d.ed.Unlinked != nil {
		r["partner"] = d.ed.Unlinked.Path
		r["linked"] = false
		r["consistency"] = editor.Consistency(d.ed, d.ed.Unlinked)
	}
	return r
}

// --- save -----------------------------------------------------------------------

type saveArgs struct {
	Path      string `json:"path"`
	As        string `json:"as"`
	Overwrite bool   `json:"overwrite"`
}

var saveTool = def("save", "Save a drawing",
	"Writes a drawing to its file. A schematic and the board linked to it are always saved together, as in "+
		"Eagle; with as, both take the new name (x.sch and x.brd). The result lists what was written and other "+
		"open drawings that still have unsaved changes.",
	false,
	map[string]any{
		"path":      str("An open drawing."),
		"as":        str("Save under this file instead (the drawing, and its linked partner, then have that name)."),
		"overwrite": boolean("With as: replace files that exist under the new name (default false)."),
	}, []string{"path"},
	func(s *Server, a *saveArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		target := d.ed.Path
		if a.As != "" {
			if target, err = s.resolve(a.As); err != nil {
				return nil, err
			}
			if !strings.EqualFold(filepath.Ext(target), filepath.Ext(d.path)) {
				return nil, &toolError{msg: "as must keep the extension " + filepath.Ext(d.path)}
			}
		}
		if p := s.partner(d); p != nil && d.ed.Pair != nil {
			if err := s.busy(p); err != nil {
				return nil, err
			}
		}
		// What will be written: the drawing and, linked, its partner under
		// the same name.
		writes := []string{target}
		own := map[string]bool{docKey(d.ed.Path): true}
		if p := d.ed.Pair; p != nil {
			own[docKey(p.Path)] = true
			writes = append(writes, strings.TrimSuffix(target, filepath.Ext(target))+filepath.Ext(p.Path))
		}
		for _, w := range writes {
			if own[docKey(w)] {
				continue
			}
			if s.docs[docKey(w)] != nil {
				return nil, &toolError{msg: "another open drawing has this name: " + w, hint: "close it first, or choose another name"}
			}
			if _, err := os.Stat(w); err == nil && !a.Overwrite {
				return nil, &toolError{msg: "the file exists: " + w, hint: "pass overwrite: true to replace it, or choose another name"}
			}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		if err := d.ed.Save(target); err != nil {
			s.rekey()
			return nil, err
		}
		s.rekey()
		d.ui.take()
		if d.ed.Kind == editor.Library {
			s.useLibrary(d.path)
		}
		saved := []string{d.path}
		if p := d.ed.Pair; p != nil {
			saved = append(saved, p.Path)
		}
		var unsaved []string
		for _, o := range s.docs {
			if o.ed.Dirty() {
				unsaved = append(unsaved, o.path)
			}
		}
		sort.Strings(unsaved)
		return map[string]any{"saved": saved, "unsaved": nonNil(unsaved)}, nil
	})

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// --- close ----------------------------------------------------------------------

type closeArgs struct {
	Path    string `json:"path"`
	Discard bool   `json:"discard"`
}

var closeTool = def("close", "Close a drawing",
	"Closes a drawing and its schematic or board partner. Fails when either has unsaved changes, "+
		"unless discard is true. A running autorouter job on the board is cancelled.",
	false,
	map[string]any{
		"path":    str("An open drawing."),
		"discard": boolean("Close even with unsaved changes, losing them (default false)."),
	}, []string{"path"},
	func(s *Server, a *closeArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		group := []*doc{d}
		if p := s.partner(d); p != nil {
			group = append(group, p)
		}
		if !a.Discard {
			for _, g := range group {
				if g.ed.Dirty() {
					return nil, &toolError{msg: "unsaved changes in " + g.path + "; save first or pass discard: true"}
				}
			}
		}
		var closed []string
		for _, g := range group {
			if g.job != nil {
				g.job.Cancel()
				g.job = nil
			}
			editor.Unlock(g.path)
			delete(s.docs, docKey(g.path))
			closed = append(closed, g.path)
		}
		return map[string]any{"closed": closed}, nil
	})
