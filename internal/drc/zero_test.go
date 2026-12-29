package drc_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/editor"
)

// With a distance of 0 in the rules, copper apart is no Overlap: a
// distance measured only up to 0 would read as touching. Two tracks 1.4 mm
// apart whose boxes overlap.
func TestZeroDistanceApart(t *testing.T) {
	f, err := eagle.ReadFile("../../testdata/parity/base/empty.brd")
	if err != nil {
		t.Skip(err)
	}
	e, err := editor.New(f, "")
	if err != nil {
		t.Fatal(err)
	}
	dru := filepath.Join(t.TempDir(), "zero.dru")
	os.WriteFile(dru, []byte("mdWireWire = 0mil\n"), 0o644)
	if err := e.Exec("GRID MM; SET CONFIRM YES; DRC MERGE '" + filepath.ToSlash(dru) + "'; LAYER 1; " +
		"WIRE 'A' 0.2 (0 0) (2 2); WIRE 'B' 0.2 (2 0) (3 1);"); err != nil {
		t.Fatal(err)
	}
	for _, x := range drc.Check(f) {
		if x.Desc == "Overlap" || math.IsNaN(x.At.X) {
			t.Errorf("%s at %v", x.Desc, x.At)
		}
	}
	// Crossing tracks still overlap.
	if err := e.Exec("WIRE 'C' 0.2 (0 2) (2 0);"); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, x := range drc.Check(f) {
		if x.Desc == "Overlap" {
			n++
		}
	}
	if n == 0 {
		t.Error("crossing tracks: no Overlap")
	}
}
