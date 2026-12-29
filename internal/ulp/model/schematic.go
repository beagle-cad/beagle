package model

import (
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/hier"
	"beagle/internal/scene"
	"beagle/internal/ulp"
)

// Schematic objects: UL_SCHEMATIC, UL_SHEET, UL_PART, UL_INSTANCE,
// UL_NET, UL_SEGMENT, UL_PINREF, UL_PORTREF, UL_LABEL, UL_JUNCTION,
// UL_BUS, UL_MODULE, UL_MODULEINST, UL_PORT and UL_VARIANT.

// partRef is a part as the objects see it: of the main schematic, of a
// module, or a virtual part of a module instance (allparts()).
type partRef struct {
	w      *world
	p      *eagle.Part
	module *eagle.Module // the part's module (module and virtual parts)
	// virtual parts: the module's real part and the instance path.
	real *eagle.Part
	path string
}

func (r *partRef) name() string { return r.p.Name }

// variant is the assembly variant the part is seen in: the drawing's for
// main parts, the default for module parts (a virtual part carries its
// module instance's variant already).
func (r *partRef) variant() string {
	if r.module != nil {
		return ""
	}
	return r.w.h.currentVariant()
}

func (r *partRef) tech() string { return r.p.State(r.variant()).Technology }

func (r *partRef) populate() bool { return r.p.State(r.variant()).Populate }

// value is the part's value: its own, or the device's name for devices
// without a user value.
func (r *partRef) value() string {
	st := r.p.State(r.variant())
	if st.Value.Set {
		return st.Value.V
	}
	ds, _ := r.device()
	if ds != nil && !ds.Uservalue {
		return scene.DefaultValue(ds, r.p.Device, st.Technology)
	}
	return ""
}

func (r *partRef) library() *eagle.Library { return r.w.boardLibrary(r.p.Library, r.p.LibraryUrn) }

func (r *partRef) device() (*eagle.Deviceset, *eagle.Device) {
	lib := r.library()
	if lib == nil || lib.Devicesets == nil {
		return nil, nil
	}
	for _, ds := range lib.Devicesets.Devicesets {
		if ds.Name != r.p.Deviceset {
			continue
		}
		if ds.Devices != nil {
			for _, d := range ds.Devices.Devices {
				if d.Name == r.p.Device {
					return ds, d
				}
			}
		}
		return ds, nil
	}
	return nil, nil
}

// attrs are the part's attributes: its technology's, overridden or
// extended by the part's own.
func (r *partRef) attrs() []attr {
	var out []attr
	idx := map[string]int{}
	_, d := r.device()
	if t := findTech(d, r.tech()); t != nil {
		for _, a := range t.Attributes {
			idx[strings.ToUpper(a.Name)] = len(out)
			out = append(out, attr{name: a.Name, value: a.Value.Or(""), def: a.Value.Or(""), constant: a.Constant.Or(false), ref: a})
		}
	}
	for _, a := range r.p.Attributes {
		if !a.Value.Set {
			continue
		}
		if i, ok := idx[strings.ToUpper(a.Name)]; ok {
			if !out[i].constant {
				out[i].value = a.Value.V
			}
			continue
		}
		out = append(out, attr{name: a.Name, value: a.Value.V, def: a.Value.V, ref: a})
	}
	return sortedBy(out, func(a attr) string { return a.name })
}

func (r *partRef) attribute(name string) string {
	for _, a := range r.attrs() {
		if strings.EqualFold(a.name, name) {
			return a.value
		}
	}
	return ""
}

