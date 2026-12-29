package main

import (
	"fmt"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"
)

// The Selection Filter panel as Eagle 9.6.1's: "Types" over a white list
// of the editor's kinds of objects, each with its icon (Beagle's own),
// the selectable ones selected (all at first); in a board and a footprint
// a splitter a third of the way down, then "Layers" over the layer sets
// (<All> and the DISPLAY aliases, 16 pixel rows) and the layers (their
// color swatch and name, 20 pixel rows shaded in turn); Reset at the
// bottom right. A click selects one row alone, Ctrl+click adds or drops a
// row, Shift+click a range; a layer set selects its layers alone; Reset
// selects everything.

// sfState is the panel's own state: the rows last clicked (Shift's
// anchors) and the layer set chosen.
type sfState struct {
	typeAnchor, layerAnchor int
	set                     string // the layer set last chosen ("<All>")
}

func (d *drawingTab) selFilterPanel() {
	e := d.ed
	o := imgui.CursorScreenPos()
	w := imgui.ContentRegionAvail().X
	h := imgui.ContentRegionAvail().Y
	dl := imgui.WindowDrawList()
	dl.AddRectFilled(o, imgui.Vec2{X: o.X + w, Y: o.Y + h}, col(dockBg))
	label := func(y float32, s string) {
		dl.AddTextVec2(imgui.Vec2{X: o.X + px(1), Y: o.Y + y}, col(rgb(0, 0, 0)), s)
	}
	resetTop := h - px(27)
	typesEnd := resetTop - px(2)
	layers := e.SelectHasLayers()
	if layers {
		typesEnd = px(float32(int(float64(h) * 0.336)))
	}
	label(px(2), "Types")
	types := e.SelectTypes()
	panelScrollList("##sftypes", o, px(22), typesEnd, w, len(types), px(20), func(i int, x, y, rw float32) {
		t := types[i]
		on := e.TypeSelectable(t)
		if listRow("##sft"+t, x, y, rw, px(20), on, false, func(dl *imgui.DrawList, a imgui.Vec2, tc uint32) {
			selectTypeIcon(dl, t, imgui.Vec2{X: a.X + px(3), Y: a.Y + px(2)}, px(16), on)
			dl.AddTextVec2(imgui.Vec2{X: a.X + px(24), Y: a.Y + (px(20)-imgui.TextLineHeight())/2}, tc, t)
		}) {
			d.sfClick(i, len(types), &d.sf.typeAnchor, func(k int) bool { return e.TypeSelectable(types[k]) },
				func(k int, v bool) { e.SetTypeSelectable(types[k], v) })
		}
		noteItem(fmt.Sprintf("sftype:%s:%v", t, on))
	})
	if layers {
		dl.AddRectFilled(imgui.Vec2{X: o.X, Y: o.Y + typesEnd}, imgui.Vec2{X: o.X + w, Y: o.Y + typesEnd + px(5)}, col(dockListLine))
		ly := typesEnd + px(5)
		label(ly, "Layers")
		setsTop := ly + px(20)
		setsEnd := setsTop + (resetTop-px(4)-setsTop)*0.254
		sets := append([]string{"<All>"}, wrapSets(e.LayerSets())...)
		panelScrollList("##sfsets", o, setsTop, setsEnd, w, len(sets), px(16), func(i int, x, y, rw float32) {
			s := sets[i]
			if listRow("##sfs"+s, x, y, rw, px(16), d.sf.set == s, false, func(dl *imgui.DrawList, a imgui.Vec2, tc uint32) {
				dl.AddTextVec2(imgui.Vec2{X: a.X + px(2), Y: a.Y + (px(16)-imgui.TextLineHeight())/2}, tc, s)
			}) {
				d.sf.set = s
				if s == "<All>" {
					e.SelectLayerSet("")
				} else {
					e.SelectLayerSet(strings.TrimSuffix(strings.TrimPrefix(s, "<"), ">"))
				}
			}
			noteItem("sfset:" + s)
		})
		ls := e.SelectLayers()
		panelScrollList("##sflayers", o, setsEnd+px(2), resetTop-px(4), w, len(ls), px(20), func(i int, x, y, rw float32) {
			n := ls[i].Number
			on := e.LayerSelectable(n)
			name := fmt.Sprintf("%d %s", n, ls[i].Name)
			if listRow(fmt.Sprintf("##sfl%d", n), x, y, rw, px(20), on, i%2 == 1, func(dl *imgui.DrawList, a imgui.Vec2, tc uint32) {
				d.panelLayerSwatch(dl, imgui.Vec2{X: a.X + px(3), Y: a.Y + px(3)}, px(14), n)
				dl.AddTextVec2(imgui.Vec2{X: a.X + px(22), Y: a.Y + (px(20)-imgui.TextLineHeight())/2}, tc, name)
			}) {
				d.sf.set = ""
				d.sfClick(i, len(ls), &d.sf.layerAnchor, func(k int) bool { return e.LayerSelectable(ls[k].Number) },
					func(k int, v bool) { e.SetLayerSelectable(ls[k].Number, v) })
			}
			noteItem(fmt.Sprintf("sflayer:%d:%v", n, on))
		})
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + w - px(50), Y: o.Y + resetTop})
	if dialogButton("Reset", imgui.Vec2{X: px(49), Y: px(26)}) {
		e.ResetSelectFilter()
		d.sf.set = ""
	}
}

