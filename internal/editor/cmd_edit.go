package editor

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

func init() {
	register("MOVE", func(e *Editor) Command { return &moveCmd{} })
	register("ROTATE", func(e *Editor) Command { return &rotateCmd{rot: eagle.Rotation{Angle: 90}} })
	register("MIRROR", func(e *Editor) Command { return &mirrorCmd{} })
	register("DELETE", func(e *Editor) Command { return &deleteCmd{} })
	register("GROUP", func(e *Editor) Command { return &groupCmd{} })
	register("COPY", func(e *Editor) Command { return &copyCmd{} })
}

// groupItem is an object in the group; for wires, which ends are inside.
type groupItem struct {
	Ref
	end0, end1 bool
	// verts: a polygon's vertices in the group (nil: all of them).
	verts []bool
}

// --- shared selection helpers ------------------------------------------------

// selectAt picks the object at a click, honoring visible layers.
func (e *Editor) selectAt(c Click) (Hit, bool) {
	// A schematic's ROTATE and MIRROR do not take net or bus wires (Eagle
	// at a label on its net: no selection question, the label turns).
	noNets := e.Kind == Schematic && (e.activeName == "ROTATE" || e.activeName == "MIRROR")
	return e.Pick(c.Pos, func(r Ref) bool {
		if noNets {
			if _, isWire := r.Obj.(*eagle.Wire); isWire && r.Seg != nil {
				return false
			}
		}
		if e.activeName == "MIRROR" {
			// "Wires, circles, pads and polygons may not be individually
			// mirrored unless included in a group" (Eagle's help); a
			// MIRROR click by a signal wire asks nothing.
			switch r.Obj.(type) {
			case *eagle.Wire, *eagle.Circle, *eagle.Polygon, *eagle.Via:
				return false
			}
		}
		return e.refVisible(r)
	})
}

// refVisible reports whether the object's layer is visible (Eagle ignores
// objects on hidden layers).
func (e *Editor) refVisible(r Ref) bool {
	l := refLayer(r)
	if l == 0 {
		return true
	}
	if ly := e.layerByNumber(l); ly != nil {
		return ly.Visible
	}
	return true
}

func refLayer(r Ref) int {
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		return o.Layer
	case *eagle.Text:
		return o.Layer
	case *eagle.Circle:
		return o.Layer
	case *eagle.Rectangle:
		return o.Layer
	case *eagle.Polygon:
		return o.Layer
	case *eagle.Frame:
		return o.Layer
	case *eagle.Label:
		return o.Layer
	case *eagle.Smd:
		return o.Layer
	case *eagle.Attribute:
		return o.Layer.Or(0)
	}
	return 0
}

// wiresAt returns the wires in the same container as r (net segment,
// signal or plain items) that have an end at p, excluding r itself.
func (e *Editor) wiresAt(r Ref, p geom.Pt) []*eagle.Wire {
	var out []*eagle.Wire
	var items []eagle.Elem
	if r.Items != nil {
		items = *r.Items
	}
	if n, ok := r.Owner.(*eagle.Net); ok {
		items = nil
		for _, s := range n.Segments {
			items = append(items, s.Items...)
		}
	}
	for _, it := range items {
		w, ok := it.(*eagle.Wire)
		if !ok || any(w) == r.Obj {
			continue
		}
		if pt(w.X1, w.Y1).Eq(p, 1e-6) || pt(w.X2, w.Y2).Eq(p, 1e-6) {
			out = append(out, w)
		}
	}
	return out
}

// moveWireEnd moves a wire end at old to new.
func moveWireEnd(w *eagle.Wire, old, nw geom.Pt) {
	if pt(w.X1, w.Y1).Eq(old, 1e-6) {
		w.X1, w.Y1 = coord(nw.X), coord(nw.Y)
	} else if pt(w.X2, w.Y2).Eq(old, 1e-6) {
		w.X2, w.Y2 = coord(nw.X), coord(nw.Y)
	}
}

// --- MOVE -------------------------------------------------------------------

type moveCmd struct {
	sel   *Hit
	group bool
	grab  geom.Pt
	liveState
	justGrabbed bool // the last click attached the object (for click&drag)
	// edit is what Ctrl or Shift made of the selection (move_ctrl.go);
	// useX2, useY2: the rectangle's corner or edge taken.
	edit         moveEdit
	useX2, useY2 bool
}

func (c *moveCmd) Param(e *Editor, t command.Token) (bool, error) {
	c.settle(e)
	if t.Kind == command.Coord || c.sel != nil {
		return false, nil
	}
	if t.Kind == command.Word || t.Kind == command.String {
		r, ok := e.findByName(t.Text)
		if !ok {
			if t.Kind == command.String {
				return false, fmt.Errorf("MOVE: %s not found", t.Text)
			}
			return false, nil
		}
		if el, ok := r.Obj.(*eagle.Element); ok && el.Locked {
			return true, nil // locked elements do not move
		}
		h := Hit{Ref: r, Point: refOrigin(r), End: -1}
		c.sel, c.grab = &h, h.Point
		return true, nil
	}
	return false, nil
}

func (c *moveCmd) Click(e *Editor, cl Click) error {
	c.settle(e)
	c.justGrabbed = false
	if c.sel == nil && !c.group {
		if cl.Right {
			if len(e.Group) == 0 {
				return nil
			}
			c.group, c.grab = true, e.Snap(cl.At, cl.Alt)
			c.justGrabbed = true
			return nil
		}
		// Airwires cannot be moved (they follow their pads): MOVE picks
		// what is under them, such as the part an airwire crosses.
		h, ok := e.Pick(cl.Pos, func(r Ref) bool {
			if w, isWire := r.Obj.(*eagle.Wire); isWire && w.Layer == 19 {
				return false
			}
			return e.refVisible(r)
		})
		if !ok {
			return nil
		}
		if el, isEl := h.Obj.(*eagle.Element); isEl && el.Locked {
			return nil // locked elements do not move
		}
		// A wire grabbed in the middle whose other end is fixed to a pin or
		// pad moves its free end instead.
		if w, ok := h.Obj.(*eagle.Wire); ok && h.End < 0 {
			fa, fb := e.endFixed(pt(w.X1, w.Y1)), e.endFixed(pt(w.X2, w.Y2))
			switch {
			case fa && !fb:
				h.End, h.Point = 1, pt(w.X2, w.Y2)
			case fb && !fa:
				h.End, h.Point = 0, pt(w.X1, w.Y1)
			}
		}
		if !c.ctrlPick(e, &h, cl) {
			return nil
		}
		c.sel = &h
		c.grab = h.Point
		if !cl.Typed && !cl.Ctrl {
			// The mouse moves the object by whole grid steps from where it
			// was taken, so an object off the grid stays off it (Eagle: a
			// via 0.635 mm off the 0.05 inch grid, dragged, moved by the
			// snapped drag).
			c.grab = cl.At
		}
		c.justGrabbed = true
		return nil
	}
	if cl.Right {
		// Rotate the attached object by 90 degrees around the grab point.
		c.rotateAttached(e, 90)
		return nil
	}
	delta := cl.At.Sub(c.grab)
	e.Change()
	t := geom.Translate(delta.X, delta.Y)
	before := e.wireEnds()
	// A supply pin dropped on a net of another name is asked about once
	// the move is done (askSupplyNames): a replay of this click after the
	// answer would hold objects of the abandoned drawing.
	e.previewing, e.collectSupply = true, true
	if c.group {
		e.moveGroup(t)
	} else {
		c.apply(e, *c.sel, cl.At)
	}
	e.previewing, e.collectSupply = false, false
	e.optimizeMoved(before)
	c.sel, c.group, c.edit = nil, false, editNone
	asks := e.supplyAsks
	e.supplyAsks = nil
	e.askSupplyNames(asks)
	return nil
}

