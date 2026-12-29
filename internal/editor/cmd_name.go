package editor

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

func init() {
	register("NAME", func(e *Editor) Command { return &nameCmd{} })
	register("VALUE", func(e *Editor) Command {
		if e.deviceMode() {
			return &devValueCmd{}
		}
		return &valueCmd{}
	})
	register("SMASH", func(e *Editor) Command { return &smashCmd{} })
	register("REPOSITION", func(e *Editor) Command { return &repositionCmd{} })
	register("SPLIT", func(e *Editor) Command { return &splitCmd{} })
	register("OPTIMIZE", func(e *Editor) Command { return &optimizeCmd{} })
	register("MITER", func(e *Editor) Command { return &miterCmd{} })
	register("INFO", func(e *Editor) Command { return &infoCmd{} })
	register("SHOW", func(e *Editor) Command { return &showCmd{} })
	register("ATTRIBUTE", func(e *Editor) Command {
		if e.deviceMode() {
			return &devAttributeCmd{}
		}
		return &attributeCmd{}
	})
}

// --- NAME -------------------------------------------------------------------

type nameCmd struct{ args []string }

func (c *nameCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.args = append(c.args, t.Text)
	if len(c.args) == 2 {
		// NAME old_name new_name
		r, ok := e.findByName(c.args[0])
		if !ok {
			return false, fmt.Errorf("NAME: %s not found", c.args[0])
		}
		e.Change()
		err := e.rename(r, c.args[1])
		c.args = nil
		return true, err
	}
	return true, nil
}

func (c *nameCmd) Click(e *Editor, cl Click) error {
	h, ok := e.selectAt(cl)
	if !ok {
		return nil
	}
	if len(c.args) == 0 {
		// Without a new name, Eagle asks for it; for a net, with which
		// segments to rename and whether to place a label.
		if n, ok := h.Owner.(*eagle.Net); ok && h.Seg != nil {
			if nn, ok := e.UI.(NetNamer); ok {
				e.promptNetName(nn, n, h.Seg, n.Name)
				return nil
			}
		}
		if old := nameOf(h.Ref); old != "" {
			e.PromptRef = &h.Ref
			e.prompt("Name", "New name:", old, func(v string) error {
				if v == old {
					return nil
				}
				e.Change()
				return e.rename(h.Ref, v)
			})
		}
		return nil
	}
	// A net of several segments: Eagle's Name dialog asks which, with the
	// new name filled in.
	if n, ok := h.Owner.(*eagle.Net); ok && h.Seg != nil && e.settings().Confirm() == "OFF" {
		if nn, ok := e.UI.(NetNamer); ok && e.netScopes(n) != nil {
			e.promptNetName(nn, n, h.Seg, upper(c.args[0]))
			return nil
		}
	}
	e.Change()
	return e.rename(h.Ref, c.args[0])
}

func (c *nameCmd) End(e *Editor) error { c.args = nil; return nil }

// rename gives an object a new name, updating references.
func (e *Editor) rename(r Ref, name string) error {
	name = upper(name)
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		return e.renamePart(o.Part, name)
	case *eagle.Element:
		return e.renameElement(o, name)
	case *eagle.Moduleinst:
		return e.renameModuleinst(o, name)
	case *eagle.Pad:
		e.renameConnects(o.Name, name, false)
		o.Name = name
	case *eagle.Smd:
		e.renameConnects(o.Name, name, false)
		o.Name = name
	case *eagle.Pin:
		e.renameConnects(o.Name, name, true)
		o.Name = name
	case *eagle.Gate:
		return e.renameGate(r.Owner.(*eagle.Deviceset), o, name)
	default:
		switch ow := r.Owner.(type) {
		case *eagle.Net:
			if err := e.renameNet(ow, r.Seg, name); err != errAsked {
				return err
			}
		case *eagle.Bus:
			if err := e.busRenameConflict(ow, name); err != nil {
				return err
			}
			ow.Name = name
		case *eagle.Signal:
			ow.Name = name
		default:
			return fmt.Errorf("NAME: this object has no name")
		}
	}
	return nil
}

// busRenameConflict refuses a bus name that leaves out a net ending on the
// bus's wires (Eagle's Error on NAME, as on a BUS drawn onto a net).
func (e *Editor) busRenameConflict(b *eagle.Bus, name string) error {
	sh := e.sheet()
	if sh == nil || sh.Nets == nil {
		return nil
	}
	members := map[string]bool{}
	for _, m := range busMembers(name) {
		members[strings.ToUpper(m)] = true
	}
	for _, seg := range b.Segments {
		for _, it := range seg.Items {
			bw, ok := it.(*eagle.Wire)
			if !ok {
				continue
			}
			for _, n := range sh.Nets.Nets {
				if members[strings.ToUpper(n.Name)] {
					continue
				}
				for _, ns := range n.Segments {
					for _, x := range ns.Items {
						w, ok := x.(*eagle.Wire)
						if !ok {
							continue
						}
						h1, _ := onWire(bw, pt(w.X1, w.Y1))
						h2, _ := onWire(bw, pt(w.X2, w.Y2))
						if h1 || h2 {
							return fmt.Errorf("You cannot have nets physically connected to the bus that are not part of the bus specification\nYou must rename these nets, or remove their connection to this bus.")
						}
					}
				}
			}
		}
	}
	return nil
}

func (e *Editor) renamePart(old, name string) (err error) {
	sch := e.File.Drawing.Schematic
	defer func() {
		if err == nil {
			e.renameElementOf(old, name)
		}
	}()
	if sch.Parts != nil {
		for _, p := range sch.Parts.Parts {
			if strings.EqualFold(p.Name, name) {
				return fmt.Errorf("NAME: part %s already exists", name)
			}
		}
		for _, p := range sch.Parts.Parts {
			if p.Name == old {
				p.Name = name
			}
		}
	}
	for _, sh := range sch.Sheets.Sheets {
		if sh.Instances != nil {
			for _, in := range sh.Instances.Instances {
				if in.Part == old {
					in.Part = name
				}
			}
		}
		if sh.Nets != nil {
			for _, n := range sh.Nets.Nets {
				for _, s := range n.Segments {
					for _, it := range s.Items {
						if pr, ok := it.(*eagle.Pinref); ok && pr.Part == old {
							pr.Part = name
						}
					}
				}
			}
		}
	}
	return nil
}

