package editor

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("PINBREAKOUT", func(e *Editor) Command { return &pinBreakoutCmd{} })
	register("PINTOBUS", func(e *Editor) Command { return &pinToBusCmd{} })
	register("BREAKOUTBUS", func(e *Editor) Command { return &breakoutBusCmd{} })
}

// --- shared helpers --------------------------------------------------------------

// busMembers expands a bus name ("DATA:D[0..3],A,B") into its member nets.
func busMembers(name string) []string {
	if i := strings.IndexByte(name, ':'); i >= 0 {
		name = name[i+1:]
	}
	var out []string
	for _, part := range strings.Split(name, ",") {
		part = strings.TrimSpace(part)
		if m := busRange.FindStringSubmatch(part); m != nil && len(m[2]) <= 9 && len(m[3]) <= 9 {
			// Eagle's bus indices run from 0 to 511 (its manual); a
			// "range" beyond that is not expanded (D[0..70000000] would
			// make 70 million nets).
			a, _ := strconv.Atoi(m[2])
			b, _ := strconv.Atoi(m[3])
			if a > maxBusIndex || b > maxBusIndex {
				out = append(out, part)
				continue
			}
			step := 1
			if b < a {
				step = -1
			}
			for i := a; ; i += step {
				out = append(out, m[1]+strconv.Itoa(i))
				if i == b {
					break
				}
			}
			continue
		}
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// maxBusIndex is the highest index of a bus range (Eagle: 0..511).
const maxBusIndex = 511

var busRange = regexp.MustCompile(`^(.*)\[(\d+)\.\.(\d+)\]$`)

// gatePin is a pin of a placed gate with its world position and the
// direction pointing away from the symbol (along the pin, outwards).
type gatePin struct {
	name    string
	at, out geom.Pt
}

func (e *Editor) gatePins(in *eagle.Instance) []gatePin {
	sym := e.instanceSymbol(in)
	if sym == nil {
		return nil
	}
	t := geom.Placement(in.X.MM(), in.Y.MM(), in.Rot.Mirror, in.Rot.Angle)
	var out []gatePin
	for _, it := range sym.Items {
		p, ok := it.(*eagle.Pin)
		if !ok {
			continue
		}
		s, c := geom.SinCosDeg(p.Rot.Angle)
		d := t.ApplyVec(geom.Pt{X: -c, Y: -s})
		d = geom.Pt{X: math.Round(d.X), Y: math.Round(d.Y)}
		out = append(out, gatePin{p.Name, t.Apply(pt(p.X, p.Y)), d})
	}
	return out
}

// pinConnected reports whether a net on the sheet references the pin.
func (e *Editor) pinConnected(part, gate, pin string) bool {
	sh := e.sheet()
	if sh == nil || sh.Nets == nil {
		return false
	}
	for _, n := range sh.Nets.Nets {
		for _, s := range n.Segments {
			if hasPinref(s, pinHit{part: part, gate: gate, pin: pin}) {
				return true
			}
		}
	}
	return false
}

// breakoutWire makes a net wire from a to b.
func (e *Editor) breakoutWire(a, b geom.Pt) *eagle.Wire {
	w := eagle.NewWire()
	w.X1, w.Y1, w.X2, w.Y2 = coord(a.X), coord(a.Y), coord(b.X), coord(b.Y)
	w.Width = e.Params.NetWidth
	w.Layer = 91
	return w
}

// breakoutLabel makes the label of a net running in direction out; the
// text extends against that direction.
func (e *Editor) breakoutLabel(at, out geom.Pt) *eagle.Label {
	l := eagle.NewLabel()
	l.X, l.Y = coord(at.X), coord(at.Y)
	l.Size = e.Params.TextSize
	l.Layer = 95
	if e.Params.Font != "" && e.Params.Font != "proportional" {
		l.Font = e.Params.Font
	}
	if out.X == 0 {
		l.Rot = eagle.Rotation{Angle: 90}
	}
	if out.X > 0 || out.Y > 0 {
		l.Align = "bottom-right"
		e.addLabelAlignNote()
	}
	return l
}

// labelAlignNoteText is the compatibility note Eagle writes into
// schematics with aligned labels.
const labelAlignNoteText = "\nSince Version 9.0, EAGLE supports the align property for labels. \nLabels in schematic will not be understood with this version. Update EAGLE to the latest version \nfor full support of labels. \n"

// addLabelAlignNote adds the note about aligned labels if it is missing.
func (e *Editor) addLabelAlignNote() {
	x := e.File.Eagle
	for _, c := range []*eagle.Compatibility{x.Compatibility, x.Compatibility2} {
		if c == nil {
			continue
		}
		for _, n := range c.Notes {
			if n.Version == "9.0" && strings.Contains(n.Text, "align property for labels") {
				return
			}
		}
	}
	if x.Compatibility2 == nil {
		x.Compatibility2 = eagle.NewCompatibility()
	}
	x.Compatibility2.Notes = append(x.Compatibility2.Notes, &eagle.Note{Version: "9.0", Severity: "warning", Text: labelAlignNoteText})
}

// stubLength is the length of a net stub carrying a label with that name:
// one grid step plus the room the name needs.
func (e *Editor) stubLength(name string) float64 {
	g := e.GridStep(false)
	return float64(1+nameCells(name, e.Params.TextSize.MM(), g)) * g
}

// ContextBreakout serves the context menu of an object: the name of the
// gate for PINBREAKOUT and PINTOBUS ("" if h is no gate) and the members
// of the bus for BREAKOUTBUS (nil if h is no bus wire).
func (e *Editor) ContextBreakout(h Hit) (gate string, members []string) {
	if in, ok := h.Obj.(*eagle.Instance); ok && e.Kind == Schematic {
		gate = in.Part
		if p := e.partByName(in.Part); p != nil {
			gate = e.ercInstanceName(p, in.Gate)
		}
	}
	if b, ok := h.Owner.(*eagle.Bus); ok {
		members = busMembers(b.Name)
	}
	return gate, members
}

// --- PINBREAKOUT -----------------------------------------------------------------

// pinBreakoutCmd is PINBREAKOUT name type: a net stub from every free pin
// of a gate, named <part>_<gate>_<pin> (1), <pin> (2), N$n (3) or N$n
// without a label (4).
type pinBreakoutCmd struct {
	args []string
}

func (c *pinBreakoutCmd) Param(e *Editor, t command.Token) (bool, error) {
	if (t.Kind != command.Word && t.Kind != command.String) || len(c.args) >= 2 {
		return false, nil
	}
	c.args = append(c.args, t.Text)
	if len(c.args) < 2 {
		return true, nil
	}
	err := e.pinBreakout(c.args[0], c.args[1])
	c.args = nil
	return true, err
}

func (c *pinBreakoutCmd) Click(e *Editor, cl Click) error {
	return errors.New("PINBREAKOUT: give a part name and type")
}

func (c *pinBreakoutCmd) End(e *Editor) error {
	n := len(c.args)
	c.args = nil
	if n == 1 {
		return errors.New("PINBREAKOUT: missing type (1..4)")
	}
	return nil
}

func (e *Editor) pinBreakout(name, typ string) error {
	if e.Kind != Schematic {
		return errors.New("PINBREAKOUT: only in a schematic")
	}
	kind, err := strconv.Atoi(typ)
	if err != nil || kind < 1 || kind > 4 {
		return fmt.Errorf("PINBREAKOUT: bad type %q (1..4)", typ)
	}
	gr, ok := e.findGate(name)
	if !ok || gr.in == nil || !e.instanceOnSheet(gr.in) {
		return fmt.Errorf("PINBREAKOUT: unknown part %s", name)
	}
	in := gr.in
	multi := false
	if p := e.partByName(in.Part); p != nil {
		if _, ds, _ := e.partDeviceset(p); ds != nil && ds.Gates != nil {
			multi = len(ds.Gates.Gates) > 1
		}
	}
	g := e.GridStep(false)
	changed := false
	for _, p := range e.gatePins(in) {
		if e.pinConnected(in.Part, in.Gate, p.name) {
			continue
		}
		if !changed {
			e.Change()
			changed = true
		}
		var net, measure string
		switch kind {
		case 1:
			net = in.Part + "_" + pinBase(p.name)
			if multi {
				net = in.Part + "_" + in.Gate + "_" + pinBase(p.name)
			}
			measure = net
		case 2:
			net, measure = pinBase(p.name), pinBase(p.name)
		default:
			// Generated names get the room of a three-digit number.
			net, measure = e.nextName("N$"), "N$100"
		}
		end := p.at.Add(p.out.Scale(e.stubLength(measure)))
		seg := e.newNetSegment(91, net)
		addPinref(seg, pinHit{in.Part, in.Gate, p.name, p.at})
		seg.Items = append(seg.Items, e.breakoutWire(p.at, end))
		if kind != 4 {
			seg.Items = append(seg.Items, e.breakoutLabel(end.Sub(p.out.Scale(g)), p.out))
		}
	}
	return nil
}

// instanceOnSheet reports whether a gate is placed on the current sheet.
func (e *Editor) instanceOnSheet(in *eagle.Instance) bool {
	sh := e.sheet()
	if sh == nil || sh.Instances == nil {
		return false
	}
	for _, x := range sh.Instances.Instances {
		if x == in {
			return true
		}
	}
	return false
}

// --- PINTOBUS --------------------------------------------------------------------

// pinToBusCmd is PINTOBUS name: nets with labels from the pins of the
// named gate (and of the gates in the group) to the grouped busses that
// have members of the pins' names. A pin connects to every such bus in the
// direction it points, nearest first, if the bus runs across it
// (horizontal or vertical) one grid step to the side; the net ends with a
// 45 degree step onto the bus and gets a label at the bend.
type pinToBusCmd struct {
	name string
	have bool
}

func (c *pinToBusCmd) Param(e *Editor, t command.Token) (bool, error) {
	if (t.Kind != command.Word && t.Kind != command.String) || c.have {
		return false, nil
	}
	c.name, c.have = t.Text, true
	err := e.pinToBus(c.name)
	return true, err
}

func (c *pinToBusCmd) Click(e *Editor, cl Click) error {
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RInstance })
	if !ok {
		return nil
	}
	in := h.Obj.(*eagle.Instance)
	name := in.Part
	if p := e.partByName(in.Part); p != nil {
		name = e.ercInstanceName(p, in.Gate)
	}
	return e.pinToBus(name)
}

