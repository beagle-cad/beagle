package main

import (
	"math"
	"path/filepath"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"
)

// The Control Panel tree's icons, drawn for Beagle after the kinds of
// Eagle's: a folder's outline (open when
// its branch is), a library as a book (open, or shut and gray), a device
// set as a part with its pads, a package as its pads, a symbol as a gate,
// a project as an orange folder, a file as a page with a turned corner and
// a colored band naming its kind (BRD green, SCH red, SCR blue, ULP orange,
// DRU olive, DBL purple, LBR as a library), a CAM job as a page with a
// plot; other files as a plain page. None of Eagle's images are used.

// cpIconW is the icon's box (16 pixels) and the gap after it.
const cpIconW, cpIconGap = 16, 4

// cpFileKinds are the bands of the file pages: label and color.
var cpFileKinds = map[string]struct {
	label   string
	r, g, b float32
}{
	".brd": {"BRD", 0.11, 0.6, 0.27},
	".sch": {"SCH", 0.86, 0.16, 0.16},
	".scr": {"SCR", 0.16, 0.45, 0.78},
	".ulp": {"ULP", 0.95, 0.5, 0.18},
	".dru": {"DRU", 0.68, 0.58, 0.12},
	".dbl": {"DBL", 0.52, 0.32, 0.72},
}

