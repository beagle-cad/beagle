package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
)

func init() {
	register("GRID", func(e *Editor) Command { return &gridCmd{} })
	register("LAYER", func(e *Editor) Command { return &layerCmd{} })
	register("DISPLAY", func(e *Editor) Command { return &displayCmd{} })
	register("MARK", func(e *Editor) Command { return &markCmd{} })
	register("UNDO", func(e *Editor) Command { return &undoCmd{redo: false} })
	register("REDO", func(e *Editor) Command { return &undoCmd{redo: true} })
	register("WRITE", func(e *Editor) Command { return &writeCmd{} })
	register("SCRIPT", func(e *Editor) Command { return &scriptCmd{} })
	register("WINDOW", func(e *Editor) Command { return &windowCmd{} })
	register("EDIT", func(e *Editor) Command { return &editCmd{} })
	register("RUN", func(e *Editor) Command { return &runCmd{} })
}

// --- GRID -------------------------------------------------------------------

type gridCmd struct {
	alt     bool
	unit    string // unit of the last unit keyword, for following numbers
	nums    int
	touched bool
}

var gridKeywords = []string{"ON", "OFF", "DOTS", "LINES", "MIC", "MM", "MIL", "INCH", "FINEST", "LAST", "DEFAULT", "ALT"}

func (c *gridCmd) Param(e *Editor, t command.Token) (bool, error) {
	g := e.Grid()
	if t.Kind == command.Word && command.IsNumber(t.Text) {
		n, err := command.ParseNumber(t.Text)
		if err != nil {
			return false, err
		}
		c.save(e)
		unit := n.Unit
		if unit == "" {
			unit = c.unit
		}
		if unit == "" {
			if c.alt {
				unit = g.Altunitdist.Or("inch")
			} else {
				unit = g.Unitdist.Or("inch")
			}
		}
		if unit == "in" {
			unit = "inch"
		}
		if c.nums == 0 {
			if c.alt {
				g.Altdistance = eagle.Some(n.Value)
				g.Altunitdist = eagle.Some(unit)
			} else {
				g.Distance = eagle.Some(n.Value)
				g.Unitdist = eagle.Some(unit)
			}
		} else if !c.alt {
			g.Multiple = int(n.Value)
		}
		c.nums++
		c.touched = true
		return true, nil
	}
	if t.Kind != command.Word {
		return false, nil
	}
	k, err := command.Match(t.Text, gridKeywords)
	if err != nil {
		return false, nil
	}
	c.save(e)
	c.touched = true
	switch k {
	case "ON":
		g.Display = true
	case "OFF":
		g.Display = false
	case "DOTS":
		g.Style = "dots"
	case "LINES":
		g.Style = "lines"
	case "MIC", "MM", "MIL", "INCH":
		u := strings.ToLower(k)
		c.unit = u
		c.nums = 0
		if c.alt {
			g.Altunit = eagle.Some(u)
		} else {
			g.Unit = eagle.Some(u)
		}
	case "FINEST":
		g.Distance = eagle.Some(0.000003125)
		g.Unitdist = eagle.Some("mm")
	case "LAST":
		if e.gridLast != nil {
			cur := *g
			*g = *e.gridLast
			e.gridLast = &cur
		}
	case "DEFAULT":
		*g = *defaultGrid(e.Kind)
		if e.Kind == Board {
			// GRID DEFAULT in a board is 50 mil, alt 5 mil (Eagle 9.6.1),
			// not the 0.05 inch / 0.025 inch of a new board.
			g.Distance, g.Unitdist, g.Unit = eagle.Some(50.0), eagle.Some("mil"), eagle.Some("mil")
			g.Altdistance, g.Altunitdist, g.Altunit = eagle.Some(5.0), eagle.Some("mil"), eagle.Some("mil")
		}
	case "ALT":
		c.alt = true
		c.unit = ""
		c.nums = 0
	}
	return true, nil
}

// save remembers the grid before the first change, for GRID LAST.
func (c *gridCmd) save(e *Editor) {
	if !c.touched {
		g := *e.Grid()
		e.gridLast = &g
	}
}

func (c *gridCmd) Click(e *Editor, cl Click) error { return nil }

func (c *gridCmd) End(e *Editor) error {
	if !c.touched {
		// GRID; without options toggles the grid display (typed without
		// the semicolon it opens the Grid dialog: drawingTab.commandLine).
		g := e.Grid()
		g.Display = !g.Display
	}
	*c = gridCmd{}
	return nil
}

