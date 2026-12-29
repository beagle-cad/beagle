package editor

import (
	"beagle/internal/testfix"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// NETBREAKOUT, BREAKOUTSEL, BREAKOUTSNG, BUSFROMSEL and REROUTE against
// Eagle 9.6.1 (tools/refharness/uisteps/cmdgeo.py: the same fixtures, the
// dialogs filled the same way). The drawings' <nets> and <busses>
// (schematic) or <signals> (board) are compared as written; a case without
// Eagle's drawing is skipped.

const cmdgeoRef = "../../docs/ref/eagle-ui/cmdgeo"

var cmdgeoSch = "GRID INCH 0.1; USE '%LIB%'; ADD 7400LSN@beagle-test 'IC1' (25.4mm 50.8mm); " +
	"ADD R@beagle-test 'R1' (76.2mm 50.8mm); BUS 'D[0..3]' (25.4mm 25.4mm) (76.2mm 25.4mm); " +
	"NET 'A' (25.4mm 76.2mm) (50.8mm 76.2mm); NET 'B' (25.4mm 81.28mm) (50.8mm 81.28mm);"

var cmdgeoBrd = "GRID MM 0.05; USE '%LIB%'; ADD R0805@beagle-test 'R1' (0 0); ADD R0805@beagle-test 'R2' (30 10); " +
	"SIGNAL S1 R1 2 R2 1; WIRE 'S1' 0.254 (0.95 0) (0.95 20) (29.05 20) (29.05 10);"

// cmdgeoEditor: the fixture typed into the base drawing.
func cmdgeoEditor(t *testing.T, base, fixture string) *Editor {
	t.Helper()
	var e *Editor
	if base == "routed" {
		f, err := eagle.ReadFile(testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"))
		if err != nil {
			t.Skip(err)
		}
		e, err = New(f, filepath.Join(t.TempDir(), testfix.Name("{base}.brd")))
		if err != nil {
			t.Fatal(err)
		}
		e.Settings = NewSettings()
	} else {
		e = openBase(t, base)
	}
	lib, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/beagle-test.lbr"))
	if err := e.Exec(strings.ReplaceAll(fixture, "%LIB%", filepath.ToSlash(lib))); err != nil {
		t.Fatal(err)
	}
	return e
}

var cmdgeoSection = regexp.MustCompile(`(?s)<(nets|busses|signals)>.*?</(nets|busses|signals)>|<(nets|busses|signals)/>`)

func drawingSections(f *eagle.Eagle) string {
	var b strings.Builder
	eagle.Write(&b, f)
	return strings.Join(cmdgeoSection.FindAllString(b.String(), -1), "\n")
}

func compareCmdgeo(t *testing.T, name string, e *Editor) {
	t.Helper()
	out := "out.sch"
	if e.Kind == Board {
		out = "out.brd"
	}
	f, err := eagle.ReadFile(testfix.Data(filepath.Join(cmdgeoRef, name, out)))
	if err != nil {
		t.Skipf("Eagle's result: %v", err)
	}
	e.updateAirwires()
	if d := os.Getenv("CMDGEO_DUMP"); d != "" {
		// Beagle's drawing, to compare by hand.
		var b strings.Builder
		eagle.Write(&b, e.File.Eagle)
		os.WriteFile(filepath.Join(d, name+filepath.Ext(out)), []byte(b.String()), 0o644)
	}
	g, w := drawingSections(e.File.Eagle), drawingSections(f.Eagle)
	if g == w {
		return
	}
	gl, wl := strings.Split(g, "\n"), strings.Split(w, "\n")
	for i := 0; i < len(gl) && i < len(wl); i++ {
		if gl[i] != wl[i] {
			t.Errorf("differs at line %d:\n got  %s\n want %s", i+1, gl[i], wl[i])
			break
		}
	}
	if len(gl) != len(wl) {
		t.Errorf("%d lines, Eagle's %d", len(gl), len(wl))
	}
}

func TestNetBreakoutAgainstEagle(t *testing.T) {
	for _, c := range []struct{ name, cmd, err string }{
		{"nb-pin", "NETBREAKOUT PIN (15.24mm 53.34mm);", ""},
		{"nb-body", "NETBREAKOUT PIN (25.4mm 50.8mm);", "You must select part pins"},
		{"nb-unique", "NETBREAKOUT UNIQUE (35.56mm 50.8mm) (71.12mm 50.8mm);", ""},
		{"nb-label", "NETBREAKOUT 'SIG1' AUTOINCR (15.24mm 53.34mm) (15.24mm 48.26mm) (81.28mm 50.8mm);", ""},
		{"nb-len", "NETBREAKOUT PIN LENGTH=5 (15.24mm 48.26mm);", ""},
		{"nb-typed", "NETBREAKOUT UNIQUE LENGTH=5 (15.24mm 48.26mm);", ""},
		{"nb-len3", "NETBREAKOUT PIN LENGTH=3 (15.24mm 48.26mm);", ""},
		{"nb-len-unique", "NETBREAKOUT UNIQUE LENGTH=5 (35.56mm 50.8mm);", ""},
		{"nb-label-noinc", "NETBREAKOUT 'SIG1' (15.24mm 53.34mm);", ""},
		{"nb-label-x", "NETBREAKOUT 'X' (15.24mm 53.34mm);", ""},
		{"nb-label-x1", "NETBREAKOUT 'X1' AUTOINCR (15.24mm 53.34mm) (15.24mm 48.26mm);", ""},
		{"nb-label-long", "NETBREAKOUT 'DATABUS1' (15.24mm 53.34mm);", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := cmdgeoEditor(t, "empty.sch", cmdgeoSch)
			err := e.Exec(c.cmd)
			if c.err != "" && (err == nil || err.Error() != c.err) {
				t.Errorf("error %v, want %q", err, c.err)
			}
			if c.err == "" && err != nil {
				t.Fatal(err)
			}
			compareCmdgeo(t, c.name, e)
		})
	}
}

// Eagle's errors for an unknown option and an unknown layer.
func TestUnknownOptionAndLayerErrors(t *testing.T) {
	for _, c := range []struct{ base, cmd, want string }{
		{"empty.brd", "LAYER 21; LINE 0.254 @5 (0 0) (10 0);", "Invalid option: @5"},
		{"empty.brd", "LAYER 21; WIRE 0.254 @5 (0 0) (10 0);", "Invalid option: @5"},
		{"empty.brd", "LAYER 100;", "Unknown layer: 100"},
		{"empty.sch", "LAYER 100;", "Unknown layer: 100"},
	} {
		e := openBase(t, c.base)
		if err := e.Exec(c.cmd); err == nil || err.Error() != c.want {
			t.Errorf("%s %s: error %v, want %q", c.base, c.cmd, err, c.want)
		}
	}
}

// REROUTE: on a board without an outline Eagle lays nothing (exact). On
// the routed pair Eagle lays the tracks again with its own router, off the
// grid, and Beagle with its quick router, so only the signals changed are
// compared. A wire clicked there is a known difference and not compared:
// on a Bottom GND wire 0.45 mm from another signal's Top track, Eagle
// reroutes that track, Beagle the GND wire under the click.
func TestRerouteAgainstEagle(t *testing.T) {
	for _, c := range []struct {
		name, base, fixture, cmd string
		exact                    bool
	}{
		// (The synthetic pair's U2.)
		{"rr-pair-part", "routed", "GRID MM;", testfix.Pick("TestRerouteAgainstEagle/part", "REROUTE (40mm 40mm);"), false},
		{"rr-wire2", "empty.brd", cmdgeoBrd, "REROUTE (10mm 20mm);", true},
		{"rr-part2", "empty.brd", cmdgeoBrd, "REROUTE (0mm 0mm);", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := cmdgeoEditor(t, c.base, c.fixture)
			before := signalTracks(e.File.Drawing.Board)
			if err := e.Exec(c.cmd); err != nil {
				t.Fatal(err)
			}
			if c.exact {
				compareCmdgeo(t, c.name, e)
				return
			}
			// The pair's part clicked is case rr-*-p1.
			ref := testfix.Glob(testfix.UIRef(cmdgeoRef + "/rr-*-p1/out.brd"))
			if len(ref) == 0 {
				t.Skip("no result of Eagle's")
			}
			f, err := eagle.ReadFile(ref[0])
			if err != nil {
				t.Fatal(err)
			}
			changed := func(b *eagle.Board) []string {
				var out []string
				after := signalTracks(b)
				for n, v := range before {
					if after[n] != v {
						out = append(out, n)
					}
				}
				sort.Strings(out)
				return out
			}
			if g, w := changed(e.File.Drawing.Board), changed(f.Drawing.Board); strings.Join(g, " ") != strings.Join(w, " ") {
				t.Errorf("signals changed\n got  %v\n want %v", g, w)
			}
		})
	}
}

