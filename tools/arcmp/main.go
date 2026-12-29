// Command arcmp routes, in Beagle, boards Eagle routed with
// tools/eaglepass.py (each folder holds Eagle's result board, which carries
// the settings, and its .pro statistics), and compares the connections
// left unrouted and the vias.
//
//	arcmp [-set Field=value,...] [-j 8] [-v] [-out dir] [-md report.md] folder ...
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"beagle/internal/autoroute"
	"beagle/internal/eagle"
)

var (
	set     = flag.String("set", "", "strategy fields to change (Field=value,...)")
	jobs    = flag.Int("j", 8, "boards routed at once")
	verbose = flag.Bool("v", false, "print each pass")
	out     = flag.String("out", "", "write Beagle's result boards to this folder")
	md      = flag.String("md", "", "also write a markdown report to this file")
)

type result struct {
	name               string
	conns, left, eleft int
	vias, evias        int
	ripups, eripups    int
	first              int
	time               time.Duration
	err                error
	passes             string
}

func main() {
	flag.Parse()
	var results []*result
	var wg sync.WaitGroup
	sem := make(chan struct{}, *jobs)
	for _, d := range flag.Args() {
		files, _ := filepath.Glob(filepath.Join(d, "*.brd"))
		pros, _ := filepath.Glob(filepath.Join(d, "*.pro"))
		if len(files) == 0 || len(pros) == 0 {
			continue
		}
		res := &result{name: d}
		results = append(results, res)
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			run(res, files[0], pros[0])
		}()
	}
	wg.Wait()
	tl, te, tv, tev := 0, 0, 0, 0
	var tt time.Duration
	for _, r := range results {
		if r.err != nil {
			fmt.Printf("%-50s error: %v\n", r.name, r.err)
			continue
		}
		fmt.Printf("%-50s conns %3d  first %2d  left Beagle %2d Eagle %2d  vias %4d / %4d  ripups %5d / %5d  %s\n",
			r.name, r.conns, r.first, r.left, r.eleft, r.vias, r.evias, r.ripups, r.eripups, r.time.Round(time.Millisecond))
		if *verbose {
			fmt.Print(r.passes)
		}
		tl += r.left
		te += r.eleft
		tv += r.vias
		tev += r.evias
		tt += r.time
	}
	fmt.Printf("TOTAL %d boards: left Beagle %d Eagle %d; vias Beagle %d Eagle %d; time %s\n",
		len(results), tl, te, tv, tev, tt.Round(time.Second))
	if *md != "" {
		if err := report(*md, results); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

// report writes the results as markdown, a row per board and the totals.
func report(path string, results []*result) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Autorouter test boards: Beagle against Eagle\n\nRun %s. Each board was routed by Eagle with tools/eaglepass.py (one variant, its own settings); Beagle routes it with the same settings. Left: connections left unrouted.\n\n", time.Now().Format("2006-01-02 15:04"))
	b.WriteString("| Board | Connections | Beagle left | Eagle left | Beagle vias | Eagle vias | Beagle ripups | Eagle ripups | Time |\n|---|---|---|---|---|---|---|---|---|\n")
	tl, te, tv, tev, better, worse := 0, 0, 0, 0, 0, 0
	for _, r := range results {
		if r.err != nil {
			fmt.Fprintf(&b, "| %s | error: %v |||||||\n", r.name, r.err)
			continue
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %d | %d | %s |\n", filepath.ToSlash(r.name), r.conns, r.left, r.eleft, r.vias, r.evias, r.ripups, r.eripups, r.time.Round(time.Millisecond))
		tl += r.left
		te += r.eleft
		tv += r.vias
		tev += r.evias
		if r.left > r.eleft {
			worse++
		} else if r.left < r.eleft {
			better++
		}
	}
	fmt.Fprintf(&b, "\n**Total, %d boards:** left Beagle %d, Eagle %d; vias Beagle %d, Eagle %d; Beagle better on %d, worse on %d.\n", len(results), tl, te, tv, tev, better, worse)
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

var (
	proConns  = regexp.MustCompile(`(?m)^Connections\s*:\s*(\d+)`)
	proRouted = regexp.MustCompile(`(?m)^Routed\s*:.*?(\d+)\s*$`)
	proVias   = regexp.MustCompile(`(?m)^Vias\s*:.*?(\d+)\s*$`)
	proRipups = regexp.MustCompile(`(?m)^Number of Ripups\s*:(.*)$`)
)

func run(res *result, brd, pro string) {
	f, err := eagle.ReadFile(brd)
	if err != nil {
		res.err = err
		return
	}
	text, _ := os.ReadFile(pro)
	p := strings.ReplaceAll(string(text), "\r", "")
	if c, r, v := proConns.FindStringSubmatch(p), proRouted.FindStringSubmatch(p), proVias.FindStringSubmatch(p); c != nil && r != nil && v != nil {
		conns, _ := strconv.Atoi(c[1])
		routed, _ := strconv.Atoi(r[1])
		res.eleft = conns - routed
		res.evias, _ = strconv.Atoi(v[1])
	}
	if m := proRipups.FindStringSubmatch(p); m != nil {
		for _, n := range strings.Fields(m[1]) {
			k, _ := strconv.Atoi(n)
			res.eripups += k
		}
	}
	ripup(f)
	params := autoroute.FromBoard(f.Drawing.Board).WithDefaults()
	st := autoroute.EagleVariants(params)[0]
	st.Name, st.OuterDirs, st.GridMM = "eaglepass", "", 0
	st.Params = params
	if *set != "" {
		if err := st.Set(*set); err != nil {
			res.err = err
			return
		}
	}
	stats, err := autoroute.Route(f, autoroute.Options{Strategies: []autoroute.Strategy{st}, DryRun: *out == ""})
	if err != nil {
		res.err = err
		return
	}
	if *out != "" {
		os.MkdirAll(*out, 0o755)
		name := strings.ReplaceAll(filepath.ToSlash(filepath.Dir(brd)), "/", "_")
		if err := eagle.WriteFile(filepath.Join(*out, name+".brd"), f.Eagle); err != nil {
			res.err = err
			return
		}
	}
	res.conns, res.left, res.vias, res.time, res.first = stats.Connections, stats.Summary.Unrouted, stats.Summary.Vias, stats.Summary.Time, stats.FirstFailed
	var b strings.Builder
	for _, ps := range stats.Passes {
		res.ripups += ps.Ripups
		fmt.Fprintf(&b, "    %-10s connected %3d vias %4d ripups %5d level %2d total %3d\n", ps.Name, ps.Connected, ps.Vias, ps.Ripups, ps.MaxLevel, ps.MaxTotal)
	}
	res.passes = b.String()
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
