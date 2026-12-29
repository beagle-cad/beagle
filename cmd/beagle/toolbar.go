package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// toolButton is the action toolbar's button size: the icon and a margin
// (26 pixels at Eagle's default icon size).
func toolButton() float32 { return iconSize() + 6 }

// toolCmd is a command toolbar entry.
type toolCmd struct {
	name string // command name (also the icon)
	text string // command text executed; "" means name
	tip  string
}

// Beagle's command toolbar, grouped like the editing workflow: inspect,
// edit, annotate, draw.
var drawingTools = []toolCmd{
	{name: "INFO", tip: "Info: show object properties"},
	{name: "SHOW", tip: "Show: highlight objects"},
	{name: "DISPLAY", tip: "Display: layer visibility"},
	{name: "MARK", tip: "Mark: set a reference point"},
	{name: "MOVE", tip: "Move objects"},
	{name: "COPY", tip: "Copy objects"},
	{name: "MIRROR", tip: "Mirror objects"},
	{name: "ROTATE", tip: "Rotate objects"},
	{name: "GROUP", tip: "Group: select objects"},
	{name: "CHANGE", tip: "Change object properties"},
	{name: "CUT", tip: "Cut: copy the group to the paste buffer"},
	{name: "PASTE", tip: "Paste the buffer"},
	{name: "DELETE", tip: "Delete objects"},
	{name: "NAME", tip: "Name objects"},
	{name: "VALUE", tip: "Set part values"},
	{name: "SMASH", tip: "Smash: detach name and value texts"},
	{name: "ATTRIBUTE", tip: "Edit attributes"},
	{name: "MITER", tip: "Miter wire joints"},
	{name: "SPLIT", tip: "Split wires"},
	{name: "OPTIMIZE", tip: "Optimize: join wire segments"},
	{name: "ADD", tip: "Add a part from the libraries in use"},
	{name: "INVOKE", tip: "Invoke: place a further gate of a part"},
	{name: "REPLACE", tip: "Replace a part's device"},
	{name: "GATESWAP", tip: "Swap equivalent gates"},
	{name: "PINSWAP", tip: "Swap equivalent pins"},
	{name: "NET", tip: "Net: draw connections"},
	{name: "BUS", tip: "Bus"},
	{name: "JUNCTION", tip: "Junction"},
	{name: "LABEL", tip: "Label: show a net name"},
	{name: "LINE", tip: "Line: draw wires"},
	{name: "TEXT", text: "TEXT", tip: "Text: place text (type the text first)"},
	{name: "CIRCLE", tip: "Circle"},
	{name: "ARC", tip: "Arc"},
	{name: "RECT", tip: "Rectangle"},
	{name: "POLYGON", tip: "Polygon"},
	{name: "FRAME", tip: "Frame with numbered columns and rows"},
	{name: "ERC", text: "ERC;", tip: "Electrical rule check"},
	{name: "BOARD", text: "BOARD;", tip: "Switch to the board (create it from the schematic)"},
	{name: "RATSNEST", text: "RATSNEST;", tip: "Ratsnest: recompute airwires"},
	{name: "ROUTE", tip: "Route: turn airwires into copper"},
	{name: "RIPUP", tip: "Ripup: turn copper back into airwires"},
	{name: "VIA", tip: "Via"},
	{name: "HOLE", tip: "Hole: non-plated drill"},
	{name: "SIGNAL", tip: "Signal: connect contacts"},
	{name: "MEANDER", tip: "Meander: lengthen a trace"},
	{name: "DIMENSION", tip: "Dimension: measure"},
	{name: "LOCK", tip: "Lock elements in place"},
	{name: "AUTO", text: "AUTO", tip: "Autorouter"},
	{name: "DRC", text: "DRC;", tip: "Design rule check"},
	{name: "ERRORS", text: "ERRORS;", tip: "Errors of the last check"},
	{name: "PAD", tip: "Pad: through-hole contact"},
	{name: "SMD", tip: "SMD: surface contact"},
	{name: "PIN", tip: "Pin of a symbol"},
	{name: "CONNECT", text: "CONNECT;", tip: "Connect pins to pads"},
	{name: "PACKAGE", tip: "Package: add a footprint variant"},
	{name: "TECHNOLOGY", tip: "Technologies of the variant"},
	{name: "PREFIX", tip: "Name prefix of the device"},
}

