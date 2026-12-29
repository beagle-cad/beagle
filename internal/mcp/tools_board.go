package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"beagle/internal/editor"
	"beagle/internal/geom"
	"beagle/internal/rules"
)

// --- design_rules ---------------------------------------------------------------

type designRulesArgs struct {
	Path string            `json:"path"`
	Set  map[string]string `json:"set"`
	Load string            `json:"load"`
}

// The rules most boards need, explained for design_rules' result.
var ruleNotes = map[string]string{
	"layerSetup":        "copper layers: (1*16) two layers, (1*2*15*16) four",
	"mdWireWire":        "clearance track to track",
	"mdWirePad":         "clearance track to pad",
	"mdWireVia":         "clearance track to via",
	"mdPadPad":          "clearance pad to pad",
	"mdPadVia":          "clearance pad to via",
	"mdViaVia":          "clearance via to via",
	"mdSmdPad":          "clearance SMD to pad",
	"mdSmdVia":          "clearance SMD to via",
	"mdSmdSmd":          "clearance SMD to SMD",
	"mdCopperDimension": "copper to board edge",
	"mdDrill":           "drill to drill",
	"msWidth":           "minimum track width",
	"msDrill":           "minimum drill (also the vias the autorouter places)",
	"rvPadTop":          "pad restring, fraction of the drill (rlMinPadTop..rlMaxPadTop bound it)",
	"rvViaOuter":        "via restring, fraction of the drill (rlMinViaOuter..rlMaxViaOuter bound it)",
	"rlMinViaOuter":     "minimum via restring",
	"mlMinStopFrame":    "solder mask expansion",
}

var designRulesTool = def("design_rules", "Read or set design rules",
	"The board's design rules, which DRC and the autorouter follow: Eagle's parameter names and values (lengths "+
		"with units: 0.15mm, 6mil). set changes the parameters named and leaves the rest (e.g. {\"mdWireWire\": "+
		"\"0.15mm\", \"msWidth\": \"0.2mm\", \"msDrill\": \"0.3mm\"}); load replaces all rules from an Eagle .dru file. "+
		"Returns every parameter, with notes on the common ones, and rule_warnings: what Eagle's plausibility check "+
		"asks about before a DRC (a different-signal clearance of 0; mdSmdPad or mdSmdSmd above mdPadPad, mdSmdVia "+
		"above mdPadVia). Track widths and clearances per net come from net classes (net_class).",
	false,
	map[string]any{
		"path": str("An open board."),
		"set": map[string]any{"type": "object", "description": "Parameters to change, name to value.",
			"additionalProperties": map[string]any{"type": "string"}},
		"load": str("An Eagle design rules file (.dru) to load instead."),
	}, []string{"path"},
	func(s *Server, a *designRulesArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		e := d.ed
		if e.Kind != editor.Board {
			return nil, &toolError{msg: "design rules belong to a board"}
		}
		if a.Load != "" && len(a.Set) > 0 {
			return nil, &toolError{msg: "give set or load, not both"}
		}
		if a.Load != "" {
			p, err := s.resolve(a.Load)
			if err != nil {
				return nil, err
			}
			if out, err := s.exec(d, "DRC LOAD "+quote(filepath.ToSlash(p))+";"); err != nil {
				return nil, &toolError{msg: err.Error(), output: nonNil(out)}
			}
		}
		if len(a.Set) > 0 {
			known := map[string]bool{}
			for _, n := range rules.Order {
				known[n] = true
			}
			var b strings.Builder
			var names []string
			for n := range a.Set {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				if !known[n] {
					return nil, &toolError{msg: "unknown design rule: " + n, hint: nearest(n, rules.Order)}
				}
				v := strings.TrimSpace(a.Set[n])
				if !validRule(n, v) {
					return nil, &toolError{msg: "bad value for " + n + ": " + a.Set[n],
						hint: "give it in the form of the current value: " + params0(e)[n]}
				}
				fmt.Fprintf(&b, "%s = %s\r\n", n, v)
			}
			dir, err := os.MkdirTemp("", "beagle-mcp")
			if err != nil {
				return nil, err
			}
			defer os.RemoveAll(dir)
			f := filepath.Join(dir, "set.dru")
			if err := os.WriteFile(f, []byte(b.String()), 0o644); err != nil {
				return nil, err
			}
			if out, err := s.exec(d, "DRC MERGE "+quote(filepath.ToSlash(f))+";"); err != nil {
				return nil, &toolError{msg: err.Error(), output: nonNil(out)}
			}
		}
		name, params := e.DesignRuleParams()
		r := map[string]any{"name": name, "params": params, "notes": ruleNotes, "dirty": e.Dirty()}
		if w := e.RuleWarnings(); len(w) > 0 {
			r["rule_warnings"] = w
			r["rule_hint"] = ruleHint
		}
		return r, nil
	})

