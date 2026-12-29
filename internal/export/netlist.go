package export

import (
	"bytes"
	"sort"
	"strings"
	"time"

	"beagle/internal/eagle"
)

// netRow is one pin or pad on a net.
type netRow struct {
	part, pad, pin string
	sheet          string
}

// schematicNets collects each net's pins (by net name, over all sheets,
// supply pins on no net included), leaving out pins of parts without a
// package (supply symbols, frames). Labels name the sheets.
func schematicNets(s *eagle.Schematic, labels []string) map[string][]netRow {
	nets := map[string][]netRow{}
	if s.Sheets == nil {
		return nets
	}
	parts := partIndex(s)
	for si, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			for _, seg := range n.Segments {
				for _, it := range seg.Items {
					pr, ok := it.(*eagle.Pinref)
					if !ok {
						continue
					}
					dev := parts[pr.Part]
					if dev == nil || !dev.Package.Set {
						continue
					}
					for _, pad := range pads(dev, pr.Gate, pr.Pin) {
						nets[n.Name] = append(nets[n.Name], netRow{part: pr.Part, pad: pad, pin: pinName(pr.Pin), sheet: sheetLabel(labels, si)})
					}
				}
			}
		}
	}
	for _, pp := range implicitPower(s, labels) {
		dev := parts[pp.part]
		if dev == nil || !dev.Package.Set {
			continue
		}
		net := pinName(pp.pin)
		for _, pad := range pads(dev, pp.gate, pp.pin) {
			nets[net] = append(nets[net], netRow{part: pp.part, pad: pad, pin: net, sheet: pp.sheet})
		}
	}
	return nets
}

// boardNets collects each signal's pads.
func boardNets(b *eagle.Board) map[string][]netRow {
	nets := map[string][]netRow{}
	if b.Signals == nil {
		return nets
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if c, ok := it.(*eagle.Contactref); ok {
				nets[s.Name] = append(nets[s.Name], netRow{part: c.Element, pad: c.Pad})
			}
		}
	}
	return nets
}

// sortedNets returns the net names in natural order and sorts each net's
// rows by part and pad (plain character order: "C13" before "C2").
func sortedNets(nets map[string][]netRow) []string {
	var names []string
	for n, rows := range nets {
		names = append(names, n)
		sort.SliceStable(rows, func(i, j int) bool {
			if rows[i].part != rows[j].part {
				return rows[i].part < rows[j].part
			}
			return rows[i].pad < rows[j].pad
		})
	}
	sort.Slice(names, func(i, j int) bool { return naturalLess(names[i], names[j]) })
	return names
}

// Netlist is EXPORT NETLIST: for a schematic the part, pad, pin and sheet
// of each pin on a net; for a board the element and pad.
func Netlist(f *eagle.File, source string, now time.Time) []byte {
	var b bytes.Buffer
	header(&b, "Netlist", source, now, "")
	t := &table{}
	var nets map[string][]netRow
	sch := f.Drawing.Schematic != nil
	if sch {
		s, labels := flatten(f)
		nets = schematicNets(s, labels)
		t.min, t.fixed = []int{max(8, longestNet(s)), 8, 8, 10}, []bool{false, false, true, true}
		t.add("Net", "Part", "Pad", "Pin", "Sheet")
	} else if f.Drawing.Board != nil {
		nets = boardNets(f.Drawing.Board)
		t.min, t.fixed = []int{8, 8, 8}, []bool{false, false, true}
		t.add("Net", "Part", "Pad")
	}
	t.add()
	for _, n := range sortedNets(nets) {
		for i, r := range nets[n] {
			name := ""
			if i == 0 {
				name = n
			}
			if sch {
				t.add(name, r.part, r.pad, r.pin, r.sheet)
			} else {
				t.add(name, r.part, r.pad)
			}
		}
		t.add()
	}
	t.write(&b)
	return b.Bytes()
}

// partIndex maps a schematic's part names to their devices.
func partIndex(s *eagle.Schematic) map[string]*eagle.Device {
	m := map[string]*eagle.Device{}
	if s.Parts == nil {
		return m
	}
	for _, p := range s.Parts.Parts {
		if _, d := findDevice(s, p); d != nil {
			m[p.Name] = d
		}
	}
	return m
}

func findDevice(s *eagle.Schematic, p *eagle.Part) (*eagle.Deviceset, *eagle.Device) {
	if s.Libraries == nil {
		return nil, nil
	}
	for _, l := range s.Libraries.Libraries {
		if l.Name.V != p.Library || l.Urn != p.LibraryUrn || l.Devicesets == nil {
			continue
		}
		for _, ds := range l.Devicesets.Devicesets {
			if ds.Name != p.Deviceset || ds.Devices == nil {
				continue
			}
			for _, d := range ds.Devices.Devices {
				if d.Name == p.Device {
					return ds, d
				}
			}
		}
	}
	return nil, nil
}

// pinName is a pin's name as shown, without the "@n" that makes it
// unique.
func pinName(p string) string {
	if i := strings.LastIndex(p, "@"); i > 0 {
		return p[:i]
	}
	return p
}

// pads are the pads a device connects a gate's pin to.
func pads(d *eagle.Device, gate, pin string) []string {
	if d.Connects == nil {
		return nil
	}
	for _, c := range d.Connects.Connects {
		if c.Gate == gate && c.Pin == pin {
			return strings.Fields(c.Pad)
		}
	}
	return nil
}

// powerPin is a supply pin connected only implicitly: a pin of direction
// "pwr" on no net is on the net named like the pin.
type powerPin struct {
	part, gate, pin string
	sheet           string
}

// implicitPower lists the power pins that no net reaches, on the sheet of
// their gate; pins of gates that aren't placed are on sheet "* none *".
func implicitPower(s *eagle.Schematic, labels []string) []powerPin {
	if s.Sheets == nil || s.Parts == nil {
		return nil
	}
	wired := pinNets(s)
	placed := placedGates(s)
	var out []powerPin
	for _, p := range s.Parts.Parts {
		ds, _ := findDevice(s, p)
		if ds == nil || ds.Gates == nil {
			continue
		}
		for _, g := range ds.Gates.Gates {
			sheet := noSheet
			if si, ok := placed[[2]string{p.Name, g.Name}]; ok {
				sheet = sheetLabel(labels, si)
			}
			for _, pin := range gatePins(s, p, g.Name) {
				if pin.Direction != "pwr" {
					continue
				}
				if _, ok := wired[[3]string{p.Name, g.Name, pin.Name}]; !ok {
					out = append(out, powerPin{p.Name, g.Name, pin.Name, sheet})
				}
			}
		}
	}
	return out
}

// gatePins are the pins of a part's gate (from its symbol).
func gatePins(s *eagle.Schematic, p *eagle.Part, gate string) []*eagle.Pin {
	ds, _ := findDevice(s, p)
	lib := library(s.Libraries, p.Library, p.LibraryUrn)
	if ds == nil || lib == nil || ds.Gates == nil || lib.Symbols == nil {
		return nil
	}
	var pins []*eagle.Pin
	for _, g := range ds.Gates.Gates {
		if g.Name != gate {
			continue
		}
		for _, sym := range lib.Symbols.Symbols {
			if sym.Name != g.Symbol {
				continue
			}
			for _, it := range sym.Items {
				if pin, ok := it.(*eagle.Pin); ok {
					pins = append(pins, pin)
				}
			}
		}
	}
	return pins
}
