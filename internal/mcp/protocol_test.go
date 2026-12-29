package mcp

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	"beagle/internal/command"
	"beagle/internal/editor"
)

func TestInitialize(t *testing.T) {
	c := newTestServer(t)
	r := c.request("initialize", map[string]any{"protocolVersion": "2025-03-26"})
	res := r["result"].(map[string]any)
	if res["protocolVersion"] != "2025-03-26" {
		t.Errorf("known version not echoed: %v", res["protocolVersion"])
	}
	if !strings.Contains(res["instructions"].(string), "save") || len(res["instructions"].(string)) > 1500 {
		t.Errorf("instructions: %d characters", len(res["instructions"].(string)))
	}
	r = c.request("initialize", map[string]any{"protocolVersion": "1999-01-01"})
	if v := r["result"].(map[string]any)["protocolVersion"]; v != defaultVersion {
		t.Errorf("unknown version answered %v", v)
	}
}

func TestNotificationGetsNoReply(t *testing.T) {
	c := newTestServer(t)
	c.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	c.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":3}}`)
	r := c.request("ping", nil) // checks the first reply read is the ping's
	if _, ok := r["result"]; !ok {
		t.Fatalf("ping: %v", r)
	}
}

func code(r map[string]any) int {
	e, ok := r["error"].(map[string]any)
	if !ok {
		return 0
	}
	return int(e["code"].(float64))
}

func TestProtocolErrors(t *testing.T) {
	c := newTestServer(t)
	if r := c.request("no/such", nil); code(r) != codeNoMethod {
		t.Errorf("unknown method: %v", r)
	}
	c.send(`{not json`)
	if r := c.read(); code(r) != codeParse || r["id"] != nil {
		t.Errorf("garbage: %v", r)
	}
	c.send(`[{"jsonrpc":"2.0","id":9,"method":"ping"}]`)
	if r := c.read(); code(r) != codeInvalidRequest {
		t.Errorf("batch: %v", r)
	}
	if r := c.request("ping", nil); code(r) != 0 {
		t.Errorf("the server stopped serving: %v", r)
	}
	if r := c.request("tools/call", map[string]any{"name": "nosuch", "arguments": map[string]any{}}); code(r) != codeInvalidParams {
		t.Errorf("unknown tool: %v", r)
	}
	r := c.request("tools/call", map[string]any{"name": "open", "arguments": map[string]any{"path": "x.sch", "creat": true}})
	if code(r) != codeInvalidParams || !strings.Contains(r["error"].(map[string]any)["message"].(string), "creat") {
		t.Errorf("unknown argument: %v", r)
	}
	r = c.request("tools/call", map[string]any{"name": "open", "arguments": map[string]any{}})
	if code(r) != codeInvalidParams || !strings.Contains(r["error"].(map[string]any)["message"].(string), "path") {
		t.Errorf("missing argument: %v", r)
	}
}

func TestLargeRequest(t *testing.T) {
	c := newTestServer(t)
	p := c.path("big.sch")
	c.must("open", map[string]any{"path": p, "create": true})
	// 200 KB of commands on one line (bufio.Scanner would stop at 64 KB).
	cmds := strings.Repeat("GRID MM 1; ", 200*1024/11)
	r := c.must("run", map[string]any{"path": p, "commands": cmds})
	if r["unit"] != "mm" {
		t.Errorf("unit %v", r["unit"])
	}
}

// A tool that panics gives an error result; the server goes on.
func TestPanicIsAResult(t *testing.T) {
	type noArgs struct{}
	register(def("panics", "", "", true, map[string]any{}, nil, func(s *Server, a *noArgs) (any, error) { panic("boom") }))
	defer func() {
		tools = tools[:len(tools)-1]
		delete(toolByName, "panics")
	}()
	c := newTestServer(t)
	m, isErr := c.call("panics", map[string]any{})
	if !isErr || !strings.Contains(m["error"].(string), "boom") {
		t.Errorf("panic: %v", m)
	}
	if r := c.request("ping", nil); code(r) != 0 {
		t.Errorf("after a panic: %v", r)
	}
}