// wireEnds records the end points of all wires.
func (e *Editor) wireEnds() map[*eagle.Wire][4]eagle.Coord {
	m := map[*eagle.Wire][4]eagle.Coord{}
	e.eachObject(func(r Ref) {
		if w, ok := r.Obj.(*eagle.Wire); ok {
			m[w] = [4]eagle.Coord{w.X1, w.Y1, w.X2, w.Y2}
		}
	})
	return m
}

// optimizeMoved joins collinear wires at the ends that a command moved,
// when SET OPTIMIZING is on (Eagle's default).
func (e *Editor) optimizeMoved(before map[*eagle.Wire][4]eagle.Coord) {
	if !e.settings().Optimizing() {
		return
	}
	var pts []geom.Pt
	for w, b := range before {
		if b != [4]eagle.Coord{w.X1, w.Y1, w.X2, w.Y2} {
			pts = append(pts, pt(w.X1, w.Y1), pt(w.X2, w.Y2))
		}
	}
	if len(pts) == 0 {
		return
	}
	e.optimizeWhere(func(p geom.Pt) bool {
		for _, q := range pts {
			if q.Eq(p, 1e-6) {
				return true
			}
		}
		return false
	})
}

func (c *moveCmd) rotateAttached(e *Editor, deg float64) {
	r := geom.Translate(-c.grab.X, -c.grab.Y).Then(geom.Rotate(deg)).Then(geom.Translate(c.grab.X, c.grab.Y))
	e.Change()
	if c.group {
		e.moveGroup(r)
		return
	}
	e.transformRef(c.sel.Ref, r)
}

// moveHit moves one picked object. A wire grabbed at an end moves only
// that end; otherwise the wire moves and the ends of wires connected to it
// follow.
func (e *Editor) moveHit(h Hit, t geom.Xform) {
	if e.moveDisconnects() {
		// Disconnect: the object alone (a wire's end alone, grabbed there).
		if w, ok := h.Obj.(*eagle.Wire); ok && h.End >= 0 && h.End <= 1 {
			x, y := &w.X1, &w.Y1
			if h.End == 1 {
				x, y = &w.X2, &w.Y2
			}
			s, _ := h.Owner.(*eagle.Signal)
			from := pt(*x, *y)
			xfPoint(t, x, y)
			e.disconnectAirwires([]ptMove{{sig: s, from: from, to: pt(*x, *y)}}, w)
		} else {
			moves := e.disconnectPoints(h.Ref, func() { applyXform(h.Obj, t) })
			e.disconnectAirwires(moves, h.Obj)
		}
		return
	}
	if e.moveKeepingAngles(h, t) {
		return
	}
	if j, ok := h.Obj.(*eagle.Junction); ok {
		// The ends of the wires at a junction go with it.
		p := pt(j.X, j.Y)
		np := t.Apply(p)
		for _, w := range e.wiresAt(h.Ref, p) {
			moveWireEnd(w, p, np)
		}
	}
	if w, ok := h.Obj.(*eagle.Wire); ok {
		a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		switch h.End {
		case 0:
			na := t.Apply(a)
			for _, o := range e.wiresAt(h.Ref, a) {
				moveWireEnd(o, a, na)
			}
			w.X1, w.Y1 = coord(na.X), coord(na.Y)
		case 1:
			nb := t.Apply(b)
			for _, o := range e.wiresAt(h.Ref, b) {
				moveWireEnd(o, b, nb)
			}
			w.X2, w.Y2 = coord(nb.X), coord(nb.Y)
		default:
			na, nb := t.Apply(a), t.Apply(b)
			for _, o := range e.wiresAt(h.Ref, a) {
				moveWireEnd(o, a, na)
			}
			for _, o := range e.wiresAt(h.Ref, b) {
				moveWireEnd(o, b, nb)
			}
			applyXform(w, t)
		}
		return
	}
	if o, ok := h.Obj.(*eagle.Polygon); ok && t.A == 1 && t.E == 1 && t.B == 0 && t.D == 0 {
		e.movePolygonEdge(o, h.Point, geom.Pt{X: t.C, Y: t.F})
		return
	}
	e.transformRef(h.Ref, t)
}

// moveGroup applies t to the group; wires with one end in the group only
// move that end.
func (e *Editor) moveGroup(t geom.Xform) {
	// Parts in and out of the group, and their connection points.
	inGroup := map[any]bool{}
	for _, g := range e.Group {
		inGroup[g.Obj] = true
	}
	var fixed []geom.Pt
	e.eachObject(func(r Ref) {
		if (r.Kind == RInstance || r.Kind == RElement) && !inGroup[r.Obj] {
			for _, c := range e.partConn(r.Obj) {
				fixed = append(fixed, c.at)
			}
		}
	})
	isFixed := func(p geom.Pt) bool {
		for _, f := range fixed {
			if f.Eq(p, 1e-6) {
				return true
			}
		}
		return false
	}
	groupWires := map[*eagle.Wire]bool{}
	// What the drag of a part must leave alone: the group's wires and
	// junctions, moved by the group itself (tools/parity
	// synth-fix-sch-group-move-smashed: a junction on a supply pin).
	skip := map[any]bool{}
	for _, g := range e.Group {
		if j, ok := g.Obj.(*eagle.Junction); ok {
			skip[j] = true
		}
	}
	// Wires first: ends inside the group move unless they are attached to
	// a part that stays in place.
	for _, g := range e.Group {
		w, ok := g.Obj.(*eagle.Wire)
		if !ok {
			continue
		}
		groupWires[w] = true
		skip[w] = true
		a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		m0, m1 := g.end0 && !isFixed(a), g.end1 && !isFixed(b)
		if m0 && m1 {
			applyXform(w, t)
			continue
		}
		if m0 != m1 && e.groupWireKeepingAngles(g.Ref, w, m0, t) {
			continue
		}
		if m0 {
			p := t.Apply(a)
			w.X1, w.Y1 = coord(p.X), coord(p.Y)
		}
		if m1 {
			p := t.Apply(b)
			w.X2, w.Y2 = coord(p.X), coord(p.Y)
		}
	}
	// Then everything else; parts drag wires that are not in the group.
	for _, g := range e.Group {
		if _, ok := g.Obj.(*eagle.Wire); ok {
			continue
		}
		if o, ok := g.Obj.(*eagle.Polygon); ok {
			groupPolygonXform(o, g.verts, t)
			continue
		}
		before := e.partConn(g.Obj)
		applyXform(g.Obj, t)
		if before != nil {
			e.dragConnectedExcept(before, e.partConn(g.Obj), skip)
		}
	}
}

