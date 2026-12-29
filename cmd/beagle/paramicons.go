package main

import (
	"math"

	"github.com/AllenDang/cimgui-go/imgui"
)

// The parameter toolbar's choices as icon buttons, as Eagle 9.6.1 shows
// them: a square button per choice, the chosen one pressed in; the
// choice's name is the tooltip (and the "radio:" name tests click). The
// icons are Beagle's own small line drawings in Eagle's manner (blue
// strokes, red crosses, green dots), not Eagle's pictures.

var (
	icBlue  = imgui.Vec4{X: 0.13, Y: 0.42, Z: 0.78, W: 1}
	icRed   = imgui.Vec4{X: 0.86, Y: 0.18, Z: 0.18, W: 1}
	icGreen = imgui.Vec4{X: 0.2, Y: 0.65, Z: 0.3, W: 1}
	icGray  = imgui.Vec4{X: 0.45, Y: 0.45, Z: 0.45, W: 1}
	icLight = imgui.Vec4{X: 0.72, Y: 0.8, Z: 0.9, W: 1}
)

// painter draws in an icon's square: points are fractions of it (0..1,
// y down).
type painter struct {
	dl   *imgui.DrawList
	o    imgui.Vec2
	s    float32
	line float32
}

func (p painter) at(x, y float32) imgui.Vec2 { return imgui.Vec2{X: p.o.X + x*p.s, Y: p.o.Y + y*p.s} }

func (p painter) poly(c imgui.Vec4, closed bool, xy ...float32) {
	pts := make([]imgui.Vec2, 0, len(xy)/2)
	for i := 0; i+1 < len(xy); i += 2 {
		pts = append(pts, p.at(xy[i], xy[i+1]))
	}
	flags := imgui.DrawFlags(0)
	if closed {
		flags = imgui.DrawFlagsClosed
	}
	p.dl.AddPolylineV(&pts[0], int32(len(pts)), col(c), p.line, flags)
}

func (p painter) fill(c imgui.Vec4, xy ...float32) {
	pts := make([]imgui.Vec2, 0, len(xy)/2)
	for i := 0; i+1 < len(xy); i += 2 {
		pts = append(pts, p.at(xy[i], xy[i+1]))
	}
	p.dl.AddConvexPolyFilled(&pts[0], int32(len(pts)), col(c))
}

func (p painter) circle(c imgui.Vec4, x, y, r float32, filled bool) {
	if filled {
		p.dl.AddCircleFilledV(p.at(x, y), r*p.s, col(c), 16)
		return
	}
	p.dl.AddCircleV(p.at(x, y), r*p.s, col(c), 16, p.line)
}

// arc is a circle's arc from angle a0 to a1 (degrees, counterclockwise
// with y up).
func (p painter) arc(c imgui.Vec4, x, y, r, a0, a1 float32) {
	var xy []float32
	n := 12
	for i := 0; i <= n; i++ {
		a := float64(a0+(a1-a0)*float32(i)/float32(n)) * math.Pi / 180
		xy = append(xy, x+r*float32(math.Cos(a)), y-r*float32(math.Sin(a)))
	}
	p.poly(c, false, xy...)
}

// cross is the red cross Eagle's icons mark what goes away with.
func (p painter) cross(x, y, r float32) {
	p.poly(icRed, false, x-r, y-r, x+r, y+r)
	p.poly(icRed, false, x-r, y+r, x+r, y-r)
}

// arrowHead at (x, y) pointing along (dx, dy).
func (p painter) arrowHead(c imgui.Vec4, x, y, dx, dy float32) {
	l := float32(math.Hypot(float64(dx), float64(dy)))
	dx, dy = dx/l*0.16, dy/l*0.16
	p.fill(c, x, y, x-dx-dy*0.6, y-dy+dx*0.6, x-dx+dy*0.6, y-dy-dx*0.6)
}

func (p painter) text(c imgui.Vec4, x, y float32, s string) {
	p.dl.AddTextVec2(p.at(x, y), col(c), s)
}

