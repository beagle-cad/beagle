// Command erccmp compares Beagle's ERC with Eagle's results saved by
// tools/drccheck -erc: messages are matched by their text (the schematic
// alone, as drccheck runs it, without the board).
//
//	erccmp [-v] [-eagle dir] schematic.sch ...
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"beagle/internal/editor"
	"beagle/internal/testfix"
	"beagle/tools/valdir"
)

func main() {
	verbose := flag.Bool("v", false, "list the differences")
	dir := flag.String("eagle", "", "directory with Eagle's results (default: where drccheck keeps them)")
	flag.Parse()
	for _, p := range flag.Args() {
		want, err := load(resultFile(*dir, p))
		if err != nil {
			fmt.Println(p, err)
			continue
		}
		e, err := editor.Open(p)
		if err != nil {
			fmt.Println(p, err)
			continue
		}
		got := map[string]int{}
		for _, m := range e.ERC() {
			got[m.Text]++
		}
		var missing, extra []string
		for t, n := range want {
			for k := got[t]; k < n; k++ {
				missing = append(missing, t)
			}
		}
		for t, n := range got {
			for k := want[t]; k < n; k++ {
				extra = append(extra, t)
			}
		}
		sort.Strings(missing)
		sort.Strings(extra)
		fmt.Printf("%-30s eagle %4d beagle %4d missing %4d extra %4d\n", filepath.Base(p), count(want), count(got), len(missing), len(extra))
		if *verbose {
			for _, t := range missing {
				fmt.Println("   missing:", t)
			}
			for _, t := range extra {
				fmt.Println("   extra:  ", t)
			}
		}
	}
}

// resultFile is the file drccheck wrote for a schematic.
func resultFile(dir, sch string) string {
	name := filepath.Base(sch) + ".txt"
	if dir != "" {
		return filepath.Join(dir, name)
	}
	p := filepath.Join(valdir.For(sch, "testdata/drc/eagle"), name)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return testfix.Data(filepath.Join("testdata", "drc", "eagle", name))
}

func count(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

// load reads drccheck's tab-separated list; the message is the fifth field.
func load(path string) (map[string]int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]int{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		fs := strings.Split(sc.Text(), "\t")
		if len(fs) > 4 {
			out[fs[4]]++
		}
	}
	return out, nil
}
