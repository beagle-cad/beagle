package main

import (
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"
)

// descDialog is Eagle's "Description of <name>" dialog (Edit >
// Description..., DESCRIPTION without text): a preview of the description
// (its bold headline and text) above the HTML source, and OK, Undo, Redo,
// Cancel.
type descDialog struct {
	opened bool
	focus  bool
	top    bool // DESCRIPTION *
	title  string
	text   string
	undo   []string // earlier texts, for Undo
	redo   []string
	// save takes the text on OK (a drawing's DESCRIPTION, a folder's
	// DESCRIPTION file).
	save func(text string)
}

// openDescription opens the dialog for DESCRIPTION [*] without a text.
func (d *drawingTab) openDescription(text string) {
	t := lastStatement(text)
	if t != "DESCRIPTION" && t != "DESCRIPTION *" {
		return
	}
	top := t == "DESCRIPTION *"
	cur, of, ok := d.ed.Description(top)
	if !ok {
		return
	}
	d.info = "" // the dialog, not the text in an information box
	d.descDlg = &descDialog{title: "Description of " + of, text: cur, top: top, focus: true}
	d.descDlg.save = func(text string) {
		cmd := "DESCRIPTION "
		if top {
			cmd += "* "
		}
		d.exec(cmd + "'" + strings.ReplaceAll(text, "'", "''") + "';")
	}
}

func (d *drawingTab) drawDescription() {
	if d.descDlg != nil && d.descDlg.draw() {
		d.descDlg = nil
	}
}

// draw shows the dialog; true once it is closed.
func (dd *descDialog) draw() bool {
	if !dd.opened {
		imgui.OpenPopupStr(dd.title)
		dd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(595, 418), imgui.CondAppearing)
	if !beginModal(dd.title, nil, 0) {
		return true
	}
	bh := imgui.FrameHeightWithSpacing() + 8
	avail := imgui.ContentRegionAvail()
	paneH := (avail.Y - bh - imgui.TextLineHeightWithSpacing()) / 2
	imgui.TextUnformatted("Headline:")
	// The preview: the headline in bold, then the text.
	// Eagle's preview is white, as its text fields.
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.BeginChildStrV("##preview", imgui.Vec2{X: -1, Y: paneH}, imgui.ChildFlagsBorders, 0)
	head, body := descriptionText(dd.text)
	if head == "" && body == "" {
		imgui.TextDisabled("<Here you will see a preview of your description.>")
	} else {
		if head != "" {
			boldText(head) // Eagle's: bold, on one line
		}
		if body != "" {
			imgui.TextWrapped(strings.ReplaceAll(body, "%", "%%"))
		}
	}
	imgui.EndChild()
	imgui.PopStyleColor()
	if dd.focus {
		imgui.SetKeyboardFocusHere()
		dd.focus = false
	}
	before := dd.text
	if imgui.InputTextMultiline("##source", &dd.text, imgui.Vec2{X: -1, Y: paneH}, 0, nil) && dd.text != before {
		dd.undo = append(dd.undo, before)
		dd.redo = nil
	}
	noteField("field:Description", dd.text)
	imgui.Spacing()
	bw := px(80)
	sp := imgui.CurrentStyle().ItemSpacing().X
	imgui.SetCursorPosX(imgui.WindowWidth() - 4*bw - 3*sp - imgui.CurrentStyle().WindowPadding().X)
	done := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) {
		dd.save(dd.text)
		done = true
	}
	imgui.SameLine()
	imgui.BeginDisabledV(len(dd.undo) == 0)
	if dialogButton("Undo", imgui.Vec2{X: bw, Y: 0}) {
		dd.redo = append(dd.redo, dd.text)
		dd.text = dd.undo[len(dd.undo)-1]
		dd.undo = dd.undo[:len(dd.undo)-1]
	}
	imgui.EndDisabled()
	imgui.SameLine()
	imgui.BeginDisabledV(len(dd.redo) == 0)
	if dialogButton("Redo", imgui.Vec2{X: bw, Y: 0}) {
		dd.undo = append(dd.undo, dd.text)
		dd.text = dd.redo[len(dd.redo)-1]
		dd.redo = dd.redo[:len(dd.redo)-1]
	}
	imgui.EndDisabled()
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
	return done
}
