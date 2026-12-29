package geom

import "math"

// Contour is a closed polygon outline (the last point connects to the
// first). Orientation matters only for nonzero filling: counterclockwise
// contours add coverage, clockwise ones subtract.
type Contour []Pt

// Shape is a set of contours filled with the nonzero winding rule.
type Shape []Contour

// Area returns the signed area (positive for counterclockwise).
func (c Contour) Area() float64 {
	a := 0.0
	for i := range c {
		j := (i + 1) % len(c)
		a += c[i].X*c[j].Y - c[j].X*c[i].Y
	}
	return a / 2
}

// Reversed returns c with the opposite orientation.
func (c Contour) Reversed() Contour {
	r := make(Contour, len(c))
	for i, p := range c {
		r[len(c)-1-i] = p
	}
	return r
}

// CCW returns c oriented counterclockwise.
func (c Contour) CCW() Contour {
	if c.Area() < 0 {
		return c.Reversed()
	}
	return c
}

// Transform applies t to every point, keeping orientation counterclockwise
// for contours that were counterclockwise (mirroring flips orientation).
func (s Shape) Transform(t Xform) Shape {
	out := make(Shape, len(s))
	for i, c := range s {
		n := make(Contour, len(c))
		for j, p := range c {
			n[j] = t.Apply(p)
		}
		if t.Mirrored() {
			n = n.Reversed()
		}
		out[i] = n
	}
	return out
}

// Bounds returns the bounding box of s.
func (s Shape) Bounds() Rect {
	r := EmptyRect()
	for _, c := range s {
		for _, p := range c {
			r = r.Extend(p)
		}
	}
	return r
}

// Tolerance is the maximum chord error, in mm, used when approximating
// curves with line segments.
var Tolerance = 0.002

// arcSteps returns the number of segments for an arc of radius r sweeping
// sweep degrees so that the chord error stays under Tolerance.
func arcSteps(r, sweepDeg float64) int {
	if r <= Tolerance {
		return 4
	}
	// chord error e = r(1-cos(t/2)) -> t = 2 acos(1-e/r)
	t := 2 * math.Acos(1-Tolerance/r)
	n := int(math.Ceil(math.Abs(sweepDeg) * math.Pi / 180 / t))
	if n < 4 {
		n = 4
	}
	if n > 2048 {
		n = 2048
	}
	return n
}

// Arc describes a circular arc.
type Arc struct {
	C     Pt
	R     float64
	Start float64 // degrees
	Sweep float64 // degrees, positive = counterclockwise
}

// ArcFromChord returns the arc from p1 to p2 whose included angle is
// curve degrees, as Eagle wires with a "curve" attribute define it.
// Positive curve bends counterclockwise (the arc runs CCW from p1 to p2).
func ArcFromChord(p1, p2 Pt, curve float64) Arc {
	d := p2.Sub(p1)
	chord := d.Len()
	theta := curve * math.Pi / 180
	r := chord / (2 * math.Abs(math.Sin(theta/2)))
	// Distance from chord midpoint to center along the left normal.
	h := chord / (2 * math.Tan(theta/2))
	m := p1.Add(p2).Scale(0.5)
	n := d.Perp().Norm()
	c := m.Add(n.Scale(h))
	start := math.Atan2(p1.Y-c.Y, p1.X-c.X) * 180 / math.Pi
	return Arc{C: c, R: r, Start: start, Sweep: curve}
}

// circlePt returns the point at angle deg on a circle about c with radius r.
func circlePt(c Pt, r, deg float64) Pt {
	s, co := SinCosDeg(deg)
	return Pt{c.X + r*co, c.Y + r*s}
}

// Points returns the arc as a polyline from start to end.
func (a Arc) Points() []Pt {
	n := arcSteps(a.R, a.Sweep)
	pts := make([]Pt, n+1)
	for i := 0; i <= n; i++ {
		pts[i] = circlePt(a.C, a.R, a.Start+a.Sweep*float64(i)/float64(n))
	}
	return pts
}

// End returns the arc's end point.
func (a Arc) End() Pt { return circlePt(a.C, a.R, a.Start+a.Sweep) }

// Disc returns a filled circle.
func Disc(c Pt, r float64) Contour {
	n := arcSteps(r, 360)
	ct := make(Contour, n)
	for i := 0; i < n; i++ {
		ct[i] = circlePt(c, r, 360*float64(i)/float64(n))
	}
	return ct
}

// Ring returns a circle outline of the given stroke width (an annulus). A
// width of zero yields a filled disc, as Eagle draws zero-width circles.
func Ring(c Pt, r, width float64) Shape {
	if width <= 0 {
		return Shape{Disc(c, r)}
	}
	outer := Disc(c, r+width/2)
	if r-width/2 <= 0 {
		return Shape{outer}
	}
	inner := Disc(c, r-width/2).Reversed()
	return Shape{outer, inner}
}

