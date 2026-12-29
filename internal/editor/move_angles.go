package editor

import (
	"math"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// MOVE with Preserve Angles (Eagle's default in a board, tools/parity
// synth-brd-move-*-angles): moving a signal's wire joint, wire end, via or a
// wire's middle keeps the angles of the wires there. Each wire attached to
// what moves keeps its direction, and its far end
//   - slides along the next wire when exactly one straight wire continues
//     there (that wire is stretched to the new point),
//   - moves with the rest when nothing else is attached there (the wire
//     is shifted, not stretched),
//   - stays where it is otherwise (a pad, a via, a branch).
// A wire moved by its middle is shifted and its ends slide the same way.
// Parts and their wires, schematics and Free mode stretch wires instead.

// moveKeepingAngles moves h by the translation t keeping the angles of the
// wires at it; it reports false where the move is not one it handles.
func (e *Editor) moveKeepingAngles(h Hit, t geom.Xform) bool {
	if e.Kind != Board || e.Params.MoveFree || t.A != 1 || t.E != 1 || t.B != 0 || t.D != 0 {
		return false
	}
	if _, ok := h.Owner.(*eagle.Signal); !ok || h.Items == nil {
		return false
	}
	d := geom.Pt{X: t.C, Y: t.F}
	switch o := h.Obj.(type) {
	case *eagle.Via:
		p := pt(o.X, o.Y)
		np := p.Add(d)
		o.X, o.Y = coord(np.X), coord(np.Y)
		e.movePointKeepingAngles(h.Ref, p, np, d, nil)
		// Its airwires go with it (synth-brd-move-via-one-pour).
		for _, it := range *h.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
				moveWireEnd(w, p, np)
			}
		}
		return true
	case *eagle.Wire:
		if o.Curve != 0 {
			return false
		}
		a, b := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
		if (h.End == 0 && viaAt(*h.Items, a)) || (h.End == 1 && viaAt(*h.Items, b)) {
			// Grabbed at its end on a via (padTrackAt): Eagle moves the
			// track by its middle, the via holding the end.
			e.moveWireMiddle(h.Ref, o, d)
			return true
		}
		switch h.End {
		case 0:
			e.movePointKeepingAngles(h.Ref, a, a.Add(d), d, nil)
		case 1:
			e.movePointKeepingAngles(h.Ref, b, b.Add(d), d, nil)
		default:
			e.moveWireMiddle(h.Ref, o, d)
		}
		return true
	}
	return false
}

// movePointKeepingAngles moves the wire ends at p to np, each wire keeping
// its direction (its far end slides: slideEnd).
func (e *Editor) movePointKeepingAngles(r Ref, p, np, d geom.Pt, skip *eagle.Wire) {
	for _, w := range e.signalWiresAt(r, p, skip) {
		near, far := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		if !near.Eq(p, 1e-6) {
			near, far = far, near
		}
		if w.Curve != 0 {
			moveWireEnd(w, p, np)
			continue
		}
		dir := far.Sub(near)
		nf := e.slideEnd(r, w, far, far.Add(d), dir, d)
		moveWireEnd(w, p, np)
		moveWireEnd(w, far, nf)
	}
}

// slideEnd is where the end q of wire w goes when w, keeping direction dir,
// passes through the point q would reach by the move alone (q+d): along
// the one straight wire continuing at q, with q+d where nothing else is
// attached, q itself where something holds it. The continuing wire is
// stretched to it.
func (e *Editor) slideEnd(r Ref, w *eagle.Wire, q, moved, dir, d geom.Pt) geom.Pt {
	if e.endFixed(q) || viaAt(*r.Items, q) {
		return q
	}
	others := e.signalWiresAt(r, q, w)
	switch len(others) {
	case 0:
		return moved
	case 1:
		o := others[0]
		if o.Curve != 0 {
			break
		}
		a, b := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
		if x, ok := lineCross(moved, dir, a, b.Sub(a)); ok {
			moveWireEnd(o, q, x)
			return x
		}
	}
	for _, o := range others {
		moveWireEnd(o, q, moved)
	}
	return moved
}

