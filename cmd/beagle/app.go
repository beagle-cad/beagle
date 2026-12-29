package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AllenDang/cimgui-go/backend"
	"github.com/AllenDang/cimgui-go/backend/glfwbackend"
	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
	"beagle/internal/starter"
)

// tab is one page of the main window: a drawing or a text file.
type tab interface {
	title() string
	dirty() bool
	draw(a *app)
	path() string
}

type app struct {
	be backend.Backend[glfwbackend.GLFWWindowFlags]
	// mainQueue holds work other goroutines (a running ULP) post for the
	// GUI thread (app.post).
	mainQueue chan func()
	opts      options
	// trackWindow keeps the window's position and size in the settings.
	trackWindow bool
	// winNo numbers the windows in the order they were opened.
	winNo map[tab]int
	// inherit: windows that take another's number and place when first
	// drawn (EDIT name.dbl;).
	inherit   map[tab]inheritedWindow
	viewports map[tab]*imgui.Viewport // the desktop window of each tab
	// dialogViewports are the desktop windows of open dialogs, for screenshots.
	dialogViewports map[string]*imgui.Viewport
	lastWinNo       int
	// libFiles caches the library files for the control panel.
	libFiles   []string
	libUsed    map[string]bool
	libFilesAt time.Time
	glReady    bool
	fatal      string
	status     string

	tabs        []tab
	current     tab // the tab shown
	selectNext  tab // the tab to bring to front next frame
	selectSeen  tab
	selectAge   int
	lastDrawing *drawingTab
	pendingOpen []string
	selected    string
	// The Control Panel's tree (cptree.go): the selected row, rows to open
	// and to scroll to (a search's), the rows read, a generation that
	// closes every branch (View > Extended mode), the search bar.
	cpSel       string
	cpSelItem   *cpItem
	cpReveal    map[string]bool
	cpScrollTo  string
	cpCache     map[string]cpCached
	cpGen       int
	cpFind      *cpSearch
	cpRen       *cpRename   // a name edited in the tree
	cpAsk       *cpConfirm  // Delete's question
	cpDescDlg   *descDialog // a folder's Edit Description
	dirDlg      *dirDialog
	welcome     welcomeState
	project     string // the open project folder
	assignDlg   *assignDialog
	setDlg      *setDialog
	lockDlgs    []*lockDialog // File locking questions, in turn
	backupDlg   *backupDialog
	uiDlg       *uiDialog
	printDlg    *printDialog
	propDlg     *propertiesDialog
	frameNo     int
	events      []inputEvent     // -events
	shots       []string         // screenshots to save after this frame
	releases    []imgui.Key      // keys pressed by -events, released next frame
	apiQueue    chan *apiRequest // automation requests (-api)
	apiWaiting  []apiPending
	eventTarget *drawingTab // the drawing "at" and "px" events refer to (nil: the first)
	nativeMouse *imgui.Vec2 // where native API input left the mouse (tests on the hidden desktop)
	single      bool        // -single: every window inside the main one
	sized       bool        // -w or -h given: the editors open at that size too
	raise       tab         // a window to bring on screen and to the front (API)
	benchStart  time.Time
	benchFrame  int

	showControl   bool
	selectControl bool
	askOpen       bool
	openPath      string

	confirmQuit bool
	forceQuit   bool
	closing     tab // tab waiting for the save question
}

func newApp(o options) *app {
	a := &app{opts: o, mainQueue: make(chan func(), 256), showControl: true, winNo: map[tab]int{}, viewports: map[tab]*imgui.Viewport{}, dialogViewports: map[string]*imgui.Viewport{}}
	starter.Setup(editor.SharedSettings)
	return a
}

