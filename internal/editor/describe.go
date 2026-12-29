package editor

import (
	"image"
	"math"
	"sort"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/export"
	"beagle/internal/geom"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// Read-only views of a drawing for programs (the MCP server,
// internal/mcp): what is in it, in millimetres and degrees. Nothing here
// changes the drawing.

// Summary is an overview of a drawing.
type Summary struct {
	Kind     string    `json:"kind"`
	Path     string    `json:"path"`
	Dirty    bool      `json:"dirty"`
	Unit     string    `json:"unit"`
	GridMM   float64   `json:"grid_mm"`
	Sheets   int       `json:"sheets,omitempty"`
	Sheet    int       `json:"sheet,omitempty"`
	Parts    int       `json:"parts"`
	Nets     int       `json:"nets"`
	Airwires int       `json:"airwires,omitempty"`
	Bounds   []float64 `json:"bounds,omitempty"`
	Layers   []int     `json:"copper_layers,omitempty"`
	// Outline is the extent of a board's outline (layer 20).
	Outline []float64 `json:"outline,omitempty"`
	// Library drawings.
	Packages   int `json:"packages,omitempty"`
	Symbols    int `json:"symbols,omitempty"`
	Devicesets int `json:"devicesets,omitempty"`
	// Editing is the library object being edited ("" for the table of
	// contents).
	Editing string `json:"editing,omitempty"`
}

// Summary returns the drawing's overview.
func (e *Editor) Summary() Summary {
	s := Summary{Kind: e.Kind.String(), Path: e.Path, Dirty: e.Dirty(), Unit: e.Unit(), GridMM: round6(e.GridStep(false))}
	d := e.File.Drawing
	switch e.Kind {
	case Schematic:
		defer e.mainFile()()
		if d.Schematic.Sheets != nil {
			s.Sheets = len(d.Schematic.Sheets.Sheets)
		}
		s.Sheet = e.Sheet + 1
		if d.Schematic.Parts != nil {
			s.Parts = len(d.Schematic.Parts.Parts)
		}
		s.Nets = len(e.schematicNetMap())
	case Board:
		b := d.Board
		if b.Elements != nil {
			s.Parts = len(b.Elements.Elements)
		}
		used := map[int]bool{}
		if b.Signals != nil {
			s.Nets = len(b.Signals.Signals)
			for _, sg := range b.Signals.Signals {
				for _, it := range sg.Items {
					switch o := it.(type) {
					case *eagle.Wire:
						if o.Layer == 19 {
							s.Airwires++
						} else if o.Layer >= 1 && o.Layer <= 16 {
							used[o.Layer] = true
						}
					case *eagle.Polygon:
						if o.Layer >= 1 && o.Layer <= 16 {
							used[o.Layer] = true
						}
					}
				}
			}
		}
		for n := range used {
			s.Layers = append(s.Layers, n)
		}
		sort.Ints(s.Layers)
		if ob, ok := e.OutlineBounds(); ok {
			s.Outline = []float64{round6(ob.Min.X), round6(ob.Min.Y), round6(ob.Max.X), round6(ob.Max.Y)}
		}
	case Library:
		l := d.Library
		if l.Packages != nil {
			s.Packages = len(l.Packages.Packages)
		}
		if l.Symbols != nil {
			s.Symbols = len(l.Symbols.Symbols)
		}
		if l.Devicesets != nil {
			s.Devicesets = len(l.Devicesets.Devicesets)
		}
		if e.LibObject != "" {
			s.Editing = e.LibObject + "." + map[string]string{"package": "pac", "symbol": "sym", "deviceset": "dev"}[e.LibKind]
		}
	}
	if r := e.DrawnBounds(); !r.Empty() {
		s.Bounds = []float64{round6(r.Min.X), round6(r.Min.Y), round6(r.Max.X), round6(r.Max.Y)}
	}
	return s
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// --- Schematic ----------------------------------------------------------------

// GatePlace is where a gate of a part is placed.
type GatePlace struct {
	Gate     string  `json:"gate"`
	Sheet    int     `json:"sheet"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Rotation float64 `json:"rotation"`
	Mirror   bool    `json:"mirror,omitempty"`
}

// PinInfo is a pin of a placed gate.
type PinInfo struct {
	Gate      string   `json:"gate"`
	Pin       string   `json:"pin"`
	Direction string   `json:"direction,omitempty"`
	Sheet     int      `json:"sheet"`
	X         float64  `json:"x"`
	Y         float64  `json:"y"`
	Net       string   `json:"net,omitempty"`
	Pads      []string `json:"pads,omitempty"`
}

// PartInfo is a part of a schematic.
type PartInfo struct {
	Name     string      `json:"name"`
	Device   string      `json:"device"`
	Library  string      `json:"library"`
	Value    string      `json:"value,omitempty"`
	Package  string      `json:"package,omitempty"`
	Gates    []GatePlace `json:"gates,omitempty"`
	Unplaced []string    `json:"unplaced_gates,omitempty"`
	// NeedsValue: the device's value is the user's to give (VALUE ON)
	// and none is set.
	NeedsValue bool              `json:"needs_value,omitempty"`
	Pins       []PinInfo         `json:"pins,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// PinRef names a pin of a part.
type PinRef struct {
	Part string `json:"part"`
	Gate string `json:"gate"`
	Pin  string `json:"pin"`
}

// NetInfo is a net of a schematic.
type NetInfo struct {
	Name   string   `json:"name"`
	Class  int      `json:"class"`
	Pins   []PinRef `json:"pins"`
	Sheets []int    `json:"sheets"`
}

// schematicNetMap gathers the nets of all sheets by name.
func (e *Editor) schematicNetMap() map[string]*NetInfo {
	out := map[string]*NetInfo{}
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return out
	}
	for i, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			ni := out[n.Name]
			if ni == nil {
				ni = &NetInfo{Name: n.Name, Class: n.Class}
				out[n.Name] = ni
			}
			ni.Sheets = appendUniqueInt(ni.Sheets, i+1)
			for _, seg := range n.Segments {
				for _, it := range seg.Items {
					if p, ok := it.(*eagle.Pinref); ok {
						ni.Pins = append(ni.Pins, PinRef{p.Part, p.Gate, p.Pin})
					}
				}
			}
		}
	}
	return out
}

