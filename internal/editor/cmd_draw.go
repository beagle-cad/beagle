package editor

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/poly"
	"beagle/internal/scene"
)

func init() {
	register("LINE", func(e *Editor) Command { return &wireCmd{} })
	register("WIRE", func(e *Editor) Command { return &wireCmd{} })
	register("TEXT", func(e *Editor) Command { return &textCmd{} })
	register("CIRCLE", func(e *Editor) Command { return &circleCmd{} })
	register("RECT", func(e *Editor) Command { return &rectCmd{} })
	register("ARC", func(e *Editor) Command { return &arcCmd{} })
	register("POLYGON", func(e *Editor) Command { return &polygonCmd{} })
}

// numberParam parses a word token as a length in the current unit.
func (e *Editor) numberParam(t command.Token) (eagle.Coord, bool) {
	if t.Kind != command.Word || !command.IsNumber(t.Text) {
		return 0, false
	}
	n, err := command.ParseNumber(t.Text)
	if err != nil {
		return 0, false
	}
	return coord(e.ToMM(n)), true
}

// rotationParam parses an orientation like R90, MR180, SR0.
func rotationParam(t command.Token) (eagle.Rotation, bool) {
	if t.Kind != command.Word {
		return eagle.Rotation{}, false
	}
	s := upper(t.Text)
	if !strings.ContainsRune(s, 'R') {
		return eagle.Rotation{}, false
	}
	r, err := eagle.ParseRotation(s)
	if err != nil {
		return eagle.Rotation{}, false
	}
	return r, true
}

// bendPoints returns the intermediate points between a and b for a wire
// bend style.
func bendPoints(style int, a, b geom.Pt) []geom.Pt {
	dx, dy := b.X-a.X, b.Y-a.Y
	adx, ady := math.Abs(dx), math.Abs(dy)
	sx, sy := sign(dx), sign(dy)
	switch style {
	case 0:
		return []geom.Pt{{X: b.X, Y: a.Y}}
	case 4:
		return []geom.Pt{{X: a.X, Y: b.Y}}
	case 1:
		if adx >= ady {
			return []geom.Pt{{X: a.X + sx*(adx-ady), Y: a.Y}}
		}
		return []geom.Pt{{X: a.X, Y: a.Y + sy*(ady-adx)}}
	case 3:
		m := math.Min(adx, ady)
		return []geom.Pt{{X: a.X + sx*m, Y: a.Y + sy*m}}
	}
	return nil
}

// bendStep is a point of a bent path and the curve of the segment that
// ends there.
type bendStep struct {
	P     geom.Pt
	Curve float64
}

// bendPath is the path from a to b for the wire bend style: the bend's
// corner, then b. With a miter radius set the corner is mitered as Eagle
// does (tools/parity brd-miter-*): a positive radius rounds it with an arc
// of that radius, a negative one cuts it straight between the same
// points, never further from the corner than the shorter leg. Corners
// made by clicking are not mitered.
func (e *Editor) bendPath(a, b geom.Pt) []bendStep { return e.bendPathStyle(e.Params.Bend, a, b) }

// chainPath is bendPath for LINE and NET, whose segments go on from the
// last (chainBend).
func (e *Editor) chainPath(a, b geom.Pt) []bendStep { return e.bendPathStyle(e.chainBend(a, b), a, b) }

// chainBend is the bend style of a LINE or NET segment from a to b: the
// current one (flipped after each segment), except that bends 0 and 4 take
// their pair where the current one's first leg would double back along the
// last leg of the segment that ended at a: after a segment ending upwards,
// bend 4 to a point down and to the right would run back down the wire,
// so Eagle goes right first (tools/parity synth-sch-net-cross-own;
// probe-bends2: a turn of 90 degrees still flips). Bends 1 and 3 only flip.
func (e *Editor) chainBend(a, b geom.Pt) int {
	s := e.Params.Bend
	pair := map[int]int{0: 4, 4: 0}
	o, ok := pair[s]
	if !ok || e.legDir == (geom.Pt{}) || !a.Eq(e.legEnd, 1e-9) {
		return s
	}
	for _, m := range append(bendPoints(s, a, b), b) {
		if d := m.Sub(a); d.Len() > 1e-9 {
			if d.Scale(1/d.Len()).Dot(e.legDir) < -1+1e-9 {
				return o
			}
			break
		}
	}
	return s
}

