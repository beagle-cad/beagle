package autoroute

import (
	"math"
	"strconv"
	"sync/atomic"

	"beagle/internal/geom"
)

// The eight step directions, counterclockwise from east; noDir marks a
// start or the cell just after a via.
var dirX = [8]int{1, 1, 0, -1, -1, -1, 0, 1}
var dirY = [8]int{0, 1, 1, 1, 0, -1, -1, -1}

const noDir = 8

// costs are a pass's cost factors and limits, resolved.
type costs struct {
	via, nonPref, changeDir, orth, diag, extd int32
	padImpact, smdImpact, polygon, hugging    int32
	avoid                                     int32   // cfAvoid: per step on a cell a ripped track left
	base                                      []int32 // per routed layer
	vias                                      bool    // vias allowed
	ripupLevel                                int
	dir                                       [][8]int32 // per routed layer and direction: direction costs
	// off marks routed layers a pass may not use (Eagle's Busses uses
	// only the layers with a vertical preferred direction).
	off []bool
	// corr, when set, is the only room a track may take: cells x0, y0,
	// x1, y1 (Eagle's Busses keeps a track near the line of its pads).
	corr *[4]int
	// line, with corr: the pads' grid line (a column when lineV, else a
	// row); each step off it costs lineCost (Strategy BusLine).
	line     int
	lineV    bool
	lineCost int32
	// lineSide, with corr: 1 or -1, a step off the line on that side
	// (higher or lower index) costs one more (Strategy BusSide).
	lineSide int
}

func (r *router) costsFor(pass string) *costs {
	p := r.params
	n := func(name string) int32 { return int32(p.Int(pass, name)) }
	c := &costs{via: n("cfVia"), nonPref: n("cfNonPref"), changeDir: n("cfChangeDir"), orth: n("cfOrthStep"),
		diag: n("cfDiagStep"), extd: n("cfExtdStep"), padImpact: n("cfPadImpact"), smdImpact: n("cfSmdImpact"),
		polygon: n("cfPolygon"), hugging: n("cfHugging"), avoid: n("cfAvoid"), vias: p.Int(pass, "mnVias") > 0 && len(r.layers) > 1, ripupLevel: p.Int(pass, "mnRipupLevel")}
	if !r.strat.Hug {
		c.hugging = 0
	}
	if r.strat.HugScale > 0 {
		c.hugging = int32(math.Round(float64(c.hugging) * r.strat.HugScale))
	}
	c.via = int32(float64(c.via) * r.strat.ViaScale)
	if r.strat.NonPrefScale > 0 {
		c.nonPref = int32(math.Round(float64(c.nonPref) * r.strat.NonPrefScale))
	}
	for li, l := range r.layers {
		c.base = append(c.base, n("cfBase."+strconv.Itoa(l)))
		var d [8]int32
		for k := 0; k < 8; k++ {
			diag := k%2 == 1
			switch r.pref[li] {
			case '-', '|':
				horiz := k == 0 || k == 4
				switch {
				case diag:
					d[k] = c.extd
					if r.strat.DiagNonPref {
						np := c.nonPref
						if r.strat.DiagNonPrefScale > 0 {
							np = int32(math.Round(float64(np) * r.strat.DiagNonPrefScale))
						}
						d[k] += np
					}
				case horiz != (r.pref[li] == '-'):
					d[k] = c.nonPref
				}
			case '/', '\\':
				along := k == 1 || k == 5
				if r.pref[li] == '\\' {
					along = k == 3 || k == 7
				}
				switch {
				case !diag:
					d[k] = c.extd
				case !along:
					d[k] = c.nonPref
				}
			}
		}
		c.dir = append(c.dir, d)
	}
	if k := r.strat.HugTie; k > 1 {
		// cfHugging as a tie-break: every price k times, hugging 1.
		for _, v := range []*int32{&c.via, &c.nonPref, &c.changeDir, &c.orth, &c.diag, &c.extd, &c.padImpact, &c.smdImpact, &c.polygon, &c.avoid} {
			*v *= k
		}
		for li := range c.base {
			c.base[li] *= k
			for j := range c.dir[li] {
				c.dir[li][j] *= k
			}
		}
		if c.hugging > 0 {
			c.hugging = 1
		}
	}
	return c
}

