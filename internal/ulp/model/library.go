package model

import (
	"math"
	"sort"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/rules"
	"beagle/internal/scene"
	"beagle/internal/ulp"
)

// Library objects: UL_LIBRARY, UL_DEVICESET, UL_DEVICE, UL_GATE,
// UL_FOOTPRINT, UL_PACKAGE3D, UL_SYMBOL, UL_CONTACT, UL_PAD, UL_SMD and
// UL_PIN.

func libName(lib *eagle.Library) string {
	if lib == nil {
		return ""
	}
	return lib.Name.V
}

// newLibrary makes a library; drawing is true for the library being
// edited (its name is the file name, and it has a description).
func newLibrary(w *world, lib *eagle.Library, drawing bool) *object {
	o := &object{typ: "UL_LIBRARY", ref: lib}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "editable":
			return bval(lib.Urn == "" || drawing), true
		case "description":
			if !drawing {
				return sval(""), true
			}
			return sval(descText(lib.Description)), true
		case "headline":
			if !drawing {
				return sval(""), true
			}
			return sval(headline(lib.Description)), true
		case "grid":
			return ulp.Obj(newGrid(w.d)), true
		case "id":
			return sval(lib.Urn), true
		case "name":
			if drawing {
				return sval(w.path), true
			}
			return sval(libName(lib)), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "devices":
			stop := false
			for _, ds := range librarySets(lib) {
				for _, d := range deviceList(ds) {
					if stop = !f(newDevice(w, lib, ds, d, nil)); stop {
						return true
					}
				}
			}
		case "devicesets":
			each(librarySets(lib), func(ds *eagle.Deviceset) *object { return newDeviceset(w, lib, ds) }, f)
		case "layers":
			layersLoop(w, f)
		case "footprints", "packages":
			if lib.Packages != nil {
				ps := sortedBy(lib.Packages.Packages, func(p *eagle.Package) string { return p.Name })
				each(ps, func(p *eagle.Package) *object { return newFootprint(w, lib, p, nil, ident) }, f)
			}
		case "packages3d":
			if lib.Packages3d != nil {
				ps := sortedBy(lib.Packages3d.Package3ds, func(p *eagle.Package3d) string { return p.Name })
				each(ps, func(p *eagle.Package3d) *object { return newPackage3d(lib, p) }, f)
			}
		case "symbols":
			if lib.Symbols != nil {
				ss := sortedBy(lib.Symbols.Symbols, func(s *eagle.Symbol) string { return s.Name })
				each(ss, func(s *eagle.Symbol) *object { return newSymbol(w, lib, s, nil) }, f)
			}
		default:
			return false
		}
		return true
	}
	return o
}

func librarySets(lib *eagle.Library) []*eagle.Deviceset {
	if lib == nil || lib.Devicesets == nil {
		return nil
	}
	return sortedBy(lib.Devicesets.Devicesets, func(d *eagle.Deviceset) string { return d.Name })
}

func deviceList(ds *eagle.Deviceset) []*eagle.Device {
	if ds.Devices == nil {
		return nil
	}
	return sortedBy(ds.Devices.Devices, func(d *eagle.Device) string { return d.Name })
}

func gateList(ds *eagle.Deviceset) []*eagle.Gate {
	if ds == nil || ds.Gates == nil {
		return nil
	}
	return sortedBy(ds.Gates.Gates, func(g *eagle.Gate) string { return g.Name })
}

// libMembers are the members devicesets, footprints, symbols and 3D
// packages share.
func libMembers(n string, lib *eagle.Library, d *eagle.Description, urn string, version eagle.Opt[int],
	modified, libModified bool) (ulp.Value, bool) {
	switch n {
	case "description":
		return sval(descText(d)), true
	case "headline":
		return sval(headline(d)), true
	case "library":
		return sval(libName(lib)), true
	case "libraryurn":
		if lib == nil {
			return sval(""), true
		}
		return sval(lib.Urn), true
	case "libraryversion":
		return ival(libVersion(version)), true
	case "locallymodified":
		return bval(modified), true
	case "librarylocallymodified":
		return bval(libModified), true
	case "urn":
		return sval(urn), true
	}
	return ulp.Value{}, false
}

