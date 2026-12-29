package main

import (
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// The command palette of schematics and boards follows Eagle's: two
// columns of buttons in groups split by rules, in Eagle's order. An empty
// name keeps a slot free where Eagle has a feature Beagle lacks.

type paletteGroup [][2]string

var schematicPalette = []paletteGroup{
	{{"INFO", "SHOW"}, {"GROUP", ""}},
	{{"MOVE", "MIRROR"}, {"ROTATE", ""}},
	{{"COPY", "PASTE"}, {"DELETE", "CHANGE"}},
	{{"DESIGNBLOCK", "ADD"}, {"MODULE", "PORT"}},
	{{"NET", "BUS"}, {"JUNCTION", "LABEL"}},
	{{"NAME", "VALUE"}, {"SMASH", "REPLACE"}, {"", "ATTRIBUTE"}, {"SPLIT", "MITER"}, {"SLICE", ""},
		{"PAINTROLLER", "PATTERN"}, {"PINSWAP", "GATESWAP"}, {"OPTIMIZE", "INVOKE"}},
	{{"LINE", "TEXT"}, {"ARC", "POLYGON"}, {"CIRCLE", "RECT"}},
	{{"MARK", "DIMENSION"}, {"ERC", "ERRORS"}},
}

var boardPalette = []paletteGroup{
	{{"INFO", "SHOW"}, {"GROUP", ""}},
	{{"MOVE", "MIRROR"}, {"ROTATE", "ALIGN"}},
	{{"COPY", "PASTE"}, {"DELETE", "CHANGE"}},
	{{"ROUTE", "RIPUP"}, {"FANOUT", "AUTO"}, {"VIA", "HOLE"}, {"POLYGON", "TEXT"}, {"RATSNEST", "SIGNAL"},
		{"SPLIT", "MITER"}, {"SLICE", "MEANDER"}, {"DESIGNBLOCK", "ADD"}},
	{{"NAME", "VALUE"}, {"SMASH", "REPLACE"}, {"", "ATTRIBUTE"}, {"PAINTROLLER", "PATTERN"},
		{"LOCK", "PINSWAP"}, {"OPTIMIZE", ""}},
	{{"LINE", "ARC"}, {"CIRCLE", "RECT"}, {"SPLINE", ""}},
	{{"MARK", "DIMENSION"}, {"ERC", "DRC"}, {"ERRORS", ""}},
}

// paletteMenus are the commands behind a button's small triangle (right
// click, or press and hold, opens them).
var paletteMenus = map[string][]string{
	"ROUTE": {"ROUTE", "QROUTE", "ROUTEMULTI", "ROUTEDIFF"},
	"ADD":   {"ADD", "INVOKE"},
	"BUS":   {"BUS", "BREAKOUTBUS"},
	"VALUE": {"VALUE", "NAME"},
}

// paletteTips are the tool tips of commands not in drawingTools.
var paletteTips = map[string]string{
	"ALIGN": "Align objects", "FANOUT": "Fanout: short tracks and vias from pads",
	"SLICE": "Slice: cut wires along a line", "PAINTROLLER": "Paintroller: copy properties",
	"PATTERN": "Pattern: arrays of objects", "MODULE": "Module: place a hierarchical module",
	"PORT": "Port of a module", "SPLINE": "Spline: curved line", "QROUTE": "Quick route",
	"ROUTEMULTI": "Route several signals", "ROUTEDIFF": "Route a differential pair",
	"BREAKOUTBUS": "Break nets out of a bus",
}

// palette returns the layout for the drawing, or nil (libraries keep the
// plain list).
func palette(k editor.DrawingKind) []paletteGroup {
	switch k {
	case editor.Schematic:
		return schematicPalette
	case editor.Board:
		return boardPalette
	}
	return nil
}

// paletteWidth is the width of the two button columns.
func paletteWidth() float32 { return 2*paletteButton() + 3*paletteGap }

// paletteGap is the space between the palette's buttons: none, as Eagle's.
const paletteGap = 0

// iconSize is User interface > Icon size (pixels, Eagle's default 20).
func iconSize() float32 {
	return px(float32(min(max(editor.SharedSettings.PrefInt("Interface.IconSize", 20), 10), 64)))
}

// paletteButton is the palette's button size: the icon and a margin
// (33 pixels at Eagle's default icon size).
func paletteButton() float32 { return iconSize() + px(13) }

// paletteToolbar draws Eagle's command palette. When the window is too
// low for all of it, the rows that do not fit are behind an extension
// button at the bottom, as with Eagle's (Qt) toolbars.
func (d *drawingTab) paletteToolbar(groups []paletteGroup) {
	imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: paletteGap, Y: paletteGap})
	defer imgui.PopStyleVar()
	rowH, sepH := paletteButton()+paletteGap, px(2)+paletteGap
	total := float32(0)
	for gi, g := range groups {
		if gi > 0 {
			total += sepH
		}
		total += float32(len(g)) * rowH
	}
	avail := imgui.ContentRegionAvail().Y
	limit := imgui.CursorScreenPos().Y + avail
	if total > avail {
		limit -= paletteMoreH + paletteGap // room for the extension button
	}
	var rest []paletteGroup // the rows that do not fit
	for gi, g := range groups {
		for ri, row := range g {
			need := float32(paletteButton())
			if ri == 0 && gi > 0 {
				need += sepH
			}
			if rest == nil && total > avail && imgui.CursorScreenPos().Y+need > limit {
				rest = []paletteGroup{}
			}
			if rest != nil {
				if ri == 0 || len(rest) == 0 {
					rest = append(rest, paletteGroup{})
				}
				rest[len(rest)-1] = append(rest[len(rest)-1], row)
				continue
			}
			if ri == 0 && gi > 0 {
				paletteSeparator()
			}
			d.paletteRow(row, false)
		}
	}
	if len(rest) == 0 {
		return
	}
	min := imgui.CursorScreenPos()
	if paletteMoreButton() {
		imgui.OpenPopupStr("palettemore")
	}
	// The hidden rows pop up beside the button, as Qt's toolbar extension.
	imgui.SetNextWindowPosV(imgui.Vec2{X: min.X + paletteWidth(), Y: min.Y + paletteMoreH}, imgui.CondAppearing, imgui.Vec2{X: 0, Y: 1})
	if beginPopup("palettemore") {
		imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: paletteGap, Y: paletteGap})
		for gi, g := range rest {
			if gi > 0 {
				paletteSeparator()
			}
			for _, row := range g {
				d.paletteRow(row, true)
			}
		}
		imgui.PopStyleVar()
		imgui.EndPopup()
	}
}

