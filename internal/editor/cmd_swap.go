package editor

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

func init() {
	register("GATESWAP", func(e *Editor) Command { return &gateswapCmd{} })
	register("PINSWAP", func(e *Editor) Command { return &pinswapCmd{} })
	register("REPLACE", func(e *Editor) Command { return &replaceCmd{} })
	register("UPDATE", func(e *Editor) Command { return &updateCmd{} })
}

// --- GATESWAP --------------------------------------------------------------------

// gateRef is a gate of a part, placed (in) or not.
type gateRef struct {
	part, gate string
	in         *eagle.Instance
}

// findGate resolves a gate by its displayed name (part name followed by
// the gate name, or just the part name for single-gate parts).
func (e *Editor) findGate(name string) (gateRef, bool) {
	s := e.File.Drawing.Schematic
	if s == nil || s.Parts == nil {
		return gateRef{}, false
	}
	for _, p := range s.Parts.Parts {
		_, ds, _ := e.partDeviceset(p)
		if ds == nil || ds.Gates == nil {
			continue
		}
		for _, g := range ds.Gates.Gates {
			disp := p.Name + g.Name
			if len(ds.Gates.Gates) == 1 {
				disp = p.Name
			}
			if strings.EqualFold(disp, name) || strings.EqualFold(p.Name+g.Name, name) {
				return gateRef{p.Name, g.Name, e.instanceOf(p.Name, g.Name)}, true
			}
		}
	}
	return gateRef{}, false
}

func (e *Editor) instanceOf(part, gate string) *eagle.Instance {
	for _, sh := range e.File.Drawing.Schematic.Sheets.Sheets {
		if sh.Instances == nil {
			continue
		}
		for _, in := range sh.Instances.Instances {
			if in.Part == part && in.Gate == gate {
				return in
			}
		}
	}
	return nil
}

func (e *Editor) gateSwaplevel(part, gate string) (int, string) {
	p := e.partByName(part)
	if p == nil {
		return 0, ""
	}
	_, ds, _ := e.partDeviceset(p)
	if ds == nil || ds.Gates == nil {
		return 0, ""
	}
	for _, g := range ds.Gates.Gates {
		if g.Name == gate {
			return g.Swaplevel, g.Symbol
		}
	}
	return 0, ""
}

// gateswap exchanges two gates: each placed instance takes the other
// gate's identity, and the pinrefs follow.
func (e *Editor) gateswap(a, b gateRef) error {
	la, sa := e.gateSwaplevel(a.part, a.gate)
	lb, sb := e.gateSwaplevel(b.part, b.gate)
	if la == 0 || la != lb || sa != sb {
		return fmt.Errorf("GATESWAP: %s%s and %s%s are not swappable", a.part, a.gate, b.part, b.gate)
	}
	if a.in == nil && b.in == nil {
		return nil
	}
	e.Change()
	if a.in != nil {
		a.in.Part, a.in.Gate = b.part, b.gate
	}
	if b.in != nil {
		b.in.Part, b.in.Gate = a.part, a.gate
	}
	for _, sh := range e.File.Drawing.Schematic.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			for _, s := range n.Segments {
				for _, it := range s.Items {
					pr, ok := it.(*eagle.Pinref)
					if !ok {
						continue
					}
					switch {
					case pr.Part == a.part && pr.Gate == a.gate:
						pr.Part, pr.Gate = b.part, b.gate
					case pr.Part == b.part && pr.Gate == b.gate:
						pr.Part, pr.Gate = a.part, a.gate
					}
				}
			}
		}
	}
	for _, p := range []string{a.part, b.part} {
		if len(e.placedGates(p)) == 0 {
			e.deletePart(p)
		}
	}
	e.purgeLibraries()
	return nil
}

type gateswapCmd struct{ picked []gateRef }

func (c *gateswapCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	g, ok := e.findGate(t.Text)
	if !ok {
		if _, err := lookupCommand(t.Text); err == nil {
			return false, nil
		}
		return true, fmt.Errorf("GATESWAP: gate %s not found", t.Text)
	}
	return true, c.add(e, g)
}

func (c *gateswapCmd) add(e *Editor, g gateRef) error {
	c.picked = append(c.picked, g)
	if len(c.picked) == 2 {
		err := e.gateswap(c.picked[0], c.picked[1])
		c.picked = nil
		return err
	}
	return nil
}

