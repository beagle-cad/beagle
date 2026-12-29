package editor

import (
	"beagle/internal/testfix"
	"fmt"
	"path/filepath"
	"regexp"
	"testing"

	"beagle/internal/eagle"
)

var number = regexp.MustCompile(`-?\d+\.\d+(e[-+]?\d+)?|\d+e[-+]?\d+`)

// checkNumbers fails on a Properties value with float noise (more than six
// decimals, as 0.006000000000000001) or an exponent.
func checkNumbers(t *testing.T, where string, e *Editor) int {
	t.Helper()
	n := 0
	e.eachObject(func(r Ref) {
		for _, p := range e.Properties(r) {
			for _, m := range number.FindAllString(p.Value, -1) {
				dec := 0
				if i := len(m) - 1; i >= 0 {
					for j := len(m) - 1; j >= 0 && m[j] != '.'; j-- {
						dec++
					}
				}
				if dec > 6 || regexp.MustCompile(`e`).MatchString(m) {
					t.Errorf("%s: %T %s = %q", where, r.Obj, p.Name, p.Value)
				}
			}
			n++
		}
	})
	return n
}

// Every number every object's Properties show is written cleanly, in mm
// and in inches (0.006, not 0.006000000000000001).
func TestPropertyNumbers(t *testing.T) {
	files := []string{
		testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"),
		testfix.Path("../../testdata/parity/base/{base}.sch"),
		testfix.Data("../../testdata/parity/base/beagle-test.lbr"),
	}
	for _, path := range files {
		f, err := eagle.ReadFile(path)
		if err != nil {
			t.Skip(err)
		}
		e, err := New(f, path)
		if err != nil {
			t.Fatal(err)
		}
		e.Settings = NewSettings()
		for _, grid := range []string{"GRID INCH 0.05;", "GRID MM 1;", "GRID MIL 10;"} {
			if err := e.Exec(grid); err != nil {
				t.Fatal(err)
			}
			n := 0
			if lib := f.Drawing.Library; lib != nil {
				// Every package and symbol of the library.
				if lib.Packages != nil {
					for _, p := range lib.Packages.Packages {
						e.Exec("EDIT '" + p.Name + ".pac';")
						n += checkNumbers(t, filepath.Base(path)+" "+p.Name, e)
					}
				}
				if lib.Symbols != nil {
					for _, s := range lib.Symbols.Symbols {
						e.Exec("EDIT '" + s.Name + ".sym';")
						n += checkNumbers(t, filepath.Base(path)+" "+s.Name, e)
					}
				}
			} else {
				n = checkNumbers(t, filepath.Base(path)+" "+grid, e)
			}
			if n < 20 {
				t.Errorf("%s: only %d properties checked", path, n)
			}
		}
	}
}

// Every object INFO can pick has a Properties dialog: a heading and
// fields (a junction's are its Position and net, as Eagle's), each field
// once, and OK without changes changes nothing.
func TestEveryObjectHasProperties(t *testing.T) {
	files := []string{
		testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"),
		testfix.Path("../../testdata/parity/base/{base}.sch"),
		testfix.Data("../../testdata/parity/base/beagle-test.lbr"),
	}
	for _, path := range files {
		f, err := eagle.ReadFile(path)
		if err != nil {
			t.Skip(err)
		}
		e, err := New(f, path)
		if err != nil {
			t.Fatal(err)
		}
		e.Settings = NewSettings()
		check := func(where string) {
			seen := map[string]bool{}
			e.eachObject(func(r Ref) {
				k := fmt.Sprintf("%T", r.Obj)
				if seen[k] {
					return
				}
				seen[k] = true
				ps := e.Properties(r)
				if e.PropertiesTitle(r) == "" || len(ps) == 0 {
					t.Errorf("%s: %s has no Properties (title %q)", where, k, e.PropertiesTitle(r))
				}
				// Each field has its own ID, and OK on an unchanged dialog
				// changes nothing.
				values := map[string]string{}
				for _, p := range ps {
					if p.Widget == "section" {
						continue
					}
					if _, dup := values[p.ID()]; dup {
						t.Errorf("%s: %s has two fields %q", where, k, p.ID())
					}
					values[p.ID()] = p.Value
				}
				before := drawingBytes(e)
				if err := e.SetProperties(r, values); err != nil {
					t.Errorf("%s: %s: OK unchanged: %v", where, k, err)
				}
				if drawingBytes(e) != before {
					t.Errorf("%s: %s: OK unchanged changed the drawing", where, k)
				}
			})
		}
		if lib := f.Drawing.Library; lib != nil {
			for _, p := range lib.Packages.Packages {
				e.Exec("EDIT '" + p.Name + ".pac';")
				check(filepath.Base(path) + " " + p.Name)
			}
			for _, s := range lib.Symbols.Symbols {
				e.Exec("EDIT '" + s.Name + ".sym';")
				check(filepath.Base(path) + " " + s.Name)
			}
		} else {
			check(filepath.Base(path))
		}
	}
}
