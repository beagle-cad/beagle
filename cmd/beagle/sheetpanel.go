package main

import (
	"fmt"
	"math"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
	"beagle/internal/geom"
	"beagle/internal/layers"
	"beagle/internal/render"
	"beagle/internal/scene"
)

// The Sheets panel (View > Sheets) laid out as Eagle 9.6.1's: a header
// with its close button and "Sheets", then a white list of the sheets'
// pictures, each fitted into 240 x 180 pixels with its number under it in
// yellow-green; the current sheet tinted in the selection blue and
// framed. A click (or double click) on a picture goes to that sheet; the
// right button opens New, Remove (that sheet; disabled off the pictures)
// and Description.
const (
	sheetPanelW   = 362
	sheetHeaderH  = 33
	sheetTop      = 45  // the list's first item below its top
	sheetPitch    = 289 // from one item to the next
	sheetItemW    = 250
	sheetItemH    = 202
	sheetThumbW   = 240
	sheetThumbH   = 180
	sheetNumberAt = 190 // the number's middle below the item's top
)

// sheetThumb is one sheet's picture, drawn again (one a frame at most,
// half a second apart) when the drawing changes.
type sheetThumb struct {
	canvas *render.Canvas
	key    string
	at     time.Time
}

var (
	sheetListLine  = imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 130 / 255.0, Y: 135 / 255.0, Z: 144 / 255.0, W: 1})
	sheetSelFill   = imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0, Y: 118 / 255.0, Z: 215 / 255.0, W: 0.3})
	sheetSelBorder = imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 6 / 255.0, Y: 150 / 255.0, Z: 215 / 255.0, W: 1})
	sheetNumber    = imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 175 / 255.0, Y: 209 / 255.0, Z: 52 / 255.0, W: 1})
	sheetCloseCol  = imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.45, Y: 0.45, Z: 0.45, W: 1})
)

// sheetPanelShown reports whether the schematic shows the Sheets panel.
func (d *drawingTab) sheetPanelShown() bool {
	return d.ed.Kind == editor.Schematic && editor.SharedSettings.UI.SheetThumbnails
}

// toggleSheetPanel is View > Sheets.
func toggleSheetPanel() {
	// Kept with the settings when Beagle closes, as Eagle keeps its panels.
	togglePanel("Sheets")
}

// sheetPanelList draws the Sheets panel's list of pictures (under the
// dock's header or tabs).
func (d *drawingTab) sheetPanelList() {
	s := d.ed.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return
	}
	o := imgui.CursorScreenPos()
	w := imgui.ContentRegionAvail().X
	// The list.
	imgui.SetCursorScreenPos(o)
	imgui.PushStyleColorVec4(imgui.ColChildBg, imgui.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	imgui.PushStyleVarVec2(imgui.StyleVarWindowPadding, imgui.Vec2{})
	imgui.BeginChildStrV("##sheetlist", imgui.Vec2{X: w, Y: imgui.ContentRegionAvail().Y}, imgui.ChildFlagsNone, 0)
	lo := imgui.CursorScreenPos()
	ldl := imgui.WindowDrawList()
	n := len(s.Sheets.Sheets)
	for len(d.sheetThumbs) < n {
		d.sheetThumbs = append(d.sheetThumbs, &sheetThumb{})
	}
	d.sheetThumbs = d.sheetThumbs[:n]
	redrawn := false
	menuSheet := -2
	for i := 0; i < n; i++ {
		top := imgui.Vec2{X: lo.X + px(2), Y: lo.Y + px(sheetTop) + float32(i)*px(sheetPitch)}
		iw, ih := px(sheetItemW), px(sheetItemH)
		imgui.SetCursorScreenPos(top)
		if imgui.InvisibleButton(fmt.Sprintf("##sheet%d", i+1), imgui.Vec2{X: iw, Y: ih}) && i != d.ed.Sheet {
			d.exec(fmt.Sprintf("EDIT .s%d;", i+1))
			d.fit = true
		}
		noteButton(fmt.Sprintf("sheet:%d", i+1), imgui.ItemRectMin(), imgui.ItemRectMax())
		if imgui.IsItemClickedV(imgui.MouseButtonRight) {
			menuSheet = i
		}
		// The picture, fitted into its box at the item's top.
		tw, th := int(px(sheetThumbW)), int(px(sheetThumbH))
		tl := imgui.Vec2{X: top.X + (iw-float32(tw))/2, Y: top.Y}
		if imgui.IsRectVisibleVec2(top, imgui.Vec2{X: top.X + iw, Y: top.Y + ih}) {
			if tex, ok := d.sheetThumb(i, tw, th, &redrawn); ok {
				ref := imgui.NewTextureRefTextureID(imgui.TextureID(tex))
				ldl.AddImageV(*ref, tl, imgui.Vec2{X: tl.X + float32(tw), Y: tl.Y + float32(th)}, imgui.Vec2{X: 0, Y: 1}, imgui.Vec2{X: 1, Y: 0}, 0xffffffff)
			}
		}
		num := fmt.Sprint(i + 1)
		ts := imgui.CalcTextSize(num)
		ldl.AddTextVec2(imgui.Vec2{X: top.X + (iw-ts.X)/2, Y: top.Y + px(sheetNumberAt) - ts.Y/2}, sheetNumber, num)
		if i == d.ed.Sheet {
			ldl.AddRectFilled(top, imgui.Vec2{X: top.X + iw, Y: top.Y + ih}, sheetSelFill)
			ldl.AddRect(top, imgui.Vec2{X: top.X + iw, Y: top.Y + ih}, sheetSelBorder)
		}
	}
	// Room below the last item, so the list scrolls to it.
	imgui.SetCursorScreenPos(imgui.Vec2{X: lo.X, Y: lo.Y + px(sheetTop) + float32(n)*px(sheetPitch)})
	imgui.Dummy(imgui.Vec2{X: 1, Y: 1})
	if menuSheet == -2 && imgui.IsWindowHovered() && imgui.IsMouseClickedBool(imgui.MouseButtonRight) {
		menuSheet = -1 // off the pictures
	}
	if menuSheet != -2 {
		d.sheetMenuFor = menuSheet
		imgui.OpenPopupStr("sheetmenu")
	}
	if beginPopup("sheetmenu") {
		if menuItemV("New", "", false, true) {
			d.exec(fmt.Sprintf("EDIT .s%d;", n+1))
			d.fit = true
		}
		if menuItemV("Remove", "", false, d.sheetMenuFor >= 0 && n > 1) {
			d.exec(fmt.Sprintf("REMOVE .s%d;", d.sheetMenuFor+1))
		}
		if menuItemV("Description", "", false, true) {
			if k := d.sheetMenuFor; k >= 0 && k != d.ed.Sheet {
				d.exec(fmt.Sprintf("EDIT .s%d;", k+1))
				d.fit = true
			}
			d.openDescription("DESCRIPTION")
		}
		imgui.EndPopup()
	}
	imgui.EndChild()
	imgui.PopStyleVar()
	imgui.PopStyleColor()
	imgui.WindowDrawList().AddLine(o, imgui.Vec2{X: o.X + w, Y: o.Y}, sheetListLine)
}

