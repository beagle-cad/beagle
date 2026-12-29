package scene

import (
	"math"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
)

// BoardOptions controls board scene building.
type BoardOptions struct {
	// Rules overrides the board's own design rules when non-nil.
	Rules *rules.Rules
	// VectorFont draws all texts in the vector font (CAM output).
	VectorFont bool
	// StoredAirwires shows the airwires stored in the signals (wires on
	// layer 19) instead of working them out: what Eagle's editor window
	// shows, which works out a signal's airwires again only when an
	// operation changes it or RATSNEST runs (a board saved after RATSNEST
	// with its polygons poured keeps the airwires the pour left, none
	// where the pour joins).
	StoredAirwires bool
}

// libKey identifies a library inside a design: Eagle allows several
// libraries with the same name when they come from different sources.
type libKey struct{ name, urn string }

// Board flattens a board drawing.
func Board(e *eagle.Eagle, opt BoardOptions) *Scene {
	s := &Scene{Bounds: geom.EmptyRect(), VectorFont: opt.VectorFont || alwaysVector(e.Drawing), VerticalDown: verticalDown(e.Drawing)}
	s.vars = drawingVars(e, -1)
	if e.Drawing == nil || e.Drawing.Board == nil {
		return s
	}
	b := e.Drawing.Board
	r := opt.Rules
	if r == nil {
		r = rules.FromEagle(b.Designrules)
	}
	libs := map[libKey]*eagle.Library{}
	if b.Libraries != nil {
		for _, l := range b.Libraries.Libraries {
			libs[libKey{l.Name.Or(""), l.Urn}] = l
		}
	}
	lookupPkg := func(el *eagle.Element) *eagle.Package {
		l := libs[libKey{el.Library, el.LibraryUrn}]
		if l == nil {
			// Older files match by name only.
			for k, v := range libs {
				if k.name == el.Library {
					l = v
					break
				}
			}
		}
		if l == nil || l.Packages == nil {
			return nil
		}
		for _, p := range l.Packages.Packages {
			if p.Name == el.Package {
				return p
			}
		}
		return nil
	}

	// Plain objects.
	if b.Plain != nil {
		for _, it := range b.Plain.Items {
			addPlain(s, it, geom.Identity, nil)
		}
	}

	// Elements.
	if b.Elements != nil {
		for _, el := range b.Elements.Elements {
			pkg := lookupPkg(el)
			if pkg == nil {
				continue
			}
			start := len(s.Items)
			addElement(s, el, pkg, r)
			dropUnpopulated(s, el, start)
		}
	}

	// Signals.
	if b.Signals != nil {
		for _, sig := range b.Signals.Signals {
			for _, it := range sig.Items {
				switch o := it.(type) {
				case *eagle.Wire:
					if opt.StoredAirwires && o.Layer == 19 {
						s.add(storedAirwire(sig, o))
						continue
					}
					s.add(Item{Layer: o.Layer, Shape: wireShape(o, geom.Identity), Ref: o, Owner: sig})
				case *eagle.Via:
					addVia(s, o, sig, r)
				case *eagle.Polygon:
					s.add(Item{Layer: o.Layer, Shape: polygonEdges(o, geom.Identity), Ref: o, Owner: sig, Unpoured: true})
				}
			}
		}
	}
	// Holes get stop mask openings on both sides.
	for _, d := range s.Drills {
		if h, ok := d.Ref.(*eagle.Hole); ok {
			dia := d.Dia + 2*r.StopFrame(d.Dia)
			for _, l := range []int{29, 30} {
				s.add(Item{Layer: l, Shape: geom.Shape{geom.Disc(d.At, dia/2)}, Ref: h, At: d.At, Prim: &Prim{Kind: "disc", W: dia, H: dia, Xf: geom.Translate(d.At.X, d.At.Y)}})
			}
		}
	}
	if opt.StoredAirwires {
		s.storedAirwires = true
	} else {
		AddAirwires(s, Airwires(b, s))
	}
	return s
}

