package editor

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("CUT", func(e *Editor) Command { return &cutCmd{} })
	register("PASTE", func(e *Editor) Command { return &pasteCmd{} })
}

// clipData is the paste buffer: deep copies of grouped objects with the
// reference point they are placed by. It is shared by all editors, so a
// group cut in one drawing can be pasted into another.
type clipData struct {
	kind    DrawingKind
	libKind string
	ref     geom.Pt
	plain   []eagle.Elem
	// Schematic: parts with their instances on the cut sheet, and the
	// grouped parts of nets and busses.
	parts     []*eagle.Part
	instances []*eagle.Instance
	nets      []*eagle.Net
	busses    []*eagle.Bus
	// Board.
	elements []*eagle.Element
	signals  []*eagle.Signal
	// Libraries used by parts or elements.
	libraries []*eagle.Library
}

var clipboard *clipData

// clone deep-copies the buffer's objects.
func (cd *clipData) clone() *clipData {
	c := *cd
	c.plain = eagle.Clone(cd.plain)
	c.parts = eagle.Clone(cd.parts)
	c.instances = eagle.Clone(cd.instances)
	c.nets = eagle.Clone(cd.nets)
	c.busses = eagle.Clone(cd.busses)
	c.elements = eagle.Clone(cd.elements)
	c.signals = eagle.Clone(cd.signals)
	c.libraries = eagle.Clone(cd.libraries)
	return &c
}

// --- CUT ---------------------------------------------------------------------

type cutCmd struct{ done bool }

func (c *cutCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }

func (c *cutCmd) Click(e *Editor, cl Click) error {
	if err := e.cut(cl.At); err != nil {
		return err
	}
	c.done = true
	return nil
}

func (c *cutCmd) End(e *Editor) error {
	if c.done {
		c.done = false
		return nil
	}
	// CUT; puts the reference point at the center of the group, snapped.
	lo, hi, ok := e.groupBounds()
	if !ok {
		return errors.New("CUT: no group defined")
	}
	return e.cut(e.Snap(geom.Pt{X: (lo.X + hi.X) / 2, Y: (lo.Y + hi.Y) / 2}, false))
}

// groupBounds returns the bounding box of the group's reference points.
func (e *Editor) groupBounds() (lo, hi geom.Pt, ok bool) {
	add := func(p geom.Pt) {
		if !ok {
			lo, hi, ok = p, p, true
			return
		}
		lo.X, lo.Y = math.Min(lo.X, p.X), math.Min(lo.Y, p.Y)
		hi.X, hi.Y = math.Max(hi.X, p.X), math.Max(hi.Y, p.Y)
	}
	for _, g := range e.Group {
		switch o := g.Obj.(type) {
		case *eagle.Wire:
			add(pt(o.X1, o.Y1))
			add(pt(o.X2, o.Y2))
		case *eagle.Polygon:
			for _, v := range o.Vertexes {
				add(pt(v.X, v.Y))
			}
		case *eagle.Rectangle:
			add(pt(o.X1, o.Y1))
			add(pt(o.X2, o.Y2))
		case *eagle.Frame:
			add(pt(o.X1, o.Y1))
			add(pt(o.X2, o.Y2))
		default:
			add(refOrigin(g.Ref))
		}
	}
	return
}

// cut copies the group into the paste buffer.
func (e *Editor) cut(ref geom.Pt) error {
	if len(e.Group) == 0 {
		return errors.New("CUT: no group defined")
	}
	if e.Kind == Library && e.LibKind == "deviceset" {
		return errors.New("CUT: not available in device editing mode")
	}
	clipboard = e.collect(e.Group, ref)
	return nil
}

