package editor

import (
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/hier"
)

// TestModuleVariantErrors covers the module variant cases Eagle reports
// as errors (seen in Eagle's dialogs; they can't be parity cases).
func TestModuleVariantErrors(t *testing.T) {
	e := openBase(t, "module-sub.sch")
	err := e.Exec("MODULE 'V9@SUB' (150 50);")
	if err == nil || err.Error() != "There is no assembly variant 'V9' in module 'SUB'." {
		t.Errorf("unknown module variant: %v", err)
	}
	// MODULE only in the default assembly variant.
	for _, c := range []string{"VARIANT +A;", "VARIANT A;"} {
		if err := e.Exec(c); err != nil {
			t.Fatal(err)
		}
	}
	err = e.Exec("MODULE SUB (150 50);")
	if err == nil || err.Error() != "The Module command can only be used in the default assembly variant!" {
		t.Errorf("MODULE in a variant: %v", err)
	}
}

// TestModuleVariantSelect places an instance selecting a module variant
// and checks the flattened parts.
func TestModuleVariantSelect(t *testing.T) {
	e := openBase(t, "module-sub.sch")
	for _, c := range []string{
		"EDIT SUB.mod;", "VARIANT +V1;", "VARIANT V1 R1 NOPOPULATE;", "VARIANT V1 IC1 POPULATE '' HC;",
		"EDIT .s1;", "MODULE 'v1@sub' 'X' (150 50);",
	} {
		if err := e.Exec(c); err != nil {
			t.Fatalf("%s: %v", c, err)
		}
	}
	mi, _ := e.moduleinstByName("X")
	if mi == nil || mi.Modulevariant != "V1" {
		t.Fatalf("modulevariant: %+v", mi)
	}
	fl := hier.Flatten(e.File)
	for _, p := range fl.File.Drawing.Schematic.Parts.Parts {
		st := p.State("")
		switch p.Name {
		case "X:R1":
			if st.Populate {
				t.Errorf("X:R1 populated")
			}
		case "X:IC1":
			if !st.Populate || st.Technology != "HC" {
				t.Errorf("X:IC1: %+v", st)
			}
		case "SUB2:R1":
			if !st.Populate {
				t.Errorf("SUB2:R1 not populated")
			}
		}
	}
	// Deleting the variant drops its selection.
	for _, c := range []string{"EDIT SUB.mod;", "VARIANT -V1;"} {
		if err := e.Exec(c); err != nil {
			t.Fatal(err)
		}
	}
	if mi, _ := e.findModuleinstAnywhere("X"); mi == nil || mi.Modulevariant != "" {
		t.Errorf("modulevariant after VARIANT -V1: %+v", mi)
	}
}

// findModuleinstAnywhere finds an instance on any sheet of the schematic.
func (e *Editor) findModuleinstAnywhere(name string) (m *eagle.Moduleinst, _ bool) {
	e.eachModuleinst(func(mi *eagle.Moduleinst) {
		if strings.EqualFold(mi.Name, name) {
			m = mi
		}
	})
	return m, m != nil
}

// TestBusPortErrors checks PORT's names: a bus name needs one ascending
// range and nothing else (Eagle: "Invalid port name").
func TestBusPortErrors(t *testing.T) {
	for _, n := range []string{"A,B", "D[1..0]", "D[0..1],E", "D[0..1]E"} {
		e := openBase(t, "module-sub.sch")
		err := e.Exec("PORT 'SUB2' '" + n + "' (35 101.6);")
		if err == nil || err.Error() != "Invalid port name: '"+n+"'" {
			t.Errorf("PORT %s: %v", n, err)
		}
	}
	e := openBase(t, "module-sub.sch")
	if err := e.Exec("PORT 'SUB2' 'D[0..3]' (35 101.6);"); err != nil {
		t.Errorf("bus port: %v", err)
	}
}

// TestMoveSheetCyclic moves a sheet with an instance of a module into
// that module.
func TestMoveSheetCyclic(t *testing.T) {
	e := openBase(t, "module-sub.sch")
	err := e.Exec("EDIT TOP2.m1 SUB.m1;")
	want := "Can't move to module SUB. This would lead to cyclic dependency:\nModule SUB, which is instantiated by SUB1, depends on this module."
	if err == nil || err.Error() != want {
		t.Errorf("cyclic move: %v", err)
	}
	// The failed move leaves everything in place.
	if m := hier.FindModule(e.File.Drawing.Schematic, "TOP2"); len(m.Sheets.Sheets) != 1 || m.Sheets.Sheets[0].Moduleinsts == nil {
		t.Errorf("TOP2 changed")
	}
	// A move into a module edits the moved sheet there; undo restores.
	if err := e.Exec("EDIT SUB.m1 TOP2.m1;"); err != nil {
		t.Fatal(err)
	}
	if e.Module() != "TOP2" || e.Sheet != 0 || len(e.File.Drawing.Schematic.Sheets.Sheets) != 2 {
		t.Errorf("after move: module %q sheet %d", e.Module(), e.Sheet)
	}
	e.Undo()
	if m := hier.FindModule(e.File.Drawing.Schematic, "SUB"); m == nil || m.Parts == nil || len(m.Parts.Parts) != 3 {
		t.Errorf("undo of the move")
	}
}
