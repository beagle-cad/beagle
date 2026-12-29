package main

import (
	"fmt"
	"math"

	"beagle/internal/eagle"
	"beagle/internal/editor"

	"github.com/AllenDang/cimgui-go/imgui"
)

// padMapDialog is Eagle's Map Pads of Footprint dialog, shown when a
// copied footprint differs from the library's of the same name: "Auto
// connect pad by:" Name and Coordinates, a Current / New table (each
// current pad's new pad, NC for none), both footprints drawn, the warning
// "There are pads of the new Footprint not mapped on the current device",
// OK and Cancel.
type padMapDialog struct {
	opened        bool
	name          string
	current, next *eagle.Package
	cur, nxt      []string
	pick          []int32 // per current pad: index into choices (0: NC)
	choices       []string
	done          func(map[string]string) error
}

// MapPads opens the dialog (editor.PadMapper), mapped by name at first.
func (d *drawingTab) MapPads(name string, current, next *eagle.Package, done func(map[string]string) error) {
	pd := &padMapDialog{name: name, current: current, next: next, done: done,
		cur: editor.PadNames(current), nxt: editor.PadNames(next)}
	pd.choices = append([]string{"NC"}, pd.nxt...)
	pd.byName()
	d.padMapDlg = pd
}

func (pd *padMapDialog) set(m map[string]string) {
	pd.pick = make([]int32, len(pd.cur))
	for i, c := range pd.cur {
		for j, n := range pd.nxt {
			if m[c] == n {
				pd.pick[i] = int32(j + 1)
			}
		}
	}
}

func (pd *padMapDialog) byName() { pd.set(editor.PadsByName(pd.current, pd.next)) }

// byCoordinates maps each current pad to the new pad at its place.
func (pd *padMapDialog) byCoordinates() {
	at := func(p *eagle.Package) map[string][2]float64 {
		m := map[string][2]float64{}
		for _, it := range p.Items {
			switch o := it.(type) {
			case *eagle.Pad:
				m[o.Name] = [2]float64{o.X.MM(), o.Y.MM()}
			case *eagle.Smd:
				m[o.Name] = [2]float64{o.X.MM(), o.Y.MM()}
			}
		}
		return m
	}
	a, b := at(pd.current), at(pd.next)
	m := map[string]string{}
	for _, c := range pd.cur {
		for _, n := range pd.nxt {
			if math.Abs(a[c][0]-b[n][0]) < 1e-6 && math.Abs(a[c][1]-b[n][1]) < 1e-6 {
				m[c] = n
			}
		}
	}
	pd.set(m)
}

// drawPackage draws a footprint's pads, smds and silkscreen into the box.
func drawPackage(p *eagle.Package, min, max imgui.Vec2) {
	dl := imgui.WindowDrawList()
	dl.AddRectFilled(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}))
	dl.AddRect(min, max, imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}))
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	grow := func(x, y float64) {
		lo[0], lo[1] = math.Min(lo[0], x), math.Min(lo[1], y)
		hi[0], hi[1] = math.Max(hi[0], x), math.Max(hi[1], y)
	}
	for _, it := range p.Items {
		switch o := it.(type) {
		case *eagle.Pad:
			r := math.Max(o.Diameter.MM(), o.Drill.MM()*1.6) / 2
			grow(o.X.MM()-r, o.Y.MM()-r)
			grow(o.X.MM()+r, o.Y.MM()+r)
		case *eagle.Smd:
			grow(o.X.MM()-o.Dx.MM()/2, o.Y.MM()-o.Dy.MM()/2)
			grow(o.X.MM()+o.Dx.MM()/2, o.Y.MM()+o.Dy.MM()/2)
		case *eagle.Wire:
			grow(o.X1.MM(), o.Y1.MM())
			grow(o.X2.MM(), o.Y2.MM())
		}
	}
	if lo[0] > hi[0] {
		return
	}
	pad := float32(px(10))
	w, h := max.X-min.X-2*pad, max.Y-min.Y-2*pad
	sc := float32(math.Min(float64(w)/math.Max(hi[0]-lo[0], 1e-3), float64(h)/math.Max(hi[1]-lo[1], 1e-3)))
	cx, cy := (lo[0]+hi[0])/2, (lo[1]+hi[1])/2
	to := func(x, y float64) imgui.Vec2 {
		return imgui.Vec2{X: (min.X+max.X)/2 + float32(x-cx)*sc, Y: (min.Y+max.Y)/2 - float32(y-cy)*sc}
	}
	green := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.24, Y: 0.73, Z: 0.55, W: 1})
	grey := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.62, Y: 0.62, Z: 0.62, W: 1})
	red := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.8, Y: 0.15, Z: 0.15, W: 1})
	for _, it := range p.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			if o.Layer == 21 || o.Layer == 51 {
				dl.AddLineArgs(to(o.X1.MM(), o.Y1.MM()), to(o.X2.MM(), o.Y2.MM()), grey, float32(math.Max(o.Width.MM()*float64(sc), 1)))
			}
		case *eagle.Pad:
			r := float32(math.Max(o.Diameter.MM(), o.Drill.MM()*1.6)/2) * sc
			dl.AddCircleFilled(to(o.X.MM(), o.Y.MM()), r, green)
		case *eagle.Smd:
			a := to(o.X.MM()-o.Dx.MM()/2, o.Y.MM()+o.Dy.MM()/2)
			b := to(o.X.MM()+o.Dx.MM()/2, o.Y.MM()-o.Dy.MM()/2)
			if o.Rot.Angle == 90 || o.Rot.Angle == 270 {
				a = to(o.X.MM()-o.Dy.MM()/2, o.Y.MM()+o.Dx.MM()/2)
				b = to(o.X.MM()+o.Dy.MM()/2, o.Y.MM()-o.Dx.MM()/2)
			}
			c := green
			if o.Layer == 16 {
				c = red
			}
			dl.AddRectFilled(a, b, c)
		}
	}
}