// --- UL_DEVICESET and UL_DEVICE -------------------------------------------

func newDeviceset(w *world, lib *eagle.Library, ds *eagle.Deviceset) *object {
	if ds == nil {
		return nil
	}
	o := &object{typ: "UL_DEVICESET", ref: ds}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "activedevice":
			return invalid("UL_DEVICE"), true
		case "area":
			return ulp.Obj(newArea(devicesetArea(w, lib, ds))), true
		case "name":
			return sval(ds.Name), true
		case "prefix":
			return sval(ds.Prefix), true
		case "value":
			return sval(onOff(ds.Uservalue)), true
		}
		return libMembers(n, lib, ds.Description, ds.Urn, ds.LibraryVersion, ds.LocallyModified, ds.LibraryLocallyModified)
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "devices":
			each(deviceList(ds), func(d *eagle.Device) *object { return newDevice(w, lib, ds, d, nil) }, f)
		case "gates":
			each(gateList(ds), func(g *eagle.Gate) *object { return newGate(w, lib, ds, g, nil, nil) }, f)
		default:
			return false
		}
		return true
	}
	return o
}

func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

// emptyName is how Eagle shows the empty name of a device or technology
// in a library: two quotes.
func emptyName(s string) string {
	if s == "" {
		return "''"
	}
	return s
}

func techNames(d *eagle.Device) []string {
	if d.Technologies == nil {
		return nil
	}
	var out []string
	for _, t := range d.Technologies.Technologies {
		out = append(out, t.Name)
	}
	// Eagle lists them in alpha-numerical order (E2A before E20).
	sort.SliceStable(out, func(i, j int) bool { return natLess(out[i], out[j]) })
	return out
}

func findTech(d *eagle.Device, name string) *eagle.Technology {
	if d == nil || d.Technologies == nil {
		return nil
	}
	for _, t := range d.Technologies.Technologies {
		if strings.EqualFold(t.Name, name) {
			return t
		}
	}
	return nil
}

func findPackage(lib *eagle.Library, name string) *eagle.Package {
	if lib == nil || lib.Packages == nil {
		return nil
	}
	for _, p := range lib.Packages.Packages {
		if p.Name == name {
			return p
		}
	}
	return nil
}

func findSymbol(lib *eagle.Library, name string) *eagle.Symbol {
	if lib == nil || lib.Symbols == nil {
		return nil
	}
	for _, s := range lib.Symbols.Symbols {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// newDevice makes a device; p is the part it was reached from (nil in a
// library), which fixes its technology.
func newDevice(w *world, lib *eagle.Library, ds *eagle.Deviceset, d *eagle.Device, p *partRef) *object {
	if d == nil {
		return nil
	}
	o := &object{typ: "UL_DEVICE", ref: d}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "activetechnology":
			if p != nil {
				return sval(p.tech()), true
			}
			return sval(""), true
		case "area":
			return ulp.Obj(newArea(devicesetArea(w, lib, ds))), true
		case "name":
			if p != nil {
				return sval(scene.DefaultValue(ds, d.Name, p.tech())), true
			}
			return sval(emptyName(d.Name)), true
		case "footprint", "package":
			if !d.Package.Set {
				return invalid("UL_FOOTPRINT"), true
			}
			return objv(newFootprint(w, lib, findPackage(lib, d.Package.V), nil, ident), "UL_FOOTPRINT"), true
		case "prefix":
			return sval(ds.Prefix), true
		case "technologies":
			if p != nil {
				return sval(p.tech()), true
			}
			ts := techNames(d)
			for i := range ts {
				ts[i] = emptyName(ts[i])
			}
			return sval(strings.Join(ts, " ")), true
		case "value":
			return sval(onOff(ds.Uservalue)), true
		}
		return libMembers(n, lib, ds.Description, ds.Urn, ds.LibraryVersion, ds.LocallyModified, ds.LibraryLocallyModified)
	}
	o.loop = func(n string, args []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "attributes":
			tech := ""
			switch {
			case len(args) > 0:
				tech = args[0].AsString()
			case p != nil:
				tech = p.tech()
			default:
				if ts := techNames(d); len(ts) > 0 {
					tech = ts[0]
				}
			}
			if t := findTech(d, tech); t != nil {
				as := sortedBy(t.Attributes, func(a *eagle.Attribute) string { return a.Name })
				each(as, func(a *eagle.Attribute) *object {
					return newAttribute(attr{name: a.Name, value: a.Value.Or(""), def: a.Value.Or(""),
						constant: a.Constant.Or(false), display: code(displays, a.Display), ref: a})
				}, f)
			}
		case "gates":
			each(gateList(ds), func(g *eagle.Gate) *object { return newGate(w, lib, ds, g, d, p) }, f)
		case "packages3d":
			each(device3d(lib, d), func(p3 *eagle.Package3d) *object { return newPackage3d(lib, p3) }, f)
		default:
			return false
		}
		return true
	}
	return o
}