// --- LAYER ------------------------------------------------------------------

type layerCmd struct {
	pending []command.Token
}

func (c *layerCmd) Param(e *Editor, t command.Token) (bool, error) {
	c.pending = append(c.pending, t)
	return true, nil
}

func (c *layerCmd) Click(e *Editor, cl Click) error { return nil }

func (c *layerCmd) End(e *Editor) error {
	defer func() { c.pending = nil }()
	p := c.pending
	switch {
	case len(p) == 1:
		s := p[0].Text
		if strings.HasPrefix(s, "-") {
			n, err := strconv.Atoi(s[1:])
			if err != nil {
				return fmt.Errorf("LAYER: bad layer %q", s)
			}
			return e.deleteLayer(n)
		}
		n, err := e.resolveLayer(s)
		if err != nil {
			return err
		}
		if e.File.Drawing.Layers != nil && e.layerByNumber(n) == nil {
			// Eagle 9.6.1's error for a number not defined.
			return fmt.Errorf("Unknown layer: %d", n)
		}
		e.Layer = n
		// Selecting a hidden layer displays it.
		if l := e.layerByNumber(n); l != nil && !l.Visible {
			l.Visible = true
			e.modified()
		}
	case len(p) == 2:
		n, err := strconv.Atoi(p[0].Text)
		if err != nil {
			return fmt.Errorf("LAYER: bad layer number %q", p[0].Text)
		}
		e.defineLayer(n, p[1].Text)
	}
	return nil
}

// resolveLayer turns a layer name (possibly abbreviated) or number into a
// layer number.
func (e *Editor) resolveLayer(s string) (int, error) {
	if n, err := strconv.Atoi(s); err == nil {
		return n, nil
	}
	ls := e.File.Drawing.Layers
	if ls == nil {
		return 0, fmt.Errorf("unknown layer %q", s)
	}
	var names []string
	byName := map[string]int{}
	for _, l := range ls.Layers {
		names = append(names, l.Name)
		byName[upper(l.Name)] = l.Number
	}
	k, err := command.Match(s, names)
	if err != nil {
		return 0, fmt.Errorf("unknown layer %q", s)
	}
	return byName[upper(k)], nil
}

func (e *Editor) layerByNumber(n int) *eagle.Layer {
	ls := e.File.Drawing.Layers
	if ls == nil {
		return nil
	}
	for _, l := range ls.Layers {
		if l.Number == n {
			return l
		}
	}
	return nil
}

func (e *Editor) defineLayer(n int, name string) {
	e.Change()
	if l := e.layerByNumber(n); l != nil {
		l.Name = name
		return
	}
	l := eagle.NewLayer()
	l.Number, l.Name, l.Color, l.Fill, l.Visible, l.Active = n, name, 7, 1, true, true
	ls := e.File.Drawing.Layers
	if ls == nil {
		ls = eagle.NewLayers()
		e.File.Drawing.Layers = ls
	}
	i := 0
	for i < len(ls.Layers) && ls.Layers[i].Number < n {
		i++
	}
	ls.Layers = append(ls.Layers[:i], append([]*eagle.Layer{l}, ls.Layers[i:]...)...)
}

func (e *Editor) deleteLayer(n int) error {
	ls := e.File.Drawing.Layers
	if ls == nil || n < 100 {
		return fmt.Errorf("LAYER: only user layers (>= 100) can be deleted")
	}
	for i, l := range ls.Layers {
		if l.Number == n {
			e.Change()
			ls.Layers = append(ls.Layers[:i], ls.Layers[i+1:]...)
			return nil
		}
	}
	return nil
}

// --- DISPLAY ----------------------------------------------------------------

type displayCmd struct {
	any bool // a parameter was given
}

// LayersUI is implemented by UIs with the Visible Layers dialog, which
// DISPLAY without parameters opens.
type LayersUI interface {
	ShowLayers(e *Editor)
}

