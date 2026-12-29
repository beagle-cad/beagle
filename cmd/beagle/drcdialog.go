package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/rules"
)

// drcDialog is the design rules dialog (DRC without parameters), laid out
// as Eagle's: tabs File, Layers, Clearance,
// Distance, Sizes, Annular Ring, Shapes, Supply, Masks and Misc, each with
// a picture of what its fields measure (Beagle's own drawings), and Check,
// Select, Cancel and Apply ("DRC *": OK, Cancel and Apply).
type drcDialog struct {
	opened   bool
	editOnly bool // DRC *: OK applies without checking
	name     string
	desc     string
	values   map[string]string // parameters as written in the file ("8mil", "0.25")
	focus    string            // the parameter whose field has the focus (the picture)
	tab      string
	merge    bool
	editDesc bool
	descText string
	err      string
	// Eagle's plausibility question (rules.Plausibility): its text while
	// it is open, what Yes does, and that action once Yes was clicked.
	plaus   string
	plausDo func()
	then    func()
}

// ShowDesignRules opens the dialog (editor.DRCUI).
func (d *drawingTab) ShowDesignRules(e *editor.Editor, editOnly bool) {
	if d.typedSemi && !editOnly {
		// "DRC;" typed with its semicolon checks at once, without the
		// dialog (Eagle 9.6.1 shows the DRC Errors window); "DRC" alone
		// opens it. The rules are checked first, as Eagle does: Yes runs
		// the DRC, No does not.
		if w := rules.FromEagle(e.DesignRules()).Plausibility(); len(w) > 0 {
			d.AskLater(editor.Question{Text: rules.PlausibilityQuestion(w), Options: []string{"Yes", "No"}, Enter: 0},
				func(c int) error {
					if c == 0 {
						e.RunDRC()
					}
					return nil
				})
			return
		}
		e.RunDRC()
		return
	}
	d.drcDlg = newDRCDialog(e)
	d.drcDlg.editOnly = editOnly
}

func newDRCDialog(e *editor.Editor) *drcDialog {
	dd := &drcDialog{values: map[string]string{}}
	dr := e.DesignRules()
	if dr == nil {
		dr = &eagle.Designrules{Name: "default"}
	}
	dd.name = dr.Name
	for _, desc := range dr.Descriptions {
		if desc.Language == "en" {
			dd.desc = desc.Text
		}
	}
	r := rules.FromEagle(dr)
	for _, n := range rules.Order {
		dd.values[n] = string(r.Get(n))
	}
	return dd
}

// title is "DRC (name)" ("Design Rules (name)" for DRC *). Eagle marks
// changed rules by adding " *" to their name ("default *"), which the file
// keeps.
func (dd *drcDialog) title() string {
	t := "DRC"
	if dd.editOnly {
		t = "Design Rules"
	}
	return fmt.Sprintf("%s (%s)###drc", t, dd.name)
}

func (dd *drcDialog) draw(d *drawingTab) {
	title := dd.title()
	if !dd.opened {
		imgui.OpenPopupStr(title)
		dd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(784, 615), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		dd.opened = false
		return
	}
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	if dd.err != "" {
		foot += imgui.TextLineHeightWithSpacing()
	}
	imgui.BeginChildStrV("##drcbody", imgui.Vec2{X: 0, Y: -foot}, 0, 0)
	if imgui.BeginTabBar("##drctabs") {
		for _, t := range []struct {
			name string
			body func(*drawingTab)
		}{
			{"File", dd.fileTab}, {"Layers", dd.layersTab}, {"Clearance", dd.clearanceTab},
			{"Distance", dd.distanceTab}, {"Sizes", dd.sizesTab}, {"Annular Ring", dd.annularTab},
			{"Shapes", dd.shapesTab}, {"Supply", dd.supplyTab}, {"Masks", dd.masksTab}, {"Misc", dd.miscTab},
		} {
			if beginTabItem(t.name) {
				if dd.tab != t.name {
					dd.tab, dd.focus = t.name, ""
				}
				beginTabPage("##drcpage")
				t.body(d)
				endTabPage()
				imgui.EndTabItem()
			}
		}
		imgui.EndTabBar()
	}
	imgui.EndChild()
	if dd.err != "" {
		imgui.TextColored(imgui.Vec4{X: 0.8, Y: 0.1, Z: 0.1, W: 1}, dd.err)
	}
	dd.buttons(d)
	dd.plausDialog()
	dd.descDialog()
	imgui.EndPopup()
}

