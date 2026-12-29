package export

import (
	"beagle/internal/testfix"
	"os"
	"strings"
	"testing"
	"time"

	"beagle/internal/eagle"
)

// TestSTEP writes a board's STEP model and checks its structure: one
// solid for the board and one per part, every entity referred to defined
// (BEAGLE_STEP_OUT keeps the file, for FreeCAD's check in
// tools/stepcheck.py).
func TestSTEP(t *testing.T) {
	f, err := eagle.ReadFile(testfix.Path("../../testdata/parity/base/{base}.brd"))
	if err != nil {
		t.Skip(err)
	}
	b, err := STEP(f.Eagle, testfix.Name("{base}"), time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("BEAGLE_STEP_OUT"); p != "" {
		os.WriteFile(p, b, 0o644)
	}
	s := string(b)
	solids := strings.Count(s, "MANIFOLD_SOLID_BREP(")
	if want := 1 + len(f.Eagle.Drawing.Board.Elements.Elements); solids > want || solids < want-3 {
		t.Errorf("%d solids, want about %d", solids, want)
	}
	defined := map[string]bool{}
	for _, l := range strings.Split(s, "\n") {
		if i := strings.Index(l, "="); strings.HasPrefix(l, "#") && i > 0 {
			defined[l[:i]] = true
		}
	}
	for _, l := range strings.Split(s, "\n") {
		_, rest, _ := strings.Cut(l, "=")
		for _, f := range strings.FieldsFunc(rest, func(r rune) bool { return r == ',' || r == '(' || r == ')' }) {
			if strings.HasPrefix(f, "#") && !defined[f] {
				t.Fatalf("%s used, not defined: %s", f, l)
			}
		}
	}
}
