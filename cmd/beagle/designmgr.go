package main

import (
	"fmt"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// The Design Manager panel as Eagle 9.6.1's: a row with the Browser and Filter tabs
// and two toggles (Select on board, Zoom to selection: what is picked in
// a list becomes the drawing's selection and the view goes to it); the
// Browser's View combo (Devices, Signals, Groups in a board; Parts, Nets,
// Groups in a schematic) over its lists, each with its title, "N of M
// shown (k selected)", a search field and its "..." menu (Select all,
// Select none); the rows picked in a list choose the next list's rows.
// A right click on a device or a signal offers Eagle's commands for it;
// a double click opens the object's Properties. The Filter tab composes
// a filter expression (FILTER RUN), shows its results and saves it in
// the drawing.

type dmState struct {
	filterTab  bool
	noSelect   bool // Select on board off
	noZoom     bool // Zoom to selection off
	view       string
	sel        map[string][]map[string]bool // by view: each list's rows picked
	anchor     map[string]string
	fit        map[string]int // Size all columns to fit: a new layout of the list
	search     map[string]string
	menuPane   int
	menuRow    string
	crits      []dmCrit
	expr       string
	exprTyped  bool // the expression typed by hand (the composer is not used)
	results    []editor.Ref
	resultErr  string
	saveAs     string
	resultSel  map[int]bool
	filterName string
}

type dmCrit struct {
	typ, op, target string
	or              bool // OR with the criterion before (AND otherwise)
	level           int  // indent: a row deeper than the one before is its child
	not             bool // NOT (keyword and unary criteria)
}

func (d *drawingTab) designManagerPanel() {
	s := &d.dm
	e := d.ed
	if s.sel == nil {
		s.sel, s.anchor, s.search, s.resultSel = map[string][]map[string]bool{}, map[string]string{}, map[string]string{}, map[int]bool{}
		s.fit = map[string]int{}
		s.crits = []dmCrit{{typ: "ObjectType", op: "=", target: map[bool]string{true: "Part", false: "Device"}[e.Kind == editor.Schematic]}}
	}
	views := e.DMViews()
	if len(views) == 0 {
		return
	}
	if s.view == "" {
		s.view = views[0]
	}
	o := imgui.CursorScreenPos()
	w := imgui.ContentRegionAvail().X
	h := imgui.ContentRegionAvail().Y
	dl := imgui.WindowDrawList()
	dl.AddRectFilled(o, imgui.Vec2{X: o.X + w, Y: o.Y + h}, col(dockBg))
	// The tabs and the toggles.
	tab := func(x, tw float32, label string, on bool) bool {
		a, b := imgui.Vec2{X: o.X + x, Y: o.Y + px(2)}, imgui.Vec2{X: o.X + x + tw, Y: o.Y + px(32)}
		imgui.SetCursorScreenPos(a)
		clicked := imgui.InvisibleButton("##dmtab"+label, imgui.Vec2{X: tw, Y: px(30)})
		noteButton("tab:"+label, a, b)
		c := dockTabText
		if on {
			dl.AddRectFilled(imgui.Vec2{X: a.X, Y: b.Y - px(3)}, b, col(dockBlue))
			c = dockBlue
		} else {
			dl.AddRectFilled(a, imgui.Vec2{X: b.X, Y: b.Y - px(2)}, col(dockTabGray))
		}
		ts := imgui.CalcTextSize(label)
		dl.AddTextVec2(imgui.Vec2{X: a.X + (tw-ts.X)/2, Y: a.Y + (px(28)-ts.Y)/2}, col(c), label)
		return clicked
	}
	if tab(px(2), px(75), "Browser", !s.filterTab) {
		s.filterTab = false
	}
	if tab(px(77), px(57), "Filter", s.filterTab) {
		s.filterTab = true
	}
	toggle := func(x float32, id, tip string, off *bool, icon func(painter)) {
		a := imgui.Vec2{X: o.X + w - x, Y: o.Y + px(2)}
		imgui.SetCursorScreenPos(a)
		if imgui.InvisibleButton("##dm"+id, imgui.Vec2{X: px(33), Y: px(29)}) {
			*off = !*off
		}
		b := imgui.ItemRectMax()
		noteButton("toggle:"+tip, a, b)
		if imgui.IsItemHovered() {
			tooltip(tip)
		}
		if !*off {
			dl.AddRectFilledV(a, b, col(rgb(204, 228, 247)), px(2), 0)
			dl.AddRectV(a, b, col(rgb(0, 120, 215)), px(2), 1, 0)
		}
		icon(painter{dl: dl, o: imgui.Vec2{X: a.X + px(8), Y: a.Y + px(6)}, s: px(17), line: px(1.2)})
	}
	toggle(px(68), "select", "Select on board", &s.noSelect, func(p painter) {
		p.poly(icGray, true, 0.05, 0.05, 0.6, 0.05, 0.6, 0.5, 0.05, 0.5)
		p.fill(rgb(40, 40, 40), 0.5, 0.4, 0.95, 0.75, 0.75, 0.78, 0.85, 1.0, 0.75, 1.0, 0.65, 0.82, 0.5, 0.95)
	})
	toggle(px(35), "zoom", "Zoom to selection", &s.noZoom, func(p painter) {
		p.circle(icGray, 0.42, 0.42, 0.32, false)
		p.poly(icGray, false, 0.65, 0.65, 0.95, 0.95)
		p.poly(icGray, true, 0.28, 0.32, 0.56, 0.32, 0.56, 0.52, 0.28, 0.52)
	})
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: o.Y + px(34)})
	if s.filterTab {
		d.dmFilterTab()
		return
	}
	d.dmBrowser(views)
}

