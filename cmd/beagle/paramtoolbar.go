package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// The parameter toolbar's command sections, as Eagle 9.6.1's: its labels
// ("Width:", "Style:"...), value fields with a list of common values
// (Eagle's editable combo boxes, in the grid's unit), and its choices.
// Each control sets the parameter for the objects drawn next, without
// ending the command; the automation API knows them as "field:Width:",
// "combo:##Style:" (a field's list too), "radio:Solid"...

// paramField is a value field with its list: label, the value shown, the
// common values offered, the field's width (Eagle's edit's). With a list
// it is Eagle's editable combo box: the field inside a frame 33 wider,
// Qt's arrow at its right opening the list. It returns the new text when
// one was entered or chosen.
func paramField(label, value string, presets []string, width float32) (string, bool) {
	tbLabel(label)
	id := "##pf" + label
	buf := value
	at, h := imgui.CursorScreenPos(), imgui.FrameHeight()
	w := px(width)
	if len(presets) > 0 {
		w += px(33)
		imgui.PushStyleVarFloat(imgui.StyleVarFrameBorderSize, 0)
	}
	imgui.SetNextItemWidth(w)
	if len(presets) > 0 {
		imgui.SetNextItemWidth(w - px(28))
	}
	enter := imgui.InputTextWithHint(id, "", &buf, imgui.InputTextFlagsEnterReturnsTrue|imgui.InputTextFlagsAutoSelectAll, nil)
	noteField("field:"+label, value)
	got, ok := "", false
	if (enter || imgui.IsItemDeactivatedAfterEdit()) && buf != value {
		got, ok = buf, true
	}
	if len(presets) == 0 {
		return got, ok
	}
	imgui.PopStyleVar()
	imgui.SameLineV(0, 0)
	dl := imgui.WindowDrawList()
	arrowAt := imgui.CursorScreenPos()
	if imgui.InvisibleButton("##"+label, imgui.Vec2{X: at.X + w - arrowAt.X, Y: h}) {
		imgui.OpenPopupStr("list" + id)
	}
	noteButton("combo:##"+label, imgui.ItemRectMin(), imgui.ItemRectMax())
	dl.AddRectFilled(arrowAt, imgui.Vec2{X: at.X + w, Y: at.Y + h}, col(imgui.CurrentStyle().Colors()[imgui.ColFrameBg]))
	border := imgui.CurrentStyle().Colors()[imgui.ColBorder]
	if imgui.IsItemHovered() || imgui.IsPopupOpenStr("list"+id) {
		border = qtBlue
	}
	dl.AddRect(at, imgui.Vec2{X: at.X + w, Y: at.Y + h}, col(border))
	comboArrow(dl, at, w, h)
	imgui.SetNextWindowPos(imgui.Vec2{X: at.X, Y: at.Y + h})
	imgui.SetNextWindowSizeConstraints(imgui.Vec2{X: w, Y: 0}, imgui.Vec2{X: 1e4, Y: 1e4})
	if beginPopup("list" + id) {
		for _, p := range presets {
			if selectableV(p+id, p == value, 0, imgui.Vec2{}) {
				got, ok = p, true
				imgui.CloseCurrentPopup()
			}
		}
		imgui.EndPopup()
	}
	return got, ok
}

// paramChoice is a list of choices (Eagle's combo boxes without an edit
// field): the label, the current choice, the choices.
func paramChoice(label, cur string, choices []string, width float32) (string, bool) {
	tbLabel(label)
	imgui.SetNextItemWidth(px(width))
	got, changed := "", false
	id := label
	if id == "" {
		id = "choice"
	}
	if beginCombo("##"+id, cur) {
		for _, c := range choices {
			if selectableV(c+"##"+id, c == cur, 0, imgui.Vec2{}) {
				got, changed = c, c != cur
			}
		}
		imgui.EndCombo()
	}
	return got, changed
}

// paramIconToggle is an icon check box with a state (on), reporting a
// click.
func paramIconToggle(label string, on bool) bool {
	tbKind("icon")
	tbNextV(false, 0)
	r := iconToggle(label, on, paramIcons[label])
	noteShown("check:"+label, imgui.ItemRectMin(), imgui.ItemRectMax(), on)
	return r
}