// groupWireKeepingAngles moves a board track with one end in a group that
// moves by a translation, keeping its direction (Preserve Angles; Eagle:
// tools/parity synth-group-move). Its far end, outside the group,
//   - slides along the one straight wire continuing there,
//   - moves along when nothing is attached there (the wire shifts),
//   - is held by a pad, a via or a branch: the track then runs to where it
//     meets the horizontal (or vertical, if the move left it further off
//     vertically) through the held point, and a new piece joins it there.
//
// It reports false where it does not apply (the track stretches).
func (e *Editor) groupWireKeepingAngles(r Ref, w *eagle.Wire, firstMoves bool, t geom.Xform) bool {
	sig, ok := r.Owner.(*eagle.Signal)
	if !ok || e.Kind != Board || e.Params.MoveFree || !isTranslation(t) || w.Curve != 0 || w.Layer < 1 || w.Layer > 16 {
		return false
	}
	near, far := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	if !firstMoves {
		near, far = far, near
	}
	d := geom.Pt{X: t.C, Y: t.F}
	moved := near.Add(d)
	dir := far.Sub(near)
	if dir.Len() == 0 {
		return false
	}
	others := e.signalWiresAt(r, far, w)
	held := e.endFixed(far) || viaAt(sig.Items, far) || len(others) > 1
	if !held && len(others) == 1 && (others[0].Curve != 0 || others[0].Layer != w.Layer) {
		held = true
	}
	switch {
	case !held && len(others) == 0:
		moveWireEnd(w, near, moved)
		moveWireEnd(w, far, far.Add(d))
		return true
	case !held:
		o := others[0]
		oa, ob := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
		x, ok := lineCross(moved, dir, oa, ob.Sub(oa))
		if !ok {
			return false
		}
		moveWireEnd(o, far, x)
		moveWireEnd(w, far, x)
		moveWireEnd(w, near, moved)
		return true
	}
	span := moved.Sub(far)
	lines := []geom.Pt{{X: 1}, {Y: 1}}
	if math.Abs(span.Y) > math.Abs(span.X) {
		lines = []geom.Pt{{Y: 1}, {X: 1}}
	}
	for _, u := range lines {
		c, ok := lineCross(moved, dir, far, u)
		if !ok {
			continue
		}
		moveWireEnd(w, near, moved)
		if c.Eq(far, 1e-9) {
			return true
		}
		moveWireEnd(w, far, c)
		p, q := newPieceEnds(c, far)
		n := eagle.Clone(w)
		n.X1, n.Y1, n.X2, n.Y2 = coord(p.X), coord(p.Y), coord(q.X), coord(q.Y)
		for i, it := range sig.Items {
			if it == eagle.Elem(w) {
				sig.Items = append(sig.Items[:i+1], append([]eagle.Elem{n}, sig.Items[i+1:]...)...)
				break
			}
		}
		return true
	}
	return false
}

func (c *moveCmd) End(e *Editor) error { c.settle(e); c.sel, c.group = nil, false; return nil }
func (c *moveCmd) Cancel(e *Editor)    { c.settle(e); c.sel, c.group = nil, false }

// --- ROTATE -----------------------------------------------------------------

type rotateCmd struct {
	rot      eagle.Rotation
	absolute bool
}

func (c *rotateCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word {
		s := t.Text
		abs := strings.HasPrefix(s, "=")
		if r, ok := rotationParam(command.Token{Kind: command.Word, Text: strings.TrimPrefix(s, "=")}); ok {
			if e.Kind == Schematic && math.Mod(r.Angle, 90) != 0 {
				return false, fmt.Errorf("non orthogonal orientations can only be used in a board or footprint")
			}
			c.rot, c.absolute = r, abs
			return true, nil
		}
	}
	if t.Kind == command.Word || t.Kind == command.String {
		if r, ok := e.findByName(t.Text); ok {
			e.Change()
			c.apply(e, Hit{Ref: r, Point: refOrigin(r)}, refOrigin(r))
			return true, nil
		}
	}
	return false, nil
}

func (c *rotateCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		if len(e.Group) == 0 {
			return nil
		}
		p := cl.At
		// Eagle snaps the point to the grid even when it is typed (tools/parity
		// synth-group-rotate: about (50 50) on a 1.27 mm grid it turns about
		// 49.53).
		p = e.Snap(p, cl.Alt)
		e.Change()
		t := geom.Translate(-p.X, -p.Y).Then(geom.Rotate(c.rot.Angle)).Then(geom.Translate(p.X, p.Y))
		e.moveGroup(t)
		// The signals the group turned get their airwires again (Eagle:
		// tools/parity synth-group-rotate), as after MIRROR.
		e.ratsDirty = e.Kind == Board
		e.groupElementSignalsChanged()
		return nil
	}
	h, ok := e.selectAt(cl)
	if !ok {
		return nil
	}
	e.Change()
	c.apply(e, h, h.Point)
	return nil
}

// wiresAtPoints returns the board's signal tracks with an end at one of
// the points, with their signals.
func (e *Editor) wiresAtPoints(cs []connPoint) map[*eagle.Wire]*eagle.Signal {
	out := map[*eagle.Wire]*eagle.Signal{}
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return out
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			w, ok := it.(*eagle.Wire)
			if !ok || w.Layer < 1 || w.Layer > 16 {
				continue
			}
			for _, c := range cs {
				if pt(w.X1, w.Y1).Eq(c.at, 1e-6) || pt(w.X2, w.Y2).Eq(c.at, 1e-6) {
					out[w] = s
					break
				}
			}
		}
	}
	return out
}

