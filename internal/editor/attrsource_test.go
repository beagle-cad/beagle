package editor

import (
	"beagle/internal/testfix"
	"os"
	"path/filepath"
	"testing"

	"beagle/internal/eagle"
)

// TestPropertyAttributeSources: Properties' icons, as Eagle's: a part's
// technology attributes are the library's in the schematic and, through the
// pair, in the board; one added to the part is the schematic's or the
// board's.
func TestPropertyAttributeSources(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{testfix.Name("{base}.sch"), testfix.Name("{base}.brd")} {
		b, err := os.ReadFile(testfix.Data(filepath.Join("../../testdata/parity/base", n)))
		if err != nil {
			t.Skip(err)
		}
		os.WriteFile(filepath.Join(dir, n), b, 0o644)
	}
	sch, err := OpenProject(filepath.Join(dir, testfix.Name("{base}.sch")))
	if err != nil || sch.Pair == nil {
		t.Fatalf("pair: %v", err)
	}
	sch.Settings = NewSettings()
	sch.Pair.Settings = sch.Settings
	brd := sch.Pair
	// The synthetic U2 has its device's MPN.
	part := testfix.Pick("TestPropertyAttributeSources/part", "U2")
	libAttrs := testfix.Pick("TestPropertyAttributeSources/libAttrs", []string{"MPN"})
	for _, ed := range []*Editor{sch, brd} {
		if err := ed.Exec("ATTRIBUTE " + part + " MYATTR 'mine';"); err != nil {
			t.Fatal(err)
		}
	}
	var in *eagle.Instance
	for _, s := range sch.File.Drawing.Schematic.Sheets.Sheets {
		for _, i := range s.Instances.Instances {
			if i.Part == part && in == nil {
				in = i
			}
		}
	}
	var el *eagle.Element
	for _, x := range brd.File.Drawing.Board.Elements.Elements {
		if x.Name == part {
			el = x
		}
	}
	if in == nil || el == nil {
		t.Fatal(part + " not found")
	}
	for _, c := range []struct {
		ed   *Editor
		obj  any
		want map[string]string
	}{
		{sch, in, map[string]string{"MYATTR": "schematic"}},
		{brd, el, map[string]string{"MYATTR": "board"}},
	} {
		for _, a := range libAttrs {
			c.want[a] = "library"
		}
		got := c.ed.PropertyAttributeSources(Ref{Obj: c.obj})
		for k, v := range c.want {
			if got[k] != v {
				t.Errorf("%T %s: %q, want %q (all %v)", c.obj, k, got[k], v, got)
			}
		}
	}
}
