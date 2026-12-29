package main

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// scriptDialog is Eagle's "Script" dialog (File > Execute Script...): the
// script directories to choose from, their scripts with the description
// (the leading # comment), Browse... for a script elsewhere, "Search by
// script name", the chosen script's description, OK (runs it) and Cancel.
type scriptDialog struct {
	opened  bool
	dirs    []string
	dir     int32
	scripts []string // of the chosen directory
	search  string
	sel     string
}

const scriptTitle = "Script"

func (d *drawingTab) openScriptDialog() {
	sd := &scriptDialog{dirs: editor.SharedSettings.ScriptPath}
	// The first directory that holds scripts.
	for i, dir := range sd.dirs {
		if len(scriptsIn(dir)) > 0 {
			sd.dir = int32(i)
			break
		}
	}
	sd.load()
	d.scriptDlg = sd
}

func (sd *scriptDialog) load() {
	sd.scripts = nil
	if int(sd.dir) < len(sd.dirs) {
		sd.scripts = scriptsIn(sd.dirs[sd.dir])
	}
}

func scriptsIn(dir string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, "*.scr"))
	sort.Slice(m, func(i, j int) bool { return strings.ToLower(m[i]) < strings.ToLower(m[j]) })
	return m
}

// scriptDescription is a script's leading # comment: its first line (the
// heading) and the rest, as Eagle lists scripts.
func scriptDescription(p string) (head, body string) {
	f, err := os.Open(p)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(l, "#") {
			break
		}
		lines = append(lines, strings.TrimSpace(strings.TrimPrefix(l, "#")))
	}
	if len(lines) == 0 {
		return "", ""
	}
	return lines[0], strings.Join(strings.Fields(strings.Join(lines[1:], " ")), " ")
}

func (d *drawingTab) drawScriptDialog() {
	sd := d.scriptDlg
	if sd == nil {
		return
	}
	if !sd.opened {
		imgui.OpenPopupStr(scriptTitle)
		sd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(592, 615), imgui.CondAppearing)
	if !beginModal(scriptTitle, nil, 0) {
		d.scriptDlg = nil
		return
	}
	imgui.TextUnformatted("Select Script Directory:")
	imgui.SetNextItemWidth(px(350))
	if comboStrarr("##scriptdir", &sd.dir, sd.dirs, int32(len(sd.dirs))) {
		sd.load()
		sd.sel = ""
	}
	bh := imgui.FrameHeightWithSpacing() + 8
	listH := float32(190)
	flags := imgui.TableFlagsBorders | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY
	if imgui.BeginTableV("##scripts", 2, flags, imgui.Vec2{X: -1, Y: listH}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthFixed, px(110), 0)
		imgui.TableSetupColumnV("Description", imgui.TableColumnFlagsWidthStretch, 1, 1)
		imgui.TableHeadersRow()
		q := strings.ToLower(strings.TrimSpace(sd.search))
		for _, p := range sd.scripts {
			name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
			if q != "" && !strings.Contains(strings.ToLower(name), q) {
				continue
			}
			head, body := scriptDescription(p)
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(name+"##"+p, sd.sel == p, 0, imgui.Vec2{}) {
				sd.sel = p
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(strings.ReplaceAll(strings.TrimSpace(head+" "+body), "%", "%%"))
		}
		imgui.EndTable()
	}
	if dialogButton0("Browse...") {
		if f, ok := openFileDialog("Script", scriptFilters, startDir(d.ed.Path)); ok {
			sd.sel = f
		}
	}
	imgui.SameLine()
	imgui.SetNextItemWidth(-1)
	imgui.InputTextWithHint("##search", "Search by script name", &sd.search, 0, nil)
	noteField("field:Search by script name", sd.search)
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.BeginChildStrV("##desc", imgui.Vec2{X: -1, Y: imgui.ContentRegionAvail().Y - bh}, imgui.ChildFlagsBorders, 0)
	if sd.sel != "" {
		head, body := scriptDescription(sd.sel)
		imgui.TextWrapped(strings.ReplaceAll(head, "%", "%%"))
		imgui.TextWrapped(strings.ReplaceAll(body, "%", "%%"))
	}
	imgui.EndChild()
	imgui.PopStyleColor()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	done := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) && sd.sel != "" {
		d.exec("SCRIPT '" + strings.ReplaceAll(sd.sel, "'", "''") + "';")
		done = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		d.scriptDlg = nil
	}
	imgui.EndPopup()
}
