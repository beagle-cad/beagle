package autoroute

import (
	"path/filepath"
	"testing"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/scene"
	"beagle/internal/testfix"
)

// ripupAll removes the tracks, vias and airwires of every signal (and
// the polygons: planes are added after routing).
func ripupAll(f *eagle.File) {
	for _, s := range f.Drawing.Board.Signals.Signals {
		var items []eagle.Elem
		for _, it := range s.Items {
			switch it.(type) {
			case *eagle.Via, *eagle.Wire, *eagle.Polygon:
				continue
			}
			items = append(items, it)
		}
		s.Items = items
	}
}

// drcErrors returns the DRC's clearance, overlap, width, drill and
// dimension errors (not airwires).
func drcErrors(f *eagle.File) []drc.Error {
	var out []drc.Error
	for _, e := range drc.Check(f) {
		if e.Type != drc.TypeAirwire {
			out = append(out, e)
		}
	}
	return out
}

func TestQuickPair(t *testing.T) {
	f, err := eagle.ReadFile(testfix.Data("../../testdata/parity/base/pair.brd"))
	if err != nil {
		t.Skip(err)
	}
	res, err := Quick(f, QuickOptions{Signals: []string{"N$1", "GND"}, Layer: 1})
	if err != nil {
		t.Fatal(err)
	}
	if res.Routed != 2 || res.Failed != 0 {
		t.Fatalf("routed %d, failed %d", res.Routed, res.Failed)
	}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	if aw := scene.Airwires(f.Drawing.Board, sc); len(aw) != 0 {
		t.Errorf("%d airwires left", len(aw))
	}
	for _, e := range drcErrors(f) {
		t.Errorf("DRC: %s at %v", e.Desc, e.At)
	}
	// N$1 is a straight run between two pads on one row.
	for _, s := range f.Drawing.Board.Signals.Signals {
		if s.Name != "N$1" {
			continue
		}
		n := 0
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer == 1 {
				n++
				if w.Width != eagle.FromMM(0.1524) {
					t.Errorf("width %v", w.Width.MM())
				}
			}
		}
		if n != 1 {
			t.Errorf("N$1: %d wires, want one straight wire", n)
		}
	}
}

func TestQuickSampleBoards(t *testing.T) {
	checkQuickBoard(t, "../../sample/{base}.brd")
}

// checkQuickBoard routes a whole board with Quick on Top: no new design
// rule errors.
func checkQuickBoard(t *testing.T, path string) {
	t.Helper()
	if testing.Short() {
		t.Skip("slow")
	}
	path = testfix.Path(path)
	name := filepath.Base(path)
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Skip(err)
	}
	ripupAll(f)
	before := len(drcErrors(f))
	var names []string
	for _, s := range f.Drawing.Board.Signals.Signals {
		names = append(names, s.Name)
	}
	res, err := Quick(f, QuickOptions{Signals: names, Layer: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: routed %d, failed %d", name, res.Routed, res.Failed)
	errs := drcErrors(f)
	if len(errs) > before {
		for i, e := range errs {
			if i < 20 {
				t.Errorf("%s DRC: %s layer %d at %v", name, e.Desc, e.Layer, e.At)
			}
		}
		t.Errorf("%s: %d DRC errors, %d before routing", name, len(errs), before)
	}
}
