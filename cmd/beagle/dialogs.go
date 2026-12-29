package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/command"
	"beagle/internal/editor"
	"beagle/internal/layers"
	"beagle/internal/rules"
)

type layerRow struct {
	info     layers.Info
	visible  bool
	selected bool
}

// layerDialog is DISPLAY's Visible Layers dialog, laid out like Eagle's: a
// filter, the layers with an eye to show or hide each, their number,
// color and name; rows can be selected and shown or hidden together.
type layerDialog struct {
	rows    []layerRow
	opened  bool
	filter  int32
	last    int // last clicked row, for Shift+click ranges
	newNum  int32
	newName string
	newOpen bool
	set     string // the layer set chosen (Remove Set removes it)
	setName string // New Set's name
	setOpen bool
	orig    string // DISPLAY of the layers shown when it opened (Cancel)
	shown   string // DISPLAY of the layers the drawing shows now
}

// Eagle's filters: all layers, those with objects, those without, and the
// signal layers of the stack.
var layerFilters = []string{"All Layers", "Used Layers", "Unused Layers", "Routable Layers"}

func newLayerDialog(d *drawingTab) *layerDialog {
	ld := &layerDialog{newNum: 100, last: -1}
	for _, l := range layers.FromDrawing(d.ed.File.Drawing) {
		if !inStackup(d, l.Number) {
			continue
		}
		ld.rows = append(ld.rows, layerRow{info: l, visible: l.Visible})
	}
	ld.orig = ld.display()
	ld.shown = ld.orig
	return ld
}

// display is the DISPLAY command showing the layers checked.
func (ld *layerDialog) display() string {
	var b strings.Builder
	b.WriteString("DISPLAY NONE")
	for _, r := range ld.rows {
		if r.visible {
			b.WriteString(" " + strconv.Itoa(r.info.Number))
		}
	}
	b.WriteString(";")
	return b.String()
}

// ShowLayers opens the dialog (editor.LayersUI: DISPLAY without parameters).
func (d *drawingTab) ShowLayers(e *editor.Editor) { d.layerDlg = newLayerDialog(d) }

