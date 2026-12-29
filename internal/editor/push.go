package editor

import (
	"math"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
)

// ROUTE's Push Obstacles, as Eagle 9.6.1's (the push-* cases named here are
// those of tools/refharness/uisteps/pushobst.py): a straight piece of the new route that runs alongside another signal's track too
// close pushes that track sideways, just far enough (S2 0.35 -> 0.4064 mm
// beside a 0.254 mm route with 6 mil clearance); a track behind it is
// pushed in turn (push-cascade); a wire joined to a pushed track keeps its
// direction and the joint slides along it (push-bent); a pushed track that
// meets a via dents round it (push-via); a track at an angle with a loose
// end too close is cut where it crosses the clear line and that end laid
// along it (push-angle). A push never leaves a clearance violation behind:
// where a track further on can't be pushed (an end held by a pad or via,
// copper that can't move, an angled track's end joined, a curved wire
// joined to it) the whole push is undone and the route walks around the
// first track as with Walkaround Obstacles (Eagle, push-held, follows the
// cursor's path instead: not matched).

// pushTracks pushes other signals' tracks on the layer out of the way of
// the route pts (wires of the given width). It reports whether it moved any.
func (e *Editor) pushTracks(sig *eagle.Signal, layer int, width float64, pts []geom.Pt) bool {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return false
	}
	moved := false
	for i := 0; i+1 < len(pts); i++ {
		if m, _ := e.pushFrom(sig, sig, layer, width, pts[i], pts[i+1], 0); m {
			moved = true
		}
	}
	if moved {
		e.ratsDirty = true
		e.rev++ // the walkaround's obstacles are stale
	}
	return moved
}

// pushClear is the clearance between tracks of two signals: the design
// rules' wire-wire distance or the net classes', the larger.
func (e *Editor) pushClear(a, b *eagle.Signal) float64 {
	ca, cb := 0, 0
	if a != nil {
		ca = a.Class
	}
	if b != nil {
		cb = b.Class
	}
	return math.Max(e.boardRules().Get("mdWireWire").MM(), rules.ClassClearance(e.File.Drawing.Board, ca, cb))
}

// pushDepth is how many tracks deep a push goes.
const pushDepth = 4

type pushCand struct {
	s *eagle.Signal
	w *eagle.Wire
}

// pushFrom pushes the tracks too close to the piece a-b of signal sig (root
// is the signal being routed). moved: a track moved. ok false: a track too
// close could not be pushed; at depth 0 that track stays (the route walks
// around it), further on the caller undoes its push.
func (e *Editor) pushFrom(root, sig *eagle.Signal, layer int, width float64, a, b geom.Pt, depth int) (moved, ok bool) {
	d := b.Sub(a)
	l := d.Len()
	if l < 1e-9 {
		return false, true
	}
	u := geom.Pt{X: d.X / l, Y: d.Y / l}
	// shiftFor: the push that takes w just clear of a-b, or ok false where
	// w is too close but not a straight track alongside.
	shiftFor := func(s *eagle.Signal, w *eagle.Wire) (o geom.Pt, close, ok bool) {
		p, q := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		need := width/2 + w.Width.MM()/2 + e.pushClear(sig, s)
		if segSegDist(a, b, p, q) >= need-1e-6 {
			return geom.Pt{}, false, true
		}
		v := q.Sub(p)
		if w.Curve != 0 || v.Len() < 1e-9 || math.Abs(u.Cross(v))/v.Len() > 1e-6 {
			return geom.Pt{}, true, false
		}
		ta, tb := p.Sub(a).Dot(u), q.Sub(a).Dot(u)
		if math.Max(ta, tb) <= 0 || math.Min(ta, tb) >= l {
			// Parallel, end to end: not alongside.
			return geom.Pt{}, true, false
		}
		off := u.Cross(p.Sub(a)) // signed distance of the track's line
		side := 1.0
		if off < 0 {
			side = -1
		}
		n := geom.Pt{X: -u.Y * side, Y: u.X * side}
		shift := need - math.Abs(off)
		if shift <= 1e-9 {
			return geom.Pt{}, false, true
		}
		return n.Scale(shift), true, true
	}
	// The tracks too close, collected before any moves (a push changes the
	// item lists).
	var cands []pushCand
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		if s == sig {
			continue
		}
		for _, it := range s.Items {
			w, isW := it.(*eagle.Wire)
			if !isW || w.Layer != layer {
				continue
			}
			_, close, can := shiftFor(s, w)
			if close && !can && s != root && depth < pushDepth {
				_, _, _, can = e.angledClip(sig, s, w, a, u, l, width, layer)
			}
			switch {
			case !close:
			case depth > 0 && (!can || s == root || depth >= pushDepth):
				// Further on, a track that can't be pushed (or the route's
				// own) fails the push before it.
				return false, false
			case can:
				cands = append(cands, pushCand{s, w})
			}
		}
	}
	ok = true
	for _, c := range cands {
		if !hasItem(c.s, c.w) {
			continue
		}
		// Again: an earlier push may have moved it.
		o, close, can := shiftFor(c.s, c.w)
		if !close {
			continue
		}
		if can && e.pushWire(root, c.s, c.w, o, layer, depth) {
			moved = true
			continue
		}
		if !can && e.pushAngled(root, sig, c.s, c.w, a, u, l, width, layer, depth) {
			moved = true
			continue
		}
		if depth > 0 {
			return moved, false
		}
		ok = false
	}
	return moved, ok
}