func (c *gateswapCmd) Click(e *Editor, cl Click) error {
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RInstance })
	if !ok {
		return nil
	}
	in := h.Obj.(*eagle.Instance)
	if lvl, _ := e.gateSwaplevel(in.Part, in.Gate); lvl == 0 {
		// Eagle names the gate as the status bar does (P1, IC1A).
		name := in.Part
		if len(e.PartGates(in.Part)) > 1 {
			name += in.Gate
		}
		return fmt.Errorf("Can't swap gate %s", name)
	}
	return c.add(e, gateRef{in.Part, in.Gate, in})
}

func (c *gateswapCmd) End(e *Editor) error { c.picked = nil; return nil }

// --- PINSWAP ---------------------------------------------------------------------

type pinswapCmd struct {
	pad   *scene.Contact
	first *pinHit
}

func (c *pinswapCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }

func (c *pinswapCmd) Click(e *Editor, cl Click) error {
	if e.Kind == Board {
		return c.clickBoard(e, cl)
	}
	// The nearest pin at any distance (Eagle: clicks on a part's middle
	// and in empty space all name a pin).
	h, ok := e.pinAt(cl.At, math.Inf(1))
	if !ok {
		return nil
	}
	if e.pinSwaplevel(h) == 0 {
		return fmt.Errorf("Pin %s has SwapLevel 0 and therefore can't be swapped!", h.pin)
	}
	if c.first == nil {
		c.first = &h
		return nil
	}
	a, b := *c.first, h
	c.first = nil
	if a.part != b.part || a.gate != b.gate || a.pin == b.pin {
		return errors.New("PINSWAP: pins must belong to the same gate")
	}
	in := e.instanceOf(a.part, a.gate)
	sym := e.instanceSymbol(in)
	level := map[string]int{}
	if sym != nil {
		for _, it := range sym.Items {
			if p, ok := it.(*eagle.Pin); ok {
				level[p.Name] = p.Swaplevel
			}
		}
	}
	if level[a.pin] == 0 || level[a.pin] != level[b.pin] {
		return fmt.Errorf("PINSWAP: pins %s and %s are not swappable", a.pin, b.pin)
	}
	e.Change()
	for _, sh := range e.File.Drawing.Schematic.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			for _, s := range n.Segments {
				for _, it := range s.Items {
					if pr, ok := it.(*eagle.Pinref); ok && pr.Part == a.part && pr.Gate == a.gate {
						switch pr.Pin {
						case a.pin:
							pr.Pin = b.pin
						case b.pin:
							pr.Pin = a.pin
						}
					}
				}
			}
		}
	}
	// The wires follow their connection to the other pin.
	e.dragConnected([]connPoint{{a.pin, a.at}, {b.pin, b.at}}, []connPoint{{a.pin, b.at}, {b.pin, a.at}})
	return nil
}

// pinSwaplevel is the swap level of a clicked pin.
func (e *Editor) pinSwaplevel(h pinHit) int {
	if sym := e.instanceSymbol(e.instanceOf(h.part, h.gate)); sym != nil {
		for _, it := range sym.Items {
			if p, ok := it.(*eagle.Pin); ok && p.Name == h.pin {
				return p.Swaplevel
			}
		}
	}
	return 0
}

func (c *pinswapCmd) End(e *Editor) error { c.first, c.pad = nil, nil; return nil }

// --- REPLACE ---------------------------------------------------------------------

type replaceCmd struct {
	args []string
	dev  string
}

func (c *replaceCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	if t.Kind == command.Word && len(c.args) == 0 && c.dev == "" {
		if _, err := lookupCommand(t.Text); err == nil && e.partByName(t.Text) == nil && e.elementByName(t.Text) == nil {
			return false, nil
		}
	}
	c.args = append(c.args, t.Text)
	if len(c.args) == 2 {
		err := e.replaceDevice(c.args[0], c.args[1])
		c.args = nil
		return true, err
	}
	return true, nil
}

