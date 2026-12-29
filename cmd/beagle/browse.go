package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/layers"
	"beagle/internal/render"
	"beagle/internal/scene"
)

// libIndex holds what the ADD browser lists of every library in use. The
// libraries are read in the background the first time the browser opens
// (Eagle's managed libraries are some 160 MB).
var libIndex = struct {
	sync.Mutex
	libs    map[string]*editor.LibInfo
	pending map[string]bool
}{libs: map[string]*editor.LibInfo{}, pending: map[string]bool{}}

// indexLibraries returns the index entries of the files (nil for those not
// read yet) and starts reading the missing ones.
func indexLibraries(files []string) []*editor.LibInfo {
	libIndex.Lock()
	defer libIndex.Unlock()
	out := make([]*editor.LibInfo, len(files))
	var todo []string
	for i, p := range files {
		out[i] = libIndex.libs[p]
		if out[i] == nil && !libIndex.pending[p] {
			libIndex.pending[p] = true
			todo = append(todo, p)
		}
	}
	if len(todo) > 0 {
		go func() {
			sem := make(chan struct{}, 8)
			var wg sync.WaitGroup
			for _, p := range todo {
				wg.Add(1)
				sem <- struct{}{}
				go func() {
					defer wg.Done()
					defer func() { <-sem }()
					li := editor.IndexLibrary(p)
					libIndex.Lock()
					libIndex.libs[p] = li
					delete(libIndex.pending, p)
					libIndex.Unlock()
				}()
			}
			wg.Wait()
		}()
	}
	return out
}

// addDialog is the library browser of ADD, laid out like Eagle's: a tree
// of the libraries in use with their devices (footprints in a board), the
// symbol and footprint previews, the description, the attributes, and the
// search fields with their filters.
type addDialog struct {
	opened        bool
	search        string
	attrs         string
	pads, smds    bool
	useDesc       bool
	hideUnpopular bool
	preview       bool
	focusSearch   bool
	minLeft       float32  // the tree's side's smallest width: its check boxes
	files         []string // the libraries in use when the browser opened

	// The selection: a library alone (its description shown), or a
	// device or footprint in it.
	lib *editor.LibInfo
	dev *editor.DeviceInfo
	pkg *editor.PackageInfo
	// sym is the symbol chosen in the Import... browser of the Symbols tab.
	sym *editor.SymbolInfo
	// err is the Error over the browser: OK with a library selected
	// (Eagle's words, in a schematic too).
	err string
	// first is the first match listed (Enter takes it when nothing is
	// selected).
	firstLib *editor.LibInfo
	firstDev *editor.DeviceInfo
	firstPkg *editor.PackageInfo
	firstSym *editor.SymbolInfo

	symView, pkgView preview

	// replace makes it REPLACE's browser: titled "REPLACE", OK starts
	// REPLACE with the device chosen (a click on a part replaces it).
	replace bool
	// importExt makes it the Import... browser of a library's Edit dialog
	// (".pac": footprints, ".dev": devices, ".sym": symbols), titled "Eagle"
	// as Eagle's: OK copies the chosen object into the library (COPY
	// name.ext@library).
	importExt string
	// importTitle replaces the import browser's title ("Import Package":
	// the package variant dialog's Import...), and imported is called with
	// the name of the object copied.
	importTitle string
	imported    func(name string)
}

// preview is one preview pane with the scene it shows.
type preview struct {
	canvas *render.Canvas
	key    string
	light  bool // a package on white (Eagle's package variant dialog)
}

func newAddDialog() *addDialog {
	// The keyboard starts on the list, as Eagle's.
	return &addDialog{pads: true, smds: true, useDesc: true, preview: true}
}

// ChooseDevice opens the library browser (editor.DeviceChooser).
func (d *drawingTab) ChooseDevice(e *editor.Editor) {
	if d.addDlg == nil {
		d.addDlg = newAddDialog()
	}
	d.addDlg.opened = false
}

