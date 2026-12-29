package main

import (
	"fmt"
	"html"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/ulp"
	"beagle/internal/ulp/dlg"
)

// ulpDialogs draws the dialogs of User Language Programs: it is the
// dlg.UI their interpreters show their windows with (dlg.Install). A ULP
// runs on a goroutine of its own and hands its windows over through Show;
// draw, called once a frame on the main thread, draws each as a modal
// popup on top of the one opened before it (a message box over the dialog
// whose button opened it) and sends the user's actions back.
type ulpDialogs struct {
	mu   sync.Mutex
	wins []*ulpWin
	next int
}

func newULPDialogs() *ulpDialogs { return &ulpDialogs{} }

// ulpDlgs draws the dialogs of all ULPs: call ulpDlgs.draw() once a frame
// from the application's dialogs.
var ulpDlgs = newULPDialogs()

func init() {
	installULPDialogs = func(in *ulp.Interp, d *drawingTab) { dlg.Install(in, ulpDrawingUI{ulpDlgs, d}) }
}

// ulpDrawingUI shows the windows of a ULP run in a drawing's window: they
// open over that window.
type ulpDrawingUI struct {
	u *ulpDialogs
	d *drawingTab
}

func (x ulpDrawingUI) Show(w *dlg.Window) { x.u.show(w, x.d) }

// Show takes a window of a ULP (on the ULP's goroutine).
func (u *ulpDialogs) Show(w *dlg.Window) { u.show(w, nil) }

func (u *ulpDialogs) show(w *dlg.Window, d *drawingTab) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.next++
	title := ""
	switch w.Kind {
	case dlg.DialogWindow:
		// Eagle titles a ULP's dialogs with its name: "Eagle: DRILL
		// LEGEND"; Beagle with its own.
		title = "Beagle: " + w.Dialog.Title
	case dlg.MessageWindow:
		title = "Beagle"
	case dlg.FileWindow:
		title = w.File.Title
	}
	if strings.TrimSpace(title) == "" {
		title = " "
	}
	u.wins = append(u.wins, &ulpWin{w: w, d: d, name: fmt.Sprintf("%s###ulpdlg%d", title, u.next), gen: -1,
		tabWant: map[int]int{}, scrollTo: map[int]bool{}})
}

// ulpWin is the drawing state of one window.
type ulpWin struct {
	w      *dlg.Window
	d      *drawingTab // the drawing whose ULP it is (nil: none)
	name   string      // the popup's name: the title and a hidden ID
	opened bool        // the popup is open
	asked  bool        // a native file dialog was shown for it

	vals      []dlg.Data // the values shown (the user's edits included)
	gen       int        // the window's generation they came from
	busy      bool       // the ULP is running a statement
	busySince time.Time

	pos, size imgui.Vec2 // where it was last frame
	reopen    bool       // the close box closed the popup, but the ULP keeps the dialog

	sizes    map[int]ulpSize // measured this frame, by widget ID
	tabWant  map[int]int     // a tab widget's page to select (from the ULP)
	scrollTo map[int]bool    // a list to scroll to its selection
	multi    bool            // a text edit has the keyboard (Enter is a new line)
	fileName string          // the file name field when there are no system dialogs
}

// draw draws the open windows; call it once a frame from the
// application's dialogs, outside any window.
func (u *ulpDialogs) draw() {
	u.mu.Lock()
	wins := append([]*ulpWin(nil), u.wins...)
	u.mu.Unlock()
	if len(wins) == 0 {
		return
	}
	// File dialogs are the system's own (modal: the frame waits).
	var stack []*ulpWin
	for _, uw := range wins {
		if uw.w.Kind == dlg.FileWindow && nativeDialogs {
			if !uw.asked && !uw.w.Closed() {
				uw.asked = true
				uw.w.Send(dlg.Event{Kind: dlg.EvAnswer, Str: askULPFile(uw.w.File)})
			}
			continue
		}
		stack = append(stack, uw)
	}
	u.drawStack(stack)
	u.mu.Lock()
	keep := u.wins[:0]
	for _, uw := range u.wins {
		if !uw.w.Closed() || uw.opened {
			keep = append(keep, uw)
		}
	}
	for i := len(keep); i < len(u.wins); i++ {
		u.wins[i] = nil
	}
	u.wins = keep
	u.mu.Unlock()
}

// drawStack draws the first window and, inside its popup, the rest.
func (u *ulpDialogs) drawStack(ws []*ulpWin) {
	for len(ws) > 0 && ws[0].w.Closed() && !ws[0].opened {
		ws = ws[1:]
	}
	if len(ws) == 0 {
		return
	}
	uw := ws[0]
	uw.sync()
	if !uw.opened {
		imgui.OpenPopupStr(uw.name)
		uw.opened = true
	}
	open := true
	if !uw.begin(&open) {
		uw.opened = false
		if !open && !uw.w.Closed() {
			// The close box: the ULP decides (a cancel button may keep
			// the dialog open), and the popup comes back where it was.
			uw.send(dlg.Event{Kind: dlg.EvClose})
			uw.reopen = true
		}
		return
	}
	if uw.w.Closed() {
		imgui.CloseCurrentPopup()
		imgui.EndPopup()
		uw.opened = false
		return
	}
	uw.pos, uw.size = imgui.WindowPos(), imgui.WindowSize()
	switch uw.w.Kind {
	case dlg.DialogWindow:
		uw.drawDialog()
	case dlg.MessageWindow:
		uw.drawMessage()
	case dlg.FileWindow:
		uw.drawFileField()
	}
	u.drawStack(ws[1:])
	imgui.EndPopup()
}

// sync takes the values the ULP published since the last frame.
func (uw *ulpWin) sync() {
	vals, gen, busy := uw.w.Values()
	if busy && !uw.busy {
		uw.busySince = time.Now()
	}
	uw.busy = busy
	if gen == uw.gen {
		return
	}
	first := uw.gen < 0
	uw.vals, uw.gen = vals, gen
	if uw.w.Dialog == nil {
		return
	}
	for _, w := range uw.w.Dialog.Widgets {
		switch w.Kind {
		case dlg.TabWidget:
			uw.tabWant[w.ID] = vals[w.ID].Int
		case dlg.ListView, dlg.ListBox:
			if first {
				uw.scrollTo[w.ID] = true
			}
		case dlg.TextView:
			if l := vals[w.ID].Link; l != "" && isURL(l) {
				openExternal(l)
			}
		}
	}
}

// send sends an action to the ULP, with the values as the user left them.
// The dialog takes none while the ULP is busy.
func (uw *ulpWin) send(e dlg.Event) {
	if uw.busy && e.Kind != dlg.EvClose {
		return
	}
	if uw.w.Kind == dlg.DialogWindow {
		e.Values = append([]dlg.Data(nil), uw.vals...)
	}
	uw.w.Send(e)
	if e.Kind != dlg.EvClose {
		uw.busy, uw.busySince = true, time.Now()
	}
}