func (c *replaceCmd) Click(e *Editor, cl Click) error {
	if len(c.args) == 1 {
		c.dev, c.args = c.args[0], nil
	}
	if c.dev == "" {
		return errors.New("REPLACE: no device given")
	}
	if err := e.requireDefaultVariant("Replace"); err != nil {
		return err
	}
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RInstance || r.Kind == RElement })
	if !ok {
		return nil
	}
	name := ""
	switch o := h.Obj.(type) {
	case *eagle.Instance:
		name = o.Part
	case *eagle.Element:
		name = o.Name
	}
	return e.replaceDevice(name, c.dev)
}

func (c *replaceCmd) End(e *Editor) error { c.args = nil; return nil }

// symbolPinsByName returns pin positions by name for an instance.
func (e *Editor) symbolPinsByName(in *eagle.Instance) map[string]geom.Pt {
	m := map[string]geom.Pt{}
	for _, c := range e.instancePins(in) {
		m[c.name] = c.at
	}
	return m
}

// replaceDevice gives a part (schematic) or element (board) another device or
// package; wires attached to pins and pads follow them by name.
func (e *Editor) replaceDevice(name, dev string) error {
	switch e.Kind {
	case Schematic:
		p := e.partByName(name)
		if p == nil {
			return fmt.Errorf("REPLACE: part %s not found", name)
		}
		d, err := e.FindDevice(dev)
		if err != nil {
			return err
		}
		// The new device must have the placed gates.
		placed := e.placedGates(p.Name)
		for g := range placed {
			ok := false
			if d.Deviceset.Gates != nil {
				for _, x := range d.Deviceset.Gates.Gates {
					ok = ok || x.Name == g
				}
			}
			if !ok {
				return fmt.Errorf("REPLACE: %s has no gate %s", d.FullName(), g)
			}
		}
		e.Change()
		var ins []*eagle.Instance
		var before []map[string]geom.Pt
		for _, sh := range e.File.Drawing.Schematic.Sheets.Sheets {
			if sh.Instances == nil {
				continue
			}
			for _, in := range sh.Instances.Instances {
				if in.Part == p.Name {
					ins = append(ins, in)
					before = append(before, e.symbolPinsByName(in))
				}
			}
		}
		e.mergeLayers(d.Lib)
		lib := drawingLibrary(&e.File.Drawing.Schematic.Libraries, d.Lib)
		copyDeviceset(lib, d.Lib, d.Deviceset)
		p.Library, p.LibraryUrn = d.Lib.Name.Or(""), d.Lib.Urn
		p.Deviceset, p.Device, p.Technology = d.Deviceset.Name, d.Device.Name, d.Tech
		saved := e.Sheet
		for i, in := range ins {
			after := e.symbolPinsByName(in)
			var b, a []connPoint
			for n, at := range before[i] {
				if q, ok := after[n]; ok {
					b = append(b, connPoint{n, at})
					a = append(a, connPoint{n, q})
				}
			}
			e.Sheet = e.sheetOf(in)
			e.dragConnected(b, a)
		}
		e.Sheet = saved
		e.purgeLibraries()
		return nil
	case Board:
		el := e.elementByName(name)
		if el == nil {
			return fmt.Errorf("REPLACE: element %s not found", name)
		}
		l, pkg, err := e.FindPackage(dev)
		if err != nil {
			return err
		}
		// The contacts carry over by pad name, or with SET REPLACE_SAME
		// COORDS by place (tools/parity brd-replace-same-*).
		rename, err := e.replacePads(el, pkg)
		if err != nil {
			return err
		}
		e.Change()
		e.renameContacts(el.Name, rename)
		before := e.elementPads(el)
		e.mergeLayers(l)
		lib := drawingLibrary(&e.File.Drawing.Board.Libraries, l)
		copyPackage(lib, l, pkg.Name)
		el.Library, el.LibraryUrn, el.Package = l.Name.Or(""), l.Urn, pkg.Name
		after := e.elementPads(el)
		pos := map[string]geom.Pt{}
		for _, c := range after {
			pos[c.name] = c.at
		}
		var b, a []connPoint
		for _, c := range before {
			if q, ok := pos[c.name]; ok {
				b = append(b, c)
				a = append(a, connPoint{c.name, q})
			}
		}
		e.dragConnected(b, a)
		e.purgeLibraries()
		e.ratsDirty = true
		return nil
	}
	return errors.New("REPLACE: only in a schematic or board")
}

