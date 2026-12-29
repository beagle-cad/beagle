package autoroute

import (
	"container/heap"
	"fmt"
	"math"
	"os"

	"beagle/internal/geom"
)

// The topological TopRouter (Strategy.TopTopo, opt-in: the grid search
// pulled tight lays more signals as Eagle's pass does). Eagle's TopRouter
// tracks wrap round the pads in short segments and run in tight bundles
// (42% of their length in short slanted pieces, the straight runs mostly
// across and along between rows of pins): a rubber band router. A track
// laid early is not fixed where it lies; a later one may pass between it
// and a pad when the gap has room for both, moving it aside. Beagle's grid
// pass fixes each track where the search put it, so the later ones find
// less room.
//
// Here each routed layer is triangulated over points on the obstacles'
// outlines (pads, SMDs, other copper, the board's edge, holes, restrict
// areas). A track is a sequence of crossings of the triangles' edges,
// each at a place among the crossings already on the edge; the tracks
// never cross inside a triangle (they are chords of it, and two chords
// may not interleave), and an edge between two obstacles takes only as
// many tracks as fit between them. The tracks' shapes follow from that:
// each crossing slides along its edge to pull its track tight, kept
// apart from its neighbours there, and a track wraps round an obstacle's
// corner on an arc. Every track is checked exactly (topClear's fixed
// zones, and the pass's other tracks) whenever it moves; a signal whose
// tracks or neighbours would not keep the rules is not laid.

// topoObs is a piece of copper, a hole, the board's edge or a restrict
// area the TopRouter's tracks keep away from.
type topoObs struct {
	li     int // routed layer; -1: every layer
	shape  geom.Shape
	isCap  bool
	ca, cb geom.Pt
	rad    float64
	owner  int32
	num    int     // the owner's net class number
	kind   string  // "pad", "smd", "via", "wire"; "": a fixed clearance d
	d      float64 // the clearance when kind is ""
}

func (r *router) recordTopo(o topoObs) {
	if r.strat.TopRouter && r.strat.TopTopo {
		r.topoObs = append(r.topoObs, o)
	}
}

// topoGap is how far a track of class c keeps from the obstacle's
// copper.
func (r *router) topoGap(c *wclass, o *topoObs) float64 {
	if o.kind == "" {
		return o.d
	}
	return r.gap(c, "wire", o.kind, o.num)
}

type tedge struct {
	u, v   int32 // points, u < v
	solid  bool
	along  int32   // a track running along the edge from obstacle to obstacle (-1: none)
	cross  []int32 // crossings, in order from u
	length float64
	opp    [2]int32 // the obstacles of the points across the edge in its two triangles (-1: none)
}

type tcross struct {
	track int32
	e     int32
	pos   float64 // distance from the edge's u
}

// tchord is a track's piece inside a triangle: from a crossing (>= 0) or
// a point (-1-point) to another.
type tchord struct {
	track int32
	a, b  int32
}

type ttrack struct {
	sig    *signal
	cls    *wclass
	ta, tb *term
	va, vb int32 // the points of the start and end obstacles it leaves and reaches
	cross  []int32
	along  int32 // the edge it runs along, or -1
	tris   []int32
	pts    []geom.Pt // its shape, from ta.at to tb.at
	box    geom.Rect
	alive  bool
	cost   float64
}

// topoLayer is a routed layer's triangulation and the tracks on it.
type topoLayer struct {
	li      int
	d       *delaunay
	vobs    []int32 // per point: its obstacle (-1: the super triangle's)
	pass    []bool  // per triangle: tracks may run in it
	tedges  [][3]int32
	edges   []tedge
	vtris   [][]int32
	chords  [][]tchord
	obsPts  map[int32][]int32
	termObs map[*term][]int32
	cross   []tcross
	tracks  []*ttrack
	buckets map[[2]int][]int32 // tracks by area
	// ends per edge and class number (see ends)
	endsCache map[[2]int32][2]float64
	// the obstacles on the layer by area
	obsBuckets map[[2]int][]int32
	obsBox     map[int32]geom.Rect
}

type topo struct {
	r      *router
	layers []*topoLayer
	// The last failed check (debugging).
	failA, failB geom.Pt
	failWhy      string
}

func (r *router) newTopo() *topo {
	return &topo{r: r, layers: make([]*topoLayer, len(r.layers))}
}

