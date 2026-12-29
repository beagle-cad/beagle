package cam

import (
	"math"
	"sort"

	"beagle/internal/geom"
	"beagle/internal/poly"
)

// regions turns a filled shape into single Gerber region contours: each
// island's holes are joined to its outline by bridges ("cut-ins"), so the
// region needs no clear polarity.
func regions(s geom.Shape) []geom.Contour {
	var out []geom.Contour
	for _, isl := range poly.Islands(s) {
		outer := isl.Outer
		if outer.Area() < 0 {
			outer = reverse(outer)
		}
		if len(isl.Holes) == 0 {
			out = append(out, outer)
			continue
		}
		out = append(out, bridgeHoles(outer, isl.Holes))
	}
	return out
}

func reverse(c geom.Contour) geom.Contour {
	o := make(geom.Contour, len(c))
	for i := range c {
		o[i] = c[len(c)-1-i]
	}
	return o
}

// bridgeHoles merges holes into a counterclockwise outline, rightmost
// hole first: a horizontal ray from the hole's rightmost vertex to the
// right meets the (growing) outline, and the outline detours there
// around the hole.
func bridgeHoles(outer geom.Contour, holes []geom.Contour) geom.Contour {
	type hole struct {
		c geom.Contour
		m int // index of the rightmost vertex
	}
	var hs []hole
	for _, h := range holes {
		if len(h) < 3 {
			continue
		}
		if h.Area() > 0 {
			h = reverse(h) // holes run clockwise
		}
		m := 0
		for i, p := range h {
			if p.X > h[m].X {
				m = i
			}
		}
		hs = append(hs, hole{h, m})
	}
	sort.Slice(hs, func(i, j int) bool { return hs[i].c[hs[i].m].X > hs[j].c[hs[j].m].X })
	poly := append(geom.Contour(nil), outer...)
	for _, h := range hs {
		m := h.c[h.m]
		// Nearest crossing of the ray y = m.Y, x > m.X with an edge.
		best, bi, bx := math.Inf(1), -1, 0.0
		for i := range poly {
			a, b := poly[i], poly[(i+1)%len(poly)]
			if (a.Y > m.Y) == (b.Y > m.Y) {
				continue
			}
			x := a.X + (m.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y)
			if x >= m.X && x-m.X < best {
				best, bi, bx = x-m.X, i, x
			}
		}
		if bi < 0 {
			continue // should not happen for a proper hole
		}
		ip := geom.Pt{X: bx, Y: m.Y}
		var merged geom.Contour
		merged = append(merged, poly[:bi+1]...)
		merged = append(merged, ip)
		for k := 0; k <= len(h.c); k++ {
			merged = append(merged, h.c[(h.m+k)%len(h.c)])
		}
		merged = append(merged, ip)
		merged = append(merged, poly[bi+1:]...)
		poly = merged
	}
	return poly
}