// begin begins the popup: centred on the window it belongs to when it
// appears (or where it was, when it comes back after the close box), as
// big as its contents need.
func (uw *ulpWin) begin(open *bool) bool {
	vp := imgui.WindowViewport()
	if modalHome != nil && vp.ID() == imgui.MainViewport().ID() {
		vp = modalHome
	}
	if uw.d != nil && uw.w.Depth == 0 {
		if dvp := uw.d.a.viewports[tab(uw.d)]; dvp != nil {
			vp = dvp
		}
	}
	flags := imgui.WindowFlagsNoSavedSettings
	if uw.w.Kind == dlg.DialogWindow {
		min := uw.measureDialog()
		pad := imgui.CurrentStyle().WindowPadding()
		min.X += 2 * pad.X
		min.Y += 2*pad.Y + imgui.FrameHeight()
		imgui.SetNextWindowSizeConstraints(min, imgui.Vec2{X: 1e6, Y: 1e6})
		if !uw.reopen {
			imgui.SetNextWindowSizeV(min, imgui.CondAppearing)
		}
		flags |= imgui.WindowFlagsNoScrollbar | imgui.WindowFlagsNoScrollWithMouse
	} else {
		flags |= imgui.WindowFlagsAlwaysAutoResize
	}
	if imgui.IsPopupOpenStr(uw.name) {
		imgui.SetNextWindowClass(dialogClass())
		if uw.reopen {
			imgui.SetNextWindowPosV(uw.pos, imgui.CondAlways, imgui.Vec2{})
			if uw.w.Kind == dlg.DialogWindow {
				imgui.SetNextWindowSizeV(uw.size, imgui.CondAlways)
			}
			uw.reopen = false
		} else {
			c := imgui.Vec2{X: vp.Pos().X + vp.Size().X/2, Y: vp.Pos().Y + vp.Size().Y/2}
			imgui.SetNextWindowPosV(c, imgui.CondAppearing, imgui.Vec2{X: 0.5, Y: 0.5})
		}
	}
	ok := imgui.BeginPopupModalV(uw.name, open, flags)
	if ok {
		shownDialogs[itemLabel(uw.name)] = shownDialog{imgui.WindowViewport(), imgui.FrameCount()}
		minW, minH := dialogMinSize(dialogSizeKey(uw.name), imgui.Vec2{}, flags)
		noteDialogWindow(vp, true, minW, minH)
	}
	return ok
}

// --- message boxes and file names ------------------------------------------------------

func (uw *ulpWin) drawMessage() {
	m := uw.w.Message
	start := imgui.CursorScreenPos()
	iconW := float32(0)
	if m.Icon != dlg.NoIcon {
		iconW = px(32) + px(12)
		drawMessageIcon(imgui.WindowDrawList(), start, px(32), m.Icon)
	}
	spans := richSpans(m.Text, true)
	words, sz := richLayout(spans, px(480))
	imgui.SetCursorScreenPos(imgui.Vec2{X: start.X + iconW, Y: start.Y})
	textPos := imgui.CursorScreenPos()
	if href := drawRich(words, textPos, imgui.ColorU32Col(imgui.ColText)); href != "" && isURL(href) {
		openExternal(href)
	}
	imgui.Dummy(imgui.Vec2{X: max(sz.X, px(160)), Y: max(sz.Y, px(32))})
	imgui.Spacing()
	// The buttons, at the right.
	sp := imgui.CurrentStyle().ItemSpacing().X
	var widths []float32
	total := float32(0)
	for _, b := range m.Buttons {
		w := max(px(75), imgui.CalcTextSize(b.Text).X+2*imgui.CurrentStyle().FramePadding().X)
		widths = append(widths, w)
		total += w
	}
	total += sp * float32(len(widths)-1)
	right := max(imgui.ContentRegionAvail().X, iconW+sz.X)
	if x := imgui.CursorPosX() + right - total; x > imgui.CursorPosX() {
		imgui.SetCursorPosX(x)
	}
	answer := -1
	for i, b := range m.Buttons {
		if i > 0 {
			imgui.SameLine()
		}
		if dialogButton(b.Text+"##mb"+strconv.Itoa(i), imgui.Vec2{X: widths[i]}) {
			answer = i
		}
		if i == m.Default {
			min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
			imgui.WindowDrawList().AddRectV(min, max, imgui.ColorU32Col(imgui.ColNavCursor), 2, px(1.5), 0)
		}
	}
	if answer < 0 && imgui.IsWindowFocusedV(imgui.FocusedFlagsRootAndChildWindows) && !imgui.IsAnyItemActive() {
		for i, b := range m.Buttons {
			if b.Accel != 0 && accelPressed(b.Accel, false) {
				answer = i
			}
		}
	}
	switch {
	case answer >= 0:
		uw.send(dlg.Event{Kind: dlg.EvAnswer, Index: answer})
	case enterPressed():
		uw.send(dlg.Event{Kind: dlg.EvAnswer, Index: m.Default})
	case escPressed():
		uw.send(dlg.Event{Kind: dlg.EvClose})
	}
}

// drawMessageIcon draws a message box's icon: a blue disc with an "i", an
// amber triangle with a "!", a red disc with a cross.
func drawMessageIcon(dl *imgui.DrawList, at imgui.Vec2, s float32, icon dlg.Icon) {
	white := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	c := imgui.Vec2{X: at.X + s/2, Y: at.Y + s/2}
	switch icon {
	case dlg.Information:
		dl.AddCircleFilled(c, s/2, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.16, Y: 0.42, Z: 0.80, W: 1}))
		dl.AddRectFilled(imgui.Vec2{X: c.X - s*0.06, Y: c.Y - s*0.08}, imgui.Vec2{X: c.X + s*0.06, Y: c.Y + s*0.28}, white)
		dl.AddCircleFilled(imgui.Vec2{X: c.X, Y: c.Y - s*0.22}, s*0.075, white)
	case dlg.Warning:
		dl.AddTriangleFilled(imgui.Vec2{X: c.X, Y: at.Y + s*0.04}, imgui.Vec2{X: at.X + s, Y: at.Y + s*0.94},
			imgui.Vec2{X: at.X, Y: at.Y + s*0.94}, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.95, Y: 0.70, Z: 0.10, W: 1}))
		black := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.1, Y: 0.1, Z: 0.1, W: 1})
		dl.AddRectFilled(imgui.Vec2{X: c.X - s*0.05, Y: at.Y + s*0.32}, imgui.Vec2{X: c.X + s*0.05, Y: at.Y + s*0.66}, black)
		dl.AddCircleFilled(imgui.Vec2{X: c.X, Y: at.Y + s*0.78}, s*0.06, black)
	case dlg.Critical:
		dl.AddCircleFilled(c, s/2, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.82, Y: 0.18, Z: 0.16, W: 1}))
		d := s * 0.2
		dl.AddLineArgs(imgui.Vec2{X: c.X - d, Y: c.Y - d}, imgui.Vec2{X: c.X + d, Y: c.Y + d}, white, s*0.1)
		dl.AddLineArgs(imgui.Vec2{X: c.X + d, Y: c.Y - d}, imgui.Vec2{X: c.X - d, Y: c.Y + d}, white, s*0.1)
	}
}

// drawFileField asks for a file name where there are no system dialogs
// (scripted runs: tests answer it through the automation API).
func (uw *ulpWin) drawFileField() {
	f := uw.w.File
	if imgui.IsWindowAppearing() {
		uw.fileName = f.Start
	}
	what := "File name:"
	if f.Kind == dlg.Directory {
		what = "Directory:"
	}
	imgui.TextUnformatted(what)
	imgui.SetNextItemWidth(px(420))
	enter := imgui.InputTextWithHint("##ulpfile", "", &uw.fileName, imgui.InputTextFlagsEnterReturnsTrue, nil)
	noteField("field:"+strings.TrimSuffix(what, ":"), uw.fileName)
	if imgui.IsWindowAppearing() {
		imgui.SetKeyboardFocusHereV(-1)
	}
	bw := imgui.Vec2{X: px(80)}
	imgui.SetCursorPosX(imgui.CursorPosX() + px(420) - 2*bw.X - imgui.CurrentStyle().ItemSpacing().X)
	if dialogButton("OK", bw) || enter {
		uw.send(dlg.Event{Kind: dlg.EvAnswer, Str: uw.fileName})
	}
	imgui.SameLine()
	if dialogButton("Cancel", bw) || escPressed() {
		uw.send(dlg.Event{Kind: dlg.EvAnswer, Str: ""})
	}
}

