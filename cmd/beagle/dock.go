package main

import (
	"fmt"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// The dock left of the canvas, where Eagle 9.6.1 puts its panels: the
// Sheets panel (a schematic), the Design Manager (a board, a schematic),
// the Inspector and the Selection Filter (also a footprint and a symbol).
// One panel shown has a header with its close
// and float buttons and its name (33 pixels, 217 gray); several are tabs
// in the order they were opened (31 pixels: the one shown 238 with its
// name and a 3 pixel line under it in the selection blue, the others 217
// with gray names), the first one shown when the window opens.

const (
	dockHeaderH = 33
	dockTabH    = 31
)

var (
	dockBlue     = rgb(6, 150, 215)
	dockTabGray  = rgb(217, 217, 217)
	dockBg       = rgb(238, 238, 238)
	dockTabLine  = rgb(160, 160, 160)
	dockTabText  = rgb(110, 110, 110)
	dockListLine = rgb(130, 135, 144)
	dockOddRow   = rgb(245, 245, 245)
)

// dockPanels are the panels the drawing's dock shows, in their order.
func (d *drawingTab) dockPanels() []string {
	ui := &editor.SharedSettings.UI
	var out []string
	sch := d.ed.Kind == editor.Schematic
	listed := false
	for _, p := range ui.Panels {
		listed = listed || p == "Sheets"
	}
	if sch && ui.SheetThumbnails && !listed {
		out = append(out, "Sheets") // settings whose panel list lacks it
	}
	lib := d.ed.Kind == editor.Library
	for _, p := range ui.Panels {
		switch {
		case p == "Sheets":
			if sch && ui.SheetThumbnails {
				out = append(out, p)
			}
			continue
		case p == "DesignManager" && lib:
			continue
		case lib && d.ed.LibObject == "":
			continue // the table of contents
		case lib && d.ed.Deviceset() != nil:
			continue // Eagle's device editor has no panels
		}
		out = append(out, p)
	}
	return out
}

// dockWidth is the dock's width as Eagle's (the schematic's 362, the
// board's 352, the library editor's 268).
func (d *drawingTab) dockWidth() float32 {
	switch d.ed.Kind {
	case editor.Board:
		return px(352)
	case editor.Library:
		return px(268)
	}
	return px(362)
}

var panelTitles = map[string]string{"Sheets": "Sheets", "DesignManager": "Design Manager", "Inspector": "Inspector",
	"SelectionFilter": "Selection Filter"}

// togglePanel is the View menu's panel items (and SET INSPECTOR TOGGLE).
func togglePanel(name string) {
	ui := &editor.SharedSettings.UI
	ui.ShowPanel(name, !ui.PanelShown(name))
}

// dockDraw draws the dock's panels in the region begun.
func (d *drawingTab) dockDraw() {
	ps := d.dockPanels()
	if len(ps) == 0 {
		return
	}
	active := ps[0]
	for _, p := range ps {
		if p == d.dockTab {
			active = p
		}
	}
	d.dockTab = active
	dl := imgui.WindowDrawList()
	o := imgui.CursorScreenPos()
	w := imgui.ContentRegionAvail().X
	var top float32
	if len(ps) == 1 {
		top = d.dockHeader(dl, o, w, active)
	} else {
		top = d.dockTabs(dl, o, w, ps)
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: o.Y + top})
	h := imgui.ContentRegionAvail().Y
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{})
	imgui.BeginChildStrV("##dock"+active, imgui.Vec2{X: w, Y: h}, imgui.ChildFlagsNone, imgui.WindowFlagsNoScrollbar)
	switch active {
	case "Sheets":
		d.sheetPanelList()
	case "SelectionFilter":
		d.selFilterPanel()
	case "Inspector":
		d.inspectorPanel()
	case "DesignManager":
		d.designManagerPanel()
	}
	imgui.EndChild()
	imgui.PopStyleVar()
}

// dockHeader draws one panel's header: close and float buttons and its
// name; it returns the header's height.
func (d *drawingTab) dockHeader(dl *imgui.DrawList, o imgui.Vec2, w float32, name string) float32 {
	hh := px(dockHeaderH)
	dl.AddRectFilled(o, imgui.Vec2{X: o.X + w, Y: o.Y + hh}, col(dockTabGray))
	cx, cy, r := o.X+px(10), o.Y+hh/2, px(4.5)
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(4), Y: o.Y})
	if imgui.InvisibleButton("##dockclose", imgui.Vec2{X: px(20), Y: hh}) {
		togglePanel(name)
		d.dockFloat = false
	}
	noteButton("button:Close "+panelTitles[name], imgui.ItemRectMin(), imgui.ItemRectMax())
	dl.AddLineArgs(imgui.Vec2{X: cx - r, Y: cy - r}, imgui.Vec2{X: cx + r, Y: cy + r}, sheetCloseCol, px(1.5))
	dl.AddLineArgs(imgui.Vec2{X: cx - r, Y: cy + r}, imgui.Vec2{X: cx + r, Y: cy - r}, sheetCloseCol, px(1.5))
	// The float button (an arrow up and right): the dock in a window of
	// its own, and back.
	fx := o.X + px(30)
	imgui.SetCursorScreenPos(imgui.Vec2{X: fx - px(6), Y: o.Y})
	if imgui.InvisibleButton("##dockfloat", imgui.Vec2{X: px(20), Y: hh}) {
		d.dockFloat = !d.dockFloat
	}
	noteButton("button:Float "+panelTitles[name], imgui.ItemRectMin(), imgui.ItemRectMax())
	dl.AddLineArgs(imgui.Vec2{X: fx - r, Y: cy + r}, imgui.Vec2{X: fx + r, Y: cy - r}, sheetCloseCol, px(1.5))
	dl.AddLineArgs(imgui.Vec2{X: fx - px(1), Y: cy - r}, imgui.Vec2{X: fx + r, Y: cy - r}, sheetCloseCol, px(1.5))
	dl.AddLineArgs(imgui.Vec2{X: fx + r, Y: cy - r}, imgui.Vec2{X: fx + r, Y: cy + px(1)}, sheetCloseCol, px(1.5))
	dl.AddTextVec2(imgui.Vec2{X: o.X + px(56), Y: cy - imgui.TextLineHeight()/2}, col(rgb(51, 51, 51)), panelTitles[name])
	return hh
}

