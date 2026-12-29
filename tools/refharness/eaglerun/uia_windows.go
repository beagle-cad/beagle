package eaglerun

// A minimal client of Windows UI Automation (raw COM calls), to drive
// Eagle's Qt dialogs on the hidden desktop: list a window's controls by
// name and type, and select, press, toggle, expand or set them.

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	oleaut32             = syscall.NewLazyDLL("oleaut32.dll")
	procSysAllocString   = oleaut32.NewProc("SysAllocString")
	procSysFreeString    = oleaut32.NewProc("SysFreeString")
	procSetThreadDesktop = user32.NewProc("SetThreadDesktop")
	procScreenToClient   = user32.NewProc("ScreenToClient")
)

type guid struct {
	d1     uint32
	d2, d3 uint16
	d4     [8]byte
}

var (
	clsidCUIAutomation = guid{0xff48dba4, 0x60ef, 0x4201, [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iidIUIAutomation   = guid{0x30cbe57d, 0xd9d0, 0x452a, [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
)

// UI Automation pattern and control type ids.
const (
	patInvoke         = 10000
	patValue          = 10002
	patExpandCollapse = 10005
	patSelectionItem  = 10010
	patToggle         = 10015
	patLegacy         = 10018
	treeScopeChildren = 2
	treeScopeDesc     = 4
)

var controlTypes = map[int32]string{
	50000: "Button", 50001: "Calendar", 50002: "CheckBox", 50003: "ComboBox", 50004: "Edit",
	50005: "Hyperlink", 50006: "Image", 50007: "ListItem", 50008: "List", 50009: "Menu",
	50010: "MenuBar", 50011: "MenuItem", 50012: "ProgressBar", 50013: "RadioButton",
	50014: "ScrollBar", 50015: "Slider", 50016: "Spinner", 50017: "StatusBar", 50018: "Tab",
	50019: "TabItem", 50020: "Text", 50021: "ToolBar", 50022: "ToolTip", 50023: "Tree",
	50024: "TreeItem", 50025: "Custom", 50026: "Group", 50027: "Thumb", 50028: "DataGrid",
	50029: "DataItem", 50030: "Document", 50031: "SplitButton", 50032: "Window", 50033: "Pane",
	50034: "Header", 50035: "HeaderItem", 50036: "Table", 50037: "TitleBar", 50038: "Separator",
}

// comObj is a COM interface pointer (memory owned by COM, not Go).
type comObj unsafe.Pointer

// comCall calls method i of a COM object's vtable.
func comCall(obj comObj, i int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(i)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func release(obj comObj) {
	if obj != nil {
		comCall(obj, 2)
	}
}

func bstr(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	defer procSysFreeString.Call(uintptr(p))
	n := *(*uint32)(unsafe.Add(p, -4)) / 2
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(p), n))
}

// UIA is a UI Automation client bound to one OS thread on the hidden
// desktop.
type UIA struct{ auto comObj }

// NewUIA locks the calling goroutine to its thread, moves the thread to
// the desktop (UI Automation sees the windows of its own desktop) and
// creates the automation object.
func NewUIA(desk uintptr) (*UIA, error) {
	runtime.LockOSThread()
	if r, _, err := procSetThreadDesktop.Call(desk); r == 0 {
		return nil, fmt.Errorf("SetThreadDesktop: %v", err)
	}
	procCoInitializeEx.Call(0, 2) // apartment threaded
	var auto comObj
	const clsctxInprocServer = 1
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidCUIAutomation)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIUIAutomation)), uintptr(unsafe.Pointer(&auto))); hr != 0 {
		return nil, fmt.Errorf("CoCreateInstance(CUIAutomation): %#x", hr)
	}
	return &UIA{auto: auto}, nil
}

// Control is one element of a window.
type Control struct {
	elem       comObj
	Type, Name string
	ID         string
	X, Y, W, H int32
	Enabled    bool
	Value      string // edits, combo boxes
	State      string // check boxes: on, off
	Expandable bool   // has an expand/collapse pattern (a submenu, a tree node)
	Focused    bool   // has the keyboard
}

