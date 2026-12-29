package editor

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

func init() {
	register("ERC", func(e *Editor) Command { return &ercCmd{} })
	register("ERRORS", func(e *Editor) Command { return &errorsCmd{} })
}

// Severity of a check message.
type Severity int

const (
	SevConsistency Severity = iota
	SevError
	SevWarning
)

func (s Severity) String() string {
	return [...]string{"Consistency", "Error", "Warning"}[s]
}

// Message is one finding of ERC or DRC.
type Message struct {
	Severity Severity
	Text     string
	At       geom.Pt
	Sheet    int // schematic sheet (0-based)
	// Module is the module whose sheet the message is on ("" for the
	// main schematic).
	Module    string
	Processed bool

	// DRC only.
	Kind     string // the error's type: Clearance, Airwire, Overlap, ...
	Desc     string // the description without the layer
	Layer    int
	Area     geom.Shape // the violating area
	Sig      string     // signature for approvals
	Approved bool
}

// ErrorsUI is implemented by UIs with an error browser.
type ErrorsUI interface {
	ShowErrors(e *Editor)
}

// Errors returns the messages of the last check.
func (e *Editor) Errors() []Message { return e.errors }

// SetProcessed marks a message as processed (no indicator in the drawing).
func (e *Editor) SetProcessed(i int, v bool) {
	if i >= 0 && i < len(e.errors) {
		e.errors[i].Processed = v
	}
}

type ercCmd struct{}

func (c *ercCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }
func (c *ercCmd) Click(e *Editor, cl Click) error                { return nil }
func (c *ercCmd) End(e *Editor) error {
	if e.Kind == Board && e.Pair != nil && e.Pair.Kind == Schematic {
		// From the board, as Eagle: the schematic's ERC, its window in
		// front with the errors.
		s := e.Pair
		s.errors = s.ERC()
		if a, ok := e.UI.(Application); ok {
			if sh, ok := a.(interface{ ShowEditor(*Editor) }); ok {
				sh.ShowEditor(s)
			}
		}
		s.showErrors()
		return nil
	}
	if e.Kind != Schematic {
		return fmt.Errorf("The Erc command can only be used with a schematic!")
	}
	e.errors = e.ERC()
	e.showErrors()
	return nil
}

type errorsCmd struct{ clear bool }

func (c *errorsCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && strings.EqualFold(t.Text, "CLEAR") {
		c.clear = true
		return true, nil
	}
	return false, nil
}
func (c *errorsCmd) Click(e *Editor, cl Click) error { return nil }
func (c *errorsCmd) End(e *Editor) error {
	if c.clear {
		e.errors = nil
		c.clear = false
		return nil
	}
	if e.errors == nil {
		switch e.Kind {
		case Schematic:
			e.errors = e.ERC()
		case Board:
			e.errors = e.DRC()
		}
	}
	e.showErrors()
	return nil
}

func (e *Editor) showErrors() {
	if u, ok := e.UI.(ErrorsUI); ok {
		u.ShowErrors(e)
		return
	}
	var b strings.Builder
	for _, m := range e.errors {
		fmt.Fprintf(&b, "%s: %s\n", m.Severity, m.Text)
	}
	if b.Len() == 0 {
		b.WriteString("No errors.")
	}
	e.UI.Info(b.String())
}

// ercPin is a pin with its connection.
type ercPin struct {
	part, gate, pin, dir string
	inst                 string  // the instance as Eagle names it in messages
	at                   geom.Pt // the connection point
	end                  geom.Pt // the other end of the pin's line
	sheet                int
	port                 bool // a port of a module instance
	modulePort           bool // a port of the module being checked (no position)
	gatePins             int  // pins of the gate's symbol
}

func (p ercPin) String() string {
	return fmt.Sprintf("%s %s %s", p.part, p.gate, p.pin)
}

// ercWire is a net wire on a sheet.
type ercWire struct {
	a, b geom.Pt
	net  string // the net's name
	seg  int    // the segment, numbered across the sheet
}

// ercSeg is a net segment on a sheet.
type ercSeg struct {
	sheet     int
	net, name string // the net's key (upper case) and name
	wires     []ercWire
	pins      []ercPin // the pins on this sheet
	juncs     []geom.Pt
	labeled   bool
	sup       bool // has a supply pin
}

