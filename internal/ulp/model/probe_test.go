package model

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
	"beagle/internal/ulp"
)

const (
	baseDir  = "../../../testdata/parity/base"
	probeDir = "../../../tools/ulpcmp/probes"
	eagleDir = "../../../testdata/ulp/eagle"
)

// showDiffs is how many differing lines a probe reports (PROBE_DIFFS
// sets it).
var showDiffs = 8

func init() {
	if n, err := strconv.Atoi(os.Getenv("PROBE_DIFFS")); err == nil {
		showDiffs = n
	}
}

// hostFor loads a base drawing into a host of the editor its extension
// names.
func hostFor(t *testing.T, name string) *Host {
	t.Helper()
	path := testfix.Data(filepath.Join(baseDir, name))
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	abs, _ := filepath.Abs(path)
	h := &Host{}
	switch filepath.Ext(name) {
	case ".brd":
		h.Kind, h.Board, h.BoardPath = "board", f, abs
	case ".sch":
		h.Kind, h.Schematic, h.SchematicPath = "schematic", f, abs
	case ".lbr":
		h.Kind, h.Library, h.LibraryPath = "library", f, abs
	}
	return h
}

// runFile runs a ULP file with arguments.
func runFile(t *testing.T, path string, h *Host, args ...string) (string, error) {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := ulp.Parse(path, string(src), ulp.Options{})
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	in := ulp.NewInterp(prog, h)
	var out strings.Builder
	in.Stdout = &out
	_, err = in.Run(append([]string{path}, args...))
	return out.String(), err
}

func lines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// areaRe matches area members. Library areas include text widths in
// Eagle's own fonts, which Beagle's fonts approximate (within 0.1 mm), so
// they are not compared.
var areaRe = regexp.MustCompile(`area -?\d+ -?\d+ -?\d+ -?\d+`)

// libRe matches the library probe's file name (Eagle ran on a copy in a
// temporary directory).
var libRe = regexp.MustCompile(`^library '[^']*'`)

// knownDiffs are Eagle's lines Beagle can't reproduce from the file.
var knownDiffs = map[string]bool{}

// mask hides what can't match in a probe line.
func mask(line string, library bool) string {
	line = libRe.ReplaceAllString(line, "library *")
	if library && os.Getenv("PROBE_AREAS") == "" {
		line = areaRe.ReplaceAllString(line, "area *")
	}
	return line
}

// TestEagleProbes runs Beagle's probe ULPs on the base drawings and
// compares their output with what Eagle 9.6.1 printed.
func TestEagleProbes(t *testing.T) {
	cached := testfix.Glob(filepath.Join(eagleDir, "*.txt"))
	if len(cached) == 0 {
		t.Skip("no cached Eagle output")
	}
	for _, c := range cached {
		base := filepath.Base(c)
		parts := strings.Split(strings.TrimSuffix(base, ".txt"), ".")
		drawing, probe := parts[0]+"."+parts[1], parts[2]
		t.Run(drawing+"."+probe, func(t *testing.T) {
			h := hostFor(t, drawing)
			out := filepath.Join(t.TempDir(), "out.txt")
			if _, err := runFile(t, filepath.Join(probeDir, probe+".ulp"), h, out); err != nil {
				t.Fatalf("run: %v", err)
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			want, _ := os.ReadFile(c)
			compareLines(t, lines(string(got)), lines(string(want)), probe == "library")
		})
	}
}

func compareLines(t *testing.T, got, want []string, library bool) {
	t.Helper()
	bad := 0
	for i := 0; i < max(len(got), len(want)); i++ {
		var g, w string
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if mask(g, library) == mask(w, library) || knownDiffs[w] {
			continue
		}
		if bad++; bad <= showDiffs {
			t.Errorf("line %d:\n got %q\nwant %q", i+1, g, w)
		}
	}
	if bad > showDiffs {
		t.Errorf("%d differing lines in all (%d lines, Eagle %d)", bad, len(got), len(want))
	}
}