func (c *displayCmd) Param(e *Editor, t command.Token) (bool, error) {
	ls := e.File.Drawing.Layers
	if ls == nil || t.Kind == command.Coord {
		return false, nil
	}
	c.any = true
	set := func(n int, v bool) {
		for _, l := range ls.Layers {
			if l.Number == n {
				l.Visible = v
			}
		}
	}
	s := t.Text
	switch upper(s) {
	case "ALL", "NONE":
		// Only the layers this editor uses (active="yes"): a schematic's
		// board layers and a two-layer board's inner ones stay as they
		// are (tools/parity synth-display-sch, synth-group-ops).
		for _, l := range ls.Layers {
			if l.Active {
				l.Visible = upper(s) == "ALL"
			}
		}
		e.modified()
		return true, nil
	case "LAST", "?", "??":
		return true, nil
	}
	hide := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	n, err := e.resolveLayer(s)
	if err != nil {
		return false, nil
	}
	set(n, !hide)
	e.modified()
	return true, nil
}

func (c *displayCmd) Click(e *Editor, cl Click) error { return nil }
func (c *displayCmd) End(e *Editor) error {
	if !c.any && e.Interactive() {
		if u, ok := e.UI.(LayersUI); ok {
			u.ShowLayers(e)
		}
	}
	c.any = false
	return nil
}

// --- MARK -------------------------------------------------------------------

type markCmd struct{ clicked bool }

func (c *markCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }

func (c *markCmd) Click(e *Editor, cl Click) error {
	p := cl.At
	e.Mark = &p
	c.clicked = true
	return nil
}

func (c *markCmd) End(e *Editor) error {
	if !c.clicked {
		e.Mark = nil // MARK; removes the mark
	}
	c.clicked = false
	return nil
}

// --- UNDO / REDO --------------------------------------------------------------

type undoCmd struct{ redo bool }

func (c *undoCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }
func (c *undoCmd) Click(e *Editor, cl Click) error                { return nil }
func (c *undoCmd) End(e *Editor) error {
	if c.redo {
		e.Redo()
	} else {
		e.Undo()
	}
	return nil
}

// --- WRITE ------------------------------------------------------------------

type writeCmd struct {
	name  string
	dbl   bool // WRITE DBL: a design block
	seven bool // WRITE 7: a copy for EAGLE 7.x
}

func (c *writeCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord {
		return false, nil
	}
	if t.Kind == command.Word && c.name == "" && !c.dbl && strings.EqualFold(t.Text, "DBL") {
		c.dbl = true
		return true, nil
	}
	if t.Kind == command.Word && c.name == "" && !c.dbl && !c.seven && t.Text == "7" {
		c.seven = true
		return true, nil
	}
	c.name = t.Text
	return true, nil
}
func (c *writeCmd) Click(e *Editor, cl Click) error { return nil }
func (c *writeCmd) End(e *Editor) error {
	if e.Block != nil && !c.dbl {
		// A design block's editor saves the block.
		name := strings.TrimPrefix(c.name, "@")
		*c = writeCmd{}
		if name == "" {
			if u, ok := e.UI.(DesignBlockSaver); ok {
				u.SaveDesignBlockAs(e)
				return nil
			}
		}
		return e.SaveBlock(name)
	}
	if c.dbl {
		name := c.name
		*c = writeCmd{}
		if name == "" {
			if u, ok := e.UI.(DesignBlockUI); ok {
				u.GenerateDesignBlock(e)
				return nil
			}
			return errors.New("WRITE DBL: give the design block's name")
		}
		_, err := e.WriteDesignBlock(name, "", nil)
		return err
	}
	if c.seven {
		name := c.name
		*c = writeCmd{}
		if strings.HasPrefix(name, "@") {
			return errors.New("WRITE 7: @name is not supported when saving for EAGLE 7.x")
		}
		if name == "" {
			u, ok := e.UI.(SavePathUI)
			if !ok {
				return errors.New("WRITE 7: give the file's name")
			}
			p, ok := u.AskSavePath(e)
			if !ok {
				return nil
			}
			name = p
		}
		if !filepath.IsAbs(name) && e.Path != "" {
			name = filepath.Join(filepath.Dir(e.Path), name)
		}
		if filepath.Ext(name) == "" {
			name += filepath.Ext(e.Path)
		}
		return e.Save7(name)
	}
	name := strings.TrimPrefix(c.name, "@")
	c.name = ""
	if name != "" && !filepath.IsAbs(name) && e.Path != "" {
		name = filepath.Join(filepath.Dir(e.Path), name)
	}
	if name != "" && filepath.Ext(name) == "" {
		name += filepath.Ext(e.Path)
	}
	return e.Save(name)
}

// --- SCRIPT -----------------------------------------------------------------

type scriptCmd struct{ name string }