// dockTabs draws the tabs of several panels; a click shows one. It
// returns the tab row's height.
func (d *drawingTab) dockTabs(dl *imgui.DrawList, o imgui.Vec2, w float32, ps []string) float32 {
	th := px(dockTabH)
	dl.AddRectFilled(o, imgui.Vec2{X: o.X + w, Y: o.Y + th}, col(dockBg))
	dl.AddLine(imgui.Vec2{X: o.X, Y: o.Y + th - px(1)}, imgui.Vec2{X: o.X + w, Y: o.Y + th - px(1)}, col(dockTabLine))
	x := o.X
	for _, p := range ps {
		title := panelTitles[p]
		tw := imgui.CalcTextSize(title).X + px(28)
		a, b := imgui.Vec2{X: x, Y: o.Y}, imgui.Vec2{X: x + tw, Y: o.Y + th}
		imgui.SetCursorScreenPos(a)
		if imgui.InvisibleButton("##docktab"+p, imgui.Vec2{X: tw, Y: th}) {
			d.dockTab = p
		}
		noteButton("tab:"+title, a, b)
		text := dockTabText
		if p == d.dockTab {
			dl.AddRectFilled(a, b, col(dockBg))
			dl.AddRectFilled(imgui.Vec2{X: a.X, Y: b.Y - px(3)}, b, col(dockBlue))
			text = dockBlue
		} else {
			dl.AddRectFilled(a, imgui.Vec2{X: b.X - px(2), Y: b.Y - px(2)}, col(dockTabGray))
		}
		dl.AddTextVec2(imgui.Vec2{X: a.X + px(14), Y: a.Y + (th-imgui.TextLineHeight())/2 - px(1)}, col(text), title)
		x += tw + px(1)
	}
	return th
}

// dockFloating draws the floated dock: a desktop window of its own beside
// the drawing's (closing it docks it again).
func (d *drawingTab) dockFloating() {
	if !d.dockFloat || len(d.dockPanels()) == 0 {
		return
	}
	imgui.SetNextWindowClass(separateWindow())
	if vp := d.a.viewports[tab(d)]; vp != nil {
		imgui.SetNextWindowPosV(imgui.Vec2{X: vp.Pos().X + px(40), Y: vp.Pos().Y + px(120)}, imgui.CondAppearing, imgui.Vec2{})
	}
	imgui.SetNextWindowSizeV(imgui.Vec2{X: d.dockWidth(), Y: px(760)}, imgui.CondAppearing)
	open := true
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{})
	title := panelTitles[d.dockPanels()[0]]
	shown := imgui.BeginV(title+"###dock"+fmt.Sprintf("%p", d), &open, imgui.WindowFlagsNoCollapse|imgui.WindowFlagsNoScrollbar|dialogWindowFlags())
	imgui.PopStyleVar()
	if shown {
		d.dockDraw()
	}
	imgui.End()
	if !open {
		d.dockFloat = false
	}
}

// listRow draws one row of a panel's list (Qt's item view): a 1 pixel
// inset, the selection blue under a selected row with white text, the
// odd rows shaded where asked; it reports a click (with Ctrl, Shift).
func listRow(id string, x, y, w, h float32, selected, shade bool, draw func(dl *imgui.DrawList, a imgui.Vec2, textCol uint32)) (clicked bool) {
	dl := imgui.WindowDrawList()
	a, b := imgui.Vec2{X: x, Y: y}, imgui.Vec2{X: x + w, Y: y + h}
	imgui.SetCursorScreenPos(a)
	clicked = imgui.InvisibleButton(id, imgui.Vec2{X: w, Y: h})
	text := col(rgb(0, 0, 0))
	switch {
	case selected:
		dl.AddRectFilled(a, b, col(dockBlue))
		text = col(rgb(255, 255, 255))
	case shade:
		dl.AddRectFilled(a, b, col(dockOddRow))
	}
	draw(dl, a, text)
	return clicked
}
