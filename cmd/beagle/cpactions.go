package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// What the Control Panel's context menus do, as Eagle 9.6.1's:
//   - New Folder / New Project make "New_Folder" / "New_Project" in the
//     folder and edit its name in the tree; a new project is opened, and
//     until it has files it shows a row "Empty Project".
//   - Rename edits the name (a file's with its extension) in the tree:
//     Enter or leaving the field renames, Esc keeps the name.
//   - Delete asks "Delete '<path>'?" (a "Warning": Yes, the default, No).
//   - Copy asks where: a folder's into a folder chosen in the system's
//     "Copy directory", a file's under a name in the system's "Copy" (the
//     name without its extension); an existing one is never replaced.
//   - Edit Description is a folder's DESCRIPTION file in the "Description
//     of <path>" dialog.
//   - Print: a drawing's opens it and its Print dialog; another file's the
//     text Print dialog.

// cpRename is a name being edited in the tree.
type cpRename struct {
	id, path string
	text     string
	frames   int // frames shown (the field takes the keyboard on the first)
}

// cpConfirm is a question of the Control Panel ("Warning": Yes, No).
type cpConfirm struct {
	text   string
	yes    func()
	opened bool
}

// cpStartRename edits a row's name in the tree.
func (a *app) cpStartRename(it *cpItem) {
	a.cpRen = &cpRename{id: it.id, path: it.path, text: filepath.Base(it.path)}
}

// cpName draws a row's name, or the field renaming it.
func (a *app) cpName(it *cpItem) {
	r := a.cpRen
	if r == nil || r.id != it.id {
		imgui.TextUnformatted(it.name)
		return
	}
	if r.frames == 0 {
		imgui.SetKeyboardFocusHere()
	}
	r.frames++
	imgui.SetNextItemWidth(px(150))
	enter := imgui.InputTextWithHint("##cprename", "", &r.text, imgui.InputTextFlagsEnterReturnsTrue|imgui.InputTextFlagsAutoSelectAll, nil)
	noteField("field:Rename", r.text)
	switch {
	case escPressed():
		a.cpRen = nil
	case enter || (r.frames > 2 && imgui.IsItemDeactivated()) || (r.frames > 2 && !imgui.IsItemActive()):
		a.cpRen = nil
		a.cpDoRename(it, r.text)
	}
}

// cpDoRename renames a row's file or folder.
func (a *app) cpDoRename(it *cpItem, name string) {
	name = strings.TrimSpace(name)
	if name == "" || name == filepath.Base(it.path) || strings.ContainsAny(name, `\/`) {
		return
	}
	to := filepath.Join(filepath.Dir(it.path), name)
	if _, err := os.Stat(to); err == nil {
		a.status = to + " already exists"
		return
	}
	if err := os.Rename(it.path, to); err != nil {
		a.status = err.Error()
		return
	}
	if strings.EqualFold(it.path, a.project) {
		a.project = to
	}
	a.refreshControl()
	a.cpSelID(it.section + "|" + to)
}

// cpSelID selects a row by its ID before it is drawn again.
func (a *app) cpSelID(id string) {
	a.cpSel, a.cpSelItem = id, nil
	a.cpScrollTo = id
}

// cpNewFolder makes a folder (base, or base1, base2... when taken) in the
// row's folder and edits its name; a project is opened.
func (a *app) cpNewFolder(it *cpItem, base string, project bool) {
	name := base
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(it.path, name)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		name = base + strconv.Itoa(i)
	}
	p := filepath.Join(it.path, name)
	if err := os.Mkdir(p, 0o755); err != nil {
		a.status = err.Error()
		return
	}
	if project {
		a.openProject(p)
	}
	if a.cpReveal == nil {
		a.cpReveal = map[string]bool{}
	}
	a.cpReveal[it.id] = true
	a.refreshControl()
	id := it.section + "|" + p
	a.cpSelID(id)
	a.cpRen = &cpRename{id: id, path: p, text: name}
}

// cpAskDelete asks Eagle's question, then deletes the file or folder.
func (a *app) cpAskDelete(it *cpItem) {
	p := it.path
	a.cpAsk = &cpConfirm{text: "Delete '" + p + "'?", yes: func() {
		if strings.EqualFold(p, a.project) {
			a.closeProject()
		}
		var err error
		if st, e := os.Stat(p); e == nil && st.IsDir() {
			err = os.RemoveAll(p)
		} else {
			err = os.Remove(p)
		}
		if err != nil {
			a.status = err.Error()
		}
		a.cpSel, a.cpSelItem, a.selected = "", nil, ""
		a.refreshControl()
	}}
}

