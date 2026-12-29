package main

import "beagle/internal/winfo"

// windowInfo describes Beagle's desktop windows as windows (owner, on top,
// active, enabled, frame), topmost first, for tests that compare its
// dialogs with Eagle's (refharness ui's winfo step). With a title, that
// window's smallest size is measured too.
func windowInfo(title string) (map[string]any, bool) {
	var ws []winfo.Window
	var sw, sh int32
	found := title == ""
	for _, w := range zOrder() {
		ws = append(ws, winfo.Info(w.Hwnd))
		if w.Title == title {
			sw, sh = winfo.Smallest(w.Hwnd)
			found = true
		}
	}
	return map[string]any{"windows": ws, "smallest_w": sw, "smallest_h": sh}, found
}
