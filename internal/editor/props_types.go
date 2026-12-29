package editor

import (
	"fmt"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/rules"
)

// Choices offered as in Eagle's Properties combos.
var (
	// Drills in mm, shown in the grid's unit (the sizes and widths:
	// TextSizesMM, WidthsMM).
	drillChoicesMM    = []float64{0.35, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1, 1.1, 1.2, 1.3}
	ratioChoices      = []string{"8 %", "10 %", "12 %", "15 %", "20 %"}
	lineDistances     = []string{"50 %", "80 %", "100 %", "150 %"}
	viaExtents        = []string{"1-16"}
	dimDtypes         = []string{"parallel", "horizontal", "vertical", "radius", "diameter", "angle", "leader"}
	dimUnits          = []string{"mm", "mic", "mil", "inch"}
	attributeDisplays = []string{"off", "value", "name", "both"}
	frameBorders      = []string{"all", "none", "left", "top", "right", "bottom", "left top", "right bottom"}
)

// eagleProperties lists the Properties of the object types whose dialog
// follows Eagle's field for field (captured from Eagle 9.6.1). It reports
// false for other objects.
func (e *Editor) eagleProperties(r Ref) ([]Property, bool) {
	l := &propList{e: e}
	board := e.File.Drawing.Board != nil
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		l.xy("From", &o.X1, &o.Y1)
		l.xy("To", &o.X2, &o.Y2)
		l.wireGeometry(o)
		l.length("Width", &o.Width, false, l.e.UnitLengths(WidthsMM)...)
		l.choice("Style", &o.Style, wireStyles)
		_, net := r.Owner.(*eagle.Net)
		_, bus := r.Owner.(*eagle.Bus)
		if !net && !bus {
			l.choice("Cap", &o.Cap, wireCaps)
			l.layer(&o.Layer)
		}
		l.add(Property{Name: "Curve", Value: formatNumber(o.Curve), set: func(e *Editor, v string) error {
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || f <= -360 || f >= 360 {
				return fmt.Errorf("Curve: %q is not an angle between -360 and 360", v)
			}
			o.Curve = f
			return nil
		}})
		l.locked(&o.Extra)
		if net || bus {
			// Eagle grays out a net's or bus's wire's Locked (Eagle 9.6.1).
			l.ps[len(l.ps)-1].Disabled = true
		}
		e.ownerSection(l, r)
	case *eagle.Via:
		l.xy("Position", &o.X, &o.Y)
		l.length("Diameter", &o.Diameter, true, "auto")
		outer, inner := e.viaDiameters(o)
		l.ro("Outer Layer Diam.", e.length(outer))
		l.ro("Inner Layer Diam.", e.length(inner))
		l.length("Drill", &o.Drill, false, l.e.UnitLengths(drillChoicesMM)...)
		l.choice("Shape", &o.Shape, viaShapes)
		ext := o.Extent
		if ext == "" {
			ext = "1-16"
		}
		l.add(Property{Name: "Layer", Value: ext, Choices: viaExtents, set: func(e *Editor, v string) error { o.Extent = strings.TrimSpace(v); return nil }})
		l.locked(&o.Extra)
		l.check("Stop", func() bool { return o.Alwaysstop }, func(b bool) { o.Alwaysstop = b })
		e.ownerSection(l, r)
	case *eagle.Text:
		l.xy("Position", &o.X, &o.Y)
		l.angle(&o.Rot)
		l.mirror(&o.Rot)
		if board {
			l.spin(&o.Rot)
		}
		l.length("Size", &o.Size, false, l.e.UnitLengths(TextSizesMM)...)
		e.ratio(l, &o.Ratio, o.Font)
		l.number("Line Distance", &o.Distance, 0, 250, " %", lineDistances...)
		l.choice("Font", &o.Font, fonts)
		l.choice("Align", &o.Align, aligns)
		l.layer(&o.Layer)
		l.add(Property{Name: "Value", Value: o.Text, Widget: "multiline", set: func(e *Editor, v string) error { o.Text = v; return nil }})
		l.locked(&o.Extra)
	case *eagle.Label:
		l.xy("Position", &o.X, &o.Y)
		l.angle(&o.Rot)
		l.mirror(&o.Rot)
		l.length("Size", &o.Size, false, l.e.UnitLengths(TextSizesMM)...)
		e.ratio(l, &o.Ratio, o.Font)
		l.choice("Font", &o.Font, fonts)
		l.choice("Align", &o.Align, aligns)
		l.layer(&o.Layer)
		l.check("Xref", func() bool { return o.Xref }, func(b bool) { o.Xref = b })
		l.locked(&o.Extra)
		e.ownerSection(l, r)
	case *eagle.Junction:
		l.xy("Position", &o.X, &o.Y)
		e.ownerSection(l, r)
	case *eagle.Attribute:
		// A smashed attribute's text, then the part (or element) it is of.
		l.ro("Name", o.Name)
		l.ro("Value", e.attributeValue(o, r.Owner))
		l.xy("Position", &o.X.V, &o.Y.V)
		l.angle(&o.Rot)
		l.mirror(&o.Rot)
		l.length("Size", &o.Size.V, false, l.e.UnitLengths(TextSizesMM)...)
		e.ratio(l, &o.Ratio.V, o.Font.V)
		l.choice("Font", &o.Font.V, fonts)
		l.choice("Align", &o.Align, aligns)
		l.layer(&o.Layer.V)
		l.choice("Display", &o.Display, attributeDisplays)
		e.attributeOwnerSection(l, r.Owner)
	case *eagle.Circle:
		l.xy("Position", &o.X, &o.Y)
		l.length("Width", &o.Width, false, l.e.UnitLengths(WidthsMM)...)
		l.layer(&o.Layer)
		l.length("Radius", &o.Radius, false)
		l.locked(&o.Extra)
	case *eagle.Rectangle:
		l.xy("From", &o.X1, &o.Y1)
		l.xy("To", &o.X2, &o.Y2)
		w, h := o.X2-o.X1, o.Y2-o.Y1
		l.length("Width", &w, false)
		l.ps[len(l.ps)-1].set = func(e *Editor, v string) error {
			c, err := e.parseLength(v)
			if err == nil {
				o.X2 = o.X1 + c
			}
			return err
		}
		l.length("Height", &h, false)
		l.ps[len(l.ps)-1].set = func(e *Editor, v string) error {
			c, err := e.parseLength(v)
			if err == nil {
				o.Y2 = o.Y1 + c
			}
			return err
		}
		l.angle(&o.Rot)
		l.mirror(&o.Rot)
		l.layer(&o.Layer)
		l.locked(&o.Extra)
	case *eagle.Hole:
		l.xy("Position", &o.X, &o.Y)
		l.length("Drill", &o.Drill, false, l.e.UnitLengths(drillChoicesMM)...)
		l.locked(&o.Extra)
	case *eagle.Polygon:
		if i, ok := e.polygonEdge(o); ok {
			// Picked at an edge: Eagle's "Polygon Edge".
			l.polygonEdge(o, i)
		} else {
			l.length("Width", &o.Width, false, l.e.UnitLengths(WidthsMM)...)
			l.layer(&o.Layer)
		}
		l.locked(&o.Extra)
		l.section("Polygon")
		l.choice("Polygon Pour", &o.Pour, pourModes)
		// Unset, Eagle's 50 mil; only for hatched pours.
		l.optLengthOr("Spacing", &o.Spacing, eagle.FromMM(1.27))
		l.ps[len(l.ps)-1].Disabled = o.Pour == "solid"
		if _, sig := r.Owner.(*eagle.Signal); sig {
			l.optLength("Isolate", &o.Isolate)
			l.number("Rank", &o.Rank, 0, 7, "")
			l.check("Thermals", func() bool { return o.Thermals }, func(b bool) { o.Thermals = b })
			l.check("Orphans", func() bool { return o.Orphans }, func(b bool) { o.Orphans = b })
		}
		e.ownerSection(l, r)
	case *eagle.Dimension:
		l.xy("From", &o.X1, &o.Y1)
		l.xy("To", &o.X2, &o.Y2)
		l.xy("Align", &o.X3, &o.Y3)
		l.length("Size", &o.Textsize, false, l.e.UnitLengths(TextSizesMM)...)
		l.number("Ratio", &o.Textratio, 0, 31, " %", ratioChoices...)
		l.layer(&o.Layer)
		l.choice("DType", &o.Dtype, dimDtypes)
		l.length("Line Width", &o.Width, false, l.e.UnitLengths(WidthsMM)...)
		l.length("Ext. Line Width", &o.Extwidth, true, "auto")
		l.length("Ext. Line Length", &o.Extlength, true, "auto")
		l.length("Ext. Line Offset", &o.Extoffset, true, "auto")
		l.choice("Unit", &o.Unit, dimUnits)
		l.number("Precision", &o.Precision, 0, 6, "")
		l.check("Show unit", func() bool { return o.Visible }, func(b bool) { o.Visible = b })
		l.locked(&o.Extra)
	case *eagle.Frame:
		l.xy("From", &o.X1, &o.Y1)
		l.xy("To", &o.X2, &o.Y2)
		l.layer(&o.Layer)
		l.number("Columns", &o.Columns, 1, 127, "")
		l.number("Rows", &o.Rows, 1, 26, "")
		cur := frameBorder(o)
		l.add(Property{Name: "Border", Value: cur, Choices: frameBorders, set: func(e *Editor, v string) error {
			setFrameBorder(o, v)
			return nil
		}})
		l.locked(&o.Extra)
	case *eagle.Pad:
		l.add(Property{Name: "Name", Value: o.Name, set: func(e *Editor, v string) error { o.Name = v; return nil }})
		l.xy("Position", &o.X, &o.Y)
		l.angle(&o.Rot)
		l.length("Diameter", &o.Diameter, true, "auto")
		l.length("Drill", &o.Drill, false, l.e.UnitLengths(drillChoicesMM)...)
		l.choice("Shape", &o.Shape, padShapes)
		l.locked(&o.Extra)
		l.check("Thermals", func() bool { return o.Thermals }, func(b bool) { o.Thermals = b })
		l.check("Stop", func() bool { return o.Stop }, func(b bool) { o.Stop = b })
		l.check("First", func() bool { return o.First }, func(b bool) { o.First = b })
	case *eagle.Smd:
		l.add(Property{Name: "Name", Value: o.Name, set: func(e *Editor, v string) error { o.Name = v; return nil }})
		l.xy("Position", &o.X, &o.Y)
		l.angle(&o.Rot)
		l.add(Property{Name: "Smd Size", Value: e.length(o.Dx) + " x " + e.length(o.Dy), set: func(e *Editor, v string) error {
			a, b, ok := strings.Cut(v, "x")
			if !ok {
				return fmt.Errorf("Smd Size: %q is not width x height", v)
			}
			dx, err := e.parseLength(a)
			if err != nil {
				return err
			}
			dy, err := e.parseLength(b)
			if err != nil {
				return err
			}
			o.Dx, o.Dy = dx, dy
			return nil
		}})
		l.layer(&o.Layer)
		l.number("Roundness", &o.Roundness, 0, 100, " %")
		l.locked(&o.Extra)
		l.check("Thermals", func() bool { return o.Thermals }, func(b bool) { o.Thermals = b })
		l.check("Stop", func() bool { return o.Stop }, func(b bool) { o.Stop = b })
		l.check("Cream", func() bool { return o.Cream }, func(b bool) { o.Cream = b })
	case *eagle.Pin:
		l.add(Property{Name: "Name", Value: o.Name, set: func(e *Editor, v string) error { o.Name = v; return nil }})
		l.xy("Position", &o.X, &o.Y)
		l.angle(&o.Rot)
		l.choice("Direction", &o.Direction, pinDirs)
		l.number("Swap Level", &o.Swaplevel, 0, 255, "")
		l.choice("Length", &o.Length, propPinLengths)
		l.choice("Function", &o.Function, pinFuncs)
		l.choice("Visible", &o.Visible, propPinVisibles)
	default:
		return nil, false
	}
	return l.ps, true
}