// askULPFile shows the system's dialog for dlgFileOpen, dlgFileSave or
// dlgDirectory ("" when cancelled).
func askULPFile(f *dlg.FileRequest) string {
	dir, name := "", ""
	if f.Start != "" {
		if isDir(f.Start) {
			dir = f.Start
		} else {
			dir, name = filepath.Dir(f.Start), filepath.Base(f.Start)
		}
	}
	var filters []fileFilter
	defExt := ""
	for _, fl := range f.Filters() {
		var pats []string
		for _, p := range fl.Patterns {
			if p == "*" {
				p = "*.*"
			}
			pats = append(pats, p)
			if defExt == "" && strings.HasPrefix(p, "*.") && !strings.ContainsAny(p[2:], "*?") {
				defExt = p[1:]
			}
		}
		if len(pats) > 0 {
			filters = append(filters, fileFilter{fl.Name, strings.Join(pats, ";")})
		}
	}
	if len(filters) == 0 {
		filters = []fileFilter{{"All files", "*.*"}}
	}
	title := f.Title
	var p string
	var ok bool
	switch f.Kind {
	case dlg.FileOpen:
		if title == "" {
			title = "Open"
		}
		p, ok = openFileDialog(title, filters, dir)
	case dlg.FileSave:
		if title == "" {
			title = "Save"
		}
		p, ok = saveFileDialog(title, filters, dir, name, defExt)
	case dlg.Directory:
		if title == "" {
			title = "Select a directory"
		}
		p, ok = folderDialog(title)
	}
	if !ok {
		return ""
	}
	return filepath.ToSlash(p)
}

// --- dialogs: layout --------------------------------------------------------------------

// ulpSize is a dialog object's minimum size and how it takes more room
// along each axis (0 not at all, 1 when there is room, 2 eagerly), as
// Qt's size policies do in Eagle's dialogs.
type ulpSize struct {
	min  imgui.Vec2
	grow [2]int
}

func axis(v imgui.Vec2, a int) float32 {
	if a == 0 {
		return v.X
	}
	return v.Y
}

func setAxis(v *imgui.Vec2, a int, x float32) {
	if a == 0 {
		v.X = x
	} else {
		v.Y = x
	}
}

// ulpSpacing is the room between the objects of a layout.
func ulpSpacing() float32 { return px(6) }

// measureDialog measures the dialog's objects for this frame.
func (uw *ulpWin) measureDialog() imgui.Vec2 {
	uw.sizes = map[int]ulpSize{}
	return uw.measure(uw.w.Dialog.Root).min
}

func (uw *ulpWin) measure(w *dlg.Widget) ulpSize {
	s := uw.measure1(w)
	uw.sizes[w.ID] = s
	return s
}

func (uw *ulpWin) measure1(w *dlg.Widget) ulpSize {
	st := imgui.CurrentStyle()
	fh := imgui.FrameHeight()
	pad := st.FramePadding()
	var v dlg.Data
	if w.ID < len(uw.vals) {
		v = uw.vals[w.ID]
	}
	switch w.Kind {
	case dlg.VBox, dlg.TabPage:
		return uw.measureBox(w.Children, 1)
	case dlg.HBox, dlg.Cell:
		return uw.measureBox(w.Children, 0)
	case dlg.Grid:
		_, _, s := uw.gridTracks(w)
		return s
	case dlg.Group:
		in := uw.measureBox(w.Children, 1)
		in.min.X = max(in.min.X+2*px(9), imgui.CalcTextSize(w.Text).X+px(4))
		in.min.Y += imgui.TextLineHeight() + px(4) + 2*px(9)
		return in
	case dlg.TabWidget:
		var s ulpSize
		titles := float32(0)
		for _, p := range w.Children {
			ps := uw.measure(p)
			s.min.X, s.min.Y = max(s.min.X, ps.min.X), max(s.min.Y, ps.min.Y)
			s.grow[0], s.grow[1] = max(s.grow[0], ps.grow[0]), max(s.grow[1], ps.grow[1])
			titles += imgui.CalcTextSize(p.Text).X + 2*pad.X + st.ItemInnerSpacing().X
		}
		s.min.X = max(s.min.X+2*px(8), titles)
		s.min.Y += fh + st.ItemSpacing().Y + 2*px(8)
		s.grow[0] = max(s.grow[0], 1)
		return s
	case dlg.Label:
		sz := uw.labelSize(v.Str, px(600))
		return ulpSize{min: sz, grow: [2]int{1, 1}}
	case dlg.PushButton:
		// Sized to the text, as Eagle's ("OK" is small).
		return ulpSize{min: imgui.Vec2{X: max(fh*1.4, imgui.CalcTextSize(w.Text).X+2*pad.X+px(12)), Y: fh}, grow: [2]int{1, 0}}
	case dlg.CheckBox, dlg.RadioButton:
		return ulpSize{min: imgui.Vec2{X: fh + st.ItemInnerSpacing().X + imgui.CalcTextSize(w.Text).X, Y: fh}, grow: [2]int{1, 0}}
	case dlg.ComboBox:
		wid := px(60)
		for _, it := range v.Items {
			wid = max(wid, imgui.CalcTextSize(it).X)
		}
		return ulpSize{min: imgui.Vec2{X: wid + fh + 2*pad.X, Y: fh}, grow: [2]int{1, 0}}
	case dlg.IntEdit, dlg.RealEdit:
		return ulpSize{min: imgui.Vec2{X: px(80), Y: fh}, grow: [2]int{2, 0}}
	case dlg.SpinBox:
		return ulpSize{min: imgui.Vec2{X: px(70) + 2*fh, Y: fh}, grow: [2]int{1, 0}}
	case dlg.StringEdit:
		return ulpSize{min: imgui.Vec2{X: px(120), Y: fh}, grow: [2]int{2, 0}}
	case dlg.ListBox:
		wid := px(100)
		for _, it := range v.Items {
			wid = max(wid, imgui.CalcTextSize(it).X)
		}
		return ulpSize{min: imgui.Vec2{X: wid + st.ScrollbarSize() + 2*pad.X, Y: px(120)}, grow: [2]int{2, 2}}
	case dlg.ListView:
		return ulpSize{min: imgui.Vec2{X: listViewWidth(v), Y: px(150)}, grow: [2]int{2, 2}}
	case dlg.TextEdit:
		return ulpSize{min: imgui.Vec2{X: px(200), Y: px(100)}, grow: [2]int{2, 2}}
	case dlg.TextView:
		return ulpSize{min: imgui.Vec2{X: px(200), Y: px(100)}, grow: [2]int{2, 2}}
	}
	return ulpSize{}
}

// labelSize is the room a label's text takes, wrapped at most wrap wide
// when it is HTML.
func (uw *ulpWin) labelSize(text string, wrap float32) imgui.Vec2 {
	if dlg.IsHTML(text) {
		_, sz := richLayout(richSpans(text, true), wrap)
		return sz
	}
	t, _ := dlg.LabelText(text)
	return imgui.CalcTextSize(t)
}

