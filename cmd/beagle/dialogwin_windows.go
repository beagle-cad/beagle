package main

// Dialogs as Windows dialogs, as Eagle's Qt dialogs are: a dialog's
// desktop window is owned by the window it belongs to (above that one only, not above other
// programs), has no minimize or maximize button and no task bar button,
// becomes the active window when it opens, and is never made smaller than
// its contents. While a modal dialog is open every other Beagle window is
// disabled (a click on one brings the dialog forward), and nothing is
// dimmed.

import (
	"syscall"
	"unsafe"

	"github.com/AllenDang/cimgui-go/imgui"
)

var (
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW   = user32.NewProc("CallWindowProcW")
	procGetWindow         = user32.NewProc("GetWindow")
	procEnableWindow      = user32.NewProc("EnableWindow")
	procSetActiveWindow   = user32.NewProc("SetActiveWindow")
	procGetClassLongPtrW  = user32.NewProc("GetClassLongPtrW")
	procSetClassLongPtrW  = user32.NewProc("SetClassLongPtrW")
	procShowWindow        = user32.NewProc("ShowWindow")
)

const (
	gwlStyle        = ^uintptr(15) // GWL_STYLE (-16)
	gwlExStyle      = ^uintptr(19) // GWL_EXSTYLE (-20)
	gwlpWndProc     = ^uintptr(3)  // GWLP_WNDPROC (-4)
	gwlpHwndParent  = ^uintptr(7)  // GWLP_HWNDPARENT (-8): the owner
	wsMinimizeBox   = 0x00020000
	wsMaximizeBox   = 0x00010000
	wsExToolWindow  = 0x00000080
	wsExAppWindow   = 0x00040000
	wsExTopMost     = 0x00000008
	wmGetMinMaxInfo = 0x0024
	wmSizing        = 0x0214
	wmNCDestroy     = 0x0082
	wsCaption       = 0x00C00000
	gclStyle        = ^uintptr(25) // GCL_STYLE (-26)
	csDropShadow    = 0x00020000
)

// dialogWin is a dialog's desktop window.
type dialogWin struct {
	owner     uintptr
	modal     bool
	frame     int32
	minW      int32 // the smallest inside, pixels
	minH      int32
	prevProc  uintptr
	activated bool
	// userSized: the user dragged its frame since the size was last kept.
	userSized bool
}

// dialogWins are the dialogs' desktop windows, by handle.
var dialogWins = map[uintptr]*dialogWin{}

// disabledByModal are the windows disabled while a modal dialog is open.
var disabledByModal = map[uintptr]bool{}

// noteDialogWindow tells that the current window (just begun) is a dialog
// of owner's desktop window (the main one if nil; the dialog it was opened
// from when it is drawn inside another dialog), and the smallest its inside
// may be.
func noteDialogWindow(owner *imgui.Viewport, modal bool, minW, minH float32) {
	vp := imgui.WindowViewport()
	if vp == nil || vp.ID() == imgui.MainViewport().ID() {
		return // inside the main window (single-window runs)
	}
	hwnd := vp.PlatformHandleRaw()
	if hwnd == 0 {
		return // its desktop window comes at the end of the frame
	}
	o := uintptr(0)
	if w := imgui.InternalCurrentWindow(); w != nil {
		if p := w.ParentWindow(); p != nil && p.CData != nil {
			if pv := p.RootWindow().Viewport(); pv != nil && pv.CData != nil {
				v := pv.ImGuiViewport()
				if h := v.PlatformHandleRaw(); h != hwnd && dialogWins[h] != nil {
					o = h // a dialog over a dialog
				}
			}
		}
	}
	if o == 0 && owner != nil {
		o = owner.PlatformHandleRaw()
	}
	if o == 0 || o == hwnd {
		o = imgui.MainViewport().PlatformHandleRaw()
	}
	d := dialogWins[hwnd]
	if d == nil {
		d = &dialogWin{}
		dialogWins[hwnd] = d
	}
	d.owner, d.modal, d.frame = o, modal, imgui.FrameCount()
	d.minW, d.minH = int32(minW+0.5), int32(minH+0.5)
	if sz := imgui.WindowSize(); sz.X < minW || sz.Y < minH {
		// Never smaller than its contents (a size kept from a smaller
		// one): imgui gives its desktop window the new size.
		imgui.SetWindowSizeVec2(imgui.Vec2{X: max(sz.X, minW), Y: max(sz.Y, minH)})
	}
}

