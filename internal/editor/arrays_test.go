package editor

import (
	"sort"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func itemNames[T any](items []eagle.Elem, name func(T) string) []string {
	var out []string
	for _, it := range items {
		if v, ok := any(it).(T); ok {
			out = append(out, name(v))
		}
	}
	sort.Strings(out)
	return out
}

// PADARRAY, SMDARRAY and PINARRAY make count objects named base+start..,
// on the sides given (the cases tools/parity compares with Eagle).
func TestArrays(t *testing.T) {
	e := openBase(t, "beagle-test.lbr")
	if err := e.Exec("EDIT ARRAYP.pac; GRID MM; PADARRAY LR P 1 8 2.54 2.54 MM ON ON ON OFF;"); err != nil {
		t.Fatal(err)
	}
	pads := itemNames(e.libPackage().Items, func(p *eagle.Pad) string { return p.Name })
	if len(pads) != 8 || pads[0] != "P1" || pads[7] != "P8" {
		t.Errorf("pads %v", pads)
	}
	// Two columns (left and right) of four.
	cols := map[eagle.Coord]int{}
	for _, it := range e.libPackage().Items {
		if p, ok := it.(*eagle.Pad); ok {
			cols[p.X]++
		}
	}
	if len(cols) != 2 {
		t.Errorf("columns %v", cols)
	}
	for x, n := range cols {
		if n != 4 {
			t.Errorf("column at %v: %d pads", x.MM(), n)
		}
	}
	if err := e.Exec("EDIT ARRAYS.pac; SMDARRAY TB S 3 10 1.27 1.27 MM ON ON ON OFF;"); err != nil {
		t.Fatal(err)
	}
	if s := itemNames(e.libPackage().Items, func(p *eagle.Smd) string { return p.Name }); len(s) != 10 {
		t.Errorf("smds %v", s)
	} else if !contains(s, "S3") || !contains(s, "S12") {
		t.Errorf("smd names %v", s)
	}
	if err := e.Exec("EDIT ARRAYSYM.sym; PINARRAY LRTB A 0 12 ON ON ON OFF;"); err != nil {
		t.Fatal(err)
	}
	if p := itemNames(e.libSymbol().Items, func(p *eagle.Pin) string { return p.Name }); len(p) != 12 || !contains(p, "A0") || !contains(p, "A11") {
		t.Errorf("pins %v", p)
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// PATTERN LINEAR: count copies of the object at the spacing from the
// first; PATTERN CIRCULAR: on a circle round the centre.
func TestPattern(t *testing.T) {
	e := openBase(t, "empty.brd")
	if err := e.Exec("GRID MM; VIA 'S' 0.6 (0 0); PATTERN LINEAR 4 2 MM 0 MM (0 0) (10 0);"); err != nil {
		t.Fatal(err)
	}
	var xs []float64
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if v, ok := it.(*eagle.Via); ok {
				xs = append(xs, v.X.MM())
			}
		}
	}
	sort.Float64s(xs)
	if len(xs) < 4 {
		t.Fatalf("vias at %v", xs)
	}
	for i := 1; i < len(xs); i++ {
		if d := xs[i] - xs[i-1]; d < 1.99 || d > 10.01 {
			t.Errorf("vias at %v", xs)
			break
		}
	}
	c := openBase(t, "empty.brd")
	if err := c.Exec("GRID MM; LAYER 21; CIRCLE 0.2 (10 0) (11 0); PATTERN CIRCULAR 4 90 (11 0) (0 0) (10 0);"); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range c.File.Drawing.Board.Plain.Items {
		if _, ok := it.(*eagle.Circle); ok {
			n++
		}
	}
	if n < 4 {
		t.Errorf("%d circles after a circular pattern of 4", n)
	}
}

// SLICE cuts the wires a line crosses, leaving a gap.
func TestSlice(t *testing.T) {
	e := openBase(t, "empty.brd")
	if err := e.Exec("GRID MM; LAYER 21; WIRE 0.2 (0 0) (10 0); WIRE 0.2 (0 2) (10 2); SLICE (5 -1) (5 3);"); err != nil {
		t.Fatal(err)
	}
	var ws []*eagle.Wire
	for _, it := range e.File.Drawing.Board.Plain.Items {
		if w, ok := it.(*eagle.Wire); ok {
			ws = append(ws, w)
		}
	}
	if len(ws) != 4 {
		t.Fatalf("%d wires after slicing two", len(ws))
	}
	for _, w := range ws {
		lo, hi := w.X1.MM(), w.X2.MM()
		if lo > hi {
			lo, hi = hi, lo
		}
		if lo < 5 && hi > 5 {
			t.Errorf("a wire still crosses the slice: %v..%v", lo, hi)
		}
	}
	if p := e.Prompt(); p == "" {
		t.Error("no prompt after slicing")
	}
	// A line that crosses nothing: Eagle's "No lines sliced!".
	if err := e.Exec("SLICE (20 -1)"); err != nil {
		t.Fatal(err)
	}
	if err := e.MouseClick(geomPt(20, 3), false, false, false, false); err != nil {
		t.Fatal(err)
	}
	if p := e.Prompt(); p != "No lines sliced! Left-click to define slice line" {
		t.Errorf("prompt %q", p)
	}
}

func geomPt(x, y float64) geom.Pt { return geom.Pt{X: x, Y: y} }
