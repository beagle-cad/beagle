package editor

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportCommand(t *testing.T) {
	e := openBase(t, "{base}.brd")
	dir := filepath.Dir(e.Path)
	// A relative name goes beside the drawing.
	if err := e.Exec("EXPORT NETLIST 'nets.txt';"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "nets.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte("GND")) {
		t.Errorf("netlist without GND:\n%.300s", b)
	}
	for _, k := range []string{"PARTLIST", "PINLIST"} {
		if err := e.Exec("EXPORT " + k + " '" + strings.ToLower(k) + ".txt';"); err != nil {
			t.Fatal(err)
		}
		if st, err := os.Stat(filepath.Join(dir, strings.ToLower(k)+".txt")); err != nil || st.Size() == 0 {
			t.Errorf("%s: %v", k, err)
		}
	}
	// An existing file: Eagle asks "Overwrite?". SET CONFIRM NO answers
	// No (the file stays); without a UI to ask, a script overwrites it.
	os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("mine"), 0o644)
	if err := e.Exec("SET CONFIRM NO; EXPORT NETLIST 'keep.txt';"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "keep.txt")); string(b) != "mine" {
		t.Error("CONFIRM NO: the existing file was overwritten")
	}
	if err := e.Exec("SET CONFIRM OFF; EXPORT NETLIST 'keep.txt';"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "keep.txt")); string(b) == "mine" {
		t.Error("no UI: the existing file was kept")
	}
	// Images: a PNG at the resolution given, also monochrome.
	if err := e.Exec("EXPORT IMAGE 'b.png' MONOCHROME 50;"); err != nil {
		t.Fatal(err)
	}
	fh, err := os.Open(filepath.Join(dir, "b.png"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(fh)
	fh.Close()
	if err != nil {
		t.Fatal(err)
	}
	if w := img.Bounds().Dx(); w < 50 || w > 400 {
		t.Errorf("50 dpi image %d px wide", w)
	}
	if err := e.ExportTo("IMAGE", filepath.Join(dir, "c.png"), 30); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ cmd, err string }{
		{"EXPORT FOO 'x';", "EXPORT: unknown type FOO"},
		{"EXPORT NETLIST;", "EXPORT NETLIST: no file name"},
		{"EXPORT NETLIST CLIPBOARD;", "clipboard"},
		{"EXPORT SPICENETLIST 'x.cir';", "SPICE"},
		{"EXPORT DIRECTORY 'd.txt';", "needs a library"},
		{"EXPORT SCRIPT 'd.scr';", "needs a library"},
		{"EXPORT NETSCRIPT 'n.scr';", "needs a schematic"},
		{"EXPORT IMAGE 'w.png' WINDOW 100;", "needs an editor window"},
		{"EXPORT IMAGE 'w.png' -5;", "bad resolution"},
	} {
		err := e.Exec(c.cmd)
		if err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: %v, want %q", c.cmd, err, c.err)
		}
		e.Cancel()
	}
}

func TestExportSchematicAndLibrary(t *testing.T) {
	s := openBase(t, "{base}.sch")
	dir := filepath.Dir(s.Path)
	if err := s.Exec("EXPORT NETSCRIPT 'n.scr'; EXPORT IMAGE 's.png' 40;"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "n.scr")); !bytes.Contains(bytes.ToUpper(b), []byte("SIGNAL")) {
		t.Errorf("net script:\n%.300s", b)
	}
	l := openBase(t, "beagle-test.lbr")
	if err := l.Exec("EXPORT DIRECTORY 'dir.txt'; EXPORT SCRIPT 'lib.scr';"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"dir.txt", "lib.scr"} {
		if st, err := os.Stat(filepath.Join(filepath.Dir(l.Path), n)); err != nil || st.Size() == 0 {
			t.Errorf("%s: %v", n, err)
		}
	}
	if err := l.Exec("EXPORT NETLIST 'n.txt';"); err == nil {
		t.Error("a library's netlist: no error")
	}
}

func TestExportStep(t *testing.T) {
	e := openBase(t, "{base}.brd")
	if err := e.Exec("EXPORTSTEP;"); err != nil {
		t.Fatal(err)
	}
	p := strings.TrimSuffix(e.Path, ".brd") + ".step"
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("ISO-10303-21;")) {
		t.Errorf("not a STEP file: %.40s", b)
	}
	if err := e.Exec("EXPORTSTEP 'other';"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(e.Path), "other.step")); err != nil {
		t.Error(err)
	}
	s := openBase(t, "{base}.sch")
	if err := s.Exec("EXPORTSTEP;"); err == nil {
		t.Error("STEP of a schematic: no error")
	}
}
