// Package editor implements Eagle's editing model: an editor holds one
// drawing (schematic, board or library), its editing state (grid, current
// layer, parameters such as wire width, mark, group), and executes commands
// written in Eagle's command language. Mouse input in the GUI and script
// files use the same path: parameters, coordinates (clicks) and
// semicolons are fed to the active command.
package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
	"beagle/internal/upgrade"
)

// DrawingKind is the type of drawing being edited.
type DrawingKind int

const (
	Schematic DrawingKind = iota
	Board
	Library
)

func (k DrawingKind) String() string {
	return [...]string{"schematic", "board", "library"}[k]
}

// Click is one mouse click (or typed coordinate) in world millimeters.
type Click struct {
	At                      geom.Pt
	Right, Alt, Ctrl, Shift bool
	// Pos is where the mouse really is (At is snapped to the grid). Objects
	// are picked at Pos, as in Eagle, so off-grid objects can be clicked.
	Pos geom.Pt
	// Typed reports a coordinate given as text (not snapped to the grid).
	Typed bool
}

// Command is an active command consuming input.
type Command interface {
	// Param offers a parameter token. It returns false if the command does
	// not take it (the editor then tries to start a new command).
	Param(e *Editor, t command.Token) (bool, error)
	// Click handles a coordinate.
	Click(e *Editor, c Click) error
	// End is called at a semicolon. The command stays selected (as in
	// Eagle) but should reset any partial operation.
	End(e *Editor) error
}

// Canceler is implemented by commands with a partial operation that the
// Esc key cancels.
type Canceler interface {
	Cancel(e *Editor)
}

// UI receives requests that need a user interface; all methods may be
// no-ops (scripts and tests).
type UI interface {
	Message(msg string)
	Window(cmd string, args []float64) // WINDOW command
	Info(text string)                  // INFO results
}

type nopUI struct{}

func (nopUI) Message(string)           {}
func (nopUI) Window(string, []float64) {}
func (nopUI) Info(string)              {}

// Editor edits one drawing.
type Editor struct {
	// selFilters are the Selection Filter's settings by editor (brd,
	// sch, pac, sym; selfilter.go).
	selFilters map[string]*selFilter
	// classOverwrite: the net classes a paste replaces (askClasses).
	classOverwrite map[int]bool
	// propPoint is where INFO picked the object shown (propPointSet:
	// by a click), for a polygon's edge.
	propPoint    geom.Pt
	propPointSet bool
	// PromptRef is the object the prompt being opened is about (NAME's
	// and VALUE's), for the UI to open it beside the object, as Eagle
	// does.
	PromptRef *Ref
	File      *eagle.File
	Path      string
	Kind      DrawingKind
	// Sheet is the current schematic sheet (0-based).
	Sheet int
	// LibObject is the object edited in a library ("" = table of
	// contents), with LibKind "package", "symbol" or "deviceset".
	LibKind, LibObject string

	Layer  int
	Params Params
	// legEnd and legDir are where the last LINE or NET segment ended and
	// the direction of its last leg (chainBend).
	legEnd, legDir geom.Pt
	Mark           *geom.Pt
	Cursor         geom.Pt
	Group          []groupItem

	UI UI
	// Settings are the shared user settings (key assignments, aliases,
	// backups); nil means SharedSettings.
	Settings *Settings
	// PickTol overrides PickTolerance (the GUI sets it from the zoom).
	PickTol float64
	// StartupScript is run by RunStartup (the GUI sets it to beagle.scr).
	StartupScript string
	// Pair is the board of a schematic (or the schematic of a board) when
	// both are open with forward and back annotation.
	Pair *Editor
	// Block is set in a design block's editors (EDIT name.dbl;).
	Block *BlockInfo
	// ulpGroup holds a running ULP's setgroup()/clrgroup() changes.
	ulpGroup map[any]bool
	// pausing is set when a script's RUN started a ULP on the user
	// interface's goroutine; resume holds the scripts' rest meanwhile.
	pausing bool
	resume  []command.Token
	// switchTo is set by EDIT .brd/.sch; Exec continues in that editor.
	switchTo *Editor
	// Unlinked is the schematic or board of the same name that is open but
	// not consistent (no forward and back annotation).
	Unlinked    *Editor
	errors      []Message
	drcRan      bool                 // a DRC was run (TakeDRCRan)
	ercScenes   map[int]*scene.Scene // sheets drawn during an ERC
	scriptDepth int                  // nesting of running scripts
	poured      bool                 // polygons shown poured (RATSNEST)
	unpoured    map[string]bool      // signals ripped up with RIPUP @
	pourRev     int

	// A command interrupted by a transparent one (LAYER while routing).
	suspended Command
	// idleDrag is MOVE or GROUP started by a left press with no command
	// active (Eagle: a drag moves the object pressed, or draws a group
	// rectangle); the release ends it.
	idleDrag string
	// idleCands are the objects within reach of that press; selected is
	// the object an idle click selected (Eagle highlights it until Esc).
	idleCands []Hit
	// walkCache holds ROUTE's obstacles (walkaround.go).
	walkCache walkCache
	// walkNoWires leaves other signals' tracks out of walkObstacles (the
	// copper Push Obstacles can't move, push.go).
	walkNoWires bool
	// promptCleared empties the status prompt after a click's error, as
	// Eagle's status line is until the next action.
	promptCleared bool
	// pasted: the group is what PASTE just placed (highlighted).
	pasted        bool
	hoverAt       geom.Pt // where Hover saw the mouse last
	selected      *Ref
	suspendedName string

	dev deviceState // device editor: current variant and technology
	// hier is the module being edited in a hierarchical schematic.
	hier hierState
	// Highlight lists what SHOW highlights.
	Highlight Highlight

	aliasDef   *aliasDef
	lastBackup time.Time
	active     Command
	activeName string
	// The selection question (pickask.go): askPick during a GUI click
	// that may ask, the question being asked, and the object its answer
	// forces Pick to take.
	askPick  bool
	question *pickQuestion
	forced   *Ref
	newStmt  bool
	gridLast *eagle.Grid
	hist     *history
	opOpen   bool
	// previewing is set while MOVE applies a move (live, to its copy of
	// the drawing, or on the drop): no questions are asked then.
	previewing bool
	// supplyAsks collects, while MOVE drops its objects (collectSupply),
	// the supply pins landing on a net of another name: asked once the
	// move is done (askSupplyNames).
	collectSupply bool
	supplyAsks    []supplyAsk
	// askPending is set when a question went to the UI during an input; the
	// input's changes are abandoned and it is replayed with the answer.
	askPending bool
	// netScope is the segments NAME renames, chosen in the Name dialog.
	netScope *int
	// lastNumber is the last net number nextName gave out, by module.
	lastNumber map[string]int
	// ratsDirty is set by commands that change board connectivity; the
	// airwires are recomputed when the operation ends.
	ratsDirty bool
	// ratsPending are the signals CHANGE changed the copper of: Eagle works
	// their airwires out again once the script or typed line is done (after
	// a MOVE later in it: tools/parity synth-brd-move-via-one-pad), not as
	// the CHANGE ends (flushPendingRats).
	ratsPending map[*eagle.Signal]bool
	execDepth   int
	// looseCorners are the corners MOVE made of tracks moved by their
	// middle, where airwires may end (noteLooseCorner).
	looseCorners map[[2]eagle.Coord]bool
	// sigBefore holds each board signal's items other than airwires as
	// they were when the operation began: only signals that changed get
	// new airwires (noteSignals, updateAirwires).
	sigBefore map[*eagle.Signal][]eagle.Elem
	rev       int
	// lastAdd is the part added last, whose remaining gates ADD places next.
	lastAdd string
	dirty   bool
	// edits counts changes to the drawing (modified); rev also moves on
	// commands that change nothing (choosing a tool), which must not
	// start a Live DRC.
	edits, editsAtOp int
}

