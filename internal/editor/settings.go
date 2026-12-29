package editor

import (
	"encoding/json"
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
	"beagle/internal/printing"
)

// Settings are the user settings shared by all editors: key assignments,
// parameter aliases and backup options.
type Settings struct {
	// Assign maps a normalized key ("F7", "A+F7", "CA+R") to the command
	// text it executes.
	Assign map[string]string
	// Aliases maps a command (GRID, DISPLAY, WINDOW) to its parameter
	// aliases, keyed by upper-case name.
	Aliases map[string]map[string]string
	// AliasKinds is the kind of editor each alias belongs to (command,
	// name: "Brd", "Sch" or "Lbr"), as Eagle keeps its aliases
	// ("Brd.CommandPopup.Display.1"); one not listed is every editor's.
	AliasKinds map[string]map[string]string `json:",omitempty"`
	// BackupLevel is the number of backup copies WRITE keeps (.b#1...).
	BackupLevel int
	// AutoBackup is the interval of safety backups of modified drawings.
	AutoBackup time.Duration
	// LibraryPath lists the directories searched for libraries.
	LibraryPath []string
	// ScriptPath, CamPath, DruPath, UlpPath and ProjectPath list the
	// directories shown in the control panel.
	ScriptPath  []string
	CamPath     []string
	DruPath     []string
	UlpPath     []string
	ProjectPath []string
	// DblPath lists the design block directories (WRITE DBL writes to the
	// first).
	DblPath []string `json:",omitempty"`
	// Used lists the libraries marked with USE (paths or URNs).
	Used []string
	// UsedExplicit is set once USE has chosen libraries; until then all
	// libraries in the library path are in use (Eagle's default).
	UsedExplicit bool `json:",omitempty"`
	// Options holds SET parameters by upper-case name.
	Options map[string]string
	// Prefs holds the settings of the SET dialog that have no SET
	// parameter, by the name Eagle's settings file gives them (without
	// "Option."): "LiveDrc", "HighlightValue", "Palette.0.0"...
	Prefs map[string]string `json:",omitempty"`
	// Menus holds the MENU definitions by editor label (SCH, BRD...).
	Menus map[string][]MenuItem
	// Context holds SET CONTEXT menu entries: object type, then menu text
	// to commands.
	Context map[string]map[string]string
	// DrillSymbolDiameter (mm) and DrillSymbols (drill diameters in mm; the
	// diameter at index i gets symbol i+1) set the drill symbols of CAM
	// output on the Drills and Holes layers.
	DrillSymbolDiameter float64
	DrillSymbols        []float64
	// Print is the print setup (PRINT's dialog stores it; options given on
	// the command line last only for the session, in print).
	Print printing.Options
	print *printing.Options
	// UI holds the User interface dialog's options.
	UI UIOptions
	// SaveProject saves the open drawings and windows of a project when
	// the program ends (Backup dialog), restored when it is opened.
	SaveProject bool
	// Recent lists the drawings opened or saved lately, newest first.
	Recent []string
	// RecentProjects lists the projects opened lately, newest first
	// (the Control Panel's File > Open recent projects).
	RecentProjects []string `json:",omitempty"`
	// RecentScripts and RecentULPs list the script files and User
	// Language Programs run lately, newest first (Eagle's Execute script
	// and Run ULP buttons' lists).
	RecentScripts []string `json:",omitempty"`
	RecentULPs    []string `json:",omitempty"`
	// Window is the one position and size older settings files hold for
	// every window; read where Windows has none for a kind.
	Window struct{ X, Y, W, H int }
	// Windows are the windows' positions and sizes when last used, by
	// kind, as Eagle keeps them (Window.Epf.Position, Window.Brd.Position,
	// ...): "cp" the Control Panel, "sch", "brd", "lbr", "txt", "cam",
	// "help".
	Windows map[string]Geometry `json:",omitempty"`
	// Dialogs are the sizes the user gave dialogs, by dialog, as Eagle
	// keeps them (Dialog.Settings.Size, Dialog.Add.Sch.Size, ...): the
	// inside of the window, in pixels.
	Dialogs map[string]Size `json:",omitempty"`
}

// Size is a dialog's width and height.
type Size struct{ W, H int }

// SetDialog keeps the size the user gave a dialog.
func (s *Settings) SetDialog(name string, z Size) {
	if s.Dialogs == nil {
		s.Dialogs = map[string]Size{}
	}
	s.Dialogs[name] = z
}

