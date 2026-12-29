package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
	"beagle/internal/layers"
	"beagle/internal/printing"
	"beagle/internal/sysprint"
)

// printDialog is PRINT's dialog, laid out as Eagle's "Print":
// Printer, Output file, Paper, Orientation, Alignment, Area and Preview;
// the groups Options, Calibrate, Scale, Schematic sheets (schematics) and
// Border; the page's preview with the actual scaling at the right; OK and
// Cancel. The printers are the system's, then "Print to File (PDF)"
// (Eagle's list); Beagle starts at the printer chosen last, at the
// system's default printer the first time.
type printDialog struct {
	opened    bool
	d         *drawingTab
	o         printing.Options
	printers  []string // the system's printers
	setupLine string   // "Setup: monochrome, 1 copy"
	file      string
	paper     int32
	align     int32
	window    bool // Area: Window
	preview   bool
	calX      string
	calY      string
	factor    string
	limit     string
	border    [4]string
	sheets    int32 // 0 All, 1 From..to, 2 This
	from, to  int32
	hierarchy bool
	err       string
	// setup: Eagle's "Print setup" (File > Print setup...): the same
	// dialog, OK keeps the settings without printing, This is off.
	setup bool

	// The preview, kept until the settings change.
	key   string
	shown previewPage

	// text: printing a text file (the Control Panel's Print), Eagle's
	// text Print dialog: Options are Caption and Wrap long lines, no
	// Alignment, Calibrate or Scale.
	text *textPrint
}

// textPrint is the text file a Print dialog prints.
type textPrint struct {
	path  string
	lines []string
	wrap  bool
}

// previewPage is the laid out first page: the paper, the polygons in page
// millimetres with their colors, and the factor.
type previewPage struct {
	pw, ph float64
	polys  [][]float64 // x, y pairs
	cols   []uint32
	f      float64
	err    string
}

// The alignments, in Eagle's order, with PRINT's ALIGN codes.
var printAligns = []struct{ label, code string }{
	{"Top left", "TL"}, {"Top center", "T"}, {"Top right", "TR"},
	{"Center left", "L"}, {"Center", "C"}, {"Center right", "R"},
	{"Bottom left", "BL"}, {"Bottom center", "B"}, {"Bottom right", "BR"},
}

// paperLabel names a paper as Eagle's list does: "A4 (210x297 mm,
// 8.3x11.7 inch)", "Letter (8.5x11 inch, 216x279 mm)".
func paperLabel(name string, w, h float64) string {
	mm := fmt.Sprintf("%gx%g mm", math.Round(w), math.Round(h))
	in := fmt.Sprintf("%gx%g inch", math.Round(w/25.4*10)/10, math.Round(h/25.4*10)/10)
	if strings.HasPrefix(name, "A") || strings.HasPrefix(name, "B") {
		return fmt.Sprintf("%s (%s, %s)", name, mm, in)
	}
	return fmt.Sprintf("%s (%s, %s)", name, in, mm)
}

func newPrintDialog(d *drawingTab) *printDialog {
	p := newPrintBase(d.ed.Path)
	p.d = d
	if n := sheetCount(d); n > 0 {
		p.to = int32(n)
	}
	return p
}

// newTextPrintDialog opens the Print dialog for a text file.
func newTextPrintDialog(path string) (*printDialog, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p := newPrintBase(path)
	p.text = &textPrint{path: path, lines: strings.Split(strings.TrimRight(string(b), "\r\n"), "\n")}
	return p, nil
}

// newPrintBase is the dialog's state for a file (path: the output file's
// name and folder).
func newPrintBase(path string) *printDialog {
	p := &printDialog{o: editor.SharedSettings.Print, from: 1, to: 1, file: ".pdf", preview: true,
		calX: "1", calY: "1", sheets: 0} // Eagle starts with All
	if path != "" {
		p.file = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + ".pdf"
	}
	for i, pp := range printing.Papers {
		if strings.EqualFold(pp.Name, p.o.Paper) {
			p.paper = int32(i)
		}
	}
	al := strings.ToUpper(p.o.Align)
	p.align = 4
	for i, a := range printAligns {
		if a.code == al {
			p.align = int32(i)
		}
	}
	p.factor = strconv.FormatFloat(p.o.Factor, 'g', -1, 64)
	p.limit = strconv.Itoa(p.o.PageLimit)
	for i, b := range p.o.Border {
		p.border[i] = strconv.FormatFloat(b, 'g', -1, 64) + "mm"
	}
	p.printers = sysprint.Printers()
	if p.o.Printer == "" && !p.o.ToFile {
		// None chosen yet: the system's default printer, as Eagle's.
		p.o.Printer = sysprint.Default()
	}
	found := false
	for _, n := range p.printers {
		found = found || n == p.o.Printer
	}
	if !found {
		p.o.Printer, p.o.PrinterSetup = "", nil
	}
	p.describe()
	return p
}