// Params are the current editing parameters (Eagle keeps them per editor
// and changes them with CHANGE or command parameters).
type Params struct {
	// FanoutViolations: FANOUT's Allow Violations, fanouts the DRC rejects
	// are kept.
	FanoutViolations bool
	// MoveDisconnect: MOVE's Disconnect (a board's): only the object moves,
	// nothing attached follows; airwires join it again.
	MoveDisconnect bool
	Width          eagle.Coord // wire width
	NetWidth       eagle.Coord
	BusWidth       eagle.Coord
	Style          string // continuous, longdash, shortdash, dashdot
	Cap            string // round, flat
	ArcCCW         bool   // ARC's direction (clockwise at first)
	// AttrDisplay is how ATTRIBUTE shows a new attribute (CHANGE DISPLAY:
	// off, value, name, both; "" is value).
	AttrDisplay string
	Bend        int // wire bend style 0..9
	TextSize    eagle.Coord
	Ratio       int
	Font        string
	Align       string
	Distance    int
	Drill       eagle.Coord
	Diameter    eagle.Coord
	PadShape    string
	ViaShape    string
	SmdDx       eagle.Coord
	SmdDy       eagle.Coord
	Roundness   int
	Isolate     eagle.Coord
	Spacing     eagle.Coord
	// spacingSet: CHANGE SPACING gave one (new polygons then carry it).
	spacingSet bool
	Pour       string
	Rank       int
	Thermals   bool
	Orphans    bool
	PinLength  string
	PinDir     string
	PinFunc    string
	PinVis     string
	PinSwap    int
	// Class is the net class for new nets and signals (CLASS).
	Class int
	// HoleDrill is the drill of new holes (HOLE).
	HoleDrill eagle.Coord
	// DimType is the type of new dimensions (DIMENSION).
	DimType string
	// The other properties of new dimensions (DIMENSION's parameter
	// toolbar): Unit:, Precision:, Show: (the unit), Width:, and Ext.
	// Width:, Ext. Length:, Ext. Offset: (0: "auto").
	DimUnit                                 string
	DimPrecision                            int
	DimShow                                 bool
	DimWidth                                eagle.Coord
	DimExtWidth, DimExtLength, DimExtOffset eagle.Coord
	// SliceRipup is the SLICE ripup side: "", "L" or "R".
	SliceRipup string
	// Miter is the miter radius in mm (MITER radius;, the parameter
	// toolbar's Radius:): positive rounds a bend's corner, negative cuts it
	// straight, 0 leaves it sharp.
	Miter float64
	// MoveFree is MOVE's Free mode: wires stretch to what moves instead
	// of keeping their angles (Preserve Angles, the default: move_angles.go).
	MoveFree bool
	// RipupMode is RIPUP's parameter toolbar choice for a click: "" (Trace,
	// via, or polygon: the object clicked), "connected" (the copper
	// connected to it), "layer" (... on the same layer), "signal", "all".
	RipupMode string
	// RouteIgnore is ROUTE's Ignore Obstacles: tracks go straight through
	// other copper (the default, Walkaround Obstacles, goes around it:
	// walkaround.go).
	RouteIgnore bool
	// RoutePush is ROUTE's Push Obstacles: other signals' tracks in the way
	// are pushed aside (push.go); what can't be pushed is walked around.
	RoutePush bool
	// ReposWhat and ReposSpot are REPOSITION's toolbar choice: "" (Restore
	// Default), "name", "value" or "both", placed at spot 0..8 (top-left
	// to bottom-right) of the part's outline, turned to ReposAngle.
	ReposWhat  string
	ReposSpot  int
	ReposAngle float64
	// drillSet reports that the drill was set (CHANGE DRILL); otherwise new
	// vias take the design rules' minimum drill.
	drillSet bool
	// FrameCols, FrameRows and FrameBorders (left, top, right, bottom) are
	// the FRAME parameters, kept between commands.
	FrameCols, FrameRows int
	FrameBorders         [4]bool
	frameBordersSet      bool
	// lastContact and lastPin are the names of the last pad (or SMD) and
	// pin placed; new ones are numbered on from them.
	lastContact, lastPin, lastGate string
	// padRot and smdRot are the orientations of the last pad and SMD
	// placed; PADARRAY and SMDARRAY use them.
	padRot, smdRot eagle.Rotation
	// GateAdd and GateSwap are the addlevel and swaplevel of new gates.
	GateAdd  string
	GateSwap int
}

