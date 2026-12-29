package editor

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// fileWaitsForClick reports whether pasting a file needs a click to place
// it: a board pasted into a board is attached to the cursor, while the
// sheets of a schematic are added as new sheets right away.
func (e *Editor) fileWaitsForClick(name string) bool {
	return e.Kind == Board && strings.EqualFold(filepath.Ext(name), ".brd")
}

// pasteFile carries out "PASTE [orientation] [offset] filename": the whole
// content of a drawing file is added to the edited drawing. Schematics add
// their sheets as new sheets; boards are placed with their origin at at.
// Names already in use are replaced: with an offset (schematics), the
// offset is added to the number of every part and net name; otherwise the
// lowest free number with the same prefix is used. Nets with a label or a
// supply pin keep their names.
func (e *Editor) pasteFile(name string, offset int, hasOffset bool, rot eagle.Rotation, at geom.Pt) error {
	path := name
	if !filepath.IsAbs(path) && e.Path != "" {
		path = filepath.Join(filepath.Dir(e.Path), path)
	}
	src, err := eagle.ReadFile(path)
	if err != nil {
		return fmt.Errorf("PASTE: %v", err)
	}
	sd := src.Drawing
	switch {
	case e.Kind == Schematic && sd.Schematic != nil:
		if !e.askClasses(e.File.Drawing.Schematic.Classes, sd.Schematic.Classes) {
			return nil
		}
		e.Change()
		return e.pasteSchematic(sd, offset, hasOffset)
	case e.Kind == Board && sd.Board != nil:
		if !e.askClasses(e.File.Drawing.Board.Classes, sd.Board.Classes) {
			return nil
		}
		e.Change()
		e.pasteBoard(sd, rot, at)
		return nil
	}
	return fmt.Errorf("PASTE: %s cannot be pasted into this drawing", filepath.Base(name))
}

// splitNumber splits a name into its prefix and trailing number.
func splitNumber(s string) (string, int, bool) {
	p := strings.TrimRight(s, "0123456789")
	if p == s {
		return s, 0, false
	}
	n, err := strconv.Atoi(s[len(p):])
	return p, n, err == nil
}

// lowestFree returns prefix followed by the lowest number from 1 that is
// not in used.
func lowestFree(prefix string, used map[string]bool) string {
	for n := 1; ; n++ {
		c := prefix + strconv.Itoa(n)
		if !used[strings.ToUpper(c)] {
			return c
		}
	}
}

// newName picks the name for a pasted object.
func newName(old string, offset int, hasOffset bool, used map[string]bool) string {
	if hasOffset {
		p, n, ok := splitNumber(old)
		if ok {
			return p + strconv.Itoa(n+offset)
		}
		return old + strconv.Itoa(offset)
	}
	if !used[strings.ToUpper(old)] {
		return old
	}
	p, _, _ := splitNumber(old)
	return lowestFree(p, used)
}

func mergeLibs(dst **eagle.Libraries, src *eagle.Libraries) {
	if src == nil {
		return
	}
	if *dst == nil {
		*dst = eagle.NewLibraries()
	}
	for _, l := range src.Libraries {
		if findLibrary(*dst, l.Name.Or(""), l.Urn) == nil {
			(*dst).Libraries = append((*dst).Libraries, l)
		}
	}
}

// mergeClasses adds the pasted drawing's net classes the drawing lacks;
// those both have stay the drawing's unless overwrite holds their number
// (askClasses' Yes).
func mergeClasses(dst **eagle.Classes, src *eagle.Classes, overwrite map[int]bool) {
	if src == nil {
		return
	}
	if *dst == nil {
		*dst = eagle.NewClasses()
	}
	for _, c := range src.Classes {
		found := false
		for i, x := range (*dst).Classes {
			if x.Number == c.Number {
				found = true
				if overwrite[c.Number] {
					(*dst).Classes[i] = c
				}
			}
		}
		if !found {
			(*dst).Classes = append((*dst).Classes, c)
		}
	}
}