// step is a point of a route: a cell on a routed layer.
type step struct {
	li, cell int
}

// searchState holds the search arrays, reused between searches.
type searchState struct {
	g      []int32
	parent []int32
	stamp  []uint32
	gen    uint32
	sub    []uint8  // per state, Strategy.StartTie: the path's ends' distance off their pads' centres
	src    []uint32 // per layer cell: start mark
	dst    []uint32 // per layer cell: goal mark
	stride int      // states per layer cell
	open   pq
	// The goal distance map: per block of hBlock x hBlock cells, a lower
	// bound on the cost to the nearest goal, in cell steps.
	hb  []int32
	hbq [][]int32
}

type pqItem struct {
	f     int32
	state int32
}

// pq is a bucket queue (Dial's algorithm): costs are integers and the
// search's estimate never decreases f along a path, so entries are kept
// in buckets by f and taken from the lowest one.
type pq struct {
	buckets [][]pqItem
	base    int32 // f of buckets[0]
	cur     int   // lowest bucket that may hold entries
	n       int
	used    []int // buckets to clear on reset
	// tie, when set (Strategy.LayerTie): of entries as dear, those with a
	// state below it (the top layer's) come first.
	tie int32
	// fifo (Strategy.QueueFIFO): entries as dear in the order pushed.
	fifo bool
	head []int
	// k, when set (Strategy.StartTie): entries as dear in the order of
	// subs[state] (0 .. k-1): how far the path's ends lie off their pads'
	// centres.
	k    int
	subs []uint8
}

func (q *pq) reset() {
	for _, i := range q.used {
		q.buckets[i] = q.buckets[i][:0]
		if i < len(q.head) {
			q.head[i] = 0
		}
	}
	q.used, q.cur, q.n, q.base, q.tie, q.k = q.used[:0], 0, 0, -1, 0, 0
}

func (q *pq) push(it pqItem) {
	if q.base < 0 {
		q.base = it.f
	}
	i := int(it.f - q.base)
	if q.tie > 0 {
		i *= 2
		if it.state >= q.tie {
			i++
		}
	}
	if q.k > 0 {
		i = i*q.k + int(q.subs[it.state])
	}
	i = max(i, q.cur) // (a weighted estimate can dip)
	for i >= len(q.buckets) {
		q.buckets = append(q.buckets, nil)
	}
	if len(q.buckets[i]) == 0 {
		q.used = append(q.used, i)
	}
	q.buckets[i] = append(q.buckets[i], it)
	q.n++
}

func (q *pq) pop() pqItem {
	if q.fifo {
		for len(q.head) < len(q.buckets) {
			q.head = append(q.head, 0)
		}
		for q.head[q.cur] >= len(q.buckets[q.cur]) {
			q.cur++
			for len(q.head) <= q.cur {
				q.head = append(q.head, 0)
			}
		}
		it := q.buckets[q.cur][q.head[q.cur]]
		q.head[q.cur]++
		q.n--
		return it
	}
	for len(q.buckets[q.cur]) == 0 {
		q.cur++
	}
	b := q.buckets[q.cur]
	it := b[len(b)-1]
	q.buckets[q.cur] = b[:len(b)-1]
	q.n--
	return it
}

func (r *router) initSearch() {
	n := len(r.layers) * r.g.cells()
	// A state is a layer cell and the direction it was entered in, or just
	// the layer cell (CellState).
	stride := 9
	if r.strat.CellState {
		stride = 1
		if r.strat.CellAxis {
			stride = 5 // an axis (k mod 4) per cell, and the start
		}
	}
	r.ss = &searchState{g: make([]int32, n*stride), parent: make([]int32, n*stride), stamp: make([]uint32, n*stride),
		src: make([]uint32, n), dst: make([]uint32, n), stride: stride}
}

