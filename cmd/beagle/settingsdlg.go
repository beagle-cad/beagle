package main

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/command"
	"beagle/internal/editor"
	"beagle/internal/layers"
	"beagle/internal/scene"
)

// setDialog is SET's dialog, laid out as Eagle's "Settings": the tabs
// Colors, DRC, Drill and Misc, then OK and Cancel. Controls with a SET
// parameter change that option; the others keep Eagle's settings-file
// preferences (Settings.Prefs).
type setDialog struct {
	opened bool
	d      *drawingTab // the drawing it was opened from (may be nil)

	// Colors: per background (black, white, colored) the background ARGB
	// and the palette indices of grid dots, grid lines, canvas, dimmed and
	// indicator.
	bg           [3]uint32
	colors       [3][5]int
	highlight    int32
	highContrast bool
	hue          int32
	usePending   bool
	pendingFill  int
	pick         [2]int // the swatch whose picker is open (background, column)

	// DRC.
	liveDRC bool
	drcFill int

	// Drill: the symbol sizes (mm), the selected row, the symbol size.
	drills         []float64
	drillSel       int
	symDia, symWid string
	drillPrompt    string // Add/Change: the value typed
	drillEditing   int    // -1: adding

	// Misc.
	checks map[string]bool
	fields map[string]string
}

// The Colors tab's columns after Palette, and their settings keys.
var setColorColumns = []struct{ title, key string }{
	{"Grid Dots", "GridColor%sBgDots"},
	{"Grid Lines", "GridColor%sBgLines"},
	{"Canvas", "Color%sBgCanvas"},
	{"Dimmed", "Color%sBgDim"},
	{"Indicator", "Color%sBgIndicator"},
}

var setBackgrounds = []string{"Black", "White", "Colored"}

// Eagle's defaults for the color indices, by background and column.
var setColorDefaults = [3][5]int{
	{51, 50, 8, 7, 24},
	{49, 51, 50, 7, 24},
	{51, 50, 8, 7, 24},
}

// The Misc tab's check boxes: label, SET parameter (or preference key with
// a leading "."), default.
var setMiscChecks = []struct {
	label, key string
	def        bool
}{
	{"Beep", "BEEP", true},
	{"Check connects", "CHECK_CONNECTS", true},
	{"Optimizing", "OPTIMIZING", true},
	{"Ratsnest processes polygons", "POLYGON_RATSNEST", true},
	{"Display pad names", "PAD_NAMES", true},
	{"Display signal names on pads", ".SignalNamesOnPads", true},
	{"Display signal names on traces", ".SignalNamesOnTraces", true},
	{"Display via lengths", ".ViaLength", true},
	{"Display drills", "DISPLAY_MODE", true},
	{"Auto end net and bus", "AUTO_END_NET", true},
	{"Auto set junction", "AUTO_JUNCTION", true},
	{"Auto set route width and drill", ".AutoSetRouteWidthAndDrill", false},
	{"Group command default on", ".GroupDefault", true},
}

// The Misc tab's fields: label, SET parameter, default, unit shown.
var setMiscFields = []struct{ label, key, def, unit string }{
	{"Min. visible text size", "MIN_TEXT_SIZE", "3", "pixel"},
	{"Min. visible grid size", "MIN_GRID_SIZE", "5", "pixel"},
	{"Catch factor", "CATCH_FACTOR", "5", "%"},
	{"Select factor", "SELECT_FACTOR", "2", "%"},
	{"Snap length", "SNAP_LENGTH", "20mil", ""},
	{"Xref label format", "XREF_LABEL_FORMAT", "%F%N/%S.%C%R", ""},
	{"Xref part format", "XREF_PART_FORMAT", "/%S.%C%R", ""},
}

// fillNames are Eagle's 16 fill styles (SET FILL_LAYER, DRC_FILL).
var fillNames = []string{"Empty", "Solid", "Line", "LtSlash", "Slash", "BkSlash", "LtBkSlash", "Hatch",
	"XHatch", "Interleave", "WideDot", "CloseDot", "Stipple1", "Stipple2", "Stipple3", "Stipple4"}