// bendIcon draws wire bend style n (SET WIRE_BEND) from the bottom left
// to the top right.
func bendIcon(p painter, n int) {
	const x0, y0, x1, y1 = 0.12, 0.82, 0.88, 0.38
	switch n {
	case 0:
		p.poly(icBlue, false, x0, y0, x1, y0, x1, y1)
	case 1:
		p.poly(icBlue, false, x0, y0, x1-(y0-y1), y0, x1, y1)
	case 2:
		p.poly(icBlue, false, x0, y0, x1, y1)
	case 3:
		p.poly(icBlue, false, x0, y0, x0+(y0-y1), y1, x1, y1)
	case 4:
		p.poly(icBlue, false, x0, y0, x0, y1, x1, y1)
	case 5:
		p.arc(icBlue, x0+0.44, y0, 0.44, 180, 90)
		p.poly(icBlue, false, x0+0.44, y0-0.44, x1, y0-0.44)
	case 6:
		p.poly(icBlue, false, x0, y0, x1-0.44, y0)
		p.arc(icBlue, x1-0.44, y0-0.44, 0.44, 270, 360)
	case 7:
		p.poly(icBlue, false, x0, y0, 0.3, 0.6, 0.45, 0.7, 0.62, 0.45, 0.75, 0.52, x1, y1)
	case 8, 9:
		p.poly(icGray, false, x0, y0, x1, y1)
		p.poly(icBlue, false, x0, y0, 0.45, y0, 0.7, 0.55)
		if n == 9 {
			p.poly(icBlue, false, 0.7, 0.55, x1, y1)
		}
		p.circle(icGreen, x1, y1, 0.08, true)
	}
}

// obstacle is the round obstacle in ROUTE's mode icons.
func obstacle(p painter) { p.circle(icGray, 0.5, 0.5, 0.17, true) }

