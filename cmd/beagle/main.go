// Command beagle is the Beagle GUI: an Eagle-compatible schematic, board
// and library editor.
//
// The window holds a control panel and one tab per open drawing or text
// file. Drawing tabs have a menu, an action toolbar, a parameter toolbar,
// a command toolbar, the drawing area, a command line and a status bar,
// like Eagle's editor windows.
//
//	beagle [-screenshot out.png] [-frames n] [file.brd|file.sch|file.lbr|file.scr ...]
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strings"

	"github.com/AllenDang/cimgui-go/backend"
	"github.com/AllenDang/cimgui-go/backend/glfwbackend"
	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/go-gl/gl/v3.3-core/gl"

	"beagle/internal/editor"
	"beagle/internal/project"
)

// options are the command line flags for automated runs and viewing.
type options struct {
	screenshot string
	frames     int
	layers     string
	sheet      int
	pour       bool
	padNames   bool
	bench      int
	script     string
	dialog     string
}

func main() {
	var o options
	flag.StringVar(&o.screenshot, "screenshot", "", "render, save the window to this PNG and exit")
	flag.IntVar(&o.frames, "frames", 5, "frames to render before taking the screenshot")
	// Eagle's Control Panel opens 1036 x 733.
	width := flag.Int("w", 1036, "window width")
	height := flag.Int("h", 733, "window height")
	flag.StringVar(&o.layers, "layers", "", "comma-separated layers to show (default: the drawing's visible layers)")
	flag.IntVar(&o.sheet, "sheet", 1, "schematic sheet to show (1-based)")
	flag.BoolVar(&o.pour, "pour", false, "pour polygons on load (like RATSNEST)")
	flag.BoolVar(&o.padNames, "padnames", false, "show pad names")
	flag.IntVar(&o.bench, "bench", 0, "pan and zoom for this many frames, print frames per second, exit")
	flag.StringVar(&o.script, "c", "", "commands to execute in the first drawing after loading")
	crashLog := flag.String("crashlog", "", "write a crash report to this file (for hidden runs)")
	cpuProfile := flag.String("cpuprofile", "", "write a CPU profile to this file (for finding slow spots; go tool pprof reads it)")
	events := flag.String("events", "", "scripted mouse input for checks: \"frame:at X Y; frame:down l; frame:shot f.png; ...\"")
	flag.StringVar(&o.dialog, "dialog", "", "open a dialog at start (ui, backup, assign, set, print, dirs, open, saveas), for screenshots")
	libPath := flag.String("libpath", "", "library directories, separated by ';'")
	apiAddr := flag.String("api", "", "serve the automation API (JSON lines over TCP) at host:port, e.g. 127.0.0.1:0")
	apiPort := flag.String("apiport", "", "write the API's port number to this file")
	keepNative := flag.Bool("nativedialogs", false, "with -api: keep the system's file dialogs (a test answers them with the API's file_dialog)")
	invisible := flag.Bool("invisible", false, "render without showing the window (scripted runs: imgui then takes injected mouse positions)")
	single := flag.Bool("single", false, "keep all windows inside the main window (reliable scripted mouse input)")
	projects := flag.String("projects", "", "projects directory shown in the control panel")
	flag.Parse()

	// Automated runs leave the user's settings alone.
	persist := o.screenshot == "" && o.bench == 0 && (*apiAddr == "" || os.Getenv("BEAGLE_SETTINGS") != "")
	if persist {
		s, err := editor.LoadSettings(editor.SettingsPath())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		editor.SharedSettings = s
	}
	a := newApp(o)
	if *libPath != "" {
		editor.SharedSettings.LibraryPath = strings.Split(*libPath, ";")
	}
	if *projects != "" {
		editor.SharedSettings.ProjectPath = strings.Split(*projects, ";")
	}
	if *crashLog != "" {
		if f, err := os.Create(*crashLog); err == nil {
			debug.SetCrashOutput(f, debug.CrashOptions{})
			redirectStderr(f)
		}
	}
	a.pendingOpen = flag.Args()
	if *events != "" {
		if p, ok := strings.CutPrefix(*events, "@"); ok {
			// "@file": the events are in a file (long sweeps).
			b, err := os.ReadFile(p)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			*events = string(b)
		}
		ev, err := parseEvents(*events)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		a.events = ev
		nativeDialogs = false
	}

	be, err := backend.CreateBackend(glfwbackend.NewGLFWBackend())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	a.be = be
	// The main window is the Control Panel; drawings open in windows of
	// their own.
	title := "Control Panel"
	if o.screenshot != "" || o.bench > 0 || *invisible {
		// Automated runs use an invisible window: it never appears on screen
		// but renders normally.
		be.SetWindowFlags(glfwbackend.GLFWWindowFlagsVisible, 0)
	}
	// The window opens where it was last closed, unless -w or -h are given.
	sized := false
	flag.Visit(func(f *flag.Flag) { sized = sized || f.Name == "w" || f.Name == "h" })
	a.sized = sized
	if g := editor.SharedSettings.Windows["cp"]; persist && !sized && g.W > 0 && g.H > 0 {
		*width, *height = g.W, g.H
	}
	be.CreateWindow(title, *width, *height)
	setupScale()
	setupFont()
	a.single = *single || len(a.events) > 0
	if len(a.events) > 0 || *single {
		// Scripted mouse input (-events) needs every window in the main
		// one: the backend reads the real cursor for desktop windows.
		io := imgui.CurrentIO()
		io.SetConfigFlags(io.ConfigFlags() &^ imgui.ConfigFlagsViewportsEnable)
	}
	if g := editor.SharedSettings.Windows["cp"]; persist && !sized && g.W > 0 {
		be.SetWindowPos(g.X, g.Y)
	}
	a.trackWindow = persist
	be.SetTargetFPS(60)
	if o.bench > 0 {
		be.SetTargetFPS(10000)
	}
	be.SetBgColor(imgui.Vec4{X: 0.94, Y: 0.94, Z: 0.94, W: 1})
	be.SetCloseCallback(func() {
		// Closing the window asks about unsaved drawings first.
		if a.anyDirty() && !a.forceQuit {
			be.SetShouldClose(false)
			a.confirmQuit = true
		}
	})
	if o.screenshot != "" || *apiAddr != "" {
		be.SetAfterRenderHook(a.afterRender)
	}
	if *apiAddr != "" {
		if err := a.startAPI(*apiAddr, *apiPort); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if !*keepNative {
			nativeDialogs = false // nobody could answer them
		}
		be.SetTargetFPS(240)
	}
	if *cpuProfile != "" {
		f, err := os.Create(*cpuProfile)
		if err == nil {
			err = pprof.StartCPUProfile(f)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "cpuprofile:", err)
		} else {
			defer f.Close()
			defer pprof.StopCPUProfile()
		}
	}
	be.Run(a.frame)
	editor.UnlockAll()
	if persist {
		a.saveProject()
		if err := editor.SharedSettings.Save(editor.SettingsPath()); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
}

