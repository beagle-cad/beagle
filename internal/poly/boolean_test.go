package poly

import (
	"math"
	"testing"

	"beagle/internal/geom"
)

func rc(x1, y1, x2, y2 float64) geom.Contour { return geom.RectShape(x1, y1, x2, y2) }

// Contains follows the nonzero rule: inside the outer contour, not inside
// a (clockwise) hole, and again inside an island in the hole.
func TestContainsNonzero(t *testing.T) {
	s := geom.Shape{rc(0, 0, 10, 10), rc(2, 2, 8, 8).Reversed(), rc(4, 4, 6, 6)}
	for p, want := range map[geom.Pt]bool{
		{X: 1, Y: 1}: true, {X: 3, Y: 3}: false, {X: 5, Y: 5}: true, {X: 11, Y: 5}: false, {X: 5, Y: -1}: false,
	} {
		if Contains(s, p) != want {
			t.Errorf("Contains %v: %v", p, !want)
		}
	}
	if Contains(geom.Shape{{{X: 0, Y: 0}, {X: 1, Y: 1}}}, geom.Pt{X: 0.5, Y: 0.5}) {
		t.Error("a two-point contour contains nothing")
	}
	isl := Islands(s)
	if len(isl) != 2 {
		t.Fatalf("%d islands, want the ring and the island in its hole", len(isl))
	}
	total := 0.0
	for _, i := range isl {
		total += Area(i.Shape())
	}
	if math.Abs(total-(100-36+4)) > 1e-6 {
		t.Errorf("islands' area %v", total)
	}
}

func TestBooleans(t *testing.T) {
	a, b := geom.Shape{rc(0, 0, 4, 4)}, geom.Shape{rc(2, 2, 6, 6)}
	if v := Area(Union(a, b)); math.Abs(v-28) > 1e-6 {
		t.Errorf("union %v", v)
	}
	if v := Area(Intersection(a, b)); math.Abs(v-4) > 1e-6 {
		t.Errorf("intersection %v", v)
	}
	if v := Area(Difference(a, b)); math.Abs(v-12) > 1e-6 {
		t.Errorf("difference %v", v)
	}
	if Difference(nil, b) != nil || len(Difference(a, nil)) == 0 || Intersection(a, nil) != nil {
		t.Error("empty operands")
	}
	if Overlaps(a, geom.Shape{rc(4, 0, 5, 4)}) {
		t.Error("touching squares overlap")
	}
}

// OffsetMiter: a square grown with a miter limit under sqrt2 gets its
// corners squared off delta from the vertex; with a larger limit sharp
// corners.
func TestOffsetMiter(t *testing.T) {
	s := geom.Shape{rc(0, 0, 2, 2)}
	d := 0.5
	sharp := Area(OffsetMiter(s, d, 2))
	if math.Abs(sharp-9) > 1e-6 {
		t.Errorf("mitred square %v, want 9", sharp)
	}
	cut := Area(OffsetMiter(s, d, 1))
	// Each corner square of d*d loses the triangle beyond the line d
	// from the vertex.
	if !(cut < sharp && cut > 2*2+4*2*d) {
		t.Errorf("squared-off square %v (sharp %v)", cut, sharp)
	}
	round := Area(Offset(s, d))
	if math.Abs(round-(4+4*2*d+math.Pi*d*d)) > 0.01 {
		t.Errorf("round offset %v", round)
	}
	if v := OffsetMiter(s, 0, 2); math.Abs(Area(v)-4) > 1e-9 {
		t.Error("zero delta")
	}
	if OffsetMiter(nil, 1, 2) != nil {
		t.Error("empty shape")
	}
	if v := Area(OffsetTol(s, -0.5, 0.01)); math.Abs(v-1) > 1e-6 {
		t.Errorf("shrunk %v", v)
	}
}
