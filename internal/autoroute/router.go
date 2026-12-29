package autoroute

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/poly"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// Options select what to route.
type Options struct {
	// Live, when set, follows the variants as they run (and Live.Stop
	// calls them off).
	Live *Live
	// Threads limits the variants running at once (0: one per CPU).
	Threads int
	// Retries, when above 0, gives every variant that many extra attempts
	// while connections are left (Strategy.Retries). 0 keeps the
	// strategies' own, which is one attempt by default, as Eagle makes.
	Retries int
	// Signals names the signals to route (none: all).
	Signals []string
	// Progress, if set, is told about each pass as it ends (with one
	// strategy).
	Progress func(PassStats)
	// Strategies to run in parallel (none: Eagle's variants for the board's
	// settings, see EagleVariants).
	Strategies []Strategy
	// DryRun leaves the board as it is.
	DryRun bool
	// StopAfter calls off the remaining strategies once this many have
	// routed every connection (0: run them all).
	StopAfter int
}

// Stats are the router's statistics, as in Eagle's .pro file.
type Stats struct {
	Signals     int
	Connections int
	Predefined  int // connections already routed when the router started
	Grid        float64
	Layers      int
	Passes      []PassStats
	Start, End  time.Time
	FirstFailed int
	Summary     Summary   // of the strategy that won
	Variants    []Summary // of every strategy run
	// UnroutedList names the connections left unrouted (signal: from-to).
	UnroutedList []string
}

// PassStats are the statistics of one pass.
type PassStats struct {
	Name      string
	Time      time.Duration
	Ripups    int
	MaxLevel  int // the most tracks ripped for one connection
	MaxTotal  int // the most connections open at once during a ripup
	Routed    int
	Vias      int
	Connected int // connections done out of Stats.Connections
}

// Finished is the share of the connections routed (by the airwires left
// on the board once the routes are in).
func (s *Stats) Finished() float64 {
	if s.Connections == 0 {
		return 100
	}
	if s.Summary.Strategy != "" {
		return 100 * float64(max(0, s.Connections-s.Summary.Unrouted)) / float64(s.Connections)
	}
	if len(s.Passes) == 0 {
		return 0
	}
	return 100 * float64(s.Passes[len(s.Passes)-1].Connected) / float64(s.Connections)
}

// router is one autorouter run on a board.
type router struct {
	// trivial counts airwires of zero length (contacts of one signal at
	// the same spot): Eagle counts them among the connections, routed.
	trivial int
	// The deepest ripup of the pass (tracks in the way of one connection)
	// and the most connections open at once, as Eagle reports them.
	maxLevel, maxTotal int
	firstTries         int // Route: connections that needed a ripup
	// avoided counts, per routed layer cell, the ripped tracks that left
	// it in the current ripup (cfAvoid; nil outside ripups or when off).
	avoided     []uint8
	locked      map[int32]bool // signals the current ripup may not rip (Strategy.RipLock)
	ripCount    map[int32]int  // times the current ripup took each signal up (Strategy.RipHist)
	noStart     bool           // the last failed search had every start cell blocked
	ripMul      float64        // factor on Strategy.RipEntry in the current forced search (0: 1)
	gate        *memGate       // admits the variant when its grid fits in memory
	held        uint64         // bytes taken from gate
	file        *eagle.File
	board       *eagle.Board
	rules       *rules.Rules
	params      *Params
	scene       *scene.Scene
	layers      []int // routed layers
	layerIdx    map[int]int
	prefRaw     []string
	pref        []layerDir
	g           grid
	mg          grid // centers of the grid squares
	classes     []*wclass
	signals     []*signal
	conns       []*connection
	nearPad     [][]bool
	nearSmd     [][]bool
	padAlong    [][]bool  // cells in line with a pad along the layer's direction (Strategy.PadAlong)
	padOf       [][]int32 // per layer cell: the signal whose pad copper covers it (0 none, -1 several)
	inBusses    bool      // the Busses pass is running (Strategy.PadCentreNoBus)
	inPoly      [][]bool
	ss          *searchState
	routes      []*route // laid routes, in the order they were laid
	stats       Stats
	ripups      int
	selected    map[*signal]bool
	strat       Strategy
	hist        []int32 // per routed layer and cell: price of contested cells
	vhist       []int32 // per cell: price of contested via places
	pres        int32   // negotiation round (0: none)
	firstFailed int
	stop        *atomic.Bool         // set when enough other variants have finished
	txn         *[]txOp              // log of lays and unlays, to undo a failed ripup
	quiet       bool                 // conflicts leaves the cells' history prices as they are
	keepZones   bool                 // lay and unlay leave the routes' class zones as they are (optimizeSweep)
	added       map[*eagle.Wire]bool // wires output wrote
	vdrill      []uint16             // per cell: vias whose drill a via there would come too close to
	vdrillFixed []uint16             // the part of vdrill from vias on the board before routing (never ripped)
	mdDrill     float64
	maxDrill    float64 // largest via drill of the classes
	live        *Live   // progress reporting (Options.Live)
	// busFrom and busTo, when set, are the only terminals connect starts
	// from and ends at (Strategy.BusPadToPad).
	busFrom, busTo *term
	shrunk         map[*term]geom.Shape // pads shrunk by half their signal's track width (stubClear)
	shrunkEmpty    map[*term]bool       // shrunk pads with no area left (stubClear)
	index          int                  // the variant number
	pass           string               // the pass running
	lastPub        time.Time            // last progress report
	failed         []string             // connections left unrouted (connection.id)
	topIx          *topIndex            // the TopRouter pass's tracks, for tauten (Strategy.TopFree)
	topReach       float64              // the widest zone round a track of any class for any other
	topCls         *wclass              // the class the TopRouter pass lays all signals at (Strategy.TopNarrow)
	topoObs        []topoObs            // the obstacles of the topological TopRouter (Strategy.TopTopo)
	outline        geom.Shape           // the board's outline contours
	topWhy         *indexedShape        // the zone topClear last found in the way (debugging)
}

// endRef is what one end of a route connects to: a terminal or another
// route (a tee), and the point where the wires end.
type endRef struct {
	t    *term
	r    *route
	at   geom.Pt
	stub bool
}

// route is a track laid by the router between two pieces of a signal.
type route struct {
	sig  *signal
	path []step
	ends [2]endRef
	laid bool
	// free, when set, is the track's gridless polyline on its layer, from
	// ends[0] to ends[1] (Strategy.TopFree: tauten); path is then the
	// cells along it, and gridPath the grid path it was pulled from.
	free     []geom.Pt
	gridPath []step
	// cls, when set, is the net class the track was laid with in place
	// of its signal's (the TopRouter pass lays all at class 0's).
	cls *wclass
}

// class is the net class a route's copper was laid with.
func (rt *route) class() *wclass {
	if rt.cls != nil {
		return rt.cls
	}
	return rt.sig.class
}

// Route autoroutes a board with the parameters of its <autorouter> block.
// With several strategies they run in parallel and the best result (most
// connections, then fewest vias, then the first) goes to the board.
func Route(f *eagle.File, opt Options) (*Stats, error) {
	ev, err := Evaluate(f, opt)
	if err != nil || ev == nil {
		return &Stats{}, err
	}
	best := ev.Best()
	if opt.DryRun {
		return ev.Stats(best), nil
	}
	return ev.Apply(best), nil
}

// Evaluation holds the results of routing a board with several strategies
// (Eagle's variants), none of them applied yet.
type Evaluation struct {
	file    *eagle.File
	routers []*router
}

