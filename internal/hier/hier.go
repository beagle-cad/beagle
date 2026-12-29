// Package hier resolves Eagle's hierarchical schematics. A schematic may
// define modules (each with its own parts, sheets and ports) and place
// module instances on its sheets; every instance stands for a copy of the
// module's parts and nets. Flatten expands the instances into one plain
// schematic, named as Eagle names the resulting board elements and
// signals:
//
//   - parts and nets of an instance get its name as a prefix ("AMP1:R1",
//     "AMP1:N$1"), nested instances a path ("TOP-1:SUB1:R1");
//   - an instance of the main schematic with an offset adds it to the
//     number of its part names instead (R1 with offset 100 is R101); its
//     nets keep the prefix;
//   - a net of a module that a port exports takes the name (and class) of
//     the net connected to the port outside; an unconnected port's net is
//     prefixed like any other;
//   - supply nets of modules are local too ("AMP1:GND"), including the
//     implicit nets of power pins.
package hier

import (
	"strconv"
	"strings"

	"beagle/internal/eagle"
)

// Inst is one use of a module (or the main schematic, with an empty path).
type Inst struct {
	// Path prefixes the module's part and net names ("" for the main
	// schematic, "AMP1:" or "TOP-1:SUB1:" for instances).
	Path   string
	Module *eagle.Module // nil for the main schematic
	// Moduleinst is the instance in its parent's sheet (nil for main).
	Moduleinst *eagle.Moduleinst
	Parent     *Inst
	// Offset is added to the numbers of the module's part names (only
	// for instances in the main schematic).
	Offset int
	// Variant is the module's assembly variant the instance selects (""
	// for the module's default).
	Variant string
	// ports maps the module's port names (upper case) to the outer net.
	ports map[string]outerNet
	// Sheets are the flattened sheets of this instance (0-based indices
	// into the flat schematic).
	Sheets []int
	// Parts and Def are the parts and sheets the instance is made from
	// (the module's, or the main schematic's).
	Parts *eagle.Parts
	Def   *eagle.Sheets
}

type outerNet struct {
	name  string
	class int
}

// Flat is a flattened hierarchical schematic.
type Flat struct {
	// File is a schematic without modules: the main sheets come first,
	// then the sheets of each instance (depth first, in placement order).
	File *eagle.File
	// SheetLabels name each sheet as Eagle's exports do: "1" for main
	// sheets, "MODULE:1" for module sheets; "* none *" for the extra sheet
	// holding the power pins of gates that aren't placed.
	SheetLabels []string
	// Insts lists the main schematic first, then every module instance.
	Insts []*Inst
	// PartInst and PartLocal map flat part names to their instance and
	// their name within the module.
	PartInst  map[string]*Inst
	PartLocal map[string]string
	// Hierarchical reports whether any module instance was expanded.
	Hierarchical bool
	// Modules are the original schematic's modules.
	Modules *eagle.Modules
}

// IsHierarchical reports whether a schematic places module instances.
func IsHierarchical(s *eagle.Schematic) bool {
	if s == nil || s.Sheets == nil {
		return false
	}
	for _, sh := range s.Sheets.Sheets {
		if sh.Moduleinsts != nil && len(sh.Moduleinsts.Moduleinsts) > 0 {
			return true
		}
	}
	return false
}

// FindModule returns a schematic's module by name (case-insensitive).
func FindModule(s *eagle.Schematic, name string) *eagle.Module {
	if s == nil || s.Modules == nil {
		return nil
	}
	for _, m := range s.Modules.Modules {
		if strings.EqualFold(m.Name, name) {
			return m
		}
	}
	return nil
}

// FindPort returns a module's port by name (case-insensitive).
func FindPort(m *eagle.Module, name string) *eagle.Port {
	if m == nil || m.Ports == nil {
		return nil
	}
	for _, p := range m.Ports.Ports {
		if strings.EqualFold(p.Name, name) {
			return p
		}
	}
	return nil
}