// frame draws one frame of the whole application: the main menu, the
// dock space, the control panel and one window per drawing or text file.
// Windows start docked as tabs; dragging a tab out of the main window
// makes it a separate window, like Eagle's editor windows.
func (a *app) frame() {
	a.runPosted()
	a.serviceAPI()
	a.feedEvents()
	if m := a.nativeMouse; m != nil {
		// The API's mouse: with visible windows the backend polls the real
		// cursor for the focused one each frame (after the injected
		// position), which makes tabs and combo entries miss their clicks.
		// The injected position wins, and imgui finds the window under it
		// again.
		io := imgui.CurrentIO()
		if p := io.MousePos(); p.X != m.X || p.Y != m.Y {
			io.SetMousePos(*m)
			// The viewport under the mouse first: imgui looks for the
			// hovered window in it only.
			if vp := imgui.InternalFindHoveredViewportFromPlatformWindowStack(*m); vp != nil && vp.CData != nil {
				ctx := imgui.CurrentContext()
				ctx.SetMouseViewport(vp)
				ctx.SetMouseLastHoveredViewport(vp)
			}
			imgui.InternalUpdateHoveredWindowAndCaptureFlags(*m)
		}
	}
	if a.trackWindow {
		// Remember the window's place for the next start.
		x, y := a.be.GetWindowPos()
		w, h := a.be.DisplaySize()
		if w > 0 && h > 0 {
			editor.SharedSettings.SetWindow("cp", editor.Geometry{X: int(x), Y: int(y), W: int(w), H: int(h)})
		}
	}
	if !a.glReady && a.fatal == "" {
		a.initGL()
	}
	if a.fatal != "" {
		vp := imgui.MainViewport()
		imgui.SetNextWindowPos(vp.WorkPos())
		imgui.SetNextWindowSize(vp.WorkSize())
		imgui.BeginV("Beagle", nil, imgui.WindowFlagsNoDecoration)
		imgui.Text(a.fatal)
		imgui.End()
		return
	}
	a.mainMenu()
	if a.showControl {
		// The Control Panel fills the main window.
		vp := imgui.MainViewport()
		imgui.SetNextWindowPos(vp.WorkPos())
		imgui.SetNextWindowSize(vp.WorkSize())
		imgui.SetNextWindowViewport(vp.ID())
		if a.selectControl {
			imgui.SetNextWindowFocus()
			a.selectControl = false
		}
		imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, editorPadding)
		cpOpen := imgui.BeginV("Control Panel###control", nil, imgui.WindowFlagsNoDecoration|imgui.WindowFlagsNoMove|
			imgui.WindowFlagsNoDocking|imgui.WindowFlagsNoBringToFrontOnFocus|imgui.WindowFlagsNoSavedSettings)
		imgui.PopStyleVar()
		if cpOpen {
			if imgui.IsWindowFocusedV(imgui.FocusedFlagsRootAndChildWindows) {
				a.current = nil
			}
			a.controlPanel()
		}
		imgui.End()
	}
	for _, t := range append([]tab{}, a.tabs...) {
		a.placeWindow(t)
		if a.raise == t {
			vp := imgui.MainViewport()
			imgui.SetNextWindowPosV(imgui.Vec2{X: vp.Pos().X + 60, Y: vp.Pos().Y + 60}, imgui.CondAlways, imgui.Vec2{})
			imgui.SetNextWindowFocus()
			a.raise = nil
		}
		if a.selectNext == t && !imgui.IsPopupOpenStrV("", imgui.PopupFlagsAnyPopupId|imgui.PopupFlagsAnyPopupLevel) {
			imgui.SetNextWindowFocus()
			if a.selectSeen != t {
				// imgui focuses the window, but its desktop window stays
				// where it is: bring that to the front too.
				a.bringToFront(t)
			}
		}
		open := true
		// NoMove: a drag inside (on the canvas) must not move the window;
		// its desktop window's title bar does.
		flags := imgui.WindowFlagsMenuBar | imgui.WindowFlagsNoScrollbar | imgui.WindowFlagsNoScrollWithMouse |
			imgui.WindowFlagsNoTitleBar | imgui.WindowFlagsNoCollapse | imgui.WindowFlagsNoDocking | imgui.WindowFlagsNoMove
		if a.selectNext != t {
			flags |= imgui.WindowFlagsNoFocusOnAppearing
		}
		if _, ok := t.(*camTab); ok {
			flags &^= imgui.WindowFlagsMenuBar // Eagle's has none
		}
		if t.dirty() {
			flags |= imgui.WindowFlagsUnsavedDocument
		}
		id := fmt.Sprintf("%p", t)
		_, drawing := t.(*drawingTab)
		if drawing {
			pushEditorWindowStyle()
		} else {
			imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, editorPadding)
		}
		begun := imgui.BeginV(a.windowTitle(t)+"###"+id, &open, flags)
		if drawing {
			popEditorWindowStyle()
		} else {
			imgui.PopStyleVar()
		}
		if begun {
			a.viewports[t] = imgui.WindowViewport()
			if a.trackWindow && !a.single {
				// Its size for the next window of its kind.
				p, sz := imgui.WindowPos(), imgui.WindowSize()
				editor.SharedSettings.SetWindow(windowKind(t), editor.Geometry{X: int(p.X), Y: int(p.Y), W: int(sz.X), H: int(sz.Y)})
			}
			if imgui.IsWindowFocusedV(imgui.FocusedFlagsRootAndChildWindows) {
				a.current = t
				if d, ok := t.(*drawingTab); ok {
					a.lastDrawing = d
				}
			}
			imgui.PushIDStr(id)
			t.draw(a)
			imgui.PopID()
		}
		imgui.End()
		if !open {
			a.requestClose(t)
		}
	}
	// Keep asking for the selected window for a few frames: windows created
	// in the same frame (a schematic and its board) would otherwise take the
	// focus.
	if a.selectNext != a.selectSeen {
		a.selectSeen, a.selectAge = a.selectNext, 0
	}
	if a.selectAge++; a.selectAge > 3 {
		a.selectNext, a.selectSeen = nil, nil
	}
	a.dialogs()
	a.syncDialogWindows()
	if !a.single {
		syncPopupShadows()
	}
	a.syncWindowIcons()
	syncKeyboardNav()
	a.frameNo++
}

