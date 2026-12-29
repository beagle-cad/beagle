package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// The Inspector panel as Eagle 9.6.1's: sections that fold, a 28 pixel
// header each (250 gray, a triangle, the bold title).
//   - Nothing selected: "Nothing Selected", and in a board "Board
//     Information" (the size, the elements on each side, the signals and
//     airwires, the pads, vias, holes and copper pours).
//   - One object: "Properties of <kind>" with the Properties dialog's rows
//     (labels at 6, 100 wide; fields at 112, 234 wide, 30 apart; check
//     boxes and text 20 apart), which change the object at once (a field
//     on Enter or when left); "Attributes" (folded) for parts; "Quick
//     Actions": buttons for the object.
//   - Several: "Shown Types" (a check box per kind, three to a row, which
//     narrow the rest to those kinds), "Properties of Assorted Objects"
//     (the properties all of them have: a value where they agree; "No
//     Common Properties" when none), "Selected Objects" (a table of the
//     objects, a column per property).

// inspState is the panel's own state: the sections folded, the kinds
// hidden, the field being edited.
type inspState struct {
	folded map[string]bool
	hidden map[string]bool
	edit   map[string]string // the text of fields being typed, by property
	key    string            // the selection the edits belong to
}

var (
	inspHeaderBg = rgb(250, 250, 250)
	inspArrow    = rgb(60, 60, 60)
	inspFrame    = rgb(153, 153, 153)
)

func (d *drawingTab) inspectorPanel() {
	e := d.ed
	s := &d.insp
	if s.folded == nil {
		// Eagle opens Attributes folded.
		s.folded, s.hidden, s.edit = map[string]bool{"Attributes": true}, map[string]bool{}, map[string]string{}
	}
	o := imgui.CursorScreenPos()
	w := imgui.ContentRegionAvail().X
	h := imgui.ContentRegionAvail().Y
	dl := imgui.WindowDrawList()
	dl.AddRectFilled(o, imgui.Vec2{X: o.X + w, Y: o.Y + h}, col(dockBg))
	refs := e.SelectionRefs()
	key := fmt.Sprint(len(refs))
	for _, r := range refs {
		key += fmt.Sprintf("%p", r.Obj)
	}
	if key != s.key {
		s.key, s.edit = key, map[string]string{}
	}
	imgui.PushStyleColorVec4(imgui.ColChildBg, dockBg)
	imgui.BeginChildStrV("##insp", imgui.Vec2{X: w, Y: h}, imgui.ChildFlagsNone, 0)
	switch len(refs) {
	case 0:
		d.inspNothing()
	case 1:
		d.inspOne(refs[0])
	default:
		d.inspMany(refs)
	}
	imgui.EndChild()
	imgui.PopStyleColor()
}

// inspSection draws a section's header; it reports whether it is open (a
// click folds and unfolds it).
func (d *drawingTab) inspSection(title string) bool {
	s := &d.insp
	dl := imgui.WindowDrawList()
	o := imgui.CursorScreenPos()
	w := imgui.ContentRegionAvail().X
	hh := px(28)
	a, b := o, imgui.Vec2{X: o.X + w, Y: o.Y + hh}
	if imgui.InvisibleButton("##sec"+title, imgui.Vec2{X: w, Y: hh}) {
		s.folded[title] = !s.folded[title]
	}
	noteButton("section:"+title, a, b)
	dl.AddRectFilled(a, b, col(inspHeaderBg))
	open := !s.folded[title]
	cx, cy := o.X+px(16), o.Y+hh/2
	if open {
		dl.AddTriangleFilled(imgui.Vec2{X: cx - px(5), Y: cy - px(3)}, imgui.Vec2{X: cx + px(5), Y: cy - px(3)}, imgui.Vec2{X: cx, Y: cy + px(3)}, col(inspArrow))
	} else {
		dl.AddTriangleFilled(imgui.Vec2{X: cx - px(3), Y: cy - px(5)}, imgui.Vec2{X: cx + px(3), Y: cy}, imgui.Vec2{X: cx - px(3), Y: cy + px(5)}, col(inspArrow))
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(32), Y: cy - imgui.TextLineHeight()/2})
	boldText(title)
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: b.Y})
	return open
}

