package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/scene"
)

// The device editor's dialogs, as Eagle's: TECHNOLOGY's "Technologies of
// R ()", PACKAGE's "Create new package variant for R" and ATTRIBUTE's
// "Attributes of R ()". Each opens for the command without parameters
// (editor.LibDialogs).

// techName shows a technology as Eagle's lists do (two single quotes for
// the empty name).
func techName(t string) string {
	if t == "" {
		return "''"
	}
	return t
}

// libDialogs holds the open device editor dialog of a drawing.
type libDialogs struct {
	tech *techDialog
	pkg  *pkgVariantDialog
	attr *attrDialog
}

// --- Technologies -----------------------------------------------------------------

// techDialog lists the library's technologies with the variant's checked;
// New adds one. OK makes the checked ones the variant's technologies.
type techDialog struct {
	opened  bool
	title   string
	names   []string
	checked map[string]bool
	had     map[string]bool
	newName string
}

// ShowTechnologies opens "Technologies of" (editor.LibDialogs).
func (d *drawingTab) ShowTechnologies() {
	ds := d.ed.Deviceset()
	variant, _ := d.ed.CurrentVariant()
	techs, err := d.ed.DeviceTechnologies()
	if ds == nil || err != nil {
		return
	}
	td := &techDialog{title: fmt.Sprintf("Technologies of %s (%s)", ds.Name, variant), checked: map[string]bool{}, had: map[string]bool{}}
	for _, t := range techs {
		td.checked[t], td.had[t] = true, true
	}
	seen := map[string]bool{}
	for _, t := range append(d.ed.LibraryTechnologies(), techs...) {
		if !seen[t] {
			seen[t] = true
			td.names = append(td.names, t)
		}
	}
	sort.Strings(td.names)
	d.libDlg.tech = td
}

func (td *techDialog) draw(d *drawingTab) {
	title := td.title + "###technologies"
	if !td.opened {
		imgui.OpenPopupStr(title)
		td.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(592, 615), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.libDlg.tech = nil
		return
	}
	foot := 2*imgui.FrameHeightWithSpacing() + imgui.TextLineHeightWithSpacing() + 2*imgui.CurrentStyle().ItemSpacing().Y
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY
	if imgui.BeginTableV("##techs", 1, flags, imgui.Vec2{X: 0, Y: -foot}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumn("Technologies")
		imgui.TableHeadersRow()
		for _, t := range td.names {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			v := td.checked[t]
			if checkbox(techName(t)+"##t"+t, &v) {
				td.checked[t] = v
			}
		}
		imgui.EndTable()
	}
	imgui.TextUnformatted("New")
	imgui.SetNextItemWidth(-1)
	if imgui.InputTextWithHint("##newtech", "", &td.newName, imgui.InputTextFlagsEnterReturnsTrue|imgui.InputTextFlagsCharsUppercase, nil) {
		if n := strings.TrimSpace(td.newName); n != "" {
			if !td.checked[n] && !contains(td.names, n) {
				td.names = append(td.names, n)
				sort.Strings(td.names)
			}
			td.checked[n] = true
		}
		td.newName = ""
	}
	noteField("field:New", td.newName)
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) {
		q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
		var cmds []string
		for _, t := range td.names {
			switch {
			case td.checked[t] && !td.had[t]:
				cmds = append(cmds, "TECHNOLOGY "+q(t)+";")
			case !td.checked[t] && td.had[t]:
				cmds = append(cmds, "TECHNOLOGY -"+q(t)+";")
			}
		}
		if len(cmds) > 0 {
			d.exec(strings.Join(cmds, " "))
		}
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.libDlg.tech = nil
	}
	imgui.EndPopup()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// --- Package variant ------------------------------------------------------------

// pkgVariantDialog lists the library's packages (Name, Description) with a
// preview and the selected one's description, and the new variant's name.
// OK runs PACKAGE package variant.
type pkgVariantDialog struct {
	opened  bool
	title   string
	sel     int
	name    string
	view    preview
	pkgs    []*eagle.Package
	library *eagle.Library
}