// describe reads the chosen printer's setup for the Setup line.
func (p *printDialog) describe() {
	if p.o.Printer == "" {
		p.setupLine = "Setup: PDF file"
		return
	}
	in, err := sysprint.Describe(p.o.Printer, p.o.PrinterSetup)
	if err != nil {
		p.setupLine = "Setup: " + err.Error()
		return
	}
	copies := "1 copy"
	if in.Copies != 1 {
		copies = fmt.Sprintf("%d copies", in.Copies)
	}
	p.setupLine = "Setup: " + map[bool]string{true: "color", false: "monochrome"}[in.Color] + ", " + copies
}

// printerCombo is the Printer list: the system's printers, a line, Print
// to File (PDF).
func (p *printDialog) printerCombo() {
	preview := p.o.Printer
	if preview == "" {
		preview = printToFile
	}
	if beginCombo("##printer", preview) {
		for i, n := range p.printers {
			if selectableV(fmt.Sprintf("%s##printer.%d", n, i), n == p.o.Printer, 0, imgui.Vec2{}) && n != p.o.Printer {
				p.o.Printer, p.o.PrinterSetup = n, nil
				p.describe()
			}
		}
		if len(p.printers) > 0 {
			imgui.Separator()
		}
		if selectableV(printToFile+"##printer.pdf", p.o.Printer == "", 0, imgui.Vec2{}) && p.o.Printer != "" {
			p.o.Printer, p.o.PrinterSetup = "", nil
			p.describe()
		}
		imgui.EndCombo()
	}
}

const printToFile = "Print to File (PDF)"

// ShowPrint opens the Print dialog (editor.PrintUI).
func (d *drawingTab) ShowPrint() { d.a.printDlg = newPrintDialog(d) }

// options reads the fields into PRINT's options; it reports the first
// field it cannot read.
func (p *printDialog) options() (printing.Options, string) {
	o := p.o
	o.ToFile = o.Printer == ""
	o.Paper = printing.Papers[p.paper].Name
	o.Align = printAligns[p.align].code
	if f, err := strconv.ParseFloat(strings.TrimSpace(p.factor), 64); err == nil && f > 0 {
		o.Factor = f
	} else {
		return o, "Scale factor"
	}
	if n, err := strconv.Atoi(strings.TrimSpace(p.limit)); err == nil && n >= 0 {
		o.PageLimit = n
	} else {
		return o, "Page limit"
	}
	for i, b := range p.border {
		mm, err := parseLength(b, "mm")
		if err != nil || mm < 0 {
			return o, []string{"Left", "Top", "Right", "Bottom"}[i]
		}
		o.Border[i] = mm
	}
	return o, ""
}

// sheetSpec is PRINT's SHEETS for the choice ("" for this sheet).
func (p *printDialog) sheetSpec() string {
	if p.d == nil || p.d.ed.Kind != editor.Schematic {
		return ""
	}
	switch p.sheets {
	case 0:
		return "ALL"
	case 1:
		return fmt.Sprintf("%d-%d", p.from, p.to)
	}
	return ""
}

// newPrintSetup opens Eagle's Print setup dialog.
func newPrintSetup(d *drawingTab) *printDialog {
	p := newPrintDialog(d)
	p.setup = true
	return p
}

func (p *printDialog) title() string {
	if p.setup {
		return "Print setup"
	}
	return "Print"
}

