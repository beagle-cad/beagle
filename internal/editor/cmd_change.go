package editor

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("CHANGE", func(e *Editor) Command { return &changeCmd{} })
}

var changeOptions = []string{
	"LAYER", "TEXT", "SIZE", "RATIO", "LINEDISTANCE", "FONT", "ALIGN", "WIDTH", "STYLE", "CAP",
	"SHAPE", "STOP", "CREAM", "THERMALS", "FIRST", "DIAMETER", "DRILL", "SMD", "ROUNDNESS",
	"DIRECTION", "FUNCTION", "LENGTH", "VISIBLE", "SWAPLEVEL", "ORPHANS", "ISOLATE", "POUR",
	"RANK", "SPACING", "CLASS", "DISPLAY", "COLUMNS", "ROWS", "BORDER", "XREF", "SPIN",
	"POPULATE", "PACKAGE", "TECHNOLOGY", "ADDLEVEL", "DTYPE",
}

// changeCmd presets a property and applies it to clicked objects (or the
// group with the right button).
type changeCmd struct {
	option string
	vals   []command.Token
	// apply sets the property on one object; nil until the value is known.
	apply func(obj any, r Ref) bool
	// variant is CHANGE PACKAGE's package variant ("" asks for one).
	variant string
}

func (c *changeCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord {
		return false, nil
	}
	if c.option == "" || (c.apply != nil && t.Kind == command.Word && !command.IsNumber(t.Text)) {
		if t.Kind != command.Word {
			return false, nil
		}
		k, err := command.Match(t.Text, changeOptions)
		if err != nil {
			if c.option == "" {
				return false, nil
			}
			if _, cerr := lookupCommand(t.Text); cerr == nil {
				// "CHANGE STYLE LONGDASH" then "CHANGE WIDTH 0.006":
				// another command, as in Eagle.
				return false, nil
			}
		} else {
			c.option, c.vals, c.apply = k, nil, nil
			return true, nil
		}
	}
	c.vals = append(c.vals, t)
	return true, c.build(e)
}

