package rules

import (
	"math"
	"testing"
)

func TestAnnularRingExamplesFromManual(t *testing.T) {
	r := New()
	mil := 0.0254
	// 40 mil hole: 25% = 10 mil ring, within [10, 20] -> 60 mil pad.
	if d := r.PadDiameter(40*mil, 0, Top); math.Abs(d-60*mil) > 1e-9 {
		t.Errorf("40mil pad: got %g mil", d/mil)
	}
	// 24 mil via: 25% = 6 mil, raised to the 8 mil via minimum -> 40 mil.
	if d := r.ViaDiameter(24*mil, 0, false); math.Abs(d-40*mil) > 1e-9 {
		t.Errorf("24mil via: got %g mil", d/mil)
	}
	// A larger library diameter wins on outer layers but not inner ones.
	if d := r.PadDiameter(40*mil, 80*mil, Top); math.Abs(d-80*mil) > 1e-9 {
		t.Errorf("lib diameter top: got %g mil", d/mil)
	}
	if d := r.PadDiameter(40*mil, 80*mil, Inner); math.Abs(d-60*mil) > 1e-9 {
		t.Errorf("lib diameter inner: got %g mil", d/mil)
	}
}

func TestValueUnits(t *testing.T) {
	cases := map[Value]float64{"8mil": 0.2032, "0.2mm": 0.2, "1.5": 1.5, "25mic": 0.025}
	for v, want := range cases {
		if got := v.MM(); math.Abs(got-want) > 1e-12 {
			t.Errorf("%s: got %g", v, got)
		}
	}
}