func (w *world) part(name string) *eagle.Part {
	s := w.d.Schematic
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

func partsOf(ps *eagle.Parts) []*eagle.Part {
	if ps == nil {
		return nil
	}
	return sortedBy(ps.Parts, func(p *eagle.Part) string { return p.Name })
}

// instanceLookup resolves an instance's text placeholders.
func (w *world) instanceLookup(p *partRef, ds *eagle.Deviceset, g *eagle.Gate) func(string) (string, bool) {
	return func(key string) (string, bool) {
		if p == nil || g == nil {
			return "", false
		}
		switch key {
		case "NAME":
			return scene.InstanceName(p.name(), ds, g.Name), true
		case "VALUE":
			return p.value(), true
		case "PART":
			return p.name(), true
		case "GATE":
			return g.Name, true
		}
		for _, a := range p.attrs() {
			if strings.EqualFold(a.name, key) {
				return a.value, true
			}
		}
		return "", false
	}
}

// --- UL_SCHEMATIC ---------------------------------------------------------

func newSchematic(w *world) *object {
	if w == nil || w.d.Schematic == nil {
		return nil
	}
	s := w.d.Schematic
	o := &object{typ: "UL_SCHEMATIC", ref: s}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "description":
			return sval(descText(s.Description)), true
		case "grid":
			return ulp.Obj(newGrid(w.d)), true
		case "headline":
			return sval(headline(s.Description)), true
		case "name":
			return sval(w.path), true
		case "xreflabel":
			return sval(s.Xreflabel.Or("%F%N/%S.%C%R")), true
		case "xrefpart":
			return sval(s.Xrefpart.Or("/%S.%C%R")), true
		}
		return drawingMembers(w, n)
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "allnets":
			fl := w.flatten()
			netsLoop(w, nil, fl.File.Drawing.Schematic.Sheets, f)
		case "allparts":
			w.allParts(f)
		case "attributes":
			globalAttributes(s.Attributes, f)
		case "classes":
			classesLoop(s.Classes, f)
		case "errors":
			errorsLoop(w, f)
		case "layers":
			layersLoop(w, f)
		case "libraries":
			if s.Libraries != nil {
				ls := sortedBy(s.Libraries.Libraries, libName)
				each(ls, func(l *eagle.Library) *object { return newLibrary(w, l, false) }, f)
			}
		case "modules":
			if s.Modules != nil {
				ms := sortedBy(s.Modules.Modules, func(m *eagle.Module) string { return m.Name })
				each(ms, func(m *eagle.Module) *object { return newModule(w, m) }, f)
			}
		case "nets":
			netsLoop(w, nil, s.Sheets, f)
		case "parts":
			each(partsOf(s.Parts), func(p *eagle.Part) *object { return newPart(w, &partRef{w: w, p: p}, nil) }, f)
		case "sheets":
			sheetsLoop(w, nil, s.Sheets, f)
		case "variantdefs":
			variantdefsLoop(s.Variantdefs, f)
		default:
			return false
		}
		return true
	}
	return o
}

// flatInfo is the flattened hierarchy of a schematic.
type flatInfo struct{ *hier.Flat }

func (w *world) flatten() *flatInfo {
	if w.flat == nil {
		w.flat = &flatInfo{hier.Flatten(w.f)}
	}
	return w.flat
}

// allParts loops through the main parts and the virtual parts of module
// instances.
func (w *world) allParts(f func(ulp.Object) bool) {
	fl := w.flatten()
	fw := &world{h: w.h, f: fl.File, d: fl.File.Drawing, path: w.path, kind: w.kind}
	each(partsOf(fl.File.Drawing.Schematic.Parts), func(p *eagle.Part) *object {
		r := &partRef{w: fw, p: p}
		if in := fl.PartInst[p.Name]; in != nil && in.Module != nil {
			r.module = in.Module
			r.path = strings.TrimSuffix(in.Path, ":")
			if in.Offset > 0 && in.Moduleinst != nil {
				r.path = in.Moduleinst.Name
			}
			for _, mp := range partsOf(in.Module.Parts) {
				if mp.Name == fl.PartLocal[p.Name] {
					r.real = mp
				}
			}
		}
		return newPart(w, r, nil)
	}, f)
}

func sheetsLoop(w *world, m *eagle.Module, ss *eagle.Sheets, f func(ulp.Object) bool) {
	if ss == nil {
		return
	}
	for i, sh := range ss.Sheets {
		if !f(newSheet(w, m, sh, i+1)) {
			return
		}
	}
}

