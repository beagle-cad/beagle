package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// Each drawing (and the CAM processor and text editor) has a top-level
// window of its own, as in Eagle: the main window is the Control Panel,
// and a schematic and its board can be placed side by side.

// setupWindows makes windows outside the main one real desktop windows
// with the system's title bar and their own task bar entries.
func setupWindows() {
	io := imgui.CurrentIO()
	io.SetConfigViewportsNoDecoration(false)
	io.SetConfigViewportsNoDefaultParent(true)
	io.SetConfigViewportsNoTaskBarIcon(false)
	// Windows move only by their title bars: a drag on the canvas (an
	// image, not a control) would otherwise move the drawing's window.
	io.SetConfigWindowsMoveFromTitleBarOnly(true)
}

// separateWindow keeps a window in a desktop window of its own even when
// it overlaps the main window.
var separateWindow = func() *imgui.WindowClass {
	c := imgui.NewWindowClass()
	c.SetViewportFlagsOverrideSet(imgui.ViewportFlagsNoAutoMerge)
	return c
}

// placeWindow positions a new window: cascaded from the main window's
// corner, like Eagle opens its editor windows.
func (a *app) placeWindow(t tab) {
	imgui.SetNextWindowClass(separateWindow())
	if _, ok := a.winNo[t]; ok {
		return
	}
	if r, ok := a.inherit[t]; ok {
		// A window taking another's place (EDIT name.dbl;): its number,
		// place and size.
		delete(a.inherit, t)
		a.winNo[t] = r.no
		imgui.SetNextWindowPosV(r.pos, imgui.CondAlways, imgui.Vec2{})
		imgui.SetNextWindowSizeV(r.size, imgui.CondAlways)
		return
	}
	a.lastWinNo++
	a.winNo[t] = a.lastWinNo
	vp := imgui.MainViewport()
	off := float32(40 * ((a.lastWinNo - 1) % 8))
	pos := imgui.Vec2{X: vp.Pos().X + 60 + off, Y: vp.Pos().Y + 60 + off}
	// An editor window's first size: the one size for all windows that
	// older settings files hold (Settings.Window), the main window's when
	// -w or -h gave it, else 1400 x 900.
	size := imgui.Vec2{X: px(1400), Y: px(900)}
	if g := editor.SharedSettings.Window; g.W > 0 && g.H > 0 {
		size = imgui.Vec2{X: float32(g.W), Y: float32(g.H)}
	} else if s := vp.Size(); a.sized && s.X > 0 && s.Y > 0 && !a.single {
		size = s
	}
	switch windowKind(t) {
	case "cam":
		size = dialogSize(816, 729) // Eagle's CAM Processor, 816 x 729 on the screen
	case "txt":
		size = imgui.Vec2{X: px(515), Y: px(538)} // Eagle's text editor
	}
	if g := editor.SharedSettings.Windows[windowKind(t)]; g.W > 0 && g.H > 0 && !a.single {
		// The size the last window of its kind had, as Eagle keeps.
		size = imgui.Vec2{X: float32(g.W), Y: float32(g.H)}
	}
	if a.single {
		// Everything inside the main window: fit there.
		size = imgui.Vec2{X: min(size.X, vp.Size().X-pos.X+vp.Pos().X-10), Y: min(size.Y, vp.Size().Y-pos.Y+vp.Pos().Y-10)}
	}
	if a.single && a.lastWinNo > 1 && a.frameNo < 5 {
		// Scripted runs (one desktop window): later windows go aside so
		// that the first drawing stays uncovered.
		pos.X = vp.Pos().X + vp.Size().X - 60
	}
	imgui.SetNextWindowPosV(pos, imgui.CondAlways, imgui.Vec2{})
	imgui.SetNextWindowSizeV(size, imgui.CondAlways)
}

// inheritedWindow is the number, place and size a new window takes over
// from the one it replaces.
type inheritedWindow struct {
	no        int
	pos, size imgui.Vec2
}

// windowKind names a window's kind for its kept size (Settings.Windows).
func windowKind(t tab) string {
	switch x := t.(type) {
	case *drawingTab:
		return map[editor.DrawingKind]string{editor.Schematic: "sch", editor.Board: "brd", editor.Library: "lbr"}[x.ed.Kind]
	case *textTab:
		return "txt"
	case *camTab:
		return "cam"
	case *helpTab:
		return "help"
	}
	return "other"
}

// windowTitle is the title of a window: "1 Schematic - path" for drawings,
// numbered in the order they were opened.
func (a *app) windowTitle(t tab) string {
	d, ok := t.(*drawingTab)
	if !ok {
		return t.title()
	}
	kind := map[editor.DrawingKind]string{editor.Schematic: "Schematic", editor.Board: "Board", editor.Library: "Library"}[d.ed.Kind]
	p := d.title()
	if d.ed.Path != "" {
		p = filepath.Clean(d.ed.Path)
	}
	if b := d.ed.Block; b != nil {
		// Eagle: "1 Design Block Board - path.dbl".
		kind = "Design Block " + kind
		if b.Path != "" {
			p = filepath.Clean(b.Path)
		}
	}
	if j := d.autoJob; j != nil && !j.hidden && j.job.Started() {
		// Eagle shows the router's progress in the title: "1 (36%) Board".
		_, pct := j.progress()
		return fmt.Sprintf("%d (%.0f%%) %s - %s", a.winNo[t], pct, kind, p)
	}
	if d.ed.Kind == editor.Library {
		// Eagle's library window shows the file and the object edited:
		// "1 C:\lib\x.lbr (R0805.fpt)" (a package as .fpt).
		if d.ed.LibObject != "" {
			ext := map[string]string{"package": ".fpt", "symbol": ".sym", "deviceset": ".dev"}[d.ed.LibKind]
			return fmt.Sprintf("%d %s (%s%s)", a.winNo[t], p, d.ed.LibObject, ext)
		}
		return fmt.Sprintf("%d %s", a.winNo[t], p)
	}
	return fmt.Sprintf("%d %s - %s", a.winNo[t], kind, p)
}

