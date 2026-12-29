package scene

import (
	"math"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/font"
	"beagle/internal/geom"
)

// Schematic drawing constants. These follow Eagle's conventions for pins,
// junctions and frames; they are calibrated against Eagle's own exports.
var (
	PinLength = map[string]float64{"point": 0, "short": 2.54, "middle": 5.08, "long": 7.62}
	// PinWidth is the line width of a pin.
	PinWidth = 0.1524
	// PinNameSize and PinPadSize are the text sizes of pin names and pad
	// numbers.
	PinNameSize = 1.524
	PinPadSize  = 1.524
	// PinPadInset is how far before the pin's inner end the pad number ends;
	// PinPadRaise is its baseline height above the pin line.
	PinPadInset = 2.43
	// PinPadMinShift moves the pad number when it is clamped at the origin.
	PinPadMinShift = 0.29
	PinPadRaise    = 0.38
	// PinNameGap is the distance from the pin's inner end to its name.
	PinNameGap = 2.33
	// JunctionDiameter is the diameter of a net junction dot.
	JunctionDiameter = 1.016
	// DotRadius is the radius of an inverting pin's dot.
	DotRadius = 1.016
	// ClockLength and ClockHalfHeight size the clock wedge.
	ClockLength     = 2.0
	ClockHalfHeight = 1.016
	// XrefHeight is the flag height of cross-reference labels per text size.
	XrefHeight = 1.78
	// FrameBorder is the width of a frame's labeled border.
	FrameBorder = 3.81
	// FrameOuterWidth and FrameInnerWidth are the frame line widths.
	FrameOuterWidth = 0.36
	FrameInnerWidth = 0.12
)

// Schematic layer numbers.
const (
	LayerNets    = 91
	LayerBusses  = 92
	LayerPins    = 93
	LayerSymbols = 94
	LayerNames   = 95
	LayerValues  = 96
)

type schLib struct {
	symbols    map[string]*eagle.Symbol
	devicesets map[string]*eagle.Deviceset
}

// Schematic flattens one sheet (0-based) of a schematic drawing.
func Schematic(e *eagle.Eagle, sheet int) *Scene {
	s := &Scene{Bounds: geom.EmptyRect(), VectorFont: alwaysVector(e.Drawing), VerticalDown: verticalDown(e.Drawing), ReadableMirror: true}
	if e.Drawing == nil || e.Drawing.Schematic == nil {
		return s
	}
	sch := e.Drawing.Schematic
	if sch.Sheets == nil || sheet < 0 || sheet >= len(sch.Sheets.Sheets) {
		return s
	}
	sh := sch.Sheets.Sheets[sheet]
	s.vars = drawingVars(e, sheet)

	libs := map[libKey]*schLib{}
	if sch.Libraries != nil {
		for _, l := range sch.Libraries.Libraries {
			sl := &schLib{symbols: map[string]*eagle.Symbol{}, devicesets: map[string]*eagle.Deviceset{}}
			if l.Symbols != nil {
				for _, sy := range l.Symbols.Symbols {
					sl.symbols[sy.Name] = sy
				}
			}
			if l.Devicesets != nil {
				for _, d := range l.Devicesets.Devicesets {
					sl.devicesets[d.Name] = d
				}
			}
			libs[libKey{l.Name.Or(""), l.Urn}] = sl
		}
	}
	findLib := func(name, urn string) *schLib {
		if l := libs[libKey{name, urn}]; l != nil {
			return l
		}
		for k, v := range libs {
			if k.name == name {
				return v
			}
		}
		return nil
	}
	parts := map[string]*eagle.Part{}
	if sch.Parts != nil {
		for _, p := range sch.Parts.Parts {
			parts[p.Name] = p
		}
	}

	if sh.Plain != nil {
		for _, it := range sh.Plain.Items {
			addSchPlain(s, it, geom.Identity, nil, s.vars)
		}
	}
	if sh.Instances != nil {
		for _, inst := range sh.Instances.Instances {
			p := parts[inst.Part]
			if p == nil {
				continue
			}
			l := findLib(p.Library, p.LibraryUrn)
			if l == nil {
				continue
			}
			ds := l.devicesets[p.Deviceset]
			if ds == nil || ds.Gates == nil {
				continue
			}
			var gate *eagle.Gate
			for _, g := range ds.Gates.Gates {
				if g.Name == inst.Gate {
					gate = g
				}
			}
			if gate == nil {
				continue
			}
			sym := l.symbols[gate.Symbol]
			if sym == nil {
				continue
			}
			vp, populated := variantPart(p, sch.Variantdefs.Current())
			addInstance(s, inst, vp, ds, gate, sym)
			if !populated {
				addUnpopulatedMark(s, inst, sym)
			}
		}
	}
	addModuleinsts(s, sch, sh)
	if sh.Nets != nil {
		for _, n := range sh.Nets.Nets {
			for _, seg := range n.Segments {
				addSegment(s, seg, n.Name, LayerNets, n)
			}
		}
	}
	if sh.Busses != nil {
		for _, b := range sh.Busses.Buses {
			for _, seg := range b.Segments {
				addSegment(s, seg, b.Name, LayerBusses, b)
			}
		}
	}
	return s
}