// OffsetName adds an instance offset to the number at the end of a part
// name (R17 + 100 = R117); names without a number get it appended.
func OffsetName(name string, offset int) string {
	i := len(name)
	for i > 0 && name[i-1] >= '0' && name[i-1] <= '9' {
		i--
	}
	n, _ := strconv.Atoi(name[i:])
	return name[:i] + strconv.Itoa(n+offset)
}

// PartName is the flat name of a module part in an instance.
func (in *Inst) PartName(local string) string {
	if in.Offset > 0 {
		return OffsetName(local, in.Offset)
	}
	return in.Path + local
}

// NetName is the flat name of a module net in an instance.
func (in *Inst) NetName(local string) string {
	if o, ok := in.ports[strings.ToUpper(local)]; ok {
		return o.name
	}
	return in.Path + local
}

// NetClass is the class of a module net in an instance: that of the
// outer net when a port exports it.
func (in *Inst) NetClass(local string, class int) int { return in.netClass(local, class) }

func (in *Inst) netClass(local string, class int) int {
	if o, ok := in.ports[strings.ToUpper(local)]; ok {
		return o.class
	}
	return class
}

// Flatten expands a schematic's module instances. A schematic without
// module instances is returned as is (File is f, not a copy).
func Flatten(f *eagle.File) *Flat {
	fl := &Flat{File: f, PartInst: map[string]*Inst{}, PartLocal: map[string]string{}}
	s := f.Drawing.Schematic
	main := &Inst{}
	fl.Insts = append(fl.Insts, main)
	if s == nil {
		return fl
	}
	if !IsHierarchical(s) {
		if s.Sheets != nil {
			for i := range s.Sheets.Sheets {
				fl.SheetLabels = append(fl.SheetLabels, strconv.Itoa(i+1))
				main.Sheets = append(main.Sheets, i)
			}
		}
		if s.Parts != nil {
			for _, p := range s.Parts.Parts {
				fl.PartInst[p.Name] = main
				fl.PartLocal[p.Name] = p.Name
			}
		}
		return fl
	}
	fl.Hierarchical = true
	fl.Modules = s.Modules
	// A copy without the modules: the expanded parts and sheets replace
	// them; everything else (libraries, settings) is shared with f.
	fl.File = Shallow(f)
	ns := fl.File.Drawing.Schematic
	ns.Modules = nil
	ns.Sheets = eagle.NewSheets()
	ns.Parts = eagle.NewParts()
	x := &expander{fl: fl, s: s, ns: ns}
	x.expand(main, s.Parts, s.Sheets, "")
	x.powerPins()
	return fl
}

// Shallow copies a schematic file down to its <schematic> element, so
// that the copy's schematic fields can be replaced without touching f.
// Everything below (libraries, sheets, parts) is shared.
func Shallow(f *eagle.File) *eagle.File {
	nf := *f
	eg := *f.Eagle
	nf.Eagle = &eg
	if f.Drawing != nil {
		d := *f.Drawing
		eg.Drawing = &d
		if d.Schematic != nil {
			s := *d.Schematic
			d.Schematic = &s
		}
	}
	return &nf
}

type expander struct {
	fl    *Flat
	s, ns *eagle.Schematic
	none  *eagle.Sheet // the "* none *" sheet, made when needed
	depth int
}

