package editor

import (
	"math"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// xfPoint transforms a file coordinate pair.
func xfPoint(t geom.Xform, x, y *eagle.Coord) {
	p := t.Apply(pt(*x, *y))
	if c, ok := pivot(t); ok {
		// Eagle truncates the rotated offset from the pivot to whole
		// internal units for angles that are not multiples of 90°.
		p = linearTrunc(t, pt(*x, *y).Sub(c)).Add(c)
	}
	*x, *y = coord(p.X), coord(p.Y)
}

// pivot returns the fixed point of a rotation that is not a multiple of
// 90° (and not mirrored).
func pivot(t geom.Xform) (geom.Pt, bool) {
	axis := func(v float64) bool {
		return math.Abs(v) < 1e-9 || math.Abs(math.Abs(v)-1) < 1e-9
	}
	if t.Mirrored() || (axis(t.A) && axis(t.B)) {
		return geom.Pt{}, false
	}
	// Solve (I - L) c = T for the translation T = (C, F).
	a, b, d, ee := 1-t.A, -t.B, -t.D, 1-t.E
	det := a*ee - b*d
	if math.Abs(det) < 1e-12 {
		return geom.Pt{}, false
	}
	return geom.Pt{X: (t.C*ee - b*t.F) / det, Y: (a*t.F - d*t.C) / det}, true
}

// linearTrunc applies the linear part of t to v, truncated as Eagle does.
func linearTrunc(t geom.Xform, v geom.Pt) geom.Pt {
	l := t
	l.C, l.F = 0, 0
	return l.ApplyTrunc(v)
}

// xfRot composes an object's orientation with a transform's rotation and
// mirroring.
func xfRot(t geom.Xform, r eagle.Rotation) eagle.Rotation { return scene.XformRot(t, r) }

// applyXform moves, rotates or mirrors one object.
func applyXform(obj any, t geom.Xform) {
	flip := t.Mirrored()
	switch o := obj.(type) {
	case *eagle.Wire:
		xfPoint(t, &o.X1, &o.Y1)
		xfPoint(t, &o.X2, &o.Y2)
		if flip {
			o.Curve = -o.Curve
		}
	case *eagle.Text:
		xfPoint(t, &o.X, &o.Y)
		o.Rot = xfRot(t, o.Rot)
	case *eagle.Circle:
		xfPoint(t, &o.X, &o.Y)
	case *eagle.Rectangle:
		// Rectangles keep their size; the center moves and the rotation
		// composes.
		c := geom.Pt{X: (o.X1.MM() + o.X2.MM()) / 2, Y: (o.Y1.MM() + o.Y2.MM()) / 2}
		hw, hh := (o.X2.MM()-o.X1.MM())/2, (o.Y2.MM()-o.Y1.MM())/2
		nc := t.Apply(c)
		o.X1, o.Y1, o.X2, o.Y2 = coord(nc.X-hw), coord(nc.Y-hh), coord(nc.X+hw), coord(nc.Y+hh)
		r := xfRot(t, o.Rot)
		r.Mirror = false
		o.Rot = r
	case *eagle.Polygon:
		for _, v := range o.Vertexes {
			xfPoint(t, &v.X, &v.Y)
			if flip {
				v.Curve = -v.Curve
			}
		}
	case *eagle.Frame:
		xfPoint(t, &o.X1, &o.Y1)
		xfPoint(t, &o.X2, &o.Y2)
	case *eagle.Hole:
		xfPoint(t, &o.X, &o.Y)
	case *eagle.Pad:
		xfPoint(t, &o.X, &o.Y)
		// Pads don't mirror.
		o.Rot = xfRot(t, o.Rot)
		o.Rot.Mirror = false
	case *eagle.Smd:
		xfPoint(t, &o.X, &o.Y)
		o.Rot = xfRot(t, o.Rot)
		// A mirrored SMD goes to the other side, turned like a pin.
		if o.Rot.Mirror {
			o.Rot.Mirror = false
			o.Rot.Angle = geom.NormDeg(180 - o.Rot.Angle)
		}
		if flip {
			o.Layer = oppositeLayer(o.Layer)
		}
	case *eagle.Pin:
		xfPoint(t, &o.X, &o.Y)
		o.Rot = xfRot(t, o.Rot)
		// Pins are lines and cannot be mirrored: a mirrored pin at angle
		// a points the same way as an unmirrored one at 180-a.
		if o.Rot.Mirror {
			o.Rot.Mirror = false
			o.Rot.Angle = geom.NormDeg(180 - o.Rot.Angle)
		}
	case *eagle.Instance:
		xfPoint(t, &o.X, &o.Y)
		o.Rot = xfRot(t, o.Rot)
		for _, a := range o.Attributes {
			applyXform(a, t)
		}
	case *eagle.Moduleinst:
		xfPoint(t, &o.X, &o.Y)
		o.Rot = xfRot(t, o.Rot)
		for _, a := range o.Attributes {
			applyXform(a, t)
		}
	case *eagle.Element:
		xfPoint(t, &o.X, &o.Y)
		o.Rot = xfRot(t, o.Rot)
		for _, a := range o.Attributes {
			applyXform(a, t)
			// A mirrored element moves to the other side of the board,
			// and its smashed texts go with it.
			if flip && a.Layer.Set {
				a.Layer.V = oppositeLayer(a.Layer.V)
			}
		}
	case *eagle.Via:
		xfPoint(t, &o.X, &o.Y)
	case *eagle.Gate:
		xfPoint(t, &o.X, &o.Y)
	case *eagle.Junction:
		xfPoint(t, &o.X, &o.Y)
	case *eagle.Label:
		xfPoint(t, &o.X, &o.Y)
		o.Rot = xfRot(t, o.Rot)
	case *eagle.Attribute:
		if o.X.Set {
			x, y := o.X.V, o.Y.Or(0)
			xfPoint(t, &x, &y)
			o.X, o.Y = eagle.Some(x), eagle.Some(y)
		}
		o.Rot = xfRot(t, o.Rot)
	case *eagle.Dimension:
		xfPoint(t, &o.X1, &o.Y1)
		xfPoint(t, &o.X2, &o.Y2)
		xfPoint(t, &o.X3, &o.Y3)
	case *eagle.Spline:
		for _, v := range o.Vertexes {
			xfPoint(t, &v.X, &v.Y)
		}
	}
}

// --- Part connection points ---------------------------------------------------

// connPoint is a pin or pad of a part with its world position.
type connPoint struct {
	name string
	at   geom.Pt
}

// instancePins returns the world positions of an instance's pins.
func (e *Editor) instancePins(in *eagle.Instance) []connPoint {
	sym := e.instanceSymbol(in)
	if sym == nil {
		return nil
	}
	t := geom.Placement(in.X.MM(), in.Y.MM(), in.Rot.Mirror, in.Rot.Angle)
	var out []connPoint
	for _, it := range sym.Items {
		if p, ok := it.(*eagle.Pin); ok {
			out = append(out, connPoint{p.Name, t.Apply(pt(p.X, p.Y))})
		}
	}
	return out
}

// instanceSymbol finds the symbol used by an instance.
func (e *Editor) instanceSymbol(in *eagle.Instance) *eagle.Symbol {
	sch := e.File.Drawing.Schematic
	if sch == nil || sch.Parts == nil || sch.Libraries == nil {
		return nil
	}
	var part *eagle.Part
	for _, p := range sch.Parts.Parts {
		if p.Name == in.Part {
			part = p
		}
	}
	if part == nil {
		return nil
	}
	lib := findLibrary(sch.Libraries, part.Library, part.LibraryUrn)
	if lib == nil || lib.Devicesets == nil || lib.Symbols == nil {
		return nil
	}
	for _, ds := range lib.Devicesets.Devicesets {
		if ds.Name != part.Deviceset || ds.Gates == nil {
			continue
		}
		for _, g := range ds.Gates.Gates {
			if g.Name == in.Gate {
				for _, s := range lib.Symbols.Symbols {
					if s.Name == g.Symbol {
						return s
					}
				}
			}
		}
	}
	return nil
}

func findLibrary(ls *eagle.Libraries, name, urn string) *eagle.Library {
	var byName *eagle.Library
	for _, l := range ls.Libraries {
		if l.Name.Or("") == name {
			if l.Urn == urn {
				return l
			}
			if byName == nil {
				byName = l
			}
		}
	}
	return byName
}

// elementPads returns the world positions of an element's pads and SMDs.
func (e *Editor) elementPads(el *eagle.Element) []connPoint {
	b := e.File.Drawing.Board
	if b == nil || b.Libraries == nil {
		return nil
	}
	lib := findLibrary(b.Libraries, el.Library, el.LibraryUrn)
	if lib == nil || lib.Packages == nil {
		return nil
	}
	var pkg *eagle.Package
	for _, p := range lib.Packages.Packages {
		if p.Name == el.Package {
			pkg = p
		}
	}
	if pkg == nil {
		return nil
	}
	t := geom.Placement(el.X.MM(), el.Y.MM(), el.Rot.Mirror, el.Rot.Angle)
	var out []connPoint
	for _, it := range pkg.Items {
		switch o := it.(type) {
		case *eagle.Pad:
			out = append(out, connPoint{o.Name, t.ApplyTrunc(pt(o.X, o.Y))})
		case *eagle.Smd:
			out = append(out, connPoint{o.Name, t.ApplyTrunc(pt(o.X, o.Y))})
		}
	}
	return out
}

// dragConnected moves the ends of net wires (schematic) or signal wires
// (board) that sit on a part's connection points from their old to their
// new positions.
func (e *Editor) dragConnected(before, after []connPoint) {
	e.dragConnectedExcept(before, after, nil)
}

// dragConnectedExcept is dragConnected skipping the wires in skip.
func (e *Editor) dragConnectedExcept(before, after []connPoint, skip map[any]bool) {
	if len(before) == 0 || len(before) != len(after) {
		return
	}
	// Each end is matched against the old positions once, so pins that
	// swap places (mirroring) do not move an end twice.
	moveEnd := func(x, y *eagle.Coord) {
		p := pt(*x, *y)
		for i, c := range before {
			if p.Eq(c.at, 1e-6) {
				*x, *y = coord(after[i].at.X), coord(after[i].at.Y)
				return
			}
		}
	}
	moveEnds := func(w *eagle.Wire) {
		if skip[w] {
			return
		}
		moveEnd(&w.X1, &w.Y1)
		moveEnd(&w.X2, &w.Y2)
	}
	switch e.Kind {
	case Schematic:
		sh := e.sheet()
		if sh == nil || sh.Nets == nil {
			return
		}
		for _, n := range sh.Nets.Nets {
			for _, s := range n.Segments {
				for _, it := range s.Items {
					switch o := it.(type) {
					case *eagle.Wire:
						moveEnds(o)
					case *eagle.Junction:
						// A junction of the group moves with it, once.
						if !skip[o] {
							moveEnd(&o.X, &o.Y)
						}
					}
				}
			}
		}
	case Board:
		b := e.File.Drawing.Board
		if b.Signals == nil {
			return
		}
		for _, s := range b.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok {
					moveEnds(w)
				}
			}
		}
	}
}

