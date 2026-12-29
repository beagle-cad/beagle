package editor

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("NET", func(e *Editor) Command { return &netCmd{} })
	register("BUS", func(e *Editor) Command { return &netCmd{bus: true} })
	register("JUNCTION", func(e *Editor) Command { return &junctionCmd{} })
	register("LABEL", func(e *Editor) Command { return &labelCmd{} })
}

// --- Net geometry helpers ---------------------------------------------------------

// netWire is a wire of a net or bus segment on the current sheet.
type netWire struct {
	owner any // *eagle.Net or *eagle.Bus
	seg   *eagle.Segment
	w     *eagle.Wire
}

func (e *Editor) netWires(bus bool) []netWire {
	sh := e.sheet()
	var out []netWire
	if sh == nil {
		return nil
	}
	add := func(owner any, segs []*eagle.Segment) {
		for _, s := range segs {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok {
					out = append(out, netWire{owner, s, w})
				}
			}
		}
	}
	if bus {
		if sh.Busses != nil {
			for _, b := range sh.Busses.Buses {
				add(b, b.Segments)
			}
		}
	} else if sh.Nets != nil {
		for _, n := range sh.Nets.Nets {
			add(n, n.Segments)
		}
	}
	return out
}

// onWire reports whether p lies on a straight wire: at an end (end=true)
// or strictly inside.
func onWire(w *eagle.Wire, p geom.Pt) (hit, end bool) {
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	if a.Eq(p, 1e-6) || b.Eq(p, 1e-6) {
		return true, true
	}
	if w.Curve != 0 {
		return false, false
	}
	d := b.Sub(a)
	l := d.Len()
	if l == 0 {
		return false, false
	}
	if math.Abs(d.Cross(p.Sub(a)))/l > 1e-6 {
		return false, false
	}
	t := d.Dot(p.Sub(a)) / (l * l)
	return t > 0 && t < 1, false
}

// wireAt finds a net (or bus) wire through p, preferring a wire end.
func (e *Editor) wireAt(p geom.Pt, bus bool, skip *eagle.Wire) (netWire, bool, bool) {
	var best netWire
	found, atEnd := false, false
	for _, nw := range e.netWires(bus) {
		if nw.w == skip {
			continue
		}
		if hit, end := onWire(nw.w, p); hit {
			if !found || (end && !atEnd) {
				best, found, atEnd = nw, true, end
			}
		}
	}
	return best, found, atEnd
}

// pinHit is a pin of a placed gate.
type pinHit struct {
	part, gate, pin string
	at              geom.Pt
}

// pinAt finds a pin within tol of p on the current sheet.
func (e *Editor) pinAt(p geom.Pt, tol float64) (pinHit, bool) {
	sh := e.sheet()
	if sh == nil || sh.Instances == nil {
		return e.portAt(p, tol) // ports of module instances connect like pins
	}
	best, bd := pinHit{}, math.Inf(1)
	for _, in := range sh.Instances.Instances {
		for _, c := range e.instancePins(in) {
			if d := c.at.Dist(p); d <= tol+1e-9 && d < bd {
				best, bd = pinHit{in.Part, in.Gate, c.name, c.at}, d
			}
		}
	}
	if ph, ok := e.portAt(p, tol); ok && ph.at.Dist(p) < bd {
		return ph, true
	}
	return best, !math.IsInf(bd, 1)
}

func hasPinref(s *eagle.Segment, h pinHit) bool {
	for _, it := range s.Items {
		if pr, ok := it.(*eagle.Pinref); ok && pr.Part == h.part && pr.Gate == h.gate && pr.Pin == h.pin {
			return true
		}
	}
	return false
}

func addPinref(s *eagle.Segment, h pinHit) {
	if inst, ok := isPortHit(h); ok {
		addPortref(s, inst, h.pin)
		return
	}
	if hasPinref(s, h) {
		return
	}
	pr := eagle.NewPinref()
	pr.Part, pr.Gate, pr.Pin = h.part, h.gate, h.pin
	s.Items = append(s.Items, pr)
}

// isSupplyPin reports whether a pin's direction is supply.
func (e *Editor) isSupplyPin(h pinHit) bool {
	p := e.partByName(h.part)
	return p != nil && e.pinDirection(p, h.gate, h.pin) == "sup"
}