// netsLoop loops through the nets of some sheets, one object per name.
// sheet is the sheet context (nil: the schematic's).
func netsLoop(w *world, sheet *sheetRef, ss *eagle.Sheets, f func(ulp.Object) bool) {
	if ss == nil {
		return
	}
	byName := map[string][]*eagle.Net{}
	var names []string
	for _, sh := range ss.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			if byName[n.Name] == nil {
				names = append(names, n.Name)
			}
			byName[n.Name] = append(byName[n.Name], n)
		}
	}
	each(sortedBy(names, func(s string) string { return s }), func(n string) *object {
		return newNet(w, sheet, byName[n])
	}, f)
}

// --- UL_SHEET -------------------------------------------------------------

// sheetRef is a sheet context: the sheet, its number and its module.
type sheetRef struct {
	sh     *eagle.Sheet
	number int
	module *eagle.Module
}

func newSheet(w *world, m *eagle.Module, sh *eagle.Sheet, number int) *object {
	sr := &sheetRef{sh: sh, number: number, module: m}
	o := &object{typ: "UL_SHEET", ref: sh}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "area":
			return ulp.Obj(newArea(w.sheetArea(sr))), true
		case "description":
			return sval(descText(sh.Description)), true
		case "headline":
			return sval(headline(sh.Description)), true
		case "number":
			return ival(number), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "busses":
			if sh.Busses != nil {
				bs := sortedBy(sh.Busses.Buses, func(b *eagle.Bus) string { return b.Name })
				each(bs, func(b *eagle.Bus) *object { return newBus(w, sr, b) }, f)
			}
		case "instances":
			insts := w.sheetInstances(sr)
			each(insts, func(i instRef) *object { return newInstance(w, i) }, f)
		case "moduleinsts":
			if sh.Moduleinsts != nil {
				ms := sortedBy(sh.Moduleinsts.Moduleinsts, func(m *eagle.Moduleinst) string { return m.Name })
				each(ms, func(mi *eagle.Moduleinst) *object { return newModuleinst(w, sr, mi) }, f)
			}
		case "nets":
			netsLoop(w, sr, &eagle.Sheets{Sheets: []*eagle.Sheet{sh}}, f)
		case "parts":
			// Eagle keeps this member for old ULPs: the parts with
			// instances on this sheet.
			each(partsOf(w.partsOfSheet(sr)), func(p *eagle.Part) *object {
				if sh.Instances == nil {
					return nil
				}
				for _, i := range sh.Instances.Instances {
					if i.Part == p.Name {
						return newPart(w, &partRef{w: w, p: p, module: m}, sr)
					}
				}
				return nil
			}, f)
		default:
			return plainLoop(w, n, plainItems(sh.Plain), ident, f)
		}
		return true
	}
	o.sub = func() []any {
		out := elems(plainItems(sh.Plain))
		if sh.Instances != nil {
			for _, i := range sh.Instances.Instances {
				out = append(out, i)
			}
		}
		if sh.Nets != nil {
			for _, n := range sh.Nets.Nets {
				out = append(out, netItems(n)...)
			}
		}
		return out
	}
	return o
}

// instRef is an instance in its context: a placed one on a sheet, or a
// gate of a part that isn't placed (sheet 0).
type instRef struct {
	i     *eagle.Instance
	part  *partRef
	sheet *sheetRef // nil for gates not placed
}

func (w *world) partsOfSheet(sr *sheetRef) *eagle.Parts {
	if sr != nil && sr.module != nil {
		return sr.module.Parts
	}
	return w.d.Schematic.Parts
}

