package scene

import (
	"beagle/internal/testfix"
	"fmt"
	"sort"
	"testing"

	"beagle/internal/eagle"
)

// TestAirwiresMatchEagle compares the computed ratsnest with the airwires
// Eagle stored in the sample board, as sets of undirected segments.
func TestAirwiresMatchEagle(t *testing.T) {
	// The synthetic board without its tracks and pours: the airwires Eagle
	// stored in synth-base.brd were made with the polygons poured.
	p := testfix.Path("../../sample/{base}.brd")
	if testfix.Synth() {
		p = "../../testdata/parity/base/synth-base-bare.brd"
	}
	f, err := eagle.ReadFile(p)
	if err != nil {
		t.Skip("sample board not present")
	}
	b := f.Drawing.Board
	key := func(a, c [2]eagle.Coord) string {
		p, q := fmt.Sprint(a), fmt.Sprint(c)
		if p > q {
			p, q = q, p
		}
		return p + "-" + q
	}
	want := map[string]int{}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
				want[s.Name+":"+key([2]eagle.Coord{w.X1, w.Y1}, [2]eagle.Coord{w.X2, w.Y2})]++
			}
		}
	}
	sc := Board(f.Eagle, BoardOptions{})
	got := map[string]int{}
	for _, a := range Airwires(b, sc) {
		got[a.Signal.Name+":"+key([2]eagle.Coord{eagle.FromMM(a.A.X), eagle.FromMM(a.A.Y)}, [2]eagle.Coord{eagle.FromMM(a.B.X), eagle.FromMM(a.B.Y)})]++
	}
	// Exact order and direction per signal.
	wantSeq := map[string]string{}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
				wantSeq[s.Name] += fmt.Sprint(w.X1, w.Y1, w.X2, w.Y2) + ";"
			}
		}
	}
	gotSeq := map[string]string{}
	for _, a := range Airwires(b, sc) {
		gotSeq[a.Signal.Name] += fmt.Sprint(eagle.FromMM(a.B.X), eagle.FromMM(a.B.Y), eagle.FromMM(a.A.X), eagle.FromMM(a.A.Y)) + ";"
	}
	same := 0
	for k, v := range wantSeq {
		if gotSeq[k] == v {
			same++
		} else {
			t.Logf("order differs %s:\n  eagle  %s\n  beagle %s", k, v, gotSeq[k])
		}
	}
	t.Logf("%d of %d signals in identical order", same, len(wantSeq))
	var missing, extra []string
	for k, n := range want {
		if got[k] < n {
			missing = append(missing, k)
		}
	}
	for k, n := range got {
		if want[k] < n {
			extra = append(extra, k)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	t.Logf("eagle %d airwires, beagle %d; %d missing, %d extra", len(want), len(got), len(missing), len(extra))
	for i, m := range missing {
		if i < 10 {
			t.Logf("missing %s", m)
		}
	}
	for i, m := range extra {
		if i < 10 {
			t.Logf("extra %s", m)
		}
	}
	if len(missing)+len(extra) > 0 {
		t.Errorf("airwire sets differ")
	}
}
