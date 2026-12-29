package editor

import (
	"math"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func TestCurveThrough(t *testing.T) {
	for _, c := range []struct {
		a, b, p geom.Pt
		want    float64
	}{
		{geom.Pt{X: 10, Y: 10}, geom.Pt{X: 30, Y: 10}, geom.Pt{X: 20, Y: 15}, -106.260205},
		{geom.Pt{X: 10, Y: 10}, geom.Pt{X: 30, Y: 10}, geom.Pt{X: 20, Y: 5}, 106.260205},
		{geom.Pt{X: 10, Y: 10}, geom.Pt{X: 30, Y: 10}, geom.Pt{X: 20, Y: -5}, 225.23972},
	} {
		got, ok := curveThrough(c.a, c.b, c.p)
		if !ok || math.Abs(roundCurve(got)-c.want) > 1e-6 {
			t.Errorf("curveThrough(%v %v %v) = %v, want %v", c.a, c.b, c.p, got, c.want)
		}
	}
	if _, ok := curveThrough(geom.Pt{}, geom.Pt{X: 10}, geom.Pt{X: 5}); ok {
		t.Error("a point on the chord gave an arc")
	}
}

// MOVE with Ctrl reshapes rectangles and circles; a rectangle's middle
// stays (tools/parity brd-move-ctrl-*).
func TestMoveCtrlShapes(t *testing.T) {
	e := openBase(t, "empty.brd")
	if err := e.Exec("GRID MM; LAYER 21; RECT (10 10) (20 20); MOVE (C 20 20) (25 30); MOVE (C 15 20) (15 18);" +
		" CIRCLE (50 50) (52 50); MOVE (C 52 50) (55 50);"); err != nil {
		t.Fatal(err)
	}
	var r *eagle.Rectangle
	var ci *eagle.Circle
	for _, it := range e.File.Drawing.Board.Plain.Items {
		switch o := it.(type) {
		case *eagle.Rectangle:
			r = o
		case *eagle.Circle:
			ci = o
		}
	}
	if r == nil || r.X1.MM() != 10 || r.Y1.MM() != 10 || r.X2.MM() != 25 || r.Y2.MM() != 30 {
		t.Errorf("rectangle %+v", r)
	}
	if ci == nil || ci.Radius.MM() != 5 || ci.X.MM() != 50 {
		t.Errorf("circle %+v", ci)
	}
}

// PAD and SMD refuse a point another contact holds, as Eagle does.
func TestPadOnPad(t *testing.T) {
	e := openBase(t, "beagle-test.lbr")
	if err := e.Exec("EDIT R0805.pac; GRID MM; PAD (5 5);"); err != nil {
		t.Fatal(err)
	}
	err := e.Exec("SMD (5 5);")
	if err == nil || !strings.Contains(err.Error(), "Can't place smd  on pad ") {
		t.Fatalf("SMD on a pad: %v", err)
	}
	if err := e.Exec("SMD (5.3 5);"); err != nil {
		t.Fatalf("SMD beside a pad: %v", err)
	}
}
