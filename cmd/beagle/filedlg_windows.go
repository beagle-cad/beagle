package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/AllenDang/cimgui-go/imgui"
)

// Windows' own Open, Save As and folder dialogs (comdlg32 and shell32,
// called directly: no C code, so beagle.exe stays a single file). The
// dialogs are modal: the editor waits while one is open.

var (
	comdlg32             = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")
	shell32              = syscall.NewLazyDLL("shell32.dll")
	procSHBrowseFolder   = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromID  = shell32.NewProc("SHGetPathFromIDListW")
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
	user32               = syscall.NewLazyDLL("user32.dll")
	procGetActiveWindow  = user32.NewProc("GetActiveWindow")
)

// nativeDialogs is turned off for scripted runs (-events), whose
// system dialogs nobody could answer.
var nativeDialogs = true

// openFileNameW is OPENFILENAMEW.
type openFileNameW struct {
	structSize    uint32
	owner         uintptr
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved      uintptr
	reserved2     uint32
	flagsEx       uint32
}

const (
	ofnOverwritePrompt = 0x2
	ofnNoChangeDir     = 0x8
	ofnPathMustExist   = 0x800
	ofnFileMustExist   = 0x1000
	ofnExplorer        = 0x80000
)

// filterList is the dialog's file type list: pairs of description and
// patterns, each NUL-terminated, ending with an extra NUL.
func filterList(filters []fileFilter) *uint16 {
	var u []uint16
	for _, f := range filters {
		label := f.name + " (" + f.patterns + ")"
		if f.name == f.patterns {
			label = f.patterns // Eagle's "*.cam" alone
		}
		u = append(u, utf16(label)...)
		u = append(u, utf16(f.patterns)...)
	}
	u = append(u, 0)
	return &u[0]
}

// utf16 converts a string to NUL-terminated UTF-16.
func utf16(s string) []uint16 {
	u, _ := syscall.UTF16FromString(s)
	return u
}

func ptr(s string) *uint16 {
	if s == "" {
		return nil
	}
	return &utf16(s)[0]
}

func fileDialog(save bool, title string, filters []fileFilter, dir, name, defExt string) (string, bool) {
	buf := make([]uint16, 32768)
	copy(buf, utf16(name))
	owner := dialogOwner()
	o := openFileNameW{
		owner:       owner,
		filter:      filterList(filters),
		filterIndex: 1,
		file:        &buf[0],
		maxFile:     uint32(len(buf)),
		initialDir:  ptr(dir),
		title:       ptr(title),
		defExt:      ptr(strings.TrimPrefix(defExt, ".")),
		flags:       ofnExplorer | ofnNoChangeDir | ofnPathMustExist,
	}
	o.structSize = uint32(unsafe.Sizeof(o))
	proc := procGetOpenFileNameW
	if save {
		proc = procGetSaveFileNameW
		o.flags |= ofnOverwritePrompt
	} else {
		o.flags |= ofnFileMustExist
	}
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&o)))
	releaseMouse()
	if r == 0 {
		return "", false // cancelled
	}
	return syscall.UTF16ToString(buf), true
}

// openFileDialog asks for an existing file.
func openFileDialog(title string, filters []fileFilter, dir string) (string, bool) {
	return fileDialog(false, title, filters, dir, "", "")
}

// saveFileDialog asks for a file to write (confirming an overwrite);
// name is the suggested file name and defExt the extension added when the
// user types none.
func saveFileDialog(title string, filters []fileFilter, dir, name, defExt string) (string, bool) {
	if dir == "" && filepath.IsAbs(name) {
		dir, name = filepath.Dir(name), filepath.Base(name)
	}
	return fileDialog(true, title, filters, dir, name, defExt)
}

// browseInfoW is BROWSEINFOW.
type browseInfoW struct {
	owner       uintptr
	root        uintptr
	displayName *uint16
	title       *uint16
	flags       uint32
	callback    uintptr
	lParam      uintptr
	image       int32
}

// folderDialog asks for a directory.
func folderDialog(title string) (string, bool) {
	procCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED, for the new dialog style
	owner := dialogOwner()
	name := make([]uint16, 260)
	bi := browseInfoW{owner: owner, displayName: &name[0], title: ptr(title),
		flags: 0x1 | 0x40} // BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE
	id, _, _ := procSHBrowseFolder.Call(uintptr(unsafe.Pointer(&bi)))
	releaseMouse()
	if id == 0 {
		return "", false
	}
	defer procCoTaskMemFree.Call(id)
	path := make([]uint16, 32768)
	if r, _, _ := procSHGetPathFromID.Call(id, uintptr(unsafe.Pointer(&path[0]))); r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(path), true
}

