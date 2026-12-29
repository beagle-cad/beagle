package eagle

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Boards Eagle 9.6.1 wrote (its autorouter's results on the synthetic
// boards, testdata/golden/autoroute/synth-*) come back from Beagle's
// reader and writer byte for byte (line ends aside).
func TestSynthRoundTrip(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/golden/autoroute/synth-*/synth-*.brd")
	if len(files) == 0 {
		t.Skip("no synthetic goldens")
	}
	for _, p := range files {
		want, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f, err := ReadFile(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		var b strings.Builder
		if err := Write(&b, f.Eagle); err != nil {
			t.Fatal(err)
		}
		norm := func(s []byte) []byte { return bytes.ReplaceAll(s, []byte("\r\n"), []byte("\n")) }
		if g, w := norm([]byte(b.String())), norm(want); !bytes.Equal(g, w) {
			gl, wl := strings.Split(string(g), "\n"), strings.Split(string(w), "\n")
			for i := 0; i < len(gl) && i < len(wl); i++ {
				if gl[i] != wl[i] {
					t.Errorf("%s line %d:\n got  %s\n want %s", filepath.Base(p), i+1, gl[i], wl[i])
					break
				}
			}
		}
	}
}