// actionToolbar is Eagle's action toolbar: file, schematic and board,
// sheets, libraries, scripts, zoom, undo, stop and go, help.
func (d *drawingTab) actionToolbar() {
	e := d.ed
	b := func(icon, tip string, enabled bool, f func()) {
		if toolbarButton(icon, tip, enabled) {
			f()
		}
		imgui.SameLine()
	}
	sep := toolbarSeparator
	toolbarMenuButton("OPEN", "Open a drawing", true, func() { d.a.askOpenFile() }, func() {
		recentList(editor.SharedSettings.Recent, func(p string) {
			if err := d.a.OpenDrawing(p); err != nil {
				d.errMsg = err.Error()
			}
		})
	})
	imgui.SameLine()
	b("SAVE", "Save (WRITE)", true, func() { d.saveOrAsk() })
	b("PRINT", "Print", e.Kind != editor.Library, func() { d.a.printDlg = newPrintDialog(d) })
	sep()
	if e.Kind != editor.Library {
		icon := "SCHBRD"
		if e.Kind == editor.Board {
			icon = "BRDSCH"
		}
		b(icon, "Switch to the board or schematic", true, func() {
			if e.Kind == editor.Board && e.Pair != nil {
				d.a.ShowEditor(e.Pair)
			} else if e.Kind == editor.Schematic {
				d.execFresh("BOARD;")
			}
		})
	}
	if s := e.File.Drawing.Schematic; e.Kind == editor.Schematic && s != nil && s.Sheets != nil {
		// The sheet combo ("1/3").
		n := len(s.Sheets.Sheets)
		imgui.SetNextItemWidth(px(70))
		toolbarFrames()
		fp := imgui.CurrentStyle().FramePadding()
		imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: (px(26) - imgui.FontSize()) / 2})
		open := beginCombo("##sheet", fmt.Sprintf("%d/%d", e.Sheet+1, n))
		imgui.PopStyleVar()
		if open {
			for i := 0; i < n; i++ {
				if selectableV(fmt.Sprintf("%d/%d", i+1, n), i == e.Sheet, 0, imgui.Vec2{}) {
					d.execFresh(fmt.Sprintf("EDIT .s%d;", i+1))
				}
			}
			imgui.Separator()
			if selectable("New sheet") {
				d.execFresh(fmt.Sprintf("EDIT .s%d;", n+1))
			}
			imgui.EndCombo()
		}
		imgui.SameLine()
		toolbarButtons()
	}
	if e.Kind == editor.Board {
		// Eagle's (Previous view and Ratsnest are on the View and Tools
		// menus).
		sep()
		b("CAM", "CAM Processor", true, func() { d.a.addTab(newCamTab(d)) })
		b("GENCAM", "Generate CAM data: the manufacturing files in a ZIP archive", d.genCam == nil, func() { d.openGenerateCAM() })
	}
	sep()
	b("LIBRARY", "Libraries: the libraries in use (Control Panel)", true, func() { d.a.showControl, d.a.selectControl = true, true })
	sep()
	toolbarMenuButton("SCR", "Run a script file (SCRIPT)", true, func() { d.runScriptFile() }, func() {
		recentList(editor.SharedSettings.RecentScripts, func(p string) { d.exec("SCRIPT " + quoted(p) + ";") })
	})
	imgui.SameLine()
	toolbarMenuButton("ULP", "Run a User Language Program (RUN)", true, func() { d.chooseULP() }, func() {
		recentList(editor.SharedSettings.RecentULPs, func(p string) {
			d.startCommand("RUN '" + strings.ReplaceAll(p, "'", "''") + "';")
		})
	})
	imgui.SameLine()
	sep()
	b("ZOOMFIT", "Zoom to fit (WINDOW FIT)", true, func() { d.execFresh("WINDOW FIT;") })
	b("ZOOMIN", "Zoom in (WINDOW 2)", true, func() { d.execFresh("WINDOW 2;") })
	b("ZOOMOUT", "Zoom out (WINDOW 0.5)", true, func() { d.execFresh("WINDOW 0.5;") })
	b("ZOOMREDRAW", "Redraw (WINDOW;)", true, func() { d.execFresh("WINDOW;") })
	toolbarMenuButton("ZOOMSELECT", "Zoom select: drag the new view (WINDOW)", true, func() { d.execFresh("WINDOW") },
		func() { d.aliasList("WINDOW") })
	imgui.SameLine()
	if e.Kind == editor.Board {
		// Eagle's Flip Board check box: on while the board is seen from below.
		toolbarChecked(d.canvas != nil && d.canvas.Flip)
		b("FLIP", "Flip Board: the board seen from below (WINDOW FLIP)", true, func() { d.execFresh("WINDOW FLIP;") })
	}
	if e.Kind == editor.Board || e.Kind == editor.Library && e.LibKind == "package" {
		b("SINGLELAYER", "Single Layer Mode: the other layers dimmed (SET SINGLE_LAYER_MODE)", true,
			func() { d.execFresh("SET SINGLE_LAYER_MODE TOGGLE;") })
	}
	sep()
	b("UNDO", "Undo", true, func() { d.execFresh("UNDO;") })
	b("REDO", "Redo", true, func() { d.execFresh("REDO;") })
	sep()
	b("STOP", "Stop the active command (Esc)", e.Active() != "" || d.ulp != nil, func() {
		if d.ulp != nil {
			d.stopULP()
			return
		}
		d.ed.Cancel()
	})
	// Go ends the command as a semicolon does: RIPUP, Go rips up the whole
	// board (goCommands).
	b("GO", "Go: execute the command for everything (;)", goCommands[e.Active()], func() { d.exec(";") })
	sep()
	b("HELP", "Help for the active command", true, func() {
		if c := e.Active(); c != "" {
			d.execFresh("HELP " + c + ";")
		} else {
			d.execFresh("HELP;")
		}
	})
}

