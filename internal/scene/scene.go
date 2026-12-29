// Package scene converts Eagle drawings into flat lists of filled shapes,
// one per object per layer, in world millimeter coordinates. The same scene
// feeds the on-screen OpenGL renderer, image export, and comparisons with
// Eagle's own output.
package scene

import (
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// Side qualifies items on the Pads (17) and Vias (18) layers, whose shape
// can differ between top, inner and bottom copper.
type Side int

const (
	AnySide Side = iota
	TopSide
	InnerSide
	BottomSide
)

// Kind classifies an item for rendering.
type Kind int

const (
	// Fill is ordinary geometry drawn in the layer's color.
	Fill Kind = iota
	// Drill is a drill hole drawn in the background color over pads and
	// vias on screen. CAM ignores it (drill data comes from Drills).
	Drill
	// Hairline items are drawn as one-pixel outlines of their contours,
	// like Eagle draws holes on the Dimension layer.
	Hairline
	// Label items (pad names, via lengths) are drawn last in a color
	// contrasting with the copper below them.
	Label
	// Name items (signal names on traces) are drawn last in the Unrouted
	// layer's color.
	Name
)

// Item is one object's geometry on one layer.
type Item struct {
	Layer int
	Side  Side
	Kind  Kind
	Shape geom.Shape
	// Ref points at the source object (an *eagle.Wire, *eagle.Element, ...)
	// for picking and highlighting.
	Ref any
	// Owner is the element or signal the object belongs to, if any.
	Owner any
	// At is the anchor of pads, SMDs and vias (drill or pad center).
	At geom.Pt
	// Unpoured marks the outline of a signal polygon that has not been
	// poured yet (Eagle shows these as outlines until RATSNEST).
	Unpoured bool
	// Prim is the primitive the item was made from, if known.
	Prim *Prim
	// TextSize is the size of a Label's or Name's text (mm): below the
	// minimum visible text size it is not drawn. Schematic texts have it
	// too (the Sheets panel's pictures show small ones as boxes).
	TextSize float64
}

// DrillHit is one drilled hole, for CAM drill output and display.
type DrillHit struct {
	At     geom.Pt
	Dia    float64
	Plated bool
	Ref    any
}

// Contact is a pad or SMD of a placed element, in world coordinates.
type Contact struct {
	Element string
	Pad     string
	At      geom.Pt
	// The copper layers the contact exists on: Through is all of 1..16
	// (through-hole pads).
	Top, Bottom, Through bool
	// Shape is the copper outline, for connection tests.
	Shape geom.Shape
	Ref   any
}

// Scene is a drawing flattened into items.
type Scene struct {
	Items    []Item
	Drills   []DrillHit
	Contacts []Contact
	Bounds   geom.Rect
	// VectorFont forces the vector font for all texts (the drawing setting
	// alwaysvectorfont).
	VectorFont bool
	// VerticalDown makes vertical texts read top to bottom (the drawing
	// setting verticaltext="down").
	VerticalDown bool
	// ReadableMirror keeps mirrored texts readable (schematics): the text
	// occupies the mirrored area but its glyphs are not reflected.
	ReadableMirror bool
	// storedAirwires: the airwires are those stored in the signals
	// (BoardOptions.StoredAirwires), kept when polygons are poured.
	storedAirwires bool
	// vars looks up the drawing-wide text variables (>DRAWING_NAME, >SHEET,
	// ...); nil outside drawings.
	vars func(string) (string, bool)
}

// verticalDown reports the drawing's verticaltext setting.
func verticalDown(d *eagle.Drawing) bool {
	if d == nil || d.Settings == nil {
		return false
	}
	for _, st := range d.Settings.Settings {
		if st.Verticaltext.Set {
			return st.Verticaltext.V == "down"
		}
	}
	return false
}

// alwaysVector reports the drawing's alwaysvectorfont setting.
func alwaysVector(d *eagle.Drawing) bool {
	if d == nil || d.Settings == nil {
		return false
	}
	for _, st := range d.Settings.Settings {
		if st.Alwaysvectorfont.Set {
			return st.Alwaysvectorfont.V
		}
	}
	return false
}

func (s *Scene) add(it Item) {
	if len(it.Shape) == 0 {
		return
	}
	s.Items = append(s.Items, it)
	s.Bounds = s.Bounds.Union(it.Shape.Bounds())
}

// LayerBounds returns the bounds of items on the given layers.
func (s *Scene) LayerBounds(layers map[int]bool) geom.Rect {
	r := geom.EmptyRect()
	for _, it := range s.Items {
		if layers[it.Layer] {
			r = r.Union(it.Shape.Bounds())
		}
	}
	return r
}

// mirrorLayer maps a layer to its counterpart on the other side of the
// board, as happens to package contents of a mirrored element.
func mirrorLayer(l int) int {
	switch {
	case l >= 1 && l <= 16:
		return 17 - l
	}
	pairs := [][2]int{{21, 22}, {23, 24}, {25, 26}, {27, 28}, {29, 30}, {31, 32},
		{33, 34}, {35, 36}, {37, 38}, {39, 40}, {41, 42}, {51, 52}}
	for _, p := range pairs {
		if l == p[0] {
			return p[1]
		}
		if l == p[1] {
			return p[0]
		}
	}
	return l
}

func pt(x, y eagle.Coord) geom.Pt { return geom.Pt{X: x.MM(), Y: y.MM()} }

func placement(x, y eagle.Coord, r eagle.Rotation) geom.Xform {
	return geom.Placement(x.MM(), y.MM(), r.Mirror, r.Angle)
}

func wireShape(w *eagle.Wire, t geom.Xform) geom.Shape {
	p1, p2 := t.Apply(pt(w.X1, w.Y1)), t.Apply(pt(w.X2, w.Y2))
	curve := w.Curve
	if t.Mirrored() {
		curve = -curve
	}
	if w.Style != "continuous" && w.Style != "" {
		path := []geom.Pt{p1, p2}
		if curve != 0 {
			path = geom.ArcFromChord(p1, p2, curve).Points()
		}
		var s geom.Shape
		for _, d := range geom.DashedPolyline(path, w.Style, w.Width.MM()) {
			s = append(s, geom.StrokePolyline(d, w.Width.MM())...)
		}
		return s
	}
	return geom.Wire(p1, p2, w.Width.MM(), curve, w.Cap == "flat")
}

func circleShape(c *eagle.Circle, t geom.Xform) geom.Shape {
	return geom.Ring(t.Apply(pt(c.X, c.Y)), c.Radius.MM(), c.Width.MM())
}

func rectShape(r *eagle.Rectangle, t geom.Xform) geom.Shape {
	x1, y1, x2, y2 := r.X1.MM(), r.Y1.MM(), r.X2.MM(), r.Y2.MM()
	c := geom.Pt{X: (x1 + x2) / 2, Y: (y1 + y2) / 2}
	local := geom.RectShape(x1-c.X, y1-c.Y, x2-c.X, y2-c.Y)
	rt := geom.Placement(c.X, c.Y, r.Rot.Mirror, r.Rot.Angle).Then(t)
	return geom.Shape{local}.Transform(rt)
}

// polygonShape returns the filled area of a polygon including its outline
// width (the contour stroked with round ends).
func polygonShape(p *eagle.Polygon, t geom.Xform) geom.Shape {
	if len(p.Vertexes) < 2 {
		return nil
	}
	pts, curves := polygonVertices(p, t)
	outline := geom.PolygonOutline(pts, curves)
	s := geom.Shape{outline.CCW()}
	w := p.Width.MM()
	for i := range pts {
		j := (i + 1) % len(pts)
		s = append(s, geom.Wire(pts[i], pts[j], w, curves[i], false)...)
	}
	return s
}

// polygonEdges returns just the stroked contour (for uncomputed signal
// polygons, which Eagle shows as outlines).
func polygonEdges(p *eagle.Polygon, t geom.Xform) geom.Shape {
	if len(p.Vertexes) < 2 {
		return nil
	}
	pts, curves := polygonVertices(p, t)
	var s geom.Shape
	w := p.Width.MM()
	for i := range pts {
		j := (i + 1) % len(pts)
		s = append(s, geom.Wire(pts[i], pts[j], w, curves[i], false)...)
	}
	return s
}

func polygonVertices(p *eagle.Polygon, t geom.Xform) ([]geom.Pt, []float64) {
	vs := p.Vertexes
	// "if the last vertex is the same as the first one, it is ignored"
	if len(vs) > 2 && vs[0].X == vs[len(vs)-1].X && vs[0].Y == vs[len(vs)-1].Y {
		vs = vs[:len(vs)-1]
	}
	pts := make([]geom.Pt, len(vs))
	curves := make([]float64, len(vs))
	for i, v := range vs {
		pts[i] = t.Apply(pt(v.X, v.Y))
		curves[i] = v.Curve
		if t.Mirrored() {
			curves[i] = -curves[i]
		}
	}
	return pts, curves
}

// WireItem is the scene item of a wire in drawing coordinates.
func WireItem(w *eagle.Wire) Item { return wireItem(w, geom.Identity, nil) }

// wireItem returns the scene item of a wire. Wires of width 0 are drawn
// one pixel wide at any zoom, as Eagle draws them.
func wireItem(w *eagle.Wire, t geom.Xform, owner any) Item {
	if w.Width != 0 {
		return Item{Layer: w.Layer, Shape: wireShape(w, t), Ref: w, Owner: owner}
	}
	p1, p2 := t.Apply(pt(w.X1, w.Y1)), t.Apply(pt(w.X2, w.Y2))
	curve := w.Curve
	if t.Mirrored() {
		curve = -curve
	}
	path := []geom.Pt{p1, p2}
	if curve != 0 {
		path = geom.ArcFromChord(p1, p2, curve).Points()
	}
	// Hairlines are drawn as closed contours; going out and back keeps an
	// open path from gaining a closing chord.
	c := append(geom.Contour{}, path...)
	for i := len(path) - 2; i > 0; i-- {
		c = append(c, path[i])
	}
	return Item{Layer: w.Layer, Kind: Hairline, Shape: geom.Shape{c}, Ref: w, Owner: owner}
}

// Prim describes an item as the primitive it was made from, for CAM
// output that writes apertures instead of outlines. Shapes are in the
// local frame given by Xf (centered at the origin, unrotated).
type Prim struct {
	// Kind is "disc", "rect", "roundrect" (R corner radius), "octagon",
	// "long" and "offset" (pads: W is the length, H the width), or
	// "strokes" (texts: Paths drawn W wide, plus filled Fills in world
	// coordinates).
	Kind  string
	W, H  float64
	R     float64
	Xf    geom.Xform
	Paths [][]geom.Pt
	Fills geom.Shape
	// Frame is a text's box as Eagle takes it for opening a dialog beside
	// the text (TextFrame): bottom-left, bottom-right, top-right, top-left.
	Frame []geom.Pt
}
