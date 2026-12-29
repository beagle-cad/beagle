package gerber

import (
	"image"
	"image/draw"
	"math"
	"os"
	"testing"

	"golang.org/x/image/vector"

	"beagle/internal/geom"
	"beagle/internal/testfix"
)

// Render draws each polarity run over its own bounds; renderFull draws each
// over the whole image, as the reference: the same coverage but for one
// level in a pixel here and there (float rounding of the shifted
// coordinates).
func TestRenderBounded(t *testing.T) {
	files := append(testfix.Glob("../../testdata/golden/camjobs/*/eagle/*.G[TB]L"),
		testfix.Glob("../../testdata/golden/camjobs/*/eagle/*.G[TB][OS]")...)
	if len(files) == 0 {
		t.Skip("no golden CAM jobs")
	}
	if len(files) > 24 {
		files = files[:24]
	}
	for _, p := range files {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		im, err := ParseGerber(f)
		f.Close()
		if err != nil {
			continue
		}
		area := im.Bounds().Inflate(1)
		if area.Empty() {
			continue
		}
		a, b := Render(im, area, 300), renderFull(im, area, 300)
		diff, most := 0, 0
		for i := range a.Pix {
			if d := int(a.Pix[i]) - int(b.Pix[i]); d != 0 {
				diff++
				most = max(most, d, -d)
			}
		}
		if most > 1 || diff > len(a.Pix)/1000 { // float rounding of the shifted coordinates: one level
			t.Errorf("%s: %d pixels differ (by up to %d) of %d", p, diff, most, len(a.Pix))
		}
	}
}

func renderFull(im *Image, area geom.Rect, dpi float64) *image.Alpha {
	s := dpi / 25.4
	w, h := int(math.Ceil(area.W()*s)), int(math.Ceil(area.H()*s))
	out := image.NewAlpha(image.Rect(0, 0, w, h))
	toPx := func(p geom.Pt) (float32, float32) {
		return float32((p.X - area.Min.X) * s), float32((area.Max.Y - p.Y) * s)
	}
	flush := func(objs []Object, clear bool) {
		z := vector.NewRasterizer(w, h)
		z.DrawOp = draw.Src
		any := false
		for _, o := range objs {
			if !o.Shape.Bounds().Overlaps(area) {
				continue
			}
			for _, c := range o.Shape {
				if len(c) < 3 {
					continue
				}
				// All contours wind the same way so that they unite.
				if c.Area() < 0 {
					c = reversed(c)
				}
				x, y := toPx(c[0])
				z.MoveTo(x, y)
				for _, p := range c[1:] {
					x, y := toPx(p)
					z.LineTo(x, y)
				}
				z.ClosePath()
				any = true
			}
		}
		if !any {
			return
		}
		m := image.NewAlpha(out.Bounds())
		z.Draw(m, m.Bounds(), image.Opaque, image.Point{})
		for i, a := range m.Pix {
			if clear {
				out.Pix[i] = uint8(int(out.Pix[i]) * (255 - int(a)) / 255)
			} else if a > out.Pix[i] {
				out.Pix[i] = a
			}
		}
	}
	start := 0
	for i := 1; i <= len(im.Objects); i++ {
		if i == len(im.Objects) || im.Objects[i].Clear != im.Objects[start].Clear {
			flush(im.Objects[start:i], im.Objects[start].Clear)
			start = i
		}
	}
	return out
}