func (c *pinToBusCmd) End(e *Editor) error {
	c.name, c.have = "", false
	return nil
}

func (e *Editor) pinToBus(name string) error {
	if e.Kind != Schematic {
		return errors.New("PINTOBUS: only in a schematic")
	}
	sh := e.sheet()
	gr, ok := e.findGate(name)
	if !ok || gr.in == nil || !e.instanceOnSheet(gr.in) {
		return fmt.Errorf("PINTOBUS: unknown part %s", name)
	}
	// Grouped bus wires and parts.
	type busWire struct {
		bus *eagle.Bus
		w   *eagle.Wire
	}
	var wires []busWire
	gates := map[*eagle.Instance]bool{gr.in: true}
	for _, it := range e.Group {
		switch o := it.Obj.(type) {
		case *eagle.Wire:
			if b, ok := it.Owner.(*eagle.Bus); ok {
				wires = append(wires, busWire{b, o})
			}
		case *eagle.Instance:
			gates[o] = true
		}
	}
	if len(wires) == 0 {
		return errors.New("PINTOBUS: select (GROUP) the busses to connect to first")
	}
	g := e.GridStep(false)
	const eps = 1e-6
	type target struct {
		bend, onBus geom.Pt
		dist        float64
	}
	var skipped, unmatched []string
	changed := false
	for _, in := range sh.Instances.Instances {
		if !gates[in] {
			continue
		}
		made := 0
		for _, p := range e.gatePins(in) {
			pin := pinBase(p.name)
			best := map[*eagle.Bus]target{}
			for _, bw := range wires {
				if !hasMember(bw.bus.Name, pin) {
					continue
				}
				a, b := pt(bw.w.X1, bw.w.Y1), pt(bw.w.X2, bw.w.Y2)
				var t target
				if p.out.Y == 0 && p.out.X != 0 && math.Abs(a.X-b.X) < eps {
					d := (a.X - p.at.X) * p.out.X
					y := p.at.Y + g
					if d < g-eps || y < math.Min(a.Y, b.Y)-eps || y > math.Max(a.Y, b.Y)+eps {
						continue
					}
					t = target{geom.Pt{X: a.X - p.out.X*g, Y: p.at.Y}, geom.Pt{X: a.X, Y: y}, d}
				} else if p.out.X == 0 && p.out.Y != 0 && math.Abs(a.Y-b.Y) < eps {
					d := (a.Y - p.at.Y) * p.out.Y
					x := p.at.X - g
					if d < g-eps || x < math.Min(a.X, b.X)-eps || x > math.Max(a.X, b.X)+eps {
						continue
					}
					t = target{geom.Pt{X: p.at.X, Y: a.Y - p.out.Y*g}, geom.Pt{X: x, Y: a.Y}, d}
				} else {
					continue
				}
				if old, ok := best[bw.bus]; !ok || t.dist < old.dist {
					best[bw.bus] = t
				}
			}
			if len(best) == 0 {
				continue
			}
			if e.pinConnected(in.Part, in.Gate, p.name) {
				skipped = append(skipped, p.name)
				continue
			}
			// The busses are connected in drawing order.
			var ts []target
			for _, b := range sh.Busses.Buses {
				if t, ok := best[b]; ok {
					ts = append(ts, t)
				}
			}
			if !changed {
				e.Change()
				changed = true
			}
			seg := e.newNetSegment(91, pin)
			addPinref(seg, pinHit{in.Part, in.Gate, p.name, p.at})
			for k, t := range ts {
				if !t.bend.Eq(p.at, eps) {
					seg.Items = append(seg.Items, e.breakoutWire(p.at, t.bend))
				}
				if k > 0 {
					addJunction(seg, p.at)
				}
				seg.Items = append(seg.Items, e.breakoutWire(t.bend, t.onBus))
			}
			for _, t := range ts {
				seg.Items = append(seg.Items, e.breakoutLabel(t.bend, p.out))
			}
			made++
		}
		if made == 0 {
			if pp := e.partByName(in.Part); pp != nil {
				unmatched = append(unmatched, e.ercInstanceName(pp, in.Gate))
			}
		}
	}
	if len(skipped) > 0 {
		e.msg("PINTOBUS: pins %s skipped: they are already connected to nets", strings.Join(skipped, ", "))
	}
	if len(unmatched) > 0 {
		return fmt.Errorf("PINTOBUS: no new connections for %s (pin names must match bus members)", strings.Join(unmatched, ", "))
	}
	return nil
}

