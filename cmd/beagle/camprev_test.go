package main

import (
	"image/png"
	"os"
	"slices"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
	"beagle/internal/testfix"
)

// The CAM preview's picture: copper black on white, drill holes white,
// the outline drawn.
func TestCAMPreviewImage(t *testing.T) {
	f, err := eagle.ReadFile(testfix.Path("../../testdata/parity/base/{base}.brd"))
	if err != nil {
		t.Fatal(err)
	}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	const w, h = 315, 274
	img := previewImage(sc, map[int]bool{1: true, 17: true, 18: true, 20: true}, w, h)
	if p := os.Getenv("BEAGLE_PREVIEW_PNG"); p != "" {
		out, _ := os.Create(p)
		png.Encode(out, img)
		out.Close()
	}
	black, white := 0, 0
	for i := 0; i < len(img.Pix); i += 4 {
		switch img.Pix[i] {
		case 0:
			black++
		case 255:
			white++
		}
	}
	// (Little black: the synthetic board has little copper.)
	if black < w*h/400 || white < w*h/10 {
		t.Errorf("black %d, white %d pixels of %d", black, white, w*h)
	}
	// A drill inside a pad stays white at its center.
	bb := sc.Bounds
	s := min((w-20)/(bb.Max.X-bb.Min.X), (h-20)/(bb.Max.Y-bb.Min.Y))
	holes := 0
	for _, d := range sc.Drills {
		x := int(float64(w)/2 + s*(d.At.X-(bb.Min.X+bb.Max.X)/2))
		y := int(float64(h)/2 - s*(d.At.Y-(bb.Min.Y+bb.Max.Y)/2))
		if s*d.Dia > 3 {
			holes++
			if img.Pix[img.PixOffset(x, y)] != 255 {
				t.Errorf("drill at %v not white", d.At)
				break
			}
		}
	}
	if holes == 0 {
		t.Error("no drill big enough to see")
	}
}

// Shapes wound either way are filled, also where they overlap (the
// rasterizer adds windings up: opposite ones cancel out), and a hole
// stays white.
func TestCAMPreviewWinding(t *testing.T) {
	ccw := geom.RectShape(0, 0, 6, 6)
	cw := geom.RectShape(4, 4, 10, 10)
	slices.Reverse(cw)
	ring := geom.Shape{geom.RectShape(12, 0, 20, 8), geom.RectShape(14, 2, 18, 6)}
	slices.Reverse(ring[1])
	sc := &scene.Scene{
		Items: []scene.Item{
			{Layer: 1, Shape: geom.Shape{ccw}},
			{Layer: 1, Shape: geom.Shape{cw}},
			{Layer: 1, Shape: ring},
		},
		Bounds: geom.Rect{Min: geom.Pt{X: 0, Y: 0}, Max: geom.Pt{X: 20, Y: 10}},
	}
	const w, h = 220, 120
	img := previewImage(sc, map[int]bool{1: true}, w, h)
	s := min((w-20)/20.0, (h-20)/10.0)
	pix := func(x, y float64) uint8 {
		px := int(float64(w)/2 + s*(x-10))
		py := int(float64(h)/2 - s*(y-5))
		return img.Pix[img.PixOffset(px, py)]
	}
	for _, c := range []struct {
		x, y float64
		want uint8
	}{{2, 2, 0}, {8, 8, 0}, {5, 5, 0}, {13, 1, 0}, {16, 4, 255}, {2, 9, 255}} {
		if got := pix(c.x, c.y); got != c.want {
			t.Errorf("(%v %v): %d, want %d", c.x, c.y, got, c.want)
		}
	}
}