func hasItem(s *eagle.Signal, w *eagle.Wire) bool {
	for _, it := range s.Items {
		if it == eagle.Elem(w) {
			return true
		}
	}
	return false
}

// pushSnap is the board's signals as they were before a push: the item
// lists and every wire's value (wires keep their identity on restore).
type pushSnap struct {
	items map[*eagle.Signal][]eagle.Elem
	wires map[*eagle.Wire]eagle.Wire
}

func (e *Editor) pushSnapshot() *pushSnap {
	sn := &pushSnap{items: map[*eagle.Signal][]eagle.Elem{}, wires: map[*eagle.Wire]eagle.Wire{}}
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		sn.items[s] = append([]eagle.Elem(nil), s.Items...)
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok {
				sn.wires[w] = *w
			}
		}
	}
	return sn
}

func (sn *pushSnap) restore() {
	for s, items := range sn.items {
		s.Items = items
	}
	for w, v := range sn.wires {
		*w = v
	}
}

// changed are s's wires on the layer that are new or differ from the
// snapshot.
func (sn *pushSnap) changed(s *eagle.Signal, layer int) []*eagle.Wire {
	var out []*eagle.Wire
	for _, it := range s.Items {
		w, ok := it.(*eagle.Wire)
		if !ok || w.Layer != layer {
			continue
		}
		if v, had := sn.wires[w]; !had || v.X1 != w.X1 || v.Y1 != w.Y1 || v.X2 != w.X2 || v.Y2 != w.Y2 {
			out = append(out, w)
		}
	}
	return out
}

// pushWire moves w by o with the wires joined to it, pushing on whatever it
// then comes too close to; it leaves everything as it was and reports false
// where that can't be done without a clearance violation.
func (e *Editor) pushWire(root, s *eagle.Signal, w *eagle.Wire, o geom.Pt, layer int, depth int) bool {
	p, q := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	if e.heldAt(s, p, layer) || e.heldAt(s, q, layer) {
		return false
	}
	sn := e.pushSnapshot()
	fail := func() bool {
		sn.restore()
		return false
	}
	// The track's new line; each end goes where the wire joined there,
	// keeping its direction, meets it (the joint slides along it: Eagle,
	// pushobst push-bent), or straight across where none slides.
	np, nq := p.Add(o), q.Add(o)
	dir := q.Sub(p)
	var ok1, ok2 bool
	np, ok1 = e.rejoin(s, w, p, np, dir, layer)
	nq, ok2 = e.rejoin(s, w, q, nq, dir, layer)
	if !ok1 || !ok2 {
		return fail()
	}
	w.X1, w.Y1, w.X2, w.Y2 = coord(np.X), coord(np.Y), coord(nq.X), coord(nq.Y)
	// Fixed copper in the way: the pushed track walks round it there (a
	// dent round a via: Eagle, pushobst push-via); where it can't, no push.
	fixed := e.walkObstaclesFixed(s, layer, w.Width.MM())
	for _, h := range fixed {
		if !h.crosses(np, nq) {
			continue
		}
		path := walkPath(np, nq, fixed)
		if len(path) < 3 {
			return fail()
		}
		path = mergeCollinear(path)
		w.X1, w.Y1, w.X2, w.Y2 = coord(path[0].X), coord(path[0].Y), coord(path[1].X), coord(path[1].Y)
		var items []eagle.Elem
		for _, it := range s.Items {
			items = append(items, it)
			if it != eagle.Elem(w) {
				continue
			}
			for k := 1; k+1 < len(path); k++ {
				n := eagle.NewWire()
				*n = *w
				n.X1, n.Y1, n.X2, n.Y2 = coord(path[k].X), coord(path[k].Y), coord(path[k+1].X), coord(path[k+1].Y)
				items = append(items, n)
			}
		}
		s.Items = items
		break
	}
	// Every piece of s that moved: clear of fixed copper, and the tracks of
	// other signals it now comes too close to pushed in turn.
	for _, c := range sn.changed(s, layer) {
		a, b := pt(c.X1, c.Y1), pt(c.X2, c.Y2)
		if c != w {
			for _, h := range e.walkObstaclesFixed(s, layer, c.Width.MM()) {
				if h.crosses(a, b) {
					return fail()
				}
			}
		}
		if _, ok := e.pushFrom(root, s, layer, c.Width.MM(), a, b, depth+1); !ok {
			return fail()
		}
	}
	return true
}

