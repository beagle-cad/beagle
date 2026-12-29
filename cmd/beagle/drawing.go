package main

import (
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/geom"
	"beagle/internal/layers"
	"beagle/internal/pour"
	"beagle/internal/project"
	"beagle/internal/render"
	"beagle/internal/scene"
)

// view is a saved view for WINDOW LAST.
type view struct {
	center geom.Pt
	scale  float64
}

// drawingTab is an editor window for a schematic, board or library.
type drawingTab struct {
	// popupOpen, popupBefore: a dialog, menu or dropdown is open as this
	// frame begins, and was as the last one began. imgui closes one on Esc
	// as a frame begins, before it is drawn; that Esc is not the drawing's
	// (keyboard).
	popupOpen, popupBefore bool
	a                      *app
	// miterRound is the Round miter wire choice while the miter radius
	// is 0 (a radius's sign holds it otherwise).
	miterRound bool
	// aliasLast: the toolbar lists' Last is on for a command (WINDOW,
	// DISPLAY, GRID) once one of its aliases was picked there.
	aliasLast map[string]bool
	aliasSeen map[string]string // the grid and visible layers seen last
	genCam    *genCamDialog     // File > Generate CAM data
	ed        *editor.Editor
	canvas    *render.Canvas
	sc        *scene.Scene
	index     map[any][]int   // scene items by source object and owner
	view      *project.Window // a view to restore once the canvas has its size

	key     string // scene identity: revision, sheet, library object
	fit     bool
	views   []view
	canvasW int
	canvasH int
	origin  imgui.Vec2

	cursor geom.Pt // snapped cursor position in world mm
	// rawCursor is the cursor's position not snapped.
	rawCursor geom.Pt
	hovered   bool
	cmdline   string
	history   []string
	histPos   int
	focusCmd  bool
	status    string
	errMsg    string
	info      string

	padNames bool
	layerDlg *layerDialog
	// layerPick is the center button's Layer dialog.
	layerPick *layerPick
	gridDlg   *gridDialog
	libPanel  string // library table of contents filter
	focused   bool

	midDown      imgui.Vec2
	context      *editor.Hit
	contextAt    geom.Pt
	contextRaw   geom.Pt // where the context menu was opened (for "apply to group")
	contextGroup bool    // the menu offers the active command for the group
	// The objects within reach of the right click (Eagle's menu then
	// starts with Next, which offers the next one's menu).
	contextCands  []editor.Hit
	contextIdx    int
	contextReopen bool
	press         *mousePress       // a left or right button held down on the canvas
	pendingArea   *geom.Rect        // a WINDOW area given before the canvas was laid out
	paletteChoice map[string]string // the command shown on a palette button with a menu
	lastInput     func() error
	asked         *question
	answer        int
	addDlg        *addDialog
	promptDlg     *promptDialog
	// NETBREAKOUT's Breakout Pins and BREAKOUTSEL's Breakout Bus dialogs.
	netBreakoutDlg *netBreakoutDialog
	busMembersDlg  *busMembersDialog
	padMapDlg      *padMapDialog // Copy Footprint to Library's Map Pads of Footprint
	// heldPrompt is the status prompt while a dialog a click opened is
	// open (heldFor): Eagle's status line is not updated meanwhile, and
	// INFO empties it before its Properties.
	heldPrompt string
	heldFor    any
	// contextShown: the context menu is open (this frame or the last).
	contextShown  bool
	descDlg       *descDialog
	undoDlg       *undoDialog
	updateDlg     *updateDialog
	scriptDlg     *scriptDialog
	libEditDlg    *libEditDialog
	fieldDlg      *fieldDialog
	libMgr        *libManager
	globalAttrDlg *globalAttrDialog
	moduleDlg     *moduleSelect
	valuePopup    bool
	variantDlg    *variantDialog
	libDlg        libDialogs
	chgPkg        *chgPkgDialog // "Change package of <part>" (CHANGE PACKAGE)
	bga           *bgaDialog    // "BGA Settings" (FANOUT's BGA Autorouter)
	invokeDlg     *invokeDialog
	autoJob       *variantsDialog // a running autorouter job
	changeMenu    bool            // open the CHANGE menu
	errWin        *errorWindow
	arrayDlg      *arrayDialog      // PADARRAY, SMDARRAY, PINARRAY's dialog
	genBlock      *genBlockDialog   // WRITE DBL's "Generate Design Block"
	ulp           *ulpRun           // the User Language Program running here
	typedSemi     bool              // the statement being run was typed with its semicolon
	lastTyped     bool              // the statement being run was typed in the command line
	dblSel        *dblSelection     // Save Selection as Design Block in progress
	pasteBlock    *pasteBlockDialog // PASTE DBL's "Paste Design Block"
	// Live DRC: the edit count last checked, when, and whether its
	// errors are shown; a check runs in the background (liveBusy) and
	// sends its errors to liveDone, unless liveGen moved on meanwhile.
	liveRev   int
	liveAt    time.Time
	liveMarks bool
	liveBusy  bool
	liveGen   int
	liveDone  chan liveResult
	// lockKey is the file and locking state syncLock saw last; lockPath
	// the file it locked.
	lockKey, lockPath string
	classDlg          *classDialog
	drcDlg            *drcDialog
	autoDlg           *autoDialog
	connDlg           *connectDialog
	symbolChooser     bool // ADD in the device editor: pick a symbol
	symChooser        symbolChooserState
	pourKey           string        // when the pour was computed
	pourRes           []pour.Result // cached pour (recomputed by RATSNEST)
	sheetThumbs       []*sheetThumb // the Sheets panel's pictures
	dockFloat         bool          // the dock of panels floats (a window of its own; dock.go)
	dockTab           string        // the dock's panel shown
	sf                sfState       // the Selection Filter panel's own state
	insp              inspState     // the Inspector's own state
	dm                dmState       // the Design Manager's own state
	sheetMenuFor      int           // the sheet its menu is for (-1: none)
}

func newDrawingTab(a *app, e *editor.Editor) *drawingTab {
	d := &drawingTab{a: a, ed: e, fit: true, histPos: -1, paletteChoice: map[string]string{}}
	e.UI = d
	if c, err := render.New(); err == nil {
		d.canvas = c
	} else {
		a.status = err.Error()
	}
	// Beagle's startup script (beagle.scr) runs in every new editor.
	e.StartupScript = editor.LoadStartupScript()
	if err := e.RunStartup(); err != nil {
		d.errMsg = "beagle.scr: " + err.Error()
	}
	return d
}

func (d *drawingTab) title() string {
	if d.ed.Path == "" {
		return "untitled." + map[editor.DrawingKind]string{editor.Schematic: "sch", editor.Board: "brd", editor.Library: "lbr"}[d.ed.Kind]
	}
	return filepath.Base(d.ed.Path)
}
func (d *drawingTab) dirty() bool  { return d.ed.Dirty() }
func (d *drawingTab) path() string { return d.ed.Path }
func (d *drawingTab) release()     {}

func (d *drawingTab) Message(msg string) { d.status = msg }
func (d *drawingTab) Info(text string)   { d.info = text }

// ShowHelp opens the help window at a command's page, or at the overview
// (editor.HelpShower: HELP).
func (d *drawingTab) ShowHelp(command string) {
	if command == "" {
		command = "Overview"
	}
	d.a.showHelp(command)
}

// Window carries out the WINDOW command: fit, last, zoom factor, center
// point or area.
func (d *drawingTab) Window(cmd string, args []float64) {
	c := d.canvas
	if c == nil {
		return
	}
	push := func() { d.views = append(d.views, view{c.Center, c.Scale}) }
	switch {
	case cmd == "FIT":
		push()
		if d.canvasW == 0 || d.sc == nil {
			d.fit = true // on the first frame, once laid out
			return
		}
		// At once, so that a zoom given after it in the same text applies
		// to the fitted view ("WINDOW FIT; WINDOW 8;").
		r := d.sc.Bounds
		if r.Empty() {
			r = geom.Rect{Min: geom.Pt{X: -25, Y: -25}, Max: geom.Pt{X: 25, Y: 25}}
		}
		c.Fit(r, d.canvasW, d.canvasH)
	case cmd == "FLIP":
		// View > Flip Board: mirrored about the view's center.
		c.Flip = !c.Flip
	case cmd == "LAST":
		if n := len(d.views); n > 0 {
			v := d.views[n-1]
			d.views = d.views[:n-1]
			c.Center, c.Scale = v.center, v.scale
		}
	case len(args) == 1 && args[0] > 0:
		push()
		c.Scale = math.Min(c.Scale*args[0], d.maxScale())
	case len(args) == 2:
		push()
		c.Center = geom.Pt{X: args[0], Y: args[1]}
	case len(args) >= 4:
		push()
		r := geom.Rect{Min: geom.Pt{X: math.Min(args[0], args[2]), Y: math.Min(args[1], args[3])},
			Max: geom.Pt{X: math.Max(args[0], args[2]), Y: math.Max(args[1], args[3])}}
		if d.canvasW == 0 {
			// Not laid out yet (a startup command): zoom on the first frame
			// instead of fitting the drawing.
			d.fit, d.pendingArea = false, &r
			return
		}
		fitArea(c, r, d.canvasW, d.canvasH)
		c.Scale = math.Min(c.Scale, d.maxScale())
	}
}

