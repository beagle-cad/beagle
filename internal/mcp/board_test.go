package mcp

import (
	"os"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/editor"
)

// boardPair makes a saved schematic with a 555, two resistors and their
// nets, and its board; it returns the paths.
func boardPair(t *testing.T, c *client, name string) (sch, brd string) {
	t.Helper()
	sch = c.path(name + ".sch")
	c.must("open", map[string]any{"path": sch, "create": true})
	c.must("add_part", map[string]any{"path": sch, "device": "NE555N@test", "x": 50.8, "y": 50.8})
	c.must("add_part", map[string]any{"path": sch, "device": "R@test", "x": 20.32, "y": 76.2, "value": "1k"})
	c.must("add_part", map[string]any{"path": sch, "device": "R@test", "x": 20.32, "y": 25.4, "value": "1k"})
	c.must("connect", map[string]any{"path": sch, "net": "OUT", "pins": []any{
		map[string]any{"part": "U1", "pin": "OUT"}, map[string]any{"part": "R1", "pin": "1"}}})
	c.must("connect", map[string]any{"path": sch, "net": "VCC", "pins": []any{
		map[string]any{"part": "U1", "pin": "VCC"}, map[string]any{"part": "R1", "pin": "2"}, map[string]any{"part": "R2", "pin": "1"}}})
	c.must("connect", map[string]any{"path": sch, "net": "GND", "pins": []any{
		map[string]any{"part": "U1", "pin": "GND"}, map[string]any{"part": "R2", "pin": "2"}}})
	c.must("save", map[string]any{"path": sch})
	brd = c.must("create_board", map[string]any{"path": sch})["board"].(string)
	return sch, brd
}