func (w *world) findPart(ps *eagle.Parts, name string) *eagle.Part {
	if ps == nil {
		return nil
	}
	for _, p := range ps.Parts {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// sheetInstances are a sheet's instances in name order.
func (w *world) sheetInstances(sr *sheetRef) []instRef {
	if sr.sh.Instances == nil {
		return nil
	}
	ps := w.partsOfSheet(sr)
	var out []instRef
	for _, i := range sr.sh.Instances.Instances {
		p := w.findPart(ps, i.Part)
		if p == nil {
			continue
		}
		out = append(out, instRef{i: i, part: &partRef{w: w, p: p, module: sr.module}, sheet: sr})
	}
	return sortedBy(out, func(r instRef) string { return r.name() })
}

func (r instRef) name() string {
	ds, _ := r.part.device()
	return scene.InstanceName(r.part.name(), ds, r.i.Gate)
}

// --- UL_PART --------------------------------------------------------------

// newPart makes a part; sr is the sheet it was reached from (nil: the
// schematic or module).
func newPart(w *world, r *partRef, sr *sheetRef) *object {
	o := &object{typ: "UL_PART", ref: r.p}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "attribute":
			return strIndex("UL_PART.attribute", r.attribute), true
		case "device":
			ds, d := r.device()
			if d == nil {
				return invalid("UL_DEVICE"), true
			}
			return ulp.Obj(newDevice(r.w, r.library(), ds, d, r)), true
		case "deviceset":
			ds, _ := r.device()
			return objv(newDeviceset(r.w, r.library(), ds), "UL_DEVICESET"), true
		case "module":
			return objv(newModule(w, r.module), "UL_MODULE"), true
		case "modulepart":
			if r.real == nil {
				return invalid("UL_PART"), true
			}
			return ulp.Obj(newPart(w, &partRef{w: w, p: r.real, module: r.module}, nil)), true
		case "modulepath":
			return sval(r.path), true
		case "name":
			return sval(r.name()), true
		case "package3d":
			urn := r.p.OverridePackage3dUrn
			if urn == "" {
				urn = r.p.Package3dUrn
			}
			return objv(newPackage3d(r.library(), findPackage3d(r.library(), urn)), "UL_PACKAGE3D"), true
		case "populate":
			return bval(r.populate()), true
		case "value":
			return sval(r.value()), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "attributes":
			each(r.attrs(), newAttribute, f)
		case "instances":
			if r.path != "" {
				return true // virtual parts have no instances
			}
			each(w.partInstances(r, sr), func(i instRef) *object { return newInstance(w, i) }, f)
		case "variants":
			each(r.p.Variants, func(v *eagle.Variant) *object {
				if v.Name == "" {
					return nil
				}
				return newVariant(w, v, r.p.Value.Or(""))
			}, f)
		default:
			return false
		}
		return true
	}
	return o
}

// partInstances are the instances of a part's gates: on the sheet sr, or
// on all sheets of its schematic or module, with the gates that aren't
// placed (sheet 0).
func (w *world) partInstances(r *partRef, sr *sheetRef) []instRef {
	ss := w.d.Schematic.Sheets
	if r.module != nil {
		ss = r.module.Sheets
	}
	placed := map[string]instRef{}
	if ss != nil {
		for i, sh := range ss.Sheets {
			if sh.Instances == nil || (sr != nil && sr.sh != sh) {
				continue
			}
			for _, in := range sh.Instances.Instances {
				if in.Part == r.p.Name {
					placed[in.Gate] = instRef{i: in, part: r, sheet: &sheetRef{sh: sh, number: i + 1, module: r.module}}
				}
			}
		}
	}
	ds, _ := r.device()
	var out []instRef
	for _, g := range gateList(ds) {
		if ir, ok := placed[g.Name]; ok {
			out = append(out, ir)
		} else if sr == nil {
			out = append(out, instRef{i: &eagle.Instance{Part: r.p.Name, Gate: g.Name}, part: r})
		}
	}
	return sortedBy(out, func(r instRef) string { return r.name() })
}

func newVariant(w *world, v *eagle.Variant, base string) *object {
	return &object{typ: "UL_VARIANT", ref: v, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "populate":
			return bval(v.Populate), true
		case "value":
			return sval(v.Value.Or(base)), true
		case "technology":
			return sval(v.Technology.Or("")), true
		case "variantdef":
			return objv(newVariantdef(w.h.variantdefs().Find(v.Name)), "UL_VARIANTDEF"), true
		}
		return ulp.Value{}, false
	}}
}

