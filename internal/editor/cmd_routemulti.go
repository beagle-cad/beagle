package editor

import (
	"fmt"
	"math"
	"sort"

	"beagle/internal/autoroute"
	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

func init() {
	register("ROUTEMULTI", func(e *Editor) Command { return &routeMultiCmd{} })
	register("ROUTEDIFF", func(e *Editor) Command { return &routeMultiCmd{diff: true} })
}

// routeLeg is one track routed by ROUTEMULTI or ROUTEDIFF.
type routeLeg struct {
	sig    *eagle.Signal
	last   geom.Pt // where the track ends so far
	target geom.Pt // the airwire's other end
	t      float64 // ROUTEMULTI: offset along the selection line
}

// routeMultiCmd is ROUTEMULTI and ROUTEDIFF.
//
// ROUTEMULTI: pairs of left clicks draw selection lines; the signals whose
// pads, vias or wires a line crosses are selected (each with the airwire
// at the crossed object), the right button starts routing them all.
// Every left click then commits a segment of each track, the tracks
// keeping the spacing of their start objects along the selection line
// (INCSPACING, DECSPACING and MINSPACING change it). A click on the end
// of an airwire finishes all tracks at their own airwire ends.
//
// ROUTEDIFF: a click on an airwire (or the copper) of a differential pair
// (NAME_P and NAME_N in one net class) starts both signals; each click
// commits the pair's centerline, the two tracks running parallel at the
// net class's width plus clearance. A click on the end of an airwire
// completes both tracks with the quick router.
type routeMultiCmd struct {
	diff  bool
	have  bool
	line  *geom.Pt // ROUTEMULTI: start of the selection line being drawn
	sel   []routeLeg
	dir   geom.Pt // ROUTEMULTI: the selection line's direction
	legs  []routeLeg
	layer int
	width eagle.Coord // ROUTEDIFF: the pair's track width
	drill eagle.Coord
	pitch float64 // ROUTEDIFF: distance of the two centerlines
}

func (c *routeMultiCmd) name() string {
	if c.diff {
		return "ROUTEDIFF"
	}
	return "ROUTEMULTI"
}

func (c *routeMultiCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word {
		return false, nil
	}
	if command.IsNumber(t.Text) && !c.diff {
		n, err := command.ParseNumber(t.Text)
		if err != nil {
			return true, err
		}
		e.Params.Width = eagle.FromMM(e.ToMM(n))
		return true, nil
	}
	words := []string{"SWAPEND"}
	if !c.diff {
		words = append(words, "INCSPACING", "DECSPACING", "MINSPACING")
	}
	k, err := command.Match(t.Text, words)
	if err != nil {
		return false, nil
	}
	switch k {
	case "SWAPEND":
		for i := range c.legs {
			// Routing goes on from the other end of the airwire.
			l := &c.legs[i]
			l.last, l.target = l.target, l.last
		}
	case "INCSPACING", "DECSPACING":
		step := e.GridStep(false)
		if k == "DECSPACING" {
			step = -step
		}
		c.respace(func(i int, t float64) float64 { return t + float64(i)*step*sign(c.spread()) })
	case "MINSPACING":
		rl := e.boardRules()
		p := e.Params.Width.MM() + rl.Get("mdWireWire").MM()
		s := sign(c.spread())
		if s == 0 {
			s = 1
		}
		c.respace(func(i int, t float64) float64 { return float64(i) * p * s })
	}
	return true, nil
}

// spread is the offset of the last track from the first.
func (c *routeMultiCmd) spread() float64 {
	if len(c.legs) < 2 {
		return 0
	}
	return c.legs[len(c.legs)-1].t - c.legs[0].t
}

func (c *routeMultiCmd) respace(f func(i int, t float64) float64) {
	for i := range c.legs {
		c.legs[i].t = f(i, c.legs[i].t-c.legs[0].t)
	}
}

func (c *routeMultiCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Board {
		return fmt.Errorf("%s: only in a board", c.name())
	}
	if !c.have {
		if c.diff {
			return c.startDiff(e, cl.At)
		}
		return c.selectMulti(e, cl)
	}
	if cl.Right {
		e.Params.Bend = nextBend(e.Params.Bend, cl.Shift)
		return nil
	}
	// A click on an airwire's end finishes.
	for _, l := range c.legs {
		if cl.Pos.Dist(l.target) <= e.pickTolerance() {
			return c.complete(e)
		}
	}
	p := e.snapGrid(cl.At)
	ends := c.next(e, p)
	if ends == nil {
		return nil
	}
	c.commit(e, ends)
	return nil
}

// next returns where each track goes for a cursor position.
func (c *routeMultiCmd) next(e *Editor, p geom.Pt) []geom.Pt {
	out := make([]geom.Pt, len(c.legs))
	if !c.diff {
		for i, l := range c.legs {
			out[i] = p.Add(c.dir.Scale(l.t))
		}
		return out
	}
	// The pair's centerline goes to p; P keeps its side.
	a, b := c.legs[0].last, c.legs[1].last
	mid := a.Add(b).Scale(0.5)
	u := p.Sub(mid)
	if u.Len() < 1e-9 {
		return nil
	}
	n := u.Norm().Perp()
	s := 1.0
	if a.Sub(b).Dot(n) < 0 {
		s = -1
	}
	h := c.pitch / 2
	out[0] = p.Add(n.Scale(h * s))
	out[1] = p.Add(n.Scale(-h * s))
	return out
}

// commit adds each track's segment to its new end (with vias where the
// layer changed).
func (c *routeMultiCmd) commit(e *Editor, ends []geom.Pt) {
	e.Change()
	layer := e.routeLayer()
	width := e.Params.Width
	if c.diff {
		width = c.width
	}
	for i := range c.legs {
		l := &c.legs[i]
		if layer != c.layer && !e.throughContactAt(l.last) {
			v := eagle.NewVia()
			v.X, v.Y = coord(l.last.X), coord(l.last.Y)
			v.Extent = "1-16"
			if ls := e.copperStack(); len(ls) > 0 {
				v.Extent = fmt.Sprintf("%d-%d", ls[0], ls[len(ls)-1])
			}
			v.Drill = e.viaDrill()
			if c.diff {
				v.Drill = c.drill
			}
			if e.Params.Diameter > 0 {
				v.Diameter = e.Params.Diameter
			}
			v.Shape = e.Params.ViaShape
			l.sig.Items = append(l.sig.Items, v)
		}
		pts := dedupe(append(append([]geom.Pt{l.last}, bendPoints(e.Params.Bend, l.last, ends[i])...), ends[i]))
		for k := 0; k+1 < len(pts); k++ {
			w := eagle.NewWire()
			w.X1, w.Y1, w.X2, w.Y2 = coord(pts[k].X), coord(pts[k].Y), coord(pts[k+1].X), coord(pts[k+1].Y)
			w.Layer, w.Width = layer, width
			l.sig.Items = append(l.sig.Items, w)
		}
		l.last = ends[i]
	}
	c.layer = layer
	e.toggleBend()
	e.ratsDirty = true
}

// complete finishes the tracks at their airwire ends: ROUTEMULTI with a
// last segment each, ROUTEDIFF with the quick router.
func (c *routeMultiCmd) complete(e *Editor) error {
	defer c.reset()
	if !c.diff {
		ends := make([]geom.Pt, len(c.legs))
		for i, l := range c.legs {
			ends[i] = l.target
		}
		c.commit(e, ends)
		return nil
	}
	var conns []autoroute.QuickConn
	for _, l := range c.legs {
		conns = append(conns, autoroute.QuickConn{Signal: l.sig.Name, From: l.last, To: l.target, Strict: true})
	}
	res, err := e.quickRoute(autoroute.QuickOptions{Conns: conns, Width: c.width.MM(), Drill: c.drill.MM()})
	if err != nil {
		return err
	}
	if res.Failed > 0 {
		e.msg("Route failed")
	}
	e.ratsDirty = true
	return nil
}

func (c *routeMultiCmd) reset() {
	diff := c.diff
	*c = routeMultiCmd{diff: diff}
}

// startDiff begins ROUTEDIFF at a differential pair's airwire.
func (c *routeMultiCmd) startDiff(e *Editor, at geom.Pt) error {
	s, w, ok := e.pickAirwire(at)
	if !ok {
		return nil
	}
	o := e.diffPartner(s)
	if o == nil {
		e.msg("%s is not part of a differential pair", s.Name)
		return nil
	}
	ow := nearestAirwire(o, w)
	if ow == nil {
		return nil
	}
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	if at.Dist(b) < at.Dist(a) {
		a, b = b, a
	}
	oa, ob := pt(ow.X1, ow.Y1), pt(ow.X2, ow.Y2)
	if a.Dist(ob) < a.Dist(oa) {
		oa, ob = ob, oa
	}
	legs := []routeLeg{{sig: s, last: a, target: b}, {sig: o, last: oa, target: ob}}
	if !isDiffPositive(s) {
		legs[0], legs[1] = legs[1], legs[0]
	}
	// Width, clearance and drill come from the net class.
	rl := e.boardRules()
	cw, cd := e.classWidthDrill(s.Class)
	width := math.Max(cw, rl.Get("msWidth").MM())
	gap := math.Max(rl.Get("mdWireWire").MM(), rules.ClassClearance(e.File.Drawing.Board, s.Class, s.Class))
	c.legs, c.have = legs, true
	c.width = eagle.FromMM(width)
	c.drill = eagle.FromMM(math.Max(cd, rl.Get("msDrill").MM()))
	c.pitch = width + gap
	c.layer = e.routeLayer()
	e.toggleBend()
	return nil
}

// selectMulti handles ROUTEMULTI's clicks before routing: selection lines
// and the right button that starts.
func (c *routeMultiCmd) selectMulti(e *Editor, cl Click) error {
	if cl.Right {
		if len(c.sel) == 0 {
			return nil
		}
		c.legs, c.sel, c.line, c.have = c.sel, nil, nil, true
		c.layer = e.routeLayer()
		e.toggleBend()
		return nil
	}
	if c.line == nil {
		p := cl.At
		c.line = &p
		return nil
	}
	a, b := *c.line, cl.At
	c.line = nil
	d := b.Sub(a)
	if d.Len() < 1e-9 {
		return nil
	}
	if len(c.sel) == 0 {
		c.dir = d.Norm()
	}
	for _, s := range e.signalsCrossing(a, b) {
		if c.selected(s) {
			continue
		}
		// The airwire nearest where the line crosses the signal.
		q := e.crossingPoint(s, a, b)
		var best *eagle.Wire
		bd := math.Inf(1)
		for _, w := range airwiresOf(s) {
			for _, end := range []geom.Pt{pt(w.X1, w.Y1), pt(w.X2, w.Y2)} {
				if dd := end.Dist(q); dd < bd {
					best, bd = w, dd
				}
			}
		}
		if best == nil {
			continue
		}
		start, target := pt(best.X1, best.Y1), pt(best.X2, best.Y2)
		if target.Dist(q) < start.Dist(q) {
			start, target = target, start
		}
		c.sel = append(c.sel, routeLeg{sig: s, last: start, target: target})
	}
	// The tracks keep their start objects' spacing along the line.
	if len(c.sel) > 0 {
		sort.SliceStable(c.sel, func(i, j int) bool { return c.sel[i].last.Dot(c.dir) < c.sel[j].last.Dot(c.dir) })
		for i := range c.sel {
			c.sel[i].t = c.sel[i].last.Sub(c.sel[0].last).Dot(c.dir)
		}
	}
	return nil
}

func (c *routeMultiCmd) selected(s *eagle.Signal) bool {
	for _, l := range c.sel {
		if l.sig == s {
			return true
		}
	}
	return false
}

// crossingPoint returns the point of a signal's copper nearest a line.
func (e *Editor) crossingPoint(s *eagle.Signal, a, b geom.Pt) geom.Pt {
	best, bd := a, math.Inf(1)
	try := func(p geom.Pt) {
		if d := geom.SegmentDist(p, a, b); d < bd {
			best, bd = p, d
		}
	}
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Via:
			try(pt(o.X, o.Y))
		case *eagle.Wire:
			if o.Layer >= 1 && o.Layer <= 16 {
				try(pt(o.X1, o.Y1))
				try(pt(o.X2, o.Y2))
			}
		}
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	for _, ct := range sc.Contacts {
		if e.signalOfContact(ct.Element, ct.Pad) == s {
			try(ct.At)
		}
	}
	return best
}

func (c *routeMultiCmd) End(e *Editor) error {
	c.reset()
	return nil
}

func (c *routeMultiCmd) Cancel(e *Editor) { c.reset() }

func (c *routeMultiCmd) busy() bool { return c.have || c.line != nil || len(c.sel) > 0 }

func (c *routeMultiCmd) Preview(e *Editor, at geom.Pt) Preview {
	if !c.have {
		if c.line != nil {
			return Preview{Lines: [][]geom.Pt{{*c.line, at}}}
		}
		return Preview{}
	}
	ends := c.next(e, e.snapGrid(at))
	if ends == nil {
		return Preview{}
	}
	var pv Preview
	for i, l := range c.legs {
		pv.Lines = append(pv.Lines, append(append([]geom.Pt{l.last}, bendPoints(e.Params.Bend, l.last, ends[i])...), ends[i]))
	}
	return pv
}
