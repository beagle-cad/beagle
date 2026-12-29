package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// variantDialog is VARIANT's dialog in a schematic, as Eagle's "Main
// assembly variants": Parts (Sheet, Name, Value, Technology, Description)
// and per variant its populate box (1 or 0), Value and Technology; OK,
// New..., Rename..., Delete, Cancel. The changes apply on OK, as VARIANT
// commands.
type variantDialog struct {
	opened bool
	names  []string          // the variants, as edited
	orig   map[string]string // edited name -> the name it had ("" for new ones)
	gone   []string          // variants deleted
	rows   []editor.VariantRow
	sel    string // the selected variant
	prompt *variantPrompt
	alert  string
	// doomed is the variant Delete asks about ("Really delete variant
	// 'V1'?", Yes / No).
	doomed string
}

// variantPrompt is New assembly variant / Rename assembly variant.
type variantPrompt struct {
	title, name, old string
	opened           bool
	focus            bool
}

// ShowVariants opens the dialog (editor.VariantUI).
func (d *drawingTab) ShowVariants() {
	names, rows := d.ed.VariantTable()
	vd := &variantDialog{names: names, rows: rows, orig: map[string]string{}}
	for _, n := range names {
		vd.orig[n] = n
	}
	d.variantDlg = vd
}

func (vd *variantDialog) draw(d *drawingTab) {
	const title = "Main assembly variants"
	if !vd.opened {
		imgui.OpenPopupStr(title)
		vd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(592, 615), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.variantDlg = nil
		return
	}
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	cols := int32(5 + 3*len(vd.names))
	flags := imgui.TableFlagsBorders | imgui.TableFlagsScrollY | imgui.TableFlagsScrollX | imgui.TableFlagsResizable
	pushQtTable()
	if imgui.BeginTableV("##variants", cols, flags, imgui.Vec2{X: 0, Y: -foot}, 0) {
		imgui.TableSetupScrollFreeze(2, 2)
		fixed := imgui.TableColumnFlagsWidthFixed
		imgui.TableSetupColumnV("Sheet", fixed, 36, 0)
		imgui.TableSetupColumnV("Name", fixed, 100, 0)
		imgui.TableSetupColumnV("Value", fixed, 100, 0)
		imgui.TableSetupColumnV("Technology", fixed, 100, 0)
		imgui.TableSetupColumnV("Description", fixed, 100, 0)
		for i := range vd.names {
			imgui.TableSetupColumnV(fmt.Sprintf("##pop%d", i), fixed, 100, 0)
			imgui.TableSetupColumnV(fmt.Sprintf("Value##v%d", i), fixed, 100, 0)
			imgui.TableSetupColumnV(fmt.Sprintf("Technology##t%d", i), fixed, 100, 0)
		}
		// The group row: Parts, then each variant's name (a click selects
		// the variant).
		imgui.TableNextRowV(imgui.TableRowFlagsHeaders, 0)
		imgui.TableSetColumnIndex(2)
		imgui.TextUnformatted("Parts")
		for i, n := range vd.names {
			imgui.TableSetColumnIndex(int32(5 + 3*i))
			if selectableV(n+"##head", vd.sel == n, imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				vd.sel = n
			}
		}
		imgui.TableHeadersRow()
		for ri := range vd.rows {
			vd.row(ri)
		}
		imgui.EndTable()
	}
	popQtTable()
	bw := px(78)
	imgui.SetCursorPosX(imgui.WindowWidth() - 5*bw - 4*imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) {
		if err := vd.apply(d); err != nil {
			vd.alert = err.Error()
		} else {
			close = true
		}
	}
	imgui.SameLine()
	if dialogButton("New...", imgui.Vec2{X: bw, Y: 0}) {
		vd.prompt = &variantPrompt{title: "New assembly variant", focus: true}
	}
	imgui.SameLine()
	if dialogButton("Rename...", imgui.Vec2{X: bw, Y: 0}) {
		if vd.sel == "" {
			vd.alert = "Please select a variant to rename!"
		} else {
			vd.prompt = &variantPrompt{title: "Rename assembly variant", name: vd.sel, old: vd.sel, focus: true}
		}
	}
	imgui.SameLine()
	if dialogButton("Delete", imgui.Vec2{X: bw, Y: 0}) {
		if vd.sel == "" {
			vd.alert = "Please select a variant to delete!"
		} else {
			vd.doomed = vd.sel
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || (escPressed() && vd.prompt == nil && vd.alert == "") {
		close = true
	}
	if vd.prompt != nil && !vd.prompt.draw(vd) {
		vd.prompt = nil
	}
	alertBox(&vd.alert)
	if vd.doomed != "" {
		if !imgui.IsPopupOpenStr("Warning###vdelete") {
			imgui.OpenPopupStr("Warning###vdelete")
		}
		if beginModal("Warning###vdelete", nil, imgui.WindowFlagsAlwaysAutoResize) {
			switch r := messageBox(iconWarning, fmt.Sprintf("Really delete variant '%s'?", vd.doomed), []string{"Yes", "No"}, 0); {
			case r == 0:
				vd.remove(vd.doomed)
				vd.sel, vd.doomed = "", ""
				imgui.CloseCurrentPopup()
			case r == 1 || escPressed():
				vd.doomed = ""
				imgui.CloseCurrentPopup()
			}
			imgui.EndPopup()
		}
	}
	if close {
		imgui.CloseCurrentPopup()
		d.variantDlg = nil
	}
	imgui.EndPopup()
}

// row draws a part: its own data, then its state in each variant.
func (vd *variantDialog) row(ri int) {
	r := &vd.rows[ri]
	imgui.TableNextRow()
	cell := func(s string) {
		imgui.TableNextColumn()
		imgui.TextUnformatted(s)
	}
	cell(strconv.Itoa(r.Sheet))
	cell(r.Part)
	cell(r.Value)
	tech := r.Technology
	if tech == "" {
		tech = "''"
	}
	cell(tech)
	imgui.TableNextColumn()
	imgui.TextWrapped(strings.ReplaceAll(r.Description, "%", "%%"))
	for _, n := range vd.names {
		st := r.States[n]
		imgui.TableNextColumn()
		on := st.Populate
		// Editing a variant's cells does not select it (Eagle: only its
		// name in the header row, or New, does).
		if checkbox(fmt.Sprintf("%d##p%d%s", b2i(on), ri, n), &on) {
			st.Populate = on
		}
		noteShown(fmt.Sprintf("check:%s %s", n, r.Part), imgui.ItemRectMin(), imgui.ItemRectMax(), on)
		for _, f := range []*string{&st.Value, &st.Technology} {
			imgui.TableNextColumn()
			imgui.SetNextItemWidth(-1)
			imgui.PushStyleColorVec4(imgui.ColFrameBg, imgui.Vec4{})
			imgui.InputTextWithHint(fmt.Sprintf("##%p", f)+n+r.Part, "", f, 0, nil)
			imgui.PopStyleColor()
		}
		r.States[n] = st
	}
}

// remove deletes a variant from the dialog (Delete).
func (vd *variantDialog) remove(n string) {
	for i, x := range vd.names {
		if x == n {
			vd.names = append(vd.names[:i], vd.names[i+1:]...)
		}
	}
	if o := vd.orig[n]; o != "" {
		vd.gone = append(vd.gone, o)
	}
	delete(vd.orig, n)
	vd.sel = ""
}

// exists reports whether a variant of that name is listed.
func (vd *variantDialog) exists(n string) bool {
	for _, x := range vd.names {
		if strings.EqualFold(x, n) {
			return true
		}
	}
	return false
}

// apply carries the dialog's changes out (OK): deleted variants, renamed
// ones, new ones, then each part's state where it changed.
func (vd *variantDialog) apply(d *drawingTab) error {
	e := d.ed
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	for _, o := range vd.gone {
		if err := e.Exec("VARIANT -" + q(o) + ";"); err != nil {
			return err
		}
	}
	for _, n := range vd.names {
		if o := vd.orig[n]; o != "" && o != n {
			if err := e.RenameVariant(o, n); err != nil {
				return err
			}
		}
	}
	for _, n := range vd.names {
		if vd.orig[n] == "" {
			if err := e.Exec("VARIANT +" + q(n) + ";"); err != nil {
				return err
			}
		}
	}
	_, now := e.VariantTable()
	cur := map[string]editor.VariantRow{}
	for _, r := range now {
		cur[r.Part] = r
	}
	for _, r := range vd.rows {
		for _, n := range vd.names {
			st, was := r.States[n], cur[r.Part].States[n]
			if st == was {
				continue
			}
			pop := map[bool]string{true: "POPULATE", false: "NOPOPULATE"}[st.Populate]
			cmd := fmt.Sprintf("VARIANT %s %s %s %s", q(n), q(r.Part), pop, q(st.Value))
			if st.Technology != was.Technology {
				cmd += " " + q(st.Technology)
			}
			if err := e.Exec(cmd + ";"); err != nil {
				return err
			}
		}
	}
	return nil
}

// draw shows New / Rename assembly variant; it reports whether it stays
// open.
func (vp *variantPrompt) draw(vd *variantDialog) bool {
	if !vp.opened {
		imgui.OpenPopupStr(vp.title)
		vp.opened = true
	}
	if !beginModal(vp.title, nil, imgui.WindowFlagsAlwaysAutoResize) {
		return false
	}
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Name:")
	imgui.SameLine()
	imgui.SetNextItemWidth(px(139))
	if vp.focus {
		imgui.SetKeyboardFocusHere()
		vp.focus = false
	}
	enter := imgui.InputTextWithHint("##name", "", &vp.name, imgui.InputTextFlagsEnterReturnsTrue, nil)
	noteField("field:Name:", vp.name)
	open := true
	bw := px(80)
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || enter {
		n := strings.TrimSpace(vp.name)
		switch {
		case n == "":
		case !strings.EqualFold(n, vp.old) && vd.exists(n):
			vd.alert = fmt.Sprintf("Variant '%s' already exists!", n)
		case vp.old == "":
			vd.names = append(vd.names, n)
			vd.orig[n] = ""
			for i := range vd.rows {
				vd.rows[i].States[n] = editor.VariantState{Populate: true}
			}
			vd.sel = n
			open = false
		default:
			for i, x := range vd.names {
				if x == vp.old {
					vd.names[i] = n
				}
			}
			vd.orig[n] = vd.orig[vp.old]
			if n != vp.old {
				delete(vd.orig, vp.old)
			}
			for i := range vd.rows {
				vd.rows[i].States[n] = vd.rows[i].States[vp.old]
			}
			vd.sel = n
			open = false
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		open = false
	}
	if !open {
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
	return open
}

// alertBox shows a message raised inside a dialog: Eagle's Error box with
// OK only.
func alertBox(msg *string) {
	if *msg == "" {
		return
	}
	if !imgui.IsPopupOpenStr("Error###alert") {
		imgui.OpenPopupStr("Error###alert")
	}
	if beginModal("Error###alert", nil, imgui.WindowFlagsAlwaysAutoResize) {
		if messageBox(iconError, *msg, []string{"OK"}, 0) >= 0 || escPressed() {
			*msg = ""
			imgui.CloseCurrentPopup()
		}
		imgui.EndPopup()
	}
}