// Evaluate routes a board with each strategy in parallel without changing
// it; Apply puts one result on the board.
func Evaluate(f *eagle.File, opt Options) (*Evaluation, error) {
	if f == nil || f.Drawing == nil || f.Drawing.Board == nil {
		return nil, errors.New("autorouter: not a board")
	}
	b := f.Drawing.Board
	if b.Signals == nil || len(b.Signals.Signals) == 0 {
		return nil, nil
	}
	strats := opt.Strategies
	if len(strats) == 0 {
		strats = BoardVariants(f)
	}
	if opt.Retries > 0 {
		strats = append([]Strategy(nil), strats...)
		for i := range strats {
			strats[i].Retries = opt.Retries
		}
	}
	routers := make([]*router, len(strats))
	errs := make([]error, len(strats))
	// Once StopAfter variants have routed everything the others are called
	// off, as one stops Eagle's variants by hand once a couple succeed.
	var stop atomic.Bool
	stopFlag := &stop
	if l := opt.Live; l != nil {
		stopFlag = &l.Stop
		l.Watch.Store(0)
		names := make([]string, len(strats))
		for i, st := range strats {
			names[i] = st.Name
		}
		l.start(names)
		for i, st := range strats {
			l.set(i, func(v *VariantStatus) { v.TopRouter = st.TopRouter })
		}
		defer l.done.Store(true)
	}
	var complete atomic.Int32
	// Variants start in order (coarse grids first) on one worker per CPU:
	// all of Eagle's 21 run at once where there are as many threads, and
	// on smaller ones the slow fine-grid variants come last.
	threads := max(2, runtime.NumCPU())
	if opt.Threads > 0 {
		threads = opt.Threads
	}
	workers := make(chan struct{}, threads)
	// Fine grids take a gigabyte or more each on large boards: variants
	// wait until they fit in 60% of the free memory, and the collector
	// works harder rather than letting the heap double.
	var gate *memGate
	if avail := availableMemory(); avail > 0 {
		gate = newMemGate(avail / 10 * 6)
		defer debug.SetMemoryLimit(debug.SetMemoryLimit(int64(avail / 100 * 85)))
	}
	if l := opt.Live; l != nil && gate != nil {
		// A stop from outside must also wake the variants waiting for memory.
		quit := make(chan struct{})
		defer close(quit)
		go func() {
			t := time.NewTicker(100 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-quit:
					return
				case <-t.C:
					if l.Stop.Load() {
						gate.wake()
					}
				}
			}
		}()
	}
	var wg sync.WaitGroup
	for i, st := range strats {
		wg.Add(1)
		go func() {
			defer wg.Done()
			workers <- struct{}{}
			defer func() { <-workers }()
			if stopFlag.Load() {
				routers[i] = &router{strat: st}
				routers[i].stats.Summary = Summary{Strategy: st.Name, Cancelled: true, Unrouted: -1}
				if l := opt.Live; l != nil {
					l.set(i, func(v *VariantStatus) { v.State = Cancelled })
				}
				return
			}
			p := opt.Progress
			if len(strats) > 1 {
				p = nil
			}
			routers[i], errs[i] = runRetrying(f, opt.Signals, st, p, stopFlag, gate, opt.Live, i)
			if l, r := opt.Live, routers[i]; l != nil && r != nil {
				sum := r.stats.Summary
				l.set(i, func(v *VariantStatus) {
					v.State, v.Unrouted, v.Vias = Completed, sum.Unrouted, sum.Vias
					if sum.Cancelled {
						v.State = Cancelled
					}
					if v.Connections > 0 && sum.Unrouted >= 0 {
						v.Percent = 100 * float64(v.Connections-sum.Unrouted) / float64(v.Connections)
					}
				})
			}
			if r := routers[i]; r != nil && !r.stats.Summary.Cancelled && r.stats.Summary.Unrouted == 0 {
				if opt.StopAfter > 0 && int(complete.Add(1)) >= opt.StopAfter {
					stopFlag.Store(true)
					if gate != nil {
						gate.wake()
					}
				}
			}
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return &Evaluation{file: f, routers: routers}, nil
}

// Variants are the outcomes of the strategies.
func (ev *Evaluation) Variants() []Summary {
	var out []Summary
	for _, r := range ev.routers {
		out = append(out, r.stats.Summary)
	}
	return out
}

// Best returns the variant Eagle keeps: the most connections routed, then
// the fewest vias, then the first in the list (Eagle 9.6.1 unattended, Low:
// boards kept their fewest-via variant, and every tie kept the
// coarser grid whatever the tracks' lengths).
func (ev *Evaluation) Best() int {
	best := 0
	for i, r := range ev.routers {
		a, b := r.stats.Summary, ev.routers[best].stats.Summary
		switch {
		case a.Cancelled != b.Cancelled:
			if !a.Cancelled {
				best = i
			}
		case a.Unrouted != b.Unrouted:
			if a.Unrouted < b.Unrouted {
				best = i
			}
		case a.Vias < b.Vias:
			best = i
		}
	}
	return best
}

// Stats returns a variant's statistics.
func (ev *Evaluation) Stats(i int) *Stats {
	st := ev.routers[i].stats
	st.Variants = ev.Variants()
	return &st
}

// Apply puts a variant's routes on the board (the board must not have
// changed since Evaluate).
func (ev *Evaluation) Apply(i int) *Stats {
	r := ev.routers[i]
	r.output(ev.file.Drawing.Board.Signals.Signals)
	st := ev.Stats(i)
	st.End = time.Now()
	return st
}

// run routes a board with one strategy, without changing it.
func run(f *eagle.File, signals []string, st Strategy, progress func(PassStats), stop *atomic.Bool, gate *memGate, live *Live, index int, first map[string]bool) (*router, error) {
	st = st.topEagle()
	b := f.Drawing.Board
	if st.TopRouter && !st.TopBeagle && !st.TopGridPass && !st.TopHalf && !st.TopQuarter && st.GridDiv <= 1 && st.GridMul <= 1 {
		// Eagle's TopRouter variant routes on half the pitch when every
		// signal is of net class 0, on a quarter when any is of another
		// (the grid is the same with the TopRouter pass alone, so it is
		// chosen before the passes run).
		if topHalfGrid(b) {
			// If half the pitch leaves connections, route on the quarter
			// too and keep that: no board is lost to the coarser grid.
			hs := st
			hs.TopHalf = true
			h, err := run(f, signals, hs, progress, stop, gate, live, index, first)
			if err != nil || h == nil || h.stats.Summary.Cancelled || h.stats.Summary.Unrouted <= 0 || !h.routePass() {
				return h, err
			}
		}
		st.TopQuarter = true
	}
	if st.eagleShapes() && st.EagleAlt > 0 && !st.eagleAltInner {
		// Strategy.EagleAlt: Eagle's Busses (BusCorner) lays less than
		// Beagle's own, which leaves the Route pass more, and Eagle's track
		// shapes (StartCost, StartTie, SearchBack) take more room; where
		// that ends a connection or a few short, the variant routes again
		// without them and keeps the better result, so that no board is
		// lost.
		cs := st
		cs.eagleAltInner = true
		c, err := run(f, signals, cs, progress, stop, gate, live, index, first)
		if err != nil || c == nil || c.stats.Summary.Cancelled || c.stats.Summary.Unrouted <= 0 || c.stats.Summary.Unrouted > st.EagleAlt || !c.routePass() {
			return c, err
		}
		ps := st
		ps.BusCorner, ps.StartCost, ps.StartTie, ps.SearchBack = false, false, false, false
		p, err := run(f, signals, ps, progress, stop, gate, live, index, first)
		if err != nil || p == nil || p.stats.Summary.Cancelled {
			return c, nil
		}
		a, b := c.stats.Summary, p.stats.Summary
		if b.Unrouted < a.Unrouted || b.Unrouted == a.Unrouted && b.Vias < a.Vias {
			p.stats.Start = c.stats.Start
			return p, nil
		}
		return c, nil
	}
	params := FromBoard(b).WithDefaults()
	if st.Params != nil {
		params = st.Params.WithDefaults()
	}
	r := &router{file: f, board: b, rules: rules.New(), params: params, strat: st, stop: stop, gate: gate, live: live, index: index}
	if b.Designrules != nil {
		r.rules = rules.FromEagle(b.Designrules)
	}
	r.stats.Start = time.Now()
	r.setup()
	defer func() {
		if r.held > 0 {
			r.gate.release(r.held)
		}
	}()
	if r.stopped() {
		r.release()
		r.stats.Summary = Summary{Strategy: st.Name, Cancelled: true, Unrouted: -1}
		return r, nil
	}
	if len(r.layers) == 0 {
		return nil, errors.New("autorouter: no layer has a preferred direction")
	}
	r.selected = map[*signal]bool{}
	for _, s := range r.signals {
		if len(signals) == 0 {
			r.selected[s] = true
			continue
		}
		for _, n := range signals {
			if strings.EqualFold(n, s.src.Name) {
				r.selected[s] = true
			}
		}
	}
	var conns []*connection
	for _, c := range r.conns {
		if r.selected[c.sig] {
			conns = append(conns, c)
		}
	}
	r.conns = conns
	if r.strat.TieFileOrder {
		// Eagle lays equal lengths in the order of their signals in the
		// board file, whatever their names or directions (tools/arboard.py
		// ties).
		sort.SliceStable(r.conns, func(i, j int) bool { return r.conns[i].sig.id < r.conns[j].sig.id })
	}
	key := map[*connection]float64{}
	rng := rand.New(rand.NewSource(r.strat.Seed))
	sigLen := map[*signal]float64{}
	for _, c := range r.conns {
		sigLen[c.sig] += c.length
	}
	for _, c := range r.conns {
		key[c] = c.length
		if r.strat.TieFileOrder {
			// Eagle's lengths are whole mils, cut: 500.6 mil ties with 500,
			// 502.5 doesn't (tools/arboard.py; one grid step is too coarse).
			key[c] = math.Floor(c.length/0.0254 + 1e-6)
		}
		switch r.strat.Order {
		case "manhattan":
			key[c] = math.Abs(c.a.at.X-c.b.at.X) + math.Abs(c.a.at.Y-c.b.at.Y)
		case "signal":
			// Signal by signal, the shortest signals (all their
			// connections) first.
			key[c] = sigLen[c.sig]*1e3 + c.length
		case "maxdim":
			key[c] = math.Max(math.Abs(c.a.at.X-c.b.at.X), math.Abs(c.a.at.Y-c.b.at.Y))
		}
		if r.strat.Seed != 0 {
			key[c] *= 1 + 0.5*rng.Float64()
		}
		if r.strat.Order == "long" {
			key[c] = -key[c]
		}
	}
	sort.SliceStable(r.conns, func(i, j int) bool { return key[r.conns[i]] < key[r.conns[j]] })
	if r.strat.EagleSeq {
		r.eagleSeq()
	}
	if r.strat.PrimOrder {
		// Within a signal, its connections take the places the sort gave
		// them in Prim's order from its first pad (contactref order):
		// each next the shortest one joining a pad not yet reached.
		slots := map[*signal][]int{}
		for i, c := range r.conns {
			slots[c.sig] = append(slots[c.sig], i)
		}
		out := append([]*connection(nil), r.conns...)
		for _, pos := range slots {
			var mine []*connection
			for _, i := range pos {
				mine = append(mine, r.conns[i])
			}
			first := mine[0].a.index
			for _, c := range mine {
				first = min(first, c.a.index, c.b.index)
			}

			reached := map[int]bool{first: true}
			used := make([]bool, len(mine))
			for k := range pos {
				best := -1
				for j, c := range mine {
					if used[j] || reached[c.a.index] == reached[c.b.index] {
						continue
					}
					if best < 0 || key[c] < key[mine[best]] {
						best = j
					}
				}
				if best < 0 {
					// Not a tree from the first pad: the rest keep their order.
					for j := range mine {
						if !used[j] {
							best = j
							break
						}
					}
				}
				used[best] = true
				reached[mine[best].a.index], reached[mine[best].b.index] = true, true
				out[pos[k]] = mine[best]
			}
		}
		r.conns = out
	}
	if r.strat.ClassOrder {
		// Eagle (CLASS help): signals in order of their net class's width
		// plus clearance, those that need the most room first.
		need := func(c *connection) float64 {
			cl := c.sig.class
			return cl.width + r.gap(cl, "wire", "wire", cl.number)
		}
		// Equal needs: the higher class number first (tools/arboard.py
		// classes: a class with no width or clearance of its own goes
		// before class 0, class 4 before class 3, whatever their names).
		sort.SliceStable(r.conns, func(i, j int) bool {
			a, b := need(r.conns[i]), need(r.conns[j])
			if math.Abs(a-b) > 1e-9 {
				return a > b
			}
			return r.conns[i].sig.class.number > r.conns[j].sig.class.number
		})
	}
	if len(first) > 0 {
		// A retry routes the connections the last attempt missed first.
		sort.SliceStable(r.conns, func(i, j int) bool { return first[r.conns[i].id()] && !first[r.conns[j].id()] })
	}
	r.stats.Signals = len(r.selected)
	r.stats.Connections = len(r.conns) + r.trivial
	r.stats.Grid = r.g.step
	r.stats.Layers = len(r.layers)
	r.initSearch()
	r.stats.Predefined = r.countPredefined()
	var bestRoutes []*route // Strategy.OptKeepBest
	bestOpen, bestVias := 0, 0
	var preOpt []*route // Strategy.OptAlt: the routes before the optimize passes
	preOptStats := -1
	for _, p := range r.params.Passes {
		if !p.Active {
			continue
		}
		t0 := time.Now()
		r.ripups, r.maxLevel, r.maxTotal = 0, 0, 0
		name := p.Name
		r.pass = p.Name
		r.publish(true)
		switch {
		case strings.EqualFold(p.Name, "Busses"):
			top := r.topRouter()
			r.busses(p.Name, top)
			if top {
				name = "TopRouter"
				if st.TopGridPass && r.unrouted() == 0 && !st.TopHalf && !st.TopQuarter && !st.TopBeagle && st.GridDiv <= 1 && st.GridMul <= 1 && !r.stopped() {
					// Strategy.TopGridPass: half the pitch, not a quarter,
					// when the TopRouter pass lays every connection
					// (Eagle goes by the net classes, see topHalfGrid).
					r.release()
					if r.held > 0 {
						r.gate.release(r.held)
						r.held = 0
					}
					// If half the pitch leaves connections the quarter
					// laid, route on the quarter again: no board is
					// lost to the coarser grid.
					hs := st
					hs.TopHalf = true
					h, err := run(f, signals, hs, progress, stop, gate, live, index, first)
					if err != nil || h == nil || h.stats.Summary.Cancelled || h.stats.Summary.Unrouted <= 0 {
						return h, err
					}
					st.TopQuarter = true
					return run(f, signals, st, progress, stop, gate, live, index, first)
				}
			}
		case strings.EqualFold(p.Name, "Route"):
			if beforeRoute != nil {
				beforeRoute(r)
			}
			r.unfree()
			r.route(p.Name)
			r.stats.FirstFailed = r.firstFailed
		case strings.HasPrefix(strings.ToLower(p.Name), "optimize"):
			if preOptStats < 0 {
				preOpt, preOptStats = append([]*route(nil), r.routes...), len(r.stats.Passes)
			}
			r.optimize(p.Name)
			if r.strat.OptKeepBest {
				// Strategy.OptKeepBest: the optimize passes' result with
				// the fewest vias, everything as connected, is kept.
				if u, v := r.unrouted(), r.vias(); bestRoutes == nil || u < bestOpen || u == bestOpen && v < bestVias {
					bestRoutes, bestOpen, bestVias = append([]*route(nil), r.routes...), u, v
				}
			}
		default:
			continue
		}
		ps := PassStats{Name: name, Time: time.Since(t0), Ripups: r.ripups, Vias: r.vias(), MaxLevel: r.maxLevel, MaxTotal: r.maxTotal}
		ps.Connected = r.stats.Connections - r.unrouted()
		ps.Routed = ps.Connected
		r.stats.Passes = append(r.stats.Passes, ps)
		r.publish(true)
		if progress != nil {
			progress(ps)
		}
	}
	if bestRoutes != nil && r.unrouted() >= bestOpen && r.vias() > bestVias {
		r.restore(bestRoutes)
	}
	if r.strat.OptAlt != "" && !r.strat.OptKeepBest && preOptStats >= 0 && r.unrouted() == 0 && (r.strat.OptAltMax <= 0 || r.stats.Connections < r.strat.OptAltMax) && !r.stopped() {
		// Strategy.OptAlt: the optimize passes again from the Route pass's
		// result in the other order; the better of the two is kept. Only
		// when everything is connected: a variant that leaves connections
		// is followed by the next one anyway.
		resA, statsA := append([]*route(nil), r.routes...), append([]PassStats(nil), r.stats.Passes...)
		openA, viasA := r.unrouted(), r.vias()
		order := r.strat.OptOrder
		r.strat.OptOrder = r.strat.OptAlt
		r.restore(preOpt)
		r.stats.Passes = r.stats.Passes[:preOptStats]
		for _, p := range r.params.Passes {
			if !p.Active || !strings.HasPrefix(strings.ToLower(p.Name), "optimize") {
				continue
			}
			t0 := time.Now()
			r.ripups, r.maxLevel, r.maxTotal = 0, 0, 0
			r.pass = p.Name
			r.optimize(p.Name)
			ps := PassStats{Name: p.Name, Time: time.Since(t0), Ripups: r.ripups, Vias: r.vias(), MaxLevel: r.maxLevel, MaxTotal: r.maxTotal}
			ps.Connected = r.stats.Connections - r.unrouted()
			ps.Routed = ps.Connected
			r.stats.Passes = append(r.stats.Passes, ps)
		}
		r.strat.OptOrder = order
		if u, v := r.unrouted(), r.vias(); r.stopped() || u > openA || u == openA && v >= viasA {
			r.restore(resA)
			r.stats.Passes = statsA
		}
		r.publish(true)
	}
	// Retries: ripup and retry, then the optimize passes, again.
	// Only when the Route pass ran: retries are more of it.
	route := r.params.Pass("Route")
	for k := 0; route != nil && route.Active && r.strat.Retries > 0 && k < r.strat.Retry && r.unrouted() > 0; k++ {
		c := r.costsFor("Route")
		before := r.unrouted()
		r.classicRipup(c)
		r.fillGaps(c, false)
		if r.unrouted() >= before && r.strat.RipupMode == "classic" {
			// Classic ripup is stuck: negotiation sometimes finds a way.
			r.negotiate(c)
			r.fillGaps(c, false)
		}
		if r.unrouted() >= before {
			break // no progress: optimizing again won't help
		}
		for _, p := range r.params.Passes {
			if p.Active && strings.HasPrefix(strings.ToLower(p.Name), "optimize") {
				r.optimize(p.Name)
			}
		}
	}
	if r.strat.PourRepair && !r.stopped() {
		r.pourRepair()
	}
	r.stats.End = time.Now()
	if r.stopped() {
		r.stats.Summary = Summary{Strategy: st.Name, Cancelled: true, Unrouted: -1, Time: r.stats.End.Sub(r.stats.Start)}
		r.release()
		return r, nil
	}
	for _, c := range r.conns {
		if r.pieceOf(c.a) != r.pieceOf(c.b) {
			r.failed = append(r.failed, c.id())
		}
	}
	r.stats.Summary = Summary{Strategy: st.Name, Unrouted: r.realUnrouted(), Vias: r.vias(), Length: r.length(),
		FirstFailed: r.firstFailed, Time: r.stats.End.Sub(r.stats.Start)}
	if ripDebug {
		fmt.Printf("unrouted: router %d, airwires %d\n", r.unrouted(), r.stats.Summary.Unrouted)
		for s := range r.selected {
			if r.pieces(s) > 1 {
				fmt.Printf("    %s %d pieces\n", s.src.Name, r.pieces(s))
			}
		}
	}
	if !keepGrids {
		r.release()
	}
	return r, nil
}

// keepGrids keeps a finished run's grids (tests that inspect them).
var keepGrids bool

// release drops the grids once a variant is done (writing its routes out
// needs only the routes): with all variants in one process, they are most
// of the memory.
func (r *router) release() {
	r.ss, r.hist, r.vhist = nil, nil, nil
	r.nearPad, r.nearSmd, r.inPoly, r.vdrill, r.vdrillFixed = nil, nil, nil, nil, nil
	r.padAlong, r.padOf = nil, nil
	for _, c := range r.classes {
		c.fixed, c.route, c.vfixed, c.vroute, c.exact = nil, nil, nil, nil, nil
	}
}

// Summary is the outcome of one strategy.
type Summary struct {
	Strategy    string
	Unrouted    int
	Vias        int
	Length      float64 // mm of track
	FirstFailed int     // connections the Route pass could not route before ripup
	Attempt     int     // the attempt kept: 0 the first, k the k-th retry (Strategy.Retries)
	Cancelled   bool    // called off because other variants finished first
	Time        time.Duration
}

func (s Summary) String() string {
	if s.Cancelled {
		return fmt.Sprintf("%-24s cancelled after %.1fs", s.Strategy, s.Time.Seconds())
	}
	return fmt.Sprintf("%-24s unrouted %3d  vias %4d  length %8.1f  first-failed %3d  %6.1fs",
		s.Strategy, s.Unrouted, s.Vias, s.Length, s.FirstFailed, s.Time.Seconds())
}

func (s *Stats) better(o *Stats) bool {
	a, b := s.Summary, o.Summary
	if a.Cancelled != b.Cancelled {
		return !a.Cancelled
	}
	if a.Unrouted != b.Unrouted {
		return a.Unrouted < b.Unrouted
	}
	if a.Vias != b.Vias {
		return a.Vias < b.Vias
	}
	return a.Length < b.Length
}

// length is the length of all routed track.
func (r *router) length() float64 {
	l := 0.0
	for _, rt := range r.routes {
		segs, _ := r.geometry(rt)
		for _, sg := range segs {
			l += sg.a.Dist(sg.b)
		}
	}
	return l
}

// countPredefined counts connections the board's own wires already make
// (none of the airwires); Eagle reports them separately.
func (r *router) countPredefined() int {
	n := 0
	for s := range r.selected {
		tc, _ := r.comps(s)
		roots := map[int]bool{}
		for _, c := range tc {
			roots[c] = true
		}
		pads := 0
		for _, t := range s.terms {
			if t.pad {
				pads++
			}
		}
		if pads > 0 {
			n += max(0, pads-len(roots))
		}
	}
	return n
}

// comps groups a signal's terminals and routes into connected pieces.
func (r *router) comps(s *signal) ([]int, map[*route]int) {
	if s.compsOK {
		return s.tcomp, s.rcomp
	}
	s.tcomp, s.rcomp = r.computeComps(s)
	s.compsOK = true
	return s.tcomp, s.rcomp
}

func (r *router) computeComps(s *signal) ([]int, map[*route]int) {
	nt := len(s.terms)
	parent := make([]int, nt+len(s.routes))
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) { parent[find(a)] = find(b) }
	idx := map[*route]int{}
	for i, rt := range s.routes {
		idx[rt] = nt + i
	}
	for i := range s.terms {
		union(i, s.termRoot(i))
	}
	for i, rt := range s.routes {
		for _, e := range rt.ends {
			if e.t != nil {
				union(nt+i, e.t.index)
			} else if j, ok := idx[e.r]; ok {
				union(nt+i, j)
			}
		}
	}
	tc := make([]int, nt)
	for i := range tc {
		tc[i] = find(i)
	}
	rc := map[*route]int{}
	for i, rt := range s.routes {
		rc[rt] = find(nt + i)
	}
	return tc, rc
}

