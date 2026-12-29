package main

import (
	"math"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/rules"
)

// The design rules dialog's pictures: what the field with the focus
// measures, drawn with simple shapes (Beagle's own drawings).

var (
	picCopper = rgba(0.35, 0.65, 0.35, 1) // copper areas (pads, vias)
	picWire   = rgba(0.65, 0.29, 0.29, 1) // wires and smds
	picHole   = rgba(1, 1, 1, 1)          // drill holes
	picLine   = rgba(0.15, 0.15, 0.15, 1) // dimension lines
	picBoard  = rgba(0.78, 0.76, 0.79, 1) // board material
	picMask   = rgba(0.3, 0.3, 0.75, 1)   // mask outlines
	picEdge   = rgba(0.85, 0.75, 0.2, 1)  // the board outline
	picLayer  = rgba(0.9, 0.15, 0.15, 1)  // plating, layer edges
	picCore   = rgba(0.72, 0.72, 0.72, 1) // cores
	picPreg   = rgba(0.84, 0.82, 0.86, 1) // prepreg
	picText   = rgba(0.1, 0.1, 0.1, 1)
	picGap    = rgba(0.95, 0.95, 0.95, 1) // isolation gaps
	picRound  = rgba(0.65, 0.29, 0.29, 1)
	picThermo = rgba(0.35, 0.65, 0.35, .6)
)

func rgba(r, g, b, a float32) uint32 {
	return imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: r, Y: g, Z: b, W: a})
}

// drawRulePicture draws the picture for a parameter in a size x size box.
func drawRulePicture(dl *imgui.DrawList, o imgui.Vec2, size float32, param string) {
	at := func(x, y float32) imgui.Vec2 { return imgui.Vec2{X: o.X + x*size, Y: o.Y + y*size} }
	switch {
	case strings.HasPrefix(param, "md") && param != "mdCopperDimension" && param != "mdDrill" && param != "mdSmdStop":
		// Two objects (wire, pad, via, smd) and the clearance between them.
		a, b := clearancePair(param)
		// Above the dimension, which the wires would otherwise cover (the
		// extension lines start at their ends).
		drawObject(dl, at(0.3, 0.42), size, a)
		drawObject(dl, at(0.7, 0.42), size, b)
		dimension(dl, at(0.3+objHalf(a), 0.86), at(0.7-objHalf(b), 0.86), size)
	case param == "mdCopperDimension":
		dl.AddLineArgs(at(0.75, 0.1), at(0.75, 0.9), picEdge, 3)
		drawObject(dl, at(0.4, 0.42), size, "wire")
		dimension(dl, at(0.4+objHalf("wire"), 0.86), at(0.75, 0.86), size)
	case param == "mdDrill":
		dl.AddCircleFilled(at(0.3, 0.45), 0.12*size, picCopper)
		dl.AddCircleFilled(at(0.3, 0.45), 0.07*size, picHole)
		dl.AddCircleFilled(at(0.7, 0.45), 0.12*size, picCopper)
		dl.AddCircleFilled(at(0.7, 0.45), 0.07*size, picHole)
		dimension(dl, at(0.37, 0.75), at(0.63, 0.75), size)
	case param == "msWidth":
		dl.AddRectFilledV(at(0.42, 0.12), at(0.58, 0.88), picWire, 0.08*size, 0)
		dimension(dl, at(0.42, 0.5), at(0.58, 0.5), size)
	case param == "msDrill", param == "msMicroVia":
		dl.AddCircleFilled(at(0.5, 0.45), 0.25*size, picCopper)
		dl.AddCircleFilled(at(0.5, 0.45), 0.13*size, picHole)
		dimension(dl, at(0.37, 0.8), at(0.63, 0.8), size)
	case param == "msBlindViaRatio":
		drawLayersCut(dl, o, size, true)
	case strings.HasPrefix(param, "rl") || strings.HasPrefix(param, "rv") || param == "useDiameter":
		drawLayersCut(dl, o, size, false)
	case strings.HasPrefix(param, "sr"):
		dl.AddRectFilledV(at(0.25, 0.35), at(0.75, 0.65), picRound, 0.08*size, 0)
		dl.AddLineArgs(at(0.86, 0.18), at(0.73, 0.33), picLine, 1)
		arrowHead(dl, at(0.73, 0.33), at(0.86, 0.18), size)
	case strings.HasPrefix(param, "ps"):
		drawPadShapes(dl, at, size)
	case strings.HasPrefix(param, "sl"):
		// A pad in a polygon, with its isolation gap and thermal spokes.
		dl.AddRectFilled(at(0.1, 0.1), at(0.9, 0.9), picThermo)
		dl.AddCircleFilled(at(0.5, 0.5), 0.26*size, picGap)
		for _, d := range [][2]float32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			dl.AddLineArgs(at(0.5, 0.5), at(0.5+d[0]*0.28, 0.5+d[1]*0.28), picCopper, 0.06*size)
		}
		dl.AddCircleFilled(at(0.5, 0.5), 0.15*size, picCopper)
		dl.AddCircleFilled(at(0.5, 0.5), 0.07*size, picHole)
		dimension(dl, at(0.65, 0.92), at(0.76, 0.92), size)
	case strings.HasPrefix(param, "mv") || strings.HasPrefix(param, "ml"):
		// An smd and a pad with their stop mask outlines.
		dl.AddRectFilled(at(0.15, 0.3), at(0.35, 0.65), picWire)
		dl.AddRectV(at(0.12, 0.27), at(0.38, 0.68), picMask, 0, 1.5, 0)
		dl.AddCircleFilled(at(0.68, 0.47), 0.15*size, picCopper)
		dl.AddCircleFilled(at(0.68, 0.47), 0.06*size, picHole)
		dl.AddCircleV(at(0.68, 0.47), 0.18*size, picMask, 0, 1.5)
		dimension(dl, at(0.35, 0.85), at(0.38, 0.85), size)
		dimension(dl, at(0.83, 0.85), at(0.86, 0.85), size)
	default:
		drawObject(dl, at(0.5, 0.5), size, "pad")
	}
}

