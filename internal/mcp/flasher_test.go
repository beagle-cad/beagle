package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const in = 25.4 // mm per inch

// TestFlasher builds a 555 LED flasher from nothing through MCP calls
// only: library, schematic, board, placement, routing, checks, saving.
func TestFlasher(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch := c.path("flasher.sch")
	c.must("open", map[string]any{"path": sch, "create": true})

	parts := []struct {
		name, device string
		x, y         float64
		value        string
	}{
		{"U1", "NE555N@test", 3.0, 3.0, ""},
		{"R1", "R@test", 1.5, 4.0, "1k"},
		{"R2", "R@test", 1.5, 3.5, "47k"},
		{"C1", "C@test", 1.5, 2.5, "10u"},
		{"C2", "C@test", 1.5, 2.0, "10n"},
		{"R3", "R@test", 4.5, 3.5, "470"},
		{"R4", "R@test", 4.5, 2.5, "470"},
		{"LED1", "LED3MM@test", 5.5, 3.5, ""},
		{"LED2", "LED3MM@test", 5.5, 2.5, ""},
		{"IC1", "INV2N@test", 3.0, 1.0, ""},
		{"J1", "HDR6P@test", 6.5, 1.5, ""},
	}
	for _, p := range parts {
		args := map[string]any{"path": sch, "device": p.device, "x": p.x * in, "y": p.y * in, "name": p.name}
		if p.value != "" {
			args["value"] = p.value
		}
		if p.name == "IC1" {
			args["gates"] = []any{
				map[string]any{"gate": "B", "x": 4.0 * in, "y": 1.0 * in},
				map[string]any{"gate": "P", "x": 2.0 * in, "y": 1.0 * in},
			}
		}
		c.must("add_part", args)
	}
	pin := func(part, pin string) map[string]any {
		if g, p, ok := strings.Cut(pin, "."); ok {
			return map[string]any{"part": part, "gate": g, "pin": p}
		}
		return map[string]any{"part": part, "pin": pin}
	}
	nets := []struct {
		name string
		pins [][2]string
	}{
		{"VCC", [][2]string{{"U1", "VCC"}, {"U1", "RESET"}, {"R1", "1"}, {"J1", "1"}, {"IC1", "P.VCC"}}},
		{"GND", [][2]string{{"U1", "GND"}, {"C1", "2"}, {"C2", "2"}, {"LED1", "C"}, {"LED2", "C"}, {"J1", "2"}, {"IC1", "P.GND"}}},
		{"DIS", [][2]string{{"U1", "DISCH"}, {"R1", "2"}, {"R2", "1"}, {"J1", "6"}}},
		{"TH", [][2]string{{"U1", "THRES"}, {"U1", "TRIG"}, {"R2", "2"}, {"C1", "1"}, {"J1", "5"}}},
		{"CV", [][2]string{{"U1", "CTRL"}, {"C2", "1"}}},
		{"CLK", [][2]string{{"U1", "OUT"}, {"IC1", "A.I"}, {"R3", "1"}, {"J1", "3"}}},
		{"NCLK", [][2]string{{"IC1", "A.O"}, {"IC1", "B.I"}, {"R4", "1"}, {"J1", "4"}}},
		{"LA", [][2]string{{"R3", "2"}, {"LED1", "A"}}},
		{"LB", [][2]string{{"R4", "2"}, {"LED2", "A"}}},
	}
	for _, n := range nets {
		var pins []any
		for _, p := range n.pins {
			pins = append(pins, pin(p[0], p[1]))
		}
		c.must("connect", map[string]any{"path": sch, "net": n.name, "pins": pins})
	}
	erc := c.must("check", map[string]any{"path": sch})
	for _, m := range erc["messages"].([]any) {
		t.Logf("ERC: %v", m)
	}
	if erc["errors"].(float64) != 0 {
		t.Errorf("ERC errors: %v", erc)
	}
	c.must("save", map[string]any{"path": sch})
	brd := c.must("create_board", map[string]any{"path": sch})["board"].(string)

	places := map[string][2]float64{"U1": {1.2, 1.5}, "R1": {0.5, 2.4}, "R2": {0.5, 2.1}, "C1": {0.5, 1.6},
		"C2": {0.5, 1.0}, "R3": {2.0, 2.4}, "R4": {2.0, 1.9}, "LED1": {2.8, 2.4}, "LED2": {2.8, 1.8},
		"IC1": {1.6, 0.6}, "J1": {3.5, 1.2}}
	var moves []any
	for n, p := range places {
		moves = append(moves, map[string]any{"name": n, "x": p[0] * in, "y": p[1] * in})
	}
	c.must("place", map[string]any{"path": brd, "moves": moves})
	if testing.Short() {
		return
	}

	deadline := time.Now().Add(5 * time.Minute)
	var r map[string]any
	for {
		r = c.must("autoroute", map[string]any{"path": brd, "wait_seconds": 5})
		if r["running"] == false {
			break
		}
		if _, isErr := c.call("describe", map[string]any{"path": sch}); !isErr {
			t.Error("describe on the schematic worked while routing")
		}
		if time.Now().After(deadline) {
			c.must("autoroute", map[string]any{"path": brd, "cancel": true})
			t.Fatal("routing took over five minutes")
		}
	}
	t.Logf("routed: applied %v, variants %v", r["applied"], r["variants"])
	drc := c.must("check", map[string]any{"path": brd})
	if drc["airwires"].(float64) != 0 {
		t.Errorf("airwires left: %v", drc["airwires"])
	}
	if drc["consistent"] != true {
		t.Errorf("not consistent: %v", drc["consistency"])
	}
	for _, m := range drc["messages"].([]any) {
		t.Logf("DRC: %v", m)
	}
	c.must("render", map[string]any{"path": brd, "file": c.path("flasher-brd.png")})
	c.must("render", map[string]any{"path": sch, "file": c.path("flasher-sch.png")})
	// BEAGLE_MCP_OUT keeps the images.
	if out := os.Getenv("BEAGLE_MCP_OUT"); out != "" {
		for _, f := range []string{"flasher-brd.png", "flasher-sch.png"} {
			if b, err := os.ReadFile(c.path(f)); err == nil {
				os.WriteFile(filepath.Join(out, f), b, 0o644)
			}
		}
	}
	c.must("save", map[string]any{"path": brd})
	c.must("save", map[string]any{"path": sch})
	c.must("close", map[string]any{"path": sch})
	o := c.must("open", map[string]any{"path": brd})
	if o["linked"] != true {
		t.Errorf("reopened pair not linked: %v", o)
	}
	if s := o["summary"].(map[string]any); s["parts"].(float64) != 11 {
		t.Errorf("reopened board: %v", s)
	}
}

