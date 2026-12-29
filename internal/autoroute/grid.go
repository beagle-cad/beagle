package autoroute

import (
	"math"
	"sort"

	"beagle/internal/geom"
)

// capsule calls f for every cell whose center lies within rad of the
// segment a-b (row by row: the cells near a segment form one interval
// per row).
func (g *grid) capsule(a, b geom.Pt, rad float64, f func(i int)) {
	g.capsuleRuns(a, b, rad, func(i0, i1 int) {
		for i := i0; i <= i1; i++ {
			f(i)
		}
	})
}

// capsuleRuns is capsule a row's run of cells at a time: f(i0, i1) for the
// cells i0 to i1 (inclusive).
func (g *grid) capsuleRuns(a, b geom.Pt, rad float64, f func(i0, i1 int)) {
	y0 := int(math.Ceil((math.Min(a.Y, b.Y) - rad - g.origin.Y) / g.step))
	y1 := int(math.Floor((math.Max(a.Y, b.Y) + rad - g.origin.Y) / g.step))
	y0, y1 = max(y0, 0), min(y1, g.ny-1)
	d := b.Sub(a)
	l := d.Len()
	r2 := rad * rad
	for iy := y0; iy <= y1; iy++ {
		y := g.origin.Y + float64(iy)*g.step
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, c := range [2]geom.Pt{a, b} {
			if dy := y - c.Y; dy*dy <= r2 {
				w := math.Sqrt(r2 - dy*dy)
				lo, hi = math.Min(lo, c.X-w), math.Max(hi, c.X+w)
			}
		}
		if l > 1e-12 {
			// The band |(p-a)·n| <= rad, 0 <= (p-a)·u <= l is linear in x.
			u := d.Scale(1 / l)
			n := geom.Pt{X: -u.Y, Y: u.X}
			bl, bh := math.Inf(-1), math.Inf(1)
			clip := func(cx, c0, lo, hi float64) { // lo <= cx*x + c0 <= hi
				if math.Abs(cx) < 1e-12 {
					if c0 < lo || c0 > hi {
						bl, bh = 1, 0
					}
					return
				}
				p, q := (lo-c0)/cx, (hi-c0)/cx
				if p > q {
					p, q = q, p
				}
				bl, bh = math.Max(bl, p), math.Min(bh, q)
			}
			dy := y - a.Y
			clip(n.X, n.Y*dy-n.X*a.X, -rad, rad)
			clip(u.X, u.Y*dy-u.X*a.X, 0, l)
			if bl <= bh {
				lo, hi = math.Min(lo, bl), math.Max(hi, bh)
			}
		}
		if lo > hi {
			continue
		}
		x0 := max(int(math.Ceil((lo-g.origin.X)/g.step)), 0)
		x1 := min(int(math.Floor((hi-g.origin.X)/g.step)), g.nx-1)
		if x0 <= x1 {
			f(g.index(x0, iy), g.index(x1, iy))
		}
	}
}

// grid is the routing grid: cell (ix, iy) is the point origin + (ix, iy) *
// step. Tracks run between cell centers.
type grid struct {
	origin geom.Pt
	step   float64
	nx, ny int
}

func (g *grid) cells() int { return g.nx * g.ny }

func (g *grid) index(ix, iy int) int { return iy*g.nx + ix }

func (g *grid) xy(i int) (int, int) { return i % g.nx, i / g.nx }

func (g *grid) pt(i int) geom.Pt {
	x, y := g.xy(i)
	return geom.Pt{X: g.origin.X + float64(x)*g.step, Y: g.origin.Y + float64(y)*g.step}
}

func (g *grid) inside(ix, iy int) bool { return ix >= 0 && iy >= 0 && ix < g.nx && iy < g.ny }

// nearest returns the cell nearest a point (clamped to the grid).
func (g *grid) nearest(p geom.Pt) int {
	ix := int(math.Round((p.X - g.origin.X) / g.step))
	iy := int(math.Round((p.Y - g.origin.Y) / g.step))
	ix = max(0, min(g.nx-1, ix))
	iy = max(0, min(g.ny-1, iy))
	return g.index(ix, iy)
}