// fitArea is WINDOW's view of an area (two corners): Eagle fits it to
// the canvas exactly (40 mm across a 1000 pixel canvas is 25 pixels
// per mm), where WINDOW FIT leaves a
// margin (render.Canvas.Fit).
func fitArea(c *render.Canvas, r geom.Rect, w, h int) {
	c.Fit(r, w, h)
	if r.W() > 0 && r.H() > 0 {
		c.Scale = math.Min(float64(w)/r.W(), float64(h)/r.H())
	} else if r.W() > 0 {
		c.Scale = float64(w) / r.W()
	} else if r.H() > 0 {
		c.Scale = float64(h) / r.H()
	}
}

func (d *drawingTab) OpenDrawing(path string) error       { return d.a.OpenDrawing(path) }
func (d *drawingTab) Quit()                               { d.a.quit() }
func (d *drawingTab) CloseDrawing(e *editor.Editor) error { return d.a.CloseDrawing(e) }

// exec runs command text; errors go to a message box, as in Eagle.
func (d *drawingTab) exec(text string) {
	d.input(func() error { return d.ed.Exec(text) })
}

// startCommand selects a command from a toolbar or menu, ending any
// partial operation of the active one first.
func (d *drawingTab) startCommand(text string) {
	d.ed.Cancel()
	d.exec(";" + text)
	d.openCommandDialogs(text)
}

// openCommandDialogs opens the dialog a command just given opens in Eagle
// (ADD's browser, NAME's prompt, CHANGE's menu, AUTO's setup, SET's and
// ASSIGN's dialogs).
func (d *drawingTab) openCommandDialogs(text string) {
	d.openAddBrowser(text)
	d.openTextPrompt(text)
	if lastStatement(text) == "VALUE" && d.ed.Deviceset() != nil {
		// The device editor's VALUE: Eagle's "off" / "on" menu at once.
		d.ed.Stop()
		d.valuePopup = true
	}
	d.openChangeMenu(text)
	d.openAutorouter(text)
	d.openDescription(text)
	if !strings.HasSuffix(strings.TrimSpace(text), ";") {
		return
	}
	if lastStatement(text) == "PASTE DBL" {
		// Typed without a name (and so without a semicolon): the chooser.
		d.ChooseDesignBlock(d.ed)
	}
	switch lastStatement(text) {
	case "SET":
		d.info = "" // the dialog, not the list
		d.a.setDlg = newSetDialog(d)
	case "ASSIGN":
		d.info = "" // the dialog, not the list
		d.a.assignDlg = newAssignDialog()
	case "PREFIX":
		d.openPrefix()
	case "MODULE":
		d.openModuleSelect()
	case "EDIT":
		// EDIT with no name in a library: Eagle's Edit dialog.
		if d.ed.Kind == editor.Library {
			kind := d.ed.LibKind
			if kind == "" {
				kind = "deviceset"
			}
			d.openLibEdit(kind)
		}
	}
}

func (d *drawingTab) save(path string) error {
	if path == "" && d.ed.Path == "" {
		return fmt.Errorf("the drawing has no file name yet: use WRITE name")
	}
	if err := d.ed.Save(path); err != nil {
		return err
	}
	d.status = "Saved " + d.ed.Path
	return nil
}

// applyOptions applies the command line view options to the first drawing.
func (d *drawingTab) applyOptions(o options) {
	defer d.openCommandDialogs(o.script)
	if o.sheet > 1 {
		d.exec(fmt.Sprintf("EDIT .s%d;", o.sheet))
	}
	if o.layers != "" {
		d.exec("DISPLAY NONE " + strings.ReplaceAll(o.layers, ",", " ") + ";")
	}
	if o.pour {
		d.ed.SetPoured(true)
	}
	d.padNames = o.padNames
	if o.script != "" {
		d.exec(o.script)
	}
	d.key = ""
}

// sync rebuilds the scene when the drawing or the edited context changed.
func (d *drawingTab) sync() {
	e := d.ed
	ui := editor.SharedSettings.UI
	d.canvas.MinText = minTextSize()
	d.canvas.DimLayer = 0
	if editor.SharedSettings.SingleLayerMode() && (e.Kind == editor.Board || e.Kind == editor.Library && e.LibKind == "package") {
		bg := editor.SharedSettings.UI.BoardBackground
		d.canvas.DimLayer, d.canvas.DimColor = e.Layer, paletteColor(screenPalette(bg), bg, 3)
	}
	labels := boardLabels(d.padNames)
	hl := e.Highlight
	var edge *eagle.Wire
	if pd := d.a.propDlg; pd != nil && pd.d == d && pd.ref.Obj != nil {
		// Eagle highlights the object while its Properties is open; of a
		// polygon only the edge shown.
		o := pd.ref.Obj
		if pg, ok := o.(*eagle.Polygon); ok && pd.ref.Owner == nil {
			if i, ok := e.PropertiesEdge(pg); ok {
				v, w := pg.Vertexes[i], pg.Vertexes[(i+1)%len(pg.Vertexes)]
				edge = &eagle.Wire{X1: v.X, Y1: v.Y, X2: w.X, Y2: w.Y, Width: pg.Width, Layer: pg.Layer, Curve: v.Curve}
				o = edge
			}
		}
		hl.Objs = append(append([]any{}, hl.Objs...), o)
	}
	key := fmt.Sprintf("%d/%d/%s/%s/%v/%v/%s/%s/%d", e.Rev(), e.Sheet, e.LibKind, e.LibObject, labels, highlightStyle(), ui.BoardBackground, ui.SchematicBackground, len(hl.Objs)) + colorsKey()
	if key == d.key && d.sc != nil {
		d.syncLayers()
		return
	}
	d.key = key
	f := e.File.Eagle
	c := d.canvas
	switch e.Kind {
	case editor.Schematic:
		d.sc = scene.Schematic(f, e.Sheet)
		c.Palette = screenPalette(ui.SchematicBackground)
		c.DrawOrder = layers.SchematicDrawOrder
		c.Alpha = 1
	case editor.Board:
		d.sc = scene.Board(f, scene.BoardOptions{StoredAirwires: true})
		if e.AnyPoured() {
			var res []pour.Result
			if k := fmt.Sprintf("%d/%p", e.PourRev(), e.File); k != d.pourKey {
				d.pourKey, d.pourRes = k, pour.Board(e.File.Drawing.Board, d.sc, nil)
			}
			for _, r := range d.pourRes {
				if r.Signal == nil || e.Poured(r.Signal.Name) {
					res = append(res, r)
				}
			}
			pour.Apply(d.sc, e.File.Drawing.Board, res)
		}
		scene.AddBoardLabels(d.sc, e.File.Drawing.Board, labels)
		c.Palette = screenPalette(ui.BoardBackground)
		c.DrawOrder = layers.BoardDrawOrder
		c.Alpha = 1
		c.Surround = nil
		// Eagle shows the board shape (User interface > Detect Board
		// Shape): the board black, its surroundings gray; off, all black.
		if ui.BoardBackground == "black" && detectBoardShape() && scene.AddBoardArea(d.sc) {
			sur := paletteColor(c.Palette, ui.BoardBackground, 2)
			sur.A = 255
			c.Surround = &sur
		}
	case editor.Library:
		d.sc = d.libraryScene()
		if e.LibKind == "symbol" || e.LibKind == "deviceset" {
			c.Palette = screenPalette(ui.SchematicBackground)
			c.DrawOrder = layers.SchematicDrawOrder
			c.Alpha = 1
		} else {
			c.Palette = screenPalette(ui.BoardBackground)
			c.DrawOrder = layers.BoardDrawOrder
			c.Alpha = 1
		}
	}
	if d.sc == nil {
		d.sc = &scene.Scene{}
	}
	if edge != nil {
		d.sc.Items = append(d.sc.Items, scene.WireItem(edge))
	}
	c.Highlighted, c.Highlight = highlighted(hl), highlightStyle()
	c.Upload(d.sc)
	d.index = map[any][]int{}
	for i, it := range d.sc.Items {
		if it.Ref != nil {
			d.index[it.Ref] = append(d.index[it.Ref], i)
		}
		switch it.Owner.(type) {
		case *eagle.Instance, *eagle.Element:
			d.index[it.Owner] = append(d.index[it.Owner], i)
		}
	}
	d.syncLayers()
}

// syncLayers takes layer definitions and visibility from the drawing.
func (d *drawingTab) syncLayers() {
	c := d.canvas
	c.Visible = map[int]bool{}
	for _, l := range layers.FromDrawing(d.ed.File.Drawing) {
		c.Layers[l.Number] = l
		c.Visible[l.Number] = l.Visible
	}
	// While the autorouter runs, its tracks are drawn instead of airwires.
	if d.autoJob != nil {
		c.Visible[19] = false
	}
	// The board area is filled with the background color (index 0).
	c.Layers[scene.LayerBoardArea] = layers.Info{Number: scene.LayerBoardArea, Name: "board", Color: 0, Fill: 1}
	c.Visible[scene.LayerBoardArea] = true
}

