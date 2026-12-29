package autoroute

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/testfix"
)

// TestCTLRoundTrip reads and writes Eagle's example control files.
func TestCTLRoundTrip(t *testing.T) {
	files := testfix.Glob("../../eagle-9.6.1/examples/projects/examples/*/*.ctl")
	if len(files) == 0 {
		t.Skip("no control files")
	}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		p := ParseCTL(data, nil)
		if got := p.FormatCTL(); string(got) != string(data) {
			os.WriteFile(filepath.Join(os.TempDir(), filepath.Base(f)), got, 0o644)
			t.Errorf("%s: differs (written to temp dir)", filepath.Base(f))
		}
	}
}

func TestWithDefaults(t *testing.T) {
	p := DefaultParams()
	p.Passes = p.Passes[:4] // Default, Follow-me, Busses, Route
	var names []string
	for _, x := range p.WithDefaults().Passes {
		names = append(names, x.Name)
	}
	if got := strings.Join(names, ","); got != "Default,Follow-me,Busses,Route,Optimize1,Optimize2,Optimize3,Optimize4" {
		t.Fatal(got)
	}
}
