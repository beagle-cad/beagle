//go:build !windows

package main

// Native input and window order exist on Windows only.

type desktopWindow struct {
	Title      string  `json:"title"`
	Hwnd       uintptr `json:"hwnd"`
	X, Y, W, H int32
}

func nativeClose(uintptr)                                     {}
func nativeRaise(uintptr)                                     {}
func nativeClientSize(uintptr) (int, int, bool)               { return 0, 0, false }
func nativeGrow(uintptr, int, int)                            {}
func nativeClick(x, y float32, button string) (uintptr, bool) { return 0, false }
func zOrder() []desktopWindow                                 { return nil }
func screenSize() (int, int)                                  { return 0, 0 }
func nativeActivate(uintptr)                                  {}

func windowInfo(string) (map[string]any, bool) { return nil, false }