// clearancePair names the two objects of a clearance parameter
// ("mdWirePad": wire and pad).
func clearancePair(param string) (string, string) {
	name := strings.TrimPrefix(param, "md")
	var objs []string
	for _, k := range []string{"Wire", "Pad", "Via", "Smd"} {
		for strings.HasPrefix(name, k) {
			objs = append(objs, strings.ToLower(k))
			name = strings.TrimPrefix(name, k)
		}
		if len(objs) == 2 {
			break
		}
	}
	for len(objs) < 2 {
		objs = append(objs, "wire")
	}
	return objs[0], objs[1]
}

func objHalf(kind string) float32 {
	switch kind {
	case "wire":
		return 0.06
	case "via":
		return 0.08
	default:
		return 0.12
	}
}

// drawObject draws a wire (upright), pad, via or smd centred at c.
func drawObject(dl *imgui.DrawList, c imgui.Vec2, size float32, kind string) {
	s := size
	switch kind {
	case "wire":
		dl.AddRectFilledV(imgui.Vec2{X: c.X - 0.06*s, Y: c.Y - 0.35*s}, imgui.Vec2{X: c.X + 0.06*s, Y: c.Y + 0.35*s}, picWire, 0.06*s, 0)
	case "pad":
		octagon(dl, c, 0.12*s, picCopper)
		dl.AddCircleFilled(c, 0.06*s, picHole)
	case "via":
		dl.AddCircleFilled(c, 0.08*s, picCopper)
		dl.AddCircleFilled(c, 0.035*s, picHole)
	case "smd":
		dl.AddRectFilled(imgui.Vec2{X: c.X - 0.12*s, Y: c.Y - 0.2*s}, imgui.Vec2{X: c.X + 0.12*s, Y: c.Y + 0.2*s}, picWire)
	}
}

func octagon(dl *imgui.DrawList, c imgui.Vec2, r float32, col uint32) {
	var pts []imgui.Vec2
	for i := 0; i < 8; i++ {
		a := math.Pi/8 + float64(i)*math.Pi/4
		pts = append(pts, imgui.Vec2{X: c.X + r*float32(math.Cos(a)), Y: c.Y + r*float32(math.Sin(a))})
	}
	dl.AddConvexPolyFilled(&pts[0], int32(len(pts)), col)
}

// dimension draws a measured distance between a and b (arrows pointing in
// from outside, with extension lines).
func dimension(dl *imgui.DrawList, a, b imgui.Vec2, size float32) {
	ext := 0.08 * size
	dl.AddLineArgs(imgui.Vec2{X: a.X, Y: a.Y - ext}, imgui.Vec2{X: a.X, Y: a.Y + ext/2}, picLine, 1)
	dl.AddLineArgs(imgui.Vec2{X: b.X, Y: b.Y - ext}, imgui.Vec2{X: b.X, Y: b.Y + ext/2}, picLine, 1)
	l := 0.15 * size
	dl.AddLineArgs(imgui.Vec2{X: a.X - l, Y: a.Y}, a, picLine, 1)
	dl.AddLineArgs(imgui.Vec2{X: b.X + l, Y: b.Y}, b, picLine, 1)
	arrowHead(dl, a, imgui.Vec2{X: a.X - l, Y: a.Y}, size)
	arrowHead(dl, b, imgui.Vec2{X: b.X + l, Y: b.Y}, size)
}

