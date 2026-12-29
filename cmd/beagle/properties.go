package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// propertiesDialog is INFO's Properties dialog, laid out like Eagle's: a
// heading with the kind of object, a label column and the fields
// (Position as two numbers, Angle as a combo, Mirror as a check box,
// read-only fields grayed), the attributes of parts, and OK, Cancel and
// Apply.
type propertiesDialog struct {
	opened bool
	d      *drawingTab
	ref    editor.Ref
	title  string
	props  []editor.Property
	attrs  [][2]string
	// attrFrom: each attribute's source (library, board, schematic), the
	// icon in the list's third column.
	attrFrom map[string]string
	values   map[string]string
	err      string
	// classes: the Net classes dialog opened with Net Class's "..."
	// (drawn over this one).
	classes bool
	// The bus's alias and specification being edited, Prefix Nets, and
	// the nets chosen in its lists.
	busAlias, busSpec string
	busPrefix         bool
	busAvail, busIncl string
}

// ShowProperties opens the Properties dialog (editor.PropertiesUI).
func (d *drawingTab) ShowProperties(e *editor.Editor, r editor.Ref) {
	pd := &propertiesDialog{d: d, ref: r}
	pd.load()
	d.a.propDlg = pd
}

// load reads the object's properties (again after Apply).
func (pd *propertiesDialog) load() {
	e := pd.d.ed
	pd.title = e.PropertiesTitle(pd.ref)
	pd.props = e.Properties(pd.ref)
	pd.attrs = e.PropertyAttributes(pd.ref)
	pd.attrFrom = e.PropertyAttributeSources(pd.ref)
	pd.values = map[string]string{}
	for _, p := range pd.props {
		pd.values[p.ID()] = p.Value
		if p.Widget == "bus" {
			pd.busAlias, pd.busSpec = editor.BusParts(p.Value)
			pd.busPrefix = editor.BusPrefixed(pd.busAlias, pd.busSpec)
		}
	}
}

// apply changes the object; it reports success.
func (pd *propertiesDialog) apply() bool {
	if err := pd.d.ed.SetProperties(pd.ref, pd.values); err != nil {
		pd.err = err.Error()
		return false
	}
	pd.err = ""
	return true
}