// ruleHint explains rule_warnings: Eagle's plausibility check.
const ruleHint = "Eagle checks these before every DRC and asks \"Use these settings anyway?\": no clearance for " +
	"different signals may be 0, and mdSmdPad and mdSmdSmd may not exceed mdPadPad, nor mdSmdVia mdPadVia. Set " +
	"them so (e.g. the same-signal values equal to or below those) unless that is what you want."

var (
	lengthRe = regexp.MustCompile(`^-?[0-9]*\.?[0-9]+(mm|mil|in|mic)$`)
	numberRe = regexp.MustCompile(`^-?[0-9]*\.?[0-9]+$`)
)

// validRule checks a design rule's value has the form of the parameter's
// default: a length with a unit (or a list of them), a number, or the
// layer setup.
func validRule(name, v string) bool {
	if v == "" || strings.ContainsAny(v, "\r\n=") {
		return false
	}
	def := string(rules.Defaults[name])
	switch {
	case name == "layerSetup":
		return strings.HasPrefix(v, "(") || strings.HasPrefix(v, "[")
	case strings.Contains(def, " "):
		for _, f := range strings.Fields(v) {
			if !lengthRe.MatchString(f) {
				return false
			}
		}
		return true
	case lengthRe.MatchString(def):
		return lengthRe.MatchString(v)
	}
	return numberRe.MatchString(v)
}

func params0(e *editor.Editor) map[string]string { _, p := e.DesignRuleParams(); return p }

// --- net_class ------------------------------------------------------------------

type netClassArgs struct {
	Path      string   `json:"path"`
	Number    int      `json:"number"`
	Name      string   `json:"name"`
	Width     *float64 `json:"width"`
	Clearance *float64 `json:"clearance"`
	Drill     *float64 `json:"drill"`
	Nets      []string `json:"nets"`
}