// uiFontSize is the size of the user interface font in pixels: Windows'
// 9 point UI font, as Eagle's Qt interface uses.
const uiFontSize = 16

// uiFaces are the bold, italic and bold italic faces of the font (nil
// when missing).
var uiFaces [3]*imgui.Font

// uiFace is the face for bold and italic text (nil: the default font).
func uiFace(bold, italic bool) *imgui.Font {
	switch {
	case bold && italic:
		return uiFaces[2]
	case bold:
		return uiFaces[0]
	case italic:
		return uiFaces[1]
	}
	return nil
}

// setupFont uses the system's user interface font (Segoe UI on Windows),
// read from the installed fonts at run time. Without it imgui's built-in
// font stays.
func setupFont() {
	dir := os.Getenv("WINDIR")
	if dir == "" {
		return
	}
	p := filepath.Join(dir, "Fonts", "segoeui.ttf")
	if _, err := os.Stat(p); err != nil {
		return
	}
	io := imgui.CurrentIO()
	if f := io.Fonts().AddFontFromFileTTFV(p, px(uiFontSize), uiFontConfig(), nil); f != nil {
		io.SetFontDefault(f)
	}
	// Bold and italic faces for HTML text (ULP dialogs).
	for i, name := range []string{"segoeuib.ttf", "segoeuii.ttf", "segoeuiz.ttf"} {
		fp := filepath.Join(dir, "Fonts", name)
		if _, err := os.Stat(fp); err == nil {
			uiFaces[i] = io.Fonts().AddFontFromFileTTFV(fp, px(uiFontSize), uiFontConfig(), nil)
		}
	}
}

// uiFontConfig rasterizes the user interface font closer to how Windows
// draws Eagle's (ClearType): glyphs on whole pixels, not oversampled, and
// darker, as ClearType's contrast makes them. (imgui draws text in gray
// levels only; the colour fringes of ClearType are not imitated.)
func uiFontConfig() *imgui.FontConfig {
	c := imgui.NewFontConfig()
	c.SetOversampleH(fontOversample)
	c.SetOversampleV(1)
	c.SetPixelSnapH(true)
	c.SetRasterizerMultiply(fontMultiply)
	return c
}

var fontOversample, fontMultiply = 1, float32(1.3)

func init() {
	// For comparing renderings: BEAGLE_FONT="oversample multiply".
	if v := os.Getenv("BEAGLE_FONT"); v != "" {
		var o int
		var m float32
		if n, _ := fmt.Sscan(v, &o, &m); n == 2 {
			fontOversample, fontMultiply = o, m
		}
	}
}

// qtStyle colors imgui's widgets like the Qt widgets of Eagle on Windows:
// light gray windows and buttons, white fields, pale blue selections.
func qtStyle() {
	st := imgui.CurrentStyle()
	st.SetFrameBorderSize(1)
	st.SetFrameRounding(2)
	// Qt's fields: 24 pixels high (rows 30 apart), the text inset.
	st.SetFramePadding(imgui.Vec2{X: 7, Y: 4})
	// Qt's dialog layouts on Windows: 11 pixel margins, 6 between rows
	// and columns (Eagle's form rows are 30 apart).
	st.SetWindowPadding(imgui.Vec2{X: 11, Y: 11})
	st.SetItemSpacing(imgui.Vec2{X: 6, Y: 6})
	editorPadding, editorItemSpacing = imgui.Vec2{X: px(8), Y: px(8)}, imgui.Vec2{X: px(8), Y: px(4)}
	// Qt's tabs: square, gray, the selected one the page's color and
	// underlined (beginTabItem).
	st.SetTabRounding(0)
	st.SetTabBarOverlineSize(0)
	st.SetPopupBorderSize(1)
	st.SetGrabRounding(2)
	cols := st.Colors()
	defer func() { st.SetColors(&cols) }()
	c := func(i imgui.Col, r, g, b, a float32) { cols[i] = imgui.Vec4{X: r, Y: g, Z: b, W: a} }
	c(imgui.ColText, 0, 0, 0, 1)
	c(imgui.ColWindowBg, 238.0/255, 238.0/255, 238.0/255, 1)
	c(imgui.ColChildBg, 0, 0, 0, 0)
	c(imgui.ColPopupBg, 0.98, 0.98, 0.98, 1)
	c(imgui.ColMenuBarBg, 0.94, 0.94, 0.94, 1)
	// Eagle's field frames are 153 gray, its buttons' 128.
	c(imgui.ColBorder, 0.6, 0.6, 0.6, 1)
	c(imgui.ColFrameBg, 1, 1, 1, 1)
	c(imgui.ColFrameBgHovered, 0.97, 0.98, 1, 1)
	c(imgui.ColFrameBgActive, 1, 1, 1, 1)
	c(imgui.ColButton, 1, 1, 1, 1) // Eagle's buttons are white
	c(imgui.ColButtonHovered, 0.9, 0.94, 0.99, 1)
	c(imgui.ColButtonActive, 0.8, 0.88, 0.97, 1)
	c(imgui.ColHeader, 0.8, 0.88, 0.97, 1)
	c(imgui.ColHeaderHovered, 0.88, 0.93, 0.99, 1)
	c(imgui.ColHeaderActive, 0.75, 0.85, 0.97, 1)
	c(imgui.ColCheckMark, 0.1, 0.45, 0.85, 1)
	c(imgui.ColTitleBg, 0.94, 0.94, 0.94, 1)
	c(imgui.ColTitleBgActive, 0.9, 0.9, 0.9, 1)
	c(imgui.ColScrollbarBg, 0.94, 0.94, 0.94, 1)
	c(imgui.ColTableHeaderBg, 0.96, 0.96, 0.96, 1)
	c(imgui.ColTableRowBgAlt, 0.97, 0.97, 0.97, 1)
	c(imgui.ColTab, 0.85, 0.85, 0.85, 1)
	c(imgui.ColTabHovered, 0.9, 0.93, 0.97, 1)
	c(imgui.ColTabSelected, 0.94, 0.94, 0.94, 1)
	c(imgui.ColTabDimmed, 0.85, 0.85, 0.85, 1)
	c(imgui.ColTabDimmedSelected, 0.94, 0.94, 0.94, 1)
	// Eagle's modal dialogs leave the windows under them as they are
	// (disabled, not dimmed).
	c(imgui.ColModalWindowDimBg, 0, 0, 0, 0)
	// The focused field's frame: Qt's focus blue.
	c(imgui.ColNavCursor, 0, 120.0/255, 215.0/255, 1)
}

