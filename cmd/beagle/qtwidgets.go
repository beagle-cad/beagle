package main

import (
	"github.com/AllenDang/cimgui-go/imgui"
)

// Widgets drawn as Eagle's Qt widgets on Windows draw them: a check box
// and radio button beside the label, a combo box with a small triangle
// instead of imgui's filled arrow button, a spin box with stacked arrows,
// the default button framed in blue and the selected tab underlined.

var (
	qtBlue     = imgui.Vec4{X: 0, Y: 0.47, Z: 0.84, W: 1}
	qtDark     = imgui.Vec4{X: 0.2, Y: 0.2, Z: 0.2, W: 1}
	qtArrowCol = imgui.Vec4{X: 0.25, Y: 0.25, Z: 0.25, W: 1}
	// qtRim is the rim of check boxes and radio buttons, qtDot a radio
	// button's dot (Eagle's: 160 and 128 gray).
	qtRim = imgui.Vec4{X: 0.63, Y: 0.63, Z: 0.63, W: 1}
	qtDot = imgui.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	// Group boxes: a 217 gray frame round a 245 gray inside.
	qtGroupLine = imgui.Vec4{X: 217 / 255.0, Y: 217 / 255.0, Z: 217 / 255.0, W: 1}
	qtGroupBg   = imgui.Vec4{X: 245 / 255.0, Y: 245 / 255.0, Z: 245 / 255.0, W: 1}
)

// beginGroupBox begins a Qt group box's inside (its title drawn above by
// the caller): Eagle's light frame with round corners. endGroupBox ends it.
func beginGroupBox(id string, size imgui.Vec2) bool {
	imgui.PushStyleColorVec4(imgui.ColBorder, qtGroupLine)
	imgui.PushStyleColorVec4(imgui.ColChildBg, qtGroupBg)
	imgui.PushStyleVarFloat(imgui.StyleVarChildRounding, px(3))
	flags := imgui.ChildFlagsBorders | imgui.ChildFlagsAlwaysUseWindowPadding
	if size.Y == 0 {
		flags |= imgui.ChildFlagsAutoResizeY // as tall as its contents
	}
	return imgui.BeginChildStrV(id, size, flags, imgui.WindowFlagsNoScrollbar)
}

func endGroupBox() {
	imgui.EndChild()
	imgui.PopStyleVar()
	imgui.PopStyleColorV(2)
}

// col is a color with the style's alpha (dimmed while disabled).
func col(c imgui.Vec4) uint32 {
	c.W *= imgui.CurrentStyle().Alpha()
	return imgui.ColorConvertFloat4ToU32(c)
}

// qtToggle draws a check box or radio button: Eagle's 14 pixel box with
// round corners or 16 pixel circle (gray rims, white, a gray dot) and the
// label, as tall as a field so that it lines up with them.
func qtToggle(label string, on, round bool) bool {
	text := itemLabel(label)
	// As tall as the item before it on a line (a field, or another check
	// box: to line up with it), otherwise as the text: Eagle's rows of
	// check boxes are 20 pixels apart, its fields' 30.
	h := px(14) // rows of check boxes 20 apart, as Eagle's
	cur, prev := imgui.CursorScreenPos(), imgui.ItemRectMin()
	// (A label lined up with fields starts a little below the line.)
	if sameLine := cur.X > prev.X && cur.Y > prev.Y-imgui.FrameHeight() && cur.Y < prev.Y+1; sameLine {
		h = max(h, imgui.ItemRectSize().Y)
		pos := imgui.CursorScreenPos()
		imgui.SetCursorScreenPos(imgui.Vec2{X: pos.X, Y: prev.Y})
	}
	box := px(14)
	if round {
		box = px(16)
	}
	w := box
	if text != "" {
		w += imgui.CurrentStyle().ItemInnerSpacing().X + imgui.CalcTextSize(text).X
	}
	pos := imgui.CursorScreenPos()
	pressed := imgui.InvisibleButton(label, imgui.Vec2{X: w, Y: h})
	hot := imgui.IsItemHovered() || imgui.IsItemActive()
	dl := imgui.WindowDrawList()
	b0 := imgui.Vec2{X: pos.X, Y: pos.Y + (h-box)/2}
	b1 := b0.Add(imgui.Vec2{X: box, Y: box})
	border := qtRim
	if hot {
		border = qtBlue
	}
	if round {
		c := imgui.Vec2{X: (b0.X + b1.X) / 2, Y: (b0.Y + b1.Y) / 2}
		dl.AddCircleFilledV(c, box/2, col(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}), 24)
		dl.AddCircleV(c, box/2-0.5, col(border), 24, 1)
		if on {
			dl.AddCircleFilledV(c, px(3), col(qtDot), 16)
		}
	} else {
		dl.AddRectFilledV(b0, b1, col(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}), px(2), 0)
		dl.AddRectV(b0, b1, col(border), px(2), 1, 0)
		if on {
			pts := []imgui.Vec2{
				{X: b0.X + box*0.22, Y: b0.Y + box*0.52},
				{X: b0.X + box*0.42, Y: b0.Y + box*0.72},
				{X: b0.X + box*0.80, Y: b0.Y + box*0.30},
			}
			dl.AddPolylineV(&pts[0], int32(len(pts)), col(qtDark), px(1.6), 0)
		}
	}
	if text != "" {
		tp := imgui.Vec2{X: b1.X + imgui.CurrentStyle().ItemInnerSpacing().X, Y: pos.Y + (h-imgui.TextLineHeight())/2}
		dl.AddTextVec2(tp, imgui.ColorU32Col(imgui.ColText), text)
	}
	return pressed
}