// Geometry is a window's position and size on the desktop.
type Geometry struct{ X, Y, W, H int }

// SetWindow keeps a window kind's position and size.
func (s *Settings) SetWindow(kind string, g Geometry) {
	if s.Windows == nil {
		s.Windows = map[string]Geometry{}
	}
	s.Windows[kind] = g
}

// UIOptions are the editor windows' controls and appearance.
type UIOptions struct {
	// Controls shown in editor windows.
	Menu, ActionToolbar, ParamToolbar, CommandButtons, CommandTexts, SheetThumbnails bool
	// Backgrounds ("black", "white" or "colored") and cursors ("small" or
	// "large", a crosshair over the whole canvas) of board (layout) and
	// schematic editors; package and symbol editors follow them.
	BoardBackground, SchematicBackground string
	BoardCursor, SchematicCursor         string
	BubbleHelp                           bool // tooltips on buttons
	UserGuidance                         bool // a hint about the active command in the status bar
	// WheelZoom is the zoom factor per mouse wheel step (0: no wheel zoom;
	// negative: the other direction).
	WheelZoom float64
	// VerticalText is the reading direction ("up" or "down") of vertical
	// texts in new drawings.
	VerticalText string
	// Panels are the docked panels shown ("DesignManager", "Inspector",
	// "SelectionFilter"), in the order they were opened, as Eagle tabs
	// them (the Sheets panel is SheetThumbnails, docked with them).
	Panels []string `json:",omitempty"`
}

// PanelNames are the SET names of the docked panels.
var PanelNames = map[string]string{"DESIGN_MANAGER": "DesignManager", "INSPECTOR": "Inspector",
	"SELECTION_FILTER": "SelectionFilter", "SHEETS": "Sheets"}

// PanelShown reports whether a docked panel is shown.
func (u *UIOptions) PanelShown(name string) bool {
	if name == "Sheets" {
		return u.SheetThumbnails
	}
	for _, p := range u.Panels {
		if p == name {
			return true
		}
	}
	return false
}

// ShowPanel shows or hides a docked panel; a panel shown goes after the
// others.
func (u *UIOptions) ShowPanel(name string, on bool) {
	if name == "Sheets" {
		u.SheetThumbnails = on
	}
	var ps []string
	for _, p := range u.Panels {
		if p != name {
			ps = append(ps, p)
		}
	}
	if on {
		ps = append(ps, name)
	}
	u.Panels = ps
}

// DefaultUI returns the user interface options of a new installation.
func DefaultUI() UIOptions {
	return UIOptions{Menu: true, ActionToolbar: true, ParamToolbar: true, CommandButtons: true, CommandTexts: true, SheetThumbnails: false,
		BoardBackground: "black", SchematicBackground: "white", BoardCursor: "small", SchematicCursor: "small",
		BubbleHelp: true, UserGuidance: true, WheelZoom: 1.2, VerticalText: "up"}
}

// maxRecent is how many recent drawings File > Open recent offers.
const maxRecent = 8

