package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// classDialog is the Net classes dialog (CLASS without parameters), laid
// out as Eagle's: a Classes tab, where nets
// are moved between "No Member" and "Member" of the selected class, and a
// Rules tab with each class's name, width, drill and the clearance matrix.
// OK applies everything as one operation.
type classDialog struct {
	opened bool
	rows   []classRow
	nets   []editor.NetClass
	sel    int // the class selected on the Classes tab (index into rows)
	active int // the class used for new nets (the radio buttons)

	noSearch, memSearch string
	noPick, memPick     map[string]bool

	folded  bool // the clearance matrix shows the class's own clearance only
	askFold bool
	err     string
}

// classRow is one class as edited: its values as typed.
type classRow struct {
	number             int
	name, width, drill string
	clr                map[int]string // clearance to class k (k <= number)
}

// ShowClasses opens the dialog (editor.Editor's CLASS without parameters).
func (d *drawingTab) ShowClasses(e *editor.Editor) {
	cd := &classDialog{noPick: map[string]bool{}, memPick: map[string]bool{}, folded: true}
	for _, c := range e.ClassDefs() {
		r := classRow{number: c.Number, name: c.Name, width: editor.FormatClassValue(c.Width),
			drill: editor.FormatClassValue(c.Drill), clr: map[int]string{}}
		for k, v := range c.Clearance {
			r.clr[k] = editor.FormatClassValue(v)
			if k != c.Number && v != 0 {
				cd.folded = false // Eagle opens the matrix when classes have clearances between them
			}
		}
		cd.rows = append(cd.rows, r)
	}
	cd.nets = e.NetClasses()
	for i, r := range cd.rows {
		if r.number == e.Params.Class {
			cd.active = i
		}
	}
	d.classDlg = cd
}

// beginTabItem is a tab that tests can click ("tab:<label>").
func beginTabItem(label string) bool {
	open := imgui.BeginTabItem(label)
	if open {
		tabUnderline()
	}
	noteButton("tab:"+itemLabel(label), imgui.ItemRectMin(), imgui.ItemRectMax())
	return open
}