// buttons: Check (runs the DRC), Select (a rectangle to check), Cancel and
// Apply; for DRC *, OK, Cancel and Apply.
func (dd *drcDialog) buttons(d *drawingTab) {
	if f := dd.then; f != nil {
		// Yes on the plausibility question: the button's action.
		dd.then = nil
		f()
		if d.drcDlg != dd {
			return
		}
	}
	bw := px(80)
	n := float32(4)
	if dd.editOnly {
		n = 3
	}
	sp := imgui.CurrentStyle().ItemSpacing().X
	imgui.SetCursorPosX(imgui.WindowWidth() - n*bw - (n-1)*sp - imgui.CurrentStyle().WindowPadding().X)
	sz := imgui.Vec2{X: bw, Y: 0}
	asking := dd.plaus != ""
	enter := enterPressed() && !imgui.IsAnyItemActive() && !dd.editDesc && !asking
	if dd.editOnly {
		if dialogButton("OK", sz) || enter {
			dd.checked(d, func() { dd.close(d) })
			return
		}
	} else {
		if defaultButton("Check", sz) || enter {
			dd.checked(d, func() {
				dd.close(d)
				d.ed.RunDRC()
			})
			return
		}
		imgui.SameLine()
		if dialogButton("Select", sz) {
			dd.checked(d, func() {
				// The rectangle to check is drawn in the board (two clicks).
				dd.close(d)
				d.startCommand("DRC")
				d.status = "Select the area to check: click two corners"
			})
			return
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", sz) || (escPressed() && !dd.editDesc && !asking) {
		dd.close(d)
		return
	}
	imgui.SameLine()
	if dialogButton("Apply", sz) {
		dd.checked(d, func() {})
	}
}

// checked runs a button's action once the dialog's values pass Eagle's
// plausibility check of the clearances, or once Yes is clicked on its
// question; No keeps the drawing's rules and the dialog open (Eagle 9.6.1:
// Check, Select, Apply, and OK of DRC *).
func (dd *drcDialog) checked(d *drawingTab, act func()) {
	nd, ok := dd.build(d)
	if !ok {
		return
	}
	if w := rules.FromEagle(nd).Plausibility(); len(w) > 0 {
		dd.plaus = rules.PlausibilityQuestion(w)
		dd.plausDo = func() {
			dd.set(d, nd)
			act()
		}
		return
	}
	dd.set(d, nd)
	act()
}

// plausDialog is Eagle's plausibility question, over the dialog: Yes (the
// default), No; Esc is No.
func (dd *drcDialog) plausDialog() {
	const title = "Warning###drcplaus"
	if dd.plaus != "" && !imgui.IsPopupOpenStr(title) {
		imgui.OpenPopupStr(title)
	}
	if beginModal(title, nil, imgui.WindowFlagsAlwaysAutoResize) {
		c := messageBox(iconWarning, dd.plaus, []string{"Yes", "No"}, 0)
		if c < 0 && escPressed() {
			c = 1
		}
		if c >= 0 || dd.plaus == "" {
			if c == 0 {
				dd.then = dd.plausDo
			}
			dd.plaus, dd.plausDo = "", nil
			imgui.CloseCurrentPopup()
		}
		imgui.EndPopup()
	}
}

func (dd *drcDialog) close(d *drawingTab) {
	imgui.CloseCurrentPopup()
	d.drcDlg = nil
}

// text is a parameter's field as written in the file ("8mil").
func (dd *drcDialog) text(param string, w float32) {
	v := dd.values[param]
	imgui.SetNextItemWidth(w)
	if imgui.InputTextWithHint("##"+param, "", &v, 0, nil) {
		dd.values[param] = v
	}
	noteField("field:"+param, v)
	if imgui.IsItemActive() {
		dd.focus = param
	}
}

// percent is a fraction parameter shown in percent ("0.25" as 25).
func (dd *drcDialog) percent(param string, w float32) {
	f, err := strconv.ParseFloat(strings.TrimSpace(dd.values[param]), 64)
	v := dd.values[param]
	if err == nil {
		v = strconv.FormatFloat(math.Round(f*100*1e6)/1e6, 'f', -1, 64)
	}
	imgui.SetNextItemWidth(w)
	if imgui.InputTextWithHint("##"+param, "", &v, 0, nil) {
		if p, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			dd.values[param] = strconv.FormatFloat(p/100, 'f', -1, 64)
		}
	}
	noteField("field:"+param, v)
	if imgui.IsItemActive() {
		dd.focus = param
	}
}

