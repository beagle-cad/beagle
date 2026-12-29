package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"
)

// undoDialog is Eagle's Undo/Redo list (Edit > Undo/Redo list...), as in
// Eagle 9.6.1: the operations that can be undone (oldest first,
// "Move (13s ago)"), a marker row ("^  Undo", "^  Undo    v  Redo",
// "v  Redo"), then those that can be redone. Undo and Redo apply at once
// and move the marker; the one pressed last becomes the default (Enter).
// OK keeps the result, Cancel goes back to where the dialog opened.
type undoDialog struct {
	opened  bool
	start   int    // operations undoable when it opened
	deflt   string // the default button: "OK", "Undo" or "Redo"
	opening time.Time
}

const undoTitle = "Undo/Redo"

func (d *drawingTab) openUndoList() {
	u, _ := d.ed.History()
	d.undoDlg = &undoDialog{start: len(u), deflt: "OK", opening: time.Now()}
}

func (d *drawingTab) drawUndoList() {
	ud := d.undoDlg
	if ud == nil {
		return
	}
	if !ud.opened {
		imgui.OpenPopupStr(undoTitle)
		ud.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(294, 329), imgui.CondAppearing)
	if !beginModal(undoTitle, nil, 0) {
		d.undoDlg = nil
		return
	}
	undo, redo := d.ed.History()
	now := time.Now()
	row := func(s step) string { return fmt.Sprintf("%s (%s ago)", s.label(), ago(now.Sub(s.At))) }
	bh := 2*imgui.FrameHeightWithSpacing() + 8
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.BeginChildStrV("##steps", imgui.Vec2{X: -1, Y: imgui.ContentRegionAvail().Y - bh}, imgui.ChildFlagsBorders, 0)
	// A click on a row moves the marker to it: on one that can be undone,
	// that step and the later ones are undone; on one that can be redone,
	// the steps up to it are redone.
	clicks := 0
	for i, s := range undo {
		if stepRow(row(step(s)), fmt.Sprintf("u%d", i), false) {
			clicks = -(len(undo) - i)
		}
	}
	marker := ""
	switch {
	case len(undo) > 0 && len(redo) > 0:
		marker = "^  Undo    v  Redo"
	case len(undo) > 0:
		marker = "^  Undo"
	case len(redo) > 0:
		marker = "v  Redo"
	}
	stepRow(marker, "marker", true)
	for i, s := range redo {
		if stepRow(row(step(s)), fmt.Sprintf("r%d", i), false) {
			clicks = i + 1
		}
	}
	imgui.EndChild()
	if clicks != 0 {
		ud.deflt = "OK" // Eagle: OK is the default again
	}
	for ; clicks < 0 && d.ed.Undo(); clicks++ {
	}
	for ; clicks > 0 && d.ed.Redo(); clicks-- {
	}
	imgui.PopStyleColor()
	half := (imgui.ContentRegionAvail().X - imgui.CurrentStyle().ItemSpacing().X) / 2
	enter := imgui.IsKeyPressedBool(imgui.KeyEnter) || imgui.IsKeyPressedBool(imgui.KeyKeypadEnter)
	imgui.BeginDisabledV(len(undo) == 0)
	if arrowButton("Undo", "UNDO", half) || (enter && ud.deflt == "Undo" && len(undo) > 0) {
		d.ed.Undo()
		ud.deflt = "Undo"
		enter = false
	}
	imgui.EndDisabled()
	imgui.SameLine()
	imgui.BeginDisabledV(len(redo) == 0)
	if arrowButton("Redo", "REDO", half) || (enter && ud.deflt == "Redo" && len(redo) > 0) {
		d.ed.Redo()
		ud.deflt = "Redo"
		enter = false
	}
	imgui.EndDisabled()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	done := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || (enter && ud.deflt == "OK") {
		done = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		// Back to where the dialog opened.
		for n := len(undo); n < ud.start && d.ed.Redo(); n++ {
		}
		for n := len(undo); n > ud.start && d.ed.Undo(); n-- {
		}
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		d.undoDlg = nil
	}
	imgui.EndPopup()
}

// step is an editor history step with its label.
type step struct {
	Command string
	At      time.Time
}

// label is the command as Eagle names the step ("Move").
func (s step) label() string {
	c := strings.ToLower(s.Command)
	if c == "" {
		return "Change"
	}
	return strings.ToUpper(c[:1]) + c[1:]
}

// ago is how long ago a step was, as Eagle writes it: "78s", then whole
// minutes ("2m" at 140 seconds). Where exactly Eagle goes from seconds to
// minutes and from minutes to hours is not known; Beagle does at two of
// the larger unit.
func ago(d time.Duration) string {
	switch s := int(d.Seconds()); {
	case s < 120:
		return fmt.Sprintf("%ds", s)
	case s < 120*60:
		return fmt.Sprintf("%dm", s/60)
	default:
		return fmt.Sprintf("%dh", s/3600)
	}
}

// stepRow is a row of the list: a small drawing glyph, then the text. The
// marker row is shown as Eagle's, white on a strong blue.
func stepRow(text, id string, marker bool) bool {
	ok := imgui.SelectableBoolV("##"+id, false, 0, imgui.Vec2{X: 0, Y: imgui.TextLineHeight()})
	max := imgui.ItemRectMax()
	min := imgui.ItemRectMin()
	dl := imgui.WindowDrawList()
	ink := imgui.ColorU32Vec4(imgui.Vec4{X: 0.1, Y: 0.1, Z: 0.1, W: 1})
	if marker {
		dl.AddRectFilled(min, max, imgui.ColorU32Vec4(imgui.Vec4{X: 0, Y: 0.47, Z: 0.84, W: 1}))
		ink = imgui.ColorU32Vec4(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	} else {
		// A page with a folded corner and two lines of copper.
		h := max.Y - min.Y
		x0, y0 := min.X+3, min.Y+2
		w, hh := h*0.75, h-4
		page := imgui.ColorU32Vec4(imgui.Vec4{X: 0.35, Y: 0.45, Z: 0.35, W: 1})
		dl.AddRect(imgui.Vec2{X: x0, Y: y0}, imgui.Vec2{X: x0 + w, Y: y0 + hh}, page)
		dl.AddLineArgs(imgui.Vec2{X: x0 + 3, Y: y0 + hh*0.4}, imgui.Vec2{X: x0 + w - 3, Y: y0 + hh*0.4}, page, 1)
		dl.AddLineArgs(imgui.Vec2{X: x0 + 3, Y: y0 + hh*0.7}, imgui.Vec2{X: x0 + w - 3, Y: y0 + hh*0.7}, page, 1)
	}
	dl.AddTextVec2(imgui.Vec2{X: min.X + px(22), Y: min.Y}, ink, text)
	noteShown("item:"+text, min, max, marker)
	return ok
}

// arrowButton is a dialog button with one of Beagle's icons left of its
// label (Eagle's Undo and Redo have arrows).
func arrowButton(label, icon string, width float32) bool {
	ok := imgui.ButtonV("      "+label+"##"+label, imgui.Vec2{X: width, Y: 0})
	noteButton("dlg:"+label, imgui.ItemRectMin(), imgui.ItemRectMax())
	min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
	tw := imgui.CalcTextSize("      " + label).X
	x := min.X + (max.X-min.X-tw)/2
	s := max.Y - min.Y
	col := imgui.ColorU32Col(imgui.ColText) // dimmed while disabled
	drawIcon(imgui.WindowDrawList(), icon, imgui.Vec2{X: x - 4, Y: min.Y}, imgui.Vec2{X: x - 4 + s, Y: max.Y}, col)
	return ok
}
