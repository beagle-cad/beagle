// Package poly provides polygon boolean operations and offsetting on
// geom.Shape values, using the Clipper library (Boost license) in integer
// coordinates of 10 nm.
package poly

import (
	"math"
	"sort"

	clipper "github.com/ctessum/go.clipper"

	"beagle/internal/geom"
)

// Scale is the number of integer units per millimeter.
const Scale = 1e5

// ArcTolerance is the maximum deviation of offset arcs, in mm.
var ArcTolerance = 0.002

func toPath(c geom.Contour) clipper.Path {
	p := make(clipper.Path, 0, len(c))
	for _, pt := range c {
		p = append(p, clipper.NewIntPoint(clipper.CInt(math.Round(pt.X*Scale)), clipper.CInt(math.Round(pt.Y*Scale))))
	}
	return p
}

func toPaths(s geom.Shape) clipper.Paths {
	ps := make(clipper.Paths, 0, len(s))
	for _, c := range s {
		if len(c) >= 3 {
			ps = append(ps, toPath(c))
		}
	}
	return ps
}

// addSorted adds subject and clip paths by their lowest point, bottom
// first. Clipper keeps its local minima in a list sorted from the top and
// inserts each by walking it; added bottom first, every minimum goes to the
// head, so thousands of obstacles (a pour's) don't take quadratic time.
func addSorted(c *clipper.Clipper, subj, clip clipper.Paths) {
	type item struct {
		p    clipper.Path
		typ  clipper.PolyType
		minY clipper.CInt
	}
	items := make([]item, 0, len(subj)+len(clip))
	for _, ps := range []struct {
		paths clipper.Paths
		typ   clipper.PolyType
	}{{subj, clipper.PtSubject}, {clip, clipper.PtClip}} {
		for _, p := range ps.paths {
			m := p[0].Y
			for _, q := range p[1:] {
				m = min(m, q.Y)
			}
			items = append(items, item{p, ps.typ, m})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].minY < items[j].minY })
	for _, it := range items {
		c.AddPath(it.p, it.typ, true)
	}
}

// sortByMinY orders paths by their lowest point, bottom first.
func sortByMinY(ps clipper.Paths) clipper.Paths {
	m := make([]clipper.CInt, len(ps))
	for i, p := range ps {
		m[i] = p[0].Y
		for _, q := range p[1:] {
			m[i] = min(m[i], q.Y)
		}
	}
	idx := make([]int, len(ps))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return m[idx[a]] < m[idx[b]] })
	out := make(clipper.Paths, len(ps))
	for i, k := range idx {
		out[i] = ps[k]
	}
	return out
}

func fromPath(p clipper.Path) geom.Contour {
	c := make(geom.Contour, len(p))
	for i, pt := range p {
		c[i] = geom.Pt{X: float64(pt.X) / Scale, Y: float64(pt.Y) / Scale}
	}
	return c
}

func fromPaths(ps clipper.Paths) geom.Shape {
	s := make(geom.Shape, 0, len(ps))
	for _, p := range ps {
		if len(p) >= 3 {
			s = append(s, fromPath(p))
		}
	}
	return s
}

func execute(op clipper.ClipType, subj, clip geom.Shape) geom.Shape {
	c := clipper.NewClipper(clipper.IoNone)
	addSorted(c, toPaths(subj), toPaths(clip))
	sol, ok := c.Execute1(op, clipper.PftNonZero, clipper.PftNonZero)
	if !ok {
		return nil
	}
	return fromPaths(sol)
}

// Union merges shapes (nonzero rule) into non-overlapping contours.
func Union(shapes ...geom.Shape) geom.Shape {
	var all geom.Shape
	for _, s := range shapes {
		all = append(all, s...)
	}
	if len(all) == 0 {
		return nil
	}
	return execute(clipper.CtUnion, all, nil)
}

// Difference returns a minus b.
func Difference(a, b geom.Shape) geom.Shape {
	if len(a) == 0 {
		return nil
	}
	if len(b) == 0 {
		return Union(a)
	}
	return execute(clipper.CtDifference, a, b)
}

