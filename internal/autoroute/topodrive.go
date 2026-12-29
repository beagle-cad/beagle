package autoroute

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"beagle/internal/geom"
)

var topoDebug = os.Getenv("BEAGLE_TOPODEBUG") != ""

// topTopo is the TopRouter pass on the topological router (topo.go):
// signals in order, each laid whole or not at all, a connection on Top
// unless its way there is much longer (Strategy.TopLayer1K). At the end
// the tracks are pulled tight once more and laid as routes.
func (r *router) topTopo(order []*signal, of map[*signal][]*connection) {
	tp := r.newTopo()
	type laid struct {
		L  *topoLayer
		id int32
	}
	for _, s := range order {
		if r.stopped() {
			return
		}
		// The signal's pieces, joined as its tracks are laid.
		parent := map[*term]*term{}
		var find func(t *term) *term
		find = func(t *term) *term {
			if p, ok := parent[t]; ok && p != t {
				root := find(p)
				parent[t] = root
				return root
			}
			return t
		}
		pieceRoot := map[int]*term{}
		for _, t := range s.terms {
			p := r.pieceOf(t)
			if rt, ok := pieceRoot[p]; ok {
				parent[t] = rt
			} else {
				pieceRoot[p] = t
			}
		}
		var done []laid
		ok := true
		for _, cn := range of[s] {
			if find(cn.a) == find(cn.b) {
				continue
			}
			// Pad to pad, the airwire's (Strategy.TopPieces: from any
			// terminal of one piece to any of the other, which lays more of
			// Eagle's connections, but more signals Eagle leaves too).
			ga, gb := []*term{cn.a}, []*term{cn.b}
			if r.strat.TopPieces {
				ga, gb = nil, nil
				ra, rb := find(cn.a), find(cn.b)
				for _, t := range s.terms {
					switch find(t) {
					case ra:
						ga = append(ga, t)
					case rb:
						gb = append(gb, t)
					}
				}
			}
			L, id := tp.connect(s, cn, ga, gb)
			if L == nil {
				ok = false
				break
			}
			done = append(done, laid{L, id})
			parent[find(cn.a)] = find(cn.b)
		}
		if !ok {
			for i := len(done) - 1; i >= 0; i-- {
				tp.remove(done[i].L, done[i].id)
			}
		}
	}
	for _, L := range tp.layers {
		if L == nil {
			continue
		}
		for id, tr := range L.tracks {
			if !tr.alive {
				continue
			}
			pts := tp.tighten(L, int32(id), tr.pts)
			tp.unindex(L, int32(id))
			tr.pts = pts
			tp.index(L, int32(id))
		}
		for _, tr := range L.tracks {
			if tr.alive {
				r.lay(r.topoRoute(L, tr))
			}
		}
	}
}

// connect lays one connection: on Top first (Strategy.TopLayer1), else on
// the layer where it is shortest. It returns the layer and the track, or
// nil.
func (tp *topo) connect(s *signal, cn *connection, ga, gb []*term) (*topoLayer, int32) {
	r := tp.r
	limit := cn.length*r.strat.TopFactor + 1
	type found struct {
		L *topoLayer
		p *tpath
	}
	var top, other found
	for li := range r.layers {
		L := tp.layer(li)
		p := tp.search(L, s, ga, gb, limit)
		if p == nil {
			continue
		}
		if li == 0 {
			top = found{L, p}
		} else if other.p == nil || p.cost < other.p.cost {
			other = found{L, p}
		}
	}
	var order []found
	switch {
	case top.p == nil:
		order = []found{other}
	case other.p == nil:
		order = []found{top}
	case r.strat.TopLayer1 && (r.strat.TopLayer1K == 0 || top.p.cost <= r.strat.TopLayer1K*other.p.cost):
		order = []found{top, other}
	case r.strat.TopLayer1:
		order = []found{other, top}
	case top.p.cost <= other.p.cost:
		order = []found{top, other}
	default:
		order = []found{other, top}
	}
	for _, f := range order {
		if f.p == nil {
			continue
		}
		if id := tp.place2(f.L, s, cn, f.p); id >= 0 {
			return f.L, id
		}
		if topoDebug {
			fmt.Fprintf(os.Stderr, "topo %s %v-%v layer %d: not legal\n", s.src.Name, cn.a.at, cn.b.at, f.L.li)
		}
	}
	if topoDebug {
		fmt.Fprintf(os.Stderr, "topo %s %v-%v len %.2f: top %v other %v\n", s.src.Name, cn.a.at, cn.b.at, cn.length, top.p != nil, other.p != nil)
		if f := os.Getenv("BEAGLE_TOPOSVG"); f != "" && top.p == nil && other.p == nil {
			tp.svg(tp.layer(0), strings.ReplaceAll(f, "%s", "noway_"+strings.ReplaceAll(s.src.Name, "/", "_")), []geom.Pt{cn.a.at, cn.b.at}, nil)
		}
	}
	return nil, -1
}

