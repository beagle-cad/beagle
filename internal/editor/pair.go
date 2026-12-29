package editor

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

func init() {
	register("BOARD", func(e *Editor) Command { return &boardCmd{} })
}

// siblingPath returns the board of a schematic or the schematic of a
// board ("" for libraries).
func siblingPath(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	base := strings.TrimSuffix(path, filepath.Ext(path))
	switch ext {
	case ".sch":
		return base + ".brd"
	case ".brd":
		return base + ".sch"
	}
	return ""
}

// OpenProject opens a drawing; a schematic and a board of the same name
// open together and are linked for forward and back annotation when they
// are consistent.
func OpenProject(path string) (*Editor, error) {
	e, err := Open(path)
	if err != nil {
		return nil, err
	}
	sib := siblingPath(path)
	if sib == "" {
		return e, nil
	}
	if _, err := os.Stat(sib); err != nil {
		return e, nil
	}
	o, err := Open(sib)
	if err != nil {
		return e, nil
	}
	if len(Consistency(e, o)) == 0 {
		link(e, o)
	} else {
		// Not consistent: no annotation; ERC reports the differences.
		e.Unlinked, o.Unlinked = o, e
	}
	return e, nil
}

// link connects a schematic and a board editor.
func link(a, b *Editor) {
	a.Pair, b.Pair = a, b
	a.Pair, b.Pair = b, a
	b.hist = a.hist
	if a.Settings != nil {
		b.Settings = a.Settings
	}
}

// schematicEditor and boardEditor return the schematic and board editors
// of a pair.
func (e *Editor) schematicEditor() *Editor {
	if e.Kind == Schematic {
		return e
	}
	if e.Pair != nil && e.Pair.Kind == Schematic {
		// Back annotation works on the main schematic's parts.
		e.Pair.leaveModule()
		return e.Pair
	}
	return nil
}

func (e *Editor) boardEditor() *Editor {
	if e.Kind == Board {
		return e
	}
	if e.Pair != nil && e.Pair.Kind == Board {
		return e.Pair
	}
	return nil
}

// --- Netlist ------------------------------------------------------------------------

// contact is a pad of an element.
type contact struct{ element, pad string }

// netlistEntry is a signal the schematic asks for.
type netlistEntry struct {
	name     string
	class    int
	contacts []contact
}

// pinPads returns the pads a pin of a part connects to.
func (e *Editor) pinPads(p *eagle.Part, gate, pin string) []string {
	_, _, dev := e.partDeviceset(p)
	if dev == nil || dev.Connects == nil {
		return nil
	}
	for _, c := range dev.Connects.Connects {
		if c.Gate == gate && c.Pin == pin {
			return strings.Fields(c.Pad)
		}
	}
	return nil
}

// partHasPackage reports whether a part's device has a package (supply
// symbols and frames do not).
func (e *Editor) partHasPackage(p *eagle.Part) bool {
	_, _, dev := e.partDeviceset(p)
	return dev != nil && dev.Package.Set && dev.Package.V != ""
}

// pinDirection returns the direction of a pin of a gate of a part.
func (e *Editor) pinDirection(p *eagle.Part, gate, pin string) string {
	lib, ds, _ := e.partDeviceset(p)
	if ds == nil || ds.Gates == nil || lib.Symbols == nil {
		return ""
	}
	for _, g := range ds.Gates.Gates {
		if g.Name != gate {
			continue
		}
		for _, s := range lib.Symbols.Symbols {
			if s.Name != g.Symbol {
				continue
			}
			for _, it := range s.Items {
				if pn, ok := it.(*eagle.Pin); ok && pn.Name == pin {
					if pn.Direction == "" {
						return "io"
					}
					return pn.Direction
				}
			}
		}
	}
	return ""
}

