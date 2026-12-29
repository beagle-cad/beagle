package raster

import (
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/scene"
)

// TestModuleMatchesEagle compares module instances (frames, ports with
// their arrows, port and instance names; plain, rotated and mirrored)
// with Eagle's exports of the same sheet (testdata/golden/module, made by
// Eagle from a schematic built with MODULE and PORT).
func TestModuleMatchesEagle(t *testing.T) {
	f, err := eagle.ReadFile("../../testdata/golden/module/module-render.sch")
	if err != nil {
		t.Skip("module golden not present")
	}
	sc := scene.Schematic(f.Eagle, 0)
	for _, c := range []struct {
		layer int
		limit float64
	}{{90, 0.01}, {95, 0.05}} {
		compareGolden(t, sc, "../../testdata/golden/module/module-render.sch."+itoa(c.layer)+".png", []int{c.layer}, c.limit, 2)
	}
}