// dialogClass makes a dialog a desktop window of its own. It is owned by
// the window it belongs to (syncDialogWindows), as Eagle's are: always
// above that window, so a question is never hidden behind its editor,
// but not above other programs.
var dialogClass = func() *imgui.WindowClass {
	c := imgui.NewWindowClass()
	c.SetViewportFlagsOverrideSet(imgui.ViewportFlagsNoAutoMerge | imgui.ViewportFlagsNoTaskBarIcon)
	// The system's title bar, as Eagle's dialogs have (imgui leaves a
	// popup's desktop window without one); imgui's own is left out
	// (beginModalOn).
	c.SetViewportFlagsOverrideClear(imgui.ViewportFlagsNoDecoration)
	return c
}

// popupClass makes a dropdown, menu or popup that reaches outside its
// window a desktop window of its own on top of everything, so that one
// opened in a dialog is not underneath it, without a frame or title bar,
// never activated: Eagle's (Qt's) are topmost tool windows without an
// owner. They close when Beagle loses the focus.
var popupClass = func() *imgui.WindowClass {
	c := imgui.NewWindowClass()
	c.SetViewportFlagsOverrideSet(imgui.ViewportFlagsNoAutoMerge | imgui.ViewportFlagsTopMost | imgui.ViewportFlagsNoTaskBarIcon)
	return c
}

// dialogBg is the background of Eagle's dialogs (238 gray; its menus
// are white).
var dialogBg = imgui.Vec4{X: 238 / 255.0, Y: 238 / 255.0, Z: 238 / 255.0, W: 1}

// centerDialogOn places the next window (a dialog) where Eagle opens its
// dialogs: centred on an editor's command line, which has the focus, or
// beside the object it is about (dialogBesideNext); in the middle of any
// other desktop window (the main one if vp is nil). Kept on the screen
// (clampDialog).
func centerDialogOn(vp *imgui.Viewport) {
	if vp == nil {
		vp = imgui.MainViewport()
	}
	imgui.SetNextWindowClass(dialogClass())
	c := imgui.Vec2{X: vp.Pos().X + vp.Size().X/2, Y: vp.Pos().Y + vp.Size().Y/2}
	if a, ok := cmdAnchors[vp.ID()]; ok {
		// The frame's middle on the command line's.
		c = imgui.Vec2{X: a.X, Y: a.Y + (dialogFrameTop()-dialogFrameSide())/2}
	}
	pivot := imgui.Vec2{X: 0.5, Y: 0.5}
	if b := dialogBesideNext; b != nil {
		dialogBesideNext = nil
		if b.ok {
			// The frame's left at the object's right, its middle at the
			// object's.
			c, pivot = imgui.Vec2{X: b.left + dialogFrameSide(), Y: b.midY + (dialogFrameTop()-dialogFrameSide())/2}, imgui.Vec2{X: 0, Y: 0.5}
		} else if b.offset != 0 {
			c.X += dialogFrameSide() - b.offset
			pivot.X = 0
		}
	}
	imgui.SetNextWindowPosV(c, imgui.CondAppearing, pivot)
}

// cmdAnchors is the middle of each editor's command line (by its desktop
// window), as of the last frame.
var cmdAnchors = map[imgui.ID]imgui.Vec2{}

// dialogBeside is where Eagle opens a dialog about an object.
type dialogBeside struct {
	left, midY float32 // the object's right on the screen and its middle
	ok         bool    // false: none of it is in view
	// offset, when the object is out of view: the frame's left that far
	// left of the command line's middle (Properties: 130, as if it were
	// 260 wide).
	offset float32
}

// dialogBesideNext, when set, places the next dialog beside an object
// (Properties, Name, Value: their frame's left at the right of the
// object's box on the canvas, centred on it in height).
var dialogBesideNext *dialogBeside

// dialogFrameSide and dialogFrameTop are the parts of dialogFrame at
// each side and the bottom (8, invisible) and at the top (31, with the
// title bar).
func dialogFrameSide() float32 { return dialogFrame.X / 2 }
func dialogFrameTop() float32  { return dialogFrame.Y - dialogFrame.X/2 }