// Intersection returns the area common to a and b.
func Intersection(a, b geom.Shape) geom.Shape {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	return execute(clipper.CtIntersection, a, b)
}

// Offset grows (delta > 0) or shrinks (delta < 0) a shape by delta mm with
// round corners. The input may overlap itself; it is merged first.
func Offset(s geom.Shape, delta float64) geom.Shape {
	return OffsetTol(s, delta, ArcTolerance)
}

// OffsetTol is Offset with its own arc tolerance (how far the round
// corners' polygons may cut inside the true arcs).
func OffsetTol(s geom.Shape, delta, tol float64) geom.Shape {
	if len(s) == 0 {
		return nil
	}
	co := clipper.NewClipperOffset()
	co.ArcTolerance = tol * Scale
	// Bottom first, as addSorted: the offset paths go into a Clipper in
	// this order.
	co.AddPaths(sortByMinY(toPaths(Union(s))), clipper.JtRound, clipper.EtClosedPolygon)
	return fromPaths(co.Execute(delta * Scale))
}

// Island is one connected piece of a shape: an outer contour and its holes.
type Island struct {
	Outer geom.Contour
	Holes []geom.Contour
}

// Shape returns the island as a shape.
func (i Island) Shape() geom.Shape {
	s := geom.Shape{i.Outer}
	return append(s, i.Holes...)
}

// Islands splits a shape into connected pieces.
func Islands(s geom.Shape) []Island {
	if len(s) == 0 {
		return nil
	}
	c := clipper.NewClipper(clipper.IoNone)
	addSorted(c, toPaths(s), nil)
	tree, ok := c.Execute2(clipper.CtUnion, clipper.PftNonZero, clipper.PftNonZero)
	if !ok {
		return nil
	}
	var out []Island
	var walk func(n *clipper.PolyNode)
	walk = func(n *clipper.PolyNode) {
		for _, ch := range n.Childs() {
			if ch.IsHole() {
				continue
			}
			isl := Island{Outer: fromPath(ch.Contour())}
			for _, h := range ch.Childs() {
				isl.Holes = append(isl.Holes, fromPath(h.Contour()))
				walk(h) // islands inside holes
			}
			out = append(out, isl)
		}
	}
	walk(&tree.PolyNode)
	return out
}

// Area returns the total filled area of a shape (after merging).
func Area(s geom.Shape) float64 {
	a := 0.0
	for _, c := range Union(s) {
		a += c.Area()
	}
	return a
}

// Overlaps reports whether two shapes share any area.
func Overlaps(a, b geom.Shape) bool {
	ab, bb := a.Bounds(), b.Bounds()
	if !ab.Overlaps(bb) {
		return false
	}
	// Only contours whose boxes reach into the other shape's box can
	// fill any of it (a contour winds around no point outside its box),
	// so the rest are left out: a spoke tested against a whole pour would
	// give the clipper the pour's every pad clearance (seconds in Live DRC
	// on large dense boards).
	a, b = within(a, bb), within(b, ab)
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	return Area(Intersection(a, b)) > 1e-9
}

// Boxed is a shape with its contours' boxes worked out once, for testing
// many small shapes against it (a pour's spokes).
type Boxed struct {
	S     geom.Shape
	boxes []geom.Rect
	bb    geom.Rect
}

// Box prepares s for repeated Overlaps tests.
func Box(s geom.Shape) *Boxed {
	x := &Boxed{S: s, boxes: make([]geom.Rect, len(s)), bb: geom.EmptyRect()}
	for i, c := range s {
		x.boxes[i] = geom.Shape{c}.Bounds()
		for _, p := range c {
			x.bb = x.bb.Extend(p)
		}
	}
	return x
}

// Overlaps is Overlaps(x.S, b).
func (x *Boxed) Overlaps(b geom.Shape) bool {
	bb := b.Bounds()
	if !x.bb.Overlaps(bb) {
		return false
	}
	var a geom.Shape
	for i, r := range x.boxes {
		if r.Overlaps(bb) {
			a = append(a, x.S[i])
		}
	}
	if b = within(b, x.bb); len(a) == 0 || len(b) == 0 {
		return false
	}
	return Area(Intersection(a, b)) > 1e-9
}