// build interprets the values given so far and sets apply (and the preset
// parameter) when they form a complete setting.
func (c *changeCmd) build(e *Editor) error {
	v := c.vals
	if len(v) == 0 {
		return nil
	}
	s := v[len(v)-1].Text
	num := func() (eagle.Coord, error) {
		n, err := command.ParseNumber(s)
		if err != nil {
			return 0, err
		}
		return coord(e.ToMM(n)), nil
	}
	onoff := func() (bool, error) {
		switch upper(s) {
		case "ON", "YES":
			return true, nil
		case "OFF", "NO":
			return false, nil
		}
		return false, fmt.Errorf("CHANGE %s: expected ON or OFF", c.option)
	}
	pick := func(opts ...string) (string, error) {
		k, err := command.Match(s, opts)
		if err != nil {
			return "", fmt.Errorf("CHANGE %s: %v", c.option, err)
		}
		return strings.ToLower(k), nil
	}
	switch c.option {
	case "PACKAGE", "TECHNOLOGY":
		// Applied to a part by Click (clickPart), not to an object.
		c.variant = s
		c.apply = func(obj any, r Ref) bool { return false }
	case "LAYER":
		l, err := e.resolveLayer(s)
		if err != nil {
			return err
		}
		e.Layer = l
		c.apply = func(obj any, r Ref) bool { return setLayer(obj, l) }
	case "TEXT":
		txt := unescapeText(s)
		c.apply = func(obj any, r Ref) bool {
			if t, ok := obj.(*eagle.Text); ok {
				t.Text = txt
				return true
			}
			return false
		}
	case "SIZE":
		n, err := num()
		if err != nil {
			return err
		}
		e.Params.TextSize = n
		c.apply = func(obj any, r Ref) bool {
			switch o := obj.(type) {
			case *eagle.Text:
				o.Size = n
			case *eagle.Label:
				o.Size = n
			case *eagle.Attribute:
				o.Size = eagle.Some(n)
			default:
				return false
			}
			return true
		}
	case "RATIO":
		n, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		e.Params.Ratio = n
		c.apply = func(obj any, r Ref) bool {
			switch o := obj.(type) {
			case *eagle.Text:
				// Only a vector font text has a ratio to change: Eagle
				// leaves another's as it is (tools/parity
				// change-defaults).
				if o.Font != "vector" {
					return false
				}
				o.Ratio = n
			case *eagle.Label:
				o.Ratio = n
			case *eagle.Attribute:
				o.Ratio = eagle.Some(n)
			default:
				return false
			}
			return true
		}
	case "LINEDISTANCE":
		n, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		e.Params.Distance = n
		c.apply = func(obj any, r Ref) bool {
			if t, ok := obj.(*eagle.Text); ok {
				t.Distance = n
				return true
			}
			return false
		}
	case "FONT":
		f, err := pick("VECTOR", "PROPORTIONAL", "FIXED")
		if err != nil {
			return err
		}
		e.Params.Font = f
		c.apply = func(obj any, r Ref) bool {
			switch o := obj.(type) {
			case *eagle.Text:
				o.Font = f
			case *eagle.Label:
				o.Font = f
			case *eagle.Attribute:
				o.Font = eagle.Some(f)
			default:
				return false
			}
			return true
		}
	case "ALIGN":
		a := alignFromWords(c.vals)
		e.Params.Align = a
		c.apply = func(obj any, r Ref) bool {
			switch o := obj.(type) {
			case *eagle.Text:
				o.Align = a
			case *eagle.Label:
				o.Align = a
			case *eagle.Attribute:
				o.Align = a
			default:
				return false
			}
			return true
		}
	case "WIDTH":
		n, err := num()
		if err != nil {
			return err
		}
		e.Params.Width = n
		c.apply = func(obj any, r Ref) bool {
			switch o := obj.(type) {
			case *eagle.Wire:
				o.Width = n
			case *eagle.Circle:
				o.Width = n
			case *eagle.Polygon:
				o.Width = n
			default:
				return false
			}
			return true
		}
	case "STYLE":
		st, err := pick("CONTINUOUS", "LONGDASH", "SHORTDASH", "DASHDOT")
		if err != nil {
			return err
		}
		e.Params.Style = st
		c.apply = func(obj any, r Ref) bool {
			if w, ok := obj.(*eagle.Wire); ok {
				w.Style = st
				return true
			}
			return false
		}
	case "CAP":
		cp, err := pick("ROUND", "FLAT")
		if err != nil {
			return err
		}
		e.Params.Cap = cp
		c.apply = func(obj any, r Ref) bool {
			if w, ok := obj.(*eagle.Wire); ok && w.Curve != 0 {
				w.Cap = cp
				return true
			}
			return false
		}
	case "SHAPE":
		sh, err := pick("SQUARE", "ROUND", "OCTAGON", "LONG", "OFFSET")
		if err != nil {
			return err
		}
		e.Params.PadShape = sh
		if sh != "long" && sh != "offset" {
			// New vias take it too (Eagle: CHANGE SHAPE OCTAGON, then VIA).
			e.Params.ViaShape = sh
		}
		c.apply = func(obj any, r Ref) bool {
			switch o := obj.(type) {
			case *eagle.Pad:
				o.Shape = sh
			case *eagle.Via:
				if sh == "long" || sh == "offset" {
					return false
				}
				o.Shape = sh
			default:
				return false
			}
			return true
		}
	case "POPULATE":
		on, err := onoff()
		if err != nil {
			return err
		}
		if e.Kind != Board || e.schematicEditor() != nil {
			return errPopulatePaired
		}
		c.apply = func(obj any, r Ref) bool { return e.setPopulate(obj, on) }
	case "DTYPE":
		// A dimension's type; its alignment point moves as a new one's.
		dt, err := pick(dimTypes...)
		if err != nil {
			return err
		}
		e.Params.DimType = dt
		c.apply = func(obj any, r Ref) bool {
			d, ok := obj.(*eagle.Dimension)
			if !ok {
				return false
			}
			d.Dtype = dt
			p := normalizeDim(dt, geom.Pt{X: d.X1.MM(), Y: d.Y1.MM()}, geom.Pt{X: d.X2.MM(), Y: d.Y2.MM()}, geom.Pt{X: d.X3.MM(), Y: d.Y3.MM()})
			d.X3, d.Y3 = coord(p.X), coord(p.Y)
			return true
		}
	case "STOP", "CREAM", "THERMALS", "FIRST", "ORPHANS", "XREF", "SPIN":
		on, err := onoff()
		if err != nil {
			return err
		}
		opt := c.option
		switch opt {
		case "THERMALS":
			e.Params.Thermals = on
		case "ORPHANS":
			e.Params.Orphans = on
		}
		c.apply = func(obj any, r Ref) bool { return setFlag(obj, opt, on) }
	case "DIAMETER", "DRILL", "ISOLATE", "SPACING":
		n, err := num()
		if err != nil {
			return err
		}
		opt := c.option
		switch opt {
		case "DIAMETER":
			e.Params.Diameter = n
		case "DRILL":
			e.Params.Drill = n
			e.Params.drillSet = true
		case "ISOLATE":
			e.Params.Isolate = n
		case "SPACING":
			e.Params.Spacing = n
			e.Params.spacingSet = true
		}
		c.apply = func(obj any, r Ref) bool { return setLength(obj, opt, n) }
	case "SMD":
		if len(v) < 2 {
			return nil
		}
		dx, err := command.ParseNumber(v[0].Text)
		if err != nil {
			return err
		}
		dy, err := command.ParseNumber(v[1].Text)
		if err != nil {
			return err
		}
		x, y := coord(e.ToMM(dx)), coord(e.ToMM(dy))
		e.Params.SmdDx, e.Params.SmdDy = x, y
		c.apply = func(obj any, r Ref) bool {
			if o, ok := obj.(*eagle.Smd); ok {
				o.Dx, o.Dy = x, y
				return true
			}
			return false
		}
	case "ROUNDNESS", "RANK", "SWAPLEVEL", "COLUMNS", "ROWS":
		n, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		opt := c.option
		switch opt {
		case "ROUNDNESS": // preset for new SMDs (and SMDARRAY)
			e.Params.Roundness = n
		case "SWAPLEVEL": // preset for new pins (and PINARRAY)
			e.Params.PinSwap = n
		case "RANK": // preset for new polygons
			e.Params.Rank = n
		}
		c.apply = func(obj any, r Ref) bool { return setInt(obj, opt, n) }
	case "ADDLEVEL":
		// A gate's, in the device editor (and new gates').
		l, err := pick("NEXT", "MUST", "ALWAYS", "CAN", "REQUEST")
		if err != nil {
			return err
		}
		e.Params.GateAdd = l
		c.apply = func(obj any, r Ref) bool {
			if g, ok := obj.(*eagle.Gate); ok {
				g.Addlevel = l
				return true
			}
			return false
		}
	case "DIRECTION":
		d, err := pick("NC", "IN", "OUT", "IO", "OC", "HIZ", "SUP", "PAS", "PWR")
		if err != nil {
			return err
		}
		e.Params.PinDir = d
		c.apply = func(obj any, r Ref) bool {
			if p, ok := obj.(*eagle.Pin); ok {
				p.Direction = d
				return true
			}
			return false
		}
	case "FUNCTION":
		f, err := pick("NONE", "DOT", "CLK", "DOTCLK")
		if err != nil {
			return err
		}
		e.Params.PinFunc = f
		c.apply = func(obj any, r Ref) bool {
			if p, ok := obj.(*eagle.Pin); ok {
				p.Function = f
				return true
			}
			return false
		}
	case "LENGTH":
		l, err := pick("POINT", "SHORT", "MIDDLE", "LONG")
		if err != nil {
			return err
		}
		e.Params.PinLength = l
		c.apply = func(obj any, r Ref) bool {
			if p, ok := obj.(*eagle.Pin); ok {
				// The inner end stays; the connection point moves.
				a := p.Rot.Angle * math.Pi / 180
				d := pinLengthMM(p.Length) - pinLengthMM(l)
				p.X += coord(d * math.Cos(a))
				p.Y += coord(d * math.Sin(a))
				p.Length = l
				return true
			}
			return false
		}
	case "VISIBLE":
		vis, err := pick("BOTH", "PAD", "PIN", "OFF")
		if err != nil {
			return err
		}
		e.Params.PinVis = vis
		c.apply = func(obj any, r Ref) bool {
			if p, ok := obj.(*eagle.Pin); ok {
				p.Visible = vis
				return true
			}
			return false
		}
	case "POUR":
		p, err := pick("SOLID", "HATCH", "CUTOUT")
		if err != nil {
			return err
		}
		e.Params.Pour = p
		c.apply = func(obj any, r Ref) bool {
			if o, ok := obj.(*eagle.Polygon); ok {
				o.Pour = p
				return true
			}
			return false
		}
	case "CLASS":
		n, err := strconv.Atoi(s)
		if err != nil {
			n = e.classByName(s)
			if n < 0 {
				return fmt.Errorf("CHANGE CLASS: unknown class %q", s)
			}
		}
		c.apply = func(obj any, r Ref) bool {
			switch o := r.Owner.(type) {
			case *eagle.Net:
				o.Class = n
			case *eagle.Signal:
				o.Class = n
			default:
				return false
			}
			return true
		}
	case "DISPLAY":
		d, err := pick("OFF", "VALUE", "NAME", "BOTH")
		if err != nil {
			return err
		}
		e.Params.AttrDisplay = d // new attributes take it
		c.apply = func(obj any, r Ref) bool {
			if a, ok := obj.(*eagle.Attribute); ok {
				a.Display = d
				return true
			}
			return false
		}
	case "BORDER":
		sides := map[string]bool{}
		for _, t := range v {
			sides[upper(t.Text)] = true
		}
		c.apply = func(obj any, r Ref) bool {
			f, ok := obj.(*eagle.Frame)
			if !ok {
				return false
			}
			all, none := sides["ALL"], sides["NONE"]
			f.BorderLeft = !none && (all || sides["LEFT"])
			f.BorderTop = !none && (all || sides["TOP"])
			f.BorderRight = !none && (all || sides["RIGHT"])
			f.BorderBottom = !none && (all || sides["BOTTOM"])
			return true
		}
	}
	return nil
}

