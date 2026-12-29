package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// CLASS n name width clearance drill [m:clearance ...] defines a net
// class (and selects it); CLASS -n removes one; a name selects one.
func TestClassCommand(t *testing.T) {
	e := openBase(t, "empty.brd")
	if err := e.Exec("GRID MM; CLASS 2 POWER 0.5 0.3 0.4 0:0.25;"); err != nil {
		t.Fatal(err)
	}
	cls := (*e.classes()).Classes
	var c *eagle.Class
	for _, x := range cls {
		if x.Number == 2 {
			c = x
		}
	}
	if c == nil || c.Name != "POWER" || !near6(c.Width.MM(), 0.5) || !near6(c.Drill.MM(), 0.4) {
		t.Fatalf("class 2: %+v", c)
	}
	cl := map[int]float64{}
	for _, x := range c.Clearances {
		cl[x.Class] = x.Value.MM()
	}
	if !near6(cl[2], 0.3) || !near6(cl[0], 0.25) {
		t.Errorf("clearances %v", cl)
	}
	if e.Params.Class != 2 {
		t.Errorf("selected %d", e.Params.Class)
	}
	// A zero clearance drops the entry (Eagle keeps none).
	if err := e.Exec("CLASS 2 POWER 0.5 0.3 0.4 0:0;"); err != nil {
		t.Fatal(err)
	}
	for _, x := range c.Clearances {
		if x.Class == 0 {
			t.Error("zero clearance kept")
		}
	}
	if err := e.Exec("CLASS default; CLASS POWER;"); err != nil {
		t.Fatal(err)
	}
	if e.Params.Class != 2 {
		t.Errorf("selected by name: %d", e.Params.Class)
	}
	if err := e.Exec("CLASS -2;"); err != nil {
		t.Fatal(err)
	}
	for _, x := range (*e.classes()).Classes {
		if x.Number == 2 {
			t.Error("class 2 not removed")
		}
	}
	if e.Params.Class != 0 {
		t.Errorf("selected after removal %d", e.Params.Class)
	}
	for _, bad := range []string{"CLASS 7;", "CLASS NOSUCH;", "CLASS 3 X 1 1 1 a:1;"} {
		if err := e.Exec(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
		e.Cancel()
	}
}

// REMOVE: a sheet, a library object, a file (asked first).
func TestRemove(t *testing.T) {
	s := openBase(t, "{base}.sch")
	n := len(s.File.Drawing.Schematic.Sheets.Sheets)
	if n < 2 {
		if err := s.Exec("EDIT .s2;"); err != nil {
			t.Fatal(err)
		}
		n = len(s.File.Drawing.Schematic.Sheets.Sheets)
	}
	if err := s.Exec("SET CONFIRM YES; REMOVE .s2;"); err != nil {
		t.Fatal(err)
	}
	if m := len(s.File.Drawing.Schematic.Sheets.Sheets); m != n-1 {
		t.Errorf("sheets %d -> %d", n, m)
	}
	if err := s.Exec("REMOVE .sX;"); err == nil {
		t.Error("bad sheet: no error")
	}
	l := openBase(t, "beagle-test.lbr")
	if err := l.Exec("EDIT GONE.pac; GRID MM; PAD (0 0); EDIT R0805.pac; REMOVE GONE.pac;"); err != nil {
		t.Fatal(err)
	}
	for _, p := range l.File.Drawing.Library.Packages.Packages {
		if p.Name == "GONE" {
			t.Error("package not removed")
		}
	}
	// A package a device uses stays.
	if err := l.Exec("REMOVE R0805.pac;"); err == nil {
		t.Error("removing a package in use: no error")
	}
	l.Cancel()
	b := openBase(t, "empty.brd")
	f := filepath.Join(filepath.Dir(b.Path), "junk.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	if err := b.Exec("SET CONFIRM NO; REMOVE 'junk.txt';"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err != nil {
		t.Error("CONFIRM NO: the file was removed")
	}
	if err := b.Exec("SET CONFIRM YES; REMOVE 'junk.txt';"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err == nil {
		t.Error("the file stays")
	}
}

// DESCRIPTION sets the current library object's description, or with *
// the library's own.
func TestDescription(t *testing.T) {
	l := openBase(t, "beagle-test.lbr")
	if err := l.Exec("EDIT R0805.pac; DESCRIPTION 'A <b>chip</b> resistor'; DESCRIPTION * 'The test parts';"); err != nil {
		t.Fatal(err)
	}
	text, name, _ := l.Description(false)
	if !strings.Contains(text, "chip") || name != "R0805" {
		t.Errorf("package: %q %q", text, name)
	}
	if text, _, _ := l.Description(true); !strings.Contains(text, "test parts") {
		t.Errorf("library: %q", text)
	}
}