// viasForFlipped adds a via where a track that went to the other side ends
// on a track of its signal still on the side it left, with nothing there
// joining the layers (Eagle's MIRROR, tools/parity synth-brd-mirror,
// synth-group-mirror): VIA's drill, appended to the signal.
func (e *Editor) viasForFlipped(flipped map[*eagle.Wire]*eagle.Signal) {
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	done := map[geom.Pt]bool{}
	for w, s := range flipped {
		old := oppositeLayer(w.Layer)
		for _, p := range []geom.Pt{pt(w.X1, w.Y1), pt(w.X2, w.Y2)} {
			if done[p] || viaAt(s.Items, p) {
				continue
			}
			pad := false
			for _, c := range sc.Contacts {
				if c.At.Eq(p, 1e-6) {
					pad = true
					break
				}
			}
			if pad {
				continue
			}
			meets := false
			for _, it := range s.Items {
				u, ok := it.(*eagle.Wire)
				if !ok || u == w || flipped[u] != nil || u.Layer != old {
					continue
				}
				if pt(u.X1, u.Y1).Eq(p, 1e-6) || pt(u.X2, u.Y2).Eq(p, 1e-6) {
					meets = true
					break
				}
			}
			if !meets {
				continue
			}
			v := eagle.NewVia()
			v.X, v.Y = coord(p.X), coord(p.Y)
			v.Extent, v.Drill, v.Diameter = "1-16", e.viaDrill(), e.Params.Diameter
			s.Items = append(s.Items, v)
			done[p] = true
			e.ratsDirty = true
		}
	}
}

// groupElementSignalsChanged is elementSignalsChanged for the elements of
// the group (a group turned or mirrored).
func (e *Editor) groupElementSignalsChanged() {
	if e.Kind != Board {
		return
	}
	for _, g := range e.Group {
		if el, ok := g.Obj.(*eagle.Element); ok {
			e.elementSignalsChanged(el)
		}
	}
}

// elementSignalsChanged has the airwires of the element's signals worked
// out again when the operation ends: Eagle does after ROTATE and MIRROR of
// an element (tools/parity synth-brd-rotate45, synth-brd-mirror), where
// MOVE only drags them.
func (e *Editor) elementSignalsChanged(el *eagle.Element) {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if c, ok := it.(*eagle.Contactref); ok && c.Element == el.Name {
				delete(e.sigBefore, s)
				e.ratsDirty = true
				break
			}
		}
	}
}

// apply rotates one object about pivot (its origin for parts and texts).
func (c *rotateCmd) apply(e *Editor, h Hit, pivot geom.Pt) {
	if el, ok := h.Obj.(*eagle.Element); ok && e.Kind == Board {
		defer e.elementSignalsChanged(el)
	}
	if c.absolute {
		if r := rotOf(h.Obj); r != nil {
			before := e.partConn(h.Obj)
			*r = eagle.Rotation{Spin: c.rot.Spin, Mirror: c.rot.Mirror, Angle: c.rot.Angle}
			if before != nil {
				e.dragConnected(before, e.partConn(h.Obj))
			}
			return
		}
	}
	t := geom.Translate(-pivot.X, -pivot.Y).Then(geom.Rotate(c.rot.Angle)).Then(geom.Translate(pivot.X, pivot.Y))
	if h.Kind == RWire {
		// Wires rotate about their selection point.
		e.moveHit(Hit{Ref: h.Ref, End: -1}, t)
		return
	}
	e.transformRef(h.Ref, t)
}

// rotOf returns a pointer to an object's rotation attribute.
func rotOf(obj any) *eagle.Rotation {
	switch o := obj.(type) {
	case *eagle.Text:
		return &o.Rot
	case *eagle.Instance:
		return &o.Rot
	case *eagle.Element:
		return &o.Rot
	case *eagle.Pad:
		return &o.Rot
	case *eagle.Smd:
		return &o.Rot
	case *eagle.Pin:
		return &o.Rot
	case *eagle.Label:
		return &o.Rot
	case *eagle.Attribute:
		return &o.Rot
	case *eagle.Rectangle:
		return &o.Rot
	}
	return nil
}

func (c *rotateCmd) End(e *Editor) error { return nil }

// --- MIRROR -----------------------------------------------------------------

type mirrorCmd struct{}

func (c *mirrorCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word || t.Kind == command.String {
		if r, ok := e.findByName(t.Text); ok {
			e.Change()
			p := refOrigin(r)
			e.mirrorRef(r, p)
			return true, nil
		}
	}
	return false, nil
}

func mirrorAbout(x float64) geom.Xform {
	return geom.Translate(-x, 0).Then(geom.MirrorX).Then(geom.Translate(x, 0))
}

func (e *Editor) mirrorRef(r Ref, p geom.Pt) {
	t := mirrorAbout(p.X)
	if el, ok := r.Obj.(*eagle.Element); ok {
		before := e.elementPads(el)
		attached := e.wiresAtPoints(before)
		applyXform(el, t)
		e.dragConnected(before, e.elementPads(el))
		// The tracks at its pads go to the other side with it, a via
		// joining each to the rest (tools/parity synth-brd-mirror).
		flipped := map[*eagle.Wire]*eagle.Signal{}
		for w, s := range attached {
			w.Layer = oppositeLayer(w.Layer)
			flipped[w] = s
		}
		e.viasForFlipped(flipped)
		e.refreshAirwireExtents(map[string]bool{el.Name: true})
		e.elementSignalsChanged(el)
		return
	}
	rot := rectAngle(r.Obj)
	e.transformRef(r, t)
	e.mirrorLayer(r.Obj, false, rot)
}

// rectAngle is a rectangle's angle before it is mirrored (0 for others).
func rectAngle(obj any) float64 {
	if r, ok := obj.(*eagle.Rectangle); ok {
		return r.Rot.Angle
	}
	return 0
}

// mirrorLayer finishes mirroring an object as Eagle does (tools/parity
// mirror-single, -group, -sch): in a board and in a package a text
// and a rectangle go to the other side's layer (tPlace to bPlace, tDocu
// to bDocu...), and with a group so do the wires, circles and polygons
// (signal wires from Top to Bottom); a rectangle is turned to 180 degrees
// less its angle before (rot).
func (e *Editor) mirrorLayer(obj any, group bool, rot float64) {
	sided := e.Kind == Board || (e.Kind == Library && e.LibKind == "package")
	switch o := obj.(type) {
	case *eagle.Text:
		if sided {
			o.Layer = oppositeLayer(o.Layer)
		}
	case *eagle.Rectangle:
		if e.Kind == Board {
			o.Layer = oppositeLayer(o.Layer)
		}
		o.Rot = eagle.Rotation{Angle: geom.NormDeg(180 - rot)}
	case *eagle.Wire:
		if group && e.Kind == Board {
			o.Layer = oppositeLayer(o.Layer)
		}
	case *eagle.Circle:
		if group && e.Kind == Board {
			o.Layer = oppositeLayer(o.Layer)
		}
	case *eagle.Polygon:
		if group && e.Kind == Board {
			o.Layer = oppositeLayer(o.Layer)
		}
	}
}