func (ad *addDialog) draw(d *drawingTab) {
	title := "ADD"
	if ad.replace {
		title = "REPLACE"
	}
	if ad.importExt != "" {
		title = "Eagle"
		if ad.importTitle != "" {
			title = ad.importTitle
		}
	}
	if !ad.opened {
		imgui.OpenPopupStr(title)
		ad.opened = true
	}
	// Eagle's size (Dialog.Add.Brd.Size 1028 x 720 inside).
	size := dialogSize(1044, 759)
	imgui.SetNextWindowSizeV(size, imgui.CondAppearing)
	if d.ed.Kind != editor.Board && ad.importExt == "" {
		// The schematic's has Attributes and Hide Unpopular Parts too.
		dialogMinNext = &imgui.Vec2{X: 635, Y: 257}
	}
	if !beginModal(title, nil, 0) {
		dialogMinNext = nil
		// Only OK and Cancel close the browser; if the popup was closed
		// otherwise (its window was hidden for a frame), open it again.
		ad.opened = false
		return
	}
	board := d.ed.Kind == editor.Board
	if ad.importExt != "" {
		board = ad.importExt == ".pac"
	}
	if ad.files == nil {
		ad.files = editor.SharedSettings.UsedLibraryFiles()
	}
	files := ad.files
	libs := indexLibraries(files)
	read := 0
	for _, l := range libs {
		if l != nil {
			read++
		}
	}

	// Eagle's layout: the tree 571 of every 1006 pixels wide, the details
	// right of a 5 pixel splitter; under the tree the check boxes (6 below
	// it), Search (and Attributes) with its clear button, all in line with
	// the field's left; the buttons 16 below.
	avail := imgui.ContentRegionAvail()
	fields := float32(1)
	if !board && ad.importExt == "" {
		fields = 2
	}
	bottom := px(6+14) + fields*px(26) + px(16+28)
	// The tree's side is never narrower than its check boxes, as Eagle's
	// (which then leaves the rest to the details, its smallest dialog).
	leftW := min(max(avail.X*571/1006, ad.minLeft), avail.X-px(10))
	h := avail.Y - bottom
	top := imgui.CursorScreenPos()
	ad.libraryTable(d, files, libs, board, leftW, h)
	// The fields' left, Eagle's 74 inside; past the longest label, as its
	// grid's column (92 in the schematic's, for Attributes).
	fx := top.X + px(63)
	if fields > 1 {
		fx = max(fx, top.X+imgui.CalcTextSize("Attributes").X+px(26))
	}
	at := func(x, y float32) { imgui.SetCursorScreenPos(imgui.Vec2{X: x, Y: y}) }
	cy := top.Y + h + px(6)
	if ad.importExt == ".sym" {
		// Eagle's symbol browser has Description and Preview only.
		at(fx, cy)
	} else {
		at(fx, cy)
		checkbox("Pads", &ad.pads)
		at(fx+px(65), cy)
		checkbox("Smds", &ad.smds)
		at(fx+px(134), cy)
	}
	checkbox("Description", &ad.useDesc)
	// The others at the right, or after the one before when it is narrow.
	gap := px(12)
	next := imgui.ItemRectMax().X + gap
	need := next - top.X
	if !board && ad.importExt == "" {
		// The schematic's ADD only.
		at(max(top.X+leftW-px(63)-px(20)-imgui.CalcTextSize("Hide Unpopular Parts").X-px(22), next), cy)
		checkbox("Hide Unpopular Parts", &ad.hideUnpopular)
		next = imgui.ItemRectMax().X + gap
		need += imgui.ItemRectSize().X + gap
	}
	at(max(top.X+leftW-imgui.CalcTextSize("Preview").X-px(20), next), cy)
	checkbox("Preview", &ad.preview)
	ad.minLeft = need + imgui.ItemRectSize().X + px(2)
	field := func(label, id string, s *string, focus bool, y float32) {
		at(top.X, y+px(1))
		imgui.AlignTextToFramePadding()
		imgui.Text(label)
		at(fx-px(26), y+px(1))
		if clearButton("##clear"+id, imgui.Vec2{X: px(26), Y: px(24)}) {
			*s = ""
		}
		at(fx, y+px(1))
		imgui.SetNextItemWidth(top.X + leftW - fx)
		if focus {
			imgui.SetKeyboardFocusHere()
		}
		imgui.InputTextWithHint("##"+id, "", s, 0, nil)
		noteButton("field:"+label, imgui.ItemRectMin(), imgui.ItemRectMax())
	}
	fy := cy + px(14)
	field("Search", "search", &ad.search, ad.focusSearch, fy)
	ad.focusSearch = false
	if !board && ad.importExt == "" {
		field("Attributes", "attrs", &ad.attrs, false, fy+px(26))
	}
	at(top.X+leftW+px(5), top.Y)
	imgui.BeginGroup()
	ad.details(d, avail.X-leftW-px(5), avail.Y-px(16+28), board)
	imgui.EndGroup()
	at(top.X, top.Y+avail.Y-px(28))
	if read < len(files) {
		imgui.AlignTextToFramePadding()
		imgui.TextDisabled(fmt.Sprintf("Reading libraries: %d of %d", read, len(files)))
	}
	if enterPressed() && ad.dev == nil && ad.pkg == nil && ad.sym == nil && d.libMgr == nil && ad.err == "" {
		if ad.lib != nil {
			// A library is no part: Eagle's Error (ok).
			ad.ok(d)
		} else if ad.firstLib != nil {
			ad.lib, ad.dev, ad.pkg, ad.sym = ad.firstLib, ad.firstDev, ad.firstPkg, ad.firstSym
		}
	}
	// Eagle's buttons: OK 80, Open Library Manager 137, Cancel 78, 6
	// apart, at the right.
	right := top.X + avail.X
	at(right-px(78+6+137+6+80), top.Y+avail.Y-px(28))
	if dialogButton("OK", imgui.Vec2{X: px(80), Y: 0}) || (enterPressed() && d.libMgr == nil && ad.err == "" && (ad.dev != nil || ad.pkg != nil || ad.sym != nil)) {
		ad.ok(d)
	}
	at(right-px(78+6+137), top.Y+avail.Y-px(27))
	if dialogButton("Open Library Manager", imgui.Vec2{X: px(137), Y: 0}) {
		d.openLibManager()
	}
	at(right-px(78), top.Y+avail.Y-px(27))
	if dialogButton("Cancel", imgui.Vec2{X: px(78), Y: 0}) || escPressed() {
		d.addDlg = nil
		if a := d.ed.Active(); a == "ADD" || a == "REPLACE" {
			d.ed.Stop() // Eagle: Esc in the browser ends ADD
		}
	}
	if ad.err != "" {
		imgui.OpenPopupStr("Error##add")
	}
	if beginModal("Error##add", nil, imgui.WindowFlagsAlwaysAutoResize) {
		if messageBox(iconError, ad.err, []string{"OK"}, 0) >= 0 || escPressed() {
			ad.err = ""
			imgui.CloseCurrentPopup()
		}
		imgui.EndPopup()
	}
	if d.addDlg == nil {
		imgui.CloseCurrentPopup()
	} else {
		d.drawLibManager()
	}
	imgui.EndPopup()
}

