package main

import (
	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/go-gl/gl/v3.3-core/gl"

	"beagle/internal/geom"
)

// scrollbarSize is the width of the canvas scroll bars in pixels:
// Eagle's 16.
func scrollbarSize() int { return int(px(scrollbarW)) }

// checkerTex is a 2 by 2 texture of Qt's scroll bar page: white and 238
// gray pixels by turns, repeated over the track.
var checkerTex uint32

func scrollChecker() imgui.TextureRef {
	if checkerTex == 0 {
		pix := []byte{255, 255, 255, 255, 238, 238, 238, 255, 238, 238, 238, 255, 255, 255, 255, 255}
		gl.GenTextures(1, &checkerTex)
		gl.BindTexture(gl.TEXTURE_2D, checkerTex)
		gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, 2, 2, 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(pix))
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.REPEAT)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.REPEAT)
	}
	return *imgui.NewTextureRefTextureID(imgui.TextureID(checkerTex))
}

// scrollbars draws Eagle's scroll bars along the right and bottom edges of
// the canvas. They cover the drawing and the visible area; dragging a
// thumb pans. As Eagle 9.6.1's: a click at either end (the arrows, which
// Eagle does not draw) scrolls a tenth of the view that way, a click on
// the track beside the thumb a whole view; both repeat while the button
// is held. Drawn as Eagle's: the track Qt's checkered page (solid 238
// gray beside the thumb), the thumb a 6 pixel bar of 128 gray in its
// middle.
func (d *drawingTab) scrollbars(w, h int) {
	c := d.canvas
	view := d.ViewRect()
	ext := view
	if b := d.sc.Bounds; !b.Empty() {
		// Eagle lets the drawing scroll out of view by about half a view.
		m := geom.Pt{X: view.W() / 2, Y: view.H() / 2}
		ext = ext.Union(geom.Rect{Min: b.Min.Sub(m), Max: b.Max.Add(m)})
	}
	dl := imgui.WindowDrawList()
	track := col(barBg)
	thumb := col(rgb(128, 128, 128))
	hot := col(rgb(96, 96, 96))
	checker := scrollChecker()
	o := d.origin
	s := float32(scrollbarSize())
	bar := func(id string, min, max imgui.Vec2, vertical bool) {
		dl.AddRectFilled(min, max, track)
		page := func(a, b imgui.Vec2) {
			dl.AddImageV(checker, a, b, imgui.Vec2{X: a.X / 2, Y: a.Y / 2}, imgui.Vec2{X: b.X / 2, Y: b.Y / 2}, 0xffffffff)
		}
		length := max.X - min.X
		lo, hi, a, b := ext.Min.X, ext.Max.X, view.Min.X, view.Max.X
		if vertical {
			length = max.Y - min.Y
			// Up on screen is +Y in the drawing.
			lo, hi, a, b = -ext.Max.Y, -ext.Min.Y, -view.Max.Y, -view.Min.Y
		}
		span := hi - lo
		// The arrows' squares at the ends.
		arrow := s
		if length < 4*arrow {
			arrow = 0
		}
		track := length - 2*arrow
		if span <= 0 || track <= 0 {
			return
		}
		t0 := arrow + float32((a-lo)/span*float64(track))
		t1 := arrow + float32((b-lo)/span*float64(track))
		if t1-t0 < 16 {
			t1 = t0 + 16
		}
		imgui.SetCursorScreenPos(min)
		imgui.InvisibleButton(id, imgui.Vec2{X: max.X - min.X, Y: max.Y - min.Y})
		col := thumb
		if imgui.IsItemHovered() || imgui.IsItemActive() {
			col = hot
		}
		t0, t1 = float32(int(t0)), float32(int(t1))
		pad := (s - px(6)) / 2
		if vertical {
			page(min, imgui.Vec2{X: max.X, Y: min.Y + t0})
			page(imgui.Vec2{X: min.X, Y: min.Y + t1}, max)
			dl.AddRectFilled(imgui.Vec2{X: min.X + pad, Y: min.Y + t0}, imgui.Vec2{X: max.X - pad, Y: min.Y + t1}, col)
		} else {
			page(min, imgui.Vec2{X: min.X + t0, Y: max.Y})
			page(imgui.Vec2{X: min.X + t1, Y: min.Y}, max)
			dl.AddRectFilled(imgui.Vec2{X: min.X + t0, Y: min.Y + pad}, imgui.Vec2{X: min.X + t1, Y: max.Y - pad}, col)
		}
		// World units per pixel along the bar.
		per := span / float64(track)
		if imgui.IsItemActive() && imgui.IsMouseDragging(imgui.MouseButtonLeft) {
			dd := imgui.MouseDragDeltaV(imgui.MouseButtonLeft, 0)
			if vertical {
				c.Center.Y -= float64(dd.Y) * per
			} else {
				c.Center.X += float64(dd.X) * per
			}
			imgui.ResetMouseDragDeltaV(imgui.MouseButtonLeft)
		} else if imgui.IsItemHovered() && imgui.IsMouseClickedBoolV(imgui.MouseButtonLeft, true) {
			m := imgui.MousePos()
			at := m.X - min.X
			if vertical {
				at = m.Y - min.Y
			}
			var page float64
			switch {
			case at < arrow:
				page = -(b - a) / 10
			case at >= length-arrow:
				page = (b - a) / 10
			case at < t0:
				page = -(b - a)
			case at > t1:
				page = b - a
			}
			if vertical {
				c.Center.Y -= page
			} else {
				c.Center.X += page
			}
		}
	}
	bar("##vscroll", imgui.Vec2{X: o.X + float32(w), Y: o.Y}, imgui.Vec2{X: o.X + float32(w) + s, Y: o.Y + float32(h)}, true)
	bar("##hscroll", imgui.Vec2{X: o.X, Y: o.Y + float32(h)}, imgui.Vec2{X: o.X + float32(w), Y: o.Y + float32(h) + s}, false)
}
