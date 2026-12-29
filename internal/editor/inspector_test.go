package editor

import (
	"beagle/internal/testfix"
	"testing"

	"beagle/internal/eagle"
)

// TestBoardInformation checks the Inspector's summary of the pair's
// board with Eagle's.
func TestBoardInformation(t *testing.T) {
	// The routed board Eagle's values are for.
	f, err := eagle.ReadFile(testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"))
	if err != nil {
		t.Skip(err)
	}
	e, err := New(f, testfix.Name("{base}.brd"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, g := range e.BoardInformation() {
		for _, r := range g.Rows {
			got[g.Title+" "+r[0]] = r[1]
		}
	}
	for k, v := range testfix.Pick("TestBoardInformation/values", map[string]string{"Dimensions Width:": "100mm", "Dimensions Height:": "80mm",
		"Elements Total:": "31", "Elements Top:": "29", "Elements Bottom:": "2", "Signals Total:": "33",
		"Signals Airwires:": "52", "Primitives Pads:": "119", "Primitives Vias:": "7", "Primitives Holes:": "0",
		"Primitives Copper Pours:": "2"}) {
		if got[k] != v {
			t.Errorf("%s %q, want %q", k, got[k], v)
		}
	}
}