// dmBrowser draws the View combo and the view's lists.
func (d *drawingTab) dmBrowser(views []string) {
	s := &d.dm
	e := d.ed
	o := imgui.CursorScreenPos()
	w := imgui.ContentRegionAvail().X
	label := "View"
	if e.Kind == editor.Schematic {
		label = "View:"
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(10), Y: o.Y + px(10) + (px(26)-imgui.TextLineHeight())/2})
	boldText(label)
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(60), Y: o.Y + px(10)})
	imgui.SetNextItemWidth(w - px(95))
	noteCombo("View")
	if beginCombo("##dmview", s.view) {
		for _, v := range views {
			if selectableV(v, v == s.view, 0, imgui.Vec2{}) {
				s.view = v
			}
		}
		imgui.EndCombo()
	}
	sel := s.sel[s.view]
	panes := e.DMPanes(s.view, sel)
	for len(sel) < len(panes) {
		sel = append(sel, map[string]bool{})
	}
	s.sel[s.view] = sel
	top := o.Y + px(46)
	bottom := o.Y + imgui.ContentRegionAvail().Y + px(34) - px(2)
	ph := (bottom - top) / float32(len(panes))
	for i, p := range panes {
		y := top + float32(i)*ph
		d.dmPane(i, p, panes, imgui.Vec2{X: o.X + px(10), Y: y}, w-px(20), ph-px(5))
		if i > 0 {
			dl := imgui.WindowDrawList()
			dl.AddRectFilled(imgui.Vec2{X: o.X + px(10), Y: y - px(5)}, imgui.Vec2{X: o.X + w - px(10), Y: y}, col(dockBg))
		}
	}
}

