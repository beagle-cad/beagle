package editor

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
)

func init() {
	register("SET", func(e *Editor) Command { return &setCmd{} })
}

// setOptions are the SET parameters stored in the user settings (they do
// not change the drawing), with the values they accept ("" = any).
var setOptions = map[string][]string{
	"SNAP_LENGTH":       nil,
	"CATCH_FACTOR":      nil,
	"SELECT_FACTOR":     nil,
	"BEEP":              {"OFF", "ON"},
	"GROUP_ANNOTATIONS": {"OFF", "ON", "HOVERONLY"},
	"COLOR_GRID":        nil,
	"MIN_GRID_SIZE":     nil,
	"MIN_TEXT_SIZE":     nil,
	"DISPLAY_MODE":      {"REAL", "NODRILL"},
	"PAD_NAMES":         {"OFF", "ON"},
	"DRC_FILL":          nil,
	"POLYGON_RATSNEST":  {"OFF", "ON"},
	"CHECK_CONNECTS":    {"OFF", "ON"},
	"REPLACE_SAME":      {"NAMES", "COORDS"},
	"UNDO_LOG":          {"OFF", "ON"},
	"OPTIMIZING":        {"OFF", "ON"},
	"AUTO_END_NET":      {"OFF", "ON"},
	"AUTO_JUNCTION":     {"OFF", "ON"},
	"CONFIRM":           {"OFF", "NO", "YES", "OPT1", "OPT2", "OPT3", "OPT4", "OPT5", "OPT6", "OPT7", "OPT8", "OPT9"},
	"LOCKING":           {"OFF", "ON"},
	"WIDTH_MENU":        nil, "DIAMETER_MENU": nil, "DRILL_MENU": nil, "SMD_MENU": nil,
	"SIZE_MENU": nil, "ISOLATE_MENU": nil, "SPACING_MENU": nil, "MITER_MENU": nil,
	"ROUTERADIUS_MENU": nil, "DLINE_WIDTH_MENU": nil, "DLINE_EXT_WIDTH_MENU": nil,
	"DLINE_EXT_LENGTH_MENU": nil, "DLINE_EXT_OFFSET_MENU": nil,
	// Beagle's own: extra attempts per autorouter variant while
	// connections are left (0, the default: one attempt, as Eagle makes).
	"AUTOROUTE_RETRIES": nil,
}