func (e *Editor) renameElement(el *eagle.Element, name string) error {
	b := e.File.Drawing.Board
	for _, x := range b.Elements.Elements {
		if strings.EqualFold(x.Name, name) {
			return fmt.Errorf("NAME: element %s already exists", name)
		}
	}
	if se := e.schematicEditor(); se != nil && se != e {
		// Back annotation renames the part (and so this element).
		if err := se.renamePart(el.Name, name); err != nil {
			return err
		}
		se.modified()
		se.rev++
		return nil
	}
	old := el.Name
	el.Name = name
	if b.Signals != nil {
		for _, s := range b.Signals.Signals {
			for _, it := range s.Items {
				if cr, ok := it.(*eagle.Contactref); ok && cr.Element == old {
					cr.Element = name
				}
			}
		}
	}
	return nil
}

// --- VALUE ------------------------------------------------------------------

type valueCmd struct{ args []string }

func (c *valueCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	if t.Kind == command.Word && len(c.args) == 0 {
		switch upper(t.Text) {
		case "ON", "OFF":
			return true, nil // library device setting; not modeled
		}
	}
	c.args = append(c.args, t.Text)
	if len(c.args) == 2 {
		if err := e.requireDefaultVariant("Value"); err != nil {
			c.args = nil
			return true, err
		}
		r, ok := e.findByName(c.args[0])
		if !ok {
			return false, fmt.Errorf("VALUE: %s not found", c.args[0])
		}
		e.Change()
		e.setValue(r, c.args[1])
		c.args = nil
	}
	return true, nil
}

func (c *valueCmd) Click(e *Editor, cl Click) error {
	if err := e.requireDefaultVariant("Value"); err != nil {
		return err
	}
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RInstance || r.Kind == RElement })
	if !ok {
		return nil
	}
	if len(c.args) == 0 {
		// Without a new value, Eagle asks for it.
		old := e.valueOf(h.Ref)
		e.PromptRef = &h.Ref
		e.prompt("Value", fmt.Sprintf("New value for %s: ", nameOf(h.Ref)), old, func(v string) error {
			if v == old {
				return nil
			}
			e.Change()
			e.setValue(h.Ref, v)
			return nil
		})
		return nil
	}
	e.Change()
	e.setValue(h.Ref, c.args[0])
	return nil
}

func (e *Editor) setValue(r Ref, v string) {
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		if sch := e.File.Drawing.Schematic; sch.Parts != nil {
			for _, p := range sch.Parts.Parts {
				if p.Name == o.Part {
					p.Value = eagle.Some(v)
				}
			}
		}
	case *eagle.Element:
		o.Value = v
		// Back annotation: the part takes the value.
		if se := e.schematicEditor(); se != nil && se != e {
			if p := se.partByName(o.Name); p != nil {
				p.Value = eagle.Some(v)
				se.modified()
				se.rev++
			}
		}
	}
}

func (c *valueCmd) End(e *Editor) error { c.args = nil; return nil }

// --- SMASH / REPOSITION ---------------------------------------------------------

type smashCmd struct{}

func (c *smashCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word || t.Kind == command.String {
		if r, ok := e.findByName(t.Text); ok {
			e.Change()
			e.smash(r, true)
			return true, nil
		}
	}
	return false, nil
}

func (c *smashCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		e.Change()
		for _, g := range e.Group {
			e.smash(g.Ref, !cl.Shift)
		}
		return nil
	}
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RInstance || r.Kind == RElement })
	if !ok {
		return nil
	}
	e.Change()
	e.smash(h.Ref, !cl.Shift)
	return nil
}

func (c *smashCmd) End(e *Editor) error { return nil }

// smash separates a part's placeholder texts into attributes positioned
// where the texts are drawn (or reverses that).
func (e *Editor) smash(r Ref, on bool) {
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		if !on {
			o.Smashed = false
			o.Attributes = keepUnpositioned(o.Attributes)
			return
		}
		if o.Smashed {
			return
		}
		sym := e.instanceSymbol(o)
		if sym == nil {
			return
		}
		t := geom.Placement(o.X.MM(), o.Y.MM(), o.Rot.Mirror, o.Rot.Angle)
		o.Attributes = append(keepUnpositioned(o.Attributes), scene.SmashTexts(sym.Items, t)...)
		o.Smashed = true
	case *eagle.Element:
		if !on {
			o.Smashed = false
			o.Attributes = keepUnpositioned(o.Attributes)
			return
		}
		if o.Smashed {
			return
		}
		pkg := e.elementPackage(o)
		if pkg == nil {
			return
		}
		t := geom.Placement(o.X.MM(), o.Y.MM(), o.Rot.Mirror, o.Rot.Angle)
		o.Attributes = append(keepUnpositioned(o.Attributes), scene.SmashTexts(pkg.Items, t)...)
		o.Smashed = true
	}
}

// --- REPOSITION -------------------------------------------------------------

// repositionCmd puts a smashed part's texts back where its package (or
// symbol) places them, as Eagle's REPOSITION in its default mode, "Restore
// Default" (tools/parity synth-brd-reposition: U3's NAME moved away comes
// back).
type repositionCmd struct{}

func (c *repositionCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word || t.Kind == command.String {
		if r, ok := e.findByName(t.Text); ok {
			e.Change()
			e.reposition(r)
			return true, nil
		}
	}
	return false, nil
}