// expand adds the parts and sheets of one instance (main or module).
func (x *expander) expand(in *Inst, parts *eagle.Parts, sheets *eagle.Sheets, module string) {
	x.depth++
	defer func() { x.depth-- }()
	in.Parts, in.Def = parts, sheets
	if x.depth > 32 {
		return // a module containing itself
	}
	if parts != nil {
		for _, p := range parts.Parts {
			c := eagle.Clone(p)
			c.Name = in.PartName(p.Name)
			if in.Module != nil {
				applyModuleVariant(c, in.Variant)
			}
			x.ns.Parts.Parts = append(x.ns.Parts.Parts, c)
			x.fl.PartInst[c.Name] = in
			x.fl.PartLocal[c.Name] = p.Name
		}
	}
	if sheets == nil {
		return
	}
	type pending struct {
		mi     *eagle.Moduleinst
		ports  map[string]outerNet
		busses map[string]string // bus ports: the local name of the outer bus
	}
	var subs []pending
	for si, sh := range sheets.Sheets {
		c := eagle.Clone(sh)
		c.Moduleinsts = nil
		// The nets connected to the ports of instances on this sheet.
		portNets := map[string]map[string]outerNet{}
		portBusses := map[string]map[string]string{}
		if c.Instances != nil {
			for _, i := range c.Instances.Instances {
				i.Part = in.PartName(i.Part)
			}
		}
		if c.Nets != nil {
			for _, n := range c.Nets.Nets {
				local := n.Name
				n.Name = in.NetName(local)
				n.Class = in.netClass(local, n.Class)
				for _, seg := range n.Segments {
					items := seg.Items[:0]
					for _, it := range seg.Items {
						switch o := it.(type) {
						case *eagle.Portref:
							m := portNets[strings.ToUpper(o.Moduleinst)]
							if m == nil {
								m = map[string]outerNet{}
								portNets[strings.ToUpper(o.Moduleinst)] = m
							}
							m[strings.ToUpper(o.Port)] = outerNet{n.Name, n.Class}
							continue
						case *eagle.Pinref:
							o.Part = in.PartName(o.Part)
						}
						items = append(items, it)
					}
					seg.Items = items
				}
			}
		}
		if c.Busses != nil {
			for _, b := range c.Busses.Buses {
				for _, seg := range b.Segments {
					items := seg.Items[:0]
					for _, it := range seg.Items {
						if o, ok := it.(*eagle.Portref); ok {
							k := strings.ToUpper(o.Moduleinst)
							if portBusses[k] == nil {
								portBusses[k] = map[string]string{}
							}
							portBusses[k][strings.ToUpper(o.Port)] = b.Name
							continue
						}
						items = append(items, it)
					}
					seg.Items = items
				}
				b.Name = in.Path + b.Name
			}
		}
		x.ns.Sheets.Sheets = append(x.ns.Sheets.Sheets, c)
		label := strconv.Itoa(si + 1)
		if module != "" {
			label = module + ":" + label
		}
		x.fl.SheetLabels = append(x.fl.SheetLabels, label)
		in.Sheets = append(in.Sheets, len(x.ns.Sheets.Sheets)-1)
		if sh.Moduleinsts != nil {
			for _, mi := range sh.Moduleinsts.Moduleinsts {
				k := strings.ToUpper(mi.Name)
				subs = append(subs, pending{mi, portNets[k], portBusses[k]})
			}
		}
	}
	for _, p := range subs {
		m := FindModule(x.s, p.mi.Module)
		if m == nil {
			continue
		}
		sub := &Inst{Path: in.Path + p.mi.Name + ":", Module: m, Moduleinst: p.mi, Parent: in, ports: p.ports, Variant: p.mi.Modulevariant}
		if in.Module == nil && p.mi.Offset > 0 {
			sub.Offset = p.mi.Offset
		}
		if sub.ports == nil {
			sub.ports = map[string]outerNet{}
		}
		// Only ports the module defines connect (net ports to nets, bus
		// ports to busses).
		for k := range sub.ports {
			if port := FindPort(m, k); port == nil || IsBusPort(port.Name) {
				delete(sub.ports, k)
			}
		}
		in.busPortNets(m, p.busses, sub.ports)
		x.fl.Insts = append(x.fl.Insts, sub)
		x.expand(sub, m.Parts, m.Sheets, m.Name)
	}
}