// AutorouteRetries reports SET AUTOROUTE_RETRIES (default 0).
func (s *Settings) AutorouteRetries() int {
	n, err := strconv.Atoi(s.Option("AUTOROUTE_RETRIES"))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// SetAutorouteRetries sets SET AUTOROUTE_RETRIES (the autorouter dialog).
func (s *Settings) SetAutorouteRetries(n int) {
	if s.Options == nil {
		s.Options = map[string]string{}
	}
	if n <= 0 {
		delete(s.Options, "AUTOROUTE_RETRIES")
		return
	}
	s.Options["AUTOROUTE_RETRIES"] = strconv.Itoa(n)
}

// Option returns a SET option's value ("" if unset).
func (s *Settings) Option(name string) string {
	return s.Options[strings.ToUpper(name)]
}

func (s *Settings) onOff(name string, def bool) bool {
	switch s.Option(name) {
	case "ON":
		return true
	case "OFF":
		return false
	}
	return def
}

// Optimizing reports SET OPTIMIZING (default on): collinear wires are
// joined after MOVE.
func (s *Settings) Optimizing() bool { return s.onOff("OPTIMIZING", true) }

// UndoLog reports SET UNDO_LOG (default on).
func (s *Settings) UndoLog() bool { return s.onOff("UNDO_LOG", true) }

// Confirm returns the SET CONFIRM mode ("OFF", "YES", "NO", "OPT1"...).
func (s *Settings) Confirm() string {
	if c := s.Option("CONFIRM"); c != "" {
		return c
	}
	return "OFF"
}

var colorNames = []string{"BLACK", "BLUE", "GREEN", "CYAN", "RED", "MAGENTA", "BROWN", "LGRAY",
	"DGRAY", "LBLUE", "LGREEN", "LCYAN", "LRED", "LMAGENTA", "YELLOW", "WHITE"}

var fillNames = []string{"EMPTY", "SOLID", "LINE", "LTSLASH", "SLASH", "BKSLASH", "LTBKSLASH", "HATCH",
	"XHATCH", "INTERLEAVE", "WIDEDOT", "CLOSEDOT", "STIPPLE1", "STIPPLE2", "STIPPLE3", "STIPPLE4"}

// nameOrNumber parses a number or one of the names (abbreviations allowed).
func nameOrNumber(s string, names []string) (int, error) {
	if n, err := strconv.Atoi(s); err == nil {
		return n, nil
	}
	k, err := command.Match(s, names)
	if err != nil {
		return 0, err
	}
	for i, n := range names {
		if n == k {
			return i, nil
		}
	}
	return 0, fmt.Errorf("unknown value %s", s)
}

type setCmd struct{ args []command.Token }

func (c *setCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord {
		return false, nil
	}
	c.args = append(c.args, t)
	return true, nil
}
func (c *setCmd) Click(e *Editor, cl Click) error { return nil }

func (c *setCmd) End(e *Editor) error {
	a := c.args
	c.args = nil
	s := e.settings()
	if len(a) == 0 {
		// SET without parameters shows the options.
		var keys []string
		for k := range s.Options {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&b, "%-20s %s\n", k, s.Options[k])
		}
		e.UI.Info(b.String())
		return nil
	}
	if strings.EqualFold(a[0].Text, "SINGLE_LAYER_MODE") {
		// Eagle's: every layer but the current one in the Dimmed color.
		if len(a) < 2 {
			return fmt.Errorf("SET SINGLE_LAYER_MODE: missing value")
		}
		v, err := command.Match(a[1].Text, []string{"ON", "OFF", "TOGGLE"})
		if err != nil {
			return fmt.Errorf("SET SINGLE_LAYER_MODE: %v", err)
		}
		if v == "TOGGLE" {
			v = map[bool]string{true: "OFF", false: "ON"}[s.SingleLayerMode()]
		}
		s.Options["SINGLE_LAYER_MODE"] = v
		return nil
	}
	if strings.EqualFold(a[0].Text, "SELECTTYPES") || strings.EqualFold(a[0].Text, "SELECTLAYERS") {
		var vals []string
		for _, t := range a[1:] {
			vals = append(vals, t.Text)
		}
		if strings.EqualFold(a[0].Text, "SELECTTYPES") {
			return e.setSelectTypes(vals)
		}
		return e.setSelectLayers(vals)
	}
	if p, ok := PanelNames[strings.ToUpper(a[0].Text)]; ok {
		// SET INSPECTOR ON | OFF | TOGGLE and the other panels.
		if len(a) < 2 {
			return fmt.Errorf("SET %s: missing value", strings.ToUpper(a[0].Text))
		}
		v, err := command.Match(a[1].Text, []string{"ON", "OFF", "TOGGLE"})
		if err != nil {
			return fmt.Errorf("SET %s: %v", strings.ToUpper(a[0].Text), err)
		}
		ui := &s.UI
		ui.ShowPanel(p, v == "ON" || v == "TOGGLE" && !ui.PanelShown(p))
		return nil
	}
	if strings.EqualFold(a[0].Text, "LIVE_DRC") {
		// Kept with the Settings dialog's Live DRC (Option.LiveDrc).
		if len(a) < 2 {
			return fmt.Errorf("SET LIVE_DRC: missing value")
		}
		v, err := command.Match(a[1].Text, []string{"ON", "OFF"})
		if err != nil {
			return fmt.Errorf("SET LIVE_DRC: %v", err)
		}
		s.SetPref("LiveDrc", map[string]string{"ON": "1", "OFF": "0"}[v])
		return nil
	}
	if name, ok := prefName(a[0].Text); ok {
		// A settings-file preference (SET Option.ViaLength 1).
		if len(a) < 2 {
			return fmt.Errorf("SET %s: missing value", a[0].Text)
		}
		s.SetPref(name, a[1].Text)
		return nil
	}
	var keys []string
	keys = append(keys, "WIRE_BEND", "COLOR_LAYER", "FILL_LAYER", "VECTOR_FONT", "XREF_LABEL_FORMAT",
		"XREF_PART_FORMAT", "USED_LAYERS", "CONTEXT", "PALETTE", "NET_WIRE_WIDTH", "BUS_WIRE_WIDTH")
	for k := range setOptions {
		keys = append(keys, k)
	}
	key, err := command.Match(a[0].Text, keys)
	for _, k := range keys {
		if strings.EqualFold(k, a[0].Text) {
			key, err = k, nil
		}
	}
	if err != nil {
		return fmt.Errorf("SET: unknown parameter %s", a[0].Text)
	}
	vals := make([]string, len(a)-1)
	for i, t := range a[1:] {
		vals[i] = t.Text
	}
	need := func(n int) error {
		if len(vals) < n {
			return fmt.Errorf("SET %s: missing value", key)
		}
		return nil
	}
	if s.Options == nil {
		s.Options = map[string]string{}
	}
	d := e.File.Drawing
	switch key {
	case "AUTOROUTE_RETRIES":
		if err := need(1); err != nil {
			return err
		}
		n, err := strconv.Atoi(vals[0])
		if err != nil || n < 0 {
			return fmt.Errorf("SET %s: a number of 0 or more expected", key)
		}
		s.SetAutorouteRetries(n)
	case "WIRE_BEND":
		if len(vals) > 0 && vals[0] == "@" {
			// The bends cycled with the right mouse button.
			s.Options["WIRE_BEND_SET"] = strings.Join(vals[1:], " ")
			return nil
		}
		if err := need(1); err != nil {
			return err
		}
		// 0 to 7: Eagle 9.6.1 has no follow-me bends (8, 9): "Invalid wire
		// bend: 8".
		n, err := strconv.Atoi(vals[0])
		if err != nil || n < 0 || n > 7 {
			return fmt.Errorf("Invalid wire bend: %s", vals[0])
		}
		e.Params.Bend = n
	case "COLOR_LAYER", "FILL_LAYER":
		if err := need(2); err != nil {
			return err
		}
		n, err := e.resolveLayer(vals[0])
		if err != nil {
			return err
		}
		names := colorNames
		if key == "FILL_LAYER" {
			names = fillNames
		}
		v, err := nameOrNumber(vals[1], names)
		if err != nil {
			return fmt.Errorf("SET %s: %v", key, err)
		}
		l := e.layerByNumber(n)
		if l == nil {
			return fmt.Errorf("SET %s: no layer %d", key, n)
		}
		e.Change()
		if key == "COLOR_LAYER" {
			l.Color = v
		} else {
			l.Fill = v
		}
	case "VECTOR_FONT":
		if err := need(1); err != nil {
			return err
		}
		on, err := command.Match(vals[0], []string{"ON", "OFF"})
		if err != nil {
			return fmt.Errorf("SET VECTOR_FONT: %v", err)
		}
		e.Change()
		if d.Settings == nil {
			d.Settings = eagle.NewSettings()
		}
		var st *eagle.Setting
		for _, x := range d.Settings.Settings {
			if x.Alwaysvectorfont.Set {
				st = x
			}
		}
		if st == nil {
			st = eagle.NewSetting()
			d.Settings.Settings = append([]*eagle.Setting{st}, d.Settings.Settings...)
		}
		st.Alwaysvectorfont = eagle.Some(on == "ON")
	case "XREF_LABEL_FORMAT", "XREF_PART_FORMAT":
		if err := need(1); err != nil {
			return err
		}
		if d.Schematic == nil {
			return fmt.Errorf("SET %s: only in a schematic", key)
		}
		e.Change()
		if key == "XREF_LABEL_FORMAT" {
			d.Schematic.Xreflabel = eagle.Some(vals[0])
		} else {
			d.Schematic.Xrefpart = eagle.Some(vals[0])
		}
	case "USED_LAYERS":
		if err := need(1); err != nil {
			return err
		}
		return e.setUsedLayers(vals)
	case "NET_WIRE_WIDTH", "BUS_WIRE_WIDTH":
		if err := need(1); err != nil {
			return err
		}
		n, err := command.ParseNumber(vals[0])
		if err != nil {
			return err
		}
		w := eagle.FromMM(e.ToMM(n))
		if key == "NET_WIRE_WIDTH" {
			e.Params.NetWidth = w
		} else {
			e.Params.BusWidth = w
		}
		s.Options[key] = vals[0]
	case "CONTEXT":
		// SET CONTEXT [objecttype [text commands]]
		if len(vals) == 0 {
			s.Context = nil
			return nil
		}
		obj := strings.ToUpper(vals[0])
		if len(vals) == 1 {
			delete(s.Context, obj)
			return nil
		}
		if err := need(3); err != nil {
			return err
		}
		if s.Context == nil {
			s.Context = map[string]map[string]string{}
		}
		if s.Context[obj] == nil {
			s.Context[obj] = map[string]string{}
		}
		s.Context[obj][vals[1]] = strings.Join(vals[2:], " ")
	case "PALETTE":
		if err := need(1); err != nil {
			return err
		}
		if len(vals) == 1 {
			p, err := command.Match(vals[0], []string{"BLACK", "WHITE", "COLORED"})
			if err != nil {
				return fmt.Errorf("SET PALETTE: %v", err)
			}
			s.Options["PALETTE"] = p
			return nil
		}
		idx, err := strconv.Atoi(vals[0])
		if err != nil || idx < 0 || idx > 63 {
			return fmt.Errorf("SET PALETTE: bad index %s", vals[0])
		}
		if _, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(vals[1]), "0x"), 16, 32); err != nil {
			return fmt.Errorf("SET PALETTE: bad color %s", vals[1])
		}
		s.Options[fmt.Sprintf("PALETTE_%d", idx)] = vals[1]
	default:
		allowed := setOptions[key]
		if allowed != nil {
			if err := need(1); err != nil {
				return err
			}
			v, err := command.Match(vals[0], allowed)
			if err != nil {
				return fmt.Errorf("SET %s: %v", key, err)
			}
			s.Options[key] = v
			if key == "UNDO_LOG" && v == "OFF" {
				e.clearHistory()
			}
			return nil
		}
		// Numbers and menus: stored as given; an empty menu restores the
		// defaults.
		if len(vals) == 0 {
			delete(s.Options, key)
			return nil
		}
		s.Options[key] = strings.Join(vals, " ")
	}
	return nil
}

