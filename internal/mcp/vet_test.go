package mcp

import (
	"os"
	"strings"
	"testing"
)

func pinsArg(pp ...string) []any {
	var out []any
	for i := 0; i+1 < len(pp); i += 2 {
		out = append(out, map[string]any{"part": pp[i], "pin": pp[i+1]})
	}
	return out
}

func TestDisconnect(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch, brd := boardPair(t, c, "dc")
	// R1 pin 1 is on OUT with U1's OUT: take R1 off.
	r := c.must("disconnect", map[string]any{"path": sch, "pins": pinsArg("R1", "1")})
	if len(r["disconnected"].([]any)) != 1 {
		t.Fatalf("disconnect: %v", r)
	}
	n := c.must("describe", map[string]any{"path": sch, "what": "net", "name": "OUT"})
	if len(n["pins"].([]any)) != 1 {
		t.Errorf("OUT after disconnect: %v", n)
	}
	if x := c.must("describe", map[string]any{"path": sch, "what": "part", "name": "R1"}); pinOf(t, x, "", "1")["net"] != nil {
		t.Errorf("R1 pin 1 still on a net: %v", x)
	}
	// The stub's label went with its wire, and the board followed.
	e := c.srv.docs[docKey(sch)].ed
	for _, sg := range e.NetSegments("OUT") {
		if len(sg.Pins) == 0 {
			t.Errorf("a segment without pins is left: %+v", sg)
		}
	}
	if el := c.must("describe", map[string]any{"path": brd, "what": "part", "name": "R1"}); el["pads"].([]any)[0].(map[string]any)["signal"] != nil {
		t.Errorf("the board kept R1 pad 1 on its signal: %v", el)
	}
	if ck := c.must("check", map[string]any{"path": sch}); ck["consistent"] != true {
		t.Errorf("not consistent: %v", ck)
	}
	// Again: already off. The last pin: the net goes.
	r = c.must("disconnect", map[string]any{"path": sch, "pins": pinsArg("R1", "1", "U1", "OUT")})
	if len(r["already"].([]any)) != 1 || len(r["disconnected"].([]any)) != 1 {
		t.Errorf("second disconnect: %v", r)
	}
	if _, isErr := c.call("describe", map[string]any{"path": sch, "what": "net", "name": "OUT"}); !isErr {
		t.Error("net OUT is still there with no pins")
	}
	// The pin can be connected again, elsewhere.
	c.must("connect", map[string]any{"path": sch, "net": "GND", "pins": pinsArg("R1", "1")})
	// A drawn wire between two pins is not a stub: refused, nothing changed.
	c.must("add_part", map[string]any{"path": sch, "device": "R@test", "x": 101.6, "y": 101.6, "name": "RA", "value": "1"})
	c.must("add_part", map[string]any{"path": sch, "device": "R@test", "x": 127, "y": 101.6, "name": "RB", "value": "1"})
	c.must("run", map[string]any{"path": sch, "commands": "NET 'W' (106.68mm 101.6mm) (121.92mm 101.6mm);"})
	m := c.fails("disconnect", map[string]any{"path": sch, "pins": pinsArg("RA", "2")})
	if !strings.Contains(m["error"].(string), "shares a net segment") || !strings.Contains(m["hint"].(string), "DELETE (") {
		t.Errorf("shared segment: %v", m)
	}
	if n := c.must("describe", map[string]any{"path": sch, "what": "net", "name": "W"}); len(n["pins"].([]any)) != 2 {
		t.Errorf("W changed: %v", n)
	}
	c.fails("disconnect", map[string]any{"path": brd, "pins": pinsArg("R1", "1")})
}

