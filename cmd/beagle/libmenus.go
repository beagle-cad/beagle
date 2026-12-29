package main

import (
	"sort"
	"strings"

	"beagle/internal/eagle"

	"github.com/AllenDang/cimgui-go/imgui"
)

// The library editor's menus, as Eagle 9.6.1 shows them for a library with
// no object open, a footprint, a symbol and a device. Eagle's Create
// managed library... and Update all assets to latest version... go online
// (Autodesk's library service) and are left out (Beagle has no cloud
// features).

// libraryMenus are the menus of a library window.
func libraryMenus(d *drawingTab) []menuEntry {
	kind := d.ed.LibKind
	if d.ed.LibObject == "" {
		kind = ""
	}
	return []menuEntry{
		{label: "File", sub: libFileEntries(kind)},
		{label: "Edit", sub: libEditEntries(kind)},
		{label: "Draw", sub: libDrawEntries(kind)},
		{label: "View", sub: libViewEntries(kind)},
		{label: "Library", sub: libLibraryEntries()},
		{label: "Options", sub: optionsMenuEntries()},
		{dynamic: func(a *app, _ *drawingTab) { a.windowMenu() }},
		{label: "Help", sub: helpMenuEntries("Library Editor", "Alt+L")},
	}
}

func libFileEntries(kind string) []menuEntry {
	es := []menuEntry{
		mrun("New", "Ctrl+N", func(_ *app, d *drawingTab) { d.fileNew() }),
		mrun("Open...", "Ctrl+O", func(a *app, _ *drawingTab) { a.askOpenFile() }),
		{dynamic: func(a *app, _ *drawingTab) { a.recentMenu() }},
		menuSep,
		mrun("Save", "Ctrl+S", func(_ *app, d *drawingTab) { d.saveOrAsk() }),
		mrun("Save as...", "Alt+a", func(_ *app, d *drawingTab) { d.saveAs() }),
		mrun("Save Copy for EAGLE 7.x...", "", func(_ *app, d *drawingTab) { d.saveCopy7() }),
		mrun("Save all", "Alt+l", func(a *app, _ *drawingTab) { a.saveAll() }),
		menuSep,
		mrun("Print setup...", "Alt+i", func(a *app, d *drawingTab) { a.printDlg = newPrintSetup(d) }),
	}
	if kind != "" {
		es = append(es, mrun("Print...", "Ctrl+P", func(a *app, d *drawingTab) { a.printDlg = newPrintDialog(d) }))
	}
	imp := []menuEntry{mulp("BSDL...", "", "bsdl.ulp")}
	if kind == "package" || kind == "symbol" { // (devices and no object: BSDL only)
		imp = append(imp, mulp("DXF...", "", "import-dxf.ulp"))
	}
	ex := func(label, kind, ext string) menuEntry {
		return mrun(label, "", func(_ *app, d *drawingTab) { d.exportFile(kind, ext, label, 300) })
	}
	return append(es, menuSep,
		menuEntry{label: "Import", key: "Alt+I", sub: imp},
		menuEntry{label: "Export", key: "Alt+E", sub: []menuEntry{
			ex("Script", "SCRIPT", ".scr"),
			ex("Directory", "DIRECTORY", ".lst"),
			ex("Image", "IMAGE", ".png"),
		}},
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
}

var (
	mUndo     = mcmd("Undo", "Ctrl+Z", "UNDO;")
	mRedo     = mcmd("Redo", "Ctrl+Y", "REDO;")
	mUndoList = mrun("Undo/Redo list...", "", func(_ *app, d *drawingTab) { d.openUndoList() })
	mStop     = menuEntry{label: "Stop command", run: func(_ *app, d *drawingTab) { d.ed.Cancel() },
		enabled: func(_ *app, d *drawingTab) bool { return d.ed.Active() != "" }}
	mObjDescription = mrun("Description...", "Alt+i", func(_ *app, d *drawingTab) { d.startCommand("DESCRIPTION;") })
)

func libEditEntries(kind string) []menuEntry {
	switch kind {
	case "":
		return []menuEntry{mUndoList, menuSep, mStop, menuSep, mcmd("Optimize", "Alt+O", "OPTIMIZE")}
	case "deviceset":
		return []menuEntry{
			mUndo, mRedo, mUndoList, menuSep, mStop, menuSep,
			mrun("Add...", "Ctrl+Shift+A", func(_ *app, d *drawingTab) { d.ed.Cancel(); d.symbolChooser = true }),
			mcmd("Change...", "Alt+C", "CHANGE"),
			mcmd("Connect...", "Alt+C", "CONNECT;"),
			mcmd("Copy", "Ctrl+Shift+C", "COPY"),
			mcmd("Delete", "Ctrl+D", "DELETE"),
			mcmd("Group", "Alt+G", "GROUP"),
			mcmd("Move", "Ctrl+M", "MOVE"),
			mcmd("Name", "Ctrl+Shift+N", "NAME"),
			mcmd("Package...", "Alt+P", "PACKAGE;"),
			mcmd("Paintroller...", "", "PAINTROLLER"),
			mrun("Prefix...", "Alt+x", func(_ *app, d *drawingTab) { d.openPrefix() }),
			mcmd("Technology...", "Alt+h", "TECHNOLOGY;"),
			mrun("Value...", "Alt+V", func(_ *app, d *drawingTab) { d.valuePopup = true }),
			menuSep,
			mObjDescription,
			menuSep,
			// Beagle's own.
			mcmd("Attribute", "", "ATTRIBUTE"),
		}
	}
	es := []menuEntry{
		mUndo, mRedo, mUndoList, menuSep, mStop, menuSep,
		mcmd("Change...", "Alt+C", "CHANGE"),
		mcmd("Copy", "Ctrl+Shift+C", "COPY"),
		mcmd("Delete", "Ctrl+D", "DELETE"),
		mcmd("Group", "Alt+G", "GROUP"),
	}
	if kind == "package" {
		es = append(es, mcmd("Lock", "", "LOCK"))
	}
	return append(es,
		mcmd("Mirror", "", "MIRROR"),
		mcmd("Miter", "", "MITER"),
		mcmd("Move", "Ctrl+M", "MOVE"),
		mcmd("Name", "Ctrl+Shift+N", "NAME"),
		mcmd("Optimize", "Alt+O", "OPTIMIZE"),
		mcmd("Paintroller...", "", "PAINTROLLER"),
		mcmd("Paste", "Alt+e", "PASTE"),
		mcmd("Rotate", "", "ROTATE"),
		mcmd("Split", "Alt+S", "SPLIT"),
		menuSep,
		mObjDescription,
		menuSep,
		// Beagle's own.
		mcmd("Cut to buffer", "", "CUT"),
		mcmd("Group all", "", "GROUP ALL;"),
	)
}

func libDrawEntries(kind string) []menuEntry {
	switch kind {
	case "package":
		return []menuEntry{
			mcmd("Arc", "Alt+A", "ARC"),
			mcmd("Circle", "Alt+C", "CIRCLE"),
			mcmd("Dimension", "Alt+D", "DIMENSION"),
			mcmd("Frame", "Alt+F", "FRAME"),
			mcmd("Hole", "Ctrl+H", "HOLE"),
			mcmd("Line", "Alt+i", "LINE"),
			mcmd("Pad", "Alt+P", "PAD"),
			mcmd("Polygon", "Ctrl+Shift+P", "POLYGON"),
			mcmd("Rect", "Alt+R", "RECT"),
			mcmd("Smd", "Alt+S", "SMD"),
			mcmd("Text...", "Ctrl+T", "TEXT"),
		}
	case "symbol":
		return []menuEntry{
			mcmd("Arc", "Alt+A", "ARC"),
			mcmd("Circle", "Alt+C", "CIRCLE"),
			mcmd("Dimension", "Alt+D", "DIMENSION"),
			mcmd("Frame", "Alt+F", "FRAME"),
			mcmd("Line", "Alt+i", "LINE"),
			mcmd("Pin", "Alt+P", "PIN"),
			mcmd("Polygon", "Ctrl+Shift+P", "POLYGON"),
			mcmd("Rect", "Alt+R", "RECT"),
			mcmd("Text...", "Ctrl+T", "TEXT"),
		}
	case "deviceset":
		return []menuEntry{mcmd("Attribute", "Alt+u", "ATTRIBUTE")}
	}
	// No object open: Eagle's Draw menu opens empty.
	return []menuEntry{}
}

func libViewEntries(kind string) []menuEntry {
	es := []menuEntry{
		mrun("Layer settings...", "Alt+L", func(_ *app, d *drawingTab) { d.layerDlg = newLayerDialog(d) }),
		mrun("Grid...", "Alt+G", func(_ *app, d *drawingTab) { d.gridDlg = newGridDialog(d) }),
		menuSep,
	}
	if kind != "" {
		es = append(es,
			mcmd("Mark", "Alt+M", "MARK"),
			mcmd("Show", "Alt+S", "SHOW"),
			mcmd("Info", "Ctrl+I", "INFO"),
			menuSep)
	}
	es = append(es,
		mcmd("Redraw", "F2", "WINDOW;"),
		mcmd("Zoom to fit", "Alt+F2", "WINDOW FIT;"),
		mcmd("Zoom in", "F3", "WINDOW 2;"),
		mcmd("Zoom out", "F4", "WINDOW 0.5;"),
		mcmd("Zoom select", "Alt+Z", "WINDOW"))
	if kind == "package" || kind == "symbol" {
		es = append(es, menuSep,
			panelEntry("Inspector", "Inspector"),
			panelEntry("Selection Filter", "SelectionFilter"))
	}
	return append(es, menuSep,
		// Beagle's own.
		mcmd("Previous view", "", "WINDOW LAST;"))
}

func libLibraryEntries() []menuEntry {
	hasObject := func(_ *app, d *drawingTab) bool { return d.ed.LibObject != "" }
	return []menuEntry{
		mrun("Description...", "Alt+i", func(_ *app, d *drawingTab) { d.startCommand("DESCRIPTION *;") }),
		menuSep,
		{label: "Table of contents", key: "Alt+T", run: func(_ *app, d *drawingTab) { d.ed.CloseLibObject() },
			enabled: hasObject},
		mrun("Manage devices...", "Alt+d", func(_ *app, d *drawingTab) { d.openLibEdit("deviceset") }),
		mrun("Manage packages...", "Alt+p", func(_ *app, d *drawingTab) { d.openLibEdit("package") }),
		mrun("Manage symbols...", "Alt+s", func(_ *app, d *drawingTab) { d.openLibEdit("symbol") }),
		menuSep,
		mrun("Remove...", "Alt+v", func(_ *app, d *drawingTab) { d.openRemove() }),
		{label: "Rename...", key: "Alt+R", run: func(_ *app, d *drawingTab) { d.openRename() }, enabled: hasObject},
		mrun("Update...", "Alt+p", func(_ *app, d *drawingTab) { d.openUpdate() }),
		menuSep,
		// Beagle's own.
		mrun("Library folders...", "", func(a *app, _ *drawingTab) { a.dirDlg = newDirDialog() }),
		mrun("Show libraries (Control Panel)", "", func(a *app, _ *drawingTab) { a.showControl, a.selectControl = true, true }),
	}
}

// --- Eagle's "Edit" dialog (Library > Manage ..., EDIT with no name) -------------

// libKinds are the Edit dialog's tabs: the object kind, the tab, the list
// header and the name extension.
var libKinds = []struct{ kind, tab, header, ext string }{
	{"deviceset", "Devices", "Device", ".dev"},
	{"package", "Footprints", "Footprint", ".pac"},
	{"symbol", "Symbols", "Symbol", ".sym"},
}

// libEditDialog lists a library's devices, footprints or symbols (a tab
// each); OK edits the chosen one, or creates the one named under "New ...
// Name:". Import... copies objects from another library (COPY
// object@library).
type libEditDialog struct {
	opened  bool
	tab     int
	setTab  int // frames left to select tab (ImGui applies it a frame late)
	sel     string
	newName string
}

const libEditTitle = "Edit"

func (d *drawingTab) openLibEdit(kind string) {
	ld := &libEditDialog{setTab: 2}
	for i, k := range libKinds {
		if k.kind == kind {
			ld.tab = i
		}
	}
	d.libEditDlg = ld
}

// libNames are the names of a library's objects of a kind, sorted.
func libNames(l *eagle.Library, kind string) []string {
	var out []string
	if l == nil {
		return nil
	}
	switch kind {
	case "deviceset":
		if l.Devicesets != nil {
			for _, x := range l.Devicesets.Devicesets {
				out = append(out, x.Name)
			}
		}
	case "package":
		if l.Packages != nil {
			for _, x := range l.Packages.Packages {
				out = append(out, x.Name)
			}
		}
	case "symbol":
		if l.Symbols != nil {
			for _, x := range l.Symbols.Symbols {
				out = append(out, x.Name)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

func (d *drawingTab) drawLibEdit() {
	ld := d.libEditDlg
	if ld == nil {
		return
	}
	if !ld.opened {
		imgui.OpenPopupStr(libEditTitle)
		ld.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(318, 402), imgui.CondAppearing)
	if !beginModal(libEditTitle, nil, 0) {
		d.libEditDlg = nil
		return
	}
	bh := imgui.FrameHeightWithSpacing() + 8
	if imgui.BeginTabBar("##kinds") {
		for i, k := range libKinds {
			flags := imgui.TabItemFlagsNone
			if ld.setTab > 0 && i == ld.tab {
				flags = imgui.TabItemFlagsSetSelected
			}
			open := imgui.BeginTabItemV(k.tab, nil, flags)
			if open {
				tabUnderline()
			}
			noteButton("tab:"+k.tab, imgui.ItemRectMin(), imgui.ItemRectMax())
			if !open {
				continue
			}
			if i != ld.tab && ld.setTab == 0 {
				ld.tab, ld.sel = i, ""
			}
			listH := imgui.ContentRegionAvail().Y - bh - 2*imgui.FrameHeightWithSpacing()
			flags2 := imgui.TableFlagsBorders | imgui.TableFlagsScrollY
			if imgui.BeginTableV("##objs", 1, flags2, imgui.Vec2{X: -1, Y: listH}, 0) {
				imgui.TableSetupScrollFreeze(0, 1)
				imgui.TableSetupColumn(k.header)
				imgui.TableHeadersRow()
				for _, n := range libNames(d.ed.File.Drawing.Library, k.kind) {
					imgui.TableNextRow()
					imgui.TableNextColumn()
					if selectableV(n+"##"+k.kind, strings.EqualFold(ld.sel, n), imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
						ld.sel, ld.newName = n, ""
						if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
							d.libEditOK(ld)
						}
					}
				}
				imgui.EndTable()
			}
			imgui.TextUnformatted("New " + k.header + " Name:")
			imgui.SetNextItemWidth(-1)
			if imgui.InputTextWithHint("##new", "", &ld.newName, 0, nil) && ld.newName != "" {
				ld.sel = ""
			}
			noteField("field:New "+k.header+" Name", ld.newName)
			imgui.EndTabItem()
		}
		imgui.EndTabBar()
	}
	if ld.setTab > 0 {
		ld.setTab--
	}
	if d.libEditDlg == nil {
		imgui.CloseCurrentPopup()
		imgui.EndPopup()
		return
	}
	bw := px(80)
	sp := imgui.CurrentStyle().ItemSpacing().X
	imgui.SetCursorPosY(imgui.WindowHeight() - bh)
	imgui.SetCursorPosX(imgui.WindowWidth() - 3*bw - 2*sp - imgui.CurrentStyle().WindowPadding().X)
	done := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || imgui.IsKeyPressedBool(imgui.KeyEnter) {
		done = d.libEditOK(ld)
	}
	imgui.SameLine()
	if dialogButton("Import...", imgui.Vec2{X: bw, Y: 0}) {
		// Eagle's: the ADD browser over the libraries in use, titled
		// "Eagle", with footprints, devices or symbols.
		ad := newAddDialog()
		ad.importExt = libKinds[ld.tab].ext
		d.addDlg = ad
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || d.addDlg == nil && escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		d.libEditDlg = nil
	} else if d.addDlg != nil && d.addDlg.importExt != "" {
		d.addDlg.draw(d)
	}
	imgui.EndPopup()
}

// libEditOK edits the chosen object or creates the named one (EDIT
// name.ext); false when nothing is chosen.
func (d *drawingTab) libEditOK(ld *libEditDialog) bool {
	name := strings.TrimSpace(ld.newName)
	if name == "" {
		name = ld.sel
	}
	if name == "" {
		return false
	}
	d.exec("EDIT '" + strings.ReplaceAll(name+libKinds[ld.tab].ext, "'", "''") + "';")
	d.libEditDlg = nil
	return true
}

// --- one-field dialogs: Remove, Rename, Prefix ------------------------------------

// fieldDialog is a dialog with a label, one field, OK and Cancel; OK runs
// the command run makes of the field's text.
type fieldDialog struct {
	opened       bool
	title, label string
	text         string
	focus        bool
	run          func(text string) string
}

func (d *drawingTab) openRemove() {
	d.fieldDlg = &fieldDialog{title: "Remove", label: "Name of the file or object to remove:", focus: true,
		run: func(t string) string { return "REMOVE '" + strings.ReplaceAll(t, "'", "''") + "';" }}
}

func (d *drawingTab) openRename() {
	name, ext := d.ed.LibObject, map[string]string{"deviceset": ".dev", "package": ".pac", "symbol": ".sym"}[d.ed.LibKind]
	if name == "" {
		return
	}
	d.fieldDlg = &fieldDialog{title: "Rename", label: "Enter new name for '" + name + "':", text: name, focus: true,
		run: func(t string) string {
			q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
			return "RENAME " + q(name+ext) + " " + q(t) + ";"
		}}
}

func (d *drawingTab) openPrefix() {
	ds := d.ed.LibDeviceset()
	if ds == nil {
		return
	}
	d.fieldDlg = &fieldDialog{title: "Prefix", label: "New prefix: ", text: ds.Prefix, focus: true,
		run: func(t string) string { return "PREFIX '" + strings.ReplaceAll(t, "'", "''") + "';" }}
}

func (d *drawingTab) drawFieldDialog() {
	fd := d.fieldDlg
	if fd == nil {
		return
	}
	if !fd.opened {
		imgui.OpenPopupStr(fd.title)
		fd.opened = true
	}
	if !beginModal(fd.title, nil, imgui.WindowFlagsAlwaysAutoResize) {
		d.fieldDlg = nil
		return
	}
	imgui.TextUnformatted(fd.label)
	imgui.SetNextItemWidth(px(300))
	if fd.focus {
		imgui.SetKeyboardFocusHere()
		fd.focus = false
	}
	enter := imgui.InputTextWithHint("##field", "", &fd.text, imgui.InputTextFlagsEnterReturnsTrue, nil)
	noteField("field:"+strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(fd.label), ":")), fd.text)
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	done := false
	if (dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || enter) && strings.TrimSpace(fd.text) != "" {
		d.exec(fd.run(strings.TrimSpace(fd.text)))
		done = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		done = true
	}
	if done {
		imgui.CloseCurrentPopup()
		d.fieldDlg = nil
	}
	imgui.EndPopup()
}

// drawValuePopup is the device editor's Value...: Eagle opens a small
// menu, "off" and "on" (VALUE OFF / ON: whether a part's value may be
// changed).
func (d *drawingTab) drawValuePopup() {
	const id = "##devvalue"
	if d.valuePopup {
		imgui.OpenPopupStr(id)
		d.valuePopup = false
	}
	if imgui.BeginPopup(id) {
		ds := d.ed.LibDeviceset()
		on := ds != nil && ds.Uservalue
		if menuItemV("off", "", !on, ds != nil) {
			d.exec("VALUE OFF;")
		}
		if menuItemV("on", "", on, ds != nil) {
			d.exec("VALUE ON;")
		}
		imgui.EndPopup()
	}
}