// draw shows the dialog. As in Eagle, the drawing shows each change at
// once (with DISPLAY, so scripts and the dialog share one path); OK keeps
// it, Cancel goes back to the layers shown when the dialog opened.
func (ld *layerDialog) draw(d *drawingTab) {
	if !ld.opened {
		imgui.OpenPopupStr("Visible Layers")
		ld.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(424, 806), imgui.CondAppearing)
	if !beginModal("Visible Layers", nil, 0) {
		// Closed from its title bar: as Cancel.
		if ld.shown != ld.orig {
			d.exec(ld.orig)
		}
		d.layerDlg = nil
		return
	}
	used := map[int]bool{}
	for _, it := range d.sc.Items {
		used[it.Layer] = true
	}
	// Eagle's layout: an untitled group box from 11, 29 to 17 above the
	// bottom, holding the filter,
	// the list (558 high), New Layer, Show and Hide Layers, the layer
	// sets; OK and Cancel under it.
	org := imgui.CursorScreenPos().Sub(imgui.CurrentStyle().WindowPadding())
	at := func(x, y float32) { imgui.SetCursorScreenPos(org.Add(imgui.Vec2{X: px(x), Y: px(y)})) }
	inW := imgui.WindowWidth()
	inH := imgui.WindowHeight()
	if imgui.CurrentIO().ConfigFlags()&imgui.ConfigFlagsViewportsEnable == 0 {
		inH -= imgui.FrameHeight() // imgui's title bar
	}
	gw, gh := inW-px(22), inH-px(29+54)
	extra := float32(0)
	if ld.newOpen {
		extra += 30
	}
	if ld.setOpen {
		extra += 30
	}
	at(11, 29)
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: px(10), Y: px(10)})
	beginGroupBox("##layerpanel", imgui.Vec2{X: gw, Y: gh})
	imgui.PopStyleVar()
	g := imgui.CursorScreenPos().Sub(imgui.Vec2{X: px(10), Y: px(10)})
	gat := func(x, y float32) { imgui.SetCursorScreenPos(g.Add(imgui.Vec2{X: px(x), Y: px(y)})) }
	gat(10, 16)
	imgui.Text("Filter:")
	gat(50, 11)
	imgui.SetNextItemWidth(px(116))
	comboStrarr("##filter", &ld.filter, layerFilters, int32(len(layerFilters)))
	gat(10, 43)
	tableH := gh - px(43+83) - px(extra) // 558 in Eagle's 684 pixel panel
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY | imgui.TableFlagsBordersInnerV
	if imgui.BeginTableV("layers", 4, flags, imgui.Vec2{X: gw - px(20), Y: tableH}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("##eye", imgui.TableColumnFlagsWidthFixed, px(26), 0)
		imgui.TableSetupColumnV("#", imgui.TableColumnFlagsWidthFixed, px(40), 0)
		imgui.TableSetupColumnV("##color", imgui.TableColumnFlagsWidthFixed, px(26), 0)
		imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthStretch, 0, 0)
		imgui.TableHeadersRow()
		dl := imgui.WindowDrawList()
		startDone := false
		for i := range ld.rows {
			r := &ld.rows[i]
			switch ld.filter {
			case 1:
				if !used[r.info.Number] {
					continue
				}
			case 2:
				if used[r.info.Number] {
					continue
				}
			case 3:
				if r.info.Number > 16 {
					continue
				}
			}
			imgui.TableNextRow()
			imgui.TableNextColumn()
			// The eye: click to show or hide the layer.
			p := imgui.CursorScreenPos()
			s := imgui.FrameHeight()
			// Not for the keyboard: it goes down the rows (Qt's tree).
			imgui.PushItemFlag(imgui.ItemFlagsNoNav, true)
			if imgui.InvisibleButton(fmt.Sprintf("##eye%d", r.info.Number), imgui.Vec2{X: s, Y: imgui.TextLineHeight()}) {
				r.visible = !r.visible
			}
			noteButton("eye:"+r.info.Name, imgui.ItemRectMin(), imgui.ItemRectMax())
			imgui.PopItemFlag()
			if r.visible {
				drawEagleIcon(dl, "SHOW", imgui.Vec2{X: p.X + 2, Y: p.Y + 1}, imgui.Vec2{X: p.X + s - 4, Y: p.Y + imgui.TextLineHeight() - 1})
			}
			imgui.TableNextColumn()
			num := strconv.Itoa(r.info.Number)
			imgui.SetCursorPosX(imgui.CursorPosX() + imgui.ColumnWidth() - imgui.CalcTextSize(num).X - 4)
			imgui.TextUnformatted(num)
			imgui.TableNextColumn()
			p = imgui.CursorScreenPos()
			h := imgui.TextLineHeight()
			col := d.canvas.Palette.Color(r.info.Color)
			c := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: float32(col.R) / 255, Y: float32(col.G) / 255, Z: float32(col.B) / 255, W: 1})
			a, b := imgui.Vec2{X: p.X + 2, Y: p.Y + 1}, imgui.Vec2{X: p.X + h, Y: p.Y + h - 1}
			if r.info.Fill == 1 {
				dl.AddRectFilled(a, b, c)
			} else {
				// Patterned layers show diagonal lines on black, as in Eagle.
				dl.AddRectFilled(a, b, imgui.ColorConvertFloat4ToU32(imgui.Vec4{W: 1}))
				for k := float32(-h); k < h; k += 4 {
					dl.PushClipRectV(a, b, true)
					dl.AddLineArgs(imgui.Vec2{X: a.X + k, Y: b.Y}, imgui.Vec2{X: a.X + k + h, Y: a.Y}, c, 1.5)
					dl.PopClipRect()
				}
			}
			imgui.Dummy(imgui.Vec2{X: h, Y: h})
			imgui.TableNextColumn()
			if selectableV(r.info.Name+"##ln"+num, r.selected, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowOverlap, imgui.Vec2{}) {
				io := imgui.CurrentIO()
				switch {
				case io.KeyShift() && ld.last >= 0:
					lo, hi := min(ld.last, i), max(ld.last, i)
					for k := lo; k <= hi; k++ {
						ld.rows[k].selected = true
					}
				case io.KeyCtrl():
					r.selected = !r.selected
				default:
					for k := range ld.rows {
						ld.rows[k].selected = k == i
					}
				}
				ld.last = i
			}
			// The keyboard starts on the first row shown, none selected.
			if listKeyboard(!startDone) {
				for k := range ld.rows {
					ld.rows[k].selected = k == i
				}
				ld.last = i
			}
			startDone = true
		}
		imgui.EndTable()
	}
	setSelected := func(v bool) {
		for i := range ld.rows {
			if ld.rows[i].selected {
				ld.rows[i].visible = v
			}
		}
	}
	y := (43 + tableH/px(1)) + 6
	gat(10, y)
	if dialogButton("New Layer", imgui.Vec2{X: px(76), Y: 0}) {
		ld.newOpen = !ld.newOpen
	}
	gr := gw/px(1) - 10 // the panel's inside right
	gat(gr-80-6-87, y)
	if dialogButton("Show Layers", imgui.Vec2{X: px(87), Y: 0}) {
		setSelected(true)
	}
	gat(gr-80, y)
	if dialogButton("Hide Layers", imgui.Vec2{X: px(80), Y: 0}) {
		setSelected(false)
	}
	y += 41
	if ld.newOpen {
		gat(10, y-11)
		imgui.SetNextItemWidth(px(70))
		spinInt("##newnum", &ld.newNum, 1)
		imgui.SameLine()
		imgui.SetNextItemWidth(px(160))
		imgui.InputTextWithHint("##newname", "name", &ld.newName, 0, nil)
		imgui.SameLine()
		if dialogButton0("Add") && ld.newName != "" {
			d.exec(fmt.Sprintf("LAYER %d %s;", ld.newNum, ld.newName))
			orig := ld.orig
			*ld = *newLayerDialog(d)
			ld.opened, ld.orig = true, orig
		}
	}
	// Layer sets: the DISPLAY aliases (Eagle's Preset_Top, ... and the
	// user's); New Set keeps the layers shown as one, Remove Set removes the
	// one chosen.
	sets := editor.SharedSettings.Aliases["DISPLAY"]
	var setNames []string
	for n := range sets {
		setNames = append(setNames, n)
	}
	sort.Slice(setNames, func(i, j int) bool { return strings.ToUpper(setNames[i]) < strings.ToUpper(setNames[j]) })
	if ld.newOpen {
		y += 30
	}
	gat(10, y)
	imgui.SetNextItemWidth(px(121))
	shown := ld.set
	if shown == "" {
		shown = "Layer Sets"
	}
	if beginCombo("##sets", shown) {
		for _, n := range setNames {
			if selectable(n) {
				ld.set = n
				ld.applySet(sets[n])
			}
		}
		imgui.EndCombo()
	}
	gat(gr-85-6-66, y)
	if dialogButton("New Set", imgui.Vec2{X: px(66), Y: 0}) {
		ld.setOpen, ld.setName = !ld.setOpen, ""
	}
	gat(gr-85, y)
	if dialogButton("Remove Set", imgui.Vec2{X: px(85), Y: 0}) && ld.set != "" {
		delete(sets, ld.set)
		ld.set = ""
	}
	if ld.setOpen {
		gat(10, y+30)
		imgui.SetNextItemWidth(px(200))
		imgui.InputTextWithHint("##setname", "name", &ld.setName, 0, nil)
		noteField("field:Set name", ld.setName)
		imgui.SameLine()
		if dialogButton0("Add##set") && strings.TrimSpace(ld.setName) != "" {
			var b strings.Builder
			b.WriteString("None")
			for _, r := range ld.rows {
				if r.visible {
					b.WriteString(" " + strconv.Itoa(r.info.Number))
				}
			}
			if editor.SharedSettings.Aliases["DISPLAY"] == nil {
				editor.SharedSettings.Aliases["DISPLAY"] = map[string]string{}
			}
			n := strings.TrimSpace(ld.setName)
			editor.SharedSettings.Aliases["DISPLAY"][n] = b.String()
			ld.set, ld.setOpen = n, false
		}
	}
	endGroupBox()
	if s := ld.display(); s != ld.shown {
		d.exec(s)
		ld.shown = s
	}
	bw := px(80)
	right := inW/px(1) - 11
	at(right-78-6-80, inH/px(1)-38)
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || enterPressed() {
		imgui.CloseCurrentPopup()
		d.layerDlg = nil
	}
	at(right-78, inH/px(1)-37)
	if dialogButton("Cancel", imgui.Vec2{X: px(78), Y: 0}) || escPressed() {
		if ld.shown != ld.orig {
			d.exec(ld.orig)
		}
		imgui.CloseCurrentPopup()
		d.layerDlg = nil
	}
	imgui.EndPopup()
}

