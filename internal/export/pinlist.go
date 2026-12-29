package export

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"beagle/internal/eagle"
)

// unconnected marks a pin or pad on no net (after an empty column).
const unconnected = "         *** unconnected ***"

// Pinlist is EXPORT PINLIST: each pad of each part (in natural order),
// with the pin connected to it, the pin's direction and its net in a
// schematic; with the signal in a board.
func Pinlist(f *eagle.File, source string, now time.Time) []byte {
	var b bytes.Buffer
	header(&b, "Pinlist", source, now, "")
	t := &table{}
	if s := f.Drawing.Schematic; s != nil {
		t.min, t.fixed = []int{8, 8, 10, 8}, []bool{false, true, true, true}
		t.add("Part", "Pad", "Pin", "Dir", "Net")
		t.add()
		s, labels := flatten(f)
		nets := pinNets(s)
		placed := placedGates(s)
		for _, pp := range implicitPower(s, labels) {
			nets[[3]string{pp.part, pp.gate, pp.pin}] = pinName(pp.pin)
		}
		var parts []*eagle.Part
		if s.Parts != nil {
			parts = append(parts, s.Parts.Parts...)
		}
		sort.SliceStable(parts, func(i, j int) bool { return naturalLess(parts[i].Name, parts[j].Name) })
		for _, p := range parts {
			ds, d := findDevice(s, p)
			if d == nil || !d.Package.Set {
				continue
			}
			lib := library(s.Libraries, p.Library, p.LibraryUrn)
			pkg := packageNamed(lib, d.Package.V)
			if pkg == nil {
				continue
			}
			// The pin on each pad.
			type pinOf struct{ gate, pin string }
			onPad := map[string]pinOf{}
			if d.Connects != nil {
				for _, c := range d.Connects.Connects {
					for _, pad := range strings.Fields(c.Pad) {
						onPad[pad] = pinOf{c.Gate, c.Pin}
					}
				}
			}
			name := p.Name // on the first row only
			for _, pad := range contactNames(pkg) {
				po, ok := onPad[pad]
				if !ok {
					continue // no pin on this pad
				}
				net := nets[[3]string{p.Name, po.gate, po.pin}]
				if _, ok := placed[[2]string{p.Name, po.gate}]; net == "" && !ok {
					net = unused
				}
				if net == "" {
					net = unconnected
				}
				t.add(name, pad, pinName(po.pin), pinDirection(lib, ds, po.gate, po.pin), net)
				name = ""
			}
			if name == "" {
				t.add() // after a part with rows
			}
		}
	} else if bd := f.Drawing.Board; bd != nil {
		t.min, t.fixed = []int{8, 8}, []bool{true, true}
		t.add("Part", "Pad", "Net")
		t.add()
		nets := map[[2]string]string{}
		if bd.Signals != nil {
			for _, s := range bd.Signals.Signals {
				for _, it := range s.Items {
					if c, ok := it.(*eagle.Contactref); ok {
						nets[[2]string{c.Element, c.Pad}] = s.Name
					}
				}
			}
		}
		var elems []*eagle.Element
		if bd.Elements != nil {
			elems = append(elems, bd.Elements.Elements...)
		}
		sort.SliceStable(elems, func(i, j int) bool { return naturalLess(elems[i].Name, elems[j].Name) })
		for _, e := range elems {
			pkg := findPackage(bd, e)
			if pkg == nil {
				continue
			}
			pads := contactNames(pkg)
			if len(pads) == 0 {
				// Elements without pads are listed by name, padded (and
				// without an empty line after them).
				t.add(fmt.Sprintf("%-8s", e.Name))
				continue
			}
			for i, pad := range pads {
				name := ""
				if i == 0 {
					name = e.Name
				}
				net := nets[[2]string{e.Name, pad}]
				if net == "" {
					net = unconnected
				}
				t.add(name, pad, net)
			}
			t.add()
		}
	}
	t.write(&b)
	return b.Bytes()
}

// pinNets maps (part, gate, pin) to the net it is on.
func pinNets(s *eagle.Schematic) map[[3]string]string {
	m := map[[3]string]string{}
	if s.Sheets == nil {
		return m
	}
	for _, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			for _, seg := range n.Segments {
				for _, it := range seg.Items {
					if pr, ok := it.(*eagle.Pinref); ok {
						m[[3]string{pr.Part, pr.Gate, pr.Pin}] = n.Name
					}
				}
			}
		}
	}
	return m
}

// contactNames lists a package's pads and SMDs, shorter names first, then
// in character order (as Eagle lists them: "P4" before "NC1").
func contactNames(p *eagle.Package) []string {
	var names []string
	for _, it := range p.Items {
		switch c := it.(type) {
		case *eagle.Pad:
			names = append(names, c.Name)
		case *eagle.Smd:
			names = append(names, c.Name)
		}
	}
	sort.SliceStable(names, func(i, j int) bool {
		if len(names[i]) != len(names[j]) {
			return len(names[i]) < len(names[j])
		}
		return names[i] < names[j]
	})
	return names
}

// pinDirection is the direction of a gate's pin in its symbol.
func pinDirection(lib *eagle.Library, ds *eagle.Deviceset, gate, pin string) string {
	if lib == nil || lib.Symbols == nil || ds.Gates == nil {
		return ""
	}
	for _, g := range ds.Gates.Gates {
		if g.Name != gate {
			continue
		}
		for _, sym := range lib.Symbols.Symbols {
			if sym.Name != g.Symbol {
				continue
			}
			for _, it := range sym.Items {
				if p, ok := it.(*eagle.Pin); ok && p.Name == pin {
					return p.Direction
				}
			}
		}
	}
	return ""
}

func library(libs *eagle.Libraries, name, urn string) *eagle.Library {
	if libs == nil {
		return nil
	}
	for _, l := range libs.Libraries {
		if l.Name.V == name && l.Urn == urn {
			return l
		}
	}
	return nil
}

func packageNamed(l *eagle.Library, name string) *eagle.Package {
	if l == nil || l.Packages == nil {
		return nil
	}
	for _, p := range l.Packages.Packages {
		if p.Name == name {
			return p
		}
	}
	return nil
}
