package render

import (
	"image/color"
	"math"
	"testing"
)

// Eagle 9.6.1's highlight colors on a board (settings.py's show case).
func TestHighlightOf(t *testing.T) {
	for _, c := range []struct{ in, want color.RGBA }{
		{color.RGBA{201, 13, 12, 255}, color.RGBA{255, 44, 2, 255}},
		{color.RGBA{6, 150, 215, 255}, color.RGBA{20, 145, 255, 255}},
		{color.RGBA{61, 220, 151, 255}, color.RGBA{26, 255, 191, 255}},
		{color.RGBA{200, 200, 50, 255}, color.RGBA{213, 255, 1, 255}},
		{color.RGBA{160, 160, 160, 255}, color.RGBA{236, 236, 236, 255}},
		{color.RGBA{192, 192, 192, 255}, color.RGBA{252, 252, 252, 255}},
	} {
		got := highlightOf(c.in)
		for k, w := range []uint8{c.want.R, c.want.G, c.want.B} {
			if d := math.Abs(float64(got[k])*255 - float64(w)); d > 25 {
				t.Errorf("highlightOf(%v) = %.0f, want %v", c.in, [3]float32{got[0] * 255, got[1] * 255, got[2] * 255}, c.want)
				break
			}
		}
	}
}

func TestHighlightContrast(t *testing.T) {
	// High Contrast at hue -175 turns the top layer's red cyan.
	r, g, b := hsvRGB(rgbHue(color.RGBA{201, 13, 12, 255})-175, 1, 1)
	if r > 0.1 || g < 0.8 || b < 0.9 {
		t.Errorf("red at -175 = %v %v %v, want cyan", r, g, b)
	}
}