func hasMember(bus, net string) bool { return memberIndex(bus, net) >= 0 }

// memberIndex is the position of a net among a bus's members (-1 if it is
// not one).
func memberIndex(bus, net string) int {
	for i, m := range busMembers(bus) {
		if strings.EqualFold(m, net) {
			return i
		}
	}
	return -1
}

// --- BREAKOUTBUS -------------------------------------------------------------------

// breakoutBusCmd is BREAKOUTBUS [member..] • [•]: nets with labels for the
// members of the bus clicked first (all, or those named), one grid step
// apart along the bus starting at the click. Each net leaves the bus with
// a 45 degree step and runs straight away from it: down from a
// horizontal bus, right from a vertical one, or toward the second click,
// which also sets how far they run. With Shift the second click keeps the
// shape and moves it along the bus. A semicolon after the first click
// places the nets in their default shape.
type breakoutBusCmd struct {
	pick int // BREAKOUTSNG, BREAKOUTSEL: the nets are chosen once the bus is clicked
	only []string
	bus  *eagle.Bus
	w    *eagle.Wire
	at   geom.Pt
	// BREAKOUTSEL: the second click (where the nets go; Eagle opens the
	// Breakout Bus dialog there), then the click placing the group.
	where *Click
}

func (c *breakoutBusCmd) Param(e *Editor, t command.Token) (bool, error) {
	if (t.Kind != command.Word && t.Kind != command.String) || c.bus != nil {
		return false, nil
	}
	c.only = append(c.only, t.Text)
	return true, nil
}