// askClasses asks, for each net class of the pasted drawing (the buffer)
// that differs from the drawing's of the same number, Eagle's "Conflicting
// net class N!" with both (name, width, drill, clearances, in mil) and
// "Overwrite net class in drawing with net class from buffer?": Yes, No
// (Enter) or Cancel, which pastes nothing (false). The answers are kept
// for the paste (e.classOverwrite).
func (e *Editor) askClasses(dst, src *eagle.Classes) bool {
	e.classOverwrite = map[int]bool{}
	if dst == nil || src == nil {
		return true
	}
	for _, c := range src.Classes {
		for _, x := range dst.Classes {
			if x.Number != c.Number || sameClass(x, c) {
				continue
			}
			q := fmt.Sprintf("Conflicting net class %d!\n\n%-10s%-14s%-10s%-10s%s\n%-10s%-14s%-10s%-10s%s\n%-10s%-14s%-10s%-10s%s\n\n"+
				"Overwrite net class in drawing with net class from buffer?", c.Number,
				"", "Name", "Width", "Drill", "Clearance(s)",
				"Buffer:", c.Name, classMil(c.Width), classMil(c.Drill), classClearances(c),
				"Drawing:", x.Name, classMil(x.Width), classMil(x.Drill), classClearances(x))
			switch e.ask(Question{Text: q, Options: []string{"Yes", "No"}, Enter: 1, Cancel: true}, 1) {
			case 0:
				e.classOverwrite[c.Number] = true
			case -1:
				return false
			}
		}
	}
	return true
}

func sameClass(a, b *eagle.Class) bool {
	return a.Name == b.Name && a.Width == b.Width && a.Drill == b.Drill && classClearances(a) == classClearances(b)
}

// classMil writes a class's length as Eagle's question does ("10.0mil").
func classMil(v eagle.Coord) string { return fmt.Sprintf("%.1fmil", v.Mil()) }

func classClearances(c *eagle.Class) string {
	var out []string
	for _, cl := range c.Clearances {
		if cl.Value != 0 {
			out = append(out, fmt.Sprintf("%d:%s", cl.Class, classMil(cl.Value)))
		}
	}
	return strings.Join(out, " ")
}

// pasteSchematic adds the sheets of another schematic.
func (e *Editor) pasteSchematic(sd *eagle.Drawing, offset int, hasOffset bool) error {
	r := pasteRenames(sd, nil, offset, hasOffset, []*Editor{e})
	e.pasteSchematicAs(sd, r, nil, geom.Identity)
	return nil
}

// renames are the new names of pasted parts (elements) and nets
// (signals), shared by a schematic and its board.
type renames struct {
	parts, nets map[string]string
}

// pasteRenames picks the names of what is pasted from sch and/or brd
// (one of them may be nil) into the drawings of eds: names in use there
// get the offset or the lowest free number; nets with a label or a supply
// pin keep their names.
func pasteRenames(sch, brd *eagle.Drawing, offset int, hasOffset bool, eds []*Editor) renames {
	usedParts, usedNets := map[string]bool{}, map[string]bool{}
	for _, e := range eds {
		d := e.File.Drawing
		if d.Schematic != nil {
			if d.Schematic.Parts != nil {
				for _, p := range d.Schematic.Parts.Parts {
					usedParts[strings.ToUpper(p.Name)] = true
				}
			}
			if d.Schematic.Sheets != nil {
				for _, sh := range d.Schematic.Sheets.Sheets {
					if sh.Nets != nil {
						for _, n := range sh.Nets.Nets {
							usedNets[strings.ToUpper(n.Name)] = true
						}
					}
				}
			}
		}
		if d.Board != nil {
			if d.Board.Elements != nil {
				for _, el := range d.Board.Elements.Elements {
					usedParts[strings.ToUpper(el.Name)] = true
				}
			}
			if d.Board.Signals != nil {
				for _, sg := range d.Board.Signals.Signals {
					usedNets[strings.ToUpper(sg.Name)] = true
				}
			}
		}
	}
	r := renames{parts: map[string]string{}, nets: map[string]string{}}
	part := func(name string) {
		if _, done := r.parts[name]; done {
			return
		}
		n := newName(name, offset, hasOffset, usedParts)
		usedParts[strings.ToUpper(n)] = true
		r.parts[name] = n
	}
	keep := map[string]bool{}
	net := func(name string) {
		if _, done := r.nets[name]; done || keep[name] {
			return
		}
		n := newName(name, offset, hasOffset, usedNets)
		usedNets[strings.ToUpper(n)] = true
		r.nets[name] = n
	}
	if sch != nil && sch.Schematic != nil {
		// Decide which nets keep their names before parts are renamed.
		keep = keptNets(sch)
		src := sch.Schematic
		if src.Parts != nil {
			for _, p := range src.Parts.Parts {
				part(p.Name)
			}
		}
		if src.Sheets != nil {
			for _, sh := range src.Sheets.Sheets {
				if sh.Nets != nil {
					for _, n := range sh.Nets.Nets {
						net(n.Name)
					}
				}
			}
		}
	}
	if brd != nil && brd.Board != nil {
		if brd.Board.Elements != nil {
			for _, el := range brd.Board.Elements.Elements {
				part(el.Name)
			}
		}
		if brd.Board.Signals != nil && sch == nil {
			for _, sg := range brd.Board.Signals.Signals {
				net(sg.Name)
			}
		}
	}
	return r
}