// paramIconCheck is one of Eagle's icon check boxes that stays clear:
// its click acts (BGA Autorouter opens BGA Settings). The API knows it as
// "check:<label>".
func paramIconCheck(label string) bool {
	tbKind("icon")
	tbNextV(false, 0)
	r := iconToggle(label, false, paramIcons[label])
	noteShown("check:"+label, imgui.ItemRectMin(), imgui.ItemRectMax(), false)
	return r
}

// radioGroupStart are the icon check boxes that start a group of their
// own, after a separator, where they follow other icons in Eagle's.
var radioGroupStart = map[string]bool{"Unmirrored": true, "Thermals off": true, "Drop orphans": true,
	"Flat arc caps": true, "Fanout Out": true, "Preserve Angles": true, "No rotation": true}

// paramRadio is one of a group of toggle buttons (Eagle's icon check boxes:
// Solid / Hatched / Cutout...).
func paramRadio(label string, on bool) bool {
	var r bool
	if draw := paramIcons[label]; draw != nil {
		if radioGroupStart[label] {
			tbSep()
		}
		tbKind("icon")
		tbNextV(false, 0)
		r = iconToggle(label, on, draw)
	} else {
		tbNext(true)
		r = qtRadio(label+"##pr", on)
	}
	noteShown("radio:"+label, imgui.ItemRectMin(), imgui.ItemRectMax(), on)
	return r && !on
}

// lengths are common values offered for a length (mm), shown in the
// grid's unit.
func (d *drawingTab) lengths(mms ...float64) []string { return d.ed.UnitLengths(mms) }

// lengthParam is a length field: it sets *v from what is typed or chosen.
func (d *drawingTab) lengthParam(label string, v *eagle.Coord, presets []string) bool {
	s, ok := paramField(label, d.ed.UnitLength(*v), presets, 82)
	if !ok {
		return false
	}
	c, err := d.ed.ParseUnitLength(s)
	if err != nil || c < 0 {
		d.errMsg = fmt.Sprintf("%s %q: %v", strings.TrimSuffix(label, ":"), s, err)
		return false
	}
	*v = c
	return true
}

// percentParam is a percentage field ("8 %").
func percentParam(label string, v *int, presets []int, max int) {
	var ps []string
	for _, p := range presets {
		ps = append(ps, fmt.Sprintf("%d %%", p))
	}
	s, ok := paramField(label, fmt.Sprintf("%d %%", *v), ps, 31)
	if !ok {
		return
	}
	n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%")))
	if err == nil && n >= 0 && n <= max {
		*v = n
	}
}

var (
	wireBends  = []string{"0: one bend, horizontal first", "1: horizontal, then 45°", "2: straight", "3: 45°, then horizontal", "4: one bend, vertical first", "5: arc, then straight", "6: straight, then arc", "7: free"}
	wireStyles = []string{"continuous", "longdash", "shortdash", "dashdot"}
	textAligns = []string{"bottom-left", "bottom-center", "bottom-right", "center-left", "center", "center-right", "top-left", "top-center", "top-right"}
	textFonts  = []string{"vector", "proportional", "fixed"}
	viaShapes  = []string{"round", "square", "octagon"}
)

// wireParams: the bend, Width: and Style: of LINE (and the net or bus
// width in a schematic).
func (d *drawingTab) wireParams(style bool) {
	e := d.ed
	d.bendParam()
	w := &e.Params.Width
	if e.Kind == editor.Schematic {
		switch e.Active() {
		case "NET":
			w = &e.Params.NetWidth
		case "BUS":
			w = &e.Params.BusWidth
		default:
			if e.Layer == 91 {
				w = &e.Params.NetWidth
			}
		}
	}
	d.lengthParam("Width:", w, d.ed.UnitLengths(editor.WidthsMM))
	if style {
		if s, ok := paramChoice("Style:", e.Params.Style, wireStyles, 100); ok {
			e.Params.Style = s
		}
	}
}

// bendParam is the wire bend (Eagle's icon combo).
func (d *drawingTab) bendParam() {
	e := d.ed
	if n, ok := bendCombo(min(max(e.Params.Bend, 0), len(wireBends)-1), wireBends); ok {
		e.Params.Bend = n // set directly so that a line in progress goes on
	}
}

