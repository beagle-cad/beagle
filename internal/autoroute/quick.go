package autoroute

import (
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// The quick router (QROUTEAIRWIRE, QROUTESIGNAL, QROUTEMULTI, QROUTESMOOTH,
// the completion of ROUTEDIFF) routes chosen airwires on the board as it
// is: existing copper stays where it is, nothing is ripped up. It uses the
// autorouter's grid search with costs of its own (the active layer first,
// vias dear) and then pulls the found track straight where the clearances
// allow, so the tracks are not tied to the grid.

// QuickConn is one airwire to route: its signal and its ends. The track
// runs from From to To.
type QuickConn struct {
	Signal   string
	From, To geom.Pt
	// Strict starts the track at From itself, not anywhere on the copper
	// connected to it (completing a track that ends there).
	Strict bool
}

// QuickOptions select what Quick routes and how.
type QuickOptions struct {
	// Conns are single airwires to route.
	Conns []QuickConn
	// Signals are routed completely (all their airwires).
	Signals []string
	// Layer is the active layer, which the tracks prefer.
	Layer int
	// Layers limits the copper layers used (none: all of the layer setup).
	Layers []int
	// Width and Drill are the least track width and via drill (mm); the
	// signals' net classes and the design rules may ask for more.
	Width, Drill float64
}

// QuickResult tells what Quick did.
type QuickResult struct {
	Routed, Failed int
	// Signals lists the signals that got new copper.
	Signals []string
}

// qseg and qvia are the copper Quick has laid (as it goes on the board).
type qseg struct {
	sig *signal
	li  int
	a   geom.Pt
	b   geom.Pt
}

type qvia struct {
	sig *signal
	at  geom.Pt
}

type quick struct {
	r     *router
	segs  []qseg
	vias  []qvia
	out   map[*signal][]eagle.Elem
	order []*signal
}

// Quick routes airwires of a board in place.
func Quick(f *eagle.File, opt QuickOptions) (QuickResult, error) {
	var res QuickResult
	if f == nil || f.Drawing == nil || f.Drawing.Board == nil {
		return res, errors.New("quick route: not a board")
	}
	b := f.Drawing.Board
	if b.Signals == nil || len(b.Signals.Signals) == 0 {
		return res, nil
	}
	rl := rules.New()
	if b.Designrules != nil {
		rl = rules.FromEagle(b.Designrules)
	}
	restore := raiseClasses(b, rl, opt.Width, opt.Drill)
	defer restore()

	params := FromBoard(b).WithDefaults()
	allowed := map[int]bool{}
	for _, l := range copperLayers(rl) {
		if len(opt.Layers) == 0 {
			allowed[l] = true
		}
		for _, x := range opt.Layers {
			if x == l {
				allowed[l] = true
			}
		}
	}
	for l := 1; l <= 16; l++ {
		v := "0"
		if allowed[l] {
			v = "*"
		}
		params.Set("Default", "PrefDir."+strconv.Itoa(l), v)
	}
	st := DefaultStrategy()
	st.Name = "quick"
	st.CellState = true
	st.ChangeDirPerTurn = true
	st.PadImpact = 0
	st.GridMM = quickGrid(f, b, rl)
	r := &router{file: f, board: b, rules: rl, params: params, strat: st}
	r.setup()
	if len(r.layers) == 0 {
		return res, errors.New("quick route: no routing layer")
	}
	r.initSearch()
	q := &quick{r: r, out: map[*signal][]eagle.Elem{}}

	byName := map[string]*signal{}
	for _, s := range r.signals {
		byName[strings.ToUpper(s.src.Name)] = s
	}
	r.selected = map[*signal]bool{}
	for _, c := range opt.Conns {
		s := byName[strings.ToUpper(c.Signal)]
		if s == nil {
			res.Failed++
			continue
		}
		r.selected[s] = true
		from, to := r.termAt(s, c.From), r.termAt(s, c.To)
		if from == nil || to == nil {
			res.Failed++
			continue
		}
		var strict *geom.Pt
		if c.Strict {
			strict = &c.From
		}
		if q.connect(s, from, to, opt.Layer, strict) {
			res.Routed++
		} else {
			res.Failed++
		}
	}
	for _, name := range opt.Signals {
		s := byName[strings.ToUpper(name)]
		if s == nil {
			continue
		}
		r.selected[s] = true
		for _, cn := range r.conns {
			if cn.sig != s {
				continue
			}
			// The airwire runs from the tree end (b) to the end it adds.
			if q.connect(s, cn.b, cn.a, opt.Layer, nil) {
				res.Routed++
			} else {
				res.Failed++
			}
		}
	}
	for _, s := range q.order {
		s.src.Items = append(s.src.Items, q.out[s]...)
		res.Signals = append(res.Signals, s.src.Name)
	}
	return res, nil
}

// raiseClasses gives the board's net classes at least the given track
// width and via drill (and the design rules' minimums) while Quick runs.
func raiseClasses(b *eagle.Board, rl *rules.Rules, width, drill float64) func() {
	old := b.Classes
	cs := eagle.NewClasses()
	if old != nil {
		cs = eagle.Clone(old)
	}
	have := map[int]bool{}
	for _, c := range cs.Classes {
		have[c.Number] = true
	}
	if b.Signals != nil {
		for _, s := range b.Signals.Signals {
			if !have[s.Class] {
				c := eagle.NewClass()
				c.Number, c.Name = s.Class, "class"+strconv.Itoa(s.Class)
				cs.Classes = append(cs.Classes, c)
				have[s.Class] = true
			}
		}
	}
	w := math.Max(width, rl.Get("msWidth").MM())
	d := math.Max(drill, rl.Get("msDrill").MM())
	for _, c := range cs.Classes {
		if c.Width.MM() < w {
			c.Width = eagle.FromMM(w)
		}
		if c.Drill.MM() < d {
			c.Drill = eagle.FromMM(d)
		}
	}
	b.Classes = cs
	return func() { b.Classes = old }
}

// quickGrid returns the search grid: half the pitch of the widest class
// (track width and clearance), coarser on large boards.
func quickGrid(f *eagle.File, b *eagle.Board, rl *rules.Rules) float64 {
	w := rl.Get("msWidth").MM()
	if b.Classes != nil {
		for _, c := range b.Classes.Classes {
			w = math.Max(w, c.Width.MM())
		}
	}
	step := math.Max((w+rl.Get("mdWireWire").MM())/2, 0.05)
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	area := geom.EmptyRect()
	for i := range sc.Items {
		if it := &sc.Items[i]; it.Layer == 20 {
			area = area.Union(it.Shape.Bounds())
		}
	}
	if area.Empty() {
		area = sc.Bounds
	}
	if !area.Empty() {
		for (area.W()/step+1)*(area.H()/step+1) > 2e6 {
			step *= 1.25
		}
	}
	return step
}

// layersOf returns the routed layers (indexes) a terminal has copper on.
func (q *quick) layersOf(s *signal, t *term) []int {
	r := q.r
	var out []int
	for li := range r.layers {
		if t.through {
			out = append(out, li)
			continue
		}
		for _, a := range s.tcover[li] {
			if a.t == t {
				out = append(out, li)
				break
			}
		}
	}
	return out
}

// connect routes one airwire of a signal, from one terminal to another.
func (q *quick) connect(s *signal, from, to *term, active int, strict *geom.Pt) bool {
	r := q.r
	pf, pt := r.pieceOf(from), r.pieceOf(to)
	if pf == pt {
		return true // connected already
	}
	// A layer both ends have copper on is used alone if possible (the
	// active one first); otherwise the track stays on the active layer
	// as far as it can.
	pref := -1
	if li, ok := r.layerIdx[active]; ok {
		pref = li
	}
	lf, lt := q.layersOf(s, from), q.layersOf(s, to)
	var common []int
	for _, a := range lf {
		for _, b := range lt {
			if a == b {
				common = append(common, a)
			}
		}
	}
	other, via := int32(2), int32(40)
	if len(common) > 0 {
		other, via = 3, 200
		found := false
		for _, li := range common {
			if li == pref {
				found = true
			}
		}
		if !found {
			pref = common[0]
		}
	}
	c := r.costsFor("Route")
	c.vias = len(r.layers) > 1
	c.padImpact, c.smdImpact, c.polygon, c.hugging = 0, 0, 0, 0
	c.via = max(c.via, via)
	c.changeDir = max(c.changeDir, 2)
	for li := range c.base {
		c.base[li] = other
		if li == pref || pref < 0 {
			c.base[li] = 0
		}
	}
	var rt *route
	if strict != nil {
		rt = q.connectStrict(s, from, *strict, pt, c)
	} else {
		rt = r.connect(s, pf, pt, c, false, 0)
	}
	if rt == nil {
		return false
	}
	q.place(rt)
	return true
}

// connectStrict searches a route from the cells where a terminal meets
// the point at (or, failing that, any cell of the terminal) to the piece
// goal; like router.connect otherwise.
func (q *quick) connectStrict(s *signal, from *term, at geom.Pt, goal int, c *costs) *route {
	r := q.r
	tc, rc := r.comps(s)
	n := r.g.cells()
	qr := &query{s: s, c: c}
	var loose []int
	for li := range r.layers {
		for cell, a := range s.tcover[li] {
			switch {
			case a.t == from:
				loose = append(loose, li*n+cell)
				if a.at.Dist(at) < 1e-6 {
					qr.starts = append(qr.starts, li*n+cell)
				}
			case tc[a.t.index] == goal:
				qr.goals = append(qr.goals, li*n+cell)
			}
		}
		for cell, rt := range s.rcover[li] {
			if rc[rt] == goal {
				qr.goals = append(qr.goals, li*n+cell)
			}
		}
	}
	if len(qr.starts) == 0 {
		qr.starts = loose
	}
	if len(qr.starts) == 0 || len(qr.goals) == 0 {
		return nil
	}
	sort.Ints(qr.starts)
	sort.Ints(qr.goals)
	path := r.search(qr)
	if path == nil {
		return nil
	}
	rt := &route{sig: s, path: path}
	endAt := func(st step, want func(*term) bool) endRef {
		if a, ok := s.tcover[st.li][st.cell]; ok && want(a.t) {
			return endRef{t: a.t, at: a.at, stub: a.stub}
		}
		if o, ok := s.rcover[st.li][st.cell]; ok && rc[o] == goal {
			return endRef{r: o, at: r.g.pt(st.cell)}
		}
		return endRef{at: r.g.pt(st.cell)}
	}
	rt.ends[0] = endAt(path[0], func(t *term) bool { return tc[t.index] == goal })
	rt.ends[1] = endAt(path[len(path)-1], func(t *term) bool { return t == from })
	return rt
}

// layerRun is a route's track on one layer, from one via or end to the next.
type layerRun struct {
	li  int
	pts []geom.Pt
}

// place straightens a found route and puts it on the board.
func (q *quick) place(rt *route) {
	r := q.r
	s := rt.sig
	p := rt.path
	// The path runs from the goal back to the start: turn it around.
	steps := make([]step, len(p))
	for i := range p {
		steps[i] = p[len(p)-1-i]
	}
	var runs []layerRun
	var vias []geom.Pt
	cur := layerRun{li: steps[0].li}
	if e := rt.ends[1]; e.stub {
		cur.pts = append(cur.pts, e.at)
	}
	for i, st := range steps {
		at := r.g.pt(st.cell)
		if i > 0 && st.li != steps[i-1].li {
			runs = append(runs, cur)
			vias = append(vias, at)
			cur = layerRun{li: st.li}
		}
		cur.pts = append(cur.pts, at)
	}
	if e := rt.ends[0]; e.stub {
		cur.pts = append(cur.pts, e.at)
	}
	runs = append(runs, cur)

	w := s.class.width
	var items []eagle.Elem
	for _, rn := range runs {
		pts := q.straighten(s, rn.li, corners(rn.pts))
		for i := 0; i+1 < len(pts); i++ {
			a, b := pts[i], pts[i+1]
			if a.Eq(b, 1e-6) {
				continue
			}
			wire := eagle.NewWire()
			wire.X1, wire.Y1 = eagle.FromMM(a.X), eagle.FromMM(a.Y)
			wire.X2, wire.Y2 = eagle.FromMM(b.X), eagle.FromMM(b.Y)
			wire.Width = eagle.FromMM(w)
			wire.Layer = r.layers[rn.li]
			items = append(items, wire)
			q.segs = append(q.segs, qseg{s, rn.li, a, b})
		}
	}
	ext := strconv.Itoa(r.layers[0]) + "-" + strconv.Itoa(r.layers[len(r.layers)-1])
	if cl := copperLayers(r.rules); len(cl) > 0 {
		ext = strconv.Itoa(cl[0]) + "-" + strconv.Itoa(cl[len(cl)-1])
	}
	for _, v := range vias {
		via := eagle.NewVia()
		via.X, via.Y = eagle.FromMM(v.X), eagle.FromMM(v.Y)
		via.Extent = ext
		via.Drill = eagle.FromMM(s.class.drill)
		items = append(items, via)
		q.vias = append(q.vias, qvia{s, v})
	}
	// The route counts as laid: its clearance zones keep the next routes
	// away, and the signal's pieces join.
	rt.laid = true
	s.routes = append(s.routes, rt)
	s.compsOK = false
	r.routes = append(r.routes, rt)
	n := len(q.segs) - countWires(items)
	q.zones(s, q.segs[n:], vias)
	if _, ok := q.out[s]; !ok {
		q.order = append(q.order, s)
	}
	q.out[s] = append(q.out[s], items...)
}

func countWires(items []eagle.Elem) int {
	n := 0
	for _, it := range items {
		if _, ok := it.(*eagle.Wire); ok {
			n++
		}
	}
	return n
}

// corners drops the points of a track where it goes straight on.
func corners(pts []geom.Pt) []geom.Pt {
	var out []geom.Pt
	for _, p := range pts {
		if len(out) > 0 && out[len(out)-1].Eq(p, 1e-9) {
			continue
		}
		if len(out) >= 2 {
			a, b := out[len(out)-2], out[len(out)-1]
			d1, d2 := b.Sub(a), p.Sub(b)
			if math.Abs(d1.Cross(d2)) < 1e-9 && d1.Dot(d2) > 0 {
				out[len(out)-1] = p
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// straighten pulls a track tight: from each point it goes straight to the
// farthest later point it can reach in the clear.
func (q *quick) straighten(s *signal, li int, pts []geom.Pt) []geom.Pt {
	if len(pts) <= 2 {
		return pts
	}
	out := []geom.Pt{pts[0]}
	for i := 0; i < len(pts)-1; {
		j := len(pts) - 1
		for ; j > i+1; j-- {
			if q.clear(s, li, pts[i], pts[j]) {
				break
			}
		}
		out = append(out, pts[j])
		i = j
	}
	return out
}

// clear tells whether a track of a signal from a to b on a layer keeps its
// clearances to other signals' copper.
func (q *quick) clear(s *signal, li int, a, b geom.Pt) bool {
	r := q.r
	if !r.diagonalClear(s, li, a, b) {
		return false
	}
	// The cells along the track must be open, too (the zones hold copper
	// the exact index has not: the outline's outside, Quick's own tracks).
	cl := s.class
	ok := true
	r.g.capsule(a, b, r.g.step*0.5, func(i int) {
		if cl.fixed[li].blocks(i, s.id) || cl.route[li].blocks(i, s.id) {
			ok = false
		}
	})
	if !ok {
		return false
	}
	w := cl.width
	for _, o := range q.segs {
		if o.sig == s || o.li != li {
			continue
		}
		need := w/2 + o.sig.class.width/2 + r.gap(cl, "wire", "wire", o.sig.class.number) + margin
		if segDist(a, b, o.a, o.b) < need {
			return false
		}
	}
	for _, v := range q.vias {
		if v.sig == s {
			continue
		}
		need := w/2 + v.sig.class.dia/2 + r.gap(cl, "wire", "via", v.sig.class.number) + margin
		if geom.SegmentDist(v.at, a, b) < need {
			return false
		}
	}
	return true
}

// segDist is the distance between two segments.
func segDist(a, b, c, d geom.Pt) float64 {
	if segmentsCross(a, b, c, d) {
		return 0
	}
	return math.Min(math.Min(geom.SegmentDist(a, c, d), geom.SegmentDist(b, c, d)),
		math.Min(geom.SegmentDist(c, a, b), geom.SegmentDist(d, a, b)))
}

// zones adds the clearance zones of placed copper for every class (as
// zonesFor does for a route's own geometry).
func (q *quick) zones(s *signal, segs []qseg, vias []geom.Pt) {
	r := q.r
	w, dia, num := s.class.width, s.class.dia, s.class.number
	nl := len(r.layers)
	for _, v := range vias {
		r.g.capsule(v, v, r.maxDrill+r.mdDrill-1e-4, func(i int) { r.vdrill[i]++ })
	}
	for _, c := range r.classes {
		add := func(z *zones) func(int) { return func(i int) { z.add(i, s.id) } }
		track := func(a, b geom.Pt, rad float64, li int) {
			r.g.capsule(a, b, rad-1e-4, add(c.route[li]))
			r.mg.capsule(a, b, rad-1e-4, add(c.route[nl+li]))
		}
		for _, sg := range segs {
			track(sg.a, sg.b, w/2+r.gap(c, "wire", "wire", num)+c.width/2+margin, sg.li)
			r.g.capsule(sg.a, sg.b, w/2+r.gap(c, "via", "wire", num)+c.dia/2+margin, add(c.vroute))
		}
		for _, v := range vias {
			for li := range r.layers {
				track(v, v, dia/2+r.gap(c, "wire", "via", num)+c.width/2+margin, li)
			}
			vv := math.Max(dia/2+r.gap(c, "via", "via", num)+c.dia/2, s.class.drill/2+r.rules.Get("mdDrill").MM()+c.drill/2)
			r.g.capsule(v, v, vv+margin, add(c.vroute))
		}
	}
}
