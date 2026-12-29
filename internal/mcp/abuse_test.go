package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

// Malformed and odd arguments give an error (a tool error or -32602),
// never a crash, and the server goes on serving.
func TestAbuse(t *testing.T) {
	c := newTestServer(t)
	c.testLibrary()
	sch, brd := boardPair(t, c, "ab")
	lbr := c.path("test.lbr")
	c.must("open", map[string]any{"path": lbr})
	S, B, L := jsonEsc(sch), jsonEsc(brd), jsonEsc(lbr)
	cases := []struct{ tool, args string }{
		{"open", `{"path": 5}`},
		{"open", `{"path": ""}`},
		{"open", `{"path": "../../../../etc/x.sch", "create": true}`},
		{"open", `{"path": "C:\\Windows\\x.sch", "create": true}`},
		{"open", `{"path": "ü日本.sch", "create": true}`},
		{"open", `{"path": "dir/sub/x.sch", "create": true}`},
		{"save", `{"path": "` + S + `", "as": "x.brd"}`},
		{"save", `{"path": "` + S + `", "as": "../out.sch"}`},
		{"close", `{"path": "nope.sch"}`},
		{"describe", `{"path": "` + S + `", "what": "bogus"}`},
		{"describe", `{"path": "` + S + `", "what": "part"}`},
		{"describe", `{"path": "` + S + `", "what": "net", "name": "*"}`},
		{"describe", `{"path": "` + S + `", "what": "parts", "filter": "[", "limit": -5, "offset": 99999}`},
		{"describe", `{"path": "` + L + `", "what": "parts"}`},
		{"describe", `{"path": "` + L + `", "what": "net", "name": "x"}`},
		{"render", `{"path": "` + B + `", "area": [1, 2, 3]}`},
		{"render", `{"path": "` + B + `", "area": [5, 5, 5, 5]}`},
		{"render", `{"path": "` + B + `", "max_pixels": -1}`},
		{"render", `{"path": "` + B + `", "max_pixels": 99999999}`},
		{"render", `{"path": "` + S + `", "sheet": 9}`},
		{"render", `{"path": "` + L + `"}`},
		{"search_library", `{"query": ""}`},
		{"search_library", `{"query": "[[[", "limit": 100000}`},
		{"search_library", `{"query": "x", "kind": "symbol"}`},
		{"describe_device", `{"device": ""}`},
		{"describe_device", `{"device": "@@@"}`},
		{"run", `{"path": "` + S + `", "commands": ""}`},
		{"run", `{"path": "` + S + `", "commands": "'unterminated"}`},
		{"run", `{"path": "` + S + `", "commands": "MOVE"}`},
		{"run", `{"path": "` + S + `", "commands": "ADD"}`},
		{"run", `{"path": "` + S + `", "commands": "` + strings.Repeat("(1 1) ", 2000) + `"}`},
		{"help", `{"command": "NOSUCH"}`},
		{"add_part", `{"path": "` + S + `", "device": "", "x": 0, "y": 0}`},
		{"add_part", `{"path": "` + S + `", "device": "R@test", "x": "a", "y": 0}`},
		{"add_part", `{"path": "` + S + `", "device": "R@test", "x": 1e300, "y": 0}`},
		{"add_part", `{"path": "` + S + `", "device": "R@test", "x": 0, "y": 0, "name": "U1"}`},
		{"add_part", `{"path": "` + S + `", "device": "R@test", "x": 0, "y": 0, "rotation": 45}`},
		{"add_part", `{"path": "` + S + `", "device": "R@test", "x": 0, "y": 0, "sheet": -3}`},
		{"add_part", `{"path": "` + S + `", "device": "NE555N@test", "x": 0, "y": 200, "gates": [{"gate": "ZZ", "x": 0, "y": 0}]}`},
		{"add_part", `{"path": "` + L + `", "device": "R@test", "x": 0, "y": 0}`},
		{"connect", `{"path": "` + S + `", "net": "", "pins": [{"part": "U1", "pin": "OUT"}]}`},
		{"connect", `{"path": "` + S + `", "net": "N", "pins": []}`},
		{"connect", `{"path": "` + S + `", "net": "N", "pins": [{"part": "U1"}]}`},
		{"connect", `{"path": "` + S + `", "net": "N", "pins": [{"part": "U1", "pin": "OUT", "pad": "3"}]}`},
		{"connect", `{"path": "` + S + `", "net": "N", "pins": [{"part": "ZZ9", "pin": "1"}]}`},
		{"connect", `{"path": "` + S + `", "net": "N", "pins": [{"part": "U1", "pad": "99"}]}`},
		{"connect", `{"path": "` + S + `", "net": "N", "pins": [{"part": "U1", "pin": "OUT", "extra": 1}]}`},
		{"connect", `{"path": "` + B + `", "net": "N", "pins": [{"part": "U1", "pad": "1"}]}`},
		{"create_board", `{"path": "` + B + `"}`},
		{"create_board", `{"path": "` + S + `"}`},
		{"place", `{"path": "` + S + `", "moves": []}`},
		{"place", `{"path": "` + B + `", "moves": [{"name": "nosuch", "x": 0, "y": 0}]}`},
		{"place", `{"path": "` + B + `", "moves": [{"name": "U1", "x": 0, "y": 0, "side": "left"}]}`},
		{"place", `{"path": "` + B + `", "moves": [{"name": "U1", "x": 0, "y": 0, "rotation": 37}]}`},
		{"check", `{"path": "` + L + `"}`},
		{"autoroute", `{"path": "` + S + `"}`},
		{"autoroute", `{"path": "` + B + `", "signals": ["NOSUCH"], "wait_seconds": 5}`},
		{"autoroute", `{"path": "` + B + `", "wait_seconds": -10, "cancel": true}`},
		{"cam", `{"path": "` + S + `"}`},
		{"cam", `{"path": "` + B + `", "job": "nosuch.cam"}`},
		{"design_rules", `{"path": "` + S + `"}`},
		{"design_rules", `{"path": "` + B + `", "set": {"mdWireWire": "a=b"}}`},
		{"design_rules", `{"path": "` + B + `", "set": {"mdWireWire": "banana"}}`},
		{"design_rules", `{"path": "` + B + `", "load": "nosuch.dru"}`},
		{"net_class", `{"path": "` + S + `", "number": 99}`},
		{"net_class", `{"path": "` + S + `", "number": 3, "width": -1}`},
		{"set_outline", `{"path": "` + B + `"}`},
		{"set_outline", `{"path": "` + B + `", "points": [[0, 0], [1]]}`},
		{"set_outline", `{"path": "` + B + `", "width": -5, "height": 5}`},
		{"set_outline", `{"path": "` + S + `", "width": 5, "height": 5}`},
	}
	for _, k := range cases {
		c.id++
		c.send(`{"jsonrpc":"2.0","id":` + itoa(c.id) + `,"method":"tools/call","params":{"name":"` + k.tool + `","arguments":` + k.args + `}}`)
		r := c.read()
		res, _ := r["result"].(map[string]any)
		switch {
		case r["error"] != nil:
			t.Logf("%s %.70s -> protocol error %v", k.tool, k.args, r["error"].(map[string]any)["message"])
		case res["isError"] == true:
			var m map[string]any
			json.Unmarshal([]byte(res["content"].([]any)[0].(map[string]any)["text"].(string)), &m)
			if strings.Contains(m["error"].(string), "internal error") {
				t.Errorf("%s %s: %v", k.tool, k.args, m["error"])
			}
			t.Logf("%s %.70s -> %v", k.tool, k.args, m["error"])
		default:
			t.Logf("%s %.70s -> ok", k.tool, k.args)
		}
		if p := c.request("ping", nil); p["error"] != nil {
			t.Fatalf("after %s: %v", k.tool, p)
		}
	}
	if ck := c.must("check", map[string]any{"path": sch}); ck["consistent"] != true {
		t.Errorf("after the abuse: %v", ck)
	}
}

func jsonEsc(s string) string { b, _ := json.Marshal(s); return string(b[1 : len(b)-1]) }

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }
