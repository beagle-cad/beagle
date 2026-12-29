package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/cam"
	"beagle/internal/editor"
)

// camTab is the CAM processor: a job's output sections and files, the
// settings of the selected output, and the board the job runs on.
type camTab struct {
	job      *cam.Job
	file     string // the job file ("" = not saved yet)
	saved    []byte
	board    *drawingTab
	pv       camPreview // the output's picture
	sec, out int        // selected section (-1: Legacy) and output (-1: the section)
	msg      string
	results  []string
	askName  bool
	nameEdit string
	// Export as ZIP, Export to Project Directory.
	zip, projectDir bool
	// Process Job's questions: the output location (typed, without system
	// dialogs) and Eagle's "Job processed successfully!" (done: the folder
	// Open folder opens).
	ask  *camAsk
	done string
	// Edit Description...
	editingDesc bool
	descEdit    string
	app         *app
	// The tree row a right click (or the Drill row's gear) opened the menu
	// of: a section (ctxOut -1) or one of its outputs; ctxSec -1: Legacy.
	ctxSec, ctxOut int
	ctxOpen        bool // open it (in ctxMenu's ID scope)
	// noBoard: opened from the Control Panel, as Eagle's without a board
	// until Select Board... picks one.
	noBoard bool
}

func openCamTab(path string) (*camTab, error) {
	j, err := cam.LoadJob(path)
	if err != nil {
		return nil, err
	}
	t := &camTab{job: j, file: path, noBoard: true}
	t.saved, _ = j.Marshal()
	return t, nil
}

// openJob is the Open button's Open CAM File...: Eagle's "Select CAM
// file" (files of type *.cam), the job loaded into this window, which
// keeps its board. It starts in the job's folder, else the board's, else
// the first CAM jobs directory (Eagle 9.6.1 starts in its own folder).
func (t *camTab) openJob(a *app) {
	if !nativeDialogs {
		a.askOpenFile()
		return
	}
	dir := ""
	switch {
	case t.file != "":
		dir = filepath.Dir(t.file)
	case t.board != nil:
		dir = t.boardDir()
	case len(editor.SharedSettings.CamPath) > 0:
		dir = editor.SharedSettings.CamPath[0]
	}
	p, ok := openFileDialog("Select CAM file", []fileFilter{{"*.cam", "*.cam"}}, dir)
	if !ok {
		return
	}
	j, err := cam.LoadJob(p)
	if err != nil {
		t.msg = err.Error()
		return
	}
	t.job, t.file, t.sec, t.out, t.results, t.msg = j, p, 0, 0, nil, ""
	t.saved, _ = j.Marshal()
}

// newEmptyCamTab opens the CAM processor with an empty job and no board
// (the Control Panel's File > New > CAM Job).
func newEmptyCamTab() *camTab {
	t := &camTab{job: cam.EmptyJob(), noBoard: true}
	t.saved, _ = t.job.Marshal()
	return t
}

// newCamTab opens the CAM processor for a board with Beagle's default
// job.
func newCamTab(d *drawingTab) *camTab {
	in := cam.Input{Board: d.ed.File}
	t := &camTab{job: cam.DefaultJob(cam.CopperLayers(in)), board: d}
	t.saved, _ = t.job.Marshal()
	return t
}

func (t *camTab) title() string {
	name := "CAM Processor"
	if t.file != "" {
		name += " - " + filepath.Base(t.file)
	}
	return name
}

func (t *camTab) dirty() bool {
	b, _ := t.job.Marshal()
	return string(b) != string(t.saved)
}

func (t *camTab) path() string { return t.file }

func (t *camTab) save() error {
	b, err := t.job.Marshal()
	if err != nil {
		return err
	}
	if err := os.WriteFile(t.file, b, 0o644); err != nil {
		return err
	}
	t.saved = b
	t.msg = "Saved " + filepath.Base(t.file)
	return nil
}

