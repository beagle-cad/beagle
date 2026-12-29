package editor

import (
	"beagle/internal/testfix"
	"testing"

	"beagle/internal/geom"
)

// ROUTE's right button while walking around obstacles, as Eagle 9.6.1:
// a right click, with Shift or not, keeps the
// bend; Ctrl+Right goes straight, and again back.
func TestRouteRightClick(t *testing.T) {
	e := openBase(t, "{base}.brd")
	if err := e.Exec(testfix.Pick("TestRouteRightClick/begin", "RATSNEST; RIPUP RST; GRID MM 1.27; SET WIRE_BEND 1; ROUTE")); err != nil {
		t.Fatal(err)
	}
	click := func(p geom.Pt, right, ctrl, shift bool) {
		t.Helper()
		if err := e.MouseClick(p, right, false, ctrl, shift); err != nil {
			t.Fatal(err)
		}
	}
	from := testfix.Pick("TestRouteRightClick/from", geom.Pt{X: 14.92, Y: 45})
	at := testfix.Pick("TestRouteRightClick/at", geom.Pt{X: 20.32, Y: 46.99})
	click(from, false, false, false)
	b := e.Params.Bend
	click(at, true, false, false)
	click(at, true, false, true)
	if e.Params.Bend != b {
		t.Errorf("right clicks: bend %d, want %d", e.Params.Bend, b)
	}
	click(at, true, true, false)
	if e.Params.Bend != 2 {
		t.Errorf("Ctrl+Right: bend %d, want 2", e.Params.Bend)
	}
	click(at, true, true, false)
	if e.Params.Bend != b {
		t.Errorf("Ctrl+Right again: bend %d, want %d", e.Params.Bend, b)
	}
}