// ShowPackageVariant opens "Create new package variant" (editor.LibDialogs).
func (d *drawingTab) ShowPackageVariant() {
	ds := d.ed.Deviceset()
	lib := d.ed.File.Drawing.Library
	if ds == nil || lib == nil {
		return
	}
	pd := &pkgVariantDialog{title: "Create new package variant for " + ds.Name, sel: -1, library: lib}
	pd.view.light = true
	if lib.Packages != nil {
		pd.pkgs = append(pd.pkgs, lib.Packages.Packages...)
	}
	sort.Slice(pd.pkgs, func(i, j int) bool { return strings.ToUpper(pd.pkgs[i].Name) < strings.ToUpper(pd.pkgs[j].Name) })
	if len(pd.pkgs) > 0 {
		pd.sel = 0
	}
	d.libDlg.pkg = pd
}

func (pd *pkgVariantDialog) draw(d *drawingTab) {
	title := pd.title + "###pkgvariant"
	if !pd.opened {
		imgui.OpenPopupStr(title)
		pd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(550, 497), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.libDlg.pkg = nil
		return
	}
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	h := imgui.ContentRegionAvail().Y - foot
	lw := px(254)
	imgui.BeginGroup()
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY | imgui.TableFlagsResizable
	listH := h - imgui.TextLineHeightWithSpacing() - imgui.FrameHeightWithSpacing()
	if imgui.BeginTableV("##pkgs", 2, flags, imgui.Vec2{X: lw, Y: listH}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthFixed, px(100), 0)
		imgui.TableSetupColumn("Description")
		imgui.TableHeadersRow()
		for i, p := range pd.pkgs {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(p.Name+"##pk", pd.sel == i, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				pd.sel = i
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(firstLine(p.Description))
		}
		imgui.EndTable()
	}
	imgui.TextUnformatted("Variant name")
	imgui.SetNextItemWidth(lw)
	imgui.InputTextWithHint("##variantname", "", &pd.name, 0, nil)
	noteField("field:Variant name", pd.name)
	imgui.EndGroup()
	imgui.SameLine()
	imgui.BeginGroup()
	var build func() *scene.Scene
	key := ""
	if pd.sel >= 0 {
		p := pd.pkgs[pd.sel]
		key = p.Name
		build = func() *scene.Scene { return scene.Package(p, nil) }
	}
	pw := (imgui.ContentRegionAvail().X - imgui.CurrentStyle().ItemSpacing().X) / 2
	pd.view.draw("pkgvariant", key, build, true, imgui.Vec2{X: pw, Y: h * 0.5})
	imgui.SameLine()
	imgui.BeginChildStrV("##pkg3d", imgui.Vec2{X: 0, Y: h * 0.5}, imgui.ChildFlagsBorders, 0)
	imgui.EndChild()
	imgui.BeginChildStrV("##pkgdesc", imgui.Vec2{X: 0, Y: h*0.5 - imgui.CurrentStyle().ItemSpacing().Y}, imgui.ChildFlagsBorders, 0)
	if pd.sel >= 0 {
		p := pd.pkgs[pd.sel]
		imgui.TextUnformatted("Footprint: " + p.Name)
		imgui.Spacing()
		imgui.TextWrapped(strings.ReplaceAll(firstLine(p.Description), "%", "%%"))
	}
	imgui.EndChild()
	imgui.EndGroup()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 3*bw - 2*imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) && pd.sel >= 0 {
		q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
		d.exec(fmt.Sprintf("PACKAGE %s %s;", q(pd.pkgs[pd.sel].Name), q(strings.TrimSpace(pd.name))))
		close = true
	}
	imgui.SameLine()
	if dialogButton("Import...", imgui.Vec2{X: bw, Y: 0}) {
		// Eagle's "Import Package": the ADD browser's footprints over the
		// libraries (with Open Library Manager); OK copies the package
		// into the library, where the list shows it chosen.
		ad := newAddDialog()
		ad.importExt, ad.importTitle = ".pac", "Import Package"
		ad.imported = func(name string) { pd.reload(d, name) }
		d.addDlg = ad
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.libDlg.pkg = nil
	} else if d.addDlg != nil && d.addDlg.importExt != "" {
		d.addDlg.draw(d) // Import Package, over this dialog
	}
	imgui.EndPopup()
}