// partConn returns the connection points of a part object (or nil).
func (e *Editor) partConn(obj any) []connPoint {
	switch o := obj.(type) {
	case *eagle.Instance:
		return e.instancePins(o)
	case *eagle.Moduleinst:
		return e.moduleinstPorts(o)
	case *eagle.Element:
		return e.elementPads(o)
	}
	return nil
}

// transformRef applies t to an object, dragging connected wires of parts.
func (e *Editor) transformRef(r Ref, t geom.Xform) {
	if e.moveDisconnects() {
		moves := e.disconnectPoints(r, func() { applyXform(r.Obj, t) })
		e.disconnectAirwires(moves, r.Obj)
		return
	}
	if mi, ok := r.Obj.(*eagle.Moduleinst); ok {
		// Bus ports drag the bus wires ending on them.
		bb := e.busPorts(mi)
		defer func() { e.dragBusWires(bb, e.busPorts(mi)) }()
	}
	before := e.partConn(r.Obj)
	applyXform(r.Obj, t)
	if before != nil {
		after := e.partConn(r.Obj)
		var bends []padTrack
		if el, ok := r.Obj.(*eagle.Element); ok && isTranslation(t) {
			before, after, bends = e.trackEnds(el, before, after)
		}
		e.dragConnected(before, after)
		for _, b := range bends {
			e.bendPadTrack(b)
		}
	}
	if in, ok := r.Obj.(*eagle.Instance); ok {
		e.connectPins(in)
	}
}