// panelScrollList draws a framed white list from y0 to y1 below o (Qt's
// list view: a 1 pixel frame, rows from 2 inside it) that scrolls when its
// rows do not fit; row draws row i at x, y, w wide.
func panelScrollList(id string, o imgui.Vec2, y0, y1, w float32, n int, rowH float32, row func(i int, x, y, w float32)) {
	dl := imgui.WindowDrawList()
	a, b := imgui.Vec2{X: o.X, Y: o.Y + y0}, imgui.Vec2{X: o.X + w, Y: o.Y + y1}
	dl.AddRectFilled(a, b, col(rgb(255, 255, 255)))
	dl.AddRect(a, b, col(dockListLine))
	imgui.SetCursorScreenPos(imgui.Vec2{X: a.X + px(1), Y: a.Y + px(1)})
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.BeginChildStrV(id, imgui.Vec2{X: w - px(2), Y: y1 - y0 - px(2)}, imgui.ChildFlagsNone, 0)
	lo := imgui.CursorScreenPos()
	lw := imgui.ContentRegionAvail().X
	for i := 0; i < n; i++ {
		row(i, lo.X+px(1), lo.Y+px(1)+float32(i)*rowH, lw-px(2))
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: lo.X, Y: lo.Y + px(2) + float32(n)*rowH})
	imgui.Dummy(imgui.Vec2{X: 1, Y: 1})
	imgui.EndChild()
	imgui.PopStyleColor()
}

// wrapSets writes the layer sets as Eagle lists them: <name>.
func wrapSets(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "<" + n + ">"
	}
	return out
}

// sfClick applies a click on row i of n to a list whose rows are on or
// off: alone, Ctrl toggles it, Shift selects from the anchor to it.
func (d *drawingTab) sfClick(i, n int, anchor *int, on func(int) bool, set func(int, bool)) {
	io := imgui.CurrentIO()
	switch {
	case io.KeyCtrl():
		set(i, !on(i))
		*anchor = i
	case io.KeyShift():
		a, b := min(*anchor, i), max(*anchor, i)
		for k := 0; k < n; k++ {
			set(k, k >= a && k <= b)
		}
	default:
		for k := 0; k < n; k++ {
			set(k, k == i)
		}
		*anchor = i
	}
}

// panelLayerSwatch draws a layer's color square, its fill pattern where it
// has one.
func (d *drawingTab) panelLayerSwatch(dl *imgui.DrawList, a imgui.Vec2, s float32, n int) {
	b := imgui.Vec2{X: a.X + s, Y: a.Y + s}
	if info, ok := d.canvas.Layers[n]; ok && info.Fill != 1 {
		drawFillIn(dl, a, b, info.Fill, imgui.ColorU32Vec4(imgui.Vec4{W: 1}), d.layerColor(n))
		return
	}
	dl.AddRectFilled(a, b, d.layerColor(n))
}