func (pd *propertiesDialog) draw(a *app) {
	if !pd.opened {
		imgui.OpenPopupStr("Properties")
		pd.opened = true
	}
	w := px(378)
	for _, p := range pd.props {
		switch p.Widget {
		case "bus":
			w = dialogSize(620, 0).X // Eagle's, with the bus's lists
		case "allocation":
			w = dialogSize(412, 0).X // a net's
		}
	}
	imgui.SetNextWindowSizeV(imgui.Vec2{X: w, Y: 0}, imgui.CondAppearing)
	// Eagle's margins: 17 at the sides.
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: px(17), Y: px(15)})
	// Beside the object, as Eagle's; out of view, near the command line.
	dialogBesideNext = pd.d.besideRef(pd.ref, px(130))
	open := beginModalOn(a.viewports[tab(pd.d)], "Properties", nil, 0)
	dialogBesideNext = nil
	imgui.PopStyleVar()
	if !open {
		a.propDlg = nil
		return
	}
	a.dialogViewports["properties"] = imgui.WindowViewport()
	// Eagle's columns: the labels at 17, the fields from 123 to 17 short
	// of the right.
	label := px(123)
	fieldW := imgui.WindowWidth() - label - px(17)
	if pd.title != "" {
		boldText(pd.title)
	}
	for i, p := range pd.props {
		v := pd.values[p.ID()]
		// Eagle's rows of check boxes and plain text are 20 pixels
		// apart, its fields' 30.
		compact := compactRow(p)
		// Eagle's check boxes lie 6 below the field above them and 6
		// above the field or rule below, plain text's letters 9 below
		// what is above: a box of its own row 3 higher in it than
		// Beagle's compact row puts it, Mirror and Spin's 6 shorter.
		plainCheck := p.Widget == "check" && p.Name != "Mirror" && p.Name != "Spin"
		prevCompact := i > 0 && compactRow(pd.props[i-1])
		prevPlainCheck := prevCompact && pd.props[i-1].Widget == "check" && pd.props[i-1].Name != "Mirror" && pd.props[i-1].Name != "Spin"
		switch {
		case plainCheck && !prevCompact:
			imgui.SetCursorPosY(imgui.CursorPosY() - px(3))
		case p.Widget == "label" && !prevCompact:
			imgui.SetCursorPosY(imgui.CursorPosY() - px(4))
		case p.Widget == "label" && prevPlainCheck:
			imgui.SetCursorPosY(imgui.CursorPosY() - px(1))
		}
		if compact {
			imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: px(7), Y: px(2)})
			imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: px(6), Y: 0})
		}
		id := fmt.Sprintf("##p%d", i)
		row := func() {
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(p.Name)
			imgui.SameLineV(label, 0)
		}
		set := func(s string) { pd.values[p.ID()] = s }
		switch {
		case p.Widget == "section":
			// Eagle's sections ("Signal", "Net"): a gray rule and a bold
			// heading.
			sectionRule()
			boldText(p.Name)
		case p.Widget == "allocation":
			// Sheet, Row, Column of each sheet the net is on.
			imgui.TextUnformatted(p.Name)
			imgui.SameLineV(label, 0)
			// White, as Eagle's lists.
			flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY | imgui.TableFlagsRowBg
			imgui.PushStyleVarVec2(imgui.StyleVarCellPadding, imgui.Vec2{X: px(4), Y: 0})
			imgui.PushStyleColorVec4(imgui.ColTableRowBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
			imgui.PushStyleColorVec4(imgui.ColTableRowBgAlt, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
			imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
			// Its frame where Eagle's list's is (imgui's lies 1 inside).
			imgui.SetCursorPosY(imgui.CursorPosY() - px(1))
			if imgui.BeginTableV(id, 3, flags, imgui.Vec2{X: fieldW, Y: px(192)}, 0) {
				imgui.TableSetupColumnV("Sheet", imgui.TableColumnFlagsWidthFixed, px(42), 0)
				imgui.TableSetupColumnV("Row", imgui.TableColumnFlagsWidthFixed, px(36), 0)
				imgui.TableSetupColumnV("Column", imgui.TableColumnFlagsWidthStretch, 0, 0)
				imgui.TableHeadersRow()
				for _, line := range strings.Split(v, "\n") {
					if line == "" {
						continue
					}
					imgui.TableNextRow()
					for _, c := range strings.SplitN(line+"\t\t", "\t", 3)[:3] {
						imgui.TableNextColumn()
						imgui.TextUnformatted(c)
					}
				}
				imgui.EndTable()
			}
			imgui.PopStyleColorV(3)
			imgui.PopStyleVar()
		case p.Widget == "check" && (p.Name == "Mirror" || p.Name == "Spin"):
			// Mirror and Spin: check boxes with their names, under Angle.
			if p.Name == "Mirror" {
				imgui.SetCursorPosX(label)
			} else {
				imgui.SameLineV(label+fieldW/2, 0)
			}
			on := v == "yes"
			if checkbox(p.Name+id, &on) {
				set(yesNo(on))
			}
		case p.Widget == "check":
			// Locked, Thermals, Stop...: the name, then the box (both
			// grayed out when disabled, as a net wire's Locked).
			imgui.BeginDisabledV(p.ReadOnly || p.Disabled)
			row()
			on := v == "yes"
			if checkbox(id, &on) {
				set(yesNo(on))
			}
			imgui.EndDisabled()
		case p.Widget == "label":
			// Description: plain text, as Eagle shows it.
			row()
			imgui.TextUnformatted(v)
		case p.Disabled || p.ReadOnly:
			// Eagle's read-only fields: white, their text 128 gray.
			combo := p.Choices != nil || p.Widget == "combo"
			if combo {
				// A fixed choice or a disabled editable combo (a solid
				// pour's Spacing): Eagle's disabled combo, 26 high as its
				// combos are, filled with the dialog's gray.
				fp := imgui.CurrentStyle().FramePadding()
				imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: fp.Y + 1})
				imgui.PushStyleColorVec4(imgui.ColFrameBg, rgb(238, 238, 238))
			}
			row()
			imgui.SetNextItemWidth(fieldW)
			imgui.PushStyleColorVec4(imgui.ColText, rgb(128, 128, 128))
			imgui.InputTextWithHint(id, "", &v, imgui.InputTextFlagsReadOnly, nil)
			if combo {
				comboChevron(imgui.WindowDrawList(), imgui.ItemRectMin(), imgui.ItemRectSize().X)
				imgui.PopStyleVar()
				imgui.PopStyleColor()
			}
			imgui.PopStyleColor()
		case p.Widget == "xy":
			row()
			xy := strings.Fields(v)
			for len(xy) < 2 {
				xy = append(xy, "")
			}
			w := (fieldW - imgui.CurrentStyle().ItemSpacing().X) / 2
			imgui.SetNextItemWidth(w)
			changed := imgui.InputTextWithHint(id+"x", "", &xy[0], 0, nil)
			imgui.SameLine()
			imgui.SetNextItemWidth(w)
			changed = imgui.InputTextWithHint(id+"y", "", &xy[1], 0, nil) || changed
			if changed {
				set(xy[0] + " " + xy[1])
			}
		case p.Widget == "multiline":
			row()
			if imgui.InputTextMultiline(id, &v, imgui.Vec2{X: fieldW, Y: px(120)}, 0, nil) {
				set(v)
			}
		case p.Widget == "layer":
			// The layer combo with its color swatch.
			row()
			n, _ := strconv.Atoi(strings.Fields(v + " 0")[0])
			// Eagle's swatch is inside the combo, before the layer's name.
			notePropCombo(p.Name, fieldW)
			at, dl := imgui.CursorScreenPos(), imgui.WindowDrawList()
			fp := imgui.CurrentStyle().FramePadding()
			imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X + px(26), Y: fp.Y})
			imgui.SetNextItemWidth(fieldW)
			open := beginCombo(id, v)
			imgui.PopStyleVar()
			pd.d.dialogLayerSwatch(dl, imgui.Vec2{X: at.X + px(2), Y: at.Y}, n)
			if open {
				for _, c := range p.Choices {
					if selectableV(c, c == v, 0, imgui.Vec2{}) {
						set(c)
					}
				}
				imgui.EndCombo()
			}
		case p.Widget == "combo":
			// Eagle's editable combos: type a value or pick one. 26 high,
			// as Qt's combo boxes (its fields 24).
			fp := imgui.CurrentStyle().FramePadding()
			imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: fp.Y + 1})
			row()
			// The field with the chevron at its right, as Eagle's (the
			// arrow's button over the field's end takes clicks there).
			imgui.SetNextItemWidth(fieldW)
			imgui.SetNextItemAllowOverlap()
			if imgui.InputTextWithHint(id, "", &v, 0, nil) {
				set(v)
			}
			imgui.PopStyleVar()
			fieldMin, fieldMax := imgui.ItemRectMin(), imgui.ItemRectMax()
			arrow := imgui.FrameHeight()
			after := imgui.CursorScreenPos()
			imgui.SetCursorScreenPos(imgui.Vec2{X: fieldMax.X - arrow, Y: fieldMin.Y})
			arrowPressed := imgui.InvisibleButton(id+"a", imgui.Vec2{X: arrow, Y: fieldMax.Y - fieldMin.Y})
			noteButton("dlg:arrow:"+p.Name, imgui.ItemRectMin(), fieldMax)
			comboChevron(imgui.WindowDrawList(), fieldMin, fieldMax.X-fieldMin.X)
			imgui.SetCursorScreenPos(after)
			if arrowPressed {
				imgui.OpenPopupStr("choices" + id)
			}
			// The list drops down below the field, as wide as it, as a
			// combo box's does.
			imgui.SetNextWindowPosV(imgui.Vec2{X: fieldMin.X, Y: fieldMax.Y}, imgui.CondAlways, imgui.Vec2{})
			imgui.SetNextWindowSizeConstraints(imgui.Vec2{X: fieldMax.X - fieldMin.X, Y: 0}, imgui.Vec2{X: 1e6, Y: 1e6})
			if beginPopup("choices" + id) {
				for _, c := range p.Choices {
					if selectableV(c, c == v, 0, imgui.Vec2{}) {
						set(c)
					}
				}
				imgui.EndPopup()
			}
		case p.Widget == "netclass":
			// The combo and Eagle's "..." (the Net classes dialog). The
			// label aligned for the combo's 26 (as the combo case's).
			fp := imgui.CurrentStyle().FramePadding()
			imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: fp.Y + 1})
			row()
			imgui.PopStyleVar()
			bw := px(30)
			cw := fieldW - bw - imgui.CurrentStyle().ItemSpacing().X
			notePropCombo(p.Name, cw)
			imgui.SetNextItemWidth(cw)
			if beginCombo(id, v) {
				for _, c := range p.Choices {
					if selectableV(c, c == v, 0, imgui.Vec2{}) {
						set(c)
					}
				}
				imgui.EndCombo()
			}
			imgui.SameLine()
			if dialogButton("..."+id, imgui.Vec2{X: bw, Y: 0}) {
				pd.d.ShowClasses(pd.d.ed)
				pd.classes = true
			}
		case p.Widget == "bus":
			pd.busEditor(id, label, fieldW, set)
		case p.Choices != nil:
			row()
			notePropCombo(p.Name, fieldW)
			imgui.SetNextItemWidth(fieldW)
			if beginCombo(id, v) {
				for _, c := range p.Choices {
					if selectableV(c, c == v, 0, imgui.Vec2{}) {
						set(c)
					}
				}
				imgui.EndCombo()
			}
		default:
			row()
			imgui.SetNextItemWidth(fieldW)
			if imgui.InputTextWithHint(id, "", &v, 0, nil) {
				set(v)
			}
		}
		if compact {
			imgui.PopStyleVarV(2)
		}
		if i+1 == len(pd.props) || !compactRow(pd.props[i+1]) {
			// The room below the box: an item, so that a section's rule
			// (placed below the last item) moves too. (The cursor is 2
			// below a plain check box's item already.)
			gap := float32(0)
			switch {
			case plainCheck:
				gap = 1
			case p.Widget == "check":
				gap = 6
			}
			if gap > 0 {
				imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: 0, Y: 0})
				imgui.Dummy(imgui.Vec2{X: 1, Y: px(gap)})
				imgui.PopStyleVar()
			}
		}
	}
	if pd.title == "Part" || pd.title == "Device" {
		// The list 37 below the description's letters.
		imgui.SetCursorPosY(imgui.CursorPosY() + px(2))
		boldText("Attributes")
		// Eagle's list: 192 pixels high in a frame of 136 gray, a white
		// header 22 high with the names centred and the sort mark over Name,
		// rows of 16 white and 245 gray by turns, no grid; Name 152 wide, a
		// third column of 38 with each attribute's source
		// (attributeSourceIcon).
		flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY
		imgui.PushStyleVarVec2(imgui.StyleVarCellPadding, imgui.Vec2{X: px(4), Y: 0})
		pushQtTable()
		imgui.PushStyleColorVec4(imgui.ColTableRowBgAlt, rgb(245, 245, 245))
		imgui.PushStyleColorVec4(imgui.ColTableBorderStrong, rgb(136, 136, 136))
		imgui.PushStyleColorVec4(imgui.ColTableHeaderBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		if imgui.BeginTableV("attrs", 3, flags, imgui.Vec2{X: 0, Y: px(192)}, 0) {
			pad := imgui.CurrentStyle().CellPadding().X
			imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthFixed, px(152)-2*pad, 0)
			imgui.TableSetupColumnV("Value", imgui.TableColumnFlagsWidthStretch, 0, 0)
			imgui.TableSetupColumnV("", imgui.TableColumnFlagsWidthFixed, px(38)-2*pad, 0)
			attributeHeaders()
			for _, at := range pd.attrs {
				imgui.TableNextRow()
				imgui.TableNextColumn()
				imgui.TextUnformatted(at[0])
				imgui.TableNextColumn()
				imgui.TextUnformatted(at[1])
				imgui.TableNextColumn()
				attributeSourceIcon(pd.attrFrom[at[0]])
			}
			imgui.EndTable()
		}
		imgui.PopStyleColorV(3)
		popQtTable()
		imgui.PopStyleVar()
	}
	if pd.err != "" {
		imgui.PushStyleColorVec4(imgui.ColText, imgui.Vec4{X: 0.75, Y: 0.1, Z: 0.1, W: 1})
		imgui.TextWrapped(pd.err)
		imgui.PopStyleColor()
	}
	// Eagle's buttons: 23 below the last row's frame (the cursor 20 below
	// it, the buttons' frame 3 lower).
	imgui.SetCursorScreenPos(imgui.Vec2{X: imgui.CursorScreenPos().X, Y: imgui.ItemRectMax().Y + px(20)})
	// OK (80), Cancel and Apply (78) at the right.
	bw := px(78)
	imgui.SetCursorPosX(imgui.WindowWidth() - px(11+78+6+78+6+80))
	done := false
	if dialogButton("OK", imgui.Vec2{X: px(80), Y: 0}) || enterPressed() {
		done = pd.apply()
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		done = true
	}
	imgui.SameLine()
	if dialogButton("Apply", imgui.Vec2{X: bw, Y: 0}) && pd.apply() {
		pd.load()
	}
	if pd.classes {
		// Over this dialog, as Eagle's.
		if pd.d.classDlg != nil {
			pd.d.classDlg.draw(pd.d)
		} else {
			pd.classes = false
			pd.load() // the classes may have changed
		}
	}
	if done {
		imgui.CloseCurrentPopup()
		a.propDlg = nil
	}
	imgui.EndPopup()
}

