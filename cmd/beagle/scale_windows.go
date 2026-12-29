package main

var procGetDpiForSystem = user32.NewProc("GetDpiForSystem")

// systemScale is the system's DPI over 96 (GLFW makes Beagle DPI aware,
// so Windows reports the real DPI).
func systemScale() float32 {
	if procGetDpiForSystem.Find() != nil {
		return 1
	}
	dpi, _, _ := procGetDpiForSystem.Call()
	if dpi == 0 {
		return 1
	}
	return float32(dpi) / 96
}