func (d *drawingTab) libraryScene() *scene.Scene {
	e := d.ed
	lib := e.File.Drawing.Library
	if lib == nil || e.LibObject == "" {
		return nil
	}
	switch e.LibKind {
	case "package":
		if lib.Packages != nil {
			for _, p := range lib.Packages.Packages {
				if strings.EqualFold(p.Name, e.LibObject) {
					return scene.Package(p, nil)
				}
			}
		}
	case "symbol":
		if lib.Symbols != nil {
			for _, s := range lib.Symbols.Symbols {
				if strings.EqualFold(s.Name, e.LibObject) {
					return scene.Symbol(s)
				}
			}
		}
	case "deviceset":
		if lib.Devicesets != nil {
			for _, ds := range lib.Devicesets.Devicesets {
				if strings.EqualFold(ds.Name, e.LibObject) {
					return scene.Deviceset(lib, ds)
				}
			}
		}
	}
	return nil
}

func (d *drawingTab) draw(a *app) {
	if d.canvas == nil {
		imgui.Text("No OpenGL canvas.")
		return
	}
	d.popupBefore, d.popupOpen = d.popupOpen, imgui.IsPopupOpenStrV("", imgui.PopupFlagsAnyPopup)
	d.sync()
	d.noteAliasStates()
	d.liveDRC()
	d.syncLock()
	d.ed.AutoBackup(time.Now())
	d.focused = imgui.IsWindowFocusedV(imgui.FocusedFlagsRootAndChildWindows)
	ui := editor.SharedSettings.UI
	// The window's own toolbars, palette, canvas and status bar keep
	// their compact spacing; the dialogs drawn after them Qt's (qtStyle).
	imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, editorItemSpacing)
	// Eagle's rows (editorlayout.go): the menu bar, the toolbars, then the
	// palette down the left from the command line's row, the command line
	// right of it over the canvas, and the status bar.
	if ui.Menu {
		d.editorMenuBar(a)
	}
	if ui.ActionToolbar {
		toolbarRow(actionRow, d.actionToolbar)
	}
	if ui.ParamToolbar {
		toolbarRow(paramRow, d.paramToolbar)
	}
	top := imgui.CursorScreenPos()
	top.X = imgui.WindowPos().X
	h := max(imgui.WindowPos().Y+imgui.WindowHeight()-top.Y-px(statusBarH), 50)
	left := top.X
	if ui.CommandButtons {
		imgui.SetCursorScreenPos(top)
		d.palettePanel(h)
		left += px(paletteW)
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: left, Y: top.Y})
	d.commandLine()
	imgui.SetCursorScreenPos(imgui.Vec2{X: left, Y: top.Y + px(cmdRowH)})
	ch := max(h-px(cmdRowH), 50)
	if d.ed.Kind == editor.Library {
		imgui.BeginChildStrV("libtoc", imgui.Vec2{X: px(200), Y: ch}, imgui.ChildFlagsBorders|imgui.ChildFlagsResizeX, 0)
		d.libraryPanel()
		imgui.EndChild()
		imgui.SameLineV(0, 0)
	}
	if len(d.dockPanels()) > 0 && !d.dockFloat {
		imgui.BeginChildStrV("dock", imgui.Vec2{X: d.dockWidth(), Y: ch}, imgui.ChildFlagsNone, imgui.WindowFlagsNoScrollbar)
		d.dockDraw()
		imgui.EndChild()
		imgui.SameLineV(0, 0)
	}
	imgui.BeginChildStrV("canvas", imgui.Vec2{X: canvasWidth(d), Y: ch}, imgui.ChildFlagsNone, imgui.WindowFlagsNoScrollbar|imgui.WindowFlagsNoScrollWithMouse)
	if d.ed.Kind == editor.Library && d.ed.LibObject == "" {
		d.tableOfContents()
	} else {
		d.canvasView()
	}
	imgui.EndChild()
	if d.ed.Deviceset() != nil {
		imgui.SameLineV(0, 0)
		imgui.BeginChildStrV("device", imgui.Vec2{X: devicePanelWidth, Y: ch}, imgui.ChildFlagsBorders, 0)
		d.devicePanel()
		imgui.EndChild()
	}
	d.userMenu(ch)
	imgui.SetCursorScreenPos(imgui.Vec2{X: top.X, Y: top.Y + h})
	d.statusBar()
	imgui.PopStyleVar()
	d.dockFloating()
	d.keyboard()
	d.popups()
	if d.layerPick != nil {
		d.layerPick.draw(d)
	}
	if d.layerDlg != nil {
		d.layerDlg.draw(d)
	}
	if d.gridDlg != nil {
		d.gridDlg.draw(d)
	}
	if d.addDlg != nil && (d.addDlg.importExt == "" || d.libEditDlg == nil && d.libDlg.pkg == nil) {
		d.addDlg.draw(d) // an import browser is drawn over its dialog
	}
	if d.variantDlg != nil {
		d.variantDlg.draw(d)
	}
	if d.arrayDlg != nil {
		d.arrayDlg.draw(d)
	}
	if d.genBlock != nil {
		d.genBlock.draw(d)
	}
	if d.pasteBlock != nil {
		d.pasteBlock.draw(d)
	}
	if d.bga != nil {
		d.bga.draw(d)
	}
	if d.chgPkg != nil {
		d.chgPkg.draw(d)
	}
	if d.libDlg.tech != nil {
		d.libDlg.tech.draw(d)
	}
	if d.libDlg.pkg != nil {
		d.libDlg.pkg.draw(d)
	}
	if d.libDlg.attr != nil {
		d.libDlg.attr.draw(d)
	}
	if d.promptDlg != nil {
		d.promptDlg.draw(d)
	}
	if d.netBreakoutDlg != nil {
		d.netBreakoutDlg.draw(d)
	}
	if d.busMembersDlg != nil {
		d.busMembersDlg.draw(d)
	}
	if d.padMapDlg != nil {
		d.padMapDlg.draw(d)
	}
	d.drawDescription()
	d.drawUndoList()
	d.drawUpdate()
	d.drawScriptDialog()
	d.drawLibEdit()
	d.drawFieldDialog()
	d.drawGlobalAttributes()
	d.drawModuleSelect()
	d.drawValuePopup()
	if d.addDlg == nil {
		d.drawLibManager() // else drawn over ADD's dialog
	}
	if d.invokeDlg != nil {
		d.invokeDlg.draw(d)
	}
	if d.errWin != nil {
		d.errWin.draw(d)
	}
	if d.classDlg != nil && (d.a.propDlg == nil || !d.a.propDlg.classes) {
		d.classDlg.draw(d)
	}
	if d.drcDlg != nil {
		d.drcDlg.draw(d)
	}
	if d.autoDlg != nil {
		d.autoDlg.draw(d)
	}
	if d.autoJob != nil {
		d.autoJob.draw(d)
	}
	if d.connDlg != nil {
		d.connDlg.draw(d)
	}
	if d.genCam != nil {
		d.genCam.draw(d)
	}
	if d.symbolChooser {
		d.chooseSymbol()
	}
}

