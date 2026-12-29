package editor

import (
	"fmt"
	"math"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("MEANDER", func(e *Editor) Command { return &meanderCmd{} })
}

// meanderCmd is MEANDER [length] • •: the first click picks a straight
// signal wire and where the meander starts, the second where it ends
// (along the wire) and how far it swings out (to the side clicked). With a
// target length the swing is reduced so that the signal gets that long.
// The loops keep the wire-to-wire clearance between them.
type meanderCmd struct {
	target float64 // target signal length in mm (0: as far as clicked)
	sig    *eagle.Signal
	wire   *eagle.Wire
	from   float64 // start along the wire (mm from its first end)
}

func (c *meanderCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Word && command.IsNumber(t.Text) {
		n, err := command.ParseNumber(t.Text)
		if err != nil {
			return true, err
		}
		c.target = e.ToMM(n)
		return true, nil
	}
	return false, nil
}

func (c *meanderCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Board {
		return fmt.Errorf("MEANDER: only in a board")
	}
	if c.wire == nil {
		h, ok := e.Pick(cl.Pos, func(r Ref) bool {
			w, isWire := r.Obj.(*eagle.Wire)
			_, isSig := r.Owner.(*eagle.Signal)
			return isWire && isSig && w.Curve == 0 && w.Layer >= 1 && w.Layer <= 16
		})
		if !ok {
			return nil
		}
		c.sig, c.wire = h.Owner.(*eagle.Signal), h.Obj.(*eagle.Wire)
		c.from = c.along(cl.At)
		return nil
	}
	pts := c.meander(e, cl.At)
	if len(pts) < 3 {
		// Eagle's second click ends the meander even when it makes none
		// ("Left-click to select wire to meander" again).
		c.sig, c.wire = nil, nil
		return nil
	}
	e.Change()
	w := c.wire
	var repl []eagle.Elem
	for i := 0; i+1 < len(pts); i++ {
		n := eagle.Clone(w)
		n.X1, n.Y1, n.X2, n.Y2 = coord(pts[i].X), coord(pts[i].Y), coord(pts[i+1].X), coord(pts[i+1].Y)
		repl = append(repl, n)
	}
	for i, it := range c.sig.Items {
		if it == eagle.Elem(w) {
			items := append([]eagle.Elem{}, c.sig.Items[:i]...)
			items = append(items, repl...)
			c.sig.Items = append(items, c.sig.Items[i+1:]...)
			break
		}
	}
	c.sig, c.wire = nil, nil
	e.ratsDirty = true
	return nil
}

func (c *meanderCmd) End(e *Editor) error {
	c.sig, c.wire = nil, nil
	return nil
}

func (c *meanderCmd) Cancel(e *Editor) { c.sig, c.wire = nil, nil }

func (c *meanderCmd) Preview(e *Editor, at geom.Pt) Preview {
	if c.wire == nil {
		return Preview{}
	}
	return Preview{Lines: [][]geom.Pt{c.meander(e, at)}}
}

// along returns the distance of p's projection from the wire's first end,
// within the wire.
func (c *meanderCmd) along(p geom.Pt) float64 {
	a, b := pt(c.wire.X1, c.wire.Y1), pt(c.wire.X2, c.wire.Y2)
	d := b.Sub(a)
	l := d.Len()
	if l == 0 {
		return 0
	}
	return math.Max(0, math.Min(l, p.Sub(a).Dot(d)/l))
}

// signalLength is the routed length of a signal (copper wires).
func signalLength(s *eagle.Signal) float64 {
	n := 0.0
	for _, it := range s.Items {
		if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
			n += pt(w.X1, w.Y1).Dist(pt(w.X2, w.Y2))
		}
	}
	return n
}

// meander returns the new path of the wire for the second click at p: the
// wire up to the start, square loops to the side of p, and the rest of the
// wire.
func (c *meanderCmd) meander(e *Editor, p geom.Pt) []geom.Pt {
	w := c.wire
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	l := a.Dist(b)
	if l == 0 {
		return nil
	}
	dir := b.Sub(a).Scale(1 / l)
	norm := geom.Pt{X: -dir.Y, Y: dir.X}
	from, to := c.from, c.along(p)
	if to < from {
		from, to = to, from
	}
	amp := p.Sub(a).Dot(norm)
	side := 1.0
	if amp < 0 {
		side, amp = -1, -amp
	}
	// Loops are spaced by the wire width plus the clearance.
	width := w.Width.MM()
	gap := width + e.boardRules().Get("mdWireWire").MM()
	pitch := 2 * gap
	loops := int(math.Floor((to - from) / pitch))
	if loops < 1 || amp < gap/2 {
		return []geom.Pt{a, b}
	}
	if c.target > 0 {
		// Each loop adds twice its swing.
		need := c.target - signalLength(c.sig)
		if need <= 0 {
			return []geom.Pt{a, b}
		}
		if n := int(math.Ceil(need / (2 * amp))); n < loops {
			loops = n
		}
		amp = math.Min(amp, need/(2*float64(loops)))
	}
	at := func(s, h float64) geom.Pt { return a.Add(dir.Scale(s)).Add(norm.Scale(side * h)) }
	pts := []geom.Pt{a}
	start := from + ((to-from)-float64(loops)*pitch)/2
	for i := 0; i < loops; i++ {
		s := start + float64(i)*pitch
		pts = append(pts, at(s, 0), at(s, amp), at(s+gap, amp), at(s+gap, 0))
	}
	pts = append(pts, b)
	return dedupe(pts)
}
