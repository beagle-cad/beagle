package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// textTab is the text editor for scripts and other text files.
type textTab struct {
	file     string
	text     string
	saved    string
	askName  bool
	nameEdit string
	msg      string
	// The lock state (syncFileLock).
	lockKey, lockPath string
}

func newTextTab(path string) *textTab { return &textTab{file: path} }

func openTextTab(path string) (*textTab, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &textTab{file: path, text: string(b), saved: string(b)}, nil
}

func (t *textTab) title() string {
	if t.file == "" {
		return "untitled.scr"
	}
	return filepath.Base(t.file)
}
func (t *textTab) dirty() bool  { return t.text != t.saved }
func (t *textTab) path() string { return t.file }

func (t *textTab) save() error {
	if t.file == "" {
		t.askName = true
		return nil
	}
	if l, ok := editor.ForeignLock(t.file); ok {
		// As WRITE to a locked drawing: Eagle's warning, then Save as.
		t.msg = l.Text(t.file)
		t.askName, t.nameEdit = true, t.file
		return nil
	}
	if err := os.WriteFile(t.file, []byte(t.text), 0o644); err != nil {
		return err
	}
	t.saved = t.text
	t.msg = "Saved " + t.file
	return nil
}

func (t *textTab) fileMenu(a *app) {
	if menuItemV("Save", "Ctrl+S", false, true) {
		if err := t.save(); err != nil {
			t.msg = err.Error()
		}
	}
	if menuItem("Save as...") {
		t.askName = true
		t.nameEdit = t.file
	}
	if menuItemV("Execute in drawing", "", false, a.lastDrawing != nil) {
		t.execute(a)
	}
	if menuItem("Close") {
		a.requestClose(t)
	}
}

// execute runs the text as a script in the drawing used last.
func (t *textTab) execute(a *app) {
	d := a.lastDrawing
	if d == nil {
		t.msg = "No drawing is open."
		return
	}
	if err := d.ed.Exec(t.text); err != nil {
		t.msg = err.Error()
		return
	}
	t.msg = "Executed in " + d.title()
	a.selectNext = d
}

func (t *textTab) draw(a *app) {
	if t.file != "" {
		syncFileLock(&t.lockKey, &t.lockPath, t.file)
	}
	if imgui.BeginMenuBar() {
		if beginMenu("File") {
			a.newMenu()
			if menuItem("Open...") {
				a.askOpenFile()
			}
			imgui.Separator()
			t.fileMenu(a)
			imgui.EndMenu()
		}
		imgui.EndMenuBar()
	}
	if dialogButton0("Save") {
		if err := t.save(); err != nil {
			t.msg = err.Error()
		}
	}
	imgui.SameLine()
	if a.lastDrawing != nil {
		if dialogButton0("Execute in " + a.lastDrawing.title()) {
			t.execute(a)
		}
		imgui.SameLine()
	}
	imgui.TextDisabled(t.msg)
	if io := imgui.CurrentIO(); io.KeyCtrl() && imgui.IsKeyPressedBoolV(imgui.KeyS, false) {
		if err := t.save(); err != nil {
			t.msg = err.Error()
		}
	}
	imgui.InputTextMultiline("##text", &t.text, imgui.Vec2{X: -1, Y: -1}, imgui.InputTextFlagsAllowTabInput, nil)
	if t.askName && nativeDialogs {
		t.askName = false
		ext := filepath.Ext(t.nameEdit)
		if ext == "" {
			ext = ".scr"
		}
		name := "" // filepath.Base("") is ".", which the system refuses
		if t.nameEdit != "" {
			name = filepath.Base(t.nameEdit)
		}
		if p, ok := saveFileDialog("Save as", filterFor(ext, "Files"), startDir(t.nameEdit), name, ext); ok {
			t.file = p
			if err := t.save(); err != nil {
				t.msg = err.Error()
			}
		}
	}
	if t.askName {
		imgui.OpenPopupStr("Save as")
		t.askName = false
	}
	if beginModal("Save as", nil, imgui.WindowFlagsAlwaysAutoResize) {
		imgui.SetNextItemWidth(px(400))
		imgui.InputTextWithHint("##name", "file name", &t.nameEdit, 0, nil)
		if dialogButton0("Save") && t.nameEdit != "" {
			t.file = t.nameEdit
			if err := t.save(); err != nil {
				t.msg = err.Error()
			}
			imgui.CloseCurrentPopup()
		}
		imgui.SameLine()
		if dialogButton0("Cancel") || escPressed() {
			imgui.CloseCurrentPopup()
		}
		imgui.EndPopup()
	}
}

// externalEdit opens a file with User interface > External text editor
// instead of the built-in text editor, as Eagle's help describes: %F is
// the file, %L the line and %C the column (both 1); "-" opens no editor at
// all. The editor runs on its own; Beagle does not wait for it.
func externalEdit(command, path string) error {
	if command == "-" {
		return nil
	}
	args := splitCommand(command)
	if len(args) == 0 {
		return nil
	}
	named := false
	for i, a := range args {
		if strings.Contains(a, "%F") {
			named = true
		}
		args[i] = strings.NewReplacer("%F", path, "%L", "1", "%C", "1").Replace(a)
	}
	if !named {
		args = append(args, path)
	}
	cmd := exec.Command(args[0], args[1:]...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("External text editor: %v", err)
	}
	go cmd.Wait()
	return nil
}

// splitCommand splits a command line at spaces, keeping double-quoted
// parts ("C:/Program Files/editor.exe" %F) together.
func splitCommand(s string) []string {
	var out []string
	var cur strings.Builder
	quoted, have := false, false
	for _, r := range s {
		switch {
		case r == '"':
			quoted, have = !quoted, true
		case r == ' ' && !quoted:
			if have {
				out = append(out, cur.String())
				cur.Reset()
				have = false
			}
		default:
			cur.WriteRune(r)
			have = true
		}
	}
	if have {
		out = append(out, cur.String())
	}
	return out
}