func (c *scriptCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord {
		return false, nil
	}
	c.name = t.Text
	return true, nil
}
func (c *scriptCmd) Click(e *Editor, cl Click) error { return nil }
func (c *scriptCmd) End(e *Editor) error {
	name := c.name
	c.name = ""
	if name == "" {
		return nil
	}
	if filepath.Ext(name) == "" {
		name += ".scr"
	}
	if !filepath.IsAbs(name) && e.Path != "" {
		if _, err := os.Stat(name); err != nil {
			name = filepath.Join(filepath.Dir(e.Path), name)
		}
	}
	if _, err := os.Stat(name); err == nil {
		SharedSettings.AddRecentScript(name)
	}
	// The script runs as a nested command sequence.
	saved, savedName := e.active, e.activeName
	err := e.RunScript(name, os.ReadFile)
	if e.active == nil {
		e.active, e.activeName = saved, savedName
	}
	e.newStmt = true
	return err
}

// --- WINDOW -----------------------------------------------------------------

type windowCmd struct {
	args   []float64
	word   string
	clicks int
}

func (c *windowCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word {
		if command.IsNumber(t.Text) {
			n, _ := command.ParseNumber(t.Text)
			c.args = append(c.args, n.Value)
			return true, nil
		}
		if k, err := command.Match(t.Text, []string{"FIT", "LAST", "FLIP"}); err == nil {
			c.word = k
			return true, nil
		}
	}
	return false, nil
}
func (c *windowCmd) Click(e *Editor, cl Click) error {
	c.args = append(c.args, cl.At.X, cl.At.Y)
	c.clicks++
	return nil
}
func (c *windowCmd) End(e *Editor) error {
	e.UI.Window(c.word, c.args)
	*c = windowCmd{}
	return nil
}

// Drag is WINDOW's left drag (Eagle's View > Zoom select): the rectangle
// is the new view, and WINDOW ends.
func (c *windowCmd) Drag(e *Editor, from, to Click) error {
	c.args = []float64{from.Pos.X, from.Pos.Y, to.Pos.X, to.Pos.Y}
	c.word = ""
	e.endTransparent()
	return nil
}

func (c *windowCmd) dragsRect() bool { return c.clicks <= 1 }

// StatusPrompt is Eagle's for WINDOW waiting for the mouse: a drag or two
// corners, then GO.
func (c *windowCmd) StatusPrompt(e *Editor) string {
	switch c.clicks {
	case 0:
		return "Left-click & drag to define new window"
	case 1:
		return "Left-click to define opposite corner of new window or click GO to center on selected point"
	}
	return "Click GO to show new window"
}

// --- EDIT -------------------------------------------------------------------

type editCmd struct{ name, to string }

func (c *editCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord {
		return false, nil
	}
	if c.name != "" && isSheetSpec(c.name) && isSheetSpec(t.Text) {
		c.to = t.Text
		return true, nil
	}
	c.name = t.Text
	return true, nil
}
func (c *editCmd) Click(e *Editor, cl Click) error { return nil }
func (c *editCmd) End(e *Editor) error {
	name, to := c.name, c.to
	c.name, c.to = "", ""
	if name == "" {
		return nil
	}
	if ok, err := e.editHier(name, to); ok {
		return err
	}
	if to != "" && e.Kind == Schematic {
		return e.moveSheet(name, to)
	}
	low := strings.ToLower(name)
	switch {
	case e.Kind == Schematic && strings.HasPrefix(low, ".s"):
		n, err := strconv.Atoi(low[2:])
		if err != nil {
			return fmt.Errorf("EDIT: bad sheet %q", name)
		}
		return e.editSheet(n - 1)
	case e.Kind == Library:
		ext := strings.ToLower(filepath.Ext(name))
		base := strings.TrimSuffix(name, filepath.Ext(name))
		switch ext {
		case ".pac", ".fpt":
			return e.editLibObject("package", base)
		case ".sym":
			return e.editLibObject("symbol", base)
		case ".dev":
			return e.editLibObject("deviceset", base)
		}
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".dbl":
		path, err := e.blockPath(name)
		if err != nil {
			return fmt.Errorf("EDIT: %v", err)
		}
		if u, ok := e.UI.(DesignBlockEditor); ok {
			return u.EditDesignBlock(e, path)
		}
		return fmt.Errorf("EDIT %s: design blocks are edited in the user interface", name)
	case ".brd", ".sch", ".lbr":
		if p := e.Pair; p != nil && strings.EqualFold(filepath.Ext(p.Path), filepath.Ext(name)) {
			e.switchTo = p
			if a, ok := e.UI.(Application); ok {
				if s, ok := a.(interface{ ShowEditor(*Editor) }); ok {
					s.ShowEditor(p)
				}
			}
			return nil
		}
		a, err := e.app()
		if err != nil {
			return err
		}
		if !filepath.IsAbs(name) && e.Path != "" {
			name = filepath.Join(filepath.Dir(e.Path), name)
		}
		return a.OpenDrawing(name)
	}
	return fmt.Errorf("EDIT %s: unknown drawing type", name)
}

