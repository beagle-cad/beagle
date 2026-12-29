package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// The Options menu's dialogs (Directories, Assign, Set, Backup, User
// interface) and the print dialog. They are drawn from the application's
// dialogs() so that their popups open at the top level.

// popup opens a modal popup once and reports whether it is showing.
func popup(title string, opened *bool) bool {
	if !*opened {
		imgui.OpenPopupStr(title)
		*opened = true
	}
	return beginModal(title, nil, imgui.WindowFlagsAlwaysAutoResize)
}

// okCancel draws OK and Cancel buttons and returns which was pressed.
func okCancel() (ok, cancel bool) {
	ok = dialogButton0("OK")
	imgui.SameLine()
	cancel = dialogButton0("Cancel") || escPressed()
	return ok, cancel
}

// --- Backup / Locking -------------------------------------------------------------

// backupDialog is the Control Panel's Options/Backup / Locking, as Eagle's:
// Maximum backup level, Auto save interval (minutes), Automatically save
// project file and Enable file locking (SET LOCKING).
type backupDialog struct {
	opened      bool
	level       int32
	minutes     int32
	saveProject bool
	locking     bool
}

func newBackupDialog() *backupDialog {
	s := editor.SharedSettings
	return &backupDialog{level: int32(s.BackupLevel), minutes: int32(s.AutoBackup / time.Minute), saveProject: s.SaveProject,
		locking: s.Option("LOCKING") == "ON"}
}

func (b *backupDialog) draw(a *app) {
	if !popup("Backup / Locking", &b.opened) {
		a.backupDlg = nil
		return
	}
	spinner := func(label string, v *int32, lo, hi int32) {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(label)
		// Eagle's: the labels 155 wide, the spin boxes 53.
		imgui.SameLineV(imgui.CurrentStyle().WindowPadding().X+px(161), 0)
		imgui.SetNextItemWidth(px(53))
		if spinInt("##"+label, v, 1) {
			*v = min(max(*v, lo), hi)
		}
		noteField("field:"+label, strconv.Itoa(int(*v)))
	}
	spinner("Maximum backup level", &b.level, 0, 9)
	spinner("Auto save interval (minutes)", &b.minutes, 1, 60)
	// Check boxes 20 pixels apart, as Eagle's.
	imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: px(6), Y: px(6)})
	checkbox("Automatically save project file", &b.saveProject)
	checkbox("Enable file locking", &b.locking)
	imgui.PopStyleVar()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	ok := dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive())
	imgui.SameLine()
	cancel := dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed()
	if ok || cancel {
		if ok {
			s := editor.SharedSettings
			s.BackupLevel = int(b.level)
			s.AutoBackup = time.Duration(b.minutes) * time.Minute
			s.SaveProject = b.saveProject
			s.Options["LOCKING"] = map[bool]string{true: "ON", false: "OFF"}[b.locking]
		}
		imgui.CloseCurrentPopup()
		a.backupDlg = nil
	}
	imgui.EndPopup()
}

// --- User interface --------------------------------------------------------------

// uiDialog is Options/User interface, laid out as Eagle's:
// Controls, Display and Misc at the left; Layout, Schematic and Vertical
// text at the right with Icon size and User guidance; OK and Cancel.
// Eagle's Extensions group is left out: Beagle has no Fusion 360 or other
// cloud features. Controls without a Beagle setting keep Eagle's
// settings-file preferences (Settings.Prefs).
type uiDialog struct {
	opened bool
	ui     editor.UIOptions
	wheel  string
	// The drawing whose settings "Persistent in this drawing" and "This
	// drawing" change (nil: none open).
	d            *drawingTab
	vectorFont   bool // Always vector font
	persistent   bool // ... in this drawing
	verticalDown bool
	checks       map[string]bool // preferences
	editor       string
	popularity   int32
	iconSize     string
	annotations  string // SET GROUP_ANNOTATIONS
}

var (
	backgrounds = []string{"black", "white", "colored"}
	cursors     = []string{"small", "large"}
)