func addSchPlain(s *Scene, it eagle.Elem, t geom.Xform, owner any, lookup func(string) (string, bool)) {
	switch o := it.(type) {
	case *eagle.Text:
		v := o.Text
		if lookup != nil {
			v = Substitute(v, lookup)
		}
		spec := textSpec(o, v, t)
		// With its box as Eagle takes it, as a board text's (dialogs open
		// beside it).
		sh, prim := s.textPrim(spec)
		s.add(Item{Layer: o.Layer, Shape: sh, Ref: o, Owner: owner, TextSize: spec.Size, Prim: prim})
	case *eagle.Frame:
		addFrame(s, o, t, owner)
	default:
		addPlain(s, it, t, owner)
	}
}

// DefaultValue returns a part's value when none is set: the deviceset name
// with the technology substituted for '*' (or appended) and the device name substituted
// for '?' (or appended when there is no '?').
func DefaultValue(ds *eagle.Deviceset, device, technology string) string {
	n := ds.Name
	if strings.Contains(n, "*") {
		n = strings.ReplaceAll(n, "*", technology)
	} else {
		n += technology
	}
	if strings.Contains(n, "?") {
		return strings.ReplaceAll(n, "?", device)
	}
	return n + device
}

func addInstance(s *Scene, inst *eagle.Instance, p *eagle.Part, ds *eagle.Deviceset, gate *eagle.Gate, sym *eagle.Symbol) {
	t := placement(inst.X, inst.Y, inst.Rot)
	name := InstanceName(p.Name, ds, gate.Name)
	value := p.Value.Or("")
	if !p.Value.Set && !ds.Uservalue {
		// User-value parts without a value show nothing; others show the
		// deviceset-derived default.
		value = DefaultValue(ds, p.Device, p.Technology)
	}
	attrs := map[string]string{}
	for _, a := range p.Attributes {
		attrs[strings.ToUpper(a.Name)] = a.Value.Or("")
	}
	lookup := func(key string) (string, bool) {
		switch key {
		case "NAME":
			return name, true
		case "VALUE":
			return value, true
		case "PART":
			return p.Name, true
		case "GATE":
			return gate.Name, true
		}
		if v, ok := attrs[key]; ok {
			return v, true
		}
		return "", false
	}
	lookup = withVars(lookup, s.vars)
	smashed := map[string]bool{}
	if inst.Smashed {
		for _, a := range inst.Attributes {
			smashed[strings.ToUpper(a.Name)] = true
		}
	}
	pads := map[string]string{}
	if ds.Devices != nil {
		for _, d := range ds.Devices.Devices {
			if d.Name != p.Device || d.Connects == nil {
				continue
			}
			for _, c := range d.Connects.Connects {
				if c.Gate == gate.Name {
					// One pin may connect to several pads ("1 2 3").
					// Several pads show as "first*last".
					if ps := strings.Fields(c.Pad); len(ps) > 1 {
						pads[c.Pin] = ps[0] + "*" + ps[len(ps)-1]
					} else {
						pads[c.Pin] = c.Pad
					}
				}
			}
		}
	}
	for _, it := range sym.Items {
		switch o := it.(type) {
		case *eagle.Pin:
			addPin(s, o, t, inst, pads[o.Name])
		case *eagle.Text:
			if inst.Smashed && strings.HasPrefix(o.Text, ">") {
				// A smashed part shows its placeholders only through its
				// attributes; deleted attributes are not shown at all.
				continue
			}
			addSchPlain(s, o, t, inst, lookup)
		default:
			addSchPlain(s, it, t, inst, lookup)
		}
	}
	for _, a := range inst.Attributes {
		if !a.X.Set || !a.Layer.Set || a.Display == "off" {
			continue
		}
		val, _ := lookup(strings.ToUpper(a.Name))
		switch a.Display {
		case "name":
			val = a.Name
		case "both":
			val = a.Name + "=" + val
		}
		spec := TextSpec{
			Value:    val,
			Font:     a.Font.Or("proportional"),
			Size:     a.Size.Or(0).MM(),
			Ratio:    a.Ratio.Or(8),
			Distance: 50,
			Align:    a.Align,
			Spin:     a.Rot.Spin,
			Place:    placement(a.X.V, a.Y.Or(0), a.Rot),
		}
		sh, _ := s.text(spec)
		s.add(Item{Layer: a.Layer.V, Shape: sh, Ref: a, Owner: inst, TextSize: spec.Size})
	}
}

