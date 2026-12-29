package editor

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/hier"
)

// ercContext marks an editor made to check one part of a hierarchical
// schematic: the main schematic (module nil) or a module.
type ercContext struct {
	module *eagle.Module
}

// hierERC checks a schematic with modules as Eagle does: the main
// schematic and each module are checked on their own (messages name the
// parts and nets of the module, on its sheets), the ports of module
// instances counting as pins of the nets they connect to, and the ports
// of a module as connections of its nets. Then come the checks of the
// hierarchy itself. It reports false for schematics without modules.
func (e *Editor) hierERC() ([]Message, bool) {
	if e.hier.erc != nil || e.Kind != Schematic {
		return nil, false
	}
	s := e.File.Drawing.Schematic
	if s == nil || s.Modules == nil || len(s.Modules.Modules) == 0 {
		return nil, false
	}
	defer e.mainFile()()
	var msgs []Message
	check := func(parts *eagle.Parts, sheets *eagle.Sheets, m *eagle.Module) {
		f := hier.Shallow(e.File)
		cs := f.Drawing.Schematic
		cs.Parts, cs.Sheets = parts, sheets
		ce := &Editor{File: f, Path: e.Path, Kind: Schematic, UI: nopUI{}, hist: &history{}, Settings: e.Settings, newStmt: true}
		ce.hier.erc = &ercContext{module: m}
		name := ""
		if m != nil {
			name = m.Name
		}
		for _, x := range ce.ERC() {
			x.Module = name
			msgs = append(msgs, x)
		}
		msgs = append(msgs, ce.portChecks(m)...)
		if m != nil {
			msgs = append(msgs, ce.portDirChecks(m, e.firstModuleinst(m))...)
		}
	}
	check(s.Parts, s.Sheets, nil)
	for _, m := range s.Modules.Modules {
		check(m.Parts, m.Sheets, m)
	}
	add := func(text string) {
		msgs = append(msgs, Message{Severity: SevConsistency, Text: text})
	}
	if e.Unlinked != nil {
		for _, m := range Consistency(e, e.Unlinked) {
			add(m)
		}
	}
	if b := e.boardEditor(); b != nil && b != e {
		c := Consistency(e, b)
		for _, m := range c {
			add(m)
		}
		if len(c) == 0 {
			add("Board and schematic are consistent")
		}
	}
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].Severity < msgs[j].Severity })
	return msgs, true
}

// ercPortref is the port a port reference on sheet si connects, as a pin
// with the port's direction.
func (e *Editor) ercPortref(pr *eagle.Portref, si int) (ercPin, bool) {
	s := e.File.Drawing.Schematic
	if s.Sheets == nil || si < 0 || si >= len(s.Sheets.Sheets) {
		return ercPin{}, false
	}
	sh := s.Sheets.Sheets[si]
	if sh.Moduleinsts == nil {
		return ercPin{}, false
	}
	for _, mi := range sh.Moduleinsts.Moduleinsts {
		if mi.Name != pr.Moduleinst {
			continue
		}
		m := e.moduleOf(mi)
		p := hier.FindPort(m, pr.Port)
		if p == nil {
			return ercPin{}, false
		}
		dir := ercPortDir(p)
		at := moduleinstXform(mi).Apply(PortPoint(m, p))
		return ercPin{part: mi.Name, pin: p.Name, dir: dir, inst: mi.Name, at: at, sheet: si, port: true}, true
	}
	return ercPin{}, false
}

// ercModulePorts are the ports of the module being checked, as passive
// pins of the nets they export (part holds the net's name).
func (e *Editor) ercModulePorts() []ercPin {
	if e.hier.erc == nil || e.hier.erc.module == nil || e.hier.erc.module.Ports == nil {
		return nil
	}
	var out []ercPin
	for _, p := range e.hier.erc.module.Ports.Ports {
		for _, n := range ercPortNets(p) {
			out = append(out, ercPin{part: n, pin: n, dir: "pas", inst: n, modulePort: true})
		}
	}
	return out
}