// Capsule returns a straight stroke from p1 to p2 of the given width with
// round caps (Eagle's normal wire).
func Capsule(p1, p2 Pt, width float64) Contour {
	r := width / 2
	if r <= 0 {
		r = 0.0005 // zero-width wires still draw as hairlines
	}
	d := p2.Sub(p1)
	if d.Len() < 1e-12 {
		return Disc(p1, r)
	}
	ang := math.Atan2(d.Y, d.X) * 180 / math.Pi
	n := arcSteps(r, 180)
	ct := make(Contour, 0, 2*n+2)
	for i := 0; i <= n; i++ {
		ct = append(ct, circlePt(p2, r, ang-90+180*float64(i)/float64(n)))
	}
	for i := 0; i <= n; i++ {
		ct = append(ct, circlePt(p1, r, ang+90+180*float64(i)/float64(n)))
	}
	return ct
}

// FlatStroke returns a straight stroke with square-cut (flat) ends.
func FlatStroke(p1, p2 Pt, width float64) Contour {
	d := p2.Sub(p1).Norm().Perp().Scale(width / 2)
	return Contour{p1.Sub(d), p2.Sub(d), p2.Add(d), p1.Add(d)}.CCW()
}

// ArcStroke returns a curved stroke along a with the given width. Round
// caps add half discs at both ends; flat caps cut the ends radially.
func ArcStroke(a Arc, width float64, round bool) Shape {
	r := width / 2
	if r <= 0 {
		r = 0.0005
	}
	n := arcSteps(a.R+r, a.Sweep)
	ct := make(Contour, 0, 2*n+2)
	for i := 0; i <= n; i++ {
		ct = append(ct, circlePt(a.C, a.R+r, a.Start+a.Sweep*float64(i)/float64(n)))
	}
	inner := math.Max(a.R-r, 0)
	for i := n; i >= 0; i-- {
		ct = append(ct, circlePt(a.C, inner, a.Start+a.Sweep*float64(i)/float64(n)))
	}
	s := Shape{ct.CCW()}
	if round {
		s = append(s, Disc(circlePt(a.C, a.R, a.Start), r), Disc(a.End(), r))
	}
	return s
}

// Wire returns the outline of an Eagle wire: straight or curved, with
// round or flat caps (flat applies to curved wires only, as in Eagle).
func Wire(p1, p2 Pt, width, curve float64, flatCap bool) Shape {
	if curve == 0 {
		return Shape{Capsule(p1, p2, width)}
	}
	return ArcStroke(ArcFromChord(p1, p2, curve), width, !flatCap)
}

// RectShape returns an axis-aligned rectangle.
func RectShape(x1, y1, x2, y2 float64) Contour {
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	return Contour{{x1, y1}, {x2, y1}, {x2, y2}, {x1, y2}}
}

// RoundRect returns a dx by dy rectangle centered at the origin with corner
// radius r (clamped to half the smaller side).
func RoundRect(dx, dy, r float64) Contour {
	hx, hy := dx/2, dy/2
	r = math.Min(r, math.Min(hx, hy))
	if r <= 1e-9 {
		return Contour{{-hx, -hy}, {hx, -hy}, {hx, hy}, {-hx, hy}}
	}
	var ct Contour
	corners := []struct {
		c     Pt
		start float64
	}{
		{Pt{hx - r, -hy + r}, 270}, {Pt{hx - r, hy - r}, 0},
		{Pt{-hx + r, hy - r}, 90}, {Pt{-hx + r, -hy + r}, 180},
	}
	n := arcSteps(r, 90)
	for _, k := range corners {
		for i := 0; i <= n; i++ {
			ct = append(ct, circlePt(k.c, r, k.start+90*float64(i)/float64(n)))
		}
	}
	return ct
}

// Octagon returns a regular octagon with flat-to-flat width d (in x) and
// height h (in y), centered at the origin, with Eagle's 45 degree corners.
func Octagon(w, h float64) Contour {
	// For a regular octagon of flat-to-flat width m the side is m(sqrt2-1),
	// so each corner is cut back by c = m(2-sqrt2)/2 along both edges.
	m := math.Min(w, h)
	c := m / 2 * (2 - math.Sqrt2)
	hx, hy := w/2, h/2
	return Contour{
		{-hx + c, -hy}, {hx - c, -hy}, {hx, -hy + c}, {hx, hy - c},
		{hx - c, hy}, {-hx + c, hy}, {-hx, hy - c}, {-hx, -hy + c},
	}
}

