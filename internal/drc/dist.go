package drc

import (
	"math"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/poly"
	"beagle/internal/scene"
)

// edge is a segment of a shape's outline with its bounds.
type edge struct {
	a, b geom.Pt
	r    geom.Rect
}

func edgesOf(s geom.Shape) []edge {
	var out []edge
	for _, c := range s {
		for i := range c {
			a, b := c[i], c[(i+1)%len(c)]
			r := geom.EmptyRect().Extend(a).Extend(b)
			out = append(out, edge{a, b, r})
		}
	}
	return out
}

// edgeList returns (and caches) the outline edges of an object.
func (o *object) edgeList() []edge {
	if o.edges == nil {
		o.edges = edgesOf(o.shape)
	}
	return o.edges
}

// prim is an object's copper as a segment and a radius where it is one
// exactly: a round pad or via (a point), a long or offset pad, a straight
// signal wire with round ends. Their polygons cut inside the arcs by up to
// geom.Tolerance (2 um) between vertices, which hides near-ties Eagle
// reports (a track 1.1 um too close to a header pin).
type prim struct {
	a, b geom.Pt
	r    float64
}

func (o *object) primOf() (prim, bool) {
	if o.primDone {
		return o.prim, o.primOK
	}
	o.primDone = true
	if w, ok := o.ref.(*eagle.Wire); ok {
		if _, isSig := o.owner.(*eagle.Signal); isSig && w.Curve == 0 && w.Cap != "flat" && w.Width > 0 {
			o.prim = prim{geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}, geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()}, w.Width.MM() / 2}
			o.primOK = true
		}
		return o.prim, o.primOK
	}
	if sp := o.sprim; o.kind == 'P' && sp != nil && (sp.Kind == "long" || sp.Kind == "offset") {
		// A stadium: its straight part with half the width around it
		// (long centered, offset from the drill to one side).
		half := (sp.W - sp.H) / 2
		a, b := geom.Pt{X: -half}, geom.Pt{X: half}
		if sp.Kind == "offset" {
			a, b = geom.Pt{}, geom.Pt{X: 2 * half}
		}
		o.prim, o.primOK = prim{sp.Xf.Apply(a), sp.Xf.Apply(b), sp.H / 2}, true
		return o.prim, o.primOK
	}
	if c, r, ok := discOf(o.shape); ok {
		o.prim, o.primOK = prim{c, c, r}, true
	}
	return o.prim, o.primOK
}

// discOf tells whether a shape is a polygon of a circle (geom.Disc: a
// dozen or more vertices all at one distance from their centre) and gives
// the circle.
func discOf(s geom.Shape) (geom.Pt, float64, bool) {
	if len(s) != 1 || len(s[0]) < 12 {
		return geom.Pt{}, 0, false
	}
	var c geom.Pt
	for _, p := range s[0] {
		c.X += p.X
		c.Y += p.Y
	}
	c = c.Scale(1 / float64(len(s[0])))
	r := s[0][0].Dist(c)
	for _, p := range s[0] {
		if math.Abs(p.Dist(c)-r) > 1e-6 {
			return geom.Pt{}, 0, false
		}
	}
	return c, r, true
}

// fineObject returns an object's copper with its arcs traced to 0.01 um
// where it is a package polygon with curved edges (a USB socket's obround
// shield slots), else the object itself: the scene's arcs cut
// inside by up to geom.Tolerance, which hides near-ties Eagle reports.
func (c *checker) fineObject(o *object) *object {
	pg, ok := o.ref.(*eagle.Polygon)
	el, isEl := o.owner.(*eagle.Element)
	if !ok || !isEl || len(pg.Vertexes) < 3 {
		return o
	}
	curved := false
	for _, v := range pg.Vertexes {
		curved = curved || v.Curve != 0
	}
	if !curved {
		return o
	}
	if f, ok := c.fine[o]; ok {
		return f
	}
	t := scene.ElementPlacement(el)
	vs := pg.Vertexes
	if vs[0].X == vs[len(vs)-1].X && vs[0].Y == vs[len(vs)-1].Y {
		vs = vs[:len(vs)-1]
	}
	var ct geom.Contour
	for i, v := range vs {
		w := vs[(i+1)%len(vs)]
		p := t.Apply(geom.Pt{X: v.X.MM(), Y: v.Y.MM()})
		q := t.Apply(geom.Pt{X: w.X.MM(), Y: w.Y.MM()})
		ct = append(ct, p)
		curve := v.Curve
		if t.Mirrored() {
			curve = -curve
		}
		if curve == 0 {
			continue
		}
		arc := geom.ArcFromChord(p, q, curve)
		step := 2 * math.Acos(1-1e-5/arc.R) * 180 / math.Pi
		n := int(math.Ceil(math.Abs(arc.Sweep) / step))
		for k := 1; k < n; k++ {
			ang := (arc.Start + arc.Sweep*float64(k)/float64(n)) * math.Pi / 180
			ct = append(ct, geom.Pt{X: arc.C.X + arc.R*math.Cos(ang), Y: arc.C.Y + arc.R*math.Sin(ang)})
		}
	}
	sh := geom.Shape{ct.CCW()}
	if w := pg.Width.MM(); w > 0 {
		sh = poly.OffsetTol(sh, w/2, 1e-5)
	}
	f := &object{layer: o.layer, kind: o.kind, signal: o.signal, class: o.class, shape: sh, bounds: sh.Bounds(),
		ref: o.ref, owner: o.owner, at: o.at, primDone: true}
	if c.fine == nil {
		c.fine = map[*object]*object{}
	}
	c.fine[o] = f
	return f
}

