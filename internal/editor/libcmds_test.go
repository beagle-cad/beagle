package editor

import (
	"testing"

	"beagle/internal/eagle"
)

// New pads, SMDs and pins: their names count on as Eagle numbers them,
// their parameters (size, roundness, shape, flags) are taken, and one may
// not land on another.
func TestPadSmdPin(t *testing.T) {
	e := openBase(t, "beagle-test.lbr")
	if err := e.Exec("EDIT NEWP.pac; GRID MM; PAD 1.6 OCTAGON 'X1' (0 0); PAD (2.54 0); PAD (5.08 0);"); err != nil {
		t.Fatal(err)
	}
	var pads []*eagle.Pad
	for _, it := range e.libPackage().Items {
		if p, ok := it.(*eagle.Pad); ok {
			pads = append(pads, p)
		}
	}
	if len(pads) != 3 || pads[0].Name != "X1" || pads[1].Name != "X2" || pads[2].Name != "X3" {
		t.Fatalf("pads %v", testPadNames(pads))
	}
	if pads[0].Shape != "octagon" || !near6(pads[0].Diameter.MM(), 1.6) {
		t.Errorf("first pad %+v", pads[0])
	}
	if err := e.Exec("SMD 0.6 1.2 -50 R90 'A' (0 5); SMD (1 5);"); err != nil {
		t.Fatal(err)
	}
	var smds []*eagle.Smd
	for _, it := range e.libPackage().Items {
		if s, ok := it.(*eagle.Smd); ok {
			smds = append(smds, s)
		}
	}
	if len(smds) != 2 || smds[0].Name != "A" || smds[1].Name != "B" {
		t.Fatalf("smds %d", len(smds))
	}
	if s := smds[0]; !near6(s.Dx.MM(), 0.6) || !near6(s.Dy.MM(), 1.2) || s.Roundness != 50 || s.Rot.Angle != 90 {
		t.Errorf("smd %+v", s)
	}
	// An SMD on a pad is refused (Eagle: "Can't place smd ... on pad").
	if err := e.Exec("SMD (0 0);"); err == nil {
		t.Error("an smd on a pad: no error")
	}
	e.Cancel()
	if err := e.Exec("EDIT NEWS.sym; PIN 'D0' (0 0); PIN (0 2.54);"); err != nil {
		t.Fatal(err)
	}
	var pins []string
	for _, it := range e.libSymbol().Items {
		if p, ok := it.(*eagle.Pin); ok {
			pins = append(pins, p.Name)
		}
	}
	if len(pins) != 2 || pins[0] != "D0" || pins[1] != "D1" {
		t.Errorf("pins %v", pins)
	}
	if nextName("X9") != "X10" || nextName("B") != "C" || nextName("X_") != "X_1" {
		t.Errorf("nextName: %s %s %s", nextName("X9"), nextName("B"), nextName("X_"))
	}
}

func testPadNames(ps []*eagle.Pad) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Name)
	}
	return out
}