// listViewWidth is the width of a list view's columns (up to 200 lines
// measured).
func listViewWidth(v dlg.Data) float32 {
	cell := imgui.CurrentStyle().CellPadding().X*2 + px(8)
	total := float32(0)
	for c, h := range v.Headers {
		w := imgui.CalcTextSize(h).X + px(16)
		for i, r := range v.Rows {
			if i >= 200 {
				break
			}
			for _, line := range strings.Split(r.Cols[c], "\n") {
				w = max(w, imgui.CalcTextSize(line).X)
			}
		}
		total += min(w, px(300)) + cell
	}
	return max(px(200), min(total+imgui.CurrentStyle().ScrollbarSize(), px(900)))
}

// isSpacer tells whether an object only makes room (no spacing next to it,
// as in Qt's box layouts).
func isSpacer(w *dlg.Widget) bool { return w.Kind == dlg.Stretch || w.Kind == dlg.Spacing }

func (uw *ulpWin) measureBox(children []*dlg.Widget, a int) ulpSize {
	var s ulpSize
	main, cross := float32(0), float32(0)
	n := 0
	for _, ch := range children {
		switch ch.Kind {
		case dlg.Stretch:
			uw.sizes[ch.ID] = ulpSize{}
			s.grow[a] = 2
		case dlg.Spacing:
			var cs ulpSize
			setAxis(&cs.min, a, px(float32(ch.Size)))
			uw.sizes[ch.ID] = cs
			main += px(float32(ch.Size))
		default:
			cs := uw.measure(ch)
			main += axis(cs.min, a)
			cross = max(cross, axis(cs.min, 1-a))
			s.grow[0], s.grow[1] = max(s.grow[0], cs.grow[0]), max(s.grow[1], cs.grow[1])
			n++
		}
	}
	if n > 1 {
		main += ulpSpacing() * float32(n-1)
	}
	setAxis(&s.min, a, main)
	setAxis(&s.min, 1-a, cross)
	return s
}

// gridTracks measures a grid: its columns' and rows' minimum sizes and
// growth. Rows and columns without cells take no room.
func (uw *ulpWin) gridTracks(w *dlg.Widget) (cols, rows []ulpTrack, s ulpSize) {
	nr, nc := 0, 0
	for _, c := range w.Children {
		nr, nc = max(nr, c.Row2+1), max(nc, c.Col2+1)
	}
	cols, rows = make([]ulpTrack, nc), make([]ulpTrack, nr)
	var cells []ulpSize
	for _, c := range w.Children {
		cs := uw.measure(c)
		cells = append(cells, cs)
		for i := c.Col; i <= c.Col2; i++ {
			cols[i].used = true
			cols[i].grow = max(cols[i].grow, cs.grow[0])
		}
		for i := c.Row; i <= c.Row2; i++ {
			rows[i].used = true
			rows[i].grow = max(rows[i].grow, cs.grow[1])
		}
		if c.Col == c.Col2 {
			cols[c.Col].min = max(cols[c.Col].min, cs.min.X)
		}
		if c.Row == c.Row2 {
			rows[c.Row].min = max(rows[c.Row].min, cs.min.Y)
		}
	}
	// Spanning cells widen the tracks they span when these are too
	// narrow.
	for i, c := range w.Children {
		if c.Col != c.Col2 {
			spread(cols[c.Col:c.Col2+1], cells[i].min.X)
		}
		if c.Row != c.Row2 {
			spread(rows[c.Row:c.Row2+1], cells[i].min.Y)
		}
	}
	s.min.X, s.grow[0] = trackSum(cols)
	s.min.Y, s.grow[1] = trackSum(rows)
	return cols, rows, s
}

// ulpTrack is a grid column or row.
type ulpTrack struct {
	min, size float32
	grow      int
	used      bool
}

// spread widens tracks to hold a spanning cell.
func spread(ts []ulpTrack, need float32) {
	have, n := float32(0), 0
	for _, t := range ts {
		if t.used {
			have += t.min
			n++
		}
	}
	have += ulpSpacing() * float32(max(n-1, 0))
	if have >= need || n == 0 {
		return
	}
	add := (need - have) / float32(n)
	for i := range ts {
		if ts[i].used {
			ts[i].min += add
		}
	}
}

func trackSum(ts []ulpTrack) (float32, int) {
	sum, n, g := float32(0), 0, 0
	for _, t := range ts {
		if t.used {
			sum += t.min
			n++
			g = max(g, t.grow)
		}
	}
	if n > 1 {
		sum += ulpSpacing() * float32(n-1)
	}
	return sum, g
}

// share hands out extra room: to the eager takers, else to those that
// take room when there is some.
func share(extra float32, sizes []float32, grow []int, factors []int) {
	if extra <= 0 {
		return
	}
	fsum := 0
	for _, f := range factors {
		fsum += f
	}
	if fsum > 0 {
		for i, f := range factors {
			sizes[i] += extra * float32(f) / float32(fsum)
		}
		return
	}
	for _, level := range []int{2, 1} {
		n := 0
		for _, g := range grow {
			if g == level {
				n++
			}
		}
		if n == 0 {
			continue
		}
		for i, g := range grow {
			if g == level {
				sizes[i] += extra / float32(n)
			}
		}
		return
	}
}

// ulpRect is where an object goes.
type ulpRect struct{ min, size imgui.Vec2 }

func (uw *ulpWin) drawDialog() {
	uw.multi = false
	disabled := uw.busy && time.Since(uw.busySince) > 300*time.Millisecond
	if disabled {
		imgui.BeginDisabled()
	}
	origin := imgui.CursorScreenPos()
	avail := imgui.ContentRegionAvail()
	root := uw.w.Dialog.Root
	min := uw.sizes[root.ID].min
	r := ulpRect{origin, imgui.Vec2{X: max(avail.X, min.X), Y: max(avail.Y, min.Y)}}
	uw.place(root, r)
	imgui.SetCursorScreenPos(origin)
	imgui.Dummy(r.size)
	if disabled {
		imgui.EndDisabled()
	}
	if uw.busy {
		return
	}
	d := uw.w.Dialog
	switch {
	case enterPressed() && !uw.multi:
		if b := d.DefaultButton(); b != nil {
			uw.send(dlg.Event{Kind: dlg.EvClick, Widget: b.ID})
		}
	case escPressed():
		uw.send(dlg.Event{Kind: dlg.EvClose})
	}
}

// place lays an object out in its rectangle and draws it.
func (uw *ulpWin) place(w *dlg.Widget, r ulpRect) {
	switch w.Kind {
	case dlg.VBox, dlg.TabPage:
		uw.placeBox(w.Children, 1, r)
	case dlg.HBox, dlg.Cell:
		uw.placeBox(w.Children, 0, r)
	case dlg.Grid:
		uw.placeGrid(w, r)
	case dlg.Group:
		uw.drawGroup(w, r)
	case dlg.TabWidget:
		uw.drawTabs(w, r)
	case dlg.Stretch, dlg.Spacing:
	default:
		imgui.PushIDInt(int32(w.ID))
		uw.drawWidget(w, r)
		imgui.PopID()
	}
}

