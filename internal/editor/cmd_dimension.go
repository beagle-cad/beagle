package editor

import (
	"math"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("DIMENSION", func(e *Editor) Command { return &dimensionCmd{} })
}

var dimTypes = []string{"PARALLEL", "HORIZONTAL", "VERTICAL", "RADIUS", "DIAMETER", "ANGLE", "LEADER"}

// dimensionCmd adds dimensions: three clicks (two reference points and
// the alignment point), or a click on a wire, arc, circle or hole followed
// by the alignment point. The dimension type is kept between commands.
type dimensionCmd struct {
	pts   []geom.Pt
	dtype string // for an object picked with the first click
}

func (c *dimensionCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word {
		return false, nil
	}
	k, err := command.Match(t.Text, dimTypes)
	if err != nil {
		return false, nil
	}
	e.Params.DimType = strings.ToLower(k)
	return true, nil
}

func (c *dimensionCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		// Cycle the dimension type.
		cur := 0
		for i, d := range dimTypes {
			if strings.EqualFold(d, e.Params.dimType()) {
				cur = i
			}
		}
		n := len(dimTypes)
		if cl.Shift {
			cur = (cur + n - 1) % n
		} else {
			cur = (cur + 1) % n
		}
		e.Params.DimType = strings.ToLower(dimTypes[cur])
		return nil
	}
	if len(c.pts) == 0 && !cl.Ctrl {
		if a, b, dt, ok := e.dimensionObject(cl.Pos); ok {
			c.pts, c.dtype = []geom.Pt{a, b}, dt
			return nil
		}
	}
	c.pts = append(c.pts, cl.At)
	if len(c.pts) < 3 {
		return nil
	}
	dt := c.dtype
	if dt == "" {
		dt = e.Params.dimType()
	}
	e.Change()
	d := eagle.NewDimension()
	p1, p2, p3 := c.pts[0], c.pts[1], normalizeDim(dt, c.pts[0], c.pts[1], c.pts[2])
	if dt == "angle" {
		p2 = p1.Add(p2.Sub(p1).Scale(p3.Dist(p1) / math.Max(p2.Dist(p1), 1e-12)))
	}
	if dt == "radius" {
		// The radius' end turns towards the alignment point, which goes
		// half way in (clicked inside the circle) or 7.8 mm out.
		r, l := p2.Dist(p1), p3.Dist(p1)
		if r > 0 && l > 0 {
			u := p3.Sub(p1).Scale(1 / l)
			p2 = p1.Add(u.Scale(r))
			if l < r {
				p3 = p1.Add(u.Scale(r / 2))
			} else {
				p3 = p1.Add(u.Scale(r + 7.8))
			}
		}
	}
	d.X1, d.Y1, d.X2, d.Y2, d.X3, d.Y3 = coord(p1.X), coord(p1.Y), coord(p2.X), coord(p2.Y), coord(p3.X), coord(p3.Y)
	d.Textsize = e.Params.TextSize
	d.Textratio = e.Params.Ratio
	d.Layer = e.Layer
	d.Dtype = dt
	d.Unit, d.Precision, d.Visible = e.Params.DimUnit, e.Params.DimPrecision, e.Params.DimShow
	d.Width = e.Params.DimWidth
	d.Extwidth, d.Extlength, d.Extoffset = e.Params.DimExtWidth, e.Params.DimExtLength, e.Params.DimExtOffset
	if items := e.plainItems(); items != nil {
		*items = append(*items, d)
	}
	*c = dimensionCmd{}
	return nil
}

// normalizeDim moves the alignment point as Eagle does: to the middle of
// the reference points along the measured direction.
func normalizeDim(dt string, a, b, p geom.Pt) geom.Pt {
	switch dt {
	case "horizontal":
		return geom.Pt{X: (a.X + b.X) / 2, Y: p.Y}
	case "vertical":
		return geom.Pt{X: p.X, Y: (a.Y + b.Y) / 2}
	case "parallel", "diameter":
		d := b.Sub(a)
		l := d.Len()
		if l == 0 {
			return p
		}
		u := d.Scale(1 / l)
		n := geom.Pt{X: -u.Y, Y: u.X}
		off := p.Sub(a).Dot(n)
		return a.Add(d.Scale(0.5)).Add(n.Scale(off))
	}
	return p
}

// dimensionObject returns the reference points for a dimension of the
// object at p: a straight wire (parallel), an arc (radius), a circle or a
// hole (diameter).
func (e *Editor) dimensionObject(p geom.Pt) (geom.Pt, geom.Pt, string, bool) {
	h, ok := e.Pick(p, func(r Ref) bool {
		switch r.Obj.(type) {
		case *eagle.Wire, *eagle.Circle, *eagle.Hole:
			return true
		}
		return false
	})
	if !ok {
		return geom.Pt{}, geom.Pt{}, "", false
	}
	switch o := h.Obj.(type) {
	case *eagle.Wire:
		a, b := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
		if h.End >= 0 {
			return geom.Pt{}, geom.Pt{}, "", false // at an end: arbitrary dimension
		}
		if o.Curve != 0 {
			arc := geom.ArcFromChord(a, b, o.Curve)
			return arc.C, a, "radius", true
		}
		return a, b, "parallel", true
	case *eagle.Circle:
		c := pt(o.X, o.Y)
		r := o.Radius.MM()
		return geom.Pt{X: c.X - r, Y: c.Y}, geom.Pt{X: c.X + r, Y: c.Y}, "diameter", true
	case *eagle.Hole:
		c := pt(o.X, o.Y)
		r := o.Drill.MM() / 2
		return geom.Pt{X: c.X - r, Y: c.Y}, geom.Pt{X: c.X + r, Y: c.Y}, "diameter", true
	}
	return geom.Pt{}, geom.Pt{}, "", false
}

func (c *dimensionCmd) End(e *Editor) error { *c = dimensionCmd{}; return nil }
func (c *dimensionCmd) Cancel(e *Editor)    { *c = dimensionCmd{} }

func (c *dimensionCmd) Preview(e *Editor, at geom.Pt) Preview {
	pts := append(append([]geom.Pt{}, c.pts...), at)
	if len(pts) < 2 {
		return Preview{}
	}
	return Preview{Lines: [][]geom.Pt{pts}}
}

// dimType returns the dimension type for new dimensions.
func (p *Params) dimType() string {
	if p.DimType == "" {
		return "parallel"
	}
	return p.DimType
}