// cpDrawAsk shows the Control Panel's question.
func (a *app) cpDrawAsk() {
	q := a.cpAsk
	if q == nil {
		return
	}
	if !q.opened {
		imgui.OpenPopupStr("Warning##cp")
		q.opened = true
	}
	if !beginModal("Warning##cp", nil, imgui.WindowFlagsAlwaysAutoResize) {
		a.cpAsk = nil
		return
	}
	imgui.TextUnformatted(q.text)
	imgui.Spacing()
	done, yes := false, false
	if defaultButton("Yes", imgui.Vec2{X: px(80), Y: 0}) || enterPressed() {
		done, yes = true, true
	}
	imgui.SameLine()
	if dialogButton("No", imgui.Vec2{X: px(78), Y: 0}) || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		a.cpAsk = nil
		if yes {
			q.yes()
		}
	}
	imgui.EndPopup()
}

// cpCopy copies a file or folder where the user says.
func (a *app) cpCopy(it *cpItem) {
	st, err := os.Stat(it.path)
	if err != nil {
		a.status = err.Error()
		return
	}
	var to string
	if st.IsDir() {
		dir, ok := folderDialog("Copy directory")
		if !ok {
			return
		}
		to = filepath.Join(dir, filepath.Base(it.path))
	} else {
		ext := filepath.Ext(it.path)
		name := strings.TrimSuffix(filepath.Base(it.path), ext)
		f, ok := saveFileDialog("Copy", filterFor(ext, strings.ToUpper(strings.TrimPrefix(ext, "."))+" files"), filepath.Dir(it.path), name, ext)
		if !ok {
			return
		}
		to = f
	}
	if _, err := os.Stat(to); err == nil {
		a.status = to + " already exists: not copied"
		return
	}
	if st.IsDir() {
		err = copyTree(it.path, to)
	} else {
		err = cpCopyFile(it.path, to)
	}
	if err != nil {
		a.status = err.Error()
	}
	a.refreshControl()
}

// cpCopyFile copies a file's bytes and mode.
func cpCopyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, st.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// copyTree copies a folder with everything in it.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		return cpCopyFile(p, dst)
	})
}

// cpEditDescription edits a folder's DESCRIPTION file.
func (a *app) cpEditDescription(it *cpItem) {
	f := filepath.Join(it.path, "DESCRIPTION")
	b, _ := os.ReadFile(f)
	a.cpDescDlg = &descDialog{title: "Description of " + filepath.ToSlash(it.path), text: string(b), focus: true,
		save: func(text string) {
			var err error
			if strings.TrimSpace(text) == "" {
				if err = os.Remove(f); errors.Is(err, fs.ErrNotExist) {
					err = nil
				}
			} else {
				err = os.WriteFile(f, []byte(text), 0o644)
			}
			if err != nil {
				a.status = err.Error()
			}
			a.refreshControl()
		}}
}

// cpPrint prints a file: a drawing in the Print dialog over the Control
// Panel (an open drawing's own, else the file read without opening a
// window for it, as Eagle's), another in the text Print dialog.
func (a *app) cpPrint(it *cpItem) {
	switch strings.ToLower(filepath.Ext(it.path)) {
	case ".sch", ".brd":
		abs, _ := filepath.Abs(it.path)
		for _, t := range a.tabs {
			if d, ok := t.(*drawingTab); ok {
				if q, _ := filepath.Abs(d.ed.Path); strings.EqualFold(q, abs) {
					a.printDlg = newPrintDialog(d)
					return
				}
			}
		}
		e, err := editor.Open(it.path)
		if err != nil {
			a.status = err.Error()
			return
		}
		// A drawing without a window: the dialog needs only its editor.
		d := &drawingTab{a: a, ed: e, histPos: -1, paletteChoice: map[string]string{}}
		e.UI = d
		a.printDlg = newPrintDialog(d)
	default:
		p, err := newTextPrintDialog(it.path)
		if err != nil {
			a.status = err.Error()
			return
		}
		a.printDlg = p
	}
}

// cpEmptyProject is the row an open project without files shows.
func cpEmptyProject(dir string) *cpItem {
	return &cpItem{id: "Projects|" + dir + "|empty", name: "Empty Project", kind: cpNote, section: "Projects",
		text: "Empty Project\nUse the context menu to create new schematic or board files within this project."}
}

// cpNewDrawing makes a new drawing in an open project's folder (the
// project's New submenu): an untitled one of the kind, saved there.
func (a *app) cpNewDrawing(it *cpItem, kind editor.DrawingKind, ext string) {
	p := a.cpFreeName(it.path, "untitled", ext)
	a.newDrawing(kind)
	if d, ok := a.tabs[len(a.tabs)-1].(*drawingTab); ok && d.ed.Kind == kind {
		if err := d.ed.Save(p); err != nil {
			a.status = err.Error()
		}
	}
	a.refreshControl()
}