// paletteMoreH is the height of the palette's extension button.
const paletteMoreH = 14

// paletteMoreButton is the extension button: two chevrons pointing down.
func paletteMoreButton() bool {
	pressed := imgui.InvisibleButton("##palettemore", imgui.Vec2{X: paletteWidth() - paletteGap, Y: paletteMoreH})
	min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
	noteButton("palette:more", min, max)
	dl := imgui.WindowDrawList()
	if imgui.IsItemHovered() {
		dl.AddRectFilledV(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.88, Y: 0.91, Z: 0.96, W: 1}), 2, 0)
	}
	c := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.3, Y: 0.3, Z: 0.3, W: 1})
	cx, cy := (min.X+max.X)/2, (min.Y+max.Y)/2
	for _, dy := range []float32{-3, 1} {
		pts := []imgui.Vec2{{X: cx - 4, Y: cy + dy}, {X: cx, Y: cy + dy + 3}, {X: cx + 4, Y: cy + dy}}
		dl.AddPolylineV(&pts[0], 3, c, 1.2, 0)
	}
	if imgui.IsItemHovered() {
		tooltip("More commands")
	}
	return pressed
}

// paletteSeparator is the rule between groups of the palette: Eagle's 2
// pixels, a 204 gray line in the first.
func paletteSeparator() {
	p := imgui.CursorScreenPos()
	imgui.WindowDrawList().AddRectFilled(p, imgui.Vec2{X: p.X + paletteWidth(), Y: p.Y + 1}, col(rgb(204, 204, 204)))
	imgui.Dummy(imgui.Vec2{X: paletteWidth(), Y: px(2)})
}

