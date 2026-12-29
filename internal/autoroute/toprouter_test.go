package autoroute

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/scene"
	"beagle/internal/testfix"
)

// topBoard is the small through-hole board the TopRouter tests route.
const topBoard = "../../testdata/golden/autoroute-passes/tie-tht/route-12.5-vh/tht.brd"

// topPassOnly routes a board with the TopRouter variant and only its
// first pass (TopRouter) active (in Eagle: its Busses pass alone);
// the board's tracks are taken up first. It returns the routed
// file and the number of airwires left per signal.
func topPassOnly(t *testing.T, path string, passes ...string) (*eagle.File, map[string]int) {
	t.Helper()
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
	if len(passes) == 0 {
		passes = []string{"Busses"}
	}
	for _, x := range p.Passes {
		if x.Name == "Default" {
			continue
		}
		x.Active = false
		for _, n := range passes {
			x.Active = x.Active || strings.EqualFold(x.Name, n)
		}
	}
	p.Set("Default", "TopRouterVariant", "1")
	p.Set("Default", "Efforts", "0")
	p.Set("Default", "AutoGrid", "0")
	st := EagleVariantsFor(p, false)[0]
	if !st.TopRouter {
		t.Fatal("the first variant is not TopRouter's")
	}
	st.Params = p
	if _, err := Route(f, Options{Strategies: []Strategy{st}}); err != nil {
		t.Fatal(err)
	}
	left := map[string]int{}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	for _, a := range scene.Airwires(f.Drawing.Board, sc) {
		if a.A.Dist(a.B) > 1e-6 {
			left[a.Signal.Name]++
		}
	}
	return f, left
}

// TestTopRouterWhole: Eagle's TopRouter lays a signal whole or not at all
// (with rare exceptions). The
// rings of testdata/golden/autoroute/toporder (tools/arboard.py
// toporder2) let one track out each: one of the two signals of a ring
// gets through, the other is left without any of its tracks.
func TestTopRouterWhole(t *testing.T) {
	path := testfix.Data("../../testdata/golden/autoroute/toporder/toporder2.brd")
	in, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	conns := map[string]int{}
	sc := scene.Board(in.Eagle, scene.BoardOptions{})
	for _, a := range scene.Airwires(in.Drawing.Board, sc) {
		conns[a.Signal.Name]++
	}
	f, left := topPassOnly(t, path)
	byRing := map[string][]string{}
	for _, s := range f.Drawing.Board.Signals.Signals {
		n, l := conns[s.Name], left[s.Name]
		if l != 0 && l != n {
			t.Errorf("%s: %d of %d connections left: laid in part", s.Name, l, n)
		}
		var ws int
		for _, it := range s.Items {
			if _, ok := it.(*eagle.Wire); ok {
				ws++
			}
		}
		if l == n && ws > 0 {
			t.Errorf("%s: not connected, yet %d tracks laid", s.Name, ws)
		}
		ring := s.Name[:len(s.Name)-1] // F31A, F31B: ring F31; FA1 alone in FA
		if l == 0 {
			byRing[ring] = append(byRing[ring], s.Name)
		}
	}
	for _, ring := range []string{"FA", "FB", "F31", "F38", "M29", "M34", "L26", "L30", "R31", "R29"} {
		if len(byRing[ring]) != 1 {
			t.Errorf("ring %s: laid %v, want one signal", ring, byRing[ring])
		}
	}
}

// TestTopRouterTopo: the topological TopRouter (Strategy.TopTopo) lays
// a small board's signals whole, with gridless tracks that keep the design
// rules (Beagle's DRC), the same on every run.
func TestTopRouterTopo(t *testing.T) {
	checkTopRouterTopo(t, topBoard)
}

