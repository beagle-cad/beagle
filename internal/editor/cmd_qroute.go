package editor

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"beagle/internal/autoroute"
	"beagle/internal/command"
	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

func init() {
	register("QROUTEAIRWIRE", func(e *Editor) Command { return &qrouteCmd{mode: qrAirwire} })
	register("QROUTESIGNAL", func(e *Editor) Command { return &qrouteCmd{mode: qrSignal} })
	register("QROUTEMULTI", func(e *Editor) Command { return &qrouteCmd{mode: qrMulti} })
	register("QROUTESMOOTH", func(e *Editor) Command { return &qrouteCmd{mode: qrSmooth} })
}

// The quick route commands route airwires at once with Beagle's quick
// router (autoroute.Quick): the track width is the ROUTE width, at least
// the net class's and the design rules' minimum; vias take the net class's
// drill (at least the minimum drill; the DRILL parameter is not used); the
// active layer is preferred, but a connection whose two ends share a layer
// stays on that layer when it can (as Eagle does). Nothing is ripped up.

type qrMode int

const (
	qrAirwire qrMode = iota
	qrSignal
	qrMulti
	qrSmooth
)

type qrouteCmd struct {
	mode qrMode
	// QROUTEMULTI: the start of the selection line being drawn, and the
	// signals selected so far.
	lineStart *geom.Pt
	selected  []*eagle.Signal
}

func (c *qrouteCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }

func (c *qrouteCmd) name() string {
	return [...]string{"QROUTEAIRWIRE", "QROUTESIGNAL", "QROUTEMULTI", "QROUTESMOOTH"}[c.mode]
}

func (c *qrouteCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Board {
		return fmt.Errorf("%s: only in a board", c.name())
	}
	switch c.mode {
	case qrAirwire:
		return e.qrouteAirwire(cl.Pos)
	case qrSignal:
		s := e.signalAt(cl.Pos)
		if s == nil {
			return nil
		}
		return e.qrouteSignals([]*eagle.Signal{s}, true)
	case qrSmooth:
		return e.smoothAt(cl.Pos)
	}
	// QROUTEMULTI: left clicks draw selection lines, the right button
	// routes what they cross.
	if cl.Right {
		sel := c.selected
		c.selected, c.lineStart = nil, nil
		if len(sel) == 0 {
			return nil
		}
		return e.qrouteSignals(sel, false)
	}
	if c.lineStart == nil {
		p := cl.At
		c.lineStart = &p
		return nil
	}
	for _, s := range e.signalsCrossing(*c.lineStart, cl.At) {
		if !containsSignal(c.selected, s) {
			c.selected = append(c.selected, s)
		}
	}
	c.lineStart = nil
	return nil
}

func (c *qrouteCmd) End(e *Editor) error {
	c.lineStart, c.selected = nil, nil
	return nil
}

func (c *qrouteCmd) Cancel(e *Editor) { c.lineStart, c.selected = nil, nil }

func (c *qrouteCmd) busy() bool { return c.lineStart != nil || len(c.selected) > 0 }

func (c *qrouteCmd) Preview(e *Editor, at geom.Pt) Preview {
	if c.lineStart == nil {
		return Preview{}
	}
	return Preview{Lines: [][]geom.Pt{{*c.lineStart, at}}}
}

func containsSignal(list []*eagle.Signal, s *eagle.Signal) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// --- Finding signals and airwires -----------------------------------------

// airwiresOf returns a signal's airwires.
func airwiresOf(s *eagle.Signal) []*eagle.Wire {
	var out []*eagle.Wire
	for _, it := range s.Items {
		if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
			out = append(out, w)
		}
	}
	return out
}

// copperAt finds the signal object (contact, via or wire) nearest p within
// the pick tolerance: its signal and its connection point.
func (e *Editor) copperAt(p geom.Pt) (*eagle.Signal, geom.Pt, bool) {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return nil, geom.Pt{}, false
	}
	var best *eagle.Signal
	var at geom.Pt
	bd := e.pickTolerance()
	if ct, ok := e.contactNear(p); ok {
		if s := e.signalOfContact(ct.Element, ct.Pad); s != nil {
			best, at, bd = s, ct.At, ct.At.Dist(p)
		}
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Via:
				if d := pt(o.X, o.Y).Dist(p); d < bd {
					best, at, bd = s, pt(o.X, o.Y), d
				}
			case *eagle.Wire:
				if o.Layer < 1 || o.Layer > 16 {
					continue
				}
				a, c := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
				if d := geom.SegmentDist(p, a, c); d < bd {
					best, bd = s, d
					at = a
					if p.Dist(c) < p.Dist(a) {
						at = c
					}
				}
			}
		}
	}
	return best, at, best != nil
}

