package mcp

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"beagle/internal/autoroute"
	"beagle/internal/editor"
)

// --- check ----------------------------------------------------------------------

type checkArgs struct {
	Path string `json:"path"`
}

type finding struct {
	Severity string  `json:"severity"`
	Text     string  `json:"text"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Sheet    int     `json:"sheet,omitempty"`
	Layer    int     `json:"layer,omitempty"`
	Kind     string  `json:"kind,omitempty"`
	Approved bool    `json:"approved,omitempty"`
}

const maxFindings = 200

var checkTool = def("check", "Check a drawing",
	"Runs the electrical rule check (ERC) of a schematic or the design rule check (DRC) of a board, and the "+
		"consistency of a schematic with its board. Counts errors, warnings and inconsistencies (approved ones "+
		"not counted) and lists the first 200 messages with positions in mm. A board's result also gives "+
		"airwires: connections not yet routed (each is also a DRC error of kind Airwire). Changes nothing.",
	true,
	map[string]any{"path": str("An open schematic or board.")}, []string{"path"},
	func(s *Server, a *checkArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		e := d.ed
		var msgs []editor.Message
		r := map[string]any{}
		switch e.Kind {
		case editor.Schematic:
			r["check"] = "ERC"
			msgs = e.ERC()
		case editor.Board:
			r["check"] = "DRC"
			msgs = e.DRC()
			r["airwires"] = e.Summary().Airwires
			if w := e.RuleWarnings(); len(w) > 0 {
				r["rule_warnings"] = w
				r["rule_hint"] = ruleHint
			}
		default:
			return nil, &toolError{msg: "check works in schematics and boards"}
		}
		d.ui.take()
		if p := s.partner(d); p != nil {
			c := editor.Consistency(e, p.ed)
			r["consistent"] = len(c) == 0
			if len(c) > 0 {
				r["consistency"] = c
			}
		}
		var errs, warns int
		fs := []finding{}
		var incons int
		for _, m := range msgs {
			sev := strings.ToLower(m.Severity.String())
			if !m.Approved {
				switch m.Severity {
				case editor.SevWarning:
					warns++
				case editor.SevError:
					errs++
				case editor.SevConsistency:
					if !strings.Contains(m.Text, "are consistent") {
						incons++
					}
				}
			}
			if len(fs) < maxFindings {
				f := finding{Severity: sev, Text: m.Text, X: round3(m.At.X), Y: round3(m.At.Y), Layer: m.Layer, Kind: m.Kind, Approved: m.Approved}
				if e.Kind == editor.Schematic {
					f.Sheet = m.Sheet + 1
				}
				fs = append(fs, f)
			}
		}
		r["errors"], r["warnings"], r["inconsistencies"], r["total"], r["messages"] = errs, warns, incons, len(msgs), fs
		return r, nil
	})

func round3(v float64) float64 { return float64(int64(v*1000+copysign(0.5, v))) / 1000 }

func copysign(a, b float64) float64 {
	if b < 0 {
		return -a
	}
	return a
}

// --- autoroute ------------------------------------------------------------------

type autorouteArgs struct {
	Path             string   `json:"path"`
	Signals          []string `json:"signals"`
	Effort           string   `json:"effort"`
	TopRouter        bool     `json:"toprouter"`
	StopWhenComplete *int     `json:"stop_when_complete"`
	WaitSeconds      *float64 `json:"wait_seconds"`
	Cancel           bool     `json:"cancel"`
}

var autorouteTool = def("autoroute", "Autoroute a board",
	"Routes a board with the autorouter's variants, with the board's own autorouter settings (effort and "+
		"toprouter change them, as Eagle's autorouter dialog does: stored in the board). Tracks already on "+
		"the board are kept: only connections not yet routed (airwires) are routed; to route a signal again, run "+
		"RIPUP 'NAME'; first. Call it again "+
		"and again until running is false: each call waits up to wait_seconds. When the job ends, the best "+
		"variant is put on the board (one UNDO step). Routing stops once stop_when_complete variants have routed "+
		"everything. While it runs, other tools on this board and its schematic fail. cancel: true stops it and "+
		"leaves the board as it was.",
	false,
	map[string]any{
		"path":               str("An open board."),
		"signals":            array("Only these signals (default all).", str("signal name")),
		"effort":             enum("Eagle's Effort: low runs the fewest variants, high the most (slowest). Default: the board's setting (medium for a new board; the result says which was used).", "low", "medium", "high"),
		"toprouter":          boolean("Include the TopRouter variant (default false: slower, rarely better)."),
		"stop_when_complete": integer("Stop once this many variants have routed everything (default 2; 0: run all). Variants run in parallel, so more may have finished by then: all are listed, the best is used."),
		"wait_seconds":       number("How long this call waits before returning (default 45, at most 50)."),
		"cancel":             boolean("Stop the running job and leave the board unchanged."),
	}, []string{"path"},
	func(s *Server, a *autorouteArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		if e.Kind != editor.Board {
			return nil, &toolError{msg: "autoroute works in boards"}
		}
		if a.Cancel {
			if d.job == nil {
				return map[string]any{"running": false, "cancelled": false}, nil
			}
			d.job.Cancel()
			d.job = nil
			return map[string]any{"running": false, "cancelled": true}, nil
		}
		if d.job == nil {
			if p := s.partner(d); p != nil && p.job != nil {
				return nil, errBusy
			}
			for _, n := range a.Signals {
				if _, ok := e.Signal(n); !ok {
					return nil, notFound("signal", n, names(e.Signals(), func(x editor.SignalInfo) string { return x.Name }))
				}
			}
			used, err := s.setAutorouter(d, a.Effort, a.TopRouter)
			if err != nil {
				return nil, err
			}
			d.effort = used
			j, err := e.PrepareAutoroute(a.Signals, 0)
			if err != nil {
				return nil, err
			}
			j.Start()
			d.job = j
		}
		j := d.job
		stopAt := 2
		if a.StopWhenComplete != nil {
			stopAt = *a.StopWhenComplete
		}
		wait := 45.0
		if a.WaitSeconds != nil {
			wait = *a.WaitSeconds
		}
		wait = min(max(wait, 0), 50)
		deadline := time.Now().Add(time.Duration(wait * float64(time.Second)))
		for j.Running() {
			if stopAt > 0 && complete(j.Live.Variants()) >= stopAt {
				j.Stop()
				break
			}
			if time.Now().After(deadline) {
				return map[string]any{"running": true, "effort": d.effort, "variants": variants(j.Live.Variants())}, nil
			}
			time.Sleep(250 * time.Millisecond)
		}
		j.Wait()
		vs := j.Live.Variants()
		best := j.Best()
		d.job = nil
		if err := j.Finish(-1); err != nil {
			return nil, &toolError{msg: err.Error(), extra: map[string]any{"variants": variants(vs)}}
		}
		s.adopt(e)
		d.ui.take()
		r := map[string]any{"running": false, "effort": d.effort, "variants": variants(vs), "airwires": e.Summary().Airwires, "dirty": e.Dirty()}
		if best >= 0 && best < len(vs) {
			r["applied"] = vs[best].Name
		}
		return r, nil
	})

func complete(vs []autoroute.VariantStatus) int {
	n := 0
	for _, v := range vs {
		if v.State == autoroute.Completed && v.Unrouted == 0 {
			n++
		}
	}
	return n
}

func variants(vs []autoroute.VariantStatus) []map[string]any {
	out := []map[string]any{}
	for _, v := range vs {
		out = append(out, map[string]any{"name": v.Name, "state": v.State.String(), "pass": v.Pass,
			"percent": round3(v.Percent), "vias": v.Vias, "unrouted": v.Unrouted})
	}
	return out
}

// efforts are Eagle's autorouter Effort settings, by the value the board
// stores (Default pass, Efforts).
var efforts = []string{"low", "medium", "high"}

// setAutorouter sets the board's Effort (when effort is given) and turns
// the TopRouter variant off (unless topRouter), as Eagle's autorouter
// dialog would: stored in the board, one UNDO step, only when something
// changes; nothing else is changed. It returns the Effort the job uses.
func (s *Server) setAutorouter(d *doc, effort string, topRouter bool) (string, error) {
	if err := s.busy(d); err != nil {
		return "", err
	}
	p := d.ed.AutorouterParams()
	if p == nil {
		return "", &toolError{msg: "autoroute works in boards"}
	}
	q := p.Clone()
	if effort != "" {
		i := slices.Index(efforts, strings.ToLower(effort))
		if i < 0 {
			return "", &toolError{msg: "effort is low, medium or high, not " + quote(effort)}
		}
		q.Set("Default", "Efforts", strconv.Itoa(i))
	}
	if !topRouter {
		q.Set("Default", "TopRouterVariant", "0")
	}
	if string(q.FormatCTL()) != string(p.FormatCTL()) {
		d.ed.SetAutorouterParams(q)
		s.adopt(d.ed)
	}
	used := q.Int("Default", "Efforts")
	if used < 0 || used >= len(efforts) {
		return strconv.Itoa(used), nil
	}
	return efforts[used], nil
}

// instructions is sent in initialize (under 1500 characters).
const instructions = `Beagle edits Eagle 9 schematics (.sch), boards (.brd) and libraries (.lbr) without a window. Call guide first: it explains the work step by step, with tested recipes.

Usual order: search_library; open a new .sch (create: true); add_part; connect each net; check (ERC); save; create_board; set_outline, design_rules, net_class; place every element inside the outline; autoroute, called again until running is false; check (DRC: errors 0, airwires 0); render to look; silkscreen, then labels to move part labels off pads and each other; save; cam for Gerbers, drills and BOM (verified).

Rules: millimetres and degrees in every tool, except command text in run (the drawing's grid unit: write units, e.g. (10mm 5mm)). Parts and nets are made in the schematic; the linked board follows, and both are saved together. Nothing is written to disk until save. Pins that touch are connected, so keep parts apart (about 10 mm in schematics). run executes any Eagle command (help gives syntax); UNDO; takes back the last one. Eagle's questions take their default answer.

New parts: draw them in a .lbr with run (guide topic libraries), save, then search_library with refresh: true.`