// ptMove is a point of a signal an object left: from where to where.
type ptMove struct {
	sig      *eagle.Signal
	from, to geom.Pt
	pad      bool // an element's pad (its airwires go with it)
}

// disconnectPoints runs move, which moves r's object alone (MOVE's
// Disconnect), and returns the points of signals it left: an element's
// pads, a via, a wire's ends.
func (e *Editor) disconnectPoints(r Ref, move func()) []ptMove {
	var out []ptMove
	switch o := r.Obj.(type) {
	case *eagle.Element:
		before := e.elementPads(o)
		move()
		after := e.elementPads(o)
		if len(after) != len(before) {
			return nil
		}
		for i, c := range before {
			if s := e.padSignal(o.Name, c.name); s != nil {
				out = append(out, ptMove{s, c.at, after[i].at, true})
			}
		}
		return out
	case *eagle.Via:
		s, _ := r.Owner.(*eagle.Signal)
		a := pt(o.X, o.Y)
		move()
		return []ptMove{{sig: s, from: a, to: pt(o.X, o.Y)}}
	case *eagle.Wire:
		s, _ := r.Owner.(*eagle.Signal)
		a, b := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
		move()
		return []ptMove{{sig: s, from: a, to: pt(o.X1, o.Y1)}, {sig: s, from: b, to: pt(o.X2, o.Y2)}}
	}
	move()
	return nil
}

