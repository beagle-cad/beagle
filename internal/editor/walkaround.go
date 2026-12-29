package editor

import (
	"container/heap"
	"math"
	"sort"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// ROUTE's Walkaround Obstacles (Eagle's default; tools/parity
// brd-route-walk-*): a straight piece of a route that would cross another
// signal's copper goes around it instead. Each obstacle is grown by the
// clearance and half the track width into a convex hull with sides at
// multiples of 45 degrees (a regular octagon around a via, a long one
// around a track); the route takes the shortest path of horizontal,
// vertical and diagonal segments around the hulls, hugging them (where it
// meets a hull it runs along a side), on the left of its direction when
// both ways are as long. Close obstacles get one detour (two vias in a
// row: one flat run over both), and a long track is walked round to its
// end.

// walkHull is an obstacle's hull: a convex polygon, counterclockwise.
type walkHull []geom.Pt

// octagonPts are the corners of the regular octagon with sides at
// multiples of 45 degrees around a circle of radius r at c: sides r from
// c, corners r * 0.41422 aside. Eagle takes tan(22.5 degrees) as 0.41422
// and rounds to its units (1/320000 mm): a via's 0.6068 mm gives corners
// 0.25135 mm aside, not 0.251345 (tools/parity brd-route-walk-via). Around
// pads it takes tan(22.5 degrees) itself (k: tools/parity
// synth-brd-route-walk-hug, 0.4313625 mm aside for 1.0414 mm, not 0.43136875).
func octagonPts(c geom.Pt, r, k float64) []geom.Pt {
	const unit = 1.0 / 320000
	c = geom.Pt{X: math.Round(c.X/unit) * unit, Y: math.Round(c.Y/unit) * unit}
	r = math.Round(r/unit) * unit
	t := math.Round(r*k/unit) * unit
	return []geom.Pt{
		{X: c.X + r, Y: c.Y + t}, {X: c.X + t, Y: c.Y + r}, {X: c.X - t, Y: c.Y + r}, {X: c.X - r, Y: c.Y + t},
		{X: c.X - r, Y: c.Y - t}, {X: c.X - t, Y: c.Y - r}, {X: c.X + t, Y: c.Y - r}, {X: c.X + r, Y: c.Y - t},
	}
}

// convexHull is the counterclockwise hull of points (Andrew's monotone
// chain), without collinear points.
func convexHull(pts []geom.Pt) walkHull {
	p := append([]geom.Pt{}, pts...)
	sort.Slice(p, func(i, j int) bool {
		if p[i].X != p[j].X {
			return p[i].X < p[j].X
		}
		return p[i].Y < p[j].Y
	})
	if len(p) < 3 {
		return walkHull(p)
	}
	cross := func(o, a, b geom.Pt) float64 { return a.Sub(o).Cross(b.Sub(o)) }
	var h []geom.Pt
	for _, q := range p {
		for len(h) >= 2 && cross(h[len(h)-2], h[len(h)-1], q) <= 1e-12 {
			h = h[:len(h)-1]
		}
		h = append(h, q)
	}
	lo := len(h) + 1
	for i := len(p) - 2; i >= 0; i-- {
		q := p[i]
		for len(h) >= lo && cross(h[len(h)-2], h[len(h)-1], q) <= 1e-12 {
			h = h[:len(h)-1]
		}
		h = append(h, q)
	}
	return walkHull(h[:len(h)-1])
}

// hullAround is the octilinear hull of disks of radius r around points.
func hullAround(pts []geom.Pt, r float64) walkHull { return hullAroundK(pts, r, 0.41422) }

// hullAroundK is hullAround with the octagons' corner factor k.
func hullAroundK(pts []geom.Pt, r, k float64) walkHull {
	var all []geom.Pt
	for _, p := range pts {
		all = append(all, octagonPts(p, r, k)...)
	}
	return convexHull(all)
}

// contains reports whether p is strictly inside the hull.
func (h walkHull) contains(p geom.Pt) bool {
	for i := range h {
		a, b := h[i], h[(i+1)%len(h)]
		if b.Sub(a).Cross(p.Sub(a)) <= 1e-7 {
			return false
		}
	}
	return len(h) >= 3
}

// crosses reports whether segment pq enters the hull's interior.
func (h walkHull) crosses(p, q geom.Pt) bool {
	if len(h) < 3 {
		return false
	}
	t0, t1 := 0.0, 1.0
	d := q.Sub(p)
	const eps = 1e-7
	for i := range h {
		a, b := h[i], h[(i+1)%len(h)]
		e := b.Sub(a)
		l := e.Len()
		// Inside: e x (x - a) > eps*l.
		num := e.Cross(p.Sub(a)) - eps*l
		den := e.Cross(d)
		if math.Abs(den) < 1e-15 {
			if num <= 0 {
				return false
			}
			continue
		}
		t := -num / den
		if den > 0 {
			t0 = math.Max(t0, t)
		} else {
			t1 = math.Min(t1, t)
		}
		if t0 >= t1-1e-9 {
			return false
		}
	}
	return t1-t0 > 1e-9
}

// edgeOverlap is how long segment pq runs along a side of the hull.
func (h walkHull) edgeOverlap(p, q geom.Pt) float64 {
	d := q.Sub(p)
	l := d.Len()
	if l == 0 {
		return 0
	}
	u := d.Scale(1 / l)
	best := 0.0
	for i := range h {
		a, b := h[i], h[(i+1)%len(h)]
		if math.Abs(u.Cross(a.Sub(p))) > 1e-6 || math.Abs(u.Cross(b.Sub(p))) > 1e-6 {
			continue
		}
		s0, s1 := a.Sub(p).Dot(u), b.Sub(p).Dot(u)
		if s0 > s1 {
			s0, s1 = s1, s0
		}
		if o := math.Min(s1, l) - math.Max(s0, 0); o > best {
			best = o
		}
	}
	return best
}

// walkCache keeps the obstacles of the last walkaround while the drawing
// is unchanged (the live preview asks for them at every mouse move).
type walkCache struct {
	rev   int
	sig   *eagle.Signal
	layer int
	width float64
	hulls []walkHull
}

func (e *Editor) cachedObstacles(sig *eagle.Signal, layer int, width float64) []walkHull {
	c := &e.walkCache
	if c.hulls == nil || c.rev != e.rev || c.sig != sig || c.layer != layer || c.width != width {
		*c = walkCache{e.rev, sig, layer, width, e.walkObstacles(sig, layer, width)}
		if c.hulls == nil {
			c.hulls = []walkHull{}
		}
	}
	return c.hulls
}

// walkObstacles are the hulls of the copper of other signals on a layer
// a track of the given width must keep clear of.
func (e *Editor) walkObstacles(sig *eagle.Signal, layer int, width float64) []walkHull {
	b := e.File.Drawing.Board
	if b == nil {
		return nil
	}
	rl := e.boardRules()
	// The design rule's clearance or the net classes' between the route's
	// signal and the obstacle's, the larger (copper of no signal counts
	// as class 0; tools/parity synth-brd-route-walk-hug: class 0 keeps 0.254 mm
	// from class 0 where the rules say 8 mil).
	mine := 0
	if sig != nil {
		mine = sig.Class
	}
	clrOf := func(key string, other *eagle.Signal) float64 {
		oc := 0
		if other != nil {
			oc = other.Class
		}
		return math.Max(rl.Get(key).MM(), rules.ClassClearance(b, mine, oc)) + width/2
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	side := scene.InnerSide
	switch layer {
	case 1:
		side = scene.TopSide
	case 16:
		side = scene.BottomSide
	}
	var out []walkHull
	for _, it := range sc.Items {
		if it.Kind == scene.Drill || it.Owner == any(sig) {
			continue
		}
		// Pads (17) and vias (18) are on every copper layer: their item for
		// the layer's side.
		if it.Layer == 17 || it.Layer == 18 {
			if it.Side != side {
				continue
			}
		} else if it.Layer != layer {
			continue
		}
		if el, ok := it.Owner.(*eagle.Element); ok {
			// The route's own pads are no obstacles.
			name := ""
			switch o := it.Ref.(type) {
			case *eagle.Pad:
				name = o.Name
			case *eagle.Smd:
				name = o.Name
			}
			if sig != nil && e.signalOfContact(el.Name, name) == sig {
				continue
			}
		}
		switch o := it.Ref.(type) {
		case *eagle.Wire:
			if _, isSig := it.Owner.(*eagle.Signal); !isSig || o.Layer != layer {
				continue
			}
			if e.walkNoWires {
				continue
			}
			r := o.Width.MM()/2 + clrOf("mdWireWire", it.Owner.(*eagle.Signal))
			pts := []geom.Pt{pt(o.X1, o.Y1), pt(o.X2, o.Y2)}
			if o.Curve != 0 {
				pts = geom.ArcFromChord(pts[0], pts[1], o.Curve).Points()
			}
			out = append(out, hullAround(pts, r))
		case *eagle.Via:
			if it.Prim == nil {
				continue
			}
			c := it.Prim.Xf.Apply(geom.Pt{})
			other, _ := it.Owner.(*eagle.Signal)
			out = append(out, hullAround([]geom.Pt{c}, it.Prim.W/2+clrOf("mdWireVia", other)))
		case *eagle.Pad, *eagle.Smd:
			if it.Prim == nil {
				continue
			}
			var other *eagle.Signal
			if el, ok := it.Owner.(*eagle.Element); ok {
				other = e.signalOfContact(el.Name, contactName(it.Ref))
			}
			if h := primHull(it.Prim, clrOf("mdWirePad", other)); h != nil {
				out = append(out, h)
			}
		}
	}
	return out
}

// primHull is the octilinear hull of a pad's or SMD's primitive grown by r.
func primHull(p *scene.Prim, r float64) walkHull {
	var pts []geom.Pt
	extra := 0.0
	switch p.Kind {
	case "disc":
		pts, extra = []geom.Pt{{}}, p.W/2
	case "long":
		half := (p.W - p.H) / 2
		pts, extra = []geom.Pt{{X: -half}, {X: half}}, p.H/2
	case "offset":
		pts, extra = []geom.Pt{{}, {X: p.W - p.H}}, p.H/2
	case "rect", "octagon", "roundrect":
		w, h := p.W/2, p.H/2
		pts = []geom.Pt{{X: -w, Y: -h}, {X: w, Y: -h}, {X: w, Y: h}, {X: -w, Y: h}}
	default:
		return nil
	}
	for i := range pts {
		pts[i] = p.Xf.Apply(pts[i])
	}
	return hullAroundK(pts, r+extra, math.Tan(math.Pi/8))
}

// octiLegs are the ways to join p and q with horizontal, vertical and
// diagonal segments: one segment, or two (straight first or diagonal
// first), as polylines from p to q.
func octiLegs(p, q geom.Pt) [][]geom.Pt {
	d := q.Sub(p)
	ax, ay := math.Abs(d.X), math.Abs(d.Y)
	if ax < 1e-9 || ay < 1e-9 || math.Abs(ax-ay) < 1e-9 {
		return [][]geom.Pt{{p, q}}
	}
	sx, sy := sign(d.X), sign(d.Y)
	m := math.Min(ax, ay)
	diag := geom.Pt{X: sx * m, Y: sy * m}
	straight := d.Sub(diag)
	return [][]geom.Pt{
		{p, p.Add(straight), q}, // straight, then diagonal
		{p, p.Add(diag), q},     // diagonal, then straight
	}
}

func octiLen(pts []geom.Pt) float64 {
	n := 0.0
	for i := 0; i+1 < len(pts); i++ {
		n += pts[i].Dist(pts[i+1])
	}
	return n
}

// walkPath is the route from a to b around the hulls (nil if the straight
// line is clear or no way around is found). It searches among the hulls
// near the line first and takes in the others its way crosses, so that a
// board's many obstacles stay out of the search.
func walkPath(a, b geom.Pt, hulls []walkHull) []geom.Pt { return walkPathOpt(a, b, hulls, false) }

// walkPathOpt is walkPath; with fewest, of the ways as long the one of
// fewest segments (the quick router's, which bends at its ends rather than
// hugging an obstacle: tools/parity research-qroute-*).
func walkPathOpt(a, b geom.Pt, hulls []walkHull, fewest bool) []geom.Pt {
	var usable []walkHull
	for _, h := range hulls {
		if !h.contains(a) && !h.contains(b) {
			usable = append(usable, h)
		}
	}
	box := geom.Rect{Min: geom.Pt{X: math.Min(a.X, b.X), Y: math.Min(a.Y, b.Y)},
		Max: geom.Pt{X: math.Max(a.X, b.X), Y: math.Max(a.Y, b.Y)}}
	in := map[int]bool{}
	var set []walkHull
	add := func(i int) {
		if !in[i] {
			in[i] = true
			set = append(set, usable[i])
		}
	}
	for i, h := range usable {
		if hullBox(h).Overlaps(box) {
			add(i)
		}
	}
	for round := 0; round < 8; round++ {
		if len(set) > maxWalkHulls {
			return nil // too crowded: the piece goes straight
		}
		path := walkSearch(a, b, set, fewest)
		if path == nil {
			return nil
		}
		grew := false
		for i, h := range usable {
			if in[i] {
				continue
			}
			for k := 0; k+1 < len(path); k++ {
				if h.crosses(path[k], path[k+1]) {
					add(i)
					grew = true
					break
				}
			}
		}
		if !grew {
			return path
		}
	}
	return nil
}

// maxWalkHulls caps the obstacles one search takes in (a crowded board
// would make it slow; the piece then goes straight, as Ignore Obstacles).
const maxWalkHulls = 40

func hullBox(h walkHull) geom.Rect {
	r := geom.EmptyRect()
	for _, p := range h {
		r = r.Union(geom.Rect{Min: p, Max: p})
	}
	return r
}

// walkSearch is walkPath's search among the given hulls.
func walkSearch(a, b geom.Pt, active []walkHull, fewest bool) []geom.Pt {
	boxes := make([]geom.Rect, len(active))
	for i, h := range active {
		boxes[i] = hullBox(h)
	}
	free := func(pts []geom.Pt) bool {
		for i := 0; i+1 < len(pts); i++ {
			p, q := pts[i], pts[i+1]
			sb := geom.Rect{Min: geom.Pt{X: math.Min(p.X, q.X), Y: math.Min(p.Y, q.Y)},
				Max: geom.Pt{X: math.Max(p.X, q.X), Y: math.Max(p.Y, q.Y)}}
			for k, h := range active {
				if boxes[k].Overlaps(sb) && h.crosses(p, q) {
					return false
				}
			}
		}
		return true
	}
	if free([]geom.Pt{a, b}) {
		return nil
	}
	nodes := []geom.Pt{a, b}
	for _, h := range active {
		nodes = append(nodes, h...)
	}
	dir := b.Sub(a)
	// leg is the best way between two nodes: free, the one running
	// longest along hull sides (hugging), and its cost (the length, a
	// little more on the right of the route's direction, so that equal
	// ways go left).
	type leg struct {
		pts  []geom.Pt
		cost float64
	}
	best := func(i, j int) (leg, bool) {
		var out leg
		found := false
		hug := -1.0
		for _, pts := range octiLegs(nodes[i], nodes[j]) {
			if !free(pts) {
				continue
			}
			h := 0.0
			for k := 0; k+1 < len(pts); k++ {
				for _, hl := range active {
					h += hl.edgeOverlap(pts[k], pts[k+1])
				}
			}
			if !found || h > hug+1e-9 {
				// Hugging counts over the whole path too: of two ways as
				// long, the one along hull sides (a long track: down its
				// side, then across).
				l := octiLen(pts) - 1e-5*h
				right := 0.0
				for k := 0; k+1 < len(pts); k++ {
					mid := pts[k].Add(pts[k+1]).Scale(0.5)
					if dir.Cross(mid.Sub(a)) < -1e-9 {
						right += pts[k].Dist(pts[k+1])
					}
				}
				out, found, hug = leg{pts, l + 1e-6*right}, true, h
			}
		}
		return out, found
	}
	// Dijkstra from node 0 (a) to node 1 (b).
	n := len(nodes)
	dist := make([]float64, n)
	prev := make([]int, n)
	via := make([][]geom.Pt, n)
	for i := range dist {
		dist[i], prev[i] = math.Inf(1), -1
	}
	dist[0] = 0
	pq := &walkQueue{{0, 0}}
	done := make([]bool, n)
	for pq.Len() > 0 {
		cur := heap.Pop(pq).(walkItem)
		if done[cur.node] {
			continue
		}
		done[cur.node] = true
		if cur.node == 1 {
			break
		}
		for j := 0; j < n; j++ {
			if done[j] || j == cur.node {
				continue
			}
			lg, ok := best(cur.node, j)
			if !ok {
				continue
			}
			if d := dist[cur.node] + lg.cost; d < dist[j]-1e-12 {
				dist[j], prev[j], via[j] = d, cur.node, lg.pts
				heap.Push(pq, walkItem{j, d})
			}
		}
	}
	if prev[1] < 0 {
		return nil
	}
	var rev [][]geom.Pt
	for k := 1; k != 0; k = prev[k] {
		rev = append(rev, via[k])
	}
	if fewest {
		stops := []geom.Pt{a}
		for i := len(rev) - 1; i >= 0; i-- {
			stops = append(stops, rev[i][len(rev[i])-1])
		}
		if p := fewestLegs(stops, free); p != nil {
			return p
		}
	}
	path := []geom.Pt{a}
	for i := len(rev) - 1; i >= 0; i-- {
		path = append(path, rev[i][1:]...)
	}
	return mergeCollinear(path)
}

// mergeCollinear drops points where the path goes straight on.
func mergeCollinear(pts []geom.Pt) []geom.Pt {
	out := []geom.Pt{pts[0]}
	for i := 1; i < len(pts); i++ {
		if pts[i].Eq(out[len(out)-1], 1e-9) {
			continue
		}
		if len(out) >= 2 {
			p, q := out[len(out)-2], out[len(out)-1]
			if math.Abs(q.Sub(p).Cross(pts[i].Sub(q))) < 1e-9 && q.Sub(p).Dot(pts[i].Sub(q)) > 0 {
				out[len(out)-1] = pts[i]
				continue
			}
		}
		out = append(out, pts[i])
	}
	return out
}

type walkItem struct {
	node int
	dist float64
}

type walkQueue []walkItem

func (q walkQueue) Len() int           { return len(q) }
func (q walkQueue) Less(i, j int) bool { return q[i].dist < q[j].dist }
func (q walkQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *walkQueue) Push(x any)        { *q = append(*q, x.(walkItem)) }
func (q *walkQueue) Pop() any          { old := *q; it := old[len(old)-1]; *q = old[:len(old)-1]; return it }

// walkAround routes each straight piece of a route around other signals'
// copper on the layer (ROUTE's Walkaround Obstacles), for wires of the
// width (mm).
func (e *Editor) walkAround(sig *eagle.Signal, layer int, width float64, pts []geom.Pt, ortho bool) []geom.Pt {
	if len(pts) < 2 {
		return pts
	}
	hulls := e.cachedObstacles(sig, layer, width)
	if len(hulls) == 0 {
		return pts
	}
	if ortho {
		return orthoWalk(pts, hulls)
	}
	out := []geom.Pt{pts[0]}
	for i := 0; i+1 < len(pts); i++ {
		if w := walkPath(pts[i], pts[i+1], hulls); w != nil {
			out = append(out, w[1:]...)
		} else {
			out = append(out, pts[i+1])
		}
	}
	return mergeCollinear(out)
}

// orthoWalk walks a route of right-angle legs (bends 0 and 4) around the
// obstacles as Eagle does (tools/parity brd-route-onwire3, brd-route-
// ortho-*): a leg meeting an obstacle's hull moves to the hull's side
// nearer its line (the leg before it extended to that side, or for the
// first leg a stop at the hull and a step aside) and keeps to that side;
// the last leg, whose end is fixed, comes back to its line right after the
// hull.
func orthoWalk(pts []geom.Pt, hulls []walkHull) []geom.Pt {
	const eps = 1e-6
	boxes := make([]geom.Rect, len(hulls))
	for i, h := range hulls {
		b := geom.EmptyRect()
		for _, p := range h {
			b = b.Extend(p)
		}
		boxes[i] = b
	}
	// The coordinates along and across a leg.
	split := func(p geom.Pt, vertical bool) (along, across float64) {
		if vertical {
			return p.Y, p.X
		}
		return p.X, p.Y
	}
	join := func(along, across float64, vertical bool) geom.Pt {
		if vertical {
			return geom.Pt{X: across, Y: along}
		}
		return geom.Pt{X: along, Y: across}
	}
	out := []geom.Pt{pts[0]}
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		vertical := math.Abs(a.X-b.X) < eps
		last := i+2 == len(pts)
		target, line := split(b, vertical)
		cur := out[len(out)-1]
		legStart := len(out) // no point of this leg yet
		for guard := 0; guard < 32; guard++ {
			along, across := split(cur, vertical)
			dir := math.Copysign(1, target-along)
			// The first box the leg runs into.
			hit, best := -1, math.Inf(1)
			for k, bx := range boxes {
				lo, hi := bx.Min.Y, bx.Max.Y
				amin, amax := bx.Min.X, bx.Max.X
				if !vertical {
					lo, hi, amin, amax = bx.Min.X, bx.Max.X, bx.Min.Y, bx.Max.Y
				}
				if across <= amin+eps || across >= amax-eps || along > lo+eps && along < hi-eps {
					continue
				}
				entry := lo
				if dir < 0 {
					entry = hi
				}
				d := (entry - along) * dir
				if d < -eps || d > math.Abs(target-along)-eps {
					continue
				}
				if d < best {
					hit, best = k, d
				}
			}
			if hit < 0 {
				cur = join(target, across, vertical)
				out = append(out, cur)
				break
			}
			bx := boxes[hit]
			lo, hi, amin, amax := bx.Min.Y, bx.Max.Y, bx.Min.X, bx.Max.X
			if !vertical {
				lo, hi, amin, amax = bx.Min.X, bx.Max.X, bx.Min.Y, bx.Max.Y
			}
			side := amin
			if math.Abs(across-amax) < math.Abs(across-amin) {
				side = amax
			}
			entry, exit := lo, hi
			if dir < 0 {
				entry, exit = hi, lo
			}
			if i > 0 && len(out) == legStart {
				// Extend the leg before: the corner moves to the side.
				out[len(out)-1] = join(along, side, vertical)
			} else {
				out = append(out, join(entry, across, vertical), join(entry, side, vertical))
			}
			cur = out[len(out)-1]
			if last && math.Abs(side-line) > eps {
				// The end is fixed: back to the line past the hulls on it
				// (Eagle passes R1's two pads in one, brd-route-ortho-last).
				for {
					next := math.Inf(1)
					for _, o := range boxes {
						olo, ohi, omin, omax := o.Min.Y, o.Max.Y, o.Min.X, o.Max.X
						if !vertical {
							olo, ohi, omin, omax = o.Min.X, o.Max.X, o.Min.Y, o.Max.Y
						}
						if line <= omin+eps || line >= omax-eps {
							continue
						}
						if dir < 0 {
							olo, ohi = ohi, olo
						}
						if (ohi-exit)*dir > eps && (olo-target)*dir < -eps {
							next = math.Min(next, (ohi-exit)*dir)
						}
					}
					if math.IsInf(next, 1) {
						break
					}
					exit += next * dir
				}
				if (target-exit)*dir > eps {
					out = append(out, join(exit, side, vertical), join(exit, line, vertical))
					cur = out[len(out)-1]
				}
			}
		}
	}
	if last := pts[len(pts)-1]; !out[len(out)-1].Eq(last, eps) {
		out = append(out, last)
	}
	return mergeCollinear(dedupe(out))
}

// contactName is a pad's or SMD's name ("" for anything else).
func contactName(ref any) string {
	switch o := ref.(type) {
	case *eagle.Pad:
		return o.Name
	case *eagle.Smd:
		return o.Name
	}
	return ""
}

// fewestLegs joins the stops with octilinear legs (each free), choosing for
// every leg the way that leaves the fewest segments once collinear ones
// merge; nil if some leg has no free way.
func fewestLegs(stops []geom.Pt, free func([]geom.Pt) bool) []geom.Pt {
	type state struct {
		path []geom.Pt
		n    int
	}
	// best path ending in each direction of its last segment.
	cur := map[geom.Pt]state{{}: {path: []geom.Pt{stops[0]}}}
	dirOf := func(p, q geom.Pt) geom.Pt {
		d := q.Sub(p)
		return geom.Pt{X: math.Round(sign(d.X)), Y: math.Round(sign(d.Y))}
	}
	for i := 0; i+1 < len(stops); i++ {
		next := map[geom.Pt]state{}
		for _, legs := range octiLegs(stops[i], stops[i+1]) {
			if !free(legs) {
				continue
			}
			for d0, st := range cur {
				n := st.n
				d := d0
				for k := 0; k+1 < len(legs); k++ {
					if nd := dirOf(legs[k], legs[k+1]); nd != d {
						n++
						d = nd
					}
				}
				if old, ok := next[d]; !ok || n < old.n {
					p := append(append([]geom.Pt(nil), st.path...), legs[1:]...)
					next[d] = state{p, n}
				}
			}
		}
		if len(next) == 0 {
			return nil
		}
		cur = next
	}
	var best *state
	for _, st := range cur {
		if best == nil || st.n < best.n {
			s := st
			best = &s
		}
	}
	return mergeCollinear(best.path)
}