// uiPrefs are the check boxes kept as preferences, with their defaults.
var uiPrefs = []struct {
	label, key string
	def        bool
}{
	{"Enable High DPI Scaling", "Interface.HighDpiScaling", true},
	{"Enable Auto Screen Scale Factor", "Interface.AutoScreenScaleFactor", true},
	{"Keep legacy vector font in this drawing", "Interface.KeepLegacyVectorFont", true},
	{"Limit zoom factor", "Interface.LimitZoomFactor", true},
	{"Detect Board Shape", "Interface.DetectBoardShape", true},
}

func newUIDialog(t tab) *uiDialog {
	s := editor.SharedSettings
	u := &uiDialog{ui: s.UI, checks: map[string]bool{}}
	u.wheel = strconv.FormatFloat(u.ui.WheelZoom, 'g', -1, 64)
	u.vectorFont = s.PrefInt("Interface.VectorFont", 0) != 0
	for _, p := range uiPrefs {
		u.checks[p.key] = s.PrefInt(p.key, b2i(p.def)) != 0
	}
	u.editor = s.Pref("Interface.ExternalTextEditor", "")
	u.popularity = int32(s.PrefInt("Interface.PartsPopularityThreshold", 8))
	u.iconSize = strconv.Itoa(s.PrefInt("Interface.IconSize", 20))
	u.annotations = s.Option("GROUP_ANNOTATIONS")
	if u.annotations == "" {
		u.annotations = "ON"
	}
	if d, ok := t.(*drawingTab); ok && d != nil {
		u.d = d
		u.persistent = drawingSetting(d.ed, "alwaysvectorfont") == "yes"
		u.verticalDown = drawingSetting(d.ed, "verticaltext") == "down"
	}
	return u
}

// uiUnused notes the check boxes Beagle has no use for (shown disabled).
var uiUnused = map[string]string{
	"Interface.AutoScreenScaleFactor": "Beagle scales by the system's DPI (Enable High DPI Scaling)",
	"Interface.KeepLegacyVectorFont":  "Beagle has one vector font",
}

// prefCheck is a check box kept as a preference.
func (u *uiDialog) prefCheck(label, key string) {
	v := u.checks[key]
	note := uiUnused[key]
	imgui.BeginDisabledV(note != "")
	if checkbox(label, &v) {
		u.checks[key] = v
	}
	imgui.EndDisabled()
	if note != "" && imgui.IsItemHoveredV(imgui.HoveredFlagsAllowWhenDisabled) {
		tooltip(note)
	}
	if key == "Interface.HighDpiScaling" && imgui.IsItemHovered() {
		tooltip(fmt.Sprintf("Scales the user interface by the system's DPI (now %g); applies at the next start", uiScale))
	}
}

// drawingSetting returns a <setting> attribute of a drawing.
func drawingSetting(e *editor.Editor, name string) string {
	d := e.File.Drawing
	if d.Settings == nil {
		return ""
	}
	for _, s := range d.Settings.Settings {
		switch {
		case name == "alwaysvectorfont" && s.Alwaysvectorfont.Set:
			return map[bool]string{true: "yes", false: "no"}[s.Alwaysvectorfont.V]
		case name == "verticaltext" && s.Verticaltext.Set:
			return s.Verticaltext.V
		}
	}
	return ""
}

// choice is a row of radio buttons with a label at the left: labels shows
// the options, values are what v takes; step spaces them evenly (0: each
// after the one before).
func choice(label string, v *string, labels, values []string, lw, step float32) {
	lw, step = px(lw), px(step)
	// Eagle's rows of radio buttons are 22 apart (not a field's 30).
	imgui.TextUnformatted(label)
	for i, o := range labels {
		switch {
		case i == 0:
			imgui.SameLineV(lw, 0)
		case step > 0:
			imgui.SameLineV(lw+float32(i)*step, 0)
		default:
			imgui.SameLine()
		}
		if radio(o+"##"+label, strings.EqualFold(*v, values[i])) {
			*v = values[i]
		}
	}
}