// netlist computes the signals of a schematic: implicit connections of
// power pins first (to the net named like the pin), then the nets in
// sheet order. Only parts with a package contribute contacts.
func (e *Editor) netlist() []netlistEntry {
	if fl := e.hier.flat; fl != nil && fl.Hierarchical {
		return e.hierNetlist(fl)
	}
	s := e.File.Drawing.Schematic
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
	ensure := func(name string, class int) {
		if _, ok := index[strings.ToUpper(name)]; !ok {
			index[strings.ToUpper(name)] = len(out)
			out = append(out, netlistEntry{name: name, class: class})
		}
	}
	explicit := map[[3]string]bool{}
	if s.Sheets != nil {
		for _, sh := range s.Sheets.Sheets {
			if sh.Nets == nil {
				continue
			}
			for _, n := range sh.Nets.Nets {
				for _, seg := range n.Segments {
					for _, it := range seg.Items {
						if pr, ok := it.(*eagle.Pinref); ok {
							explicit[[3]string{pr.Part, pr.Gate, pr.Pin}] = true
						}
					}
				}
			}
		}
	}
	var parts []*eagle.Part
	if s.Parts != nil {
		parts = append(parts, s.Parts.Parts...)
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
					for _, pad := range e.pinPads(p, g.Name, pn.Name) {
						add(pn.Name, 0, contact{p.Name, pad})
					}
				}
			}
		}
	}
	if s.Sheets != nil {
		for _, sh := range s.Sheets.Sheets {
			if sh.Nets == nil {
				continue
			}
			for _, n := range sh.Nets.Nets {
				hasContact := false
				for _, seg := range n.Segments {
					for _, it := range seg.Items {
						pr, ok := it.(*eagle.Pinref)
						if !ok {
							continue
						}
						p := e.partByName(pr.Part)
						if p == nil || !e.partHasPackage(p) {
							continue
						}
						for _, pad := range e.pinPads(p, pr.Gate, pr.Pin) {
							add(n.Name, n.Class, contact{p.Name, pad})
							hasContact = true
						}
					}
				}
				if hasContact {
					ensure(n.Name, n.Class)
					out[index[strings.ToUpper(n.Name)]].class = n.Class
				}
			}
		}
	}
	return out
}

// --- Elements -----------------------------------------------------------------------

// elementValue is the value of the element of a part: the part's value,
// nothing for user-value devices, or the full device name.
func (e *Editor) elementValue(p *eagle.Part) string {
	if cur := e.File.Drawing.Schematic.Variantdefs.Current(); cur != "" {
		return e.elementValueIn(p, cur) // the current assembly variant's
	}
	if p.Value.Set {
		return p.Value.V
	}
	_, ds, dev := e.partDeviceset(p)
	if ds == nil || ds.Uservalue || dev == nil {
		return ""
	}
	return deviceName(ds.Name, p.Technology, dev.Name)
}

// newElement creates the board element of a part (not yet placed).
func (e *Editor) newElement(b *eagle.Board, p *eagle.Part, at geom.Pt) *eagle.Element {
	slib, _, dev := e.partDeviceset(p)
	blib := drawingLibrary(&b.Libraries, slib)
	appendPackage(blib, slib, dev.Package.V)
	el := eagle.NewElement()
	el.Name = p.Name
	el.Library, el.LibraryUrn = p.Library, p.LibraryUrn
	el.Package = dev.Package.V
	el.Value = e.elementValue(p)
	el.Populate = p.State(e.File.Drawing.Schematic.Variantdefs.Current()).Populate
	el.X, el.Y = coord(at.X), coord(at.Y)
	el.Smashed = true
	// The technology's attributes come first, hidden.
	if dev.Technologies != nil {
		for _, t := range dev.Technologies.Technologies {
			if t.Name != p.Technology {
				continue
			}
			for _, ta := range t.Attributes {
				a := eagle.NewAttribute()
				a.Name, a.Value = ta.Name, ta.Value
				a.X, a.Y = eagle.Some(eagle.Coord(0)), eagle.Some(eagle.Coord(0))
				a.Size, a.Layer = eagle.Some(eagle.FromMM(1.778)), eagle.Some(27)
				a.Display = "off"
				el.Attributes = append(el.Attributes, a)
			}
		}
	}
	if pkg := findPackage(blib, el.Package); pkg != nil {
		el.Attributes = append(el.Attributes, scene.SmashTexts(pkg.Items, geom.Placement(at.X, at.Y, false, 0))...)
	}
	e.hierElementTexts(el)
	return el
}