// ercNet is a net with everything connected to it, across sheets.
type ercNet struct {
	name     string
	pins     []ercPin // pins and ports, in file order
	at       geom.Pt  // the middle of its first wire
	sheet    int
	hasWires bool
}

// ERC checks the schematic as Eagle does: pin directions on each net,
// unconnected pins, power pins without supply, nets with fewer than two
// pins, wires and pins drawn over each other, parts without value, and the
// consistency with the board.
func (e *Editor) ERC() []Message {
	defer func() { e.ercScenes = nil }()
	return e.markERCApprovals(e.ercMessages())
}

// ercMessages are the ERC's messages (see ERC).
func (e *Editor) ercMessages() []Message {
	if msgs, ok := e.hierERC(); ok {
		return msgs // the main schematic and each module on its own
	}
	var msgs []Message
	add := func(s Severity, at geom.Pt, sheet int, format string, a ...any) {
		msgs = append(msgs, Message{Severity: s, Text: fmt.Sprintf(format, a...), At: at, Sheet: sheet})
	}
	s := e.File.Drawing.Schematic
	if s.Sheets == nil {
		return nil
	}
	saved := e.Sheet
	defer func() { e.Sheet = saved }()
	// Placed pins with their positions, and the sheet pins by sheet.
	pinPos := map[[3]string]ercPin{}
	sheetPins := make([][]ercPin, len(s.Sheets.Sheets))
	placed := map[[2]string]bool{}
	firstInst := map[string]ercPin{} // a part's first instance (origin)
	for si, sh := range s.Sheets.Sheets {
		e.Sheet = si
		if sh.Instances == nil {
			continue
		}
		for _, in := range sh.Instances.Instances {
			p := e.partByName(in.Part)
			if p == nil {
				continue
			}
			placed[[2]string{in.Part, in.Gate}] = true
			if _, ok := firstInst[in.Part]; !ok {
				firstInst[in.Part] = ercPin{at: pt(in.X, in.Y), sheet: si}
			}
			pins := e.ercInstancePins(in)
			for _, c := range pins {
				ep := ercPin{part: in.Part, gate: in.Gate, pin: c.name, dir: e.pinDirection(p, in.Gate, c.name), inst: e.ercInstanceName(p, in.Gate), at: c.at, end: c.end, sheet: si, gatePins: len(pins)}
				pinPos[[3]string{in.Part, in.Gate, c.name}] = ep
				sheetPins[si] = append(sheetPins[si], ep)
			}
		}
	}
	// Nets by name across sheets, with their wires and junctions by sheet.
	nets := map[string]*ercNet{}
	var order []string
	connected := map[[3]string]bool{}
	netOf := map[[3]string]string{} // pin -> net (upper case)
	sheetWires := make([][]ercWire, len(s.Sheets.Sheets))
	type sheetNet struct {
		sheet int
		net   string
	}
	junctions := map[sheetNet][]geom.Pt{}
	segPoints := map[sheetNet][]geom.Pt{} // wire ends and pins, for junctions
	segNo := 0
	var segs []*ercSeg
	for si, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			key := strings.ToUpper(n.Name)
			ni := nets[key]
			if ni == nil {
				ni = &ercNet{name: n.Name, sheet: si}
				nets[key] = ni
				order = append(order, key)
			}
			sn := sheetNet{si, key}
			for _, seg := range n.Segments {
				segNo++
				cs := &ercSeg{sheet: si, net: key, name: n.Name}
				segs = append(segs, cs)
				for _, it := range seg.Items {
					switch o := it.(type) {
					case *eagle.Pinref:
						k := [3]string{o.Part, o.Gate, o.Pin}
						connected[k] = true
						netOf[k] = key
						if p, ok := pinPos[k]; ok {
							ni.pins = append(ni.pins, p)
							if p.sheet == si {
								segPoints[sn] = append(segPoints[sn], p.at)
								cs.pins = append(cs.pins, p)
								cs.sup = cs.sup || p.dir == "sup"
							}
						}
					case *eagle.Portref:
						// Ports of module instances count as pins.
						if p, ok := e.ercPortref(o, si); ok {
							ni.pins = append(ni.pins, p)
							segPoints[sn] = append(segPoints[sn], p.at)
						}
					case *eagle.Junction:
						junctions[sn] = append(junctions[sn], pt(o.X, o.Y))
						cs.juncs = append(cs.juncs, pt(o.X, o.Y))
					case *eagle.Label:
						cs.labeled = true
					case *eagle.Wire:
						a, b := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
						if !ni.hasWires {
							ni.at, ni.sheet, ni.hasWires = a.Add(b).Scale(0.5), si, true
						}
						sheetWires[si] = append(sheetWires[si], ercWire{a: a, b: b, net: n.Name, seg: segNo})
						cs.wires = append(cs.wires, ercWire{a: a, b: b, net: n.Name, seg: segNo})
						segPoints[sn] = append(segPoints[sn], a, b)
					}
				}
			}
		}
	}
	// Bus ports of module instances count as pins of the bus members'
	// nets.
	for si := range s.Sheets.Sheets {
		byNet, bad := e.ercBusPortrefs(si)
		for key, ps := range byNet {
			if ni := nets[key]; ni != nil {
				ni.pins = append(ni.pins, ps...)
			}
		}
		msgs = append(msgs, bad...)
	}
	// In a module, the ports connect its nets to the outside.
	for _, pp := range e.ercModulePorts() {
		if ni := nets[strings.ToUpper(pp.part)]; ni != nil {
			ni.pins = append(ni.pins, pp)
		}
	}
	// Supply pins name their nets, connected or not.
	supplied := map[string]bool{}
	for _, p := range pinPos {
		if p.dir == "sup" {
			supplied[strings.ToUpper(pinBase(p.pin))] = true
		}
	}
	for key, ni := range nets {
		for _, p := range ni.pins {
			if p.dir == "sup" {
				supplied[key] = true
			}
		}
	}
	// Power pins without a net wire connect implicitly to the net named
	// like them: the unconnected ones of placed gates and those of gates
	// that aren't placed.
	implicit := map[string]int{}
	for k, p := range pinPos {
		if p.dir == "pwr" && !connected[k] {
			implicit[strings.ToUpper(pinBase(p.pin))]++
		}
	}
	var unplaced, uninvoked []ercPin
	for _, p := range e.ercUnplacedPower(placed) {
		if p.dir == "in" {
			uninvoked = append(uninvoked, p)
		} else {
			unplaced = append(unplaced, p)
		}
	}
	for _, p := range unplaced {
		implicit[strings.ToUpper(pinBase(p.pin))]++
	}
	for _, key := range order {
		ni := nets[key]
		name := ni.name
		count := map[string]int{}
		for _, p := range ni.pins {
			count[p.dir]++
		}
		each := func(dir string, s Severity, format string, a ...any) {
			for _, p := range ni.pins {
				if p.dir == dir {
					add(s, p.at, p.sheet, format, a...)
				}
			}
		}
		if count["out"] > 1 {
			// Eagle reports this once for each OUTPUT pin.
			each("out", SevError, "More than one OUTPUT pin on net %s", name)
		}
		if count["out"] > 0 && count["sup"] > 0 {
			each("out", SevError, "OUTPUT and SUPPLY pins mixed on net %s (out)", name)
			each("sup", SevError, "OUTPUT and SUPPLY pins mixed on net %s (sup)", name)
		}
		if count["out"] > 0 && count["oc"] > 0 {
			each("out", SevError, "OUTPUT and OC pins mixed on net %s (out)", name)
			each("oc", SevError, "OUTPUT and OC pins mixed on net %s (oc)", name)
		}
		// Supply pins don't count as pins of their net.
		real := len(ni.pins) - count["sup"]
		if count["in"] > 0 && count["in"] == real {
			for _, p := range ni.pins {
				if p.dir == "in" {
					add(SevError, p.at, p.sheet, "Only INPUT pins on net %s", name)
					break
				}
			}
		}
		for _, p := range ni.pins {
			if p.dir == "nc" && !p.port {
				add(SevError, p.at, p.sheet, "NC pin %s %s connected to %s", p.inst, p.pin, name)
			}
			if p.dir == "pwr" && !p.port && !strings.EqualFold(pinBase(p.pin), name) {
				add(SevWarning, p.at, p.sheet, "POWER pin %s %s connected to %s", p.inst, pinBase(p.pin), name)
			}
		}
		switch real + implicit[key] {
		case 0:
			add(SevWarning, ni.at, ni.sheet, "No pins on net %s", name)
		case 1:
			// Reported at each pin of the net, supply pins too; a port of
			// the module itself has no place to be reported at.
			for _, p := range ni.pins {
				if !p.modulePort {
					add(SevWarning, p.at, p.sheet, "Only one pin on net %s", name)
				}
			}
		}
	}
	// Junctions: three or more wire ends and pins at a point need one.
	for si := range s.Sheets.Sheets {
		for _, key := range order {
			sn := sheetNet{si, key}
			for _, p := range ercCrowdedPoints(segPoints[sn]) {
				if !ercHasPoint(junctions[sn], p) {
					add(SevWarning, p, si, "Missing junction in net %s", nets[key].name)
				}
			}
		}
	}
	// Wires that come close to other segments, and wires over pins.
	for si := range s.Sheets.Sheets {
		ws := sheetWires[si]
		for _, c := range ercCloseWires(ws, e.ercBusWires(si)) {
			if strings.EqualFold(c.net1, c.net2) {
				add(SevWarning, c.at, si, "Close but unconnected wires in net %s", c.net1)
			} else {
				add(SevWarning, c.at, si, "Close but unconnected wires in nets %s and %s", c.net1, c.net2)
			}
		}
		for _, w := range ws {
			for _, p := range sheetPins[si] {
				at, ok := ercSegIntersect(w.a, w.b, p.at, p.end)
				if !ok {
					continue
				}
				if (ercEq(w.a, p.at) || ercEq(w.b, p.at)) && netOf[[3]string{p.part, p.gate, p.pin}] == strings.ToUpper(w.net) {
					continue // the wire ends at the pin it connects
				}
				add(SevWarning, at, si, "Net %s overlaps pin", w.net)
			}
		}
	}
	// Segments: in pieces, pins away from their wires, and segments of
	// one net without a label, bus or supply pin to show they belong
	// together.
	segCount := map[string]int{}
	for _, cs := range segs {
		segCount[cs.net]++
	}
	for _, cs := range segs {
		for _, at := range ercSegPieces(cs.wires) {
			add(SevError, at, cs.sheet, "Segment of net %s has fallen apart", cs.name)
		}
		for _, p := range cs.pins {
			if !ercPinTouches(p, cs) {
				add(SevWarning, p.at, p.sheet, "Pin %s %s connected to %s without any net wire, junction or other pin", p.inst, p.pin, cs.name)
			}
		}
		if segCount[cs.net] > 1 && len(cs.wires) > 0 && !cs.labeled && !cs.sup && !ercSegOnBus(cs, e.ercBusWires(cs.sheet)) {
			w := cs.wires[0]
			add(SevWarning, w.a.Add(w.b).Scale(0.5), cs.sheet, "Segment of net %s has no visual connection (like Label, Bus or Supply pin) to other segments of the same net", cs.name)
		}
	}
	// Pins drawn over each other, unless they meet end to end on the
	// same net.
	for si := range s.Sheets.Sheets {
		ps := sheetPins[si]
		for i, a := range ps {
			for _, b := range ps[i+1:] {
				if a.part == b.part && a.gate == b.gate {
					continue
				}
				at, ok := ercSegIntersect(a.at, a.end, b.at, b.end)
				if !ok {
					continue
				}
				if ercEq(a.at, b.at) && ercEq(at, a.at) {
					na, nb := netOf[[3]string{a.part, a.gate, a.pin}], netOf[[3]string{b.part, b.gate, b.pin}]
					if na != "" && na == nb {
						continue
					}
				}
				add(SevWarning, at, si, "Pins overlap")
			}
		}
	}
	// Supply pins on nets named otherwise.
	type supUse struct {
		pin ercPin
		net string
	}
	supNets := map[string][]string{} // supply name -> nets, in order
	var renamed []supUse
	for _, key := range order {
		ni := nets[key]
		for _, p := range ni.pins {
			if p.dir != "sup" || p.port {
				continue
			}
			sup := strings.ToUpper(pinBase(p.pin))
			if !slices.Contains(supNets[sup], ni.name) {
				supNets[sup] = append(supNets[sup], ni.name)
			}
			if key != sup {
				renamed = append(renamed, supUse{p, ni.name})
			}
		}
	}
	for _, r := range renamed {
		add(SevWarning, r.pin.at, r.pin.sheet, "SUPPLY pin %s overwritten with %s", pinBase(r.pin.pin), r.net)
	}
	for _, r := range renamed {
		if l := supNets[strings.ToUpper(pinBase(r.pin.pin))]; len(l) > 1 {
			add(SevError, r.pin.at, r.pin.sheet, "SUPPLY pin %s overwritten with more than one signal (%s)", pinBase(r.pin.pin), strings.Join(l, ", "))
		}
	}
	// Pins on their own.
	var keys [][3]string
	for k := range pinPos {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		if a[1] != b[1] {
			return a[1] < b[1]
		}
		return a[2] < b[2]
	})
	for _, k := range keys {
		p := pinPos[k]
		if connected[k] {
			continue
		}
		switch p.dir {
		case "in":
			add(SevError, p.at, p.sheet, "Unconnected INPUT pin %s %s", p.inst, p.pin)
		case "oc":
			add(SevWarning, p.at, p.sheet, "Unconnected pin %s %s", p.inst, p.pin)
		case "out", "io", "hiz", "pas":
			// Other pins only count in symbols with one or two pins.
			if p.gatePins <= 2 {
				add(SevWarning, p.at, p.sheet, "Unconnected pin %s %s", p.inst, p.pin)
			}
		case "pwr":
			if !supplied[strings.ToUpper(pinBase(p.pin))] {
				add(SevError, p.at, p.sheet, "No SUPPLY for POWER pin %s %s", p.inst, pinBase(p.pin))
			}
		}
	}
	for _, p := range uninvoked {
		fi := firstInst[p.part]
		add(SevWarning, fi.at, fi.sheet, "Part %s has uninvoked gate %s with unconnected input pin %s", p.part, p.gate, p.pin)
	}
	for _, p := range unplaced {
		if !supplied[strings.ToUpper(pinBase(p.pin))] {
			fi := firstInst[p.part]
			add(SevError, fi.at, fi.sheet, "No SUPPLY for implicit POWER pin %s %s", p.inst, pinBase(p.pin))
		}
	}
	// Parts that need a value.
	if s.Parts != nil {
		for _, p := range s.Parts.Parts {
			_, ds, _ := e.partDeviceset(p)
			if ds != nil && ds.Uservalue && (!p.Value.Set || p.Value.V == "") {
				at, sheet := geom.Pt{}, 0
			first:
				for si, sh := range s.Sheets.Sheets {
					if sh.Instances == nil {
						continue
					}
					for _, in := range sh.Instances.Instances {
						if in.Part == p.Name {
							at, sheet = e.instanceCenter(si, in), si
							break first
						}
					}
				}
				add(SevWarning, at, sheet, "Part %s has no value", p.Name)
			}
		}
	}
	// Consistency with the board.
	if e.Unlinked != nil {
		for _, m := range Consistency(e, e.Unlinked) {
			add(SevConsistency, geom.Pt{}, 0, "%s", m)
		}
	}
	if b := e.boardEditor(); b != nil && b != e {
		for _, m := range Consistency(e, b) {
			add(SevConsistency, geom.Pt{}, 0, "%s", m)
		}
		if len(Consistency(e, b)) == 0 {
			add(SevConsistency, geom.Pt{}, 0, "Board and schematic are consistent")
		}
	}
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].Severity < msgs[j].Severity })
	return msgs
}

// BoardLoaded reports whether ERC checks the schematic against a board
// (when not, Eagle's ERC window says "Consistency not checked (no board
// loaded)"; its report file does not).
func (e *Editor) BoardLoaded() bool {
	b := e.boardEditor()
	return (b != nil && b != e) || e.Unlinked != nil
}

// ercInstanceName is a gate instance as Eagle names it in ERC messages.
func (e *Editor) ercInstanceName(p *eagle.Part, gate string) string {
	_, ds, _ := e.partDeviceset(p)
	return scene.InstanceName(p.Name, ds, gate)
}

// pinBase is a pin's name without the "@n" suffix of repeated pins.
func pinBase(pin string) string {
	if i := strings.IndexByte(pin, '@'); i >= 0 {
		return pin[:i]
	}
	return pin
}
