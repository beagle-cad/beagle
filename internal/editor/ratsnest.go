package editor

import (
	"reflect"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/pour"
	"beagle/internal/scene"
)

// contactAirwires adds the airwires of the signal of the pad or smd at p
// when the signal has none (a board written without them): it reports
// whether it added any.
func (e *Editor) contactAirwires(p geom.Pt) bool {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return false
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	var sig *eagle.Signal
	bd := e.pickTolerance()
	for _, c := range sc.Contacts {
		if d := c.At.Dist(p); d <= bd {
			if s := e.signalOfContact(c.Element, c.Pad); s != nil {
				sig, bd = s, d
			}
		}
	}
	if sig == nil {
		return false
	}
	for _, it := range sig.Items {
		if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
			return false
		}
	}
	added := false
	for _, a := range scene.Airwires(b, sc) {
		if a.Signal != sig {
			continue
		}
		w := eagle.NewWire()
		w.X1, w.Y1, w.X2, w.Y2 = coord(a.B.X), coord(a.B.Y), coord(a.A.X), coord(a.A.Y)
		w.Layer = 19
		w.Extent = eagle.Some(strconv.Itoa(a.Extent[0]) + "-" + strconv.Itoa(a.Extent[1]))
		sig.Items = append(sig.Items, w)
		added = true
	}
	return added
}

// nonAirwires returns a signal's items other than its airwires.
func nonAirwires(items []eagle.Elem) []eagle.Elem {
	var out []eagle.Elem
	for _, it := range items {
		if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
			continue
		}
		out = append(out, it)
	}
	return out
}

// noteSignals records the board's signals as they are before the first
// change of an operation.
func (e *Editor) noteSignals() {
	if e.sigBefore != nil || e.File == nil || e.File.Drawing == nil {
		return
	}
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return
	}
	e.sigBefore = map[*eagle.Signal][]eagle.Elem{}
	for _, s := range b.Signals.Signals {
		e.sigBefore[s] = eagle.Clone(nonAirwires(s.Items))
	}
}

// updateAirwires recomputes the airwires stored in the board's signals
// (wires on layer 19), as Eagle does after a change: only for the signals
// the operation changed (their tracks, vias, polygons or contacts); the
// others keep the airwires stored, which may have been made with the
// polygons poured (tools/parity synth-air-*, synth-brd-line-top).
func (e *Editor) updateAirwires() {
	e.updateAirwiresOf(e.sigBefore)
}

// allAirwiresNext makes the operation's end recompute every signal's
// airwires, changed or not (a ratsnest).
func (e *Editor) allAirwiresNext() {
	e.ratsDirty = true
	e.sigBefore = map[*eagle.Signal][]eagle.Elem{}
}

// updateAllAirwires recomputes every signal's airwires (RATSNEST).
func (e *Editor) updateAllAirwires() { e.updateAirwiresOf(nil) }

func (e *Editor) updateAirwiresOf(before map[*eagle.Signal][]eagle.Elem) {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return
	}
	keep := map[*eagle.Signal]bool{}
	if before != nil {
		for _, s := range b.Signals.Signals {
			if was, ok := before[s]; ok && reflect.DeepEqual(was, nonAirwires(s.Items)) {
				keep[s] = true
			}
		}
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	if e.poured {
		// Poured polygons connect what they reach.
		pour.Apply(sc, b, pour.Board(b, sc, nil))
	}
	for _, s := range b.Signals.Signals {
		if keep[s] {
			continue
		}
		items := s.Items[:0]
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
				continue
			}
			items = append(items, it)
		}
		s.Items = items
	}
	for _, a := range scene.AirwiresLoose(b, sc, e.looseCorners) {
		if keep[a.Signal] {
			continue
		}
		w := eagle.NewWire()
		// Eagle writes the newly connected end first, then the tree end.
		w.X1, w.Y1, w.X2, w.Y2 = coord(a.B.X), coord(a.B.Y), coord(a.A.X), coord(a.A.Y)
		w.Layer = 19
		w.Extent = eagle.Some(strconv.Itoa(a.Extent[0]) + "-" + strconv.Itoa(a.Extent[1]))
		a.Signal.Items = append(a.Signal.Items, w)
	}
}

// refreshAirwireExtents sets the layer span of the stored airwires whose
// ends lie on pads, SMDs or vias, after a part changed sides: Eagle keeps
// the airwires as they run and gives them the new span ("16-16" between a
// bottom SMD and a via, "1-16" between SMDs on both sides; tools/parity
// cref-c, mirror-airwire).
//
// Only airwires with an end on one of the elements named are looked at;
// an end where contacts of both sides lie (an edge connector's fingers)
// is left alone unless one of them is the element's.
func (e *Editor) refreshAirwireExtents(elements map[string]bool) {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	const eps = 1e-4
	touched := func(p geom.Pt) bool {
		for i := range sc.Contacts {
			if c := &sc.Contacts[i]; elements[c.Element] && c.At.Dist(p) <= eps {
				return true
			}
		}
		return false
	}
	span := func(s *eagle.Signal, p geom.Pt) (lo, hi int, ok bool) {
		side := func(c *scene.Contact) (int, int) {
			switch {
			case c.Through || (c.Top && c.Bottom):
				return 1, 16
			case c.Top:
				return 1, 1
			}
			return 16, 16
		}
		n := 0
		for i := range sc.Contacts {
			c := &sc.Contacts[i]
			if c.At.Dist(p) > eps || e.signalOfContact(c.Element, c.Pad) != s {
				continue
			}
			l, h := side(c)
			if elements[c.Element] {
				return l, h, true
			}
			if n > 0 && (l != lo || h != hi) {
				return 0, 0, false // both sides here: not known which
			}
			lo, hi, n = l, h, n+1
		}
		if n > 0 {
			return lo, hi, true
		}
		for _, it := range s.Items {
			if v, ok := it.(*eagle.Via); ok && pt(v.X, v.Y).Dist(p) <= eps {
				lo, hi = 1, 16
				if a, b, found := strings.Cut(v.Extent, "-"); found {
					if x, err := strconv.Atoi(a); err == nil {
						lo = x
					}
					if x, err := strconv.Atoi(b); err == nil {
						hi = x
					}
				}
				return lo, hi, true
			}
		}
		return 0, 0, false
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			w, ok := it.(*eagle.Wire)
			if !ok || w.Layer != 19 || (!touched(pt(w.X1, w.Y1)) && !touched(pt(w.X2, w.Y2))) {
				continue
			}
			a1, a2, okA := span(s, pt(w.X1, w.Y1))
			b1, b2, okB := span(s, pt(w.X2, w.Y2))
			if !okA || !okB {
				continue
			}
			// As scene.Airwires: a shared layer, else the two ends' first.
			lo, hi := max(a1, b1), min(a2, b2)
			if lo <= hi {
				hi = lo
			} else {
				lo, hi = min(a1, b1), max(a1, b1)
			}
			w.Extent = eagle.Some(strconv.Itoa(lo) + "-" + strconv.Itoa(hi))
		}
	}
}