// dmPane draws one list.
func (d *drawingTab) dmPane(i int, p editor.DMPane, panes []editor.DMPane, at imgui.Vec2, w, h float32) {
	s := &d.dm
	e := d.ed
	dl := imgui.WindowDrawList()
	key := fmt.Sprintf("%s/%d", s.view, i)
	q := strings.ToLower(s.search[key])
	var rows []editor.DMRow
	for _, r := range p.Rows {
		if q == "" || strings.Contains(strings.ToLower(strings.Join(r.Cells, "\t")), q) {
			rows = append(rows, r)
		}
	}
	sel := s.sel[s.view][i]
	nsel := 0
	for _, r := range rows {
		if sel[r.Key] || len(sel) == 0 && r.Default {
			nsel++
		}
	}
	// The title, a rule, the count.
	shownN, totalN := len(rows), max(p.Total, len(p.Rows))
	tree := false
	for _, r := range p.Rows {
		tree = tree || r.Depth > 0
	}
	if tree {
		// A tree counts its top rows (Eagle's "1 of 1" for All Sheets).
		shownN = 0
		for _, r := range rows {
			if r.Depth == 0 {
				shownN++
			}
		}
		totalN = shownN
	}
	count := fmt.Sprintf("%d of %d shown (%d selected)", shownN, totalN, nsel)
	ty := at.Y + (px(19)-imgui.TextLineHeight())/2
	dl.AddTextVec2(imgui.Vec2{X: at.X, Y: ty}, col(rgb(0, 0, 0)), p.Title)
	cw := imgui.CalcTextSize(count).X
	dl.AddTextVec2(imgui.Vec2{X: at.X + w - cw, Y: ty}, col(rgb(0, 0, 0)), count)
	tw := imgui.CalcTextSize(p.Title).X
	dl.AddRectFilled(imgui.Vec2{X: at.X + tw + px(6), Y: at.Y + px(9)}, imgui.Vec2{X: at.X + w - cw - px(6), Y: at.Y + px(10)}, col(rgb(190, 190, 190)))
	// The search field and the "..." menu.
	imgui.SetCursorScreenPos(imgui.Vec2{X: at.X, Y: at.Y + px(19)})
	imgui.SetNextItemWidth(w - px(55))
	txt := s.search[key]
	if imgui.InputTextWithHint("##dmsearch"+key, "Search", &txt, 0, nil) {
		s.search[key] = txt
	}
	noteField("search:"+p.Title, txt)
	imgui.SetCursorScreenPos(imgui.Vec2{X: at.X + w - px(40), Y: at.Y + px(19)})
	if imgui.ButtonV("...##dmdots"+key, imgui.Vec2{X: px(31), Y: px(26)}) {
		imgui.OpenPopupStr("dmdots" + key)
	}
	noteButton("dots:"+p.Title, imgui.ItemRectMin(), imgui.ItemRectMax())
	if beginPopup("dmdots" + key) {
		if s.view == "Groups" && i == 0 && menuItemV("New Group", "", false, true) {
			// An empty group (Eagle's More menu).
			e.SelectRefs(nil)
			d.startCommand("NEWGROUP;")
		}
		if menuItemV("Select all", "", false, true) {
			m := map[string]bool{}
			for _, r := range rows {
				m[r.Key] = true
			}
			d.dmPick(i, m, panes)
		}
		if menuItemV("Select none", "", false, true) {
			d.dmPick(i, map[string]bool{"": true}, panes)
		}
		if beginMenu("View") {
			// Eagle's: the columns listed but not to be changed.
			if menuItemV("Size all columns to fit", "", false, true) {
				s.fit[key]++
			}
			imgui.Separator()
			for _, c := range p.Columns {
				menuItemV(strings.ReplaceAll(c, " \n ", " "), "", true, false)
			}
			imgui.EndMenu()
		}
		imgui.EndPopup()
	}
	// The list.
	lt := at.Y + px(52)
	imgui.SetCursorScreenPos(imgui.Vec2{X: at.X, Y: lt})
	pushQtTable()
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollX | imgui.TableFlagsScrollY | imgui.TableFlagsResizable | imgui.TableFlagsRowBg
	if imgui.BeginTableV(fmt.Sprintf("##dmlist%s.%d", key, s.fit[key]), int32(max(1, len(p.Columns))), flags, imgui.Vec2{X: w, Y: max(h-px(52), px(40))}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		for k, c := range p.Columns {
			cwid := imgui.CalcTextSize(strings.ReplaceAll(c, " \n ", " ")).X + px(16)
			for _, r := range rows {
				if k < len(r.Cells) {
					cwid = max(cwid, imgui.CalcTextSize(r.Cells[k]).X+px(12))
				}
			}
			if len(p.Columns) == 1 {
				imgui.TableSetupColumnV(c, imgui.TableColumnFlagsWidthStretch, 0, 0)
			} else {
				imgui.TableSetupColumnV(strings.ReplaceAll(c, " \n ", " "), imgui.TableColumnFlagsWidthFixed, min(cwid, px(170)), 0)
			}
		}
		imgui.TableHeadersRow()
		imgui.PushStyleColorVec4(imgui.ColHeader, dockBlue)
		imgui.PushStyleColorVec4(imgui.ColHeaderActive, dockBlue)
		imgui.PushStyleColorVec4(imgui.ColHeaderHovered, rgb(229, 243, 255))
		for _, r := range rows {
			on := sel[r.Key] || len(sel) == 0 && r.Default
			imgui.TableNextRow()
			if on {
				imgui.TableSetBgColor(imgui.TableBgTargetRowBg1, col(dockBlue))
				imgui.PushStyleColorVec4(imgui.ColText, rgb(255, 255, 255))
			}
			for k := range p.Columns {
				imgui.TableNextColumn()
				cell := ""
				if k < len(r.Cells) {
					cell = r.Cells[k]
				}
				if k == 0 {
					indent := float32(r.Depth) * px(18)
					imgui.SetCursorPosX(imgui.CursorPosX() + indent)
					if r.Icon != "" {
						at := imgui.CursorScreenPos()
						selectTypeIcon(imgui.WindowDrawList(), r.Icon, imgui.Vec2{X: at.X, Y: at.Y + px(1)}, px(12), on)
						imgui.SetCursorPosX(imgui.CursorPosX() + px(16))
					}
					if selectableV(cell+"##"+r.Key, on, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
						d.dmRowClick(i, r, rows, panes)
						if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) && len(r.Refs) == 1 {
							d.ShowProperties(e, r.Refs[0])
						}
					}
					if imgui.IsItemClickedV(imgui.MouseButtonRight) {
						s.menuPane, s.menuRow = i, r.Key
						if !on {
							d.dmPick(i, map[string]bool{r.Key: true}, panes)
						}
						imgui.OpenPopupStr("dmrow" + key)
					}
					// Its part in view (a row spans all the columns).
					mn, mx := imgui.ItemRectMin(), imgui.ItemRectMax()
					cmax := imgui.WindowDrawList().ClipRectMax()
					mx.X = min(mx.X, cmax.X)
					noteButton("item:dmrow:"+p.Title+":"+strings.Join(r.Cells, "|"), mn, mx)
					continue
				}
				imgui.TextUnformatted(cell)
			}
			if on {
				imgui.PopStyleColor()
			}
		}
		imgui.PopStyleColorV(3)
		if beginPopup("dmrow" + key) {
			d.dmRowMenu(i, p, rows)
			imgui.EndPopup()
		}
		imgui.EndTable()
	}
	popQtTable()
}