func (u *uiDialog) draw(a *app) {
	// Eagle's size (an auto-sized window would grow over its first frames
	// and open off center).
	if !u.opened {
		imgui.OpenPopupStr("User interface")
		u.opened = true
	}
	// From the Control Panel 630 x 525 (no drawing's rows), else 636 x 565.
	if u.d == nil {
		imgui.SetNextWindowSizeV(dialogSize(630, 525), imgui.CondAppearing)
	} else {
		imgui.SetNextWindowSizeV(dialogSize(636, 565), imgui.CondAppearing)
	}
	if !beginModal("User interface", nil, 0) {
		a.uiDlg = nil
		return
	}
	ui := &u.ui
	bgLabels := []string{"Black", "White", "Colored"}
	imgui.BeginGroup()
	group("Controls", 255, func() {
		checkbox("Pulldown menu", &ui.Menu)
		checkbox("Action toolbar", &ui.ActionToolbar)
		checkbox("Parameter toolbar", &ui.ParamToolbar)
		checkbox("Command buttons", &ui.CommandButtons)
		checkbox("Command texts", &ui.CommandTexts)
	})
	group("Display", 255, func() {
		for _, p := range uiPrefs[:2] {
			u.prefCheck(p.label, p.key)
		}
	})
	group("Misc", 255, func() {
		checkbox("Always vector font", &u.vectorFont)
		// The drawing's own settings only from a drawing (Eagle's
		// Control Panel leaves them out).
		if u.d != nil {
			imgui.Indent()
			imgui.BeginDisabledV(!u.vectorFont)
			checkbox("Persistent in this drawing", &u.persistent)
			imgui.EndDisabled()
			imgui.Unindent()
			u.prefCheck(uiPrefs[2].label, uiPrefs[2].key)
		}
		u.prefCheck(uiPrefs[3].label, uiPrefs[3].key)
		for _, f := range []struct {
			l string
			v *string
		}{{"Mouse wheel zoom", &u.wheel}, {"External text editor", &u.editor}} {
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(f.l)
			imgui.SameLineV(px(120), 0)
			imgui.SetNextItemWidth(-1)
			imgui.InputTextWithHint("##"+f.l, "", f.v, 0, nil)
			noteField("field:"+f.l, *f.v)
		}
		imgui.TextUnformatted("Parts Popularity Threshold")
		imgui.TextUnformatted("0")
		imgui.SameLine()
		sw := imgui.ContentRegionAvail().X - imgui.CalcTextSize("100").X - imgui.CurrentStyle().ItemSpacing().X
		sx := imgui.CursorPosX()
		qtSlider("##popularity", &u.popularity, 0, 100, sw)
		imgui.SameLine()
		imgui.TextUnformatted("100")
		// The value under the slider's middle, as Eagle's.
		v := strconv.Itoa(int(u.popularity))
		imgui.SetCursorPosX(sx + (sw-imgui.CalcTextSize(v).X)/2)
		imgui.TextUnformatted(v)
	})
	imgui.EndGroup()
	imgui.SameLine()
	imgui.BeginGroup()
	group("Layout", 337, func() {
		choice("Background:", &ui.BoardBackground, bgLabels, backgrounds, 90, 80)
		choice("Cursor:", &ui.BoardCursor, []string{"Small", "Large"}, cursors, 90, 80)
		v := u.checks["Interface.DetectBoardShape"]
		if checkbox("Detect Board Shape", &v) {
			u.checks["Interface.DetectBoardShape"] = v
		}
	})
	group("Schematic", 337, func() {
		choice("Background:", &ui.SchematicBackground, bgLabels, backgrounds, 120, 0)
		choice("Cursor:", &ui.SchematicCursor, []string{"Small", "Large"}, cursors, 120, 0)
		choice("Group Annotations:", &u.annotations, []string{"On", "Hover only", "Off"}, []string{"ON", "HOVERONLY", "OFF"}, 120, 0)
	})
	group("Vertical text", 337, func() {
		choice("New drawings:", &ui.VerticalText, []string{"Up", "Down"}, []string{"up", "down"}, 95, 0)
		if u.d != nil {
			this := map[bool]string{true: "down", false: "up"}[u.verticalDown]
			choice("This drawing:", &this, []string{"Up", "Down"}, []string{"up", "down"}, 95, 0)
			u.verticalDown = this == "down"
		}
	})
	// Icon size and User guidance at the bottom, 60 and 30 above OK.
	okY := imgui.WindowHeight() - imgui.CurrentStyle().WindowPadding().Y - px(28)
	imgui.SetCursorPosY(okY - px(60))
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Icon size")
	imgui.SameLine()
	imgui.SetNextItemWidth(px(284))
	imgui.InputTextWithHint("##iconsize", "", &u.iconSize, 0, nil)
	noteField("field:Icon size", u.iconSize)
	imgui.SetCursorPosY(okY - px(30))
	checkbox("User guidance", &ui.UserGuidance)
	imgui.EndGroup()
	// OK (80) and Cancel (78) at the bottom right, as Eagle's.
	right := imgui.WindowWidth() - imgui.CurrentStyle().WindowPadding().X
	imgui.SetCursorPos(imgui.Vec2{X: right - px(78+6+80), Y: okY})
	ok := dialogButton("OK", imgui.Vec2{X: px(80), Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive())
	imgui.SetCursorPos(imgui.Vec2{X: right - px(78), Y: okY + px(1)})
	cancel := dialogButton("Cancel", imgui.Vec2{X: px(78), Y: 0}) || escPressed()
	if ok || cancel {
		if ok {
			u.apply()
		}
		imgui.CloseCurrentPopup()
		a.uiDlg = nil
	}
	imgui.EndPopup()
}

// apply stores the dialog's settings (OK).
func (u *uiDialog) apply() {
	s := editor.SharedSettings
	ui := &u.ui
	if w, err := strconv.ParseFloat(strings.TrimSpace(u.wheel), 64); err == nil {
		ui.WheelZoom = w
	}
	if !ui.Menu && !ui.ActionToolbar && !ui.CommandButtons {
		ui.Menu = true // keep a way back to this dialog
	}
	s.UI = *ui
	s.SetPref("Interface.VectorFont", strconv.Itoa(b2i(u.vectorFont)))
	for _, p := range uiPrefs {
		s.SetPref(p.key, strconv.Itoa(b2i(u.checks[p.key])))
	}
	s.SetPref("Interface.ExternalTextEditor", strings.TrimSpace(u.editor))
	s.SetPref("Interface.PartsPopularityThreshold", strconv.Itoa(int(u.popularity)))
	if n, err := strconv.Atoi(strings.TrimSpace(u.iconSize)); err == nil && n > 0 {
		s.SetPref("Interface.IconSize", strconv.Itoa(n))
	}
	s.Options["GROUP_ANNOTATIONS"] = u.annotations
	if u.d != nil {
		on := u.vectorFont && u.persistent
		if (drawingSetting(u.d.ed, "alwaysvectorfont") == "yes") != on {
			u.d.exec("SET VECTOR_FONT " + map[bool]string{true: "ON", false: "OFF"}[on] + ";")
		}
		if want := map[bool]string{true: "down", false: "up"}[u.verticalDown]; drawingSetting(u.d.ed, "verticaltext") != want {
			u.d.setVerticalText(want)
		}
	}
}

// setVerticalText changes the drawing's reading direction of vertical
// texts (an undoable change).
func (d *drawingTab) setVerticalText(v string) {
	e := d.ed
	if e.File.Drawing.Settings == nil {
		return
	}
	e.Change()
	for _, s := range e.File.Drawing.Settings.Settings {
		if s.Verticaltext.Set {
			s.Verticaltext.V = v
		}
	}
}

// --- Assign ---------------------------------------------------------------------

// assignDialog is ASSIGN's dialog, as Eagle's "Assign": the assignments
// by Key and Command, sorted by key and then modifiers; OK, New, Change,
// Del and Cancel. New and Change open "New key assignment" / "Change key
// assignment". The changes apply on OK.
type assignDialog struct {
	opened   bool
	assign   map[string]string // the assignments being edited
	selected string
	picked   bool // the first row was selected on opening
	edit     *keyEdit
}

// keyEdit is the New / Change key assignment dialog.
type keyEdit struct {
	title            string
	old              string // the key changed ("" for New)
	key              int32  // in keys()
	shift, ctrl, alt bool
	cmd              string
	err              string
	opened           bool
}

// assignKeys are the keys ASSIGN takes, in Eagle's list order (New lists
// an empty choice first).
var assignKeys = func() []string {
	var k []string
	for i := 1; i <= 12; i++ {
		k = append(k, fmt.Sprintf("F%d", i))
	}
	k = append(k, "BS")
	for c := '0'; c <= '9'; c++ {
		k = append(k, string(c))
	}
	for c := 'A'; c <= 'Z'; c++ {
		k = append(k, string(c))
	}
	return k
}()

func newAssignDialog() *assignDialog {
	as := &assignDialog{assign: map[string]string{}}
	for k, v := range editor.SharedSettings.Assign {
		as.assign[k] = v
	}
	return as
}

// keyLabel shows a normalized key ("SC+A") as Eagle's list does
// ("Shift+Ctrl+A").
func keyLabel(k string) string {
	mods, key, ok := strings.Cut(k, "+")
	if !ok {
		return k
	}
	var parts []string
	for _, m := range mods {
		parts = append(parts, map[rune]string{'S': "Shift", 'C': "Ctrl", 'A': "Alt", 'M': "Cmd"}[m])
	}
	return strings.Join(append(parts, key), "+")
}

// keyOrder sorts keys as Eagle's list: by the key, then the modifiers.
func keyOrder(keys []string) {
	split := func(k string) (string, string) {
		if m, key, ok := strings.Cut(k, "+"); ok {
			return key, m
		}
		return k, ""
	}
	sort.Slice(keys, func(i, j int) bool {
		a, am := split(keys[i])
		b, bm := split(keys[j])
		if a != b {
			return a < b
		}
		return am < bm
	})
}

func (as *assignDialog) draw(a *app) {
	if !as.opened {
		imgui.OpenPopupStr("Assign")
		as.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(452, 447), imgui.CondAppearing)
	if !beginModal("Assign", nil, 0) {
		a.assignDlg = nil
		return
	}
	var keys []string
	for k := range as.assign {
		keys = append(keys, k)
	}
	keyOrder(keys)
	if as.selected == "" && len(keys) > 0 && !as.picked {
		// Eagle opens the list with its first row selected.
		as.selected, as.picked = keys[0], true
	}
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	change := false
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY | imgui.TableFlagsResizable
	if beginQtList("##keys", 2, flags, imgui.Vec2{X: 0, Y: -foot}) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("Key", imgui.TableColumnFlagsWidthFixed, px(81), 0)
		imgui.TableSetupColumn("Command")
		imgui.TableHeadersRow()
		for _, k := range keys {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			sel := k == as.selected
			qtListRowText(sel)
			l := keyLabel(k)
			imgui.SetCursorPosX(imgui.CursorPosX() + imgui.ContentRegionAvail().X - imgui.CalcTextSize(l).X)
			if selectableV(l+"##"+k, sel, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowDoubleClick|imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				as.selected = k
				change = imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft)
			}
			if listKeyboard(k == keys[0]) {
				as.selected = k
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(as.assign[k])
			qtListRowTextEnd(sel)
		}
		endQtList()
	}
	// OK, New, Change, Del, Cancel across the bottom.
	bw := px(78)
	gap := (imgui.ContentRegionAvail().X - 5*bw) / 4
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || enterPressed() {
		editor.SharedSettings.Assign = as.assign
		close = true
	}
	imgui.SameLineV(0, gap)
	if dialogButton("New", imgui.Vec2{X: bw, Y: 0}) {
		as.edit = &keyEdit{title: "New key assignment"}
	}
	imgui.SameLineV(0, gap)
	if (dialogButton("Change", imgui.Vec2{X: bw, Y: 0}) || change) && as.selected != "" {
		as.edit = newKeyEdit(as.selected, as.assign[as.selected])
	}
	imgui.SameLineV(0, gap)
	if dialogButton("Del", imgui.Vec2{X: bw, Y: 0}) && as.selected != "" {
		delete(as.assign, as.selected)
		as.selected = ""
	}
	imgui.SameLineV(0, gap)
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || (escPressed() && as.edit == nil) {
		close = true
	}
	if as.edit != nil && !as.edit.draw(as) {
		as.edit = nil
	}
	if close {
		imgui.CloseCurrentPopup()
		a.assignDlg = nil
	}
	imgui.EndPopup()
}