// alignFromWords combines ALIGN keywords (BOTTOM LEFT, CENTER, TOP RIGHT...)
// into an Eagle align value.
func alignFromWords(in []command.Token) string {
	// "top-right" as one word too, as Eagle takes it (CHANGE ALIGN
	// top-right).
	var ts []command.Token
	for _, t := range in {
		for _, w := range strings.Split(t.Text, "-") {
			if w != "" {
				ts = append(ts, command.Token{Kind: t.Kind, Text: w})
			}
		}
	}
	v, h := "bottom", "left"
	center := false
	for _, t := range ts {
		switch upper(t.Text) {
		case "TOP":
			v = "top"
		case "BOTTOM":
			v = "bottom"
		case "LEFT":
			h = "left"
		case "RIGHT":
			h = "right"
		case "CENTER":
			center = true
		}
	}
	if center {
		hasV, hasH := false, false
		for _, t := range ts {
			switch upper(t.Text) {
			case "TOP", "BOTTOM":
				hasV = true
			case "LEFT", "RIGHT":
				hasH = true
			}
		}
		switch {
		case !hasV && !hasH:
			return "center"
		case !hasV:
			return "center-" + h
		case !hasH:
			return v + "-center"
		}
	}
	return v + "-" + h
}

func (e *Editor) classByName(name string) int {
	var cl *eagle.Classes
	if s := e.File.Drawing.Schematic; s != nil {
		cl = s.Classes
	} else if b := e.File.Drawing.Board; b != nil {
		cl = b.Classes
	}
	if cl == nil {
		return -1
	}
	for _, c := range cl.Classes {
		if strings.EqualFold(c.Name, name) {
			return c.Number
		}
	}
	return -1
}