func (uw *ulpWin) placeBox(children []*dlg.Widget, a int, r ulpRect) {
	n := len(children)
	sizes := make([]float32, n)
	grow := make([]int, n)
	factors := make([]int, n)
	used := float32(0)
	nonEmpty := 0
	for i, ch := range children {
		s := uw.sizes[ch.ID]
		sizes[i] = axis(s.min, a)
		used += sizes[i]
		switch ch.Kind {
		case dlg.Stretch:
			grow[i], factors[i] = 2, max(ch.Factor, 0)
		case dlg.Spacing:
		default:
			grow[i] = s.grow[a]
			nonEmpty++
		}
	}
	if nonEmpty > 1 {
		used += ulpSpacing() * float32(nonEmpty-1)
	}
	share(axis(r.size, a)-used, sizes, grow, factors)
	pos := axis(r.min, a)
	seen := false
	for i, ch := range children {
		if !isSpacer(ch) {
			if seen {
				pos += ulpSpacing()
			}
			seen = true
		}
		s := uw.sizes[ch.ID]
		var cr ulpRect
		setAxis(&cr.min, a, pos)
		setAxis(&cr.size, a, sizes[i])
		cross, crossPos := axis(r.size, 1-a), axis(r.min, 1-a)
		if s.grow[1-a] == 0 && !ch.Kind.IsLayout() {
			// A fixed object sits in the middle across the layout.
			c := axis(s.min, 1-a)
			crossPos += (cross - c) / 2
			cross = c
		}
		setAxis(&cr.min, 1-a, crossPos)
		setAxis(&cr.size, 1-a, cross)
		uw.place(ch, cr)
		pos += sizes[i]
	}
}

func (uw *ulpWin) placeGrid(w *dlg.Widget, r ulpRect) {
	cols, rows, _ := uw.gridTracks(w)
	lay := func(ts []ulpTrack, total, start float32) {
		sizes := make([]float32, len(ts))
		grow := make([]int, len(ts))
		used, n := float32(0), 0
		for i, t := range ts {
			if t.used {
				sizes[i], grow[i] = t.min, t.grow
				used += t.min
				n++
			} else {
				grow[i] = -1
			}
		}
		used += ulpSpacing() * float32(max(n-1, 0))
		share(total-used, sizes, grow, make([]int, len(ts)))
		pos := start
		for i := range ts {
			ts[i].size, ts[i].min = sizes[i], pos // min now holds the track's start
			if ts[i].used {
				pos += sizes[i] + ulpSpacing()
			}
		}
	}
	lay(cols, r.size.X, r.min.X)
	lay(rows, r.size.Y, r.min.Y)
	for _, c := range w.Children {
		x0, y0 := cols[c.Col].min, rows[c.Row].min
		x1 := cols[c.Col2].min + cols[c.Col2].size
		y1 := rows[c.Row2].min + rows[c.Row2].size
		uw.place(c, ulpRect{imgui.Vec2{X: x0, Y: y0}, imgui.Vec2{X: x1 - x0, Y: y1 - y0}})
	}
}

// drawGroup draws a group as Eagle's Qt shows one on Windows, its title
// above a frame around the contents, and lays out its objects inside.
func (uw *ulpWin) drawGroup(w *dlg.Widget, r ulpRect) {
	dl := imgui.WindowDrawList()
	lh := imgui.TextLineHeight()
	top := r.min.Y + lh + px(4)
	dl.AddRectV(imgui.Vec2{X: r.min.X, Y: top}, imgui.Vec2{X: r.min.X + r.size.X, Y: r.min.Y + r.size.Y},
		imgui.ColorU32Col(imgui.ColBorder), px(2), 1, 0)
	if w.Text != "" {
		dl.AddTextVec2(imgui.Vec2{X: r.min.X + px(2), Y: r.min.Y}, imgui.ColorU32Col(imgui.ColText), w.Text)
	}
	in := ulpRect{imgui.Vec2{X: r.min.X + px(9), Y: top + px(9)},
		imgui.Vec2{X: r.size.X - 2*px(9), Y: r.size.Y - (top - r.min.Y) - 2*px(9)}}
	uw.placeBox(w.Children, 1, in)
}

// drawTabs draws a tab widget: its tab bar and the page shown.
func (uw *ulpWin) drawTabs(w *dlg.Widget, r ulpRect) {
	imgui.SetCursorScreenPos(r.min)
	imgui.PushIDInt(int32(w.ID))
	defer imgui.PopID()
	if !imgui.BeginChildStrV("##tabs", r.size, 0, imgui.WindowFlagsNoScrollbar|imgui.WindowFlagsNoScrollWithMouse) {
		imgui.EndChild()
		return
	}
	want, hasWant := uw.tabWant[w.ID]
	if imgui.BeginTabBarV("##bar", 0) {
		for i, p := range w.Children {
			if p.Kind != dlg.TabPage {
				continue
			}
			var flags imgui.TabItemFlags
			if hasWant && want == i {
				flags |= imgui.TabItemFlagsSetSelected
			}
			open := imgui.BeginTabItemV(p.Text+"##page"+strconv.Itoa(i), nil, flags)
			noteShown("tab:"+p.Text, imgui.ItemRectMin(), imgui.ItemRectMax(), open)
			if open {
				tabUnderline()
				if w.ID < len(uw.vals) {
					uw.vals[w.ID].Int = i
				}
				start := imgui.CursorScreenPos()
				end := imgui.Vec2{X: r.min.X + r.size.X, Y: r.min.Y + r.size.Y}
				imgui.WindowDrawList().AddRect(imgui.Vec2{X: r.min.X, Y: start.Y - 1}, end, imgui.ColorU32Col(imgui.ColBorder))
				in := ulpRect{imgui.Vec2{X: r.min.X + px(8), Y: start.Y + px(8)},
					imgui.Vec2{X: r.size.X - 2*px(8), Y: end.Y - start.Y - 2*px(8)}}
				uw.place(p, in)
				imgui.EndTabItem()
			}
			if accelPressed(p.Accel, true) {
				uw.tabWant[w.ID] = i
				hasWant = false
			}
		}
		imgui.EndTabBar()
	}
	if hasWant {
		delete(uw.tabWant, w.ID)
	}
	imgui.EndChild()
}

// --- dialogs: objects ---------------------------------------------------------------------

// fieldName is how the automation API names a value object: by the label
// before it, else by its kind and number.
func (uw *ulpWin) fieldName(w *dlg.Widget) string {
	ws := uw.w.Dialog.Widgets
	for i := w.ID - 1; i > 0 && i < len(uw.vals); i-- {
		switch ws[i].Kind {
		case dlg.Cell, dlg.HBox, dlg.VBox, dlg.Grid, dlg.Stretch, dlg.Spacing:
			continue // the label may be in the cell or box before
		case dlg.Label:
			t, _ := dlg.LabelText(uw.vals[i].Str)
			if t = strings.TrimSpace(t); t != "" && !dlg.IsHTML(t) {
				return strings.TrimSuffix(t, ":")
			}
		}
		break
	}
	n := 0
	for _, x := range ws[:w.ID] {
		if x.Kind == w.Kind {
			n++
		}
	}
	return fmt.Sprintf("%v%d", w.Kind, n+1)
}