// commitBend records a LINE or NET segment from a along steps: the style
// it used, flipped for the next one, and its last leg's direction.
func (e *Editor) commitBend(a geom.Pt, steps []bendStep) {
	e.Params.Bend = e.chainBend(a, steps[len(steps)-1].P)
	e.toggleDrawBend()
	from := a
	if len(steps) > 1 {
		from = steps[len(steps)-2].P
	}
	end := steps[len(steps)-1].P
	e.legEnd, e.legDir = end, geom.Pt{}
	if d := end.Sub(from); d.Len() > 1e-9 && steps[len(steps)-1].Curve == 0 {
		e.legDir = d.Scale(1 / d.Len())
	}
}

func (e *Editor) bendPathStyle(style int, a, b geom.Pt) []bendStep {
	if s := style; s == 5 || s == 6 {
		return arcBend(s, a, b)
	}
	var out []bendStep
	prev := a
	for _, m := range bendPoints(style, a, b) {
		if m.Eq(prev, 1e-9) || m.Eq(b, 1e-9) {
			continue
		}
		out = append(out, miterCorner(prev, m, b, e.Params.Miter)...)
		prev = m
	}
	return append(out, bendStep{P: b})
}

// arcBend is the path of bend styles 5 (arc, then straight) and 6
// (straight, then arc), as Eagle's LINE draws them (tools/parity
// brd-line-bend56): a quarter circle of radius the shorter of the
// distances along x and y, ending (5) or starting (6) along the longer
// one, and the straight rest along it.
func arcBend(style int, a, b geom.Pt) []bendStep {
	dx, dy := b.X-a.X, b.Y-a.Y
	r := math.Min(math.Abs(dx), math.Abs(dy))
	if r < 1e-9 {
		return []bendStep{{P: b}}
	}
	// The straight part runs along the longer axis.
	long := geom.Pt{X: sign(dx), Y: 0}
	short := geom.Pt{X: 0, Y: sign(dy)}
	if math.Abs(dy) > math.Abs(dx) {
		long, short = geom.Pt{X: 0, Y: sign(dy)}, geom.Pt{X: sign(dx), Y: 0}
	}
	rest := b.Sub(a).Sub(long.Scale(r)).Sub(short.Scale(r)) // along long
	var from, to geom.Pt                                    // the arc's directions in and out
	var steps []bendStep
	if style == 5 {
		from, to = short, long
		m := a.Add(long.Scale(r)).Add(short.Scale(r))
		steps = append(steps, bendStep{P: m, Curve: math.Copysign(90, from.Cross(to))})
		if rest.Len() > 1e-9 {
			steps = append(steps, bendStep{P: b})
		}
		return steps
	}
	from, to = long, short
	m := a.Add(rest)
	if rest.Len() > 1e-9 {
		steps = append(steps, bendStep{P: m})
	}
	return append(steps, bendStep{P: b, Curve: math.Copysign(90, from.Cross(to))})
}

// miterCorner returns the steps from a to the corner m on the way to b,
// the corner mitered by radius r (see bendPath).
func miterCorner(a, m, b geom.Pt, r float64) []bendStep {
	d1, d2 := m.Sub(a), b.Sub(m)
	l1, l2 := d1.Len(), d2.Len()
	turn := math.Atan2(d1.Cross(d2), d1.Dot(d2)) // counterclockwise positive
	if r == 0 || l1 < 1e-9 || l2 < 1e-9 || math.Abs(turn) < 1e-9 {
		return []bendStep{{P: m}}
	}
	t := math.Min(math.Abs(r)*math.Tan(math.Abs(turn)/2), math.Min(l1, l2))
	p1 := m.Sub(d1.Scale(t / l1))
	p2 := m.Add(d2.Scale(t / l2))
	curve := 0.0
	if r > 0 {
		curve = turn * 180 / math.Pi
	}
	return []bendStep{{P: p1}, {P: p2, Curve: curve}}
}

// stepPts is a bent path from a as points for a preview, arcs drawn as
// short chords.
func stepPts(a geom.Pt, steps []bendStep) []geom.Pt {
	pts := []geom.Pt{a}
	prev := a
	for _, s := range steps {
		if s.Curve != 0 && !s.P.Eq(prev, 1e-9) {
			arc := geom.ArcFromChord(prev, s.P, s.Curve)
			for i := 1; i < 8; i++ {
				g := (arc.Start + arc.Sweep*float64(i)/8) * math.Pi / 180
				pts = append(pts, geom.Pt{X: arc.C.X + arc.R*math.Cos(g), Y: arc.C.Y + arc.R*math.Sin(g)})
			}
		}
		pts = append(pts, s.P)
		prev = s.P
	}
	return pts
}

func sign(v float64) float64 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// --- LINE / WIRE --------------------------------------------------------------