func setLayer(obj any, l int) bool {
	switch o := obj.(type) {
	case *eagle.Wire:
		o.Layer = l
	case *eagle.Text:
		o.Layer = l
	case *eagle.Circle:
		o.Layer = l
	case *eagle.Rectangle:
		o.Layer = l
	case *eagle.Polygon:
		o.Layer = l
	case *eagle.Smd:
		o.Layer = l
	case *eagle.Frame:
		o.Layer = l
	case *eagle.Attribute:
		o.Layer = eagle.Some(l)
	default:
		return false
	}
	return true
}

func setFlag(obj any, opt string, on bool) bool {
	switch o := obj.(type) {
	case *eagle.Pad:
		switch opt {
		case "STOP":
			o.Stop = on
		case "THERMALS":
			o.Thermals = on
		case "FIRST":
			o.First = on
		default:
			return false
		}
	case *eagle.Smd:
		switch opt {
		case "STOP":
			o.Stop = on
		case "CREAM":
			o.Cream = on
		case "THERMALS":
			o.Thermals = on
		default:
			return false
		}
	case *eagle.Via:
		if opt != "STOP" {
			return false
		}
		o.Alwaysstop = on
	case *eagle.Polygon:
		switch opt {
		case "THERMALS":
			o.Thermals = on
		case "ORPHANS":
			o.Orphans = on
		default:
			return false
		}
	case *eagle.Label:
		if opt != "XREF" {
			return false
		}
		o.Xref = on
	case *eagle.Text:
		if opt != "SPIN" {
			return false
		}
		o.Rot.Spin = on
	default:
		return false
	}
	return true
}