// AddRecent puts a drawing first in the recent list.
func (s *Settings) AddRecent(path string) {
	if path == "" {
		return
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	out := []string{path}
	for _, p := range s.Recent {
		if !strings.EqualFold(p, path) && len(out) < maxRecent {
			out = append(out, p)
		}
	}
	s.Recent = out
}

// AddRecentScript and AddRecentULP put a file run first in its list.
func (s *Settings) AddRecentScript(path string) { addRecent(&s.RecentScripts, path) }
func (s *Settings) AddRecentULP(path string)    { addRecent(&s.RecentULPs, path) }

func addRecent(list *[]string, path string) {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	out := []string{path}
	for _, p := range *list {
		if !strings.EqualFold(p, path) && len(out) < maxRecent {
			out = append(out, p)
		}
	}
	*list = out
}

// AddRecentProject puts a project folder first in the recent projects.
func (s *Settings) AddRecentProject(dir string) {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	out := []string{dir}
	for _, p := range s.RecentProjects {
		if !strings.EqualFold(p, dir) && len(out) < maxRecent {
			out = append(out, p)
		}
	}
	s.RecentProjects = out
}

// NewSettings returns Beagle's default settings.
func NewSettings() *Settings {
	s := &Settings{
		Assign:      map[string]string{},
		Options:     map[string]string{},
		Aliases:     map[string]map[string]string{"DISPLAY": DefaultLayerSets()},
		BackupLevel: 9,
		AutoBackup:  5 * time.Minute,
		// Eagle's defaults: 0.2 to 0.9 mm in 0.05 mm steps and 1.0 mm.
		DrillSymbolDiameter: 2.032,
		DrillSymbols:        []float64{0.2, 0.25, 0.3, 0.35, 0.4, 0.45, 0.5, 0.55, 0.6, 0.65, 0.7, 0.75, 0.8, 0.85, 0.9, 1.0, 0, 0, 0},
		Print:               printing.Defaults(),
		UI:                  DefaultUI(),
		SaveProject:         true,
	}
	return s
}

// Pref returns a preference (def if unset).
func (s *Settings) Pref(name, def string) string {
	if v, ok := s.Prefs[name]; ok {
		return v
	}
	return def
}

// PrefInt returns a numeric preference (def if unset or not a number).
func (s *Settings) PrefInt(name string, def int) int {
	if n, err := strconv.Atoi(s.Pref(name, "")); err == nil {
		return n
	}
	return def
}

// SetPref sets a preference.
func (s *Settings) SetPref(name, v string) {
	if s.Prefs == nil {
		s.Prefs = map[string]string{}
	}
	s.Prefs[name] = v
}

// AliasKind is the kind of editor an alias belongs to ("" every kind).
// Eagle's layer presets (DefaultLayerSets) are the board's.
func (s *Settings) AliasKind(cmd, name string) string {
	for n, k := range s.AliasKinds[cmd] {
		if strings.EqualFold(n, name) {
			return k
		}
	}
	if _, ok := DefaultLayerSets()[name]; ok && cmd == "DISPLAY" {
		return "Brd"
	}
	return ""
}

// SetAliasKind records the kind of editor an alias was named in.
func (s *Settings) SetAliasKind(cmd, name, kind string) {
	if s.AliasKinds == nil {
		s.AliasKinds = map[string]map[string]string{}
	}
	if s.AliasKinds[cmd] == nil {
		s.AliasKinds[cmd] = map[string]string{}
	}
	for n := range s.AliasKinds[cmd] {
		if strings.EqualFold(n, name) {
			delete(s.AliasKinds[cmd], n)
		}
	}
	s.AliasKinds[cmd][strings.ToUpper(name)] = kind
}

// DefaultLayerSets are the layer sets (DISPLAY aliases) of a new
// installation, as Eagle's: the board's bottom side, its standard layers
// and its top side.
func DefaultLayerSets() map[string]string {
	return map[string]string{
		"Preset_Bottom":   "None 17 16 52 22 42 20 40 26 24 19 18",
		"Preset_Standard": "None 21 20 26 25 24 39 3 2 1 42 7 41 6 40 5 4 11 10 9 8 15 14 13 12 51 19 18 17 52 16 23 22",
		"Preset_Top":      "None 17 23 21 20 41 25 51 19 39 18 1",
	}
}

// SharedSettings is the settings instance new editors use.
var SharedSettings = NewSettings()

// aliasCommands are the commands that accept parameter aliases.
var aliasCommands = map[string]bool{"GRID": true, "DISPLAY": true, "WINDOW": true}

// NormalizeKey turns a key specification such as "ac+r" into the canonical
// form "CA+R" (modifiers in the order S, C, A, M). It reports an error for
// invalid keys.
func NormalizeKey(spec string) (string, error) {
	spec = strings.ToUpper(spec)
	mods, key, has := strings.Cut(spec, "+")
	if !has {
		key, mods = mods, ""
	}
	var m string
	for _, c := range "SCAM" {
		if strings.ContainsRune(mods, c) {
			m += string(c)
		}
	}
	if len(m) != len(mods) {
		return "", fmt.Errorf("invalid key modifier in %q", spec)
	}
	valid := key == "BS"
	if len(key) == 1 && (key[0] >= 'A' && key[0] <= 'Z' || key[0] >= '0' && key[0] <= '9') {
		if !strings.ContainsAny(m, "CAM") {
			return "", fmt.Errorf("key %s needs an Alt, Ctrl or Cmd modifier", spec)
		}
		valid = true
	}
	if len(key) >= 2 && key[0] == 'F' {
		var n int
		if _, err := fmt.Sscanf(key[1:], "%d", &n); err == nil && n >= 1 && n <= 12 && fmt.Sprint(n) == key[1:] {
			valid = true
		}
	}
	if !valid {
		return "", fmt.Errorf("invalid key %q", spec)
	}
	if m == "" {
		return key, nil
	}
	return m + "+" + key, nil
}

// KeyCommand returns the command assigned to a key, if any.
func (s *Settings) KeyCommand(key string) (string, bool) {
	k, err := NormalizeKey(key)
	if err != nil {
		return "", false
	}
	c, ok := s.Assign[k]
	return c, ok
}

// --- ASSIGN ------------------------------------------------------------------

func init() {
	register("ASSIGN", func(e *Editor) Command { return &assignCmd{} })
}

type assignCmd struct {
	key  string
	cmds []string
	set  bool
}

func (c *assignCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	if !c.set {
		k, err := NormalizeKey(t.Text)
		if err != nil {
			return true, fmt.Errorf("ASSIGN: %v", err)
		}
		c.key, c.set = k, true
		return true, nil
	}
	c.cmds = append(c.cmds, t.Text)
	return true, nil
}

func (c *assignCmd) Click(e *Editor, cl Click) error { return nil }

func (c *assignCmd) End(e *Editor) error {
	defer func() { *c = assignCmd{} }()
	s := e.settings()
	if !c.set {
		// ASSIGN without parameters lists the assignments.
		var keys []string
		for k := range s.Assign {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&b, "%-8s %s\n", k, s.Assign[k])
		}
		e.UI.Info(b.String())
		return nil
	}
	if len(c.cmds) == 0 {
		delete(s.Assign, c.key)
		return nil
	}
	s.Assign[c.key] = strings.Join(c.cmds, " ")
	return nil
}

