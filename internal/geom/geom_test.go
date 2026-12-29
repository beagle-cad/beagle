package geom

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestArcFromChordQuarter(t *testing.T) {
	// A +90 degree curve from (1,0) to (0,1) is the CCW quarter circle
	// around the origin.
	a := ArcFromChord(Pt{1, 0}, Pt{0, 1}, 90)
	if !near(a.C.X, 0) || !near(a.C.Y, 0) || !near(a.R, 1) {
		t.Fatalf("got %+v", a)
	}
	if e := a.End(); !near(e.X, 0) || !near(e.Y, 1) {
		t.Fatalf("end %+v", e)
	}
	// -90 goes clockwise, so the center is on the other side.
	b := ArcFromChord(Pt{1, 0}, Pt{0, 1}, -90)
	if !near(b.C.X, 1) || !near(b.C.Y, 1) {
		t.Fatalf("got %+v", b)
	}
	if e := b.End(); !near(e.X, 0) || !near(e.Y, 1) {
		t.Fatalf("end %+v", e)
	}
}

func TestArcFromChordHalf(t *testing.T) {
	a := ArcFromChord(Pt{-1, 0}, Pt{1, 0}, 180)
	if !near(a.C.X, 0) || !near(a.C.Y, 0) || !near(a.R, 1) {
		t.Fatalf("got %+v", a)
	}
	// CCW from (-1,0) through (0,-1) to (1,0).
	mid := a.Points()[len(a.Points())/2]
	if mid.Y > -0.99 {
		t.Fatalf("expected arc to pass below, mid %+v", mid)
	}
}

func TestPlacement(t *testing.T) {
	p := Placement(10, 20, true, 90).Apply(Pt{1, 0})
	// Rotate 90: (1,0)->(0,1); mirror x: (0,1); translate: (10,21).
	if !near(p.X, 10) || !near(p.Y, 21) {
		t.Fatalf("got %+v", p)
	}
	if !Placement(0, 0, true, 0).Mirrored() {
		t.Fatal("mirror not detected")
	}
}

func TestOctagonRegular(t *testing.T) {
	o := Octagon(2, 2)
	for i := range o {
		j := (i + 1) % len(o)
		if l := o[i].Dist(o[j]); !near(l, 2*(math.Sqrt2-1)) {
			t.Fatalf("edge %d length %g", i, l)
		}
	}
}

func TestRingArea(t *testing.T) {
	Tolerance = 1e-5
	s := Ring(Pt{}, 1, 0.2)
	a := s[0].Area() + s[1].Area()
	want := math.Pi * (1.1*1.1 - 0.9*0.9)
	if math.Abs(a-want)/want > 1e-3 {
		t.Fatalf("area %g want %g", a, want)
	}
}

func TestDashedPolyline(t *testing.T) {
	dashTables["test"] = []dashSample{{1, []float64{2, 2}}}
	d := DashedPolyline([]Pt{{0, 0}, {10, 0}}, "test", 1)
	// 2 on, 2 off over 10 units: dashes at [0,2], [4,6], [8,10].
	if len(d) != 3 {
		t.Fatalf("got %d dashes: %v", len(d), d)
	}
	if !near(d[1][0].X, 4) || !near(d[1][len(d[1])-1].X, 6) {
		t.Fatalf("second dash %v", d[1])
	}
	if s := DashedPolyline([]Pt{{0, 0}, {1, 0}}, "continuous", 1); len(s) != 1 {
		t.Fatal("solid style should be one run")
	}
}
