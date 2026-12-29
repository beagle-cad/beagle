package main

import (
	"github.com/AllenDang/cimgui-go/imgui"
)

// An editor window laid out as Eagle 9.6.1's (in pixels at 96 DPI): the menu
// bar 36 high, the action and parameter toolbars 40 each, then the
// palette, 70 wide, from there down to the status bar (25), and right of
// it the command line's row (34) over the canvas with its scroll bars
// (16). Nothing has a margin: the bars touch the window's edges.
const (
	menuBarH     = 36
	toolbarRowH  = 40
	paletteW     = 70
	cmdRowH      = 34
	statusBarH   = 25
	scrollbarW   = 16
	toolbarGripW = 17 // the grip at a toolbar's left, before its first button
)

// Eagle's bars' grays.
var (
	menuBarBg   = rgb(204, 204, 204)
	menuBarRule = rgb(187, 187, 187)
	barBg       = rgb(238, 238, 238) // the window's own gray
)

// pushEditorWindowStyle is the style an editor window begins with: no
// padding or border (Eagle's bars reach its edges) and the menu bar 36
// high (imgui takes its height from the frame padding at Begin) in
// Eagle's gray.
func pushEditorWindowStyle() {
	fp := imgui.CurrentStyle().FramePadding()
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{})
	imgui.PushStyleVarFloat(imgui.StyleVarWindowBorderSize, 0)
	imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: (px(menuBarH) - imgui.FontSize()) / 2})
	imgui.PushStyleColorVec4(imgui.ColMenuBarBg, menuBarBg)
	imgui.PushStyleColorVec4(imgui.ColBorder, menuBarRule)
}

func popEditorWindowStyle() {
	imgui.PopStyleColorV(2)
	imgui.PopStyleVarV(3)
}

// editorMenuBar is the window's menu bar: its texts centred in Eagle's 36
// pixels, the rule under it Eagle's.
func (d *drawingTab) editorMenuBar(a *app) {
	fp := imgui.CurrentStyle().FramePadding()
	imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: (px(menuBarH) - imgui.FontSize()) / 2})
	ok := imgui.BeginMenuBar()
	imgui.PopStyleVar()
	if !ok {
		return
	}
	menuBarItems(func() { drawMenus(a, d, d.windowMenus()) })
	imgui.EndMenuBar()
	p, w := imgui.WindowPos(), imgui.WindowWidth()
	y := p.Y + px(menuBarH) - 1
	dl := windowDrawList()
	dl.AddRectFilled(imgui.Vec2{X: p.X, Y: y}, imgui.Vec2{X: p.X + w, Y: y + 1}, col(menuBarRule))
	dl.PopClipRect()
}

// inMenuBar is set while a menu bar's menus are drawn (beginMenuV notes
// their labels as Eagle's items).
var inMenuBar bool

// menuBarItems draws a 36 pixel menu bar's menus (beginMenuV).
func menuBarItems(f func()) {
	inMenuBar = true
	f()
	inMenuBar = false
}

// windowDrawList is the window's draw list clipped to the whole window
// (its content's clip starts below imgui's menu bar rule, which the bars
// cover); the caller pops the clip rect.
func windowDrawList() *imgui.DrawList {
	dl := imgui.WindowDrawList()
	p := imgui.WindowPos()
	dl.PushClipRectV(p, p.Add(imgui.WindowSize()), false)
	return dl
}

// toolbarStyle is one of Eagle's toolbar rows: its fill, the rules at its
// bottom (top down), the color of its grip and separators and its
// buttons' width beyond the icon.
type toolbarStyle struct {
	bg, line imgui.Vec4
	bottom   []imgui.Vec4
	margin   float32
}

var (
	// The action toolbar: 217 gray over a 153 and a 238 rule.
	actionRow = toolbarStyle{bg: rgb(217, 217, 217), line: rgb(187, 187, 187),
		bottom: []imgui.Vec4{rgb(153, 153, 153), rgb(238, 238, 238)}, margin: 15}
	// The parameter toolbar: 238 over a 217 rule.
	paramRow = toolbarStyle{bg: rgb(238, 238, 238), line: rgb(204, 204, 204),
		bottom: []imgui.Vec4{rgb(217, 217, 217)}, margin: 13}
)

// curToolbar is the row being drawn (its separators' color).
var curToolbar = actionRow

// toolbarRow draws a toolbar row across the window, its grip (two lines
// at 7 and 11, 30 high) and, from 17 in and 2 down, what f draws there,
// without spacing between the items.
func toolbarRow(st toolbarStyle, f func()) {
	p := imgui.CursorScreenPos()
	p.X = imgui.WindowPos().X
	w, h := imgui.WindowWidth(), px(toolbarRowH)
	dl := windowDrawList()
	dl.AddRectFilled(p, imgui.Vec2{X: p.X + w, Y: p.Y + h}, col(st.bg))
	for i, c := range st.bottom {
		y := p.Y + h - float32(len(st.bottom)-i)
		dl.AddRectFilled(imgui.Vec2{X: p.X, Y: y}, imgui.Vec2{X: p.X + w, Y: y + 1}, col(c))
	}
	for _, x := range []float32{7, 11} {
		dl.AddRectFilled(imgui.Vec2{X: p.X + px(x), Y: p.Y + px(5)}, imgui.Vec2{X: p.X + px(x) + 1, Y: p.Y + px(35)}, col(st.line))
	}
	dl.PopClipRect()
	curToolbar, tbFrames, tbLast = st, false, ""
	imgui.SetCursorScreenPos(imgui.Vec2{X: p.X + px(toolbarGripW), Y: p.Y + px(2)})
	imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{})
	f()
	imgui.PopStyleVar()
	imgui.NewLine() // else the next row's first item joins this line
	imgui.SetCursorScreenPos(imgui.Vec2{X: p.X, Y: p.Y + h})
}

