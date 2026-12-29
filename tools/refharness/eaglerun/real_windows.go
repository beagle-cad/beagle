package eaglerun

// Real input on the visible desktop (Visible): the cursor moves and the
// keys go through the system's input queue with SendInput, as a person's
// would. Eagle ignores some posted input (the alternate grid with Alt
// held, scroll bar clicks, keys while a route is begun); this is for
// those, on a desktop nobody is using.

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Visible runs the program on the user's desktop (WinSta0\Default)
// instead of the hidden one, and the mouse, key, hold and type steps send
// real input.
var Visible bool

var (
	procOpenDesktopW          = user32.NewProc("OpenDesktopW")
	procSendInput             = user32.NewProc("SendInput")
	procSetCursorPos          = user32.NewProc("SetCursorPos")
	procGetForegroundWindow   = user32.NewProc("GetForegroundWindow")
	procGetAncestor           = user32.NewProc("GetAncestor")
	procBringWindowToTop      = user32.NewProc("BringWindowToTop")
	procSetProcessDpiAwareCtx = user32.NewProc("SetProcessDpiAwarenessContext")
)

func openVisibleDesktop() (uintptr, error) {
	// Physical pixels throughout: UI Automation's places, the cursor's and
	// the screen copies agree on a scaled display.
	procSetProcessDpiAwareCtx.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	name, _ := syscall.UTF16PtrFromString("Default")
	const genericAll = 0x10000000
	h, _, err := procOpenDesktopW.Call(uintptr(unsafe.Pointer(name)), 0, 0, genericAll)
	if h == 0 {
		return 0, fmt.Errorf("OpenDesktop: %v", err)
	}
	return h, nil
}

// The INPUT structure (64-bit layout): type, then the union.
type input struct {
	typ  uint32
	_    uint32
	data [32]byte
}

type mouseInput struct {
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	_         uint32
	extra     uintptr
}

type keyInput struct {
	vk, scan uint16
	flags    uint32
	time     uint32
	_        uint32
	extra    uintptr
}