// addPin draws a pin: its line from the connection point inward, the
// function decoration, and the name and pad texts.
func addPin(s *Scene, p *eagle.Pin, t geom.Xform, owner any, pad string) {
	pt0 := pt(p.X, p.Y)
	pl := geom.Placement(pt0.X, pt0.Y, p.Rot.Mirror, p.Rot.Angle).Then(t)
	length := PinLength[p.Length]
	lineEnd := length
	if p.Function == "dot" || p.Function == "dotclk" {
		lineEnd = math.Max(length-2*DotRadius, 0)
	}
	if lineEnd > 0 {
		s.add(Item{Layer: LayerSymbols, Shape: geom.Shape{geom.Capsule(pl.Apply(geom.Pt{}), pl.Apply(geom.Pt{X: lineEnd}), PinWidth)}, Ref: p, Owner: owner})
	}
	if p.Function == "dot" || p.Function == "dotclk" {
		c := pl.Apply(geom.Pt{X: length - DotRadius})
		s.add(Item{Layer: LayerSymbols, Shape: geom.Ring(c, DotRadius, PinWidth), Ref: p, Owner: owner})
	}
	if p.Function == "clk" || p.Function == "dotclk" {
		// Clock wedge inside the body.
		a := pl.Apply(geom.Pt{X: length, Y: ClockHalfHeight})
		b := pl.Apply(geom.Pt{X: length + ClockLength, Y: 0})
		c := pl.Apply(geom.Pt{X: length, Y: -ClockHalfHeight})
		s.add(Item{Layer: LayerSymbols, Shape: geom.Shape{geom.Capsule(a, b, PinWidth), geom.Capsule(b, c, PinWidth)}, Ref: p, Owner: owner})
	}
	// Connection point marker on the Pins layer.
	s.add(Item{Layer: LayerPins, Shape: geom.Ring(pl.Apply(geom.Pt{}), 0.4, 0.1), Ref: p, Owner: owner})

	showName := p.Visible == "both" || p.Visible == "pin"
	showPad := p.Visible == "both" || p.Visible == "pad"
	if showName && p.Name != "" {
		name := p.Name
		if i := strings.IndexByte(name, '@'); i >= 0 {
			name = name[:i] // "GND@1": several pins share a name
		}
		spec := TextSpec{
			Value: name, Font: "proportional", Size: PinNameSize, Ratio: 8, Distance: 50,
			Align: "center-left",
			Place: geom.Translate(length+PinNameGap, 0).Then(pl),
		}
		sh, _ := s.text(spec)
		s.add(Item{Layer: LayerNames, Shape: sh, Ref: p, Owner: owner, TextSize: spec.Size})
	}
	if showPad && length > 0 && pad != "" {
		// Right-aligned before the inner end, but never starting before the
		// connection point.
		w := font.Advance(pad, font.KindOf(pfont(s)), PinPadSize, 8)
		x := length - PinPadInset
		if p.Length == "short" {
			// Short pins center the number on the pin.
			x = length/2 + w/2 - PinPadMinShift
		}
		// The number stays above (or left of) the pin line in the drawing,
		// also for pins pointing left or down.
		y, align := PinPadRaise, "bottom-right"
		if a := pl.Angle(); a > 90+1e-9 && a <= 270+1e-9 {
			y, align = -PinPadRaise, "top-right"
		}
		spec := TextSpec{
			Value: pad, Font: "proportional", Size: PinPadSize, Ratio: 8, Distance: 50,
			Align: align,
			Place: geom.Translate(x, y).Then(pl),
		}
		sh, _ := s.text(spec)
		s.add(Item{Layer: LayerNames, Shape: sh, Ref: p, Owner: owner, TextSize: spec.Size})
	}
}