// --- UL_INSTANCE ----------------------------------------------------------

func newInstance(w *world, ir instRef) *object {
	i, r := ir.i, ir.part
	ds, d := r.device()
	var g *eagle.Gate
	for _, gg := range gateList(ds) {
		if gg.Name == i.Gate {
			g = gg
		}
	}
	lookup := w.instanceLookup(r, ds, g)
	attrs := func() []attr {
		var out []attr
		for _, a := range i.Attributes {
			v, _ := lookup(strings.ToUpper(a.Name))
			at := attr{name: a.Name, value: v, display: code(displays, a.Display), ref: a}
			if a.X.Set && a.Layer.Set {
				at.text = attrText(a)
			}
			out = append(out, at)
		}
		return sortedBy(out, func(a attr) string { return a.name })
	}
	o := &object{typ: "UL_INSTANCE", ref: i}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "angle":
			return rval(angle(i.Rot.Angle)), true
		case "column", "row":
			c, rw := "?", "?"
			if ir.sheet != nil {
				c, rw = w.frameCell(ir.sheet, i.X, i.Y)
			}
			if n == "column" {
				return sval(c), true
			}
			return sval(rw), true
		case "gate":
			return objv(newGateAt(w, r.library(), ds, g, d, r, i), "UL_GATE"), true
		case "mirror":
			return bval(i.Rot.Mirror), true
		case "name":
			return sval(ir.name()), true
		case "part":
			return ulp.Obj(newPart(w, r, nil)), true
		case "sheet":
			if ir.sheet == nil || ir.sheet.module != nil && r.module == nil {
				return ival(0), true
			}
			return ival(ir.sheet.number), true
		case "smashed":
			return smashedMember(i.Smashed, i.Attributes), true
		case "value":
			return sval(r.value()), true
		case "x":
			return cval(i.X), true
		case "y":
			return cval(i.Y), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "attributes":
			each(attrs(), newAttribute, f)
		case "texts":
			each(attrs(), func(a attr) *object {
				if a.text == nil || a.display == 0 {
					return nil
				}
				return newText(a.text, displayed(a), ident)
			}, f)
		case "xrefs":
		default:
			return false
		}
		return true
	}
	return o
}

// --- UL_NET, UL_SEGMENT, UL_PINREF, UL_PORTREF ----------------------------

// newNet makes a net from its pieces on the sheets; sr is the sheet
// context (segments are only there).
func newNet(w *world, sr *sheetRef, nets []*eagle.Net) *object {
	n0 := nets[0]
	o := &object{typ: "UL_NET", ref: n0}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "class":
			return ulp.Obj(newClass(w.d.Schematic.Classes, n0.Class)), true
		case "column", "row":
			c, r := w.netCells(sr, n0)
			if n == "column" {
				return sval(c), true
			}
			return sval(r), true
		case "name":
			return sval(n0.Name), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "segments":
			if sr != nil {
				each(n0.Segments, func(s *eagle.Segment) *object { return newSegment(w, sr, n0.Name, s, true) }, f)
			}
		case "pinrefs", "portrefs":
			for _, net := range nets {
				for _, s := range net.Segments {
					stop := false
					each(s.Items, func(it eagle.Elem) *object {
						if stop {
							return nil
						}
						return w.refObject(sr, n, it)
					}, func(o ulp.Object) bool {
						stop = !f(o)
						return !stop
					})
					if stop {
						return true
					}
				}
			}
		default:
			return false
		}
		return true
	}
	o.sub = func() []any {
		var out []any
		for _, net := range nets {
			out = append(out, netItems(net)...)
		}
		return out
	}
	return o
}

func netItems(n *eagle.Net) []any {
	var out []any
	for _, s := range n.Segments {
		out = append(out, elems(s.Items)...)
	}
	return out
}

// refObject makes the pinref or portref object of a segment item.
func (w *world) refObject(sr *sheetRef, loop string, it eagle.Elem) *object {
	switch o := it.(type) {
	case *eagle.Pinref:
		if loop == "pinrefs" {
			return newPinref(w, sr, o)
		}
	case *eagle.Portref:
		if loop == "portrefs" {
			return newPortref(w, sr, o)
		}
	}
	return nil
}