// signalWiresAt are the wires of r's signal with an end at p, but skip.
func (e *Editor) signalWiresAt(r Ref, p geom.Pt, skip *eagle.Wire) []*eagle.Wire {
	var out []*eagle.Wire
	for _, it := range *r.Items {
		w, ok := it.(*eagle.Wire)
		if !ok || w == skip || w.Layer == 19 {
			continue
		}
		if pt(w.X1, w.Y1).Eq(p, 1e-6) || pt(w.X2, w.Y2).Eq(p, 1e-6) {
			out = append(out, w)
		}
	}
	return out
}

func viaAt(items []eagle.Elem, p geom.Pt) bool {
	for _, it := range items {
		if v, ok := it.(*eagle.Via); ok && pt(v.X, v.Y).Eq(p, 1e-6) {
			return true
		}
	}
	return false
}

// lineCross is where the line through p along u meets the line through q
// along v (false for parallel lines).
func lineCross(p, u, q, v geom.Pt) (geom.Pt, bool) {
	den := u.Cross(v)
	if math.Abs(den) < 1e-12*u.Len()*v.Len() || u.Len() == 0 || v.Len() == 0 {
		return geom.Pt{}, false
	}
	s := q.Sub(p).Cross(v) / den
	return p.Add(u.Scale(s)), true
}

// moveWireMiddle moves a wire grabbed by its middle by d keeping its
// direction, as Eagle's (tools/parity synth-brd-move-mid-*,
// synth-brd-move-wire-junction): at each end the moved line
//   - slides along the one straight wire continuing there; a wire it
//     would reach the far end of (or turn over) is removed and the slide
//     goes on along the next one,
//   - at a branch, splits the wire there it crosses within its length,
//   - otherwise, and at a pad or via, leaves the end where it is and joins
//     it to the moved line with a 45 degree wire towards the wire's other
//     end; two such wires that would cross meet in a V instead (the wire
//     itself is gone then).
func (e *Editor) moveWireMiddle(r Ref, w *eagle.Wire, d geom.Pt) {
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	dir := b.Sub(a)
	na, ca := e.slideMidEnd(r, w, a, b, a.Add(d), dir, true)
	nb, cb := e.slideMidEnd(r, w, b, a, b.Add(d), dir, false)
	if ca != nil && cb != nil && nb.Sub(na).Dot(dir) <= 1e-9 {
		if x, ok := lineCross(ca.from, ca.to.Sub(ca.from), cb.from, cb.to.Sub(cb.from)); ok {
			ca.setEnd(x)
			cb.setEnd(x)
			e.noteLooseCorner(x)
			removeItem(r.Items, w)
			// The first end's joining track first, as Eagle writes them.
			removeItem(r.Items, cb.w)
			insertAfter(r.Items, ca.w, cb.w)
			return
		}
	}
	if cb != nil && ca == nil {
		// Eagle's wire starts where the 45 degree wire ends
		// (synth-brd-move-mid-via).
		na, nb = nb, na
	}
	w.X1, w.Y1, w.X2, w.Y2 = coord(na.X), coord(na.Y), coord(nb.X), coord(nb.Y)
}

// joinWire is a 45 degree wire moveWireMiddle added from a held end (from)
// to the moved line (to).
type joinWire struct {
	w        *eagle.Wire
	from, to geom.Pt
	fromIsX1 bool
}

func (j *joinWire) setEnd(x geom.Pt) {
	j.to = x
	if j.fromIsX1 {
		j.w.X2, j.w.Y2 = coord(x.X), coord(x.Y)
	} else {
		j.w.X1, j.w.Y1 = coord(x.X), coord(x.Y)
	}
}

