package editor

import (
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// The Inspector panel's data (as Eagle 9.6.1's): what is selected, the
// drawing's summary when nothing is, and the properties the selected
// objects share.

// SelectionRefs are the objects selected: the group's, or the one an idle
// click selected. A part's attributes are left out (they go with it).
func (e *Editor) SelectionRefs() []Ref {
	if len(e.Group) > 0 {
		var out []Ref
		seen := map[any]bool{}
		for _, g := range e.Group {
			if _, attr := g.Obj.(*eagle.Attribute); attr || seen[g.Obj] {
				continue
			}
			seen[g.Obj] = true
			out = append(out, g.Ref)
		}
		return out
	}
	if r, ok := e.Selected(); ok {
		return []Ref{r}
	}
	return nil
}

// InfoGroup is one group of the Inspector's summary rows.
type InfoGroup struct {
	Title string
	Rows  [][2]string
}

// BoardInformation is the Inspector's "Board Information" with nothing
// selected: the outline's size, the elements on each side, the signals
// and the airwires left, the pads, vias, holes and copper pours.
func (e *Editor) BoardInformation() []InfoGroup {
	b := e.File.Drawing.Board
	if b == nil {
		return nil
	}
	// The size is that of everything drawn (as Eagle's: wider
	// than the outline when something reaches over it); pads count SMDs
	// too; holes are the board's own.
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	r := geom.EmptyRect()
	for _, it := range sc.Items {
		if bb := it.Shape.Bounds(); !bb.Empty() {
			r = r.Union(bb)
		}
	}
	pads := len(sc.Contacts)
	var vias, holes, pours, top, bottom, signals, airwires int
	if b.Plain != nil {
		for _, it := range b.Plain.Items {
			if _, ok := it.(*eagle.Hole); ok {
				holes++
			}
		}
	}
	if b.Elements != nil {
		for _, el := range b.Elements.Elements {
			if el.Rot.Mirror {
				bottom++
			} else {
				top++
			}
		}
	}
	if b.Signals != nil {
		for _, s := range b.Signals.Signals {
			signals++
			for _, it := range s.Items {
				switch o := it.(type) {
				case *eagle.Via:
					vias++
				case *eagle.Polygon:
					if o.Layer >= 1 && o.Layer <= 16 {
						pours++
					}
				case *eagle.Wire:
					if o.Layer == 19 {
						airwires++
					}
				}
			}
		}
	}
	w, h := "", ""
	if !r.Empty() {
		w, h = shortLength(r.Max.X-r.Min.X), shortLength(r.Max.Y-r.Min.Y)
	}
	n := strconv.Itoa
	return []InfoGroup{
		{"Dimensions", [][2]string{{"Width:", w}, {"Height:", h}}},
		{"Elements", [][2]string{{"Total:", n(top + bottom)}, {"Top:", n(top)}, {"Bottom:", n(bottom)}}},
		{"Signals", [][2]string{{"Total:", n(signals)}, {"Airwires:", n(airwires)}}},
		{"Primitives", [][2]string{{"Pads:", n(pads)}, {"Vias:", n(vias)}, {"Holes:", n(holes)}, {"Copper Pours:", n(pours)}}},
	}
}

// shortLength writes a length in mm or mil, whichever is shorter (Eagle's
// Board Information: "12.7001mm", "500mil").
func shortLength(mm float64) string {
	f := func(v float64) string {
		s := strconv.FormatFloat(v, 'f', 4, 64)
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		return s
	}
	a, b := f(mm)+"mm", f(mm/0.0254)+"mil"
	if len(b) < len(a) {
		return b
	}
	return a
}

// SelectionKind is an object's kind as the Inspector's Shown Types name
// it, in the plural ("Devices", "Polygon Edges", ...).
func (e *Editor) SelectionKind(r Ref) string {
	t := e.PropertiesTitle(r)
	if t == "Polygon" {
		t = "Polygon Edge" // a group holds a polygon's edges
	}
	switch {
	case strings.HasSuffix(t, "s"):
		return t + "es"
	case strings.HasSuffix(t, "y"):
		return strings.TrimSuffix(t, "y") + "ies"
	}
	return t + "s"
}

// CommonProperties are the properties all objects have (by name): each
// one's value where they agree, empty where not; read-only where any is.
func (e *Editor) CommonProperties(refs []Ref) []Property {
	if len(refs) == 0 {
		return nil
	}
	common := e.Properties(refs[0])
	for _, r := range refs[1:] {
		byID := map[string]Property{}
		for _, p := range e.Properties(r) {
			byID[p.ID()] = p
		}
		var keep []Property
		for _, p := range common {
			q, ok := byID[p.ID()]
			if !ok || q.Widget != p.Widget {
				continue
			}
			if q.Value != p.Value {
				p.Value = ""
			}
			p.ReadOnly = p.ReadOnly || q.ReadOnly
			keep = append(keep, p)
		}
		common = keep
	}
	// Names are each object's own.
	var out []Property
	for _, p := range common {
		if len(refs) > 1 && p.ID() == "Name" {
			continue
		}
		out = append(out, p)
	}
	return out
}

// SetPropertiesAll changes a property of every object that has it (the
// Inspector's edits of several objects).
func (e *Editor) SetPropertiesAll(refs []Ref, values map[string]string) error {
	for _, r := range refs {
		if err := e.SetProperties(r, values); err != nil {
			return err
		}
	}
	return nil
}

// GroupSelection makes the selection the group (the Inspector's Quick
// Actions work on the group, as Eagle's) and returns its centre, where a
// Ctrl+right click applies a command to the group.
func (e *Editor) GroupSelection() (geom.Pt, bool) {
	if len(e.Group) == 0 {
		if r, ok := e.Selected(); ok {
			e.Group = []groupItem{{Ref: r, end0: true, end1: true}}
		}
	}
	lo, hi, ok := e.groupBounds()
	if !ok {
		return geom.Pt{}, false
	}
	return geom.Pt{X: (lo.X + hi.X) / 2, Y: (lo.Y + hi.Y) / 2}, true
}

// SelectRefs makes objects the group (the Design Manager's rows).
func (e *Editor) SelectRefs(refs []Ref) {
	e.Group = nil
	e.selected = nil
	for _, r := range refs {
		e.Group = append(e.Group, groupItem{Ref: r, end0: true, end1: true})
	}
}

// SelectTypeOf is an object's Selection Filter type (its icon).
func (e *Editor) SelectTypeOf(r Ref) string { return e.selectType(r) }

// RefName is the name a command takes for a part (an element's, an
// instance's part), "" for other objects.
func (e *Editor) RefName(r Ref) string {
	switch o := r.Obj.(type) {
	case *eagle.Element:
		return o.Name
	case *eagle.Instance:
		return o.Part
	}
	return ""
}