func TestRenameNet(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch, brd := boardPair(t, c, "rn")
	// VCC has three stubs; a fourth on sheet 2.
	c.must("add_part", map[string]any{"path": sch, "device": "R@test", "x": 25.4, "y": 25.4, "sheet": 2, "name": "R9", "value": "1"})
	c.must("connect", map[string]any{"path": sch, "net": "VCC", "pins": pinsArg("R9", "1")})
	r := c.must("rename_net", map[string]any{"path": sch, "net": "VCC", "name": "+5V"})
	if n := r["net"].(map[string]any); n["name"] != "+5V" || len(n["pins"].([]any)) != 4 || len(n["sheets"].([]any)) != 2 {
		t.Fatalf("renamed: %v", r)
	}
	if _, isErr := c.call("describe", map[string]any{"path": sch, "what": "net", "name": "VCC"}); !isErr {
		t.Error("VCC is still there")
	}
	if s := c.must("describe", map[string]any{"path": brd, "what": "net", "name": "+5V"}); len(s["pads"].([]any)) != 4 {
		t.Errorf("board signal: %v", s)
	}
	if ck := c.must("check", map[string]any{"path": sch}); ck["consistent"] != true {
		t.Errorf("not consistent: %v", ck)
	}
	// Onto another net's name: the two are one.
	r = c.must("rename_net", map[string]any{"path": sch, "net": "OUT", "name": "GND"})
	if n := r["net"].(map[string]any); len(n["pins"].([]any)) != 4 {
		t.Errorf("joined: %v", r)
	}
	c.fails("rename_net", map[string]any{"path": sch, "net": "NOSUCH", "name": "X"})
	c.fails("rename_net", map[string]any{"path": brd, "net": "GND", "name": "X"})
}

func TestDrawings(t *testing.T) {
	c := newTestServer(t)
	if d := c.must("drawings", map[string]any{}); len(d["drawings"].([]any)) != 0 {
		t.Errorf("at the start: %v", d)
	}
	c.testLibrary()
	sch, _ := boardPair(t, c, "dw")
	c.must("run", map[string]any{"path": sch, "commands": "VALUE 'R1' '9k';"})
	d := c.must("drawings", map[string]any{})
	rows := d["drawings"].([]any)
	if len(rows) != 2 {
		t.Fatalf("drawings: %v", d)
	}
	for _, x := range rows {
		r := x.(map[string]any)
		if r["linked"] != true || r["dirty"] != true || r["partner"] == nil {
			t.Errorf("row: %v", r)
		}
	}
}

func TestSaveAsSafety(t *testing.T) {
	c := newTestServer(t)
	a, b := c.path("a.brd"), c.path("b.brd")
	c.must("open", map[string]any{"path": a, "create": true})
	c.must("open", map[string]any{"path": b, "create": true})
	// Onto an open drawing's name; onto a file that exists.
	m := c.fails("save", map[string]any{"path": a, "as": b})
	if !strings.Contains(m["error"].(string), "another open drawing") {
		t.Errorf("onto an open drawing: %v", m)
	}
	c.must("save", map[string]any{"path": b})
	c.must("close", map[string]any{"path": b})
	m = c.fails("save", map[string]any{"path": a, "as": b})
	if !strings.Contains(m["hint"].(string), "overwrite") {
		t.Errorf("onto a file: %v", m)
	}
	if len(c.srv.docs) != 1 {
		t.Errorf("%d drawings after the refusals", len(c.srv.docs))
	}
	c.must("save", map[string]any{"path": a, "as": b, "overwrite": true})
	// Into a folder that is not there yet.
	c.must("save", map[string]any{"path": b, "as": c.path("new/deeper/c.brd")})
	if _, err := os.Stat(c.path("new/deeper/c.brd")); err != nil {
		t.Error(err)
	}
	// A linked pair onto an existing schematic's name.
	c.testLibrary()
	sch, _ := boardPair(t, c, "pair")
	os.WriteFile(c.path("taken.brd"), []byte("x"), 0o644)
	m = c.fails("save", map[string]any{"path": sch, "as": c.path("taken.sch")})
	if !strings.Contains(m["error"].(string), "taken.brd") {
		t.Errorf("the partner's file: %v", m)
	}
	// A board from nothing beside a schematic of its name.
	c.must("open", map[string]any{"path": c.path("solo.sch"), "create": true})
	m = c.fails("open", map[string]any{"path": c.path("solo.brd"), "create": true})
	if !strings.Contains(m["hint"].(string), "create_board") {
		t.Errorf("a board beside a schematic: %v", m)
	}
}