// padSignal is the signal an element's pad is a contact of.
func (e *Editor) padSignal(el, pad string) *eagle.Signal {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return nil
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if c, ok := it.(*eagle.Contactref); ok && c.Element == el && c.Pad == pad {
				return s
			}
		}
	}
	return nil
}

// disconnectAirwires is MOVE's Disconnect for the airwires, as Eagle's:
// the signals are not worked out again. Each point the object left gets an airwire to where it went
// for each track end, via or pad of its signal still there (two tracks
// ending there: two airwires), written without an extent; airwires that
// ended on a moved pad go with it.
func (e *Editor) disconnectAirwires(moves []ptMove, self any) {
	if e.sigBefore == nil {
		e.noteSignals()
	}
	for _, m := range moves {
		if m.sig == nil || m.from.Eq(m.to, 1e-9) {
			continue
		}
		n := 0
		for _, it := range m.sig.Items {
			if it == self {
				continue
			}
			switch o := it.(type) {
			case *eagle.Wire:
				if o.Layer == 19 {
					if m.pad {
						moveWireEnd(o, m.from, m.to)
					}
					continue
				}
				if pt(o.X1, o.Y1).Eq(m.from, 1e-6) {
					n++
				}
				if pt(o.X2, o.Y2).Eq(m.from, 1e-6) {
					n++
				}
			case *eagle.Via:
				if pt(o.X, o.Y).Eq(m.from, 1e-6) {
					n++
				}
			case *eagle.Contactref:
				if m.pad {
					continue
				}
				if el := e.elementByName(o.Element); el != nil {
					for _, c := range e.elementPads(el) {
						if c.name == o.Pad && c.at.Eq(m.from, 1e-6) {
							n++
						}
					}
				}
			}
		}
		for i := 0; i < n; i++ {
			w := eagle.NewWire()
			w.X1, w.Y1, w.X2, w.Y2 = coord(m.from.X), coord(m.from.Y), coord(m.to.X), coord(m.to.Y)
			w.Layer = 19
			m.sig.Items = append(m.sig.Items, w)
		}
		// Not worked out again at the operation's end.
		e.sigBefore[m.sig] = eagle.Clone(nonAirwires(m.sig.Items))
	}
}

// moveDisconnects reports whether MOVE's Disconnect is on (a board's MOVE):
// the object moves alone, the tracks attached stay where they are and
// airwires join them to it again (Eagle: a part, a via, a track).
func (e *Editor) moveDisconnects() bool {
	return e.Params.MoveDisconnect && e.Kind == Board && e.activeName == "MOVE"
}

