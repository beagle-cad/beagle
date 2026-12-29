package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"beagle/internal/editor"
	"beagle/internal/ulp"
	"beagle/internal/ulp/model"
)

// User Language Programs run on a goroutine of their own (RUN in an
// editor window): their dialogs are drawn by the GUI while the program
// waits, and the editor takes no commands until it ends. Results come
// back to the GUI thread through app.post.

// ulpRun is the program running in a drawing window.
type ulpRun struct {
	in   *ulp.Interp
	name string
}

// installULPDialogs gives a run its dialogs (dlg*): set by the dialogs'
// implementation.
var installULPDialogs func(in *ulp.Interp, d *drawingTab)

// guiHost is a ULP's host in the GUI: the drawing (model.Host) and the
// editor's status bar, settings and system().
type guiHost struct {
	*model.Host
	d *drawingTab
}

// Status shows status() messages in the status bar.
func (h guiHost) Status(msg string) {
	h.d.a.post(func() { h.d.status = msg })
}

// CfgGet and CfgSet keep cfgget()/cfgset() values with the settings
// (Eagle keeps them in its eaglerc).
func (h guiHost) CfgGet(key string) (string, bool) {
	v := editor.SharedSettings.Pref("ULP."+key, "\x00")
	return v, v != "\x00"
}

func (h guiHost) CfgSet(key, value string) {
	h.d.a.post(func() { editor.SharedSettings.SetPref("ULP."+key, value) })
}

// System refuses system(): Beagle does not run programs for a ULP (Eagle
// asks the user first).
func (h guiHost) System(command string) int {
	h.Status("system() is not allowed: " + command)
	return -1
}

// RunULP starts a ULP (editor.ULPRunner).
func (d *drawingTab) RunULP(e *editor.Editor, path string, args []string) error {
	if d.ulp != nil {
		return fmt.Errorf("RUN: %s is still running", d.ulp.name)
	}
	host := guiHost{Host: e.ULPHost(), d: d}
	in, err := e.PrepareULP(path, host)
	if err != nil {
		return fmt.Errorf("RUN %s: %v", filepath.Base(path), err)
	}
	if installULPDialogs != nil {
		installULPDialogs(in, d)
	}
	run := &ulpRun{in: in, name: filepath.Base(path)}
	d.ulp = run
	d.status = "Running " + run.name + "..."
	argv := editor.ULPArgs(path, args)
	go func() {
		res, err := in.Run(argv)
		d.a.post(func() { d.ulpDone(run, res, err) })
	}()
	return nil
}

// ulpDone ends a run on the GUI thread: an error is shown, the command
// it exited with is executed.
func (d *drawingTab) ulpDone(run *ulpRun, res ulp.Result, err error) {
	if d.ulp == run {
		d.ulp = nil
	}
	d.ed.ApplyULPGroup()
	switch {
	case errors.Is(err, ulp.ErrStopped):
		d.status = run.name + " stopped"
		d.ed.DropScript()
		return
	case err != nil:
		d.errMsg = err.Error()
		d.status = err.Error()
		d.ed.DropScript()
		return
	}
	d.status = ""
	if res.Command != "" {
		d.exec(res.Command)
	}
	if res.Code != 0 {
		// Eagle: a script stops at a ULP that failed.
		d.ed.DropScript()
		if d.status == "" {
			d.status = run.name + " ended with " + strconv.Itoa(res.Code)
		}
		return
	}
	if d.ed.ScriptPaused() && d.ulp == nil {
		d.input(d.ed.ResumeScript)
	}
}

// stopULP stops the running program (the toolbar's Stop, closing the
// window).
func (d *drawingTab) stopULP() {
	if d.ulp != nil {
		d.ulp.in.Stop()
	}
}

// chooseULP is File > Run ULP...: a ULP from the ULP directories (a file
// dialog), run with RUN.
func (d *drawingTab) chooseULP() {
	if !nativeDialogs {
		d.focusCmdWith("RUN ")
		return
	}
	dir := ""
	if dirs := editor.SharedSettings.UlpPath; len(dirs) > 0 {
		dir = dirs[0]
	}
	if p, ok := openFileDialog("Run ULP", filterFor(".ulp", "User Language Programs"), dir); ok {
		d.startCommand("RUN '" + strings.ReplaceAll(p, "'", "''") + "';")
	}
}

// post runs f on the GUI thread at the next frame (from any goroutine).
func (a *app) post(f func()) {
	a.mainQueue <- f
}

// runPosted runs what other goroutines posted.
func (a *app) runPosted() {
	for {
		select {
		case f := <-a.mainQueue:
			f()
		default:
			return
		}
	}
}