// dmRowClick picks a row: alone, with Ctrl added or dropped, with Shift
// the rows from the last one picked.
func (d *drawingTab) dmRowClick(i int, r editor.DMRow, rows []editor.DMRow, panes []editor.DMPane) {
	s := &d.dm
	key := fmt.Sprintf("%s/%d", s.view, i)
	io := imgui.CurrentIO()
	m := map[string]bool{}
	for k, v := range s.sel[s.view][i] {
		m[k] = v
	}
	switch {
	case io.KeyCtrl():
		m[r.Key] = !m[r.Key]
		s.anchor[key] = r.Key
	case io.KeyShift():
		m = map[string]bool{}
		in := false
		for _, x := range rows {
			edge := x.Key == r.Key || x.Key == s.anchor[key]
			if edge || in {
				m[x.Key] = true
			}
			if edge && r.Key != s.anchor[key] {
				in = !in
			}
		}
	default:
		m = map[string]bool{r.Key: true}
		s.anchor[key] = r.Key
	}
	d.dmPick(i, m, panes)
}

// dmPick sets the rows picked in list i (the lists below start afresh)
// and, with Select on board, selects their objects; with Zoom to
// selection the view goes to them.
func (d *drawingTab) dmPick(i int, m map[string]bool, panes []editor.DMPane) {
	s := &d.dm
	e := d.ed
	sel := s.sel[s.view]
	sel[i] = m
	for k := i + 1; k < len(sel); k++ {
		sel[k] = map[string]bool{}
	}
	var picked []editor.DMRow
	for _, r := range panes[i].Rows {
		if m[r.Key] {
			picked = append(picked, r)
		}
	}
	if s.noSelect {
		return
	}
	e.DMSelect(picked)
	var refs []editor.Ref
	for _, r := range picked {
		refs = append(refs, r.Refs...)
	}
	if s.noZoom || len(refs) == 0 {
		return
	}
	if b, ok := e.RefsBounds(refs); ok {
		mx, my := (b.Max.X-b.Min.X)*0.15+1, (b.Max.Y-b.Min.Y)*0.15+1
		d.exec(fmt.Sprintf("WINDOW (%gmm %gmm) (%gmm %gmm);", b.Min.X-mx, b.Min.Y-my, b.Max.X+mx, b.Max.Y+my))
	}
}