// canvasView draws the drawing, the overlay and handles the mouse.
func (d *drawingTab) canvasView() {
	avail := imgui.ContentRegionAvail()
	w, h := int(avail.X), int(avail.Y)
	// Room for the scroll bars at the right and the bottom.
	w, h = w-scrollbarSize(), h-scrollbarSize()
	if w < 10 || h < 10 {
		return
	}
	c := d.canvas
	d.canvasW, d.canvasH = w, h
	if d.fit {
		r := d.sc.Bounds
		if r.Empty() {
			r = geom.Rect{Min: geom.Pt{X: -25, Y: -25}, Max: geom.Pt{X: 25, Y: 25}}
		}
		c.Fit(r, w, h)
		d.fit = false
	}
	if r := d.pendingArea; r != nil {
		fitArea(c, *r, w, h)
		d.pendingArea = nil
	}
	if v := d.view; v != nil {
		// The view saved with the project.
		if v.Scale > 0 {
			c.Center, c.Scale = geom.Pt{X: v.X, Y: v.Y}, v.Scale
		}
		d.view = nil
	}
	if d.a.opts.bench > 0 {
		d.benchStep(w, h)
	}
	d.origin = imgui.CursorScreenPos()
	c.Draw(w, h)
	tex := imgui.NewTextureRefTextureID(imgui.TextureID(c.Texture()))
	imgui.ImageV(*tex, imgui.Vec2{X: float32(w), Y: float32(h)}, imgui.Vec2{X: 0, Y: 1}, imgui.Vec2{X: 1, Y: 0})
	d.hovered = imgui.IsItemHovered()
	io := imgui.CurrentIO()
	m := imgui.MousePos()
	mx, my := float64(m.X-d.origin.X), float64(m.Y-d.origin.Y)
	raw := c.ScreenToWorld(mx, my)
	// Eagle's select radius: Select factor (2%) of the canvas's shorter
	// side, halved, round an object's grab point (10 pixels in a 1600 x
	// 1000 canvas).
	d.ed.PickTol = selectFactor() * float64(min(w, h)) / 2 / c.Scale
	if d.hovered {
		d.cursor, d.rawCursor = d.ed.Snap(raw, io.KeyAlt()), raw
		d.ed.Cursor = d.cursor
		if wheel, z := io.MouseWheel(), editor.SharedSettings.UI.WheelZoom; wheel != 0 && z != 0 {
			// The zoom factor per step; a negative one zooms the other way.
			f := math.Abs(z)
			if f <= 1 {
				f = 1.25
			}
			if (wheel < 0) != (z < 0) {
				f = 1 / f
			}
			c.ZoomAt(mx, my, math.Min(f, d.maxScale()/c.Scale))
		} else if wheel != 0 {
			// Mouse wheel zoom 0: the wheel scrolls (Eagle's manual).
			c.Pan(float64(io.MouseWheelH())*40, float64(wheel)*40)
		}
		if imgui.IsMouseDragging(imgui.MouseButtonMiddle) {
			dd := imgui.MouseDragDeltaV(imgui.MouseButtonMiddle, 0)
			c.Pan(float64(dd.X), float64(dd.Y))
			imgui.ResetMouseDragDeltaV(imgui.MouseButtonMiddle)
		}
		if imgui.IsMouseClickedBool(imgui.MouseButtonMiddle) {
			d.midDown = m
		}
		if imgui.IsMouseReleased(imgui.MouseButtonMiddle) {
			if dx, dy := m.X-d.midDown.X, m.Y-d.midDown.Y; dx*dx+dy*dy < 16 {
				// A center click without dragging.
				menu, err := d.ed.MiddleClick()
				if err != nil {
					d.errMsg = err.Error()
				}
				if menu {
					d.openLayerPick()
				}
			}
		}
		d.ed.Hover(raw, io.KeyAlt())
		for _, btn := range []imgui.MouseButton{imgui.MouseButtonLeft, imgui.MouseButtonRight} {
			if !imgui.IsMouseClickedBool(btn) {
				continue
			}
			right := btn == imgui.MouseButtonRight
			alt, ctrl, shift := io.KeyAlt(), io.KeyCtrl(), io.KeyShift()
			active := d.ed.Active()
			if right && !ctrl && !d.ed.Attached() && !d.ed.Asking() && (active == "" || d.ed.GroupCommand()) {
				// A plain right click opens the object's context menu;
				// with a command that works on groups it has an entry
				// that applies the command to the group (which is also
				// what Ctrl+Right does directly).
				cands := d.ed.Candidates(raw)
				if len(cands) > 0 || (active != "" && len(d.ed.Group) > 0) {
					d.context = nil
					d.contextCands, d.contextIdx = cands, 0
					if len(cands) > 0 {
						h := cands[0]
						d.context = &h
					}
					d.contextAt, d.contextRaw = d.ed.Snap(raw, false), raw
					d.contextGroup = active != "" && len(d.ed.Group) > 0
					imgui.OpenPopupStr("context")
				}
				continue
			}
			if d.dblSel != nil && right && ctrl {
				// Save Selection as Design Block: Ctrl+right-click ends
				// the selection here.
				d.finishDblSelection()
				continue
			}
			if d.dblSel != nil && !right && !ctrl {
				shift = true // the selection adds (Eagle)
			}
			d.press = &mousePress{right: right, at: raw, screen: m, alt: alt, ctrl: ctrl, shift: shift}
			before := d.ed.Prompt()
			d.input(func() error { return d.ed.MouseClick(raw, right, alt, ctrl, shift) })
			d.holdPrompt(before)
		}
	}
	// Releasing a button after moving the mouse ends a drag: the GROUP
	// rectangle, or MOVE's click&drag.
	if p := d.press; p != nil {
		btn := imgui.MouseButtonLeft
		if p.right {
			btn = imgui.MouseButtonRight
		}
		if imgui.IsMouseReleased(btn) {
			d.press = nil
			dragged := p.dragged(m)
			if dragged {
				d.input(func() error { return d.ed.MouseDrag(p.at, raw, p.right, p.alt, p.ctrl, p.shift) })
			}
			if !p.right {
				d.ed.MouseRelease(dragged)
			}
		}
	}
	d.canvasPopups()
	d.changeMenuPopup()
	d.overlay(w, h)
	d.scrollbars(w, h)
}

// largeCursor tells whether the cursor is a crosshair over the whole
// canvas (User interface options).
func (d *drawingTab) largeCursor() bool {
	ui := editor.SharedSettings.UI
	if d.ed.Kind == editor.Schematic || d.ed.Kind == editor.Library && (d.ed.LibKind == "symbol" || d.ed.LibKind == "deviceset") {
		return ui.SchematicCursor == "large"
	}
	return ui.BoardCursor == "large"
}

// flipSign is -1 for a flipped view (WINDOW FLIP).
func flipSign(c *render.Canvas) float64 {
	if c.Flip {
		return -1
	}
	return 1
}

// toScreen converts world mm to screen pixels.
func (d *drawingTab) toScreen(p geom.Pt) imgui.Vec2 {
	c := d.canvas
	return imgui.Vec2{
		X: d.origin.X + float32(flipSign(c)*(p.X-c.Center.X)*c.Scale+float64(d.canvasW)/2),
		Y: d.origin.Y + float32(float64(d.canvasH)/2-(p.Y-c.Center.Y)*c.Scale),
	}
}

// beside is where Eagle opens a dialog about o (dialogBesideNext): the
// right of the box round its items on the canvas (a text's Eagle's box,
// scene.TextFrame; clipped to the canvas with its scroll bars, as Eagle's:
// a long text's Properties at the scroll bar's right less 1) and the
// box's middle.
func (d *drawingTab) beside(o any) *dialogBeside {
	if d.sc == nil || o == nil {
		return nil
	}
	b := geom.EmptyRect()
	for _, i := range d.index[o] {
		it := d.sc.Items[i]
		if it.Prim != nil && len(it.Prim.Frame) > 0 {
			for _, p := range it.Prim.Frame {
				b = b.Union(geom.Rect{Min: p, Max: p})
			}
			continue
		}
		b = b.Union(it.Shape.Bounds())
	}
	if b.Empty() {
		return nil
	}
	p, q := d.toScreen(b.Min), d.toScreen(b.Max)
	right, bottom := d.origin.X+float32(d.canvasW+scrollbarSize())-1, d.origin.Y+float32(d.canvasH+scrollbarSize())-1
	x0, x1 := max(min(p.X, q.X), d.origin.X), min(max(p.X, q.X), right)
	y0, y1 := max(min(p.Y, q.Y), d.origin.Y), min(max(p.Y, q.Y), bottom)
	if x0 > x1 || y0 > y1 {
		return &dialogBeside{}
	}
	// Eagle's frame is a pixel right of the box's right rounded up, its
	// middle a pixel below the box's.
	return &dialogBeside{left: min(float32(math.Ceil(float64(x1)))+1, right), midY: (y0+y1)/2 + 1, ok: true}
}

// besideRef is beside for a picked object: the object itself, else what
// holds it (a part's instance); offset is dialogBeside's.
func (d *drawingTab) besideRef(r editor.Ref, offset float32) *dialogBeside {
	b := d.beside(r.Obj)
	if b == nil && r.Owner != nil {
		b = d.beside(r.Owner)
	}
	if b != nil && !b.ok {
		b.offset = offset
	}
	return b
}

// overlay draws the grid, the group highlight, the active command's
// rubber band and the cursor on top of the drawing.
func (d *drawingTab) overlay(w, h int) {
	dl := imgui.WindowDrawList()
	min := d.origin
	max := imgui.Vec2{X: min.X + float32(w), Y: min.Y + float32(h)}
	dl.PushClipRect(min, max)
	defer dl.PopClipRect()
	dark := d.ed.Kind == editor.Board || (d.ed.Kind == editor.Library && d.ed.LibKind == "package")
	fg := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 0.85})
	if !dark {
		fg = imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0, Y: 0, Z: 0, W: 0.85})
	}
	gridCol := d.gridColor()
	hi := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 1, Y: 0.85, Z: 0.1, W: 1})
	d.drawGrid(dl, w, h, gridCol)
	d.originMarks(dl)
	// Group highlight.
	if len(d.ed.Group) > 0 {
		var objs []any
		for _, g := range d.ed.Group {
			objs = append(objs, g.Obj)
		}
		d.outlineObjects(dl, objs, geom.Xform{A: 1, E: 1}, hi)
	}
	d.drawHighlight(dl)
	d.liveTracks(dl)
	d.errorMarks(dl)
	// Rubber band.
	p := d.ed.Preview(d.cursor)
	for _, l := range p.Lines {
		if p.Width > 0 && p.Layer > 0 {
			d.routeBand(dl, l, p.Width, p.Layer)
			continue
		}
		d.polyline(dl, l, false, fg, 1)
	}
	if len(p.Objects) > 0 {
		d.outlineObjects(dl, p.Objects, p.Xform, fg)
	}
	// The rectangle of a GROUP drag.
	if pr := d.press; pr != nil && !pr.right && d.ed.DragsRect() && pr.dragged(imgui.MousePos()) {
		dl.AddRect(pr.screen, imgui.MousePos(), fg)
	}
	// Cursor cross.
	if d.hovered {
		s := d.toScreen(d.cursor)
		n := float32(8)
		if d.largeCursor() {
			n = float32(d.canvasW + d.canvasH) // across the whole canvas
		}
		dl.AddLineArgs(imgui.Vec2{X: s.X - n, Y: s.Y}, imgui.Vec2{X: s.X + n, Y: s.Y}, fg, 1)
		dl.AddLineArgs(imgui.Vec2{X: s.X, Y: s.Y - n}, imgui.Vec2{X: s.X, Y: s.Y + n}, fg, 1)
	}
	if m := d.ed.Mark; m != nil {
		s := d.toScreen(*m)
		dl.AddCircleV(s, 4, fg, 12, 1)
	}
}

