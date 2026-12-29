// Command arexp evaluates autorouter strategies: every strategy runs on
// every baseline board in testdata/golden/autoroute (and the validation
// folder's, see internal/testfix), all at once, and the results are listed
// next to Eagle's.
//
//	arexp [-board name,...] 'name:Field=value,...' ...
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime/pprof"
	"strings"
	"sync"

	"beagle/internal/autoroute"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/testfix"
)

func main() {
	boards := flag.String("board", "", "boards to use (default: all)")
	prof := flag.String("cpuprofile", "", "write a CPU profile here")
	flag.Parse()
	if *prof != "" {
		pf, _ := os.Create(*prof)
		pprof.StartCPUProfile(pf)
		defer pprof.StopCPUProfile()
	}
	var strats []autoroute.Strategy
	for _, a := range flag.Args() {
		if a == "portfolio" {
			strats = append(strats, autoroute.Portfolio()...)
			continue
		}
		if a == "eagle" {
			strats = append(strats, autoroute.EagleVariants(autoroute.DefaultParams().WithDefaults())...)
			continue
		}
		s, err := autoroute.ParseStrategy(a)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		strats = append(strats, s)
	}
	if len(strats) == 0 {
		strats = []autoroute.Strategy{autoroute.DefaultStrategy()}
	}
	dir := "testdata/golden/autoroute"
	var names []string
	if *boards != "" {
		names = strings.Split(*boards, ",")
	} else {
		for _, p := range testfix.List(dir) {
			// Folders without an input board (TopRouter studies) are not baselines.
			if n := filepath.Base(p); testfix.Have(filepath.Join(dir, n, n+".b#1")) {
				names = append(names, n)
			}
		}
	}
	out := make([]string, len(names))
	var wg sync.WaitGroup
	for i, n := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = evaluate(testfix.Data(filepath.Join(dir, n)), n, strats)
		}()
	}
	wg.Wait()
	for _, o := range out {
		fmt.Print(o)
	}
}

func evaluate(dir, name string, strats []autoroute.Strategy) string {
	var b strings.Builder
	f, err := eagle.ReadFile(filepath.Join(dir, name+".b#1"))
	if err != nil {
		return fmt.Sprintf("%s: %v\n", name, err)
	}
	if name != "hexapodu" { // its Eagle run kept the hand-routed tracks
		ripup(f)
	}
	st, err := autoroute.Route(f, autoroute.Options{Strategies: strats, DryRun: true})
	if err != nil {
		return fmt.Sprintf("%s: %v\n", name, err)
	}
	fmt.Fprintf(&b, "== %s (%d connections, grid %.4f mm)\n", name, st.Connections, st.Grid)
	fmt.Fprintf(&b, "   %s\n", eagleLine(dir, name))
	vs := st.Variants
	for _, v := range vs {
		fmt.Fprintf(&b, "   %s\n", v)
	}
	return b.String()
}

// ripup removes the signals' wires and vias, like Eagle's RIPUP;.
func ripup(f *eagle.File) {
	for _, s := range f.Drawing.Board.Signals.Signals {
		var items []eagle.Elem
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Via:
				continue
			case *eagle.Wire:
				if o.Layer >= 1 && o.Layer <= 16 || o.Layer == 19 {
					continue
				}
			}
			items = append(items, it)
		}
		s.Items = items
	}
}

var proVias = regexp.MustCompile(`(?m)^Vias\s*:.*?(\d+)\s*$`)
var proFinal = regexp.MustCompile(`(?m)^Final\s*:\s*([\d.]+)%`)

// eagleLine summarizes Eagle's result in the same terms.
func eagleLine(dir, name string) string {
	pro, _ := os.ReadFile(filepath.Join(dir, name+".pro"))
	vias, final := "?", "?"
	if m := proVias.FindSubmatch(pro); m != nil {
		vias = string(m[1])
	}
	if m := proFinal.FindSubmatch(pro); m != nil {
		final = string(m[1])
	}
	length := 0.0
	if f, err := eagle.ReadFile(filepath.Join(dir, name+".brd")); err == nil {
		for _, s := range f.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
					a, c := geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}, geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()}
					if w.Curve != 0 {
						arc := geom.ArcFromChord(a, c, w.Curve)
						length += arc.R * math.Abs(arc.Sweep) * math.Pi / 180
					} else {
						length += a.Dist(c)
					}
				}
			}
		}
	}
	return fmt.Sprintf("%-24s finished %5s%%  vias %4s  length %8.1f", "EAGLE", final, vias, length)
}