// unrouted counts the connections still missing in the selected signals.
func (r *router) unrouted() int {
	n := 0
	for s := range r.selected {
		n += r.pieces(s) - 1
	}
	return n
}

// pieces counts the separate pieces of a signal that hold a contact.
func (r *router) pieces(s *signal) int {
	tc, _ := r.comps(s)
	roots := map[int]bool{}
	for i, t := range s.terms {
		if t.pad || r.strat.StrayPieces {
			roots[tc[i]] = true
		}
	}
	return max(1, len(roots))
}

func (r *router) vias() int {
	n := 0
	for _, rt := range r.routes {
		for i := 1; i < len(rt.path); i++ {
			if rt.path[i].cell == rt.path[i-1].cell && rt.path[i].li != rt.path[i-1].li {
				n++
			}
		}
	}
	return n
}

// topHalfGrid tells whether Eagle's TopRouter variant routes a board on
// half the pitch (every signal of net class 0), not a quarter.
func topHalfGrid(b *eagle.Board) bool {
	return b.Signals == nil || !slices.ContainsFunc(b.Signals.Signals, func(s *eagle.Signal) bool { return s.Class != 0 })
}

// routePass tells whether the router's passes include an active Route
// pass (not so with the TopRouter or Busses pass alone, which always
// leaves connections).
func (r *router) routePass() bool {
	for _, p := range r.params.Passes {
		if p.Active && strings.EqualFold(p.Name, "Route") {
			return true
		}
	}
	return false
}

// connect searches a route for a signal from one piece (from) to another
// (to; -1 for any other piece that holds a contact) and returns it,
// unlaid; a soft search may cross other signals' routes.
func (r *router) connect(s *signal, from, to int, c *costs, soft bool, maxCost int32) *route {
	tc, rc := r.comps(s)
	hasPad := map[int]bool{}
	for i, t := range s.terms {
		if t.pad {
			hasPad[tc[i]] = true
		}
	}
	isGoal := func(cp int) bool {
		if cp == from {
			return false
		}
		if to >= 0 {
			return cp == to
		}
		return hasPad[cp] || r.strat.StrayPieces
	}
	n := r.g.cells()
	q := &query{s: s, c: c, soft: soft, maxCost: maxCost}
	for li := range r.layers {
		if c.off != nil && c.off[li] {
			continue
		}
		// With PadCentre a pad is entered at one cell: its centre's, or
		// where that cell is closed (a fine-pitch SMD's centre lies in its
		// neighbours' clearance zone), the open cell of its copper nearest
		// the centre.
		var centre map[*term]int
		if (r.strat.PadCentre || r.strat.PadCentreTH) && !(r.inBusses && r.strat.PadCentreNoBus) {
			centre = map[*term]int{}
			best := map[*term]float64{}
			for cell, a := range s.tcover[li] {
				if !a.t.pad || r.strat.PadCentreTH && !r.strat.PadCentre && !a.t.through {
					continue
				}
				if hard, _ := r.blocked(q, li, cell); hard {
					continue
				}
				d := r.g.pt(cell).Dist(a.t.at)
				if b, ok := best[a.t]; !ok || d < b || d == b && cell < centre[a.t] {
					best[a.t], centre[a.t] = d, cell
				}
			}
		}
		for cell, a := range s.tcover[li] {
			cp := tc[a.t.index]
			if centre != nil {
				// Eagle's tracks start and end at the pad's centre, not
				// anywhere on its copper.
				// With PadCentreStart only where the search starts: it
				// may end anywhere on a pad (a stub joins the centre).
				if c, ok := centre[a.t]; ok && c != cell && (!r.strat.PadCentreStart || cp == from || a.t == r.busFrom) {
					continue
				}
			}
			if a.stub && r.strat.StubClear && !r.stubClear(q, li, cell, a) {
				continue
			}
			if r.busTo != nil {
				if a.t == r.busFrom {
					q.starts = append(q.starts, li*n+cell)
				} else if a.t == r.busTo {
					q.goals = append(q.goals, li*n+cell)
				}
				continue
			}
			if (r.strat.StartTie || r.strat.StartCost) && a.t.pad && (cp == from || isGoal(cp)) {
				if q.off == nil {
					q.off = map[int]uint8{}
				}
				p := r.g.pt(cell)
				dx, dy := math.Abs(p.X-a.t.at.X)/r.g.step, math.Abs(p.Y-a.t.at.Y)/r.g.step
				q.off[li*n+cell] = uint8(min(255, math.Round(min(dx, dy))))
				if r.strat.StartCost {
					if q.offCost == nil {
						q.offCost = map[int]int32{}
					}
					// The steps from the pad's centre along the grid lines.
					q.offCost[li*n+cell] = int32(math.Round(dx)+math.Round(dy)) * c.orth
				}
			}
			if cp == from {
				q.starts = append(q.starts, li*n+cell)
				if r.strat.WireStartVia && a.t.layer != 0 && !a.stub {
					// At a wire's end a via may come first: the junction
					// of a top and a bottom wire whose via RIPUP took
					// (Eagle puts it back on the spot).
					if q.trackStarts == nil {
						q.trackStarts = map[int]bool{}
					}
					q.trackStarts[li*n+cell] = true
				}
			} else if isGoal(cp) {
				q.goals = append(q.goals, li*n+cell)
			}
		}
		for cell, rt := range s.rcover[li] {
			cp := rc[rt]
			if r.busTo != nil {
				break
			}
			if rt.free != nil {
				// A gridless track's cells are near its copper, not on
				// it: nothing tees onto it there (its ends are pads).
				continue
			}
			if cp == from {
				q.starts = append(q.starts, li*n+cell)
				if r.strat.StartVia {
					if q.trackStarts == nil {
						q.trackStarts = map[int]bool{}
					}
					q.trackStarts[li*n+cell] = true
				}
			} else if isGoal(cp) {
				q.goals = append(q.goals, li*n+cell)
			}
		}
	}
	if len(q.starts) == 0 || len(q.goals) == 0 {
		return nil
	}
	sort.Ints(q.starts)
	sort.Ints(q.goals)
	back := r.strat.SearchBack && q.trackStarts == nil && r.busTo == nil
	if back {
		q.starts, q.goals = q.goals, q.starts
	}
	path := r.search(q)
	if back {
		q.starts, q.goals = q.goals, q.starts
		slices.Reverse(path)
	}
	if path == nil {
		// Whether the search could not even start: every start cell
		// blocked for good (see Strategy.DeadPieces).
		r.noStart = true
		for _, sc := range q.starts {
			if h, _ := r.blocked(q, sc/n, sc%n); !h {
				r.noStart = false
				break
			}
		}
		if ripDebug {
			open := 0
			for _, sc := range q.starts {
				if h, _ := r.blocked(q, sc/n, sc%n); !h {
					open++
				}
			}
			gopen := 0
			for _, gc := range q.goals {
				if h, _ := r.blocked(q, gc/n, gc%n); !h {
					gopen++
				}
			}
			fmt.Printf("search failed (soft %v): %s starts %d (%d free) goals %d (%d free)\n", soft, s.src.Name, len(q.starts), open, len(q.goals), gopen)
			for _, sc := range q.starts {
				li, cell := sc/n, sc%n
				z := s.class.fixed[li]
				fmt.Printf("    start L%d cell %v fixed owners %v (sig %d) route owners %v locked %v\n", li, r.g.pt(cell), z.owners(cell), s.id, s.class.route[li].owners(cell), r.lockedIn(s.class.route[li], cell))
				if len(q.starts) <= 4 {
					// Where a lone start (a pad's centre) can go next.
					x, y := r.g.xy(cell)
					for k := 0; k < 8; k++ {
						nx, ny := x+dirX[k], y+dirY[k]
						if !r.g.inside(nx, ny) {
							continue
						}
						nc := r.g.index(nx, ny)
						hard, _ := r.blocked(q, li, nc)
						fmt.Printf("      dir %d %v: blocked %v fixed owners %v route owners %v\n", k, r.g.pt(nc), hard, z.owners(nc), s.class.route[li].owners(nc))
					}
				}
			}
			for _, gc := range q.goals {
				if len(q.goals) > 4 {
					break
				}
				li, cell := gc/n, gc%n
				x, y := r.g.xy(cell)
				for k := 0; k < 8; k++ {
					nx, ny := x+dirX[k], y+dirY[k]
					if !r.g.inside(nx, ny) {
						continue
					}
					nc := r.g.index(nx, ny)
					hard, _ := r.blocked(q, li, nc)
					fmt.Printf("    goal L%d %v dir %d %v: blocked %v fixed owners %v\n", li, r.g.pt(cell), k, r.g.pt(nc), hard, s.class.fixed[li].owners(nc))
				}
			}
		}
		return nil
	}
	if r.strat.PadCentreExtend {
		path = r.toCentre(q, path, false)
		path = r.toCentre(q, path, true)
	}
	rt := &route{sig: s, path: path}
	endAt := func(st step, want func(int) bool) endRef {
		if a, ok := s.tcover[st.li][st.cell]; ok && r.busTo != nil && (a.t == r.busTo || a.t == r.busFrom) {
			// A search between two given terminals (Busses' pad to pad,
			// pourRepair) ends on them even when they are one piece.
			return endRef{t: a.t, at: a.at, stub: a.stub}
		}
		if a, ok := s.tcover[st.li][st.cell]; ok && want(tc[a.t.index]) {
			return endRef{t: a.t, at: a.at, stub: a.stub}
		}
		if o, ok := s.rcover[st.li][st.cell]; ok && want(rc[o]) {
			return endRef{r: o, at: r.g.pt(st.cell)}
		}
		return endRef{at: r.g.pt(st.cell)}
	}
	rt.ends[0] = endAt(path[0], isGoal)
	rt.ends[1] = endAt(path[len(path)-1], func(cp int) bool { return cp == from })
	return rt
}

// stubClear tells whether the stub from a pad cell to the pad's origin,
// laid at the track's width, keeps clear of other signals' tracks and of
// restrict areas and the board's edge (not holes): the search checks
// only the cells it steps on, and a wide track's stub reaches past them
// (a wide-class GND track into a small pad beside a VCC track, or a pad
// half in a top restrict area, which Eagle enters on the bottom). Other
// signals' pads don't count: Eagle's tracks enter a solder jumper's pad
// however close its other pad is. The board's edge does (on one board
// Eagle leaves the connections whose wide tracks would end on pads
// near the edge open in every variant).
func (r *router) stubClear(q *query, li, cell int, a anchor) bool {
	from, at := r.g.pt(cell), a.at
	n := int(math.Ceil(from.Dist(at)/(r.g.step/4))) + 1
	// Against other signals' tracks, where the stub's copper stays within
	// the pad's, the pad keeps the clearance already: only the points where
	// it is wider count.
	var within geom.Shape
	empty := true
	if a.t.pad {
		if r.shrunk == nil {
			r.shrunk, r.shrunkEmpty = map[*term]geom.Shape{}, map[*term]bool{}
		}
		sh, ok := r.shrunk[a.t]
		if !ok {
			// A hair less than half the width: a track as wide as the
			// pad keeps a line within it (1.27 mm GND into
			// 1.27 mm pads by the board's edge).
			sh = poly.Offset(a.t.shape, -q.s.class.width/2+0.001)
			r.shrunk[a.t] = sh
			// The area once per pad: it is a union, and stubClear runs
			// for every start cell of every search (minutes on a fine
			// grid otherwise).
			r.shrunkEmpty[a.t] = len(sh) == 0 || poly.Area(sh) < 1e-9
		}
		within, empty = sh, r.shrunkEmpty[a.t]
	}
	var all, pts []geom.Pt
	for i := 1; i <= n; i++ {
		f := float64(i) / float64(n)
		p := geom.Pt{X: from.X + (at.X-from.X)*f, Y: from.Y + (at.Y-from.Y)*f}
		all = append(all, p)
		// pts count only where the shrunk pad has no area (below), and
		// then rarely lie in it: no point testing them otherwise
		// (poly.Contains is slow here).
		if empty && (len(within) == 0 || !poly.Contains(within, p)) {
			pts = append(pts, p)
		}
	}
	// Other signals' tracks, where the track is wider than the pad (no
	// point of the stub within it). Their zones are cells: a point counts
	// as in one only with all four cells around it in, as a point near a
	// zone's edge would otherwise round onto it (0.356 mm
	// tracks into 0.305 mm wide SMDs).
	if empty {
		z := q.s.class.route[li]
		for _, p := range pts {
			if r.inZone(z, q.s.id, p) {
				return false
			}
		}
	}
	// Restrict areas and the board's edge, along the whole stub: a wire
	// counts there even within its pad (Eagle's result keeps its
	// wires out of the restrict area its pads reach into). The fixed zones'
	// cells don't tell their owners apart where they overlap; their
	// polygons do.
	cl := q.s.class
	if li >= len(cl.exact) {
		return true
	}
	ix := cl.exact[li]
	seg := geom.EmptyRect().Extend(from).Extend(at)
	clear := true
	bucketsOf(seg, func(k [2]int) {
		for _, m := range ix.buckets[k] {
			e := &ix.shapes[m]
			if !clear || e.owner != restricted && e.owner != edge || !e.bounds.Overlaps(seg) {
				continue
			}
			for _, p := range all {
				if poly.Contains(e.shape, p) {
					clear = false
					return
				}
			}
		}
	})
	return clear
}