func (d *drawingTab) polyline(dl *imgui.DrawList, pts []geom.Pt, closed bool, col uint32, thick float32) {
	if len(pts) < 2 {
		return
	}
	v := make([]imgui.Vec2, len(pts))
	for i, p := range pts {
		v[i] = d.toScreen(p)
	}
	var flags imgui.DrawFlags
	if closed {
		flags = imgui.DrawFlagsClosed
	}
	dl.AddPolylineV(&v[0], int32(len(v)), col, thick, flags)
}

// outlineObjects draws the outlines of the scene items of objects.
func (d *drawingTab) outlineObjects(dl *imgui.DrawList, objs []any, t geom.Xform, col uint32) {
	budget := 20000
	for _, o := range objs {
		for _, i := range d.index[o] {
			for _, ct := range d.sc.Items[i].Shape {
				if budget <= 0 {
					return
				}
				budget--
				pts := make([]geom.Pt, len(ct))
				for k, p := range ct {
					pts[k] = t.Apply(p)
				}
				d.polyline(dl, pts, true, col, 1)
			}
		}
	}
}

// drawGrid draws the grid when it is displayed and not too dense.
func (d *drawingTab) drawGrid(dl *imgui.DrawList, w, h int, col uint32) {
	g := d.ed.Grid()
	if g == nil || !g.Display {
		return
	}
	step := d.ed.GridStep(false)
	if g.Multiple > 1 {
		step *= float64(g.Multiple)
	}
	if step <= 0 || step*d.canvas.Scale < minGridSize() {
		return
	}
	c := d.canvas
	lo := c.ScreenToWorld(0, float64(h))
	hi := c.ScreenToWorld(float64(w), 0)
	if lo.X > hi.X { // flipped
		lo.X, hi.X = hi.X, lo.X
	}
	x0 := math.Floor(lo.X/step) * step
	y0 := math.Floor(lo.Y/step) * step
	if g.Style == "dots" {
		for x := x0; x <= hi.X; x += step {
			for y := y0; y <= hi.Y; y += step {
				s := d.toScreen(geom.Pt{X: x, Y: y})
				dl.AddRectFilled(s, imgui.Vec2{X: s.X + 1, Y: s.Y + 1}, col)
			}
		}
		return
	}
	for x := x0; x <= hi.X; x += step {
		a, b := d.toScreen(geom.Pt{X: x, Y: lo.Y}), d.toScreen(geom.Pt{X: x, Y: hi.Y})
		dl.AddLine(a, b, col)
	}
	for y := y0; y <= hi.Y; y += step {
		a, b := d.toScreen(geom.Pt{X: lo.X, Y: y}), d.toScreen(geom.Pt{X: hi.X, Y: y})
		dl.AddLine(a, b, col)
	}
}

// gridColor is Settings > Colors' grid color for the drawing's background
// and grid style (dots or lines).
func (d *drawingTab) gridColor() uint32 {
	ui := editor.SharedSettings.UI
	bg := ui.BoardBackground
	if d.ed.Kind == editor.Schematic || (d.ed.Kind == editor.Library && d.ed.LibKind != "package") {
		bg = ui.SchematicBackground
	}
	col := 1
	if g := d.ed.Grid(); g != nil && g.Style == "dots" {
		col = 0
	}
	c := paletteColor(d.canvas.Palette, bg, col)
	a := float32(c.A) / 255
	if c.A == 0 {
		a = 1
	}
	return imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: float32(c.R) / 255, Y: float32(c.G) / 255, Z: float32(c.B) / 255, W: a})
}

// minGridSize is SET MIN_GRID_SIZE in pixels (default 5): a finer grid is
// not drawn.
func minGridSize() float64 {
	if v, err := strconv.ParseFloat(editor.SharedSettings.Option("MIN_GRID_SIZE"), 64); err == nil && v > 0 {
		return v
	}
	return 5
}

func (d *drawingTab) commandLine() {
	// Eagle's row (34 high): the coordinates 8 in, the field 26 high from
	// 26 after them (34 in with none) to 4 short of the window's right.
	row := imgui.CursorScreenPos()
	right := imgui.WindowPos().X + imgui.WindowWidth() - px(4)
	x := row.X + px(34)
	if s := d.coordinates(); s != "" {
		imgui.SetCursorScreenPos(imgui.Vec2{X: row.X + px(8), Y: row.Y + (px(cmdRowH)-imgui.TextLineHeight())/2})
		imgui.TextUnformatted(s)
		x += imgui.CalcTextSize(s).X
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: x, Y: row.Y + px(4)})
	if d.focusCmd {
		imgui.SetKeyboardFocusHere()
		d.focusCmd = false
	}
	imgui.SetNextItemWidth(max(right-x, px(50)))
	flags := imgui.InputTextFlagsEnterReturnsTrue | imgui.InputTextFlagsCallbackHistory
	empty := d.cmdline == ""
	fp := imgui.CurrentStyle().FramePadding()
	imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: fp.X, Y: (px(26) - imgui.FontSize()) / 2})
	entered := imgui.InputTextWithHint("##cmd", "Click here or press Ctrl+L to type a command", &d.cmdline, flags, d.historyCallback)
	imgui.PopStyleVar()
	noteButton("field:Command", imgui.ItemRectMin(), imgui.ItemRectMax())
	// Eagle's dialogs open centred on its command line (centerDialogOn),
	// which spans its window from 109 right of the inside's left (the
	// palette's width) to 28 short of its right.
	if vp := imgui.WindowViewport(); vp != nil {
		cmdAnchors[vp.ID()] = imgui.Vec2{X: vp.Pos().X + (px(109)+vp.Size().X-px(28))/2,
			Y: (imgui.ItemRectMin().Y + imgui.ItemRectMax().Y) / 2}
	}
	if empty && d.ed.RouteBegun() && (d.cmdline == " " || imgui.IsItemActive() && imgui.IsKeyPressedBoolV(imgui.KeySpace, false)) {
		// Space with nothing typed is ROUTE's next layer (Eagle's).
		d.cmdline = ""
		d.commandKey("space")
	}
	if (imgui.IsItemActive() || imgui.IsItemDeactivated()) && imgui.IsKeyPressedBoolV(imgui.KeyEscape, false) {
		// Eagle: Esc in the command line deletes the text typed; with
		// none, it acts on the active command. The line keeps the focus.
		d.cmdline = ""
		if empty {
			d.escape()
		}
		d.focusCmd = true
	}
	if entered && strings.TrimSpace(d.cmdline) == "" && d.ed.RouteBegun() {
		// Enter with nothing typed completes the route (Quick Route).
		d.commandKey("enter")
	}
	if entered {
		text := strings.TrimSpace(d.cmdline)
		if text != "" {
			d.history = append(d.history, text)
			// Eagle's "WRITE DBL;" with its semicolon typed skips the
			// dialog (GenerateDesignBlock).
			d.typedSemi = strings.HasSuffix(text, ";")
			d.lastTyped = true
			defer func() { d.typedSemi, d.lastTyped = false, false }()
			if text, ok := d.typedCommand(text); ok {
				if editor.StartsCommand(text) && !strings.HasPrefix(text, ";") {
					// A new command ends the one waiting for clicks (its
					// partial operation is dropped), as a palette button
					// does.
					d.ed.Cancel()
					text = ";" + text
				}
				d.exec(text)
				d.openCommandDialogs(text)
			}
		}
		d.cmdline = ""
		d.histPos = -1
		d.focusCmd = true
	}
}

// typedCommand is the text typed on the command line as it runs: the
// semicolon added to a command that waits for no clicks, as Eagle does.
// Alone, without their semicolons, GRID opens the Grid dialog (Eagle's;
// "GRID;" toggles the grid display) and EDIT in a drawing the system's
// Open dialog ("EDIT;" does nothing): ok is false, nothing to run.
func (d *drawingTab) typedCommand(text string) (string, bool) {
	switch {
	case strings.EqualFold(text, "GRID"):
		d.gridDlg = newGridDialog(d)
		return "", false
	case strings.EqualFold(text, "EDIT") && d.ed.Kind != editor.Library:
		d.askEdit()
		return "", false
	}
	if !strings.HasSuffix(text, ";") && !needsClicks(text) {
		text += ";"
	}
	return text, true
}

// commandKey gives a key to the active command (ROUTE's Space and Enter).
func (d *drawingTab) commandKey(name string) {
	d.input(func() error {
		_, err := d.ed.CommandKey(name)
		return err
	})
}

// needsClicks reports whether a typed command waits for mouse input (no
// semicolon is added then), e.g. "MOVE" or "LINE 0.254". Coordinates
// complete a command, as does a command that takes no clicks (see
// editor.EnterEnds).
func needsClicks(text string) bool {
	if strings.ContainsAny(text, "(;") {
		return false
	}
	return !editor.EnterEnds(lastStatement(text))
}