// signalAt returns the signal of the airwire or copper at p.
func (e *Editor) signalAt(p geom.Pt) *eagle.Signal {
	if s, _, ok := e.copperAt(p); ok {
		return s
	}
	if s, _, ok := e.airwireAt(p); ok {
		return s
	}
	return nil
}

// diffPartner returns the other signal of a differential pair (NAME_P and
// NAME_N in the same net class), or nil.
func (e *Editor) diffPartner(s *eagle.Signal) *eagle.Signal {
	n := s.Name
	if len(n) < 3 || n[len(n)-2] != '_' {
		return nil
	}
	var other string
	switch n[len(n)-1] {
	case 'P':
		other = n[:len(n)-1] + "N"
	case 'N':
		other = n[:len(n)-1] + "P"
	case 'p':
		other = n[:len(n)-1] + "n"
	case 'n':
		other = n[:len(n)-1] + "p"
	default:
		return nil
	}
	b := e.File.Drawing.Board
	for _, o := range b.Signals.Signals {
		if o.Name == other && o.Class == s.Class {
			return o
		}
	}
	return nil
}

// isDiffPositive tells whether a signal is the _P side of a pair.
func isDiffPositive(s *eagle.Signal) bool {
	return strings.HasSuffix(strings.ToUpper(s.Name), "_P")
}

// pickAirwire finds the airwire a click means: one under the cursor, or
// the only airwire that ends at the copper object clicked.
func (e *Editor) pickAirwire(p geom.Pt) (*eagle.Signal, *eagle.Wire, bool) {
	if s, w, ok := e.airwireAt(p); ok {
		return s, w, true
	}
	s, at, ok := e.copperAt(p)
	if !ok {
		return nil, nil, false
	}
	var found *eagle.Wire
	n := 0
	for _, w := range airwiresOf(s) {
		if pt(w.X1, w.Y1).Dist(at) < 1e-3 || pt(w.X2, w.Y2).Dist(at) < 1e-3 {
			found = w
			n++
		}
	}
	if n != 1 {
		return nil, nil, false
	}
	return s, found, true
}

// nearestAirwire returns the airwire of a signal closest to another one.
func nearestAirwire(s *eagle.Signal, w *eagle.Wire) *eagle.Wire {
	mid := func(x *eagle.Wire) geom.Pt { return pt(x.X1, x.Y1).Add(pt(x.X2, x.Y2)).Scale(0.5) }
	var best *eagle.Wire
	bd := math.Inf(1)
	for _, o := range airwiresOf(s) {
		if d := mid(o).Dist(mid(w)); d < bd {
			best, bd = o, d
		}
	}
	return best
}

// airwireConn is the quick route connection of an airwire (it starts at
// the airwire's second end, as Eagle's does).
func airwireConn(s *eagle.Signal, w *eagle.Wire) autoroute.QuickConn {
	return autoroute.QuickConn{Signal: s.Name, From: pt(w.X2, w.Y2), To: pt(w.X1, w.Y1)}
}

// signalsCrossing returns the signals whose copper (pads, vias, wires; not
// airwires) a selection line crosses, in the order along the line.
func (e *Editor) signalsCrossing(a, b geom.Pt) []*eagle.Signal {
	type hit struct {
		s *eagle.Signal
		t float64
	}
	var hits []hit
	along := func(p geom.Pt) float64 {
		d := b.Sub(a)
		if l := d.Dot(d); l > 0 {
			return p.Sub(a).Dot(d) / l
		}
		return 0
	}
	add := func(s *eagle.Signal, p geom.Pt) {
		if s != nil {
			hits = append(hits, hit{s, along(p)})
		}
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	for _, ct := range sc.Contacts {
		if shapeCrosses(ct.Shape, a, b) {
			add(e.signalOfContact(ct.Element, ct.Pad), ct.At)
		}
	}
	rl := e.boardRules()
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Via:
				r := rl.ViaDiameter(o.Drill.MM(), o.Diameter.MM(), false) / 2
				if geom.SegmentDist(pt(o.X, o.Y), a, b) <= r {
					add(s, pt(o.X, o.Y))
				}
			case *eagle.Wire:
				if o.Layer < 1 || o.Layer > 16 {
					continue
				}
				p, q := pt(o.X1, o.Y1), pt(o.X2, o.Y2)
				if segSegDist(a, b, p, q) <= o.Width.MM()/2 {
					add(s, p.Add(q).Scale(0.5))
				}
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].t < hits[j].t })
	var out []*eagle.Signal
	for _, h := range hits {
		if !containsSignal(out, h.s) {
			out = append(out, h.s)
		}
	}
	return out
}