func newSetDialog(d *drawingTab) *setDialog {
	s := editor.SharedSettings
	sd := &setDialog{d: d, checks: map[string]bool{}, fields: map[string]string{}, pick: [2]int{-1, -1}}
	for i := range setBackgrounds {
		c := layers.ScreenPalette(strings.ToLower(setBackgrounds[i])).Background
		sd.bg[i] = 0xFF000000 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
		if v, err := strconv.ParseUint(strings.TrimPrefix(s.Pref(fmt.Sprintf("Palette.%d.0", i), ""), "0x"), 16, 32); err == nil {
			sd.bg[i] = uint32(v)
		}
		for j, col := range setColorColumns {
			sd.colors[i][j] = s.PrefInt(fmt.Sprintf(col.key, setBackgrounds[i]), setColorDefaults[i][j])
		}
	}
	sd.highlight = int32(s.PrefInt("HighlightValue", 128))
	sd.highContrast = s.PrefInt("HighContrast", 0) != 0
	sd.hue = int32(s.PrefInt("HueValue", -175))
	sd.usePending = s.PrefInt("UsePendingRouteFillStyle", 1) != 0
	sd.pendingFill = s.PrefInt("PendingRouteFillStyle", 0)
	sd.liveDRC = s.PrefInt("LiveDrc", 1) != 0
	sd.drcFill = 3
	if v := s.Option("DRC_FILL"); v != "" {
		if n, err := command.Match(v, fillNames); err == nil {
			sd.drcFill = indexOf(fillNames, n)
		} else if n, err := strconv.Atoi(v); err == nil {
			sd.drcFill = n
		}
	}
	for _, x := range s.DrillSymbols {
		if x > 0 {
			sd.drills = append(sd.drills, x)
		}
	}
	sd.drillSel = -1
	sd.symDia = editor.FormatClassValue(s.DrillSymbolDiameter)
	sd.symWid = s.Pref("Drill.Symbol.Width", "1mil")
	for _, c := range setMiscChecks {
		v := c.def
		if strings.HasPrefix(c.key, ".") {
			v = s.PrefInt(c.key[1:], b2i(c.def)) != 0
		} else if o := s.Option(c.key); o != "" {
			v = o == "ON" || o == "REAL"
		}
		sd.checks[c.key] = v
	}
	for _, f := range setMiscFields {
		v := s.Option(f.key)
		switch {
		case v == "":
			v = f.def
		case f.unit == "%":
			// SET takes a factor below 1, percents from 1 on.
			if x, err := strconv.ParseFloat(v, 64); err == nil && x < 1 {
				v = strconv.FormatFloat(x*100, 'g', -1, 64)
			}
		}
		sd.fields[f.key] = v
	}
	return sd
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return 0
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (sd *setDialog) draw(a *app) {
	if !sd.opened {
		imgui.OpenPopupStr("Settings")
		sd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(655, 568), imgui.CondAppearing)
	if !beginModal("Settings", nil, 0) {
		a.setDlg = nil
		return
	}
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	imgui.BeginChildStrV("##settabs", imgui.Vec2{X: 0, Y: -foot}, 0, 0)
	if imgui.BeginTabBar("##settings") {
		if beginTabItem("Colors") {
			beginTabPage("##setpage")
			sd.colorsTab()
			endTabPage()
			imgui.EndTabItem()
		}
		if beginTabItem("DRC") {
			beginTabPage("##setpage")
			sd.drcTab()
			endTabPage()
			imgui.EndTabItem()
		}
		if beginTabItem("Drill") {
			beginTabPage("##setpage")
			sd.drillTab()
			endTabPage()
			imgui.EndTabItem()
		}
		if beginTabItem("Misc") {
			beginTabPage("##setpage")
			sd.miscTab()
			endTabPage()
			imgui.EndTabItem()
		}
		imgui.EndTabBar()
	}
	imgui.EndChild()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive()) {
		if err := sd.apply(); err != "" {
			if a.firstDrawing() != nil {
				a.firstDrawing().status = err
			}
		}
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || (escPressed() && !imgui.IsPopupOpenStr("##pick")) {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		a.setDlg = nil
	}
	imgui.EndPopup()
}

// --- Colors ---------------------------------------------------------------------

func argbColor(v uint32) color.NRGBA {
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), uint8(v >> 24)}
}