func (c *repositionCmd) Click(e *Editor, cl Click) error {
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RInstance || r.Kind == RElement })
	if !ok {
		return nil
	}
	e.Change()
	if e.Params.ReposWhat != "" {
		if el, ok := h.Obj.(*eagle.Element); ok {
			e.placeTexts(el)
			return nil
		}
	}
	e.reposition(h.Ref)
	return nil
}

func (c *repositionCmd) End(e *Editor) error { return nil }

// elementOutline is the box REPOSITION places texts around, as Eagle's: the
// package's silkscreen and drawing (lines with their width) and its pads'
// and SMDs' solder mask openings grown by 0.127 mm, texts left out, placed
// as the element is. DIL08 and 0204/7 packages come out as Eagle's; a
// C050-025X075 is 0.127 mm longer in Eagle.
func (e *Editor) elementOutline(el *eagle.Element) geom.Rect {
	pkg := e.elementPackage(el)
	r := geom.EmptyRect()
	if pkg == nil {
		return r
	}
	sc := scene.Package(pkg, e.boardRules())
	t := geom.Placement(el.X.MM(), el.Y.MM(), el.Rot.Mirror, el.Rot.Angle)
	for _, it := range sc.Items {
		if _, ok := it.Ref.(*eagle.Text); ok || it.Kind == scene.Label {
			continue
		}
		b := it.Shape.Bounds()
		switch it.Layer {
		case 1, 16, 17, 18, 31, 32, 41, 42, 43, 44, 45, 46:
			continue // the mask openings stand for the pads
		}
		if c, ok := it.Ref.(*eagle.Circle); ok {
			// A circle's own extent, not its drawn outline's (Eagle:
			// RADIAL2's silkscreen).
			r := c.Radius.MM() + c.Width.MM()/2
			b = geom.Rect{Min: geom.Pt{X: c.X.MM() - r, Y: c.Y.MM() - r}, Max: geom.Pt{X: c.X.MM() + r, Y: c.Y.MM() + r}}
		}
		for _, p := range []geom.Pt{b.Min, b.Max, {X: b.Min.X, Y: b.Max.Y}, {X: b.Max.X, Y: b.Min.Y}} {
			q := t.Apply(p)
			r = r.Union(geom.Rect{Min: q, Max: q})
		}
	}
	// Eagle's outline is 0.127 mm (5 mil) taller at the top and the
	// bottom, not wider (DIL14's sides are its silkscreen, its top its
	// pads' stop mask, each plus 0.127 there; AXIAL10's sides its stop
	// mask, its top the silkscreen plus 0.127).
	if !r.Empty() {
		r.Min.Y -= 0.127
		r.Max.Y += 0.127
	}
	return r
}

// placeTexts puts an element's NAME and/or VALUE at a spot of its outline
// (REPOSITION's Name, Value, Name & Value), as Eagle does: above the top row aligned to
// the bottom, below the bottom row aligned to the top, beside the middle
// row; both stacked NAME over VALUE a size and 0.254 mm apart (1.27 mm
// texts 1.524 apart, 0.8 mm ones 1.054), or in the middle row NAME
// above the outline and VALUE below.
func (e *Editor) placeTexts(el *eagle.Element) {
	box := e.elementOutline(el)
	if box.Empty() {
		return
	}
	row, col := e.Params.ReposSpot/3, e.Params.ReposSpot%3
	xs := []float64{box.Min.X, (box.Min.X + box.Max.X) / 2, box.Max.X}
	horiz := []string{"left", "center", "right"}
	find := func(n string) *eagle.Attribute {
		for _, a := range el.Attributes {
			if strings.EqualFold(a.Name, n) && a.X.Set {
				return a
			}
		}
		return nil
	}
	put := func(a *eagle.Attribute, x, y float64, align string) {
		if a == nil {
			return
		}
		a.X, a.Y = eagle.Some(coord(x)), eagle.Some(coord(y))
		a.Rot = eagle.Rotation{Angle: e.Params.ReposAngle}
		a.Align = align // "bottom-left", the default, is not written
	}
	size := func(a *eagle.Attribute) float64 {
		if a == nil || !a.Size.Set {
			return 1.778
		}
		return a.Size.V.MM()
	}
	name, value := find("NAME"), find("VALUE")
	switch e.Params.ReposWhat {
	case "name":
		value = nil
	case "value":
		name = nil
	}
	both := name != nil && value != nil
	x, h := xs[col], horiz[col]
	switch {
	case row == 0 && both:
		put(value, x, box.Max.Y, "bottom-"+h)
		put(name, x, box.Max.Y+size(value)+0.254, "bottom-"+h)
	case row == 2 && both:
		put(name, x, box.Min.Y, "top-"+h)
		put(value, x, box.Min.Y-size(name)-0.254, "top-"+h)
	case row == 1 && both:
		put(name, x, box.Max.Y, "bottom-"+h)
		put(value, x, box.Min.Y, "top-"+h)
	default:
		a := name
		if a == nil {
			a = value
		}
		switch {
		case row == 0:
			put(a, x, box.Max.Y, "bottom-"+h)
		case row == 2:
			put(a, x, box.Min.Y, "top-"+h)
		case col == 0:
			put(a, x, (box.Min.Y+box.Max.Y)/2, "center-right")
		case col == 2:
			put(a, x, (box.Min.Y+box.Max.Y)/2, "center-left")
		default:
			put(a, x, (box.Min.Y+box.Max.Y)/2-size(a)/2, "bottom-center")
		}
	}
}

