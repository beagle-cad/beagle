package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/autoroute"
	"beagle/internal/editor"
	"beagle/internal/rules"
)

// The autorouter follows Eagle 9.6.1's dialogs: the Autorouter Main Setup
// (preferred directions, effort, grid, threads); Continue... opens the
// Routing Variants Dialog with the variants waiting, and Start routes them
// in parallel while the board window shows the selected one. Evaluate
// leaves the selected variant on the board to look at; AUTO then offers to
// continue the job.

// autoDialog is the Autorouter Main Setup.
type autoDialog struct {
	opened  bool
	params  *autoroute.Params
	signals []string
	layers  []int // copper layers of the layer setup
	path    string
	err     string
	// cont continues the job kept by Evaluate (Eagle: "Continue existing
	// job (Best of 4: Route: 100.0%)").
	cont bool
}

// autoThreads is the "Maximum number of running threads".
var autoThreads = runtime.NumCPU()

// ShowAutorouter opens the Autorouter Main Setup (editor.AutorouterUI).
func (d *drawingTab) ShowAutorouter(e *editor.Editor, signals []string) {
	b := e.File.Drawing.Board
	ad := &autoDialog{params: autoroute.FromBoard(b).WithDefaults(), signals: signals}
	r := rules.New()
	if b.Designrules != nil {
		r = rules.FromEagle(b.Designrules)
	}
	for _, s := range strings.FieldsFunc(string(r.Get("layerSetup")), func(c rune) bool { return c < '0' || c > '9' }) {
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= 16 {
			ad.layers = append(ad.layers, n)
		}
	}
	if len(ad.layers) == 0 {
		ad.layers = []int{1, 16}
	}
	if e.Path != "" {
		ad.path = strings.TrimSuffix(e.Path, ".brd") + ".ctl"
	}
	ad.cont = d.keptJob() != nil
	d.autoDlg = ad
}

// keptJob is the job Evaluate left (its variants finished), or nil.
func (d *drawingTab) keptJob() *variantsDialog {
	if j := d.autoJob; j != nil && j.hidden {
		return j
	}
	return nil
}