// initGL runs on the first frame, when the backend's GL context is current.
func (a *app) initGL() {
	if a.opts.screenshot != "" || a.opts.bench > 0 {
		// Offscreen (hidden desktop) runs never reach a vertical blank, so
		// waiting for one can stall SwapBuffers.
		a.be.SetSwapInterval(0)
	}
	if err := gl.Init(); err != nil {
		a.fatal = "OpenGL: " + err.Error()
		return
	}
	a.glReady = true
	imgui.CurrentIO().SetIniFilename("")
	imgui.StyleColorsLight()
	qtStyle()
	scaleStyle()
	setupWindows()
	for _, p := range a.pendingOpen {
		// A project folder (or its project file) opens the project.
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			a.openProject(p)
			continue
		}
		if strings.EqualFold(filepath.Base(p), project.FileName) {
			a.openProject(filepath.Dir(p))
			continue
		}
		if err := a.OpenDrawing(p); err != nil {
			a.status = err.Error()
		}
	}
	a.pendingOpen = nil
	if d := a.firstDrawing(); d != nil {
		d.applyOptions(a.opts)
	}
	switch a.opts.dialog {
	case "open":
		a.askOpenFile()
	case "saveas":
		if d := a.firstDrawing(); d != nil {
			d.saveAs()
		}
	case "ui":
		a.uiDlg = newUIDialog(a.firstDrawing())
	case "backup":
		a.backupDlg = newBackupDialog()
	case "assign":
		a.assignDlg = newAssignDialog()
	case "set":
		a.setDlg = newSetDialog(a.firstDrawing())
	case "dirs":
		a.dirDlg = newDirDialog()
	case "print":
		if d := a.firstDrawing(); d != nil {
			a.printDlg = newPrintDialog(d)
		}
	}
}

// afterRender saves a screenshot of the window once enough frames have
// been drawn, then closes the application. Used for automated checks.
func (a *app) afterRender() {
	a.saveShots()
	if a.opts.screenshot == "" {
		return
	}
	if a.frameNo < a.opts.frames {
		return
	}
	a.saveWindow(a.opts.screenshot)
	a.forceQuit = true
	a.be.SetShouldClose(true)
}

func init() {
	// GLFW and OpenGL must be used from the thread that created the window;
	// pin the main goroutine to the main OS thread.
	runtime.LockOSThread()
}