// layer builds (once) the triangulation of a routed layer.
func (tp *topo) layer(li int) *topoLayer {
	if tp.layers[li] != nil {
		return tp.layers[li]
	}
	r := tp.r
	L := &topoLayer{li: li, obsPts: map[int32][]int32{}, termObs: map[*term][]int32{}, buckets: map[[2]int][]int32{}, endsCache: map[[2]int32][2]float64{}}
	tp.layers[li] = L
	var pts []geom.Pt
	var owner []int32
	seen := map[[2]int64]bool{}
	add := func(p geom.Pt, o int32) {
		k := [2]int64{int64(math.Round(p.X * 1e5)), int64(math.Round(p.Y * 1e5))}
		if seen[k] {
			return
		}
		seen[k] = true
		pts = append(pts, p)
		owner = append(owner, o)
	}
	const step = 0.8 // mm: the longest gap between an obstacle's points
	L.obsBuckets, L.obsBox = map[[2]int][]int32{}, map[int32]geom.Rect{}
	for oi := range r.topoObs {
		o := &r.topoObs[oi]
		if o.li >= 0 && o.li != li {
			continue
		}
		id := int32(oi)
		var bx geom.Rect
		if o.isCap {
			bx = geom.EmptyRect().Extend(o.ca).Extend(o.cb).Inflate(o.rad)
		} else {
			bx = o.shape.Bounds()
		}
		L.obsBox[id] = bx
		bucketsOf(bx, func(k [2]int) { L.obsBuckets[k] = append(L.obsBuckets[k], id) })
		if o.isCap {
			// The polygon round the circle, not inside it.
			const n = 24
			rad := o.rad/math.Cos(math.Pi/n) + 1e-3
			for _, c := range [2]geom.Pt{o.ca, o.cb} {
				for k := 0; k < n; k++ {
					a := 2 * math.Pi * float64(k) / n
					add(geom.Pt{X: c.X + rad*math.Cos(a), Y: c.Y + rad*math.Sin(a)}, id)
				}
				if o.ca.Eq(o.cb, 1e-9) {
					break
				}
			}
			if l := o.ca.Dist(o.cb); l > 1e-9 {
				u := o.cb.Sub(o.ca).Scale(1 / l)
				nrm := geom.Pt{X: -u.Y, Y: u.X}.Scale(rad)
				m := int(math.Ceil(l / step))
				for k := 1; k < m; k++ {
					p := lerp(o.ca, o.cb, float64(k)/float64(m))
					add(p.Add(nrm), id)
					add(p.Sub(nrm), id)
				}
			}
			continue
		}
		for _, ct := range o.shape {
			var last geom.Pt
			for i := range ct {
				p, q := ct[i], ct[(i+1)%len(ct)]
				if i == 0 || p.Dist(last) >= 0.15 {
					// Round outlines: points 0.15 mm apart at least.
					add(p, id)
					last = p
				}
				if l := p.Dist(q); l > step {
					m := int(math.Ceil(l / step))
					for k := 1; k < m; k++ {
						add(lerp(p, q, float64(k)/float64(m)), id)
					}
				}
			}
		}
	}
	L.d = triangulate(pts)
	L.vobs = make([]int32, len(L.d.pts))
	for i := range L.vobs {
		L.vobs[i] = -1
	}
	copy(L.vobs, owner)
	for i, o := range owner {
		L.obsPts[o] = append(L.obsPts[o], int32(i))
	}
	L.vtris = make([][]int32, len(L.d.pts))
	L.pass = make([]bool, len(L.d.tris))
	L.tedges = make([][3]int32, len(L.d.tris))
	L.chords = make([][]tchord, len(L.d.tris))
	eidx := map[[2]int32]int32{}
	for ti := range L.d.tris {
		t := &L.d.tris[ti]
		if t.dead {
			continue
		}
		ok := true
		for _, v := range t.v {
			if v >= L.d.super {
				ok = false
			}
		}
		if ok {
			a, b, c := L.vobs[t.v[0]], L.vobs[t.v[1]], L.vobs[t.v[2]]
			if a == b && b == c {
				ok = false // inside an obstacle
			}
		}
		if ok && r.outline != nil {
			p0, p1, p2 := L.d.pts[t.v[0]], L.d.pts[t.v[1]], L.d.pts[t.v[2]]
			ok = evenOdd(r.outline, geom.Pt{X: (p0.X + p1.X + p2.X) / 3, Y: (p0.Y + p1.Y + p2.Y) / 3})
		}
		L.pass[ti] = ok
		for k := 0; k < 3; k++ {
			u, v := t.v[k], t.v[(k+1)%3]
			L.vtris[u] = append(L.vtris[u], int32(ti))
			key := [2]int32{min(u, v), max(u, v)}
			e, ok := eidx[key]
			if !ok {
				e = int32(len(L.edges))
				eidx[key] = e
				L.edges = append(L.edges, tedge{u: key[0], v: key[1], along: -1, opp: [2]int32{-1, -1},
					length: L.d.pts[key[0]].Dist(L.d.pts[key[1]]),
					solid:  key[0] >= L.d.super || key[1] >= L.d.super || L.vobs[key[0]] == L.vobs[key[1]]})
			}
			L.tedges[ti][k] = e
			if w := t.v[(k+2)%3]; w < L.d.super {
				ed := &L.edges[e]
				if ed.opp[0] == -1 {
					ed.opp[0] = L.vobs[w]
				} else {
					ed.opp[1] = L.vobs[w]
				}
			}
		}
	}
	// The terminals: their signal's pads and SMDs on this layer.
	for oi, o := range r.topoObs {
		if (o.li >= 0 && o.li != li) || (o.kind != "pad" && o.kind != "smd") || o.owner < 1 {
			continue
		}
		s := r.signals[o.owner-1]
		for _, t := range s.terms {
			in := false
			if o.isCap {
				in = segPointDist(o.ca, o.cb, t.at) <= o.rad+1e-6
			} else {
				in = evenOdd(o.shape, t.at)
			}
			if in {
				L.termObs[t] = append(L.termObs[t], int32(oi))
			}
		}
	}
	return L
}

func segPointDist(a, b, p geom.Pt) float64 { return p.Dist(closestOn(p, a, b)) }

// evenOdd tells whether p is inside s by the even-odd rule.
func evenOdd(s geom.Shape, p geom.Pt) bool {
	in := false
	for _, c := range s {
		for i := range c {
			a, b := c[i], c[(i+1)%len(c)]
			if (a.Y > p.Y) != (b.Y > p.Y) {
				x := a.X + (p.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y)
				if x > p.X {
					in = !in
				}
			}
		}
	}
	return in
}

// side is the index (0..2) of edge e in triangle t: from t.v[k] to
// t.v[k+1].
func (L *topoLayer) side(t, e int32) int {
	for k := 0; k < 3; k++ {
		if L.tedges[t][k] == e {
			return k
		}
	}
	return -1
}

// across is the triangle on the other side of triangle t's side k.
func (L *topoLayer) across(t int32, k int) int32 {
	return L.d.tris[t].n[(k+2)%3]
}

// cyc is the place of a crossing (at index i of n, or a new one before
// index i when virt) on triangle t's side k, round the triangle's
// boundary: vertex k at k, its side's crossings between k and k+1.
func (L *topoLayer) cyc(t int32, k int, i, n int, virt bool) float64 {
	f := float64(i+1) / float64(n+1)
	if virt {
		f = (float64(i) + 0.5) / float64(n+1)
	}
	if L.edges[L.tedges[t][k]].u != L.d.tris[t].v[k] {
		f = 1 - f
	}
	return float64(k) + f
}

// endCyc is the place of a chord's end in triangle t.
func (L *topoLayer) endCyc(t int32, end int32) float64 {
	if end < 0 {
		p := -1 - end
		for k, v := range L.d.tris[t].v {
			if v == p {
				return float64(k)
			}
		}
		return -1
	}
	c := &L.cross[end]
	k := L.side(t, c.e)
	ed := &L.edges[c.e]
	for i, x := range ed.cross {
		if x == end {
			return L.cyc(t, k, i, len(ed.cross), false)
		}
	}
	return -1
}

