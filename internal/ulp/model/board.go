package model

import (
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/ulp"
)

// Board objects: UL_BOARD, UL_ELEMENT, UL_SIGNAL, UL_CONTACTREF, UL_VIA,
// UL_CLASS, UL_VARIANTDEF and UL_VARIANT.

func newBoard(w *world) *object {
	if w == nil || w.d.Board == nil {
		return nil
	}
	b := w.d.Board
	o := &object{typ: "UL_BOARD", ref: b}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "area":
			return ulp.Obj(newArea(w.boardArea())), true
		case "grid":
			return ulp.Obj(newGrid(w.d)), true
		case "name":
			return sval(w.path), true
		case "description":
			return sval(descText(b.Description)), true
		case "headline":
			return sval(headline(b.Description)), true
		}
		return drawingMembers(w, n)
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "attributes":
			globalAttributes(b.Attributes, f)
		case "classes":
			classesLoop(b.Classes, f)
		case "elements":
			if b.Elements != nil {
				els := sortedBy(b.Elements.Elements, func(e *eagle.Element) string { return e.Name })
				each(els, func(e *eagle.Element) *object { return newElement(w, e) }, f)
			}
		case "errors":
			errorsLoop(w, f)
		case "layers":
			layersLoop(w, f)
		case "libraries":
			if b.Libraries != nil {
				ls := sortedBy(b.Libraries.Libraries, libName)
				each(ls, func(l *eagle.Library) *object { return newLibrary(w, l, false) }, f)
			}
		case "signals":
			if b.Signals != nil {
				ss := sortedBy(b.Signals.Signals, func(s *eagle.Signal) string { return s.Name })
				each(ss, func(s *eagle.Signal) *object { return newSignal(w, s) }, f)
			}
		case "variantdefs":
			variantdefsLoop(b.Variantdefs, f)
		default:
			return plainLoop(w, n, plainItems(b.Plain), ident, f)
		}
		return true
	}
	o.sub = func() []any {
		var out []any
		out = append(out, elems(plainItems(b.Plain))...)
		if b.Elements != nil {
			for _, e := range b.Elements.Elements {
				out = append(out, e)
			}
		}
		if b.Signals != nil {
			for _, s := range b.Signals.Signals {
				out = append(out, elems(s.Items)...)
			}
		}
		return out
	}
	return o
}

func plainItems(p *eagle.Plain) []eagle.Elem {
	if p == nil {
		return nil
	}
	return p.Items
}

// drawingMembers are the members boards and schematics share.
func drawingMembers(w *world, n string) (ulp.Value, bool) {
	switch n {
	case "alwaysvectorfont":
		v := 0
		if w.h.settingBool(w.d, "alwaysvectorfont") {
			v = AlwaysVectorFontPersistent
		}
		return ival(v), true
	case "checked":
		return bval(w.checked()), true
	case "verticaltext":
		if w.h.setting(w.d, "verticaltext") == "down" {
			return ival(1), true
		}
		return ival(0), true
	}
	return ulp.Value{}, false
}

func (h *Host) setting(d *eagle.Drawing, name string) string {
	if d.Settings == nil {
		return ""
	}
	for _, s := range d.Settings.Settings {
		switch name {
		case "verticaltext":
			if s.Verticaltext.Set {
				return s.Verticaltext.V
			}
		}
	}
	return ""
}

func (h *Host) settingBool(d *eagle.Drawing, name string) bool {
	if d.Settings == nil {
		return false
	}
	for _, s := range d.Settings.Settings {
		if name == "alwaysvectorfont" && s.Alwaysvectorfont.Set {
			return s.Alwaysvectorfont.V
		}
	}
	return false
}

// globalAttributes loops through a drawing's global attributes.
func globalAttributes(as *eagle.Attributes, f func(ulp.Object) bool) {
	if as == nil {
		return
	}
	list := sortedBy(as.Attributes, func(a *eagle.Attribute) string { return a.Name })
	each(list, func(a *eagle.Attribute) *object {
		return newAttribute(attr{name: a.Name, value: a.Value.Or(""), def: a.Value.Or(""), ref: a})
	}, f)
}

