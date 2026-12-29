package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/go-gl/gl/v3.3-core/gl"

	"beagle/internal/geom"
)

// inputEvent is a scripted input for automated checks of mouse workflows
// (-events): at a frame, move the mouse to a world point of the first
// drawing, press or release a button, hold a modifier, or save a
// screenshot.
type inputEvent struct {
	frame int
	verb  string
	args  []string
	text  string // "type" from the API: the text as given (spaces kept)
}

// parseEvents reads "frame:verb args; ..." where verb is
//
//	at X Y          mouse to world X Y (mm) in the first drawing's canvas
//	down l|r|m      press a button
//	up l|r|m        release it
//	key ctrl|shift|alt 1|0
//	type text       type characters
//	press esc|enter|delete|letter   press and release a key
//	px X Y          mouse to pixel X Y of the first drawing's window
//	button NAME     mouse to a toolbar or palette button (its icon name)
//	write FILE      save the first drawing
//	shot file.png   save the window after this frame
func parseEvents(s string) ([]inputEvent, error) {
	var out []inputEvent
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, rest, ok := strings.Cut(part, ":")
		f, err := strconv.Atoi(strings.TrimSpace(n))
		if !ok || err != nil {
			return nil, fmt.Errorf("event %q: want frame:verb args", part)
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			return nil, fmt.Errorf("event %q: no verb", part)
		}
		out = append(out, inputEvent{frame: f, verb: fields[0], args: fields[1:]})
	}
	return out, nil
}

