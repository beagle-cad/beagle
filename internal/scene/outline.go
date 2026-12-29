package scene

import (
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// OutlinePaths chains the board's Dimension wires into paths (arcs as
// points along them); a closed path repeats its first point.
func OutlinePaths(sc *Scene) [][]geom.Pt {
	type seg struct{ pts []geom.Pt }
	var segs []seg
	for i := range sc.Items {
		it := &sc.Items[i]
		t := geom.Identity
		if el, ok := it.Owner.(*eagle.Element); ok {
			t = ElementPlacement(el)
		}
		if sp, ok := it.Ref.(*eagle.Spline); ok {
			if pts := SplinePoints(sp, t); len(pts) >= 2 {
				segs = append(segs, seg{pts})
			}
			continue
		}
		w, ok := it.Ref.(*eagle.Wire)
		if !ok || it.Layer != 20 {
			continue
		}
		p1, p2 := t.Apply(geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}), t.Apply(geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()})
		pts := []geom.Pt{p1, p2}
		curve := w.Curve
		if t.Mirrored() {
			curve = -curve
		}
		if curve != 0 {
			pts = geom.ArcFromChord(p1, p2, curve).Points()
		}
		segs = append(segs, seg{pts})
	}
	used := make([]bool, len(segs))
	var out [][]geom.Pt
	for i := range segs {
		if used[i] {
			continue
		}
		used[i] = true
		path := append([]geom.Pt{}, segs[i].pts...)
		for grown := true; grown; {
			grown = false
			end := path[len(path)-1]
			for j := range segs {
				if used[j] {
					continue
				}
				s := segs[j].pts
				switch {
				case s[0].Eq(end, 1e-6):
					path = append(path, s[1:]...)
				case s[len(s)-1].Eq(end, 1e-6):
					for k := len(s) - 2; k >= 0; k-- {
						path = append(path, s[k])
					}
				default:
					continue
				}
				used[j], grown = true, true
				break
			}
		}
		out = append(out, path)
	}
	return out
}

// LayerBoardArea is a pseudo layer for the area inside the board outline,
// which the editor fills with the background color (Eagle shows the
// surroundings in gray).
const LayerBoardArea = 1000

// AddBoardArea adds the inside of the board's closed outlines as a fill on
// LayerBoardArea; it reports whether there was a closed outline.
func AddBoardArea(sc *Scene) bool {
	var sh geom.Shape
	for _, p := range OutlinePaths(sc) {
		if len(p) >= 4 && p[0].Eq(p[len(p)-1], 1e-6) {
			sh = append(sh, geom.Contour(p[:len(p)-1]))
		}
	}
	if len(sh) == 0 {
		return false
	}
	sc.Items = append(sc.Items, Item{Layer: LayerBoardArea, Kind: Fill, Shape: sh})
	return true
}