// paramIcons are the icons by choice name.
var paramIcons = map[string]func(p painter){
	"Ignore Obstacles": func(p painter) { obstacle(p); p.poly(icBlue, false, 0.08, 0.5, 0.92, 0.5) },
	"Walkaround Obstacles": func(p painter) {
		obstacle(p)
		p.poly(icBlue, false, 0.08, 0.5, 0.25, 0.5, 0.36, 0.25, 0.64, 0.25, 0.75, 0.5, 0.92, 0.5)
	},
	"Push Obstacles": func(p painter) {
		p.circle(icGray, 0.5, 0.3, 0.14, true)
		p.poly(icBlue, false, 0.08, 0.62, 0.92, 0.62)
		p.poly(icBlue, false, 0.5, 0.88, 0.5, 0.5)
		p.arrowHead(icBlue, 0.5, 0.48, 0, -1)
	},
	"Loop Remove": func(p painter) {
		p.poly(icBlue, false, 0.1, 0.75, 0.9, 0.75)
		p.poly(icGray, false, 0.3, 0.75, 0.3, 0.3, 0.7, 0.3, 0.7, 0.75)
		p.cross(0.5, 0.3, 0.1)
	},
	"Straight miter wire": func(p painter) { p.poly(icBlue, false, 0.15, 0.85, 0.15, 0.45, 0.55, 0.15, 0.85, 0.15) },
	"Round miter wire": func(p painter) {
		p.poly(icBlue, false, 0.15, 0.85, 0.15, 0.55)
		p.arc(icBlue, 0.55, 0.55, 0.4, 180, 90)
		p.poly(icBlue, false, 0.55, 0.15, 0.85, 0.15)
	},
	"Clockwise": func(p painter) {
		p.arc(icBlue, 0.5, 0.55, 0.32, 150, -60)
		p.arrowHead(icBlue, 0.66, 0.83, -0.6, 0.4)
	},
	"Counterclockwise": func(p painter) {
		p.arc(icBlue, 0.5, 0.55, 0.32, 30, 240)
		p.arrowHead(icBlue, 0.34, 0.83, 0.6, 0.4)
	},
	"Flat arc caps": func(p painter) {
		p.fill(icLight, 0.1, 0.35, 0.75, 0.35, 0.75, 0.65, 0.1, 0.65)
		p.poly(icBlue, true, 0.1, 0.35, 0.75, 0.35, 0.75, 0.65, 0.1, 0.65)
	},
	"Round arc caps": func(p painter) {
		p.fill(icLight, 0.1, 0.35, 0.6, 0.35, 0.6, 0.65, 0.1, 0.65)
		p.circle(icLight, 0.6, 0.5, 0.15, true)
		p.poly(icBlue, false, 0.6, 0.35, 0.1, 0.35, 0.1, 0.65, 0.6, 0.65)
		p.arc(icBlue, 0.6, 0.5, 0.15, -90, 90)
	},
	"Without spin flag": func(p painter) { p.text(icGray, 0.05, 0.18, "Abc") },
	"With spin flag": func(p painter) {
		p.text(icGray, 0.05, 0.18, "Abc")
		p.arc(icBlue, 0.5, 0.5, 0.42, 200, 340)
		p.arrowHead(icBlue, 0.9, 0.62, 0.3, -1)
	},
	"Unmirrored": func(p painter) {
		p.fill(icGray, 0.15, 0.2, 0.45, 0.2, 0.45, 0.45, 0.15, 0.45)
		p.poly(icGray, true, 0.55, 0.2, 0.85, 0.2, 0.85, 0.45, 0.55, 0.45)
		p.poly(icGray, true, 0.15, 0.55, 0.45, 0.55, 0.45, 0.8, 0.15, 0.8)
		p.poly(icGray, true, 0.55, 0.55, 0.85, 0.55, 0.85, 0.8, 0.55, 0.8)
	},
	"Mirrored": func(p painter) {
		p.fill(icGray, 0.55, 0.2, 0.85, 0.2, 0.85, 0.45, 0.55, 0.45)
		p.poly(icGray, true, 0.15, 0.2, 0.45, 0.2, 0.45, 0.45, 0.15, 0.45)
		p.poly(icGray, true, 0.15, 0.55, 0.45, 0.55, 0.45, 0.8, 0.15, 0.8)
		p.poly(icGray, true, 0.55, 0.55, 0.85, 0.55, 0.85, 0.8, 0.55, 0.8)
	},
	"Preserve Angles": func(p painter) {
		p.poly(icBlue, false, 0.15, 0.2, 0.15, 0.85, 0.85, 0.85)
		p.arc(icBlue, 0.15, 0.85, 0.35, 0, 90)
	},
	"Free": func(p painter) {
		p.poly(icBlue, false, 0.15, 0.2, 0.15, 0.85, 0.85, 0.85)
		p.arc(icBlue, 0.15, 0.85, 0.35, 0, 90)
		p.cross(0.7, 0.35, 0.12)
	},
	"Trace, via, or polygon": func(p painter) {
		p.poly(icBlue, false, 0.15, 0.85, 0.15, 0.4, 0.6, 0.4)
		p.cross(0.4, 0.62, 0.1)
	},
	"Connected copper": func(p painter) {
		p.poly(icBlue, false, 0.2, 0.7, 0.8, 0.7)
		p.circle(icGreen, 0.2, 0.7, 0.1, true)
		p.circle(icGreen, 0.8, 0.7, 0.1, true)
		p.cross(0.5, 0.35, 0.1)
	},
	"Connected copper On Same Layer": func(p painter) {
		p.poly(icBlue, false, 0.2, 0.7, 0.8, 0.7)
		p.poly(icGray, false, 0.2, 0.85, 0.8, 0.85)
		p.circle(icGreen, 0.2, 0.7, 0.1, true)
		p.cross(0.5, 0.35, 0.1)
	},
	"Signal": func(p painter) {
		p.poly(icBlue, false, 0.15, 0.75, 0.45, 0.45, 0.85, 0.45)
		p.circle(icGreen, 0.15, 0.75, 0.08, true)
		p.circle(icGreen, 0.85, 0.45, 0.08, true)
		p.cross(0.6, 0.75, 0.1)
	},
	"Between components": func(p painter) {
		p.poly(icBlue, true, 0.08, 0.3, 0.3, 0.3, 0.3, 0.7, 0.08, 0.7)
		p.poly(icBlue, true, 0.7, 0.3, 0.92, 0.3, 0.92, 0.7, 0.7, 0.7)
		p.poly(icBlue, false, 0.3, 0.5, 0.7, 0.5)
		p.cross(0.5, 0.5, 0.1)
	},
	"All signal": func(p painter) { p.cross(0.5, 0.5, 0.22) },
	"All visible polygons": func(p painter) {
		p.poly(icBlue, true, 0.15, 0.3, 0.6, 0.15, 0.85, 0.5, 0.55, 0.85, 0.15, 0.7)
		p.cross(0.72, 0.75, 0.1)
	},
	"Fanout Device": func(p painter) {
		p.poly(icGray, true, 0.3, 0.3, 0.7, 0.3, 0.7, 0.7, 0.3, 0.7)
		for _, d := range [][4]float32{{0.3, 0.4, 0.1, 0.4}, {0.7, 0.6, 0.9, 0.6}, {0.4, 0.3, 0.4, 0.1}, {0.6, 0.7, 0.6, 0.9}} {
			p.poly(icBlue, false, d[0], d[1], d[2], d[3])
		}
	},
	"Fanout Signal": func(p painter) {
		p.poly(icGray, true, 0.3, 0.3, 0.7, 0.3, 0.7, 0.7, 0.3, 0.7)
		p.poly(icBlue, false, 0.7, 0.6, 0.9, 0.6)
		p.circle(icGreen, 0.9, 0.6, 0.07, true)
	},
	// Beagle's own pictures for Eagle's BGA Autorouter, Allow
	// Violations and Pin Breakout check boxes: a ball grid, a trace over
	// an obstacle marked as a violation, a pin with a net leaving it.
	"BGA Autorouter": func(p painter) {
		p.fill(icGreen, 0.15, 0.15, 0.85, 0.15, 0.85, 0.85, 0.15, 0.85)
		for _, x := range []float32{0.3, 0.5, 0.7} {
			for _, y := range []float32{0.3, 0.5, 0.7} {
				p.circle(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}, x, y, 0.06, true)
			}
		}
	},
	"Allow Violations": func(p painter) {
		obstacle(p)
		p.poly(icBlue, false, 0.08, 0.5, 0.92, 0.5)
		p.cross(0.5, 0.5, 0.14)
	},
	// MOVE's Disconnect (Beagle's own picture): a part pulled away from a
	// track that stays, the gap between them dashed like an airwire.
	"Disconnect": func(p painter) {
		p.poly(icBlue, false, 0.08, 0.7, 0.4, 0.7)
		p.poly(icGray, false, 0.48, 0.62, 0.56, 0.54)
		p.poly(icGray, false, 0.62, 0.48, 0.68, 0.42)
		p.fill(icGreen, 0.68, 0.18, 0.92, 0.18, 0.92, 0.42, 0.68, 0.42)
	},
	"Pin Breakout": func(p painter) {
		p.circle(icGray, 0.25, 0.5, 0.1, false)
		p.poly(icGray, false, 0.35, 0.5, 0.6, 0.5)
		p.poly(icGreen, false, 0.6, 0.5, 0.75, 0.5, 0.75, 0.25, 0.9, 0.25)
	},
	"Fanout Out": func(p painter) {
		p.poly(icBlue, false, 0.15, 0.5, 0.75, 0.5)
		p.arrowHead(icBlue, 0.88, 0.5, 1, 0)
	},
	"Fanout In": func(p painter) {
		p.poly(icBlue, false, 0.85, 0.5, 0.25, 0.5)
		p.arrowHead(icBlue, 0.12, 0.5, -1, 0)
	},
	"Fanout Alternate": func(p painter) {
		p.poly(icBlue, false, 0.15, 0.35, 0.75, 0.35)
		p.arrowHead(icBlue, 0.88, 0.35, 1, 0)
		p.poly(icBlue, false, 0.85, 0.65, 0.25, 0.65)
		p.arrowHead(icBlue, 0.12, 0.65, -1, 0)
	},
	"Slice without ripup": func(p painter) {
		p.poly(icBlue, false, 0.1, 0.5, 0.9, 0.5)
		p.poly(icRed, false, 0.5, 0.15, 0.5, 0.85)
	},
	"Slice with left segment ripup": func(p painter) {
		p.poly(icGray, false, 0.1, 0.5, 0.45, 0.5)
		p.poly(icBlue, false, 0.55, 0.5, 0.9, 0.5)
		p.poly(icRed, false, 0.5, 0.15, 0.5, 0.85)
		p.cross(0.27, 0.3, 0.09)
	},
	"Slice with right segment ripup": func(p painter) {
		p.poly(icBlue, false, 0.1, 0.5, 0.45, 0.5)
		p.poly(icGray, false, 0.55, 0.5, 0.9, 0.5)
		p.poly(icRed, false, 0.5, 0.15, 0.5, 0.85)
		p.cross(0.73, 0.3, 0.09)
	},
	"Solid": func(p painter) {
		p.fill(icLight, 0.2, 0.2, 0.8, 0.2, 0.85, 0.75, 0.15, 0.8)
		p.poly(icBlue, true, 0.2, 0.2, 0.8, 0.2, 0.85, 0.75, 0.15, 0.8)
	},
	"Hatched": func(p painter) {
		p.poly(icBlue, true, 0.2, 0.2, 0.8, 0.2, 0.85, 0.75, 0.15, 0.8)
		for _, x := range []float32{0.35, 0.5, 0.65} {
			p.poly(icBlue, false, x, 0.2, x, 0.78)
		}
		for _, y := range []float32{0.38, 0.58} {
			p.poly(icBlue, false, 0.18, y, 0.83, y)
		}
	},
	"Cutout": func(p painter) {
		p.fill(icLight, 0.1, 0.1, 0.9, 0.1, 0.9, 0.9, 0.1, 0.9)
		p.fill(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}, 0.3, 0.3, 0.7, 0.3, 0.7, 0.7, 0.3, 0.7)
		p.poly(icBlue, true, 0.3, 0.3, 0.7, 0.3, 0.7, 0.7, 0.3, 0.7)
	},
	"Thermals off": func(p painter) {
		p.fill(icLight, 0.1, 0.1, 0.9, 0.1, 0.9, 0.9, 0.1, 0.9)
		p.circle(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}, 0.5, 0.5, 0.28, true)
		p.circle(icGreen, 0.5, 0.5, 0.16, true)
	},
	"Thermals on": func(p painter) {
		p.fill(icLight, 0.1, 0.1, 0.9, 0.1, 0.9, 0.9, 0.1, 0.9)
		p.circle(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}, 0.5, 0.5, 0.28, true)
		p.poly(icBlue, false, 0.22, 0.5, 0.78, 0.5)
		p.poly(icBlue, false, 0.5, 0.22, 0.5, 0.78)
		p.circle(icGreen, 0.5, 0.5, 0.16, true)
	},
	"Drop orphans": func(p painter) {
		p.fill(icLight, 0.1, 0.15, 0.55, 0.15, 0.55, 0.85, 0.1, 0.85)
		p.poly(icGray, true, 0.68, 0.4, 0.9, 0.4, 0.9, 0.62, 0.68, 0.62)
		p.cross(0.79, 0.51, 0.13)
	},
	"Keep orphans": func(p painter) {
		p.fill(icLight, 0.1, 0.15, 0.55, 0.15, 0.55, 0.85, 0.1, 0.85)
		p.fill(icLight, 0.68, 0.4, 0.9, 0.4, 0.9, 0.62, 0.68, 0.62)
	},
	"Xref Off": func(p painter) { p.poly(icBlue, true, 0.1, 0.35, 0.65, 0.35, 0.85, 0.5, 0.65, 0.65, 0.1, 0.65) },
	"Xref On": func(p painter) {
		p.poly(icBlue, true, 0.1, 0.35, 0.65, 0.35, 0.85, 0.5, 0.65, 0.65, 0.1, 0.65)
		p.text(icGray, 0.18, 0.28, "/1")
	},
	"No rotation":             func(p painter) { rotArrow(p, 0) },
	"Rotation by 90 degrees":  func(p painter) { rotArrow(p, 90) },
	"Rotation by 180 degrees": func(p painter) { rotArrow(p, 180) },
	"Rotation by 270 degrees": func(p painter) { rotArrow(p, 270) },
	"Parallel": func(p painter) {
		p.poly(icGray, false, 0.15, 0.85, 0.85, 0.25)
		p.poly(icBlue, false, 0.25, 0.6, 0.6, 0.3)
		p.arrowHead(icBlue, 0.25, 0.6, -0.7, 0.6)
		p.arrowHead(icBlue, 0.6, 0.3, 0.7, -0.6)
	},
	"Horizontal": func(p painter) {
		p.poly(icGray, false, 0.15, 0.3, 0.15, 0.85)
		p.poly(icGray, false, 0.85, 0.3, 0.85, 0.85)
		p.poly(icBlue, false, 0.25, 0.5, 0.75, 0.5)
		p.arrowHead(icBlue, 0.17, 0.5, -1, 0)
		p.arrowHead(icBlue, 0.83, 0.5, 1, 0)
	},
	"Vertical": func(p painter) {
		p.poly(icGray, false, 0.3, 0.15, 0.85, 0.15)
		p.poly(icGray, false, 0.3, 0.85, 0.85, 0.85)
		p.poly(icBlue, false, 0.5, 0.25, 0.5, 0.75)
		p.arrowHead(icBlue, 0.5, 0.17, 0, -1)
		p.arrowHead(icBlue, 0.5, 0.83, 0, 1)
	},
	"Radius": func(p painter) {
		p.circle(icGray, 0.5, 0.5, 0.38, false)
		p.poly(icBlue, false, 0.5, 0.5, 0.75, 0.25)
		p.arrowHead(icBlue, 0.77, 0.23, 1, -1)
	},
	"Diameter": func(p painter) {
		p.circle(icGray, 0.5, 0.5, 0.38, false)
		p.poly(icBlue, false, 0.28, 0.72, 0.72, 0.28)
		p.arrowHead(icBlue, 0.25, 0.75, -1, 1)
		p.arrowHead(icBlue, 0.75, 0.25, 1, -1)
	},
	"Angle": func(p painter) {
		p.poly(icGray, false, 0.85, 0.85, 0.15, 0.85, 0.65, 0.2)
		p.arc(icBlue, 0.15, 0.85, 0.45, 0, 52)
	},
	"Leader": func(p painter) {
		p.poly(icBlue, false, 0.2, 0.8, 0.55, 0.35, 0.9, 0.35)
		p.arrowHead(icBlue, 0.15, 0.85, -0.7, 0.7)
	},
}

