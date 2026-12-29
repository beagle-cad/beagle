package editor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/hier"
)

// TestModuleView edits a module of a hierarchical schematic: the module's
// sheets take the place of the main ones, while saving, undo snapshots
// and exports see the whole drawing.
func TestModuleView(t *testing.T) {
	e := openBase(t, "module-sub.sch")
	if err := e.Exec("EDIT SUB.mod;"); err != nil {
		t.Fatal(err)
	}
	if e.Module() != "SUB" || e.sheet() == nil || e.sheet().Instances == nil || len(e.sheet().Instances.Instances) != 3 {
		t.Fatalf("module view: module %q", e.Module())
	}
	// The drawing as saved is unchanged by entering the module.
	var buf bytes.Buffer
	restore := e.mainFile()
	eagle.Write(&buf, e.File.Eagle)
	restore()
	if got := snapshot(e.File.Eagle); len(got) == 0 {
		t.Fatal("no snapshot")
	}
	f, err := eagle.Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(f.Drawing.Schematic.Parts.Parts); n != 2 {
		t.Errorf("main parts while a module is edited: %d", n)
	}
	// A part added in the module goes to the module.
	if err := e.Exec("NAME R1 R5;"); err != nil {
		t.Fatal(err)
	}
	m := hier.FindModule(e.File.Drawing.Schematic, "SUB")
	if m.Parts.Parts[1].Name != "R5" {
		t.Errorf("module part not renamed: %s", m.Parts.Parts[1].Name)
	}
	if e.Undo(); hier.FindModule(e.File.Drawing.Schematic, "SUB").Parts.Parts[1].Name != "R1" {
		t.Errorf("undo in a module: %s", hier.FindModule(e.File.Drawing.Schematic, "SUB").Parts.Parts[1].Name)
	}
	if e.Module() != "SUB" {
		t.Errorf("undo left the module: %q", e.Module())
	}
	// Back to the main schematic.
	if err := e.Exec("EDIT .s1;"); err != nil {
		t.Fatal(err)
	}
	if e.Module() != "" || len(e.File.Drawing.Schematic.Parts.Parts) != 2 {
		t.Errorf("main view: module %q", e.Module())
	}
	// Undo goes back into the module.
	e.Undo()
	if e.Module() != "SUB" {
		t.Errorf("undo of EDIT .s1: module %q", e.Module())
	}
}

// TestModuleSaveAndExport saves and exports while a module is edited.
func TestModuleSaveAndExport(t *testing.T) {
	e := openBase(t, "module-sub.sch")
	dir := t.TempDir()
	if err := e.Exec("EDIT SUB.mod;"); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "x.sch")
	if err := e.Save(p); err != nil {
		t.Fatal(err)
	}
	f, err := eagle.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(f.Drawing.Schematic.Parts.Parts); n != 2 {
		t.Errorf("saved main parts: %d", n)
	}
	if e.Module() != "SUB" || len(e.File.Drawing.Schematic.Parts.Parts) != 3 {
		t.Error("save left the module view")
	}
	out := filepath.ToSlash(filepath.Join(dir, "netlist.txt"))
	if err := e.Exec("EXPORT NETLIST '" + out + "';"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	for _, want := range []string{"TOP2-1:SUB1:IC1", "IC101", "SUB2:R1"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("netlist lacks %s", want)
		}
	}
}

// TestModuleERC checks the hierarchy-specific ERC messages.
func TestModuleERC(t *testing.T) {
	e := openBase(t, "module-sub.sch")
	got := map[string]bool{}
	for _, m := range e.ERC() {
		got[m.Text] = true
	}
	for _, want := range []string{"Net referenced by port A has no label", "Unconnected INPUT pin IC1A I1", "Part R1 has no value"} {
		if !got[want] {
			t.Errorf("missing %q", want)
		}
	}
}

// TestModulePrint prints all sheets, with and without HIERARCHY.
func TestModulePrint(t *testing.T) {
	e := openBase(t, "module-sub.sch")
	sheets, err := e.printSheets("ALL", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 3 { // main, SUB, TOP2
		t.Errorf("SHEETS ALL: %d sheets", len(sheets))
	}
	e.hier.printHier = true
	sheets, err = e.printSheets("ALL", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 5 { // main, SUB1, SUB2, TOP2-1, TOP2-1:SUB1
		t.Errorf("HIERARCHY SHEETS ALL: %d sheets", len(sheets))
	}
}