// portChecks are the checks of ports: in a module, nets referenced by a
// port need a label; on a sheet, input ports of module instances must be
// connected.
func (e *Editor) portChecks(m *eagle.Module) []Message {
	var msgs []Message
	s := e.File.Drawing.Schematic
	if s.Sheets == nil {
		return nil
	}
	if m != nil && m.Ports != nil {
		for _, p := range m.Ports.Ports {
			// A port references the net of its name, or a bus port the
			// bus of its name.
			kind := "Net"
			if hier.IsBusPort(p.Name) {
				kind = "Bus"
			}
			for si, sh := range s.Sheets.Sheets {
				var refs [][]*eagle.Segment
				if kind == "Net" && sh.Nets != nil {
					for _, n := range sh.Nets.Nets {
						if strings.EqualFold(n.Name, p.Name) {
							refs = append(refs, n.Segments)
						}
					}
				}
				if kind == "Bus" && sh.Busses != nil {
					for _, b := range sh.Busses.Buses {
						if strings.EqualFold(b.Name, p.Name) {
							refs = append(refs, b.Segments)
						}
					}
				}
				for _, segs := range refs {
					labeled, at, hasAt := false, geom.Pt{}, false
					for _, seg := range segs {
						for _, it := range seg.Items {
							switch o := it.(type) {
							case *eagle.Label:
								labeled = true
							case *eagle.Wire:
								if !hasAt {
									at, hasAt = geom.Pt{X: (o.X1.MM() + o.X2.MM()) / 2, Y: (o.Y1.MM() + o.Y2.MM()) / 2}, true
								}
							}
						}
					}
					if !labeled {
						msgs = append(msgs, Message{Severity: SevWarning, Text: fmt.Sprintf("%s referenced by port %s has no label", kind, p.Name), At: at, Sheet: si, Module: m.Name})
					}
				}
			}
		}
	}
	name := ""
	if m != nil {
		name = m.Name
	}
	for si, sh := range s.Sheets.Sheets {
		if sh.Moduleinsts == nil {
			continue
		}
		connected := map[[2]string]bool{}
		if sh.Busses != nil {
			for _, b := range sh.Busses.Buses {
				for _, seg := range b.Segments {
					for _, it := range seg.Items {
						if pr, ok := it.(*eagle.Portref); ok {
							connected[[2]string{strings.ToUpper(pr.Moduleinst), strings.ToUpper(pr.Port)}] = true
						}
					}
				}
			}
		}
		if sh.Nets != nil {
			for _, n := range sh.Nets.Nets {
				for _, seg := range n.Segments {
					for _, it := range seg.Items {
						if pr, ok := it.(*eagle.Portref); ok {
							connected[[2]string{strings.ToUpper(pr.Moduleinst), strings.ToUpper(pr.Port)}] = true
						}
					}
				}
			}
		}
		for _, mi := range sh.Moduleinsts.Moduleinsts {
			mod := e.moduleOf(mi)
			if mod == nil || mod.Ports == nil {
				continue
			}
			for _, p := range mod.Ports.Ports {
				if p.Direction != "in" || connected[[2]string{strings.ToUpper(mi.Name), strings.ToUpper(p.Name)}] {
					continue
				}
				at := moduleinstXform(mi).Apply(PortPoint(mod, p))
				msgs = append(msgs, Message{Severity: SevError, Text: fmt.Sprintf("Module instance %s has unconnected INPUT port %s", mi.Name, p.Name), At: at, Sheet: si, Module: name})
			}
		}
	}
	return msgs
}

// ercPortDir is a port's direction as the ERC sees it: supply ports act
// as io.
func ercPortDir(p *eagle.Port) string {
	switch d := strings.ToLower(p.Direction); d {
	case "", "sup":
		return "io"
	default:
		return d
	}
}

// ercPortClash lists, for each port direction, the directions of pins
// inside the module that it can't go with (supply and nc pins go with
// anything).
var ercPortClash = map[string]string{
	"in":  "out io oc hiz pwr",
	"out": "pwr",
	"io":  "pwr",
	"oc":  "out pwr",
	"hiz": "out pwr",
	"pas": "out io oc hiz pwr",
	"pwr": "out oc",
	"nc":  "in out io oc hiz pas pwr",
}

// ercModuleinst is where a module's port messages go: on the first
// instance of the module on the main sheets.
type ercModuleinst struct {
	mi    *eagle.Moduleinst
	sheet int
}

// firstModuleinst finds the first instance of module m on the main
// sheets. Eagle checks the ports only of modules placed there.
func (e *Editor) firstModuleinst(m *eagle.Module) *ercModuleinst {
	s := e.File.Drawing.Schematic
	if s.Sheets == nil {
		return nil
	}
	for si, sh := range s.Sheets.Sheets {
		if sh.Moduleinsts == nil {
			continue
		}
		for _, mi := range sh.Moduleinsts.Moduleinsts {
			if strings.EqualFold(mi.Module, m.Name) {
				return &ercModuleinst{mi, si}
			}
		}
	}
	return nil
}

// portDirChecks compares the direction of each port of module m with the
// pins on its net inside the module (each member's net for a bus port,
// which also needs a bus of its name in the module), reported at the port
// of the first instance on the main sheets (modules placed only inside
// other modules aren't checked).
func (e *Editor) portDirChecks(m *eagle.Module, first *ercModuleinst) []Message {
	s := e.File.Drawing.Schematic
	if m.Ports == nil || s.Sheets == nil || first == nil {
		return nil
	}
	var msgs []Message
	for _, p := range m.Ports.Ports {
		at := moduleinstXform(first.mi).Apply(PortPoint(m, p))
		if hier.IsBusPort(p.Name) && len(e.ercBusesNamed(p.Name)) == 0 {
			msgs = append(msgs, Message{Severity: SevWarning, Text: fmt.Sprintf("No module bus existing for port %s", p.Name), At: at, Sheet: first.sheet})
		}
		dir := ercPortDir(p)
		clash := strings.Fields(ercPortClash[dir])
		for _, member := range ercPortNets(p) {
			if !e.ercNetHasDir(member, clash) {
				continue
			}
			msgs = append(msgs, Message{Severity: SevError, Text: fmt.Sprintf("Direction '%s' of port %s not compatible with pins on net within module", dir, member), At: at, Sheet: first.sheet})
		}
	}
	return msgs
}