// pinSegment returns the net segment on the current sheet that references
// a pin (or nil).
func (e *Editor) pinSegment(h pinHit) *eagle.Segment {
	sh := e.sheet()
	if sh == nil || sh.Nets == nil {
		return nil
	}
	for _, n := range sh.Nets.Nets {
		for _, s := range n.Segments {
			if hasPinref(s, h) {
				return s
			}
		}
	}
	return nil
}

// connectPins connects the pins of an instance just placed or moved, as
// Eagle does: a pin on another part's pin connects the two (a new net,
// named after a supply pin among them), and a pin on a net wire joins its
// net (splitting the wire, with a junction, when the pin is not at an end;
// a supply pin gives the net its name).
func (e *Editor) connectPins(in *eagle.Instance) {
	sh := e.sheet()
	if e.Kind != Schematic || sh == nil || sh.Instances == nil {
		return
	}
	for _, c := range e.instancePins(in) {
		h := pinHit{in.Part, in.Gate, c.name, c.at}
		if e.pinSegment(h) != nil {
			continue
		}
		if nw, ok, atEnd := e.wireAt(c.at, false, nil); ok {
			// Eagle's order: the pinref, then the wire's second half and
			// the junction.
			addPinref(nw.seg, h)
			if !atEnd {
				nw.seg.Items = append(nw.seg.Items, splitWire(nw.w, c.at))
				addJunction(nw.seg, c.at)
			}
			// A supply pin names the net (Eagle's MOVE help), if the user
			// agrees.
			if n, ok := nw.owner.(*eagle.Net); ok && e.collectSupply && e.isSupplyPin(h) && !strings.EqualFold(n.Name, h.pin) {
				e.supplyAsks = append(e.supplyAsks, supplyAsk{seg: nw.seg, owner: nw.owner, h: h, net: n.Name})
			} else if ok && !e.previewing && e.isSupplyPin(h) && !strings.EqualFold(n.Name, h.pin) {
				q := fmt.Sprintf("Rename net segment '%s' by supply pin '%s'?", n.Name, h.pin)
				switch e.ask(Question{Text: q, Options: []string{"Yes", "No"}}, 0) {
				case -1:
					e.askPending = true
					return
				case 0:
					(&netCmd{seg: nw.seg, owner: nw.owner}).supplyName(e, h)
				}
			}
			continue
		}
		for _, other := range sh.Instances.Instances {
			if other == in {
				continue
			}
			for _, oc := range e.instancePins(other) {
				if !oc.at.Eq(c.at, 1e-6) {
					continue
				}
				oh := pinHit{other.Part, other.Gate, oc.name, oc.at}
				seg := e.pinSegment(oh)
				if seg == nil {
					name := ""
					for _, x := range []pinHit{h, oh} {
						if e.isSupplyPin(x) {
							name = x.pin
						}
					}
					seg = e.newNetSegment(91, name)
					addPinref(seg, oh)
				}
				addPinref(seg, h)
			}
		}
	}
}

// supplyAsk is a supply pin MOVE dropped on a net of another name.
type supplyAsk struct {
	seg   *eagle.Segment
	owner any
	h     pinHit
	net   string
}

// askSupplyNames asks, after a move, whether each supply pin dropped on a
// net renames it (Eagle 9.6.1: "Rename net segment 'N$15' by
// supply pin 'GND'?" with Yes, No and Cancel). Yes renames the net (in an
// operation of its own); No and Cancel keep its name, the pin connected
// and the part where it was dropped. A UI asks once the input is over
// (LaterAsker); without one, as ask does.
func (e *Editor) askSupplyNames(asks []supplyAsk) {
	if len(asks) == 0 {
		return
	}
	a := asks[0]
	q := Question{Text: fmt.Sprintf("Rename net segment '%s' by supply pin '%s'?", a.net, a.h.pin),
		Options: []string{"Yes", "No"}, Cancel: true}
	done := func(choice int) error {
		switch choice {
		case 0:
			e.Change()
			(&netCmd{seg: a.seg, owner: a.owner}).supplyName(e, a.h)
		case -1:
			return nil // Cancel: no more questions
		}
		e.askSupplyNames(asks[1:])
		return nil
	}
	if la, ok := e.UI.(LaterAsker); ok && e.settings().Confirm() == "OFF" {
		// (SET CONFIRM answers it at once: ask.)
		la.AskLater(q, done)
		return
	}
	done(e.ask(q, 0))
}

