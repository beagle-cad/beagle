package main

import (
	"path/filepath"
	"strconv"
	"strings"

	"beagle/internal/editor"
	"beagle/internal/project"
)

// Projects are the folders in the project directories. Opening one opens
// the drawings that were open when it was last closed, with their views;
// with "save project" on (Backup options), closing it or ending the
// program records them (beagle.project in the folder).

// openProject closes the open project and opens another.
func (a *app) openProject(dir string) {
	if a.project != "" {
		a.closeProject()
	}
	p, err := project.Load(dir)
	if err != nil {
		a.status = err.Error()
		return
	}
	a.project = dir
	editor.SharedSettings.AddRecentProject(dir)
	for _, w := range p.Windows {
		if err := a.OpenDrawing(w.File); err != nil {
			a.status = err.Error()
			continue
		}
		abs, _ := filepath.Abs(w.File)
		for _, t := range a.tabs {
			d, ok := t.(*drawingTab)
			if p, _ := filepath.Abs(t.path()); !ok || !strings.EqualFold(p, abs) {
				continue
			}
			w := w
			d.view = &w
			if w.Sheet > 0 && d.ed.Kind == editor.Schematic {
				d.exec("EDIT .s" + strconv.Itoa(w.Sheet) + ";")
			}
			if w.Active {
				a.selectNext = d
			}
		}
	}
}

// saveProject records the open project's drawings and views.
func (a *app) saveProject() {
	if a.project == "" || !editor.SharedSettings.SaveProject {
		return
	}
	p := &project.Project{}
	for _, t := range a.tabs {
		d, ok := t.(*drawingTab)
		if !ok || d.ed.Path == "" || !inDir(d.ed.Path, a.project) {
			continue
		}
		w := project.Window{File: d.ed.Path, Active: t == a.current}
		if d.ed.Kind == editor.Schematic {
			w.Sheet = d.ed.Sheet + 1
		}
		if c := d.canvas; c != nil {
			w.X, w.Y, w.Scale = c.Center.X, c.Center.Y, c.Scale
		}
		p.Windows = append(p.Windows, w)
	}
	if err := p.Save(a.project); err != nil {
		a.status = err.Error()
	}
}

// closeProject saves the project and closes its drawings (asking about
// unsaved ones).
func (a *app) closeProject() {
	a.saveProject()
	for _, t := range append([]tab(nil), a.tabs...) {
		if d, ok := t.(*drawingTab); ok && inDir(d.ed.Path, a.project) {
			a.requestClose(d)
		}
	}
	a.project = ""
}

// saveAll writes every drawing with unsaved changes.
func (a *app) saveAll() {
	for _, t := range a.tabs {
		if d, ok := t.(*drawingTab); ok && d.ed.Dirty() && d.ed.Path != "" {
			if err := d.ed.Save(""); err != nil {
				a.status = err.Error()
			}
		}
	}
	a.saveProject()
}

// inDir tells whether a file is inside a directory.
func inDir(file, dir string) bool {
	if file == "" || dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, file)
	return err == nil && filepath.IsLocal(rel)
}