// comboChevron draws a combo box's arrow at the right of its frame (the
// combo is drawn without imgui's arrow button): Eagle's is a small solid
// triangle, 6 pixels wide and 4 high, 9 pixels in from the frame's right.
func comboChevron(dl *imgui.DrawList, min imgui.Vec2, w float32) {
	comboArrow(dl, min, w, imgui.FrameHeight())
}

// comboArrow is comboChevron for a combo h pixels high.
func comboArrow(dl *imgui.DrawList, min imgui.Vec2, w, h float32) {
	c := imgui.Vec2{X: min.X + w - px(9), Y: min.Y + h/2 + px(0.5)}
	hw, hh := px(3), px(2)
	dl.AddTriangleFilled(imgui.Vec2{X: c.X - hw, Y: c.Y - hh}, imgui.Vec2{X: c.X + hw, Y: c.Y - hh},
		imgui.Vec2{X: c.X, Y: c.Y + hh}, col(qtArrowCol))
}

// spinInt is a spin box: the number's field and, at its right, the up
// and down arrows (Eagle's QSpinBox).
func spinInt(id string, v *int32, step int32) bool {
	w := imgui.CalcItemWidth()
	aw := px(16)
	h := imgui.FrameHeight()
	changed := false
	imgui.BeginGroup()
	imgui.SetNextItemWidth(max(w-aw, px(20)))
	if imgui.InputIntV(id, v, 0, 0, 0) {
		changed = true
	}
	imgui.SameLineV(0, 0)
	pos := imgui.CursorScreenPos()
	dl := imgui.WindowDrawList()
	imgui.PushItemFlag(imgui.ItemFlagsButtonRepeat, true)
	for i, dir := range []int32{1, -1} {
		imgui.SetCursorScreenPos(imgui.Vec2{X: pos.X, Y: pos.Y + float32(i)*h/2})
		if imgui.InvisibleButton(id+"##spin"+string(rune('0'+i)), imgui.Vec2{X: aw, Y: h / 2}) {
			*v += dir * step
			changed = true
		}
		mn, mx := imgui.ItemRectMin(), imgui.ItemRectMax()
		bg := imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		if imgui.IsItemActive() {
			bg = imgui.Vec4{X: 0.8, Y: 0.88, Z: 0.97, W: 1}
		} else if imgui.IsItemHovered() {
			bg = imgui.Vec4{X: 0.9, Y: 0.94, Z: 0.99, W: 1}
		}
		dl.AddRectFilledV(mn, mx, col(bg), 0, 0)
		c := imgui.Vec2{X: (mn.X + mx.X) / 2, Y: (mn.Y + mx.Y) / 2}
		s := px(3)
		if dir > 0 {
			dl.AddTriangleFilled(imgui.Vec2{X: c.X - s, Y: c.Y + s/2}, imgui.Vec2{X: c.X + s, Y: c.Y + s/2}, imgui.Vec2{X: c.X, Y: c.Y - s/2}, col(qtArrowCol))
		} else {
			dl.AddTriangleFilled(imgui.Vec2{X: c.X - s, Y: c.Y - s/2}, imgui.Vec2{X: c.X, Y: c.Y + s/2}, imgui.Vec2{X: c.X + s, Y: c.Y - s/2}, col(qtArrowCol))
		}
	}
	imgui.PopItemFlag()
	dl.AddRectV(pos, pos.Add(imgui.Vec2{X: aw, Y: h}), imgui.ColorU32Col(imgui.ColBorder), 0, 1, 0)
	imgui.EndGroup()
	return changed
}