// --- Parameter aliases --------------------------------------------------------

// aliasDef collects "CMD = name parameters;" definitions.
type aliasDef struct {
	cmd     string
	name    string
	toks    []string
	hasName bool
}

// feedAlias handles alias definitions and expansions for the active
// command. It reports whether the token was consumed.
func (e *Editor) feedAlias(t command.Token) (bool, error) {
	if !aliasCommands[e.activeName] {
		return false, nil
	}
	s := e.settings()
	if d := e.aliasDef; d != nil {
		switch {
		case t.Kind == command.Semi:
			e.aliasDef = nil
			if !d.hasName {
				return true, nil
			}
			m := s.Aliases[d.cmd]
			for k := range m {
				if strings.EqualFold(k, d.name) {
					delete(m, k) // a new definition, or the alias removed
				}
			}
			if len(d.toks) == 0 {
				return true, nil
			}
			if len(d.toks) == 1 && d.toks[0] == "@" {
				cur, err := e.currentParams(d.cmd)
				if err != nil {
					return true, err
				}
				d.toks = []string{cur}
			}
			if m == nil {
				m = map[string]string{}
				s.Aliases[d.cmd] = m
			}
			m[d.name] = strings.Join(d.toks, " ")
			return true, nil
		case !d.hasName:
			if t.Kind != command.Word || !validAliasName(t.Text) {
				e.aliasDef = nil
				return true, fmt.Errorf("%s: invalid alias name %s", d.cmd, t)
			}
			d.name, d.hasName = strings.ToUpper(t.Text), true
		default:
			d.toks = append(d.toks, t.String())
		}
		return true, nil
	}
	if t.Kind == command.Word && t.Text == "=" {
		e.aliasDef = &aliasDef{cmd: e.activeName}
		return true, nil
	}
	if t.Kind != command.Word {
		return false, nil
	}
	// Aliases take precedence over keywords, also when abbreviated.
	m := s.Aliases[e.activeName]
	up := strings.ToUpper(t.Text)
	text, found := "", false
	for name, v := range m {
		if strings.EqualFold(name, up) {
			text, found = v, true
		}
	}
	if !found {
		n := 0
		for name, v := range m {
			if strings.HasPrefix(strings.ToUpper(name), up) {
				text, n = v, n+1
			}
		}
		if n != 1 {
			return false, nil
		}
	}
	toks, err := command.Lex(text)
	if err != nil {
		return true, err
	}
	for _, tk := range toks {
		if tk.Kind == command.Semi {
			continue
		}
		if err := e.feedParam(tk); err != nil {
			return true, err
		}
	}
	return true, nil
}

