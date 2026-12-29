package main

import (
	"strconv"
	"strings"

	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// Eagle's Breakout Pins dialog (NETBREAKOUT) and Breakout Bus dialog
// (BREAKOUTSEL, BREAKOUTSNG): Pin names / Unique / Custom Label (Auto-increment
// numeric suffix), Min. Wire Length (# Grid Units), Ok, Cancel; and
// Available and Selected lists with >, <, >>, <<, Ok, Cancel.

type netBreakoutDialog struct {
	opened   bool
	naming   int // 0 pin names, 1 unique, 2 custom label (Eagle's default)
	label    string
	autoIncr bool
	useLen   bool
	length   string
	err      string
	done     func(editor.NetBreakoutOptions) error
}

// AskNetBreakout opens the Breakout Pins dialog (editor.NetBreakoutAsker).
func (d *drawingTab) AskNetBreakout(done func(editor.NetBreakoutOptions) error) {
	d.netBreakoutDlg = &netBreakoutDialog{naming: 2, done: done}
}

// PromptNetBreakout is AskNetBreakout for the context menu's All Pins.
func (d *drawingTab) PromptNetBreakout(done func(editor.NetBreakoutOptions) error) {
	d.AskNetBreakout(done)
}

func (nd *netBreakoutDialog) draw(d *drawingTab) {
	const title = "Breakout Pins"
	if !nd.opened {
		imgui.OpenPopupStr(title)
		nd.opened = true
	}
	imgui.SetNextWindowSizeV(imgui.Vec2{X: dialogSize(389, 0).X}, imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.netBreakoutDlg = nil
		return
	}
	for i, s := range []string{"Pin names (<pin>)", "Unique (<part>_<gate>_<pin>)"} {
		if qtRadio(s, nd.naming == i) {
			nd.naming = i
		}
		noteButton("radio:"+s, imgui.ItemRectMin(), imgui.ItemRectMax())
	}
	if qtRadio("Custom Label", nd.naming == 2) {
		nd.naming = 2
	}
	noteButton("radio:Custom Label", imgui.ItemRectMin(), imgui.ItemRectMax())
	imgui.SameLineV(px(110), -1)
	imgui.SetNextItemWidth(-1)
	imgui.BeginDisabledV(nd.naming != 2)
	imgui.InputTextWithHint("##bolabel", "", &nd.label, 0, nil)
	noteField("field:Custom Label", nd.label)
	imgui.EndDisabled()
	imgui.SetCursorPosX(imgui.WindowWidth() - px(190))
	imgui.BeginDisabledV(nd.naming != 2)
	checkbox("Auto-increment numeric suffix", &nd.autoIncr)
	imgui.EndDisabled()
	imgui.Separator()
	checkbox("Min. Wire Length (# Grid Units)", &nd.useLen)
	imgui.SameLineV(imgui.WindowWidth()-px(126), -1)
	imgui.SetNextItemWidth(-1)
	imgui.BeginDisabledV(!nd.useLen)
	imgui.InputTextWithHint("##bolen", "", &nd.length, 0, nil)
	noteField("field:Min. Wire Length", nd.length)
	imgui.EndDisabled()
	if nd.err != "" {
		imgui.TextWrapped(nd.err)
	}
	bw := px(56)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("Ok", imgui.Vec2{X: bw}) || dialogKey(imgui.KeyEnter) {
		o := editor.NetBreakoutOptions{Naming: []string{"pin", "unique", "label"}[nd.naming], Label: strings.TrimSpace(nd.label),
			AutoIncr: nd.autoIncr && nd.naming == 2}
		nd.err = ""
		if nd.useLen {
			n, err := strconv.Atoi(strings.TrimSpace(nd.length))
			switch {
			case strings.TrimSpace(nd.length) == "":
				nd.err = "Either check the box to use min length or leave the min length field blank"
			case err != nil || n < 3 || n > 50:
				nd.err = "Length of wire must be a whole number between 3 and 50"
			default:
				o.Length = n
			}
		}
		if nd.err == "" && o.Naming == "label" && o.Label == "" {
			nd.err = "Enter a custom label"
		}
		if nd.err == "" {
			done := nd.done
			d.input(func() error { return done(o) })
			close = true
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw}) || escPressed() {
		close = true
		d.ed.Stop()
	}
	if close {
		imgui.CloseCurrentPopup()
		d.netBreakoutDlg = nil
	}
	imgui.EndPopup()
}

type busMembersDialog struct {
	opened  bool
	several bool
	avail   []string
	sel     []string
	pickA   int
	pickS   int
	done    func([]string) error
}

// ChooseBusMembers opens the Breakout Bus dialog (editor.BusMemberChooser).
func (d *drawingTab) ChooseBusMembers(members []string, several bool, done func([]string) error) {
	d.busMembersDlg = &busMembersDialog{several: several, avail: append([]string(nil), members...), pickA: 0, pickS: -1, done: done}
}

func (bd *busMembersDialog) draw(d *drawingTab) {
	const title = "Breakout Bus"
	if !bd.opened {
		imgui.OpenPopupStr(title)
		bd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(641, 299), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.busMembersDlg = nil
		return
	}
	listH := imgui.ContentRegionAvail().Y - imgui.FrameHeightWithSpacing() - imgui.CurrentStyle().ItemSpacing().Y
	colW := (imgui.ContentRegionAvail().X - px(58)) / 2
	list := func(id, head string, items []string, pick *int) {
		imgui.BeginChildStrV(id, imgui.Vec2{X: colW, Y: listH}, imgui.ChildFlagsBorders, 0)
		imgui.TextUnformatted(head)
		imgui.Separator()
		for i, s := range items {
			if selectableV(s+"##"+id, *pick == i, imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
				*pick = i
			}
		}
		imgui.EndChild()
	}
	move := func(from, to *[]string, i int) {
		if i < 0 || i >= len(*from) {
			return
		}
		*to = append(*to, (*from)[i])
		*from = append((*from)[:i:i], (*from)[i+1:]...)
	}
	list("##avail", "Available", bd.avail, &bd.pickA)
	imgui.SameLine()
	imgui.BeginGroup()
	bsz := imgui.Vec2{X: px(46), Y: px(26)}
	imgui.Dummy(imgui.Vec2{Y: px(12)})
	if dialogButton(" > ", bsz) && (bd.several || len(bd.sel) == 0) {
		move(&bd.avail, &bd.sel, bd.pickA)
	}
	imgui.Dummy(imgui.Vec2{Y: px(20)})
	if dialogButton(" < ", bsz) {
		move(&bd.sel, &bd.avail, bd.pickS)
	}
	imgui.Dummy(imgui.Vec2{Y: px(20)})
	imgui.BeginDisabledV(!bd.several)
	if dialogButton(" >> ", bsz) {
		bd.sel, bd.avail = append(bd.sel, bd.avail...), nil
	}
	imgui.EndDisabled()
	imgui.Dummy(imgui.Vec2{Y: px(20)})
	if dialogButton("<<", bsz) {
		bd.avail, bd.sel = append(bd.avail, bd.sel...), nil
	}
	imgui.EndGroup()
	imgui.SameLine()
	list("##sel", "Selected", bd.sel, &bd.pickS)
	bw := px(56)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("Ok", imgui.Vec2{X: bw}) || dialogKey(imgui.KeyEnter) {
		sel, done := bd.sel, bd.done
		d.input(func() error { return done(sel) })
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw}) || escPressed() {
		done := bd.done
		d.input(func() error { return done(nil) })
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.busMembersDlg = nil
	}
	imgui.EndPopup()
}
