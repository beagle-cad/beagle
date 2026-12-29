package autoroute

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
	"beagle/internal/testfix"
)

// TestBussesTracks prints, for Busses-only results of a board, each
// signal's tracks with layer and direction (BUSSES_DIR: the results' folder).
func TestBussesTracks(t *testing.T) {
	dir := os.Getenv("BUSSES_DIR")
	if dir == "" {
		t.Skip("BUSSES_DIR not set")
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		var f *eagle.File
		files, _ := filepath.Glob(filepath.Join(dir, e.Name(), "*.brd"))
		if len(files) == 0 {
			continue
		}
		f, err := eagle.ReadFile(files[0])
		if err != nil {
			continue
		}
		fmt.Printf("== %s\n", e.Name())
		for _, s := range f.Drawing.Board.Signals.Signals {
			var ws []string
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
					d := "/"
					switch {
					case w.X1 == w.X2:
						d = "|"
					case w.Y1 == w.Y2:
						d = "-"
					}
					ws = append(ws, fmt.Sprintf("L%d%s %.2f", w.Layer, d, geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}.Dist(geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()})))
				}
			}
			if len(ws) > 0 {
				fmt.Printf("  %s: %s\n", s.Name, strings.Join(ws, " "))
			}
		}
	}
}

// TestBeagleBusses prints, like TestBussesTracks, the tracks Beagle's
// Busses pass alone lays (BEAGLE_BUSSES: board, BUSSES_DIRS: "|-",
// BUSSES_GRID: grid in mm).
func TestBeagleBusses(t *testing.T) {
	path := os.Getenv("BEAGLE_BUSSES")
	if path == "" {
		t.Skip("BEAGLE_BUSSES not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range f.Drawing.Board.Signals.Signals {
		var items []eagle.Elem
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && (w.Layer >= 1 && w.Layer <= 16 || w.Layer == 19) {
				continue
			}
			if _, ok := it.(*eagle.Via); ok {
				continue
			}
			items = append(items, it)
		}
		s.Items = items
	}
	p := FromBoard(f.Drawing.Board).WithDefaults()
	for _, x := range p.Passes {
		x.Active = strings.EqualFold(x.Name, "Busses")
	}
	p.Set("Default", "TopRouterVariant", "0")
	if g := os.Getenv("BUSSES_GRID"); g != "" {
		p.Set("Default", "RoutingGrid", g+"mm")
	}
	st := EagleVariants(p)[0]
	st.OuterDirs = os.Getenv("BUSSES_DIRS")
	st.Retry = 0
	st.BusPairs = os.Getenv("BUSPAIRS") != ""
	st.BusStraightCost = os.Getenv("BUSSTRAIGHT") != ""
	if v := os.Getenv("BUSSES_SET"); v != "" {
		if err := st.Set(v); err != nil {
			t.Fatal(err)
		}
	}
	if v := os.Getenv("BUSFACTOR"); v != "" {
		st.BusFactor, _ = strconv.ParseFloat(v, 64)
	}
	st.Params = p
	stats, err := Route(f, Options{Strategies: []Strategy{st}})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("connected %d of %d\n", stats.Passes[0].Connected, stats.Connections)
	for _, s := range f.Drawing.Board.Signals.Signals {
		var ws []string
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
				d := "/"
				switch {
				case w.X1 == w.X2:
					d = "|"
				case w.Y1 == w.Y2:
					d = "-"
				}
				ws = append(ws, fmt.Sprintf("L%d%s %.2f", w.Layer, d, geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}.Dist(geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()})))
			}
		}
		if len(ws) > 0 {
			fmt.Printf("  %s: %s\n", s.Name, strings.Join(ws, " "))
		}
	}
}