func (p *printDialog) draw(a *app) {
	if !p.opened {
		imgui.OpenPopupStr(p.title())
		p.opened = true
	}
	imgui.SetNextWindowSizeV(dialogSize(784, 759), imgui.CondAppearing)
	if !beginModal(p.title(), nil, 0) {
		a.printDlg = nil
		return
	}
	// Eagle's layout: the settings in the left 382 pixels, the preview in
	// a group box from 399, 12 to 11 from the right and 54 from the bottom.
	org := imgui.CursorScreenPos().Sub(imgui.CurrentStyle().WindowPadding())
	inW, inH := imgui.WindowWidth(), imgui.WindowHeight()
	if imgui.CurrentIO().ConfigFlags()&imgui.ConfigFlagsViewportsEnable == 0 {
		inH -= imgui.FrameHeight() // imgui's title bar
	}
	p.settings(org)
	imgui.SetCursorScreenPos(org.Add(imgui.Vec2{X: px(399), Y: px(12)}))
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: px(10), Y: px(28)})
	beginGroupBox("##printpreview", imgui.Vec2{X: inW - px(399+11), Y: inH - px(12+54)})
	imgui.PopStyleVar()
	p.drawPreview()
	endGroupBox()
	bw := px(80)
	right := inW - px(11)
	imgui.SetCursorScreenPos(imgui.Vec2{X: org.X + right - px(78+6+80), Y: org.Y + inH - px(38)})
	close := false
	if dialogButton("OK", imgui.Vec2{X: bw, Y: 0}) || (enterPressed() && !imgui.IsAnyItemActive()) {
		if p.setup {
			if o, bad := p.options(); bad != "" {
				p.err = bad
			} else {
				editor.SharedSettings.Print = o
				close = true
			}
		} else {
			close = p.print()
		}
	}
	imgui.SetCursorScreenPos(imgui.Vec2{X: org.X + right - px(78), Y: org.Y + inH - px(37)})
	if dialogButton("Cancel", imgui.Vec2{X: px(78), Y: 0}) || escPressed() {
		close = true
	}
	if close {
		imgui.CloseCurrentPopup()
		a.printDlg = nil
	}
	imgui.EndPopup()
}