func (cd *classDialog) draw(d *drawingTab) {
	if !cd.opened {
		imgui.OpenPopupStr("Net classes")
		cd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(1037, 615), imgui.CondAppearing)
	if !beginModal("Net classes", nil, 0) {
		d.classDlg = nil
		return
	}
	footer := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	if cd.err != "" {
		footer += imgui.TextLineHeightWithSpacing()
	}
	imgui.BeginChildStrV("##classbody", imgui.Vec2{X: 0, Y: -footer}, 0, 0)
	if imgui.BeginTabBar("##classtabs") {
		if beginTabItem("Classes") {
			cd.classesTab()
			imgui.EndTabItem()
		}
		if beginTabItem("Rules") {
			cd.rulesTab()
			imgui.EndTabItem()
		}
		imgui.EndTabBar()
	}
	imgui.EndChild()
	if cd.err != "" {
		imgui.TextColored(imgui.Vec4{X: 0.8, Y: 0.1, Z: 0.1, W: 1}, cd.err)
	}
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive()) {
		if cd.apply(d) {
			imgui.CloseCurrentPopup()
			d.classDlg = nil
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || (escPressed() && !cd.askFold) {
		imgui.CloseCurrentPopup()
		d.classDlg = nil
	}
	cd.foldQuestion()
	imgui.EndPopup()
}

// classesTab: the classes, and the nets of the selected class and the
// others.
func (cd *classDialog) classesTab() {
	sp := imgui.CurrentStyle().ItemSpacing().X
	avail := imgui.ContentRegionAvail()
	mid := px(36)
	col := (avail.X - mid - 4*sp) / 3
	listH := avail.Y - 2*imgui.FrameHeightWithSpacing() - imgui.TextLineHeightWithSpacing()
	cur := cd.rows[cd.sel].number

	// Classes, with Add and Remove under them.
	imgui.BeginGroup()
	imgui.Text("Net Classes")
	if imgui.BeginListBoxV("##classlist", imgui.Vec2{X: col, Y: listH + imgui.FrameHeightWithSpacing()}) {
		for i, r := range cd.rows {
			if selectableV(fmt.Sprintf("%s##class%d", r.name, r.number), i == cd.sel, 0, imgui.Vec2{}) {
				cd.sel = i
				cd.noPick, cd.memPick = map[string]bool{}, map[string]bool{}
			}
		}
		imgui.EndListBox()
	}
	half := (col - sp) / 2
	if dialogButton("Add", imgui.Vec2{X: half, Y: 0}) {
		n := 0
		for _, r := range cd.rows {
			n = max(n, r.number+1)
		}
		cd.rows = append(cd.rows, classRow{number: n, name: "New Class", width: "0mil", drill: "0mil", clr: map[int]string{}})
		cd.sel = len(cd.rows) - 1
	}
	imgui.SameLine()
	imgui.BeginDisabledV(cur == 0) // the default class stays
	if dialogButton("Remove", imgui.Vec2{X: half, Y: 0}) {
		for i := range cd.nets {
			if cd.nets[i].Class == cur {
				cd.nets[i].Class = 0
			}
		}
		cd.rows = append(cd.rows[:cd.sel], cd.rows[cd.sel+1:]...)
		if cd.active >= len(cd.rows) || cd.active == cd.sel {
			cd.active = 0
		}
		cd.sel = 0
	}
	imgui.EndDisabled()
	imgui.EndGroup()

	cur = cd.rows[cd.sel].number
	var no, mem []string
	for _, n := range cd.nets {
		if n.Class == cur {
			mem = append(mem, n.Name)
		} else {
			no = append(no, n.Name)
		}
	}
	imgui.SameLine()
	noShown := cd.netList("No Member", "##nosearch", &cd.noSearch, no, cd.noPick, col, listH)
	imgui.SameLine()

	// The buttons between the lists.
	imgui.BeginGroup()
	imgui.Dummy(imgui.Vec2{X: mid, Y: listH * 0.3})
	move := func(names []string, to int) {
		set := map[string]bool{}
		for _, n := range names {
			set[n] = true
		}
		for i := range cd.nets {
			if set[cd.nets[i].Name] {
				cd.nets[i].Class = to
			}
		}
		cd.noPick, cd.memPick = map[string]bool{}, map[string]bool{}
	}
	picked := func(m map[string]bool) []string {
		var out []string
		for k, on := range m {
			if on {
				out = append(out, k)
			}
		}
		sort.Strings(out)
		return out
	}
	memShown := filterNets(mem, cd.memSearch)
	bsz := imgui.Vec2{X: mid, Y: 0}
	imgui.BeginDisabledV(len(picked(cd.noPick)) == 0)
	if dialogButton(">", bsz) {
		move(picked(cd.noPick), cur)
	}
	imgui.EndDisabled()
	imgui.BeginDisabledV(len(noShown) == 0)
	if dialogButton(">>", bsz) {
		move(noShown, cur)
	}
	imgui.EndDisabled()
	imgui.BeginDisabledV(len(picked(cd.memPick)) == 0 || cur == 0)
	if dialogButton("<", bsz) {
		move(picked(cd.memPick), 0)
	}
	imgui.EndDisabled()
	// Nets leave a class for the default class, which they cannot leave.
	imgui.BeginDisabledV(len(memShown) == 0 || cur == 0)
	if dialogButton("<<", bsz) {
		move(memShown, 0)
	}
	imgui.EndDisabled()
	imgui.EndGroup()
	imgui.SameLine()
	cd.netList("Member", "##memsearch", &cd.memSearch, mem, cd.memPick, col, listH)
}

// netList draws one list of nets with its search field; it returns the
// nets shown (those matching the search).
func (cd *classDialog) netList(title, searchID string, search *string, nets []string, pick map[string]bool, w, h float32) []string {
	imgui.BeginGroup()
	imgui.Text(title)
	imgui.SetNextItemWidth(w)
	imgui.InputTextWithHint(searchID, "Search", search, 0, nil)
	noteField("field:"+title, *search)
	shown := filterNets(nets, *search)
	if imgui.BeginListBoxV("##"+title, imgui.Vec2{X: w, Y: h}) {
		for _, n := range shown {
			if selectableV(n+"##"+title, pick[n], 0, imgui.Vec2{}) {
				if !imgui.CurrentIO().KeyCtrl() {
					for k := range pick {
						delete(pick, k)
					}
				}
				pick[n] = !pick[n]
			}
		}
		imgui.EndListBox()
	}
	imgui.EndGroup()
	return shown
}

// filterNets keeps the nets containing the search text (any case).
func filterNets(nets []string, search string) []string {
	s := strings.ToUpper(strings.TrimSpace(search))
	if s == "" {
		return nets
	}
	var out []string
	for _, n := range nets {
		if strings.Contains(strings.ToUpper(n), s) {
			out = append(out, n)
		}
	}
	return out
}

// rulesTab: each class's name, width, drill and clearances (the matrix,
// or the class's own clearance when folded).
func (cd *classDialog) rulesTab() {
	const fw = float32(110)
	sp := imgui.CurrentStyle().ItemSpacing().X
	x0 := imgui.CursorPosX()
	xName := x0 + 36
	col := func(i int) float32 { return xName + float32(i)*(fw+sp) }
	imgui.Text("Nr")
	for i, h := range []string{"Name", "Width", "Drill"} {
		imgui.SameLineV(col(i), 0)
		imgui.Text(h)
	}
	imgui.SameLineV(col(3), 0)
	if cd.folded {
		imgui.Text("Clearance")
	} else {
		imgui.Text("Clearance Matrix")
		for j, r := range cd.rows {
			if j == 0 {
				imgui.SetCursorPosX(col(3) + fw/2)
			} else {
				imgui.SameLineV(col(3+j)+fw/2, 0)
			}
			imgui.Text(strconv.Itoa(r.number))
		}
	}
	for i := range cd.rows {
		r := &cd.rows[i]
		imgui.PushIDStr(fmt.Sprint("row", r.number))
		imgui.AlignTextToFramePadding()
		if qtRadio(strconv.Itoa(r.number), cd.active == i) {
			cd.active = i
		}
		noteButton(fmt.Sprintf("radio:%d", r.number), imgui.ItemRectMin(), imgui.ItemRectMax())
		// Fields are named for tests: "field:width 1", "field:clearance 1 0"
		// (class 1's clearance to class 0).
		field := func(c int, id string, v *string) {
			imgui.SameLineV(col(c), 0)
			imgui.SetNextItemWidth(fw)
			imgui.InputTextWithHint("##"+id, "", v, 0, nil)
			noteField("field:"+id, *v)
		}
		field(0, fmt.Sprint("name ", r.number), &r.name)
		field(1, fmt.Sprint("width ", r.number), &r.width)
		field(2, fmt.Sprint("drill ", r.number), &r.drill)
		if cd.folded {
			v := r.clr[r.number]
			if v == "" {
				v = "0mil"
			}
			field(3, fmt.Sprintf("clearance %d %d", r.number, r.number), &v)
			r.clr[r.number] = v
		} else {
			for j := 0; j <= i; j++ {
				k := cd.rows[j].number
				v := r.clr[k]
				if v == "" {
					v = "0mil"
				}
				field(3+j, fmt.Sprintf("clearance %d %d", r.number, k), &v)
				r.clr[k] = v
			}
		}
		imgui.PopID()
	}
	// Fold (<<, asks first) or unfold (>>) the matrix.
	right := imgui.CursorPosX() + imgui.ContentRegionAvail().X - px(36)
	if cd.folded {
		imgui.SetCursorPosX(right)
		if dialogButton(">>", imgui.Vec2{X: px(36), Y: 0}) {
			cd.folded = false
		}
	} else {
		imgui.SetCursorPosX(right)
		if dialogButton("<<", imgui.Vec2{X: px(36), Y: 0}) {
			cd.askFold = true
		}
	}
}

// foldQuestion asks before folding the matrix: the clearances between
// classes are dropped then.
func (cd *classDialog) foldQuestion() {
	if cd.askFold && !imgui.IsPopupOpenStr("Warning##fold") {
		imgui.OpenPopupStr("Warning##fold")
	}
	if !beginModal("Warning##fold", nil, imgui.WindowFlagsAlwaysAutoResize) {
		return
	}
	imgui.Text("Closing the Clearance Matrix drops the values that define\nthe clearances between different net classes.")
	imgui.Spacing()
	done := func() {
		cd.askFold = false
		imgui.CloseCurrentPopup()
	}
	if dialogButton("OK", imgui.Vec2{X: px(80), Y: 0}) || enterPressed() {
		for i := range cd.rows {
			r := &cd.rows[i]
			for k := range r.clr {
				if k != r.number {
					delete(r.clr, k)
				}
			}
		}
		cd.folded = true
		done()
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: px(80), Y: 0}) || escPressed() {
		done()
	}
	imgui.EndPopup()
}

