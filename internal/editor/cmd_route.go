package editor

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

func init() {
	register("ROUTE", func(e *Editor) Command { return &routeCmd{} })
	register("VIA", func(e *Editor) Command { return &viaCmd{} })
	register("HOLE", func(e *Editor) Command { return &holeCmd{} })
	register("SIGNAL", func(e *Editor) Command { return &signalCmd{} })
	register("RIPUP", func(e *Editor) Command { return &ripupCmd{} })
	register("LOCK", func(e *Editor) Command { return &lockCmd{} })
}

// boardRules returns the board's design rules.
func (e *Editor) boardRules() *rules.Rules {
	if b := e.File.Drawing.Board; b != nil && b.Designrules != nil {
		return rules.FromEagle(b.Designrules)
	}
	return rules.New()
}

// snapGrid snaps a point to the grid regardless of how it was entered
// (ROUTE places its corners on the grid).
func (e *Editor) snapGrid(p geom.Pt) geom.Pt {
	s := e.GridStep(false)
	if s <= 0 {
		return p
	}
	return geom.Pt{X: math.Round(p.X/s) * s, Y: math.Round(p.Y/s) * s}
}

// --- ROUTE -----------------------------------------------------------------------

type routeCmd struct {
	have   bool
	last   geom.Pt
	sig    *eagle.Signal
	target *geom.Pt
	wires  []*eagle.Wire
	prev   *eagle.Wire
	layer  int // layer of the last segment
	// airAt is the place of the airwire routed in its signal's items:
	// a route that stops short leaves it there (see finish).
	airAt int
	// start is where a route started on a track (split there, with stub,
	// its wire of no length); ended is set when it ended on one of its
	// signal's tracks (loop removal, see removeLoop).
	start *geom.Pt
	stub  *eagle.Wire
	ended bool
	// shown is the signal routed last: Eagle keeps it before the prompt
	// until a right click.
	shown *eagle.Signal
	// minWidth and minDrill are the least wire width and via drill: the
	// net class's, for a route started on an airwire (see classSizes).
	minWidth, minDrill eagle.Coord
	// straight: Ctrl+Right went straight, from the bend straightFrom.
	straight     bool
	straightFrom int
	// nextLayer is the layer Space or the Layer dialog picked: the next
	// click places a via at its end and the route goes on there
	// (nextShown: Space's, named in the prompt).
	nextLayer int
	nextShown bool
}

// width is the width of the route's wires.
func (c *routeCmd) width(e *Editor) eagle.Coord { return max(e.Params.Width, c.minWidth) }

// classSizes applies the net class of the signal whose airwire a route
// starts on (Eagle 9.6.1, tools/parity brd-route-classwidth*,
// brd-route-autowidth*): its width is the least the wires get (CHANGE
// WIDTH 0.3 gives a PWR class's 0.9144 mm, 1.5 stays 1.5). With Settings >
// Misc > Auto set route width and drill (Option.AutoSetRouteWidthAndDrill)
// the width and the via drill become the class's, or the design rules'
// minimums if larger (Eagle's help), whatever was set before. The class
// drill is taken as the least drill, as the width is.
func (c *routeCmd) classSizes(e *Editor, s *eagle.Signal) {
	var cw, cd eagle.Coord
	for _, k := range e.netClasses() {
		if k.Number == s.Class {
			cw, cd = k.Width, k.Drill
		}
	}
	c.minWidth, c.minDrill = cw, cd
	if e.settings().PrefInt("AutoSetRouteWidthAndDrill", 0) != 0 {
		r := e.boardRules()
		e.Params.Width = max(cw, eagle.FromMM(r.Get("msWidth").MM()))
		e.Params.Drill = max(cd, eagle.FromMM(r.Get("msDrill").MM()))
		e.Params.drillSet = true
	}
}

func (c *routeCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && command.IsNumber(t.Text) {
		n, err := command.ParseNumber(t.Text)
		if err != nil {
			return true, err
		}
		e.Params.Width = eagle.FromMM(e.ToMM(n))
		return true, nil
	}
	return false, nil
}

// routeLayer is the copper layer ROUTE draws on.
func (e *Editor) routeLayer() int {
	if e.Layer >= 1 && e.Layer <= 16 {
		return e.Layer
	}
	return 1
}

// airwireAt finds the airwire nearest p.
func (e *Editor) airwireAt(p geom.Pt) (*eagle.Signal, *eagle.Wire, bool) {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return nil, nil, false
	}
	var bs *eagle.Signal
	var bw *eagle.Wire
	bd := e.pickTolerance()
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			w, ok := it.(*eagle.Wire)
			if !ok || w.Layer != 19 {
				continue
			}
			if d := geom.SegmentDist(p, pt(w.X1, w.Y1), pt(w.X2, w.Y2)); d <= bd {
				bs, bw, bd = s, w, d
			}
		}
	}
	return bs, bw, bw != nil
}

