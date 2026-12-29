package main

import (
	"fmt"
	"strconv"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// invokeDialog is INVOKE's popup, as Eagle's:
// "Invoke: U7  (N)" lists every gate of the part with its symbol, add and
// swap levels and the sheet it is on (0: not placed). OK places the gate
// chosen (it hangs at the mouse); for a placed gate OK reads Show and
// shows it.
type invokeDialog struct {
	opened bool
	part   string
	device string
	gates  []editor.GateInfo
	sel    int
}

// ChooseGate opens the dialog (editor.GateChooser).
func (d *drawingTab) ChooseGate(e *editor.Editor, part string, gates []editor.GateInfo) {
	dlg := &invokeDialog{part: part, device: e.PartDevice(part), gates: gates}
	for i, g := range gates {
		if g.Sheet == 0 {
			dlg.sel = i
			break
		}
	}
	d.invokeDlg = dlg
}

func (dlg *invokeDialog) draw(d *drawingTab) {
	title := fmt.Sprintf("Invoke: %s  (%s)###invoke", dlg.part, dlg.device)
	if !dlg.opened {
		imgui.OpenPopupStr(title)
		dlg.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(294, 297), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.invokeDlg = nil
		return
	}
	ok := false
	foot := imgui.FrameHeightWithSpacing() + imgui.CurrentStyle().ItemSpacing().Y
	flags := imgui.TableFlagsBorders | imgui.TableFlagsRowBg | imgui.TableFlagsScrollY
	if imgui.BeginTableV("gates", 5, flags, imgui.Vec2{X: 0, Y: -foot}, 0) {
		for _, h := range []string{"Gate", "Symbol", "Add", "Swap", "Sheet"} {
			imgui.TableSetupColumn(h)
		}
		imgui.TableHeadersRow()
		right := func(n int) {
			s := strconv.Itoa(n)
			imgui.SetCursorPosX(imgui.CursorPosX() + imgui.ContentRegionAvail().X - imgui.CalcTextSize(s).X)
			imgui.TextUnformatted(s)
		}
		for i, g := range dlg.gates {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			if selectableV(fmt.Sprintf("%s##g%d", g.Name, i), dlg.sel == i,
				imgui.SelectableFlagsSpanAllColumns|imgui.SelectableFlagsAllowDoubleClick|imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				dlg.sel = i
				ok = imgui.IsMouseDoubleClicked(imgui.MouseButtonLeft)
			}
			imgui.TableNextColumn()
			imgui.TextUnformatted(g.Symbol)
			imgui.TableNextColumn()
			imgui.TextUnformatted(g.Addlevel)
			imgui.TableNextColumn()
			right(g.Swaplevel)
			imgui.TableNextColumn()
			right(g.Sheet)
		}
		imgui.EndTable()
	}
	placed := dlg.sel >= 0 && dlg.sel < len(dlg.gates) && dlg.gates[dlg.sel].Sheet != 0
	label := "OK"
	if placed {
		label = "Show"
	}
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	if dialogButton(label+"###ok", imgui.Vec2{X: bw, Y: 0}) || enterPressed() {
		ok = true
	}
	close := false
	if ok && dlg.sel >= 0 && dlg.sel < len(dlg.gates) {
		g := dlg.gates[dlg.sel]
		if placed {
			// Show: the placed gate, in the middle of the window.
			if g.Sheet-1 != d.ed.Sheet {
				d.exec(fmt.Sprintf("EDIT .s%d;", g.Sheet))
			}
			d.Window("", []float64{g.At.X, g.At.Y})
			d.ed.Cancel()
		} else {
			d.ed.InvokeGate(g.Name)
		}
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: 0}) || escPressed() {
		// INVOKE goes on: click a gate again.
		d.ed.Cancel()
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.invokeDlg = nil
	}
	imgui.EndPopup()
}