// busEditor is the Bus section of Eagle's Properties: Alias,
// Specification with Prefix Nets, then the schematic's other nets
// (Available) and the bus's (Included) with >, <, >> and << between
// them. A change sets the bus's name (alias:specification).
func (pd *propertiesDialog) busEditor(id string, label, fieldW float32, set func(string)) {
	changed := false
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Alias")
	imgui.SameLine()
	imgui.SetNextItemWidth(-1)
	if imgui.InputTextWithHint(id+"alias", "", &pd.busAlias, 0, nil) {
		changed = true
	}
	noteField("field:Alias", pd.busAlias)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Specification")
	imgui.SameLine()
	cb := imgui.CalcTextSize("Prefix Nets").X + px(14) + imgui.CurrentStyle().ItemInnerSpacing().X
	imgui.SetNextItemWidth(imgui.ContentRegionAvail().X - cb - imgui.CurrentStyle().ItemSpacing().X)
	if imgui.InputTextWithHint(id+"spec", "", &pd.busSpec, 0, nil) {
		changed = true
	}
	noteField("field:Specification", pd.busSpec)
	imgui.SameLine()
	if checkbox("Prefix Nets", &pd.busPrefix) {
		pd.busSpec = editor.BusSetPrefix(pd.busAlias, pd.busSpec, pd.busPrefix)
		changed = true
	}
	members := editor.BusMembers(pd.busSpec)
	in := map[string]bool{}
	for _, m := range members {
		in[m] = true
	}
	var avail []string
	for _, n := range pd.d.ed.SchematicNets() {
		if !in[n] {
			avail = append(avail, n)
		}
	}
	bw := px(46)
	lw := (imgui.ContentRegionAvail().X - bw - 2*imgui.CurrentStyle().ItemSpacing().X) / 2
	lh := px(192)
	list := func(title string, names []string, chosen *string) {
		// Eagle's lists: striped rows, each net with a green net glyph
		// before its name (Beagle's drawing of it).
		flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY
		if beginQtList(id+title, 1, flags, imgui.Vec2{X: lw, Y: lh}) {
			imgui.TableSetupScrollFreeze(0, 1)
			imgui.TableSetupColumn(title)
			// Eagle's header: 22 high (its rows from 23 below the list's
			// top, 18 apart).
			imgui.TableNextRowV(imgui.TableRowFlagsHeaders, px(18)) // 22 with the 4 below
			imgui.TableSetColumnIndex(0)
			imgui.SetCursorPosY(imgui.CursorPosY() + px(4)) // its text a little below the middle
			imgui.TableHeader(title)
			dl := imgui.WindowDrawList()
			for _, n := range names {
				imgui.TableNextRow()
				imgui.TableNextColumn()
				sel := *chosen == n
				qtListRowText(sel)
				p := imgui.CursorScreenPos()
				imgui.SetCursorScreenPos(imgui.Vec2{X: p.X + px(36), Y: p.Y})
				// Rows 18 apart, as Eagle's with their 16 pixel net icons.
				imgui.PushStyleVarVec2(imgui.StyleVarSelectableTextAlign, imgui.Vec2{X: 0, Y: 0.5})
				if selectableV(n+"##"+title, sel, imgui.SelectableFlagsSpanAllColumns, imgui.Vec2{X: 0, Y: px(18)}) {
					*chosen = n
				}
				imgui.PopStyleVar()
				qtListRowTextEnd(sel)
				green := col(rgb(0, 160, 0))
				if sel {
					green = col(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
				}
				y := p.Y + px(1) + imgui.TextLineHeight() - px(4)
				dl.AddLineArgs(imgui.Vec2{X: p.X + px(16), Y: y - px(3)}, imgui.Vec2{X: p.X + px(16), Y: y}, green, px(1))
				dl.AddLineArgs(imgui.Vec2{X: p.X + px(16), Y: y}, imgui.Vec2{X: p.X + px(25), Y: y}, green, px(1))
			}
			endQtList()
		}
	}
	list("Available", avail, &pd.busAvail)
	imgui.SameLine()
	imgui.BeginGroup()
	// Eagle's buttons: 26 high, 46 apart, the first 14 below the lists'
	// top.
	imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: imgui.CurrentStyle().ItemSpacing().X, Y: px(20)})
	imgui.SetCursorPosY(imgui.CursorPosY() + px(14))
	add := func(names []string) {
		parts := pd.busSpec
		for _, n := range names {
			if parts != "" {
				parts += ","
			}
			parts += n
		}
		pd.busSpec, changed = parts, true
	}
	remove := func(drop map[string]bool) {
		var keep []string
		for _, m := range members {
			if !drop[m] {
				keep = append(keep, m)
			}
		}
		pd.busSpec, changed = strings.Join(keep, ","), true
	}
	if dialogButton(">"+id, imgui.Vec2{X: bw, Y: px(26)}) && pd.busAvail != "" && !in[pd.busAvail] {
		add([]string{pd.busAvail})
	}
	if dialogButton("<"+id, imgui.Vec2{X: bw, Y: px(26)}) && in[pd.busIncl] {
		remove(map[string]bool{pd.busIncl: true})
	}
	if dialogButton(">>"+id, imgui.Vec2{X: bw, Y: px(26)}) && len(avail) > 0 {
		add(avail)
	}
	if dialogButton("<<"+id, imgui.Vec2{X: bw, Y: px(26)}) && len(members) > 0 {
		remove(in)
	}
	imgui.PopStyleVar()
	imgui.EndGroup()
	imgui.SameLine()
	list("Included", members, &pd.busIncl)
	if changed {
		set(editor.BusName(pd.busAlias, pd.busSpec))
	}
}

