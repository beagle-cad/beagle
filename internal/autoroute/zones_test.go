package autoroute

import (
	"bytes"
	"math/rand"
	"slices"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

// TestZoneRuns checks that a row's run of zones added or taken off at once
// leaves the cells as one cell at a time does.
func TestZoneRuns(t *testing.T) {
	const n = 64
	a, b := newZones(n, true), newZones(n, true)
	rng := rand.New(rand.NewSource(3))
	type op struct {
		i0, i1 int
		sig    int32
	}
	var laid []op
	for k := 0; k < 4000; k++ {
		if len(laid) > 0 && rng.Intn(3) == 0 {
			j := rng.Intn(len(laid))
			o := laid[j]
			laid = slices.Delete(laid, j, j+1)
			a.removeRun(o.i0, o.i1, o.sig)
			for i := o.i0; i <= o.i1; i++ {
				b.remove(i, o.sig)
			}
		} else {
			i0 := rng.Intn(n)
			o := op{i0, i0 + rng.Intn(n-i0), int32(1 + rng.Intn(5))}
			laid = append(laid, o)
			a.addRun(o.i0, o.i1, o.sig)
			for i := o.i0; i <= o.i1; i++ {
				b.add(i, o.sig)
			}
		}
		for i := 0; i < n; i++ {
			oa, ob := a.owners(i), b.owners(i)
			slices.Sort(oa)
			slices.Sort(ob)
			if a.cnt[i] != b.cnt[i] || !slices.Equal(oa, ob) {
				t.Fatalf("step %d cell %d: runs %d %v, cells %d %v", k, i, a.cnt[i], oa, b.cnt[i], ob)
			}
		}
	}
}

// TestKeepZonesSame routes boards with the optimize passes keeping the
// zones of routes laid again (the default) and without: the results are
// the same.
func TestKeepZonesSame(t *testing.T) {
	checkKeepZonesSame(t, "synth-mcu-periph")
}

func checkKeepZonesSame(t *testing.T, names ...string) {
	t.Helper()
	route := func(name string, keep bool) []byte {
		f, err := eagle.ReadFile(testfix.Data("../../testdata/golden/autoroute/" + name + "/" + name + ".b#1"))
		if err != nil {
			t.Skip("no board:", err)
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
		was := noKeepZones
		noKeepZones = !keep
		defer func() { noKeepZones = was }()
		strats := BoardVariants(f)
		if len(strats) > 3 {
			strats = strats[2:3] // 12.5 mil |-
		}
		st, err := Route(f, Options{Strategies: strats})
		if err != nil {
			t.Fatal(err)
		}
		if keep {
			t.Logf("%s: %s, %d left, %d vias", name, st.Summary.Strategy, st.Summary.Unrouted, st.Summary.Vias)
		}
		var buf bytes.Buffer
		if err := eagle.Write(&buf, f.Eagle); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	for _, name := range names {
		if !bytes.Equal(route(name, true), route(name, false)) {
			t.Errorf("%s: routed differently with the zones kept", name)
		}
	}
}