// DefaultParams returns Eagle's initial parameters for a drawing kind.
func DefaultParams(k DrawingKind) Params {
	p := Params{
		Width:        eagle.FromMM(0.1524),
		NetWidth:     eagle.FromMM(0.1524),
		BusWidth:     eagle.FromMM(0.762),
		Style:        "continuous",
		Cap:          "round",
		Bend:         0,
		TextSize:     eagle.FromMM(1.778),
		Ratio:        8,
		Font:         "proportional",
		Align:        "bottom-left",
		Distance:     50,
		Drill:        eagle.FromMM(0.8128),
		Diameter:     0,
		PadShape:     "round",
		ViaShape:     "round",
		SmdDx:        eagle.FromMM(1.27),
		SmdDy:        eagle.FromMM(0.635),
		Isolate:      0,
		Spacing:      eagle.FromMM(1.27),
		Pour:         "solid",
		Rank:         1,
		Thermals:     true,
		PinLength:    "long",
		PinDir:       "io",
		PinFunc:      "none",
		PinVis:       "both",
		HoleDrill:    eagle.FromMM(3.2),
		GateAdd:      "next",
		FrameCols:    8,
		FrameRows:    5,
		FrameBorders: [4]bool{true, true, true, true},
		DimUnit:      "mm",
		DimPrecision: 2,
		DimWidth:     eagle.FromMM(0.13),
	}
	if k == Board {
		p.Drill = eagle.FromMM(0.6096)
		// A fresh Eagle bends a board's lines with style 1 (straight,
		// then 45 degrees), a schematic's with 0
		// (testdata/parity/research/research-bend-default-*).
		p.Bend = 1
	}
	if k == Library {
		p.Drill = eagle.FromMM(0.6)
		p.PadShape = "square"
		p.HoleDrill = eagle.FromMM(0.35)
		p.PinLength = "middle"
	}
	return p
}

// New creates an editor for a parsed file.
func New(f *eagle.File, path string) (*Editor, error) {
	if f == nil || f.Drawing == nil {
		return nil, errors.New("no drawing")
	}
	// Files of older versions are brought up to date as Eagle does on
	// loading them.
	upgrade.Upgrade(f)
	e := &Editor{File: f, Path: path, UI: nopUI{}, newStmt: true, hist: &history{}}
	switch {
	case f.Drawing.Schematic != nil:
		e.Kind = Schematic
		e.Layer = 91
	case f.Drawing.Board != nil:
		e.Kind = Board
		e.Layer = 1
	case f.Drawing.Library != nil:
		e.Kind = Library
		e.Layer = 21
	default:
		return nil, errors.New("drawing has no schematic, board or library")
	}
	e.Params = DefaultParams(e.Kind)
	if f.Drawing.Grid == nil {
		f.Drawing.Grid = defaultGrid(e.Kind)
	}
	e.registerContext()
	return e, nil
}

// Open reads a file and creates an editor for it.
func Open(path string) (*Editor, error) {
	f, err := eagle.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return New(f, path)
}

// Drawing returns the drawing.
func (e *Editor) Drawing() *eagle.Drawing { return e.File.Drawing }

// Dirty reports unsaved changes.
func (e *Editor) Dirty() bool { return e.dirty }

// Active returns the name of the active command ("" if none).
func (e *Editor) Active() string { return e.activeName }

// Save writes the drawing to path (or the editor's own path when empty).
func (e *Editor) Save(path string) error {
	e.settle()
	if path == "" {
		path = e.Path
	}
	if l, ok := ForeignLock(path); ok {
		// Eagle's Warning: OK goes on to Save as, Cancel saves nothing.
		_, asker := e.UI.(Asker)
		if e.ask(Question{Text: l.Text(path), Options: []string{"OK"}, Enter: 0, Cancel: true}, -1) != 0 {
			if asker {
				return nil
			}
			return fmt.Errorf("%s", l.Text(path))
		}
		u, ok := e.UI.(SavePathUI)
		if !ok {
			return fmt.Errorf("%s", l.Text(path))
		}
		p, ok := u.AskSavePath(e)
		if !ok {
			return nil
		}
		return e.Save(p)
	}
	rotateBackups(path, e.settings().BackupLevel)
	restore := e.mainFile() // the whole drawing, also while a module is edited
	e.repair3d()
	if e.dirty {
		e.syncFilterNote()
		e.sortAllConnects()
	}
	err := eagle.WriteFile(path, e.File.Eagle)
	restore()
	if err != nil {
		return err
	}
	// The safety backup is no longer needed after a regular save.
	os.Remove(backupPath(path, 0))
	if !strings.EqualFold(filepath.Clean(path), filepath.Clean(e.Path)) && Locked(e.Path) {
		// The lock goes with the drawing to its new name.
		Unlock(e.Path)
		Lock(path)
	}
	e.Path = path
	e.dirty = false
	e.lastBackup = time.Time{}
	e.settings().AddRecent(path)
	e.registerContext()
	// An annotated schematic and board are saved together.
	if p := e.Pair; p != nil {
		pp := p.Path
		if sib := siblingPath(path); sib != "" {
			pp = sib
		}
		return p.saveOne(pp)
	}
	return nil
}