// settings is the left side: the labelled rows, Preview, and the groups,
// each where Eagle has it (from the dialog's inside top left, org).
func (p *printDialog) settings(org imgui.Vec2) {
	at := func(x, y float32) { imgui.SetCursorScreenPos(org.Add(imgui.Vec2{X: px(x), Y: px(y)})) }
	label := func(s string, y float32, disabled bool) {
		at(11, y+5)
		imgui.BeginDisabledV(disabled)
		imgui.TextUnformatted(s)
		imgui.EndDisabled()
		at(82, y)
	}
	fw := px(270)
	label("Printer:", 12, false)
	imgui.SetNextItemWidth(fw)
	p.printerCombo()
	// The printer's own setup dialog (Windows'): paper source, color,
	// copies... kept with the print setup.
	at(358, 12)
	if flatButton("...##printer", imgui.Vec2{X: px(35), Y: px(25)}, p.o.Printer != "" && nativeDialogs) {
		if dm, err := sysprint.Configure(p.o.Printer, p.o.PrinterSetup, ownerWindow()); err != nil {
			p.err = err.Error()
		} else if dm != nil {
			p.o.PrinterSetup = dm
			p.describe()
		}
	}
	at(82, 44)
	imgui.TextUnformatted(p.setupLine)
	noteField("field:Setup", p.setupLine)
	toPrinter := p.o.Printer != ""
	label("Output file:", 64, toPrinter)
	imgui.SetNextItemWidth(fw)
	imgui.BeginDisabledV(toPrinter)
	imgui.InputTextWithHint("##file", "", &p.file, 0, nil)
	imgui.EndDisabled()
	noteField("field:Output file:", p.file)
	at(358, 64)
	if flatButton("...##file", imgui.Vec2{X: px(35), Y: px(25)}, !toPrinter) && nativeDialogs && !toPrinter {
		name := p.file
		if !filepath.IsAbs(name) {
			name = filepath.Join(startDir(p.source()), name)
		}
		if f, ok := saveFileDialog("Print to PDF", filterFor(".pdf", "PDF files"), "", name, ".pdf"); ok {
			p.file = f
		}
	}
	label("Paper:", 95, false)
	var names []string
	for _, pp := range printing.Papers {
		names = append(names, paperLabel(pp.Name, pp.W, pp.H))
	}
	imgui.SetNextItemWidth(fw)
	comboStrarr("##paper", &p.paper, names, int32(len(names)))
	at(358, 95)
	flatButton("...##paper", imgui.Vec2{X: px(35), Y: px(25)}, false)
	label("Orientation:", 127, false)
	orient := int32(0)
	if p.o.Landscape {
		orient = 1
	}
	imgui.SetNextItemWidth(px(311))
	if comboStrarr("##orientation", &orient, []string{"Portrait", "Landscape"}, 2) {
		p.o.Landscape = orient == 1
	}
	if p.text != nil {
		p.textSettings(org, label)
		return
	}
	label("Alignment:", 159, false)
	var al []string
	for _, a := range printAligns {
		al = append(al, a.label)
	}
	imgui.SetNextItemWidth(px(311))
	comboStrarr("##alignment", &p.align, al, int32(len(al)))
	label("Area:", 191, false)
	area := int32(0)
	if p.window {
		area = 1
	}
	imgui.SetNextItemWidth(px(311))
	if comboStrarr("##area", &area, []string{"Full", "Window"}, 2) {
		p.window = area == 1
	}
	at(330, 223)
	checkbox("Preview", &p.preview)

	// Options and Calibrate at the left, Scale, Schematic sheets and
	// Border at the right. A schematic's Options stretch to Schematic
	// sheets' height (its rows 27 apart, from 278; a board's 20, from 271).
	sch := p.d.ed.Kind == editor.Schematic
	optH, low, first, pitch := float32(152), float32(401), float32(271), float32(20)
	if sch {
		optH, low, first, pitch = 206, 455, 278, 27
	}
	qtGroup("Options", org, 11, 243, 111, optH, func() {
		for i, c := range []struct {
			l string
			v *bool
		}{{"Mirror", &p.o.Mirror}, {"Rotate", &p.o.Rotate}, {"Upside down", &p.o.Upsidedown},
			{"Black", &p.o.Black}, {"Solid", &p.o.Solid}, {"Caption", &p.o.Caption}} {
			at(21, first+pitch*float32(i))
			checkbox(c.l, c.v)
		}
	})
	qtGroup("Calibrate", org, 11, low, 111, 92, func() {
		for i, f := range []struct {
			l string
			v *string
		}{{"X", &p.calX}, {"Y", &p.calY}} {
			y := low + 28 + 30*float32(i)
			at(21, y+5)
			imgui.TextUnformatted(f.l)
			at(43, y)
			imgui.SetNextItemWidth(px(69))
			imgui.InputTextWithHint("##cal"+f.l, "", f.v, 0, nil)
			noteField("field:"+f.l, *f.v)
		}
	})
	qtGroup("Scale", org, 128, 243, 265, 92, func() {
		for i, f := range []struct {
			l string
			v *string
		}{{"Scale factor:", &p.factor}, {"Page limit:", &p.limit}} {
			y := 271 + 30*float32(i)
			at(138, y+5)
			imgui.TextUnformatted(f.l)
			at(298, y)
			imgui.SetNextItemWidth(px(85))
			imgui.InputTextWithHint("##"+f.l, "", f.v, 0, nil)
			noteField("field:"+f.l, *f.v)
		}
	})
	if sch {
		qtGroup("Schematic sheets", org, 128, 341, 265, 108, func() {
			n := int32(max(sheetCount(p.d), 1))
			at(138, 369)
			if radio("All", p.sheets == 0) {
				p.sheets = 0
			}
			at(138, 389)
			if radio("From", p.sheets == 1) {
				p.sheets = 1
			}
			imgui.BeginDisabledV(p.sheets != 1)
			at(201, 385)
			imgui.SetNextItemWidth(px(46))
			if spinInt("##from", &p.from, 1) {
				p.from = min(max(p.from, 1), n)
			}
			at(259, 390)
			imgui.TextUnformatted("to")
			at(287, 385)
			imgui.SetNextItemWidth(px(46))
			if spinInt("##to", &p.to, 1) {
				p.to = min(max(p.to, 1), n)
			}
			imgui.EndDisabled()
			this := fmt.Sprintf("This (%d/%d)", p.d.ed.Sheet+1, n)
			if p.setup {
				this = "This"
			}
			imgui.BeginDisabledV(p.setup)
			at(138, 409)
			if radio(this, p.sheets == 2) {
				p.sheets = 2
			}
			imgui.EndDisabled()
			imgui.BeginDisabled()
			at(138, 425)
			checkbox("Hierarchy", &p.hierarchy)
			imgui.EndDisabled()
		})
	}
	qtGroup("Border", org, 128, low, 265, 92, func() {
		for _, l := range []string{"Left", "Right", "Top", "Bottom"} {
			k := map[string]int{"Left": 0, "Top": 1, "Right": 2, "Bottom": 3}[l]
			x, fx := float32(138), float32(174)
			if l == "Right" || l == "Bottom" {
				x, fx = 256, 313
			}
			y := low + 28
			if l == "Top" || l == "Bottom" {
				y += 30
			}
			at(x, y+5)
			imgui.TextUnformatted(l)
			at(fx, y)
			imgui.SetNextItemWidth(px(70))
			imgui.InputTextWithHint("##border"+l, "", &p.border[k], 0, nil)
			noteField("field:"+l, p.border[k])
		}
	})
	if p.err != "" {
		at(11, low+98)
		imgui.PushTextWrapPosV(imgui.CursorPosX() + px(382))
		imgui.TextWrapped(p.err)
		imgui.PopTextWrapPos()
	}
}

