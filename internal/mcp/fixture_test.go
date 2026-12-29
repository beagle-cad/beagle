package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"testing"
	"time"

	"beagle/internal/editor"
)

// client talks to a server over pipes, as an MCP client does.
type client struct {
	t   *testing.T
	in  *io.PipeWriter
	out *bufio.Reader
	id  int
	dir string
	srv *Server
	// lines are every line the server wrote (all must be JSON).
	lines int
}

// newTestServer serves a server rooted in a temporary directory, which is
// also its library path.
func newTestServer(t *testing.T) *client {
	t.Helper()
	dir := t.TempDir()
	set := editor.NewSettings()
	set.LibraryPath = []string{dir}
	return serveWith(t, dir, set)
}

// serveWith serves a server rooted in dir with the given settings.
func serveWith(t *testing.T, dir string, set *editor.Settings) *client {
	t.Helper()
	srv := New(Options{Roots: []string{dir}, Settings: set, Log: io.Discard})
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan struct{})
	go func() {
		srv.Serve(inR, outW)
		outW.Close()
		close(done)
	}()
	c := &client{t: t, in: inW, out: bufio.NewReader(outR), dir: dir, srv: srv}
	t.Cleanup(func() {
		inW.Close()
		go io.Copy(io.Discard, outR)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("server did not stop")
		}
	})
	return c
}

func (c *client) send(line string) {
	c.t.Helper()
	if _, err := c.in.Write([]byte(line + "\n")); err != nil {
		c.t.Fatal(err)
	}
}

// read reads one reply line and decodes it.
func (c *client) read() map[string]any {
	c.t.Helper()
	line, err := c.out.ReadBytes('\n')
	if err != nil {
		c.t.Fatalf("reading a reply: %v", err)
	}
	c.lines++
	var m map[string]any
	if err := json.Unmarshal(line, &m); err != nil {
		c.t.Fatalf("not a JSON line: %q", line)
	}
	return m
}

// request sends a request and returns its reply.
func (c *client) request(method string, params any) map[string]any {
	c.t.Helper()
	c.id++
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params})
	c.send(string(b))
	r := c.read()
	if id, _ := r["id"].(float64); int(id) != c.id {
		c.t.Fatalf("reply to %d, want %d: %v", int(id), c.id, r)
	}
	return r
}

// call calls a tool and decodes its text result.
func (c *client) call(name string, args map[string]any) (map[string]any, bool) {
	c.t.Helper()
	r := c.request("tools/call", map[string]any{"name": name, "arguments": args})
	if e, ok := r["error"]; ok {
		c.t.Fatalf("%s: protocol error %v", name, e)
	}
	res := r["result"].(map[string]any)
	content := res["content"].([]any)
	var m map[string]any
	if err := json.Unmarshal([]byte(content[0].(map[string]any)["text"].(string)), &m); err != nil {
		c.t.Fatalf("%s: result text is not JSON: %v", name, err)
	}
	isErr, _ := res["isError"].(bool)
	return m, isErr
}

// must calls a tool that must succeed.
func (c *client) must(name string, args map[string]any) map[string]any {
	c.t.Helper()
	m, isErr := c.call(name, args)
	if isErr {
		c.t.Fatalf("%s %v failed: %v", name, args, m)
	}
	return m
}

// fails calls a tool that must fail and returns its error text.
func (c *client) fails(name string, args map[string]any) map[string]any {
	c.t.Helper()
	m, isErr := c.call(name, args)
	if !isErr {
		c.t.Fatalf("%s %v succeeded, want a failure: %v", name, args, m)
	}
	return m
}

func (c *client) path(name string) string { return filepath.Join(c.dir, name) }

// testLibrary draws test.lbr through the server: a DIL8, a 555, an LED, a
// six-pin header, a resistor, a capacitor and a two-gate inverter with a
// power gate. Coordinates in inches. Beagle's own drawings.
func (c *client) testLibrary() {
	c.t.Helper()
	lbr := c.path("test.lbr")
	c.must("open", map[string]any{"path": lbr, "create": true})
	c.must("run", map[string]any{"path": lbr, "commands": libraryScript})
	c.must("save", map[string]any{"path": lbr})
	c.must("close", map[string]any{"path": lbr})
}