// toolbarSeparator is a toolbar's separator: 9 wide, a line in its middle
// as high as the buttons.
func toolbarSeparator() {
	p := imgui.CursorScreenPos()
	x := p.X + px(4)
	imgui.WindowDrawList().AddRectFilled(imgui.Vec2{X: x, Y: p.Y}, imgui.Vec2{X: x + 1, Y: p.Y + toolbarButtonH()}, col(curToolbar.line))
	imgui.Dummy(imgui.Vec2{X: px(9), Y: toolbarButtonH()})
	imgui.SameLine()
}

// toolbarButtonW and toolbarButtonH are a toolbar button's size: 35 by 36
// at Eagle's default icon size (20), 33 wide in the parameter toolbar.
func toolbarButtonW() float32 { return iconSize() + px(curToolbar.margin) }
func toolbarButtonH() float32 { return iconSize() + px(16) }

// toolbarFrames lowers the next items of a toolbar row from the buttons'
// top to where Eagle's 26 pixel combo boxes are (centred in the row);
// toolbarButtons puts them back.
func toolbarFrames()  { toolbarAt(true) }
func toolbarButtons() { toolbarAt(false) }

// tbFrames is whether the row's items are at the frames' height now.
var tbFrames bool

// toolbarAt goes on at the height of frames or of buttons.
func toolbarAt(frames bool) {
	if frames == tbFrames {
		return
	}
	tbFrames = frames
	if frames {
		toolbarMove(px(5))
	} else {
		toolbarMove(-px(5))
	}
}

// tbNext and tbNextV go on along a toolbar row (SameLine) with the next
// item a frame (a combo, a field, a label, a check box) or an icon
// button; tbNextV with that much space before it.
func tbNext(frames bool) { tbNextV(frames, px(6)) }

func tbNextV(frames bool, spacing float32) {
	imgui.SameLineV(0, spacing)
	toolbarAt(frames)
}

// tbLast is the kind of the row's last group: "frame" (labels and their
// fields), "icon" (icon check boxes) or none after a separator.
var tbLast string

// tbKind starts an item of a kind: Eagle's parameter toolbar has a
// separator wherever it goes from fields to icons or back.
func tbKind(kind string) {
	if tbLast != "" && tbLast != kind {
		tbSep()
	}
	tbLast = kind
}

// tbSep is a separator in the row (Eagle's between the groups of icons).
func tbSep() {
	if tbLast == "" {
		return
	}
	imgui.SameLineV(0, 0)
	toolbarAt(false)
	toolbarSeparator()
	tbLast = ""
}

// tbLabel is a parameter's label as Eagle's: 7 after what is before it,
// the next item 12 after its text.
func tbLabel(label string) {
	tbKind("frame")
	tbNextV(true, px(7))
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted(label)
	tbNextV(true, px(12))
}

// toolbarMove goes on along the row dy lower, on a line of its own (the
// items after it stay there: imgui keeps a line's items at its top).
func toolbarMove(dy float32) {
	p := imgui.CursorScreenPos()
	imgui.NewLine()
	imgui.SetCursorScreenPos(imgui.Vec2{X: p.X, Y: p.Y + dy})
}

// palettePanel is Eagle's command palette's toolbar: 70 wide from the
// command line's row to the status bar, ruled at its top and sides, its
// grip (two lines across, 7 and 11 down) and the buttons from 2 in and
// 17 down.
func (d *drawingTab) palettePanel(h float32) {
	p := imgui.CursorScreenPos()
	w := px(paletteW)
	dl := imgui.WindowDrawList()
	rule := col(rgb(217, 217, 217))
	dl.AddRectFilled(p, imgui.Vec2{X: p.X + w, Y: p.Y + 1}, rule)
	dl.AddRectFilled(p, imgui.Vec2{X: p.X + 1, Y: p.Y + h}, rule)
	dl.AddRectFilled(imgui.Vec2{X: p.X + w - 1, Y: p.Y}, imgui.Vec2{X: p.X + w, Y: p.Y + h}, rule)
	for _, y := range []float32{7, 11} {
		dl.AddRectFilled(imgui.Vec2{X: p.X + px(9), Y: p.Y + px(y)}, imgui.Vec2{X: p.X + px(61), Y: p.Y + px(y) + 1}, col(rgb(204, 204, 204)))
	}
	imgui.BeginChildStrV("cmds", imgui.Vec2{X: w, Y: h}, 0, imgui.WindowFlagsNoScrollbar|imgui.WindowFlagsNoScrollWithMouse)
	imgui.SetCursorScreenPos(imgui.Vec2{X: p.X + px(2), Y: p.Y + px(17)})
	imgui.BeginGroup()
	d.commandToolbar()
	imgui.EndGroup()
	imgui.EndChild()
}