// libraryTable is the tree of libraries with their devices or footprints,
// filtered by the search fields.
func (ad *addDialog) libraryTable(d *drawingTab, files []string, libs []*editor.LibInfo, board bool, w, h float32) {
	flags := imgui.TableFlagsResizable | imgui.TableFlagsRowBg | imgui.TableFlagsBordersOuter |
		imgui.TableFlagsBordersV | imgui.TableFlagsScrollY | imgui.TableFlagsSortable
	// Eagle's rows: 16 pixels, alternately 238 and 245 gray.
	imgui.PushStyleVarVec2(imgui.StyleVarCellPadding, imgui.Vec2{X: px(4), Y: 0})
	imgui.PushStyleColorVec4(imgui.ColTableRowBg, rgb(238, 238, 238))
	imgui.PushStyleColorVec4(imgui.ColTableRowBgAlt, rgb(245, 245, 245))
	defer func() {
		imgui.PopStyleColorV(2)
		imgui.PopStyleVar()
	}()
	if !imgui.BeginTableV("libraries", 4, flags, imgui.Vec2{X: w, Y: h}, 0) {
		return
	}
	imgui.TableSetupScrollFreeze(0, 1)
	// As Eagle's: sorted by name at first; a click on a heading sorts by
	// that column, a second click the other way.
	imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthStretch|imgui.TableColumnFlagsDefaultSort, 1.1, 0)
	imgui.TableSetupColumnV("Managed Folder", imgui.TableColumnFlagsWidthStretch, 0.55, 1)
	imgui.TableSetupColumnV("Description", imgui.TableColumnFlagsWidthStretch, 1.6, 2)
	imgui.TableSetupColumnV("Popularity", imgui.TableColumnFlagsWidthStretch|imgui.TableColumnFlagsPreferSortDescending, 0.45, 3)
	imgui.TableHeadersRow()
	sortCol, desc := 0, false
	if sp := imgui.TableGetSortSpecs(); sp != nil && sp.SpecsCount() > 0 {
		s := sp.Specs()
		sortCol, desc = int(s.ColumnIndex()), s.SortDirection() == imgui.SortDirectionDescending
	}
	files, libs = sortLibraries(files, libs, sortCol, desc)
	ad.firstLib, ad.firstDev, ad.firstPkg, ad.firstSym = nil, nil, nil, nil
	symbols := ad.importExt == ".sym"
	words := editor.SearchWords(ad.search)
	attrs := editor.SearchWords(ad.attrs)
	filtering := len(words) > 0 || len(attrs) > 0 || !ad.pads || !ad.smds
	// A search opens the libraries with matches; the Pads and Smds filters
	// only hide what doesn't pass.
	searching := len(words) > 0 || len(attrs) > 0
	contacts := func(pads, smds bool) bool {
		// A device without pads or smds (a supply symbol) always shows.
		return (!pads && !smds) || (pads && ad.pads) || (smds && ad.smds)
	}
	startDone := false
	for i, p := range files {
		li := libs[i]
		if li != nil && li.Err != nil {
			continue
		}
		folder := ""
		if isManagedDir(filepath.Dir(filepath.Dir(p))) {
			folder = managedAuthors(p)
			if folder == "" {
				folder = "managed"
			}
		}
		// The rows under the library that pass the filters.
		var devs []*editor.DeviceInfo
		var pkgs []*editor.PackageInfo
		var syms []*editor.SymbolInfo
		if li != nil {
			if symbols {
				for j := range li.Symbols {
					sy := &li.Symbols[j]
					if editor.MatchWords(words, sy.Name, sy.Description, ad.useDesc) {
						syms = append(syms, sy)
					}
				}
			} else if board {
				for j := range li.Packages {
					pk := &li.Packages[j]
					if contacts(pk.Pads, pk.Smds) && editor.MatchWords(words, pk.Name, pk.Description, ad.useDesc) && len(attrs) == 0 {
						pkgs = append(pkgs, pk)
					}
				}
			} else {
				for j := range li.Devices {
					dv := &li.Devices[j]
					// Hide Unpopular Parts: those under User interface >
					// Parts Popularity Threshold (8); parts without a
					// popularity stay.
					if ad.hideUnpopular && dv.Popularity >= 0 && dv.Popularity < popularityThreshold() {
						continue
					}
					if contacts(dv.Pads, dv.Smds) && editor.MatchWords(words, dv.Name, dv.Description, ad.useDesc) &&
						editor.MatchAttributes(attrs, dv.Attributes) {
						devs = append(devs, dv)
					}
				}
				devs = sortDevices(devs, deviceCounts(li), sortCol, desc)
			}
			if filtering && len(devs) == 0 && len(pkgs) == 0 && len(syms) == 0 {
				continue
			}
		} else if filtering {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		desc := ""
		if li != nil {
			name, desc = li.Name, textLine(stripTags(li.Description))
		}
		imgui.TableNextRow()
		imgui.TableNextColumn()
		nf := imgui.TreeNodeFlagsSpanAllColumns
		if li != nil && ad.lib == li && ad.dev == nil && ad.pkg == nil && ad.sym == nil {
			nf |= imgui.TreeNodeFlagsSelected
		}
		if searching {
			imgui.SetNextItemOpenV(true, imgui.CondAlways)
		}
		open := treeNodeEx(name+"##"+p, nf)
		space := imgui.IsItemFocused() && imgui.IsKeyPressedBool(imgui.KeySpace)
		if space && imgui.IsItemToggledOpen() {
			// Space selects, as Eagle's: imgui's toggle is undone (Right
			// and Left open and close).
			imgui.InternalTreeNodeSetOpen(imgui.ItemID(), !open)
			if open {
				imgui.TreePop()
			}
			open = false
		}
		// A click, Space or the keyboard coming onto it selects the library
		// (the keyboard starts on the first).
		if (listKeyboard(!startDone) || imgui.IsItemClicked() || space) && li != nil {
			ad.lib, ad.dev, ad.pkg, ad.sym = li, nil, nil, nil
		}
		startDone = true
		imgui.TableNextColumn()
		imgui.TextDisabled(folder)
		imgui.TableNextColumn()
		imgui.TextUnformatted(desc)
		imgui.TableNextColumn()
		if li != nil {
			popularity(libPopularity(li))
		}
		if !open {
			continue
		}
		if li == nil {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			imgui.TextDisabled("reading...")
			imgui.TreePop()
			continue
		}
		row := func(label, desc string, pop int, selected bool, pick func()) {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			imgui.Indent()
			if selectableV(label, selected, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
				pick()
				if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
					ad.ok(d)
				}
			}
			if listKeyboard(false) {
				pick()
			}
			imgui.Unindent()
			imgui.TableNextColumn()
			imgui.TableNextColumn()
			imgui.TextUnformatted(textLine(stripTags(desc)))
			imgui.TableNextColumn()
			popularity(pop)
		}
		if ad.firstLib == nil && (len(pkgs) > 0 || len(devs) > 0 || len(syms) > 0) {
			ad.firstLib = li
			switch {
			case len(syms) > 0:
				ad.firstSym = syms[0]
			case len(pkgs) > 0:
				ad.firstPkg = pkgs[0]
			default:
				ad.firstDev = devs[0]
			}
		}
		for _, sy := range syms {
			sy := sy
			row(sy.Name+"##"+p, sy.Description, -1, ad.sym == sy, func() { ad.lib, ad.sym, ad.pkg, ad.dev = li, sy, nil, nil })
		}
		for _, pk := range pkgs {
			pk := pk
			row(pk.Name+"##"+p, pk.Description, -1, ad.pkg == pk, func() { ad.lib, ad.pkg, ad.dev, ad.sym = li, pk, nil, nil })
		}
		// Devices grouped under their deviceset; a deviceset of one device
		// is that device's row, named in full (Eagle's "7401N" beside
		// "74*00").
		counts := deviceCounts(li)
		for j := 0; j < len(devs); {
			ds := devs[j].Deviceset
			k := j
			for k < len(devs) && devs[k].Deviceset == ds {
				k++
			}
			if counts[ds] == 1 {
				dv := devs[j]
				label := dv.Name
				if dv.Package != "" {
					label += "   (" + dv.Package + ")"
				}
				imgui.Unindent()
				row(label+"##"+p, dv.Description, dv.Popularity, ad.dev == dv, func() { ad.lib, ad.dev, ad.pkg, ad.sym = li, dv, nil, nil })
				imgui.Indent()
				j = k
				continue
			}
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if searching {
				imgui.SetNextItemOpenV(true, imgui.CondAlways)
			}
			// The deviceset's name as Eagle shows it, '*' and all ("74*00").
			dsOpen := treeNodeEx(ds+"##"+p, imgui.TreeNodeFlagsSpanAllColumns)
			imgui.TableNextColumn()
			imgui.TableNextColumn()
			imgui.TextUnformatted(textLine(stripTags(devs[j].Description)))
			imgui.TableNextColumn()
			pop := -1
			for _, dv := range devs[j:k] {
				pop = max(pop, dv.Popularity)
			}
			popularity(pop)
			if dsOpen {
				for _, dv := range devs[j:k] {
					dv := dv
					label := dv.Name
					if dv.Package != "" {
						label += "   (" + dv.Package + ")"
					}
					row(label+"##"+p, "", dv.Popularity, ad.dev == dv, func() { ad.lib, ad.dev, ad.pkg, ad.sym = li, dv, nil, nil })
				}
				imgui.TreePop()
			}
			j = k
		}
		imgui.TreePop()
	}
	imgui.EndTable()
}

