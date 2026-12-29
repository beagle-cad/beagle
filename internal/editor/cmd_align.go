package editor

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// ALIGN aligns the selected (grouped) elements, texts, pads, vias and holes
// of a board or package. Eagle chooses the mode in the parameter toolbar
// and takes no command line parameters; Beagle takes the mode as a
// parameter so the toolbar and scripts can drive it:
//
//	ALIGN TOP | BOTTOM | LEFT | RIGHT     align the bounding box edges
//	ALIGN HCENTER | VCENTER               centers on a horizontal (same y) or
//	                                      vertical (same x) line
//	ALIGN HDISTRIBUTE | VDISTRIBUTE       equal spacing (at least 3 objects)
//	ALIGN GRID                            origins to the nearest grid point
//
// A mode given without objects selected applies to the group defined
// next: ALIGN TOP and a right click aligns the group.

func init() {
	register("ALIGN", func(e *Editor) Command { return &alignCmd{} })
}

// AlignModes lists ALIGN's modes in toolbar order.
var AlignModes = []string{"TOP", "BOTTOM", "LEFT", "RIGHT", "HCENTER", "VCENTER", "HDISTRIBUTE", "VDISTRIBUTE", "GRID"}

type alignCmd struct {
	mode string
	// grp defines the group while there is none: Eagle's ALIGN clicked
	// with no group starts a group polygon ("No group defined! Left-click
	// to define group polygon edges ...").
	grp *groupCmd
}

func (c *alignCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word {
		return false, nil
	}
	m, err := command.Match(t.Text, AlignModes)
	if err != nil {
		return false, nil
	}
	c.mode = m
	return true, e.align(m)
}

func (c *alignCmd) Click(e *Editor, cl Click) error {
	if c.grp != nil && len(c.grp.pts) > 0 {
		return c.grp.Click(e, cl)
	}
	if !cl.Right && len(e.Group) == 0 {
		c.grp = &groupCmd{}
		return c.grp.Click(e, cl)
	}
	if cl.Right && c.mode != "" {
		return e.align(c.mode)
	}
	return nil
}

func (c *alignCmd) End(e *Editor) error {
	if c.grp != nil && len(c.grp.pts) > 0 {
		c.grp.End(e)
	}
	c.grp = nil
	return nil
}

func (c *alignCmd) Cancel(e *Editor) { c.grp = nil }

// alignItem is an object ALIGN moves, with its bounding box and origin.
type alignItem struct {
	ref    Ref
	box    geom.Rect
	origin geom.Pt
}

// alignItems returns the selected objects ALIGN applies to.
func (e *Editor) alignItems() []alignItem {
	var out []alignItem
	seen := map[any]bool{}
	for _, g := range e.Group {
		if seen[g.Obj] {
			continue
		}
		seen[g.Obj] = true
		var box geom.Rect
		var o geom.Pt
		switch x := g.Obj.(type) {
		case *eagle.Element:
			o = pt(x.X, x.Y)
			pb := geom.Rect{Min: geom.Pt{X: -1.27, Y: -1.27}, Max: geom.Pt{X: 1.27, Y: 1.27}}
			if pkg := e.elementPackage(x); pkg != nil {
				pb = packageBounds(pkg)
			}
			box = xformRect(geom.Placement(o.X, o.Y, x.Rot.Mirror, x.Rot.Angle), pb)
		case *eagle.Text:
			o = pt(x.X, x.Y)
			_, c := scene.TextStrokes(scene.TextSpec{
				Value: x.Text, Font: x.Font, Size: x.Size.MM(), Ratio: x.Ratio,
				Distance: x.Distance, Align: x.Align, Spin: x.Rot.Spin,
				Place: geom.Placement(o.X, o.Y, x.Rot.Mirror, x.Rot.Angle),
			})
			box = geom.EmptyRect()
			for _, p := range c {
				box = box.Extend(p)
			}
		case *eagle.Pad:
			o = pt(x.X, x.Y)
			box = squareAround(o, math.Max(x.Diameter.MM(), x.Drill.MM()*1.5))
		case *eagle.Via:
			o = pt(x.X, x.Y)
			box = squareAround(o, math.Max(x.Diameter.MM(), x.Drill.MM()*1.5))
		case *eagle.Hole:
			o = pt(x.X, x.Y)
			box = squareAround(o, x.Drill.MM())
		default:
			continue
		}
		out = append(out, alignItem{ref: g.Ref, box: box, origin: o})
	}
	return out
}