type wireCmd struct {
	prev   *eagle.Wire // the wire drawn last in this gesture
	have   bool
	last   geom.Pt
	curve  float64
	cap    string
	signal string
	// owner of the wires drawn in this gesture (net segment, signal).
	seg *eagle.Segment
	sig *eagle.Signal
	// ends of the straight wires drawn, where they may join wires that
	// were there before (see End).
	joints []geom.Pt
	// flip: a board's bend 1 or 3 flips once the line ends, not after
	// each segment (toggleDrawBend).
	flip bool
}

func (c *wireCmd) Param(e *Editor, t command.Token) (bool, error) {
	switch t.Kind {
	case command.String:
		c.signal = t.Text
		return true, nil
	case command.Word:
		switch upper(t.Text) {
		case "ROUND":
			c.cap = "round"
			return true, nil
		case "FLAT":
			c.cap = "flat"
			return true, nil
		}
		if strings.HasPrefix(t.Text, "@") {
			// Eagle 9.6.1 takes no @radius.
			return true, fmt.Errorf("Invalid option: %s", t.Text)
		}
		if c.have && command.IsNumber(t.Text) {
			v, err := strconv.ParseFloat(strings.ReplaceAll(t.Text, ",", "."), 64)
			if err == nil {
				c.curve = v
				return true, nil
			}
		}
		if w, ok := e.numberParam(t); ok {
			e.Params.Width = w
			return true, nil
		}
		if s, err := command.Match(t.Text, []string{"CONTINUOUS", "LONGDASH", "SHORTDASH", "DASHDOT"}); err == nil {
			e.Params.Style = strings.ToLower(s)
			return true, nil
		}
	}
	return false, nil
}

func (c *wireCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		// The right button changes the wire bend, as Eagle's (nothing is
		// placed and the prompt stays "Left-click to draw ...").
		e.Params.Bend = nextBend(e.Params.Bend, cl.Shift)
		return nil
	}
	if !c.have {
		c.have, c.last = true, cl.At
		return nil
	}
	if cl.At.Eq(c.last, 1e-9) {
		// Two clicks at the same point finish the line.
		c.finish(e)
		return nil
	}
	curve := c.curve
	steps := []bendStep{{P: cl.At, Curve: curve}}
	if curve == 0 {
		steps = e.chainPath(c.last, cl.At)
	}
	e.Change()
	prev := c.last
	for _, s := range steps {
		if !s.P.Eq(prev, 1e-9) {
			c.add(e, prev, s.P, s.Curve)
		}
		prev = s.P
	}
	if curve == 0 {
		e.commitBend(c.last, steps)
		if b := e.Params.Bend; e.Kind == Board && (b == 1 || b == 3) {
			c.flip = true
		}
	} else {
		e.toggleBend()
		e.legDir = geom.Pt{}
	}
	c.last = cl.At
	c.curve = 0
	return nil
}

func (c *wireCmd) add(e *Editor, a, b geom.Pt, curve float64) {
	w := eagle.NewWire()
	w.X1, w.Y1, w.X2, w.Y2 = coord(a.X), coord(a.Y), coord(b.X), coord(b.Y)
	w.Layer = e.Layer
	w.Width = e.Params.Width
	w.Style = e.Params.Style
	w.Curve = roundCurve(curve)
	if curve != 0 && c.cap != "" {
		w.Cap = c.cap
	}
	if e.Kind == Schematic && e.Layer == 91 {
		w.Width = e.Params.NetWidth
	} else if e.Kind == Schematic && e.Layer == 92 {
		w.Width = e.Params.BusWidth
	}
	if curve == 0 && e.extendCollinear(c.prev, a, b, w.Layer, w.Width, w.Style) {
		// A track made longer connects more: the airwires follow.
		e.ratsDirty = e.ratsDirty || (e.Kind == Board && e.Layer >= 1 && e.Layer <= 16)
		return
	}
	c.prev = w
	if w.Curve != 0 {
		c.prev = nil
	} else if !(e.Kind == Schematic && (e.Layer == 91 || e.Layer == 92)) {
		c.joints = append(c.joints, a, b)
	}
	switch {
	case e.Kind == Schematic && (e.Layer == 91 || e.Layer == 92):
		if c.seg == nil {
			c.seg = e.newNetSegment(e.Layer, c.signal)
		}
		c.seg.Items = append(c.seg.Items, w)
	case e.Kind == Board && e.Layer >= 1 && e.Layer <= 16:
		if c.sig == nil {
			c.sig = e.signalFor(c.signal, a)
		}
		c.sig.Items = append(c.sig.Items, w)
		e.ratsDirty = true
	default:
		if items := e.plainItems(); items != nil {
			*items = append(*items, w)
		}
	}
}

