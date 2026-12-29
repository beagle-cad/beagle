package editor

import (
	"beagle/internal/testfix"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// The parameter toolbar's Allow Violations (FANOUT) and Disconnect (MOVE)
// against Eagle 9.6.1 (tools/refharness/uisteps/paramctl.py makes Eagle's
// results).

// copperSet: a board's tracks and vias (not airwires), as strings.
func copperSet(b *eagle.Board) map[string]bool {
	m := map[string]bool{}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Wire:
				if o.Layer != 19 {
					// The way round too (which end a new piece starts at:
					// newPieceEnds).
					m[fmt.Sprintf("%s wire %v %v %v %v L%d w%v", s.Name, o.X1, o.Y1, o.X2, o.Y2, o.Layer, o.Width)] = true
				}
			case *eagle.Via:
				m[fmt.Sprintf("%s via %v %v d%v", s.Name, o.X, o.Y, o.Drill)] = true
			}
		}
	}
	return m
}

func added(before, after map[string]bool) []string {
	var out []string
	for k := range after {
		if !before[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func refBoard(t *testing.T, c string) *eagle.Board {
	t.Helper()
	f, err := eagle.ReadFile(testfix.UIRef("../../docs/ref/eagle-ui/paramctl/" + c + "/out.brd"))
	if err != nil {
		t.Skipf("Eagle's result: %v", err)
	}
	return f.Drawing.Board
}

func TestFanoutAllowViolationsAgainstEagle(t *testing.T) {
	src := testfix.Data("../../testdata/golden/autoroute/nrf-noplanes/nrf-noplanes.b#1")
	for _, c := range []struct {
		name string
		at   geom.Pt
		viol bool
	}{
		{"fo-u2", geom.Pt{X: 24.9, Y: 11.4}, false}, {"fo-u2-viol", geom.Pt{X: 24.9, Y: 11.4}, true},
		{"fo-c9", geom.Pt{X: 32.54, Y: 15.1}, false}, {"fo-c9-viol", geom.Pt{X: 32.54, Y: 15.1}, true},
		{"fo-x1", geom.Pt{X: 43.14, Y: 16.6}, false}, {"fo-x1-viol", geom.Pt{X: 43.14, Y: 16.6}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := refBoard(t, c.name)
			f, err := eagle.ReadFile(src)
			if err != nil {
				t.Skip(err)
			}
			e, err := New(f, "nrf.brd")
			if err != nil {
				t.Fatal(err)
			}
			e.Settings = NewSettings()
			before := copperSet(f.Drawing.Board)
			e.Params.FanoutViolations = c.viol
			if err := e.Exec(fmt.Sprintf("GRID MM; FANOUT (%gmm %gmm);", c.at.X, c.at.Y)); err != nil {
				t.Fatal(err)
			}
			got := added(before, copperSet(e.File.Drawing.Board))
			w := added(before, copperSet(want))
			if fmt.Sprint(got) != fmt.Sprint(w) {
				t.Errorf("fanout added\n got  %v\n want %v", got, w)
			}
		})
	}
}

func TestMoveDisconnectAgainstEagle(t *testing.T) {
	src := testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd")
	// The moves paramctl.py made in Eagle (the synthetic pair's: an
	// RST track, R1, the GND via by C2).
	wire := testfix.Pick("TestMoveDisconnectAgainstEagle/wire", "(22.25mm 37.5mm) (24.79mm 40.04mm)")
	name := testfix.Pick("TestMoveDisconnectAgainstEagle/name", "R1 (20mm 50mm)")
	via := testfix.Pick("TestMoveDisconnectAgainstEagle/via", "(38mm 63mm) (40.54mm 63mm)")
	for _, c := range []struct {
		name, pts string
		disc      bool
	}{
		{"move-wire", wire, false},
		{"move-wire-disc", wire, true},
		{"move-name", name, false},
		{"move-name-disc", name, true},
		{"move-via", via, false},
		{"move-via-disc", via, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := refBoard(t, c.name)
			f, err := eagle.ReadFile(src)
			if err != nil {
				t.Skip(err)
			}
			e, err := New(f, testfix.Name("{base}.brd"))
			if err != nil {
				t.Fatal(err)
			}
			e.Settings = NewSettings()
			e.Params.MoveDisconnect = c.disc
			if err := e.Exec("GRID MM; MOVE " + c.pts + ";"); err != nil {
				t.Fatal(err)
			}
			got, w := copperSet(e.File.Drawing.Board), copperSet(want)
			if a, b := added(w, got), added(got, w); len(a)+len(b) > 0 {
				t.Errorf("copper differs:\n Beagle only %v\n Eagle only %v", a, b)
			}
			// The connections left open: airwires per signal.
			air := func(b *eagle.Board) map[string]int {
				m := map[string]int{}
				for _, s := range b.Signals.Signals {
					for _, it := range s.Items {
						if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
							m[s.Name]++
						}
					}
				}
				return m
			}
			if g, w := air(e.File.Drawing.Board), air(want); fmt.Sprint(g) != fmt.Sprint(w) {
				t.Errorf("airwires per signal\n got  %v\n want %v", g, w)
			}
		})
	}
}