// check is a 0/1 parameter's check box.
func (dd *drcDialog) check(label, param string) {
	on := strings.TrimSpace(dd.values[param]) != "0"
	if checkbox(label+"##"+param, &on) {
		dd.values[param] = map[bool]string{true: "1", false: "0"}[on]
	}
}

// bit is one bit of a bit mask parameter (useDiameter) as a check box.
func (dd *drcDialog) bit(label, param string, bit int) {
	v, _ := strconv.Atoi(strings.TrimSpace(dd.values[param]))
	on := v&bit != 0
	changed := checkbox(label+"##"+param+strconv.Itoa(bit), &on)
	noteShown(fmt.Sprintf("check:%s %d", param, bit), imgui.ItemRectMin(), imgui.ItemRectMax(), on)
	if changed {
		if on {
			v |= bit
		} else {
			v &^= bit
		}
		dd.values[param] = strconv.Itoa(v)
	}
}

var padShapeNames = []struct {
	value, label string
}{{"-1", "As in library"}, {"0", "square"}, {"1", "round"}, {"2", "octagon"}}

// shape is a pad shape parameter's list (the first entry named first).
func (dd *drcDialog) shape(param, first string, w float32) {
	cur := dd.values[param]
	label := cur
	for i, s := range padShapeNames {
		if s.value == strings.TrimSpace(cur) {
			label = s.label
			if i == 0 {
				label = first
			}
		}
	}
	imgui.SetNextItemWidth(w)
	if beginCombo("##"+param, label) {
		for i, s := range padShapeNames {
			l := s.label
			if i == 0 {
				l = first
			}
			if selectableV(l+"##"+param, s.value == cur, 0, imgui.Vec2{}) {
				dd.values[param] = s.value
			}
		}
		imgui.EndCombo()
	}
	if imgui.IsItemActive() {
		dd.focus = param
	}
}

const drcPic = float32(200)
const drcField = float32(150)

// withPicture draws a tab's picture at the left and its fields at the
// right, then the help text under both.
func (dd *drcDialog) withPicture(pic string, fields func(), help []string) {
	start := imgui.CursorScreenPos()
	imgui.BeginGroup()
	dl := imgui.WindowDrawList()
	min := start
	max := min.Add(imgui.Vec2{X: drcPic, Y: drcPic})
	dl.AddRectFilled(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}))
	dl.AddRect(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.55, Y: 0.55, Z: 0.55, W: 1}))
	focus := dd.focus
	if focus == "" {
		focus = pic
	}
	drawRulePicture(dl, min, drcPic, focus)
	imgui.Dummy(imgui.Vec2{X: drcPic, Y: drcPic})
	imgui.EndGroup()
	imgui.SameLine()
	imgui.BeginGroup()
	fields()
	imgui.EndGroup()
	imgui.Spacing()
	imgui.Separator()
	for _, h := range help {
		richText(h)
		imgui.Spacing()
	}
}

// gridAt places a field at a column of the fields area (0-based).
func gridAt(x0 float32, col int) {
	imgui.SameLineV(x0+float32(col)*(fieldW+imgui.CurrentStyle().ItemSpacing().X), 0)
}

func centered(text string, x0 float32, col int) {
	w := imgui.CalcTextSize(text).X
	imgui.SameLineV(x0+float32(col)*(fieldW+imgui.CurrentStyle().ItemSpacing().X)+(fieldW-w)/2, 0)
	imgui.TextUnformatted(text)
}

// centeredBold is a heading over the fields (Eagle's "Different
// Signals").
func centeredBold(text string, x0 float32, col int) {
	w := imgui.CalcTextSize(text).X
	if uiFaces[0] != nil {
		w = faceWidth(uiFaces[0], text)
	}
	imgui.SameLineV(x0+float32(col)*(fieldW+imgui.CurrentStyle().ItemSpacing().X)+(fieldW-w)/2, 0)
	boldText(text)
}

// fieldW is the width of the fields of the tab being drawn (Eagle's
// Annular Ring fields are narrower, to make room for Diameter).
var fieldW = drcField

