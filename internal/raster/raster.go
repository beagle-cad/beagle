// Package raster renders scenes to images on the CPU. It is used for image
// export and for pixel comparisons against Eagle's own exports.
package raster

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/vector"

	"beagle/internal/geom"
	"beagle/internal/scene"
)

// View maps world millimeters to pixels: the image covers Area at DPI dots
// per inch, with y pointing up in the world and down in the image.
type View struct {
	Area geom.Rect
	DPI  float64
}

// Size returns the image size in pixels.
func (v View) Size() (int, int) {
	s := v.DPI / 25.4
	return int(math.Round(v.Area.W() * s)), int(math.Round(v.Area.H() * s))
}

func (v View) toPx(p geom.Pt) (float32, float32) {
	s := v.DPI / 25.4
	return float32((p.X - v.Area.Min.X) * s), float32((v.Area.Max.Y - p.Y) * s)
}

// Mask rasterizes the items selected by keep into an alpha mask.
func Mask(sc *scene.Scene, v View, keep func(*scene.Item) bool) *image.Alpha {
	w, h := v.Size()
	z := vector.NewRasterizer(w, h)
	z.DrawOp = draw.Src
	any := false
	for i := range sc.Items {
		it := &sc.Items[i]
		if !keep(it) {
			continue
		}
		if !it.Shape.Bounds().Overlaps(v.Area) {
			continue
		}
		for _, c := range it.Shape {
			if it.Kind == scene.Hairline && len(c) >= 2 {
				hairline(z, v, c)
				any = true
				continue
			}
			if len(c) < 3 {
				continue
			}
			x, y := v.toPx(c[0])
			z.MoveTo(x, y)
			for _, p := range c[1:] {
				x, y := v.toPx(p)
				z.LineTo(x, y)
			}
			z.ClosePath()
			any = true
		}
	}
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	if any {
		z.Draw(m, m.Bounds(), image.Opaque, image.Point{})
	}
	return m
}

// Composite paints mask onto dst in color c.
func Composite(dst draw.Image, mask *image.Alpha, c color.Color) {
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(c), image.Point{}, mask, image.Point{}, draw.Over)
}

// Threshold converts a coverage mask to pure black and white at 50%.
func Threshold(m *image.Alpha) *image.Gray {
	g := image.NewGray(m.Bounds())
	for i, a := range m.Pix {
		if a >= 128 {
			g.Pix[i] = 255
		}
	}
	return g
}

// hairline strokes a closed contour one pixel wide by adding a thin
// quadrilateral per edge.
func hairline(z *vector.Rasterizer, v View, c geom.Contour) {
	for i := range c {
		ax, ay := v.toPx(c[i])
		bx, by := v.toPx(c[(i+1)%len(c)])
		dx, dy := bx-ax, by-ay
		l := float32(math.Hypot(float64(dx), float64(dy)))
		if l == 0 {
			continue
		}
		// Half-pixel normal offset, extended half a pixel along the edge.
		nx, ny := -dy/l*0.5, dx/l*0.5
		ex, ey := dx/l*0.5, dy/l*0.5
		z.MoveTo(ax-ex+nx, ay-ey+ny)
		z.LineTo(bx+ex+nx, by+ey+ny)
		z.LineTo(bx+ex-nx, by+ey-ny)
		z.LineTo(ax-ex-nx, ay-ey-ny)
		z.ClosePath()
	}
}