func findPackage(l *eagle.Library, name string) *eagle.Package {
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

// appendPackage copies a package to the end of a library's package list
// (the board's copy lists packages in the order elements need them).
func appendPackage(dst, src *eagle.Library, name string) {
	if findPackage(dst, name) != nil || findPackage(src, name) == nil {
		return
	}
	if dst.Packages == nil {
		dst.Packages = eagle.NewPackages()
	}
	dst.Packages.Packages = append(dst.Packages.Packages, eagle.Clone(findPackage(src, name)))
}

// insertPackage copies a package into a library's package list in name
// order, as Eagle's board takes the package of a part given another one
// (CHANGE PACKAGE: DIP2 between DIL14 and R0805).
func insertPackage(dst, src *eagle.Library, name string) {
	if findPackage(dst, name) != nil || findPackage(src, name) == nil {
		return
	}
	if dst.Packages == nil {
		dst.Packages = eagle.NewPackages()
	}
	ps := dst.Packages.Packages
	i := 0
	for i < len(ps) && strings.Compare(ps[i].Name, name) < 0 {
		i++
	}
	dst.Packages.Packages = append(ps[:i:i], append([]*eagle.Package{eagle.Clone(findPackage(src, name))}, ps[i:]...)...)
}

// techAttributes makes an element's technology attributes those of its
// device and technology: attributes of the deviceset's other devices'
// technologies go, the new ones come hidden at the element's origin (as
// newElement makes them).
func techAttributes(el *eagle.Element, ds *eagle.Deviceset, dev *eagle.Device, tech string) {
	want := map[string]eagle.Opt[string]{}
	var order []string
	if dev.Technologies != nil {
		for _, t := range dev.Technologies.Technologies {
			if t.Name != tech {
				continue
			}
			for _, ta := range t.Attributes {
				want[upper(ta.Name)] = ta.Value
				order = append(order, ta.Name)
			}
		}
	}
	techNames := map[string]bool{}
	if ds.Devices != nil {
		for _, d := range ds.Devices.Devices {
			if d.Technologies == nil {
				continue
			}
			for _, t := range d.Technologies.Technologies {
				for _, ta := range t.Attributes {
					techNames[upper(ta.Name)] = true
				}
			}
		}
	}
	var keep []*eagle.Attribute
	have := map[string]bool{}
	for _, a := range el.Attributes {
		n := upper(a.Name)
		if _, ok := want[n]; !ok && techNames[n] {
			continue
		}
		if v, ok := want[n]; ok {
			a.Value = v
		}
		have[n] = true
		keep = append(keep, a)
	}
	var add []*eagle.Attribute
	for _, n := range order {
		if have[upper(n)] {
			continue
		}
		a := eagle.NewAttribute()
		a.Name, a.Value = n, want[upper(n)]
		a.X, a.Y = eagle.Some(el.X), eagle.Some(el.Y)
		a.Size, a.Layer = eagle.Some(eagle.FromMM(1.778)), eagle.Some(27)
		a.Display = "off"
		add = append(add, a)
	}
	el.Attributes = append(add, keep...)
}

// packageBounds returns the extent of a package's copper and drawing.
func packageBounds(pkg *eagle.Package) geom.Rect {
	r := geom.EmptyRect()
	add := func(x, y float64) { r = r.Union(geom.Rect{Min: geom.Pt{X: x, Y: y}, Max: geom.Pt{X: x, Y: y}}) }
	for _, it := range pkg.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			add(o.X1.MM(), o.Y1.MM())
			add(o.X2.MM(), o.Y2.MM())
		case *eagle.Pad:
			d := math.Max(o.Diameter.MM(), o.Drill.MM()*2)
			add(o.X.MM()-d/2, o.Y.MM()-d/2)
			add(o.X.MM()+d/2, o.Y.MM()+d/2)
		case *eagle.Smd:
			add(o.X.MM()-o.Dx.MM()/2, o.Y.MM()-o.Dy.MM()/2)
			add(o.X.MM()+o.Dx.MM()/2, o.Y.MM()+o.Dy.MM()/2)
		case *eagle.Circle:
			add(o.X.MM()-o.Radius.MM(), o.Y.MM()-o.Radius.MM())
			add(o.X.MM()+o.Radius.MM(), o.Y.MM()+o.Radius.MM())
		case *eagle.Rectangle:
			add(o.X1.MM(), o.Y1.MM())
			add(o.X2.MM(), o.Y2.MM())
		}
	}
	if r.Empty() {
		return geom.Rect{Min: geom.Pt{X: -1.27, Y: -1.27}, Max: geom.Pt{X: 1.27, Y: 1.27}}
	}
	return r
}

