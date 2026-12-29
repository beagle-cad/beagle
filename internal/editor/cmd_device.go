package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
)

// Device editing: gates (ADD), PREFIX, VALUE ON|OFF, PACKAGE variants,
// CONNECT, TECHNOLOGY and ATTRIBUTE. As in Eagle, PACKAGE selects the
// current variant (CONNECT deselects it) and TECHNOLOGY the current
// technology.

func init() {
	register("PREFIX", func(e *Editor) Command { return &prefixCmd{} })
	register("PACKAGE", func(e *Editor) Command { return &packageCmd{} })
	register("CONNECT", func(e *Editor) Command { return &connectCmd{} })
	register("TECHNOLOGY", func(e *Editor) Command { return &technologyCmd{} })
}

// deviceState is the current variant and technology of the device editor.
type deviceState struct {
	variant    string
	selected   bool // variant was chosen with PACKAGE
	deselected bool // CONNECT ended the selection
	tech       string
}

func (e *Editor) deviceMode() bool { return e.Kind == Library && e.LibKind == "deviceset" }

func (e *Editor) libDeviceset() *eagle.Deviceset {
	l := e.library()
	if l == nil || l.Devicesets == nil || e.LibKind != "deviceset" {
		return nil
	}
	for _, d := range l.Devicesets.Devicesets {
		if d.Name == e.LibObject {
			return d
		}
	}
	return nil
}

// ensureDevice gives a deviceset its first (unnamed, packageless) device.
func ensureDevice(ds *eagle.Deviceset) {
	if ds.Devices == nil {
		ds.Devices = eagle.NewDevices()
	}
	if len(ds.Devices.Devices) == 0 {
		ds.Devices.Devices = append(ds.Devices.Devices, newDevice(""))
	}
}

func newDevice(name string) *eagle.Device {
	d := eagle.NewDevice()
	d.Name = name
	d.Technologies = eagle.NewTechnologies()
	t := eagle.NewTechnology()
	d.Technologies.Technologies = append(d.Technologies.Technologies, t)
	return d
}

// currentDevice returns the variant the device commands work on.
func (e *Editor) currentDevice(cmd string) (*eagle.Device, error) {
	ds := e.libDeviceset()
	if ds == nil {
		return nil, fmt.Errorf("%s: only in a device", cmd)
	}
	ensureDevice(ds)
	st := &e.dev
	if st.deselected {
		// A device set with a single variant has nothing to select: Eagle
		// goes on with it (tools/parity lbr-device).
		if len(ds.Devices.Devices) == 1 {
			return ds.Devices.Devices[0], nil
		}
		return nil, errors.New("Use the PACKAGE command to select a package variant first!")
	}
	if !st.selected {
		return ds.Devices.Devices[0], nil
	}
	for _, d := range ds.Devices.Devices {
		if d.Name == st.variant {
			return d, nil
		}
	}
	return nil, errors.New("Use the PACKAGE command to select a package variant first!")
}

// --- ADD (gates) -------------------------------------------------------------

// addGateCmd is ADD in the device editor: ADD symbol ['name'] [addlevel]
// [swaplevel] •..
type addGateCmd struct {
	symbol, name string
}

var addlevels = []string{"NEXT", "MUST", "CAN", "ALWAYS", "REQUEST"}

func (c *addGateCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	if c.symbol == "" {
		if !e.symbolExists(t.Text) {
			return true, fmt.Errorf("ADD: symbol %s not found", t.Text)
		}
		c.symbol = t.Text
		return true, nil
	}
	if t.Kind == command.String {
		c.name = t.Text
		return true, nil
	}
	if n, err := strconv.Atoi(t.Text); err == nil {
		e.Params.GateSwap = n
		return true, nil
	}
	if _, ok := rotationParam(t); ok {
		return true, nil // gates have no orientation
	}
	if w, err := command.Match(t.Text, addlevels); err == nil {
		e.Params.GateAdd = strings.ToLower(w)
		return true, nil
	}
	return false, nil
}

