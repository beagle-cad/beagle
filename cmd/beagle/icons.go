package main

import (
	"math"

	"github.com/AllenDang/cimgui-go/imgui"
)

// drawIcon draws Beagle's own icon for a command or action into the box
// min..max. The icons are simple line drawings made for Beagle.
func drawIcon(dl *imgui.DrawList, name string, min, max imgui.Vec2, col uint32) {
	pad := float32(5)
	x0, y0 := min.X+pad, min.Y+pad
	w, h := max.X-min.X-2*pad, max.Y-min.Y-2*pad
	// p maps unit coordinates (0..1, y down) into the box.
	p := func(u, v float32) imgui.Vec2 { return imgui.Vec2{X: x0 + u*w, Y: y0 + v*h} }
	line := func(u1, v1, u2, v2 float32) { dl.AddLineArgs(p(u1, v1), p(u2, v2), col, 1.6) }
	poly := func(closed bool, uv ...float32) {
		var pts []imgui.Vec2
		for i := 0; i+1 < len(uv); i += 2 {
			pts = append(pts, p(uv[i], uv[i+1]))
		}
		var f imgui.DrawFlags
		if closed {
			f = imgui.DrawFlagsClosed
		}
		dl.AddPolylineV(&pts[0], int32(len(pts)), col, 1.6, f)
	}
	fill := func(uv ...float32) {
		var pts []imgui.Vec2
		for i := 0; i+1 < len(uv); i += 2 {
			pts = append(pts, p(uv[i], uv[i+1]))
		}
		dl.AddConvexPolyFilled(&pts[0], int32(len(pts)), col)
	}
	circle := func(u, v, r float32) {
		dl.AddCircleV(p(u, v), r*w, col, 24, 1.6)
	}
	arc := func(u, v, r float32, a0, a1 float64) {
		var pts []imgui.Vec2
		for i := 0; i <= 16; i++ {
			a := a0 + (a1-a0)*float64(i)/16
			pts = append(pts, p(u+r*float32(math.Cos(a)), v-r*float32(math.Sin(a))))
		}
		dl.AddPolylineV(&pts[0], int32(len(pts)), col, 1.6, 0)
	}
	letter := func(s string) {
		sz := imgui.CalcTextSize(s)
		c := p(0.5, 0.5)
		dl.AddTextVec2(imgui.Vec2{X: c.X - sz.X/2, Y: c.Y - sz.Y/2}, col, s)
	}
	arrowHead := func(u, v, du, dv float32) {
		// A small filled triangle pointing along (du, dv).
		n := float32(math.Hypot(float64(du), float64(dv)))
		du, dv = du/n*0.22, dv/n*0.22
		fill(u, v, u-du-dv*0.6, v-dv+du*0.6, u-du+dv*0.6, v-dv-du*0.6)
	}
	switch name {
	case "MOVE":
		line(0.5, 0, 0.5, 1)
		line(0, 0.5, 1, 0.5)
		arrowHead(0.5, 0, 0, -1)
		arrowHead(0.5, 1, 0, 1)
		arrowHead(0, 0.5, -1, 0)
		arrowHead(1, 0.5, 1, 0)
	case "COPY":
		poly(true, 0, 0.3, 0.6, 0.3, 0.6, 1, 0, 1)
		poly(false, 0.3, 0.3, 0.3, 0, 1, 0, 1, 0.7, 0.6, 0.7)
	case "CUT":
		circle(0.2, 0.8, 0.17)
		circle(0.8, 0.8, 0.17)
		line(0.3, 0.68, 0.75, 0)
		line(0.7, 0.68, 0.25, 0)
	case "PASTE":
		poly(true, 0.1, 0.1, 0.9, 0.1, 0.9, 1, 0.1, 1)
		poly(true, 0.35, 0, 0.65, 0, 0.65, 0.2, 0.35, 0.2)
		line(0.3, 0.45, 0.7, 0.45)
		line(0.3, 0.7, 0.7, 0.7)
	case "DELETE":
		line(0.05, 0.05, 0.95, 0.95)
		line(0.95, 0.05, 0.05, 0.95)
	case "MIRROR":
		line(0.5, 0, 0.5, 1)
		poly(true, 0.4, 0.2, 0.4, 0.8, 0, 0.8)
		fill(0.6, 0.2, 0.6, 0.8, 1, 0.8)
	case "ROTATE":
		arc(0.5, 0.5, 0.42, 0.3, 5.2)
		arrowHead(0.5+0.42*float32(math.Cos(5.2)), 0.5-0.42*float32(math.Sin(5.2)), 0.8, 0.6)
	case "GROUP":
		for i := float32(0); i < 1; i += 0.25 {
			line(i, 0, i+0.14, 0)
			line(i, 1, i+0.14, 1)
			line(0, i, 0, i+0.14)
			line(1, i, 1, i+0.14)
		}
		fill(0.3, 0.3, 0.7, 0.3, 0.7, 0.7, 0.3, 0.7)
	case "CHANGE":
		circle(0.3, 0.3, 0.22)
		line(0.45, 0.45, 1, 1)
		line(0.3, 0.3, 0.12, 0.12)
	case "INFO":
		circle(0.5, 0.5, 0.48)
		letter("i")
	case "SHOW":
		poly(true, 0, 0.5, 0.25, 0.22, 0.75, 0.22, 1, 0.5, 0.75, 0.78, 0.25, 0.78)
		circle(0.5, 0.5, 0.16)
	case "DISPLAY", "LAYERS":
		poly(true, 0.5, 0, 1, 0.25, 0.5, 0.5, 0, 0.25)
		poly(false, 0, 0.5, 0.5, 0.75, 1, 0.5)
		poly(false, 0, 0.75, 0.5, 1, 1, 0.75)
	case "MARK":
		line(0.5, 0, 0.5, 1)
		line(0, 0.5, 1, 0.5)
		circle(0.5, 0.5, 0.25)
	case "NAME":
		letter("N")
	case "VALUE":
		letter("V")
	case "ATTRIBUTE":
		letter("A=")
	case "SMASH":
		poly(true, 0.05, 0.55, 0.45, 0.55, 0.45, 0.95, 0.05, 0.95)
		line(0.55, 0.45, 0.9, 0.1)
		line(0.6, 0.15, 0.9, 0.1)
		line(0.85, 0.4, 0.9, 0.1)
	case "MITER":
		poly(false, 0, 1, 0, 0.45, 0.45, 0, 1, 0)
	case "SPLIT":
		line(0, 0.8, 0.45, 0.35)
		line(0.55, 0.65, 1, 0.2)
		circle(0.5, 0.5, 0.08)
	case "OPTIMIZE":
		line(0, 0.5, 1, 0.5)
		fill(0.4, 0.4, 0.6, 0.4, 0.6, 0.6, 0.4, 0.6)
	case "LINE":
		line(0, 1, 1, 0)
		circle(0, 1, 0.06)
		circle(1, 0, 0.06)
	case "TEXT":
		line(0.1, 0.05, 0.9, 0.05)
		line(0.5, 0.05, 0.5, 1)
	case "CIRCLE":
		circle(0.5, 0.5, 0.48)
	case "ARC":
		arc(0.5, 0.8, 0.5, 0, math.Pi)
	case "RECT":
		poly(true, 0, 0.15, 1, 0.15, 1, 0.85, 0, 0.85)
	case "POLYGON":
		poly(true, 0.1, 0.2, 0.6, 0, 1, 0.5, 0.7, 1, 0, 0.8)
	case "SAVE":
		poly(true, 0, 0, 0.85, 0, 1, 0.15, 1, 1, 0, 1)
		poly(true, 0.2, 0, 0.75, 0, 0.75, 0.35, 0.2, 0.35)
		poly(true, 0.2, 0.6, 0.8, 0.6, 0.8, 1, 0.2, 1)
	case "SCRIPT":
		poly(true, 0.1, 0, 0.75, 0, 0.9, 0.15, 0.9, 1, 0.1, 1)
		line(0.25, 0.3, 0.75, 0.3)
		line(0.25, 0.5, 0.75, 0.5)
		line(0.25, 0.7, 0.6, 0.7)
	case "FIT":
		poly(false, 0, 0.3, 0, 0, 0.3, 0)
		poly(false, 0.7, 0, 1, 0, 1, 0.3)
		poly(false, 1, 0.7, 1, 1, 0.7, 1)
		poly(false, 0.3, 1, 0, 1, 0, 0.7)
		poly(true, 0.3, 0.3, 0.7, 0.3, 0.7, 0.7, 0.3, 0.7)
	case "SINGLELAYER":
		// Three stacked sheets, the top one solid (Beagle's own drawing).
		poly(true, 0.1, 0.75, 0.6, 0.75, 0.9, 0.55, 0.4, 0.55)
		poly(true, 0.1, 0.55, 0.6, 0.55, 0.9, 0.35, 0.4, 0.35)
		fill(0.1, 0.35, 0.6, 0.35, 0.9, 0.15, 0.4, 0.15)
	case "ZOOMIN", "ZOOMOUT":
		circle(0.4, 0.4, 0.38)
		line(0.68, 0.68, 1, 1)
		line(0.22, 0.4, 0.58, 0.4)
		if name == "ZOOMIN" {
			line(0.4, 0.22, 0.4, 0.58)
		}
	case "LAST":
		circle(0.4, 0.4, 0.38)
		line(0.68, 0.68, 1, 1)
		arc(0.4, 0.45, 0.17, 0, math.Pi)
		arrowHead(0.23, 0.45, 0, 1)
	case "UNDO":
		arc(0.55, 0.55, 0.4, -0.6, math.Pi)
		arrowHead(0.15, 0.55, 0, 1)
	case "REDO":
		arc(0.45, 0.55, 0.4, 0, math.Pi+0.6)
		arrowHead(0.85, 0.55, 0, 1)
	case "STOP":
		poly(true, 0.3, 0, 0.7, 0, 1, 0.3, 1, 0.7, 0.7, 1, 0.3, 1, 0, 0.7, 0, 0.3)
		line(0.3, 0.5, 0.7, 0.5)
	case "LIGHTNING":
		fill(0.62, 0, 0.18, 0.58, 0.48, 0.58)
		fill(0.52, 0.42, 0.82, 0.42, 0.36, 1)
	case "GO":
		circle(0.5, 0.5, 0.5)
		fill(0.38, 0.25, 0.38, 0.75, 0.75, 0.5)
	case "GRID":
		for i := float32(0); i <= 1.01; i += 0.33 {
			line(i, 0, i, 1)
			line(0, i, 1, i)
		}
	case "ADD":
		poly(true, 0.1, 0.25, 0.65, 0.25, 0.65, 0.9, 0.1, 0.9)
		line(0.8, 0, 0.8, 0.4)
		line(0.6, 0.2, 1, 0.2)
	case "INVOKE":
		poly(true, 0.05, 0.1, 0.45, 0.1, 0.45, 0.5, 0.05, 0.5)
		poly(false, 0.55, 0.5, 0.95, 0.5, 0.95, 0.9, 0.55, 0.9, 0.55, 0.5)
		line(0.45, 0.3, 0.75, 0.5)
	case "REPLACE":
		poly(true, 0.05, 0.05, 0.45, 0.05, 0.45, 0.45, 0.05, 0.45)
		fill(0.55, 0.55, 0.95, 0.55, 0.95, 0.95, 0.55, 0.95)
		line(0.45, 0.25, 0.75, 0.55)
	case "GATESWAP", "PINSWAP":
		line(0, 0.3, 1, 0.3)
		arrowHead(1, 0.3, 1, 0)
		line(1, 0.7, 0, 0.7)
		arrowHead(0, 0.7, -1, 0)
		if name == "PINSWAP" {
			circle(0.5, 0.5, 0.08)
		}
	case "NET":
		poly(false, 0, 0.8, 0.5, 0.8, 0.5, 0.2, 1, 0.2)
		fill(0.42, 0.72, 0.58, 0.72, 0.58, 0.88, 0.42, 0.88)
	case "BUS":
		dl.AddLineArgs(p(0, 0.5), p(1, 0.5), col, 4)
	case "JUNCTION":
		line(0, 0.5, 1, 0.5)
		line(0.5, 0.5, 0.5, 1)
		dl.AddCircleFilledV(p(0.5, 0.5), 0.15*w, col, 12)
	case "LABEL":
		line(0, 0.85, 1, 0.85)
		letter("ab")
	case "FRAME":
		poly(true, 0, 0, 1, 0, 1, 1, 0, 1)
		poly(true, 0.15, 0.15, 0.85, 0.15, 0.85, 0.85, 0.15, 0.85)
	case "ERC":
		line(0.1, 0.55, 0.4, 0.85)
		line(0.4, 0.85, 0.95, 0.15)
	case "BOARD":
		poly(true, 0, 0.15, 1, 0.15, 1, 0.85, 0, 0.85)
		circle(0.3, 0.5, 0.1)
		circle(0.7, 0.5, 0.1)
		line(0.4, 0.5, 0.6, 0.5)
	case "RATSNEST":
		line(0.1, 0.9, 0.9, 0.1)
		line(0.1, 0.1, 0.9, 0.9)
		circle(0.1, 0.9, 0.08)
		circle(0.9, 0.1, 0.08)
	case "ROUTE":
		dl.AddPolylineV(&[]imgui.Vec2{p(0.05, 0.85), p(0.45, 0.85), p(0.8, 0.5), p(0.8, 0.1)}[0], 4, col, 3.2, 0)
		circle(0.05, 0.85, 0.06)
	case "RIPUP":
		dl.AddPolylineV(&[]imgui.Vec2{p(0.05, 0.8), p(0.35, 0.8)}[0], 2, col, 3.2, 0)
		dl.AddPolylineV(&[]imgui.Vec2{p(0.65, 0.8), p(0.95, 0.8)}[0], 2, col, 3.2, 0)
		line(0.35, 0.8, 0.65, 0.8)
		line(0.4, 0.1, 0.6, 0.4)
		line(0.6, 0.1, 0.4, 0.4)
	case "VIA":
		circle(0.5, 0.5, 0.4)
		circle(0.5, 0.5, 0.15)
	case "HOLE":
		circle(0.5, 0.5, 0.35)
		line(0.5, 0.0, 0.5, 1)
		line(0, 0.5, 1, 0.5)
	case "SIGNAL":
		poly(true, 0, 0.4, 0.2, 0.4, 0.2, 0.6, 0, 0.6)
		poly(true, 0.8, 0.4, 1, 0.4, 1, 0.6, 0.8, 0.6)
		for u := float32(0.28); u < 0.75; u += 0.12 {
			line(u, 0.5, u+0.06, 0.5)
		}
	case "MEANDER":
		poly(false, 0, 0.7, 0.15, 0.7, 0.15, 0.25, 0.35, 0.25, 0.35, 0.7, 0.55, 0.7, 0.55, 0.25, 0.75, 0.25, 0.75, 0.7, 1, 0.7)
	case "DIMENSION":
		line(0.05, 0.55, 0.95, 0.55)
		line(0.05, 0.3, 0.05, 0.8)
		line(0.95, 0.3, 0.95, 0.8)
		arrowHead(0.05, 0.55, -1, 0)
		arrowHead(0.95, 0.55, 1, 0)
	case "LOCK":
		poly(true, 0.2, 0.45, 0.8, 0.45, 0.8, 0.95, 0.2, 0.95)
		arc(0.5, 0.45, 0.2, 0, math.Pi)
		circle(0.5, 0.68, 0.05)
	case "AUTO":
		poly(false, 0.55, 0, 0.25, 0.55, 0.5, 0.55, 0.4, 1, 0.8, 0.4, 0.55, 0.4, 0.7, 0)
	case "PAD":
		circle(0.5, 0.5, 0.42)
		circle(0.5, 0.5, 0.18)
		fill(0.5, 0.08, 0.92, 0.5, 0.5, 0.92, 0.08, 0.5)
	case "SMD":
		fill(0.15, 0.25, 0.85, 0.25, 0.85, 0.75, 0.15, 0.75)
	case "PIN":
		line(0.05, 0.5, 0.75, 0.5)
		line(0.75, 0.2, 0.75, 0.8)
		circle(0.12, 0.5, 0.07)
	case "CONNECT":
		line(0.05, 0.25, 0.35, 0.25)
		line(0.05, 0.75, 0.35, 0.75)
		line(0.35, 0.25, 0.65, 0.75)
		line(0.35, 0.75, 0.65, 0.25)
		poly(true, 0.65, 0.15, 0.95, 0.15, 0.95, 0.35, 0.65, 0.35)
		poly(true, 0.65, 0.65, 0.95, 0.65, 0.95, 0.85, 0.65, 0.85)
	case "PACKAGE":
		poly(true, 0.2, 0.1, 0.8, 0.1, 0.8, 0.9, 0.2, 0.9)
		for _, v := range []float32{0.25, 0.5, 0.75} {
			line(0.05, v, 0.2, v)
			line(0.8, v, 0.95, v)
		}
	case "DRC":
		poly(true, 0.05, 0.1, 0.95, 0.1, 0.95, 0.9, 0.05, 0.9)
		line(0.25, 0.5, 0.45, 0.7)
		line(0.45, 0.7, 0.8, 0.3)
	case "ERRORS":
		poly(true, 0.5, 0.05, 0.95, 0.9, 0.05, 0.9)
		line(0.5, 0.35, 0.5, 0.62)
		circle(0.5, 0.76, 0.03)
	default:
		if len(name) > 0 {
			letter(name[:1])
		}
	}
}
