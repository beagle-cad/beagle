package editor

import (
	"strings"
	"testing"
)

func TestSetOptions(t *testing.T) {
	e := openBase(t, "empty.brd")
	s := e.settings()
	run := func(cmd string) {
		t.Helper()
		if err := e.Exec(cmd); err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
	}
	run("SET AUTOROUTE_RETRIES 3;")
	if s.AutorouteRetries() != 3 {
		t.Errorf("retries %d", s.AutorouteRetries())
	}
	run("SET WIRE_BEND 2;")
	if e.Params.Bend != 2 {
		t.Errorf("bend %d", e.Params.Bend)
	}
	run("SET WIRE_BEND @ 0 1 2;")
	if s.Options["WIRE_BEND_SET"] != "0 1 2" {
		t.Errorf("bend set %q", s.Options["WIRE_BEND_SET"])
	}
	run("SET COLOR_LAYER 21 12; SET FILL_LAYER 21 5;")
	if l := e.layerByNumber(21); l.Color != 12 || l.Fill != 5 {
		t.Errorf("tPlace color %d fill %d", l.Color, l.Fill)
	}
	run("SET VECTOR_FONT ON;")
	vec := false
	for _, x := range e.File.Drawing.Settings.Settings {
		vec = vec || (x.Alwaysvectorfont.Set && x.Alwaysvectorfont.V)
	}
	if !vec {
		t.Error("vector font not set in the drawing")
	}
	run("SET NET_WIRE_WIDTH 0.3mm;")
	if !near6(e.Params.NetWidth.MM(), 0.3) {
		t.Errorf("net wire width %v", e.Params.NetWidth.MM())
	}
	run("SET CONTEXT ELEMENT 'Show it' 'SHOW';")
	if s.Context["ELEMENT"]["Show it"] != "SHOW" {
		t.Errorf("context %v", s.Context)
	}
	run("SET CONTEXT ELEMENT;")
	if _, ok := s.Context["ELEMENT"]; ok {
		t.Error("context entry not removed")
	}
	run("SET PALETTE WHITE; SET PALETTE 5 0xFF112233;")
	if s.Options["PALETTE"] != "WHITE" || s.Options["PALETTE_5"] != "0xFF112233" {
		t.Errorf("palette %q %q", s.Options["PALETTE"], s.Options["PALETTE_5"])
	}
	run("SET OPTIMIZING OFF; SET UNDO_LOG ON;")
	if s.Optimizing() || !s.UndoLog() {
		t.Errorf("optimizing %v undo log %v", s.Optimizing(), s.UndoLog())
	}
	run("SET CONFIRM YES;")
	if s.Confirm() != "YES" {
		t.Errorf("confirm %q", s.Confirm())
	}
	for _, c := range []struct{ cmd, err string }{
		{"SET AUTOROUTE_RETRIES -1;", "0 or more"},
		{"SET WIRE_BEND 12;", "Invalid wire bend: 12"}, {"SET WIRE_BEND 8;", "Invalid wire bend: 8"},
		{"SET COLOR_LAYER 21;", "missing value"},
		{"SET COLOR_LAYER 99 1;", ""},
		{"SET PALETTE 70 0xFF000000;", "bad index"},
		{"SET PALETTE 3 nothex;", "bad color"},
		{"SET XREF_LABEL_FORMAT '%S';", "only in a schematic"},
		{"SET OPTIMIZING MAYBE;", "OPTIMIZING"},
	} {
		err := e.Exec(c.cmd)
		if err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: %v, want %q", c.cmd, err, c.err)
		}
		e.Cancel()
	}
	// The schematic's cross-reference formats.
	sch := openBase(t, "empty.sch")
	if err := sch.Exec("SET XREF_LABEL_FORMAT '%F%N/%S'; SET XREF_PART_FORMAT '/%S';"); err != nil {
		t.Fatal(err)
	}
	if sch.File.Drawing.Schematic.Xreflabel.V != "%F%N/%S" || sch.File.Drawing.Schematic.Xrefpart.V != "/%S" {
		t.Error("xref formats")
	}
}
