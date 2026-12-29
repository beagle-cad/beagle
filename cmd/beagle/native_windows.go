package main

// Native input and window order for tests of the real window setup: the
// API posts Windows mouse messages to Beagle's own desktop windows (so
// each window gets real clicks, unlike imgui-level input, which only works
// with every window inside the main one), and lists those windows from top
// to bottom (to check that dropdowns open above dialogs).

import (
	"sync"
	"syscall"
	"unsafe"
)

var (
	procScreenToClient           = user32.NewProc("ScreenToClient")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procGetClientRect            = user32.NewProc("GetClientRect")
	procGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
)

// screenSize is the primary screen's size in pixels.
func screenSize() (int, int) {
	w, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	h, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	return int(w), int(h)
}

type point struct{ X, Y int32 }

const (
	wmClose       = 0x0010
	wmMouseWheel  = 0x020a
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmMButtonDown = 0x0207
	wmMButtonUp   = 0x0208
	mkLButton     = 0x0001
	mkRButton     = 0x0002
	mkMButton     = 0x0010
)

// nativeRaise brings a desktop window to the front of the others (not
// above topmost ones). It does not activate it: the GLFW backend reads the
// real cursor for the active window, which on the hidden desktop is
// nowhere.
func nativeRaise(hwnd uintptr) {
	const swpNoSize, swpNoMove, swpNoActivate = 0x1, 0x2, 0x10
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate)
}

// nativeClientSize is the size of a desktop window's inside.
func nativeClientSize(hwnd uintptr) (w, h int, ok bool) {
	var r [4]int32
	if ret, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r[0]))); ret == 0 {
		return 0, 0, false
	}
	return int(r[2] - r[0]), int(r[3] - r[1]), true
}

// nativeGrow makes a desktop window dx by dy pixels bigger.
func nativeGrow(hwnd uintptr, dx, dy int) {
	var r [4]int32
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r[0])))
	const swpNoMove, swpNoZOrder, swpNoActivate = 0x2, 0x4, 0x10
	procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(int(r[2]-r[0])+dx), uintptr(int(r[3]-r[1])+dy), swpNoMove|swpNoZOrder|swpNoActivate)
}

// nativeActivate brings a desktop window to the front and gives it the
// keyboard, as clicking it does.
func nativeActivate(hwnd uintptr) {
	nativeRaise(hwnd)
	procSetForegroundWindow.Call(hwnd)
}

// nativeClose asks a window to close, as its title bar's X does.
func nativeClose(hwnd uintptr) {
	procPostMessageW.Call(hwnd, wmClose, 0, 0)
}

// nativeClick posts a left or right click ("l", "r") at a screen point to
// the window there ("move": none), and tells the desktop window it went
// to. The caller puts the mouse at the point.
func nativeClick(x, y float32, button string) (uintptr, bool) {
	p := point{int32(x), int32(y)}
	hwnd := windowAt(p)
	if hwnd == 0 {
		return 0, false
	}
	root := hwnd
	if button != "move" {
		// A real click brings its window to the front.
		nativeRaise(root)
	}
	screen := uintptr(uint32(p.X)&0xffff | (uint32(p.Y)&0xffff)<<16) // WM_MOUSEWHEEL's
	procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&p)))
	lp := uintptr(uint32(p.X)&0xffff | (uint32(p.Y)&0xffff)<<16)
	// No WM_MOUSEMOVE: GLFW would track the mouse, and on the hidden
	// desktop Windows says at once that it left the window, which can
	// come before the button. The API puts the mouse there instead.
	switch button {
	case "move":
	case "down": // the left button pressed (a drag: "move", then "up")
		procPostMessageW.Call(hwnd, wmLButtonDown, mkLButton, lp)
	case "up":
		procPostMessageW.Call(hwnd, wmLButtonUp, 0, lp)
	case "r":
		procPostMessageW.Call(hwnd, wmRButtonDown, mkRButton, lp)
		procPostMessageW.Call(hwnd, wmRButtonUp, 0, lp)
	case "m":
		procPostMessageW.Call(hwnd, wmMButtonDown, mkMButton, lp)
		procPostMessageW.Call(hwnd, wmMButtonUp, 0, lp)
	case "wheelup", "wheeldown": // one notch of the mouse wheel
		delta := int16(120)
		if button == "wheeldown" {
			delta = -120
		}
		procPostMessageW.Call(hwnd, wmMouseWheel, uintptr(uint16(delta))<<16, screen)
	default:
		procPostMessageW.Call(hwnd, wmLButtonDown, mkLButton, lp)
		procPostMessageW.Call(hwnd, wmLButtonUp, 0, lp)
	}
	return root, true
}

// windowAt is the window a click at a screen point goes to: the topmost
// of Beagle's visible windows there that takes the mouse (a tooltip lets
// clicks through).
func windowAt(p point) uintptr {
	const wsExTransparent = 0x20
	for _, w := range zOrder() {
		if p.X < w.X || p.Y < w.Y || p.X >= w.X+w.W || p.Y >= w.Y+w.H {
			continue
		}
		ex, _, _ := procGetWindowLongPtrW.Call(w.Hwnd, ^uintptr(19)) // GWL_EXSTYLE (-20)
		if ex&wsExTransparent != 0 {
			continue
		}
		return w.Hwnd
	}
	return 0
}

// desktopWindow is one of Beagle's windows on the desktop.
type desktopWindow struct {
	Title      string  `json:"title"`
	Hwnd       uintptr `json:"hwnd"`
	X, Y, W, H int32
}

// zOrder lists this process's visible top-level windows, topmost first.
func zOrder() []desktopWindow {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumOut = nil
	procEnumWindows.Call(enumCallback, 0)
	return enumOut
}

// The EnumWindows callback is made once: Go never frees callbacks and
// allows only about 2000 (a callback per call would end long runs with
// "too many callback functions").
var (
	enumMu       sync.Mutex
	enumOut      []desktopWindow
	enumCallback = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var wp uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
		if wp != uint32(syscall.Getpid()) {
			return 1
		}
		if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		buf := make([]uint16, 256)
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
		var r struct{ L, T, R, B int32 }
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		enumOut = append(enumOut, desktopWindow{syscall.UTF16ToString(buf[:n]), hwnd, r.L, r.T, r.R - r.L, r.B - r.T})
		return 1
	})
)