func vec4(c color.NRGBA) imgui.Vec4 {
	return imgui.Vec4{X: float32(c.R) / 255, Y: float32(c.G) / 255, Z: float32(c.B) / 255, W: float32(c.A) / 255}
}

// swatch draws a color button framed as Eagle's, for tests "color:NAME".
func swatch(id string, c imgui.Vec4, disabled bool) bool {
	imgui.BeginDisabledV(disabled)
	pressed := imgui.ColorButtonV("##"+id, c, imgui.ColorEditFlagsNoTooltip|imgui.ColorEditFlagsAlphaOpaque, imgui.Vec2{X: px(22), Y: px(22)})
	imgui.EndDisabled()
	noteButton("color:"+id, imgui.ItemRectMin(), imgui.ItemRectMax())
	return pressed && !disabled
}

func (sd *setDialog) colorsTab() {
	imgui.Spacing()
	lx, cw := px(260), px(58)
	imgui.Dummy(imgui.Vec2{X: px(1), Y: px(24)})
	head := func(i int, s string) {
		imgui.SameLineV(lx+float32(i)*cw+(cw-imgui.CalcTextSize(s).X)/2-12, 0)
		imgui.TextUnformatted(s)
	}
	imgui.TextUnformatted("")
	head(0, "Palette")
	for j, c := range setColorColumns {
		head(j+1, c.title)
	}
	for i, bg := range setBackgrounds {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(bg)
		pal := layers.ScreenPalette(strings.ToLower(bg))
		imgui.SameLineV(lx, 0)
		// The white palette's background is not changed: it prints.
		if swatch(bg+" Palette", vec4(argbColor(sd.bg[i])), i == 1) {
			sd.pick = [2]int{i, 0}
			imgui.OpenPopupStr("##pick")
		}
		for j := range setColorColumns {
			imgui.SameLineV(lx+float32(j+1)*cw, 0)
			c := pal.Colors[sd.colors[i][j]%len(pal.Colors)]
			// Indicator: what Eagle draws in it is not known (Dimmed is
			// Single Layer Mode's color); Beagle keeps it unused.
			unused := j == 4
			if swatch(bg+" "+setColorColumns[j].title, vec4(color.NRGBA{c.R, c.G, c.B, c.A}), unused) {
				sd.pick = [2]int{i, j + 1}
				imgui.OpenPopupStr("##pick")
			}
			if unused && imgui.IsItemHoveredV(imgui.HoveredFlagsAllowWhenDisabled) {
				tooltip("Not in Beagle yet")
			}
		}
	}
	sd.picker()
	imgui.Spacing()
	imgui.Spacing()
	imgui.TextUnformatted("Highlight")
	beginGroupBox("##highlight", imgui.Vec2{X: px(502), Y: px(156)})
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Darker")
	imgui.SameLineV(px(100), 0)
	// Eagle disables it under High Contrast.
	imgui.BeginDisabledV(sd.highContrast)
	qtSlider("##hl", &sd.highlight, 0, 255, px(300))
	imgui.EndDisabled()
	noteField("slider:Highlight", strconv.Itoa(int(sd.highlight)))
	imgui.SameLine()
	imgui.TextUnformatted("Brighter")
	pct := fmt.Sprintf("%d %%", int(math.Round(float64(sd.highlight)*100/255)))
	imgui.SetCursorPosX(px(100) + (px(300)-imgui.CalcTextSize(pct).X)/2)
	imgui.TextUnformatted(pct)
	checkbox("High Contrast", &sd.highContrast)
	imgui.AlignTextToFramePadding()
	imgui.SetCursorPosX(px(64))
	imgui.TextUnformatted("Hue:")
	imgui.SameLine()
	imgui.BeginDisabledV(!sd.highContrast)
	qtSlider("##hue", &sd.hue, -200, 200, px(200))
	imgui.EndDisabled()
	if dialogButton0("Reset") {
		sd.highlight, sd.highContrast, sd.hue = 128, false, -175
	}
	endGroupBox()
	imgui.Spacing()
	// The wire ROUTE is drawing (Empty, the default: its outline).
	checkbox("Use different fill style for unfinished routes", &sd.usePending)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Fill style of unfinished routes")
	imgui.SameLineV(lx, 0)
	fillButton("Fill style of unfinished routes", &sd.pendingFill)
}