func addJunction(s *eagle.Segment, p geom.Pt) {
	for _, it := range s.Items {
		if j, ok := it.(*eagle.Junction); ok && pt(j.X, j.Y).Eq(p, 1e-6) {
			return
		}
	}
	j := eagle.NewJunction()
	j.X, j.Y = coord(p.X), coord(p.Y)
	s.Items = append(s.Items, j)
}

// splitWire splits w at p: w keeps the first half; the second half is
// returned (not yet added).
func splitWire(w *eagle.Wire, p geom.Pt) *eagle.Wire {
	n := eagle.Clone(w)
	w.X2, w.Y2 = coord(p.X), coord(p.Y)
	n.X1, n.Y1 = coord(p.X), coord(p.Y)
	return n
}

// snapLength is SET SNAP_LENGTH (default 20 mil), used to snap net ends
// to pins.
func (e *Editor) snapLength() float64 {
	if v := e.settings().Option("SNAP_LENGTH"); v != "" {
		if n, err := command.ParseNumber(v); err == nil {
			return e.ToMM(n)
		}
	}
	return 0.508
}

// --- NET / BUS --------------------------------------------------------------------

type netCmd struct {
	// stop ends the command after the click (Eagle: BUS's error about
	// nets connected to the bus leaves no command).
	stop    bool
	bus     bool
	name    string
	have    bool
	last    geom.Pt
	curve   float64 // of the wire being added (a mitered bend's arc)
	seg     *eagle.Segment
	owner   any
	prev    *eagle.Wire
	pending []geom.Pt // junctions to add after the next wire
	// legs, legsEnd: the wires and end point of the segment being added;
	// endPinDone: the pin at its end is referenced already.
	legs       int
	legsEnd    geom.Pt
	endPinDone bool
	busPort    *pinHit // a bus port to reference after the next wire
	fresh      bool    // seg is a new net made by this command
}

func (c *netCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.String {
		c.name = t.Text
		return true, nil
	}
	if t.Kind == command.Word && c.name == "" && !c.have {
		if _, err := lookupCommand(t.Text); err != nil {
			c.name = t.Text
			return true, nil
		}
	}
	return false, nil
}

func (c *netCmd) layer() int {
	if c.bus {
		return 92
	}
	return 91
}

func (c *netCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Schematic {
		return fmt.Errorf("%s: only in a schematic", map[bool]string{false: "NET", true: "BUS"}[c.bus])
	}
	if cl.Right {
		e.Params.Bend = nextBend(e.Params.Bend, cl.Shift) // as LINE's
		return nil
	}
	p := cl.At
	if !c.bus {
		if h, ok := e.pinAt(p, e.snapLength()); ok {
			p = h.at
		}
	}
	if !c.have {
		c.have, c.last = true, p
		return nil
	}
	if p.Eq(c.last, 1e-9) {
		c.reset()
		return nil
	}
	if c.bus {
		if err := e.busNetConflict(c, c.last, p); err != nil {
			c.reset()
			c.stop = true
			return err
		}
	}
	steps := e.chainPath(c.last, p)
	e.Change()
	ended := false
	prev := c.last
	// A bent segment goes in as one: a pin at its end is referenced before
	// its first wire, a junction at its start after its last, as in Eagle.
	c.legs, c.legsEnd, c.endPinDone = len(steps), p, false
	defer func() { c.legs = 0 }()
	for i, s := range steps {
		if s.P.Eq(prev, 1e-9) {
			continue
		}
		c.curve = s.Curve
		if c.addWire(e, prev, s.P, i+1 == len(steps)) {
			ended = true
		}
		c.curve = 0
		prev = s.P
	}
	e.commitBend(c.last, steps)
	c.last = p
	if ended && e.settings().onOff("AUTO_END_NET", true) {
		c.reset()
	}
	return nil
}