func newSegment(w *world, sr *sheetRef, name string, s *eagle.Segment, net bool) *object {
	o := &object{typ: "UL_SEGMENT", ref: s}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		var mk func(eagle.Elem) *object
		switch n {
		case "junctions":
			mk = func(it eagle.Elem) *object {
				if j, ok := it.(*eagle.Junction); ok && net {
					return newJunction(j)
				}
				return nil
			}
		case "labels":
			mk = func(it eagle.Elem) *object {
				if l, ok := it.(*eagle.Label); ok {
					return newLabel(l, name, net)
				}
				return nil
			}
		case "texts":
			mk = func(it eagle.Elem) *object {
				if l, ok := it.(*eagle.Label); ok {
					return newText(labelText(l), name, ident)
				}
				return nil
			}
		case "pinrefs", "portrefs":
			mk = func(it eagle.Elem) *object {
				if !net && n == "pinrefs" {
					return nil
				}
				return w.refObject(sr, n, it)
			}
		case "wires":
			return plainLoop(w, n, s.Items, ident, f)
		default:
			return false
		}
		each(s.Items, mk, f)
		return true
	}
	o.sub = func() []any { return elems(s.Items) }
	return o
}

func newPinref(w *world, sr *sheetRef, pr *eagle.Pinref) *object {
	ps := w.partsOfSheet(sr)
	p := w.findPart(ps, pr.Part)
	if p == nil {
		return nil
	}
	var mod *eagle.Module
	if sr != nil {
		mod = sr.module
	}
	r := &partRef{w: w, p: p, module: mod}
	inst := func() *instRef {
		for _, ir := range w.partInstances(r, sr) {
			if ir.i.Gate == pr.Gate {
				return &ir
			}
		}
		return nil
	}
	return &object{typ: "UL_PINREF", ref: pr, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "instance":
			if ir := inst(); ir != nil {
				return ulp.Obj(newInstance(w, *ir)), true
			}
			return invalid("UL_INSTANCE"), true
		case "part":
			return ulp.Obj(newPart(w, r, nil)), true
		case "pin":
			return w.pinOf(r, pr, inst()), true
		}
		return ulp.Value{}, false
	}}
}

// pinOf is the pin a pinref refers to, placed as its instance is.
func (w *world) pinOf(r *partRef, pr *eagle.Pinref, ir *instRef) ulp.Value {
	ds, d := r.device()
	lib := r.library()
	for _, g := range gateList(ds) {
		if g.Name != pr.Gate {
			continue
		}
		sym := findSymbol(lib, g.Symbol)
		if sym == nil {
			break
		}
		c := &symCtx{ds: ds, dev: d, gate: g, part: r, x: translate(g.X, g.Y)}
		if ir != nil && ir.sheet != nil {
			c.inst, c.x = ir.i, placeOf(ir.i.X, ir.i.Y, ir.i.Rot)
		}
		for _, it := range sym.Items {
			if p, ok := it.(*eagle.Pin); ok && p.Name == pr.Pin {
				return ulp.Obj(newPin(w, lib, p, c, c.x))
			}
		}
	}
	return invalid("UL_PIN")
}

func newPortref(w *world, sr *sheetRef, pr *eagle.Portref) *object {
	var mi *eagle.Moduleinst
	if sr != nil && sr.sh.Moduleinsts != nil {
		for _, m := range sr.sh.Moduleinsts.Moduleinsts {
			if strings.EqualFold(m.Name, pr.Moduleinst) {
				mi = m
			}
		}
	}
	return &object{typ: "UL_PORTREF", ref: pr, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "moduleinst":
			if mi == nil {
				return invalid("UL_MODULEINST"), true
			}
			return ulp.Obj(newModuleinst(w, sr, mi)), true
		case "port":
			if mi == nil {
				return invalid("UL_PORT"), true
			}
			m := w.findModule(mi.Module)
			if m == nil {
				return invalid("UL_PORT"), true
			}
			return objv(newPort(w, m, hier.FindPort(m, pr.Port), mi, sr), "UL_PORT"), true
		}
		return ulp.Value{}, false
	}}
}

