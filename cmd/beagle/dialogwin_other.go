//go:build !windows

package main

import "github.com/AllenDang/cimgui-go/imgui"

// Dialogs behave as Windows dialogs on Windows only (dialogwin_windows.go).

func noteDialogWindow(*imgui.Viewport, bool, float32, float32) {}
func dialogUserSized() bool                                    { return false }
func (a *app) syncDialogWindows()                              {}
func dialogResizedBy(uintptr)                                  {}
func (a *app) syncWindowIcons()                                {}
func syncPopupShadows()                                        {}