// placeNewElements places elements to the left of the board area in rows,
// largest first, on a 1.27 mm grid (Beagle's own arrangement).
func placeNewElements(els []*eagle.Element, bounds map[*eagle.Element]geom.Rect, right float64) {
	order := append([]*eagle.Element{}, els...)
	sort.SliceStable(order, func(i, j int) bool {
		a, b := bounds[order[i]], bounds[order[j]]
		return a.W()*a.H() > b.W()*b.H()
	})
	const grid, gap, rowWidth = 1.27, 1.27, 50.0
	snap := func(v float64) float64 { return math.Round(v/grid) * grid }
	x, y, rowH := right-gap, 0.0, 0.0
	for _, el := range order {
		r := bounds[el]
		if x-r.W() < right-gap-rowWidth && rowH > 0 {
			x, y, rowH = right-gap, y+rowH+gap, 0
		}
		cx := snap(x - r.Max.X)
		cy := snap(y - r.Min.Y)
		el.X, el.Y = coord(cx), coord(cy)
		for _, a := range el.Attributes {
			if a.X.Set && a.Display != "off" { // technology attributes stay at (0 0)
				a.X.V += coord(cx)
				a.Y.V += coord(cy)
			}
		}
		x = cx + r.Min.X - gap
		rowH = math.Max(rowH, r.H())
	}
}

// --- BOARD ---------------------------------------------------------------------------

type boardCmd struct{}

func (c *boardCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }
func (c *boardCmd) Click(e *Editor, cl Click) error                { return nil }

func (c *boardCmd) End(e *Editor) error {
	if e.Kind != Schematic {
		return errors.New("BOARD: only in a schematic")
	}
	if e.Pair != nil {
		if a, ok := e.UI.(Application); ok {
			return a.OpenDrawing(e.Pair.Path)
		}
		return nil
	}
	if e.Path == "" {
		// The board takes the schematic's name: a new schematic is saved
		// first, under a name the user chooses.
		u, ok := e.UI.(SavePathUI)
		p := ""
		if ok {
			p, ok = u.AskSavePath(e)
		}
		if !ok {
			return errors.New("BOARD: save the schematic first (WRITE name.sch); the board takes its name")
		}
		if err := e.Save(p); err != nil {
			return err
		}
	}
	path := siblingPath(e.Path)
	if path != "" {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("BOARD: %s exists but is not consistent with the schematic", filepath.Base(path))
		}
	}
	if e.confirmChoice(fmt.Sprintf("The board %s does not exist.\n\nCreate from schematic?", path), []string{"Yes", "No"}, 0) != 0 {
		return nil
	}
	b, err := e.CreateBoard()
	if err != nil {
		return err
	}
	if a, ok := e.UI.(Application); ok {
		if o, ok := a.(interface{ ShowEditor(*Editor) }); ok {
			o.ShowEditor(b)
		}
	}
	return nil
}