// defaultButton is a dialog's default button (Enter presses it), framed
// in blue as Qt draws it.
func defaultButton(label string, size imgui.Vec2) bool {
	imgui.PushStyleColorVec4(imgui.ColBorder, qtBlue)
	pressed := dialogButton(label, size)
	imgui.PopStyleColor()
	mn, mx := imgui.ItemRectMin(), imgui.ItemRectMax()
	one := imgui.Vec2{X: 1, Y: 1}
	imgui.WindowDrawList().AddRectV(mn.Add(one), mx.Sub(one), col(qtBlue), imgui.CurrentStyle().FrameRounding(), 1, 0)
	return pressed
}

// boldText is a line of text in the bold face (section headings).
func boldText(s string) {
	f := uiFaces[0]
	if f == nil {
		imgui.TextUnformatted(s)
		return
	}
	p := imgui.CursorScreenPos()
	drawFaceText(imgui.WindowDrawList(), f, p, imgui.ColorU32Col(imgui.ColText), s)
	imgui.Dummy(imgui.Vec2{X: faceWidth(f, s), Y: imgui.TextLineHeight()})
}

// tabUnderline marks the selected tab as Qt does: a blue line along its
// bottom.
func tabUnderline() {
	mn, mx := imgui.ItemRectMin(), imgui.ItemRectMax()
	imgui.WindowDrawList().AddRectFilledV(imgui.Vec2{X: mn.X, Y: mx.Y - px(2)}, mx, col(qtBlue), 0, 0)
}

// qtRadio is a radio button (the caller notes it for tests).
func qtRadio(label string, on bool) bool { return qtToggle(label, on, true) }

// richText draws HTML text (<b>, <i>, <p>...) wrapped to the space left
// in the line, as Eagle's dialogs show their help texts.
func richText(html string) {
	at := imgui.CursorScreenPos()
	words, sz := richLayout(richSpans(html, true), imgui.ContentRegionAvail().X)
	drawRich(words, at, imgui.ColorU32Col(imgui.ColText))
	imgui.Dummy(imgui.Vec2{X: max(sz.X, 1), Y: max(sz.Y, 1)})
}

// beginTabPage frames a tab's page as Qt's tab widget does; endTabPage
// closes it.
func beginTabPage(id string) {
	imgui.PushStyleColorVec4(imgui.ColBorder, imgui.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1})
	imgui.BeginChildStrV(id, imgui.Vec2{}, imgui.ChildFlagsBorders|imgui.ChildFlagsAlwaysUseWindowPadding, 0)
	imgui.PopStyleColor()
}

func endTabPage() { imgui.EndChild() }

// faceWidth is the width of text in a face at the current size (the
// face pushed: the face's own CalcTextSizeA gives the regular face's
// advances, and bold words would run into the next).
func faceWidth(f *imgui.Font, text string) float32 {
	imgui.PushFont(f, 0)
	defer imgui.PopFont()
	return imgui.CalcTextSize(text).X
}

// drawFaceText draws text in a face at the current size.
func drawFaceText(dl *imgui.DrawList, f *imgui.Font, p imgui.Vec2, c uint32, text string) {
	imgui.PushFont(f, 0)
	dl.AddTextVec2(p, c, text)
	imgui.PopFont()
}

// boldArrowButton is a button showing a bold arrow up or down (Eagle's CAM
// Processor moves outputs with them); tests find it as "dlg:Up" or
// "dlg:Down".
func boldArrowButton(name string, up bool, size imgui.Vec2) bool {
	pressed := imgui.ButtonV("##"+name, size)
	noteButton("dlg:"+name, imgui.ItemRectMin(), imgui.ItemRectMax())
	mn, mx := imgui.ItemRectMin(), imgui.ItemRectMax()
	c := imgui.Vec2{X: (mn.X + mx.X) / 2, Y: (mn.Y + mx.Y) / 2}
	s := px(5)
	dir := float32(1)
	if !up {
		dir = -1
	}
	k := col(imgui.CurrentStyle().Colors()[imgui.ColText])
	dl := imgui.WindowDrawList()
	// The head, then the shaft.
	dl.AddTriangleFilled(imgui.Vec2{X: c.X, Y: c.Y - dir*s}, imgui.Vec2{X: c.X + s, Y: c.Y}, imgui.Vec2{X: c.X - s, Y: c.Y}, k)
	y0, y1 := c.Y, c.Y+dir*s
	dl.AddRectFilledV(imgui.Vec2{X: c.X - px(1.5), Y: min(y0, y1)}, imgui.Vec2{X: c.X + px(1.5), Y: max(y0, y1)}, k, 0, 0)
	return pressed
}