func addPlain(s *Scene, it eagle.Elem, t geom.Xform, owner any) {
	switch o := it.(type) {
	case *eagle.Wire:
		s.add(wireItem(o, t, owner))
	case *eagle.Circle:
		s.add(Item{Layer: o.Layer, Shape: circleShape(o, t), Ref: o, Owner: owner})
	case *eagle.Rectangle:
		s.add(Item{Layer: o.Layer, Shape: rectShape(o, t), Ref: o, Owner: owner, Prim: rectPrim(o, t)})
	case *eagle.Polygon:
		s.add(Item{Layer: o.Layer, Shape: polygonShape(o, t), Ref: o, Owner: owner})
	case *eagle.Text:
		v := o.Text
		if s.vars != nil && owner == nil {
			v = Substitute(v, s.vars)
		}
		sh, prim := s.textPrim(textSpec(o, v, t))
		s.add(Item{Layer: o.Layer, Shape: sh, Ref: o, Owner: owner, Prim: prim})
	case *eagle.Hole:
		addHole(s, o, t, owner)
	case *eagle.Spline:
		s.add(splineItem(o, t, owner))
	}
}

func textSpec(o *eagle.Text, value string, t geom.Xform) TextSpec {
	return TextSpec{
		Value:    value,
		Font:     o.Font,
		Size:     o.Size.MM(),
		Ratio:    o.Ratio,
		Distance: o.Distance,
		Align:    o.Align,
		Spin:     o.Rot.Spin,
		Place:    placement(o.X, o.Y, o.Rot).Then(t),
	}
}

func addHole(s *Scene, h *eagle.Hole, t geom.Xform, owner any) {
	c := t.Apply(pt(h.X, h.Y))
	d := h.Drill.MM()
	s.Drills = append(s.Drills, DrillHit{At: c, Dia: d, Plated: false, Ref: h})
	// Holes show on the Holes layer and as board outline (Dimension).
	s.add(Item{Layer: 45, Shape: geom.Shape{geom.Disc(c, d/2)}, Kind: Hairline, Ref: h, Owner: owner})
	s.add(Item{Layer: 20, Shape: geom.Shape{geom.Disc(c, d/2)}, Kind: Hairline, Ref: h, Owner: owner})
}

func addElement(s *Scene, el *eagle.Element, pkg *eagle.Package, r *rules.Rules) {
	addElementV(s, el, pkg, r, false)
}

// addElementV draws a package as placed by el. With literal set,
// placeholder texts (>NAME, >VALUE) are shown as written, as in the
// library editor.
func addElementV(s *Scene, el *eagle.Element, pkg *eagle.Package, r *rules.Rules, literal bool) {
	t := placement(el.X, el.Y, el.Rot)
	mirrored := el.Rot.Mirror
	lay := func(l int) int {
		if mirrored {
			return mirrorLayer(l)
		}
		return l
	}
	attrs := map[string]*eagle.Attribute{}
	for _, a := range el.Attributes {
		attrs[strings.ToUpper(a.Name)] = a
	}
	lookup := func(key string) (string, bool) {
		if literal {
			return "", false
		}
		switch key {
		case "NAME":
			return el.Name, true
		case "VALUE":
			return el.Value, true
		case "PACKAGE":
			return el.Package, true
		}
		if a, ok := attrs[key]; ok {
			return a.Value.Or(""), true
		}
		return "", false
	}
	if !literal {
		lookup = withVars(lookup, s.vars)
	}
	for _, it := range pkg.Items {
		switch o := it.(type) {
		case *eagle.Pad:
			addPad(s, o, el, t, r)
		case *eagle.Smd:
			addSmd(s, o, el, t, lay(o.Layer), r)
		case *eagle.Text:
			if el.Smashed && strings.HasPrefix(o.Text, ">") && !literal {
				// A smashed element shows placeholders only through its
				// attributes.
				continue
			}
			sh, prim := s.textPrim(textSpec(o, Substitute(o.Text, lookup), t))
			s.add(Item{Layer: lay(o.Layer), Shape: sh, Ref: o, Owner: el, Prim: prim})
		case *eagle.Wire:
			s.add(Item{Layer: lay(o.Layer), Shape: wireShape(o, t), Ref: o, Owner: el})
		case *eagle.Circle:
			s.add(Item{Layer: lay(o.Layer), Shape: circleShape(o, t), Ref: o, Owner: el})
		case *eagle.Rectangle:
			s.add(Item{Layer: lay(o.Layer), Shape: rectShape(o, t), Ref: o, Owner: el, Prim: rectPrim(o, t)})
		case *eagle.Polygon:
			s.add(Item{Layer: lay(o.Layer), Shape: polygonShape(o, t), Ref: o, Owner: el})
		case *eagle.Hole:
			addHole(s, o, t, el)
		}
	}
	// Smashed attributes are positioned independently in board coordinates.
	for _, a := range el.Attributes {
		if !a.X.Set || !a.Layer.Set || a.Display == "off" {
			continue
		}
		key := strings.ToUpper(a.Name)
		val, _ := lookup(key)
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
		sh, prim := s.textPrim(spec)
		s.add(Item{Layer: a.Layer.V, Shape: sh, Ref: a, Owner: el, Prim: prim})
	}
}