// While the autorouter works on a board, tools on it and on its schematic
// fail; cancel ends it.
func TestBusyWhileRouting(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch := c.path("busy.sch")
	c.must("open", map[string]any{"path": sch, "create": true})
	c.must("add_part", map[string]any{"path": sch, "device": "R@test", "x": 25.4, "y": 25.4})
	c.must("save", map[string]any{"path": sch})
	brd := c.must("create_board", map[string]any{"path": sch})["board"].(string)
	// A job that never starts stands for one that runs (a real one may end
	// before the next call on so small a board). No request is in flight,
	// so the server's state can be touched here.
	d := c.srv.docs[docKey(brd)]
	j, err := d.ed.PrepareAutoroute(nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	d.job = j
	for _, p := range []string{brd, sch} {
		for _, tl := range []string{"run", "describe", "check", "render"} {
			args := map[string]any{"path": p}
			if tl == "run" {
				args["commands"] = "GRID MM;"
			}
			m := c.fails(tl, args)
			if !strings.Contains(m["error"].(string), "autorouter is running") {
				t.Errorf("%s on %s: %v", tl, p, m)
			}
		}
	}
	if r := c.must("autoroute", map[string]any{"path": brd, "cancel": true}); r["cancelled"] != true {
		t.Errorf("cancel: %v", r)
	}
	c.must("describe", map[string]any{"path": brd})
}
