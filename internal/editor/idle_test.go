package editor

import (
	"testing"

	"beagle/internal/geom"
)

// TestIdleDrag: with no command, a press on a part and a drag moves it (as
// Eagle); a click alone leaves it.
func TestIdleDrag(t *testing.T) {
	e := openBase(t, "{base}.brd")
	el := e.elementByName("R1")
	at := geom.Pt{X: el.X.MM(), Y: el.Y.MM()}
	if err := e.MouseClick(at, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	e.MouseRelease(false)
	if e.Active() != "" || e.elementByName("R1").X.MM() != at.X {
		t.Fatalf("a click: active %q, R1 at %v", e.Active(), e.elementByName("R1").X.MM())
	}
	to := geom.Pt{X: at.X + 5.08, Y: at.Y + 2.54}
	if err := e.MouseClick(at, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	e.Hover(geom.Pt{X: at.X + 2, Y: at.Y + 1}, false)
	e.Hover(to, false)
	if err := e.MouseDrag(at, to, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	e.MouseRelease(true)
	got := e.elementByName("R1")
	if e.Active() != "" || got.X.MM() != to.X || got.Y.MM() != to.Y {
		t.Fatalf("a drag: active %q, R1 at %v %v", e.Active(), got.X.MM(), got.Y.MM())
	}
}

// TestPasteHighlighted: PASTE ends with its click; an idle click among the
// pasted objects asks "Select highlighted object?" first, then the
// objects in reach (as Eagle 9.6.1); yes
// keeps the pasted objects grouped. A group drawn otherwise is not offered.
func TestPasteHighlighted(t *testing.T) {
	e := openBase(t, "{base}.brd")
	el := e.elementByName("R1")
	at := geom.Pt{X: el.X.MM(), Y: el.Y.MM()}
	if err := e.Exec("GRID MM; GROUP ALL; CUT (0 0); PASTE"); err != nil {
		t.Fatal(err)
	}
	off := geom.Pt{X: 25.4, Y: 25.4}
	if err := e.MouseClick(off, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	e.MouseRelease(false)
	if e.Active() != "" || e.Prompt() != "" {
		t.Fatalf("after the paste: active %q, prompt %q", e.Active(), e.Prompt())
	}
	p := at.Add(off) // the pasted R1
	if err := e.MouseClick(p, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	e.MouseRelease(false)
	if got := e.Prompt(); got != "Select highlighted object? (left=yes, right=next, ESC=cancel)" {
		t.Fatalf("prompt %q", got)
	}
	n := len(e.Group)
	if err := e.MouseClick(p, true, false, false, false); err != nil {
		t.Fatal(err)
	}
	if got := e.Prompt(); got == "" || got[:8] != "Select '" {
		t.Fatalf("next: %q", got)
	}
	e.MouseClick(p, true, false, false, false)
	for e.Asking() {
		if _, r, _ := e.Question(); r.Obj == (highlightedSet{}) {
			break
		}
		e.MouseClick(p, true, false, false, false)
	}
	e.MouseClick(p, false, false, false, false)
	if _, ok := e.Selected(); ok || len(e.Group) != n {
		t.Fatalf("yes on the highlighted objects: selected %v, group %d of %d", ok, len(e.Group), n)
	}
	// A group drawn with GROUP: the object is named.
	e2 := openBase(t, "{base}.brd")
	if err := e2.Exec("GRID MM; GROUP ALL;"); err != nil {
		t.Fatal(err)
	}
	e2.Stop()
	e2.MouseClick(at, false, false, false, false)
	e2.MouseRelease(false)
	if got := e2.Prompt(); got == "Select highlighted object? (left=yes, right=next, ESC=cancel)" {
		t.Fatalf("a GROUP's object: %q", got)
	}
}