// releaseMouse tells imgui the mouse buttons are up after a system dialog:
// the release of the click that opened it goes to the dialog, and imgui,
// still seeing the button held, would lose the first click after it.
func releaseMouse() {
	io := imgui.CurrentIO()
	for b := int32(0); b < 3; b++ {
		io.AddMouseButtonEvent(b, false)
	}
}

// dialogOwner is the desktop window of the imgui window that opens a
// system dialog (a drawing's, from its menu), so that closing the dialog
// gives that window back the focus. The thread's active window can be
// the Control Panel, which would then come in front of the drawing.
func dialogOwner() uintptr {
	if vp := imgui.WindowViewport(); vp != nil && vp.CData != nil {
		if h := uintptr(vp.PlatformHandleRaw()); h != 0 {
			return h
		}
	}
	owner, _, _ := procGetActiveWindow.Call()
	return owner
}

// ownerWindow is the window a system dialog belongs to (the active one).
func ownerWindow() uintptr {
	h, _, _ := procGetActiveWindow.Call()
	return h
}

// Windows' folder picker (IFileOpenDialog with FOS_PICKFOLDERS: the
// Explorer-style dialog with a "Folder:" box and Select Folder, as Eagle's
// CAM Processor asks with), opened in dir. COM through the vtables.

var (
	procCoCreateInstance            = ole32.NewProc("CoCreateInstance")
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
)

type comGUID struct {
	d1     uint32
	d2, d3 uint16
	d4     [8]byte
}

var (
	clsidFileOpenDialog = comGUID{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = comGUID{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidIShellItem       = comGUID{0x43826D1E, 0xE718, 0x42EE, [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

// comObj is a COM object: its first word points to its vtable.
type comObj struct{ vtbl *[32]uintptr }

// comCall calls method i of a COM object's vtable.
func comCall(obj *comObj, i int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(obj.vtbl[i], append([]uintptr{uintptr(unsafe.Pointer(obj))}, args...)...)
	return r
}

// IFileDialog's methods (after IUnknown's QueryInterface 0, AddRef 1,
// Release 2) and IShellItem's GetDisplayName.
const (
	comRelease         = 2
	fdShow             = 3
	fdSetOptions       = 9
	fdGetOptions       = 10
	fdSetFolder        = 12
	fdSetTitle         = 17
	fdGetResult        = 20
	siGetDisplayName   = 5
	fosPickFolders     = 0x20
	fosForceFileSystem = 0x40
	sigdnFileSysPath   = 0x80058000
)

// pickFolderDialog asks for a directory, starting in dir.
func pickFolderDialog(title, dir string) (string, bool) {
	procCoInitializeEx.Call(0, 2)
	var dlg *comObj
	if r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, 1,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)), uintptr(unsafe.Pointer(&dlg))); r != 0 || dlg == nil {
		return folderDialog(title) // the older dialog
	}
	defer comCall(dlg, comRelease)
	var opts uint32
	comCall(dlg, fdGetOptions, uintptr(unsafe.Pointer(&opts)))
	comCall(dlg, fdSetOptions, uintptr(opts|fosPickFolders|fosForceFileSystem))
	if title != "" {
		comCall(dlg, fdSetTitle, uintptr(unsafe.Pointer(ptr(title))))
	}
	if dir != "" {
		var item *comObj
		if r, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(ptr(dir))), 0,
			uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item))); r == 0 && item != nil {
			comCall(dlg, fdSetFolder, uintptr(unsafe.Pointer(item)))
			comCall(item, comRelease)
		}
	}
	r := comCall(dlg, fdShow, dialogOwner())
	releaseMouse()
	if r != 0 {
		return "", false // cancelled
	}
	var item *comObj
	if comCall(dlg, fdGetResult, uintptr(unsafe.Pointer(&item))) != 0 || item == nil {
		return "", false
	}
	defer comCall(item, comRelease)
	var s *uint16
	if comCall(item, siGetDisplayName, sigdnFileSysPath, uintptr(unsafe.Pointer(&s))) != 0 || s == nil {
		return "", false
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(s)))
	n := 0
	for p := unsafe.Pointer(s); *(*uint16)(p) != 0; p = unsafe.Add(p, 2) {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(s, n)), true
}
