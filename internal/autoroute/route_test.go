package autoroute

import (
	"testing"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/scene"
	"beagle/internal/testfix"
)

// TestRouteBaselines routes small boards Eagle routes completely and
// checks that Beagle does too, without design rule errors.
func TestRouteBaselines(t *testing.T) {
	for _, name := range []string{"demo2", "singlesided"} {
		path := testfix.Data("../../testdata/golden/autoroute/" + name + "/" + name + ".b#1")
		f, err := eagle.ReadFile(path)
		if err != nil {
			t.Skip("no baseline:", err)
		}
		for _, s := range f.Drawing.Board.Signals.Signals { // RIPUP;
			var items []eagle.Elem
			for _, it := range s.Items {
				switch o := it.(type) {
				case *eagle.Via:
					continue
				case *eagle.Wire:
					if o.Layer <= 16 || o.Layer == 19 {
						continue
					}
				}
				items = append(items, it)
			}
			s.Items = items
		}
		before := map[string]int{}
		for _, e := range drc.Check(f) {
			before[e.Desc]++
		}
		if _, err := Route(f, Options{}); err != nil {
			t.Fatal(err)
		}
		b := f.Drawing.Board
		if n := len(scene.Airwires(b, scene.Board(f.Eagle, scene.BoardOptions{}))); n != 0 {
			t.Errorf("%s: %d airwires left", name, n)
		}
		after := map[string]int{}
		for _, e := range drc.Check(f) {
			after[e.Desc]++
		}
		for d, n := range after {
			if d != "Airwire" && n > before[d] {
				t.Errorf("%s: %d new %s errors", name, n-before[d], d)
			}
		}
	}
}
