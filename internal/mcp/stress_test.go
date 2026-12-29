package mcp

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestStress drives a linked schematic and board with random operations
// and checks after each that the server answered properly and the two
// drawings still agree. BEAGLE_MCP_STRESS=n runs n steps per seed (default
// 120; with -short 30); BEAGLE_MCP_SEED picks one seed.
func TestStress(t *testing.T) {
	steps := 120
	if testing.Short() {
		steps = 30
	}
	if n, err := strconv.Atoi(os.Getenv("BEAGLE_MCP_STRESS")); err == nil && n > 0 {
		steps = n
	}
	seeds := []int64{1, 2, 3, 4}
	if n, err := strconv.ParseInt(os.Getenv("BEAGLE_MCP_SEED"), 10, 64); err == nil {
		seeds = []int64{n}
	}
	for _, seed := range seeds {
		t.Run(fmt.Sprint("seed", seed), func(t *testing.T) { stress(t, seed, steps) })
	}
}

func stress(t *testing.T, seed int64, steps int) {
	rng := rand.New(rand.NewSource(seed))
	c := newTestServer(t)
	c.testLibrary()
	sch, brd := boardPair(t, c, "st")
	devices := []string{"R@test", "C@test", "NE555N@test", "LED3MM@test", "HDR6P@test", "INV2N@test", "HDRIN@test"}
	nets := []string{"GND", "VCC", "A", "B", "CLK", "D0", "+5V", "N1"}
	var log []string
	okN, errN := map[string]int{}, map[string]int{}
	// do calls a tool; tool errors are fine (random arguments often make
	// no sense), internal errors and protocol errors are not.
	do := func(tool string, args map[string]any) (map[string]any, bool) {
		log = append(log, fmt.Sprintf("%s %v", tool, args))
		r := c.request("tools/call", map[string]any{"name": tool, "arguments": args})
		if e, bad := r["error"]; bad {
			t.Fatalf("seed %d: protocol error %v\nlast calls:\n%s", seed, e, tail(log))
		}
		m, isErr := decodeResult(t, r)
		if isErr && strings.Contains(fmt.Sprint(m["error"]), "internal error") {
			t.Fatalf("seed %d: %v\nlast calls:\n%s", seed, m["error"], tail(log))
		}
		if isErr {
			errN[tool]++
		} else {
			okN[tool]++
		}
		return m, isErr
	}
	parts := func() []map[string]any {
		m, _ := do("describe", map[string]any{"path": sch, "what": "parts", "limit": 1000})
		var out []map[string]any
		for _, x := range m["items"].([]any) {
			out = append(out, x.(map[string]any))
		}
		return out
	}
	pick := func(xs []map[string]any) map[string]any { return xs[rng.Intn(len(xs))] }
	grid := func(lo, hi int) float64 { return float64(lo+rng.Intn(hi-lo)) * 2.54 }
	routing := false
	for i := 0; i < steps; i++ {
		ps := parts()
		switch op := rng.Intn(100); {
		case op < 18:
			a := map[string]any{"path": sch, "device": devices[rng.Intn(len(devices))], "x": grid(2, 90), "y": grid(2, 60),
				"rotation": float64(rng.Intn(4) * 90), "mirror": rng.Intn(6) == 0}
			if rng.Intn(2) == 0 {
				a["value"] = "v" + fmt.Sprint(i)
			}
			do("add_part", a)
		case op < 40 && len(ps) > 0:
			p, _ := do("describe", map[string]any{"path": sch, "what": "part", "name": pick(ps)["name"]})
			if pins, _ := p["pins"].([]any); len(pins) > 0 {
				pin := pins[rng.Intn(len(pins))].(map[string]any)
				do("connect", map[string]any{"path": sch, "net": nets[rng.Intn(len(nets))],
					"pins": []any{map[string]any{"part": p["name"], "gate": pin["gate"], "pin": pin["pin"]}}, "label": rng.Intn(4) != 0})
			}
		case op < 48 && len(ps) > 0:
			p, _ := do("describe", map[string]any{"path": sch, "what": "part", "name": pick(ps)["name"]})
			if pins, _ := p["pins"].([]any); len(pins) > 0 {
				pin := pins[rng.Intn(len(pins))].(map[string]any)
				do("disconnect", map[string]any{"path": sch, "pins": []any{map[string]any{"part": p["name"], "gate": pin["gate"], "pin": pin["pin"]}}})
			}
		case op < 52:
			do("rename_net", map[string]any{"path": sch, "net": nets[rng.Intn(len(nets))], "name": nets[rng.Intn(len(nets))]})
		case op < 57 && len(ps) > 1:
			do("run", map[string]any{"path": sch, "commands": "DELETE '" + pick(ps)["name"].(string) + "';"})
		case op < 61 && len(ps) > 0:
			do("run", map[string]any{"path": sch, "commands": fmt.Sprintf("NAME '%s' 'X%d';", pick(ps)["name"], i)})
		case op < 65 && len(ps) > 0:
			do("run", map[string]any{"path": sch, "commands": fmt.Sprintf("MOVE '%s' (%gmm %gmm);", pick(ps)["name"], grid(2, 90), grid(2, 60))})
		case op < 78 && len(ps) > 0:
			m := map[string]any{"name": pick(ps)["name"], "x": float64(rng.Intn(80)), "y": float64(rng.Intn(60))}
			if rng.Intn(2) == 0 {
				m["rotation"] = float64(rng.Intn(8) * 45)
			}
			if rng.Intn(4) == 0 {
				m["side"] = []string{"top", "bottom"}[rng.Intn(2)]
			}
			do("place", map[string]any{"path": brd, "moves": []any{m}})
		case op < 84:
			p := []string{sch, brd}[rng.Intn(2)]
			do("run", map[string]any{"path": p, "commands": strings.Repeat("UNDO;", 1+rng.Intn(3))})
			if rng.Intn(2) == 0 {
				do("run", map[string]any{"path": p, "commands": "REDO;"})
			}
		case op < 87:
			do("net_class", map[string]any{"path": sch, "number": 1 + rng.Intn(3), "width": 0.3 + 0.1*float64(rng.Intn(4)),
				"nets": []any{nets[rng.Intn(len(nets))]}})
		case op < 89:
			do("set_outline", map[string]any{"path": brd, "width": float64(60 + rng.Intn(40)), "height": float64(40 + rng.Intn(40))})
		case op < 92:
			r, isErr := do("autoroute", map[string]any{"path": brd, "wait_seconds": 20})
			routing = !isErr && r["running"] == true
			for routing {
				r, _ = do("autoroute", map[string]any{"path": brd, "wait_seconds": 20})
				routing = r["running"] == true
			}
		case op < 94:
			do("run", map[string]any{"path": brd, "commands": "RIPUP;"})
		case op < 96:
			do("save", map[string]any{"path": []string{sch, brd}[rng.Intn(2)]})
		case op < 98:
			do("render", map[string]any{"path": []string{sch, brd}[rng.Intn(2)], "max_pixels": 200})
		default:
			do("check", map[string]any{"path": brd})
		}
		// The two drawings agree after every step.
		ck, isErr := do("check", map[string]any{"path": sch})
		if isErr || ck["consistent"] != true {
			t.Fatalf("seed %d step %d: schematic and board disagree: %v %v\nlast calls:\n%s", seed, i, ck["consistency"], ck["error"], tail(log))
		}
		do("describe", map[string]any{"path": sch})
		if d, _ := do("drawings", map[string]any{}); len(d["drawings"].([]any)) != 2 {
			t.Fatalf("seed %d step %d: %v drawings open\n%s", seed, i, d["drawings"], tail(log))
		}
	}
	var sum []string
	for _, tl := range tools {
		if okN[tl.name]+errN[tl.name] > 0 {
			sum = append(sum, fmt.Sprintf("%s %d/%d", tl.name, okN[tl.name], okN[tl.name]+errN[tl.name]))
		}
	}
	t.Logf("seed %d, calls that succeeded: %s", seed, strings.Join(sum, ", "))
	// Saved and read back, the pair is what it was.
	before, _ := do("describe", map[string]any{"path": sch})
	bb, _ := do("describe", map[string]any{"path": brd})
	c.must("save", map[string]any{"path": sch})
	c.must("close", map[string]any{"path": sch})
	o := c.must("open", map[string]any{"path": sch})
	if o["linked"] != true {
		t.Fatalf("seed %d: not linked after reopening: %v\nlast calls:\n%s", seed, o["consistency"], tail(log))
	}
	after := o["summary"].(map[string]any)
	ab := c.must("describe", map[string]any{"path": brd})
	for _, k := range []string{"parts", "nets", "sheets"} {
		if before[k] != after[k] {
			t.Errorf("seed %d: schematic %s %v before saving, %v after", seed, k, before[k], after[k])
		}
	}
	for _, k := range []string{"parts", "nets", "airwires"} {
		if bb[k] != ab[k] {
			t.Errorf("seed %d: board %s %v before saving, %v after", seed, k, bb[k], ab[k])
		}
	}
}

func tail(log []string) string {
	if len(log) > 25 {
		log = log[len(log)-25:]
	}
	return "  " + strings.Join(log, "\n  ")
}