// inZone tells whether a point lies in other signals' zones on all four
// cells around it.
func (r *router) inZone(z *zones, sig int32, p geom.Pt) bool {
	fx := (p.X - r.g.origin.X) / r.g.step
	fy := (p.Y - r.g.origin.Y) / r.g.step
	x0, y0 := int(math.Floor(fx+1e-9)), int(math.Floor(fy+1e-9))
	for _, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
		x, y := x0+d[0], y0+d[1]
		if math.Abs(fx-float64(x0)) < 1e-9 && d[0] == 1 || math.Abs(fy-float64(y0)) < 1e-9 && d[1] == 1 {
			continue // on a cell line: that cell alone
		}
		if !r.g.inside(x, y) || !z.blocks(r.g.index(x, y), sig) {
			return false
		}
	}
	return true
}

// toCentre runs a path's first (last: its final) step on along its pad's
// copper to the open cell nearest the pad's centre, a step at a time
// straight or at 45 degrees toward it (Strategy.PadCentreExtend).
func (r *router) toCentre(q *query, path []step, last bool) []step {
	s := q.s
	e := path[0]
	if last {
		e = path[len(path)-1]
	}
	a, ok := s.tcover[e.li][e.cell]
	if !ok || !a.t.pad {
		return path
	}
	mine := func(cell int) bool {
		b, ok := s.tcover[e.li][cell]
		if !ok || b.t != a.t {
			return false
		}
		hard, _ := r.blocked(q, e.li, cell)
		return !hard
	}
	goal, best := e.cell, r.g.pt(e.cell).Dist(a.t.at)
	clear := func(cell int) bool {
		b := s.tcover[e.li][cell]
		return !b.stub || !r.strat.StubClear || r.stubClear(q, e.li, cell, b)
	}
	for cell, b := range s.tcover[e.li] {
		if b.t != a.t {
			continue
		}
		if d := r.g.pt(cell).Dist(a.t.at); d < best-1e-9 && mine(cell) && clear(cell) {
			goal, best = cell, d
		}
	}
	var ext []step
	cur := e.cell
	gx, gy := r.g.xy(goal)
	for cur != goal {
		x, y := r.g.xy(cur)
		dx, dy := sign(gx-x), sign(gy-y)
		next := -1
		for _, d := range [][2]int{{dx, dy}, {dx, 0}, {0, dy}} {
			if d == [2]int{0, 0} || !r.g.inside(x+d[0], y+d[1]) {
				continue
			}
			if c := r.g.index(x+d[0], y+d[1]); mine(c) {
				next = c
				break
			}
		}
		if next < 0 {
			break // the rest is a stub on the pad's copper
		}
		cur = next
		ext = append(ext, step{e.li, cur})
	}
	if len(ext) == 0 {
		return path
	}
	out := make([]step, 0, len(path)+len(ext))
	if last {
		out = append(append(out, path...), ext...)
	} else {
		for i := len(ext) - 1; i >= 0; i-- {
			out = append(out, ext[i])
		}
		out = append(out, path...)
	}
	return out
}

type seg struct {
	li   int
	a, b geom.Pt
}

// geometry returns a route's straight runs and vias.
func (r *router) geometry(rt *route) ([]seg, []geom.Pt) {
	var segs []seg
	if rt.free != nil {
		for i := 1; i < len(rt.free); i++ {
			segs = append(segs, seg{rt.path[0].li, rt.free[i-1], rt.free[i]})
		}
		return segs, nil
	}
	var vias []geom.Pt
	p := rt.path
	start := 0
	for i := 1; i <= len(p); i++ {
		if i < len(p) && p[i].li == p[start].li {
			continue
		}
		// Run p[start:i] on one layer: a segment per direction.
		li := p[start].li
		a := start
		for k := start + 1; k < i; k++ {
			// The step before against the step after (not the run's
			// start against it: that would cut every straight run after two
			// steps, four times Eagle's number of wires).
			if k+1 < i && sameDir(r, p[k-1].cell, p[k].cell, p[k+1].cell) {
				continue
			}
			segs = append(segs, seg{li, r.g.pt(p[a].cell), r.g.pt(p[k].cell)})
			a = k
		}
		if i < len(p) {
			vias = append(vias, r.g.pt(p[i].cell))
		}
		start = i
	}
	for k, e := range rt.ends {
		st := p[0]
		if k == 1 {
			st = p[len(p)-1]
		}
		if e.stub {
			segs = append(segs, seg{st.li, r.g.pt(st.cell), e.at})
		}
	}
	return segs, vias
}

func sameDir(r *router, a, b, c int) bool {
	ax, ay := r.g.xy(a)
	bx, by := r.g.xy(b)
	cx, cy := r.g.xy(c)
	return bx-ax == cx-bx && by-ay == cy-by
}

// lay puts a route on the board: its clearance zones and cover cells.
func (r *router) lay(rt *route) {
	if r.txn != nil {
		*r.txn = append(*r.txn, txOp{rt, true})
	}
	if !r.keepZones {
		r.zonesFor(rt, true)
	} else {
		r.drillZones(rt, true)
	}
	s := rt.sig
	s.routes = append(s.routes, rt)
	s.compsOK = false
	r.routes = append(r.routes, rt)
	rt.laid = true
	r.coverRoute(rt)
	r.publish(false)
}

func (r *router) coverRoute(rt *route) {
	s := rt.sig
	for i, st := range rt.path {
		s.rcover[st.li][st.cell] = rt
		if i > 0 && rt.path[i-1].cell == st.cell {
			for li := range r.layers {
				s.rcover[li][st.cell] = rt
			}
		}
	}
}

// unlay takes a route off the board.
func (r *router) unlay(rt *route) {
	if r.txn != nil {
		*r.txn = append(*r.txn, txOp{rt, false})
	}
	if !r.keepZones {
		r.zonesFor(rt, false)
	} else {
		r.drillZones(rt, false)
	}
	s := rt.sig
	s.routes = without(s.routes, rt)
	s.compsOK = false
	r.routes = without(r.routes, rt)
	rt.laid = false
	for li := range r.layers {
		s.rcover[li] = map[int]*route{}
	}
	for _, o := range s.routes {
		r.coverRoute(o)
	}
}

func without(rs []*route, x *route) []*route {
	for i, o := range rs {
		if o == x {
			return append(rs[:i:i], rs[i+1:]...)
		}
	}
	return rs
}

// zonesFor adds or removes the clearance zones of a route's copper for
// every class.
func (r *router) zonesFor(rt *route, add bool) {
	r.drillZones(rt, add)
	r.classZones(rt, add)
}

// drillZones adds or removes the drill zones of a route's vias (see
// ownViaClash).
func (r *router) drillZones(rt *route, add bool) {
	_, vias := r.geometry(rt)
	for _, v := range vias {
		r.g.capsule(v, v, r.maxDrill+r.mdDrill-1e-4, func(i int) {
			if add {
				r.vdrill[i]++
			} else {
				r.vdrill[i]--
			}
		})
	}
}

// noKeepZones turns optimizeSweep's keeping of zones off (to check that the
// results are the same).
var noKeepZones = os.Getenv("BEAGLE_NOKEEPZONES") != ""

// sameCopper tells whether two routes of a signal lay the same copper
// (the same runs in the same order and the same vias, in the same class).
func (r *router) sameCopper(a, b *route) bool {
	if a.sig != b.sig || a.class() != b.class() || a.free != nil || b.free != nil {
		return false
	}
	sa, va := r.geometry(a)
	sb, vb := r.geometry(b)
	return slices.Equal(sa, sb) && slices.Equal(va, vb)
}

// classZones adds or removes the clearance zones of a route's copper for
// every class.
func (r *router) classZones(rt *route, add bool) {
	s := rt.sig
	rc := rt.class()
	w, dia, num := rc.width, rc.dia, rc.number
	segs, vias := r.geometry(rt)
	nl := len(r.layers)
	for _, c := range r.classes {
		op := func(z *zones) func(int, int) {
			if add {
				return func(i0, i1 int) { z.addRun(i0, i1, s.id) }
			}
			return func(i0, i1 int) { z.removeRun(i0, i1, s.id) }
		}
		// Zones are a little smaller than exact, so that a track exactly
		// at the clearance stays legal.
		track := func(a, b geom.Pt, rad float64, li int) {
			r.g.capsuleRuns(a, b, rad-1e-4, op(c.route[li]))
			r.mg.capsuleRuns(a, b, rad-1e-4, op(c.route[nl+li]))
		}
		for _, sg := range segs {
			track(sg.a, sg.b, w/2+r.gap(c, "wire", "wire", num)+c.width/2, sg.li)
			r.g.capsuleRuns(sg.a, sg.b, w/2+r.gap(c, "via", "wire", num)+c.dia/2-1e-4, op(c.vroute))
		}
		for _, v := range vias {
			for li := range r.layers {
				track(v, v, dia/2+r.gap(c, "wire", "via", num)+c.width/2, li)
			}
			// Vias keep their copper apart, and their drills mdDrill apart.
			vv := math.Max(dia/2+r.gap(c, "via", "via", num)+c.dia/2, rc.drill/2+r.rules.Get("mdDrill").MM()+c.drill/2)
			r.g.capsuleRuns(v, v, vv-1e-4, op(c.vroute))
		}
	}
}

// pieceOf returns the piece of a signal holding a terminal.
func (r *router) pieceOf(t *term) int {
	tc, _ := r.comps(t.sig)
	return tc[t.index]
}

// busses is the Busses pass, as Eagle 9.6.1's behaves (seen with
// tools/eaglepass.py): connections of net class 0 whose ends line up in x
// or in y, without vias, on the layers whose preferred direction is the
// same (| for vertical, - for horizontal); a track may jog around what is
// in the way. Or the TopRouter pass (top): connections of all classes
// without vias, with detours.
func (r *router) busses(pass string, top bool) {
	c := r.costsFor(pass)
	c.vias = false
	r.inBusses = true
	defer func() { r.inBusses = false }()
	if r.strat.BusCellAxis && r.strat.CellState && !r.strat.CellAxis {
		// The exact search for this pass only: one state per cell gives
		// paths a turn or two dearer, a step off the pad's line, and a bus
		// of headers at half their pitch then has no room for the next
		// track.
		r.strat.CellAxis = true
		r.initSearch()
		defer func() { r.strat.CellAxis = false; r.initSearch() }()
	}
	if beforeBusses != nil {
		beforeBusses(r)
	}
	// The layers for connections lining up vertically and horizontally,
	// and (short) horizontally but near the pads.
	var vert, horiz, short []bool
	anyHoriz := false
	if !top {
		vert, horiz = make([]bool, len(r.layers)), make([]bool, len(r.layers))
		for li := range r.layers {
			vert[li], horiz[li] = r.pref[li] != '|', r.pref[li] != '-'
			anyHoriz = anyHoriz || r.pref[li] == '-'
		}
		short = vert
	}
	tol := r.g.step / 2
	cands := r.conns
	if !top && r.strat.BusPairs {
		tol = 1e-3
		cands = r.busPairs(tol)
	}
	if top && r.strat.TopWhole {
		r.topWhole(c, cands)
		return
	}
	beaters, lowlow := map[*connection][]*connection{}, map[*connection][]*connection{}
	if !top && r.strat.BusPairs && r.strat.BusCorner {
		cands, beaters, lowlow = busCorner(cands, tol)
	}
	busRoute := map[*connection]*route{}
	one := func(cn *connection) bool {
		if r.stopped() {
			return false
		}
		if !top && cn.sig.class.number != 0 {
			return false
		}
		if !top {
			switch {
			case r.lineUp(cn.a, cn.b, tol, true):
				c.off = vert
				if r.strat.BusShortVert && anyHoriz && cn.a.through && cn.b.through {
					ha, hb := cn.a.shape.Bounds(), cn.b.shape.Bounds()
					if math.Abs(cn.a.at.Y-cn.b.at.Y) <= 1.5*(ha.Max.Y-ha.Min.Y+hb.Max.Y-hb.Min.Y) {
						c.off = horiz
					}
				}
			case r.lineUp(cn.a, cn.b, tol, false):
				c.off = horiz
				if r.strat.BusPairs {
					// Eagle (tools/arboard.py busshort): a horizontal
					// candidate needs a "-" layer, and goes there only
					// when longer than three pad widths; a shorter one
					// goes on a "|" layer. Through pads only: SMD pairs
					// go on a "-" layer however short (bussmd).
					wa, wb := cn.a.shape.Bounds(), cn.b.shape.Bounds()
					if !anyHoriz {
						return false
					}
					if r.strat.BusMixedShort && cn.a.through != cn.b.through {
						// A through pad and an SMD: three of the pad's
						// widths (a module's pins, 1.1 mm, on
						// the "|" layer; a 5.5 mm pair to a
						// 1.6 mm pad not laid).
						if !cn.a.through {
							wa = wb
						}
						wb = wa
					}
					da, db := wa.Max.X-wa.Min.X, wb.Max.X-wb.Min.X
					if r.strat.BusShortMinDim {
						// A pad's diameter, not its length
						// (a long pad lying along the pair, 6.35 mm to a
						// round one, goes on the "-" layer).
						da, db = min(da, wa.Max.Y-wa.Min.Y), min(db, wb.Max.Y-wb.Min.Y)
					}
					if (cn.a.through || cn.b.through) && (cn.a.through == cn.b.through || r.strat.BusMixedShort) && math.Abs(cn.a.at.X-cn.b.at.X) <= 1.5*(da+db) {
						c.off = short
					}
					if r.strat.BusSmdShort && cn.a.smd != 0 && cn.a.smd == cn.b.smd {
						// Two SMDs on one layer that is not "-": the pair goes on
						// that layer when its centres lie at most 0.75 of the
						// pads' widths along it apart (the gap a quarter of
						// them), as Eagle's (TestBussesSmdShort).
						ra, rb := cn.a.shape.Bounds(), cn.b.shape.Bounds()
						w := ra.Max.X - ra.Min.X + rb.Max.X - rb.Min.X
						if li, ok := r.layerIdx[cn.a.smd]; ok && r.pref[li] != '-' && math.Abs(cn.a.at.X-cn.b.at.X) <= 0.75*w+1e-6 {
							c.off = short
						}
					}
				}
			default:
				return false
			}
		}
		pa, pb := r.pieceOf(cn.a), r.pieceOf(cn.b)
		if pa == pb {
			return false
		}
		dx := math.Abs(cn.a.at.X-cn.b.at.X) / r.g.step
		dy := math.Abs(cn.a.at.Y-cn.b.at.Y) / r.g.step
		lo, hi := math.Min(dx, dy), math.Max(dx, dy)
		straight := float64(c.orth+c.base[0])*(hi-lo) + float64(c.diag+c.base[0])*lo
		if !top && r.strat.BusStraightCost {
			straight = float64(r.straightCost(c, cn.a.at, cn.b.at))
		}
		factor := r.strat.BusFactor
		if top {
			factor = r.strat.TopFactor
		}
		limit := int32(straight*factor) + 4*c.orth
		c.corr = nil
		if !top && r.strat.BusCorridor > 0 {
			// Eagle (tools/arboard.py busdev*): a track goes up to
			// about 3.2 mm aside of the line, whatever the grid, the pads
			// or the length; within that, detours cost little.
			ia, ib := r.g.nearest(cn.a.at), r.g.nearest(cn.b.at)
			ax, ay := r.g.xy(ia)
			bx, by := r.g.xy(ib)
			w := int(r.strat.BusCorridor / r.g.step)
			cr := [4]int{min(ax, bx), min(ay, by), max(ax, bx), max(ay, by)}
			c.lineCost = int32(r.strat.BusLine * float64(c.orth))
			c.lineSide = r.strat.BusSide
			if ax == bx {
				cr[0], cr[2] = ax-w, ax+w
				c.line, c.lineV = ax, true
			} else {
				cr[1], cr[3] = ay-w, ay+w
				c.line, c.lineV = ay, false
			}
			c.corr, limit = &cr, 0
		}
		if r.strat.BusPadToPad || r.strat.BusCorner {
			// (BusCorner takes tracks up again: each runs pad to pad)
			r.busFrom, r.busTo = cn.b, cn.a
		}
		rt := r.connect(cn.sig, pb, pa, c, false, limit)
		if rt == nil && r.strat.BusBothWays {
			rt = r.connect(cn.sig, pa, pb, c, false, limit)
		}
		r.busFrom, r.busTo = nil, nil
		if busDebug {
			fmt.Printf("busses %s %.2f,%.2f - %.2f,%.2f len %.2f laid %v\n", cn.sig.src.Name, cn.a.at.X, cn.a.at.Y, cn.b.at.X, cn.b.at.Y, cn.length, rt != nil)
		}
		if rt != nil {
			r.lay(rt)
			busRoute[cn] = rt
		}
		return rt != nil
	}
	// BusCorner: pairs in their order; one with a longer pair across it
	// already laid is not laid; a pair laid takes up the shorter ones across
	// it laid before, and, with the other pair from the same left and lower
	// end laid before, is taken up with it.
	beats := map[*connection][]*connection{}
	for q, ps := range beaters {
		for _, p := range ps {
			beats[p] = append(beats[p], q)
		}
	}
	laid := map[*connection]bool{}
	for _, cn := range cands {
		if r.stopped() {
			return
		}
		skip := false
		for _, p := range beaters[cn] {
			skip = skip || laid[p]
		}
		if skip || !one(cn) {
			continue
		}
		laid[cn] = true
		for _, q := range beats[cn] {
			if laid[q] {
				r.unlay(busRoute[q])
				laid[q] = false
			}
		}
		for _, q := range lowlow[cn] {
			if laid[q] && laid[cn] {
				r.unlay(busRoute[q])
				r.unlay(busRoute[cn])
				laid[q], laid[cn] = false, false
			}
		}
	}
}