// Locked parts, placing on the bottom, help on an unknown command, a
// notification with an id, and describe and render of a library.
func TestLockedPartsAndLibraryViews(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	_, brd := boardPair(t, c, "lk")
	c.must("run", map[string]any{"path": brd, "commands": "LOCK 'U1';"})
	m := c.fails("place", map[string]any{"path": brd, "moves": []any{
		map[string]any{"name": "R1", "x": 30, "y": 30}, map[string]any{"name": "U1", "x": 10, "y": 10}}})
	if !strings.Contains(m["error"].(string), "locked") || !strings.Contains(m["hint"].(string), "LOCK -") {
		t.Errorf("locked: %v", m)
	}
	if p := toStrings(m["placed"]); len(p) != 1 || p[0] != "R1" {
		t.Errorf("placed before the failure: %v", m["placed"])
	}
	c.must("run", map[string]any{"path": brd, "commands": "LOCK -U1;"})
	c.must("place", map[string]any{"path": brd, "moves": []any{map[string]any{"name": "U1", "x": 10, "y": 10, "side": "bottom", "rotation": 270}}})
	if u := c.must("describe", map[string]any{"path": brd, "what": "part", "name": "U1"}); u["side"] != "bottom" || u["rotation"].(float64) != 270 {
		t.Errorf("bottom and turned: %v", u)
	}
	c.fails("help", map[string]any{"command": "NOSUCH"})
	// A notification sent with an id gets a result.
	r := c.request("notifications/whatever", nil)
	if _, ok := r["result"]; !ok {
		t.Errorf("notification with an id: %v", r)
	}
	lbr := c.path("test.lbr")
	c.must("open", map[string]any{"path": lbr})
	if m := c.fails("describe", map[string]any{"path": lbr, "what": "parts"}); !strings.Contains(m["hint"].(string), "what: library") {
		t.Errorf("parts of a library: %v", m)
	}
	if m := c.fails("render", map[string]any{"path": lbr}); !strings.Contains(m["hint"].(string), "EDIT name") {
		t.Errorf("render of a library's contents: %v", m)
	}
	c.must("run", map[string]any{"path": lbr, "commands": "EDIT NE555.sym;"})
	if r, isErr := c.call("render", map[string]any{"path": lbr}); isErr {
		t.Errorf("render of a symbol: %v", r)
	}
}

