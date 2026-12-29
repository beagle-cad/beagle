package editor

import (
	"math"
	"testing"

	"beagle/internal/eagle"
)

// alignBoxes returns the ALIGN bounding boxes of all elements of a board.
func alignBoxes(t *testing.T, e *Editor) []alignItem {
	t.Helper()
	if err := e.Exec("GROUP ALL;"); err != nil {
		t.Fatal(err)
	}
	var out []alignItem
	for _, it := range e.alignItems() {
		if _, ok := it.ref.Obj.(*eagle.Element); ok {
			out = append(out, it)
		}
	}
	if len(out) != 3 {
		t.Fatalf("got %d elements, want 3", len(out))
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-3 }

func TestAlignEdgesAndCenters(t *testing.T) {
	for _, tc := range []struct {
		mode string
		val  func(it alignItem) float64
	}{
		{"TOP", func(it alignItem) float64 { return it.box.Max.Y }},
		{"BOTTOM", func(it alignItem) float64 { return it.box.Min.Y }},
		{"LEFT", func(it alignItem) float64 { return it.box.Min.X }},
		{"RIGHT", func(it alignItem) float64 { return it.box.Max.X }},
		{"HCENTER", func(it alignItem) float64 { return (it.box.Min.Y + it.box.Max.Y) / 2 }},
		{"VCENTER", func(it alignItem) float64 { return (it.box.Min.X + it.box.Max.X) / 2 }},
	} {
		e := openBase(t, "pair.brd")
		if err := e.Exec("GRID MM; MOVE R2 (50 33); GROUP ALL; ALIGN " + tc.mode + ";"); err != nil {
			t.Fatal(err)
		}
		its := alignBoxes(t, e)
		for _, it := range its[1:] {
			if !near(tc.val(it), tc.val(its[0])) {
				t.Errorf("ALIGN %s: %v vs %v", tc.mode, tc.val(it), tc.val(its[0]))
			}
		}
	}
}

func TestAlignDistribute(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("GRID MM; MOVE R1 (31 20); GROUP ALL; ALIGN HDISTRIBUTE;"); err != nil {
		t.Fatal(err)
	}
	its := alignBoxes(t, e)
	// IC1, R1, R2 from left to right: equal gaps.
	g1 := its[1].box.Min.X - its[0].box.Max.X
	g2 := its[2].box.Min.X - its[1].box.Max.X
	if !near(g1, g2) {
		t.Errorf("gaps %v and %v differ", g1, g2)
	}
	if err := e.Exec("GROUP (35 15) (60 15) (60 25) (>35 25); ALIGN VDISTRIBUTE;"); err == nil {
		t.Error("distributing two objects should fail")
	}
}

func TestAlignGrid(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("GRID MM 1; MOVE R1 (40.3 20.6); GROUP ALL; ALIGN GRID;"); err != nil {
		t.Fatal(err)
	}
	el := e.elementByName("R1")
	if el.X.MM() != 40 || el.Y.MM() != 21 {
		t.Errorf("R1 at %v %v, want 40 21", el.X.MM(), el.Y.MM())
	}
	// Elements on the grid stay where they are.
	if ic := e.elementByName("IC1"); ic.X.MM() != 20 || ic.Y.MM() != 20 {
		t.Errorf("IC1 moved to %v %v", ic.X.MM(), ic.Y.MM())
	}
}

func TestAlignOnlyLayout(t *testing.T) {
	e := openBase(t, "pair.sch")
	if err := e.Exec("GROUP ALL; ALIGN TOP;"); err == nil {
		t.Error("ALIGN in a schematic should fail")
	}
}
