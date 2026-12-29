package editor

import (
	"math"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// Preview is the rubber-band feedback of the active command for the
// current cursor position, drawn by the GUI on top of the drawing.
type Preview struct {
	// Lines are polylines in world coordinates.
	Lines [][]geom.Pt
	// Objects are drawing objects attached to the cursor; the GUI draws
	// their outlines transformed by Xform.
	Objects []any
	Xform   geom.Xform
	// Width and Layer make Lines a wire being routed (ROUTE): the GUI
	// draws it at its width on that layer.
	Width float64
	Layer int
}

// Previewer is implemented by commands that show feedback while waiting
// for the next click.
type Previewer interface {
	Preview(e *Editor, at geom.Pt) Preview
}

// Preview returns the active command's feedback for a cursor position
// (already snapped by the caller).
func (e *Editor) Preview(at geom.Pt) Preview {
	if p, ok := e.active.(Previewer); ok {
		return p.Preview(e, at)
	}
	return Preview{}
}

// Rev changes whenever the drawing or the edited context changes; the GUI
// rebuilds its scene when it does.
func (e *Editor) Rev() int { return e.rev }

func (c *wireCmd) Preview(e *Editor, at geom.Pt) Preview {
	if !c.have {
		return Preview{}
	}
	return Preview{Lines: [][]geom.Pt{stepPts(c.last, e.chainPath(c.last, at))}}
}

func (c *rectCmd) Preview(e *Editor, at geom.Pt) Preview {
	if !c.have {
		return Preview{}
	}
	a := c.first
	return Preview{Lines: [][]geom.Pt{{a, {X: at.X, Y: a.Y}, at, {X: a.X, Y: at.Y}, a}}}
}

func (c *circleCmd) Preview(e *Editor, at geom.Pt) Preview {
	if !c.have {
		return Preview{}
	}
	return Preview{Lines: [][]geom.Pt{circlePts(c.center, c.center.Dist(at))}}
}

func circlePts(c geom.Pt, r float64) []geom.Pt {
	var pts []geom.Pt
	for i := 0; i <= 64; i++ {
		a := float64(i) / 64 * 2 * math.Pi
		pts = append(pts, geom.Pt{X: c.X + r*math.Cos(a), Y: c.Y + r*math.Sin(a)})
	}
	return pts
}

func (c *arcCmd) Preview(e *Editor, at geom.Pt) Preview {
	switch len(c.pts) {
	case 1:
		return Preview{Lines: [][]geom.Pt{{c.pts[0], at}}}
	case 2:
		center := geom.Pt{X: (c.pts[0].X + c.pts[1].X) / 2, Y: (c.pts[0].Y + c.pts[1].Y) / 2}
		return Preview{Lines: [][]geom.Pt{circlePts(center, center.Dist(c.pts[0])), {center, at}}}
	}
	return Preview{}
}

func (c *polygonCmd) Preview(e *Editor, at geom.Pt) Preview {
	if len(c.pts) == 0 {
		return Preview{}
	}
	pts := append([]geom.Pt{}, c.pts...)
	last := pts[len(pts)-1]
	pts = append(pts, stepPts(last, e.bendPath(last, at))[1:]...)
	pts = append(pts, c.pts[0])
	return Preview{Lines: [][]geom.Pt{pts}}
}

func (c *groupCmd) Preview(e *Editor, at geom.Pt) Preview {
	if len(c.pts) == 0 || c.closed {
		return Preview{}
	}
	pts := append(append([]geom.Pt{}, c.pts...), at, c.pts[0])
	return Preview{Lines: [][]geom.Pt{pts}}
}

func (c *moveCmd) Preview(e *Editor, at geom.Pt) Preview {
	if c.live != nil {
		return Preview{} // the object itself is shown moved
	}
	d := at.Sub(c.grab)
	t := geom.Translate(d.X, d.Y)
	if c.group {
		var objs []any
		for _, g := range e.Group {
			objs = append(objs, g.Obj)
		}
		return Preview{Objects: objs, Xform: t}
	}
	if c.sel == nil {
		return Preview{}
	}
	if w, ok := c.sel.Obj.(*eagle.Wire); ok && c.sel.End >= 0 {
		// Dragging one end: show the wire from its fixed end.
		fixed := pt(w.X1, w.Y1)
		moving := pt(w.X2, w.Y2)
		if c.sel.End == 0 {
			fixed, moving = moving, fixed
		}
		return Preview{Lines: [][]geom.Pt{{fixed, moving.Add(d)}}}
	}
	return Preview{Objects: []any{c.sel.Obj}, Xform: t}
}

func (c *copyCmd) Preview(e *Editor, at geom.Pt) Preview {
	if c.clip != nil {
		return clipPreview(c.clip, at)
	}
	if c.sel == nil {
		return Preview{}
	}
	d := at.Sub(c.grab)
	return Preview{Objects: []any{c.sel.Obj}, Xform: geom.Translate(d.X, d.Y)}
}

func (c *pasteCmd) Preview(e *Editor, at geom.Pt) Preview {
	if clipboard == nil {
		return Preview{}
	}
	return clipPreview(clipboard, at)
}

// clipPreview outlines the paste buffer's plain wires and the box around
// its contents at the cursor.
func clipPreview(cd *clipData, at geom.Pt) Preview {
	d := at.Sub(cd.ref)
	var p Preview
	lo, hi := geom.Pt{X: math.Inf(1), Y: math.Inf(1)}, geom.Pt{X: math.Inf(-1), Y: math.Inf(-1)}
	add := func(q geom.Pt) {
		q = q.Add(d)
		lo.X, lo.Y = math.Min(lo.X, q.X), math.Min(lo.Y, q.Y)
		hi.X, hi.Y = math.Max(hi.X, q.X), math.Max(hi.Y, q.Y)
	}
	wire := func(w *eagle.Wire) {
		a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		add(a)
		add(b)
		p.Lines = append(p.Lines, []geom.Pt{a.Add(d), b.Add(d)})
	}
	for _, o := range cd.plain {
		if w, ok := o.(*eagle.Wire); ok {
			wire(w)
		} else {
			add(refOrigin(Ref{Obj: o}))
		}
	}
	for _, n := range cd.nets {
		for _, s := range n.Segments {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok {
					wire(w)
				}
			}
		}
	}
	for _, s := range cd.signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok {
				wire(w)
			}
		}
	}
	for _, in := range cd.instances {
		add(pt(in.X, in.Y))
	}
	for _, el := range cd.elements {
		add(pt(el.X, el.Y))
	}
	if !math.IsInf(lo.X, 1) {
		p.Lines = append(p.Lines, []geom.Pt{lo, {X: hi.X, Y: lo.Y}, hi, {X: lo.X, Y: hi.Y}, lo})
	}
	return p
}