// powerPins makes the implicit nets of module parts' power pins explicit:
// a power pin on no net is on the net named like the pin, which in a
// module is local to the instance (and may be exported by a port). The
// net goes on the sheet of the pin's gate, or on a "* none *" sheet for
// gates that aren't placed.
func (x *expander) powerPins() {
	wired := map[[3]string]bool{}
	placed := map[[2]string]int{}
	for si, sh := range x.ns.Sheets.Sheets {
		if sh.Nets != nil {
			for _, n := range sh.Nets.Nets {
				for _, seg := range n.Segments {
					for _, it := range seg.Items {
						if pr, ok := it.(*eagle.Pinref); ok {
							wired[[3]string{pr.Part, pr.Gate, pr.Pin}] = true
						}
					}
				}
			}
		}
		if sh.Instances != nil {
			for _, i := range sh.Instances.Instances {
				if _, ok := placed[[2]string{i.Part, i.Gate}]; !ok {
					placed[[2]string{i.Part, i.Gate}] = si
				}
			}
		}
	}
	for _, p := range x.ns.Parts.Parts {
		in := x.fl.PartInst[p.Name]
		if in == nil || in.Module == nil {
			continue // main parts keep their implicit (global) nets
		}
		lib, ds := x.deviceset(p)
		if ds == nil || ds.Gates == nil || lib.Symbols == nil {
			continue
		}
		for _, g := range ds.Gates.Gates {
			sym := symbol(lib, g.Symbol)
			if sym == nil {
				continue
			}
			for _, it := range sym.Items {
				pin, ok := it.(*eagle.Pin)
				if !ok || pin.Direction != "pwr" || wired[[3]string{p.Name, g.Name, pin.Name}] {
					continue
				}
				var sh *eagle.Sheet
				if si, ok := placed[[2]string{p.Name, g.Name}]; ok {
					sh = x.ns.Sheets.Sheets[si]
				} else {
					sh = x.noneSheet()
				}
				name := pin.Name
				if i := strings.LastIndex(name, "@"); i > 0 {
					name = name[:i]
				}
				net := in.NetName(name)
				if sh.Nets == nil {
					sh.Nets = eagle.NewNets()
				}
				pr := eagle.NewPinref()
				pr.Part, pr.Gate, pr.Pin = p.Name, g.Name, pin.Name
				seg := eagle.NewSegment()
				seg.Items = append(seg.Items, pr)
				n := eagle.NewNet()
				n.Name = net
				n.Class = in.netClass(name, 0)
				n.Segments = append(n.Segments, seg)
				sh.Nets.Nets = append(sh.Nets.Nets, n)
			}
		}
	}
}

func (x *expander) noneSheet() *eagle.Sheet {
	if x.none == nil {
		x.none = eagle.NewSheet()
		x.ns.Sheets.Sheets = append(x.ns.Sheets.Sheets, x.none)
		x.fl.SheetLabels = append(x.fl.SheetLabels, "* none *")
	}
	return x.none
}

func (x *expander) deviceset(p *eagle.Part) (*eagle.Library, *eagle.Deviceset) {
	if x.ns.Libraries == nil {
		return nil, nil
	}
	for _, l := range x.ns.Libraries.Libraries {
		if l.Name.V != p.Library || l.Urn != p.LibraryUrn || l.Devicesets == nil {
			continue
		}
		for _, ds := range l.Devicesets.Devicesets {
			if ds.Name == p.Deviceset {
				return l, ds
			}
		}
	}
	return nil, nil
}

func symbol(l *eagle.Library, name string) *eagle.Symbol {
	if l == nil || l.Symbols == nil {
		return nil
	}
	for _, s := range l.Symbols.Symbols {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// Instances returns the instances of a module (all uses, nested ones
// included), in Flatten's order.
func (fl *Flat) Instances(m *eagle.Module) []*Inst {
	var out []*Inst
	for _, in := range fl.Insts {
		if in.Module == m {
			out = append(out, in)
		}
	}
	return out
}