// rotArrow is a rotation: four squares, the filled one going round
// counterclockwise from the top left (0) as the object turns.
func rotArrow(p painter, deg float64) {
	corners := [][2]float32{{0.15, 0.2}, {0.15, 0.55}, {0.55, 0.55}, {0.55, 0.2}}
	k := int(deg/90) % 4
	for i, c := range corners {
		if i == k {
			p.fill(icGray, c[0], c[1], c[0]+0.3, c[1], c[0]+0.3, c[1]+0.25, c[0], c[1]+0.25)
		}
		p.poly(icGray, true, c[0], c[1], c[0]+0.3, c[1], c[0]+0.3, c[1]+0.25, c[0], c[1]+0.25)
	}
}

func init() {
	// The text placing spots (SMASH's Repos): a dot in a 3x3 grid.
	for i, l := range []string{"Top-left", "Top-middle", "Top-right", "Middle-left", "Middle-center", "Middle-right",
		"Bottom-left", "Bottom-middle", "Bottom-right"} {
		x, y := float32(i%3), float32(i/3)
		paramIcons[l] = func(p painter) {
			p.poly(icGray, true, 0.15, 0.15, 0.85, 0.15, 0.85, 0.85, 0.15, 0.85)
			p.circle(icBlue, 0.2+x*0.3, 0.2+y*0.3, 0.1, true)
		}
	}
}

