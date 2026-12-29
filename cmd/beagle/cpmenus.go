package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// The Control Panel tree's context menus, as Eagle 9.6.1's:
//
//	Libraries      Open library manager, Use all, Use none, Search in folder
//	a library dir  New Folder | Edit Description | Use all, Use none, Search in folder
//	another dir    New Folder | Edit Description, Search in folder
//	Projects       Use all, Use none, Search in folder
//	a projects dir New Folder, New Project | Edit Description | Use all, Use none, Search in folder
//	a project      Open Project, New (off) | Rename, Copy, Delete, Edit Description | Use all, ...
//	its folders    New Folder, New Project | Rename, Copy, Delete, Edit Description | Use all, ...
//	a library      Open, Show in Explorer, Rename, Delete, Copy | Use, Update, Update in Library
//	a file         Open, Show in Explorer, Rename, Delete, Copy | Print (a drawing's Print...)
//	a script       ... | Print | Execute in Schematic, in Board, in Library
//	a ULP          ... | Print | Run in Schematic, in Board, in Library
//	a CAM job      Open, Show in Explorer, Rename, Delete, Copy
//	a device set   Add to Schematic, Open in Library, Copy to Library
//	a package      Add to Board, Open in Library, Copy to Library, New package variant in Library
//
// The other sections have none. Left out: a library's Create managed
// library (Autodesk's online libraries).

// cpEditor is the open drawing of a kind the menus act on: the last one
// used if it is of that kind, else the first.
func (a *app) cpEditor(kind editor.DrawingKind) *drawingTab {
	if d := a.lastDrawing; d != nil && d.ed.Kind == kind {
		return d
	}
	for _, t := range a.tabs {
		if d, ok := t.(*drawingTab); ok && d.ed.Kind == kind {
			return d
		}
	}
	return nil
}