// apply checks the values and applies the classes and memberships.
func (cd *classDialog) apply(d *drawingTab) bool {
	e := d.ed
	var defs []editor.ClassDef
	parse := func(r classRow, what, s string) (float64, bool) {
		v, err := e.ParseClassValue(s)
		if err != nil {
			cd.err = fmt.Sprintf("Class %d %s: %v", r.number, what, err)
			return 0, false
		}
		return v, true
	}
	for _, r := range cd.rows {
		if strings.TrimSpace(r.name) == "" {
			cd.err = fmt.Sprintf("Class %d has no name", r.number)
			return false
		}
		def := editor.ClassDef{Number: r.number, Name: strings.TrimSpace(r.name), Clearance: map[int]float64{}}
		var ok bool
		if def.Width, ok = parse(r, "width", r.width); !ok {
			return false
		}
		if def.Drill, ok = parse(r, "drill", r.drill); !ok {
			return false
		}
		for k, s := range r.clr {
			if def.Clearance[k], ok = parse(r, "clearance", s); !ok {
				return false
			}
		}
		defs = append(defs, def)
	}
	members := map[string]int{}
	for _, n := range cd.nets {
		members[strings.ToUpper(n.Name)] = n.Class
	}
	e.SetClasses(defs, members)
	e.Params.Class = cd.rows[cd.active].number
	cd.err = ""
	return true
}
