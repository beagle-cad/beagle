// Command arfirst routes a board's Eagle variants (Effort Low, TopRouter
// off) in a chosen order and stops at the first that routes everything,
// as one does by hand in Eagle's list of variants. It prints one JSON line.
//
//	arfirst [-order 3,4,1,2] [-timeout 20m] [-set Field=value,...] [-o out.brd] board.b#1
//	arfirst -list board.b#1   # the variants: "k grid dirs" per line
//
// The board's tracks and vias are ripped up first, like RIPUP;.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"time"

	"beagle/internal/autoroute"
	"beagle/internal/drc"
	"beagle/internal/eagle"
)

var (
	order     = flag.String("order", "3,4,1,2", "variants to try, 1-based, in order")
	list      = flag.Bool("list", false, "print the variants and exit")
	timeout   = flag.Duration("timeout", 20*time.Minute, "time a variant may take")
	set       = flag.String("set", "", "strategy fields to change in every variant (Field=value,...)")
	outPath   = flag.String("o", "", "write the routed board of the variant that routed everything (else the last tried) here")
	effort    = flag.Int("effort", 0, "Eagle's Effort: 0 Low, 1 Medium, 2 High (TopRouter stays off without -top)")
	top       = flag.Bool("top", false, "with Eagle's \"Variant with TopRouter\": variant 1 is TopRouter's")
	cpuProf   = flag.String("cpuprofile", "", "write a CPU profile here")
	drcFlag   = flag.Bool("drc", false, "run Beagle's DRC on each variant's result and count the errors the input board doesn't have")
	passStats = flag.Bool("passes", false, "print each pass's statistics to stderr")
	ctl       = flag.String("ctl", "", "variants from these autorouter control files (a glob), one each, in place of Eagle's")
	only      = flag.String("only", "", "only these passes active (comma separated; Busses: the Busses or TopRouter pass alone)")
	noRip     = flag.Bool("norip", false, "keep the board's tracks (route what is open)")
	sigs      = flag.String("signals", "", "route only these signals (comma separated)")
)

type variant struct {
	K     int            `json:"k"`
	Name  string         `json:"name"`
	Left  int            `json:"left"`
	Vias  int            `json:"vias"`
	Secs  float64        `json:"secs"`
	Grid  float64        `json:"grid_mil,omitempty"` // the routing grid the variant ran on
	Try   int            `json:"attempt"`            // the attempt kept: 0 the first (Strategy.Retries)
	Error string         `json:"error,omitempty"`
	DRC   map[string]int `json:"drc,omitempty"` // -drc: errors added, by kind
}

type result struct {
	Board    string    `json:"board"`
	Conns    int       `json:"conns"`
	Variants []variant `json:"variants"`
	Success  int       `json:"success"` // the variant that routed everything (0: none)
	Best     int       `json:"best"`    // fewest connections left
}