// keepOnScreen clamps the dialog being drawn (clampDialog) in the frames
// it is placed and fitted to its contents in.
func keepOnScreen(name string) {
	w := imgui.InternalCurrentWindow()
	if imgui.IsWindowAppearing() {
		dialogPlacing[name] = imgui.FrameCount()
	}
	if w.HiddenFramesCannotSkipItems() > 0 || dialogPlacing[name] >= imgui.FrameCount()-2 {
		clampDialog()
	}
}

// clampDialog keeps a dialog being drawn, in its first frames, on its
// screen's work area as Qt keeps Eagle's: a dialog centred above the
// screen's top opens at the top (its frame at 1).
func clampDialog() {
	if imgui.CurrentIO().ConfigFlags()&imgui.ConfigFlagsViewportsEnable == 0 {
		return
	}
	pos, size := imgui.WindowPos(), imgui.WindowSize()
	mid := imgui.Vec2{X: pos.X + size.X/2, Y: pos.Y + size.Y/2}
	mons := imgui.CurrentPlatformIO().Monitors().Slice()
	best := -1
	for i := range mons {
		wp, ws := mons[i].WorkPos(), mons[i].WorkSize()
		if mid.X >= wp.X && mid.X < wp.X+ws.X && mid.Y >= wp.Y && mid.Y < wp.Y+ws.Y || best < 0 {
			best = i
		}
	}
	if best < 0 {
		return
	}
	wp, ws := mons[best].WorkPos(), mons[best].WorkSize()
	side, top := dialogFrameSide(), dialogFrameTop()
	x, y := pos.X, pos.Y
	x = min(x, wp.X+ws.X-size.X-1)
	x = max(x, wp.X+1)
	y = min(y, wp.Y+ws.Y-size.Y-side)
	y = max(y, wp.Y+top+1)
	if x != pos.X || y != pos.Y {
		imgui.SetWindowPosVec2(imgui.Vec2{X: x, Y: y})
	}
}

// beginModal begins a modal dialog of the window being drawn: centred on
// that window's desktop window and on top. imgui would centre it on the
// main window, the Control Panel, under the editor windows.
func beginModal(name string, open *bool, flags imgui.WindowFlags) bool {
	vp := imgui.WindowViewport()
	if modalHome != nil && vp.ID() == imgui.MainViewport().ID() {
		vp = modalHome
	}
	return beginModalOn(vp, name, open, flags)
}

// dialogPlacing is the frame each dialog appeared in (clampDialog).
var dialogPlacing = map[string]int32{}

// modalHome is where application-level dialogs (drawn outside any window)
// go: the drawing being worked on.
var modalHome *imgui.Viewport

// beginModalOn begins a modal dialog centred on a desktop window.
func beginModalOn(vp *imgui.Viewport, name string, open *bool, flags imgui.WindowFlags) bool {
	if imgui.IsPopupOpenStr(name) {
		centerDialogOn(vp)
	}
	if imgui.CurrentIO().ConfigFlags()&imgui.ConfigFlagsViewportsEnable != 0 {
		// A desktop window with the system's title bar (dialogClass).
		// Never smaller than its contents (dialogMinSize), it doesn't
		// scroll, as Eagle's dialogs don't (their lists do).
		flags |= imgui.WindowFlagsNoTitleBar | imgui.WindowFlagsNoScrollbar | imgui.WindowFlagsNoScrollWithMouse
	}
	key := dialogSizeKey(name)
	sized := flags&imgui.WindowFlagsAlwaysAutoResize == 0 && !fixedSizeDialogs[key]
	// The size the dialog asks for (its first size): a height of 0 fits
	// it to its contents, which it then may never be smaller than.
	var asked imgui.Vec2
	if nd := imgui.CurrentContext().NextWindowData(); nd.HasFlags()&imgui.NextWindowDataFlagsHasSize != 0 {
		asked = nd.SizeVal()
	}
	if z, ok := editor.SharedSettings.Dialogs[key]; ok && sized && z.W > 0 && z.H > 0 {
		// The size the user gave it last time, as Eagle's dialogs keep.
		imgui.SetNextWindowSizeV(imgui.Vec2{X: float32(z.W), Y: float32(z.H)}, imgui.CondAppearing)
	}
	imgui.PushStyleColorVec4(imgui.ColPopupBg, dialogBg)
	grips := 1
	if imgui.CurrentIO().ConfigFlags()&imgui.ConfigFlagsViewportsEnable != 0 {
		// Resized by the system's frame, as Eagle's: no grip in the
		// corner (imgui's still works there).
		for _, c := range []imgui.Col{imgui.ColResizeGrip, imgui.ColResizeGripHovered, imgui.ColResizeGripActive} {
			imgui.PushStyleColorVec4(c, imgui.Vec4{})
		}
		grips += 3
	}
	ok := imgui.BeginPopupModalV(name, open, flags)
	imgui.PopStyleColorV(int32(grips))
	if ok {
		if sized {
			noteDialogSize(key)
		}
		keepOnScreen(name)
		wvp := imgui.WindowViewport()
		shownDialogs[itemLabel(name)] = shownDialog{wvp, imgui.FrameCount()}
		minW, minH := dialogMinSize(key, asked, flags)
		noteDialogWindow(vp, true, minW, minH)
		if wvp.PlatformRequestClose() && wvp.ID() != imgui.MainViewport().ID() {
			// The title bar's close button: Cancel, as in Eagle.
			wvp.SetPlatformRequestClose(false)
			if open != nil {
				*open = false
			}
			imgui.CloseCurrentPopup()
		}
	}
	return ok
}

