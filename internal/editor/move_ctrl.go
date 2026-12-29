package editor

import (
	"math"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// MOVE with Ctrl (Eagle's help, "Selecting objects at their origin"; tools/
// parity brd-move-ctrl-*, sch-move-ctrl-*): the point an object is taken
// at goes onto the cursor's grid point instead of keeping its offset from
// the grid. Some objects change shape instead of moving:
//   - a wire taken between its ends bends into the arc through the
//     cursor (its ends stay); an arc changes its curve the same way;
//   - a rectangle taken at a corner moves that corner, at an edge that
//     edge; taken at its middle it does not move (Eagle: nothing);
//   - a circle taken on its rim keeps its center and takes the cursor's
//     distance as its radius; taken at its center it moves with its rim's
//     rightmost point on the cursor.
//
// With Shift (the mouse only: Eagle ignores a typed S) a polygon taken at
// an edge moves as a whole.

type moveEdit int

const (
	editNone moveEdit = iota
	editArc
	editRectCorner
	editRectX
	editRectY
	editRadius
	editWhole // the whole polygon (Shift)
)

// ctrlPick sets up MOVE's Ctrl or Shift selection of h at p; false when
// nothing is to be taken (a rectangle's middle).
func (c *moveCmd) ctrlPick(e *Editor, h *Hit, cl Click) bool {
	c.edit, c.useX2, c.useY2 = editNone, false, false
	if cl.Shift && !cl.Typed {
		if _, ok := h.Obj.(*eagle.Polygon); ok {
			c.edit = editWhole
		}
		return true
	}
	if !cl.Ctrl {
		return true
	}
	p := cl.Pos
	tol := math.Min(e.pickTolerance(), 1)
	switch o := h.Obj.(type) {
	case *eagle.Wire:
		if h.End < 0 {
			c.edit = editArc
		}
	case *eagle.Rectangle:
		if o.Rot.Angle != 0 {
			return true
		}
		x1, y1, x2, y2 := o.X1.MM(), o.Y1.MM(), o.X2.MM(), o.Y2.MM()
		nearX1, nearX2 := math.Abs(p.X-x1) <= tol, math.Abs(p.X-x2) <= tol
		nearY1, nearY2 := math.Abs(p.Y-y1) <= tol, math.Abs(p.Y-y2) <= tol
		c.useX2 = math.Abs(p.X-x2) < math.Abs(p.X-x1)
		c.useY2 = math.Abs(p.Y-y2) < math.Abs(p.Y-y1)
		switch {
		case (nearX1 || nearX2) && (nearY1 || nearY2):
			c.edit = editRectCorner
		case nearX1 || nearX2:
			c.edit = editRectX
		case nearY1 || nearY2:
			c.edit = editRectY
		default:
			return false
		}
	case *eagle.Circle:
		ctr := pt(o.X, o.Y)
		if math.Abs(p.Dist(ctr)-o.Radius.MM()) < p.Dist(ctr) {
			c.edit = editRadius
		} else {
			h.Point = ctr.Add(geom.Pt{X: o.Radius.MM()})
		}
	}
	return true
}

// apply moves (or reshapes) the selected object for the cursor at at.
func (c *moveCmd) apply(e *Editor, h Hit, at geom.Pt) {
	switch c.edit {
	case editNone:
		d := at.Sub(c.grab)
		e.moveHit(h, geom.Translate(d.X, d.Y))
	case editWhole:
		d := at.Sub(c.grab)
		e.transformRef(h.Ref, geom.Translate(d.X, d.Y))
	case editArc:
		w := h.Obj.(*eagle.Wire)
		if cv, ok := curveThrough(pt(w.X1, w.Y1), pt(w.X2, w.Y2), at); ok {
			w.Curve = roundCurve(cv)
		}
	case editRectCorner, editRectX, editRectY:
		r := h.Obj.(*eagle.Rectangle)
		if c.edit != editRectY {
			if c.useX2 {
				r.X2 = coord(at.X)
			} else {
				r.X1 = coord(at.X)
			}
		}
		if c.edit != editRectX {
			if c.useY2 {
				r.Y2 = coord(at.Y)
			} else {
				r.Y1 = coord(at.Y)
			}
		}
		if r.X1 > r.X2 {
			r.X1, r.X2 = r.X2, r.X1
		}
		if r.Y1 > r.Y2 {
			r.Y1, r.Y2 = r.Y2, r.Y1
		}
	case editRadius:
		o := h.Obj.(*eagle.Circle)
		o.Radius = coord(at.Dist(pt(o.X, o.Y)))
	}
}

// curveThrough is the curve (degrees, counterclockwise positive) of the arc
// from a to b through p; false when p lies on the line through a and b.
// (Eagle's boards come out up to 0.08 degrees off this, varying with the
// position: tools/parity research brd-move-ctrl-wire-arcs.)
func curveThrough(a, b, p geom.Pt) (float64, bool) {
	d := 2 * (a.X*(b.Y-p.Y) + b.X*(p.Y-a.Y) + p.X*(a.Y-b.Y))
	if math.Abs(d) < 1e-12 {
		return 0, false
	}
	sq := func(q geom.Pt) float64 { return q.X*q.X + q.Y*q.Y }
	ctr := geom.Pt{
		X: (sq(a)*(b.Y-p.Y) + sq(b)*(p.Y-a.Y) + sq(p)*(a.Y-b.Y)) / d,
		Y: (sq(a)*(p.X-b.X) + sq(b)*(a.X-p.X) + sq(p)*(b.X-a.X)) / d,
	}
	// Eagle keeps the center in its units (1/320000 mm) and measures the
	// curve from there (sch-move-ctrl-arc: 225.23972, not 225.23973).
	ctr = pt(coord(ctr.X), coord(ctr.Y))
	ang := func(q geom.Pt) float64 { return math.Atan2(q.Y-ctr.Y, q.X-ctr.X) }
	norm := func(x float64) float64 {
		for x < 0 {
			x += 2 * math.Pi
		}
		for x >= 2*math.Pi {
			x -= 2 * math.Pi
		}
		return x
	}
	sweep := norm(ang(b) - ang(a))
	if norm(ang(p)-ang(a)) < sweep {
		return sweep * 180 / math.Pi, true
	}
	return -(2*math.Pi - sweep) * 180 / math.Pi, true
}

// movePolygonEdge moves the polygon edge nearest at by d (MOVE taking a
// polygon at an edge; tools/parity brd-move-shift-polygon). In a board
// with Preserve Angles each end of the edge slides along the edge next to
// it, so the edges keep their directions (Eagle: the triangle (10 10)
// (20 10) (20 20) with its bottom edge moved down 5 becomes (5 5) (20 5)
// (20 20)); otherwise the two ends move with the edge.
func (e *Editor) movePolygonEdge(o *eagle.Polygon, at, d geom.Pt) {
	vs := o.Vertexes
	n := len(vs)
	if n < 3 {
		return
	}
	v := func(i int) geom.Pt { return pt(vs[(i+n)%n].X, vs[(i+n)%n].Y) }
	k, best := 0, math.Inf(1)
	for i := range vs {
		if dd := distToSeg(at, v(i), v(i+1)); dd < best {
			k, best = i, dd
		}
	}
	a, b := v(k), v(k+1)
	na, nb := a.Add(d), b.Add(d)
	if e.Kind == Board && !e.Params.MoveFree && vs[k].Curve == 0 {
		dir := b.Sub(a)
		// The end at a slides along the edge before, b along the one after.
		if vs[(k-1+n)%n].Curve == 0 {
			if p, ok := lineMeet(v(k-1), a, na, dir); ok {
				na = p
			}
		}
		if vs[(k+1)%n].Curve == 0 {
			if p, ok := lineMeet(v(k+2), b, nb, dir); ok {
				nb = p
			}
		}
	}
	vs[k].X, vs[k].Y = coord(na.X), coord(na.Y)
	j := (k + 1) % n
	vs[j].X, vs[j].Y = coord(nb.X), coord(nb.Y)
}

// lineMeet is where the line through p and q meets the line through r in
// direction dir; false when they are parallel.
func lineMeet(p, q, r, dir geom.Pt) (geom.Pt, bool) {
	u := q.Sub(p)
	den := u.Cross(dir)
	if math.Abs(den) < 1e-12 {
		return geom.Pt{}, false
	}
	s := r.Sub(p).Cross(dir) / den
	return p.Add(u.Scale(s)), true
}
