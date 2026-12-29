package main

import (
	"path/filepath"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// libManager is Eagle's "Library Manager" (Library > Open library manager,
// ADD's Open Library Manager): the libraries in the drawing (In Design),
// in use (In Use) and the others in the library path (Available), each
// with the version and managed folder Eagle's settings record, the
// description, Browse... and a search field, the chosen library's
// description and its buttons. Eagle's online parts are left out (Beagle
// has no cloud features): Delete/Install Bundled Libraries, "Only
// show local libraries", the newer versions offered online (Update in In
// Use and Available) and the "Working offline" status.
type libManager struct {
	opened bool
	tab    int // 0 In Design, 1 In Use, 2 Available
	search string
	sel    string // the chosen library: a file, or a name not found (In Design)
	extra  []string
}

const libMgrTitle = "Library Manager"

var libMgrTabs = []string{"In Design", "In Use", "Available"}

func (d *drawingTab) openLibManager() {
	tab := 1
	if d.ed.Kind != editor.Library {
		tab = 0
	}
	d.libMgr = &libManager{tab: tab}
}

// drawingLibraries are the libraries a board or schematic holds.
func drawingLibraries(dr *eagle.Drawing) []*eagle.Library {
	var ls *eagle.Libraries
	switch {
	case dr.Board != nil:
		ls = dr.Board.Libraries
	case dr.Schematic != nil:
		ls = dr.Schematic.Libraries
	}
	if ls == nil {
		return nil
	}
	return ls.Libraries
}

// libFileNamed finds a library file by name in the library path ("" if
// there is none).
func libFileNamed(files []string, name string) string {
	for _, f := range files {
		if strings.EqualFold(strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)), name) {
			return f
		}
	}
	return ""
}

// rows are the tab's libraries: (key, name, file); file "" for a library
// of the drawing that is not in the library path.
func (lm *libManager) rows(d *drawingTab) [][3]string {
	all := append(editor.SharedSettings.LibraryFiles(), lm.extra...)
	var out [][3]string
	switch lm.tab {
	case 0:
		seen := map[string]bool{}
		for _, lib := range drawingLibraries(d.ed.File.Drawing) {
			name := lib.Name.V
			if seen[strings.ToLower(name)] {
				continue
			}
			seen[strings.ToLower(name)] = true
			f := libFileNamed(all, name)
			key := f
			if key == "" {
				key = "name:" + name
			}
			out = append(out, [3]string{key, name, f})
		}
	case 1:
		for _, f := range editor.SharedSettings.UsedLibraryFiles() {
			out = append(out, [3]string{f, strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)), f})
		}
	case 2:
		for _, f := range all {
			if !editor.SharedSettings.IsUsed(f) {
				out = append(out, [3]string{f, strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)), f})
			}
		}
	}
	return out
}

func (d *drawingTab) drawLibManager() {
	lm := d.libMgr
	if lm == nil {
		return
	}
	if !lm.opened {
		imgui.OpenPopupStr(libMgrTitle)
		lm.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(784, 759), imgui.CondAppearing)
	open := true
	if !beginModal(libMgrTitle, &open, 0) {
		d.libMgr = nil
		return
	}
	done := false
	if imgui.BeginTabBar("##lmtabs") {
		for i, t := range libMgrTabs {
			open := imgui.BeginTabItem(t)
			if open {
				tabUnderline()
			}
			noteButton("tab:"+t, imgui.ItemRectMin(), imgui.ItemRectMax())
			if !open {
				continue
			}
			if lm.tab != i {
				lm.tab, lm.sel = i, ""
			}
			lm.drawList(d)
			imgui.EndTabItem()
		}
		imgui.EndTabBar()
	}
	// The chosen library's description, and its buttons at the right.
	bw := px(64)
	descW := imgui.ContentRegionAvail().X - bw - 2*imgui.CurrentStyle().ItemSpacing().X
	descH := imgui.ContentRegionAvail().Y
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.BeginChildStrV("##lmdesc", imgui.Vec2{X: descW, Y: descH}, imgui.ChildFlagsBorders, 0)
	if lm.sel != "" && !strings.HasPrefix(lm.sel, "name:") {
		if infos := indexLibraries([]string{lm.sel}); len(infos) == 1 && infos[0] != nil {
			h, b := descriptionText(infos[0].Description)
			imgui.TextWrapped(strings.ReplaceAll(h, "%", "%%"))
			imgui.TextWrapped(strings.ReplaceAll(b, "%", "%%"))
		}
	}
	imgui.EndChild()
	imgui.PopStyleColor()
	imgui.SameLine()
	imgui.BeginGroup()
	file := lm.sel
	if strings.HasPrefix(file, "name:") {
		file = ""
	}
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	button := func(label string, on bool, tip string) bool {
		imgui.BeginDisabledV(!on)
		r := dialogButton(label, imgui.Vec2{X: bw, Y: 0})
		imgui.EndDisabled()
		if tip != "" && imgui.IsItemHoveredV(imgui.HoveredFlagsAllowWhenDisabled) {
			imgui.SetTooltip(tip)
		}
		return r
	}
	online := "Eagle offers newer versions of its managed libraries online (left out: no cloud features)"
	switch lm.tab {
	case 0:
		if button("Use", file != "" && !editor.SharedSettings.IsUsed(file), "") {
			d.exec("USE " + q(file) + ";")
		}
		if button("Update", file != "", "") {
			d.exec("UPDATE " + q(file) + ";")
		}
	case 1:
		if button("Remove", file != "", "") {
			d.exec("USE -" + q(strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))) + ";")
			lm.sel = ""
		}
		button("Update", false, online)
	case 2:
		if button("Use", file != "", "") {
			d.exec("USE " + q(file) + ";")
			lm.sel = ""
		}
		button("Update", false, online)
		button("Delete", false, "deletes a managed library Eagle installed")
	}
	if button("Edit", file != "", "") {
		d.exec("EDIT " + q(file) + ";")
		done = true
	}
	imgui.EndGroup()
	if !open || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		d.libMgr = nil
	}
	imgui.EndPopup()
}

