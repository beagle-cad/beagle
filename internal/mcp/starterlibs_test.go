package mcp

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"beagle/internal/editor"
)

// TestStarterLibraries places every device of Beagle's starter libraries
// (internal/starter) in a schematic and makes the board.
func TestStarterLibraries(t *testing.T) {
	libs, err := filepath.Abs(filepath.Join("..", "starter", "files", "libraries"))
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(libs, "*.lbr"))
	if len(files) == 0 {
		t.Fatal("no starter libraries")
	}
	dir := t.TempDir()
	set := editor.NewSettings()
	set.LibraryPath = []string{dir, libs}
	c := serveWith(t, dir, set)
	sch := c.path("all.sch")
	c.must("open", map[string]any{"path": sch, "create": true})

	set1 := regexp.MustCompile(`<deviceset name="([^"]*)"`)
	dev := regexp.MustCompile(`<device name="([^"]*)"( package="[^"]*")?`)
	tech := regexp.MustCompile(`<technology name="([^"]*)"`)
	n, packaged := 0, 0
	for _, f := range files {
		lib := strings.TrimSuffix(filepath.Base(f), ".lbr")
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, ds := range strings.Split(string(b), "<deviceset ")[1:] {
			name := set1.FindStringSubmatch("<deviceset " + ds)[1]
			for _, d := range strings.Split(ds, "<device ")[1:] {
				m := dev.FindStringSubmatch("<device " + d)
				full := name
				if strings.Contains(full, "?") {
					full = strings.Replace(full, "?", m[1], 1)
				} else {
					full += m[1]
				}
				if tm := tech.FindStringSubmatch(d); tm != nil {
					full = strings.Replace(full, "*", tm[1], 1)
				}
				x, y := float64(n%20)*60, float64(n/20)*80
				if _, isErr := c.call("add_part", map[string]any{"path": sch, "device": full + "@" + lib, "x": x, "y": y}); isErr {
					t.Errorf("%s@%s could not be added", full, lib)
					continue
				}
				n++
				if m[2] != "" {
					packaged++
				}
			}
		}
	}
	if n < 250 {
		t.Errorf("%d devices placed, want the whole set", n)
	}
	c.must("save", map[string]any{"path": sch})
	c.must("create_board", map[string]any{"path": sch})
	brd := c.must("describe", map[string]any{"path": c.path("all.brd"), "what": "parts", "limit": 1})
	if total, _ := brd["total"].(float64); int(total) != packaged {
		t.Errorf("board has %v elements, want %d: %v", brd["total"], packaged, brd)
	}
}
