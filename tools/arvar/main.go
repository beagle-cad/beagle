// Command arvar runs Eagle's autorouter variants of boards in Beagle, each
// variant on its own, and compares them with Eagle's results for the same
// variants (testdata/golden/autoroute-variants/<name>/<effort>/vK/, from
// tools/refharness/uisteps/variants.py; also looked for in the validation
// folder, see internal/testfix).
//
//	arvar [-effort low|medium|high] [-toprouter] [-v 1,3] [-set Field=value,...]
//	      [-params pass.name=value,...] [-brief] [-unrouted] [-j 8] [-md report.md] board ...
//
// A board is a file or the name of a board in testdata/golden/autoroute
// (its .b#1, the input of Eagle's run). Without -brief each variant's .pro
// table is printed beside Eagle's; with -brief one line per variant and the
// totals: connections left unrouted by Beagle and by Eagle.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"beagle/internal/autoroute"
	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

var (
	effort   = flag.String("effort", "low", "low, medium or high")
	top      = flag.Bool("toprouter", false, "add the TopRouter variant")
	only     = flag.String("v", "", "variants to run (1-based, comma separated; default all)")
	unrouted = flag.Bool("unrouted", false, "list the connections left unrouted")
	set      = flag.String("set", "", "strategy fields to change in every variant (Field=value,...)")
	params   = flag.String("params", "", "parameters to change (pass.name=value,...; Default.cfVia=8)")
	brief    = flag.Bool("brief", false, "one line per variant, and totals")
	jobs     = flag.Int("j", 8, "variants routed at once")
	md       = flag.String("md", "", "also write a markdown report to this file")
	drcFlag  = flag.Bool("drc", false, "check each result with Beagle's DRC: errors beyond the input board's")
	drcWhere = flag.Bool("drcwhere", false, "with -drc: also list where the new errors are")
)

// result is one variant of one board.
type result struct {
	board, variant string
	text           string
	unrouted       int // Beagle's
	eagle          int // Eagle's (-1: unknown)
	vias, evias    int
	conns          int
	approx         bool   // Eagle's figures from its variants list, not the variant's .pro
	drcNew         string // with -drc: new DRC errors by kind
	time           time.Duration
}