// interleave tells whether chord p-q and chord x-y cross (ends shared
// don't).
func interleave(p, q, x, y float64) bool {
	const eps = 1e-12
	if math.Abs(x-p) < eps || math.Abs(x-q) < eps || math.Abs(y-p) < eps || math.Abs(y-q) < eps {
		return false
	}
	in := func(z float64) bool {
		d := math.Mod(z-p+6, 3)
		return d > 0 && d < math.Mod(q-p+6, 3)
	}
	return in(x) != in(y)
}

// chordFree tells whether a new chord p-q in triangle t crosses none of
// its chords.
func (L *topoLayer) chordFree(t int32, p, q float64) bool {
	for _, ch := range L.chords[t] {
		if interleave(p, q, L.endCyc(t, ch.a), L.endCyc(t, ch.b)) {
			return false
		}
	}
	return true
}

// width is the room a track of class c takes across an edge, and the
// clearance it keeps from the next track.
func (tp *topo) width(c *wclass) (w, g float64) {
	return c.width, tp.r.gap(c, "wire", "wire", c.number)
}

// obsDist is how far p lies from an obstacle's copper (0 inside).
func obsDist(o *topoObs, p geom.Pt) float64 {
	if o.isCap {
		return math.Max(0, segPointDist(o.ca, o.cb, p)-o.rad)
	}
	if evenOdd(o.shape, p) {
		return 0
	}
	d := math.Inf(1)
	for _, ct := range o.shape {
		for i := range ct {
			d = math.Min(d, geom.SegmentDist(p, ct[i], ct[(i+1)%len(ct)]))
		}
	}
	return d
}

// ends is the room on edge e for tracks of class c: from lo to hi (from
// u), the points where they keep their clearance from the edge's two
// obstacles (measured from the copper, not from the points).
func (tp *topo) ends(L *topoLayer, e int32, c *wclass) (lo, hi float64) {
	k := [2]int32{e, int32(c.number)}
	if v, ok := L.endsCache[k]; ok {
		return v[0], v[1]
	}
	r := tp.r
	ed := &L.edges[e]
	pu, pv := L.d.pts[ed.u], L.d.pts[ed.v]
	w := c.width
	// Every obstacle near the edge counts, not only its two ends': where
	// copper overlaps, an edge can run through a third piece.
	box := geom.EmptyRect().Extend(pu).Extend(pv).Inflate(r.topReach + 0.5)
	var near []*topoObs
	seen := map[int32]bool{}
	bucketsOf(box, func(bk [2]int) {
		for _, o := range L.obsBuckets[bk] {
			if !seen[o] {
				seen[o] = true
				if (o == ed.opp[0] || o == ed.opp[1]) && o != L.vobs[ed.u] && o != L.vobs[ed.v] {
					continue // across the edge: the triangles take care of it
				}
				if L.obsBox[o].Overlaps(box) {
					near = append(near, &r.topoObs[o])
				}
			}
		}
	})
	free := func(s float64) bool {
		p := lerp(pu, pv, s/ed.length)
		for _, o := range near {
			if obsDist(o, p) < r.topoGap(c, o)+w/2+topoMargin {
				return false
			}
		}
		return true
	}
	// The free stretch: sampled, its ends found by halving.
	n := max(8, int(ed.length/0.02))
	if n > 400 {
		n = 400
	}
	first, last, runs := -1, -1, 0
	prev := false
	for i := 0; i <= n; i++ {
		f := free(ed.length * float64(i) / float64(n))
		if f && !prev {
			runs++
			if first < 0 {
				first = i
			}
		}
		if f {
			last = i
		}
		prev = f
	}
	if runs != 1 {
		// No room, or copper in the middle of the edge.
		lo, hi = 1, 0
		L.endsCache[k] = [2]float64{lo, hi}
		return lo, hi
	}
	edge := func(a, b float64) float64 { // a not free, b free
		for range 25 {
			m := (a + b) / 2
			if free(m) {
				b = m
			} else {
				a = m
			}
		}
		return b
	}
	step := ed.length / float64(n)
	lo, hi = 0, ed.length
	if first > 0 {
		lo = edge(step*float64(first-1), step*float64(first))
	}
	if last < n {
		hi = edge(step*float64(last+1), step*float64(last))
	}
	L.endsCache[k] = [2]float64{lo, hi}
	return lo, hi
}

// bounds is where on edge e (from u) a new track of class c crossing at
// gap g may lie with the tracks there pushed aside: lo..hi (lo > hi:
// no room).
func (tp *topo) bounds(L *topoLayer, e int32, g int, c *wclass, dir geom.Pt) (lo, hi float64) {
	ed := &L.edges[e]
	w, gw := tp.width(c)
	lo, hi = tp.ends(L, e, c)
	d := L.d.pts[ed.v].Sub(L.d.pts[ed.u])
	sinOf := func(t geom.Pt) float64 {
		return math.Max(0.3, math.Abs(d.X*t.Y-d.Y*t.X)/math.Max(1e-12, d.Len()*t.Len()))
	}
	sn := 1.0 // the new track's way across is not known yet
	for i, x := range ed.cross {
		o := L.tracks[L.cross[x].track].cls
		ow, og := tp.width(o)
		// Apart by the clearance across the tracks, more along an edge
		// crossed aslant (as room).
		sp := (ow/2 + math.Max(gw, og) + w/2 + topoMargin) / math.Min(sn, sinOf(tp.dirAt(L, x)))
		if tp.r.strat.TopNoPush {
			// The tracks stay where they are.
			pos := L.cross[x].pos
			if i == g-1 {
				lo = math.Max(lo, pos+sp)
			} else if i == g {
				hi = math.Min(hi, pos-sp)
			}
			continue
		}
		if i < g {
			lo += sp
		} else {
			hi -= sp
		}
	}
	return lo, hi
}

// best is the point of segment a-b (a parameter 0..1) where a path from
// p to q crossing it is shortest.
func best(a, b, p, q geom.Pt) float64 {
	d := b.Sub(a)
	l2 := d.X*d.X + d.Y*d.Y
	if l2 < 1e-18 {
		return 0
	}
	sp, sq := orient(a, b, p), orient(a, b, q)
	if (sp > 0) == (sq > 0) {
		// Both on one side: mirror q.
		t := ((q.X-a.X)*d.X + (q.Y-a.Y)*d.Y) / l2
		f := geom.Pt{X: a.X + d.X*t, Y: a.Y + d.Y*t}
		q = f.Add(f.Sub(q))
		sq = -sq
	}
	if math.Abs(sp-sq) < 1e-18 {
		return 0.5
	}
	// The line p-q meets the line a-b at the parameter where the orient
	// value is 0.
	k := sp / (sp - sq)
	x := lerp(p, q, k)
	return ((x.X-a.X)*d.X + (x.Y-a.Y)*d.Y) / l2
}

