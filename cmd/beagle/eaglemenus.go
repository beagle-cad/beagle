package main

import (
	"fmt"
	"strings"

	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// The editor windows' menus, as Eagle 9.6.1 shows them: the same entries,
// order, separators, submenus and shortcuts, captured from Eagle with
// tools/refharness/uisteps/menus.py and checked against Beagle's by
// tools/pybeagle/menus.py. Entries that run one of Eagle's ULPs run it from
// the ULP directories; they are disabled where the ULP's name is not known.
// Beagle's own extras come last in a menu, after a separator.

// menuEntry is one line of a menu.
type menuEntry struct {
	label, key string
	sep        bool
	sub        []menuEntry
	// What it does: run (a function) or cmd (a command: one ending in ";"
	// runs, any other starts as from the palette).
	run func(a *app, d *drawingTab)
	cmd string
	// dynamic draws its own items (Open recent, the window list).
	dynamic func(a *app, d *drawingTab)
	enabled func(a *app, d *drawingTab) bool
	checked func(a *app, d *drawingTab) bool
	// ulp: the ULP Eagle runs for it (ulpEntryRuns).
	ulp string
}

var menuSep = menuEntry{sep: true}

func mcmd(label, key, cmd string) menuEntry { return menuEntry{label: label, key: key, cmd: cmd} }
func mrun(label, key string, run func(a *app, d *drawingTab)) menuEntry {
	return menuEntry{label: label, key: key, run: run}
}
func mulp(label, key, ulp string) menuEntry { return menuEntry{label: label, key: key, ulp: ulp} }

// drawMenus draws a menu bar's entries.
func drawMenus(a *app, d *drawingTab, tops []menuEntry) {
	for _, t := range tops {
		if t.dynamic != nil {
			t.dynamic(a, d)
			continue
		}
		if beginMenu(t.label) {
			drawMenuEntries(a, d, t.sub)
			imgui.EndMenu()
		}
	}
}

func drawMenuEntries(a *app, d *drawingTab, es []menuEntry) {
	for _, e := range es {
		switch {
		case e.sep:
			imgui.Separator()
		case e.dynamic != nil:
			e.dynamic(a, d)
		case e.sub != nil:
			if beginMenuV(e.label, e.enabled == nil || e.enabled(a, d)) {
				drawMenuEntries(a, d, e.sub)
				imgui.EndMenu()
			}
		default:
			on := (e.ulp == "" || ulpEntryRuns(e.ulp) && d != nil) && (e.enabled == nil || e.enabled(a, d))
			checked := e.checked != nil && e.checked(a, d)
			if menuItemV(e.label, e.key, checked, on) {
				e.do(a, d)
			}
			if e.ulp != "" && imgui.IsItemHoveredV(imgui.HoveredFlagsAllowWhenDisabled) {
				if ulpEntryRuns(e.ulp) {
					imgui.SetTooltip("Runs " + e.ulp + " (from the ULP directories)")
				} else {
					imgui.SetTooltip("Eagle runs " + e.ulp + " here: which one is not known yet")
				}
			}
		}
	}
}

// ulpEntryRuns reports whether a menu entry's ULP is known by name ("any
// ULP" is Run ULP...'s file dialog).
func ulpEntryRuns(name string) bool { return strings.HasSuffix(name, ".ulp") || name == "any ULP" }

func (e menuEntry) do(a *app, d *drawingTab) {
	switch {
	case e.ulp == "any ULP" && d != nil:
		d.chooseULP()
	case e.ulp != "" && d != nil:
		d.startCommand("RUN '" + e.ulp + "';")
	case e.run != nil:
		e.run(a, d)
	case e.cmd != "" && d != nil:
		if strings.HasSuffix(e.cmd, ";") {
			d.execFresh(e.cmd)
		} else {
			d.startCommand(e.cmd)
		}
	}
}

// transparentCommands go on alongside the active command, as Eagle's
// menus and buttons run them (zooming in the middle of a MOVE).
var transparentCommands = map[string]bool{"WINDOW": true, "UNDO": true, "REDO": true, "GRID": true, "DISPLAY": true, "LAYER": true}

// execFresh runs a complete command from a menu or a button: unless it is
// a transparent one, the active command ends first, so that the command's
// name is not taken as its parameter (NAME active: "CLASS;" would be a new
// name).
func (d *drawingTab) execFresh(cmd string) {
	if f := strings.Fields(cmd); len(f) > 0 && !transparentCommands[strings.ToUpper(strings.TrimSuffix(f[0], ";"))] {
		d.ed.Stop()
	}
	d.exec(cmd)
}

// menuShortcut runs the entry of a window's menus with this shortcut
// ("Ctrl+Shift+A", "Alt+a", "F2"), if exactly one enabled entry has it: Qt
// ignores an ambiguous shortcut, and Eagle gives some keys to several
// entries (Alt+A: Arc, Autorouter..., Assign...).
func menuShortcut(a *app, d *drawingTab, tops []menuEntry, key string) bool {
	var found []menuEntry
	var walk func(es []menuEntry)
	walk = func(es []menuEntry) {
		for _, e := range es {
			if e.sub != nil {
				walk(e.sub)
				continue
			}
			if e.key != "" && strings.EqualFold(e.key, key) && e.ulp == "" &&
				(e.run != nil || e.cmd != "") && (e.enabled == nil || e.enabled(a, d)) {
				found = append(found, e)
			}
		}
	}
	for _, t := range tops {
		walk(t.sub)
	}
	if len(found) != 1 {
		return false
	}
	found[0].do(a, d)
	return true
}

// menuKey spells a key the way the menus show it: mods from the keyboard
// handler ("S", "C", "A" in any mix), name "M", "F2", "1".
func menuKey(mods, name string) string {
	var parts []string
	if strings.Contains(mods, "C") {
		parts = append(parts, "Ctrl")
	}
	if strings.Contains(mods, "A") {
		parts = append(parts, "Alt")
	}
	if strings.Contains(mods, "S") {
		parts = append(parts, "Shift")
	}
	return strings.Join(append(parts, name), "+")
}

// editorMenus are the menus of a schematic or board window.
func editorMenus(d *drawingTab) []menuEntry {
	brd := d.ed.Kind == editor.Board
	return []menuEntry{
		{label: "File", sub: fileMenuEntries(d)},
		{label: "Edit", sub: editMenuEntries(brd)},
		{label: "Draw", sub: drawMenuEntriesFor(brd)},
		{label: "View", sub: viewMenuEntries(brd)},
		{label: "Tools", sub: toolsMenuEntries(brd)},
		{label: "Library", sub: libraryMenuEntries()},
		{label: "Options", sub: optionsMenuEntries()},
		{dynamic: func(a *app, _ *drawingTab) { a.windowMenu() }},
		{label: "Help", sub: helpMenuEntries(map[bool]string{true: "Board Editor", false: "Schematic Editor"}[brd], "Alt+"+map[bool]string{true: "B", false: "S"}[brd])},
	}
}

func fileMenuEntries(d *drawingTab) []menuEntry {
	brd := d.ed.Kind == editor.Board
	es := []menuEntry{
		mrun("New", "Ctrl+N", func(_ *app, d *drawingTab) { d.fileNew() }),
		mrun("Open...", "Ctrl+O", func(a *app, _ *drawingTab) { a.askOpenFile() }),
		{dynamic: func(a *app, _ *drawingTab) { a.recentMenu() }},
		menuSep,
		mrun("Save", "Ctrl+S", func(_ *app, d *drawingTab) { d.saveOrAsk() }),
		mrun("Save as...", "Alt+a", func(_ *app, d *drawingTab) { d.saveAs() }),
		mrun("Save Copy for EAGLE 7.x...", "", func(_ *app, d *drawingTab) { d.saveCopy7() }),
		mrun("Save all", "Alt+l", func(a *app, _ *drawingTab) { a.saveAll() }),
		mrun("Save as Design Block...", "", func(_ *app, d *drawingTab) {
			if d != nil {
				d.startCommand("WRITE DBL;")
			}
		}),
		mrun("Save Selection as Design Block...", "", func(_ *app, d *drawingTab) {
			if d != nil {
				d.startDblSelection()
			}
		}),
		menuSep,
		mrun("Print setup...", "Alt+i", func(a *app, d *drawingTab) { a.printDlg = newPrintSetup(d) }),
		mrun("Print...", "Ctrl+P", func(a *app, d *drawingTab) { a.printDlg = newPrintDialog(d) }),
	}
	if brd {
		es = append(es,
			mrun("CAM Processor...", "Alt+M", func(a *app, d *drawingTab) { a.addTab(newCamTab(d)) }),
			mrun("Generate CAM data", "", func(a *app, d *drawingTab) { d.openGenerateCAM() }))
	}
	es = append(es, menuSep)
	if brd {
		es = append(es, menuEntry{label: "Switch to schematic", key: "Alt+w",
			run:     func(a *app, d *drawingTab) { a.ShowEditor(d.ed.Pair) },
			enabled: func(_ *app, d *drawingTab) bool { return d.ed.Pair != nil }})
	} else {
		es = append(es, menuEntry{label: "Switch to board", key: "Alt+w", run: func(a *app, d *drawingTab) {
			if d.ed.Pair != nil {
				a.ShowEditor(d.ed.Pair)
			} else {
				d.exec("BOARD;")
			}
		}})
	}
	es = append(es, menuSep,
		menuEntry{label: "Import", key: "Alt+I", sub: importEntries(brd)},
		menuEntry{label: "Export", key: "Alt+E", sub: exportEntries(d)},
		mrun("Execute Script...", "Alt+t", func(_ *app, d *drawingTab) { d.openScriptDialog() }),
		mulp("Run ULP...", "Alt+R", "any ULP"),
		menuSep,
		mrun("Close", "Ctrl+F4", func(a *app, d *drawingTab) { a.requestClose(d) }),
		mrun("Exit", "Alt+X", func(a *app, _ *drawingTab) { a.quit() }),
		menuSep,
		// Beagle's own.
		menuEntry{label: "New drawing", sub: newDrawingEntries()},
		mrun("Close project", "", func(a *app, _ *drawingTab) { a.closeProject() }),
	)
	return es
}

func newDrawingEntries() []menuEntry {
	return []menuEntry{
		mrun("Schematic", "", func(a *app, _ *drawingTab) { a.newDrawing(editor.Schematic) }),
		mrun("Board", "", func(a *app, _ *drawingTab) { a.newDrawing(editor.Board) }),
		mrun("Library", "", func(a *app, _ *drawingTab) { a.newDrawing(editor.Library) }),
		mrun("Script", "", func(a *app, _ *drawingTab) { a.addTab(newTextTab("")) }),
	}
}

func importEntries(brd bool) []menuEntry {
	if !brd {
		return []menuEntry{
			mrun("EAGLE drawing...", "", func(_ *app, d *drawingTab) { d.importDrawing() }),
			menuSep,
			mulp("P-CAD/Altium/Protel...", "", "import-accel.ulp"),
			mulp("Bitmap...", "", "import-bmp.ulp"),
			mulp("DXF...", "", "import-dxf.ulp"),
		}
	}
	return []menuEntry{
		mrun("EAGLE drawing...", "", func(_ *app, d *drawingTab) { d.importDrawing() }),
		menuSep,
		mulp("P-CAD/Altium/Protel...", "", "import-accel.ulp"),
		mulp("Bitmap...", "", "import-bmp.ulp"),
		mulp("DXF...", "", "import-dxf.ulp"),
		mulp("Gerber...", "", "import-gerber.ulp"),
		mulp("Netlist...", "", "a netlist import ULP"),
	}
}

func exportEntries(d *drawingTab) []menuEntry {
	ex := func(label, kind, ext string) menuEntry {
		return mrun(label, "", func(_ *app, d *drawingTab) { d.exportFile(kind, ext, label, 300) })
	}
	if d.ed.Kind == editor.Schematic {
		// Eagle's SpiceNetList (between Netlist and Partlist) is left out
		// with the simulator.
		return []menuEntry{
			ex("Netlist", "NETLIST", ".net"),
			ex("Partlist", "PARTLIST", ".lst"),
			ex("Pinlist", "PINLIST", ".pin"),
			ex("NetScript", "NETSCRIPT", ".scr"),
			ex("Image", "IMAGE", ".png"),
			menuSep,
			mulp("BOM", "", "bom.ulp"),
			mulp("DXF", "", "dxf.ulp"),
			mulp("Libraries", "", "exp-lbrs.ulp"),
		}
	}
	es := []menuEntry{
		ex("Netlist", "NETLIST", ".net"),
		ex("Partlist", "PARTLIST", ".lst"),
		ex("Pinlist", "PINLIST", ".pin"),
		ex("Image", "IMAGE", ".png"),
	}
	if d.ed.Kind == editor.Board {
		es = append(es, menuSep,
			mulp("DXF", "", "dxf.ulp"),
			mulp("Fabmaster", "", "fabmaster.ulp"),
			mulp("Hyperlynx", "", "hyperlynx.ulp"),
			mulp("IDF 3D", "", "eagleidfexporter.ulp"),
			mulp("IPC", "", "ipc-d-356.ulp"),
			mulp("Mount SMD", "", "mountsmd.ulp"),
			mulp("Libraries", "", "exp-lbrs.ulp"),
			mcmd("STEP", "", "EXPORTSTEP;"))
	}
	return es
}

func editMenuEntries(brd bool) []menuEntry {
	es := []menuEntry{
		mcmd("Undo", "Ctrl+Z", "UNDO;"),
		mcmd("Redo", "Ctrl+Y", "REDO;"),
		mrun("Undo/Redo list...", "", func(_ *app, d *drawingTab) { d.openUndoList() }),
		menuSep,
		{label: "Stop command", run: func(_ *app, d *drawingTab) { d.ed.Cancel() },
			enabled: func(_ *app, d *drawingTab) bool { return d.ed.Active() != "" }},
		menuSep,
		mrun("Add...", "Ctrl+Shift+A", func(_ *app, d *drawingTab) { d.ed.Cancel(); d.ChooseDevice(d.ed) }),
	}
	if brd {
		es = append(es, mcmd("Align...", "", "ALIGN"))
	}
	es = append(es,
		mcmd("Change...", "Alt+C", "CHANGE"),
		mcmd("Copy", "Ctrl+Shift+C", "COPY"),
		mcmd("Delete", "Ctrl+D", "DELETE"))
	if brd {
		es = append(es, mcmd("Fanout", "Alt+F", "FANOUT"))
	} else {
		es = append(es, mcmd("Gateswap", "Alt+w", "GATESWAP"))
	}
	es = append(es, mcmd("Group", "Alt+G", "GROUP"))
	if brd {
		es = append(es, mcmd("Lock", "", "LOCK"), mcmd("Meander", "", "MEANDER"))
	} else {
		es = append(es, mcmd("Invoke", "Ctrl+Shift+I", "INVOKE"))
	}
	es = append(es,
		mcmd("Mirror", "", "MIRROR"),
		mcmd("Miter", "", "MITER"),
		mcmd("Move", "Ctrl+M", "MOVE"),
		mcmd("Name", "Ctrl+Shift+N", "NAME"),
		mcmd("Optimize", "Alt+O", "OPTIMIZE"),
		mcmd("Paintroller...", "", "PAINTROLLER"),
		mcmd("Paste", "Alt+e", "PASTE"),
		mcmd("Pinswap", "Alt+w", "PINSWAP"),
		mcmd("Replace...", "Alt+l", "REPLACE"),
		mcmd("Reposition", "Alt+R", "REPOSITION"))
	if brd {
		es = append(es, mcmd("Ripup", "Ctrl+Shift+R", "RIPUP"))
	}
	es = append(es, mcmd("Rotate", "", "ROTATE"))
	if brd {
		es = append(es, mcmd("Route", "Ctrl+1", "ROUTE"))
	}
	es = append(es,
		mcmd("Slice", "", "SLICE"),
		mcmd("Split", "Alt+S", "SPLIT"),
		mcmd("Value...", "Ctrl+Shift+V", "VALUE"),
		menuSep)
	if brd {
		es = append(es, mcmd("Design rules...", "", "DRC;"))
	}
	es = append(es,
		mrun("Global attributes...", "", func(_ *app, d *drawingTab) { d.openGlobalAttributes() }),
		mcmd("Net classes...", "", "CLASS;"))
	if !brd {
		es = append(es, mcmd("Assembly variants...", "", "VARIANT;"))
	}
	es = append(es,
		mrun("Description...", map[bool]string{true: "Alt+i", false: ""}[brd], func(_ *app, d *drawingTab) { d.startCommand("DESCRIPTION;") }),
		menuEntry{label: "Design Block properties...", run: func(_ *app, d *drawingTab) { d.ShowBlockProperties(d.ed) },
			enabled: func(_ *app, d *drawingTab) bool { return d != nil && d.ed.Block != nil }},
		menuSep,
		// Beagle's own.
		mcmd("Cut to buffer", "", "CUT"),
		mcmd("Group all", "", "GROUP ALL;"),
		mcmd("Smash", "", "SMASH"),
	)
	return es
}

func drawMenuEntriesFor(brd bool) []menuEntry {
	if brd {
		return []menuEntry{
			mcmd("Arc", "Alt+A", "ARC"),
			mcmd("Attribute", "Alt+u", "ATTRIBUTE"),
			mcmd("Circle", "Alt+C", "CIRCLE"),
			mcmd("Dimension", "Alt+D", "DIMENSION"),
			mcmd("Frame", "Alt+F", "FRAME"),
			mcmd("Hole", "Ctrl+H", "HOLE"),
			mcmd("Line", "Alt+i", "LINE"),
			mcmd("Polygon", "Ctrl+Shift+P", "POLYGON"),
			mcmd("Rect", "Alt+R", "RECT"),
			mcmd("Signal", "Alt+S", "SIGNAL"),
			mcmd("Text...", "Ctrl+T", "TEXT"),
			mcmd("Via", "Alt+V", "VIA"),
		}
	}
	return []menuEntry{
		mcmd("Arc", "Alt+A", "ARC"),
		mcmd("Attribute", "Alt+u", "ATTRIBUTE"),
		mcmd("Bus", "Alt+B", "BUS"),
		mcmd("Circle", "Alt+C", "CIRCLE"),
		mcmd("Dimension", "Alt+D", "DIMENSION"),
		mcmd("Frame", "Alt+F", "FRAME"),
		mcmd("Junction", "Alt+J", "JUNCTION"),
		mcmd("Label", "Alt+L", "LABEL"),
		mcmd("Line", "Alt+i", "LINE"),
		mrun("Module...", "Alt+M", func(_ *app, d *drawingTab) { d.openModuleSelect() }),
		mcmd("Net", "Alt+N", "NET"),
		mcmd("Polygon", "Ctrl+Shift+P", "POLYGON"),
		mcmd("Port...", "Alt+P", "PORT"),
		mcmd("Rect", "Alt+R", "RECT"),
		mcmd("Text...", "Ctrl+T", "TEXT"),
	}
}

func viewMenuEntries(brd bool) []menuEntry {
	es := []menuEntry{
		mrun("Layer settings...", "Alt+L", func(_ *app, d *drawingTab) { d.layerDlg = newLayerDialog(d) }),
		mrun("Grid...", "Alt+G", func(_ *app, d *drawingTab) { d.gridDlg = newGridDialog(d) }),
		menuSep,
		mcmd("Mark", "Alt+M", "MARK"),
		mcmd("Show", "Alt+S", "SHOW"),
		mcmd("Info", "Ctrl+I", "INFO"),
		menuSep,
		mcmd("Redraw", "F2", "WINDOW;"),
		mcmd("Zoom to fit", "Alt+F2", "WINDOW FIT;"),
		mcmd("Zoom in", "F3", "WINDOW 2;"),
		mcmd("Zoom out", "F4", "WINDOW 0.5;"),
		mcmd("Zoom select", "Alt+Z", "WINDOW"),
	}
	if brd {
		es = append(es,
			mcmd("Flip Board", "Alt+p", "WINDOW FLIP;"),
			menuSep,
			panelEntry("Design Manager", "DesignManager"),
			panelEntry("Inspector", "Inspector"),
			panelEntry("Selection Filter", "SelectionFilter"))
	} else {
		es = append(es, menuSep,
			menuEntry{label: "Sheets", run: func(_ *app, _ *drawingTab) { toggleSheetPanel() },
				checked: func(_ *app, d *drawingTab) bool { return d.sheetPanelShown() }},
			panelEntry("Inspector", "Inspector"),
			panelEntry("Selection Filter", "SelectionFilter"),
			panelEntry("Design Manager", "DesignManager"))
	}
	es = append(es, menuSep,
		// Beagle's own.
		mcmd("Previous view", "", "WINDOW LAST;"))
	if brd {
		es = append(es,
			menuEntry{label: "Pad names", run: func(_ *app, d *drawingTab) { d.padNames = !d.padNames },
				checked: func(_ *app, d *drawingTab) bool { return d.padNames }},
			menuEntry{label: "Inner layer pads", run: func(_ *app, d *drawingTab) { d.canvas.ShowInner = !d.canvas.ShowInner },
				checked: func(_ *app, d *drawingTab) bool { return d.canvas.ShowInner }})
	}
	return es
}

func toolsMenuEntries(brd bool) []menuEntry {
	if brd {
		return []menuEntry{
			mcmd("ERC", "Alt+E", "ERC;"),
			mcmd("DRC...", "Alt+D", "DRC;"),
			mcmd("Errors", "Ctrl+E", "ERRORS;"),
			menuSep,
			mcmd("Autorouter...", "Alt+A", "AUTO"),
			mrun("BGA Autorouter...", "Alt+B", func(a *app, d *drawingTab) {
				if d != nil {
					d.openBGA()
				}
			}),
			mcmd("Ratsnest", "Alt+R", "RATSNEST;"),
			menuSep,
			mulp("Calculate print inductor...", "", "print-inductor.ulp"),
			mulp("Drill legend...", "", "drillegend-stack.ulp"),
			mulp("Element array placement...", "", "an element array ULP"),
			mulp("Mill outlines...", "", "mill-outlines.ulp"),
			mulp("Panelize...", "", "panelize.ulp"),
			mulp("Search...", "Ctrl+F", "find.ulp"),
			mulp("Statistics...", "", "statistic-brd.ulp"),
			menuSep,
			// Beagle's own.
			{label: "Ripup polygons", run: func(_ *app, d *drawingTab) { d.exec("RIPUP @;") },
				enabled: func(_ *app, d *drawingTab) bool { return d.ed.AnyPoured() }},
		}
	}
	return []menuEntry{
		mcmd("ERC", "Ctrl+Shift+E", "ERC;"),
		mcmd("Errors", "Ctrl+E", "ERRORS;"),
		// Vprobe and Vpprobe (SPICE simulation) are left out.
		menuSep,
		mulp("Renumber parts...", "", "renumber-sheet.ulp"),
		mulp("Search...", "Ctrl+F", "find.ulp"),
		mulp("Snap on grid...", "", "snap-on-grid.ulp"),
		mulp("Statistics...", "", "statistic-sch.ulp"),
		menuSep,
		// Beagle's own.
		{dynamic: func(_ *app, d *drawingTab) { d.variantMenu() }},
	}
}

// panelEntry is a View menu item showing and hiding a docked panel,
// checked while it shows.
func panelEntry(label, panel string) menuEntry {
	return menuEntry{label: label, run: func(_ *app, _ *drawingTab) { togglePanel(panel) },
		checked: func(_ *app, _ *drawingTab) bool { return editor.SharedSettings.UI.PanelShown(panel) }}
}

func libraryMenuEntries() []menuEntry {
	return []menuEntry{
		mrun("Open library manager", "Alt+m", func(_ *app, d *drawingTab) { d.openLibManager() }),
		mrun("Open library...", "Alt+O", func(_ *app, d *drawingTab) { d.openLibrary() }),
		menuSep,
		mrun("Update...", "Alt+p", func(_ *app, d *drawingTab) { d.openUpdate() }),
		mcmd("Update all", "Alt+a", "UPDATE;"),
		menuSep,
		// Beagle's own.
		mrun("Library folders...", "", func(a *app, _ *drawingTab) { a.dirDlg = newDirDialog() }),
		mrun("Show libraries (Control Panel)", "", func(a *app, _ *drawingTab) { a.showControl, a.selectControl = true, true }),
	}
}

func optionsMenuEntries() []menuEntry {
	return []menuEntry{
		mrun("Assign...", "Alt+A", func(a *app, _ *drawingTab) { a.assignDlg = newAssignDialog() }),
		mrun("Set...", "Alt+S", func(a *app, d *drawingTab) { a.setDlg = newSetDialog(d) }),
		mrun("User interface...", "Alt+U", func(a *app, d *drawingTab) { a.uiDlg = newUIDialog(a.current) }),
		// Beagle's toolbars do not move: Reset toolbars shows them again,
		// as a new installation has them.
		mrun("Reset toolbars", "Alt+R", func(a *app, _ *drawingTab) {
			ui, def := &editor.SharedSettings.UI, editor.DefaultUI()
			ui.Menu, ui.ActionToolbar, ui.ParamToolbar = def.Menu, def.ActionToolbar, def.ParamToolbar
			ui.CommandButtons, ui.CommandTexts = def.CommandButtons, def.CommandTexts
		}),
	}
}

func helpMenuEntries(editorName, key string) []menuEntry {
	return []menuEntry{
		{label: "General", key: "Alt+G", run: func(_ *app, d *drawingTab) {
			if d != nil {
				d.exec("HELP;")
			}
		}},
		{label: "Context", key: "F1", run: func(a *app, d *drawingTab) {
			// Eagle's help for what is being done: the active command's
			// page, or the editor's.
			if d != nil && d.ed.Active() != "" {
				a.showHelp(d.ed.Active())
				return
			}
			if editorName == "Control Panel" {
				a.showHelp("Overview")
				return
			}
			a.showHelp(editorName)
		}},
		mrun("Documentation", "", func(a *app, _ *drawingTab) { a.showHelp("Overview") }),
		menuSep,
		mrun(editorName, key, func(a *app, _ *drawingTab) {
			if editorName == "Control Panel" {
				a.showHelp("Overview")
				return
			}
			a.showHelp(editorName)
		}),
		menuSep,
		mrun("About Beagle", "Alt+A", func(a *app, _ *drawingTab) {
			a.status = "Beagle: an Eagle-compatible EDA editor."
			a.showControl, a.selectControl = true, true
		}),
	}
}

// windowMenus are the menus of a drawing's window: a library's or a
// schematic's or board's.
func (d *drawingTab) windowMenus() []menuEntry {
	if d.ed.Kind == editor.Library {
		return libraryMenus(d)
	}
	return editorMenus(d)
}

// controlPanelMenus are the Control Panel's menus as Eagle's. Left out:
// Options > Proxy settings... and Data collection and use... (Autodesk's
// online services).
func controlPanelMenus() []menuEntry {
	openKind := func(label, key, ext, name string) menuEntry {
		return mrun(label, key, func(a *app, _ *drawingTab) {
			if p, ok := openFileDialog("Open", filterFor(ext, name), startDir("")); ok {
				a.open(p)
			}
		})
	}
	newText := func(label, key string) menuEntry {
		return mrun(label, key, func(a *app, _ *drawingTab) { a.addTab(newTextTab("")) })
	}
	return []menuEntry{
		{label: "File", sub: []menuEntry{
			{label: "New", key: "Alt+N", sub: []menuEntry{
				mrun("Project", "Alt+P", func(a *app, _ *drawingTab) {
					// Eagle adds a folder to the projects tree; Beagle asks
					// for it (the folder dialog can make a new one).
					if dir, ok := folderDialog("New project"); ok {
						a.openProject(dir)
					}
				}),
				menuSep,
				mrun("Schematic", "Alt+S", func(a *app, _ *drawingTab) { a.newDrawing(editor.Schematic) }),
				mrun("Board", "Alt+B", func(a *app, _ *drawingTab) { a.newDrawing(editor.Board) }),
				mrun("Library", "Alt+L", func(a *app, _ *drawingTab) { a.newDrawing(editor.Library) }),
				mrun("Design Block", "Alt+D", func(a *app, _ *drawingTab) { a.newDesignBlock() }),
				menuSep,
				// The CAM Processor with an empty job and no board (Eagle's
				// template_empty.cam; Process Job off until a board is chosen).
				mrun("CAM Job", "Alt+J", func(a *app, _ *drawingTab) { a.addTab(newEmptyCamTab()) }),
				menuSep,
				newText("ULP", "Alt+U"),
				newText("Script", "Alt+c"),
				newText("Text", "Alt+T"),
			}},
			{label: "Open", key: "Alt+O", sub: []menuEntry{
				mrun("Project", "Alt+P", func(a *app, _ *drawingTab) {
					if dir, ok := folderDialog("Open project"); ok {
						a.openProject(dir)
					}
				}),
				menuSep,
				openKind("Schematic...", "Alt+S", ".sch", "Schematics"),
				openKind("Board...", "Alt+B", ".brd", "Boards"),
				openKind("Library...", "Alt+L", ".lbr", "Libraries"),
				mrun("Design Block...", "Alt+D", func(a *app, _ *drawingTab) {
					dir := ""
					if dirs := editor.SharedSettings.DblPath; len(dirs) > 0 {
						dir = dirs[0]
					}
					if p, ok := openFileDialog("Open Design Block", filterFor(".dbl", "Design blocks"), dir); ok {
						if err := a.openDesignBlock(p); err != nil {
							a.status = err.Error()
						}
					}
				}),
				menuSep,
				openKind("CAM Job...", "Alt+J", ".cam", "CAM Processor Job Files"),
				menuSep,
				openKind("ULP...", "Alt+U", ".ulp", "User Language Programs"),
				openKind("Script...", "Alt+c", ".scr", "Scripts"),
				openKind("Text...", "Alt+T", ".txt", "Text files"),
			}},
			{label: "Open recent projects", key: "Alt+r", dynamic: func(a *app, _ *drawingTab) { a.recentProjectsMenu() }},
			menuSep,
			mrun("Save all", "Alt+l", func(a *app, _ *drawingTab) { a.saveAll() }),
			menuSep,
			{label: "Close project", key: "Alt+C", run: func(a *app, _ *drawingTab) { a.closeProject() },
				enabled: func(a *app, _ *drawingTab) bool { return a.project != "" }},
			mrun("Exit", "Alt+X", func(a *app, _ *drawingTab) { a.quit() }),
			menuSep,
			// Beagle's own.
			{dynamic: func(a *app, _ *drawingTab) { a.recentMenu() }},
		}},
		{label: "View", sub: []menuEntry{
			{label: "Extended mode", key: "Alt+E", run: func(a *app, _ *drawingTab) { a.setCpExtended(!cpExtended()) },
				checked: func(*app, *drawingTab) bool { return cpExtended() }},
			mrun("Refresh", "F5", func(a *app, _ *drawingTab) { a.refreshControl() }),
			mrun("Search in tree", "Ctrl+F", func(a *app, _ *drawingTab) { a.cpOpenSearch() }),
			{label: "Sort", key: "Alt+S", sub: []menuEntry{
				{label: "by name", key: "Alt+n", run: func(a *app, _ *drawingTab) { a.setCpSort(false) },
					checked: func(*app, *drawingTab) bool { return !cpByType() }},
				{label: "by type", key: "Alt+t", run: func(a *app, _ *drawingTab) { a.setCpSort(true) },
					checked: func(*app, *drawingTab) bool { return cpByType() }},
			}},
		}},
		{label: "Options", sub: []menuEntry{
			mrun("Directories...", "Alt+D", func(a *app, _ *drawingTab) { a.dirDlg = newDirDialog() }),
			mrun("Backup / Locking...", "Alt+B", func(a *app, _ *drawingTab) { a.backupDlg = newBackupDialog() }),
			mrun("User interface...", "Alt+U", func(a *app, _ *drawingTab) { a.uiDlg = newUIDialog(a.current) }),
		}},
		{dynamic: func(a *app, _ *drawingTab) { a.windowMenu() }},
		{label: "Help", sub: helpMenuEntries("Control Panel", "Alt+C")},
	}
}

// recentProjectsMenu is File > Open recent projects ("empty" when there
// are none, as Eagle's).
func (a *app) recentProjectsMenu() {
	if !beginMenu("Open recent projects") {
		return
	}
	recent := editor.SharedSettings.RecentProjects
	if len(recent) == 0 {
		menuItemV("empty", "", false, false)
	}
	for i, p := range recent {
		if menuItem(fmt.Sprintf("%s##rp%d", p, i)) {
			a.openProject(p)
		}
	}
	imgui.EndMenu()
}
