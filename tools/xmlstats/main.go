// Command xmlstats reports, for a set of Eagle XML files, how often each
// element appears, how often each attribute is present, and the most common
// values. It is used to learn Eagle's writer conventions (which default
// values it writes explicitly and which it omits).
package main

import (
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type attrStat struct {
	present int
	values  map[string]int
}

type elemStat struct {
	count    int
	attrs    map[string]*attrStat
	orders   map[string]int
	parents  map[string]int
	children map[string]int
}

func main() {
	top := flag.Int("top", 4, "values to show per attribute")
	only := flag.String("elem", "", "comma-separated elements to report (default all)")
	dtdOrder := flag.String("dtdorder", "", "compare attribute order with this DTD and exit")
	flag.Parse()
	stats := map[string]*elemStat{}
	get := func(n string) *elemStat {
		s := stats[n]
		if s == nil {
			s = &elemStat{attrs: map[string]*attrStat{}, orders: map[string]int{}, parents: map[string]int{}, children: map[string]int{}}
			stats[n] = s
		}
		return s
	}
	nfiles := 0
	for _, root := range flag.Args() {
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".sch", ".brd", ".lbr":
			default:
				return nil
			}
			f, err := os.Open(p)
			if err != nil {
				return nil
			}
			defer f.Close()
			nfiles++
			d := xml.NewDecoder(f)
			d.Strict = false
			var stack []string
			for {
				tok, err := d.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					fmt.Fprintln(os.Stderr, p, err)
					break
				}
				switch t := tok.(type) {
				case xml.StartElement:
					s := get(t.Name.Local)
					s.count++
					var names []string
					for _, a := range t.Attr {
						names = append(names, a.Name.Local)
						as := s.attrs[a.Name.Local]
						if as == nil {
							as = &attrStat{values: map[string]int{}}
							s.attrs[a.Name.Local] = as
						}
						as.present++
						as.values[a.Value]++
					}
					s.orders[strings.Join(names, " ")]++
					if len(stack) > 0 {
						s.parents[stack[len(stack)-1]]++
						get(stack[len(stack)-1]).children[t.Name.Local]++
					}
					stack = append(stack, t.Name.Local)
				case xml.EndElement:
					stack = stack[:len(stack)-1]
				}
			}
			return nil
		})
	}
	fmt.Printf("%d files\n", nfiles)
	if *dtdOrder != "" {
		orderReport(stats, *dtdOrder)
		return
	}
	var names []string
	for n := range stats {
		names = append(names, n)
	}
	sort.Strings(names)
	want := map[string]bool{}
	for _, e := range strings.Split(*only, ",") {
		if e != "" {
			want[e] = true
		}
	}
	for _, n := range names {
		if len(want) > 0 && !want[n] {
			continue
		}
		s := stats[n]
		fmt.Printf("\n<%s> x%d parents=%v\n", n, s.count, keys(s.parents, 6))
		var an []string
		for a := range s.attrs {
			an = append(an, a)
		}
		sort.Strings(an)
		for _, a := range an {
			as := s.attrs[a]
			fmt.Printf("  %-26s %7d/%-7d %s\n", a, as.present, s.count, keys(as.values, *top))
		}
		fmt.Printf("  orders: %s\n", keys(s.orders, 3))
	}
}

func keys(m map[string]int, n int) string {
	type kv struct {
		k string
		v int
	}
	var kvs []kv
	for k, v := range m {
		kvs = append(kvs, kv{k, v})
	}
	sort.Slice(kvs, func(i, j int) bool {
		if kvs[i].v != kvs[j].v {
			return kvs[i].v > kvs[j].v
		}
		return kvs[i].k < kvs[j].k
	})
	var parts []string
	for i, x := range kvs {
		if i >= n {
			parts = append(parts, fmt.Sprintf("...(%d more)", len(kvs)-n))
			break
		}
		k := x.k
		if len(k) > 40 {
			k = k[:40] + "..."
		}
		parts = append(parts, fmt.Sprintf("%q:%d", k, x.v))
	}
	return strings.Join(parts, " ")
}