// netOfPin is the net a pin of a part's gate is connected to.
func (w *world) netOfPin(part, gate, pin string) string {
	if w.pinNet == nil {
		w.pinNet = map[string]string{}
		add := func(ss *eagle.Sheets) {
			if ss == nil {
				return
			}
			for _, sh := range ss.Sheets {
				if sh.Nets == nil {
					continue
				}
				for _, n := range sh.Nets.Nets {
					for _, it := range netItems(n) {
						if p, ok := it.(*eagle.Pinref); ok {
							w.pinNet[p.Part+"\x00"+p.Gate+"\x00"+p.Pin] = n.Name
						}
					}
				}
			}
		}
		if s := w.d.Schematic; s != nil {
			add(s.Sheets)
			if s.Modules != nil {
				for _, m := range s.Modules.Modules {
					add(m.Sheets)
				}
			}
		}
	}
	return w.pinNet[part+"\x00"+gate+"\x00"+pin]
}

// --- UL_LABEL, UL_JUNCTION, UL_BUS ----------------------------------------

func labelText(l *eagle.Label) *eagle.Text {
	t := eagle.NewText()
	t.X, t.Y, t.Size, t.Layer = l.X, l.Y, l.Size, l.Layer
	t.Font, t.Ratio, t.Rot, t.Align = l.Font, l.Ratio, l.Rot, l.Align
	return t
}

func newLabel(l *eagle.Label, name string, net bool) *object {
	return &object{typ: "UL_LABEL", ref: l, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "angle":
			return rval(angle(l.Rot.Angle)), true
		case "layer":
			return ival(l.Layer), true
		case "mirror":
			return bval(l.Rot.Mirror), true
		case "spin":
			return bval(l.Rot.Spin), true
		case "text":
			return ulp.Obj(newText(labelText(l), name, ident)), true
		case "x":
			return cval(l.X), true
		case "y":
			return cval(l.Y), true
		case "xref":
			return bval(net && l.Xref), true
		}
		return ulp.Value{}, false
	}, loop: emptyLoops("wires")}
}

func newJunction(j *eagle.Junction) *object {
	return &object{typ: "UL_JUNCTION", ref: j, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "diameter":
			return cval(eagle.FromMM(scene.JunctionDiameter)), true
		case "x":
			return cval(j.X), true
		case "y":
			return cval(j.Y), true
		}
		return ulp.Value{}, false
	}}
}

func newBus(w *world, sr *sheetRef, b *eagle.Bus) *object {
	return &object{typ: "UL_BUS", ref: b, mem: func(n string) (ulp.Value, bool) {
		if n == "name" {
			return sval(b.Name), true
		}
		return ulp.Value{}, false
	}, loop: func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		if n != "segments" {
			return false
		}
		each(b.Segments, func(s *eagle.Segment) *object { return newSegment(w, sr, b.Name, s, false) }, f)
		return true
	}}
}

// --- UL_MODULE, UL_MODULEINST, UL_PORT ------------------------------------

func newModule(w *world, m *eagle.Module) *object {
	if m == nil {
		return nil
	}
	o := &object{typ: "UL_MODULE", ref: m}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "dx":
			return cval(m.Dx), true
		case "dy":
			return cval(m.Dy), true
		case "description":
			return sval(descText(m.Description)), true
		case "headline":
			return sval(headline(m.Description)), true
		case "name":
			return sval(m.Name), true
		case "prefix":
			return sval(m.Prefix), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "parts":
			each(partsOf(m.Parts), func(p *eagle.Part) *object {
				return newPart(w, &partRef{w: w, p: p, module: m}, nil)
			}, f)
		case "ports":
			if m.Ports != nil {
				ps := sortedBy(m.Ports.Ports, func(p *eagle.Port) string { return p.Name })
				each(ps, func(p *eagle.Port) *object { return newPort(w, m, p, nil, nil) }, f)
			}
		case "sheets":
			sheetsLoop(w, m, m.Sheets, f)
		case "variantdefs":
			variantdefsLoop(m.Variantdefs, f)
		default:
			return false
		}
		return true
	}
	return o
}