// drawCpIcon draws a row's icon in the 16 pixel box at min; false for rows
// without one (the sections, Footprints and Symbols).
func drawCpIcon(dl *imgui.DrawList, it *cpItem, open bool, min imgui.Vec2) bool {
	s := px(cpIconW)
	p := func(u, v float32) imgui.Vec2 { return imgui.Vec2{X: min.X + u*s, Y: min.Y + v*s} }
	c := func(r, g, b float32) uint32 { return col(imgui.Vec4{X: r, Y: g, Z: b, W: 1}) }
	var (
		ink    = c(0.33, 0.33, 0.33)
		gray   = c(0.6, 0.6, 0.6)
		fillG  = c(0.55, 0.55, 0.55)
		paper  = c(1, 1, 1)
		page   = c(0.93, 0.93, 0.93)
		orange = c(0.92, 0.47, 0.13)
	)
	t := px(1)
	poly := func(cl uint32, closed bool, uv ...float32) {
		var pts []imgui.Vec2
		for i := 0; i+1 < len(uv); i += 2 {
			pts = append(pts, p(uv[i], uv[i+1]))
		}
		var f imgui.DrawFlags
		if closed {
			f = imgui.DrawFlagsClosed
		}
		dl.AddPolylineV(&pts[0], int32(len(pts)), cl, t, f)
	}
	fill := func(cl uint32, uv ...float32) {
		var pts []imgui.Vec2
		for i := 0; i+1 < len(uv); i += 2 {
			pts = append(pts, p(uv[i], uv[i+1]))
		}
		dl.AddConvexPolyFilled(&pts[0], int32(len(pts)), cl)
	}
	rect := func(cl uint32, u1, v1, u2, v2 float32) { dl.AddRectFilled(p(u1, v1), p(u2, v2), cl) }
	folder := func(edge, body uint32, solid bool) {
		if solid {
			fill(body, 0.06, 0.22, 0.38, 0.22, 0.46, 0.32, 0.94, 0.32, 0.94, 0.86, 0.06, 0.86)
		}
		if open && !solid {
			// The back, and the front tilted open.
			poly(edge, false, 0.06, 0.86, 0.06, 0.2, 0.36, 0.2, 0.44, 0.3, 0.86, 0.3, 0.86, 0.42)
			poly(edge, true, 0.06, 0.86, 0.22, 0.42, 0.98, 0.42, 0.82, 0.86)
			return
		}
		poly(edge, true, 0.06, 0.22, 0.38, 0.22, 0.46, 0.32, 0.94, 0.32, 0.94, 0.86, 0.06, 0.86)
		poly(edge, false, 0.06, 0.4, 0.94, 0.4)
	}
	pageIcon := func(band uint32, label string) {
		// A page with its bottom right corner turned.
		fill(page, 0.16, 0.06, 0.84, 0.06, 0.84, 0.74, 0.66, 0.94, 0.16, 0.94)
		poly(gray, true, 0.16, 0.06, 0.84, 0.06, 0.84, 0.74, 0.66, 0.94, 0.16, 0.94)
		poly(gray, false, 0.84, 0.74, 0.66, 0.74, 0.66, 0.94)
		rect(band, 0.06, 0.18, 0.94, 0.54)
		if label != "" {
			f := imgui.CurrentFont()
			size := px(7)
			w := imgui.CalcTextSize(label).X * size / imgui.FontSize()
			at := p(0.5, 0.36)
			dl.AddTextFontPtr(f, size, imgui.Vec2{X: at.X - w/2, Y: at.Y - size/2 - px(0.5)}, paper, label)
		}
	}
	book := func() {
		if open {
			// Two open pages and the spine.
			poly(ink, false, 0.5, 0.26, 0.5, 0.86)
			poly(ink, true, 0.5, 0.26, 0.3, 0.16, 0.04, 0.2, 0.04, 0.82, 0.3, 0.78, 0.5, 0.86, 0.7, 0.78, 0.96, 0.82,
				0.96, 0.2, 0.7, 0.16)
			return
		}
		// Shut: a gray cover, the pages' edge below.
		rect(fillG, 0.22, 0.06, 0.82, 0.8)
		rect(c(0.42, 0.42, 0.42), 0.16, 0.06, 0.26, 0.92)
		dl.AddRectV(p(0.22, 0.8), p(0.82, 0.94), gray, 0, t, 0)
	}
	switch it.kind {
	case cpDir:
		folder(gray, 0, false)
	case cpProject:
		folder(c(0.7, 0.33, 0.06), orange, true)
		// A trace and a pad on it: a design folder.
		poly(paper, false, 0.22, 0.72, 0.42, 0.52, 0.72, 0.52)
		dl.AddCircleFilledV(p(0.74, 0.52), px(1.6), paper, 8)
	case cpLibrary:
		book()
	case cpLibItem:
		switch {
		case strings.Contains(it.id, "|dev|"):
			// A part: its pads in a row over a body, a lead at the left.
			for i := 0; i < 4; i++ {
				u := 0.34 + float32(i)*0.17
				rect(ink, u, 0.12, u+0.1, 0.24)
			}
			dl.AddRectV(p(0.3, 0.32), p(0.96, 0.6), ink, 0, t, 0)
			poly(ink, false, 0.04, 0.78, 0.22, 0.78)
			poly(ink, true, 0.22, 0.66, 0.36, 0.66, 0.42, 0.78, 0.36, 0.9, 0.22, 0.9)
		case strings.Contains(it.id, "|pac|"):
			// Pads: two rows of three.
			for i := 0; i < 3; i++ {
				v := 0.14 + float32(i)*0.28
				rect(ink, 0.12, v, 0.38, v+0.18)
				rect(ink, 0.62, v, 0.88, v+0.18)
			}
		default:
			// A gate with its leads.
			var pts []imgui.Vec2
			pts = append(pts, p(0.3, 0.2))
			for i := 0; i <= 10; i++ {
				a := -math.Pi/2 + math.Pi*float64(i)/10
				pts = append(pts, p(0.5+0.3*float32(math.Cos(a)), 0.5+0.3*float32(math.Sin(a))))
			}
			pts = append(pts, p(0.3, 0.8))
			dl.AddPolylineV(&pts[0], int32(len(pts)), ink, t, imgui.DrawFlagsClosed)
			poly(ink, false, 0.04, 0.38, 0.3, 0.38)
			poly(ink, false, 0.04, 0.62, 0.3, 0.62)
			poly(ink, false, 0.8, 0.5, 0.98, 0.5)
		}
	case cpFile:
		ext := strings.ToLower(filepath.Ext(it.path))
		if k, ok := cpFileKinds[ext]; ok {
			pageIcon(c(k.r, k.g, k.b), k.label)
		} else if ext == ".cam" {
			// A page with a plot on it.
			fill(paper, 0.08, 0.2, 0.92, 0.2, 0.92, 0.88, 0.08, 0.88)
			poly(gray, true, 0.08, 0.2, 0.92, 0.2, 0.92, 0.88, 0.08, 0.88)
			poly(ink, false, 0.16, 0.74, 0.32, 0.74, 0.4, 0.5, 0.52, 0.62, 0.62, 0.36, 0.72, 0.52, 0.84, 0.3)
		} else {
			pageIcon(c(0.38, 0.38, 0.38), "")
		}
	default:
		return false
	}
	return true
}