// source is the file printed.
func (p *printDialog) source() string {
	if p.text != nil {
		return p.text.path
	}
	return p.d.ed.Path
}

// textSettings are the text Print dialog's rows after Orientation: Area,
// then Options (Caption, Wrap long lines) and Border (Eagle's places).
func (p *printDialog) textSettings(org imgui.Vec2, label func(string, float32, bool)) {
	at := func(x, y float32) { imgui.SetCursorScreenPos(org.Add(imgui.Vec2{X: px(x), Y: px(y)})) }
	label("Area:", 159, false)
	area := int32(0)
	imgui.SetNextItemWidth(px(311))
	// Window prints the text editor's selection; from the Control Panel
	// there is none.
	imgui.BeginDisabled()
	comboStrarr("##area", &area, []string{"Full", "Window"}, 2)
	imgui.EndDisabled()
	qtGroup("Options", org, 11, 191, 123, 92, func() {
		at(21, 219)
		checkbox("Caption", &p.o.Caption)
		at(21, 245)
		checkbox("Wrap long lines", &p.text.wrap)
	})
	qtGroup("Border", org, 140, 191, 265, 92, func() {
		for _, l := range []string{"Left", "Right", "Top", "Bottom"} {
			k := map[string]int{"Left": 0, "Top": 1, "Right": 2, "Bottom": 3}[l]
			x, fx := float32(150), float32(186)
			if l == "Right" || l == "Bottom" {
				x, fx = 262, 325
			}
			y := float32(219)
			if l == "Top" || l == "Bottom" {
				y += 30
			}
			at(x, y+5)
			imgui.TextUnformatted(l)
			at(fx, y)
			imgui.SetNextItemWidth(px(70))
			imgui.InputTextWithHint("##border"+l, "", &p.border[k], 0, nil)
			noteField("field:"+l, p.border[k])
		}
	})
	if p.err != "" {
		at(11, 295)
		imgui.PushTextWrapPosV(imgui.CursorPosX() + px(382))
		imgui.TextWrapped(p.err)
		imgui.PopTextWrapPos()
	}
}

// qtGroup is a Qt group box at x, y (from org) of the size Qt gives it:
// its title at the top, the frame 17 below; body places its contents.
func qtGroup(title string, org imgui.Vec2, x, y, w, h float32, body func()) {
	imgui.SetCursorScreenPos(org.Add(imgui.Vec2{X: px(x + 9), Y: px(y)}))
	imgui.TextUnformatted(title)
	imgui.SetCursorScreenPos(org.Add(imgui.Vec2{X: px(x), Y: px(y + 17)}))
	beginGroupBox("##"+title, imgui.Vec2{X: px(w), Y: px(h - 17)})
	body()
	endGroupBox()
}

// flatButton is Eagle's "..." button: its text only, without a frame.
func flatButton(label string, size imgui.Vec2, enabled bool) bool {
	imgui.BeginDisabledV(!enabled)
	imgui.PushStyleColorVec4(imgui.ColButton, imgui.Vec4{})
	imgui.PushStyleVarFloat(imgui.StyleVarFrameBorderSize, 0)
	pressed := imgui.ButtonV(label, size)
	imgui.PopStyleVar()
	imgui.PopStyleColor()
	imgui.EndDisabled()
	noteButton("dlg:"+itemLabel(label), imgui.ItemRectMin(), imgui.ItemRectMax())
	return pressed
}

