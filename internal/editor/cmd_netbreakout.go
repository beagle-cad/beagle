package editor

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"beagle/internal/autoroute"
	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// Eagle 9.6.1's commands behind the context menus' Breakout Pins, Breakout
// Bus and Make Bus, and REROUTE. The prompts and the choices in the dialogs
// are Eagle's; the nets and tracks are made by Beagle's own breakout and
// quick router, and their geometry may differ from Eagle's.

func init() {
	register("NETBREAKOUT", func(e *Editor) Command { return &netBreakoutCmd{} })
	register("BREAKOUTSNG", func(e *Editor) Command { return &breakoutBusCmd{pick: pickOne} })
	register("BREAKOUTSEL", func(e *Editor) Command { return &breakoutBusCmd{pick: pickSome} })
	register("REROUTE", func(e *Editor) Command { return &rerouteCmd{} })
	// Started as BUS with the name (Editor.start).
	register("BUSFROMSEL", func(e *Editor) Command { return &rerouteCmd{} })
}

// --- NETBREAKOUT -------------------------------------------------------------

// NetBreakoutAsker is implemented by UIs with Eagle's Breakout Pins dialog
// (Pin names, Unique, Custom Label with Auto-increment numeric suffix, Min.
// Wire Length in grid units); NETBREAKOUT typed without options opens it.
type NetBreakoutAsker interface {
	AskNetBreakout(done func(opts NetBreakoutOptions) error)
}

// NetBreakoutOptions are the Breakout Pins dialog's choices.
type NetBreakoutOptions struct {
	Naming   string // "pin", "unique" or "label"
	Label    string
	AutoIncr bool
	Length   int // wire length in grid units (0: as long as the name)
}

// Text is the options as NETBREAKOUT's parameters.
func (o NetBreakoutOptions) Text() string {
	var parts []string
	switch o.Naming {
	case "pin":
		parts = append(parts, "PIN")
	case "unique":
		parts = append(parts, "UNIQUE")
	default:
		parts = append(parts, "'"+strings.ReplaceAll(o.Label, "'", "''")+"'")
	}
	if o.AutoIncr {
		parts = append(parts, "AUTOINCR")
	}
	if o.Length > 0 {
		parts = append(parts, fmt.Sprintf("LENGTH=%d", o.Length))
	}
	return strings.Join(parts, " ")
}

// netBreakoutCmd is NETBREAKOUT [PIN|UNIQUE|'label'] [AUTOINCR] [LENGTH=n] •..:
// a net stub with a label from each unconnected pin clicked (a gate's name
// typed: all its unconnected pins).
type netBreakoutCmd struct {
	opts NetBreakoutOptions
	set  bool
	next int // the auto-increment counter
}

var lengthOpt = regexp.MustCompile(`^(?i)LENGTH=(\d+)$`)

func (c *netBreakoutCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.String {
		c.opts.Naming, c.opts.Label, c.set = "label", t.Text, true
		return true, c.checkLabel()
	}
	if t.Kind != command.Word {
		return false, nil
	}
	switch u := upper(t.Text); {
	case u == "PIN":
		c.opts.Naming, c.set = "pin", true
	case u == "UNIQUE":
		c.opts.Naming, c.set = "unique", true
	case u == "AUTOINCR":
		c.opts.AutoIncr = true
		return true, c.checkLabel()
	case lengthOpt.MatchString(u):
		n, _ := strconv.Atoi(lengthOpt.FindStringSubmatch(u)[1])
		if n < 3 || n > 50 {
			return true, errors.New("Length of wire must be a whole number between 3 and 50")
		}
		c.opts.Length = n
	default:
		// A gate's name: every free pin of it.
		if gr, ok := e.findGate(t.Text); ok && gr.in != nil && e.instanceOnSheet(gr.in) {
			if !c.set {
				c.opts.Naming, c.set = "pin", true
			}
			return true, c.breakout(e, gr.in, e.gatePins(gr.in))
		}
		return false, nil
	}
	return true, nil
}

var trailingNumber = regexp.MustCompile(`^(.*?)(\d+)$`)

func (c *netBreakoutCmd) checkLabel() error {
	if c.opts.AutoIncr && c.opts.Naming == "label" {
		m := trailingNumber.FindStringSubmatch(c.opts.Label)
		if m == nil {
			return errors.New("Custom label value must end with a whole number when auto-increment is enabled")
		}
		c.next, _ = strconv.Atoi(m[2])
	}
	return nil
}

// ask opens the dialog when no option was given; it reports whether it did.
func (c *netBreakoutCmd) ask(e *Editor) bool {
	if c.set {
		return false
	}
	a, ok := e.UI.(NetBreakoutAsker)
	if !ok {
		c.opts.Naming, c.set = "pin", true
		return false
	}
	a.AskNetBreakout(func(o NetBreakoutOptions) error {
		c.opts, c.set = o, true
		return c.checkLabel()
	})
	return true
}

