// Package eaglerun launches the reference Eagle executable on a private,
// invisible Win32 desktop so its windows and dialogs never appear on the
// user's screen. While Eagle runs, the desktop is polled for dialog windows;
// any dialog text is captured and returned, and Eagle is terminated so a
// modal error box cannot hang the run.
package eaglerun

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	procCreateDesktopW     = user32.NewProc("CreateDesktopW")
	procEnumDesktopWindows = user32.NewProc("EnumDesktopWindows")
	procGetWindowTextW     = user32.NewProc("GetWindowTextW")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
	procGetClassNameW      = user32.NewProc("GetClassNameW")
	procPrintWindow        = user32.NewProc("PrintWindow")
	procGetWindowRect      = user32.NewProc("GetWindowRect")
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	gdi32                  = syscall.NewLazyDLL("gdi32.dll")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
)

const desktopName = "beagle-ref"

// Result describes one Eagle run.
type Result struct {
	ExitCode uint32
	TimedOut bool
	// Dialogs holds the title and text of each dialog Eagle showed. Any entry
	// means the run did not finish cleanly (the login prompt is ignored).
	Dialogs []string
	// Accepted are the dialogs answered by AcceptTitles.
	Accepted []string
	Elapsed  time.Duration
}

var deskOnce sync.Once
var deskHandle uintptr
var deskErr error

func desktop() (uintptr, error) {
	deskOnce.Do(func() {
		if Visible {
			deskHandle, deskErr = openVisibleDesktop()
			return
		}
		name, _ := syscall.UTF16PtrFromString(desktopName)
		const genericAll = 0x10000000
		h, _, err := procCreateDesktopW.Call(uintptr(unsafe.Pointer(name)), 0, 0, 0, genericAll, 0)
		if h == 0 {
			deskErr = fmt.Errorf("CreateDesktop: %v", err)
			return
		}
		deskHandle = h
	})
	return deskHandle, deskErr
}

// EagleDir returns the directory of the reference Eagle installation.
func EagleDir() string {
	if d := os.Getenv("BEAGLE_EAGLE_DIR"); d != "" {
		return d
	}
	// Walk up from the working directory to find eagle-9.6.1.
	wd, _ := os.Getwd()
	for d := wd; ; d = filepath.Dir(d) {
		c := filepath.Join(d, "eagle-9.6.1")
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c
		}
		if filepath.Dir(d) == d {
			return "eagle-9.6.1"
		}
	}
}

func quoteArg(s string) string {
	return syscall.EscapeArg(s)
}

// Run executes exe (eagle.exe or eaglecon.exe, relative to EagleDir) with
// args on the hidden desktop and waits up to timeout.
func Run(exe string, args []string, timeout time.Duration) (*Result, error) {
	dir := EagleDir()
	// Always use private settings; Eagle rewrites its settings file on exit.
	args = append([]string{"-U" + SettingsFile()}, args...)
	return RunPath(filepath.Join(dir, exe), dir, args, timeout)
}

// StopOnDialog ends a run when a message box (Error, Question, ...)
// appears, as Eagle's block a scripted run. Programs that show their own
// (Beagle on the hidden desktop) turn it off.
var StopOnDialog = true

// AcceptTitles are titles of dialogs answered with Enter (their default
// button) instead of ending the run: a size-limited license's "Element ... had
// to be shifted ... allowed board area" Warning after CHANGE PACKAGE in a
// scripted run. Each one accepted is kept in Result.Accepted.
var AcceptTitles []string

// Driver, when set, runs while the program runs (on its own goroutine,
// started once the program is up): it drives the program's windows on the
// hidden desktop (see UIA). When it returns, the program is stopped and
// its error is the run's.
var Driver func(desk uintptr, pid uint32) error

// Window is a visible top-level window on the hidden desktop.
type Window struct {
	Hwnd  uintptr
	Title string
}

// Windows lists the visible top-level windows of a process.
func Windows(desk uintptr, pid uint32) []Window {
	var out []Window
	for _, h := range visibleWindows(desk, pid) {
		out = append(out, Window{h, windowText(h)})
	}
	return out
}

// CloseWindow asks a window to close (its close button).
func CloseWindow(hwnd uintptr) { procPostMessageW.Call(hwnd, wmClose, 0, 0) }

var procMoveWindow = user32.NewProc("MoveWindow")

