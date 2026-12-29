package editor

import (
	"path/filepath"
	"testing"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/scene"
	"beagle/internal/testfix"
)

// msgUI keeps the messages.
type msgUI struct {
	nopUI
	msgs []string
}

func (u *msgUI) Message(m string) { u.msgs = append(u.msgs, m) }

// The BGA router on the synthetic BGA board (testdata/synth): its interior
// balls have no way out (two rings of power balls, 0.2 mm vias), and as
// Eagle's, the router then routes none of the element's balls and says
// so; the board is left as it was, without design rule errors.
func TestBGARouterSynth(t *testing.T) {
	f, err := eagle.ReadFile(testfix.Data("../../testdata/synth/synth-bga-fanout.brd"))
	if err != nil {
		t.Skip(err)
	}
	e, err := New(f, filepath.Join(t.TempDir(), "bga.brd"))
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	u := &msgUI{}
	e.UI = u
	if els, _ := e.BGAChoices(); len(els) == 0 {
		t.Fatal("no element offered")
	}
	airBefore := len(e.airwireList())
	if err := e.ApplyBGA(map[string]string{"U1": "(LAYERS)(MICROVIAS OFF)"}); err != nil {
		t.Fatal(err)
	}
	if got := e.BGAElements(); len(got) != 1 || got[0].Name != "U1" {
		t.Fatalf("BGAs %v", got)
	}
	if v := e.BGAValue("U1"); v == "" {
		t.Error("no settings value")
	}
	if len(u.msgs) == 0 || u.msgs[len(u.msgs)-1] != "BgaRouter: 0.0% finished" {
		t.Errorf("messages %q", u.msgs)
	}
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer != 19 {
				t.Fatalf("a track laid on %s", s.Name)
			}
		}
	}
	for _, x := range drc.Check(e.File) {
		if x.Code != drc.CodeAirwire {
			t.Errorf("DRC: %s at %v", x.Desc, x.At)
		}
	}
	if a := len(e.airwireList()); a != airBefore {
		t.Errorf("airwires %d -> %d", airBefore, a)
	}
	if rows := e.BGASignals("U1", e.BGAValue("U1")); len(rows) == 0 {
		t.Error("no signals listed")
	}
	if len(e.BGALayers()) < 2 {
		t.Error("layers")
	}
	// AUTO BGA with signals named takes those only; an unknown one is
	// Eagle's error.
	if err := e.Exec("AUTO BGA F0_0 F0_1;"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("AUTO BGA NOSUCH;"); err == nil || err.Error() != "Signal not found: NOSUCH" {
		t.Errorf("unknown signal: %v", err)
	}
}

// The settings value: a group keeps a signal off a layer; editing and
// writing it back keeps that.
func TestBGASettingsValue(t *testing.T) {
	v := "(LAYERS (-16 S1))(MICROVIAS OFF)"
	if BGAAllowed(v, "S1", 16) || !BGAAllowed(v, "S1", 1) || !BGAAllowed(v, "S2", 16) {
		t.Error("allowed")
	}
	if BGAMicroVias(v) {
		t.Error("micro vias")
	}
	w := BGAEdit(v, []string{"S2"}, []int{1}, true)
	if BGAAllowed(w, "S2", 1) || BGAAllowed(w, "S1", 16) || !BGAMicroVias(w) {
		t.Errorf("edited %q", w)
	}
	if all := "(LAYERS (2)(15))"; BGAAllowed(all, "X", 2) || !BGAAllowed(all, "X", 1) {
		t.Errorf("all signals off 2 and 15: %q", all)
	}
}

func (e *Editor) airwireList() []scene.Airwire {
	b := e.File.Drawing.Board
	return scene.Airwires(b, scene.Board(e.File.Eagle, scene.BoardOptions{}))
}