func (d *drawingTab) inspNothing() {
	w := imgui.ContentRegionAvail().X
	o := imgui.CursorScreenPos()
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + (w-imgui.CalcTextSize("Nothing Selected").X)/2, Y: o.Y + px(10)})
	boldText("Nothing Selected")
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: o.Y + px(33)})
	info := d.ed.BoardInformation()
	if info == nil || !d.inspSection("Board Information") {
		return
	}
	y := imgui.CursorScreenPos().Y + px(3)
	for i, g := range info {
		if i > 0 {
			y += px(8)
		}
		for _, r := range g.Rows {
			imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(40), Y: y + (px(20)-imgui.TextLineHeight())/2})
			imgui.TextUnformatted(r[0])
			imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(115), Y: y + (px(20)-imgui.TextLineHeight())/2})
			imgui.TextUnformatted(r[1])
			noteItem("info:" + g.Title + " " + r[0] + " " + r[1])
			y += px(20)
		}
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: y})
	imgui.Dummy(imgui.Vec2{X: 1, Y: px(4)})
}

func (d *drawingTab) inspOne(r editor.Ref) {
	e := d.ed
	if d.inspSection("Properties of " + e.PropertiesTitle(r)) {
		d.inspProps(e.Properties(r), func(vals map[string]string) error { return e.SetProperties(r, vals) })
	}
	if attrs := e.PropertyAttributes(r); attrs != nil || r.Kind == editor.RElement || r.Kind == editor.RInstance {
		if d.inspSection("Attributes") {
			o := imgui.CursorScreenPos()
			y := o.Y + px(4)
			for _, a := range attrs {
				imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(6), Y: y + (px(20)-imgui.TextLineHeight())/2})
				imgui.TextUnformatted(a[0])
				imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(112), Y: y + (px(20)-imgui.TextLineHeight())/2})
				imgui.TextUnformatted(a[1])
				y += px(20)
			}
			imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: y + px(4)})
		}
	}
	if d.inspSection("Quick Actions") {
		d.inspActions([]editor.Ref{r})
	}
}

func (d *drawingTab) inspMany(refs []editor.Ref) {
	e := d.ed
	s := &d.insp
	var kinds []string
	seen := map[string]bool{}
	for _, r := range refs {
		k := e.SelectionKind(r)
		if !seen[k] {
			seen[k] = true
			kinds = append(kinds, k)
		}
	}
	sort.Strings(kinds)
	if d.inspSection("Shown Types") {
		o := imgui.CursorScreenPos()
		y := o.Y + px(14)
		for i, k := range kinds {
			if i > 0 && i%3 == 0 {
				y += px(20)
			}
			imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(12) + float32(i%3)*px(106), Y: y})
			on := !s.hidden[k]
			if checkbox(k+"##shown", &on) {
				s.hidden[k] = !on
			}
		}
		imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: y + px(32)})
	}
	var shown []editor.Ref
	for _, r := range refs {
		if !s.hidden[e.SelectionKind(r)] {
			shown = append(shown, r)
		}
	}
	if d.inspSection("Properties of Assorted Objects") {
		props := e.CommonProperties(shown)
		if len(props) == 0 {
			o := imgui.CursorScreenPos()
			w := imgui.ContentRegionAvail().X
			t := "No Common Properties"
			imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + (w-imgui.CalcTextSize(t).X)/2, Y: o.Y + px(18)})
			imgui.TextUnformatted(t)
			imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: o.Y + px(54)})
		} else {
			d.inspProps(props, func(vals map[string]string) error { return e.SetPropertiesAll(shown, vals) })
		}
	}
	if d.inspSection("Selected Objects") {
		d.inspTable(shown)
	}
	if d.inspSection("Quick Actions") {
		d.inspActions(shown)
	}
}