func TestOutlineAndPlacementWarnings(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	_, brd := boardPair(t, c, "o")
	r := c.must("set_outline", map[string]any{"path": brd, "width": 50, "height": 30})
	if ol := r["outline"].([]any); ol[2].(float64) != 50 || ol[3].(float64) != 30 {
		t.Errorf("outline %v", ol)
	}
	// Twice: the old outline goes, whatever is near it.
	c.must("place", map[string]any{"path": brd, "moves": []any{map[string]any{"name": "R1", "x": 5, "y": 1}}})
	r = c.must("set_outline", map[string]any{"path": brd, "points": []any{[]any{0, 0}, []any{60, 0}, []any{60, 40}, []any{0, 40}}})
	if ol := r["outline"].([]any); ol[2].(float64) != 60 || ol[3].(float64) != 40 {
		t.Errorf("outline %v", ol)
	}
	if el, _ := c.srv.docs[docKey(brd)].ed.Element("R1"); el.X != 5 {
		t.Errorf("R1 moved by set_outline: %v", el)
	}
	// Overlapping and outside.
	p := c.must("place", map[string]any{"path": brd, "moves": []any{
		map[string]any{"name": "U1", "x": 20, "y": 20},
		map[string]any{"name": "R1", "x": 21, "y": 20},
		map[string]any{"name": "R2", "x": 70, "y": 20},
	}})
	w := strings.Join(toStrings(p["warnings"]), " | ")
	if !strings.Contains(w, "overlaps") || !strings.Contains(w, "outside") || !strings.Contains(w, "R2") {
		t.Errorf("warnings: %v", w)
	}
	p = c.must("place", map[string]any{"path": brd, "moves": []any{
		map[string]any{"name": "U1", "x": 15, "y": 20},
		map[string]any{"name": "R1", "x": 40, "y": 30},
		map[string]any{"name": "R2", "x": 40, "y": 10},
	}})
	if len(p["warnings"].([]any)) != 0 {
		t.Errorf("warnings for a clean placement: %v", p["warnings"])
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestDesignRules(t *testing.T) {
	c := newTestServer(t)
	p := c.path("dr.brd")
	c.must("open", map[string]any{"path": p, "create": true})
	r := c.must("design_rules", map[string]any{"path": p})
	before := r["params"].(map[string]any)
	if before["mdWireWire"] == "" {
		t.Fatalf("rules: %v", r)
	}
	r = c.must("design_rules", map[string]any{"path": p, "set": map[string]any{"mdWireWire": "0.15mm", "msWidth": "0.2mm"}})
	ps := r["params"].(map[string]any)
	if ps["mdWireWire"] != "0.15mm" || ps["msWidth"] != "0.2mm" || ps["mdWirePad"] != before["mdWirePad"] {
		t.Errorf("after set: %v %v %v", ps["mdWireWire"], ps["msWidth"], ps["mdWirePad"])
	}
	m := c.fails("design_rules", map[string]any{"path": p, "set": map[string]any{"mdWireWir": "1mm"}})
	if !strings.Contains(m["hint"].(string), "mdWireWire") {
		t.Errorf("hint: %v", m)
	}
	c.must("run", map[string]any{"path": p, "commands": "UNDO;"})
	if ps := c.must("design_rules", map[string]any{"path": p})["params"].(map[string]any); ps["mdWireWire"] != before["mdWireWire"] {
		t.Errorf("UNDO did not take the rules back: %v", ps["mdWireWire"])
	}
}

func TestNetClass(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch, brd := boardPair(t, c, "nc")
	r := c.must("net_class", map[string]any{"path": sch, "number": 1, "name": "power", "width": 0.6, "clearance": 0.3,
		"nets": []any{"VCC", "GND"}})
	var found bool
	for _, x := range r["classes"].([]any) {
		cl := x.(map[string]any)
		if cl["number"].(float64) == 1 {
			found = true
			if cl["name"] != "power" || cl["width"].(float64) != 0.6 || cl["clearance"].(float64) != 0.3 {
				t.Errorf("class 1: %v", cl)
			}
		}
	}
	if !found {
		t.Fatalf("no class 1: %v", r)
	}
	for _, n := range []string{"VCC", "GND"} {
		if x := c.must("describe", map[string]any{"path": sch, "what": "net", "name": n}); x["class"].(float64) != 1 {
			t.Errorf("schematic %s class %v", n, x["class"])
		}
		if x := c.must("describe", map[string]any{"path": brd, "what": "net", "name": n}); x["class"].(float64) != 1 {
			t.Errorf("board %s class %v", n, x["class"])
		}
	}
	if x := c.must("describe", map[string]any{"path": sch, "what": "net", "name": "OUT"}); x["class"].(float64) != 0 {
		t.Errorf("OUT changed class: %v", x["class"])
	}
	c.fails("net_class", map[string]any{"path": sch, "number": 1, "nets": []any{"NOSUCH"}})
	// Routed, the class's nets are at its width.
	c.must("place", map[string]any{"path": brd, "moves": []any{map[string]any{"name": "U1", "x": 30, "y": 40},
		map[string]any{"name": "R1", "x": 60, "y": 50}, map[string]any{"name": "R2", "x": 60, "y": 30}}})
	if r := c.must("autoroute", map[string]any{"path": brd, "wait_seconds": 50}); r["airwires"].(float64) != 0 {
		t.Fatalf("routing: %v", r)
	}
	if x := c.must("describe", map[string]any{"path": brd, "what": "net", "name": "VCC"}); x["min_width"].(float64) < 0.6 {
		t.Errorf("VCC routed at %v, class width 0.6", x["min_width"])
	}
	c.fails("net_class", map[string]any{"path": brd, "number": 2, "nets": []any{"OUT"}})
}

// The recipes guide.md gives for run, on a routed board, down to the
// manufacturing files.
func TestBoardRecipes(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch, brd := boardPair(t, c, "rc")
	c.must("set_outline", map[string]any{"path": brd, "width": 60, "height": 40})
	c.must("place", map[string]any{"path": brd, "moves": []any{
		map[string]any{"name": "U1", "x": 20, "y": 20},
		map[string]any{"name": "R1", "x": 45, "y": 28},
		map[string]any{"name": "R2", "x": 45, "y": 12},
	}})
	if r := c.must("autoroute", map[string]any{"path": brd, "wait_seconds": 50}); r["running"] != false || r["airwires"].(float64) != 0 {
		t.Fatalf("autoroute: %v", r)
	}
	// Ripup one signal and route again.
	c.must("run", map[string]any{"path": brd, "commands": "RIPUP 'OUT';"})
	if s := c.must("describe", map[string]any{"path": brd, "what": "net", "name": "OUT"}); s["airwires"].(float64) == 0 || s["wires"].(float64) != 0 {
		t.Errorf("after RIPUP: %v", s)
	}
	if r := c.must("autoroute", map[string]any{"path": brd, "signals": []any{"OUT"}, "wait_seconds": 50}); r["airwires"].(float64) != 0 {
		t.Errorf("rerouting OUT: %v", r)
	}
	// A ground pour on the bottom, mounting holes, a silkscreen text.
	c.must("run", map[string]any{"path": brd, "commands": "LAYER 16; POLYGON 'GND' 0.4mm (1mm 1mm) (59mm 1mm) (59mm 39mm) (1mm 39mm) (1mm 1mm); RATSNEST;"})
	if s := c.must("describe", map[string]any{"path": brd, "what": "net", "name": "GND"}); s["polygons"].(float64) != 1 {
		t.Errorf("GND pour: %v", s)
	}
	c.must("run", map[string]any{"path": brd, "commands": "HOLE 3.2mm (4mm 4mm) (56mm 4mm) (56mm 36mm) (4mm 36mm);"})
	c.must("run", map[string]any{"path": brd, "commands": "LAYER 21; TEXT 'Rev A' R0 (5mm 30mm); LAYER 1;"})
	drc := c.must("check", map[string]any{"path": brd})
	if drc["errors"].(float64) != 0 || drc["airwires"].(float64) != 0 {
		t.Errorf("DRC: %v", drc)
	}
	c.fails("cam", map[string]any{"path": brd}) // not saved
	c.must("save", map[string]any{"path": brd})
	r := c.must("cam", map[string]any{"path": brd})
	v := r["verify"].(map[string]any)
	if v["ok"] != true {
		t.Errorf("cam verify: %v", v)
	}
	files := strings.Join(toStrings(r["files"]), " ")
	for _, f := range []string{"copper_top.gbr", "copper_bottom.gbr", "profile.gbr", "drill_1_16.xln", "silkscreen_top.gbr"} {
		if !strings.Contains(files, f) {
			t.Errorf("no %s in %s", f, files)
		}
	}
	if v["drill_holes"].(float64) < 8+2*2+4 { // the 555, two resistors, four holes (and vias)
		t.Errorf("drills: %v", v)
	}
	// Schematic edits reach the board: rename and delete.
	c.must("run", map[string]any{"path": sch, "commands": "NAME 'R2' 'R20';"})
	if _, isErr := c.call("describe", map[string]any{"path": brd, "what": "part", "name": "R20"}); isErr {
		t.Error("NAME did not reach the board")
	}
	c.must("run", map[string]any{"path": sch, "commands": "DELETE 'R20';"})
	if _, isErr := c.call("describe", map[string]any{"path": brd, "what": "part", "name": "R20"}); !isErr {
		t.Error("DELETE did not reach the board")
	}
	if ck := c.must("check", map[string]any{"path": sch}); ck["consistent"] != true {
		t.Errorf("not consistent: %v", ck)
	}
}

// Pins that would touch other pins are not placed; stubs that would touch
// something else are taken back.
func TestTouchingIsRefused(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("touch.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 25.4, "y": 25.4})
	// R1's pin 2 is at 30.48; a second R at 35.56 puts its pin 1 there.
	m := c.fails("add_part", map[string]any{"path": p, "device": "R@test", "x": 35.56, "y": 25.4, "name": "R2"})
	if !strings.Contains(m["error"].(string), "would join net") {
		t.Errorf("touching ADD: %v", m)
	}
	if s := c.must("describe", map[string]any{"path": p}); s["parts"].(float64) != 1 || s["nets"].(float64) != 0 {
		t.Errorf("the touching part is still there: %v", s)
	}
	// Gates of a multi-gate part: the INV's output is 5.08 right of its
	// origin, the next gate's input 5.08 left of its own.
	c.must("add_part", map[string]any{"path": p, "device": "INV2N@test", "x": 50.8, "y": 50.8})
	m = c.fails("add_part", map[string]any{"path": p, "device": "INV2N@test", "x": 50.8, "y": 76.2, "name": "IC9",
		"gates": []any{map[string]any{"gate": "B", "x": 60.96, "y": 76.2}}})
	if !strings.Contains(m["error"].(string), "gate B not placed") {
		t.Errorf("touching INVOKE: %v", m)
	}
	// Stubs: R3's pin 1 has R4's pin 2 2.54 mm to its left.
	c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 25.4, "y": 101.6, "name": "R3"})
	c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 12.7, "y": 101.6, "name": "R4"})
	m = c.fails("connect", map[string]any{"path": p, "net": "A", "pins": []any{map[string]any{"part": "R3", "pin": "1"}}})
	if !strings.Contains(m["error"].(string), "not connected") {
		t.Errorf("touching stub: %v", m)
	}
	if _, isErr := c.call("describe", map[string]any{"path": p, "what": "net", "name": "A"}); !isErr {
		t.Error("the touching stub's net is still there")
	}
	if x := c.must("describe", map[string]any{"path": p, "what": "part", "name": "R4"}); pinOf(t, x, "", "2")["net"] != nil {
		t.Errorf("R4 pin 2 was joined: %v", x)
	}
}

