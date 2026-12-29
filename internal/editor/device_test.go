package editor

import (
	"sort"
	"strings"
	"testing"
)

func splitPads(s string) []string { return strings.Fields(s) }

// The device editor: gates added, a package assigned as a variant, pins
// connected to pads (several pads to one pin with ALL), a prefix, and
// technologies (the parity cases' lbr-dev-*, here checked directly).
func TestDeviceEditing(t *testing.T) {
	e := openBase(t, "beagle-test.lbr")
	if err := e.Exec("EDIT NEWDEV.dev; GRID MM; ADD NAND 'A' (0 0); ADD NAND 'B' (0 10); " +
		"PACKAGE DIL14 N; CONNECT A.I0 1 A.I1 2 A.O 3 B.I0 4; CONNECT ALL B.O '5 6'; " +
		"PREFIX 'IC'; TECHNOLOGY LS HC;"); err != nil {
		t.Fatal(err)
	}
	ds := e.libDeviceset()
	if ds == nil {
		t.Fatal("no device set")
	}
	if ds.Prefix != "IC" {
		t.Errorf("prefix %q", ds.Prefix)
	}
	if ds.Gates == nil || len(ds.Gates.Gates) != 2 {
		t.Fatalf("gates %+v", ds.Gates)
	}
	if ds.Devices == nil || len(ds.Devices.Devices) != 1 {
		t.Fatalf("devices %+v", ds.Devices)
	}
	d := ds.Devices.Devices[0]
	if d.Name != "N" || d.Package.V != "DIL14" {
		t.Errorf("device %q package %q", d.Name, d.Package.V)
	}
	got := map[string]string{}
	for _, c := range d.Connects.Connects {
		got[c.Gate+"."+c.Pin] = c.Pad
	}
	want := map[string]string{"A.I0": "1", "A.I1": "2", "A.O": "3", "B.I0": "4", "B.O": "5 6"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s -> %q, want %q (all %v)", k, got[k], v, got)
		}
	}
	var techs []string
	for _, tc := range d.Technologies.Technologies {
		techs = append(techs, tc.Name)
	}
	sort.Strings(techs)
	if len(techs) < 2 || techs[len(techs)-2] != "HC" || techs[len(techs)-1] != "LS" {
		t.Errorf("technologies %v", techs)
	}
	// A pad belongs to one pin at most, however it is connected again.
	e.Exec("CONNECT B.I1 1;")
	e.Cancel()
	owners := map[string]int{}
	for _, c := range ds.Devices.Devices[0].Connects.Connects {
		for _, p := range splitPads(c.Pad) {
			owners[p]++
		}
	}
	for p, n := range owners {
		if n > 1 {
			t.Errorf("pad %s on %d pins", p, n)
		}
	}
	b := openBase(t, "empty.brd")
	if err := b.Exec("PREFIX 'X';"); err == nil {
		t.Error("PREFIX in a board: no error")
	}
}
