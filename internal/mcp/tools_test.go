package mcp

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"math"
	"os"
	"strings"
	"testing"

	"beagle/internal/editor"
)

func TestOpen(t *testing.T) {
	c := newTestServer(t)
	m := c.fails("open", map[string]any{"path": c.path("a.sch")})
	if !strings.Contains(m["hint"].(string), "create") {
		t.Errorf("hint: %v", m)
	}
	m = c.must("open", map[string]any{"path": c.path("a.sch"), "create": true})
	if m["summary"].(map[string]any)["kind"] != "schematic" {
		t.Errorf("summary: %v", m)
	}
	c.must("open", map[string]any{"path": "a.sch"}) // relative to the root, already open
	outside := t.TempDir()
	m = c.fails("open", map[string]any{"path": outside + "/b.sch", "create": true})
	if !strings.Contains(m["error"].(string), "outside") {
		t.Errorf("outside: %v", m)
	}
	c.fails("open", map[string]any{"path": c.path("a.txt"), "create": true})
	c.fails("describe", map[string]any{"path": c.path("other.sch")})
}

func TestRunAndUndo(t *testing.T) {
	c := newTestServer(t)
	p := c.path("r.brd")
	c.must("open", map[string]any{"path": p, "create": true})
	c.must("run", map[string]any{"path": p, "commands": "GRID MM; LAYER 1; WIRE 0.5 (0 0) (10 0)"})
	m := c.fails("run", map[string]any{"path": p, "commands": "WIRE 0.5 (0 5) (10 5); FROBNICATE 3;"})
	if !strings.Contains(m["hint"].(string), "UNDO") {
		t.Errorf("hint: %v", m)
	}
	c.must("run", map[string]any{"path": p, "commands": "UNDO;"})
	h := c.must("help", map[string]any{"command": "WIRE"})
	if !strings.Contains(h["help"].(string), "WIRE") {
		t.Errorf("help: %v", h)
	}
}

func TestCloseUnsaved(t *testing.T) {
	c := newTestServer(t)
	p := c.path("c.brd")
	c.must("open", map[string]any{"path": p, "create": true})
	c.must("run", map[string]any{"path": p, "commands": "LAYER 1; WIRE 0.5 (0 0) (1 0);"})
	c.fails("close", map[string]any{"path": p})
	c.must("close", map[string]any{"path": p, "discard": true})
	c.fails("describe", map[string]any{"path": p})
}

func TestLibrarySearch(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	m := c.must("search_library", map[string]any{"query": "ne555"})
	hits := m["hits"].([]any)
	if len(hits) == 0 || hits[0].(map[string]any)["add"] != "NE555N@test" {
		t.Fatalf("by name: %v", m)
	}
	m = c.must("search_library", map[string]any{"query": "timer"})
	if len(m["hits"].([]any)) != 1 {
		t.Errorf("by description: %v", m)
	}
	m = c.must("search_library", map[string]any{"query": "DIL*", "kind": "package"})
	if len(m["hits"].([]any)) != 1 {
		t.Errorf("packages: %v", m)
	}
	d := c.must("describe_device", map[string]any{"device": "NE555N@test"})
	pins := d["pins"].([]any)
	if len(pins) != 8 {
		t.Fatalf("pins: %v", d)
	}
	pads := map[string]bool{}
	for _, p := range pins {
		for _, x := range p.(map[string]any)["pads"].([]any) {
			pads[x.(string)] = true
		}
	}
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7", "8"} {
		if !pads[n] {
			t.Errorf("pad %s not connected: %v", n, d)
		}
	}
	if d["prefix"] != "U" || d["package"] != "DIL8" {
		t.Errorf("device: %v", d)
	}
	if ps := d["package_size"].([]any); ps[0].(float64) < 10 || ps[0].(float64) > 11 {
		t.Errorf("DIL8 size: %v", ps) // pads from -0.15 to 0.15 inch, 1.5 x 0.8128 drill across
	}
	// Synonyms, and partial hits with a hint when nothing matches every word.
	if m := c.must("search_library", map[string]any{"query": "header"}); m["total"].(float64) != 0 {
		t.Logf("header: %v", m) // the test library's header has no PINHD name
	}
	m = c.must("search_library", map[string]any{"query": "timer banana"})
	if m["partial"] != true || len(m["hits"].([]any)) != 1 || !strings.Contains(m["hint"].(string), "one or two words") {
		t.Errorf("partial: %v", m)
	}
	m = c.must("search_library", map[string]any{"query": "nothinglikethis"})
	if m["total"].(float64) != 0 || m["hint"] == nil {
		t.Errorf("no hits: %v", m)
	}
	m = c.must("search_library", map[string]any{"query": "ceramic"})
	if m["total"].(float64) != 1 {
		t.Errorf("ceramic finds the capacitor: %v", m)
	}
	if r := c.must("describe_device", map[string]any{"device": "R@test"}); r["value"] != "on" {
		t.Errorf("R's value: %v", r)
	}
	c.fails("describe_device", map[string]any{"device": "NE556N@test"})
}

