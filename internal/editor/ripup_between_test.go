package editor

import (
	"beagle/internal/testfix"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// countTracks counts a signal's copper wires.
func countTracks(e *Editor, sig string) int {
	n := 0
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		if s.Name != sig {
			continue
		}
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer != 19 {
				n++
			}
		}
	}
	return n
}

// RIPUP Between components as Eagle's: only what joins the two parts goes.
// On the synthetic pair U2 then J2 takes D0-D3's tracks and vias, not
// CLK's, which joins them too.
func TestRipupBetween(t *testing.T) {
	e, err := Open(testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"))
	if err != nil {
		t.Fatal(err)
	}
	// (Eagle clicked J2 0.35 mm from its origin.)
	e.PickTol = testfix.Pick("TestRipupBetween/pickTol", 0.5)
	clicks := testfix.Pick("TestRipupBetween/clicks", []geom.Pt{{X: 40, Y: 40}, {X: 59.69, Y: 10.16}})
	gone := testfix.Pick("TestRipupBetween/gone", []string{"D0", "D1", "D2", "D3"})
	kept := testfix.Pick("TestRipupBetween/kept", "CLK")
	before := map[string]int{}
	for _, s := range append(gone, kept) {
		before[s] = countTracks(e, s)
	}
	if err := e.Exec("GRID MM; RIPUP"); err != nil {
		t.Fatal(err)
	}
	e.SetRipupMode("between")
	for _, p := range clicks {
		if err := e.MouseClick(p, false, false, false, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range gone {
		if before[s] == 0 || countTracks(e, s) != 0 {
			t.Errorf("%s %d -> %d", s, before[s], countTracks(e, s))
		}
	}
	if countTracks(e, kept) != before[kept] {
		t.Errorf("%s %d -> %d", kept, before[kept], countTracks(e, kept))
	}
	want := testfix.Pick("TestRipupBetween/prompt", "Element: J2, HDR2X10, synth-parts, Value: CONN20 Left-click to select signal to ripup")
	if got := e.Prompt(); got != want {
		t.Errorf("prompt %q", got)
	}
}