// cpMenu is a row's context menu.
func (a *app) cpMenu(it *cpItem) {
	s := editor.SharedSettings
	libFolder := it.section == "Libraries" || it.section == "Projects"
	useAndSearch := func(use bool) {
		if use {
			if menuItemV("Use all", "Alt+U", false, true) {
				a.cpUseAll(it, true)
			}
			if menuItemV("Use none", "Alt+n", false, true) {
				a.cpUseAll(it, false)
			}
		}
		if menuItemV("Search in folder", "Alt+S", false, true) {
			a.cpSearchIn(it)
		}
	}
	fileOps := func() {
		if menuItemV("Show in Explorer", "", false, true) {
			showInExplorer(it.path)
		}
		if menuItemV("Rename", "Alt+R", false, true) {
			a.cpStartRename(it)
		}
		if menuItemV("Delete", "Alt+D", false, true) {
			a.cpAskDelete(it)
		}
		if menuItemV("Copy", "Alt+C", false, true) {
			a.cpCopy(it)
		}
	}
	folderOps := func() {
		if menuItemV("Rename", "Alt+R", false, true) {
			a.cpStartRename(it)
		}
		if menuItemV("Copy", "Alt+C", false, true) {
			a.cpCopy(it)
		}
		if menuItemV("Delete", "Alt+D", false, true) {
			a.cpAskDelete(it)
		}
		if menuItemV("Edit Description", "Alt+E", false, true) {
			a.cpEditDescription(it)
		}
	}
	// A projects directory is a directory of the Projects section's list;
	// the folders inside projects are under one.
	topDir := it.kind == cpDir && it.depth == 1
	switch {
	case it.kind == cpSection && it.section == "Libraries":
		if menuItemV("Open library manager", "Alt+m", false, a.lastDrawing != nil) {
			a.lastDrawing.openLibManager()
			a.selectNext = a.lastDrawing
		}
		useAndSearch(true)
	case it.kind == cpSection && it.section == "Projects":
		useAndSearch(true)
	case it.kind == cpSection:
		imgui.CloseCurrentPopup()
	case it.kind == cpDir && it.section == "Projects" && topDir:
		a.cpNewMenu(it, true)
		imgui.Separator()
		if menuItemV("Edit Description", "Alt+E", false, true) {
			a.cpEditDescription(it)
		}
		imgui.Separator()
		useAndSearch(true)
	case it.kind == cpDir && it.section == "Projects":
		a.cpNewMenu(it, true)
		imgui.Separator()
		folderOps()
		imgui.Separator()
		useAndSearch(true)
	case it.kind == cpDir:
		a.cpNewMenu(it, false)
		imgui.Separator()
		if menuItemV("Edit Description", "Alt+E", false, true) {
			a.cpEditDescription(it)
		}
		if libFolder {
			imgui.Separator()
		}
		useAndSearch(libFolder)
	case it.kind == cpProject:
		open := strings.EqualFold(it.path, a.project)
		if open {
			if menuItemV("Close Project", "Alt+P", false, true) {
				a.closeProject()
			}
		} else if menuItemV("Open Project", "Alt+O", false, true) {
			a.openProject(it.path)
		}
		// New: files in the open project (off in the others).
		if beginMenuV("New", open) {
			a.cpProjectNew(it)
			imgui.EndMenu()
		}
		imgui.Separator()
		folderOps()
		imgui.Separator()
		useAndSearch(true)
	case it.kind == cpLibrary:
		if menuItemV("Open", "Alt+O", false, true) {
			a.open(it.path)
		}
		fileOps()
		imgui.Separator()
		inUse := s.IsUsed(it.path)
		if menuItemV("Use", "Alt+U", inUse, true) {
			s.SetUsed(it.path, !inUse)
			a.refreshControl()
		}
		// Update: the drawing's parts from this library (UPDATE 'file').
		d := a.lastDrawing
		drawing := d != nil && d.ed.Kind != editor.Library
		if menuItemV("Update", "Alt+p", false, drawing) {
			d.execFresh("UPDATE '" + filepath.ToSlash(it.path) + "';")
			a.selectNext = d
		}
		lib := a.cpEditor(editor.Library)
		if menuItemV("Update in Library", "Alt+L", false, lib != nil) {
			lib.execFresh("UPDATE '" + filepath.ToSlash(it.path) + "';")
			a.selectNext = lib
		}
	case it.kind == cpLibItem:
		a.cpLibItemMenu(it)
	case it.kind == cpFile:
		ext := strings.ToLower(filepath.Ext(it.path))
		if menuItemV("Open", "Alt+O", false, true) {
			a.cpOpen(it)
		}
		fileOps()
		if ext == ".cam" {
			break
		}
		imgui.Separator()
		print := "Print"
		if ext == ".sch" || ext == ".brd" {
			print = "Print..."
		}
		if menuItemV(print, "Alt+P", false, true) {
			a.cpPrint(it)
		}
		if ext == ".scr" || ext == ".ulp" {
			imgui.Separator()
			verb, cmd := "Execute in ", "SCRIPT '"
			if ext == ".ulp" {
				verb, cmd = "Run in ", "RUN '"
			}
			for _, k := range []struct {
				name, key string
				kind      editor.DrawingKind
			}{{"Schematic", "Alt+S", editor.Schematic}, {"Board", "Alt+B", editor.Board}, {"Library", "Alt+L", editor.Library}} {
				d := a.cpEditor(k.kind)
				if menuItemV(verb+k.name, k.key, false, d != nil) {
					if ext == ".ulp" {
						d.startCommand(cmd + filepath.ToSlash(it.path) + "';")
					} else {
						d.exec(cmd + filepath.ToSlash(it.path) + "';")
					}
					a.selectNext = d
				}
			}
		}
	default:
		imgui.CloseCurrentPopup()
	}
}

