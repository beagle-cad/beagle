package model

import (
	"math"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
	"beagle/internal/ulp"
)

// The drawing primitives: UL_WIRE, UL_ARC, UL_CIRCLE, UL_RECTANGLE,
// UL_FRAME, UL_DIMENSION, UL_HOLE, UL_POLYGON, UL_TEXT, UL_ATTRIBUTE,
// UL_GRID, UL_LAYER and UL_AREA. Objects inside an element or instance
// carry its placement and report drawing coordinates.

// code maps an attribute's text to Eagle's constant (0 when unknown).
func code(table []string, s string) int {
	for i, t := range table {
		if t == s {
			return i
		}
	}
	return 0
}

var (
	wireStyles = []string{"continuous", "longdash", "shortdash", "dashdot"}
	fonts      = []string{"vector", "proportional", "fixed"}
	aligns     = []string{"bottom-left", "bottom-center", "bottom-right", "center-left", "center",
		"center-right", "top-left", "top-center", "top-right"}
	pours     = []string{"solid", "hatch", "cutout"}
	dimTypes  = []string{"parallel", "horizontal", "vertical", "radius", "diameter", "angle", "leader"}
	gridUnits = []string{"mic", "mm", "mil", "inch"}
)

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// --- UL_WIRE and UL_ARC ----------------------------------------------------

func newWire(w *world, wi *eagle.Wire, x xf) *object {
	return newWireP(w, wi, x, true)
}

// newWireP makes a wire; pieces is false for the pieces of a wire (they
// can't be split again).
func newWireP(w *world, wi *eagle.Wire, x xf, pieces bool) *object {
	o := &object{typ: "UL_WIRE", ref: wi}
	curve := wi.Curve
	if x.mirrored() && curve != 0 {
		curve = -curve
	}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "x1", "y1", "x2", "y2":
			x1, y1 := x.pt(wi.X1, wi.Y1)
			x2, y2 := x.pt(wi.X2, wi.Y2)
			return cval(map[string]eagle.Coord{"x1": x1, "y1": y1, "x2": x2, "y2": y2}[n]), true
		case "width":
			return cval(wi.Width), true
		case "layer":
			return ival(x.layer(wi.Layer)), true
		case "style":
			return ival(code(wireStyles, wi.Style)), true
		case "curve":
			return rval(curve), true
		case "cap":
			return ival(capOf(wi)), true
		case "arc":
			if wi.Curve == 0 {
				return invalid("UL_ARC"), true
			}
			return ulp.Obj(newArc(wi, x, curve)), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		if n != "pieces" {
			return false
		}
		if !pieces {
			return true
		}
		each(wirePieces(wi), func(p *eagle.Wire) *object { return newWireP(w, p, x, false) }, f)
		return true
	}
	return o
}

// capOf is CAP_FLAT or CAP_ROUND; straight wires are always round.
func capOf(wi *eagle.Wire) int {
	if wi.Curve != 0 && wi.Cap == "flat" {
		return 0
	}
	return 1
}

// newArc makes the UL_ARC of a curved wire: angles counterclockwise with
// angle1 < angle2, swapping the ends of a clockwise wire.
func newArc(wi *eagle.Wire, x xf, curve float64) *object {
	x1, y1 := x.pt(wi.X1, wi.Y1)
	x2, y2 := x.pt(wi.X2, wi.Y2)
	p1 := geom.Pt{X: float64(x1), Y: float64(y1)}
	p2 := geom.Pt{X: float64(x2), Y: float64(y2)}
	a := geom.ArcFromChord(p1, p2, curve)
	a1 := a.Start
	if curve < 0 {
		a1 = a.Start + curve
		x1, y1, x2, y2 = x2, y2, x1, y1
	}
	a1 = angle(a1)
	a2 := a1 + math.Abs(curve)
	round := func(v float64) eagle.Coord { return eagle.Coord(math.Round(v)) }
	return &object{typ: "UL_ARC", ref: wi, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "angle1":
			return rval(a1), true
		case "angle2":
			return rval(a2), true
		case "cap":
			return ival(capOf(wi)), true
		case "layer":
			return ival(x.layer(wi.Layer)), true
		case "radius":
			return cval(round(a.R)), true
		case "width":
			return cval(wi.Width), true
		case "x1":
			return cval(x1), true
		case "y1":
			return cval(y1), true
		case "x2":
			return cval(x2), true
		case "y2":
			return cval(y2), true
		case "xc":
			return cval(round(a.C.X)), true
		case "yc":
			return cval(round(a.C.Y)), true
		}
		return ulp.Value{}, false
	}}
}

