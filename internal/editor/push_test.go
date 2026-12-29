package editor

import (
	"path/filepath"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/testfix"
)

// pushFixture is pushobst.py's: R1, R2 30 mm apart, S1 unrouted between
// them, then the obstacles.
func pushFixture(t *testing.T, obstacles string) *Editor {
	t.Helper()
	e := openBase(t, "empty.brd")
	lib, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/beagle-test.lbr"))
	if err := e.Exec("GRID MM 0.05; USE '" + filepath.ToSlash(lib) + "'; ADD R0805@beagle-test 'R1' (0 0); " +
		"ADD R0805@beagle-test 'R2' (30 0); SIGNAL S1 R1 2 R2 1; LAYER 1; " + obstacles); err != nil {
		t.Fatal(err)
	}
	return e
}

func signalNamed(e *Editor, name string) *eagle.Signal {
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		if s.Name == name {
			return s
		}
	}
	return nil
}

func signalCopper(e *Editor, name string) []string {
	var out []string
	for k := range copperSet(e.File.Drawing.Board) {
		if len(k) > len(name) && k[:len(name)+1] == name+" " {
			out = append(out, k)
		}
	}
	return out
}

// routeClear: S1's tracks keep the clearance from every other signal's.
func routeClear(t *testing.T, e *Editor) {
	t.Helper()
	s1 := signalNamed(e, "S1")
	for _, it := range s1.Items {
		a, ok := it.(*eagle.Wire)
		if !ok || a.Layer != 1 {
			continue
		}
		for _, s := range e.File.Drawing.Board.Signals.Signals {
			if s == s1 {
				continue
			}
			for _, jt := range s.Items {
				b, ok := jt.(*eagle.Wire)
				if !ok || b.Layer != 1 {
					continue
				}
				need := a.Width.MM()/2 + b.Width.MM()/2 + e.pushClear(s1, s)
				if d := segSegDist(pt(a.X1, a.Y1), pt(a.X2, a.Y2), pt(b.X1, b.Y1), pt(b.X2, b.Y2)); d < need-1e-6 {
					t.Errorf("S1 %v is %.4f from %s %v (need %.4f)", *a, d, s.Name, *b, need)
				}
			}
		}
	}
}

// A push that would leave the track it pushes too close to one behind it
// that can't move is undone: both stay, the route walks around.
func TestPushUndoneWhereTrackBehindHeld(t *testing.T) {
	for _, c := range []struct{ name, obstacles string }{
		// S3 just behind S2, its end on a via.
		{"held-by-via", "WIRE 'S2' 0.254 (5 0.35) (25 0.35); WIRE 'S3' 0.254 (5 0.75) (25 0.75); VIA 'S3' (25 0.75);"},
		// S3 behind S2 at an angle, its end too close joined to another
		// wire (a loose end is cut and laid along the clear line: Eagle,
		// pushobst push-angle; a joined one is not).
		{"at-angle-joined", "WIRE 'S2' 0.254 (5 0.35) (25 0.35); WIRE 'S3' 0.254 (10 0.7) (20 1.2); WIRE 'S3' 0.254 (10 0.7) (10 3);"},
		// A curved wire joined to S2.
		{"curve-joined", "WIRE 'S2' 0.254 (5 0.35) (25 0.35); WIRE 'S2' 0.254 (25 0.35) +90 (27 2.35);"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := pushFixture(t, c.obstacles)
			if c.name == "curve-joined" {
				arc := false
				for _, it := range signalNamed(e, "S2").Items {
					if w, ok := it.(*eagle.Wire); ok && w.Curve != 0 {
						arc = true
					}
				}
				if !arc {
					t.Fatal("the fixture drew no arc")
				}
			}
			s2, s3 := signalCopper(e, "S2"), signalCopper(e, "S3")
			e.Params.RoutePush = true
			if err := e.Exec("ROUTE 0.254 (0.95 0) (29.05 0);"); err != nil {
				t.Fatal(err)
			}
			if g := signalCopper(e, "S2"); !sameSet(g, s2) {
				t.Errorf("S2 moved: %v, was %v", g, s2)
			}
			if g := signalCopper(e, "S3"); !sameSet(g, s3) {
				t.Errorf("S3 moved: %v, was %v", g, s3)
			}
			routeClear(t, e)
		})
	}
}

// The case the undo must not lose: S3 free, both pushed (pushobst
// push-cascade), and every track clear.
func TestPushCascadeClear(t *testing.T) {
	e := pushFixture(t, "WIRE 'S2' 0.254 (5 0.35) (25 0.35); WIRE 'S3' 0.254 (5 0.75) (25 0.75); WIRE 'S4' 0.254 (5 1.15) (25 1.15);")
	e.Params.RoutePush = true
	if err := e.Exec("ROUTE 0.254 (0.95 0) (29.05 0);"); err != nil {
		t.Fatal(err)
	}
	routeClear(t, e)
	for _, n := range []string{"S2", "S3", "S4"} {
		s := signalNamed(e, n)
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok {
				want := map[string]float64{"S2": 0.4064, "S3": 0.8128, "S4": 1.2192}[n]
				if !pt(w.X1, w.Y1).Eq(geom.Pt{X: 5, Y: want}, 1e-6) {
					t.Errorf("%s at %v %v, want y %v", n, w.X1, w.Y1, want)
				}
			}
		}
	}
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]bool{}
	for _, x := range a {
		m[x] = true
	}
	for _, x := range b {
		if !m[x] {
			return false
		}
	}
	return true
}

// An SMD holds a track end on its own layer only: a part mirrored to Bottom
// doesn't hold a Top track ending over its pad.
func TestPushHeldAtLayer(t *testing.T) {
	e := pushFixture(t, "ADD R0805@beagle-test 'R3' MR0 (15 5);")
	var at geom.Pt
	for _, el := range e.File.Drawing.Board.Elements.Elements {
		if el.Name == "R3" {
			at = e.elementPads(el)[0].at
		}
	}
	s := signalNamed(e, "S1")
	if e.heldAt(s, at, 1) {
		t.Error("a Bottom SMD holds a Top track end")
	}
	if !e.heldAt(s, at, 16) {
		t.Error("a Bottom SMD doesn't hold a Bottom track end")
	}
}