// dialogMinSize is the smallest inside a dialog's desktop window may have
// (for the current window, just begun): Eagle's (dialogMinSizes), else
// the width it asked for and, when it fits its height to its contents
// (asked 0) or always fits them, its contents' height. A dialog that asked
// for a height of its own (lists that grow with it) is kept at least that
// big.
func dialogMinSize(key string, asked imgui.Vec2, flags imgui.WindowFlags) (float32, float32) {
	w := imgui.InternalCurrentWindow()
	minW, minH := asked.X, asked.Y
	m, eagle := dialogMinSizes[key]
	if dialogMinNext != nil {
		m, eagle = *dialogMinNext, true
		dialogMinNext = nil
	}
	if eagle && m.X > 0 {
		minW = dialogSize(m.X, 0).X
	}
	if eagle && m.Y > 0 {
		return minW, dialogSize(0, m.Y).Y
	}
	content, pad := w.ContentSize(), w.WindowPadding()
	if content.Y == 0 {
		return minW, 0 // not laid out yet
	}
	auto := flags&imgui.WindowFlagsAlwaysAutoResize != 0
	if auto && !eagle {
		minW = content.X + 2*pad.X
	}
	if auto || asked.Y == 0 {
		// The buttons are kept at the bottom (buttonRowGap): without that
		// gap.
		minH = content.Y + 2*pad.Y - buttonRowShift[w.ID()]
	}
	return minW, minH
}

// dialogMinSizes are Eagle's dialogs' smallest sizes, frame and title bar
// included, at 96 DPI; a 0 keeps dialogMinSize's rule. Named as the
// dialogs' sizes are kept (dialogSizeKey: "#attributes" is "Attributes of
// R ()###attributes"). Eagle's Properties may be narrowed to 284 but never
// made shorter than its contents (639 to 661 high by object).
var dialogMinSizes = map[string]imgui.Vec2{
	"ADD":                    {X: 409, Y: 231}, // the board's; the schematic's (dialogMinNext) 635 x 257
	"REPLACE":                {X: 409, Y: 231},
	"Import Package":         {X: 409, Y: 231},
	"Main assembly variants": {X: 452, Y: 220},
	"#attributes":            {X: 452, Y: 185},
	"#technologies":          {X: 200, Y: 235},
	"#pkgvariant":            {X: 284, Y: 235},
	"#connect":               {X: 290, Y: 269},
	"#invoke":                {X: 200, Y: 185},
	"Properties":             {X: 284},
	"Visible Layers":         {X: 342, Y: 498}, // the board's; the schematic's 313
	"Print":                  {X: 552, Y: 586},
	"Settings":               {X: 655, Y: 568},
	"Assign":                 {X: 452, Y: 185},
	"Net classes":            {X: 424, Y: 356},
	"Place Pads":             {X: 687, Y: 434},
	"Place Smds":             {X: 687, Y: 434},
	"Place Pins":             {X: 675, Y: 399},
}

// dialogMinNext, when set, is the next dialog's smallest size in place of
// dialogMinSizes' (the schematic's ADD, larger than the board's).
var dialogMinNext *imgui.Vec2

// dialogSizeKey is the name a dialog's size is kept under: its ID after
// "##" when it has one (the title can name the object), else its title.
func dialogSizeKey(name string) string {
	if i := strings.Index(name, "##"); i >= 0 && i+2 < len(name) {
		return name[i+2:]
	}
	return name
}

// fixedSizeDialogs set their own size every frame: the Routing Variants
// Dialog is Eagle's 400 x 390, or 1096 x 466 with its parameters.
var fixedSizeDialogs = map[string]bool{"Routing Variants Dialog": true}

// dialogClient is each open dialog's desktop window inside, last frame.
var dialogClient = map[string]imgui.Vec2{}

// dialogOpened is each open dialog's size when it appeared.
var dialogOpened = map[string]imgui.Vec2{}

// dialogResized tells which open dialogs the user resized by their frame.
var dialogResized = map[string]bool{}

// noteDialogSize keeps the current dialog's size once the user has
// changed it: a dialog without AlwaysAutoResize changes size only when
// its frame is dragged.
func noteDialogSize(key string) {
	// A dialog that is a desktop window of its own follows its window's
	// frame when the user drags it (imgui leaves a popup's size as it was).
	if vp := imgui.WindowViewport(); vp.ID() != imgui.MainViewport().ID() {
		if w, h, ok := nativeClientSize(vp.PlatformHandleRaw()); ok && w > 0 && h > 0 {
			cs := imgui.Vec2{X: float32(w), Y: float32(h)}
			if last, seen := dialogClient[key]; seen && (cs.X != last.X || cs.Y != last.Y) {
				imgui.SetWindowSizeVec2(cs)
			}
			dialogClient[key] = cs
		}
	}
	sz := imgui.WindowSize()
	if imgui.IsWindowAppearing() {
		dialogOpened[key] = sz
		delete(dialogClient, key)
		delete(dialogResized, key)
		return
	}
	if vp := imgui.WindowViewport(); vp.ID() != imgui.MainViewport().ID() {
		// Kept only once the user has dragged its frame: a size that
		// follows the contents (another object's Properties) is not one
		// the user chose.
		if dialogUserSized() {
			dialogResized[key] = true
		}
		if !dialogResized[key] {
			return
		}
	}
	if o, ok := dialogOpened[key]; ok && (sz.X != o.X || sz.Y != o.Y) && !imgui.IsMouseDown(imgui.MouseButtonLeft) {
		editor.SharedSettings.SetDialog(key, editor.Size{W: int(sz.X + 0.5), H: int(sz.Y + 0.5)})
		dialogOpened[key] = sz
	}
}