// dmRowMenu is a row's context menu: Eagle's for devices (Select in
// editor, Delete, Ripup between devices, Fanout Device) and signals
// (Select in editor, Ripup signals, Quick route, Fanout Signal).
func (d *drawingTab) dmRowMenu(i int, p editor.DMPane, rows []editor.DMRow) {
	s := &d.dm
	e := d.ed
	var picked []editor.DMRow
	for _, r := range rows {
		if s.sel[s.view][i][r.Key] {
			picked = append(picked, r)
		}
	}
	names := func(prefix string) []string {
		var out []string
		for _, r := range picked {
			if n, ok := strings.CutPrefix(r.Key, prefix); ok {
				out = append(out, quoted(n))
			}
		}
		return out
	}
	if menuItemV("Select in editor", "", false, len(picked) > 0) {
		e.DMSelect(picked)
	}
	groupMenu := func(label string, add bool, refs []editor.Ref) {
		names := e.GroupNames()
		if beginMenuV(label, len(names) > 0 && len(refs) > 0) {
			for _, g := range names {
				if menuItemV(g, "", false, true) {
					if err := e.EditGroupRefs(refs, g, add); err != nil {
						d.errMsg = err.Error()
					}
				}
			}
			imgui.EndMenu()
		}
	}
	var refs []editor.Ref
	for _, r := range picked {
		refs = append(refs, r.Refs...)
	}
	switch {
	case s.view == "Groups" && p.Title == "Groups":
		groups := names("group:")
		one := len(groups) == 1
		imgui.Separator()
		groupMenu("Add To", true, refs)
		groupMenu("Remove From", false, refs)
		if menuItemV("Ungroup", "", false, len(groups) > 0) {
			d.exec("UNGROUP " + strings.Join(groups, " ") + ";")
		}
		if menuItemV("Clear Group", "", false, len(groups) > 0) {
			for _, r := range picked {
				if g, ok := strings.CutPrefix(r.Key, "group:"); ok {
					if err := e.ClearGroup(g); err != nil {
						d.errMsg = err.Error()
					}
				}
			}
		}
		if menuItemV("Delete", "", false, len(groups) > 0) {
			// The members, then the group.
			e.DMSelect(picked)
			if at, ok := e.GroupSelection(); ok {
				d.exec(fmt.Sprintf("DELETE (C> %gmm %gmm);", at.X, at.Y))
			}
			d.exec("UNGROUP " + strings.Join(groups, " ") + ";")
		}
		if one && menuItemV("Properties", "", false, true) {
			d.exec("INFO " + groups[0] + ";")
		}
	case s.view == "Groups":
		imgui.Separator()
		if menuItemV("New Group", "", false, len(refs) > 0) {
			e.SelectRefs(refs)
			d.startCommand("NEWGROUP;")
		}
		groupMenu("Add To", true, refs)
		groupMenu("Remove From", false, refs)
		if len(picked) == 1 && len(refs) == 1 && menuItemV("Properties", "", false, true) {
			d.ShowProperties(e, refs[0])
		}
	case p.Title == "Devices":
		els := names("el:")
		imgui.Separator()
		if menuItemV("Delete", "", false, len(els) > 0) {
			d.exec("DELETE " + strings.Join(els, " ") + ";")
		}
		menuItemV("Ripup between devices", "", false, false)
		if menuItemV("Fanout Device", "", false, len(els) > 0) {
			d.exec("FANOUT DEVICE " + strings.Join(els, " ") + ";")
		}
	case p.Title == "Signals":
		sigs := names("sig:")
		imgui.Separator()
		if menuItemV("Ripup signals", "", false, len(sigs) > 0) {
			d.exec("RIPUP " + strings.Join(sigs, " ") + ";")
		}
		if menuItemV("Quick route", "", false, len(sigs) > 0) {
			d.exec("ROUTE " + strings.Join(sigs, " ") + ";")
		}
		if menuItemV("Fanout Signal", "", false, len(sigs) > 0) {
			d.exec("FANOUT SIGNAL " + strings.Join(sigs, " ") + ";")
		}
	}
}

var dmCriteria = map[string]string{
	// Eagle's criteria and their forms (Binary, Unary, Keyword), Help >
	// Design Manager; the SPICE ones are left out.
	"ObjectType": "B", "Value": "B", "Name": "B", "DeviceName": "B", "Width": "B", "Length": "B",
	"PositionX": "B", "PositionY": "B", "Rotation": "B", "PadCount": "B", "ViaShape": "B", "PadShape": "B",
	"IsLocked": "K", "IsMirrored": "K", "Has3DModel": "K", "InNetClass": "U", "InFilter": "U", "InLibrary": "U",
	"IsMemberOfBus": "U", "OnLayer": "U", "InNet": "U", "OnSignal": "U", "OnSheet": "U", "InModule": "U",
	"HasAttribute": "U", "HasFootprint": "U", "HasPin": "U", "HasPad": "U",
}

var dmCriteriaOrder = []string{"ObjectType", "Value", "Name", "DeviceName", "Width", "Length", "PositionX", "PositionY",
	"Rotation", "PadCount", "ViaShape", "PadShape", "IsLocked", "IsMirrored", "InNetClass", "InFilter", "InLibrary",
	"IsMemberOfBus", "OnLayer", "InNet", "OnSignal", "OnSheet", "InModule", "HasAttribute", "HasFootprint",
	"Has3DModel", "HasPin", "HasPad"}

