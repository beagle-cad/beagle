package model

import (
	"math"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/font"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// Areas (UL_AREA), used layers (UL_LAYER.used) and frame locations
// (column and row members).

// Eagle's areas include margins around texts, relative to the text size
// (values from Eagle's library areas): left of and below the origin (more
// for board layers than for schematic layers), above the baseline, and
// beyond the text's advance. Pins cover a box from pinBack behind their
// connection point to their end, pinHalf to either side.
const (
	textBelowBoard     = 0.4
	textBelowSchematic = 1.0 / 3
	textAbove          = 1.44
	textRight          = 0.31
	pinBack            = 1381760
	pinHalf            = 601472
	// originSize is half the size of an element's origin cross.
	originSize = 325120
)

// itemsArea is the area covered by drawing items placed with x.
func itemsArea(w *world, items []eagle.Elem, x xf) bbox {
	var b bbox
	for _, it := range items {
		b.union(itemArea(w, it, x))
	}
	return b
}

// boxPts adds the corners of a local rectangle placed by t.
func (b *bbox) boxPts(t geom.Xform, x1, y1, x2, y2 float64) {
	for _, p := range []geom.Pt{{X: x1, Y: y1}, {X: x2, Y: y1}, {X: x2, Y: y2}, {X: x1, Y: y2}} {
		q := t.Apply(p)
		b.add(eagle.Coord(math.Round(q.X)), eagle.Coord(math.Round(q.Y)))
	}
}

func itemArea(w *world, it eagle.Elem, x xf) bbox {
	var b bbox
	switch o := it.(type) {
	case *eagle.Wire:
		hw := o.Width / 2
		if o.Curve == 0 {
			x1, y1 := x.pt(o.X1, o.Y1)
			x2, y2 := x.pt(o.X2, o.Y2)
			b.addR(x1, y1, hw)
			b.addR(x2, y2, hw)
			break
		}
		a := geom.ArcFromChord(geom.Pt{X: float64(o.X1), Y: float64(o.Y1)}, geom.Pt{X: float64(o.X2), Y: float64(o.Y2)}, o.Curve)
		for _, p := range a.Points() {
			q := x.t.Apply(p)
			b.addR(eagle.Coord(math.Round(q.X)), eagle.Coord(math.Round(q.Y)), hw)
		}
	case *eagle.Circle:
		cx, cy := x.pt(o.X, o.Y)
		b.addR(cx, cy, o.Radius+o.Width/2)
	case *eagle.Rectangle:
		cx, cy := float64(o.X1+o.X2)/2, float64(o.Y1+o.Y2)/2
		hw, hh := math.Abs(float64(o.X2-o.X1))/2, math.Abs(float64(o.Y2-o.Y1))/2
		t := geom.Rotate(o.Rot.Angle).Then(geom.Translate(cx, cy)).Then(x.t)
		b.boxPts(t, -hw, -hh, hw, hh)
	case *eagle.Polygon:
		for _, v := range o.Vertexes {
			vx, vy := x.pt(v.X, v.Y)
			b.addR(vx, vy, o.Width/2)
		}
	case *eagle.Pad:
		b = padArea(w, o, x)
	case *eagle.Smd:
		r := w.boardRules()
		s := eagle.FromMM(r.StopFrame(math.Min(o.Dx.MM(), o.Dy.MM())))
		hw, hh := float64(o.Dx/2+s), float64(o.Dy/2+s)
		t := geom.Placement(float64(o.X), float64(o.Y), o.Rot.Mirror, o.Rot.Angle).Then(x.t)
		b.boxPts(t, -hw, -hh, hw, hh)
	case *eagle.Hole:
		hx, hy := x.pt(o.X, o.Y)
		d := o.Drill.MM()
		b.addR(hx, hy, eagle.FromMM(d/2+w.boardRules().StopFrame(d)))
	case *eagle.Text:
		b = textArea(o, o.Text, x)
	case *eagle.Pin:
		l := eagle.FromMM(scene.PinLength[o.Length])
		t := geom.Placement(float64(o.X), float64(o.Y), o.Rot.Mirror, o.Rot.Angle).Then(x.t)
		b.boxPts(t, -pinBack, -pinHalf, float64(l), pinHalf)
	case *eagle.Spline:
		for _, v := range o.Vertexes {
			vx, vy := x.pt(v.X, v.Y)
			b.addR(vx, vy, 2*o.Width)
		}
	case *eagle.Frame:
		x1, y1 := x.pt(o.X1, o.Y1)
		x2, y2 := x.pt(o.X2, o.Y2)
		b.add(x1, y1)
		b.add(x2, y2)
	case *eagle.Dimension:
		for _, p := range [][2]eagle.Coord{{o.X1, o.Y1}, {o.X2, o.Y2}, {o.X3, o.Y3}} {
			px, py := x.pt(p[0], p[1])
			b.add(px, py)
		}
	}
	return b
}

// padArea covers a pad's solder stop shape (elongated for long and
// offset pads).
func padArea(w *world, p *eagle.Pad, x xf) bbox {
	r := w.boardRules()
	d := r.PadDiameter(p.Drill.MM(), p.Diameter.MM(), 0)
	if p.Stop {
		d += 2 * r.StopFrame(d)
	}
	h := float64(eagle.FromMM(d / 2))
	x1, x2 := -h, h
	switch p.Shape {
	case "long":
		e := r.Elongation(p.Shape)
		x1, x2 = -h*(1+e), h*(1+e)
	case "offset":
		x2 = h * (1 + 2*r.Elongation(p.Shape))
	}
	var b bbox
	t := geom.Placement(float64(p.X), float64(p.Y), p.Rot.Mirror, p.Rot.Angle).Then(x.t)
	b.boxPts(t, x1, -h, x2, h)
	return b
}

// textArea approximates the box a text covers.
func textArea(t *eagle.Text, value string, x xf) bbox {
	var b bbox
	s := float64(t.Size)
	adv := font.Advance(value, font.KindOf(t.Font), t.Size.MM(), t.Ratio) * eagle.UnitsPerMM
	r := x.rot(t.Rot)
	tx, ty := x.pt(t.X, t.Y)
	tr := geom.Placement(float64(tx), float64(ty), r.Mirror, r.Angle)
	below := textBelowBoard
	if t.Layer >= 88 && t.Layer < 100 {
		below = textBelowSchematic
	}
	b.boxPts(tr, -below*s, -below*s, adv+textRight*s, textAbove*s)
	return b
}

// devicesetArea is the area of a deviceset's gates' symbols.
func devicesetArea(w *world, lib *eagle.Library, ds *eagle.Deviceset) bbox {
	var b bbox
	for _, g := range gateList(ds) {
		if s := findSymbol(lib, g.Symbol); s != nil {
			b.union(itemsArea(w, s.Items, translate(g.X, g.Y)))
		}
	}
	return b
}

// boardArea is the area of everything on a board.
func (w *world) boardArea() bbox {
	bd := w.d.Board
	b := itemsArea(w, plainItems(bd.Plain), ident)
	if bd.Elements != nil {
		for _, e := range bd.Elements.Elements {
			x := placeOf(e.X, e.Y, e.Rot)
			b.addR(e.X, e.Y, originSize)
			if p := findPackage(w.boardLibrary(e.Library, e.LibraryUrn), e.Package); p != nil {
				for _, it := range p.Items {
					if t, ok := it.(*eagle.Text); ok && e.Smashed && strings.HasPrefix(t.Text, ">") {
						continue
					}
					b.union(itemArea(w, it, x))
				}
			}
			for _, a := range w.elementAttrs(e) {
				if a.text != nil && a.display != 0 {
					b.union(textArea(a.text, displayed(a), ident))
				}
			}
		}
	}
	if bd.Signals != nil {
		for _, s := range bd.Signals.Signals {
			for _, it := range s.Items {
				if wi, ok := it.(*eagle.Wire); ok && wi.Layer == LayerUnrouted {
					continue
				}
				b.union(itemArea(w, it, ident))
			}
		}
	}
	return b
}

// sheetArea is the area of a sheet's drawing.
func (w *world) sheetArea(sr *sheetRef) bbox {
	b := itemsArea(w, plainItems(sr.sh.Plain), ident)
	for _, ir := range w.sheetInstances(sr) {
		ds, _ := ir.part.device()
		for _, g := range gateList(ds) {
			if g.Name == ir.i.Gate {
				if s := findSymbol(ir.part.library(), g.Symbol); s != nil {
					b.union(itemsArea(w, s.Items, placeOf(ir.i.X, ir.i.Y, ir.i.Rot)))
				}
			}
		}
	}
	if sr.sh.Nets != nil {
		for _, n := range sr.sh.Nets.Nets {
			for _, s := range n.Segments {
				b.union(itemsArea(w, s.Items, ident))
			}
		}
	}
	return b
}

// --- used layers ----------------------------------------------------------

// usedLayers are the layers that have objects, including the layers
// Eagle derives from them (origins, pads, stop and cream masks, drills,
// pins).
func (w *world) usedLayers() map[int]bool {
	if w.used != nil {
		return w.used
	}
	u := map[int]bool{}
	w.used = u
	items := func(its []eagle.Elem, x xf) {
		for _, it := range its {
			w.markItem(u, it, x)
		}
	}
	attrs := func(as []*eagle.Attribute) {
		for _, a := range as {
			if a.Layer.Set && a.X.Set {
				u[a.Layer.V] = true
			}
		}
	}
	d := w.d
	if b := d.Board; b != nil {
		items(plainItems(b.Plain), ident)
		if b.Elements != nil {
			for _, e := range b.Elements.Elements {
				x := placeOf(e.X, e.Y, e.Rot)
				u[x.layer(LayerTOrigins)] = true
				if p := findPackage(w.boardLibrary(e.Library, e.LibraryUrn), e.Package); p != nil {
					// Eagle counts a package's layers as drawn and as
					// placed (placeholder texts of smashed elements too).
					for _, it := range p.Items {
						w.markItem(u, it, x)
						w.markItem(u, it, ident)
					}
				}
				attrs(e.Attributes)
			}
		}
		if b.Signals != nil {
			for _, s := range b.Signals.Signals {
				items(s.Items, ident)
			}
		}
	}
	if s := d.Schematic; s != nil {
		sheets := func(ps *eagle.Parts, ss *eagle.Sheets) {
			if ss == nil {
				return
			}
			for _, sh := range ss.Sheets {
				w.markSheet(u, ps, sh)
			}
		}
		sheets(s.Parts, s.Sheets)
		if s.Modules != nil {
			for _, m := range s.Modules.Modules {
				sheets(m.Parts, m.Sheets)
			}
		}
	}
	if l := d.Library; l != nil {
		if l.Packages != nil {
			for _, p := range l.Packages.Packages {
				items(p.Items, ident)
			}
		}
		if l.Symbols != nil {
			for _, s := range l.Symbols.Symbols {
				items(s.Items, ident)
			}
		}
	}
	return u
}

func (w *world) markSheet(u map[int]bool, ps *eagle.Parts, sh *eagle.Sheet) {
	for _, it := range plainItems(sh.Plain) {
		w.markItem(u, it, ident)
	}
	if sh.Instances != nil {
		for _, in := range sh.Instances.Instances {
			p := w.findPart(ps, in.Part)
			if p == nil {
				continue
			}
			r := &partRef{w: w, p: p}
			ds, _ := r.device()
			for _, g := range gateList(ds) {
				if g.Name != in.Gate {
					continue
				}
				if s := findSymbol(r.library(), g.Symbol); s != nil {
					for _, it := range s.Items {
						if t, ok := it.(*eagle.Text); ok && in.Smashed && len(t.Text) > 0 && t.Text[0] == '>' {
							continue
						}
						w.markItem(u, it, ident)
					}
				}
			}
			for _, a := range in.Attributes {
				if a.Layer.Set && a.X.Set && a.Display != "off" {
					u[a.Layer.V] = true
				}
			}
		}
	}
	if sh.Moduleinsts != nil && len(sh.Moduleinsts.Moduleinsts) > 0 {
		u[LayerModules] = true
	}
	segs := func(ss []*eagle.Segment) {
		for _, s := range ss {
			for _, it := range s.Items {
				w.markItem(u, it, ident)
			}
		}
	}
	if sh.Nets != nil {
		for _, n := range sh.Nets.Nets {
			segs(n.Segments)
		}
	}
	if sh.Busses != nil {
		for _, b := range sh.Busses.Buses {
			segs(b.Segments)
		}
	}
}

func (w *world) markItem(u map[int]bool, it eagle.Elem, x xf) {
	switch o := it.(type) {
	case *eagle.Wire:
		u[x.layer(o.Layer)] = true
	case *eagle.Circle:
		u[x.layer(o.Layer)] = true
	case *eagle.Rectangle:
		u[x.layer(o.Layer)] = true
	case *eagle.Polygon:
		u[x.layer(o.Layer)] = true
	case *eagle.Text:
		u[x.layer(o.Layer)] = true
	case *eagle.Frame:
		u[x.layer(o.Layer)] = true
	case *eagle.Dimension:
		u[x.layer(o.Layer)] = true
	case *eagle.Label:
		u[o.Layer] = true
	case *eagle.Probe:
		u[o.Layer] = true
	case *eagle.Spline:
		for _, a := range o.Extra {
			if a.Name == "layer" {
				u[atoi(a.Value)] = true
			}
		}
	case *eagle.Pad:
		u[LayerPads], u[LayerDrills] = true, true
		if o.Stop {
			u[LayerTStop], u[LayerBStop] = true, true
		}
	case *eagle.Smd:
		l := x.layer(o.Layer)
		u[l] = true
		top := l == LayerTop
		if o.Stop {
			u[pick(top, LayerTStop, LayerBStop)] = true
		}
		if o.Cream {
			u[pick(top, LayerTCream, LayerBCream)] = true
		}
	case *eagle.Via:
		u[LayerVias], u[LayerDrills] = true, true
	case *eagle.Hole:
		u[LayerHoles] = true
	case *eagle.Pin:
		u[LayerPins] = true
	}
}

func pick(c bool, a, b int) int {
	if c {
		return a
	}
	return b
}

// --- frame locations ------------------------------------------------------

// frames are the drawing frames of a sheet (its own and those in its
// instances' symbols), or of the board when sr is nil.
func (w *world) frames(sr *sheetRef) []eagle.Frame {
	var out []eagle.Frame
	add := func(items []eagle.Elem, x xf) {
		for _, it := range items {
			if f, ok := it.(*eagle.Frame); ok {
				c := *f
				c.X1, c.Y1 = x.pt(f.X1, f.Y1)
				c.X2, c.Y2 = x.pt(f.X2, f.Y2)
				c.X1, c.X2 = min(c.X1, c.X2), max(c.X1, c.X2)
				c.Y1, c.Y2 = min(c.Y1, c.Y2), max(c.Y1, c.Y2)
				out = append(out, c)
			}
		}
	}
	if sr == nil {
		if w.d.Board != nil {
			add(plainItems(w.d.Board.Plain), ident)
		}
		return out
	}
	add(plainItems(sr.sh.Plain), ident)
	for _, ir := range w.sheetInstances(sr) {
		ds, _ := ir.part.device()
		for _, g := range gateList(ds) {
			if g.Name == ir.i.Gate {
				if s := findSymbol(ir.part.library(), g.Symbol); s != nil {
					add(s.Items, placeOf(ir.i.X, ir.i.Y, ir.i.Rot))
				}
			}
		}
	}
	return out
}

// cell returns the column and row index of a point in a frame (-1 when
// outside).
func cell(f eagle.Frame, x, y eagle.Coord) (int, int) {
	if x < f.X1 || x > f.X2 || y < f.Y1 || y > f.Y2 || f.Columns == 0 || f.Rows == 0 {
		return -1, -1
	}
	nc, nr := abs(f.Columns), abs(f.Rows)
	c := min(int(float64(x-f.X1)*float64(nc)/float64(f.X2-f.X1)), nc-1)
	r := min(int(float64(f.Y2-y)*float64(nr)/float64(f.Y2-f.Y1)), nr-1)
	if f.Columns < 0 {
		c = nc - 1 - c
	}
	if f.Rows < 0 {
		r = nr - 1 - r
	}
	return c, r
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// frameCell is the column (1, 2...) and row (A, B...) of a point, or "?".
func (w *world) frameCell(sr *sheetRef, x, y eagle.Coord) (string, string) {
	for _, f := range w.frames(sr) {
		if c, r := cell(f, x, y); c >= 0 {
			return strconv.Itoa(c + 1), string(rune('A' + r))
		}
	}
	return "?", "?"
}

// netCells are the leftmost and rightmost columns and the top and bottom
// rows a net touches on its sheet ("? ?" without a frame).
func (w *world) netCells(sr *sheetRef, n *eagle.Net) (string, string) {
	if sr == nil {
		return "? ?", "? ?"
	}
	fs := w.frames(sr)
	if len(fs) == 0 {
		return "? ?", "? ?"
	}
	c1, c2, r1, r2 := -1, -1, -1, -1
	for _, s := range n.Segments {
		for _, it := range s.Items {
			var pts [][2]eagle.Coord
			switch o := it.(type) {
			case *eagle.Wire:
				pts = [][2]eagle.Coord{{o.X1, o.Y1}, {o.X2, o.Y2}}
			case *eagle.Label:
				pts = [][2]eagle.Coord{{o.X, o.Y}}
			}
			for _, p := range pts {
				c, r := cell(fs[0], p[0], p[1])
				if c < 0 {
					continue
				}
				if c1 < 0 || c < c1 {
					c1 = c
				}
				if c > c2 {
					c2 = c
				}
				if r1 < 0 || r < r1 {
					r1 = r
				}
				if r > r2 {
					r2 = r
				}
			}
		}
	}
	if c1 < 0 {
		return "? ?", "? ?"
	}
	return strconv.Itoa(c1+1) + " " + strconv.Itoa(c2+1), string(rune('A'+r1)) + " " + string(rune('A'+r2))
}

// BoardArea is a board's area as UL_BOARD.area gives it (Eagle's extent
// of the whole board: texts, origin crosses, everything drawn), in
// internal units; ok is false for an empty board.
func BoardArea(f *eagle.File) (x1, y1, x2, y2 eagle.Coord, ok bool) {
	h := &Host{Kind: "board", Board: f}
	w := h.world(f, "", "board")
	if w == nil || f.Drawing.Board == nil {
		return 0, 0, 0, 0, false
	}
	b := w.boardArea()
	return b.x1, b.y1, b.x2, b.y2, b.set
}