// replacePads says how an element's connected pads carry over to package
// pkg: old pad name to new. By name (SET REPLACE_SAME NAMES, the default)
// every connected pad must be there ("Can't replace P1 with P2. Contacts do
// not match by their names."); by COORDS each goes to the new pad at its
// place.
func (e *Editor) replacePads(el *eagle.Element, pkg *eagle.Package) (map[string]string, error) {
	newAt := map[[2]eagle.Coord]string{}
	newNames := map[string]bool{}
	for _, it := range pkg.Items {
		switch o := it.(type) {
		case *eagle.Pad:
			newAt[[2]eagle.Coord{o.X, o.Y}], newNames[o.Name] = o.Name, true
		case *eagle.Smd:
			newAt[[2]eagle.Coord{o.X, o.Y}], newNames[o.Name] = o.Name, true
		}
	}
	old := e.elementPackage(el)
	oldAt := map[string][2]eagle.Coord{}
	if old != nil {
		for _, it := range old.Items {
			switch o := it.(type) {
			case *eagle.Pad:
				oldAt[o.Name] = [2]eagle.Coord{o.X, o.Y}
			case *eagle.Smd:
				oldAt[o.Name] = [2]eagle.Coord{o.X, o.Y}
			}
		}
	}
	coords := strings.EqualFold(e.settings().Option("REPLACE_SAME"), "COORDS")
	rename := map[string]string{}
	for _, pad := range e.connectedPads(el.Name) {
		if !coords {
			if !newNames[pad] {
				return nil, fmt.Errorf("Can't replace %s with %s. Contacts do not match by their names.", el.Package, pkg.Name)
			}
			continue
		}
		n, ok := newAt[oldAt[pad]]
		if !ok {
			// Eagle's exact text for this case is unknown; this one follows
			// the message for names.
			return nil, fmt.Errorf("Can't replace %s with %s. Contacts do not match by their coordinates.", el.Package, pkg.Name)
		}
		rename[pad] = n
	}
	return rename, nil
}

// connectedPads are the pads of an element named in signals.
func (e *Editor) connectedPads(el string) []string {
	var out []string
	b := e.File.Drawing.Board
	if b.Signals == nil {
		return nil
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if cr, ok := it.(*eagle.Contactref); ok && cr.Element == el {
				out = append(out, cr.Pad)
			}
		}
	}
	return out
}

// renameContacts gives an element's contactrefs their new pad names,
// each where it was (tools/parity brd-replace-same-coords; the signal
// there holds the pads as SIGNAL stores them, the second one first).
func (e *Editor) renameContacts(el string, rename map[string]string) {
	if len(rename) == 0 {
		return
	}
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if cr, ok := it.(*eagle.Contactref); ok && cr.Element == el {
				if n, ok := rename[cr.Pad]; ok {
					cr.Pad = n
				}
			}
		}
	}
}

// sheetOf returns the index of the sheet holding an instance.
func (e *Editor) sheetOf(in *eagle.Instance) int {
	for i, sh := range e.File.Drawing.Schematic.Sheets.Sheets {
		if sh.Instances != nil {
			for _, x := range sh.Instances.Instances {
				if x == in {
					return i
				}
			}
		}
	}
	return e.Sheet
}

