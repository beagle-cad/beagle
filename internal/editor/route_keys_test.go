package editor

import (
	"beagle/internal/testfix"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// ROUTE's Space, the Layer dialog's choice and Enter, as Eagle 9.6.1.
func TestRouteKeys(t *testing.T) {
	start := func(t *testing.T) (*Editor, *eagle.Signal) {
		t.Helper()
		e := openBase(t, "{base}.brd")
		// The synthetic board's RST, from R1's pad 1.
		if err := e.Exec(testfix.Pick("TestRouteKeys/begin", "RATSNEST; RIPUP RST; GRID MM 1.27; SET WIRE_BEND 1; ROUTE")); err != nil {
			t.Fatal(err)
		}
		if err := e.MouseClick(testfix.Pick("TestRouteKeys/from", geom.Pt{X: 14.92, Y: 45}), false, false, false, false); err != nil {
			t.Fatal(err)
		}
		return e, e.signalNamed(testfix.Pick("TestRouteKeys/signal", "RST"))
	}
	// Space goes through the inner layers, as captured on a board with four;
	// the synthetic board has two layers.
	inner := func(t *testing.T) {
		if testfix.Synth() {
			t.Skip("Eagle's Space was captured on a board with inner layers")
		}
	}
	key := func(t *testing.T, e *Editor, name string) {
		t.Helper()
		if ok, err := e.CommandKey(name); err != nil || !ok {
			t.Fatalf("%s: %v %v", name, ok, err)
		}
	}
	count := func(s *eagle.Signal) (wires map[int]int, vias []geom.Pt) {
		wires = map[int]int{}
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Wire:
				wires[o.Layer]++
			case *eagle.Via:
				vias = append(vias, pt(o.X, o.Y))
			}
		}
		return
	}
	end := testfix.Pick("TestRouteKeys/end", geom.Pt{X: 20.32, Y: 46.99})

	t.Run("space cycles", func(t *testing.T) {
		inner(t)
		e, _ := start(t)
		var got []string
		for i := 0; i < 4; i++ {
			key(t, e, "space")
			p := e.rawPrompt()
			if i := strings.Index(p, "Next Layer: "); i >= 0 {
				got = append(got, p[i+len("Next Layer: "):])
			} else {
				got = append(got, "-")
			}
		}
		if want := testfix.Pick("TestRouteKeys/layers", ""); strings.Join(got, " ") != want {
			t.Errorf("Next Layer: %q, want %q", strings.Join(got, " "), want)
		}
	})
	t.Run("space then click", func(t *testing.T) {
		inner(t)
		e, s := start(t)
		key(t, e, "space")
		if err := e.MouseClick(end, false, false, false, false); err != nil {
			t.Fatal(err)
		}
		if err := e.MouseClick(geom.Pt{X: 15.24, Y: 87.63}, false, false, false, false); err != nil {
			t.Fatal(err)
		}
		wires, vias := count(s)
		if len(vias) != 1 || !vias[0].Eq(end, 1e-6) {
			t.Errorf("vias %v, want one at %v", vias, end)
		}
		if wires[1] != 2 || wires[2] != 1 {
			t.Errorf("wires by layer %v, want 2 on 1 and 1 on 2", wires)
		}
	})
	t.Run("dialog pick", func(t *testing.T) {
		e, s := start(t)
		if !e.SetRouteNextLayer(16) {
			t.Fatal("no route begun")
		}
		if strings.Contains(e.rawPrompt(), "Next Layer") {
			t.Errorf("prompt %q names the next layer", e.rawPrompt())
		}
		if err := e.MouseClick(end, false, false, false, false); err != nil {
			t.Fatal(err)
		}
		if _, vias := count(s); len(vias) != 1 {
			t.Errorf("vias %v, want one", vias)
		}
		if e.RouteLayer() != 16 {
			t.Errorf("route on layer %d, want 16", e.RouteLayer())
		}
	})
	t.Run("enter", func(t *testing.T) {
		e, s := start(t)
		e.Cursor = end
		key(t, e, "enter")
		if e.RouteBegun() {
			t.Error("route still begun")
		}
		// RST has four pads (two airwires left).
		wires, _ := count(s)
		if left := testfix.Pick("TestRouteKeys/airwires", 2); wires[1] != 2 || wires[19] != left {
			t.Errorf("wires by layer %v, want 2 on 1 and %d airwires", wires, left)
		}
	})
}