// A board without a schematic, from packages to verified manufacturing
// files.
func TestBoardWithoutSchematic(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	brd := c.path("solo.brd")
	c.must("open", map[string]any{"path": brd, "create": true})
	u := c.must("add_part", map[string]any{"path": brd, "device": "DIL8@test", "x": 15, "y": 15, "name": "U1", "value": "555"})
	if len(u["pads"].([]any)) != 8 {
		t.Fatalf("pads: %v", u)
	}
	c.must("add_part", map[string]any{"path": brd, "device": "AX4@test", "x": 35, "y": 20, "name": "R1", "value": "1k"})
	c.must("add_part", map[string]any{"path": brd, "device": "AX4@test", "x": 35, "y": 10, "name": "R2", "value": "1k", "rotation": 180})
	pad := func(el, p string) any { return map[string]any{"part": el, "pad": p} }
	c.must("connect", map[string]any{"path": brd, "net": "OUT", "pins": []any{pad("U1", "3"), pad("R1", "1")}})
	c.must("connect", map[string]any{"path": brd, "net": "VCC", "pins": []any{pad("U1", "8"), pad("R1", "2"), pad("R2", "1")}})
	c.must("connect", map[string]any{"path": brd, "net": "GND", "pins": []any{pad("U1", "1"), pad("R2", "2")}})
	// Adding a pad to an existing signal; a pad on another signal is refused.
	c.must("connect", map[string]any{"path": brd, "net": "GND", "pins": []any{pad("U1", "5")}})
	if s := c.must("describe", map[string]any{"path": brd, "what": "net", "name": "GND"}); len(s["pads"].([]any)) != 3 {
		t.Errorf("GND: %v", s)
	}
	c.fails("connect", map[string]any{"path": brd, "net": "OUT", "pins": []any{pad("U1", "8")}})
	c.fails("connect", map[string]any{"path": brd, "net": "X", "pins": []any{map[string]any{"part": "U1", "pin": "OUT"}}})
	c.must("net_class", map[string]any{"path": brd, "number": 1, "name": "power", "width": 0.5, "nets": []any{"VCC", "GND"}})
	c.must("rename_net", map[string]any{"path": brd, "net": "OUT", "name": "CLK"})
	if s := c.must("describe", map[string]any{"path": brd, "what": "net", "name": "CLK"}); len(s["pads"].([]any)) != 2 {
		t.Errorf("CLK: %v", s)
	}
	c.must("set_outline", map[string]any{"path": brd, "width": 50, "height": 30})
	if r := c.must("autoroute", map[string]any{"path": brd, "wait_seconds": 50}); r["running"] != false || r["airwires"].(float64) != 0 {
		t.Fatalf("autoroute: %v", r)
	}
	if s := c.must("describe", map[string]any{"path": brd, "what": "net", "name": "VCC"}); s["min_width"].(float64) < 0.5 {
		t.Errorf("VCC width: %v", s)
	}
	if ck := c.must("check", map[string]any{"path": brd}); ck["errors"].(float64) != 0 {
		t.Errorf("DRC: %v", ck)
	}
	c.must("save", map[string]any{"path": brd})
	if v := c.must("cam", map[string]any{"path": brd})["verify"].(map[string]any); v["ok"] != true {
		t.Errorf("cam: %v", v)
	}
}

// A schematic and a board of the same name that do not agree open
// unlinked, and say why.
func TestUnlinkedPair(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch, brd := boardPair(t, c, "ul")
	c.must("save", map[string]any{"path": sch})
	c.must("close", map[string]any{"path": sch})
	// The schematic alone gains a part: the board on disk no longer agrees.
	b, _ := os.ReadFile(brd)
	os.Rename(brd, brd+".away")
	c.must("open", map[string]any{"path": sch})
	c.must("add_part", map[string]any{"path": sch, "device": "R@test", "x": 101.6, "y": 101.6, "value": "1"})
	c.must("save", map[string]any{"path": sch})
	c.must("close", map[string]any{"path": sch})
	os.WriteFile(brd, b, 0o644)
	o := c.must("open", map[string]any{"path": sch})
	if o["linked"] != false || len(o["consistency"].([]any)) == 0 {
		t.Fatalf("an inconsistent pair: %v", o)
	}
	ck := c.must("check", map[string]any{"path": sch})
	if ck["consistent"] != false {
		t.Errorf("check: %v", ck)
	}
	d := c.must("drawings", map[string]any{})
	for _, x := range d["drawings"].([]any) {
		if x.(map[string]any)["linked"] != false {
			t.Errorf("drawings: %v", x)
		}
	}
	// Both still work on their own.
	c.must("describe", map[string]any{"path": brd, "what": "parts"})
	c.must("close", map[string]any{"path": sch, "discard": true})
}

// AUTO in run would block the server until the board is routed: refused,
// in every spelling, with the settings commands let through.
func TestRunRefusesAuto(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	_, brd := boardPair(t, c, "au")
	for _, cmd := range []string{"AUTO;", "AU", "auto GND;", "GRID MM; AUT;", "RIPUP; AUTO ! GND;", "ROUTE AUT", "MOVE AUTO;", "GRID MM AUTO"} {
		m := c.fails("run", map[string]any{"path": brd, "commands": cmd})
		if !strings.Contains(m["hint"].(string), "autoroute tool") {
			t.Errorf("%q: %v", cmd, m)
		}
	}
	ctl := c.path("x.ctl")
	c.must("run", map[string]any{"path": brd, "commands": "AUTO SAVE '" + ctl + "'; AUTO LOAD '" + ctl + "';"})
	c.must("run", map[string]any{"path": brd, "commands": "TEXT 'AUTO' (1 1);"}) // a text, not the command
	if s := c.must("describe", map[string]any{"path": brd}); s["airwires"].(float64) == 0 {
		t.Errorf("something was routed: %v", s)
	}
}