// reposition gives a smashed part's attributes their default places.
func (e *Editor) reposition(r Ref) {
	var items []eagle.Elem
	var t geom.Xform
	var attrs []*eagle.Attribute
	switch o := r.Obj.(type) {
	case *eagle.Element:
		pkg := e.elementPackage(o)
		if pkg == nil || !o.Smashed {
			return
		}
		items, attrs = pkg.Items, o.Attributes
		t = geom.Placement(o.X.MM(), o.Y.MM(), o.Rot.Mirror, o.Rot.Angle)
	case *eagle.Instance:
		sym := e.instanceSymbol(o)
		if sym == nil || !o.Smashed {
			return
		}
		items, attrs = sym.Items, o.Attributes
		t = geom.Placement(o.X.MM(), o.Y.MM(), o.Rot.Mirror, o.Rot.Angle)
	default:
		return
	}
	for _, d := range scene.SmashTexts(items, t) {
		for _, a := range attrs {
			if !strings.EqualFold(a.Name, d.Name) || !a.X.Set {
				continue
			}
			a.X, a.Y, a.Size, a.Layer = d.X, d.Y, d.Size, d.Layer
			a.Ratio, a.Rot, a.Font, a.Align = d.Ratio, d.Rot, d.Font, d.Align
		}
	}
}

// keepUnpositioned keeps the attributes that carry values only (not text
// positions).
func keepUnpositioned(as []*eagle.Attribute) []*eagle.Attribute {
	var out []*eagle.Attribute
	for _, a := range as {
		if !a.X.Set {
			out = append(out, a)
		}
	}
	return out
}

func (e *Editor) elementPackage(el *eagle.Element) *eagle.Package {
	b := e.File.Drawing.Board
	if b == nil || b.Libraries == nil {
		return nil
	}
	lib := findLibrary(b.Libraries, el.Library, el.LibraryUrn)
	if lib == nil || lib.Packages == nil {
		return nil
	}
	for _, p := range lib.Packages.Packages {
		if p.Name == el.Package {
			return p
		}
	}
	return nil
}

// --- SPLIT ------------------------------------------------------------------

type splitCmd struct {
	w    *eagle.Wire // the second half, whose start follows the cursor
	prev *eagle.Wire
	ref  Ref
}

func (c *splitCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }

func (c *splitCmd) Click(e *Editor, cl Click) error {
	if c.w == nil {
		h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RWire && e.refVisible(r) })
		if !ok {
			return nil
		}
		w := h.Obj.(*eagle.Wire)
		if w.Curve != 0 {
			return fmt.Errorf("SPLIT: splitting arcs is not supported yet")
		}
		// Split at the point on the wire nearest the click.
		a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		p := nearestOnSeg(cl.At, a, b)
		if !cl.Typed {
			p = e.Snap(p, cl.Alt)
		}
		e.Change()
		second := *w
		second.X1, second.Y1 = coord(p.X), coord(p.Y)
		w.X2, w.Y2 = coord(p.X), coord(p.Y)
		insertAfter(h.Items, w, &second)
		c.w, c.prev, c.ref = &second, w, h.Ref
		return nil
	}
	// Place the split point. The first half runs to it with the wire bend
	// style (mitered, as LINE's), the second half straight from it, as
	// Eagle's (tools/parity synth-brd-miter-split).
	e.Change()
	p := cl.At
	steps := e.bendPath(pt(c.prev.X1, c.prev.Y1), p)
	c.prev.X2, c.prev.Y2 = coord(steps[0].P.X), coord(steps[0].P.Y)
	last := c.prev
	for i := 1; i < len(steps); i++ {
		n := *c.prev
		n.X1, n.Y1 = last.X2, last.Y2
		n.X2, n.Y2 = coord(steps[i].P.X), coord(steps[i].P.Y)
		n.Curve = roundCurve(steps[i].Curve)
		insertAfter(c.ref.Items, last, &n)
		last = &n
	}
	c.w.X1, c.w.Y1 = coord(p.X), coord(p.Y)
	// Eagle's SPLIT goes on: the next click bends the rest again
	// (tools/parity synth-brd-split-three). The rest is split at the point just
	// placed, the piece from it following the next click.
	rest := *c.w
	c.w.X2, c.w.Y2 = c.w.X1, c.w.Y1
	insertAfter(c.ref.Items, c.w, &rest)
	c.prev, c.w = c.w, &rest
	return nil
}

func nearestOnSeg(p, a, b geom.Pt) geom.Pt {
	d := b.Sub(a)
	l2 := d.Dot(d)
	if l2 == 0 {
		return a
	}
	t := math.Max(0, math.Min(1, p.Sub(a).Dot(d)/l2))
	return a.Add(d.Scale(t))
}

// insertAfter inserts n after obj in an item list.
func insertAfter(items *[]eagle.Elem, obj any, n eagle.Elem) {
	if items == nil {
		return
	}
	for i, it := range *items {
		if any(it) == obj {
			s := append((*items)[:i+1:i+1], n)
			*items = append(s, (*items)[i+1:]...)
			return
		}
	}
	*items = append(*items, n)
}

func (c *splitCmd) End(e *Editor) error { c.unsplit(); return nil }
func (c *splitCmd) Cancel(e *Editor)    { c.unsplit() }

// unsplit drops the split waiting for its point: after a placed one, the
// piece of no length before the rest of the wire.
func (c *splitCmd) unsplit() {
	if c.prev != nil && c.w != nil && c.prev.X1 == c.prev.X2 && c.prev.Y1 == c.prev.Y2 {
		removeItem(c.ref.Items, c.prev)
	}
	c.w, c.prev = nil, nil
}

// --- OPTIMIZE ---------------------------------------------------------------

type optimizeCmd struct{ did bool }

func (c *optimizeCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }
func (c *optimizeCmd) Click(e *Editor, cl Click) error {
	c.did = true
	e.Change()
	e.optimizeAll()
	return nil
}
func (c *optimizeCmd) End(e *Editor) error {
	if !c.did {
		e.Change()
		e.optimizeAll()
	}
	c.did = false
	return nil
}

// optimizeAll joins collinear straight wire segments that share an end,
// within each net segment, signal and the plain items.
func (e *Editor) optimizeAll() { e.optimizeWhere(nil) }

