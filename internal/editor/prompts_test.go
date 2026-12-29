package editor

import (
	"beagle/internal/testfix"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// The status bar prompts as Eagle 9.6.1 words them.
func TestPrompts(t *testing.T) {
	e := openBase(t, "{base}.brd")
	check := func(script, want string) {
		t.Helper()
		if err := e.Exec(script); err != nil {
			t.Fatal(err)
		}
		if got := e.Prompt(); got != want {
			t.Errorf("%s: prompt %q, want %q", script, got, want)
		}
	}
	check("GRID MM; MOVE", "Left-click to select object to move")
	check(testfix.Pick("TestPrompts/at", "(20 45)"), testfix.Pick("TestPrompts/attached", "Element: R1, AXIAL10, synth-parts, Value: 10k (Left-click to place object)"))
	e.Cancel()
	check("; ATTRIBUTE", "Left-click to select element")
	e.Cancel()
	check("; GROUP", "Left-click & drag to define group (or left-click to start defining a group polygon)")
	check("(0 0)", "Left-click to define group polygon edges (right-click closes polygon)")
	e.Cancel()
	check("; POLYGON", "Left-click to start polygon")
	check("(0 0)", "Left-click to draw polygon edges (double-click closes polygon)")
	e.Cancel()

	s := openBase(t, "{base}.sch")
	if err := s.Exec("ATTRIBUTE"); err != nil {
		t.Fatal(err)
	}
	if got := s.Prompt(); got != "Left-click to select part" {
		t.Errorf("schematic ATTRIBUTE: %q", got)
	}
}

// Eagle's selection question, as captured on the routed pair: DELETE
// clicked on a via where a wire ends asks about the nearest object first,
// the via on a tie (a click beyond the wires' ends; on the synthetic pair the
// click is beside the wire, which comes first).
func TestSelectionQuestion(t *testing.T) {
	f, err := eagle.ReadFile(testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"))
	if err != nil {
		t.Skip(err)
	}
	e, err := New(f, testfix.Name("{base}.brd"))
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	at := testfix.Pick("TestSelectionQuestion/at", geom.Pt{X: 38.06, Y: 63.1})
	if err := e.Exec("GRID MM; DELETE"); err != nil {
		t.Fatal(err)
	}
	vias := countVias(e)
	if err := e.MouseClick(at, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	viaQ := testfix.Pick("TestSelectionQuestion/via", "Select 'Signal: GND, Class: 2 ground, Via: 1-16'? (left=yes, right=next, ESC=cancel)")
	want := testfix.Pick("TestSelectionQuestion/first", "Select 'Signal: GND, Class: 2 ground'? (left=yes, right=next, ESC=cancel)")
	if got := e.Prompt(); got != want {
		t.Fatalf("question %q, want %q", got, want)
	}
	if countVias(e) != vias {
		t.Fatal("deleted before the answer")
	}
	// Right: the next object; right again comes back round (to the via).
	e.MouseClick(at, true, false, false, false)
	if got := e.Prompt(); got == want || !strings.HasPrefix(got, "Select 'Signal: GND") {
		t.Fatalf("next: %q", got)
	}
	for i := 0; e.Prompt() != viaQ; i++ {
		if i > 5 {
			t.Fatalf("never offered the via: %q", e.Prompt())
		}
		e.MouseClick(at, true, false, false, false)
	}
	// Left anywhere: yes. (The synthetic pair's via under the pour holds
	// its signal together: Eagle refuses to delete it, "Deleting this
	// object might cause the signal to be split...".)
	err = e.MouseClick(geom.Pt{X: 100, Y: 100}, false, false, false, false)
	if testfix.Synth() {
		if err == nil || !strings.Contains(err.Error(), "split into more") || countVias(e) != vias {
			t.Fatalf("deleted: %v, vias %d, had %d", err, countVias(e), vias)
		}
	} else {
		if err != nil {
			t.Fatal(err)
		}
		if countVias(e) != vias-1 {
			t.Fatalf("vias %d, want %d", countVias(e), vias-1)
		}
	}
	if got := e.Prompt(); got != "Left-click to select object to delete" {
		t.Fatalf("after: %q", got)
	}
	// Esc gives up; typed coordinates never ask.
	e.MouseClick(testfix.Pick("TestSelectionQuestion/wire", geom.Pt{X: 22.25, Y: 37.5}), false, false, false, false)
	e.Cancel()
	if got := e.Prompt(); got != "Left-click to select object to delete" {
		t.Fatalf("after Esc: %q", got)
	}
}

func countVias(e *Editor) int {
	n := 0
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		for _, x := range s.Items {
			if _, ok := x.(*eagle.Via); ok {
				n++
			}
		}
	}
	return n
}