func (c *Control) String() string {
	s := fmt.Sprintf("%s %q", c.Type, c.Name)
	if c.ID != "" {
		s += " id=" + c.ID
	}
	if c.Value != "" {
		s += fmt.Sprintf(" value=%q", c.Value)
	}
	if c.State != "" {
		s += " " + c.State
	}
	if !c.Enabled {
		s += " disabled"
	}
	if c.Expandable && c.Type == "MenuItem" {
		s += " submenu"
	}
	s += fmt.Sprintf(" at %d,%d %dx%d", c.X, c.Y, c.W, c.H)
	if c.Focused {
		s += " focused"
	}
	return s
}

// Controls lists the elements of a top-level window, in tree order. A
// FindAll that fails while Eagle's windows change (0x80004003, 0x0) is
// tried again, so that one failure does not end a whole capture batch.
func (u *UIA) Controls(hwnd uintptr) ([]*Control, error) {
	var err error
	for try := 0; try < 6; try++ {
		if try > 0 {
			time.Sleep(400 * time.Millisecond)
		}
		var cs []*Control
		if cs, err = u.controls(hwnd); err == nil {
			return cs, nil
		}
	}
	return nil, err
}

func (u *UIA) controls(hwnd uintptr) ([]*Control, error) {
	var elem comObj
	if hr := comCall(u.auto, 6, hwnd, uintptr(unsafe.Pointer(&elem))); hr != 0 || elem == nil { // ElementFromHandle
		return nil, fmt.Errorf("ElementFromHandle: %#x", hr)
	}
	defer release(elem)
	return u.find(elem, treeScopeDesc)
}

// MenuControls returns the items of the open popup menus: Qt reports a
// popup menu to UI Automation as a Menu element at the top of the tree,
// not under the popup's window.
func (u *UIA) MenuControls() ([]*Control, error) {
	var root comObj
	if hr := comCall(u.auto, 5, uintptr(unsafe.Pointer(&root))); hr != 0 || root == nil { // GetRootElement
		return nil, fmt.Errorf("GetRootElement: %#x", hr)
	}
	defer release(root)
	tops, err := u.find(root, treeScopeChildren)
	if err != nil {
		return nil, err
	}
	defer ReleaseControls(tops)
	var out []*Control
	for _, t := range tops {
		if t.Type != "Menu" {
			continue
		}
		out = append(out, &Control{Type: "Menu", Name: t.Name, X: t.X, Y: t.Y, W: t.W, H: t.H, Enabled: t.Enabled})
		cs, err := u.find(t.elem, treeScopeDesc)
		if err != nil {
			continue
		}
		out = append(out, cs...)
	}
	return out, nil
}