func TestOverlapWarning(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("ov.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	r := c.must("add_part", map[string]any{"path": p, "device": "NE555N@test", "x": 50.8, "y": 50.8})
	if len(r["warnings"].([]any)) != 0 {
		t.Errorf("warnings: %v", r["warnings"])
	}
	r = c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 50.8, "y": 53.34, "value": "1k"})
	if w := toStrings(r["warnings"]); len(w) != 1 || !strings.Contains(w[0], "U1") {
		t.Errorf("overlap not reported: %v", w)
	}
}

// A linked schematic and board are saved, and renamed, together.
func TestSaveAsPair(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch, brd := boardPair(t, c, "sa")
	r := c.must("save", map[string]any{"path": brd, "as": c.path("renamed.brd")})
	saved := strings.ToLower(strings.Join(toStrings(r["saved"]), " "))
	if !strings.Contains(saved, "renamed.brd") || !strings.Contains(saved, "renamed.sch") {
		t.Fatalf("saved %v", saved)
	}
	if len(r["unsaved"].([]any)) != 0 {
		t.Errorf("unsaved: %v", r["unsaved"])
	}
	c.fails("describe", map[string]any{"path": sch})
	s := c.must("describe", map[string]any{"path": "renamed.sch"})
	if !strings.HasSuffix(strings.ToLower(s["path"].(string)), "renamed.sch") {
		t.Errorf("path %v", s["path"])
	}
	c.must("run", map[string]any{"path": "renamed.sch", "commands": "VALUE 'R1' '2k';"})
	if e := c.must("describe", map[string]any{"path": "renamed.brd", "what": "part", "name": "R1"}); e["value"] != "2k" {
		t.Errorf("annotation after the rename: %v", e)
	}
	c.must("save", map[string]any{"path": "renamed.sch"})
	for _, f := range []string{"renamed.sch", "renamed.brd", "sa.sch"} {
		if _, err := os.Stat(c.path(f)); err != nil {
			t.Error(err)
		}
	}
	c.must("close", map[string]any{"path": "renamed.brd"})
	o := c.must("open", map[string]any{"path": "renamed.sch"})
	if o["linked"] != true {
		t.Errorf("reopened: %v", o)
	}
}