func (pd *padMapDialog) draw(d *drawingTab) {
	const title = "Map Pads of Footprint"
	if !pd.opened {
		imgui.OpenPopupStr(title)
		pd.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(1006, 421), imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.padMapDlg = nil
		return
	}
	imgui.TextUnformatted(fmt.Sprintf("A different version of footprint %s is already present in this file. "+
		"Please select the pad mapping in order to update current footprint or cancel to rollback.", pd.name))
	imgui.AlignTextToFramePadding()
	imgui.TextUnformatted("Auto connect pad by:")
	imgui.SameLine()
	if dialogButton0("Name") {
		pd.byName()
	}
	imgui.SameLine()
	if dialogButton0("Coordinates") {
		pd.byCoordinates()
	}
	bodyH := imgui.ContentRegionAvail().Y - imgui.FrameHeightWithSpacing() - imgui.CurrentStyle().ItemSpacing().Y
	tableW := px(183)
	imgui.BeginChildStrV("##padmap", imgui.Vec2{X: tableW, Y: bodyH}, imgui.ChildFlagsBorders, 0)
	if imgui.BeginTableV("##padtable", 2, imgui.TableFlagsBorders|imgui.TableFlagsRowBg, imgui.Vec2{}, 0) {
		imgui.TableSetupColumn("Current")
		imgui.TableSetupColumn("New")
		imgui.TableHeadersRow()
		for i, c := range pd.cur {
			imgui.TableNextRow()
			imgui.TableNextColumn()
			imgui.AlignTextToFramePadding()
			imgui.TextUnformatted(c)
			imgui.TableNextColumn()
			imgui.SetNextItemWidth(-1)
			comboStrarr(fmt.Sprintf("##pm%d", i), &pd.pick[i], pd.choices, int32(len(pd.choices)))
		}
		imgui.EndTable()
	}
	imgui.EndChild()
	imgui.SameLine()
	imgui.BeginGroup()
	avail := imgui.ContentRegionAvail()
	boxW := (avail.X - imgui.CurrentStyle().ItemSpacing().X) / 2
	boxH := bodyH - imgui.TextLineHeightWithSpacing() - imgui.FrameHeightWithSpacing() - imgui.CurrentStyle().ItemSpacing().Y
	for k, p := range []*eagle.Package{pd.current, pd.next} {
		if k > 0 {
			imgui.SameLine()
		}
		imgui.BeginGroup()
		label := []string{"Current - ", "New - "}[k] + p.Name
		x := imgui.CursorPosX()
		imgui.SetCursorPosX(x + (boxW-imgui.CalcTextSize(label).X)/2)
		imgui.TextUnformatted(label)
		min := imgui.CursorScreenPos()
		imgui.Dummy(imgui.Vec2{X: boxW, Y: boxH})
		drawPackage(p, min, min.Add(imgui.Vec2{X: boxW, Y: boxH}))
		imgui.EndGroup()
	}
	// New pads no current pad maps to.
	used := map[int32]bool{}
	for _, v := range pd.pick {
		used[v] = true
	}
	unmapped := false
	for j := range pd.nxt {
		unmapped = unmapped || !used[int32(j+1)]
	}
	if unmapped {
		imgui.TextUnformatted("⚠ There are pads of the new Footprint not mapped on the current device")
	}
	imgui.EndGroup()
	bw := px(80)
	imgui.SetCursorPosX(imgui.WindowWidth() - 2*bw - imgui.CurrentStyle().ItemSpacing().X - imgui.CurrentStyle().WindowPadding().X)
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw}) || dialogKey(imgui.KeyEnter) {
		m := map[string]string{}
		for i, c := range pd.cur {
			if pd.pick[i] > 0 {
				m[c] = pd.nxt[pd.pick[i]-1]
			}
		}
		done := pd.done
		d.input(func() error { return done(m) })
		close = true
	}
	imgui.SameLine()
	if dialogButton("Cancel", imgui.Vec2{X: bw}) || escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.padMapDlg = nil
	}
	imgui.EndPopup()
}