func (c *mirrorCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		if len(e.Group) == 0 {
			return nil
		}
		// Snapped even when typed, as ROTATE's (Eagle: about
		// x 70 on a 1.27 mm grid it mirrors about 69.85).
		p := e.Snap(cl.At, cl.Alt)
		e.Change()
		rots := make([]float64, len(e.Group))
		for i, r := range e.Group {
			rots[i] = rectAngle(r.Obj)
		}
		e.moveGroup(mirrorAbout(p.X))
		flipped := map[*eagle.Wire]*eagle.Signal{}
		for i, r := range e.Group {
			e.mirrorLayer(r.Obj, true, rots[i])
			if w, ok := r.Obj.(*eagle.Wire); ok && e.Kind == Board && w.Layer >= 1 && w.Layer <= 16 {
				if s, ok := r.Owner.(*eagle.Signal); ok {
					flipped[w] = s
				}
			}
		}
		if e.Kind == Board {
			e.viasForFlipped(flipped)
			els := map[string]bool{}
			for _, r := range e.Group {
				if el, ok := r.Obj.(*eagle.Element); ok {
					els[el.Name] = true
				}
			}
			e.refreshAirwireExtents(els)
			e.ratsDirty = true
			e.groupElementSignalsChanged()
		}
		return nil
	}
	h, ok := e.selectAt(cl)
	if !ok {
		return nil
	}
	e.Change()
	e.mirrorRef(h.Ref, h.Point)
	return nil
}

func (c *mirrorCmd) End(e *Editor) error { return nil }

// --- DELETE -----------------------------------------------------------------

type deleteCmd struct{}

func (c *deleteCmd) Param(e *Editor, t command.Token) (bool, error) {
	e.ratsDirty = e.Kind == Board
	if t.Kind == command.Word || t.Kind == command.String {
		if g, ok := e.findGroup(t.Text); ok {
			// A persistent group goes with its members.
			e.Change()
			e.deleteGroup(g)
			e.purgeLibraries()
			return true, nil
		}
		if r, ok := e.findByName(t.Text); ok {
			if err := e.canDelete(r); err != nil {
				return true, err
			}
			e.Change()
			e.deleteRef(r)
			e.purgeAfterDelete(r)
			return true, nil
		}
	}
	return false, nil
}

// currentRef finds a net or bus object again in the segment that holds it
// now: deleting a wire can take its segment apart into new ones, which a
// reference taken before (a group's) no longer names (tools/parity
// synth-fix-sch-group-delete).
func (e *Editor) currentRef(r Ref) Ref {
	if r.Seg == nil {
		return r
	}
	for _, it := range r.Seg.Items {
		if it == r.Obj {
			return r
		}
	}
	found := r
	e.eachObject(func(x Ref) {
		if x.Obj == r.Obj && x.Seg != nil {
			found = x
		}
	})
	return found
}

// purgeAfterDelete drops the library objects nothing uses any more after
// an element or part was deleted (Eagle: DELETE of the only element with a
// package drops the package; tools/parity synth-brd-delete-element).
func (e *Editor) purgeAfterDelete(r Ref) {
	switch r.Obj.(type) {
	case *eagle.Element, *eagle.Instance:
		e.purgeLibraries()
	}
}

func (c *deleteCmd) Click(e *Editor, cl Click) error {
	e.ratsDirty = e.Kind == Board
	if cl.Right {
		if len(e.Group) == 0 {
			return nil
		}
		for _, g := range e.Group {
			if err := e.canDelete(g.Ref); err != nil {
				return err
			}
		}
		e.Change()
		// Wires, junctions and labels first: deleting a part takes its net
		// segments apart, which would leave the group's references to them
		// stale (tools/parity synth-fix-sch-group-delete).
		for pass := 0; pass < 2; pass++ {
			for _, g := range e.Group {
				_, part := g.Obj.(*eagle.Instance)
				if _, el := g.Obj.(*eagle.Element); el {
					part = true
				}
				if part == (pass == 1) {
					e.deleteRef(e.currentRef(g.Ref))
				}
			}
		}
		e.Group = nil
		// Net segments left without wires, and library objects nothing
		// uses any more, go with the group.
		e.dropWirelessSegments()
		e.purgeLibraries()
		return nil
	}
	h, ok := e.selectAt(cl)
	if !ok {
		e.Change() // a click on nothing is still an undo step in Eagle
		return nil
	}
	if v, ok := h.Obj.(*eagle.Via); ok && h.Dist <= 1e-9 {
		// Right on a via where an airwire ends, Eagle takes the airwire
		// (tools/parity brd-delete).
		if sig, ok := h.Owner.(*eagle.Signal); ok {
			for _, it := range sig.Items {
				w, ok := it.(*eagle.Wire)
				if !ok || w.Layer != 19 {
					continue
				}
				if (w.X1 == v.X && w.Y1 == v.Y) || (w.X2 == v.X && w.Y2 == v.Y) {
					h.Obj, h.Kind = w, RWire
					break
				}
			}
		}
	}
	if err := e.canDelete(h.Ref); err != nil {
		return err
	}
	e.Change()
	if p, ok := h.Obj.(*eagle.Polygon); ok && len(p.Vertexes) > 3 {
		// Deleting a polygon edge removes its corner nearest the click.
		best, bd := 0, -1.0
		for i, v := range p.Vertexes {
			if d := cl.At.Dist(pt(v.X, v.Y)); bd < 0 || d < bd {
				best, bd = i, d
			}
		}
		p.Vertexes = append(p.Vertexes[:best], p.Vertexes[best+1:]...)
		return nil
	}
	sig, _ := h.Owner.(*eagle.Signal)
	var before []eagle.Elem
	if sig != nil {
		before = append(before, sig.Items...)
	}
	e.deleteRef(h.Ref)
	e.purgeAfterDelete(h.Ref)
	// One track, via or airwire deleted in a board of its own: the signal
	// falls apart (a group's are only removed). Into more than two pieces
	// Eagle refuses: polygons do not hold a signal together here, airwires
	// do (tools/parity synth-air-delvia: a ground via under a pour).
	if sig != nil && len(sig.Items) > 0 && e.Kind == Board && e.schematicEditor() == nil {
		switch h.Obj.(type) {
		case *eagle.Wire, *eagle.Via:
			if len(scene.SignalPieces(scene.Board(e.File.Eagle, scene.BoardOptions{}), sig)) > 2 {
				sig.Items = before
				return errSplitSignal
			}
			e.splitSignal(sig)
		}
	}
	return nil
}