func yesNo(b bool) string { return map[bool]string{true: "yes", false: "no"}[b] }

// dialogLayerSwatch draws a layer's color square at min, a combo's height.
func (d *drawingTab) dialogLayerSwatch(dl *imgui.DrawList, min imgui.Vec2, n int) {
	s := imgui.FrameHeight()
	in := float32(3)
	a, b := imgui.Vec2{X: min.X + in, Y: min.Y + in}, imgui.Vec2{X: min.X + s - in, Y: min.Y + s - in}
	if info, ok := d.canvas.Layers[n]; ok && info.Fill != 1 {
		// A patterned layer: its pattern in its color on black, framed in
		// its color (Eagle's tRestrict: dots).
		drawFillIn(dl, a, b, info.Fill, imgui.ColorU32Vec4(imgui.Vec4{W: 1}), d.layerColor(n))
		return
	}
	dl.AddRectFilled(a, b, d.layerColor(n))
	dl.AddRect(a, b, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}))
}

// attributeSourceIcon draws where an attribute comes from, in the cell
// begun, as Eagle shows it but in Beagle's own pictures, 10 x 13 from 8
// in: a book for the library's (the device's technology), a package with
// its pins for one added in the board, a gate for one added in the
// schematic.
func attributeSourceIcon(from string) {
	at := imgui.CursorScreenPos()
	pad := imgui.CurrentStyle().CellPadding().X
	o := imgui.Vec2{X: at.X - pad + px(8), Y: at.Y + px(1.5)}
	dl := imgui.WindowDrawList()
	p := func(x, y float32) imgui.Vec2 { return imgui.Vec2{X: o.X + px(x), Y: o.Y + px(y)} }
	dark, mid := col(rgb(96, 96, 96)), col(rgb(150, 150, 150))
	switch from {
	case "library":
		dl.AddRectFilled(p(1, 0), p(10, 11), mid)
		dl.AddRectFilled(p(0, 0), p(1.5, 13), dark)
		dl.AddRectFilled(p(1.5, 11), p(10, 12), col(rgb(220, 220, 220)))
		dl.AddRectFilled(p(1.5, 12), p(10, 13), dark)
	case "board":
		dl.AddRect(p(0, 3), p(10, 10), dark)
		for _, x := range []float32{1.5, 4.5, 7.5} {
			dl.AddRectFilled(p(x, 1), p(x+1.5, 3), dark)
			dl.AddRectFilled(p(x, 10), p(x+1.5, 12), dark)
		}
	case "schematic":
		dl.AddLine(p(2, 2), p(2, 11), dark)
		dl.AddLine(p(2, 2), p(5, 2), dark)
		dl.AddLine(p(2, 11), p(5, 11), dark)
		dl.PathArcTo(p(5, 6.5), px(4.5), -math.Pi/2, math.Pi/2)
		dl.PathStroke(dark)
		dl.AddLine(p(0, 4.5), p(2, 4.5), dark)
		dl.AddLine(p(0, 8.5), p(2, 8.5), dark)
		dl.AddLine(p(9.5, 6.5), p(11, 6.5), dark)
	}
	imgui.Dummy(imgui.Vec2{X: px(10), Y: px(13)})
}

