package editor

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"beagle/internal/command"
	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

func init() {
	register("DRC", func(e *Editor) Command { return &drcCmd{} })
}

// DRCUI is implemented by UIs with a design rules dialog, which DRC
// without parameters opens when it is typed (scripts run the check). With
// edit only ("DRC *"), the dialog's OK does not check.
type DRCUI interface {
	ShowDesignRules(e *Editor, editOnly bool)
}

// drcCmd is DRC [* | LOAD file | MERGE file | SAVE file | two points]:
// without parameters it checks the board (or opens the design rules
// dialog); two points check only the rectangle between them.
type drcCmd struct {
	action, file string
	star         bool
	corner       *geom.Pt
	area         bool // a rectangle was checked: the semicolon after it checks no more
}

func (c *drcCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord {
		return false, nil
	}
	if c.action == "" && t.Kind == command.Word {
		switch w := strings.ToUpper(t.Text); w {
		case "LOAD", "SAVE", "MERGE":
			c.action = w
			return true, nil
		case "*":
			c.star = true
			return true, nil
		}
	}
	if c.action != "" && c.file == "" {
		c.file = t.Text
		return true, nil
	}
	return false, fmt.Errorf("DRC: unexpected %q", t.Text)
}

// Click takes the corners of the rectangle to check (Eagle: all checks are
// made solely in the rectangle).
func (c *drcCmd) Click(e *Editor, cl Click) error {
	if c.corner == nil {
		p := cl.At
		c.corner = &p
		return nil
	}
	r := geom.Rect{Min: *c.corner, Max: *c.corner}.Union(geom.Rect{Min: cl.At, Max: cl.At})
	c.corner = nil
	if e.Kind != Board {
		return fmt.Errorf("DRC: only in a board")
	}
	e.RunDRCIn(&r)
	c.area = true
	return nil
}

// Cancel drops a first corner.
func (c *drcCmd) Cancel(e *Editor) { c.corner = nil }

func (c *drcCmd) End(e *Editor) error {
	action, file, star, area := c.action, c.file, c.star, c.area
	c.action, c.file, c.star, c.area = "", "", false, false
	if area && action == "" && !star {
		return nil
	}
	if e.Kind != Board {
		return fmt.Errorf("DRC: only in a board")
	}
	b := e.File.Drawing.Board
	if file != "" && filepath.Ext(file) == "" {
		file += ".dru"
	}
	switch action {
	case "LOAD":
		data, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("DRC: %v", err)
		}
		e.Change()
		b.Designrules = rules.LoadDRU(file, data)
		return nil
	case "MERGE":
		// Only the parameters in the file change.
		data, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("DRC: %v", err)
		}
		e.Change()
		in := rules.LoadDRU(file, data)
		// LoadDRU fills in the defaults of the parameters the file leaves
		// out; those stay as the board has them.
		_, given := rules.ParseDRU(data)
		if b.Designrules == nil {
			b.Designrules = &eagle.Designrules{Name: "default"}
		}
		for _, p := range in.Params {
			if _, ok := given[p.Name]; !ok {
				continue
			}
			found := false
			for _, q := range b.Designrules.Params {
				if q.Name == p.Name {
					q.Value, found = p.Value, true
				}
			}
			if !found {
				b.Designrules.Params = append(b.Designrules.Params, p)
			}
		}
		return nil
	case "SAVE":
		d := b.Designrules
		if d == nil {
			d = &eagle.Designrules{Name: "default"}
		}
		if err := os.WriteFile(file, rules.FormatDRU(d), 0o644); err != nil {
			return fmt.Errorf("DRC: %v", err)
		}
		return nil
	}
	if u, ok := e.UI.(DRCUI); ok && (e.Interactive() || star) {
		u.ShowDesignRules(e, star)
		return nil
	}
	if star {
		return nil
	}
	e.RunDRC()
	return nil
}

// RunDRC checks the board and shows the errors.
func (e *Editor) RunDRC() { e.RunDRCIn(nil) }

// RunDRCIn checks the board, or only a rectangle of it (the errors at
// least partly in it), and shows the errors.
func (e *Editor) RunDRCIn(area *geom.Rect) {
	all := e.DRC()
	if area != nil {
		var in []Message
		for _, m := range all {
			b := geom.Rect{Min: m.At, Max: m.At}
			if m.Area != nil {
				b = m.Area.Bounds()
			}
			if b.Overlaps(*area) {
				in = append(in, m)
			}
		}
		all = in
	}
	e.errors = all
	e.drcRan = true
	e.showErrors()
}

