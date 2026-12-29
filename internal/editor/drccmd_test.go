package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// drcBoard: two tracks of different signals 0.3 mm apart (0.1 mm edge to
// edge with 0.2 mm wide wires, under the 6 mil clearance) at x 0..10, and
// the same again at x 50..60.
func drcBoard(t *testing.T) *Editor {
	t.Helper()
	e := openBase(t, "empty.brd")
	if err := e.Exec("GRID MM; LAYER 1; WIRE 'A' 0.2 (0 0) (10 0); WIRE 'B' 0.2 (0 0.3) (10 0.3); " +
		"WIRE 'C' 0.2 (50 0) (60 0); WIRE 'D' 0.2 (50 0.3) (60 0.3);"); err != nil {
		t.Fatal(err)
	}
	return e
}

func kinds(ms []Message) map[string]int {
	out := map[string]int{}
	for _, m := range ms {
		out[m.Kind]++
	}
	return out
}

func TestDRCCommand(t *testing.T) {
	e := drcBoard(t)
	if err := e.Exec("DRC;"); err != nil {
		t.Fatal(err)
	}
	all := len(e.errors)
	if kinds(e.errors)["Clearance"] < 2 || !e.TakeDRCRan() || e.TakeDRCRan() {
		t.Fatalf("DRC: %v (ran once)", kinds(e.errors))
	}
	// Two corners: only the errors in the rectangle.
	if err := e.Exec("DRC (-1 -1) (11 1);"); err != nil {
		t.Fatal(err)
	}
	if len(e.errors) == 0 || len(e.errors) >= all {
		t.Errorf("DRC in the left rectangle: %d errors of %d", len(e.errors), all)
	}
	for _, m := range e.errors {
		if m.At.X > 12 {
			t.Errorf("error at %v outside the rectangle", m.At)
		}
	}
	// Live DRC replaces the list with the whole board's.
	e.LiveDRC()
	if len(e.errors) != all {
		t.Errorf("live DRC: %d errors, want %d", len(e.errors), all)
	}
	if !NewSettings().LiveDRCOn() {
		t.Error("Live DRC is on by default")
	}
}

// The background Live DRC checks a copy of the board, and finds what a DRC
// of the board finds: a >DRAWING_NAME text on copper shows the drawing's
// name in the copy too, so that a track crossing the text is reported.
func TestLiveDRCLater(t *testing.T) {
	e := openBase(t, "empty.brd")
	if err := e.Exec("GRID MM; LAYER 1; CHANGE SIZE 2; TEXT '>DRAWING_NAME' R0 (20 0); WIRE 'E' 0.2 (21 1) (24 1);"); err != nil {
		t.Fatal(err)
	}
	want := e.DRC()
	near := 0
	for _, m := range want {
		if m.At.X > 19 && m.At.X < 26 {
			near++
		}
	}
	if near == 0 {
		t.Fatalf("DRC: nothing where the track crosses the text: %v", kinds(want))
	}
	check := e.LiveDRCLater()
	if check == nil {
		t.Fatal("no check")
	}
	got := check()
	if len(got) != len(want) {
		t.Errorf("Live DRC of the copy: %v, DRC: %v", kinds(got), kinds(want))
	}
}

func TestDRCApprove(t *testing.T) {
	e := drcBoard(t)
	e.RunDRC()
	i := -1
	for k, m := range e.errors {
		if m.Kind == "Clearance" && m.Sig != "" {
			i = k
			break
		}
	}
	if i < 0 {
		t.Fatal("no clearance error with a signature")
	}
	sig := e.errors[i].Sig
	e.Approve(i, true)
	if !e.errors[i].Approved {
		t.Fatal("not approved")
	}
	e.RunDRC()
	found := false
	for _, m := range e.errors {
		if m.Sig == sig {
			found = true
			if !m.Approved {
				t.Error("approval not kept by the next DRC")
			}
		}
	}
	if !found {
		t.Fatal("the approved error is gone")
	}
	// UNDO takes the approval back.
	if err := e.Exec("UNDO;"); err != nil {
		t.Fatal(err)
	}
	e.RunDRC()
	for _, m := range e.errors {
		if m.Sig == sig && m.Approved {
			t.Error("approval survived UNDO")
		}
	}
	// Approving again then taking it back by hand.
	for k, m := range e.errors {
		if m.Sig == sig {
			e.Approve(k, true)
			e.Approve(k, false)
			if e.errors[k].Approved {
				t.Error("still approved")
			}
		}
	}
	e.Approve(-1, true) // out of range: nothing
}

func TestDRCRulesFiles(t *testing.T) {
	e := drcBoard(t)
	dir := t.TempDir()
	saved := filepath.Join(dir, "mine") // ".dru" added
	if err := e.Exec("DRC SAVE '" + filepath.ToSlash(saved) + "';"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(saved + ".dru"); err != nil {
		t.Fatal(err)
	}
	// A wider wire-wire clearance merged in: only that parameter changes.
	merge := filepath.Join(dir, "wide.dru")
	if err := os.WriteFile(merge, []byte("description = Wide\nmdWireWire = 20mil\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := e.boardRules().Get("mdWirePad")
	if err := e.Exec("DRC MERGE '" + filepath.ToSlash(merge) + "';"); err != nil {
		t.Fatal(err)
	}
	if g := e.boardRules().Get("mdWireWire").MM(); g < 0.5 || g > 0.51 {
		t.Errorf("merged mdWireWire %v mm, want 0.508", g)
	}
	if e.boardRules().Get("mdWirePad") != before {
		t.Error("MERGE changed another parameter")
	}
	// LOAD puts the saved rules back.
	if err := e.Exec("DRC LOAD '" + filepath.ToSlash(saved) + "';"); err != nil {
		t.Fatal(err)
	}
	if g := e.boardRules().Get("mdWireWire").MM(); g > 0.2 {
		t.Errorf("loaded mdWireWire %v mm", g)
	}
	if err := e.Exec("DRC LOAD '" + filepath.ToSlash(filepath.Join(dir, "none.dru")) + "';"); err == nil {
		t.Error("loading a missing file: no error")
	}
	// SetDesignRules (the dialog's Apply) is undone in one step.
	d := *e.DesignRules()
	d.Name = "applied"
	e.SetDesignRules(&d)
	if e.DesignRules().Name != "applied" {
		t.Fatal("not applied")
	}
	if err := e.Exec("UNDO;"); err != nil {
		t.Fatal(err)
	}
	if e.DesignRules().Name == "applied" {
		t.Error("UNDO kept the applied rules")
	}
	// "DRC *" without a dialog checks nothing.
	e.errors = nil
	if err := e.Exec("DRC *;"); err != nil || e.errors != nil {
		t.Errorf("DRC *: %v, %d errors", err, len(e.errors))
	}
	if err := e.Exec("DRC LOAD;"); err == nil || !strings.Contains(err.Error(), "DRC") {
		t.Errorf("DRC LOAD without a file: %v", err)
	}
}

func TestDRCOnlyInBoard(t *testing.T) {
	s := openBase(t, "empty.sch")
	if err := s.Exec("DRC;"); err == nil || err.Error() != "DRC: only in a board" {
		t.Errorf("schematic DRC: %v", err)
	}
	if s.DesignRules() != nil {
		t.Error("a schematic has no design rules")
	}
}