func (c *breakoutBusCmd) Click(e *Editor, cl Click) error {
	if c.bus == nil {
		nw, ok, _ := e.wireAt(cl.At, true, nil)
		if !ok {
			return nil
		}
		b, isBus := nw.owner.(*eagle.Bus)
		if !isBus {
			return nil
		}
		c.bus, c.w, c.at = b, nw.w, cl.At
		if c.pick != pickSome {
			c.choose(e)
		}
		return nil
	}
	if c.pick == pickSome && c.where == nil {
		w := cl
		c.where = &w
		c.choose(e)
		return nil
	}
	if c.pick != 0 && len(c.only) == 0 && e.choosesMembers() {
		return nil // the nets are still being chosen
	}
	err := e.breakoutBus(c, &cl)
	c.reset()
	return err
}

func (c *breakoutBusCmd) reset() { c.bus, c.w, c.only, c.where = nil, nil, nil, nil }

// choosesMembers reports whether the UI picks a bus's nets (BREAKOUTSNG,
// BREAKOUTSEL); in a script those break out all of them, as BREAKOUTBUS.
func (e *Editor) choosesMembers() bool {
	_, ok := e.UI.(BusMemberChooser)
	return ok
}

func (c *breakoutBusCmd) Cancel(e *Editor) { c.reset() }