// boldTreeNode is treeNodeEx with a bold label (the top groups of Eagle's
// error lists).
func boldTreeNode(label string, flags imgui.TreeNodeFlags) bool {
	if uiFaces[0] == nil {
		return treeNodeEx(label, flags)
	}
	imgui.PushFont(uiFaces[0], 0)
	defer imgui.PopFont()
	return treeNodeEx(label, flags)
}

// qtSlider is Eagle's slider: a 4 pixel groove, blue up to the handle and
// gray after it, and a 14 pixel white handle with a gray rim. A click or
// drag on it sets the value; it reports a change.
func qtSlider(id string, v *int32, lo, hi int32, w float32) bool {
	h := imgui.FrameHeight()
	pos := imgui.CursorScreenPos()
	imgui.InvisibleButton(id, imgui.Vec2{X: w, Y: h})
	r := px(7)
	x0, x1 := pos.X+r, pos.X+w-r
	changed := false
	if imgui.IsItemActive() && hi > lo {
		f := (imgui.MousePos().X - x0) / (x1 - x0)
		nv := lo + int32(float32(hi-lo)*min(max(f, 0), 1)+0.5)
		if nv != *v {
			*v, changed = nv, true
		}
	}
	f := float32(0)
	if hi > lo {
		f = float32(*v-lo) / float32(hi-lo)
	}
	hx, cy := x0+(x1-x0)*f, pos.Y+h/2
	dl := imgui.WindowDrawList()
	g := px(2)
	dl.AddRectFilledV(imgui.Vec2{X: x0, Y: cy - g}, imgui.Vec2{X: x1, Y: cy + g}, col(imgui.Vec4{X: 187 / 255.0, Y: 187 / 255.0, Z: 187 / 255.0, W: 1}), g, 0)
	dl.AddRectFilledV(imgui.Vec2{X: x0, Y: cy - g}, imgui.Vec2{X: hx, Y: cy + g}, col(imgui.Vec4{X: 6 / 255.0, Y: 150 / 255.0, Z: 215 / 255.0, W: 1}), g, 0)
	c := imgui.Vec2{X: hx, Y: cy}
	dl.AddCircleFilledV(c, r, col(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}), 24)
	rim := imgui.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	if imgui.IsItemHovered() || imgui.IsItemActive() {
		rim = qtBlue
	}
	dl.AddCircleV(c, r-0.5, col(rim), 24, 1)
	return changed
}

// sectionRule is the gray rule Eagle's Properties draws above a section
// ("Net", "Bus", "Polygon"): 3 pixels of 160 gray across the dialog.
func sectionRule() {
	// Eagle's (Properties of a net wire): the rule's top 2
	// below the row above, the heading's letters 12 below it.
	p := imgui.CursorScreenPos()
	p.Y = imgui.ItemRectMax().Y + px(2)
	w := imgui.ContentRegionAvail().X
	imgui.WindowDrawList().AddRectFilled(p, imgui.Vec2{X: p.X + w, Y: p.Y + px(3)}, col(imgui.Vec4{X: 160 / 255.0, Y: 160 / 255.0, Z: 160 / 255.0, W: 1}))
	imgui.SetCursorScreenPos(imgui.Vec2{X: p.X, Y: p.Y + px(7)})
	imgui.Dummy(imgui.Vec2{X: w, Y: 0})
	imgui.SetCursorScreenPos(imgui.Vec2{X: p.X, Y: p.Y + px(7)})
}

// beginQtList begins a table drawn as Qt's item views in Eagle: rows 16
// pixels high, alternately 238 and 245 gray, the selected one blue (6
// 150 215) with white text.
func beginQtList(id string, cols int32, flags imgui.TableFlags, size imgui.Vec2) bool {
	imgui.PushStyleVarVec2(imgui.StyleVarCellPadding, imgui.Vec2{X: px(4), Y: 0})
	imgui.PushStyleColorVec4(imgui.ColTableRowBg, rgb(238, 238, 238))
	imgui.PushStyleColorVec4(imgui.ColTableRowBgAlt, rgb(245, 245, 245))
	imgui.PushStyleColorVec4(imgui.ColHeader, qtSelect)
	imgui.PushStyleColorVec4(imgui.ColHeaderHovered, qtSelect)
	imgui.PushStyleColorVec4(imgui.ColHeaderActive, qtSelect)
	if imgui.BeginTableV(id, cols, flags|imgui.TableFlagsRowBg, size, 0) {
		return true
	}
	imgui.PopStyleColorV(5)
	imgui.PopStyleVar()
	return false
}