// feedEvents sends the events of this frame to imgui.
func (a *app) feedEvents() {
	io := imgui.CurrentIO()
	// Keys pressed last frame are released now.
	for _, k := range a.releases {
		io.AddKeyEvent(k, false)
	}
	a.releases = nil
	if a.nativeMouse != nil {
		// The mouse rests where a native click or move left it. (On the
		// hidden desktop Windows says at once that it left the window.)
		io.AddMousePosEvent(a.nativeMouse.X, a.nativeMouse.Y)
	}
	button := func(s string) int32 {
		return map[string]int32{"l": 0, "r": 1, "m": 2}[s]
	}
	for _, ev := range a.events {
		if ev.frame != a.frameNo {
			continue
		}
		if ev.verb == "at" || ev.verb == "px" || ev.verb == "button" {
			a.nativeMouse = nil // scripted mouse input takes over
		}
		switch ev.verb {
		case "at":
			d := a.eventDrawing()
			if d == nil || d.canvas == nil || len(ev.args) < 2 {
				continue
			}
			x, _ := strconv.ParseFloat(ev.args[0], 64)
			y, _ := strconv.ParseFloat(ev.args[1], 64)
			p := d.toScreen(geom.Pt{X: x, Y: y})
			io.AddMousePosEvent(p.X, p.Y)
			if !a.single {
				// With desktop windows of their own the backend polls the
				// real cursor for the active one each frame (a drawing is
				// active again when a dialog closes): the scripted
				// position wins, as a native click's does.
				a.nativeMouse = &imgui.Vec2{X: p.X, Y: p.Y}
			}
		case "down", "up":
			if len(ev.args) > 0 {
				io.AddMouseButtonEvent(button(ev.args[0]), ev.verb == "down")
			}
		case "key":
			if len(ev.args) < 2 {
				continue
			}
			k := map[string]imgui.Key{"ctrl": imgui.ModCtrl, "shift": imgui.ModShift, "alt": imgui.ModAlt}[ev.args[0]]
			io.AddKeyEvent(k, ev.args[1] == "1")
		case "press":
			// A key press and release: esc, enter, delete, or a letter,
			// with modifiers held ("shift+enter").
			if len(ev.args) > 0 {
				parts := strings.Split(ev.args[0], "+")
				name := parts[len(parts)-1]
				for _, m := range parts[:len(parts)-1] {
					if mk, ok := map[string]imgui.Key{"ctrl": imgui.ModCtrl, "shift": imgui.ModShift, "alt": imgui.ModAlt}[m]; ok {
						io.AddKeyEvent(mk, true)
						a.releases = append(a.releases, mk)
					}
				}
				k := map[string]imgui.Key{"esc": imgui.KeyEscape, "enter": imgui.KeyEnter, "delete": imgui.KeyDelete,
					"left": imgui.KeyLeftArrow, "right": imgui.KeyRightArrow, "up": imgui.KeyUpArrow, "down": imgui.KeyDownArrow,
					"tab": imgui.KeyTab, "space": imgui.KeySpace, "backspace": imgui.KeyBackspace,
					"home": imgui.KeyHome, "end": imgui.KeyEnd}[name]
				if n, err := strconv.Atoi(strings.TrimPrefix(name, "f")); err == nil && strings.HasPrefix(name, "f") && n >= 1 && n <= 12 {
					k = imgui.KeyF1 + imgui.Key(n-1)
				}
				if k == 0 && len(name) == 1 && name[0] >= '0' && name[0] <= '9' {
					k = imgui.Key0 + imgui.Key(name[0]-'0')
				} else if k == 0 && len(name) == 1 {
					k = imgui.KeyA + imgui.Key(strings.ToUpper(name)[0]-'A')
				}
				io.AddKeyEvent(k, true)
				a.releases = append(a.releases, k)
			}
		case "button":
			// The mouse to the middle of a toolbar or palette button.
			if c, ok := buttonCenter(strings.Join(ev.args, " ")); ok {
				io.AddMousePosEvent(c.X, c.Y)
			}
		case "write":
			if d := a.firstDrawing(); d != nil && len(ev.args) > 0 {
				// After a semicolon, as a command word right after NAME or ADD is
				// their parameter (in Eagle too).
				d.exec(";WRITE '" + strings.Join(ev.args, " ") + "';")
			}
		case "front":
			// Bring the first drawing's window to the front.
			if d := a.firstDrawing(); d != nil {
				a.selectNext = d
			}
		case "type":
			if ev.text != "" {
				io.AddInputCharactersUTF8(ev.text)
			} else {
				io.AddInputCharactersUTF8(strings.Join(ev.args, " "))
			}
		case "px":
			// Pixels from the top left of the first drawing's window.
			d := a.eventDrawing()
			vp := a.viewports[tab(d)]
			if d == nil || vp == nil || len(ev.args) < 2 {
				continue
			}
			x, _ := strconv.ParseFloat(ev.args[0], 32)
			y, _ := strconv.ParseFloat(ev.args[1], 32)
			io.AddMousePosEvent(vp.Pos().X+float32(x), vp.Pos().Y+float32(y))
		case "shot":
			if len(ev.args) > 0 {
				a.shots = append(a.shots, ev.args[0])
			}
		}
	}
}

// saveShots writes the screenshots asked for this frame.
func (a *app) saveShots() {
	for _, p := range a.shots {
		a.saveWindow(p)
	}
	a.shots = nil
}

// saveWindow writes the main window to a PNG file, and each editor window
// in a desktop window of its own to the same name with "-N" added (N is
// the window number of its title).
func (a *app) saveWindow(path string) {
	w, h := a.be.DisplaySize()
	writePNG(path, readFront(w, h))
	main := currentContext()
	defer makeCurrent(main)
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for name, vp := range a.dialogViewports {
		h := vp.PlatformHandle()
		if h == 0 || h == main {
			continue
		}
		makeCurrent(h)
		s := vp.Size()
		writePNG(fmt.Sprintf("%s-%s.png", base, name), readFront(int32(s.X), int32(s.Y)))
	}
	// Dialogs in desktop windows of their own: path-<title>.png.
	for name, sd := range shownDialogs {
		h := sd.vp.PlatformHandle()
		if sd.frame < imgui.FrameCount()-2 || h == 0 || h == main {
			continue
		}
		makeCurrent(h)
		s := sd.vp.Size()
		safe := strings.Map(func(r rune) rune {
			if r == '-' || r == '.' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
				return r
			}
			return '_'
		}, name)
		writePNG(fmt.Sprintf("%s-%s.png", base, safe), readFront(int32(s.X), int32(s.Y)))
	}
	for t, vp := range a.viewports {
		h := vp.PlatformHandle()
		if h == 0 || h == main {
			continue
		}
		makeCurrent(h)
		s := vp.Size()
		writePNG(fmt.Sprintf("%s-%d.png", base, a.winNo[t]), readFront(int32(s.X), int32(s.Y)))
	}
}

