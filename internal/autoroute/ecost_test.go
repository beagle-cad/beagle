package autoroute

import (
	"fmt"
	"math"
	"os"
	"sort"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// TestEagleCost compares the cost models: on an Eagle result (ECOST_BRD),
// each signal of one connection is taken off and routed by Beagle with
// every other signal's Eagle copper in place; Eagle's path and Beagle's
// are priced with Beagle's Route costs (the steps inside the pads left
// out). Where Eagle's path costs more, Beagle's costs disagree with
// Eagle's on that connection. ECOST_SET: strategy fields; ECOST_PASS: the
// pass whose costs price the paths (Route).
func TestEagleCost(t *testing.T) {
	path := os.Getenv("ECOST_BRD")
	if path == "" {
		t.Skip("ECOST_BRD not set")
	}
	f0, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	type tally struct{ orth, diag, nonPref, turns, vias, pad, hug int }
	var sumE, sumB int64
	var less, same, more, skipped int
	var te, tb tally
	for _, s0 := range f0.Drawing.Board.Signals.Signals {
		pads := 0
		for _, it := range s0.Items {
			if _, ok := it.(*eagle.Contactref); ok {
				pads++
			}
		}
		if pads < 2 {
			continue
		}
		g, _ := eagle.ReadFile(path)
		var sg *eagle.Signal
		for _, s := range g.Drawing.Board.Signals.Signals {
			if s.Name == s0.Name {
				sg = s
			}
		}
		var wires []*eagle.Wire
		var vias []*eagle.Via
		var keep []eagle.Elem
		for _, it := range sg.Items {
			switch o := it.(type) {
			case *eagle.Wire:
				wires = append(wires, o)
				continue
			case *eagle.Via:
				vias = append(vias, o)
				continue
			}
			keep = append(keep, it)
		}
		if len(wires) == 0 {
			continue
		}
		sg.Items = keep
		p := FromBoard(g.Drawing.Board).WithDefaults()
		st := EagleVariants(p)[0]
		st.Name, st.OuterDirs, st.GridMM, st.Retry = "diag", "", 0, 0
		st.Params = p
		st.PadCentreExtend = false
		if v := os.Getenv("ECOST_SET"); v != "" {
			if err := st.Set(v); err != nil {
				t.Fatal(err)
			}
		}
		keepGrids = true
		r, err := run(g, []string{s0.Name}, st, nil, nil, nil, nil, 0, nil)
		keepGrids = false
		if err != nil {
			t.Fatal(err)
		}
		r.initSearch()
		pass := "Route"
		if v := os.Getenv("ECOST_PASS"); v != "" {
			pass = v // price with another pass's costs (Optimize1, ...)
		}
		c := r.costsFor(pass)
		var sig *signal
		for _, s := range r.signals {
			if s.src.Name == s0.Name {
				sig = s
			}
		}
		trim := func(p []step) []step {
			in := func(st step) bool {
				a, ok := sig.tcover[st.li][st.cell]
				return ok && a.t.pad
			}
			for len(p) > 1 && in(p[0]) && in(p[1]) {
				p = p[1:]
			}
			for len(p) > 1 && in(p[len(p)-1]) && in(p[len(p)-2]) {
				p = p[:len(p)-1]
			}
			return p
		}
		count := func(p []step, tl *tally) {
			d := noDir
			for i := 1; i < len(p); i++ {
				a, b := p[i-1], p[i]
				if a.cell == b.cell {
					tl.vias++
					d = noDir
					continue
				}
				ax, ay := r.g.xy(a.cell)
				bx, by := r.g.xy(b.cell)
				k := 0
				for ; k < 8 && (dirX[k] != bx-ax || dirY[k] != by-ay); k++ {
				}
				if k == 8 {
					continue
				}
				if k%2 == 1 {
					tl.diag++
				} else {
					tl.orth++
				}
				if c.dir[b.li][k] > 0 {
					tl.nonPref++
				}
				if d != noDir && d != k {
					tl.turns++
				}
				if r.nearPad[b.li][b.cell] || r.nearSmd[b.li][b.cell] {
					tl.pad++
				}
				if r.hugs(&query{s: sig}, b.li, bx, by, k) {
					tl.hug++
				}
				d = k
			}
		}
		eps := eaglePaths(r, wires, vias)
		var bps [][]step
		for _, rt := range r.routes {
			if rt.sig == sig && rt.laid {
				bps = append(bps, rt.path)
			}
		}
		if eps == nil || len(bps) == 0 || r.pieces(sig) > 1 {
			skipped++
			continue
		}
		var ce, cb int32
		var e1, b1 tally
		show := os.Getenv("ECOST_SIG") == s0.Name
		for _, p := range eps {
			p = trim(p)
			ce += r.pathCost(c, p)
			count(p, &e1)
			if show {
				fmt.Printf("  Eagle  %v L%d - %v L%d: cost %d, %d steps\n", r.g.pt(p[0].cell), p[0].li, r.g.pt(p[len(p)-1].cell), p[len(p)-1].li, r.pathCost(c, p), len(p))
			}
		}
		for _, p := range bps {
			p = trim(p)
			cb += r.pathCost(c, p)
			count(p, &b1)
			if show {
				fmt.Printf("  Beagle %v L%d - %v L%d: cost %d, %d steps\n", r.g.pt(p[0].cell), p[0].li, r.g.pt(p[len(p)-1].cell), p[len(p)-1].li, r.pathCost(c, p), len(p))
			}
		}
		te = tally{te.orth + e1.orth, te.diag + e1.diag, te.nonPref + e1.nonPref, te.turns + e1.turns, te.vias + e1.vias, te.pad + e1.pad, te.hug + e1.hug}
		tb = tally{tb.orth + b1.orth, tb.diag + b1.diag, tb.nonPref + b1.nonPref, tb.turns + b1.turns, tb.vias + b1.vias, tb.pad + b1.pad, tb.hug + b1.hug}
		switch {
		case cb < ce:
			less++
		case cb == ce:
			same++
		default:
			more++
		}
		sumE += int64(ce)
		sumB += int64(cb)
		fmt.Printf("%-10s Eagle %5d %+v  Beagle %5d %+v\n", s0.Name, ce, e1, cb, b1)
	}
	fmt.Printf("Eagle's paths %d, Beagle's %d; Beagle cheaper %d, equal %d, dearer %d, skipped %d\n", sumE, sumB, less, same, more, skipped)
	fmt.Printf("Eagle  %+v\nBeagle %+v\n", te, tb)
}

// eaglePaths turns a signal's Eagle copper into grid paths, one per
// chain of wires between pads, junctions and ends (vias join layers).
func eaglePaths(r *router, wires []*eagle.Wire, vias []*eagle.Via) [][]step {
	type node struct {
		li   int
		x, y int64
	}
	key := func(li int, p geom.Pt) node {
		return node{li, int64(math.Round(p.X * 1e4)), int64(math.Round(p.Y * 1e4))}
	}
	adj := map[node][]node{}
	pt := map[node]geom.Pt{}
	for _, w := range wires {
		li, ok := r.layerIdx[w.Layer]
		if !ok {
			return nil
		}
		a, b := geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}, geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()}
		ka, kb := key(li, a), key(li, b)
		if ka == kb {
			continue
		}
		pt[ka], pt[kb] = a, b
		adj[ka] = append(adj[ka], kb)
		adj[kb] = append(adj[kb], ka)
	}
	for _, v := range vias {
		p := geom.Pt{X: v.X.MM(), Y: v.Y.MM()}
		var at []node
		for li := range r.layers {
			if _, ok := pt[key(li, p)]; ok {
				at = append(at, key(li, p))
			}
		}
		for i := 1; i < len(at); i++ {
			adj[at[0]] = append(adj[at[0]], at[i])
			adj[at[i]] = append(adj[at[i]], at[0])
		}
	}
	type edge struct{ a, b node }
	used := map[edge]bool{}
	var out [][]step
	for n, l := range adj {
		if len(l) == 2 {
			continue
		}
		for _, m := range l {
			if used[edge{n, m}] {
				continue
			}
			chain := []node{n}
			prev, cur := n, m
			used[edge{prev, cur}], used[edge{cur, prev}] = true, true
			for {
				chain = append(chain, cur)
				if len(adj[cur]) != 2 {
					break
				}
				next := adj[cur][0]
				if next == prev {
					next = adj[cur][1]
				}
				prev, cur = cur, next
				used[edge{prev, cur}], used[edge{cur, prev}] = true, true
			}
			out = append(out, chainSteps(r, chain, func(n node) (int, geom.Pt) { return n.li, pt[n] }))
		}
	}
	return out
}

