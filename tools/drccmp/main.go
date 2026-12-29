// Command drccmp compares Beagle's DRC with Eagle's results saved by
// tools/drccheck: errors are matched by code, layer and position.
//
//	drccmp [-v] [-tol 0.1] board.brd ...
package main

import (
	"bufio"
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

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/testfix"
	"beagle/tools/valdir"
)

type eagleErr struct {
	code, layer int
	desc        string
	at          geom.Pt
	box         geom.Rect // bounds of the error contour
	points      int       // contour points (4 for text boxes)
}

func main() {
	verbose := flag.Bool("v", false, "list unmatched errors")
	tol := flag.Float64("tol", 0.1, "position tolerance in mm")
	dir := flag.String("eagle", "", "directory with Eagle's results (default: where drccheck keeps them)")
	flag.Parse()
	if p := os.Getenv("BEAGLE_DRC_PROF"); p != "" {
		f, _ := os.Create(p)
		pprof.StartCPUProfile(f)
		defer f.Close()
		defer pprof.StopCPUProfile()
	}
	for _, p := range flag.Args() {
		want, err := load(resultFile(*dir, p))
		if err != nil {
			fmt.Println(p, err)
			continue
		}
		f, err := eagle.ReadFile(p)
		if err != nil {
			fmt.Println(p, err)
			continue
		}
		t0 := time.Now()
		got := drc.Check(f)
		el := time.Since(t0)
		used := make([]bool, len(got))
		matched := make([]bool, len(want))
		// Match by position first, then text boxes by containment (Beagle's
		// text metrics differ).
		for pass := 0; pass < 2; pass++ {
			for wi, w := range want {
				if matched[wi] {
					continue
				}
				best, bd := -1, math.Inf(1)
				for i, g := range got {
					if used[i] || g.Code != w.code || g.Layer != w.layer {
						continue
					}
					d := g.At.Dist(w.at)
					if pass == 1 && w.points == 4 && w.box.Inflate(*tol).Contains(g.At) {
						d = 0
					}
					if d <= *tol && d < bd {
						best, bd = i, d
					}
				}
				if best >= 0 {
					used[best], matched[wi] = true, true
				}
			}
		}
		var missing []eagleErr
		for wi, w := range want {
			if !matched[wi] {
				missing = append(missing, w)
			}
		}
		var extra []drc.Error
		for i, g := range got {
			if !used[i] {
				extra = append(extra, g)
			}
		}
		fmt.Printf("%-36s eagle %4d beagle %4d missing %4d extra %4d (%s)\n", filepath.Base(p), len(want), len(got), len(missing), len(extra), el.Round(time.Millisecond))
		count := map[string][2]int{}
		for _, m := range missing {
			v := count[strconv.Itoa(m.code)+" "+m.desc]
			v[0]++
			count[strconv.Itoa(m.code)+" "+m.desc] = v
		}
		for _, x := range extra {
			v := count[strconv.Itoa(x.Code)+" "+x.Desc]
			v[1]++
			count[strconv.Itoa(x.Code)+" "+x.Desc] = v
		}
		var keys []string
		for k := range count {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("    %-40s missing %4d extra %4d\n", k, count[k][0], count[k][1])
		}
		if *verbose {
			for _, m := range missing {
				fmt.Printf("    - %d %s L%d (%.3f %.3f)\n", m.code, m.desc, m.layer, m.at.X, m.at.Y)
			}
			for _, x := range extra {
				fmt.Printf("    + %d %s L%d (%.3f %.3f)\n", x.Code, x.Desc, x.Layer, x.At.X, x.At.Y)
			}
		}
	}
}

// resultFile is the file drccheck wrote for a board.
func resultFile(dir, board string) string {
	name := filepath.Base(board) + ".txt"
	if dir != "" {
		return filepath.Join(dir, name)
	}
	p := filepath.Join(valdir.For(board, "testdata/drc/eagle"), name)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return testfix.Data(filepath.Join("testdata", "drc", "eagle", name))
}

func load(p string) ([]eagleErr, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []eagleErr
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Split(sc.Text(), "\t")
		if parts[0] == "C" && len(out) > 0 && len(parts) >= 5 {
			x, _ := strconv.ParseFloat(parts[1], 64)
			y, _ := strconv.ParseFloat(parts[2], 64)
			l := &out[len(out)-1]
			l.box = l.box.Extend(geom.Pt{X: x / 320000, Y: y / 320000})
			l.points++
			continue
		}
		if parts[0] != "E" || len(parts) < 8 {
			continue
		}
		code, _ := strconv.Atoi(parts[3])
		layer, _ := strconv.Atoi(parts[5])
		x, _ := strconv.ParseFloat(parts[6], 64)
		y, _ := strconv.ParseFloat(parts[7], 64)
		out = append(out, eagleErr{code: code, layer: layer, desc: parts[4], at: geom.Pt{X: x / 320000, Y: y / 320000}, box: geom.EmptyRect()})
	}
	return out, nil
}
