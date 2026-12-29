package cam

import (
	"math"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// What Eagle 9.6.1 adds to a Gerber output for its Board outline and
// Milling options (each run alone on boards with outlines of plain and of
// part wires, holes, slots on both Dimension and Milling): Board outline
// strokes the board's outer contours 0.254 mm wide; Milling strokes the
// inner Dimension contours (cut-outs), the Milling layer's contours and the
// holes (all of them, outside the outline too as on hexapod) 0.254 mm wide,
// but nothing on a board without an outline. Both regardless of the layers
// the output selects (which draw their wires at their own width, a
// zero-width wire with a zero-width aperture).

// chains joins the wires (lines, arcs, splines) and circles of a layer,
// the board's and its parts', into connected paths; closed paths end
// where they start.
func chains(sc *scene.Scene, layer int) [][]geom.Pt {
	var segs [][]geom.Pt
	for i := range sc.Items {
		it := &sc.Items[i]
		if it.Layer != layer {
			continue
		}
		t := geom.Identity
		if el, ok := it.Owner.(*eagle.Element); ok {
			t = scene.ElementPlacement(el)
		}
		switch o := it.Ref.(type) {
		case *eagle.Wire:
			p1, p2 := t.Apply(geom.Pt{X: o.X1.MM(), Y: o.Y1.MM()}), t.Apply(geom.Pt{X: o.X2.MM(), Y: o.Y2.MM()})
			curve := o.Curve
			if t.Mirrored() {
				curve = -curve
			}
			if curve == 0 {
				segs = append(segs, []geom.Pt{p1, p2})
			} else {
				segs = append(segs, geom.ArcFromChord(p1, p2, curve).Points())
			}
		case *eagle.Spline:
			segs = append(segs, scene.SplinePoints(o, t))
		case *eagle.Circle:
			ring := geom.Disc(t.Apply(geom.Pt{X: o.X.MM(), Y: o.Y.MM()}), o.Radius.MM())
			segs = append(segs, append(append([]geom.Pt{}, ring...), ring[0]))
		}
	}
	const eps = 1e-3
	used := make([]bool, len(segs))
	var out [][]geom.Pt
	for i := range segs {
		if used[i] {
			continue
		}
		used[i] = true
		path := append([]geom.Pt{}, segs[i]...)
		for grown := true; grown && !path[0].Eq(path[len(path)-1], eps); {
			grown = false
			for j := range segs {
				if used[j] {
					continue
				}
				s := segs[j]
				end := path[len(path)-1]
				switch {
				case s[0].Eq(end, eps):
					path = append(path, s[1:]...)
				case s[len(s)-1].Eq(end, eps):
					for k := len(s) - 2; k >= 0; k-- {
						path = append(path, s[k])
					}
				case s[len(s)-1].Eq(path[0], eps):
					path = append(append([]geom.Pt{}, s[:len(s)-1]...), path...)
				case s[0].Eq(path[0], eps):
					rev := make([]geom.Pt, 0, len(s)+len(path))
					for k := len(s) - 1; k >= 1; k-- {
						rev = append(rev, s[k])
					}
					path = append(rev, path...)
				default:
					continue
				}
				used[j], grown = true, true
			}
		}
		out = append(out, path)
	}
	return out
}

func closed(p []geom.Pt) bool { return len(p) > 2 && p[0].Eq(p[len(p)-1], 1e-3) }

// insidePath reports whether q is inside the closed path p.
func insidePath(q geom.Pt, p []geom.Pt) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		a, b := p[i], p[j]
		if (a.Y > q.Y) != (b.Y > q.Y) && q.X < (b.X-a.X)*(q.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// dimensionContours splits the closed Dimension paths into the outer
// ones (inside no other) and the inner ones (cut-outs).
func dimensionContours(sc *scene.Scene) (outer, inner [][]geom.Pt) {
	var loops [][]geom.Pt
	for _, p := range chains(sc, 20) {
		if closed(p) {
			loops = append(loops, p)
		}
	}
	for i, l := range loops {
		in := false
		for j, m := range loops {
			if i != j && insidePath(l[0], m) && math.Abs(pathArea(m)) > math.Abs(pathArea(l)) {
				in = true
				break
			}
		}
		if in {
			inner = append(inner, l)
		} else {
			outer = append(outer, l)
		}
	}
	return outer, inner
}

func pathArea(p []geom.Pt) float64 {
	a := 0.0
	for i := range p {
		q := p[(i+1)%len(p)]
		a += p[i].X*q.Y - q.X*p[i].Y
	}
	return a / 2
}

// drawOutlineOptions adds what an output's Board outline and Milling
// options draw.
func drawOutlineOptions(g *gerberFile, sc *scene.Scene, o Output) {
	if !o.Outline && !o.Milling {
		return
	}
	outer, inner := dimensionContours(sc)
	if o.Outline {
		for _, p := range outer {
			g.stroke(p, outlineWidth)
		}
	}
	if o.Milling && len(outer) > 0 {
		for _, p := range inner {
			g.stroke(p, outlineWidth)
		}
		for _, p := range chains(sc, 46) {
			g.stroke(p, outlineWidth)
		}
		for _, d := range sc.Drills {
			if _, ok := d.Ref.(*eagle.Hole); ok {
				ring := geom.Disc(d.At, d.Dia/2)
				g.stroke(append(append([]geom.Pt{}, ring...), ring[0]), outlineWidth)
			}
		}
	}
}
