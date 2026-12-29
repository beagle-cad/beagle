package editor

import (
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// TestRouteLayerChange: changing the layer while routing places a via at
// the corner and continues on the new layer.
func TestRouteLayerChange(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("GRID MM; SET WIRE_BEND 2; LAYER 1; ROUTE"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []geom.Pt{{X: 40.95, Y: 20}, {X: 44.45, Y: 20.32}} {
		if err := e.MouseClick(p, false, false, false, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.Exec("LAYER 16;"); err != nil {
		t.Fatal(err)
	}
	if e.Active() != "ROUTE" {
		t.Fatalf("active %q after LAYER, want ROUTE", e.Active())
	}
	if err := e.MouseClick(geom.Pt{X: 49.05, Y: 20}, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	var vias, top, bottom int
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Via:
				vias++
				if o.X != eagle.FromMM(44.45) || o.Y != eagle.FromMM(20.32) {
					t.Errorf("via at %v %v", o.X.MM(), o.Y.MM())
				}
			case *eagle.Wire:
				switch o.Layer {
				case 1:
					top++
				case 16:
					bottom++
				}
			}
		}
	}
	if vias != 1 || top != 1 || bottom != 1 {
		t.Errorf("vias %d, top wires %d, bottom wires %d; want 1 each", vias, top, bottom)
	}
}

// TestMeanderLength: a meander with a target length makes the signal that
// long.
func TestMeanderLength(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("GRID MM 0.05; SET WIRE_BEND 2; ROUTE (40.95 20) (49.05 20);"); err != nil {
		t.Fatal(err)
	}
	var sig *eagle.Signal
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		if s.Name == "N$1" {
			sig = s
		}
	}
	before := signalLength(sig)
	if err := e.Exec("MEANDER 12 (42 20) (48 22);"); err != nil {
		t.Fatal(err)
	}
	after := signalLength(sig)
	if before > 8.2 || after < 11.999 || after > 12.001 {
		t.Errorf("length %.4f -> %.4f, want 12", before, after)
	}
}