// --- Attributes -------------------------------------------------------------------

// attrDialog is the variant's attributes by technology (rows) and name
// (columns); New, Change and Del edit them, OK applies.
type attrDialog struct {
	opened bool
	title  string
	techs  []string
	cur    string
	attrs  map[string]map[string]editor.AttrValue
	sel    [2]string // technology, attribute
	edit   *attrEdit
}

// attrEdit is New attribute / Change attribute.
type attrEdit struct {
	title, name, value string
	old                string
	constant           int32 // 0 constant, 1 variable
	all                int32 // 0 current technology, 1 all
	opened             bool
}

// ShowAttributes opens "Attributes of" (editor.LibDialogs).
func (d *drawingTab) ShowAttributes() {
	ds := d.ed.Deviceset()
	variant, _ := d.ed.CurrentVariant()
	techs, cur, attrs, err := d.ed.DeviceAttributeTable()
	if ds == nil || err != nil {
		if err != nil {
			d.errMsg = err.Error()
		}
		return
	}
	d.libDlg.attr = &attrDialog{title: fmt.Sprintf("Attributes of %s (%s)", ds.Name, variant), techs: techs, cur: cur, attrs: attrs}
}

// names are the attribute names of all technologies, sorted.
func (ad *attrDialog) names() []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range ad.attrs {
		for n := range m {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

func (ad *attrDialog) draw(d *drawingTab) {
	title := ad.title + "###attributes"
	if !ad.opened {
		imgui.OpenPopupStr(title)
		ad.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(454, 297), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.libDlg.attr = nil
		return
	}
	names := ad.names()
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	flags := imgui.TableFlagsBorders | imgui.TableFlagsScrollY | imgui.TableFlagsScrollX
	if imgui.BeginTableV("##attrs", int32(1+len(names)), flags, imgui.Vec2{X: 0, Y: -foot}, 0) {
		imgui.TableSetupScrollFreeze(1, 1)
		imgui.TableSetupColumnV("Technologies", imgui.TableColumnFlagsWidthFixed, px(100), 0)
		for _, n := range names {
			imgui.TableSetupColumnV(n, imgui.TableColumnFlagsWidthFixed, px(100), 0)
		}
		imgui.TableHeadersRow()
		for _, t := range ad.techs {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(techName(t)+"##tech", ad.sel == [2]string{t, ""}, imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				ad.sel = [2]string{t, ""}
			}
			for _, n := range names {
				imgui.TableNextColumn()
				v, ok := ad.attrs[t][n]
				label := v.Value
				if !ok {
					label = ""
				}
				if selectableV(fmt.Sprintf("%s##%s.%s", label, t, n), ad.sel == [2]string{t, n}, imgui.SelectableFlagsNoAutoClosePopups|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
					ad.sel = [2]string{t, n}
					if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
						ad.change()
					}
				}
				noteButton(fmt.Sprintf("cell:%s.%s", t, n), imgui.ItemRectMin(), imgui.ItemRectMax())
			}
		}
		imgui.EndTable()
	}
	bw := px(78)
	gap := (imgui.ContentRegionAvail().X - 5*bw) / 4
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) {
		if err := d.ed.SetDeviceAttributeTable(ad.attrs); err != nil {
			d.errMsg = err.Error()
		}
		close = true
	}
	imgui.SameLineV(0, gap)
	if dialogButton("New", imgui.Vec2{X: bw, Y: 0}) {
		ad.edit = &attrEdit{title: "New attribute", constant: 1}
	}
	cell := ad.sel[1] != ""
	imgui.SameLineV(0, gap)
	imgui.BeginDisabledV(!cell)
	if dialogButton("Change", imgui.Vec2{X: bw, Y: 0}) {
		ad.change()
	}
	imgui.SameLineV(0, gap)
	if dialogButton("Del", imgui.Vec2{X: bw, Y: 0}) {
		for _, m := range ad.attrs {
			delete(m, ad.sel[1])
		}
		ad.sel = [2]string{}
	}
	imgui.EndDisabled()
	imgui.SameLineV(0, gap)
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || (escPressed() && ad.edit == nil) {
		close = true
	}
	if ad.edit != nil && !ad.edit.draw(ad) {
		ad.edit = nil
	}
	if close {
		imgui.CloseCurrentPopup()
		d.libDlg.attr = nil
	}
	imgui.EndPopup()
}

