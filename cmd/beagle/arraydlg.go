package main

import (
	"fmt"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// arrayDialog is the dialog of PADARRAY, SMDARRAY and PINARRAY given
// without parameters, laid out as Eagle 9.6.1's "Place Pads", "Place
// Smds" and "Place Pins": Base Name, Sides (a list for pads and smds,
// check boxes for pins), the count, Start Index, the spacing dX, dY with
// its unit (pads and smds), Delete existing, Generate rectangle, Include
// >NAME, Include >VALUE; a picture explaining them (Beagle's own drawing)
// at the right; Apply, and Cancel and Ok at the bottom right. Apply and Ok
// run the command with the parameters (Ok closes the dialog).
type arrayDialog struct {
	opened                     bool
	kind                       string // PADARRAY, SMDARRAY, PINARRAY
	base, count, start, dx, dy string
	side                       int     // pads and smds: the Sides entry
	pinSides                   [4]bool // pins: Left, Right, Top, Bottom
	unit                       int32
	deleteFirst, rect          bool
	name, value                bool
	focus                      bool
}

var (
	arraySides      = []string{"Left", "Right", "Left and Right", "Top", "Bottom", "Top and Bottom"}
	arraySideLetter = []string{"L", "R", "LR", "T", "B", "TB"}
	arrayUnits      = []string{"mic", "mm", "mil", "inch"}
)

// ArrayDialog opens the dialog (editor.ArrayUI).
func (d *drawingTab) ArrayDialog(e *editor.Editor, kind string) {
	d.arrayDlg = &arrayDialog{kind: kind, count: "1", start: "0", dx: "0", dy: "0", unit: 2, focus: true}
}

func (ad *arrayDialog) title() string {
	return map[string]string{"PADARRAY": "Place Pads", "SMDARRAY": "Place Smds", "PINARRAY": "Place Pins"}[ad.kind]
}

func (ad *arrayDialog) draw(d *drawingTab) {
	title := ad.title()
	if !ad.opened {
		imgui.OpenPopupStr(title)
		ad.opened = true
	}
	pins := ad.kind == "PINARRAY"
	size := dialogSize(687, 434)
	if pins {
		size = dialogSize(675, 399)
	}
	imgui.SetNextWindowSizeV(size, imgui.CondAppearing)
	if !beginModal(title, nil, 0) {
		d.arrayDlg = nil
		return
	}
	// Eagle's layout, from the inside's top left: labels at 10, fields at
	// 78, rows 30 apart, check boxes 20; the picture at the right; Apply at
	// the bottom left, Cancel and Ok at the bottom right.
	org := imgui.CursorScreenPos().Sub(imgui.CurrentStyle().WindowPadding())
	at := func(x, y float32) { imgui.SetCursorScreenPos(org.Add(imgui.Vec2{X: px(x), Y: px(y)})) }
	fw := px(252)
	top := float32(11) // the Base Name row
	if pins {
		fw, top = px(239), 35
	}
	field := func(label string, v *string, y float32) {
		at(10, y+4)
		imgui.TextUnformatted(label)
		at(78, y)
		imgui.SetNextItemWidth(fw)
		if ad.focus {
			imgui.SetKeyboardFocusHere()
			ad.focus = false
		}
		imgui.InputTextWithHint("##"+label, "", v, 0, nil)
		noteField("field:"+label, *v)
	}
	what := map[string]string{"PADARRAY": "Pad", "SMDARRAY": "Smd", "PINARRAY": "Pin"}[ad.kind]
	field("Base Name", &ad.base, top)
	at(10, top+30)
	imgui.TextUnformatted("Sides")
	var y float32
	if pins {
		for i, s := range []string{"Left", "Right", "Top", "Bottom"} {
			at(78, top+30+float32(i)*20)
			checkbox(s, &ad.pinSides[i])
		}
		y = top + 110
		field("Pin count", &ad.count, y)
	} else {
		// Eagle's list: white, 16 pixel rows inset 2.
		at(78, top+30)
		beginQtListBox("##sides", imgui.Vec2{X: fw, Y: px(138)})
		for i, s := range arraySides {
			qtListRowText(ad.side == i)
			if selectableV(s, ad.side == i, imgui.SelectableFlagsNoAutoClosePopups, imgui.Vec2{}) {
				ad.side = i
			}
			qtListRowTextEnd(ad.side == i)
		}
		endQtListBox()
		y = top + 174
		field(what+" Count", &ad.count, y)
	}
	field("Start Index", &ad.start, y+30)
	y += 60
	if !pins {
		at(10, y+5)
		imgui.TextUnformatted(what + " Spacing")
		for i, f := range []struct {
			label string
			v     *string
		}{{"dX", &ad.dx}, {"dY", &ad.dy}} {
			at(91+float32(i)*82, y+5)
			imgui.TextUnformatted(f.label)
			at(127+float32(i)*82, y)
			imgui.SetNextItemWidth(px(40))
			imgui.InputTextWithHint("##"+f.label, "", f.v, 0, nil)
			noteField("field:"+f.label, *f.v)
		}
		at(255, y-1)
		imgui.SetNextItemWidth(px(75))
		comboStrarr("##unit", &ad.unit, arrayUnits, int32(len(arrayUnits)))
		y += 31
	}
	for i, c := range []struct {
		label string
		v     *bool
	}{{"Delete existing", &ad.deleteFirst}, {"Generate rectangle", &ad.rect},
		{"Include >NAME", &ad.name}, {"Include >VALUE", &ad.value}} {
		at(10, y+float32(i)*20)
		checkbox(c.label, c.v)
	}
	if pins {
		at(323, 35)
	} else {
		at(336, 56)
	}
	ad.picture(pins)
	by := float32(357)
	if pins {
		by = 315
	}
	at(10, by+1)
	if dialogButton("Apply", imgui.Vec2{X: px(48), Y: 0}) {
		d.exec(ad.command())
	}
	right := imgui.WindowWidth()/px(1) - 10
	close := false
	at(right-51-6-53, by)
	if dialogButton("Cancel", imgui.Vec2{X: px(53), Y: 0}) || escPressed() {
		close = true
	}
	at(right-51, by)
	if dialogButton("Ok", imgui.Vec2{X: px(51), Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive()) {
		d.exec(ad.command())
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		d.arrayDlg = nil
	}
	imgui.EndPopup()
}

// command is the array command for the dialog's values.
func (ad *arrayDialog) command() string {
	onOff := func(b bool) string {
		if b {
			return "ON"
		}
		return "OFF"
	}
	sides := ""
	if ad.kind == "PINARRAY" {
		for i, l := range []string{"L", "R", "T", "B"} {
			if ad.pinSides[i] {
				sides += l
			}
		}
		if sides == "" {
			sides = "L"
		}
	} else {
		sides = arraySideLetter[ad.side]
	}
	base := "'" + strings.ReplaceAll(strings.TrimSpace(ad.base), "'", "''") + "'"
	num := func(s, def string) string {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
		return def
	}
	args := []string{ad.kind, sides, base, num(ad.start, "0"), num(ad.count, "0")}
	if ad.kind != "PINARRAY" {
		args = append(args, num(ad.dx, "0"), num(ad.dy, "0"), strings.ToUpper(arrayUnits[ad.unit]))
	}
	args = append(args, onOff(ad.rect), onOff(ad.name), onOff(ad.value), onOff(ad.deleteFirst))
	return strings.Join(args, " ") + ";"
}

// picture explains the fields: a part outline with a row of contacts on
// each side, the first named after Base Name and Start Index, the count
// and spacing marked (Beagle's own drawing).
func (ad *arrayDialog) picture(pins bool) {
	p := imgui.CursorScreenPos()
	w, h := px(325), px(250)
	imgui.Dummy(imgui.Vec2{X: w, Y: h})
	dl := imgui.WindowDrawList()
	ink := imgui.ColorU32Vec4(imgui.Vec4{X: 0.2, Y: 0.2, Z: 0.2, W: 1})
	body := imgui.ColorU32Vec4(imgui.Vec4{X: 0.55, Y: 0.55, Z: 0.55, W: 1})
	pad := imgui.ColorU32Vec4(imgui.Vec4{X: 0.8, Y: 0.25, Z: 0.2, W: 1})
	if pins {
		pad = imgui.ColorU32Vec4(imgui.Vec4{X: 0.2, Y: 0.6, Z: 0.45, W: 1})
	}
	at := func(x, y float32) imgui.Vec2 { return imgui.Vec2{X: p.X + px(x), Y: p.Y + px(y)} }
	dl.AddRectV(at(110, 50), at(215, 220), body, 0, 2, 0)
	for i := 0; i < 4; i++ {
		y := float32(65 + 40*i)
		for _, x := range []float32{75, 225} {
			if pins {
				dl.AddLineArgs(at(x, y+8), at(x+25, y+8), pad, 1.5)
				dl.AddCircle(at(x, y+8), 4, pad)
			} else {
				dl.AddRectFilled(at(x, y), at(x+25, y+16), pad)
			}
			dl.AddTextVec2(at(x+5, y+1), ink, fmt.Sprint(map[bool]int{true: i + 1, false: 8 - i}[x < 100]))
		}
	}
	dl.AddTextVec2(at(40, 20), ink, "Base Name")
	dl.AddTextVec2(at(200, 20), ink, "Start Index")
	dl.AddTextVec2(at(255, 120), ink, "Count")
	dl.AddLineArgs(at(265, 65), at(265, 220), ink, 1)
	if !pins {
		dl.AddLineArgs(at(60, 73), at(60, 113), ink, 1)
		dl.AddTextVec2(at(40, 86), ink, "dY")
		dl.AddLineArgs(at(87, 235), at(237, 235), ink, 1)
		dl.AddTextVec2(at(155, 238), ink, "dX")
	}
}
