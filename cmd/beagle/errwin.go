package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// errorWindow lists the messages of ERC or DRC. Selecting a message marks
// it in the drawing; double-clicking centers the view on it. DRC errors
// can be approved (stored in the board).
type errorWindow struct {
	open     bool
	selected int
	centered bool
	group    string // a selected group of DRC errors ("0|Clearance", "1|Airwire": approved, type) or ERC messages ("sev1", "approved")
	// approvedOpen: ERC's Approved group is open.
	approvedOpen bool
	openTo       map[string]bool
}

// ShowErrors opens the error browser (editor.ErrorsUI).
func (d *drawingTab) ShowErrors(e *editor.Editor) {
	if d.errWin == nil {
		d.errWin = &errorWindow{selected: -1}
	}
	d.errWin.open = true
}

func (w *errorWindow) draw(d *drawingTab) {
	if !w.open {
		return
	}
	if d.ed.Kind == editor.Board {
		w.drawDRC(d)
		return
	}
	w.drawERC(d)
}

// errorsWindowPos places the ERC or DRC Errors window as Eagle's: left of
// the editor's window, their frames touching, in the middle of its height;
// opened again, where it was (Eagle keeps the window, hidden).
func errorsWindowPos(d *drawingTab) {
	if vp := d.a.viewports[tab(d)]; vp != nil {
		imgui.SetNextWindowPosV(imgui.Vec2{X: vp.Pos().X - 2*dialogFrameSide(), Y: vp.Center().Y}, imgui.CondOnce,
			imgui.Vec2{X: 1, Y: 0.5})
	}
}

// drawERC is the ERC Errors window, as Eagle's
// (tools/refharness/uisteps/ercapprove.py): a tree with the consistency
// messages, then Errors (n) and Warnings (n) holding their messages that
// are not approved, sorted, with the sheet and module, and Approved (n)
// (closed at first) with the approved ones; a Centered box, Clear all and
// Approve: "Approve" or "Disapprove" for a message, "Approve all" for
// Errors or Warnings, "Disapprove all" for Approved (off while it is
// closed), off for anything else.
func (w *errorWindow) drawERC(d *drawingTab) {
	imgui.SetNextWindowSizeV(dialogSize(565, 447), imgui.CondFirstUseEver)
	errorsWindowPos(d)
	imgui.SetNextWindowClass(dialogClass())
	if imgui.BeginV("ERC Errors###errors"+fmt.Sprintf("%p", d), &w.open, imgui.WindowFlagsNoCollapse|dialogWindowFlags()) {
		shownDialogs["ERC Errors"] = shownDialog{imgui.WindowViewport(), imgui.FrameCount()}
		keepOnScreen("ERC Errors")
		m := dialogSize(179, 205) // Eagle's smallest
		noteDialogWindow(d.a.viewports[tab(d)], false, m.X, m.Y)
		if escPressed() {
			w.open = false
		}
		msgs := d.ed.Errors()
		if w.selected >= len(msgs) {
			w.selected = -1
		}
		foot := 2*imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
		// An outer frame and no grid in the body, as Eagle's lists.
		flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY | imgui.TableFlagsResizable
		if imgui.BeginTableV("##ercerrors", 3, flags, imgui.Vec2{X: 0, Y: -foot}, 0) {
			imgui.TableSetupScrollFreeze(0, 1)
			imgui.TableSetupColumnV("Type", imgui.TableColumnFlagsWidthStretch, 0, 0)
			imgui.TableSetupColumnV("Sheet", imgui.TableColumnFlagsWidthFixed, px(40), 0)
			imgui.TableSetupColumnV("Module", imgui.TableColumnFlagsWidthFixed, px(50), 0)
			imgui.TableHeadersRow()
			if !d.ed.BoardLoaded() {
				imgui.TableNextRow()
				imgui.TableNextColumn()
				if boldTreeNode("Consistency not checked (no board loaded)", imgui.TreeNodeFlagsLeaf|imgui.TreeNodeFlagsSpanAllColumns) {
					imgui.TreePop()
				}
			}
			for i, m := range msgs {
				if m.Severity == editor.SevConsistency {
					imgui.TableNextRow()
					imgui.TableNextColumn()
					if boldTreeNode(fmt.Sprintf("%s##c%d", m.Text, i), imgui.TreeNodeFlagsLeaf|imgui.TreeNodeFlagsSpanAllColumns) {
						imgui.TreePop()
					}
				}
			}
			for _, sev := range []editor.Severity{editor.SevError, editor.SevWarning} {
				w.ercGroup(d, msgs, sev, false)
			}
			w.approvedOpen = w.ercGroup(d, msgs, 0, true)
			imgui.EndTable()
		}
		checkbox("Centered", &w.centered)
		bw := imgui.ContentRegionAvail().X * 0.5
		imgui.SameLineV(imgui.WindowWidth()-bw-imgui.CurrentStyle().WindowPadding().X, 0)
		if dialogButton("Clear all", imgui.Vec2{X: bw, Y: 0}) {
			d.exec("ERRORS CLEAR;")
			w.selected = -1
		}
		imgui.SetCursorPosX(imgui.WindowWidth() - bw - imgui.CurrentStyle().WindowPadding().X)
		label, targets, approve := w.ercTargets(msgs)
		imgui.BeginDisabledV(len(targets) == 0)
		if dialogButton(label+"###approve", imgui.Vec2{X: bw, Y: 0}) {
			for _, i := range targets {
				d.ed.Approve(i, approve)
			}
			w.selected, w.group = -1, ""
		}
		imgui.EndDisabled()
	}
	imgui.End()
}