// begin starts the segment the first wire belongs to: an existing net
// wire at a (joining it, splitting it when a is inside), or a new segment
// (with the pin at a).
func (c *netCmd) begin(e *Editor, a geom.Pt) {
	if nw, ok, atEnd := e.wireAt(a, c.bus, nil); ok {
		c.seg, c.owner = nw.seg, nw.owner
		c.renameJoined(e)
		if !atEnd {
			second := splitWire(nw.w, a)
			c.seg.Items = append(c.seg.Items, second)
			c.pending = append(c.pending, a)
		} else if e.wireEndsAt(c.seg, a) >= 2 {
			c.pending = append(c.pending, a)
		}
		return
	}
	c.seg = e.newNetSegment(c.layer(), c.name)
	c.owner = e.segmentOwner(c.seg)
	c.fresh = true
	if !c.bus {
		if h, ok := e.pinAt(a, 1e-6); ok {
			c.refPin(e, h)
		}
	} else if h, ok := e.busPortAt(a); ok {
		c.busPort = &h // a bus port: referenced after the first wire
	}
}

// refPin references a pin in the segment being drawn. A pin another
// segment references already cannot be in two nets: the two segments
// become one (absorb).
func (c *netCmd) refPin(e *Editor, h pinHit) {
	if ps := e.pinSegment(h); ps != nil && ps != c.seg {
		c.absorb(e, ps)
		return
	}
	addPinref(c.seg, h)
	c.supplyName(e, h)
}

// mergeQuestion is Eagle's question when NET with a name touches a net of
// another name ("Merge net segment 'A' into given net 'B'?": Yes, No,
// Cancel; tools/parity net-through-pin2, net-end-on-pin,
// net-end-on-net). Yes, also what a script gets, gives the segment
// the name given.
func (c *netCmd) mergeQuestion(e *Editor, from string) bool {
	q := fmt.Sprintf("Merge net segment '%s' into given net '%s'?", from, c.name)
	return e.ask(Question{Text: q, Options: []string{"Yes", "No"}, Enter: 0, Cancel: true}, 0) == 0
}

// renameJoined is for a net drawn from a wire of another net: with a name
// given that differs, the segment joined moves into the net of that name
// when the user agrees.
func (c *netCmd) renameJoined(e *Editor) {
	n, ok := c.owner.(*eagle.Net)
	if !ok || c.bus || c.name == "" || strings.EqualFold(n.Name, c.name) {
		return
	}
	if !c.mergeQuestion(e, n.Name) {
		return
	}
	sh := e.sheet()
	n.Segments = removeSegment(n.Segments, c.seg)
	if len(n.Segments) == 0 {
		dropNet(sh, n)
	}
	to := netOnSheet(sh, c.name)
	if to == nil {
		to = eagle.NewNet()
		to.Name, to.Class = c.name, n.Class
		sh.Nets.Nets = append(sh.Nets.Nets, to)
	}
	to.Segments = append(to.Segments, c.seg)
	c.owner = to
}

func dropNet(sh *eagle.Sheet, n *eagle.Net) {
	for i, x := range sh.Nets.Nets {
		if x == n {
			sh.Nets.Nets = append(sh.Nets.Nets[:i], sh.Nets.Nets[i+1:]...)
			return
		}
	}
}

// absorb makes one segment of the segment being drawn and ps, which
// references a pin the new wire connects to; ps's items come first. With
// a name given and the user's Yes the result is in the given net;
// otherwise it stays ps's net.
func (c *netCmd) absorb(e *Editor, ps *eagle.Segment) {
	n1, ok1 := c.owner.(*eagle.Net)
	n2, ok2 := e.segmentOwner(ps).(*eagle.Net)
	if !ok1 || !ok2 {
		return
	}
	sh := e.sheet()
	if n1 != n2 && c.name != "" && !strings.EqualFold(n2.Name, c.name) && c.mergeQuestion(e, n2.Name) {
		c.seg.Items = append(append([]eagle.Elem{}, ps.Items...), c.seg.Items...)
		n2.Segments = removeSegment(n2.Segments, ps)
		if len(n2.Segments) == 0 {
			dropNet(sh, n2)
		}
		return
	}
	ps.Items = append(ps.Items, c.seg.Items...)
	n1.Segments = removeSegment(n1.Segments, c.seg)
	if len(n1.Segments) == 0 && n1 != n2 {
		dropNet(sh, n1)
	}
	c.seg, c.owner, c.fresh = ps, n2, false
}

