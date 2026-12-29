package editor

import (
	"path/filepath"
	"sort"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

// FILTER expressions on the synthetic power-control board, whose parts
// are known from its generator (tools/synthboards/gen.py): eight SOT23
// switches Q1..Q8, four mounting holes H1..H4, one QFP-64 turned 45
// degrees, wide-class power nets.
func TestFilterSynth(t *testing.T) {
	f, err := eagle.ReadFile(testfix.Data("../../testdata/synth/synth-power-control.brd"))
	if err != nil {
		t.Skip(err)
	}
	e, err := New(f, filepath.Join(t.TempDir(), "pc.brd"))
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	elements := func(expr string) []string {
		t.Helper()
		refs, err := e.MatchFilter(expr)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		var out []string
		for _, r := range refs {
			if el, ok := r.Obj.(*eagle.Element); ok {
				out = append(out, el.Name)
			}
		}
		sort.Strings(out)
		return out
	}
	count := func(expr string) int { return len(elements(expr)) }
	for _, c := range []struct {
		expr string
		want int
	}{
		{"(ObjectType = Device) AND (Name = Q*)", 8},
		{"(Name = H*)", 4},
		{"(ObjectType = Device) AND (PadCount > 40)", 1},
		{"(ObjectType = Device) AND (Rotation = 45)", 1},
		{"(ObjectType = Device) AND (OnSignal GND) AND (Name = Q*)", 8},
		{"(Name = Q1) OR (Name = Q2)", 2},
		{"(ObjectType = Device) AND (InLibrary synth) AND (Name = H*)", 4},
		{"(ObjectType = Device) AND (Name = Q*) AND (PositionX < 30mm)", 2},
	} {
		if n := count(c.expr); n != c.want {
			t.Errorf("%s: %d elements %v, want %d", c.expr, n, elements(c.expr), c.want)
		}
	}
	// FILTER RUN makes the matches the group.
	if err := e.Exec("FILTER RUN '(Name = H*)';"); err != nil {
		t.Fatal(err)
	}
	if len(e.Group) < 4 {
		t.Errorf("group %d", len(e.Group))
	}
	if err := e.Exec("FILTER RUN NOSUCH;"); err == nil {
		t.Error("an unknown saved filter: no error")
	}
}