func main() {
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: arvar [flags] board ...")
		os.Exit(2)
	}
	var results []*result
	var wg sync.WaitGroup
	sem := make(chan struct{}, *jobs)
	for _, arg := range flag.Args() {
		path, name := boardPath(arg)
		f, err := eagle.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		p := autoroute.FromBoard(f.Drawing.Board).WithDefaults()
		p.Set("Default", "Efforts", map[string]string{"low": "0", "medium": "1", "high": "2"}[*effort])
		p.Set("Default", "TopRouterVariant", map[bool]string{true: "1", false: "0"}[*top])
		// As tools/refharness/uisteps/variants.py runs Eagle.
		p.Set("Default", "AutoGrid", "1")
		for _, kv := range strings.Split(*params, ",") {
			k, v, ok := strings.Cut(kv, "=")
			pass, n, ok2 := strings.Cut(k, ".")
			if ok && ok2 {
				p.Set(pass, n, v)
			}
		}
		metric := false
		if g := f.Drawing.Grid; g != nil {
			u := strings.ToLower(g.Unit.Or(""))
			metric = u == "mm" || u == "mic"
		}
		strats := autoroute.EagleVariantsFor(p, metric)
		want := map[int]bool{}
		for _, s := range strings.Split(*only, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
				want[n] = true
			}
		}
		for i, s := range strats {
			if len(want) > 0 && !want[i+1] {
				continue
			}
			if *set != "" {
				if err := s.Set(*set); err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(2)
				}
			}
			res := &result{board: name, variant: fmt.Sprintf("v%d %s", i+1, s.Name), eagle: -1}
			results = append(results, res)
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				run(res, path, name, p, s, i+1)
			}()
		}
	}
	wg.Wait()
	tb, te, vb, ve, n := 0, 0, 0, 0, 0
	ab, av := 0, 0
	var tt time.Duration
	for _, r := range results {
		fmt.Print(r.text)
		tt += r.time
		ab += r.unrouted
		av += r.vias
		if r.eagle >= 0 {
			tb += r.unrouted
			te += r.eagle
			vb += r.vias
			ve += r.evias
			n++
		}
	}
	if *brief {
		fmt.Printf("ALL %d variants: Beagle unrouted %d, vias %d, time %s\n", len(results), ab, av, tt.Round(time.Second))
		fmt.Printf("TOTAL %d variants with Eagle's results: unrouted Beagle %d, Eagle %d; vias Beagle %d, Eagle %d\n",
			n, tb, te, vb, ve)
	}
	if *md != "" {
		if err := report(*md, results); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

// boardPath finds a board: a file, or a name in testdata/golden/autoroute.
func boardPath(arg string) (path, name string) {
	if _, err := os.Stat(arg); err == nil {
		base := filepath.Base(arg)
		return arg, strings.TrimSuffix(strings.TrimSuffix(base, ".b#1"), filepath.Ext(base))
	}
	return testfix.Data(filepath.Join("testdata", "golden", "autoroute", arg, arg+".b#1")), arg
}

func run(res *result, path, name string, p *autoroute.Params, s autoroute.Strategy, k int) {
	g, _ := eagle.ReadFile(path)
	ripup(g)
	pp := p.Clone()
	s.Params = pp
	// The variant's own grid, as Eagle's job files have it.
	if s.GridMM > 0 {
		pp.Set("Default", "RoutingGrid", strconv.FormatFloat(s.GridMM, 'f', -1, 64)+"mm")
	}
	var before map[string]int
	if *drcFlag {
		before = drcCount(g)
	}
	st, err := autoroute.Route(g, autoroute.Options{Strategies: []autoroute.Strategy{s}, DryRun: !*drcFlag})
	if *drcFlag && err == nil {
		after := drcCount(g)
		var parts []string
		for k, n := range after {
			if n > before[k] {
				parts = append(parts, fmt.Sprintf("%s %d", k, n-before[k]))
			}
		}
		sort.Strings(parts)
		res.drcNew = strings.Join(parts, ", ")
		if res.drcNew == "" {
			res.drcNew = "none"
		}
	}
	ep := eaglePro(name, k)
	if c, routed, vias, ok := proSummary(ep); ok {
		res.eagle, res.evias = c-routed, vias
	}
	if err == nil {
		res.conns = st.Connections
		if res.eagle < 0 {
			// The variant's own result is missing (the harness failed to
			// save it): Eagle's list of variants still gives its
			// percentage and vias.
			if pct, vias, ok := listSummary(name, k); ok {
				res.eagle, res.evias, res.approx = int(math.Round(float64(st.Connections)*(100-pct)/100)), vias, true
			}
		}
	}
	var b strings.Builder
	if err != nil {
		fmt.Fprintf(&b, "%s %s: error: %v\n", name, res.variant, err)
		res.text = b.String()
		return
	}
	res.unrouted, res.vias, res.time = st.Summary.Unrouted, st.Summary.Vias, st.Summary.Time
	if *brief {
		fmt.Fprintf(&b, "%-20s %-16s", name, res.variant)
		for _, ps := range st.Passes {
			fmt.Fprintf(&b, " %s %d/%d", ps.Name[:min(3, len(ps.Name))], ps.Connected, ps.Vias)
		}
		fmt.Fprintf(&b, "  first %d left %d vias %d %s", st.FirstFailed, res.unrouted, res.vias, res.time.Round(time.Second))
		if res.eagle >= 0 {
			fmt.Fprintf(&b, " | Eagle left %d vias %d", res.eagle, res.evias)
			if res.approx {
				b.WriteString(" (from Eagle's variants list)")
			}
		}
		if res.drcNew != "" {
			fmt.Fprintf(&b, " | new DRC errors: %s", res.drcNew)
		}
		b.WriteString("\n")
		res.text = b.String()
		return
	}
	fmt.Fprintf(&b, "==== %s variant %s\n", name, res.variant)
	b.WriteString(st.Report(path))
	if *unrouted {
		for _, u := range st.UnroutedList {
			fmt.Fprintf(&b, "  unrouted: %s\n", u)
		}
	}
	if ep != "" {
		b.WriteString("---- Eagle:\n" + proBody.FindString(ep))
	}
	res.text = b.String()
}

var (
	proBody   = regexp.MustCompile(`(?s)Passname.*`)
	proConns  = regexp.MustCompile(`(?m)^Connections\s*:\s*(\d+)\s*predefined:\s*(\d+)`)
	listRow   = regexp.MustCompile(`ListItem "(\d+) \w+ \w+:\s*([\d.]+)%\s*Vias:\s*(\d+)"`)
	proRouted = regexp.MustCompile(`(?m)^Routed\s*:.*?(\d+)\s*$`)
	proVias   = regexp.MustCompile(`(?m)^Vias\s*:.*?(\d+)\s*$`)
)

// eaglePro is Eagle's statistics for the variant, if recorded.
func eaglePro(name string, k int) string {
	pro, err := os.ReadFile(testfix.Data(filepath.Join("testdata", "golden", "autoroute-variants", name, *effort, fmt.Sprintf("v%d", k), name+".pro")))
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(string(pro), "\r", "")
}

// proSummary reads the connections, the last pass's routed count and vias.
func proSummary(pro string) (conns, routed, vias int, ok bool) {
	c, r, v := proConns.FindStringSubmatch(pro), proRouted.FindStringSubmatch(pro), proVias.FindStringSubmatch(pro)
	if c == nil || r == nil || v == nil {
		return 0, 0, 0, false
	}
	conns, _ = strconv.Atoi(c[1])
	pre, _ := strconv.Atoi(c[2])
	conns -= pre // Eagle's Routed leaves out the prerouted connections
	routed, _ = strconv.Atoi(r[1])
	vias, _ = strconv.Atoi(v[1])
	return conns, routed, vias, true
}

// drcCount runs Beagle's DRC on a board and counts the errors by kind
// (airwires left out).
func drcCount(f *eagle.File) map[string]int {
	m := map[string]int{}
	for _, e := range drc.Check(f) {
		if e.Type == drc.TypeAirwire {
			continue
		}
		m[e.Desc]++
		if *drcWhere {
			m[fmt.Sprintf("  at (%.2f %.2f) layer %d: %s", e.At.X, e.At.Y, e.Layer, e.Desc)]++
		}
	}
	return m
}

// listSummary reads variant k's percentage and vias from Eagle's list of
// variants (variants.py's all/variants.txt).
func listSummary(name string, k int) (pct float64, vias int, ok bool) {
	text, err := os.ReadFile(testfix.Data(filepath.Join("testdata", "golden", "autoroute-variants", name, *effort, "all", "variants.txt")))
	if err != nil {
		return 0, 0, false
	}
	for _, m := range listRow.FindAllStringSubmatch(string(text), -1) {
		if n, _ := strconv.Atoi(m[1]); n == k {
			pct, _ = strconv.ParseFloat(m[2], 64)
			vias, _ = strconv.Atoi(m[3])
			return pct, vias, true
		}
	}
	return 0, 0, false
}

// report writes the results as markdown: a row per variant, then per
// board and overall totals over the variants Eagle has figures for.
func report(path string, results []*result) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Autorouter: Beagle against Eagle\n\nEffort %s, TopRouter %v, run %s. Left: connections left unrouted. ", *effort, *top, time.Now().Format("2006-01-02 15:04"))
	b.WriteString("Eagle's figures marked ~ come from its variants list (the variant's own result was not saved).\n\n")
	b.WriteString("| Board | Variant | Connections | Beagle left | Eagle left | Beagle vias | Eagle vias | Time |\n|---|---|---|---|---|---|---|---|\n")
	type tot struct{ bl, el, bv, ev, n, worse, better int }
	boards := map[string]*tot{}
	var order []string
	all := &tot{}
	for _, r := range results {
		el, ev := "-", "-"
		if r.eagle >= 0 {
			mark := ""
			if r.approx {
				mark = "~"
			}
			el, ev = fmt.Sprintf("%s%d", mark, r.eagle), fmt.Sprintf("%s%d", mark, r.evias)
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %d | %s | %d | %s | %s |\n", r.board, strings.ReplaceAll(r.variant, "|", `\|`), r.conns, r.unrouted, el, r.vias, ev, r.time.Round(time.Second))
		t := boards[r.board]
		if t == nil {
			t = &tot{}
			boards[r.board] = t
			order = append(order, r.board)
		}
		if r.eagle < 0 {
			continue
		}
		for _, x := range []*tot{t, all} {
			x.bl += r.unrouted
			x.el += r.eagle
			x.bv += r.vias
			x.ev += r.evias
			x.n++
			if r.unrouted > r.eagle {
				x.worse++
			} else if r.unrouted < r.eagle {
				x.better++
			}
		}
	}
	b.WriteString("\n## Totals over the variants with Eagle's figures\n\n| Board | Variants | Beagle left | Eagle left | Beagle vias | Eagle vias | Beagle better | Beagle worse |\n|---|---|---|---|---|---|---|---|\n")
	for _, n := range append(order, "ALL") {
		t := all
		if n != "ALL" {
			t = boards[n]
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %d | %d |\n", n, t.n, t.bl, t.el, t.bv, t.ev, t.better, t.worse)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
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