// roundCurve keeps curve angles at Eagle's six-decimal precision.
func roundCurve(c float64) float64 { return math.Round(c*1e6) / 1e6 }

func (c *wireCmd) reset() {
	c.have, c.curve, c.seg, c.sig, c.prev, c.joints, c.flip = false, 0, nil, nil, nil, nil, false
}

// finish ends the line: a board's bend 1 or 3 flips now, once
// (default-bend: LINE (0 0) (30 10) with bend 1 leaves bend 3).
func (c *wireCmd) finish(e *Editor) {
	if c.flip {
		e.toggleBend()
	}
	c.reset()
}

// End joins the lines drawn with the wires they continue in a straight
// line (same layer, width and style; SET OPTIMIZING ON): Eagle makes
// LINE (0 0) (10 0); LINE (10 0) (20 0); one wire, on a plain layer and
// in a signal (tools/parity line-join).
func (c *wireCmd) End(e *Editor) error {
	if joints := c.joints; len(joints) > 0 && e.settings().Optimizing() {
		e.optimizeWhere(func(p geom.Pt) bool {
			for _, j := range joints {
				if j.Eq(p, 1e-6) {
					return true
				}
			}
			return false
		})
	}
	c.finish(e)
	return nil
}
func (c *wireCmd) Cancel(e *Editor) { c.finish(e) }

// newNetSegment creates a new net (or bus) with one segment and returns
// the segment. A named net is reused if it exists.
func (e *Editor) newNetSegment(layer int, name string) *eagle.Segment {
	sh := e.sheet()
	seg := eagle.NewSegment()
	if layer == 92 {
		if sh.Busses == nil {
			sh.Busses = eagle.NewBusses()
		}
		if name == "" {
			name = e.nextName("B$")
		}
		b := eagle.NewBus()
		b.Name = sortBusName(name)
		b.Segments = append(b.Segments, seg)
		sh.Busses.Buses = append(sh.Busses.Buses, b)
		return seg
	}
	if sh.Nets == nil {
		sh.Nets = eagle.NewNets()
	}
	if name != "" {
		for _, n := range sh.Nets.Nets {
			if strings.EqualFold(n.Name, name) {
				n.Segments = append(n.Segments, seg)
				return seg
			}
		}
	} else {
		name = e.nextName("N$")
	}
	n := eagle.NewNet()
	n.Name = name
	n.Class = e.Params.Class
	n.Segments = append(n.Segments, seg)
	sh.Nets.Nets = append(sh.Nets.Nets, n)
	return seg
}

// nextName returns prefix followed by the lowest number above all names
// with that prefix in the drawing (nets on all sheets, signals, parts).
func (e *Editor) nextName(prefix string) string {
	max := 0
	used := map[int]bool{}
	consider := func(n string) {
		if strings.HasPrefix(n, prefix) {
			if v, err := strconv.Atoi(n[len(prefix):]); err == nil {
				used[v] = true
				if v > max {
					max = v
				}
			}
		}
	}
	d := e.File.Drawing
	if d.Schematic != nil && d.Schematic.Sheets != nil {
		for _, sh := range d.Schematic.Sheets.Sheets {
			if sh.Nets != nil {
				for _, n := range sh.Nets.Nets {
					consider(n.Name)
				}
			}
			if sh.Busses != nil {
				for _, b := range sh.Busses.Buses {
					consider(b.Name)
				}
			}
		}
		if d.Schematic.Parts != nil {
			for _, p := range d.Schematic.Parts.Parts {
				consider(p.Name)
			}
		}
	}
	if d.Board != nil {
		if d.Board.Signals != nil {
			for _, s := range d.Board.Signals.Signals {
				consider(s.Name)
			}
		}
		if d.Board.Elements != nil {
			for _, el := range d.Board.Elements.Elements {
				consider(el.Name)
			}
		}
	}
	// Nets are numbered by a counter that starts at 0 when the drawing is
	// opened: the next number not in use. A number given out once is not
	// given again in the session, even if the net was renamed (Eagle: N$5
	// renamed to GND, the next net is N$6); numbers below one in use are
	// (a drawing with N$6 and N$8...: the first new net is N$1). Part
	// numbers are max+1, and reused (after UNDO, for one).
	if prefix != "N$" {
		return fmt.Sprintf("%s%d", prefix, max+1)
	}
	if e.lastNumber == nil {
		e.lastNumber = map[string]int{}
	}
	key := e.hier.module + "|" + prefix // each module numbers its own nets
	n := e.lastNumber[key] + 1
	for used[n] {
		n++
	}
	e.lastNumber[key] = n
	return fmt.Sprintf("%s%d", prefix, n)
}