// viaShapeParam is the shape of the vias placed next (Eagle's icon combo).
func (d *drawingTab) viaShapeParam() {
	e := d.ed
	cur := 0
	for i, v := range viaShapes {
		if strings.EqualFold(v, e.Params.ViaShape) {
			cur = i
		}
	}
	if n, ok := iconCombo("##viashape", cur, viaShapes, viaShapeIcon); ok {
		e.Params.ViaShape = viaShapes[n]
	}
}

// miterParams: Radius: and Straight / Round miter wire, the miter of
// the bends drawn next (Params.Miter: its size, and its sign for the
// choice: negative is straight).
func (d *drawingTab) miterParams() {
	e := d.ed
	round := e.Params.Miter > 0 || e.Params.Miter == 0 && d.miterRound
	r := eagle.FromMM(math.Abs(e.Params.Miter))
	tbSep() // Eagle's miter is a group of its own
	if d.lengthParam("Radius:", &r, d.lengths(0, 0.254, 0.3175, 0.635, 1, 1.27, 2, 2.5, 2.54, 5, 7.5, 10)) {
		e.Params.Miter = r.MM()
		if !round {
			e.Params.Miter = -e.Params.Miter
		}
	}
	set := func(rnd bool) {
		d.miterRound = rnd
		if (e.Params.Miter > 0) != rnd {
			e.Params.Miter = -e.Params.Miter
		}
	}
	if paramRadio("Straight miter wire", !round) {
		set(false)
	}
	if paramRadio("Round miter wire", round) {
		set(true)
	}
}

// dimensionParams: DIMENSION's type, Size:, Ratio:, Unit:, Precision:,
// Show:, Width: and the extension lines' Ext. Width:, Ext. Length:, Ext.
// Offset: ("auto" for 0).
func (d *drawingTab) dimensionParams() {
	e := d.ed
	for _, t := range []string{"Parallel", "Horizontal", "Vertical", "Radius", "Diameter", "Angle", "Leader"} {
		cur := e.Params.DimType
		if cur == "" {
			cur = "parallel"
		}
		if paramRadio(t, strings.EqualFold(cur, t)) {
			e.Params.DimType = strings.ToLower(t)
		}
	}
	d.lengthParam("Size:", &e.Params.TextSize, d.ed.UnitLengths(editor.TextSizesMM))
	percentParam("Ratio:", &e.Params.Ratio, []int{8, 10, 12, 15, 18, 20}, 31)
	if s, ok := paramChoice("Unit:", e.Params.DimUnit, []string{"mm", "mic", "mil", "inch"}, 70); ok {
		e.Params.DimUnit = s
	}
	if s, ok := paramField("Precision:", strconv.Itoa(e.Params.DimPrecision), []string{"0", "1", "2", "3", "4", "5", "6"}, 8); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n >= 0 && n <= 6 {
			e.Params.DimPrecision = n
		}
	}
	show := map[bool]string{false: "off", true: "on"}[e.Params.DimShow]
	if s, ok := paramChoice("Show:", show, []string{"off", "on"}, 60); ok {
		e.Params.DimShow = s == "on"
	}
	// Eagle's lists (in mm, shown in the grid's unit).
	d.lengthParam("Width:", &e.Params.DimWidth, d.lengths(0, 0.1, 0.127, 0.13, 0.254, 0.26))
	auto := func(label string, v *eagle.Coord, mms ...float64) {
		s, ok := paramField(label, diameterText(e, *v), append([]string{"auto"}, d.lengths(mms...)...), 82)
		if !ok {
			return
		}
		if strings.EqualFold(strings.TrimSpace(s), "auto") {
			*v = 0
		} else if c, err := e.ParseUnitLength(s); err == nil && c >= 0 {
			*v = c
		}
	}
	auto("Ext. Width:", &e.Params.DimExtWidth, 0.1, 0.127, 0.13, 0.254, 0.26)
	auto("Ext. Length:", &e.Params.DimExtLength, 1, 1.27, 2, 2.54, 3)
	auto("Ext. Offset:", &e.Params.DimExtOffset, 1, 1.27, 2, 2.54, 3)
}

