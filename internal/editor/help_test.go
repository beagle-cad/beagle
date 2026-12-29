package editor

import (
	"strings"
	"testing"
)

// TestHelpCoversCommands checks that every command has a description.
func TestHelpCoversCommands(t *testing.T) {
	for _, n := range CommandNames() {
		if _, ok := unsupported[n]; ok {
			continue
		}
		if helpText[n] == "" {
			t.Errorf("no help text for %s", n)
		}
	}
	if h := Help("rou"); !strings.HasPrefix(h, "ROUTE") && !strings.Contains(h, "ambiguous") {
		t.Errorf("HELP rou: %q", h)
	}
	if h := Help("ripup"); !strings.Contains(h, "RIPUP") {
		t.Errorf("HELP ripup: %q", h)
	}
}