// query is one search: from the start cells to the goal cells of a
// signal, with a pass's costs; a soft search may cross other signals'
// tracks at a price (the negotiation of ripup and retry).
type query struct {
	s    *signal
	c    *costs
	soft bool
	// The goal cells' bounding box, for the estimate.
	x0, y0, x1, y1 int
	starts, goals  []int // layer*cells + cell
	maxCost        int32 // give up beyond this cost (0: no limit)
	// trackStarts are the start cells on routed tracks (not pads): with
	// Strategy.StartVia a via may be the first step there.
	trackStarts map[int]bool
	// off (Strategy.StartTie): for pad cells among the starts and goals,
	// their distance from the pad's centre in grid steps.
	off map[int]uint8
	// offCost (Strategy.StartCost): their price, the steps from the centre.
	offCost map[int]int32
}

// blocked tells whether a track centerline of the query's signal may not
// pass a cell; soft is set for cells only other routes block.
func (r *router) blocked(q *query, li, cell int) (hard, soft bool) {
	cl := q.s.class
	// li past the routed layers is the grid of diagonal steps' midpoints,
	// which inner doesn't cover.
	inside := func() bool { return r.strat.PadInside && li < len(q.s.inner) && q.s.inner[li][cell] }
	if cl.fixed[li].blocks(cell, q.s.id) {
		if inside() {
			return false, false // within its own pad's copper
		}
		return true, false
	}
	if cl.route[li].blocks(cell, q.s.id) {
		if inside() {
			return false, false
		}
		if q.soft && r.lockedIn(cl.route[li], cell) {
			return true, false
		}
		return !q.soft, q.soft
	}
	return false, false
}

// entersSignal tells whether a step from cell to ncell on layer li enters
// the zone of another signal's track that cell is not in already.
func (r *router) entersSignal(q *query, li, cell, ncell int) bool {
	return q.s.class.route[li].entersOther(cell, ncell, q.s.id)
}

// histMul is the factor on the price of entering a cell's tracks for how
// often the current ripup took their signals up already
// (Strategy.RipHist).
func (r *router) histMul(z *zones, cell int) float64 {
	if r.strat.RipHist == 0 || len(r.ripCount) == 0 {
		return 1
	}
	most := 0
	z.any(cell, func(o int32) bool {
		most = max(most, r.ripCount[o])
		return false
	})
	return 1 + r.strat.RipHist*float64(max(0, most-r.strat.RipHistAfter))
}

// lockedIn tells whether a cell holds a track of a signal the current
// ripup may not rip (Strategy.RipLock).
func (r *router) lockedIn(z *zones, cell int) bool {
	if len(r.locked) == 0 {
		return false
	}
	return z.any(cell, func(o int32) bool { return r.locked[o] })
}

func (r *router) viaBlocked(q *query, cell int) (hard, soft bool) {
	cl := q.s.class
	if cl.vfixed.blocks(cell, q.s.id) {
		return true, false
	}
	if r.ownViaClash(q.s, cell) {
		// Too close to another via's drill. With SoftDrill a forced path
		// may still put a via there when only routed vias are near:
		// ripping their routes frees the place (otherwise whole
		// areas stop taking vias and ripup finds "no path").
		if !q.soft || !r.strat.SoftDrill || r.vdrillFixed[cell] > 0 {
			return true, false
		}
		return false, true
	}
	if cl.vroute.blocks(cell, q.s.id) {
		if q.soft && r.lockedIn(cl.vroute, cell) {
			return true, false
		}
		return !q.soft, q.soft
	}
	return false, false
}

// softCost is the price of a contested cell (or via place, li < 0).
func (r *router) softCost(li, cell int) int32 {
	if li < 0 {
		return r.pres + r.vhist[cell]
	}
	return r.pres + r.hist[li*r.g.cells()+cell]
}

// StatOK and the others count searches and the states they took from the
// queue, for profiling (beaglecon autoroute -profquit prints them).
var StatOK, StatFail, PopsOK, PopsFail atomic.Int64

