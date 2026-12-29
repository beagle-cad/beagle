package poly

import (
	"testing"

	"beagle/internal/geom"
)

// Overlaps and Boxed.Overlaps leave out the contours whose boxes miss the
// other shape's; they answer as the clipper does on the whole shapes: a
// probe in a hole of a pour touches nothing, one across a hole's edge or
// in the copper does.
func TestOverlapsFiltered(t *testing.T) {
	var holes geom.Shape
	for x := 1.0; x < 20; x += 3 {
		for y := 1.0; y < 20; y += 3 {
			holes = append(holes, geom.RectShape(x, y, x+1.5, y+1.5))
		}
	}
	plate := Difference(sq(0, 0, 21, 21), holes)
	if len(plate) < 2 {
		t.Fatalf("plate: %d contours", len(plate))
	}
	boxed := Box(plate)
	n, hit := 0, 0
	for x := -1.0; x < 22; x += 0.37 {
		for y := -1.0; y < 22; y += 0.41 {
			for _, d := range []float64{0.2, 0.9, 2.5} {
				probe := sq(x, y, x+d, y+d)
				want := Area(Intersection(plate, probe)) > 1e-9
				if got := Overlaps(plate, probe); got != want {
					t.Fatalf("Overlaps(plate, %v) = %v, want %v", probe, got, want)
				}
				if got := Overlaps(probe, plate); got != want {
					t.Fatalf("Overlaps(%v, plate) = %v, want %v", probe, got, want)
				}
				if got := boxed.Overlaps(probe); got != want {
					t.Fatalf("Box(plate).Overlaps(%v) = %v, want %v", probe, got, want)
				}
				n++
				if want {
					hit++
				}
			}
		}
	}
	if hit == 0 || hit == n {
		t.Fatalf("%d of %d probes overlap: the test tells nothing", hit, n)
	}
}
