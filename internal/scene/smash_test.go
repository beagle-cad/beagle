package scene

import (
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// A mirrored part's smashed texts are on the bottom's layers, as Eagle
// writes them (bNames 26 for >NAME on tNames 25), so that the upgrade of old
// boards keeps a bottom part's name off the top silkscreen.
func TestSmashTextsMirrored(t *testing.T) {
	name := &eagle.Text{Text: ">NAME", Layer: 25, Size: eagle.FromMM(1.778), Ratio: 8}
	value := &eagle.Text{Text: ">VALUE", Layer: 27, Size: eagle.FromMM(1.778), Ratio: 8}
	items := []eagle.Elem{name, value}
	for _, c := range []struct {
		mirror    bool
		name, val int
	}{{false, 25, 27}, {true, 26, 28}} {
		as := SmashTexts(items, geom.Placement(10, 20, c.mirror, 180))
		if len(as) != 2 || as[0].Layer.V != c.name || as[1].Layer.V != c.val {
			t.Errorf("mirror %v: layers %v %v, want %d %d", c.mirror, as[0].Layer, as[1].Layer, c.name, c.val)
		}
	}
}