// ratio is the text Ratio, which only vector texts use (Eagle grays it
// out for the others).
func (e *Editor) ratio(l *propList, p *int, font string) {
	l.number("Ratio", p, 0, 31, " %", ratioChoices...)
	if font != "vector" && font != "" {
		l.ps[len(l.ps)-1].Disabled = true
	}
}

// ownerSection is the section of the signal, net or bus an object belongs
// to: Signal (Name, Net Class, Airwires hidden), Net (Name, Net Class) or
// Bus (Specification).
func (e *Editor) ownerSection(l *propList, r Ref) {
	rename := func(old string) func(e *Editor, v string) error {
		return func(e *Editor, v string) error {
			if v == old {
				return nil
			}
			return e.Exec(fmt.Sprintf("NAME '%s' '%s';", quoteArg(old), quoteArg(v)))
		}
	}
	switch o := r.Owner.(type) {
	case *eagle.Signal:
		l.section("Signal")
		l.add(Property{Name: "Name", Value: o.Name, set: rename(o.Name), command: true})
		l.netClass(&o.Class)
		l.check("Airwires hidden", func() bool { return o.Airwireshidden }, func(b bool) { o.Airwireshidden = b })
	case *eagle.Net:
		l.section("Net")
		l.add(Property{Name: "Name", Value: o.Name, set: rename(o.Name), command: true})
		l.netClass(&o.Class)
		// Where the net lies: a row per sheet (sheet, rows, columns).
		var rows []string
		for _, a := range e.NetAllocation(o.Name) {
			rows = append(rows, strings.Join(a[:], "\t"))
		}
		l.add(Property{Name: "Allocation", Value: strings.Join(rows, "\n"), ReadOnly: true, Widget: "allocation"})
	case *eagle.Bus:
		l.section("Bus")
		// Alias, Specification with Prefix Nets, and the nets in and out
		// of it, drawn by the dialog; the value is the bus's name.
		l.add(Property{Name: "Bus", Value: o.Name, set: rename(o.Name), command: true, Widget: "bus"})
	}
}

