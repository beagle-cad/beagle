package editor

import (
	"math"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// Group transforms of polygons (tools/parity group-partial, synth-group-move,
// -mirror, -rotate, -ops). A polygon is handled as its edges (edge i runs
// from vertex i to vertex i+1, with vertex i's curve).
//
//   - Vertices in the group are transformed; the others stay.
//   - Moved (a translation), a straight edge with one end in the group keeps
//     its direction: its other end slides along the straight edge that
//     continues there, when that edge has no end in the group. That edge is
//     changed once only: a second slide on it moves just the sliding edge's
//     end, and the gap is closed by a vertex (Eagle's redundant vertex).
//   - The move is shortened for the polygon so that no slide runs past the
//     far end of the edge it slides on.
//   - Afterwards edges of no length go, and two straight edges in line
//     become one (in the place of the first of them; the closing pair
//     becomes edge 0, starting at the last vertex).

type polyEdge struct {
	a, b    geom.Pt
	curve   float64
	touched bool
}

// groupPolygonXform applies t to the vertices of o marked in in (nil: all).
func groupPolygonXform(o *eagle.Polygon, in []bool, t geom.Xform) {
	n := len(o.Vertexes)
	if n < 2 {
		applyXform(o, t)
		return
	}
	if in == nil {
		applyXform(o, t)
		simplifyPolygon(o)
		return
	}
	es := make([]polyEdge, n)
	for i, v := range o.Vertexes {
		w := o.Vertexes[(i+1)%n]
		es[i] = polyEdge{a: pt(v.X, v.Y), b: pt(w.X, w.Y), curve: v.Curve}
	}
	translation := t.A == 1 && t.E == 1 && t.B == 0 && t.D == 0
	if !translation {
		flip := t.Mirrored()
		for i := range o.Vertexes {
			if in[i] {
				v := o.Vertexes[i]
				xfPoint(t, &v.X, &v.Y)
				if flip {
					v.Curve = -v.Curve
				}
			}
		}
		simplifyPolygon(o)
		return
	}
	d := geom.Pt{X: t.C, Y: t.F}
	// slide describes edge i's slide: its moving end m, far end f (f is
	// vertex fi), the continuing edge c and that edge's other end g.
	type slide struct {
		i, c   int
		farIsA bool // the far end is edge i's a (vertex i)
		f, m   geom.Pt
		g      geom.Pt
	}
	var slides []slide
	for i := range es {
		ia, ib := in[i], in[(i+1)%n]
		if ia == ib {
			continue
		}
		s := slide{i: i, farIsA: ib}
		if s.farIsA {
			s.c, s.f, s.m = (i-1+n)%n, es[i].a, es[i].b
		} else {
			s.c, s.f, s.m = (i+1)%n, es[i].b, es[i].a
		}
		c := es[s.c]
		ci, cj := in[s.c], in[(s.c+1)%n]
		if ci || cj || c.curve != 0 || es[i].curve != 0 || s.c == i {
			s.c = -1
		} else if s.farIsA {
			s.g = c.a // the continuing edge ends at f
		} else {
			s.g = c.b
		}
		slides = append(slides, s)
	}
	// along is how far f moves along c (towards g) for a move of d, per
	// unit of d; ok is false when the edges are in line.
	along := func(s slide) (u geom.Pt, k float64, ok bool) {
		cl := s.g.Sub(s.f)
		l := math.Hypot(cl.X, cl.Y)
		w := s.f.Sub(s.m)
		if l < 1e-9 || math.Hypot(w.X, w.Y) < 1e-9 {
			return geom.Pt{}, 0, false
		}
		u = geom.Pt{X: cl.X / l, Y: cl.Y / l}
		// f + d + λw = f + k u  ->  k (u × w) = d × w.
		den := u.X*w.Y - u.Y*w.X
		if math.Abs(den) < 1e-12 {
			return geom.Pt{}, 0, false
		}
		return u, (d.X*w.Y - d.Y*w.X) / den, true
	}
	scale := 1.0
	for _, s := range slides {
		if s.c < 0 {
			continue
		}
		if _, k, ok := along(s); ok && k > 0 {
			if l := math.Hypot(s.g.X-s.f.X, s.g.Y-s.f.Y); k > l {
				scale = math.Min(scale, l/k)
			}
		}
	}
	d = geom.Pt{X: d.X * scale, Y: d.Y * scale}
	snap := func(p geom.Pt) geom.Pt { return pt(coord(p.X), coord(p.Y)) }
	for i := range es {
		if in[i] {
			es[i].a = snap(es[i].a.Add(d))
		}
		if in[(i+1)%n] {
			es[i].b = snap(es[i].b.Add(d))
		}
	}
	for _, s := range slides {
		if s.c < 0 {
			continue
		}
		u, k, ok := along(s)
		if !ok {
			continue
		}
		f := snap(s.f.Add(geom.Pt{X: u.X * k, Y: u.Y * k})) // d is already shortened
		if s.farIsA {
			es[s.i].a = f
		} else {
			es[s.i].b = f
		}
		c := &es[s.c]
		if c.touched {
			continue
		}
		c.touched = true
		if s.farIsA {
			c.b = f
		} else {
			c.a = f
		}
	}
	es = simplifyEdges(es)
	setPolygonEdges(o, es)
}

// simplifyPolygon drops a polygon's edges of no length and joins straight
// edges in line.
func simplifyPolygon(o *eagle.Polygon) {
	n := len(o.Vertexes)
	if n < 3 {
		return
	}
	es := make([]polyEdge, n)
	for i, v := range o.Vertexes {
		w := o.Vertexes[(i+1)%n]
		es[i] = polyEdge{a: pt(v.X, v.Y), b: pt(w.X, w.Y), curve: v.Curve}
	}
	es2 := simplifyEdges(es)
	if len(es2) == n {
		return
	}
	setPolygonEdges(o, es2)
}

func simplifyEdges(es []polyEdge) []polyEdge {
	eq := func(p, q geom.Pt) bool { return p.Eq(q, 1e-7) }
	var out []polyEdge
	for _, e := range es {
		if !eq(e.a, e.b) {
			out = append(out, e)
		}
	}
	inLine := func(p, q polyEdge) bool {
		if p.curve != 0 || q.curve != 0 || !eq(p.b, q.a) {
			return false
		}
		u, v := p.b.Sub(p.a), q.b.Sub(q.a)
		lu, lv := math.Hypot(u.X, u.Y), math.Hypot(v.X, v.Y)
		cross := (u.X*v.Y - u.Y*v.X) / (lu * lv)
		return math.Abs(cross) < 1e-9 && u.X*v.X+u.Y*v.Y > 0
	}
	for changed := true; changed && len(out) > 3; {
		changed = false
		for i := 0; i+1 < len(out); i++ {
			if inLine(out[i], out[i+1]) {
				out[i].b = out[i+1].b
				out = append(out[:i+1], out[i+2:]...)
				changed = true
				i--
			}
		}
		if len(out) > 3 && inLine(out[len(out)-1], out[0]) {
			out[0].a = out[len(out)-1].a
			out = out[:len(out)-1]
			changed = true
		}
	}
	return out
}

// setPolygonEdges writes edges back as vertices; where an edge does not end
// where the next starts a vertex closes the gap.
func setPolygonEdges(o *eagle.Polygon, es []polyEdge) {
	var vs []*eagle.Vertex
	mk := func(p geom.Pt, curve float64) *eagle.Vertex {
		v := eagle.NewVertex()
		v.X, v.Y, v.Curve = coord(p.X), coord(p.Y), curve
		return v
	}
	for i, e := range es {
		vs = append(vs, mk(e.a, e.curve))
		if next := es[(i+1)%len(es)]; !e.b.Eq(next.a, 1e-7) {
			vs = append(vs, mk(e.b, 0))
		}
	}
	o.Vertexes = vs
}