func (c *routeCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Board {
		return fmt.Errorf("ROUTE: only in a board")
	}
	if !c.have {
		if cl.Right {
			c.shown = nil
			return nil
		}
		s, w, ok := e.airwireAt(cl.Pos)
		if !ok && e.contactAirwires(cl.Pos) {
			// A pad of a signal whose airwires the file does not hold:
			// Eagle works them out and routes the one from the pad.
			s, w, ok = e.airwireAt(cl.Pos)
		}
		if !ok {
			// A via or a track of a signal: the route starts there, with
			// no airwire to end on (Eagle: ROUTE on a via, "Signal: GND,
			// Class: 1 PWR Left-click to place wire ...").
			if s, at, ok := e.routeStart(cl.Pos, cl.At); ok {
				c.have, c.last, c.sig, c.target = true, at, s, nil
				if n := len(s.Items); n > 0 {
					if w, ok := s.Items[n-1].(*eagle.Wire); ok && w.X1 == w.X2 && w.Y1 == w.Y2 && pt(w.X1, w.Y1).Eq(at, 1e-9) {
						c.start, c.stub = &at, w
					}
				}
				c.layer = e.routeLayer()
				e.toggleBend()
			}
			return nil
		}
		a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		if cl.Pos.Dist(b) < cl.Pos.Dist(a) {
			a, b = b, a
		}
		c.have, c.last, c.sig, c.target = true, a, s, &b
		e.smdStartLayer(a)
		c.layer = e.routeLayer()
		c.airAt = slices.Index(s.Items, eagle.Elem(w))
		c.classSizes(e, s)
		// ROUTE begins with the alternate bend of the style.
		e.toggleBend()
		return nil
	}
	if cl.Right {
		switch {
		case cl.Ctrl:
			// Eagle 9.6.1: Ctrl+Right goes straight (bend 2), and again back
			// to the bend before.
			if c.straight && e.Params.Bend == 2 {
				e.Params.Bend, c.straight = c.straightFrom, false
			} else if e.Params.Bend != 2 {
				c.straight, c.straightFrom, e.Params.Bend = true, e.Params.Bend, 2
			}
		case e.Params.RouteIgnore:
			e.Params.Bend = nextBend(e.Params.Bend, cl.Shift)
		}
		// Walking around obstacles (Eagle's default), a right click, with
		// Shift or not, leaves the bend as it is (the wires and the
		// toolbar's bend unchanged).
		return nil
	}
	p := e.snapGrid(cl.At)
	done := false
	if c.target != nil && (cl.Pos.Dist(*c.target) <= e.pickTolerance() || p.Eq(*c.target, 1e-9)) {
		p, done = *c.target, true
	}
	if c.target == nil {
		// On a track of the signal (the object nearest the point): the
		// route ends there, at the foot of the perpendicular from the grid
		// point, the track split (tools/parity brd-route-onwire-end*).
		if w, ok := e.ownTrackAt(c.sig, cl.Pos, e.routeLayer()); ok {
			p, done, c.ended = e.splitForRoute(c.sig, w, p, false), true, true
		}
	}
	if p.Eq(c.last, 1e-9) {
		return nil
	}
	e.Change()
	// A layer change while routing places a via at the corner.
	if l := e.routeLayer(); l != c.layer {
		if c.layer != 0 && !e.throughContactAt(c.last) {
			v := eagle.NewVia()
			v.X, v.Y = coord(c.last.X), coord(c.last.Y)
			v.Extent = "1-16"
			v.Drill = max(e.viaDrill(), c.minDrill)
			if e.Params.Diameter > 0 {
				v.Diameter = e.Params.Diameter
			}
			v.Shape = e.Params.ViaShape
			c.sig.Items = append(c.sig.Items, v)
		}
		c.layer, c.prev = l, nil
	}
	style := e.Params.Bend
	if style == 5 || style == 6 {
		// ROUTE draws no arcs: both go 45 degrees first (tools/parity
		// brd-route-bend5, -bend6).
		style = 3
	}
	if c.prev != nil && reverses(c.prev, c.last, bendPoints(style, c.last, p), p) {
		style = toggled(style)
	}
	pts := dedupe(append(append([]geom.Pt{c.last}, bendPoints(style, c.last, p)...), p))
	layer := e.routeLayer()
	if e.Params.RoutePush && !e.Params.RouteIgnore {
		// Push Obstacles: the tracks alongside move aside; the route walks
		// around what could not be pushed.
		e.pushTracks(c.sig, layer, c.width(e).MM(), pts)
	}
	if !e.Params.RouteIgnore {
		pts = e.walkAround(c.sig, layer, c.width(e).MM(), pts, style == 0 || style == 4)
	}
	for i := 0; i+1 < len(pts); i++ {
		w := eagle.NewWire()
		w.X1, w.Y1, w.X2, w.Y2 = coord(pts[i].X), coord(pts[i].Y), coord(pts[i+1].X), coord(pts[i+1].Y)
		w.Layer, w.Width = layer, c.width(e)
		c.sig.Items = append(c.sig.Items, w)
		c.wires = append(c.wires, w)
		c.prev = w
	}
	e.toggleBend()
	c.last = p
	if c.nextLayer != 0 && !done {
		c.layerChangeVia(e, p)
	}
	if done {
		c.finish(e)
	}
	return nil
}

// reverses reports whether the first leg of a new segment would run back
// over the previous wire.
func reverses(prev *eagle.Wire, from geom.Pt, corner []geom.Pt, to geom.Pt) bool {
	next := to
	if len(corner) > 0 {
		next = corner[0]
	}
	d1 := pt(prev.X2, prev.Y2).Sub(pt(prev.X1, prev.Y1))
	d2 := next.Sub(from)
	return math.Abs(d1.Cross(d2)) < 1e-9 && d1.Dot(d2) < 0
}

func toggled(style int) int {
	switch style {
	case 0:
		return 4
	case 4:
		return 0
	case 1:
		return 3
	case 3:
		return 1
	}
	return style
}

// nextBend cycles the bend styles with the right mouse button.
func nextBend(b int, back bool) int {
	order := []int{0, 1, 2, 3, 4}
	i := sort.SearchInts(order, b)
	if back {
		return order[(i+len(order)-1)%len(order)]
	}
	return order[(i+1)%len(order)]
}