// optimizeWhere is optimizeAll limited to joints for which at returns true
// (nil means everywhere).
func (e *Editor) optimizeWhere(at func(geom.Pt) bool) {
	join := func(items *[]eagle.Elem) {
		for changed := true; changed; {
			changed = false
			for i := 0; i < len(*items) && !changed; i++ {
				a, ok := (*items)[i].(*eagle.Wire)
				if !ok || a.Curve != 0 {
					continue
				}
				for j := i + 1; j < len(*items); j++ {
					b, ok := (*items)[j].(*eagle.Wire)
					if !ok || b.Curve != 0 || a.Layer != b.Layer || a.Width != b.Width || a.Style != b.Style {
						continue
					}
					if m := e.mergeCollinear(*items, a, b, at); m {
						*items = append((*items)[:j], (*items)[j+1:]...)
						changed = true
						break
					}
				}
			}
		}
	}
	if items := e.plainItems(); items != nil {
		join(items)
	}
	switch e.Kind {
	case Schematic:
		if sh := e.sheet(); sh != nil && sh.Nets != nil {
			for _, n := range sh.Nets.Nets {
				for _, s := range n.Segments {
					join(&s.Items)
				}
			}
		}
	case Board:
		if b := e.File.Drawing.Board; b.Signals != nil {
			for _, s := range b.Signals.Signals {
				join(&s.Items)
			}
		}
	}
}

// mergeCollinear extends a with b if they share an end and lie on one
// line, and no other wire, junction or pin meets at the shared end.
func (e *Editor) mergeCollinear(items []eagle.Elem, a, b *eagle.Wire, at func(geom.Pt) bool) bool {
	a1, a2, b1, b2 := pt(a.X1, a.Y1), pt(a.X2, a.Y2), pt(b.X1, b.Y1), pt(b.X2, b.Y2)
	var shared, aFar, bFar geom.Pt
	switch {
	case a2.Eq(b1, 1e-6):
		shared, aFar, bFar = a2, a1, b2
	case a2.Eq(b2, 1e-6):
		shared, aFar, bFar = a2, a1, b1
	case a1.Eq(b1, 1e-6):
		shared, aFar, bFar = a1, a2, b2
	case a1.Eq(b2, 1e-6):
		shared, aFar, bFar = a1, a2, b1
	default:
		return false
	}
	if at != nil && !at(shared) {
		return false
	}
	ends := 0
	for _, it := range items {
		switch o := it.(type) {
		case *eagle.Wire:
			if pt(o.X1, o.Y1).Eq(shared, 1e-6) {
				ends++
			}
			if pt(o.X2, o.Y2).Eq(shared, 1e-6) {
				ends++
			}
		case *eagle.Junction:
			if pt(o.X, o.Y).Eq(shared, 1e-6) {
				return false
			}
		}
	}
	if ends != 2 || e.endFixed(shared) {
		return false
	}
	d1, d2 := shared.Sub(aFar), bFar.Sub(shared)
	if math.Abs(d1.Cross(d2)) > 1e-9 || d1.Dot(d2) <= 0 {
		return false
	}
	// The joined wire keeps a's direction.
	if shared.Eq(a1, 1e-6) {
		a.X1, a.Y1, a.X2, a.Y2 = coord(bFar.X), coord(bFar.Y), coord(aFar.X), coord(aFar.Y)
	} else {
		a.X1, a.Y1, a.X2, a.Y2 = coord(aFar.X), coord(aFar.Y), coord(bFar.X), coord(bFar.Y)
	}
	return true
}

// --- MITER ------------------------------------------------------------------

type miterCmd struct{}

// Param sets the miter radius, which stays for later MITER clicks and for
// the bends of LINE, NET, POLYGON and SPLIT (Eagle: "MITER -1;" then
// "MITER (x y)" cuts straight).
func (c *miterCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && command.IsNumber(t.Text) {
		n, _ := command.ParseNumber(t.Text)
		e.Params.Miter = e.ToMM(n)
		return true, nil
	}
	return false, nil
}

// Click miters the joint of two straight wires at the clicked point by
// inserting a wire across the corner: an arc of the miter radius for a
// positive radius, a straight wire for a negative one (miterCorner).
func (c *miterCmd) Click(e *Editor, cl Click) error {
	var hits []Hit
	e.eachObject(func(r Ref) {
		if w, ok := r.Obj.(*eagle.Wire); ok && w.Curve == 0 {
			if pt(w.X1, w.Y1).Eq(cl.At, 1e-6) || pt(w.X2, w.Y2).Eq(cl.At, 1e-6) {
				hits = append(hits, Hit{Ref: r})
			}
		}
	})
	if len(hits) != 2 || e.Params.Miter == 0 {
		return nil
	}
	a, b := hits[0].Obj.(*eagle.Wire), hits[1].Obj.(*eagle.Wire)
	far := func(w *eagle.Wire) geom.Pt {
		if p := pt(w.X1, w.Y1); !p.Eq(cl.At, 1e-6) {
			return p
		}
		return pt(w.X2, w.Y2)
	}
	steps := miterCorner(far(a), cl.At, far(b), e.Params.Miter)
	if len(steps) != 2 {
		return nil
	}
	cut := func(w *eagle.Wire, p geom.Pt) {
		if pt(w.X1, w.Y1).Eq(cl.At, 1e-6) {
			w.X1, w.Y1 = coord(p.X), coord(p.Y)
		} else {
			w.X2, w.Y2 = coord(p.X), coord(p.Y)
		}
	}
	e.Change()
	pa, pb := steps[0].P, steps[1].P
	cut(a, pa)
	cut(b, pb)
	m := *a
	m.X1, m.Y1, m.X2, m.Y2 = coord(pa.X), coord(pa.Y), coord(pb.X), coord(pb.Y)
	m.Curve = roundCurve(steps[1].Curve)
	insertAfter(hits[0].Items, a, &m)
	return nil
}

func (c *miterCmd) End(e *Editor) error { return nil }

// --- INFO and SHOW ------------------------------------------------------------

type infoCmd struct{}

