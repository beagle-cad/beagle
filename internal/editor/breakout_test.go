package editor

import (
	"reflect"
	"testing"

	"beagle/internal/eagle"
)

func TestBusMembers(t *testing.T) {
	for in, want := range map[string][]string{
		"D[0..3]":          {"D0", "D1", "D2", "D3"},
		"DATA:A[2..0],B,C": {"A2", "A1", "A0", "B", "C"},
		"VCC":              {"VCC"},
	} {
		if got := busMembers(in); !reflect.DeepEqual(got, want) {
			t.Errorf("busMembers(%q) = %v, want %v", in, got, want)
		}
	}
}

// breakoutNet returns the wires ([x1 y1 x2 y2] in mm) and label positions
// of the named net.
func breakoutNet(e *Editor, name string) (wires [][4]float64, labels [][2]float64) {
	for _, n := range e.sheet().Nets.Nets {
		if n.Name != name {
			continue
		}
		for _, s := range n.Segments {
			for _, it := range s.Items {
				switch o := it.(type) {
				case *eagle.Wire:
					wires = append(wires, [4]float64{o.X1.MM(), o.Y1.MM(), o.X2.MM(), o.Y2.MM()})
				case *eagle.Label:
					labels = append(labels, [2]float64{o.X.MM(), o.Y.MM()})
				}
			}
		}
	}
	return
}

// TestBreakoutBus checks the default shape Eagle previews: nets one grid
// step apart from the click, a 45 degree step away from the bus, then
// straight on with room for the label.
func TestBreakoutBus(t *testing.T) {
	e := openBase(t, "empty.sch")
	if err := e.Exec("GRID MM; BUS 'D[0..3]' (0 0) (40.64 0); BREAKOUTBUS (10.16 0);"); err != nil {
		t.Fatal(err)
	}
	w, l := breakoutNet(e, "D1")
	want := [][4]float64{{12.7, 0, 10.16, -2.54}, {10.16, -2.54, 10.16, -10.16}}
	if !reflect.DeepEqual(w, want) || !reflect.DeepEqual(l, [][2]float64{{10.16, -7.62}}) {
		t.Errorf("D1: wires %v labels %v", w, l)
	}
	// A vertical bus breaks out to the right, downwards from the click;
	// a second click places the group (Eagle): the last net's
	// leg in line with it, slants two steps deep, the legs run to it.
	if err := e.Exec("BUS 'A[0..1]' (50.8 0) (50.8 40.64); BREAKOUTBUS (50.8 20.32) (71.12 20.32);"); err != nil {
		t.Fatal(err)
	}
	w, _ = breakoutNet(e, "A1")
	want = [][4]float64{{50.8, 17.78, 55.88, 20.32}, {55.88, 20.32, 71.12, 20.32}}
	if !reflect.DeepEqual(w, want) {
		t.Errorf("A1: wires %v", w)
	}
}
