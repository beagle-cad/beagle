package editor

import (
	"testing"

	"beagle/internal/eagle"
)

// RIPUP takes only what is visible, as Eagle: with Bottom hidden the
// bottom tracks stay; with Vias hidden the vias stay too.
func TestRipupVisibleLayersOnly(t *testing.T) {
	count := func(e *Editor) (top, bottom, vias int) {
		for _, s := range e.File.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				switch o := it.(type) {
				case *eagle.Wire:
					if o.Layer == 1 {
						top++
					} else if o.Layer == 16 {
						bottom++
					}
				case *eagle.Via:
					vias++
				}
			}
		}
		return
	}
	for _, c := range []struct {
		display              string
		keepBottom, keepVias bool
	}{
		{"DISPLAY -16;", true, false},
		{"DISPLAY -16 -18;", true, true},
	} {
		e := openBase(t, "{base}.brd")
		s := e.File.Drawing.Board.Signals.Signals[0]
		s.Items = append(s.Items, &eagle.Wire{X1: eagle.FromMM(1), Y1: eagle.FromMM(1), X2: eagle.FromMM(5), Y2: eagle.FromMM(1), Width: eagle.FromMM(0.25), Layer: 1},
			&eagle.Wire{X1: eagle.FromMM(5), Y1: eagle.FromMM(1), X2: eagle.FromMM(5), Y2: eagle.FromMM(5), Width: eagle.FromMM(0.25), Layer: 16}, &eagle.Via{X: eagle.FromMM(5), Y: eagle.FromMM(1), Drill: eagle.FromMM(0.6)})
		_, b0, v0 := count(e)
		if b0 == 0 || v0 == 0 {
			t.Fatalf("the board has %d bottom wires, %d vias", b0, v0)
		}
		if err := e.Exec(c.display + " RIPUP;"); err != nil {
			t.Fatal(err)
		}
		top, bottom, vias := count(e)
		if top != 0 || (bottom == b0) != c.keepBottom || (vias == v0) != c.keepVias {
			t.Errorf("%s RIPUP: top %d, bottom %d of %d, vias %d of %d", c.display, top, bottom, b0, vias, v0)
		}
	}
}