func isTranslation(t geom.Xform) bool {
	return t.A == 1 && t.E == 1 && t.B == 0 && t.D == 0
}

// trackEnds extends the pad positions of an element that moves by a pure
// translation with the far ends of the tracks leaving its pads: Eagle
// carries such a track along whole (unless its far end sits on another
// pad), and whatever is attached at the far end follows.
func (e *Editor) trackEnds(el *eagle.Element, before, after []connPoint) ([]connPoint, []connPoint, []padTrack) {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil || len(before) != len(after) {
		return before, after, nil
	}
	var bends []padTrack
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	onPad := func(p geom.Pt) bool {
		for _, c := range sc.Contacts {
			if c.Element != el.Name && c.At.Eq(p, 1e-6) {
				return true
			}
		}
		return false
	}
	isOld := func(p geom.Pt) bool {
		for _, c := range before {
			if c.at.Eq(p, 1e-6) {
				return true
			}
		}
		return false
	}
	var xb, xa []connPoint
	for i, c := range before {
		d := after[i].at.Sub(c.at)
		for _, s := range b.Signals.Signals {
			for _, it := range s.Items {
				w, ok := it.(*eagle.Wire)
				if !ok || w.Layer < 1 || w.Layer > 16 {
					continue
				}
				p1, p2 := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
				var far geom.Pt
				switch {
				case p1.Eq(c.at, 1e-6) && !isOld(p2):
					far = p2
				case p2.Eq(c.at, 1e-6) && !isOld(p1):
					far = p1
				default:
					continue
				}
				if onPad(far) {
					// Held at both ends: the track is bent (bendPadTrack).
					if w.Curve == 0 {
						bends = append(bends, padTrack{s, w, far, far.Sub(c.at)})
					}
					continue
				}
				if w.Curve == 0 && e.slideTrackEnd(s, w, far, far.Add(d), far.Sub(c.at)) {
					continue
				}
				if w.Curve == 0 && e.slideTrackEndPast(s, w, far, far.Add(d), far.Sub(c.at)) {
					continue
				}
				if w.Curve == 0 && e.overshootBend(s, w, far, c.at, after[i].at) {
					continue
				}
				xb = append(xb, connPoint{"", far})
				xa = append(xa, connPoint{"", far.Add(d)})
			}
		}
	}
	return append(before, xb...), append(after, xa...), bends
}

// slideTrackEnd moves the far end of a track leaving a moved element's pad
// along the one straight wire that continues there, so that both keep
// their directions (Eagle: tools/parity brd-mt3); false where the
// end has no such wire to slide along.
func (e *Editor) slideTrackEnd(s *eagle.Signal, w *eagle.Wire, far, moved, dir geom.Pt) bool {
	var next *eagle.Wire
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Via:
			if pt(o.X, o.Y).Eq(far, 1e-6) {
				return false
			}
		case *eagle.Wire:
			if o == w || o.Layer == 19 || !(pt(o.X1, o.Y1).Eq(far, 1e-6) || pt(o.X2, o.Y2).Eq(far, 1e-6)) {
				continue
			}
			if next != nil || o.Curve != 0 || o.Layer != w.Layer {
				return false
			}
			next = o
		}
	}
	if next == nil {
		return false
	}
	a, b := pt(next.X1, next.Y1), pt(next.X2, next.Y2)
	if b.Eq(far, 1e-6) {
		a, b = b, a
	}
	// a is the joint, b the continuing wire's other end.
	x, ok := lineCross(moved, dir, a, b.Sub(a))
	// The joint must stay within the continuing wire, and ahead of the
	// moved pad in the track's direction (else overshootBend).
	pad := moved.Sub(dir)
	if !ok || b.Sub(x).Dot(b.Sub(a)) <= 0 || x.Sub(pad).Dot(dir) <= 1e-9 {
		return false
	}
	moveWireEnd(next, far, x)
	moveWireEnd(w, far, x)
	return true
}