// busDebug (BEAGLE_BUSDEBUG=1) lists each Busses candidate and whether it
// was laid.
var busDebug = os.Getenv("BEAGLE_BUSDEBUG") != ""

// topWhole is the TopRouter pass with Strategy.TopWhole: as Eagle's (with
// rare exceptions), a signal is laid whole or not
// at all. Signals
// go in the order of Strategy.TopOrder; a connection that finds no path
// within TopFactor takes the signal's tracks of this pass up again.
func (r *router) topWhole(c *costs, cands []*connection) {
	if r.strat.TopDiag > 0 {
		// Eagle's TopRouter tracks run mostly across and along, with short
		// slanted jogs: a diagonal step costs more.
		dir := make([][8]int32, len(c.dir))
		for li, d := range c.dir {
			for k := 1; k < 8; k += 2 {
				d[k] += int32(r.strat.TopDiag * float64(c.orth))
			}
			dir[li] = d
		}
		c.dir = dir
	}
	if r.strat.TopNarrow {
		// Eagle's TopRouter lays every signal at net class 0's width and
		// clearance, those of wider classes too; the Route pass lays them at
		// their own (unfree).
		c0 := r.classFor(0)
		saved := map[*signal]*wclass{}
		for s := range r.selected {
			saved[s] = s.class
			s.class = c0
		}
		// The pads shrunk by half the track's width (stubClear) are kept
		// per terminal: dropped here for the other width, and again after.
		r.topCls, r.shrunk, r.shrunkEmpty = c0, nil, nil
		defer func() {
			for s, c := range saved {
				s.class = c
			}
			r.topCls, r.shrunk, r.shrunkEmpty = nil, nil, nil
		}()
	}
	if r.strat.TopFree {
		r.topIx = &topIndex{buckets: map[[2]int][]int{}}
		r.topReach = 0
		for _, a := range r.classes {
			for _, b := range r.classes {
				r.topReach = max(r.topReach, a.width/2+r.gap(a, "wire", "wire", b.number)+b.width/2)
			}
		}
		defer func() { r.topIx = nil }()
	}
	var order []*signal
	of := map[*signal][]*connection{}
	length := map[*signal]float64{}
	for _, cn := range cands {
		if of[cn.sig] == nil {
			order = append(order, cn.sig)
		}
		of[cn.sig] = append(of[cn.sig], cn)
		length[cn.sig] += cn.length
	}
	key := map[*signal]float64{}
	for _, s := range order {
		bb := geom.EmptyRect()
		longest, manh := 0.0, 0.0
		for _, cn := range of[s] {
			bb = bb.Union(geom.Rect{Min: cn.a.at, Max: cn.a.at}).Union(geom.Rect{Min: cn.b.at, Max: cn.b.at})
			longest = max(longest, cn.length)
			manh += math.Abs(cn.a.at.X-cn.b.at.X) + math.Abs(cn.a.at.Y-cn.b.at.Y)
		}
		switch r.strat.TopOrder {
		case "bbox":
			key[s] = bb.Max.X - bb.Min.X + bb.Max.Y - bb.Min.Y
		case "longest":
			key[s] = longest
		case "manhattan":
			key[s] = manh
		case "area":
			key[s] = (bb.Max.X - bb.Min.X) * (bb.Max.Y - bb.Min.Y)
		case "mix":
			key[s] = bb.Max.X - bb.Min.X + bb.Max.Y - bb.Min.Y + 0.25*length[s] + 3*float64(len(of[s]))
		}
	}
	switch r.strat.TopOrder {
	case "bbox", "longest", "manhattan", "area", "mix":
		sort.SliceStable(order, func(i, j int) bool { return key[order[i]] < key[order[j]] })
	case "length":
		sort.SliceStable(order, func(i, j int) bool { return length[order[i]] < length[order[j]] })
	case "class", "classnum":
		// The classes that need the most room (width and clearance)
		// first, as the Route pass (CLASS help), the shortest signals
		// first within one ("classnum": the higher class number first).
		need := func(s *signal) float64 {
			if r.strat.TopOrder == "classnum" {
				return float64(s.class.number)
			}
			return s.class.width + r.gap(s.class, "wire", "wire", s.class.number)
		}
		sort.SliceStable(order, func(i, j int) bool {
			a, b := need(order[i]), need(order[j])
			if math.Abs(a-b) > 1e-9 {
				return a > b
			}
			return length[order[i]] < length[order[j]]
		})
	case "conns":
		sort.SliceStable(order, func(i, j int) bool { return len(of[order[i]]) < len(of[order[j]]) })
	}
	switch r.strat.TopConnOrder {
	case "short":
		for _, s := range order {
			sort.SliceStable(of[s], func(i, j int) bool { return of[s][i].length < of[s][j].length })
		}
	case "long":
		for _, s := range order {
			sort.SliceStable(of[s], func(i, j int) bool { return of[s][i].length > of[s][j].length })
		}
	}
	if r.strat.TopTopo {
		r.topTopo(order, of)
		return
	}
	c.corr = nil
	if r.strat.TopOrder == "connend" {
		// Connection by connection, shortest first; a signal with a
		// connection left open is taken up only at the end of the pass.
		sorted := append([]*connection(nil), cands...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].length < sorted[j].length })
		laid := map[*signal][]*route{}
		failed := map[*signal]bool{}
		var fails []*signal
		for _, cn := range sorted {
			if r.stopped() {
				return
			}
			s := cn.sig
			pa, pb := r.pieceOf(cn.a), r.pieceOf(cn.b)
			if pa == pb {
				continue
			}
			if rt := r.connect(s, pb, pa, c, false, r.topLimit(c, cn)); rt != nil {
				r.layTop(rt)
				laid[s] = append(laid[s], rt)
			} else if !failed[s] {
				failed[s] = true
				fails = append(fails, s)
			}
		}
		for _, s := range fails {
			for i := len(laid[s]) - 1; i >= 0; i-- {
				r.unlay(laid[s][i])
			}
		}
		return
	}
	if r.strat.TopOrder == "conn" {
		// Connection by connection, shortest first (tools/arboard.py
		// toporder2: a signal whose every connection is shorter than
		// another's one goes first, whatever its total); a connection
		// that finds no path takes its signal's tracks of this pass up,
		// and the signal's other connections are not tried.
		sorted := append([]*connection(nil), cands...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].length < sorted[j].length })
		laid := map[*signal][]*route{}
		failed := map[*signal]bool{}
		for _, cn := range sorted {
			if r.stopped() {
				return
			}
			s := cn.sig
			if failed[s] {
				continue
			}
			pa, pb := r.pieceOf(cn.a), r.pieceOf(cn.b)
			if pa == pb {
				continue
			}
			if rt := r.connect(s, pb, pa, c, false, r.topLimit(c, cn)); rt != nil {
				r.layTop(rt)
				laid[s] = append(laid[s], rt)
				continue
			}
			failed[s] = true
			for i := len(laid[s]) - 1; i >= 0; i-- {
				r.unlay(laid[s][i])
			}
			delete(laid, s)
		}
		return
	}
	for _, s := range order {
		var laid []*route
		ok := true
		for _, cn := range of[s] {
			if r.stopped() {
				return
			}
			pa, pb := r.pieceOf(cn.a), r.pieceOf(cn.b)
			if pa == pb {
				continue
			}
			rt := r.topConnect(c, cn, pb, pa)
			if rt == nil && r.strat.TopRip > 0 {
				rt = r.topRip(c, cn)
				if rt != nil {
					laid = append(laid, rt)
					continue
				}
			}
			if rt == nil && r.strat.TopAny && len(of[s]) > 1 {
				// Strategy.TopAny: a piece whose connection finds no way
				// joins any other piece of its signal (the connections are
				// the airwires' tree, not the only way to join the pads).
				for _, from := range []int{pb, pa} {
					if rt = r.connect(s, from, -1, c, false, r.topLimit(c, cn)); rt != nil {
						break
					}
				}
				if rt != nil {
					r.layTop(rt)
					laid = append(laid, rt)
					continue
				}
			}
			if rt == nil {
				ok = false
				break
			}
			r.layTop(rt)
			laid = append(laid, rt)
		}
		if ok && r.strat.TopAny {
			// Pieces joined elsewhere may leave a connection's ends apart.
			for _, cn := range of[s] {
				pa, pb := r.pieceOf(cn.a), r.pieceOf(cn.b)
				if pa == pb {
					continue
				}
				rt := r.topConnect(c, cn, pb, pa)
				if rt == nil {
					ok = false
					break
				}
				r.layTop(rt)
				laid = append(laid, rt)
			}
		}
		if !ok {
			for i := len(laid) - 1; i >= 0; i-- {
				r.unlay(laid[i])
			}
		}
	}
}

// topRip lays a TopRouter connection that found no free way through the
// tracks of at most Strategy.TopRip other signals, which are then laid
// again (without vias, as the pass lays): as Eagle's TopRouter, a
// topological router, makes room by moving tracks aside (tools/arboard.py
// topcomb: a chain's link goes round the end of a track laid across
// it). Kept only when every track taken up finds its way again; returns
// the laid route, or nil with the board as it was.
func (r *router) topRip(c *costs, cn *connection) *route {
	s := cn.sig
	pa, pb := r.pieceOf(cn.a), r.pieceOf(cn.b)
	if r.hist == nil {
		r.hist = make([]int32, 2*len(r.layers)*r.g.cells())
		r.vhist = make([]int32, r.g.cells())
	}
	r.pres = r.strat.SoftBase * r.strat.RipPrice
	rt := r.connect(s, pb, pa, c, true, 0)
	r.pres = 0
	if rt == nil {
		return nil
	}
	r.lay(rt)
	r.quiet = true
	var victims []*route
	for _, v := range r.conflicts() {
		if v.sig != s && v.laid {
			victims = append(victims, v)
		}
	}
	r.quiet = false
	r.unlay(rt)
	sigs := map[*signal]bool{}
	for _, v := range victims {
		sigs[v.sig] = true
		if v.ends[0].t == nil || v.ends[1].t == nil {
			return nil // a tee: not laid again here
		}
	}
	if len(victims) == 0 || len(sigs) > r.strat.TopRip {
		return nil
	}
	for _, v := range victims {
		r.unlay(v)
	}
	r.layTop(rt)
	var added []*route
	ok := true
	for _, v := range victims {
		a, b := v.ends[0].t, v.ends[1].t
		qa, qb := r.pieceOf(a), r.pieceOf(b)
		if qa == qb {
			continue
		}
		cv := &connection{sig: v.sig, a: a, b: b, length: a.at.Dist(b.at)}
		nr := r.topConnect(c, cv, qb, qa)
		if nr == nil {
			ok = false
			break
		}
		r.layTop(nr)
		added = append(added, nr)
	}
	if ok {
		return rt
	}
	for i := len(added) - 1; i >= 0; i-- {
		r.unlay(added[i])
	}
	r.unlay(rt)
	for _, v := range victims {
		r.lay(v)
	}
	return nil
}

// unfree puts the gridless TopRouter tracks (Strategy.TopFree) back on
// the grid paths they were pulled from, as Eagle's later passes lay its
// TopRouter's tracks on the grid: in the order they were laid; one that
// would then clash with the tracks before it is left for the Route pass.
func (r *router) unfree() {
	var free []*route
	for _, rt := range r.routes {
		if rt.free != nil || rt.cls != nil {
			free = append(free, rt)
		}
	}
	for _, rt := range free {
		r.unlay(rt)
	}
	var dropped []*route
	for _, rt := range free {
		if rt.free != nil {
			rt.free, rt.path, rt.gridPath = nil, rt.gridPath, nil
		}
		rt.cls = nil
		r.lay(rt)
		r.quiet = true
		bad := len(r.conflicts()) > 0
		r.quiet = false
		if bad {
			r.unlay(rt)
			dropped = append(dropped, rt)
		}
	}
	// A dropped track is searched for again on the grid, without vias, as
	// the TopRouter pass searches.
	c := r.costsFor("Busses")
	c.vias = false
	for _, rt := range dropped {
		a, b := rt.ends[0].t, rt.ends[1].t
		if a == nil || b == nil {
			continue
		}
		pa, pb := r.pieceOf(a), r.pieceOf(b)
		if pa == pb {
			continue
		}
		cn := &connection{sig: rt.sig, a: a, b: b, length: a.at.Dist(b.at)}
		if nr := r.connect(rt.sig, pb, pa, c, false, r.topLimit(c, cn)); nr != nil {
			r.lay(nr)
		}
	}
}