// wireEndsAt counts the wire ends of a segment at p.
func (e *Editor) wireEndsAt(s *eagle.Segment, p geom.Pt) int {
	n := 0
	for _, it := range s.Items {
		if w, ok := it.(*eagle.Wire); ok {
			if pt(w.X1, w.Y1).Eq(p, 1e-6) {
				n++
			}
			if pt(w.X2, w.Y2).Eq(p, 1e-6) {
				n++
			}
		}
	}
	return n
}

func (e *Editor) segmentOwner(s *eagle.Segment) any {
	sh := e.sheet()
	if sh.Nets != nil {
		for _, n := range sh.Nets.Nets {
			for _, x := range n.Segments {
				if x == s {
					return n
				}
			}
		}
	}
	if sh.Busses != nil {
		for _, b := range sh.Busses.Buses {
			for _, x := range b.Segments {
				if x == s {
					return b
				}
			}
		}
	}
	return nil
}

// addWire adds one wire of the net; for the last wire of a click, a pin
// or another net at its end is connected. It reports whether the net
// ended there (on a pin or a net).
func (c *netCmd) addWire(e *Editor, a, b geom.Pt, last bool) bool {
	if c.seg == nil && !c.bus && last && c.name == "" {
		// A first wire that ends on another net joins that net: no new
		// net is made (Eagle gives out no number for it).
		if _, onA, _ := e.wireAt(a, false, nil); !onA {
			if nw, ok, _ := e.wireAt(b, false, nil); ok {
				c.seg, c.owner = nw.seg, nw.owner
				if h, ok := e.pinAt(a, 1e-6); ok {
					c.refPin(e, h)
				}
			}
		}
	}
	if c.seg == nil {
		c.begin(e, a)
	}
	// Pins whose connection point lies on the wire connect there: the
	// wire is split at each of them and a junction marks the point.
	if !c.bus {
		if mid := e.pinsOnSegment(a, b); len(mid) > 0 {
			if last {
				if h, ok := e.pinAt(b, 1e-6); ok {
					c.refPin(e, h)
				}
			}
			// Each pin's junction follows the wire that leaves it (Eagle's
			// order in the file: tools/parity net-through-pin).
			prev := a
			for i, h := range mid {
				c.addWire1(e, prev, h.at, false)
				if i > 0 {
					addJunction(c.seg, prev)
				}
				c.refPin(e, h)
				c.prev = nil
				prev = h.at
			}
			ended := c.addWire1(e, prev, b, last)
			addJunction(c.seg, prev)
			return ended
		}
	}
	return c.addWire1(e, a, b, last)
}

func (c *netCmd) addWire1(e *Editor, a, b geom.Pt, last bool) bool {
	w := eagle.NewWire()
	w.X1, w.Y1, w.X2, w.Y2 = coord(a.X), coord(a.Y), coord(b.X), coord(b.Y)
	w.Layer = c.layer()
	w.Style = e.Params.Style // the parameter toolbar's Style:, as Eagle's NET
	w.Curve = roundCurve(c.curve)
	w.Width = e.Params.NetWidth
	if c.bus {
		w.Width = e.Params.BusWidth
	}
	ended := false
	var after []geom.Pt
	var join *netWire // another segment the wire ended on
	if c.legs > 1 && !last && !c.bus && !c.endPinDone {
		if h, ok := e.pinAt(c.legsEnd, 1e-6); ok {
			c.refPin(e, h)
		}
		c.endPinDone = true
	}
	if last {
		if h, ok := e.pinAt(b, 1e-6); ok && !c.bus {
			if !c.endPinDone {
				c.refPin(e, h)
			}
			ended = true
		} else if h, ok := e.busPortAt(b); ok && c.bus {
			c.busPort = &h // a bus port: referenced after the wire
			ended = true
		} else if nw, ok, atEnd := e.wireAt(b, c.bus, c.prev); ok && !(c.prev != nil && nw.w == c.prev) {
			if nw.seg != c.seg {
				n1, _ := c.owner.(*eagle.Net)
				n2, _ := nw.owner.(*eagle.Net)
				if c.fresh && n1 != nil && n2 != nil && n1 != n2 && strings.HasPrefix(n1.Name, "N$") {
					// A new unnamed net ending on another (named or not):
					// the one ended on stays, with its items first (Eagle;
					// tools/parity pkg-chgpkg-wire: a net from C1 to GND).
					e.mergeSegments(nw.seg, nw.owner, c.seg, c.owner)
					c.seg, c.owner = nw.seg, nw.owner
				} else {
					e.mergeSegments(c.seg, c.owner, nw.seg, nw.owner)
				}
				join = &nw
			}
			if !atEnd {
				second := splitWire(nw.w, b)
				c.seg.Items = append(c.seg.Items, second)
				after = append(after, b)
			} else if e.wireEndsAt(c.seg, b) >= 2 {
				after = append(after, b)
			}
			ended = true
		}
	}
	if w.Curve != 0 || !e.extendCollinear(c.prev, a, b, w.Layer, w.Width, w.Style) {
		c.seg.Items = append(c.seg.Items, w)
		c.prev = w
	}
	if c.busPort != nil {
		addPinref(c.seg, *c.busPort)
		c.busPort = nil
	}
	if join != nil {
		if e.settings().Optimizing() {
			// The joint at b straightens like any other.
			e.optimizeWhere(func(p geom.Pt) bool { return p.Eq(b, 1e-6) })
		}
	}
	if last {
		for _, p := range c.pending {
			addJunction(c.seg, p)
		}
		c.pending = nil
	}
	for _, p := range after {
		addJunction(c.seg, p)
	}
	return ended
}

