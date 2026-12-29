package font

import (
	"math"
	"testing"
)

func TestAllASCIIPresent(t *testing.T) {
	if got := len(hersheyGlyphs); got != 96 {
		t.Fatalf("got %d glyphs, want 96 (ASCII 32..126 plus degree)", got)
	}
}

func bounds(l Layout) (minX, minY, maxX, maxY float64) {
	minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	add := func(ps []Polyline, pad float64) {
		for _, s := range ps {
			for _, p := range s {
				minX, maxX = math.Min(minX, p.X-pad), math.Max(maxX, p.X+pad)
				minY, maxY = math.Min(minY, p.Y-pad), math.Max(maxY, p.Y+pad)
			}
		}
	}
	add(l.Strokes, l.StrokeWidth/2)
	add(l.Fills, 0)
	return
}

func TestVectorFillsSizeAndStartsAtAnchor(t *testing.T) {
	l := LayoutText("HHH", Vector, 2.0, 10, 50)
	minX, minY, maxX, maxY := bounds(l)
	if math.Abs(minY) > 1e-9 || math.Abs(maxY-2.0) > 1e-9 {
		t.Errorf("vertical extent %g..%g, want 0..2", minY, maxY)
	}
	if math.Abs(minX) > 1e-9 {
		t.Errorf("text should start at the anchor, starts at %g", minX)
	}
	if math.Abs(maxX-l.Width) > 1e-9 {
		t.Errorf("box width %g, visible right edge %g", l.Width, maxX)
	}
}

func TestProportionalCapHeight(t *testing.T) {
	l := LayoutText("H", Proportional, 5, 8, 50)
	_, minY, _, maxY := bounds(l)
	if math.Abs(minY) > 0.01 || math.Abs(maxY-5*CapRatio) > 0.01 {
		t.Errorf("H spans %g..%g, want 0..%g", minY, maxY, 5*CapRatio)
	}
	// "HHHHH" at size 5 is about 24.3 mm wide in Eagle (visible extent).
	l = LayoutText("HHHHH", Proportional, 5, 8, 50)
	minX, _, maxX, _ := bounds(l)
	if w := maxX - minX; math.Abs(w-24.3) > 0.4 {
		t.Errorf("HHHHH visible width %g, Eagle draws 24.3", w)
	}
}

func TestMultiLine(t *testing.T) {
	l := LayoutText("AB\nC", Vector, 1, 8, 50)
	if l.Lines != 2 || len(l.LineWidths) != 2 {
		t.Fatalf("lines = %d", l.Lines)
	}
	if l.LinePitch != 1.5 {
		t.Errorf("pitch = %g", l.LinePitch)
	}
	if l.Width != l.LineWidths[0] || l.LineWidths[0] <= l.LineWidths[1] {
		t.Errorf("widths %v, width %g", l.LineWidths, l.Width)
	}
}

func TestUnknownRuneFallsBack(t *testing.T) {
	if Advance("é", Vector, 1, 0) != Advance("?", Vector, 1, 0) {
		t.Error("non-ASCII rune should fall back to the question mark")
	}
}
