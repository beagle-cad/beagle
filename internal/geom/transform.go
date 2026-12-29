// Package geom holds 2D geometry for Beagle: points, affine transforms that
// follow Eagle's placement rules, and shape primitives.
//
// All coordinates are float64 millimeters unless noted. The file layer
// (package eagle) stores integer internal units; conversion happens at the
// model boundary.
package geom

import "math"

// Pt is a 2D point or vector.
type Pt struct{ X, Y float64 }

func (p Pt) Add(q Pt) Pt        { return Pt{p.X + q.X, p.Y + q.Y} }
func (p Pt) Sub(q Pt) Pt        { return Pt{p.X - q.X, p.Y - q.Y} }
func (p Pt) Scale(s float64) Pt { return Pt{p.X * s, p.Y * s} }
func (p Pt) Dot(q Pt) float64   { return p.X*q.X + p.Y*q.Y }
func (p Pt) Cross(q Pt) float64 { return p.X*q.Y - p.Y*q.X }
func (p Pt) Len() float64       { return math.Hypot(p.X, p.Y) }
func (p Pt) Dist(q Pt) float64  { return p.Sub(q).Len() }
func (p Pt) Perp() Pt           { return Pt{-p.Y, p.X} }
func (p Pt) Eq(q Pt, eps float64) bool {
	return math.Abs(p.X-q.X) <= eps && math.Abs(p.Y-q.Y) <= eps
}

// Norm returns p scaled to unit length (or zero).
func (p Pt) Norm() Pt {
	l := p.Len()
	if l == 0 {
		return Pt{}
	}
	return p.Scale(1 / l)
}

// Xform is an affine transform: x' = A*x + B*y + C, y' = D*x + E*y + F.
type Xform struct{ A, B, C, D, E, F float64 }

// Identity is the identity transform.
var Identity = Xform{A: 1, E: 1}

// Apply transforms p.
func (t Xform) Apply(p Pt) Pt {
	return Pt{t.A*p.X + t.B*p.Y + t.C, t.D*p.X + t.E*p.Y + t.F}
}

// ApplyVec transforms a direction (ignores translation).
func (t Xform) ApplyVec(p Pt) Pt {
	return Pt{t.A*p.X + t.B*p.Y, t.D*p.X + t.E*p.Y}
}

// Then returns the transform that applies t first, then u.
func (t Xform) Then(u Xform) Xform {
	return Xform{
		A: u.A*t.A + u.B*t.D, B: u.A*t.B + u.B*t.E, C: u.A*t.C + u.B*t.F + u.C,
		D: u.D*t.A + u.E*t.D, E: u.D*t.B + u.E*t.E, F: u.D*t.C + u.E*t.F + u.F,
	}
}

// Det is the determinant; negative means the transform mirrors.
func (t Xform) Det() float64 { return t.A*t.E - t.B*t.D }

// Mirrored reports whether t flips orientation.
func (t Xform) Mirrored() bool { return t.Det() < 0 }

// ScaleFactor returns the uniform scale of t.
func (t Xform) ScaleFactor() float64 { return math.Sqrt(math.Abs(t.Det())) }

// Angle returns the rotation angle of t in degrees, in [0, 360), measured
// after removing any mirroring about the y axis.
func (t Xform) Angle() float64 {
	a, d := t.A, t.D
	if t.Mirrored() {
		a = -a
		d = -d
	}
	deg := math.Atan2(d, a) * 180 / math.Pi
	return NormDeg(deg)
}

// Translate returns a translation.
func Translate(dx, dy float64) Xform { return Xform{A: 1, C: dx, E: 1, F: dy} }

// Rotate returns a rotation by deg degrees counterclockwise about the origin.
// Multiples of 90 degrees are exact.
func Rotate(deg float64) Xform {
	s, c := SinCosDeg(deg)
	return Xform{A: c, B: -s, D: s, E: c}
}

// MirrorX mirrors about the y axis (x -> -x), as Eagle's M flag does.
var MirrorX = Xform{A: -1, E: 1}