// prefDirs are the preferred direction choices (parameter value, label),
// in the order of Eagle's list.
var prefDirs = []struct{ value, label string }{
	{"-", "-"}, {"|", "|"}, {"/", "/"}, {`\`, `\`}, {"*", "*"}, {"0", "N/A"}, {"a", "Auto"},
}

var efforts = []string{"Low", "Medium", "High"}

func (ad *autoDialog) draw(d *drawingTab) {
	const title = "Autorouter Main Setup"
	if !ad.opened {
		imgui.OpenPopupStr(title)
		ad.opened = true
	}
	// Eagle's layout, 650 x 372 inside, no smaller (the positions below are
	// inside the window).
	imgui.SetNextWindowSizeV(dialogSize(666, 411), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		ad.opened = false
		return
	}
	pad := imgui.CurrentStyle().WindowPadding()
	start := imgui.CursorPos()
	at := func(x, y float32) {
		imgui.SetCursorPos(imgui.Vec2{X: start.X - pad.X + px(x), Y: start.Y - pad.Y + px(y)})
	}
	// The buttons at the bottom right: from the window's own edges (under
	// imgui's title bar in a single window, too).
	atCorner := func(fromRight, fromBottom float32) {
		imgui.SetCursorPos(imgui.Vec2{X: imgui.WindowWidth() - px(fromRight), Y: imgui.WindowHeight() - px(fromBottom)})
	}
	p := ad.params
	kept := d.keptJob()
	locked := kept != nil && ad.cont // the kept job's settings stay

	// Preferred directions of all 16 layers, in two columns of rows 32
	// apart, in a frame with its title above it.
	imgui.BeginDisabledV(locked)
	at(26, 19)
	imgui.TextUnformatted("Preferred Directions")
	at(20, 41)
	imgui.BeginChildStrV("prefdirs", imgui.Vec2{X: px(308), Y: px(266)}, imgui.ChildFlagsBorders,
		imgui.WindowFlagsNoScrollbar|imgui.WindowFlagsNoScrollWithMouse)
	for row := 0; row < 8; row++ {
		for col := 0; col < 2; col++ {
			l := row + 1 + 8*col
			y := px(float32(7 + 32*row))
			imgui.SetCursorPos(imgui.Vec2{X: px(float32(10 + 149*col)), Y: y})
			name := fmt.Sprintf("PrefDir.%d", l)
			cur := p.Get("Default", name)
			label := "N/A"
			for _, pd := range prefDirs {
				if pd.value == cur {
					label = pd.label
				}
			}
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(fmt.Sprintf("%d %s", l, d.layerName(l)))
			imgui.SetCursorPos(imgui.Vec2{X: px(float32(89 + 153*col)), Y: y})
			imgui.SetNextItemWidth(px(56))
			if beginCombo(fmt.Sprintf("##pd%d", l), label) {
				for _, pd := range prefDirs {
					if selectableV(pd.label+fmt.Sprintf("##pd%d", l), pd.value == cur, 0, imgui.Vec2{}) {
						p.Set("Default", name, pd.value)
					}
				}
				imgui.EndCombo()
			}
		}
	}
	imgui.EndChild()
	imgui.EndDisabled()
	at(335, 35)
	imgui.PushTextWrapPosV(imgui.CursorPosX() + px(280))
	imgui.TextWrapped("The board is routed with several sets of parameters, as many as the " +
		"Effort asks for, when the Routing Grid or the Preferred Directions are Auto. " +
		"They run in parallel on the processor's cores.")
	imgui.PopTextWrapPos()
	imgui.BeginDisabledV(locked)
	eff, _ := strconv.Atoi(p.Get("Default", "Efforts"))
	eff = max(0, min(eff, 2))
	// Effort's label left of its combo, the check boxes under the combo,
	// the rows below at the left.
	at(409-imgui.CalcTextSize("Effort").X, 111)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Effort")
	at(414, 111)
	imgui.SetNextItemWidth(px(215))
	if beginCombo("##effort", efforts[eff]) {
		for i, s := range efforts {
			if selectableV(s, i == eff, 0, imgui.Vec2{}) {
				p.Set("Default", "Efforts", strconv.Itoa(i))
			}
		}
		imgui.EndCombo()
	}
	row := float32(140) // the next row's top
	check := func(label, key string) bool {
		on := p.Get("Default", key) != "0"
		at(417, row)
		row += 19
		if checkbox(label, &on) {
			p.Set("Default", key, map[bool]string{true: "1", false: "0"}[on])
		}
		return on
	}
	if !check("Auto grid selection", "AutoGrid") {
		// Without automatic grids, the one routing grid (in its unit).
		g, gu := gridUnit(p.Get("Default", "RoutingGrid"))
		at(409-imgui.CalcTextSize("Routing Grid").X, row+3)
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted("Routing Grid")
		at(414, row+3)
		row += 32
		imgui.SetNextItemWidth(px(80))
		if imgui.InputTextWithHint("##routinggrid", "", &g, 0, nil) {
			if _, err := strconv.ParseFloat(strings.TrimSpace(g), 64); err == nil {
				p.Set("Default", "RoutingGrid", strings.TrimSpace(g)+gu)
			}
		}
		noteField("field:Routing Grid", g)
		imgui.SameLine()
		imgui.TextUnformatted(gu)
	}
	check("Variant with TopRouter", "TopRouterVariant")
	row += 3
	t := int32(autoThreads)
	at(335, row)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Maximum number of running threads")
	at(570, row)
	row += 32
	imgui.SetNextItemWidth(px(55))
	if spinInt("##threads", &t, 1) {
		autoThreads = int(max(1, min(t, 256)))
	}
	// Beagle's own (SET AUTOROUTE_RETRIES): extra attempts per variant
	// while connections are left; 0 is one attempt, as Eagle makes.
	rt := int32(d.ed.AutorouteRetries())
	at(335, row)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Retries per variant (Beagle)")
	at(570, row)
	row += 32
	imgui.SetNextItemWidth(px(55))
	if spinInt("##retries", &rt, 1) {
		d.ed.SetAutorouteRetries(int(max(0, min(rt, 100))))
	}
	imgui.EndDisabled()
	if kept != nil {
		best := 0.0
		for _, v := range kept.job.Live.Variants() {
			best = max(best, v.Percent)
		}
		at(335, row)
		checkbox(fmt.Sprintf("Continue existing job (Best of %d: Route: %.1f%%)", len(kept.job.Live.Variants()), best), &ad.cont)
	}
	at(503, 282)
	if dialogButton("Load...", imgui.Vec2{X: px(50), Y: 0}) {
		if nativeDialogs {
			if f, ok := openFileDialog("Load autorouter parameters", filterFor(".ctl", "Autorouter parameters"), startDir(d.ed.Path)); ok {
				ad.path = f
			}
		}
		ad.load()
	}
	at(559, 282)
	if dialogButton("Save as...", imgui.Vec2{X: px(71), Y: 0}) {
		if nativeDialogs {
			if f, ok := saveFileDialog("Save autorouter parameters", filterFor(".ctl", "Autorouter parameters"), startDir(d.ed.Path), "", ".ctl"); ok {
				ad.path = f
			}
		}
		if err := os.WriteFile(ad.path, p.FormatCTL(), 0o644); err != nil {
			ad.err = err.Error()
		}
	}
	// Beagle's messages under the frame.
	at(20, 312)
	if ad.err != "" {
		imgui.TextColored(imgui.Vec4{X: 0.8, Y: 0.1, Z: 0.1, W: 1}, ad.err)
	} else if len(ad.signals) > 0 {
		imgui.TextDisabled(fmt.Sprintf("Routing the %d selected signals", len(ad.signals)))
	}
	// Continue... (82), Select and Cancel (78) at the bottom right.
	atCorner(261, 38)
	if defaultButton("Continue...", imgui.Vec2{X: px(82), Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive()) {
		ad.next(d)
		imgui.EndPopup()
		return
	}
	atCorner(173, 38)
	imgui.BeginDisabledV(locked)
	if dialogButton("Select", imgui.Vec2{X: px(78), Y: 0}) {
		// Signals are picked on the board; the semicolon (or Go) reopens
		// this dialog with them.
		d.ed.SetAutorouterParams(p)
		ad.close(d)
		d.status = "Click the airwires or tracks of the signals to route, then type ; to route them"
	}
	imgui.EndDisabled()
	atCorner(89, 38)
	if dialogButton("Cancel", imgui.Vec2{X: px(78), Y: 0}) || escPressed() {
		ad.close(d)
		d.ed.Cancel()
	}
	imgui.EndPopup()
}

// next is Continue...: the Routing Variants Dialog, with the variants
// waiting for Start (or the job kept by Evaluate, to continue).
func (ad *autoDialog) next(d *drawingTab) {
	if kept := d.keptJob(); kept != nil {
		if ad.cont {
			kept.hidden, kept.opened = false, false
			ad.close(d)
			return
		}
		kept.job.Cancel()
		d.autoJob = nil
	}
	d.ed.SetAutorouterParams(ad.params)
	job, err := d.ed.PrepareAutoroute(ad.signals, autoThreads)
	if err != nil {
		ad.err = err.Error()
		return
	}
	d.autoJob = &variantsDialog{job: job}
	ad.close(d)
}

func (ad *autoDialog) load() {
	data, err := os.ReadFile(ad.path)
	if err != nil {
		ad.err = err.Error()
		return
	}
	ad.params = autoroute.ParseCTL(data, ad.params)
	ad.err = ""
}

func (ad *autoDialog) close(d *drawingTab) {
	imgui.CloseCurrentPopup()
	d.autoDlg = nil
}

// layerName is a layer's name in the drawing.
func (d *drawingTab) layerName(n int) string {
	if l, ok := d.canvas.Layers[n]; ok && l.Name != "" {
		return l.Name
	}
	if n >= 2 && n <= 15 {
		return fmt.Sprintf("Route%d", n)
	}
	return ""
}

// variantsDialog follows an autorouter job: the variants with their
// progress; the selected one is drawn on the board as it routes.
type variantsDialog struct {
	opened bool
	job    *editor.AutorouteJob
	sel    int
	hidden bool // Evaluate: closed, the selected variant shown on the board
	err    string
	more   bool // >>: the selected variant's parameters are shown
}

// variantLine is a variant's line as Eagle writes it ("3 completed
// Optimize4:  100.0%  Vias: 120", "1 waiting    0.0%  Vias: 0").
func variantLine(i int, v autoroute.VariantStatus) string {
	var line string
	switch v.State {
	case autoroute.Waiting:
		line = fmt.Sprintf("%d waiting %6.1f%%  Vias: %d", i+1, v.Percent, v.Vias)
	case autoroute.Cancelled:
		line = fmt.Sprintf("%d stopped %s: %6.1f%%  Vias: %d", i+1, v.Pass, v.Percent, v.Vias)
	default:
		line = fmt.Sprintf("%d %s %s: %6.1f%%  Vias: %d", i+1, v.State, v.Pass, v.Percent, v.Vias)
	}
	if v.TopRouter {
		line += " (TopRouter)"
	}
	return line
}

func (vd *variantsDialog) draw(d *drawingTab) {
	if vd.hidden {
		return
	}
	const title = "Routing Variants Dialog"
	if !vd.opened {
		imgui.OpenPopupStr(title)
		vd.opened = true
	}
	// Eagle's sizes: 400x390, and 1096 wide with the parameters (>>).
	if vd.more {
		imgui.SetNextWindowSizeV(imgui.Vec2{X: px(1096), Y: px(466)}, imgui.CondAlways)
	} else {
		imgui.SetNextWindowSizeV(imgui.Vec2{X: px(400), Y: px(390)}, imgui.CondAlways)
	}
	if !beginModal(title, nil, 0) {
		vd.opened = false
		return
	}
	live := vd.job.Live
	vs := live.Variants()
	started := vd.job.Started()
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	listW := float32(0)
	if vd.more {
		listW = 340
	}
	imgui.BeginChildStrV("##variantsframe", imgui.Vec2{X: listW, Y: -foot}, 0, imgui.WindowFlagsNoScrollbar)
	edit := vd.more && !started // Duplicate and Delete under the list
	listH := imgui.ContentRegionAvail().Y - imgui.TextLineHeightWithSpacing() - 4
	if edit {
		listH -= imgui.FrameHeight() + 2*imgui.CurrentStyle().WindowPadding().Y + 4*imgui.CurrentStyle().ItemSpacing().Y + 8
	}
	imgui.TextUnformatted("Routing Variants")
	if imgui.BeginListBoxV("##variants", imgui.Vec2{X: -1, Y: listH}) {
		for i, v := range vs {
			if selectableV(variantLine(i, v)+"##v"+strconv.Itoa(i), i == vd.sel, 0, imgui.Vec2{}) {
				vd.sel = i
				live.Watch.Store(int32(i))
			}
			if imgui.IsItemHovered() {
				tooltip(v.Name)
			}
		}
		imgui.EndListBox()
	}
	imgui.TextUnformatted("Percentage may decrease after final processing of polygons.")
	if edit {
		imgui.Spacing()
		imgui.BeginChildStrV("##dupdel", imgui.Vec2{X: -1, Y: imgui.FrameHeight() + 2*imgui.CurrentStyle().WindowPadding().Y}, imgui.ChildFlagsBorders, imgui.WindowFlagsNoScrollbar)
		bw := (imgui.ContentRegionAvail().X - imgui.CurrentStyle().ItemSpacing().X) / 2
		if dialogButton("Duplicate", imgui.Vec2{X: bw, Y: 0}) {
			vd.job.DuplicateVariant(vd.sel)
		}
		imgui.SameLine()
		if dialogButton("Delete", imgui.Vec2{X: bw, Y: 0}) {
			vd.job.DeleteVariant(vd.sel)
			vd.sel = min(vd.sel, len(vd.job.Live.Variants())-1)
		}
		imgui.EndChild()
	}
	imgui.EndChild()
	if vd.more {
		imgui.SameLine()
		imgui.BeginChildStrV("##params", imgui.Vec2{X: 0, Y: -foot}, 0, 0)
		vd.paramsPanel(d)
		imgui.EndChild()
	}
	if vd.err != "" {
		imgui.TextColored(imgui.Vec4{X: 0.8, Y: 0.1, Z: 0.1, W: 1}, vd.err)
	}
	bw := float32(80)
	sz := imgui.Vec2{X: bw, Y: 0}
	imgui.SetCursorPosX(imgui.WindowWidth() - 4*bw - 3*imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	enter := enterPressed() && !imgui.IsAnyItemActive()
	imgui.BeginDisabledV(!started)
	if dialogButton("End Job", sz) || (started && enter) {
		// The selected variant goes on the board; the others are stopped.
		if err := vd.job.Finish(vd.sel); err != nil {
			vd.err = err.Error()
		} else {
			vd.close(d)
		}
	}
	imgui.EndDisabled()
	imgui.SameLine()
	if !started {
		if dialogButton("Start", sz) || enter {
			vd.job.Start()
		}
	} else if dialogButton("Evaluate", sz) {
		// The dialog closes; the selected variant stays on the board, and
		// AUTO offers to continue the job.
		vd.hidden = true
		imgui.CloseCurrentPopup()
		d.ed.Cancel()
	}
	imgui.SameLine()
	// >> shows the selected variant's parameters (Eagle: the dialog
	// widens, the button reads <<).
	label := ">>"
	if vd.more {
		label = "<<"
	}
	if dialogButton(label, sz) {
		vd.more = !vd.more
	}
	imgui.SameLine()
	if dialogButton("Cancel", sz) || escPressed() {
		vd.job.Cancel()
		vd.close(d)
	}
	imgui.EndPopup()
}

func (vd *variantsDialog) close(d *drawingTab) {
	imgui.CloseCurrentPopup()
	d.autoJob = nil
	d.ed.Cancel()
}

// progress is the watched variant's line for the status bar and the window
// title ("Optimize2: 99.0% Vias: 200 Conn: 100/99/1").
func (vd *variantsDialog) progress() (string, float64) {
	vs := vd.job.Live.Variants()
	if vd.sel >= len(vs) {
		return "", 0
	}
	v := vs[vd.sel]
	return fmt.Sprintf("%s: %.1f%%  Vias: %d  Conn: %d/%d/%d", v.Pass, v.Percent, v.Vias,
		v.Connections, v.Connections-v.Unrouted, v.Unrouted), v.Percent
}

// liveTracks draws the tracks of the variant being watched while the
// autorouter runs, in the layers' colors, over the board.
func (d *drawingTab) liveTracks(dl *imgui.DrawList) {
	j := d.autoJob
	if j == nil {
		return
	}
	tr := j.job.Live.Tracks()
	if tr == nil {
		return
	}
	s := float32(d.canvas.Scale)
	for _, w := range tr.Wires {
		th := max(1, float32(w.Width)*s)
		dl.AddLineArgs(d.toScreen(w.A), d.toScreen(w.B), d.layerColorAlpha(w.Layer, 0.8), th)
	}
	// Vias as on the board (Eagle's live board shows them full size, with
	// the drill hole).
	via := d.layerColorAlpha(18, 1)
	hole := d.canvasBackground()
	for _, v := range tr.Vias {
		c := d.toScreen(v.At)
		dl.AddCircleFilled(c, max(2, float32(v.Dia/2)*s), via)
		if r := float32(v.Drill/2) * s; r >= 1 {
			dl.AddCircleFilled(c, r, hole)
		}
	}
}

// layerColorAlpha is a layer's color with an alpha.
func (d *drawingTab) layerColorAlpha(n int, a float32) uint32 {
	c := d.canvas.Palette.Color(d.canvas.Layers[n].Color)
	return imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: float32(c.R) / 255, Y: float32(c.G) / 255, Z: float32(c.B) / 255, W: a})
}

// RunAutoroute starts routing in the background and opens the Routing
// Variants dialog (editor.AutorouteJobUI: AUTO;).
func (d *drawingTab) RunAutoroute(e *editor.Editor, signals []string) error {
	job, err := e.StartAutoroute(signals, autoThreads)
	if err != nil {
		return err
	}
	d.autoJob = &variantsDialog{job: job}
	return nil
}

// openAutorouter opens the Autorouter Main Setup when AUTO starts without
// a semicolon, as Eagle does.
func (d *drawingTab) openAutorouter(text string) {
	if strings.TrimSpace(text) != "" && !strings.HasSuffix(strings.TrimSpace(text), ";") && lastStatement(text) == "AUTO" && d.ed.Active() == "AUTO" {
		d.ShowAutorouter(d.ed, nil)
	}
}

// The Costs group's fields, in Eagle's two columns; Avoid is the Route
// pass's only.
var passCosts = [2][]struct{ label, name string }{
	{{"Via", "cfVia"}, {"NonPref", "cfNonPref"}, {"ChangeDir", "cfChangeDir"}, {"OrthStep", "cfOrthStep"},
		{"DiagStep", "cfDiagStep"}, {"ExtdStep", "cfExtdStep"}, {"BonusStep", "cfBonusStep"}},
	{{"MalusStep", "cfMalusStep"}, {"PadImpact", "cfPadImpact"}, {"SmdImpact", "cfSmdImpact"},
		{"BusImpact", "cfBusImpact"}, {"Hugging", "cfHugging"}, {"Polygon", "cfPolygon"}, {"Avoid", "cfAvoid"}},
}

// passMaximum are the Maximum group's fields; the ripup ones are the Route
// pass's only.
var passMaximum = []struct{ label, name string }{
	{"Via", "mnVias"}, {"Segments", "mnSegments"}, {"ExtdSteps", "mnExtdSteps"},
	{"RipupLevel", "mnRipupLevel"}, {"RipupSteps", "mnRipupSteps"}, {"RipupTotal", "mnRipupTotal"},
}

// paramsPanel shows the selected variant's parameter set as Eagle's
// expanded Routing Variants dialog (>>): the tabs General, Busses, Route
// and the Optimize passes. Before Start the values can be changed; while
// it routes they are read-only.
func (vd *variantsDialog) paramsPanel(d *drawingTab) {
	p := vd.job.VariantParams(vd.sel)
	if p == nil {
		return
	}
	ro := vd.job.Started()
	changed := false
	set := func(pass, name, v string) {
		p.Set(pass, name, v)
		changed = true
	}
	field := func(id, pass, name string, w float32) {
		v := p.Get(pass, name)
		imgui.SetNextItemWidth(w)
		if imgui.InputTextWithHint("##"+id, "", &v, imgui.InputTextFlagsCharsDecimal, nil) {
			set(pass, name, strings.TrimSpace(v))
		}
		noteField("field:"+id, v)
	}
	imgui.BeginDisabledV(ro)
	if imgui.BeginTabBar("##passes") {
		if beginTabItem("General") {
			vd.generalTab(d, p, set)
			imgui.EndTabItem()
		}
		var passes []string
		for _, ps := range p.Passes {
			if ps.Name != "Default" && ps.Name != "Follow-me" {
				passes = append(passes, ps.Name)
			}
		}
		for _, name := range passes {
			if !beginTabItem(name) {
				continue
			}
			route := name == "Route"
			// Layer Costs: cfBase per layer, in two columns.
			imgui.BeginGroup()
			imgui.TextUnformatted("Layer Costs")
			imgui.BeginChildStrV("##layercosts"+name, imgui.Vec2{X: px(272), Y: px(270)}, imgui.ChildFlagsBorders, 0)
			for row := 0; row < 8; row++ {
				for col := 0; col < 2; col++ {
					l := row + 1 + 8*col
					if col == 1 {
						imgui.SameLineV(px(135), 0)
					}
					imgui.AlignTextToFramePadding()
					imgui.TextUnformatted(fmt.Sprintf("%d %s", l, d.layerName(l)))
					imgui.SameLineV(float32(88+135*col), 0)
					field(fmt.Sprintf("%s cfBase.%d", name, l), name, fmt.Sprintf("cfBase.%d", l), 38)
				}
			}
			imgui.EndChild()
			imgui.EndGroup()
			imgui.SameLine()
			imgui.BeginGroup()
			imgui.TextUnformatted("Costs")
			imgui.BeginChildStrV("##costs"+name, imgui.Vec2{X: px(240), Y: px(270)}, imgui.ChildFlagsBorders, 0)
			for row := 0; row < 7; row++ {
				for col := 0; col < 2; col++ {
					c := passCosts[col][row]
					if c.name == "cfAvoid" && !route {
						continue
					}
					if col == 1 {
						imgui.SameLineV(px(120), 0)
					}
					imgui.AlignTextToFramePadding()
					imgui.TextUnformatted(c.label)
					imgui.SameLineV(float32(75+120*col), 0)
					field(name+" "+c.label, name, c.name, 38)
				}
			}
			imgui.EndChild()
			imgui.EndGroup()
			imgui.SameLine()
			imgui.BeginGroup()
			imgui.TextUnformatted("Maximum")
			imgui.BeginChildStrV("##maximum"+name, imgui.Vec2{X: 0, Y: px(220)}, imgui.ChildFlagsBorders, 0)
			for i, m := range passMaximum {
				if i >= 3 && !route {
					break
				}
				imgui.AlignTextToFramePadding()
				imgui.TextUnformatted(m.label)
				imgui.SameLineV(px(75), 0)
				field(name+" max "+m.label, name, m.name, 54)
			}
			imgui.EndChild()
			ps := p.Pass(name)
			active := ps != nil && ps.Active
			if checkbox("Active##"+name, &active) && ps != nil {
				ps.Active = active
				changed = true
			}
			// Add (Route and the Optimize passes) puts another Optimize
			// pass at the end; Del (Optimize passes) removes this one.
			if route || strings.HasPrefix(name, "Optimize") {
				if dialogButton("Add##"+name, imgui.Vec2{X: px(66), Y: 0}) {
					vd.addOptimize(p)
					changed = true
				}
			}
			if strings.HasPrefix(name, "Optimize") {
				imgui.SameLine()
				if dialogButton("Del##"+name, imgui.Vec2{X: px(66), Y: 0}) {
					vd.delPass(p, name)
					changed = true
				}
			}
			imgui.EndGroup()
			imgui.EndTabItem()
		}
		imgui.EndTabBar()
	}
	imgui.EndDisabled()
	if changed {
		vd.job.SetVariantParams(vd.sel, p)
	}
}

// generalTab: the preferred directions of the 16 layers, the routing grid
// and the via shape, Load... and Save as... (a .ctl file).
func (vd *variantsDialog) generalTab(d *drawingTab, p *autoroute.Params, set func(pass, name, v string)) {
	imgui.BeginGroup()
	imgui.TextUnformatted("Preferred Directions")
	imgui.BeginChildStrV("##prefdirs", imgui.Vec2{X: px(296), Y: px(270)}, imgui.ChildFlagsBorders, 0)
	for row := 0; row < 8; row++ {
		for col := 0; col < 2; col++ {
			l := row + 1 + 8*col
			name := fmt.Sprintf("PrefDir.%d", l)
			cur := p.Get("Default", name)
			label := cur
			for _, pd := range prefDirs {
				if pd.value == cur {
					label = pd.label
				}
			}
			if col == 1 {
				imgui.SameLineV(px(148), 0)
			}
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(fmt.Sprintf("%d %s", l, d.layerName(l)))
			imgui.SameLineV(float32(88+148*col), 0)
			imgui.SetNextItemWidth(px(52))
			if beginCombo(fmt.Sprintf("##vpd%d", l), label) {
				for _, pd := range prefDirs {
					if selectableV(pd.label+fmt.Sprintf("##vpd%d", l), pd.value == cur, 0, imgui.Vec2{}) {
						set("Default", name, pd.value)
					}
				}
				imgui.EndCombo()
			}
		}
	}
	imgui.EndChild()
	imgui.EndGroup()
	imgui.SameLine()
	imgui.BeginGroup()
	imgui.Dummy(imgui.Vec2{X: px(1), Y: imgui.TextLineHeightWithSpacing()})
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Routing Grid")
	imgui.SameLine()
	grid, gu := gridUnit(p.Get("Default", "RoutingGrid"))
	imgui.SetNextItemWidth(px(260))
	if imgui.InputTextWithHint("##vgrid", "", &grid, imgui.InputTextFlagsCharsDecimal, nil) {
		set("Default", "RoutingGrid", strings.TrimSpace(grid)+gu)
	}
	noteField("field:Routing Grid", grid)
	imgui.SameLine()
	imgui.TextUnformatted(gu)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Via Shape")
	imgui.SameLine()
	shapes := []string{"Round", "Octagon"}
	cur := int32(0)
	if p.Get("Default", "tpViaShape") == "octagon" {
		cur = 1
	}
	imgui.SetNextItemWidth(px(260))
	if comboStrarr("##vshape", &cur, shapes, 2) {
		set("Default", "tpViaShape", strings.ToLower(shapes[cur]))
	}
	imgui.Dummy(imgui.Vec2{X: px(1), Y: px(150)})
	if dialogButton("Load...", imgui.Vec2{}) && nativeDialogs {
		if f, ok := openFileDialog("Load", filterFor(".ctl", "Autorouter control files"), startDir(d.ed.Path)); ok {
			if data, err := os.ReadFile(f); err == nil {
				vd.job.SetVariantParams(vd.sel, autoroute.ParseCTL(data, p))
			} else {
				vd.err = err.Error()
			}
		}
	}
	imgui.SameLine()
	if dialogButton("Save as...", imgui.Vec2{}) && nativeDialogs {
		if f, ok := saveFileDialog("Save as", filterFor(".ctl", "Autorouter control files"), startDir(d.ed.Path), "", ".ctl"); ok {
			if err := os.WriteFile(f, p.FormatCTL(), 0o644); err != nil {
				vd.err = err.Error()
			}
		}
	}
	imgui.EndGroup()
}

// addOptimize adds a pass Optimize<n+1> after the last one, referring to
// it.
func (vd *variantsDialog) addOptimize(p *autoroute.Params) {
	last, n := "Route", 0
	for _, ps := range p.Passes {
		var k int
		if _, err := fmt.Sscanf(ps.Name, "Optimize%d", &k); err == nil && k > n {
			n, last = k, ps.Name
		}
	}
	p.Passes = append(p.Passes, &autoroute.Pass{Name: fmt.Sprintf("Optimize%d", n+1), Refer: last, Active: true,
		Values: map[string]string{}})
}

// delPass removes a pass; the passes that referred to it refer to its own
// reference.
func (vd *variantsDialog) delPass(p *autoroute.Params, name string) {
	var gone *autoroute.Pass
	var keep []*autoroute.Pass
	for _, ps := range p.Passes {
		if ps.Name == name {
			gone = ps
			continue
		}
		keep = append(keep, ps)
	}
	if gone == nil {
		return
	}
	for _, ps := range keep {
		if ps.Refer == name {
			ps.Refer = gone.Refer
			for k, v := range gone.Values {
				if _, own := ps.Values[k]; !own {
					ps.Values[k] = v
				}
			}
		}
	}
	p.Passes = keep
}

// canvasBackground is the canvas's background color (palette entry 0).
func (d *drawingTab) canvasBackground() uint32 {
	c := d.canvas.Palette.Color(0)
	return imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: float32(c.R) / 255, Y: float32(c.G) / 255, Z: float32(c.B) / 255, W: 1})
}

// gridUnit splits a routing grid value ("25mil", "0.5mm") into the number
// and its unit, as Eagle's dialogs show them (the value in the unit it was
// written in: a metric variant's grid in mm); mil when it has none.
func gridUnit(v string) (string, string) {
	v = strings.TrimSpace(v)
	for _, u := range []string{"mil", "mm", "mic", "inch"} {
		if strings.HasSuffix(v, u) {
			return strings.TrimSuffix(v, u), u
		}
	}
	return v, "mil"
}