func (dd *drcDialog) fileTab(d *drawingTab) {
	avail := imgui.ContentRegionAvail()
	h := avail.Y - 2*imgui.FrameHeightWithSpacing() - 2*imgui.CurrentStyle().ItemSpacing().Y
	imgui.BeginChildStrV("##drcdesc", imgui.Vec2{X: 0, Y: h - imgui.FrameHeightWithSpacing()}, 0, 0)
	head, body := descriptionText(dd.desc)
	if head != "" {
		boldText(head)
		imgui.Spacing()
	}
	imgui.PushTextWrapPosV(0)
	imgui.TextWrapped(body)
	imgui.PopTextWrapPos()
	imgui.EndChild()
	bw := px(115)
	imgui.SetCursorPosX(imgui.CursorPosX() + avail.X - bw)
	if dialogButton("Edit Description...", imgui.Vec2{X: bw, Y: 0}) {
		dd.editDesc, dd.descText = true, dd.desc
	}
	imgui.Separator()
	right := imgui.CursorPosX() + avail.X
	lw, sw := px(60), px(70)
	imgui.SetCursorPosX(right - lw - sw - 2*imgui.CurrentStyle().ItemSpacing().X - imgui.CalcTextSize("merge into current settings").X - imgui.FrameHeight() - imgui.CurrentStyle().ItemInnerSpacing().X)
	checkbox("merge into current settings", &dd.merge)
	imgui.SameLine()
	if dialogButton("Load...", imgui.Vec2{X: lw, Y: 0}) && nativeDialogs {
		if f, ok := openFileDialog("Load design rules", filterFor(".dru", "Design rules"), startDir(d.ed.Path)); ok {
			verb := "LOAD"
			if dd.merge {
				verb = "MERGE"
			}
			d.exec(fmt.Sprintf("DRC %s '%s';", verb, quoteParam(f)))
			n := newDRCDialog(d.ed)
			n.opened, n.editOnly, n.tab = true, dd.editOnly, dd.tab
			*dd = *n
		}
	}
	imgui.SameLine()
	if dialogButton("Save as...", imgui.Vec2{X: sw, Y: 0}) && nativeDialogs && dd.apply(d) {
		if f, ok := saveFileDialog("Save design rules", filterFor(".dru", "Design rules"), startDir(d.ed.Path), dd.name, ".dru"); ok {
			d.exec(fmt.Sprintf("DRC SAVE '%s';", quoteParam(f)))
		}
	}
}

// descriptionText splits a rules description (HTML) into its bold heading
// and the text.
func descriptionText(html string) (head, body string) {
	s := html
	if i := strings.Index(strings.ToLower(s), "<b>"); i >= 0 {
		if j := strings.Index(strings.ToLower(s[i:]), "</b>"); j > 0 {
			head = strings.TrimSpace(s[i+3 : i+j])
			s = s[:i] + s[i+j+4:]
		}
	}
	// Paragraphs (<p>, <br>) become lines; spacing within them is joined.
	for _, t := range []string{"<p>", "<P>", "</p>", "</P>", "<br>", "<BR>", "<br/>"} {
		s = strings.ReplaceAll(s, t, "\n\n")
	}
	var paras []string
	for _, p := range strings.Split(stripTags(s), "\n\n") {
		if p = strings.Join(strings.Fields(p), " "); p != "" {
			paras = append(paras, p)
		}
	}
	return head, strings.Join(paras, "\n\n")
}

// descDialog edits the description (Edit Description...).
func (dd *drcDialog) descDialog() {
	if dd.editDesc && !imgui.IsPopupOpenStr("Edit Description") {
		imgui.OpenPopupStr("Edit Description")
	}
	imgui.SetNextWindowSizeV(dialogSize(520, 360), imgui.CondAppearing)
	if !beginModal("Edit Description", nil, 0) {
		return
	}
	imgui.InputTextMultiline("##desc", &dd.descText, imgui.Vec2{X: -1, Y: -imgui.FrameHeightWithSpacing() - 4}, 0, nil)
	if dialogButton("OK", imgui.Vec2{X: px(80), Y: 0}) {
		dd.desc, dd.editDesc = dd.descText, false
		imgui.CloseCurrentPopup()
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: px(80), Y: 0}) || escPressed() {
		dd.editDesc = false
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
}