// Placement returns Eagle's transform for an object placed at (x, y) with
// the given mirror flag and angle: rotate first, then mirror about the y
// axis, then move (an element at MR270 has its local +x pad at -y). This
// is how elements, instances, pads and texts are oriented.
func Placement(x, y float64, mirror bool, angle float64) Xform {
	t := Rotate(angle)
	if mirror {
		t = t.Then(MirrorX)
	}
	return t.Then(Translate(x, y))
}

// Orientation decomposes the linear part of t as Eagle orientations do:
// a rotation by angle followed by an optional mirror about the y axis.
func (t Xform) Orientation() (mirror bool, angle float64) {
	if t.Mirrored() {
		return true, NormDeg(math.Atan2(t.D, -t.A) * 180 / math.Pi)
	}
	return false, NormDeg(math.Atan2(t.D, t.A) * 180 / math.Pi)
}

// SinCosDeg returns sin and cos of deg degrees, exact for multiples of 90.
func SinCosDeg(deg float64) (float64, float64) {
	d := NormDeg(deg)
	switch d {
	case 0:
		return 0, 1
	case 90:
		return 1, 0
	case 180:
		return 0, -1
	case 270:
		return -1, 0
	}
	r := d * math.Pi / 180
	return math.Sin(r), math.Cos(r)
}

// NormDeg maps an angle into [0, 360).
func NormDeg(d float64) float64 {
	d = math.Mod(d, 360)
	if d < 0 {
		d += 360
	}
	if d >= 360 {
		d -= 360
	}
	return d
}

// Rect is an axis-aligned bounding box.
type Rect struct{ Min, Max Pt }

// EmptyRect is a rect that any Extend call will replace.
func EmptyRect() Rect {
	return Rect{Pt{math.Inf(1), math.Inf(1)}, Pt{math.Inf(-1), math.Inf(-1)}}
}

// Empty reports whether r contains nothing.
func (r Rect) Empty() bool { return r.Min.X > r.Max.X || r.Min.Y > r.Max.Y }

// Extend grows r to include p.
func (r Rect) Extend(p Pt) Rect {
	return Rect{
		Pt{math.Min(r.Min.X, p.X), math.Min(r.Min.Y, p.Y)},
		Pt{math.Max(r.Max.X, p.X), math.Max(r.Max.Y, p.Y)},
	}
}

// Union returns the bounding box of r and s.
func (r Rect) Union(s Rect) Rect {
	if s.Empty() {
		return r
	}
	return r.Extend(s.Min).Extend(s.Max)
}

// Inflate grows r by d on every side.
func (r Rect) Inflate(d float64) Rect {
	if r.Empty() {
		return r
	}
	return Rect{Pt{r.Min.X - d, r.Min.Y - d}, Pt{r.Max.X + d, r.Max.Y + d}}
}

// W and H are the width and height.
func (r Rect) W() float64 { return r.Max.X - r.Min.X }
func (r Rect) H() float64 { return r.Max.Y - r.Min.Y }

// Center returns the center point.
func (r Rect) Center() Pt { return Pt{(r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2} }

// Contains reports whether p is inside r.
func (r Rect) Contains(p Pt) bool {
	return p.X >= r.Min.X && p.X <= r.Max.X && p.Y >= r.Min.Y && p.Y <= r.Max.Y
}

// Overlaps reports whether r and s intersect.
func (r Rect) Overlaps(s Rect) bool {
	return r.Min.X <= s.Max.X && s.Min.X <= r.Max.X && r.Min.Y <= s.Max.Y && s.Min.Y <= r.Max.Y
}

// unitsPerMM is Eagle's internal resolution.
const unitsPerMM = 320000

// ApplyTrunc transforms p as Eagle does with integer coordinates: the
// rotated offset is rounded down (toward -inf) to a whole internal unit, then
// the (exact) translation is added. Offsets that are integral within
// floating point noise are rounded instead.
func (t Xform) ApplyTrunc(p Pt) Pt {
	v := t.ApplyVec(p)
	q := func(mm float64) float64 {
		u := mm * unitsPerMM
		if r := math.Round(u); math.Abs(u-r) < 1e-4 {
			return r / unitsPerMM
		}
		return math.Floor(u) / unitsPerMM
	}
	return Pt{q(v.X) + t.C, q(v.Y) + t.F}
}
