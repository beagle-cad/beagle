package scene

import (
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// splineSteps is the number of straight pieces a spline is drawn with.
const splineSteps = 64

// SplinePoints returns points along a spline (a cubic Bézier curve with
// its four vertices as control points), transformed by t. Splines with
// other vertex counts are drawn through their vertices.
func SplinePoints(s *eagle.Spline, t geom.Xform) []geom.Pt {
	var c []geom.Pt
	for _, v := range s.Vertexes {
		c = append(c, t.Apply(pt(v.X, v.Y)))
	}
	if len(c) != 4 {
		return c
	}
	out := make([]geom.Pt, 0, splineSteps+1)
	for i := 0; i <= splineSteps; i++ {
		u := float64(i) / splineSteps
		a, b := (1-u)*(1-u)*(1-u), 3*u*(1-u)*(1-u)
		cc, d := 3*u*u*(1-u), u*u*u
		out = append(out, geom.Pt{
			X: a*c[0].X + b*c[1].X + cc*c[2].X + d*c[3].X,
			Y: a*c[0].Y + b*c[1].Y + cc*c[2].Y + d*c[3].Y,
		})
	}
	return out
}

// splineItem draws a spline on the Dimension layer (the only layer Eagle
// allows splines on) like a wire: stroked with its width, or as a
// hairline when the width is zero. Board outline users (DRC, CAM,
// polygon pouring) see it as they see Dimension wires.
func splineItem(s *eagle.Spline, t geom.Xform, owner any) Item {
	path := SplinePoints(s, t)
	if len(path) < 2 {
		return Item{Layer: 20, Ref: s, Owner: owner}
	}
	w := s.Width.MM()
	if w > 0 {
		return Item{Layer: 20, Shape: geom.StrokePolyline(path, w), Ref: s, Owner: owner,
			Prim: &Prim{Kind: "strokes", W: w, Paths: [][]geom.Pt{path}, Xf: geom.Identity}}
	}
	c := append(geom.Contour{}, path...)
	for i := len(path) - 2; i > 0; i-- {
		c = append(c, path[i])
	}
	return Item{Layer: 20, Kind: Hairline, Shape: geom.Shape{c}, Ref: s, Owner: owner}
}