// Stadium returns a w by h rounded-end slot centered at the origin.
func Stadium(w, h float64) Contour {
	if w >= h {
		return Capsule(Pt{-(w - h) / 2, 0}, Pt{(w - h) / 2, 0}, h)
	}
	return Capsule(Pt{0, -(h - w) / 2}, Pt{0, (h - w) / 2}, w)
}

// PolygonOutline expands an Eagle polygon vertex list, where each vertex
// carries the curvature of the edge to the next vertex, into a contour.
func PolygonOutline(pts []Pt, curves []float64) Contour {
	var ct Contour
	for i := range pts {
		j := (i + 1) % len(pts)
		ct = append(ct, pts[i])
		if curves[i] != 0 {
			a := ArcFromChord(pts[i], pts[j], curves[i])
			arc := a.Points()
			ct = append(ct, arc[1:len(arc)-1]...)
		}
	}
	return ct
}

// dashSample is a measured dash pattern (alternating on/off centerline
// lengths in mm, drawn with round caps) for one wire width.
type dashSample struct {
	width float64
	pat   []float64
}

// dashTables holds Eagle's dash patterns measured at several wire widths
// (tools/calib runs). Patterns depend on the width non-linearly; widths in
// between are interpolated, narrower ones use the first entry, and wider
// ones scale the last entry proportionally.
var dashTables = map[string][]dashSample{
	"longdash": {
		{0.1, []float64{2.92, 1.50}},
		{0.254, []float64{2.97, 1.45}},
		{0.6, []float64{3.45, 1.80}},
		{1.0, []float64{6.85, 3.00}},
	},
	"shortdash": {
		{0.254, []float64{1.08, 0.95}},
		{0.6, []float64{1.28, 1.20}},
		{1.0, []float64{2.13, 2.00}},
	},
	"dashdot": {
		{0.254, []float64{2.65, 0.65, 0.17, 0.65}},
		{0.6, []float64{3.45, 1.10, 0.18, 1.10}},
		{1.0, []float64{6.00, 1.85, 0.30, 1.85}},
	},
}

// DashPattern returns the on/off centerline lengths for a style and width,
// or nil for solid lines.
func DashPattern(style string, width float64) []float64 {
	tab, ok := dashTables[style]
	if !ok {
		return nil
	}
	out := make([]float64, len(tab[0].pat))
	switch {
	case width <= tab[0].width:
		copy(out, tab[0].pat)
	case width >= tab[len(tab)-1].width:
		last := tab[len(tab)-1]
		for i, v := range last.pat {
			out[i] = v * width / last.width
		}
	default:
		for i := 0; i+1 < len(tab); i++ {
			a, b := tab[i], tab[i+1]
			if width >= a.width && width <= b.width {
				u := (width - a.width) / (b.width - a.width)
				for k := range out {
					out[k] = a.pat[k] + u*(b.pat[k]-a.pat[k])
				}
			}
		}
	}
	for i := range out {
		if out[i] < 0.01 {
			out[i] = 0.01
		}
	}
	return out
}

// DashedPolyline splits a polyline into its visible dashes for the given
// wire style and width. Solid styles return the input as a single run.
func DashedPolyline(pts []Pt, style string, width float64) [][]Pt {
	pat := DashPattern(style, width)
	if pat == nil || len(pts) < 2 {
		return [][]Pt{pts}
	}
	var out [][]Pt
	var cur []Pt
	idx, left, on := 0, pat[0], true
	if on {
		cur = []Pt{pts[0]}
	}
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		seg := b.Sub(a)
		l := seg.Len()
		pos := 0.0
		for l-pos > left {
			pos += left
			p := a.Add(seg.Scale(pos / l))
			if on {
				cur = append(cur, p)
				out = append(out, cur)
				cur = nil
			} else {
				cur = []Pt{p}
			}
			on = !on
			idx = (idx + 1) % len(pat)
			left = pat[idx]
		}
		left -= l - pos
		if on {
			cur = append(cur, b)
		}
	}
	if on && len(cur) > 1 {
		out = append(out, cur)
	}
	return out
}

// StrokePolyline strokes a polyline with round joins and caps.
func StrokePolyline(pts []Pt, width float64) Shape {
	var s Shape
	for i := 0; i+1 < len(pts); i++ {
		s = append(s, Capsule(pts[i], pts[i+1], width))
	}
	if len(pts) == 1 {
		s = append(s, Disc(pts[0], width/2))
	}
	return s
}

// SegmentDist returns the distance from p to the segment a-b.
func SegmentDist(p, a, b Pt) float64 {
	d := b.Sub(a)
	l2 := d.Dot(d)
	if l2 == 0 {
		return p.Dist(a)
	}
	t := p.Sub(a).Dot(d) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return p.Dist(a.Add(d.Scale(t)))
}