func (c *breakoutBusCmd) busy() bool { return c.bus != nil }

func (c *breakoutBusCmd) End(e *Editor) error {
	var err error
	if c.bus != nil && (c.pick == 0 || len(c.only) > 0 || !e.choosesMembers()) {
		err = e.breakoutBus(c, c.where)
	}
	c.reset()
	return err
}

func (e *Editor) breakoutBus(c *breakoutBusCmd, place *Click) error {
	members := busMembers(c.bus.Name)
	if len(c.only) > 0 {
		var sel []string
		for _, m := range members {
			for _, o := range c.only {
				if strings.EqualFold(m, o) {
					sel = append(sel, m)
					break
				}
			}
		}
		if len(sel) == 0 {
			return fmt.Errorf("BREAKOUTBUS: bus %s has no member %s", c.bus.Name, strings.Join(c.only, ", "))
		}
		members = sel
	}
	g := e.GridStep(false)
	a, b := pt(c.w.X1, c.w.Y1), pt(c.w.X2, c.w.Y2)
	vertical := math.Abs(a.X-b.X) < 1e-6
	// along: spacing direction on the bus; out: direction away from it;
	// diag: the 45 degree step.
	along, out := geom.Pt{X: 1}, geom.Pt{Y: -1}
	if vertical {
		along, out = geom.Pt{Y: -1}, geom.Pt{X: 1}
	}
	start := c.at
	reach := math.NaN() // distance of the net ends from the bus
	if place != nil {
		d := place.At.Sub(c.at)
		if place.Shift {
			start = start.Add(along.Scale(d.X*along.X + d.Y*along.Y))
		} else {
			perp := d.X*out.X + d.Y*out.Y
			if perp < 0 {
				out = out.Scale(-1)
				perp = -perp
			}
			if perp > g+1e-6 {
				reach = perp
			}
		}
	}
	diag := out.Sub(along).Scale(g)
	// Placed by the second click (Eagle 9.6.1: "Left-click to place
	// group"): the nets' straight legs stand one step apart with the
	// last at the click, each joined to its point on the bus by a slant two
	// steps deep, and run to the click's distance from the bus.
	placed := place != nil && !place.Shift && !math.IsNaN(reach) && reach > 2*g+1e-6
	var shift float64
	if placed {
		shift = place.At.Sub(start).Dot(along) - float64(len(members)-1)*g
	}
	e.Change()
	for i, m := range members {
		p := start.Add(along.Scale(float64(i) * g))
		bend := p.Add(diag)
		end := bend.Add(out.Scale(e.stubLength(m)))
		if !math.IsNaN(reach) {
			end = bend.Add(out.Scale(reach - g))
		}
		if placed {
			bend = p.Add(out.Scale(2 * g)).Add(along.Scale(shift))
			end = bend.Add(out.Scale(reach - 2*g))
		}
		seg := e.newNetSegment(91, m)
		seg.Items = append(seg.Items, e.breakoutWire(p, bend), e.breakoutWire(bend, end))
		seg.Items = append(seg.Items, e.breakoutLabel(end.Sub(out.Scale(g)), out))
	}
	return nil
}

// LibraryObject is the library and the name of the library object a
// context menu's Open / Copy entries act on: kind "pac" (an element's
// footprint), "sym" (an instance's symbol) or "dev" (its device set);
// ok false when the object has none.
func (e *Editor) LibraryObject(h Hit, kind string) (lib, name string, ok bool) {
	switch o := h.Obj.(type) {
	case *eagle.Element:
		if kind == "pac" {
			return o.Library, o.Package, true
		}
	case *eagle.Instance:
		p := e.partByName(o.Part)
		if p == nil {
			return "", "", false
		}
		switch kind {
		case "dev":
			return p.Library, p.Deviceset, true
		case "sym":
			if _, ds, _ := e.partDeviceset(p); ds != nil && ds.Gates != nil {
				for _, g := range ds.Gates.Gates {
					if g.Name == o.Gate {
						return p.Library, g.Symbol, true
					}
				}
			}
		}
	}
	return "", "", false
}

// DeleteWhole deletes an object outright (the context menu's "Delete:
// Polygon": Eagle removes the whole polygon, not the corner DELETE takes at
// an edge).
func (e *Editor) DeleteWhole(r Ref) error {
	if err := e.canDelete(r); err != nil {
		return err
	}
	e.Change()
	e.deleteRef(r)
	e.endOp()
	return nil
}