// device3d are the 3D packages assigned to a device.
func device3d(lib *eagle.Library, d *eagle.Device) []*eagle.Package3d {
	if d.Package3dinstances == nil {
		return nil
	}
	var out []*eagle.Package3d
	for _, pi := range d.Package3dinstances.Package3dinstances {
		if p := findPackage3d(lib, pi.Package3dUrn); p != nil {
			out = append(out, p)
		}
	}
	return sortedBy(out, func(p *eagle.Package3d) string { return p.Name })
}

func findPackage3d(lib *eagle.Library, urn string) *eagle.Package3d {
	if lib == nil || lib.Packages3d == nil || urn == "" {
		return nil
	}
	for _, p := range lib.Packages3d.Package3ds {
		if p.Urn == urn {
			return p
		}
	}
	return nil
}

func newPackage3d(lib *eagle.Library, p *eagle.Package3d) *object {
	if p == nil {
		return nil
	}
	return &object{typ: "UL_PACKAGE3D", ref: p, mem: func(n string) (ulp.Value, bool) {
		if n == "name" {
			return sval(p.Name), true
		}
		return libMembers(n, lib, p.Description, p.Urn, p.LibraryVersion, false, p.LibraryLocallyModified)
	}}
}

// --- UL_GATE --------------------------------------------------------------

var addlevels = []string{"must", "can", "next", "request", "always"}

// newGate makes a gate of a deviceset, of a device d (whose connects give
// the pins their contacts) and of a part p (nil in a library).
func newGate(w *world, lib *eagle.Library, ds *eagle.Deviceset, g *eagle.Gate, d *eagle.Device, p *partRef) *object {
	return newGateAt(w, lib, ds, g, d, p, nil)
}

// newGateAt is newGate for an instance: its symbol is placed as the
// instance is.
func newGateAt(w *world, lib *eagle.Library, ds *eagle.Deviceset, g *eagle.Gate, d *eagle.Device, p *partRef,
	inst *eagle.Instance) *object {
	if g == nil {
		return nil
	}
	return &object{typ: "UL_GATE", ref: g, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "addlevel":
			return ival(code(addlevels, g.Addlevel)), true
		case "name":
			return sval(g.Name), true
		case "swaplevel":
			return ival(g.Swaplevel), true
		case "symbol":
			c := &symCtx{dev: d, gate: g, ds: ds, part: p, inst: inst, x: translate(g.X, g.Y)}
			if inst != nil {
				c.x = placeOf(inst.X, inst.Y, inst.Rot)
			}
			return objv(newSymbol(w, lib, findSymbol(lib, g.Symbol), c), "UL_SYMBOL"), true
		case "x":
			return cval(g.X), true
		case "y":
			return cval(g.Y), true
		}
		return ulp.Value{}, false
	}}
}

