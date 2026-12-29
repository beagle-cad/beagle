package autoroute

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"

	"beagle/internal/geom"
)

// svg writes a PNG of a topological layer round the box (debugging,
// BEAGLE_TOPOSVG=file.png): the triangles' edges (solid ones dark), the
// triangles tracks may not use grey, the fixed copper's zones for the
// track's class outlined green, the tracks blue, the polyline hi red and
// the points mark magenta.
func (tp *topo) svg(L *topoLayer, path string, hi []geom.Pt, mark []geom.Pt) {
	bb := geom.EmptyRect()
	for _, p := range hi {
		bb = bb.Extend(p)
	}
	for _, p := range mark {
		bb = bb.Extend(p)
	}
	bb = bb.Inflate(2)
	s := math.Min(80, 2000/math.Max(bb.Max.X-bb.Min.X, bb.Max.Y-bb.Min.Y)) // px per mm
	w, h := int((bb.Max.X-bb.Min.X)*s), int((bb.Max.Y-bb.Min.Y)*s)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	tx := func(p geom.Pt) (float64, float64) { return (p.X - bb.Min.X) * s, (bb.Max.Y - p.Y) * s }
	dot := func(x, y float64, rad float64, c color.RGBA) {
		for dx := -rad; dx <= rad; dx++ {
			for dy := -rad; dy <= rad; dy++ {
				if dx*dx+dy*dy <= rad*rad+0.5 {
					xi, yi := int(x+dx), int(y+dy)
					if xi >= 0 && yi >= 0 && xi < w && yi < h {
						img.Set(xi, yi, c)
					}
				}
			}
		}
	}
	line := func(a, b geom.Pt, width float64, c color.RGBA) {
		x1, y1 := tx(a)
		x2, y2 := tx(b)
		n := int(math.Hypot(x2-x1, y2-y1)) + 1
		for k := 0; k <= n; k++ {
			t := float64(k) / float64(n)
			dot(x1+(x2-x1)*t, y1+(y2-y1)*t, width, c)
		}
	}
	for ti, ok := range L.pass {
		t := L.d.tris[ti]
		if ok || t.dead || t.v[0] >= L.d.super || t.v[1] >= L.d.super || t.v[2] >= L.d.super {
			continue
		}
		// Grey hatching inside.
		a, b, c := L.d.pts[t.v[0]], L.d.pts[t.v[1]], L.d.pts[t.v[2]]
		for u := 0.0; u <= 1; u += 0.05 {
			for v := 0.0; u+v <= 1; v += 0.05 {
				p := geom.Pt{X: a.X + (b.X-a.X)*u + (c.X-a.X)*v, Y: a.Y + (b.Y-a.Y)*u + (c.Y-a.Y)*v}
				x, y := tx(p)
				dot(x, y, 0, color.RGBA{190, 190, 190, 255})
			}
		}
	}
	for _, ed := range L.edges {
		if ed.u >= L.d.super || ed.v >= L.d.super {
			continue
		}
		c := color.RGBA{215, 215, 215, 255}
		if ed.solid {
			c = color.RGBA{90, 90, 90, 255}
		}
		line(L.d.pts[ed.u], L.d.pts[ed.v], 0, c)
	}
	if len(hi) > 0 {
		cls := tp.r.signals[0].class
		for _, tr := range L.tracks {
			if tr.alive {
				cls = tr.cls
			}
		}
		if L.li < len(cls.exact) {
			for _, e := range cls.exact[L.li].shapes {
				if !e.bounds.Overlaps(bb) {
					continue
				}
				if e.isCap {
					for k := 0; k < 64; k++ {
						a1, a2 := 2*math.Pi*float64(k)/64, 2*math.Pi*float64(k+1)/64
						for _, c := range [2]geom.Pt{e.capA, e.capB} {
							line(geom.Pt{X: c.X + e.capR*math.Cos(a1), Y: c.Y + e.capR*math.Sin(a1)},
								geom.Pt{X: c.X + e.capR*math.Cos(a2), Y: c.Y + e.capR*math.Sin(a2)}, 0, color.RGBA{0, 160, 0, 255})
						}
					}
					continue
				}
				for _, ct := range e.shape {
					for i := range ct {
						line(ct[i], ct[(i+1)%len(ct)], 0, color.RGBA{0, 160, 0, 255})
					}
				}
			}
		}
	}
	for _, tr := range L.tracks {
		if !tr.alive {
			continue
		}
		for i := 1; i < len(tr.pts); i++ {
			line(tr.pts[i-1], tr.pts[i], 1, color.RGBA{60, 60, 255, 255})
		}
	}
	for i := 1; i < len(hi); i++ {
		line(hi[i-1], hi[i], 1, color.RGBA{230, 0, 0, 255})
	}
	for _, p := range mark {
		x, y := tx(p)
		dot(x, y, 4, color.RGBA{230, 0, 230, 255})
	}
	f, err := os.Create(path)
	if err != nil {
		return
	}
	png.Encode(f, img)
	f.Close()
}

// topoMargin is what the topological TopRouter keeps beyond the
// clearances (mm), for the points between its samples.
var topoMargin = envFloat("BEAGLE_TOPOMARGIN", 7e-3)

func envFloat(name string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil {
		return v
	}
	return def
}
