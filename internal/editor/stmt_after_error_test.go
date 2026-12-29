package editor

import (
	"os"
	"path/filepath"
	"testing"
)

// After an error the rest of the line is dropped, and a command name on
// the next line starts that command (it is not a parameter of the failed
// one).
func TestStatementAfterError(t *testing.T) {
	e := openBase(t, "empty.brd")
	if err := e.Exec("EXPORT FOO 'x';"); err == nil {
		t.Fatal("EXPORT FOO: no error")
	}
	if err := e.Exec("EXPORT NETLIST 'n.txt';"); err != nil {
		t.Fatalf("EXPORT after the error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(e.Path), "n.txt")); err != nil {
		t.Error(err)
	}
	// The same after an error in the middle of a line: the rest of it is
	// not run.
	if err := e.Exec("CHANGE SHAPE TRIANGLE; GRID MIL;"); err == nil {
		t.Fatal("no error")
	}
	if err := e.Exec("GRID MM; LAYER 21; WIRE 0.2 (0 0) (1 0);"); err != nil {
		t.Fatalf("after the error: %v", err)
	}
}
