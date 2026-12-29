package main

import (
	"sort"
	"strings"

	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// globalAttrDialog is Eagle's "Global Attributes" (Edit > Global
// attributes...): the drawing's global attributes by Name and Value; New
// asks "New attribute" (Name, Value), Change the chosen one's name and value
// ("Change attribute", the Value field focused, as Eagle's), Del
// removes it. OK applies the changes (ATTRIBUTE * name 'value' / DELETE),
// Cancel drops them.
type globalAttrDialog struct {
	opened bool
	attrs  map[string]string // name: value, as edited
	orig   map[string]string
	sel    string
	edit   *globalAttrEdit
}

// globalAttrEdit is "New attribute" (name "") or the change of one.
type globalAttrEdit struct {
	opened      bool
	isNew       bool
	name, value string
	orig        string // the attribute changed (Change: its name may change too)
	focus       bool
}

const globalAttrTitle = "Global Attributes"

func (d *drawingTab) openGlobalAttributes() {
	gd := &globalAttrDialog{attrs: map[string]string{}, orig: map[string]string{}}
	for _, a := range d.ed.GlobalAttributes() {
		gd.attrs[a.Name] = a.Value.V
		gd.orig[a.Name] = a.Value.V
	}
	d.globalAttrDlg = gd
}

func (d *drawingTab) drawGlobalAttributes() {
	gd := d.globalAttrDlg
	if gd == nil {
		return
	}
	if !gd.opened {
		imgui.OpenPopupStr(globalAttrTitle)
		gd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(595, 268), imgui.CondAppearing)
	if !beginModal(globalAttrTitle, nil, 0) {
		d.globalAttrDlg = nil
		return
	}
	names := make([]string, 0, len(gd.attrs))
	for n := range gd.attrs {
		names = append(names, n)
	}
	sort.Strings(names)
	bh := imgui.FrameHeightWithSpacing() + 8
	flags := imgui.TableFlagsBorders | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY | imgui.TableFlagsResizable
	if imgui.BeginTableV("##gattrs", 2, flags, imgui.Vec2{X: -1, Y: imgui.ContentRegionAvail().Y - bh}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthFixed, px(100), 0)
		imgui.TableSetupColumnV("Value", imgui.TableColumnFlagsWidthStretch, 1, 1)
		imgui.TableHeadersRow()
		for _, n := range names {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(n+"##ga", gd.sel == n, imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
				gd.sel = n
				if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
					gd.edit = &globalAttrEdit{name: n, orig: n, value: gd.attrs[n], focus: true}
				}
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(strings.ReplaceAll(gd.attrs[n], "%", "%%"))
		}
		imgui.EndTable()
	}
	bw := px(78)
	sp := imgui.CurrentStyle().ItemSpacing().X
	imgui.SetCursorPosX(imgui.WindowWidth() - 5*bw - 4*sp - imgui.CurrentStyle().WindowPadding().X)
	done := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) {
		d.applyGlobalAttributes(gd)
		done = true
	}
	imgui.SameLine()
	if dialogButton("New", imgui.Vec2{X: bw, Y: 0}) {
		gd.edit = &globalAttrEdit{isNew: true, focus: true}
	}
	imgui.SameLine()
	imgui.BeginDisabledV(gd.sel == "")
	if dialogButton("Change", imgui.Vec2{X: bw, Y: 0}) {
		gd.edit = &globalAttrEdit{name: gd.sel, orig: gd.sel, value: gd.attrs[gd.sel], focus: true}
	}
	imgui.SameLine()
	if dialogButton("Del", imgui.Vec2{X: bw, Y: 0}) {
		delete(gd.attrs, gd.sel)
		gd.sel = ""
	}
	imgui.EndDisabled()
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || gd.edit == nil && escPressed() {
		done = true
	}
	if gd.edit != nil {
		gd.drawEdit()
	}
	if done {
		imgui.CloseCurrentPopup()
		d.globalAttrDlg = nil
	}
	imgui.EndPopup()
}