// readFront reads the current context's front buffer.
func readFront(w, h int32) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	gl.ReadBuffer(gl.FRONT)
	gl.ReadPixels(0, 0, w, h, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(img.Pix))
	stride := img.Stride
	row := make([]byte, stride)
	for y := 0; y < int(h)/2; y++ {
		top := img.Pix[y*stride : (y+1)*stride]
		bot := img.Pix[(int(h)-1-y)*stride : (int(h)-y)*stride]
		copy(row, top)
		copy(top, bot)
		copy(bot, row)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	return img
}

func writePNG(path string, img *image.RGBA) {
	if f, err := os.Create(path); err == nil {
		png.Encode(f, img)
		f.Close()
	}
}

// shownButton is a button (or combo, menu, or item) that scripted input
// can click by name: where it was drawn, in which imgui window, and when.
type shownButton struct {
	Name, Window string
	Min, Max     imgui.Vec2
	Frame        int32
	Disabled     bool // grayed out (BeginDisabled)
	Clipped      bool // not all of it is visible in its window
	Open         bool // a tree node shows its children
	Scrolls      bool // in a region that scrolls (it may be out of view)
	Value        string
	HasValue     bool // a field (Value is its text)
	Focused      bool // the keyboard is on it (Tab moves it)
}

// shownButtons are the toolbar, palette and dialog buttons by name and
// window, for the "button" event and the automation API.
var shownButtons = map[[2]string]shownButton{}

func noteButton(name string, min, max imgui.Vec2) { noteShown(name, min, max, false) }

// noteField registers the last item as a field with its text, for tests.
func noteField(name, value string) {
	noteShown(name, imgui.ItemRectMin(), imgui.ItemRectMax(), false)
	w := ""
	if cw := imgui.InternalCurrentWindow(); cw != nil && cw.CData != nil {
		w = windowKey(cw.RootWindow().Name())
	}
	k := [2]string{name, w}
	b := shownButtons[k]
	b.Value, b.HasValue = value, true
	shownButtons[k] = b
}

// itemDup counts the rows of one name in a window in the frame drawn.
type itemDup struct {
	frame int32
	n     int
}

var itemDups = map[[2]string]itemDup{}

// noteShown registers a button, or a tree node and whether it is open.
func noteShown(name string, min, max imgui.Vec2, open bool) {
	w, scrolls := "", false
	if cw := imgui.InternalCurrentWindow(); cw != nil && cw.CData != nil {
		w = windowKey(cw.RootWindow().Name())
		m := cw.ScrollMax()
		scrolls = m.X > 0 || m.Y > 0
	}
	if strings.HasPrefix(name, "item:") {
		// Rows with the same text in one window (a DRC Errors group's many
		// "Airwire"): the first keeps the name, the next are "#2", "#3",
		// ... as Qt's accessibility names them in Eagle ("Airwire#2").
		k, f := [2]string{name, w}, imgui.FrameCount()
		c := itemDups[k]
		if c.frame != f {
			c = itemDup{frame: f}
		}
		c.n++
		itemDups[k] = c
		if c.n > 1 {
			name = fmt.Sprintf("%s#%d", name, c.n)
		}
	}
	disabled := imgui.CurrentContext().CurrentItemFlags()&imgui.ItemFlagsDisabled != 0
	dl := imgui.WindowDrawList()
	cmin, cmax := dl.ClipRectMin(), dl.ClipRectMax()
	clipped := min.X < cmin.X-0.5 || min.Y < cmin.Y-0.5 || max.X > cmax.X+0.5 || max.Y > cmax.Y+0.5
	shownButtons[[2]string{name, w}] = shownButton{Name: name, Window: w, Min: min, Max: max, Frame: imgui.FrameCount(),
		Disabled: disabled, Clipped: clipped, Open: open, Scrolls: scrolls, Focused: imgui.IsItemFocused()}
}