// purgeLibraries removes library objects that no part or element uses any
// more, as Eagle does after REPLACE.
func (e *Editor) purgeLibraries() {
	d := e.File.Drawing
	type use struct{ ds, sym, pkg map[string]bool }
	uses := map[string]*use{}
	get := func(lib string) *use {
		u := uses[lib]
		if u == nil {
			u = &use{map[string]bool{}, map[string]bool{}, map[string]bool{}}
			uses[lib] = u
		}
		return u
	}
	var ls *eagle.Libraries
	switch {
	case d.Schematic != nil:
		ls = d.Schematic.Libraries
		if d.Schematic.Parts != nil {
			for _, p := range d.Schematic.Parts.Parts {
				get(p.Library).ds[p.Deviceset] = true
			}
		}
	case d.Board != nil:
		ls = d.Board.Libraries
		if d.Board.Elements != nil {
			for _, el := range d.Board.Elements.Elements {
				get(el.Library).pkg[el.Package] = true
			}
		}
	}
	if ls == nil {
		return
	}
	var keep []*eagle.Library
	for _, l := range ls.Libraries {
		u := get(l.Name.Or(""))
		if l.Devicesets != nil {
			var dss []*eagle.Deviceset
			for _, ds := range l.Devicesets.Devicesets {
				if !u.ds[ds.Name] {
					continue
				}
				dss = append(dss, ds)
				if ds.Gates != nil {
					for _, g := range ds.Gates.Gates {
						u.sym[g.Symbol] = true
					}
				}
				if ds.Devices != nil {
					for _, dev := range ds.Devices.Devices {
						if dev.Package.Set {
							u.pkg[dev.Package.V] = true
						}
					}
				}
			}
			l.Devicesets.Devicesets = dss
		}
		if l.Symbols != nil {
			var ss []*eagle.Symbol
			for _, s := range l.Symbols.Symbols {
				if u.sym[s.Name] {
					ss = append(ss, s)
				}
			}
			l.Symbols.Symbols = ss
		}
		if l.Packages != nil {
			var ps []*eagle.Package
			for _, p := range l.Packages.Packages {
				if u.pkg[p.Name] {
					ps = append(ps, p)
				}
			}
			l.Packages.Packages = ps
		}
		if len(u.ds)+len(u.pkg) > 0 {
			keep = append(keep, l)
		}
	}
	ls.Libraries = keep
}

// --- UPDATE ----------------------------------------------------------------------

type updateCmd struct{ args []string }

func (c *updateCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.args = append(c.args, t.Text)
	return true, nil
}
func (c *updateCmd) Click(e *Editor, cl Click) error { return nil }