// keys are the choices of the Key list: New has an empty one first.
func (ke *keyEdit) keys() []string {
	if ke.old == "" {
		return append([]string{""}, assignKeys...)
	}
	return assignKeys
}

// newKeyEdit fills the Change dialog from an assignment.
func newKeyEdit(k, cmd string) *keyEdit {
	ke := &keyEdit{title: "Change key assignment", old: k, cmd: cmd}
	mods, key, ok := strings.Cut(k, "+")
	if !ok {
		key, mods = mods, ""
	}
	for i, x := range ke.keys() {
		if x == key {
			ke.key = int32(i)
		}
	}
	ke.shift, ke.ctrl, ke.alt = strings.Contains(mods, "S"), strings.Contains(mods, "C"), strings.Contains(mods, "A")
	return ke
}

// draw shows the New / Change key assignment dialog; it reports whether it
// stays open.
func (ke *keyEdit) draw(as *assignDialog) bool {
	if !ke.opened {
		imgui.OpenPopupStr(ke.title)
		ke.opened = true
	}
	if !beginModal(ke.title, nil, imgui.WindowFlagsAlwaysAutoResize) {
		return false
	}
	keys := ke.keys()
	// Eagle's layout, from the dialog's inside top left: the Key and
	// Modifier group frames at 32, 44 high, the command at 82 and 102,
	// the buttons at 143.
	org := imgui.CursorScreenPos().Sub(imgui.CurrentStyle().WindowPadding())
	at := func(x, y float32) { imgui.SetCursorScreenPos(org.Add(imgui.Vec2{X: px(x), Y: px(y)})) }
	at(11, 11)
	imgui.TextUnformatted("Key")
	at(11, 32)
	beginGroupBox("##keygroup", imgui.Vec2{X: px(70), Y: px(44)})
	at(21, 40)
	imgui.SetNextItemWidth(px(50))
	comboStrarr("##key", &ke.key, keys, int32(len(keys)))
	endGroupBox()
	at(87, 11)
	imgui.TextUnformatted("Modifier")
	at(87, 32)
	beginGroupBox("##modgroup", imgui.Vec2{X: px(150), Y: px(44)})
	at(97, 45)
	checkbox("Shift", &ke.shift)
	at(148, 45)
	checkbox("Ctrl", &ke.ctrl)
	at(192, 45)
	checkbox("Alt", &ke.alt)
	endGroupBox()
	at(11, 82)
	imgui.TextUnformatted("Assigned command")
	at(11, 102)
	imgui.SetNextItemWidth(px(226))
	imgui.InputTextWithHint("##assigned", "", &ke.cmd, 0, nil)
	noteField("field:Assigned command", ke.cmd)
	by := float32(143)
	if ke.err != "" {
		at(11, 132)
		imgui.PushTextWrapPosV(imgui.CursorPosX() + px(226))
		imgui.TextUnformatted(ke.err)
		imgui.PopTextWrapPos()
		by = (imgui.CursorScreenPos().Y-org.Y)/px(1) + 6
	}
	open := true
	at(73, by)
	if dialogButton("OK", imgui.Vec2{X: px(80), Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive()) {
		key := keys[ke.key]
		mods := ""
		for _, m := range []struct {
			on bool
			c  string
		}{{ke.shift, "S"}, {ke.ctrl, "C"}, {ke.alt, "A"}} {
			if m.on {
				mods += m.c
			}
		}
		spec := key
		if mods != "" {
			spec = mods + "+" + key
		}
		k, err := editor.NormalizeKey(spec)
		switch {
		case key == "":
			ke.err = "Please select a key."
		case err != nil:
			ke.err = err.Error()
		case len(key) == 1 && !ke.ctrl && !ke.alt:
			// Letters and digits need Ctrl or Alt (Eagle's help).
			ke.err = "A letter or digit key needs Ctrl or Alt."
		default:
			if ke.old != "" {
				delete(as.assign, ke.old)
			}
			as.assign[k] = strings.TrimSpace(ke.cmd)
			as.selected = k
			open = false
		}
	}
	at(159, by)
	if dialogButton("Cancel", imgui.Vec2{X: px(78), Y: 0}) || escPressed() {
		open = false
	}
	if !open {
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
	return open
}