// bussesLaid routes the Busses pass alone, with the defaults and set, on a case
// under testdata/golden/autoroute-passes and returns the connections
// Eagle's result and Beagle's lay.
func bussesLaid(t *testing.T, dir, set string) (int, int) {
	t.Helper()
	files := testfix.Glob("../../testdata/golden/autoroute-passes/" + dir + "/*.brd")
	if len(files) == 0 {
		t.Skip("no Busses results")
	}
	nair := func(f *eagle.File) int {
		return len(scene.Airwires(f.Drawing.Board, scene.Board(f.Eagle, scene.BoardOptions{})))
	}
	f, err := eagle.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	g, _ := eagle.ReadFile(files[0])
	ripupAll(g)
	n0 := nair(g)
	p := FromBoard(g.Drawing.Board).WithDefaults()
	st := EagleVariants(p)[0]
	st.Name, st.OuterDirs, st.GridMM, st.Retry = "busses", "", 0, 0
	st.Params = p
	if set != "" {
		if err := st.Set(set); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Route(g, Options{Strategies: []Strategy{st}}); err != nil {
		t.Fatal(err)
	}
	return n0 - nair(f), n0 - nair(g)
}

// TestBussesParity runs Beagle's Busses pass alone on each board Eagle's
// Busses ran alone on (testdata/golden/autoroute-passes/*/busses-*, from
// tools/eaglepass.py: the board holds the settings) and compares the
// signals given tracks. BUSSES_SET: strategy fields (Field=value,...).
func TestBussesParity(t *testing.T) {
	pat := "../../testdata/golden/autoroute-passes/*/busses-*"
	if g := os.Getenv("BUSSES_GLOB"); g != "" {
		pat = g // other Eagle results
	}
	dirs := testfix.Glob(pat)
	if len(dirs) == 0 {
		t.Skip("no Busses results")
	}
	bad, sigs := 0, 0
	laidE, laidB, laidDiff := 0, 0, 0
	for _, d := range dirs {
		files, _ := filepath.Glob(filepath.Join(d, "*.brd"))
		if pros, _ := filepath.Glob(filepath.Join(d, "*.pro")); len(files) == 0 || len(pros) == 0 {
			continue // Eagle gave no result (no statistics: the board wasn't routed)
		}
		f, err := eagle.ReadFile(files[0])
		if err != nil {
			continue
		}
		want := map[string]int{}
		for _, s := range f.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
					want[s.Name] = w.Layer
				}
			}
		}
		g, _ := eagle.ReadFile(files[0])
		for _, s := range g.Drawing.Board.Signals.Signals {
			var items []eagle.Elem
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && (w.Layer >= 1 && w.Layer <= 16 || w.Layer == 19) {
					continue
				}
				if _, ok := it.(*eagle.Via); ok {
					continue
				}
				items = append(items, it)
			}
			s.Items = items
		}
		p := FromBoard(g.Drawing.Board).WithDefaults()
		st := EagleVariants(p)[0]
		st.Name, st.OuterDirs, st.GridMM, st.Retry = "busses", "", 0, 0
		st.Params = p
		if v := os.Getenv("BUSSES_SET"); v != "" {
			if err := st.Set(v); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := Route(g, Options{Strategies: []Strategy{st}}); err != nil {
			t.Fatal(err)
		}
		if o := os.Getenv("BUSSES_OUT"); o != "" && os.Getenv("BUSSES_DETAIL") != "" && strings.Contains(d, os.Getenv("BUSSES_DETAIL")) {
			// BUSSES_OUT: Beagle's result for the BUSSES_DETAIL case, to
			// draw against Eagle's.
			if err := eagle.WriteFile(o, g.Eagle); err != nil {
				t.Fatal(err)
			}
		}
		got := map[string]int{}
		for _, s := range g.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
					got[s.Name] = w.Layer
				}
			}
		}
		var miss, extra []string
		for n, l := range want {
			if got[n] == 0 {
				miss = append(miss, fmt.Sprintf("%s(L%d)", n, l))
			} else if got[n] != l {
				miss = append(miss, fmt.Sprintf("%s(L%d, Beagle L%d)", n, l, got[n]))
			}
		}
		for n, l := range got {
			if want[n] == 0 {
				extra = append(extra, fmt.Sprintf("%s(L%d)", n, l))
			}
		}
		rel := filepath.Join(filepath.Base(filepath.Dir(d)), filepath.Base(d))
		status := "same"
		if len(miss)+len(extra) > 0 {
			status = "DIFF"
			bad++
			sigs += len(miss) + len(extra)
		}
		// Connections laid: the airwires the pass left against the
		// stripped board's.
		in, _ := eagle.ReadFile(files[0])
		ripupAll(in)
		nair := func(f *eagle.File) int {
			return len(scene.Airwires(f.Drawing.Board, scene.Board(f.Eagle, scene.BoardOptions{})))
		}
		n0 := nair(in)
		le, lb := n0-nair(f), n0-nair(g)
		laidE, laidB = laidE+le, laidB+lb
		if le != lb {
			laidDiff++
		}
		fmt.Printf("%-40s %s Eagle %d Beagle %d signals, laid %d/%d; missing %v extra %v\n", rel, status, len(want), len(got), le, lb, miss, extra)
		if os.Getenv("BUSSES_DETAIL") != "" && strings.Contains(rel, os.Getenv("BUSSES_DETAIL")) {
			// Airwires left per signal: the connections Busses did not lay.
			count := func(f *eagle.File) map[string]int {
				m := map[string]int{}
				for _, a := range scene.Airwires(f.Drawing.Board, scene.Board(f.Eagle, scene.BoardOptions{})) {
					m[a.Signal.Name]++
				}
				return m
			}
			// BUSSES_WIRES: one signal's tracks in both results.
			if w := os.Getenv("BUSSES_WIRES"); w != "" {
				for i, h := range []*eagle.File{f, g} {
					for _, s := range h.Drawing.Board.Signals.Signals {
						if s.Name != w {
							continue
						}
						for _, it := range s.Items {
							if x, ok := it.(*eagle.Wire); ok && x.Layer >= 1 && x.Layer <= 16 {
								fmt.Printf("    %s L%d %v,%v - %v,%v\n", []string{"Eagle ", "Beagle"}[i], x.Layer, x.X1, x.Y1, x.X2, x.Y2)
							}
						}
					}
				}
			}
			if os.Getenv("BUSSES_AIR") != "" {
				// Airwires one result has and the other not (by ends).
				key := func(a scene.Airwire) string {
					p, q := a.A, a.B
					if q.X < p.X || q.X == p.X && q.Y < p.Y {
						p, q = q, p
					}
					return fmt.Sprintf("%s %.2f,%.2f %.2f,%.2f", a.Signal.Name, p.X, p.Y, q.X, q.Y)
				}
				set := func(h *eagle.File) map[string]bool {
					m := map[string]bool{}
					for _, a := range scene.Airwires(h.Drawing.Board, scene.Board(h.Eagle, scene.BoardOptions{})) {
						m[key(a)] = true
					}
					return m
				}
				se, sb := set(f), set(g)
				for k := range sb {
					if !se[k] {
						fmt.Printf("    open in Beagle only: %s\n", k)
					}
				}
				for k := range se {
					if !sb[k] {
						fmt.Printf("    open in Eagle only:  %s\n", k)
					}
				}
			}
			in, _ := eagle.ReadFile(files[0])
			ripupAll(in)
			ce, cb, c0 := count(f), count(g), count(in)
			for n, k := range c0 {
				if ce[n] != k || cb[n] != k {
					fmt.Printf("    %-16s airwires %3d: Eagle laid %3d, Beagle %3d\n", n, k, k-ce[n], k-cb[n])
				}
			}
		}
	}
	fmt.Printf("%d of %d differ (%d signals); connections laid Eagle %d Beagle %d (%d boards differ)\n", bad, len(dirs), sigs, laidE, laidB, laidDiff)
}

