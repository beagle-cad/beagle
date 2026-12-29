package editor

import (
	"testing"
	"time"
)

// A background job routes the board; Finish puts the best variant on it
// as one undo step.
func TestAutorouteJob(t *testing.T) {
	e := openBase(t, "{base}.brd")
	b := e.File.Drawing.Board
	before := len(b.Signals.Signals)
	j, err := e.StartAutoroute([]string{b.Signals.Signals[0].Name}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := j.Finish(-1); err != nil {
		t.Fatal(err)
	}
	if !j.Live.Done() || len(j.Live.Variants()) == 0 {
		t.Fatal("no variants reported")
	}
	if len(b.Signals.Signals) != before {
		t.Fatal("signals changed")
	}
	if !e.Undo() {
		t.Fatal("no undo step")
	}
}

// Cancelling the autorouter dialog ends AUTO: the semicolon of the next
// command (a palette button sends ";MOVE") routes nothing, and the next
// command (a menu's "DRC;") is not taken for a signal to route.
func TestAutoCancelRoutesNothing(t *testing.T) {
	e := openBase(t, "{base}.brd")
	orig := drawingBytes(e)
	for _, next := range []string{";", ";MOVE", "DRC;"} {
		if err := e.Exec("AUTO GND"); err != nil {
			t.Fatal(err)
		}
		e.Cancel()
		done := make(chan error, 1)
		go func() { done <- e.Exec(next) }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("AUTO, Cancel, %q started routing", next)
		}
		if drawingBytes(e) != orig {
			t.Fatalf("AUTO, Cancel, %q changed the board", next)
		}
	}
	if e.Active() != "DRC" {
		t.Fatalf("active %q after DRC;, want DRC", e.Active())
	}
}
