package editor

import (
	"fmt"
	"sort"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// File > Save Selection as Design Block: the group of the editor (and of
// its board or schematic) becomes a design block. In a schematic the
// selection must stand on its own: all gates of each part, whole net
// segments.

// SelectionProblems lists why a schematic's group can't be a design block
// of its own, as Eagle's Error says it ("Not all instances of U7 are
// included in the selection.", "A net segment of +5V is only partially
// included in the selection."); none for a board.
func (e *Editor) SelectionProblems() []string {
	if e.Kind != Schematic {
		return nil
	}
	in := map[any]bool{}
	for _, g := range e.Group {
		in[g.Obj] = true
	}
	var out []string
	// Parts: every placed instance, on any sheet.
	have := map[string]int{}
	for _, g := range e.Group {
		if i, ok := g.Obj.(*eagle.Instance); ok {
			have[i.Part]++
		}
	}
	all := map[string]int{}
	if s := e.File.Drawing.Schematic; s != nil && s.Sheets != nil {
		for _, sh := range s.Sheets.Sheets {
			if sh.Instances != nil {
				for _, i := range sh.Instances.Instances {
					all[i.Part]++
				}
			}
		}
	}
	var parts []string
	for p, n := range have {
		if n < all[p] {
			parts = append(parts, p)
		}
	}
	sort.Slice(parts, func(i, j int) bool { return natLessName(parts[i], parts[j]) })
	for _, p := range parts {
		out = append(out, fmt.Sprintf("Not all instances of %s are included in the selection.", p))
	}
	// Net segments: all of their drawn objects or none.
	if sh := e.sheet(); sh != nil && sh.Nets != nil {
		for _, n := range sh.Nets.Nets {
			partial := false
			for _, s := range n.Segments {
				some, every := false, true
				for _, it := range s.Items {
					if _, ok := it.(*eagle.Pinref); ok {
						continue
					}
					if in[it] {
						some = true
					} else {
						every = false
					}
				}
				partial = partial || some && !every
			}
			if partial {
				out = append(out, fmt.Sprintf("A net segment of %s is only partially included in the selection.", n.Name))
			}
		}
	}
	return out
}

// SelectionError is Eagle's Error text for SelectionProblems.
func SelectionError(problems []string) string {
	return "The selection doesn't form an independent Design Block!\n\n" + strings.Join(problems, "\n") +
		"\n\nAdd or remove objects from selection or restart!"
}

func natLessName(a, b string) bool {
	pa, na, oka := splitNumber(a)
	pb, nb, okb := splitNumber(b)
	if oka && okb && pa == pb {
		return na < nb
	}
	return a < b
}

// GroupCounterparts selects in the board or schematic of a pair what
// belongs to this editor's group: the elements of grouped parts and the
// routing of grouped nets (from a schematic), the instances of grouped
// elements' parts and the segments of grouped signals' nets on the
// current sheet (from a board). The user can add to it before finishing.
func (e *Editor) GroupCounterparts() {
	p := e.Pair
	if p == nil {
		return
	}
	names, nets := map[string]bool{}, map[string]bool{}
	for _, g := range e.Group {
		switch o := g.Obj.(type) {
		case *eagle.Instance:
			names[o.Part] = true
		case *eagle.Element:
			names[o.Name] = true
		}
		switch o := g.Owner.(type) {
		case *eagle.Net:
			nets[o.Name] = true
		case *eagle.Signal:
			nets[o.Name] = true
		}
	}
	var group []groupItem
	add := func(r Ref) { group = append(group, groupItem{Ref: r, end0: true, end1: true}) }
	p.eachObject(func(r Ref) {
		switch o := r.Obj.(type) {
		case *eagle.Element:
			if names[o.Name] {
				add(r)
			}
			return
		case *eagle.Instance:
			if names[o.Part] {
				add(r)
			}
			return
		case *eagle.Contactref, *eagle.Pinref:
			return
		}
		switch o := r.Owner.(type) {
		case *eagle.Signal:
			if nets[o.Name] {
				add(r)
			}
		case *eagle.Net:
			if nets[o.Name] {
				add(r)
			}
		}
	})
	p.Group = group
	p.rev++
}

// SelectionBlock is the design block of the groups of this editor and its
// pair: each group copied into an emptied copy of its drawing, where it
// keeps its place.
func (e *Editor) SelectionBlock() (*eagle.DesignBlock, error) {
	b := &eagle.DesignBlock{Version: e.File.Version}
	for _, x := range []*Editor{e.schematicEditor(), e.boardEditor()} {
		if x == nil || len(x.Group) == 0 {
			continue
		}
		d, err := x.groupDrawing()
		if err != nil {
			return nil, err
		}
		b.Drawings = append(b.Drawings, d)
	}
	if len(b.Drawings) == 0 {
		return nil, fmt.Errorf("nothing is selected")
	}
	b.Attributes = AutoBlockAttributes(b)
	return b, nil
}

// groupDrawing copies the group into an emptied copy of the drawing.
func (e *Editor) groupDrawing() (*eagle.Drawing, error) {
	cd := e.collect(e.Group, geom.Pt{})
	f := eagle.Clone(e.File)
	d := f.Drawing
	switch {
	case d.Schematic != nil:
		s := d.Schematic
		s.Parts, s.Libraries, s.Modules = nil, nil, nil
		sheet := eagle.NewSheet()
		s.Sheets = eagle.NewSheets()
		s.Sheets.Sheets = []*eagle.Sheet{sheet}
	case d.Board != nil:
		bd := d.Board
		bd.Plain, bd.Elements, bd.Signals, bd.Libraries = nil, nil, nil, nil
	}
	tmp, err := New(f, "")
	if err != nil {
		return nil, err
	}
	tmp.Settings = e.Settings
	if err := tmp.paste(cd, geom.Pt{}, eagle.MustRotation("R0")); err != nil {
		return nil, err
	}
	return tmp.File.Drawing, nil
}
