package editor

import (
	"fmt"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
)

// Property is an editable property of an object, as INFO's Properties
// dialog shows it. Lengths are in the drawing's grid unit.
type Property struct {
	Name     string
	Value    string
	Choices  []string // the values it takes (nil: free text)
	ReadOnly bool
	// Disabled grays the field out in the dialog (Eagle's Ratio of a
	// proportional text); unlike ReadOnly it still takes values (PAINTROLLER).
	Disabled bool
	// Widget is how the dialog edits it: "" a field (a combo with
	// Choices), "xy" two numbers, "check" a checkbox (yes/no).
	Widget string
	// Key tells apart fields with the same label (the Name of an
	// attribute and of its part); "" is Name.
	Key     string
	set     func(e *Editor, v string) error
	command bool // set by a command (its own undo step)
}

// ID identifies a property in the values SetProperties takes.
func (p Property) ID() string {
	if p.Key != "" {
		return p.Key
	}
	return p.Name
}

// PropertiesUI is implemented by UIs that show INFO's Properties dialog.
type PropertiesUI interface {
	ShowProperties(e *Editor, r Ref)
}

var (
	wireStyles      = []string{"continuous", "longdash", "shortdash", "dashdot"}
	wireCaps        = []string{"round", "flat"}
	fonts           = []string{"vector", "proportional", "fixed"}
	aligns          = []string{"bottom-left", "bottom-center", "bottom-right", "center-left", "center", "center-right", "top-left", "top-center", "top-right"}
	padShapes       = []string{"square", "round", "octagon", "long", "offset"}
	viaShapes       = []string{"square", "round", "octagon"}
	pourModes       = []string{"solid", "hatch", "cutout"}
	pinDirs         = []string{"nc", "in", "out", "io", "oc", "pwr", "pas", "hiz", "sup"}
	pinFuncs        = []string{"none", "dot", "clk", "dotclk"}
	propPinLengths  = []string{"point", "short", "middle", "long"}
	propPinVisibles = []string{"off", "pad", "pin", "both"}
	yesNo           = []string{"yes", "no"}
)

// length formats a coordinate in the grid unit.
func (e *Editor) length(c eagle.Coord) string {
	n, err := command.ParseNumber("1")
	if err != nil {
		return c.String()
	}
	per := e.ToMM(n) // mm per unit
	return formatNumber(c.MM() / per)
}

// parseLength reads a length in the grid unit (or with a unit suffix).
func (e *Editor) parseLength(s string) (eagle.Coord, error) {
	n, err := command.ParseNumber(strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("bad length %q", s)
	}
	return coord(e.ToMM(n)), nil
}