// arrowHead draws an arrow tip at tip, coming from from.
func arrowHead(dl *imgui.DrawList, tip, from imgui.Vec2, size float32) {
	dx, dy := tip.X-from.X, tip.Y-from.Y
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l == 0 {
		return
	}
	dx, dy = dx/l, dy/l
	h := 0.035 * size
	p1 := imgui.Vec2{X: tip.X - dx*h - dy*h/2, Y: tip.Y - dy*h + dx*h/2}
	p2 := imgui.Vec2{X: tip.X - dx*h + dy*h/2, Y: tip.Y - dy*h - dx*h/2}
	dl.AddTriangleFilled(tip, p1, p2, picLine)
}

// drawLayersCut draws a plated hole through a stack of layers in section
// (the annular ring on each layer), or a blind via for the via ratio.
func drawLayersCut(dl *imgui.DrawList, o imgui.Vec2, size float32, blind bool) {
	at := func(x, y float32) imgui.Vec2 { return imgui.Vec2{X: o.X + x*size, Y: o.Y + y*size} }
	ys := []float32{0.25, 0.4, 0.55, 0.7}
	dl.AddRectFilled(at(0.1, 0.25), at(0.9, 0.75), picBoard)
	for _, y := range ys {
		dl.AddRectFilled(at(0.1, y-0.03), at(0.9, y+0.03), picCopper)
	}
	bottom := float32(0.75)
	if blind {
		bottom = 0.43
	}
	dl.AddRectFilled(at(0.43, 0.2), at(0.57, bottom), picHole)
	dl.AddLineArgs(at(0.43, 0.2), at(0.43, bottom), picLayer, 3)
	dl.AddLineArgs(at(0.57, 0.2), at(0.57, bottom), picLayer, 3)
	if blind {
		dimension(dl, at(0.43, 0.88), at(0.57, 0.88), size)
		return
	}
	dimension(dl, at(0.3, 0.12), at(0.43, 0.12), size)
}

// drawPadShapes draws a square, a round and an octagon pad.
func drawPadShapes(dl *imgui.DrawList, at func(x, y float32) imgui.Vec2, size float32) {
	dl.AddRectFilled(at(0.1, 0.38), at(0.3, 0.62), picCopper)
	dl.AddCircleFilled(at(0.2, 0.5), 0.05*size, picHole)
	dl.AddCircleFilled(at(0.5, 0.5), 0.11*size, picCopper)
	dl.AddCircleFilled(at(0.5, 0.5), 0.05*size, picHole)
	octagon(dl, at(0.8, 0.5), 0.12*size, picCopper)
	dl.AddCircleFilled(at(0.8, 0.5), 0.05*size, picHole)
}

// drawStack draws the layer stack of the Layers tab: copper layers with
// their numbers, cores and prepreg between them, and the through via.
func drawStack(dl *imgui.DrawList, o imgui.Vec2, size float32, rows []rules.StackRow) {
	if len(rows) == 0 {
		return
	}
	at := func(x, y float32) imgui.Vec2 { return imgui.Vec2{X: o.X + x*size, Y: o.Y + y*size} }
	// Copper layers get 4% of the height each; the dielectrics share the
	// rest by thickness.
	ncu, diel := 0, 0.0
	for _, r := range rows {
		if r.Layer != 0 {
			ncu++
		} else {
			diel += math.Max(r.Thickness, 0.02)
		}
	}
	avail := 0.92 - float32(ncu)*0.04
	y := float32(0.04)
	for _, r := range rows {
		h := float32(0.04)
		if r.Layer == 0 && diel > 0 {
			h = float32(math.Max(r.Thickness, 0.02)/diel) * avail
		}
		top, bottom := at(0.22, y), at(0.95, y+h)
		switch r.Material {
		case "Copper":
			dl.AddRectFilled(top, bottom, picCopper)
			dl.AddRect(top, bottom, picLayer)
			dl.AddTextVec2(at(0.06, y), picText, itoa(r.Layer))
		case "Core":
			dl.AddRectFilled(top, bottom, picCore)
		default:
			dl.AddRectFilled(top, bottom, picPreg)
		}
		y += h
	}
	dl.AddRectFilled(at(0.28, 0.04), at(0.32, y), picLayer)
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