// mergeSegments moves the items of segment s2 into s1. When s2 belongs to
// another net (or bus), that net's other segments join s1's net, keeping
// a user-given name over a generated one (N$...).
func (e *Editor) mergeSegments(s1 *eagle.Segment, o1 any, s2 *eagle.Segment, o2 any) {
	s1.Items = append(s1.Items, s2.Items...)
	sh := e.sheet()
	switch n1 := o1.(type) {
	case *eagle.Net:
		n2, _ := o2.(*eagle.Net)
		if n2 == nil {
			return
		}
		n2.Segments = removeSegment(n2.Segments, s2)
		if n2 == n1 {
			return
		}
		if strings.HasPrefix(n1.Name, "N$") && !strings.HasPrefix(n2.Name, "N$") {
			n1.Name = n2.Name
		}
		n1.Segments = append(n1.Segments, n2.Segments...)
		n2.Segments = nil
		for i, n := range sh.Nets.Nets {
			if n == n2 {
				sh.Nets.Nets = append(sh.Nets.Nets[:i], sh.Nets.Nets[i+1:]...)
				break
			}
		}
	case *eagle.Bus:
		b2, _ := o2.(*eagle.Bus)
		if b2 == nil {
			return
		}
		b2.Segments = removeSegment(b2.Segments, s2)
		if b2 == n1 {
			return
		}
		n1.Segments = append(n1.Segments, b2.Segments...)
		for i, b := range sh.Busses.Buses {
			if b == b2 {
				sh.Busses.Buses = append(sh.Busses.Buses[:i], sh.Busses.Buses[i+1:]...)
				break
			}
		}
	}
}

func removeSegment(segs []*eagle.Segment, s *eagle.Segment) []*eagle.Segment {
	for i, x := range segs {
		if x == s {
			return append(segs[:i], segs[i+1:]...)
		}
	}
	return segs
}

func (c *netCmd) reset() {
	c.have, c.seg, c.owner, c.prev, c.pending, c.busPort, c.fresh = false, nil, nil, nil, nil, nil, false
}

func (c *netCmd) End(e *Editor) error { c.reset(); c.name = ""; return nil }
func (c *netCmd) Cancel(e *Editor)    { c.reset() }

func (c *netCmd) Preview(e *Editor, at geom.Pt) Preview {
	if !c.have {
		return Preview{}
	}
	return Preview{Lines: [][]geom.Pt{stepPts(c.last, e.chainPath(c.last, at))}}
}

// --- JUNCTION ---------------------------------------------------------------------

type junctionCmd struct{}

func (c *junctionCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }

func (c *junctionCmd) Click(e *Editor, cl Click) error {
	nw, ok, atEnd := e.wireAt(cl.At, false, nil)
	if !ok {
		return fmt.Errorf("No net selected!")
	}
	e.Change()
	addJunction(nw.seg, cl.At)
	if !atEnd {
		nw.seg.Items = append(nw.seg.Items, splitWire(nw.w, cl.At))
	}
	return nil
}

func (c *junctionCmd) End(e *Editor) error { return nil }