func endQtList() {
	imgui.EndTable()
	imgui.PopStyleColorV(5)
	imgui.PopStyleVar()
}

// qtSelect is Qt's selection blue.
var qtSelect = rgb(6, 150, 215)

func rgb(r, g, b float32) imgui.Vec4 { return imgui.Vec4{X: r / 255, Y: g / 255, Z: b / 255, W: 1} }

// qtListRowText makes a selected row's text white (until
// qtListRowTextEnd).
func qtListRowText(selected bool) {
	if selected {
		imgui.PushStyleColorVec4(imgui.ColText, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	}
}

func qtListRowTextEnd(selected bool) {
	if selected {
		imgui.PopStyleColor()
	}
}

// beginQtListBox begins a list as Qt's list widgets in Eagle: white, its
// rows 16 pixels high and inset 2, the selected one blue.
func beginQtListBox(id string, size imgui.Vec2) {
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.PushStyleColorVec4(imgui.ColBorder, rgb(130, 135, 144))
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: px(2), Y: px(2)})
	imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: 0, Y: 0})
	imgui.PushStyleColorVec4(imgui.ColHeader, qtSelect)
	imgui.PushStyleColorVec4(imgui.ColHeaderHovered, rgb(229, 243, 255))
	imgui.PushStyleColorVec4(imgui.ColHeaderActive, qtSelect)
	imgui.BeginChildStrV(id, size, imgui.ChildFlagsBorders|imgui.ChildFlagsAlwaysUseWindowPadding, 0)
}

func endQtListBox() {
	imgui.EndChild()
	imgui.PopStyleColorV(5)
	imgui.PopStyleVarV(2)
}

// pushQtTable colours a table as Qt's table views in Eagle: white cells,
// 216 gray grid lines, 245 gray headers.
func pushQtTable() {
	white := imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	imgui.PushStyleColorVec4(imgui.ColTableRowBg, white)
	imgui.PushStyleColorVec4(imgui.ColTableRowBgAlt, white)
	imgui.PushStyleColorVec4(imgui.ColChildBg, white)
	imgui.PushStyleColorVec4(imgui.ColTableBorderLight, rgb(216, 216, 216))
	imgui.PushStyleColorVec4(imgui.ColTableBorderStrong, rgb(216, 216, 216))
	imgui.PushStyleColorVec4(imgui.ColTableHeaderBg, rgb(245, 245, 245))
}

func popQtTable() { imgui.PopStyleColorV(6) }

// clearButton is a field's clear button: a flat button with a gray disc
// and a white cross (Beagle's drawing of the function of Eagle's).
func clearButton(id string, size imgui.Vec2) bool {
	pressed := imgui.InvisibleButton(id, size)
	dl := imgui.WindowDrawList()
	mn, mx := imgui.ItemRectMin(), imgui.ItemRectMax()
	c := imgui.Vec2{X: (mn.X + mx.X) / 2, Y: (mn.Y + mx.Y) / 2}
	shade := rgb(110, 110, 110)
	if imgui.IsItemHovered() {
		shade = rgb(60, 60, 60)
	}
	dl.AddCircleFilledV(c, px(6.5), col(shade), 16)
	r := px(2.5)
	white := col(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	dl.AddLineArgs(imgui.Vec2{X: c.X - r, Y: c.Y - r}, imgui.Vec2{X: c.X + r, Y: c.Y + r}, white, px(1.5))
	dl.AddLineArgs(imgui.Vec2{X: c.X + r, Y: c.Y - r}, imgui.Vec2{X: c.X - r, Y: c.Y + r}, white, px(1.5))
	noteButton("dlg:clear"+id, mn, mx)
	return pressed
}

// qtHeadersRow is a table's header row 22 pixels high, as Qt's headers
// (the rows under it may be 16).
func qtHeadersRow() {
	imgui.TableNextRowV(imgui.TableRowFlagsHeaders, px(22))
	n := imgui.TableGetColumnCount()
	for i := int32(0); i < n; i++ {
		if !imgui.TableSetColumnIndex(i) {
			continue
		}
		imgui.SetCursorPosY(imgui.CursorPosY() + px(3))
		imgui.TableHeader(imgui.TableGetColumnNameIntV(i))
	}
}