func (c *infoCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && strings.EqualFold(t.Text, ".dbl") {
		// INFO .dbl in a design block's editor: Design Block properties.
		if u, ok := e.UI.(BlockPropertiesUI); ok && e.Block != nil {
			u.ShowBlockProperties(e)
			return true, nil
		}
		return false, errors.New("INFO .dbl: not a design block")
	}
	if t.Kind == command.Word || t.Kind == command.String {
		if r, ok := e.findByName(t.Text); ok {
			e.propPointSet = false
			if p, ok := e.UI.(PropertiesUI); ok && len(e.Properties(r)) > 0 {
				p.ShowProperties(e, r)
				return true, nil
			}
			e.UI.Info(describe(r))
			return true, nil
		}
	}
	return false, nil
}
func (c *infoCmd) Click(e *Editor, cl Click) error {
	if h, ok := e.selectAt(cl); ok {
		e.setPropPoint(cl.Pos)
		if p, ok := e.UI.(PropertiesUI); ok && len(e.Properties(h.Ref)) > 0 {
			p.ShowProperties(e, h.Ref)
			return nil
		}
		e.UI.Info(describe(h.Ref))
	}
	return nil
}
func (c *infoCmd) End(e *Editor) error { return nil }

// describe returns a textual summary of an object for INFO.
func describe(r Ref) string {
	var b strings.Builder
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		fmt.Fprintf(&b, "Wire (%s %s) (%s %s) width %s layer %d", o.X1, o.Y1, o.X2, o.Y2, o.Width, o.Layer)
		if o.Curve != 0 {
			fmt.Fprintf(&b, " curve %g", o.Curve)
		}
	case *eagle.Instance:
		fmt.Fprintf(&b, "Part %s gate %s at (%s %s) %s", o.Part, o.Gate, o.X, o.Y, o.Rot)
	case *eagle.Element:
		fmt.Fprintf(&b, "Element %s (%s) package %s at (%s %s) %s", o.Name, o.Value, o.Package, o.X, o.Y, o.Rot)
	case *eagle.Text:
		fmt.Fprintf(&b, "Text %q at (%s %s) size %s layer %d", o.Text, o.X, o.Y, o.Size, o.Layer)
	default:
		fmt.Fprintf(&b, "%T", o)
	}
	switch ow := r.Owner.(type) {
	case *eagle.Net:
		fmt.Fprintf(&b, ", net %s", ow.Name)
	case *eagle.Signal:
		fmt.Fprintf(&b, ", signal %s", ow.Name)
	}
	return b.String()
}

// --- ATTRIBUTE ----------------------------------------------------------------

// attributeCmd is ATTRIBUTE part name 'value' [point] | DELETE. In a
// schematic Eagle also places the attribute on the part's gate: at the
// point given or the gate's origin, size 1.778 on layer 96, displayed as
// CHANGE DISPLAY last said (the value at first). DELETE, unquoted, removes
// the attribute (tools/parity sch-attr2, sch-attributes).
type attributeCmd struct {
	args   []string
	quoted []bool
	at     *geom.Pt
}

func (c *attributeCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word || t.Kind == command.String {
		c.args = append(c.args, t.Text)
		c.quoted = append(c.quoted, t.Kind == command.String)
		return true, nil
	}
	return false, nil
}

func (c *attributeCmd) Click(e *Editor, cl Click) error {
	p := cl.At
	c.at = &p
	return nil
}

func (c *attributeCmd) End(e *Editor) error {
	a, quoted, at := c.args, c.quoted, c.at
	*c = attributeCmd{}
	if len(a) >= 1 && a[0] == "*" {
		return e.globalAttribute(a[1:])
	}
	if len(a) < 3 {
		return nil
	}
	part, name, value := a[0], upper(a[1]), a[2]
	del := !quoted[2] && strings.EqualFold(value, "DELETE")
	without := func(as []*eagle.Attribute) []*eagle.Attribute {
		var keep []*eagle.Attribute
		for _, x := range as {
			if x.Name != name {
				keep = append(keep, x)
			}
		}
		return keep
	}
	e.Change()
	switch e.Kind {
	case Schematic:
		sch := e.File.Drawing.Schematic
		if sch.Parts == nil {
			return nil
		}
		for _, p := range sch.Parts.Parts {
			if !strings.EqualFold(p.Name, part) {
				continue
			}
			var first *eagle.Instance
			for _, sh := range sch.Sheets.Sheets {
				if sh.Instances == nil {
					continue
				}
				for _, in := range sh.Instances.Instances {
					if in.Part != p.Name {
						continue
					}
					if del {
						in.Attributes = without(in.Attributes)
					} else if first == nil {
						first = in
					}
				}
			}
			if del {
				p.Attributes = without(p.Attributes)
				return nil
			}
			p.Attributes = setAttr(p.Attributes, name, value)
			if first != nil {
				e.placeInstanceAttr(first, name, at)
			}
			return nil
		}
	case Board:
		for _, el := range e.File.Drawing.Board.Elements.Elements {
			if strings.EqualFold(el.Name, part) {
				if del {
					el.Attributes = without(el.Attributes)
					return nil
				}
				a := setElementAttr(el, name, value)
				// Its layer is displayed (Eagle: tValues of the bga
				// example comes on).
				if l := e.layerByNumber(a.Layer.V); a.Layer.Set && l != nil {
					l.Visible = true
				}
				return nil
			}
		}
	}
	return fmt.Errorf("ATTRIBUTE: %s not found", part)
}