// inspProps draws property rows; set applies changed values.
func (d *drawingTab) inspProps(props []editor.Property, set func(map[string]string) error) {
	s := &d.insp
	o := imgui.CursorScreenPos()
	w := imgui.ContentRegionAvail().X
	fieldX, fieldW := o.X+px(112), w-px(118)
	y := o.Y + px(4)
	apply := func(p editor.Property, v string) {
		if v == p.Value {
			return
		}
		if err := set(map[string]string{p.ID(): v}); err != nil {
			d.errMsg = err.Error()
		}
	}
	imgui.PushStyleVarVec2(imgui.StyleVarFramePadding, imgui.Vec2{X: px(6), Y: (px(24) - imgui.FontSize()) / 2})
	imgui.PushStyleVarFloat(imgui.StyleVarFrameBorderSize, 1)
	imgui.PushStyleColorVec4(imgui.ColBorder, inspFrame)
	label := func(t string, rowH float32) {
		imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(6), Y: y + (rowH-imgui.TextLineHeight())/2})
		imgui.TextUnformatted(t)
	}
	field := func(id string, p editor.Property, x, fw float32, val string, commit func(string)) {
		imgui.SetCursorScreenPos(imgui.Vec2{X: x, Y: y})
		imgui.SetNextItemWidth(fw)
		txt, editing := s.edit[id]
		if !editing {
			txt = val
		}
		imgui.BeginDisabledV(p.ReadOnly || p.Disabled)
		if imgui.InputTextWithHint("##"+id, "", &txt, imgui.InputTextFlagsEnterReturnsTrue, nil) {
			delete(s.edit, id)
			commit(txt)
		} else if imgui.IsItemActive() {
			s.edit[id] = txt
		} else if editing && imgui.IsItemDeactivated() {
			delete(s.edit, id)
			commit(txt)
		}
		imgui.EndDisabled()
		noteField("insp:"+p.Name, txt)
	}
	for i := 0; i < len(props); i++ {
		p := props[i]
		id := p.ID()
		switch {
		case p.Widget == "section":
			label(p.Name, px(20))
			y += px(20)
		case p.Widget == "check" && (p.Name == "Mirror" || p.Name == "Spin"):
			// Mirror and Spin side by side under Angle.
			imgui.SetCursorScreenPos(imgui.Vec2{X: fieldX, Y: y})
			on := p.Value == "yes"
			if checkbox(p.Name+"##insp", &on) {
				apply(p, yesNo(on))
			}
			if i+1 < len(props) && props[i+1].Name == "Spin" {
				q := props[i+1]
				imgui.SetCursorScreenPos(imgui.Vec2{X: fieldX + px(120), Y: y})
				on := q.Value == "yes"
				if checkbox("Spin##insp", &on) {
					apply(q, yesNo(on))
				}
				i++
			}
			y += px(20)
		case p.Widget == "check":
			label(p.Name, px(14))
			imgui.SetCursorScreenPos(imgui.Vec2{X: fieldX, Y: y})
			imgui.BeginDisabledV(p.ReadOnly || p.Disabled)
			on := p.Value == "yes"
			if checkbox("##c"+id, &on) {
				apply(p, yesNo(on))
			}
			imgui.EndDisabled()
			y += px(20)
		case p.Widget == "label":
			label(p.Name, px(14))
			imgui.SetCursorScreenPos(imgui.Vec2{X: fieldX, Y: y + (px(14)-imgui.TextLineHeight())/2})
			imgui.TextUnformatted(strings.SplitN(p.Value, "\n", 2)[0])
			y += px(20)
		case p.Widget == "xy":
			label(p.Name, px(24))
			xs, ys, _ := strings.Cut(p.Value, " ")
			half := (fieldW - px(6)) / 2
			field(id+".x", p, fieldX, half, xs, func(v string) { apply(p, v+" "+ys) })
			field(id+".y", p, fieldX+half+px(6), half, ys, func(v string) { apply(p, xs+" "+v) })
			y += px(30)
		case len(p.Choices) > 0 && !p.ReadOnly:
			label(p.Name, px(24))
			imgui.SetCursorScreenPos(imgui.Vec2{X: fieldX, Y: y})
			imgui.SetNextItemWidth(fieldW)
			if beginCombo("##"+id, p.Value) {
				for _, c := range p.Choices {
					if selectableV(c, c == p.Value, 0, imgui.Vec2{}) {
						apply(p, c)
					}
				}
				imgui.EndCombo()
			}
			noteCombo("insp:" + p.Name)
			y += px(30)
		default:
			label(p.Name, px(24))
			field(id, p, fieldX, fieldW, p.Value, func(v string) { apply(p, v) })
			y += px(30)
		}
	}
	imgui.PopStyleColor()
	imgui.PopStyleVarV(2)
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: y + px(2)})
	imgui.Dummy(imgui.Vec2{X: 1, Y: 1})
}