func (c *netBreakoutCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Schematic {
		return errors.New("This command can only be used in schematic!")
	}
	if c.ask(e) {
		return nil
	}
	// A pin's end clicked takes that pin; anything else, a part's body too,
	// is Eagle's "You must select part pins".
	var in *eagle.Instance
	var sel []gatePin
	if sh := e.sheet(); sh != nil && sh.Instances != nil {
		best := e.GridStep(false) / 2
		for _, x := range sh.Instances.Instances {
			for _, p := range e.gatePins(x) {
				if d := p.at.Dist(cl.At); d <= best {
					best, in, sel = d, x, []gatePin{p}
				}
			}
		}
	}
	if in == nil {
		return errors.New("You must select part pins")
	}
	return c.breakout(e, in, sel)
}

// breakout puts a net stub with a label on each of pins that is free.
func (c *netBreakoutCmd) breakout(e *Editor, in *eagle.Instance, sel []gatePin) error {
	var free []gatePin
	for _, p := range sel {
		if !e.pinConnected(in.Part, in.Gate, p.name) {
			free = append(free, p)
		}
	}
	if len(free) == 0 {
		return errors.New("Can only add nets on unconnected pins")
	}
	e.Change()
	g := e.GridStep(false)
	multi := false
	if p := e.partByName(in.Part); p != nil {
		if _, ds, _ := e.partDeviceset(p); ds != nil && ds.Gates != nil {
			multi = len(ds.Gates.Gates) > 1
		}
	}
	for _, p := range free {
		var net string
		switch c.opts.Naming {
		case "unique":
			net = in.Part + "_" + pinBase(p.name)
			if multi {
				net = in.Part + "_" + in.Gate + "_" + pinBase(p.name)
			}
		case "label":
			net = c.opts.Label
			if c.opts.AutoIncr {
				m := trailingNumber.FindStringSubmatch(c.opts.Label)
				net = m[1] + strconv.Itoa(c.next)
				c.next++
			}
		default:
			net = pinBase(p.name)
		}
		net = upper(net)
		// As long as the name needs, at least the minimum and two steps
		// (Eagle: I1 and IC1_A_I1 with 5 are both 7 grid steps long;
		// IC1_A_O without a minimum 6).
		length := e.stubLength(net)
		if c.opts.Naming == "label" && c.opts.AutoIncr {
			// Two steps more with Auto-increment (Eagle: SIG1..SIG3 6
			// steps, SIG1 alone 4; X1, X2 5, X alone 3).
			length += 2 * g
		}
		if c.opts.Length > 0 {
			length = math.Max(length, float64(c.opts.Length+2)*g)
		}
		end := p.at.Add(p.out.Scale(length))
		seg := e.newNetSegment(91, net)
		addPinref(seg, pinHit{in.Part, in.Gate, p.name, p.at})
		seg.Items = append(seg.Items, e.breakoutWire(p.at, end))
		seg.Items = append(seg.Items, e.breakoutLabel(end.Sub(p.out.Scale(g)), p.out))
	}
	return nil
}

func (c *netBreakoutCmd) End(e *Editor) error {
	if e.Kind != Schematic {
		return errors.New("This command can only be used in schematic!")
	}
	c.ask(e)
	return nil
}

// --- BREAKOUTSNG, BREAKOUTSEL --------------------------------------------------

// BusMemberChooser is implemented by UIs that let the user pick a bus's
// nets: one (BREAKOUTSNG) or several in Eagle's Breakout Bus dialog
// (Available, Selected, > < >> <<; BREAKOUTSEL).
type BusMemberChooser interface {
	ChooseBusMembers(members []string, several bool, done func([]string) error)
}

const (
	pickOne  = 1
	pickSome = 2
)

// choose asks for the members to break out once the bus is clicked; it
// reports whether it asked (the next click then places them).
func (c *breakoutBusCmd) choose(e *Editor) bool {
	if c.pick == 0 || len(c.only) > 0 || c.bus == nil {
		return false
	}
	ch, ok := e.UI.(BusMemberChooser)
	if !ok {
		return false
	}
	members := busMembers(c.bus.Name)
	if len(members) == 0 {
		c.reset()
		e.msg("This bus is empty and has no members, therefore bus breakout is not possible.  Set the bus specification via the NAME or INFO command before breaking out nets.")
		return true
	}
	ch.ChooseBusMembers(members, c.pick == pickSome, func(sel []string) error {
		if len(sel) == 0 {
			c.reset()
			return nil
		}
		c.only = sel
		return nil
	})
	return true
}

// --- BUSFROMSEL ----------------------------------------------------------------

// busFromSelection is the bus name BUSFROMSEL gives the selected nets (the
// group's, in drawing order); BUS then draws it (Eagle: "Left-click to start
// bus wire", the context menu's Make Bus on +5V names the bus +5V).
func (e *Editor) busFromSelection() (string, error) {
	var names []string
	seen := map[string]bool{}
	for _, g := range e.Group {
		if n, ok := g.Owner.(*eagle.Net); ok && !seen[upper(n.Name)] {
			seen[upper(n.Name)] = true
			names = append(names, n.Name)
		}
	}
	if len(names) == 0 {
		return "", errors.New("BUSFROMSEL: select (GROUP) the nets for the bus first")
	}
	return strings.Join(names, ","), nil
}

