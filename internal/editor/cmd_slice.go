package editor

import (
	"math"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("SLICE", func(e *Editor) Command { return &sliceCmd{} })
}

// sliceCmd cuts the straight wires that a line between two clicks
// crosses. The gap, measured between the new wire ends along the wire, is
// the slice width (the current wire width) plus the wire's width. In a
// schematic, the piece left or right of the slice line can be deleted
// (ripup L/R), and a net that falls apart is split.
type sliceCmd struct {
	have bool
	a    geom.Pt
	none bool // the lines so far sliced nothing
	cut  bool // a line has sliced something
}

func (c *sliceCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word {
		return false, nil
	}
	switch upper(t.Text) {
	case "NONE":
		e.Params.SliceRipup = ""
		return true, nil
	case "L", "R":
		e.Params.SliceRipup = upper(t.Text)
		return true, nil
	}
	if w, ok := e.numberParam(t); ok {
		e.Params.Width = w
		return true, nil
	}
	return false, nil
}

func (c *sliceCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		// Eagle keeps the line going ("Left-click to define slice line").
		c.none = false
		return nil
	}
	if !c.have {
		c.have, c.a = true, cl.At
		return nil
	}
	if cl.At.Eq(c.a, 1e-9) {
		c.have, c.cut = false, false
		return nil
	}
	// The next line starts where this one ends, as Eagle's. "No lines
	// sliced!" shows while none of them has cut anything (Eagle: a second
	// line cutting nothing after one that did shows none).
	c.cut = e.slice(c.a, cl.At) > 0 || c.cut
	c.none = !c.cut
	c.a = cl.At
	return nil
}

func (c *sliceCmd) End(e *Editor) error { c.have, c.none, c.cut = false, false, false; return nil }
func (c *sliceCmd) Cancel(e *Editor)    { c.have, c.none, c.cut = false, false, false }
func (c *sliceCmd) busy() bool          { return c.have }

// sliceHit is a wire crossed by the slice line.
type sliceHit struct {
	Ref
	w *eagle.Wire
	x geom.Pt // crossing point
}

// slice cuts the wires crossed by the line a-b and returns how many.
func (e *Editor) slice(a, b geom.Pt) int {
	var hits []sliceHit
	e.eachObject(func(r Ref) {
		w, ok := r.Obj.(*eagle.Wire)
		if !ok || w.Curve != 0 || w.Layer == 19 || r.Items == nil || !e.refVisible(r) {
			return
		}
		if x, ok := segCross(a, b, pt(w.X1, w.Y1), pt(w.X2, w.Y2)); ok {
			hits = append(hits, sliceHit{Ref: r, w: w, x: x})
		}
	})
	if len(hits) == 0 {
		return 0
	}
	e.Change()
	dir := b.Sub(a)
	touched := map[*eagle.Segment]*eagle.Wire{}
	var segs []*eagle.Segment
	for _, h := range hits {
		w := h.w
		p1, p2 := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		d := p2.Sub(p1)
		l := d.Len()
		half := (e.Params.Width.MM() + w.Width.MM()) / 2
		var pieces []*eagle.Wire
		if t := p1.Dist(h.x) - half; t > 1e-9 {
			pieces = append(pieces, slicePiece(w, p1, h.x.Sub(d.Scale(half/l))))
		}
		if t := p2.Dist(h.x) - half; t > 1e-9 {
			pieces = append(pieces, slicePiece(w, h.x.Add(d.Scale(half/l)), p2))
		}
		removeItem(h.Items, w)
		// Ripup deletes the piece on one side of the slice line; only net
		// and bus wires of a schematic are ripped up.
		if side := e.Params.SliceRipup; side != "" && h.Seg != nil {
			var keep []*eagle.Wire
			for _, p := range pieces {
				m := pt(p.X1, p.Y1).Add(pt(p.X2, p.Y2)).Scale(0.5)
				left := dir.Cross(m.Sub(a)) > 0
				if left != (side == "L") {
					keep = append(keep, p)
				}
			}
			pieces = keep
		}
		for _, p := range pieces {
			*h.Items = append(*h.Items, p)
		}
		if h.Seg != nil {
			if _, ok := touched[h.Seg]; !ok {
				segs = append(segs, h.Seg)
				touched[h.Seg] = nil
			}
			if touched[h.Seg] == nil && len(pieces) > 0 {
				touched[h.Seg] = pieces[0]
			}
		}
		if _, ok := h.Owner.(*eagle.Signal); ok {
			e.ratsDirty = true
		}
	}
	for _, s := range segs {
		e.splitSliced(s, touched[s])
	}
	return len(hits)
}