// sheetThumb is the texture of sheet i's picture, drawn again when the
// drawing changed (one picture a frame, each at most twice a second).
func (d *drawingTab) sheetThumb(i, w, h int, redrawn *bool) (uint32, bool) {
	t := d.sheetThumbs[i]
	if t.canvas == nil {
		c, err := render.New()
		if err != nil {
			return 0, false
		}
		t.canvas = c
	}
	c := t.canvas
	key := fmt.Sprintf("%d/%d/%d/%s", d.ed.Rev(), w, h, colorsKey())
	if key != t.key && (t.key == "" || !*redrawn && time.Since(t.at) > 500*time.Millisecond) {
		*redrawn = true
		t.key, t.at = key, time.Now()
		sc := scene.Schematic(d.ed.File.Eagle, i)
		// Fitted to the box edge to edge (Eagle's pictures touch it).
		c.Fit(sc.Bounds, w, h)
		c.Scale /= 0.95
		hairlines(sc, c.Scale)
		c.Palette, c.DrawOrder, c.Alpha = layers.ScreenPalette("white"), layers.SchematicDrawOrder, 1
		c.Upload(sc)
		c.Layers, c.Visible = map[int]layers.Info{}, map[int]bool{}
		for n, l := range d.canvas.Layers {
			c.Layers[n] = l
		}
		for n, v := range d.canvas.Visible {
			c.Visible[n] = v
		}
		for _, it := range sc.Items {
			if _, ok := c.Layers[it.Layer]; !ok {
				c.Visible[it.Layer] = true
			}
		}
		c.Draw(w, h)
	}
	if t.key == "" {
		return 0, false
	}
	return c.Texture(), true
}

// hairlines makes the items thinner than a pixel and a half at a scale
// (pixels per mm) one-pixel lines round their outlines, as Eagle draws
// its sheet pictures (drawn at their width they would fade away), and
// texts below SET MIN_TEXT_SIZE their boxes.
func hairlines(sc *scene.Scene, scale float64) {
	for i := range sc.Items {
		it := &sc.Items[i]
		if it.Kind != scene.Fill || len(it.Shape) == 0 {
			continue
		}
		if it.TextSize > 0 && it.TextSize*scale < minTextSize() {
			// A text too small to read is its box, filled (Eagle's
			// pictures show them as bars).
			r := it.Shape.Bounds()
			it.Shape = geom.Shape{geom.Contour{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}}}
			continue
		}
		var area, perim float64
		for _, ct := range it.Shape {
			for k := range ct {
				a, b := ct[k], ct[(k+1)%len(ct)]
				area += a.X*b.Y - b.X*a.Y
				perim += a.Dist(b)
			}
		}
		// A strip's width is about twice its area over its outline.
		if perim > 0 && math.Abs(area)/perim*scale < 1.5 {
			it.Kind = scene.Hairline
		}
	}
}