// finish ends a route: collinear wires of the route are joined (the joined
// wire goes to the end of the signal, as Eagle's optimizer does) and the
// airwires are recomputed.
func (c *routeCmd) finish(e *Editor) {
	if c.sig != nil && e.settings().Optimizing() {
		for merged := true; merged; {
			merged = false
			for i := 0; i+1 < len(c.wires) && !merged; i++ {
				a, b := c.wires[i], c.wires[i+1]
				if a.Layer != b.Layer || a.Width != b.Width {
					continue
				}
				d1 := pt(a.X2, a.Y2).Sub(pt(a.X1, a.Y1))
				d2 := pt(b.X2, b.Y2).Sub(pt(b.X1, b.Y1))
				if !pt(a.X2, a.Y2).Eq(pt(b.X1, b.Y1), 1e-9) || math.Abs(d1.Cross(d2)) > 1e-9 || d1.Dot(d2) <= 0 {
					continue
				}
				m := eagle.Clone(a)
				m.X2, m.Y2 = b.X2, b.Y2
				removeItem(&c.sig.Items, a)
				removeItem(&c.sig.Items, b)
				c.sig.Items = append(c.sig.Items, m)
				c.wires = append(append(append([]*eagle.Wire{}, c.wires[:i]...), m), c.wires[i+2:]...)
				merged = true
			}
		}
	}
	e.ratsDirty = true
	if c.ended && c.start != nil {
		c.removeLoop(*c.start, c.last)
	}
	if c.target != nil && !c.last.Eq(*c.target, 1e-9) && c.airAt >= 0 {
		// Stopped short: Eagle keeps the airwire where it was in the
		// signal, from the track's end to the end not reached
		// (tools/parity brd-route-bend5).
		e.updateAirwires()
		e.ratsDirty = false
		for i, it := range c.sig.Items {
			w, ok := it.(*eagle.Wire)
			if !ok || w.Layer != 19 {
				continue
			}
			a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
			if b.Eq(*c.target, 1e-6) {
				a, b = b, a
			}
			// The airwire to the end not reached, from anywhere on this
			// track (the ratsnest may start it at the pad routed from).
			if a.Eq(*c.target, 1e-6) && c.onTrack(b) {
				w.X1, w.Y1, w.X2, w.Y2 = coord(c.last.X), coord(c.last.Y), coord(c.target.X), coord(c.target.Y)
				items := append(c.sig.Items[:i:i], c.sig.Items[i+1:]...)
				k := min(c.airAt, len(items))
				c.sig.Items = append(items[:k:k], append([]eagle.Elem{w}, items[k:]...)...)
				break
			}
		}
	}
	shown := c.sig
	*c = routeCmd{shown: shown}
}

// ownTrackAt is the straight track of sig on layer at p (within the pick
// radius or on its copper) when no other object is nearer.
func (e *Editor) ownTrackAt(sig *eagle.Signal, p geom.Pt, layer int) (*eagle.Wire, bool) {
	var best *eagle.Wire
	bd := math.Inf(1)
	for _, it := range sig.Items {
		w, ok := it.(*eagle.Wire)
		if !ok || w.Layer != layer || w.Curve != 0 || (w.X1 == w.X2 && w.Y1 == w.Y2) {
			continue
		}
		d := geom.SegmentDist(p, pt(w.X1, w.Y1), pt(w.X2, w.Y2))
		if d <= max(e.pickTolerance(), w.Width.MM()/2) && d < bd {
			best, bd = w, d
		}
	}
	if best == nil {
		return nil, false
	}
	for _, h := range e.pickAll(p, nil) {
		if h.Obj != any(best) && h.Dist < bd-1e-9 {
			return nil, false
		}
	}
	return best, true
}

// removeLoop is ROUTE's loop removal: a route from a track of its signal
// back to one takes the place of the old track between its ends (wires
// meeting nothing else on the way), stub and all. What is left of the old
// track then runs on along the route: into its start, out of its end
// (tools/parity brd-route-onwire-end, -end3).
func (c *routeCmd) removeLoop(from, to geom.Pt) {
	isNew := map[*eagle.Wire]bool{}
	for _, w := range c.wires {
		isNew[w] = true
	}
	var old []*eagle.Wire
	ends := map[geom.Pt]int{}
	key := func(p geom.Pt) geom.Pt { return geom.Pt{X: math.Round(p.X * 1e4), Y: math.Round(p.Y * 1e4)} }
	blocked := map[geom.Pt]bool{}
	for _, it := range c.sig.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			if o.Layer > 16 || o == c.stub {
				continue
			}
			ends[key(pt(o.X1, o.Y1))]++
			ends[key(pt(o.X2, o.Y2))]++
			if !isNew[o] {
				old = append(old, o)
			}
		case *eagle.Via:
			blocked[key(pt(o.X, o.Y))] = true
		}
	}
	// The old wires from `to` to `from` through points where only two
	// wires meet (either way from `to`).
	var path []*eagle.Wire
	used := map[*eagle.Wire]bool{}
	other := func(w *eagle.Wire, at geom.Pt) geom.Pt {
		if key(pt(w.X1, w.Y1)) == key(at) {
			return pt(w.X2, w.Y2)
		}
		return pt(w.X1, w.Y1)
	}
	touches := func(w *eagle.Wire, at geom.Pt) bool {
		return key(pt(w.X1, w.Y1)) == key(at) || key(pt(w.X2, w.Y2)) == key(at)
	}
	for _, first := range old {
		if !touches(first, to) {
			continue
		}
		path, used = []*eagle.Wire{first}, map[*eagle.Wire]bool{first: true}
		at := other(first, to)
		for key(at) != key(from) && ends[key(at)] == 2 && !blocked[key(at)] {
			var next *eagle.Wire
			for _, w := range old {
				if !used[w] && touches(w, at) {
					next = w
					break
				}
			}
			if next == nil {
				break
			}
			used[next] = true
			path = append(path, next)
			at = other(next, at)
		}
		if key(at) == key(from) {
			break
		}
		path = nil
	}
	if path == nil {
		return
	}
	for _, w := range path {
		removeItem(&c.sig.Items, w)
	}
	if c.stub != nil {
		removeItem(&c.sig.Items, c.stub)
	}
	for _, w := range old {
		if used[w] {
			continue
		}
		a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		if a.Eq(from, 1e-6) || b.Eq(to, 1e-6) {
			w.X1, w.Y1, w.X2, w.Y2 = w.X2, w.Y2, w.X1, w.Y1
		}
	}
}