// change opens Change attribute for the selected cell.
func (ad *attrDialog) change() {
	t, n := ad.sel[0], ad.sel[1]
	if n == "" {
		return
	}
	v := ad.attrs[t][n]
	ae := &attrEdit{title: "Change attribute", name: n, old: n, value: v.Value, constant: 1}
	if v.Constant {
		ae.constant = 0
	}
	ad.edit = ae
}

// draw shows New / Change attribute; it reports whether it stays open.
func (ae *attrEdit) draw(ad *attrDialog) bool {
	if !ae.opened {
		imgui.OpenPopupStr(ae.title)
		ae.opened = true
	}
	if !beginModal(ae.title, nil, imgui.WindowFlagsAlwaysAutoResize) {
		return false
	}
	// Eagle's: the fields at 89, 116 wide.
	lw, fw := px(89), px(116)
	field := func(label string, v *string) {
		imgui.AlignTextToFramePadding()
		imgui.TextUnformatted(label)
		imgui.SameLineV(lw, 0)
		imgui.SetNextItemWidth(fw)
		flags := imgui.InputTextFlags(0)
		if label == "Name" {
			flags = imgui.InputTextFlagsCharsUppercase // attribute names are upper case
		}
		imgui.InputTextWithHint("##"+label, "", v, flags, nil)
		noteField("field:"+label, *v)
	}
	field("Name", &ae.name)
	field("Value", &ae.value)
	imgui.SetCursorPosX(lw)
	imgui.SetNextItemWidth(fw)
	comboStrarr("##constant", &ae.constant, []string{"constant", "variable"}, 2)
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Technologies")
	imgui.SameLineV(lw, 0)
	imgui.SetNextItemWidth(fw)
	comboStrarr("##scope", &ae.all, []string{fmt.Sprintf("current (%s)", techName(ad.cur)), "all"}, 2)
	open := true
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) {
		n := strings.ToUpper(strings.TrimSpace(ae.name))
		if n != "" {
			if ae.old != "" && ae.old != n {
				for _, m := range ad.attrs {
					if v, ok := m[ae.old]; ok {
						m[n] = v
						delete(m, ae.old)
					}
				}
			}
			for _, t := range ad.techs {
				if ad.attrs[t] == nil {
					ad.attrs[t] = map[string]editor.AttrValue{}
				}
				// Every technology has the attribute; the value goes to the
				// current one, or all.
				v := ad.attrs[t][n]
				if ae.all == 1 || t == ad.cur {
					v.Value = ae.value
				}
				v.Constant = ae.constant == 0
				ad.attrs[t][n] = v
			}
			ad.sel = [2]string{ad.cur, n}
			open = false
		}
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		open = false
	}
	if !open {
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
	return open
}

// reload lists the library's packages again, choosing the one named.
func (pd *pkgVariantDialog) reload(d *drawingTab, name string) {
	pd.pkgs = nil
	if lib := d.ed.File.Drawing.Library; lib != nil && lib.Packages != nil {
		pd.pkgs = append(pd.pkgs, lib.Packages.Packages...)
	}
	sort.Slice(pd.pkgs, func(i, j int) bool { return strings.ToUpper(pd.pkgs[i].Name) < strings.ToUpper(pd.pkgs[j].Name) })
	for i, p := range pd.pkgs {
		if strings.EqualFold(p.Name, name) {
			pd.sel = i
		}
	}
}