// details shows the previews of the selection (symbol and footprint side
// by side), its description and its attributes.
func (ad *addDialog) details(d *drawingTab, w, h float32, board bool) {
	spacing := imgui.CurrentStyle().ItemSpacing()
	// Eagle's panes: in a board the previews 331 of 654 pixels high and
	// the description under them; in a schematic the previews 356 of
	// 991, the description 314, the attributes the rest.
	ph, dh := h*331/654, h-h*331/654-spacing.Y
	if !board {
		ph, dh = h*356/991, h*314/991-spacing.Y
	}
	pw := (w - spacing.X) / 2
	var lib *eagle.Library
	if ad.lib != nil && (ad.dev != nil || ad.pkg != nil || ad.sym != nil) {
		lib, _ = editor.LoadLibrary(ad.lib.Path)
	}
	var symScene, pkgScene func() *scene.Scene
	symKey, pkgKey := "", ""
	if lib != nil && ad.preview {
		pkgName := ""
		switch {
		case ad.sym != nil:
			// Eagle's symbol browser shows the symbol in the left pane.
			if sy := findSymbol(lib, ad.sym.Name); sy != nil {
				symKey = ad.lib.Path + "|sym|" + sy.Name
				symScene = func() *scene.Scene { return scene.Symbol(sy) }
			}
		case ad.pkg != nil:
			pkgName = ad.pkg.Name
		case ad.dev != nil:
			pkgName = ad.dev.Package
			if ds := findDeviceset(lib, ad.dev.Deviceset); ds != nil {
				symKey = ad.lib.Path + "|" + ds.Name
				symScene = func() *scene.Scene { return scene.Deviceset(lib, ds) }
			}
		}
		if p := findPackage(lib, pkgName); p != nil {
			pkgKey = ad.lib.Path + "|" + p.Name
			pkgScene = func() *scene.Scene { return scene.Package(p, nil) }
		}
	}
	ad.symView.draw("sym", symKey, symScene, false, imgui.Vec2{X: pw, Y: ph})
	imgui.SameLine()
	ad.pkgView.draw("pkg", pkgKey, pkgScene, true, imgui.Vec2{X: pw, Y: ph})

	// Description of the selection (or how to search).
	imgui.BeginChildStrV("description", imgui.Vec2{X: w, Y: dh}, imgui.ChildFlagsBorders, 0)
	switch {
	case ad.sym != nil:
		// Eagle's heading: "2PWR1GND (Version 1)".
		head := ad.sym.Name
		if ad.sym.Version > 0 {
			head += fmt.Sprintf(" (Version %d)", ad.sym.Version)
		}
		boldText(head)
		imgui.Separator()
		imgui.TextWrapped(stripTags(ad.sym.Description))
	case ad.dev != nil:
		imgui.TextUnformatted(ad.dev.Name + "@" + ad.lib.Name)
		imgui.Separator()
		imgui.TextWrapped(stripTags(ad.dev.Description))
	case ad.pkg != nil:
		imgui.TextUnformatted(ad.pkg.Name + "@" + ad.lib.Name)
		imgui.Separator()
		imgui.TextWrapped(stripTags(ad.pkg.Description))
	case ad.lib != nil:
		imgui.TextUnformatted(ad.lib.Name)
		imgui.Separator()
		imgui.TextWrapped(stripTags(ad.lib.Description))
	default:
		imgui.TextWrapped("Type words to search for: every word must appear in a device's name or, with " +
			"Description checked, in its description; case does not matter. In a word, * stands for any " +
			"characters and ? for one. Pads and Smds include devices with that kind of contact. " +
			"Attributes takes name=value patterns, which the device's attributes must also match.")
	}
	imgui.EndChild()
	if board {
		return
	}
	// Attributes of the selected device.
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsBordersV | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY
	if imgui.BeginTableV("attributes", 2, flags, imgui.Vec2{X: w, Y: h - ph - dh - 2*spacing.Y}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumn("Attribute")
		imgui.TableSetupColumn("Value")
		imgui.TableHeadersRow()
		if ad.dev != nil {
			for _, a := range ad.dev.Attributes {
				imgui.TableNextRow()
				imgui.TableNextColumn()
				imgui.TextUnformatted(a[0])
				imgui.TableNextColumn()
				imgui.TextUnformatted(a[1])
			}
		}
		imgui.EndTable()
	}
}