// classesLoop loops through the 16 net classes; those not defined have
// an empty name.
func classesLoop(cs *eagle.Classes, f func(ulp.Object) bool) {
	for i := 0; i < 16; i++ {
		if !f(newClass(cs, i)) {
			return
		}
	}
}

func findClass(cs *eagle.Classes, n int) *eagle.Class {
	if cs == nil {
		return nil
	}
	for _, c := range cs.Classes {
		if c.Number == n {
			return c
		}
	}
	return nil
}

func newClass(cs *eagle.Classes, n int) *object {
	c := findClass(cs, n)
	if c == nil {
		c = &eagle.Class{Number: n}
	}
	clearance := func(other int) int64 {
		for _, cl := range c.Clearances {
			if cl.Class == other {
				return int64(cl.Value)
			}
		}
		return 0
	}
	return &object{typ: "UL_CLASS", ref: c, mem: func(m string) (ulp.Value, bool) {
		switch m {
		case "clearance":
			return indexed(ulp.Int(clearance(n)), "int[class]", func(k ulp.Value) (ulp.Value, error) {
				return ulp.Int(clearance(int(k.AsInt()))), nil
			}), true
		case "drill":
			return cval(c.Drill), true
		case "name":
			return sval(c.Name), true
		case "number":
			return ival(c.Number), true
		case "width":
			return cval(c.Width), true
		}
		return ulp.Value{}, false
	}}
}

func variantdefsLoop(vs *eagle.Variantdefs, f func(ulp.Object) bool) {
	if vs == nil || len(vs.Variantdefs) == 0 {
		// Eagle: a drawing without assembly variants has one, named ''
		// (the two quotes).
		f(newVariantdef(&eagle.Variantdef{Name: noVariant}))
		return
	}
	list := sortedBy(vs.Variantdefs, func(v *eagle.Variantdef) string { return v.Name })
	each(list, newVariantdef, f)
}

// noVariant is the name Eagle gives the one assembly variant of a drawing
// without variants (variantdefs(), variant()).
const noVariant = "''"

func newVariantdef(v *eagle.Variantdef) *object {
	if v == nil {
		return nil
	}
	return &object{typ: "UL_VARIANTDEF", ref: v, mem: func(n string) (ulp.Value, bool) {
		if n == "name" {
			return sval(v.Name), true
		}
		return ulp.Value{}, false
	}}
}

// --- UL_ELEMENT -----------------------------------------------------------

func (w *world) element(name string) *eagle.Element {
	b := w.d.Board
	if b == nil || b.Elements == nil {
		return nil
	}
	for _, e := range b.Elements.Elements {
		if strings.EqualFold(e.Name, name) {
			return e
		}
	}
	return nil
}

// boardLibrary is the copy of a library a board or schematic carries.
func (w *world) boardLibrary(name, urn string) *eagle.Library {
	var ls *eagle.Libraries
	switch {
	case w.d.Board != nil:
		ls = w.d.Board.Libraries
	case w.d.Schematic != nil:
		ls = w.d.Schematic.Libraries
	}
	if ls == nil {
		return nil
	}
	for _, l := range ls.Libraries {
		if l.Name.V == name && l.Urn == urn {
			return l
		}
	}
	return nil
}

// elementState is an element's value and populate flag in the assembly
// variant the ULP sees: the element's own in the board's current
// variant, otherwise as the schematic's part (or the element's variant
// list) gives them.
func (w *world) elementState(e *eagle.Element) (string, bool) {
	v := w.h.currentVariant()
	if v == w.d.AssemblyVariant() {
		return e.Value, e.Populate
	}
	if sw := w.h.schWorld(); sw != nil {
		if p := sw.part(e.Name); p != nil {
			pr := &partRef{w: sw, p: p}
			return pr.value(), pr.populate()
		}
	}
	if vr := eagle.FindVariant(e.Variants, v); vr != nil {
		return vr.Value.Or(e.Value), vr.Populate
	}
	return e.Value, e.Populate
}

