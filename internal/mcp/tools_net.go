package mcp

import (
	"fmt"
	"sort"
	"strings"

	"beagle/internal/editor"
)

// onlyLayers runs f with only the given layers shown, so that clicks in
// commands can pick nothing else, and shows the drawing's own layers
// again afterwards.
func (s *Server) onlyLayers(d *doc, layers string, f func() error) ([]string, error) {
	var shown []string
	for _, l := range d.ed.LayerList() {
		if l.Visible {
			shown = append(shown, fmt.Sprint(l.Number))
		}
	}
	out, err := s.exec(d, "DISPLAY NONE "+layers+";")
	if err != nil {
		return out, err
	}
	ferr := f()
	o, err := s.exec(d, "DISPLAY NONE "+strings.Join(shown, " ")+";")
	out = append(out, o...)
	if ferr != nil {
		return out, ferr
	}
	return out, err
}

// --- disconnect -----------------------------------------------------------------

type disconnectArgs struct {
	Path string   `json:"path"`
	Pins []pinArg `json:"pins"`
}

var disconnectTool = def("disconnect", "Take pins off their nets",
	"Removes pins from the nets they are on, in a schematic: the net wire (stub) and label connect drew at each "+
		"pin are deleted; the linked board follows. Use it to correct a wrong connection, then connect the pin "+
		"again. A pin joined to other pins by a drawn wire (not a stub) is not touched: the error gives the wire's "+
		"points for run DELETE.",
	false,
	map[string]any{
		"path": str("An open schematic."),
		"pins": array("The pins to disconnect.", object(map[string]any{
			"part": str("The part, e.g. U1."),
			"pin":  str("The symbol pin's name."),
			"pad":  str("Or the package pad's name."),
			"gate": str("The gate, when the pin name is on several gates."),
		}, "part")),
	}, []string{"path", "pins"},
	func(s *Server, a *disconnectArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		if e.Kind != editor.Schematic {
			hint := ""
			if e.Kind == editor.Board {
				hint = "disconnect in the schematic; in a board without one, run DELETE SIGNALS or RIPUP and SIGNAL again"
			}
			return nil, &toolError{msg: "disconnect works in schematics", hint: hint}
		}
		if len(a.Pins) == 0 {
			return nil, &toolError{msg: "no pins"}
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		// Check every pin first: nothing is deleted when one cannot be.
		type job struct {
			part string
			pin  editor.PinInfo
			seg  editor.NetSegment
		}
		var jobs []job
		var already []pinDone
		for _, p := range a.Pins {
			pi, err := resolvePin(e, p)
			if err != nil {
				return nil, err
			}
			part, _ := e.Part(p.Part)
			if pi.Net == "" {
				already = append(already, pinDone{Part: part.Name, Gate: pi.Gate, Pin: pi.Pin})
				continue
			}
			var seg *editor.NetSegment
			for _, sg := range e.NetSegments(pi.Net) {
				for _, q := range sg.Pins {
					if pinKey(q.Part, q.Gate, q.Pin) == pinKey(part.Name, pi.Gate, pi.Pin) {
						x := sg
						seg = &x
					}
				}
			}
			switch {
			case seg == nil:
				return nil, &toolError{msg: fmt.Sprintf("%s %s is on net %s, but not by a wire in this schematic", part.Name, pi.Pin, pi.Net)}
			case len(seg.Pins) > 1:
				var others, pts []string
				for _, q := range seg.Pins {
					if pinKey(q.Part, q.Gate, q.Pin) != pinKey(part.Name, pi.Gate, pi.Pin) {
						others = append(others, q.Part+" "+q.Pin)
					}
				}
				for _, w := range seg.Wires {
					pts = append(pts, fmt.Sprintf("(%gmm %gmm)", round3(w.X), round3(w.Y)))
				}
				hint := "pins that touch are joined without a wire: move one part away (run MOVE)"
				if len(pts) > 0 {
					hint = "delete the wires that should go with run, e.g. DELETE " + pts[0] + "; the segment's wires are at " + strings.Join(pts, " ")
				}
				return nil, &toolError{msg: fmt.Sprintf("%s %s shares a net segment with %s; nothing was changed", part.Name, pi.Pin, strings.Join(others, ", ")), hint: hint}
			case len(seg.Wires) == 0:
				return nil, &toolError{msg: fmt.Sprintf("%s %s is on net %s without a wire", part.Name, pi.Pin, pi.Net)}
			}
			jobs = append(jobs, job{part.Name, pi, *seg})
		}
		var out []string
		var done, failed []pinDone
		for _, j := range jobs {
			pd := pinDone{Part: j.part, Gate: j.pin.Gate, Pin: j.pin.Pin, Net: j.pin.Net}
			if j.seg.Sheet != e.Sheet+1 {
				o, err := s.exec(d, fmt.Sprintf("EDIT .s%d;", j.seg.Sheet))
				out = append(out, o...)
				if err != nil {
					pd.Why = err.Error()
					failed = append(failed, pd)
					continue
				}
			}
			// Only the nets' layer shown: the clicks pick the stub's wire.
			o, err := s.onlyLayers(d, "91", func() error {
				for _, w := range j.seg.Wires {
					o, err := s.exec(d, "DELETE "+at(e, w.X, w.Y)+";")
					out = append(out, o...)
					if err != nil {
						return err
					}
				}
				return nil
			})
			out = append(out, o...)
			if err != nil {
				pd.Why = err.Error()
				failed = append(failed, pd)
				continue
			}
			if now, _ := resolvePin(e, pinArg{Part: j.part, Gate: j.pin.Gate, Pin: j.pin.Pin}); now.Net != "" {
				pd.Why = "still on net " + now.Net
				failed = append(failed, pd)
				continue
			}
			done = append(done, pd)
		}
		r := map[string]any{"disconnected": nonNilDone(done), "already": nonNilDone(already), "failed": nonNilDone(failed), "output": nonNil(out)}
		if len(failed) > 0 {
			return nil, &toolError{msg: fmt.Sprintf("%d pins not disconnected", len(failed)), extra: r, hint: undoHint}
		}
		return r, nil
	})

// --- rename_net -----------------------------------------------------------------

type renameNetArgs struct {
	Path string `json:"path"`
	Net  string `json:"net"`
	Name string `json:"name"`
}

var renameNetTool = def("rename_net", "Rename a net",
	"Gives a net a new name everywhere: every segment on every sheet of a schematic (the linked board's signal "+
		"follows), or a signal of a board without a schematic. Renaming to the name of another net joins the two. "+
		"connect's labels show the new name.",
	false,
	map[string]any{
		"path": str("An open schematic, or a board without a schematic."),
		"net":  str("The net's present name, e.g. N$3."),
		"name": str("Its new name, e.g. CLK."),
	}, []string{"path", "net", "name"},
	func(s *Server, a *renameNetArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		if strings.TrimSpace(a.Name) == "" {
			return nil, &toolError{msg: "empty name"}
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		var out []string
		switch {
		case e.Kind == editor.Board && e.Pair != nil:
			return nil, &toolError{msg: "this board belongs to a schematic", hint: "rename the net in the schematic"}
		case e.Kind == editor.Board:
			sig, ok := e.Signal(a.Net)
			if !ok {
				return nil, notFound("signal", a.Net, names(e.Signals(), func(x editor.SignalInfo) string { return x.Name }))
			}
			pts := e.NetPoints(sig.Name)
			if len(pts) == 0 {
				return nil, &toolError{msg: "signal " + sig.Name + " has no track or airwire to pick it by"}
			}
			o, err := s.exec(d, "NAME "+quote(a.Name)+" "+at(e, pts[0].At.X, pts[0].At.Y)+";")
			out = append(out, o...)
			if err != nil {
				return nil, &toolError{msg: err.Error(), output: nonNil(out), hint: undoHint}
			}
			if _, still := e.Signal(a.Net); still && !strings.EqualFold(a.Net, a.Name) {
				return nil, &toolError{msg: "the signal kept its name", output: nonNil(out), hint: undoHint}
			}
			x, _ := e.Signal(a.Name)
			return map[string]any{"net": x, "output": nonNil(out)}, nil
		case e.Kind != editor.Schematic:
			return nil, &toolError{msg: "rename_net works in schematics and boards"}
		}
		old, ok := e.Net(a.Net)
		if !ok {
			return nil, notFound("net", a.Net, names(e.Nets(), func(x editor.NetInfo) string { return x.Name }))
		}
		if strings.EqualFold(old.Name, a.Name) {
			return map[string]any{"net": old, "output": []string{}}, nil
		}
		segs := e.NetSegments(old.Name)
		for _, sg := range segs {
			if len(sg.Wires) == 0 {
				return nil, &toolError{msg: "net " + old.Name + " has a segment without a wire (pins that touch); nothing was changed",
					hint: "move the touching parts apart first (run MOVE)"}
			}
		}
		// Each segment is renamed by a click on one of its wires; segments
		// already renamed carry the new name, so the net is read again
		// each time.
		for range segs {
			left := e.NetSegments(old.Name)
			if len(left) == 0 {
				break
			}
			sg := left[0]
			if sg.Sheet != e.Sheet+1 {
				o, err := s.exec(d, fmt.Sprintf("EDIT .s%d;", sg.Sheet))
				out = append(out, o...)
				if err != nil {
					return nil, &toolError{msg: err.Error(), output: nonNil(out), hint: undoHint}
				}
			}
			o, err := s.onlyLayers(d, "91", func() error {
				o, err := s.exec(d, "NAME "+quote(a.Name)+" "+at(e, sg.Wires[0].X, sg.Wires[0].Y)+";")
				out = append(out, o...)
				return err
			})
			out = append(out, o...)
			if err != nil {
				return nil, &toolError{msg: err.Error(), output: nonNil(out), hint: undoHint}
			}
		}
		if _, still := e.Net(old.Name); still {
			return nil, &toolError{msg: "part of net " + old.Name + " kept its name", output: nonNil(out), hint: undoHint}
		}
		now, _ := e.Net(a.Name)
		have := map[editor.PinRef]bool{}
		for _, p := range now.Pins {
			have[pinKey(p.Part, p.Gate, p.Pin)] = true
		}
		for _, p := range old.Pins {
			if !have[pinKey(p.Part, p.Gate, p.Pin)] {
				return nil, &toolError{msg: fmt.Sprintf("%s %s is not on %s after the rename", p.Part, p.Pin, now.Name), output: nonNil(out), hint: undoHint}
			}
		}
		return map[string]any{"net": now, "output": nonNil(out)}, nil
	})

// --- drawings -------------------------------------------------------------------

type drawingsArgs struct{}

var drawingsTool = def("drawings", "List the open drawings",
	"The drawings open in this session: path, kind, whether they have unsaved changes, the schematic or board "+
		"each is linked to, and whether the autorouter is running on it. Nothing is open at the start of a session.",
	true,
	map[string]any{}, nil,
	func(s *Server, a *drawingsArgs) (any, error) {
		type row struct {
			Path    string `json:"path"`
			Kind    string `json:"kind"`
			Dirty   bool   `json:"dirty"`
			Partner string `json:"partner,omitempty"`
			Linked  *bool  `json:"linked,omitempty"`
			Routing bool   `json:"routing,omitempty"`
		}
		rows := []row{}
		for _, d := range s.docs {
			r := row{Path: d.path, Kind: d.ed.Kind.String(), Dirty: d.ed.Dirty(), Routing: d.job != nil}
			if d.ed.Pair != nil {
				t := true
				r.Partner, r.Linked = d.ed.Pair.Path, &t
			} else if d.ed.Unlinked != nil {
				f := false
				r.Partner, r.Linked = d.ed.Unlinked.Path, &f
			}
			rows = append(rows, r)
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
		return map[string]any{"drawings": rows, "roots": s.opt.Roots}, nil
	})
