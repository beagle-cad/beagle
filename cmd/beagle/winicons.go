package main

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"
)

// Beagle's own window icons, drawn at run time (no image files): a rounded
// square in each window kind's colour with a white glyph. Eagle's windows
// and dialogs show an icon of their editor's kind; these are Beagle's,
// made for it.

// windowIconColors are the kinds' colours.
var windowIconColors = map[string]color.RGBA{
	"cp":    {58, 66, 78, 255},   // the Control Panel
	"sch":   {31, 138, 112, 255}, // schematic
	"brd":   {43, 92, 158, 255},  // board
	"lbr":   {123, 79, 160, 255}, // library
	"cam":   {154, 106, 47, 255}, // CAM processor
	"txt":   {85, 85, 85, 255},   // text editor
	"help":  {85, 85, 85, 255},
	"other": {58, 66, 78, 255},
}

// windowIcon draws a kind's icon, size pixels square.
func windowIcon(kind string, size int) *image.RGBA {
	bg, ok := windowIconColors[kind]
	if !ok {
		bg = windowIconColors["other"]
	}
	s := float32(size)
	r := vector.NewRasterizer(size, size)
	// The rounded square.
	m, rad := s*0.04, s*0.2
	roundRect(r, m, m, s-m, s-m, rad)
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	r.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{})
	// The glyph, in a 0..1 square inset from the edges.
	g := vector.NewRasterizer(size, size)
	in := s * 0.2
	u := func(x float32) float32 { return in + x*(s-2*in) }
	w := max(1.2, s*0.085) // stroke width
	line := func(x0, y0, x1, y1 float32) { strokeLine(g, u(x0), u(y0), u(x1), u(y1), w) }
	switch kind {
	case "sch":
		// A resistor's zigzag between two leads.
		pts := [][2]float32{{0, 0.5}, {0.2, 0.5}, {0.3, 0.2}, {0.43, 0.8}, {0.57, 0.2}, {0.7, 0.8}, {0.8, 0.5}, {1, 0.5}}
		for i := 1; i < len(pts); i++ {
			line(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1])
		}
	case "brd":
		// A chip with pins on two sides.
		g.MoveTo(u(0.25), u(0.1))
		g.LineTo(u(0.75), u(0.1))
		g.LineTo(u(0.75), u(0.9))
		g.LineTo(u(0.25), u(0.9))
		g.ClosePath()
		for _, y := range []float32{0.25, 0.5, 0.75} {
			line(0, y, 0.25, y)
			line(0.75, y, 1, y)
		}
	case "lbr":
		// Books on a shelf.
		for i, x := range []float32{0.08, 0.36, 0.64} {
			top := []float32{0.08, 0.2, 0.0}[i]
			g.MoveTo(u(x), u(top))
			g.LineTo(u(x+0.22), u(top))
			g.LineTo(u(x+0.22), u(0.86))
			g.LineTo(u(x), u(0.86))
			g.ClosePath()
		}
		line(0, 0.97, 1, 0.97)
	case "cam":
		// A drill's target: a ring and a cross.
		ring(g, u(0.5), u(0.5), (s-2*in)*0.32, w)
		line(0.5, 0, 0.5, 1)
		line(0, 0.5, 1, 0.5)
	case "txt", "help":
		for _, y := range []float32{0.15, 0.38, 0.62, 0.85} {
			x1 := float32(1)
			if y > 0.8 {
				x1 = 0.6
			}
			line(0, y, x1, y)
		}
	default:
		// Two tracks with a via: Beagle.
		line(0, 0.3, 0.45, 0.3)
		line(0.45, 0.3, 0.75, 0.6)
		line(0.75, 0.6, 1, 0.6)
		line(0, 0.75, 0.6, 0.75)
		ring(g, u(0.75), u(0.6), (s-2*in)*0.13, w)
	}
	g.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{255, 255, 255, 255}), image.Point{})
	return img
}

// roundRect adds a rounded rectangle to a path.
func roundRect(r *vector.Rasterizer, x0, y0, x1, y1, rad float32) {
	const k = 0.5523 // a quarter circle's Bézier handles
	r.MoveTo(x0+rad, y0)
	r.LineTo(x1-rad, y0)
	r.CubeTo(x1-rad+k*rad, y0, x1, y0+rad-k*rad, x1, y0+rad)
	r.LineTo(x1, y1-rad)
	r.CubeTo(x1, y1-rad+k*rad, x1-rad+k*rad, y1, x1-rad, y1)
	r.LineTo(x0+rad, y1)
	r.CubeTo(x0+rad-k*rad, y1, x0, y1-rad+k*rad, x0, y1-rad)
	r.LineTo(x0, y0+rad)
	r.CubeTo(x0, y0+rad-k*rad, x0+rad-k*rad, y0, x0+rad, y0)
	r.ClosePath()
}

// strokeLine adds a line w wide (a thin rectangle) to a path.
func strokeLine(r *vector.Rasterizer, x0, y0, x1, y1, w float32) {
	dx, dy := x1-x0, y1-y0
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l == 0 {
		return
	}
	// Extended by half the width at both ends, so that joined lines meet.
	ex, ey := dx/l*w/2, dy/l*w/2
	nx, ny := -ey, ex
	r.MoveTo(x0-ex+nx, y0-ey+ny)
	r.LineTo(x1+ex+nx, y1+ey+ny)
	r.LineTo(x1+ex-nx, y1+ey-ny)
	r.LineTo(x0-ex-nx, y0-ey-ny)
	r.ClosePath()
}

// ring adds a circle's outline w wide to a path (by the non-zero rule the
// inner circle, drawn the other way round, is a hole).
func ring(r *vector.Rasterizer, cx, cy, rad, w float32) {
	circle := func(rr float32, ccw bool) {
		const n = 32
		for i := 0; i <= n; i++ {
			a := 2 * math.Pi * float64(i) / n
			if ccw {
				a = -a
			}
			x, y := cx+rr*float32(math.Cos(a)), cy+rr*float32(math.Sin(a))
			if i == 0 {
				r.MoveTo(x, y)
			} else {
				r.LineTo(x, y)
			}
		}
		r.ClosePath()
	}
	circle(rad+w/2, false)
	circle(max(0, rad-w/2), true)
}
