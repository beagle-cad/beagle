package main

import (
	"encoding/binary"
	"unsafe"

	"github.com/AllenDang/cimgui-go/imgui"
)

var (
	procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
)

const wmSetIcon = 0x0080

// iconHandles are the kinds' icons, small (16) and big (32), made once.
var iconHandles = map[string][2]uintptr{}

// windowIconHandle makes a kind's icon a Windows icon.
func windowIconHandle(kind string) [2]uintptr {
	if h, ok := iconHandles[kind]; ok {
		return h
	}
	var h [2]uintptr
	for i, n := range []int{16, 32} {
		img := windowIcon(kind, n)
		// An icon resource: its header (twice the height: colours, then
		// the mask), the pixels bottom-up in BGRA, an empty mask (the
		// alpha decides).
		mask := ((n + 31) / 32) * 4 * n
		b := make([]byte, 40, 40+n*n*4+mask)
		binary.LittleEndian.PutUint32(b[0:], 40)
		binary.LittleEndian.PutUint32(b[4:], uint32(n))
		binary.LittleEndian.PutUint32(b[8:], uint32(2*n))
		binary.LittleEndian.PutUint16(b[12:], 1)
		binary.LittleEndian.PutUint16(b[14:], 32)
		for y := n - 1; y >= 0; y-- {
			for x := 0; x < n; x++ {
				c := img.RGBAAt(x, y)
				// Unpremultiplied, as icons are.
				r, g, bl := c.R, c.G, c.B
				if c.A > 0 && c.A < 255 {
					r, g, bl = uint8(int(r)*255/int(c.A)), uint8(int(g)*255/int(c.A)), uint8(int(bl)*255/int(c.A))
				}
				b = append(b, bl, g, r, c.A)
			}
		}
		b = append(b, make([]byte, mask)...)
		h[i], _, _ = procCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 1, 0x00030000, uintptr(n), uintptr(n), 0)
	}
	iconHandles[kind] = h
	return h
}

// iconSet is the icon kind each desktop window was given.
var iconSet = map[uintptr]string{}

// setWindowIcon gives a desktop window a kind's icon (once).
func setWindowIcon(hwnd uintptr, kind string) {
	if hwnd == 0 || iconSet[hwnd] == kind {
		return
	}
	h := windowIconHandle(kind)
	if h[0] == 0 {
		return
	}
	procSendMessageW.Call(hwnd, wmSetIcon, 0, h[0]) // ICON_SMALL
	procSendMessageW.Call(hwnd, wmSetIcon, 1, h[1]) // ICON_BIG
	iconSet[hwnd] = kind
}

// syncWindowIcons gives each window its kind's icon: the Control Panel
// Beagle's, each editor its kind's, each dialog its editor's (as Eagle's
// dialogs show their editor's).
func (a *app) syncWindowIcons() {
	if a.single {
		return
	}
	setWindowIcon(imgui.MainViewport().PlatformHandleRaw(), "cp")
	for _, t := range a.tabs {
		if vp := a.viewports[t]; vp != nil && vp.ID() != imgui.MainViewport().ID() {
			setWindowIcon(vp.PlatformHandleRaw(), windowKind(t))
		}
	}
	for hwnd, d := range dialogWins {
		o := d.owner
		for dialogWins[o] != nil && dialogWins[o].owner != o {
			o = dialogWins[o].owner
		}
		if k, ok := iconSet[o]; ok {
			setWindowIcon(hwnd, k)
		}
	}
}