// elementLookup resolves an element's text placeholders (>NAME, >VALUE,
// attributes, then the drawing's variables).
func (w *world) elementLookup(e *eagle.Element) func(string) (string, bool) {
	value, _ := w.elementState(e)
	return func(key string) (string, bool) {
		switch key {
		case "NAME":
			return e.Name, true
		case "VALUE":
			return value, true
		case "PACKAGE":
			return e.Package, true
		}
		for _, a := range e.Attributes {
			if strings.EqualFold(a.Name, key) && a.Value.Set {
				return a.Value.V, true
			}
		}
		return "", false
	}
}

// elementAttrs are an element's attributes: its user attributes and its
// placeholders with a position (NAME, VALUE), in name order.
func (w *world) elementAttrs(e *eagle.Element) []attr {
	lookup := w.elementLookup(e)
	var out []attr
	for _, a := range e.Attributes {
		v, ok := lookup(strings.ToUpper(a.Name))
		if !ok && !a.Value.Set {
			continue
		}
		at := attr{name: a.Name, value: v, display: code(displays, a.Display), ref: a}
		if a.X.Set && a.Layer.Set {
			at.text = attrText(a)
		}
		out = append(out, at)
	}
	return sortedBy(out, func(a attr) string { return a.name })
}

func newElement(w *world, e *eagle.Element) *object {
	if e == nil {
		return nil
	}
	x := placeOf(e.X, e.Y, e.Rot)
	lib := w.boardLibrary(e.Library, e.LibraryUrn)
	o := &object{typ: "UL_ELEMENT", ref: e}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "angle":
			return rval(angle(e.Rot.Angle)), true
		case "attribute":
			return strIndex("UL_ELEMENT.attribute", func(name string) string {
				v, _ := w.elementLookup(e)(strings.ToUpper(name))
				return v
			}), true
		case "column", "row":
			c, r := w.frameCell(nil, e.X, e.Y)
			if n == "column" {
				return sval(c), true
			}
			return sval(r), true
		case "locked":
			return bval(e.Locked), true
		case "mirror":
			return bval(e.Rot.Mirror), true
		case "name":
			return sval(e.Name), true
		case "footprint", "package":
			return objv(newFootprint(w, lib, findPackage(lib, e.Package), e, x), "UL_FOOTPRINT"), true
		case "package3d":
			urn := e.OverridePackage3dUrn
			if urn == "" {
				urn = e.Package3dUrn
			}
			return objv(newPackage3d(lib, findPackage3d(lib, urn)), "UL_PACKAGE3D"), true
		case "populate":
			_, pop := w.elementState(e)
			return bval(pop), true
		case "smashed":
			return smashedMember(e.Smashed, e.Attributes), true
		case "spin":
			return bval(e.Rot.Spin), true
		case "value":
			v, _ := w.elementState(e)
			return sval(v), true
		case "x":
			return cval(e.X), true
		case "y":
			return cval(e.Y), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "attributes":
			each(w.elementAttrs(e), newAttribute, f)
		case "texts":
			each(w.elementAttrs(e), func(a attr) *object {
				if a.text == nil || a.display == 0 {
					return nil
				}
				return newText(a.text, displayed(a), ident)
			}, f)
		default:
			return false
		}
		return true
	}
	return o
}

// smashedMember is the smashed flag of an element or instance; indexed by
// a parameter name it tells whether that text is detached.
func smashedMember(smashed bool, as []*eagle.Attribute) ulp.Value {
	// Eagle counts a positioned NAME or VALUE as smashed, with or without
	// smashed="yes".
	for _, a := range as {
		if a.X.Set && (strings.EqualFold(a.Name, "NAME") || strings.EqualFold(a.Name, "VALUE")) {
			smashed = true
		}
	}
	return indexed(ulp.Bool(smashed), "int[name]", func(k ulp.Value) (ulp.Value, error) {
		name := trimName(k.AsString())
		for _, a := range as {
			if strings.EqualFold(a.Name, name) && a.X.Set {
				return ulp.Bool(true), nil
			}
		}
		return ulp.Bool(false), nil
	})
}

// --- UL_SIGNAL, UL_CONTACTREF, UL_VIA -------------------------------------