// onlyWireAt returns the one straight wire of s on layer with an end at p,
// other than skip; nil where there is none, several, an arc, or a via.
func onlyWireAt(s *eagle.Signal, p geom.Pt, skip *eagle.Wire, layer int) *eagle.Wire {
	var next *eagle.Wire
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Via:
			if pt(o.X, o.Y).Eq(p, 1e-6) {
				return nil
			}
		case *eagle.Wire:
			if o == skip || o.Layer == 19 || !(pt(o.X1, o.Y1).Eq(p, 1e-6) || pt(o.X2, o.Y2).Eq(p, 1e-6)) {
				continue
			}
			if next != nil || o.Curve != 0 || o.Layer != layer {
				return nil
			}
			next = o
		}
	}
	return next
}

// slideTrackEndPast handles a track whose far end cannot slide along the
// wire continuing there (it would have to run past that wire's end, or
// behind the moved pad) but can along the one after it: the wire between
// goes, and the track and that next wire meet where their lines cross
// (Eagle: tools/parity synth-brd-move-element, R1 moved (30 30), its RST
// track's vertical, diagonal and horizontal pieces become a vertical and
// a horizontal one).
func (e *Editor) slideTrackEndPast(s *eagle.Signal, w *eagle.Wire, far, moved, dir geom.Pt) bool {
	mid := onlyWireAt(s, far, w, w.Layer)
	if mid == nil {
		return false
	}
	f := pt(mid.X1, mid.Y1)
	if f.Eq(far, 1e-6) {
		f = pt(mid.X2, mid.Y2)
	}
	next := onlyWireAt(s, f, mid, w.Layer)
	if next == nil || next == w {
		return false
	}
	a, b := pt(next.X1, next.Y1), pt(next.X2, next.Y2)
	if b.Eq(f, 1e-6) {
		a, b = b, a
	}
	// The track may turn round at the pad (it ran down from R1's pad and
	// runs up after the move), but not shrink to nothing.
	x, ok := lineCross(moved, dir, a, b.Sub(a))
	pad := moved.Sub(dir)
	if !ok || b.Sub(x).Dot(b.Sub(a)) <= 0 || x.Eq(pad, 1e-9) {
		return false
	}
	for i, it := range s.Items {
		if it == eagle.Elem(mid) {
			s.Items = append(s.Items[:i], s.Items[i+1:]...)
			break
		}
	}
	moveWireEnd(next, f, x)
	moveWireEnd(w, far, x)
	return true
}

// overshootBend handles a track whose far end would have to slide past the
// end of the straight wire continuing there, or behind the moved pad, as
// Eagle does: the continuing wire goes, and from its far end F a piece
// runs horizontally or vertically and then one at 45 degrees into the
// moved pad. It reports whether it did that.
func (e *Editor) overshootBend(s *eagle.Signal, w *eagle.Wire, far, oldPad, newPad geom.Pt) bool {
	var next *eagle.Wire
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Via:
			if pt(o.X, o.Y).Eq(far, 1e-6) {
				return false
			}
		case *eagle.Wire:
			if o == w || o.Layer == 19 || !(pt(o.X1, o.Y1).Eq(far, 1e-6) || pt(o.X2, o.Y2).Eq(far, 1e-6)) {
				continue
			}
			if next != nil || o.Curve != 0 || o.Layer != w.Layer {
				return false
			}
			next = o
		}
	}
	if next == nil {
		return false
	}
	f := pt(next.X1, next.Y1)
	if f.Eq(far, 1e-6) {
		f = pt(next.X2, next.Y2)
	}
	span := newPad.Sub(f)
	dx, dy := math.Abs(span.X), math.Abs(span.Y)
	corner := f
	switch {
	case dx < 1e-9 || dy < 1e-9 || math.Abs(dx-dy) < 1e-9:
	case dx > dy:
		corner = geom.Pt{X: f.X + math.Copysign(dx-dy, span.X), Y: f.Y}
	default:
		corner = geom.Pt{X: f.X, Y: f.Y + math.Copysign(dy-dx, span.Y)}
	}
	// The continuing wire becomes the piece from F; the track's own wire the
	// piece from the moved pad (moved there with the element by the drag).
	next.X1, next.Y1, next.X2, next.Y2 = coord(f.X), coord(f.Y), coord(corner.X), coord(corner.Y)
	// From the pad (Eagle's), moved there by the drag.
	w.X1, w.Y1, w.X2, w.Y2 = coord(oldPad.X), coord(oldPad.Y), coord(corner.X), coord(corner.Y)
	if corner.Eq(f, 1e-9) {
		for i, it := range s.Items {
			if it == eagle.Elem(next) {
				s.Items = append(s.Items[:i], s.Items[i+1:]...)
				break
			}
		}
	}
	return true
}