// CreateBoard creates the board of a schematic: elements for the parts
// with packages, placed left of a 100 x 80 mm outline, and signals for the
// nets. The two are linked for annotation.
func (e *Editor) CreateBoard() (*Editor, error) {
	f := NewDrawing(Board)
	b := f.Drawing.Board
	// The board takes the schematic's extra layers.
	e.copyLayersTo(f.Drawing)
	outline := [][4]float64{{0, 0, 100, 0}, {100, 0, 100, 80}, {100, 80, 0, 80}, {0, 80, 0, 0}}
	for _, o := range outline {
		w := eagle.NewWire()
		w.X1, w.Y1, w.X2, w.Y2 = coord(o[0]), coord(o[1]), coord(o[2]), coord(o[3])
		w.Layer = 20
		b.Plain.Items = append(b.Plain.Items, w)
	}
	fe := e.flatView() // module instances expanded
	s := fe.File.Drawing.Schematic
	var parts []*eagle.Part
	if s.Parts != nil {
		parts = append(parts, s.Parts.Parts...)
	}
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].Name < parts[j].Name })
	bounds := map[*eagle.Element]geom.Rect{}
	var els []*eagle.Element
	for _, p := range parts {
		if !fe.partHasPackage(p) {
			continue
		}
		el := fe.newElement(b, p, geom.Pt{})
		if pkg := findPackage(findLibrary(b.Libraries, el.Library, el.LibraryUrn), el.Package); pkg != nil {
			bounds[el] = packageBounds(pkg)
		}
		els = append(els, el)
	}
	placeNewElements(els, bounds, 0)
	if b.Elements == nil {
		b.Elements = eagle.NewElements()
	}
	b.Elements.Elements = append(b.Elements.Elements, els...)
	// Net classes come with the schematic.
	if s.Classes != nil {
		b.Classes = eagle.Clone(s.Classes)
	}
	be, err := New(f, siblingPath(e.Path))
	if err != nil {
		return nil, err
	}
	be.Settings = e.Settings
	// BOARD clears the undo buffer, as Eagle's: what was done before the
	// board existed cannot be undone in the pair (tools/parity
	// research-undo-after-board-sch, -brd: three UNDOs after BOARD change
	// nothing in either drawing).
	e.clearHistory()
	link(e, be)
	be.syncSignals(fe.netlist())
	be.updateAirwires()
	be.modified()
	return be, nil
}

// copyLayersTo adds this drawing's layers that the other drawing lacks;
// layers of the other editor's range arrive hidden and inactive.
func (e *Editor) copyLayersTo(d *eagle.Drawing) {
	from := e.File.Drawing.Layers
	if from == nil {
		return
	}
	if d.Layers == nil {
		d.Layers = eagle.NewLayers()
	}
	have := map[int]bool{}
	for _, l := range d.Layers.Layers {
		have[l.Number] = true
	}
	board := d.Board != nil
	for _, l := range from.Layers {
		if have[l.Number] {
			continue
		}
		n := eagle.Clone(l)
		if (board && l.Number >= 88 && l.Number <= 99) || (!board && l.Number < 88) {
			n.Visible, n.Active = false, false
		}
		i := sort.Search(len(d.Layers.Layers), func(i int) bool { return d.Layers.Layers[i].Number > l.Number })
		d.Layers.Layers = append(d.Layers.Layers, nil)
		copy(d.Layers.Layers[i+1:], d.Layers.Layers[i:])
		d.Layers.Layers[i] = n
	}
}

// --- Forward annotation ----------------------------------------------------------------

