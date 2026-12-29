package autoroute

import (
	"math"
	"math/rand"
	"testing"

	"beagle/internal/geom"
)

func TestCapsuleRaster(t *testing.T) {
	g := grid{origin: geom.Pt{X: -1, Y: -2}, step: 0.3, nx: 60, ny: 50}
	rng := rand.New(rand.NewSource(1))
	for k := 0; k < 200; k++ {
		a := geom.Pt{X: rng.Float64() * 15, Y: rng.Float64() * 12}
		b := a
		if k%5 != 0 {
			b = geom.Pt{X: rng.Float64() * 15, Y: rng.Float64() * 12}
		}
		rad := 0.1 + rng.Float64()*1.5
		got := map[int]bool{}
		g.capsule(a, b, rad, func(i int) { got[i] = true })
		for i := 0; i < g.cells(); i++ {
			d := geom.SegmentDist(g.pt(i), a, b)
			if (d <= rad) != got[i] && math.Abs(d-rad) > 1e-9 {
				t.Fatalf("case %d cell %d: dist %.6f rad %.6f got %v", k, i, d, rad, got[i])
			}
		}
	}
}
