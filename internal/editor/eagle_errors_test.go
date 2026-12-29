package editor

import (
	"beagle/internal/testfix"
	"path/filepath"
	"testing"

	"beagle/internal/geom"
)

// Eagle's messages for commands used where they cannot work.
func TestEagleErrorMessages(t *testing.T) {
	brd, err := Open(testfix.Path("../../testdata/parity/base/{base}.brd"))
	if err != nil {
		t.Fatal(err)
	}
	for cmd, want := range map[string]string{
		"PAD":    "The Pad command can only be used in a footprint!",
		"SMD":    "The Smd command can only be used in a footprint!",
		"PIN":    "The Pin command can only be used in a symbol!",
		"NET":    "The Net command can only be used in a schematic!",
		"INVOKE": "The Invoke command can only be used in a schematic!",
	} {
		if err := brd.Exec(cmd); err == nil || err.Error() != want {
			t.Errorf("%s in a board: %v, want %q", cmd, err, want)
		}
	}
	sch, err := Open(testfix.Path("../../testdata/parity/base/{base}.sch"))
	if err != nil {
		t.Fatal(err)
	}
	if err := sch.Exec("SPLINE"); err == nil || err.Error() != "The Spline command can only be used in a board!" {
		t.Errorf("SPLINE in a schematic: %v", err)
	}
	sch.PickTol = 0.5
	click := func(cmd string, at geom.Pt) error {
		sch.Stop()
		if err := sch.Exec("GRID MM; " + cmd); err != nil {
			return err
		}
		return sch.MouseClick(at, false, false, false, false)
	}
	// P1: a one-gate part (the synthetic pair's VCC supply).
	p1 := testfix.Pick("TestEagleErrorMessages/P1", geom.Pt{X: 88.9, Y: 162.56})
	for cmd, want := range map[string]string{
		"INVOKE":   "Part has only 1 gate: P1",
		"GATESWAP": "Can't swap gate P1",
	} {
		if err := click(cmd, p1); err == nil || err.Error() != want {
			t.Errorf("%s on P1: %v, want %q", cmd, err, want)
		}
	}
	if err := click("JUNCTION", testfix.Pick("TestEagleErrorMessages/offNet", geom.Pt{X: 300, Y: 150})); err == nil || err.Error() != "No net selected!" {
		t.Errorf("JUNCTION off a net: %v", err)
	}
}

// REPLACE by pad names refuses a package without the connected pads
// (Eagle's Error, tools/parity brd-replace-same-* with NAMES).
func TestReplaceSameNames(t *testing.T) {
	e, err := Open(testfix.Data("../../testdata/parity/base/fanout.brd"))
	if err != nil {
		t.Fatal(err)
	}
	lib, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/same.lbr"))
	for _, s := range []string{"GRID MM;", "USE '" + filepath.ToSlash(lib) + "';", "ADD P1@same 'X1' (-1.27 -12.7);",
		"SIGNAL 'Z1' (-2.54 -12.7) (0 -12.7);"} {
		if err := e.Exec(s); err != nil {
			t.Fatal(s, err)
		}
	}
	err = e.Exec("REPLACE P2@same (-1.27 -12.7);")
	if err == nil || err.Error() != "Can't replace P1 with P2. Contacts do not match by their names." {
		t.Errorf("REPLACE by names: %v", err)
	}
}
