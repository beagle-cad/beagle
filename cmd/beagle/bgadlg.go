package main

import (
	"slices"
	"strconv"

	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// bgaDialog is Eagle's "BGA Settings" (FANOUT's BGA Autorouter check box,
// Tools > BGA Autorouter...): the elements with many SMDs and the BGAs,
// >> and << between them, and Edit BGA, which opens "Edit BGA signals of
// <element>" (the element's signals, how many pads each has and the layers
// it may use; Micro vias enabled; Edit opens "Layers"). OK stores each
// BGA's settings in its BGA attribute and runs the BGA router.
type bgaDialog struct {
	opened         bool
	elements, bgas []string
	selEl, selBGA  int
	values         map[string]string // the BGAs' settings
	edit           *bgaEditDialog
}

// bgaEditDialog is "Edit BGA signals of <element>".
type bgaEditDialog struct {
	opened    bool
	el, value string
	microVias bool
	rows      []editor.BGARow
	sel       map[string]bool
	layers    *bgaLayersDialog
}

// bgaLayersDialog is "Layers": the copper layers, those the signals may
// use selected.
type bgaLayersDialog struct {
	opened bool
	sigs   []string
	layers []editor.BGALayer
	sel    map[int]bool
}

// openBGA opens BGA Settings for the board.
func (d *drawingTab) openBGA() {
	els, bgas := d.ed.BGAChoices()
	bd := &bgaDialog{elements: els, bgas: bgas, selEl: -1, selBGA: -1, values: map[string]string{}}
	for _, b := range bgas {
		bd.values[b] = d.ed.BGAValue(b)
	}
	if len(els) > 0 {
		bd.selEl = 0
	}
	if len(bgas) > 0 {
		bd.selBGA = 0
	}
	d.bga = bd
}

func (bd *bgaDialog) draw(d *drawingTab) {
	const title = "BGA Settings###bgasettings"
	if !bd.opened {
		imgui.OpenPopupStr(title)
		bd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(556, 382), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.bga = nil
		return
	}
	lw, lh := px(256), px(192)
	sp := imgui.CurrentStyle().ItemSpacing().X
	list := func(id, label string, items []string, sel *int) {
		imgui.BeginGroup()
		imgui.TextUnformatted(label)
		if imgui.BeginListBoxV(id, imgui.Vec2{X: lw, Y: lh}) {
			for i, s := range items {
				if selectableV(s+id, *sel == i, imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
					*sel = i
				}
			}
			imgui.EndListBox()
		}
		imgui.EndGroup()
	}
	list("##bgaelements", "Elements", bd.elements, &bd.selEl)
	imgui.SameLineV(0, sp)
	list("##bgabgas", "BGAs", bd.bgas, &bd.selBGA)
	move := func(from, to *[]string, sel, toSel *int) {
		name := (*from)[*sel]
		*from = slices.Delete(*from, *sel, *sel+1)
		*to = append(*to, name)
		slices.Sort(*to)
		*toSel = slices.Index(*to, name)
		if *sel >= len(*from) {
			*sel = len(*from) - 1
		}
	}
	imgui.BeginDisabledV(bd.selEl < 0)
	if dialogButton(">>", imgui.Vec2{X: lw, Y: 0}) {
		name := bd.elements[bd.selEl]
		move(&bd.elements, &bd.bgas, &bd.selEl, &bd.selBGA)
		if _, ok := bd.values[name]; !ok {
			bd.values[name] = ""
		}
	}
	imgui.EndDisabled()
	imgui.SameLineV(0, sp)
	imgui.BeginGroup()
	imgui.BeginDisabledV(bd.selBGA < 0)
	if dialogButton("<<", imgui.Vec2{X: lw, Y: 0}) {
		name := bd.bgas[bd.selBGA]
		move(&bd.bgas, &bd.elements, &bd.selBGA, &bd.selEl)
		delete(bd.values, name)
	}
	if dialogButton("Edit BGA", imgui.Vec2{X: lw, Y: 0}) {
		el := bd.bgas[bd.selBGA]
		bd.edit = newBGAEdit(d, el, bd.values[el])
	}
	imgui.EndDisabled()
	imgui.EndGroup()
	if bd.edit != nil {
		bd.edit.draw(d, bd)
	}
	bw := px(80)
	imgui.SetCursorPosY(imgui.WindowHeight() - imgui.FrameHeight() - imgui.CurrentStyle().WindowPadding().Y)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - sp - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || bd.edit == nil && enterPressed() {
		values := bd.values
		d.input(func() error { return d.ed.ApplyBGA(values) })
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || bd.edit == nil && escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.bga = nil
	}
	imgui.EndPopup()
}

func newBGAEdit(d *drawingTab, el, value string) *bgaEditDialog {
	ed := &bgaEditDialog{el: el, value: value, microVias: editor.BGAMicroVias(value), sel: map[string]bool{}}
	ed.rows = d.ed.BGASignals(el, value)
	if len(ed.rows) > 0 {
		ed.sel[ed.rows[0].Signal] = true // Eagle selects the first row
	}
	return ed
}

func (ed *bgaEditDialog) draw(d *drawingTab, bd *bgaDialog) {
	title := "Edit BGA signals of " + ed.el + "###bgaedit"
	if !ed.opened {
		imgui.OpenPopupStr(title)
		ed.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(294, 350), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		bd.edit = nil
		return
	}
	w := px(256)
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY | imgui.TableFlagsRowBg
	if imgui.BeginTableV("##bgasignals", 3, flags, imgui.Vec2{X: w, Y: px(192)}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("Signal", imgui.TableColumnFlagsWidthFixed, px(100), 0)
		imgui.TableSetupColumnV("#", imgui.TableColumnFlagsWidthFixed, px(60), 0)
		imgui.TableSetupColumnV("Layers", imgui.TableColumnFlagsWidthStretch, 0, 0)
		imgui.TableHeadersRow()
		for _, r := range ed.rows {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(r.Signal+"##bgasig", ed.sel[r.Signal], imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsNoAutoClosePopups|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
				if imgui.CurrentIO().KeyCtrl() {
					ed.sel[r.Signal] = !ed.sel[r.Signal]
				} else {
					ed.sel = map[string]bool{r.Signal: true}
				}
				if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
					ed.openLayers(d)
				}
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(strconv.Itoa(r.Count))
			imgui.TableNextColumn()
			imgui.TextUnformatted(r.Layers)
		}
		imgui.EndTable()
	}
	checkbox("Micro vias enabled", &ed.microVias)
	imgui.BeginDisabledV(len(ed.selected()) == 0)
	if dialogButton("Edit", imgui.Vec2{X: w, Y: 0}) {
		ed.openLayers(d)
	}
	imgui.EndDisabled()
	if ed.layers != nil {
		ed.layers.draw(d, ed)
	}
	bw := px(80)
	sp := imgui.CurrentStyle().ItemSpacing().X
	imgui.SetCursorPosY(imgui.WindowHeight() - imgui.FrameHeight() - imgui.CurrentStyle().WindowPadding().Y)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - sp - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || ed.layers == nil && enterPressed() {
		bd.values[ed.el] = editor.BGAEdit(ed.value, nil, nil, ed.microVias)
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || ed.layers == nil && escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		bd.edit = nil
	}
	imgui.EndPopup()
}

// selected are the selected rows' signals, in row order.
func (ed *bgaEditDialog) selected() []string {
	var out []string
	for _, r := range ed.rows {
		if ed.sel[r.Signal] {
			out = append(out, r.Signal)
		}
	}
	return out
}

// openLayers opens Layers for the selected signals, the layers the first
// may use selected.
func (ed *bgaEditDialog) openLayers(d *drawingTab) {
	sigs := ed.selected()
	if len(sigs) == 0 {
		return
	}
	ld := &bgaLayersDialog{sigs: sigs, layers: d.ed.BGALayers(), sel: map[int]bool{}}
	for _, l := range ld.layers {
		ld.sel[l.Number] = editor.BGAAllowed(ed.value, sigs[0], l.Number)
	}
	ed.layers = ld
}

func (ld *bgaLayersDialog) draw(d *drawingTab, ed *bgaEditDialog) {
	const title = "Layers###bgalayers"
	if !ld.opened {
		imgui.OpenPopupStr(title)
		ld.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(592, 616), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		ed.layers = nil
		return
	}
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY
	if imgui.BeginTableV("##bgalayerlist", 3, flags, imgui.Vec2{X: 0, Y: imgui.ContentRegionAvail().Y - foot}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("#", imgui.TableColumnFlagsWidthFixed, px(37), 0)
		imgui.TableSetupColumnV("", imgui.TableColumnFlagsWidthFixed, px(37), 0)
		imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthStretch, 0, 0)
		imgui.TableHeadersRow()
		for _, l := range ld.layers {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(strconv.Itoa(l.Number)+"##bgalayer", ld.sel[l.Number], imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				// A click selects that layer alone (Eagle: Top clicked
				// leaves S1 off Bottom), Ctrl adds or takes it away.
				if imgui.CurrentIO().KeyCtrl() {
					ld.sel[l.Number] = !ld.sel[l.Number]
				} else {
					ld.sel = map[int]bool{l.Number: true}
				}
			}
			imgui.TableNextColumn()
			p := imgui.CursorScreenPos()
			h := imgui.TextLineHeight()
			imgui.WindowDrawList().AddRectFilled(imgui.Vec2{X: p.X + 2, Y: p.Y + 2}, imgui.Vec2{X: p.X + h - 2, Y: p.Y + h - 2}, d.layerColor(l.Number))
			imgui.TableNextColumn()
			imgui.TextUnformatted(l.Name)
		}
		imgui.EndTable()
	}
	bw := px(80)
	sp := imgui.CurrentStyle().ItemSpacing().X
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - sp - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || enterPressed() {
		var off []int
		for _, l := range ld.layers {
			if !ld.sel[l.Number] {
				off = append(off, l.Number)
			}
		}
		ed.value = editor.BGAEdit(ed.value, ld.sigs, off, ed.microVias)
		ed.rows = d.ed.BGASignals(ed.el, ed.value)
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		ed.layers = nil
	}
	imgui.EndPopup()
}