func (dd *drcDialog) layersTab(d *drawingTab) {
	rows, vias := rules.Stack(dd.values["layerSetup"], dd.values["mtCopper"], dd.values["mtIsolate"])
	start := imgui.CursorScreenPos()
	dl := imgui.WindowDrawList()
	min := start
	max := min.Add(imgui.Vec2{X: drcPic, Y: drcPic})
	dl.AddRectFilled(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}))
	dl.AddRect(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.55, Y: 0.55, Z: 0.55, W: 1}))
	drawStack(dl, min, drcPic, rows)
	imgui.Dummy(imgui.Vec2{X: drcPic, Y: drcPic})
	imgui.SameLine()
	avail := imgui.ContentRegionAvail()
	colW := (avail.X - imgui.CurrentStyle().ItemSpacing().X) / 2
	tableH := avail.Y - 3*imgui.FrameHeightWithSpacing() - 2*imgui.TextLineHeightWithSpacing()

	imgui.BeginGroup()
	imgui.TextUnformatted("Layer Pairs:")
	if imgui.BeginTableV("##layerpairs", 3, imgui.TableFlagsBorders|imgui.TableFlagsScrollY, imgui.Vec2{X: colW, Y: tableH}, 0) {
		imgui.TableSetupColumn("Layer")
		imgui.TableSetupColumn("Material")
		imgui.TableSetupColumn("Thickness")
		imgui.TableHeadersRow()
		for i, r := range rows {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if r.Layer != 0 {
				imgui.TextUnformatted(strconv.Itoa(r.Layer))
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(r.Material)
			imgui.TableNextColumn()
			v := rules.FormatMM(r.Thickness)
			imgui.SetNextItemWidth(-1)
			if imgui.InputTextWithHint(fmt.Sprintf("##th%d", i), "", &v, imgui.InputTextFlagsEnterReturnsTrue, nil) {
				param := "mtIsolate"
				if r.Layer != 0 {
					param = "mtCopper"
				}
				dd.values[param] = setListItem(dd.values[param], r.Index, v)
			}
		}
		imgui.EndTable()
	}
	n := rules.LayerCount(dd.values["layerSetup"])
	imgui.SetNextItemWidth(px(80))
	if beginCombo("##layers", fmt.Sprintf("%d layers", n)) {
		for k := 2; k <= 16; k += 2 {
			if selectableV(fmt.Sprintf("%d layers", k), k == n, 0, imgui.Vec2{}) {
				dd.values["layerSetup"] = rules.StandardSetup(k)
			}
		}
		imgui.EndCombo()
	}
	// - and + step the layer count, as the list does.
	imgui.SameLineV(colW-2*30-imgui.CurrentStyle().ItemSpacing().X, 0)
	imgui.BeginDisabledV(n <= 2)
	if dialogButton(" - ##layers", imgui.Vec2{X: px(30), Y: 0}) {
		dd.values["layerSetup"] = rules.StandardSetup(n - 2)
	}
	imgui.EndDisabled()
	imgui.SameLine()
	imgui.BeginDisabledV(n >= 16)
	if dialogButton(" + ##layers", imgui.Vec2{X: px(30), Y: 0}) {
		dd.values["layerSetup"] = rules.StandardSetup(n + 2)
	}
	imgui.EndDisabled()
	imgui.EndGroup()

	imgui.SameLine()
	imgui.BeginGroup()
	imgui.TextUnformatted("Via Pairs:")
	if imgui.BeginTableV("##viapairs", 3, imgui.TableFlagsBorders|imgui.TableFlagsScrollY, imgui.Vec2{X: colW, Y: tableH}, 0) {
		imgui.TableSetupColumn("Type")
		imgui.TableSetupColumn("From")
		imgui.TableSetupColumn("To")
		imgui.TableHeadersRow()
		for _, v := range vias {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			imgui.TextUnformatted(v.Type)
			imgui.TableNextColumn()
			imgui.TextUnformatted(strconv.Itoa(v.From))
			imgui.TableNextColumn()
			imgui.TextUnformatted(strconv.Itoa(v.To))
		}
		imgui.EndTable()
	}
	// Blind via pairs are given in the setup (in brackets).
	imgui.SetCursorPosX(imgui.CursorPosX() + colW - 2*30 - imgui.CurrentStyle().ItemSpacing().X)
	imgui.BeginDisabled()
	imgui.ButtonV(" - ##vias", imgui.Vec2{X: px(30), Y: 0})
	noteButton("dlg:via -", imgui.ItemRectMin(), imgui.ItemRectMax())
	imgui.SameLine()
	imgui.ButtonV(" + ##vias", imgui.Vec2{X: px(30), Y: 0})
	noteButton("dlg:via +", imgui.ItemRectMin(), imgui.ItemRectMax())
	imgui.EndDisabled()
	imgui.EndGroup()

	imgui.SetCursorPosX(imgui.CursorPosX() + drcPic + imgui.CurrentStyle().ItemSpacing().X)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Setup")
	imgui.SameLine()
	dd.text("layerSetup", -1)
	imgui.SetCursorPosX(imgui.CursorPosX() + drcPic + imgui.CurrentStyle().ItemSpacing().X)
	imgui.TextUnformatted("Total Board Thickness:  " + rules.FormatMM(math.Round(rules.Thickness(rows)*1e6)/1e6))
}