func (d *drawingTab) historyCallback(data imgui.InputTextCallbackData) int {
	if data.EventFlag() != imgui.InputTextFlagsCallbackHistory || len(d.history) == 0 {
		return 0
	}
	switch data.EventKey() {
	case imgui.KeyUpArrow:
		if d.histPos < 0 {
			d.histPos = len(d.history) - 1
		} else if d.histPos > 0 {
			d.histPos--
		}
	case imgui.KeyDownArrow:
		if d.histPos >= 0 {
			d.histPos++
		}
		if d.histPos >= len(d.history) {
			d.histPos = -1
		}
	}
	text := ""
	if d.histPos >= 0 {
		text = d.history[d.histPos]
	}
	data.DeleteChars(0, data.BufTextLen())
	data.InsertChars(0, text)
	return 0
}

func (d *drawingTab) statusBar() {
	// Eagle's: 25 high under a 128 gray rule, the text 3 in, the lightning
	// (and Beagle's live DRC mark) in the panels at the right, 20 square.
	p := imgui.CursorScreenPos()
	w := imgui.WindowWidth()
	dl := imgui.WindowDrawList()
	dl.AddRectFilled(p, imgui.Vec2{X: p.X + w, Y: p.Y + 1}, col(rgb(128, 128, 128)))
	textAt := imgui.Vec2{X: p.X + px(3), Y: p.Y + (px(statusBarH)-imgui.TextLineHeight())/2}
	status := d.status
	if j := d.autoJob; j != nil && !j.hidden {
		line, pct := j.progress()
		imgui.SetCursorScreenPos(textAt)
		imgui.TextUnformatted(line)
		imgui.SameLineV(imgui.WindowWidth()-px(240), 0)
		imgui.ProgressBarV(float32(pct/100), imgui.Vec2{X: px(200), Y: imgui.TextLineHeight()}, "")
		return
	}
	if status == "" && editor.SharedSettings.UI.UserGuidance {
		status = d.prompt() // Eagle's prompt for the command's step (idle: GROUP's, or the selection question)
	}
	imgui.SetCursorScreenPos(textAt)
	imgui.TextUnformatted(status)
	// The lightning: green while the schematic and board are consistent
	// (forward and back annotation on).
	mark := d.liveMarks && d.liveErrors()
	if d.ed.Pair != nil || d.ed.Kind != editor.Library {
		s := px(20)
		// Eagle's panels' edges, 70, 45 and 20 from the right.
		for _, x := range []float32{70, 45, 20} {
			lx := p.X + w - px(x)
			dl.AddRectFilled(imgui.Vec2{X: lx, Y: p.Y + px(2)}, imgui.Vec2{X: lx + 1, Y: p.Y + px(statusBarH) - 2}, col(rgb(200, 200, 200)))
		}
		imgui.SetCursorScreenPos(imgui.Vec2{X: p.X + w - px(65), Y: p.Y + px(2)})
		min := imgui.CursorScreenPos()
		col := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.1, Y: 0.65, Z: 0.3, W: 1})
		if d.ed.Pair == nil {
			col = imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1})
		}
		drawIcon(imgui.WindowDrawList(), "LIGHTNING", min, imgui.Vec2{X: min.X + s, Y: min.Y + s}, col)
		imgui.Dummy(imgui.Vec2{X: s, Y: s})
		if imgui.IsItemHovered() {
			if d.ed.Pair != nil {
				imgui.SetTooltip("Schematic and board are consistent: changes are annotated to both")
			} else {
				imgui.SetTooltip("No schematic and board pair: annotation is off")
			}
		}
		if mark {
			d.liveMark(s)
		}
	}
}

// coordinates is the text left of the command line: the grid and the
// cursor position, plus the distance to the mark when one is set. As
// Eagle 9.6.1's: with Alt held the
// alternate grid and its unit ("0.1 mm (23.1 43.7)"); the position with
// as many decimals as the grid step ("2.54 mm (25.40 -40.64)"); with no
// command the cursor's own position, not snapped ("1.27 mm (23.13
// 43.72)"); inches named "inch".
func (d *drawingTab) coordinates() string {
	e := d.ed
	alt := d.hovered && imgui.CurrentIO().KeyAlt()
	g := e.Grid()
	unit := g.Unit.Or("inch")
	if alt {
		unit = g.Altunit.Or(unit)
	}
	conv := 1 / command.UnitMM(unit)
	step := strconv.FormatFloat(math.Round(e.GridStep(alt)*conv*1e6)/1e6, 'f', -1, 64)
	dec := 0
	if i := strings.IndexByte(step, '.'); i >= 0 {
		dec = len(step) - i - 1
	}
	at := d.cursor
	if e.Active() == "" {
		at = d.rawCursor
	}
	f := func(v float64) string {
		t := strconv.FormatFloat(v*conv, 'f', dec, 64)
		if strings.Trim(t, "-0.") == "" {
			t = strings.TrimPrefix(t, "-")
		}
		return t
	}
	pos := fmt.Sprintf("%s %s (%s %s)", step, unit, f(at.X), f(at.Y))
	if m := e.Mark; m != nil {
		pos += fmt.Sprintf(" mark (%s %s)", f(at.X-m.X), f(at.Y-m.Y))
	}
	return pos
}

// escape is the Esc key in a drawing: it cancels the active command's
// partial operation. As in Eagle, Esc while placing a part goes back to
// the ADD browser (and Esc there ends ADD).
func (d *drawingTab) escape() {
	if d.ed.AddPlacing() && d.ed.Kind != editor.Library {
		d.ed.Cancel()
		d.ChooseDevice(d.ed)
		return
	}
	d.ed.Escape()
}

// keyboard handles key assignments, Esc and typing into the command line.
func (d *drawingTab) keyboard() {
	io := imgui.CurrentIO()
	if !d.focused || io.WantTextInput() {
		return
	}
	if io.KeyCtrl() && imgui.IsKeyPressedBoolV(imgui.KeyL, false) {
		d.focusCmd = true // Ctrl+L: command line
		return
	}
	for k, name := range map[imgui.Key]string{imgui.KeySpace: "space", imgui.KeyEnter: "enter", imgui.KeyKeypadEnter: "enter"} {
		if imgui.IsKeyPressedBoolV(k, false) && d.ed.RouteBegun() && d.layerPick == nil && !d.popupOpen &&
			!imgui.IsPopupOpenStrV("", imgui.PopupFlagsAnyPopup) {
			d.commandKey(name)
			return
		}
	}
	if imgui.IsKeyPressedBool(imgui.KeyEscape) {
		// An Esc that closes a dialog or menu (drawn after this) is not
		// the drawing's: Eagle's command goes on.
		if !d.popupOpen && !d.popupBefore && !imgui.IsPopupOpenStrV("", imgui.PopupFlagsAnyPopup) {
			d.escape()
		}
		return
	}
	mods := ""
	if io.KeyShift() {
		mods += "S"
	}
	if io.KeyCtrl() {
		mods += "C"
	}
	if io.KeyAlt() {
		mods += "A"
	}
	check := func(k imgui.Key, name string) bool {
		if !imgui.IsKeyPressedBoolV(k, false) {
			return false
		}
		key := name
		if mods != "" {
			key = mods + "+" + name
		}
		if cmd, ok := editor.SharedSettings.KeyCommand(key); ok {
			if strings.HasSuffix(strings.TrimSpace(cmd), ";") {
				d.exec(cmd)
			} else {
				d.startCommand(cmd)
			}
			return true
		}
		// The menus' shortcuts (Eagle's: Ctrl+M Move, Alt+F2 Zoom to fit).
		if menuShortcut(d.a, d, d.windowMenus(), menuKey(mods, name)) {
			return true
		}
		return false
	}
	for i := 0; i < 12; i++ {
		if check(imgui.KeyF1+imgui.Key(i), "F"+strconv.Itoa(i+1)) {
			return
		}
	}
	if mods == "" && imgui.IsKeyPressedBoolV(imgui.KeyF1, false) {
		// F1 without an assignment: help on the active command.
		d.Info(editor.Help(d.ed.Active()))
		return
	}
	if check(imgui.KeyBackspace, "BS") {
		return
	}
	for i := 0; i < 26; i++ {
		k := imgui.KeyA + imgui.Key(i)
		letter := string(rune('A' + i))
		if mods != "" && mods != "S" {
			if check(k, letter) {
				return
			}
			continue
		}
		// Typing a letter starts the command line.
		if d.hovered && imgui.IsKeyPressedBoolV(k, false) {
			if mods == "S" {
				d.cmdline += letter
			} else {
				d.cmdline += strings.ToLower(letter)
			}
			d.focusCmd = true
			return
		}
	}
	for i := 0; i < 10; i++ {
		if mods != "" && mods != "S" && check(imgui.Key0+imgui.Key(i), strconv.Itoa(i)) {
			return
		}
	}
}