// mainMenu is the menu of the main window: new and open, windows, help.
// Each editor window has its own menus.
func (a *app) mainMenu() {
	// The Control Panel's: Eagle's 36 pixels in its gray, as the editors'.
	fp := imgui.CurrentStyle().FramePadding()
	imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: (px(menuBarH) - imgui.FontSize()) / 2})
	imgui.PushStyleColorVec4(imgui.ColMenuBarBg, menuBarBg)
	imgui.PushStyleColorVec4(imgui.ColBorder, menuBarRule)
	ok := imgui.BeginMainMenuBar()
	imgui.PopStyleColorV(2)
	imgui.PopStyleVar()
	if !ok {
		return
	}
	menuBarItems(func() { drawMenus(a, nil, controlPanelMenus()) })
	imgui.EndMainMenuBar()
}

// windowMenu lists the Control Panel and the open windows.
func (a *app) windowMenu() {
	if !beginMenu("Window") {
		return
	}
	// Eagle's: the Control Panel (Alt+0), then each window (Alt+1, ...).
	if menuItemV("Control Panel", "Alt+0", false, true) {
		a.showControl, a.selectControl = true, true
	}
	for i, t := range a.tabs {
		key := ""
		if i < 9 {
			key = fmt.Sprintf("Alt+%d", i+1)
		}
		if menuItemV(a.windowTitle(t)+"##"+fmt.Sprintf("%p", t), key, t == a.current, true) {
			a.selectNext = t
		}
	}
	imgui.EndMenu()
}

// recentMenu offers the drawings opened or saved lately.
func (a *app) recentMenu() {
	recent := editor.SharedSettings.Recent
	if !beginMenuV("Open recent", len(recent) > 0) {
		return
	}
	for i, p := range recent {
		if menuItem(fmt.Sprintf("%d %s##%d", i+1, p, i)) {
			if err := a.OpenDrawing(p); err != nil {
				a.status = err.Error()
			}
		}
	}
	imgui.EndMenu()
}

// newMenu offers new drawings and scripts.
func (a *app) newMenu() {
	if beginMenu("New") {
		if menuItem("Schematic") {
			a.newDrawing(editor.Schematic)
		}
		if menuItem("Board") {
			a.newDrawing(editor.Board)
		}
		if menuItem("Library") {
			a.newDrawing(editor.Library)
		}
		if menuItem("Script") {
			a.addTab(newTextTab(""))
		}
		imgui.EndMenu()
	}
}

func (a *app) addTab(t tab) {
	a.tabs = append(a.tabs, t)
	a.selectNext = t
	if d, ok := t.(*drawingTab); ok {
		a.lastDrawing = d
	}
}

