package rules

import (
	"math"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

const mil = 0.0254

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// Eagle's design rules dialog, Shapes tab: psTop/psBottom override round,
// square and octagon pads but keep long and offset ones; psFirst changes
// the first pad only; inner layers are always round.
func TestPadShapeOverrides(t *testing.T) {
	r := New()
	if s := r.PadShape("octagon", false, Top); s != "octagon" {
		t.Errorf("as library: %s", s)
	}
	r.Set("psTop", "0") // square
	r.Set("psFirst", "2")
	for _, c := range []struct {
		lib   string
		first bool
		k     LayerKind
		want  string
	}{
		{"round", false, Top, "square"},
		{"long", false, Top, "long"},
		{"offset", false, Top, "offset"},
		{"round", true, Top, "octagon"},
		{"square", false, Inner, "round"},
		{"octagon", false, Bottom, "octagon"}, // psBottom still as library
	} {
		if s := r.PadShape(c.lib, c.first, c.k); s != c.want {
			t.Errorf("%s first=%v layer %v: %s, want %s", c.lib, c.first, c.k, s, c.want)
		}
	}
	r.Set("psElongationLong", "100")
	r.Set("psElongationOffset", "50")
	if r.Elongation("long") != 1 || r.Elongation("offset") != 0.5 {
		t.Errorf("elongation long %v offset %v", r.Elongation("long"), r.Elongation("offset"))
	}
}

// Masks: the stop frame is a share of the smaller side within its limits
// (Eagle's defaults: 100% between 4 mil and 4 mil, so always 4 mil); vias
// up to the stop limit get no opening.
func TestMasks(t *testing.T) {
	r := New()
	if f := r.StopFrame(1.0); !near(f, 4*mil) {
		t.Errorf("stop frame %v mm, want 4 mil", f)
	}
	r.Set("mvStopFrame", "0.1")
	r.Set("mlMinStopFrame", "0mil")
	r.Set("mlMaxStopFrame", "1mm")
	if f := r.StopFrame(2.0); !near(f, 0.2) {
		t.Errorf("10%% of 2 mm: %v", f)
	}
	if f := r.StopFrame(20.0); !near(f, 1) {
		t.Errorf("capped at 1 mm: %v", f)
	}
	if c := r.CreamFrame(1.0); c < 0 {
		t.Errorf("cream frame %v", c)
	}
	lim := r.Get("mlViaStopLimit").MM()
	if r.ViaHasStop(lim, false) || !r.ViaHasStop(lim+0.01, false) || !r.ViaHasStop(0.1, true) {
		t.Errorf("via stop limit %v mm", lim)
	}
	if r.ThermalIsolate() <= 0 {
		t.Error("thermal isolate")
	}
	if !strings.Contains(r.String(), "params") {
		t.Error(r.String())
	}
}

// SMD roundness: the library's or the rules' (srRoundness), the larger,
// within the limits, never past half the smaller side.
func TestSmdCornerRadius(t *testing.T) {
	r := New()
	if v := r.SmdCornerRadius(0, 1, 2); v != 0 {
		t.Errorf("square: %v", v)
	}
	if v := r.SmdCornerRadius(100, 1, 2); !near(v, 0.5) {
		t.Errorf("round: %v", v)
	}
	r.Set("srRoundness", "0.5")
	if v := r.SmdCornerRadius(0, 1, 2); !near(v, 0.25) {
		t.Errorf("rules' 50%%: %v", v)
	}
	r.Set("srMaxRoundness", "0.1mm")
	if v := r.SmdCornerRadius(100, 1, 2); !near(v, 0.1) {
		t.Errorf("max 0.1 mm: %v", v)
	}
	r.Set("srMaxRoundness", "0")
	r.Set("srMinRoundness", "0.4mm")
	if v := r.SmdCornerRadius(0, 0.6, 2); !near(v, 0.3) {
		t.Errorf("min past half the side: %v", v)
	}
	// Eagle's arduino rules (10%, 2 to 20 mil): whole percents.
	r.Set("srRoundness", "0.1")
	r.Set("srMinRoundness", "2mil")
	r.Set("srMaxRoundness", "20mil")
	for _, c := range []struct {
		lib    int
		dx, dy float64
		pct    int
	}{{0, 0.35, 1.5, 29}, {0, 0.5, 0.65, 20}, {0, 0.55, 1.2, 18}, {30, 0.6, 0.3, 34}, {0, 2, 0.7, 15},
		{0, 1.2, 1.2, 10}, {15, 1.6, 1.4, 15}, {80, 1.1, 0.898, 80}} {
		if p := r.SmdRoundness(c.lib, c.dx, c.dy); p != c.pct {
			t.Errorf("%v: %d%%, Eagle %d%%", c, p, c.pct)
		}
	}
	// Its masks (2 mil frame) and pastes (1 mil): 45% and 17% of 0.35 x 1.5.
	if v := RoundedTo(0.05075+0.0508, 0.4516, 1.6016); !near(v, 0.45*0.4516/2) {
		t.Errorf("mask: %v", v)
	}
	if v := RoundedTo(0.05075-0.0254, 0.2992, 1.4492); !near(v, 0.17*0.2992/2) {
		t.Errorf("paste: %v", v)
	}
}

// Micro vias (drill under both msMicroVia and msDrill) take the micro via
// restring; the user's diameter counts where useDiameter says so.
func TestViaDiameterKinds(t *testing.T) {
	r := New()
	r.Set("msMicroVia", "0.2mm")
	r.Set("rlMinMicroViaOuter", "0.05mm")
	r.Set("rvMicroViaOuter", "0")
	if d := r.ViaDiameter(0.1, 0, false); !near(d, 0.2) {
		t.Errorf("micro via: %v", d)
	}
	r.Set("useDiameter", "0")
	if d := r.ViaDiameter(0.6, 2, false); d >= 2 {
		t.Errorf("user diameter without useDiameter: %v", d)
	}
	r.Set("useDiameter", "13") // Eagle's default: pads top and bottom, vias outer
	if d := r.ViaDiameter(0.6, 2, false); !near(d, 2) {
		t.Errorf("user diameter with useDiameter: %v", d)
	}
	if d := r.ViaDiameter(0.6, 2, true); near(d, 2) {
		t.Errorf("inner layers keep the rules' diameter: %v", d)
	}
}

// Net class clearances: an entry between the two classes wins; else the
// larger of each class's own.
func TestClassClearance(t *testing.T) {
	if ClassClearance(nil, 0, 1) != 0 {
		t.Error("no board")
	}
	cl := func(n int, own float64, other map[int]float64) *eagle.Class {
		c := &eagle.Class{Number: n}
		if own > 0 {
			c.Clearances = append(c.Clearances, &eagle.Clearance{Class: n, Value: eagle.FromMM(own)})
		}
		for k, v := range other {
			c.Clearances = append(c.Clearances, &eagle.Clearance{Class: k, Value: eagle.FromMM(v)})
		}
		return c
	}
	b := &eagle.Board{Classes: &eagle.Classes{Classes: []*eagle.Class{
		cl(0, 0.2, nil), cl(1, 0.5, map[int]float64{0: 0.3}), cl(2, 0.4, nil)}}}
	for _, c := range []struct {
		a, b int
		want float64
	}{{0, 1, 0.3}, {1, 0, 0.3}, {0, 2, 0.4}, {1, 2, 0.5}, {2, 2, 0.4}, {0, 0, 0.2}} {
		if g := ClassClearance(b, c.a, c.b); !near(g, c.want) {
			t.Errorf("classes %d, %d: %v, want %v", c.a, c.b, g, c.want)
		}
	}
}

// A .dru file written and read again gives the same rules; parameters the
// file leaves out are the defaults.
func TestDRURoundTrip(t *testing.T) {
	d := LoadDRU("mine.dru", []byte("description[en] = Mine\\nSecond line\nmdWireWire = 12mil\nrvPadTop = 0.3\n"))
	if d.Name != "mine" {
		t.Errorf("name %q", d.Name)
	}
	r := FromEagle(d)
	if !near(r.Get("mdWireWire").MM(), 12*mil) || r.Get("rvPadTop").Float() != 0.3 {
		t.Errorf("read: %v %v", r.Get("mdWireWire"), r.Get("rvPadTop"))
	}
	if r.Get("mdWirePad") != Defaults["mdWirePad"] {
		t.Errorf("default left out: %v", r.Get("mdWirePad"))
	}
	again := LoadDRU("mine.dru", FormatDRU(d))
	a, b := FromEagle(d), FromEagle(again)
	for _, n := range Order {
		if a.Get(n) != b.Get(n) {
			t.Errorf("%s: %v then %v", n, a.Get(n), b.Get(n))
		}
	}
	if len(again.Descriptions) != 1 || !strings.Contains(again.Descriptions[0].Text, "Second line") {
		t.Errorf("description: %+v", again.Descriptions)
	}
	if _, p := ParseDRU([]byte("bad line\n= x\nmsWidth = 7mil\n")); p["msWidth"] != "7mil" || len(p) != 1 {
		t.Errorf("parse: %v", p)
	}
}