// newPieceEnds orders the ends of a piece MOVE adds to a track: Eagle
// starts it at the end with the larger x, on a tie the larger y (tools/
// parity brd-mt5, -mt7, -mt8). The wire that stays keeps its direction.
func newPieceEnds(p, q geom.Pt) (geom.Pt, geom.Pt) {
	if q.X > p.X+1e-9 || (math.Abs(q.X-p.X) <= 1e-9 && q.Y > p.Y) {
		return q, p
	}
	return p, q
}

// padTrack is a straight track between a pad of a moved element and a pad
// that stays: the signal, the wire, its end that stays and the direction
// it had towards it.
type padTrack struct {
	sig *eagle.Signal
	w   *eagle.Wire
	far geom.Pt
	dir geom.Pt
}

// bendPadTrack bends a track stretched between a moved pad and one that
// stays, as Eagle's MOVE does (tools/parity brd-mt*): the track
// leaves the moved pad in the direction it had and a piece at a multiple
// of 45 degrees joins it to the pad that stays, or it runs straight from
// the moved pad and at 45 degrees into the other, whichever is shorter
// (the first on a tie). A track moved along itself stays straight.
func (e *Editor) bendPadTrack(t padTrack) {
	w, f := t.w, t.far
	p := pt(w.X1, w.Y1)
	if p.Eq(f, 1e-6) {
		p = pt(w.X2, w.Y2)
	}
	span := f.Sub(p)
	if span.Len() < 1e-9 || math.Abs(span.Cross(t.dir)) <= 1e-9*span.Len()*t.dir.Len() {
		return
	}
	// Keeping the direction.
	best, bestLen, found := geom.Pt{}, 0.0, false
	for k := 0; k < 8; k++ {
		a := float64(k) * math.Pi / 4
		v := geom.Pt{X: math.Round(math.Cos(a)*1e9) / 1e9, Y: math.Round(math.Sin(a)*1e9) / 1e9}
		x, ok := lineCross(p, t.dir, f, v)
		if !ok || x.Sub(p).Dot(t.dir) <= 1e-9 || x.Sub(f).Dot(v) <= 1e-9 {
			continue
		}
		if l := x.Dist(p) + x.Dist(f); !found || l < bestLen-1e-9 {
			best, bestLen, found = x, l, true
		}
	}
	// Straight, then at 45 degrees.
	dx, dy := math.Abs(span.X), math.Abs(span.Y)
	var oct geom.Pt
	switch {
	case dx < 1e-9 || dy < 1e-9 || math.Abs(dx-dy) < 1e-9:
		oct = p // straight as it is
	case dx > dy:
		oct = geom.Pt{X: p.X + math.Copysign(dx-dy, span.X), Y: p.Y}
	default:
		oct = geom.Pt{X: p.X, Y: p.Y + math.Copysign(dy-dx, span.Y)}
	}
	octLen := oct.Dist(p) + oct.Dist(f)
	keep := found && bestLen <= octLen+1e-9
	if !keep {
		if oct == p {
			return
		}
		best = oct
	}
	// The wire stays at the pad that stays; a new one runs to the moved pad.
	moveWireEnd(w, p, best)
	n := eagle.NewWire()
	*n = *w
	a, b := newPieceEnds(p, best)
	n.X1, n.Y1, n.X2, n.Y2 = coord(a.X), coord(a.Y), coord(b.X), coord(b.Y)
	for i, it := range t.sig.Items {
		if it == eagle.Elem(w) {
			t.sig.Items = append(t.sig.Items[:i+1], append([]eagle.Elem{n}, t.sig.Items[i+1:]...)...)
			break
		}
	}
}

