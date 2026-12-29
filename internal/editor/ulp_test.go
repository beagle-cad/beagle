package editor

import (
	"beagle/internal/testfix"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// TestRunULP: RUN in an editor without a user interface runs the ULP
// there and then; Beagle's board probe prints what Eagle's run of it
// printed (tools/ulpcmp, testdata/ulp/eagle), and an exit command runs
// in the editor.
func TestRunULP(t *testing.T) {
	want, err := os.ReadFile(testfix.Data("../../testdata/ulp/eagle/pair.brd.board.txt"))
	if err != nil {
		t.Skip("no Eagle output cached")
	}
	e := openBase(t, "pair.brd")
	probe, _ := filepath.Abs("../../tools/ulpcmp/probes/board.ulp")
	out := filepath.Join(t.TempDir(), "probe.txt")
	if err := e.Exec("RUN '" + filepath.ToSlash(probe) + "' '" + filepath.ToSlash(out) + "';"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	norm := func(b []byte) string { return strings.ReplaceAll(string(b), "\r\n", "\n") }
	if norm(got) != norm(want) {
		t.Errorf("the probe's output differs from Eagle's")
	}
	ulp := filepath.Join(t.TempDir(), "grid.ulp")
	os.WriteFile(ulp, []byte(`exit("GRID MM 2;");`), 0o644)
	if err := e.Exec("RUN '" + filepath.ToSlash(ulp) + "';"); err != nil {
		t.Fatal(err)
	}
	if g := e.File.Drawing.Grid; g == nil || g.Unit.Or("") != "mm" {
		t.Errorf("the exit command didn't run: grid %+v", g)
	}
}

// TestULPSetGroup: setgroup() and clrgroup() change the group when the
// program ends; ingroup() sees the change at once.
func TestULPSetGroup(t *testing.T) {
	e := openBase(t, "pair.brd")
	ulp := filepath.Join(t.TempDir(), "grp.ulp")
	os.WriteFile(ulp, []byte(`int n = 0;
board(B) {
  B.elements(E) setgroup(E);
  B.elements(E) { clrgroup(E); break; }
  B.elements(E) if (ingroup(E)) n++;
}
if (n == 0) exit(3);
`), 0o644)
	if err := e.Exec("RUN '" + filepath.ToSlash(ulp) + "';"); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, g := range e.Group {
		if _, ok := g.Obj.(*eagle.Element); ok {
			n++
		}
	}
	if want := len(e.File.Drawing.Board.Elements.Elements) - 1; n != want {
		t.Errorf("grouped elements %d, want %d", n, want)
	}
}

// TestULPErrors: Beagle's export-errors.ulp (tools/drccheck) prints after
// DRC what it printed in Eagle (testdata/drc/eagle): the same errors with
// their type, state, code, description, layer and signature (but its
// hash), at the same places (airwires: as many).
func TestULPErrors(t *testing.T) {
	for _, c := range []struct{ name, check string }{{"{base}.brd", "DRC;"}, {"adder.sch", "ERC;"}} {
		t.Run(testfix.Name(c.name), func(t *testing.T) { ulpErrorsCase(t, c.name, c.check) })
	}
}

func ulpErrorsCase(t *testing.T, name, check string) {
	want, err := os.ReadFile(testfix.Path("../../testdata/drc/eagle/" + name + ".txt"))
	if err != nil {
		t.Skip("no Eagle results")
	}
	e := openBase(t, name)
	if err := e.Exec(check); err != nil {
		t.Fatal(err)
	}
	probe, _ := filepath.Abs("../../tools/drccheck/export-errors.ulp")
	out := filepath.Join(t.TempDir(), "errors.txt")
	if err := e.Exec("RUN '" + filepath.ToSlash(probe) + "' '" + filepath.ToSlash(out) + "';"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	key := func(b []byte) map[string]int {
		m := map[string]int{}
		for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
			f := strings.Split(l, "\t")
			if len(f) < 9 || f[0] != "E" {
				if len(f) == 2 && f[0] == "checked" {
					m[l]++
				}
				continue
			}
			if f[4] == "Airwire" {
				// Beagle's ratsnest picks other connections than Eagle's:
				// the airwires are compared by count.
				m["Airwire"]++
				continue
			}
			x, _ := strconv.Atoi(f[6])
			y, _ := strconv.Atoi(f[7])
			// Places within 0.1 mm (32000 units).
			// Signatures end in a hash of Eagle's own (unknown): code and
			// layer are compared.
			sig := f[8]
			if i := strings.LastIndex(sig, ","); i > 0 {
				sig = sig[:i]
			}
			m[fmt.Sprintf("%s %s %s %s %s %s %d %d", f[1], f[2], f[3], f[4], f[5], sig, x/32000, y/32000)]++
		}
		return m
	}
	w, g := key(want), key(got)
	bad := 0
	for k, n := range w {
		if g[k] != n {
			bad++
			if bad < 6 {
				t.Errorf("Eagle %d, Beagle %d: %s", n, g[k], k)
			}
		}
	}
	for k, n := range g {
		if w[k] == 0 {
			bad++
			if bad < 10 {
				t.Errorf("Beagle only (%d): %s", n, k)
			}
		}
	}
}