// wirePieces splits a dashed wire into its dashes (a continuous wire is
// its only piece). Curved dashed wires are split along the arc.
func wirePieces(wi *eagle.Wire) []*eagle.Wire {
	if wi.Style == "" || wi.Style == "continuous" {
		return []*eagle.Wire{wi}
	}
	p1, p2 := geom.Pt{X: wi.X1.MM(), Y: wi.Y1.MM()}, geom.Pt{X: wi.X2.MM(), Y: wi.Y2.MM()}
	pts := []geom.Pt{p1, p2}
	if wi.Curve != 0 {
		pts = geom.ArcFromChord(p1, p2, wi.Curve).Points()
	}
	var out []*eagle.Wire
	for _, run := range geom.DashedPolyline(pts, wi.Style, wi.Width.MM()) {
		for i := 0; i+1 < len(run); i++ {
			c := *wi
			c.Style, c.Curve = "continuous", 0
			c.X1, c.Y1 = eagle.FromMM(run[i].X), eagle.FromMM(run[i].Y)
			c.X2, c.Y2 = eagle.FromMM(run[i+1].X), eagle.FromMM(run[i+1].Y)
			out = append(out, &c)
		}
	}
	return out
}

// --- UL_CIRCLE, UL_RECTANGLE, UL_HOLE --------------------------------------

func newCircle(c *eagle.Circle, x xf) *object {
	return &object{typ: "UL_CIRCLE", ref: c, mem: func(n string) (ulp.Value, bool) {
		cx, cy := x.pt(c.X, c.Y)
		switch n {
		case "layer":
			return ival(x.layer(c.Layer)), true
		case "radius":
			return cval(c.Radius), true
		case "width":
			return cval(c.Width), true
		case "x":
			return cval(cx), true
		case "y":
			return cval(cy), true
		}
		return ulp.Value{}, false
	}}
}

// newRectangle: the corners keep the rectangle's own orientation around
// its (placed) center; angle gives the rotation.
func newRectangle(r *eagle.Rectangle, x xf) *object {
	return &object{typ: "UL_RECTANGLE", ref: r, mem: func(n string) (ulp.Value, bool) {
		cx, cy := x.pt((r.X1+r.X2)/2, (r.Y1+r.Y2)/2)
		hw, hh := absC(r.X2-r.X1)/2, absC(r.Y2-r.Y1)/2
		switch n {
		case "angle":
			return rval(angle(x.rot(r.Rot).Angle)), true
		case "layer":
			return ival(x.layer(r.Layer)), true
		case "x1":
			return cval(cx - hw), true
		case "y1":
			return cval(cy - hh), true
		case "x2":
			return cval(cx + hw), true
		case "y2":
			return cval(cy + hh), true
		}
		return ulp.Value{}, false
	}}
}

func absC(c eagle.Coord) eagle.Coord {
	if c < 0 {
		return -c
	}
	return c
}

func newHole(w *world, h *eagle.Hole, x xf) *object {
	return &object{typ: "UL_HOLE", ref: h, mem: func(n string) (ulp.Value, bool) {
		hx, hy := x.pt(h.X, h.Y)
		switch n {
		case "diameter":
			return layerIndex(int64(h.Drill), func(l int) int64 {
				if l == LayerTStop || l == LayerBStop {
					d := h.Drill.MM()
					return int64(eagle.FromMM(d + 2*w.boardRules().StopFrame(d)))
				}
				return 0
			}), true
		case "drill":
			return cval(h.Drill), true
		case "drillsymbol":
			return ival(0), true
		case "x":
			return cval(hx), true
		case "y":
			return cval(hy), true
		}
		return ulp.Value{}, false
	}}
}

// --- UL_FRAME, UL_DIMENSION -----------------------------------------------

