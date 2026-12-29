package editor

import (
	"beagle/internal/testfix"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// MOVE's parameter toolbar turns the object attached (its Angle list).
func TestMoveToolbarRotation(t *testing.T) {
	e, err := Open(testfix.Path("../../testdata/parity/base/{base}.brd"))
	if err != nil {
		t.Fatal(err)
	}
	e.PickTol = 0.5
	if err := e.Exec("GRID MM; MOVE"); err != nil {
		t.Fatal(err)
	}
	name := testfix.Pick("TestMoveToolbarRotation/element", "U2")
	if err := e.MouseClick(testfix.Pick("TestMoveToolbarRotation/at", geom.Pt{X: 40, Y: 40}), false, false, false, false); err != nil {
		t.Fatal(err)
	}
	r, ok := e.ActiveRotation()
	if !ok || r.Angle != 0 {
		t.Fatalf("attached %s: %v %v", name, r, ok)
	}
	if err := e.SetActiveRotation(eagle.Rotation{Angle: 90}); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.ActiveRotation(); r.Angle != 90 {
		t.Errorf("after Angle 90: %v", r)
	}
	if el := e.elementByName(name); el.Rot.Angle != 90 {
		t.Errorf("%s rot %v", name, el.Rot)
	}
}