// shownDialogs are the desktop windows of the dialogs drawn lately, by
// title, for screenshots.
var shownDialogs = map[string]shownDialog{}

type shownDialog struct {
	vp    *imgui.Viewport
	frame int32
}

// keyFocus remembers, per dialog and key, whether the dialog had focus
// last frame.
var keyFocus = map[imgui.ID]*focusHistory{}

type focusHistory struct {
	frame     int32
	last, now bool
}

// dialogKey tells whether a key (Esc, Enter) is for the current dialog:
// only when the dialog has had focus since the last frame. An open dropdown
// has the focus, so Esc or Enter then only close the dropdown, as in Eagle.
func dialogKey(k imgui.Key) bool {
	id := imgui.IDStr(fmt.Sprintf("##key%d", k))
	h := keyFocus[id]
	if h == nil {
		h = &focusHistory{}
		keyFocus[id] = h
	}
	if n := imgui.FrameCount(); h.frame != n {
		if h.frame != n-1 {
			// Not drawn last frame: a dialog opened again has not had the
			// focus yet (the key that opened it is not for it).
			h.now = false
		}
		h.frame, h.last = n, h.now
		h.now = imgui.IsWindowFocusedV(imgui.FocusedFlagsRootAndChildWindows | imgui.FocusedFlagsNoPopupHierarchy)
	}
	return h.now && h.last && imgui.IsKeyPressedBool(k)
}

func escPressed() bool   { return dialogKey(imgui.KeyEscape) }
func enterPressed() bool { return dialogKey(imgui.KeyEnter) && enterIsOK() }

// syncKeyboardNav makes modal dialogs work from the keyboard as Eagle's
// (Qt's) do: imgui's keyboard navigation on (the backend's default,
// which the editor windows' menus use too), Tab and Shift+Tab through
// every control in order, Space or Enter on the one the keyboard is on,
// the arrows in lists.
func syncKeyboardNav() {
	io := imgui.CurrentIO()
	st := imgui.CurrentStyle()
	cols := st.Colors()
	if navDefault == nil {
		on := io.ConfigFlags()&imgui.ConfigFlagsNavEnableKeyboard != 0
		navDefault, navCursor = &on, cols[imgui.ColNavCursor]
	}
	c := navCursor
	if w := imgui.InternalTopMostAndVisiblePopupModal(); w != nil && w.CData != nil {
		io.SetConfigFlags(io.ConfigFlags() | imgui.ConfigFlagsNavEnableKeyboard)
		// The first Tab moves on (to Cancel from OK), as Qt's: imgui's
		// would only show where the keyboard is. Its frame is drawn once
		// the keyboard is used, as Windows shows focus.
		imgui.SetNavCursorVisible(true)
		for _, k := range []imgui.Key{imgui.KeyTab, imgui.KeyUpArrow, imgui.KeyDownArrow, imgui.KeyLeftArrow, imgui.KeyRightArrow,
			imgui.KeyHome, imgui.KeyEnd, imgui.KeyPageUp, imgui.KeyPageDown} {
			if imgui.IsKeyPressedBool(k) {
				navKeyUsed = true
				if k != imgui.KeyTab {
					listKeyFrame = imgui.FrameCount()
				}
			}
		}
		if !navKeyUsed {
			c.W = 0
		}
	} else {
		navKeyUsed = false
		if !*navDefault {
			io.SetConfigFlags(io.ConfigFlags() &^ imgui.ConfigFlagsNavEnableKeyboard)
		}
	}
	cols[imgui.ColNavCursor] = c
	st.SetColors(&cols)
}

// navKeyUsed: the keyboard moved in the open dialog (its focus frame is
// drawn). navDefault and navCursor are the backend's navigation setting
// and the focus frame's colour, kept outside dialogs.
var (
	navKeyUsed bool
	navDefault *bool
	navCursor  imgui.Vec4
)

// Dropdowns, popups and menus that reach outside their window get a
// desktop window of their own; it must be on top like the dialogs, or a
// combo opened in a dialog appears underneath it.
//
// Each also registers itself for scripted clicks (by name and window):
// combos as "combo:<label>", menus as "menu:<label>", and menu entries and
// dropdown items as "item:<label>".

func beginCombo(label, preview string) bool { return beginComboV(label, preview, 0) }

func beginComboV(label, preview string, flags imgui.ComboFlags) bool {
	noteCombo(label)
	imgui.SetNextWindowClass(popupClass())
	if flags&(imgui.ComboFlagsNoPreview|imgui.ComboFlagsNoArrowButton) != 0 {
		return popupShadow(imgui.BeginComboV(label, preview, flags))
	}
	// In dialogs Qt's combo boxes are 26 pixels high, 2 more than a
	// field. (Not while its list is open: the style pushed here would be
	// popped inside the list's window.)
	tall := false
	if w := imgui.InternalCurrentWindow(); w != nil && !imgui.IsPopupOpenStr(label) {
		if r := w.RootWindow(); r != nil && r.Flags()&imgui.WindowFlagsPopup != 0 {
			tall = true
			fp := imgui.CurrentStyle().FramePadding()
			imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: fp.Y + 1})
		}
	}
	// Qt's arrow in place of imgui's arrow button.
	dl, min, w, h := imgui.WindowDrawList(), imgui.CursorScreenPos(), imgui.CalcItemWidth(), imgui.FrameHeight()
	// The list: Qt's, a 1 pixel border round the rows (selectableV).
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: imgui.CurrentStyle().FramePadding().X, Y: px(1)})
	open := imgui.BeginComboV(label, preview, flags|imgui.ComboFlagsNoArrowButton)
	imgui.PopStyleVar()
	if tall {
		imgui.PopStyleVar()
	}
	comboArrow(dl, min, w, h)
	return popupShadow(open)
}