// dialogUserSized tells whether the user changed the size of the current
// dialog's desktop window by its frame since the last call.
func dialogUserSized() bool {
	vp := imgui.WindowViewport()
	if vp == nil {
		return false
	}
	d := dialogWins[vp.PlatformHandleRaw()]
	if d == nil || !d.userSized {
		return false
	}
	d.userSized = false
	return true
}

// dialogResizedBy notes that the user resized a dialog's desktop window
// (the API's native_resize, which stands for a drag of its frame).
func dialogResizedBy(hwnd uintptr) {
	if d := dialogWins[hwnd]; d != nil {
		d.userSized = true
	}
}

type minMaxInfo struct {
	Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize [2]int32
}

// dialogProc keeps a dialog's desktop window at least its smallest size
// and notes drags of its frame; everything else goes to the window's own
// procedure (GLFW's, through imgui's).
var dialogProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	d := dialogWins[hwnd]
	if d == nil {
		return 0
	}
	prev := d.prevProc
	switch msg {
	case wmSizing:
		d.userSized = true
	case wmNCDestroy:
		procSetWindowLongPtrW.Call(hwnd, gwlpWndProc, prev)
		delete(dialogWins, hwnd)
		delete(disabledByModal, hwnd)
	}
	r, _, _ := procCallWindowProcW.Call(prev, hwnd, msg, wp, lp)
	if msg == wmGetMinMaxInfo && (d.minW > 0 || d.minH > 0) {
		fw, fh := frameSize(hwnd)
		mi := *(**minMaxInfo)(unsafe.Pointer(&lp)) // lp points at it
		mi.MinTrackSize[0] = max(mi.MinTrackSize[0], d.minW+fw)
		mi.MinTrackSize[1] = max(mi.MinTrackSize[1], d.minH+fh)
	}
	return r
})

// frameSize is how much bigger a window is than its inside.
func frameSize(hwnd uintptr) (int32, int32) {
	var r, c [4]int32
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r[0])))
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&c[0])))
	return (r[2] - r[0]) - (c[2] - c[0]), (r[3] - r[1]) - (c[3] - c[1])
}