func (c *updateCmd) End(e *Editor) error {
	args := c.args
	c.args = nil
	if e.Kind == Library {
		return e.updateLibrary(args)
	}
	if err := e.requireDefaultVariant("Update"); err != nil {
		return err
	}
	var srcs []*eagle.Library
	if len(args) == 0 {
		// "UPDATE;" (Library > Update all): every library of the drawing
		// from the library of its name in the library path, in use or not;
		// one not found is left as it is, without an error (Eagle's).
		srcs = e.libraryPathCopies()
	}
	for _, a := range args {
		p := a
		if !strings.EqualFold(filepath.Ext(p), ".lbr") {
			p += ".lbr"
		}
		if !filepath.IsAbs(p) && !strings.ContainsAny(p, `/\`) {
			p = e.settings().findLibraryFile(p)
		}
		l, err := LoadLibrary(p)
		if err != nil {
			return fmt.Errorf("UPDATE: %v", err)
		}
		srcs = append(srcs, l)
	}
	e.Change()
	for _, src := range srcs {
		e.updateFrom(src)
	}
	return nil
}

// libraryPathCopies are the library path's libraries named as the
// drawing's (the first directory that has one).
func (e *Editor) libraryPathCopies() []*eagle.Library {
	d := e.File.Drawing
	var ls *eagle.Libraries
	switch {
	case d.Schematic != nil:
		ls = d.Schematic.Libraries
	case d.Board != nil:
		ls = d.Board.Libraries
	}
	if ls == nil {
		return nil
	}
	var out []*eagle.Library
	seen := map[string]bool{}
	for _, l := range ls.Libraries {
		name := strings.ToLower(l.Name.Or(""))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		for _, dir := range e.settings().LibraryPath {
			p := filepath.Join(dir, l.Name.Or("")+".lbr")
			if _, err := os.Stat(p); err != nil {
				continue
			}
			if src, err := LoadLibrary(p); err == nil {
				out = append(out, src)
			}
			break
		}
	}
	return out
}

// updateFrom replaces the drawing's copies of a library's objects with the
// library's current versions; wires follow pins and pads that moved.
func (e *Editor) updateFrom(src *eagle.Library) {
	d := e.File.Drawing
	var ls *eagle.Libraries
	switch {
	case d.Schematic != nil:
		ls = d.Schematic.Libraries
	case d.Board != nil:
		ls = d.Board.Libraries
	}
	if ls == nil {
		return
	}
	dst := findLibrary(ls, src.Name.Or(""), src.Urn)
	if dst == nil {
		return
	}
	// Remember connection points, to drag wires after the update.
	type inst struct {
		in  *eagle.Instance
		pts map[string]geom.Pt
	}
	var insts []inst
	var els []*eagle.Element
	var elBefore [][]connPoint
	if d.Schematic != nil && d.Schematic.Sheets != nil {
		for _, sh := range d.Schematic.Sheets.Sheets {
			if sh.Instances != nil {
				for _, in := range sh.Instances.Instances {
					insts = append(insts, inst{in, e.symbolPinsByName(in)})
				}
			}
		}
	}
	if d.Board != nil && d.Board.Elements != nil {
		for _, el := range d.Board.Elements.Elements {
			els = append(els, el)
			elBefore = append(elBefore, e.elementPads(el))
		}
	}
	e.mergeLayers(src)
	if dst.Packages != nil && src.Packages != nil {
		for i, p := range dst.Packages.Packages {
			for _, s := range src.Packages.Packages {
				if s.Name == p.Name {
					dst.Packages.Packages[i] = eagle.Clone(s)
				}
			}
		}
	}
	if dst.Symbols != nil && src.Symbols != nil {
		for i, p := range dst.Symbols.Symbols {
			for _, s := range src.Symbols.Symbols {
				if s.Name == p.Name {
					dst.Symbols.Symbols[i] = eagle.Clone(s)
				}
			}
		}
	}
	if dst.Devicesets != nil && src.Devicesets != nil {
		for i, p := range dst.Devicesets.Devicesets {
			for _, s := range src.Devicesets.Devicesets {
				if s.Name == p.Name {
					c := eagle.Clone(s)
					dst.Devicesets.Devicesets[i] = c
					// New symbols or packages the device needs.
					if c.Gates != nil {
						for _, g := range c.Gates.Gates {
							copySymbol(dst, src, g.Symbol)
						}
					}
					if c.Devices != nil {
						for _, dev := range c.Devices.Devices {
							if dev.Package.Set {
								copyPackage(dst, src, dev.Package.V)
							}
						}
					}
				}
			}
		}
	}
	link3d(dst, src)
	if d.Schematic != nil {
		eagle.Normalize(e.File.Eagle)
	}
	saved := e.Sheet
	for _, it := range insts {
		after := e.symbolPinsByName(it.in)
		var b, a []connPoint
		for n, at := range it.pts {
			if q, ok := after[n]; ok && !q.Eq(at, 1e-9) {
				b = append(b, connPoint{n, at})
				a = append(a, connPoint{n, q})
			}
		}
		if len(b) > 0 {
			e.Sheet = e.sheetOf(it.in)
			e.dragConnected(b, a)
		}
	}
	e.Sheet = saved
	for i, el := range els {
		after := e.elementPads(el)
		pos := map[string]geom.Pt{}
		for _, c := range after {
			pos[c.name] = c.at
		}
		var b, a []connPoint
		for _, c := range elBefore[i] {
			if q, ok := pos[c.name]; ok && !q.Eq(c.at, 1e-9) {
				b = append(b, c)
				a = append(a, connPoint{c.name, q})
			}
		}
		if len(b) > 0 {
			e.dragConnected(b, a)
			e.ratsDirty = true
		}
	}
}

// clickBoard picks two pads of an element and swaps them: wires follow
// their pad, and the pads change signals. With an annotated schematic the
// corresponding pins are swapped there (they must be swappable).
func (c *pinswapCmd) clickBoard(e *Editor, cl Click) error {
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	var hit *scene.Contact
	bd := e.pickTolerance()
	for i := range sc.Contacts {
		ct := &sc.Contacts[i]
		if d := ct.At.Dist(cl.Pos); d <= bd {
			hit, bd = ct, d
		}
	}
	if hit == nil {
		return nil
	}
	if c.pad == nil {
		h := *hit
		c.pad = &h
		return nil
	}
	a, b := *c.pad, *hit
	c.pad = nil
	if a.Element != b.Element || a.Pad == b.Pad {
		return errors.New("PINSWAP: pads must belong to the same element")
	}
	if se := e.schematicEditor(); se != nil && se != e {
		p := se.partByName(a.Element)
		if p == nil {
			return errBackannotate
		}
		pa, ga := se.padPin(p, a.Pad)
		pb, gb := se.padPin(p, b.Pad)
		if pa == "" || pb == "" || ga != gb {
			return fmt.Errorf("PINSWAP: pads %s and %s are not swappable", a.Pad, b.Pad)
		}
		in := se.instanceOf(p.Name, ga)
		if in == nil {
			return fmt.Errorf("PINSWAP: gate %s of %s is not placed", ga, p.Name)
		}
		sym := se.instanceSymbol(in)
		level := map[string]int{}
		if sym != nil {
			for _, it := range sym.Items {
				if pn, ok := it.(*eagle.Pin); ok {
					level[pn.Name] = pn.Swaplevel
				}
			}
		}
		if level[pa] == 0 || level[pa] != level[pb] {
			return fmt.Errorf("PINSWAP: pins %s and %s are not swappable", pa, pb)
		}
		e.Change()
		saved := se.Sheet
		se.Sheet = se.sheetOf(in)
		pins := se.symbolPinsByName(in)
		se.swapPinrefs(p.Name, ga, pa, pb)
		se.dragConnected([]connPoint{{pa, pins[pa]}, {pb, pins[pb]}}, []connPoint{{pa, pins[pb]}, {pb, pins[pa]}})
		se.Sheet = saved
		se.modified()
		se.rev++
	} else {
		e.Change()
	}
	e.dragConnected([]connPoint{{a.Pad, a.At}, {b.Pad, b.At}}, []connPoint{{a.Pad, b.At}, {b.Pad, a.At}})
	e.swapContactrefs(a.Element, a.Pad, b.Pad)
	e.ratsDirty = true
	return nil
}

// padPin returns the pin and gate a pad of a part connects to.
func (e *Editor) padPin(p *eagle.Part, pad string) (pin, gate string) {
	_, _, dev := e.partDeviceset(p)
	if dev == nil || dev.Connects == nil {
		return "", ""
	}
	for _, c := range dev.Connects.Connects {
		for _, x := range strings.Fields(c.Pad) {
			if x == pad {
				return c.Pin, c.Gate
			}
		}
	}
	return "", ""
}

// swapPinrefs exchanges two pins of a gate in all pinrefs.
func (e *Editor) swapPinrefs(part, gate, a, b string) {
	for _, sh := range e.File.Drawing.Schematic.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			for _, s := range n.Segments {
				for _, it := range s.Items {
					if pr, ok := it.(*eagle.Pinref); ok && pr.Part == part && pr.Gate == gate {
						switch pr.Pin {
						case a:
							pr.Pin = b
						case b:
							pr.Pin = a
						}
					}
				}
			}
		}
	}
}

// swapContactrefs moves two pads of an element between their signals: each
// signal loses its contactref and gets the other pad's appended.
func (e *Editor) swapContactrefs(el, a, b string) {
	sigs := e.File.Drawing.Board.Signals
	if sigs == nil {
		return
	}
	var sa, sb *eagle.Signal
	for _, s := range sigs.Signals {
		items := s.Items[:0]
		for _, it := range s.Items {
			if cr, ok := it.(*eagle.Contactref); ok && cr.Element == el && (cr.Pad == a || cr.Pad == b) {
				if cr.Pad == a {
					sa = s
				} else {
					sb = s
				}
				continue
			}
			items = append(items, it)
		}
		s.Items = items
	}
	add := func(s *eagle.Signal, pad string) {
		if s == nil {
			return
		}
		cr := eagle.NewContactref()
		cr.Element, cr.Pad = el, pad
		s.Items = append(s.Items, cr)
	}
	add(sa, b)
	add(sb, a)
}

// ReplaceSame is SET REPLACE_SAME for the REPLACE toolbar: "NAMES" (the
// default) or "COORDS".
func (e *Editor) ReplaceSame() string {
	if strings.EqualFold(e.settings().Option("REPLACE_SAME"), "COORDS") {
		return "COORDS"
	}
	return "NAMES"
}

// SetReplaceSame sets it, as SET REPLACE_SAME does, leaving REPLACE active.
func (e *Editor) SetReplaceSame(v string) {
	s := e.settings()
	if s.Options == nil {
		s.Options = map[string]string{}
	}
	s.Options["REPLACE_SAME"] = strings.ToUpper(v)
}