// Save7 writes a copy of the drawing for EAGLE 7.x (WRITE 7), with its
// annotated schematic or board beside it under the same name. The
// drawing keeps its name and its modified state. A copy over the open
// drawing's own file asks first, with Eagle's words.
func (e *Editor) Save7(path string) error {
	e.settle()
	same := func(a, b string) bool { return a != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }
	sib := ""
	if e.Pair != nil {
		sib = siblingPath(path)
	}
	if same(path, e.Path) || sib != "" && same(sib, e.Pair.Path) {
		text := "Are you sure you want to save the EAGLE 7.x copy to the same file as the currently-open drawing? " +
			"The EAGLE 7.x formatting will be overwritten if you re-save the open drawing."
		if sib != "" {
			text = "Are you sure you want to save the EAGLE 7.x copies to the same files as the currently-open drawings? " +
				"The EAGLE 7.x formatting will be overwritten if you re-save the open drawings."
		}
		if e.ask(Question{Text: text, Options: []string{"Yes", "No"}, Enter: 0, Cancel: true}, 1) != 0 {
			return nil
		}
	}
	write := func(ed *Editor, p string) error {
		defer ed.mainFile()()
		return eagle.WriteFile7(p, ed.File.Eagle)
	}
	if err := write(e, path); err != nil {
		return err
	}
	if sib != "" {
		return write(e.Pair, sib)
	}
	return nil
}

// saveOne saves this drawing only.
func (e *Editor) saveOne(path string) error {
	rotateBackups(path, e.settings().BackupLevel)
	defer e.mainFile()()
	if e.dirty {
		e.syncFilterNote() // Eagle writes the partner only when it changed
	}
	if err := eagle.WriteFile(path, e.File.Eagle); err != nil {
		return err
	}
	os.Remove(backupPath(path, 0))
	e.Path = path
	e.dirty = false
	e.lastBackup = time.Time{}
	return nil
}

// msg reports a message to the user.
func (e *Editor) msg(format string, a ...any) { e.UI.Message(fmt.Sprintf(format, a...)) }

// --- Command registry -------------------------------------------------------

type factory func(e *Editor) Command

var registry = map[string]factory{}

func register(name string, f factory) { registry[name] = f }