// search finds the cheapest path from a start cell to a goal cell; the
// path runs from the goal back to the start.
func (r *router) search(q *query) []step {
	pops := 0
	var found bool
	defer func() {
		if debugf != nil && pops > 200000 {
			debugf("search %s: %d pops, found %v, starts %d goals %d box %dx%d maxCost %d\n", q.s.src.Name, pops, found, len(q.starts), len(q.goals), q.x1-q.x0, q.y1-q.y0, q.maxCost)
		}
		if found {
			StatOK.Add(1)
			PopsOK.Add(int64(pops))
		} else {
			StatFail.Add(1)
			PopsFail.Add(int64(pops))
		}
	}()
	ss := r.ss
	ss.gen++
	gen := ss.gen
	n := r.g.cells()
	q.x0, q.y0, q.x1, q.y1 = r.g.nx, r.g.ny, -1, -1
	for _, gc := range q.goals {
		ss.dst[gc] = gen
		x, y := r.g.xy(gc % n)
		q.x0, q.y0, q.x1, q.y1 = min(q.x0, x), min(q.y0, y), max(q.x1, x), max(q.y1, y)
	}
	// The goals' bounding box is a poor estimate for a signal whose routed
	// tracks spread over the board (supplies, busses): inside the box the
	// search would flood. Such searches also get the goal distance map.
	bmap := (q.x1-q.x0)+(q.y1-q.y0) > 4*hBlock
	bnx := (r.g.nx + hBlock - 1) / hBlock
	if bmap {
		r.goalMap(q, bnx)
	}
	nl := len(r.layers)
	h := func(cell int) int32 {
		x, y := r.g.xy(cell)
		dx := max(0, q.x0-x, x-q.x1)
		dy := max(0, q.y0-y, y-q.y1)
		lo, hi := min(dx, dy), max(dx, dy)
		// A diagonal step can always be two orthogonal ones: with
		// cfDiagStep above twice cfOrthStep the estimate would overshoot
		// and the search return dearer paths (cfDiagStep 99: 2.5 to 4
		// times the cost of the path Eagle found).
		c := int32(hi-lo)*q.c.orth + int32(lo)*min(q.c.diag, 2*q.c.orth)
		if bmap {
			c = max(c, ss.hb[(y/hBlock)*bnx+x/hBlock])
		}
		return int32(float64(c) * r.strat.HWeight)
	}
	cs, sd := r.strat.CellState, ss.stride
	axis := cs && r.strat.CellAxis
	slot := func(k int) int {
		if axis {
			if k == noDir {
				return 4
			}
			return k % 4
		}
		if cs {
			return 0
		}
		return k
	}
	ss.open.reset()
	ss.open.fifo = r.strat.QueueFIFO
	tieK := 0
	if r.strat.StartTie {
		tieK = startTieK
		if len(ss.sub) != len(ss.g) {
			ss.sub = make([]uint8, len(ss.g))
		}
		ss.open.k, ss.open.subs = tieK, ss.sub
	}
	offOf := func(lc int) uint8 {
		if q.off == nil {
			return 0
		}
		return min(q.off[lc], uint8(tieK-1))
	}
	if r.strat.LayerTie {
		ss.open.tie = int32(n * sd) // states below: the top layer's
	}
	hmin := int32(math.MaxInt32)
	if r.strat.QueueBase {
		// The queue's first bucket is the lowest estimate of any start. With
		// the first start's estimate there, starts nearer the goals would
		// go into that bucket below their place and be taken in any order
		// (a search from much copper then takes a far worse path).
		for _, sc := range q.starts {
			if hard, _ := r.blocked(q, sc/n, sc%n); !hard {
				hmin = min(hmin, h(sc%n))
			}
		}
		if hmin < math.MaxInt32 {
			ss.open.base = hmin
		}
		hmin = math.MaxInt32
	}
	for _, sc := range q.starts {
		li, cell := sc/n, sc%n
		if hard, _ := r.blocked(q, li, cell); hard {
			continue
		}
		st := int32(sc*sd + slot(noDir))
		ss.stamp[st], ss.g[st], ss.parent[st] = gen, 0, -1
		if tieK > 0 {
			ss.sub[st] = offOf(sc)
		}
		if q.offCost != nil {
			ss.g[st] = q.offCost[sc]
		}
		hc := h(cell)
		hmin = min(hmin, hc)
		ss.open.push(pqItem{ss.g[st] + hc, st})
	}
	if q.maxCost == 0 && !q.soft && r.strat.Detour > 0 && hmin < math.MaxInt32 {
		q.maxCost = int32(r.strat.Detour*float64(hmin)) + int32(r.strat.DetourMM/r.g.step)*q.c.orth + 2*q.c.via
	}
	if r.stopped() {
		return nil
	}
	for ss.open.n > 0 {
		if pops++; pops&1023 == 0 && r.stopped() {
			return nil // another variant finished the job
		}
		it := ss.open.pop()
		st := it.state
		g := ss.g[st]
		if it.f > g+h(int(st)/sd%n) {
			continue // stale entry
		}
		if q.maxCost > 0 && it.f > q.maxCost { // (f never decreases: nothing cheaper is left)
			break
		}
		lc := int(st) / sd
		d := int(st) % sd
		li, cell := lc/n, lc%n
		if cs {
			d = r.inDir(st, cell)
		}
		if ss.dst[lc] == gen {
			found = true
			return r.backtrack(st)
		}
		x, y := r.g.xy(cell)
		// With PadExitFree a step out of a cell of the track's own pad
		// pays only the step: no direction, turn or pad price (a track
		// starting at the pad's centre isn't charged for the way out).
		inPad := r.padOf != nil && r.padOf[li][cell] == q.s.id
		relax := func(nst int32, ng int32, ncell int) {
			if q.offCost != nil {
				if lc := int(nst) / sd; ss.dst[lc] == gen {
					ng += q.offCost[lc]
				}
			}
			var sub uint8
			if tieK > 0 {
				sub = ss.sub[st]
				if lc := int(nst) / sd; ss.dst[lc] == gen {
					sub = min(sub+offOf(lc), uint8(tieK-1))
				}
				if ss.stamp[nst] == gen && (ss.g[nst] < ng || ss.g[nst] == ng && ss.sub[nst] <= sub) {
					return
				}
				ss.sub[nst] = sub
			} else if ss.stamp[nst] == gen && ss.g[nst] <= ng {
				return
			}
			ss.stamp[nst], ss.g[nst], ss.parent[nst] = gen, ng, st
			ss.open.push(pqItem{ng + h(ncell), nst})
		}
		viaIn := false
		if r.strat.ViaTurn && d != noDir {
			if p := ss.parent[st]; p >= 0 && int(p)/sd%n == cell {
				viaIn = true // the last step was a via: any new direction, priced as a turn
			}
		}
		for k := 0; k < 8; k++ {
			turn := 0
			if d != noDir {
				diff := (k - d + 8) % 8
				turn = min(diff, 8-diff)
				if turn > 2 && !viaIn {
					continue
				}
			}
			nx, ny := x+dirX[k], y+dirY[k]
			if !r.g.inside(nx, ny) {
				continue
			}
			if cr := q.c.corr; cr != nil && (nx < cr[0] || ny < cr[1] || nx > cr[2] || ny > cr[3]) {
				continue
			}
			ncell := r.g.index(nx, ny)
			hard, soft := r.blocked(q, li, ncell)
			if hard {
				continue
			}
			if k%2 == 0 && r.besideObstacle(q.s, li, nx, ny, k) && !r.diagonalClear(q.s, li, r.g.pt(cell), r.g.pt(ncell)) {
				continue // a zone reaches in between the two cells
			}
			cost := q.c.orth
			if k%2 == 1 {
				// Diagonal steps need both cells beside them free.
				// Diagonal steps keep their clearance at the midpoint too.
				m := r.g.index(min(x, nx), min(y, ny))
				h, s := r.blocked(q, nl+li, m)
				if h {
					continue
				}
				if cl := q.s.class; (cl.fixed[li].blocks(r.g.index(nx, y), q.s.id) || cl.fixed[li].blocks(r.g.index(x, ny), q.s.id)) &&
					!r.diagonalClear(q.s, li, r.g.pt(cell), r.g.pt(ncell)) {
					continue // cuts the corner of an obstacle next to it
				}
				cost = q.c.diag
				if s {
					cost += r.softCost(nl+li, m)
				}
			}
			cost += q.c.base[li] + q.c.dir[li][k] + r.turnCost(q.c, turn)
			if r.strat.DiagJog && k%2 == 1 && d != k && r.strat.DiagNonPref && (r.pref[li] == '-' || r.pref[li] == '|') {
				// A lone 45 degree step (a jog) leaves its cfNonPref out; a
				// run of them pays it from the second on.
				cost -= q.c.nonPref
			}
			if q.c.hugging > 0 && (!r.strat.HugPref || k%2 == 0 && q.c.dir[li][k] == 0) && (!r.strat.HugRipup || r.txn != nil) && (!r.strat.HugDirOnly || r.pref[li] == '|' || r.pref[li] == '-') && !r.hugs(q, li, nx, ny, k) {
				cost += q.c.hugging
			}
			if q.c.lineCost > 0 && q.c.corr != nil && (q.c.lineV && nx != q.c.line || !q.c.lineV && ny != q.c.line) {
				cost += q.c.lineCost
			}
			if q.c.lineSide != 0 && q.c.corr != nil {
				o := ny - q.c.line
				if q.c.lineV {
					o = nx - q.c.line
				}
				if o*q.c.lineSide > 0 {
					cost++
				}
			}
			if r.nearPad[li][ncell] && (!r.strat.PadDiag || k%2 == 1) {
				cost += q.c.padImpact
			}
			if r.nearSmd[li][ncell] && (!r.strat.PadDiag || k%2 == 1) {
				cost += q.c.smdImpact
			}
			if r.strat.PadAlong > 0 && r.padAlong[li][ncell] {
				cost = max(1, cost-q.c.padImpact)
			}
			if r.strat.StartPref && d == noDir && ss.src[lc] == gen && q.c.dir[li][k] != 0 {
				// Eagle leaves where its search starts along the layer's
				// direction (tools/arboard.py diagvia).
				cost += q.c.padImpact
			}
			if r.inPoly[li][ncell] {
				cost += q.c.polygon
			}
			if r.avoided != nil && r.avoided[li*n+ncell] > 0 {
				if r.strat.AvoidGrows {
					cost += q.c.avoid * int32(r.avoided[li*n+ncell])
				} else {
					cost += q.c.avoid
				}
			}
			// ...and so is a step into it (a track ending at the pad's
			// centre).
			free := inPad || r.padOf != nil && r.padOf[li][ncell] == q.s.id
			if free {
				cost = q.c.orth
				if k%2 == 1 {
					cost = q.c.diag
				}
			}
			if soft {
				if r.strat.RipEntry > 0 && r.pres > 0 {
					// Price the signals crossed, not the cells: a forced
					// path through the fewest tracks (Eagle's ripup).
					cost += int32(float64(r.pres) * r.strat.RipCell)
					if r.entersSignal(q, li, cell, ncell) {
						cost += int32(float64(r.pres) * r.strat.RipEntry * max(r.ripMul, 1) * r.histMul(q.s.class.route[li], ncell))
					}
				} else {
					cost += r.softCost(li, ncell)
				}
			}
			relax(int32((li*n+ncell)*sd+slot(k)), g+cost, ncell)
		}
		if q.c.vias && (d != noDir || q.trackStarts != nil && ss.parent[st] < 0 && q.trackStarts[lc]) {
			hard, soft := r.viaBlocked(q, cell)
			if !hard && !r.pathViaClash(q.s, st, cell) {
				cost := q.c.via
				if soft {
					if r.strat.ViaEntry && r.strat.RipEntry > 0 && r.pres > 0 {
						// A via in other tracks' way enters each of their
						// signals: priced per signal, as a track's entry.
						cost += int32(q.s.class.vroute.others(cell, q.s.id)) * int32(float64(r.pres)*r.strat.RipEntry*max(r.ripMul, 1))
					} else {
						cost += r.softCost(-1, cell)
					}
				}
				for lj := 0; lj < nl; lj++ {
					if lj == li {
						continue
					}
					h2, s2 := r.blocked(q, lj, cell)
					if h2 {
						continue
					}
					c2 := cost
					if s2 && r.strat.RipEntry > 0 && r.pres > 0 {
						c2 += int32(float64(r.pres) * r.strat.RipEntry * max(r.ripMul, 1))
					}
					vd := noDir
					if r.strat.ViaTurn {
						vd = d
					}
					relax(int32((lj*n+cell)*sd+slot(vd)), g+c2, cell)
				}
			}
		}
	}
	return nil
}