// draw shows a scene in a framed preview, uploading it when it changed.
func (pv *preview) draw(id, key string, build func() *scene.Scene, board bool, size imgui.Vec2) {
	imgui.BeginChildStrV("preview"+id, size, imgui.ChildFlagsBorders, imgui.WindowFlagsNoScrollbar)
	defer imgui.EndChild()
	if build == nil {
		pv.key = ""
		return
	}
	if pv.canvas == nil {
		c, err := render.New()
		if err != nil {
			imgui.Text(err.Error())
			return
		}
		pv.canvas = c
	}
	c := pv.canvas
	avail := imgui.ContentRegionAvail()
	w, h := int(avail.X), int(avail.Y)
	if w < 20 || h < 20 {
		return
	}
	if key != pv.key {
		pv.key = key
		sc := build()
		if board {
			bg := "black"
			if pv.light {
				bg = "white"
			}
			c.Palette, c.DrawOrder, c.Alpha = layers.ScreenPalette(bg), layers.BoardDrawOrder, 1
		} else {
			c.Palette, c.DrawOrder, c.Alpha = layers.ScreenPalette("white"), layers.SchematicDrawOrder, 1
		}
		c.Upload(sc)
		c.Visible = map[int]bool{}
		for _, l := range layers.Standard() {
			c.Layers[l.Number] = l
			c.Visible[l.Number] = l.Number != scene.LayerPins
		}
		for _, it := range sc.Items {
			if _, ok := c.Layers[it.Layer]; !ok {
				c.Visible[it.Layer] = true
			}
		}
		c.Fit(sc.Bounds, w, h)
	}
	c.Draw(w, h)
	tex := imgui.NewTextureRefTextureID(imgui.TextureID(c.Texture()))
	imgui.ImageV(*tex, imgui.Vec2{X: float32(w), Y: float32(h)}, imgui.Vec2{X: 0, Y: 1}, imgui.Vec2{X: 1, Y: 0})
}