// --- UL_FOOTPRINT ---------------------------------------------------------

// newFootprint makes a package, placed by el (nil in a library) with x.
func newFootprint(w *world, lib *eagle.Library, p *eagle.Package, el *eagle.Element, x xf) *object {
	if p == nil {
		return nil
	}
	o := &object{typ: "UL_FOOTPRINT", ref: p}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "area":
			return ulp.Obj(newArea(itemsArea(w, p.Items, x))), true
		case "name":
			return sval(p.Name), true
		}
		return libMembers(n, lib, p.Description, p.Urn, p.LibraryVersion, p.LocallyModified, p.LibraryLocallyModified)
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		if n == "contacts" {
			each(contactsOf(p), func(it eagle.Elem) *object { return newContact(w, it, el, x) }, f)
			return true
		}
		if n == "texts" {
			each(p.Items, func(it eagle.Elem) *object {
				t, ok := it.(*eagle.Text)
				if !ok {
					return nil
				}
				if el == nil {
					return newText(t, t.Text, x)
				}
				if el.Smashed && strings.HasPrefix(t.Text, ">") {
					return nil
				}
				return newText(t, scene.Substitute(t.Text, w.elementLookup(el)), x)
			}, f)
			return true
		}
		return plainLoop(w, n, p.Items, x, f)
	}
	o.sub = func() []any { return elems(p.Items) }
	return o
}

func elems(items []eagle.Elem) []any {
	out := make([]any, len(items))
	for i, it := range items {
		out[i] = it
	}
	return out
}

// plainLoop runs the loop members drawings, packages and symbols share
// over their items: circles, dimensions, frames, holes, polygons,
// rectangles, texts and wires.
func plainLoop(w *world, n string, items []eagle.Elem, x xf, f func(ulp.Object) bool) bool {
	var mk func(eagle.Elem) *object
	switch n {
	case "circles":
		mk = func(it eagle.Elem) *object {
			if c, ok := it.(*eagle.Circle); ok {
				return newCircle(c, x)
			}
			return nil
		}
	case "dimensions":
		mk = func(it eagle.Elem) *object {
			if d, ok := it.(*eagle.Dimension); ok {
				return newDimension(d, x)
			}
			return nil
		}
	case "frames":
		mk = func(it eagle.Elem) *object {
			if fr, ok := it.(*eagle.Frame); ok {
				return newFrame(fr, x)
			}
			return nil
		}
	case "holes":
		mk = func(it eagle.Elem) *object {
			if h, ok := it.(*eagle.Hole); ok {
				return newHole(w, h, x)
			}
			return nil
		}
	case "polygons":
		mk = func(it eagle.Elem) *object {
			if p, ok := it.(*eagle.Polygon); ok {
				return newPolygon(w, p, x)
			}
			return nil
		}
	case "rectangles":
		mk = func(it eagle.Elem) *object {
			if r, ok := it.(*eagle.Rectangle); ok {
				return newRectangle(r, x)
			}
			return nil
		}
	case "texts":
		mk = func(it eagle.Elem) *object {
			if t, ok := it.(*eagle.Text); ok {
				return newText(t, t.Text, x)
			}
			return nil
		}
	case "wires":
		mk = func(it eagle.Elem) *object {
			if wi, ok := it.(*eagle.Wire); ok {
				return newWire(w, wi, x)
			}
			return nil
		}
	default:
		return false
	}
	each(items, mk, f)
	return true
}

// contactsOf are a package's pads and SMDs in name order.
func contactsOf(p *eagle.Package) []eagle.Elem {
	var out []eagle.Elem
	for _, it := range p.Items {
		switch it.(type) {
		case *eagle.Pad, *eagle.Smd:
			out = append(out, it)
		}
	}
	return sortedBy(out, contactName)
}

func contactName(it eagle.Elem) string {
	switch c := it.(type) {
	case *eagle.Pad:
		return c.Name
	case *eagle.Smd:
		return c.Name
	}
	return ""
}

