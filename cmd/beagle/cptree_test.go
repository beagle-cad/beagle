package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Control Panel's tree and its search as Eagle 9.6.1's.

func TestWildcardMatch(t *testing.T) {
	for _, c := range []struct {
		p, s string
		want bool
	}{
		{"r", "R", true}, {"r", "RELAY", false}, {"r08*", "R0805", true}, {"*.txt", "inner.txt", true},
		{"*", "libraries", true}, {"b?ta.cam", "beta.cam", true}, {"nand", "NAND", true}, {"R0805", "R0603", false},
	} {
		if got := wildcardMatch(c.p, c.s); got != c.want {
			t.Errorf("wildcardMatch(%q, %q) = %v", c.p, c.s, got)
		}
	}
}

func TestCpSortEntries(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"zeta.sch", "alpha.brd", "mid.lbr", "beta.cam", "aaa.txt", "omega.scr", "gamma.ulp",
		"delta.png", "readme.md", "kappa.dru", "file10.txt", "file9.txt"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o644)
	}
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	names := func(byType bool) string {
		ents, _ := os.ReadDir(dir)
		cpSortEntries(ents, byType)
		var out []string
		for _, e := range ents {
			out = append(out, e.Name())
		}
		return strings.Join(out, " ")
	}
	if got, want := names(false), "sub aaa.txt alpha.brd beta.cam delta.png file9.txt file10.txt gamma.ulp kappa.dru mid.lbr omega.scr readme.md zeta.sch"; got != want {
		t.Errorf("by name:\n got %s\nwant %s", got, want)
	}
	// Eagle's by type: the folders, then .brd .cam .dru .lbr .md .png .sch
	// .scr .txt .ulp.
	if got, want := names(true), "sub alpha.brd beta.cam kappa.dru mid.lbr readme.md delta.png zeta.sch omega.scr aaa.txt file9.txt file10.txt gamma.ulp"; got != want {
		t.Errorf("by type:\n got %s\nwant %s", got, want)
	}
}

func TestCpLibContents(t *testing.T) {
	p := filepath.Join("..", "..", "testdata", "parity", "base", "beagle-test.lbr")
	if _, err := os.Stat(p); err != nil {
		t.Skip("no beagle-test.lbr")
	}
	items := cpLibContents(p)
	var names []string
	for _, it := range items {
		names = append(names, it.name)
	}
	if got, want := strings.Join(names, " "), "7400 C GND R Footprints Symbols"; got != want {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if items[0].desc != "Test dual NAND gate." {
		t.Errorf("7400's description %q", items[0].desc)
	}
	if !cpMatches(items[0], []string{"nand"}) || !cpMatches(items[0], []string{"Test", "dual"}) || cpMatches(items[0], []string{"nor"}) {
		t.Error("7400 matched by its description's words, and only those")
	}
	if cpMatches(items[4], []string{"Footprints"}) {
		t.Error("the Footprints group matched")
	}
}

func TestCpWalkSearch(t *testing.T) {
	leaf := func(id, name string) *cpItem { return &cpItem{id: id, name: name, kind: cpLibItem} }
	branch := func(name string, kids ...*cpItem) *cpItem {
		return &cpItem{id: name, name: name, kind: cpDir, kids: func() []*cpItem { return kids }}
	}
	root := &cpItem{id: "S", name: "S", kind: cpSection, kids: func() []*cpItem {
		return []*cpItem{branch("a", leaf("r", "R"), leaf("C", "C")), branch("b", leaf("R1", "R1"), branch("c", leaf("r2", "R")))}
	}}
	roots := []*cpItem{root}
	find := func(sel string, forward bool, q string) string {
		f := cpWalkSearch(roots, sel, strings.Fields(q), forward, make(chan struct{}))
		if f.item == nil {
			return ""
		}
		return strings.Join(append(f.above, f.item.id), "/")
	}
	for _, c := range []struct {
		sel     string
		forward bool
		q, want string
	}{
		{"S", true, "R", "S/a/r"},
		{"r", true, "R", "S/b/c/r2"},
		{"r2", true, "R", "S/a/r"}, // wrapped around
		{"C", false, "R", "S/a/r"},
		{"S", false, "R", "S/b/c/r2"}, // backward from the top: the last one
		{"S", true, "zzz", ""},
		{"r", true, "R*", "S/b/R1"},
		{"b", true, "c", "S/b/c"}, // folders match by name
	} {
		if got := find(c.sel, c.forward, c.q); got != c.want {
			t.Errorf("from %s forward %v %q: %q, want %q", c.sel, c.forward, c.q, got, c.want)
		}
	}
}