// startTieK is Strategy.StartTie's number of tie levels (a path's ends up
// to startTieK-1 steps off their pads' centres apart).
const startTieK = 4

// hBlock is the size of the goal distance map's blocks, in cells.
const hBlock = 8

// goalMap fills ss.hb: for each block, the octile distance from it to the
// nearest block next to a goal cell (a block away or less), times
// hBlock. Cells two blocks apart are at least a block apart, so this
// never overestimates.
func (r *router) goalMap(q *query, bnx int) {
	ss := r.ss
	bny := (r.g.ny + hBlock - 1) / hBlock
	nb := bnx * bny
	if len(ss.hb) != nb {
		ss.hb = make([]int32, nb)
	}
	for i := range ss.hb {
		ss.hb[i] = -1
	}
	for i := range ss.hbq {
		ss.hbq[i] = ss.hbq[i][:0]
	}
	push := func(b int, d int32) {
		for int(d) >= len(ss.hbq) {
			ss.hbq = append(ss.hbq, nil)
		}
		ss.hb[b] = d
		ss.hbq[d] = append(ss.hbq[d], int32(b))
	}
	n := r.g.cells()
	for _, gc := range q.goals {
		x, y := r.g.xy(gc % n)
		bx, by := x/hBlock, y/hBlock
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if nx, ny := bx+dx, by+dy; nx >= 0 && ny >= 0 && nx < bnx && ny < bny && ss.hb[ny*bnx+nx] != 0 {
					push(ny*bnx+nx, 0)
				}
			}
		}
	}
	step := [2]int32{q.c.orth * hBlock, min(q.c.diag, 2*q.c.orth) * hBlock}
	for d := 0; d < len(ss.hbq); d++ {
		for i := 0; i < len(ss.hbq[d]); i++ {
			b := int(ss.hbq[d][i])
			if ss.hb[b] != int32(d) {
				continue // reached more cheaply since
			}
			bx, by := b%bnx, b/bnx
			for k := 0; k < 8; k++ {
				nx, ny := bx+dirX[k], by+dirY[k]
				if nx < 0 || ny < 0 || nx >= bnx || ny >= bny {
					continue
				}
				nd := int32(d) + step[k%2]
				if nb := ny*bnx + nx; ss.hb[nb] < 0 || nd < ss.hb[nb] {
					push(nb, nd)
				}
			}
		}
	}
}

