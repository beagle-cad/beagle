package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/scene"
)

// Library editor panels: the overview table, the device panel (prefix,
// value, variants, technologies, attributes), the CONNECT dialog and the
// symbol chooser for ADD.

const devicePanelWidth = 280

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// firstLine returns the first line of a description without HTML.
func firstLine(d *eagle.Description) string {
	if d == nil {
		return ""
	}
	t := strings.TrimSpace(htmlTag.ReplaceAllString(d.Text, " "))
	if i := strings.IndexByte(t, '\n'); i >= 0 {
		t = t[:i]
	}
	return strings.Join(strings.Fields(t), " ")
}

// tableOfContents is shown for a library with no object being edited: the
// library's description and a table of its objects.
func (d *drawingTab) tableOfContents() {
	lib := d.ed.File.Drawing.Library
	if lib == nil {
		return
	}
	if t := firstLine(lib.Description); t != "" {
		imgui.TextWrapped(t)
		imgui.Separator()
	}
	type row struct{ name, kind, ext, desc, use string }
	var rows []row
	users := map[string]int{}
	if lib.Devicesets != nil {
		for _, ds := range lib.Devicesets.Devicesets {
			n := 0
			if ds.Devices != nil {
				n = len(ds.Devices.Devices)
				for _, dv := range ds.Devices.Devices {
					if dv.Package.Set {
						users["p:"+dv.Package.V]++
					}
				}
			}
			if ds.Gates != nil {
				for _, g := range ds.Gates.Gates {
					users["s:"+g.Symbol]++
				}
			}
			rows = append(rows, row{ds.Name, "Device", ".dev", firstLine(ds.Description), plural(n, "variant")})
		}
	}
	if lib.Packages != nil {
		for _, p := range lib.Packages.Packages {
			rows = append(rows, row{p.Name, "Footprint", ".pac", firstLine(p.Description), "used by " + plural(users["p:"+p.Name], "device")})
		}
	}
	if lib.Symbols != nil {
		for _, s := range lib.Symbols.Symbols {
			rows = append(rows, row{s.Name, "Symbol", ".sym", firstLine(s.Description), "used by " + plural(users["s:"+s.Name], "gate")})
		}
	}
	filter := strings.ToLower(d.libPanel)
	flags := imgui.TableFlagsBorders | imgui.TableFlagsRowBg | imgui.TableFlagsResizable | imgui.TableFlagsScrollY
	if !imgui.BeginTableV("toc", 4, flags, imgui.Vec2{}, 0) {
		return
	}
	imgui.TableSetupScrollFreeze(0, 1)
	imgui.TableSetupColumn("Name")
	imgui.TableSetupColumn("Kind")
	imgui.TableSetupColumn("Use")
	imgui.TableSetupColumn("Description")
	imgui.TableHeadersRow()
	for i, r := range rows {
		if filter != "" && !strings.Contains(strings.ToLower(r.name), filter) {
			continue
		}
		imgui.TableNextRow()
		imgui.TableNextColumn()
		if selectableV(fmt.Sprintf("%s##toc%d", r.name, i), false, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) && imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
			d.exec(fmt.Sprintf("EDIT '%s%s';", r.name, r.ext))
			d.fit = true
		}
		imgui.TableNextColumn()
		imgui.Text(r.kind)
		imgui.TableNextColumn()
		imgui.Text(r.use)
		imgui.TableNextColumn()
		imgui.Text(r.desc)
	}
	imgui.EndTable()
}