// middleClicker is implemented by commands with a center-button action.
type middleClicker interface {
	Middle(e *Editor) error
}

// layerCommands change the active layer with the center mouse button.
var layerCommands = map[string]bool{"LINE": true, "WIRE": true, "ARC": true, "CIRCLE": true, "ROUTE": true,
	"RECT": true, "POLYGON": true, "TEXT": true, "ROUTEMULTI": true, "ROUTEDIFF": true}

// MiddleClick handles the center mouse button: commands that place objects
// mirror the attached object; drawing commands report that the GUI should
// offer the layer menu.
func (e *Editor) MiddleClick() (layerMenu bool, err error) {
	e.settle()
	defer e.endOp()
	if m, ok := e.active.(middleClicker); ok {
		return false, m.Middle(e)
	}
	return layerCommands[e.activeName], nil
}

// Middle mirrors the attached object or group about the grab point.
func (c *moveCmd) Middle(e *Editor) error {
	c.settle(e)
	if c.sel == nil && !c.group {
		return nil
	}
	e.Change()
	if c.group {
		e.moveGroup(mirrorAbout(c.grab.X))
		return nil
	}
	e.mirrorRef(c.sel.Ref, c.grab)
	return nil
}

// Middle mirrors the buffer being copied.
func (c *copyCmd) Middle(e *Editor) error {
	if c.clip != nil {
		c.rot.Mirror = !c.rot.Mirror
	}
	return nil
}

// Middle mirrors the paste buffer.
func (c *pasteCmd) Middle(e *Editor) error {
	c.rot.Mirror = !c.rot.Mirror
	return nil
}

// GroupObject makes a picked object the group (for context menu entries
// that act on the selected object).
func (e *Editor) GroupObject(h Hit) {
	e.Group = []groupItem{{Ref: h.Ref, end0: true, end1: true}}
	e.rev++
}