// inDir is the direction a one-state-per-cell search entered a cell in:
// from its parent, or noDir at a start or after a via (with ViaTurn the
// direction before the via).
func (r *router) inDir(st int32, cell int) int {
	p := r.ss.parent[st]
	if p < 0 {
		return noDir
	}
	pc := int(p) / r.ss.stride % r.g.cells()
	if pc == cell {
		if r.strat.ViaTurn {
			return r.inDir(p, cell) // through a via, the way it came
		}
		return noDir
	}
	x, y := r.g.xy(cell)
	px, py := r.g.xy(pc)
	return dirOf[(y-py+1)*3+x-px+1]
}

// dirOf maps (dy+1)*3 + dx+1 of a step to its direction.
var dirOf = [9]int{5, 6, 7, 4, noDir, 0, 3, 2, 1}

func (r *router) backtrack(st int32) []step {
	n := r.g.cells()
	var path []step
	for ; st >= 0; st = r.ss.parent[st] {
		lc := int(st) / r.ss.stride
		path = append(path, step{lc / n, lc % n})
	}
	return path
}

// hugs tells whether a step in direction k to cell (x, y) runs along
// other copper: a cell beside it is closed (cfHugging rewards that).
func (r *router) hugs(q *query, li, x, y, k int) bool {
	closed := func(sx, sy int) bool {
		if !r.g.inside(sx, sy) {
			return true
		}
		c := r.g.index(sx, sy)
		return !r.strat.HugTracks && q.s.class.fixed[li].blocks(c, q.s.id) || q.s.class.route[li].blocks(c, q.s.id)
	}
	for _, side := range [2]int{(k + 2) % 8, (k + 6) % 8} {
		if closed(x+dirX[side], y+dirY[side]) {
			return true
		}
	}
	if r.strat.HugNear > 0 {
		// Only near other copper: with nothing closed within HugNear
		// steps either side, the step is as good as hugging (no pull
		// across open board).
		for _, side := range [2]int{(k + 2) % 8, (k + 6) % 8} {
			for d := 2; d <= r.strat.HugNear; d++ {
				if closed(x+d*dirX[side], y+d*dirY[side]) {
					return false
				}
			}
		}
		return true
	}
	return false
}