func (uw *ulpWin) drawWidget(w *dlg.Widget, r ulpRect) {
	if w.ID >= len(uw.vals) {
		return
	}
	v := &uw.vals[w.ID]
	imgui.SetCursorScreenPos(r.min)
	switch w.Kind {
	case dlg.Label:
		uw.drawLabel(v.Str, r)
	case dlg.PushButton:
		clicked := dialogButton(w.Text+"##b", r.size)
		if w.Default {
			imgui.WindowDrawList().AddRectV(imgui.ItemRectMin(), imgui.ItemRectMax(), imgui.ColorU32Col(imgui.ColNavCursor), 2, px(1.5), 0)
		}
		if clicked || accelPressed(w.Accel, true) {
			uw.send(dlg.Event{Kind: dlg.EvClick, Widget: w.ID})
		}
	case dlg.CheckBox:
		on := v.Int != 0
		changed := checkbox(w.Text+"##c", &on)
		if !changed && accelPressed(w.Accel, true) {
			on, changed = !on, true
		}
		if changed {
			v.Int = 0
			if on {
				v.Int = 1
			}
			if w.Action {
				uw.send(dlg.Event{Kind: dlg.EvChange, Widget: w.ID})
			}
		}
	case dlg.RadioButton:
		if radio(w.Text+"##r", v.Int == w.Index) || accelPressed(w.Accel, true) {
			for _, x := range uw.w.Dialog.Widgets {
				if x.Kind == dlg.RadioButton && x.Group == w.Group {
					uw.vals[x.ID].Int = w.Index
				}
			}
			if w.Action {
				uw.send(dlg.Event{Kind: dlg.EvChange, Widget: w.ID})
			}
		}
	case dlg.ComboBox:
		uw.drawCombo(w, v, r)
	case dlg.ListBox:
		uw.drawListBox(w, v, r)
	case dlg.ListView:
		uw.drawListView(w, v, r)
	case dlg.IntEdit, dlg.SpinBox:
		n := int32(v.Int)
		imgui.SetNextItemWidth(r.size.X)
		step := int32(0)
		if w.Kind == dlg.SpinBox {
			step = 1
		}
		edited := false
		if step != 0 {
			edited = spinInt("##i", &n, step)
		} else {
			edited = imgui.InputIntV("##i", &n, 0, 0, 0)
		}
		if edited {
			v.Int = int(n)
			if w.Kind == dlg.SpinBox {
				v.Int = min(max(v.Int, w.IntMin), w.IntMax)
			}
		}
		if imgui.IsItemDeactivatedAfterEdit() {
			v.Int = min(max(v.Int, w.IntMin), w.IntMax)
		}
		noteField("field:"+uw.fieldName(w), strconv.Itoa(v.Int))
	case dlg.RealEdit:
		imgui.SetNextItemWidth(r.size.X)
		imgui.InputDoubleV("##f", &v.Real, 0, 0, "%g", 0)
		if imgui.IsItemDeactivatedAfterEdit() {
			v.Real = min(max(v.Real, w.RealMin), w.RealMax)
		}
		noteField("field:"+uw.fieldName(w), strconv.FormatFloat(v.Real, 'g', -1, 64))
	case dlg.StringEdit:
		wid := r.size.X
		if w.History {
			wid -= imgui.FrameHeight()
		}
		imgui.SetNextItemWidth(wid)
		imgui.InputTextWithHint("##s", "", &v.Str, 0, nil)
		noteField("field:"+uw.fieldName(w), v.Str)
		if w.History {
			imgui.SameLineV(0, 0)
			imgui.SetNextWindowClass(popupClass())
			if popupShadow(imgui.BeginComboV("##hist", "", imgui.ComboFlagsNoPreview|imgui.ComboFlagsPopupAlignLeft)) {
				for i, h := range v.History {
					if selectableV(h+"##h"+strconv.Itoa(i), h == v.Str, 0, imgui.Vec2{}) {
						v.Str = h
					}
				}
				imgui.EndCombo()
			}
		}
	case dlg.TextEdit:
		imgui.InputTextMultiline("##t", &v.Str, r.size, 0, nil)
		if imgui.IsItemActive() {
			uw.multi = true
		}
		noteField("field:"+uw.fieldName(w), v.Str)
	case dlg.TextView:
		uw.drawTextView(w, v, r)
	}
}

// drawLabel draws a label's text (HTML or plain) in the middle of its
// height, at the left.
func (uw *ulpWin) drawLabel(text string, r ulpRect) {
	col := imgui.ColorU32Col(imgui.ColText)
	if dlg.IsHTML(text) {
		words, sz := richLayout(richSpans(text, true), r.size.X)
		at := imgui.Vec2{X: r.min.X, Y: r.min.Y + max(0, (r.size.Y-sz.Y)/2)}
		if href := drawRich(words, at, col); href != "" && isURL(href) {
			openExternal(href)
		}
		return
	}
	t, _ := dlg.LabelText(text)
	sz := imgui.CalcTextSize(t)
	imgui.WindowDrawList().AddTextVec2(imgui.Vec2{X: r.min.X, Y: r.min.Y + max(0, (r.size.Y-sz.Y)/2)}, col, t)
}

func (uw *ulpWin) drawCombo(w *dlg.Widget, v *dlg.Data, r ulpRect) {
	preview := ""
	if v.Int >= 0 && v.Int < len(v.Items) {
		preview = v.Items[v.Int]
	}
	noteButton("combo:"+uw.fieldName(w), r.min, imgui.Vec2{X: r.min.X + r.size.X, Y: r.min.Y + imgui.FrameHeight()})
	imgui.SetNextItemWidth(r.size.X)
	if beginCombo("##combo", preview) {
		for i, it := range v.Items {
			if selectableV(it+"##ci"+strconv.Itoa(i), i == v.Int, 0, imgui.Vec2{}) && i != v.Int {
				v.Int = i
				if w.Action {
					uw.send(dlg.Event{Kind: dlg.EvChange, Widget: w.ID})
				}
			}
			if i == v.Int && imgui.IsWindowAppearing() {
				imgui.SetItemDefaultFocus()
			}
		}
		imgui.EndCombo()
	}
}

// selectRow selects a list's entry: the list's statement runs when it
// asks dlgSelectionChanged.
func (uw *ulpWin) selectRow(w *dlg.Widget, v *dlg.Data, index int) {
	if v.Int == index {
		return
	}
	v.Int = index
	if w.SelAction {
		uw.send(dlg.Event{Kind: dlg.EvSelect, Widget: w.ID})
	}
}

func (uw *ulpWin) drawListBox(w *dlg.Widget, v *dlg.Data, r ulpRect) {
	if !imgui.BeginListBoxV("##list", r.size) {
		return
	}
	for i, it := range v.Items {
		if selectableV(it+"##li"+strconv.Itoa(i), i == v.Int, imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
			uw.selectRow(w, v, i)
			if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) && w.Action {
				uw.busy = false // the selection's own event may be pending: the double click still counts
				uw.send(dlg.Event{Kind: dlg.EvActivate, Widget: w.ID})
			}
		}
		if i == v.Int && uw.scrollTo[w.ID] {
			imgui.SetScrollHereYV(0.5)
		}
	}
	delete(uw.scrollTo, w.ID)
	imgui.EndListBox()
}

