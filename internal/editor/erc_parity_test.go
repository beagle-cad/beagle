package editor

import (
	"beagle/internal/testfix"
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestERCParity compares Beagle's ERC with Eagle's saved results (by
// message text): the pair's schematic and the small ERC test schematics
// in testdata/erc (each with its Eagle result next to it).
func TestERCParity(t *testing.T) {
	cases := map[string]string{}
	for _, n := range ercBoards() {
		cases[testfix.Path("../../sample/"+n+".sch")] = testfix.Path("../../testdata/drc/eagle/" + n + ".sch.txt")
	}
	for _, p := range testfix.Glob("../../testdata/erc/*.sch") {
		cases[p] = p + ".txt"
	}
	for sch, res := range cases {
		want, err := readERCResult(res)
		if err != nil {
			t.Errorf("%s: %v", res, err)
			continue
		}
		e, err := Open(sch)
		if err != nil {
			t.Errorf("%s: %v", sch, err)
			continue
		}
		for _, m := range e.ERC() {
			want[m.Text]--
		}
		var diff []string
		for text, n := range want {
			switch {
			case n > 0:
				diff = append(diff, "missing: "+text)
			case n < 0:
				diff = append(diff, "extra: "+text)
			}
		}
		sort.Strings(diff)
		for _, d := range diff {
			t.Errorf("%s: %s", filepath.Base(sch), d)
		}
	}
}

// readERCResult counts the messages of a result saved by tools/drccheck
// (tab-separated, the message in the fifth field).
func readERCResult(path string) (map[string]int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]int{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if fs := strings.Split(sc.Text(), "\t"); len(fs) > 4 && fs[0] == "E" {
			out[fs[4]]++
		}
	}
	return out, sc.Err()
}

// TestERCSignatures compares the messages' approval signatures (code,
// sheet, position and fields, see ercSignature) with Eagle's, built from
// the same saved results.
func TestERCSignatures(t *testing.T) {
	cases := map[string]string{}
	for _, n := range ercBoards() {
		cases[testfix.Path("../../sample/"+n+".sch")] = testfix.Path("../../testdata/drc/eagle/" + n + ".sch.txt")
	}
	for _, p := range testfix.Glob("../../testdata/erc/*.sch") {
		cases[p] = p + ".txt"
	}
	for sch, res := range cases {
		b, err := os.ReadFile(res)
		if err != nil {
			t.Errorf("%s: %v", res, err)
			continue
		}
		want := map[string]int{}
		for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
			f := strings.Split(l, "\t")
			if len(f) < 14 || f[0] != "E" {
				continue
			}
			x, _ := strconv.Atoi(f[6])
			y, _ := strconv.Atoi(f[7])
			sig := strings.Join(append([]string{f[3], f[5], ercCoord(float64(x) / 320000), ercCoord(float64(y) / 320000)}, f[8:14]...), ",")
			if k, ok := looseSignature(sig); ok {
				sig = k // Beagle's position is close (markERCApprovals)
			}
			want[sig]++
		}
		e, err := Open(sch)
		if err != nil {
			t.Errorf("%s: %v", sch, err)
			continue
		}
		for _, m := range e.ERC() {
			if k, ok := looseSignature(m.Sig); ok {
				want[k]--
			} else if m.Sig != "" {
				want[m.Sig]--
			}
		}
		var diff []string
		for sig, n := range want {
			switch {
			case n > 0:
				diff = append(diff, "missing: "+sig)
			case n < 0:
				diff = append(diff, "extra: "+sig)
			}
		}
		sort.Strings(diff)
		for _, d := range diff {
			t.Errorf("%s: %s", filepath.Base(sch), d)
		}
	}
}

// ercBoards are the schematics (sample/<name>.sch, see testfix.Path) with
// Eagle's ERC result in testdata/drc/eagle.
func ercBoards() []string {
	return testfix.Pick("TestERCParity/drawings", []string{"{base}"})
}