// picker is the popup of a color swatch: for a background, a color editor;
// otherwise the palette's 64 colors to choose from.
func (sd *setDialog) picker() {
	if !beginPopup("##pick") {
		return
	}
	i, j := sd.pick[0], sd.pick[1]
	if i < 0 {
		imgui.EndPopup()
		return
	}
	if j == 0 {
		c := vec4(argbColor(sd.bg[i]))
		rgb := [3]float32{c.X, c.Y, c.Z}
		if imgui.ColorPicker3V("##bg", &rgb, imgui.ColorEditFlagsNoAlpha) {
			sd.bg[i] = 0xFF000000 | uint32(math.Round(float64(rgb[0])*255))<<16 |
				uint32(math.Round(float64(rgb[1])*255))<<8 | uint32(math.Round(float64(rgb[2])*255))
		}
	} else {
		pal := layers.ScreenPalette(strings.ToLower(setBackgrounds[i]))
		for k := 0; k < 64; k++ {
			if k%8 != 0 {
				imgui.SameLine()
			}
			c := pal.Colors[k]
			if imgui.ColorButtonV(fmt.Sprintf("%d##p%d", k, k), vec4(color.NRGBA{c.R, c.G, c.B, c.A}),
				imgui.ColorEditFlagsAlphaPreviewHalf, imgui.Vec2{X: px(22), Y: px(22)}) {
				sd.colors[i][j-1] = k
				imgui.CloseCurrentPopup()
			}
		}
	}
	if escPressed() {
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
}

// fillButton shows a fill style as a small swatch; a click lists the 16
// styles to choose from.
func fillButton(label string, v *int) {
	id := "##fill" + label
	p := imgui.CursorScreenPos()
	if imgui.ButtonV(id, imgui.Vec2{X: px(26), Y: px(26)}) {
		imgui.OpenPopupStr("fills" + id)
	}
	noteButton("fill:"+label, imgui.ItemRectMin(), imgui.ItemRectMax())
	drawFill(imgui.WindowDrawList(), imgui.Vec2{X: p.X + px(4), Y: p.Y + px(4)}, imgui.Vec2{X: p.X + px(22), Y: p.Y + px(22)}, *v)
	if beginPopup("fills" + id) {
		for k := range fillNames {
			if k%4 != 0 {
				imgui.SameLine()
			}
			q := imgui.CursorScreenPos()
			if imgui.ButtonV(fmt.Sprintf("##f%d", k), imgui.Vec2{X: px(30), Y: px(30)}) {
				*v = k
				imgui.CloseCurrentPopup()
			}
			if imgui.IsItemHovered() {
				tooltip(fillNames[k])
			}
			drawFill(imgui.WindowDrawList(), imgui.Vec2{X: q.X + px(4), Y: q.Y + px(4)}, imgui.Vec2{X: q.X + px(26), Y: q.Y + px(26)}, k)
		}
		imgui.EndPopup()
	}
}

// drawFill paints a fill style in a square, black on white: Beagle's own
// renderings of the styles' patterns.
func drawFill(dl *imgui.DrawList, a, b imgui.Vec2, fill int) {
	drawFillIn(dl, a, b, fill, imgui.ColorU32Vec4(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}), imgui.ColorU32Vec4(imgui.Vec4{W: 1}))
}