// iconToggle is one icon button of a group of choices: pressed in while
// on. It reports a click.
func iconToggle(label string, on bool, draw func(p painter)) bool {
	// Eagle's icon check boxes: a toolbar button's size, at its height.
	toolbarAt(false)
	h := imgui.FrameHeight()
	sz := imgui.Vec2{X: toolbarButtonW(), Y: toolbarButtonH()}
	pos := imgui.CursorScreenPos()
	clicked := imgui.InvisibleButton(label+"##icon", sz)
	dl := imgui.WindowDrawList()
	hot := imgui.IsItemHovered()
	switch {
	case on:
		dl.AddRectFilledV(pos, pos.Add(sz), col(imgui.Vec4{X: 0.84, Y: 0.84, Z: 0.84, W: 1}), px(2), 0)
		dl.AddRectV(pos, pos.Add(sz), col(imgui.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}), px(2), 1, 0)
	case hot:
		dl.AddRectFilledV(pos, pos.Add(sz), col(imgui.Vec4{X: 0.9, Y: 0.94, Z: 0.99, W: 1}), px(2), 0)
		dl.AddRectV(pos, pos.Add(sz), col(qtBlue), px(2), 1, 0)
	}
	s := h - px(2)
	draw(painter{dl: dl, o: imgui.Vec2{X: pos.X + (sz.X-s)/2, Y: pos.Y + (sz.Y-s)/2}, s: s, line: px(1.5)})
	if hot {
		imgui.SetTooltip(label)
	}
	return clicked
}