// turnCost is cfChangeDir for a turn of turn*45 degrees.
func (r *router) turnCost(c *costs, turn int) int32 {
	if turn == 0 {
		return 0
	}
	if r.strat.ChangeDirPerTurn {
		return c.changeDir
	}
	return int32(turn) * c.changeDir
}

// ownViaClash tells whether a via at a cell would come closer than mdDrill
// to the drill of another via (Eagle checks drill distances whatever the
// signals; other signals' vias are kept off by their zones anyway).
func (r *router) ownViaClash(s *signal, cell int) bool { return r.vdrill[cell] > 0 }

// pathViaClash tells whether a via at a cell would come too close to a
// via earlier on the path being searched (back from state st).
func (r *router) pathViaClash(s *signal, st int32, cell int) bool {
	lim := s.class.drill + r.mdDrill + margin
	lim2 := lim * lim
	p := r.g.pt(cell)
	n := r.g.cells()
	steps := int(lim/r.g.step) + 2
	prev := -1
	for k := 0; st >= 0 && k < 2*steps; k++ {
		c := int(st) / r.ss.stride % n
		if c == prev && c != cell && dist2(r.g.pt(c), p) < lim2 {
			return true
		}
		if k > steps && dist2(r.g.pt(c), p) > (lim+r.g.step)*(lim+r.g.step) {
			break
		}
		prev = c
		st = r.ss.parent[st]
	}
	return false
}

