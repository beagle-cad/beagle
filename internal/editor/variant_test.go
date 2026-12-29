package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

// openVariantPair opens a copy of a parity base pair (name.sch and name.brd).
func openVariantPair(t *testing.T, name string) *Editor {
	t.Helper()
	dir := t.TempDir()
	for _, ext := range []string{".sch", ".brd"} {
		b, err := os.ReadFile(testfix.Data(filepath.Join("../../testdata/parity/base", name+ext)))
		if err != nil {
			t.Skip(err)
		}
		os.WriteFile(filepath.Join(dir, name+ext), b, 0o644)
	}
	e, err := OpenProject(filepath.Join(dir, name+".sch"))
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	e.Pair.Settings = e.Settings
	return e
}

// The error messages are Eagle's.
func TestVariantErrors(t *testing.T) {
	for _, c := range []struct{ cmd, want string }{
		{"VARIANT v1 R1 NOPOPULATE;", "Unknown variant name: 'v1'"},
		{"VARIANT V7;", "Unknown variant name: 'V7'"},
		{"VARIANT -V7;", "Unknown variant name: 'V7'"},
		{"VARIANT +V1; VARIANT V1 R9 POPULATE;", "Unknown part name: 'R9'"},
		{"VARIANT +V1; VARIANT V1 R1 FOO;", "Invalid option: FOO"},
		{"VARIANT +V1; VARIANT V1 GND1 NOPOPULATE;", "Part 'GND1' has no package"},
		{"VARIANT +V1; VARIANT V1 IC1 POPULATE 'XYZ';", "Part 'IC1' has no user definable value"},
		{"VARIANT +V1; VARIANT V1 IC1 POPULATE '' XX;", "Unknown technology 'XX' in device '7400LSN'"},
		{"VARIANT +V1; VARIANT V1; VALUE R1 '3k';", "The Value command can only be used in the default assembly variant!"},
		{"VARIANT +V1; VARIANT V1; EDIT .brd; VARIANT V1;", "Changing the assembly variant is only possible"},
		{"EDIT .brd; CHANGE POPULATE OFF (40 20);", "only possible in a board without active f/b annotation"},
		{"FILTER RUN NOPE;", "Filter NOPE not found, operation cancelled."},
		{"FILTER RUN '(Bogus = 1)';", "Invalid Filter expression (Bogus = 1)"},
		{"FILTER RUN '(Name = R1';", "Invalid Filter expression (Name = R1"},
		{"FILTER RUN '(ObjectType = Net)';", "Invalid Filter expression"},
	} {
		e := openVariantPair(t, "pair")
		err := e.Exec(c.cmd)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", c.cmd, err, c.want)
		}
	}
}

func TestVariantSync(t *testing.T) {
	e := openVariantPair(t, "pair")
	if err := e.Exec("VARIANT +V1; VARIANT V1 R1 NOPOPULATE '5k'; VARIANT V1 IC1 POPULATE '' HC; VARIANT V1;"); err != nil {
		t.Fatal(err)
	}
	b := e.Pair
	if b.AssemblyVariant() != "V1" || e.AssemblyVariant() != "V1" {
		t.Errorf("current variant %q/%q", e.AssemblyVariant(), b.AssemblyVariant())
	}
	r1, ic1 := b.elementByName("R1"), b.elementByName("IC1")
	if r1.Populate || r1.Value != "5k" || ic1.Value != "7400HCN" {
		t.Errorf("board: R1 populate %v value %q, IC1 value %q", r1.Populate, r1.Value, ic1.Value)
	}
	if err := e.Exec("VARIANT '';"); err != nil {
		t.Fatal(err)
	}
	if !r1.Populate || r1.Value != "" || ic1.Value != "7400LSN" {
		t.Errorf("default: R1 populate %v value %q, IC1 value %q", r1.Populate, r1.Value, ic1.Value)
	}
}

func TestFilterGroup(t *testing.T) {
	e := openVariantPair(t, "pair")
	for _, c := range []struct {
		expr string
		want string
	}{
		{"(ObjectType = Part) AND (Name = R*)", "R1 R2"},
		{"(Name = IC1A)", "IC1"},
		{"(Name = IC1)", ""},
		{"(ObjectType = Part) AND !(HasFootprint *0805*)", "IC1 GND1"},
		{"(ObjectType = Part) AND !(Name = R*)", "R1 R2"}, // "!" ignored on binary criteria
		{"(Name = R1) OR (Name = R2) AND (Name = R2)", "R1 R2"},
		{"(objecttype = part) and (name = r1)", "R1"},
		{"(ObjectType = Part) AND (InNet GND)", "R2 GND1"},
		{"(PositionX > 1)", "R2 GND1"}, // inch by default
		{"(DeviceName = 7400*)", "IC1"},
	} {
		if err := e.RunFilter(c.expr); err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		var parts []string
		for _, g := range e.Group {
			if g.Kind == RInstance {
				parts = append(parts, filterPartName(g.Ref))
			}
		}
		if got := strings.Join(parts, " "); got != c.want {
			t.Errorf("%s: parts %q, want %q", c.expr, got, c.want)
		}
	}
}

func filterPartName(r Ref) string {
	if in, ok := r.Obj.(*eagle.Instance); ok {
		return in.Part
	}
	return ""
}

func TestSpiceNumber(t *testing.T) {
	for s, want := range map[string]float64{"4.7k": 4700, "1Meg": 1e6, "10uF": 1e-5, "1pF": 1e-12, "1e-3": 1e-3, "100": 100} {
		if v, ok := spiceNumber(s); !ok || !cmpFloat(v, want, "=") {
			t.Errorf("%s: %v %v, want %v", s, v, ok, want)
		}
	}
	if _, ok := spiceNumber("47k5x"); ok {
		t.Error("47k5x parsed as a number")
	}
}
