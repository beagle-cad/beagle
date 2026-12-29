package main

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// The automation API's file_dialog: a GUI test answers an Open or Save as
// dialog of Beagle's as a user would, typing the file name and pressing
// the dialog's default button. The dialog is the system's (modal, on the
// GUI thread), so the request is served on the connection's goroutine.

var (
	procGetClassNameW         = user32.NewProc("GetClassNameW")
	procInternalGetWindowText = user32.NewProc("InternalGetWindowText")
	procEnumChildWindows      = user32.NewProc("EnumChildWindows")
	procGetDlgCtrlID          = user32.NewProc("GetDlgCtrlID")
	procSendMessageW          = user32.NewProc("SendMessageW")
	procIsWindow              = user32.NewProc("IsWindow")
)

// fileNameBox finds the file name box among all of a dialog's descendants
// (Windows' newer file dialog nests it inside its own windows).
// A folder picker (pickFolderDialog's) has no file name box: its
// "Folder:" Edit instead.
func fileNameBox(dlg uintptr) uintptr {
	if b := findChild(dlg, childName); b != 0 {
		return b
	}
	return findChild(dlg, childFolder)
}

// okButton is the dialog's default button (Open / Save / Select Folder,
// ID 1).
func okButton(dlg uintptr) uintptr { return findChild(dlg, childOK) }

const (
	childName = iota
	childOK
	childFolder
)

func findChild(dlg uintptr, mode int) uintptr {
	childMu.Lock()
	defer childMu.Unlock()
	childFound, childMode = 0, mode
	procEnumChildWindows.Call(dlg, childCallback, 0)
	return childFound
}

var (
	childMu       sync.Mutex
	childFound    uintptr
	childMode     int
	childCallback = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		id, _, _ := procGetDlgCtrlID.Call(hwnd)
		switch childMode {
		case childOK:
			if id == idOK && windowClass(hwnd) == "Button" {
				childFound = hwnd
				return 0
			}
			return 1
		case childFolder:
			if id == folderNameEdit && windowClass(hwnd) == "Edit" {
				childFound = hwnd
				return 0
			}
			return 1
		}
		// Open: the Edit of the box (cmb13, 0x47c: the ComboBox and its
		// Edit share the ID, and typing into the ComboBox leaves the name
		// unchanged); Save as: its Edit (0x3e9, inside a ComboBox; a
		// toolbar has that ID too, hence the class).
		if (id == fileNameCtrl || id == saveNameEdit) && windowClass(hwnd) == "Edit" {
			childFound = hwnd
			return 0
		}
		return 1
	})
)

// dialogWindows lists this process's visible dialog-class windows (title,
// handle). It runs off the GUI thread while that thread sits in the
// modal dialog, so it sends no message to any window: zOrder's
// GetWindowText sends WM_GETTEXT, which would block on the GUI thread
// while that thread waits for zOrder's lock (a deadlock).
func dialogWindows() []desktopWindow {
	dlgMu.Lock()
	defer dlgMu.Unlock()
	dlgOut = nil
	procEnumWindows.Call(dlgCallback, 0)
	return dlgOut
}

var (
	dlgMu       sync.Mutex
	dlgOut      []desktopWindow
	dlgCallback = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != uint32(syscall.Getpid()) || windowClass(hwnd) != "#32770" {
			return 1
		}
		if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		buf := make([]uint16, 256)
		n, _, _ := procInternalGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
		dlgOut = append(dlgOut, desktopWindow{Title: syscall.UTF16ToString(buf[:n]), Hwnd: hwnd})
		return 1
	})
)

const (
	wmCommand      = 0x0111
	wmSetText      = 0x000c
	wmKeyDown      = 0x0100
	wmChar         = 0x0102
	emSetSel       = 0x00b1
	vkReturn       = 0x0d
	bmClick        = 0x00f5
	idOK           = 1
	fileNameCtrl   = 0x47c // the file name box (cmb13) of Windows' Open dialog
	saveNameEdit   = 0x3e9 // the Save as dialog's file name Edit
	folderNameEdit = 0x480 // the folder picker's "Folder:" Edit
)

func windowClass(hwnd uintptr) string {
	buf := make([]uint16, 64)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 64)
	return syscall.UTF16ToString(buf[:n])
}

// answerFileDialog waits for a file dialog titled title (any if "") and
// answers it with path: the name typed into its file name box, then its
// default button. A confirmation that follows (Windows' "Confirm Save As":
// the file exists) is answered No and reported, never Yes.
func answerFileDialog(title, path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	seen := ""
	for time.Now().Before(deadline) {
		for _, w := range dialogWindows() {
			if title != "" && w.Title != title {
				continue
			}
			// The newer dialog makes its controls after it shows: wait
			// for the box.
			box := fileNameBox(w.Hwnd)
			if box == 0 {
				seen = w.Title
				continue
			}
			typeInto(box, path)
			time.Sleep(300 * time.Millisecond)
			// A posted click on the button (the newer dialog ignores a posted
			// IDOK or BN_CLICKED).
			if ok := okButton(w.Hwnd); ok != 0 {
				procPostMessageW.Call(ok, bmClick, 0, 0)
			} else {
				procPostMessageW.Call(box, wmKeyDown, vkReturn, 1)
			}
			return awaitClosed(w.Hwnd, path)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if seen != "" {
		return fmt.Errorf("file_dialog: %q has no file name box", seen)
	}
	return fmt.Errorf("file_dialog: no file dialog %q", title)
}

// typeInto replaces a box's text with keystrokes, as a user types: the
// newer dialog keeps its own copy of the name and does not see WM_SETTEXT
// (it then saves under the name it suggested).
func typeInto(box uintptr, text string) {
	procSendMessageW.Call(box, emSetSel, 0, ^uintptr(0)) // select all
	procPostMessageW.Call(box, wmChar, 0x08, 1)          // and delete it
	for _, r := range syscall.StringToUTF16(text) {
		if r != 0 {
			procPostMessageW.Call(box, wmChar, uintptr(r), 1)
		}
	}
}

// awaitClosed waits for the dialog to close after its button was pressed.
func awaitClosed(dlg uintptr, path string) error {
	until := time.Now().Add(10 * time.Second)
	for time.Now().Before(until) {
		if alive, _, _ := procIsWindow.Call(dlg); alive == 0 {
			return nil
		}
		for _, d := range dialogWindows() {
			if d.Hwnd != dlg && d.Title == "Confirm Save As" {
				procPostMessageW.Call(d.Hwnd, wmClose, 0, 0) // No
				return fmt.Errorf("file_dialog: Windows asked to replace an existing file (answered No): %s", path)
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("file_dialog: the dialog did not close")
}