// layTop lays a TopRouter track, pulled tight first with TopFree.
func (r *router) layTop(rt *route) {
	if r.topIx != nil {
		r.tauten(rt)
	}
	rt.cls = r.topCls
	r.lay(rt)
	if r.topIx != nil {
		r.topIx.add(r, rt)
	}
}

// topConnect searches a TopRouter connection from piece from to piece to.
// With Strategy.TopLayer1 it tries the first routed layer (Top) alone
// first, the others only when that finds no way (Eagle's pass puts 70% of
// its one-connection signals on Top, whatever their direction).
func (r *router) topConnect(c *costs, cn *connection, from, to int) *route {
	limit := r.topLimit(c, cn)
	if r.strat.TopLayer1 && len(r.layers) > 1 && c.off == nil {
		off := make([]bool, len(r.layers))
		for li := range off {
			off[li] = li != 0
		}
		c.off = off
		rt := r.connect(cn.sig, from, to, c, false, limit)
		c.off = nil
		if rt != nil && r.strat.TopLayer1K > 0 {
			// The other layers too: Top unless its way costs more than
			// TopLayer1K times theirs.
			for li := range off {
				off[li] = li == 0
			}
			c.off = off
			rb := r.connect(cn.sig, from, to, c, false, limit)
			c.off = nil
			if rb != nil && float64(r.pathCost(c, rt.path)) > r.strat.TopLayer1K*float64(r.pathCost(c, rb.path)) {
				return rb
			}
		}
		if rt != nil {
			return rt
		}
	}
	return r.connect(cn.sig, from, to, c, false, limit)
}

// topLimit is the most a TopRouter track may cost: TopFactor times a
// straight one's cost.
func (r *router) topLimit(c *costs, cn *connection) int32 {
	dx := math.Abs(cn.a.at.X-cn.b.at.X) / r.g.step
	dy := math.Abs(cn.a.at.Y-cn.b.at.Y) / r.g.step
	lo, hi := math.Min(dx, dy), math.Max(dx, dy)
	straight := float64(c.orth+c.base[0])*(hi-lo) + float64(c.diag+c.base[0])*lo
	return int32(math.Min(straight*r.strat.TopFactor, math.MaxInt32/4)) + 4*c.orth
}

// straightCost is what the search charges for the straight track from a
// to b (lined up on the grid) on the cheapest layer not off for it, the
// pads' and polygons' costs on the way included, whatever is in the way.
func (r *router) straightCost(c *costs, a, b geom.Pt) int32 {
	ia, ib := r.g.nearest(a), r.g.nearest(b)
	ax, ay := r.g.xy(ia)
	bx, by := r.g.xy(ib)
	sx, sy := sign(bx-ax), sign(by-ay)
	best := int32(math.MaxInt32)
	for li := range r.layers {
		if c.off != nil && c.off[li] {
			continue
		}
		var path []step
		for x, y := ax, ay; ; x, y = x+sx, y+sy {
			path = append(path, step{li, r.g.index(x, y)})
			if x == bx && y == by || len(path) > r.g.nx+r.g.ny {
				break
			}
		}
		best = min(best, r.pathCost(c, path))
	}
	return best
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// busPairs are the Busses candidates as Eagle seems to choose them: every
// pair of a class-0 signal's pads lining up in x or y, not only the
// airwires (singlesided's +12V: Eagle joins a pad to one 24 mm straight
// below, past a nearer one off the line), shortest first.
func (r *router) busPairs(tol float64) []*connection {
	var out []*connection
	for _, s := range r.signals {
		if !r.selected[s] || s.class.number != 0 {
			continue
		}
		for i, a := range s.terms {
			if !a.pad {
				continue
			}
			for _, b := range s.terms[i+1:] {
				if !b.pad || a.parent == b.parent && !r.strat.BusSameElement {
					continue
				}
				if r.strat.BusInPad && inOtherPad(s, a, b) {
					continue
				}
				if r.lineUp(a, b, tol, true) || r.lineUp(a, b, tol, false) {
					out = append(out, &connection{sig: s, a: a, b: b, length: a.at.Dist(b.at)})
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if d := out[i].length - out[j].length; math.Abs(d) > 1e-6 || r.strat.BusTies == "" {
			return d < 0
		}
		return busTieLess(r.strat.BusTies, out[i], out[j])
	})
	return out
}

// busCorner, for Strategy.BusCorner (Eagle's Busses on probe boards): pairs
// of a signal meeting at a pad, one vertical, one horizontal. It returns the
// pairs and, for each, the longer ones across it (of two as long the
// vertical counts longer), which take it up when laid, and those from the
// same left and lower end (a pad with a pair to its right and one above),
// which, laid, leave neither.
func busCorner(cands []*connection, tol float64) ([]*connection, map[*connection][]*connection, map[*connection][]*connection) {
	vert := func(c *connection) bool { return math.Abs(c.a.at.X-c.b.at.X) <= tol }
	low := func(c *connection) *term { // the pair's left or lower end
		if vert(c) {
			if c.a.at.Y < c.b.at.Y {
				return c.a
			}
			return c.b
		}
		if c.a.at.X < c.b.at.X {
			return c.a
		}
		return c.b
	}
	across := func(p, q *connection) bool {
		return p != q && p.sig == q.sig && vert(p) != vert(q) && (p.a == q.a || p.a == q.b || p.b == q.a || p.b == q.b)
	}
	beats := func(p, q *connection) bool { // p, across q, comes first
		if d := p.length - q.length; math.Abs(d) > 1e-6 {
			return d > 0
		}
		return vert(p)
	}
	// By signal: pairs only meet their own signal's.
	bySig := map[*signal][]*connection{}
	for _, c := range cands {
		bySig[c.sig] = append(bySig[c.sig], c)
	}
	beaten, lowlow := map[*connection][]*connection{}, map[*connection][]*connection{}
	for _, q := range cands {
		for _, p := range bySig[q.sig] {
			switch {
			case !across(p, q):
			case low(p) == low(q): // a pad with a pair to its right and one above
				lowlow[q] = append(lowlow[q], p)
			case beats(p, q):
				beaten[q] = append(beaten[q], p)
			}
		}
	}
	return cands, beaten, lowlow
}

// busTieLess orders Busses pairs as long as each other by keys of
// Strategy.BusTies: "x", "y" (the pair's lower left end, ascending), "-x",
// "-y" (descending), in turn.
func busTieLess(keys string, p, q *connection) bool {
	lo := func(c *connection) (float64, float64) {
		return math.Min(c.a.at.X, c.b.at.X), math.Min(c.a.at.Y, c.b.at.Y)
	}
	px, py := lo(p)
	qx, qy := lo(q)
	neg := false
	for _, ch := range keys {
		var d float64
		switch ch {
		case '-':
			neg = true
			continue
		case 'x':
			d = px - qx
		case 'y':
			d = py - qy
		default:
			continue
		}
		if neg {
			d = -d
		}
		neg = false
		if math.Abs(d) > 1e-6 {
			return d < 0
		}
	}
	return false
}

// inOtherPad tells whether the centre of a or b lies in the copper of
// another pad of the signal (Eagle's Busses lays no track from the thermal
// vias of an exposed pad).
func inOtherPad(s *signal, a, b *term) bool {
	for _, t := range s.terms {
		if t == a || t == b || !t.pad || t.shape == nil {
			continue
		}
		if poly.Contains(t.shape, a.at) || poly.Contains(t.shape, b.at) {
			return true
		}
	}
	return false
}

// route is the Route pass: every connection, then ripup and retry for
// the ones that failed.
func (r *router) route(pass string) {
	c := r.costsFor(pass)
	inline := r.strat.RipupMode == "eagle" && c.ripupLevel > 0 && r.strat.Ripup
	if inline {
		r.hist = make([]int32, 2*len(r.layers)*r.g.cells())
		r.vhist = make([]int32, r.g.cells())
	}
	for _, cn := range r.conns {
		pa, pb := r.pieceOf(cn.a), r.pieceOf(cn.b)
		if pa == pb {
			continue
		}
		if inline {
			// Eagle: ripup as soon as a connection can't be laid.
			if rt := r.connect(cn.sig, pb, pa, c, false, 0); rt != nil {
				r.lay(rt)
			} else {
				r.firstTries++
				r.eagleRipup(cn.sig, c)
			}
			continue
		}
		if rt := r.connect(cn.sig, pb, pa, c, false, 0); rt != nil {
			r.lay(rt)
			if debugf != nil {
				l := float64(len(rt.path)) * r.g.step
				if l > 2*cn.length+5 {
					debugf("detour: %s (%.2f %.2f)-(%.2f %.2f) %.1f mm for %.1f\n", cn.sig.src.Name, cn.a.at.X, cn.a.at.Y, cn.b.at.X, cn.b.at.Y, l, cn.length)
				}
			}
		} else if debugf != nil {
			debugf("route: %s (%.2f %.2f)-(%.2f %.2f) failed\n", cn.sig.src.Name, cn.a.at.X, cn.a.at.Y, cn.b.at.X, cn.b.at.Y)
		}
	}
	r.firstFailed = r.unrouted()
	if inline {
		r.firstFailed = r.firstTries
	}
	if debugf != nil {
		debugf("route: %d unrouted before ripup\n", r.unrouted())
	}
	if inline {
		return
	}
	if c.ripupLevel <= 0 || !r.strat.Ripup {
		r.fillGaps(c, false)
		return
	}
	if r.strat.RipupMode == "classic" {
		r.classicRipup(c)
		r.fillGaps(c, false)
		return
	}
	r.negotiate(c)
	r.fillGaps(c, false)
}

// negotiate is ripup and retry by negotiation: what is missing is routed
// through other signals' tracks at a price; the routes in conflict are
// ripped up and routed again, the price of contested cells rising each
// round until every route has its own room.
func (r *router) negotiate(c *costs) {
	r.hist = make([]int32, 2*len(r.layers)*r.g.cells())
	r.vhist = make([]int32, r.g.cells())
	rounds := r.strat.Rounds * max(c.ripupLevel, 1)
	for round := 0; round < rounds; round++ {
		r.pres = r.strat.SoftBase * int32(round+1)
		if r.strat.PresGrowth > 1 {
			r.pres = int32(math.Min(float64(r.strat.SoftBase)*math.Pow(r.strat.PresGrowth, float64(round)), 1e6))
		}
		for _, s := range r.signals {
			if !r.selected[s] {
				continue
			}
			for r.pieces(s) > 1 {
				rt := r.connect(s, r.smallestPiece(s), -1, c, true, 0)
				if rt == nil {
					break
				}
				r.lay(rt)
			}
		}
		conflicts := r.conflicts()
		if debugf != nil {
			debugf("negotiate: round %d, %d routes in conflict\n", round, len(conflicts))
		}
		if len(conflicts) == 0 {
			break
		}
		for _, rt := range conflicts {
			if !rt.laid {
				continue
			}
			for _, x := range r.cascade(rt) {
				r.unlay(x)
				r.ripups++
			}
		}
	}
	r.pres = 0
}

// conflicts returns the routes that come too close to routes of other
// signals, and raises the price of the cells where they do.
func (r *router) conflicts() []*route {
	var out []*route
	n := r.g.cells()
	for _, rt := range r.routes {
		s := rt.sig
		cl := rt.class()
		bad := false
		mark := func(li, cell int, via bool) {
			if via {
				if cl.vroute.blocks(cell, s.id) {
					if !r.quiet {
						r.vhist[cell] += r.strat.HistStep
					}
					bad = true
				}
				return
			}
			if cl.route[li].blocks(cell, s.id) {
				if !r.quiet {
					r.hist[li*n+cell] += r.strat.HistStep
				}
				bad = true
			}
		}
		for i, st := range rt.path {
			mark(st.li, st.cell, false)
			if i == 0 {
				continue
			}
			prev := rt.path[i-1]
			if prev.cell == st.cell {
				mark(st.li, st.cell, true)
				continue
			}
			if diagonal(r, prev.cell, st.cell) {
				mark(len(r.layers)+st.li, r.mid(prev.cell, st.cell), false)
			}
		}
		if bad {
			out = append(out, rt)
		}
	}
	return out
}

// fillGaps routes the missing pieces of all signals without ripup.
func (r *router) fillGaps(c *costs, _ bool) {
	for _, s := range r.signals {
		if !r.selected[s] {
			continue
		}
		for r.pieces(s) > 1 {
			rt := r.connect(s, r.smallestPiece(s), -1, c, false, 0)
			if rt == nil {
				break
			}
			r.lay(rt)
		}
	}
}

// smallestPiece returns the piece of a signal with the fewest cells
// that holds a contact (it is cheapest to route from).
func (r *router) smallestPiece(s *signal) int {
	tc, rc := r.comps(s)
	size := map[int]int{}
	pads := map[int]bool{}
	for i, t := range s.terms {
		if t.pad {
			pads[tc[i]] = true
		}
	}
	for li := range r.layers {
		for _, a := range s.tcover[li] {
			size[tc[a.t.index]]++
		}
		for _, rt := range s.rcover[li] {
			size[rc[rt]]++
		}
	}
	best, bn := -1, math.MaxInt
	var keys []int
	for k := range pads {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		if size[k] < bn {
			best, bn = k, size[k]
		}
	}
	return best
}

// cascade returns a route with the routes that hang on it (they end on
// it, directly or through others).
func (r *router) cascade(rt *route) []*route {
	set := map[*route]bool{rt: true}
	out := []*route{rt}
	for grown := true; grown; {
		grown = false
		for _, o := range rt.sig.routes {
			if set[o] {
				continue
			}
			for _, e := range o.ends {
				if e.r != nil && set[e.r] {
					set[o] = true
					out = append(out, o)
					grown = true
					break
				}
			}
		}
	}
	return out
}

// optimize is an Optimize pass: every route is ripped up and routed
// again with the pass's costs; the old route stays if no new one is
// found.
func (r *router) optimize(pass string) {
	c := r.costsFor(pass)
	var open []*signal
	if r.strat.OptFillEach {
		for _, s := range r.signals {
			if r.selected[s] && r.pieces(s) > 1 {
				open = append(open, s)
			}
		}
	}
	for sweep := 0; sweep < max(r.strat.OptSweeps, 1); sweep++ {
		improved := r.optimizeSweep(c, open, sweep > 0 && r.strat.OptSweepVias)
		// Eagle's optimize passes also complete connections: rerouting
		// tracks frees paths for those left open. After every sweep,
		// so that a further sweep never packs the tracks before the gaps had
		// their chance.
		if r.strat.OptimizeFills {
			r.fillGaps(c, false)
		}
		if !improved {
			break
		}
	}
	// Only once everything is routed: a board the Route pass left open
	// completes in the optimize passes' fills, which another arrangement
	// of the tracks can spoil. And not where the
	// planes, poured, then leave an airwire the router doesn't see
	// (a GND plane split).
	if r.strat.OptRip > 0 && r.unrouted() == 0 {
		before := append([]*route(nil), r.routes...)
		open := -1
		if r.hasPolygons() {
			open = len(r.realAirwires())
		}
		if r.optimizeRip(c) && open >= 0 && len(r.realAirwires()) > open {
			r.restore(before)
		}
	}
}

// restore puts the routes back to a set taken before.
func (r *router) restore(routes []*route) {
	keep := map[*route]bool{}
	for _, rt := range routes {
		keep[rt] = true
	}
	for _, rt := range append([]*route(nil), r.routes...) {
		if !keep[rt] {
			r.unlay(rt)
		}
	}
	for _, rt := range routes {
		if !rt.laid {
			r.lay(rt)
		}
	}
}

// optimizeRip takes the routes with vias the sweeps left, most vias first:
// laying one again alone keeps it where it is when other signals' tracks
// hold the way a cheaper path would take (on one board Eagle's finished
// tracks cost 11% less than Beagle's under Beagle's own Optimize4 costs).
// Each is laid again through the tracks of at most Strategy.OptRip other
// signals, which are then laid again; the change stays only when every
// signal is as connected as before and all of them cost less than before
// under the pass's costs. It reports whether any change stayed.
func (r *router) optimizeRip(c *costs) bool {
	order := append([]*route(nil), r.routes...)
	sort.SliceStable(order, func(i, j int) bool { return routeVias(order[i]) > routeVias(order[j]) })
	changed := false
	for _, rt := range order {
		if r.stopped() {
			break
		}
		if rt.laid && routeVias(rt) > 0 && r.ripThrough(rt, c) {
			changed = true
		}
	}
	return changed
}

// ripThrough is optimizeRip for one route.
func (r *router) ripThrough(rt *route, c *costs) bool {
	s := rt.sig
	if r.pieces(s) > 1 {
		return false
	}
	var log []txOp
	lay := func(x *route) { r.lay(x); log = append(log, txOp{x, true}) }
	unlay := func(x *route) { r.unlay(x); log = append(log, txOp{x, false}) }
	undo := func() bool {
		for i := len(log) - 1; i >= 0; i-- {
			if log[i].lay {
				r.unlay(log[i].rt)
			} else {
				r.lay(log[i].rt)
			}
		}
		return false
	}
	var old, cost int32
	// As in optimizeSweep, the class zones stay on during the signal's own
	// search; a way found that is the route as it was changes nothing.
	casc := r.cascade(rt)
	r.keepZones = !noKeepZones
	for _, v := range casc {
		old += r.pathCost(c, v.path)
		unlay(v)
	}
	r.keepZones = false
	dropZones := func() {
		if !noKeepZones {
			for _, v := range casc {
				r.classZones(v, false)
			}
		}
	}
	r.pres, r.ripMul = int32(r.strat.OptRipPrice), 1
	nr := r.connect(s, r.smallestPiece(s), -1, c, true, 0)
	r.pres = 0
	if !noKeepZones && nr != nil && len(casc) == 1 && slices.Equal(nr.path, casc[0].path) && r.sameCopper(nr, casc[0]) {
		// The same way as before costs as much as before: undone, the
		// route back where it was (and last in the routes, as undo leaves
		// it).
		r.keepZones = true
		r.lay(casc[0])
		r.keepZones = false
		return false
	}
	dropZones()
	if nr == nil {
		return undo()
	}
	lay(nr)
	cost += r.pathCost(c, nr.path)
	r.quiet = true
	clash := r.conflicts()
	r.quiet = false
	var sigs []*signal
	seen := map[*signal]bool{s: true}
	for _, v := range clash {
		if v.laid && !seen[v.sig] {
			seen[v.sig] = true
			sigs = append(sigs, v.sig)
		}
	}
	if len(sigs) > r.strat.OptRip {
		return undo()
	}
	for _, o := range sigs {
		if r.pieces(o) > 1 {
			return undo()
		}
	}
	for _, v := range clash {
		if v.laid && v.sig != s {
			for _, x := range r.cascade(v) {
				old += r.pathCost(c, x.path)
				unlay(x)
			}
		}
	}
	for _, o := range append([]*signal{s}, sigs...) {
		for r.pieces(o) > 1 {
			if old-cost <= 0 {
				return undo()
			}
			x := r.connect(o, r.smallestPiece(o), -1, c, false, old-cost)
			if x == nil {
				return undo()
			}
			lay(x)
			cost += r.pathCost(c, x.path)
		}
	}
	if cost >= old {
		return undo()
	}
	return true
}

// routeVias is the number of layer changes on a route.
func routeVias(rt *route) int {
	n := 0
	for i := 1; i < len(rt.path); i++ {
		if rt.path[i].cell == rt.path[i-1].cell && rt.path[i].li != rt.path[i-1].li {
			n++
		}
	}
	return n
}

// optimizeSweep rips each route up and lays it again with the pass's
// costs (Strategy.OptOrder: in which order); it reports whether any route
// got cheaper.
func (r *router) optimizeSweep(c *costs, open []*signal, viasOnly bool) bool {
	order := append([]*route(nil), r.routes...)
	mode := r.strat.OptOrder
	if m, last, ok := strings.Cut(mode, ":"); ok {
		// "vias:Optimize2": that order up to and including that pass, as
		// laid after it.
		mode = ""
		if r.pass <= last {
			mode = m
		}
	}
	switch mode {
	case "vias":
		sort.SliceStable(order, func(i, j int) bool { return routeVias(order[i]) > routeVias(order[j]) })
	case "cost":
		cost := map[*route]int32{}
		for _, rt := range order {
			cost[rt] = r.pathCost(c, rt.path)
		}
		sort.SliceStable(order, func(i, j int) bool { return cost[order[i]] > cost[order[j]] })
	case "rev":
		for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
			order[i], order[j] = order[j], order[i]
		}
	}
	improved := false
	for _, rt := range order {
		if !rt.laid || viasOnly && routeVias(rt) == 0 {
			continue
		}
		s := rt.sig
		// With OptKeepOpen a signal left in pieces is optimized too: it
		// need only be joined again as far as it was, from the pieces the
		// removal made (the others hold dead terminals).
		want, dead := 1, map[*term]bool(nil)
		if r.strat.OptKeepOpen {
			if want = r.pieces(s); want > 1 {
				tc, rc := r.comps(s)
				dead = map[*term]bool{}
				for i, t := range s.terms {
					if tc[i] != rc[rt] {
						dead[t] = true
					}
				}
			}
		}
		removed := r.cascade(rt)
		// The new routes must cost less than the old ones under this
		// pass's costs (the old ones are still free to take), which also
		// keeps the searches small.
		var budget int32
		// The removed routes' class zones stay until the new ones are
		// laid: only the signal's own searches run before, and its own
		// zones close no cell to it. A new route with the same copper as a
		// removed one takes its zones over (most are laid again as they
		// were), the others' go then.
		r.keepZones = !noKeepZones
		for _, v := range removed {
			budget += r.pathCost(c, v.path)
			r.unlay(v)
		}
		r.keepZones = false
		var zoned []*route // removed routes whose class zones are still on
		if !noKeepZones {
			zoned = append(zoned, removed...)
		}
		var added []*route
		ok := true
		for r.pieces(s) > want {
			slack := 2*(c.padImpact+c.smdImpact+c.polygon) + c.changeDir*2 + 1
			from := r.smallestPiece(s)
			if dead != nil {
				if from = r.livePiece(s, dead); from < 0 {
					ok = false
					break
				}
			}
			nr := r.connect(s, from, -1, c, false, max(budget+slack, 1))
			if nr == nil {
				ok = false
				break
			}
			budget -= r.pathCost(c, nr.path)
			k := slices.IndexFunc(zoned, func(v *route) bool { return r.sameCopper(v, nr) })
			if k >= 0 {
				zoned = slices.Delete(zoned, k, k+1)
				r.keepZones = true
			}
			r.lay(nr)
			r.keepZones = false
			added = append(added, nr)
		}
		for _, v := range zoned {
			r.classZones(v, false)
		}
		if ok && r.strat.OptNoViaUp && r.pass >= r.strat.OptNoViaUpFrom && r.unrouted() == 0 {
			// Strategy.OptNoViaUp: a signal laid again with more vias than
			// before goes back as it was, whatever the pass's prices.
			vb, va := 0, 0
			for _, v := range removed {
				vb += routeVias(v)
			}
			for _, v := range added {
				va += routeVias(v)
			}
			ok = va <= vb
		}
		if !ok {
			for _, v := range added {
				r.unlay(v)
			}
			for _, v := range removed {
				r.lay(v)
			}
			continue
		}
		if budget > 0 {
			improved = true
		}
		if r.strat.OptFillEach {
			// A track laid again may free the way for a connection
			// still open: try those at once, not only after the pass.
			for _, o := range open {
				for r.pieces(o) > 1 {
					nr := r.connect(o, r.smallestPiece(o), -1, c, false, 0)
					if nr == nil {
						break
					}
					r.lay(nr)
				}
			}
		}
	}
	return improved
}

// output writes the routes into a board's signals (target, in the order of
// the router's board) as wires and vias.
func (r *router) output(target []*eagle.Signal) {
	r.added = map[*eagle.Wire]bool{}
	ext := fmt.Sprintf("%d-%d", r.layers[0], r.layers[len(r.layers)-1])
	for si, s := range r.signals {
		if len(s.routes) == 0 {
			continue
		}
		dst := target[si]
		var items []eagle.Elem
		for _, it := range dst.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
				continue // airwires are recomputed
			}
			items = append(items, it)
		}
		var segs []seg
		viaAt := map[[2]eagle.Coord]bool{}
		var vias [][2]eagle.Coord
		width := map[int]float64{} // per segment: the width of its route's class
		for _, rt := range s.routes {
			ss, vs := r.geometry(rt)
			for range ss {
				width[len(width)] = rt.class().width
			}
			segs = append(segs, ss...)
			for _, v := range vs {
				k := [2]eagle.Coord{eagle.FromMM(v.X), eagle.FromMM(v.Y)}
				if !viaAt[k] {
					viaAt[k] = true
					vias = append(vias, k)
				}
			}
		}
		// Split runs where other wires end on them or vias sit on them, so
		// that tees connect.
		points := map[int][]geom.Pt{}
		for _, sg := range segs {
			points[sg.li] = append(points[sg.li], sg.a, sg.b)
		}
		for _, v := range vias {
			for li := range r.layers {
				points[li] = append(points[li], geom.Pt{X: v[0].MM(), Y: v[1].MM()})
			}
		}
		seen := map[[5]eagle.Coord]bool{}
		for si, sg := range segs {
			pts := []geom.Pt{sg.a}
			for _, p := range points[sg.li] {
				if !p.Eq(sg.a, 1e-6) && !p.Eq(sg.b, 1e-6) && geom.SegmentDist(p, sg.a, sg.b) < 1e-6 {
					pts = append(pts, p)
				}
			}
			sort.Slice(pts[1:], func(i, j int) bool { return pts[1+i].Dist(sg.a) < pts[1+j].Dist(sg.a) })
			pts = append(pts, sg.b)
			for k := 1; k < len(pts); k++ {
				a, b := pts[k-1], pts[k]
				if a.Eq(b, 1e-6) {
					continue
				}
				w := eagle.NewWire()
				r.added[w] = true
				w.X1, w.Y1, w.X2, w.Y2 = eagle.FromMM(a.X), eagle.FromMM(a.Y), eagle.FromMM(b.X), eagle.FromMM(b.Y)
				id := [5]eagle.Coord{w.X1, w.Y1, w.X2, w.Y2, eagle.Coord(sg.li)}
				rev := [5]eagle.Coord{w.X2, w.Y2, w.X1, w.Y1, eagle.Coord(sg.li)}
				if seen[id] || seen[rev] {
					continue
				}
				seen[id] = true
				w.Width = eagle.FromMM(width[si])
				w.Layer = r.layers[sg.li]
				items = append(items, w)
			}
		}
		for _, v := range vias {
			via := eagle.NewVia()
			via.X, via.Y = v[0], v[1]
			via.Extent = ext
			via.Drill = eagle.FromMM(s.class.drill)
			if shape := r.params.Get("Default", "tpViaShape"); shape == "octagon" {
				via.Shape = shape
			}
			items = append(items, via)
		}
		dst.Items = r.pruneStubs(s, items)
	}
}