func newFrame(f *eagle.Frame, x xf) *object {
	return &object{typ: "UL_FRAME", ref: f, mem: func(n string) (ulp.Value, bool) {
		x1, y1 := x.pt(f.X1, f.Y1)
		x2, y2 := x.pt(f.X2, f.Y2)
		switch n {
		case "columns":
			return ival(f.Columns), true
		case "rows":
			return ival(f.Rows), true
		case "border":
			b := 0
			for i, on := range []bool{f.BorderBottom, f.BorderRight, f.BorderTop, f.BorderLeft} {
				if on {
					b |= 1 << i
				}
			}
			return ival(b), true
		case "layer":
			return ival(x.layer(f.Layer)), true
		case "x1":
			return cval(min(x1, x2)), true
		case "y1":
			return cval(min(y1, y2)), true
		case "x2":
			return cval(max(x1, x2)), true
		case "y2":
			return cval(max(y1, y2)), true
		}
		return ulp.Value{}, false
	}, loop: emptyLoops("texts", "wires")}
}

// emptyLoops are loop members Beagle has nothing for (the generated
// geometry of frames and dimensions).
func emptyLoops(names ...string) func(string, []ulp.Value, func(ulp.Object) bool) bool {
	return func(n string, _ []ulp.Value, _ func(ulp.Object) bool) bool {
		for _, m := range names {
			if m == n {
				return true
			}
		}
		return false
	}
}

func newDimension(d *eagle.Dimension, x xf) *object {
	return &object{typ: "UL_DIMENSION", ref: d, mem: func(n string) (ulp.Value, bool) {
		pts := map[string]eagle.Coord{}
		pts["x1"], pts["y1"] = x.pt(d.X1, d.Y1)
		pts["x2"], pts["y2"] = x.pt(d.X2, d.Y2)
		pts["x3"], pts["y3"] = x.pt(d.X3, d.Y3)
		if c, ok := pts[n]; ok {
			return cval(c), true
		}
		switch n {
		case "dtype":
			return ival(code(dimTypes, d.Dtype)), true
		case "layer":
			return ival(x.layer(d.Layer)), true
		case "extlength":
			return cval(d.Extlength), true
		case "extoffset":
			return cval(d.Extoffset), true
		case "extwidth":
			return cval(d.Extwidth), true
		case "precision":
			return ival(d.Precision), true
		case "ratio":
			return ival(d.Textratio), true
		case "size":
			return cval(d.Textsize), true
		case "unit":
			return ival(code(gridUnits, d.Unit)), true
		case "visible":
			return bval(d.Visible), true
		case "width":
			return cval(d.Width), true
		}
		return ulp.Value{}, false
	}, loop: emptyLoops("texts", "wires")}
}

// --- UL_POLYGON -----------------------------------------------------------

func newPolygon(w *world, p *eagle.Polygon, x xf) *object {
	o := &object{typ: "UL_POLYGON", ref: p}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "isolate":
			return cval(p.Isolate.Or(0)), true
		case "layer":
			return ival(x.layer(p.Layer)), true
		case "orphans":
			return bval(p.Orphans), true
		case "pour":
			return ival(code(pours, p.Pour)), true
		case "rank":
			return ival(p.Rank), true
		case "spacing":
			// Not in the file: Eagle's default, 50 mil.
			return cval(p.Spacing.Or(eagle.FromMM(1.27))), true
		case "thermals":
			return bval(p.Thermals), true
		case "width":
			return cval(p.Width), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, args []ulp.Value, f func(ulp.Object) bool) bool {
		switch n {
		case "wires":
		case "contours":
			if fill, ok := w.h.Fills[p]; ok {
				idx := 0
				if len(args) > 0 {
					idx = int(args[0].AsInt())
				}
				each(contourWires(fill, p, idx), func(e *eagle.Wire) *object { return newWire(w, e, x) }, f)
				return true
			}
			// Not calculated (no RATSNEST): the outline as drawn, the
			// first (and only) positive polygon.
			if len(args) > 0 && args[0].AsInt() != 0 && args[0].AsInt() != 1 {
				return true
			}
		case "fillings":
			if fill, ok := w.h.Fills[p]; ok {
				each(fillingWires(fill, p), func(e *eagle.Wire) *object { return newWire(w, e, x) }, f)
			}
			return true
		default:
			return false
		}
		each(polygonEdges(p), func(e *eagle.Wire) *object { return newWire(w, e, x) }, f)
		return true
	}
	return o
}