// syncSignals makes the board's signals match a netlist: contactrefs are
// added and removed, signals are created, renamed (when a net was renamed)
// and deleted when nothing is left in them.
func (b *Editor) syncSignals(nl []netlistEntry) {
	brd := b.File.Drawing.Board
	if brd.Signals == nil {
		brd.Signals = eagle.NewSignals()
	}
	byName := map[string]*eagle.Signal{}
	for _, s := range brd.Signals.Signals {
		byName[strings.ToUpper(s.Name)] = s
	}
	wanted := map[string]bool{}
	for _, n := range nl {
		wanted[strings.ToUpper(n.name)] = true
	}
	contactsOf := func(s *eagle.Signal) map[contact]bool {
		m := map[contact]bool{}
		for _, it := range s.Items {
			if cr, ok := it.(*eagle.Contactref); ok {
				m[contact{cr.Element, cr.Pad}] = true
			}
		}
		return m
	}
	used := map[*eagle.Signal]bool{}
	for _, n := range nl {
		s := byName[strings.ToUpper(n.name)]
		if s == nil {
			// A renamed net: the signal (no longer wanted under its old
			// name) sharing the most contacts.
			best, bestN := (*eagle.Signal)(nil), 0
			for _, x := range brd.Signals.Signals {
				if used[x] || wanted[strings.ToUpper(x.Name)] {
					continue
				}
				have := contactsOf(x)
				k := 0
				for _, c := range n.contacts {
					if have[c] {
						k++
					}
				}
				if k > bestN {
					best, bestN = x, k
				}
			}
			if best != nil {
				delete(byName, strings.ToUpper(best.Name))
				best.Name = n.name
				byName[strings.ToUpper(n.name)] = best
				s = best
			}
		}
		if s == nil {
			s = eagle.NewSignal()
			s.Name = n.name
			brd.Signals.Signals = append(brd.Signals.Signals, s)
			byName[strings.ToUpper(n.name)] = s
		}
		used[s] = true
		s.Class = n.class
		want := map[contact]bool{}
		for _, c := range n.contacts {
			want[c] = true
		}
		// Drop contacts that left the net, then add new ones after the
		// existing contactrefs.
		have := map[contact]bool{}
		items := s.Items[:0]
		for _, it := range s.Items {
			if cr, ok := it.(*eagle.Contactref); ok {
				c := contact{cr.Element, cr.Pad}
				if !want[c] || have[c] {
					continue
				}
				have[c] = true
			}
			items = append(items, it)
		}
		s.Items = items
		last := 0
		for i, it := range s.Items {
			if _, ok := it.(*eagle.Contactref); ok {
				last = i + 1
			}
		}
		var add []eagle.Elem
		for _, c := range n.contacts {
			if !have[c] {
				cr := eagle.NewContactref()
				cr.Element, cr.Pad = c.element, c.pad
				add = append(add, cr)
				have[c] = true
			}
		}
		if len(add) > 0 {
			rest := append([]eagle.Elem{}, s.Items[last:]...)
			s.Items = append(append(s.Items[:last], add...), rest...)
		}
	}
	// Signals no net asks for lose their contacts; empty ones go away.
	var keep []*eagle.Signal
	for _, s := range brd.Signals.Signals {
		if !used[s] {
			items := s.Items[:0]
			for _, it := range s.Items {
				if _, ok := it.(*eagle.Contactref); ok {
					continue
				}
				if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
					continue
				}
				items = append(items, it)
			}
			s.Items = items
			if len(s.Items) == 0 {
				continue
			}
		}
		keep = append(keep, s)
	}
	brd.Signals.Signals = keep
}

