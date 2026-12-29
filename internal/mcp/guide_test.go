package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"beagle/internal/editor"
)

func TestGuideTopics(t *testing.T) {
	c := newTestServer(t)
	m := c.must("guide", map[string]any{})
	topics := toStrings(m["topics"])
	want := []string{"overview", "coordinates", "schematic", "board", "routing", "silkscreen", "manufacturing", "libraries", "run", "errors"}
	if strings.Join(topics, " ") != strings.Join(want, " ") {
		t.Errorf("topics %v", topics)
	}
	for _, tp := range topics {
		if x := c.must("guide", map[string]any{"topic": tp}); !strings.HasPrefix(x["text"].(string), "## "+tp) {
			t.Errorf("topic %s: %.60s", tp, x["text"])
		}
	}
	c.fails("guide", map[string]any{"topic": "nosuch"})
	// Every tool the guide names exists, and every tool is in the guide.
	for _, tl := range tools {
		if tl.name != "guide" && !strings.Contains(guideText, "`"+tl.name+"`") {
			t.Errorf("the guide never mentions %s", tl.name)
		}
	}
	// Result fields the guide names.
	args := map[string]bool{"unplaced_gates": true, "min_width": true, "max_width": true, "needs_value": true, "polygon_layers": true}
	for _, tl := range tools {
		for p := range tl.props {
			args[p] = true
		}
	}
	for _, m := range regexp.MustCompile("`([a-z_]+)`").FindAllStringSubmatch(guideText, -1) {
		if strings.Contains(m[1], "_") && toolByName[m[1]] == nil && !args[m[1]] {
			t.Errorf("the guide names a tool that does not exist: %s", m[1])
		}
	}
}

// section returns a guide section's text.
func section(t *testing.T, name string) string {
	_, _, text := guideSections()
	s, ok := text[name]
	if !ok {
		t.Fatalf("no guide section %s", name)
	}
	return s
}

// The library recipe in the guide is the one TestSMDLibraryPart builds.
func TestGuideLibraryRecipe(t *testing.T) {
	s := section(t, "libraries")
	m := regexp.MustCompile("(?s)```\n(.*?)```").FindStringSubmatch(s)
	if m == nil {
		t.Fatal("no code block in the libraries section")
	}
	if strings.TrimSpace(m[1]) != strings.TrimSpace(smdLibrary) {
		t.Errorf("the guide's library recipe differs from the tested one:\n%s", m[1])
	}
}

// Every recipe of the guide's run section runs, on a routed design.
func TestGuideRunRecipes(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch := c.path("g.sch")
	c.must("open", map[string]any{"path": sch, "create": true})
	for _, p := range [][]any{{"NE555N@test", 50.8, 50.8, "U1"}, {"R@test", 20.32, 76.2, "R1"}, {"R@test", 20.32, 25.4, "R2"},
		{"R@test", 20.32, 101.6, "R5"}, {"HDR6P@test", 101.6, 50.8, "J1"}} {
		c.must("add_part", map[string]any{"path": sch, "device": p[0], "x": p[1], "y": p[2], "name": p[3]})
	}
	pin := func(part, pin string) any { return map[string]any{"part": part, "pin": pin} }
	for net, pins := range map[string][]any{
		"CLK": {pin("U1", "OUT"), pin("R1", "1"), pin("J1", "3")},
		"GND": {pin("U1", "GND"), pin("R2", "2"), pin("R5", "2"), pin("J1", "2")},
		"VCC": {pin("U1", "VCC"), pin("R1", "2"), pin("R2", "1"), pin("J1", "1")},
	} {
		c.must("connect", map[string]any{"path": sch, "net": net, "pins": pins})
	}
	// The JSON examples of the board section, through their tools.
	board := section(t, "board")
	examples := regexp.MustCompile("`(\\{[^`]*\\})`").FindAllStringSubmatch(strings.ReplaceAll(board, "\n  ", " "), -1)
	if len(examples) < 3 {
		t.Fatalf("%d JSON examples in the board section", len(examples))
	}
	scratch := c.path("rules.brd")
	c.must("open", map[string]any{"path": scratch, "create": true})
	for _, ex := range examples {
		var v map[string]any
		if err := json.Unmarshal([]byte(ex[1]), &v); err != nil {
			t.Errorf("not JSON: %s: %v", ex[1], err)
			continue
		}
		if _, ok := v["number"]; ok {
			v["path"] = sch
			c.must("net_class", v)
			continue
		}
		c.must("design_rules", map[string]any{"path": scratch, "set": v})
	}
	c.must("save", map[string]any{"path": sch})
	brd := c.must("create_board", map[string]any{"path": sch})["board"].(string)
	c.must("set_outline", map[string]any{"path": brd, "width": 60, "height": 40})
	c.must("place", map[string]any{"path": brd, "moves": []any{
		map[string]any{"name": "U1", "x": 20, "y": 20}, map[string]any{"name": "R1", "x": 40, "y": 30},
		map[string]any{"name": "R2", "x": 40, "y": 20}, map[string]any{"name": "R5", "x": 40, "y": 10},
		map[string]any{"name": "J1", "x": 54, "y": 20}}})
	if r := c.must("autoroute", map[string]any{"path": brd, "wait_seconds": 50}); r["airwires"].(float64) != 0 {
		t.Fatalf("routing: %v", r)
	}
	// The recipes: the code spans ending in ';' of the list.
	run := section(t, "run")
	run, _, _ = strings.Cut(run, "\nCommands that open")
	run = strings.ReplaceAll(run, "\n  ", " ")
	var n int
	for _, m := range regexp.MustCompile("`([^`]*;)`").FindAllStringSubmatch(run, -1) {
		cmd := m[1]
		n++
		r, isErr := c.call("run", map[string]any{"path": brd, "commands": cmd})
		if isErr {
			r2, isErr2 := c.call("run", map[string]any{"path": sch, "commands": cmd})
			if isErr2 {
				t.Errorf("recipe %q fails: board: %v; schematic: %v", cmd, r["error"], r2["error"])
				continue
			}
		}
		t.Logf("ok: %s", cmd)
	}
	if n < 15 {
		t.Errorf("only %d recipes found", n)
	}
	// After all of them the design still holds together.
	if ck := c.must("check", map[string]any{"path": brd}); ck["consistent"] != true {
		t.Errorf("after the recipes: %v", ck)
	}
}

