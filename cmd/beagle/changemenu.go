package main

import (
	"fmt"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// The CHANGE menu: as in Eagle, starting CHANGE without parameters pops
// up the properties with their usual values; the chosen one is applied to
// the objects clicked next.

type changeProp struct {
	name   string   // CHANGE parameter
	values []string // offered values ("" entries are separators)
	length bool     // values are lengths in the grid unit
	// lengths: a fixed list of lengths (mm) offered in the grid's unit, as
	// Eagle's CHANGE menu offers sizes and widths (2.54 in an mm grid, 0.1
	// in an inch grid; a pick is read in the grid's unit).
	lengths []float64
}

// lengthValues are offered for widths, sizes and diameters, by unit.
var lengthValues = map[string][]string{
	"in":  {"0.004", "0.006", "0.008", "0.01", "0.012", "0.016", "0.024", "0.032", "0.04", "0.05", "0.064", "0.07", "0.1"},
	"mil": {"4", "6", "8", "10", "12", "16", "24", "32", "40", "50", "64", "70", "100"},
	"mm":  {"0.1", "0.15", "0.2", "0.25", "0.3", "0.4", "0.5", "0.6", "0.8", "1", "1.27", "1.778", "2.54"},
	"mic": {"100", "150", "200", "250", "300", "400", "500", "600", "800", "1000", "1270", "1778", "2540"},
}

func changeProps(k editor.DrawingKind) []changeProp {
	common := []changeProp{
		{name: "LAYER"},
		{name: "WIDTH", lengths: editor.WidthsMM},
		{name: "STYLE", values: []string{"continuous", "longdash", "shortdash", "dashdot"}},
		{name: "CAP", values: []string{"round", "flat"}},
		{name: "SIZE", lengths: editor.TextSizesMM},
		{name: "RATIO", values: []string{"8", "10", "12", "16", "20"}},
		{name: "FONT", values: []string{"vector", "proportional", "fixed"}},
		{name: "ALIGN", values: []string{"bottom-left", "bottom-center", "bottom-right", "center-left", "center", "center-right", "top-left", "top-center", "top-right"}},
		{name: "TEXT"},
	}
	switch k {
	case editor.Schematic:
		return append(common,
			changeProp{name: "CLASS"},
			changeProp{name: "DISPLAY", values: []string{"off", "value", "name", "both"}},
			changeProp{name: "XREF", values: []string{"on", "off"}})
	case editor.Board:
		return append(common,
			changeProp{name: "SHAPE", values: []string{"square", "round", "octagon", "long", "offset"}},
			changeProp{name: "DIAMETER", length: true},
			changeProp{name: "DRILL", length: true},
			changeProp{name: "SMD"},
			changeProp{name: "ROUNDNESS", values: []string{"0", "25", "50", "75", "100"}},
			changeProp{name: "POUR", values: []string{"solid", "hatch", "cutout"}},
			changeProp{name: "ISOLATE", length: true},
			changeProp{name: "SPACING", length: true},
			changeProp{name: "RANK", values: []string{"1", "2", "3", "4", "5", "6"}},
			changeProp{name: "THERMALS", values: []string{"on", "off"}},
			changeProp{name: "ORPHANS", values: []string{"on", "off"}},
			changeProp{name: "STOP", values: []string{"on", "off"}},
			changeProp{name: "CREAM", values: []string{"on", "off"}},
			changeProp{name: "FIRST", values: []string{"on", "off"}},
			changeProp{name: "CLASS"})
	}
	return append(common,
		changeProp{name: "DIRECTION", values: []string{"nc", "in", "out", "io", "oc", "pwr", "pas", "hiz", "sup"}},
		changeProp{name: "FUNCTION", values: []string{"none", "dot", "clk", "dotclk"}},
		changeProp{name: "LENGTH", values: []string{"point", "short", "middle", "long"}},
		changeProp{name: "VISIBLE", values: []string{"off", "pad", "pin", "both"}},
		changeProp{name: "SWAPLEVEL", values: []string{"0", "1", "2", "3"}},
		changeProp{name: "SHAPE", values: []string{"square", "round", "octagon", "long", "offset"}},
		changeProp{name: "DIAMETER", length: true},
		changeProp{name: "DRILL", length: true})
}

// openChangeMenu pops up the menu when CHANGE starts without parameters.
func (d *drawingTab) openChangeMenu(text string) {
	t := lastStatement(text)
	if (t == "CHANGE" || t == "CHA") && d.ed.Active() == "CHANGE" {
		d.changeMenu = true
	}
}

// changeMenuPopup draws the CHANGE menu.
func (d *drawingTab) changeMenuPopup() {
	if d.changeMenu {
		imgui.OpenPopupStr("changemenu")
		d.changeMenu = false
		// At the mouse when it is over the drawing's window, else at the
		// CHANGE button of the palette (CHANGE typed while the mouse is
		// elsewhere).
		if vp := d.a.viewports[tab(d)]; vp != nil {
			m := imgui.MousePos()
			min, max := vp.Pos(), vp.Pos().Add(vp.Size())
			if !(m.X >= min.X && m.Y >= min.Y && m.X < max.X && m.Y < max.Y) {
				p := vp.Center()
				if c, ok := buttonCenter("CHANGE@" + d.a.windowTitle(d)); ok {
					p = c
				}
				imgui.SetNextWindowPos(p)
			}
		}
	}
	if !beginPopup("changemenu") {
		return
	}
	// Inside the drawing's window, moved up when it would run off its
	// bottom (its items are as far apart as Eagle's menus').
	if vp := d.a.viewports[tab(d)]; vp != nil {
		pos, size := imgui.WindowPos(), imgui.WindowSize()
		if bottom := vp.Pos().Y + vp.Size().Y; pos.Y+size.Y > bottom {
			imgui.SetWindowPosVec2(imgui.Vec2{X: pos.X, Y: max(vp.Pos().Y, bottom-size.Y)})
		}
	}
	choose := func(prop, value string) {
		d.startCommand(fmt.Sprintf("CHANGE %s %s", prop, value))
	}
	ask := func(prop string) {
		d.Prompt("Change "+strings.ToLower(prop), "New value:", "", func(v string) error {
			if v != "" {
				q := v
				if strings.ContainsAny(v, " ;'") {
					q = "'" + strings.ReplaceAll(v, "'", "''") + "'"
				}
				choose(prop, q)
			}
			return nil
		})
	}
	unit := d.ed.Unit()
	for _, p := range changeProps(d.ed.Kind) {
		label := strings.ToUpper(p.name[:1]) + strings.ToLower(p.name[1:])
		values := p.values
		if p.length {
			values = lengthValues[unit]
		}
		if p.lengths != nil {
			values = d.ed.UnitLengths(p.lengths)
		}
		switch {
		case p.name == "LAYER":
			if beginMenu(label) {
				for _, n := range d.layerNumbers() {
					l := d.canvas.Layers[n]
					if l.Active && menuItem(fmt.Sprintf("%d %s", n, l.Name)) {
						choose("LAYER", fmt.Sprint(n))
					}
				}
				imgui.EndMenu()
			}
		case values == nil:
			if menuItem(label + "...") {
				ask(p.name)
			}
		default:
			if beginMenu(label) {
				for _, v := range values {
					if menuItem(v) {
						choose(p.name, v)
					}
				}
				imgui.Separator()
				if menuItem("...") {
					ask(p.name)
				}
				imgui.EndMenu()
			}
		}
	}
	imgui.EndPopup()
}