// drawList draws a tab's table, Browse... and the search field.
func (lm *libManager) drawList(d *drawingTab) {
	rows := lm.rows(d)
	var files []string
	for _, r := range rows {
		if r[2] != "" {
			files = append(files, r[2])
		}
	}
	infos := map[string]*editor.LibInfo{}
	for i, inf := range indexLibraries(files) {
		infos[files[i]] = inf
	}
	listH := imgui.ContentRegionAvail().Y*0.62 - 2*imgui.FrameHeightWithSpacing()
	flags := imgui.TableFlagsBorders | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY | imgui.TableFlagsResizable
	if imgui.BeginTableV("##lmlibs", 5, flags, imgui.Vec2{X: -1, Y: listH}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("", imgui.TableColumnFlagsWidthFixed, px(24), 0)
		imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthFixed, px(100), 1)
		imgui.TableSetupColumnV("Version", imgui.TableColumnFlagsWidthFixed, px(90), 2)
		imgui.TableSetupColumnV("Managed Folder", imgui.TableColumnFlagsWidthFixed, px(105), 3)
		imgui.TableSetupColumnV("Description", imgui.TableColumnFlagsWidthStretch, 1, 4)
		imgui.TableHeadersRow()
		s := strings.ToLower(strings.TrimSpace(lm.search))
		for _, r := range rows {
			if s != "" && !strings.Contains(strings.ToLower(r[1]), s) {
				continue
			}
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if r[2] == "" {
				imgui.TextColored(imgui.Vec4{X: 0.9, Y: 0.6, Z: 0, W: 1}, "!") // not in the library path
				if imgui.IsItemHovered() {
					imgui.SetTooltip("Not found in the library path")
				}
			}
			imgui.TableNextColumn()
			if selectableV(r[1]+"##"+r[0], lm.sel == r[0], 0, imgui.Vec2{}) {
				lm.sel = r[0]
			}
			ml := managedLibrary(r[2])
			imgui.TableNextColumn()
			imgui.TextUnformatted(ml.version)
			imgui.TableNextColumn()
			imgui.TextUnformatted(ml.author)
			imgui.TableNextColumn()
			if inf := infos[r[2]]; inf != nil {
				h, b := descriptionText(inf.Description)
				if h == "" {
					h = b
				}
				imgui.TextUnformatted(strings.ReplaceAll(firstTextLine(h), "%", "%%"))
			}
		}
		imgui.EndTable()
	}
	imgui.BeginDisabledV(lm.tab == 0)
	if dialogButton0("Browse...") {
		if f, ok := openFileDialog("Library Manager", filterFor(".lbr", "Libraries"), startDir(d.ed.Path)); ok {
			d.exec("USE '" + strings.ReplaceAll(f, "'", "''") + "';")
			lm.extra = append(lm.extra, f)
			lm.tab, lm.sel = 1, f
		}
	}
	imgui.EndDisabled()
	imgui.SameLine()
	imgui.SetNextItemWidth(-1)
	imgui.InputTextWithHint("##lmsearch", "Search for Library Name", &lm.search, 0, nil)
	noteField("field:Search for Library Name", lm.search)
}