// applySet shows the layers of a layer set (DISPLAY parameters: NONE,
// ALL, numbers or names, "-" before one hides it).
func (ld *layerDialog) applySet(params string) {
	for _, tok := range strings.Fields(params) {
		on := true
		if strings.HasPrefix(tok, "-") && len(tok) > 1 {
			on, tok = false, tok[1:]
		}
		switch strings.ToUpper(tok) {
		case "NONE":
			for i := range ld.rows {
				ld.rows[i].visible = false
			}
			continue
		case "ALL":
			for i := range ld.rows {
				ld.rows[i].visible = true
			}
			continue
		}
		for i := range ld.rows {
			if strconv.Itoa(ld.rows[i].info.Number) == tok || strings.EqualFold(ld.rows[i].info.Name, tok) {
				ld.rows[i].visible = on
			}
		}
	}
}

var gridUnits = []string{"mic", "mm", "mil", "inch"}

// gridDialog is the Grid dialog, laid out as Eagle's: Display On/Off and
// Style Dots/Lines side by side, Size with its unit and Finest, Multiple,
// Alt with its unit and Finest, then Default, OK and Cancel. Finest and
// Default fill the fields (OK applies).
type gridDialog struct {
	opened    bool
	display   bool
	dots      bool
	size, alt string
	unit      int32
	multiple  string
	altUnit   int32
}