// errSplitSignal is Eagle's answer to deleting a track or via that would
// take a signal apart into more than two pieces.
var errSplitSignal = errors.New("Deleting this object might cause the signal to be split into more\nthan two segments. Please use Ratsnest to recalculate the airwires.")

// deleteRef removes an object from the drawing.
func (e *Editor) deleteRef(r Ref) {
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		e.deleteInstance(o)
		return
	case *eagle.Element:
		e.deleteElement(o)
		return
	case *eagle.Moduleinst:
		e.deleteModuleinst(o)
		return
	case *eagle.Gate:
		e.deleteGate(r.Owner.(*eagle.Deviceset), o)
		return
	case *eagle.Attribute:
		switch p := r.Owner.(type) {
		case *eagle.Instance:
			p.Attributes = removeAttr(p.Attributes, o)
		case *eagle.Element:
			p.Attributes = removeAttr(p.Attributes, o)
		case *eagle.Moduleinst:
			p.Attributes = removeAttr(p.Attributes, o)
		}
		return
	}
	if r.Items != nil {
		removeItem(r.Items, r.Obj)
		if w, ok := r.Obj.(*eagle.Wire); ok && r.Seg != nil {
			e.dropIdleJunctions(r.Items, pt(w.X1, w.Y1), pt(w.X2, w.Y2))
		}
	}
	// Remove empty segments, nets and signals.
	switch o := r.Owner.(type) {
	case *eagle.Net:
		if r.Seg != nil {
			e.splitSegment(&o.Segments, r.Seg)
		}
		e.pruneNet(o)
	case *eagle.Bus:
		if r.Seg != nil {
			e.splitSegment(&o.Segments, r.Seg)
		}
		e.pruneBus(o)
	case *eagle.Signal:
		if len(o.Items) == 0 {
			e.removeSignal(o)
		}
	}
}

// splitSignal takes a signal apart after one of its tracks, vias or
// airwires was deleted, as Eagle does in a board without a schematic:
// what no longer hangs together (airwires count as connections) leaves
// the signal. The largest piece keeps the name; a piece of one pad is
// just no longer connected, another becomes a signal S$1, S$2... listed
// before the one it came from; a signal left with one pad and no copper
// is gone (tools/parity brd-del*).
func (e *Editor) splitSignal(s *eagle.Signal) {
	b := e.File.Drawing.Board
	pieces := scene.SignalPieces(scene.Board(e.File.Eagle, scene.BoardOptions{}), s)
	lone := func(p []eagle.Elem) bool {
		if len(p) != 1 {
			return false
		}
		_, ok := p[0].(*eagle.Contactref)
		return ok
	}
	keep := 0
	for i, p := range pieces {
		if len(p) > len(pieces[keep]) {
			keep = i
		}
	}
	if len(pieces) < 2 && !(len(pieces) == 1 && lone(pieces[0])) {
		return
	}
	gone := map[eagle.Elem]bool{}
	for i, p := range pieces {
		if i == keep && !lone(p) {
			continue
		}
		for _, it := range p {
			gone[it] = true
		}
		if lone(p) {
			continue
		}
		n := eagle.NewSignal()
		for k := 1; ; k++ {
			n.Name = "S$" + strconv.Itoa(k)
			if e.signalNamed(n.Name) == nil {
				break
			}
		}
		n.Class = s.Class
		n.Items = append(n.Items, p...)
		for k, x := range b.Signals.Signals {
			if x == s {
				b.Signals.Signals = append(b.Signals.Signals[:k], append([]*eagle.Signal{n}, b.Signals.Signals[k:]...)...)
				break
			}
		}
	}
	items := s.Items[:0]
	copper := false
	for _, it := range s.Items {
		if gone[it] {
			continue
		}
		if w, ok := it.(*eagle.Wire); !ok || w.Layer != 19 {
			copper = true
		}
		items = append(items, it)
	}
	s.Items = items
	if !copper {
		e.removeSignal(s)
	}
}

// dropIdleJunctions takes the junctions at the ends of a deleted net wire
// that no longer join three connections, and joins the two wires left in
// line there (Eagle: deleting a T's branch leaves one straight wire).
func (e *Editor) dropIdleJunctions(items *[]eagle.Elem, ends ...geom.Pt) {
	for _, p := range ends {
		n := 0
		var junction eagle.Elem
		for _, it := range *items {
			switch o := it.(type) {
			case *eagle.Wire:
				if pt(o.X1, o.Y1).Eq(p, 1e-6) {
					n++
				}
				if pt(o.X2, o.Y2).Eq(p, 1e-6) {
					n++
				}
			case *eagle.Junction:
				if pt(o.X, o.Y).Eq(p, 1e-6) {
					junction = it
				}
			}
		}
		if junction == nil || n > 2 || (n == 2 && e.endFixed(p)) {
			continue
		}
		removeItem(items, junction)
		p := p
		e.optimizeWhere(func(q geom.Pt) bool { return q.Eq(p, 1e-6) })
	}
}

func removeAttr(as []*eagle.Attribute, a *eagle.Attribute) []*eagle.Attribute {
	for i, x := range as {
		if x == a {
			return append(as[:i], as[i+1:]...)
		}
	}
	return as
}

func (e *Editor) pruneNet(n *eagle.Net) {
	segs := n.Segments[:0]
	for _, s := range n.Segments {
		if hasWires(s) {
			segs = append(segs, s)
		}
	}
	n.Segments = segs
	if len(n.Segments) == 0 {
		sh := e.sheet()
		for i, x := range sh.Nets.Nets {
			if x == n {
				sh.Nets.Nets = append(sh.Nets.Nets[:i], sh.Nets.Nets[i+1:]...)
				break
			}
		}
	}
}

func (e *Editor) pruneBus(b *eagle.Bus) {
	segs := b.Segments[:0]
	for _, s := range b.Segments {
		if hasWires(s) {
			segs = append(segs, s)
		}
	}
	b.Segments = segs
	if len(b.Segments) == 0 {
		sh := e.sheet()
		for i, x := range sh.Busses.Buses {
			if x == b {
				sh.Busses.Buses = append(sh.Busses.Buses[:i], sh.Busses.Buses[i+1:]...)
				break
			}
		}
	}
}

func (e *Editor) removeSignal(s *eagle.Signal) {
	b := e.File.Drawing.Board
	for i, x := range b.Signals.Signals {
		if x == s {
			b.Signals.Signals = append(b.Signals.Signals[:i], b.Signals.Signals[i+1:]...)
			return
		}
	}
}

