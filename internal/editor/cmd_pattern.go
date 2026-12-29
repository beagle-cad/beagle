package editor

import (
	"errors"
	"math"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("PATTERN", func(e *Editor) Command { return &patternCmd{} })
}

// patternCmd places copies of an object in a row or on a circle:
//
//	PATTERN LINEAR count dx unit dy unit (object) (first)
//	PATTERN CIRCULAR count degree [ROTATE] (object) (center) (first)
//
// The object is grabbed at the clicked point snapped to the grid; the
// first copy is placed there by the last click, the others follow at the
// spacing (linear) or turned clockwise by degree about the center
// (circular). With ROTATE, each copy is also turned to face away from
// the center.
type patternCmd struct {
	circular bool
	rotate   bool
	nums     []float64
	units    []string

	sel    *Hit
	ref    geom.Pt
	center *geom.Pt
}

func (c *patternCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word {
		return false, nil
	}
	w := upper(t.Text)
	switch {
	case w == "LINEAR":
		c.circular, c.nums, c.units = false, nil, nil
		return true, nil
	case w == "CIRCULAR":
		c.circular, c.nums, c.units = true, nil, nil
		return true, nil
	case w == "ROTATE":
		c.rotate = true
		return true, nil
	case command.IsNumber(t.Text):
		n, err := command.ParseNumber(t.Text)
		if err != nil {
			return false, err
		}
		c.nums = append(c.nums, n.Value)
		c.units = append(c.units, n.Unit)
		return true, nil
	case len(c.nums) > 0 && (w == "MM" || w == "MIL" || w == "INCH" || w == "IN" || w == "MIC"):
		c.units[len(c.units)-1] = w
		return true, nil
	}
	return false, nil
}

// num returns the i-th number parameter (0 if missing).
func (c *patternCmd) num(i int) float64 {
	if i < len(c.nums) {
		return c.nums[i]
	}
	return 0
}

// spacing returns the i-th number as a whole length in its unit (Eagle
// takes whole numbers) in millimeters.
func (c *patternCmd) spacing(e *Editor, i int) float64 {
	u := e.Unit()
	if i < len(c.units) && c.units[i] != "" {
		u = c.units[i]
	}
	return math.Trunc(c.num(i)) * command.UnitMM(u)
}

func (c *patternCmd) Click(e *Editor, cl Click) error {
	if c.sel == nil {
		if len(c.nums) == 0 {
			return errors.New("PATTERN: LINEAR or CIRCULAR parameters missing")
		}
		h, ok := e.selectAt(cl)
		if !ok {
			return nil
		}
		if _, ok := h.Obj.(*eagle.Attribute); ok {
			return nil
		}
		c.sel, c.ref = &h, e.Snap(cl.At, false)
		return nil
	}
	if c.circular && c.center == nil {
		p := cl.At
		c.center = &p
		return nil
	}
	sel, ref, center := c.sel, c.ref, c.center
	c.sel, c.center = nil, nil
	n := int(c.num(0))
	if n <= 0 {
		return nil
	}
	e.Change()
	units := func(p geom.Pt) [2]float64 { return [2]float64{float64(coord(p.X)), float64(coord(p.Y))} }
	r, first := units(ref), units(cl.At)
	for k := 0; k < n; k++ {
		pos, theta := first, 0.0
		if c.circular {
			// Positions and angles are computed in internal units, with the
			// position truncated before the copy's angle is taken from it.
			ctr := units(*center)
			s, co := math.Sincos(-float64(k) * c.num(1) * (math.Pi / 180))
			dx, dy := first[0]-ctr[0], first[1]-ctr[1]
			pos = [2]float64{math.Trunc(ctr[0] + dx*co - dy*s), math.Trunc(ctr[1] + dx*s + dy*co)}
			if c.rotate {
				a := 180 + math.Atan2(pos[1]-ctr[1], pos[0]-ctr[0])*180/math.Pi
				theta = geom.NormDeg(math.Trunc(a*10) / 10)
			}
		} else {
			pos[0] += float64(coord(float64(k) * c.spacing(e, 1)))
			pos[1] += float64(coord(float64(k) * c.spacing(e, 2)))
		}
		if err := e.patternCopy(sel.Ref, patternMap{refMM: ref, ref: r, pos: pos, theta: theta}); err != nil {
			return err
		}
	}
	return nil
}

func (c *patternCmd) End(e *Editor) error { c.sel, c.center = nil, nil; return nil }
func (c *patternCmd) Cancel(e *Editor)    { c.sel, c.center = nil, nil }
func (c *patternCmd) busy() bool          { return c.sel != nil }

// patternMap places a copy: points are turned by theta about ref, then
// moved from ref to pos (both in internal units), and truncated toward
// zero to whole units.
type patternMap struct {
	refMM    geom.Pt
	ref, pos [2]float64
	theta    float64
}

func (m patternMap) point(x, y *eagle.Coord) {
	s, c := geom.SinCosDeg(m.theta)
	dx, dy := float64(*x)-m.ref[0], float64(*y)-m.ref[1]
	*x, *y = eagle.Coord(math.Trunc(m.pos[0]+dx*c-dy*s)), eagle.Coord(math.Trunc(m.pos[1]+dx*s+dy*c))
}