// syncBoard forward-annotates the schematic to its board: elements follow
// the parts (added, deleted, revalued, repackaged) and signals the nets.
func (e *Editor) syncBoard() {
	be := e.Pair
	if be == nil || e.Kind != Schematic {
		return
	}
	b := be.File.Drawing.Board
	// Only the signals the annotation changes get new airwires.
	be.sigBefore = nil
	be.noteSignals()
	defer func() { be.sigBefore = nil }()
	e = e.flatView() // module instances expanded, as the board has them
	s := e.File.Drawing.Schematic
	parts := map[string]*eagle.Part{}
	if s.Parts != nil {
		for _, p := range s.Parts.Parts {
			if e.partHasPackage(p) {
				parts[p.Name] = p
			}
		}
	}
	if b.Elements == nil {
		b.Elements = eagle.NewElements()
	}
	have := map[string]*eagle.Element{}
	var keep []*eagle.Element
	changed := false
	for _, el := range b.Elements.Elements {
		p := parts[el.Name]
		if p == nil {
			changed = true
			continue
		}
		have[el.Name] = el
		if v := e.elementValue(p); v != el.Value {
			el.Value = v
			changed = true
		}
		_, _, dev := e.partDeviceset(p)
		if dev != nil && (el.Package != dev.Package.V || el.Library != p.Library) {
			before := be.elementPads(el)
			slib, ds, _ := e.partDeviceset(p)
			blib := drawingLibrary(&b.Libraries, slib)
			insertPackage(blib, slib, dev.Package.V)
			el.Library, el.LibraryUrn, el.Package = p.Library, p.LibraryUrn, dev.Package.V
			techAttributes(el, ds, dev, p.Technology)
			after := be.elementPads(el)
			pos := map[string]geom.Pt{}
			for _, c := range after {
				pos[c.name] = c.at
			}
			var bb, aa []connPoint
			for _, c := range before {
				if q, ok := pos[c.name]; ok {
					bb = append(bb, c)
					aa = append(aa, connPoint{c.name, q})
				}
			}
			be.dragConnected(bb, aa)
			changed = true
		}
		keep = append(keep, el)
	}
	b.Elements.Elements = keep
	var added []*eagle.Element
	bounds := map[*eagle.Element]geom.Rect{}
	var names []string
	for n := range parts {
		if have[n] == nil {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		el := e.newElement(b, parts[n], geom.Pt{})
		if pkg := findPackage(findLibrary(b.Libraries, el.Library, el.LibraryUrn), el.Package); pkg != nil {
			bounds[el] = packageBounds(pkg)
		}
		added = append(added, el)
	}
	if len(added) > 0 {
		placeNewElements(added, bounds, 0)
		b.Elements.Elements = append(b.Elements.Elements, added...)
		changed = true
	}
	// The board shares the schematic's net classes.
	if s.Classes != nil {
		b.Classes = eagle.Clone(s.Classes)
	}
	if e.syncVariants(b) {
		changed = true
	}
	before := snapshot(be.File.Eagle)
	be.syncSignals(e.netlist())
	be.purgeLibraries()
	if changed || string(before) != string(snapshot(be.File.Eagle)) {
		be.updateAirwires()
		be.modified()
		be.rev++
	}
}

// renameElementOf renames the element of a renamed part.
func (e *Editor) renameElementOf(old, name string) {
	if e.renameModuleElements(old, name) {
		return
	}
	be := e.boardEditor()
	if be == nil || be == e {
		return
	}
	if el := be.elementByName(old); el != nil {
		be.renameElementRefs(el, name)
	}
}

// renameElementRefs renames an element and its contactrefs.
func (e *Editor) renameElementRefs(el *eagle.Element, name string) {
	old := el.Name
	el.Name = name
	if s := e.File.Drawing.Board.Signals; s != nil {
		for _, sig := range s.Signals {
			for _, it := range sig.Items {
				if cr, ok := it.(*eagle.Contactref); ok && cr.Element == old {
					cr.Element = name
				}
			}
		}
	}
	e.modified()
}

// --- Consistency -----------------------------------------------------------------------

// Consistency compares a schematic and a board and lists the differences
// that prevent forward and back annotation.
func Consistency(a, b *Editor) []string {
	s, brd := a, b
	if s.Kind != Schematic {
		s, brd = b, a
	}
	if s.Kind != Schematic || brd.Kind != Board {
		return []string{"not a schematic and a board"}
	}
	s = s.flatView() // module instances expanded, as the board has them
	var msgs []string
	parts := map[string]*eagle.Part{}
	if p := s.File.Drawing.Schematic.Parts; p != nil {
		for _, x := range p.Parts {
			if s.partHasPackage(x) {
				parts[x.Name] = x
			}
		}
	}
	els := map[string]*eagle.Element{}
	if b := brd.File.Drawing.Board.Elements; b != nil {
		for _, x := range b.Elements {
			els[x.Name] = x
		}
	}
	for n, p := range parts {
		el := els[n]
		if el == nil {
			msgs = append(msgs, fmt.Sprintf("Part %s has no element", n))
			continue
		}
		_, _, dev := s.partDeviceset(p)
		if dev != nil && dev.Package.V != el.Package {
			msgs = append(msgs, fmt.Sprintf("Part %s uses package %s, element %s", n, dev.Package.V, el.Package))
		}
	}
	for n := range els {
		if parts[n] == nil {
			msgs = append(msgs, fmt.Sprintf("Element %s has no part", n))
		}
	}
	// Signals and nets connect the same pads.
	want := map[contact]string{}
	for _, n := range s.netlist() {
		for _, c := range n.contacts {
			want[c] = strings.ToUpper(n.name)
		}
	}
	got := map[contact]string{}
	if sg := brd.File.Drawing.Board.Signals; sg != nil {
		for _, sig := range sg.Signals {
			for _, it := range sig.Items {
				if cr, ok := it.(*eagle.Contactref); ok {
					got[contact{cr.Element, cr.Pad}] = strings.ToUpper(sig.Name)
				}
			}
		}
	}
	for c, n := range want {
		if got[c] != n {
			msgs = append(msgs, fmt.Sprintf("Pad %s.%s: net %s, signal %s", c.element, c.pad, n, got[c]))
		}
	}
	for c, n := range got {
		if _, ok := want[c]; !ok {
			msgs = append(msgs, fmt.Sprintf("Pad %s.%s is in signal %s but in no net", c.element, c.pad, n))
		}
	}
	sort.Strings(msgs)
	return msgs
}

// --- RATSNEST ------------------------------------------------------------------------

func init() {
	register("RATSNEST", func(e *Editor) Command { return &ratsnestCmd{} })
}

type ratsnestCmd struct{}

func (c *ratsnestCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word {
		if _, err := command.Match(t.Text, []string{"*", "!"}); err == nil || strings.HasPrefix(t.Text, "!") {
			return true, nil
		}
	}
	return false, nil
}
func (c *ratsnestCmd) Click(e *Editor, cl Click) error { return nil }

// End recomputes all airwires (polygon pour is a display matter in
// Beagle: poured copper is not stored in the file).
func (c *ratsnestCmd) End(e *Editor) error {
	if e.Kind != Board {
		return errors.New("RATSNEST: only in a board")
	}
	e.Change()
	e.SetPoured(true)
	e.updateAllAirwires()
	if e.UI != nil && e.airwireCount() == 0 {
		// Eagle's status line when nothing is left unrouted.
		e.UI.Message("Ratsnest: Nothing to do!")
	}
	return nil
}

// airwireCount counts the airwires stored in the board's signals.
func (e *Editor) airwireCount() int {
	n := 0
	if b := e.File.Drawing.Board; b != nil && b.Signals != nil {
		for _, s := range b.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
					n++
				}
			}
		}
	}
	return n
}

