package scene

import (
	"math"
	"testing"

	"beagle/internal/geom"
)

// TestTextFrame checks TextFrame against Eagle's boxes, measured by where
// Properties opens beside each text, within a pixel at 38.5 pixels per mm.
func TestTextFrame(t *testing.T) {
	cases := []struct {
		text        string
		size        float64
		ratio       int
		rot         float64
		x0, x1      float64 // the box's left and right, from the origin
		y0, y1      float64 // its bottom and top
		description string
	}{
		{"HH", 0.635, 8, 0, -0.513, 1.396, -0.513, 0.851, "the 0.508 least margin"},
		{"HH", 1.0, 8, 0, -0.513, 2.175, -0.513, 1.344, ""},
		{"HH", 1.27, 8, 0, -0.508, 2.766, -0.508, 1.688, ""},
		{"HHHH", 1.27, 8, 0, -0.506, 5.104, -0.506, 1.688, "two more cells"},
		{"HH", 1.778, 8, 0, -0.591, 3.864, -0.591, 2.383, ""},
		{"HH", 2.54, 8, 0, -0.851, 5.526, -0.851, 3.396, ""},
		{"HH", 3.81, 8, 0, -1.266, 8.279, -1.266, 5.084, ""},
		{"HH", 5.08, 8, 0, -1.708, 11.058, -1.708, 6.773, ""},
		{"HH", 2.54, 0, 0, -0.851, 5.526, -0.851, 3.396, "no stroke"},
		{"HH", 2.54, 20, 0, -0.851, 5.526, -0.851, 3.604, "the stroke raises the top"},
		{"HH", 2.54, 31, 0, -0.851, 5.526, -0.851, 4.175, ""},
		{"HH", 1.27, 20, 0, -0.513, 2.773, -0.513, 1.838, ""},
		{"iii", 2.54, 8, 0, -0.851, 5.526, -0.851, 3.396, "narrow cells"},
		{"WWW", 2.54, 8, 0, -0.851, 7.864, -0.851, 3.396, ""},
		{"!!", 2.54, 8, 0, -0.851, 2.409, -0.851, 3.396, "two sixths"},
		{"..", 2.54, 8, 0, -0.851, 3.188, -0.851, 3.396, "three sixths"},
		{"''", 2.54, 8, 0, -0.851, 3.188, -0.851, 3.396, "the quote: three sixths (textbox-visible-more)"},
		{"ÄÄ", 2.54, 8, 0, -0.851, 5.526, -0.851, 3.396, "past ASCII: six sixths"},
		{"kk", 2.54, 8, 0, -0.851, 4.747, -0.851, 3.396, "five sixths"},
		{"%%", 2.54, 8, 0, -0.851, 6.305, -0.851, 3.396, "seven sixths"},
		{"H H", 2.54, 8, 0, -0.851, 7.864, -0.851, 3.396, "the space"},
		// R90: the box turns with the text.
		{"HH", 1.27, 8, 90, -1.688, 0.506, -0.506, 2.766, "turned"},
		// R180 and R270 are turned for reading, the box is not.
		{"HH", 1.27, 8, 180, -2.766, 0.506, -1.688, 0.506, "not turned for reading"},
	}
	const tol = 0.03
	for _, c := range cases {
		f := TextFrame(TextSpec{Value: c.text, Font: "vector", Size: c.size, Ratio: c.ratio,
			Place: geom.Rotate(c.rot)})
		b := geom.EmptyRect()
		for _, p := range f {
			b = b.Union(geom.Rect{Min: p, Max: p})
		}
		got := [4]float64{b.Min.X, b.Max.X, b.Min.Y, b.Max.Y}
		want := [4]float64{c.x0, c.x1, c.y0, c.y1}
		for i := range got {
			if math.Abs(got[i]-want[i]) > tol {
				t.Errorf("%s %g R%g (%s): box %.3f, Eagle's %.3f", c.text, c.size, c.rot, c.description, got, want)
				break
			}
		}
	}
}