func (a *app) newDrawing(kind editor.DrawingKind) {
	f := editor.NewDrawing(kind)
	e, err := editor.New(f, "")
	if err != nil {
		a.status = err.Error()
		return
	}
	a.addTab(newDrawingTab(a, e))
}

// OpenDrawing opens a file in a new tab, or shows its tab if it is open
// already (editor.Application).
func (a *app) OpenDrawing(path string) error {
	if !a.glReady {
		// Canvases need OpenGL; open once it is initialized.
		a.pendingOpen = append(a.pendingOpen, path)
		return nil
	}
	abs, _ := filepath.Abs(path)
	for _, t := range a.tabs {
		if p, _ := filepath.Abs(t.path()); p != "" && strings.EqualFold(p, abs) {
			a.selectNext = t
			return nil
		}
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cam":
		t, err := openCamTab(path)
		if err != nil {
			return err
		}
		a.addTab(t)
		return nil
	case ".scr", ".txt", ".dru", ".ulp":
		if ext := strings.TrimSpace(editor.SharedSettings.Pref("Interface.ExternalTextEditor", "")); ext != "" {
			return externalEdit(ext, path)
		}
		t, err := openTextTab(path)
		if err != nil {
			return err
		}
		a.addTab(t)
		a.checkTextLock(t)
		return nil
	}
	var e *editor.Editor
	if _, err := os.Stat(path); os.IsNotExist(err) {
		// EDIT and OPEN of a missing file create a new drawing.
		kind := editor.Board
		switch strings.ToLower(filepath.Ext(path)) {
		case ".sch":
			kind = editor.Schematic
		case ".lbr":
			kind = editor.Library
		}
		e, err = editor.New(editor.NewDrawing(kind), path)
		if err != nil {
			return err
		}
	} else {
		// A schematic and its board open together, linked for annotation.
		var err error
		e, err = editor.OpenProject(path)
		if err != nil {
			return err
		}
	}
	a.addTab(newDrawingTab(a, e))
	a.checkLock(a.tabOf(e))
	if _, err := os.Stat(path); err == nil {
		editor.SharedSettings.AddRecent(path)
	}
	if p := e.Pair; p != nil && a.tabOf(p) == nil {
		d := newDrawingTab(a, p)
		a.tabs = append(a.tabs, d)
		a.checkLock(d)
	}
	if u := e.Unlinked; u != nil && a.tabOf(u) == nil {
		a.tabs = append(a.tabs, newDrawingTab(a, u))
		if d := a.tabOf(e); d != nil {
			d.errMsg = "The board and the schematic are not consistent: forward and back annotation is off. Run ERC to see the differences."
		}
	}
	return nil
}

// tabOf returns the tab of an editor.
func (a *app) tabOf(e *editor.Editor) *drawingTab {
	for _, t := range a.tabs {
		if d, ok := t.(*drawingTab); ok && d.ed == e {
			return d
		}
	}
	return nil
}

// ShowEditor brings an editor's window to the front, opening one for an
// editor created by a command (BOARD) or switched to (EDIT .brd).
func (a *app) ShowEditor(e *editor.Editor) {
	if d := a.tabOf(e); d != nil {
		a.selectNext = d
		return
	}
	a.addTab(newDrawingTab(a, e))
}

// CloseDrawing closes the tab of an editor (editor.Application).
func (a *app) CloseDrawing(e *editor.Editor) error {
	for _, t := range a.tabs {
		if d, ok := t.(*drawingTab); ok && d.ed == e {
			a.requestClose(t)
		}
	}
	return nil
}

func (a *app) requestClose(t tab) {
	if t.dirty() {
		a.closing = t
		return
	}
	a.removeTab(t)
}

func (a *app) removeTab(t tab) {
	for i, x := range a.tabs {
		if x == t {
			a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
			break
		}
	}
	if d, ok := t.(*drawingTab); ok {
		d.release()
		editor.Unlock(d.lockPath)
		if a.lastDrawing == d {
			a.lastDrawing = nil
		}
	}
	if tt, ok := t.(*textTab); ok {
		editor.Unlock(tt.lockPath)
	}
	if ct, ok := t.(*camTab); ok {
		ct.pv.release()
	}
	if a.current == t {
		a.current = nil
	}
}

func (a *app) anyDirty() bool {
	for _, t := range a.tabs {
		if t.dirty() {
			return true
		}
	}
	return false
}