func beginPopup(id string) bool {
	imgui.SetNextWindowClass(popupClass())
	return popupShadow(imgui.BeginPopup(id))
}

func beginPopupContextItemV(id string, flags imgui.PopupFlags) bool {
	imgui.SetNextWindowClass(popupClass())
	return popupShadow(imgui.BeginPopupContextItemV(id, flags))
}

func beginPopupContextItem() bool {
	imgui.SetNextWindowClass(popupClass())
	return popupShadow(imgui.BeginPopupContextItem())
}

// popupShadow draws Windows's drop shadow under a dropdown, menu or popup
// just begun (open) that imgui draws inside its window: 5 pixels right of
// and below it, fading out, as Eagle's (Qt's) have (a SysShadow window 5
// larger). One with a desktop window of its own gets
// Windows's (syncPopupShadows). It returns open.
func popupShadow(open bool) bool {
	if !open {
		return open
	}
	w := imgui.InternalCurrentWindow()
	if w == nil || w.CData == nil || w.ViewportOwned() {
		return open
	}
	min := w.Pos()
	max := min.Add(w.Size())
	dl := imgui.WindowDrawList()
	dl.PushClipRectFullScreen()
	for i, a := range []float32{0.26, 0.17, 0.10, 0.05, 0.02} {
		c := imgui.ColorConvertFloat4ToU32(imgui.Vec4{W: a})
		d := px(float32(i))
		dl.AddRectFilled(imgui.Vec2{X: max.X + d, Y: min.Y + px(5)}, imgui.Vec2{X: max.X + d + px(1), Y: max.Y + px(5) - d}, c)
		dl.AddRectFilled(imgui.Vec2{X: min.X + px(5), Y: max.Y + d}, imgui.Vec2{X: max.X, Y: max.Y + d + px(1)}, c)
	}
	dl.PopClipRect()
	return open
}

// comboStrarr is imgui.ComboStrarr whose entries scripted clicks find
// ("item:inch").
func comboStrarr(label string, cur *int32, items []string, n int32) bool {
	preview := ""
	if *cur >= 0 && *cur < n {
		preview = items[*cur]
	}
	changed := false
	if beginCombo(label, preview) {
		for i := int32(0); i < n; i++ {
			// A unique ID per entry: the label starts with "##", and "item####x"
			// would make "###" an ID override shared by all the entries.
			if selectableV(fmt.Sprintf("%s##%s.%d", items[i], strings.TrimLeft(label, "#"), i), i == *cur, 0, imgui.Vec2{}) && i != *cur {
				*cur, changed = i, true
			}
			if i == *cur && imgui.IsWindowAppearing() {
				imgui.SetItemDefaultFocus()
			}
		}
		imgui.EndCombo()
	}
	return changed
}

func beginMenu(label string) bool { return beginMenuV(label, true) }

func beginMenuV(label string, enabled bool) bool {
	// The menu's own item rect is gone once it opens; it starts at the
	// cursor and is as wide as its label.
	min := imgui.CursorScreenPos()
	sz := imgui.CalcTextSize(itemLabel(label))
	h := imgui.FrameHeight()
	w := imgui.InternalCurrentWindow()
	bar := inMenuBar && w != nil && w.Flags()&imgui.WindowFlagsPopup == 0
	if bar {
		// Eagle's item in its bar (27 high from 4), its list opening at
		// the item's bottom: imgui puts it at the bar's bottom less the
		// frame padding.
		min.Y, h = min.Y+px(4), px(27)
		fp := imgui.CurrentStyle().FramePadding()
		imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: px(9)})
	}
	noteButton("menu:"+itemLabel(label), min, min.Add(imgui.Vec2{X: sz.X, Y: h}))
	imgui.SetNextWindowClass(popupClass())
	open := imgui.BeginMenuV(label, enabled)
	if bar {
		imgui.PopStyleVar()
	}
	return popupShadow(open)
}

func menuItem(label string) bool { return menuItemV(label, "", false, true) }

func menuItemV(label, shortcut string, selected, enabled bool) bool {
	if !enabled {
		// So that noteItem reports it disabled (MenuItem's own disabling
		// ends before it returns).
		imgui.BeginDisabled()
		defer imgui.EndDisabled()
	}
	ok := imgui.MenuItemBoolV(label, shortcut, selected, enabled)
	// Its check mark as "open", for tests.
	if l := itemLabel(label); l != "" {
		noteShown("item:"+l, imgui.ItemRectMin(), imgui.ItemRectMax(), selected)
	}
	return ok
}

func selectable(label string) bool { return selectableV(label, false, 0, imgui.Vec2{}) }

func selectableV(label string, selected bool, flags imgui.SelectableFlags, size imgui.Vec2) bool {
	inCombo := false
	if w := imgui.InternalCurrentWindow(); w != nil && strings.HasPrefix(w.Name(), "##Combo_") {
		// A combo box's list: Qt's rows, 14 high with no gap (Eagle's
		// Angle list, 4 rows in 58 pixels with its border).
		inCombo = true
		if size.Y == 0 {
			size.Y = px(14)
		}
		sp := imgui.CurrentStyle().ItemSpacing()
		imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: sp.X, Y: 0})
		imgui.PushStyleVarVec2(imgui.StyleVarSelectableTextAlign, imgui.Vec2{X: 0, Y: 0.5})
	}
	ok := imgui.SelectableBoolV(label, selected, flags, size)
	if inCombo {
		imgui.PopStyleVarV(2)
	}
	if l := itemLabel(label); l != "" {
		min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
		if flags&imgui.SelectableFlagsSpanAllColumns != 0 {
			// A table row: scripted clicks go to its label (a click over
			// the row's other columns is lost).
			if x := min.X + imgui.CalcTextSize(l).X + 8; x < max.X {
				max.X = x
			}
		}
		noteShown("item:"+l, min, max, selected) // "open": selected
	}
	return ok
}