// toolbarChecked draws the pressed look of a toolbar check box that is on,
// under the button that follows.
func toolbarChecked(on bool) {
	if !on {
		return
	}
	p := imgui.CursorScreenPos()
	sx, sy := toolbarButtonW(), toolbarButtonH()
	dl := imgui.WindowDrawList()
	dl.AddRectFilledV(p, imgui.Vec2{X: p.X + sx, Y: p.Y + sy}, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.8, Y: 0.86, Z: 0.95, W: 1}), 2, 0)
	dl.AddRectV(p, imgui.Vec2{X: p.X + sx, Y: p.Y + sy}, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.45, Y: 0.6, Z: 0.85, W: 1}), 2, 1, 0)
}

// toolbarButton is a flat toolbar button with an icon drawn like
// Eagle's; disabled buttons are faded.
func toolbarButton(icon, tip string, enabled bool) bool {
	size := imgui.Vec2{X: toolbarButtonW(), Y: toolbarButtonH()}
	pressed := imgui.InvisibleButton("##tb"+icon, size)
	min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
	noteButton("tb:"+icon, min, max)
	dl := imgui.WindowDrawList()
	if enabled && imgui.IsItemHovered() {
		dl.AddRectFilledV(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.88, Y: 0.91, Z: 0.96, W: 1}), 2, 0)
		dl.AddRectV(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.6, Y: 0.72, Z: 0.9, W: 1}), 2, 1, 0)
	}
	// The icon centred.
	ix, iy := (size.X-iconSize())/2, (size.Y-iconSize())/2
	imin, imax := imgui.Vec2{X: min.X + ix, Y: min.Y + iy}, imgui.Vec2{X: max.X - ix, Y: max.Y - iy}
	if !drawEagleIcon(dl, icon, imin, imax) {
		drawIcon(dl, icon, imgui.Vec2{X: min.X + 2, Y: min.Y + 2}, imgui.Vec2{X: max.X - 2, Y: max.Y - 2},
			imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.24, Y: 0.24, Z: 0.24, W: 1}))
	}
	if !enabled {
		bg := imgui.CurrentStyle().Colors()[imgui.ColWindowBg]
		bg.W = 0.7
		dl.AddRectFilled(min, max, imgui.ColorConvertFloat4ToU32(bg))
	}
	if imgui.IsItemHovered() && tip != "" {
		tooltip(tip)
	}
	return pressed && enabled
}