func (c *routeCmd) End(e *Editor) error {
	if c.have {
		c.finish(e)
	}
	*c = routeCmd{}
	return nil
}

func (c *routeCmd) Cancel(e *Editor) { *c = routeCmd{} }

func (c *routeCmd) Preview(e *Editor, at geom.Pt) Preview {
	if !c.have {
		return Preview{}
	}
	p := e.snapGrid(at)
	style := e.Params.Bend
	if style == 5 || style == 6 {
		style = 3
	}
	pts := dedupe(append(append([]geom.Pt{c.last}, bendPoints(style, c.last, p)...), p))
	if !e.Params.RouteIgnore {
		pts = e.walkAround(c.sig, e.routeLayer(), c.width(e).MM(), pts, style == 0 || style == 4)
	}
	pv := Preview{Lines: [][]geom.Pt{pts}, Width: c.width(e).MM(), Layer: e.routeLayer()}
	if c.nextLayer != 0 {
		// The via the next click places (Eagle shows it at the cursor).
		v := eagle.NewVia()
		v.Extent, v.Drill, v.Diameter = "1-16", max(e.viaDrill(), c.minDrill), e.Params.Diameter
		pv.Objects, pv.Xform = []any{v}, geom.Translate(p.X, p.Y)
	}
	return pv
}

// --- VIA -------------------------------------------------------------------------

type viaCmd struct {
	signal string
	extent string
}

func (c *viaCmd) Param(e *Editor, t command.Token) (bool, error) {
	switch t.Kind {
	case command.String:
		c.signal = t.Text
		return true, nil
	case command.Word:
		if command.IsNumber(t.Text) {
			n, err := command.ParseNumber(t.Text)
			if err != nil {
				return true, err
			}
			e.Params.Diameter = eagle.FromMM(e.ToMM(n))
			return true, nil
		}
		if k, err := command.Match(t.Text, []string{"SQUARE", "ROUND", "OCTAGON"}); err == nil {
			e.Params.ViaShape = strings.ToLower(k)
			return true, nil
		}
		if strings.Contains(t.Text, "-") {
			if _, err := strconv.Atoi(strings.SplitN(t.Text, "-", 2)[0]); err == nil {
				c.extent = t.Text
				return true, nil
			}
		}
	}
	return false, nil
}

// ViaCmdDrill is the drill of the vias VIA places: CHANGE DRILL's, else
// 0.35 mm (Eagle, whatever the design rules' minimum).
func (e *Editor) ViaCmdDrill() eagle.Coord {
	if e.Params.drillSet {
		return e.Params.Drill
	}
	return eagle.FromMM(0.35)
}

// RouteViaDrill is the drill of the vias ROUTE places (viaDrill).
func (e *Editor) RouteViaDrill() eagle.Coord { return e.viaDrill() }

// viaDrill is the drill of new vias: the drill parameter, or the design
// rules' minimum drill.
func (e *Editor) viaDrill() eagle.Coord {
	if e.Params.Drill > 0 && e.Params.drillSet {
		return e.Params.Drill
	}
	return eagle.FromMM(e.boardRules().Get("msDrill").MM())
}

func (c *viaCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Board {
		return fmt.Errorf("VIA: only in a board")
	}
	e.Change()
	v := eagle.NewVia()
	v.X, v.Y = coord(cl.At.X), coord(cl.At.Y)
	v.Extent = "1-16"
	if c.extent != "" {
		v.Extent = c.extent
	}
	// VIA's own default drill is 0.35 mm, whatever the design rules'
	// minimum (Eagle on a board with msDrill 24 mil: tools/parity
	// synth-brd-move-via-angles); CHANGE DRILL sets it.
	v.Drill = e.ViaCmdDrill()
	if e.Params.Diameter > 0 {
		v.Diameter = e.Params.Diameter
	}
	v.Shape = e.Params.ViaShape
	s := e.signalFor(c.signal, cl.At)
	s.Items = append(s.Items, v)
	e.ratsDirty = true
	return nil
}

func (c *viaCmd) End(e *Editor) error { *c = viaCmd{}; return nil }

// --- HOLE ------------------------------------------------------------------------

type holeCmd struct{}

func (c *holeCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && command.IsNumber(t.Text) {
		n, err := command.ParseNumber(t.Text)
		if err != nil {
			return true, err
		}
		e.Params.HoleDrill = eagle.FromMM(e.ToMM(n))
		return true, nil
	}
	return false, nil
}

func (c *holeCmd) Click(e *Editor, cl Click) error {
	e.Change()
	h := eagle.NewHole()
	h.X, h.Y = coord(cl.At.X), coord(cl.At.Y)
	h.Drill = e.Params.HoleDrill
	if items := e.plainItems(); items != nil {
		*items = append(*items, h)
	}
	// Placing holes shows the Holes layer.
	if l := e.layerByNumber(45); l != nil {
		l.Visible = true
	}
	return nil
}

func (c *holeCmd) End(e *Editor) error { return nil }

// --- SIGNAL ----------------------------------------------------------------------

type signalCmd struct {
	name  string
	words []string
	first *scene.Contact
}

