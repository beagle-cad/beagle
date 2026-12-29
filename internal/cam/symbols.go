package cam

import (
	"math"

	"beagle/internal/geom"
)

// DrillSymbols assigns symbols to drill diameters for the Drills and
// Holes layers (44, 45): Sizes[i] gets symbol i+1; other drills get the
// default mark. Diameter is the symbol size.
type DrillSymbols struct {
	Diameter float64
	Sizes    []float64
}

// DefaultDrillSymbols are Eagle's default settings: 2.032 mm symbols for
// drills of 0.2 to 0.9 mm in 0.05 mm steps and 1.0 mm.
func DefaultDrillSymbols() *DrillSymbols {
	s := &DrillSymbols{Diameter: 2.032}
	for d := 0.2; d < 0.9+1e-9; d += 0.05 {
		s.Sizes = append(s.Sizes, math.Round(d*1000)/1000)
	}
	s.Sizes = append(s.Sizes, 1.0)
	for len(s.Sizes) < 19 {
		s.Sizes = append(s.Sizes, 0)
	}
	return s
}

// symbolFor returns the symbol number of a drill diameter (0: default).
func (s *DrillSymbols) symbolFor(dia float64) int {
	for i, d := range s.Sizes {
		if d > 0 && math.Abs(d-dia) < 1e-4 {
			return i + 1
		}
	}
	return 0
}

// drawDrillSymbol strokes a drill's symbol with the drill line width. The
// default mark is a circle with a diagonal; the numbered symbols are
// Beagle's own combinations of an outline (circle, square, diamond,
// triangle, none) and inner marks (plus, cross, bars).
func drawDrillSymbol(g *gerberFile, at geom.Pt, n int, size float64) {
	w := drillLineWidth
	r := size / 2
	p := func(x, y float64) geom.Pt { return at.Add(geom.Pt{X: x * r, Y: y * r}) }
	line := func(x1, y1, x2, y2 float64) { g.stroke([]geom.Pt{p(x1, y1), p(x2, y2)}, w) }
	closed := func(pts ...float64) {
		var path []geom.Pt
		for i := 0; i+1 < len(pts); i += 2 {
			path = append(path, p(pts[i], pts[i+1]))
		}
		g.stroke(append(path, path[0]), w)
	}
	circle := func(f float64) {
		ring := geom.Disc(at, r*f-w)
		g.stroke(append(append([]geom.Pt{}, ring...), ring[0]), w)
	}
	if n == 0 {
		circle(1)
		line(-1, -1, 1, 1)
		return
	}
	outlines := []func(){
		func() { circle(1) },
		func() { closed(-0.9, -0.9, 0.9, -0.9, 0.9, 0.9, -0.9, 0.9) },
		func() { closed(0, -1, 1, 0, 0, 1, -1, 0) },
		func() { closed(-0.95, -0.8, 0.95, -0.8, 0, 1) },
		func() {},
	}
	inners := []func(){
		func() { line(-1, 0, 1, 0); line(0, -1, 0, 1) },
		func() { line(-0.7, -0.7, 0.7, 0.7); line(-0.7, 0.7, 0.7, -0.7) },
		func() { line(-1, 0, 1, 0) },
		func() { line(0, -1, 0, 1) },
	}
	k := n - 1
	outlines[k%len(outlines)]()
	inners[(k/len(outlines))%len(inners)]()
}
