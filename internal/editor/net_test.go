package editor

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

// netPins lists each net's pin references ("R1.1") and junction count.
func netPins(e *Editor) (map[string][]string, map[string]int) {
	pins, junctions := map[string][]string{}, map[string]int{}
	for _, n := range e.sheet().Nets.Nets {
		for _, s := range n.Segments {
			for _, it := range s.Items {
				switch o := it.(type) {
				case *eagle.Pinref:
					pins[n.Name] = append(pins[n.Name], o.Part+"."+o.Pin)
				case *eagle.Junction:
					junctions[n.Name]++
				}
			}
		}
		sort.Strings(pins[n.Name])
	}
	return pins, junctions
}

// NET from a pin to a pin joins them in a new net named N$n; a net
// started on a wire of another net joins that net, with a junction where
// it branches.
func TestNetDrawing(t *testing.T) {
	e := openBase(t, "empty.sch")
	lib, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/beagle-test.lbr"))
	// R@beagle-test: pins 1 and 2 at x -5.08 and +5.08 from its origin.
	if err := e.Exec("GRID INCH 0.1; USE '" + filepath.ToSlash(lib) + "'; ADD R@beagle-test 'R1' (1 1); ADD R@beagle-test 'R2' (1 2);"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("NET (1.2 1) (1.4 1) (1.4 2) (1.2 2);"); err != nil {
		t.Fatal(err)
	}
	pins, _ := netPins(e)
	var name string
	for n, p := range pins {
		if strings.Join(p, " ") == "R1.2 R2.2" {
			name = n
		}
	}
	if !strings.HasPrefix(name, "N$") {
		t.Fatalf("nets %v", pins)
	}
	// A branch from the middle of the vertical wire to R1's other pin
	// side: the same net, a junction at the T.
	if err := e.Exec("NET (1.4 1.5) (1.6 1.5);"); err != nil {
		t.Fatal(err)
	}
	pins, junc := netPins(e)
	if len(pins) != 1 || junc[name] != 1 {
		t.Errorf("after the branch: nets %v, junctions %v", pins, junc)
	}
	// A named net.
	if err := e.Exec("NET 'CLK' (0.8 2) (0.6 2);"); err != nil {
		t.Fatal(err)
	}
	pins, _ = netPins(e)
	if strings.Join(pins["CLK"], " ") != "R2.1" {
		t.Errorf("CLK: %v", pins["CLK"])
	}
	// BUS: a bus wire with its name.
	if err := e.Exec("BUS 'D[0..7]' (0 3) (2 3);"); err != nil {
		t.Fatal(err)
	}
	if b := e.sheet().Busses; b == nil || len(b.Buses) != 1 || b.Buses[0].Name != "D[0..7]" {
		t.Errorf("busses %+v", b)
	}
	// UNDO takes the bus back, then the named net.
	e.Exec("UNDO; UNDO;")
	pins, _ = netPins(e)
	if _, ok := pins["CLK"]; ok {
		t.Error("UNDO kept CLK")
	}
}