// shapeCrosses tells whether segment a-b touches a shape.
func shapeCrosses(s geom.Shape, a, b geom.Pt) bool {
	for _, c := range s {
		if len(c) == 0 {
			continue
		}
		if pointInContour(c, a) || pointInContour(c, b) {
			return true
		}
		for i := range c {
			if segSegDist(a, b, c[i], c[(i+1)%len(c)]) < 1e-9 {
				return true
			}
		}
	}
	return false
}

func pointInContour(c geom.Contour, p geom.Pt) bool {
	in := false
	for i, j := 0, len(c)-1; i < len(c); j, i = i, i+1 {
		if (c[i].Y > p.Y) != (c[j].Y > p.Y) && p.X < (c[j].X-c[i].X)*(p.Y-c[i].Y)/(c[j].Y-c[i].Y)+c[i].X {
			in = !in
		}
	}
	return in
}

// segSegDist is the distance between segments a-b and c-d.
func segSegDist(a, b, c, d geom.Pt) float64 {
	cr := func(p, q, r geom.Pt) float64 { return q.Sub(p).Cross(r.Sub(p)) }
	d1, d2, d3, d4 := cr(c, d, a), cr(c, d, b), cr(a, b, c), cr(a, b, d)
	if ((d1 > 0) != (d2 > 0)) && ((d3 > 0) != (d4 > 0)) && d1 != 0 && d2 != 0 && d3 != 0 && d4 != 0 {
		return 0
	}
	return math.Min(math.Min(geom.SegmentDist(a, c, d), geom.SegmentDist(b, c, d)),
		math.Min(geom.SegmentDist(c, a, b), geom.SegmentDist(d, a, b)))
}

// --- Routing ------------------------------------------------------------------

// quickRoute runs the quick router on the board with the editor's
// parameters. The result must not add DRC errors (otherwise the board is
// left as it was and nothing counts as routed); the change is one undo
// step.
func (e *Editor) quickRoute(opt autoroute.QuickOptions) (autoroute.QuickResult, error) {
	b := e.File.Drawing.Board
	old := signalItems(b)
	res, err := e.quickTry(opt)
	if err != nil || len(res.Signals) == 0 {
		return res, err
	}
	routed := map[*eagle.Signal][]eagle.Elem{}
	for _, s := range b.Signals.Signals {
		if len(s.Items) != len(old[s]) {
			routed[s] = s.Items
		}
	}
	putItems(old)
	e.Change()
	putItems(routed)
	e.ratsDirty = true
	return res, nil
}

// quickTry runs the quick router with the editor's layer and width. If
// the routes would add DRC errors, the board is left as it was and
// nothing counts as routed.
func (e *Editor) quickTry(opt autoroute.QuickOptions) (autoroute.QuickResult, error) {
	if opt.Layer == 0 {
		opt.Layer = e.routeLayer()
	}
	if opt.Width == 0 {
		opt.Width = e.Params.Width.MM()
	}
	old := signalItems(e.File.Drawing.Board)
	before := drcSignatures(e.File)
	res, err := autoroute.Quick(e.File, opt)
	if err != nil || len(res.Signals) == 0 {
		putItems(old)
		return res, err
	}
	for sig := range drcSignatures(e.File) {
		if !before[sig] {
			putItems(old)
			return autoroute.QuickResult{Failed: res.Routed + res.Failed}, nil
		}
	}
	return res, nil
}

// signalItems copies the item lists of a board's signals.
func signalItems(b *eagle.Board) map[*eagle.Signal][]eagle.Elem {
	m := map[*eagle.Signal][]eagle.Elem{}
	if b.Signals != nil {
		for _, s := range b.Signals.Signals {
			m[s] = append([]eagle.Elem(nil), s.Items...)
		}
	}
	return m
}

func putItems(m map[*eagle.Signal][]eagle.Elem) {
	for s, items := range m {
		s.Items = items
	}
}

// drcSignatures returns the DRC findings of a board (but airwires) by
// signature.
func drcSignatures(f *eagle.File) map[string]bool {
	out := map[string]bool{}
	for _, er := range trackDRC(f) {
		out[er.Sig] = true
	}
	return out
}