// raster calls f for every cell whose center lies inside s (nonzero
// winding: overlapping contours unite, opposite holes cut).
func (g *grid) raster(s geom.Shape, f func(i int)) {
	b := s.Bounds()
	if b.Empty() {
		return
	}
	y0 := int(math.Ceil((b.Min.Y - g.origin.Y) / g.step))
	y1 := int(math.Floor((b.Max.Y - g.origin.Y) / g.step))
	y0, y1 = max(y0, 0), min(y1, g.ny-1)
	type cross struct {
		x float64
		w int
	}
	var xs []cross
	for iy := y0; iy <= y1; iy++ {
		y := g.origin.Y + float64(iy)*g.step
		xs = xs[:0]
		for _, c := range s {
			for k := range c {
				a, bb := c[k], c[(k+1)%len(c)]
				if (a.Y <= y) == (bb.Y <= y) {
					continue
				}
				x := a.X + (y-a.Y)*(bb.X-a.X)/(bb.Y-a.Y)
				w := 1
				if bb.Y < a.Y {
					w = -1
				}
				xs = append(xs, cross{x, w})
			}
		}
		if len(xs) < 2 {
			continue
		}
		sort.Slice(xs, func(i, j int) bool { return xs[i].x < xs[j].x })
		wind := 0
		for k := 0; k+1 < len(xs); k++ {
			wind += xs[k].w
			if wind == 0 {
				continue
			}
			x0 := int(math.Ceil((xs[k].x - g.origin.X) / g.step))
			x1 := int(math.Floor((xs[k+1].x - g.origin.X) / g.step))
			x0, x1 = max(x0, 0), min(x1, g.nx-1)
			for ix := x0; ix <= x1; ix++ {
				f(g.index(ix, iy))
			}
		}
	}
}

// zones tracks which signals' clearance zones cover each cell of a layer:
// a count and the owner (mixed when several signals cover a cell). Exact
// zones also keep the owners of mixed cells, so that zones can be taken
// off again.
type zones struct {
	cnt []uint16
	sig []int32
	// Exact zones: the owners of a mixed cell are in slab[mi[cell]] (0: none;
	// slab[0] unused). Lists are reused through free.
	exact bool
	mi    []int32
	slab  [][]owned
	free  []int32
}

// owned is a signal's count of zones on a mixed cell (a slice of these takes
// a fraction of a map's memory, and fine grids have millions of such cells).
type owned struct {
	sig int32
	n   uint16
}

const mixed int32 = -1

func newZones(n int, exact bool) *zones {
	z := &zones{cnt: make([]uint16, n), sig: make([]int32, n), exact: exact}
	if exact {
		z.mi = make([]int32, n)
		z.slab = make([][]owned, 1, 64)
	}
	return z
}

// list returns a free owner list's index.
func (z *zones) list() int32 {
	if k := len(z.free); k > 0 {
		x := z.free[k-1]
		z.free = z.free[:k-1]
		return x
	}
	z.slab = append(z.slab, nil)
	return int32(len(z.slab) - 1)
}

func (z *zones) add(i int, sig int32) {
	switch {
	case z.cnt[i] == 0:
		z.sig[i] = sig
	case z.sig[i] == sig:
	case z.sig[i] != mixed:
		if z.exact {
			x := z.list()
			z.slab[x] = append(z.slab[x][:0], owned{z.sig[i], z.cnt[i]})
			z.mi[i] = x
		}
		z.sig[i] = mixed
	}
	if z.sig[i] == mixed && z.exact {
		x := z.mi[i]
		m := z.slab[x]
		k := 0
		for k < len(m) && m[k].sig != sig {
			k++
		}
		if k == len(m) {
			m = append(m, owned{sig: sig})
		}
		m[k].n++
		z.slab[x] = m
	}
	if z.cnt[i] < math.MaxUint16 {
		z.cnt[i]++
	}
}