// popups shows error and information boxes.
func (d *drawingTab) popups() {
	if d.errMsg != "" {
		imgui.OpenPopupStr("Error")
	}
	if beginModal("Error", nil, imgui.WindowFlagsAlwaysAutoResize) {
		// Eagle's: the icon, the message, OK and Cancel.
		if messageBox(iconError, d.errMsg, []string{"OK", "Cancel"}, 0) >= 0 || escPressed() {
			d.errMsg = ""
			imgui.CloseCurrentPopup()
		}
		imgui.EndPopup()
	}
	if d.info != "" {
		imgui.OpenPopupStr("Information")
	}
	if beginModal("Information", nil, imgui.WindowFlagsAlwaysAutoResize) {
		imgui.TextUnformatted(d.info)
		if dialogButton0("Close") || enterPressed() || escPressed() {
			d.info = ""
			imgui.CloseCurrentPopup()
		}
		imgui.EndPopup()
	}
}

// libraryPanel lists the library's devices, packages and symbols; a click
// edits one, as EDIT name.dev/.pac/.sym does.
func (d *drawingTab) libraryPanel() {
	lib := d.ed.File.Drawing.Library
	if lib == nil {
		return
	}
	imgui.SetNextItemWidth(-1)
	imgui.InputTextWithHint("##filter", "filter", &d.libPanel, 0, nil)
	filter := strings.ToLower(d.libPanel)
	section := func(title, kind, ext string, names []string) {
		if !imgui.TreeNodeExStrV(title, imgui.TreeNodeFlagsDefaultOpen) {
			return
		}
		for _, n := range names {
			if filter != "" && !strings.Contains(strings.ToLower(n), filter) {
				continue
			}
			sel := d.ed.LibKind == kind && strings.EqualFold(d.ed.LibObject, n)
			if selectableV(n+"##"+kind, sel, 0, imgui.Vec2{}) {
				d.exec(fmt.Sprintf("EDIT '%s%s';", n, ext))
				d.fit = true
			}
		}
		imgui.TreePop()
	}
	var devs, pacs, syms []string
	if lib.Devicesets != nil {
		for _, x := range lib.Devicesets.Devicesets {
			devs = append(devs, x.Name)
		}
	}
	if lib.Packages != nil {
		for _, x := range lib.Packages.Packages {
			pacs = append(pacs, x.Name)
		}
	}
	if lib.Symbols != nil {
		for _, x := range lib.Symbols.Symbols {
			syms = append(syms, x.Name)
		}
	}
	section("Devices", "deviceset", ".dev", devs)
	section("Footprints", "package", ".pac", pacs)
	section("Symbols", "symbol", ".sym", syms)
}

func (d *drawingTab) benchStep(w, h int) {
	a := d.a
	c := d.canvas
	if a.benchStart.IsZero() {
		a.benchStart = time.Now()
		a.benchFrame = 0
	}
	n := a.benchFrame
	a.benchFrame++
	c.ZoomAt(float64(w)/2, float64(h)/2, 1+0.02*math.Sin(float64(n)/10))
	c.Pan(3*math.Cos(float64(n)/20), 2*math.Sin(float64(n)/15))
	if n >= a.opts.bench {
		el := time.Since(a.benchStart)
		items := 0
		for _, it := range d.sc.Items {
			items += len(it.Shape)
		}
		fmt.Printf("%d frames in %s: %.1f fps (%d contours, canvas %dx%d)\n", n, el.Round(time.Millisecond), float64(n)/el.Seconds(), items, w, h)
		a.forceQuit = true
		a.be.SetShouldClose(true)
	}
}

// layerNumbers returns the layer numbers of the drawing, sorted.
func (d *drawingTab) layerNumbers() []int {
	var ns []int
	for _, l := range layers.FromDrawing(d.ed.File.Drawing) {
		ns = append(ns, l.Number)
	}
	sort.Ints(ns)
	return ns
}

// mousePress is a button press on the canvas, kept until its release.
type mousePress struct {
	right            bool
	at               geom.Pt // world position, not snapped
	screen           imgui.Vec2
	alt, ctrl, shift bool
}

// dragged reports whether the mouse moved far enough since the press for
// the release to end a drag rather than a click.
func (p *mousePress) dragged(m imgui.Vec2) bool {
	dx, dy := m.X-p.screen.X, m.Y-p.screen.Y
	return dx*dx+dy*dy >= 16
}

// originMarks draws the origin crosses of parts and movable texts in their
// layer's color, a hairline 0.04 inch wide (Eagle draws them on screen
// only).
func (d *drawingTab) originMarks(dl *imgui.DrawList) {
	n := editor.OriginSize / 2
	if float32(n*d.canvas.Scale) < 1.5 {
		return // too small to see
	}
	for _, m := range d.ed.OriginMarks() {
		col := d.layerColor(m.Layer)
		d.polyline(dl, []geom.Pt{{X: m.At.X - n, Y: m.At.Y}, {X: m.At.X + n, Y: m.At.Y}}, false, col, 1)
		d.polyline(dl, []geom.Pt{{X: m.At.X, Y: m.At.Y - n}, {X: m.At.X, Y: m.At.Y + n}}, false, col, 1)
	}
}

// layerColor is a layer's color in the drawing's palette.
func (d *drawingTab) layerColor(n int) uint32 {
	c := d.canvas.Palette.Color(d.canvas.Layers[n].Color)
	return imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: float32(c.R) / 255, Y: float32(c.G) / 255, Z: float32(c.B) / 255, W: 1})
}

// screenPalette is a background's palette with the background color set
// in Settings > Colors (Palette.<n>.0).
func screenPalette(bg string) *layers.Palette {
	p := layers.ScreenPalette(bg)
	if v, err := strconv.ParseUint(strings.TrimPrefix(editor.SharedSettings.Pref(fmt.Sprintf("Palette.%d.0", bgIndex(bg)), ""), "0x"), 16, 32); err == nil {
		p.Background = color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
	}
	return p
}

// detectBoardShape is User interface > Detect Board Shape (on by default).
func detectBoardShape() bool {
	return editor.SharedSettings.PrefInt("Interface.DetectBoardShape", 1) != 0
}

// colorsKey changes with Settings > Colors' palette choices.
func colorsKey() string {
	var b strings.Builder
	fmt.Fprint(&b, detectBoardShape())
	for i, bg := range setBackgrounds {
		b.WriteString(editor.SharedSettings.Pref(fmt.Sprintf("Palette.%d.0", i), ""))
		for _, c := range setColorColumns {
			b.WriteString("/" + editor.SharedSettings.Pref(fmt.Sprintf(c.key, bg), ""))
		}
	}
	return b.String()
}

func bgIndex(bg string) int {
	switch bg {
	case "white":
		return 1
	case "colored":
		return 2
	}
	return 0
}

// paletteColor is the color Settings > Colors chooses for a background's
// column (setColorColumns: 0 grid dots, 1 grid lines, 2 canvas, 3 dimmed,
// 4 indicator), with Eagle's default indices.
func paletteColor(p *layers.Palette, bg string, col int) color.RGBA {
	k := bgIndex(bg)
	i := editor.SharedSettings.PrefInt(fmt.Sprintf(setColorColumns[col].key, setBackgrounds[k]), setColorDefaults[k][col])
	return p.Color(i)
}

// holdPrompt keeps the status prompt from before a click (before) while a
// dialog the click opened is open: Eagle's NAME shows its last prompt
// under the Name dialog, INFO an empty line under Properties.
func (d *drawingTab) holdPrompt(before string) {
	d.heldFor = nil
	switch {
	case d.a.propDlg != nil && d.a.propDlg.d == d && !d.a.propDlg.opened:
		d.heldPrompt, d.heldFor = "", d.a.propDlg
	case d.promptDlg != nil:
		d.heldPrompt, d.heldFor = before, d.promptDlg
	}
}

// prompt is the status bar's prompt (editor.Prompt), or the one held
// while a dialog a click opened is open.
func (d *drawingTab) prompt() string {
	if d.addDlg != nil && d.addDlg.replace {
		return "" // Eagle's status line under REPLACE's browser
	}
	if d.errMsg != "" {
		return "" // and under an Error box (PAD in a board)
	}
	if d.heldFor == nil && (d.promptDlg != nil || d.addDlg != nil || d.symbolChooser || d.fieldDlg != nil ||
		d.valuePopup || d.arrayDlg != nil || d.genBlock != nil || d.pasteBlock != nil) {
		// And under a dialog a typed command opened (Eagle: TEXT, ADD,
		// PREFIX, VALUE in a device, the arrays).
		return ""
	}
	if d.heldFor != nil && (d.heldFor == any(d.a.propDlg) || d.heldFor == any(d.promptDlg)) {
		return d.heldPrompt
	}
	d.heldFor = nil
	if d.contextShown && d.context != nil && d.ed.Active() == "" {
		// Eagle names the object under an idle right click's menu:
		// "Signal: GND, Class: 1 PWR, Via: 1-16 Left-click & drag ...".
		if l := d.ed.ObjectLabel(d.context.Ref); l != "" {
			return l + " " + d.ed.Prompt()
		}
	}
	return d.ed.Prompt() + d.dblSelSuffix()
}