func sendMouse(flags, data uint32) {
	var in input
	in.typ = 0
	mi := (*mouseInput)(unsafe.Pointer(&in.data[0]))
	mi.flags, mi.mouseData = flags, data
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func sendKey(vk uint16, up bool) {
	var in input
	in.typ = 1
	ki := (*keyInput)(unsafe.Pointer(&in.data[0]))
	ki.vk = vk
	sc, _, _ := procMapVirtualKeyW.Call(uintptr(vk), 0)
	ki.scan = uint16(sc)
	switch vk {
	case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2d, 0x2e:
		ki.flags |= 1 // extended key
	}
	if up {
		ki.flags |= 2
	}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

// Foreground makes a window's top-level window the foreground one, so that
// real keys reach it.
func Foreground(hwnd uintptr) error {
	root, _, _ := procGetAncestor.Call(hwnd, 2) // GA_ROOT
	if root == 0 {
		root = hwnd
	}
	var pid uint32
	procGetWindowThreadPID.Call(root, uintptr(unsafe.Pointer(&pid)))
	for i := 0; i < 10; i++ {
		// The window or another of its program's (a popup menu it opened).
		fg, _, _ := procGetForegroundWindow.Call()
		var fpid uint32
		procGetWindowThreadPID.Call(fg, uintptr(unsafe.Pointer(&fpid)))
		if fg == root || (fg != 0 && fpid == pid) {
			return nil
		}
		// Windows lets a process that just had input set the foreground:
		// a lone Alt press and release gives it that.
		sendKey(0x12, false)
		sendKey(0x12, true)
		procBringWindowToTop.Call(root)
		procSetForegroundWindow.Call(root)
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("window %x would not come to the foreground", root)
}

var vkNames = map[string]uint16{"enter": 0x0d, "esc": 0x1b, "tab": 0x09, "delete": 0x2e, "backspace": 0x08,
	"up": 0x26, "down": 0x28, "left": 0x25, "right": 0x27, "home": 0x24, "end": 0x23, "space": 0x20,
	"insert": 0x2d, "pgup": 0x21, "pgdn": 0x22, "shift": 0x10, "ctrl": 0x11, "alt": 0x12}

func vkOf(name string) (uint16, error) {
	if vk, ok := vkNames[name]; ok {
		return vk, nil
	}
	var n int
	if _, err := fmt.Sscanf(name, "f%d", &n); err == nil && n >= 1 && n <= 12 {
		return uint16(0x70 + n - 1), nil
	}
	if len(name) == 1 {
		c := name[0]
		switch {
		case c >= 'a' && c <= 'z':
			return uint16(c - 'a' + 'A'), nil
		case c >= '0' && c <= '9':
			return uint16(c), nil
		}
	}
	return 0, fmt.Errorf("unknown key %q", name)
}

// RealKey presses a key ("space", "ctrl+l", "alt+f2") with real input.
func RealKey(hwnd uintptr, name string) error {
	if err := Foreground(hwnd); err != nil {
		return err
	}
	parts := strings.Split(name, "+")
	var vks []uint16
	for _, p := range parts {
		vk, err := vkOf(p)
		if err != nil {
			return err
		}
		vks = append(vks, vk)
	}
	for _, vk := range vks {
		sendKey(vk, false)
		time.Sleep(30 * time.Millisecond)
	}
	for i := len(vks) - 1; i >= 0; i-- {
		sendKey(vks[i], true)
		time.Sleep(30 * time.Millisecond)
	}
	return nil
}

// RealHold presses a key and keeps it down until the returned function.
func RealHold(hwnd uintptr, name string) (func(), error) {
	vk, err := vkOf(name)
	if err != nil {
		return nil, err
	}
	if err := Foreground(hwnd); err != nil {
		return nil, err
	}
	sendKey(vk, false)
	return func() { sendKey(vk, true) }, nil
}

// RealType types characters with real input (as Unicode key events).
func RealType(hwnd uintptr, text string) error {
	if err := Foreground(hwnd); err != nil {
		return err
	}
	for _, r := range syscall.StringToUTF16(text) {
		if r == 0 {
			continue
		}
		for _, up := range []bool{false, true} {
			var in input
			in.typ = 1
			ki := (*keyInput)(unsafe.Pointer(&in.data[0]))
			ki.scan = r
			ki.flags = 4 // KEYEVENTF_UNICODE
			if up {
				ki.flags |= 2
			}
			procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		}
		time.Sleep(15 * time.Millisecond)
	}
	return nil
}

// RealMouse is Mouse with real input: the cursor goes to the point and the
// buttons, wheel and modifiers are pressed there.
func (c *Control) RealMouse(hwnd uintptr, what string, fx, fy float64) error {
	if err := Foreground(hwnd); err != nil {
		return err
	}
	x, y := c.X+int32(fx*float64(c.W)), c.Y+int32(fy*float64(c.H))
	var mods []uint16
	for {
		m, rest, ok := strings.Cut(what, "+")
		if !ok {
			break
		}
		vk, err := vkOf(m)
		if err != nil {
			return err
		}
		mods = append(mods, vk)
		what = rest
	}
	for _, vk := range mods {
		sendKey(vk, false)
		time.Sleep(40 * time.Millisecond)
	}
	procSetCursorPos.Call(uintptr(x), uintptr(y))
	time.Sleep(60 * time.Millisecond)
	const (
		lDown, lUp = 0x0002, 0x0004
		rDown, rUp = 0x0008, 0x0010
		mDown, mUp = 0x0020, 0x0040
		wheel      = 0x0800
	)
	press := func(down, up uint32) {
		sendMouse(down, 0)
		time.Sleep(50 * time.Millisecond)
		sendMouse(up, 0)
	}
	switch what {
	case "move", "drag", "rdrag", "mdrag":
		// A held button stays held: the cursor's move is the drag.
	case "wheelup":
		sendMouse(wheel, 120)
	case "wheeldown":
		sendMouse(wheel, uint32(0x100000000-120))
	case "down":
		sendMouse(lDown, 0)
	case "up":
		sendMouse(lUp, 0)
	case "rdown":
		sendMouse(rDown, 0)
	case "rup":
		sendMouse(rUp, 0)
	case "mdown":
		sendMouse(mDown, 0)
	case "mup":
		sendMouse(mUp, 0)
	case "click":
		press(lDown, lUp)
	case "dclick":
		press(lDown, lUp)
		time.Sleep(60 * time.Millisecond)
		press(lDown, lUp)
	case "rclick":
		press(rDown, rUp)
	case "mclick":
		press(mDown, mUp)
	default:
		return fmt.Errorf("unknown mouse action %q", what)
	}
	time.Sleep(40 * time.Millisecond)
	for i := len(mods) - 1; i >= 0; i-- {
		sendKey(mods[i], true)
	}
	return nil
}

// ScreenSnapshot saves what the screen shows of a window (OpenGL
// content PrintWindow misses included): it should be on top.
func ScreenSnapshot(hwnd uintptr, path string) error {
	var r rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return screenRect(r, path)
}

var procBitBlt = gdi32.NewProc("BitBlt")

func screenRect(r rect, path string) error {
	w, h := int(r.R-r.L), int(r.B-r.T)
	if w <= 0 || h <= 0 {
		return fmt.Errorf("empty window")
	}
	screen, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	defer procDeleteDC.Call(mem)
	type bmiHeader struct {
		Size                         uint32
		Width, Height                int32
		Planes, BitCount             uint16
		Compression, SizeImage       uint32
		XPels, YPels, ClrUsed, ClrIm uint32
	}
	bi := bmiHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return fmt.Errorf("CreateDIBSection failed")
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	defer procSelectObject.Call(mem, old)
	const srcCopy, captureBlt = 0x00CC0020, 0x40000000
	procBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(r.L), uintptr(r.T), srcCopy|captureBlt)
	px := unsafe.Slice((*byte)(bits), w*h*4)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = px[i*4+2], px[i*4+1], px[i*4], 255
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
