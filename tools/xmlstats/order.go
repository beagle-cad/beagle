package main

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// orderReport merges observed attribute orders per element into one total
// order (topological), then compares it with the DTD declaration order.
func orderReport(stats map[string]*elemStat, dtdPath string) {
	src, err := os.ReadFile(dtdPath)
	if err != nil {
		fmt.Println("no DTD:", err)
		return
	}
	reAtt := regexp.MustCompile(`(?s)<!ATTLIST\s+([\w.-]+)(.*?)>`)
	reName := regexp.MustCompile(`(?m)^\s+([\w.-]+)\s+(%\w+;|\([^)]*\)|[A-Z]+)`)
	dtd := map[string][]string{}
	for _, m := range reAtt.FindAllStringSubmatch(string(src), -1) {
		for _, a := range reName.FindAllStringSubmatch(m[2], -1) {
			dtd[m[1]] = append(dtd[m[1]], a[1])
		}
	}
	var names []string
	for n := range stats {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		// Build precedence edges from observed orders.
		after := map[string]map[string]bool{}
		nodes := map[string]bool{}
		for o := range stats[n].orders {
			as := strings.Fields(o)
			for i := range as {
				nodes[as[i]] = true
				for j := i + 1; j < len(as); j++ {
					if after[as[i]] == nil {
						after[as[i]] = map[string]bool{}
					}
					after[as[i]][as[j]] = true
				}
			}
		}
		// Check DTD order against observed precedence.
		d := dtd[n]
		pos := map[string]int{}
		for i, a := range d {
			pos[a] = i
		}
		var bad []string
		for a, bs := range after {
			for b := range bs {
				pa, oka := pos[a]
				pb, okb := pos[b]
				if !oka || !okb {
					continue
				}
				if pa > pb {
					bad = append(bad, a+" before "+b)
				}
			}
		}
		var extra []string
		for a := range nodes {
			if _, ok := pos[a]; !ok {
				extra = append(extra, a)
			}
		}
		sort.Strings(bad)
		sort.Strings(extra)
		if len(bad) > 0 || len(extra) > 0 {
			fmt.Printf("<%s> dtd=%v\n", n, d)
			for _, b := range bad {
				fmt.Println("   observed:", b)
			}
			if len(extra) > 0 {
				fmt.Println("   undeclared:", extra)
			}
		}
	}
}