// place2 commits a found path and shapes it and the tracks it moves
// aside; when any of them would break the rules it is taken back.
func (tp *topo) place2(L *topoLayer, s *signal, cn *connection, p *tpath) int32 {
	id := tp.commit(L, s, p)
	tr := L.tracks[id]
	// The tracks it may push: those crossing the edges of the triangles
	// it runs through.
	near := map[int32]bool{id: true}
	for _, t := range tr.tris {
		for _, e := range L.tedges[t] {
			for _, x := range L.edges[e].cross {
				near[L.cross[x].track] = true
			}
		}
	}
	ids := make([]int32, 0, len(near))
	for k := range near {
		ids = append(ids, k)
	}
	slices.Sort(ids) // the same result every run
	oldPos := map[int32][]float64{}
	oldPts := map[int32][]geom.Pt{}
	for _, k := range ids {
		t := L.tracks[k]
		ps := make([]float64, len(t.cross))
		for i, x := range t.cross {
			ps[i] = L.cross[x].pos
		}
		oldPos[k] = ps
		oldPts[k] = append([]geom.Pt(nil), t.pts...)
	}
	tp.relax(L, ids, 40)
	for _, k := range ids {
		tp.unindex(L, k)
		L.tracks[k].pts = tp.shape(L, k)
		tp.index(L, k)
	}
	set := func(k int32, pts []geom.Pt) {
		tp.unindex(L, k)
		L.tracks[k].pts = pts
		tp.index(L, k)
	}
	fail := func(k int32) {
		if !topoDebug {
			return
		}
		fmt.Fprintf(os.Stderr, "topo %s: %s's %v-%v too near %s\n", s.src.Name, L.tracks[k].sig.src.Name, tp.failA, tp.failB, tp.failWhy)
		if os.Getenv("BEAGLE_TOPODEBUG") == "2" {
			for _, x := range L.tracks[k].cross {
				c := &L.cross[x]
				ed := &L.edges[c.e]
				lo, hi := tp.room(L, x)
				elo, ehi := tp.ends(L, c.e, L.tracks[k].cls)
				ou, ov := &tp.r.topoObs[L.vobs[ed.u]], &tp.r.topoObs[L.vobs[ed.v]]
				fmt.Fprintf(os.Stderr, "   cross e%d %v(%d %s) %v(%d %s) len %.3f n %d ends %.3f..%.3f room %.3f..%.3f pos %.3f at %v\n", c.e, L.d.pts[ed.u], ou.owner, ou.kind, L.d.pts[ed.v], ov.owner, ov.kind, ed.length, len(ed.cross), elo, ehi, lo, hi, c.pos, L.crossPt(x))
			}
		}
		if f := os.Getenv("BEAGLE_TOPOSVG"); f != "" {
			tp.svg(L, strings.ReplaceAll(f, "%s", strings.ReplaceAll(s.src.Name, "/", "_")), L.tracks[k].pts, []geom.Pt{tp.failA, tp.failB})
		}
	}
	shaped := map[int32][]geom.Pt{}
	for _, k := range ids {
		shaped[k] = L.tracks[k].pts
	}
	// The new track first, then the tracks it pushes, each shaped anew;
	// failing that, a pushed track keeps its old shape where that still
	// keeps the rules.
	for mode := 0; mode < 2 && !tp.r.strat.TopNoPush; mode++ {
		for _, k := range ids {
			set(k, shaped[k])
		}
		ok := true
		order := append([]int32{id}, ids...)
		for n, k := range order {
			if n > 0 && k == id {
				continue
			}
			if k != id && mode == 1 {
				cur := L.tracks[k].pts
				set(k, oldPts[k])
				if tp.legalShape(L, k, oldPts[k]) {
					continue
				}
				set(k, cur)
			}
			pts, good := tp.repair(L, k, L.tracks[k].pts)
			set(k, pts)
			if !good {
				ok = false
				fail(k)
				break
			}
		}
		if ok {
			for _, k := range ids {
				if !tp.legalShape(L, k, L.tracks[k].pts) {
					ok = false
					fail(k)
					break
				}
			}
		}
		if ok {
			return id
		}
	}
	// Last: nothing pushed, the new track alone in the room the others
	// leave where they are.
	restore := func() {
		for _, k := range ids {
			if k == id {
				continue
			}
			t := L.tracks[k]
			for i, x := range t.cross {
				L.cross[x].pos = oldPos[k][i]
			}
			set(k, oldPts[k])
		}
	}
	restore()
	fits := true
	for _, x := range tr.cross {
		if lo, hi := tp.room(L, x); lo > hi {
			fits = false
			break
		}
		tp.place(L, x)
	}
	if fits {
		tp.relax(L, []int32{id}, 40)
		set(id, tp.shape(L, id))
		if pts, good := tp.repair(L, id, tr.pts); good {
			set(id, pts)
			return id
		}
		fail(id)
	}
	// Back as it was.
	tp.remove(L, id)
	for _, k := range ids {
		if k == id {
			continue
		}
		t := L.tracks[k]
		for i, x := range t.cross {
			L.cross[x].pos = oldPos[k][i]
		}
		tp.unindex(L, k)
		t.pts = oldPts[k]
		tp.index(L, k)
	}
	return -1
}

// topoRoute is a laid track as a route: its shape, the cells along it.
func (r *router) topoRoute(L *topoLayer, tr *ttrack) *route {
	li := L.li
	pts := tr.pts
	var cells []step
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		n := int(math.Ceil(a.Dist(b)/(r.g.step/3))) + 1
		for k := 0; k <= n; k++ {
			c := r.g.nearest(lerp(a, b, float64(k)/float64(n)))
			if len(cells) == 0 || c != cells[len(cells)-1].cell {
				cells = append(cells, step{li, c})
			}
		}
	}
	if len(cells) == 0 {
		cells = []step{{li, r.g.nearest(pts[0])}}
	}
	rt := &route{sig: tr.sig, path: cells, free: pts, cls: r.topCls}
	rt.gridPath = append([]step(nil), cells...)
	rt.ends[0] = endRef{t: tr.ta, at: tr.ta.at}
	rt.ends[1] = endRef{t: tr.tb, at: tr.tb.at}
	return rt
}