func validAliasName(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		letter := c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !letter && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func (e *Editor) settings() *Settings {
	if e.Settings == nil {
		e.Settings = SharedSettings
	}
	return e.Settings
}

// --- Backups -----------------------------------------------------------------

// backupPath returns the path of a backup copy: ".b#1".."b#9" for WRITE
// backups (n >= 1) and ".b##" for the automatic safety backup (n == 0); the
// letter is b, s or l for boards, schematics and libraries.
func backupPath(path string, n int) string {
	ext := filepath.Ext(path)
	letter := "b"
	switch strings.ToLower(ext) {
	case ".sch":
		letter = "s"
	case ".lbr":
		letter = "l"
	}
	base := strings.TrimSuffix(path, ext)
	if n == 0 {
		return base + "." + letter + "##"
	}
	return fmt.Sprintf("%s.%s#%d", base, letter, n)
}

// rotateBackups shifts the existing file into the backup chain before it is
// overwritten: .x#8 to .x#9, ..., the file itself to .x#1.
func rotateBackups(path string, level int) {
	if level <= 0 {
		return
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	os.Remove(backupPath(path, level))
	for i := level - 1; i >= 1; i-- {
		os.Rename(backupPath(path, i), backupPath(path, i+1))
	}
	os.Rename(path, backupPath(path, 1))
}

// AutoBackup writes the safety backup of a modified drawing if the backup
// interval has passed since the last one (or since the drawing was first
// modified). The GUI calls it periodically.
func (e *Editor) AutoBackup(now time.Time) error {
	if !e.dirty || e.Path == "" {
		e.lastBackup = time.Time{}
		return nil
	}
	if e.lastBackup.IsZero() {
		e.lastBackup = now
		return nil
	}
	if now.Sub(e.lastBackup) < e.settings().AutoBackup {
		return nil
	}
	e.lastBackup = now
	defer e.mainFile()()
	return eagle.WriteFile(backupPath(e.Path, 0), e.File.Eagle)
}

// LoadSettings reads settings saved with Save; a missing file yields the
// defaults.
func LoadSettings(path string) (*Settings, error) {
	s := NewSettings()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return NewSettings(), fmt.Errorf("%s: %w", path, err)
	}
	if s.Assign == nil {
		s.Assign = map[string]string{}
	}
	if s.Aliases == nil {
		s.Aliases = map[string]map[string]string{}
	}
	return s, nil
}

// Save writes the settings as JSON.
func (s *Settings) Save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// SettingsPath is the default location of the user's settings file.
func SettingsPath() string {
	if p := os.Getenv("BEAGLE_SETTINGS"); p != "" {
		return p // tests use settings of their own
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "Beagle", "beaglerc.json")
}

// Viewer is implemented by UIs that show the drawing; ViewRect returns
// the visible area in world millimeters (for WINDOW = name @).
type Viewer interface {
	ViewRect() geom.Rect
}

// currentParams returns the parameters that reproduce the current
// settings of GRID, DISPLAY or WINDOW, for "CMD = name @".
func (e *Editor) currentParams(cmd string) (string, error) {
	switch cmd {
	case "GRID":
		g := e.Grid()
		onoff := map[bool]string{true: "ON", false: "OFF"}[g.Display]
		style := "LINES"
		if g.Style == "dots" {
			style = "DOTS"
		}
		mult := g.Multiple
		if mult < 1 {
			mult = 1
		}
		return fmt.Sprintf("%s %g %d %s %s ALT %s %g",
			strings.ToUpper(g.Unitdist.Or("inch")), g.Distance.Or(0.1), mult, onoff, style,
			strings.ToUpper(g.Altunitdist.Or("inch")), g.Altdistance.Or(0.01)), nil
	case "DISPLAY":
		var b strings.Builder
		b.WriteString("NONE")
		if ls := e.File.Drawing.Layers; ls != nil {
			for _, l := range ls.Layers {
				if l.Visible {
					fmt.Fprintf(&b, " %d", l.Number)
				}
			}
		}
		return b.String(), nil
	case "WINDOW":
		v, ok := e.UI.(Viewer)
		if !ok {
			return "", fmt.Errorf("WINDOW: no window to take the view from")
		}
		r := v.ViewRect()
		return fmt.Sprintf("(%gmm %gmm) (%gmm %gmm)", r.Min.X, r.Min.Y, r.Max.X, r.Max.Y), nil
	}
	return "", fmt.Errorf("%s: no current settings", cmd)
}

// SetPrintSetup stores the print setup (the print dialog's OK); options
// given to PRINT on the command line start from it again.
func (s *Settings) SetPrintSetup(o printing.Options) {
	s.Print = o
	s.print = nil
}
