package editor

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// placement adds Position, Angle and Mirror, as Eagle's Properties dialog
// shows them for parts and elements. They change the object as MOVE,
// ROTATE and MIRROR do, so connected wires follow.
func (e *Editor) placement(ps *[]Property, r Ref, x, y *eagle.Coord, rot *eagle.Rotation) {
	pos := e.length(*x) + " " + e.length(*y)
	*ps = append(*ps, Property{Name: "Position", Value: pos, Widget: "xy", set: func(e *Editor, v string) error {
		f := strings.Fields(v)
		if len(f) != 2 {
			return fmt.Errorf("Position: %q is not two coordinates", v)
		}
		nx, err := e.parseLength(f[0])
		if err != nil {
			return err
		}
		ny, err := e.parseLength(f[1])
		if err != nil {
			return err
		}
		d := geom.Pt{X: nx.MM() - x.MM(), Y: ny.MM() - y.MM()}
		before := e.wireEnds()
		e.transformRef(r, geom.Translate(d.X, d.Y))
		e.optimizeMoved(before)
		return nil
	}})
	angle := formatNumber(rot.Angle)
	// A part's angle is a combo of the right angles, an element's a plain
	// field, as Eagle's.
	var choices []string
	if e.Kind == Schematic {
		choices = []string{"0", "90", "180", "270"}
	}
	*ps = append(*ps, Property{Name: "Angle", Value: angle, Choices: choices, set: func(e *Editor, v string) error {
		a, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil || a < 0 || a >= 360 {
			return fmt.Errorf("Angle: %q is not an angle from 0 to 359.9", v)
		}
		d := a - rot.Angle
		if rot.Mirror {
			d = -d // a mirrored object turns the other way
		}
		o := geom.Pt{X: x.MM(), Y: y.MM()}
		e.transformRef(r, geom.Translate(-o.X, -o.Y).Then(geom.Rotate(d)).Then(geom.Translate(o.X, o.Y)))
		rot.Angle = a // exact, without rounding
		return nil
	}})
	mirror := map[bool]string{true: "yes", false: "no"}[rot.Mirror]
	*ps = append(*ps, Property{Name: "Mirror", Value: mirror, Choices: yesNo, Widget: "check", set: func(e *Editor, v string) error {
		if (v == "yes") != rot.Mirror {
			e.mirrorRef(r, geom.Pt{X: x.MM(), Y: y.MM()})
		}
		return nil
	}})
}

// userValue reports whether a part's value may be changed (its device set
// has "uservalue").
func (e *Editor) userValue(p *eagle.Part) bool {
	_, ds, _ := e.partDeviceset(p)
	return ds == nil || ds.Uservalue
}

// gateLabel is Eagle's Gate field: the gate and its symbol, "G$1
// (R-US)" for R-US_'s gate (Eagle 9.6.1). Without
// the library, the device set without its placeholders stands in.
func (e *Editor) gateLabel(in *eagle.Instance, p *eagle.Part) string {
	if p == nil {
		return in.Gate
	}
	if _, ds, _ := e.partDeviceset(p); ds != nil && ds.Gates != nil {
		for _, g := range ds.Gates.Gates {
			if g.Name == in.Gate {
				return in.Gate + " (" + g.Symbol + ")"
			}
		}
	}
	ds := strings.NewReplacer("*", "", "?", "").Replace(p.Deviceset)
	return in.Gate + " (" + strings.TrimSuffix(ds, "_") + ")"
}

// partPackage is the footprint of a part's device.
func (e *Editor) partPackage(p *eagle.Part) string {
	if _, _, dev := e.partDeviceset(p); dev != nil {
		return dev.Package.Or("")
	}
	return ""
}

// urnVersion is the version at the end of a managed library URN
// ("urn:adsk.eagle:footprint:22998/1": 1); 0 for none.
func urnVersion(urn string) int {
	i := strings.LastIndexByte(urn, '/')
	if i < 0 {
		return 0
	}
	n, err := strconv.Atoi(urn[i+1:])
	if err != nil {
		return 0
	}
	return n
}

// withVersion adds Eagle's " (Version n)" to a name from a managed
// library.
func withVersion(name string, v int) string {
	if v <= 0 {
		return name
	}
	return fmt.Sprintf("%s (Version %d)", name, v)
}

// libPackageLabels are the Footprint, 3D Package and Library fields of a
// part or element, as Eagle shows them ("0204/7 (Version 1)", "rcl
// (Version 11)"): from the library's package and the 3D package of the
// URN given; the 3D package is "" when there is none.
func libPackageLabels(lib *eagle.Library, libName, pkgName, urn3d string) (footprint, pkg3d, library string) {
	footprint, library = pkgName, libName
	if lib == nil {
		return
	}
	if lib.Packages != nil {
		for _, p := range lib.Packages.Packages {
			if p.Name == pkgName {
				footprint = withVersion(p.Name, urnVersion(p.Urn))
				library = withVersion(libName, p.LibraryVersion.Or(0))
			}
		}
	}
	if urn3d != "" && lib.Packages3d != nil {
		for _, p := range lib.Packages3d.Package3ds {
			if p.Urn == urn3d {
				pkg3d = withVersion(p.Name, urnVersion(p.Urn))
			}
		}
	}
	return
}

