package gerber

import (
	"image"
	"image/draw"
	"math"

	"golang.org/x/image/vector"

	"beagle/internal/geom"
)

// Render rasterizes an image over area at dpi into a coverage mask. Every
// contour counts as filled (contours of one object are united); clear
// objects erase what was drawn before them.
func Render(im *Image, area geom.Rect, dpi float64) *image.Alpha {
	s := dpi / 25.4
	w, h := int(math.Ceil(area.W()*s)), int(math.Ceil(area.H()*s))
	out := image.NewAlpha(image.Rect(0, 0, w, h))
	toPx := func(p geom.Pt) (float32, float32) {
		return float32((p.X - area.Min.X) * s), float32((area.Max.Y - p.Y) * s)
	}
	// Each run of objects of one polarity is drawn over its own bounding
	// box only (in whole pixels): a layer with many runs, a pour's clears
	// between darks, would otherwise draw and merge the whole board per run
	// (half of fabcheck's time on a dense board).
	flush := func(objs []Object, clear bool) {
		bx0, by0, bx1, by1 := w, h, 0, 0
		for _, o := range objs {
			b := o.Shape.Bounds()
			if !b.Overlaps(area) {
				continue
			}
			x0, y0 := toPx(geom.Pt{X: b.Min.X, Y: b.Max.Y})
			x1, y1 := toPx(geom.Pt{X: b.Max.X, Y: b.Min.Y})
			bx0, by0 = min(bx0, int(math.Floor(float64(x0)))-1), min(by0, int(math.Floor(float64(y0)))-1)
			bx1, by1 = max(bx1, int(math.Ceil(float64(x1)))+1), max(by1, int(math.Ceil(float64(y1)))+1)
		}
		bx0, by0, bx1, by1 = max(bx0, 0), max(by0, 0), min(bx1, w), min(by1, h)
		if bx0 >= bx1 || by0 >= by1 {
			return
		}
		// The rasterizer's arithmetic depends on its size (fixed point up to
		// floatThreshold pixels on both sides): a box is drawn with the
		// whole image's, so it is at least that wide or high when the image is.
		if bx1-bx0 <= floatThreshold && by1-by0 <= floatThreshold {
			if w > floatThreshold {
				bx1 = min(w, bx0+floatThreshold+1)
				bx0 = bx1 - floatThreshold - 1
			} else if h > floatThreshold {
				by1 = min(h, by0+floatThreshold+1)
				by0 = by1 - floatThreshold - 1
			}
		}
		bw, bh := bx1-bx0, by1-by0
		ox, oy := float32(bx0), float32(by0)
		z := vector.NewRasterizer(bw, bh)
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
				z.MoveTo(x-ox, y-oy)
				for _, p := range c[1:] {
					x, y := toPx(p)
					z.LineTo(x-ox, y-oy)
				}
				z.ClosePath()
				any = true
			}
		}
		if !any {
			return
		}
		m := image.NewAlpha(image.Rect(0, 0, bw, bh))
		z.Draw(m, m.Bounds(), image.Opaque, image.Point{})
		for y := 0; y < bh; y++ {
			row := out.Pix[(by0+y)*out.Stride+bx0:]
			for x, a := range m.Pix[y*m.Stride : y*m.Stride+bw] {
				if clear {
					row[x] = uint8(int(row[x]) * (255 - int(a)) / 255)
				} else if a > row[x] {
					row[x] = a
				}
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

// floatThreshold is golang.org/x/image/vector's floatingPointMathThreshold:
// a rasterizer wider or higher than this uses floating point.
const floatThreshold = 512

func reversed(c geom.Contour) geom.Contour {
	out := make(geom.Contour, len(c))
	for i := range c {
		out[i] = c[len(c)-1-i]
	}
	return out
}
