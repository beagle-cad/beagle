package valdir

import (
	"path/filepath"
	"testing"

	"beagle/internal/testfix"
)

func TestFor(t *testing.T) {
	root := testfix.Root()
	dir := filepath.Join(root, "testdata", "drc", "eagle")
	val := t.TempDir()
	check := func(drawing, want string) {
		t.Helper()
		if got := For(drawing, dir); got != want {
			t.Errorf("%s: %s, want %s", drawing, got, want)
		}
	}
	sub := filepath.Join("testdata", "drc", "eagle")
	t.Setenv("BEAGLE_PRIVATE", "")
	check(filepath.Join(root, "testdata", "synth", "a.brd"), dir)
	check(filepath.Join(t.TempDir(), "a.brd"), filepath.Join(root, "out", sub))
	t.Setenv("BEAGLE_PRIVATE", val)
	check(filepath.Join(root, "testdata", "synth", "a.brd"), dir)
	check(filepath.Join(val, "owner", "sample", "a.brd"), filepath.Join(val, "owner", sub))
	check(filepath.Join(val, "autodesk", "testdata", "a.brd"), filepath.Join(val, "autodesk", sub))
	check(filepath.Join(root, "eagle-9.6.1", "examples", "a.brd"), filepath.Join(val, "autodesk", sub))
	check(filepath.Join(t.TempDir(), "a.brd"), filepath.Join(val, "owner", sub))
}