// ercNetHasDir tells whether the net of a name has a pin with one of the
// directions.
func (e *Editor) ercNetHasDir(net string, dirs []string) bool {
	for _, sh := range e.File.Drawing.Schematic.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			if !strings.EqualFold(n.Name, net) {
				continue
			}
			for _, seg := range n.Segments {
				for _, it := range seg.Items {
					pr, ok := it.(*eagle.Pinref)
					if !ok {
						continue
					}
					part := e.partByName(pr.Part)
					if part != nil && slices.Contains(dirs, e.pinDirection(part, pr.Gate, pr.Pin)) {
						return true
					}
				}
			}
		}
	}
	return false
}

// ercBusesNamed returns the busses of a name with their sheets.
func (e *Editor) ercBusesNamed(name string) map[*eagle.Bus]int {
	out := map[*eagle.Bus]int{}
	for si, sh := range e.File.Drawing.Schematic.Sheets.Sheets {
		if sh.Busses == nil {
			continue
		}
		for _, b := range sh.Busses.Buses {
			if strings.EqualFold(b.Name, name) {
				out[b] = si
			}
		}
	}
	return out
}

// ercPortNets are the nets a port of a module exports inside it: its own
// name, or the members of a bus port ("D[0..7]" gives D0..D7).
func ercPortNets(p *eagle.Port) []string {
	prefix, lo, hi, ok := hier.BusPortRange(p.Name)
	if !ok {
		return []string{p.Name}
	}
	var out []string
	for i := lo; i <= hi; i++ {
		out = append(out, prefix+strconv.Itoa(i))
	}
	return out
}

// ercBusPortrefs returns, for the bus ports referenced by the busses of
// sheet si, the outer nets they connect with the member ports as pins
// (port member i joins the bus member with the same index), and the
// messages for busses that don't fit their ports (whose members the ERC
// still pairs in order).
func (e *Editor) ercBusPortrefs(si int) (map[string][]ercPin, []Message) {
	s := e.File.Drawing.Schematic
	if s.Sheets == nil || si < 0 || si >= len(s.Sheets.Sheets) {
		return nil, nil
	}
	sh := s.Sheets.Sheets[si]
	if sh.Busses == nil || sh.Moduleinsts == nil {
		return nil, nil
	}
	out := map[string][]ercPin{}
	var msgs []Message
	for _, b := range sh.Busses.Buses {
		for _, seg := range b.Segments {
			for _, it := range seg.Items {
				pr, ok := it.(*eagle.Portref)
				if !ok {
					continue
				}
				for _, mi := range sh.Moduleinsts.Moduleinsts {
					if mi.Name != pr.Moduleinst {
						continue
					}
					m := e.moduleOf(mi)
					p := hier.FindPort(m, pr.Port)
					if p == nil {
						break
					}
					at := moduleinstXform(mi).Apply(PortPoint(m, p))
					pairs := hier.BusPortMembers(p.Name, b.Name)
					if pairs == nil {
						msgs = append(msgs, Message{Severity: SevError, Text: fmt.Sprintf("Bus %s is not compatible with port %s", b.Name, p.Name), At: at, Sheet: si})
						pairs = ercBusPairs(p.Name, b.Name)
					}
					for _, pair := range pairs {
						key := strings.ToUpper(pair[1])
						out[key] = append(out[key], ercPin{part: mi.Name, pin: pair[0], dir: ercPortDir(p), inst: mi.Name, at: at, sheet: si, port: true})
					}
					break
				}
			}
		}
	}
	return out, msgs
}

var ercBusRange = regexp.MustCompile(`\[(\d+)\.\.(\d+)\]`)

// ercBusPairs pairs, in order, the members of a bus port with those of a
// bus with a single index range that doesn't fit the port.
func ercBusPairs(port, bus string) [][2]string {
	if !hier.IsBusPort(port) {
		return nil
	}
	ms := ercBusRange.FindAllStringSubmatchIndex(bus, -1)
	if len(ms) != 1 {
		return nil
	}
	m := ms[0]
	lo, _ := strconv.Atoi(bus[m[2]:m[3]])
	hi, _ := strconv.Atoi(bus[m[4]:m[5]])
	step := 1
	if lo > hi {
		step = -1
	}
	var out [][2]string
	for i, pn := range ercPortNets(&eagle.Port{Name: port}) {
		k := lo + i*step
		if (step > 0 && k > hi) || (step < 0 && k < hi) {
			break
		}
		out = append(out, [2]string{pn, bus[:m[0]] + strconv.Itoa(k) + bus[m[1]:]})
	}
	return out
}