// --- LABEL ------------------------------------------------------------------------

type labelCmd struct {
	xref bool
	rot  eagle.Rotation
	seg  *eagle.Segment
}

func (c *labelCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word {
		return false, nil
	}
	if strings.EqualFold(t.Text, "XREF") {
		c.xref = true
		return true, nil
	}
	if r, ok := rotationParam(t); ok {
		c.rot = r
		return true, nil
	}
	return false, nil
}

func (c *labelCmd) Click(e *Editor, cl Click) error {
	if c.seg == nil {
		h, ok := e.Pick(cl.Pos, func(r Ref) bool {
			w, isWire := r.Obj.(*eagle.Wire)
			return isWire && r.Seg != nil && (w.Layer == 91 || w.Layer == 92)
		})
		if !ok {
			return nil
		}
		c.seg = h.Seg
		return nil
	}
	if cl.Right {
		c.rot.Angle = geom.NormDeg(c.rot.Angle + 90)
		return nil
	}
	e.Change()
	l := eagle.NewLabel()
	l.X, l.Y = coord(cl.At.X), coord(cl.At.Y)
	l.Size = e.Params.TextSize
	l.Layer = 95
	l.Rot = c.rot
	l.Xref = c.xref
	if e.Params.Font != "" && e.Params.Font != "proportional" {
		l.Font = e.Params.Font
	}
	c.seg.Items = append(c.seg.Items, l)
	c.seg = nil
	return nil
}

func (c *labelCmd) End(e *Editor) error { c.seg = nil; return nil }

// dedupe drops consecutive repeated points.
func dedupe(pts []geom.Pt) []geom.Pt {
	out := pts[:0]
	for i, p := range pts {
		if i > 0 && p.Eq(out[len(out)-1], 1e-9) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// supplyName gives the net the name of a supply pin it connects to (a
// supply symbol defines its net's name); an existing net of that name on
// the sheet takes over the segment.
func (c *netCmd) supplyName(e *Editor, h pinHit) {
	n, ok := c.owner.(*eagle.Net)
	if !ok {
		return
	}
	p := e.partByName(h.part)
	if p == nil || e.pinDirection(p, h.gate, h.pin) != "sup" || strings.EqualFold(n.Name, h.pin) {
		return
	}
	sh := e.sheet()
	if ex := netOnSheet(sh, h.pin); ex != nil && ex != n {
		n.Segments = removeSegment(n.Segments, c.seg)
		ex.Segments = append(ex.Segments, c.seg)
		if len(n.Segments) == 0 {
			for i, x := range sh.Nets.Nets {
				if x == n {
					sh.Nets.Nets = append(sh.Nets.Nets[:i], sh.Nets.Nets[i+1:]...)
					break
				}
			}
		}
		c.owner = ex
		return
	}
	n.Name = h.pin
}

// hasWires reports whether a segment still has wires; segments without
// wires (only pinrefs, labels or junctions) are removed.
func hasWires(s *eagle.Segment) bool {
	for _, it := range s.Items {
		if _, ok := it.(*eagle.Wire); ok {
			return true
		}
	}
	return false
}

// splitSegment splits a segment whose wires no longer form one connected
// piece (after a wire was deleted). The first piece stays in the segment;
// the others become new segments right after it. Pinrefs, junctions and
// labels go with the piece they touch.
func (e *Editor) splitSegment(segs *[]*eagle.Segment, s *eagle.Segment) {
	var wires []*eagle.Wire
	for _, it := range s.Items {
		if w, ok := it.(*eagle.Wire); ok {
			wires = append(wires, w)
		}
	}
	if len(wires) < 2 {
		return
	}
	parent := make([]int, len(wires))
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	ends := func(w *eagle.Wire) [2]geom.Pt { return [2]geom.Pt{pt(w.X1, w.Y1), pt(w.X2, w.Y2)} }
	for i := range wires {
		for j := i + 1; j < len(wires); j++ {
			a, b := ends(wires[i]), ends(wires[j])
			if a[0].Eq(b[0], 1e-6) || a[0].Eq(b[1], 1e-6) || a[1].Eq(b[0], 1e-6) || a[1].Eq(b[1], 1e-6) {
				parent[find(i)] = find(j)
			}
		}
	}
	comp := map[*eagle.Wire]int{}
	order := []int{}
	seen := map[int]int{}
	for i, w := range wires {
		r := find(i)
		if _, ok := seen[r]; !ok {
			seen[r] = len(order)
			order = append(order, r)
		}
		comp[w] = seen[r]
	}
	if len(order) < 2 {
		return
	}
	// Which piece does a point belong to (a wire end at it, or nearest)?
	pieceAt := func(p geom.Pt) int {
		best, bd := 0, math.Inf(1)
		for _, w := range wires {
			for _, q := range ends(w) {
				if d := q.Dist(p); d < bd {
					best, bd = comp[w], d
				}
			}
		}
		return best
	}
	pieces := make([][]eagle.Elem, len(order))
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			pieces[comp[o]] = append(pieces[comp[o]], it)
		case *eagle.Junction:
			k := pieceAt(pt(o.X, o.Y))
			pieces[k] = append(pieces[k], it)
		case *eagle.Label:
			k := pieceAt(pt(o.X, o.Y))
			pieces[k] = append(pieces[k], it)
		case *eagle.Pinref:
			k := 0
			if p, ok := e.pinrefPos(o); ok {
				k = pieceAt(p)
			}
			pieces[k] = append(pieces[k], it)
		case *eagle.Portref:
			k := 0
			if p, ok := e.portrefPos(o); ok {
				k = pieceAt(p)
			}
			pieces[k] = append(pieces[k], it)
		default:
			pieces[0] = append(pieces[0], it)
		}
	}
	s.Items = pieces[0]
	var extra []*eagle.Segment
	for _, p := range pieces[1:] {
		ns := eagle.NewSegment()
		ns.Items = p
		extra = append(extra, ns)
	}
	for i, x := range *segs {
		if x == s {
			rest := append(extra, (*segs)[i+1:]...)
			*segs = append((*segs)[:i+1], rest...)
			return
		}
	}
}