// setListItem replaces the i-th of a list of values ("0.035mm 0.017mm").
func setListItem(list string, i int, v string) string {
	f := strings.Fields(list)
	for len(f) <= i {
		f = append(f, "0mm")
	}
	f[i] = strings.TrimSpace(v)
	return strings.Join(f, " ")
}

func (dd *drcDialog) clearanceTab(d *drawingTab) {
	fieldW = drcField
	defer func() { fieldW = drcField }()
	dd.withPicture("mdWireWire", func() {
		x0 := px(34)
		imgui.TextUnformatted("")
		centeredBold("Different Signals", x0, 1)
		imgui.TextUnformatted("")
		centered("Wire", x0, 0)
		row := func(label string, params ...string) {
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(label)
			for i, p := range params {
				gridAt(x0, i)
				dd.text(p, fieldW)
			}
		}
		row("Wire", "mdWireWire")
		centered("Pad", x0, 1)
		row("Pad", "mdWirePad", "mdPadPad")
		centered("Via", x0, 2)
		row("Via", "mdWireVia", "mdPadVia", "mdViaVia")
		imgui.Spacing()
		imgui.TextUnformatted("")
		centeredBold("Same Signals", x0, 1)
		imgui.TextUnformatted("")
		centered("Smd", x0, 0)
		centered("Pad", x0, 1)
		centered("Via", x0, 2)
		row("Smd", "mdSmdSmd", "mdSmdPad", "mdSmdVia")
	}, []string{
		"<b>Minimum clearance</b> between objects in signal layers.",
		"The <b>Same Signals</b> check between an <i>Smd</i> and a <i>Via</i> does not apply to <i>micro vias</i>.",
		"It does not apply either when an <i>Smd</i> and an <i>Smd</i> or <i>Pad</i> belong to the same footprint.",
		"A <b>Same Signals</b> value of 0 turns that check off.",
	})
}

func (dd *drcDialog) distanceTab(d *drawingTab) {
	dd.withPicture("mdCopperDimension", func() {
		labelled := func(label, p string) {
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(label)
			imgui.SameLineV(px(120), 0)
			dd.text(p, drcField)
		}
		labelled("Copper/Dimension", "mdCopperDimension")
		labelled("Drill/Hole", "mdDrill")
	}, []string{
		"<b>Minimum distance</b> between copper in signal layers (pads, smds and all copper connected to them) and the board outline, and between drill holes.",
		"A <b>Copper/Dimension</b> value of 0 turns that check off.",
	})
}

func (dd *drcDialog) sizesTab(d *drawingTab) {
	dd.withPicture("msWidth", func() {
		for _, f := range []struct{ label, p string }{
			{"Minimum Width", "msWidth"}, {"Minimum Drill", "msDrill"},
			{"Min. Micro Via", "msMicroVia"}, {"Min. Blind Via Ratio", "msBlindViaRatio"},
		} {
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(f.label)
			imgui.SameLineV(px(130), 0)
			dd.text(f.p, drcField)
		}
	}, []string{
		"<b>Minimum sizes</b> of objects in signal layers and of drill holes. Net classes may ask for larger widths and drills for their signals.",
		"<b>Min. Micro Via</b> is the smallest drill of a blind via one layer deep (typically 50 to 100 micron). Micro vias exist only when it is smaller than Minimum Drill (the default 9.99mm turns them off).",
		"<b>Min. Blind Via Ratio</b> is the smallest drill a blind via may have for the depth it goes through (drill = ratio x depth): a maker's aspect ratio of 1:0.5 is entered as 0.5.",
	})
}