// TestAlone routes each signal of a board on its own, on the empty board
// (ALONE_BOARD; ALONE_GRID in mm, ALONE_DIRS as "|-"), and lists those
// left unrouted: connections Beagle's model cannot route at all.
func TestAlone(t *testing.T) {
	path := os.Getenv("ALONE_BOARD")
	if path == "" {
		t.Skip("ALONE_BOARD not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ripupAll(f)
	p := FromBoard(f.Drawing.Board).WithDefaults()
	if g := os.Getenv("ALONE_GRID"); g != "" {
		p.Set("Default", "RoutingGrid", g+"mm")
	}
	st := EagleVariants(p)[0]
	st.OuterDirs, st.GridMM, st.Params = os.Getenv("ALONE_DIRS"), 0, p
	if v := os.Getenv("ALONE_SET"); v != "" {
		if err := st.Set(v); err != nil {
			t.Fatal(err)
		}
	}
	total := 0
	for _, s := range f.Drawing.Board.Signals.Signals {
		if w := os.Getenv("ALONE_SIGNAL"); w != "" && s.Name != w {
			continue
		}
		stats, err := Route(f, Options{Strategies: []Strategy{st}, Signals: []string{s.Name}, DryRun: true})
		if err != nil || stats == nil {
			continue
		}
		if stats.Summary.Unrouted > 0 {
			total += stats.Summary.Unrouted
			fmt.Printf("%-16s %d of %d unrouted alone: %v\n", s.Name, stats.Summary.Unrouted, stats.Connections, stats.UnroutedList)
		}
	}
	fmt.Printf("TOTAL unroutable alone: %d\n", total)
}

// TestDRCNear routes a board (DRC_BOARD; DRC_GRID mm, DRC_DIRS "|-") and
// lists, for each DRC error not in the input, the routed wires and vias
// within 1.5 mm with their signal and net class.
func TestDRCNear(t *testing.T) {
	path := os.Getenv("DRC_BOARD")
	if path == "" {
		t.Skip("DRC_BOARD not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ripupAll(f)
	seen := map[string]bool{}
	for _, e := range drc.Check(f) {
		seen[fmt.Sprintf("%s %.2f %.2f", e.Desc, e.At.X, e.At.Y)] = true
	}
	p := FromBoard(f.Drawing.Board).WithDefaults()
	if g := os.Getenv("DRC_GRID"); g != "" {
		p.Set("Default", "RoutingGrid", g+"mm")
	}
	st := EagleVariants(p)[0]
	st.OuterDirs, st.GridMM, st.Params = os.Getenv("DRC_DIRS"), 0, p
	if _, err := Route(f, Options{Strategies: []Strategy{st}}); err != nil {
		t.Fatal(err)
	}
	for _, e := range drc.Check(f) {
		if e.Type == drc.TypeAirwire || seen[fmt.Sprintf("%s %.2f %.2f", e.Desc, e.At.X, e.At.Y)] {
			continue
		}
		fmt.Printf("%s layer %d at (%.3f %.3f)\n", e.Desc, e.Layer, e.At.X, e.At.Y)
		for _, s := range f.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				switch o := it.(type) {
				case *eagle.Wire:
					a, b := geom.Pt{X: o.X1.MM(), Y: o.Y1.MM()}, geom.Pt{X: o.X2.MM(), Y: o.Y2.MM()}
					if o.Layer == e.Layer && geom.SegmentDist(e.At, a, b) < 1.5 {
						fmt.Printf("    %-10s class %d wire L%d w %.3f (%.3f %.3f)-(%.3f %.3f)\n", s.Name, s.Class, o.Layer, o.Width.MM(), a.X, a.Y, b.X, b.Y)
					}
				case *eagle.Via:
					v := geom.Pt{X: o.X.MM(), Y: o.Y.MM()}
					if v.Dist(e.At) < 1.5 {
						fmt.Printf("    %-10s class %d via (%.3f %.3f)\n", s.Name, s.Class, v.X, v.Y)
					}
				}
			}
		}
	}
}

// TestDRCBoard prints Beagle's DRC errors (airwires left out) of a board
// as it is (DRC_FILE), e.g. Eagle's routed result.
func TestDRCBoard(t *testing.T) {
	path := os.Getenv("DRC_FILE")
	if path == "" {
		t.Skip("DRC_FILE not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, e := range drc.Check(f) {
		if e.Type != drc.TypeAirwire {
			n[e.Desc]++
		}
	}
	fmt.Println(n)
}

// TestDRCRipped prints Beagle's DRC errors of a board after RIPUP
// (DRC_FILE), the baseline for a routed result's.
func TestDRCRipped(t *testing.T) {
	path := os.Getenv("DRC_FILE")
	if path == "" {
		t.Skip("DRC_FILE not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ripupAll(f)
	for _, e := range drc.Check(f) {
		if e.Type != drc.TypeAirwire {
			fmt.Printf("%s layer %d at (%.3f %.3f)\n", e.Desc, e.Layer, e.At.X, e.At.Y)
		}
	}
}

// TestPadAt lists the contacts of a board (PAD_BOARD) within 1 mm of a
// point (PAD_AT "x,y"): element, pad, signal, through or SMD, shape size.
func TestPadAt(t *testing.T) {
	path := os.Getenv("PAD_BOARD")
	if path == "" {
		t.Skip("PAD_BOARD not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var x, y float64
	fmt.Sscanf(os.Getenv("PAD_AT"), "%g,%g", &x, &y)
	p := geom.Pt{X: x, Y: y}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	// PAD_SIGNAL: every pad of that signal instead.
	of := map[[2]string]bool{}
	for _, s := range f.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if c, ok := it.(*eagle.Contactref); ok && s.Name == os.Getenv("PAD_SIGNAL") {
				of[[2]string{c.Element, c.Pad}] = true
			}
		}
	}
	for _, c := range sc.Contacts {
		if len(of) > 0 && of[[2]string{c.Element, c.Pad}] || len(of) == 0 && c.At.Dist(p) < 1 {
			b := c.Shape.Bounds()
			fmt.Printf("%+v through %v top %v size %.3fx%.3f\n", c.At, c.Through, c.Top, b.Max.X-b.Min.X, b.Max.Y-b.Min.Y)
		}
	}
}

// TestDimension prints a board's Dimension (layer 20) items' bounds and the
// drawing's (DIM_BOARD).
func TestDimension(t *testing.T) {
	path := os.Getenv("DIM_BOARD")
	if path == "" {
		t.Skip("DIM_BOARD not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	for i := range sc.Items {
		if it := &sc.Items[i]; it.Layer == 20 {
			b := it.Shape.Bounds()
			fmt.Printf("dimension %T owner %T (%.2f %.2f)-(%.2f %.2f)\n", it.Ref, it.Owner, b.Min.X, b.Min.Y, b.Max.X, b.Max.Y)
		}
	}
	fmt.Printf("drawing bounds (%.2f %.2f)-(%.2f %.2f)\n", sc.Bounds.Min.X, sc.Bounds.Min.Y, sc.Bounds.Max.X, sc.Bounds.Max.Y)
}

// TestTopHalfGrid: Eagle's TopRouter variant routes on half the pitch
// when every signal is of net class 0, on a quarter when any is of
// another.
func TestTopHalfGrid(t *testing.T) {
	checkTopHalfGrid(t, "../../testdata/synth/synth-passive-array.brd", true)
	checkTopHalfGrid(t, "../../testdata/synth/synth-crossover.brd", false)
}

func checkTopHalfGrid(t *testing.T, path string, half bool) {
	t.Helper()
	path = testfix.Data(path)
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Skip("no board:", err)
	}
	if got := topHalfGrid(f.Drawing.Board); got != half {
		t.Errorf("%s: half the pitch %v, want %v", path, got, half)
	}
}

// TestBussesSmdShort: Eagle's Busses alone on pairs of top SMDs in a row
// on a "|" Top (probe-smdpair, pad widths 0.6 to 1.8 mm, gaps 0.4 to 2 mm):
// a pair is laid on Top when its centres lie at most 0.75 of the pads'
// widths along it apart (Strategy.BusSmdShort, on by default;
// without it Beagle lays 4 of Eagle's 10).
func TestBussesSmdShort(t *testing.T) {
	if e, b := bussesLaid(t, "probe-smdpair/busses-0.25mm-hv", ""); b != e {
		t.Errorf("Busses laid %d, Eagle %d", b, e)
	}
}
