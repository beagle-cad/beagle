package editor

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// newDRCErrors returns the DRC errors (not airwires) of a board.
func newDRCErrors(e *Editor) []drc.Error {
	var out []drc.Error
	for _, er := range drc.Check(e.File) {
		if er.Type != drc.TypeAirwire {
			out = append(out, er)
		}
	}
	return out
}

func checkDRC(t *testing.T, e *Editor) {
	t.Helper()
	for _, er := range newDRCErrors(e) {
		t.Errorf("DRC: %s layer %d at %.3f %.3f", er.Desc, er.Layer, er.At.X, er.At.Y)
	}
}

func signalOf(t *testing.T, e *Editor, name string) *eagle.Signal {
	t.Helper()
	s := e.signalNamed(name)
	if s == nil {
		t.Fatalf("no signal %s", name)
	}
	return s
}

func copperOf(s *eagle.Signal) (wires []*eagle.Wire, vias []*eagle.Via) {
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			if o.Layer >= 1 && o.Layer <= 16 {
				wires = append(wires, o)
			}
		case *eagle.Via:
			vias = append(vias, o)
		}
	}
	return
}

// airwiresLeft counts a signal's airwires as computed from the board.
func airwiresLeft(e *Editor, names ...string) int {
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	n := 0
	for _, a := range scene.Airwires(e.File.Drawing.Board, sc) {
		for _, x := range names {
			if a.Signal.Name == x {
				n++
			}
		}
	}
	return n
}

// TestFanoutSO8: the vias of an SO8 go straight out from the pads,
// every other one staggered (positions measured in Eagle 9.6.1).
func TestFanoutSO8(t *testing.T) {
	e := openBase(t, "fanout.brd")
	if err := e.Exec("FANOUT DEVICE U1;"); err != nil {
		t.Fatal(err)
	}
	want := map[string]geom.Pt{
		"S1": {X: 28.095, Y: 45.9944}, "S2": {X: 29.365, Y: 45.77361875},
		"S3": {X: 30.635, Y: 45.9944}, "S4": {X: 31.905, Y: 45.77361875},
		"S5": {X: 31.905, Y: 54.22638125}, "S6": {X: 30.635, Y: 54.0056},
		"S7": {X: 29.365, Y: 54.22638125}, "S8": {X: 28.095, Y: 54.0056},
	}
	for name, at := range want {
		wires, vias := copperOf(signalOf(t, e, name))
		if len(wires) != 1 || len(vias) != 1 {
			t.Errorf("%s: %d wires, %d vias", name, len(wires), len(vias))
			continue
		}
		if d := pt(vias[0].X, vias[0].Y).Dist(at); d > 2e-4 {
			t.Errorf("%s: via at %.6f %.6f, want %.6f %.6f", name, vias[0].X.MM(), vias[0].Y.MM(), at.X, at.Y)
		}
		if vias[0].Drill != eagle.FromMM(0.35) || wires[0].Width != eagle.FromMM(0.1524) {
			t.Errorf("%s: drill %v width %v", name, vias[0].Drill.MM(), wires[0].Width.MM())
		}
	}
	checkDRC(t, e)
}

// TestFanoutBGA: Eagle fans out only the left column and the bottom row
// of a ball grid (the corner ball both ways).
func TestFanoutBGA(t *testing.T) {
	e := openBase(t, "fanout.brd")
	if err := e.Exec("FANOUT DEVICE U2;"); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for i := 1; i <= 16; i++ {
		name := "S" + strconv.Itoa(i)
		_, vias := copperOf(signalOf(t, e, name))
		if len(vias) > 0 {
			got[name] = len(vias)
		}
	}
	want := map[string]int{"S1": 1, "S5": 1, "S9": 1, "S13": 2, "S14": 1, "S15": 1, "S16": 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %d vias, want %d", k, got[k], v)
		}
	}
	for k := range got {
		if want[k] == 0 {
			t.Errorf("%s fanned out", k)
		}
	}
	checkDRC(t, e)
}

// TestFanoutInBlocked: fanouts that would break the design rules are
// left out (IN on a two-pad chip has no room).
func TestFanoutInBlocked(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("FANOUT DEVICE R2 IN;"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"GND", "N$1"} {
		if w, v := copperOf(signalOf(t, e, n)); len(w)+len(v) > 0 {
			t.Errorf("%s: fanned out inwards", n)
		}
	}
}

// TestQrouteSameLayer: two SMDs on top are joined on top even with the
// bottom layer active.
func TestQrouteSameLayer(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("GRID MM; LAYER 16; QROUTEAIRWIRE (45 20);"); err != nil {
		t.Fatal(err)
	}
	wires, vias := copperOf(signalOf(t, e, "N$1"))
	if len(wires) != 1 || len(vias) != 0 || wires[0].Layer != 1 {
		t.Fatalf("N$1: %d wires, %d vias", len(wires), len(vias))
	}
	if airwiresLeft(e, "N$1") != 0 {
		t.Error("airwire left")
	}
}

// TestQrouteVia: a connection between a top and a bottom SMD needs a via
// with the minimum drill (CHANGE DRILL does not count).
func TestQrouteVia(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("GRID MM; CHANGE DRILL 0.6; MIRROR R2; QROUTEAIRWIRE (45 20);"); err != nil {
		t.Fatal(err)
	}
	wires, vias := copperOf(signalOf(t, e, "N$1"))
	if len(vias) != 1 || vias[0].Drill != eagle.FromMM(0.35) {
		t.Fatalf("N$1: %d vias", len(vias))
	}
	top, bottom := 0, 0
	for _, w := range wires {
		if w.Layer == 1 {
			top++
		} else if w.Layer == 16 {
			bottom++
		}
	}
	if top == 0 || bottom == 0 {
		t.Errorf("top %d, bottom %d wires", top, bottom)
	}
	if airwiresLeft(e, "N$1") != 0 {
		t.Error("airwire left")
	}
	checkDRC(t, e)
}