// attributeHeaders is the Attributes list's header row as Eagle's: 22
// high (23 with the frame above it), each name centred in its column, a
// light rule at each column's right, and Qt's sort mark (a small
// chevron) over Name.
func attributeHeaders() {
	imgui.TableNextRowV(imgui.TableRowFlagsHeaders, px(23))
	dl := imgui.WindowDrawList()
	rule := col(rgb(229, 229, 229))
	n := imgui.TableGetColumnCount()
	for i := int32(0); i < n; i++ {
		if !imgui.TableSetColumnIndex(i) {
			continue
		}
		name := imgui.TableGetColumnNameIntV(i)
		at := imgui.CursorScreenPos()
		w := imgui.ContentRegionAvail().X
		pad := imgui.CurrentStyle().CellPadding().X
		top := at.Y
		x := float32(math.Floor(float64(at.X + w + pad)))
		if i+1 == n {
			x-- // inside the frame
		}
		dl.AddRectFilled(imgui.Vec2{X: x, Y: top}, imgui.Vec2{X: x + 1, Y: top + px(22)}, rule)
		if i == 0 {
			// Sorted by name.
			cx, y := at.X+w/2, top+px(2)
			mark := col(rgb(100, 100, 100))
			dl.AddLine(imgui.Vec2{X: cx - px(3), Y: y}, imgui.Vec2{X: cx, Y: y + px(3)}, mark)
			dl.AddLine(imgui.Vec2{X: cx, Y: y + px(3)}, imgui.Vec2{X: cx + px(3.5), Y: y - px(0.5)}, mark)
		}
		tw := imgui.CalcTextSize(name).X
		imgui.SetCursorScreenPos(imgui.Vec2{X: at.X + max(0, (w-tw)/2), Y: top + px(5)})
		imgui.TextUnformatted(name)
	}
}

// compactRow reports whether a property's row is one of Eagle's 20
// pixels high: a check box or plain text.
func compactRow(p editor.Property) bool { return p.Widget == "check" || p.Widget == "label" }

// notePropCombo registers the combo about to be drawn at the cursor
// ("dlg:combo:Style") for scripted clicks.
func notePropCombo(name string, w float32) {
	min := imgui.CursorScreenPos()
	noteButton("dlg:combo:"+name, min, min.Add(imgui.Vec2{X: w, Y: imgui.FrameHeight()}))
}