// deleteInstance removes a gate instance; the part goes when its last
// instance is removed, together with its pin references.
func (e *Editor) deleteInstance(in *eagle.Instance) {
	sch := e.File.Drawing.Schematic
	sh := e.sheet()
	for i, x := range sh.Instances.Instances {
		if x == in {
			sh.Instances.Instances = append(sh.Instances.Instances[:i], sh.Instances.Instances[i+1:]...)
			break
		}
	}
	// Pin references of the removed gate.
	for _, s := range sch.Sheets.Sheets {
		if s.Nets == nil {
			continue
		}
		for _, n := range s.Nets.Nets {
			for _, seg := range n.Segments {
				items := seg.Items[:0]
				for _, it := range seg.Items {
					if pr, ok := it.(*eagle.Pinref); ok && pr.Part == in.Part && pr.Gate == in.Gate {
						continue
					}
					items = append(items, it)
				}
				seg.Items = items
			}
		}
	}
	// Remove the part if no instance remains.
	for _, s := range sch.Sheets.Sheets {
		if s.Instances == nil {
			continue
		}
		for _, x := range s.Instances.Instances {
			if x.Part == in.Part {
				return
			}
		}
	}
	if sch.Parts != nil {
		for i, p := range sch.Parts.Parts {
			if p.Name == in.Part {
				sch.Parts.Parts = append(sch.Parts.Parts[:i], sch.Parts.Parts[i+1:]...)
				break
			}
		}
	}
}

// deleteElement removes a board element and its contact references.
func (e *Editor) deleteElement(el *eagle.Element) {
	b := e.File.Drawing.Board
	for i, x := range b.Elements.Elements {
		if x == el {
			b.Elements.Elements = append(b.Elements.Elements[:i], b.Elements.Elements[i+1:]...)
			break
		}
	}
	if b.Signals == nil {
		return
	}
	for _, s := range b.Signals.Signals {
		items := s.Items[:0]
		for _, it := range s.Items {
			if cr, ok := it.(*eagle.Contactref); ok && cr.Element == el.Name {
				continue
			}
			items = append(items, it)
		}
		s.Items = items
	}
	// Signals left empty (but for airwires) are removed.
	sigs := b.Signals.Signals[:0]
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); !ok || w.Layer != 19 {
				sigs = append(sigs, s)
				break
			}
		}
	}
	b.Signals.Signals = sigs
}

func (c *deleteCmd) End(e *Editor) error { return nil }

// --- GROUP ------------------------------------------------------------------

type groupCmd struct {
	pts     []geom.Pt
	add     bool
	closed  bool // a polygon was closed with the right button
	toggled bool // the last click toggled an object (Ctrl+Left)
	idle    bool // started by the idle mouse, not typed
}

func (c *groupCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && upper(t.Text) == "ALL" {
		e.groupAll()
		c.closed = true // the semicolon keeps the group
		return true, nil
	}
	return false, nil
}

func (c *groupCmd) Click(e *Editor, cl Click) error {
	c.toggled = false
	if cl.Ctrl && !cl.Right && len(c.pts) == 0 {
		c.toggle(e, cl)
		c.toggled, c.closed = true, true
		return nil
	}
	if len(c.pts) == 0 {
		c.add = cl.Shift
	}
	if cl.Right && len(c.pts) > 0 && len(c.pts) < 3 && c.pts[len(c.pts)-1].Eq(cl.At, 1e-9) {
		// Eagle: a right click on the last of fewer than three corners
		// neither adds a corner nor closes the polygon; with three it
		// closes.
		return nil
	}
	c.pts = append(c.pts, cl.At)
	if cl.Right && len(c.pts) >= 3 {
		e.groupPolygon(c.pts, c.add)
		c.pts = nil
		c.closed = true
	}
	return nil
}

func (c *groupCmd) End(e *Editor) error {
	switch {
	case len(c.pts) >= 3:
		e.groupPolygon(c.pts, c.add)
	case len(c.pts) == 2:
		a, b := c.pts[0], c.pts[1]
		e.groupPolygon([]geom.Pt{a, {X: b.X, Y: a.Y}, b, {X: a.X, Y: b.Y}}, c.add)
	case len(c.pts) == 0 && !c.closed:
		e.Group = nil // GROUP; clears the group
	}
	c.pts = nil
	c.closed = false
	return nil
}

func (c *groupCmd) Cancel(e *Editor) { c.pts = nil }

func pointInPolygon(p geom.Pt, poly []geom.Pt) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// groupPolygon selects the objects inside a polygon following Eagle's
// rules: objects by origin, wires by either end, circles by center,
// rectangles by any corner.
func (e *Editor) groupPolygon(poly []geom.Pt, add bool) {
	if !add {
		e.Group = nil
	}
	inside := func(p geom.Pt) bool { return pointInPolygon(p, poly) }
	var attrs []Ref
	e.eachObject(func(r Ref) {
		if !e.refVisible(r) || !e.selectableByFilter(r) {
			return
		}
		g := groupItem{Ref: r}
		ok := false
		switch o := r.Obj.(type) {
		case *eagle.Wire:
			g.end0, g.end1 = inside(pt(o.X1, o.Y1)), inside(pt(o.X2, o.Y2))
			ok = g.end0 || g.end1
		case *eagle.Rectangle:
			for _, c := range []geom.Pt{pt(o.X1, o.Y1), pt(o.X2, o.Y1), pt(o.X2, o.Y2), pt(o.X1, o.Y2)} {
				ok = ok || inside(c)
			}
		case *eagle.Polygon:
			all := true
			g.verts = make([]bool, len(o.Vertexes))
			for i, v := range o.Vertexes {
				g.verts[i] = inside(pt(v.X, v.Y))
				ok = ok || g.verts[i]
				all = all && g.verts[i]
			}
			if all {
				g.verts = nil
			}
		case *eagle.Frame:
			ok = inside(pt(o.X1, o.Y1)) || inside(pt(o.X2, o.Y2))
		case *eagle.Attribute:
			// A smashed text inside goes into the group by itself when its
			// part does not (tools/parity synth-sch-group-move: U2 outside,
			// its name and value inside, moved); with its part it moves
			// as part of it.
			if o.X.Set && inside(pt(o.X.V, o.Y.Or(0))) {
				attrs = append(attrs, r)
			}
			return
		default:
			if h, hit := e.hitTest(r, geom.Pt{}); hit {
				ok = inside(h.Point)
			}
		}
		if ok {
			e.Group = append(e.Group, g)
		}
	})
	in := map[any]bool{}
	for _, g := range e.Group {
		in[g.Obj] = true
	}
	for _, r := range attrs {
		if !in[r.Owner] {
			e.Group = append(e.Group, groupItem{Ref: r})
		}
	}
}