// paletteRow draws one row (two buttons) of the palette, or of its
// extension popup (which a command chosen closes).
func (d *drawingTab) paletteRow(row [2]string, inPopup bool) {
	have := map[string]bool{}
	for _, n := range editor.CommandNames() {
		have[n] = true
	}
	tools := map[string]toolCmd{}
	for _, t := range drawingTools {
		tools[t.name] = t
	}
	for c, name := range row {
		if c == 1 {
			imgui.SameLine()
		}
		if name == "DESIGNBLOCK" {
			// Eagle's "Add a Design Block": PASTE DBL's chooser.
			if paletteButtonDraw(name, "Add a Design Block (PASTE DBL)", false, false) {
				d.startCommand("PASTE DBL;")
				if inPopup {
					imgui.CloseCurrentPopup()
				}
			}
			continue
		}
		if name == "" || !have[name] {
			imgui.Dummy(imgui.Vec2{X: paletteButton(), Y: paletteButton()})
			continue
		}
		t, ok := tools[name]
		if !ok {
			t = toolCmd{name: name, tip: paletteTips[name]}
		}
		// A button with a menu shows the command last chosen from it.
		shown := name
		if alt := d.paletteChoice[name]; alt != "" {
			shown = alt
			if at, ok := tools[alt]; ok {
				t = at
			} else {
				t = toolCmd{name: alt, tip: paletteTips[alt]}
			}
		}
		menu := paletteMenus[name]
		active := d.ed.Active() == shown
		if paletteButtonDraw(shown, t.tip, active, len(menu) > 0) {
			d.runTool(t)
			if inPopup {
				imgui.CloseCurrentPopup()
			}
		}
		if len(menu) > 0 && beginPopupContextItemV("menu"+name, imgui.PopupFlagsMouseButtonRight) {
			for _, m := range menu {
				if have[m] && menuItem(m) {
					d.paletteChoice[name] = m
					mt, ok := tools[m]
					if !ok {
						mt = toolCmd{name: m}
					}
					d.runTool(mt)
				}
			}
			imgui.EndPopup()
		}
	}
}

// paletteButtonDraw is a flat palette button: the icon alone, a light
// frame when hovered and a gray square when its command is active.
func paletteButtonDraw(icon, tip string, active, hasMenu bool) bool {
	size := imgui.Vec2{X: paletteButton(), Y: paletteButton()}
	pressed := imgui.InvisibleButton("##"+icon, size)
	min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
	noteButton(icon, min, max)
	dl := imgui.WindowDrawList()
	switch {
	case active:
		dl.AddRectFilledV(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.82, Y: 0.82, Z: 0.82, W: 1}), 2, 0)
	case imgui.IsItemHovered():
		dl.AddRectFilledV(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.88, Y: 0.91, Z: 0.96, W: 1}), 2, 0)
		dl.AddRectV(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.6, Y: 0.72, Z: 0.9, W: 1}), 2, 1, 0)
	}
	inset := (size.X - iconSize()) / 2
	imin := imgui.Vec2{X: min.X + inset, Y: min.Y + inset}
	imax := imgui.Vec2{X: max.X - inset, Y: max.Y - inset}
	if !drawEagleIcon(dl, icon, imin, imax) {
		drawIcon(dl, icon, imgui.Vec2{X: min.X + 2, Y: min.Y + 2}, imgui.Vec2{X: max.X - 2, Y: max.Y - 2},
			imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.24, Y: 0.24, Z: 0.24, W: 1}))
	}
	if hasMenu {
		// The small triangle of a button with more commands.
		c := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.3, Y: 0.3, Z: 0.3, W: 1})
		dl.AddTriangleFilled(imgui.Vec2{X: max.X - 7, Y: max.Y - 5}, imgui.Vec2{X: max.X - 1, Y: max.Y - 5},
			imgui.Vec2{X: max.X - 4, Y: max.Y - 1}, c)
	}
	if imgui.IsItemHovered() && tip != "" {
		tooltip(tip)
	}
	return pressed
}

// runTool starts a palette or toolbar command.
func (d *drawingTab) runTool(t toolCmd) {
	text := t.text
	if text == "" {
		text = t.name
	}
	switch {
	case t.name == "DISPLAY":
		d.layerDlg = newLayerDialog(d)
	case t.name == "ADD" && d.ed.Kind == editor.Library:
		d.ed.Cancel()
		d.symbolChooser = true
	case t.name == "PACKAGE" || t.name == "TECHNOLOGY" || t.name == "CONNECT":
		d.execFresh(t.name + ";") // their dialogs
	case t.name == "MODULE":
		d.openModuleSelect()
	case t.name == "PREFIX":
		d.openPrefix()
	case t.name == "ADD":
		d.ed.Cancel()
		d.startCommand("ADD")
		d.ChooseDevice(d.ed)
	case strings.HasSuffix(text, ";"):
		d.execFresh(text)
	default:
		d.startCommand(text)
	}
}