func checkTopRouterTopo(t *testing.T, path string) {
	t.Helper()
	path = testfix.Data(path)
	if _, err := os.Stat(path); err != nil {
		t.Skip("no board:", err)
	}
	route := func() (*eagle.File, map[string]int) {
		f, err := eagle.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range f.Drawing.Board.Signals.Signals {
			var items []eagle.Elem
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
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
			if x.Name != "Default" {
				x.Active = x.Name == "Busses"
			}
		}
		p.Set("Default", "TopRouterVariant", "1")
		p.Set("Default", "Efforts", "0")
		p.Set("Default", "AutoGrid", "0")
		st := EagleVariantsFor(p, false)[0]
		st.Params, st.TopTopo = p, true
		if _, err := Route(f, Options{Strategies: []Strategy{st}}); err != nil {
			t.Fatal(err)
		}
		left := map[string]int{}
		sc := scene.Board(f.Eagle, scene.BoardOptions{})
		for _, a := range scene.Airwires(f.Drawing.Board, sc) {
			if a.A.Dist(a.B) > 1e-6 {
				left[a.Signal.Name]++
			}
		}
		return f, left
	}
	f, left := route()
	if len(left) > 0 {
		t.Errorf("left %v", left)
	}
	free := 0
	var wires []string
	for _, s := range f.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
				dx, dy := math.Abs((w.X2 - w.X1).MM()), math.Abs((w.Y2 - w.Y1).MM())
				if dx > 1e-3 && dy > 1e-3 && math.Abs(dx-dy) > 1e-3 {
					free++
				}
				wires = append(wires, fmt.Sprint(s.Name, w.Layer, w.X1, w.Y1, w.X2, w.Y2))
			}
		}
	}
	if free == 0 {
		t.Error("no track at any angle")
	}
	for _, e := range drc.Check(f) {
		if strings.HasPrefix(e.Desc, "Clearance") || strings.HasPrefix(e.Desc, "Overlap") {
			t.Errorf("DRC: %s on layer %d at %.3f %.3f", e.Desc, e.Layer, e.At.X, e.At.Y)
		}
	}
	g, _ := route()
	var again []string
	for _, s := range g.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
				again = append(again, fmt.Sprint(s.Name, w.Layer, w.X1, w.Y1, w.X2, w.Y2))
			}
		}
	}
	if strings.Join(wires, ";") != strings.Join(again, ";") {
		t.Error("a second run laid other tracks")
	}
}

// TestTopRouterGridless: the TopRouter pass's tracks are gridless, pulled
// tight round the pads (Strategy.TopFree), and keep the design rules:
// the tracks run off the grid at any angle, Beagle's DRC finds no
// clearance error, and the whole TopRouter variant still routes the board
// completely.
func TestTopRouterGridless(t *testing.T) {
	checkTopRouterGridless(t, topBoard)
}

func checkTopRouterGridless(t *testing.T, path string) {
	t.Helper()
	path = testfix.Data(path)
	if _, err := os.Stat(path); err != nil {
		t.Skip("no board:", err)
	}
	f, left := topPassOnly(t, path)
	for s, n := range left {
		t.Logf("TopRouter left %s: %d", s, n)
	}
	free := 0
	for _, s := range f.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			w, ok := it.(*eagle.Wire)
			if !ok || w.Layer < 1 || w.Layer > 16 {
				continue
			}
			dx, dy := math.Abs((w.X2 - w.X1).MM()), math.Abs((w.Y2 - w.Y1).MM())
			if dx > 1e-3 && dy > 1e-3 && math.Abs(dx-dy) > 1e-3 {
				free++ // neither straight nor at 45 degrees
			}
		}
	}
	if free == 0 {
		t.Error("no track at any angle: the TopRouter pass laid grid tracks")
	}
	for _, e := range drc.Check(f) {
		if strings.HasPrefix(e.Desc, "Clearance") || strings.HasPrefix(e.Desc, "Overlap") {
			t.Errorf("DRC: %s on layer %d at %.3f %.3f", e.Desc, e.Layer, e.At.X, e.At.Y)
		}
	}
	_, left = topPassOnly(t, path, "Busses", "Route", "Optimize1", "Optimize2", "Optimize3", "Optimize4")
	if len(left) > 0 {
		t.Errorf("the TopRouter variant left %v", left)
	}
}