// signalFor returns the signal a new board wire starting at p belongs to:
// the named signal, the signal of a wire end at p, or a new signal.
func (e *Editor) signalFor(name string, p geom.Pt) *eagle.Signal {
	b := e.File.Drawing.Board
	if b.Signals == nil {
		b.Signals = eagle.NewSignals()
	}
	if name != "" {
		for _, s := range b.Signals.Signals {
			if strings.EqualFold(s.Name, name) {
				return s
			}
		}
	} else {
		for _, s := range b.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer == e.Layer {
					if pt(w.X1, w.Y1).Eq(p, 1e-6) || pt(w.X2, w.Y2).Eq(p, 1e-6) {
						return s
					}
				}
			}
		}
		// A wire that starts on a pad joins the pad's signal.
		if c := e.contactAt(p, e.Layer); c != nil {
			for _, s := range b.Signals.Signals {
				for _, it := range s.Items {
					if cr, ok := it.(*eagle.Contactref); ok && cr.Element == c.Element && cr.Pad == c.Pad {
						return s
					}
				}
			}
			s := eagle.NewSignal()
			s.Name = e.nextName("S$")
			cr := eagle.NewContactref()
			cr.Element, cr.Pad = c.Element, c.Pad
			s.Items = append(s.Items, cr)
			b.Signals.Signals = append(b.Signals.Signals, s)
			return s
		}
		name = e.nextName("S$")
	}
	s := eagle.NewSignal()
	s.Name = name
	b.Signals.Signals = append(b.Signals.Signals, s)
	return s
}

// contactAt returns the pad or SMD whose copper on the given layer
// contains p, preferring an exact hit on its center.
func (e *Editor) contactAt(p geom.Pt, layer int) *scene.Contact {
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	var best *scene.Contact
	for i := range sc.Contacts {
		c := &sc.Contacts[i]
		on := c.Through || (layer == 1 && c.Top) || (layer == 16 && c.Bottom)
		if !on {
			continue
		}
		if c.At.Eq(p, 1e-6) {
			return c
		}
		if best == nil && poly.Contains(c.Shape, p) {
			best = c
		}
	}
	return best
}

// --- TEXT -------------------------------------------------------------------

type textCmd struct {
	text string
	rot  eagle.Rotation
	set  bool
}

func (c *textCmd) Param(e *Editor, t command.Token) (bool, error) {
	if r, ok := rotationParam(t); ok && c.set {
		c.rot = r
		return true, nil
	}
	if t.Kind == command.String || t.Kind == command.Word {
		if t.Kind == command.Word && c.set {
			return false, nil
		}
		c.text = unescapeText(t.Text)
		c.set = true
		return true, nil
	}
	return false, nil
}

// unescapeText applies the command line escapes of TEXT: "\n" is a line
// break and "\\" a backslash; other backslash pairs (like "\!") are kept.
func unescapeText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (c *textCmd) Click(e *Editor, cl Click) error {
	if !c.set {
		// Ask for the text (Eagle opens its text dialog); the next click
		// places it.
		if e.prompt("Text", "Enter text:", "", func(v string) error {
			c.text, c.set = v, v != ""
			return nil
		}) {
			return nil
		}
		return fmt.Errorf("TEXT: no text given")
	}
	if cl.Right {
		c.rot.Angle = geom.NormDeg(c.rot.Angle + 90)
		return nil
	}
	e.Change()
	t := eagle.NewText()
	t.X, t.Y = coord(cl.At.X), coord(cl.At.Y)
	t.Size = e.Params.TextSize
	t.Layer = e.Layer
	t.Font = e.Params.Font
	t.Ratio = e.Params.Ratio
	t.Rot = c.rot
	// A text put on a bottom side layer of a board or package is
	// mirrored, to read from that side (Eagle: TEXT on bPlace is written
	// rot="MR0"; tools/parity brd-text-b).
	if (e.Kind == Board || (e.Kind == Library && e.LibKind == "package")) && e.Layer%2 == 0 && oppositeLayer(e.Layer) != e.Layer {
		t.Rot.Mirror = true
	}
	t.Align = e.Params.Align
	t.Distance = e.Params.Distance
	t.Text = c.text
	if items := e.plainItems(); items != nil {
		*items = append(*items, t)
	}
	return nil
}

func (c *textCmd) End(e *Editor) error { return nil }

// --- CIRCLE -----------------------------------------------------------------

type circleCmd struct {
	have   bool
	center geom.Pt
}

func (c *circleCmd) Param(e *Editor, t command.Token) (bool, error) {
	if w, ok := e.numberParam(t); ok {
		e.Params.Width = w
		return true, nil
	}
	return false, nil
}