func addSegment(s *Scene, seg *eagle.Segment, name string, layer int, owner any) {
	for _, it := range seg.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			s.add(wireItem(o, geom.Identity, owner))
		case *eagle.Junction:
			s.add(Item{Layer: layer, Shape: geom.Shape{geom.Disc(pt(o.X, o.Y), JunctionDiameter/2)}, Ref: o, Owner: owner})
		case *eagle.Label:
			if o.Xref {
				addXref(s, o, name, owner)
				continue
			}
			spec := TextSpec{
				Value: name, Font: o.Font, Size: o.Size.MM(), Ratio: o.Ratio, Distance: 50,
				Align: o.Align, Spin: o.Rot.Spin,
				Place: placement(o.X, o.Y, o.Rot),
			}
			sh, _ := s.text(spec)
			s.add(Item{Layer: o.Layer, Shape: sh, Ref: o, Owner: owner, TextSize: spec.Size})
		}
	}
}

// addXref draws a cross-reference label: a flag whose tip is at the label
// position, with the net name vertically centered inside it. The flag is
// XrefHeight*size tall; the text starts after the pointed part.
func addXref(s *Scene, o *eagle.Label, name string, owner any) {
	size := o.Size.MM()
	h := XrefHeight * size
	pad := 0.26 * size
	pl := placement(o.X, o.Y, o.Rot)
	spec := TextSpec{
		Value: name, Font: o.Font, Size: size, Ratio: o.Ratio, Distance: 50,
		Align: "center-left", Spin: o.Rot.Spin,
		Place: geom.Translate(h/2+pad, 0).Then(pl),
	}
	sh, box := s.text(spec)
	s.add(Item{Layer: o.Layer, Shape: sh, Ref: o, Owner: owner})
	textW := box[0].Dist(box[1])
	right := h/2 + pad + textW + pad
	w := 0.1524
	p := func(x, y float64) geom.Pt { return pl.Apply(geom.Pt{X: x, Y: y}) }
	tip, ul, ur, lr, ll := p(0, 0), p(h/2, h/2), p(right, h/2), p(right, -h/2), p(h/2, -h/2)
	s.add(Item{Layer: o.Layer, Ref: o, Owner: owner, Shape: geom.Shape{
		geom.Capsule(tip, ul, w), geom.Capsule(ul, ur, w), geom.Capsule(ur, lr, w),
		geom.Capsule(lr, ll, w), geom.Capsule(ll, tip, w),
	}})
}