// editSheet switches to a sheet, creating it when it is the next one.
func (e *Editor) editSheet(n int) error {
	s := e.File.Drawing.Schematic
	if s.Sheets == nil {
		s.Sheets = eagle.NewSheets()
	}
	if n == len(s.Sheets.Sheets) {
		e.Change()
		sh := eagle.NewSheet()
		sh.Plain = eagle.NewPlain()
		sh.Instances = eagle.NewInstances()
		sh.Busses = eagle.NewBusses()
		sh.Nets = eagle.NewNets()
		s.Sheets.Sheets = append(s.Sheets.Sheets, sh)
	}
	if n < 0 || n >= len(s.Sheets.Sheets) {
		return fmt.Errorf("EDIT: no sheet %d", n+1)
	}
	e.Sheet = n
	return nil
}

// editLibObject selects (creating if needed) a package, symbol or
// deviceset for editing.
func (e *Editor) editLibObject(kind, name string) error {
	name = strings.ToUpper(name) // library object names are upper case
	l := e.library()
	switch kind {
	case "package":
		if l.Packages == nil {
			l.Packages = eagle.NewPackages()
		}
		found := false
		for _, p := range l.Packages.Packages {
			found = found || strings.EqualFold(p.Name, name)
		}
		if !found {
			e.Change()
			p := eagle.NewPackage()
			p.Name = name
			l.Packages.Packages = append(l.Packages.Packages, p)
		}
	case "symbol":
		if l.Symbols == nil {
			l.Symbols = eagle.NewSymbols()
		}
		found := false
		for _, s := range l.Symbols.Symbols {
			found = found || strings.EqualFold(s.Name, name)
		}
		if !found {
			e.Change()
			s := eagle.NewSymbol()
			s.Name = name
			l.Symbols.Symbols = append(l.Symbols.Symbols, s)
		}
	case "deviceset":
		if l.Devicesets == nil {
			l.Devicesets = eagle.NewDevicesets()
		}
		found := false
		for _, d := range l.Devicesets.Devicesets {
			found = found || strings.EqualFold(d.Name, name)
		}
		if !found {
			e.Change()
			d := eagle.NewDeviceset()
			d.Name = name
			d.Gates = eagle.NewGates()
			d.Devices = eagle.NewDevices()
			l.Devicesets.Devicesets = append(l.Devicesets.Devicesets, d)
		}
	}
	changed := e.LibKind != kind
	e.LibKind, e.LibObject = kind, name
	e.dev = deviceState{}
	if changed {
		// Each mode starts on its usual layer: Symbols, or tPlace.
		switch kind {
		case "symbol":
			e.Layer = 94
		case "package":
			e.Layer = 21
		}
		// The startup script runs again when the library editor changes mode.
		return e.RunStartup()
	}
	return nil
}

// --- RUN --------------------------------------------------------------------

type runCmd struct{ args []string }

func (c *runCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord {
		return false, nil
	}
	c.args = append(c.args, t.Text)
	return true, nil
}
func (c *runCmd) Click(e *Editor, cl Click) error { return nil }
func (c *runCmd) End(e *Editor) error {
	a := c.args
	c.args = nil
	p, rest, err := e.ulpFile(a)
	if err != nil {
		return err
	}
	SharedSettings.AddRecentULP(p)
	if r, ok := e.UI.(ULPRunner); ok {
		// The user interface runs it (dialogs, a goroutine of its own);
		// a script goes on when it ends (ResumeScript).
		if err := r.RunULP(e, p, rest); err != nil {
			return err
		}
		if !e.Interactive() {
			e.pausing = true
		}
		return nil
	}
	return e.runULP(p, rest)
}