// Report formats the statistics like Eagle's .pro file.
func (s *Stats) Report(job string) string {
	var b strings.Builder
	nl := "\n"
	b.WriteString("EAGLE AutoRouter Statistics:" + nl + nl)
	fmt.Fprintf(&b, "Job           : %s%s%s", job, nl, nl)
	fmt.Fprintf(&b, "Start at      : %s%s", s.Start.Format("15:04:05 (01/02/2006)"), nl)
	fmt.Fprintf(&b, "End at        : %s%s", s.End.Format("15:04:05 (01/02/2006)"), nl)
	fmt.Fprintf(&b, "Elapsed time  : %s%s%s", hms(s.End.Sub(s.Start)), nl, nl)
	fmt.Fprintf(&b, "Signals       : %5d   RoutingGrid: %s mil  Layers: %d%s", s.Signals, trimFloat(s.Grid/0.0254), s.Layers, nl)
	fmt.Fprintf(&b, "Connections   : %5d   predefined: %2d ( 0 Vias )%s%s", s.Connections, s.Predefined, nl, nl)
	row := func(label string, f func(p PassStats) string) {
		fmt.Fprintf(&b, "%-18s:", label)
		for _, p := range s.Passes {
			fmt.Fprintf(&b, "%10s", f(p))
		}
		b.WriteString(nl)
	}
	row("Passname", func(p PassStats) string { return p.Name })
	b.WriteString(nl)
	row("Time per pass", func(p PassStats) string { return hms(p.Time) })
	row("Number of Ripups", func(p PassStats) string { return fmt.Sprint(p.Ripups) })
	row("max. Level", func(p PassStats) string { return fmt.Sprint(p.MaxLevel) })
	row("max. Total", func(p PassStats) string { return fmt.Sprint(p.MaxTotal) })
	b.WriteString(nl)
	row("Routed", func(p PassStats) string { return fmt.Sprint(p.Routed) })
	row("Vias", func(p PassStats) string { return fmt.Sprint(p.Vias) })
	row("Resolution", func(p PassStats) string {
		if s.Connections == 0 {
			return "100.0 %"
		}
		return fmt.Sprintf("%.1f %%", 100*float64(p.Connected)/float64(s.Connections))
	})
	b.WriteString(nl)
	fmt.Fprintf(&b, "Final             : %.1f%% finished%s", s.Finished(), nl)
	return b.String()
}

func hms(d time.Duration) string {
	t := int(d.Seconds())
	return fmt.Sprintf("%02d:%02d:%02d", t/3600, t/60%60, t%60)
}