// sections returns the raw output sections of the job.
func (t *camTab) sections() []map[string]any {
	var out []map[string]any
	list, _ := t.job.Raw["outputs"].([]any)
	for _, x := range list {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func outputsOf(sec map[string]any) []map[string]any {
	var out []map[string]any
	list, _ := sec["outputs"].([]any)
	for _, x := range list {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// The tree's section titles, as Eagle's CAM Processor names them.
var sectionTitles = map[string]string{"gerber": "Gerber", "drill": "Drill", "assembly": "Assembly", "drawing": "Drawings", "legacy": "Legacy"}

// Gerber output types of the Gerber section (Eagle's choices; the job file
// keeps the version).
var gerberVersions = []struct{ label, version string }{
	{"Gerber X2", "X2"},
	{"Gerber RS-274X", "RS274X"},
	{"Gerber RS-274X with comments", "RS274X_X2COMMENTS"},
}

// draw shows the CAM Processor as Eagle's: the job and its Open and Save
// buttons, Export as ZIP, Export to Project Directory and Units on top; the
// Output Files tree with +, -, up and down and the job's description at the
// left; the selected output's settings at the right; Select Board...,
// Process Job and Cancel at the bottom; the
// board in the status line.
func (t *camTab) draw(a *app) {
	t.app = a
	if t.board == nil {
		// The first open board; for a job opened by itself (noBoard), the
		// board when only one is open.
		var boards []*drawingTab
		for _, x := range a.tabs {
			if d, ok := x.(*drawingTab); ok && d.ed.Kind == editor.Board {
				boards = append(boards, d)
			}
		}
		if len(boards) > 0 && (!t.noBoard || len(boards) == 1) {
			t.board = boards[0]
		}
	}
	// Eagle's layout, from the window's inside top left: the top bar at 10,
	// a rule at 42, the Output Files column from 9, 51 (250 wide), the
	// settings from 265, the buttons 18 above the status line (the last 19
	// pixels).
	// (The window's corner: its padding is not the dialogs' style.)
	camOrg = imgui.WindowPos()
	inW, inH := imgui.WindowWidth(), imgui.WindowHeight()
	if w := imgui.InternalCurrentWindow(); w != nil && w.Flags()&imgui.WindowFlagsNoTitleBar == 0 {
		camOrg.Y += imgui.FrameHeight()
		inH -= imgui.FrameHeight()
	}
	t.topBar(a)
	dl := imgui.WindowDrawList()
	rule := camOrg.Add(imgui.Vec2{X: px(9), Y: px(43)})
	dl.AddLineArgs(rule, rule.Add(imgui.Vec2{X: inW - px(18)}), col(rgb(160, 160, 160)), 1)
	dl.AddLineArgs(rule.Add(imgui.Vec2{Y: 1}), rule.Add(imgui.Vec2{X: inW - px(18), Y: 1}), col(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}), 1)
	h := inH - px(51+19+43)
	camAt(9, 51)
	imgui.BeginChildStrV("##camleft", imgui.Vec2{X: px(250), Y: h}, 0, imgui.WindowFlagsNoScrollbar)
	t.left()
	imgui.EndChild()
	camAt(265, 51)
	imgui.BeginChildStrV("##camright", imgui.Vec2{X: inW - px(265+9), Y: h}, 0, imgui.WindowFlagsNoScrollbar)
	t.right()
	imgui.EndChild()
	// The bottom row.
	by := inH/px(1) - 19 - 36
	camAt(9, by)
	if dialogButton("Select Board...", imgui.Vec2{X: px(99), Y: 0}) {
		imgui.OpenPopupStr("##boards")
	}
	t.boardMenu(a)
	camAt(inW/px(1)-9-53-6-84, by-1)
	// Disabled without a board, as Eagle's.
	imgui.BeginDisabledV(t.board == nil)
	if defaultButton("Process Job", imgui.Vec2{X: px(84), Y: 0}) {
		t.processJob()
	}
	imgui.EndDisabled()
	camAt(inW/px(1)-9-53, by)
	if dialogButton("Cancel", imgui.Vec2{X: px(53), Y: 0}) {
		a.requestClose(t)
	}
	// The status line: the board (and what processing did).
	sl := camOrg.Add(imgui.Vec2{Y: inH - px(19)})
	dl.AddLineArgs(sl, sl.Add(imgui.Vec2{X: inW}), col(rgb(215, 215, 215)), 1)
	camAt(4, inH/px(1)-17)
	status := "(no board)"
	if t.board != nil {
		status = filepath.ToSlash(t.board.ed.Path)
	}
	if t.msg != "" {
		status += "    " + t.msg
	}
	imgui.TextUnformatted(status)
	if io := imgui.CurrentIO(); io.KeyCtrl() && imgui.IsKeyPressedBoolV(imgui.KeyS, false) && t.file != "" {
		if err := t.save(); err != nil {
			t.msg = err.Error()
		}
	}
	t.saveAsPopup()
	t.descriptionPopup()
	t.askPopup()
	t.donePopup()
}

// camOrg is the CAM window's inside top left (this frame).
var camOrg imgui.Vec2

// camAt puts the cursor at x, y of the CAM window's inside.
func camAt(x, y float32) { imgui.SetCursorScreenPos(camOrg.Add(imgui.Vec2{X: px(x), Y: px(y)})) }

// topBar is the job's name with Open and Save (icons), the export options
// and the units.
func (t *camTab) topBar(a *app) {
	name := "(new job)"
	if t.file != "" {
		name = filepath.Base(t.file)
	}
	camAt(9, 10)
	imgui.PushStyleColorVec4(imgui.ColText, rgb(128, 128, 128))
	imgui.SetNextItemWidth(px(200))
	imgui.InputTextWithHint("##job", "", &name, imgui.InputTextFlagsReadOnly, nil)
	imgui.PopStyleColor()
	camAt(211, 10)
	if camIconButton("Open Job...", false) {
		t.openJob(a)
	}
	camAt(241, 10)
	if camIconButton("Save Job...", true) {
		t.askName, t.nameEdit = true, t.file
	}
	camAt(279, 16)
	checkbox("Export as ZIP", &t.zip)
	camAt(390, 16)
	// Off and disabled with Export as ZIP, as Eagle's: an archive is
	// always asked for.
	imgui.BeginDisabledV(t.zip)
	pd := t.projectDir && !t.zip
	if checkbox("Export to Project Directory", &pd) {
		t.projectDir = pd
	}
	imgui.EndDisabled()
	units := []string{"Imperial", "Metric"}
	cur := int32(1)
	if t.job.Units() == "imperial" {
		cur = 0
	}
	right := imgui.WindowWidth()/px(1) - 9
	camAt(right-72-6-31, 15)
	imgui.TextUnformatted("Units:")
	camAt(right-72, 10)
	imgui.SetNextItemWidth(px(72))
	if comboStrarr("##units", &cur, units, 2) {
		t.job.Raw["units"] = strings.ToLower(units[cur])
	}
}

// camIconButton is Eagle's open and save buttons by the job's name: a
// folder or a disk (Beagle's drawings) with a small arrow below right.
func camIconButton(name string, disk bool) bool {
	pressed := imgui.InvisibleButton("##"+name, imgui.Vec2{X: px(28), Y: px(26)})
	mn, mx := imgui.ItemRectMin(), imgui.ItemRectMax()
	dl := imgui.WindowDrawList()
	if imgui.IsItemHovered() {
		dl.AddRectFilledV(mn, mx, col(rgb(229, 241, 251)), px(2), 0)
		dl.AddRectV(mn, mx, col(rgb(0, 120, 215)), px(2), 1, 0)
	}
	ink := col(rgb(70, 70, 70))
	c := imgui.Vec2{X: mn.X + px(12), Y: mn.Y + px(12)}
	if disk {
		dl.AddRectFilled(c.Add(imgui.Vec2{X: -px(7), Y: -px(7)}), c.Add(imgui.Vec2{X: px(7), Y: px(7)}), ink)
		dl.AddRectFilled(c.Add(imgui.Vec2{X: -px(4), Y: -px(7)}), c.Add(imgui.Vec2{X: px(4), Y: -px(2)}), col(rgb(235, 235, 235)))
		dl.AddRectFilled(c.Add(imgui.Vec2{X: -px(5), Y: px(1)}), c.Add(imgui.Vec2{X: px(5), Y: px(7)}), col(rgb(200, 200, 200)))
	} else {
		dl.AddRectV(c.Add(imgui.Vec2{X: -px(7), Y: -px(5)}), c.Add(imgui.Vec2{X: px(6), Y: px(6)}), ink, 0, px(1.2), 0)
		dl.AddLineArgs(c.Add(imgui.Vec2{X: -px(2), Y: px(1)}), c.Add(imgui.Vec2{X: px(5), Y: px(1)}), ink, px(1.2))
		dl.AddTriangleFilled(c.Add(imgui.Vec2{X: px(3), Y: -px(2)}), c.Add(imgui.Vec2{X: px(3), Y: px(4)}), c.Add(imgui.Vec2{X: px(6), Y: px(1)}), ink)
	}
	// The menu arrow.
	a := imgui.Vec2{X: mx.X - px(4), Y: mx.Y - px(4)}
	dl.AddTriangleFilled(a.Add(imgui.Vec2{X: -px(3)}), a.Add(imgui.Vec2{X: px(1)}), a.Add(imgui.Vec2{X: -px(1), Y: px(2)}), ink)
	noteButton("dlg:"+name, mn, mx)
	return pressed
}

// left is the Output Files tree, its buttons and the job's description.
func (t *camTab) left() {
	// Eagle's column: the tree 416 high (rows of 16, striped), its
	// buttons under it, the description from 452 (100 high), Edit
	// Description at 552 (inside the column, from 9, 51 of the window).
	treeH := px(416)
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY
	if beginQtList("##outputfiles", 1, flags, imgui.Vec2{X: 0, Y: treeH}) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumn("Output Files")
		qtHeadersRow()
		t.tree()
		endQtList()
	}
	camAt(9, 467)
	// +, -, (blank), up, down.
	secs := t.sections()
	outSel := t.sec >= 0 && t.sec < len(secs) && t.out >= 0 && t.out < len(outputsOf(secs[t.sec]))
	if dialogButton("+", imgui.Vec2{X: px(40), Y: 0}) {
		imgui.OpenPopupStr("##camplus")
	}
	t.plusMenu()
	imgui.SameLineV(0, 0)
	imgui.BeginDisabledV(!outSel)
	if dialogButton("-", imgui.Vec2{X: px(40), Y: 0}) {
		t.removeOutput()
	}
	imgui.EndDisabled()
	imgui.SameLineV(0, 0)
	imgui.BeginDisabled()
	imgui.ButtonV("##blank", imgui.Vec2{X: px(90), Y: 0})
	imgui.EndDisabled()
	imgui.SameLineV(0, 0)
	imgui.BeginDisabledV(!outSel || t.out == 0)
	if boldArrowButton("Up", true, imgui.Vec2{X: px(40), Y: 0}) {
		t.moveOutput(-1)
	}
	imgui.EndDisabled()
	imgui.SameLineV(0, 0)
	imgui.BeginDisabledV(!outSel || t.out >= len(outputsOf(secs[max(t.sec, 0)%max(len(secs), 1)]))-1)
	if boldArrowButton("Down", false, imgui.Vec2{X: px(40), Y: 0}) {
		t.moveOutput(1)
	}
	imgui.EndDisabled()
	camAt(9, 503)
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.BeginChildStrV("##desc", imgui.Vec2{X: 0, Y: px(100)}, imgui.ChildFlagsBorders, 0)
	imgui.TextWrapped(strings.ReplaceAll(t.job.Description(), "%", "%%"))
	imgui.EndChild()
	imgui.PopStyleColor()
	camAt(9, 603)
	if dialogButton("Edit Description...", imgui.Vec2{X: px(115), Y: 0}) {
		t.descEdit, t.editingDesc = t.job.Description(), true
	}
}

// tree lists the sections and their outputs; Legacy (Eagle's old-style
// outputs) is always listed.
func (t *camTab) tree() {
	legacy := false
	for si, sec := range t.sections() {
		typ, _ := sec["output_type"].(string)
		legacy = legacy || typ == "legacy"
		title := sectionTitles[typ]
		if title == "" {
			title = typ
		}
		outs := outputsOf(sec)
		imgui.TableNextRow()
		imgui.TableNextColumn()
		nf := imgui.TreeNodeFlagsDefaultOpen | imgui.TreeNodeFlagsSpanAllColumns | imgui.TreeNodeFlagsOpenOnArrow
		if len(outs) == 0 {
			nf |= imgui.TreeNodeFlagsLeaf
		}
		if t.sec == si && t.out < 0 {
			nf |= imgui.TreeNodeFlagsSelected
		}
		open := treeNodeEx(fmt.Sprintf("%s##s%d", title, si), nf)
		if imgui.IsItemClicked() {
			t.sec, t.out = si, -1
		}
		if imgui.IsItemClickedV(imgui.MouseButtonRight) {
			t.openCtx(si, -1)
		}
		if typ == "drill" {
			t.gear(si)
		}
		if !open {
			continue
		}
		for oi, o := range outs {
			name, _ := o["name"].(string)
			if name == "" {
				name, _ = o["filename_format"].(string)
			}
			if typ, _ := o["type"].(string); typ == "DXF" {
				name += " (DXF)" // Eagle's tree: "dxf (DXF)"
			}
			imgui.TableNextRow()
			imgui.TableNextColumn()
			imgui.Indent()
			if selectableV(fmt.Sprintf("%s##o%d.%d", name, si, oi), t.sec == si && t.out == oi, imgui.SelectableFlagsSpanAllColumns, imgui.Vec2{}) {
				t.sec, t.out = si, oi
			}
			if imgui.IsItemClickedV(imgui.MouseButtonRight) {
				t.sec, t.out = si, oi
				t.openCtx(si, oi)
			}
			imgui.Unindent()
		}
		imgui.TreePop()
	}
	if !legacy {
		imgui.TableNextRow()
		imgui.TableNextColumn()
		nf := imgui.TreeNodeFlagsLeaf | imgui.TreeNodeFlagsSpanAllColumns
		if t.sec == -1 {
			nf |= imgui.TreeNodeFlagsSelected
		}
		if treeNodeEx("Legacy", nf) {
			imgui.TreePop()
		}
		if imgui.IsItemClicked() {
			t.sec, t.out = -1, -1
		}
		if imgui.IsItemClickedV(imgui.MouseButtonRight) {
			t.openCtx(-1, -1)
		}
	}
	t.ctxMenu()
}

func (t *camTab) openCtx(sec, out int) {
	t.ctxSec, t.ctxOut, t.ctxOpen = sec, out, true
}

// gear is the Drill row's gear at its right end: it opens the section's
// menu, as a right click of the row does (Beagle's choice).
func (t *camTab) gear(si int) {
	min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
	s := max.Y - min.Y
	a := imgui.Vec2{X: max.X - s - 4, Y: min.Y}
	b := imgui.Vec2{X: max.X - 4, Y: max.Y}
	col := imgui.ColorU32Vec4(imgui.Vec4{X: 0.35, Y: 0.35, Z: 0.35, W: 1})
	c := imgui.Vec2{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
	r := s * 0.32
	dl := imgui.WindowDrawList()
	for k := 0; k < 8; k++ {
		ang := float64(k) * math.Pi / 4
		dx, dy := float32(math.Cos(ang)), float32(math.Sin(ang))
		dl.AddLineArgs(imgui.Vec2{X: c.X + dx*r, Y: c.Y + dy*r}, imgui.Vec2{X: c.X + dx*(r+3), Y: c.Y + dy*(r+3)}, col, 2)
	}
	dl.AddCircleV(c, r, col, 16, 1.5)
	noteButton("dlg:gear", a, b)
	if imgui.IsMouseHoveringRect(a, b) && imgui.IsMouseClickedBool(imgui.MouseButtonLeft) {
		t.openCtx(si, -1)
	}
}

// camCtxEntries are the menus of a section's row (by its type, Eagle's
// entries in its order; "" types: the outputs' row).
var camCtxEntries = map[string][]string{
	"gerber":   {"New Gerber output", "Delete all", "Export"},
	"drill":    {"New Excellon output", "New Auto Excellon output", "Delete all", "Generate Excellon outputs based on PCB stackup", "Export"},
	"assembly": {"New BOM output", "New Pick And Place output", "Delete all", "Export"},
	"drawing":  {"New DXF output", "Delete all", "Export"},
	"legacy":   {"Open Legacy CAM job", "Delete all", "Convert all eligible legacy sections to new CAM format"},
}

// ctxMenu is the tree's right click menu, as Eagle 9.6.1's: a section's
// new outputs, Delete all, Generate Excellon outputs based on PCB stackup
// (Drill) and Export; an output's Delete, Duplicate and Export (a BOM has
// no Export). Legacy's Open and Convert are not in Beagle (disabled).
func (t *camTab) ctxMenu() {
	if t.ctxOpen {
		imgui.OpenPopupStr("##camctx")
		t.ctxOpen = false
	}
	if !beginPopup("##camctx") {
		return
	}
	defer imgui.EndPopup()
	secs := t.sections()
	if t.ctxSec >= len(secs) {
		return
	}
	if t.ctxSec >= 0 && t.ctxOut >= 0 {
		sec := secs[t.ctxSec]
		outs := outputsOf(sec)
		if t.ctxOut >= len(outs) {
			return
		}
		o := outs[t.ctxOut]
		list, _ := sec["outputs"].([]any)
		if menuItem("Delete") {
			sec["outputs"] = append(list[:t.ctxOut:t.ctxOut], list[t.ctxOut+1:]...)
			t.sec, t.out = t.ctxSec, -1
		}
		if menuItem("Duplicate") {
			c := camCopy(o).(map[string]any)
			sec["outputs"] = append(list[:t.ctxOut+1:t.ctxOut+1], append([]any{c}, list[t.ctxOut+1:]...)...)
			t.sec, t.out = t.ctxSec, t.ctxOut+1
		}
		if typ, _ := o["type"].(string); typ != "bom" && menuItem("Export") {
			t.exportOutput(sec, o)
		}
		return
	}
	typ := "legacy"
	if t.ctxSec >= 0 {
		typ, _ = secs[t.ctxSec]["output_type"].(string)
	}
	for _, label := range camCtxEntries[typ] {
		switch {
		case strings.HasPrefix(label, "New "):
			for _, n := range camNewOutputs {
				if n.label == label && menuItem(label) {
					t.addOutput(n.section, n.output())
				}
			}
		case label == "Delete all":
			if menuItem(label) && t.ctxSec >= 0 {
				secs[t.ctxSec]["outputs"] = []any{}
				t.sec, t.out = t.ctxSec, -1
			}
		case label == "Export":
			if menuItem(label) {
				t.exportSection(secs[t.ctxSec])
			}
		case strings.HasPrefix(label, "Generate"):
			if menuItem(label) {
				t.generateExcellon(t.ctxSec)
			}
		default:
			imgui.BeginDisabled()
			menuItem(label)
			imgui.EndDisabled()
		}
	}
}

// exportSection writes one section's outputs only.
func (t *camTab) exportSection(sec map[string]any) {
	one := map[string]any{}
	for k, v := range sec {
		one[k] = v
	}
	raw := map[string]any{}
	for k, v := range t.job.Raw {
		raw[k] = v
	}
	raw["outputs"] = []any{one}
	t.process(&cam.Job{Raw: raw})
}

// generateExcellon adds an Excellon output for each drill span of the
// board's layer setup (through holes, blind and buried vias), as New
// Excellon output makes them ("Excellon 1 - 16").
func (t *camTab) generateExcellon(si int) {
	if t.board == nil {
		t.msg = "No board: Select Board... first"
		return
	}
	for _, sp := range cam.DrillSpans(cam.Input{Board: t.board.ed.File}) {
		o := camNewOutputs[1].output()
		o["name"] = fmt.Sprintf("Excellon %d - %d", sp[0], sp[1])
		o["layers"] = map[string]any{"from": json.Number(strconv.Itoa(sp[0])), "to": json.Number(strconv.Itoa(sp[1]))}
		t.addOutput("drill", o)
	}
}

// camCopy copies a job value (maps and lists deeply).
func camCopy(v any) any {
	switch x := v.(type) {
	case map[string]any:
		m := map[string]any{}
		for k, e := range x {
			m[k] = camCopy(e)
		}
		return m
	case []any:
		l := make([]any, len(x))
		for i, e := range x {
			l[i] = camCopy(e)
		}
		return l
	}
	return v
}

// camNewOutputs are the "+" menu's entries, as Eagle 9.6.1's: each adds an
// output with Eagle's
// defaults to its section, which is made if the job has none, and selects
// it.
var camNewOutputs = []struct {
	label, section string
	output         func() map[string]any
}{
	{"New Gerber output", "gerber", func() map[string]any {
		return map[string]any{"advanced_options": camAdvanced(), "board_outline": false,
			"config": map[string]any{"file_function": "Other"}, "filename_format": "%PREFIX/%FF.gbr",
			"layers": []any{}, "milling": false, "name": "Other", "polarity": "positive", "type": "gerber_layer"}
	}},
	{"New Excellon output", "drill", func() map[string]any {
		return map[string]any{"advanced_options": camAdvanced(), "drills": map[string]any{"NPTH": true, "PTH": true, "VIA": true},
			"filename_format": "%DRILLPREFIX/drills_%FROM_%TO.xln",
			"layers":          map[string]any{"from": json.Number("1"), "to": json.Number("16")}, "name": "Excellon 1 - 16", "type": "excellon"}
	}},
	{"New Auto Excellon output", "drill", func() map[string]any {
		return map[string]any{"advanced_options": camAdvanced(), "filename_format": "%DRILLPREFIX/drill_%FROM_%TO.xln",
			"name": "Auto Drill", "type": "autodrills"}
	}},
	{"New BOM output", "assembly", func() map[string]any {
		return map[string]any{"filename_format": "%ASSEMBLYPREFIX/BOM_%N", "list_attribute": true, "list_type": "values",
			"name": "Bill of Material", "output_format": "txt", "type": "bom"}
	}},
	{"New Pick And Place output", "assembly", func() map[string]any {
		return map[string]any{"filename_format": "%ASSEMBLYPREFIX/PnP_%N_%BOARDSIDE", "name": "Pick and Place",
			"output_format": "txt", "type": "pick_and_place"}
	}},
	{"New DXF output", "drawing", func() map[string]any {
		return map[string]any{"filename_format": "%DRAWINGPREFIX/%N.dxf", "name": "dxf",
			"signals_on_individual_layers": false, "type": "DXF"}
	}},
}

// camSectionDefaults are a new section's settings (Eagle's example jobs).
var camSectionDefaults = map[string]func() map[string]any{
	"gerber": func() map[string]any {
		return map[string]any{"filename_prefix": "CAMOutputs/GerberFiles", "generate_job_file": true, "version": "RS274X",
			"format_specifier": map[string]any{"decimal": json.Number("4"), "integer": json.Number("3")}}
	},
	"drill": func() map[string]any {
		return map[string]any{"filename_prefix": "CAMOutputs/DrillFiles",
			"format_specifier": map[string]any{"decimal": json.Number("3"), "integer": json.Number("3")}}
	},
	"assembly": func() map[string]any { return map[string]any{"filename_prefix": "CAMOutputs/Assembly"} },
	"drawing":  func() map[string]any { return map[string]any{"filename_prefix": "CAMOutputs/DrawingFiles"} },
}

func camAdvanced() map[string]any {
	return map[string]any{"mirror": false, "offset_x": json.Number("0"), "offset_y": json.Number("0"), "rotate": false, "upside_down": false}
}

// plusMenu is the "+" button's menu. Open Legacy CAM job (an Eagle 7 job
// file) is not in Beagle: it shows disabled.
func (t *camTab) plusMenu() {
	if !beginPopup("##camplus") {
		return
	}
	for _, n := range camNewOutputs {
		if menuItem(n.label) {
			t.addOutput(n.section, n.output())
		}
	}
	imgui.BeginDisabled()
	menuItem("Open Legacy CAM job")
	imgui.EndDisabled()
	imgui.EndPopup()
}

// addOutput adds an output to the job's section of a type (made if
// missing) and selects it.
func (t *camTab) addOutput(section string, o map[string]any) {
	secs := t.sections()
	si := -1
	for i, sec := range secs {
		if typ, _ := sec["output_type"].(string); typ == section {
			si = i
		}
	}
	if si < 0 {
		sec := camSectionDefaults[section]()
		sec["output_type"] = section
		sec["outputs"] = []any{}
		list, _ := t.job.Raw["outputs"].([]any)
		t.job.Raw["outputs"] = append(list, sec)
		secs = t.sections()
		si = len(secs) - 1
	}
	list, _ := secs[si]["outputs"].([]any)
	secs[si]["outputs"] = append(list, o)
	t.sec, t.out = si, len(list)
}

func (t *camTab) removeOutput() {
	sec := t.sections()[t.sec]
	list, _ := sec["outputs"].([]any)
	sec["outputs"] = append(list[:t.out:t.out], list[t.out+1:]...)
	t.out = min(t.out, len(list)-2)
}

// moveOutput moves the selected output up (-1) or down (1).
func (t *camTab) moveOutput(by int) {
	sec := t.sections()[t.sec]
	list, _ := sec["outputs"].([]any)
	j := t.out + by
	if j < 0 || j >= len(list) {
		return
	}
	list[t.out], list[j] = list[j], list[t.out]
	t.out = j
}

// boardMenu chooses the board the job runs on: an open board, or a board
// file to open.
func (t *camTab) boardMenu(a *app) {
	if !beginPopup("##boards") {
		return
	}
	for _, x := range a.tabs {
		if d, ok := x.(*drawingTab); ok && d.ed.Kind == editor.Board {
			if menuItemV(d.title()+"##"+fmt.Sprintf("%p", d), "", d == t.board, true) {
				t.board = d
			}
		}
	}
	imgui.Separator()
	if menuItem("Open board...") {
		t.openBoard(a)
	}
	imgui.EndPopup()
}

// openBoard opens a board file and makes it the job's board.
func (t *camTab) openBoard(a *app) {
	if !nativeDialogs {
		// The open prompt; the board it opens is taken when the job has none.
		t.noBoard = false
		a.askOpenFile()
		return
	}
	p, ok := openFileDialog("Open", filterFor(".brd", "Boards"), startDir(""))
	if !ok {
		return
	}
	a.open(p)
	abs, _ := filepath.Abs(p)
	for _, x := range a.tabs {
		if d, ok := x.(*drawingTab); ok && d.ed.Kind == editor.Board {
			if q, _ := filepath.Abs(d.ed.Path); strings.EqualFold(q, abs) {
				t.board = d
			}
		}
	}
}

// vars are the file name variables of a section for the board.
func (t *camTab) vars(sec map[string]any) map[string]string {
	name := "board"
	if t.board != nil && t.board.ed.Path != "" {
		name = strings.TrimSuffix(filepath.Base(t.board.ed.Path), filepath.Ext(t.board.ed.Path))
	}
	prefix, _ := sec["filename_prefix"].(string)
	v := map[string]string{"N": name, "NAME": name}
	switch typ, _ := sec["output_type"].(string); typ {
	case "gerber":
		v["PREFIX"] = prefix
	case "drill":
		v["DRILLPREFIX"] = prefix
	case "assembly":
		v["ASSEMBLYPREFIX"] = prefix
	case "drawing":
		v["DRAWINGPREFIX"] = prefix
	}
	return v
}

// right shows the settings of the selected section or output.
func (t *camTab) right() {
	secs := t.sections()
	if t.sec < 0 || t.sec >= len(secs) {
		return // Legacy: nothing to set
	}
	sec := secs[t.sec]
	outs := outputsOf(sec)
	if t.out < 0 || t.out >= len(outs) {
		t.sectionPanel(sec)
		return
	}
	o := outs[t.out]
	switch typ, _ := o["type"].(string); typ {
	case "gerber_layer":
		t.gerberPanel(sec, o)
	case "autodrills":
		t.drillPanel(sec, o)
	case "excellon":
		t.excellonPanel(sec, o)
	case "DXF":
		t.dxfPanel(sec, o)
	case "bom":
		t.bomPanel(sec, o)
	case "pick_and_place":
		t.pnpPanel(sec, o)
	default:
		camField("Name", o, "name", 0)
		camField("Filename", o, "filename_format", 0)
	}
}

// camField is a labelled field of the job: label, the map and key, the
// label column's width (0: the label's own).
func camField(label string, m map[string]any, key string, lw float32) {
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted(label)
	if lw > 0 {
		imgui.SameLineV(lw, 0)
	} else {
		imgui.SameLine()
	}
	v, _ := m[key].(string)
	imgui.SetNextItemWidth(-1)
	if imgui.InputTextWithHint("##"+label, "", &v, 0, nil) {
		m[key] = v
	}
	noteField("field:"+label, v)
}

// camResolved is a read-only field with a resolved file name.
func camResolved(label, v string, lw float32) {
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted(label)
	if lw > 0 {
		imgui.SameLineV(lw, 0)
	} else {
		imgui.SameLine()
	}
	imgui.SetNextItemWidth(-1)
	imgui.BeginDisabled()
	imgui.InputTextWithHint("##"+label, "", &v, imgui.InputTextFlagsReadOnly, nil)
	imgui.EndDisabled()
	noteField("field:"+label, v)
}

// camGroup is a titled group, flat as Eagle's in the CAM processor: the
// title, then the contents 10 in (h: a height for the contents, 0 as
// they need).
func camGroup(title string, h float32, body func()) {
	imgui.SetCursorPosX(imgui.CursorPosX() + px(6))
	imgui.TextUnformatted(title)
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: px(10), Y: px(4)})
	imgui.BeginChildStrV("##g"+title, imgui.Vec2{X: 0, Y: h}, imgui.ChildFlagsAlwaysUseWindowPadding|imgui.ChildFlagsAutoResizeY, imgui.WindowFlagsNoScrollbar)
	imgui.PopStyleVar()
	body()
	imgui.EndChild()
}

// camCombo is a combo of choices for a job value.
func camCombo(id string, m map[string]any, key string, labels, values []string, w float32) {
	v, _ := m[key].(string)
	cur := int32(0)
	for i, x := range values {
		if strings.EqualFold(x, v) {
			cur = int32(i)
		}
	}
	if w > 0 {
		w = px(w)
	}
	imgui.SetNextItemWidth(w)
	if comboStrarr("##"+id, &cur, labels, int32(len(labels))) {
		m[key] = values[cur]
	}
}

// formatSpec is a section's Format Specifier: the integer and decimal
// digits of coordinates and an example.
func formatSpec(sec map[string]any, ints, decs []string, note string) {
	f, ok := sec["format_specifier"].(map[string]any)
	if !ok {
		f = map[string]any{"integer": json.Number("3"), "decimal": json.Number("4")}
		sec["format_specifier"] = f
	}
	digits := func(label, key string, choices []string) int {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(label)
		imgui.SameLine()
		v := 0
		if n, ok := f[key].(json.Number); ok {
			x, _ := n.Int64()
			v = int(x)
		}
		cur := int32(0)
		for i, c := range choices {
			if c == strconv.Itoa(v) {
				cur = int32(i)
			}
		}
		imgui.SetNextItemWidth(px(44))
		if comboStrarr("##"+key, &cur, choices, int32(len(choices))) {
			f[key] = json.Number(choices[cur])
			v, _ = strconv.Atoi(choices[cur])
		}
		imgui.SameLine()
		return v
	}
	n := digits("Integer:", "integer", ints)
	d := digits("Decimal:", "decimal", decs)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Example: " + "123456789"[:min(max(n, 1), 9)] + "." + "1234567"[:min(max(d, 1), 7)] + note)
}

// sectionPanel is the settings of a section: Gerber's output type, prefix,
// job file and format; Drill's format and prefix; the prefixes of Assembly
// and Drawings.
func (t *camTab) sectionPanel(sec map[string]any) {
	switch typ, _ := sec["output_type"].(string); typ {
	case "gerber":
		camGroup("Options", 0, func() {
			lw := px(130)
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted("Output type:")
			imgui.SameLineV(lw, 0)
			var labels, values []string
			for _, g := range gerberVersions {
				labels, values = append(labels, g.label), append(values, g.version)
			}
			camCombo("version", sec, "version", labels, values, -1)
			camField("Gerber prefix:", sec, "filename_prefix", lw)
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted("Export Gerber Job file:")
			imgui.SameLineV(lw, 0)
			v, _ := sec["generate_job_file"].(bool)
			if checkbox("##jobfile", &v) {
				sec["generate_job_file"] = v
			}
			noteShown("check:Export Gerber Job file", imgui.ItemRectMin(), imgui.ItemRectMax(), v)
		})
		camGroup("Format Specifier", 0, func() {
			formatSpec(sec, []string{"1", "2", "3", "4", "5", "6"}, []string{"4", "5", "6"}, "")
		})
	case "drill":
		camGroup("Format Specifier", 0, func() {
			note := " (metric default)"
			if t.job.Units() == "imperial" {
				note = " (imperial default)"
			}
			formatSpec(sec, []string{"2", "3", "4"}, []string{"2", "3", "4", "5"}, note)
			camField("Drill prefix:", sec, "filename_prefix", 0)
		})
	case "assembly":
		camField("Assembly Prefix", sec, "filename_prefix", 0)
	case "drawing":
		camField("Drawing prefix", sec, "filename_prefix", 0)
	}
}

// gerberPanel is a Gerber file's settings: Gerber File (name, function,
// layer type and number or plating, negative), Layers (the layers, a
// preview, Board Shape and Cutouts), Output (file name, Export File, the
// resolved path) and Advanced.
func (t *camTab) gerberPanel(sec, o map[string]any) {
	cfg, ok := o["config"].(map[string]any)
	if !ok {
		cfg = map[string]any{}
		o["config"] = cfg
	}
	fn, _ := cfg["file_function"].(string)
	camGroup("Gerber File", 0, func() {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("Name:")
		imgui.SameLine()
		name, _ := o["name"].(string)
		imgui.SetNextItemWidth(px(190))
		if imgui.InputTextWithHint("##name", "", &name, 0, nil) {
			o["name"] = name
		}
		noteField("field:Name", name)
		imgui.SameLine()
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("Function:")
		imgui.SameLine()
		// Eagle's field ends in a gear that chooses the function.
		imgui.SetNextItemWidth(px(157))
		imgui.SetNextItemAllowOverlap()
		imgui.PushStyleColorVec4(imgui.ColText, rgb(128, 128, 128))
		imgui.InputTextWithHint("##function", "", &fn, imgui.InputTextFlagsReadOnly, nil)
		imgui.PopStyleColor()
		noteField("field:Function", fn)
		fmx := imgui.ItemRectMax()
		after := imgui.CursorScreenPos()
		imgui.SetCursorScreenPos(imgui.Vec2{X: fmx.X - px(26), Y: fmx.Y - px(25)})
		if gearButton("...##function", imgui.Vec2{X: px(25), Y: px(24)}) {
			imgui.OpenPopupStr("##functions")
		}
		imgui.SetCursorScreenPos(after)
		if beginPopup("##functions") {
			for _, f := range []string{"Copper", "Profile", "Soldermask", "Paste", "Legend", "Glue", "Other"} {
				if menuItemV(f, "", f == fn, true) {
					cfg["file_function"] = f
				}
			}
			imgui.EndPopup()
		}
		switch fn {
		case "Profile":
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted("Plating:")
			imgui.SameLine()
			camCombo("plating", cfg, "plating", []string{"Plated", "Non-Plated"}, []string{"plated", "non-plated"}, 100)
		case "Copper":
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted("Layer type:")
			imgui.SameLine()
			camCombo("layertype", cfg, "layer_type", []string{"Top", "Inner", "Bottom"}, []string{"top", "inner", "bottom"}, 80)
			imgui.SameLine()
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted("Gerber layer number:")
			imgui.SameLine()
			var labels, values []string
			for i := 1; i <= 16; i++ {
				labels, values = append(labels, fmt.Sprintf("L%d", i)), append(values, strconv.Itoa(i))
			}
			n := "1"
			if v, ok := cfg["layer"].(json.Number); ok {
				n = v.String()
			}
			tmp := map[string]any{"layer": n}
			camCombo("layernum", tmp, "layer", labels, values, 56)
			cfg["layer"] = json.Number(tmp["layer"].(string))
		default:
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted("Layer type:")
			imgui.SameLine()
			camCombo("side", cfg, "layer_type", []string{"Top", "Bottom"}, []string{"top", "bottom"}, 80)
		}
		camAt(622, 114)
		pol, _ := o["polarity"].(string)
		neg := pol == "negative"
		if checkbox("Negative image", &neg) {
			o["polarity"] = map[bool]string{true: "negative", false: "positive"}[neg]
		}
	})
	// Eagle's Layers (from 145): the list at 274, 172 (172 x 248) with
	// its button under it, the preview at 467, 172 (315 x 274), Board
	// Shape and Cutouts at 449; Output from 473.
	camAt(271, 145)
	imgui.TextUnformatted("Layers")
	camAt(274, 172)
	t.layerList(o)
	camAt(467, 172)
	t.preview(o, px(315), px(274))
	camAt(599, 449)
	outline, _ := o["board_outline"].(bool)
	if checkbox("Board Shape", &outline) {
		o["board_outline"] = outline
	}
	camAt(719, 449)
	mill, _ := o["milling"].(bool)
	if checkbox("Cutouts", &mill) {
		o["milling"] = mill
	}
	camAt(265, 473)
	camGroup("Output", 0, func() {
		lw := px(120)
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("Gerber filename:")
		imgui.SameLineV(lw, 0)
		v, _ := o["filename_format"].(string)
		imgui.SetNextItemWidth(px(317))
		if imgui.InputTextWithHint("##gerberfile", "", &v, 0, nil) {
			o["filename_format"] = v
		}
		noteField("field:Gerber filename", v)
		imgui.SameLine()
		if dialogButton("Export File", imgui.Vec2{X: px(75), Y: 0}) {
			t.exportOutput(sec, o)
		}
		vars := t.vars(sec)
		vars["FF"] = cam.FileFunctionName(o)
		camResolved("Resolved file path:", cam.Resolve(v, vars), lw)
	})
	t.advancedOptions(o)
}

// layerList is the # and Layer table of a Gerber file's layers (Board
// Shape and Cutouts too), with + to choose them.
func (t *camTab) layerList(o map[string]any) {
	have := layersOf(o)
	imgui.BeginGroup()
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY
	pushQtTable()
	if imgui.BeginTableV("##gerberlayers", 2, flags, imgui.Vec2{X: px(172), Y: px(248)}, 0) {
		imgui.TableSetupColumnV("#", imgui.TableColumnFlagsWidthFixed, px(57), 0)
		imgui.TableSetupColumn("Layer")
		qtHeadersRow()
		row := func(num, name string) {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			imgui.TextUnformatted(num)
			imgui.TableNextColumn()
			imgui.TextUnformatted(name)
		}
		names := t.layerNames()
		for _, n := range have {
			row(strconv.Itoa(n), names[n])
		}
		if b, _ := o["board_outline"].(bool); b {
			row("–", "Board Shape")
		}
		if b, _ := o["milling"].(bool); b {
			row("–", "Cutouts")
		}
		imgui.EndTable()
	}
	popQtTable()
	// Eagle names both buttons "+"; this one is "dlg:+ layers" to scripts.
	plus := imgui.ButtonV("+##layers", imgui.Vec2{X: px(29), Y: px(26)})
	noteButton("dlg:+ layers", imgui.ItemRectMin(), imgui.ItemRectMax())
	if plus {
		imgui.OpenPopupStr("##chooselayers")
	}
	if beginPopup("##chooselayers") {
		names := t.layerNames()
		var nums []int
		for n := range names {
			nums = append(nums, n)
		}
		sort.Ints(nums)
		set := map[int]bool{}
		for _, n := range have {
			set[n] = true
		}
		changed := false
		for _, n := range nums {
			v := set[n]
			if checkbox(fmt.Sprintf("%d %s##l%d", n, names[n], n), &v) {
				set[n] = v
				changed = true
			}
		}
		if changed {
			var out []any
			nums = nums[:0]
			for n, v := range set {
				if v {
					nums = append(nums, n)
				}
			}
			sort.Ints(nums)
			for _, n := range nums {
				out = append(out, json.Number(strconv.Itoa(n)))
			}
			o["layers"] = append([]any{}, out...)
		}
		imgui.EndPopup()
	}
	imgui.EndGroup()
}

func layersOf(o map[string]any) []int {
	var out []int
	list, _ := o["layers"].([]any)
	for _, x := range list {
		if n, ok := x.(json.Number); ok {
			v, _ := n.Int64()
			out = append(out, int(v))
		}
	}
	return out
}

// layerNames are the board's layers below 90 by number.
func (t *camTab) layerNames() map[int]string {
	out := map[int]string{}
	if t.board != nil && t.board.ed.File.Drawing.Layers != nil {
		for _, l := range t.board.ed.File.Drawing.Layers.Layers {
			if l.Number < 90 {
				out[l.Number] = l.Name
			}
		}
	}
	return out
}

// advancedOptions are the output's mirror, rotation and offsets, folded
// under Advanced.
func (t *camTab) advancedOptions(o map[string]any) {
	adv, ok := o["advanced_options"].(map[string]any)
	if !ok {
		return
	}
	if !treeNodeEx("Advanced", 0) {
		return
	}
	check := func(label, key string) {
		v, _ := adv[key].(bool)
		if checkbox(label, &v) {
			adv[key] = v
		}
	}
	number := func(label, key string) {
		v := 0.0
		if n, ok := adv[key].(json.Number); ok {
			v, _ = n.Float64()
		}
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(label)
		imgui.SameLine()
		imgui.SetNextItemWidth(px(100))
		if imgui.InputDoubleV("##"+key, &v, 0, 0, "%g", 0) {
			adv[key] = json.Number(strconv.FormatFloat(v, 'f', -1, 64))
		}
	}
	check("Mirror", "mirror")
	imgui.SameLine()
	check("Rotate", "rotate")
	imgui.SameLine()
	check("Upside down", "upside_down")
	number("Offset X:", "offset_x")
	imgui.SameLine()
	number("Offset Y:", "offset_y")
	imgui.TreePop()
}

// drillPanel is the automatic drill output: its name, the Excellon file
// name and the files it makes (one per layer span), Export Files.
func (t *camTab) drillPanel(sec, o map[string]any) {
	camGroup("Auto drill", 0, func() {
		camField("Name:", o, "name", 0)
	})
	camGroup("Output", 0, func() {
		camField("Excellon Filename:", o, "filename_format", 0)
		flags := imgui.TableFlagsBorders | imgui.TableFlagsRowBg
		if imgui.BeginTableV("##drillfiles", 3, flags, imgui.Vec2{X: 0, Y: px(200)}, 0) {
			imgui.TableSetupColumnV("From", imgui.TableColumnFlagsWidthFixed, px(40), 0)
			imgui.TableSetupColumnV("To", imgui.TableColumnFlagsWidthFixed, px(40), 0)
			imgui.TableSetupColumn("Resolved Filename")
			imgui.TableHeadersRow()
			format, _ := o["filename_format"].(string)
			var spans [][2]int
			if t.board != nil {
				spans = cam.DrillSpans(cam.Input{Board: t.board.ed.File})
			}
			for _, sp := range spans {
				v := t.vars(sec)
				v["FROM"], v["TO"] = strconv.Itoa(sp[0]), strconv.Itoa(sp[1])
				imgui.TableNextRow()
				imgui.TableNextColumn()
				imgui.TextUnformatted(strconv.Itoa(sp[0]))
				imgui.TableNextColumn()
				imgui.TextUnformatted(strconv.Itoa(sp[1]))
				imgui.TableNextColumn()
				imgui.TextUnformatted(cam.Resolve(format, v))
			}
			imgui.EndTable()
		}
		imgui.SetCursorPosX(imgui.WindowWidth() - px(90))
		if dialogButton("Export Files", imgui.Vec2{X: px(80), Y: 0}) {
			t.exportOutput(sec, o)
		}
	})
	t.advancedOptions(o)
}

// assemblyExt is an assembly output's file extension.
func assemblyExt(o map[string]any) string {
	f, _ := o["output_format"].(string)
	if f == "" {
		f = "txt"
	}
	return "." + strings.ToLower(f)
}

// bomPanel is the bill of material: name, file name and its resolution,
// List Types and Ouput Type (Eagle's spelling), Export File.
func (t *camTab) bomPanel(sec, o map[string]any) {
	lw := px(115)
	camField("Name", o, "name", lw)
	camField("BOM Filename", o, "filename_format", lw)
	format, _ := o["filename_format"].(string)
	camResolved("Filename Resolution", cam.Resolve(format, t.vars(sec))+assemblyExt(o), lw)
	camGroup("List Types", 0, func() {
		lt, _ := o["list_type"].(string)
		if radio("Parts", lt == "parts") {
			o["list_type"] = "parts"
		}
		if radio("Values", lt != "parts") {
			o["list_type"] = "values"
		}
		v, _ := o["list_attribute"].(bool)
		if checkbox("List attributes", &v) {
			o["list_attribute"] = v
		}
	})
	camGroup("Ouput Type", 0, func() {
		f, _ := o["output_format"].(string)
		for _, x := range []struct{ label, v string }{{"HTML", "html"}, {"CSV", "csv"}, {"Text", "txt"}} {
			if radio(x.label, f == x.v || (f == "" && x.v == "txt")) {
				o["output_format"] = x.v
			}
		}
	})
	t.exportButton(sec, o)
}

// pnpPanel is the pick and place output: name, Ouput Type, the file name
// format and the front and back files it makes, Export File.
func (t *camTab) pnpPanel(sec, o map[string]any) {
	lw := px(115)
	camField("Name", o, "name", lw)
	camGroup("Ouput Type", 0, func() {
		f, _ := o["output_format"].(string)
		for _, x := range []struct{ label, v string }{{"CSV", "csv"}, {"Text", "txt"}} {
			if radio(x.label, f == x.v || (f == "" && x.v == "txt")) {
				o["output_format"] = x.v
			}
		}
	})
	camField("Filename Format", o, "filename_format", lw)
	format, _ := o["filename_format"].(string)
	for _, side := range []struct{ label, v string }{{"Front Filename", "front"}, {"Back Filename", "back"}} {
		v := t.vars(sec)
		v["BOARDSIDE"] = side.v
		camResolved(side.label, cam.Resolve(format, v)+assemblyExt(o), lw)
	}
	t.exportButton(sec, o)
}

// exportButton is Export File at the bottom right of the panel.
func (t *camTab) exportButton(sec, o map[string]any) {
	imgui.SetCursorPos(imgui.Vec2{X: imgui.WindowWidth() - px(85), Y: max(imgui.CursorPosY(), imgui.WindowHeight()-imgui.FrameHeightWithSpacing())})
	if dialogButton("Export File", imgui.Vec2{X: px(75), Y: 0}) {
		t.exportOutput(sec, o)
	}
}

// radio is a radio button tests can see ("radio:Parts").
func radio(label string, on bool) bool {
	pressed := qtRadio(label, on)
	noteShown("radio:"+itemLabel(label), imgui.ItemRectMin(), imgui.ItemRectMax(), on)
	return pressed
}

// exportOutput writes one output only (Export File): the job with just that
// output in its section.
func (t *camTab) exportOutput(sec, o map[string]any) {
	one := map[string]any{}
	for k, v := range sec {
		one[k] = v
	}
	one["outputs"] = []any{o}
	one["generate_job_file"] = false
	raw := map[string]any{}
	for k, v := range t.job.Raw {
		raw[k] = v
	}
	raw["outputs"] = []any{one}
	t.process(&cam.Job{Raw: raw})
}

// descriptionPopup edits the job's description (Edit Description...).
func (t *camTab) descriptionPopup() {
	if t.editingDesc {
		imgui.OpenPopupStr("Edit Description##cam")
		t.editingDesc = false
	}
	if !beginModal("Edit Description##cam", nil, imgui.WindowFlagsAlwaysAutoResize) {
		return
	}
	imgui.InputTextMultiline("##desc", &t.descEdit, imgui.Vec2{X: px(400), Y: px(160)}, 0, nil)
	if ok, cancel := okCancel(); ok || cancel {
		if ok {
			d, _ := t.job.Raw["description"].(map[string]any)
			if d == nil {
				d = map[string]any{}
				t.job.Raw["description"] = d
			}
			d["EN"] = t.descEdit
		}
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
}

// input is what a job runs on: the chosen board (and its schematic).
func (t *camTab) input() (cam.Input, string) {
	e := t.board.ed
	name := strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path))
	if name == "" {
		name = "board"
	}
	in := cam.Input{Board: e.File, Name: name}
	if s := editor.SharedSettings; s.DrillSymbolDiameter > 0 {
		in.Symbols = &cam.DrillSymbols{Diameter: s.DrillSymbolDiameter, Sizes: s.DrillSymbols}
	}
	if e.Pair != nil && e.Pair.File.Drawing.Schematic != nil {
		in.Schematic = e.Pair.File
		in.SchematicPath, _ = filepath.Abs(e.Pair.Path)
	}
	return in, name
}