const libraryScript = `
GRID INCH 0.05;
EDIT DIL8.pac;
CHANGE DRILL 0.032;
PAD 0.06 round '1' (-0.15 -0.15);
PAD 0.06 round '2' (-0.05 -0.15);
PAD 0.06 round '3' (0.05 -0.15);
PAD 0.06 round '4' (0.15 -0.15);
PAD 0.06 round '5' (0.15 0.15);
PAD 0.06 round '6' (0.05 0.15);
PAD 0.06 round '7' (-0.05 0.15);
PAD 0.06 round '8' (-0.15 0.15);
LAYER 21;
LINE 0.01 (-0.2 -0.1) (0.2 -0.1) (0.2 0.1) (-0.2 0.1) (-0.2 -0.1);
LAYER 25;
TEXT '>NAME' (-0.2 0.2);
LAYER 27;
TEXT '>VALUE' (-0.2 -0.25);

EDIT NE555.sym;
LAYER 94;
LINE 0.01 (-0.4 -0.3) (0.4 -0.3) (0.4 0.3) (-0.4 0.3) (-0.4 -0.3);
PIN 'TRIG' in middle R0 (-0.6 0.2);
PIN 'THRES' in middle R0 (-0.6 0.1);
PIN 'CTRL' in middle R0 (-0.6 0);
PIN 'RESET' in middle R0 (-0.6 -0.1);
PIN 'DISCH' oc middle R0 (-0.6 -0.2);
PIN 'OUT' out middle R180 (0.6 0);
PIN 'VCC' pwr middle R270 (0 0.5);
PIN 'GND' pwr middle R90 (0 -0.5);
LAYER 95;
TEXT '>NAME' (-0.4 0.35);
LAYER 96;
TEXT '>VALUE' (-0.4 -0.4);

EDIT NE555.dev;
DESCRIPTION 'Precision timer, the classic eight pin timer chip';
ADD NE555 'G$1' (0 0);
PREFIX 'U';
PACKAGE DIL8 N;
CONNECT G$1.GND 1 G$1.TRIG 2 G$1.OUT 3 G$1.RESET 4 G$1.CTRL 5 G$1.THRES 6 G$1.DISCH 7 G$1.VCC 8;

EDIT LED3.pac;
CHANGE DRILL 0.032;
PAD 0.065 round 'A' (-0.05 0);
PAD 0.065 square 'K' (0.05 0);
LAYER 21;
CIRCLE 0.01 (0 0) (0.1 0);
LAYER 25;
TEXT '>NAME' (-0.1 0.15);

EDIT LED.sym;
LAYER 94;
LINE 0.01 (-0.1 0.05) (0.1 0.05) (0 -0.1) (-0.1 0.05);
LINE 0.01 (-0.1 -0.1) (0.1 -0.1);
PIN 'A' pas short R270 (0 0.2);
PIN 'C' pas short R90 (0 -0.3);
LAYER 95;
TEXT '>NAME' (0.15 0);

EDIT LED.dev;
ADD LED 'G$1' (0 0);
PREFIX 'LED';
PACKAGE LED3 3MM;
CONNECT G$1.A A G$1.C K;

EDIT HDR6.pac;
CHANGE DRILL 0.04;
PAD 0.07 square '1' (0 -0.25);
PAD 0.07 round '2' (0 -0.15);
PAD 0.07 round '3' (0 -0.05);
PAD 0.07 round '4' (0 0.05);
PAD 0.07 round '5' (0 0.15);
PAD 0.07 round '6' (0 0.25);
LAYER 21;
LINE 0.01 (-0.05 -0.3) (0.05 -0.3) (0.05 0.3) (-0.05 0.3) (-0.05 -0.3);
LAYER 25;
TEXT '>NAME' (-0.05 0.35);

EDIT HDR6.sym;
LAYER 94;
LINE 0.01 (-0.1 -0.3) (0.1 -0.3) (0.1 0.3) (-0.1 0.3) (-0.1 -0.3);
PIN '1' pas short R0 (-0.2 0.2);
PIN '2' pas short R0 (-0.2 0.1);
PIN '3' pas short R0 (-0.2 0);
PIN '4' pas short R0 (-0.2 -0.1);
PIN '5' pas short R0 (-0.2 -0.2);
PIN '6' pas short R0 (-0.2 -0.3);
LAYER 95;
TEXT '>NAME' (-0.1 0.35);

EDIT HDR6.dev;
ADD HDR6 'G$1' (0 0);
PREFIX 'J';
PACKAGE HDR6 P;
CONNECT G$1.1 1 G$1.2 2 G$1.3 3 G$1.4 4 G$1.5 5 G$1.6 6;

EDIT AX4.pac;
CHANGE DRILL 0.032;
PAD 0.06 round '1' (-0.2 0);
PAD 0.06 round '2' (0.2 0);
LAYER 21;
LINE 0.01 (-0.1 -0.04) (0.1 -0.04) (0.1 0.04) (-0.1 0.04) (-0.1 -0.04);
LAYER 25;
TEXT '>NAME' (-0.1 0.08);

EDIT R.sym;
LAYER 94;
LINE 0.01 (-0.1 -0.04) (0.1 -0.04) (0.1 0.04) (-0.1 0.04) (-0.1 -0.04);
PIN '1' pas short R0 (-0.2 0);
PIN '2' pas short R180 (0.2 0);
LAYER 95;
TEXT '>NAME' (-0.1 0.08);
LAYER 96;
TEXT '>VALUE' (-0.1 -0.14);

EDIT R.dev;
DESCRIPTION 'Resistor';
ADD R 'G$1' (0 0);
PREFIX 'R';
VALUE ON;
PACKAGE AX4 '';
CONNECT G$1.1 1 G$1.2 2;

EDIT C.sym;
LAYER 94;
LINE 0.01 (-0.02 -0.08) (-0.02 0.08);
LINE 0.01 (0.02 -0.08) (0.02 0.08);
PIN '1' pas short R0 (-0.1 0);
PIN '2' pas short R180 (0.1 0);
LAYER 95;
TEXT '>NAME' (-0.1 0.1);
LAYER 96;
TEXT '>VALUE' (-0.1 -0.16);

EDIT C.dev;
DESCRIPTION 'Capacitor';
ADD C 'G$1' (0 0);
PREFIX 'C';
VALUE ON;
PACKAGE AX4 '';
CONNECT G$1.1 1 G$1.2 2;

EDIT INV.sym;
LAYER 94;
LINE 0.01 (-0.1 -0.1) (-0.1 0.1) (0.1 0) (-0.1 -0.1);
PIN 'I' in short R0 (-0.2 0);
PIN 'O' out short R180 (0.2 0);
LAYER 95;
TEXT '>NAME' (-0.1 0.15);

EDIT PWR2.sym;
LAYER 94;
LINE 0.01 (-0.1 -0.1) (0.1 -0.1) (0.1 0.1) (-0.1 0.1) (-0.1 -0.1);
PIN 'VCC' pwr short R270 (0 0.2);
PIN 'GND' pwr short R90 (0 -0.2);
LAYER 95;
TEXT '>NAME' (0.15 0);

EDIT INV2.dev;
DESCRIPTION 'Two inverters';
ADD INV 'A' (0 0);
ADD INV 'B' (0 -0.5);
ADD PWR2 'P' (0.5 0);
PREFIX 'IC';
PACKAGE DIL8 N;
CONNECT A.I 1 A.O 2 B.I 3 B.O 4 P.GND 5 P.VCC 8;

EDIT HDRIN.sym;
LAYER 94;
LINE 0.01 (-0.25 -0.15) (0.05 -0.15) (0.05 0.15) (-0.25 0.15) (-0.25 -0.15);
PIN '1' pas short R0 (-0.1 0.1);
PIN '2' pas short R0 (-0.1 0);
PIN '3' pas short R0 (-0.1 -0.1);
LAYER 95;
TEXT '>NAME' (-0.25 0.2);

EDIT HDRIN.dev;
DESCRIPTION 'Header drawn round its pins';
ADD HDRIN 'G$1' (0 0);
PREFIX 'J';
PACKAGE HDR6 '';
CONNECT G$1.1 1 G$1.2 2 G$1.3 3;
`

func fmtArgs(format string, a ...any) string { return fmt.Sprintf(format, a...) }

// decodeResult reads a tools/call reply's text result.
func decodeResult(t *testing.T, r map[string]any) (map[string]any, bool) {
	t.Helper()
	res := r["result"].(map[string]any)
	var m map[string]any
	if err := json.Unmarshal([]byte(res["content"].([]any)[0].(map[string]any)["text"].(string)), &m); err != nil {
		t.Fatalf("result text is not JSON: %v", err)
	}
	isErr, _ := res["isError"].(bool)
	return m, isErr
}