// ercTargets is the Approve button's label, the messages it applies to and
// whether it approves them (or takes the approval back).
func (w *errorWindow) ercTargets(msgs []editor.Message) (string, []int, bool) {
	if w.selected >= 0 && w.selected < len(msgs) {
		m := msgs[w.selected]
		if m.Sig == "" {
			return "Approve", nil, true
		}
		if m.Approved {
			return "Disapprove", []int{w.selected}, false
		}
		return "Approve", []int{w.selected}, true
	}
	var out []int
	switch w.group {
	case "approved":
		if w.approvedOpen {
			for i, m := range msgs {
				if m.Approved {
					out = append(out, i)
				}
			}
		}
		return "Disapprove all", out, false
	case "sev" + fmt.Sprint(int(editor.SevError)), "sev" + fmt.Sprint(int(editor.SevWarning)):
		for i, m := range msgs {
			if "sev"+fmt.Sprint(int(m.Severity)) == w.group && !m.Approved && m.Sig != "" {
				out = append(out, i)
			}
		}
		return "Approve all", out, true
	}
	return "Approve", nil, true
}

// ercGroup draws Errors (n) or Warnings (n) with their messages that are
// not approved, or (approved) Approved (n) with the approved ones, sorted
// by text, each with its sheet and module. It reports whether the group
// is open.
func (w *errorWindow) ercGroup(d *drawingTab, msgs []editor.Message, sev editor.Severity, approved bool) bool {
	var ids []int
	for i, m := range msgs {
		if m.Severity == editor.SevConsistency || m.Approved != approved {
			continue
		}
		if approved || m.Severity == sev {
			ids = append(ids, i)
		}
	}
	if approved && len(ids) == 0 {
		return false
	}
	sort.SliceStable(ids, func(a, b int) bool { return msgs[ids[a]].Text < msgs[ids[b]].Text })
	imgui.TableNextRow()
	imgui.TableNextColumn()
	key, title, nf := fmt.Sprintf("sev%d", sev), fmt.Sprintf("%ss", sev), imgui.TreeNodeFlagsDefaultOpen
	if approved {
		key, title, nf = "approved", "Approved", 0 // Eagle's starts closed
	}
	nf |= imgui.TreeNodeFlagsSpanAllColumns | imgui.TreeNodeFlagsOpenOnArrow | imgui.TreeNodeFlagsOpenOnDoubleClick
	if w.group == key {
		nf |= imgui.TreeNodeFlagsSelected
	}
	open := boldTreeNode(fmt.Sprintf("%s (%d)##%s", title, len(ids), key), nf)
	if imgui.IsItemClicked() {
		w.group, w.selected = key, -1
	}
	if !open {
		return false
	}
	for _, i := range ids {
		m := msgs[i]
		imgui.TableNextRow()
		imgui.TableNextColumn()
		imgui.Indent()
		severityIcon(m.Severity)
		imgui.SameLine()
		if selectableV(fmt.Sprintf("%s##e%d", m.Text, i), w.selected == i,
			imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
			w.selected, w.group = i, ""
			if w.centered || imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
				d.gotoMessage(m)
			}
		}
		imgui.Unindent()
		imgui.TableNextColumn()
		boldText(fmt.Sprint(m.Sheet + 1)) // bold in Eagle's list
		imgui.TableNextColumn()
		imgui.TextUnformatted(m.Module)
	}
	imgui.TreePop()
	return true
}