func (uw *ulpWin) drawListView(w *dlg.Widget, v *dlg.Data, r ulpRect) {
	n := int32(max(len(v.Headers), 1))
	// As Eagle's (Qt) list views: a frame, no lines between cells, rows
	// one text line high.
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsNoBordersInBody | imgui.TableFlagsScrollY | imgui.TableFlagsScrollX |
		imgui.TableFlagsResizable | imgui.TableFlagsReorderable | imgui.TableFlagsSortable
	imgui.PushStyleVarVec2(imgui.StyleVarCellPadding, imgui.Vec2{X: px(4), Y: 0})
	defer imgui.PopStyleVar()
	if v.Sort == 0 {
		flags |= imgui.TableFlagsSortTristate
	}
	if !imgui.BeginTableV("##view", n, flags, r.size, 0) {
		return
	}
	imgui.TableSetupScrollFreeze(0, 1)
	sortCol := v.Sort
	if sortCol < 0 {
		sortCol = -sortCol
	}
	for c, h := range v.Headers {
		cf := imgui.TableColumnFlagsWidthFixed
		if c == sortCol-1 {
			cf |= imgui.TableColumnFlagsDefaultSort
			if v.Sort < 0 {
				cf |= imgui.TableColumnFlagsPreferSortDescending
			}
		}
		wid := imgui.CalcTextSize(h).X + px(16)
		for i, row := range v.Rows {
			if i >= 200 {
				break
			}
			for _, line := range strings.Split(row.Cols[c], "\n") {
				wid = max(wid, imgui.CalcTextSize(line).X)
			}
		}
		imgui.TableSetupColumnV(h+"##col"+strconv.Itoa(c), cf, min(wid, px(300)), imgui.ID(c))
	}
	imgui.TableHeadersRow()
	if sp := imgui.TableGetSortSpecs(); sp != nil {
		if sp.SpecsCount() > 0 {
			s := sp.Specs()
			v.Sort = int(s.ColumnIndex()) + 1
			if s.SortDirection() == imgui.SortDirectionDescending {
				v.Sort = -v.Sort
			}
		} else {
			v.Sort = 0
		}
	}
	rows := dlg.SortRows(v.Rows, v.Sort, v.Numeric)
	lh := imgui.TextLineHeight()
	for _, row := range rows {
		imgui.TableNextRow()
		imgui.TableNextColumn()
		lines := 1
		for _, c := range row.Cols {
			lines = max(lines, strings.Count(c, "\n")+1)
		}
		sel := row.Index == v.Int
		label := row.Cols[0]
		if label == "" {
			label = " "
		}
		if selectableV(label+"##row"+strconv.Itoa(row.Index), sel,
			imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{Y: lh * float32(lines)}) {
			uw.selectRow(w, v, row.Index)
			if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) && w.Action {
				uw.busy = false
				uw.send(dlg.Event{Kind: dlg.EvActivate, Widget: w.ID})
			}
		}
		if sel && uw.scrollTo[w.ID] {
			imgui.SetScrollHereYV(0.5)
		}
		for _, c := range row.Cols[1:] {
			imgui.TableNextColumn()
			imgui.TextUnformatted(c)
		}
	}
	delete(uw.scrollTo, w.ID)
	imgui.EndTable()
}

func (uw *ulpWin) drawTextView(w *dlg.Widget, v *dlg.Data, r ulpRect) {
	if !imgui.BeginChildStrV("##view", r.size, imgui.ChildFlagsBorders, 0) {
		imgui.EndChild()
		return
	}
	wrap := imgui.ContentRegionAvail().X
	words, sz := richLayout(richSpans(v.Str, true), wrap)
	at := imgui.CursorScreenPos()
	href := drawRich(words, at, imgui.ColorU32Col(imgui.ColText))
	imgui.Dummy(imgui.Vec2{X: 1, Y: sz.Y})
	imgui.EndChild()
	switch {
	case href == "":
	case w.Link:
		uw.send(dlg.Event{Kind: dlg.EvLink, Widget: w.ID, Str: href})
	case isURL(href):
		openExternal(href)
	}
}

// accelPressed tells whether an object's hotkey was pressed: with Alt in
// dialogs, alone (or with Alt) in message boxes.
func accelPressed(r rune, alt bool) bool {
	if r == 0 || !imgui.IsWindowFocusedV(imgui.FocusedFlagsRootAndChildWindows) {
		return false
	}
	io := imgui.CurrentIO()
	if alt && !io.KeyAlt() {
		return false
	}
	var k imgui.Key
	switch {
	case r >= 'a' && r <= 'z':
		k = imgui.KeyA + imgui.Key(r-'a')
	case r >= '0' && r <= '9':
		k = imgui.Key0 + imgui.Key(r-'0')
	default:
		return false
	}
	return imgui.IsKeyPressedBool(k)
}

// --- rich text ----------------------------------------------------------------------------

// richSpan is a word of a text: HTML (the subset Eagle's labels, text
// views and message boxes understand) or plain.
type richSpan struct {
	text   string
	href   string // a link's target
	bold   bool
	space  bool   // a space before it
	brk    int    // line breaks before it: 1 a new line, 2 a new paragraph
	color  uint32 // <font color> (0: the text's)
	italic bool
	hr     bool // a horizontal rule (<hr>), the text's width
}

// richSpans splits a text into words; plain text keeps its lines (and,
// without wrap, each line is one word).
func richSpans(s string, wrap bool) []richSpan {
	if !dlg.IsHTML(s) {
		var out []richSpan
		for i, line := range strings.Split(s, "\n") {
			line = strings.ReplaceAll(line, "\t", "    ")
			brk := 0
			if i > 0 {
				brk = 1
			}
			if !wrap {
				out = append(out, richSpan{text: line, brk: brk})
				continue
			}
			// Split at each space, so that runs of spaces stay.
			words := strings.Split(line, " ")
			for j, wd := range words {
				sp := richSpan{text: wd, space: j > 0}
				if j == 0 {
					sp.brk = brk
				}
				out = append(out, sp)
			}
		}
		return out
	}
	var out []richSpan
	bold, pre := 0, 0
	href := ""
	brk, space := 0, false
	var lists []int     // the open lists' counters (-1 for bullets)
	var colors []uint32 // the open <font color>s
	italic := 0
	emit := func(word string) {
		var col uint32
		if n := len(colors); n > 0 {
			col = colors[n-1]
		}
		out = append(out, richSpan{text: word, href: href, bold: bold > 0, space: space && brk == 0 && len(out) > 0, brk: brk,
			color: col, italic: italic > 0})
		brk, space = 0, false
	}
	para := func(n int) {
		if len(out) > 0 {
			brk = max(brk, n)
		}
		space = false
	}
	for s != "" {
		if s[0] == '<' {
			j := strings.IndexByte(s, '>')
			if j < 0 {
				emit(s)
				break
			}
			tag := s[1:j]
			s = s[j+1:]
			closing := strings.HasPrefix(tag, "/")
			tag = strings.TrimPrefix(tag, "/")
			name := strings.ToLower(strings.Fields(tag + " ")[0])
			name = strings.TrimSuffix(name, "/")
			// A stray "<" ("</<i>" in drillegend-stack.ulp) is ignored, as
			// Qt does.
			name = strings.TrimLeft(name, "<")
			switch name {
			case "br":
				if len(out) > 0 {
					brk++
				}
			case "hr":
				// A line across the text, as Qt draws it.
				para(1)
				out = append(out, richSpan{hr: true, brk: max(brk, 1)})
				brk, space = 1, false
			case "font":
				if closing {
					if len(colors) > 0 {
						colors = colors[:len(colors)-1]
					}
				} else {
					c, _ := htmlColor(tagAttr(tag, "color"))
					if n := len(colors); c == 0 && n > 0 {
						c = colors[n-1]
					}
					colors = append(colors, c)
				}
			case "p", "div", "center", "blockquote", "table", "dl", "html", "body":
				para(2)
			case "h1", "h2", "h3", "h4", "h5", "h6":
				para(2)
				if closing {
					bold--
				} else {
					bold++
				}
			case "pre":
				para(2)
				if closing {
					pre--
				} else {
					pre++
				}
			case "ul", "ol":
				para(2)
				if closing {
					if len(lists) > 0 {
						lists = lists[:len(lists)-1]
					}
				} else if name == "ol" {
					lists = append(lists, 0)
				} else {
					lists = append(lists, -1)
				}
			case "li":
				if !closing {
					para(1)
					mark := "•"
					if n := len(lists); n > 0 && lists[n-1] >= 0 {
						lists[n-1]++
						mark = strconv.Itoa(lists[n-1]) + "."
					}
					emit(strings.Repeat("    ", max(len(lists)-1, 0)) + mark)
					space = true
				}
			case "tr", "dt", "dd":
				para(1)
			case "td", "th":
				space = true
				if name == "th" {
					if closing {
						bold--
					} else {
						bold++
					}
				}
			case "b", "strong":
				if closing {
					bold--
				} else {
					bold++
				}
			case "i", "em":
				if closing {
					italic = max(italic-1, 0)
				} else {
					italic++
				}
			case "a":
				if closing {
					href = ""
				} else {
					href = tagAttr(tag, "href")
				}
			}
			bold = max(bold, 0)
			pre = max(pre, 0)
			continue
		}
		j := strings.IndexByte(s, '<')
		if j < 0 {
			j = len(s)
		}
		text := html.UnescapeString(s[:j])
		s = s[j:]
		if pre > 0 {
			for i, line := range strings.Split(text, "\n") {
				if i > 0 {
					brk++
				}
				if line != "" {
					emit(strings.ReplaceAll(line, "\t", "    "))
				}
			}
			continue
		}
		if text != "" && isSpaceASCII(text[0]) {
			space = true
		}
		words := strings.FieldsFunc(text, func(r rune) bool { return r < 128 && isSpaceASCII(byte(r)) })
		for i, wd := range words {
			if i > 0 {
				space = true
			}
			emit(strings.ReplaceAll(wd, " ", " "))
		}
		if text != "" && isSpaceASCII(text[len(text)-1]) {
			space = true
		}
	}
	return out
}