func appendUniqueInt(s []int, v int) []int {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

// pinNets maps (part, gate, pin), upper-cased, to the net it is on.
func (e *Editor) pinNets() map[PinRef]string {
	out := map[PinRef]string{}
	for name, n := range e.schematicNetMap() {
		for _, p := range n.Pins {
			out[PinRef{strings.ToUpper(p.Part), strings.ToUpper(p.Gate), strings.ToUpper(p.Pin)}] = name
		}
	}
	return out
}

func (e *Editor) partInfo(p *eagle.Part, pins bool, nets map[PinRef]string) PartInfo {
	pi := PartInfo{Name: p.Name, Library: p.Library, Value: p.Value.Or("")}
	_, ds, dev := e.partDeviceset(p)
	if ds != nil {
		devName := ""
		if dev != nil {
			devName = dev.Name
			pi.Package = dev.Package.Or("")
		}
		pi.Device = deviceName(ds.Name, p.Technology, devName)
	} else {
		pi.Device = p.Deviceset + p.Technology + p.Device
	}
	if pi.Value == "" && ds != nil && !ds.Uservalue {
		pi.Value = pi.Device
	}
	pi.NeedsValue = pi.Value == "" && ds != nil && ds.Uservalue
	for _, a := range p.Attributes {
		if pi.Attributes == nil {
			pi.Attributes = map[string]string{}
		}
		pi.Attributes[a.Name] = a.Value.Or("")
	}
	placed := map[string]bool{}
	s := e.File.Drawing.Schematic
	if s.Sheets != nil {
		for i, sh := range s.Sheets.Sheets {
			if sh.Instances == nil {
				continue
			}
			for _, in := range sh.Instances.Instances {
				if in.Part != p.Name {
					continue
				}
				placed[in.Gate] = true
				pi.Gates = append(pi.Gates, GatePlace{Gate: in.Gate, Sheet: i + 1, X: round6(in.X.MM()), Y: round6(in.Y.MM()),
					Rotation: in.Rot.Angle, Mirror: in.Rot.Mirror})
				if !pins {
					continue
				}
				sym := e.instanceSymbol(in)
				if sym == nil {
					continue
				}
				t := geom.Placement(in.X.MM(), in.Y.MM(), in.Rot.Mirror, in.Rot.Angle)
				for _, it := range sym.Items {
					sp, ok := it.(*eagle.Pin)
					if !ok {
						continue
					}
					at := t.Apply(pt(sp.X, sp.Y))
					pin := PinInfo{Gate: in.Gate, Pin: sp.Name, Direction: sp.Direction, Sheet: i + 1, X: round6(at.X), Y: round6(at.Y),
						Net: nets[PinRef{strings.ToUpper(p.Name), strings.ToUpper(in.Gate), strings.ToUpper(sp.Name)}]}
					pin.Pads = devicePads(dev, in.Gate, sp.Name)
					pi.Pins = append(pi.Pins, pin)
				}
			}
		}
	}
	if ds != nil && ds.Gates != nil {
		for _, g := range ds.Gates.Gates {
			if !placed[g.Name] {
				pi.Unplaced = append(pi.Unplaced, g.Name)
			}
		}
	}
	return pi
}

// devicePads returns the pads a gate's pin is connected to in a device.
func devicePads(dev *eagle.Device, gate, pin string) []string {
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

// Parts lists a schematic's parts (main schematic) without their pins.
func (e *Editor) Parts() []PartInfo {
	if e.Kind != Schematic {
		return nil
	}
	defer e.mainFile()()
	s := e.File.Drawing.Schematic
	if s.Parts == nil {
		return nil
	}
	var out []PartInfo
	for _, p := range s.Parts.Parts {
		out = append(out, e.partInfo(p, false, nil))
	}
	return out
}

// Part describes one part of a schematic with its placed pins.
func (e *Editor) Part(name string) (PartInfo, bool) {
	if e.Kind != Schematic {
		return PartInfo{}, false
	}
	defer e.mainFile()()
	s := e.File.Drawing.Schematic
	if s.Parts == nil {
		return PartInfo{}, false
	}
	for _, p := range s.Parts.Parts {
		if strings.EqualFold(p.Name, name) {
			return e.partInfo(p, true, e.pinNets()), true
		}
	}
	return PartInfo{}, false
}

// Nets lists a schematic's nets, sorted by name.
func (e *Editor) Nets() []NetInfo {
	if e.Kind != Schematic {
		return nil
	}
	defer e.mainFile()()
	m := e.schematicNetMap()
	var out []NetInfo
	for _, n := range m {
		out = append(out, *n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Net describes one net of a schematic.
func (e *Editor) Net(name string) (NetInfo, bool) {
	for _, n := range e.Nets() {
		if strings.EqualFold(n.Name, name) {
			return n, true
		}
	}
	return NetInfo{}, false
}

// PinStub returns where a placed gate's pin connects, the unit direction
// pointing away from its symbol (for a net stub) and the sheet (1-based).
// With gate "" the pin must be on one gate only.
func (e *Editor) PinStub(part, gate, pin string) (at, dir geom.Pt, sheet int, ok bool) {
	if e.Kind != Schematic {
		return
	}
	defer e.mainFile()()
	s := e.File.Drawing.Schematic
	if s.Sheets == nil {
		return
	}
	for i, sh := range s.Sheets.Sheets {
		if sh.Instances == nil {
			continue
		}
		for _, in := range sh.Instances.Instances {
			if !strings.EqualFold(in.Part, part) || (gate != "" && !strings.EqualFold(in.Gate, gate)) {
				continue
			}
			sym := e.instanceSymbol(in)
			if sym == nil {
				continue
			}
			t := geom.Placement(in.X.MM(), in.Y.MM(), in.Rot.Mirror, in.Rot.Angle)
			for _, it := range sym.Items {
				sp, isPin := it.(*eagle.Pin)
				if !isPin || !strings.EqualFold(sp.Name, pin) {
					continue
				}
				local := pt(sp.X, sp.Y)
				// A pin's rotation points from its connection point into the
				// symbol; the stub goes the other way.
				rad := sp.Rot.Angle * math.Pi / 180
				out := geom.Pt{X: -math.Cos(rad), Y: -math.Sin(rad)}
				if sp.Rot.Mirror {
					out.X = -out.X
				}
				p := t.Apply(local)
				q := t.Apply(local.Add(out))
				d := q.Sub(p)
				if l := d.Len(); l > 0 {
					d = geom.Pt{X: d.X / l, Y: d.Y / l}
				}
				return geom.Pt{X: round6(p.X), Y: round6(p.Y)}, geom.Pt{X: round6(d.X), Y: round6(d.Y)}, i + 1, true
			}
		}
	}
	return
}

// GateOfPad finds the gate and pin a part's package pad is connected to.
func (e *Editor) GateOfPad(part, pad string) (gate, pin string, ok bool) {
	if e.Kind != Schematic {
		return
	}
	defer e.mainFile()()
	s := e.File.Drawing.Schematic
	if s.Parts == nil {
		return
	}
	for _, p := range s.Parts.Parts {
		if !strings.EqualFold(p.Name, part) {
			continue
		}
		_, _, dev := e.partDeviceset(p)
		if dev == nil || dev.Connects == nil {
			return
		}
		for _, c := range dev.Connects.Connects {
			for _, f := range strings.Fields(c.Pad) {
				if strings.EqualFold(f, pad) {
					return c.Gate, c.Pin, true
				}
			}
		}
	}
	return
}

// --- Board ----------------------------------------------------------------------

// PadInfo is a pad (or SMD) of a placed element.
type PadInfo struct {
	Pad    string  `json:"pad"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Signal string  `json:"signal,omitempty"`
	SMD    bool    `json:"smd,omitempty"`
}

// ElementInfo is an element of a board.
type ElementInfo struct {
	Name     string  `json:"name"`
	Package  string  `json:"package"`
	Library  string  `json:"library"`
	Value    string  `json:"value,omitempty"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Rotation float64 `json:"rotation"`
	Side     string  `json:"side"`
	Locked   bool    `json:"locked,omitempty"`
	// Bounds is the extent of the package's drawing on the board (pads,
	// lines; not texts): x1 y1 x2 y2.
	Bounds []float64 `json:"bounds,omitempty"`
	Pads   []PadInfo `json:"pads,omitempty"`
}

// PadRef names a pad of an element.
type PadRef struct {
	Element string `json:"element"`
	Pad     string `json:"pad"`
}

// SignalInfo is a signal of a board.
type SignalInfo struct {
	Name     string   `json:"name"`
	Class    int      `json:"class"`
	Pads     []PadRef `json:"pads"`
	Airwires int      `json:"airwires"`
	Wires    int      `json:"wires"`
	Vias     int      `json:"vias"`
	Polygons int      `json:"polygons"`
	// PolygonLayers are the layers of its copper pours.
	PolygonLayers []int `json:"polygon_layers,omitempty"`
	// MinWidth and MaxWidth are the narrowest and widest tracks (mm).
	MinWidth float64 `json:"min_width,omitempty"`
	MaxWidth float64 `json:"max_width,omitempty"`
}

func (e *Editor) elementInfo(el *eagle.Element, pads bool, sigs map[PadRef]string) ElementInfo {
	ei := ElementInfo{Name: el.Name, Package: el.Package, Library: el.Library, Value: el.Value,
		X: round6(el.X.MM()), Y: round6(el.Y.MM()), Rotation: el.Rot.Angle, Side: "top", Locked: el.Locked}
	if el.Rot.Mirror {
		ei.Side = "bottom"
	}
	if !pads {
		return ei
	}
	pkg := e.elementPackage(el)
	if pkg != nil {
		if r := bodyBounds(pkg.Items); !r.Empty() {
			b := placed(r, geom.Placement(el.X.MM(), el.Y.MM(), el.Rot.Mirror, el.Rot.Angle))
			ei.Bounds = []float64{round6(b.Min.X), round6(b.Min.Y), round6(b.Max.X), round6(b.Max.Y)}
		}
	}
	if pkg == nil {
		return ei
	}
	t := geom.Placement(el.X.MM(), el.Y.MM(), el.Rot.Mirror, el.Rot.Angle)
	for _, it := range pkg.Items {
		var name string
		var at geom.Pt
		smd := false
		switch o := it.(type) {
		case *eagle.Pad:
			name, at = o.Name, t.Apply(pt(o.X, o.Y))
		case *eagle.Smd:
			name, at, smd = o.Name, t.Apply(pt(o.X, o.Y)), true
		default:
			continue
		}
		ei.Pads = append(ei.Pads, PadInfo{Pad: name, X: round6(at.X), Y: round6(at.Y), SMD: smd,
			Signal: sigs[PadRef{strings.ToUpper(el.Name), strings.ToUpper(name)}]})
	}
	return ei
}

func (e *Editor) padSignals() map[PadRef]string {
	out := map[PadRef]string{}
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return out
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if c, ok := it.(*eagle.Contactref); ok {
				out[PadRef{strings.ToUpper(c.Element), strings.ToUpper(c.Pad)}] = s.Name
			}
		}
	}
	return out
}

// Elements lists a board's elements without their pads.
func (e *Editor) Elements() []ElementInfo {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return nil
	}
	var out []ElementInfo
	for _, el := range b.Elements.Elements {
		out = append(out, e.elementInfo(el, false, nil))
	}
	return out
}

// Element describes one element of a board with its pads.
func (e *Editor) Element(name string) (ElementInfo, bool) {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return ElementInfo{}, false
	}
	for _, el := range b.Elements.Elements {
		if strings.EqualFold(el.Name, name) {
			return e.elementInfo(el, true, e.padSignals()), true
		}
	}
	return ElementInfo{}, false
}

// Signals lists a board's signals.
func (e *Editor) Signals() []SignalInfo {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return nil
	}
	var out []SignalInfo
	for _, s := range b.Signals.Signals {
		si := SignalInfo{Name: s.Name, Class: s.Class, Pads: []PadRef{}}
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Contactref:
				si.Pads = append(si.Pads, PadRef{o.Element, o.Pad})
			case *eagle.Wire:
				if o.Layer == 19 {
					si.Airwires++
				} else {
					si.Wires++
					w := round6(o.Width.MM())
					if si.MinWidth == 0 || w < si.MinWidth {
						si.MinWidth = w
					}
					si.MaxWidth = max(si.MaxWidth, w)
				}
			case *eagle.Via:
				si.Vias++
			case *eagle.Polygon:
				si.Polygons++
				si.PolygonLayers = append(si.PolygonLayers, o.Layer)
			}
		}
		out = append(out, si)
	}
	return out
}