func setLength(obj any, opt string, n eagle.Coord) bool {
	switch o := obj.(type) {
	case *eagle.Pad:
		switch opt {
		case "DIAMETER":
			o.Diameter = n
		case "DRILL":
			o.Drill = n
		default:
			return false
		}
	case *eagle.Via:
		switch opt {
		case "DIAMETER":
			o.Diameter = n
		case "DRILL":
			o.Drill = n
		default:
			return false
		}
	case *eagle.Hole:
		if opt != "DRILL" {
			return false
		}
		o.Drill = n
	case *eagle.Polygon:
		switch opt {
		case "ISOLATE":
			o.Isolate = eagle.Some(n)
		case "SPACING":
			o.Spacing = eagle.Some(n)
		default:
			return false
		}
	default:
		return false
	}
	return true
}

func setInt(obj any, opt string, n int) bool {
	switch o := obj.(type) {
	case *eagle.Smd:
		if opt != "ROUNDNESS" {
			return false
		}
		o.Roundness = n
	case *eagle.Polygon:
		if opt != "RANK" {
			return false
		}
		o.Rank = n
		if n == 1 {
			o.Rank = 0 // rank 1 is the one Eagle does not write
		}
	case *eagle.Pin:
		if opt != "SWAPLEVEL" {
			return false
		}
		o.Swaplevel = n
	case *eagle.Gate:
		if opt != "SWAPLEVEL" {
			return false
		}
		o.Swaplevel = n
	case *eagle.Frame:
		switch opt {
		case "COLUMNS":
			o.Columns = n
		case "ROWS":
			o.Rows = n
		default:
			return false
		}
	default:
		return false
	}
	return true
}

func (c *changeCmd) Click(e *Editor, cl Click) error {
	if c.option == "PACKAGE" || c.option == "TECHNOLOGY" {
		return c.clickPart(e, cl)
	}
	if c.apply == nil {
		if c.option != "" {
			if err := c.build(e); err != nil {
				return err
			}
		}
		if c.apply == nil {
			return fmt.Errorf("CHANGE: no option given")
		}
	}
	if cl.Right {
		e.Change()
		for _, g := range e.Group {
			c.apply(g.Obj, g.Ref)
			e.signalCopperChanged(g.Ref)
		}
		return nil
	}
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return e.refVisible(r) && c.apply != nil && canApply(c, r) })
	if !ok {
		return nil
	}
	e.Change()
	c.apply(h.Obj, h.Ref)
	e.signalCopperChanged(h.Ref)
	return nil
}

// signalCopperChanged: a signal's track or via changed (CHANGE WIDTH ...)
// gets its airwires worked out again, as Eagle's (tools/parity
// synth-brd-move-via-one-pad: GND's after CHANGE WIDTH, without the pours),
// once the script or the line typed is done: after a MOVE in the same
// script they end where the MOVE left the tracks.
func (e *Editor) signalCopperChanged(r Ref) {
	if s, ok := r.Owner.(*eagle.Signal); ok && e.Kind == Board {
		if e.ratsPending == nil {
			e.ratsPending = map[*eagle.Signal]bool{}
		}
		e.ratsPending[s] = true
	}
}

// canApply tests whether the change applies to an object without changing
// it, by applying it to a copy where possible.
func canApply(c *changeCmd, r Ref) bool {
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		v := *o
		return c.apply(&v, r)
	case *eagle.Text:
		v := *o
		return c.apply(&v, r)
	case *eagle.Circle:
		v := *o
		return c.apply(&v, r)
	case *eagle.Rectangle:
		v := *o
		return c.apply(&v, r)
	case *eagle.Pad:
		v := *o
		return c.apply(&v, r)
	case *eagle.Smd:
		v := *o
		return c.apply(&v, r)
	case *eagle.Pin:
		v := *o
		return c.apply(&v, r)
	case *eagle.Via:
		v := *o
		return c.apply(&v, r)
	case *eagle.Label:
		v := *o
		return c.apply(&v, r)
	case *eagle.Attribute:
		v := *o
		return c.apply(&v, r)
	case *eagle.Frame:
		v := *o
		return c.apply(&v, r)
	case *eagle.Polygon:
		v := *o
		return c.apply(&v, r)
	case *eagle.Hole:
		v := *o
		return c.apply(&v, r)
	case *eagle.Element:
		v := *o
		return c.apply(&v, r)
	case *eagle.Gate:
		v := *o
		return c.apply(&v, r)
	case *eagle.Dimension:
		v := *o
		return c.apply(&v, r)
	}
	return false
}

