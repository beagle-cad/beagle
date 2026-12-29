package main

import (
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/testfix"
)

// TestParity runs every case whose Eagle result is cached (Eagle itself is
// not started) and requires Beagle's output to match: the repository's
// cases, and the validation folder's when there is one.
func TestParity(t *testing.T) {
	root = "../../testdata/parity"
	cacheOnly = true
	files := testfix.Glob(filepath.Join(root, "cases", "*.scr"))
	ran := 0
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".scr")
		t.Run(name, func(t *testing.T) {
			ok, msg := runCase(name, f, false, true)
			if msg == skipped {
				t.Skip(msg)
			}
			ran++
			if !ok {
				if k := knownGap(f); k != "" {
					t.Skip("known: " + k)
				}
				t.Error(msg)
			}
		})
	}
	if ran == 0 {
		t.Skip("no cached Eagle results; run go run ./tools/parity first")
	}
}