// pinrefPos returns the position of a pinref's pin on the current sheet.
func (e *Editor) pinrefPos(pr *eagle.Pinref) (geom.Pt, bool) {
	sh := e.sheet()
	if sh == nil || sh.Instances == nil {
		return geom.Pt{}, false
	}
	for _, in := range sh.Instances.Instances {
		if in.Part != pr.Part || in.Gate != pr.Gate {
			continue
		}
		for _, c := range e.instancePins(in) {
			if c.name == pr.Pin {
				return c.at, true
			}
		}
	}
	return geom.Pt{}, false
}

// pinsOnSegment returns the pins whose connection points lie strictly
// inside the straight line a-b, ordered from a to b.
func (e *Editor) pinsOnSegment(a, b geom.Pt) []pinHit {
	sh := e.sheet()
	if sh == nil {
		return nil
	}
	w := &eagle.Wire{X1: coord(a.X), Y1: coord(a.Y), X2: coord(b.X), Y2: coord(b.Y)}
	out := e.portsOnSegment(a, b)
	if sh.Instances == nil {
		sort.Slice(out, func(i, j int) bool { return out[i].at.Dist(a) < out[j].at.Dist(a) })
		return out
	}
	for _, in := range sh.Instances.Instances {
		for _, c := range e.instancePins(in) {
			if hit, end := onWire(w, c.at); hit && !end {
				out = append(out, pinHit{in.Part, in.Gate, c.name, c.at})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].at.Dist(a) < out[j].at.Dist(a) })
	return out
}

// busNetConflict: a bus wire may not touch a net that is not one of the
// bus's members (Eagle's Error for a BUS started on a net).
func (e *Editor) busNetConflict(c *netCmd, pts ...geom.Pt) error {
	name := c.name
	if b, ok := c.owner.(*eagle.Bus); ok && name == "" {
		name = b.Name
	}
	members := map[string]bool{}
	if name != "" {
		for _, m := range busMembers(name) {
			members[strings.ToUpper(m)] = true
		}
	}
	for _, p := range pts {
		if nw, ok, _ := e.wireAt(p, false, nil); ok {
			if n, isNet := nw.owner.(*eagle.Net); isNet && !members[strings.ToUpper(n.Name)] {
				return fmt.Errorf("You cannot have nets physically connected to the bus that are not part of the bus specification\nYou must rename these nets, or remove their connection to this bus.")
			}
		}
	}
	return nil
}