// drawFillIn draws a fill style in ink on paper, framed in ink.
func drawFillIn(dl *imgui.DrawList, a, b imgui.Vec2, fill int, paper, ink uint32) {
	dl.AddRectFilled(a, b, paper)
	dl.PushClipRect(a, b)
	w := b.X - a.X
	line := func(x1, y1, x2, y2 float32) {
		dl.AddLineArgs(imgui.Vec2{X: a.X + x1, Y: a.Y + y1}, imgui.Vec2{X: a.X + x2, Y: a.Y + y2}, ink, 1)
	}
	diag := func(step float32, back bool) {
		for o := -w; o < w; o += step {
			if back {
				line(o, 0, o+w, w)
			} else {
				line(o, w, o+w, 0)
			}
		}
	}
	dots := func(step float32, stagger bool) {
		for y := float32(1); y < w; y += step {
			off := float32(0)
			if stagger && int(y/step)%2 == 1 {
				off = step / 2
			}
			for x := 1 + off; x < w; x += step {
				dl.AddRectFilled(imgui.Vec2{X: a.X + x, Y: a.Y + y}, imgui.Vec2{X: a.X + x + 1, Y: a.Y + y + 1}, ink)
			}
		}
	}
	switch fill {
	case 1:
		dl.AddRectFilled(a, b, ink)
	case 2:
		for y := float32(1); y < w; y += 4 {
			line(0, y, w, y)
		}
	case 3:
		diag(6, false)
	case 4:
		diag(3, false)
	case 5:
		diag(3, true)
	case 6:
		diag(6, true)
	case 7:
		for x := float32(1); x < w; x += 4 {
			line(x, 0, x, w)
			line(0, x, w, x)
		}
	case 8:
		diag(5, false)
		diag(5, true)
	case 9:
		dots(2, true)
	case 10:
		dots(5, false)
	case 11:
		dots(3, false)
	case 12, 13, 14, 15:
		dots(float32(fill-10), fill%2 == 0)
	}
	dl.PopClipRect()
	dl.AddRect(a, b, ink)
}

// --- DRC --------------------------------------------------------------------------

func (sd *setDialog) drcTab() {
	imgui.Dummy(imgui.Vec2{X: px(1), Y: px(50)})
	cx := px(520)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Live DRC")
	imgui.SameLineV(cx, 0)
	checkbox("##Live DRC", &sd.liveDRC)
	noteShown("check:Live DRC", imgui.ItemRectMin(), imgui.ItemRectMax(), sd.liveDRC)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Fill style of error polygons")
	imgui.SameLineV(cx, 0)
	fillButton("Fill style of error polygons", &sd.drcFill)
}

// --- Drill ------------------------------------------------------------------------

// drillUnit is the unit the drill list shows: the drawing's grid unit.
func (sd *setDialog) drillUnit() string {
	if sd.d != nil {
		if g := sd.d.ed.Grid(); g != nil && g.Unit.Or("") != "" {
			return g.Unit.Or("inch")
		}
	}
	return "inch"
}