// boardLabels are the labels the settings ask for over a board's copper
// (Settings > Misc; Eagle's defaults on). The -padnames flag forces pad
// names on.
func boardLabels(padNames bool) scene.LabelOptions {
	s := editor.SharedSettings
	pref := func(k string) bool { return s.PrefInt(k, 1) != 0 }
	return scene.LabelOptions{
		PadNames:        padNames || s.Option("PAD_NAMES") != "OFF",
		SignalsOnPads:   pref("SignalNamesOnPads"),
		SignalsOnTraces: pref("SignalNamesOnTraces"),
		ViaLengths:      pref("ViaLength"),
	}
}

// selectFactor is SET SELECT_FACTOR as a fraction (the Settings dialog's
// "2" %; 0.02 typed).
func selectFactor() float64 {
	if v, err := strconv.ParseFloat(strings.TrimSuffix(editor.SharedSettings.Option("SELECT_FACTOR"), "%"), 64); err == nil && v > 0 {
		if v >= 1 {
			v /= 100
		}
		return v
	}
	return 0.02
}

// minTextSize is SET MIN_TEXT_SIZE in pixels (default 3).
func minTextSize() float64 {
	if v, err := strconv.ParseFloat(editor.SharedSettings.Option("MIN_TEXT_SIZE"), 64); err == nil && v >= 0 {
		return v
	}
	return 3
}

// highlighted picks the scene items of what SHOW highlights: its objects,
// the items they own (an element's) and the contacts named.
func highlighted(h editor.Highlight) func(*scene.Item) bool {
	if h.Empty() {
		return nil
	}
	objs := map[any]bool{}
	for _, o := range h.Objs {
		objs[o] = true
	}
	contacts := map[[2]string]bool{}
	for _, c := range h.Contacts {
		contacts[c] = true
	}
	return func(it *scene.Item) bool {
		if objs[it.Ref] || (it.Owner != nil && objs[it.Owner]) {
			return true
		}
		el, ok := it.Owner.(*eagle.Element)
		if !ok || len(contacts) == 0 {
			return false
		}
		switch p := it.Ref.(type) {
		case *eagle.Pad:
			return contacts[[2]string{el.Name, p.Name}]
		case *eagle.Smd:
			return contacts[[2]string{el.Name, p.Name}]
		}
		return false
	}
}

// highlightStyle is Settings > Colors' highlight (Eagle's defaults).
func highlightStyle() render.HighlightStyle {
	s := editor.SharedSettings
	d := render.DefaultHighlight
	return render.HighlightStyle{Value: s.PrefInt("HighlightValue", d.Value), Contrast: s.PrefInt("HighContrast", 0) != 0,
		Hue: s.PrefInt("HueValue", d.Hue)}
}

// liveDRC checks a board after each change while Live DRC is on (as Eagle
// does since 8.4: the check runs by itself after a change, such as a moved
// part or a track being routed, and the errors list and the error polygons
// follow),
// at most four times a second. The board as opened is not checked, nor
// after commands that change nothing (choosing a tool: a check of a
// large dense board takes seconds). The check runs in the background, so
// the window stays responsive; its errors come a moment later.
func (d *drawingTab) liveDRC() {
	if d.ed.Kind != editor.Board {
		return
	}
	rev := d.ed.Edits()
	if d.liveRev == 0 && d.liveAt.IsZero() {
		d.liveRev, d.liveAt = rev, time.Now()
		return
	}
	if !editor.SharedSettings.LiveDRCOn() {
		d.liveMarks = false
		d.liveGen++ // a check under way is dropped
		d.takeLiveDRC()
		return
	}
	if d.ed.TakeDRCRan() {
		// A DRC just run (perhaps of an area only) is not overwritten.
		d.liveRev = rev
		d.liveGen++
		d.takeLiveDRC()
		return
	}
	d.takeLiveDRC()
	if d.liveBusy || rev == d.liveRev || time.Since(d.liveAt) < 250*time.Millisecond {
		return
	}
	check := d.ed.LiveDRCLater()
	if check == nil {
		return
	}
	d.liveRev, d.liveAt = rev, time.Now()
	if d.liveDone == nil {
		d.liveDone = make(chan liveResult, 1)
	}
	d.liveBusy = true
	gen, done := d.liveGen, d.liveDone
	go func() { done <- liveResult{gen: gen, errors: check()} }()
}

// liveResult is a background Live DRC's errors.
type liveResult struct {
	gen    int
	errors []editor.Message
}

// takeLiveDRC shows a finished background Live DRC's errors.
func (d *drawingTab) takeLiveDRC() {
	select {
	case r := <-d.liveDone:
		d.liveBusy = false
		if r.gen == d.liveGen {
			d.ed.SetLiveErrors(r.errors)
			d.liveMarks = true
		}
	default:
	}
}

// maxScale is the closest zoom (pixels per mm). With User interface >
// Limit zoom factor (on by default) the window is about 1 mm wide, as
// Eagle's; without it zooming goes on until the finest grid (0.003125
// micron) would show.
func (d *drawingTab) maxScale() float64 {
	if editor.SharedSettings.PrefInt("Interface.LimitZoomFactor", 1) == 0 {
		return minGridSize() / 3.125e-6
	}
	return math.Max(float64(d.canvasW), 100) / 1.0
}

// routeBand draws the wire being routed as Eagle 9.6.1 does: at its width,
// with Settings > Colors > "Use different fill style for unfinished routes"
// (on by default) in that fill style (Empty, the default, is the wire's
// outline in its layer's color); otherwise filled in the layer's highlight
// color.
func (d *drawingTab) routeBand(dl *imgui.DrawList, pts []geom.Pt, width float64, layer int) {
	s := editor.SharedSettings
	r := float32(width / 2 * d.canvas.Scale)
	if r < 0.5 {
		r = 0.5
	}
	info := d.canvas.Layers[layer]
	pending := s.PrefInt("UsePendingRouteFillStyle", 1) != 0
	if pending && s.PrefInt("PendingRouteFillStyle", 0) == 0 {
		col := d.layerColor(layer)
		for i := 0; i+1 < len(pts); i++ {
			a, b := d.toScreen(pts[i]), d.toScreen(pts[i+1])
			dx, dy := b.X-a.X, b.Y-a.Y
			l := float32(math.Hypot(float64(dx), float64(dy)))
			if l == 0 {
				dl.AddCircle(a, r, col)
				continue
			}
			nx, ny := -dy/l*r, dx/l*r
			dl.AddLineArgs(imgui.Vec2{X: a.X + nx, Y: a.Y + ny}, imgui.Vec2{X: b.X + nx, Y: b.Y + ny}, col, 1)
			dl.AddLineArgs(imgui.Vec2{X: a.X - nx, Y: a.Y - ny}, imgui.Vec2{X: b.X - nx, Y: b.Y - ny}, col, 1)
			ang := math.Atan2(float64(ny), float64(nx))
			dl.PathArcTo(b, r, float32(ang-math.Pi), float32(ang))
			dl.PathStroke(col)
			dl.PathArcTo(a, r, float32(ang), float32(ang+math.Pi))
			dl.PathStroke(col)
		}
		return
	}
	hc := d.canvas.HighlightColor(info.Color)
	col := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: hc[0], Y: hc[1], Z: hc[2], W: 1})
	for i := 0; i+1 < len(pts); i++ {
		a, b := d.toScreen(pts[i]), d.toScreen(pts[i+1])
		dl.AddLineArgs(a, b, col, 2*r)
		dl.AddCircleFilled(a, r, col)
		dl.AddCircleFilled(b, r, col)
	}
}

// liveErrors reports DRC errors not approved (Live DRC's).
func (d *drawingTab) liveErrors() bool {
	for _, m := range d.ed.Errors() {
		if m.Severity != editor.SevConsistency && !m.Approved {
			return true
		}
	}
	return false
}

// liveMark is the status bar's mark while Live DRC finds errors, as
// Eagle's: a dark gray disc with a white "!" right of the lightning
// (Beagle's own drawing). A click
// opens the DRC Errors (Beagle's choice).
func (d *drawingTab) liveMark(s float32) {
	imgui.SameLineV(0, px(5)) // in the status bar's next panel
	min := imgui.CursorScreenPos()
	dl := imgui.WindowDrawList()
	c := imgui.Vec2{X: min.X + s/2, Y: min.Y + s/2}
	dl.AddCircleFilled(c, s*0.42, imgui.ColorU32Vec4(imgui.Vec4{X: 0.38, Y: 0.38, Z: 0.38, W: 1}))
	white := imgui.ColorU32Vec4(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	dl.AddRectFilled(imgui.Vec2{X: c.X - 1.5, Y: c.Y - s*0.26}, imgui.Vec2{X: c.X + 1.5, Y: c.Y + s*0.08}, white)
	dl.AddRectFilled(imgui.Vec2{X: c.X - 1.5, Y: c.Y + s*0.15}, imgui.Vec2{X: c.X + 1.5, Y: c.Y + s*0.24}, white)
	imgui.InvisibleButton("##livemark", imgui.Vec2{X: s, Y: s})
	noteButton("dlg:DRC errors mark", imgui.ItemRectMin(), imgui.ItemRectMax())
	if imgui.IsItemClicked() {
		d.ShowErrors(d.ed)
	}
	if imgui.IsItemHovered() {
		tooltip("Live DRC found errors")
	}
}