func main() {
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: arfirst [flags] board")
		os.Exit(2)
	}
	if *cpuProf != "" {
		pf, err := os.Create(*cpuProf)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		pprof.StartCPUProfile(pf)
		defer pprof.StopCPUProfile()
	}
	path := flag.Arg(0)
	f, err := eagle.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	p := autoroute.FromBoard(f.Drawing.Board).WithDefaults()
	p.Set("Default", "Efforts", strconv.Itoa(*effort))
	p.Set("Default", "TopRouterVariant", map[bool]string{true: "1", false: "0"}[*top])
	p.Set("Default", "AutoGrid", "1")
	metric := false
	if g := f.Drawing.Grid; g != nil {
		u := strings.ToLower(g.Unit.Or(""))
		metric = u == "mm" || u == "mic"
	}
	strats := autoroute.EagleVariantsFor(p, metric)
	// -ctl: each control file is one variant (its grid, directions and
	// costs), as Eagle's variants dialog loads them in place of its own.
	var ctlParams []*autoroute.Params
	if *ctl != "" {
		files, _ := filepath.Glob(*ctl)
		sort.Strings(files)
		strats = nil
		for _, fn := range files {
			data, err := os.ReadFile(fn)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			cp := autoroute.ParseCTL(data, p.Clone())
			cp.Set("Default", "Efforts", "0")
			cp.Set("Default", "AutoGrid", "0")
			cp.Set("Default", "TopRouterVariant", "0")
			s := autoroute.EagleVariantsFor(cp, metric)[0]
			s.Name = strings.TrimSuffix(filepath.Base(fn), ".ctl")
			strats = append(strats, s)
			ctlParams = append(ctlParams, cp)
		}
	}
	if *list {
		for i, s := range strats {
			grid := strconv.FormatFloat(s.GridMM, 'f', -1, 64) + "mm"
			if !metric {
				grid = strconv.FormatFloat(s.GridMM/0.0254, 'f', -1, 64) + "mil"
			}
			if ctlParams != nil {
				cp := ctlParams[i]
				fmt.Printf("%d %s %s%s %s\n", i+1, cp.Get("Default", "RoutingGrid"), cp.Get("Default", "PrefDir.1"), cp.Get("Default", "PrefDir.16"), s.Name)
				continue
			}
			fmt.Printf("%d %s %s\n", i+1, grid, s.OuterDirs)
		}
		return
	}
	res := result{Board: path, Best: -1}
	before := map[string]int{}
	if *drcFlag {
		g, _ := eagle.ReadFile(path)
		ripup(g)
		for _, e := range drc.Check(g) {
			before[e.Desc]++
		}
	}
	for _, ks := range strings.Split(*order, ",") {
		k, err := strconv.Atoi(strings.TrimSpace(ks))
		if err != nil || k < 1 || k > len(strats) {
			continue
		}
		s := strats[k-1]
		if *set != "" {
			if err := s.Set(*set); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
		}
		g, _ := eagle.ReadFile(path)
		if !*noRip {
			ripup(g)
		}
		pp := p.Clone()
		if ctlParams != nil {
			pp = ctlParams[k-1].Clone()
		}
		s.Params = pp
		if s.GridMM > 0 {
			pp.Set("Default", "RoutingGrid", strconv.FormatFloat(s.GridMM, 'f', -1, 64)+"mm")
		}
		if *only != "" {
			for _, ps := range pp.Passes {
				if ps.Name == "Default" {
					continue
				}
				ps.Active = false
				for _, n := range strings.Split(*only, ",") {
					if strings.EqualFold(strings.TrimSpace(n), ps.Name) {
						ps.Active = true
					}
				}
			}
		}
		live := autoroute.NewLive()
		timer := time.AfterFunc(*timeout, func() { live.Stop.Store(true) })
		t0 := time.Now()
		st, err := autoroute.Route(g, autoroute.Options{Strategies: []autoroute.Strategy{s}, DryRun: *outPath == "" && !*drcFlag, Live: live, Signals: sigList()})
		timer.Stop()
		v := variant{K: k, Name: s.Name, Secs: time.Since(t0).Seconds(), Left: -1}
		if *passStats && err == nil {
			for _, ps := range st.Passes {
				fmt.Fprintf(os.Stderr, "%d %-10s routed %d ripups %d level %d total %d vias %d secs %.1f\n", k, ps.Name, ps.Routed, ps.Ripups, ps.MaxLevel, ps.MaxTotal, ps.Vias, ps.Time.Seconds())
			}
		}
		switch {
		case err != nil:
			v.Error = err.Error()
		case st.Summary.Cancelled:
			v.Error = "timeout"
		default:
			v.Left, v.Vias, v.Try = st.Summary.Unrouted, st.Summary.Vias, st.Summary.Attempt
			v.Grid = math.Round(st.Grid/0.0254*1000) / 1000
			res.Conns = st.Connections
		}
		if *drcFlag && err == nil {
			v.DRC = map[string]int{}
			for _, e := range drc.Check(g) {
				v.DRC[e.Desc]++
			}
			for k, n := range before {
				if v.DRC[k] -= n; v.DRC[k] <= 0 {
					delete(v.DRC, k)
				}
			}
		}
		res.Variants = append(res.Variants, v)
		if v.Left >= 0 && (res.Best < 0 || v.Left < res.Best) {
			res.Best = v.Left
		}
		if *outPath != "" && err == nil {
			if err := eagle.WriteFile(*outPath, g.Eagle); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		if v.Left == 0 {
			res.Success = k
			break
		}
	}
	out, _ := json.Marshal(res)
	fmt.Println(string(out))
}

// ripup removes the signals' wires and vias, like Eagle's RIPUP;: only on
// visible layers (vias while the Vias layer is visible).
func ripup(f *eagle.File) {
	hidden := map[int]bool{}
	if f.Drawing.Layers != nil {
		for _, l := range f.Drawing.Layers.Layers {
			hidden[l.Number] = !l.Visible
		}
	}
	for _, s := range f.Drawing.Board.Signals.Signals {
		var items []eagle.Elem
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Via:
				if !hidden[18] {
					continue
				}
			case *eagle.Wire:
				if (o.Layer >= 1 && o.Layer <= 16 || o.Layer == 19) && !hidden[o.Layer] {
					continue
				}
			}
			items = append(items, it)
		}
		s.Items = items
	}
}

func sigList() []string {
	if *sigs == "" {
		return nil
	}
	return strings.Split(*sigs, ",")
}
