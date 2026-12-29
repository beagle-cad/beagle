package drc

import (
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// The synthetic boards (testdata/synth) are placed clear of each other and
// of the outline: before routing their only errors are the airwires; after
// Eagle's autorouter (testdata/golden/autoroute/<board>) Beagle's DRC finds
// nothing in Eagle's tracks either.
func TestSynthBoards(t *testing.T) {
	boards, _ := filepath.Glob("../../testdata/synth/*.brd")
	if len(boards) == 0 {
		t.Skip("no synthetic boards")
	}
	for _, p := range boards {
		name := strings.TrimSuffix(filepath.Base(p), ".brd")
		for _, path := range []string{p, filepath.Join("../../testdata/golden/autoroute", name, name+".brd")} {
			f, err := eagle.ReadFile(path)
			if err != nil {
				if path != p {
					continue // no golden for this board
				}
				t.Fatal(err)
			}
			other := map[string]int{}
			for _, e := range Check(f) {
				if e.Code != CodeAirwire {
					other[e.Desc]++
				}
			}
			if len(other) > 0 {
				t.Errorf("%s: %v", path, other)
			}
		}
	}
}
