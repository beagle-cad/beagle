package autoroute

import (
	"math"

	"beagle/internal/geom"
)

// Gridless TopRouter tracks (Strategy.TopFree). Eagle's TopRouter is
// gridless: its tracks bend round the pads in short segments, pulled tight
// like rubber bands (seen round a connector's pins), and so
// leave more room for the signals after them and reach between pins that a
// grid can't. Here the grid search finds the way round the obstacles and
// tauten pulls that path tight, checked exactly against the zones of other
// signals' copper: the fixed ones (wclass.exact) and the tracks the pass
// laid (topIndex).

// topSeg is a laid track's segment, for the exact checks of the tracks
// after it in the TopRouter pass.
type topSeg struct {
	rt   *route
	li   int
	a, b geom.Pt
}

// topIndex buckets the segments of the routes laid in the TopRouter pass.
type topIndex struct {
	segs    []topSeg
	buckets map[[2]int][]int
}

func (ix *topIndex) add(r *router, rt *route) {
	segs, _ := r.geometry(rt)
	for _, sg := range segs {
		n := len(ix.segs)
		ix.segs = append(ix.segs, topSeg{rt, sg.li, sg.a, sg.b})
		// Wide enough for any class's zone round the segment.
		bucketsOf(geom.EmptyRect().Extend(sg.a).Extend(sg.b).Inflate(r.topReach), func(k [2]int) {
			ix.buckets[k] = append(ix.buckets[k], n)
		})
	}
}

// topClear tells whether a track of signal s from a to b on layer li keeps
// its clearance, exactly: from the fixed copper of other signals, the
// board's edge, holes and restrict areas (the class's exact zones), and
// from the tracks laid in this pass.
func (r *router) topClear(s *signal, li int, a, b geom.Pt) bool {
	const margin = 5e-3 // mm: a track at the clearance exactly stays legal
	c := s.class
	seg := geom.EmptyRect().Extend(a).Extend(b)
	if li < len(c.exact) {
		ix := c.exact[li]
		box := seg.Inflate(margin)
		seen := map[int]bool{}
		clear := true
		bucketsOf(box, func(k [2]int) {
			if !clear {
				return
			}
			for _, n := range ix.buckets[k] {
				if seen[n] {
					continue
				}
				seen[n] = true
				e := &ix.shapes[n]
				if e.owner == s.id || !e.bounds.Overlaps(box) {
					continue
				}
				if e.isCap {
					if segDist(a, b, e.capA, e.capB) < e.capR+margin {
						clear = false
						r.topWhy = e
						return
					}
					continue
				}
				for _, ct := range e.shape {
					for i := range ct {
						p, q := ct[i], ct[(i+1)%len(ct)]
						if segmentsCross(a, b, p, q) || segDist(a, b, p, q) < margin {
							clear = false
							r.topWhy = e
							return
						}
					}
				}
			}
		})
		if !clear {
			return false
		}
	}
	if r.topIx == nil {
		return true
	}
	seen := map[int]bool{}
	clear := true
	bucketsOf(seg, func(k [2]int) {
		if !clear {
			return
		}
		for _, n := range r.topIx.buckets[k] {
			if seen[n] {
				continue
			}
			seen[n] = true
			t := &r.topIx.segs[n]
			if t.li != li || !t.rt.laid || t.rt.sig == s {
				continue
			}
			o := t.rt.class()
			rad := o.width/2 + r.gap(c, "wire", "wire", o.number) + c.width/2
			if segDist(a, b, t.a, t.b) < rad+margin {
				clear = false
				return
			}
		}
	})
	return clear
}

// tauten pulls a via-free route tight (see topClear) and keeps the result
// as its gridless polyline (route.free), with the cells along it as its
// path. Routes with vias are left as they are.
func (r *router) tauten(rt *route) {
	p := rt.path
	li := p[0].li
	for _, st := range p {
		if st.li != li {
			return
		}
	}
	s := rt.sig
	pts := []geom.Pt{rt.ends[0].at}
	for _, st := range p {
		pts = appendPt(pts, r.g.pt(st.cell))
	}
	pts = appendPt(pts, rt.ends[1].at)
	clear := func(a, b geom.Pt) bool { return r.topClear(s, li, a, b) }
	simplify := func(pts []geom.Pt) []geom.Pt {
		out := []geom.Pt{pts[0]}
		for i := 0; i < len(pts)-1; {
			j := i + 1
			for j+1 < len(pts) && clear(pts[i], pts[j+1]) {
				j++
			}
			out = append(out, pts[j])
			i = j
		}
		return out
	}
	pts = simplify(pts)
	splits := 0
	for iter := 0; iter < 40; iter++ {
		moved := false
		for i := 1; i+1 < len(pts); i++ {
			u, v, w := pts[i-1], pts[i], pts[i+1]
			t := closestOn(v, u, w)
			if v.Dist(t) < 1e-3 {
				continue
			}
			lo, hi := 0.0, 1.0
			for k := 0; k < 12; k++ {
				m := (lo + hi) / 2
				q := lerp(v, t, m)
				if clear(u, q) && clear(q, w) {
					lo = m
				} else {
					hi = m
				}
			}
			if lo > 0 {
				pts[i] = lerp(v, t, lo)
				moved = true
			}
		}
		pts = simplify(pts)
		if !moved {
			if splits >= 3 {
				break
			}
			// Halve the segments, so that the band can wrap round the
			// obstacles more closely, and pull again.
			splits++
			out := []geom.Pt{pts[0]}
			for i := 1; i < len(pts); i++ {
				if pts[i-1].Dist(pts[i]) > 2*r.g.step {
					out = append(out, lerp(pts[i-1], pts[i], 0.5))
				}
				out = append(out, pts[i])
			}
			pts = out
		}
	}
	// The cells along the polyline (connectivity, conflicts, ripups), from
	// the route's own first cell to its last.
	cells := []step{p[0]}
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		n := int(math.Ceil(a.Dist(b)/(r.g.step/3))) + 1
		for k := 0; k <= n; k++ {
			c := r.g.nearest(lerp(a, b, float64(k)/float64(n)))
			if c != cells[len(cells)-1].cell {
				cells = append(cells, step{li, c})
			}
		}
	}
	if last := p[len(p)-1]; cells[len(cells)-1].cell != last.cell {
		cells = append(cells, last)
	}
	rt.gridPath = rt.path
	rt.free = pts
	rt.path = cells
}

func appendPt(pts []geom.Pt, p geom.Pt) []geom.Pt {
	if len(pts) > 0 && pts[len(pts)-1].Eq(p, 1e-9) {
		return pts
	}
	return append(pts, p)
}

func lerp(a, b geom.Pt, t float64) geom.Pt {
	return geom.Pt{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
}

// closestOn is the point of the segment a-b nearest p.
func closestOn(p, a, b geom.Pt) geom.Pt {
	dx, dy := b.X-a.X, b.Y-a.Y
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return a
	}
	t := ((p.X-a.X)*dx + (p.Y-a.Y)*dy) / l2
	t = math.Max(0, math.Min(1, t))
	return geom.Pt{X: a.X + dx*t, Y: a.Y + dy*t}
}
