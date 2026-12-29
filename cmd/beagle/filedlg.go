package main

import (
	"path/filepath"
	"strconv"
	"strings"

	"beagle/internal/editor"
)

// fileFilter is one entry of a file dialog's type list.
type fileFilter struct{ name, patterns string }

var (
	drawingFilters = []fileFilter{
		{"Eagle drawings", "*.sch;*.brd;*.lbr"},
		{"Schematics", "*.sch"}, {"Boards", "*.brd"}, {"Libraries", "*.lbr"},
		{"Scripts", "*.scr"}, {"CAM jobs", "*.cam"}, {"Design rules", "*.dru"},
		{"All files", "*.*"},
	}
	scriptFilters = []fileFilter{{"Scripts", "*.scr"}, {"All files", "*.*"}}
	camFilters    = []fileFilter{{"CAM jobs", "*.cam"}, {"All files", "*.*"}}
)

// filterFor is the type list for files with an extension.
func filterFor(ext, name string) []fileFilter {
	return []fileFilter{{name, "*" + ext}, {"All files", "*.*"}}
}

// startDir is where file dialogs open: the drawing's folder, else the
// first project folder.
func startDir(path string) string {
	if path != "" {
		return filepath.Dir(path)
	}
	if p := editor.SharedSettings.ProjectPath; len(p) > 0 {
		return p[0]
	}
	return ""
}

// quoted makes a file name a command parameter.
func quoted(p string) string { return "'" + strings.ReplaceAll(p, "'", "''") + "'" }

// askOpenFile opens a file chosen in the system's Open dialog (or asks for
// its name where there is none).
func (a *app) askOpenFile() {
	d, ok := a.current.(*drawingTab)
	if !ok || d == nil {
		d = a.lastDrawing
	}
	dir := startDir("")
	if d != nil {
		dir = startDir(d.ed.Path)
	}
	if !nativeDialogs {
		a.askOpen = true
		return
	}
	if p, ok := openFileDialog("Open", drawingFilters, dir); ok {
		a.open(p)
	}
}

// askEdit is EDIT typed alone in a drawing: Eagle's "Open", the system's
// file dialog with the drawing's kind chosen ("Boards (*.brd)" in a
// board), then "EDIT 'file';".
func (d *drawingTab) askEdit() {
	if !nativeDialogs {
		return
	}
	filters := []fileFilter{{"Boards (*.brd)", "*.brd"}, {"Schematics (*.sch)", "*.sch"},
		{"Libraries (*.lbr)", "*.lbr"}, {"All files", "*.*"}}
	if d.ed.Kind == editor.Schematic {
		filters[0], filters[1] = filters[1], filters[0]
	}
	if p, ok := openFileDialog("Open", filters, startDir(d.ed.Path)); ok {
		d.exec("EDIT '" + p + "';")
	}
}

// saveAs asks where to write the drawing and writes it there.
func (d *drawingTab) saveAs() {
	if !nativeDialogs {
		d.focusCmdWith("WRITE ")
		return
	}
	ext := filepath.Ext(d.ed.Path)
	kind := map[editor.DrawingKind][2]string{
		editor.Schematic: {".sch", "Schematics"}, editor.Board: {".brd", "Boards"}, editor.Library: {".lbr", "Libraries"},
	}[d.ed.Kind]
	if ext == "" {
		ext = kind[0]
	}
	// A new drawing suggests "untitled.sch" (an empty name, "." from
	// filepath.Base, makes the dialog fail at once).
	name := filepath.Base(d.ed.Path)
	if d.ed.Path == "" {
		name = d.title()
	}
	if p, ok := saveFileDialog("Save as", filterFor(ext, kind[1]), startDir(d.ed.Path), name, ext); ok {
		d.exec("WRITE " + quoted(p) + ";")
	}
}

// runScriptFile runs a script chosen in the Open dialog.
func (d *drawingTab) runScriptFile() {
	if !nativeDialogs {
		d.focusCmdWith("SCRIPT ")
		return
	}
	dir := startDir(d.ed.Path)
	if s := editor.SharedSettings.ScriptPath; len(s) > 0 {
		dir = s[0]
	}
	if p, ok := openFileDialog("Execute script", scriptFilters, dir); ok {
		d.exec("SCRIPT " + quoted(p) + ";")
	}
}

// exportFile asks where to write an EXPORT file and writes it (images at
// dpi).
func (d *drawingTab) exportFile(kind, ext, what string, dpi float64) {
	base := strings.TrimSuffix(filepath.Base(d.ed.Path), filepath.Ext(d.ed.Path))
	if !nativeDialogs {
		extra := ""
		if kind == "IMAGE" {
			extra = " " + strconv.Itoa(int(dpi))
		}
		d.focusCmdWith("EXPORT " + kind + " " + base + ext + extra)
		return
	}
	filters := filterFor(ext, what)
	if kind == "IMAGE" {
		filters = []fileFilter{{"PNG images", "*.png"}, {"Bitmaps", "*.bmp"}, {"TIFF images", "*.tif"},
			{"Netpbm images", "*.pbm;*.pgm;*.ppm"}, {"X images", "*.xbm;*.xpm"}}
	}
	p, ok := saveFileDialog("Export "+strings.ToLower(what), filters, startDir(d.ed.Path), base+ext, ext)
	if !ok {
		return
	}
	if err := d.ed.ExportTo(kind, p, dpi); err != nil {
		d.errMsg = err.Error()
		return
	}
	d.status = "Exported " + p
}