func (u *UIA) find(elem comObj, scope uintptr) ([]*Control, error) {
	var cond comObj
	comCall(u.auto, 21, uintptr(unsafe.Pointer(&cond))) // CreateTrueCondition
	defer release(cond)
	var arr comObj
	if hr := comCall(elem, 6, scope, uintptr(cond), uintptr(unsafe.Pointer(&arr))); hr != 0 || arr == nil { // FindAll
		return nil, fmt.Errorf("FindAll: %#x", hr)
	}
	defer release(arr)
	var n int32
	comCall(arr, 3, uintptr(unsafe.Pointer(&n))) // get_Length
	var out []*Control
	for i := int32(0); i < n; i++ {
		var e comObj
		comCall(arr, 4, uintptr(i), uintptr(unsafe.Pointer(&e))) // GetElement
		if e == nil {
			continue
		}
		c := &Control{elem: e}
		var ct int32
		comCall(e, 21, uintptr(unsafe.Pointer(&ct))) // get_CurrentControlType
		c.Type = controlTypes[ct]
		if c.Type == "" {
			c.Type = fmt.Sprint(ct)
		}
		var p unsafe.Pointer
		comCall(e, 23, uintptr(unsafe.Pointer(&p))) // get_CurrentName
		c.Name = bstr(p)
		p = nil
		comCall(e, 29, uintptr(unsafe.Pointer(&p))) // get_CurrentAutomationId
		c.ID = bstr(p)
		var en int32
		comCall(e, 28, uintptr(unsafe.Pointer(&en))) // get_CurrentIsEnabled
		c.Enabled = en != 0
		var kf int32
		comCall(e, 26, uintptr(unsafe.Pointer(&kf))) // get_CurrentHasKeyboardFocus
		c.Focused = kf != 0
		var r rect
		comCall(e, 43, uintptr(unsafe.Pointer(&r))) // get_CurrentBoundingRectangle
		c.X, c.Y, c.W, c.H = r.L, r.T, r.R-r.L, r.B-r.T
		if v := pattern(e, patValue); v != nil {
			var s unsafe.Pointer
			comCall(v, 4, uintptr(unsafe.Pointer(&s))) // get_CurrentValue
			c.Value = bstr(s)
			release(v)
		}
		if x := pattern(e, patExpandCollapse); x != nil {
			c.Expandable = true
			release(x)
		}
		if t := pattern(e, patToggle); t != nil {
			var st int32
			comCall(t, 4, uintptr(unsafe.Pointer(&st))) // get_CurrentToggleState
			c.State = map[int32]string{0: "off", 1: "on", 2: "mixed"}[st]
			release(t)
		}
		if c.State == "" && c.Type == "MenuItem" {
			// A menu item's check mark, which Qt gives only through MSAA's
			// state (STATE_SYSTEM_CHECKED).
			if l := pattern(e, patLegacy); l != nil {
				var st uint32
				comCall(l, 11, uintptr(unsafe.Pointer(&st))) // get_CurrentState
				if st&0x10 != 0 {
					c.State = "checked"
				}
				release(l)
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// ReleaseControls frees the controls' elements.
func ReleaseControls(cs []*Control) {
	for _, c := range cs {
		release(c.elem)
	}
}

// pattern returns a control pattern of an element (nil when it has none).
func pattern(e comObj, id int) comObj {
	var p comObj
	if hr := comCall(e, 16, uintptr(id), uintptr(unsafe.Pointer(&p))); hr != 0 { // GetCurrentPattern
		return nil
	}
	return p
}

// Act performs an action on a control: select, invoke, toggle, expand,
// collapse, or set (with a value).
func (c *Control) Act(action, value string) error {
	ids := map[string]int{"select": patSelectionItem, "invoke": patInvoke, "toggle": patToggle,
		"expand": patExpandCollapse, "collapse": patExpandCollapse, "set": patValue}
	id, ok := ids[action]
	if !ok {
		return fmt.Errorf("unknown action %s", action)
	}
	p := pattern(c.elem, id)
	if p == nil {
		return fmt.Errorf("%s has no %s pattern", c, action)
	}
	defer release(p)
	var hr uintptr
	switch action {
	case "select", "invoke", "toggle", "expand": // Select, Invoke, Toggle, Expand: method 3
		hr = comCall(p, 3)
	case "collapse":
		hr = comCall(p, 4)
	case "set":
		s, _ := syscall.UTF16PtrFromString(value)
		b, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(s)))
		defer procSysFreeString.Call(b)
		hr = comCall(p, 3, b) // SetValue
	}
	if hr != 0 {
		return fmt.Errorf("%s %s: %#x", action, c, hr)
	}
	return nil
}

// Key posts a key press (enter, esc, tab, delete, backspace, arrows, home,
// end, space) to a window;
// Qt gives it to the focused control.
func Key(hwnd uintptr, name string) error {
	keys := map[string][2]uintptr{"enter": {0x0d, 0x1c}, "esc": {0x1b, 0x01}, "tab": {0x09, 0x0f},
		"delete": {0x2e, 0x53}, "backspace": {0x08, 0x0e}, "up": {0x26, 0x48}, "down": {0x28, 0x50},
		"left": {0x25, 0x4b}, "right": {0x27, 0x4d}, "home": {0x24, 0x47}, "end": {0x23, 0x4f}, "space": {0x20, 0x39},
		"insert": {0x2d, 0x52}, "pgup": {0x21, 0x49}, "pgdn": {0x22, 0x51}}
	// F1-F12, letters and digits.
	fscan := []uintptr{0x3b, 0x3c, 0x3d, 0x3e, 0x3f, 0x40, 0x41, 0x42, 0x43, 0x44, 0x57, 0x58}
	for i := 0; i < 12; i++ {
		keys[fmt.Sprintf("f%d", i+1)] = [2]uintptr{uintptr(0x70 + i), fscan[i]}
	}
	for c := 'a'; c <= 'z'; c++ {
		keys[string(c)] = [2]uintptr{uintptr(c - 'a' + 'A'), 0}
	}
	for c := '0'; c <= '9'; c++ {
		keys[string(c)] = [2]uintptr{uintptr(c), 0}
	}
	// Modifiers: "ctrl+l", "alt+f2", "shift+ctrl+z". They are held (the
	// keyboard state Qt reads) while the key goes down and up; with Alt
	// the key is a system key, as Windows sends it.
	var held []uintptr
	alt := false
	for {
		m, rest, ok := strings.Cut(name, "+")
		if !ok || rest == "" {
			break
		}
		switch m {
		case "shift":
			held = append(held, 0x10)
		case "ctrl":
			held = append(held, 0x11)
		case "alt":
			held = append(held, 0x12)
			alt = true
		default:
			return fmt.Errorf("unknown modifier %q", m)
		}
		name = rest
	}
	k, ok := keys[name]
	if !ok {
		return fmt.Errorf("unknown key %q", name)
	}
	const wmKeyDown, wmKeyUp, wmChar, wmSysKeyDown, wmSysKeyUp = 0x0100, 0x0101, 0x0102, 0x0104, 0x0105
	if k[1] == 0 {
		sc, _, _ := procMapVirtualKeyW.Call(k[0], 0)
		k[1] = sc
	}
	lp := 1 | k[1]<<16 // repeat count, scan code
	down, up := uintptr(wmKeyDown), uintptr(wmKeyUp)
	if alt {
		down, up = wmSysKeyDown, wmSysKeyUp
		lp |= 1 << 29 // the context code: Alt is down
	}
	var release func()
	if len(held) > 0 {
		release = holdKeys(hwnd, held)
	}
	procPostMessageW.Call(hwnd, down, k[0], lp)
	if len(held) == 0 && (name == "enter" || name == "esc" || name == "tab" || name == "backspace") {
		procPostMessageW.Call(hwnd, wmChar, k[0], lp)
	}
	procPostMessageW.Call(hwnd, up, k[0], lp|3<<30)
	if release != nil {
		release()
	}
	return nil
}

// Hold presses a modifier ("alt", "ctrl", "shift") and keeps it down: the
// key's down message is posted and the keyboard state holds it until the
// returned function releases it (posting the up message).
func Hold(hwnd uintptr, name string) (func(), error) {
	vk, ok := map[string]uintptr{"shift": 0x10, "ctrl": 0x11, "alt": 0x12}[name]
	if !ok {
		return nil, fmt.Errorf("unknown modifier %q", name)
	}
	const wmKeyDown, wmKeyUp, wmSysKeyDown, wmSysKeyUp = 0x0100, 0x0101, 0x0104, 0x0105
	down, up := uintptr(wmKeyDown), uintptr(wmKeyUp)
	sc, _, _ := procMapVirtualKeyW.Call(vk, 0)
	lp := 1 | sc<<16
	if vk == 0x12 {
		down, up = wmSysKeyDown, wmSysKeyUp
		lp |= 1 << 29
	}
	runtime.LockOSThread()
	tid, _, _ := procGetWindowThreadPID.Call(hwnd, 0)
	me, _, _ := procGetCurrentThreadId.Call()
	procAttachThreadInput.Call(me, tid, 1)
	var st, old [256]byte
	procGetKeyboardState.Call(uintptr(unsafe.Pointer(&old[0])))
	st = old
	st[vk] |= 0x80
	procSetKeyboardState.Call(uintptr(unsafe.Pointer(&st[0])))
	procPostMessageW.Call(hwnd, down, vk, lp)
	return func() {
		procPostMessageW.Call(hwnd, up, vk, lp|3<<30)
		time.Sleep(300 * time.Millisecond)
		procSetKeyboardState.Call(uintptr(unsafe.Pointer(&old[0])))
		procAttachThreadInput.Call(me, tid, 0)
		runtime.UnlockOSThread()
	}, nil
}

// Activate tells a window it is the active one (as Windows does when it
// is clicked): Qt then gives it the keyboard. Windows on the hidden
// desktop are never activated otherwise.
func Activate(hwnd uintptr) {
	const wmActivate, waActive, wmSetFocus = 0x0006, 1, 0x0007
	procPostMessageW.Call(hwnd, wmActivate, waActive, 0)
	procPostMessageW.Call(hwnd, wmSetFocus, 0, 0)
}

// Type posts characters to a window (the focused control).
func Type(hwnd uintptr, text string) {
	const wmChar = 0x0102
	for _, r := range syscall.StringToUTF16(text) {
		if r != 0 {
			procPostMessageW.Call(hwnd, wmChar, uintptr(r), 1)
		}
	}
}

// Mouse posts a mouse message at a point of a control, given as fractions
// of its width and height: "move", "down" and "up" (left button), "click",
// "rclick".
func (c *Control) Mouse(hwnd uintptr, what string, fx, fy float64) {
	// "wheeldown*12": that many notches.
	notches := 1
	if w, n, ok := strings.Cut(what, "*"); ok {
		what = w
		fmt.Sscan(n, &notches)
	}
	pt := struct{ X, Y int32 }{c.X + int32(fx*float64(c.W)), c.Y + int32(fy*float64(c.H))}
	// The wheel's message carries the screen position.
	screen := uintptr(uint32(pt.X)&0xffff | (uint32(pt.Y)&0xffff)<<16)
	procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	lp := uintptr(uint32(pt.X)&0xffff | (uint32(pt.Y)&0xffff)<<16)
	const (
		move, ldown, lup, ldbl         = 0x0200, 0x0201, 0x0202, 0x0203
		rdown, rup                     = 0x0204, 0x0205
		mdown, mup                     = 0x0207, 0x0208
		mkL, mkR, mkShift, mkCtrl, mkM = 1, 2, 4, 8, 16
		keyDown, keyUp                 = 0x0100, 0x0101
		vkShift, vkCtrl, vkAlt         = 0x10, 0x11, 0x12
	)
	// Modifiers: "shift+click", "ctrl+alt+drag", ... The keys go down
	// before the mouse message and up after it; the mouse message's flags
	// carry Shift and Ctrl.
	var mk uintptr
	var keys []uintptr
	for {
		m, rest, ok := strings.Cut(what, "+")
		if !ok {
			break
		}
		switch m {
		case "shift":
			mk |= mkShift
			keys = append(keys, vkShift)
		case "ctrl":
			mk |= mkCtrl
			keys = append(keys, vkCtrl)
		case "alt":
			keys = append(keys, vkAlt)
		}
		what = rest
	}
	for _, k := range keys {
		procPostMessageW.Call(hwnd, keyDown, k, 0)
	}
	if len(keys) > 0 {
		// Qt asks the thread's keyboard state for the modifiers of a mouse
		// event (not the message's flags): hold the keys there while the
		// messages are handled.
		defer holdKeys(hwnd, keys)()
	}
	post := func(msg, w uintptr) { procPostMessageW.Call(hwnd, msg, w|mk, lp) }
	switch what {
	case "move":
		post(move, 0)
	case "wheelup", "wheeldown": // one notch (120) away from or towards the user
		const wmMouseWheel = 0x020A
		d := uint32(120)
		if what == "wheeldown" {
			d = uint32(0x10000 - 120)
		}
		post(move, 0)
		for i := 0; i < max(notches, 1); i++ {
			procPostMessageW.Call(hwnd, wmMouseWheel, uintptr(d)<<16|mk, screen)
		}
	case "drag": // a move with the left button held
		post(move, mkL)
	case "rdrag": // with the right button held
		post(move, mkR)
	case "mdrag": // with the middle button held
		post(move, mkM)
	case "down":
		post(ldown, mkL)
	case "up":
		post(lup, 0)
	case "rdown":
		post(rdown, mkR)
	case "rup":
		post(rup, 0)
	case "mdown":
		post(mdown, mkM)
	case "mup":
		post(mup, 0)
	case "click":
		post(move, 0)
		post(ldown, mkL)
		post(lup, 0)
	case "dclick":
		post(move, 0)
		post(ldown, mkL)
		post(lup, 0)
		post(ldbl, mkL)
		post(lup, 0)
	case "rclick":
		post(move, 0)
		post(rdown, mkR)
		post(rup, 0)
	case "mclick":
		post(move, 0)
		post(mdown, mkM)
		post(mup, 0)
	}
	for i := len(keys) - 1; i >= 0; i-- {
		procPostMessageW.Call(hwnd, keyUp, keys[i], 0)
	}
}

// Click posts a left click at the middle of a control to its window
// (right: a right click; double: a double click).
func (c *Control) Click(hwnd uintptr) { c.click(hwnd, false, false) }

// RightClick posts a right click at the middle of a control.
func (c *Control) RightClick(hwnd uintptr) { c.click(hwnd, true, false) }

// DoubleClick posts a double click at the middle of a control.
func (c *Control) DoubleClick(hwnd uintptr) { c.click(hwnd, false, true) }

func (c *Control) click(hwnd uintptr, right, double bool) {
	pt := struct{ X, Y int32 }{c.X + c.W/2, c.Y + c.H/2}
	procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	lp := uintptr(uint32(pt.X)&0xffff | (uint32(pt.Y)&0xffff)<<16)
	down, up, dbl, mk := uintptr(0x0201), uintptr(0x0202), uintptr(0x0203), uintptr(0x0001)
	if right {
		down, up, dbl, mk = 0x0204, 0x0205, 0x0206, 0x0002
	}
	procPostMessageW.Call(hwnd, down, mk, lp)
	procPostMessageW.Call(hwnd, up, 0, lp)
	if double {
		procPostMessageW.Call(hwnd, dbl, mk, lp)
		procPostMessageW.Call(hwnd, up, 0, lp)
	}
}

var (
	procAttachThreadInput  = user32.NewProc("AttachThreadInput")
	procGetKeyboardState   = user32.NewProc("GetKeyboardState")
	procSetKeyboardState   = user32.NewProc("SetKeyboardState")
	procGetCurrentThreadId = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

// holdKeys marks virtual keys as held in the keyboard state of a window's
// thread; the function it returns waits for the posted messages to be
// handled and releases them.
func holdKeys(hwnd uintptr, keys []uintptr) func() {
	runtime.LockOSThread()
	tid, _, _ := procGetWindowThreadPID.Call(hwnd, 0)
	me, _, _ := procGetCurrentThreadId.Call()
	procAttachThreadInput.Call(me, tid, 1)
	var st, old [256]byte
	procGetKeyboardState.Call(uintptr(unsafe.Pointer(&old[0])))
	st = old
	for _, k := range keys {
		st[k] |= 0x80
	}
	procSetKeyboardState.Call(uintptr(unsafe.Pointer(&st[0])))
	return func() {
		time.Sleep(400 * time.Millisecond)
		procSetKeyboardState.Call(uintptr(unsafe.Pointer(&old[0])))
		procAttachThreadInput.Call(me, tid, 0)
		runtime.UnlockOSThread()
	}
}
