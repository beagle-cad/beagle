package main

import (
	"strings"

	"beagle/internal/editor"
	"beagle/internal/scene"

	"github.com/AllenDang/cimgui-go/imgui"
)

// chgPkgDialog is Eagle's "Change package of <part>" (CHANGE PACKAGE
// clicked on a part with no variant given): the device's package variants
// (Device, Footprint, 3D Package) with the current one selected, the
// footprint's preview, OK and Cancel.
type chgPkgDialog struct {
	opened  bool
	tech    bool // "Change technology of <part>" (CHANGE TECHNOLOGY)
	part    string
	own     []editor.PackageChoice // the dialog's own rows
	all     []editor.PackageChoice // every variant with every technology
	showAll bool                   // "Show all device variations"
	choices []editor.PackageChoice // the rows shown
	sel     int
	view    preview
	// The part's variant and technology, selected when shown.
	curVariant, curTech string
}

// open fills the dialog for a part: its own rows and all the variations.
func (d *drawingTab) openChgPkg(part string, tech bool, own []editor.PackageChoice) {
	if len(own) == 0 {
		return
	}
	all, v, t := d.ed.AllVariations(part)
	cd := &chgPkgDialog{part: part, tech: tech, own: own, all: all, choices: own, curVariant: v, curTech: t}
	cd.view.light = true
	cd.selectCurrent()
	d.chgPkg = cd
}

// selectCurrent selects the row of the part's variant and technology.
func (cd *chgPkgDialog) selectCurrent() {
	cd.sel = 0
	for i, c := range cd.choices {
		if c.Variant == cd.curVariant && c.Tech == cd.curTech {
			cd.sel = i
		}
	}
}

// ShowChangePackage opens the dialog (editor.PackageDialog).
func (d *drawingTab) ShowChangePackage(part string) {
	choices, _ := d.ed.PackageChoices(part)
	d.openChgPkg(part, false, choices)
}

// ShowChangeTechnology opens "Change technology of <part>", the same
// dialog over the device's technologies (editor.PackageDialog).
func (d *drawingTab) ShowChangeTechnology(part string) {
	choices, _ := d.ed.TechnologyChoices(part)
	d.openChgPkg(part, true, choices)
}

func (cd *chgPkgDialog) draw(d *drawingTab) {
	what := "package"
	if cd.tech {
		what = "technology"
	}
	title := "Change " + what + " of " + cd.part + "###chgpkg"
	if !cd.opened {
		imgui.OpenPopupStr(title)
		cd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(592, 807), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.chgPkg = nil
		return
	}
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	h := imgui.ContentRegionAvail().Y - foot
	lw := px(305)
	imgui.BeginGroup()
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY | imgui.TableFlagsScrollX | imgui.TableFlagsResizable
	if imgui.BeginTableV("##variants", 3, flags, imgui.Vec2{X: lw, Y: h - imgui.FrameHeightWithSpacing()}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("Device", imgui.TableColumnFlagsWidthFixed, px(145), 0)
		imgui.TableSetupColumnV("Footprint", imgui.TableColumnFlagsWidthFixed, px(155), 0)
		imgui.TableSetupColumnV("3D Package", imgui.TableColumnFlagsWidthFixed, px(100), 0)
		imgui.TableHeadersRow()
		for i, c := range cd.choices {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(c.Device+"##dv", cd.sel == i, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsNoAutoClosePopups|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
				cd.sel = i
				if imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft) {
					cd.apply(d)
				}
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(c.Package)
			imgui.TableNextColumn() // 3D Package: Beagle has no 3D packages
		}
		imgui.EndTable()
	}
	// Every package variant with every technology (Eagle: 15 rows for
	// one device set instead of its 3 variants or 5 technologies).
	if checkbox("Show all device variations", &cd.showAll) {
		cd.choices = cd.own
		if cd.showAll {
			cd.choices = cd.all
		}
		cd.selectCurrent()
	}
	imgui.EndGroup()
	imgui.SameLine()
	imgui.BeginGroup()
	c := cd.choices[cd.sel]
	var build func() *scene.Scene
	if c.Pkg != nil {
		build = func() *scene.Scene { return scene.Package(c.Pkg, nil) }
	}
	cd.view.draw("chgpkg", c.Package, build, true, imgui.Vec2{X: 0, Y: h * 0.5})
	// The footprint's description (Eagle's: "Dual In Line Package").
	imgui.BeginChildStrV("##chgpkgdesc", imgui.Vec2{X: 0, Y: h*0.5 - imgui.CurrentStyle().ItemSpacing().Y}, imgui.ChildFlagsBorders, 0)
	if c.Pkg != nil {
		imgui.TextWrapped(strings.ReplaceAll(firstLine(c.Pkg.Description), "%", "%%"))
	}
	imgui.EndChild()
	imgui.EndGroup()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || enterPressed() {
		cd.apply(d)
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		close = true
	}
	if close || d.chgPkg == nil {
		imgui.CloseCurrentPopup()
		d.chgPkg = nil
	}
	imgui.EndPopup()
}

// apply gives the part the selected row's variant and technology.
func (cd *chgPkgDialog) apply(d *drawingTab) {
	part, c := cd.part, cd.choices[cd.sel]
	d.input(func() error {
		if err := d.ed.ChangePackage(part, c.Variant); err != nil {
			return err
		}
		return d.ed.ChangeTechnology(part, c.Tech)
	})
	d.chgPkg = nil
}