// boardDir is the chosen board's directory.
func (t *camTab) boardDir() string {
	dir, _ := filepath.Abs(filepath.Dir(t.board.ed.Path))
	return dir
}

// projectOut is where Export to Project Directory writes: the open
// project's directory, else the board's (Eagle's, for a board outside a
// project).
func (t *camTab) projectOut() string {
	if t.app != nil && t.app.project != "" {
		return t.app.project
	}
	return t.boardDir()
}

// process runs one output (Export File) on the chosen board: into the
// board's directory, or the project's (Export to Project Directory); a
// ZIP archive named after the board with Export as ZIP.
func (t *camTab) process(job *cam.Job) {
	if t.board == nil {
		t.msg = "Select a board first."
		return
	}
	_, name := t.input()
	dir := t.boardDir()
	if t.projectDir && !t.zip {
		dir = t.projectOut()
	}
	if t.zip {
		dir = filepath.Join(dir, name+".zip")
	}
	t.runInto(job, dir)
}

// runInto runs a job into a directory, or a ZIP archive (a target ending
// in .zip).
func (t *camTab) runInto(job *cam.Job, target string) bool {
	in, _ := t.input()
	files, err := cam.Run(job, in, target)
	t.results = files
	if err != nil {
		t.msg = err.Error()
		return false
	}
	t.msg = fmt.Sprintf("%d files written to %s", len(files), target)
	return true
}