// viaSizeParams: the Drill: and Diameter: ("auto": the design rules')
// of the vias placed next, the drill shown as the command will use it.
func (d *drawingTab) viaSizeParams(drill eagle.Coord) {
	e := d.ed
	if d.lengthParam("Drill:", &drill, d.lengths(0.35, 0.4, 0.5, 0.6, 0.8, 1.0, 1.2)) {
		e.SetDrill(drill)
	}
	diam := e.Params.Diameter
	if s, ok := paramField("Diameter:", diameterText(e, diam), append([]string{"auto"}, d.lengths(0.6, 0.8, 1.0, 1.2, 1.6)...), 82); ok {
		if strings.EqualFold(strings.TrimSpace(s), "auto") {
			e.Params.Diameter = 0
		} else if c, err := e.ParseUnitLength(s); err == nil {
			e.Params.Diameter = c
		}
	}
}

// netParams: NET's and BUS's bend and Style:, NET's Net class: and Pin
// Breakout (Eagle's schematic NET and BUS have no Width:).
func (d *drawingTab) netParams(net bool) {
	e := d.ed
	d.bendParam()
	if s, ok := paramChoice("Style:", e.Params.Style, wireStyles, 100); ok {
		e.Params.Style = s
	}
	if !net {
		return
	}
	d.classParam()
	tbSep() // Eagle's Pin Breakout is a group of its own
	// Pin Breakout: NETBREAKOUT's Breakout Pins dialog, then the pins
	// clicked, as Eagle's.
	if paramIconCheck("Pin Breakout") {
		d.startCommand("NETBREAKOUT;")
	}
}

// classParam: Net class: for new nets and signals.
func (d *drawingTab) classParam() {
	e := d.ed
	var names []string
	cur := ""
	for _, c := range e.ClassList() {
		s := fmt.Sprintf("%d %s", c.Number, c.Name)
		names = append(names, s)
		if c.Number == e.Params.Class {
			cur = s
		}
	}
	if s, ok := paramChoice("Net class:", cur, names, 120); ok {
		fmt.Sscan(s, &e.Params.Class)
	}
}

// textParams: Size:, Ratio:, Font: (and Align:, Line Distance: for TEXT).
func (d *drawingTab) textParams(align bool) {
	e := d.ed
	d.lengthParam("Size:", &e.Params.TextSize, d.ed.UnitLengths(editor.TextSizesMM))
	percentParam("Ratio:", &e.Params.Ratio, []int{8, 10, 12, 15, 18, 20}, 31)
	if s, ok := paramChoice("Font:", e.Params.Font, textFonts, 100); ok {
		e.Params.Font = s
	}
	if !align {
		return
	}
	if s, ok := paramChoice("Align:", e.Params.Align, textAligns, 110); ok {
		e.Params.Align = s
	}
	percentParam("Line Distance:", &e.Params.Distance, []int{40, 50, 60, 80, 100}, 250)
}

// angleParams: Angle: (a list of common angles), Without/With spin flag
// and Unmirrored/Mirrored, for the commands that place or turn objects.
func (d *drawingTab) angleParams() {
	e := d.ed
	r, ok := e.ActiveRotation()
	if !ok {
		// Nothing to turn yet: shown, as Eagle shows them, but off.
		imgui.BeginDisabled()
		defer imgui.EndDisabled()
	}
	set := func(n eagle.Rotation) {
		if err := e.SetActiveRotation(n); err != nil {
			d.errMsg = err.Error()
		}
	}
	if e.Kind == editor.Schematic {
		// A schematic's: four rotations and the mirror, no spin.
		for i, l := range []string{"No rotation", "Rotation by 90 degrees", "Rotation by 180 degrees", "Rotation by 270 degrees"} {
			a := float64(90 * i)
			if paramRadio(l, r.Angle == a) {
				r.Angle = a
				set(r)
			}
		}
		if paramRadio("Unmirrored", !r.Mirror) {
			r.Mirror = false
			set(r)
		}
		if paramRadio("Mirrored", r.Mirror) {
			r.Mirror = true
			set(r)
		}
		return
	}
	angles := []string{"0", "45", "90", "135", "180", "225", "270", "315"}
	if s, ok := paramField("Angle:", strconv.FormatFloat(r.Angle, 'g', -1, 64), angles, 22); ok {
		if a, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			r.Angle = a
			set(r)
		}
	}
	if paramRadio("Without spin flag", !r.Spin) {
		r.Spin = false
		set(r)
	}
	if paramRadio("With spin flag", r.Spin) {
		r.Spin = true
		set(r)
	}
	if paramRadio("Unmirrored", !r.Mirror) {
		r.Mirror = false
		set(r)
	}
	if paramRadio("Mirrored", r.Mirror) {
		r.Mirror = true
		set(r)
	}
}