// --- REROUTE ---------------------------------------------------------------------

// rerouteCmd is REROUTE •..: the tracks from the device, wire or pad clicked
// to the next contact, via or branching are taken up and laid again on the
// same layer (Eagle: "Left-click on device, wire, or pad to reroute
// connected wire paths on same layer"; what can't be laid again is left as
// an airwire, as Eagle's).
type rerouteCmd struct{}

func (c *rerouteCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	r, ok := e.findByName(t.Text)
	if !ok {
		return false, nil
	}
	return true, e.reroute(r, geom.Pt{}, false)
}

func (c *rerouteCmd) Click(e *Editor, cl Click) error {
	h, ok := e.Pick(cl.Pos, func(r Ref) bool {
		if r.Kind == RElement {
			return true
		}
		w, isWire := r.Obj.(*eagle.Wire)
		_, inSig := r.Owner.(*eagle.Signal)
		return isWire && inSig && w.Layer >= 1 && w.Layer <= 16
	})
	if !ok {
		return nil
	}
	return e.reroute(h.Ref, cl.At, true)
}

func (c *rerouteCmd) End(e *Editor) error { return nil }

func (e *Editor) reroute(r Ref, at geom.Pt, clicked bool) error {
	if e.Kind != Board {
		return errors.New("The Reroute command can only be used in a board!")
	}
	type chain struct {
		s     *eagle.Signal
		wires []*eagle.Wire
		ends  []geom.Pt
	}
	var chains []chain
	taken := map[*eagle.Wire]bool{}
	add := func(s *eagle.Signal, w *eagle.Wire, device *geom.Pt) {
		if taken[w] {
			return
		}
		ws, ends := e.wireChain(s, w)
		if len(ws) == 0 || len(ends) != 2 {
			return
		}
		if device != nil && ends[0].Eq(*device, 1e-6) {
			// Laid from the far end to the device's pad, as Eagle's (a
			// stub to a via comes back the other way round).
			ends[0], ends[1] = ends[1], ends[0]
		}
		for _, x := range ws {
			taken[x] = true
		}
		chains = append(chains, chain{s, ws, ends})
	}
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		add(r.Owner.(*eagle.Signal), o, nil)
	case *eagle.Element:
		for _, c := range e.partConn(o) {
			for _, s := range e.File.Drawing.Board.Signals.Signals {
				for _, it := range s.Items {
					if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 &&
						(pt(w.X1, w.Y1).Eq(c.at, 1e-6) || pt(w.X2, w.Y2).Eq(c.at, 1e-6)) {
						at := c.at
						add(s, w, &at)
					}
				}
			}
		}
	}
	if len(chains) == 0 {
		return nil
	}
	e.Change()
	for _, ch := range chains {
		layer := ch.wires[0].Layer
		drop := map[*eagle.Wire]bool{}
		for _, w := range ch.wires {
			drop[w] = true
		}
		var keep []eagle.Elem
		for _, it := range ch.s.Items {
			if w, ok := it.(*eagle.Wire); !ok || !drop[w] {
				keep = append(keep, it)
			}
		}
		width := ch.wires[0].Width.MM()
		ch.s.Items = keep
		e.updateAirwires()
		if !e.hasDimension() {
			// No board outline: Eagle takes the tracks up and lays none,
			// even with a straight way free.
			continue
		}
		_, err := e.quickTry(autoroute.QuickOptions{
			Conns:  []autoroute.QuickConn{{Signal: ch.s.Name, From: ch.ends[0], To: ch.ends[1], Strict: true}},
			Layer:  layer,
			Layers: []int{layer},
			Width:  width,
		})
		if err != nil {
			return err
		}
	}
	e.ratsDirty = true
	return nil
}

// hasDimension reports whether the board has an outline: something on
// layer 20 Dimension, drawn in the board or in an element's footprint.
func (e *Editor) hasDimension() bool {
	b := e.File.Drawing.Board
	if b == nil {
		return false
	}
	on20 := func(items []eagle.Elem) bool {
		for _, it := range items {
			switch o := it.(type) {
			case *eagle.Wire:
				if o.Layer == 20 {
					return true
				}
			case *eagle.Circle:
				if o.Layer == 20 {
					return true
				}
			case *eagle.Rectangle:
				if o.Layer == 20 {
					return true
				}
			case *eagle.Polygon:
				if o.Layer == 20 {
					return true
				}
			}
		}
		return false
	}
	if b.Plain != nil && on20(b.Plain.Items) {
		return true
	}
	if b.Elements != nil {
		for _, el := range b.Elements.Elements {
			if p := e.elementPackage(el); p != nil && on20(p.Items) {
				return true
			}
		}
	}
	return false
}