func (c *signalCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.String && c.name == "" && len(c.words) == 0 {
		c.name = t.Text
		return true, nil
	}
	if t.Kind == command.Word || t.Kind == command.String {
		if len(c.words)%2 == 0 {
			if _, err := lookupCommand(t.Text); err == nil && e.elementByName(t.Text) == nil {
				return false, nil
			}
		}
		c.words = append(c.words, t.Text)
		return true, nil
	}
	return false, nil
}

func (e *Editor) contactNear(p geom.Pt) (*scene.Contact, bool) {
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	var best *scene.Contact
	bd := e.pickTolerance()
	for i := range sc.Contacts {
		c := &sc.Contacts[i]
		if d := c.At.Dist(p); d <= bd {
			best, bd = c, d
		}
	}
	return best, best != nil
}

// signalContact is the contact SIGNAL takes at p: the nearest one,
// however far (Eagle: a click in the open offers an SMD 30 mm away).
// Several as near (a
// part's SMDs on both sides) raise the selection question in a GUI
// click: "Select 'Element: J1, Smd: 3'? ...".
func (e *Editor) signalContact(p geom.Pt) (*scene.Contact, bool) {
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	var near []*scene.Contact
	bd := math.Inf(1)
	for i := range sc.Contacts {
		c := &sc.Contacts[i]
		switch d := c.At.Dist(p); {
		case d < bd-1e-6:
			near, bd = []*scene.Contact{c}, d
		case d <= bd+1e-6:
			near = append(near, c)
		}
	}
	if len(near) == 0 {
		return nil, false
	}
	hit := func(c *scene.Contact) Hit {
		r := Ref{Obj: c.Ref, Owner: e.elementByName(c.Element), Kind: RSmd}
		if _, ok := c.Ref.(*eagle.Pad); ok {
			r.Kind = RPad
		}
		return Hit{Ref: r, Dist: bd, End: -1, Point: c.At}
	}
	if f := e.forced; f != nil {
		for _, c := range near {
			if h := hit(c); h.Obj == f.Obj && h.Owner == f.Owner {
				return c, true
			}
		}
	}
	if e.askPick && len(near) > 1 && e.question == nil {
		var cands []Hit
		for _, c := range near {
			cands = append(cands, hit(c))
		}
		e.question = &pickQuestion{cands: cands}
		return nil, false
	}
	return near[0], true
}

func (e *Editor) signalOfContact(el, pad string) *eagle.Signal {
	b := e.File.Drawing.Board
	if b.Signals == nil {
		return nil
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if cr, ok := it.(*eagle.Contactref); ok && cr.Element == el && cr.Pad == pad {
				return s
			}
		}
	}
	return nil
}

// addContact puts a pad into a signal (taking it out of another one).
func (e *Editor) addContact(s *eagle.Signal, el, pad string) {
	if o := e.signalOfContact(el, pad); o != nil {
		if o == s {
			return
		}
		for _, it := range o.Items {
			if cr, ok := it.(*eagle.Contactref); ok && cr.Element == el && cr.Pad == pad {
				removeItem(&o.Items, cr)
				break
			}
		}
	}
	cr := eagle.NewContactref()
	cr.Element, cr.Pad = el, pad
	s.Items = append(s.Items, cr)
}

func (c *signalCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Board {
		return fmt.Errorf("SIGNAL: only in a board")
	}
	ct, ok := e.signalContact(cl.Pos)
	if !ok {
		return nil
	}
	if c.first == nil {
		c.first = ct
		return nil
	}
	if ct.Element == c.first.Element && ct.Pad == c.first.Pad {
		// The pad the signal is at clicked again ends it (Eagle: back to
		// "Left-click on pad to start signal").
		c.first = nil
		return nil
	}
	e.Change()
	s := e.signalOfContact(c.first.Element, c.first.Pad)
	if s == nil {
		s = e.signalOfContact(ct.Element, ct.Pad)
	}
	if s == nil {
		name := c.name
		if name == "" {
			name = e.nextName("S$")
		}
		s = eagle.NewSignal()
		s.Name = name
		e.File.Drawing.Board.Signals.Signals = append(e.File.Drawing.Board.Signals.Signals, s)
	}
	// The pad clicked second goes in first (see End).
	e.addContact(s, ct.Element, ct.Pad)
	e.addContact(s, c.first.Element, c.first.Pad)
	c.first = ct
	e.ratsDirty = true
	return nil
}

// End with element/pad pairs creates the signal. Eagle connects each pad
// to the one before it and puts the later one of a pair into the signal
// first: SIGNAL N R1 1 R2 1 R3 1 R4 1 holds R2, R1, R3, R4 (tools/parity
// cref-a to -f). The autorouter takes a signal's connections in
// this order.
func (c *signalCmd) End(e *Editor) error {
	defer func() { *c = signalCmd{} }()
	if len(c.words)%2 != 0 && c.name == "" {
		// SIGNAL S10 IC1 1: an unquoted name, then the pads it gets.
		c.name, c.words = c.words[0], c.words[1:]
	}
	if len(c.words) < 2 {
		return nil
	}
	if len(c.words)%2 != 0 {
		return fmt.Errorf("SIGNAL: element and pad expected")
	}
	type pair struct{ el, pad string }
	var ps []pair
	for i := 0; i+1 < len(c.words); i += 2 {
		el := e.elementByName(c.words[i])
		if el == nil {
			return fmt.Errorf("SIGNAL: element %s not found", c.words[i])
		}
		ps = append(ps, pair{el.Name, c.words[i+1]})
	}
	e.Change()
	name := c.name
	if name == "" {
		name = e.nextName("S$")
	}
	b := e.File.Drawing.Board
	if b.Signals == nil {
		b.Signals = eagle.NewSignals()
	}
	s := e.signalNamed(name)
	if s == nil {
		s = eagle.NewSignal()
		s.Name = name
		b.Signals.Signals = append(b.Signals.Signals, s)
	}
	if len(ps) == 1 {
		e.addContact(s, ps[0].el, ps[0].pad)
	}
	for i := 1; i < len(ps); i++ {
		e.addContact(s, ps[i].el, ps[i].pad)
		e.addContact(s, ps[i-1].el, ps[i-1].pad)
	}
	e.ratsDirty = true
	return nil
}