func (dd *drcDialog) annularTab(d *drawingTab) {
	fieldW = 112
	defer func() { fieldW = drcField }()
	dd.withPicture("rvPadTop", func() {
		x0 := px(110)
		imgui.TextUnformatted("")
		centered("Min", x0, 0)
		centered("%", x0, 1)
		centered("Max", x0, 2)
		imgui.SameLineV(x0+3*(fieldW+imgui.CurrentStyle().ItemSpacing().X), 0)
		imgui.TextUnformatted("Diameter")
		row := func(group, label, suffix string, diameter int) {
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(group)
			imgui.SameLineV(x0-50, 0)
			imgui.TextUnformatted(label)
			gridAt(x0, 0)
			dd.text("rlMin"+suffix, fieldW)
			gridAt(x0, 1)
			dd.percent("rv"+suffix, fieldW)
			gridAt(x0, 2)
			dd.text("rlMax"+suffix, fieldW)
			if diameter != 0 {
				gridAt(x0, 3)
				dd.bit("", "useDiameter", diameter)
			}
		}
		row("Pads", "Top", "PadTop", 0)
		row("", "Inner", "PadInner", 2)
		row("", "Bottom", "PadBottom", 0)
		imgui.Spacing()
		row("Vias", "Outer", "ViaOuter", 0)
		row("", "Inner", "ViaInner", 16)
		imgui.Spacing()
		row("Micro Vias", "Outer", "MicroViaOuter", 0)
		row("", "Inner", "MicroViaInner", 0)
	}, []string{
		"The <b>annular ring</b> of pads and vias is a percentage of the drill diameter, kept between Min and Max. Where the pad or via itself is larger, the outer layers use its own size.",
		"With <b>Diameter</b> checked, the inner layers also use the actual pad or via diameter.",
		"<b>Micro vias</b> are blind vias one layer deep whose drill is smaller than Minimum Drill (Sizes; net classes may ask for larger drills).",
	})
}

func (dd *drcDialog) shapesTab(d *drawingTab) {
	fieldW = 125
	defer func() { fieldW = drcField }()
	dd.withPicture("srRoundness", func() {
		x0 := px(110)
		imgui.TextUnformatted("Smds")
		centered("Min", x0, 0)
		centered("%", x0, 1)
		centered("Max", x0, 2)
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("     Roundness")
		gridAt(x0, 0)
		dd.text("srMinRoundness", fieldW)
		gridAt(x0, 1)
		dd.percent("srRoundness", fieldW)
		gridAt(x0, 2)
		dd.text("srMaxRoundness", fieldW)
		imgui.Spacing()
		imgui.TextUnformatted("Pads")
		w := 3*fieldW + 2*imgui.CurrentStyle().ItemSpacing().X
		imgui.SameLineV(x0+(w-imgui.CalcTextSize("Shape").X)/2, 0)
		imgui.TextUnformatted("Shape")
		for _, s := range []struct{ label, p, first string }{
			{"Top", "psTop", "As in library"}, {"Bottom", "psBottom", "As in library"}, {"First", "psFirst", "Not special"},
		} {
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted("     " + s.label)
			imgui.SameLineV(x0, 0)
			dd.shape(s.p, s.first, w)
		}
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("     Elongation %")
		gridAt(x0, 0)
		dd.text("psElongationLong", fieldW)
		gridAt(x0, 1)
		dd.text("psElongationOffset", fieldW)
	}, []string{"Shapes of pads and smds."})
}

func (dd *drcDialog) supplyTab(d *drawingTab) {
	dd.withPicture("slThermalIsolate", func() {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("Thermal isolation")
		imgui.SameLineV(px(120), 0)
		dd.text("slThermalIsolate", drcField)
		imgui.Spacing()
		dd.check("Generate thermals for vias", "slThermalsForVias")
	}, []string{
		"<b>Thermal isolation</b> is the gap left around pads when they are cut out of signal polygons.",
		"With <b>Generate thermals for vias</b>, vias connect to signal polygons through thermals too.",
	})
}

