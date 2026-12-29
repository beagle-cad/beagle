package main

import (
	"fmt"
	"image"
	"image/draw"
	"math"

	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/go-gl/gl/v3.3-core/gl"
	"golang.org/x/image/vector"

	"beagle/internal/geom"
	"beagle/internal/scene"
)

// camPreview is the CAM Processor's picture of an output, drawn once into
// a texture and shown from it until the board, the output's layers or the
// size change. Filling the board's shapes again on every frame takes 80 ms
// a frame on a large dense board with its polygons poured.
type camPreview struct {
	sc   *scene.Scene // the scene drawn (held: a new one can't take its address)
	key  string       // the layers and size drawn
	tex  uint32
	w, h int
}

// preview shows an output's layers (black on white, drills white) in a
// w by h box at the cursor.
func (t *camTab) preview(o map[string]any, w, h float32) {
	p := imgui.CursorScreenPos()
	p = imgui.Vec2{X: float32(math.Round(float64(p.X))), Y: float32(math.Round(float64(p.Y)))}
	dl := imgui.WindowDrawList()
	q := imgui.Vec2{X: p.X + w, Y: p.Y + h}
	dl.AddRectFilled(p, q, imgui.ColorU32Vec4(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}))
	imgui.Dummy(imgui.Vec2{X: w, Y: h})
	if t.board != nil && t.board.sc != nil {
		want := map[int]bool{}
		for _, n := range layersOf(o) {
			want[n] = true
		}
		if b, _ := o["board_outline"].(bool); b {
			want[20] = true
		}
		if b, _ := o["milling"].(bool); b {
			want[46] = true
		}
		iw, ih := int(math.Round(float64(w))), int(math.Round(float64(h)))
		if tex, ok := t.pv.texture(t.board.sc, want, iw, ih); ok {
			ref := imgui.NewTextureRefTextureID(imgui.TextureID(tex))
			dl.AddImage(*ref, p, imgui.Vec2{X: p.X + float32(iw), Y: p.Y + float32(ih)})
		}
	}
	dl.AddRect(p, q, imgui.ColorU32Vec4(imgui.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}))
}

// texture is the preview's texture, drawn again when what it shows
// changed (the scene is new after every change to the board).
func (pv *camPreview) texture(sc *scene.Scene, want map[int]bool, w, h int) (uint32, bool) {
	if w <= 0 || h <= 0 {
		return 0, false
	}
	var ls []int
	for n := 1; n <= 255; n++ {
		if want[n] {
			ls = append(ls, n)
		}
	}
	key := fmt.Sprintf("%v/%dx%d", ls, w, h)
	if sc == pv.sc && key == pv.key && pv.tex != 0 {
		return pv.tex, true
	}
	img := previewImage(sc, want, w, h)
	if pv.tex == 0 {
		gl.GenTextures(1, &pv.tex)
	}
	gl.BindTexture(gl.TEXTURE_2D, pv.tex)
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 1)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, int32(w), int32(h), 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(img.Pix))
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
	pv.sc, pv.key, pv.w, pv.h = sc, key, w, h
	return pv.tex, true
}

// release frees the texture (the CAM window closed).
func (pv *camPreview) release() {
	if pv.tex != 0 {
		gl.DeleteTextures(1, &pv.tex)
	}
	*pv = camPreview{}
}

// previewImage draws the wanted layers' shapes black on white, the board
// fitted with 10 pixels around it: filled, but the outline and milling
// layers (20, 46) as lines; drills white over copper.
func previewImage(sc *scene.Scene, want map[int]bool, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	bb := sc.Bounds
	if bb.Max.X <= bb.Min.X || bb.Max.Y <= bb.Min.Y {
		return img
	}
	pad := float64(px(10))
	s := min((float64(w)-2*pad)/(bb.Max.X-bb.Min.X), (float64(h)-2*pad)/(bb.Max.Y-bb.Min.Y))
	ox := float64(w)/2 - s*(bb.Min.X+bb.Max.X)/2
	oy := float64(h)/2 + s*(bb.Min.Y+bb.Max.Y)/2
	at := func(q geom.Pt) (float32, float32) { return float32(ox + s*q.X), float32(oy - s*q.Y) }
	z := vector.NewRasterizer(w, h)
	z.DrawOp = draw.Over
	drawn := false
	for _, it := range sc.Items {
		if !want[it.Layer] {
			continue
		}
		// The rasterizer adds up windings: a shape wound the other way
		// would cut a hole where it overlaps another. Each is drawn
		// with its outer contour counterclockwise (its holes the other
		// way round).
		ccw := outerCCW(it.Shape)
		for _, c := range it.Shape {
			if len(c) < 3 {
				continue
			}
			drawn = true
			if it.Layer == 20 || it.Layer == 46 {
				for i := range c {
					previewLine(z, at, c[i], c[(i+1)%len(c)])
				}
				continue
			}
			n := len(c)
			pt := func(i int) geom.Pt {
				if ccw {
					return c[i]
				}
				return c[n-1-i]
			}
			x, y := at(pt(0))
			z.MoveTo(x, y)
			for i := 1; i < n; i++ {
				x, y := at(pt(i))
				z.LineTo(x, y)
			}
			z.ClosePath()
		}
	}
	if drawn {
		z.Draw(img, img.Bounds(), image.Black, image.Point{})
	}
	if want[17] || want[18] || want[1] || want[16] {
		z.Reset(w, h)
		drawn = false
		for _, d := range sc.Drills {
			r := d.Dia / 2
			if r <= 0 {
				continue
			}
			drawn = true
			const n = 24
			for i := 0; i <= n; i++ {
				a := 2 * math.Pi * float64(i) / n
				x, y := at(geom.Pt{X: d.At.X + r*math.Cos(a), Y: d.At.Y + r*math.Sin(a)})
				if i == 0 {
					z.MoveTo(x, y)
				} else {
					z.LineTo(x, y)
				}
			}
			z.ClosePath()
		}
		if drawn {
			z.Draw(img, img.Bounds(), image.White, image.Point{})
		}
	}
	return img
}

// outerCCW reports whether a shape's largest contour (its outside) runs
// counterclockwise.
func outerCCW(s geom.Shape) bool {
	best, sign := 0.0, 1.0
	for _, c := range s {
		a := 0.0
		for i := range c {
			p, q := c[i], c[(i+1)%len(c)]
			a += p.X*q.Y - q.X*p.Y
		}
		if math.Abs(a) > best {
			best, sign = math.Abs(a), a
		}
	}
	return sign >= 0
}

// previewLine adds a one pixel wide line from a to b.
func previewLine(z *vector.Rasterizer, at func(geom.Pt) (float32, float32), a, b geom.Pt) {
	x1, y1 := at(a)
	x2, y2 := at(b)
	dx, dy := x2-x1, y2-y1
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l == 0 {
		return
	}
	nx, ny := -dy/l/2, dx/l/2
	z.MoveTo(x1+nx, y1+ny)
	z.LineTo(x2+nx, y2+ny)
	z.LineTo(x2-nx, y2-ny)
	z.LineTo(x1-nx, y1-ny)
	z.ClosePath()
}