var netClassTool = def("net_class", "Define a net class",
	"Defines net class number (1 to 7; class 0 is the default every net starts in) with its minimum track width, "+
		"clearance and via drill in mm, and puts nets into it. The autorouter routes a class's nets at its width "+
		"(e.g. power nets at 0.5 mm). Work in the schematic when the board has one (the board follows). Returns the "+
		"classes and each net's class.",
	false,
	map[string]any{
		"path":      str("An open schematic, or a board without a schematic."),
		"number":    integer("The class's number, 0 to 7."),
		"name":      str("The class's name, e.g. power (default: keep, or 'class<n>' for a new one)."),
		"width":     number("Minimum track width, mm."),
		"clearance": number("Clearance to other nets, mm."),
		"drill":     number("Minimum via drill, mm."),
		"nets":      array("Nets to put into the class.", str("net name")),
	}, []string{"path", "number"},
	func(s *Server, a *netClassArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		if e.Kind == editor.Library {
			return nil, &toolError{msg: "net classes belong to schematics and boards"}
		}
		if e.Kind == editor.Board && e.Pair != nil && len(a.Nets) > 0 {
			return nil, &toolError{msg: "this board belongs to a schematic", hint: "set net classes in the schematic"}
		}
		if a.Number < 0 || a.Number > 7 {
			return nil, &toolError{msg: "number must be 0 to 7"}
		}
		for _, v := range []*float64{a.Width, a.Clearance, a.Drill} {
			if v != nil && (*v < 0 || *v > 50) {
				return nil, &toolError{msg: fmt.Sprintf("width, clearance and drill are mm from 0 to 50, not %g", *v)}
			}
		}
		name := a.Name
		if name == "" {
			name = classNames(e)[a.Number]
			if name == "" {
				name = fmt.Sprintf("class%d", a.Number)
			}
		}
		cmd := fmt.Sprintf("CLASS %d %s", a.Number, quote(name))
		if a.Width != nil || a.Clearance != nil || a.Drill != nil {
			w, c, dr := classValues(e, a.Number)
			if a.Width != nil {
				w = *a.Width
			}
			if a.Clearance != nil {
				c = *a.Clearance
			}
			if a.Drill != nil {
				dr = *a.Drill
			}
			cmd += " " + num(w) + "mm " + num(c) + "mm " + num(dr) + "mm"
		}
		var out []string
		o, err := s.exec(d, cmd+";")
		out = append(out, o...)
		if err != nil {
			return nil, &toolError{msg: err.Error(), output: nonNil(out)}
		}
		var missing []string
		for _, n := range a.Nets {
			pts := e.NetPoints(n)
			if len(pts) == 0 {
				missing = append(missing, n)
				continue
			}
			for _, p := range pts {
				if e.Kind == editor.Schematic && p.Sheet != e.Sheet+1 {
					o, err := s.exec(d, fmt.Sprintf("EDIT .s%d;", p.Sheet))
					out = append(out, o...)
					if err != nil {
						return nil, &toolError{msg: err.Error(), output: nonNil(out)}
					}
				}
				o, err := s.exec(d, fmt.Sprintf("CHANGE CLASS %d %s;", a.Number, at(e, p.At.X, p.At.Y)))
				out = append(out, o...)
				if err != nil {
					return nil, &toolError{msg: n + ": " + err.Error(), output: nonNil(out), hint: undoHint}
				}
			}
		}
		// The class's own setting is what the command left; check the nets.
		classOf := netClasses(e)
		var wrong []string
		for _, n := range a.Nets {
			if c, ok := classOf[strings.ToUpper(n)]; ok && c != a.Number {
				wrong = append(wrong, n)
			}
		}
		r := map[string]any{"classes": classList(e), "output": nonNil(out)}
		if len(missing) > 0 || len(wrong) > 0 {
			r["not_found"], r["not_changed"] = nonNil(missing), nonNil(wrong)
			return nil, &toolError{msg: "some nets are not in the class", extra: r,
				hint: "not_found: no such net (or it has no wire yet: connect it first)"}
		}
		return r, nil
	})

// classInfo is one net class.
type classInfo struct {
	Number    int     `json:"number"`
	Name      string  `json:"name"`
	Width     float64 `json:"width"`
	Clearance float64 `json:"clearance"`
	Drill     float64 `json:"drill"`
}

func classList(e *editor.Editor) []classInfo {
	var out []classInfo
	for _, c := range e.ClassInfos() {
		out = append(out, classInfo{c.Number, c.Name, round3(c.Width), round3(c.Clearance), round3(c.Drill)})
	}
	return out
}

func classNames(e *editor.Editor) map[int]string {
	m := map[int]string{}
	for _, c := range e.ClassInfos() {
		m[c.Number] = c.Name
	}
	return m
}

func classValues(e *editor.Editor, n int) (w, c, d float64) {
	for _, x := range e.ClassInfos() {
		if x.Number == n {
			return x.Width, x.Clearance, x.Drill
		}
	}
	return 0, 0, 0
}

func netClasses(e *editor.Editor) map[string]int {
	m := map[string]int{}
	if e.Kind == editor.Board {
		for _, s := range e.Signals() {
			m[strings.ToUpper(s.Name)] = s.Class
		}
		return m
	}
	for _, n := range e.Nets() {
		m[strings.ToUpper(n.Name)] = n.Class
	}
	return m
}

// --- set_outline ----------------------------------------------------------------

