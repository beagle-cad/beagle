package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

// TestNewDrawingMatchesEagle compares Beagle's new drawings with the files
// Eagle writes for a new schematic, board and library (apart from the
// design rules' description texts, which Beagle words itself).
func TestNewDrawingMatchesEagle(t *testing.T) {
	for k, name := range map[DrawingKind]string{Schematic: "empty.sch", Board: "empty.brd", Library: "empty.lbr"} {
		want, err := os.ReadFile(testfix.Data(filepath.Join("../../testdata/parity/base", name)))
		if err != nil {
			t.Skip("Eagle's new drawings not present")
		}
		var b strings.Builder
		if err := eagle.Write(&b, NewDrawing(k).Eagle); err != nil {
			t.Fatal(err)
		}
		w := stripDescriptions(string(want))
		g := stripDescriptions(b.String())
		if w != g {
			wl, gl := strings.Split(w, "\n"), strings.Split(g, "\n")
			for i := 0; i < len(wl) && i < len(gl); i++ {
				if wl[i] != gl[i] {
					t.Errorf("%s line %d:\n eagle  %s\n beagle %s", name, i+1, wl[i], gl[i])
					break
				}
			}
			if len(wl) != len(gl) {
				t.Errorf("%s: %d lines, Beagle %d", name, len(wl), len(gl))
			}
		}
	}
}

// stripDescriptions removes the <description> elements of design rules.
func stripDescriptions(s string) string {
	var out []string
	inRules, inDesc := false, false
	for _, l := range strings.Split(s, "\n") {
		switch {
		case strings.HasPrefix(l, "<designrules"):
			inRules = true
		case strings.HasPrefix(l, "</designrules>"):
			inRules = false
		}
		if inRules && strings.HasPrefix(l, "<description") {
			inDesc = true
		}
		if inDesc {
			if strings.Contains(l, "</description>") {
				inDesc = false
			}
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}