// --- RIPUP -----------------------------------------------------------------------

type ripupCmd struct {
	names    []string
	any      bool
	polygons bool // RIPUP @: show polygons unpoured
	negate   bool // RIPUP ! names: all but these
	chosen   bool // a mode was chosen in the parameter toolbar (its prompt shows)
	// Between components: the first element clicked, and the second's
	// name for the prompt after.
	first *eagle.Element
	label string
}

// SetRipupMode is RIPUP's parameter toolbar choice (Params.RipupMode).
func (e *Editor) SetRipupMode(m string) {
	e.Params.RipupMode = m
	if c, ok := e.active.(*ripupCmd); ok {
		c.chosen = true
	}
}

// ripupModePrompts are the prompts of the modes once chosen (Eagle's).
var ripupModePrompts = map[string]string{
	"":          "Left-click to select trace, via, or polygon to ripup. Hold ctrl to ripup all connected copper or hold Ctrl+Alt to ripup the entire signal",
	"connected": "Left-click to ripup traces and vias physically connected to the selection",
	"layer":     "Left-click to ripup traces physically connected to the selection on the same layer",
	"signal":    "Left-click to select Signal to ripup",
}

func (c *ripupCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && t.Text == "@" {
		c.polygons = true
		return true, nil
	}
	if t.Kind == command.Word && t.Text == "!" {
		c.negate = true
		return true, nil
	}
	if t.Kind == command.Word || t.Kind == command.String {
		if t.Kind == command.Word {
			if _, err := lookupCommand(t.Text); err == nil && e.signalNamed(t.Text) == nil {
				return false, nil
			}
		}
		c.names = append(c.names, t.Text)
		return true, nil
	}
	return false, nil
}

// Click rips up by the toolbar's mode (Params.RipupMode; Ctrl gives
// connected copper, Ctrl+Alt the signal, as Eagle's prompt says). The
// default takes the wire or via clicked alone: Eagle's typed RIPUP on a
// track's middle wire leaves the rest (tools/parity brd-ripup-middle).
func (c *ripupCmd) Click(e *Editor, cl Click) error {
	c.any = true
	mode := e.Params.RipupMode
	switch {
	case cl.Ctrl && cl.Alt:
		mode = "signal"
	case cl.Ctrl:
		mode = "connected"
	}
	if mode == "all" {
		c.any = false
		return c.End(e) // asks "Ripup all signals?"
	}
	if mode == "between" {
		return c.clickBetween(e, cl)
	}
	h, ok := e.Pick(cl.Pos, func(r Ref) bool {
		if _, isSig := r.Owner.(*eagle.Signal); !isSig {
			return false
		}
		switch o := r.Obj.(type) {
		case *eagle.Wire:
			return o.Layer >= 1 && o.Layer <= 16
		case *eagle.Via:
			return mode == ""
		}
		return false
	})
	if !ok {
		return nil
	}
	s := h.Owner.(*eagle.Signal)
	e.Change()
	switch mode {
	case "signal":
		c.names = []string{s.Name}
		c.any = false
		err := c.End(e)
		c.any = true
		return err
	case "connected", "layer":
		e.ripupConnected(s, h.Obj, mode == "layer")
	default:
		removeItem(&s.Items, h.Obj)
	}
	e.ratsDirty = true
	return nil
}

// clickBetween is RIPUP's Between components: the first click takes an
// element, the second another; the tracks and vias joining their pads go
// (Eagle takes the joining track, not the first part's others).
func (c *ripupCmd) clickBetween(e *Editor, cl Click) error {
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RElement })
	if !ok {
		return nil
	}
	el := h.Obj.(*eagle.Element)
	if c.first == nil || c.first == el {
		c.first, c.label = el, ""
		c.any = false
		return nil
	}
	a, b := c.first, el
	c.first, c.label = nil, e.ObjectLabel(h.Ref)
	e.Change()
	e.ripupBetween(a, b)
	e.ratsDirty = true
	return nil
}

// ripupBetween removes the copper of each signal that joins a pad of a to
// a pad of b: the tracks and vias connected to a's pads (up to pads) that
// reach one of b's.
func (e *Editor) ripupBetween(a, b *eagle.Element) {
	sb := e.File.Drawing.Board
	if sb == nil || sb.Signals == nil {
		return
	}
	at := func(el *eagle.Element) map[[2]eagle.Coord]bool {
		m := map[[2]eagle.Coord]bool{}
		for _, c := range e.elementPads(el) {
			m[[2]eagle.Coord{coord(c.at.X), coord(c.at.Y)}] = true
		}
		return m
	}
	pa, pb := at(a), at(b)
	for _, s := range sb.Signals.Signals {
		for _, it := range s.Items {
			w, ok := it.(*eagle.Wire)
			if !ok || w.Layer < 1 || w.Layer > 16 {
				continue
			}
			if !pa[[2]eagle.Coord{w.X1, w.Y1}] && !pa[[2]eagle.Coord{w.X2, w.Y2}] {
				continue
			}
			track := e.connectedCopper(s, w, false)
			reaches := false
			for o := range track {
				if x, ok := o.(*eagle.Wire); ok && (pb[[2]eagle.Coord{x.X1, x.Y1}] || pb[[2]eagle.Coord{x.X2, x.Y2}]) {
					reaches = true
				}
			}
			if reaches {
				removeAll(s, track)
				break
			}
		}
	}
}