// pinOf finds a pin in add_part's or describe's pins.
func pinOf(t *testing.T, part map[string]any, gate, pin string) map[string]any {
	t.Helper()
	for _, x := range part["pins"].([]any) {
		p := x.(map[string]any)
		if p["pin"] == pin && (gate == "" || p["gate"] == gate) {
			return p
		}
	}
	t.Fatalf("no pin %s %s in %v", gate, pin, part)
	return nil
}

func TestAddAndConnect(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("s.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	u := c.must("add_part", map[string]any{"path": p, "device": "NE555N@test", "x": 50.8, "y": 50.8})
	if u["name"] != "U1" {
		t.Errorf("name %v", u["name"])
	}
	trig := pinOf(t, u, "", "TRIG")
	if math.Abs(trig["x"].(float64)-(50.8-15.24)) > 1e-6 || math.Abs(trig["y"].(float64)-(50.8+5.08)) > 1e-6 {
		t.Errorf("TRIG at %v", trig)
	}
	if w := c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 101.6, "y": 101.6, "name": "RV"})["warnings"]; !strings.Contains(strings.Join(toStrings(w), " "), "no value") {
		t.Errorf("no value warning: %v", w)
	}
	r := c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 20.32, "y": 76.2, "name": "RT", "value": "10k"})
	if r["value"] != "10k" {
		t.Errorf("value: %v", r)
	}
	d := c.must("describe", map[string]any{"path": p, "what": "part", "name": "RT"})
	if d["value"] != "10k" || len(d["pins"].([]any)) != 2 {
		t.Errorf("describe part: %v", d)
	}
	ic := c.must("add_part", map[string]any{"path": p, "device": "INV2N@test", "x": 50.8, "y": 15.24})
	if ug := ic["unplaced_gates"].([]any); len(ug) != 2 {
		t.Errorf("unplaced gates: %v", ic)
	}
	// A pin on an unplaced gate, and an ambiguous one.
	m := c.fails("connect", map[string]any{"path": p, "net": "X", "pins": []any{map[string]any{"part": "IC1", "pin": "VCC"}}})
	if !strings.Contains(m["hint"].(string), "place the gate") {
		t.Errorf("unplaced: %v", m)
	}
	c.must("run", map[string]any{"path": p, "commands": "INVOKE 'IC1' 'B' (76.2 15.24);"})
	c.fails("connect", map[string]any{"path": p, "net": "X", "pins": []any{map[string]any{"part": "IC1", "pin": "I"}}})

	// By pin, by pad, with a gate.
	cn := c.must("connect", map[string]any{"path": p, "net": "TH", "pins": []any{
		map[string]any{"part": "U1", "pin": "TRIG"},
		map[string]any{"part": "U1", "pad": "6"}, // THRES
		map[string]any{"part": "RT", "pin": "2"},
		map[string]any{"part": "IC1", "gate": "B", "pin": "I"},
	}})
	if len(cn["connected"].([]any)) != 4 {
		t.Errorf("connect: %v", cn)
	}
	n := c.must("describe", map[string]any{"path": p, "what": "net", "name": "TH"})
	got := map[string]bool{}
	for _, x := range n["pins"].([]any) {
		q := x.(map[string]any)
		got[q["part"].(string)+"."+q["gate"].(string)+"."+q["pin"].(string)] = true
	}
	for _, w := range []string{"U1.G$1.TRIG", "U1.G$1.THRES", "RT.G$1.2", "IC1.B.I"} {
		if !got[w] {
			t.Errorf("%s not on TH: %v", w, n)
		}
	}
	if len(got) != 4 {
		t.Errorf("TH has %v", got)
	}
	// Again: already; on another net: an error that changes nothing.
	cn = c.must("connect", map[string]any{"path": p, "net": "TH", "pins": []any{map[string]any{"part": "U1", "pin": "TRIG"}}})
	if len(cn["already"].([]any)) != 1 {
		t.Errorf("already: %v", cn)
	}
	c.fails("connect", map[string]any{"path": p, "net": "OTHER", "pins": []any{
		map[string]any{"part": "U1", "pin": "OUT"},
		map[string]any{"part": "U1", "pin": "TRIG"},
	}})
	if _, isErr := c.call("describe", map[string]any{"path": p, "what": "net", "name": "OTHER"}); !isErr {
		t.Error("a failed connect drew a net")
	}
}

