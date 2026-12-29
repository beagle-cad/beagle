package editor

import (
	"errors"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("SPLINE", func(e *Editor) Command { return &splineCmd{} })
}

// splineCmd draws cubic Bézier curves on the Dimension layer of a board.
// The clicks are the start point, up to two points the curve passes
// through and the end point; clicking the last point again ends a curve
// with fewer points.
type splineCmd struct {
	pts []geom.Pt
}

func (c *splineCmd) Param(e *Editor, t command.Token) (bool, error) {
	if w, ok := e.numberParam(t); ok {
		e.Params.Width = w
		return true, nil
	}
	return false, nil
}

func (c *splineCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Board {
		return errors.New("SPLINE: the Spline command can only be used in a board")
	}
	n := len(c.pts)
	if n > 0 && cl.At.Eq(c.pts[n-1], 1e-9) {
		if n >= 2 {
			c.finish(e)
		}
		return nil
	}
	c.pts = append(c.pts, cl.At)
	if len(c.pts) == 4 {
		c.finish(e)
	}
	return nil
}

// finish adds the spline for the collected points and starts a new one.
func (c *splineCmd) finish(e *Editor) {
	pts := c.pts
	c.pts = nil
	e.Change()
	if items := e.plainItems(); items != nil {
		*items = append(*items, newSpline(splineControls(pts), e.Params.Width))
	}
}

// newSpline returns a spline on the Dimension layer with the given
// control points.
func newSpline(ctl [4][2]int64, width eagle.Coord) *eagle.Spline {
	s := eagle.NewSpline()
	s.Width = width
	// Eagle writes these two attributes, which the DTD does not declare.
	s.Extra = []eagle.Attr{{Name: "layer", Value: "20"}, {Name: "locked", Value: "no"}}
	for _, p := range ctl {
		v := eagle.NewVertex()
		v.X, v.Y = eagle.Coord(p[0]), eagle.Coord(p[1])
		s.Vertexes = append(s.Vertexes, v)
	}
	return s
}

// splineControls converts 2 to 4 clicked points to the control points of
// a cubic Bézier curve, in internal units. The inner clicks are points on
// the curve: with four clicks at t = 1/3 and 2/3, with three the middle
// of a quadratic curve; two clicks give a straight line. Eagle truncates
// the results toward zero.
func splineControls(pts []geom.Pt) [4][2]int64 {
	u := make([][2]int64, len(pts))
	for i, p := range pts {
		u[i] = [2]int64{int64(coord(p.X)), int64(coord(p.Y))}
	}
	var out [4][2]int64
	p0, p3 := u[0], u[len(u)-1]
	out[0], out[3] = p0, p3
	for k := 0; k < 2; k++ {
		switch len(u) {
		case 2:
			out[1][k] = (2*p0[k] + p3[k]) / 3
			out[2][k] = (p0[k] + 2*p3[k]) / 3
		case 3:
			q := u[1][k]
			out[1][k] = (4*q - p3[k]) / 3
			out[2][k] = (4*q - p0[k]) / 3
		default:
			q1, q2 := u[1][k], u[2][k]
			out[1][k] = (18*q1 - 9*q2 - 5*p0[k] + 2*p3[k]) / 6
			out[2][k] = (18*q2 - 9*q1 + 2*p0[k] - 5*p3[k]) / 6
		}
	}
	return out
}

func (c *splineCmd) End(e *Editor) error { c.pts = nil; return nil }
func (c *splineCmd) Cancel(e *Editor)    { c.pts = nil }
func (c *splineCmd) busy() bool          { return len(c.pts) > 0 }
