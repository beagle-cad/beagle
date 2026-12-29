package editor

import (
	"path/filepath"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

func element(e *Editor, name string) *eagle.Element {
	for _, el := range e.File.Drawing.Board.Elements.Elements {
		if el.Name == name {
			return el
		}
	}
	return nil
}

// NAME and VALUE on a board: an element renamed (its contact references
// follow), a signal renamed from one of its wires, a name taken already
// refused; VALUE sets a value.
func TestNameValueBoard(t *testing.T) {
	e := openBase(t, "empty.brd")
	lib, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/beagle-test.lbr"))
	if err := e.Exec("GRID MM; USE '" + filepath.ToSlash(lib) + "'; ADD R0805@beagle-test 'R1' (0 0); " +
		"ADD R0805@beagle-test 'R2' (10 0); SIGNAL S1 R1 2 R2 1; LAYER 1; WIRE 'S1' 0.254 (0.95 0) (9.05 0);"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("SET CONFIRM YES; NAME 'R7' (0 0);"); err != nil {
		t.Fatal(err)
	}
	if element(e, "R7") == nil || element(e, "R1") != nil {
		t.Fatal("R1 not renamed R7")
	}
	refs := 0
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if c, ok := it.(*eagle.Contactref); ok && c.Element == "R7" {
				refs++
			}
		}
	}
	if refs != 1 {
		t.Errorf("%d contact references follow the rename", refs)
	}
	if err := e.Exec("NAME 'DATA' (5 0);"); err != nil {
		t.Fatal(err)
	}
	if e.signalNamed("DATA") == nil || e.signalNamed("S1") != nil {
		t.Error("signal not renamed")
	}
	if err := e.Exec("NAME 'R2' (0 0);"); err == nil {
		t.Error("a name in use: no error")
	}
	e.Cancel()
	if err := e.Exec("VALUE '4k7' (10 0);"); err != nil {
		t.Fatal(err)
	}
	if v := element(e, "R2").Value; v != "4k7" {
		t.Errorf("value %q", v)
	}
	// UNDO undoes the last step only.
	e.Exec("UNDO;")
	if element(e, "R2").Value == "4k7" {
		t.Error("UNDO kept the value")
	}
	if e.signalNamed("DATA") == nil {
		t.Error("UNDO took back more than the value")
	}
}
