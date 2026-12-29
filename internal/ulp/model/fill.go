package model

import (
	"math"
	"sort"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/poly"
)

// A calculated signal polygon (UL_POLYGON): its contours are drawn with the
// polygon's width, so they run half the width inside the copper; each
// positive polygon comes first, then the negative ones (holes) in it; the
// inside is on the right of every wire.

// rings are a calculated polygon's contour rings: each positive one
// followed by its holes, oriented with the copper on their right.
func rings(fill geom.Shape, p *eagle.Polygon) (pos []geom.Contour, holes [][]geom.Contour) {
	center := fill
	if hw := p.Width.MM() / 2; hw > 0 {
		center = poly.Offset(fill, -hw)
	}
	var outer, inner []geom.Contour
	for _, c := range center {
		if len(c) < 3 {
			continue
		}
		if signedArea(c) > 0 {
			outer = append(outer, c)
		} else {
			inner = append(inner, c)
		}
	}
	holes = make([][]geom.Contour, len(outer))
	for _, h := range inner {
		for i, o := range outer {
			if inside(h[0], o) {
				holes[i] = append(holes[i], h)
				break
			}
		}
	}
	return outer, holes
}

// contourWires are contours(W[, index]): all rings, or only the index-th
// positive (index > 0) or negative (index < 0) one.
func contourWires(fill geom.Shape, p *eagle.Polygon, index int) []*eagle.Wire {
	pos, holes := rings(fill, p)
	var all []geom.Contour
	var neg []geom.Contour
	for i, o := range pos {
		all = append(all, o)
		all = append(all, holes[i]...)
		neg = append(neg, holes[i]...)
	}
	switch {
	case index > 0:
		if index > len(pos) {
			return nil
		}
		all = pos[index-1 : index]
	case index < 0:
		if -index > len(neg) {
			return nil
		}
		all = neg[-index-1 : -index]
	}
	var out []*eagle.Wire
	for _, c := range all {
		// Reversed: the copper on the right.
		n := len(c)
		for i := n - 1; i >= 0; i-- {
			a, b := c[i], c[(i-1+n)%n]
			out = append(out, wireMM(a, b, p))
		}
	}
	return out
}

// fillingWires are fillings(W): a solid polygon filled with horizontal
// strokes of its width, a hatched one with its hatch lines both ways at
// its spacing, inside the contours. A zero width gives none (Eagle would
// fill at its finest resolution).
func fillingWires(fill geom.Shape, p *eagle.Polygon) []*eagle.Wire {
	wd := p.Width.MM()
	if wd <= 0 {
		return nil
	}
	pos, holes := rings(fill, p)
	var area geom.Shape
	for i, o := range pos {
		area = append(area, o)
		area = append(area, holes[i]...)
	}
	step := wd
	hatch := p.Pour == "hatch"
	if hatch {
		step = p.Spacing.Or(0).MM()
		if step <= 0 {
			step = wd
		}
	}
	var out []*eagle.Wire
	lo, hi := bounds(area)
	for y := lo.Y; y <= hi.Y; y += step {
		for _, s := range scan(area, y, false) {
			out = append(out, wireMM(geom.Pt{X: s[0], Y: y}, geom.Pt{X: s[1], Y: y}, p))
		}
	}
	if hatch {
		for x := lo.X; x <= hi.X; x += step {
			for _, s := range scan(area, x, true) {
				out = append(out, wireMM(geom.Pt{X: x, Y: s[0]}, geom.Pt{X: x, Y: s[1]}, p))
			}
		}
	}
	return out
}

func wireMM(a, b geom.Pt, p *eagle.Polygon) *eagle.Wire {
	return &eagle.Wire{X1: eagle.FromMM(a.X), Y1: eagle.FromMM(a.Y), X2: eagle.FromMM(b.X), Y2: eagle.FromMM(b.Y),
		Width: p.Width, Layer: p.Layer}
}

func signedArea(c geom.Contour) float64 {
	a := 0.0
	for i := range c {
		j := (i + 1) % len(c)
		a += c[i].X*c[j].Y - c[j].X*c[i].Y
	}
	return a / 2
}

func inside(p geom.Pt, c geom.Contour) bool {
	in := false
	for i, j := 0, len(c)-1; i < len(c); j, i = i, i+1 {
		if (c[i].Y > p.Y) != (c[j].Y > p.Y) && p.X < (c[j].X-c[i].X)*(p.Y-c[i].Y)/(c[j].Y-c[i].Y)+c[i].X {
			in = !in
		}
	}
	return in
}

func bounds(s geom.Shape) (lo, hi geom.Pt) {
	lo = geom.Pt{X: math.Inf(1), Y: math.Inf(1)}
	hi = geom.Pt{X: math.Inf(-1), Y: math.Inf(-1)}
	for _, c := range s {
		for _, p := range c {
			lo.X, lo.Y = math.Min(lo.X, p.X), math.Min(lo.Y, p.Y)
			hi.X, hi.Y = math.Max(hi.X, p.X), math.Max(hi.Y, p.Y)
		}
	}
	return
}

// scan returns the inside spans of a shape on a horizontal line (or a
// vertical one: vertical set), by the even-odd rule.
func scan(s geom.Shape, v float64, vertical bool) [][2]float64 {
	var xs []float64
	for _, c := range s {
		for i := range c {
			a, b := c[i], c[(i+1)%len(c)]
			if vertical {
				a, b = geom.Pt{X: a.Y, Y: a.X}, geom.Pt{X: b.Y, Y: b.X}
			}
			if (a.Y > v) != (b.Y > v) {
				xs = append(xs, a.X+(v-a.Y)*(b.X-a.X)/(b.Y-a.Y))
			}
		}
	}
	sort.Float64s(xs)
	var out [][2]float64
	for i := 0; i+1 < len(xs); i += 2 {
		out = append(out, [2]float64{xs[i], xs[i+1]})
	}
	return out
}
