package main

import (
	"path/filepath"
	"strings"

	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// updateDialog is Eagle's "Update" dialog (Library > Update...): the
// libraries with their version, author and description, Browse... for a
// library file elsewhere, a search field, the chosen library's description,
// and Update (enabled once one is chosen) and Cancel. Eagle's list also
// shows newer versions offered by Autodesk's online library catalog; Beagle
// lists the libraries in the library path with their installed versions
// (Beagle uses no cloud services).
type updateDialog struct {
	opened bool
	search string
	files  []string
	sel    string // the chosen library file
}

const updateTitle = "Update"

func (d *drawingTab) openUpdate() {
	d.updateDlg = &updateDialog{files: editor.SharedSettings.LibraryFiles()}
}

func (d *drawingTab) drawUpdate() {
	ud := d.updateDlg
	if ud == nil {
		return
	}
	if !ud.opened {
		imgui.OpenPopupStr(updateTitle)
		ud.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(784, 759), imgui.CondAppearing)
	if !beginModal(updateTitle, nil, 0) {
		d.updateDlg = nil
		return
	}
	libs := indexLibraries(ud.files)
	bh := imgui.FrameHeightWithSpacing() + 8
	descH := float32(150)
	listH := imgui.ContentRegionAvail().Y - bh - descH - imgui.FrameHeightWithSpacing() - 8
	flags := imgui.TableFlagsBorders | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY | imgui.TableFlagsResizable
	if imgui.BeginTableV("##libs", 5, flags, imgui.Vec2{X: -1, Y: listH}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthStretch, 0.2, 0)
		imgui.TableSetupColumnV("Version", imgui.TableColumnFlagsWidthFixed, px(60), 1)
		imgui.TableSetupColumnV("", imgui.TableColumnFlagsWidthFixed, px(30), 2)
		imgui.TableSetupColumnV("Author", imgui.TableColumnFlagsWidthStretch, 0.15, 3)
		imgui.TableSetupColumnV("Description", imgui.TableColumnFlagsWidthStretch, 0.5, 4)
		imgui.TableHeadersRow()
		q := strings.ToLower(strings.TrimSpace(ud.search))
		for i, p := range ud.files {
			name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
			if q != "" && !strings.Contains(strings.ToLower(name), q) {
				continue
			}
			ml := managedLibrary(p)
			desc := ""
			if libs[i] != nil {
				_, desc = descriptionText(libs[i].Description)
				if h, _ := descriptionText(libs[i].Description); h != "" {
					desc = h
				}
			}
			imgui.TableNextRow()
			imgui.TableNextColumn()
			// The whole row picks the library, as Eagle's.
			if selectableV(name+"##"+p, ud.sel == p, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				ud.sel = p
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(ml.version)
			imgui.TableNextColumn()
			if ml.author != "" {
				imgui.TextUnformatted("M") // a managed library
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(ml.author)
			imgui.TableNextColumn()
			imgui.TextUnformatted(strings.ReplaceAll(firstTextLine(desc), "%", "%%"))
		}
		imgui.EndTable()
	}
	if dialogButton0("Browse...") {
		if f, ok := openFileDialog("Update", filterFor(".lbr", "Libraries"), startDir(d.ed.Path)); ok {
			ud.sel = f
			found := false
			for _, p := range ud.files {
				found = found || strings.EqualFold(p, f)
			}
			if !found {
				ud.files = append(ud.files, f)
			}
		}
	}
	imgui.SameLine()
	imgui.SetNextItemWidth(-1)
	imgui.InputTextWithHint("##search", "Search for Library Name", &ud.search, 0, nil)
	noteField("field:Search for Library Name", ud.search)
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.BeginChildStrV("##desc", imgui.Vec2{X: -1, Y: descH}, imgui.ChildFlagsBorders, 0)
	for i, p := range ud.files {
		if p == ud.sel && i < len(libs) && libs[i] != nil {
			h, b := descriptionText(libs[i].Description)
			if h != "" {
				imgui.TextWrapped(strings.ReplaceAll(h, "%", "%%"))
			}
			if b != "" {
				imgui.TextWrapped(strings.ReplaceAll(b, "%", "%%"))
			}
		}
	}
	imgui.EndChild()
	imgui.PopStyleColor()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	done := false
	imgui.BeginDisabledV(ud.sel == "")
	if dialogButton("Update", imgui.Vec2{X: bw, Y: 0}) {
		d.exec("UPDATE '" + strings.ReplaceAll(ud.sel, "'", "''") + "';")
		done = true
	}
	imgui.EndDisabled()
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		d.updateDlg = nil
	}
	imgui.EndPopup()
}

func firstTextLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}
