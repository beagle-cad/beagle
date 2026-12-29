package render

import (
	"math"
	"testing"

	"beagle/internal/geom"
)

// The view: Fit shows a rectangle with a margin; zooming keeps the point
// under the mouse; panning moves with the mouse; a flipped view mirrors x.
func TestViewMath(t *testing.T) {
	c := &Canvas{w: 800, h: 600}
	c.Fit(geom.Rect{Min: geom.Pt{X: 0, Y: 0}, Max: geom.Pt{X: 100, Y: 50}}, 800, 600)
	if c.Center != (geom.Pt{X: 50, Y: 25}) || math.Abs(c.Scale-0.95*8) > 1e-12 {
		t.Fatalf("fit: center %v scale %v", c.Center, c.Scale)
	}
	before := *c
	c.Fit(geom.EmptyRect(), 800, 600)
	c.Fit(geom.Rect{Max: geom.Pt{X: 1, Y: 1}}, 0, 600)
	if c.Center != before.Center || c.Scale != before.Scale {
		t.Error("an empty rectangle or area changed the view")
	}
	// The centre pixel is the centre; y grows down on screen.
	if p := c.ScreenToWorld(400, 300); !p.Eq(geom.Pt{X: 50, Y: 25}, 1e-12) {
		t.Errorf("centre %v", p)
	}
	if p := c.ScreenToWorld(400, 0); p.Y <= 25 {
		t.Errorf("top of the canvas %v", p)
	}
	for _, flip := range []bool{false, true} {
		c.Flip = flip
		p := c.ScreenToWorld(123, 456)
		if x := c.WorldX(p.X); math.Abs(x-123) > 1e-9 {
			t.Errorf("flip %v: WorldX back %v", flip, x)
		}
		c.ZoomAt(123, 456, 2.5)
		if q := c.ScreenToWorld(123, 456); !q.Eq(p, 1e-9) {
			t.Errorf("flip %v: zoom moved the point under the mouse %v -> %v", flip, p, q)
		}
		// Panning by the mouse's move keeps the world point under it.
		c.Pan(30, -20)
		if q := c.ScreenToWorld(153, 436); !q.Eq(p, 1e-9) {
			t.Errorf("flip %v: pan %v -> %v", flip, p, q)
		}
	}
	c.Flip = true
	l, r := c.ScreenToWorld(0, 300), c.ScreenToWorld(800, 300)
	if l.X <= r.X {
		t.Error("flipped: x grows to the left")
	}
}