// currentButtons are the buttons drawn in the last frame; those of a
// closed dialog are gone.
func currentButtons() []shownButton {
	var out []shownButton
	for _, b := range shownButtons {
		if b.Frame >= imgui.FrameCount()-1 {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Window < out[j].Window
	})
	return out
}

// buttonCenter is the middle of a button drawn in the last frame, by
// name ("dlg:OK") or by name and window ("menu:File@2 Board", the start
// of the window's title). Of several, the one in the focused window wins.
func buttonCenter(ref string) (imgui.Vec2, bool) {
	name, win, qualified := strings.Cut(ref, "@")
	focus := ""
	if w := imgui.CurrentContext().NavWindow(); w != nil && w.CData != nil {
		focus = windowKey(w.RootWindow().Name())
	}
	var best *shownButton
	for _, b := range currentButtons() {
		if b.Name != name || (qualified && !strings.HasPrefix(b.Window, win)) {
			continue
		}
		if best == nil || (b.Window == focus && best.Window != focus) {
			b := b
			best = &b
		}
	}
	if best == nil {
		return imgui.Vec2{}, false
	}
	return imgui.Vec2{X: (best.Min.X + best.Max.X) / 2, Y: (best.Min.Y + best.Max.Y) / 2}, true
}

// windowKey is an imgui window's name without its hidden ID part.
func windowKey(name string) string {
	if i := strings.Index(name, "###"); i >= 0 {
		return name[:i]
	}
	return name
}

// dialogButton is imgui.ButtonV that scripted runs can find by its label
// ("button dlg:OK").
func dialogButton(label string, size imgui.Vec2) bool {
	isOK := strings.SplitN(label, "##", 2)[0] == "OK"
	if size.Y == 0 {
		// Qt's push buttons are 26 high (Eagle's dialogs throughout; the
		// default button's 28 is its focus ring), the fields 24.
		size.Y = px(26)
	}
	if !inDefault {
		buttonRowGap(isOK)
	}
	win := imgui.InternalCurrentWindow().ID()
	id := imgui.IDStr(label)
	if isOK {
		dialogOK[win] = id
	}
	if !inDefault && (isOK && focusedButtonOf(win) == 0 || focusedButtonOf(win) == id) {
		// The default button (Enter presses it, framed in blue): OK, or
		// the button the keyboard is on, as Qt's ("Cancel Enter").
		inDefault = true
		defer func() { inDefault = false }()
		return defaultButton(label, size)
	}
	if inDefault {
		imgui.PushStyleColorVec4(imgui.ColBorder, qtBlue) // defaultButton's
	} else {
		imgui.PushStyleColorVec4(imgui.ColBorder, imgui.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})
	}
	// The button the keyboard is on: Qt's light blue, its blue frame from
	// defaultButton (not imgui's navigation frame as well).
	focused := inDefault && (focusedButtonOf(win) == id || focusedButtonOf(win) == 0 && isOK)
	if focused {
		imgui.PushStyleColorVec4(imgui.ColButton, rgb(229, 241, 251))
	}
	imgui.PushStyleColorVec4(imgui.ColNavCursor, imgui.Vec4{})
	pressed := imgui.ButtonV(label, size)
	imgui.PopStyleColorV(2)
	if focused {
		imgui.PopStyleColor()
	}
	if isOK && imgui.IsWindowAppearing() && listStart[imgui.InternalCurrentWindow().RootWindow().ID()] == 0 {
		// The keyboard starts on OK, as in Eagle's dialogs (a prompt's
		// field takes it instead: SetKeyboardFocusHere; a list dialog's
		// list: listKeyboard).
		imgui.SetItemDefaultFocus()
	}
	if imgui.IsItemFocused() {
		focusedButton[win] = focusedAt{id, imgui.FrameCount()}
	}
	noteButton("dlg:"+strings.SplitN(label, "##", 2)[0], imgui.ItemRectMin(), imgui.ItemRectMax())
	return pressed
}