func (m patternMap) rot(r eagle.Rotation) eagle.Rotation {
	if r.Mirror {
		r.Angle = geom.NormDeg(r.Angle - m.theta)
	} else {
		r.Angle = geom.NormDeg(r.Angle + m.theta)
	}
	return r
}

// apply places one object.
func (m patternMap) apply(obj any) {
	switch o := obj.(type) {
	case *eagle.Wire:
		m.point(&o.X1, &o.Y1)
		m.point(&o.X2, &o.Y2)
	case *eagle.Text:
		m.point(&o.X, &o.Y)
		o.Rot = m.rot(o.Rot)
	case *eagle.Circle:
		m.point(&o.X, &o.Y)
	case *eagle.Rectangle:
		cx, cy := (o.X1+o.X2)/2, (o.Y1+o.Y2)/2
		hw, hh := (o.X2-o.X1)/2, (o.Y2-o.Y1)/2
		m.point(&cx, &cy)
		o.X1, o.Y1, o.X2, o.Y2 = cx-hw, cy-hh, cx+hw, cy+hh
		o.Rot = m.rot(o.Rot)
	case *eagle.Polygon:
		for _, v := range o.Vertexes {
			m.point(&v.X, &v.Y)
		}
	case *eagle.Frame:
		m.point(&o.X1, &o.Y1)
		m.point(&o.X2, &o.Y2)
	case *eagle.Hole:
		m.point(&o.X, &o.Y)
	case *eagle.Via:
		m.point(&o.X, &o.Y)
	case *eagle.Junction:
		m.point(&o.X, &o.Y)
	case *eagle.Label:
		m.point(&o.X, &o.Y)
		o.Rot = m.rot(o.Rot)
	case *eagle.Pad:
		m.point(&o.X, &o.Y)
		o.Rot = m.rot(o.Rot)
	case *eagle.Smd:
		m.point(&o.X, &o.Y)
		o.Rot = m.rot(o.Rot)
	case *eagle.Pin:
		m.point(&o.X, &o.Y)
		o.Rot = m.rot(o.Rot)
	case *eagle.Dimension:
		m.point(&o.X1, &o.Y1)
		m.point(&o.X2, &o.Y2)
		m.point(&o.X3, &o.Y3)
	case *eagle.Spline:
		for _, v := range o.Vertexes {
			m.point(&v.X, &v.Y)
		}
	case *eagle.Element:
		m.point(&o.X, &o.Y)
		o.Rot = m.rot(o.Rot)
		for _, a := range o.Attributes {
			m.apply(a)
		}
	case *eagle.Instance:
		m.point(&o.X, &o.Y)
		o.Rot = m.rot(o.Rot)
		for _, a := range o.Attributes {
			m.apply(a)
		}
	case *eagle.Attribute:
		if o.X.Set {
			x, y := o.X.V, o.Y.Or(0)
			m.point(&x, &y)
			o.X, o.Y = eagle.Some(x), eagle.Some(y)
		}
		o.Rot = m.rot(o.Rot)
	}
}

// patternCopy adds one copy of the object r. Parts get new names as with
// PASTE; wires of nets and signals stay in their net (as a new segment)
// or signal.
func (e *Editor) patternCopy(r Ref, m patternMap) error {
	switch r.Obj.(type) {
	case *eagle.Element, *eagle.Instance:
		cd := e.collect([]groupItem{{Ref: r}}, m.refMM)
		for _, o := range cd.plain {
			m.apply(o)
		}
		for _, in := range cd.instances {
			m.apply(in)
		}
		for _, el := range cd.elements {
			m.apply(el)
		}
		for _, n := range cd.nets {
			for _, s := range n.Segments {
				for _, it := range s.Items {
					m.apply(it)
				}
			}
		}
		for _, s := range cd.signals {
			for _, it := range s.Items {
				m.apply(it)
			}
		}
		// The objects are in place: paste without moving them.
		return e.paste(cd, cd.ref, eagle.Rotation{})
	}
	dup := eagle.Clone(r.Obj.(eagle.Elem))
	switch o := dup.(type) {
	case *eagle.Pad:
		o.Name = e.freeContactName(o.Name)
	case *eagle.Smd:
		o.Name = e.freeContactName(o.Name)
	case *eagle.Pin:
		o.Name = e.freeContactName(o.Name)
	}
	m.apply(dup)
	switch {
	case r.Seg != nil:
		s := eagle.NewSegment()
		s.Items = []eagle.Elem{dup}
		switch o := r.Owner.(type) {
		case *eagle.Net:
			o.Segments = append(o.Segments, s)
		case *eagle.Bus:
			o.Segments = append(o.Segments, s)
		}
	case r.Items != nil:
		*r.Items = append(*r.Items, dup)
		if _, ok := r.Owner.(*eagle.Signal); ok {
			e.ratsDirty = true
		}
	default:
		return errors.New("PATTERN: this object cannot be copied")
	}
	return nil
}
