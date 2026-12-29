package editor

import (
	"beagle/internal/testfix"
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// REPOSITION's Name / Value / Name & Value at a spot, against Eagle's
// results: the attributes as Eagle saved them (the capacitor's: the outline's 0.127 mm at the top and bottom only).
func TestRepositionPlaces(t *testing.T) {
	// The parts clicked (modes.py): the synthetic pair's U3, R1 and C1.
	ic, r, c := testfix.Pick("TestRepositionPlaces/ic", "U3"), testfix.Pick("TestRepositionPlaces/resistor", "R1"), testfix.Pick("TestRepositionPlaces/capacitor", "C1")
	cases := []struct {
		dir, el, what string
		spot          int
	}{
		{"repos-name-tl", ic, "name", 0}, {"repos-value-br", ic, "value", 8},
		{"repos-both-mc", ic, "both", 4}, {"repos-both-br", ic, "both", 8},
		{"repos-name-ml", ic, "name", 3}, {"repos-value-mc", ic, "value", 4},
		{"repos-name-tm", ic, "name", 1}, {"repos-value-mr", ic, "value", 5},
		{"repos-both-tl", ic, "both", 0}, {"repos-both-ml", ic, "both", 3},
		{"repos-r5-tl", r, "name", 0}, {"repos-r5-br", r, "value", 8},
		{"repos-c9-tl", c, "name", 0}, {"repos-c9-br", c, "value", 8},
	}
	attrRe := regexp.MustCompile(`<attribute name="(NAME|VALUE)"[^>]*/>`)
	for _, c := range cases {
		want, err := os.ReadFile(testfix.UIRef("../../docs/ref/eagle-ui/modes/" + c.dir + testfix.Name("/{base}.brd")))
		if err != nil {
			t.Skip(err)
		}
		e, err := Open(testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"))
		if err != nil {
			t.Fatal(err)
		}
		el := e.elementByName(c.el)
		e.Params.ReposWhat, e.Params.ReposSpot = c.what, c.spot
		e.placeTexts(el)
		var buf bytes.Buffer
		if err := eagle.Write(&buf, e.File.Eagle); err != nil {
			t.Fatal(err)
		}
		b := buf.Bytes()
		elRe := regexp.MustCompile(`(?s)<element name="` + c.el + `".*?</element>`)
		got := strings.Join(attrRe.FindAllString(elRe.FindString(string(b)), -1), "\n")
		exp := strings.Join(attrRe.FindAllString(elRe.FindString(string(want)), -1), "\n")
		if got != exp {
			t.Errorf("%s:\n got %s\nwant %s", c.dir, got, exp)
		}
	}
}
