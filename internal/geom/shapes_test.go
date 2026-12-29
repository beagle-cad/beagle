package geom

import (
	"math"
	"testing"
)

func approx(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func shapeArea(s Shape) float64 {
	a := 0.0
	for _, c := range s {
		a += c.Area()
	}
	return a
}

// Eagle's orientations: Placement and Orientation are inverse for every
// 45 degree step, mirrored or not; an element at MR270 has its local +x
// pad at -y (turned to -y, the mirror keeps x 0).
func TestPlacementOrientation(t *testing.T) {
	for _, m := range []bool{false, true} {
		for a := 0.0; a < 360; a += 45 {
			x := Placement(3, -2, m, a)
			gm, ga := x.Orientation()
			if gm != m || !approx(ga, a, 1e-9) {
				t.Errorf("M%v R%v: back %v %v", m, a, gm, ga)
			}
			if x.Mirrored() != m || !approx(x.ScaleFactor(), 1, 1e-12) {
				t.Errorf("M%v R%v: mirrored %v scale %v", m, a, x.Mirrored(), x.ScaleFactor())
			}
			if !m && !approx(x.Angle(), a, 1e-9) {
				t.Errorf("R%v: Angle %v", a, x.Angle())
			}
			if p := x.Apply(Pt{}); !p.Eq(Pt{3, -2}, 1e-12) {
				t.Errorf("origin goes to %v", p)
			}
		}
	}
	if p := Placement(0, 0, true, 270).ApplyVec(Pt{1, 0}); !p.Eq(Pt{0, -1}, 1e-12) {
		t.Errorf("MR270 +x -> %v, want -y", p)
	}
	if p := Placement(0, 0, true, 0).ApplyVec(Pt{1, 0}); !p.Eq(Pt{-1, 0}, 1e-12) {
		t.Errorf("MR0 +x -> %v, want -x", p)
	}
	// Then: rotating by 90 twice is 180.
	if p := Rotate(90).Then(Rotate(90)).Apply(Pt{1, 0}); !p.Eq(Pt{-1, 0}, 0) {
		t.Errorf("R90 then R90: %v", p)
	}
	if NormDeg(-90) != 270 || NormDeg(720) != 0 || NormDeg(359.5) != 359.5 {
		t.Error("NormDeg")
	}
}

// ApplyTrunc rounds a rotated offset down to a whole internal unit
// (1/320000 mm), keeping offsets that are whole within noise.
func TestApplyTrunc(t *testing.T) {
	u := 1.0 / unitsPerMM
	x := Translate(10, 20)
	if p := x.ApplyTrunc(Pt{0.5 * u, -0.5 * u}); !p.Eq(Pt{10, 20 - u}, 1e-12) {
		t.Errorf("half units: %v", p)
	}
	if p := x.ApplyTrunc(Pt{3*u + 1e-13, 0}); !p.Eq(Pt{10 + 3*u, 20}, 1e-12) {
		t.Errorf("whole within noise: %v", p)
	}
	// R45 of (1 0): 0.7071067811... mm, floored to a unit.
	p := Rotate(45).ApplyTrunc(Pt{1, 0})
	if f := p.X * unitsPerMM; math.Abs(f-math.Round(f)) > 1e-6 || p.X > math.Sqrt2/2 || math.Sqrt2/2-p.X >= u {
		t.Errorf("R45: %v", p)
	}
}

func TestRect(t *testing.T) {
	r := EmptyRect()
	if !r.Empty() || r.Inflate(1) != r {
		t.Error("empty")
	}
	r = r.Extend(Pt{1, 2}).Extend(Pt{-1, 5})
	if r.W() != 2 || r.H() != 3 || r.Center() != (Pt{0, 3.5}) {
		t.Errorf("rect %v", r)
	}
	if !r.Contains(Pt{0, 2}) || r.Contains(Pt{0, 1.9}) {
		t.Error("contains")
	}
	s := Rect{Pt{1, 5}, Pt{3, 6}}
	if !r.Overlaps(s) || r.Overlaps(Rect{Pt{1.1, 0}, Pt{2, 1}}) {
		t.Error("overlaps (touching counts)")
	}
	if u := r.Union(s); u != (Rect{Pt{-1, 2}, Pt{3, 6}}) || r.Union(EmptyRect()) != r {
		t.Errorf("union %v", u)
	}
	if g := r.Inflate(0.5); g != (Rect{Pt{-1.5, 1.5}, Pt{1.5, 5.5}}) {
		t.Errorf("inflate %v", g)
	}
}

// The outlines' areas against their formulas (within the arc
// approximation).
func TestShapeAreas(t *testing.T) {
	r, l := 0.5, 4.0
	if a := Capsule(Pt{0, 0}, Pt{l, 0}, 2*r).Area(); !approx(a, math.Pi*r*r+2*r*l, 0.01) {
		t.Errorf("capsule %v", a)
	}
	if a := Capsule(Pt{1, 1}, Pt{1, 1}, 2*r).Area(); !approx(a, math.Pi*r*r, 0.01) {
		t.Errorf("dot %v", a)
	}
	if a := Capsule(Pt{0, 0}, Pt{1, 0}, 0).Area(); a <= 0 || a > 0.002 {
		t.Errorf("hairline %v", a)
	}
	if a := FlatStroke(Pt{0, 0}, Pt{0, 3}, 0.4).Area(); !approx(a, 1.2, 1e-12) {
		t.Errorf("flat stroke %v", a)
	}
	if a := RectShape(3, 4, 1, 1).Area(); !approx(a, 6, 1e-12) {
		t.Errorf("rect %v", a)
	}
	rr := 0.3
	if a := RoundRect(2, 1, rr).Area(); !approx(a, 2-(4-math.Pi)*rr*rr, 0.005) {
		t.Errorf("round rect %v", a)
	}
	if a := RoundRect(2, 1, 0).Area(); !approx(a, 2, 1e-12) {
		t.Errorf("sharp rect %v", a)
	}
	if a, b := RoundRect(2, 1, 5).Area(), Stadium(2, 1).Area(); !approx(a, b, 0.01) {
		t.Errorf("radius clamped to a stadium: %v vs %v", a, b)
	}
	if a := Stadium(1, 3).Area(); !approx(a, math.Pi*0.25+2, 0.01) {
		t.Errorf("upright stadium %v", a)
	}
	m := 2.0
	if a := Octagon(m, m).Area(); !approx(a, 2*(math.Sqrt2-1)*m*m, 1e-9) {
		t.Errorf("octagon %v", a)
	}
	// A half-turn arc stroke: half an annulus plus, with round caps, the
	// two end discs overlapping it (counted twice by shapeArea).
	arc := ArcFromChord(Pt{-1, 0}, Pt{1, 0}, 180)
	flat := shapeArea(ArcStroke(arc, 0.2, false))
	if want := math.Pi / 2 * (1.1*1.1 - 0.9*0.9); !approx(flat, want, 0.01) {
		t.Errorf("flat arc stroke %v, want %v", flat, want)
	}
	if round := shapeArea(ArcStroke(arc, 0.2, true)); !approx(round-flat, 2*math.Pi*0.01, 0.005) {
		t.Errorf("round caps add %v", round-flat)
	}
	if w := Wire(Pt{0, 0}, Pt{2, 0}, 0.2, 0, false); len(w) != 1 {
		t.Errorf("straight wire: %d contours", len(w))
	}
	if w := Wire(Pt{-1, 0}, Pt{1, 0}, 0.2, 180, true); !approx(shapeArea(w), flat, 1e-9) {
		t.Error("curved wire with flat caps")
	}
	if s := StrokePolyline([]Pt{{0, 0}, {1, 0}, {1, 1}}, 0.2); len(s) != 2 {
		t.Errorf("polyline %d pieces", len(s))
	}
	if s := StrokePolyline([]Pt{{0, 0}}, 0.2); len(s) != 1 || !approx(s[0].Area(), math.Pi*0.01, 0.001) {
		t.Error("one-point polyline: a dot")
	}
	// A polygon outline: a square with one edge bulged a half circle.
	o := PolygonOutline([]Pt{{0, 0}, {2, 0}, {2, 2}, {0, 2}}, []float64{0, 0, 0, 180})
	if a := math.Abs(o.Area()); !approx(a, 4+math.Pi/2, 0.01) && !approx(a, 4-math.Pi/2, 0.01) {
		t.Errorf("bulged square %v", a)
	}
}

func TestContoursAndTransforms(t *testing.T) {
	cw := Contour{{0, 0}, {0, 1}, {1, 1}, {1, 0}}
	if cw.Area() >= 0 || cw.CCW().Area() <= 0 || cw.Reversed().Area() != -cw.Area() {
		t.Error("orientation")
	}
	// A mirror keeps contours counterclockwise.
	s := Shape{cw.CCW()}.Transform(MirrorX)
	if s[0].Area() <= 0 {
		t.Error("mirrored contour turned clockwise")
	}
	if b := s.Bounds(); b != (Rect{Pt{-1, 0}, Pt{0, 1}}) {
		t.Errorf("bounds %v", b)
	}
	if d := SegmentDist(Pt{1, 1}, Pt{0, 0}, Pt{2, 0}); d != 1 {
		t.Errorf("to the middle %v", d)
	}
	if d := SegmentDist(Pt{3, 0}, Pt{0, 0}, Pt{2, 0}); d != 1 {
		t.Errorf("past the end %v", d)
	}
	if d := SegmentDist(Pt{0, 2}, Pt{0, 0}, Pt{0, 0}); d != 2 {
		t.Errorf("to a point %v", d)
	}
	p, q := Pt{1, 2}, Pt{3, -1}
	if p.Dot(q) != 1 || p.Cross(q) != -7 || p.Perp() != (Pt{-2, 1}) || (Pt{}).Norm() != (Pt{}) {
		t.Error("vector ops")
	}
}