// TestQrouteSignalClassWidth: the net class's width wins over a smaller
// ROUTE width; a signal without airwires is an error.
func TestQrouteSignalClassWidth(t *testing.T) {
	e := openBase(t, "pair.brd")
	e.File.Drawing.Board.Classes.Classes[0].Width = eagle.FromMM(0.3)
	if err := e.Exec("GRID MM; CHANGE WIDTH 0.2; QROUTESIGNAL (27.62 16.19);"); err != nil {
		t.Fatal(err)
	}
	wires, _ := copperOf(signalOf(t, e, "GND"))
	if len(wires) == 0 {
		t.Fatal("GND not routed")
	}
	for _, w := range wires {
		if w.Width != eagle.FromMM(0.3) {
			t.Errorf("width %v", w.Width.MM())
		}
	}
	checkDRC(t, e)
	if err := e.Exec("QROUTESIGNAL (12.38 23.81);"); err == nil || !strings.Contains(err.Error(), "Signal Routed") {
		t.Errorf("no airwires: %v", err)
	}
}

// TestQrouteMulti: a selection line through R2's pads routes both of its
// signals on the right click.
func TestQrouteMulti(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("GRID MM; QROUTEMULTI (49 20.5) (51 20.5) (>51 20.5);"); err != nil {
		t.Fatal(err)
	}
	if n := airwiresLeft(e, "GND", "N$1"); n != 0 {
		t.Errorf("%d airwires left", n)
	}
	checkDRC(t, e)
}

// TestQrouteDiffPair: QROUTEAIRWIRE on one signal of a differential pair
// routes both.
func TestQrouteDiffPair(t *testing.T) {
	e := openBase(t, "diffpair.brd")
	if err := e.Exec("GRID MM; QROUTEAIRWIRE (45 20);"); err != nil {
		t.Fatal(err)
	}
	if n := airwiresLeft(e, "D_P", "D_N"); n != 0 {
		t.Errorf("%d airwires left", n)
	}
	checkDRC(t, e)
}

// TestQrouteSmooth: a zigzag between two pads becomes one straight wire.
func TestQrouteSmooth(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("GRID MM; SET WIRE_BEND 2; ROUTE (40.95 20) (43 22) (46 22) (46 18) (49.05 20); QROUTESMOOTH (44 21.59);"); err != nil {
		t.Fatal(err)
	}
	wires, _ := copperOf(signalOf(t, e, "N$1"))
	if len(wires) != 1 {
		t.Fatalf("%d wires after smoothing", len(wires))
	}
	if !e.Undo() {
		t.Fatal("no undo")
	}
	if wires, _ := copperOf(signalOf(t, e, "N$1")); len(wires) != 4 {
		t.Errorf("%d wires after undo, want 4", len(wires))
	}
}

// TestRouteDiff: ROUTEDIFF runs both tracks of a pair parallel at the
// class's width plus clearance and completes them at the airwire end.
func TestRouteDiff(t *testing.T) {
	e := openBase(t, "diffpair.brd")
	if err := e.Exec("GRID MM; SET WIRE_BEND 2; ROUTEDIFF (42 20) (45 21.25)"); err != nil {
		t.Fatal(err)
	}
	wp, _ := copperOf(signalOf(t, e, "D_P"))
	wn, _ := copperOf(signalOf(t, e, "D_N"))
	if len(wp) == 0 || len(wn) == 0 {
		t.Fatalf("P %d, N %d wires", len(wp), len(wn))
	}
	ep, en := pt(wp[len(wp)-1].X2, wp[len(wp)-1].Y2), pt(wn[len(wn)-1].X2, wn[len(wn)-1].Y2)
	if d := ep.Dist(en); math.Abs(d-0.3048) > 1e-3 {
		t.Errorf("pair pitch %.4f, want 0.3048", d)
	}
	if ep.Y > en.Y {
		t.Errorf("P (%.3f) above N (%.3f): P started below", ep.Y, en.Y)
	}
	if err := e.Exec("(49.05 20);"); err != nil {
		t.Fatal(err)
	}
	if n := airwiresLeft(e, "D_P", "D_N"); n != 0 {
		t.Errorf("%d airwires left", n)
	}
	checkDRC(t, e)
}

// TestRouteMulti: two signals selected with a line are routed together,
// keeping their spacing, and finished at their airwire ends.
func TestRouteMulti(t *testing.T) {
	e := openBase(t, "diffpair.brd")
	if err := e.Exec("GRID MM 0.5; SET WIRE_BEND 2; ROUTEMULTI (40.95 19) (40.95 23.5) (>40.95 23.5) (44 20.5) (49.05 20);"); err != nil {
		t.Fatal(err)
	}
	if n := airwiresLeft(e, "D_P", "D_N"); n != 0 {
		t.Errorf("%d airwires left", n)
	}
	// The first segments end at the click and 2.5 mm above it (the
	// spacing of R1's and R3's pads along the selection line).
	for name, end := range map[string]geom.Pt{"D_P": {X: 44, Y: 20.5}, "D_N": {X: 44, Y: 23}} {
		wires, _ := copperOf(signalOf(t, e, name))
		found := false
		for _, w := range wires {
			if pt(w.X2, w.Y2).Eq(end, 1e-6) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no segment ends at %v", name, end)
		}
	}
}
