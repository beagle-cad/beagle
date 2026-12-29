package editor

import (
	"path/filepath"
	"testing"

	"beagle/internal/testfix"
)

// GATESWAP exchanges two gates of the same kind (and swap level): gate A
// of IC1 and gate B, both placed, change places.
func TestGateSwap(t *testing.T) {
	e := openBase(t, "empty.sch")
	lib, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/beagle-test.lbr"))
	if err := e.Exec("GRID INCH 0.1; USE '" + filepath.ToSlash(lib) + "'; ADD 7400LSN@beagle-test 'IC1' (1 1); INVOKE IC1 B (3 1);"); err != nil {
		t.Fatal(err)
	}
	where := func() map[string][2]float64 {
		m := map[string][2]float64{}
		for _, in := range e.sheet().Instances.Instances {
			if in.Part == "IC1" {
				m[in.Gate] = [2]float64{in.X.MM(), in.Y.MM()}
			}
		}
		return m
	}
	before := where()
	if len(before) < 2 {
		t.Fatalf("instances %v", before)
	}
	if err := e.Exec("GATESWAP (1 1) (3 1);"); err != nil {
		t.Fatal(err)
	}
	after := where()
	if after["A"] != before["B"] || after["B"] != before["A"] {
		t.Errorf("before %v, after %v", before, after)
	}
	e.Exec("UNDO;")
	if w := where(); w["A"] != before["A"] {
		t.Errorf("UNDO: %v", w)
	}
}