func trimFloat(v float64) string {
	s := fmt.Sprintf("%.5f", v)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// beforeRoute, when set (tests), runs just before the Route pass.
var beforeRoute func(r *router)

// beforeBusses, when set (tests), runs just before the Busses pass.
var beforeBusses func(r *router)

// debugf, if set, receives the router's diagnostics.
var debugf func(format string, args ...any)

func init() {
	if os.Getenv("BEAGLE_AUTOROUTE_DEBUG") != "" {
		debugf = func(format string, args ...any) { fmt.Fprintf(os.Stderr, format, args...) }
	}
}

// diagonal tells whether two neighbor cells are diagonal neighbors.
func diagonal(r *router, a, b int) bool {
	ax, ay := r.g.xy(a)
	bx, by := r.g.xy(b)
	return ax != bx && ay != by
}

// realUnrouted counts the airwires left in the selected signals once the
// routes are on a copy of the board (the router's own bookkeeping misses
// connections that copper makes by overlapping).
func (r *router) realUnrouted() int {
	n := 0
	for _, a := range r.realAirwires() {
		n++
		// The airwires left, as Eagle shows them (a connection list
		// would name both connections to one unreachable pad).
		r.stats.UnroutedList = append(r.stats.UnroutedList, fmt.Sprintf("%s: (%.2f %.2f)-(%.2f %.2f) %.2f mm",
			a.Signal.Name, a.A.X, a.A.Y, a.B.X, a.B.Y, a.A.Dist(a.B)))
	}
	return n
}

// realAirwires are the selected signals' airwires once the routes are in
// and the polygons poured, as Eagle shows them.
func (r *router) realAirwires() []scene.Airwire {
	f := eagle.Clone(r.file)
	b := f.Drawing.Board
	r.output(b.Signals.Signals)
	names := map[string]bool{}
	for s := range r.selected {
		names[s.src.Name] = true
	}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	r.pourPlanes(b, sc)
	var out []scene.Airwire
	for _, a := range scene.Airwires(b, sc) {
		// Zero-length airwires count: Eagle routes them (a two-sided edge
		// connector's top and bottom fingers).
		if names[a.Signal.Name] {
			out = append(out, a)
		}
	}
	return out
}

// pourRepair lays tracks for the connections a polygon was to make but
// doesn't once poured (other signals' tracks split it: Eagle's "Polygons
// may have fallen apart"). The router counts polygon-joined pads as one
// piece, so these airwires are routed pad to pad. A Beagle helper: Eagle
// leaves them open.
func (r *router) pourRepair() {
	if !r.hasPolygons() {
		return
	}
	c := r.costsFor("Route")
	for round := 0; round < 3; round++ {
		laid := 0
		for _, a := range r.realAirwires() {
			var s *signal
			for _, x := range r.signals {
				if x.src == a.Signal || x.src.Name == a.Signal.Name {
					s = x
				}
			}
			if s == nil {
				continue
			}
			var ta, tb *term
			for _, t := range s.terms {
				if t.at.Dist(a.A) < 1e-3 {
					ta = t
				}
				if t.at.Dist(a.B) < 1e-3 {
					tb = t
				}
			}
			if ta == nil || tb == nil {
				if ripDebug {
					fmt.Printf("pour repair %s (%.2f %.2f)-(%.2f %.2f): no pad at an end\n", s.src.Name, a.A.X, a.A.Y, a.B.X, a.B.Y)
				}
				continue
			}
			r.busFrom, r.busTo = ta, tb
			rt := r.connect(s, r.pieceOf(ta), -1, c, false, 0)
			r.busFrom, r.busTo = nil, nil
			if ripDebug {
				fmt.Printf("pour repair %s (%.2f %.2f)-(%.2f %.2f): routed %v; from pad %v through %v %v, to pad %v through %v %v\n", s.src.Name, a.A.X, a.A.Y, a.B.X, a.B.Y, rt != nil,
					ta.pad, ta.through, ta.shape.Bounds(), tb.pad, tb.through, tb.shape.Bounds())
				if rt != nil {
					p0, p1 := rt.path[0], rt.path[len(rt.path)-1]
					fmt.Printf("    path L%d %v .. L%d %v\n", p0.li, r.g.pt(p0.cell), p1.li, r.g.pt(p1.cell))
				}
			}
			if rt != nil {
				r.lay(rt)
				laid++
			}
		}
		if laid == 0 {
			return
		}
	}
}

// hasPolygons tells whether a selected signal has a polygon.
func (r *router) hasPolygons() bool {
	for s := range r.selected {
		for _, it := range s.src.Items {
			if _, ok := it.(*eagle.Polygon); ok {
				return true
			}
		}
	}
	return false
}

// topRouter tells whether the first pass is Eagle's TopRouter instead of
// Busses: Eagle runs it when TopRouterVariant is 1 and Efforts is 0. It
// routes connections of every net class without vias, allowing detours
// (Strategy.TopFactor): as Eagle's (topWhole), or with Strategy.TopBeagle
// Beagle's own, a grid search connection by connection like Busses.
func (r *router) topRouter() bool {
	return r.strat.TopRouter || r.params.Get("Default", "TopRouterVariant") == "1" && r.params.Get("Default", "Efforts") == "0"
}

// pruneStubs drops the router's wires that end nowhere (Eagle's DRC
// reports them as wire stubs): an end is connected where another wire of
// the signal ends on the same layer, or at a via or a contact's origin.
// Overlapping routes of one signal can leave such pieces.
func (r *router) pruneStubs(s *signal, items []eagle.Elem) []eagle.Elem {
	type pt struct{ x, y eagle.Coord }
	type lpt struct {
		l int
		p pt
	}
	fixed := map[pt]bool{}
	for _, t := range s.terms {
		if t.pad {
			fixed[pt{eagle.FromMM(t.at.X), eagle.FromMM(t.at.Y)}] = true
		}
	}
	for _, it := range items {
		if v, ok := it.(*eagle.Via); ok {
			fixed[pt{v.X, v.Y}] = true
		}
	}
	for {
		ends := map[lpt]int{}
		for _, it := range items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
				ends[lpt{w.Layer, pt{w.X1, w.Y1}}]++
				ends[lpt{w.Layer, pt{w.X2, w.Y2}}]++
			}
		}
		loose := func(l int, p pt) bool { return !fixed[p] && ends[lpt{l, p}] < 2 }
		out := items[:0:0]
		removed := false
		for _, it := range items {
			if w, ok := it.(*eagle.Wire); ok && r.added[w] && (loose(w.Layer, pt{w.X1, w.Y1}) || loose(w.Layer, pt{w.X2, w.Y2})) {
				removed = true
				continue
			}
			out = append(out, it)
		}
		items = out
		if !removed {
			return items
		}
	}
}

// id names a connection the same way in every attempt: its signal and the
// places of its two terminals.
func (c *connection) id() string {
	a, b := c.a.at, c.b.at
	if b.X < a.X || b.X == a.X && b.Y < a.Y {
		a, b = b, a
	}
	return fmt.Sprintf("%s|%.4f,%.4f|%.4f,%.4f", c.sig.src.Name, a.X, a.Y, b.X, b.Y)
}

// retries is how often a variant that leaves connections unrouted routes
// again from scratch with those connections first. The last few
// connections usually fail because the tracks laid before them took
// their room; routed first, they get it.
const retries = 2

// runRetrying runs a variant, then retries it while connections are left,
// keeping the best attempt.
func runRetrying(f *eagle.File, signals []string, st Strategy, progress func(PassStats), stop *atomic.Bool, gate *memGate, live *Live, index int) (*router, error) {
	best, err := run(f, signals, st, progress, stop, gate, live, index, nil)
	if err != nil || best == nil {
		return best, err
	}
	if st.Retries <= 0 {
		// One attempt, as Eagle makes (the default).
		return best, nil
	}
	// Up to st.Retries more attempts: reruns, then the families below.
	attempts := 0
	more := func(r *router) {
		attempts++
		if r.stats.better(&best.stats) {
			best = r
			best.stats.Summary.Attempt = attempts
		}
	}
	first := map[string]bool{}
	start := best.stats.Start
	n := retries
	if st.Reruns > 0 {
		n = st.Reruns
	} else if st.Reruns < 0 {
		n = 0 // one attempt, as Eagle makes
	}
	for k := 0; k < n && attempts < st.Retries && !best.stats.Summary.Cancelled && best.stats.Summary.Unrouted > 0 && !stop.Load(); k++ {
		for _, id := range best.failed {
			first[id] = true
		}
		sk := st
		if st.RerunSeed && k >= retries {
			// Past the plain reruns, shuffle the order a little: the same
			// order tends to end the same way.
			sk.Seed = int64(k)
			if st.RerunVary {
				// And try other ripup heuristics: the price of crossing a
				// signal and cfAvoid's growth decide which of two close
				// solutions a variant falls into.
				switch k % 4 {
				case 2:
					sk.RipEntry = st.RipEntry * 2
				case 3:
					// No extra cost beside pads (one board: 100% only so).
					sk.PadImpact = 0
				case 0:
					sk.RipEntry = st.RipEntry / 2
				case 1:
					sk.AvoidGrows, sk.PadImpact = !st.AvoidGrows, 0
				}
			}
		}
		firstK := first
		if st.RerunVary && k >= retries && k%2 == 1 {
			// Half the varied reruns start from the plain order: routing
			// the failed connections first can keep a variant in the same
			// corner (one board routes only so with pad impact off).
			firstK, sk.Seed = nil, 0
		}
		r, err := run(f, signals, sk, progress, stop, gate, live, index, firstK)
		if err != nil || r == nil || r.stats.Summary.Cancelled {
			break
		}
		if ripDebug {
			fmt.Printf("rerun %d: pad impact %v rip entry %v avoid grows %v seed %d plain order %v: %d left\n",
				k, sk.PadImpact, sk.RipEntry, sk.AvoidGrows, sk.Seed, firstK == nil, r.stats.Summary.Unrouted)
		}
		more(r)
	}
	// Still connections left: other families, each a fresh start with one
	// of Beagle's heuristics changed and reruns of its own, until one
	// routes everything. Close calls tip under different ones: one board
	// routes only without pad impact (and only through its own failed-
	// first rerun), another with hugging, a third without the
	// Busses pairs.
	if st.RerunFamily {
		families := []func(*Strategy){
			func(s *Strategy) { s.PadImpact = 0 },
			func(s *Strategy) { s.Hug = true },
			func(s *Strategy) { s.BusPairs = false },
			// Last: half the grid. Eagle lays a quarter of its track corners
			// on half steps of its routing grid (seen: a whole
			// 0.508 mm run along one); Beagle can't on its grid.
			func(s *Strategy) { s.GridDiv = max(s.GridDiv, 1) * 2 },
		}
		for fi, change := range families {
			if best.stats.Summary.Cancelled || best.stats.Summary.Unrouted == 0 || stop.Load() || attempts >= st.Retries {
				break
			}
			sf := st
			change(&sf)
			fam := map[string]bool{}
			for k := 0; k <= retries && attempts < st.Retries && best.stats.Summary.Unrouted > 0 && !stop.Load(); k++ {
				var firstK map[string]bool
				if k > 0 {
					firstK = fam
				}
				r, err := run(f, signals, sf, progress, stop, gate, live, index, firstK)
				if err != nil || r == nil || r.stats.Summary.Cancelled {
					break
				}
				for _, id := range r.failed {
					fam[id] = true
				}
				if ripDebug {
					fmt.Printf("family %d run %d: %d left\n", fi, k, r.stats.Summary.Unrouted)
				}
				more(r)
			}
		}
	}
	best.stats.Summary.Time = time.Since(start)
	return best, nil
}

// lineUp tells whether two terminals line up vertically (or
// horizontally): within tol, or with Strategy.BusSnap as Eagle's Busses
// takes pads: both snap to the same nearest routing grid line, and that
// line runs through both pads' copper (tools/arboard.py bustol: on 25 mil
// an 0402 pair whose line misses one pad by 5 hundredths of a mm is not
// laid; a whole step off never lines up).
func (r *router) lineUp(a, b *term, tol float64, vertical bool) bool {
	if !r.strat.BusPairs || !r.strat.BusSnap {
		if vertical {
			return math.Abs(a.at.X-b.at.X) <= tol
		}
		return math.Abs(a.at.Y-b.at.Y) <= tol
	}
	ia, ib := r.g.nearest(a.at), r.g.nearest(b.at)
	ax, ay := r.g.xy(ia)
	bx, by := r.g.xy(ib)
	line := r.g.pt(ia)
	ba, bb := a.shape.Bounds(), b.shape.Bounds()
	if vertical {
		return ax == bx && ay != by &&
			line.X >= ba.Min.X-1e-6 && line.X <= ba.Max.X+1e-6 && line.X >= bb.Min.X-1e-6 && line.X <= bb.Max.X+1e-6
	}
	return ay == by && ax != bx &&
		line.Y >= ba.Min.Y-1e-6 && line.Y <= ba.Max.Y+1e-6 && line.Y >= bb.Min.Y-1e-6 && line.Y <= bb.Max.Y+1e-6
}

// eagleSeq orders a signal's connections as Eagle's Route pass seems to
// (multi-pad signals): in Prim's order from the signal's pad
// with the smallest x+y, each connection's place that of the shortest one
// at or after it in that order, so a long connection whose sequence
// reaches a short one is laid in the short one's place. Ties keep the
// sequence order within a signal and the length order of the signals'
// first connections between them.
func (r *router) eagleSeq() {
	bySig := map[*signal][]*connection{}
	var sigs []*signal
	for _, c := range r.conns {
		if bySig[c.sig] == nil {
			sigs = append(sigs, c.sig)
		}
		bySig[c.sig] = append(bySig[c.sig], c)
	}
	key := map[*connection]float64{}
	pos := map[*connection]int{}
	sum := func(t *term) float64 { return t.at.X + t.at.Y }
	for _, s := range sigs {
		cs := bySig[s]
		used := make([]bool, len(cs))
		reached := map[int]bool{}
		var seq []*connection
		for len(seq) < len(cs) {
			best := -1
			for j, c := range cs {
				if used[j] || reached[c.a.index] == reached[c.b.index] {
					continue
				}
				if best < 0 || c.length < cs[best].length {
					best = j
				}
			}
			if best < 0 {
				// A new tree (the start, or a forest): from the smallest x+y
				// of the connections left.
				var start *term
				for j, c := range cs {
					if used[j] {
						continue
					}
					for _, t := range []*term{c.a, c.b} {
						if start == nil || sum(t) < sum(start)-1e-9 {
							start = t
						}
					}
				}
				reached[start.index] = true
				continue
			}
			used[best] = true
			seq = append(seq, cs[best])
			reached[cs[best].a.index], reached[cs[best].b.index] = true, true
		}
		m := math.Inf(1)
		for k := len(seq) - 1; k >= 0; k-- {
			m = math.Min(m, seq[k].length)
			key[seq[k]], pos[seq[k]] = m, k
		}
	}
	first := map[*signal]int{}
	for i, s := range sigs {
		first[s] = i
	}
	sort.SliceStable(r.conns, func(i, j int) bool {
		a, b := r.conns[i], r.conns[j]
		if key[a] != key[b] {
			return key[a] < key[b]
		}
		if a.sig != b.sig {
			return first[a.sig] < first[b.sig]
		}
		return pos[a] < pos[b]
	})
}