// commandParams draws the active command's part of the parameter toolbar.
func (d *drawingTab) commandParams(cmd string) {
	e := d.ed
	switch cmd {
	case "ROTATE", "ADD", "COPY", "PASTE", "INVOKE":
		d.angleParams()
	case "MOVE":
		d.angleParams() // the object attached, as Eagle's
		if e.Kind != editor.Board {
			break
		}
		if paramRadio("Preserve Angles", !e.Params.MoveFree) {
			e.Params.MoveFree = false
		}
		if paramRadio("Free", e.Params.MoveFree) {
			e.Params.MoveFree = true
		}
		// Disconnect: the object moves alone, airwires join it again,
		// as Eagle's.
		tbSep()
		if paramIconToggle("Disconnect", e.Params.MoveDisconnect) {
			e.Params.MoveDisconnect = !e.Params.MoveDisconnect
		}
	case "DIMENSION":
		d.dimensionParams()
	case "REPOSITION", "SMASH":
		if cmd == "SMASH" {
			break
		}
		// Restore Default puts the texts back; the others place NAME, VALUE
		// or both at one of nine spots around the part, at Angle.
		whats := []struct{ label, what string }{
			{"Restore Default", ""}, {"Name", "name"}, {"Value", "value"}, {"Name & Value", "both"},
		}
		cur := whats[0].label
		var labels []string
		for _, w := range whats {
			labels = append(labels, w.label)
			if w.what == e.Params.ReposWhat {
				cur = w.label
			}
		}
		if s, ok := paramChoice("Reposition:", cur, labels, 120); ok {
			for _, w := range whats {
				if w.label == s {
					e.Params.ReposWhat = w.what
				}
			}
		}
		if s, ok := paramField("Angle:", strconv.FormatFloat(e.Params.ReposAngle, 'g', -1, 64), []string{"0", "90", "180", "270"}, 22); ok {
			if a, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
				e.Params.ReposAngle = a
			}
		}
		for i, l := range []string{"Top-left", "Top-middle", "Top-right", "Middle-left", "Middle-center", "Middle-right",
			"Bottom-left", "Bottom-middle", "Bottom-right"} {
			// With Restore Default the spot is kept but not used, as in
			// Eagle.
			if paramRadio(l, e.Params.ReposSpot == i) {
				e.Params.ReposSpot = i
			}
		}
	case "REPLACE":
		if e.Kind != editor.Board {
			break
		}
		// SET REPLACE_SAME: connections carry over by pad name or place.
		cur := map[string]string{"NAMES": "Names", "COORDS": "Coords"}[e.ReplaceSame()]
		if s, ok := paramChoice("Replace pads with same:", cur, []string{"Names", "Coords"}, 80); ok {
			e.SetReplaceSame(s)
		}
	case "RIPUP":
		if e.Kind != editor.Board {
			break
		}
		tbLast = "" // Eagle's modes follow the layer without a separator
		for _, m := range []struct{ label, mode string }{
			{"Trace, via, or polygon", ""}, {"Connected copper", "connected"},
			{"Connected copper On Same Layer", "layer"}, {"Signal", "signal"},
		} {
			if paramRadio(m.label, e.Params.RipupMode == m.mode) {
				e.SetRipupMode(m.mode)
			}
		}
		if paramRadio("Between components", e.Params.RipupMode == "between") {
			e.SetRipupMode("between")
		}
		if paramRadio("All signal", e.Params.RipupMode == "all") {
			e.SetRipupMode("all")
		}
		// Eagle's acts at once and goes back to Trace mode.
		if paramRadio("All visible polygons", false) {
			d.exec("RIPUP @;")
			e.SetRipupMode("")
		}
	case "FANOUT":
		sig, dir, ok := e.ActiveFanout()
		if !ok {
			break
		}
		if paramRadio("Fanout Device", !sig) {
			e.SetActiveFanout(false, dir)
		}
		if paramRadio("Fanout Signal", sig) {
			e.SetActiveFanout(true, dir)
		}
		// Eagle's BGA Autorouter opens BGA Settings and stays clear.
		if paramIconCheck("BGA Autorouter") {
			d.openBGA()
		}
		for _, m := range []struct{ label, dir string }{{"Fanout Out", "OUT"}, {"Fanout In", "IN"}, {"Fanout Alternate", "ALTERNATE"}} {
			if paramRadio(m.label, dir == m.dir) {
				e.SetActiveFanout(sig, m.dir)
			}
		}
		tbSep()
		// Allow Violations: fanouts the DRC rejects are kept, as
		// Eagle's.
		if paramIconToggle("Allow Violations", e.Params.FanoutViolations) {
			e.Params.FanoutViolations = !e.Params.FanoutViolations
		}
		d.lengthParam("Width:", &e.Params.Width, d.lengths(0.1524, 0.2032, 0.254, 0.3048, 0.4064, 0.508))
		d.viaSizeParams(e.RouteViaDrill())
	case "PORT":
		if s, ok := paramChoice("Direction:", e.PortDir(), []string{"nc", "in", "out", "io", "oc", "pwr", "pas", "hiz"}, 60); ok {
			e.SetPortDir(s)
		}
	case "LINE", "WIRE":
		d.wireParams(true)
		d.miterParams()
	case "NET", "BUS":
		d.netParams(cmd == "NET")
		d.miterParams()
	case "SPLIT":
		d.bendParam()
		d.miterParams()
	case "MITER":
		d.miterParams()
	case "ARC":
		d.lengthParam("Width:", &e.Params.Width, d.lengths(0, 0.1524, 0.254, 0.4064, 0.6096, 1.016))
		if cw, flat, ok := e.ActiveArc(); ok {
			if paramRadio("Clockwise", cw) {
				e.SetActiveArc(true, flat)
			}
			if paramRadio("Counterclockwise", !cw) {
				e.SetActiveArc(false, flat)
			}
			if paramRadio("Flat arc caps", flat) {
				e.SetActiveArc(cw, true)
			}
			if paramRadio("Round arc caps", !flat) {
				e.SetActiveArc(cw, false)
			}
		}
	case "CIRCLE", "SPLINE":
		d.lengthParam("Width:", &e.Params.Width, d.lengths(0, 0.1524, 0.254, 0.4064, 0.6096, 1.016))
	case "SLICE":
		d.lengthParam("Width:", &e.Params.Width, d.lengths(0, 0.1524, 0.254, 0.4064, 0.6096, 1.016))
		for _, m := range []struct{ label, side string }{
			{"Slice without ripup", ""}, {"Slice with left segment ripup", "L"}, {"Slice with right segment ripup", "R"},
		} {
			if paramRadio(m.label, e.Params.SliceRipup == m.side) {
				e.Params.SliceRipup = m.side
			}
		}
	case "POLYGON":
		d.wireParams(false)
		if e.Kind == editor.Schematic {
			// A schematic's: Solid / Hatched and Spacing:, no copper options.
			for _, p := range []string{"Solid", "Hatched"} {
				if paramRadio(p, strings.EqualFold(e.Params.Pour, p)) {
					e.Params.Pour = strings.ToLower(p)
				}
			}
			d.lengthParam("Spacing:", &e.Params.Spacing, d.lengths(0.254, 0.635, 1.27, 2.54))
			d.miterParams()
			break
		}
		for _, p := range []string{"Solid", "Hatched", "Cutout"} {
			if paramRadio(p, strings.EqualFold(e.Params.Pour, p)) {
				e.Params.Pour = strings.ToLower(p)
			}
		}
		if paramRadio("Thermals off", !e.Params.Thermals) {
			e.Params.Thermals = false
		}
		if paramRadio("Thermals on", e.Params.Thermals) {
			e.Params.Thermals = true
		}
		if paramRadio("Drop orphans", !e.Params.Orphans) {
			e.Params.Orphans = false
		}
		if paramRadio("Keep orphans", e.Params.Orphans) {
			e.Params.Orphans = true
		}
		d.lengthParam("Isolate:", &e.Params.Isolate, d.lengths(0, 0.254, 0.4064, 0.508, 1.016))
		d.lengthParam("Spacing:", &e.Params.Spacing, d.lengths(0.254, 0.635, 1.27, 2.54))
		rank := e.Params.Rank
		if s, ok := paramField("Rank:", strconv.Itoa(rank), []string{"1", "2", "3", "4", "5", "6"}, 8); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n >= 1 && n <= 7 {
				e.Params.Rank = n
			}
		}
		d.miterParams()
	case "TEXT":
		d.angleParams()
		d.textParams(true)
	case "LABEL":
		if on, ok := e.ActiveXref(); ok {
			if paramRadio("Xref Off", !on) {
				e.SetActiveXref(false)
			}
			if paramRadio("Xref On", on) {
				e.SetActiveXref(true)
			}
		}
		d.angleParams()
		d.textParams(false)
	case "VIA":
		d.viaShapeParam()
		if cur, ok := e.ActiveViaSpan(); ok {
			if s, ok := paramChoice("Layer:", cur, e.ViaSpans(), 70); ok {
				e.SetActiveViaSpan(s)
			}
		}
		d.viaSizeParams(e.ViaCmdDrill())
	case "ROUTE":
		if e.Kind != editor.Board {
			break
		}
		// One of three, as Eagle's (Push Obstacles: the tracks in the way
		// are pushed aside).
		if paramRadio("Ignore Obstacles", e.Params.RouteIgnore) {
			e.Params.RouteIgnore, e.Params.RoutePush = true, false
		}
		if paramRadio("Walkaround Obstacles", !e.Params.RouteIgnore && !e.Params.RoutePush) {
			e.Params.RouteIgnore, e.Params.RoutePush = false, false
		}
		if paramRadio("Push Obstacles", e.Params.RoutePush && !e.Params.RouteIgnore) {
			e.Params.RouteIgnore, e.Params.RoutePush = false, true
		}
		// Loop Remove: on in Eagle; Beagle's routes always remove the loop
		// they close.
		tbSep()
		tbKind("icon")
		tbNextV(false, 0)
		imgui.BeginDisabled()
		iconToggle("Loop Remove", true, paramIcons["Loop Remove"])
		imgui.EndDisabled()
		if imgui.IsItemHoveredV(imgui.HoveredFlagsAllowWhenDisabled) {
			imgui.SetTooltip("Loop Remove: always on in Beagle")
		}
		d.bendParam()
		d.lengthParam("Width:", &e.Params.Width, d.lengths(0.1524, 0.2032, 0.254, 0.3048, 0.4064, 0.508, 0.8128, 1.016))
		d.viaShapeParam()
		d.viaSizeParams(e.RouteViaDrill())
	case "HOLE":
		d.lengthParam("Drill:", &e.Params.HoleDrill, d.lengths(0.8, 1.0, 2.0, 3.0, 3.2, 3.5, 4.0))
	case "SIGNAL":
		d.classParam()
	case "LOCK":
		tbNext(true)
		if dialogButton0("Lock All") {
			e.LockAll(true)
		}
		tbNext(true)
		if dialogButton0("Unlock All") {
			e.LockAll(false)
		}
		tbNext(true)
		if dialogButton0("Lock current layer") {
			e.LockLayer()
		}
	case "ALIGN":
		// Eagle's ALIGN modes; each applies to the current group.
		for _, m := range editor.AlignModes {
			tbNext(true)
			if imgui.Button(strings.ToLower(m) + "##align") {
				d.exec("ALIGN " + m + ";")
			}
		}
	}
}

func diameterText(e *editor.Editor, c eagle.Coord) string {
	if c == 0 {
		return "auto"
	}
	return e.UnitLength(c)
}
