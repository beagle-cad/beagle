// Command bincmp compares Beagle's reading of Eagle's binary (pre-6.0)
// drawings with Eagle 9.6.1's own conversion of them
// (testdata/golden/binconv in the validation folder, see internal/testfix;
// made by tools/refharness resave). For each
// file it counts the XML lines that differ, by element.
//
//	go run ./tools/bincmp [-v] [-n 5] [files...]
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

var tagRe = regexp.MustCompile(`^<(/?\w+)`)

func main() {
	verbose := flag.Bool("v", false, "show differing lines")
	n := flag.Int("n", 5, "lines to show per element")
	golden := flag.String("golden", "testdata/golden/binconv", "Eagle's conversions")
	flag.Parse()
	files := flag.Args()
	if len(files) == 0 {
		b, err := os.ReadFile(testfix.Data(filepath.Join(*golden, "files.txt")))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		files = strings.Fields(string(b))
	}
	same, total := 0, 0
	tagTotals := map[string]int{}
	for _, f := range files {
		want, err := os.ReadFile(testfix.Data(filepath.Join(*golden, f)))
		if err != nil {
			continue
		}
		total++
		ef, err := eagle.ReadFile(testfix.Data(f))
		if err != nil {
			fmt.Printf("FAIL %s: %v\n", f, err)
			continue
		}
		var buf bytes.Buffer
		if err := eagle.Write(&buf, ef.Eagle); err != nil {
			fmt.Printf("FAIL %s: write: %v\n", f, err)
			continue
		}
		got := buf.Bytes()
		w := lines(want)
		g := lines(got)
		if strings.Join(w, "\n") == strings.Join(g, "\n") {
			same++
			continue
		}
		missing, extra := diff(w, g)
		byTag := map[string][2][]string{}
		for _, l := range missing {
			t := tag(l)
			e := byTag[t]
			e[0] = append(e[0], l)
			byTag[t] = e
		}
		for _, l := range extra {
			t := tag(l)
			e := byTag[t]
			e[1] = append(e[1], l)
			byTag[t] = e
		}
		var tags []string
		for t := range byTag {
			tags = append(tags, t)
		}
		sort.Strings(tags)
		var parts []string
		for _, t := range tags {
			parts = append(parts, fmt.Sprintf("%s -%d +%d", t, len(byTag[t][0]), len(byTag[t][1])))
			tagTotals[t] += len(byTag[t][0]) + len(byTag[t][1])
		}
		fmt.Printf("DIFF %s: %s\n", f, strings.Join(parts, ", "))
		if *verbose {
			for _, t := range tags {
				for i, l := range byTag[t][0] {
					if i < *n {
						fmt.Println("   - " + l)
					}
				}
				for i, l := range byTag[t][1] {
					if i < *n {
						fmt.Println("   + " + l)
					}
				}
			}
		}
	}
	var tags []string
	for t := range tagTotals {
		tags = append(tags, t)
	}
	sort.Slice(tags, func(i, j int) bool { return tagTotals[tags[i]] > tagTotals[tags[j]] })
	var parts []string
	for _, t := range tags {
		parts = append(parts, fmt.Sprintf("%s %d", t, tagTotals[t]))
	}
	fmt.Printf("%d of %d files identical; differing lines: %s\n", same, total, strings.Join(parts, ", "))
}

func lines(b []byte) []string {
	var out []string
	s := bufio.NewScanner(bytes.NewReader(b))
	s.Buffer(make([]byte, 1<<20), 1<<26)
	for s.Scan() {
		out = append(out, strings.TrimRight(s.Text(), "\r"))
	}
	return out
}

func tag(l string) string {
	if m := tagRe.FindStringSubmatch(l); m != nil {
		return strings.TrimPrefix(m[1], "/")
	}
	return "(text)"
}

// diff returns the lines of a missing from b and those of b not in a, as
// multisets.
func diff(a, b []string) (missing, extra []string) {
	cnt := map[string]int{}
	for _, l := range b {
		cnt[l]++
	}
	for _, l := range a {
		if cnt[l] > 0 {
			cnt[l]--
		} else {
			missing = append(missing, l)
		}
	}
	cnt = map[string]int{}
	for _, l := range a {
		cnt[l]++
	}
	for _, l := range b {
		if cnt[l] > 0 {
			cnt[l]--
		} else {
			extra = append(extra, l)
		}
	}
	return
}