func formatDrill(mm float64, unit string) string {
	s := strconv.FormatFloat(mm/command.UnitMM(unit), 'f', 8, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

func (sd *setDialog) drillTab() {
	unit := sd.drillUnit()
	imgui.TextUnformatted("Drills")
	imgui.BeginChildStrV("##drills", imgui.Vec2{X: px(340), Y: -1}, imgui.ChildFlagsBorders, 0)
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY
	if imgui.BeginTableV("drilltable", 2, flags, imgui.Vec2{X: px(256), Y: -1}, 0) {
		imgui.TableSetupColumnV("Nr", imgui.TableColumnFlagsWidthFixed, px(36), 0)
		imgui.TableSetupColumn(unit)
		imgui.TableHeadersRow()
		for i, x := range sd.drills {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			n := strconv.Itoa(i + 1)
			imgui.SetCursorPosX(imgui.CursorPosX() + imgui.ContentRegionAvail().X - imgui.CalcTextSize(n).X)
			if selectableV(fmt.Sprintf("%s##d%d", n, i), sd.drillSel == i,
				imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowDoubleClick|imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				sd.drillSel = i
				if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
					sd.drillEditing, sd.drillPrompt = i, formatDrill(x, unit)
					imgui.OpenPopupStr("Drill##value")
				}
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(formatDrill(x, unit))
		}
		imgui.EndTable()
	}
	imgui.SameLine()
	imgui.BeginGroup()
	bw := px(60)
	for i, b := range []string{"New", "Change", "Delete", "Add", "Set"} {
		imgui.Dummy(imgui.Vec2{X: 1, Y: map[bool]float32{true: 28, false: 38}[i == 0]})
		if !dialogButton(b, imgui.Vec2{X: bw, Y: 0}) {
			continue
		}
		switch b {
		case "New":
			// A new table: empty.
			sd.drills, sd.drillSel = nil, -1
		case "Change":
			if sd.drillSel >= 0 && sd.drillSel < len(sd.drills) {
				sd.drillEditing, sd.drillPrompt = sd.drillSel, formatDrill(sd.drills[sd.drillSel], unit)
				imgui.OpenPopupStr("Drill##value")
			}
		case "Delete":
			if sd.drillSel >= 0 && sd.drillSel < len(sd.drills) {
				sd.drills = append(sd.drills[:sd.drillSel], sd.drills[sd.drillSel+1:]...)
				sd.drillSel = min(sd.drillSel, len(sd.drills)-1)
			}
		case "Add":
			sd.drillEditing, sd.drillPrompt = -1, ""
			imgui.OpenPopupStr("Drill##value")
		case "Set":
			// The drills the drawing uses.
			sd.drills = sd.usedDrills()
			sd.drillSel = -1
		}
	}
	imgui.EndGroup()
	sd.drillValuePrompt(unit)
	imgui.EndChild()
	imgui.SameLine()
	imgui.BeginGroup()
	imgui.TextUnformatted("Symbols")
	imgui.BeginChildStrV("##symbols", imgui.Vec2{X: px(250), Y: 2*imgui.FrameHeightWithSpacing() + 14}, imgui.ChildFlagsBorders, 0)
	for _, f := range []struct {
		label string
		v     *string
	}{{"Diameter", &sd.symDia}, {"Width", &sd.symWid}} {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(f.label)
		imgui.SameLineV(px(64), 0)
		imgui.SetNextItemWidth(-1)
		imgui.InputTextWithHint("##"+f.label, "", f.v, 0, nil)
		noteField("field:"+f.label, *f.v)
	}
	imgui.EndChild()
	imgui.EndGroup()
}

// drillValuePrompt asks for a drill diameter (Add, Change), in the list's
// unit unless one is given.
func (sd *setDialog) drillValuePrompt(unit string) {
	if !beginModal("Drill##value", nil, imgui.WindowFlagsAlwaysAutoResize) {
		return
	}
	imgui.TextUnformatted("Diameter (" + unit + "):")
	imgui.SetNextItemWidth(px(200))
	if imgui.IsWindowAppearing() {
		imgui.SetKeyboardFocusHere()
	}
	enter := imgui.InputTextWithHint("##drillv", "", &sd.drillPrompt, imgui.InputTextFlagsEnterReturnsTrue|imgui.InputTextFlagsAutoSelectAll, nil)
	noteField("field:Diameter", sd.drillPrompt)
	ok, cancel := okCancel()
	if ok || enter {
		if mm, err := parseLength(sd.drillPrompt, unit); err == nil && mm > 0 {
			if sd.drillEditing >= 0 && sd.drillEditing < len(sd.drills) {
				sd.drills[sd.drillEditing] = mm
			} else {
				sd.drills = append(sd.drills, mm)
			}
			sort.Float64s(sd.drills)
			cancel = true
		}
	}
	if cancel {
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
}

// parseLength reads "0.8", "0.8mm" or "32mil" (a bare number in unit).
func parseLength(s, unit string) (float64, error) {
	n, err := command.ParseNumber(s)
	if err != nil {
		return 0, err
	}
	return n.ToMM(unit), nil
}

// usedDrills are the distinct drill diameters of the drawing's board.
func (sd *setDialog) usedDrills() []float64 {
	if sd.d == nil || sd.d.ed.Kind != editor.Board {
		return nil
	}
	sc := scene.Board(sd.d.ed.File.Eagle, scene.BoardOptions{})
	seen := map[int64]bool{}
	var out []float64
	for _, h := range sc.Drills {
		k := int64(math.Round(h.Dia * 1e4))
		if !seen[k] {
			seen[k] = true
			out = append(out, h.Dia)
		}
	}
	sort.Float64s(out)
	return out
}

// --- Misc -------------------------------------------------------------------------

func (sd *setDialog) miscTab() {
	// Eagle's rows are 30 pixels apart in both columns.
	pitch := px(30)
	top := imgui.CursorPosY() + 8
	for i, c := range setMiscChecks {
		imgui.SetCursorPosY(top + float32(i)*pitch)
		v := sd.checks[c.key]
		if checkbox(c.label, &v) {
			sd.checks[c.key] = v
		}
	}
	lx, fx := px(196), px(310)
	for i, f := range setMiscFields {
		imgui.SetCursorPos(imgui.Vec2{X: lx, Y: top + float32(i)*pitch})
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(f.label)
		imgui.SameLineV(fx, 0)
		imgui.SetNextItemWidth(px(265))
		v := sd.fields[f.key]
		if imgui.InputTextWithHint("##"+f.key, "", &v, 0, nil) {
			sd.fields[f.key] = v
		}
		noteField("field:"+f.label, v)
		if f.unit != "" {
			imgui.SameLine()
			imgui.TextUnformatted(f.unit)
		}
	}
}

// --- OK -----------------------------------------------------------------------------

// apply stores the dialog's settings; it returns a message for values it
// could not take.
func (sd *setDialog) apply() string {
	s := editor.SharedSettings
	for i := range setBackgrounds {
		if i != 1 {
			s.SetPref(fmt.Sprintf("Palette.%d.0", i), fmt.Sprintf("0x%08X", sd.bg[i]))
		}
		for j, col := range setColorColumns {
			s.SetPref(fmt.Sprintf(col.key, setBackgrounds[i]), strconv.Itoa(sd.colors[i][j]))
		}
	}
	s.SetPref("HighlightValue", strconv.Itoa(int(sd.highlight)))
	s.SetPref("HighContrast", strconv.Itoa(b2i(sd.highContrast)))
	s.SetPref("HueValue", strconv.Itoa(int(sd.hue)))
	s.SetPref("UsePendingRouteFillStyle", strconv.Itoa(b2i(sd.usePending)))
	s.SetPref("PendingRouteFillStyle", strconv.Itoa(sd.pendingFill))
	s.SetPref("LiveDrc", strconv.Itoa(b2i(sd.liveDRC)))
	s.Options["DRC_FILL"] = strings.ToUpper(fillNames[sd.drcFill])
	var bad []string
	s.DrillSymbols = append([]float64(nil), sd.drills...)
	if mm, err := parseLength(sd.symDia, "mm"); err == nil && mm > 0 {
		s.DrillSymbolDiameter = mm
	} else {
		bad = append(bad, "Diameter")
	}
	s.SetPref("Drill.Symbol.Width", sd.symWid)
	for _, c := range setMiscChecks {
		v := sd.checks[c.key]
		switch {
		case strings.HasPrefix(c.key, "."):
			s.SetPref(c.key[1:], strconv.Itoa(b2i(v)))
		case c.key == "DISPLAY_MODE":
			s.Options[c.key] = map[bool]string{true: "REAL", false: "NODRILL"}[v]
		default:
			s.Options[c.key] = map[bool]string{true: "ON", false: "OFF"}[v]
		}
	}
	for _, f := range setMiscFields {
		v := strings.TrimSpace(sd.fields[f.key])
		if v == "" {
			delete(s.Options, f.key)
			continue
		}
		if f.unit != "" {
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				bad = append(bad, f.label)
				continue
			}
		}
		s.Options[f.key] = v
	}
	if bad != nil {
		return "Settings: invalid " + strings.Join(bad, ", ")
	}
	return ""
}