// pasteSchematicAs adds the sheets of another schematic with the names r
// gives: as new sheets, or (into set) the one sheet's content into that
// sheet, placed with t.
func (e *Editor) pasteSchematicAs(sd *eagle.Drawing, r renames, into *eagle.Sheet, t geom.Xform) {
	dst := e.File.Drawing.Schematic
	src := sd.Schematic
	mergeLibs(&dst.Libraries, src.Libraries)
	mergeClasses(&dst.Classes, src.Classes, e.classOverwrite)
	partName, netName := r.parts, r.nets
	if dst.Parts == nil {
		dst.Parts = eagle.NewParts()
	}
	if src.Parts != nil {
		for _, p := range src.Parts.Parts {
			if n, ok := partName[p.Name]; ok {
				p.Name = n
			}
			dst.Parts.Parts = append(dst.Parts.Parts, p)
		}
	}
	if dst.Sheets == nil {
		dst.Sheets = eagle.NewSheets()
	}
	if src.Sheets == nil {
		return
	}
	for _, sh := range src.Sheets.Sheets {
		if sh.Instances != nil {
			for _, in := range sh.Instances.Instances {
				if n, ok := partName[in.Part]; ok {
					in.Part = n
				}
			}
		}
		if sh.Nets != nil {
			for _, n := range sh.Nets.Nets {
				if nn, ok := netName[n.Name]; ok {
					n.Name = nn
				}
				for _, s := range n.Segments {
					renamePinrefs(s.Items, partName)
				}
			}
		}
		if sh.Busses != nil {
			for _, b := range sh.Busses.Buses {
				for _, s := range b.Segments {
					renamePinrefs(s.Items, partName)
				}
			}
		}
		if into != nil {
			mergeSheet(into, sh, t)
			continue
		}
		dst.Sheets.Sheets = append(dst.Sheets.Sheets, sh)
	}
}

// mergeSheet moves a sheet's content into another, placed with t; nets
// and busses of the same name join (their segments are added).
func mergeSheet(dst, src *eagle.Sheet, t geom.Xform) {
	if src.Plain != nil {
		if dst.Plain == nil {
			dst.Plain = eagle.NewPlain()
		}
		for _, it := range src.Plain.Items {
			applyXform(it, t)
			dst.Plain.Items = append(dst.Plain.Items, it)
		}
	}
	if src.Instances != nil {
		if dst.Instances == nil {
			dst.Instances = eagle.NewInstances()
		}
		for _, in := range src.Instances.Instances {
			applyXform(in, t)
			dst.Instances.Instances = append(dst.Instances.Instances, in)
		}
	}
	segments := func(segs []*eagle.Segment) {
		for _, s := range segs {
			for _, it := range s.Items {
				applyXform(it, t)
			}
		}
	}
	if src.Nets != nil {
		if dst.Nets == nil {
			dst.Nets = eagle.NewNets()
		}
		for _, n := range src.Nets.Nets {
			segments(n.Segments)
			if have := netOnSheet(dst, n.Name); have != nil {
				have.Segments = append(have.Segments, n.Segments...)
				continue
			}
			dst.Nets.Nets = append(dst.Nets.Nets, n)
		}
	}
	if src.Busses != nil {
		if dst.Busses == nil {
			dst.Busses = eagle.NewBusses()
		}
		for _, b := range src.Busses.Buses {
			segments(b.Segments)
			found := false
			for _, have := range dst.Busses.Buses {
				if strings.EqualFold(have.Name, b.Name) {
					have.Segments = append(have.Segments, b.Segments...)
					found = true
				}
			}
			if !found {
				dst.Busses.Buses = append(dst.Busses.Buses, b)
			}
		}
	}
}

func renamePinrefs(items []eagle.Elem, partName map[string]string) {
	for _, it := range items {
		if pr, ok := it.(*eagle.Pinref); ok {
			if n, ok := partName[pr.Part]; ok {
				pr.Part = n
			}
		}
	}
}