// devicePanel shows the device being edited: prefix, value, variants
// with their packages and connection state, technologies and attributes.
// Changes run the device commands.
func (d *drawingTab) devicePanel() {
	ds := d.ed.Deviceset()
	if ds == nil {
		return
	}
	imgui.Text("Device " + ds.Name)
	imgui.Separator()
	prefix := ds.Prefix
	imgui.SetNextItemWidth(px(120))
	if imgui.InputTextWithHint("Prefix", "", &prefix, imgui.InputTextFlagsEnterReturnsTrue, nil) {
		d.exec(fmt.Sprintf("PREFIX '%s';", quoteParam(prefix)))
	}
	uv := ds.Uservalue
	if checkbox("Value can be set (VALUE ON)", &uv) {
		d.exec(map[bool]string{true: "VALUE ON;", false: "VALUE OFF;"}[uv])
	}
	imgui.Separator()
	imgui.Text("Variants")
	cur, hasCur := d.ed.CurrentVariant()
	var dev *eagle.Device
	if ds.Devices != nil {
		for i, dv := range ds.Devices.Devices {
			pkg := "(no package)"
			if dv.Package.Set {
				pkg = dv.Package.V
			}
			name := dv.Name
			if name == "" {
				name = "''"
			}
			mark := ""
			if dv.Package.Set && !d.fullyConnected(ds, dv) {
				mark = "  !"
			}
			sel := hasCur && dv.Name == cur
			if sel {
				dev = dv
			}
			if selectableV(fmt.Sprintf("%-10s %s%s##v%d", name, pkg, mark, i), sel, 0, imgui.Vec2{}) {
				d.exec(fmt.Sprintf("PACKAGE '%s';", quoteParam(dv.Name)))
			}
		}
	}
	if dialogButton0("New...") {
		d.focusCmdWith("PACKAGE ")
	}
	imgui.SameLine()
	if dialogButton0("Delete") && dev != nil {
		d.exec(fmt.Sprintf("PACKAGE '-%s';", quoteParam(dev.Name)))
	}
	imgui.SameLine()
	if dialogButton0("Connect...") && dev != nil {
		d.ShowConnect(d.ed)
	}
	if dev == nil {
		return
	}
	imgui.Separator()
	imgui.Text("Technologies")
	if dev.Technologies != nil {
		for _, t := range dev.Technologies.Technologies {
			name := t.Name
			if name == "" {
				name = "''"
			}
			imgui.BulletText(name)
		}
	}
	if dialogButton0("Add technology...") {
		d.focusCmdWith("TECHNOLOGY ")
	}
	imgui.Separator()
	imgui.Text("Attributes")
	if dev.Technologies != nil && len(dev.Technologies.Technologies) > 0 {
		for _, a := range dev.Technologies.Technologies[0].Attributes {
			kind := "variable"
			if !a.Constant.Set || a.Constant.V {
				kind = "constant"
			}
			imgui.BulletText(fmt.Sprintf("%s = %s (%s)", a.Name, a.Value.V, kind))
		}
	}
	if dialogButton0("Add attribute...") {
		d.focusCmdWith("ATTRIBUTE ")
	}
}

// fullyConnected reports whether every pin of the device's gates is
// connected in a variant.
func (d *drawingTab) fullyConnected(ds *eagle.Deviceset, dv *eagle.Device) bool {
	have := map[[2]string]bool{}
	if dv.Connects != nil {
		for _, c := range dv.Connects.Connects {
			have[[2]string{c.Gate, c.Pin}] = true
		}
	}
	if ds.Gates == nil {
		return true
	}
	for _, g := range ds.Gates.Gates {
		for _, p := range d.ed.SymbolPins(g.Symbol) {
			if !have[[2]string{g.Name, p}] {
				return false
			}
		}
	}
	return true
}

// --- CONNECT dialog ------------------------------------------------------------

// connectDialog assigns pads to pins for the current variant: select a pin
// and a pad and press Connect; select a connection and press Disconnect.
type connectDialog struct {
	opened  bool
	variant string
	pins    [][2]string // gate, pin
	pads    []string
	conns   map[[2]string][]string
	selPin  int
	selPad  int
	selConn [2]string
	pkg     string          // the variant's package
	others  []*eagle.Device // the other variants, for Copy from
}

// ShowConnect opens the CONNECT dialog (editor.ConnectUI).
func (d *drawingTab) ShowConnect(e *editor.Editor) {
	ds := e.Deviceset()
	variant, ok := e.CurrentVariant()
	if ds == nil || !ok {
		return
	}
	var dev *eagle.Device
	for _, dv := range ds.Devices.Devices {
		if dv.Name == variant {
			dev = dv
		}
	}
	if dev == nil || !dev.Package.Set {
		return
	}
	cd := &connectDialog{variant: variant, conns: map[[2]string][]string{}, selPin: -1, selPad: -1, pkg: dev.Package.V}
	for _, dv := range ds.Devices.Devices {
		if dv != dev && dv.Package.Set {
			cd.others = append(cd.others, dv)
		}
	}
	if ds.Gates != nil {
		for _, g := range ds.Gates.Gates {
			for _, p := range e.SymbolPins(g.Symbol) {
				cd.pins = append(cd.pins, [2]string{g.Name, p})
			}
		}
	}
	cd.pads = e.PackagePads(dev.Package.V)
	if dev.Connects != nil {
		for _, c := range dev.Connects.Connects {
			k := [2]string{c.Gate, c.Pin}
			cd.conns[k] = append(cd.conns[k], strings.Fields(c.Pad)...)
		}
	}
	d.connDlg = cd
}

