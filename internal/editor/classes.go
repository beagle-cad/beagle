package editor

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
)

// ClassDef is a net class as the Net classes dialog edits it.
type ClassDef struct {
	Number int
	Name   string
	Width  float64 // mm
	Drill  float64 // mm
	// Clearance to class k (k <= Number; k == Number: within the class).
	Clearance map[int]float64
}

// NetClass is a net (schematic) or signal (board) and its class.
type NetClass struct {
	Name  string
	Class int
}

// ClassDefs returns the drawing's net classes.
func (e *Editor) ClassDefs() []ClassDef {
	var out []ClassDef
	for _, c := range e.Classes() {
		d := ClassDef{Number: c.Number, Name: c.Name, Width: c.Width.MM(), Drill: c.Drill.MM(), Clearance: map[int]float64{}}
		for _, cl := range c.Clearances {
			d.Clearance[cl.Class] = cl.Value.MM()
		}
		out = append(out, d)
	}
	if len(out) == 0 || out[0].Number != 0 {
		out = append([]ClassDef{{Name: "default", Clearance: map[int]float64{}}}, out...)
	}
	return out
}

// NetClasses lists the nets of a schematic (all sheets, first appearance
// first) or the signals of a board, in the drawing's order, with their
// classes.
func (e *Editor) NetClasses() []NetClass {
	var out []NetClass
	seen := map[string]bool{}
	add := func(name string, class int) {
		if k := strings.ToUpper(name); !seen[k] {
			seen[k] = true
			out = append(out, NetClass{name, class})
		}
	}
	d := e.File.Drawing
	if s := d.Schematic; s != nil && s.Sheets != nil {
		for _, sh := range s.Sheets.Sheets {
			if sh.Nets != nil {
				for _, n := range sh.Nets.Nets {
					add(n.Name, n.Class)
				}
			}
		}
	}
	if b := d.Board; b != nil && b.Signals != nil {
		for _, s := range b.Signals.Signals {
			add(s.Name, s.Class)
		}
	}
	return out
}

// SetClasses replaces the net classes and sets the classes of nets (by
// name; nets not named keep theirs), as one operation, in this drawing and
// its board or schematic. Zero clearances are not kept (Eagle).
func (e *Editor) SetClasses(defs []ClassDef, members map[string]int) {
	e.Change()
	for _, x := range e.editors() {
		x.setClasses(defs, members)
	}
	e.ratsDirty = e.Kind == Board
}

func (e *Editor) setClasses(defs []ClassDef, members map[string]int) {
	cp := e.classes()
	if cp == nil {
		return
	}
	cls := eagle.NewClasses()
	defs = append([]ClassDef(nil), defs...)
	sort.SliceStable(defs, func(i, j int) bool { return defs[i].Number < defs[j].Number })
	valid := map[int]bool{}
	for _, d := range defs {
		valid[d.Number] = true
	}
	for _, d := range defs {
		c := eagle.NewClass()
		c.Number, c.Name = d.Number, d.Name
		c.Width, c.Drill = eagle.FromMM(d.Width), eagle.FromMM(d.Drill)
		var ks []int
		for k := range d.Clearance {
			ks = append(ks, k)
		}
		sort.Ints(ks)
		for _, k := range ks {
			if v := d.Clearance[k]; v != 0 && valid[k] && k <= d.Number {
				cl := eagle.NewClearance()
				cl.Class, cl.Value = k, eagle.FromMM(v)
				c.Clearances = append(c.Clearances, cl)
			}
		}
		cls.Classes = append(cls.Classes, c)
	}
	*cp = cls
	class := func(name string, cur int) int {
		if n, ok := members[strings.ToUpper(name)]; ok {
			return n
		}
		if !valid[cur] {
			return 0 // its class was removed
		}
		return cur
	}
	d := e.File.Drawing
	if s := d.Schematic; s != nil && s.Sheets != nil {
		for _, sh := range s.Sheets.Sheets {
			if sh.Nets != nil {
				for _, n := range sh.Nets.Nets {
					n.Class = class(n.Name, n.Class)
				}
			}
		}
	}
	if b := d.Board; b != nil && b.Signals != nil {
		for _, s := range b.Signals.Signals {
			s.Class = class(s.Name, s.Class)
		}
	}
	if !valid[e.Params.Class] {
		e.Params.Class = 0
	}
}

// FormatClassValue shows a length as the Net classes dialog does: in mil
// when it is a whole or tenth mil, otherwise in mm ("10mil", "11.5mil",
// "0.3mm"); zero is "0mil".
func FormatClassValue(mm float64) string {
	mil := mm / 0.0254
	if t := mil * 10; math.Abs(t-math.Round(t)) < 1e-6 {
		return strconv.FormatFloat(math.Round(t)/10, 'f', -1, 64) + "mil"
	}
	return strconv.FormatFloat(math.Round(mm*1e6)/1e6, 'f', -1, 64) + "mm"
}

// ParseClassValue reads a length typed into the dialog: with a unit
// (mm, mil, in, mic), or a bare number in the drawing's unit.
func (e *Editor) ParseClassValue(s string) (float64, error) {
	n, err := command.ParseNumber(strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("bad length %q", s)
	}
	return e.ToMM(n), nil
}

// ClassList is the drawing's net classes (class 0 "default" if none).
func (e *Editor) ClassList() []*eagle.Class { return e.netClasses() }