// dmCriterionScope tells which editor a criterion is for.
func dmCriterionScope(c string, sch bool) bool {
	switch c {
	case "DeviceName", "InNet", "OnSheet":
		return sch
	case "PadCount", "ViaShape", "PadShape", "IsLocked", "OnLayer", "OnSignal":
		return !sch
	}
	return true
}

func (d *drawingTab) dmFilterTab() {
	s := &d.dm
	e := d.ed
	sch := e.Kind == editor.Schematic
	o := imgui.CursorScreenPos()
	w := imgui.ContentRegionAvail().X
	h := imgui.ContentRegionAvail().Y
	if !s.exprTyped {
		s.expr = s.expression()
	}
	// Filters: the drawing's saved filters.
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(6), Y: o.Y + px(10) + (px(26)-imgui.TextLineHeight())/2})
	boldText("Filters:")
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(56), Y: o.Y + px(10)})
	imgui.SetNextItemWidth(w - px(92))
	shown := s.filterName
	if shown == "" {
		shown = "None"
	}
	noteCombo("Filters")
	if beginCombo("##dmfilters", shown) {
		if selectableV("None", s.filterName == "", 0, imgui.Vec2{}) {
			s.filterName = ""
		}
		for _, f := range e.SavedFilters() {
			if selectableV(f[0], f[0] == s.filterName, 0, imgui.Vec2{}) {
				s.filterName, s.expr, s.exprTyped = f[0], f[1], true
				d.dmRunFilter()
			}
		}
		imgui.EndCombo()
	}
	// The composer: a row per criterion (Eagle's: outdent and indent at the
	// left, the criterion indented 20 pixels a level, NOT before a keyword
	// or unary one, the join with the next row at the row's end, or at the
	// next row's start where that row is less deep; + and - at the right).
	changed := false
	y := o.Y + px(46)
	for i := 0; i < len(s.crits); i++ {
		c := &s.crits[i]
		imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(10), Y: y})
		if dmIconButton(fmt.Sprintf("##dmout%d", i), false) {
			s.dmOutdent(i)
			changed = true
		}
		noteButton(fmt.Sprintf("button:Outdent criterion %d", i+1), imgui.ItemRectMin(), imgui.ItemRectMax())
		imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(37), Y: y})
		if dmIconButton(fmt.Sprintf("##dmin%d", i), true) {
			s.dmIndent(i)
			changed = true
		}
		noteButton(fmt.Sprintf("button:Indent criterion %d", i+1), imgui.ItemRectMin(), imgui.ItemRectMax())
		x := o.X + px(86) + float32(c.level)*px(20)
		right := o.X + w - px(60) // the + button
		join := func(k int, at float32) {
			// The join between row k-1 and row k.
			imgui.SetCursorScreenPos(imgui.Vec2{X: at, Y: y})
			imgui.SetNextItemWidth(px(40))
			noteCombo(fmt.Sprintf("Join %d", k))
			if beginCombo(fmt.Sprintf("##dmjoin%d", k), map[bool]string{true: "OR", false: "AND"}[s.crits[k].or]) {
				if selectable("AND") {
					s.crits[k].or, changed = false, true
				}
				if selectable("OR") {
					s.crits[k].or, changed = true, true
				}
				imgui.EndCombo()
			}
		}
		if i > 0 && s.crits[i-1].level > c.level {
			join(i, x)
			x += px(42)
		}
		if i+1 < len(s.crits) && s.crits[i+1].level >= c.level {
			join(i+1, right-px(42))
			right -= px(42)
		}
		kind := dmCriteria[c.typ]
		if kind != "B" {
			imgui.SetCursorScreenPos(imgui.Vec2{X: x + px(4), Y: y + px(4)})
			v := c.not
			if checkbox(fmt.Sprintf("NOT##dmnot%d", i), &v) {
				c.not, changed = v, true
			}
			x += px(61)
		}
		tw := px(85)
		switch kind {
		case "K":
			tw = right - px(2) - x
		case "U":
			tw = max((right-x)/2, px(60))
		}
		imgui.SetCursorScreenPos(imgui.Vec2{X: x, Y: y})
		imgui.SetNextItemWidth(tw)
		noteCombo(fmt.Sprintf("Criterion %d", i+1))
		if beginCombo(fmt.Sprintf("##dmtype%d", i), c.typ) {
			for _, t := range dmCriteriaOrder {
				if dmCriterionScope(t, sch) && selectableV(t, t == c.typ, 0, imgui.Vec2{}) {
					c.typ, changed = t, true
				}
			}
			imgui.EndCombo()
		}
		x += tw + px(2)
		if kind == "B" {
			imgui.SetCursorScreenPos(imgui.Vec2{X: x, Y: y})
			imgui.SetNextItemWidth(px(40))
			noteCombo(fmt.Sprintf("Operator %d", i+1))
			if beginCombo(fmt.Sprintf("##dmop%d", i), c.op) {
				for _, op := range []string{"=", "!=", "<", ">", "<=", ">="} {
					if selectableV(op, op == c.op, 0, imgui.Vec2{}) {
						c.op, changed = op, true
					}
				}
				imgui.EndCombo()
			}
			x += px(42)
		}
		if kind != "K" {
			imgui.SetCursorScreenPos(imgui.Vec2{X: x, Y: y})
			imgui.SetNextItemWidth(max(right-px(2)-x, px(30)))
			t := c.target
			if imgui.InputTextWithHint(fmt.Sprintf("##dmtarget%d", i), "", &t, 0, nil) {
				c.target, changed = t, true
			}
			noteField(fmt.Sprintf("field:Target %d", i+1), t)
		}
		imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + w - px(60), Y: y})
		if imgui.ButtonV(fmt.Sprintf("+##dmadd%d", i), imgui.Vec2{X: px(25), Y: px(25)}) {
			// A new row after this one, as deep, "Name =" with no target,
			// as Eagle's.
			s.crits = append(s.crits[:i+1], append([]dmCrit{{typ: "Name", op: "=", level: c.level}}, s.crits[i+1:]...)...)
			changed = true
		}
		noteButton(fmt.Sprintf("button:Add criterion %d", i+1), imgui.ItemRectMin(), imgui.ItemRectMax())
		imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + w - px(33), Y: y})
		if imgui.ButtonV(fmt.Sprintf("-##dmdel%d", i), imgui.Vec2{X: px(25), Y: px(25)}) && len(s.crits) > 1 {
			s.crits = append(s.crits[:i], s.crits[i+1:]...)
			s.crits[0].or = false // the first row joins nothing
			s.dmFixLevels()
			changed = true
		}
		noteButton(fmt.Sprintf("button:Remove criterion %d", i+1), imgui.ItemRectMin(), imgui.ItemRectMax())
		y += px(30)
	}
	if changed {
		s.exprTyped = false
		s.expr = s.expression()
		d.status = "Expression Updated"
	}
	// The expression, Clear and Apply; Save As.
	ey := max(y+px(10), o.Y+h*0.36)
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(6), Y: ey})
	imgui.TextUnformatted("Expression:")
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(6), Y: ey + px(20)})
	ex := s.expr
	if imgui.InputTextMultiline("##dmexpr", &ex, imgui.Vec2{X: w - px(84), Y: px(66)}, 0, nil) {
		// Eagle reads the expression back into the rows as it changes:
		// "Expression Updated", or "Invalid Expression" with the rows left
		// as they were.
		s.expr, s.exprTyped = ex, true
		if cs, ok := parseCrits(ex); ok {
			s.crits = cs
			d.status = "Expression Updated"
		} else {
			d.status = "Invalid Expression"
		}
	}
	if imgui.IsItemDeactivated() && s.exprTyped {
		// The valid expression written Eagle's way once typing is done.
		if _, ok := parseCrits(s.expr); ok {
			s.expr, s.exprTyped = s.expression(), false
		}
	}
	noteField("field:Expression", ex)
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + w - px(72), Y: ey + px(20)})
	if dialogButton("Clear", imgui.Vec2{X: px(66), Y: px(26)}) {
		s.crits = []dmCrit{{typ: "ObjectType", op: "=", target: map[bool]string{true: "Part", false: "Device"}[sch]}}
		s.exprTyped, s.results, s.resultErr, s.filterName = false, nil, "", ""
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + w - px(72), Y: ey + px(56)})
	if dialogButton("Apply", imgui.Vec2{X: px(66), Y: px(26)}) {
		d.dmRunFilter()
	}
	sy := ey + px(96)
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(6), Y: sy + (px(26)-imgui.TextLineHeight())/2})
	imgui.TextUnformatted("Save As:")
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(66), Y: sy})
	imgui.SetNextItemWidth(w - px(66) - px(176))
	imgui.InputTextWithHint("##dmsaveas", "", &s.saveAs, 0, nil)
	noteField("field:Save As", s.saveAs)
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + w - px(170), Y: sy})
	if dialogButton("In Design", imgui.Vec2{X: px(80), Y: px(26)}) && strings.TrimSpace(s.saveAs) != "" {
		if err := e.SaveFilter(strings.TrimSpace(s.saveAs), s.expr, false); err != nil {
			s.resultErr = err.Error()
		} else {
			s.filterName = strings.TrimSpace(s.saveAs)
		}
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + w - px(86), Y: sy})
	if dialogButton("Globally", imgui.Vec2{X: px(80), Y: px(26)}) && strings.TrimSpace(s.saveAs) != "" {
		e.SaveFilter(strings.TrimSpace(s.saveAs), s.expr, true)
	}
	// The results.
	ry := sy + px(40)
	dl := imgui.WindowDrawList()
	count := fmt.Sprintf("%d of %d shown (%d selected)", len(s.results), len(s.results), len(s.resultSel))
	dl.AddTextVec2(imgui.Vec2{X: o.X + px(6), Y: ry}, col(rgb(0, 0, 0)), "Results")
	dl.AddTextVec2(imgui.Vec2{X: o.X + w - px(6) - imgui.CalcTextSize(count).X, Y: ry}, col(rgb(0, 0, 0)), count)
	if s.resultErr != "" {
		dl.AddTextVec2(imgui.Vec2{X: o.X + px(6), Y: ry + px(18)}, col(rgb(200, 0, 0)), s.resultErr)
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(6), Y: ry + px(36)})
	pushQtTable()
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY | imgui.TableFlagsScrollX | imgui.TableFlagsRowBg | imgui.TableFlagsResizable
	if imgui.BeginTableV("##dmresults", 4, flags, imgui.Vec2{X: w - px(12), Y: max(o.Y+h-ry-px(40), px(60))}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		for _, c := range []string{"Type", "Name", "Value", "Position"} {
			imgui.TableSetupColumnV(c, imgui.TableColumnFlagsWidthFixed, px(80), 0)
		}
		imgui.TableHeadersRow()
		for k, r := range s.results {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(e.PropertiesTitle(r)+fmt.Sprintf("##res%d", k), s.resultSel[k], imgui.SelectableFlagsSpanAllColumns, imgui.Vec2{}) {
				if !imgui.CurrentIO().KeyCtrl() {
					s.resultSel = map[int]bool{}
				}
				s.resultSel[k] = !s.resultSel[k]
				var refs []editor.Ref
				for j := range s.resultSel {
					refs = append(refs, s.results[j])
				}
				if !s.noSelect {
					e.SelectRefs(refs)
				}
			}
			vals := map[string]string{}
			for _, p := range e.Properties(r) {
				vals[p.Name] = p.Value
			}
			for _, c := range []string{"Name", "Value", "Position"} {
				imgui.TableNextColumn()
				imgui.TextUnformatted(vals[c])
			}
		}
		imgui.EndTable()
	}
	popQtTable()
}

