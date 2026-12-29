package editor

import (
	"beagle/internal/testfix"
	"testing"

	"beagle/internal/geom"
)

// Esc as in Eagle 9.6.1: with nothing begun it ends the command; otherwise it cancels what was begun, and the next Esc
// ends the command.
func TestEscape(t *testing.T) {
	e := openBase(t, "{base}.brd")
	run := func(s string) {
		t.Helper()
		if err := e.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []string{"MOVE", "LINE", "ROUTE", "COPY", "DELETE", "INFO", "RECT", "POLYGON", "ROTATE", "SPLIT"} {
		run("GRID MM; " + c)
		e.Escape()
		if a := e.Active(); a != "" {
			t.Errorf("%s, Esc: still %s", c, a)
		}
	}
	// A line begun: the first Esc drops it, the second ends LINE.
	run("LINE")
	if err := e.MouseClick(geom.Pt{X: -60, Y: 0}, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	e.Escape()
	if a := e.Active(); a != "LINE" {
		t.Fatalf("LINE begun, Esc: active %q", a)
	}
	if p := e.Prompt(); p != "Left-click to start line" {
		t.Errorf("LINE begun, Esc: prompt %q", p)
	}
	e.Escape()
	if a := e.Active(); a != "" {
		t.Errorf("LINE, second Esc: still %s", a)
	}
	// An element attached in MOVE: Esc drops it, MOVE stays.
	run(testfix.Pick("TestEscape/move", "MOVE (20 45)"))
	if !e.Attached() {
		t.Fatal("MOVE: nothing attached")
	}
	e.Escape()
	if a := e.Active(); a != "MOVE" || e.Attached() {
		t.Errorf("MOVE attached, Esc: active %q, attached %v", a, e.Attached())
	}
	e.Escape()
	if a := e.Active(); a != "" {
		t.Errorf("MOVE, second Esc: still %s", a)
	}
}