// camAsk is the output location Process Job asks for (typed, where no
// system dialog can be shown).
type camAsk struct {
	title, path string
	zip         bool
}

const (
	camAskFolder = "Select output directory"
	camAskZip    = "Create ZIP archive"
	camDone      = "CAM Exporter: process completed"
)

var zipFilters = []fileFilter{{name: "ZIP archive", patterns: "*.zip"}}

// processJob is Process Job, as Eagle 9.6.1's:
// with Export as ZIP it asks for the archive ("Create ZIP archive", in
// the board's folder, <board>_<yyyy-mm-dd>); with Export to Project
// Directory it writes there without asking; otherwise it asks for a
// folder ("Select output directory", opened in the board's folder). A
// written job ends with Eagle's "Job processed successfully!".
func (t *camTab) processJob() {
	if t.board == nil {
		t.msg = "Select a board first."
		return
	}
	_, name := t.input()
	dir := t.boardDir()
	switch {
	case t.zip:
		suggest := name + "_" + time.Now().Format("2006-01-02")
		if !nativeDialogs {
			t.ask = &camAsk{title: camAskZip, path: filepath.Join(dir, suggest+".zip"), zip: true}
			return
		}
		if p, ok := saveFileDialog(camAskZip, zipFilters, dir, suggest, ".zip"); ok {
			t.finish(zipName(p), filepath.Dir(p))
		}
	case t.projectDir:
		out := t.projectOut()
		t.finish(out, out)
	default:
		if !nativeDialogs {
			t.ask = &camAsk{title: camAskFolder, path: dir}
			return
		}
		if p, ok := pickFolderDialog(camAskFolder, dir); ok {
			t.finish(p, p)
		}
	}
}

