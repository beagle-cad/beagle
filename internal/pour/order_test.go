package pour

import (
	"fmt"
	"testing"

	"beagle/internal/geom"
)

// The obstacles are grown in the same order every time: the clipper's
// output follows the order of its input, and map order changes from run to
// run (a board's copper, the same area, would be written differently from
// one pour to the next, and its Gerbers not be reproducible).
func TestOffsetAllOrder(t *testing.T) {
	groups := map[float64][]geom.Shape{}
	for i := range 8 {
		x := float64(i) * 3
		groups[0.1*float64(i)] = []geom.Shape{{geom.RectShape(x, 0, x+1, 1)}}
	}
	want := fmt.Sprint(offsetAll(groups, 0.2, true))
	for range 20 {
		if got := fmt.Sprint(offsetAll(groups, 0.2, true)); got != want {
			t.Fatal("offsetAll's result changed from one call to the next")
		}
	}
}