// TakeDRCRan reports (once) that a DRC was run since the last call: Live
// DRC then keeps its errors (perhaps of an area only).
func (e *Editor) TakeDRCRan() bool {
	r := e.drcRan
	e.drcRan = false
	return r
}

// DRC checks the board against its design rules.
func (e *Editor) DRC() []Message { return drcMessages(e.File) }

func drcMessages(f *eagle.File) []Message {
	var out []Message
	for _, x := range drc.Check(f) {
		sev := SevError
		if x.Type == drc.TypeWarning {
			sev = SevWarning
		}
		text := x.Desc
		if x.Code != drc.CodeAirwire {
			text = fmt.Sprintf("%s (layer %d)", x.Desc, x.Layer)
		}
		kind, _, _ := strings.Cut(x.Desc, " - ")
		out = append(out, Message{Severity: sev, Text: text, At: x.At, Layer: x.Layer, Kind: kind, Desc: x.Desc,
			Area: x.Shape, Sig: x.Sig, Approved: x.Approv})
	}
	return out
}

// Approve marks a DRC error or ERC message as approved (or not): approved
// ones are stored in the board or schematic and not reported as errors
// any more.
func (e *Editor) Approve(i int, v bool) {
	if i < 0 || i >= len(e.errors) || e.errors[i].Sig == "" || e.errors[i].Approved == v {
		return
	}
	list := e.errorsList(false)
	if list == nil {
		return
	}
	e.Change()
	sig := e.errors[i].Sig
	if v {
		list = e.errorsList(true)
		(*list).Approveds = append((*list).Approveds, &eagle.Approved{Hash: sig})
	} else if *list != nil {
		var keep []*eagle.Approved
		for _, a := range (*list).Approveds {
			if a.Hash != sig {
				keep = append(keep, a)
			}
		}
		(*list).Approveds = keep
		if len(keep) == 0 {
			*list = nil
		}
	}
	for j := range e.errors {
		if e.errors[j].Sig == sig {
			e.errors[j].Approved = v
		}
	}
	e.endOp()
}

// RuleWarnings are the findings of Eagle's plausibility check of the
// board's clearances (rules.Plausibility), each naming its values: Eagle
// asks about them before a DRC ("Use these settings anyway?").
func (e *Editor) RuleWarnings() []string {
	if e.File == nil || e.File.Drawing.Board == nil {
		return nil
	}
	return rules.FromEagle(e.DesignRules()).PlausibilityDetails()
}

// DesignRules returns the board's design rules (nil outside boards).
func (e *Editor) DesignRules() *eagle.Designrules {
	if e.File == nil || e.File.Drawing.Board == nil {
		return nil
	}
	return e.File.Drawing.Board.Designrules
}

// SetDesignRules replaces the board's design rules (the design rules
// dialog's Apply).
func (e *Editor) SetDesignRules(d *eagle.Designrules) {
	if e.File == nil || e.File.Drawing.Board == nil {
		return
	}
	e.Change()
	e.File.Drawing.Board.Designrules = d
	e.ratsDirty = true // polygons follow the rules
	e.endOp()
}

// LiveDRC checks the board after a change (Settings > DRC > Live DRC):
// the errors are replaced, without opening the errors window.
func (e *Editor) LiveDRC() {
	if e.Kind == Board {
		e.errors = e.DRC()
	}
}

// LiveDRCLater is LiveDRC for another goroutine: it copies the board as
// it is now (as an undo step does) and returns the check of the copy,
// whose result SetLiveErrors takes. The window stays responsive while a
// big board is checked (a second on a very large one).
func (e *Editor) LiveDRCLater() func() []Message {
	if e.Kind != Board {
		return nil
	}
	var raw bytes.Buffer
	if err := eagle.Write(&raw, e.File.Eagle); err != nil {
		return nil
	}
	// The copy's texts show the board's name and times (>DRAWING_NAME on
	// copper is checked as the board shows it).
	ctx := scene.ContextOf(e.File.Eagle)
	return func() []Message {
		f, err := eagle.Read(&raw)
		if err != nil {
			return nil
		}
		scene.SetContext(f.Eagle, ctx)
		defer scene.DropContext(f.Eagle)
		return drcMessages(f)
	}
}

// SetLiveErrors replaces the errors by a Live DRC's.
func (e *Editor) SetLiveErrors(m []Message) { e.errors = m }

// LiveDRCOn reports Settings > DRC > Live DRC (SET LIVE_DRC; on by
// default).
func (s *Settings) LiveDRCOn() bool { return s.PrefInt("LiveDrc", 1) != 0 }
