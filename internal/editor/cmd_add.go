package editor

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

func init() {
	register("ADD", func(e *Editor) Command {
		if e.deviceMode() {
			return &addGateCmd{}
		}
		return &addCmd{}
	})
	register("INVOKE", func(e *Editor) Command { return &invokeCmd{} })
}

// --- Libraries in use -----------------------------------------------------------

type cachedLib struct {
	mod    time.Time
	lib    *eagle.Library
	layers *eagle.Layers
}

// libLayers maps a loaded library to the layer table of its file.
var libLayers = map[*eagle.Library]*eagle.Layers{}

var (
	libCache = map[string]cachedLib{}
	libMu    sync.Mutex // libraries load in parallel
	// libFile is the file a loaded library was read from.
	libFile = map[*eagle.Library]string{}
)

// LoadedLibrary is a library with the file it was read from.
type LoadedLibrary struct {
	Path string
	Lib  *eagle.Library
}

// LoadLibrary reads a library file (cached until the file changes).
func LoadLibrary(path string) (*eagle.Library, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	libMu.Lock()
	c, ok := libCache[path]
	libMu.Unlock()
	if ok && c.mod.Equal(st.ModTime()) {
		return c.lib, nil
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if f.Drawing == nil || f.Drawing.Library == nil {
		return nil, fmt.Errorf("%s is not a library", filepath.Base(path))
	}
	lib := f.Drawing.Library
	if !lib.Name.Set || lib.Name.V == "" {
		lib.Name = eagle.Some(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	}
	libMu.Lock()
	libCache[path] = cachedLib{st.ModTime(), lib, f.Drawing.Layers}
	libLayers[lib] = f.Drawing.Layers
	libFile[lib] = path
	libMu.Unlock()
	return lib, nil
}

// UsedLibraries returns the libraries in use, in order.
func (e *Editor) UsedLibraries() []*eagle.Library {
	return e.usedLibrariesNamed("")
}

// usedLibrariesNamed returns the libraries in use; with a name, only the
// files of that name are read when there are any (ADD x@lib need not
// read every library).
func (e *Editor) usedLibrariesNamed(name string) []*eagle.Library {
	files := e.settings().UsedLibraryFiles()
	if name != "" {
		var named []string
		for _, p := range files {
			if strings.EqualFold(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), name) {
				named = append(named, p)
			}
		}
		if len(named) > 0 {
			files = named
		}
	}
	var out []*eagle.Library
	for _, l := range LoadLibraries(files) {
		out = append(out, l.Lib)
	}
	return out
}

// DeviceRef identifies a device in a library: deviceset, device and
// technology.
type DeviceRef struct {
	Lib       *eagle.Library
	Deviceset *eagle.Deviceset
	Device    *eagle.Device
	Tech      string
}

// FullName returns the device's name as ADD accepts it: the technology
// replaces '*' in the deviceset name (or follows it), and the device name
// replaces '?' (or is appended).
func (d DeviceRef) FullName() string { return deviceName(d.Deviceset.Name, d.Tech, d.Device.Name) }

func deviceName(ds, tech, dev string) string {
	n := ds
	if strings.Contains(n, "*") {
		n = strings.Replace(n, "*", tech, 1)
	} else {
		n += tech
	}
	if strings.Contains(n, "?") {
		return strings.Replace(n, "?", dev, 1)
	}
	return n + dev
}

func technologies(dev *eagle.Device) []string {
	if dev.Technologies == nil || len(dev.Technologies.Technologies) == 0 {
		return []string{""}
	}
	var t []string
	for _, x := range dev.Technologies.Technologies {
		t = append(t, x.Name)
	}
	return t
}

// splitLibName splits "name@library".
func splitLibName(s string) (name, lib string) {
	if i := strings.LastIndex(s, "@"); i >= 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

// libMatches reports whether a library is the one named in "x@name": its
// name or the name of its file.
func libMatches(l *eagle.Library, name string) bool {
	if name == "" || strings.EqualFold(l.Name.Or(""), name) {
		return true
	}
	libMu.Lock()
	p := libFile[l]
	libMu.Unlock()
	return p != "" && strings.EqualFold(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), name)
}

// FindDevice finds a device by full name ("7400LSN@lib") in the used
// libraries.
func (e *Editor) FindDevice(s string) (DeviceRef, error) {
	name, libName := splitLibName(s)
	for _, l := range e.usedLibrariesNamed(libName) {
		if !libMatches(l, libName) || l.Devicesets == nil {
			continue
		}
		for _, ds := range l.Devicesets.Devicesets {
			if ds.Devices == nil {
				continue
			}
			for _, dev := range ds.Devices.Devices {
				for _, t := range technologies(dev) {
					if strings.EqualFold(deviceName(ds.Name, t, dev.Name), name) {
						return DeviceRef{l, ds, dev, t}, nil
					}
				}
			}
		}
	}
	return DeviceRef{}, fmt.Errorf("Device not found: %s", s)
}

// FindPackage finds a package by name ("R0805@lib") in the used libraries.
func (e *Editor) FindPackage(s string) (*eagle.Library, *eagle.Package, error) {
	name, libName := splitLibName(s)
	for _, l := range e.usedLibrariesNamed(libName) {
		if !libMatches(l, libName) || l.Packages == nil {
			continue
		}
		for _, p := range l.Packages.Packages {
			if strings.EqualFold(p.Name, name) {
				return l, p, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("Package not found: %s", s)
}

// drawingLibrary returns (creating it) the copy of a library inside the
// drawing.
func drawingLibrary(ls **eagle.Libraries, src *eagle.Library) *eagle.Library {
	if *ls == nil {
		*ls = eagle.NewLibraries()
	}
	if l := findLibrary(*ls, src.Name.Or(""), src.Urn); l != nil {
		return l
	}
	l := eagle.NewLibrary()
	l.Name, l.Urn = src.Name, src.Urn
	if src.Description != nil {
		l.Description = eagle.Clone(src.Description)
	}
	(*ls).Libraries = append((*ls).Libraries, l)
	return l
}

// insertOrdered adds a library object to the drawing's copy of its library:
// at the end, as Eagle keeps them in the order they are first used.
func insertOrdered[T any](dst []T, item T, name func(T) string, order []string) []T {
	return append(dst, item)
}

// copyPackage adds a package to the drawing's copy of its library.
func copyPackage(dst, src *eagle.Library, name string) {
	if src.Packages == nil {
		return
	}
	if dst.Packages == nil {
		dst.Packages = eagle.NewPackages()
	}
	for _, p := range dst.Packages.Packages {
		if p.Name == name {
			return
		}
	}
	var order []string
	var found *eagle.Package
	for _, p := range src.Packages.Packages {
		order = append(order, p.Name)
		if p.Name == name {
			found = p
		}
	}
	if found == nil {
		return
	}
	dst.Packages.Packages = insertOrdered(dst.Packages.Packages, eagle.Clone(found),
		func(p *eagle.Package) string { return p.Name }, order)
}

func copySymbol(dst, src *eagle.Library, name string) {
	if src.Symbols == nil {
		return
	}
	if dst.Symbols == nil {
		dst.Symbols = eagle.NewSymbols()
	}
	for _, s := range dst.Symbols.Symbols {
		if s.Name == name {
			return
		}
	}
	var order []string
	var found *eagle.Symbol
	for _, s := range src.Symbols.Symbols {
		order = append(order, s.Name)
		if s.Name == name {
			found = s
		}
	}
	if found == nil {
		return
	}
	dst.Symbols.Symbols = insertOrdered(dst.Symbols.Symbols, eagle.Clone(found),
		func(s *eagle.Symbol) string { return s.Name }, order)
}

// copyDeviceset adds a deviceset with its symbols and packages to the
// drawing's copy of its library. Technologies are stored sorted, as Eagle
// writes them.
func copyDeviceset(dst, src *eagle.Library, ds *eagle.Deviceset) {
	if dst.Devicesets == nil {
		dst.Devicesets = eagle.NewDevicesets()
	}
	for _, x := range dst.Devicesets.Devicesets {
		if x.Name == ds.Name {
			return
		}
	}
	c := eagle.Clone(ds)
	if c.Devices != nil {
		for _, dev := range c.Devices.Devices {
			if dev.Technologies != nil {
				ts := dev.Technologies.Technologies
				sort.SliceStable(ts, func(i, j int) bool { return ts[i].Name < ts[j].Name })
			}
		}
	}
	var order []string
	for _, x := range src.Devicesets.Devicesets {
		order = append(order, x.Name)
	}
	dst.Devicesets.Devicesets = insertOrdered(dst.Devicesets.Devicesets, c,
		func(d *eagle.Deviceset) string { return d.Name }, order)
	if ds.Gates != nil {
		for _, g := range ds.Gates.Gates {
			copySymbol(dst, src, g.Symbol)
		}
	}
	if ds.Devices != nil {
		for _, dev := range ds.Devices.Devices {
			if dev.Package.Set {
				copyPackage(dst, src, dev.Package.V)
			}
		}
	}
	link3d(dst, src)
}

// --- ADD --------------------------------------------------------------------------

type addCmd struct {
	dev     *DeviceRef // schematic
	pkgLib  *eagle.Library
	pkg     *eagle.Package // board
	name    string
	gate    string
	rot     eagle.Rotation
	started bool
	liveState
	liveRot eagle.Rotation // the rotation the preview was made with
}

func (c *addCmd) Param(e *Editor, t command.Token) (bool, error) {
	c.settle(e)
	switch t.Kind {
	case command.String:
		if c.dev == nil && c.pkg == nil {
			return true, c.setDevice(e, t.Text)
		}
		c.name = t.Text
		return true, nil
	case command.Word:
		if r, ok := rotationParam(t); ok && (c.dev != nil || c.pkg != nil) {
			// Eagle's error: an unquoted name like R1 after the device is
			// an orientation of one degree (tools/parity sch-*).
			if e.Kind == Schematic && math.Mod(r.Angle, 90) != 0 {
				return false, errors.New("Non orthogonal orientations can only be used in a board or footprint!")
			}
			c.rot = r
			return true, nil
		}
		if c.dev == nil && c.pkg == nil {
			return true, c.setDevice(e, t.Text)
		}
		if c.dev != nil && c.gate == "" && c.dev.Deviceset.Gates != nil {
			for _, g := range c.dev.Deviceset.Gates.Gates {
				if strings.EqualFold(g.Name, t.Text) {
					c.gate = g.Name
					return true, nil
				}
			}
		}
		if _, err := lookupCommand(t.Text); err == nil {
			return false, nil
		}
		c.name = t.Text
		return true, nil
	}
	return false, nil
}

func (c *addCmd) setDevice(e *Editor, s string) error {
	// A name with wildcards opens the library browser filtered by it.
	if strings.ContainsAny(s, "*?") {
		if dc, ok := e.UI.(interface{ ChooseDeviceMatching(*Editor, string) }); ok {
			dc.ChooseDeviceMatching(e, s)
			c.started = true
			return nil
		}
	}
	switch e.Kind {
	case Schematic:
		d, err := e.FindDevice(s)
		if err != nil {
			return err
		}
		c.dev = &d
	case Board:
		if e.Pair != nil {
			return errBackannotate
		}
		l, p, err := e.FindPackage(s)
		if err != nil {
			return err
		}
		c.pkgLib, c.pkg = l, p
	default:
		return errors.New("ADD: adding symbols to devices is not supported yet")
	}
	return nil
}

// DeviceChooser is implemented by UIs with a library browser; ADD without
// a device name opens it.
type DeviceChooser interface {
	ChooseDevice(e *Editor)
}

func (c *addCmd) Click(e *Editor, cl Click) error {
	c.settle(e)
	if c.dev == nil && c.pkg == nil {
		if dc, ok := e.UI.(DeviceChooser); ok {
			dc.ChooseDevice(e)
			return nil
		}
		return errors.New("ADD: no device given")
	}
	if cl.Right {
		c.rot.Angle = geom.NormDeg(c.rot.Angle + 90)
		return nil
	}
	if err := e.requireDefaultVariant("Add"); err != nil {
		return err
	}
	e.Change()
	if c.pkg != nil {
		e.addElement(c.pkgLib, c.pkg, c.name, c.rot, cl.At)
	} else if err := e.addGate(*c.dev, c.name, c.gate, c.rot, cl.At); err != nil {
		return err
	}
	if e.askedNow() {
		e.abandonChange() // placed again once answered
		return nil
	}
	c.name, c.gate = "", ""
	return nil
}

func (c *addCmd) Cancel(e *Editor) { c.settle(e) }

// AddPlacing reports whether ADD has a part on the mouse (Esc then goes
// back to the library browser).
func (e *Editor) AddPlacing() bool {
	c, ok := e.active.(*addCmd)
	return ok && (c.dev != nil || c.pkg != nil)
}

func (c *addCmd) End(e *Editor) error {
	c.settle(e)
	if c.dev == nil && c.pkg == nil && !c.started {
		if dc, ok := e.UI.(DeviceChooser); ok {
			dc.ChooseDevice(e)
		}
	}
	*c = addCmd{}
	return nil
}

// Middle mirrors the part being added.
func (c *addCmd) Middle(e *Editor) error { c.rot.Mirror = !c.rot.Mirror; return nil }

// partDeviceset returns the drawing's deviceset and device of a part.
func (e *Editor) partDeviceset(p *eagle.Part) (*eagle.Library, *eagle.Deviceset, *eagle.Device) {
	s := e.File.Drawing.Schematic
	lib := findLibrary(s.Libraries, p.Library, p.LibraryUrn)
	if lib == nil || lib.Devicesets == nil {
		return nil, nil, nil
	}
	for _, ds := range lib.Devicesets.Devicesets {
		if ds.Name != p.Deviceset {
			continue
		}
		if ds.Devices != nil {
			for _, dev := range ds.Devices.Devices {
				if dev.Name == p.Device {
					return lib, ds, dev
				}
			}
		}
		return lib, ds, nil
	}
	return nil, nil, nil
}

// placedGates returns the gates of a part placed on any sheet.
func (e *Editor) placedGates(part string) map[string]bool {
	placed := map[string]bool{}
	s := e.File.Drawing.Schematic
	if s.Sheets == nil {
		return placed
	}
	for _, sh := range s.Sheets.Sheets {
		if sh.Instances == nil {
			continue
		}
		for _, in := range sh.Instances.Instances {
			if in.Part == part {
				placed[in.Gate] = true
			}
		}
	}
	return placed
}

// nextGate returns the next gate of a part to place with ADD (addlevel
// next or must), or "".
func nextGate(ds *eagle.Deviceset, placed map[string]bool) string {
	if ds.Gates == nil {
		return ""
	}
	for _, g := range ds.Gates.Gates {
		lvl := g.Addlevel
		if (lvl == "next" || lvl == "must" || lvl == "") && !placed[g.Name] {
			return g.Name
		}
	}
	return ""
}

// addGate places a gate of a device in the schematic: the next free gate of
// the part added last when it is the same device, otherwise the first gate
// of a new part.
func (e *Editor) addGate(d DeviceRef, name, gate string, rot eagle.Rotation, at geom.Pt) error {
	s := e.File.Drawing.Schematic
	sh := e.sheet()
	if sh == nil {
		return errors.New("ADD: no sheet")
	}
	e.mergeLayers(d.Lib)
	lib := drawingLibrary(&s.Libraries, d.Lib)
	copyDeviceset(lib, d.Lib, d.Deviceset)
	var part *eagle.Part
	if name == "" && e.lastAdd != "" {
		if p := e.partByName(e.lastAdd); p != nil && p.Library == d.Lib.Name.Or("") &&
			p.Deviceset == d.Deviceset.Name && p.Device == d.Device.Name && p.Technology == d.Tech {
			if g := nextGate(d.Deviceset, e.placedGates(p.Name)); g != "" {
				part = p
				if gate == "" {
					gate = g
				}
			}
		}
	}
	if part == nil {
		if name == "" {
			prefix := d.Deviceset.Prefix
			if prefix == "" {
				prefix = "U$"
			}
			name = e.nextName(upper(prefix))
		} else {
			name = upper(name)
			if e.partByName(name) != nil {
				return fmt.Errorf("ADD: part %s already exists", name)
			}
		}
		part = eagle.NewPart()
		part.Name = name
		part.Library = d.Lib.Name.Or("")
		part.LibraryUrn = d.Lib.Urn
		part.Deviceset = d.Deviceset.Name
		part.Device = d.Device.Name
		part.Technology = d.Tech
		if s.Parts == nil {
			s.Parts = eagle.NewParts()
		}
		s.Parts.Parts = append(s.Parts.Parts, part)
		if gate == "" {
			gate = nextGate(d.Deviceset, nil)
			if gate == "" && d.Deviceset.Gates != nil && len(d.Deviceset.Gates.Gates) > 0 {
				gate = d.Deviceset.Gates.Gates[0].Name
			}
		}
	}
	e.lastAdd = part.Name
	return e.placeGate(part, gate, rot, at)
}

// placeGate adds an instance of a part's gate at a position, with its
// name and value texts smashed as Eagle's ADD does.
func (e *Editor) placeGate(part *eagle.Part, gate string, rot eagle.Rotation, at geom.Pt) error {
	sh := e.sheet()
	lib, ds, _ := e.partDeviceset(part)
	if ds == nil || ds.Gates == nil {
		return fmt.Errorf("deviceset of %s not found", part.Name)
	}
	var g *eagle.Gate
	for _, x := range ds.Gates.Gates {
		if strings.EqualFold(x.Name, gate) {
			g = x
		}
	}
	if g == nil {
		return fmt.Errorf("gate %s not found in %s", gate, part.Name)
	}
	if e.placedGates(part.Name)[g.Name] {
		return fmt.Errorf("gate %s of %s is already placed", g.Name, part.Name)
	}
	var sym *eagle.Symbol
	if lib.Symbols != nil {
		for _, s := range lib.Symbols.Symbols {
			if s.Name == g.Symbol {
				sym = s
			}
		}
	}
	in := eagle.NewInstance()
	in.Part, in.Gate = part.Name, g.Name
	in.X, in.Y = coord(at.X), coord(at.Y)
	in.Rot = eagle.Rotation{Mirror: rot.Mirror, Spin: rot.Spin, Angle: rot.Angle}
	in.Smashed = true
	if sym != nil {
		t := geom.Placement(at.X, at.Y, rot.Mirror, rot.Angle)
		in.Attributes = scene.SmashTexts(sym.Items, t)
	}
	if sh.Instances == nil {
		sh.Instances = eagle.NewInstances()
	}
	sh.Instances.Instances = append(sh.Instances.Instances, in)
	e.connectPins(in)
	return nil
}

// addElement places a package in the board.
func (e *Editor) addElement(src *eagle.Library, pkg *eagle.Package, name string, rot eagle.Rotation, at geom.Pt) {
	b := e.File.Drawing.Board
	e.mergeLayers(src)
	lib := drawingLibrary(&b.Libraries, src)
	copyPackage(lib, src, pkg.Name)
	if name == "" {
		name = e.nextName("E$")
	}
	el := eagle.NewElement()
	el.Name = upper(name)
	el.Library, el.LibraryUrn = src.Name.Or(""), src.Urn
	el.Package = pkg.Name
	el.X, el.Y = coord(at.X), coord(at.Y)
	el.Rot = rot
	el.Smashed = true
	t := geom.Placement(at.X, at.Y, rot.Mirror, rot.Angle)
	el.Attributes = scene.SmashTexts(pkg.Items, t)
	if b.Elements == nil {
		b.Elements = eagle.NewElements()
	}
	b.Elements.Elements = append(b.Elements.Elements, el)
}

// --- INVOKE ---------------------------------------------------------------------

type invokeCmd struct {
	part string
	gate string
	rot  eagle.Rotation
}

func (c *invokeCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	if r, ok := rotationParam(t); ok && t.Kind == command.Word && c.part != "" {
		c.rot = r
		return true, nil
	}
	if c.part == "" {
		if e.partByName(t.Text) == nil {
			return true, fmt.Errorf("INVOKE: part %s not found", t.Text)
		}
		c.part = upper(t.Text)
		return true, nil
	}
	if c.gate == "" {
		c.gate = t.Text
		return true, nil
	}
	return false, nil
}

// GateChooser is implemented by UIs that ask which gate INVOKE places, as
// Eagle's popup dialog does; the choice is given to INVOKE as the gate
// name (InvokeGate).
type GateChooser interface {
	ChooseGate(e *Editor, part string, gates []GateInfo)
}

// GateInfo describes a gate of a part for the INVOKE dialog.
type GateInfo struct {
	Name, Symbol, Addlevel string
	Swaplevel              int
	Sheet                  int     // the sheet it is placed on (1-based), or 0
	At                     geom.Pt // where it is placed
}

// PartGates lists a part's gates and where they are placed.
func (e *Editor) PartGates(part string) []GateInfo {
	p := e.partByName(part)
	if p == nil {
		return nil
	}
	_, ds, _ := e.partDeviceset(p)
	if ds == nil || ds.Gates == nil {
		return nil
	}
	sheet := map[string]int{}
	at := map[string]geom.Pt{}
	if s := e.File.Drawing.Schematic; s.Sheets != nil {
		for i, sh := range s.Sheets.Sheets {
			if sh.Instances == nil {
				continue
			}
			for _, in := range sh.Instances.Instances {
				if in.Part == p.Name {
					sheet[in.Gate] = i + 1
					at[in.Gate] = pt(in.X, in.Y)
				}
			}
		}
	}
	var out []GateInfo
	for _, g := range ds.Gates.Gates {
		lvl := g.Addlevel
		if lvl == "" {
			lvl = "next"
		}
		out = append(out, GateInfo{Name: g.Name, Symbol: g.Symbol, Addlevel: lvl, Swaplevel: g.Swaplevel,
			Sheet: sheet[g.Name], At: at[g.Name]})
	}
	return out
}

// PartDevice is a part's device name (for the INVOKE dialog's title).
func (e *Editor) PartDevice(part string) string {
	if p := e.partByName(part); p != nil {
		return p.Device
	}
	return ""
}

// InvokeGate gives the active INVOKE the gate chosen in the UI's dialog.
func (e *Editor) InvokeGate(gate string) {
	if c, ok := e.active.(*invokeCmd); ok && c.part != "" {
		c.gate = gate
	}
}

func (c *invokeCmd) Click(e *Editor, cl Click) error {
	if c.part == "" {
		// Clicking a placed gate selects its part; the UI asks which gate
		// to invoke (without one, the next unplaced gate is invoked).
		h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RInstance })
		if !ok {
			return nil
		}
		c.part = h.Obj.(*eagle.Instance).Part
		if gs := e.PartGates(c.part); len(gs) == 1 {
			part := c.part
			c.part = ""
			return fmt.Errorf("Part has only 1 gate: %s", part)
		}
		if gc, ok := e.UI.(GateChooser); ok && c.gate == "" {
			gc.ChooseGate(e, c.part, e.PartGates(c.part))
		}
		return nil
	}
	if cl.Right {
		c.rot.Angle = geom.NormDeg(c.rot.Angle + 90)
		return nil
	}
	p := e.partByName(c.part)
	if p == nil {
		return fmt.Errorf("INVOKE: part %s not found", c.part)
	}
	gate := c.gate
	if gate == "" {
		_, ds, _ := e.partDeviceset(p)
		placed := e.placedGates(p.Name)
		if ds != nil && ds.Gates != nil {
			for _, g := range ds.Gates.Gates {
				if !placed[g.Name] {
					gate = g.Name
					break
				}
			}
		}
		if gate == "" {
			return fmt.Errorf("INVOKE: all gates of %s are placed", p.Name)
		}
	}
	e.Change()
	err := e.placeGate(p, gate, c.rot, cl.At)
	if e.askedNow() {
		e.abandonChange() // placed again once answered
		return nil
	}
	*c = invokeCmd{}
	return err
}

func (c *invokeCmd) End(e *Editor) error { *c = invokeCmd{}; return nil }

// Cancel drops the part clicked (Esc, or Cancel in the dialog): INVOKE
// waits for a gate to be clicked again.
func (c *invokeCmd) Cancel(e *Editor) { c.part, c.gate = "", "" }

// Middle mirrors the gate being invoked.
func (c *invokeCmd) Middle(e *Editor) error { c.rot.Mirror = !c.rot.Mirror; return nil }

// mergeLayers adds the layers of a library file that the drawing lacks, as
// Eagle does when it copies library objects into a drawing. Layers of the
// other editor (board layers below 88 in a schematic, schematic layers
// 88-99 in a board) are added hidden and inactive; others keep the
// library's settings.
func (e *Editor) mergeLayers(src *eagle.Library) {
	from := libLayers[src]
	d := e.File.Drawing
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
	for _, l := range from.Layers {
		if have[l.Number] {
			continue
		}
		n := eagle.Clone(l)
		other := ((e.Kind == Schematic || e.Kind == Library) && l.Number < 88) || (e.Kind == Board && l.Number >= 88 && l.Number <= 99)
		if other {
			n.Visible, n.Active = false, false
		}
		i := sort.Search(len(d.Layers.Layers), func(i int) bool { return d.Layers.Layers[i].Number > l.Number })
		d.Layers.Layers = append(d.Layers.Layers, nil)
		copy(d.Layers.Layers[i+1:], d.Layers.Layers[i:])
		d.Layers.Layers[i] = n
	}
}

// LibraryDevices lists the devices of a library by full name, with their
// device references, in library order.
func LibraryDevices(l *eagle.Library) []DeviceRef {
	var out []DeviceRef
	if l.Devicesets == nil {
		return nil
	}
	for _, ds := range l.Devicesets.Devicesets {
		if ds.Devices == nil {
			continue
		}
		for _, dev := range ds.Devices.Devices {
			for _, t := range technologies(dev) {
				out = append(out, DeviceRef{l, ds, dev, t})
			}
		}
	}
	return out
}