// collect deep-copies the given objects into a paste buffer.
func (e *Editor) collect(group []groupItem, ref geom.Pt) *clipData {
	cd := &clipData{kind: e.Kind, libKind: e.LibKind, ref: ref}
	inGroup := map[any]bool{}
	for _, g := range group {
		inGroup[g.Obj] = true
	}
	libs := map[*eagle.Library]bool{}
	addLib := func(ls *eagle.Libraries, name, urn string) {
		if l := findLibrary(ls, name, urn); l != nil && !libs[l] {
			libs[l] = true
			cd.libraries = append(cd.libraries, eagle.Clone(l))
		}
	}
	d := e.File.Drawing
	partsIn := map[string]bool{}
	elemsIn := map[string]bool{}
	for _, g := range group {
		switch o := g.Obj.(type) {
		case *eagle.Instance:
			cd.instances = append(cd.instances, eagle.Clone(o))
			if !partsIn[o.Part] {
				partsIn[o.Part] = true
				if p := e.partByName(o.Part); p != nil {
					cd.parts = append(cd.parts, eagle.Clone(p))
					addLib(d.Schematic.Libraries, p.Library, p.LibraryUrn)
				}
			}
		case *eagle.Element:
			elemsIn[o.Name] = true
			cd.elements = append(cd.elements, eagle.Clone(o))
			addLib(d.Board.Libraries, o.Library, o.LibraryUrn)
		case *eagle.Attribute:
			// Attributes travel with their part.
		default:
			if g.Owner == nil {
				cd.plain = append(cd.plain, eagle.Clone(g.Obj).(eagle.Elem))
			}
		}
	}
	// Grouped pieces of nets and busses, keeping the segment structure;
	// pinrefs come along when their part does.
	keepSegs := func(segs []*eagle.Segment) []*eagle.Segment {
		var out []*eagle.Segment
		for _, s := range segs {
			var items []eagle.Elem
			for _, it := range s.Items {
				keep := inGroup[it]
				if pr, ok := it.(*eagle.Pinref); ok {
					keep = partsIn[pr.Part]
				}
				if keep {
					items = append(items, eagle.Clone(it))
				}
			}
			if hasDrawn(items) {
				ns := eagle.Clone(s)
				ns.Items = items
				out = append(out, ns)
			}
		}
		return out
	}
	switch e.Kind {
	case Schematic:
		if sh := e.sheet(); sh != nil {
			if sh.Nets != nil {
				for _, n := range sh.Nets.Nets {
					if segs := keepSegs(n.Segments); len(segs) > 0 {
						nn := eagle.Clone(n)
						nn.Segments = segs
						cd.nets = append(cd.nets, nn)
					}
				}
			}
			if sh.Busses != nil {
				for _, b := range sh.Busses.Buses {
					if segs := keepSegs(b.Segments); len(segs) > 0 {
						nb := eagle.Clone(b)
						nb.Segments = segs
						cd.busses = append(cd.busses, nb)
					}
				}
			}
		}
	case Board:
		if d.Board.Signals != nil {
			// A signal goes along with its pads in the group and its wires
			// and vias in it. One that has a single pad there and nothing
			// drawn is copied only beside a signal that connects something
			// (Eagle: copying R1 and R2 with the signal between them also
			// copies their other pads' signals, each with its one pad;
			// copying an element alone copies none: tools/parity
			// brd-copy, synth-brd-copy-element, synth-brd-cut-paste).
			connected := false
			for _, s := range d.Board.Signals.Signals {
				var items []eagle.Elem
				drawn := false
				for _, it := range s.Items {
					switch o := it.(type) {
					case *eagle.Contactref:
						if elemsIn[o.Element] {
							items = append(items, eagle.Clone(it))
						}
					case *eagle.Wire:
						if o.Layer != 19 && inGroup[it] {
							items = append(items, eagle.Clone(it))
							drawn = true
						}
					default:
						if inGroup[it] {
							items = append(items, eagle.Clone(it))
							drawn = true
						}
					}
				}
				if len(items) == 0 {
					continue
				}
				ns := eagle.Clone(s)
				ns.Items = items
				if drawn || countContactrefs(items) > 1 {
					connected = true
				}
				cd.signals = append(cd.signals, ns)
			}
			if !connected {
				cd.signals = nil
			}
		}
	}
	// Copies do not belong to persistent groups.
	clearGrouprefs(cd.plain, cd.instances, cd.nets, cd.busses, cd.elements, cd.signals)
	return cd
}

// hasDrawn reports whether segment items include more than pinrefs.
func hasDrawn(items []eagle.Elem) bool {
	for _, it := range items {
		if _, ok := it.(*eagle.Pinref); !ok {
			return true
		}
	}
	return false
}