// group is a titled frame of the given width (pixels at 96 DPI).
func group(title string, w float32, body func()) {
	imgui.TextUnformatted(title)
	// Eagle's group boxes: the contents 9 pixels in, 8 down.
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{X: px(9), Y: px(8)})
	beginGroupBox("##"+title, imgui.Vec2{X: px(w), Y: 0})
	imgui.PopStyleVar()
	body()
	endGroupBox()
}

// drawPreview shows the first page as it prints, and the factor.
func (p *printDialog) drawPreview() {
	if !p.preview {
		return
	}
	o, bad := p.options()
	key := fmt.Sprintf("%+v|%v|%s|%s", o, p.window, p.sheetSpec(), bad)
	if p.text != nil {
		key += fmt.Sprint(p.text.wrap)
	}
	if key != p.key {
		p.key = key
		if p.text != nil {
			p.shown = p.layoutText(o)
		} else {
			p.shown = p.layout(o)
		}
	}
	pg := p.shown
	avail := imgui.ContentRegionAvail()
	avail.Y -= imgui.TextLineHeightWithSpacing() + 4
	origin := imgui.CursorScreenPos()
	if pg.pw > 0 && pg.ph > 0 {
		s := min(float64(avail.X-8)/pg.pw, float64(avail.Y-8)/pg.ph)
		w, h := float32(pg.pw*s), float32(pg.ph*s)
		x0 := origin.X + 2
		y0 := origin.Y + 2
		dl := imgui.WindowDrawList()
		dl.AddRectFilled(imgui.Vec2{X: x0 + 3, Y: y0 + 3}, imgui.Vec2{X: x0 + w + 3, Y: y0 + h + 3}, imgui.ColorU32Vec4(imgui.Vec4{X: 0.3, Y: 0.3, Z: 0.3, W: 1}))
		dl.AddRectFilled(imgui.Vec2{X: x0, Y: y0}, imgui.Vec2{X: x0 + w, Y: y0 + h}, imgui.ColorU32Vec4(imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1}))
		dl.AddRect(imgui.Vec2{X: x0, Y: y0}, imgui.Vec2{X: x0 + w, Y: y0 + h}, imgui.ColorU32Vec4(imgui.Vec4{X: 0, Y: 0, Z: 0, W: 1}))
		dl.PushClipRect(imgui.Vec2{X: x0, Y: y0}, imgui.Vec2{X: x0 + w, Y: y0 + h})
		var pts []imgui.Vec2
		for i, poly := range pg.polys {
			pts = pts[:0]
			for k := 0; k+1 < len(poly); k += 2 {
				pts = append(pts, imgui.Vec2{X: x0 + float32(poly[k]*s), Y: y0 + h - float32(poly[k+1]*s)})
			}
			if len(pts) >= 3 {
				dl.AddConcavePolyFilled(&pts[0], int32(len(pts)), pg.cols[i])
			}
		}
		dl.PopClipRect()
	}
	imgui.SetCursorPosY(imgui.WindowHeight() - imgui.TextLineHeightWithSpacing() - 6)
	if pg.err != "" {
		imgui.TextUnformatted(pg.err)
	} else {
		if p.text == nil {
			imgui.TextUnformatted(fmt.Sprintf("Actual scaling %.2f ", pg.f))
		}
	}
}

// layout lays out the first sheet as PRINT does.
func (p *printDialog) layout(o printing.Options) previewPage {
	sheets, err := p.d.ed.PrintSheets(p.sheetSpec(), p.window)
	if err != nil || len(sheets) == 0 {
		if err == nil {
			err = fmt.Errorf("nothing to print")
		}
		return previewPage{err: err.Error()}
	}
	job := &printing.Job{Opt: o, Now: time.Now()}
	s := sheets[0]
	l, err := job.Layout(s)
	if err != nil {
		return previewPage{err: err.Error()}
	}
	pg := previewPage{pw: l.PW, ph: l.PH, f: l.F}
	pal := layers.LightPalette()
	col := map[int]uint32{}
	for _, li := range s.Layers {
		if li.Visible {
			c := pal.Color(li.Color)
			if o.Black {
				c.R, c.G, c.B = 0, 0, 0
			}
			col[li.Number] = imgui.ColorU32Vec4(imgui.Vec4{X: float32(c.R) / 255, Y: float32(c.G) / 255, Z: float32(c.B) / 255, W: 1})
		}
	}
	for _, it := range s.Scene.Items {
		c, ok := col[it.Layer]
		if !ok {
			continue
		}
		for _, ct := range it.Shape {
			if len(ct) < 3 {
				continue
			}
			poly := make([]float64, 0, 2*len(ct))
			for _, q := range ct {
				x, y := l.Map(q)
				poly = append(poly, x, y)
			}
			pg.polys = append(pg.polys, poly)
			pg.cols = append(pg.cols, c)
		}
	}
	return pg
}