// inspTable is Selected Objects: a column per property any object has.
func (d *drawingTab) inspTable(refs []editor.Ref) {
	e := d.ed
	var cols []string
	have := map[string]bool{}
	rows := make([]map[string]string, len(refs))
	for i, r := range refs {
		rows[i] = map[string]string{}
		for _, p := range e.Properties(r) {
			if p.Widget == "section" || p.Widget == "label" || p.Widget == "allocation" {
				continue
			}
			rows[i][p.Name] = p.Value
			if !have[p.Name] {
				have[p.Name] = true
				cols = append(cols, p.Name)
			}
		}
	}
	// Eagle's columns first, in its order, then the others; parts first.
	order := map[string]int{}
	for i, c := range []string{"Name", "Value", "Layer", "Width", "Position", "X1", "Y1", "X2", "Y2", "Style", "Cap",
		"Diameter", "Drill", "Shape", "Spacing", "Pour", "Stop", "Size", "Ratio", "Font", "Align", "Net Class",
		"Via Length", "Populate", "Locked", "Airwires Hidden", "Curve", "Library", "Footprint", "Angle", "Length"} {
		order[c] = i + 1
	}
	rank := func(c string) int {
		if n, ok := order[c]; ok {
			return n
		}
		return 1000
	}
	sort.SliceStable(cols, func(i, j int) bool { return rank(cols[i]) < rank(cols[j]) })
	idx := make([]int, len(refs))
	for i := range idx {
		idx[i] = i
	}
	part := func(r editor.Ref) bool { return r.Kind == editor.RElement || r.Kind == editor.RInstance }
	sort.SliceStable(idx, func(i, j int) bool { return part(refs[idx[i]]) && !part(refs[idx[j]]) })
	w := imgui.ContentRegionAvail().X - px(12)
	h := max(imgui.ContentRegionAvail().Y-px(70), px(120))
	imgui.SetCursorPosX(imgui.CursorPosX() + px(6))
	pushQtTable()
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollX | imgui.TableFlagsScrollY | imgui.TableFlagsRowBg | imgui.TableFlagsResizable
	if imgui.BeginTableV("##inspobjs", int32(len(cols)+1), flags, imgui.Vec2{X: w, Y: h}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("", imgui.TableColumnFlagsWidthFixed, px(17), 0)
		for _, c := range cols {
			imgui.TableSetupColumnV(c, imgui.TableColumnFlagsWidthFixed, px(70), 0)
		}
		imgui.TableHeadersRow()
		for _, i := range idx {
			r := refs[i]
			imgui.TableNextRow()
			imgui.TableNextColumn()
			at := imgui.CursorScreenPos()
			selectTypeIcon(imgui.WindowDrawList(), e.SelectTypeOf(r), imgui.Vec2{X: at.X, Y: at.Y + px(1)}, px(12), false)
			for _, c := range cols {
				imgui.TableNextColumn()
				imgui.TextUnformatted(rows[i][c])
			}
		}
		imgui.EndTable()
	}
	popQtTable()
	imgui.Dummy(imgui.Vec2{X: 1, Y: px(4)})
}

// inspActions are the Quick Actions: for parts Delete, Attribute, Smash,
// Replace, Rotate and Mirror, for other objects Delete; they act on the
// selection as a group (a Ctrl+right click at its centre).
func (d *drawingTab) inspActions(refs []editor.Ref) {
	parts := len(refs) > 0
	for _, r := range refs {
		parts = parts && (r.Kind == editor.RElement || r.Kind == editor.RInstance)
	}
	type action struct{ icon, tip, cmd string }
	acts := []action{{"DELETE", "Delete", "DELETE"}}
	if parts {
		acts = append(acts, action{"ATTRIBUTE", "Attribute", "ATTRIBUTE"}, action{"SMASH", "Smash", "SMASH"},
			action{"REPLACE", "Replace", "REPLACE"}, action{"ROTATE", "Rotate", "ROTATE R90"}, action{"MIRROR", "Mirror", "MIRROR"})
	}
	o := imgui.CursorScreenPos()
	for i, a := range acts {
		imgui.SetCursorScreenPos(imgui.Vec2{X: o.X + px(6) + float32(i)*px(44), Y: o.Y + px(6)})
		if dialogButton("##qa"+a.icon, imgui.Vec2{X: px(38), Y: px(26)}) {
			d.quickAction(refs, a.cmd)
		}
		min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
		noteButton("quick:"+a.tip, min, max)
		if imgui.IsItemHovered() {
			tooltip(a.tip)
		}
		s := px(18)
		c := imgui.Vec2{X: (min.X+max.X)/2 - s/2, Y: (min.Y+max.Y)/2 - s/2}
		if !drawEagleIcon(imgui.WindowDrawList(), a.icon, c, imgui.Vec2{X: c.X + s, Y: c.Y + s}) {
			drawIcon(imgui.WindowDrawList(), a.icon, c, imgui.Vec2{X: c.X + s, Y: c.Y + s}, col(rgb(60, 60, 60)))
		}
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: o.X, Y: o.Y + px(40)})
	imgui.Dummy(imgui.Vec2{X: 1, Y: 1})
}

func (d *drawingTab) quickAction(refs []editor.Ref, cmd string) {
	e := d.ed
	// A single part by name (ATTRIBUTE and REPLACE wait for it so).
	if len(refs) == 1 {
		if n := e.RefName(refs[0]); n != "" {
			switch cmd {
			case "REPLACE":
				d.startCommand("REPLACE")
				return
			case "ATTRIBUTE":
				d.startCommand("ATTRIBUTE " + n)
				return
			}
			d.exec(cmd + " " + quoted(n) + ";")
			return
		}
	}
	at, ok := e.GroupSelection()
	if !ok {
		return
	}
	d.exec(fmt.Sprintf("%s (C> %gmm %gmm);", cmd, at.X, at.Y))
}