func countContactrefs(items []eagle.Elem) int {
	n := 0
	for _, it := range items {
		if _, ok := it.(*eagle.Contactref); ok {
			n++
		}
	}
	return n
}

func (e *Editor) partByName(name string) *eagle.Part {
	s := e.File.Drawing.Schematic
	if s == nil || s.Parts == nil {
		return nil
	}
	for _, p := range s.Parts.Parts {
		if strings.EqualFold(p.Name, name) {
			return p
		}
	}
	return nil
}

func (e *Editor) elementByName(name string) *eagle.Element {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return nil
	}
	for _, el := range b.Elements.Elements {
		if strings.EqualFold(el.Name, name) {
			return el
		}
	}
	return nil
}

// --- PASTE -------------------------------------------------------------------

type pasteCmd struct {
	rot       eagle.Rotation
	offset    int
	hasOffset bool
	file      string
	// placed: the buffer was placed by a click (Eagle's PASTE ends then,
	// the objects pasted highlighted as a group).
	placed bool
	// dbl: PASTE DBL, the file is a design block.
	dbl bool
}

func (c *pasteCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && c.file == "" && !c.dbl && strings.EqualFold(t.Text, "DBL") {
		c.dbl = true
		return true, nil
	}
	if t.Kind == command.Word {
		if r, ok := rotationParam(t); ok {
			c.rot = r
			return true, nil
		}
		if n, err := strconv.Atoi(t.Text); err == nil && c.file == "" {
			c.offset, c.hasOffset = n, true
			return true, nil
		}
		if _, err := lookupCommand(t.Text); err == nil && c.file == "" && !strings.ContainsAny(t.Text, `./\`) {
			return false, nil
		}
	}
	if (t.Kind == command.Word || t.Kind == command.String) && c.file == "" && c.dbl {
		c.file = t.Text
		if e.blockWaitsForClick(c.file) {
			return true, nil
		}
		err := e.pasteDesignBlock(c.file, c.offset, c.hasOffset, c.rot, geom.Pt{}, false)
		c.file, c.dbl = "", false
		return true, err
	}
	if (t.Kind == command.Word || t.Kind == command.String) && c.file == "" {
		c.file = t.Text
		if e.fileWaitsForClick(c.file) {
			return true, nil
		}
		err := e.pasteFile(c.file, c.offset, c.hasOffset, c.rot, geom.Pt{})
		c.file = ""
		return true, err
	}
	return false, nil
}

func (c *pasteCmd) Click(e *Editor, cl Click) error {
	if c.file != "" && !cl.Right {
		f := c.file
		c.file = ""
		if c.dbl {
			c.dbl = false
			return e.pasteDesignBlock(f, c.offset, c.hasOffset, c.rot, cl.At, true)
		}
		return e.pasteFile(f, c.offset, c.hasOffset, c.rot, cl.At)
	}
	if cl.Right {
		// Right click rotates the buffer; Shift reverses the direction.
		if cl.Shift {
			c.rot.Angle = geom.NormDeg(c.rot.Angle - 90)
		} else {
			c.rot.Angle = geom.NormDeg(c.rot.Angle + 90)
		}
		return nil
	}
	if clipboard == nil {
		return errors.New("PASTE: the paste buffer is empty")
	}
	e.Change()
	before := map[any]bool{}
	e.eachObject(func(r Ref) { before[r.Obj] = true })
	if err := e.paste(clipboard, cl.At, c.rot); err != nil {
		return err
	}
	e.Group = nil
	e.eachObject(func(r Ref) {
		if _, isAttr := r.Obj.(*eagle.Attribute); !isAttr && !before[r.Obj] {
			e.Group = append(e.Group, groupItem{Ref: r, end0: true, end1: true})
		}
	})
	c.placed = !cl.Typed
	return nil
}

func (c *pasteCmd) End(e *Editor) error {
	if c.dbl && c.file != "" && e.Kind == Schematic {
		// "PASTE DBL name;" without a click: its sheet as a new sheet.
		f := c.file
		c.file, c.dbl = "", false
		err := e.pasteDesignBlock(f, c.offset, c.hasOffset, c.rot, geom.Pt{}, false)
		c.hasOffset, c.offset = false, 0
		return err
	}
	chooser := c.dbl && c.file == ""
	c.file, c.hasOffset, c.offset, c.dbl = "", false, 0, false
	if chooser {
		// PASTE DBL without a name: Eagle's "Paste Design Block" dialog.
		if u, ok := e.UI.(DesignBlockChooser); ok {
			u.ChooseDesignBlock(e)
			return nil
		}
		return errors.New("PASTE DBL: give the design block's name")
	}
	return nil
}

// paste inserts a copy of the buffer with its reference point at p.
func (e *Editor) paste(cd *clipData, p geom.Pt, rot eagle.Rotation) error {
	if cd.kind != e.Kind || (e.Kind == Library && cd.libKind != e.LibKind) {
		return errors.New("PASTE: the paste buffer holds objects of a different drawing type")
	}
	if e.Kind == Library && e.LibKind == "deviceset" {
		return errors.New("PASTE: not available in device editing mode")
	}
	t := geom.Translate(-cd.ref.X, -cd.ref.Y).
		Then(geom.Placement(0, 0, rot.Mirror, rot.Angle)).
		Then(geom.Translate(p.X, p.Y))
	// Clone again so the buffer can be pasted repeatedly.
	cd = cd.clone()
	items := e.plainItems()
	var pasted []groupItem
	for _, o := range cd.plain {
		applyXform(o, t)
		if items != nil {
			*items = append(*items, o)
			pasted = append(pasted, groupItem{Ref: Ref{Obj: o, Items: items}})
		}
	}
	d := e.File.Drawing
	switch e.Kind {
	case Schematic:
		e.mergeLibraries(&d.Schematic.Libraries, cd.libraries)
		sh := e.sheet()
		if sh == nil {
			return errors.New("PASTE: no sheet")
		}
		rename := map[string]string{}
		if d.Schematic.Parts == nil {
			d.Schematic.Parts = eagle.NewParts()
		}
		for _, part := range cd.parts {
			old := part.Name
			if e.partByName(old) != nil {
				part.Name = lowestFree(e.partPrefix(part), e.usedNames())
			}
			rename[old] = part.Name
			d.Schematic.Parts.Parts = append(d.Schematic.Parts.Parts, part)
		}
		if sh.Instances == nil {
			sh.Instances = eagle.NewInstances()
		}
		for _, in := range cd.instances {
			in.Part = rename[in.Part]
			applyXform(in, t)
			sh.Instances.Instances = append(sh.Instances.Instances, in)
		}
		if sh.Nets == nil {
			sh.Nets = eagle.NewNets()
		}
		for _, n := range cd.nets {
			for _, s := range n.Segments {
				for _, it := range s.Items {
					if pr, ok := it.(*eagle.Pinref); ok {
						pr.Part = rename[pr.Part]
					} else {
						applyXform(it, t)
					}
				}
			}
			// Nets keep their name when labeled or on a supply pin;
			// otherwise a name already in use is replaced.
			if e.netExists(n.Name) && !e.keepsNetName(n) {
				n.Name = e.copyName(n.Name)
			}
			if ex := netOnSheet(sh, n.Name); ex != nil {
				ex.Segments = append(ex.Segments, n.Segments...)
			} else {
				sh.Nets.Nets = append(sh.Nets.Nets, n)
			}
		}
		if len(cd.busses) > 0 && sh.Busses == nil {
			sh.Busses = eagle.NewBusses()
		}
		for _, b := range cd.busses {
			for _, s := range b.Segments {
				for _, it := range s.Items {
					applyXform(it, t)
				}
			}
			found := false
			for _, ex := range sh.Busses.Buses {
				if strings.EqualFold(ex.Name, b.Name) {
					ex.Segments = append(ex.Segments, b.Segments...)
					found = true
				}
			}
			if !found {
				sh.Busses.Buses = append(sh.Busses.Buses, b)
			}
		}
	case Board:
		b := d.Board
		e.mergeLibraries(&b.Libraries, cd.libraries)
		rename := map[string]string{}
		if b.Elements == nil {
			b.Elements = eagle.NewElements()
		}
		for _, el := range cd.elements {
			old := el.Name
			if e.elementByName(old) != nil {
				el.Name = lowestFree(trimDigits(old), e.usedNames())
			}
			rename[old] = el.Name
			applyXform(el, t)
			b.Elements.Elements = append(b.Elements.Elements, el)
		}
		if b.Signals == nil {
			b.Signals = eagle.NewSignals()
		}
		for _, s := range cd.signals {
			for _, it := range s.Items {
				if cr, ok := it.(*eagle.Contactref); ok {
					cr.Element = rename[cr.Element]
				} else {
					applyXform(it, t)
				}
			}
			for _, ex := range b.Signals.Signals {
				if strings.EqualFold(ex.Name, s.Name) {
					s.Name = e.copyName(s.Name)
					break
				}
			}
			b.Signals.Signals = append(b.Signals.Signals, s)
		}
		e.ratsDirty = true
	}
	return nil
}

// copyName is the name a pasted net or signal gets when its own is taken:
// a generated name (N$7) the next generated one; any other its name
// without trailing digits and the lowest free number (A becomes A1, then
// A2; N1 becomes N4 beside N1 to N3), as Eagle's (tools/parity
// sch-copy-group-b, brd-copy).
func (e *Editor) copyName(old string) string {
	if strings.HasPrefix(old, "N$") || strings.HasPrefix(old, "S$") {
		return e.nextName("N$")
	}
	used := map[string]bool{}
	d := e.File.Drawing
	if d.Schematic != nil {
		for _, sh := range d.Schematic.Sheets.Sheets {
			if sh.Nets != nil {
				for _, n := range sh.Nets.Nets {
					used[strings.ToUpper(n.Name)] = true
				}
			}
		}
	}
	if d.Board != nil && d.Board.Signals != nil {
		for _, s := range d.Board.Signals.Signals {
			used[strings.ToUpper(s.Name)] = true
		}
	}
	return lowestFree(trimDigits(old), used)
}

// mergeLibraries adds the buffer's libraries the drawing does not have.
func (e *Editor) mergeLibraries(dst **eagle.Libraries, libs []*eagle.Library) {
	for _, l := range libs {
		if *dst == nil {
			*dst = eagle.NewLibraries()
		}
		if findLibrary(*dst, l.Name.Or(""), l.Urn) == nil {
			(*dst).Libraries = append((*dst).Libraries, l)
		}
	}
}

// partPrefix is the name prefix for a new copy of a part: the part name
// without its trailing digits (a VCC supply named P1, of the device set
// prefixed SUPPLY, copies to P8: tools/parity synth-pattern-part), else
// the device set's prefix.
func (e *Editor) partPrefix(p *eagle.Part) string {
	if t := trimDigits(p.Name); t != "" {
		return t
	}
	if s := e.File.Drawing.Schematic; s != nil {
		if l := findLibrary(s.Libraries, p.Library, p.LibraryUrn); l != nil && l.Devicesets != nil {
			for _, ds := range l.Devicesets.Devicesets {
				if ds.Name == p.Deviceset && ds.Prefix != "" {
					return ds.Prefix
				}
			}
		}
	}
	return trimDigits(p.Name)
}

func trimDigits(s string) string {
	return strings.TrimRight(s, "0123456789")
}

func (e *Editor) netExists(name string) bool {
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return false
	}
	for _, sh := range s.Sheets.Sheets {
		if netOnSheet(sh, name) != nil {
			return true
		}
	}
	return false
}

func netOnSheet(sh *eagle.Sheet, name string) *eagle.Net {
	if sh.Nets == nil {
		return nil
	}
	for _, n := range sh.Nets.Nets {
		if strings.EqualFold(n.Name, name) {
			return n
		}
	}
	return nil
}

// keepsNetName reports whether a pasted net has a label (supply pins are
// not resolved here).
func (e *Editor) keepsNetName(n *eagle.Net) bool {
	for _, s := range n.Segments {
		for _, it := range s.Items {
			if _, ok := it.(*eagle.Label); ok {
				return true
			}
		}
	}
	return false
}