// Every tool's schema and argument struct name the same arguments.
func TestSchemasMatchArguments(t *testing.T) {
	c := newTestServer(t)
	r := c.request("tools/list", nil)
	list := r["result"].(map[string]any)["tools"].([]any)
	if len(list) != len(tools) {
		t.Fatalf("%d tools listed, %d declared", len(list), len(tools))
	}
	for _, x := range list {
		d := x.(map[string]any)
		tl := toolByName[d["name"].(string)]
		schema := d["inputSchema"].(map[string]any)
		var props []string
		for k := range schema["properties"].(map[string]any) {
			props = append(props, k)
		}
		var fields []string
		for i := 0; i < tl.argType.NumField(); i++ {
			tag := strings.Split(tl.argType.Field(i).Tag.Get("json"), ",")[0]
			fields = append(fields, tag)
		}
		sort.Strings(props)
		sort.Strings(fields)
		if !reflect.DeepEqual(props, fields) {
			t.Errorf("%s: schema %v, arguments %v", tl.name, props, fields)
		}
		for _, req := range schema["required"].([]any) {
			found := false
			for _, f := range fields {
				found = found || f == req
			}
			if !found {
				t.Errorf("%s: required %v is not an argument", tl.name, req)
			}
		}
		if d["description"] == "" || d["title"] == "" {
			t.Errorf("%s: no description or title", tl.name)
		}
		b, _ := json.Marshal(d)
		if strings.Contains(string(b), "\n") {
			t.Errorf("%s: newline in a declaration", tl.name)
		}
	}
}