func dist2(a, b geom.Pt) float64 {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx + dy*dy
}

// pathCost is what the search would charge for a path (start to goal or
// back: the costs are symmetric but for the turns, which are too).
func (r *router) pathCost(c *costs, path []step) int32 {
	var cost int32
	d := noDir
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		if a.cell == b.cell {
			cost += c.via
			if !r.strat.ViaTurn {
				d = noDir
			}
			continue
		}
		ax, ay := r.g.xy(a.cell)
		bx, by := r.g.xy(b.cell)
		k := 0
		for ; k < 8; k++ {
			if dirX[k] == bx-ax && dirY[k] == by-ay {
				break
			}
		}
		if k == 8 {
			return math.MaxInt32 / 4 // not a grid path
		}
		step := c.orth
		if k%2 == 1 {
			step = c.diag
		}
		cost += step + c.base[b.li] + c.dir[b.li][k]
		if d != noDir {
			diff := (k - d + 8) % 8
			cost += r.turnCost(c, min(diff, 8-diff))
		}
		if r.nearPad[b.li][b.cell] && (!r.strat.PadDiag || k%2 == 1) {
			cost += c.padImpact
		}
		if r.nearSmd[b.li][b.cell] && (!r.strat.PadDiag || k%2 == 1) {
			cost += c.smdImpact
		}
		if r.strat.PadAlong > 0 && r.padAlong[b.li][b.cell] {
			cost -= c.padImpact // per step; a step never goes below 1 in the search
		}
		if r.inPoly[b.li][b.cell] {
			cost += c.polygon
		}
		d = k
	}
	return cost
}

// stopped tells whether the router's variant was called off.
func (r *router) stopped() bool { return r.stop != nil && r.stop.Load() }

// besideObstacle tells whether a straight step in direction k to cell
// (x, y) runs next to fixed copper: a cell beside it, on either side, is
// closed. Between the two cells a zone can then reach in (pads whose
// zones are narrower than the grid step), so the step is checked exactly.
func (r *router) besideObstacle(s *signal, li, x, y, k int) bool {
	z := s.class.fixed[li]
	for _, side := range [2]int{(k + 2) % 8, (k + 6) % 8} {
		sx, sy := x+dirX[side], y+dirY[side]
		if r.g.inside(sx, sy) && z.blocks(r.g.index(sx, sy), s.id) {
			return true
		}
	}
	return false
}