func (e *Editor) symbolExists(name string) bool {
	l := e.library()
	if l == nil || l.Symbols == nil {
		return false
	}
	for _, s := range l.Symbols.Symbols {
		if strings.EqualFold(s.Name, name) {
			return true
		}
	}
	return false
}

func (c *addGateCmd) Click(e *Editor, cl Click) error {
	ds := e.libDeviceset()
	if ds == nil || c.symbol == "" {
		return nil
	}
	e.Change()
	if ds.Gates == nil {
		ds.Gates = eagle.NewGates()
	}
	exists := func(n string) bool {
		for _, g := range ds.Gates.Gates {
			if strings.EqualFold(g.Name, n) {
				return true
			}
		}
		return false
	}
	g := eagle.NewGate()
	name := c.name
	if name == "" && e.Params.lastGate == "" {
		name = "G$1"
		for exists(name) {
			name = nextName(name)
		}
	}
	g.Name = e.uniqueName(name, &e.Params.lastGate, exists)
	for _, s := range e.library().Symbols.Symbols {
		if strings.EqualFold(s.Name, c.symbol) {
			g.Symbol = s.Name
		}
	}
	g.X, g.Y = coord(cl.At.X), coord(cl.At.Y)
	g.Addlevel = e.Params.GateAdd
	g.Swaplevel = e.Params.GateSwap
	ds.Gates.Gates = append(ds.Gates.Gates, g)
	ensureDevice(ds)
	c.name = ""
	return nil
}

func (c *addGateCmd) End(e *Editor) error {
	*c = addGateCmd{}
	return nil
}

// deleteGate removes a gate and its connects.
func (e *Editor) deleteGate(ds *eagle.Deviceset, g *eagle.Gate) {
	gs := ds.Gates.Gates[:0]
	for _, x := range ds.Gates.Gates {
		if x != g {
			gs = append(gs, x)
		}
	}
	ds.Gates.Gates = gs
	if ds.Devices == nil {
		return
	}
	for _, d := range ds.Devices.Devices {
		if d.Connects == nil {
			continue
		}
		cs := d.Connects.Connects[:0]
		for _, c := range d.Connects.Connects {
			if c.Gate != g.Name {
				cs = append(cs, c)
			}
		}
		d.Connects.Connects = cs
		if len(cs) == 0 {
			d.Connects = nil
		}
	}
}

// renameGate renames a gate and its connects.
func (e *Editor) renameGate(ds *eagle.Deviceset, g *eagle.Gate, name string) error {
	for _, x := range ds.Gates.Gates {
		if x != g && strings.EqualFold(x.Name, name) {
			return fmt.Errorf("NAME: gate %s already exists", name)
		}
	}
	if ds.Devices != nil {
		for _, d := range ds.Devices.Devices {
			if d.Connects == nil {
				continue
			}
			for _, c := range d.Connects.Connects {
				if c.Gate == g.Name {
					c.Gate = name
				}
			}
			sortConnects(d)
		}
	}
	g.Name = name
	return nil
}

// --- PREFIX ------------------------------------------------------------------

type prefixCmd struct{ prefix *string }

func (c *prefixCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	s := t.Text
	c.prefix = &s
	return true, nil
}

func (c *prefixCmd) Click(e *Editor, cl Click) error { return nil }

func (c *prefixCmd) End(e *Editor) error {
	p := c.prefix
	c.prefix = nil
	if m := e.curModule(); m != nil && e.Kind == Schematic {
		// In a module's sheet PREFIX sets the module's prefix.
		if p != nil {
			e.Change()
			m.Prefix = upper(*p)
		}
		return nil
	}
	ds := e.libDeviceset()
	if ds == nil {
		return errors.New("PREFIX: only in a device")
	}
	if p == nil {
		return nil
	}
	e.Change()
	ds.Prefix = upper(*p)
	return nil
}

// --- VALUE ON|OFF ------------------------------------------------------------

type devValueCmd struct{ v *bool }