func (a *app) quit() {
	if a.anyDirty() {
		a.confirmQuit = true
		return
	}
	a.forceQuit = true
	a.be.SetShouldClose(true)
}

func (a *app) firstDrawing() *drawingTab {
	for _, t := range a.tabs {
		if d, ok := t.(*drawingTab); ok {
			return d
		}
	}
	return nil
}

// dialogs shows the application-level modal questions.
func (a *app) dialogs() {
	modalHome = nil
	if d, ok := a.current.(*drawingTab); ok && d != nil {
		modalHome = a.viewports[tab(d)]
	} else if a.current == nil && a.lastDrawing != nil && !a.showControl {
		modalHome = a.viewports[tab(a.lastDrawing)]
	}
	defer func() { modalHome = nil }()
	if a.dirDlg != nil {
		a.dirDlg.draw(a)
	}
	if a.assignDlg != nil {
		a.assignDlg.draw(a)
	}
	if a.setDlg != nil {
		a.setDlg.draw(a)
	}
	if len(a.lockDlgs) > 0 {
		a.lockDlgs[0].draw(a)
	}
	if a.backupDlg != nil {
		a.backupDlg.draw(a)
	}
	if a.uiDlg != nil {
		a.uiDlg.draw(a)
	}
	if a.printDlg != nil {
		a.printDlg.draw(a)
	}
	if a.propDlg != nil {
		a.propDlg.draw(a)
	}
	ulpDlgs.draw() // the running ULPs' dialogs
	if a.askOpen {
		imgui.OpenPopupStr("Open file")
		a.askOpen = false
	}
	if beginModal("Open file", nil, imgui.WindowFlagsAlwaysAutoResize) {
		imgui.Text("File name (.sch, .brd, .lbr, .scr, ...):")
		imgui.SetNextItemWidth(px(500))
		enter := imgui.InputTextWithHint("##open", "path", &a.openPath, imgui.InputTextFlagsEnterReturnsTrue, nil)
		if (dialogButton0("Open") || enter) && a.openPath != "" {
			a.open(strings.Trim(a.openPath, "\"' "))
			imgui.CloseCurrentPopup()
		}
		imgui.SameLine()
		if dialogButton0("Cancel") || escPressed() {
			imgui.CloseCurrentPopup()
		}
		imgui.EndPopup()
	}
	if a.closing != nil {
		imgui.OpenPopupStr("Save changes?")
	}
	if a.closing != nil {
		centerDialogOn(a.viewports[a.closing])
	}
	if imgui.BeginPopupModalV("Save changes?", nil, imgui.WindowFlagsAlwaysAutoResize) {
		t := a.closing
		minW, minH := dialogMinSize("", imgui.Vec2{}, imgui.WindowFlagsAlwaysAutoResize)
		noteDialogWindow(a.viewports[t], true, minW, minH)
		if t == nil {
			imgui.CloseCurrentPopup()
		} else {
			imgui.Text(fmt.Sprintf("%s has been modified. Save changes?", t.title()))
			if dialogButton0("Yes") {
				if err := saveTab(t); err != nil {
					a.status = err.Error()
				} else {
					a.removeTab(t)
				}
				a.closing = nil
				imgui.CloseCurrentPopup()
			}
			imgui.SameLine()
			if dialogButton0("No") {
				a.removeTab(t)
				a.closing = nil
				imgui.CloseCurrentPopup()
			}
			imgui.SameLine()
			if dialogButton0("Cancel") || escPressed() {
				a.closing = nil
				imgui.CloseCurrentPopup()
			}
		}
		imgui.EndPopup()
	}
	if a.confirmQuit {
		imgui.OpenPopupStr("Quit Beagle?")
		a.confirmQuit = false
	}
	if imgui.IsPopupOpenStr("Quit Beagle?") {
		var vp *imgui.Viewport
		if d := a.lastDrawing; d != nil {
			vp = a.viewports[tab(d)]
		}
		centerDialogOn(vp)
	}
	if imgui.BeginPopupModalV("Quit Beagle?", nil, imgui.WindowFlagsAlwaysAutoResize) {
		var owner *imgui.Viewport
		if d := a.lastDrawing; d != nil {
			owner = a.viewports[tab(d)]
		}
		minW, minH := dialogMinSize("", imgui.Vec2{}, imgui.WindowFlagsAlwaysAutoResize)
		noteDialogWindow(owner, true, minW, minH)
		imgui.Text("Some drawings have unsaved changes.")
		if dialogButton0("Save all and quit") {
			ok := true
			for _, t := range a.tabs {
				if t.dirty() {
					if err := saveTab(t); err != nil {
						a.status = err.Error()
						ok = false
					}
				}
			}
			if ok {
				a.forceQuit = true
				a.be.SetShouldClose(true)
			}
			imgui.CloseCurrentPopup()
		}
		imgui.SameLine()
		if dialogButton0("Quit without saving") {
			a.forceQuit = true
			a.be.SetShouldClose(true)
			imgui.CloseCurrentPopup()
		}
		imgui.SameLine()
		if dialogButton0("Cancel") || escPressed() {
			imgui.CloseCurrentPopup()
		}
		imgui.EndPopup()
	}
}