// cpProjectNew is an open project's New: drawings, a CAM job, text
// files, a folder, a project.
func (a *app) cpProjectNew(it *cpItem) {
	for _, k := range []struct {
		label, key string
		kind       editor.DrawingKind
		ext        string
	}{{"Schematic", "Alt+S", editor.Schematic, ".sch"}, {"Board", "Alt+B", editor.Board, ".brd"}, {"Library", "Alt+L", editor.Library, ".lbr"}} {
		if menuItemV(k.label, k.key, false, true) {
			a.cpNewDrawing(it, k.kind, k.ext)
		}
	}
	imgui.Separator()
	if menuItemV("CAM Job", "Alt+J", false, true) {
		t := newEmptyCamTab()
		t.file = a.cpFreeName(it.path, "untitled", ".cam")
		if err := t.save(); err != nil {
			a.status = err.Error()
		}
		a.addTab(t)
		a.refreshControl()
	}
	imgui.Separator()
	for _, k := range []struct{ label, key, ext string }{{"ULP", "Alt+U", ".ulp"}, {"Script", "Alt+c", ".scr"}, {"Text", "Alt+T", ".txt"}} {
		if menuItemV(k.label, k.key, false, true) {
			f := a.cpFreeName(it.path, "untitled", k.ext)
			if err := os.WriteFile(f, nil, 0o644); err != nil {
				a.status = err.Error()
			} else {
				a.open(f)
			}
			a.refreshControl()
		}
	}
	imgui.Separator()
	if menuItemV("Folder", "Alt+F", false, true) {
		a.cpNewFolder(it, "New_Folder", false)
	}
	if menuItemV("Project", "Alt+P", false, true) {
		a.cpNewFolder(it, "New_Project", true)
	}
}

// cpFreeName is a file name in dir not taken yet: base+ext, base1+ext...
func (a *app) cpFreeName(dir, base, ext string) string {
	p := filepath.Join(dir, base+ext)
	for i := 1; ; i++ {
		if _, err := os.Stat(p); err != nil {
			return p
		}
		p = filepath.Join(dir, base+strconv.Itoa(i)+ext)
	}
}

// cpNewMenu is a folder's New Folder (and in projects New Project).
func (a *app) cpNewMenu(it *cpItem, project bool) {
	if menuItemV("New Folder", "Alt+F", false, true) {
		a.cpNewFolder(it, "New_Folder", false)
	}
	if project && menuItemV("New Project", "Alt+P", false, true) {
		a.cpNewFolder(it, "New_Project", true)
	}
}

// cpLibItemMenu is a device set's, a package's or a symbol's menu: ADD it
// to the open schematic (a device set) or board (a package), EDIT it in
// its library, COPY it into the open library; a package's New package
// variant in Library (PACKAGE in the library's open device set).
func (a *app) cpLibItemMenu(it *cpItem) {
	kind := ""
	switch {
	case strings.Contains(it.id, "|dev|"):
		kind = "dev"
	case strings.Contains(it.id, "|pac|"):
		kind = "pac"
	default:
		kind = "sym"
	}
	ref := "'" + it.name + "@" + filepath.ToSlash(it.path) + "'"
	switch kind {
	case "dev":
		sch := a.cpEditor(editor.Schematic)
		if menuItemV("Add to Schematic", "Alt+A", false, sch != nil) {
			sch.startCommand("ADD " + ref)
			a.selectNext = sch
		}
	case "pac":
		brd := a.cpEditor(editor.Board)
		if menuItemV("Add to Board", "Alt+A", false, brd != nil) {
			brd.startCommand("ADD " + ref)
			a.selectNext = brd
		}
	}
	if menuItemV("Open in Library", "Alt+O", false, true) {
		a.open(it.path)
		for _, t := range a.tabs {
			if d, ok := t.(*drawingTab); ok && d.ed.Kind == editor.Library && strings.EqualFold(d.ed.Path, it.path) {
				d.exec("EDIT '" + it.name + "." + kind + "';")
				a.selectNext = d
			}
		}
	}
	lib := a.cpEditor(editor.Library)
	other := lib != nil && !strings.EqualFold(lib.ed.Path, it.path)
	if menuItemV("Copy to Library", "Alt+C", false, other) {
		lib.exec("COPY '" + it.name + "." + kind + "@" + filepath.ToSlash(it.path) + "';")
		a.selectNext = lib
	}
	if kind == "pac" {
		dev := lib != nil && lib.ed.EditingDeviceset()
		if menuItemV("New package variant in Library", "Alt+N", false, dev) {
			lib.startCommand("PACKAGE " + ref)
			a.selectNext = lib
		}
	}
}