// The search's states: crossing edge e at gap g into triangle t.
type tstate struct {
	e, t   int32
	g      int32
	pt     geom.Pt
	cost   float64
	parent int32
	start  int32 // the start point, for the first crossing
}

type tqItem struct {
	f float64
	s int32
}
type tq []tqItem

func (q tq) Len() int            { return len(q) }
func (q tq) Less(i, j int) bool  { return q[i].f < q[j].f }
func (q tq) Swap(i, j int)       { q[i], q[j] = q[j], q[i] }
func (q *tq) Push(x interface{}) { *q = append(*q, x.(tqItem)) }
func (q *tq) Pop() interface{} {
	o := *q
	it := o[len(o)-1]
	*q = o[:len(o)-1]
	return it
}

// tpath is a found track: from point va through the crossings (edge, gap)
// to point vb, or along edge along.
type tpath struct {
	ta, tb *term
	va, vb int32
	steps  [][2]int32
	at     []float64 // where the search put each crossing (from the edge's u)
	tris   []int32   // the triangle of each chord: start, after each crossing
	along  int32
	cost   float64
}

// search finds a track for signal s from terminal a to terminal b on the
// layer, costing at most limit (mm), or nil.
func (tp *topo) search(L *topoLayer, s *signal, as, bs []*term, limit float64) *tpath {
	from, goalT := map[int32]*term{}, map[int32]*term{}
	var oa []int32
	for _, t := range as {
		for _, o := range L.termObs[t] {
			if from[o] == nil {
				from[o] = t
				oa = append(oa, o)
			}
		}
	}
	var gts []*term
	for _, t := range bs {
		if len(L.termObs[t]) > 0 {
			gts = append(gts, t)
		}
		for _, o := range L.termObs[t] {
			goalT[o] = t
		}
	}
	if len(oa) == 0 || len(goalT) == 0 {
		if topoDebug {
			fmt.Fprintf(os.Stderr, "topo %s layer %d: no terminal obstacle (%d, %d)\n", s.src.Name, L.li, len(oa), len(goalT))
		}
		return nil
	}
	goal := map[int32]bool{}
	for o := range goalT {
		goal[o] = true
	}
	// The nearest goal terminal, for the estimate.
	near := func(p geom.Pt) geom.Pt {
		bp, bd := gts[0].at, math.Inf(1)
		for _, t := range gts {
			if d := p.Dist(t.at); d < bd {
				bp, bd = t.at, d
			}
		}
		return bp
	}
	c := s.class
	var states []tstate
	seen := map[[3]int32]int32{}
	q := &tq{}
	var bestPath *tpath
	bestCost := limit
	push := func(st tstate) {
		k := [3]int32{st.e, st.g, st.t}
		if i, ok := seen[k]; ok && states[i].cost <= st.cost {
			return
		}
		if st.cost+st.pt.Dist(near(st.pt)) > bestCost {
			return
		}
		seen[k] = int32(len(states))
		states = append(states, st)
		heap.Push(q, tqItem{st.cost + st.pt.Dist(near(st.pt)), int32(len(states) - 1)})
	}
	// exits pushes the ways out of triangle t from the place p (cycle
	// position pc, point pt) over its sides other than skip.
	exits := func(t int32, pc float64, pt geom.Pt, skip int, cost float64, parent, start int32) {
		for k := 0; k < 3; k++ {
			if k == skip {
				continue
			}
			e := L.tedges[t][k]
			ed := &L.edges[e]
			if ed.solid || ed.along >= 0 {
				continue
			}
			nt := L.across(t, k)
			if nt < 0 || !L.pass[nt] {
				continue
			}
			n := len(ed.cross)
			pu, pv := L.d.pts[ed.u], L.d.pts[ed.v]
			for g := 0; g <= n; g++ {
				tgt := near(pt)
				f0 := best(pu, pv, pt, tgt)
				lo, hi := tp.bounds(L, e, g, c, lerp(pu, pv, f0).Sub(pt))
				if lo > hi {
					continue
				}
				if !L.chordFree(t, pc, L.cyc(t, k, g, n, true)) {
					continue
				}
				f := f0 * ed.length
				f = math.Max(lo, math.Min(hi, f))
				x := lerp(pu, pv, f/ed.length)
				push(tstate{e: e, t: nt, g: int32(g), pt: x, cost: cost + pt.Dist(x), parent: parent, start: start})
			}
		}
	}
	for _, o := range oa {
		a := from[o]
		for _, v := range L.obsPts[o] {
			pv := L.d.pts[v]
			for _, t := range L.vtris[v] {
				if !L.pass[t] {
					continue
				}
				k := 0
				for L.d.tris[t].v[k] != v {
					k++
				}
				// Straight to a goal point of the triangle, along an edge.
				for j := 1; j <= 2; j++ {
					w := L.d.tris[t].v[(k+j)%3]
					if w >= L.d.super || !goal[L.vobs[w]] {
						continue
					}
					e := L.tedges[t][k]
					if j == 2 {
						e = L.tedges[t][(k+2)%3]
					}
					ed := &L.edges[e]
					if len(ed.cross) > 0 || ed.along >= 0 {
						continue
					}
					b := goalT[L.vobs[w]]
					cost := a.at.Dist(pv) + pv.Dist(L.d.pts[w]) + L.d.pts[w].Dist(b.at)
					if cost < bestCost {
						bestCost = cost
						bestPath = &tpath{va: v, vb: w, along: e, cost: cost, ta: a, tb: b}
					}
				}
				exits(t, float64(k), pv, k, a.at.Dist(pv), -1, v)
			}
		}
	}
	for q.Len() > 0 {
		it := heap.Pop(q).(tqItem)
		if it.f >= bestCost {
			break
		}
		st := states[it.s]
		if seen[[3]int32{st.e, st.g, st.t}] != it.s {
			continue
		}
		t := st.t
		k := L.side(t, st.e)
		pc := L.cyc(t, k, int(st.g), len(L.edges[st.e].cross), true)
		// The opposite point: the goal?
		w := L.d.tris[t].v[(k+2)%3]
		if w < L.d.super && goal[L.vobs[w]] && L.chordFree(t, pc, float64((k+2)%3)) {
			b := goalT[L.vobs[w]]
			cost := st.cost + st.pt.Dist(L.d.pts[w]) + L.d.pts[w].Dist(b.at)
			if cost < bestCost {
				p := tp.unwind(L, states, it.s)
				p.vb, p.cost, p.tb = w, cost, b
				p.ta = from[L.vobs[p.va]]
				if tp.valid(L, p) {
					bestCost, bestPath = cost, p
				}
			}
		}
		exits(t, pc, st.pt, k, st.cost, it.s, st.start)
	}
	return bestPath
}

