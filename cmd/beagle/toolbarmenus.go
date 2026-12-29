package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// Eagle's toolbar buttons with a list: a small arrow at the bottom right;
// a click there opens the list under the button, a click elsewhere does
// what the button does. Open lists the drawings opened lately, Execute
// script and Run ULP the files run lately (full paths, with forward
// slashes); Zoom select, Layer Settings and Grid their command's aliases
// (the layer presets) of this kind of editor, then Last and New..., which
// names the current setting.

// toolbarMenuButton draws such a button: run is its click, list draws its
// list's items.
func toolbarMenuButton(icon, tip string, enabled bool, run, list func()) {
	clicked := toolbarButton(icon, tip, enabled)
	min, max := imgui.ItemRectMin(), imgui.ItemRectMax()
	// Eagle's arrow: 6 wide and 4 high, 27 in and 26 down.
	a := imgui.Vec2{X: min.X + px(27), Y: min.Y + px(26)}
	imgui.WindowDrawList().AddTriangleFilled(a, imgui.Vec2{X: a.X + px(6), Y: a.Y},
		imgui.Vec2{X: a.X + px(3), Y: a.Y + px(4)}, col(rgb(96, 96, 96)))
	corner := imgui.Vec2{X: min.X + px(22), Y: min.Y + px(20)}
	noteButton("tblist:"+icon, corner, max)
	id := "tblist" + icon
	if clicked {
		if m := imgui.MousePos(); m.X >= corner.X && m.Y >= corner.Y {
			imgui.OpenPopupStr(id)
		} else {
			run()
		}
	}
	imgui.SetNextWindowPos(imgui.Vec2{X: min.X, Y: max.Y})
	// The rows 20 apart, as Eagle's.
	imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: px(6), Y: px(4)})
	if beginPopup(id) {
		list()
		imgui.EndPopup()
	}
	imgui.PopStyleVar()
}

// recentList is a list of files run or opened lately.
func recentList(paths []string, pick func(string)) {
	for i, p := range paths {
		if menuItem(filepath.ToSlash(p) + "##r" + string(rune('0'+i))) {
			pick(p)
		}
	}
}

// editorKind is Eagle's name of an editor's kind in its settings
// ("Brd.CommandPopup.Display.1"): Brd, Sch or Lbr.
func editorKind(e *editor.Editor) string {
	switch e.Kind {
	case editor.Board:
		return "Brd"
	case editor.Schematic:
		return "Sch"
	}
	return "Lbr"
}

// aliasList is the list of Zoom select (WINDOW), Layer Settings (DISPLAY)
// or Grid (GRID): the aliases of this kind of editor by name, Last, and
// New... with its dialog.
func (d *drawingTab) aliasList(cmd string) {
	s := editor.SharedSettings
	kind := editorKind(d.ed)
	var names []string
	for n := range s.Aliases[cmd] {
		if k := s.AliasKind(cmd, n); k == "" || k == kind {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		if menuItem(n + "##alias") {
			d.execFresh(cmd + " " + n + ";")
			if d.aliasLast == nil {
				d.aliasLast = map[string]bool{}
			}
			d.aliasLast[cmd] = true
		}
	}
	if menuItemV("Last##alias", "", false, d.aliasLast[cmd]) {
		d.execFresh(cmd + " LAST;")
	}
	imgui.Separator()
	if menuItem("New...##alias") {
		title, label := "New alias", "Alias for current window selection:"
		switch cmd {
		case "DISPLAY":
			title, label = "New Layer Preset", "Name for current layer selection:"
		case "GRID":
			title, label = "New alias", "Alias for current grid settings:"
		}
		d.Prompt(title, label, "", func(name string) error {
			name = strings.TrimSpace(name)
			if name == "" {
				return nil
			}
			d.exec(cmd + " = " + name + " @;")
			s.SetAliasKind(cmd, name, kind)
			return nil
		})
	}
}

// noteAliasStates turns on the Last of Layer Settings' and Grid's lists
// once the visible layers or the grid change in the editor (Eagle's: a
// DISPLAY or GRID typed; WINDOW's Last only after one of its aliases).
func (d *drawingTab) noteAliasStates() {
	dr := d.ed.File.Drawing
	keys := map[string]string{}
	if g := dr.Grid; g != nil {
		keys["GRID"] = fmt.Sprintf("%+v", *g)
	}
	if l := dr.Layers; l != nil {
		var b strings.Builder
		for _, x := range l.Layers {
			if x.Visible {
				fmt.Fprintf(&b, "%d ", x.Number)
			}
		}
		keys["DISPLAY"] = b.String()
	}
	if d.aliasSeen == nil {
		d.aliasSeen = keys
		return
	}
	for k, v := range keys {
		if was, ok := d.aliasSeen[k]; ok && was != v {
			if d.aliasLast == nil {
				d.aliasLast = map[string]bool{}
			}
			d.aliasLast[k] = true
		}
		d.aliasSeen[k] = v
	}
}