// FuzzHandleLine: no line of input crashes the server, and every reply is
// a JSON-RPC response with a result or an error.
func FuzzHandleLine(f *testing.F) {
	for _, s := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":"a","method":"tools/list"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"help","arguments":{"command":"MOVE"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"describe","arguments":{"path":"x.sch","what":"parts"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"open","arguments":{"path":"x.sch","create":true}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"run","arguments":{"path":"x.sch","commands":"GRID MM; WIRE (0 0) (1 1);"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"guide","arguments":{"topic":"run"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"drawings"}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":null}`,
		`[1,2]`, `{`, `null`, `7`, `"x"`, `{"id":null}`, `{"jsonrpc":"2.0","id":{},"method":5}`,
	} {
		f.Add([]byte(s))
	}
	dir := f.TempDir()
	srv := New(Options{Roots: []string{dir}, Settings: editor.NewSettings(), Log: io.Discard})
	f.Fuzz(func(t *testing.T, line []byte) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || bytes.ContainsAny(line, "\n\r") {
			return
		}
		// Nothing that writes outside the temporary root or runs for long.
		if bytes.Contains(line, []byte("autoroute")) || bytes.Contains(line, []byte("WRITE")) || bytes.Contains(line, []byte("EXPORT")) ||
			bytes.Contains(line, []byte("SCRIPT")) || bytes.Contains(line, []byte("RUN")) || bytes.Contains(line, []byte("PRINT")) {
			return
		}
		resp, reply := srv.handleLine(line)
		if !reply {
			return
		}
		resp.JSONRPC = "2.0"
		b, err := json.Marshal(resp)
		if err != nil {
			t.Fatalf("reply not encodable: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("reply not JSON: %s", b)
		}
		_, hasResult := m["result"]
		_, hasError := m["error"]
		if hasResult == hasError {
			t.Fatalf("a reply needs a result or an error, not both or neither: %s", b)
		}
		if res, ok := m["result"].(map[string]any); ok {
			if c, ok := res["content"].([]any); ok && len(c) > 0 {
				if txt, _ := c[0].(map[string]any)["text"].(string); strings.Contains(txt, "internal error") {
					t.Fatalf("a tool panicked: %s", txt)
				}
			}
		}
	})
}

// FuzzRun: no command text given to run makes the editor panic (the
// server would answer "internal error" and the drawing might be left
// half changed).
func FuzzRun(f *testing.F) {
	_, _, text := guideSections()
	for _, m := range regexp.MustCompile("`([^`]*;)`").FindAllStringSubmatch(strings.ReplaceAll(text["run"], "\n  ", " "), -1) {
		f.Add(m[1], true)
		f.Add(m[1], false)
	}
	for _, s := range []string{"GRID MM 1;", "ADD 'R@x' (1 1);", "NET 'A' (0 0) (10 0);", "MOVE (1 1) (2 2);", "CHANGE WIDTH 0.5;",
		"POLYGON (0 0) (5 0) (5 5) (0 0);", "ROTATE R90 (1 1);", "DELETE (1 1);", "GROUP ALL;", "CUT; PASTE (5 5);", "SMASH (1 1);",
		"CLASS 1 'x' 1 1 1;", "LABEL (0 0) (1 1);", "JUNCTION (0 0);", "BUS 'D[0..7]' (0 0) (20 0);", "TEXT 'a' (1 1);",
		"ARC 1 (0 0) (5 5) (10 0);", "CIRCLE (0 0) (1 1);", "RECT (0 0) (2 2);", "MIRROR (1 1);", "INFO (1 1);", "SHOW 'GND';",
		"SET WIRE_BEND 3;", "DISPLAY ALL;", "LAYER 21;", "VIA (3 3);", "ROUTE (0 0) (4 4);", "RATSNEST;", "DRC;", "ERC;", "MITER 1 (1 1);",
		"SPLIT (1 1) (2 2);", "OPTIMIZE;", "NAME 'x' (1 1);", "VALUE 'y' (1 1);", "INVOKE 'U1' 'P' (9 9);", "UNDO;", "REDO;", "FRAME 4 3 (0 0) (100 80);",
		"DIMENSION (0 0) (10 0) (5 5);", "ATTRIBUTE 'U1' 'X' 'y';", "REPLACE 'DIL8' (1 1);", "PINSWAP (1 1) (2 2);", "HOLE 3 (7 7);", "'", "((", "(1", "@", ";;;"} {
		f.Add(s, true)
		f.Add(s, false)
	}
	dir := f.TempDir()
	set := editor.NewSettings()
	set.LibraryPath = []string{dir}
	srv := New(Options{Roots: []string{dir}, Settings: set, Log: io.Discard})
	call := func(name string, args map[string]any) map[string]any {
		b, _ := json.Marshal(args)
		r, rerr := srv.call(toolByName[name], b)
		if rerr != nil {
			f.Fatalf("%s: %v", name, rerr)
		}
		var m map[string]any
		json.Unmarshal([]byte(r.(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)), &m)
		return m
	}
	lbr, sch := filepath.Join(dir, "test.lbr"), filepath.Join(dir, "f.sch")
	call("open", map[string]any{"path": lbr, "create": true})
	call("run", map[string]any{"path": lbr, "commands": libraryScript})
	call("save", map[string]any{"path": lbr})
	call("close", map[string]any{"path": lbr})
	call("open", map[string]any{"path": sch, "create": true})
	call("add_part", map[string]any{"path": sch, "device": "NE555N@test", "x": 50.8, "y": 50.8})
	call("add_part", map[string]any{"path": sch, "device": "R@test", "x": 20.32, "y": 76.2, "value": "1k"})
	call("connect", map[string]any{"path": sch, "net": "GND", "pins": []any{map[string]any{"part": "U1", "pin": "GND"}, map[string]any{"part": "R1", "pin": "1"}}})
	call("save", map[string]any{"path": sch})
	brd, _ := call("create_board", map[string]any{"path": sch})["board"].(string)
	if brd == "" {
		f.Fatal("no board")
	}
	// Commands that write files, read others, take long on absurd
	// drawings or switch drawings are left out, by their resolved names
	// (abbreviations too).
	banned := map[string]bool{}
	for _, n := range strings.Fields("WRITE EXPORT EXPORTSTEP SCRIPT RUN PRINT AUTO USE REMOVE EDIT OPEN CLOSE QUIT ASSIGN MENU SET BOARD UPDATE HELP PASTE DRC ERC ERRORS RATSNEST") {
		banned[n] = true
	}
	skip := func(cmds string) bool {
		// Control characters end words for the editor in ways the lexer
		// alone does not show: they count as spaces here.
		cmds = strings.Map(func(r rune) rune {
			if r < ' ' || r == 0x7f {
				return ' '
			}
			return r
		}, cmds)
		toks, err := command.Lex(cmds)
		if err != nil {
			return true
		}
		for _, tk := range toks {
			if tk.Kind == command.Word {
				if n, ok := editor.CommandName(tk.Text); ok && banned[n] {
					return true
				}
			}
		}
		return false
	}
	n := 0
	f.Fuzz(func(t *testing.T, cmds string, board bool) {
		if len(cmds) > 300 || !utf8.ValidString(cmds) || skip(cmds) {
			return
		}
		p := sch
		if board {
			p = brd
		}
		m := call("run", map[string]any{"path": p, "commands": cmds})
		if e, _ := m["error"].(string); strings.Contains(e, "internal error") {
			t.Fatalf("the editor panicked on %q: %s", cmds, e)
		}
		// Keep the drawings from growing without end.
		if n++; n%200 == 0 {
			call("run", map[string]any{"path": p, "commands": strings.Repeat("UNDO;", 50)})
		}
	})
}