// dmRunFilter is Apply: the expression's objects become the results (and,
// with Select on board, the selection).
func (d *drawingTab) dmRunFilter() {
	s := &d.dm
	refs, err := d.ed.MatchFilter(s.expr)
	s.resultSel = map[int]bool{}
	if err != nil {
		s.results, s.resultErr = nil, "Invalid Expression"
		return
	}
	s.results, s.resultErr = refs, ""
	if !s.noSelect {
		d.ed.SelectRefs(refs)
	}
}

// dmIconButton is a composer row's outdent or indent button (25 pixels
// square, as Eagle's): Beagle's own picture of lines with an arrow
// pointing out or in.
func dmIconButton(id string, indent bool) bool {
	sz := imgui.Vec2{X: px(25), Y: px(25)}
	clicked := imgui.ButtonV(id, sz)
	a := imgui.ItemRectMin()
	dl := imgui.WindowDrawList()
	ink := col(rgb(70, 70, 70))
	for k := 0; k < 4; k++ {
		yy := a.Y + px(6) + float32(k)*px(4)
		x0 := a.X + px(5)
		if k == 1 || k == 2 {
			x0 = a.X + px(13)
		}
		dl.AddRectFilled(imgui.Vec2{X: x0, Y: yy}, imgui.Vec2{X: a.X + px(20), Y: yy + px(1.5)}, ink)
	}
	cy := a.Y + px(12)
	if indent {
		dl.AddTriangleFilled(imgui.Vec2{X: a.X + px(5), Y: cy - px(3)}, imgui.Vec2{X: a.X + px(10), Y: cy}, imgui.Vec2{X: a.X + px(5), Y: cy + px(3)}, ink)
	} else {
		dl.AddTriangleFilled(imgui.Vec2{X: a.X + px(10), Y: cy - px(3)}, imgui.Vec2{X: a.X + px(5), Y: cy}, imgui.Vec2{X: a.X + px(10), Y: cy + px(3)}, ink)
	}
	return clicked
}