// bendCombo is the wire bend choice: a combo showing the bend's icon,
// its list the icons with their names (Eagle's list shows the icons).
func bendCombo(cur int, names []string) (int, bool) {
	return iconCombo("##choice", cur, names, bendIcon)
}

// viaShapeIcon draws a via of a shape (VIA's and ROUTE's shape combo).
func viaShapeIcon(p painter, n int) {
	switch n {
	case 1:
		p.fill(icGreen, 0.2, 0.2, 0.8, 0.2, 0.8, 0.8, 0.2, 0.8)
	case 2:
		p.fill(icGreen, 0.38, 0.15, 0.62, 0.15, 0.85, 0.38, 0.85, 0.62, 0.62, 0.85, 0.38, 0.85, 0.15, 0.62, 0.15, 0.38)
	default:
		p.circle(icGreen, 0.5, 0.5, 0.32, true)
	}
	p.circle(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}, 0.5, 0.5, 0.12, true)
}

// iconCombo is a combo showing the chosen entry's icon; its list has the
// icons with the entries' names (the names are also the tooltip).
func iconCombo(id string, cur int, names []string, icon func(painter, int)) (int, bool) {
	tbKind("frame")
	tbNextV(true, 0) // Eagle's follows the layer's combo
	h := imgui.FrameHeight()
	imgui.SetNextItemWidth(px(59))
	min, dl := imgui.CursorScreenPos(), imgui.WindowDrawList()
	got, changed := cur, false
	if beginCombo(id, "") {
		for i, n := range names {
			p := imgui.CursorScreenPos()
			if selectableV("      "+n+id+"i", i == cur, 0, imgui.Vec2{}) && i != cur {
				got, changed = i, true
			}
			icon(painter{dl: imgui.WindowDrawList(), o: p, s: imgui.TextLineHeight(), line: px(1.5)}, i)
		}
		imgui.EndCombo()
	} else if imgui.IsItemHovered() {
		imgui.SetTooltip(names[cur])
	}
	icon(painter{dl: dl, o: imgui.Vec2{X: min.X + px(6), Y: min.Y + px(3)}, s: h - px(6), line: px(1.5)}, cur)
	return got, changed
}