// setUsedLayers carries out SET USED_LAYERS: the listed layers move to the
// front of the layer table and become active; signal layers in use and the
// layers Eagle always keeps stay; every other layer is hidden and
// deactivated. "ALL" activates all layers.
func (e *Editor) setUsedLayers(vals []string) error {
	d := e.File.Drawing
	if d.Layers == nil {
		return nil
	}
	ls := d.Layers.Layers
	e.Change()
	if len(vals) == 1 && strings.EqualFold(vals[0], "ALL") {
		for _, l := range ls {
			l.Active = true
		}
		return nil
	}
	var front []*eagle.Layer
	listed := map[int]bool{}
	for _, v := range vals {
		n, err := e.resolveLayer(v)
		if err != nil {
			return err
		}
		if listed[n] {
			continue
		}
		if l := e.layerByNumber(n); l != nil {
			listed[n] = true
			l.Active = true
			front = append(front, l)
		}
	}
	keep := map[int]bool{17: true, 18: true, 19: true, 20: true, 44: true, 45: true}
	var rest []*eagle.Layer
	for _, l := range ls {
		if listed[l.Number] {
			continue
		}
		schem := e.Kind != Board && l.Number >= 88 && l.Number <= 99
		signal := l.Number >= 1 && l.Number <= 16 && l.Active
		if !keep[l.Number] && !schem && !signal {
			l.Visible, l.Active = false, false
		}
		rest = append(rest, l)
	}
	d.Layers.Layers = append(front, rest...)
	return nil
}

