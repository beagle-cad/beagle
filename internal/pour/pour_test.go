package pour_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/geom"
	"beagle/internal/poly"
	"beagle/internal/pour"
	"beagle/internal/scene"
)

// board types the script into an empty board (6 mil clearances).
func board(t *testing.T, script string) *eagle.File {
	t.Helper()
	f, err := eagle.ReadFile("../../testdata/parity/base/empty.brd")
	if err != nil {
		t.Skip(err)
	}
	e, err := editor.New(f, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("GRID MM; SET CONFIRM YES; " + script); err != nil {
		t.Fatal(err)
	}
	return f
}

func pourAll(f *eagle.File) []pour.Result {
	return pour.Board(f.Drawing.Board, scene.Board(f.Eagle, scene.BoardOptions{}), nil)
}

func copperOf(t *testing.T, res []pour.Result, sig string) geom.Shape {
	t.Helper()
	var s geom.Shape
	for _, r := range res {
		if r.Signal != nil && r.Signal.Name == sig {
			s = append(s, r.Copper...)
		}
	}
	return s
}

const square = "(0 0) (20 0) (20 20) (0 20) (0 0)"

// Other signals' copper is kept clear by the design rules' clearance; the
// polygon's own signal's via joins solid, or through four spokes with
// Thermals for vias on (slThermalsForVias).
func TestPourClearanceAndThermals(t *testing.T) {
	const script = "LAYER 1; POLYGON 'GND' 0.254 " + square + "; WIRE 'S1' 0.254 (5 10) (15 10); VIA 'GND' 0.6 (10 15);"
	solid := copperOf(t, pourAll(board(t, script)), "GND")
	for _, p := range []geom.Pt{{X: 10.5, Y: 15.5}, {X: 10.6, Y: 15}} {
		if !poly.Contains(solid, p) {
			t.Errorf("thermals for vias off: no copper at %v", p)
		}
	}
	dru := filepath.Join(t.TempDir(), "th.dru")
	os.WriteFile(dru, []byte("slThermalsForVias = 1\n"), 0o644)
	f := board(t, script+" DRC MERGE '"+filepath.ToSlash(dru)+"';")
	c := copperOf(t, pourAll(f), "GND")
	if len(c) == 0 {
		t.Fatal("no copper")
	}
	a := poly.Area(c)
	if a <= 300 || a >= 20.254*20.254 {
		t.Errorf("area %.2f mm2", a)
	}
	// The track's edge is 0.127 from its centre; 6 mil (0.1524) of
	// clearance beyond it no copper.
	for _, p := range []geom.Pt{{X: 10, Y: 10}, {X: 10, Y: 10.27}, {X: 10, Y: 9.73}, {X: 15.2, Y: 10}} {
		if poly.Contains(c, p) {
			t.Errorf("copper at %v, too close to S1", p)
		}
	}
	for _, p := range []geom.Pt{{X: 10, Y: 10.6}, {X: 10, Y: 9.4}, {X: 2, Y: 2}} {
		if !poly.Contains(c, p) {
			t.Errorf("no copper at %v", p)
		}
	}
	// The thermal: copper on the spokes (up, down, left, right of the
	// via) across the gap round it, none on the diagonals at the same
	// distance.
	// The via's copper is 0.858 mm across (0.35 drill, 10 mil restring);
	// 0.5 mm from its centre is in its isolation gap.
	r := 0.5
	for _, d := range []geom.Pt{{X: r}, {X: -r}, {Y: r}, {Y: -r}} {
		if p := (geom.Pt{X: 10 + d.X, Y: 15 + d.Y}); !poly.Contains(c, p) {
			t.Errorf("no spoke at %v", p)
		}
	}
	q := r / math.Sqrt2
	for _, d := range []geom.Pt{{X: q, Y: q}, {X: -q, Y: -q}} {
		if p := (geom.Pt{X: 10 + d.X, Y: 15 + d.Y}); poly.Contains(c, p) {
			t.Errorf("copper on the diagonal at %v (no thermal gap)", p)
		}
	}
}

// A larger isolate keeps the copper further away.
func TestPourIsolate(t *testing.T) {
	// (A polygon pours only where it joins its signal's other copper: the
	// via.)
	near := poly.Area(copperOf(t, pourAll(board(t, "LAYER 1; POLYGON 'GND' 0.254 "+square+"; VIA 'GND' 0.6 (2 2); WIRE 'S1' 0.254 (5 10) (15 10);")), "GND"))
	f := board(t, "LAYER 1; POLYGON 'GND' 0.254 "+square+"; VIA 'GND' 0.6 (2 2); CHANGE ISOLATE 1 (0 10); WIRE 'S1' 0.254 (5 10) (15 10);")
	c := copperOf(t, pourAll(f), "GND")
	if a := poly.Area(c); a >= near-10 {
		t.Errorf("isolate 1 mm: area %.2f, with the clearance only %.2f", a, near)
	}
	if poly.Contains(c, geom.Pt{X: 10, Y: 10.9}) {
		t.Error("copper inside the 1 mm isolate")
	}
}

// A piece cut off by another signal's track ring is removed unless
// orphans are kept.
func TestPourOrphans(t *testing.T) {
	ring := "WIRE 'S1' 0.4 (4 4) (10 4) (10 10) (4 10) (4 4); VIA 'GND' 0.6 (16 16);"
	f := board(t, "LAYER 1; POLYGON 'GND' 0.254 "+square+"; "+ring)
	if poly.Contains(copperOf(t, pourAll(f), "GND"), geom.Pt{X: 7, Y: 7}) {
		t.Error("the orphan inside the ring was kept")
	}
	f = board(t, "LAYER 1; POLYGON 'GND' 0.254 "+square+"; CHANGE ORPHANS ON (0 10); "+ring)
	if !poly.Contains(copperOf(t, pourAll(f), "GND"), geom.Pt{X: 7, Y: 7}) {
		t.Error("orphans on: the piece inside the ring was removed")
	}
}

// Where two signals' polygons overlap, the lower rank pours first and the
// other keeps clear of it.
func TestPourRank(t *testing.T) {
	f := board(t, "LAYER 1; POLYGON 'GND' 0.254 "+square+"; VIA 'GND' 0.6 (2 2); "+
		"CHANGE RANK 2 (0 10); POLYGON 'VCC' 0.254 (10 0) (30 0) (30 20) (10 20) (10 0); VIA 'VCC' 0.6 (28 2); "+
		// CHANGE RANK also sets new polygons' rank: VCC's set back.
		"CHANGE RANK 1 (30 10);")
	res := pourAll(f)
	g, v := copperOf(t, res, "GND"), copperOf(t, res, "VCC")
	mid := geom.Pt{X: 15, Y: 10}
	// GND has rank 2, VCC rank 1: VCC takes the overlap.
	if !poly.Contains(v, mid) || poly.Contains(g, mid) {
		t.Errorf("overlap: VCC %v GND %v, want VCC only", poly.Contains(v, mid), poly.Contains(g, mid))
	}
	if !poly.Contains(g, geom.Pt{X: 5, Y: 10}) {
		t.Error("GND lost its own part")
	}
	// Apply puts the copper into the scene.
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	pour.Apply(sc, f.Drawing.Board, res)
	n := 0
	for _, it := range sc.Items {
		if _, ok := it.Ref.(*eagle.Polygon); ok && poly.Area(it.Shape) > 100 {
			n++
		}
	}
	if n != 2 {
		t.Errorf("Apply: %d poured polygons in the scene, want 2", n)
	}
}