// zipName adds .zip to an archive name without it.
func zipName(p string) string {
	if !strings.EqualFold(filepath.Ext(p), ".zip") {
		p += ".zip"
	}
	return p
}

// finish runs the job into target and, when it is written, says so
// (Open folder opens folder).
func (t *camTab) finish(target, folder string) {
	if t.runInto(t.job, target) {
		t.done = folder
	}
}

// askPopup asks for the output location by name (no system dialogs).
func (t *camTab) askPopup() {
	if t.ask == nil {
		return
	}
	title := t.ask.title + "###camask"
	if !imgui.IsPopupOpenStr(title) {
		imgui.OpenPopupStr(title)
	}
	if beginModal(title, nil, imgui.WindowFlagsAlwaysAutoResize) {
		label, ok := "Folder:", "Select Folder"
		if t.ask.zip {
			label, ok = "File name:", "Save"
		}
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(label)
		imgui.SameLine()
		imgui.SetNextItemWidth(px(400))
		imgui.InputTextWithHint("##camask", "", &t.ask.path, 0, nil)
		if dialogButton0(ok) && t.ask.path != "" {
			a := t.ask
			t.ask = nil
			imgui.CloseCurrentPopup()
			if a.zip {
				t.finish(zipName(a.path), filepath.Dir(a.path))
			} else {
				t.finish(a.path, a.path)
			}
		} else {
			imgui.SameLine()
			if dialogButton0("Cancel") || escPressed() {
				t.ask = nil
				imgui.CloseCurrentPopup()
			}
		}
		imgui.EndPopup()
	}
}

