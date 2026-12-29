package editor

import (
	"beagle/internal/testfix"
	"bufio"
	"os"
	"strings"
	"testing"

	"beagle/internal/geom"
)

// TestPromptsAfterClicksAgainstEagle replays the prompts captured from
// Eagle 9.6.1 (tools/refharness/uisteps/prompts.py first): each command typed alone on the pair, clicked at an empty spot and again
// beside it; the status bar prompt after each click is Eagle's. Steps
// where Eagle opened a window or asked a question are left out (the
// dialogs and questions are compared elsewhere).
func TestPromptsAfterClicksAgainstEagle(t *testing.T) {
	fh, err := os.Open(testfix.UIRef("../../docs/ref/eagle-ui/prompts/first.md"))
	if err != nil {
		t.Skip(err)
	}
	defer fh.Close()
	kind := ""
	type step struct{ act, want string }
	cases := map[string][]struct {
		cmd   string
		steps []step
	}{}
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		l := sc.Text()
		switch {
		case strings.HasPrefix(l, "## "):
			kind = strings.TrimPrefix(l, "## ")
			continue
		case !strings.HasPrefix(l, "- "):
			continue
		}
		cmd, rest, ok := strings.Cut(strings.TrimPrefix(l, "- "), ": ")
		if !ok {
			continue
		}
		var steps []step
		for _, part := range strings.Split(rest, " | ") {
			act, want, ok := strings.Cut(part, ": ")
			if !ok {
				act, want = strings.TrimSuffix(part, ":"), ""
			}
			steps = append(steps, step{act, want})
		}
		cases[kind] = append(cases[kind], struct {
			cmd   string
			steps []step
		}{cmd, steps})
	}
	// Commands whose clicks depend on what the capture had around the
	// spot or on a window Eagle opened first.
	skip := map[string]bool{"PASTE": true, "TEXT": true, "REPLACE": true, "MODULE": true, "INFO": true,
		"JUNCTION": true, "PINSWAP": true, "PATTERN": true, "MARK": true, "PORT": true, "LABEL": true,
		// In the schematic Eagle's spot was on the sheet's frame (MOVE,
		// COPY and SPLIT took it).
		"sch/MOVE": true, "sch/COPY": true, "sch/SPLIT": true,
		// Eagle's first click after its error box (SPLINE in a schematic)
		// may only have given the window the focus back: not compared.
		"sch/SPLINE": true}
	for kind, list := range cases {
		base := map[string]string{"brd": testfix.Name("{base}.brd"), "sch": testfix.Name("{base}.sch")}[kind]
		if base == "" {
			continue
		}
		for _, c := range list {
			if skip[strings.Fields(c.cmd)[0]] || skip[kind+"/"+c.cmd] {
				continue
			}
			t.Run(kind+"/"+c.cmd, func(t *testing.T) {
				e := openBase(t, base)
				if err := e.Exec("GRID MM; " + c.cmd); err != nil && !strings.Contains(c.steps[0].want, "[opened") {
					t.Fatal(err)
				}
				at := map[string]geom.Pt{"click1": {X: -150, Y: -150}, "click2": {X: -144, Y: -146}}
				for _, s := range c.steps {
					if s.act == "sel" {
						if got := e.Prompt(); got != s.want && !strings.Contains(s.want, "[opened") {
							t.Errorf("sel: %q, Eagle %q", got, s.want)
						}
						continue
					}
					pos, ok := at[s.act]
					if !ok {
						break // the moves after: not replayed
					}
					if err := e.MouseClick(pos, false, false, false, false); err != nil {
						// Eagle's error box: the capture shows "[opened: Error]".
						if !strings.Contains(s.want, "[opened") {
							t.Errorf("%s: %v", s.act, err)
						}
						break
					}
					if strings.Contains(s.want, "[opened") || strings.HasPrefix(s.want, "Select '") {
						break
					}
					if got := e.Prompt(); got != strings.TrimSpace(s.want) && got != s.want {
						t.Errorf("%s: %q, Eagle %q", s.act, got, s.want)
					}
				}
			})
		}
	}
}