// slideMidEnd is where the end q of w (far: its other end; qIsX1: q is
// w's first end) goes when w is moved by its middle onto the line through
// moved along dir (moveWireMiddle).
func (e *Editor) slideMidEnd(r Ref, w *eagle.Wire, q, far, moved, dir geom.Pt, qIsX1 bool) (geom.Pt, *joinWire) {
	if e.endFixed(q) || viaAt(*r.Items, q) {
		return e.joinTo(r, w, q, far, moved, qIsX1)
	}
	others := e.signalWiresAt(r, q, w)
	switch len(others) {
	case 0:
		return moved, nil
	case 1:
		o := others[0]
		oa, ob := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
		if !oa.Eq(q, 1e-6) {
			oa, ob = ob, oa
		}
		if o.Curve != 0 {
			moveWireEnd(o, q, moved)
			return moved, nil
		}
		x, ok := lineCross(moved, dir, oa, ob.Sub(oa))
		if !ok {
			moveWireEnd(o, q, moved)
			return moved, nil
		}
		if l2 := ob.Sub(oa).Dot(ob.Sub(oa)); l2 > 0 && x.Sub(oa).Dot(ob.Sub(oa))/l2 >= 1-1e-9 {
			// It would end at or beyond its far end: gone, the slide
			// goes on from there.
			removeItem(r.Items, o)
			return e.slideMidEnd(r, w, ob, far, moved, dir, qIsX1)
		}
		moveWireEnd(o, q, x)
		return x, nil
	}
	for _, o := range others {
		if o.Curve != 0 {
			continue
		}
		oa, ob := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
		if !oa.Eq(q, 1e-6) {
			oa, ob = ob, oa
		}
		x, ok := lineCross(moved, dir, oa, ob.Sub(oa))
		if !ok {
			continue
		}
		l2 := ob.Sub(oa).Dot(ob.Sub(oa))
		if t := x.Sub(oa).Dot(ob.Sub(oa)) / l2; t > 1e-9 && t < 1-1e-9 {
			// Split where the moved line crosses it; the branch stays.
			n := eagle.Clone(o)
			moveWireEnd(o, ob, x)
			n.X1, n.Y1, n.X2, n.Y2 = coord(x.X), coord(x.Y), coord(ob.X), coord(ob.Y)
			insertAfter(r.Items, o, n)
			return x, nil
		}
	}
	return e.joinTo(r, w, q, far, moved, qIsX1)
}

// joinTo adds a 45 degree wire from the held end q towards far, to the
// line through moved parallel to q-far; it returns where that wire ends.
func (e *Editor) joinTo(r Ref, w *eagle.Wire, q, far, moved geom.Pt, qIsX1 bool) (geom.Pt, *joinWire) {
	u := far.Sub(q)
	if u.Len() == 0 {
		return q, nil
	}
	u = u.Scale(1 / u.Len())
	n := geom.Pt{X: -u.Y, Y: u.X}
	off := moved.Sub(q).Dot(n)
	if math.Abs(off) < 1e-9 {
		return q, nil
	}
	if off < 0 {
		n, off = n.Scale(-1), -off
	}
	x := q.Add(u.Scale(off)).Add(n.Scale(off))
	c := eagle.Clone(w)
	c.Curve = 0
	if qIsX1 {
		c.X1, c.Y1, c.X2, c.Y2 = coord(q.X), coord(q.Y), coord(x.X), coord(x.Y)
	} else {
		c.X1, c.Y1, c.X2, c.Y2 = coord(x.X), coord(x.Y), coord(q.X), coord(q.Y)
	}
	insertAfter(r.Items, w, c)
	e.noteLooseCorner(x)
	return x, &joinWire{w: c, from: q, to: x, fromIsX1: qIsX1}
}

// noteLooseCorner records a corner MOVE made of a track moved by its
// middle. Eagle anchors airwires there for the rest of the session as if
// the two tracks did not meet exactly (synth-brd-move-via-one-pad: GND's
// airwires at the V's corner after CHANGE WIDTH), where at a bend LINE
// made it does not (synth-air-bend-change); the ends of a track worked
// out by MOVE are taken to differ by less than Eagle writes.
func (e *Editor) noteLooseCorner(x geom.Pt) {
	if e.looseCorners == nil {
		e.looseCorners = map[[2]eagle.Coord]bool{}
	}
	e.looseCorners[[2]eagle.Coord{coord(x.X), coord(x.Y)}] = true
}
