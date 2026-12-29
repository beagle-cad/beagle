package rules

import (
	"math"
	"testing"
)

// The layer count list's setups and the stack table, as Eagle 9.6.1
// shows them (captured with refharness ui).
func TestStandardSetup(t *testing.T) {
	for n, want := range map[int]string{
		2: "(1*16)", 4: "(1+2*15+16)", 6: "(1+2*3+14*15+16)", 8: "(1+2*3+4*13+14*15+16)",
		10: "(1+2*3+4*5+12*13+14*15+16)", 12: "(1+2*3+4*5+6*11+12*13+14*15+16)",
		14: "(1+2*3+4*5+6*7+10*11+12*13+14*15+16)", 16: "(1+2*3+4*5+6*7+8*9+10*11+12*13+14*15+16)",
	} {
		if got := StandardSetup(n); got != want {
			t.Errorf("StandardSetup(%d) = %s, want %s", n, got, want)
		}
		if LayerCount(want) != n {
			t.Errorf("LayerCount(%s) = %d", want, LayerCount(want))
		}
	}
}

func TestStack(t *testing.T) {
	cu := "0.035mm 0.017mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.017mm 0.035mm"
	iso := "0.18mm 1.12mm 0.2mm 0.15mm 0.2mm 0.15mm 0.2mm 0.15mm 0.2mm 0.15mm 0.2mm 0.15mm 0.2mm 0.15mm 0.18mm"
	rows, vias := Stack("(1*2+15*16)", cu, iso)
	want := []StackRow{{1, "Copper", 0.035, 0}, {0, "Core", 0.18, 0}, {2, "Copper", 0.017, 1}, {0, "Prepreg", 1.12, 1},
		{15, "Copper", 0.017, 14}, {0, "Core", 0.18, 14}, {16, "Copper", 0.035, 15}}
	if len(rows) != len(want) {
		t.Fatalf("rows %v", rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %v, want %v", i, rows[i], want[i])
		}
	}
	if len(vias) != 1 || vias[0] != (ViaPair{"Through", 1, 16}) {
		t.Errorf("vias %v", vias)
	}
	if th := Thickness(rows); math.Abs(th-1.584) > 1e-9 {
		t.Errorf("thickness %g, want 1.584", th)
	}
}