// focusedButton is the button the keyboard is on in each dialog (Tab
// moves it), and when; dialogOK is each dialog's OK.
var (
	focusedButton = map[imgui.ID]focusedAt{}
	dialogOK      = map[imgui.ID]imgui.ID{}
)

type focusedAt struct {
	id    imgui.ID
	frame int32
}

// focusedButtonOf is the button the keyboard was on in a dialog last
// frame or this one (0: none, a field or a list has it).
func focusedButtonOf(win imgui.ID) imgui.ID {
	if f, ok := focusedButton[win]; ok && f.frame >= imgui.FrameCount()-1 {
		return f.id
	}
	return 0
}

// enterIsOK tells whether Enter is for the current dialog's OK: not
// while the keyboard is on another of its buttons (Enter presses that).
func enterIsOK() bool {
	win := imgui.InternalCurrentWindow().ID()
	f := focusedButtonOf(win)
	return f == 0 || f == dialogOK[win]
}

// inDefault: defaultButton is drawing (dialogButton draws its button).
var inDefault bool

// eventDrawing is the drawing whose coordinates "at" and "px" use.
func (a *app) eventDrawing() *drawingTab {
	if a.eventTarget != nil {
		return a.eventTarget
	}
	return a.firstDrawing()
}

// buttonRowGap places a dialog's row of buttons as Eagle's are
// (every dialog is laid out by Qt): when OK starts
// the row of a dialog sized to its contents, 16 pixels below the control
// above it; when a button starts a row near the bottom of a dialog of
// fixed size, its 28 pixel buttons 10 above the bottom.
func buttonRowGap(isOK bool) {
	w := imgui.InternalCurrentWindow()
	if w == nil || w.Flags()&imgui.WindowFlagsPopup == 0 {
		return
	}
	cur, prev := imgui.CursorScreenPos(), imgui.ItemRectMax()
	if cur.Y < prev.Y {
		return // on the line of the item before (SameLine)
	}
	if w.Flags()&imgui.WindowFlagsAlwaysAutoResize != 0 {
		if want := prev.Y + px(16); isOK && cur.Y < want {
			imgui.SetCursorScreenPos(imgui.Vec2{X: cur.X, Y: want})
		}
		return
	}
	bottom := imgui.WindowPos().Y + imgui.WindowHeight()
	buttonRowShift[w.ID()] = 0
	if w.Appearing() || w.AutoFitFramesY() > 0 {
		// Not while it is fitted to its contents: they would take the
		// shift in and grow it each time it opens.
		return
	}
	if want := bottom - px(10+28); cur.Y > bottom-px(60) && cur.Y < want {
		imgui.SetCursorScreenPos(imgui.Vec2{X: cur.X, Y: want})
		buttonRowShift[w.ID()] = want - cur.Y
	}
}

// buttonRowShift is how far each dialog's last row of buttons was moved
// down to its bottom: its contents are that much shorter than they reach
// (dialogMinSize).
var buttonRowShift = map[imgui.ID]float32{}

// dialogButton0 is imgui.Button that scripted runs can find by label.
func dialogButton0(label string) bool { return dialogButton(label, imgui.Vec2{}) }
