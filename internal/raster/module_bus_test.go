package raster

import (
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/scene"
)

// TestModuleBusPortsMatchEagle compares bus ports (drawn as wide as a bus,
// with thin arrows) and net ports of plain and rotated instances with
// Eagle's exports of the same sheet (testdata/golden/module/module-bus.sch,
// made by Eagle with PORT on bus names).
func TestModuleBusPortsMatchEagle(t *testing.T) {
	f, err := eagle.ReadFile("../../testdata/golden/module/module-bus.sch")
	if err != nil {
		t.Skip("module golden not present")
	}
	sc := scene.Schematic(f.Eagle, 0)
	for _, c := range []struct {
		layer int
		limit float64
	}{{90, 0.01}, {95, 0.05}} {
		compareGolden(t, sc, "../../testdata/golden/module/module-bus.sch."+itoa(c.layer)+".png", []int{c.layer}, c.limit, 2)
	}
}