// placeInstanceAttr gives a gate the placed copy of a part's attribute
// (none when it has one already).
func (e *Editor) placeInstanceAttr(in *eagle.Instance, name string, at *geom.Pt) {
	for _, x := range in.Attributes {
		if x.Name == name {
			return
		}
	}
	a := eagle.NewAttribute()
	a.Name = name
	a.X, a.Y = eagle.Some(in.X), eagle.Some(in.Y)
	if at != nil {
		a.X, a.Y = eagle.Some(coord(at.X)), eagle.Some(coord(at.Y))
	}
	a.Size, a.Layer = eagle.Some(eagle.FromMM(1.778)), eagle.Some(96)
	a.Rot = in.Rot
	if d := e.Params.AttrDisplay; d != "" {
		a.Display = d
	}
	in.Attributes = append(in.Attributes, a) // after the ones it has
}

// globalAttribute is ATTRIBUTE * [name ['value' | DELETE]]: the
// drawing's global attributes (a schematic's apply to its board too, as
// Eagle keeps them consistent). With no value it lists them.
func (e *Editor) globalAttribute(a []string) error {
	if len(a) < 2 {
		var lines []string
		for _, x := range e.GlobalAttributes() {
			if len(a) == 0 || strings.EqualFold(x.Name, a[0]) {
				lines = append(lines, x.Name+" = "+x.Value.V)
			}
		}
		e.UI.Info("Global attributes:\n" + strings.Join(lines, "\n"))
		return nil
	}
	name, value := upper(a[0]), a[1]
	del := len(a) == 2 && strings.EqualFold(value, "DELETE")
	if a2 := globalAttrs(e); a2 == nil {
		return fmt.Errorf("ATTRIBUTE *: no global attributes in this drawing")
	}
	e.Change()
	for _, ed := range []*Editor{e, e.Pair} {
		if ed == nil {
			continue
		}
		ga := globalAttrs(ed)
		if ga == nil {
			continue
		}
		if *ga == nil {
			*ga = eagle.NewAttributes()
		}
		if del {
			var keep []*eagle.Attribute
			for _, x := range (*ga).Attributes {
				if !strings.EqualFold(x.Name, name) {
					keep = append(keep, x)
				}
			}
			(*ga).Attributes = keep
		} else {
			(*ga).Attributes = setAttr((*ga).Attributes, name, value)
		}
	}
	return nil
}

// globalAttrs is where a drawing keeps its global attributes (nil: a
// library, which has none).
func globalAttrs(e *Editor) **eagle.Attributes {
	d := e.File.Drawing
	switch {
	case d.Schematic != nil:
		return &d.Schematic.Attributes
	case d.Board != nil:
		return &d.Board.Attributes
	}
	return nil
}

// GlobalAttributes are the drawing's global attributes.
func (e *Editor) GlobalAttributes() []*eagle.Attribute {
	ga := globalAttrs(e)
	if ga == nil || *ga == nil {
		return nil
	}
	return (*ga).Attributes
}

// setElementAttr sets a board element's attribute. A new one goes in name
// order, at the element's origin with its rotation, size 1.778 on tDocu
// (Eagle: an attribute BAZ given to R1 comes before R1's NAME).
func setElementAttr(el *eagle.Element, name, value string) *eagle.Attribute {
	for _, a := range el.Attributes {
		if a.Name == name {
			a.Value = eagle.Some(value)
			return a
		}
	}
	a := eagle.NewAttribute()
	a.Name, a.Value = name, eagle.Some(value)
	a.X, a.Y = eagle.Some(el.X), eagle.Some(el.Y)
	a.Size, a.Layer = eagle.Some(eagle.FromMM(1.778)), eagle.Some(27)
	a.Rot = el.Rot
	i := 0
	for i < len(el.Attributes) && el.Attributes[i].Name < name {
		i++
	}
	el.Attributes = slices.Insert(el.Attributes, i, a)
	return a
}

func setAttr(as []*eagle.Attribute, name, value string) []*eagle.Attribute {
	for _, a := range as {
		if a.Name == name {
			a.Value = eagle.Some(value)
			return as
		}
	}
	a := eagle.NewAttribute()
	a.Name = name
	a.Value = eagle.Some(value)
	return append(as, a)
}

// Question is a confirmation as Eagle's Warning box asks it: the options
// (its buttons), the one Enter picks, and whether Cancel follows them.
type Question struct {
	Text    string
	Options []string
	Enter   int
	Cancel  bool
}

// Asker is implemented by UIs that can ask the user to choose among
// options (Eagle's confirmation dialogs). Ask returns the chosen index, or
// -1 for Cancel.
type Asker interface {
	Ask(q Question) int
}

// LaterAsker is implemented by UIs that ask a question once the input
// that raised it is over, giving the choice (-1 for Cancel) to done:
// questions whose answer is a new operation, not a replay of the input
// (MOVE's supply pins).
type LaterAsker interface {
	AskLater(q Question, done func(choice int) error)
}

// confirmChoice answers a question with several options and Cancel, Enter
// picking the default (see ask).
func (e *Editor) confirmChoice(question string, options []string, def int) int {
	return e.ask(Question{Text: question, Options: options, Enter: def, Cancel: true}, def)
}

// ask answers a question: SET CONFIRM OPTn picks option n, YES the first
// and NO the second; otherwise the UI asks, and without a UI def is used.
func (e *Editor) ask(q Question, def int) int {
	options := q.Options
	switch c := e.settings().Confirm(); {
	case c == "YES":
		return 0
	case c == "NO":
		return min(1, len(options)-1)
	case strings.HasPrefix(c, "OPT"):
		if n, err := strconv.Atoi(c[3:]); err == nil && n >= 1 && n <= len(options) {
			return n - 1
		}
	}
	if a, ok := e.UI.(Asker); ok {
		return a.Ask(q)
	}
	return def
}

// NetNamer is implemented by UIs with Eagle's Name dialog for nets: the
// new name, which segments to rename (scopes, when the net has several:
// 0 this segment, 1 every segment on this sheet, 2 all on all sheets) and
// "Place label" (checked by default when the segment has no label).
type NetNamer interface {
	PromptNetName(old string, scopes []string, label bool, done func(name string, scope int, label bool) error)
}

