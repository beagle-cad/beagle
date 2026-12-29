package hier

import (
	"fmt"
	"testing"

	"beagle/internal/eagle"
)

// TestBusPortMembers checks how a bus port's members find their nets in
// the bus outside (Eagle's boards made from such schematics: tools/parity
// module2-bus-map*, module2-bus-alias).
func TestBusPortMembers(t *testing.T) {
	for _, c := range []struct{ port, bus, want string }{
		{"D[0..1]", "X[0..1]", "[[D0 X0] [D1 X1]]"},
		{"D[0..1]", "V,W[0..1]", "[[D0 V,W0] [D1 V,W1]]"},
		{"D[0..1]", "DATA:E[0..1]", "[[D0 DATA:E0] [D1 DATA:E1]]"},
		{"D[0..1]", "Y[3..4]", "[]"},
		{"D[0..1]", "Z[0..7]", "[]"},
		{"D[0..1]", "P,Q", "[]"},
		{"D[0..1]", "A[0..1],B[0..1]", "[]"},
		{"D", "X[0..1]", "[]"},
	} {
		if got := fmt.Sprint(BusPortMembers(c.port, c.bus)); got != c.want {
			t.Errorf("BusPortMembers(%s, %s) = %s, want %s", c.port, c.bus, got, c.want)
		}
	}
	for _, c := range []struct {
		name string
		ok   bool
	}{{"A", true}, {"D[0..7]", true}, {"D[3..3]", true}, {"A,B", false}, {"D[1..0]", false}, {"D[0..1],E", false}, {"D[0..1]E", false}} {
		if ValidPortName(c.name) != c.ok {
			t.Errorf("ValidPortName(%s) = %v", c.name, !c.ok)
		}
	}
}

// TestFlattenBusPort flattens Eagle's schematic of module2-bus-map3: SUB's
// bus port D[0..1] on A[0..1],B[0..1] (two ranges: unconnected) and on
// F[0..1] (whose F0 has class 2 outside).
func TestFlattenBusPort(t *testing.T) {
	f, err := eagle.ReadFile("../../testdata/parity/eagle/module2-bus-map3/empty.sch")
	if err != nil {
		t.Skip("Eagle result not present")
	}
	fl := Flatten(f)
	got := map[string]string{}
	for _, in := range fl.Insts {
		if in.Module == nil {
			continue
		}
		for _, n := range []string{"D0", "D1"} {
			got[in.Path+n] = fmt.Sprintf("%s/%d", in.NetName(n), in.NetClass(n, 0))
		}
	}
	want := map[string]string{"SUB1:D0": "SUB1:D0/0", "SUB1:D1": "SUB1:D1/0", "SUB2:D0": "F0/2", "SUB2:D1": "F1/0"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("bus port nets:\n got  %v\n want %v", got, want)
	}
	// No portrefs remain in the flat schematic.
	for _, sh := range fl.File.Drawing.Schematic.Sheets.Sheets {
		if sh.Busses == nil {
			continue
		}
		for _, b := range sh.Busses.Buses {
			for _, seg := range b.Segments {
				for _, it := range seg.Items {
					if _, ok := it.(*eagle.Portref); ok {
						t.Errorf("portref left in bus %s", b.Name)
					}
				}
			}
		}
	}
}