func newSignal(w *world, s *eagle.Signal) *object {
	o := &object{typ: "UL_SIGNAL", ref: s}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "airwireshidden":
			return bval(s.Airwireshidden), true
		case "class":
			return ulp.Obj(newClass(w.d.Board.Classes, s.Class)), true
		case "name":
			return sval(s.Name), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "contactrefs":
			each(s.Items, func(it eagle.Elem) *object {
				if c, ok := it.(*eagle.Contactref); ok {
					return newContactref(w, c)
				}
				return nil
			}, f)
		case "vias":
			each(s.Items, func(it eagle.Elem) *object {
				if v, ok := it.(*eagle.Via); ok {
					return newVia(w, v)
				}
				return nil
			}, f)
		case "polygons", "wires":
			return plainLoop(w, n, s.Items, ident, f)
		default:
			return false
		}
		return true
	}
	o.sub = func() []any { return elems(s.Items) }
	return o
}

func newContactref(w *world, c *eagle.Contactref) *object {
	return &object{typ: "UL_CONTACTREF", ref: c, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "contact":
			e := w.element(c.Element)
			if e == nil {
				return invalid("UL_CONTACT"), true
			}
			pkg := findPackage(w.boardLibrary(e.Library, e.LibraryUrn), e.Package)
			return objv(newContact(w, findContact(pkg, c.Pad), e, placeOf(e.X, e.Y, e.Rot)), "UL_CONTACT"), true
		case "element":
			return objv(newElement(w, w.element(c.Element)), "UL_ELEMENT"), true
		case "route":
			return ival(boolInt(c.Route == "any")), true
		case "routetag":
			return sval(c.Routetag), true
		}
		return ulp.Value{}, false
	}}
}

var viaShapes = []string{"square", "round", "octagon"}

func viaSpan(extent string) (int, int) {
	a, b := 1, 16
	if i := strings.IndexByte(extent, '-'); i > 0 {
		a, b = atoi(extent[:i]), atoi(extent[i+1:])
	}
	if a > b {
		a, b = b, a
	}
	return a, b
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func newVia(w *world, v *eagle.Via) *object {
	r := w.boardRules()
	start, end := viaSpan(v.Extent)
	dia := func(l int) int64 {
		switch {
		case l == LayerVias:
			return int64(v.Diameter)
		case l >= LayerTop && l <= LayerBottom:
			inner := l != LayerTop && l != LayerBottom
			return mmC(r.ViaDiameter(v.Drill.MM(), v.Diameter.MM(), inner))
		case l == LayerTStop || l == LayerBStop:
			if !r.ViaHasStop(v.Drill.MM(), v.Alwaysstop) {
				return 0
			}
			d := r.ViaDiameter(v.Drill.MM(), v.Diameter.MM(), false)
			return mmC(d + 2*r.StopFrame(d))
		}
		return 0
	}
	shape := func(l int) int64 {
		switch {
		case l == LayerTop || l == LayerBottom || l == LayerVias || l == LayerTStop || l == LayerBStop:
			return int64(code(viaShapes, v.Shape))
		case l > LayerTop && l < LayerBottom:
			return 1
		}
		return 0
	}
	return &object{typ: "UL_VIA", ref: v, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "diameter":
			return layerIndex(int64(v.Diameter), dia), true
		case "drill":
			return cval(v.Drill), true
		case "drillsymbol":
			return ival(0), true
		case "end":
			return ival(end), true
		case "flags":
			return ival(boolInt(v.Alwaysstop)), true
		case "shape":
			return layerIndex(int64(code(viaShapes, v.Shape)), shape), true
		case "start":
			return ival(start), true
		case "x":
			return cval(v.X), true
		case "y":
			return cval(v.Y), true
		}
		return ulp.Value{}, false
	}}
}

// signalOf is the signal a contact of an element is connected to.
func (w *world) signalOf(element, pad string) string {
	if w.sigOf == nil {
		w.sigOf = map[string]string{}
		if b := w.d.Board; b != nil && b.Signals != nil {
			for _, s := range b.Signals.Signals {
				for _, it := range s.Items {
					if c, ok := it.(*eagle.Contactref); ok {
						w.sigOf[strings.ToUpper(c.Element)+"\x00"+c.Pad] = s.Name
					}
				}
			}
		}
	}
	return w.sigOf[strings.ToUpper(element)+"\x00"+pad]
}
