package autoroute

import (
	"testing"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

func unroutedDemo(t *testing.T) *eagle.File {
	f, err := eagle.ReadFile(testfix.Data("../../testdata/golden/autoroute/demo2/demo2.b#1"))
	if err != nil {
		t.Skip("no baseline:", err)
	}
	for _, s := range f.Drawing.Board.Signals.Signals {
		var items []eagle.Elem
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && (w.Layer <= 16 || w.Layer == 19) {
				continue
			}
			if _, ok := it.(*eagle.Via); ok {
				continue
			}
			items = append(items, it)
		}
		s.Items = items
	}
	return f
}

// Live lists every variant with its outcome and publishes the watched
// variant's tracks while it routes.
func TestLiveVariants(t *testing.T) {
	f := unroutedDemo(t)
	l := NewLive()
	ev, err := Evaluate(f, Options{Live: l, Strategies: EagleVariants(noTopRouter(DefaultParams().WithDefaults()))})
	if err != nil || ev == nil {
		t.Fatal(err)
	}
	if !l.Done() {
		t.Error("not done after Evaluate")
	}
	vs := l.Variants()
	if len(vs) != len(ev.Variants()) || len(vs) < 2 {
		t.Fatalf("%d variants listed, %d run", len(vs), len(ev.Variants()))
	}
	for i, v := range vs {
		if v.State != Completed && v.State != Cancelled {
			t.Errorf("variant %d %s: %v", i, v.Name, v.State)
		}
	}
	if tr := l.Tracks(); tr == nil || tr.Variant != 0 || len(tr.Wires) == 0 {
		t.Errorf("no tracks of variant 0 published: %+v", tr)
	}
}

// Stop calls the job off quickly; running variants end cancelled.
func TestLiveStop(t *testing.T) {
	f := unroutedDemo(t)
	l := NewLive()
	l.Stop.Store(true)
	t0 := time.Now()
	if _, err := Evaluate(f, Options{Live: l}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(t0); d > 5*time.Second {
		t.Errorf("stopped job took %v", d)
	}
	for _, v := range l.Variants() {
		if v.State != Cancelled {
			t.Errorf("%s: %v after Stop", v.Name, v.State)
		}
	}
}

// noTopRouter turns "Variant with TopRouter" off, so that tests stay
// quick.
func noTopRouter(p *Params) *Params {
	p.Set("Default", "TopRouterVariant", "0")
	return p
}