// Parts and nets over two sheets.
func TestSheets(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("two.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 25.4, "y": 25.4})
	c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 25.4, "y": 25.4, "sheet": 2})
	if s := c.must("describe", map[string]any{"path": p}); s["sheets"].(float64) != 2 {
		t.Fatalf("sheets: %v", s)
	}
	c.must("connect", map[string]any{"path": p, "net": "X", "pins": []any{
		map[string]any{"part": "R1", "pin": "2"}, map[string]any{"part": "R2", "pin": "1"}}})
	n := c.must("describe", map[string]any{"path": p, "what": "net", "name": "X"})
	if len(n["pins"].([]any)) != 2 || len(n["sheets"].([]any)) != 2 {
		t.Errorf("net over two sheets: %v", n)
	}
	c.must("net_class", map[string]any{"path": p, "number": 2, "name": "sig", "nets": []any{"X"}})
	if n := c.must("describe", map[string]any{"path": p, "what": "net", "name": "X"}); n["class"].(float64) != 2 {
		t.Errorf("class over two sheets: %v", n)
	}
	r, isErr := c.call("render", map[string]any{"path": p, "sheet": 1})
	if isErr {
		t.Errorf("render sheet 1: %v", r)
	}
	c.must("save", map[string]any{"path": p})
	b := c.must("create_board", map[string]any{"path": p})
	if s := b["summary"].(map[string]any); s["parts"].(float64) != 2 || s["nets"].(float64) != 1 {
		t.Errorf("board of two sheets: %v", s)
	}
}

