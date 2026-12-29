package editor

import (
	"math"
	"testing"

	"beagle/internal/eagle"
)

// firstOf is the first object of type T in the board's or library
// package's plain, signals or package items, or the sheet's.
func firstOf[T any](e *Editor) T {
	var zero T
	look := func(items []eagle.Elem) (T, bool) {
		for _, it := range items {
			if v, ok := any(it).(T); ok {
				return v, true
			}
		}
		return zero, false
	}
	if b := e.File.Drawing.Board; b != nil {
		if b.Plain != nil {
			if v, ok := look(b.Plain.Items); ok {
				return v
			}
		}
		if b.Signals != nil {
			for _, s := range b.Signals.Signals {
				if v, ok := look(s.Items); ok {
					return v
				}
			}
		}
	}
	if p := e.libPackage(); p != nil {
		if v, ok := look(p.Items); ok {
			return v
		}
	}
	if s := e.libSymbol(); s != nil {
		if v, ok := look(s.Items); ok {
			return v
		}
	}
	return zero
}

func near6(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestChangeBoardObjects(t *testing.T) {
	for _, c := range []struct {
		name, setup, change string
		check               func(e *Editor) bool
	}{
		{"wire width", "LAYER 1; WIRE 'S' 0.2 (0 0) (10 0);", "CHANGE WIDTH 0.5 (5 0);",
			func(e *Editor) bool { return near6(firstOf[*eagle.Wire](e).Width.MM(), 0.5) }},
		{"wire layer", "LAYER 1; WIRE 'S' 0.2 (0 0) (10 0);", "CHANGE LAYER 16 (5 0);",
			func(e *Editor) bool { return firstOf[*eagle.Wire](e).Layer == 16 }},
		{"wire style", "LAYER 21; WIRE 0.2 (0 0) (10 0);", "CHANGE STYLE DASHDOT (5 0);",
			func(e *Editor) bool { return firstOf[*eagle.Wire](e).Style == "dashdot" }},
		{"arc cap", "LAYER 21; WIRE 0.2 (0 0) +90 (10 0);", "CHANGE CAP FLAT (10 0);",
			func(e *Editor) bool { w := firstOf[*eagle.Wire](e); return w != nil && w.Curve != 0 && w.Cap == "flat" }},
		{"via drill", "VIA 'S' 0.6 (5 5);", "CHANGE DRILL 0.4 (5 5);",
			func(e *Editor) bool { return near6(firstOf[*eagle.Via](e).Drill.MM(), 0.4) }},
		{"via diameter", "VIA 'S' 0.6 (5 5);", "CHANGE DIAMETER 1 (5 5);",
			func(e *Editor) bool { return near6(firstOf[*eagle.Via](e).Diameter.MM(), 1) }},
		{"via shape", "VIA 'S' 0.6 (5 5);", "CHANGE SHAPE OCTAGON (5 5);",
			func(e *Editor) bool { return firstOf[*eagle.Via](e).Shape == "octagon" }},
		{"text size", "LAYER 21; TEXT 'ABC' (0 0);", "CHANGE SIZE 3 (0 0);",
			func(e *Editor) bool { return near6(firstOf[*eagle.Text](e).Size.MM(), 3) }},
		// RATIO changes only a vector font text's (Eagle).
		{"text ratio", "LAYER 21; CHANGE FONT VECTOR; TEXT 'ABC' (0 0);", "CHANGE RATIO 15 (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Text](e).Ratio == 15 }},
		{"text font", "LAYER 21; TEXT 'ABC' (0 0);", "CHANGE FONT FIXED (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Text](e).Font == "fixed" }},
		{"text value", "LAYER 21; TEXT 'ABC' (0 0);", "CHANGE TEXT 'XYZ' (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Text](e).Text == "XYZ" }},
		{"text align", "LAYER 21; TEXT 'ABC' (0 0);", "CHANGE ALIGN CENTER (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Text](e).Align == "center" }},
		{"line distance", "LAYER 21; TEXT 'ABC' (0 0);", "CHANGE LINEDISTANCE 80 (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Text](e).Distance == 80 }},
		{"polygon pour", "LAYER 1; POLYGON 'G' 0.3 (0 0) (10 0) (10 10) (0 10) (0 0);", "CHANGE POUR HATCH (0 5);",
			func(e *Editor) bool { return firstOf[*eagle.Polygon](e).Pour == "hatch" }},
		{"polygon spacing", "LAYER 1; POLYGON 'G' 0.3 (0 0) (10 0) (10 10) (0 10) (0 0);", "CHANGE SPACING 2 (0 5);",
			func(e *Editor) bool { return near6(firstOf[*eagle.Polygon](e).Spacing.V.MM(), 2) }},
		{"polygon thermals", "LAYER 1; POLYGON 'G' 0.3 (0 0) (10 0) (10 10) (0 10) (0 0);", "CHANGE THERMALS OFF (0 5);",
			func(e *Editor) bool { return !firstOf[*eagle.Polygon](e).Thermals }},
		{"polygon width", "LAYER 1; POLYGON 'G' 0.3 (0 0) (10 0) (10 10) (0 10) (0 0);", "CHANGE WIDTH 0.5 (0 5);",
			func(e *Editor) bool { return near6(firstOf[*eagle.Polygon](e).Width.MM(), 0.5) }},
		{"circle width", "LAYER 21; CIRCLE 0.2 (5 5) (7 5);", "CHANGE WIDTH 0 (7 5);",
			func(e *Editor) bool { return firstOf[*eagle.Circle](e).Width == 0 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := openBase(t, "empty.brd")
			if err := e.Exec("GRID MM; " + c.setup); err != nil {
				t.Fatal(err)
			}
			if err := e.Exec(c.change); err != nil {
				t.Fatal(err)
			}
			if !c.check(e) {
				t.Errorf("%s: not changed", c.change)
			}
			// One UNDO takes it back.
			if err := e.Exec("UNDO;"); err != nil {
				t.Fatal(err)
			}
			if func() (kept bool) {
				defer func() {
					if recover() != nil {
						kept = false // the object itself is gone
					}
				}()
				return c.check(e)
			}() {
				t.Errorf("%s: UNDO kept the change", c.change)
			}
		})
	}
}

// CHANGE with a value but no object sets the preset for new objects; a bad
// value is an error.
func TestChangePresetsAndErrors(t *testing.T) {
	e := openBase(t, "empty.brd")
	if err := e.Exec("GRID MM; CHANGE WIDTH 0.7; LAYER 1; WIRE 'S' (0 0) (10 0);"); err != nil {
		t.Fatal(err)
	}
	if w := firstOf[*eagle.Wire](e); w == nil || !near6(w.Width.MM(), 0.7) {
		t.Errorf("preset width: %+v", w)
	}
	for _, bad := range []string{"CHANGE SHAPE TRIANGLE;", "CHANGE THERMALS MAYBE;", "CHANGE LAYER NOWHERE;", "CHANGE POUR WAVY;"} {
		if err := e.Exec(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
		e.Cancel()
	}
}

// Library objects: an SMD's roundness and stop, a pad's shape and first
// flag, a pin's direction, function, length, visibility and swap level.
func TestChangeLibraryObjects(t *testing.T) {
	for _, c := range []struct {
		name, edit, setup, change string
		check                     func(e *Editor) bool
	}{
		{"smd roundness", "EDIT X.pac;", "SMD 1 2 (0 0);", "CHANGE ROUNDNESS 50 (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Smd](e).Roundness == 50 }},
		{"smd stop", "EDIT X.pac;", "SMD 1 2 (0 0);", "CHANGE STOP OFF (0 0);",
			func(e *Editor) bool { return !firstOf[*eagle.Smd](e).Stop }},
		{"smd cream", "EDIT X.pac;", "SMD 1 2 (0 0);", "CHANGE CREAM OFF (0 0);",
			func(e *Editor) bool { return !firstOf[*eagle.Smd](e).Cream }},
		{"smd size", "EDIT X.pac;", "SMD 1 2 (0 0);", "CHANGE SMD 0.5 0.8 (0 0);",
			func(e *Editor) bool {
				s := firstOf[*eagle.Smd](e)
				return near6(s.Dx.MM(), 0.5) && near6(s.Dy.MM(), 0.8)
			}},
		{"pad shape", "EDIT X.pac;", "PAD (0 0);", "CHANGE SHAPE SQUARE (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Pad](e).Shape == "square" }},
		{"pad first", "EDIT X.pac;", "PAD (0 0);", "CHANGE FIRST ON (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Pad](e).First }},
		{"pad drill", "EDIT X.pac;", "PAD (0 0);", "CHANGE DRILL 1.1 (0 0);",
			func(e *Editor) bool { return near6(firstOf[*eagle.Pad](e).Drill.MM(), 1.1) }},
		{"pin direction", "EDIT X.sym;", "PIN 'A' (0 0);", "CHANGE DIRECTION OUT (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Pin](e).Direction == "out" }},
		{"pin function", "EDIT X.sym;", "PIN 'A' (0 0);", "CHANGE FUNCTION DOT (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Pin](e).Function == "dot" }},
		{"pin length", "EDIT X.sym;", "PIN 'A' (0 0);", "CHANGE LENGTH SHORT (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Pin](e).Length == "short" }},
		{"pin visible", "EDIT X.sym;", "PIN 'A' (0 0);", "CHANGE VISIBLE PAD (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Pin](e).Visible == "pad" }},
		{"pin swaplevel", "EDIT X.sym;", "PIN 'A' (0 0);", "CHANGE SWAPLEVEL 3 (0 0);",
			func(e *Editor) bool { return firstOf[*eagle.Pin](e).Swaplevel == 3 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := openBase(t, "beagle-test.lbr")
			if err := e.Exec(c.edit + " GRID MM; " + c.setup); err != nil {
				t.Fatal(err)
			}
			if err := e.Exec(c.change); err != nil {
				t.Fatal(err)
			}
			if !c.check(e) {
				t.Errorf("%s: not changed", c.change)
			}
		})
	}
}
