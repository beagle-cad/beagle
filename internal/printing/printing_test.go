package printing

import (
	"math"
	"strings"
	"testing"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/layers"
	"beagle/internal/scene"
)

func TestPaperSize(t *testing.T) {
	for _, c := range []struct {
		in   string
		w, h float64
	}{{"a4", 210, 297}, {"Letter", 215.9, 279.4}, {"100x50mm", 100, 50}, {"8.5x11in", 215.9, 279.4}, {"2x3inch", 50.8, 76.2}} {
		w, h, err := PaperSize(c.in)
		if err != nil || math.Abs(w-c.w) > 1e-9 || math.Abs(h-c.h) > 1e-9 {
			t.Errorf("%s: %v x %v (%v)", c.in, w, h, err)
		}
	}
	for _, bad := range []string{"B9", "0x5mm", "axbmm", "10mm"} {
		if _, _, err := PaperSize(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
	j := Job{Opt: Defaults()}
	if w, h, err := j.PaperPoints(); err != nil || math.Abs(w-279.4*pt) > 1e-6 || math.Abs(h-215.9*pt) > 1e-6 {
		t.Errorf("Letter landscape %v x %v", w, h)
	}
}

// A board's page: at factor 1 the synthetic sensor hub (60 x 52 mm) fits
// one Letter page, centred; its corners land the board's size apart.
func TestLayoutBoard(t *testing.T) {
	f, err := eagle.ReadFile("../../testdata/synth/synth-sensor-hub.brd")
	if err != nil {
		t.Skip(err)
	}
	s := Sheet{Scene: scene.Board(f.Eagle, scene.BoardOptions{}), Layers: layers.FromDrawing(f.Drawing), Board: true,
		Area: geom.Rect{Max: geom.Pt{X: 60, Y: 52}}}
	j := Job{Opt: Defaults()}
	l, err := j.Layout(s)
	if err != nil {
		t.Fatal(err)
	}
	if l.Pages != 1 || l.F != 1 {
		t.Fatalf("pages %d factor %v", l.Pages, l.F)
	}
	x0, y0 := l.Map(geom.Pt{})
	x1, y1 := l.Map(geom.Pt{X: 60, Y: 52})
	if math.Abs(x1-x0-60) > 1e-6 || math.Abs(y1-y0-52) > 1e-6 {
		t.Errorf("mapped size %v x %v", x1-x0, y1-y0)
	}
	if math.Abs((x0+x1)/2-l.PW/2) > 0.5 {
		t.Errorf("not centred: %v .. %v on %v", x0, x1, l.PW)
	}
	// Factor 10 with no page limit takes several pages; with a limit of
	// one page the factor shrinks to fit.
	j.Opt.Factor, j.Opt.PageLimit = 10, 0
	if l, _ := j.Layout(s); l.Pages < 4 {
		t.Errorf("factor 10: %d pages", l.Pages)
	}
	j.Opt.PageLimit = 1
	if l, _ := j.Layout(s); l.Pages != 1 || l.F >= 10 {
		t.Errorf("one page: %d pages, factor %v", l.Pages, l.F)
	}
	j.Opt.Border = [4]float64{200, 200, 200, 200}
	if _, err := j.Layout(s); err == nil {
		t.Error("borders past the paper: no error")
	}
	// The PDF has a page.
	j.Opt = Defaults()
	j.Sheets, j.Now, j.Path = []Sheet{s}, time.Now(), "hub.brd"
	if doc, err := j.PDF(); err != nil || doc == nil {
		t.Errorf("PDF: %v", err)
	}
}

// A text file: 10 point lines within the borders, long ones cut or
// wrapped, as many pages as needed.
func TestTextJob(t *testing.T) {
	var lines []string
	for i := 0; i < 120; i++ {
		lines = append(lines, "line")
	}
	lines = append(lines, strings.Repeat("x", 400))
	j := TextJob{Lines: lines, Opt: Defaults(), Path: "a.txt", Now: time.Now()}
	pages, err := j.Pages()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, p := range pages {
		n += len(p)
	}
	if len(pages) < 2 || n != 121 {
		t.Errorf("%d pages, %d lines", len(pages), n)
	}
	j.Wrap = true
	pages, _ = j.Pages()
	n = 0
	for _, p := range pages {
		n += len(p)
	}
	if n <= 121 {
		t.Errorf("wrapped: %d lines", n)
	}
	if doc, err := j.PDF(); err != nil || doc == nil {
		t.Errorf("PDF: %v", err)
	}
	j.Opt.Paper = "nothing"
	if _, err := j.Pages(); err == nil {
		t.Error("bad paper: no error")
	}
}