// attributeValue is the text an attribute shows: NAME and VALUE come
// from its part or element.
func (e *Editor) attributeValue(a *eagle.Attribute, owner any) string {
	switch o := owner.(type) {
	case *eagle.Instance:
		p := e.partNamed(o.Part)
		switch {
		case a.Name == "NAME":
			return o.Part
		case a.Name == "VALUE" && p != nil:
			return p.Value.V
		}
	case *eagle.Element:
		switch a.Name {
		case "NAME":
			return o.Name
		case "VALUE":
			return o.Value
		}
	}
	return a.Value.V
}

// attributeOwnerSection is the Part (schematic) or Device (board) section
// under a smashed attribute, as Eagle shows it.
func (e *Editor) attributeOwnerSection(l *propList, owner any) {
	rename := func(old string) func(e *Editor, v string) error {
		return func(e *Editor, v string) error {
			if v == old {
				return nil
			}
			return e.Exec(fmt.Sprintf("NAME '%s' '%s';", quoteArg(old), quoteArg(v)))
		}
	}
	switch o := owner.(type) {
	case *eagle.Instance:
		p := e.partNamed(o.Part)
		l.section("Part")
		l.add(Property{Name: "Name", Key: "Part Name", Value: o.Part, set: rename(o.Part), command: true})
		l.ro("Gate", e.gateLabel(o, p))
		if p != nil {
			l.ro("Device", p.Deviceset+p.Device)
			l.ro("Footprint", e.partPackage(p))
			l.ro("Library", p.Library)
		}
	case *eagle.Element:
		l.section("Device")
		l.add(Property{Name: "Name", Key: "Device Name", Value: o.Name, set: rename(o.Name), command: true})
		l.ro("Footprint", o.Package)
		l.ro("Library", o.Library)
		l.add(Property{Name: "Value", Key: "Device Value", Value: o.Value, ReadOnly: true})
		l.check("Populate", func() bool { return o.Populate }, func(b bool) { o.Populate = b })
		l.check("Locked", func() bool { return o.Locked }, func(b bool) { o.Locked = b })
		l.ro("Description", e.packageDescription(o))
	}
}