// paramToolbar shows the parameters of the active command, as Eagle's
// parameter toolbar does.
func (d *drawingTab) paramToolbar() {
	e := d.ed
	cmd := e.Active()
	// Layer settings, grid and selection filter, then the layer (as Eagle).
	toolbarMenuButton("LAYERSET", "Layer settings (DISPLAY)", true, func() { d.layerDlg = newLayerDialog(d) },
		func() { d.aliasList("DISPLAY") })
	imgui.SameLine()
	toolbarMenuButton("GRIDSET", "Grid (GRID)", true, func() { d.gridDlg = newGridDialog(d) },
		func() { d.aliasList("GRID") })
	imgui.SameLine()
	// Eagle's funnel shows and hides the Selection Filter panel, pressed
	// while it shows.
	toolbarChecked(editor.SharedSettings.UI.PanelShown("SelectionFilter") && e.SelectTypes() != nil)
	if toolbarButton("FILTER", "Selection Filter", e.SelectTypes() != nil) {
		togglePanel("SelectionFilter")
	}
	imgui.SameLine()
	toolbarSeparator()
	tbLast = ""
	// The rest as Eagle's: 26 pixel combos and fields centred in the row,
	// its icon check boxes as the buttons; "Layer:" and its combo, 187
	// wide with the layer's color in it.
	fp := imgui.CurrentStyle().FramePadding()
	imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: (px(26) - imgui.FontSize()) / 2})
	tbLabel("Layer:")
	imgui.SetNextItemWidth(px(187))
	d.layerCombo()
	d.commandParams(cmd)
	imgui.PopStyleVar()
}

// shownLayer is the layer the toolbar shows: the current one, but Names
// (95) while LABEL places a label there, as Eagle shows it.
func (d *drawingTab) shownLayer() int {
	if d.ed.Kind == editor.Schematic && d.ed.Active() == "LABEL" {
		return 95
	}
	return d.ed.Layer
}

// layerCombo selects the current layer among the drawing's active layers.
func (d *drawingTab) layerCombo() {
	e := d.ed
	shown := d.shownLayer()
	cur := fmt.Sprintf("%d", shown)
	var infos []string
	var nums []int
	for _, n := range d.layerNumbers() {
		l := d.canvas.Layers[n]
		if !l.Active {
			continue
		}
		label := fmt.Sprintf("%d %s", n, l.Name)
		if n == shown {
			cur = label
		}
		infos = append(infos, label)
		nums = append(nums, n)
	}
	// The layer's color 5 in, 20 square, the name after it.
	at := imgui.CursorScreenPos()
	dl := imgui.WindowDrawList()
	fp := imgui.CurrentStyle().FramePadding()
	imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: px(31), Y: fp.Y})
	open := beginCombo("##layer", cur)
	imgui.PopStyleVar()
	sw := (imgui.FrameHeight() - px(20)) / 2
	a, b := imgui.Vec2{X: at.X + px(5), Y: at.Y + sw}, imgui.Vec2{X: at.X + px(25), Y: at.Y + sw + px(20)}
	dl.AddRectFilled(a, b, d.layerColor(shown))
	if open {
		for i, s := range infos {
			if selectableV(s, nums[i] == shown, 0, imgui.Vec2{}) {
				// LAYER changes the layer without ending the command.
				e.Layer = nums[i]
				if l := e.File.Drawing.Layers; l != nil {
					for _, x := range l.Layers {
						if x.Number == nums[i] && !x.Visible {
							d.exec("DISPLAY " + strconv.Itoa(nums[i]) + ";")
						}
					}
				}
			}
		}
		imgui.EndCombo()
	}
}

// commandToolbar is the vertical command button panel.
func (d *drawingTab) commandToolbar() {
	if p := palette(d.ed.Kind); p != nil {
		d.paletteToolbar(p)
		return
	}
	have := map[string]bool{}
	for _, n := range editor.CommandNames() {
		have[n] = true
	}
	col := 0
	for _, t := range drawingTools {
		if !have[t.name] {
			continue
		}
		if !toolFits(t.name, d.ed) {
			continue
		}
		if col == 1 {
			imgui.SameLine()
		}
		active := d.ed.Active() == t.name
		if iconButton(t.name, t.tip, active, true) {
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
				d.ChooseDevice(d.ed)
			case strings.HasSuffix(text, ";"):
				d.execFresh(text)
			default:
				d.startCommand(text)
			}
		}
		col = 1 - col
	}
}