// The stub of a pin on each side of a symbol, at each orientation, points
// away from the symbol.
func TestPinStub(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("st.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	i := 0
	for _, mirror := range []bool{false, true} {
		for _, rot := range []float64{0, 90, 180, 270} {
			i++
			x, y := 50.8*float64(i), 50.8
			name := "U" + string(rune('A'+i))
			c.must("add_part", map[string]any{"path": p, "device": "NE555N@test", "x": x, "y": y, "rotation": rot, "mirror": mirror, "name": name})
			e := c.srv.docs[docKey(p)].ed
			for _, pin := range []string{"TRIG", "OUT", "VCC", "GND"} {
				at, dir, _, ok := e.PinStub(name, "", pin)
				if !ok {
					t.Fatalf("%s %s: no stub", name, pin)
				}
				if math.Abs(math.Hypot(dir.X, dir.Y)-1) > 1e-6 {
					t.Errorf("%s %s: direction %v", name, pin, dir)
				}
				// The symbol is drawn around the part's origin: the stub
				// points away from it, along one axis.
				if (at.X-x)*dir.X+(at.Y-y)*dir.Y <= 0 || (dir.X != 0 && dir.Y != 0) {
					t.Errorf("%s R%g mirror %v %s: stub goes inward (%v + %v)", name, rot, mirror, pin, at, dir)
				}
			}
		}
	}
}

func TestRender(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	p := c.path("img.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	c.must("add_part", map[string]any{"path": p, "device": "NE555N@test", "x": 50.8, "y": 50.8})
	r := c.request("tools/call", map[string]any{"name": "render", "arguments": map[string]any{"path": p, "max_pixels": 600}})
	content := r["result"].(map[string]any)["content"].([]any)
	if len(content) != 2 {
		t.Fatalf("content: %d items", len(content))
	}
	img := content[1].(map[string]any)
	if img["mimeType"] != "image/png" {
		t.Fatalf("image: %v", img["mimeType"])
	}
	b, _ := base64.StdEncoding.DecodeString(img["data"].(string))
	im, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if s := max(im.Bounds().Dx(), im.Bounds().Dy()); s < 599 || s > 601 {
		t.Errorf("longer side %d, want 600", s)
	}
}

// A schematic and its board: board creation, placement, saving and reading
// back.
func TestBoardFlow(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch := c.path("b.sch")
	c.must("open", map[string]any{"path": sch, "create": true})
	c.must("add_part", map[string]any{"path": sch, "device": "NE555N@test", "x": 50.8, "y": 50.8})
	c.must("add_part", map[string]any{"path": sch, "device": "R@test", "x": 20.32, "y": 76.2, "value": "1k"})
	c.must("connect", map[string]any{"path": sch, "net": "OUTN", "pins": []any{
		map[string]any{"part": "U1", "pin": "OUT"}, map[string]any{"part": "R1", "pin": "1"}}})
	c.fails("create_board", map[string]any{"path": sch}) // not saved yet
	c.must("save", map[string]any{"path": sch})
	b := c.must("create_board", map[string]any{"path": sch})
	brd := b["board"].(string)
	if !strings.HasSuffix(strings.ToLower(brd), "b.brd") {
		t.Fatalf("board %v", brd)
	}
	el := c.must("describe", map[string]any{"path": brd, "what": "parts"})
	if el["total"].(float64) != 2 {
		t.Fatalf("elements: %v", el)
	}
	c.fails("add_part", map[string]any{"path": brd, "device": "DIL8@test", "x": 0, "y": 0})
	pl := c.must("place", map[string]any{"path": brd, "moves": []any{
		map[string]any{"name": "U1", "x": 30, "y": 40, "rotation": 90},
		map[string]any{"name": "R1", "x": 60, "y": 40, "side": "bottom"},
	}})
	if pl["airwires"].(float64) < 1 {
		t.Errorf("airwires: %v", pl)
	}
	u := c.must("describe", map[string]any{"path": brd, "what": "part", "name": "U1"})
	if u["x"].(float64) != 30 || u["y"].(float64) != 40 || u["rotation"].(float64) != 90 || u["side"] != "top" {
		t.Errorf("U1 placed: %v", u)
	}
	// The DIL8's silkscreen is 10.16 mm long; turned 90 degrees it runs
	// along y.
	if b := u["bounds"].([]any); b[0].(float64) > 30 || b[2].(float64) < 30 || b[3].(float64)-b[1].(float64) < 10.1 || b[2].(float64)-b[0].(float64) > 10 {
		t.Errorf("U1 bounds (DIL8 turned 90): %v", b)
	}
	r := c.must("describe", map[string]any{"path": brd, "what": "part", "name": "R1"})
	if r["x"].(float64) != 60 || r["side"] != "bottom" {
		t.Errorf("R1 placed: %v", r)
	}
	ck := c.must("check", map[string]any{"path": brd})
	if ck["consistent"] != true || ck["airwires"].(float64) < 1 {
		t.Errorf("check: %v", ck)
	}
	c.must("save", map[string]any{"path": brd})
	c.must("save", map[string]any{"path": sch})
	// check is read-only: a saved board stays saved.
	c.must("check", map[string]any{"path": brd})
	if s := c.must("describe", map[string]any{"path": brd}); s["dirty"] != false {
		t.Errorf("check left the board changed: %v", s)
	}
	c.must("close", map[string]any{"path": sch})
	e, err := editor.OpenProject(sch)
	if err != nil {
		t.Fatal(err)
	}
	if e.Pair == nil {
		t.Fatalf("not linked after reopening: %v", editor.Consistency(e, e.Unlinked))
	}
	if n, ok := e.Net("OUTN"); !ok || len(n.Pins) != 2 {
		t.Errorf("OUTN after reopening: %v", n)
	}
	if _, err := os.Stat(c.path("b.brd")); err != nil {
		t.Error(err)
	}
}

func TestDescribeLists(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	lbr := c.path("test.lbr")
	c.must("open", map[string]any{"path": lbr})
	m := c.must("describe", map[string]any{"path": lbr, "what": "library", "filter": "ne*"})
	if m["total"].(float64) != 2 { // the NE555 symbol and device set
		t.Errorf("library filtered: %v", m)
	}
	s := c.must("describe", map[string]any{"path": lbr})
	if s["devicesets"].(float64) != 7 || s["packages"].(float64) != 4 {
		t.Errorf("library summary: %v", s)
	}
	p := c.path("d.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	for i := 0; i < 5; i++ {
		c.must("add_part", map[string]any{"path": p, "device": "R@test", "x": 25.4 * float64(i+1), "y": 25.4})
	}
	m = c.must("describe", map[string]any{"path": p, "what": "parts", "offset": 1, "limit": 2})
	items := m["items"].([]any)
	if m["total"].(float64) != 5 || len(items) != 2 || items[0].(map[string]any)["name"] != "R2" {
		t.Errorf("paged: %v", m)
	}
	e := c.fails("describe", map[string]any{"path": p, "what": "part", "name": "R"})
	if !strings.Contains(e["hint"].(string), "R1") {
		t.Errorf("hint: %v", e)
	}
	if l := c.must("describe", map[string]any{"path": p, "what": "layers", "filter": "nets"}); l["total"].(float64) != 1 {
		t.Errorf("layers: %v", l)
	}
}