// polygonEdges are a polygon's outline wires (a vertex's curve bends the
// edge to the next vertex).
func polygonEdges(p *eagle.Polygon) []*eagle.Wire {
	var out []*eagle.Wire
	n := len(p.Vertexes)
	for i, v := range p.Vertexes {
		nx := p.Vertexes[(i+1)%n]
		e := eagle.NewWire()
		e.X1, e.Y1, e.X2, e.Y2 = v.X, v.Y, nx.X, nx.Y
		e.Width, e.Layer, e.Curve = p.Width, p.Layer, v.Curve
		out = append(out, e)
	}
	return out
}

// --- UL_TEXT --------------------------------------------------------------

// Eagle's texts end lines with a newline alone; files may carry CR LF.
var crlf, lf = "\r\n", "\n"

// newText makes a text with the value it shows (placeholders resolved).
func newText(t *eagle.Text, value string, x xf) *object {
	value = strings.ReplaceAll(value, crlf, lf)
	return &object{typ: "UL_TEXT", ref: t, mem: func(n string) (ulp.Value, bool) {
		r := x.rot(t.Rot)
		tx, ty := x.pt(t.X, t.Y)
		switch n {
		case "align":
			return ival(code(aligns, t.Align)), true
		case "angle":
			return rval(angle(r.Angle)), true
		case "font":
			return ival(code(fonts, t.Font)), true
		case "layer":
			return ival(x.layer(t.Layer)), true
		case "linedistance":
			return ival(t.Distance), true
		case "mirror":
			return bval(r.Mirror), true
		case "ratio":
			return ival(t.Ratio), true
		case "size":
			return cval(t.Size), true
		case "spin":
			return bval(r.Spin), true
		case "value":
			return sval(value), true
		case "x":
			return cval(tx), true
		case "y":
			return cval(ty), true
		}
		return ulp.Value{}, false
	}, loop: func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		if n != "wires" {
			return false
		}
		each(textWires(t, value, x), func(wi *eagle.Wire) *object { return newWire(nil, wi, ident) }, f)
		return true
	}}
}

// textWires are the strokes of a text in the vector font.
func textWires(t *eagle.Text, value string, x xf) []*eagle.Wire {
	r := x.rot(t.Rot)
	tx, ty := x.pt(t.X, t.Y)
	paths, width := scene.TextPaths(scene.TextSpec{
		Value: value, Font: "vector", Size: t.Size.MM(), Ratio: t.Ratio, Distance: t.Distance,
		Align: t.Align, Spin: r.Spin, Place: geom.Placement(tx.MM(), ty.MM(), r.Mirror, r.Angle),
	})
	var out []*eagle.Wire
	for _, p := range paths {
		for i := 0; i+1 < len(p); i++ {
			wi := eagle.NewWire()
			wi.X1, wi.Y1 = eagle.FromMM(p[i].X), eagle.FromMM(p[i].Y)
			wi.X2, wi.Y2 = eagle.FromMM(p[i+1].X), eagle.FromMM(p[i+1].Y)
			wi.Width, wi.Layer = eagle.FromMM(width), x.layer(t.Layer)
			out = append(out, wi)
		}
	}
	return out
}

// attrText is the text a positioned (smashed) attribute shows.
func attrText(a *eagle.Attribute) *eagle.Text {
	t := eagle.NewText()
	t.X, t.Y = a.X.Or(0), a.Y.Or(0)
	t.Size, t.Layer = a.Size.Or(0), a.Layer.Or(0)
	t.Font = a.Font.Or("proportional")
	t.Ratio = a.Ratio.Or(8)
	t.Rot, t.Align = a.Rot, a.Align
	return t
}

// --- UL_ATTRIBUTE ---------------------------------------------------------

// attr is an attribute as a ULP sees it.
type attr struct {
	name, value, def string
	constant         bool
	display          int
	text             *eagle.Text // positioned text (instances and elements)
	ref              any
}

var displays = []string{"off", "value", "name", "both"}

