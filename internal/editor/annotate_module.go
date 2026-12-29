package editor

import (
	"sort"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/hier"
)

// hierNetlist computes the signals of a hierarchical schematic in the
// order Eagle creates them: first the implicit nets of power pins, then
// the nets, each time going through the main schematic and then the
// modules (in file order), and for each part, pin or net through all
// instances of its module.
func (e *Editor) hierNetlist(fl *hier.Flat) []netlistEntry {
	var out []netlistEntry
	index := map[string]int{}
	add := func(name string, class int, c contact) {
		i, ok := index[strings.ToUpper(name)]
		if !ok {
			i = len(out)
			index[strings.ToUpper(name)] = i
			out = append(out, netlistEntry{name: name, class: class})
		}
		for _, x := range out[i].contacts {
			if x == c {
				return
			}
		}
		out[i].contacts = append(out[i].contacts, c)
	}
	// Instances by definition: the main schematic, then each module.
	type context struct {
		parts *eagle.Parts
		def   *eagle.Sheets
		insts []*hier.Inst
	}
	var ctxs []*context
	byDef := map[*eagle.Sheets]*context{}
	for _, in := range fl.Insts {
		c := byDef[in.Def]
		if c == nil {
			c = &context{parts: in.Parts, def: in.Def}
			byDef[in.Def] = c
			ctxs = append(ctxs, c)
		}
		c.insts = append(c.insts, in)
	}
	// Main first, then modules in file order.
	if s := fl.File.Drawing.Schematic; s != nil {
		order := map[*eagle.Sheets]int{}
		if src := fl.Insts[0]; src != nil {
			order[src.Def] = -1
		}
		for _, in := range fl.Insts {
			if in.Module != nil {
				if _, ok := order[in.Def]; !ok {
					order[in.Def] = len(order)
				}
			}
		}
		sort.SliceStable(ctxs, func(i, j int) bool { return order[ctxs[i].def] < order[ctxs[j].def] })
	}
	for _, c := range ctxs {
		explicit := map[[3]string]bool{}
		eachNet(c.def, func(n *eagle.Net) {
			for _, seg := range n.Segments {
				for _, it := range seg.Items {
					if pr, ok := it.(*eagle.Pinref); ok {
						explicit[[3]string{pr.Part, pr.Gate, pr.Pin}] = true
					}
				}
			}
		})
		var parts []*eagle.Part
		if c.parts != nil {
			parts = append(parts, c.parts.Parts...)
		}
		sort.SliceStable(parts, func(i, j int) bool { return parts[i].Name < parts[j].Name })
		for _, p := range parts {
			if !e.partHasPackage(p) {
				continue
			}
			lib, ds, _ := e.partDeviceset(p)
			if ds == nil || ds.Gates == nil || lib.Symbols == nil {
				continue
			}
			for _, g := range ds.Gates.Gates {
				for _, sym := range lib.Symbols.Symbols {
					if sym.Name != g.Symbol {
						continue
					}
					for _, it := range sym.Items {
						pn, ok := it.(*eagle.Pin)
						if !ok || pn.Direction != "pwr" || explicit[[3]string{p.Name, g.Name, pn.Name}] {
							continue
						}
						for _, in := range c.insts {
							for _, pad := range e.pinPads(p, g.Name, pn.Name) {
								add(in.NetName(pinBase(pn.Name)), 0, contact{in.PartName(p.Name), pad})
							}
						}
					}
				}
			}
		}
	}
	for _, c := range ctxs {
		parts := map[string]*eagle.Part{}
		if c.parts != nil {
			for _, p := range c.parts.Parts {
				parts[p.Name] = p
			}
		}
		eachNet(c.def, func(n *eagle.Net) {
			for _, in := range c.insts {
				name, class := in.NetName(n.Name), in.NetClass(n.Name, n.Class)
				has := false
				for _, seg := range n.Segments {
					for _, it := range seg.Items {
						pr, ok := it.(*eagle.Pinref)
						if !ok {
							continue
						}
						p := parts[pr.Part]
						if p == nil || !e.partHasPackage(p) {
							continue
						}
						for _, pad := range e.pinPads(p, pr.Gate, pr.Pin) {
							add(name, class, contact{in.PartName(p.Name), pad})
							has = true
						}
					}
				}
				if has {
					out[index[strings.ToUpper(name)]].class = class
				}
			}
		})
	}
	return out
}

// hierElementTexts moves the smashed texts of a new element of a
// hierarchical schematic to its origin: Eagle doesn't take their
// positions from the package there (for main parts neither).
func (e *Editor) hierElementTexts(el *eagle.Element) {
	if fl := e.hier.flat; fl == nil || !fl.Hierarchical {
		return
	}
	for _, a := range el.Attributes {
		if a.X.Set && a.Display != "off" {
			a.X, a.Y = eagle.Some(el.X), eagle.Some(el.Y)
		}
	}
}

// eachNet calls f for every net of a set of sheets, in order.
func eachNet(sheets *eagle.Sheets, f func(*eagle.Net)) {
	if sheets == nil {
		return
	}
	for _, sh := range sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			f(n)
		}
	}
}

// renameModuleElements renames the board elements of a module part
// renamed in the module (one per instance). It reports whether a module
// is being edited (whose parts have no element of their own name).
func (e *Editor) renameModuleElements(old, name string) bool {
	if e.hier.module == "" {
		return false
	}
	be := e.boardEditor()
	if be == nil || be == e {
		return true
	}
	fe := e.flatView()
	fl := fe.hier.flat
	if fl == nil {
		return true
	}
	m := e.curModule()
	for _, in := range fl.Insts {
		if in.Module != m {
			continue
		}
		// The flat view already has the new name.
		if el := be.elementByName(in.PartName(old)); el != nil {
			be.renameElementRefs(el, in.PartName(name))
		}
	}
	return true
}