func squareAround(c geom.Pt, d float64) geom.Rect {
	return geom.Rect{Min: geom.Pt{X: c.X - d/2, Y: c.Y - d/2}, Max: geom.Pt{X: c.X + d/2, Y: c.Y + d/2}}
}

func xformRect(t geom.Xform, r geom.Rect) geom.Rect {
	out := geom.EmptyRect()
	for _, p := range []geom.Pt{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}} {
		out = out.Extend(t.Apply(p))
	}
	return out
}

// align applies an ALIGN mode to the selected objects.
func (e *Editor) align(mode string) error {
	if e.Kind != Board && !(e.Kind == Library && e.LibKind == "package") {
		return errors.New("ALIGN: only in a board or package")
	}
	items := e.alignItems()
	if len(items) == 0 {
		return nil // nothing applicable selected
	}
	if (mode == "HDISTRIBUTE" || mode == "VDISTRIBUTE") && len(items) < 3 {
		return fmt.Errorf("ALIGN: distributing needs at least three objects")
	}
	all := geom.EmptyRect()
	for _, it := range items {
		all = all.Union(it.box)
	}
	center := func(r geom.Rect) geom.Pt { return r.Min.Add(r.Max).Scale(0.5) }
	moves := make([]geom.Pt, len(items))
	switch mode {
	case "TOP":
		for i, it := range items {
			moves[i].Y = all.Max.Y - it.box.Max.Y
		}
	case "BOTTOM":
		for i, it := range items {
			moves[i].Y = all.Min.Y - it.box.Min.Y
		}
	case "LEFT":
		for i, it := range items {
			moves[i].X = all.Min.X - it.box.Min.X
		}
	case "RIGHT":
		for i, it := range items {
			moves[i].X = all.Max.X - it.box.Max.X
		}
	case "HCENTER":
		for i, it := range items {
			moves[i].Y = center(all).Y - center(it.box).Y
		}
	case "VCENTER":
		for i, it := range items {
			moves[i].X = center(all).X - center(it.box).X
		}
	case "HDISTRIBUTE", "VDISTRIBUTE":
		h := mode == "HDISTRIBUTE"
		lo := func(r geom.Rect) float64 { return pick(h, r.Min.X, r.Min.Y) }
		hi := func(r geom.Rect) float64 { return pick(h, r.Max.X, r.Max.Y) }
		order := make([]int, len(items))
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(a, b int) bool {
			return lo(items[order[a]].box)+hi(items[order[a]].box) < lo(items[order[b]].box)+hi(items[order[b]].box)
		})
		first, last := items[order[0]].box, items[order[len(order)-1]].box
		size := 0.0
		for _, it := range items {
			size += hi(it.box) - lo(it.box)
		}
		gap := (hi(last) - lo(first) - size) / float64(len(items)-1)
		pos := lo(first)
		for _, i := range order {
			d := pos - lo(items[i].box)
			if h {
				moves[i].X = d
			} else {
				moves[i].Y = d
			}
			pos += hi(items[i].box) - lo(items[i].box) + gap
		}
	case "GRID":
		for i, it := range items {
			moves[i] = e.Snap(it.origin, false).Sub(it.origin)
		}
	}
	changed := false
	for _, m := range moves {
		changed = changed || math.Abs(m.X) > 1e-9 || math.Abs(m.Y) > 1e-9
	}
	if !changed {
		return nil
	}
	e.Change()
	e.ratsDirty = e.Kind == Board
	before := e.wireEnds()
	for i, it := range items {
		if m := moves[i]; math.Abs(m.X) > 1e-9 || math.Abs(m.Y) > 1e-9 {
			e.transformRef(it.ref, geom.Translate(m.X, m.Y))
		}
	}
	e.optimizeMoved(before)
	return nil
}

func pick(h bool, x, y float64) float64 {
	if h {
		return x
	}
	return y
}