// trackDRC runs the DRC on a board without its signal polygons (they are
// poured around new tracks anyway, and pouring them is most of the DRC's
// time) and returns its findings but airwires.
func trackDRC(f *eagle.File) []drc.Error {
	b := f.Drawing.Board
	saved := map[*eagle.Signal][]eagle.Elem{}
	if b.Signals != nil {
		for _, s := range b.Signals.Signals {
			var items []eagle.Elem
			poly := false
			for _, it := range s.Items {
				if _, ok := it.(*eagle.Polygon); ok {
					poly = true
					continue
				}
				items = append(items, it)
			}
			if poly {
				saved[s] = s.Items
				s.Items = items
			}
		}
	}
	defer putItems(saved)
	var out []drc.Error
	for _, er := range drc.Check(f) {
		if er.Type != drc.TypeAirwire {
			out = append(out, er)
		}
	}
	return out
}

// qrouteAirwire is QROUTEAIRWIRE's click: the airwire (with its partner in
// a differential pair).
func (e *Editor) qrouteAirwire(p geom.Pt) error {
	s, w, ok := e.pickAirwire(p)
	if !ok {
		return nil
	}
	return e.qrouteWire(s, w)
}

// qrouteWire quick-routes one airwire of a signal.
func (e *Editor) qrouteWire(s *eagle.Signal, w *eagle.Wire) error {
	conns := []autoroute.QuickConn{airwireConn(s, w)}
	if o := e.diffPartner(s); o != nil {
		if ow := nearestAirwire(o, w); ow != nil {
			conns = append(conns, airwireConn(o, ow))
		}
	}
	old := append([]eagle.Elem(nil), s.Items...)
	before := drcSignatures(e.File)
	res, err := e.quickRoute(autoroute.QuickOptions{Conns: conns})
	if err != nil {
		return err
	}
	if res.Routed == 0 {
		e.msg("Route failed")
	} else if len(conns) == 1 {
		e.walkQuick(s, old, conns[0], before)
	}
	return nil
}

// walkQuick lays a quick route made on one layer without vias again along
// ROUTE's walkaround path between the airwire's ends, as Eagle's quick
// router runs (testdata/parity/research/research-qroute-*: around a via at
// its octagon, around a track's end hugging its hull), unless that adds DRC
// errors.
func (e *Editor) walkQuick(s *eagle.Signal, old []eagle.Elem, c autoroute.QuickConn, before map[string]bool) {
	inOld := map[eagle.Elem]bool{}
	for _, it := range old {
		inOld[it] = true
	}
	var tmpl *eagle.Wire
	var rest []eagle.Elem
	for _, it := range s.Items {
		if inOld[it] {
			rest = append(rest, it)
			continue
		}
		w, ok := it.(*eagle.Wire)
		if !ok || w.Curve != 0 || (tmpl != nil && (w.Layer != tmpl.Layer || w.Width != tmpl.Width)) {
			return // vias, arcs or layer changes: the quick router's own way
		}
		tmpl = w
	}
	if tmpl == nil {
		return
	}
	quick := s.Items
	path := walkPathOpt(c.From, c.To, e.walkObstacles(s, tmpl.Layer, tmpl.Width.MM()), true)
	if path == nil {
		path = []geom.Pt{c.From, c.To}
	}
	items := rest
	for i := 0; i+1 < len(path); i++ {
		nw := *tmpl
		nw.X1, nw.Y1, nw.X2, nw.Y2 = coord(path[i].X), coord(path[i].Y), coord(path[i+1].X), coord(path[i+1].Y)
		items = append(items, &nw)
	}
	s.Items = items
	for sig := range drcSignatures(e.File) {
		if !before[sig] {
			s.Items = quick
			return
		}
	}
	e.ratsDirty = true
}

// qrouteSignals routes all airwires of signals (and of their differential
// pair partners).
func (e *Editor) qrouteSignals(sigs []*eagle.Signal, single bool) error {
	var names []string
	seen := map[*eagle.Signal]bool{}
	aw := 0
	for _, s := range sigs {
		for _, x := range []*eagle.Signal{s, e.diffPartner(s)} {
			if x == nil || seen[x] {
				continue
			}
			seen[x] = true
			names = append(names, x.Name)
			aw += len(airwiresOf(x))
		}
	}
	if aw == 0 {
		if single {
			// Eagle's message for a signal without airwires.
			return errors.New("Signal Routed.")
		}
		return nil
	}
	res, err := e.quickRoute(autoroute.QuickOptions{Signals: names})
	if err != nil {
		return err
	}
	if res.Failed > 0 {
		e.msg("Route failed: %d of %d connections", res.Failed, res.Routed+res.Failed)
	}
	return nil
}
