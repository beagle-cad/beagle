package main

import (
	"os"
	"strconv"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// uiScale is the user interface's scale for high DPI screens: the fonts,
// imgui's sizes and every pixel size of Beagle's windows and dialogs (px)
// grow with it. Options > User interface > "Enable High DPI Scaling" (on)
// takes it from the system's DPI (96 is 1); BEAGLE_UI_SCALE sets it. It
// is read at start.
var uiScale float32 = 1

// px scales a size given in pixels at 96 DPI.
func px(v float32) float32 { return v * uiScale }

func setupScale() {
	uiScale = 1
	if s, err := strconv.ParseFloat(os.Getenv("BEAGLE_UI_SCALE"), 32); err == nil && s > 0 {
		uiScale = float32(s)
	} else if editor.SharedSettings.PrefInt("Interface.HighDpiScaling", 1) != 0 {
		uiScale = systemScale()
	}
	uiScale = min(max(uiScale, 1), 4)
}

// scaleStyle scales imgui's paddings, spacings and borders.
func scaleStyle() {
	if uiScale != 1 {
		imgui.CurrentStyle().ScaleAllSizes(uiScale)
	}
}
