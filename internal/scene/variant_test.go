package scene

import (
	"math"
	"testing"

	"beagle/internal/eagle"
)

// The unpopulated mark spans the rectangles measured on Eagle's 1200 dpi
// exports of testdata/parity/base/pair.sch (R and NAND symbols), within
// a pixel (0.021 mm).
func TestUnpopulatedMarkBounds(t *testing.T) {
	f, err := eagle.ReadFile("../../testdata/parity/base/pair.sch")
	if err != nil {
		t.Skip(err)
	}
	syms := map[string]*eagle.Symbol{}
	for _, l := range f.Drawing.Schematic.Libraries.Libraries {
		for _, s := range l.Symbols.Symbols {
			syms[s.Name] = s
		}
	}
	for _, c := range []struct {
		sym              string
		minX, maxX, maxY float64
	}{
		{"R", -9.377, 9.377, 1.863},
		{"NAND", math.NaN(), 14.47, 5.27}, // Eagle's image clipped the left end
	} {
		b := symbolMarkBounds(syms[c.sym])
		near := func(got, want float64) bool { return math.IsNaN(want) || math.Abs(got-want) < 0.03 }
		if !near(b.Min.X, c.minX) || !near(b.Max.X, c.maxX) || !near(b.Max.Y, c.maxY) || !near(-b.Min.Y, c.maxY) {
			t.Errorf("%s: mark bounds %v, want x %.3f..%.3f, y ±%.3f", c.sym, b, c.minX, c.maxX, c.maxY)
		}
	}
}

// In the current variant V1 of variant.sch, R1 is not populated (an X on
// the Symbols layer) and R2 shows its variant value 10k.
func TestVariantSchematic(t *testing.T) {
	f, err := eagle.ReadFile("../../testdata/parity/base/variant.sch")
	if err != nil {
		t.Skip(err)
	}
	s := Schematic(f.Eagle, 0)
	marks := 0
	for _, it := range s.Items {
		if in, ok := it.Ref.(*eagle.Instance); ok && it.Layer == LayerSymbols && it.Owner == in && len(it.Shape) == 2 {
			if in.Part != "R1" {
				t.Errorf("mark on %s", in.Part)
			}
			marks++
		}
	}
	if marks != 1 {
		t.Errorf("%d unpopulated marks, want 1", marks)
	}
	p := f.Drawing.Schematic.Parts.Parts[1]
	if vp, pop := variantPart(p, "V1"); !pop || vp.Value.V != "10k" {
		t.Errorf("R2 in V1: populated %v value %q", pop, vp.Value.V)
	}
}

// An unpopulated element keeps its copper but loses its placement layers.
func TestUnpopulatedElement(t *testing.T) {
	f, err := eagle.ReadFile("../../testdata/parity/base/variant.brd")
	if err != nil {
		t.Skip(err)
	}
	s := Board(f.Eagle, BoardOptions{})
	copper := 0
	for _, it := range s.Items {
		el, ok := it.Owner.(*eagle.Element)
		if !ok || el.Name != "R1" {
			continue
		}
		if PlacementLayers[it.Layer] {
			t.Errorf("R1 drawn on layer %d", it.Layer)
		}
		if it.Layer == 1 {
			copper++
		}
	}
	if copper == 0 {
		t.Error("R1's SMDs are missing")
	}
}