// MoveWindow places a top-level window and sets its size (frame included).
func MoveWindow(hwnd uintptr, x, y, w, h int) {
	procMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
}

// Snapshot saves a picture of a window to a PNG file.
func Snapshot(hwnd uintptr, path string) error {
	dir, name := SnapshotDir, ""
	SnapshotDir = filepath.Dir(path)
	defer func() { SnapshotDir = dir }()
	if name = snapshot(hwnd, "snap"); name == "" {
		return fmt.Errorf("no snapshot of window %x", hwnd)
	}
	os.Remove(path)
	return os.Rename(name, path)
}

// RunPath runs any executable on the hidden desktop with working directory
// dir, with the same dialog detection and timeout handling as Run.
func RunPath(path, dir string, args []string, timeout time.Duration) (*Result, error) {
	h, err := desktop()
	if err != nil {
		return nil, err
	}
	parts := []string{quoteArg(path)}
	for _, a := range args {
		parts = append(parts, quoteArg(a))
	}
	cmdline, _ := syscall.UTF16PtrFromString(strings.Join(parts, " "))
	deskName := desktopName
	if Visible {
		deskName = "Default"
	}
	deskPath, _ := syscall.UTF16PtrFromString(`WinSta0\` + deskName)
	wdir, _ := syscall.UTF16PtrFromString(dir)
	si := &syscall.StartupInfo{Desktop: deskPath}
	si.Cb = uint32(unsafe.Sizeof(*si))
	pi := &syscall.ProcessInformation{}
	const createNoWindow = 0x08000000
	if err := syscall.CreateProcess(nil, cmdline, nil, nil, false, createNoWindow, nil, wdir, si, pi); err != nil {
		return nil, fmt.Errorf("CreateProcess %s: %w", path, err)
	}
	defer syscall.CloseHandle(pi.Thread)
	defer syscall.CloseHandle(pi.Process)

	res := &Result{}
	start := time.Now()
	deadline := start.Add(timeout)
	seen := map[string]bool{}
	keys := parseKeys(Keys)
	var driven chan error
	if Driver != nil {
		driven = make(chan error, 1)
		go func() { driven <- Driver(h, pi.ProcessId) }()
	}
	var driverErr error
	for {
		ev, _ := syscall.WaitForSingleObject(pi.Process, 250)
		if ev == syscall.WAIT_OBJECT_0 {
			break
		}
		if driven != nil {
			select {
			case driverErr = <-driven:
				syscall.TerminateProcess(pi.Process, 1)
				syscall.WaitForSingleObject(pi.Process, 5000)
				res.Elapsed = time.Since(start)
				return res, driverErr
			default:
			}
		}
		runKeys(keys, start, h, pi.ProcessId)
		for _, w := range dialogs(h, pi.ProcessId) {
			if w.title == "Sign in" {
				// Eagle's account prompt: close it, as a person would.
				procPostMessageW.Call(w.hwnd, wmClose, 0, 0)
				continue
			}
			key := fmt.Sprintf("%x", w.hwnd)
			if seen[key] {
				continue
			}
			seen[key] = true
			d := w.title + " [" + w.class + "]"
			if p := snapshot(w.hwnd, "dialog"); p != "" {
				d += " snapshot=" + p
			}
			if slices.Contains(AcceptTitles, w.title) {
				time.Sleep(300 * time.Millisecond)
				runKeys([]*keyAction{{title: w.title, key: "RETURN"}}, start, h, pi.ProcessId)
				res.Accepted = append(res.Accepted, d)
				continue
			}
			res.Dialogs = append(res.Dialogs, d)
		}
		if len(res.Dialogs) > 0 && StopOnDialog && driven == nil {
			// A modal dialog: give Eagle a moment in case it closes itself, then kill.
			time.Sleep(500 * time.Millisecond)
			syscall.TerminateProcess(pi.Process, 1)
			syscall.WaitForSingleObject(pi.Process, 5000)
			break
		}
		if time.Now().After(deadline) {
			res.TimedOut = true
			res.Dialogs = append(res.Dialogs, allWindows(h, pi.ProcessId)...)
			syscall.TerminateProcess(pi.Process, 1)
			syscall.WaitForSingleObject(pi.Process, 5000)
			break
		}
	}
	var code uint32
	syscall.GetExitCodeProcess(pi.Process, &code)
	res.ExitCode = code
	res.Elapsed = time.Since(start)
	if res.TimedOut {
		return res, fmt.Errorf("eagle timed out; open windows: %s", strings.Join(res.Dialogs, " | "))
	}
	if len(res.Dialogs) > 0 {
		return res, fmt.Errorf("eagle showed dialog: %s", strings.Join(res.Dialogs, " | "))
	}
	return res, nil
}

const wmClose = 0x0010

var procPostMessageW = user32.NewProc("PostMessageW")

type win struct {
	hwnd         uintptr
	title, class string
}

func windowText(hwnd uintptr) string {
	buf := make([]uint16, 1024)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func className(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

// Windows callbacks are a limited resource (Go allows about 2000 per
// process), so one callback is created once and enumerates into a shared
// slice guarded by enumMu.
var (
	enumMu   sync.Mutex
	enumPID  uint32
	enumWins []uintptr
	enumCB   = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var wpid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
		if wpid != enumPID {
			return 1
		}
		if vis, _, _ := procIsWindowVisible.Call(hwnd); vis == 0 {
			return 1
		}
		enumWins = append(enumWins, hwnd)
		return 1
	})
)

// visibleWindows returns the visible top-level windows of pid on desk.
func visibleWindows(desk uintptr, pid uint32) []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumPID = pid
	enumWins = nil
	procEnumDesktopWindows.Call(desk, enumCB, 0)
	return append([]uintptr(nil), enumWins...)
}

// dialogs returns each visible dialog-like top-level window owned by pid
// on the hidden desktop. Qt draws its own widgets, so only the title is
// available as text; a snapshot shows the content. Qt message boxes are
// titled "Error", "Warning", "Question" and so on.
func dialogs(desk uintptr, pid uint32) []win {
	var out []win
	for _, hwnd := range visibleWindows(desk, pid) {
		switch title := windowText(hwnd); title {
		case "Error", "Warning", "Question", "Information", "EAGLE", "Sign in":
			out = append(out, win{hwnd, title, className(hwnd)})
		}
	}
	return out
}

// allWindows lists every visible top-level window of pid, for diagnosing hangs.
func allWindows(desk uintptr, pid uint32) []string {
	var out []string
	for _, hwnd := range visibleWindows(desk, pid) {
		d := fmt.Sprintf("window %q [%s]", windowText(hwnd), className(hwnd))
		if p := snapshot(hwnd, "window"); p != "" {
			d += " snapshot=" + p
		}
		out = append(out, d)
	}
	return out
}

// SnapshotDir, when non-empty, receives a PNG of every dialog window found.
var SnapshotDir = os.Getenv("BEAGLE_SNAPSHOT_DIR")

type rect struct{ L, T, R, B int32 }

// snapshot renders hwnd with PrintWindow into a PNG file and returns its path.
func snapshot(hwnd uintptr, name string) string {
	if SnapshotDir == "" {
		return ""
	}
	var r rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := int(r.R-r.L), int(r.B-r.T)
	if w <= 0 || h <= 0 || w > 4000 || h > 4000 {
		return ""
	}
	screen, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	defer procDeleteDC.Call(mem)
	type bmiHeader struct {
		Size                         uint32
		Width, Height                int32
		Planes, BitCount             uint16
		Compression, SizeImage       uint32
		XPels, YPels, ClrUsed, ClrIm uint32
	}
	bi := bmiHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return ""
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	defer procSelectObject.Call(mem, old)
	const pwRenderFullContent = 2
	procPrintWindow.Call(hwnd, mem, pwRenderFullContent)
	px := unsafe.Slice((*byte)(bits), w*h*4)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		img.Set(i%w, i/w, color.RGBA{px[i*4+2], px[i*4+1], px[i*4], 255})
	}
	os.MkdirAll(SnapshotDir, 0o755)
	p := filepath.Join(SnapshotDir, fmt.Sprintf("%s-%d.png", name, time.Now().UnixNano()))
	f, err := os.Create(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	png.Encode(f, img)
	return p
}

// SettingsFile returns the private Eagle settings file passed with -U, so
// that scripted runs never modify the user's own eaglerc. On first use it
// is seeded with the user's 9.6.1 settings (for the same display options)
// without their recent files and folders (CleanSettings), or left for
// Eagle to create.
//
// BEAGLE_EAGLE_SETTINGS_DIR names another directory for the file (seeded
// from the shared pristine copy), so that several harness runs can go on
// at once without sharing settings.
func SettingsFile() string {
	// The shared folder holds settings Eagle wrote on this machine, so it
	// is never in the repository's tracked folders: the validation folder
	// (BEAGLE_PRIVATE, see internal/testfix) or out/.
	shared := filepath.Join(filepath.Dir(EagleDir()), "out", "eagle-settings")
	if priv := os.Getenv("BEAGLE_PRIVATE"); priv != "" {
		shared = filepath.Join(priv, "owner", "testdata", "eagle-settings")
	}
	dir := shared
	if d := os.Getenv("BEAGLE_EAGLE_SETTINGS_DIR"); d != "" {
		dir = d
	}
	os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "eaglerc")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if dir != shared {
		if b, err := os.ReadFile(filepath.Join(shared, "eaglerc.pristine")); err == nil {
			os.WriteFile(p, b, 0o644)
			os.WriteFile(p+".pristine", b, 0o644)
			return p
		}
	}
	user := filepath.Join(os.Getenv("APPDATA"), "Eagle", "settings", "9.6.1", "eaglerc")
	if b, err := os.ReadFile(user); err == nil {
		os.WriteFile(p, CleanSettings(b), 0o644)
	}
	return p
}

// ResetSettings restores the private settings file from a pristine copy
// (made on first use), so options changed with SET in one run do not
// carry over to the next.
func ResetSettings() error {
	p := SettingsFile()
	pristine := p + ".pristine"
	if _, err := os.Stat(pristine); err != nil {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil // Eagle creates its defaults
		}
		return os.WriteFile(pristine, b, 0o644)
	}
	b, err := os.ReadFile(pristine)
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

// Keys, from BEAGLE_KEYS, are key presses sent to windows at set times,
// for driving Eagle's dialogs: "secs:title:KEY|..." posts KEY (RETURN,
// ESCAPE, TAB, SPACE or a letter) to the first window whose title holds
// title, secs seconds after the start. "secs:snap:" instead snapshots
// every window then (BEAGLE_SNAPSHOT_DIR).
var Keys = os.Getenv("BEAGLE_KEYS")

type keyAction struct {
	at    time.Duration
	title string
	key   string
	done  bool
}

func parseKeys(s string) []*keyAction {
	var out []*keyAction
	for _, part := range strings.Split(s, "|") {
		f := strings.SplitN(part, ":", 3)
		if len(f) != 3 {
			continue
		}
		secs, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			continue
		}
		out = append(out, &keyAction{at: time.Duration(secs * float64(time.Second)), title: f[1], key: f[2]})
	}
	return out
}

var vkCodes = map[string]uintptr{"RETURN": 0x0D, "ESCAPE": 0x1B, "TAB": 0x09, "SPACE": 0x20}

// runKeys performs the actions that are due.
func runKeys(acts []*keyAction, start time.Time, desk uintptr, pid uint32) {
	for _, a := range acts {
		if a.done || time.Since(start) < a.at {
			continue
		}
		a.done = true
		if a.title == "snap" {
			allWindows(desk, pid)
			continue
		}
		for _, hwnd := range visibleWindows(desk, pid) {
			if !strings.Contains(windowText(hwnd), a.title) {
				continue
			}
			vk, ok := vkCodes[strings.ToUpper(a.key)]
			if !ok && len(a.key) == 1 {
				vk = uintptr(strings.ToUpper(a.key)[0])
			}
			const wmKeyDown, wmKeyUp, wmChar = 0x0100, 0x0101, 0x0102
			// Qt reads the scan code from lParam and wants the window active.
			scan, _, _ := procMapVirtualKeyW.Call(vk, 0)
			lp := 1 | scan<<16
			procSetForegroundWindow.Call(hwnd)
			procPostMessageW.Call(hwnd, wmKeyDown, vk, lp)
			if len(a.key) == 1 || vk == 0x0D {
				ch := vk
				if len(a.key) == 1 {
					ch = uintptr(a.key[0])
				}
				procPostMessageW.Call(hwnd, wmChar, ch, lp)
			}
			procPostMessageW.Call(hwnd, wmKeyUp, vk, lp|0xC0000000)
			break
		}
	}
}

var (
	procMapVirtualKeyW      = user32.NewProc("MapVirtualKeyW")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
)