// padOutline returns a pad's copper shape centered at the origin, before
// the pad's own rotation.
func padOutline(shape string, dia, elong float64) geom.Contour {
	switch shape {
	case "square":
		return geom.RectShape(-dia/2, -dia/2, dia/2, dia/2)
	case "octagon":
		return geom.Octagon(dia, dia)
	case "long":
		return geom.Stadium(dia*(1+elong), dia)
	case "offset":
		l := dia * (1 + elong)
		c := geom.Stadium(l, dia)
		off := (l - dia) / 2
		for i := range c {
			c[i].X += off
		}
		return c
	}
	return geom.Disc(geom.Pt{}, dia/2)
}

func addPad(s *Scene, p *eagle.Pad, el *eagle.Element, t geom.Xform, r *rules.Rules) {
	drill := p.Drill.MM()
	lib := p.Diameter.MM()
	pt0 := pt(p.X, p.Y)
	pl := geom.Placement(pt0.X, pt0.Y, p.Rot.Mirror, p.Rot.Angle).Then(t)
	// A mirrored element puts the package's top side on the bottom.
	topK, botK := rules.Top, rules.Bottom
	topSide, botSide := TopSide, BottomSide
	if el.Rot.Mirror {
		topK, botK = rules.Bottom, rules.Top
	}
	for _, side := range []struct {
		k    rules.LayerKind
		side Side
	}{{topK, topSide}, {botK, botSide}, {rules.Inner, InnerSide}} {
		shape := r.PadShape(p.Shape, p.First, side.k)
		dia := r.PadDiameter(drill, lib, side.k)
		out := padOutline(shape, dia, r.Elongation(shape))
		sh := geom.Shape{out}.Transform(pl)
		s.add(Item{Layer: 17, Side: side.side, Shape: sh, Ref: p, Owner: el, At: pl.Apply(geom.Pt{}), Prim: padPrim(shape, dia, r.Elongation(shape), pl)})
		if side.k != rules.Inner && p.Stop {
			// Solder stop opening, grown by the stop frame.
			f := r.StopFrame(dia)
			so := padOutline(shape, dia+2*f, r.Elongation(shape))
			if shape == "long" || shape == "offset" {
				// Elongated pads grow by the frame on all sides.
				so = growStadium(shape, dia, r.Elongation(shape), f)
			}
			layer := 29
			if side.side == BottomSide {
				layer = 30
			}
			mp := padPrim(shape, dia+2*f, r.Elongation(shape), pl)
			if shape == "long" || shape == "offset" {
				mp.W, mp.H = dia*(1+r.Elongation(shape))+2*f, dia+2*f
			}
			s.add(Item{Layer: layer, Shape: geom.Shape{so}.Transform(pl), Ref: p, Owner: el, Prim: mp})
		}
	}
	c := t.ApplyTrunc(pt0)
	topShape := geom.Shape{padOutline(r.PadShape(p.Shape, p.First, rules.Top), r.PadDiameter(drill, lib, rules.Top), r.Elongation(p.Shape))}.Transform(pl)
	s.Contacts = append(s.Contacts, Contact{Element: el.Name, Pad: p.Name, At: c, Through: true, Top: true, Bottom: true, Shape: topShape, Ref: p})
	s.Drills = append(s.Drills, DrillHit{At: c, Dia: drill, Plated: true, Ref: p})
	s.add(Item{Layer: 17, Kind: Drill, Shape: geom.Shape{geom.Disc(c, drill/2)}, Ref: p, Owner: el})
	s.add(Item{Layer: 44, Shape: geom.Shape{geom.Disc(c, drill/2)}, Ref: p, Owner: el})
}