func saveTab(t tab) error {
	switch x := t.(type) {
	case *drawingTab:
		return x.save("")
	case *textTab:
		return x.save()
	case *camTab:
		if x.file == "" {
			return nil
		}
		return x.save()
	}
	return nil
}

// controlPanel shows the libraries, projects, scripts and CAM jobs, like
// Eagle's control panel tree (see cptree.go), and the selected row's
// description in a Preview tab (Eagle's Home tab is Autodesk's web page);
// the search bar (cpsearch.go) under both once opened, the status bar
// at the bottom.
func (a *app) controlPanel() {
	if imgui.IsWindowFocusedV(imgui.FocusedFlagsRootAndChildWindows) && !imgui.IsPopupOpenStrV("", imgui.PopupFlagsAnyPopupId|imgui.PopupFlagsAnyPopupLevel) {
		io := imgui.CurrentIO()
		if io.KeyCtrl() && imgui.IsKeyPressedBoolV(imgui.KeyF, false) {
			a.cpOpenSearch()
		}
		if imgui.IsKeyPressedBoolV(imgui.KeyF5, false) {
			a.refreshControl()
		}
	}
	statusH := imgui.TextLineHeightWithSpacing()
	h := imgui.ContentRegionAvail().Y - statusH
	if a.cpFind != nil {
		h -= px(26) + imgui.CurrentStyle().ItemSpacing().Y
	}
	// Eagle's tree is 246 wide (eaglerc ControlPanel.Splitter.Sizes).
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: 1, Y: 1})
	imgui.BeginChildStrV("tree", imgui.Vec2{X: px(246), Y: h}, imgui.ChildFlagsBorders|imgui.ChildFlagsResizeX|imgui.ChildFlagsAlwaysUseWindowPadding, 0)
	imgui.PopStyleVar()
	a.cpDraw()
	imgui.EndChild()
	imgui.SameLine()
	imgui.BeginChildStrV("info", imgui.Vec2{X: 0, Y: h}, imgui.ChildFlagsBorders, 0)
	if imgui.BeginTabBar("##cptabs") {
		if imgui.BeginTabItem("Preview") {
			switch it := a.cpSelItem; {
			case it != nil && it.kind == cpLibItem:
				imgui.Text(it.name)
				imgui.Separator()
				imgui.TextWrapped(it.text)
			case a.selected != "":
				imgui.Text(filepath.Base(a.selected))
				imgui.Separator()
				imgui.TextWrapped(describeFile(a.selected))
			case it != nil && it.text != "":
				imgui.Text(it.name)
				imgui.Separator()
				imgui.TextWrapped(it.text)
			default:
				a.cpWelcome()
			}
			if a.status != "" {
				imgui.Separator()
				imgui.TextWrapped(a.status)
			}
			imgui.EndTabItem()
		}
		imgui.EndTabBar()
	}
	imgui.EndChild()
	if a.cpFind != nil {
		a.cpSearchBar()
	}
	a.cpStatus()
	a.cpDrawAsk()
	if a.cpDescDlg != nil && a.cpDescDlg.draw() {
		a.cpDescDlg = nil
	}
}

func (a *app) open(path string) {
	if err := a.OpenDrawing(path); err != nil {
		a.status = err.Error()
	}
}