func findContact(p *eagle.Package, name string) eagle.Elem {
	if p == nil {
		return nil
	}
	for _, it := range p.Items {
		if contactName(it) == name {
			return it
		}
	}
	return nil
}

// --- UL_CONTACT, UL_PAD, UL_SMD -------------------------------------------

func newContact(w *world, it eagle.Elem, el *eagle.Element, x xf) *object {
	if it == nil {
		return nil
	}
	name := contactName(it)
	signal := func() string {
		if el == nil {
			return ""
		}
		return w.signalOf(el.Name, name)
	}
	o := &object{typ: "UL_CONTACT", ref: it}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "name":
			return sval(name), true
		case "signal":
			return sval(signal()), true
		case "pad":
			if p, ok := it.(*eagle.Pad); ok {
				return ulp.Obj(newPad(w, p, x, signal)), true
			}
			return invalid("UL_PAD"), true
		case "smd":
			if s, ok := it.(*eagle.Smd); ok {
				return ulp.Obj(newSmd(w, s, x, signal)), true
			}
			return invalid("UL_SMD"), true
		case "x", "y":
			var cx, cy eagle.Coord
			switch c := it.(type) {
			case *eagle.Pad:
				cx, cy = x.pt(c.X, c.Y)
			case *eagle.Smd:
				cx, cy = x.pt(c.X, c.Y)
			}
			if n == "x" {
				return cval(cx), true
			}
			return cval(cy), true
		}
		return ulp.Value{}, false
	}
	o.loop = emptyLoops("polygons", "wires")
	return o
}

var padShapes = []string{"square", "round", "octagon", "long", "offset"}

// Pad and SMD flags.
const (
	flagStop     = 1
	flagCream    = 2
	flagThermals = 4
	flagFirst    = 8
)

func layerKind(l int) (rules.LayerKind, bool) {
	switch {
	case l == LayerTop || l == LayerTStop:
		return rules.Top, true
	case l == LayerBottom || l == LayerBStop:
		return rules.Bottom, true
	case l > LayerTop && l < LayerBottom:
		return rules.Inner, true
	}
	return 0, false
}

func mmC(v float64) int64 { return int64(eagle.FromMM(v)) }

func newPad(w *world, p *eagle.Pad, x xf, signal func() string) *object {
	r := w.boardRules()
	dia := func(l int) int64 {
		if l == LayerPads {
			return int64(p.Diameter)
		}
		k, ok := layerKind(l)
		if !ok {
			return 0
		}
		d := r.PadDiameter(p.Drill.MM(), p.Diameter.MM(), k)
		if w.kind == "library" && p.Diameter > 0 {
			// In a library Eagle gives the pad's own diameter, not the
			// design rules' minimum.
			d = p.Diameter.MM()
		}
		if l == LayerTStop || l == LayerBStop {
			if !p.Stop {
				return 0
			}
			d += 2 * r.StopFrame(d)
		}
		return mmC(d)
	}
	shape := func(l int) int64 {
		if l == LayerPads {
			return int64(code(padShapes, p.Shape))
		}
		k, ok := layerKind(l)
		if !ok {
			return 0
		}
		return int64(code(padShapes, r.PadShape(p.Shape, p.First, k)))
	}
	return &object{typ: "UL_PAD", ref: p, mem: func(n string) (ulp.Value, bool) {
		px, py := x.pt(p.X, p.Y)
		switch n {
		case "angle":
			return rval(angle(x.contactAngle(p.Rot))), true
		case "diameter":
			return layerIndex(int64(p.Diameter), dia), true
		case "drill":
			return cval(p.Drill), true
		case "drillsymbol":
			return ival(0), true
		case "elongation":
			if p.Shape == "long" || p.Shape == "offset" {
				return ival(int(math.Round(r.Elongation(p.Shape) * 100))), true
			}
			return ival(0), true
		case "flags":
			f := 0
			if p.Stop {
				f |= flagStop
			}
			if p.Thermals {
				f |= flagThermals
			}
			if p.First {
				f |= flagFirst
			}
			return ival(f), true
		case "name":
			return sval(p.Name), true
		case "shape":
			return layerIndex(int64(code(padShapes, p.Shape)), shape), true
		case "signal":
			return sval(signal()), true
		case "x":
			return cval(px), true
		case "y":
			return cval(py), true
		}
		return ulp.Value{}, false
	}}
}

