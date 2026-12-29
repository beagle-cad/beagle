package editor

import (
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// Eagle's lists of text sizes and widths are the same lengths in every
// grid unit, shown in the grid's (Eagle 9.6.1, the TEXT and LINE parameter
// toolbars and Properties alike, on boards in each unit).
func TestUnitLists(t *testing.T) {
	sizes := map[string]string{
		"mm":  "0.254 0.3048 0.4064 0.6096 0.8128 1.016 1.27 1.4224 1.6764 1.778 1.9304 2.1844 2.54 3.81 5.08 6.4516",
		"in":  "0.01 0.012 0.016 0.024 0.032 0.04 0.05 0.056 0.066 0.07 0.076 0.086 0.1 0.15 0.2 0.254",
		"mil": "10 12 16 24 32 40 50 56 66 70 76 86 100 150 200 254",
		"mic": "254 304.8 406.4 609.6 812.8 1016 1270 1422.4 1676.4 1778 1930.4 2184.4 2540 3810 5080 6451.6",
	}
	widths := map[string]string{
		"mm":  "0.0762 0.1016 0.127 0.15 0.1524 0.2 0.2032 0.254 0.3048 0.4064 0.508 0.6096 0.8128 1.016 1.27 2.54",
		"in":  "0.003 0.004 0.005 0.00590551 0.006 0.00787402 0.008 0.01 0.012 0.016 0.02 0.024 0.032 0.04 0.05 0.1",
		"mil": "3 4 5 5.90551 6 7.87402 8 10 12 16 20 24 32 40 50 100",
		"mic": "76.2 101.6 127 150 152.4 200 203.2 254 304.8 406.4 508 609.6 812.8 1016 1270 2540",
	}
	list := func(mms []float64, unit string) string {
		var s []string
		for _, v := range mms {
			s = append(s, FormatLength(v, unit))
		}
		return strings.Join(s, " ")
	}
	for unit, want := range sizes {
		if got := list(TextSizesMM, unit); got != want {
			t.Errorf("sizes in %s:\n got %s\nwant %s", unit, got, want)
		}
	}
	for unit, want := range widths {
		if got := list(WidthsMM, unit); got != want {
			t.Errorf("widths in %s:\n got %s\nwant %s", unit, got, want)
		}
	}
	// Eagle's LINE toolbar Radius list, mm values that aren't whole in mil
	// or inch.
	if got := list([]float64{1, 2, 7.5, 10}, "mil"); got != "39.37008 78.74016 295.27559 393.70079" {
		t.Errorf("radii in mil: %s", got)
	}
	if got := list([]float64{1, 2.5, 10}, "in"); got != "0.03937008 0.0984252 0.39370079" {
		t.Errorf("radii in inch: %s", got)
	}
}

// A text's Properties offer the sizes in the grid's unit, and the one
// chosen is read in it.
func TestPropertiesSizeUnit(t *testing.T) {
	e := openBase(t, "empty.brd")
	if err := e.Exec("GRID MM; LAYER 21; TEXT 'ABC' R0 (10.16 10.16); GRID INCH;"); err != nil {
		t.Fatal(err)
	}
	var r Ref
	e.eachObject(func(x Ref) {
		if _, ok := x.Obj.(*eagle.Text); ok {
			r = x
		}
	})
	if r.Obj == nil {
		t.Fatal("no text")
	}
	var choices []string
	for _, p := range e.Properties(r) {
		if p.Name == "Size" {
			choices = p.Choices
		}
	}
	if strings.Join(choices, " ") != "0.01 0.012 0.016 0.024 0.032 0.04 0.05 0.056 0.066 0.07 0.076 0.086 0.1 0.15 0.2 0.254" {
		t.Fatalf("Size choices with an inch grid: %v", choices)
	}
	if err := e.SetProperties(r, map[string]string{"Size": "0.1"}); err != nil {
		t.Fatal(err)
	}
	for _, p := range e.Properties(r) {
		if p.Name == "Size" && p.Value != "0.1" {
			t.Errorf("Size after choosing 0.1 inch: %s", p.Value)
		}
	}
	// A size with a unit is read in it whatever the grid.
	if err := e.Exec("GRID MM; CHANGE SIZE 70mil (10.16 10.16);"); err != nil {
		t.Fatal(err)
	}
	for _, p := range e.Properties(r) {
		if p.Name == "Size" && p.Value != "1.778" {
			t.Errorf("Size after CHANGE SIZE 70mil, in mm: %s", p.Value)
		}
	}
}
