package autoroute

import (
	"math/rand"
	"testing"

	"beagle/internal/geom"
)

// TestDelaunay: random points and a grid of points (many on one line and
// on one circle) triangulate into counter clockwise triangles whose
// neighbours agree, none with another point inside its circle, and the
// count Euler's formula gives.
func TestDelaunay(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	var random, lattice []geom.Pt
	for i := 0; i < 2000; i++ {
		random = append(random, geom.Pt{X: rng.Float64() * 100, Y: rng.Float64() * 80})
	}
	for x := 0; x < 40; x++ {
		for y := 0; y < 30; y++ {
			lattice = append(lattice, geom.Pt{X: float64(x) * 2.54, Y: float64(y) * 2.54})
		}
	}
	for name, pts := range map[string][]geom.Pt{"random": random, "lattice": lattice} {
		d := triangulate(pts)
		live := 0
		for ti, tr := range d.tris {
			if tr.dead {
				continue
			}
			live++
			a, b, c := d.pts[tr.v[0]], d.pts[tr.v[1]], d.pts[tr.v[2]]
			if orient(a, b, c) <= 0 {
				t.Fatalf("%s: triangle %d not counter clockwise", name, ti)
			}
			for i, n := range tr.n {
				if n < 0 {
					continue
				}
				back := false
				for _, m := range d.tris[n].n {
					back = back || m == int32(ti)
				}
				if !back {
					t.Fatalf("%s: triangle %d's neighbour %d (edge %d) doesn't point back", name, ti, n, i)
				}
				// Delaunay: the opposite vertex lies outside the circle.
				nr := d.tris[n]
				for _, v := range nr.v {
					if v != tr.v[0] && v != tr.v[1] && v != tr.v[2] {
						if tr.v[0] < d.super && tr.v[1] < d.super && tr.v[2] < d.super && v < d.super &&
							incircle(a, b, c, d.pts[v]) > 1e-6 {
							t.Errorf("%s: triangle %d not Delaunay", name, ti)
						}
					}
				}
			}
		}
		if want := 2*len(pts) + 1; live != want {
			t.Errorf("%s: %d triangles, want %d", name, live, want)
		}
	}
}
