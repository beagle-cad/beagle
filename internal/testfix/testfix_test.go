package testfix

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// fixture makes a validation folder with one file under owner/ and one
// under autodesk/, mirroring internal/testfix/zz-testfix-probe/ (which
// holds one file of its own while the test runs).
func fixture(t *testing.T) string {
	t.Helper()
	priv := t.TempDir()
	write := func(p string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	in := filepath.Join("internal", "testfix", "zz-testfix-probe")
	write(filepath.Join(priv, "owner", in, "b", "one.brd"))
	write(filepath.Join(priv, "autodesk", in, "c", "one.brd"))
	write(filepath.Join(priv, "owner", in, "pair-x.brd"))
	write(filepath.Join(priv, "testfix.json"))
	os.WriteFile(filepath.Join(priv, "testfix.json"), []byte(`{"names":{"base":"pair-x","lib":"lib-x"}}`), 0o644)
	write(filepath.Join("zz-testfix-probe", "a", "one.brd"))
	t.Cleanup(func() { os.RemoveAll("zz-testfix-probe") })
	namesOnce = sync.Once{}
	t.Cleanup(func() { namesOnce = sync.Once{} })
	return priv
}

func TestDataGlobList(t *testing.T) {
	priv := fixture(t)
	t.Setenv("BEAGLE_PRIVATE", "")
	if got := Data("zz-testfix-probe/b/one.brd"); got != "zz-testfix-probe/b/one.brd" || Have(got) {
		t.Errorf("without a validation folder: %q", got)
	}
	if got := Glob("zz-testfix-probe/*/one.brd"); len(got) != 1 {
		t.Errorf("without a validation folder Glob = %v", got)
	}
	if !Synth() {
		t.Error("not synthetic without a validation folder")
	}

	t.Setenv("BEAGLE_PRIVATE", priv)
	t.Setenv("BEAGLE_TESTDATA", "")
	if Synth() {
		t.Error("synthetic with a validation folder")
	}
	if got := Data("zz-testfix-probe/a/one.brd"); got != "zz-testfix-probe/a/one.brd" {
		t.Errorf("a file of the repository: %q", got)
	}
	for _, c := range []struct{ p, in string }{
		{"zz-testfix-probe/b/one.brd", "owner"},
		{"zz-testfix-probe/c/one.brd", "autodesk"},
		{"zz-testfix-probe/c", "autodesk"},
	} {
		want := filepath.Join(priv, c.in, "internal", "testfix", c.p)
		if got := Data(c.p); got != want {
			t.Errorf("Data(%q) = %q, want %q", c.p, got, want)
		}
	}
	if got := Data("zz-testfix-probe/d/one.brd"); got != "zz-testfix-probe/d/one.brd" {
		t.Errorf("a file that is nowhere: %q", got)
	}
	got := Glob("zz-testfix-probe/*/one.brd")
	if len(got) != 3 || filepath.Base(filepath.Dir(got[0])) != "a" || filepath.Base(filepath.Dir(got[1])) != "b" ||
		filepath.Base(filepath.Dir(got[2])) != "c" {
		t.Errorf("Glob = %v", got)
	}
	got = List("zz-testfix-probe")
	if len(got) != 4 || filepath.Base(got[0]) != "a" || filepath.Base(got[3]) != "pair-x.brd" {
		t.Errorf("List = %v", got)
	}

	// The pair by name.
	if got, want := Path("zz-testfix-probe/{base}.brd"), filepath.Join(priv, "owner", "internal", "testfix",
		"zz-testfix-probe", "pair-x.brd"); got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
	if got := Name("{base}-bare {lib}"); got != "pair-x-bare lib-x" {
		t.Errorf("Name = %q", got)
	}
	t.Setenv("BEAGLE_TESTDATA", "synth")
	if got := Path("../../sample/{base}.brd"); got != "../../testdata/parity/base/synth-base.brd" {
		t.Errorf("synthetic Path = %q", got)
	}
	if got := Path("../../testdata/golden/autoroute/{base}/{base}.b#1"); got != "../../testdata/parity/base/synth-base.b#1" {
		t.Errorf("synthetic Path = %q", got)
	}
	if got := Name("{base} {lib}"); got != "synth-base synth-parts" {
		t.Errorf("synthetic Name = %q", got)
	}
}

func TestPick(t *testing.T) {
	priv := fixture(t)
	t.Setenv("BEAGLE_PRIVATE", "")
	if got := Pick("TestPick/n", 3); got != 3 {
		t.Errorf("synthetic Pick = %d", got)
	}
	t.Setenv("BEAGLE_PRIVATE", priv)
	t.Setenv("BEAGLE_TESTDATA", "")
	Register("TestPick/n", 7)
	defer delete(picks, "TestPick/n")
	if got := Pick("TestPick/n", 3); got != 7 {
		t.Errorf("Pick = %d", got)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic for a key that is not registered")
			}
		}()
		Pick("TestPick/missing", 3)
	}()
}
