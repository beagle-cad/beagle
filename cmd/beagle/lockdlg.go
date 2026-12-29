package main

import (
	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// lockDialog is Eagle's "File locking" question for a drawing loaded while
// someone else holds its lock: the lock's description, then Save as...
// (the default), Retry, Delete lock and Ignore. Ignore, Esc or closing
// keeps editing; WRITE to the file then warns (editor.Save).
type lockDialog struct {
	opened bool
	d      *drawingTab // the drawing (nil for a text file)
	path   string
	info   editor.LockInfo
	saveAs func() // Save as...
	relock func() // after Retry or Delete lock: lock it, if locking is on
}

const lockTitle = "File locking"

// checkLock asks about a drawing's file locked by someone else.
func (a *app) checkLock(d *drawingTab) {
	if d == nil {
		return
	}
	if l, ok := editor.ForeignLock(d.ed.Path); ok {
		a.lockDlgs = append(a.lockDlgs, &lockDialog{d: d, path: d.ed.Path, info: l,
			saveAs: d.saveAs, relock: func() { d.lockKey = "" }})
	}
}

func (ld *lockDialog) draw(a *app) {
	if !ld.opened {
		imgui.OpenPopupStr(lockTitle)
		ld.opened = true
	}
	if !beginModal(lockTitle, nil, imgui.WindowFlagsAlwaysAutoResize) {
		a.lockDlgs = a.lockDlgs[1:]
		return
	}
	imgui.PushTextWrapPosV(460)
	imgui.TextUnformatted(ld.info.Text(ld.path) + "\n\nPlease select one of the options below. With 'Ignore' or " +
		"cancelling the dialog you can continue editing the drawing(s) and save later under a different name.")
	imgui.PopTextWrapPos()
	imgui.Spacing()
	bw := imgui.Vec2{X: px(80), Y: 0}
	imgui.SetCursorPosX(imgui.WindowWidth() - 4*bw.X - 3*imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	done := false
	if dialogButton("Save as...", bw) || (enterPressed() && !imgui.IsAnyItemActive()) {
		done = true
		ld.saveAs()
	}
	imgui.SameLine()
	if dialogButton("Retry", bw) {
		if _, ok := editor.ForeignLock(ld.path); !ok {
			done = true
			ld.relock()
		}
	}
	imgui.SameLine()
	if dialogButton("Delete lock", bw) {
		if err := editor.DeleteLock(ld.path); err != nil {
			a.status = err.Error()
		}
		ld.relock()
		done = true
	}
	imgui.SameLine()
	if dialogButton("Ignore", bw) || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		a.lockDlgs = a.lockDlgs[1:]
	}
	imgui.EndPopup()
}

// syncLock locks the drawing's file while locking is on (SET LOCKING,
// Options > Backup / Locking) and unlocks it when it is turned off, as
// Eagle does at once.
func (d *drawingTab) syncLock() { syncFileLock(&d.lockKey, &d.lockPath, d.ed.Path) }

// syncFileLock locks or unlocks a file as the locking setting asks, when
// it or the file changed (key and locked remember the last state).
func syncFileLock(key, locked *string, path string) {
	on := editor.SharedSettings.Option("LOCKING") == "ON"
	k := path
	if on {
		k += "\x00on"
	}
	if k == *key {
		return
	}
	if *locked != "" && *locked != path {
		editor.Unlock(*locked) // saved under another name
	}
	*key, *locked = k, path
	if on {
		editor.Lock(path)
	} else {
		editor.Unlock(path)
	}
}

// checkTextLock asks about a text file locked by someone else (Eagle
// locks the files of its text editor too).
func (a *app) checkTextLock(t *textTab) {
	if l, ok := editor.ForeignLock(t.file); ok {
		a.lockDlgs = append(a.lockDlgs, &lockDialog{path: t.file, info: l,
			saveAs: func() { t.askName, t.nameEdit = true, t.file }, relock: func() { t.lockKey = "" }})
	}
}