func chainSteps[N any](r *router, chain []N, at func(N) (int, geom.Pt)) []step {
	var out []step
	add := func(s step) {
		if len(out) > 0 && out[len(out)-1] == s {
			return
		}
		out = append(out, s)
	}
	for i, n := range chain {
		li, p := at(n)
		cell := r.g.nearest(p)
		if i == 0 {
			add(step{li, cell})
			continue
		}
		last := out[len(out)-1]
		if li != last.li {
			add(step{li, last.cell})
			continue
		}
		x, y := r.g.xy(last.cell)
		gx, gy := r.g.xy(cell)
		for x != gx || y != gy {
			x += sign(gx - x)
			y += sign(gy - y)
			add(step{li, r.g.index(x, y)})
		}
	}
	return out
}

// TestSeedRipup lays an Eagle result's copper (ECOST_BRD: Busses and
// Route without ripup) as Beagle's own routes, then runs Beagle's Route
// pass with Eagle's ripup settings on the connections left: whether
// Beagle's ripup finishes from Eagle's start.
func TestSeedRipup(t *testing.T) {
	path := os.Getenv("ECOST_BRD")
	if path == "" {
		t.Skip("ECOST_BRD not set")
	}
	f0, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := eagle.ReadFile(path)
	ripupAll(g)
	p := FromBoard(g.Drawing.Board).WithDefaults()
	if os.Getenv("ECOST_NORIP") == "" {
		p.Set("Route", "mnRipupLevel", "10")
	}
	frac := 1.0
	if v := os.Getenv("ECOST_FRAC"); v != "" {
		fmt.Sscan(v, &frac)
	}
	if b := p.Pass("Busses"); b != nil {
		b.Active = false
	}
	st := EagleVariants(p)[0]
	st.Name, st.OuterDirs, st.GridMM, st.Retry = "diag", "", 0, 0
	st.Params = p
	if v := os.Getenv("ECOST_SET"); v != "" {
		if err := st.Set(v); err != nil {
			t.Fatal(err)
		}
	}
	copper := map[string][2][]eagle.Elem{}
	for _, s := range f0.Drawing.Board.Signals.Signals {
		var w, v []eagle.Elem
		for _, it := range s.Items {
			switch it.(type) {
			case *eagle.Wire:
				w = append(w, it)
			case *eagle.Via:
				v = append(v, it)
			}
		}
		copper[s.Name] = [2][]eagle.Elem{w, v}
	}
	seeded := 0
	beforeRoute = func(r *router) {
		// ECOST_FRAC: only the signals with the shortest connections
		// (this share of them) get Eagle's copper.
		total := map[*signal]float64{}
		for _, c := range r.conns {
			total[c.sig] += c.length
		}
		sigs := append([]*signal(nil), r.signals...)
		sort.SliceStable(sigs, func(i, j int) bool { return total[sigs[i]] < total[sigs[j]] })
		sigs = sigs[:int(frac*float64(len(sigs))+0.5)]
		for _, s := range sigs {
			c := copper[s.src.Name]
			var wires []*eagle.Wire
			var vias []*eagle.Via
			for _, it := range c[0] {
				wires = append(wires, it.(*eagle.Wire))
			}
			for _, it := range c[1] {
				vias = append(vias, it.(*eagle.Via))
			}
			var mine []*route
			for _, ch := range eaglePaths(r, wires, vias) {
				if len(ch) < 2 {
					continue
				}
				rt := &route{sig: s, path: ch}
				r.lay(rt)
				mine = append(mine, rt)
			}
			for _, rt := range mine {
				for k, st := range [2]step{rt.path[0], rt.path[len(rt.path)-1]} {
					if a, ok := s.tcover[st.li][st.cell]; ok {
						rt.ends[k] = endRef{t: a.t, at: a.at, stub: a.stub}
						continue
					}
					rt.ends[k] = endRef{at: r.g.pt(st.cell)}
					for _, o := range mine {
						if o == rt {
							continue
						}
						for _, x := range o.path {
							if x.cell == st.cell {
								rt.ends[k] = endRef{r: o, at: r.g.pt(st.cell)}
							}
						}
					}
				}
			}
			s.compsOK = false
			seeded += len(mine)
		}
		fmt.Printf("seeded %d routes; unrouted before Beagle's Route pass: %d\n", seeded, r.unrouted())
	}
	defer func() { beforeRoute = nil }()
	stats, err := Route(g, Options{Strategies: []Strategy{st}, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, ps := range stats.Passes {
		fmt.Printf("%-10s routed %d ripups %d level %d total %d vias %d\n", ps.Name, ps.Routed, ps.Ripups, ps.MaxLevel, ps.MaxTotal, ps.Vias)
	}
	fmt.Printf("left %d of %d\n", stats.Summary.Unrouted, stats.Connections)
}