// listKeyboard gives the keyboard to a dialog's list, as Eagle's list
// dialogs do (Visible Layers, Assign, ADD): call it after
// each row's selectable, start for the row the keyboard starts on. The
// arrows move the selection with the keyboard, Space selects (imgui's
// activation: the row's click), Enter is still OK. It reports whether
// the keyboard came onto this row by a key, when the row becomes the
// only one selected.
func listKeyboard(start bool) bool {
	root := imgui.InternalCurrentWindow().RootWindow()
	if start {
		if root.Appearing() {
			listStart[root.ID()] = 3
		}
		// A few frames: the dialog's opening puts imgui's keyboard on its
		// first control the frame after.
		if n := listStart[root.ID()]; n > 0 {
			imgui.InternalSetFocusID(imgui.ItemID(), imgui.InternalCurrentWindow())
			listStart[root.ID()] = n - 1
		}
	}
	return imgui.IsItemFocused() && imgui.FrameCount()-listKeyFrame <= 2 && !imgui.IsMouseDown(imgui.MouseButtonLeft)
}

// listStart counts the frames a dialog's list still takes the keyboard
// for on opening (dialogButton then leaves OK without it); listKeyFrame is
// the last frame an arrow (or Home, End, Page Up, Page Down) was pressed.
var (
	listStart    = map[imgui.ID]int{}
	listKeyFrame = int32(-10)
)

// checkbox is imgui.Checkbox that scripted clicks find ("check:Smds").
func checkbox(label string, v *bool) bool {
	ok := qtToggle(label, *v, false)
	if ok {
		*v = !*v
	}
	noteShown("check:"+itemLabel(label), imgui.ItemRectMin(), imgui.ItemRectMax(), *v) // "open": checked
	return ok
}

// treeNodeEx is imgui.TreeNodeExStrV that tests can see, open or not
// ("tree:Library").
func treeNodeEx(label string, flags imgui.TreeNodeFlags) bool {
	open := imgui.TreeNodeExStrV(label, flags)
	min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
	if flags&imgui.TreeNodeFlagsSpanAllColumns != 0 {
		// A table row: scripted clicks go to its arrow and label (as in
		// selectableV).
		if x := min.X + imgui.TreeNodeToLabelSpacing() + imgui.CalcTextSize(itemLabel(label)).X + 8; x < max.X {
			max.X = x
		}
	}
	noteShown("tree:"+itemLabel(label), min, max, open)
	return open
}

// itemLabel is a label without its hidden ID part.
func itemLabel(label string) string {
	if i := strings.Index(label, "##"); i >= 0 {
		return label[:i]
	}
	return label
}

func noteItem(label string) {
	if l := itemLabel(label); l != "" {
		noteButton("item:"+l, imgui.ItemRectMin(), imgui.ItemRectMax())
	}
}

// noteCombo registers the combo about to be drawn at the cursor.
func noteCombo(label string) {
	min := imgui.CursorScreenPos()
	noteButton("combo:"+label, min, min.Add(imgui.Vec2{X: imgui.CalcItemWidth(), Y: imgui.FrameHeight()}))
}

// bringToFront brings a drawing's desktop window in front of the others
// (BOARD with the board open, the Window menu, cross-probing).
func (a *app) bringToFront(t tab) {
	vp := a.viewports[t]
	if a.single || vp == nil {
		return
	}
	h := vp.PlatformHandleRaw()
	if a.apiQueue != nil {
		// Under the automation API (tests on the hidden desktop) without
		// activating it: the GLFW backend reads the real cursor for the
		// active window.
		nativeRaise(h)
	} else {
		nativeActivate(h)
	}
	raiseViewport(h)
}

// dialogFrame is the system's frame round a dialog's desktop window on
// Windows 11: its title bar and borders (a dialog 348 x 201 inside is
// 364 x 240 on the screen).
var dialogFrame = imgui.Vec2{X: 16, Y: 39}

// dialogSize is the inside of a dialog whose whole window, frame and
// title bar included, is w x h at 96 DPI, as Eagle's sizes are given: with
// windows of their own the system draws the frame round the inside.
func dialogSize(w, h float32) imgui.Vec2 {
	s := imgui.Vec2{X: px(w), Y: px(h)}
	if imgui.CurrentIO().ConfigFlags()&imgui.ConfigFlagsViewportsEnable != 0 {
		s.X -= dialogFrame.X
		s.Y -= dialogFrame.Y
	}
	return s
}

// dialogWindowFlags leaves imgui's title bar off a dialog window that is
// a desktop window of its own (dialogClass): the system draws its title.
func dialogWindowFlags() imgui.WindowFlags {
	if imgui.CurrentIO().ConfigFlags()&imgui.ConfigFlagsViewportsEnable != 0 {
		return imgui.WindowFlagsNoTitleBar
	}
	return 0
}

// editorPadding and editorItemSpacing are imgui's own paddings, kept in
// the editor windows and the Control Panel (their toolbars and panels
// are laid out with them); dialogs have Qt's.
var editorPadding, editorItemSpacing imgui.Vec2