// syncDialogWindows makes the dialogs drawn this frame behave as Windows
// dialogs, and disables the other windows while a modal one is open. It
// runs at the end of each frame.
func (a *app) syncDialogWindows() {
	now := imgui.FrameCount()
	var back []uintptr // owners of dialogs closing, activated last
	// A dialog that closes takes the windows it owns with it (Windows
	// destroys them): those opened from it (the Routing Variants Dialog
	// from the Main Setup, which closes) go to its own owner first.
	for _, d := range dialogWins {
		for o := dialogWins[d.owner]; o != nil && o.frame != now && d.frame == now; o = dialogWins[d.owner] {
			d.owner = o.owner
		}
	}
	const swpNoSize, swpNoMove, swpNoZOrder, swpNoActivate, swpFrameChanged = 0x1, 0x2, 0x4, 0x10, 0x20
	for hwnd, d := range dialogWins {
		if ok, _, _ := procIsWindow.Call(hwnd); ok == 0 {
			delete(dialogWins, hwnd)
			continue
		}
		if d.frame != now {
			// Not drawn this frame: closing. The window it belongs to is
			// the active one again, as when Eagle's dialogs close.
			if d.activated {
				d.activated = false
				back = append(back, d.owner)
			}
			continue
		}
		if o, _, _ := procGetWindow.Call(hwnd, 4); o != d.owner { // GW_OWNER
			procSetWindowLongPtrW.Call(hwnd, gwlpHwndParent, d.owner)
		}
		st, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlStyle)
		ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
		changed := false
		if st&(wsMinimizeBox|wsMaximizeBox) != 0 {
			procSetWindowLongPtrW.Call(hwnd, gwlStyle, st&^(wsMinimizeBox|wsMaximizeBox))
			changed = true
		}
		// Owned, it has no task bar button without imgui's tool window
		// style (which also gives it a tool window's frame).
		if ex&(wsExToolWindow|wsExAppWindow) != 0 {
			procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex&^(wsExToolWindow|wsExAppWindow))
			changed = true
		}
		if ex&wsExTopMost != 0 {
			procSetWindowPos.Call(hwnd, ^uintptr(1), 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate) // HWND_NOTOPMOST
		}
		if changed {
			procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoZOrder|swpNoActivate|swpFrameChanged)
		}
		if d.prevProc == 0 {
			d.prevProc, _, _ = procGetWindowLongPtrW.Call(hwnd, gwlpWndProc)
			procSetWindowLongPtrW.Call(hwnd, gwlpWndProc, dialogProc)
		}
		if !d.activated {
			// The active window, as a dialog is when it opens: its title
			// bar drawn active, the keyboard in it.
			d.activated = true
			procSetActiveWindow.Call(hwnd)
		}
	}
	// A modal dialog disables the other windows, as Eagle's (Qt's
	// application modal dialogs) do.
	var modal uintptr
	if w := imgui.InternalTopMostAndVisiblePopupModal(); w != nil && w.CData != nil {
		if vp := w.Viewport(); vp != nil && vp.CData != nil {
			v := vp.ImGuiViewport()
			modal = v.PlatformHandleRaw()
		}
	}
	if modal != 0 && modal == imgui.MainViewport().PlatformHandleRaw() {
		modal = 0 // inside the main window (single-window runs): imgui blocks the rest
	}
	keep := map[uintptr]bool{}
	if modal != 0 {
		for _, w := range zOrder() {
			if w.Hwnd == modal {
				continue
			}
			ex, _, _ := procGetWindowLongPtrW.Call(w.Hwnd, gwlExStyle)
			if ex&wsExTopMost != 0 {
				continue // a dropdown, menu or tool tip over it
			}
			keep[w.Hwnd] = true
			if !disabledByModal[w.Hwnd] {
				disabledByModal[w.Hwnd] = true
				procEnableWindow.Call(w.Hwnd, 0)
			}
		}
	}
	for h := range disabledByModal {
		if !keep[h] {
			// Enabled again before the dialog's window goes, so that
			// Windows gives the activation back to its owner.
			procEnableWindow.Call(h, 1)
			delete(disabledByModal, h)
		}
	}
	for _, h := range back {
		procSetActiveWindow.Call(h)
	}
}

// syncPopupShadows gives the dropdowns, menus and tool tips that have a
// desktop window of their own (always on top, without a frame) Windows's
// drop shadow, as Eagle's (Qt's) have. Windows adds it when a window of a
// class with CS_DROPSHADOW is shown: GLFW's class lends it for the moment
// the window is shown again (the editor and dialog windows, of the same
// class, keep their own).
func syncPopupShadows() {
	const swHide, swShowNA = 0, 8
	seen := map[uintptr]bool{}
	for _, w := range zOrder() {
		if windowClass(w.Hwnd) == "SysShadow" {
			continue // Windows's shadows themselves
		}
		ex, _, _ := procGetWindowLongPtrW.Call(w.Hwnd, gwlExStyle)
		st, _, _ := procGetWindowLongPtrW.Call(w.Hwnd, gwlStyle)
		if ex&wsExTopMost == 0 || st&wsCaption != 0 {
			continue
		}
		seen[w.Hwnd] = true
		if popupShadows[w.Hwnd] {
			continue
		}
		popupShadows[w.Hwnd] = true
		cs, _, _ := procGetClassLongPtrW.Call(w.Hwnd, gclStyle)
		procSetClassLongPtrW.Call(w.Hwnd, gclStyle, cs|csDropShadow)
		procShowWindow.Call(w.Hwnd, swHide)
		procShowWindow.Call(w.Hwnd, swShowNA)
		procSetClassLongPtrW.Call(w.Hwnd, gclStyle, cs)
	}
	for h := range popupShadows {
		if !seen[h] {
			delete(popupShadows, h) // hidden: shown again, it gets one again
		}
	}
}

// popupShadows are the popup windows given a shadow while they are shown.
var popupShadows = map[uintptr]bool{}