// AskSavePath asks where to save a new drawing (editor.SavePathUI).
func (d *drawingTab) AskSavePath(e *editor.Editor) (string, bool) {
	if !nativeDialogs {
		return "", false
	}
	kind := map[editor.DrawingKind][2]string{
		editor.Schematic: {".sch", "Schematics"}, editor.Board: {".brd", "Boards"}, editor.Library: {".lbr", "Libraries"},
	}[e.Kind]
	return saveFileDialog("Save as", filterFor(kind[0], kind[1]), startDir(""), "untitled"+kind[0], kind[0])
}

// saveCopy7 is File > Save Copy for EAGLE 7.x...: Eagle's "Write", the
// system's save dialog with the drawing's kind, then "WRITE 7 'file';".
func (d *drawingTab) saveCopy7() {
	if !nativeDialogs {
		d.focusCmdWith("WRITE 7 ")
		return
	}
	kind := map[editor.DrawingKind][2]string{
		editor.Schematic: {".sch", "Schematics"}, editor.Board: {".brd", "Boards"}, editor.Library: {".lbr", "Libraries"},
	}[d.ed.Kind]
	name := filepath.Base(d.ed.Path)
	if d.ed.Path == "" {
		name = d.title()
	}
	if p, ok := saveFileDialog("Write", filterFor(kind[0], kind[1]), startDir(d.ed.Path), name, kind[0]); ok {
		d.exec("WRITE 7 " + quoted(p) + ";")
	}
}

// openLibrary is Library > Open library...: the system's "Open" with
// "Libraries (*.lbr)", in the first library directory, then "OPEN
// 'file';" opens it in a library window.
func (d *drawingTab) openLibrary() {
	if !nativeDialogs {
		d.focusCmdWith("OPEN ")
		return
	}
	dir := startDir(d.ed.Path)
	if lp := editor.SharedSettings.LibraryPath; len(lp) > 0 {
		dir = lp[0]
	}
	if p, ok := openFileDialog("Open", []fileFilter{{"Libraries (*.lbr)", "*.lbr"}, {"All files", "*.*"}}, dir); ok {
		d.exec("OPEN " + quoted(p) + ";")
	}
}

// importDrawing is File > Import > EAGLE drawing...: Eagle's "Paste from
// file", the system's open dialog with drawings of the window's kind, then
// PASTE of that file attached to the mouse.
func (d *drawingTab) importDrawing() {
	if !nativeDialogs {
		d.focusCmdWith("PASTE ")
		return
	}
	filters := []fileFilter{{"Boards (*.brd)", "*.brd"}, {"All files", "*.*"}}
	if d.ed.Kind == editor.Schematic {
		filters[0] = fileFilter{"Schematics (*.sch)", "*.sch"}
	}
	if p, ok := openFileDialog("Paste from file", filters, startDir(d.ed.Path)); ok {
		d.startCommand("PASTE " + quoted(p))
	}
}

// fileNew is File > New in an editor window: as Eagle's, the drawing
// there gives way to a new, empty one of its kind; a changed drawing asks
// first ("... not saved!  Save?": Yes saves, No drops the changes,
// Cancel keeps it).
func (d *drawingTab) fileNew() {
	a := d.a
	replace := func() {
		kind := d.ed.Kind
		a.removeTab(d)
		a.newDrawing(kind)
	}
	if !d.dirty() {
		replace()
		return
	}
	name := d.ed.Path
	if name == "" {
		name = d.title()
	}
	d.AskLater(editor.Question{Text: name + " not saved!\n\nSave?", Options: []string{"Yes", "No"}, Enter: 0, Cancel: true},
		func(n int) error {
			switch n {
			case 0:
				if d.ed.Path == "" {
					d.saveAs()
					if d.dirty() {
						return nil
					}
				} else if err := d.save(""); err != nil {
					return err
				}
			case 1:
			default:
				return nil
			}
			replace()
			return nil
		})
}

// AskStepPath asks where to write the board's STEP model
// (editor.StepPathUI: EXPORTSTEP without a name, File > Export > STEP).
func (d *drawingTab) AskStepPath(e *editor.Editor) (string, bool) {
	if !nativeDialogs {
		return "", false
	}
	base := strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path))
	if base == "" || base == "." {
		base = "untitled"
	}
	return saveFileDialog("Export STEP", []fileFilter{{"STEP files (*.step *.stp)", "*.step;*.stp"}}, startDir(e.Path), base+".step", ".step")
}