// addFrame draws a drawing frame: the outer border, an inner border, and
// the column numbers and row letters in the margin.
func addFrame(s *Scene, f *eagle.Frame, t geom.Xform, owner any) {
	x1, y1, x2, y2 := f.X1.MM(), f.Y1.MM(), f.X2.MM(), f.Y2.MM()
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	w := FrameInnerWidth
	line := func(a, b geom.Pt) geom.Contour { return geom.Capsule(t.Apply(a), t.Apply(b), w) }
	var sh geom.Shape
	rect := func(ax, ay, bx, by float64) {
		sh = append(sh,
			line(geom.Pt{X: ax, Y: ay}, geom.Pt{X: bx, Y: ay}),
			line(geom.Pt{X: bx, Y: ay}, geom.Pt{X: bx, Y: by}),
			line(geom.Pt{X: bx, Y: by}, geom.Pt{X: ax, Y: by}),
			line(geom.Pt{X: ax, Y: by}, geom.Pt{X: ax, Y: ay}))
	}
	w = FrameOuterWidth
	rect(x1, y1, x2, y2)
	w = FrameInnerWidth
	b := FrameBorder
	ix1, iy1, ix2, iy2 := x1, y1, x2, y2
	if f.BorderLeft {
		ix1 += b
	}
	if f.BorderRight {
		ix2 -= b
	}
	if f.BorderBottom {
		iy1 += b
	}
	if f.BorderTop {
		iy2 -= b
	}
	rect(ix1, iy1, ix2, iy2)
	labelSize := b * 0.7
	text := func(v string, x, y float64) {
		spec := TextSpec{Value: v, Font: "proportional", Size: labelSize, Ratio: 8, Distance: 50, Align: "center", Place: geom.Translate(x, y).Then(t)}
		ts, _ := s.text(spec)
		sh = append(sh, ts...)
	}
	if f.Columns > 0 {
		cw := (ix2 - ix1) / float64(f.Columns)
		for i := 0; i < f.Columns; i++ {
			cx := ix1 + cw*(float64(i)+0.5)
			if i > 0 {
				xx := ix1 + cw*float64(i)
				if f.BorderTop {
					sh = append(sh, line(geom.Pt{X: xx, Y: iy2}, geom.Pt{X: xx, Y: y2}))
				}
				if f.BorderBottom {
					sh = append(sh, line(geom.Pt{X: xx, Y: y1}, geom.Pt{X: xx, Y: iy1}))
				}
			}
			label := itoa(i + 1)
			if f.BorderTop {
				text(label, cx, (iy2+y2)/2)
			}
			if f.BorderBottom {
				text(label, cx, (y1+iy1)/2)
			}
		}
	}
	if f.Rows > 0 {
		rh := (iy2 - iy1) / float64(f.Rows)
		for i := 0; i < f.Rows; i++ {
			cy := iy2 - rh*(float64(i)+0.5)
			if i > 0 {
				yy := iy2 - rh*float64(i)
				if f.BorderLeft {
					sh = append(sh, line(geom.Pt{X: x1, Y: yy}, geom.Pt{X: ix1, Y: yy}))
				}
				if f.BorderRight {
					sh = append(sh, line(geom.Pt{X: ix2, Y: yy}, geom.Pt{X: x2, Y: yy}))
				}
			}
			label := string(rune('A' + i%26))
			if f.BorderLeft {
				text(label, (x1+ix1)/2, cy)
			}
			if f.BorderRight {
				text(label, (ix2+x2)/2, cy)
			}
		}
	}
	s.add(Item{Layer: f.Layer, Shape: sh, Ref: f, Owner: owner})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// pfont is the font used for pin texts.
func pfont(s *Scene) string {
	if s.VectorFont {
		return "vector"
	}
	return "proportional"
}

// InstanceName is a gate instance's name as Eagle shows it (>NAME, ERC):
// the part followed by the gate's name (IC9D, IC1P), except for the only
// gate of a device that isn't a "request" gate (a device with gates
// G$1 and P: IC2 and IC2P).
func InstanceName(part string, ds *eagle.Deviceset, gate string) string {
	if ds == nil || ds.Gates == nil || len(ds.Gates.Gates) < 2 {
		return part
	}
	regular, isRegular := 0, false
	for _, g := range ds.Gates.Gates {
		if g.Addlevel != "request" {
			regular++
			if g.Name == gate {
				isRegular = true
			}
		}
	}
	if regular == 1 && isRegular {
		return part
	}
	return part + gate
}