func (tp *topo) unwind(L *topoLayer, states []tstate, i int32) *tpath {
	var steps [][2]int32
	var tris []int32
	var at []float64
	var start int32
	for ; i >= 0; i = states[i].parent {
		st := &states[i]
		steps = append(steps, [2]int32{st.e, st.g})
		tris = append(tris, st.t)
		at = append(at, st.pt.Dist(L.d.pts[L.edges[st.e].u]))
		start = st.start
	}
	p := &tpath{va: start, along: -1}
	for k := len(steps) - 1; k >= 0; k-- {
		p.steps = append(p.steps, steps[k])
		p.at = append(p.at, at[k])
	}
	// The start triangle: across the first crossing's edge from the one
	// it enters.
	e0, first := steps[len(steps)-1][0], tris[len(tris)-1]
	t0 := L.across(first, L.side(first, e0))
	p.tris = append(p.tris, t0)
	for k := len(tris) - 1; k >= 0; k-- {
		p.tris = append(p.tris, tris[k])
	}
	return p
}

// valid tells whether a path crosses no edge twice and its chords don't
// cross each other where it comes through a triangle twice.
func (tp *topo) valid(L *topoLayer, p *tpath) bool {
	es := map[int32]bool{}
	for _, s := range p.steps {
		if es[s[0]] {
			return false
		}
		es[s[0]] = true
	}
	ts := map[int32]bool{}
	for _, t := range p.tris {
		if t < 0 || ts[t] {
			return false
		}
		ts[t] = true
	}
	return true
}

// commit puts a found path on the layer as a track.
func (tp *topo) commit(L *topoLayer, s *signal, p *tpath) int32 {
	id := int32(len(L.tracks))
	tr := &ttrack{sig: s, cls: s.class, ta: p.ta, tb: p.tb, va: p.va, vb: p.vb, along: p.along, alive: true, cost: p.cost}
	L.tracks = append(L.tracks, tr)
	if p.along >= 0 {
		L.edges[p.along].along = id
	}
	var prev int32 = -1 - p.va
	for i, st := range p.steps {
		e, g := st[0], int(st[1])
		ed := &L.edges[e]
		x := int32(len(L.cross))
		L.cross = append(L.cross, tcross{track: id, e: e, pos: p.at[i]})
		ed.cross = append(ed.cross, 0)
		copy(ed.cross[g+1:], ed.cross[g:])
		ed.cross[g] = x
		tr.cross = append(tr.cross, x)
		t := p.tris[i]
		L.chords[t] = append(L.chords[t], tchord{id, prev, x})
		tr.tris = append(tr.tris, t)
		prev = x
	}
	if p.along < 0 {
		t := p.tris[len(p.tris)-1]
		L.chords[t] = append(L.chords[t], tchord{id, prev, -1 - p.vb})
		tr.tris = append(tr.tris, t)
	}
	// The crossings' places: pushed aside from their neighbours, then
	// pulled tight.
	for _, x := range tr.cross {
		tp.place(L, x)
	}
	return id
}

// remove takes a track off the layer.
func (tp *topo) remove(L *topoLayer, id int32) {
	tr := L.tracks[id]
	if !tr.alive {
		return
	}
	tr.alive = false
	if tr.along >= 0 {
		L.edges[tr.along].along = -1
	}
	for _, x := range tr.cross {
		ed := &L.edges[L.cross[x].e]
		for i, y := range ed.cross {
			if y == x {
				ed.cross = append(ed.cross[:i:i], ed.cross[i+1:]...)
				break
			}
		}
	}
	for _, t := range tr.tris {
		cs := L.chords[t][:0]
		for _, ch := range L.chords[t] {
			if ch.track != id {
				cs = append(cs, ch)
			}
		}
		L.chords[t] = cs
	}
	tp.unindex(L, id)
}

// place puts crossing x where its neighbours on the edge leave room,
// nearest where it lies now (the middle of the room for a new one).
func (tp *topo) place(L *topoLayer, x int32) {
	lo, hi := tp.room(L, x)
	c := &L.cross[x]
	if c.pos == 0 {
		c.pos = (lo + hi) / 2
	}
	c.pos = math.Max(lo, math.Min(hi, c.pos))
}

// room is where crossing x may lie on its edge with its neighbours where
// they are: apart by their clearance across the tracks' direction, so
// more along an edge they cross aslant.
func (tp *topo) room(L *topoLayer, x int32) (lo, hi float64) {
	c := &L.cross[x]
	ed := &L.edges[c.e]
	cls := L.tracks[c.track].cls
	w, gw := tp.width(cls)
	lo, hi = tp.ends(L, c.e, cls)
	sin := func(y int32) float64 {
		d := L.d.pts[ed.v].Sub(L.d.pts[ed.u])
		t := tp.dirAt(L, y)
		s := math.Abs(d.X*t.Y-d.Y*t.X) / math.Max(1e-12, d.Len()*t.Len())
		return math.Max(s, 0.3)
	}
	for i, y := range ed.cross {
		if y != x {
			continue
		}
		if i > 0 {
			o := &L.cross[ed.cross[i-1]]
			ow, og := tp.width(L.tracks[o.track].cls)
			s := math.Min(sin(x), sin(ed.cross[i-1]))
			lo = math.Max(lo, o.pos+(ow/2+math.Max(gw, og)+w/2+topoMargin)/s)
		}
		if i+1 < len(ed.cross) {
			o := &L.cross[ed.cross[i+1]]
			ow, og := tp.width(L.tracks[o.track].cls)
			s := math.Min(sin(x), sin(ed.cross[i+1]))
			hi = math.Min(hi, o.pos-(ow/2+math.Max(gw, og)+w/2+topoMargin)/s)
		}
	}
	return lo, hi
}