func growStadium(shape string, dia, elong, f float64) geom.Contour {
	l := dia * (1 + elong)
	c := geom.Stadium(l+2*f, dia+2*f)
	if shape == "offset" {
		off := (l - dia) / 2
		for i := range c {
			c[i].X += off
		}
	}
	return c
}

func addSmd(s *Scene, o *eagle.Smd, el *eagle.Element, t geom.Xform, layer int, r *rules.Rules) {
	dx, dy := o.Dx.MM(), o.Dy.MM()
	pl := geom.Placement(o.X.MM(), o.Y.MM(), o.Rot.Mirror, o.Rot.Angle).Then(t)
	rad := r.SmdCornerRadius(o.Roundness, dx, dy)
	copper := geom.Shape{geom.RoundRect(dx, dy, rad)}.Transform(pl)
	s.add(Item{Layer: layer, Shape: copper, Ref: o, Owner: el, At: pl.Apply(geom.Pt{}), Prim: smdPrim(dx, dy, rad, pl)})
	top := layer == 1
	s.Contacts = append(s.Contacts, Contact{Element: el.Name, Pad: o.Name, At: t.ApplyTrunc(pt(o.X, o.Y)), Top: top, Bottom: layer == 16, Shape: copper, Ref: o})
	if o.Stop {
		f := r.StopFrame(math.Min(dx, dy))
		l := 29
		if !top {
			l = 30
		}
		mr := rules.RoundedTo(rad+f*boolf(rad > 0), dx+2*f, dy+2*f)
		s.add(Item{Layer: l, Shape: geom.Shape{geom.RoundRect(dx+2*f, dy+2*f, mr)}.Transform(pl), Ref: o, Owner: el, Prim: smdPrim(dx+2*f, dy+2*f, mr, pl)})
	}
	if o.Cream {
		f := r.CreamFrame(math.Min(dx, dy))
		l := 31
		if !top {
			l = 32
		}
		if dx-2*f > 0 && dy-2*f > 0 {
			cr := rules.RoundedTo(math.Max(rad-f, 0), dx-2*f, dy-2*f)
			s.add(Item{Layer: l, Shape: geom.Shape{geom.RoundRect(dx-2*f, dy-2*f, cr)}.Transform(pl), Ref: o, Owner: el, Prim: smdPrim(dx-2*f, dy-2*f, cr, pl)})
		}
	}
}

