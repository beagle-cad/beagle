package main

import (
	"slices"
	"strconv"

	"github.com/AllenDang/cimgui-go/imgui"
)

// layerPick is the center button's Layer dialog, laid out like Eagle
// 9.6.1's: a list of #, color and Name with the current layer chosen, OK
// and Cancel. While a route is begun it lists the copper layers of the
// layer setup and picks the next one (the next click places a via);
// otherwise it sets the layer the command draws on.
type layerPick struct {
	layers []int
	sel    int
	route  bool
	opened bool
}

func (d *drawingTab) openLayerPick() {
	lp := &layerPick{sel: d.ed.Layer}
	if d.ed.RouteBegun() {
		lp.route, lp.layers, lp.sel = true, d.ed.RouteLayers(), d.ed.RouteLayer()
	} else {
		for _, n := range d.layerNumbers() {
			if l := d.canvas.Layers[n]; l.Active {
				lp.layers = append(lp.layers, n)
			}
		}
	}
	d.layerPick = lp
}

func (lp *layerPick) draw(d *drawingTab) {
	const title = "Layer###layerpick"
	if !lp.opened {
		imgui.OpenPopupStr(title)
		lp.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(560, 574), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.layerPick = nil
		return
	}
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	flags := imgui.TableFlagsBordersOuter | imgui.TableFlagsScrollY
	chosen := false
	if imgui.BeginTableV("##layerpicklist", 3, flags, imgui.Vec2{X: 0, Y: imgui.ContentRegionAvail().Y - foot}, 0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumnV("   #", imgui.TableColumnFlagsWidthFixed, px(37), 0)
		imgui.TableSetupColumnV("", imgui.TableColumnFlagsWidthFixed, px(37), 0)
		imgui.TableSetupColumnV("Name", imgui.TableColumnFlagsWidthStretch, 0, 0)
		imgui.TableHeadersRow()
		for _, n := range lp.layers {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(strconv.Itoa(n)+"##layerpick", n == lp.sel, imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsNoAutoClosePopups|imgui.SelectableFlagsAllowDoubleClick, imgui.Vec2{}) {
				lp.sel = n
				// A double click is OK.
				chosen = imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft)
			}
			imgui.TableNextColumn()
			p := imgui.CursorScreenPos()
			h := imgui.TextLineHeight()
			imgui.WindowDrawList().AddRectFilled(imgui.Vec2{X: p.X + 2, Y: p.Y + 2}, imgui.Vec2{X: p.X + h - 2, Y: p.Y + h - 2}, d.layerColor(n))
			imgui.TableNextColumn()
			imgui.TextUnformatted(d.canvas.Layers[n].Name)
		}
		imgui.EndTable()
	}
	// The arrow keys move the choice, as in Eagle's list.
	if i := slices.Index(lp.layers, lp.sel); i >= 0 {
		if imgui.IsKeyPressedBool(imgui.KeyDownArrow) && i+1 < len(lp.layers) {
			lp.sel = lp.layers[i+1]
		}
		if imgui.IsKeyPressedBool(imgui.KeyUpArrow) && i > 0 {
			lp.sel = lp.layers[i-1]
		}
	}
	bw := px(80)
	sp := imgui.CurrentStyle().ItemSpacing().X
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - sp - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || enterPressed() || chosen {
		if lp.route {
			d.ed.SetRouteNextLayer(lp.sel)
		} else {
			d.ed.Layer = lp.sel
		}
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.layerPick = nil
	}
	imgui.EndPopup()
}