// heldAt reports whether a track end at p on the layer can't move: a via,
// a pad, or an SMD on that layer is there.
func (e *Editor) heldAt(s *eagle.Signal, p geom.Pt, layer int) bool {
	for _, it := range s.Items {
		if v, ok := it.(*eagle.Via); ok && pt(v.X, v.Y).Eq(p, 1e-6) {
			return true
		}
	}
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil || b.Libraries == nil {
		return false
	}
	for _, el := range b.Elements.Elements {
		lib := findLibrary(b.Libraries, el.Library, el.LibraryUrn)
		if lib == nil || lib.Packages == nil {
			continue
		}
		for _, pkg := range lib.Packages.Packages {
			if pkg.Name != el.Package {
				continue
			}
			t := geom.Placement(el.X.MM(), el.Y.MM(), el.Rot.Mirror, el.Rot.Angle)
			for _, it := range pkg.Items {
				switch o := it.(type) {
				case *eagle.Pad:
					if t.ApplyTrunc(pt(o.X, o.Y)).Eq(p, 1e-6) {
						return true
					}
				case *eagle.Smd:
					sl := o.Layer
					if el.Rot.Mirror {
						sl = mirrorLayer(sl)
					}
					if sl == layer && t.ApplyTrunc(pt(o.X, o.Y)).Eq(p, 1e-6) {
						return true
					}
				}
			}
		}
	}
	return false
}

// rejoin moves the joint of w at p for the push that takes it to np on
// w's new line (direction dir): a single straight wire joined there keeps
// its direction and the joint slides along it to the new line (Eagle,
// pushobst push-bent); else the wires there are laid again from their far
// ends, straight and then at 45 degrees. It returns the joint's new place;
// false where a curved wire is joined there (not pushed).
func (e *Editor) rejoin(s *eagle.Signal, w *eagle.Wire, p, np, dir geom.Pt, layer int) (geom.Pt, bool) {
	var joined []*eagle.Wire
	for _, it := range s.Items {
		n, ok := it.(*eagle.Wire)
		if !ok || n == w || n.Layer != layer {
			continue
		}
		if pt(n.X1, n.Y1).Eq(p, 1e-6) || pt(n.X2, n.Y2).Eq(p, 1e-6) {
			if n.Curve != 0 {
				return np, false
			}
			joined = append(joined, n)
		}
	}
	far := func(n *eagle.Wire) geom.Pt {
		if pt(n.X1, n.Y1).Eq(p, 1e-6) {
			return pt(n.X2, n.Y2)
		}
		return pt(n.X1, n.Y1)
	}
	if len(joined) == 1 {
		n := joined[0]
		f := far(n)
		if x, ok := lineCross(np, dir, f, p.Sub(f)); ok {
			moveWireEnd(n, p, x)
			return x, true
		}
	}
	var out []eagle.Elem
	for _, it := range s.Items {
		n, ok := it.(*eagle.Wire)
		isJoined := false
		for _, j := range joined {
			isJoined = isJoined || (ok && j == n)
		}
		if !isJoined {
			out = append(out, it)
			continue
		}
		f := far(n)
		span := np.Sub(f)
		dx, dy := math.Abs(span.X), math.Abs(span.Y)
		corner := f
		switch {
		case dx < 1e-9 || dy < 1e-9 || math.Abs(dx-dy) < 1e-9:
		case dx > dy:
			corner = geom.Pt{X: f.X + math.Copysign(dx-dy, span.X), Y: f.Y}
		default:
			corner = geom.Pt{X: f.X, Y: f.Y + math.Copysign(dy-dx, span.Y)}
		}
		n.X1, n.Y1 = coord(f.X), coord(f.Y)
		if corner.Eq(f, 1e-9) {
			n.X2, n.Y2 = coord(np.X), coord(np.Y)
			out = append(out, n)
			continue
		}
		n.X2, n.Y2 = coord(corner.X), coord(corner.Y)
		m := eagle.NewWire()
		*m = *n
		m.X1, m.Y1, m.X2, m.Y2 = coord(corner.X), coord(corner.Y), coord(np.X), coord(np.Y)
		out = append(out, n, m)
	}
	s.Items = out
	return np, true
}