func (c *circleCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		return nil // nothing is placed with the right button (Eagle)
	}
	if !c.have {
		c.have, c.center = true, cl.At
		return nil
	}
	c.have = false
	r := c.center.Dist(cl.At)
	if r == 0 {
		return nil
	}
	e.Change()
	ci := eagle.NewCircle()
	ci.X, ci.Y = coord(c.center.X), coord(c.center.Y)
	ci.Radius = coord(r)
	ci.Width = e.Params.Width
	ci.Layer = e.Layer
	if items := e.plainItems(); items != nil {
		*items = append(*items, ci)
	}
	return nil
}

func (c *circleCmd) End(e *Editor) error { c.have = false; return nil }
func (c *circleCmd) Cancel(e *Editor)    { c.have = false }

// --- RECT -------------------------------------------------------------------

type rectCmd struct {
	have  bool
	first geom.Pt
	rot   eagle.Rotation
}

func (c *rectCmd) Param(e *Editor, t command.Token) (bool, error) {
	if r, ok := rotationParam(t); ok {
		c.rot = r
		return true, nil
	}
	return false, nil
}

func (c *rectCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		return nil // nothing is placed with the right button (Eagle)
	}
	if !c.have {
		c.have, c.first = true, cl.At
		return nil
	}
	c.have = false
	e.Change()
	r := eagle.NewRectangle()
	x1, y1 := math.Min(c.first.X, cl.At.X), math.Min(c.first.Y, cl.At.Y)
	x2, y2 := math.Max(c.first.X, cl.At.X), math.Max(c.first.Y, cl.At.Y)
	r.X1, r.Y1, r.X2, r.Y2 = coord(x1), coord(y1), coord(x2), coord(y2)
	r.Layer = e.Layer
	r.Rot = c.rot
	if items := e.plainItems(); items != nil {
		*items = append(*items, r)
	}
	return nil
}

func (c *rectCmd) End(e *Editor) error { c.have = false; return nil }
func (c *rectCmd) Cancel(e *Editor)    { c.have = false }

// --- ARC --------------------------------------------------------------------

// arcCmd is ARC. Its direction and cap are the editor's (Params.ArcCCW,
// Params.Cap): Eagle keeps them from one ARC to the next, clockwise and
// round at first (tools/parity arc-dir).
type arcCmd struct {
	pts    []geom.Pt
	signal string
}

func (c *arcCmd) Param(e *Editor, t command.Token) (bool, error) {
	switch t.Kind {
	case command.String:
		c.signal = t.Text
		return true, nil
	case command.Word:
		switch upper(t.Text) {
		case "CW":
			e.Params.ArcCCW = false
			return true, nil
		case "CCW":
			e.Params.ArcCCW = true
			return true, nil
		case "ROUND", "FLAT":
			e.Params.Cap = strings.ToLower(t.Text)
			return true, nil
		}
		if w, ok := e.numberParam(t); ok {
			e.Params.Width = w
			return true, nil
		}
	}
	return false, nil
}

// Click collects three points: a point on the circle, the opposite point
// of its diameter, and a point giving the end angle.
func (c *arcCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		// Mid-arc it turns the arc's direction; before the first point it
		// does nothing (Eagle: the prompt stays at the starting point).
		if len(c.pts) > 0 {
			e.Params.ArcCCW = !e.Params.ArcCCW
		}
		return nil
	}
	c.pts = append(c.pts, cl.At)
	if len(c.pts) < 3 {
		return nil
	}
	a, b, p := c.pts[0], c.pts[1], c.pts[2]
	c.pts = nil
	center := a.Add(b).Scale(0.5)
	r := a.Dist(center)
	if r == 0 {
		return nil
	}
	start := math.Atan2(a.Y-center.Y, a.X-center.X) * 180 / math.Pi
	end := math.Atan2(p.Y-center.Y, p.X-center.X) * 180 / math.Pi
	sweep := geom.NormDeg(end - start)
	if !e.Params.ArcCCW {
		sweep -= 360
	}
	if sweep == 0 || math.Abs(sweep) >= 360 {
		return nil
	}
	s, co := geom.SinCosDeg(end)
	ep := geom.Pt{X: center.X + r*co, Y: center.Y + r*s}
	e.Change()
	wc := &wireCmd{signal: c.signal}
	if e.Params.Cap == "flat" {
		wc.cap = "flat"
	}
	wc.add(e, a, ep, sweep)
	return nil
}

func (c *arcCmd) End(e *Editor) error { c.pts = nil; return nil }
func (c *arcCmd) Cancel(e *Editor)    { c.pts = nil }