func (c *devValueCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word {
		return false, nil
	}
	w, err := command.Match(t.Text, []string{"ON", "OFF"})
	if err != nil {
		return true, fmt.Errorf("VALUE: ON or OFF expected")
	}
	v := w == "ON"
	c.v = &v
	return true, nil
}

func (c *devValueCmd) Click(e *Editor, cl Click) error { return nil }

func (c *devValueCmd) End(e *Editor) error {
	v := c.v
	c.v = nil
	if ds := e.libDeviceset(); ds != nil && v != nil {
		e.Change()
		ds.Uservalue = *v
	}
	return nil
}

// --- PACKAGE -----------------------------------------------------------------

// LibDialogs is implemented by UIs with Eagle's device editor dialogs:
// TECHNOLOGY, PACKAGE and ATTRIBUTE without parameters open them.
type LibDialogs interface {
	ShowTechnologies()
	ShowPackageVariant()
	ShowAttributes()
}

// LibraryTechnologies are the technologies of all the library's devices,
// sorted (the empty name first), for the Technologies dialog.
func (e *Editor) LibraryTechnologies() []string {
	seen := map[string]bool{}
	var out []string
	if lib := e.library(); lib != nil && lib.Devicesets != nil {
		for _, ds := range lib.Devicesets.Devicesets {
			if ds.Devices == nil {
				continue
			}
			for _, d := range ds.Devices.Devices {
				if d.Technologies == nil {
					continue
				}
				for _, t := range d.Technologies.Technologies {
					if !seen[t.Name] {
						seen[t.Name] = true
						out = append(out, t.Name)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// CurrentDevice is the edited device's current package variant.
func (e *Editor) CurrentDevice() (*eagle.Device, error) { return e.currentDevice("") }

// packageCmd is PACKAGE [package[@library] variant], PACKAGE variant
// (select), PACKAGE -old new (rename) and PACKAGE -variant (delete).
type packageCmd struct{ args []string }

func (c *packageCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.args = append(c.args, t.Text)
	return true, nil
}

func (c *packageCmd) Click(e *Editor, cl Click) error { return nil }

func (c *packageCmd) End(e *Editor) error {
	args := c.args
	c.args = nil
	ds := e.libDeviceset()
	if ds == nil {
		if e.Kind == Library {
			return errors.New("PACKAGE: only in a device")
		}
		return errors.New("PACKAGE: use CHANGE PACKAGE in a drawing")
	}
	if len(args) == 0 {
		// Eagle's "Create new package variant" dialog.
		if u, ok := e.UI.(LibDialogs); ok {
			u.ShowPackageVariant()
		}
		return nil
	}
	ensureDevice(ds)
	find := func(v string) *eagle.Device {
		for _, d := range ds.Devices.Devices {
			if strings.EqualFold(d.Name, v) {
				return d
			}
		}
		return nil
	}
	if old, ok := strings.CutPrefix(args[0], "-"); ok {
		d := find(old)
		if d == nil {
			return fmt.Errorf("PACKAGE: variant %s not found", old)
		}
		e.Change()
		if len(args) > 1 {
			d.Name = upper(args[1])
			return nil
		}
		ds.Devices.Devices = removeDevice(ds.Devices.Devices, d)
		return nil
	}
	if len(args) == 1 {
		if d := find(args[0]); d != nil {
			e.dev.variant, e.dev.selected, e.dev.deselected = d.Name, true, false
			return nil
		}
	}
	pkg, err := e.packageForVariant(args[0])
	if err != nil {
		return err
	}
	variant := ""
	if len(args) > 1 {
		variant = upper(args[1])
	}
	e.Change()
	devs := ds.Devices.Devices
	if d := find(variant); d != nil {
		d.Package = eagle.Some(pkg)
	} else if len(devs) == 1 && !devs[0].Package.Set && devs[0].Name == "" {
		// The first variant takes over the packageless device.
		devs[0].Name, devs[0].Package = variant, eagle.Some(pkg)
	} else {
		d := newDevice(variant)
		d.Package = eagle.Some(pkg)
		ds.Devices.Devices = append(devs, d)
	}
	e.dev = deviceState{variant: variant, selected: true}
	return nil
}

func removeDevice(ds []*eagle.Device, d *eagle.Device) []*eagle.Device {
	out := ds[:0]
	for _, x := range ds {
		if x != d {
			out = append(out, x)
		}
	}
	return out
}

// packageForVariant finds a package in the library, or copies it from
// another library ("name@library").
func (e *Editor) packageForVariant(spec string) (string, error) {
	name, lib, fromLib := strings.Cut(spec, "@")
	l := e.library()
	if l.Packages != nil {
		for _, p := range l.Packages.Packages {
			if strings.EqualFold(p.Name, name) && !fromLib {
				return p.Name, nil
			}
		}
	}
	if !fromLib {
		return "", fmt.Errorf("PACKAGE: package %s not found", name)
	}
	if filepath.Ext(lib) == "" {
		lib += ".lbr"
	}
	path := e.settings().findLibraryFile(lib)
	if _, err := os.Stat(path); err != nil && e.Path != "" {
		path = filepath.Join(filepath.Dir(e.Path), lib)
	}
	src, err := LoadLibrary(path)
	if err != nil {
		return "", fmt.Errorf("PACKAGE: %v", err)
	}
	if src.Packages != nil {
		for _, p := range src.Packages.Packages {
			if strings.EqualFold(p.Name, name) {
				e.copyPackageInto(src, p)
				return p.Name, nil
			}
		}
	}
	return "", fmt.Errorf("PACKAGE: package %s not found in %s", name, lib)
}

// --- CONNECT -----------------------------------------------------------------

// connectCmd is CONNECT [ALL|ANY] [gate.]pin pad.. [[gate.]pin pad..]..
type connectCmd struct {
	route string
	args  []string
}

func (c *connectCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	if len(c.args) == 0 && t.Kind == command.Word {
		if w, err := command.Match(t.Text, []string{"ALL", "ANY"}); err == nil {
			c.route = strings.ToLower(w)
			return true, nil
		}
	}
	c.args = append(c.args, t.Text)
	return true, nil
}

func (c *connectCmd) Click(e *Editor, cl Click) error { return nil }

func (c *connectCmd) End(e *Editor) error {
	args, route := c.args, c.route
	*c = connectCmd{}
	if len(args) == 0 {
		if u, ok := e.UI.(ConnectUI); ok {
			u.ShowConnect(e)
		}
		return nil
	}
	ds := e.libDeviceset()
	dev, err := e.currentDevice("CONNECT")
	if err != nil {
		return err
	}
	if !dev.Package.Set {
		return errors.New("CONNECT: the variant has no package")
	}
	pads := e.packagePads(dev.Package.V)
	type conn struct{ gate, pin string }
	var order []conn
	padsOf := map[conn][]string{}
	// Arguments are pairs of a pin and its pads (several pads in one
	// quoted parameter).
	for i := 0; i < len(args); i += 2 {
		g, p, ok := e.parsePinRef(ds, args[i])
		if !ok {
			return fmt.Errorf("Unknown gate/pin: %s", args[i])
		}
		if i+1 >= len(args) {
			return fmt.Errorf("CONNECT: no pad for %s", args[i])
		}
		k := conn{g, p}
		if _, seen := padsOf[k]; !seen {
			order = append(order, k)
		}
		padsOf[k] = nil
		for _, a := range strings.Fields(args[i+1]) {
			pad, ok := pads[strings.ToUpper(a)]
			if !ok {
				return fmt.Errorf("Unknown pad: %s", a)
			}
			padsOf[k] = append(padsOf[k], pad)
		}
	}
	e.Change()
	if dev.Connects == nil {
		dev.Connects = eagle.NewConnects()
	}
	for _, k := range order {
		// Pads used elsewhere move to this pin.
		cs := dev.Connects.Connects[:0]
		for _, x := range dev.Connects.Connects {
			if x.Gate == k.gate && x.Pin == k.pin {
				continue
			}
			var keep []string
			for _, p := range strings.Fields(x.Pad) {
				if !slices.Contains(padsOf[k], p) {
					keep = append(keep, p)
				}
			}
			if len(keep) == 0 {
				continue
			}
			x.Pad = strings.Join(keep, " ")
			cs = append(cs, x)
		}
		dev.Connects.Connects = cs
		if len(padsOf[k]) == 0 {
			continue
		}
		n := eagle.NewConnect()
		n.Gate, n.Pin, n.Pad = k.gate, k.pin, strings.Join(padsOf[k], " ")
		if route != "" && len(padsOf[k]) > 1 {
			n.Route = route
		}
		dev.Connects.Connects = append(dev.Connects.Connects, n)
	}
	if len(dev.Connects.Connects) == 0 {
		dev.Connects = nil
	}
	sortConnects(dev)
	e.dev.deselected = true
	return nil
}

// ConnectUI is implemented by UIs with a connect dialog (CONNECT without
// parameters).
type ConnectUI interface {
	ShowConnect(e *Editor)
}

// parsePinRef resolves "gate.pin" or a pin name unique among the gates.
func (e *Editor) parsePinRef(ds *eagle.Deviceset, s string) (gate, pin string, ok bool) {
	if ds == nil || ds.Gates == nil {
		return "", "", false
	}
	if g, p, dot := strings.Cut(s, "."); dot {
		for _, x := range ds.Gates.Gates {
			if strings.EqualFold(x.Name, g) {
				if name, found := e.symbolPin(x.Symbol, p); found {
					return x.Name, name, true
				}
			}
		}
		return "", "", false
	}
	for _, x := range ds.Gates.Gates {
		if name, found := e.symbolPin(x.Symbol, s); found {
			if gate != "" {
				return "", "", false // ambiguous
			}
			gate, pin = x.Name, name
		}
	}
	return gate, pin, gate != ""
}

func (e *Editor) symbolPin(symbol, pin string) (string, bool) {
	l := e.library()
	if l.Symbols == nil {
		return "", false
	}
	for _, s := range l.Symbols.Symbols {
		if s.Name != symbol {
			continue
		}
		for _, it := range s.Items {
			if p, ok := it.(*eagle.Pin); ok && strings.EqualFold(p.Name, pin) {
				return p.Name, true
			}
		}
	}
	return "", false
}

// packagePads returns a package's pad and SMD names by upper-case name.
func (e *Editor) packagePads(name string) map[string]string {
	out := map[string]string{}
	l := e.library()
	if l.Packages == nil {
		return out
	}
	for _, p := range l.Packages.Packages {
		if p.Name != name {
			continue
		}
		for _, it := range p.Items {
			switch o := it.(type) {
			case *eagle.Pad:
				out[strings.ToUpper(o.Name)] = o.Name
			case *eagle.Smd:
				out[strings.ToUpper(o.Name)] = o.Name
			}
		}
	}
	return out
}

// --- TECHNOLOGY --------------------------------------------------------------

// technologyCmd is TECHNOLOGY name.. and TECHNOLOGY -name.. for the
// current variant.
type technologyCmd struct {
	args    []string
	clicked bool // used on a part in a drawing (End does nothing more)
}

func (c *technologyCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.args = append(c.args, t.Text)
	return true, nil
}

// Click: in a schematic or board TECHNOLOGY is CHANGE TECHNOLOGY on the part
// clicked (Eagle's prompt "Left-click on object to change Technology").
func (c *technologyCmd) Click(e *Editor, cl Click) error {
	if e.libDeviceset() != nil || (e.Kind != Schematic && e.Kind != Board) {
		return nil
	}
	tech := ""
	if len(c.args) > 0 {
		tech = c.args[0]
	}
	c.clicked = true
	return e.changePartAt(cl, "TECHNOLOGY", tech)
}

func (c *technologyCmd) End(e *Editor) error {
	args := c.args
	c.args = nil
	if c.clicked || (e.libDeviceset() == nil && (e.Kind == Schematic || e.Kind == Board)) {
		c.clicked = false
		return nil
	}
	if len(args) == 0 {
		// Eagle's "Technologies of" dialog.
		if u, ok := e.UI.(LibDialogs); ok && e.libDeviceset() != nil {
			u.ShowTechnologies()
		}
		return nil
	}
	dev, err := e.currentDevice("TECHNOLOGY")
	if err != nil {
		return err
	}
	e.Change()
	if dev.Technologies == nil {
		dev.Technologies = eagle.NewTechnologies()
	}
	ts := dev.Technologies
	for _, a := range args {
		if n, ok := strings.CutPrefix(a, "-"); ok {
			n = upper(n)
			out := ts.Technologies[:0]
			for _, t := range ts.Technologies {
				if n != "*" && t.Name != n {
					out = append(out, t)
				}
			}
			ts.Technologies = out
			continue
		}
		n := upper(a)
		found := false
		for _, t := range ts.Technologies {
			found = found || t.Name == n
		}
		if !found {
			t := eagle.NewTechnology()
			t.Name = n
			// A new technology has the variant's attributes, empty.
			if len(ts.Technologies) > 0 {
				for _, a := range ts.Technologies[0].Attributes {
					c := eagle.Clone(a)
					c.Value = eagle.Some("")
					t.Attributes = append(t.Attributes, c)
				}
			}
			ts.Technologies = append(ts.Technologies, t)
		}
		e.dev.tech = n
	}
	sort.SliceStable(ts.Technologies, func(i, j int) bool { return ts.Technologies[i].Name < ts.Technologies[j].Name })
	return nil
}

// --- ATTRIBUTE ---------------------------------------------------------------

// devAttributeCmd is ATTRIBUTE name 'value' [CONSTANT|VARIABLE] and
// ATTRIBUTE name DELETE in the device editor: the value goes to the
// current technology; the variant's other technologies get the attribute
// with an empty value.
type devAttributeCmd struct {
	args     []string
	constant bool
	given    bool // CONSTANT or VARIABLE given
	del      bool
}

func (c *devAttributeCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && len(c.args) >= 1 {
		if w, err := command.Match(t.Text, []string{"CONSTANT", "VARIABLE", "DELETE"}); err == nil {
			switch w {
			case "CONSTANT":
				c.constant, c.given = true, true
			case "VARIABLE":
				c.given = true
			case "DELETE":
				c.del = true
			}
			return true, nil
		}
	}
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	if len(c.args) == 0 && t.Kind == command.Word && strings.ContainsAny(t.Text, "*?") {
		return true, errors.New("Invalid character in attribute name.")
	}
	c.args = append(c.args, t.Text)
	return true, nil
}

func (c *devAttributeCmd) Click(e *Editor, cl Click) error { return nil }

func (c *devAttributeCmd) End(e *Editor) error {
	args, constant, given, del := c.args, c.constant, c.given, c.del
	*c = devAttributeCmd{}
	if len(args) == 0 {
		// Eagle's "Attributes of" dialog.
		if u, ok := e.UI.(LibDialogs); ok && e.libDeviceset() != nil {
			u.ShowAttributes()
		}
		return nil
	}
	dev, err := e.currentDevice("ATTRIBUTE")
	if err != nil {
		return err
	}
	name := upper(args[0])
	e.Change()
	for _, t := range dev.Technologies.Technologies {
		var a *eagle.Attribute
		for _, x := range t.Attributes {
			if x.Name == name {
				a = x
			}
		}
		if del {
			if a != nil {
				t.Attributes = removeAttr(t.Attributes, a)
			}
			continue
		}
		isNew := a == nil
		if isNew {
			a = eagle.NewAttribute()
			a.Name = name
			a.Value = eagle.Some("")
			t.Attributes = append(t.Attributes, a)
			sort.SliceStable(t.Attributes, func(i, j int) bool { return t.Attributes[i].Name < t.Attributes[j].Name })
		}
		// A new attribute is variable unless CONSTANT is given; one there
		// already keeps its kind unless one is given (tools/parity
		// synth-lbr-synth-edit: MPN, constant, given a new value).
		switch {
		case given && constant, !given && !isNew && !a.Constant.Set:
			a.Constant = eagle.Opt[bool]{}
		case given || isNew:
			a.Constant = eagle.Some(false)
		}
		if t.Name == e.dev.tech && len(args) > 1 {
			a.Value = eagle.Some(args[1])
		}
	}
	return nil
}

// copyPackageInto copies a package from another library into the edited
// one (replacing one of the same name) with the layers it uses.
func (e *Editor) copyPackageInto(src *eagle.Library, p *eagle.Package) {
	l := e.library()
	if l.Packages == nil {
		l.Packages = eagle.NewPackages()
	}
	c := eagle.Clone(p)
	for i, x := range l.Packages.Packages {
		if strings.EqualFold(x.Name, p.Name) {
			l.Packages.Packages[i] = c
			e.mergeLayers(src)
			return
		}
	}
	l.Packages.Packages = append(l.Packages.Packages, c)
	e.mergeLayers(src)
}

// Deviceset returns the device set being edited (nil outside the device
// editor).
func (e *Editor) Deviceset() *eagle.Deviceset { return e.libDeviceset() }

// CurrentVariant returns the name of the variant the device commands work
// on, and whether there is one.
func (e *Editor) CurrentVariant() (string, bool) {
	ds := e.libDeviceset()
	if ds == nil || e.dev.deselected {
		return "", false
	}
	if e.dev.selected {
		return e.dev.variant, true
	}
	if ds.Devices != nil && len(ds.Devices.Devices) > 0 {
		return ds.Devices.Devices[0].Name, true
	}
	return "", false
}

// SymbolPins lists the pins of a symbol of the edited library.
func (e *Editor) SymbolPins(symbol string) []string {
	var out []string
	if s := findSymbol(e.library(), symbol); s != nil {
		for _, it := range s.Items {
			if p, ok := it.(*eagle.Pin); ok {
				out = append(out, p.Name)
			}
		}
	}
	return out
}

// PackagePads lists the pads and SMDs of a package of the edited library.
func (e *Editor) PackagePads(pkg string) []string {
	var out []string
	if p := findLibPackage(e.library(), pkg); p != nil {
		for _, it := range p.Items {
			switch o := it.(type) {
			case *eagle.Pad:
				out = append(out, o.Name)
			case *eagle.Smd:
				out = append(out, o.Name)
			}
		}
	}
	return out
}

// Connection is a pin and its pads in the CONNECT dialog.
type Connection struct {
	Gate, Pin string
	Pads      []string
}

// SetConnects replaces the connects of a variant (the CONNECT dialog's
// OK), as one undo step.
func (e *Editor) SetConnects(variant string, conns []Connection) {
	ds := e.libDeviceset()
	if ds == nil || ds.Devices == nil {
		return
	}
	for _, d := range ds.Devices.Devices {
		if d.Name != variant {
			continue
		}
		e.Change()
		d.Connects = nil
		for _, c := range conns {
			if len(c.Pads) == 0 {
				continue
			}
			if d.Connects == nil {
				d.Connects = eagle.NewConnects()
			}
			n := eagle.NewConnect()
			n.Gate, n.Pin, n.Pad = c.Gate, c.Pin, strings.Join(c.Pads, " ")
			d.Connects.Connects = append(d.Connects.Connects, n)
		}
		sortConnects(d)
		e.endOp()
	}
}

// LibDeviceset is the device set being edited in a library (nil: none).
func (e *Editor) LibDeviceset() *eagle.Deviceset {
	if e.Kind != Library || e.LibKind != "deviceset" {
		return nil
	}
	return e.libDeviceset()
}

// CloseLibObject shows the library's table of contents (Library > Table
// of contents): no object is edited.
func (e *Editor) CloseLibObject() {
	e.Cancel()
	e.LibKind, e.LibObject = "", ""
}

// EditingDeviceset reports whether a library editor has a device set open
// (PACKAGE adds a package variant to it).
func (e *Editor) EditingDeviceset() bool { return e.Kind == Library && e.libDeviceset() != nil }
