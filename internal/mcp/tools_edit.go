package mcp

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strings"

	"beagle/internal/command"
	"beagle/internal/editor"
	"beagle/internal/geom"
)

const undoHint = "statements before the failing one were applied; run UNDO; to take them back one at a time"

// --- run ------------------------------------------------------------------------

type runArgs struct {
	Path     string `json:"path"`
	Commands string `json:"commands"`
}

var runTool = def("run", "Run Eagle commands",
	"Runs Eagle command text in an open drawing, as typed in Eagle's command line or written in a script: any "+
		"command, several separated by semicolons (a final semicolon is added if missing). Coordinates are in the "+
		"drawing's grid unit (unit in the summary; GRID MM; changes it and is saved with the drawing). Use help for "+
		"a command's syntax; UNDO; takes back the last command. Questions Eagle would ask take their default answer. "+
		"Library editing works here too: open a .lbr, then EDIT name.pac; PAD ...; EDIT name.sym; PIN ...; "+
		"EDIT name.dev; ADD ...; PACKAGE ...; CONNECT ...",
	false,
	map[string]any{
		"path":     str("An open drawing."),
		"commands": str("Eagle command text, e.g. \"GRID MM; MOVE 'R1' (10 20);\"."),
	}, []string{"path", "commands"},
	func(s *Server, a *runArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		text := strings.TrimSpace(a.Commands)
		if text == "" {
			return nil, &toolError{msg: "no commands"}
		}
		if !strings.HasSuffix(text, ";") {
			text += ";"
		}
		const autoHint = "use the autoroute tool: it can be waited for and cancelled (AUTO LOAD and AUTO SAVE are fine in run)"
		if startsAutorouter(text) {
			return nil, &toolError{msg: errAutoInRun.Error(), hint: autoHint}
		}
		out, err := s.exec(d, text)
		if err != nil {
			if err == errBusy {
				return nil, err
			}
			hint := undoHint
			if errors.Is(err, errAutoInRun) || strings.Contains(err.Error(), errAutoInRun.Error()) {
				hint = autoHint + "; " + undoHint
			}
			if strings.Contains(err.Error(), "needs the application") {
				hint = "commands that open, close or switch drawings (EDIT file, EDIT .brd, OPEN, CLOSE) do not work in " +
					"run: use the open, close and save tools, and give each tool the drawing's path"
			}
			return nil, &toolError{msg: err.Error(), output: nonNil(out), hint: hint}
		}
		return map[string]any{"output": nonNil(out), "dirty": d.ed.Dirty(), "unit": d.ed.Unit()}, nil
	})

// startsAutorouter reports whether command text has an AUTO statement
// that routes (not AUTO LOAD or AUTO SAVE, which only read and write the
// settings).
func startsAutorouter(text string) bool {
	toks, err := command.Lex(text)
	if err != nil {
		return false
	}
	start := true
	for i, tk := range toks {
		if tk.Kind == command.Semi {
			start = true
			continue
		}
		if start && tk.Kind == command.Word {
			if n, ok := editor.CommandName(tk.Text); ok && n == "AUTO" {
				next := ""
				if i+1 < len(toks) && toks[i+1].Kind == command.Word {
					next = strings.ToUpper(toks[i+1].Text)
				}
				if next != "LOAD" && next != "SAVE" {
					return true
				}
			}
		}
		start = false
	}
	return false
}

// --- add_part -------------------------------------------------------------------

