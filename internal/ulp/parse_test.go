package ulp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// eagleULPs are the ULPs Eagle 9.6.1 ships, when it is installed beside
// the repository (read only, as test input).
func eagleULPs(t *testing.T) []string {
	var files []string
	root := filepath.Join("..", "..", "eagle-9.6.1", "examples", "ulps")
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.EqualFold(filepath.Ext(p), ".ulp") {
			files = append(files, p)
		}
		return nil
	})
	if len(files) == 0 {
		t.Skip("no Eagle ULPs here")
	}
	return files
}

// TestParseEagleULPs parses every ULP Eagle ships.
func TestParseEagleULPs(t *testing.T) {
	bad := 0
	for _, f := range eagleULPs(t) {
		if _, err := ParseFile(f, Options{IncludePath: []string{filepath.Dir(f)}}); err != nil {
			t.Errorf("%v", err)
			bad++
		}
	}
	if bad > 0 {
		t.Logf("%d failed", bad)
	}
}