// removeAll takes objects out of a signal.
func removeAll(s *eagle.Signal, gone map[any]bool) {
	items := s.Items[:0]
	for _, it := range s.Items {
		if !gone[it] {
			items = append(items, it)
		}
	}
	s.Items = items
}

// ripupConnected removes the tracks (and vias) of a signal connected to
// obj, up to pads: through vias to other layers, or on obj's layer only.
func (e *Editor) ripupConnected(s *eagle.Signal, obj any, sameLayer bool) {
	removeAll(s, e.connectedCopper(s, obj, sameLayer))
}

// connectedCopper is the copper of a signal connected to obj, up to pads:
// through vias to other layers, or on obj's layer only.
func (e *Editor) connectedCopper(s *eagle.Signal, obj any, sameLayer bool) map[any]bool {
	pads := map[[2]eagle.Coord]bool{}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	for _, ct := range sc.Contacts {
		pads[[2]eagle.Coord{coord(ct.At.X), coord(ct.At.Y)}] = true
	}
	layer := 0
	if w, ok := obj.(*eagle.Wire); ok {
		layer = w.Layer
	}
	gone := map[any]bool{obj: true}
	queue := []any{obj}
	ends := func(o any) [][2]eagle.Coord {
		switch x := o.(type) {
		case *eagle.Wire:
			return [][2]eagle.Coord{{x.X1, x.Y1}, {x.X2, x.Y2}}
		case *eagle.Via:
			return [][2]eagle.Coord{{x.X, x.Y}}
		}
		return nil
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, k := range ends(cur) {
			if pads[k] {
				continue
			}
			for _, it := range s.Items {
				if gone[it] {
					continue
				}
				switch o := it.(type) {
				case *eagle.Wire:
					if o.Layer < 1 || o.Layer > 16 || sameLayer && o.Layer != layer {
						continue
					}
					if [2]eagle.Coord{o.X1, o.Y1} != k && [2]eagle.Coord{o.X2, o.Y2} != k {
						continue
					}
				case *eagle.Via:
					if sameLayer || [2]eagle.Coord{o.X, o.Y} != k {
						continue
					}
				default:
					continue
				}
				gone[it] = true
				queue = append(queue, it)
			}
		}
	}
	return gone
}

// End rips up whole signals: the named ones, or all with no name and no
// click ("!" names exclude signals).
func (c *ripupCmd) End(e *Editor) error {
	defer func() { *c = ripupCmd{} }()
	if c.polygons {
		e.unpour(c.names, c.negate)
		return nil
	}
	if c.any && len(c.names) == 0 {
		return nil
	}
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return nil
	}
	if len(c.names) == 0 && e.confirmChoice("Ripup all signals?", []string{"Yes", "No"}, 0) != 0 {
		// RIPUP; and GO ask first, as Eagle's.
		return nil
	}
	include := map[string]bool{}
	exclude := map[string]bool{}
	for _, n := range c.names {
		if c.negate || strings.HasPrefix(n, "!") {
			exclude[strings.ToUpper(strings.TrimPrefix(n, "!"))] = true
		} else {
			include[strings.ToUpper(n)] = true
		}
	}
	// Eagle rips only what is visible: wires on visible copper layers, and
	// vias while the Vias layer is visible (a board saved with Top
	// and Bottom hidden keeps all its tracks).
	visible := func(l int) bool {
		if ly := e.layerByNumber(l); ly != nil {
			return ly.Visible
		}
		return true
	}
	e.Change()
	for _, s := range b.Signals.Signals {
		name := strings.ToUpper(s.Name)
		if exclude[name] || (len(include) > 0 && !include[name]) {
			continue
		}
		items := s.Items[:0]
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Wire:
				if o.Layer >= 1 && o.Layer <= 16 && visible(o.Layer) {
					continue
				}
			case *eagle.Via:
				if visible(18) {
					continue
				}
			}
			items = append(items, it)
		}
		s.Items = items
	}
	e.ratsDirty = true
	return nil
}

// --- LOCK ------------------------------------------------------------------------

type lockCmd struct{ said string } // "Element P1 locked. " after a lock

func (c *lockCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	// LOCK name locks, LOCK -name unlocks (Eagle's LOCK name; LOCK -name;).
	name, lock := t.Text, true
	if strings.HasPrefix(name, "-") && e.elementByName(name) == nil {
		name, lock = name[1:], false
	}
	el := e.elementByName(name)
	if el == nil {
		return false, nil
	}
	e.Change()
	setLocked(el, lock)
	return true, nil
}

func (c *lockCmd) Click(e *Editor, cl Click) error {
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RElement })
	if !ok {
		return nil
	}
	e.Change()
	// Shift unlocks.
	el := h.Obj.(*eagle.Element)
	setLocked(el, !cl.Shift)
	c.said = ""
	if !cl.Shift {
		c.said = "Element " + el.Name + " locked. "
	}
	return nil
}

// StatusPrompt says what the last click locked before LOCK's prompt, as
// Eagle's.
func (c *lockCmd) StatusPrompt(e *Editor) string {
	if c.said == "" {
		return ""
	}
	return c.said + firstPrompts["LOCK"]
}

// StatusPrompt: after a first click Eagle drops "or click GO to ripup all
// signals".
func (c *ripupCmd) StatusPrompt(e *Editor) string {
	if c.first != nil {
		return "Left-click to Select another element to ripup connected traces/vias between"
	}
	if c.any {
		if c.label != "" {
			return c.label + " Left-click to select signal to ripup"
		}
		return "Left-click to select signal to ripup"
	}
	if c.chosen {
		return ripupModePrompts[e.Params.RipupMode]
	}
	return ""
}

func (c *lockCmd) End(e *Editor) error { return nil }