// ROUTE's Push Obstacles against Eagle's (tools/refharness/uisteps/
// pushobst.py, real input on the visible desktop): the same fixture, the
// route from R1.2 to R2.1, the tracks after it.
func TestRoutePushAgainstEagle(t *testing.T) {
	for _, c := range []struct {
		name      string
		push      bool
		obstacles []string
		exact     bool // Beagle's tracks are Eagle's (else within 1e-5 mm of them)
	}{
		{"walkaround", false, []string{"WIRE 'S2' 0.254 (5 0.35) (25 0.35);"}, true},
		{"push", true, []string{"WIRE 'S2' 0.254 (5 0.35) (25 0.35);"}, true},
		{"push-cascade", true, []string{"WIRE 'S2' 0.254 (5 0.35) (25 0.35);", "WIRE 'S3' 0.254 (5 0.75) (25 0.75);"}, true},
		{"push-bent", true, []string{"WIRE 'S2' 0.254 (2 3) (5 0.35) (25 0.35) (28 3);"}, true},
		// S2 dents round the via and S1 walks round the dent; the dent's
		// 45 degree legs end a unit (1/320000 mm) from Eagle's.
		{"push-via", true, []string{"WIRE 'S2' 0.254 (5 0.35) (25 0.35);", "VIA 'S3' (15 0.9);"}, false},
		// push-held (S3 behind S2, its end on a via) is not compared: Eagle's
		// result follows the cursor's path (S2 shoved to and fro over the
		// twelve moves, then laid round S3's free end and the via, S1 above
		// them all); Beagle, one ROUTE command, undoes the push and walks
		// round S2 (TestPushUndoneWhereTrackBehindHeld).
		{"push-angle", true, []string{"WIRE 'S2' 0.254 (5 0.35) (25 0.35);", "WIRE 'S3' 0.254 (10 0.7) (20 1.2);"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := eagle.ReadFile(testfix.Data(filepath.Join("../../docs/ref/eagle-ui/pushobst", c.name, "out.brd")))
			if err != nil {
				t.Skipf("Eagle's result: %v", err)
			}
			want := f.Drawing.Board
			e := openBase(t, "empty.brd")
			lib, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/beagle-test.lbr"))
			script := "GRID MM 0.05; USE '" + filepath.ToSlash(lib) + "'; ADD R0805@beagle-test 'R1' (0 0); " +
				"ADD R0805@beagle-test 'R2' (30 0); SIGNAL S1 R1 2 R2 1; LAYER 1; "
			for _, o := range c.obstacles {
				script += o + " "
			}
			if err := e.Exec(script); err != nil {
				t.Fatal(err)
			}
			e.Params.RoutePush = c.push
			if err := e.Exec("ROUTE 0.254 (0.95 0) (29.05 0);"); err != nil {
				t.Fatal(err)
			}
			got, w := copperSet(e.File.Drawing.Board), copperSet(want)
			a, b := added(w, got), added(got, w)
			if c.exact && len(a)+len(b) > 0 {
				t.Errorf("tracks differ:\n Beagle only %v\n Eagle only %v", a, b)
			}
			if !c.exact {
				// Within one internal unit (1/320000 mm) of Eagle's: the
				// dent's 45 degree legs end a unit apart.
				near := func(x, y string) bool {
					var xs, ys [4]float64
					var xn, yn string
					var xl, yl int
					var xw, yw float64
					fmt.Sscanf(x, "%s wire %g %g %g %g L%d w%g", &xn, &xs[0], &xs[1], &xs[2], &xs[3], &xl, &xw)
					fmt.Sscanf(y, "%s wire %g %g %g %g L%d w%g", &yn, &ys[0], &ys[1], &ys[2], &ys[3], &yl, &yw)
					for i := range xs {
						if math.Abs(xs[i]-ys[i]) > 1e-5 {
							return false
						}
					}
					return xn == yn && xl == yl
				}
				if len(a) != len(b) {
					t.Fatalf("tracks differ:\n Beagle only %v\n Eagle only %v", a, b)
				}
				for _, x := range a {
					ok := false
					for _, y := range b {
						ok = ok || near(x, y)
					}
					if !ok {
						t.Errorf("no Eagle track near %s (Eagle only %v)", x, b)
					}
				}
			}
		})
	}
}