// Names that need quoting.
func TestOddNames(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("odd.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 25.4, "y": 25.4, "name": "R$1", "value": "4'7 k"})
	c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 50.8, "y": 25.4, "name": "R-2"})
	for _, net := range []string{"+5V", "!RESET", "D0/D1", "A B"} {
		c.must("connect", map[string]any{"path": p, "net": net, "pins": []any{map[string]any{"part": "R$1", "pin": "1"}}})
		n, isErr := c.call("describe", map[string]any{"path": p, "what": "net", "name": net})
		if isErr || len(n["pins"].([]any)) != 1 {
			t.Errorf("net %q: %v", net, n)
		}
		c.must("run", map[string]any{"path": p, "commands": "UNDO; UNDO;"})
	}
	if x := c.must("describe", map[string]any{"path": p, "what": "part", "name": "R$1"}); x["value"] != "4'7 k" {
		t.Errorf("value %v", x["value"])
	}
}

// File commands in run: WRITE renames (the drawing follows), the commands
// that need windows are refused with a hint.
func TestFileCommandsInRun(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("f.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 25.4, "y": 25.4})
	c.must("run", map[string]any{"path": p, "commands": "WRITE 'g.sch';"})
	if len(c.srv.docs) != 1 {
		t.Errorf("%d drawings registered after WRITE name", len(c.srv.docs))
	}
	c.fails("describe", map[string]any{"path": p})
	c.must("describe", map[string]any{"path": "g.sch"})
	for _, cmd := range []string{"EDIT 'h.sch';", "OPEN 'x.lbr';", "CLOSE;", "EDIT .brd;"} {
		m := c.fails("run", map[string]any{"path": "g.sch", "commands": cmd})
		if !strings.Contains(m["hint"].(string), "open, close and save tools") {
			t.Errorf("%s: %v", cmd, m)
		}
	}
	c.must("run", map[string]any{"path": "g.sch", "commands": "QUIT;"}) // ignored
	c.must("run", map[string]any{"path": "g.sch", "commands": "EXPORT NETLIST 'n.txt';"})
	if _, err := os.Stat(c.path("n.txt")); err != nil {
		t.Error(err)
	}
}

// smdLibrary is the guide's recipe for a new part: an SMD regulator in a
// millimetre library.
const smdLibrary = `GRID MM 0.05;
EDIT SOT23.pac;
SMD 1.0 1.4 '1' (-0.95 -1.1);
SMD 1.0 1.4 '2' (0.95 -1.1);
SMD 1.0 1.4 '3' (0 1.1);
LAYER 21;
WIRE 0.15 (-1.5 -0.4) (1.5 -0.4) (1.5 0.4) (-1.5 0.4) (-1.5 -0.4);
CHANGE SIZE 1mm;
CHANGE RATIO 10;
LAYER 25;
TEXT '>NAME' (-1.5 2.2);
LAYER 27;
TEXT '>VALUE' (-1.5 -2.8);
CHANGE SIZE 1.778mm;
EDIT LDO.sym;
LAYER 94;
WIRE 0.254 (-5.08 -2.54) (5.08 -2.54) (5.08 2.54) (-5.08 2.54) (-5.08 -2.54);
PIN 'IN' in short R0 (-7.62 0);
PIN 'OUT' out short R180 (7.62 0);
PIN 'GND' pwr short R90 (0 -5.08);
LAYER 95;
TEXT '>NAME' (-5.08 3.3);
LAYER 96;
TEXT '>VALUE' (-5.08 -4.5);
EDIT LDO.dev;
DESCRIPTION 'Low dropout regulator, SOT-23';
ADD LDO 'G$1' (0 0);
PREFIX 'U';
PACKAGE SOT23 '';
CONNECT G$1.GND 1 G$1.OUT 2 G$1.IN 3;
`

func TestSMDLibraryPart(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	lbr := c.path("mine.lbr")
	c.must("open", map[string]any{"path": lbr, "create": true})
	c.must("run", map[string]any{"path": lbr, "commands": smdLibrary})
	c.must("save", map[string]any{"path": lbr})
	c.must("close", map[string]any{"path": lbr})
	h := c.must("search_library", map[string]any{"query": "regulator", "refresh": true})
	if hs := h["hits"].([]any); len(hs) != 1 || hs[0].(map[string]any)["add"] != "LDO@mine" || hs[0].(map[string]any)["smd"] != true {
		t.Fatalf("search: %v", h)
	}
	d := c.must("describe_device", map[string]any{"device": "LDO@mine"})
	if len(d["pins"].([]any)) != 3 || d["prefix"] != "U" {
		t.Errorf("device: %v", d)
	}
	sch := c.path("ldo.sch")
	c.must("open", map[string]any{"path": sch, "create": true})
	c.must("add_part", map[string]any{"path": sch, "device": "LDO@mine", "x": 50.8, "y": 50.8, "value": "3V3"})
	c.must("add_part", map[string]any{"path": sch, "device": "C@test", "x": 25.4, "y": 38.1, "rotation": 90, "value": "1u"})
	c.must("add_part", map[string]any{"path": sch, "device": "C@test", "x": 76.2, "y": 38.1, "rotation": 90, "value": "1u"})
	c.must("add_part", map[string]any{"path": sch, "device": "HDR6P@test", "x": 101.6, "y": 50.8})
	for net, pins := range map[string][]any{
		"VIN": {map[string]any{"part": "U1", "pin": "IN"}, map[string]any{"part": "C1", "pin": "2"}, map[string]any{"part": "J1", "pin": "1"}},
		"3V3": {map[string]any{"part": "U1", "pin": "OUT"}, map[string]any{"part": "C2", "pin": "2"}, map[string]any{"part": "J1", "pin": "2"}},
		"GND": {map[string]any{"part": "U1", "pin": "GND"}, map[string]any{"part": "C1", "pin": "1"}, map[string]any{"part": "C2", "pin": "1"}, map[string]any{"part": "J1", "pin": "3"}},
	} {
		c.must("connect", map[string]any{"path": sch, "net": net, "pins": pins})
	}
	if ck := c.must("check", map[string]any{"path": sch}); ck["errors"].(float64) != 0 {
		t.Errorf("ERC: %v", ck)
	}
	c.must("save", map[string]any{"path": sch})
	brd := c.must("create_board", map[string]any{"path": sch})["board"].(string)
	c.must("set_outline", map[string]any{"path": brd, "width": 40, "height": 25})
	p := c.must("place", map[string]any{"path": brd, "moves": []any{
		map[string]any{"name": "U1", "x": 18, "y": 12},
		map[string]any{"name": "C1", "x": 8, "y": 12, "rotation": 90},
		map[string]any{"name": "C2", "x": 26, "y": 12, "rotation": 90},
		map[string]any{"name": "J1", "x": 35, "y": 12},
	}})
	if len(p["warnings"].([]any)) != 0 {
		t.Errorf("placement warnings: %v", p["warnings"])
	}
	c.must("design_rules", map[string]any{"path": brd, "set": map[string]any{"mdWireWire": "0.2mm", "msWidth": "0.25mm"}})
	if r := c.must("autoroute", map[string]any{"path": brd, "wait_seconds": 50}); r["airwires"].(float64) != 0 {
		t.Fatalf("routing: %v", r)
	}
	if ck := c.must("check", map[string]any{"path": brd}); ck["errors"].(float64) != 0 {
		t.Errorf("DRC: %v", ck)
	}
	c.must("save", map[string]any{"path": brd})
	r := c.must("cam", map[string]any{"path": brd})
	if v := r["verify"].(map[string]any); v["ok"] != true {
		t.Errorf("cam: %v", v)
	}
	paste, err := os.ReadFile(c.path("ldo_cam/CAMOutputs/GerberFiles/solderpaste_top.gbr"))
	if err != nil || !strings.Contains(string(paste), "D03") {
		t.Errorf("no paste for the SMDs: %v", err)
	}
}

// A library made in the root is found at once although the library path
// (the user's settings) does not name the root, even with libraries
// chosen by USE.
func TestOwnLibraryInRoot(t *testing.T) {
	other := t.TempDir()
	for _, explicit := range []bool{false, true} {
		set := editor.NewSettings()
		set.LibraryPath = []string{other}
		if explicit {
			set.UsedExplicit = true
		}
		c := serveWith(t, t.TempDir(), set)
		lbr := c.path("mine.lbr")
		c.must("open", map[string]any{"path": lbr, "create": true})
		c.must("run", map[string]any{"path": lbr, "commands": smdLibrary})
		c.must("save", map[string]any{"path": lbr})
		h := c.must("search_library", map[string]any{"query": "LDO"}) // no refresh
		if hs := h["hits"].([]any); len(hs) != 1 || hs[0].(map[string]any)["add"] != "LDO@mine" {
			t.Fatalf("explicit %v: search %v", explicit, h)
		}
		sch := c.path("s.sch")
		c.must("open", map[string]any{"path": sch, "create": true})
		c.must("add_part", map[string]any{"path": sch, "device": "LDO@mine", "x": 25.4, "y": 25.4})
		// Changed and written with run: found again with the change.
		c.must("run", map[string]any{"path": lbr, "commands": "EDIT LDO.dev; DESCRIPTION 'Linear regulator three terminal'; WRITE;"})
		if h := c.must("search_library", map[string]any{"query": "terminal linear"}); h["total"].(float64) != 1 {
			t.Errorf("explicit %v: after WRITE: %v", explicit, h)
		}
	}
	// A server started on a root that already holds a library.
	dir := t.TempDir()
	c := serveWith(t, dir, editor.NewSettings())
	lbr := c.path("old.lbr")
	c.must("open", map[string]any{"path": lbr, "create": true})
	c.must("run", map[string]any{"path": lbr, "commands": smdLibrary})
	c.must("save", map[string]any{"path": lbr})
	set := editor.NewSettings()
	set.UsedExplicit = true
	c2 := serveWith(t, dir, set)
	if h := c2.must("search_library", map[string]any{"query": "LDO"}); h["total"].(float64) != 1 {
		t.Errorf("a new server: %v", h)
	}
}

// render's layers show other layers without changing the drawing.
func TestRenderLayers(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	_, brd := boardPair(t, c, "rl")
	c.must("save", map[string]any{"path": brd})
	for _, l := range []any{"top", "bottom", "silk", "copper", []any{1, 20}} {
		r, isErr := c.call("render", map[string]any{"path": brd, "layers": l})
		if isErr {
			t.Errorf("layers %v: %v", l, r)
		}
	}
	c.fails("render", map[string]any{"path": brd, "layers": "sideways"})
	c.fails("render", map[string]any{"path": brd, "layers": []any{1.5}})
	if s := c.must("describe", map[string]any{"path": brd}); s["dirty"] != false {
		t.Errorf("render changed the board: %v", s)
	}
}

// A stub from a pin inside its symbol's frame (pin headers) runs out past
// the frame, so the label does not sit on the symbol.
func TestStubClearsFrame(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("hdr.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	c.must("add_part", map[string]any{"path": p, "device": "HDRIN@test", "x": 50.8, "y": 50.8})
	c.must("connect", map[string]any{"path": p, "net": "A", "pins": []any{map[string]any{"part": "J1", "pin": "2"}}})
	e := c.srv.docs[docKey(p)].ed
	frameLeft := 50.8 - 0.25*25.4
	minX := 1e9
	for _, n := range e.File.Drawing.Schematic.Sheets.Sheets[0].Nets.Nets {
		for _, s := range n.Segments {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok {
					minX = min(minX, w.X1.MM(), w.X2.MM())
				}
			}
		}
	}
	if minX > frameLeft-1.27 {
		t.Errorf("the stub ends at x %g, inside or at the frame (left edge %g)", minX, frameLeft)
	}
}

// effort sets Eagle's Effort in the board (as its autorouter dialog does):
// low runs fewer variants than high, the setting stays for the next call,
// and the result says which was used.
func TestAutorouteEffort(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	_, brd := boardPair(t, c, "eff")
	c.must("set_outline", map[string]any{"path": brd, "width": 60, "height": 40})
	c.must("place", map[string]any{"path": brd, "moves": []any{
		map[string]any{"name": "U1", "x": 20, "y": 20},
		map[string]any{"name": "R1", "x": 45, "y": 28},
		map[string]any{"name": "R2", "x": 45, "y": 12},
	}})
	c.fails("autoroute", map[string]any{"path": brd, "effort": "extreme"})
	count := map[string]int{}
	for _, eff := range []string{"low", "high"} {
		r := c.must("autoroute", map[string]any{"path": brd, "effort": eff, "stop_when_complete": 0, "wait_seconds": 50})
		if r["running"] != false || r["effort"] != eff || r["airwires"].(float64) != 0 {
			t.Fatalf("effort %s: %v", eff, r)
		}
		count[eff] = len(r["variants"].([]any))
		c.must("run", map[string]any{"path": brd, "commands": "RIPUP;"})
	}
	if count["low"] >= count["high"] {
		t.Errorf("variants: low %d, high %d", count["low"], count["high"])
	}
	if r := c.must("autoroute", map[string]any{"path": brd, "wait_seconds": 50}); r["effort"] != "high" {
		t.Errorf("the board's setting is not kept: %v", r["effort"])
	}
}

// Eagle's plausibility check of the clearances: design_rules and check
// report what Eagle would ask about, and nothing once it is fixed.
func TestRuleWarnings(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	_, brd := boardPair(t, c, "plaus")
	if r := c.must("design_rules", map[string]any{"path": brd}); r["rule_warnings"] != nil {
		t.Fatalf("new board's rules: %v", r["rule_warnings"])
	}
	r := c.must("design_rules", map[string]any{"path": brd, "set": map[string]any{"mdWireWire": "0.15mm", "mdWirePad": "0.15mm",
		"mdWireVia": "0.15mm", "mdPadPad": "0.2mm", "mdPadVia": "0.15mm", "mdViaVia": "0.2mm"}})
	w, _ := r["rule_warnings"].([]any)
	if len(w) != 1 || w[0] != "mdSmdVia (6mil) is larger than mdPadVia (0.15mm)" || r["rule_hint"] == nil {
		t.Fatalf("rule_warnings %v", r["rule_warnings"])
	}
	if r := c.must("check", map[string]any{"path": brd}); len(r["rule_warnings"].([]any)) != 1 {
		t.Errorf("check: %v", r["rule_warnings"])
	}
	r = c.must("design_rules", map[string]any{"path": brd, "set": map[string]any{"mdSmdVia": "0.15mm", "mdWireWire": "0mil"}})
	if w, _ := r["rule_warnings"].([]any); len(w) != 1 || w[0] != "mdWireWire is 0" {
		t.Errorf("zero: %v", r["rule_warnings"])
	}
	r = c.must("design_rules", map[string]any{"path": brd, "set": map[string]any{"mdWireWire": "0.15mm"}})
	if r["rule_warnings"] != nil {
		t.Errorf("fixed: %v", r["rule_warnings"])
	}
	if r := c.must("check", map[string]any{"path": brd}); r["rule_warnings"] != nil {
		t.Errorf("check fixed: %v", r["rule_warnings"])
	}
}