// iconButton draws a square button with a Beagle icon.
func iconButton(icon, tip string, active, enabled bool) bool {
	size := imgui.Vec2{X: toolButton(), Y: toolButton()}
	if !enabled {
		imgui.BeginDisabled()
	}
	pressed := imgui.InvisibleButton("##"+icon, size)
	min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
	dl := imgui.WindowDrawList()
	bg := imgui.Vec4{X: 0.86, Y: 0.86, Z: 0.88, W: 1}
	switch {
	case active:
		bg = imgui.Vec4{X: 0.62, Y: 0.74, Z: 0.92, W: 1}
	case imgui.IsItemHovered() && enabled:
		bg = imgui.Vec4{X: 0.76, Y: 0.82, Z: 0.92, W: 1}
	}
	dl.AddRectFilledV(min, max, imgui.ColorConvertFloat4ToU32(bg), 3, 0)
	fg := imgui.Vec4{X: 0.12, Y: 0.14, Z: 0.2, W: 1}
	if !enabled {
		fg.W = 0.35
	}
	drawIcon(dl, icon, min, max, imgui.ColorConvertFloat4ToU32(fg))
	if imgui.IsItemHovered() && tip != "" {
		tooltip(tip)
	}
	if !enabled {
		imgui.EndDisabled()
	}
	return pressed && enabled
}

// focusCmdWith puts text into the command line and focuses it.
func (d *drawingTab) focusCmdWith(text string) {
	d.cmdline = text
	d.focusCmd = true
}

func (d *drawingTab) saveOrAsk() {
	if d.ed.Path == "" {
		d.saveAs()
		return
	}
	if err := d.save(""); err != nil {
		d.errMsg = err.Error()
	}
}

// toolFits reports whether a command belongs in an editor's toolbar.
func toolFits(name string, e *editor.Editor) bool {
	k := e.Kind
	lib := ""
	if k == editor.Library {
		lib = e.LibKind
	}
	switch name {
	case "NET", "BUS", "JUNCTION", "LABEL", "INVOKE", "GATESWAP", "ERC", "BOARD":
		return k == editor.Schematic
	case "RATSNEST", "ROUTE", "RIPUP", "VIA", "SIGNAL", "MEANDER", "LOCK", "AUTO", "DRC":
		return k == editor.Board
	case "HOLE":
		return k == editor.Board || lib == "package"
	case "PAD", "SMD":
		return lib == "package"
	case "PIN":
		return lib == "symbol"
	case "CONNECT", "PACKAGE", "TECHNOLOGY", "PREFIX":
		return lib == "deviceset"
	case "ERRORS":
		return k != editor.Library
	case "ADD", "VALUE":
		return k != editor.Library || lib == "deviceset"
	case "REPLACE", "PINSWAP", "SMASH":
		return k != editor.Library
	case "LINE", "TEXT", "CIRCLE", "ARC", "RECT", "POLYGON", "MITER", "SPLIT", "DIMENSION", "FRAME":
		return lib != "deviceset"
	}
	return true
}

// variantMenu selects the schematic's assembly variant (VARIANT name).
func (d *drawingTab) variantMenu() {
	sch := d.ed.File.Drawing.Schematic
	if sch == nil || !beginMenu("Assembly variant") {
		return
	}
	cur := sch.Variantdefs.Current()
	if menuItemV("(default)", "", cur == "", true) {
		d.exec("VARIANT '';")
	}
	if sch.Variantdefs != nil {
		for _, v := range sch.Variantdefs.Variantdefs {
			if menuItemV(v.Name, "", strings.EqualFold(v.Name, cur), true) {
				d.exec("VARIANT '" + strings.ReplaceAll(v.Name, "'", "''") + "';")
			}
		}
	}
	imgui.Separator()
	if menuItem("New...") {
		d.focusCmdWith("VARIANT +")
	}
	imgui.EndMenu()
}

// goCommands are those the Go button applies to everything (Eagle enables
// it only for them): RIPUP rips up all signals, OPTIMIZE joins all wires.
var goCommands = map[string]bool{"RIPUP": true, "OPTIMIZE": true}
