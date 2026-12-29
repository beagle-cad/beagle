package main

import (
	"math"

	"github.com/AllenDang/cimgui-go/imgui"
)

// drawEagleIcon draws the palette icon of a command, drawn for Beagle to
// look like the icon Eagle shows for it (same picture, colors and
// placement) so that Eagle users find their commands; none of Eagle's
// images are used. It reports false for commands it has no icon for.
func drawEagleIcon(dl *imgui.DrawList, name string, min, max imgui.Vec2) bool {
	w, h := max.X-min.X, max.Y-min.Y
	p := func(u, v float32) imgui.Vec2 { return imgui.Vec2{X: min.X + u*w, Y: min.Y + v*h} }
	rgb := func(r, g, b float32) uint32 { return imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: r, Y: g, Z: b, W: 1}) }
	var (
		ink    = rgb(0.24, 0.24, 0.24)
		gray   = rgb(0.55, 0.55, 0.55)
		light  = rgb(0.75, 0.75, 0.75)
		paper  = rgb(0.97, 0.97, 0.97)
		green  = rgb(0.13, 0.66, 0.29)
		blue   = rgb(0.12, 0.53, 0.9)
		red    = rgb(0.9, 0.22, 0.21)
		yellow = rgb(0.98, 0.73, 0.0)
		dark   = rgb(0.38, 0.38, 0.38)
	)
	unit := w / 20 // line widths scale with the icon
	line := func(c uint32, t float32, uv ...float32) {
		var pts []imgui.Vec2
		for i := 0; i+1 < len(uv); i += 2 {
			pts = append(pts, p(uv[i], uv[i+1]))
		}
		dl.AddPolylineV(&pts[0], int32(len(pts)), c, t*unit, 0)
	}
	closed := func(c uint32, t float32, uv ...float32) {
		var pts []imgui.Vec2
		for i := 0; i+1 < len(uv); i += 2 {
			pts = append(pts, p(uv[i], uv[i+1]))
		}
		dl.AddPolylineV(&pts[0], int32(len(pts)), c, t*unit, imgui.DrawFlagsClosed)
	}
	fill := func(c uint32, uv ...float32) {
		var pts []imgui.Vec2
		for i := 0; i+1 < len(uv); i += 2 {
			pts = append(pts, p(uv[i], uv[i+1]))
		}
		dl.AddConvexPolyFilled(&pts[0], int32(len(pts)), c)
	}
	rect := func(c uint32, t, u1, v1, u2, v2 float32) { closed(c, t, u1, v1, u2, v1, u2, v2, u1, v2) }
	box := func(c uint32, u1, v1, u2, v2 float32) { dl.AddRectFilled(p(u1, v1), p(u2, v2), c) }
	circle := func(c uint32, t, u, v, r float32) { dl.AddCircleV(p(u, v), r*w, c, 32, t*unit) }
	disc := func(c uint32, u, v, r float32) { dl.AddCircleFilledV(p(u, v), r*w, c, 24) }
	arc := func(c uint32, t, u, v, r float32, a0, a1 float64) {
		var pts []imgui.Vec2
		for i := 0; i <= 20; i++ {
			a := a0 + (a1-a0)*float64(i)/20
			pts = append(pts, p(u+r*float32(math.Cos(a)), v-r*float32(math.Sin(a))))
		}
		dl.AddPolylineV(&pts[0], int32(len(pts)), c, t*unit, 0)
	}
	head := func(c uint32, u, v, du, dv, s float32) {
		// A filled arrow head at (u, v) pointing along (du, dv).
		n := float32(math.Hypot(float64(du), float64(dv)))
		du, dv = du/n*s, dv/n*s
		fill(c, u, v, u-du-dv*0.7, v-dv+du*0.7, u-du+dv*0.7, v-dv-du*0.7)
	}
	text := func(c uint32, s string, u, v, scale float32) {
		f := imgui.CurrentFont()
		size := imgui.FontSize() * scale
		sz := imgui.CalcTextSize(s)
		sz.X *= scale
		sz.Y *= scale
		c0 := p(u, v)
		at := imgui.Vec2{X: c0.X - sz.X/2, Y: c0.Y - sz.Y/2}
		// Drawn twice, half a pixel apart: Eagle's icon lettering is bold.
		dl.AddTextFontPtr(f, size, at, c, s)
		dl.AddTextFontPtr(f, size, imgui.Vec2{X: at.X + 0.6, Y: at.Y}, c, s)
	}
	plus := func(c uint32, u, v, s, t float32) {
		line(c, t, u-s, v, u+s, v)
		line(c, t, u, v-s, u, v+s)
	}
	gate := func(c uint32, t, u, v, s float32) {
		// An AND gate (a "D") with an input and an output lead.
		line(c, t, u, v-s, u, v+s)
		line(c, t, u, v-s, u+s*0.6, v-s)
		line(c, t, u, v+s, u+s*0.6, v+s)
		arc(c, t, u+s*0.6, v, s, -math.Pi/2, math.Pi/2)
		line(c, t, u-s*0.5, v, u, v)
		line(c, t, u+s*1.6, v, u+s*2.1, v)
	}
	page := func(c, bg uint32, u1, v1, u2, v2 float32) {
		f := (u2 - u1) * 0.35
		fill(bg, u1, v1, u2-f, v1, u2, v1+f, u2, v2, u1, v2)
		closed(c, 1, u1, v1, u2-f, v1, u2, v1+f, u2, v2, u1, v2)
		fill(c, u2-f, v1, u2, v1+f, u2-f, v1+f)
	}
	chip := func(body uint32, filled bool, u1, v1, u2, v2 float32) {
		for _, y := range []float32{v1 + (v2-v1)*0.3, v1 + (v2-v1)*0.7} {
			line(gray, 1.2, u1-0.18, y, u1, y)
			line(gray, 1.2, u2, y, u2+0.18, y)
		}
		if filled {
			box(body, u1, v1, u2, v2)
		}
		rect(ink, 1, u1, v1, u2, v2)
	}
	check := func(u, v float32) { line(green, 2.6, u-0.22, v-0.05, u-0.05, v+0.12, u+0.25, v-0.18) }

	switch name {
	case "INFO":
		circle(ink, 1, 0.5, 0.5, 0.46)
		disc(ink, 0.5, 0.27, 0.07)
		line(ink, 2, 0.5, 0.42, 0.5, 0.74)
		line(ink, 1.2, 0.4, 0.42, 0.52, 0.42)
		line(ink, 1.2, 0.38, 0.75, 0.62, 0.75)
	case "SHOW":
		arc(ink, 1.3, 0.5, 0.95, 0.62, math.Pi*0.2, math.Pi*0.8)
		arc(ink, 1.3, 0.5, 0.05, 0.62, -math.Pi*0.8, -math.Pi*0.2)
		circle(ink, 1.2, 0.5, 0.5, 0.2)
		disc(ink, 0.5, 0.5, 0.11)
	case "GROUP":
		for i := float32(0); i < 4; i++ {
			// The dotted rectangle.
			line(ink, 1, 0.05+i*0.15, 0.1, 0.12+i*0.15, 0.1)
			line(ink, 1, 0.05+i*0.15, 0.6, 0.12+i*0.15, 0.6)
		}
		for i := float32(0); i < 3; i++ {
			line(ink, 1, 0.05, 0.12+i*0.17, 0.05, 0.2+i*0.17)
			line(ink, 1, 0.62, 0.12+i*0.17, 0.62, 0.2+i*0.17)
		}
		fill(ink, 0.66, 0.62, 0.66, 0.98, 0.75, 0.88)
		fill(ink, 0.66, 0.62, 0.75, 0.88, 0.9, 0.85)
	case "MOVE":
		line(ink, 2, 0.5, 0.12, 0.5, 0.88)
		line(ink, 2, 0.12, 0.5, 0.88, 0.5)
		head(ink, 0.5, 0.0, 0, -1, 0.2)
		head(ink, 0.5, 1.0, 0, 1, 0.2)
		head(ink, 0.0, 0.5, -1, 0, 0.2)
		head(ink, 1.0, 0.5, 1, 0, 0.2)
	case "MIRROR":
		closed(ink, 1, 0.05, 0.95, 0.44, 0.05, 0.44, 0.95)
		fill(gray, 0.56, 0.05, 0.95, 0.95, 0.56, 0.95)
		closed(ink, 1, 0.56, 0.05, 0.95, 0.95, 0.56, 0.95)
	case "ROTATE":
		arc(ink, 1.5, 0.55, 0.52, 0.4, math.Pi*0.6, -math.Pi*0.95)
		head(ink, 0.15, 0.62, 0, 1, 0.2)
	case "COPY":
		page(ink, paper, 0.1, 0.05, 0.62, 0.75)
		page(ink, paper, 0.36, 0.25, 0.9, 0.97)
	case "PASTE":
		box(dark, 0.1, 0.12, 0.62, 0.92)
		box(ink, 0.25, 0.04, 0.47, 0.16)
		page(ink, paper, 0.38, 0.3, 0.92, 0.97)
	case "DELETE":
		line(ink, 1.5, 0.1, 0.2, 0.9, 0.2)
		rect(ink, 1.2, 0.35, 0.06, 0.65, 0.2)
		closed(ink, 1.2, 0.18, 0.26, 0.82, 0.26, 0.76, 0.95, 0.24, 0.95)
		for _, x := range []float32{0.37, 0.5, 0.63} {
			line(ink, 1.6, x, 0.4, x, 0.82)
		}
	case "CHANGE":
		line(dark, 4, 0.12, 0.88, 0.58, 0.42)
		disc(dark, 0.68, 0.32, 0.22)
		fill(paper, 0.68, 0.32, 0.98, 0.0, 1.0, 0.25)
		fill(paper, 0.68, 0.32, 0.76, 0.0, 0.98, 0.0)
	case "ADD":
		gate(ink, 1, 0.45, 0.4, 0.26)
		plus(green, 0.22, 0.78, 0.2, 3)
	case "INVOKE":
		gate(ink, 1, 0.12, 0.5, 0.2)
		fill(ink, 0.56, 0.3, 0.72, 0.3, 0.86, 0.5, 0.72, 0.7, 0.56, 0.7)
		line(ink, 2.2, 0.86, 0.5, 1.0, 0.5)
		line(ink, 1.5, 0.48, 0.38, 0.56, 0.38)
		line(ink, 1.5, 0.48, 0.62, 0.56, 0.62)
	case "MODULE":
		chip(dark, true, 0.3, 0.05, 0.7, 0.95)
	case "PORT":
		chip(paper, false, 0.3, 0.05, 0.7, 0.95)
	case "NET":
		line(green, 2, 0.05, 0.8, 0.88, 0.8, 0.88, 0.1)
	case "BUS":
		line(blue, 3.4, 0.05, 0.8, 0.88, 0.8, 0.88, 0.1)
	case "JUNCTION":
		line(gray, 1.6, 0.5, 0.0, 0.5, 1.0)
		line(gray, 1.6, 0.0, 0.5, 1.0, 0.5)
		disc(green, 0.5, 0.5, 0.17)
	case "LABEL":
		closed(ink, 1, 0.15, 0.08, 0.98, 0.08, 0.98, 0.7, 0.15, 0.7, 0.02, 0.39)
		text(ink, "AB", 0.56, 0.39, 0.72)
		line(green, 2.2, 0.02, 0.92, 0.98, 0.92)
	case "NAME", "VALUE":
		top, bot := ink, light
		if name == "VALUE" {
			top, bot = light, ink
		}
		text(top, "R2", 0.5, 0.18, 0.78)
		line(top, 1.2, 0.1, 0.45, 0.9, 0.45)
		text(bot, "10k", 0.5, 0.74, 0.78)
	case "SMASH":
		gate(ink, 1, 0.45, 0.5, 0.22)
		plus(ink, 0.15, 0.15, 0.13, 1.5)
		plus(ink, 0.15, 0.85, 0.13, 1.5)
	case "REPLACE":
		circle(ink, 1, 0.22, 0.72, 0.17)
		box(gray, 0.55, 0.52, 0.95, 0.92)
		rect(ink, 1, 0.55, 0.52, 0.95, 0.92)
		arc(ink, 1.6, 0.5, 0.42, 0.3, math.Pi*0.95, math.Pi*0.1)
		head(ink, 0.8, 0.4, 0.2, 1, 0.2)
	case "ATTRIBUTE":
		closed(ink, 1.1, 0.05, 0.5, 0.45, 0.1, 0.95, 0.6, 0.55, 1.0)
		circle(ink, 1, 0.38, 0.27, 0.06)
		for i := float32(0); i < 3; i++ {
			line(ink, 1, 0.4+i*0.1, 0.52+i*0.0, 0.62+i*0.1, 0.74)
		}
	case "SPLIT":
		line(ink, 1.3, 0.05, 0.05, 0.05, 0.95)
		line(ink, 1.6, 0.22, 0.45, 0.6, 0.45)
		head(ink, 0.68, 0.45, 1, 0, 0.18)
		line(ink, 1.3, 0.72, 0.05, 0.95, 0.45, 0.72, 0.95)
	case "MITER":
		fill(paper, 0.05, 0.05, 0.95, 0.05, 0.95, 0.5, 0.5, 0.95, 0.05, 0.95)
		closed(ink, 1, 0.05, 0.05, 0.95, 0.05, 0.95, 0.5, 0.5, 0.95, 0.05, 0.95)
		line(ink, 2.6, 0.95, 0.5, 0.5, 0.95)
	case "SLICE":
		for _, y := range []float32{0.3, 0.5, 0.7} {
			line(light, 1.6, 0.0, y, 1.0, y)
		}
		line(ink, 1.6, 0.3, 0.02, 0.7, 0.98)
	case "PAINTROLLER":
		rect(ink, 1.2, 0.05, 0.05, 0.85, 0.3)
		line(ink, 1.2, 0.85, 0.17, 0.97, 0.17, 0.97, 0.48, 0.42, 0.55, 0.42, 0.66)
		box(ink, 0.32, 0.66, 0.52, 0.98)
	case "PATTERN":
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi / 4
			u, v := 0.5+0.38*float32(math.Cos(a)), 0.5+0.38*float32(math.Sin(a))
			box(dark, u-0.08, v-0.08, u+0.08, v+0.08)
		}
	case "PINSWAP", "GATESWAP":
		arc(ink, 2, 0.28, 0.5, 0.28, math.Pi*0.6, math.Pi*1.4)
		head(ink, 0.36, 0.25, 1, -0.3, 0.16)
		head(ink, 0.36, 0.75, 1, 0.3, 0.16)
		if name == "PINSWAP" {
			for _, y := range []float32{0.3, 0.5, 0.7} {
				line(ink, 1.3, 0.55, y, 0.82, y)
			}
			rect(ink, 1.2, 0.82, 0.05, 0.95, 0.95)
		} else {
			fill(ink, 0.62, 0.08, 0.78, 0.08, 0.92, 0.25, 0.78, 0.42, 0.62, 0.42)
			gate(ink, 1, 0.62, 0.75, 0.15)
		}
	case "OPTIMIZE":
		line(gray, 1.6, 0.05, 0.3, 0.42, 0.3)
		line(gray, 1.6, 0.58, 0.3, 0.95, 0.3)
		line(ink, 1.4, 0.05, 0.7, 0.35, 0.7)
		head(ink, 0.45, 0.7, 1, 0, 0.15)
		line(ink, 1.4, 0.65, 0.7, 0.95, 0.7)
		head(ink, 0.55, 0.7, -1, 0, 0.15)
	case "LINE":
		line(ink, 1.3, 0.05, 0.95, 0.95, 0.05)
	case "TEXT":
		line(ink, 2.4, 0.12, 0.95, 0.5, 0.05, 0.88, 0.95)
		line(ink, 2.2, 0.28, 0.62, 0.72, 0.62)
	case "ARC":
		arc(ink, 1.3, 0.5, 0.95, 0.55, math.Pi*0.18, math.Pi*0.82)
	case "POLYGON":
		var uv []float32
		for i := 0; i < 5; i++ {
			a := -math.Pi/2 + float64(i)*2*math.Pi/5
			uv = append(uv, 0.5+0.47*float32(math.Cos(a)), 0.55+0.47*float32(math.Sin(a)))
		}
		closed(ink, 1.2, uv...)
	case "CIRCLE":
		circle(ink, 1.1, 0.5, 0.5, 0.47)
	case "RECT":
		box(paper, 0.15, 0.02, 0.85, 0.98)
		rect(ink, 1.3, 0.15, 0.02, 0.85, 0.98)
	case "SPLINE":
		line(ink, 1.3, 0.05, 0.95, 0.15, 0.7, 0.3, 0.5, 0.5, 0.45, 0.7, 0.4, 0.85, 0.25, 0.95, 0.05)
	case "MARK":
		line(ink, 1, 0.12, 0.0, 0.12, 0.95)
		line(ink, 1, 0.12, 0.85, 1.0, 0.85)
		plus(ink, 0.58, 0.42, 0.22, 1.3)
		plus(ink, 0.12, 0.9, 0.1, 1.3)
	case "DIMENSION":
		line(gray, 1.6, 0.05, 0.0, 0.05, 1.0)
		line(gray, 1.6, 0.95, 0.0, 0.95, 1.0)
		line(ink, 1.4, 0.2, 0.25, 0.8, 0.25)
		head(ink, 0.08, 0.25, -1, 0, 0.16)
		head(ink, 0.92, 0.25, 1, 0, 0.16)
	case "ERC", "DRC":
		text(gray, name, 0.42, 0.22, 0.72)
		check(0.62, 0.72)
	case "ERRORS":
		fill(yellow, 0.5, 0.02, 0.98, 0.95, 0.02, 0.95)
		line(ink, 2.2, 0.5, 0.32, 0.5, 0.68)
		disc(ink, 0.5, 0.82, 0.06)
	case "ROUTE", "RIPUP", "QROUTE", "ROUTEMULTI", "ROUTEDIFF":
		line(blue, 2, 0.1, 0.1, 0.4, 0.4, 0.4, 0.7, 0.62, 0.9)
		disc(green, 0.1, 0.1, 0.11)
		disc(green, 0.85, 0.9, 0.11)
		switch name {
		case "RIPUP":
			line(red, 1.8, 0.62, 0.32, 0.92, 0.62)
			line(red, 1.8, 0.92, 0.32, 0.62, 0.62)
		case "ROUTEMULTI", "ROUTEDIFF":
			line(blue, 1.6, 0.25, 0.08, 0.55, 0.38, 0.55, 0.62, 0.78, 0.84)
		}
	case "FANOUT":
		disc(green, 0.15, 0.85, 0.11)
		disc(gray, 0.85, 0.15, 0.11)
		line(blue, 1.6, 0.15, 0.85, 0.5, 0.5)
		line(gray, 1.6, 0.5, 0.5, 0.85, 0.15)
		line(ink, 1.3, 0.45, 0.12, 0.3, 0.4, 0.5, 0.4, 0.35, 0.68)
	case "AUTO":
		line(blue, 2, 0.4, 0.1, 0.7, 0.4, 0.7, 0.75, 0.9, 0.95)
		disc(green, 0.4, 0.1, 0.11)
		disc(green, 0.88, 0.92, 0.11)
		fill(ink, 0.3, 0.25, 0.08, 0.6, 0.25, 0.6)
		fill(ink, 0.24, 0.55, 0.38, 0.55, 0.1, 0.95)
	case "VIA":
		line(red, 2, 0.08, 1.0, 0.08, 0.55, 0.3, 0.55)
		line(blue, 2, 0.62, 0.45, 0.88, 0.45, 0.88, 0.0)
		disc(green, 0.45, 0.55, 0.3)
		disc(paper, 0.45, 0.55, 0.11)
	case "HOLE":
		rect(ink, 1, 0.02, 0.02, 0.98, 0.98)
		disc(dark, 0.5, 0.5, 0.34)
	case "SIGNAL":
		for _, q := range [][2]float32{{0.12, 0.12}, {0.88, 0.12}, {0.12, 0.88}, {0.88, 0.88}} {
			line(ink, 1, 0.5, 0.5, q[0], q[1])
			circle(ink, 1, q[0], q[1], 0.1)
		}
		circle(ink, 1, 0.5, 0.5, 0.12)
	case "MEANDER":
		line(ink, 1.4, 0.02, 0.85, 0.2, 0.85, 0.2, 0.15, 0.4, 0.15, 0.4, 0.85, 0.6, 0.85, 0.6, 0.15, 0.8, 0.15, 0.8, 0.85, 0.98, 0.85)
	case "LOCK":
		arc(ink, 1.4, 0.5, 0.42, 0.24, 0, math.Pi)
		line(ink, 1.4, 0.26, 0.42, 0.26, 0.5)
		line(ink, 1.4, 0.74, 0.42, 0.74, 0.5)
		box(paper, 0.15, 0.5, 0.85, 0.98)
		rect(ink, 1.2, 0.15, 0.5, 0.85, 0.98)
		line(ink, 1.6, 0.5, 0.66, 0.5, 0.82)
	case "ALIGN":
		line(ink, 1.4, 0.08, 0.0, 0.08, 1.0)
		box(gray, 0.18, 0.22, 0.95, 0.4)
		box(gray, 0.18, 0.58, 0.65, 0.76)
	case "OPEN":
		page(ink, paper, 0.12, 0.02, 0.72, 0.98)
		line(ink, 1.6, 0.42, 0.55, 0.92, 0.55)
		head(ink, 1.0, 0.55, 1, 0, 0.2)
	case "SAVE":
		box(dark, 0.05, 0.05, 0.95, 0.95)
		box(paper, 0.22, 0.05, 0.78, 0.4)
		box(dark, 0.58, 0.1, 0.7, 0.32)
		box(paper, 0.18, 0.58, 0.82, 0.95)
	case "PRINT":
		box(paper, 0.25, 0.02, 0.75, 0.35)
		rect(ink, 1, 0.25, 0.02, 0.75, 0.35)
		box(dark, 0.02, 0.35, 0.98, 0.75)
		box(paper, 0.22, 0.62, 0.78, 0.98)
		rect(ink, 1, 0.22, 0.62, 0.78, 0.98)
	case "SCHBRD":
		text(dark, "SCH", 0.5, 0.24, 0.72)
		box(green, 0.05, 0.5, 0.95, 0.98)
		text(paper, "BRD", 0.5, 0.74, 0.72)
	case "BRDSCH":
		box(red, 0.05, 0.02, 0.95, 0.5)
		text(paper, "SCH", 0.5, 0.26, 0.72)
		text(dark, "BRD", 0.5, 0.76, 0.72)
	case "CAM":
		fill(dark, 0.02, 0.98, 0.02, 0.45, 0.3, 0.25, 0.3, 0.45, 0.6, 0.25, 0.6, 0.45, 0.98, 0.25, 0.98, 0.98)
		for _, x := range []float32{0.2, 0.45, 0.7} {
			box(paper, x, 0.62, x+0.12, 0.74)
		}
	case "GENCAM":
		// Generate CAM data: the CAM Processor's factory with a green
		// arrow out of it (the files made at once).
		fill(dark, 0.02, 0.98, 0.02, 0.55, 0.25, 0.4, 0.25, 0.55, 0.5, 0.4, 0.5, 0.55, 0.75, 0.4, 0.75, 0.98)
		box(paper, 0.15, 0.7, 0.27, 0.82)
		box(paper, 0.42, 0.7, 0.54, 0.82)
		line(green, 2.2, 0.86, 0.05, 0.86, 0.6)
		fill(green, 0.72, 0.5, 1.0, 0.5, 0.86, 0.72)
	case "LIBRARY":
		for i, x := range []float32{0.05, 0.35, 0.65} {
			c := []uint32{dark, gray, dark}[i]
			box(c, x, 0.15+float32(i%2)*0.05, x+0.28, 0.95)
			line(paper, 1, x+0.04, 0.3, x+0.24, 0.3)
		}
	case "SCR", "ULP":
		c := blue
		if name == "ULP" {
			c = rgb(0.93, 0.5, 0.17)
		}
		box(c, 0.0, 0.08, 1.0, 0.92)
		text(paper, name, 0.5, 0.5, 0.75)
	case "FLIP":
		// A board seen from both sides: red (top) and blue (bottom) halves
		// mirrored about a dashed axis, an arrow turning it over.
		fill(red, 0.08, 0.3, 0.44, 0.3, 0.44, 0.9, 0.08, 0.9)
		fill(blue, 0.56, 0.3, 0.92, 0.3, 0.92, 0.9, 0.56, 0.9)
		for v := float32(0.25); v < 0.95; v += 0.2 {
			line(ink, 1.2, 0.5, v, 0.5, v+0.1)
		}
		arc(ink, 1.4, 0.5, 0.28, 0.26, math.Pi*1.1, math.Pi*1.9)
		head(ink, 0.74, 0.2, 0.6, 1, 0.14)
	case "DESIGNBLOCK":
		// Beagle's own: a block of circuit (a part and its traces) with a
		// green plus.
		box(blue, 0.1, 0.2, 0.62, 0.72)
		box(paper, 0.2, 0.32, 0.52, 0.6)
		line(red, 1.4, 0.0, 0.46, 0.2, 0.46)
		line(red, 1.4, 0.52, 0.46, 0.72, 0.46)
		plus(green, 0.78, 0.78, 0.2, 2.4)
	case "ZOOMSELECT":
		circle(ink, 1.4, 0.42, 0.42, 0.32)
		line(ink, 2.4, 0.66, 0.66, 0.95, 0.95)
		for _, s := range [][4]float32{{0.26, 0.28, 0.36, 0.28}, {0.48, 0.28, 0.58, 0.28}, {0.26, 0.56, 0.36, 0.56}, {0.48, 0.56, 0.58, 0.56},
			{0.26, 0.32, 0.26, 0.38}, {0.26, 0.46, 0.26, 0.52}, {0.58, 0.32, 0.58, 0.38}, {0.58, 0.46, 0.58, 0.52}} {
			line(ink, 1.1, s[0], s[1], s[2], s[3])
		}
	case "ZOOMFIT", "ZOOMIN", "ZOOMOUT", "ZOOMREDRAW", "ZOOMLAST":
		circle(ink, 1.4, 0.42, 0.42, 0.32)
		line(ink, 2.4, 0.66, 0.66, 0.95, 0.95)
		switch name {
		case "ZOOMFIT":
			box(dark, 0.28, 0.32, 0.56, 0.52)
		case "ZOOMIN":
			plus(ink, 0.42, 0.42, 0.15, 1.3)
		case "ZOOMOUT":
			line(ink, 1.3, 0.27, 0.42, 0.57, 0.42)
		case "ZOOMREDRAW":
			line(ink, 1.3, 0.27, 0.36, 0.57, 0.36)
			line(ink, 1.3, 0.27, 0.48, 0.57, 0.48)
		case "ZOOMLAST":
			line(ink, 1.3, 0.3, 0.42, 0.56, 0.42)
			head(ink, 0.26, 0.42, -1, 0, 0.12)
		}
	case "RATSNEST":
		arc(ink, 1.6, 0.5, 0.5, 0.38, math.Pi*0.15, math.Pi*0.9)
		head(ink, 0.14, 0.42, -0.2, 1, 0.2)
		arc(ink, 1.6, 0.5, 0.5, 0.38, math.Pi*1.15, math.Pi*1.9)
		head(ink, 0.86, 0.58, 0.2, -1, 0.2)
	case "UNDO", "REDO":
		// A hollow block arrow.
		uv := []float32{0.05, 0.5, 0.42, 0.15, 0.42, 0.36, 0.95, 0.36, 0.95, 0.64, 0.42, 0.64, 0.42, 0.85}
		if name == "REDO" {
			for i := 0; i < len(uv); i += 2 {
				uv[i] = 1 - uv[i]
			}
		}
		closed(ink, 1.1, uv...)
	case "STOP":
		disc(red, 0.5, 0.5, 0.48)
		box(paper, 0.22, 0.42, 0.78, 0.58)
	case "GO":
		disc(green, 0.5, 0.5, 0.48)
		text(paper, "GO", 0.5, 0.5, 0.72)
	case "HELP":
		circle(ink, 1.2, 0.5, 0.5, 0.46)
		text(ink, "?", 0.5, 0.5, 0.85)
	case "LAYERSET":
		for i := float32(0); i < 3; i++ {
			c := []uint32{gray, dark, ink}[int(i)]
			closed(c, 1.2, 0.05, 0.62-i*0.2, 0.5, 0.42-i*0.2, 0.95, 0.62-i*0.2, 0.5, 0.82-i*0.2)
		}
	case "GRIDSET":
		for _, x := range []float32{0.25, 0.5, 0.75} {
			line(ink, 1.1, x, 0.05, x, 0.95)
			line(ink, 1.1, 0.05, x, 0.95, x)
		}
	case "FILTER":
		fill(dark, 0.02, 0.08, 0.98, 0.08, 0.6, 0.5, 0.4, 0.5)
		box(dark, 0.4, 0.45, 0.6, 0.95)
	default:
		return false
	}
	return true
}
