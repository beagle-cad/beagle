package editor

import (
	"path/filepath"
	"testing"

	"beagle/internal/testfix"
)

// A module: drawn in its own sheet (EDIT SUB.mod), placed in the main
// schematic as an instance, with ports for a bus and a net (the parity
// cases' module2-* sequence, checked here directly).
func TestModuleAndPorts(t *testing.T) {
	e := openBase(t, "empty.sch")
	lib, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/beagle-test.lbr"))
	if err := e.Exec("SET CONFIRM YES; GRID MM; USE '" + filepath.ToSlash(lib) + "'; EDIT SUB.mod; " +
		"BUS 'D[0..1]' (10.16 10.16) (10.16 40.64); ADD R@beagle-test (30.48 20.32); NET 'D0' (10.16 20.32) (25.4 20.32); " +
		"NET 'A' (35.56 20.32) (45.72 20.32); EDIT .s1; MODULE SUB (50.8 50.8); " +
		"PORT 'SUB1' 'D[0..1]' IN (35 50.8); PORT 'SUB1' 'A' (65 50.8);"); err != nil {
		t.Fatal(err)
	}
	s := e.File.Drawing.Schematic
	if s.Modules == nil || len(s.Modules.Modules) != 1 || s.Modules.Modules[0].Name != "SUB" {
		t.Fatalf("modules %+v", s.Modules)
	}
	m := s.Modules.Modules[0]
	if m.Ports == nil || len(m.Ports.Ports) != 2 {
		t.Fatalf("ports %+v", m.Ports)
	}
	dirs := map[string]string{}
	for _, p := range m.Ports.Ports {
		dirs[p.Name] = p.Direction
	}
	if dirs["D[0..1]"] != "in" || dirs["A"] == "" {
		t.Errorf("port directions %v", dirs)
	}
	sh := s.Sheets.Sheets[0]
	if sh.Moduleinsts == nil || len(sh.Moduleinsts.Moduleinsts) != 1 {
		t.Fatalf("instances %+v", sh.Moduleinsts)
	}
	in := sh.Moduleinsts.Moduleinsts[0]
	if in.Name != "SUB1" || in.Module != "SUB" || !near6(in.X.MM(), 50.8) {
		t.Errorf("instance %+v", in)
	}
	// Back in the module the R is a part of the module, not of the main
	// schematic.
	if s.Parts != nil {
		for _, p := range s.Parts.Parts {
			if p.Deviceset == "R" {
				t.Errorf("the module's R is in the main schematic: %s", p.Name)
			}
		}
	}
	if m.Parts == nil || len(m.Parts.Parts) != 1 {
		t.Errorf("module parts %+v", m.Parts)
	}
}