// findByName resolves a name given to MOVE, ROTATE, DELETE...: a part
// (schematic instance "PART" or "PARTGATE"), an element, or an attribute
// "PART>ATTR".
func (e *Editor) findByName(name string) (Ref, bool) {
	part, attr, hasAttr := strings.Cut(name, ">")
	var found Ref
	ok := false
	e.eachObject(func(r Ref) {
		if ok {
			return
		}
		switch o := r.Obj.(type) {
		case *eagle.Instance:
			if !hasAttr && (strings.EqualFold(o.Part, part) || strings.EqualFold(o.Part+o.Gate, part)) {
				found, ok = r, true
			}
		case *eagle.Element:
			if !hasAttr && strings.EqualFold(o.Name, part) {
				found, ok = r, true
			}
		case *eagle.Moduleinst:
			if !hasAttr && strings.EqualFold(o.Name, part) {
				found, ok = r, true
			}
		case *eagle.Attribute:
			if !hasAttr {
				return
			}
			var owner string
			switch p := r.Owner.(type) {
			case *eagle.Moduleinst:
				owner = p.Name
			case *eagle.Instance:
				owner = p.Part
			case *eagle.Element:
				owner = p.Name
			}
			if strings.EqualFold(owner, part) && strings.EqualFold(o.Name, attr) {
				found, ok = r, true
			}
		case *eagle.Pad:
			if !hasAttr && strings.EqualFold(o.Name, part) {
				found, ok = r, true
			}
		case *eagle.Smd:
			if !hasAttr && strings.EqualFold(o.Name, part) {
				found, ok = r, true
			}
		case *eagle.Pin:
			if !hasAttr && strings.EqualFold(o.Name, part) {
				found, ok = r, true
			}
		}
	})
	return found, ok
}

// refOrigin is the point an object is grabbed at when selected by name.
func refOrigin(r Ref) geom.Pt {
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		return pt(o.X, o.Y)
	case *eagle.Moduleinst:
		return pt(o.X, o.Y)
	case *eagle.Element:
		return pt(o.X, o.Y)
	case *eagle.Attribute:
		return pt(o.X.V, o.Y.Or(0))
	case *eagle.Pad:
		return pt(o.X, o.Y)
	case *eagle.Smd:
		return pt(o.X, o.Y)
	case *eagle.Pin:
		return pt(o.X, o.Y)
	case *eagle.Text:
		return pt(o.X, o.Y)
	case *eagle.Circle:
		return pt(o.X, o.Y)
	case *eagle.Hole:
		return pt(o.X, o.Y)
	case *eagle.Via:
		return pt(o.X, o.Y)
	case *eagle.Junction:
		return pt(o.X, o.Y)
	case *eagle.Label:
		return pt(o.X, o.Y)
	case *eagle.Rectangle:
		return geom.Pt{X: (o.X1.MM() + o.X2.MM()) / 2, Y: (o.Y1.MM() + o.Y2.MM()) / 2}
	case *eagle.Wire:
		return geom.Pt{X: (o.X1.MM() + o.X2.MM()) / 2, Y: (o.Y1.MM() + o.Y2.MM()) / 2}
	}
	return geom.Pt{}
}

// endFixed reports whether a wire end at p sits on a part's pin (schematic)
// or pad (board); such ends cannot be moved.
func (e *Editor) endFixed(p geom.Pt) bool {
	switch e.Kind {
	case Schematic:
		sh := e.sheet()
		if sh == nil || sh.Instances == nil {
			return false
		}
		for _, in := range sh.Instances.Instances {
			for _, c := range e.instancePins(in) {
				if c.at.Eq(p, 1e-6) {
					return true
				}
			}
		}
	case Board:
		b := e.File.Drawing.Board
		if b.Elements == nil {
			return false
		}
		for _, el := range b.Elements.Elements {
			for _, c := range e.elementPads(el) {
				if c.at.Eq(p, 1e-6) {
					return true
				}
			}
		}
	}
	return false
}

// oppositeLayer returns the board layer on the other side for mirrored
// objects: copper 1 and 16, and the top/bottom pairs from 21 to 52.
func oppositeLayer(l int) int {
	switch {
	case l == 1:
		return 16
	case l == 16:
		return 1
	case l >= 21 && l <= 52 && l != 46 && l != 47 && l != 48 && l != 49 && l != 50:
		// Pairs: 21/22 tPlace/bPlace ... 51/52 tDocu/bDocu.
		if l%2 == 1 {
			return l + 1
		}
		return l - 1
	}
	return l
}