func newAttribute(a attr) *object {
	return &object{typ: "UL_ATTRIBUTE", ref: a.ref, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "constant":
			return bval(a.constant), true
		case "defaultvalue":
			return sval(a.def), true
		case "display":
			return ival(a.display), true
		case "name":
			return sval(a.name), true
		case "value":
			return sval(a.value), true
		case "text":
			t := a.text
			if t == nil {
				t = eagle.NewText()
			}
			return ulp.Obj(newText(t, displayed(a), ident)), true
		}
		return ulp.Value{}, false
	}}
}

// displayed is an attribute's text as its display mode shows it.
func displayed(a attr) string {
	switch a.display {
	case 0:
		return ""
	case 2:
		return a.name
	case 3:
		return a.name + "=" + a.value
	}
	return a.value
}

// --- UL_GRID, UL_LAYER, UL_AREA -------------------------------------------

func newGrid(d *eagle.Drawing) *object {
	g := d.Grid
	if g == nil {
		g = eagle.NewGrid()
	}
	return &object{typ: "UL_GRID", ref: g, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "distance":
			return rval(g.Distance.Or(0.1)), true
		case "dots":
			return bval(g.Style == "dots"), true
		case "multiple":
			return ival(g.Multiple), true
		case "on":
			return bval(g.Display), true
		case "unit":
			return ival(code(gridUnits, g.Unit.Or("inch"))), true
		case "unitdist":
			return ival(code(gridUnits, g.Unitdist.Or("inch"))), true
		}
		return ulp.Value{}, false
	}}
}

func newLayer(w *world, l *eagle.Layer) *object {
	return &object{typ: "UL_LAYER", ref: l, mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "color":
			return ival(l.Color), true
		case "fill":
			return ival(l.Fill), true
		case "name":
			return sval(l.Name), true
		case "number":
			return ival(l.Number), true
		case "used":
			return bval(w.usedLayers()[l.Number]), true
		case "visible":
			return bval(l.Visible), true
		}
		return ulp.Value{}, false
	}}
}

// layersLoop loops through a drawing's layers in number order: a board
// shows the board layers, a schematic the schematic layers (88 and up),
// a library all of them; user layers (100 and up) show everywhere.
func layersLoop(w *world, f func(ulp.Object) bool) {
	if w.d.Layers == nil {
		return
	}
	ls := append([]*eagle.Layer(nil), w.d.Layers.Layers...)
	sortLayers(ls)
	each(ls, func(l *eagle.Layer) *object {
		switch {
		case w.kind == "board" && l.Number >= 88 && l.Number < 100:
			return nil
		case w.kind == "schematic" && l.Number < 88:
			return nil
		}
		return newLayer(w, l)
	}, f)
}

func sortLayers(ls []*eagle.Layer) {
	for i := 1; i < len(ls); i++ {
		for j := i; j > 0 && ls[j].Number < ls[j-1].Number; j-- {
			ls[j], ls[j-1] = ls[j-1], ls[j]
		}
	}
}

// bbox is an area being collected, in internal units.
type bbox struct {
	x1, y1, x2, y2 eagle.Coord
	set            bool
}

func (b *bbox) add(x, y eagle.Coord) {
	if !b.set {
		*b = bbox{x, y, x, y, true}
		return
	}
	b.x1, b.y1 = min(b.x1, x), min(b.y1, y)
	b.x2, b.y2 = max(b.x2, x), max(b.y2, y)
}

// addR adds a square of half size r around a point.
func (b *bbox) addR(x, y, r eagle.Coord) {
	b.add(x-r, y-r)
	b.add(x+r, y+r)
}

func (b *bbox) union(o bbox) {
	if o.set {
		b.add(o.x1, o.y1)
		b.add(o.x2, o.y2)
	}
}

func newArea(b bbox) *object {
	return &object{typ: "UL_AREA", mem: func(n string) (ulp.Value, bool) {
		switch n {
		case "x1":
			return cval(b.x1), true
		case "y1":
			return cval(b.y1), true
		case "x2":
			return cval(b.x2), true
		case "y2":
			return cval(b.y2), true
		}
		return ulp.Value{}, false
	}}
}

// trimName drops the '>' and case of a smashed parameter's name.
func trimName(s string) string {
	return strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(s), ">"))
}