// drawEdit draws "New attribute" or "Change attribute" over the list.
func (gd *globalAttrDialog) drawEdit() {
	ge := gd.edit
	title := "Change attribute"
	if ge.isNew {
		title = "New attribute"
	}
	if !ge.opened {
		imgui.OpenPopupStr(title)
		ge.opened = true
	}
	if !beginModal(title, nil, imgui.WindowFlagsAlwaysAutoResize) {
		gd.edit = nil
		return
	}
	field := func(label string, v *string, enabled, focus bool) bool {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(label)
		imgui.SameLineV(px(56), 0)
		imgui.SetNextItemWidth(px(140))
		if focus {
			imgui.SetKeyboardFocusHere()
		}
		imgui.BeginDisabledV(!enabled)
		enter := imgui.InputTextWithHint("##"+label, "", v, imgui.InputTextFlagsEnterReturnsTrue, nil)
		imgui.EndDisabled()
		noteField("field:"+label, *v)
		return enter
	}
	e1 := field("Name", &ge.name, true, ge.focus && ge.isNew)
	e2 := field("Value", &ge.value, true, ge.focus && !ge.isNew)
	ge.focus = false
	done := false
	name := strings.ToUpper(strings.TrimSpace(ge.name))
	if (dialogButton("OK", imgui.Vec2{X: px(80), Y: 0}) || e1 || e2) && name != "" {
		if ge.orig != "" && ge.orig != name {
			delete(gd.attrs, ge.orig) // renamed
		}
		gd.attrs[name] = ge.value
		gd.sel = name
		done = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: px(80), Y: 0}) || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		gd.edit = nil
	}
	imgui.EndPopup()
}

// applyGlobalAttributes runs the ATTRIBUTE * commands for the changes, as
// one undo step.
func (d *drawingTab) applyGlobalAttributes(gd *globalAttrDialog) {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	var cmds []string
	for n := range gd.orig {
		if _, ok := gd.attrs[n]; !ok {
			cmds = append(cmds, "ATTRIBUTE * "+q(n)+" DELETE;")
		}
	}
	for n, v := range gd.attrs {
		if o, ok := gd.orig[n]; !ok || o != v {
			cmds = append(cmds, "ATTRIBUTE * "+q(n)+" "+q(v)+";")
		}
	}
	sort.Strings(cmds)
	if len(cmds) > 0 {
		d.exec(strings.Join(cmds, " "))
	}
}

// moduleSelect is Eagle's "Select" dialog of MODULE without a name: the
// schematic's modules, "New:" for a new one and "Prefix:" for the
// instance names; OK starts placing it.
type moduleSelect struct {
	opened           bool
	sel, newName, pf string
}

const moduleSelectTitle = "Select"

func (d *drawingTab) openModuleSelect() {
	if d.ed.Kind == editor.Schematic {
		d.moduleDlg = &moduleSelect{}
	}
}

func (d *drawingTab) drawModuleSelect() {
	ms := d.moduleDlg
	if ms == nil {
		return
	}
	if !ms.opened {
		imgui.OpenPopupStr(moduleSelectTitle)
		ms.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(320, 400), imgui.CondAppearing)
	if !beginModal(moduleSelectTitle, nil, 0) {
		d.moduleDlg = nil
		return
	}
	var names []string
	if s := d.ed.File.Drawing.Schematic; s != nil && s.Modules != nil {
		for _, m := range s.Modules.Modules {
			names = append(names, m.Name)
		}
	}
	sort.Strings(names)
	bh := imgui.FrameHeightWithSpacing() + 8
	listH := imgui.ContentRegionAvail().Y - bh - 2*imgui.FrameHeightWithSpacing()
	flags := imgui.TableFlagsBorders | imgui.TableFlagsScrollY
	if imgui.BeginTableV("##modules", 1, flags, imgui.Vec2{X: -1, Y: listH}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumn("Module")
		imgui.TableHeadersRow()
		for _, n := range names {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(n+"##mod", ms.sel == n, 0, imgui.Vec2{}) {
				ms.sel, ms.newName = n, ""
			}
		}
		imgui.EndTable()
	}
	row := func(label string, v *string, enabled bool) {
		imgui.AlignTextToFramePadding()
		imgui.BeginDisabledV(!enabled)
		imgui.TextUnformatted(label)
		imgui.SameLineV(px(60), 0)
		imgui.SetNextItemWidth(-1)
		imgui.InputTextWithHint("##"+label, "", v, 0, nil)
		noteField("field:"+strings.TrimSuffix(label, ":"), *v)
		imgui.EndDisabled()
	}
	row("New:", &ms.newName, true)
	if ms.newName != "" {
		ms.sel = ""
	}
	name := strings.TrimSpace(ms.newName)
	if name == "" {
		name = ms.sel
	}
	// Eagle enables Prefix: once a module is chosen or named.
	row("Prefix:", &ms.pf, name != "")
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	done := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) && name != "" {
		q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
		cmd := "MODULE " + q(name)
		if p := strings.TrimSpace(ms.pf); p != "" {
			cmd += " " + q(p)
		}
		d.moduleDlg = nil
		d.startCommand(cmd)
		done = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		d.moduleDlg = nil
	}
	imgui.EndPopup()
}