func isSpaceASCII(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// tagAttr is an attribute of an HTML tag ("a href='x'").
func tagAttr(tag, name string) string {
	// Spaces around "=" are allowed (drillegend-stack.ulp's
	// <font color = "blue">).
	tag = regexp.MustCompile(`\s*=\s*`).ReplaceAllString(tag, "=")
	low := strings.ToLower(tag)
	i := strings.Index(low, name+"=")
	if i < 0 {
		return ""
	}
	v := tag[i+len(name)+1:]
	if v != "" && (v[0] == '"' || v[0] == '\'') {
		if j := strings.IndexByte(v[1:], v[0]); j >= 0 {
			return v[1 : j+1]
		}
		return v[1:]
	}
	if j := strings.IndexAny(v, " \t>"); j >= 0 {
		return v[:j]
	}
	return v
}

// richWord is a word placed in a text.
type richWord struct {
	span *richSpan
	at   imgui.Vec2 // relative to the text's top left
	w    float32
}

// richLayout places the words in lines at most wrap wide (0: no wrapping).
func richLayout(spans []richSpan, wrap float32) ([]richWord, imgui.Vec2) {
	lh := imgui.TextLineHeight()
	var out []richWord
	var size imgui.Vec2
	y := float32(0)
	// Words are placed by measuring the line up to them (measuring each
	// word alone rounds every width up, which makes the spaces too wide).
	line, extra := "", float32(0) // the line so far, the bold words' extra width
	for i := range spans {
		s := &spans[i]
		if s.brk > 0 {
			y += lh
			if s.brk > 1 {
				y += lh * 0.5 * float32(s.brk-1)
			}
			line, extra = "", 0
		}
		sep := ""
		if s.space {
			sep = " "
		}
		bold := float32(0)
		if f := uiFace(s.bold, s.italic); f != nil {
			// The face's own width, beyond the line's in the default font.
			bold = faceWidth(f, s.text) - imgui.CalcTextSize(s.text).X
		} else if s.bold {
			bold = 1
		}
		start := imgui.CalcTextSize(line+sep).X + extra
		end := imgui.CalcTextSize(line+sep+s.text).X + extra + bold
		if wrap > 0 && line != "" && end > wrap {
			y += lh
			line, extra, sep = "", 0, ""
			start, end = 0, imgui.CalcTextSize(s.text).X+bold
		}
		out = append(out, richWord{span: s, at: imgui.Vec2{X: start, Y: y}, w: end - start})
		line += sep + s.text
		extra += bold
		size.X = max(size.X, end)
	}
	if len(spans) > 0 {
		size.Y = y + lh
	}
	for i := range out {
		if out[i].span.hr {
			out[i].w = max(size.X, wrap)
		}
	}
	return out, size
}

// htmlColor reads an HTML color: "#rrggbb" or a name.
func htmlColor(s string) (uint32, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	named := map[string]string{"red": "#ff0000", "green": "#008000", "blue": "#0000ff", "black": "#000000",
		"white": "#ffffff", "gray": "#808080", "grey": "#808080", "yellow": "#ffff00", "orange": "#ffa500",
		"purple": "#800080", "maroon": "#800000", "navy": "#000080", "darkred": "#8b0000", "darkgreen": "#006400",
		"darkblue": "#00008b", "magenta": "#ff00ff", "cyan": "#00ffff", "brown": "#a52a2a", "olive": "#808000",
		"teal": "#008080", "lime": "#00ff00", "silver": "#c0c0c0", "fuchsia": "#ff00ff", "aqua": "#00ffff"}
	if n, ok := named[s]; ok {
		s = n
	}
	if len(s) != 7 || s[0] != '#' {
		return 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, false
	}
	r, g, b := float32(v>>16&0xff)/255, float32(v>>8&0xff)/255, float32(v&0xff)/255
	return imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: r, Y: g, Z: b, W: 1}), true
}

// drawRich draws placed words; it returns the target of a link clicked.
func drawRich(words []richWord, at imgui.Vec2, col uint32) string {
	dl := imgui.WindowDrawList()
	link := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.1, Y: 0.3, Z: 0.85, W: 1})
	lh := imgui.TextLineHeight()
	clicked := ""
	hoverable := imgui.IsWindowHoveredV(imgui.HoveredFlagsChildWindows)
	for _, wd := range words {
		p := imgui.Vec2{X: at.X + wd.at.X, Y: at.Y + wd.at.Y}
		if wd.span.hr {
			y := p.Y + lh/2
			dl.AddLine(imgui.Vec2{X: p.X, Y: y}, imgui.Vec2{X: p.X + wd.w, Y: y}, imgui.ColorU32Col(imgui.ColBorder))
			continue
		}
		c := col
		if wd.span.color != 0 {
			c = wd.span.color
		}
		if wd.span.href != "" {
			c = link
			dl.AddLine(imgui.Vec2{X: p.X, Y: p.Y + lh - 1}, imgui.Vec2{X: p.X + wd.w, Y: p.Y + lh - 1}, link)
			if hoverable && imgui.IsMouseHoveringRect(p, imgui.Vec2{X: p.X + wd.w, Y: p.Y + lh}) {
				imgui.SetMouseCursor(imgui.MouseCursorHand)
				if imgui.IsMouseClickedBool(imgui.MouseButtonLeft) {
					clicked = wd.span.href
				}
			}
		}
		if f := uiFace(wd.span.bold, wd.span.italic); f != nil {
			drawFaceText(dl, f, p, c, wd.span.text)
			continue
		}
		dl.AddTextVec2(p, c, wd.span.text)
		if wd.span.bold {
			dl.AddTextVec2(imgui.Vec2{X: p.X + 1, Y: p.Y}, c, wd.span.text)
		}
	}
	return clicked
}

// isURL tells whether a link leaves Beagle (a web page, a mail, a file).
func isURL(s string) bool {
	l := strings.ToLower(s)
	for _, p := range []string{"http://", "https://", "ftp://", "mailto:", "file:"} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

// openExternal opens a link with the system's program for it.
func openExternal(u string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	_ = cmd.Start()
}