// primDist is shapeDist where one or both objects are exact (prim).
func primDist(a, b *object, pa prim, okB bool, pb prim, limit float64) (float64, bool) {
	var d float64
	if okB {
		d = segSegDist(pa.a, pa.b, pb.a, pb.b)
		if segmentsCross(pa.a, pa.b, pb.a, pb.b) {
			d = 0
		}
		d -= pa.r + pb.r
	} else {
		r := geom.EmptyRect().Extend(pa.a).Extend(pa.b).Inflate(pa.r + limit)
		best := limit + pa.r
		for _, e := range b.edgesIn(r) {
			if segmentsCross(pa.a, pa.b, e.a, e.b) {
				return 0, true
			}
			best = math.Min(best, segSegDist(pa.a, pa.b, e.a, e.b))
		}
		if b.bounds.Contains(pa.a) && poly.Contains(b.shape, pa.a) {
			return 0, true
		}
		d = best - pa.r
	}
	if d < 0 {
		return 0, true
	}
	return math.Min(d, limit), false
}

// shapeDist returns the distance between two objects' copper, up to
// limit (larger distances return limit), and whether they overlap.
func shapeDist(a, b *object, limit float64) (float64, bool) {
	if pa, okA := a.primOf(); okA {
		pb, okB := b.primOf()
		return primDist(a, b, pa, okB, pb, limit)
	}
	if pb, okB := b.primOf(); okB {
		return primDist(b, a, pb, false, prim{}, limit)
	}
	fa := a.edgesIn(b.bounds.Inflate(limit))
	fb := b.edgesIn(a.bounds.Inflate(limit))
	best := limit
	for _, x := range fa {
		xr := x.r.Inflate(best)
		for _, y := range fb {
			if !xr.Overlaps(y.r) {
				continue
			}
			if segmentsCross(x.a, x.b, y.a, y.b) {
				return 0, true
			}
			d := segSegDist(x.a, x.b, y.a, y.b)
			if d < best {
				best = d
				xr = x.r.Inflate(best)
			}
		}
	}
	// One inside the other.
	if len(b.shape) > 0 && len(b.shape[0]) > 0 && a.bounds.Contains(b.shape[0][0]) && poly.Contains(a.shape, b.shape[0][0]) {
		return 0, true
	}
	if len(a.shape) > 0 && len(a.shape[0]) > 0 && b.bounds.Contains(a.shape[0][0]) && poly.Contains(b.shape, a.shape[0][0]) {
		return 0, true
	}
	return best, false
}

func cross(o, a, b geom.Pt) float64 { return a.Sub(o).Cross(b.Sub(o)) }

func segmentsCross(p1, p2, q1, q2 geom.Pt) bool {
	d1, d2 := cross(q1, q2, p1), cross(q1, q2, p2)
	d3, d4 := cross(p1, p2, q1), cross(p1, p2, q2)
	return ((d1 > 0 && d2 < 0) || (d1 < 0 && d2 > 0)) && ((d3 > 0 && d4 < 0) || (d3 < 0 && d4 > 0))
}

func segSegDist(a, b, c, d geom.Pt) float64 {
	return math.Min(math.Min(geom.SegmentDist(a, c, d), geom.SegmentDist(b, c, d)),
		math.Min(geom.SegmentDist(c, a, b), geom.SegmentDist(d, a, b)))
}

// edgesIn returns the edges whose bounds overlap r, using a grid index for
// objects with many edges (poured polygons).
func (o *object) edgesIn(r geom.Rect) []edge {
	es := o.edgeList()
	if len(es) <= 64 {
		var out []edge
		for _, e := range es {
			if e.r.Overlaps(r) {
				out = append(out, e)
			}
		}
		return out
	}
	const cell = 1.0
	if o.egrid == nil {
		o.egrid = map[[2]int][]int{}
		for i, e := range es {
			for x := int(math.Floor(e.r.Min.X / cell)); x <= int(math.Floor(e.r.Max.X/cell)); x++ {
				for y := int(math.Floor(e.r.Min.Y / cell)); y <= int(math.Floor(e.r.Max.Y/cell)); y++ {
					o.egrid[[2]int{x, y}] = append(o.egrid[[2]int{x, y}], i)
				}
			}
		}
	}
	seen := map[int]bool{}
	var out []edge
	for x := int(math.Floor(r.Min.X / cell)); x <= int(math.Floor(r.Max.X/cell)); x++ {
		for y := int(math.Floor(r.Min.Y / cell)); y <= int(math.Floor(r.Max.Y/cell)); y++ {
			for _, i := range o.egrid[[2]int{x, y}] {
				if !seen[i] && es[i].r.Overlaps(r) {
					seen[i] = true
					out = append(out, es[i])
				}
			}
		}
	}
	return out
}

func intersectRect(a, b geom.Rect) geom.Rect {
	return geom.Rect{
		Min: geom.Pt{X: math.Max(a.Min.X, b.Min.X), Y: math.Max(a.Min.Y, b.Min.Y)},
		Max: geom.Pt{X: math.Min(a.Max.X, b.Max.X), Y: math.Min(a.Max.Y, b.Max.Y)},
	}
}

// clipTo returns an object's shape cut to a region (whole for small
// objects).
func clipTo(o *object, r geom.Rect) geom.Shape {
	if len(o.edgeList()) <= 64 {
		return o.shape
	}
	r = r.Inflate(0.5)
	box := geom.Shape{geom.Contour{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}}}
	return poly.Intersection(o.shape, box)
}