// addRun adds a zone of sig to the cells i0 to i1.
func (z *zones) addRun(i0, i1 int, sig int32) {
	cnt, zs := z.cnt[i0:i1+1], z.sig[i0:i1+1]
	for k := range cnt {
		c := cnt[k]
		switch {
		case c == 0:
			zs[k] = sig
		case zs[k] == sig:
		default:
			z.add(i0+k, sig)
			continue
		}
		if c < math.MaxUint16 {
			cnt[k] = c + 1
		}
	}
}

// removeRun takes a zone of sig off the cells i0 to i1 (exact zones only).
func (z *zones) removeRun(i0, i1 int, sig int32) {
	cnt, zs := z.cnt[i0:i1+1], z.sig[i0:i1+1]
	for k := range cnt {
		c := cnt[k]
		switch {
		case c == 0:
		case zs[k] != mixed:
			if c--; c == 0 {
				zs[k] = 0
			}
			cnt[k] = c
		default:
			z.remove(i0+k, sig)
		}
	}
}

// remove takes one zone of sig off a cell (exact zones only).
func (z *zones) remove(i int, sig int32) {
	if z.cnt[i] == 0 {
		return
	}
	z.cnt[i]--
	if z.sig[i] != mixed {
		if z.cnt[i] == 0 {
			z.sig[i] = 0
		}
		return
	}
	x := z.mi[i]
	m := z.slab[x]
	for k := range m {
		if m[k].sig == sig {
			if m[k].n--; m[k].n == 0 {
				m = append(m[:k], m[k+1:]...)
			}
			break
		}
	}
	z.slab[x] = m
	if len(m) == 1 {
		z.sig[i] = m[0].sig
		z.mi[i] = 0
		z.free = append(z.free, x)
	}
}

// blocks reports whether a cell is closed to sig.
func (z *zones) blocks(i int, sig int32) bool {
	return z.cnt[i] > 0 && z.sig[i] != sig
}

// owners lists the signals whose zones cover a cell.
func (z *zones) owners(i int) []int32 {
	if z.cnt[i] == 0 {
		return nil
	}
	if z.sig[i] != mixed {
		return []int32{z.sig[i]}
	}
	var out []int32
	for _, o := range z.mixedOwners(i) {
		out = append(out, o.sig)
	}
	return out
}

// owns tells whether sig's zones cover a cell (without allocating).
func (z *zones) owns(i int, sig int32) bool {
	if z.cnt[i] == 0 {
		return false
	}
	if z.sig[i] != mixed {
		return z.sig[i] == sig
	}
	for _, o := range z.mixedOwners(i) {
		if o.sig == sig {
			return true
		}
	}
	return false
}

// entersOther tells whether a cell holds the zone of a signal other than
// skip that cell from doesn't hold (without allocating).
func (z *zones) entersOther(from, i int, skip int32) bool {
	if z.cnt[i] == 0 {
		return false
	}
	if z.sig[i] != mixed {
		o := z.sig[i]
		return o != skip && !z.owns(from, o)
	}
	for _, o := range z.mixedOwners(i) {
		if o.sig != skip && !z.owns(from, o.sig) {
			return true
		}
	}
	return false
}

// others counts the signals other than skip whose zones cover a cell
// (without allocating).
func (z *zones) others(i int, skip int32) int {
	if z.cnt[i] == 0 {
		return 0
	}
	if z.sig[i] != mixed {
		if z.sig[i] == skip {
			return 0
		}
		return 1
	}
	n := 0
	for _, o := range z.mixedOwners(i) {
		if o.sig != skip {
			n++
		}
	}
	return n
}

// any tells whether one of the signals whose zones cover a cell satisfies
// f (without allocating).
func (z *zones) any(i int, f func(int32) bool) bool {
	if z.cnt[i] == 0 {
		return false
	}
	if z.sig[i] != mixed {
		return f(z.sig[i])
	}
	for _, o := range z.mixedOwners(i) {
		if f(o.sig) {
			return true
		}
	}
	return false
}

// mixedOwners are a mixed cell's owners (none recorded for zones that
// aren't exact).
func (z *zones) mixedOwners(i int) []owned {
	if !z.exact {
		return nil
	}
	return z.slab[z.mi[i]]
}