func newSmd(w *world, s *eagle.Smd, x xf, signal func() string) *object {
	r := w.boardRules()
	layer := x.layer(s.Layer)
	// size returns dx or dy for a layer (the copper, stop or cream size).
	size := func(v eagle.Coord, l int) int64 {
		top := layer == LayerTop
		dim := math.Min(s.Dx.MM(), s.Dy.MM())
		switch {
		case l == layer:
			return int64(v)
		case (l == LayerTStop && top) || (l == LayerBStop && !top):
			if !s.Stop {
				return 0
			}
			return mmC(v.MM() + 2*r.StopFrame(dim))
		case (l == LayerTCream && top) || (l == LayerBCream && !top):
			if !s.Cream {
				return 0
			}
			return mmC(v.MM() - 2*r.CreamFrame(dim))
		}
		return 0
	}
	return &object{typ: "UL_SMD", ref: s, mem: func(n string) (ulp.Value, bool) {
		sx, sy := x.pt(s.X, s.Y)
		switch n {
		case "angle":
			return rval(angle(x.contactAngle(s.Rot))), true
		case "dx":
			return layerIndex(int64(s.Dx), func(l int) int64 { return size(s.Dx, l) }), true
		case "dy":
			return layerIndex(int64(s.Dy), func(l int) int64 { return size(s.Dy, l) }), true
		case "flags":
			f := 0
			if s.Stop {
				f |= flagStop
			}
			if s.Cream {
				f |= flagCream
			}
			if s.Thermals {
				f |= flagThermals
			}
			return ival(f), true
		case "layer":
			return ival(layer), true
		case "name":
			return sval(s.Name), true
		case "roundness":
			return ival(s.Roundness), true
		case "signal":
			return sval(signal()), true
		case "x":
			return cval(sx), true
		case "y":
			return cval(sy), true
		}
		return ulp.Value{}, false
	}}
}

// --- UL_SYMBOL and UL_PIN -------------------------------------------------

// symCtx is where a symbol was reached from: a gate of a device (pins
// have contacts), maybe of a part and an instance (texts show values).
type symCtx struct {
	ds   *eagle.Deviceset
	dev  *eagle.Device
	gate *eagle.Gate
	part *partRef
	inst *eagle.Instance
	x    xf
}

func newSymbol(w *world, lib *eagle.Library, s *eagle.Symbol, c *symCtx) *object {
	if s == nil {
		return nil
	}
	x := ident
	if c != nil {
		x = c.x
	}
	o := &object{typ: "UL_SYMBOL", ref: s}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "area":
			return ulp.Obj(newArea(itemsArea(w, s.Items, x))), true
		case "name":
			return sval(s.Name), true
		}
		return libMembers(n, lib, s.Description, s.Urn, s.LibraryVersion, s.LocallyModified, s.LibraryLocallyModified)
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "pins":
			var pins []*eagle.Pin
			for _, it := range s.Items {
				if p, ok := it.(*eagle.Pin); ok {
					pins = append(pins, p)
				}
			}
			pins = sortedBy(pins, func(p *eagle.Pin) string { return p.Name })
			each(pins, func(p *eagle.Pin) *object { return newPin(w, lib, p, c, x) }, f)
			return true
		case "texts":
			if c == nil || c.inst == nil {
				return plainLoop(w, n, s.Items, x, f)
			}
			lookup := w.instanceLookup(c.part, c.ds, c.gate)
			each(s.Items, func(it eagle.Elem) *object {
				t, ok := it.(*eagle.Text)
				if !ok || (c.inst.Smashed && strings.HasPrefix(t.Text, ">")) {
					return nil
				}
				return newText(t, scene.Substitute(t.Text, lookup), x)
			}, f)
			return true
		}
		return plainLoop(w, n, s.Items, x, f)
	}
	o.sub = func() []any { return elems(s.Items) }
	return o
}