func unitIndex(u string) int32 {
	for i, x := range gridUnits {
		if x == u {
			return int32(i)
		}
	}
	return 3
}

// formatGrid writes a grid value as Eagle's dialog does ("0.05",
// "1.23031496e-7").
func formatGrid(v float64) string {
	s := strconv.FormatFloat(v, 'g', 9, 64)
	s = strings.Replace(s, "e-0", "e-", 1)
	return strings.Replace(s, "e+0", "e+", 1)
}

func newGridDialog(d *drawingTab) *gridDialog {
	g := d.ed.Grid()
	return &gridDialog{
		display:  g.Display,
		dots:     g.Style == "dots",
		size:     formatGrid(g.Distance.Or(0.1)),
		unit:     unitIndex(g.Unitdist.Or("inch")),
		multiple: strconv.Itoa(max(g.Multiple, 1)),
		alt:      formatGrid(g.Altdistance.Or(0.01)),
		altUnit:  unitIndex(g.Altunitdist.Or("inch")),
	}
}

// finest is Eagle's finest grid (3.125 nm) in a unit.
func finest(unit int32) string {
	return formatGrid(0.000003125 / command.UnitMM(gridUnits[unit]))
}

// draw shows the grid dialog; OK applies it with a GRID command.
func (gd *gridDialog) draw(d *drawingTab) {
	if !gd.opened {
		imgui.OpenPopupStr("Grid")
		gd.opened = true
	}
	if !beginModal("Grid", nil, imgui.WindowFlagsAlwaysAutoResize) {
		d.gridDlg = nil
		return
	}
	// Eagle's rows, from the dialog's inside top: the group boxes 32 to 67,
	// Size's field at 75, Multiple 29 below, Alt 40 below that, the buttons
	// at 190, the inside 228 high.
	top := imgui.CursorPosY() - imgui.CurrentStyle().WindowPadding().Y
	at := func(y float32) { imgui.SetCursorPosY(top + px(y)) }
	group := func(title, a, b string, first *bool) {
		imgui.BeginGroup()
		imgui.TextUnformatted(title)
		// Eagle's group boxes: 135 x 35 under their title.
		at(32)
		beginGroupBox("##"+title, imgui.Vec2{X: px(135), Y: px(35)})
		if qtRadio(a, *first) {
			*first = true
		}
		noteButton("radio:"+a, imgui.ItemRectMin(), imgui.ItemRectMax())
		// Eagle's radio buttons share the box's width.
		imgui.SameLineV(px(71), 0)
		if qtRadio(b, !*first) {
			*first = false
		}
		noteButton("radio:"+b, imgui.ItemRectMin(), imgui.ItemRectMax())
		endGroupBox()
		imgui.EndGroup()
	}
	group("Display", "On", "Off", &gd.display)
	imgui.SameLine()
	group("Style", "Dots", "Lines", &gd.dots)
	// Eagle's Grid: the labels 45 wide, fields 116, unit combos 52, Finest
	// 50.
	lx, fw := imgui.CurrentStyle().WindowPadding().X+px(49), px(116)
	row := func(label, id string, v *string, unit *int32) {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(label)
		imgui.SameLineV(lx, 0)
		imgui.SetNextItemWidth(fw)
		imgui.InputTextWithHint("##"+id, "", v, 0, nil)
		noteField("field:"+label, *v)
		if unit != nil {
			imgui.SameLine()
			imgui.SetNextItemWidth(px(52))
			old := *unit
			if comboStrarr("##"+id+"unit", unit, gridUnits, int32(len(gridUnits))) {
				// Eagle converts the value to the new unit (0.05 inch: 50 mil).
				if f, err := strconv.ParseFloat(strings.TrimSpace(*v), 64); err == nil {
					*v = formatGrid(f * command.UnitMM(gridUnits[old]) / command.UnitMM(gridUnits[*unit]))
				}
			}
			imgui.SameLine()
			if dialogButton("Finest##"+id, imgui.Vec2{X: px(50), Y: 0}) {
				*v = finest(*unit)
			}
		}
	}
	at(75)
	row("Size:", "size", &gd.size, &gd.unit)
	at(104)
	row("Multiple:", "multiple", &gd.multiple, nil)
	next := float32(144)
	if d.ed.Kind == editor.Schematic || d.ed.Kind == editor.Library && (d.ed.LibKind == "symbol" || d.ed.LibKind == "deviceset") {
		// Eagle's hint where parts are wired on the grid (not boards
		// and footprints).
		imgui.TextUnformatted("Hint:")
		imgui.SameLineV(lx, 0)
		imgui.PushTextWrapPosV(imgui.CursorPosX() + fw + 120)
		imgui.TextWrapped("It's strongly recommended to use the default grid in schematics.")
		imgui.PopTextWrapPos()
		next = (imgui.CursorPosY()-top)/px(1) + 11
	}
	at(next)
	row("Alt:", "alt", &gd.alt, &gd.altUnit)
	at(next + 46)
	if dialogButton("Default", imgui.Vec2{X: px(78), Y: 0}) {
		// GRID DEFAULT's values (a board: 50 mil, alt 5 mil).
		gd.display, gd.dots, gd.multiple = false, false, "1"
		if d.ed.Kind == editor.Board {
			gd.size, gd.unit, gd.alt, gd.altUnit = "50", unitIndex("mil"), "5", unitIndex("mil")
		} else {
			gd.size, gd.unit, gd.alt, gd.altUnit = "0.1", unitIndex("inch"), "0.01", unitIndex("inch")
		}
	}
	bw := px(80)
	imgui.SameLineV(imgui.WindowWidth()-2*bw-imgui.CurrentStyle().ItemSpacing().X-imgui.CurrentStyle().WindowPadding().X, 0)
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive()) {
		size, err1 := strconv.ParseFloat(strings.TrimSpace(gd.size), 64)
		alt, err2 := strconv.ParseFloat(strings.TrimSpace(gd.alt), 64)
		m, err3 := strconv.Atoi(strings.TrimSpace(gd.multiple))
		if err1 == nil && err2 == nil && err3 == nil {
			onoff := map[bool]string{true: "ON", false: "OFF"}[gd.display]
			style := map[bool]string{true: "DOTS", false: "LINES"}[gd.dots]
			u, au := strings.ToUpper(gridUnits[gd.unit]), strings.ToUpper(gridUnits[gd.altUnit])
			d.exec(fmt.Sprintf("GRID %s %g %d %s %s ALT %s %g;", u, size, max(m, 1), onoff, style, au, alt))
			imgui.CloseCurrentPopup()
			d.gridDlg = nil
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		imgui.CloseCurrentPopup()
		d.gridDlg = nil
	}
	imgui.EndPopup()
}

// inStackup reports whether a layer belongs in the board's layer list:
// inner copper layers only when the layer setup uses them, as Eagle lists
// them.
func inStackup(d *drawingTab, n int) bool {
	b := d.ed.File.Drawing.Board
	if b == nil || n < 2 || n > 15 {
		return true
	}
	r := rules.New()
	if b.Designrules != nil {
		r = rules.FromEagle(b.Designrules)
	}
	for _, m := range regexp.MustCompile(`\d+`).FindAllString(string(r.Get("layerSetup")), -1) {
		if v, _ := strconv.Atoi(m); v == n {
			return true
		}
	}
	return false
}
