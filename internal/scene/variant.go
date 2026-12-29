package scene

import (
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// Assembly variants in drawings: a part shows its value and technology in
// the current variant; a part that is not populated gets an X over its
// symbol in the schematic, and an element that is not populated loses its
// placement layers on the board.

// variantPart returns the part as it is in the current assembly variant
// (the part itself when nothing changes), with the >ASSEMBLY_VARIANT
// variable available to its texts.
func variantPart(p *eagle.Part, variant string) (*eagle.Part, bool) {
	st := p.State(variant)
	if variant == "" {
		return p, true
	}
	q := *p
	q.Value, q.Technology = st.Value, st.Technology
	a := eagle.NewAttribute()
	a.Name, a.Value = "ASSEMBLY_VARIANT", eagle.Some(variant)
	q.Attributes = append(append([]*eagle.Attribute{}, p.Attributes...), a)
	return &q, st.Populate
}

// Unpopulated mark: Eagle draws the X on the Symbols layer, from corner to
// corner of the symbol's bounding rectangle (the round line ends stay
// inside the rectangle). The rectangle covers the symbol's graphics, not
// its texts, and around each pin a box reaching PinBoxBack behind the
// connection point, PinBoxFront beyond the pin's end, and PinBoxHalf to
// either side (measured on Eagle's exports at 1200 dpi).
var (
	UnpopulatedWidth = 0.4064
	PinBoxBack       = 4.318
	PinBoxFront      = 2.286
	PinBoxHalf       = 1.87
)

// symbolMarkBounds returns the rectangle the unpopulated mark spans, in
// symbol coordinates.
func symbolMarkBounds(sym *eagle.Symbol) geom.Rect {
	r := geom.EmptyRect()
	for _, it := range sym.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			r = r.Union(wireShape(o, geom.Identity).Bounds())
		case *eagle.Circle:
			r = r.Union(circleShape(o, geom.Identity).Bounds())
		case *eagle.Rectangle:
			r = r.Union(rectShape(o, geom.Identity).Bounds())
		case *eagle.Polygon:
			r = r.Union(polygonShape(o, geom.Identity).Bounds())
		case *eagle.Pin:
			pl := geom.Placement(o.X.MM(), o.Y.MM(), o.Rot.Mirror, o.Rot.Angle)
			front := PinLength[o.Length] + PinBoxFront
			for _, c := range []geom.Pt{{X: -PinBoxBack, Y: -PinBoxHalf}, {X: front, Y: -PinBoxHalf}, {X: front, Y: PinBoxHalf}, {X: -PinBoxBack, Y: PinBoxHalf}} {
				r = r.Extend(pl.Apply(c))
			}
		}
	}
	return r
}

// addUnpopulatedMark draws the X over an instance of a part that is not
// populated in the current assembly variant.
func addUnpopulatedMark(s *Scene, inst *eagle.Instance, sym *eagle.Symbol) {
	b := symbolMarkBounds(sym)
	if b.Empty() {
		return
	}
	t := placement(inst.X, inst.Y, inst.Rot)
	w := geom.EmptyRect()
	for _, c := range []geom.Pt{b.Min, b.Max, {X: b.Min.X, Y: b.Max.Y}, {X: b.Max.X, Y: b.Min.Y}} {
		w = w.Extend(t.Apply(c))
	}
	w = w.Inflate(-UnpopulatedWidth / 2)
	sh := geom.Shape{
		geom.Capsule(w.Min, w.Max, UnpopulatedWidth),
		geom.Capsule(geom.Pt{X: w.Min.X, Y: w.Max.Y}, geom.Pt{X: w.Max.X, Y: w.Min.Y}, UnpopulatedWidth),
	}
	s.add(Item{Layer: LayerSymbols, Shape: sh, Ref: inst, Owner: inst})
}

// PlacementLayers are the board layers that only matter for placing a
// part; an element that is not populated is not drawn on them (Eagle's
// layer-by-layer exports of an unpopulated element: copper, pads, stop
// mask, origins, restrict, keepout and drill layers stay).
var PlacementLayers = map[int]bool{
	20: true, 21: true, 22: true, 25: true, 26: true, 27: true, 28: true,
	31: true, 32: true, 35: true, 36: true, 47: true, 48: true, 49: true,
	51: true, 52: true,
}

// dropUnpopulated removes an unpopulated element's items on placement
// layers, from index start on.
func dropUnpopulated(s *Scene, el *eagle.Element, start int) {
	if el.Populate {
		return
	}
	keep := s.Items[:start]
	for _, it := range s.Items[start:] {
		if it.Owner == el && PlacementLayers[it.Layer] {
			continue
		}
		keep = append(keep, it)
	}
	s.Items = keep
}
