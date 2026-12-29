// Package winfo reads how a desktop window behaves as a window on
// Windows: its owner, whether it stays on top, whether it is active and
// enabled, and how small it lets itself be made. Tools compare Eagle's
// dialogs with Beagle's with it (refharness ui's winfo step, Beagle's API).
package winfo

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
	procGetWindow           = user32.NewProc("GetWindow")
	procIsWindowEnabled     = user32.NewProc("IsWindowEnabled")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procGetClientRect       = user32.NewProc("GetClientRect")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procGetClassNameW       = user32.NewProc("GetClassNameW")
	procGetWindowThreadPID  = user32.NewProc("GetWindowThreadProcessId")
	procGetGUIThreadInfo    = user32.NewProc("GetGUIThreadInfo")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procGetAncestor         = user32.NewProc("GetAncestor")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procSendMessageTimeoutW = user32.NewProc("SendMessageTimeoutW")
)

// Window is what a desktop window is like.
type Window struct {
	Hwnd       uintptr `json:"hwnd"`
	Title      string  `json:"title"`
	Class      string  `json:"class"`
	Style      uint32  `json:"style"`
	ExStyle    uint32  `json:"exstyle"`
	TopMost    bool    `json:"topmost"`
	Owner      uintptr `json:"owner"`
	OwnerTitle string  `json:"owner_title"`
	Enabled    bool    `json:"enabled"`
	Visible    bool    `json:"visible"`
	// Active: the active window of its thread (the one whose title bar
	// is drawn active); Focus: the window with the keyboard.
	Active     bool  `json:"active"`
	Focus      bool  `json:"focus"`
	Foreground bool  `json:"foreground"`
	X          int32 `json:"x"`
	Y          int32 `json:"y"`
	W          int32 `json:"w"`
	H          int32 `json:"h"`
	ClientW    int32 `json:"client_w"`
	ClientH    int32 `json:"client_h"`
	// Resizable: a sizing frame (WS_THICKFRAME); Minimize, Maximize: the
	// title bar's buttons.
	Resizable bool `json:"resizable"`
	Minimize  bool `json:"minimize"`
	Maximize  bool `json:"maximize"`
	TaskBar   bool `json:"taskbar"`
	// Icon: the window was given an icon of its own (WM_GETICON; not its
	// class's default).
	Icon bool `json:"icon"`
}

const (
	wsThickFrame  = 0x00040000
	wsMinimizeBox = 0x00020000
	wsMaximizeBox = 0x00010000
	wsExTopMost   = 0x00000008
	wsExToolWin   = 0x00000080
	wsExAppWin    = 0x00040000
)

func text(hwnd uintptr, p *syscall.LazyProc) string {
	buf := make([]uint16, 256)
	n, _, _ := p.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
	return syscall.UTF16ToString(buf[:n])
}

type guiThreadInfo struct {
	Size                                        uint32
	Flags                                       uint32
	Active, Focus, Capture, MenuOwner, MoveSize uintptr
	Caret                                       uintptr
	CaretRect                                   [4]int32
}

// Info describes a window.
func Info(hwnd uintptr) Window {
	w := Window{Hwnd: hwnd, Title: text(hwnd, procGetWindowTextW), Class: text(hwnd, procGetClassNameW)}
	st, _, _ := procGetWindowLongPtrW.Call(hwnd, ^uintptr(15)) // GWL_STYLE (-16)
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, ^uintptr(19)) // GWL_EXSTYLE (-20)
	w.Style, w.ExStyle = uint32(st), uint32(ex)
	w.TopMost = w.ExStyle&wsExTopMost != 0
	w.Resizable = w.Style&wsThickFrame != 0
	w.Minimize = w.Style&wsMinimizeBox != 0
	w.Maximize = w.Style&wsMaximizeBox != 0
	w.Owner, _, _ = procGetWindow.Call(hwnd, 4) // GW_OWNER
	if w.Owner != 0 {
		w.OwnerTitle = text(w.Owner, procGetWindowTextW)
	}
	// A task bar button: unowned and not a tool window, or an app window.
	w.TaskBar = w.ExStyle&wsExAppWin != 0 || (w.Owner == 0 && w.ExStyle&wsExToolWin == 0)
	e, _, _ := procIsWindowEnabled.Call(hwnd)
	v, _, _ := procIsWindowVisible.Call(hwnd)
	w.Enabled, w.Visible = e != 0, v != 0
	tid, _, _ := procGetWindowThreadPID.Call(hwnd, 0)
	gi := guiThreadInfo{Size: uint32(unsafe.Sizeof(guiThreadInfo{}))}
	if r, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&gi))); r != 0 {
		w.Active = gi.Active == hwnd
		if gi.Focus != 0 {
			root, _, _ := procGetAncestor.Call(gi.Focus, 2) // GA_ROOT
			w.Focus = root == hwnd
		}
	}
	var ic uintptr
	procSendMessageTimeoutW.Call(hwnd, 0x007f, 2, 0, 0x2, 500, uintptr(unsafe.Pointer(&ic))) // WM_GETICON ICON_SMALL2, SMTO_ABORTIFHUNG
	w.Icon = ic != 0
	fg, _, _ := procGetForegroundWindow.Call()
	w.Foreground = fg == hwnd
	var r, c [4]int32
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r[0])))
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&c[0])))
	w.X, w.Y, w.W, w.H = r[0], r[1], r[2]-r[0], r[3]-r[1]
	w.ClientW, w.ClientH = c[2]-c[0], c[3]-c[1]
	return w
}

func (w Window) String() string {
	owner := "none"
	if w.Owner != 0 {
		owner = fmt.Sprintf("%q", w.OwnerTitle)
	}
	return fmt.Sprintf("%q class=%s rect=%d,%d %dx%d client=%dx%d topmost=%v owner=%s enabled=%v active=%v focus=%v foreground=%v resizable=%v min=%v max=%v taskbar=%v icon=%v style=%08x exstyle=%08x",
		w.Title, w.Class, w.X, w.Y, w.W, w.H, w.ClientW, w.ClientH, w.TopMost, owner, w.Enabled, w.Active, w.Focus, w.Foreground,
		w.Resizable, w.Minimize, w.Maximize, w.TaskBar, w.Icon, w.Style, w.ExStyle)
}

// Smallest asks a window to be 1 x 1 pixels and tells the size it took
// (Windows keeps a window at least as large as its WM_GETMINMAXINFO
// says), then gives it its size back.
func Smallest(hwnd uintptr) (w, h int32) {
	const swpNoMove, swpNoZOrder, swpNoActivate = 0x2, 0x4, 0x10
	var r [4]int32
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r[0])))
	procSetWindowPos.Call(hwnd, 0, 0, 0, 1, 1, swpNoMove|swpNoZOrder|swpNoActivate)
	var s [4]int32
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&s[0])))
	procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), swpNoMove|swpNoZOrder|swpNoActivate)
	return s[2] - s[0], s[3] - s[1]
}