// within is s without the contours whose boxes miss r.
func within(s geom.Shape, r geom.Rect) geom.Shape {
	var out geom.Shape
	for i, c := range s {
		in := (geom.Shape{c}).Bounds().Overlaps(r)
		switch {
		case in && out != nil:
			out = append(out, c)
		case !in && out == nil:
			out = append(make(geom.Shape, 0, len(s)), s[:i]...)
		}
	}
	if out == nil {
		return s // all kept
	}
	return out
}

// Contains reports whether p is inside s (nonzero rule). Only contours
// whose bounding box contains p are examined.
func Contains(s geom.Shape, p geom.Pt) bool {
	w := 0
	for _, c := range s {
		if len(c) < 3 {
			continue
		}
		minY, maxY := c[0].Y, c[0].Y
		maxX := c[0].X
		for _, q := range c[1:] {
			if q.Y < minY {
				minY = q.Y
			}
			if q.Y > maxY {
				maxY = q.Y
			}
			if q.X > maxX {
				maxX = q.X
			}
		}
		if p.Y < minY || p.Y > maxY || p.X > maxX {
			continue
		}
		for i := range c {
			a, b := c[i], c[(i+1)%len(c)]
			if a.Y <= p.Y {
				if b.Y > p.Y && b.Sub(a).Cross(p.Sub(a)) > 0 {
					w++
				}
			} else if b.Y <= p.Y && b.Sub(a).Cross(p.Sub(a)) < 0 {
				w--
			}
		}
	}
	return w != 0
}

// OffsetMiter grows a shape by delta mm with sharp (mitred) corners, as
// Eagle grows a polygonal obstacle by its clearance. A corner whose miter
// would reach farther than limit*delta is squared off delta from its
// vertex (Eagle: an octagon's 135-degree corners mitred, a square's
// 90-degree ones cut).
func OffsetMiter(s geom.Shape, delta, limit float64) geom.Shape {
	u := Union(s)
	if len(u) == 0 || delta <= 0 {
		return u
	}
	// The grown shape is the shape, a band of width delta outside each
	// edge, and a corner piece at each convex vertex. Union's contours
	// have the filled side on their left.
	parts := geom.Shape(append(geom.Shape(nil), u...))
	out := func(d geom.Pt) geom.Pt { return geom.Pt{X: d.Y, Y: -d.X} }
	for _, ct := range u {
		n := len(ct)
		for i := range ct {
			v, w := ct[i], ct[(i+1)%n]
			if v.Eq(w, 1e-9) {
				continue
			}
			e := out(w.Sub(v).Norm()).Scale(delta)
			parts = append(parts, geom.Contour{v, v.Add(e), w.Add(e), w}.CCW())
		}
		for i := range ct {
			p, v, q := ct[(i+n-1)%n], ct[i], ct[(i+1)%n]
			a, b := v.Sub(p), q.Sub(v)
			if a.Len() < 1e-9 || b.Len() < 1e-9 {
				continue
			}
			a, b = a.Norm(), b.Norm()
			if a.Cross(b) <= 0 {
				continue
			}
			n1, n2 := out(a), out(b)
			m := n1.Add(n2)
			piece := geom.Contour{v, v.Add(n1.Scale(delta))}
			if 2/m.Len() <= limit {
				piece = append(piece, v.Add(m.Scale(2*delta/m.Dot(m))))
			} else {
				u := m.Norm()
				t := delta * (1 - n1.Dot(u)) / a.Dot(u)
				piece = append(piece, v.Add(n1.Scale(delta)).Add(a.Scale(t)), v.Add(n2.Scale(delta)).Sub(b.Scale(t)))
			}
			parts = append(parts, append(piece, v.Add(n2.Scale(delta))).CCW())
		}
	}
	return Union(parts)
}