type outlineArgs struct {
	Path   string      `json:"path"`
	Width  float64     `json:"width"`
	Height float64     `json:"height"`
	X      float64     `json:"x"`
	Y      float64     `json:"y"`
	Points [][]float64 `json:"points"`
}

var setOutlineTool = def("set_outline", "Set the board outline",
	"Replaces the board's outline (the lines on layer 20, Dimension) with a rectangle width x height mm whose "+
		"lower left corner is at x, y (default 0, 0), or with a closed polygon through points ([[x, y], ...], mm). "+
		"Place the elements inside it afterwards; the autorouter and DRC keep copper inside it.",
	false,
	map[string]any{
		"path":   str("An open board."),
		"width":  number("Width of a rectangular outline, mm."),
		"height": number("Height, mm."),
		"x":      number("Lower left corner's x, mm (default 0)."),
		"y":      number("Lower left corner's y, mm (default 0)."),
		"points": array("Or the corners of any outline, in order, mm.", array("[x, y]", number("mm"))),
	}, []string{"path"},
	func(s *Server, a *outlineArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		if e.Kind != editor.Board {
			return nil, &toolError{msg: "set_outline works in boards"}
		}
		if err := checkCoords(a.X, a.Y, a.Width, a.Height); err != nil {
			return nil, err
		}
		for _, p := range a.Points {
			if err := checkCoords(p...); err != nil {
				return nil, err
			}
		}
		var pts []geom.Pt
		switch {
		case len(a.Points) > 0 && (a.Width != 0 || a.Height != 0):
			return nil, &toolError{msg: "give width and height, or points"}
		case len(a.Points) > 0:
			if len(a.Points) < 3 {
				return nil, &toolError{msg: "an outline needs three points or more"}
			}
			for _, p := range a.Points {
				if len(p) != 2 {
					return nil, &toolError{msg: "each point is [x, y]"}
				}
				pts = append(pts, geom.Pt{X: p[0], Y: p[1]})
			}
		case a.Width > 0 && a.Height > 0:
			pts = []geom.Pt{{X: a.X, Y: a.Y}, {X: a.X + a.Width, Y: a.Y}, {X: a.X + a.Width, Y: a.Y + a.Height}, {X: a.X, Y: a.Y + a.Height}}
		default:
			return nil, &toolError{msg: "give width and height (mm), or points"}
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		var out []string
		run := func(c string) error {
			o, err := s.exec(d, c)
			out = append(out, o...)
			return err
		}
		// Delete the old outline: with only layer 20 shown, a click can
		// pick nothing else. The layers shown come back afterwards.
		var shown []string
		for _, l := range e.LayerList() {
			if l.Visible {
				shown = append(shown, fmt.Sprint(l.Number))
			}
		}
		restore := func() { run("DISPLAY NONE " + strings.Join(shown, " ") + ";") }
		if err := run("DISPLAY NONE 20;"); err != nil {
			return nil, &toolError{msg: err.Error(), output: nonNil(out)}
		}
		for i := 0; i < 1000; i++ {
			p, ok := e.OutlinePoint()
			if !ok {
				break
			}
			if err := run("DELETE " + at(e, p.X, p.Y) + ";"); err != nil {
				restore()
				return nil, &toolError{msg: "deleting the old outline: " + err.Error(), output: nonNil(out), hint: undoHint}
			}
		}
		restore()
		if _, left := e.OutlinePoint(); left {
			return nil, &toolError{msg: "could not delete the old outline", output: nonNil(out), hint: undoHint}
		}
		cmd := "LAYER 20; WIRE 0"
		for _, p := range append(pts, pts[0]) {
			cmd += " " + at(e, p.X, p.Y)
		}
		layer := e.Layer
		if err := run(cmd + "; LAYER " + fmt.Sprint(layer) + ";"); err != nil {
			return nil, &toolError{msg: err.Error(), output: nonNil(out), hint: undoHint}
		}
		ob, _ := e.OutlineBounds()
		return map[string]any{"outline": []float64{round3(ob.Min.X), round3(ob.Min.Y), round3(ob.Max.X), round3(ob.Max.Y)},
			"output": nonNil(out)}, nil
	})