func findDeviceset(lib *eagle.Library, name string) *eagle.Deviceset {
	if lib.Devicesets == nil {
		return nil
	}
	for _, ds := range lib.Devicesets.Devicesets {
		if ds.Name == name {
			return ds
		}
	}
	return nil
}

func findSymbol(lib *eagle.Library, name string) *eagle.Symbol {
	if lib.Symbols == nil {
		return nil
	}
	for _, sy := range lib.Symbols.Symbols {
		if sy.Name == name {
			return sy
		}
	}
	return nil
}

func findPackage(lib *eagle.Library, name string) *eagle.Package {
	if lib.Packages == nil || name == "" {
		return nil
	}
	for _, p := range lib.Packages.Packages {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// textLine is the first line of a text, for the table.
func textLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return s
}

// ok starts ADD with the chosen device; clicks then place it.
func (ad *addDialog) ok(d *drawingTab) {
	if ad.lib == nil {
		return
	}
	if ad.importExt != "" {
		name := ""
		switch {
		case ad.pkg != nil && ad.importExt == ".pac":
			name = ad.pkg.Name
		case ad.dev != nil && ad.importExt == ".dev":
			name = ad.dev.Deviceset
		case ad.sym != nil && ad.importExt == ".sym":
			name = ad.sym.Name
		default:
			return
		}
		d.exec("COPY '" + strings.ReplaceAll(name+ad.importExt+"@"+ad.lib.Path, "'", "''") + "';")
		d.addDlg = nil
		if ad.imported != nil {
			ad.imported(name)
		}
		return
	}
	cmd := "ADD"
	if ad.replace {
		cmd = "REPLACE"
	}
	switch {
	case ad.pkg != nil:
		d.startCommand(fmt.Sprintf("%s '%s@%s'", cmd, ad.pkg.Name, libFileName(ad.lib)))
	case ad.dev != nil:
		d.startCommand(fmt.Sprintf("%s '%s@%s'", cmd, ad.dev.Name, libFileName(ad.lib)))
	default:
		ad.err = "No valid assets have been selected. Footprints required."
		return
	}
	d.addDlg = nil
}

// ChooseDeviceMatching opens the browser for "ADD pattern" with wildcards,
// searching for the pattern.
func (d *drawingTab) ChooseDeviceMatching(e *editor.Editor, pattern string) {
	name := pattern
	if i := strings.LastIndex(pattern, "@"); i >= 0 {
		name = pattern[:i]
	}
	d.ChooseDevice(e)
	d.addDlg.search = name
}

// libFileName names a library in "ADD x@lib" by its file, so that only
// that file is read.
func libFileName(li *editor.LibInfo) string {
	return strings.TrimSuffix(filepath.Base(li.Path), filepath.Ext(li.Path))
}

// openAddBrowser opens the library browser when ADD or REPLACE was
// started without a device, as Eagle does (REPLACE's is titled
// "REPLACE").
func (d *drawingTab) openAddBrowser(text string) {
	t := lastStatement(text)
	if (t == "ADD" || t == "A") && d.ed.Active() == "ADD" {
		if d.ed.Deviceset() != nil {
			d.symbolChooser = true // the device editor's "Add": a symbol
		} else {
			d.ChooseDevice(d.ed)
		}
	}
	if t == "REPLACE" && d.ed.Kind != editor.Library {
		d.ChooseDevice(d.ed)
		d.addDlg.replace = true
	}
}

// popularity shows a popularity number (nothing for -1: unknown).
func popularity(n int) {
	if n >= 0 {
		imgui.TextUnformatted(strconv.Itoa(n))
	}
}

// libPopularity is a library's popularity: the sum over its devices.
func libPopularity(li *editor.LibInfo) int {
	n := -1
	for _, d := range li.Devices {
		if d.Popularity >= 0 {
			n = max(n, 0) + d.Popularity
		}
	}
	return n
}

// sortLibraries orders the libraries by a column of the table (0 name,
// 1 folder, 2 description, 3 popularity); libraries not read yet sort by
// file name.
func sortLibraries(files []string, libs []*editor.LibInfo, col int, desc bool) ([]string, []*editor.LibInfo) {
	idx := make([]int, len(files))
	for i := range idx {
		idx[i] = i
	}
	name := func(i int) string {
		if libs[i] != nil {
			return strings.ToLower(libs[i].Name)
		}
		return strings.ToLower(strings.TrimSuffix(filepath.Base(files[i]), filepath.Ext(files[i])))
	}
	less := func(a, b int) bool {
		switch col {
		case 1:
			fa, fb := isManagedDir(filepath.Dir(filepath.Dir(files[a]))), isManagedDir(filepath.Dir(filepath.Dir(files[b])))
			if fa != fb {
				return !fa
			}
		case 2:
			if libs[a] != nil && libs[b] != nil {
				da, db := strings.ToLower(libs[a].Description), strings.ToLower(libs[b].Description)
				if da != db {
					return da < db
				}
			}
		case 3:
			if libs[a] != nil && libs[b] != nil {
				pa, pb := libPopularity(libs[a]), libPopularity(libs[b])
				if pa != pb {
					return pa < pb
				}
			}
		}
		return name(a) < name(b)
	}
	sort.SliceStable(idx, func(i, j int) bool {
		if desc {
			return less(idx[j], idx[i])
		}
		return less(idx[i], idx[j])
	})
	f2 := make([]string, len(files))
	l2 := make([]*editor.LibInfo, len(files))
	for i, k := range idx {
		f2[i], l2[i] = files[k], libs[k]
	}
	return f2, l2
}

// sortDevices orders a library's devices by device set (name, description
// or popularity), keeping each set's devices together in library order.
func sortDevices(devs []*editor.DeviceInfo, counts map[string]int, col int, desc bool) []*editor.DeviceInfo {
	type group struct {
		name, desc string
		pop        int
		devs       []*editor.DeviceInfo
	}
	var groups []*group
	byName := map[string]*group{}
	for _, d := range devs {
		g := byName[d.Deviceset]
		if g == nil {
			// The name the row shows: a deviceset of one device is that
			// device, in full.
			shown := d.Deviceset
			if counts[d.Deviceset] == 1 {
				shown = d.Name
			}
			g = &group{name: shown, desc: strings.ToLower(d.Description), pop: -1}
			byName[d.Deviceset] = g
			groups = append(groups, g)
		}
		g.devs = append(g.devs, d)
		g.pop = max(g.pop, d.Popularity)
	}
	less := func(a, b *group) bool {
		switch col {
		case 2:
			if a.desc != b.desc {
				return a.desc < b.desc
			}
		case 3:
			if a.pop != b.pop {
				return a.pop < b.pop
			}
		}
		// Eagle's order: numbers in names as numbers (7401N, 7410N,
		// 74132N).
		return editor.NaturalLess(strings.ToLower(a.name), strings.ToLower(b.name))
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if desc {
			return less(groups[j], groups[i])
		}
		return less(groups[i], groups[j])
	})
	out := devs[:0:0]
	for _, g := range groups {
		out = append(out, g.devs...)
	}
	return out
}

// popularityThreshold is User interface > Parts Popularity Threshold.
func popularityThreshold() int {
	return editor.SharedSettings.PrefInt("Interface.PartsPopularityThreshold", 8)
}

// deviceCounts is how many devices (with their technologies) each of a
// library's devicesets holds.
func deviceCounts(li *editor.LibInfo) map[string]int {
	out := map[string]int{}
	for _, d := range li.Devices {
		out[d.Deviceset]++
	}
	return out
}
