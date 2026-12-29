package editor

import (
	"beagle/internal/testfix"
	"fmt"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// The context menu's Dimension entry types the object's two points and
// leaves DIMENSION waiting for the alignment point (Eagle,
// tools/refharness/uisteps/ctxactions.py).
func TestDimensionFromTypedPoints(t *testing.T) {
	e := openBase(t, "empty.brd")
	if err := e.Exec("GRID MM; DIMENSION PARALLEL (10mm 10mm) (20mm 10mm)"); err != nil {
		t.Fatal(err)
	}
	if e.Active() != "DIMENSION" {
		t.Fatalf("active %q, want DIMENSION", e.Active())
	}
	if err := e.Exec("(15mm 14mm);"); err != nil {
		t.Fatal(err)
	}
	var dims []*eagle.Dimension
	for _, it := range e.File.Drawing.Board.Plain.Items {
		if d, ok := it.(*eagle.Dimension); ok {
			dims = append(dims, d)
		}
	}
	if len(dims) != 1 {
		t.Fatalf("%d dimensions, want 1", len(dims))
	}
	d := dims[0]
	if d.X1.MM() != 10 || d.X2.MM() != 20 || d.Y1.MM() != 10 || d.Y3.MM() != 14 {
		t.Fatalf("dimension %v,%v %v,%v %v,%v", d.X1, d.Y1, d.X2, d.Y2, d.X3, d.Y3)
	}
}

type groupNamerUI struct {
	nopUI
	done func(string, bool) error
}

func (u *groupNamerUI) PromptNewGroup(done func(string, bool) error) { u.done = done }

// NEWGROUP without a name asks for it (Eagle's New Group dialog), with the
// objects selected when it was given.
func TestNewGroupAsks(t *testing.T) {
	e := openBase(t, "empty.brd")
	u := &groupNamerUI{}
	e.UI = u
	if err := e.Exec("GRID MM; LAYER 21; LINE 0.2 (0 0) (10 0); GROUP ALL; NEWGROUP;"); err != nil {
		t.Fatal(err)
	}
	if u.done == nil {
		t.Fatal("no New Group dialog")
	}
	if err := u.done("g1", false); err != nil {
		t.Fatal(err)
	}
	g, ok := e.findGroup("G1")
	if !ok {
		t.Fatal("group G1 not made")
	}
	if len(e.groupMembers(*g.Name)) != 1 {
		t.Fatalf("members %d, want 1", len(e.groupMembers(*g.Name)))
	}
}

// NETBREAKOUT with a custom label and auto-increment puts D0, D1, ... on
// the gate's free pins; LENGTH sets the stub in grid units.
func TestNetBreakoutLabels(t *testing.T) {
	e := openBase(t, "{base}.sch")
	gate := ""
	for _, in := range e.File.Drawing.Schematic.Sheets.Sheets[0].Instances.Instances {
		free := 0
		for _, p := range e.gatePins(in) {
			if !e.pinConnected(in.Part, in.Gate, p.name) {
				free++
			}
		}
		if free >= 2 {
			gate = in.Part
			break
		}
	}
	if gate == "" {
		t.Skip("no gate with free pins")
	}
	if err := e.Exec("NETBREAKOUT 'X7' AUTOINCR LENGTH=4 " + gate + ";"); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, n := range e.File.Drawing.Schematic.Sheets.Sheets[0].Nets.Nets {
		got[n.Name] = true
	}
	if !got["X7"] || !got["X8"] {
		t.Fatalf("nets X7, X8 not made (gate %s)", gate)
	}
	if err := e.Exec("NETBREAKOUT 'X' AUTOINCR;"); err == nil {
		t.Fatal("auto-increment without a number: want Eagle's error")
	}
}

// BUSFROMSEL draws a bus named after the grouped nets.
func TestBusFromSel(t *testing.T) {
	e := openBase(t, "{base}.sch")
	if err := e.Exec("GROUP ALL; BUSFROMSEL"); err != nil {
		t.Fatal(err)
	}
	if e.Active() != "BUS" {
		t.Fatalf("active %q, want BUS", e.Active())
	}
	e2 := openBase(t, "{base}.sch")
	if err := e2.Exec("BUSFROMSEL"); err == nil {
		t.Fatal("BUSFROMSEL with nothing grouped: want an error")
	}
}

// REROUTE takes up a device's tracks to the next via, branching or contact
// and lays them again on the same layer.
func TestReroute(t *testing.T) {
	f, err := eagle.ReadFile(testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"))
	if err != nil {
		t.Skip(err)
	}
	e, err := New(f, testfix.Name("{base}.brd"))
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	air := func() int {
		n := 0
		for _, s := range e.File.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
					n++
				}
			}
		}
		return n
	}
	before := air()
	sig := func() string {
		var b []string
		for _, s := range e.File.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer != 19 {
					b = append(b, fmt.Sprint(w.X1, w.Y1, w.X2, w.Y2))
				}
			}
		}
		return strings.Join(b, ";")
	}
	old := sig()
	if err := e.Exec("REROUTE R1;"); err != nil {
		t.Fatal(err)
	}
	if sig() == old {
		t.Fatal("REROUTE changed no track")
	}
	if a := air(); a > before+2 {
		t.Fatalf("airwires %d -> %d: REROUTE lost tracks", before, a)
	}
	if !e.Undo() {
		t.Fatal("undo failed")
	}
}

type netBreakoutUI struct {
	nopUI
	asked int
}

func (u *netBreakoutUI) AskNetBreakout(done func(NetBreakoutOptions) error) {
	u.asked++
	done(NetBreakoutOptions{Naming: "pin"})
}

// NETBREAKOUT; asks (Breakout Pins) and stays active: the pin clicked then
// gets a net named after it.
func TestNetBreakoutAsksThenClicks(t *testing.T) {
	e := openBase(t, "{base}.sch")
	u := &netBreakoutUI{}
	e.UI = u
	if err := e.Exec("GRID MM; NETBREAKOUT;"); err != nil {
		t.Fatal(err)
	}
	if u.asked != 1 || e.Active() != "NETBREAKOUT" {
		t.Fatalf("asked %d, active %q", u.asked, e.Active())
	}
	// A free pin: the synthetic J4's IO1.
	if err := e.Exec(testfix.Pick("TestNetBreakoutAsksThenClicks/pin", "(27.94mm 127mm);")); err != nil {
		t.Fatal(err)
	}
	want := testfix.Pick("TestNetBreakoutAsksThenClicks/net", "IO1")
	found := false
	for _, n := range e.File.Drawing.Schematic.Sheets.Sheets[0].Nets.Nets {
		found = found || n.Name == want
	}
	if !found {
		t.Fatalf("no net %s on the free pin", want)
	}
}