func newModuleinst(w *world, sr *sheetRef, mi *eagle.Moduleinst) *object {
	o := &object{typ: "UL_MODULEINST", ref: mi}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "angle":
			return rval(angle(mi.Rot.Angle)), true
		case "column", "row":
			c, r := w.frameCell(sr, mi.X, mi.Y)
			if n == "column" {
				return sval(c), true
			}
			return sval(r), true
		case "mirror":
			return bval(mi.Rot.Mirror), true
		case "module":
			return objv(newModule(w, w.findModule(mi.Module)), "UL_MODULE"), true
		case "modulevariant":
			return sval(mi.Modulevariant), true
		case "name":
			return sval(mi.Name), true
		case "offset":
			return ival(mi.Offset), true
		case "sheet":
			if sr == nil {
				return ival(0), true
			}
			return ival(sr.number), true
		case "smashed":
			return smashedMember(mi.Smashed, mi.Attributes), true
		case "x":
			return cval(mi.X), true
		case "y":
			return cval(mi.Y), true
		}
		return ulp.Value{}, false
	}
	o.loop = emptyLoops("texts", "wires")
	return o
}

var portSides = map[string]int{"bottom": 1, "right": 2, "top": 4, "left": 8}

// newPort makes a module's port; in a module instance's context (mi) its
// point is placed as the instance is, and bus and net name what it
// connects to outside.
func newPort(w *world, m *eagle.Module, p *eagle.Port, mi *eagle.Moduleinst, sr *sheetRef) *object {
	if p == nil {
		return nil
	}
	o := &object{typ: "UL_PORT", ref: p}
	outer := func(bus bool) string {
		if mi == nil || sr == nil {
			return ""
		}
		var names []string
		if bus && sr.sh.Busses != nil {
			for _, b := range sr.sh.Busses.Buses {
				if segmentsHavePort(b.Segments, mi.Name, p.Name) {
					names = append(names, b.Name)
				}
			}
		}
		if !bus && sr.sh.Nets != nil {
			for _, n := range sr.sh.Nets.Nets {
				if segmentsHavePort(n.Segments, mi.Name, p.Name) {
					names = append(names, n.Name)
				}
			}
		}
		if len(names) == 0 {
			return ""
		}
		return names[0]
	}
	o.mem = func(n string) (ulp.Value, bool) {
		pt := scene.ModulePortPoint(m, p)
		x := translate(0, 0)
		if mi != nil {
			x = placeOf(mi.X, mi.Y, mi.Rot)
		}
		px, py := x.pt(eagle.FromMM(pt.X), eagle.FromMM(pt.Y))
		switch n {
		case "border":
			return ival(portSides[strings.ToLower(p.Side)]), true
		case "bus":
			return sval(outer(true)), true
		case "direction":
			return ival(code(pinDirections, p.Direction)), true
		case "name":
			return sval(p.Name), true
		case "net":
			return sval(outer(false)), true
		case "x":
			return cval(px), true
		case "y":
			return cval(py), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "nets":
			if mi != nil && sr != nil && sr.sh.Nets != nil {
				each(sr.sh.Nets.Nets, func(net *eagle.Net) *object {
					if !segmentsHavePort(net.Segments, mi.Name, p.Name) {
						return nil
					}
					return newNet(w, sr, []*eagle.Net{net})
				}, f)
			}
		case "texts", "wires":
		default:
			return false
		}
		return true
	}
	return o
}

func segmentsHavePort(segs []*eagle.Segment, mi, port string) bool {
	for _, s := range segs {
		for _, it := range s.Items {
			if pr, ok := it.(*eagle.Portref); ok && strings.EqualFold(pr.Moduleinst, mi) && strings.EqualFold(pr.Port, port) {
				return true
			}
		}
	}
	return false
}