func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func addVia(s *Scene, v *eagle.Via, sig *eagle.Signal, r *rules.Rules) {
	c := pt(v.X, v.Y)
	drill := v.Drill.MM()
	outer := r.ViaDiameter(drill, v.Diameter.MM(), false)
	inner := r.ViaDiameter(drill, v.Diameter.MM(), true)
	shape := func(d float64) geom.Contour {
		switch v.Shape {
		case "square":
			return geom.RectShape(c.X-d/2, c.Y-d/2, c.X+d/2, c.Y+d/2)
		case "octagon":
			oc := geom.Octagon(d, d)
			for i := range oc {
				oc[i] = oc[i].Add(c)
			}
			return oc
		}
		return geom.Disc(c, d/2)
	}
	vp := func(d float64) *Prim { return padPrim(v.Shape, d, 0, geom.Translate(c.X, c.Y)) }
	s.add(Item{Layer: 18, Side: TopSide, Shape: geom.Shape{shape(outer)}, Ref: v, Owner: sig, At: c, Prim: vp(outer)})
	s.add(Item{Layer: 18, Side: BottomSide, Shape: geom.Shape{shape(outer)}, Ref: v, Owner: sig, At: c, Prim: vp(outer)})
	s.add(Item{Layer: 18, Side: InnerSide, Shape: geom.Shape{geom.Disc(c, inner/2)}, Ref: v, Owner: sig, At: c, Prim: &Prim{Kind: "disc", W: inner, H: inner, Xf: geom.Translate(c.X, c.Y)}})
	if r.ViaHasStop(drill, v.Alwaysstop) {
		f := r.StopFrame(outer)
		s.add(Item{Layer: 29, Shape: geom.Shape{shape(outer + 2*f)}, Ref: v, Owner: sig, Prim: vp(outer + 2*f)})
		s.add(Item{Layer: 30, Shape: geom.Shape{shape(outer + 2*f)}, Ref: v, Owner: sig, Prim: vp(outer + 2*f)})
	}
	s.Drills = append(s.Drills, DrillHit{At: c, Dia: drill, Plated: true, Ref: v})
	s.add(Item{Layer: 18, Kind: Drill, Shape: geom.Shape{geom.Disc(c, drill/2)}, Ref: v, Owner: sig})
	s.add(Item{Layer: 44, Shape: geom.Shape{geom.Disc(c, drill/2)}, Ref: v, Owner: sig})
}

// ElementPlacement returns the transform that places an element's package.
func ElementPlacement(el *eagle.Element) geom.Xform { return placement(el.X, el.Y, el.Rot) }

// padPrim describes a pad (or its mask opening) of the given diameter.
func padPrim(shape string, dia, elong float64, pl geom.Xform) *Prim {
	switch shape {
	case "square":
		return &Prim{Kind: "rect", W: dia, H: dia, Xf: pl}
	case "octagon":
		return &Prim{Kind: "octagon", W: dia, H: dia, Xf: pl}
	case "long", "offset":
		return &Prim{Kind: shape, W: dia * (1 + elong), H: dia, Xf: pl}
	}
	return &Prim{Kind: "disc", W: dia, H: dia, Xf: pl}
}

// smdPrim describes an SMD (or its mask or paste opening).
func smdPrim(dx, dy, rad float64, pl geom.Xform) *Prim {
	switch {
	case rad < 0.001:
		// Eagle draws corners rounded by less than a micrometer square.
		return &Prim{Kind: "rect", W: dx, H: dy, Xf: pl}
	case dx == dy && rad >= dx/2-1e-9:
		return &Prim{Kind: "disc", W: dx, H: dy, Xf: pl}
	}
	return &Prim{Kind: "roundrect", W: dx, H: dy, R: rad, Xf: pl}
}

// rectPrim describes a rectangle.
func rectPrim(r *eagle.Rectangle, t geom.Xform) *Prim {
	x1, y1, x2, y2 := r.X1.MM(), r.Y1.MM(), r.X2.MM(), r.Y2.MM()
	rt := geom.Placement((x1+x2)/2, (y1+y2)/2, r.Rot.Mirror, r.Rot.Angle).Then(t)
	return &Prim{Kind: "rect", W: math.Abs(x2 - x1), H: math.Abs(y2 - y1), Xf: rt}
}
