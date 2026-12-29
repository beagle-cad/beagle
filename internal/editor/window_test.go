package editor

import (
	"testing"

	"beagle/internal/geom"
)

type windowUI struct {
	nopUI
	word string
	args []float64
}

func (u *windowUI) Window(word string, args []float64) { u.word, u.args = word, args }

// TestZoomSelect: View > Zoom select is WINDOW waiting for the mouse, with
// Eagle 9.6.1's prompts; a drag zooms to its rectangle and WINDOW ends.
func TestZoomSelect(t *testing.T) {
	e := openBase(t, "{base}.brd")
	u := &windowUI{}
	e.UI = u
	if err := e.Exec("WINDOW"); err != nil {
		t.Fatal(err)
	}
	if p := e.Prompt(); p != "Left-click & drag to define new window" {
		t.Fatalf("prompt %q", p)
	}
	a, b := geom.Pt{X: 10, Y: 10}, geom.Pt{X: 30, Y: 20}
	if err := e.MouseClick(a, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	e.Hover(b, false)
	if err := e.MouseDrag(a, b, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	e.MouseRelease(true)
	if e.Active() != "" || len(u.args) != 4 || u.args[2] != 30 {
		t.Fatalf("after the drag: active %q, window %q %v", e.Active(), u.word, u.args)
	}
	// Clicks: the first corner, the second, then GO.
	if err := e.Exec("WINDOW"); err != nil {
		t.Fatal(err)
	}
	e.MouseClick(a, false, false, false, false)
	e.MouseRelease(false)
	if p := e.Prompt(); p != "Left-click to define opposite corner of new window or click GO to center on selected point" {
		t.Fatalf("prompt %q", p)
	}
	e.MouseClick(b, false, false, false, false)
	e.MouseRelease(false)
	if p := e.Prompt(); p != "Click GO to show new window" {
		t.Fatalf("prompt %q", p)
	}
	if err := e.Exec(";"); err != nil {
		t.Fatal(err)
	}
	if e.Active() != "" || len(u.args) != 4 {
		t.Fatalf("after GO: active %q, window %v", e.Active(), u.args)
	}
}
