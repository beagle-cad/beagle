package hier

import (
	"strings"
	"testing"

	"beagle/internal/eagle"
)

func TestOffsetName(t *testing.T) {
	for _, c := range [][3]string{{"R17", "100", "R117"}, {"IC1", "200", "IC201"}, {"X", "100", "X100"}, {"U$3", "100", "U$103"}} {
		n := 0
		for _, ch := range c[1] {
			n = n*10 + int(ch-'0')
		}
		if got := OffsetName(c[0], n); got != c[2] {
			t.Errorf("OffsetName(%s, %s) = %s, want %s", c[0], c[1], got, c[2])
		}
	}
}

// TestFlatten expands a schematic made by Eagle (MODULE, PORT): module
// SUB used twice in the main schematic (once with offset 100) and once
// nested in module TOP2.
func TestFlatten(t *testing.T) {
	f, err := eagle.ReadFile("../../testdata/golden/export/hier-sub.sch/hier-sub.sch")
	if err != nil {
		t.Skip("golden not present")
	}
	fl := Flatten(f)
	if !fl.Hierarchical {
		t.Fatal("not hierarchical")
	}
	var parts []string
	for _, p := range fl.File.Drawing.Schematic.Parts.Parts {
		parts = append(parts, p.Name)
	}
	want := "R1 GND1 IC101 R101 GND101 SUB2:IC1 SUB2:R1 SUB2:GND1 TOP2-1:SUB1:IC1 TOP2-1:SUB1:R1 TOP2-1:SUB1:GND1"
	if got := strings.Join(parts, " "); got != want {
		t.Errorf("parts:\n got  %s\n want %s", got, want)
	}
	nets := map[string]bool{}
	for _, sh := range fl.File.Drawing.Schematic.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			nets[n.Name] = true
		}
	}
	for _, n := range []string{"GND", "SUB1:GND", "SUB1:X", "SUB1:A", "SUB1:VCC", "SUB2:GND", "TOP2-1:SUB1:X", "TOP2-1:SUB1:VCC"} {
		if !nets[n] {
			t.Errorf("net %s missing", n)
		}
	}
	if got := strings.Join(fl.SheetLabels, ","); got != "1,SUB:1,SUB:1,TOP2:1,SUB:1,* none *" {
		t.Errorf("sheet labels %s", got)
	}
	// The original is untouched.
	if f.Drawing.Schematic.Modules == nil || len(f.Drawing.Schematic.Parts.Parts) != 2 {
		t.Error("Flatten changed its input")
	}
}