// The guide's way of moving a part's name text: SMASH at the part's
// origin, then MOVE the text.
func TestSmashRecipe(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("sm.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 25.4, "y": 25.4, "value": "1k"})
	c.must("run", map[string]any{"path": p, "commands": "SMASH (25.4mm 25.4mm);"})
	e := c.srv.docs[docKey(p)].ed
	in := e.File.Drawing.Schematic.Sheets.Sheets[0].Instances.Instances[0]
	if !in.Smashed {
		t.Fatal("not smashed")
	}
	// The name text of R: '>NAME' at (-0.1 0.08) inch from the origin.
	var nameAt [2]float64
	for _, a := range in.Attributes {
		if a.Name == "NAME" {
			nameAt = [2]float64{a.X.Or(0).MM(), a.Y.Or(0).MM()}
		}
	}
	if nameAt == [2]float64{} {
		t.Fatalf("no NAME attribute after SMASH: %+v", in.Attributes)
	}
	c.must("run", map[string]any{"path": p, "commands": fmtArgs("MOVE (%gmm %gmm) (40mm 40mm);", nameAt[0], nameAt[1])})
	in = e.File.Drawing.Schematic.Sheets.Sheets[0].Instances.Instances[0]
	moved := false
	for _, a := range in.Attributes {
		if a.Name == "NAME" {
			moved = a.X.Or(0).MM() == 40 && a.Y.Or(0).MM() == 40
			t.Logf("NAME from %v to (%g %g)", nameAt, a.X.Or(0).MM(), a.Y.Or(0).MM())
		}
	}
	if !moved {
		t.Error("the name text did not move to (40 40)")
	}
}

// Near part numbers, label positions, polygon layers, cam on an unrouted
// board.
func TestNearPartsLabelsPolygonsAndUnroutedCAM(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	m := c.must("search_library", map[string]any{"query": "NE556N"})
	if m["partial"] != true || len(m["hits"].([]any)) == 0 || m["hits"].([]any)[0].(map[string]any)["add"] != "NE555N@test" {
		t.Errorf("near NE556N: %v", m)
	}
	sch, brd := boardPair(t, c, "np")
	r := c.must("connect", map[string]any{"path": sch, "net": "X", "pins": pinsArg("U1", "TRIG")})
	lab := r["connected"].([]any)[0].(map[string]any)["label"].([]any)
	pin := r["connected"].([]any)[0].(map[string]any)
	if lab[0].(float64) != pin["x"].(float64)-2.54 || lab[1].(float64) != pin["y"].(float64) {
		t.Errorf("label %v for a pin at (%v %v)", lab, pin["x"], pin["y"])
	}
	c.must("save", map[string]any{"path": sch})
	m = c.fails("cam", map[string]any{"path": brd})
	if !strings.Contains(m["error"].(string), "not routed") {
		t.Errorf("cam on an unrouted board: %v", m)
	}
	if r := c.must("cam", map[string]any{"path": brd, "force": true, "verify": false}); len(r["files"].([]any)) == 0 {
		t.Errorf("forced cam: %v", r)
	}
	c.must("run", map[string]any{"path": brd, "commands": "LAYER 16; POLYGON 'GND' 0.4mm (1mm 1mm) (50mm 1mm) (50mm 40mm) (1mm 1mm);"})
	if s := c.must("describe", map[string]any{"path": brd, "what": "net", "name": "GND"}); len(s["polygon_layers"].([]any)) != 1 || s["polygon_layers"].([]any)[0].(float64) != 16 {
		t.Errorf("polygon layers: %v", s)
	}
	c.fails("run", map[string]any{"path": brd, "commands": "ROUTE AUT"})
}