var (
	pinDirections = []string{"nc", "in", "out", "io", "oc", "pwr", "pas", "hiz", "sup"}
	pinFunctions  = []string{"none", "dot", "clk", "dotclk"}
	pinLengths    = []string{"point", "short", "middle", "long"}
	pinVisibles   = []string{"off", "pad", "pin", "both"}
)

// pinConnect is the connect of a pin in its device.
func pinConnect(c *symCtx, pin string) *eagle.Connect {
	if c == nil || c.dev == nil || c.dev.Connects == nil || c.gate == nil {
		return nil
	}
	for _, cn := range c.dev.Connects.Connects {
		if cn.Gate == c.gate.Name && cn.Pin == pin {
			return cn
		}
	}
	return nil
}

func newPin(w *world, lib *eagle.Library, p *eagle.Pin, c *symCtx, x xf) *object {
	o := &object{typ: "UL_PIN", ref: p}
	contacts := func() []*object {
		cn := pinConnect(c, p.Name)
		if cn == nil || !c.dev.Package.Set {
			return nil
		}
		pkg := findPackage(lib, c.dev.Package.V)
		var out []*object
		for _, pad := range sortedBy(strings.Fields(cn.Pad), func(s string) string { return s }) {
			if co := w.pinContact(c, pkg, pad); co != nil {
				out = append(out, co)
			}
		}
		return out
	}
	o.mem = func(n string) (ulp.Value, bool) {
		px, py := x.pt(p.X, p.Y)
		switch n {
		case "angle":
			return rval(angle(x.rot(p.Rot).Angle)), true
		case "contact":
			cs := contacts()
			if len(cs) == 0 {
				return invalid("UL_CONTACT"), true
			}
			if len(cs) > 1 {
				// Eagle: the deprecated member stops the program when the
				// pin is connected to more than one pad.
				ulp.Fail("pin %s is connected to more than one contact (use contacts())", p.Name)
			}
			return ulp.Obj(cs[0]), true
		case "direction":
			return ival(code(pinDirections, p.Direction)), true
		case "function":
			return ival(code(pinFunctions, p.Function)), true
		case "length":
			return ival(code(pinLengths, p.Length)), true
		case "name":
			return sval(p.Name), true
		case "net":
			if c == nil || c.part == nil || c.gate == nil {
				return sval(""), true
			}
			return sval(w.netOfPin(c.part.name(), c.gate.Name, p.Name)), true
		case "route":
			if cn := pinConnect(c, p.Name); cn != nil {
				return ival(boolInt(cn.Route == "any")), true
			}
			return ival(0), true
		case "swaplevel":
			return ival(p.Swaplevel), true
		case "visible":
			return ival(code(pinVisibles, p.Visible)), true
		case "x":
			return cval(px), true
		case "y":
			return cval(py), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "contacts":
			each(contacts(), func(o *object) *object { return o }, f)
		case "circles", "texts", "wires":
			// The pin's drawn graphics are not generated.
		default:
			return false
		}
		return true
	}
	return o
}

// pinContact is a pad of a pin's package: the board's element when the
// pin belongs to a part whose element is on the loaded board, the
// library's otherwise.
func (w *world) pinContact(c *symCtx, pkg *eagle.Package, pad string) *object {
	if c.part != nil && c.inst != nil {
		if bw := w.h.boardWorld(); bw != nil && bw.d.Board != nil {
			if el := bw.element(c.part.name()); el != nil {
				lib := bw.boardLibrary(el.Library, el.LibraryUrn)
				if ep := findPackage(lib, el.Package); ep != nil {
					return newContact(bw, findContact(ep, pad), el, placeOf(el.X, el.Y, el.Rot))
				}
			}
		}
	}
	return newContact(w, findContact(pkg, pad), nil, ident)
}
