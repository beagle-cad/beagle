package hier

import (
	"regexp"
	"strconv"
	"strings"

	"beagle/internal/eagle"
)

// Bus ports: a port named like a simple bus ("D[0..7]") exports the
// module's nets D0..D7 at once and connects to a bus outside. The outer
// bus connects them only if its name holds exactly one index range and
// that range equals the port's; each member's net is the bus name with
// the range replaced by the index ("V,W[0..1]" gives "V,W0" and "V,W1",
// "DATA:E[0..1]" gives "DATA:E0"). Otherwise the port stays unconnected.

var (
	portRange = regexp.MustCompile(`^([^\[\],]*)\[(\d+)\.\.(\d+)\]$`)
	anyRange  = regexp.MustCompile(`\[(\d+)\.\.(\d+)\]`)
)

// BusPortRange parses a bus port's name: the member prefix and the index
// range (low <= high).
func BusPortRange(name string) (prefix string, lo, hi int, ok bool) {
	m := portRange.FindStringSubmatch(name)
	if m == nil {
		return "", 0, 0, false
	}
	lo, err1 := strconv.Atoi(m[2])
	hi, err2 := strconv.Atoi(m[3])
	// Eagle's bus indices run from 0 to 511: a wider range is no bus
	// (and would make millions of nets).
	if err1 != nil || err2 != nil || lo > hi || hi > 511 {
		return "", 0, 0, false
	}
	return m[1], lo, hi, true
}

// IsBusPort reports whether a port name is a bus name (exporting several
// nets, connecting to busses).
func IsBusPort(name string) bool {
	_, _, _, ok := BusPortRange(name)
	return ok
}

// ValidPortName reports whether a name is acceptable for a port: a net
// name or a simple bus name with one ascending range.
func ValidPortName(name string) bool {
	if name == "" || strings.ContainsAny(name, " \t;,") {
		return false
	}
	if strings.ContainsAny(name, "[]") {
		return IsBusPort(name)
	}
	return true
}

// BusPortMembers pairs the members of a bus port (module side) with the
// nets of the bus connected to it outside; nil when the bus doesn't fit
// the port.
func BusPortMembers(port, bus string) [][2]string {
	prefix, lo, hi, ok := BusPortRange(port)
	if !ok {
		return nil
	}
	ms := anyRange.FindAllStringSubmatchIndex(bus, -1)
	if len(ms) != 1 {
		return nil
	}
	m := ms[0]
	blo, _ := strconv.Atoi(bus[m[2]:m[3]])
	bhi, _ := strconv.Atoi(bus[m[4]:m[5]])
	if blo != lo || bhi != hi {
		return nil
	}
	var out [][2]string
	for i := lo; i <= hi; i++ {
		n := strconv.Itoa(i)
		out = append(out, [2]string{prefix + n, bus[:m[0]] + n + bus[m[1]:]})
	}
	return out
}

// netClassIn is the class of the net of a name on a set of sheets (0 when
// there is none).
func netClassIn(sheets *eagle.Sheets, name string) int {
	if sheets == nil {
		return 0
	}
	for _, sh := range sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			if strings.EqualFold(n.Name, name) {
				return n.Class
			}
		}
	}
	return 0
}

// busPortNets maps the members of an instance's bus ports to the outer
// nets, given the (local) names of the busses connected to the ports.
func (in *Inst) busPortNets(m *eagle.Module, busses map[string]string, ports map[string]outerNet) {
	for port, bus := range busses {
		p := FindPort(m, port)
		if p == nil {
			continue
		}
		for _, pair := range BusPortMembers(p.Name, bus) {
			outer := pair[1]
			ports[strings.ToUpper(pair[0])] = outerNet{in.NetName(outer), in.netClass(outer, netClassIn(in.Def, outer))}
		}
	}
}

// applyModuleVariant gives a part of a module instance the state of the
// module's assembly variant the instance selects ("" for the module's
// default): its value and technology, and a nameless variant when it
// isn't populated (see eagle.Part.State). The module part's other
// variants don't apply: the main schematic's assembly variants don't
// reach into modules.
func applyModuleVariant(c *eagle.Part, variant string) {
	st := c.State(variant)
	c.Value, c.Technology = st.Value, st.Technology
	c.Variants = nil
	if !st.Populate {
		v := eagle.NewVariant()
		v.Populate = false
		c.Variants = append(c.Variants, v)
	}
}