// errBackannotate is Eagle's answer to board operations that cannot be
// carried back to the schematic.
var errBackannotate = errors.New("Can't backannotate this operation.\nPlease do this in the schematic!")

// canDelete refuses deleting elements in a board with an annotated
// schematic; parts are deleted in the schematic.
func (e *Editor) canDelete(r Ref) error {
	if e.Kind == Board && e.Pair != nil {
		if _, ok := r.Obj.(*eagle.Element); ok {
			return errBackannotate
		}
	}
	if e.Kind == Library && e.LibKind == "package" {
		// A pad a device connects to a pin stays (Eagle: "Can't delete
		// pad '4' because it is connected to a pin!").
		name, what := "", "pad"
		switch o := r.Obj.(type) {
		case *eagle.Pad:
			name = o.Name
		case *eagle.Smd:
			name, what = o.Name, "smd"
		}
		if name != "" && e.padInConnect(e.LibObject, name) {
			return fmt.Errorf("Can't delete %s '%s' because it is connected to a pin!", what, name)
		}
	}
	return nil
}

// padInConnect reports whether a device of the library connects a pad of
// the package to a pin.
func (e *Editor) padInConnect(pkg, pad string) bool {
	l := e.library()
	if l == nil || l.Devicesets == nil {
		return false
	}
	for _, ds := range l.Devicesets.Devicesets {
		if ds.Devices == nil {
			continue
		}
		for _, d := range ds.Devices.Devices {
			if !d.Package.Set || !strings.EqualFold(d.Package.V, pkg) || d.Connects == nil {
				continue
			}
			for _, c := range d.Connects.Connects {
				for _, p := range strings.Fields(c.Pad) {
					if p == pad {
						return true
					}
				}
			}
		}
	}
	return false
}

// SavePathUI is implemented by UIs that can ask where to save a drawing
// (the system's Save dialog); false means the user cancelled.
type SavePathUI interface {
	AskSavePath(e *Editor) (string, bool)
}
