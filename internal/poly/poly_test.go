package poly

import (
	"math"
	"testing"

	"beagle/internal/geom"
)

func sq(x1, y1, x2, y2 float64) geom.Shape { return geom.Shape{geom.RectShape(x1, y1, x2, y2)} }

func TestDifferenceMakesHole(t *testing.T) {
	d := Difference(sq(0, 0, 10, 10), sq(4, 4, 6, 6))
	if a := Area(d); math.Abs(a-96) > 1e-6 {
		t.Fatalf("area %g", a)
	}
	isl := Islands(d)
	if len(isl) != 1 || len(isl[0].Holes) != 1 {
		t.Fatalf("islands %d holes %v", len(isl), isl)
	}
}

func TestIslandsSplit(t *testing.T) {
	u := Union(sq(0, 0, 1, 1), sq(5, 5, 6, 6))
	if n := len(Islands(u)); n != 2 {
		t.Fatalf("got %d islands", n)
	}
}

func TestOffsetRound(t *testing.T) {
	o := Offset(sq(0, 0, 10, 10), 1)
	want := 100 + 4*10 + math.Pi
	if a := Area(o); math.Abs(a-want)/want > 1e-3 {
		t.Fatalf("area %g want %g", a, want)
	}
	if a := Area(Offset(sq(0, 0, 10, 10), -1)); math.Abs(a-64) > 1e-3 {
		t.Fatalf("shrunk area %g", a)
	}
}

func TestOverlaps(t *testing.T) {
	if !Overlaps(sq(0, 0, 2, 2), sq(1, 1, 3, 3)) || Overlaps(sq(0, 0, 1, 1), sq(2, 2, 3, 3)) {
		t.Fatal("overlap test wrong")
	}
}