// dirAt is the direction of crossing x's track there: from the place
// before to the place after.
func (tp *topo) dirAt(L *topoLayer, x int32) geom.Pt {
	tr := L.tracks[L.cross[x].track]
	for i, y := range tr.cross {
		if y != x {
			continue
		}
		prev := L.d.pts[tr.va]
		if i > 0 {
			prev = L.crossPt(tr.cross[i-1])
		}
		next := L.d.pts[tr.vb]
		if i+1 < len(tr.cross) {
			next = L.crossPt(tr.cross[i+1])
		}
		return next.Sub(prev)
	}
	return geom.Pt{X: 1}
}

func (L *topoLayer) crossPt(x int32) geom.Pt {
	c := &L.cross[x]
	ed := &L.edges[c.e]
	return lerp(L.d.pts[ed.u], L.d.pts[ed.v], c.pos/ed.length)
}

// relax pulls the tracks tight: each crossing slides along its edge to
// where its track is shortest, within the room its neighbours leave.
func (tp *topo) relax(L *topoLayer, ids []int32, rounds int) {
	for range rounds {
		moved := 0.0
		for _, id := range ids {
			tr := L.tracks[id]
			if !tr.alive {
				continue
			}
			for i, x := range tr.cross {
				prev := L.d.pts[tr.va]
				if i > 0 {
					prev = L.crossPt(tr.cross[i-1])
				}
				next := L.d.pts[tr.vb]
				if i+1 < len(tr.cross) {
					next = L.crossPt(tr.cross[i+1])
				}
				c := &L.cross[x]
				ed := &L.edges[c.e]
				want := best(L.d.pts[ed.u], L.d.pts[ed.v], prev, next) * ed.length
				lo, hi := tp.room(L, x)
				if lo > hi {
					want = (lo + hi) / 2
				} else {
					want = math.Max(lo, math.Min(hi, want))
				}
				moved = math.Max(moved, math.Abs(want-c.pos))
				c.pos = want
			}
		}
		if moved < 1e-4 {
			break
		}
	}
}

// shape draws a track: from its terminal's origin to the point it leaves
// by, through its crossings, wrapping round the corners it turns at, to
// the other terminal.
func (tp *topo) shape(L *topoLayer, id int32) []geom.Pt {
	r := tp.r
	tr := L.tracks[id]
	w, _ := tp.width(tr.cls)
	// Where it leaves its pad and reaches the other: the points on the
	// pads' outlines, moved in by half the track's width so that its end
	// stays on the copper.
	inward := func(v int32, at geom.Pt) geom.Pt {
		p := L.d.pts[v]
		d := at.Sub(p)
		if l := d.Len(); l > w/2+0.01 {
			return p.Add(d.Scale((w/2 + 0.01) / l))
		}
		return at
	}
	pts := []geom.Pt{tr.ta.at}
	pts = appendPt(pts, inward(tr.va, tr.ta.at))
	for i, x := range tr.cross {
		p := L.crossPt(x)
		if i > 0 {
			// The corner the chord from the last crossing turns round:
			// the point both edges share.
			e1, e2 := &L.edges[L.cross[tr.cross[i-1]].e], &L.edges[L.cross[x].e]
			var corner int32 = -1
			for _, u := range [2]int32{e1.u, e1.v} {
				if u == e2.u || u == e2.v {
					corner = u
				}
			}
			if corner >= 0 {
				cp := L.d.pts[corner]
				q := pts[len(pts)-1]
				o := &r.topoObs[L.vobs[corner]]
				// Outside the tracks nearer the corner on the edge: a
				// bundle wraps round it in rings.
				rad := r.topoGap(tr.cls, o) + w/2 + topoMargin
				ed := &L.edges[L.cross[x].e]
				idx := 0
				for k, y := range ed.cross {
					if y == x {
						idx = k
					}
				}
				var inner []int32
				if ed.u == corner {
					inner = ed.cross[:idx]
				} else {
					inner = ed.cross[idx+1:]
				}
				_, gw := tp.width(tr.cls)
				for _, y := range inner {
					ow, og := tp.width(L.tracks[L.cross[y].track].cls)
					rad += ow + math.Max(gw, og) + 2e-3
				}
				pts = append(pts, arc(cp, q, p, rad)...)
			}
		}
		pts = appendPt(pts, p)
	}
	pts = appendPt(pts, inward(tr.vb, tr.tb.at))
	pts = appendPt(pts, tr.tb.at)
	return pts
}

// arc is the points round centre c from the way from p to the way to q
// at radius rad, when the straight line p-q comes nearer c than rad.
func arc(c, p, q geom.Pt, rad float64) []geom.Pt {
	if segPointDist(p, q, c) >= rad || p.Dist(c) < rad || q.Dist(c) < rad {
		return nil
	}
	ap := math.Atan2(p.Y-c.Y, p.X-c.X)
	aq := math.Atan2(q.Y-c.Y, q.X-c.X)
	// Turning the short way from p's side to q's.
	d := aq - ap
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d < -math.Pi {
		d += 2 * math.Pi
	}
	sg := 1.0
	if d < 0 {
		sg = -1
	}
	// Tangent points: from p and q to the circle.
	tp := ap + sg*math.Acos(math.Min(1, rad/p.Dist(c)))
	tq := aq - sg*math.Acos(math.Min(1, rad/q.Dist(c)))
	span := (tq - tp) * sg
	for span < 0 {
		span += 2 * math.Pi
	}
	for span > 2*math.Pi {
		span -= 2 * math.Pi
	}
	if span > math.Pi*1.5 {
		return nil
	}
	const stepA = math.Pi / 12
	n := int(math.Ceil(span / stepA))
	if n < 1 {
		n = 1
	}
	R := rad / math.Cos(span/float64(n)/2)
	var out []geom.Pt
	for k := 0; k <= n; k++ {
		a := tp + sg*span*float64(k)/float64(n)
		rr := R
		if k == 0 || k == n {
			rr = rad
		}
		out = append(out, geom.Pt{X: c.X + rr*math.Cos(a), Y: c.Y + rr*math.Sin(a)})
	}
	return out
}