func (dd *drcDialog) masksTab(d *drawingTab) {
	fieldW = drcField
	defer func() { fieldW = drcField }()
	dd.withPicture("mvStopFrame", func() {
		x0 := px(50)
		imgui.TextUnformatted("")
		centered("Min", x0, 0)
		centered("%", x0, 1)
		centered("Max", x0, 2)
		row := func(label, suffix string) {
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(label)
			gridAt(x0, 0)
			dd.text("mlMin"+suffix, fieldW)
			gridAt(x0, 1)
			dd.percent("mv"+suffix, fieldW)
			gridAt(x0, 2)
			dd.text("mlMax"+suffix, fieldW)
		}
		row("Stop", "StopFrame")
		row("Cream", "CreamFrame")
		imgui.Spacing()
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("Limit")
		gridAt(x0, 0)
		dd.text("mlViaStopLimit", fieldW)
	}, []string{
		"<b>Mask sizes</b> are a percentage of the smaller dimension of smds, pads and vias, kept between Min and Max.",
		"<b>Stop masks</b> are made for smds, pads, and the vias whose drill is larger than Limit.",
		"<b>Cream masks</b> are made for smds only.",
	})
}

func (dd *drcDialog) miscTab(d *drawingTab) {
	for _, c := range []struct{ label, p string }{
		{"Check font", "checkFont"}, {"Check angle", "checkAngle"}, {"Check restrict", "checkRestrict"},
		{"Check stop mask", "checkStop"}, {"Check values layers", "checkValues"}, {"Check names layers", "checkNames"},
		{"Check for wire stubs", "checkWireStubs"}, {"Check width of polygons", "checkPolygonWidth"},
	} {
		dd.check(c.label, c.p)
	}
	imgui.Spacing()
	imgui.Separator()
	imgui.Spacing()
	for _, f := range []struct{ label, p string }{
		{"Max. length difference in differential pairs", "dpMaxLengthDifference"},
		{"Gap factor for meanders in differential pairs", "dpGapFactor"},
	} {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(f.label)
		imgui.SameLineV(px(300), 0)
		dd.text(f.p, drcField)
	}
	imgui.TextWrapped("The gap factor times the clearance of the differential pair is the distance between the loops of a meander.")
}

// apply stores the edited rules in the board (one undo step); it reports
// false when a value is missing.
func (dd *drcDialog) apply(d *drawingTab) bool {
	nd, ok := dd.build(d)
	if ok {
		dd.set(d, nd)
	}
	return ok
}

// build makes the rules the dialog shows (false, with dd.err, for a
// missing value).
func (dd *drcDialog) build(d *drawingTab) (*eagle.Designrules, bool) {
	old := d.ed.DesignRules()
	nd := &eagle.Designrules{Name: strings.TrimSpace(dd.name)}
	if nd.Name == "" {
		nd.Name = "default"
	}
	if old != nil {
		for _, desc := range old.Descriptions {
			c := *desc
			if c.Language == "en" {
				c.Text = dd.desc
			}
			nd.Descriptions = append(nd.Descriptions, &c)
		}
	}
	for _, n := range rules.Order {
		v := strings.TrimSpace(dd.values[n])
		if v == "" {
			dd.err = "Missing value for " + n
			return nil, false
		}
		nd.Params = append(nd.Params, &eagle.Param{Name: n, Value: v})
	}
	dd.err = ""
	return nd, true
}

// set stores built rules in the board (one undo step) when they changed.
func (dd *drcDialog) set(d *drawingTab, nd *eagle.Designrules) {
	if old := d.ed.DesignRules(); old == nil || !sameRules(old, nd) {
		// Changed rules are marked in their name (Eagle: "default *").
		if !strings.HasSuffix(nd.Name, " *") {
			nd.Name += " *"
			dd.name = nd.Name
		}
		d.ed.SetDesignRules(nd)
	}
}

func sameRules(a, b *eagle.Designrules) bool {
	if a.Name != b.Name || len(a.Params) != len(b.Params) || len(a.Descriptions) != len(b.Descriptions) {
		return false
	}
	for i := range a.Params {
		if a.Params[i].Name != b.Params[i].Name || a.Params[i].Value != b.Params[i].Value {
			return false
		}
	}
	for i := range a.Descriptions {
		if a.Descriptions[i].Language != b.Descriptions[i].Language || a.Descriptions[i].Text != b.Descriptions[i].Text {
			return false
		}
	}
	return true
}

// quoteParam doubles single quotes for a quoted command parameter.
func quoteParam(s string) string { return strings.ReplaceAll(s, "'", "''") }