// walkObstaclesFixed are walkObstacles without other signals' tracks: the
// copper a push can't move.
func (e *Editor) walkObstaclesFixed(sig *eagle.Signal, layer int, width float64) []walkHull {
	e.walkNoWires = true
	defer func() { e.walkNoWires = false }()
	return e.walkObstacles(sig, layer, width)
}

// angledClip: for a straight track at an angle to the piece from a
// (direction u, length l) with one end too close, that end, where it goes
// (onto the line just clear of the piece, straight across) and where the
// track crosses that line (Eagle, pushobst push-angle: S3's loose end
// 0.7 mm from S2 goes to 0.8128, a stub along the line to the 45 degree
// piece, cut there). ok false where the track can't be pushed so: curved,
// both ends too close, crossing the piece, the end beyond the piece's
// ends, or the end held or joined to other wires.
func (e *Editor) angledClip(sig, s *eagle.Signal, w *eagle.Wire, a, u geom.Pt, l, width float64, layer int) (near, to, x geom.Pt, ok bool) {
	if w.Curve != 0 {
		return
	}
	p, q := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	need := width/2 + w.Width.MM()/2 + e.pushClear(sig, s)
	dp, dq := u.Cross(p.Sub(a)), u.Cross(q.Sub(a))
	if dp*dq <= 0 {
		return
	}
	side := 1.0
	if dp < 0 {
		side, dp, dq = -1, -dp, -dq
	}
	if dp > dq {
		p, q, dp, dq = q, p, dq, dp
	}
	// p is the near end, q the far one.
	if dq < need-1e-6 || dp >= need-1e-6 {
		return
	}
	if t := p.Sub(a).Dot(u); t < -1e-9 || t > l+1e-9 {
		return
	}
	if e.heldAt(s, p, layer) {
		return
	}
	for _, it := range s.Items {
		if n, isW := it.(*eagle.Wire); isW && n != w && (pt(n.X1, n.Y1).Eq(p, 1e-6) || pt(n.X2, n.Y2).Eq(p, 1e-6)) {
			return
		}
	}
	nrm := geom.Pt{X: -u.Y * side, Y: u.X * side}
	t := (need - dp) / (dq - dp)
	return p, p.Add(nrm.Scale(need - dp)), p.Add(q.Sub(p).Scale(t)), true
}

// pushAngled cuts the track at an angle where it crosses the line clear of
// the piece and lays the part too close along that line (angledClip); the
// pieces that moved push on in turn. It leaves everything as it was and
// reports false where that can't be done without a clearance violation.
func (e *Editor) pushAngled(root, sig, s *eagle.Signal, w *eagle.Wire, a, u geom.Pt, l, width float64, layer, depth int) bool {
	near, to, x, ok := e.angledClip(sig, s, w, a, u, l, width, layer)
	if !ok {
		return false
	}
	sn := e.pushSnapshot()
	fail := func() bool {
		sn.restore()
		return false
	}
	// The wire keeps its direction: near end first, the stub then the cut
	// wire; or the cut wire then the stub.
	n := eagle.NewWire()
	*n = *w
	if pt(w.X1, w.Y1).Eq(near, 1e-9) {
		w.X1, w.Y1, w.X2, w.Y2 = coord(to.X), coord(to.Y), coord(x.X), coord(x.Y)
		n.X1, n.Y1 = coord(x.X), coord(x.Y)
	} else {
		w.X2, w.Y2 = coord(x.X), coord(x.Y)
		n.X1, n.Y1, n.X2, n.Y2 = coord(x.X), coord(x.Y), coord(to.X), coord(to.Y)
	}
	var items []eagle.Elem
	for _, it := range s.Items {
		items = append(items, it)
		if it == eagle.Elem(w) {
			items = append(items, n)
		}
	}
	s.Items = items
	for _, c := range sn.changed(s, layer) {
		a, b := pt(c.X1, c.Y1), pt(c.X2, c.Y2)
		for _, h := range e.walkObstaclesFixed(s, layer, c.Width.MM()) {
			if h.crosses(a, b) {
				return fail()
			}
		}
		if _, ok := e.pushFrom(root, s, layer, c.Width.MM(), a, b, depth+1); !ok {
			return fail()
		}
	}
	return true
}