func (c *changeCmd) End(e *Editor) error { return nil }

// pinLengthMM is the length of a pin's line.
func pinLengthMM(l string) float64 {
	switch l {
	case "point":
		return 0
	case "short":
		return 2.54
	case "middle":
		return 5.08
	}
	return 7.62
}

// --- CHANGE PACKAGE -------------------------------------------------------------

// PackageDialog is implemented by UIs with Eagle's "Change package of
// <part>" and "Change technology of <part>" dialogs: CHANGE PACKAGE or
// TECHNOLOGY clicked on a part with no value given.
type PackageDialog interface {
	ShowChangePackage(part string)
	ShowChangeTechnology(part string)
}

// clickPart gives the clicked part (a schematic's gate or a board's
// element) the package variant (or technology) given, or asks for one.
func (c *changeCmd) clickPart(e *Editor, cl Click) error {
	return e.changePartAt(cl, c.option, c.variant)
}

// changePartAt is CHANGE PACKAGE / TECHNOLOGY on the part at the click.
func (e *Editor) changePartAt(cl Click, option, value string) error {
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RInstance || r.Kind == RElement })
	if !ok {
		return nil
	}
	name := ""
	switch o := h.Obj.(type) {
	case *eagle.Instance:
		name = o.Part
	case *eagle.Element:
		name = o.Name
	}
	if value == "" {
		if u, ok := e.UI.(PackageDialog); ok {
			if option == "TECHNOLOGY" {
				u.ShowChangeTechnology(name)
			} else {
				u.ShowChangePackage(name)
			}
			return nil
		}
		return fmt.Errorf("CHANGE %s: no value given", option)
	}
	if option == "TECHNOLOGY" {
		return e.ChangeTechnology(name, value)
	}
	return e.ChangePackage(name, value)
}

// TechnologyChoices lists the technologies of a part's device as Eagle's
// "Change technology of IC1": each with the device's full name (74AC00N),
// sorted, and the current one.
func (e *Editor) TechnologyChoices(part string) (choices []PackageChoice, cur string) {
	se := e.schematicEditor()
	if se == nil {
		return nil, ""
	}
	p := se.partByName(part)
	if p == nil {
		return nil, ""
	}
	lib, ds, dev := se.partDeviceset(p)
	if dev == nil || dev.Technologies == nil {
		return nil, ""
	}
	for _, t := range dev.Technologies.Technologies {
		choices = append(choices, PackageChoice{Device: deviceName(ds.Name, t.Name, dev.Name), Variant: dev.Name,
			Tech: t.Name, Package: dev.Package.V, Pkg: findPackage(lib, dev.Package.V)})
	}
	sort.Slice(choices, func(i, j int) bool { return choices[i].Device < choices[j].Device })
	return choices, p.Technology
}

// ChangeTechnology gives a part another technology of its device (CHANGE
// TECHNOLOGY): the element's value and technology attributes follow.
func (e *Editor) ChangeTechnology(part, tech string) error {
	se := e.schematicEditor()
	if se == nil {
		return errors.New("CHANGE TECHNOLOGY: only with the schematic")
	}
	p := se.partByName(part)
	if p == nil {
		return fmt.Errorf("CHANGE TECHNOLOGY: part %s not found", part)
	}
	_, ds, dev := se.partDeviceset(p)
	if dev == nil {
		return fmt.Errorf("CHANGE TECHNOLOGY: no device for %s", part)
	}
	found := ""
	if dev.Technologies != nil {
		for _, t := range dev.Technologies.Technologies {
			if strings.EqualFold(t.Name, tech) {
				found = t.Name
			}
		}
	}
	if found == "" && tech != "" {
		return fmt.Errorf("CHANGE TECHNOLOGY: no technology %s in %s", tech, ds.Name)
	}
	if found == p.Technology {
		return nil
	}
	e.Change()
	if se != e {
		se.Change()
	}
	p.Technology = found
	se.syncBoard()
	if be := se.boardEditor(); be != nil && be != se {
		if el := be.elementByName(part); el != nil {
			techAttributes(el, ds, dev, found)
		}
	}
	return nil
}

