package editor

import (
	"testing"
)

// TestNameJoinsAnotherNet: renaming a net of one segment to the name of
// another net on the sheet joins it (after "Connect A and B?").
func TestNameJoinsAnotherNet(t *testing.T) {
	e := openBase(t, "{base}.sch")
	if err := e.Exec("SET CONFIRM YES; NET (300 0) (310 0); NET (300 10) (310 10);"); err != nil {
		t.Fatal(err)
	}
	sh := e.sheet()
	a, b := sh.Nets.Nets[len(sh.Nets.Nets)-2], sh.Nets.Nets[len(sh.Nets.Nets)-1]
	if err := e.renameNet(a, a.Segments[0], "XNET"); err != nil {
		t.Fatal(err)
	}
	if err := e.renameNet(b, b.Segments[0], "XNET"); err != nil {
		t.Fatal(err)
	}
	n := netOnSheet(sh, "XNET")
	if n == nil || len(n.Segments) != 2 || netOnSheet(sh, b.Name) != nil && b.Name != "XNET" {
		t.Fatalf("not joined: %+v", n)
	}
}