// signalTracks: each signal's tracks and vias, as one string.
func signalTracks(b *eagle.Board) map[string]string {
	m := map[string]string{}
	for _, s := range b.Signals.Signals {
		var parts []string
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Wire:
				if o.Layer != 19 {
					parts = append(parts, fmt.Sprint(o.X1, o.Y1, o.X2, o.Y2, o.Layer))
				}
			case *eagle.Via:
				parts = append(parts, fmt.Sprint("via", o.X, o.Y))
			}
		}
		sort.Strings(parts)
		m[s.Name] = strings.Join(parts, ";")
	}
	return m
}

// BREAKOUTBUS (the geometry BREAKOUTSEL and BREAKOUTSNG share): the bus
// clicked, then where the nets go.
func TestBreakoutBusAgainstEagle(t *testing.T) {
	e := cmdgeoEditor(t, "empty.sch", cmdgeoSch)
	if err := e.Exec("BREAKOUTBUS (50.8mm 25.4mm) (50.8mm 12.7mm);"); err != nil {
		t.Fatal(err)
	}
	compareCmdgeo(t, "bbus", e)
}

// BREAKOUTSEL with all the nets picked (in Eagle: the bus clicked, where
// the nets go, the Breakout Bus dialog's >> and OK, then the click placing
// the group; in a script all nets are taken, as BREAKOUTBUS).
func TestBreakoutSelAgainstEagle(t *testing.T) {
	e := cmdgeoEditor(t, "empty.sch", cmdgeoSch)
	if err := e.Exec("BREAKOUTSEL (50.8mm 25.4mm) (50.8mm 12.7mm) (63.5mm 12.7mm);"); err != nil {
		t.Fatal(err)
	}
	compareCmdgeo(t, "bs-all3", e)
}