// PackageChoice is one package variant of a part's device, for the Change
// package dialog: the device's full name, the variant, its package.
type PackageChoice struct {
	Device, Variant, Package string
	// Tech is the row's technology (all rows of Change package have the
	// part's; "Show all device variations" lists every pair).
	Tech string
	Pkg  *eagle.Package
}

// PackageChoices lists a part's package variants (sorted by device name,
// as Eagle's dialog) and the current variant.
func (e *Editor) PackageChoices(part string) (choices []PackageChoice, cur string) {
	se := e.schematicEditor()
	if se == nil {
		return nil, ""
	}
	p := se.partByName(part)
	if p == nil {
		return nil, ""
	}
	lib, ds, _ := se.partDeviceset(p)
	if ds == nil || ds.Devices == nil {
		return nil, ""
	}
	// The variants that have the part's technology, named with it (Eagle:
	// 74HCT00N, D, FK for IC1).
	for _, d := range ds.Devices.Devices {
		if d.Package.V == "" || !hasTechnology(d, p.Technology) {
			continue
		}
		choices = append(choices, PackageChoice{Device: deviceName(ds.Name, p.Technology, d.Name), Variant: d.Name,
			Tech: p.Technology, Package: d.Package.V, Pkg: findPackage(lib, d.Package.V)})
	}
	sort.Slice(choices, func(i, j int) bool { return choices[i].Device < choices[j].Device })
	return choices, p.Device
}

// AllVariations lists every package variant with every technology it has
// (the dialogs' "Show all device variations": 15 rows for one part), sorted,
// and the part's own.
func (e *Editor) AllVariations(part string) (choices []PackageChoice, curVariant, curTech string) {
	se := e.schematicEditor()
	if se == nil {
		return nil, "", ""
	}
	p := se.partByName(part)
	if p == nil {
		return nil, "", ""
	}
	lib, ds, _ := se.partDeviceset(p)
	if ds == nil || ds.Devices == nil {
		return nil, "", ""
	}
	for _, d := range ds.Devices.Devices {
		if d.Package.V == "" || d.Technologies == nil {
			continue
		}
		for _, t := range d.Technologies.Technologies {
			choices = append(choices, PackageChoice{Device: deviceName(ds.Name, t.Name, d.Name), Variant: d.Name,
				Tech: t.Name, Package: d.Package.V, Pkg: findPackage(lib, d.Package.V)})
		}
	}
	sort.Slice(choices, func(i, j int) bool { return choices[i].Device < choices[j].Device })
	return choices, p.Device, p.Technology
}

// ChangePackage gives a part another package variant of its device, as
// Eagle's CHANGE PACKAGE: the part's device changes in the schematic and
// its element takes the new package in the board (forward annotation):
// wires at a pad move to the pad of that name, the technology's attributes
// follow the device (tools/parity pkg-chgpkg-*). It needs the schematic;
// a board alone has no devices.
func (e *Editor) ChangePackage(part, variant string) error {
	se := e.schematicEditor()
	if se == nil {
		return errors.New("CHANGE PACKAGE: only with the schematic")
	}
	p := se.partByName(part)
	if p == nil {
		return fmt.Errorf("CHANGE PACKAGE: part %s not found", part)
	}
	_, ds, _ := se.partDeviceset(p)
	if ds == nil || ds.Devices == nil {
		return fmt.Errorf("CHANGE PACKAGE: no device for %s", part)
	}
	var dev *eagle.Device
	for _, d := range ds.Devices.Devices {
		if strings.EqualFold(d.Name, variant) {
			dev = d
		}
	}
	if dev == nil || dev.Package.V == "" {
		return fmt.Errorf("CHANGE PACKAGE: no package variant %s in %s", variant, ds.Name)
	}
	if dev.Name == p.Device {
		return nil
	}
	if err := se.requireDefaultVariant("Change package"); err != nil {
		return err
	}
	e.Change()
	if se != e {
		se.Change()
	}
	p.Device = dev.Name
	if !hasTechnology(dev, p.Technology) {
		p.Technology = ""
	}
	se.syncBoard()
	return nil
}

func hasTechnology(d *eagle.Device, t string) bool {
	if d.Technologies == nil {
		return t == ""
	}
	for _, x := range d.Technologies.Technologies {
		if x.Name == t {
			return true
		}
	}
	return false
}