// SetOptionNames lists the options SET keeps in the settings, sorted.
func SetOptionNames() []string {
	var n []string
	for k := range setOptions {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// SetOptionValues lists the values a SET option takes (nil: any value).
func SetOptionValues(name string) []string { return setOptions[name] }

// prefKeys are the preferences Beagle uses, by their settings-file names
// (without "Option."), for SET's case-insensitive names.
var prefKeys = []string{"SignalNamesOnPads", "SignalNamesOnTraces", "ViaLength",
	"AutoSetRouteWidthAndDrill", "GroupDefault", "LiveDrc", "HighlightValue", "HighContrast",
	"HueValue", "UsePendingRouteFillStyle", "PendingRouteFillStyle", "Interface.LimitZoomFactor",
	"Interface.IconSize", "Interface.ExternalTextEditor", "Interface.PartsPopularityThreshold"}

// prefName is the preference a SET parameter with a dot names, as Eagle's
// settings file has them ("Option.ViaLength", "Interface.IconSize"): the
// name without "Option.", spelled as Beagle keeps it.
func prefName(param string) (string, bool) {
	if !strings.Contains(param, ".") {
		return "", false
	}
	name := param
	if len(name) > 7 && strings.EqualFold(name[:7], "Option.") {
		name = name[7:]
	}
	for _, k := range prefKeys {
		if strings.EqualFold(k, name) {
			return k, true
		}
	}
	return name, true
}

// SingleLayerMode reports SET SINGLE_LAYER_MODE (off by default).
func (s *Settings) SingleLayerMode() bool { return s.Option("SINGLE_LAYER_MODE") == "ON" }