func (cd *connectDialog) used(pad string) bool {
	for _, ps := range cd.conns {
		for _, p := range ps {
			if p == pad {
				return true
			}
		}
	}
	return false
}

func (cd *connectDialog) draw(d *drawingTab) {
	// Eagle's title: the package variant and its package ("Connect
	// (R0805)" for the variant '').
	title := fmt.Sprintf("Connect %s (%s)###connect", cd.variant, cd.pkg)
	if !cd.opened {
		imgui.OpenPopupStr(title)
		cd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(818, 381), imgui.CondFirstUseEver)
	if !beginModal(title, nil, 0) {
		cd.opened = false
		return
	}
	// Three columns: the free pins, the free pads, the connections; each
	// with its button below.
	sp := imgui.CurrentStyle().ItemSpacing().X
	cw := (imgui.ContentRegionAvail().X - 2*sp) / 3
	h := imgui.ContentRegionAvail().Y - 3*imgui.FrameHeightWithSpacing() - imgui.TextLineHeightWithSpacing() - 8
	var keys [][2]string
	for k, v := range cd.conns {
		if len(v) > 0 {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	column := func(label string, body func()) {
		imgui.BeginGroup()
		imgui.TextUnformatted(label)
		body()
		imgui.EndGroup()
	}
	table := func(id string, headers []string, body func()) {
		flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY | imgui.TableFlagsRowBg
		if imgui.BeginTableV(id, int32(len(headers)), flags, imgui.Vec2{X: cw, Y: h}, 0) {
			imgui.TableSetupScrollFreeze(0, 1)
			for _, hd := range headers {
				imgui.TableSetupColumn(hd)
			}
			imgui.TableHeadersRow()
			body()
			imgui.EndTable()
		}
	}
	row := func(label string, sel bool) bool {
		imgui.TableNextRow()
		imgui.TableNextColumn()
		return selectableV(label, sel, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{})
	}
	column("Pin", func() {
		table("##pins", []string{"Name"}, func() {
			for i, p := range cd.pins {
				if len(cd.conns[p]) == 0 && row(fmt.Sprintf("%s.%s##p%d", p[0], p[1], i), cd.selPin == i) {
					cd.selPin = i
				}
			}
		})
		if dialogButton("Connect", imgui.Vec2{X: cw, Y: 0}) && cd.selPin >= 0 && cd.selPad >= 0 {
			k := cd.pins[cd.selPin]
			cd.conns[k] = append(cd.conns[k], cd.pads[cd.selPad])
			cd.selPin, cd.selPad = -1, -1
		}
	})
	imgui.SameLine()
	column("Pad", func() {
		table("##pads", []string{"Name"}, func() {
			for i, p := range cd.pads {
				if !cd.used(p) && row(p+"##d"+fmt.Sprint(i), cd.selPad == i) {
					cd.selPad = i
				}
			}
		})
		// Append: the pad joins the selected connection's pin (a pin on
		// several pads).
		if dialogButton("Append", imgui.Vec2{X: cw, Y: 0}) && cd.selConn != ([2]string{}) && cd.selPad >= 0 {
			cd.conns[cd.selConn] = append(cd.conns[cd.selConn], cd.pads[cd.selPad])
			cd.selPad = -1
		}
	})
	imgui.SameLine()
	column("Connection", func() {
		table("##conns", []string{"Pin", "Pad"}, func() {
			for _, k := range keys {
				if row(fmt.Sprintf("%s.%s##c%s%s", k[0], k[1], k[0], k[1]), cd.selConn == k) {
					cd.selConn = k
				}
				noteButton(fmt.Sprintf("item:%s.%s  %s", k[0], k[1], strings.Join(cd.conns[k], " ")), imgui.ItemRectMin(), imgui.ItemRectMax())
				imgui.TableNextColumn()
				imgui.TextUnformatted(strings.Join(cd.conns[k], " "))
			}
		})
		if dialogButton("Disconnect", imgui.Vec2{X: cw, Y: 0}) && cd.selConn != ([2]string{}) {
			delete(cd.conns, cd.selConn)
			cd.selConn = [2]string{}
		}
	})
	// Copy from: another package variant's connections (with the same
	// pads).
	imgui.BeginDisabledV(len(cd.others) == 0)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Copy from:")
	imgui.SameLineV(imgui.WindowWidth()/2, 0)
	imgui.SetNextItemWidth(-1)
	labels := append([]string{""}, cd.othersNames()...)
	cur := int32(0)
	if comboStrarr("##copyfrom", &cur, labels, int32(len(labels))) && cur > 0 {
		cd.copyFrom(cd.others[cur-1])
	}
	imgui.EndDisabled()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) {
		var conns []editor.Connection
		for _, p := range cd.pins {
			if pads := cd.conns[p]; len(pads) > 0 {
				conns = append(conns, editor.Connection{Gate: p[0], Pin: p[1], Pads: pads})
			}
		}
		d.ed.SetConnects(cd.variant, conns)
		imgui.CloseCurrentPopup()
		d.connDlg = nil
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		imgui.CloseCurrentPopup()
		d.connDlg = nil
	}
	imgui.EndPopup()
}

func (cd *connectDialog) othersNames() []string {
	var out []string
	for _, o := range cd.others {
		out = append(out, fmt.Sprintf("%s (%s)", o.Name, o.Package.V))
	}
	return out
}

// copyFrom takes another variant's connections, for the pins and pads this
// one has.
func (cd *connectDialog) copyFrom(dev *eagle.Device) {
	pads := map[string]bool{}
	for _, p := range cd.pads {
		pads[p] = true
	}
	cd.conns = map[[2]string][]string{}
	if dev.Connects == nil {
		return
	}
	for _, c := range dev.Connects.Connects {
		k := [2]string{c.Gate, c.Pin}
		for _, p := range strings.Fields(c.Pad) {
			if pads[p] {
				cd.conns[k] = append(cd.conns[k], p)
			}
		}
	}
}

// --- Symbol chooser for ADD in the device editor ---------------------------------

// symbolChooserState is ADD's dialog in the device editor, as Eagle's
// "Add": the library's symbols, the selected one's preview and
// description; OK adds it (it hangs at the mouse).
type symbolChooserState struct {
	sel  string
	view preview
}

func (d *drawingTab) chooseSymbol() {
	const title = "Add###addsymbol"
	if !imgui.IsPopupOpenStr(title) {
		imgui.OpenPopupStr(title)
		d.symChooser = symbolChooserState{}
	}
	imgui.SetNextWindowSizeV(dialogSize(592, 615), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		return
	}
	sc := &d.symChooser
	lib := d.ed.File.Drawing.Library
	var syms []*eagle.Symbol
	if lib != nil && lib.Symbols != nil {
		syms = append(syms, lib.Symbols.Symbols...)
	}
	sort.Slice(syms, func(i, j int) bool { return strings.ToUpper(syms[i].Name) < strings.ToUpper(syms[j].Name) })
	if sc.sel == "" && len(syms) > 0 {
		sc.sel = syms[0].Name
	}
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	h := imgui.ContentRegionAvail().Y - foot
	ok := false
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY
	if imgui.BeginTableV("##symbols", 1, flags, imgui.Vec2{X: px(275), Y: h}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumn("Symbol")
		imgui.TableHeadersRow()
		for _, s := range syms {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(s.Name+"##sym", sc.sel == s.Name, imgui.SelectableFlagsAllowDoubleClick|imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				sc.sel = s.Name
				ok = imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft)
			}
		}
		imgui.EndTable()
	}
	imgui.SameLine()
	imgui.BeginGroup()
	var sym *eagle.Symbol
	for _, s := range syms {
		if s.Name == sc.sel {
			sym = s
		}
	}
	var build func() *scene.Scene
	key := ""
	if sym != nil {
		key = sym.Name
		build = func() *scene.Scene { return scene.Symbol(sym) }
	}
	sc.view.draw("symbol", key, build, false, imgui.Vec2{X: 0, Y: h * 0.5})
	imgui.BeginChildStrV("##symdesc", imgui.Vec2{X: 0, Y: h*0.5 - imgui.CurrentStyle().ItemSpacing().Y}, imgui.ChildFlagsBorders, 0)
	if sym != nil {
		imgui.TextWrapped(strings.ReplaceAll(firstLine(sym.Description), "%", "%%"))
	}
	imgui.EndChild()
	imgui.EndGroup()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive()) {
		ok = true
	}
	if ok && sc.sel != "" {
		d.symbolChooser = false
		d.startCommand(fmt.Sprintf("ADD '%s'", quoteParam(sc.sel)))
		imgui.CloseCurrentPopup()
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		// Eagle: ADD ends with its dialog.
		d.symbolChooser = false
		if d.ed.Active() == "ADD" {
			d.ed.Stop()
		}
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