// The guide's recipes for redoing library objects.
func TestGuideLibraryRedo(t *testing.T) {
	c := newTestServer(t)
	lbr := c.path("redo.lbr")
	c.must("open", map[string]any{"path": lbr, "create": true})
	c.must("run", map[string]any{"path": lbr, "commands": smdLibrary})
	c.must("run", map[string]any{"path": lbr, "commands": "EDIT LDO.sym; GROUP ALL; DELETE (>0 0);"})
	e := c.srv.docs[docKey(lbr)].ed
	for _, s := range e.File.Drawing.Library.Symbols.Symbols {
		if s.Name == "LDO" && len(s.Items) != 0 {
			t.Errorf("LDO.sym still has %d items", len(s.Items))
		}
	}
	c.must("run", map[string]any{"path": lbr, "commands": "EDIT X.sym; LAYER 94; WIRE 0.254 (0 0) (5 0);"})
	c.must("run", map[string]any{"path": lbr, "commands": "REMOVE X.sym;"})
	if s := c.must("describe", map[string]any{"path": lbr, "what": "library", "filter": "x"}); s["total"].(float64) != 0 {
		t.Errorf("X.sym not removed: %v", s)
	}
	run := section(t, "libraries")
	for _, want := range []string{"GROUP ALL; DELETE (>0 0);", "REMOVE NAME.sym;", "CHANGE SIZE 1mm;"} {
		if !strings.Contains(run, want) {
			t.Errorf("the guide lost %q", want)
		}
	}
}

// Every example in the help runs, in a fresh drawing of the kind it names
// (see the fixture described in internal/editor/helpdetail.go).
func TestHelpExamples(t *testing.T) {
	// Examples that write a file by a bare name write it into a temporary
	// folder, not the package's.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(wd) })
	c := newTestServer(t)
	c.testLibrary()
	n := 0
	fixture := func(where string) string {
		n++
		name := fmt.Sprintf("h%d", n)
		switch where {
		case "sch", "brd":
			sch, brd := boardPair(t, c, name)
			c.must("place", map[string]any{"path": brd, "moves": []any{
				map[string]any{"name": "U1", "x": 30, "y": 40}, map[string]any{"name": "R1", "x": 60, "y": 50},
				map[string]any{"name": "R2", "x": 60, "y": 30}}})
			if where == "sch" {
				return sch
			}
			return brd
		case "lbr":
			p := c.path(name + ".lbr")
			c.must("open", map[string]any{"path": p, "create": true})
			return p
		case "solo":
			p := c.path(name + ".brd")
			c.must("open", map[string]any{"path": p, "create": true})
			return p
		}
		t.Fatalf("unknown example drawing %q", where)
		return ""
	}
	count, checked := 0, 0
	for cmd, exs := range editor.HelpExamples() {
		if len(exs) == 0 {
			t.Errorf("%s: no examples", cmd)
		}
		for _, x := range exs {
			count++
			p := fixture(x.Where)
			if r, isErr := c.call("run", map[string]any{"path": p, "commands": x.Cmd}); isErr {
				t.Errorf("HELP %s example %q (%s) fails: %v", cmd, x.Cmd, x.Where, r["error"])
				continue
			}
			if check, ok := helpChecks[x.Cmd]; ok {
				if why := check(c, p); why != "" {
					t.Errorf("HELP %s example %q does not do what it says (%s): %s", cmd, x.Cmd, x.Note, why)
				}
				checked++
			}
			// The drawings still agree afterwards.
			if x.Where == "sch" || x.Where == "brd" {
				if ck := c.must("check", map[string]any{"path": p}); ck["consistent"] != true {
					t.Errorf("HELP %s example %q leaves schematic and board apart: %v", cmd, x.Cmd, ck["consistency"])
				}
			}
			for len(c.srv.docs) > 0 {
				d := c.must("drawings", map[string]any{})["drawings"].([]any)
				c.must("close", map[string]any{"path": d[0].(map[string]any)["path"], "discard": true})
			}
		}
	}
	if count < 60 || checked != len(helpChecks) {
		t.Errorf("%d examples, %d of %d checks run", count, checked, len(helpChecks))
	}
	// Every command with an example names it in its help, with the notation.
	if h := editor.Help("MOVE"); !strings.Contains(h, "Examples:") || !strings.Contains(h, "Reading the syntax") {
		t.Errorf("HELP MOVE: %s", h)
	}
}