// textJob is the text print of the dialog's settings.
func (p *printDialog) textJob(o printing.Options) *printing.TextJob {
	return &printing.TextJob{Lines: p.text.lines, Opt: o, Path: p.text.path, Now: time.Now(), Wrap: p.text.wrap}
}

// layoutText lays out the text's first page for the preview: each line a
// gray bar as long as its text.
func (p *printDialog) layoutText(o printing.Options) previewPage {
	job := p.textJob(o)
	pages, err := job.Pages()
	if err != nil {
		return previewPage{err: err.Error()}
	}
	pw, ph, _ := printing.PaperSize(o.Paper)
	if o.Landscape {
		pw, ph = ph, pw
	}
	pg := previewPage{pw: pw, ph: ph, f: 1}
	line := printing.TextSize * 1.2 * 25.4 / 72
	adv := printing.TextSize * 0.52 * 25.4 / 72
	gray := imgui.ColorU32Vec4(imgui.Vec4{X: 0.35, Y: 0.35, Z: 0.35, W: 1})
	top := ph - o.Border[1]
	for k, l := range pages[0] {
		n := len([]rune(strings.TrimRight(l, " ")))
		if n == 0 {
			continue
		}
		x0, y := o.Border[0], top-line*float64(k+1)
		x1 := min(x0+adv*float64(n), pw-o.Border[2])
		pg.polys = append(pg.polys, []float64{x0, y, x1, y, x1, y + line*0.6, x0, y + line*0.6})
		pg.cols = append(pg.cols, gray)
	}
	return pg
}

// printText prints the text file (OK).
func (p *printDialog) printText(o printing.Options) bool {
	editor.SharedSettings.SetPrintSetup(o)
	job := p.textJob(o)
	if o.Printer != "" {
		err := sysprint.Print(sysprint.Job{Printer: o.Printer, Setup: o.PrinterSetup, Title: filepath.Base(p.text.path),
			Output: editor.PrintOutput, Paper: o.Paper, Landscape: o.Landscape}, job.Render)
		if err != nil {
			p.err = err.Error()
			return false
		}
		return true
	}
	name := p.file
	if !filepath.IsAbs(name) {
		name = filepath.Join(filepath.Dir(p.text.path), name)
	}
	doc, err := job.PDF()
	if err == nil {
		var f *os.File
		if f, err = os.Create(name); err == nil {
			if err = doc.Write(f); err == nil {
				err = f.Close()
			} else {
				f.Close()
			}
		}
	}
	if err != nil {
		p.err = err.Error()
		return false
	}
	return true
}

// print runs PRINT with the dialog's settings (OK); it reports whether the
// dialog closes.
func (p *printDialog) print() bool {
	o, bad := p.options()
	if bad != "" {
		p.err = "Invalid " + bad
		return false
	}
	if p.text != nil {
		return p.printText(o)
	}
	editor.SharedSettings.SetPrintSetup(o)
	cmd := "PRINT"
	if s := p.sheetSpec(); s != "" {
		cmd += " SHEETS " + s
	}
	if p.window {
		cmd += " WINDOW"
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	to := p.file
	if o.Printer != "" {
		cmd += " PRINTER " + quote(o.Printer) + ";"
		to = o.Printer
	} else {
		cmd += " FILE " + quote(p.file) + ";"
	}
	if err := p.d.ed.Exec(cmd); err != nil {
		p.err = err.Error()
		return false
	}
	p.d.status = "Printed to " + to + " (" + strconv.Itoa(int(math.Round(o.Factor*100))) + "%)"
	return true
}

// sheetCount is the number of sheets of a schematic (0 otherwise).
func sheetCount(d *drawingTab) int {
	s := d.ed.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return 0
	}
	return len(s.Sheets.Sheets)
}
