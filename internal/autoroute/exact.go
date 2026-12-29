package autoroute

import (
	"math"

	"beagle/internal/geom"
)

// Track zones are sampled at cells and at the midpoints of diagonal
// steps. Between those samples a diagonal step can still cut a sharp
// corner of a zone (a rectangle's, a pad's), so near obstacles the step is
// also checked exactly against the zones' polygons, which are kept here.

// shapeIndex holds the polygons of a class's fixed track zones on one
// layer, bucketed by area.
type shapeIndex struct {
	shapes  []indexedShape
	buckets map[[2]int][]int
}

type indexedShape struct {
	shape  geom.Shape
	bounds geom.Rect
	owner  int32
	// A capsule instead of a shape (round, long and offset pads' zones,
	// exact): the points within capR of the segment capA-capB.
	isCap      bool
	capA, capB geom.Pt
	capR       float64
}

const bucketSize = 2.0 // mm

func bucketsOf(b geom.Rect, f func(k [2]int)) {
	for x := int(math.Floor(b.Min.X / bucketSize)); x <= int(math.Floor(b.Max.X/bucketSize)); x++ {
		for y := int(math.Floor(b.Min.Y / bucketSize)); y <= int(math.Floor(b.Max.Y/bucketSize)); y++ {
			f([2]int{x, y})
		}
	}
}

func (ix *shapeIndex) add(s geom.Shape, owner int32) {
	if ix.buckets == nil {
		ix.buckets = map[[2]int][]int{}
	}
	b := s.Bounds()
	if b.Empty() {
		return
	}
	n := len(ix.shapes)
	ix.shapes = append(ix.shapes, indexedShape{shape: s, bounds: b, owner: owner})
	bucketsOf(b, func(k [2]int) { ix.buckets[k] = append(ix.buckets[k], n) })
}

// addCapsule adds the zone within rad of the segment a-b.
func (ix *shapeIndex) addCapsule(a, b geom.Pt, rad float64, owner int32) {
	if ix.buckets == nil {
		ix.buckets = map[[2]int][]int{}
	}
	bd := geom.EmptyRect().Extend(a).Extend(b).Inflate(rad)
	n := len(ix.shapes)
	ix.shapes = append(ix.shapes, indexedShape{bounds: bd, owner: owner, isCap: true, capA: a, capB: b, capR: rad})
	bucketsOf(bd, func(k [2]int) { ix.buckets[k] = append(ix.buckets[k], n) })
}

// addFixedTrack marks a fixed track zone of a class on a layer.
func (r *router) addFixedTrack(c *wclass, li int, s geom.Shape, owner int32) {
	r.rasterTrack(s, c.fixed, li, func(z *zones, i int) { z.add(i, owner) })
	for len(c.exact) <= li {
		c.exact = append(c.exact, &shapeIndex{})
	}
	c.exact[li].add(s, owner)
}

// diagonalClear tells whether the step a-b (diagonal or straight) on a
// layer stays out of the fixed track zones of other signals (exactly, not
// only at samples).
func (r *router) diagonalClear(s *signal, li int, a, b geom.Pt) bool {
	c := s.class
	if li >= len(c.exact) {
		return true
	}
	ix := c.exact[li]
	seg := geom.EmptyRect().Extend(a).Extend(b)
	seen := map[int]bool{}
	clear := true
	bucketsOf(seg, func(k [2]int) {
		if !clear {
			return
		}
		for _, n := range ix.buckets[k] {
			if seen[n] {
				continue
			}
			seen[n] = true
			e := &ix.shapes[n]
			if e.owner == s.id || !e.bounds.Overlaps(seg) {
				continue
			}
			if e.isCap {
				if segDist(a, b, e.capA, e.capB) < e.capR {
					clear = false
					return
				}
				continue
			}
			for _, ct := range e.shape {
				for i := range ct {
					if segmentsCross(a, b, ct[i], ct[(i+1)%len(ct)]) {
						clear = false
						return
					}
				}
			}
		}
	})
	return clear
}

// segmentsCross tells whether segments p1-p2 and q1-q2 intersect.
func segmentsCross(p1, p2, q1, q2 geom.Pt) bool {
	d1 := cross(q1, q2, p1)
	d2 := cross(q1, q2, p2)
	d3 := cross(p1, p2, q1)
	d4 := cross(p1, p2, q2)
	return ((d1 > 0) != (d2 > 0)) && ((d3 > 0) != (d4 > 0))
}

func cross(a, b, c geom.Pt) float64 {
	return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)
}