// Properties lists the editable properties of an object.
func (e *Editor) Properties(r Ref) []Property {
	if ps, ok := e.eagleProperties(r); ok {
		return ps
	}
	var ps []Property
	add := func(name, value string, choices []string, set func(e *Editor, v string) error) {
		ps = append(ps, Property{Name: name, Value: value, Choices: choices, ReadOnly: set == nil, set: set})
	}
	length := func(name string, p *eagle.Coord) {
		add(name, e.length(*p), nil, func(e *Editor, v string) error {
			c, err := e.parseLength(v)
			if err == nil {
				*p = c
			}
			return err
		})
	}
	integer := func(name string, p *int, lo, hi int) {
		add(name, strconv.Itoa(*p), nil, func(e *Editor, v string) error {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || n < lo || n > hi {
				return fmt.Errorf("%s: %q is not a number from %d to %d", name, v, lo, hi)
			}
			*p = n
			return nil
		})
	}
	choice := func(name string, p *string, choices []string) {
		add(name, *p, choices, func(e *Editor, v string) error { *p = v; return nil })
	}
	flag := func(name string, p *bool) {
		add(name, map[bool]string{true: "yes", false: "no"}[*p], yesNo, func(e *Editor, v string) error { *p = v == "yes"; return nil })
	}
	text := func(name string, p *string) {
		add(name, *p, nil, func(e *Editor, v string) error { *p = v; return nil })
	}
	rot := func(name string, p *eagle.Rotation) {
		add(name, p.String(), nil, func(e *Editor, v string) error {
			r, err := eagle.ParseRotation(strings.ToUpper(strings.TrimSpace(v)))
			if err == nil {
				*p = r
			}
			return err
		})
	}
	layer := func(p *int) { integer("Layer", p, 1, 255) }
	// Names and values go through NAME and VALUE, which keep a schematic
	// and its board in step.
	byCommand := func(name, value, cmd string) {
		add(name, value, nil, func(e *Editor, v string) error {
			if v == value {
				return nil
			}
			return e.Exec(fmt.Sprintf("%s '%s' '%s';", cmd, quoteArg(value), quoteArg(v)))
		})
		ps[len(ps)-1].command = true
	}
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		layer(&o.Layer)
		length("Width", &o.Width)
		choice("Style", &o.Style, wireStyles)
		choice("Cap", &o.Cap, wireCaps)
		add("Curve", formatNumber(o.Curve), nil, func(e *Editor, v string) error {
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || f <= -360 || f >= 360 {
				return fmt.Errorf("Curve: %q is not an angle between -360 and 360", v)
			}
			o.Curve = f
			return nil
		})
	case *eagle.Text:
		text("Text", &o.Text)
		layer(&o.Layer)
		length("Size", &o.Size)
		integer("Ratio", &o.Ratio, 0, 31)
		choice("Font", &o.Font, fonts)
		rot("Rotation", &o.Rot)
		choice("Align", &o.Align, aligns)
		integer("Line distance", &o.Distance, 0, 250)
	case *eagle.Circle:
		layer(&o.Layer)
		length("Width", &o.Width)
		length("Radius", &o.Radius)
	case *eagle.Rectangle:
		layer(&o.Layer)
		rot("Rotation", &o.Rot)
	case *eagle.Via:
		length("Drill", &o.Drill)
		length("Diameter", &o.Diameter)
		choice("Shape", &o.Shape, viaShapes)
		text("Layers", &o.Extent)
		flag("Always stop", &o.Alwaysstop)
	case *eagle.Polygon:
		layer(&o.Layer)
		length("Width", &o.Width)
		choice("Pour", &o.Pour, pourModes)
		integer("Rank", &o.Rank, 0, 7)
		flag("Thermals", &o.Thermals)
		flag("Orphans", &o.Orphans)
	case *eagle.Hole:
		length("Drill", &o.Drill)
	case *eagle.Pad:
		text("Name", &o.Name)
		length("Drill", &o.Drill)
		length("Diameter", &o.Diameter)
		choice("Shape", &o.Shape, padShapes)
		rot("Rotation", &o.Rot)
		flag("Stop mask", &o.Stop)
		flag("Thermals", &o.Thermals)
		flag("First", &o.First)
	case *eagle.Smd:
		text("Name", &o.Name)
		layer(&o.Layer)
		length("Width", &o.Dx)
		length("Height", &o.Dy)
		integer("Roundness", &o.Roundness, 0, 100)
		rot("Rotation", &o.Rot)
		flag("Stop mask", &o.Stop)
		flag("Cream", &o.Cream)
		flag("Thermals", &o.Thermals)
	case *eagle.Pin:
		text("Name", &o.Name)
		choice("Direction", &o.Direction, pinDirs)
		choice("Function", &o.Function, pinFuncs)
		choice("Length", &o.Length, propPinLengths)
		choice("Visible", &o.Visible, propPinVisibles)
		integer("Swap level", &o.Swaplevel, 0, 255)
		rot("Rotation", &o.Rot)
	case *eagle.Element:
		// As Eagle's Properties dialog: name, value, position, angle,
		// mirror, then the footprint and its library.
		byCommand("Name", o.Name, "NAME")
		e.placement(&ps, r, &o.X, &o.Y, &o.Rot)
		ps = append(ps, Property{Name: "Spin", Value: yes(o.Rot.Spin), Choices: yesNo, Widget: "check", set: func(e *Editor, v string) error {
			o.Rot.Spin = v == "yes"
			return nil
		}})
		fp, p3, lib := libPackageLabels(e.boardLibrary(o.Library), o.Library, o.Package, o.Package3dUrn)
		add("Footprint", fp, nil, nil)
		if p3 != "" {
			add("3D Package", p3, nil, nil)
		}
		add("Library", lib, nil, nil)
		byCommand("Value", o.Value, "VALUE")
		flag("Populate", &o.Populate)
		flag("Locked", &o.Locked)
		ps[len(ps)-1].Widget, ps[len(ps)-2].Widget = "check", "check"
		add("Description", e.packageDescription(o), nil, nil)
		ps[len(ps)-1].Widget = "label"
	case *eagle.Instance:
		// Eagle's order: name, position, gate, angle, the device, its
		// footprint, 3D package and library, value, description.
		byCommand("Name", o.Part, "NAME")
		p := e.partNamed(o.Part)
		e.placement(&ps, r, &o.X, &o.Y, &o.Rot)
		ps = append(ps[:len(ps)-2], append([]Property{{Name: "Gate", Value: e.gateLabel(o, p), ReadOnly: true}}, ps[len(ps)-2:]...)...)
		if p != nil {
			lib, ds, _ := e.partDeviceset(p)
			add("Device", partDeviceLabel(p, ds), nil, nil)
			fp, p3, libl := libPackageLabels(lib, p.Library, e.partPackage(p), p.Package3dUrn)
			add("Footprint", fp, nil, nil)
			if p3 != "" {
				add("3D Package", p3, nil, nil)
			}
			add("Library", libl, nil, nil)
			if e.userValue(p) {
				byCommand("Value", p.Value.V, "VALUE")
			}
			if ds != nil {
				add("Description", plainDescription(ds.Description), nil, nil)
				ps[len(ps)-1].Widget = "label"
			}
		}
	}
	return ps
}

// SetProperties changes an object's properties (by name) as one step that
// UNDO takes back.
func (e *Editor) SetProperties(r Ref, values map[string]string) error {
	props := e.Properties(r)
	changes := func(p Property) bool {
		v, ok := values[p.ID()]
		return ok && v != p.Value && !p.ReadOnly
	}
	// Names and values first: their commands are steps of their own.
	direct := false
	for _, p := range props {
		if !changes(p) {
			continue
		}
		if !p.command {
			direct = true
			continue
		}
		if err := p.set(e, values[p.ID()]); err != nil {
			return err
		}
	}
	if !direct {
		return nil
	}
	defer e.endOp()
	return e.setProperties(r, values)
}

// setProperties changes properties within the current operation
// (PAINTROLLER), not by command (names and values are left alone).
func (e *Editor) setProperties(r Ref, values map[string]string) error {
	changed := false
	for _, p := range e.Properties(r) {
		v, ok := values[p.ID()]
		if !ok || v == p.Value || p.ReadOnly || p.command {
			continue
		}
		if !changed {
			e.Change()
			changed = true
		}
		if err := p.set(e, v); err != nil {
			return err
		}
	}
	e.ratsDirty = e.ratsDirty || changed
	return nil
}

// partNamed finds a schematic part.
func (e *Editor) partNamed(name string) *eagle.Part {
	s := e.File.Drawing.Schematic
	if s == nil || s.Parts == nil {
		return nil
	}
	for _, p := range s.Parts.Parts {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// quoteArg doubles quotes for a quoted command argument.
func quoteArg(s string) string { return strings.ReplaceAll(s, "'", "''") }