// --- POLYGON ----------------------------------------------------------------

type polygonCmd struct {
	pts    []geom.Pt
	curves []float64
	curve  float64
	signal string
	// legs: the first and last leg's direction (signs) of the edge laid
	// last, for the next edge's bend (polygonBend); none after an arc.
	legFirst, legLast geom.Pt
	legs              bool
}

func (c *polygonCmd) Param(e *Editor, t command.Token) (bool, error) {
	switch t.Kind {
	case command.String:
		c.signal = t.Text
		return true, nil
	case command.Word:
		if len(c.pts) > 0 && command.IsNumber(t.Text) {
			v, err := strconv.ParseFloat(strings.ReplaceAll(t.Text, ",", "."), 64)
			if err == nil {
				c.curve = v
				return true, nil
			}
		}
		if w, ok := e.numberParam(t); ok {
			e.Params.Width = w
			return true, nil
		}
		if !command.IsNumber(t.Text) && len(c.pts) == 0 {
			if _, err := lookupCommand(t.Text); err != nil {
				c.signal = t.Text
				return true, nil
			}
		}
	}
	return false, nil
}

func (c *polygonCmd) Click(e *Editor, cl Click) error {
	if cl.Right {
		// The right button changes the wire bend, as Eagle's (nothing is
		// placed and the prompt stays "Left-click to draw ...").
		e.Params.Bend = nextBend(e.Params.Bend, cl.Shift)
		return nil
	}
	n := len(c.pts)
	if n > 0 && (cl.At.Eq(c.pts[n-1], 1e-9) || cl.At.Eq(c.pts[0], 1e-9)) {
		if n >= 3 {
			if c.curve == 0 && cl.At.Eq(c.pts[0], 1e-9) {
				// The closing segment bends like the others (polygonBend).
				c.addBend(e, cl.At)
			}
			return c.finish(e)
		}
		return nil
	}
	if n > 0 {
		if c.curve == 0 {
			c.addBend(e, cl.At)
			c.curves = append(c.curves, 0)
		} else {
			c.curves = append(c.curves, c.curve)
			c.legs = false
		}
	}
	c.curve = 0
	c.pts = append(c.pts, cl.At)
	return nil
}

// addBend adds the bend's vertices between the last vertex and p (a
// vertex's curve is that of the edge starting there), leaving the curve
// of the edge to p to be added.
func (c *polygonCmd) addBend(e *Editor, p geom.Pt) {
	a := c.pts[len(c.pts)-1]
	steps := e.bendPathStyle(c.polygonBend(e.Params.Bend, a, p), a, p)
	// The legs laid, for the next edge.
	prev, first := a, true
	for _, s := range steps {
		if d := s.P.Sub(prev); d.Len() > 1e-9 {
			dir := geom.Pt{X: sign(d.X), Y: sign(d.Y)}
			if first {
				c.legFirst, first = dir, false
			}
			c.legLast = dir
		}
		prev = s.P
	}
	c.legs = !first
	for _, s := range steps[:len(steps)-1] {
		c.curves = append(c.curves, s.Curve)
		c.pts = append(c.pts, s.P)
	}
	if last := steps[len(steps)-1]; last.Curve != 0 {
		c.curves[len(c.curves)-1] = last.Curve
	}
}

// polygonBend is the bend of a typed polygon's edge from a to b. Eagle
// keeps the polygon's bend from edge to edge (it does not flip it after
// each edge as LINE does, nor for the next command), but takes the bend's
// pair (0 and 4, 1 and 3) where the bend's first leg would run back along
// the last edge's last leg, or where its second leg would go on in that
// last leg's direction while its first leg differs from the last edge's
// first (the pair then makes the two legs one). Eagle, tools/parity
// brd-polygon-bends04, brd-polygon-bends13, brd-polygon-typed-diag,
// brd-bend-series.
func (c *polygonCmd) polygonBend(style int, a, b geom.Pt) int {
	other := map[int]int{0: 4, 4: 0, 1: 3, 3: 1}
	o, ok := other[style]
	if !ok || !c.legs {
		return style
	}
	first, second, ok := bendLegs(style, a, b)
	if !ok {
		return style
	}
	back := first == geom.Pt{X: -c.legLast.X, Y: -c.legLast.Y}
	along := second == c.legLast && first != c.legFirst
	if back || along {
		return o
	}
	return style
}