// Signal describes one signal of a board.
func (e *Editor) Signal(name string) (SignalInfo, bool) {
	for _, s := range e.Signals() {
		if strings.EqualFold(s.Name, name) {
			return s, true
		}
	}
	return SignalInfo{}, false
}

// --- Layers and libraries -------------------------------------------------------

// LayerInfo is a layer of a drawing.
type LayerInfo struct {
	Number  int    `json:"number"`
	Name    string `json:"name"`
	Visible bool   `json:"visible"`
}

// LayerList lists the drawing's layers.
func (e *Editor) LayerList() []LayerInfo {
	ls := e.File.Drawing.Layers
	if ls == nil {
		return nil
	}
	var out []LayerInfo
	for _, l := range ls.Layers {
		out = append(out, LayerInfo{l.Number, l.Name, l.Visible})
	}
	return out
}

// LibEntry is one object of a library.
type LibEntry struct {
	Kind        string `json:"kind"` // package, symbol, deviceset
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// LibraryContents lists a library drawing's packages, symbols and device
// sets.
func (e *Editor) LibraryContents() []LibEntry {
	l := e.File.Drawing.Library
	if l == nil {
		return nil
	}
	desc := func(d *eagle.Description) string {
		if d == nil {
			return ""
		}
		return FirstLine(d.Text)
	}
	var out []LibEntry
	if l.Packages != nil {
		for _, p := range l.Packages.Packages {
			out = append(out, LibEntry{"package", p.Name, desc(p.Description)})
		}
	}
	if l.Symbols != nil {
		for _, s := range l.Symbols.Symbols {
			out = append(out, LibEntry{"symbol", s.Name, desc(s.Description)})
		}
	}
	if l.Devicesets != nil {
		for _, d := range l.Devicesets.Devicesets {
			out = append(out, LibEntry{"deviceset", d.Name, desc(d.Description)})
		}
	}
	return out
}

// FirstLine is the first line of a description, its HTML tags removed.
func FirstLine(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	t := strings.TrimSpace(b.String())
	if i := strings.IndexAny(t, "\r\n"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	return t
}

// DeviceDetail describes a device of a library as ADD takes it.
type DeviceDetail struct {
	Device      string `json:"device"`
	Library     string `json:"library"`
	Package     string `json:"package,omitempty"`
	Prefix      string `json:"prefix,omitempty"`
	Description string `json:"description,omitempty"`
	Value       string `json:"value"` // on: the user gives a value
	// PackageSize is the package's drawn width and height (mm), for
	// placing it.
	PackageSize []float64         `json:"package_size,omitempty"`
	Gates       []DeviceGate      `json:"gates"`
	Pins        []DevicePin       `json:"pins"`
	Attributes  map[string]string `json:"attributes,omitempty"`
}

// DeviceGate is a gate of a device set.
type DeviceGate struct {
	Gate     string `json:"gate"`
	Symbol   string `json:"symbol"`
	Addlevel string `json:"addlevel"`
}

// DevicePin is a pin of a device with its pads.
type DevicePin struct {
	Gate      string   `json:"gate"`
	Pin       string   `json:"pin"`
	Direction string   `json:"direction"`
	Pads      []string `json:"pads,omitempty"`
}

// DescribeDevice describes a device ("NE555N" or "NE555N@lib") of a
// library.
func DescribeDevice(l *eagle.Library, name string) (DeviceDetail, bool) {
	for _, r := range LibraryDevices(l) {
		if !strings.EqualFold(r.FullName(), name) {
			continue
		}
		d := DeviceDetail{Device: r.FullName(), Library: l.Name.Or(""), Package: r.Device.Package.Or(""), Prefix: r.Deviceset.Prefix,
			Value: "off", Gates: []DeviceGate{}, Pins: []DevicePin{}}
		if r.Deviceset.Uservalue {
			d.Value = "on"
		}
		if l.Packages != nil {
			for _, p := range l.Packages.Packages {
				if p.Name == d.Package {
					if b := bodyBounds(p.Items); !b.Empty() {
						d.PackageSize = []float64{round6(b.Max.X - b.Min.X), round6(b.Max.Y - b.Min.Y)}
					}
				}
			}
		}
		if r.Deviceset.Description != nil {
			d.Description = FirstLine(r.Deviceset.Description.Text)
		}
		syms := map[string]*eagle.Symbol{}
		if l.Symbols != nil {
			for _, s := range l.Symbols.Symbols {
				syms[s.Name] = s
			}
		}
		if r.Deviceset.Gates != nil {
			for _, g := range r.Deviceset.Gates.Gates {
				d.Gates = append(d.Gates, DeviceGate{g.Name, g.Symbol, g.Addlevel})
				if s := syms[g.Symbol]; s != nil {
					for _, it := range s.Items {
						if p, ok := it.(*eagle.Pin); ok {
							d.Pins = append(d.Pins, DevicePin{g.Name, p.Name, p.Direction, devicePads(r.Device, g.Name, p.Name)})
						}
					}
				}
			}
		}
		if r.Device.Technologies != nil {
			for _, t := range r.Device.Technologies.Technologies {
				if t.Name != r.Tech {
					continue
				}
				for _, a := range t.Attributes {
					if d.Attributes == nil {
						d.Attributes = map[string]string{}
					}
					d.Attributes[a.Name] = a.Value.Or("")
				}
			}
		}
		return d, true
	}
	return DeviceDetail{}, false
}

// --- Image ----------------------------------------------------------------------

// RenderImage draws what EXPORT IMAGE draws: the current sheet, the board
// or the library object, the visible layers. A zero area means everything.
func (e *Editor) RenderImage(area geom.Rect, dpi float64) image.Image {
	return e.RenderLayers(area, dpi, nil)
}

// RenderLayers is RenderImage with the given layers shown instead of the
// drawing's visible ones (nil: those); the drawing is not changed.
func (e *Editor) RenderLayers(area geom.Rect, dpi float64, layers []int) image.Image {
	sc, board := e.exportScene()
	d := e.File.Drawing
	if layers != nil && d.Layers != nil {
		show := map[int]bool{}
		for _, n := range layers {
			show[n] = true
		}
		c := *d
		ls := &eagle.Layers{}
		for _, l := range d.Layers.Layers {
			x := *l
			x.Visible = show[l.Number]
			ls.Layers = append(ls.Layers, &x)
		}
		c.Layers = ls
		d = &c
	}
	return export.Image(sc, d, board, export.ImageOptions{DPI: dpi, Area: area})
}

// DrawnBounds is the extent RenderImage covers with a zero area (empty
// when nothing is drawn).
func (e *Editor) DrawnBounds() geom.Rect {
	sc, _ := e.exportScene()
	return sceneBounds(sc)
}

func sceneBounds(sc *scene.Scene) geom.Rect {
	r := geom.EmptyRect()
	if sc == nil {
		return r
	}
	for i := range sc.Items {
		if b := sc.Items[i].Shape.Bounds(); !b.Empty() {
			r = r.Union(b)
		}
	}
	return r
}

// --- Overlaps -------------------------------------------------------------------

// bodyBounds is the extent of a symbol's or package's drawing (no
// texts), in its own coordinates.
func bodyBounds(items []eagle.Elem) geom.Rect {
	r := geom.EmptyRect()
	add := func(x, y float64) { r = r.Union(geom.Rect{Min: geom.Pt{X: x, Y: y}, Max: geom.Pt{X: x, Y: y}}) }
	for _, it := range items {
		switch o := it.(type) {
		case *eagle.Wire:
			add(o.X1.MM(), o.Y1.MM())
			add(o.X2.MM(), o.Y2.MM())
		case *eagle.Rectangle:
			add(o.X1.MM(), o.Y1.MM())
			add(o.X2.MM(), o.Y2.MM())
		case *eagle.Circle:
			rr := o.Radius.MM()
			add(o.X.MM()-rr, o.Y.MM()-rr)
			add(o.X.MM()+rr, o.Y.MM()+rr)
		case *eagle.Polygon:
			for _, v := range o.Vertexes {
				add(v.X.MM(), v.Y.MM())
			}
		case *eagle.Pin:
			l := pinLengthMM(o.Length)
			a := o.Rot.Angle * math.Pi / 180
			add(o.X.MM(), o.Y.MM())
			add(o.X.MM()+l*math.Cos(a), o.Y.MM()+l*math.Sin(a))
		case *eagle.Pad:
			d := math.Max(o.Diameter.MM(), o.Drill.MM()*1.5) / 2
			add(o.X.MM()-d, o.Y.MM()-d)
			add(o.X.MM()+d, o.Y.MM()+d)
		case *eagle.Smd:
			d := math.Max(o.Dx.MM(), o.Dy.MM()) / 2
			add(o.X.MM()-d, o.Y.MM()-d)
			add(o.X.MM()+d, o.Y.MM()+d)
		}
	}
	return r
}

// placed moves a local rectangle to where a placement puts it.
func placed(r geom.Rect, t geom.Xform) geom.Rect {
	out := geom.EmptyRect()
	for _, p := range []geom.Pt{r.Min, r.Max, {X: r.Min.X, Y: r.Max.Y}, {X: r.Max.X, Y: r.Min.Y}} {
		q := t.Apply(p)
		out = out.Union(geom.Rect{Min: q, Max: q})
	}
	return out
}

type body struct {
	name  string // part (and gate: "U1 A") or element
	part  string
	gate  string
	sheet int
	side  bool // board: bottom
	r     geom.Rect
}

func (e *Editor) bodies() []body {
	var out []body
	switch e.Kind {
	case Schematic:
		defer e.mainFile()()
		s := e.File.Drawing.Schematic
		if s.Sheets == nil {
			return nil
		}
		for i, sh := range s.Sheets.Sheets {
			if sh.Instances == nil {
				continue
			}
			for _, in := range sh.Instances.Instances {
				sym := e.instanceSymbol(in)
				if sym == nil {
					continue
				}
				r := bodyBounds(sym.Items)
				if r.Empty() {
					continue
				}
				t := geom.Placement(in.X.MM(), in.Y.MM(), in.Rot.Mirror, in.Rot.Angle)
				out = append(out, body{name: in.Part + " " + in.Gate, part: in.Part, gate: in.Gate, sheet: i, r: placed(r, t)})
			}
		}
	case Board:
		b := e.File.Drawing.Board
		if b.Elements == nil {
			return nil
		}
		for _, el := range b.Elements.Elements {
			pkg := e.elementPackage(el)
			if pkg == nil {
				continue
			}
			r := bodyBounds(pkg.Items)
			if r.Empty() {
				continue
			}
			t := geom.Placement(el.X.MM(), el.Y.MM(), el.Rot.Mirror, el.Rot.Angle)
			out = append(out, body{name: el.Name, part: el.Name, sheet: -1, side: el.Rot.Mirror, r: placed(r, t)})
		}
	}
	return out
}

// Overlaps names the symbols (schematic, on the same sheet) or packages
// (board, on the same side) whose drawn bodies overlap those of a part
// (or of one of its gates, gate != "").
func (e *Editor) Overlaps(part, gate string) []string {
	all := e.bodies()
	var out []string
	seen := map[string]bool{}
	for _, a := range all {
		if !strings.EqualFold(a.part, part) || (gate != "" && !strings.EqualFold(a.gate, gate)) {
			continue
		}
		for _, o := range all {
			if o.name == a.name || o.sheet != a.sheet || o.side != a.side || seen[o.name] {
				continue
			}
			ix := math.Min(a.r.Max.X, o.r.Max.X) - math.Max(a.r.Min.X, o.r.Min.X)
			iy := math.Min(a.r.Max.Y, o.r.Max.Y) - math.Max(a.r.Min.Y, o.r.Min.Y)
			if ix > 0.1 && iy > 0.1 {
				seen[o.name] = true
				out = append(out, o.name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// OutlineBounds is the extent of the board's outline (layer 20 in the
// board's own drawing); false when it has none.
func (e *Editor) OutlineBounds() (geom.Rect, bool) {
	b := e.File.Drawing.Board
	if b == nil || b.Plain == nil {
		return geom.Rect{}, false
	}
	r := geom.EmptyRect()
	for _, it := range b.Plain.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			if o.Layer == 20 {
				r = r.Union(geom.Rect{Min: pt(o.X1, o.Y1), Max: pt(o.X1, o.Y1)})
				r = r.Union(geom.Rect{Min: pt(o.X2, o.Y2), Max: pt(o.X2, o.Y2)})
			}
		case *eagle.Circle:
			if o.Layer == 20 {
				rr := o.Radius.MM()
				r = r.Union(geom.Rect{Min: geom.Pt{X: o.X.MM() - rr, Y: o.Y.MM() - rr}, Max: geom.Pt{X: o.X.MM() + rr, Y: o.Y.MM() + rr}})
			}
		case *eagle.Polygon:
			if o.Layer == 20 {
				for _, v := range o.Vertexes {
					r = r.Union(geom.Rect{Min: pt(v.X, v.Y), Max: pt(v.X, v.Y)})
				}
			}
		}
	}
	return r, !r.Empty()
}

// OutsideOutline names the elements whose packages reach outside the
// extent of the board's outline.
func (e *Editor) OutsideOutline(names []string) []string {
	ob, ok := e.OutlineBounds()
	if !ok {
		return nil
	}
	want := map[string]bool{}
	for _, n := range names {
		want[strings.ToUpper(n)] = true
	}
	var out []string
	const tol = 0.01
	for _, b := range e.bodies() {
		if !want[strings.ToUpper(b.name)] {
			continue
		}
		if b.r.Min.X < ob.Min.X-tol || b.r.Min.Y < ob.Min.Y-tol || b.r.Max.X > ob.Max.X+tol || b.r.Max.Y > ob.Max.Y+tol {
			out = append(out, b.name)
		}
	}
	return out
}

// NetPoint is a point on a net's wire on a sheet (1-based), for clicking
// the net.
type NetPoint struct {
	Sheet int
	At    geom.Pt
}

// NetPoints gives a point in the middle of a wire of a schematic net on
// each sheet it is on, or of a board signal's wire (a track or an
// airwire).
func (e *Editor) NetPoints(name string) []NetPoint {
	mid := func(w *eagle.Wire) geom.Pt {
		return geom.Pt{X: (w.X1.MM() + w.X2.MM()) / 2, Y: (w.Y1.MM() + w.Y2.MM()) / 2}
	}
	var out []NetPoint
	switch e.Kind {
	case Schematic:
		defer e.mainFile()()
		s := e.File.Drawing.Schematic
		if s.Sheets == nil {
			return nil
		}
		for i, sh := range s.Sheets.Sheets {
			if sh.Nets == nil {
				continue
			}
		nets:
			for _, n := range sh.Nets.Nets {
				if !strings.EqualFold(n.Name, name) {
					continue
				}
				for _, seg := range n.Segments {
					for _, it := range seg.Items {
						if w, ok := it.(*eagle.Wire); ok && w.Curve == 0 {
							out = append(out, NetPoint{i + 1, mid(w)})
							break nets
						}
					}
				}
			}
		}
	case Board:
		b := e.File.Drawing.Board
		if b.Signals == nil {
			return nil
		}
		for _, sg := range b.Signals.Signals {
			if !strings.EqualFold(sg.Name, name) {
				continue
			}
			var air *eagle.Wire
			for _, it := range sg.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Curve == 0 {
					if w.Layer != 19 {
						return []NetPoint{{0, mid(w)}}
					}
					if air == nil {
						air = w
					}
				}
			}
			if air != nil {
				return []NetPoint{{0, mid(air)}}
			}
		}
	}
	return out
}

// DesignRuleParams are the board's design rules, by Eagle's parameter
// names (defaults for those the board leaves out).
func (e *Editor) DesignRuleParams() (name string, params map[string]string) {
	params = map[string]string{}
	b := e.File.Drawing.Board
	if b == nil {
		return "", params
	}
	r := rules.FromEagle(b.Designrules)
	for _, n := range rules.Order {
		params[n] = string(r.Get(n))
	}
	if b.Designrules != nil {
		name = b.Designrules.Name
	}
	return name, params
}

// ClassInfo is a net class (lengths in mm; Clearance is the class's own
// clearance to other nets).
type ClassInfo struct {
	Number                  int
	Name                    string
	Width, Clearance, Drill float64
}

// ClassInfos lists the drawing's net classes in mm.
func (e *Editor) ClassInfos() []ClassInfo {
	var out []ClassInfo
	for _, c := range e.ClassList() {
		ci := ClassInfo{Number: c.Number, Name: c.Name, Width: c.Width.MM(), Drill: c.Drill.MM()}
		for _, cl := range c.Clearances {
			if cl.Class == c.Number {
				ci.Clearance = cl.Value.MM()
			}
		}
		out = append(out, ci)
	}
	return out
}

// OutlinePoint is a point on a line or circle of the board's outline
// (layer 20 in the board's own drawing), for clicking it.
func (e *Editor) OutlinePoint() (geom.Pt, bool) {
	b := e.File.Drawing.Board
	if b == nil || b.Plain == nil {
		return geom.Pt{}, false
	}
	for _, it := range b.Plain.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			if o.Layer == 20 {
				if o.Curve != 0 {
					return pt(o.X1, o.Y1), true
				}
				// A third of the way along: away from the corners other
				// lines share.
				return geom.Pt{X: (2*o.X1.MM() + o.X2.MM()) / 3, Y: (2*o.Y1.MM() + o.Y2.MM()) / 3}, true
			}
		case *eagle.Circle:
			if o.Layer == 20 {
				return geom.Pt{X: o.X.MM() + o.Radius.MM(), Y: o.Y.MM()}, true
			}
		}
	}
	return geom.Pt{}, false
}

// StubLength is how long a net stub from a pin (at, going dir) must be to
// end outside its own gate's drawn body: 2.54 mm, or a multiple of it
// when the symbol's frame reaches past its pins (pin headers), at most
// 20.32 mm.
func (e *Editor) StubLength(part, gate string, at, dir geom.Pt) float64 {
	var r geom.Rect
	found := false
	for _, b := range e.bodies() {
		if strings.EqualFold(b.part, part) && strings.EqualFold(b.gate, gate) && b.sheet == e.Sheet {
			r, found = b.r, true
		}
	}
	const step = 2.54
	if !found {
		return step
	}
	inside := func(p geom.Pt) bool {
		return p.X > r.Min.X+1e-6 && p.X < r.Max.X-1e-6 && p.Y > r.Min.Y+1e-6 && p.Y < r.Max.Y-1e-6
	}
	for k := 1; k <= 8; k++ {
		l := step * float64(k)
		q := geom.Pt{X: at.X + l*dir.X, Y: at.Y + l*dir.Y}
		// Outside the body, with the half step a label's text needs.
		m := geom.Pt{X: q.X - step/2*dir.X, Y: q.Y - step/2*dir.Y}
		if !inside(q) && !inside(m) {
			return l
		}
	}
	return step
}

// NetSegment is one segment of a schematic net: the pins on it and a
// point in the middle of each of its wires (for clicking them).
type NetSegment struct {
	Sheet  int // 1-based
	Pins   []PinRef
	Wires  []geom.Pt
	Labels int
}

// NetSegments lists the segments of a schematic net on all sheets.
func (e *Editor) NetSegments(name string) []NetSegment {
	if e.Kind != Schematic {
		return nil
	}
	defer e.mainFile()()
	s := e.File.Drawing.Schematic
	if s.Sheets == nil {
		return nil
	}
	var out []NetSegment
	for i, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			if !strings.EqualFold(n.Name, name) {
				continue
			}
			for _, seg := range n.Segments {
				ns := NetSegment{Sheet: i + 1}
				for _, it := range seg.Items {
					switch o := it.(type) {
					case *eagle.Pinref:
						ns.Pins = append(ns.Pins, PinRef{o.Part, o.Gate, o.Pin})
					case *eagle.Wire:
						ns.Wires = append(ns.Wires, geom.Pt{X: (o.X1.MM() + o.X2.MM()) / 2, Y: (o.Y1.MM() + o.Y2.MM()) / 2})
					case *eagle.Label:
						ns.Labels++
					}
				}
				out = append(out, ns)
			}
		}
	}
	return out
}

// CommandName is the command a word names (abbreviations allowed, as on
// the command line), or false.
func CommandName(word string) (string, bool) {
	n, err := lookupCommand(word)
	return n, err == nil && n != ""
}