// slicePiece returns a copy of w running from p to q, with the ends
// truncated to whole internal units as Eagle does.
func slicePiece(w *eagle.Wire, p, q geom.Pt) *eagle.Wire {
	v := *w
	tr := func(mm float64) eagle.Coord {
		// An end that was a whole unit already (the wire's own, 25.08 mm
		// being 8025599.9999... in floating point) stays as it was.
		u := mm * eagle.UnitsPerMM
		if r := math.Round(u); math.Abs(u-r) < 1e-6 {
			return eagle.Coord(r)
		}
		return eagle.Coord(math.Trunc(u))
	}
	v.X1, v.Y1, v.X2, v.Y2 = tr(p.X), tr(p.Y), tr(q.X), tr(q.Y)
	return &v
}

// segCross returns where the segments a-b and c-d cross.
func segCross(a, b, c, d geom.Pt) (geom.Pt, bool) {
	r, s := b.Sub(a), d.Sub(c)
	den := r.Cross(s)
	if math.Abs(den) < 1e-12 {
		return geom.Pt{}, false
	}
	t := c.Sub(a).Cross(s) / den
	u := c.Sub(a).Cross(r) / den
	if t < 0 || t > 1 || u < 0 || u > 1 {
		return geom.Pt{}, false
	}
	return a.Add(r.Scale(t)), true
}

// splitSliced splits a net (or bus) segment that a slice cut in two: the
// part connected to seed, the first new piece, becomes a new net with a
// new name, the rest stays.
func (e *Editor) splitSliced(s *eagle.Segment, seed *eagle.Wire) {
	sh := e.sheet()
	if sh == nil {
		return
	}
	var wires []*eagle.Wire
	for _, it := range s.Items {
		if w, ok := it.(*eagle.Wire); ok {
			wires = append(wires, w)
		}
	}
	if seed == nil {
		// The first piece was ripped up: start from any wire.
		if len(wires) == 0 {
			e.dropEmptySegment(s)
			return
		}
		seed = wires[0]
	}
	ends := func(w *eagle.Wire) [2]geom.Pt { return [2]geom.Pt{pt(w.X1, w.Y1), pt(w.X2, w.Y2)} }
	touch := func(v, w *eagle.Wire) bool {
		a, b := ends(v), ends(w)
		for _, p := range a {
			for _, q := range b {
				if p.Eq(q, 1e-6) {
					return true
				}
			}
		}
		return false
	}
	// Breadth-first from the seed.
	in := map[*eagle.Wire]bool{seed: true}
	comp := []*eagle.Wire{seed}
	for i := 0; i < len(comp); i++ {
		for _, w := range wires {
			if !in[w] && touch(comp[i], w) {
				in[w] = true
				comp = append(comp, w)
			}
		}
	}
	if len(comp) == len(wires) {
		return
	}
	onComp := func(p geom.Pt) bool {
		for _, w := range comp {
			for _, q := range ends(w) {
				if q.Eq(p, 1e-6) {
					return true
				}
			}
		}
		return false
	}
	var moved, rest []eagle.Elem
	for _, w := range comp {
		moved = append(moved, w)
	}
	var others []eagle.Elem
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			if !in[o] {
				rest = append(rest, it)
			}
			continue
		case *eagle.Junction:
			if onComp(pt(o.X, o.Y)) {
				others = append(others, it)
				continue
			}
		case *eagle.Label:
			if onComp(pt(o.X, o.Y)) {
				others = append(others, it)
				continue
			}
		case *eagle.Pinref:
			if p, ok := e.pinrefPos(o); ok && onComp(p) {
				others = append(others, it)
				continue
			}
		}
		rest = append(rest, it)
	}
	s.Items = rest
	ns := eagle.NewSegment()
	ns.Items = append(others, moved...)
	switch o := e.segmentOwner(s).(type) {
	case *eagle.Net:
		n := eagle.NewNet()
		n.Name = e.nextName("N$")
		n.Class = o.Class
		n.Segments = []*eagle.Segment{ns}
		sh.Nets.Nets = append(sh.Nets.Nets, n)
	case *eagle.Bus:
		b := eagle.NewBus()
		b.Name = e.nextName("B$")
		b.Segments = []*eagle.Segment{ns}
		sh.Busses.Buses = append(sh.Busses.Buses, b)
	}
}

// dropEmptySegment removes a segment left without wires, and its net or
// bus if that has no segments left.
func (e *Editor) dropEmptySegment(s *eagle.Segment) {
	switch o := e.segmentOwner(s).(type) {
	case *eagle.Net:
		e.pruneNet(o)
	case *eagle.Bus:
		e.pruneBus(o)
	}
}