// bendLegs are the directions (signs) of the first and last leg of the path
// from a to b in a bend style.
func bendLegs(style int, a, b geom.Pt) (first, last geom.Pt, ok bool) {
	prev := a
	for _, p := range append(bendPoints(style, a, b), b) {
		if d := p.Sub(prev); d.Len() > 1e-9 {
			dir := geom.Pt{X: sign(d.X), Y: sign(d.Y)}
			if !ok {
				first, ok = dir, true
			}
			last = dir
		}
		prev = p
	}
	return first, last, ok
}

func (c *polygonCmd) finish(e *Editor) error {
	pts, curves := c.pts, append(c.curves, c.curve)
	c.pts, c.curves, c.curve, c.legs = nil, nil, 0, false
	e.Change()
	p := eagle.NewPolygon()
	p.Width = e.Params.Width
	p.Layer = e.Layer
	for i, q := range pts {
		v := eagle.NewVertex()
		v.X, v.Y = coord(q.X), coord(q.Y)
		v.Curve = roundCurve(curves[i])
		p.Vertexes = append(p.Vertexes, v)
	}
	if e.Kind == Board && e.Layer >= 1 && e.Layer <= 16 {
		if e.Params.Isolate != 0 {
			p.Isolate = eagle.Some(e.Params.Isolate)
		}
		if e.Params.Pour != "solid" {
			p.Pour = e.Params.Pour
		}
		// Eagle writes a signal polygon's rank only when it is not 1, and
		// its spacing once CHANGE SPACING has set one (tools/parity
		// change-defaults).
		if e.Params.Rank != 1 {
			p.Rank = e.Params.Rank
		}
		if e.Params.spacingSet {
			p.Spacing = eagle.Some(e.Params.Spacing)
		}
		p.Thermals = e.Params.Thermals
		p.Orphans = e.Params.Orphans
		sig := e.signalFor(c.signal, pts[0])
		sig.Items = append(sig.Items, p)
		return nil
	}
	if items := e.plainItems(); items != nil {
		*items = append(*items, p)
	}
	return nil
}

func (c *polygonCmd) End(e *Editor) error {
	if len(c.pts) >= 3 {
		return c.finish(e)
	}
	c.pts, c.curves, c.legs = nil, nil, false
	return nil
}

func (c *polygonCmd) Cancel(e *Editor) { c.pts, c.curves, c.legs = nil, nil, false }

// toggleBend flips the bend style after each committed segment, as Eagle
// does: 0 and 4 alternate, as do 1 and 3, so that consecutive segments
// continue in the direction the previous one ended. SET WIRE_BEND resets it.
func (e *Editor) toggleBend() {
	switch e.Params.Bend {
	case 0:
		e.Params.Bend = 4
	case 4:
		e.Params.Bend = 0
	case 1:
		e.Params.Bend = 3
	case 3:
		e.Params.Bend = 1
	}
}

// toggleDrawBend is toggleBend after a LINE or NET segment: in a board
// Eagle keeps bends 1 and 3 while the line goes on (tools/parity
// brd-bend-series: LINE with bend 3 lays every segment 45 degrees first)
// and flips them once it ends (wireCmd.finish); in schematics they flip
// after each segment (tools/parity probe-bends, probe-bends2).
func (e *Editor) toggleDrawBend() {
	if b := e.Params.Bend; e.Kind == Board && (b == 1 || b == 3) {
		return
	}
	e.toggleBend()
}

// extendCollinear extends prev to b instead of adding a new wire a-b when
// the two would lie on one straight line in the same direction (Eagle's
// OPTIMIZING while drawing).
func (e *Editor) extendCollinear(prev *eagle.Wire, a, b geom.Pt, layer int, width eagle.Coord, style string) bool {
	if prev == nil || prev.Curve != 0 || prev.Layer != layer || prev.Width != width || prev.Style != style || !e.settings().Optimizing() {
		return false
	}
	p1, p2 := pt(prev.X1, prev.Y1), pt(prev.X2, prev.Y2)
	if !p2.Eq(a, 1e-9) {
		return false
	}
	d1, d2 := p2.Sub(p1), b.Sub(a)
	if math.Abs(d1.Cross(d2)) > 1e-9 || d1.Dot(d2) <= 0 {
		return false
	}
	prev.X2, prev.Y2 = coord(b.X), coord(b.Y)
	return true
}

// sortBusName puts the members of a bus name in order, as Eagle stores
// them ('Z,A,2' becomes '2,A,Z'); a "name:" prefix stays in front.
func sortBusName(name string) string {
	prefix, members := "", name
	if i := strings.LastIndex(name, ":"); i >= 0 {
		prefix, members = name[:i+1], name[i+1:]
	}
	parts := strings.Split(members, ",")
	sort.Strings(parts)
	return prefix + strings.Join(parts, ",")
}