// selectTypeIcon draws a Selection Filter type's icon (Beagle's own small
// drawings: blue strokes, green for signals); white on a selected row.
func selectTypeIcon(dl *imgui.DrawList, t string, o imgui.Vec2, s float32, selected bool) {
	p := painter{dl: dl, o: o, s: s, line: max(1, s/10)}
	blue, green, gray := icBlue, icGreen, icGray
	if selected {
		blue, gray = icLight, icLight
	}
	switch t {
	case "Airwire":
		p.poly(gray, false, 0.05, 0.5, 0.95, 0.5)
		p.circle(green, 0.12, 0.5, 0.1, true)
		p.circle(green, 0.88, 0.5, 0.1, true)
	case "Attribute":
		p.poly(blue, true, 0.1, 0.35, 0.45, 0.05, 0.95, 0.55, 0.6, 0.9)
		p.circle(blue, 0.42, 0.32, 0.07, true)
	case "Circle":
		p.circle(blue, 0.5, 0.5, 0.42, true)
	case "Device", "Part", "Module Instance":
		p.fill(blue, 0.2, 0.2, 0.8, 0.2, 0.8, 0.8, 0.2, 0.8)
		for _, y := range []float32{0.3, 0.5, 0.7} {
			p.poly(blue, false, 0.02, y, 0.2, y)
			p.poly(blue, false, 0.8, y, 0.98, y)
		}
	case "Dimension":
		p.poly(blue, false, 0.1, 0.1, 0.1, 0.9)
		p.poly(blue, false, 0.9, 0.1, 0.9, 0.9)
		p.poly(blue, false, 0.15, 0.5, 0.85, 0.5)
		p.fill(blue, 0.12, 0.5, 0.3, 0.38, 0.3, 0.62)
		p.fill(blue, 0.88, 0.5, 0.7, 0.38, 0.7, 0.62)
	case "Frame":
		p.poly(blue, true, 0.08, 0.08, 0.92, 0.08, 0.92, 0.92, 0.08, 0.92)
		p.poly(blue, true, 0.22, 0.22, 0.78, 0.22, 0.78, 0.78, 0.22, 0.78)
	case "Group":
		for i := float32(0); i < 4; i++ {
			x := 0.1 + i*0.22
			p.poly(blue, false, x, 0.1, x+0.12, 0.1)
			p.poly(blue, false, x, 0.9, x+0.12, 0.9)
			p.poly(blue, false, 0.1, x, 0.1, x+0.12)
			p.poly(blue, false, 0.9, x, 0.9, x+0.12)
		}
	case "Hole":
		p.circle(blue, 0.5, 0.5, 0.4, false)
		p.circle(gray, 0.5, 0.5, 0.22, true)
	case "Line":
		p.poly(blue, false, 0.1, 0.9, 0.9, 0.1)
	case "Polygon Edge":
		p.fill(blue, 0.5, 0.08, 0.92, 0.4, 0.75, 0.92, 0.25, 0.92, 0.08, 0.4)
	case "Rectangle":
		p.fill(blue, 0.15, 0.1, 0.85, 0.1, 0.85, 0.9, 0.15, 0.9)
	case "Spline":
		p.poly(blue, false, 0.08, 0.9, 0.2, 0.5, 0.4, 0.2, 0.6, 0.15, 0.8, 0.35, 0.92, 0.6)
	case "Text":
		p.poly(blue, false, 0.15, 0.92, 0.5, 0.08, 0.85, 0.92)
		p.poly(blue, false, 0.3, 0.6, 0.7, 0.6)
	case "Via":
		p.circle(green, 0.5, 0.5, 0.36, false)
		p.circle(green, 0.5, 0.5, 0.16, true)
	case "Wire", "Bus Wire":
		c := green
		if t == "Bus Wire" {
			c = blue
			p.line *= 2
		}
		p.poly(c, false, 0.08, 0.85, 0.45, 0.85, 0.92, 0.15)
	case "Junction":
		p.poly(green, false, 0.05, 0.5, 0.95, 0.5)
		p.poly(green, false, 0.5, 0.5, 0.5, 0.95)
		p.circle(green, 0.5, 0.5, 0.16, true)
	case "Label":
		p.poly(blue, true, 0.05, 0.25, 0.75, 0.25, 0.95, 0.5, 0.75, 0.75, 0.05, 0.75)
	case "Pad":
		p.fill(green, 0.3, 0.05, 0.7, 0.05, 0.95, 0.3, 0.95, 0.7, 0.7, 0.95, 0.3, 0.95, 0.05, 0.7, 0.05, 0.3)
		p.circle(gray, 0.5, 0.5, 0.18, true)
	case "Smd":
		p.fill(green, 0.25, 0.1, 0.75, 0.1, 0.75, 0.9, 0.25, 0.9)
	case "Pin":
		p.poly(blue, false, 0.05, 0.5, 0.75, 0.5)
		p.circle(green, 0.82, 0.5, 0.12, false)
	}
}