// boardLibrary is a board's copy of a library.
func (e *Editor) boardLibrary(name string) *eagle.Library {
	if b := e.File.Drawing.Board; b != nil && b.Libraries != nil {
		for _, l := range b.Libraries.Libraries {
			if l.Name.Or("") == name {
				return l
			}
		}
	}
	return nil
}

// partDeviceLabel is a part's Device field (Eagle 9.6.1): the device's
// full name and its device set, "R-US_0204/7 (R-US_) (Version 22)",
// "74HCT00N (74*00) (Version 5)"; just the device set when the device
// has no name of its own, "CRYSTAL".
func partDeviceLabel(p *eagle.Part, ds *eagle.Deviceset) string {
	if ds == nil {
		return fullDeviceName(p.Deviceset, p.Technology, p.Device)
	}
	if p.Device == "" {
		return withVersion(ds.Name, urnVersion(ds.Urn))
	}
	return withVersion(fmt.Sprintf("%s (%s)", fullDeviceName(ds.Name, p.Technology, p.Device), ds.Name), urnVersion(ds.Urn))
}

// fullDeviceName is a device's name as Eagle forms it: the technology in
// place of the device set's "*", the device's name in place of its "?"
// (Eagle's documented naming) or after it.
func fullDeviceName(deviceset, technology, device string) string {
	n := strings.ReplaceAll(deviceset, "*", technology)
	if strings.Contains(n, "?") {
		return strings.ReplaceAll(n, "?", device)
	}
	return n + device
}

// PropertiesTitle is the heading of the Properties dialog for an object:
// "Part" for a schematic part, otherwise the kind of object.
func (e *Editor) PropertiesTitle(r Ref) string {
	switch r.Obj.(type) {
	case *eagle.Instance:
		return "Part"
	case *eagle.Element:
		return "Device"
	case *eagle.Smd:
		return "Smd"
	case *eagle.Wire:
		if _, ok := r.Owner.(*eagle.Bus); ok {
			return "Bus Wire"
		}
		return "Wire"
	case *eagle.Polygon:
		if _, ok := e.polygonEdge(r.Obj.(*eagle.Polygon)); ok {
			return "Polygon Edge"
		}
	}
	t := reflect.TypeOf(r.Obj)
	if t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return ""
	}
	return t.Name()
}

// PropertyAttributes lists the attributes shown under a part or element
// in the Properties dialog.
func (e *Editor) PropertyAttributes(r Ref) [][2]string {
	var attrs []*eagle.Attribute
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		if p := e.partNamed(o.Part); p != nil {
			attrs = p.Attributes
		}
	case *eagle.Element:
		attrs = o.Attributes
	}
	// Eagle lists the attributes with values (a part's own over its
	// technology's), by name descending.
	vals := map[string]string{}
	if in, ok := r.Obj.(*eagle.Instance); ok {
		if p := e.partNamed(in.Part); p != nil {
			if _, _, dev := e.partDeviceset(p); dev != nil && dev.Technologies != nil {
				for _, t := range dev.Technologies.Technologies {
					if t.Name == p.Technology {
						for _, a := range t.Attributes {
							vals[a.Name] = a.Value.Or("")
						}
					}
				}
			}
		}
	}
	for _, a := range attrs {
		if a.Value.Set {
			vals[a.Name] = a.Value.V
		}
	}
	var out [][2]string
	for n, v := range vals {
		out = append(out, [2]string{n, v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] > out[j][0] })
	return out
}

// PropertyAttributeSources is where each of PropertyAttributes' attributes
// comes from, as the icon Eagle draws beside it:
// "library" (the device's technology, its value
// overridden or not), "board" or "schematic" (added to the part there).
// A board's part without its schematic has only its own ("board").
func (e *Editor) PropertyAttributeSources(r Ref) map[string]string {
	out := map[string]string{}
	techOf := func(ed *Editor, part string) map[string]bool {
		names := map[string]bool{}
		p := ed.partNamed(part)
		if p == nil {
			return names
		}
		if _, _, dev := ed.partDeviceset(p); dev != nil && dev.Technologies != nil {
			for _, t := range dev.Technologies.Technologies {
				if t.Name == p.Technology {
					for _, a := range t.Attributes {
						names[a.Name] = true
					}
				}
			}
		}
		return names
	}
	own, lib := "", map[string]bool{}
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		own, lib = "schematic", techOf(e, o.Part)
	case *eagle.Element:
		own = "board"
		if e.Pair != nil {
			lib = techOf(e.Pair, o.Name)
		}
	default:
		return out
	}
	for _, a := range e.PropertyAttributes(r) {
		if lib[a[0]] {
			out[a[0]] = "library"
		} else {
			out[a[0]] = own
		}
	}
	return out
}