func (e *Editor) groupAll() {
	e.Group = nil
	e.eachObject(func(r Ref) {
		if _, isAttr := r.Obj.(*eagle.Attribute); isAttr || !e.refVisible(r) || !e.selectableByFilter(r) {
			return
		}
		e.Group = append(e.Group, groupItem{Ref: r, end0: true, end1: true})
	})
}

// --- COPY -------------------------------------------------------------------

type copyCmd struct {
	sel  *Hit
	grab geom.Pt
	// clip holds a group or part being copied (an implicit CUT that the
	// next click pastes).
	clip *clipData
	rot  eagle.Rotation
	// args are COPY object@library [new_name] in a library.
	args []string
}

func (c *copyCmd) Param(e *Editor, t command.Token) (bool, error) {
	if e.Kind == Library && (t.Kind == command.Word || t.Kind == command.String) && (len(c.args) > 0 || strings.Contains(t.Text, "@")) {
		c.args = append(c.args, t.Text)
		return true, nil
	}
	return false, nil
}

func (c *copyCmd) Click(e *Editor, cl Click) error {
	if c.clip != nil {
		if cl.Right {
			if cl.Shift {
				c.rot.Angle = geom.NormDeg(c.rot.Angle - 90)
			} else {
				c.rot.Angle = geom.NormDeg(c.rot.Angle + 90)
			}
			return nil
		}
		e.Change()
		err := e.paste(c.clip, cl.At, c.rot)
		c.clip = nil
		return err
	}
	if c.sel == nil {
		if cl.Right {
			// A right click copies the group.
			if len(e.Group) == 0 {
				return nil
			}
			c.clip = e.collect(e.Group, e.Snap(cl.At, false))
			c.clip.dropVariants()
			c.rot = eagle.Rotation{}
			return nil
		}
		h, ok := e.selectAt(cl)
		if !ok {
			return nil
		}
		// COPY grabs objects at their selection point snapped to the grid.
		grab := e.Snap(h.Point, false)
		switch h.Obj.(type) {
		case *eagle.Instance, *eagle.Element:
			// Parts are copied with a new name, as by CUT and PASTE.
			c.clip = e.collect([]groupItem{{Ref: h.Ref}}, grab)
			c.clip.dropVariants()
			c.rot = eagle.Rotation{}
			return nil
		case *eagle.Moduleinst:
			// Module instances are grabbed where clicked.
			grab = e.Snap(cl.At, false)
		}
		c.sel = &h
		c.grab = grab
		return nil
	}
	delta := cl.At.Sub(c.grab)
	e.Change()
	if err := e.copyRef(c.sel.Ref, geom.Translate(delta.X, delta.Y)); err != nil {
		return err
	}
	c.sel = nil
	return nil
}

// copyRef duplicates a plain object (wire, text, circle, rectangle,
// polygon, frame, hole, dimension) with an offset.
func (e *Editor) copyRef(r Ref, t geom.Xform) error {
	var dup eagle.Elem
	switch o := r.Obj.(type) {
	case *eagle.Moduleinst:
		e.copyModuleinst(o, t)
		return nil
	case *eagle.Pad:
		v := eagle.Clone(o)
		v.Name = e.freeContactName(o.Name)
		dup = v
	case *eagle.Smd:
		v := eagle.Clone(o)
		v.Name = e.freeContactName(o.Name)
		dup = v
	case *eagle.Pin:
		v := eagle.Clone(o)
		v.Name = e.freeContactName(o.Name)
		dup = v
	case *eagle.Wire:
		v := *o
		dup = &v
	case *eagle.Text:
		v := *o
		dup = &v
	case *eagle.Circle:
		v := *o
		dup = &v
	case *eagle.Rectangle:
		v := *o
		dup = &v
	case *eagle.Polygon:
		v := *o
		v.Vertexes = nil
		for _, x := range o.Vertexes {
			c := *x
			v.Vertexes = append(v.Vertexes, &c)
		}
		dup = &v
	case *eagle.Frame:
		v := *o
		dup = &v
	case *eagle.Hole:
		v := *o
		dup = &v
	case *eagle.Dimension:
		v := *o
		dup = &v
	case *eagle.Spline:
		dup = eagle.Clone(o)
	default:
		return fmt.Errorf("COPY: copying this object is not supported yet")
	}
	applyXform(dup, t)
	clearGrouprefs(dup) // copies do not belong to persistent groups
	if r.Items != nil && r.Owner == nil {
		*r.Items = append(*r.Items, dup)
	} else if items := e.plainItems(); items != nil {
		*items = append(*items, dup)
	}
	return nil
}

func (c *copyCmd) End(e *Editor) error {
	args := c.args
	c.sel, c.clip, c.args = nil, nil, nil
	if len(args) > 0 {
		return e.copyFromLibrary(args)
	}
	return nil
}
func (c *copyCmd) Cancel(e *Editor) { c.sel, c.clip = nil, nil }

// freeContactName returns a name for a copied pad, smd or pin: the name
// itself if unused in the edited package or symbol, otherwise the next
// unused name with its trailing number incremented.
func (e *Editor) freeContactName(name string) string {
	used := map[string]bool{}
	if items := e.plainItems(); items != nil {
		for _, it := range *items {
			switch o := it.(type) {
			case *eagle.Pad:
				used[strings.ToUpper(o.Name)] = true
			case *eagle.Smd:
				used[strings.ToUpper(o.Name)] = true
			case *eagle.Pin:
				used[strings.ToUpper(o.Name)] = true
			}
		}
	}
	if !used[strings.ToUpper(name)] {
		return name
	}
	prefix := strings.TrimRight(name, "0123456789")
	n, _ := strconv.Atoi(name[len(prefix):])
	for {
		n++
		c := prefix + strconv.Itoa(n)
		if !used[strings.ToUpper(c)] {
			return c
		}
	}
}

// dropWirelessSegments removes the current sheet's net segments that have
// no wires left and connect fewer than two pins (pins that touch keep
// their segment), and nets left without segments.
func (e *Editor) dropWirelessSegments() {
	sh := e.sheet()
	if e.Kind != Schematic || sh == nil || sh.Nets == nil {
		return
	}
	var nets []*eagle.Net
	for _, n := range sh.Nets.Nets {
		var segs []*eagle.Segment
		for _, s := range n.Segments {
			wires, pins := 0, 0
			for _, it := range s.Items {
				switch it.(type) {
				case *eagle.Wire:
					wires++
				case *eagle.Pinref:
					pins++
				}
			}
			if wires > 0 || pins >= 2 {
				segs = append(segs, s)
			}
		}
		n.Segments = segs
		if len(segs) > 0 {
			nets = append(nets, n)
		}
	}
	sh.Nets.Nets = nets
}