// viaDiameters are a via's diameters on the outer and inner layers, from
// its own diameter or the design rules' restring.
func (e *Editor) viaDiameters(v *eagle.Via) (eagle.Coord, eagle.Coord) {
	r := rules.New()
	if b := e.File.Drawing.Board; b != nil && b.Designrules != nil {
		r = rules.FromEagle(b.Designrules)
	}
	return coord(r.ViaDiameter(v.Drill.MM(), v.Diameter.MM(), false)), coord(r.ViaDiameter(v.Drill.MM(), v.Diameter.MM(), true))
}

func frameBorder(f *eagle.Frame) string {
	switch {
	case f.BorderLeft && f.BorderTop && f.BorderRight && f.BorderBottom:
		return "all"
	case !f.BorderLeft && !f.BorderTop && !f.BorderRight && !f.BorderBottom:
		return "none"
	}
	var s []string
	for _, b := range []struct {
		on   bool
		name string
	}{{f.BorderLeft, "left"}, {f.BorderTop, "top"}, {f.BorderRight, "right"}, {f.BorderBottom, "bottom"}} {
		if b.on {
			s = append(s, b.name)
		}
	}
	return strings.Join(s, " ")
}

func setFrameBorder(f *eagle.Frame, v string) {
	v = strings.ToLower(v)
	all := v == "all"
	has := func(s string) bool { return all || strings.Contains(v, s) }
	f.BorderLeft, f.BorderTop, f.BorderRight, f.BorderBottom = has("left"), has("top"), has("right"), has("bottom")
}

// packageDescription is the first line of an element's footprint
// description.
func (e *Editor) packageDescription(el *eagle.Element) string {
	b := e.File.Drawing.Board
	if b == nil || b.Libraries == nil {
		return ""
	}
	for _, l := range b.Libraries.Libraries {
		if l.Name.Or("") != el.Library || l.Packages == nil {
			continue
		}
		for _, p := range l.Packages.Packages {
			if p.Name == el.Package && p.Description != nil {
				s := strings.TrimSpace(stripMarkup(p.Description.Text))
				if i := strings.IndexByte(s, '\n'); i >= 0 {
					s = s[:i]
				}
				return strings.Join(strings.Fields(s), " ")
			}
		}
	}
	return ""
}