// promptNetName asks for a net's new name; OK renames it and, with Place
// label, starts LABEL with the segment (the label hangs at the mouse).
func (e *Editor) promptNetName(nn NetNamer, n *eagle.Net, seg *eagle.Segment, initial string) {
	old := n.Name
	scopes := e.netScopes(n)
	label := true
	for _, it := range seg.Items {
		if _, ok := it.(*eagle.Label); ok {
			label = false
		}
	}
	nn.PromptNetName(initial, scopes, label, func(name string, scope int, place bool) error {
		defer e.endOp()
		if name != old {
			e.Change()
			e.netScope = &scope
			err := e.renameNet(n, seg, upper(name))
			e.netScope = nil
			if err == errAsked {
				return nil // asked whether to connect; answered, this runs again
			}
			if err != nil {
				return err
			}
		}
		if place {
			e.start("LABEL")
			if c, ok := e.active.(*labelCmd); ok {
				c.seg = seg
			}
			e.activeName = "LABEL"
		}
		return nil
	})
}

// netScopes are the Name dialog's "Change Name of" choices for a net: none
// for a net of one segment on one sheet.
func (e *Editor) netScopes(n *eagle.Net) []string {
	sh := e.sheet()
	elsewhere := false
	for _, s := range e.File.Drawing.Schematic.Sheets.Sheets {
		if s != sh && netOnSheet(s, n.Name) != nil {
			elsewhere = true
		}
	}
	if len(n.Segments) <= 1 && !elsewhere {
		return nil
	}
	scopes := []string{"this Segment", "every Segment on this Sheet"}
	if elsewhere {
		scopes = append(scopes, "all Segments on all Sheets")
	}
	return scopes
}

// errAsked is renameNet's error while the UI asks a question.
var errAsked = errors.New("asked")

// removeNet takes a net off a sheet.
func (e *Editor) removeNet(sh *eagle.Sheet, n *eagle.Net) {
	for i, x := range sh.Nets.Nets {
		if x == n {
			sh.Nets.Nets = append(sh.Nets.Nets[:i], sh.Nets.Nets[i+1:]...)
			return
		}
	}
}

// renameNet renames a net, or just one of its segments, as Eagle's NAME
// dialog offers when the net has more than one segment.
func (e *Editor) renameNet(n *eagle.Net, seg *eagle.Segment, name string) error {
	old := n.Name
	sch := e.File.Drawing.Schematic
	sh := e.sheet()
	elsewhere := false
	for _, s := range sch.Sheets.Sheets {
		if s != sh && netOnSheet(s, old) != nil {
			elsewhere = true
		}
	}
	choice := 1
	if e.netScope != nil {
		choice = *e.netScope // chosen in the Name dialog
	} else if len(n.Segments) > 1 || elsewhere {
		choice = e.confirmChoice("Rename net "+old,
			[]string{"only this segment", "every segment on this sheet", "all segments on all sheets"}, 1)
	}
	if choice == -1 {
		return nil
	}
	if ex := netOnSheet(sh, name); ex != nil && ex != n && choice != 2 {
		q := Question{Text: fmt.Sprintf("Connect %s and %s?", old, ex.Name), Options: []string{"Yes", "No"}}
		switch e.ask(q, 0) {
		case -1:
			return errAsked
		case 1:
			return nil
		}
		if choice == 1 || len(n.Segments) == 1 || seg == nil {
			ex.Segments = append(ex.Segments, n.Segments...)
			e.removeNet(sh, n)
			return nil
		}
	}
	switch choice {
	case 0:
		if seg == nil || len(n.Segments) == 1 {
			n.Name = name
			return nil
		}
		for i, s := range n.Segments {
			if s == seg {
				n.Segments = append(n.Segments[:i], n.Segments[i+1:]...)
				break
			}
		}
		if ex := netOnSheet(sh, name); ex != nil && ex != n {
			ex.Segments = append(ex.Segments, seg)
			return nil
		}
		nn := eagle.NewNet()
		nn.Name, nn.Class = name, n.Class
		nn.Segments = []*eagle.Segment{seg}
		sh.Nets.Nets = append(sh.Nets.Nets, nn)
	case 2:
		for _, s := range sch.Sheets.Sheets {
			if x := netOnSheet(s, old); x != nil {
				x.Name = name
			}
		}
	default:
		n.Name = name
	}
	return nil
}

// renameConnects updates the device connects of a library when a pad (in
// the edited package) or a pin (in the edited symbol) is renamed.
func (e *Editor) renameConnects(old, name string, pin bool) {
	l := e.library()
	if l == nil || l.Devicesets == nil {
		return
	}
	for _, ds := range l.Devicesets.Devicesets {
		gates := map[string]bool{}
		if pin && ds.Gates != nil {
			for _, g := range ds.Gates.Gates {
				if strings.EqualFold(g.Symbol, e.LibObject) {
					gates[g.Name] = true
				}
			}
		}
		if ds.Devices == nil {
			continue
		}
		for _, dev := range ds.Devices.Devices {
			if dev.Connects == nil {
				continue
			}
			if !pin && !(dev.Package.Set && strings.EqualFold(dev.Package.V, e.LibObject)) {
				continue
			}
			for _, c := range dev.Connects.Connects {
				if pin && gates[c.Gate] && c.Pin == old {
					c.Pin = name
				}
				if !pin {
					// A connect may list several pads separated by spaces.
					pads := strings.Fields(c.Pad)
					for i, p := range pads {
						if p == old {
							pads[i] = name
						}
					}
					c.Pad = strings.Join(pads, " ")
				}
			}
			sortConnects(dev)
		}
	}
}

// sortConnects orders a device's connects by gate and pin name, as Eagle
// keeps them.
func sortConnects(dev *eagle.Device) {
	if dev.Connects == nil {
		return
	}
	cs := dev.Connects.Connects
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].Gate != cs[j].Gate {
			return cs[i].Gate < cs[j].Gate
		}
		return cs[i].Pin < cs[j].Pin
	})
}