// severityIcon is a small triangle before an error (red) or warning
// (yellow) in the ERC list: Beagle's own drawing.
func severityIcon(sev editor.Severity) {
	h := imgui.TextLineHeight()
	p := imgui.CursorScreenPos()
	c := imgui.Vec4{X: 0.98, Y: 0.78, Z: 0.15, W: 1}
	if sev == editor.SevError {
		c = imgui.Vec4{X: 0.85, Y: 0.2, Z: 0.18, W: 1}
	}
	dl := imgui.WindowDrawList()
	dl.AddTriangleFilled(imgui.Vec2{X: p.X + h/2, Y: p.Y + 1}, imgui.Vec2{X: p.X + h - 1, Y: p.Y + h - 1},
		imgui.Vec2{X: p.X + 1, Y: p.Y + h - 1}, imgui.ColorU32Vec4(c))
	white := imgui.ColorU32Vec4(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	if sev == editor.SevWarning {
		white = imgui.ColorU32Vec4(imgui.Vec4{X: 0.15, Y: 0.15, Z: 0.15, W: 1})
	}
	dl.AddRectFilled(imgui.Vec2{X: p.X + h/2 - 1, Y: p.Y + h*0.35}, imgui.Vec2{X: p.X + h/2 + 1, Y: p.Y + h*0.68}, white)
	dl.AddRectFilled(imgui.Vec2{X: p.X + h/2 - 1, Y: p.Y + h*0.75}, imgui.Vec2{X: p.X + h/2 + 1, Y: p.Y + h*0.85}, white)
	imgui.Dummy(imgui.Vec2{X: h, Y: h})
}

// gotoMessage shows a message's sheet (in its module, for messages of a
// hierarchical schematic's modules) and centers the view on it.
func (d *drawingTab) gotoMessage(m editor.Message) {
	if d.ed.Kind == editor.Schematic && !onMessageSheet(d.ed, m) {
		if m.Module != "" {
			d.exec(fmt.Sprintf("EDIT '%s.m%d';", m.Module, m.Sheet+1))
		} else {
			d.exec(fmt.Sprintf("EDIT .s%d;", m.Sheet+1))
		}
	}
	d.Window("", []float64{m.At.X, m.At.Y})
}

// onMessageSheet reports whether the editor shows the sheet (and module)
// a message is on.
func onMessageSheet(e *editor.Editor, m editor.Message) bool {
	return m.Sheet == e.Sheet && strings.EqualFold(m.Module, e.Module())
}

// errorMarks draws the messages that are not processed or approved: DRC
// errors as the outline of their area, others as a square marker.
func (d *drawingTab) errorMarks(dl *imgui.DrawList) {
	win := d.errWin != nil && d.errWin.open
	if !win && !d.liveMarks {
		return
	}
	col := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.95, Y: 0.1, Z: 0.1, W: 1})
	for i, m := range d.ed.Errors() {
		sel := win && i == d.errWin.selected
		if m.Severity == editor.SevConsistency || ((m.Processed || m.Approved) && !sel) {
			continue
		}
		if !win && m.Kind == "Airwire" {
			continue // Live DRC marks violations, not what is left to route (Eagle)
		}
		if d.ed.Kind == editor.Schematic && !onMessageSheet(d.ed, m) {
			continue
		}
		s := d.toScreen(m.At)
		if sel {
			dl.AddLineArgs(imgui.Vec2{X: d.origin.X, Y: d.origin.Y}, s, col, 1)
		}
		if len(m.Area) > 0 {
			thick := float32(1.5)
			if sel {
				thick = 3
			}
			for _, c := range m.Area {
				for k := range c {
					a, b := d.toScreen(c[k]), d.toScreen(c[(k+1)%len(c)])
					dl.AddLineArgs(a, b, col, thick)
				}
			}
			// Tiny areas get a marker so they can be found.
			b := m.Area.Bounds()
			if p0, p1 := d.toScreen(b.Min), d.toScreen(b.Max); abs32(p1.X-p0.X) > 8 || abs32(p1.Y-p0.Y) > 8 {
				continue
			}
		}
		r := float32(6)
		if sel {
			r = 10
		}
		dl.AddRectV(imgui.Vec2{X: s.X - r, Y: s.Y - r}, imgui.Vec2{X: s.X + r, Y: s.Y + r}, col, 0, 2, 0)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// drawDRC is the DRC Errors window, as Eagle's: a
// tree of Errors (n) and Approved (n), each with a group per error
// type ("Clearance (2)") holding the errors (description and layer); a
// Centered box, Clear all, and Approve (Disapprove for approved ones; a
// selected group is approved as a whole).
func (w *errorWindow) drawDRC(d *drawingTab) {
	imgui.SetNextWindowSizeV(dialogSize(424, 447), imgui.CondFirstUseEver)
	errorsWindowPos(d)
	imgui.SetNextWindowClass(dialogClass())
	if imgui.BeginV("DRC Errors###errors"+fmt.Sprintf("%p", d), &w.open, imgui.WindowFlagsNoCollapse|dialogWindowFlags()) {
		shownDialogs["DRC Errors"] = shownDialog{imgui.WindowViewport(), imgui.FrameCount()}
		keepOnScreen("DRC Errors")
		noteDialogWindow(d.a.viewports[tab(d)], false, 0, 0)
		if escPressed() {
			w.open = false
		}
		// Right and Left open and close the selected group (as in Eagle).
		if w.group != "" && imgui.IsWindowFocusedV(imgui.FocusedFlagsRootAndChildWindows) {
			if w.openTo == nil {
				w.openTo = map[string]bool{}
			}
			if imgui.IsKeyPressedBool(imgui.KeyRightArrow) {
				w.openTo[w.group] = true
			} else if imgui.IsKeyPressedBool(imgui.KeyLeftArrow) {
				w.openTo[w.group] = false
			}
		}
		msgs := d.ed.Errors()
		if w.selected >= len(msgs) {
			w.selected = -1
		}
		foot := 2*imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
		// An outer frame and no grid in the body, as Eagle's lists.
		flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY | imgui.TableFlagsResizable
		if imgui.BeginTableV("##drcerrors", 2, flags, imgui.Vec2{X: 0, Y: -foot}, 0) {
			imgui.TableSetupScrollFreeze(0, 1)
			imgui.TableSetupColumnV("Type", imgui.TableColumnFlagsWidthStretch, 0, 0)
			imgui.TableSetupColumnV("Layer", imgui.TableColumnFlagsWidthFixed, px(40), 0)
			imgui.TableHeadersRow()
			for _, approved := range []bool{false, true} {
				w.drcGroup(d, msgs, approved)
			}
			imgui.EndTable()
		}
		checkbox("Centered", &w.centered)
		bw := imgui.ContentRegionAvail().X * 0.5
		imgui.SameLineV(imgui.WindowWidth()-bw-imgui.CurrentStyle().WindowPadding().X, 0)
		if dialogButton("Clear all", imgui.Vec2{X: bw, Y: 0}) {
			d.exec("ERRORS CLEAR;")
			w.selected, w.group = -1, ""
		}
		approved, targets := w.drcTargets(msgs)
		label := "Approve"
		if approved {
			label = "Disapprove"
		}
		imgui.SetCursorPosX(imgui.WindowWidth() - bw - imgui.CurrentStyle().WindowPadding().X)
		imgui.BeginDisabledV(len(targets) == 0)
		if dialogButton(label+"###approve", imgui.Vec2{X: bw, Y: 0}) {
			for _, i := range targets {
				d.ed.Approve(i, !approved)
			}
			w.selected, w.group = -1, ""
		}
		imgui.EndDisabled()
	}
	imgui.End()
}

// drcGroup draws Errors (n) or Approved (n) with a group per error type.
func (w *errorWindow) drcGroup(d *drawingTab, msgs []editor.Message, approved bool) {
	var kinds []string
	byKind := map[string][]int{}
	n := 0
	for i, m := range msgs {
		if m.Approved != approved {
			continue
		}
		n++
		k := m.Kind
		if k == "" {
			k = m.Text
		}
		if _, ok := byKind[k]; !ok {
			kinds = append(kinds, k)
		}
		byKind[k] = append(byKind[k], i)
	}
	sort.Strings(kinds) // the Type column is sorted (Eagle)
	title := "Errors"
	if approved {
		title = "Approved"
	}
	imgui.TableNextRow()
	imgui.TableNextColumn()
	open := boldTreeNode(fmt.Sprintf("%s (%d)##top%v", title, n, approved), imgui.TreeNodeFlagsDefaultOpen|imgui.TreeNodeFlagsSpanAllColumns)
	if !open {
		return
	}
	for _, k := range kinds {
		ids := byKind[k]
		key := fmt.Sprintf("%v|%s", approved, k)
		imgui.TableNextRow()
		imgui.TableNextColumn()
		nf := imgui.TreeNodeFlagsSpanAllColumns | imgui.TreeNodeFlagsOpenOnArrow | imgui.TreeNodeFlagsOpenOnDoubleClick
		if w.group == key {
			nf |= imgui.TreeNodeFlagsSelected
		}
		if v, ok := w.openTo[key]; ok {
			imgui.SetNextItemOpenV(v, imgui.CondAlways)
			delete(w.openTo, key)
		}
		gopen := treeNodeEx(fmt.Sprintf("%s (%d)##%s", k, len(ids), key), nf)
		if imgui.IsItemClicked() {
			w.group, w.selected = key, -1
		}
		if !gopen {
			continue
		}
		for _, i := range ids {
			m := msgs[i]
			imgui.TableNextRow()
			imgui.TableNextColumn()
			imgui.Indent()
			desc := m.Desc
			if desc == "" {
				desc = m.Text
			}
			if selectableV(fmt.Sprintf("%s##e%d", desc, i), w.selected == i,
				imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
				w.selected, w.group = i, ""
				if w.centered || imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
					d.gotoMessage(m)
				}
			}
			imgui.Unindent()
			imgui.TableNextColumn()
			if m.Layer != 0 {
				imgui.Text(fmt.Sprint(m.Layer))
			}
		}
		imgui.TreePop()
	}
	imgui.TreePop()
}

// drcTargets are the errors Approve applies to: the selected one, or those
// of the selected group; approved tells whether they are approved ones.
func (w *errorWindow) drcTargets(msgs []editor.Message) (approved bool, out []int) {
	if w.selected >= 0 && w.selected < len(msgs) {
		return msgs[w.selected].Approved, []int{w.selected}
	}
	if w.group == "" {
		return false, nil
	}
	ap, kind, _ := strings.Cut(w.group, "|")
	approved = ap == "true"
	for i, m := range msgs {
		k := m.Kind
		if k == "" {
			k = m.Text
		}
		if m.Approved == approved && k == kind {
			out = append(out, i)
		}
	}
	return approved, out
}