// setLocked locks or unlocks an element and its smashed texts.
func setLocked(el *eagle.Element, on bool) {
	el.Locked = on
	for _, a := range el.Attributes {
		if on {
			a.Locked = eagle.Some("yes")
		} else {
			a.Locked = eagle.Opt[string]{}
		}
	}
}

// throughContactAt reports whether a via or a through-hole pad sits at p
// (a layer change there needs no new via).
func (e *Editor) throughContactAt(p geom.Pt) bool {
	b := e.File.Drawing.Board
	if b.Signals != nil {
		for _, s := range b.Signals.Signals {
			for _, it := range s.Items {
				if v, ok := it.(*eagle.Via); ok && pt(v.X, v.Y).Eq(p, 1e-6) {
					return true
				}
			}
		}
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	for _, c := range sc.Contacts {
		if c.Through && c.At.Eq(p, 1e-6) {
			return true
		}
	}
	return false
}

func (c *routeCmd) busy() bool { return c.have }

// LockAll locks (or unlocks) every element of the board (the LOCK
// toolbar's Lock All / Unlock All), as one undo step.
func (e *Editor) LockAll(lock bool) {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return
	}
	e.Change()
	for _, el := range b.Elements.Elements {
		setLocked(el, lock)
	}
	e.endOp()
}

// LockLayer locks the elements on the current layer's side (LOCK's "Lock
// current layer"): with Top active the unmirrored ones, with Bottom the
// mirrored ones (as Eagle).
func (e *Editor) LockLayer() {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil || (e.Layer != 1 && e.Layer != 16) {
		return
	}
	e.Change()
	for _, el := range b.Elements.Elements {
		if el.Rot.Mirror == (e.Layer == 16) {
			setLocked(el, true)
		}
	}
	e.endOp()
}

// routeStart finds where ROUTE can start besides an airwire: a via, or the
// end of a track, of a signal within reach of p.
func (e *Editor) routeStart(p, at geom.Pt) (*eagle.Signal, geom.Pt, bool) {
	h, ok := e.Pick(p, func(r Ref) bool {
		if _, isSig := r.Owner.(*eagle.Signal); !isSig {
			return false
		}
		switch o := r.Obj.(type) {
		case *eagle.Via:
			return true
		case *eagle.Wire:
			return o.Layer >= 1 && o.Layer <= 16
		}
		return false
	})
	if !ok {
		return nil, geom.Pt{}, false
	}
	s := h.Owner.(*eagle.Signal)
	switch o := h.Obj.(type) {
	case *eagle.Via:
		return s, pt(o.X, o.Y), true
	case *eagle.Wire:
		e.Layer = o.Layer // the route goes on on the track's layer
		if h.End >= 0 {
			return s, h.Point, true
		}
		if o.Curve == 0 {
			return s, e.splitForRoute(s, o, e.snapGrid(at), true), true
		}
	}
	return nil, geom.Pt{}, false
}

// splitForRoute splits a straight track where a route starts on it: at the
// foot of the perpendicular from the grid point clicked, not on the grid,
// with a wire of no length there (Eagle's, tools/parity brd-route-onwire*).
func (e *Editor) splitForRoute(s *eagle.Signal, w *eagle.Wire, at geom.Pt, stub bool) geom.Pt {
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	d := b.Sub(a)
	t := at.Sub(a).Dot(d) / d.Dot(d)
	f := a.Add(d.Scale(math.Max(0, math.Min(1, t))))
	e.Change()
	rest := *w
	w.X2, w.Y2 = coord(f.X), coord(f.Y)
	rest.X1, rest.Y1 = coord(f.X), coord(f.Y)
	i := slices.Index(s.Items, eagle.Elem(w))
	s.Items = slices.Insert(s.Items, i+1, eagle.Elem(&rest))
	if stub {
		z := *w
		z.X1, z.Y1 = w.X2, w.Y2
		s.Items = append(s.Items, &z)
	}
	return pt(w.X2, w.Y2)
}

// ViaSpans are the via spans the design rules' layer setup allows, as the
// VIA parameter toolbar lists them ("1-16"; the setup "(1*2+15*16)"
// allows only that one, as Eagle's list).
func (e *Editor) ViaSpans() []string {
	_, pairs := rules.Stack(string(e.boardRules().Get("layerSetup")), "", "")
	var out []string
	for _, p := range pairs {
		out = append(out, fmt.Sprintf("%d-%d", p.From, p.To))
	}
	return out
}

// ActiveViaSpan is VIA's span for its toolbar ("1-16" when none is given).
func (e *Editor) ActiveViaSpan() (string, bool) {
	c, ok := e.active.(*viaCmd)
	if !ok {
		return "", false
	}
	if c.extent == "" {
		return "1-16", true
	}
	return c.extent, true
}

// SetActiveViaSpan sets it, as VIA's extent parameter does.
func (e *Editor) SetActiveViaSpan(s string) {
	if c, ok := e.active.(*viaCmd); ok {
		c.extent = s
	}
}

// onTrack reports whether p is a point of the wires this route laid.
func (c *routeCmd) onTrack(p geom.Pt) bool {
	for _, w := range c.wires {
		if pt(w.X1, w.Y1).Eq(p, 1e-6) || pt(w.X2, w.Y2).Eq(p, 1e-6) {
			return true
		}
	}
	return false
}

// smdStartLayer: a route starting at an SMD goes on the SMD's layer,
// whatever the active one (Eagle: LAYER 16, then ROUTE from R1's SMD,
// routed on Top; tools/parity brd-route-walk-bottom).
func (e *Editor) smdStartLayer(p geom.Pt) {
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	for _, ct := range sc.Contacts {
		if ct.Through || !ct.At.Eq(p, 1e-6) {
			continue
		}
		if ct.Top {
			e.Layer = 1
		} else if ct.Bottom {
			e.Layer = 16
		}
		return
	}
}
