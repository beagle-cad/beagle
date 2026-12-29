package eagle

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/testfix"
)

// TestWrite7 compares Write7 with Eagle 9.6.1's WRITE 7 of the same
// drawings (testdata/eagle7: 96-x as Eagle saved it, 7-x its EAGLE 7.x
// copy), byte for byte.
func TestWrite7(t *testing.T) {
	ins := testfix.Glob("../../testdata/eagle7/96-*")
	if len(ins) == 0 {
		t.Skip("no testdata/eagle7")
	}
	for _, in := range ins {
		want, err := os.ReadFile(filepath.Join(filepath.Dir(in), "7-"+strings.TrimPrefix(filepath.Base(in), "96-")))
		if err != nil {
			t.Fatal(err)
		}
		f, err := ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		if err := Write7(&got, f.Eagle); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes(), want) {
			g, w := strings.Split(got.String(), "\n"), strings.Split(string(want), "\n")
			for i := range min(len(g), len(w)) {
				if g[i] != w[i] {
					t.Errorf("%s line %d:\n beagle %s\n eagle  %s", filepath.Base(in), i+1, g[i], w[i])
					break
				}
			}
			if len(g) != len(w) {
				t.Errorf("%s: %d lines, Eagle %d", filepath.Base(in), len(g), len(w))
			}
		}
	}
}

// TestWrite7Groups checks that persistent groups are left out (Eagle's
// WRITE 7 of a schematic with groups, tools/w7diff.py).
func TestWrite7Groups(t *testing.T) {
	f, err := ReadFile("../../testdata/parity/eagle/grp-brd/pair.brd")
	if err != nil {
		t.Skip(err)
	}
	var b bytes.Buffer
	if err := Write7(&b, f.Eagle); err != nil {
		t.Fatal(err)
	}
	if s := b.String(); strings.Contains(s, "grouprefs") || strings.Contains(s, "<groups") || !strings.Contains(s, `version="7.7.0"`) {
		t.Error("groups kept or version not 7.7.0")
	}
}
