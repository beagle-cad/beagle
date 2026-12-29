package editor

import (
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// hoverer is implemented by commands that follow the mouse between clicks.
type hoverer interface {
	Hover(e *Editor, cl Click)
}

// settler is implemented by commands that show a temporary drawing while
// the mouse moves; settle puts the real drawing back.
type settler interface {
	settle(e *Editor)
}

// Hover tells the active command where the mouse is (GUI only). MOVE uses
// it to move the attached object live, with its wires following, as Eagle
// does.
func (e *Editor) Hover(at geom.Pt, alt bool) {
	if e.active == nil && e.promptCleared && !at.Eq(e.hoverAt, 1e-9) {
		// With no command, the mouse moving brings the idle prompt back
		// after an error or a finished FRAME (Eagle).
		e.promptCleared = false
	}
	e.hoverAt = at
	if h, ok := e.active.(hoverer); ok {
		h.Hover(e, Click{At: e.Snap(at, alt), Pos: at, Alt: alt})
	}
}

// settle puts back the real drawing before anything else uses it.
func (e *Editor) settle() {
	if s, ok := e.active.(settler); ok {
		s.settle(e)
	}
}

// Hover shows the attached object (or group) at the cursor: a copy of the
// drawing is made and the move applied to it, so connected wires stretch
// exactly as they will on the drop. The real drawing comes back before
// every click and command.
func (c *moveCmd) Hover(e *Editor, cl Click) {
	if c.sel == nil && !c.group {
		c.settle(e)
		return
	}
	if e.hier.module != "" {
		return // module views swap drawings themselves; MOVE shows outlines
	}
	if c.live != nil && e.File == c.live && cl.At.Eq(c.liveAt, 1e-9) {
		return
	}
	c.settle(e)
	base, baseGroup := e.File, e.Group
	f, m := cloneFile(base)
	e.File, e.Group = f, m.group(baseGroup)
	d := cl.At.Sub(c.grab)
	t := geom.Translate(d.X, d.Y)
	e.previewing = true
	if c.group {
		e.moveGroup(t)
	} else {
		h := *c.sel
		h.Ref = m.ref(h.Ref)
		c.apply(e, h, cl.At)
	}
	e.previewing = false
	c.base, c.baseGroup, c.live, c.liveAt = base, baseGroup, f, cl.At
	e.rev++
}

func (c *moveCmd) settle(e *Editor) {
	if c.live == nil {
		return
	}
	if e.File == c.live {
		e.File, e.Group = c.base, c.baseGroup
		e.rev++
	}
	c.live, c.base, c.baseGroup = nil, nil, nil
}

// liveState is the temporary drawing of a live MOVE.
type liveState struct {
	base, live *eagle.File
	baseGroup  []groupItem
	liveAt     geom.Pt
}

// dragger is implemented by commands that handle a mouse drag: the button
// was pressed at from (already delivered as a click) and released at to.
type dragger interface {
	Drag(e *Editor, from, to Click) error
}

// rectDragger reports whether a left drag draws a rectangle (GROUP).
type rectDragger interface {
	dragsRect() bool
}

// attacher reports an object or group attached to the cursor.
type attacher interface {
	attached() bool
}

// MouseDrag feeds the release of a mouse drag that started at from (the
// press itself went to MouseClick).
func (e *Editor) MouseDrag(from, to geom.Pt, right, alt, ctrl, shift bool) error {
	e.settle()
	defer e.endOp()
	d, ok := e.active.(dragger)
	if !ok {
		return nil
	}
	mk := func(p geom.Pt) Click {
		return Click{At: e.Snap(p, alt), Pos: p, Right: right, Alt: alt, Ctrl: ctrl, Shift: shift}
	}
	return d.Drag(e, mk(from), mk(to))
}

// DragsRect reports whether a left drag draws a rectangle for the active
// command, which the GUI shows while dragging.
func (e *Editor) DragsRect() bool {
	r, ok := e.active.(rectDragger)
	return ok && r.dragsRect()
}

// Attached reports whether the active command is in the middle of an
// operation (an object attached to the cursor, a wire being drawn); the
// right button then belongs to the command rather than the context menu.
func (e *Editor) Attached() bool {
	if a, ok := e.active.(attacher); ok && a.attached() {
		return true
	}
	b, ok := e.active.(busier)
	return ok && b.busy()
}

// groupCommands can be applied to the group with ctrl+right click; a plain
// right click on an object opens its context menu, with an entry for the
// group (Eagle's "If a command can select a group ...").
var groupCommands = map[string]bool{"MOVE": true, "COPY": true, "CHANGE": true, "DELETE": true,
	"MIRROR": true, "ROTATE": true, "RIPUP": true, "SMASH": true, "OPTIMIZE": true, "CUT": true,
	"LOCK": true, "PAINTROLLER": true, "ALIGN": true}

// GroupCommand reports whether the active command applies to groups.
func (e *Editor) GroupCommand() bool { return groupCommands[e.activeName] }

// ActiveName is the active command's name.
func (e *Editor) ActiveName() string { return e.activeName }

// Drag drops an object picked by the press of a click&drag ("Left&Drag
// immediately moves the object", "Ctrl+Right&Drag immediately moves the
// group").
func (c *moveCmd) Drag(e *Editor, from, to Click) error {
	if !c.justGrabbed {
		return nil
	}
	to.Right = false // a right click would rotate
	return c.Click(e, to)
}

func (c *moveCmd) attached() bool { return c.sel != nil || c.group }

// Drag makes the group from the rectangle of a left drag; Shift adds it to
// the group.
func (c *groupCmd) Drag(e *Editor, from, to Click) error {
	if from.Right || c.toggled {
		return nil
	}
	if len(c.pts) > 1 {
		// Dragging while drawing a polygon places the next corner.
		c.pts = append(c.pts, to.At)
		return nil
	}
	c.pts = nil
	a, b := from.Pos, to.Pos
	e.groupPolygon([]geom.Pt{a, {X: b.X, Y: a.Y}, b, {X: a.X, Y: b.Y}}, from.Shift)
	c.closed = true
	e.rev++
	return nil
}

func (c *groupCmd) dragsRect() bool { return len(c.pts) <= 1 }

func (c *groupCmd) attached() bool { return len(c.pts) > 0 }

// toggle adds the object at the click to the group or takes it out
// (Ctrl+Left); with Shift the higher level object (the whole net segment,
// signal or part) is toggled.
func (c *groupCmd) toggle(e *Editor, cl Click) {
	h, ok := e.selectAt(cl)
	if !ok {
		return
	}
	refs := []Ref{h.Ref}
	if cl.Shift {
		refs = nil
		e.eachObject(func(r Ref) {
			switch {
			case h.Seg != nil && r.Seg == h.Seg,
				h.Seg == nil && h.Owner != nil && r.Owner == h.Owner,
				r.Obj == h.Owner:
				refs = append(refs, r)
			}
		})
		if len(refs) == 0 {
			refs = []Ref{h.Ref}
		}
	}
	in := map[any]int{}
	for i, g := range e.Group {
		in[g.Obj] = i
	}
	if _, member := in[h.Obj]; member {
		drop := map[any]bool{}
		for _, r := range refs {
			drop[r.Obj] = true
		}
		g := e.Group[:0]
		for _, x := range e.Group {
			if !drop[x.Obj] {
				g = append(g, x)
			}
		}
		e.Group = g
	} else {
		for _, r := range refs {
			if _, member := in[r.Obj]; !member {
				e.Group = append(e.Group, groupItem{Ref: r, end0: true, end1: true})
			}
		}
	}
	e.rev++
}

// Hover shows the device (or footprint) being added at the cursor, as
// Eagle does: a copy of the drawing gets the part placed there.
func (c *addCmd) Hover(e *Editor, cl Click) {
	if c.dev == nil && c.pkg == nil || e.hier.module != "" {
		c.settle(e)
		return
	}
	if c.live != nil && e.File == c.live && cl.At.Eq(c.liveAt, 1e-9) && c.liveRot == c.rot {
		return
	}
	c.settle(e)
	base, baseGroup := e.File, e.Group
	f, _ := cloneFile(base)
	e.File = f
	var err error
	if c.pkg != nil {
		e.addElement(c.pkgLib, c.pkg, c.name, c.rot, cl.At)
	} else {
		err = e.addGate(*c.dev, c.name, c.gate, c.rot, cl.At)
	}
	if err != nil {
		e.File = base
		return
	}
	c.base, c.baseGroup, c.live, c.liveAt, c.liveRot = base, baseGroup, f, cl.At, c.rot
	e.rev++
}

func (c *addCmd) settle(e *Editor) {
	if c.live == nil {
		return
	}
	if e.File == c.live {
		e.File, e.Group = c.base, c.baseGroup
		e.rev++
	}
	c.live, c.base, c.baseGroup = nil, nil, nil
}