// donePopup is Eagle's "CAM Exporter: process completed" box: "Job
// processed successfully!", Open folder and OK (the default).
func (t *camTab) donePopup() {
	if t.done == "" {
		return
	}
	title := camDone + "###camdone"
	if !imgui.IsPopupOpenStr(title) {
		imgui.OpenPopupStr(title)
	}
	if beginModal(title, nil, imgui.WindowFlagsAlwaysAutoResize) {
		c := messageBox(iconInfo, "Job processed successfully!", []string{"Open folder", "OK"}, 1)
		if c < 0 && escPressed() {
			c = 1
		}
		if c == 0 {
			_ = exec.Command("explorer", t.done).Start()
		}
		if c >= 0 {
			t.done = ""
			imgui.CloseCurrentPopup()
		}
		imgui.EndPopup()
	}
}

func (t *camTab) saveAsPopup() {
	if t.askName && nativeDialogs {
		t.askName = false
		dir := startDir(t.nameEdit)
		if c := editor.SharedSettings.CamPath; t.nameEdit == "" && len(c) > 0 {
			dir = c[0]
		}
		// No name for a new job: filepath.Base("") is ".", which the
		// system refuses (no dialog shows).
		name := ""
		if t.nameEdit != "" {
			name = filepath.Base(t.nameEdit)
		}
		if p, ok := saveFileDialog("Save CAM job", camFilters, dir, name, ".cam"); ok {
			t.file = p
			if err := t.save(); err != nil {
				t.msg = err.Error()
			}
		}
	}
	if t.askName {
		imgui.OpenPopupStr("Save CAM job")
		t.askName = false
	}
	if beginModal("Save CAM job", nil, imgui.WindowFlagsAlwaysAutoResize) {
		imgui.SetNextItemWidth(px(400))
		imgui.InputTextWithHint("##name", "file name (.cam)", &t.nameEdit, 0, nil)
		if dialogButton0("Save") && t.nameEdit != "" {
			if filepath.Ext(t.nameEdit) == "" {
				t.nameEdit += ".cam"
			}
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

// excellonPanel is an Excellon drill file's settings, as Eagle's: Name,
// the layer span ("Include drills spanning EAGLE layers:" From, To), what
// to include (Vias, PTH, Holes), the Excellon Filename and its resolved
// path.
func (t *camTab) excellonPanel(sec, o map[string]any) {
	camGroup("Excellon Drill File", 0, func() {
		camField("Name:", o, "name", 0)
		imgui.TextUnformatted("Include drills spanning EAGLE layers:")
		span, _ := o["layers"].(map[string]any)
		if span == nil {
			span = map[string]any{"from": json.Number("1"), "to": json.Number("16")}
			o["layers"] = span
		}
		var labels, values []string
		for _, l := range camCopperLayers() {
			labels = append(labels, fmt.Sprintf("Layer %d %s", l.n, l.name))
			values = append(values, strconv.Itoa(l.n))
		}
		for _, k := range []struct{ label, key string }{{"From:", "from"}, {"To:", "to"}} {
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(k.label)
			imgui.SameLine()
			cur := int32(0)
			if n, ok := span[k.key].(json.Number); ok {
				for i, v := range values {
					if v == n.String() {
						cur = int32(i)
					}
				}
			}
			imgui.SetNextItemWidth(px(200))
			if comboStrarr("##"+k.key, &cur, labels, int32(len(labels))) {
				span[k.key] = json.Number(values[cur])
			}
			imgui.SameLine()
		}
		imgui.NewLine()
		imgui.TextUnformatted("Include:")
		d, _ := o["drills"].(map[string]any)
		if d == nil {
			d = map[string]any{"NPTH": true, "PTH": true, "VIA": true}
			o["drills"] = d
		}
		for _, k := range []struct{ label, key string }{{"Vias", "VIA"}, {"PTH", "PTH"}, {"Holes", "NPTH"}} {
			imgui.SameLine()
			v, _ := d[k.key].(bool)
			if checkbox(k.label, &v) {
				d[k.key] = v
			}
		}
	})
	camGroup("Output", 0, func() {
		camField("Excellon Filename:", o, "filename_format", 0)
		v := t.vars(sec)
		if span, ok := o["layers"].(map[string]any); ok {
			v["FROM"], v["TO"] = fmt.Sprint(span["from"]), fmt.Sprint(span["to"])
		}
		f, _ := o["filename_format"].(string)
		camResolved("Resolved file path:", cam.Resolve(f, v), 0)
	})
}

// dxfPanel is a DXF output's settings, as Eagle's: Name, Organize by
// (Layers, or Signals: signals_on_individual_layers), the Drawing
// Filename and its resolved path.
func (t *camTab) dxfPanel(sec, o map[string]any) {
	camGroup("DXF File", 0, func() {
		camField("Name:", o, "name", 0)
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("Organize by:")
		imgui.SameLine()
		cur := int32(0)
		if v, _ := o["signals_on_individual_layers"].(bool); v {
			cur = 1
		}
		imgui.SetNextItemWidth(px(150))
		if comboStrarr("##organize", &cur, []string{"Layers", "Signals"}, 2) {
			o["signals_on_individual_layers"] = cur == 1
		}
	})
	camGroup("Output File", 0, func() {
		camField("Drawing Filename:", o, "filename_format", 0)
		f, _ := o["filename_format"].(string)
		camResolved("Resolved Filepath:", cam.Resolve(f, t.vars(sec)), 0)
	})
}

// camCopperLayers are the copper layers 1..16 with their names.
func camCopperLayers() []struct {
	n    int
	name string
} {
	names := map[int]string{1: "Top", 16: "Bottom"}
	var out []struct {
		n    int
		name string
	}
	for n := 1; n <= 16; n++ {
		nm := names[n]
		if nm == "" {
			nm = fmt.Sprintf("Route%d", n)
		}
		out = append(out, struct {
			n    int
			name string
		}{n, nm})
	}
	return out
}

// gearButton is a button showing a gear (Beagle's drawing), as at the end
// of Eagle's Function field; label names it for scripts.
func gearButton(label string, size imgui.Vec2) bool {
	pressed := imgui.InvisibleButton(label, size)
	mn, mx := imgui.ItemRectMin(), imgui.ItemRectMax()
	dl := imgui.WindowDrawList()
	if imgui.IsItemHovered() {
		dl.AddRectFilled(mn, mx, col(rgb(229, 241, 251)))
	}
	c := imgui.Vec2{X: (mn.X + mx.X) / 2, Y: (mn.Y + mx.Y) / 2}
	ink := col(rgb(90, 90, 90))
	r := px(4)
	for k := 0; k < 8; k++ {
		ang := float64(k) * math.Pi / 4
		dx, dy := float32(math.Cos(ang)), float32(math.Sin(ang))
		dl.AddLineArgs(imgui.Vec2{X: c.X + dx*r, Y: c.Y + dy*r}, imgui.Vec2{X: c.X + dx*(r+px(3)), Y: c.Y + dy*(r+px(3))}, ink, px(2))
	}
	dl.AddCircleV(c, r, ink, 16, px(1.5))
	noteButton("dlg:"+itemLabel(label), mn, mx)
	return pressed
}