// index files a track's shape by area, unindex takes it out.
func (tp *topo) index(L *topoLayer, id int32) {
	tr := L.tracks[id]
	tr.box = geom.EmptyRect()
	for _, p := range tr.pts {
		tr.box = tr.box.Extend(p)
	}
	bucketsOf(tr.box, func(k [2]int) { L.buckets[k] = append(L.buckets[k], id) })
}

func (tp *topo) unindex(L *topoLayer, id int32) {
	tr := L.tracks[id]
	if tr.box.Empty() {
		return
	}
	bucketsOf(tr.box, func(k [2]int) {
		b := L.buckets[k]
		for i, x := range b {
			if x == id {
				L.buckets[k] = append(b[:i:i], b[i+1:]...)
				break
			}
		}
	})
	tr.box = geom.EmptyRect()
}

// legal tells whether a track's shape keeps its clearance: from the fixed
// copper, the edge and the restrict areas exactly, and from the pass's
// other tracks.
func (tp *topo) legal(L *topoLayer, id int32, pts []geom.Pt) bool {
	return tp.legalIn(L, id, pts, false)
}

// legalShape checks a whole shape: its first and last pieces run on its
// terminals' own copper, where other signals' pads don't count (as for
// the grid search's stubs; Eagle's tracks enter a pad however close
// another is).
func (tp *topo) legalShape(L *topoLayer, id int32, pts []geom.Pt) bool {
	for i := 1; i < len(pts); i++ {
		if !tp.legalIn(L, id, pts[i-1:i+1], i == 1 || i == len(pts)-1) {
			return false
		}
	}
	return true
}

// legalIn is legal; with inPad the fixed copper doesn't count.
func (tp *topo) legalIn(L *topoLayer, id int32, pts []geom.Pt, inPad bool) bool {
	r := tp.r
	tr := L.tracks[id]
	saved := r.topIx
	r.topIx = nil
	defer func() { r.topIx = saved }()
	w, gw := tp.width(tr.cls)
	box := geom.EmptyRect()
	for _, p := range pts {
		box = box.Extend(p)
	}
	box = box.Inflate(r.topReach + 0.1)
	var others []int32
	seen := map[int32]bool{}
	bucketsOf(box, func(k [2]int) {
		for _, o := range L.buckets[k] {
			if !seen[o] && o != id && L.tracks[o].alive && L.tracks[o].sig != tr.sig {
				seen[o] = true
				others = append(others, o)
			}
		}
	})
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		if !inPad && !r.topClear(tr.sig, L.li, a, b) {
			tp.failA, tp.failB, tp.failWhy = a, b, "fixed"
			if z := r.topWhy; z != nil {
				tp.failWhy = fmt.Sprintf("fixed owner %d cap %v box %.3f %.3f %.3f %.3f", z.owner, z.isCap, z.bounds.Min.X, z.bounds.Min.Y, z.bounds.Max.X, z.bounds.Max.Y)
			}
			return false
		}
		sb := geom.EmptyRect().Extend(a).Extend(b)
		for _, o := range others {
			ot := L.tracks[o]
			ow, og := tp.width(ot.cls)
			need := w/2 + ow/2 + math.Max(gw, og)
			if !sb.Inflate(need).Overlaps(ot.box) {
				continue
			}
			for j := 1; j < len(ot.pts); j++ {
				if segDist(a, b, ot.pts[j-1], ot.pts[j]) < need+1e-3 {
					tp.failA, tp.failB, tp.failWhy = a, b, "track "+ot.sig.src.Name
					return false
				}
			}
		}
	}
	return true
}

// tighten takes out the points of a shape it can do without, keeping it
// legal (as tauten).
func (tp *topo) tighten(L *topoLayer, id int32, pts []geom.Pt) []geom.Pt {
	out := []geom.Pt{pts[0]}
	for i := 0; i < len(pts)-1; {
		j := i + 1
		for j+1 < len(pts) && tp.segLegal(L, id, pts[i], pts[j+1]) {
			j++
		}
		out = append(out, pts[j])
		i = j
	}
	return out
}

func (tp *topo) segLegal(L *topoLayer, id int32, a, b geom.Pt) bool {
	return tp.legal(L, id, []geom.Pt{a, b})
}

// repair moves a shape off what it comes too near: a point too near is
// pushed out; a segment too near between good points is halved and its
// middle pushed out, until the shape keeps its clearance (true) or its
// pieces get too short. The bends round pads come out as Eagle's do, in
// short segments.
func (tp *topo) repair(L *topoLayer, id int32, pts []geom.Pt) ([]geom.Pt, bool) {
	tr := L.tracks[id]
	pts = append([]geom.Pt(nil), pts...)
	// Points 1 and n-2 lie on the terminals' copper and stay there.
	inTerm := func(t *term, q geom.Pt) bool {
		for _, o := range L.termObs[t] {
			if obsDist(&tp.r.topoObs[o], q) == 0 {
				return true
			}
		}
		return false
	}
	within := func(k int) func(geom.Pt) bool {
		switch k {
		case 1:
			return func(q geom.Pt) bool { return inTerm(tr.ta, q) }
		case len(pts) - 2:
			return func(q geom.Pt) bool { return inTerm(tr.tb, q) }
		}
		return func(geom.Pt) bool { return true }
	}
	segOK := func(i int) bool { return tp.legalIn(L, id, pts[i-1:i+1], i == 1 || i == len(pts)-1) }
	ptOK := func(k int, q geom.Pt) bool {
		return tp.legalIn(L, id, []geom.Pt{q, q}, k <= 1 || k >= len(pts)-2) && within(k)(q)
	}
	for range 400 {
		bad := -1
		for i := 1; i < len(pts); i++ {
			if !segOK(i) {
				bad = i
				break
			}
		}
		if bad < 0 {
			return pts, true
		}
		a, b := pts[bad-1], pts[bad]
		movable := func(k int) bool { return k >= 1 && k <= len(pts)-2 }
		switch {
		case movable(bad-1) && !ptOK(bad-1, a):
			q, ok := tp.nearestFree(L, id, a, func(q geom.Pt) bool { return ptOK(bad-1, q) })
			if !ok {
				return pts, false
			}
			pts[bad-1] = q
		case movable(bad) && !ptOK(bad, b):
			q, ok := tp.nearestFree(L, id, b, func(q geom.Pt) bool { return ptOK(bad, q) })
			if !ok {
				return pts, false
			}
			pts[bad] = q
		case bad == 2 && tp.reLeave(L, id, pts, 1, 2, tr.ta, inTerm):
		case bad == len(pts)-2 && tp.reLeave(L, id, pts, len(pts)-2, len(pts)-3, tr.tb, inTerm):
		default:
			if a.Dist(b) < 0.02 {
				return pts, false
			}
			m := tp.pushOut(L, id, lerp(a, b, 0.5))
			if !ptOK(bad, m) {
				q, ok := tp.nearestFree(L, id, m, func(q geom.Pt) bool { return ptOK(bad, q) })
				if !ok {
					return pts, false
				}
				m = q
			}
			pts = append(pts[:bad], append([]geom.Pt{m}, pts[bad:]...)...)
		}
	}
	return pts, false
}

