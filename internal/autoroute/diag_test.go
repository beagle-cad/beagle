package autoroute

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// TestPassDiag routes PASS_BRD (an Eagle result from tools/eaglepass.py:
// the board holds the settings and passes) again with Beagle from no
// copper and compares, per signal, the airwires left, the vias and the
// track length. PASS_OUT: where Beagle's result goes. PASS_SET: strategy
// fields (Field=value,...).
func TestPassDiag(t *testing.T) {
	path := os.Getenv("PASS_BRD")
	if path == "" {
		t.Skip("PASS_BRD not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := eagle.ReadFile(path)
	ripupAll(g)
	p := FromBoard(g.Drawing.Board).WithDefaults()
	st := EagleVariants(p)[0]
	st.Name, st.OuterDirs, st.GridMM, st.Retry = "diag", "", 0, 0
	st.Params = p
	if v := os.Getenv("PASS_SET"); v != "" {
		if err := st.Set(v); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := Route(g, Options{Strategies: []Strategy{st}})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("Beagle grid %.4f mm\n", stats.Grid)
	for _, ps := range stats.Passes {
		fmt.Printf("Beagle %-10s ripups %d level %d total %d routed %d vias %d\n", ps.Name, ps.Ripups, ps.MaxLevel, ps.MaxTotal, ps.Routed, ps.Vias)
	}
	if out := os.Getenv("PASS_OUT"); out != "" {
		if err := eagle.WriteFile(out, g.Eagle); err != nil {
			t.Fatal(err)
		}
	}
	type sum struct {
		air, vias int
		length    float64
	}
	summarize := func(h *eagle.File) map[string]*sum {
		m := map[string]*sum{}
		for _, s := range h.Drawing.Board.Signals.Signals {
			x := &sum{}
			m[s.Name] = x
			for _, it := range s.Items {
				switch w := it.(type) {
				case *eagle.Wire:
					if w.Layer >= 1 && w.Layer <= 16 {
						x.length += math.Hypot(float64(w.X2-w.X1), float64(w.Y2-w.Y1))
					}
				case *eagle.Via:
					x.vias++
				}
			}
		}
		for _, a := range scene.Airwires(h.Drawing.Board, scene.Board(h.Eagle, scene.BoardOptions{})) {
			m[a.Signal.Name].air++
		}
		return m
	}
	e, b := summarize(f), summarize(g)
	var names []string
	for n := range e {
		names = append(names, n)
	}
	sort.Strings(names)
	var te, tb sum
	for _, n := range names {
		x, y := e[n], b[n]
		te.air += x.air
		tb.air += y.air
		te.vias += x.vias
		tb.vias += y.vias
		te.length += x.length
		tb.length += y.length
		mark := ""
		if x.air != y.air {
			mark = " AIR"
		}
		fmt.Printf("%-16s air %d/%d vias %2d/%2d length %7.1f/%7.1f%s\n", n, x.air, y.air, x.vias, y.vias, x.length, y.length, mark)
	}
	fmt.Printf("TOTAL (Eagle/Beagle) air %d/%d vias %d/%d length %.1f/%.1f\n", te.air, tb.air, te.vias, tb.vias, te.length, tb.length)
}

// TestPassDelta lists, per signal, the tracks of DELTA_A missing from
// DELTA_B and those of DELTA_B not in DELTA_A (two Eagle results).
func TestPassDelta(t *testing.T) {
	pa, pb := os.Getenv("DELTA_A"), os.Getenv("DELTA_B")
	if pa == "" || pb == "" {
		t.Skip("DELTA_A, DELTA_B not set")
	}
	wires := func(path string) (map[string]map[string]bool, *eagle.File) {
		f, err := eagle.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]map[string]bool{}
		for _, s := range f.Drawing.Board.Signals.Signals {
			m[s.Name] = map[string]bool{}
			for _, it := range s.Items {
				switch w := it.(type) {
				case *eagle.Wire:
					if w.Layer >= 1 && w.Layer <= 16 {
						a, b := fmt.Sprintf("%v,%v", w.X1, w.Y1), fmt.Sprintf("%v,%v", w.X2, w.Y2)
						if b < a {
							a, b = b, a
						}
						m[s.Name][fmt.Sprintf("L%d %s - %s", w.Layer, a, b)] = true
					}
				case *eagle.Via:
					m[s.Name][fmt.Sprintf("via %v,%v", w.X, w.Y)] = true
				}
			}
		}
		return m, f
	}
	a, fa := wires(pa)
	b, fb := wires(pb)
	air := func(f *eagle.File) map[string]int {
		m := map[string]int{}
		for _, x := range scene.Airwires(f.Drawing.Board, scene.Board(f.Eagle, scene.BoardOptions{})) {
			m[x.Signal.Name]++
		}
		return m
	}
	aa, ab := air(fa), air(fb)
	var names []string
	for n := range a {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		var gone, added []string
		for w := range a[n] {
			if !b[n][w] {
				gone = append(gone, w)
			}
		}
		for w := range b[n] {
			if !a[n][w] {
				added = append(added, w)
			}
		}
		if len(gone)+len(added) == 0 && aa[n] == ab[n] {
			continue
		}
		sort.Strings(gone)
		sort.Strings(added)
		fmt.Printf("%s: airwires %d -> %d, %d items gone, %d new\n", n, aa[n], ab[n], len(gone), len(added))
		if os.Getenv("DELTA_ITEMS") != "" {
			for _, w := range gone {
				fmt.Println("   -", w)
			}
			for _, w := range added {
				fmt.Println("   +", w)
			}
		}
	}
}

// TestPathCostDiag routes PASS_BRD as TestPassDiag does and prints, for
// signal PATH_SIGNAL, the Route cost of Beagle's path and of an L through
// the corner (x of its first end, y of its last end) on the same layer.
func TestPathCostDiag(t *testing.T) {
	path, name := os.Getenv("PASS_BRD"), os.Getenv("PATH_SIGNAL")
	if path == "" || name == "" {
		t.Skip("PASS_BRD, PATH_SIGNAL not set")
	}
	g, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ripupAll(g)
	p := FromBoard(g.Drawing.Board).WithDefaults()
	st := EagleVariants(p)[0]
	st.Name, st.OuterDirs, st.GridMM, st.Retry = "diag", "", 0, 0
	st.Params = p
	if v := os.Getenv("PASS_SET"); v != "" {
		if err := st.Set(v); err != nil {
			t.Fatal(err)
		}
	}
	keepGrids = true
	defer func() { keepGrids = false }()
	r, err := run(g, nil, st, nil, nil, nil, nil, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := r.costsFor("Route")
	for _, rt := range r.routes {
		if rt.sig.src.Name != name {
			continue
		}
		p := rt.path
		ax, ay := r.g.xy(p[0].cell)
		bx, by := r.g.xy(p[len(p)-1].cell)
		var l []step
		sx, sy := 1, 1
		if by < ay {
			sy = -1
		}
		if bx < ax {
			sx = -1
		}
		for y := ay; y != by; y += sy {
			l = append(l, step{p[0].li, r.g.index(ax, y)})
		}
		for x := ax; x != bx+sx; x += sx {
			l = append(l, step{p[0].li, r.g.index(x, by)})
		}
		fmt.Printf("%s: Beagle's path %d steps, cost %d; L %d steps, cost %d\n", name, len(p), r.pathCost(c, p), len(l), r.pathCost(c, l))
		for i, s := range p {
			x, y := r.g.xy(s.cell)
			fmt.Printf("  %d: L%d (%d,%d) nearPad %v\n", i, s.li, x, y, r.nearPad[s.li][s.cell])
		}
	}
}

// TestAirwiresLeft prints the airwires left on each board listed in
// AIR_LIST (one path per line): 0 means the board was routed completely.
func TestAirwiresLeft(t *testing.T) {
	list := os.Getenv("AIR_LIST")
	if list == "" {
		t.Skip("AIR_LIST not set")
	}
	data, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range strings.Fields(string(data)) {
		f, err := eagle.ReadFile(path)
		if err != nil {
			fmt.Printf("%s error %v\n", path, err)
			continue
		}
		n := len(scene.Airwires(f.Drawing.Board, scene.Board(f.Eagle, scene.BoardOptions{})))
		fmt.Printf("%s %d\n", path, n)
	}
}

// TestShapeCompare compares Eagle's and Beagle's tracks of single-signal
// boards (SHAPE_GLOB: directories with e/in.brd, Eagle's, and b.brd,
// Beagle's): the share of grid cells (SHAPE_GRID mm) both use, and how
// many of each one's long Top verticals (over 2 mm) run in line with one
// of the signal's own pads.
func TestShapeCompare(t *testing.T) {
	glob := os.Getenv("SHAPE_GLOB")
	if glob == "" {
		t.Skip("SHAPE_GLOB not set")
	}
	step := 0.1016
	if v := os.Getenv("SHAPE_GRID"); v != "" {
		fmt.Sscan(v, &step)
	}
	type shape struct {
		cells           map[[3]int]bool
		vias            int
		vert, vertInPad int
		vertLen         float64
	}
	read := func(path string) (*shape, bool) {
		f, err := eagle.ReadFile(path)
		if err != nil {
			return nil, false
		}
		sc := scene.Board(f.Eagle, scene.BoardOptions{})
		var padX []float64
		for _, it := range sc.Items {
			if it.Layer == 17 || it.Layer == 1 {
				if _, ok := it.Ref.(*eagle.Pad); ok {
					padX = append(padX, it.At.X)
				}
				if _, ok := it.Ref.(*eagle.Smd); ok {
					padX = append(padX, it.At.X)
				}
			}
		}
		sh := &shape{cells: map[[3]int]bool{}}
		for _, s := range f.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				switch w := it.(type) {
				case *eagle.Via:
					sh.vias++
				case *eagle.Wire:
					if w.Layer != 1 && w.Layer != 16 {
						continue
					}
					x1, y1, x2, y2 := w.X1.MM(), w.Y1.MM(), w.X2.MM(), w.Y2.MM()
					l := math.Hypot(x2-x1, y2-y1)
					n := int(l/step*2) + 1
					for k := 0; k <= n; k++ {
						x := x1 + (x2-x1)*float64(k)/float64(n)
						y := y1 + (y2-y1)*float64(k)/float64(n)
						sh.cells[[3]int{w.Layer, int(math.Round(x / step)), int(math.Round(y / step))}] = true
					}
				}
			}
		}
		// Vertical runs on Top from the cells (Beagle writes short pieces).
		cols := map[int][]int{}
		for c := range sh.cells {
			if c[0] == 1 {
				cols[c[1]] = append(cols[c[1]], c[2])
			}
		}
		for x, ys := range cols {
			sort.Ints(ys)
			start := 0
			for k := 1; k <= len(ys); k++ {
				if k < len(ys) && ys[k] == ys[k-1]+1 {
					continue
				}
				if l := float64(ys[k-1]-ys[start]) * step; l > 2 {
					sh.vert++
					sh.vertLen += l
					for _, px := range padX {
						if math.Abs(px-float64(x)*step) < 0.06 {
							sh.vertInPad++
							break
						}
					}
				}
				start = k
			}
		}
		return sh, true
	}
	dirs, _ := filepath.Glob(glob)
	sort.Strings(dirs)
	var sumJ float64
	var n, ev, evp, bv, bvp int
	for _, d := range dirs {
		e, ok1 := read(filepath.Join(d, "e", "in.brd"))
		b, ok2 := read(filepath.Join(d, os.Getenv("SHAPE_B")+".brd"))
		if !ok1 || !ok2 || len(e.cells) == 0 {
			continue
		}
		both := 0
		for c := range e.cells {
			if b.cells[c] {
				both++
			}
		}
		j := float64(both) / float64(len(e.cells)+len(b.cells)-both)
		sumJ += j
		n++
		ev += e.vert
		evp += e.vertInPad
		bv += b.vert
		bvp += b.vertInPad
		fmt.Printf("%-12s same cells %3.0f%%  vias E %d B %d  Top verticals in line with a pad: E %d/%d B %d/%d\n",
			filepath.Base(d), 100*j, e.vias, b.vias, e.vertInPad, e.vert, b.vertInPad, b.vert)
	}
	if n > 0 {
		fmt.Printf("%d signals: mean same cells %.0f%%; Top verticals in line with a pad: Eagle %d of %d, Beagle %d of %d\n",
			n, 100*sumJ/float64(n), evp, ev, bvp, bv)
	}
}

// TestAltPathDiag routes PASS_BRD and, for the ALT_ROUTE-th route (0-based)
// of PATH_SIGNAL, compares its cost with an alternative that keeps the
// route up to step ALT_STEP, then runs straight in x on that layer to
// column ALT_X and drops a via to the other layer: whether every cell of
// it is open, and its cost.
func TestAltPathDiag(t *testing.T) {
	path, name := os.Getenv("PASS_BRD"), os.Getenv("PATH_SIGNAL")
	if path == "" || name == "" {
		t.Skip("PASS_BRD, PATH_SIGNAL not set")
	}
	var which, upto, toX int
	fmt.Sscan(os.Getenv("ALT_ROUTE"), &which)
	fmt.Sscan(os.Getenv("ALT_STEP"), &upto)
	fmt.Sscan(os.Getenv("ALT_X"), &toX)
	g, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ripupAll(g)
	p := FromBoard(g.Drawing.Board).WithDefaults()
	st := EagleVariants(p)[0]
	st.Name, st.OuterDirs, st.GridMM, st.Retry = "diag", "", 0, 0
	st.Params = p
	keepGrids = true
	defer func() { keepGrids = false }()
	r, err := run(g, nil, st, nil, nil, nil, nil, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := r.costsFor("Route")
	k := 0
	for _, rt := range r.routes {
		if rt.sig.src.Name != name {
			continue
		}
		if k != which {
			k++
			continue
		}
		alt := append([]step(nil), rt.path[:upto+1]...)
		last := alt[len(alt)-1]
		x, y := r.g.xy(last.cell)
		dx := 1
		if toX < x {
			dx = -1
		}
		for x != toX {
			x += dx
			alt = append(alt, step{last.li, r.g.index(x, y)})
		}
		other := 1 - last.li
		alt = append(alt, step{other, r.g.index(x, y)})
		// Whether the alternative is open (only other signals block: the
		// route itself is laid, and its cells are the signal's own).
		q := &query{s: rt.sig}
		open := true
		for i, s := range alt {
			if hard, _ := r.blocked(q, s.li, s.cell); hard {
				ax, ay := r.g.xy(s.cell)
				fmt.Printf("  blocked at step %d L%d (%d,%d)\n", i, s.li, ax, ay)
				open = false
				break
			}
		}
		// Whether the last cell is one of the other piece's (a goal).
		_, rc := r.comps(rt.sig)
		goal := false
		for _, o := range rt.sig.routes {
			if o == rt {
				continue
			}
			for _, s := range o.path {
				if s.li == other && s.cell == alt[len(alt)-1].cell {
					goal = true
					fmt.Printf("  ends on route piece %d\n", rc[o])
				}
			}
		}
		vc := alt[len(alt)-1].cell
		vh, vs := r.viaBlocked(q, vc)
		_, inR := rt.sig.rcover[other][vc]
		fmt.Printf("  via at the end: blocked %v soft %v, own via clash %v; in rcover %v\n", vh, vs, r.ownViaClash(rt.sig, vc), inR)
		fmt.Printf("%s route %d: cost %d (%d steps); alternative cost %d (%d steps), open %v, ends on the signal's other copper %v\n",
			name, which, r.pathCost(c, rt.path), len(rt.path), r.pathCost(c, alt), len(alt), open, goal)
		return
	}
}

// TestResearchDiag routes PASS_BRD, takes the ALT_ROUTE-th route of
// PATH_SIGNAL off again and searches it anew with the Route costs: the
// new path's cost against the old one's.
func TestResearchDiag(t *testing.T) {
	path, name := os.Getenv("PASS_BRD"), os.Getenv("PATH_SIGNAL")
	if path == "" || name == "" {
		t.Skip("PASS_BRD, PATH_SIGNAL not set")
	}
	var which int
	fmt.Sscan(os.Getenv("ALT_ROUTE"), &which)
	g, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ripupAll(g)
	p := FromBoard(g.Drawing.Board).WithDefaults()
	st := EagleVariants(p)[0]
	st.Name, st.OuterDirs, st.GridMM, st.Retry = "diag", "", 0, 0
	st.Params = p
	if v := os.Getenv("PASS_SET"); v != "" {
		if err := st.Set(v); err != nil {
			t.Fatal(err)
		}
	}
	keepGrids = true
	defer func() { keepGrids = false }()
	r, err := run(g, nil, st, nil, nil, nil, nil, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.initSearch()
	c := r.costsFor("Route")
	k := 0
	for _, rt := range append([]*route(nil), r.routes...) {
		if rt.sig.src.Name != name {
			continue
		}
		if k != which {
			k++
			continue
		}
		old := r.pathCost(c, rt.path)
		r.unlay(rt)
		s := rt.sig
		from := r.smallestPiece(s)
		if os.Getenv("FROM_BIG") != "" {
			_, rc := r.comps(s)
			for _, o := range s.routes {
				if o != rt && o.laid {
					from = rc[o]
				}
			}
		}
		nr := r.connect(s, from, -1, c, false, 0)
		if nr == nil {
			fmt.Printf("%s route %d: old cost %d; new search found nothing\n", name, which, old)
			return
		}
		a, b := r.g.xy(nr.path[0].cell)
		e, f := r.g.xy(nr.path[len(nr.path)-1].cell)
		if os.Getenv("SHOW_PATH") != "" {
			for i, s := range nr.path {
				if i == 0 || i == len(nr.path)-1 || nr.path[i-1].li != s.li || i+1 < len(nr.path) && nr.path[i+1].li != s.li {
					x, y := r.g.xy(s.cell)
					fmt.Printf("  %d: L%d (%d,%d)\n", i, s.li, x, y)
				}
			}
		}
		fmt.Printf("%s route %d: old cost %d (%d steps); new search cost %d (%d steps) from (%d,%d) to (%d,%d)\n",
			name, which, old, len(rt.path), r.pathCost(c, nr.path), len(nr.path), a, b, e, f)
		return
	}
}

// TestPadAttach measures, on single-signal boards (ATTACH_GLOB: e/in.brd,
// Eagle's, and ATTACH_B.brd, Beagle's), how tracks meet their pads: for
// each wire with an end at a pad's centre, whether it runs out past the
// pad's copper (the track leaves from the centre) or stays inside it (a
// stub from where the track met the pad's edge).
func TestPadAttach(t *testing.T) {
	glob := os.Getenv("ATTACH_GLOB")
	if glob == "" {
		t.Skip("ATTACH_GLOB not set")
	}
	grid := 0.1016
	if g := os.Getenv("ATTACH_GRID"); g != "" {
		grid, _ = strconv.ParseFloat(g, 64)
	}
	hist := map[string][]int{}
	count := func(path, who string) (out, in int) {
		if hist[who] == nil {
			hist[who] = make([]int, 8)
		}
		f, err := eagle.ReadFile(path)
		if err != nil {
			return
		}
		sc := scene.Board(f.Eagle, scene.BoardOptions{})
		type pad struct {
			at geom.Pt
			r  float64
		}
		var pads []pad
		for _, it := range sc.Items {
			if it.Layer != 1 && it.Layer != 16 && it.Layer != 17 {
				continue
			}
			_, p := it.Ref.(*eagle.Pad)
			_, s := it.Ref.(*eagle.Smd)
			if p || s {
				b := it.Shape.Bounds()
				pads = append(pads, pad{it.At, math.Min(b.Max.X-b.Min.X, b.Max.Y-b.Min.Y) / 2})
			}
		}
		for _, s := range f.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				w, ok := it.(*eagle.Wire)
				if !ok || w.Layer < 1 || w.Layer > 16 {
					continue
				}
				a := geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}
				b := geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()}
				for _, p := range pads {
					for _, e := range [][2]geom.Pt{{a, b}, {b, a}} {
						if e[0].Dist(p.at) < 1e-3 {
							if e[1].Dist(p.at) > p.r {
								out++
								hist[who][0]++
							} else {
								in++
								// The stub in grid steps: under 0.75 the
								// track met the pad at its centre's cell.
								k := 1 + int(e[1].Dist(p.at)/grid/0.75)
								hist[who][min(k, 7)]++
							}
						}
					}
				}
			}
		}
		return
	}
	dirs, _ := filepath.Glob(glob)
	var eo, ei, bo, bi int
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(d, "e", "in.pro")); err != nil {
			continue // Eagle's run failed: the board holds the old copper
		}
		o, i := count(filepath.Join(d, "e", "in.brd"), "e")
		eo, ei = eo+o, ei+i
		o, i = count(filepath.Join(d, os.Getenv("ATTACH_B")+".brd"), "b")
		bo, bi = bo+o, bi+i
	}
	fmt.Printf("Eagle: %d wires at pad centres run out of the pad, %d end inside it\n", eo, ei)
	fmt.Printf("Beagle (%s): %d run out, %d end inside\n", os.Getenv("ATTACH_B"), bo, bi)
	fmt.Println("histogram (out, stub <0.75 grid, <1.5, <2.25, <3, <3.75, <4.5, more):")
	fmt.Println("Eagle ", hist["e"])
	fmt.Println("Beagle", hist["b"])
}
