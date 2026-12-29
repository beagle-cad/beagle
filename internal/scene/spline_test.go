package scene

import (
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func TestSplineItem(t *testing.T) {
	s := eagle.NewSpline()
	s.Width = eagle.FromMM(0.2)
	for _, p := range [][2]float64{{0, 0}, {10, 15}, {20, 15}, {30, 0}} {
		v := eagle.NewVertex()
		v.X, v.Y = eagle.FromMM(p[0]), eagle.FromMM(p[1])
		s.Vertexes = append(s.Vertexes, v)
	}
	pts := SplinePoints(s, geom.Identity)
	if !pts[0].Eq(geom.Pt{}, 1e-9) || !pts[len(pts)-1].Eq(geom.Pt{X: 30}, 1e-9) {
		t.Fatalf("ends %v %v", pts[0], pts[len(pts)-1])
	}
	// The curve passes through the points clicked at t = 1/3 and 2/3.
	mid := pts[len(pts)/2]
	if !mid.Eq(geom.Pt{X: 15, Y: 11.25}, 1e-9) {
		t.Fatalf("middle %v", mid)
	}
	it := splineItem(s, geom.Identity, nil)
	if it.Layer != 20 || len(it.Shape) == 0 || it.Prim == nil {
		t.Fatalf("item %+v", it)
	}
	s.Width = 0
	if it := splineItem(s, geom.Identity, nil); it.Kind != Hairline {
		t.Fatalf("zero width spline is not a hairline")
	}
}