// nearestFree is the nearest point to p that ok accepts, on rings round
// it up to 0.4 mm out.
func (tp *topo) nearestFree(L *topoLayer, id int32, p geom.Pt, ok func(geom.Pt) bool) (geom.Pt, bool) {
	if ok(p) {
		return p, true
	}
	for rad := 0.005; rad <= 0.4; rad *= 1.3 {
		for k := 0; k < 24; k++ {
			a := 2 * math.Pi * float64(k) / 24
			q := geom.Pt{X: p.X + rad*math.Cos(a), Y: p.Y + rad*math.Sin(a)}
			if ok(q) {
				return q, true
			}
		}
	}
	return p, false
}

// reLeave moves the point where a shape leaves its terminal (pts[k], on
// t's copper) so that the piece to pts[j] keeps its clearance: the
// point of the copper, on a fine grid, nearest the way.
func (tp *topo) reLeave(L *topoLayer, id int32, pts []geom.Pt, k, j int, t *term, inTerm func(*term, geom.Pt) bool) bool {
	box := geom.EmptyRect()
	for _, o := range L.termObs[t] {
		box = box.Union(L.obsBox[o])
	}
	if box.Empty() {
		return false
	}
	const step = 0.04
	best, bestD := geom.Pt{}, math.Inf(1)
	for x := box.Min.X; x <= box.Max.X; x += step {
		for y := box.Min.Y; y <= box.Max.Y; y += step {
			q := geom.Pt{X: x, Y: y}
			if !inTerm(t, q) {
				continue
			}
			d := q.Dist(pts[j]) + 0.2*q.Dist(t.at)
			if d >= bestD {
				continue
			}
			if tp.legalIn(L, id, []geom.Pt{q, pts[j]}, false) && tp.legalIn(L, id, []geom.Pt{t.at, q}, true) {
				best, bestD = q, d
			}
		}
	}
	if math.IsInf(bestD, 1) {
		return false
	}
	pts[k] = best
	return true
}

// pushOut moves p out of the nearest zone it is in (another signal's
// copper, the edge, a restrict area, another track of the pass), or a
// little away from the nearest when it is in none.
func (tp *topo) pushOut(L *topoLayer, id int32, p geom.Pt) geom.Pt {
	tr := L.tracks[id]
	c := tr.sig.class
	const out = 3e-3
	nearQ, nearD := geom.Pt{}, math.Inf(1)
	box := geom.EmptyRect().Extend(p).Inflate(1)
	if L.li < len(c.exact) {
		ix := c.exact[L.li]
		seen := map[int]bool{}
		var res *geom.Pt
		bucketsOf(box, func(k [2]int) {
			for _, n := range ix.buckets[k] {
				if seen[n] || res != nil {
					continue
				}
				seen[n] = true
				e := &ix.shapes[n]
				if e.owner == tr.sig.id || !e.bounds.Overlaps(box) {
					continue
				}
				if e.isCap {
					q := closestOn(p, e.capA, e.capB)
					d := p.Dist(q)
					if d < e.capR+out {
						dir := p.Sub(q)
						if dir.Len() < 1e-9 {
							dir = geom.Pt{X: 1}
						}
						x := q.Add(dir.Scale((e.capR + 2*out) / dir.Len()))
						res = &x
						return
					}
					if d-e.capR < nearD {
						nearD, nearQ = d-e.capR, q
					}
					continue
				}
				in := evenOdd(e.shape, p)
				bq, bd := geom.Pt{}, math.Inf(1)
				for _, ct := range e.shape {
					for i := range ct {
						q := closestOn(p, ct[i], ct[(i+1)%len(ct)])
						if d := p.Dist(q); d < bd {
							bq, bd = q, d
						}
					}
				}
				if in {
					dir := bq.Sub(p)
					if dir.Len() < 1e-9 {
						dir = geom.Pt{X: 1}
					}
					x := bq.Add(dir.Scale(2 * out / dir.Len()))
					res = &x
					return
				}
				if bd < nearD {
					nearD, nearQ = bd, bq
				}
			}
		})
		if res != nil {
			return *res
		}
	}
	w, gw := tp.width(tr.cls)
	seen := map[int32]bool{}
	var res *geom.Pt
	bucketsOf(box, func(k [2]int) {
		for _, o := range L.buckets[k] {
			if seen[o] || o == id || res != nil {
				continue
			}
			seen[o] = true
			ot := L.tracks[o]
			if !ot.alive || ot.sig == tr.sig {
				continue
			}
			ow, og := tp.width(ot.cls)
			need := w/2 + ow/2 + math.Max(gw, og) + 1e-3
			for j := 1; j < len(ot.pts); j++ {
				q := closestOn(p, ot.pts[j-1], ot.pts[j])
				d := p.Dist(q)
				if d < need {
					dir := p.Sub(q)
					if dir.Len() < 1e-9 {
						dir = geom.Pt{X: 1}
					}
					x := q.Add(dir.Scale((need + 2*out) / dir.Len()))
					res = &x
					return
				}
				if d-need < nearD {
					nearD, nearQ = d-need, q
				}
			}
		}
	})
	if res != nil {
		return *res
	}
	if math.IsInf(nearD, 1) {
		return p
	}
	dir := p.Sub(nearQ)
	if dir.Len() < 1e-9 {
		return p
	}
	return p.Add(dir.Scale(0.03 / dir.Len()))
}