// keptNets returns the nets of a schematic that keep their names when
// pasted: those with a label on any sheet, connected to a supply pin, or
// members of a bus (tools/parity synth-sch-paste-file: D0..D7 of the bus
// D[0..7] keep theirs).
func keptNets(d *eagle.Drawing) map[string]bool {
	s := d.Schematic
	keep := map[string]bool{}
	parts := map[string]*eagle.Part{}
	if s.Parts != nil {
		for _, p := range s.Parts.Parts {
			parts[p.Name] = p
		}
	}
	supply := func(pr *eagle.Pinref) bool {
		p := parts[pr.Part]
		if p == nil {
			return false
		}
		lib := findLibrary(s.Libraries, p.Library, p.LibraryUrn)
		if lib == nil || lib.Devicesets == nil || lib.Symbols == nil {
			return false
		}
		for _, ds := range lib.Devicesets.Devicesets {
			if ds.Name != p.Deviceset || ds.Gates == nil {
				continue
			}
			for _, g := range ds.Gates.Gates {
				if g.Name != pr.Gate {
					continue
				}
				for _, sym := range lib.Symbols.Symbols {
					if sym.Name != g.Symbol {
						continue
					}
					for _, it := range sym.Items {
						if pin, ok := it.(*eagle.Pin); ok && pin.Name == pr.Pin {
							return pin.Direction == "sup"
						}
					}
				}
			}
		}
		return false
	}
	if s.Sheets == nil {
		return keep
	}
	members := map[string]bool{}
	for _, sh := range s.Sheets.Sheets {
		if sh.Busses != nil {
			for _, b := range sh.Busses.Buses {
				for _, m := range busMembers(b.Name) {
					members[m] = true
				}
			}
		}
	}
	for _, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			if members[n.Name] {
				keep[n.Name] = true
			}
			for _, seg := range n.Segments {
				for _, it := range seg.Items {
					switch o := it.(type) {
					case *eagle.Label:
						keep[n.Name] = true
					case *eagle.Pinref:
						if supply(o) {
							keep[n.Name] = true
						}
					}
				}
			}
		}
	}
	return keep
}

// pasteBoard adds another board's content with its origin at at.
func (e *Editor) pasteBoard(sd *eagle.Drawing, rot eagle.Rotation, at geom.Pt) {
	e.pasteBoardAs(sd, rot, at, pasteRenames(nil, sd, 0, false, []*Editor{e}))
}

// pasteBoardAs adds another board's content with its origin at at, with
// the names r gives.
func (e *Editor) pasteBoardAs(sd *eagle.Drawing, rot eagle.Rotation, at geom.Pt, r renames) {
	dst := e.File.Drawing.Board
	src := sd.Board
	// The pasted signals get airwires of their own, worked out as for any
	// new signal (polygons not poured: tools/parity synth-brd-paste-file).
	e.ratsDirty = true
	mergeLibs(&dst.Libraries, src.Libraries)
	mergeClasses(&dst.Classes, src.Classes, e.classOverwrite)
	t := geom.Placement(at.X, at.Y, rot.Mirror, rot.Angle)
	if src.Plain != nil {
		if dst.Plain == nil {
			dst.Plain = eagle.NewPlain()
		}
		for _, it := range src.Plain.Items {
			applyXform(it, t)
			dst.Plain.Items = append(dst.Plain.Items, it)
		}
	}
	if dst.Elements == nil {
		dst.Elements = eagle.NewElements()
	}
	elName := r.parts
	if src.Elements != nil {
		for _, el := range src.Elements.Elements {
			if n, ok := elName[el.Name]; ok {
				el.Name = n
			}
			applyXform(el, t)
			dst.Elements.Elements = append(dst.Elements.Elements, el)
		}
	}
	if dst.Signals == nil {
		dst.Signals = eagle.NewSignals()
	}
	if src.Signals != nil {
		for _, s := range src.Signals.Signals {
			if n, ok := r.nets[s.Name]; ok {
				s.Name = n
			}
			for _, it := range s.Items {
				if cr, ok := it.(*eagle.Contactref); ok {
					if n, ok := elName[cr.Element]; ok {
						cr.Element = n
					}
					continue
				}
				applyXform(it, t)
			}
			dst.Signals.Signals = append(dst.Signals.Signals, s)
		}
	}
}

// usedNames returns the upper-case names of parts and elements.
func (e *Editor) usedNames() map[string]bool {
	used := map[string]bool{}
	d := e.File.Drawing
	if d.Schematic != nil && d.Schematic.Parts != nil {
		for _, p := range d.Schematic.Parts.Parts {
			used[strings.ToUpper(p.Name)] = true
		}
	}
	if d.Board != nil && d.Board.Elements != nil {
		for _, el := range d.Board.Elements.Elements {
			used[strings.ToUpper(el.Name)] = true
		}
	}
	return used
}
