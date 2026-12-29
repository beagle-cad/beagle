package editor

import (
	"beagle/internal/autoroute"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// smoothAt is QROUTESMOOTH's click: the wire sequence through the picked
// wire (on its layer, between pads, vias and branchings) is routed again
// on that layer by the quick router and replaced when the new track has
// fewer bends (or as many and is shorter).
func (e *Editor) smoothAt(p geom.Pt) error {
	h, ok := e.Pick(p, func(r Ref) bool {
		w, isWire := r.Obj.(*eagle.Wire)
		_, isSig := r.Owner.(*eagle.Signal)
		return isWire && isSig && w.Layer >= 1 && w.Layer <= 16
	})
	if !ok {
		return nil
	}
	s, w := h.Owner.(*eagle.Signal), h.Obj.(*eagle.Wire)
	chain, ends := e.wireChain(s, w)
	if len(chain) < 2 || len(ends) != 2 {
		return nil // nothing to straighten
	}
	in := map[*eagle.Wire]bool{}
	oldLen := 0.0
	for _, c := range chain {
		in[c] = true
		oldLen += pt(c.X1, c.Y1).Dist(pt(c.X2, c.Y2))
	}
	// Both ends must hold on to other copper.
	for _, at := range ends {
		if !e.copperBesides(s, in, at) {
			return nil
		}
	}
	b := e.File.Drawing.Board
	orig := signalItems(b)
	var rest []eagle.Elem
	for _, it := range s.Items {
		if x, ok := it.(*eagle.Wire); ok && in[x] {
			continue
		}
		rest = append(rest, it)
	}
	s.Items = rest
	res, err := e.quickTry(autoroute.QuickOptions{
		Conns:  []autoroute.QuickConn{{Signal: s.Name, From: ends[0], To: ends[1]}},
		Layer:  w.Layer,
		Layers: []int{w.Layer},
		Width:  w.Width.MM(),
	})
	if err != nil {
		putItems(orig)
		return err
	}
	var added []*eagle.Wire
	for _, it := range s.Items[len(rest):] {
		if x, ok := it.(*eagle.Wire); ok {
			added = append(added, x)
		}
	}
	newLen := 0.0
	for _, x := range added {
		newLen += pt(x.X1, x.Y1).Dist(pt(x.X2, x.Y2))
	}
	better := len(added) < len(chain) || (len(added) == len(chain) && newLen < oldLen-1e-6)
	if res.Routed == 0 || len(added) == 0 || !better {
		putItems(orig)
		return nil
	}
	smoothed := s.Items
	putItems(orig)
	e.Change()
	s.Items = smoothed
	e.ratsDirty = true
	return nil
}

// wireChain returns the wires joined to w on its layer up to contacts,
// vias and branchings (as RIPUP takes them), and the chain's two ends.
func (e *Editor) wireChain(s *eagle.Signal, w *eagle.Wire) ([]*eagle.Wire, []geom.Pt) {
	type key [2]eagle.Coord
	stops := map[key]bool{}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	for _, ct := range sc.Contacts {
		stops[key{coord(ct.At.X), coord(ct.At.Y)}] = true
	}
	ends := map[key]int{}
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Via:
			stops[key{o.X, o.Y}] = true
		case *eagle.Wire:
			if o.Layer >= 1 && o.Layer <= 16 {
				ends[key{o.X1, o.Y1}]++
				ends[key{o.X2, o.Y2}]++
			}
		}
	}
	in := map[*eagle.Wire]bool{w: true}
	chain := []*eagle.Wire{w}
	for i := 0; i < len(chain); i++ {
		cur := chain[i]
		for _, k := range []key{{cur.X1, cur.Y1}, {cur.X2, cur.Y2}} {
			if stops[k] || ends[k] != 2 {
				continue
			}
			for _, it := range s.Items {
				o, ok := it.(*eagle.Wire)
				if !ok || in[o] || o.Layer != cur.Layer || o.Curve != 0 {
					continue
				}
				if (key{o.X1, o.Y1}) == k || (key{o.X2, o.Y2}) == k {
					in[o] = true
					chain = append(chain, o)
				}
			}
		}
	}
	// The ends are the points only one wire of the chain reaches.
	cnt := map[key]int{}
	for _, c := range chain {
		if c.Curve != 0 {
			return nil, nil // arcs are left alone
		}
		cnt[key{c.X1, c.Y1}]++
		cnt[key{c.X2, c.Y2}]++
	}
	var out []geom.Pt
	for _, c := range chain {
		for _, k := range []key{{c.X1, c.Y1}, {c.X2, c.Y2}} {
			if cnt[k] == 1 {
				out = append(out, pt(k[0], k[1]))
			}
		}
	}
	return chain, out
}

// copperBesides tells whether a point of a signal holds a contact, a via
// or a wire end other than the given wires.
func (e *Editor) copperBesides(s *eagle.Signal, skip map[*eagle.Wire]bool, at geom.Pt) bool {
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Via:
			if pt(o.X, o.Y).Eq(at, 1e-6) {
				return true
			}
		case *eagle.Wire:
			if skip[o] || o.Layer < 1 || o.Layer > 16 {
				continue
			}
			if pt(o.X1, o.Y1).Eq(at, 1e-6) || pt(o.X2, o.Y2).Eq(at, 1e-6) {
				return true
			}
		}
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	for _, ct := range sc.Contacts {
		if ct.At.Eq(at, 1e-6) && e.signalOfContact(ct.Element, ct.Pad) == s {
			return true
		}
	}
	return false
}