type gateArg struct {
	Gate     string  `json:"gate"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Rotation float64 `json:"rotation"`
}

type addPartArgs struct {
	Path     string    `json:"path"`
	Device   string    `json:"device"`
	X        float64   `json:"x"`
	Y        float64   `json:"y"`
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Rotation float64   `json:"rotation"`
	Mirror   bool      `json:"mirror"`
	Sheet    int       `json:"sheet"`
	Gates    []gateArg `json:"gates"`
}

var addPartTool = def("add_part", "Add a part",
	"Adds a part from a library: in a schematic a device (its first gate at x, y; more gates with gates), in a "+
		"board without a schematic a package. device is the add name from search_library (NAME@library). Without "+
		"name the part is numbered from its prefix (U1, R2...). In a schematic use coordinates on the 2.54 mm "+
		"(0.1 inch) grid so pins line up. Returns the part's name and its pins (or pads) with their positions. "+
		"In a board made from a schematic, add parts in the schematic: they appear on the board.",
	false,
	map[string]any{
		"path":     str("An open schematic, or a board without a schematic."),
		"device":   str("NAME@library as search_library gives it in add (a package name in a board)."),
		"x":        number("X of the first gate (or the package's origin), mm."),
		"y":        number("Y, mm."),
		"name":     str("The part's name (default: the next free name from the device's prefix)."),
		"value":    str("The part's value, e.g. 10k (for devices whose value can be set)."),
		"rotation": number("Rotation in degrees, counterclockwise (default 0)."),
		"mirror":   boolean("Mirror the gate (schematic) or put the package on the bottom side (board)."),
		"sheet":    integer("Schematic sheet, 1-based (default the current one)."),
		"gates": array("Further gates to place now (multi-gate devices).", object(map[string]any{
			"gate":     str("The gate's name, as describe_device lists it."),
			"x":        number("mm"),
			"y":        number("mm"),
			"rotation": number("degrees"),
		}, "gate", "x", "y")),
	}, []string{"path", "device", "x", "y"},
	func(s *Server, a *addPartArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		switch {
		case e.Kind == editor.Library:
			return nil, &toolError{msg: "add_part works in schematics and boards", hint: "in a library use run with ADD"}
		case e.Kind == editor.Board && e.Pair != nil:
			return nil, &toolError{msg: "this board belongs to a schematic", hint: "add the part in the schematic; it appears on the board"}
		}
		if err := checkCoords(a.X, a.Y); err != nil {
			return nil, err
		}
		for _, g := range a.Gates {
			if err := checkCoords(g.X, g.Y); err != nil {
				return nil, err
			}
		}
		var out []string
		if a.Sheet > 0 && e.Kind == editor.Schematic && a.Sheet != e.Sheet+1 {
			o, err := s.exec(d, fmt.Sprintf("EDIT .s%d;", a.Sheet))
			out = append(out, o...)
			if err != nil {
				return nil, &toolError{msg: err.Error(), output: nonNil(out)}
			}
		}
		before := map[string]bool{}
		for _, n := range partNames(e) {
			before[strings.ToUpper(n)] = true
		}
		cmd := "ADD " + quote(a.Device)
		if a.Name != "" {
			if before[strings.ToUpper(a.Name)] {
				return nil, &toolError{msg: "a part named " + a.Name + " exists"}
			}
			cmd += " " + quote(a.Name)
		}
		cmd += " " + rotWord(a.Rotation, a.Mirror) + " " + at(e, a.X, a.Y) + ";"
		o, err := s.exec(d, cmd)
		out = append(out, o...)
		if err != nil {
			te := &toolError{msg: err.Error(), output: nonNil(out)}
			if strings.Contains(strings.ToLower(err.Error()), "not found") {
				te.hint = "use search_library for the exact add name (NAME@library)"
			}
			return nil, te
		}
		name := a.Name
		if name == "" {
			for _, n := range partNames(e) {
				if !before[strings.ToUpper(n)] {
					name = n
				}
			}
		}
		if name == "" {
			return nil, &toolError{msg: "ADD placed nothing", output: nonNil(out)}
		}
		// Pins that land on other pins or net wires are connected to them
		// (Eagle connects what touches): never what was asked for.
		if touched := touching(e, name, ""); len(touched) > 0 {
			s.exec(d, "UNDO;")
			return nil, &toolError{msg: "not added: at this position " + strings.Join(touched, "; "),
				hint: "pins that touch other pins or net wires are connected; choose a position where the part's pins are free"}
		}
		partial := func(err error) error {
			return &toolError{msg: err.Error(), output: nonNil(out), hint: "the part " + name + " was added; " + undoHint,
				extra: map[string]any{"name": name}}
		}
		if a.Value != "" {
			o, err := s.exec(d, "VALUE "+quote(name)+" "+quote(a.Value)+";")
			out = append(out, o...)
			if err != nil {
				return nil, partial(err)
			}
		}
		for _, g := range a.Gates {
			if e.Kind != editor.Schematic {
				return nil, partial(fmt.Errorf("gates: only in a schematic"))
			}
			o, err := s.exec(d, "INVOKE "+quote(name)+" "+quote(g.Gate)+" "+rotWord(g.Rotation, false)+" "+at(e, g.X, g.Y)+";")
			out = append(out, o...)
			if err != nil {
				return nil, partial(err)
			}
			if touched := touching(e, name, g.Gate); len(touched) > 0 {
				s.exec(d, "UNDO;")
				return nil, partial(fmt.Errorf("gate %s not placed: at this position %s (pins that touch other pins or net wires "+
					"are connected; choose a position where its pins are free)", g.Gate, strings.Join(touched, "; ")))
			}
		}
		r := map[string]any{"name": name, "output": nonNil(out), "warnings": overlapWarnings(e, name)}
		if e.Kind == editor.Schematic {
			p, _ := e.Part(name)
			r["value"] = p.Value
			if p.NeedsValue {
				r["warnings"] = append(r["warnings"].([]string), name+" has no value; this device takes one (e.g. 10k, 100n): give value, or run VALUE '"+name+"' '...';")
			}
			r["gates"] = p.Gates
			if len(p.Unplaced) > 0 {
				r["unplaced_gates"] = p.Unplaced
			}
			r["pins"] = p.Pins
		} else {
			el, _ := e.Element(name)
			r["value"] = el.Value
			r["pads"] = el.Pads
		}
		return r, nil
	})

// overlapWarnings says which other symbols or packages a part's drawn
// bodies overlap (they still work, but are hard to read or to build).
func overlapWarnings(e *editor.Editor, part string) []string {
	w := []string{}
	if o := e.Overlaps(part, ""); len(o) > 0 {
		what := "symbol overlaps"
		if e.Kind == editor.Board {
			what = "package overlaps"
		}
		w = append(w, fmt.Sprintf("%s: %s %s; move one of them (place, or run MOVE)", part, what, strings.Join(o, ", ")))
	}
	return w
}

// touching describes the pins of a part (of one gate, or all) that are on
// a net: just after placing it, they touch another pin or a net wire.
func touching(e *editor.Editor, part, gate string) []string {
	if e.Kind != editor.Schematic {
		return nil
	}
	p, ok := e.Part(part)
	if !ok {
		return nil
	}
	var out []string
	for _, pin := range p.Pins {
		if pin.Net == "" || (gate != "" && !strings.EqualFold(pin.Gate, gate)) {
			continue
		}
		var others []string
		if n, ok := e.Net(pin.Net); ok {
			for _, q := range n.Pins {
				if !(strings.EqualFold(q.Part, part) && strings.EqualFold(q.Gate, pin.Gate) && strings.EqualFold(q.Pin, pin.Pin)) {
					others = append(others, q.Part+" "+q.Gate+" "+q.Pin)
				}
			}
		}
		s := fmt.Sprintf("pin %s %s at (%g %g) would join net %s", pin.Gate, pin.Pin, pin.X, pin.Y, pin.Net)
		if len(others) > 0 {
			s += " (with " + strings.Join(others, ", ") + ")"
		}
		out = append(out, s)
	}
	return out
}

// partNames lists a schematic's parts or a board's elements.
func partNames(e *editor.Editor) []string {
	if e.Kind == editor.Board {
		return names(e.Elements(), func(x editor.ElementInfo) string { return x.Name })
	}
	return names(e.Parts(), func(x editor.PartInfo) string { return x.Name })
}

// --- connect --------------------------------------------------------------------

type pinArg struct {
	Part string `json:"part"`
	Pin  string `json:"pin"`
	Pad  string `json:"pad"`
	Gate string `json:"gate"`
}

type connectArgs struct {
	Path  string   `json:"path"`
	Net   string   `json:"net"`
	Pins  []pinArg `json:"pins"`
	Label *bool    `json:"label"`
}

var connectTool = def("connect", "Connect pins to a net",
	"Puts pins on a named net. In a schematic each pin gets a short net wire (a stub) with a label showing the "+
		"net's name: segments with the same name are one net, so no wire crosses the drawing. Name each pin by its symbol pin "+
		"(pin, with gate when several gates have it) or by its package pad (pad, e.g. the chip's pin number). "+
		"Pins already on this net are skipped; a pin on another net is an error. Every pin is checked afterwards. "+
		"In a board without a schematic the pads are joined into a signal (SIGNAL); in a board made from a "+
		"schematic, connect in the schematic.",
	false,
	map[string]any{
		"path": str("An open schematic, or a board without a schematic."),
		"net":  str("The net's name, e.g. GND, VCC, CLK."),
		"pins": array("The pins to put on the net.", object(map[string]any{
			"part": str("The part, e.g. U1."),
			"pin":  str("The symbol pin's name, e.g. TRIG."),
			"pad":  str("Or the package pad's name, e.g. 2."),
			"gate": str("The gate, when the pin name is on several gates."),
		}, "part")),
		"label": boolean("Label each stub with the net's name (schematic; default true)."),
	}, []string{"path", "net", "pins"},
	func(s *Server, a *connectArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(a.Net) == "" {
			return nil, &toolError{msg: "empty net name"}
		}
		if len(a.Pins) == 0 {
			return nil, &toolError{msg: "no pins"}
		}
		switch {
		case d.ed.Kind == editor.Board && d.ed.Pair != nil:
			return nil, &toolError{msg: "this board belongs to a schematic", hint: "connect pins in the schematic"}
		case d.ed.Kind == editor.Board:
			return s.connectBoard(d, a)
		case d.ed.Kind == editor.Schematic:
			return s.connectSchematic(d, a)
		}
		return nil, &toolError{msg: "connect works in schematics and boards"}
	})

type pinDone struct {
	Part string  `json:"part"`
	Gate string  `json:"gate,omitempty"`
	Pin  string  `json:"pin"`
	X    float64 `json:"x,omitempty"`
	Y    float64 `json:"y,omitempty"`
	Net  string  `json:"net,omitempty"`
	Why  string  `json:"why,omitempty"`
	// Label is where connect put the net's label: the stub's outer end
	// (mm), for run MOVE (x y) (new x, new y).
	Label []float64 `json:"label,omitempty"`
}

func pinKey(part, gate, pin string) editor.PinRef {
	return editor.PinRef{Part: strings.ToUpper(part), Gate: strings.ToUpper(gate), Pin: strings.ToUpper(pin)}
}

// resolvePin finds the placed gate and pin an argument names.
func resolvePin(e *editor.Editor, p pinArg) (editor.PinInfo, error) {
	part, ok := e.Part(p.Part)
	if !ok {
		return editor.PinInfo{}, notFound("part", p.Part, names(e.Parts(), func(x editor.PartInfo) string { return x.Name }))
	}
	gate, pin := p.Gate, p.Pin
	switch {
	case p.Pad != "" && p.Pin != "":
		return editor.PinInfo{}, &toolError{msg: p.Part + ": give pin or pad, not both"}
	case p.Pad != "":
		g, pn, ok := e.GateOfPad(part.Name, p.Pad)
		if !ok {
			return editor.PinInfo{}, &toolError{msg: fmt.Sprintf("%s has no pad %s connected to a pin", part.Name, p.Pad)}
		}
		gate, pin = g, pn
	case p.Pin == "":
		return editor.PinInfo{}, &toolError{msg: p.Part + ": give pin or pad"}
	}
	var match []editor.PinInfo
	for _, x := range part.Pins {
		if strings.EqualFold(x.Pin, pin) && (gate == "" || strings.EqualFold(x.Gate, gate)) {
			match = append(match, x)
		}
	}
	switch len(match) {
	case 1:
		return match[0], nil
	case 0:
		for _, u := range part.Unplaced {
			if gate == "" || strings.EqualFold(u, gate) {
				return editor.PinInfo{}, &toolError{msg: fmt.Sprintf("%s: pin %s not found on a placed gate", part.Name, pin),
					hint: "place the gate first (add_part gates, or run INVOKE); unplaced: " + strings.Join(part.Unplaced, ", ")}
			}
		}
		var all []string
		for _, x := range part.Pins {
			all = append(all, x.Pin)
		}
		return editor.PinInfo{}, &toolError{msg: fmt.Sprintf("%s has no pin %s", part.Name, pin), hint: nearest(pin, all)}
	}
	var gs []string
	for _, x := range match {
		gs = append(gs, x.Gate)
	}
	return editor.PinInfo{}, &toolError{msg: fmt.Sprintf("%s: pin %s is on gates %s; give gate", part.Name, pin, strings.Join(gs, ", "))}
}

func netPins(e *editor.Editor, net string) map[editor.PinRef]bool {
	out := map[editor.PinRef]bool{}
	if n, ok := e.Net(net); ok {
		for _, p := range n.Pins {
			out[pinKey(p.Part, p.Gate, p.Pin)] = true
		}
	}
	return out
}

func (s *Server) connectSchematic(d *doc, a *connectArgs) (any, error) {
	e := d.ed
	// Check every pin before drawing anything.
	type job struct {
		part string
		pin  editor.PinInfo
	}
	var jobs []job
	var already []pinDone
	for _, p := range a.Pins {
		pi, err := resolvePin(e, p)
		if err != nil {
			return nil, err
		}
		part, _ := e.Part(p.Part)
		switch {
		case pi.Net == "":
			jobs = append(jobs, job{part.Name, pi})
		case strings.EqualFold(pi.Net, a.Net):
			already = append(already, pinDone{Part: part.Name, Gate: pi.Gate, Pin: pi.Pin, Net: pi.Net})
		default:
			return nil, &toolError{msg: fmt.Sprintf("%s %s %s is on net %s", part.Name, pi.Gate, pi.Pin, pi.Net),
				hint: "nothing was changed; disconnect it first (run DELETE on its net wire) or use that net's name"}
		}
	}
	var out []string
	var connected, failed []pinDone
	for _, j := range jobs {
		at0, dir, sheet, ok := e.PinStub(j.part, j.pin.Gate, j.pin.Pin)
		done := pinDone{Part: j.part, Gate: j.pin.Gate, Pin: j.pin.Pin, X: at0.X, Y: at0.Y}
		if !ok {
			done.Why = "pin not found"
			failed = append(failed, done)
			continue
		}
		if sheet != e.Sheet+1 {
			o, err := s.exec(d, fmt.Sprintf("EDIT .s%d;", sheet))
			out = append(out, o...)
			if err != nil {
				done.Why = err.Error()
				failed = append(failed, done)
				continue
			}
		}
		before := netPins(e, a.Net)
		l := e.StubLength(j.part, j.pin.Gate, at0, dir)
		q := geom.Pt{X: at0.X + l*dir.X, Y: at0.Y + l*dir.Y}
		o, err := s.exec(d, "NET "+quote(a.Net)+" "+at(e, at0.X, at0.Y)+" "+at(e, q.X, q.Y)+";")
		out = append(out, o...)
		if err != nil {
			done.Why = err.Error()
			failed = append(failed, done)
			continue
		}
		if a.Label == nil || *a.Label {
			o, err := s.exec(d, "LABEL "+labelRot(dir)+" "+at(e, q.X, q.Y)+" "+at(e, q.X, q.Y)+";")
			out = append(out, o...)
			if err != nil {
				done.Why = "LABEL: " + err.Error()
				failed = append(failed, done)
				continue
			}
		}
		after := netPins(e, a.Net)
		want := pinKey(j.part, j.pin.Gate, j.pin.Pin)
		if !after[want] {
			s.exec(d, "UNDO;")
			if a.Label == nil || *a.Label {
				s.exec(d, "UNDO;")
			}
			done.Why = "its stub would join another net; nothing was drawn for this pin. Move one of the parts " +
				"(run MOVE) so the pin has 2.54 mm of free room outward, or connect with run NET"
			failed = append(failed, done)
			continue
		}
		var extra []string
		for k := range after {
			if !before[k] && k != want {
				extra = append(extra, k.Part+" "+k.Gate+" "+k.Pin)
			}
		}
		if len(extra) > 0 {
			// Take the stub (and its label) back.
			s.exec(d, "UNDO;")
			if a.Label == nil || *a.Label {
				s.exec(d, "UNDO;")
			}
			done.Why = "its stub would also touch " + strings.Join(extra, ", ") + "; nothing was drawn for this pin. " +
				"Move one of the parts (run MOVE) so the pin has 2.54 mm of free room outward, or connect with run NET"
			failed = append(failed, done)
			continue
		}
		done.Net = a.Net
		if a.Label == nil || *a.Label {
			done.Label = []float64{round3(q.X), round3(q.Y)}
		}
		connected = append(connected, done)
	}
	r := map[string]any{"net": a.Net, "connected": nonNilDone(connected), "already": nonNilDone(already), "failed": nonNilDone(failed), "output": nonNil(out)}
	if len(failed) > 0 {
		return nil, &toolError{msg: fmt.Sprintf("%d of %d pins not connected", len(failed), len(a.Pins)), extra: r}
	}
	return r, nil
}

// labelRot turns a stub's label to read away from its pin.
func labelRot(dir geom.Pt) string {
	switch {
	case dir.X < -0.5:
		return "R180"
	case dir.Y > 0.5:
		return "R90"
	case dir.Y < -0.5:
		return "R270"
	}
	return "R0"
}

func nonNilDone(x []pinDone) []pinDone {
	if x == nil {
		return []pinDone{}
	}
	return x
}

func (s *Server) connectBoard(d *doc, a *connectArgs) (any, error) {
	e := d.ed
	cmd := "SIGNAL " + quote(a.Net)
	for _, p := range a.Pins {
		if p.Pad == "" {
			return nil, &toolError{msg: p.Part + ": in a board give pad"}
		}
		el, ok := e.Element(p.Part)
		if !ok {
			return nil, notFound("element", p.Part, names(e.Elements(), func(x editor.ElementInfo) string { return x.Name }))
		}
		found := false
		for _, pd := range el.Pads {
			if strings.EqualFold(pd.Pad, p.Pad) {
				found = true
				if pd.Signal != "" && !strings.EqualFold(pd.Signal, a.Net) {
					return nil, &toolError{msg: fmt.Sprintf("%s pad %s is on signal %s", el.Name, pd.Pad, pd.Signal)}
				}
			}
		}
		if !found {
			return nil, &toolError{msg: fmt.Sprintf("%s has no pad %s", el.Name, p.Pad)}
		}
		cmd += " " + quote(el.Name) + " " + quote(p.Pad)
	}
	out, err := s.exec(d, cmd+";")
	if err != nil {
		return nil, &toolError{msg: err.Error(), output: nonNil(out)}
	}
	sig, _ := e.Signal(a.Net)
	have := map[editor.PadRef]bool{}
	for _, p := range sig.Pads {
		have[editor.PadRef{Element: strings.ToUpper(p.Element), Pad: strings.ToUpper(p.Pad)}] = true
	}
	var connected, failed []pinDone
	for _, p := range a.Pins {
		done := pinDone{Part: p.Part, Pin: p.Pad, Net: a.Net}
		if have[editor.PadRef{Element: strings.ToUpper(p.Part), Pad: strings.ToUpper(p.Pad)}] {
			connected = append(connected, done)
		} else {
			done.Net, done.Why = "", "not on the signal afterwards"
			failed = append(failed, done)
		}
	}
	r := map[string]any{"net": a.Net, "connected": nonNilDone(connected), "already": []pinDone{}, "failed": nonNilDone(failed), "output": nonNil(out)}
	if len(failed) > 0 {
		return nil, &toolError{msg: fmt.Sprintf("%d pads not connected", len(failed)), extra: r}
	}
	return r, nil
}

// --- create_board ---------------------------------------------------------------

type createBoardArgs struct {
	Path string `json:"path"`
}

var createBoardTool = def("create_board", "Create the board",
	"Creates the board of a saved schematic (BOARD): an element for each part with a package, a signal for each "+
		"net, a 100 x 80 mm outline with the elements beside it. The board is opened, linked to the schematic, and "+
		"not saved until save. Place the elements with place.",
	false,
	map[string]any{"path": str("An open schematic, saved at least once.")}, []string{"path"},
	func(s *Server, a *createBoardArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		if e.Kind != editor.Schematic {
			return nil, &toolError{msg: "create_board needs a schematic"}
		}
		if e.Pair != nil {
			s.adopt(e)
			return nil, &toolError{msg: "the board exists: " + e.Pair.Path, hint: "it is open; use its path"}
		}
		if _, err := os.Stat(e.Path); err != nil {
			return nil, &toolError{msg: "save the schematic first", hint: "the board takes the schematic's file name"}
		}
		out, err := s.exec(d, "BOARD;")
		if err != nil {
			return nil, &toolError{msg: err.Error(), output: nonNil(out)}
		}
		if e.Pair == nil {
			return nil, &toolError{msg: "BOARD made no board", output: nonNil(out)}
		}
		s.adopt(e)
		return map[string]any{"board": e.Pair.Path, "summary": e.Pair.Summary(), "output": nonNil(out)}, nil
	})

// --- place ----------------------------------------------------------------------

type moveArg struct {
	Name     string   `json:"name"`
	X        float64  `json:"x"`
	Y        float64  `json:"y"`
	Rotation *float64 `json:"rotation"`
	Side     string   `json:"side"`
}

type placeArgs struct {
	Path  string    `json:"path"`
	Moves []moveArg `json:"moves"`
}

var placeTool = def("place", "Place board elements",
	"Moves board elements to positions in mm, optionally turning them (rotation, degrees counterclockwise, "+
		"absolute) and putting them on a side (top or bottom). Moves are done in order; it stops at the first "+
		"failure. Returns where each element ended up and the airwires left.",
	false,
	map[string]any{
		"path": str("An open board."),
		"moves": array("The elements to place.", object(map[string]any{
			"name":     str("The element, e.g. U1."),
			"x":        number("X of the element's origin, mm."),
			"y":        number("Y, mm."),
			"rotation": number("Absolute rotation in degrees (default: keep)."),
			"side":     enum("top or bottom (default: keep).", "top", "bottom"),
		}, "name", "x", "y")),
	}, []string{"path", "moves"},
	func(s *Server, a *placeArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		if e.Kind != editor.Board {
			return nil, &toolError{msg: "place works in boards"}
		}
		var out, placed []string
		fail := func(err error) error {
			return &toolError{msg: err.Error(), output: nonNil(out), hint: undoHint, extra: map[string]any{"placed": nonNil(placed)}}
		}
		for _, m := range a.Moves {
			if err := checkCoords(m.X, m.Y); err != nil {
				return nil, fail(err)
			}
			el, ok := e.Element(m.Name)
			if !ok {
				return nil, fail(notFound("element", m.Name, partNames(e)))
			}
			cmds := []string{"MOVE " + quote(el.Name) + " " + at(e, m.X, m.Y) + ";"}
			if m.Rotation != nil {
				cmds = append(cmds, "ROTATE ="+rotWord(*m.Rotation, el.Side == "bottom")+" "+quote(el.Name)+";")
			}
			switch m.Side {
			case "", el.Side:
			case "top", "bottom":
				cmds = append(cmds, "MIRROR "+quote(el.Name)+";")
			default:
				return nil, fail(fmt.Errorf("side must be top or bottom"))
			}
			for _, c := range cmds {
				o, err := s.exec(d, c)
				out = append(out, o...)
				if err != nil {
					return nil, fail(fmt.Errorf("%s: %v", el.Name, err))
				}
			}
			// The element is where it was asked to be, or the move failed
			// (a locked element does not move, and says nothing).
			now, _ := e.Element(el.Name)
			wantSide := m.Side
			if wantSide == "" {
				wantSide = el.Side
			}
			okRot := m.Rotation == nil || math.Abs(math.Mod(now.Rotation-*m.Rotation, 360)) < 1e-6 ||
				math.Abs(math.Abs(math.Mod(now.Rotation-*m.Rotation, 360))-360) < 1e-6
			if math.Abs(now.X-m.X) > 1e-3 || math.Abs(now.Y-m.Y) > 1e-3 || now.Side != wantSide || !okRot {
				why := fmt.Sprintf("%s did not go where asked: it is at (%g %g), rotation %g, %s", el.Name, now.X, now.Y, now.Rotation, now.Side)
				te := fail(fmt.Errorf("%s", why)).(*toolError)
				if now.Locked {
					te.msg = el.Name + " is locked and was not moved"
					te.hint = "unlock it first: run LOCK -" + el.Name + ";"
				}
				return nil, te
			}
			placed = append(placed, el.Name)
		}
		o, err := s.exec(d, "RATSNEST;")
		out = append(out, o...)
		if err != nil {
			return nil, fail(err)
		}
		var res []editor.ElementInfo
		warnings := []string{}
		for _, n := range placed {
			el, _ := e.Element(n)
			el.Pads = nil
			res = append(res, el)
			warnings = append(warnings, overlapWarnings(e, n)...)
		}
		if o := outsideOutline(e, placed); len(o) > 0 {
			warnings = append(warnings, "outside the board outline (layer 20): "+strings.Join(o, ", "))
		}
		return map[string]any{"placed": res, "airwires": e.Summary().Airwires, "warnings": warnings, "output": nonNil(out)}, nil
	})

func outsideOutline(e *editor.Editor, names []string) []string { return e.OutsideOutline(names) }
