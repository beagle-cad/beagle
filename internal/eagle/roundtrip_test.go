package eagle

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/testfix"
)

// TestRoundTripSamples checks that 9.6.1 files written by Eagle are
// reproduced byte for byte.
func TestRoundTripSamples(t *testing.T) {
	files := testfix.Glob("../../sample/*")
	n := 0
	for _, p := range files {
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".sch" && ext != ".brd" && ext != ".lbr" {
			continue
		}
		want, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(want[:200], []byte(`version="9.6.1"`)) {
			continue // older format: covered by the golden corpus test
		}
		n++
		f, err := Read(bytes.NewReader(want))
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		for _, w := range f.Warnings {
			t.Errorf("%s: warning %v", p, w)
		}
		var got bytes.Buffer
		if err := Write(&got, f.Eagle); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes(), want) {
			t.Errorf("%s: round trip differs", p)
		}
	}
	if n == 0 {
		t.Skip("no 9.6.1 sample files")
	}
}

func TestCoordFormatting(t *testing.T) {
	cases := map[string]string{
		"0": "0", "0.1524": "0.1524", "-2.54": "-2.54", "1.000000": "1",
		"-0.0000001": "0", "0.000003": "0.000003125", "0.002540625": "0.002540625",
	}
	for in, want := range cases {
		c := MustCoord(in)
		if got := c.String(); got != want {
			t.Errorf("%s: got %s want %s", in, got, want)
		}
	}
}

func TestRotation(t *testing.T) {
	for _, s := range []string{"R0", "R90", "MR180", "SR0", "SMR45", "R202.5"} {
		r := MustRotation(s)
		if r.String() != s {
			t.Errorf("%s -> %s", s, r)
		}
	}
	if r := MustRotation("MSR90"); r.String() != "SMR90" {
		t.Errorf("flag order not normalized: %s", r)
	}
}

// Every internal value must survive format then parse unchanged.
func TestCoordFormatParseIdentity(t *testing.T) {
	check := func(c Coord) {
		back, err := ParseCoord(c.String())
		if err != nil || back != c {
			t.Fatalf("%d -> %q -> %d (%v)", c, c.String(), back, err)
		}
	}
	for c := Coord(-200000); c <= 200000; c++ {
		check(c)
	}
	for c := Coord(1); c < 1<<40; c = c*3 + 7 {
		check(c)
		check(-c)
	}
}

// TestRoundTripGoldenCorpus round-trips every file Eagle 9.6.1 re-saved
// into testdata/golden (see tools/refharness resave). The corpus is built
// locally from an Eagle installation and is not committed, so the test
// skips when it is absent.
func TestRoundTripGoldenCorpus(t *testing.T) {
	roots := testfix.List("../../testdata/golden/autodesk")
	if len(roots) == 0 {
		t.Skip("golden corpus not present")
	}
	n := 0
	walk := func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".sch", ".brd", ".lbr":
		default:
			return nil
		}
		want, err := os.ReadFile(p)
		if err != nil {
			t.Error(err)
			return nil
		}
		if !bytes.Contains(want[:min(len(want), 300)], []byte(`version="9.6.1"`)) {
			return nil // only files written by Eagle 9.6.1 must round-trip exactly
		}
		n++
		f, err := Read(bytes.NewReader(want))
		if err != nil {
			t.Errorf("%s: %v", p, err)
			return nil
		}
		var got bytes.Buffer
		if err := Write(&got, f.Eagle); err != nil {
			t.Errorf("%s: %v", p, err)
			return nil
		}
		if !bytes.Equal(got.Bytes(), want) {
			t.Errorf("%s: round trip differs (run beaglecon roundtrip for details)", p)
		}
		return nil
	}
	for _, root := range roots {
		filepath.Walk(root, walk)
	}
	t.Logf("%d golden files", n)
}
