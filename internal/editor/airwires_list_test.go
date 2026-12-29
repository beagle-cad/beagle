package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// TestListedAirwires opens each board listed in AIR_LIST (one path per
// line), runs RATSNEST (pouring its polygons, as Eagle does) and prints the
// airwires left: 0 means the board is routed completely.
func TestListedAirwires(t *testing.T) {
	list := os.Getenv("AIR_LIST")
	if list == "" {
		t.Skip("AIR_LIST not set")
	}
	data, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range strings.Fields(string(data)) {
		f, err := eagle.ReadFile(path)
		if err != nil {
			fmt.Printf("%s error %v\n", path, err)
			continue
		}
		e, err := New(f, filepath.Base(path))
		if err != nil {
			fmt.Printf("%s error %v\n", path, err)
			continue
		}
		if err := e.Exec("RATSNEST;"); err != nil {
			fmt.Printf("%s ratsnest %v\n", path, err)
		}
		n := 0
		for _, s := range e.File.Drawing.Board.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
					n++
					if os.Getenv("AIR_DETAIL") != "" {
						fmt.Printf("  %s (%v %v)-(%v %v)\n", s.Name, w.X1, w.Y1, w.X2, w.Y2)
					}
				}
			}
		}
		fmt.Printf("%s %d\n", path, n)
	}
}