// CommandNames lists all known commands.
func CommandNames() []string {
	var n []string
	for k := range registry {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// lookupCommand resolves a possibly abbreviated command name; an unknown
// one is Eagle's "Unknown command: FOO".
func lookupCommand(word string) (string, error) {
	k, err := command.Match(word, CommandNames())
	if err != nil && !strings.HasPrefix(err.Error(), "ambiguous") {
		return "", fmt.Errorf("Unknown command: %s", word)
	}
	return k, err
}

// clickless are the commands that take no mouse clicks.
var clickless = map[string]bool{
	"ASSIGN": true, "BOARD": true, "CLASS": true, "CLOSE": true, "CONNECT": true, "DESCRIPTION": true,
	"DISPLAY": true, "DRC": true, "EDIT": true, "EDITGROUP": true, "ERC": true, "ERRORS": true,
	"EXPORT": true, "FILTER": true, "GRID": true, "HELP": true, "LAYER": true, "MENU": true,
	"NEWGROUP": true, "OPEN": true, "PACKAGE": true, "PADARRAY": true, "PINARRAY": true, "PREFIX": true,
	"PRINT": true, "QUIT": true, "RATSNEST": true, "REDO": true, "REMOVE": true, "RENAME": true,
	"RUN": true, "SCRIPT": true, "SET": true, "SMDARRAY": true, "TECHNOLOGY": true, "UNDO": true,
	"UPDATE": true, "USE": true, "VARIANT": true, "WRITE": true,
}

// idleAfter are the commands that leave the editor idle when they end.
var idleAfter = map[string]bool{"SMDARRAY": true, "PADARRAY": true, "PINARRAY": true, "PREFIX": true}

// actsBare are the click-less commands that do their job when given
// without parameters (DRC opens its dialog; the others in clickless open
// theirs without a semicolon).
var actsBare = map[string]bool{
	"BOARD": true, "CLOSE": true, "DRC": true, "ERC": true, "QUIT": true, "RATSNEST": true, "REDO": true,
	"UNDO": true, "WRITE": true,
	// Eagle opens their dialogs at once.
	"SMDARRAY": true, "PADARRAY": true, "PINARRAY": true, "PREFIX": true,
}

// StartsCommand reports whether a line typed into the command line starts
// a new command although another one waits for clicks or parameters: its
// first word is a command ("CLASS 0" while NAME is active), other than
// those that leave the active command active (WINDOW, GRID, LAYER,
// DISPLAY).
func StartsCommand(line string) bool {
	words := strings.Fields(strings.TrimLeft(line, "; "))
	if len(words) == 0 {
		return false
	}
	name, err := lookupCommand(words[0])
	return err == nil && !transparent[name]
}

// EnterEnds reports whether Enter in the command line ends a typed
// statement, as in Eagle: a command that takes no clicks is complete with
// its parameters ("WRITE name", "GRID MM", "LAYER 97", and "ERC" or
// "WRITE" alone); one that takes clicks stays active for them ("MOVE",
// "CHANGE STYLE LONGDASH").
func EnterEnds(statement string) bool {
	words := strings.Fields(statement)
	if len(words) == 0 {
		return false
	}
	name, err := lookupCommand(words[0])
	if err != nil || !clickless[name] {
		return false
	}
	return len(words) > 1 || actsBare[name]
}

// --- Execution -------------------------------------------------------------

// Exec executes command text (as typed in the command line or read from a
// script). Errors stop execution of the remaining text.
func (e *Editor) Exec(src string) error {
	e.settle()
	toks, err := command.Lex(src)
	if err != nil {
		return err
	}
	e.execDepth++
	defer func() {
		if e.execDepth--; e.execDepth == 0 {
			e.flushPendingRats()
		}
	}()
	return e.execTokens(toks)
}

// flushPendingRats works out the airwires of the signals CHANGE left
// pending (ratsPending); the others keep theirs.
func (e *Editor) flushPendingRats() {
	if len(e.ratsPending) == 0 || e.File == nil || e.File.Drawing == nil || e.File.Drawing.Board == nil {
		e.ratsPending = nil
		return
	}
	b := e.File.Drawing.Board
	keep := map[*eagle.Signal][]eagle.Elem{}
	if b.Signals != nil {
		for _, s := range b.Signals.Signals {
			if !e.ratsPending[s] {
				keep[s] = nonAirwires(s.Items)
			}
		}
	}
	e.ratsPending = nil
	e.updateAirwiresOf(keep)
	e.rev++
}

func (e *Editor) execTokens(toks []command.Token) error {
	// EDIT .brd / .sch switches to the annotated partner; the rest of the
	// input goes to it, as in Eagle's editor windows.
	target := e
	// A line that begins with WINDOW zooms or pans while a command waits
	// for parameters (VALUE, NAME...): Eagle's command line, where the
	// command stays active ("WINDOW 4;" after VALUE); WINDOW is not taken
	// as a part's name.
	if len(toks) > 0 && toks[0].Kind == command.Word && e.active != nil && !e.newStmt &&
		e.suspended == nil && !transparent[e.activeName] {
		if name, err := lookupCommand(toks[0].Text); err == nil && name == "WINDOW" {
			e.newStmt = true
		}
	}
	for i, t := range toks {
		err := target.Feed(t)
		if errors.Is(err, errPaused) || target.pausing {
			// A ULP runs (a script's RUN): the rest waits for it
			// (ResumeScript), after what nested scripts left.
			target.pausing = false
			target.resume = append(target.resume, toks[i+1:]...)
			return errPaused
		}
		if err != nil {
			// The rest of the line is dropped: what comes next starts a
			// statement (a command's name typed after the error starts
			// that command, as in Eagle, instead of going to the active
			// one as a parameter).
			target.newStmt = true
			return err
		}
		if n := target.switchTo; n != nil {
			target.switchTo = nil
			target = n
		}
	}
	return nil
}

// errPaused stops a script while a ULP it ran is running.
var errPaused = errors.New("the script waits for the User Language Program")

// IsPaused reports whether an error only says that a script waits for a
// ULP (not an error to show).
func IsPaused(err error) bool { return errors.Is(err, errPaused) }

// ScriptPaused reports whether a script waits for a ULP to end.
func (e *Editor) ScriptPaused() bool { return len(e.resume) > 0 }

// ResumeScript goes on with the scripts a ULP paused.
func (e *Editor) ResumeScript() error {
	toks := e.resume
	e.resume = nil
	if len(toks) == 0 {
		return nil
	}
	e.scriptDepth++
	defer func() { e.scriptDepth-- }()
	err := e.execTokens(toks)
	if IsPaused(err) {
		return nil
	}
	return err
}

// Feed processes one token.
func (e *Editor) Feed(t command.Token) error {
	defer e.endOp()
	if e.aliasDef != nil {
		_, err := e.feedAlias(t)
		if t.Kind == command.Semi {
			e.newStmt = true
		}
		return err
	}
	switch t.Kind {
	case command.Semi:
		if e.newStmt && clickless[e.activeName] {
			// An empty statement after a command that takes no clicks
			// (";LABEL" from a palette button after "CLASS 0;"): it ended
			// already; ending it again would act as the bare command
			// (CLASS's dialog).
			return nil
		}
		e.newStmt = true
		if e.active != nil {
			err := e.active.End(e)
			if e.suspended != nil {
				// A transparent command ends: the interrupted one goes on.
				e.active, e.activeName, e.suspended = e.suspended, e.suspendedName, nil
			} else if transparent[e.activeName] {
				// With nothing to go back to, the editor is idle (Eagle:
				// after WINDOW (x y) (x y); a drag moves objects again).
				e.active, e.activeName = nil, ""
			} else if idleAfter[e.activeName] {
				// Done with its dialog: the editor is idle (Eagle: the idle
				// prompt after PREFIX's or an array command's dialog).
				e.active, e.activeName = nil, ""
			}
			return err
		}
		return nil
	case command.Coord:
		e.newStmt = false
		if e.active == nil {
			return errors.New("no command active for coordinate " + t.String())
		}
		return e.active.Click(e, e.toClick(t.Coord))
	}
	// Words and strings.
	if t.Kind == command.Word && (e.newStmt || e.active == nil) {
		if name, err := lookupCommand(t.Text); err == nil {
			e.newStmt = false
			if e.interrupt(name) {
				return nil
			}
			return e.start(name)
		} else if e.active == nil {
			return err
		}
	}
	e.newStmt = false
	if e.active == nil {
		return fmt.Errorf("no command active for %s", t)
	}
	if ok, err := e.feedAlias(t); ok || err != nil {
		return err
	}
	return e.feedParam(t)
}

// feedParam offers a word or string to the active command, or starts a new
// command if the active one does not take it.
func (e *Editor) feedParam(t command.Token) error {
	if t.Kind == command.Coord {
		return e.active.Click(e, e.toClick(t.Coord))
	}
	ok, err := e.active.Param(e, t)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	// Not a parameter: maybe the start of another command.
	if t.Kind == command.Word {
		if name, err := lookupCommand(t.Text); err == nil {
			if e.interrupt(name) {
				return nil
			}
			if err := e.active.End(e); err != nil {
				return err
			}
			return e.start(name)
		}
	}
	return fmt.Errorf("%s: unexpected parameter %s", e.activeName, t)
}

// onlyIn are commands that work in one kind of drawing only; Eagle says so
// as soon as one is given elsewhere ("The Pad command can only be used in
// a footprint!").
var onlyIn = map[string]string{
	"PAD": "footprint", "SMD": "footprint", "PADARRAY": "footprint", "SMDARRAY": "footprint",
	"PIN": "symbol", "PINARRAY": "symbol",
	"NET": "schematic", "BUS": "schematic", "INVOKE": "schematic", "PINBREAKOUT": "schematic",
	"PINTOBUS": "schematic", "MODULE": "schematic", "PORT": "schematic", "BOARD": "schematic",
	"SPLINE": "board", "ROUTE": "board", "VIA": "board", "SIGNAL": "board", "FANOUT": "board",
	"MEANDER": "board", "RATSNEST": "board", "AUTO": "board", "REROUTE": "board",
	"BREAKOUTSNG": "schematic", "BREAKOUTSEL": "schematic",
}

// usableHere reports whether a command of onlyIn can be used in this
// drawing, and Eagle's message if not.
func (e *Editor) usableHere(name string) error {
	where, ok := onlyIn[name]
	if !ok {
		return nil
	}
	switch where {
	case "footprint":
		ok = e.libPackage() != nil
	case "symbol":
		ok = e.libSymbol() != nil
	case "schematic":
		ok = e.Kind == Schematic
	case "board":
		ok = e.Kind == Board
	}
	if ok {
		return nil
	}
	return fmt.Errorf("The %s command can only be used in a %s!", name[:1]+strings.ToLower(name[1:]), where)
}

// start activates a command.
func (e *Editor) start(name string) error {
	if name == "BUSFROMSEL" {
		// A bus named after the group's nets, drawn with BUS.
		if e.Kind != Schematic {
			return errors.New("The Busfromsel command can only be used in a schematic!")
		}
		n, err := e.busFromSelection()
		if err != nil {
			return err
		}
		if err := e.start("BUS"); err != nil {
			return err
		}
		_, err = e.active.Param(e, command.Token{Kind: command.String, Text: n})
		return err
	}
	if err := e.usableHere(name); err != nil {
		return err
	}
	e.question = nil
	e.selected = nil
	if e.idleDrag == "" {
		e.pasted = false // a command ends what PASTE highlighted
	}
	if e.activeName == "SHOW" && name != "SHOW" {
		e.clearHighlight()
	}
	if c, ok := e.active.(Canceler); ok {
		c.Cancel(e)
	}
	e.resetContactRot(name)
	e.active = registry[name](e)
	e.activeName = name
	return nil
}

// Cancel aborts the active command's partial operation (Esc key).
func (e *Editor) Cancel() {
	if e.question != nil {
		e.question = nil // Esc answers the selection question
		return
	}
	e.selected = nil
	if c, ok := e.active.(Canceler); ok {
		c.Cancel(e)
	}
}

// Escape is the Esc key in a drawing, as in Eagle 9.6.1: it cancels what
// the active command has begun (a line started, an object attached, a
// selection question asked); with nothing begun, the command at its first
// prompt, it ends the command. (Eagle's help says Esc never ends the
// command; Eagle does end it.)
func (e *Editor) Escape() {
	if e.active == nil {
		e.Cancel()
		return
	}
	atFirst := func() bool {
		first := firstPrompt(e.activeName, e.Kind)
		return first != "" && !e.Attached() && strings.HasSuffix(e.rawPrompt(), first)
	}
	if e.question == nil && atFirst() {
		e.Stop()
		return
	}
	// A command without an entry in the first prompts (POLYGONIZE,
	// BREAKOUTBUS, ROUTEMULTI...) ends too when nothing is begun.
	if e.question == nil && firstPrompt(e.activeName, e.Kind) == "" && !e.Attached() {
		if b, ok := e.active.(interface{ busy() bool }); !ok || !b.busy() {
			e.Stop()
			return
		}
	}
	// A selection question is answered "cancel": the command goes on.
	e.Cancel()
}

// Stop cancels the active command altogether: no command is active then.
func (e *Editor) Stop() {
	e.Cancel()
	e.active, e.activeName = nil, ""
}

// RunScript executes a script file. Lines are executed as one text, so a
// command may continue on the next line until its semicolon.
func (e *Editor) RunScript(path string, read func(string) ([]byte, error)) error {
	b, err := read(path)
	if err != nil {
		return err
	}
	e.scriptDepth++
	defer func() { e.scriptDepth-- }()
	if err := e.Exec(string(b)); err != nil {
		if IsPaused(err) {
			return err
		}
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return nil
}

// --- Units and coordinates --------------------------------------------------

func defaultGrid(k DrawingKind) *eagle.Grid {
	g := eagle.NewGrid()
	g.Distance = eagle.Some(0.1)
	g.Unitdist = eagle.Some("inch")
	g.Unit = eagle.Some("inch")
	g.Altdistance = eagle.Some(0.01)
	g.Altunitdist = eagle.Some("inch")
	g.Altunit = eagle.Some("inch")
	if k == Board {
		g.Distance = eagle.Some(0.05)
		g.Altdistance = eagle.Some(0.025)
	}
	return g
}

// Grid returns the drawing's grid settings.
func (e *Editor) Grid() *eagle.Grid { return e.File.Drawing.Grid }

// Unit returns the current unit for numbers and coordinates.
func (e *Editor) Unit() string {
	u := e.Grid().Unit.Or("inch")
	if u == "inch" {
		return "in"
	}
	return u
}

// ToMM converts a number to millimeters in the current unit.
func (e *Editor) ToMM(n command.Number) float64 { return n.ToMM(e.Unit()) }

// GridStep returns the grid distance in millimeters (alternate grid when
// alt is set).
func (e *Editor) GridStep(alt bool) float64 {
	g := e.Grid()
	if alt {
		return g.Altdistance.Or(0.01) * command.UnitMM(g.Altunitdist.Or("inch"))
	}
	return g.Distance.Or(0.1) * command.UnitMM(g.Unitdist.Or("inch"))
}

// Snap rounds p to the grid.
func (e *Editor) Snap(p geom.Pt, alt bool) geom.Pt {
	s := e.GridStep(alt)
	if s <= 0 {
		return p
	}
	return geom.Pt{X: roundTo(p.X, s), Y: roundTo(p.Y, s)}
}

func roundTo(v, step float64) float64 {
	q := v / step
	if q < 0 {
		return -float64(int64(-q+0.5)) * step
	}
	return float64(int64(q+0.5)) * step
}

func (e *Editor) toClick(c command.CoordSpec) Click {
	cl := Click{Right: c.Right, Alt: c.Alt, Ctrl: c.Ctrl, Shift: c.Shift, Typed: true}
	if c.Cursor {
		cl.At = e.Cursor
		cl.Pos = cl.At
		return cl
	}
	x, y := e.ToMM(c.X), e.ToMM(c.Y)
	switch {
	case c.Polar:
		m := e.markOrOrigin()
		s, co := geom.SinCosDeg(c.Y.Value)
		cl.At = geom.Pt{X: m.X + x*co, Y: m.Y + x*s}
	case c.Relative:
		m := e.markOrOrigin()
		cl.At = geom.Pt{X: m.X + x, Y: m.Y + y}
	default:
		cl.At = geom.Pt{X: x, Y: y}
	}
	cl.Pos = cl.At
	return cl
}

func (e *Editor) markOrOrigin() geom.Pt {
	if e.Mark != nil {
		return *e.Mark
	}
	return geom.Pt{}
}

// MouseClick feeds a GUI mouse click. Placed coordinates snap to the grid;
// objects are picked at the mouse position.
func (e *Editor) MouseClick(at geom.Pt, right, alt, ctrl, shift bool) error {
	e.settle()
	defer func() {
		if e.execDepth == 0 {
			e.flushPendingRats()
		}
	}()
	defer e.endOp()
	// After an error the status line stays empty until the command ends or
	// its prompt changes (Eagle: INVOKE, GATESWAP and PINSWAP clicking on
	// after their errors).
	wasCleared, beforeName, beforePrompt := e.promptCleared, e.activeName, e.rawPrompt()
	e.promptCleared = false
	defer func() {
		if wasCleared && !e.promptCleared && e.activeName == beforeName && e.rawPrompt() == beforePrompt {
			e.promptCleared = true
		}
	}()
	// Automatic confirmation ends with the next interactive input.
	delete(e.settings().Options, "CONFIRM")
	if q := e.question; q != nil && q.idle && e.active == nil {
		// The idle click's question: right offers the next object, left
		// selects this one.
		if right {
			q.idx = (q.idx + 1) % len(q.cands)
			return nil
		}
		e.question = nil
		r := q.cands[q.idx].Ref
		if _, ok := r.Obj.(highlightedSet); ok {
			return nil // the pasted objects stay highlighted
		}
		e.selected = &r
		return nil
	}
	if e.active == nil && !right && !ctrl {
		// No command: Eagle's idle mouse. A press on an object grabs it for
		// a drag (a single click selects it, asking first which one when
		// several are in reach: MouseRelease); elsewhere a drag draws a
		// group rectangle.
		e.selected = nil
		e.idleCands = e.pickAll(at, e.idlePickable)
		e.idleDrag = "GROUP"
		if len(e.idleCands) > 0 {
			e.idleDrag = "MOVE"
		} else if e.settings().PrefInt("GroupDefault", 1) == 0 {
			// Settings > Misc > Group command default on, off: a press in
			// empty space defines no group.
			e.idleDrag = ""
			return nil
		}
		e.start(e.idleDrag)
		if g, ok := e.active.(*groupCmd); ok {
			g.idle = true
		}
	}
	if e.active == nil {
		return nil
	}
	if q := e.question; q != nil {
		// Answering the selection question: right offers the next object,
		// left takes this one (the question's click runs again with it).
		if right {
			q.idx = (q.idx + 1) % len(q.cands)
			return nil
		}
		e.question = nil
		f := q.cands[q.idx].Ref
		e.forced = &f
		defer func() { e.forced = nil }()
		return e.active.Click(e, q.click)
	}
	cl := Click{At: e.Snap(at, alt), Pos: at, Right: right, Alt: alt, Ctrl: ctrl, Shift: shift}
	e.askPick = !right && e.asks()
	err := e.active.Click(e, cl)
	e.askPick = false
	e.promptCleared = err != nil
	if m, ok := e.active.(*markCmd); ok && m.clicked {
		// MARK ends with its click: Eagle goes back to the command it
		// interrupted, or is idle.
		e.endTransparent()
	}
	if f, ok := e.active.(*frameCmd); ok && f.placed {
		// Eagle's FRAME ends with the frame drawn (the editor is idle), the
		// status line empty until the mouse moves.
		e.Stop()
		e.promptCleared = true
	}
	if n, ok := e.active.(*netCmd); ok && n.stop {
		e.Stop()
	}
	if p, ok := e.active.(*pasteCmd); ok && p.placed {
		// PASTE ends with its click, the status line empty until the mouse
		// moves.
		e.Stop()
		e.promptCleared = true
		e.pasted = true
	}
	if e.question != nil {
		e.question.click = cl
		return nil
	}
	return err
}

// MouseRelease ends a press that MouseClick began with no command active:
// after a drag (MouseDrag has moved the object or made the group) the
// editor is idle again; a single click on an object leaves it in place,
// one elsewhere starts GROUP's polygon, as in Eagle.
func (e *Editor) MouseRelease(dragged bool) {
	cmd, cands := e.idleDrag, e.idleCands
	e.idleDrag, e.idleCands = "", nil
	switch {
	case cmd == "":
	case dragged || cmd == "MOVE":
		if e.activeName == cmd {
			e.Stop()
		}
	}
	if cmd == "MOVE" && !dragged {
		// A click: the object is selected; with several in reach Eagle
		// asks which.
		if e.pasted && e.anyInGroup(cands) {
			// Among what PASTE placed: "highlighted object" first.
			cands = append([]Hit{{Ref: Ref{Obj: highlightedSet{}}}}, cands...)
		}
		if len(cands) > 1 {
			e.question = &pickQuestion{cands: cands, idle: true}
		} else if len(cands) == 1 {
			r := cands[0].Ref
			e.selected = &r
		}
	}
}

// idlePickable are the objects an idle click can take (not airwires,
// nothing hidden).
func (e *Editor) idlePickable(r Ref) bool {
	if w, isWire := r.Obj.(*eagle.Wire); isWire && w.Layer == 19 {
		return false
	}
	return e.refVisible(r)
}

// Selected is the object an idle click selected, if any.
func (e *Editor) Selected() (Ref, bool) {
	if e.selected == nil {
		return Ref{}, false
	}
	return *e.selected, true
}

// Candidates are the objects within reach of p, in the order Eagle's
// selection question offers them (a context menu's Next).
func (e *Editor) Candidates(p geom.Pt) []Hit { return e.pickAll(p, nil) }

// WithPick runs f with picks taking r where it is within reach (a context
// menu entry for the object Next chose).
func (e *Editor) WithPick(r Ref, f func() error) error {
	e.forced = &r
	defer func() { e.forced = nil }()
	return f()
}

// coord converts millimeters to a file coordinate.
func coord(v float64) eagle.Coord { return eagle.FromMM(v) }

func pt(x, y eagle.Coord) geom.Pt { return geom.Pt{X: x.MM(), Y: y.MM()} }

// upper is strings.ToUpper.
func upper(s string) string { return strings.ToUpper(s) }

// Interactive reports whether the current command was typed (not run from
// a script).
func (e *Editor) Interactive() bool { return e.scriptDepth == 0 }

// transparent commands can be given while another command is active, which
// goes on afterwards (LAYER while routing changes the layer and the route
// goes on; zooming with the toolbar keeps MOVE or MIRROR active, as in
// Eagle).
var transparent = map[string]bool{"LAYER": true, "GRID": true, "WINDOW": true, "DISPLAY": true, "MARK": true}

// endTransparent ends the active (transparent) command as its semicolon
// does: the interrupted command goes on, or the editor is idle.
func (e *Editor) endTransparent() {
	e.active.End(e)
	if e.suspended != nil {
		e.active, e.activeName, e.suspended = e.suspended, e.suspendedName, nil
		return
	}
	e.active, e.activeName = nil, ""
}

// busier is implemented by commands that can be in the middle of an
// operation.
type busier interface{ busy() bool }

// interrupt starts a transparent command on top of the active one, which
// goes on when it ends.
func (e *Editor) interrupt(name string) bool {
	// A command that took no clicks (UNDO, a finished SET) is over: there
	// is nothing to go back to.
	if e.active == nil || !transparent[name] || transparent[e.activeName] || e.suspended != nil || clickless[e.activeName] {
		return false
	}
	e.suspended, e.suspendedName = e.active, e.activeName
	e.active, e.activeName = registry[name](e), name
	return true
}

// registerContext tells the scene builder the drawing's name and last save
// time, for the text variables >DRAWING_NAME and >LAST_DATE_TIME.
func (e *Editor) registerContext() {
	if e.File == nil || e.File.Eagle == nil {
		return
	}
	c := scene.Context{Module: e.hier.module}
	if e.Path != "" {
		base := filepath.Base(e.Path)
		c.Name = strings.TrimSuffix(base, filepath.Ext(base))
		if st, err := os.Stat(e.Path); err == nil {
			c.Modified = st.ModTime()
		}
	}
	scene.SetContext(e.File.Eagle, c)
}

// SetDrill sets the drill of new vias, as CHANGE DRILL does (the parameter
// toolbar's Drill).
func (e *Editor) SetDrill(c eagle.Coord) {
	e.Params.Drill = c
	e.Params.drillSet = true
}

// UnitLength writes a length in the grid's unit, as Eagle's parameter
// toolbar shows it ("0.006" with an inch grid).
func (e *Editor) UnitLength(c eagle.Coord) string { return FormatLength(c.MM(), e.Unit()) }

// UnitLengths writes lengths given in mm in the grid's unit: Eagle's lists
// of sizes and widths are the same lengths in every unit, shown in the
// grid's (TextSizesMM: 0.07 inch, 70 mil, 1.778 mm, 1778 mic).
func (e *Editor) UnitLengths(mms []float64) []string {
	out := make([]string, len(mms))
	for i, v := range mms {
		out[i] = FormatLength(v, e.Unit())
	}
	return out
}

// FormatLength writes mm in unit, rounded as Eagle shows lengths: to 4
// decimals in mm, 1 in mic, 5 in mil and 8 in inch, trailing zeros
// dropped (0.15 mm: 0.00590551 inch, 5.90551 mil; 1 mm: 39.37008 mil).
func FormatLength(mm float64, unit string) string {
	dec := 4
	switch unit {
	case "mic":
		dec = 1
	case "mil":
		dec = 5
	case "in", "inch":
		dec = 8
	}
	s := strconv.FormatFloat(mm*unitPerMM(unit), 'f', dec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

// The lengths Eagle offers for text sizes and widths, in the parameter
// toolbar and Properties alike, in mm (shown in the grid's unit:
// UnitLengths). Eagle 9.6.1 on boards in mm, inch, mil and mic grids.
var (
	TextSizesMM = []float64{0.254, 0.3048, 0.4064, 0.6096, 0.8128, 1.016, 1.27, 1.4224, 1.6764, 1.778,
		1.9304, 2.1844, 2.54, 3.81, 5.08, 6.4516}
	WidthsMM = []float64{0.0762, 0.1016, 0.127, 0.15, 0.1524, 0.2, 0.2032, 0.254, 0.3048, 0.4064, 0.508,
		0.6096, 0.8128, 1.016, 1.27, 2.54}
)

// ParseUnitLength reads a length typed in the parameter toolbar: a number
// in the grid's unit, or one with its own unit ("0.5mm").
func (e *Editor) ParseUnitLength(s string) (eagle.Coord, error) {
	s = strings.TrimSpace(s)
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return eagle.FromMM(v / unitPerMM(e.Unit())), nil
	}
	return e.parseLength(s)
}

func unitPerMM(unit string) float64 {
	switch unit {
	case "mic":
		return 1000
	case "mil":
		return 1 / 0.0254
	case "in", "inch":
		return 1 / 25.4
	}
	return 1
}

// DropScript forgets the scripts a ULP paused (it failed or was stopped).
func (e *Editor) DropScript() { e.resume = nil }

// sortAllConnects orders every device's connects by gate and pin in an
// edited library: Eagle writes a library it changed so, even devices not
// touched (a library written in another order keeps it only while nothing
// in it is changed; tools/parity synth-lbr-synth-edit).
func (e *Editor) sortAllConnects() {
	if e.Kind != Library || e.File.Drawing.Library == nil || e.File.Drawing.Library.Devicesets == nil {
		return
	}
	for _, ds := range e.File.Drawing.Library.Devicesets.Devicesets {
		if ds.Devices == nil {
			continue
		}
		for _, d := range ds.Devices.Devices {
			sortConnects(d)
		}
	}
}
