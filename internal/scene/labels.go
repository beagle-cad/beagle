package scene

import (
	"math"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/font"
	"beagle/internal/geom"
)

// LabelOptions selects the names Eagle writes over a board's copper
// (Settings > Misc): pad names (SET PAD_NAMES), signal names on pads and
// on traces (Option.SignalNamesOnPads, ...OnTraces) and via lengths
// (Option.ViaLength).
type LabelOptions struct {
	PadNames, SignalsOnPads, SignalsOnTraces, ViaLengths bool
}

// The label stroke ratio, and the line pitch of two-line pad labels.
const labelRatio = 8

// AddBoardLabels adds the labels the options ask for, as Eagle 9.6.1 shows
// them (tools/refharness/uisteps/settings.py): pad names in the vector
// font along a pad's long side, sized to fit inside; the pad's signal name
// as a second line under it; each via's layers ("1-16") across it; and
// signal names along traces, repeated along long ones. Pad and via labels
// are Label items, trace names Name items (Eagle: the Unrouted layer's
// color). Each carries its text size, for the minimum visible text size.
func AddBoardLabels(s *Scene, b *eagle.Board, o LabelOptions) {
	if b == nil {
		return
	}
	sigOf := map[[2]string]string{}
	if b.Signals != nil {
		for _, sig := range b.Signals.Signals {
			for _, it := range sig.Items {
				if c, ok := it.(*eagle.Contactref); ok {
					sigOf[[2]string{c.Element, c.Pad}] = sig.Name
				}
			}
		}
	}
	if o.PadNames || o.SignalsOnPads {
		for _, c := range s.Contacts {
			var lines []string
			if o.PadNames {
				lines = append(lines, c.Pad)
			}
			if n := sigOf[[2]string{c.Element, c.Pad}]; o.SignalsOnPads && n != "" {
				lines = append(lines, n)
			}
			addContactLabel(s, c, lines)
		}
	}
	if b.Signals == nil || !(o.SignalsOnTraces || o.ViaLengths) {
		return
	}
	viaDia := map[*eagle.Via]float64{}
	if o.ViaLengths {
		for _, it := range s.Items {
			if v, ok := it.Ref.(*eagle.Via); ok && it.Layer == 18 && it.Prim != nil {
				viaDia[v] = math.Max(viaDia[v], it.Prim.W)
			}
		}
	}
	for _, sig := range b.Signals.Signals {
		for _, it := range sig.Items {
			switch w := it.(type) {
			case *eagle.Wire:
				if o.SignalsOnTraces && w.Layer >= 1 && w.Layer <= 16 && w.Curve == 0 && w.Width > 0 {
					addTraceNames(s, w, sig)
				}
			case *eagle.Via:
				if o.ViaLengths {
					addViaLength(s, w, sig, viaDia[w])
				}
			}
		}
	}
}

// addContactLabel writes one or two lines centered on a contact, along its
// long side: one line at half the short side (at most 2 mm), two lines at
// a fifth of it; narrower if a line would not fit 0.9 of the long side.
func addContactLabel(s *Scene, c Contact, lines []string) {
	bb := c.Shape.Bounds()
	if bb.Empty() || len(lines) == 0 || lines[0] == "" {
		return
	}
	w, h := bb.W(), bb.H()
	vertical := h > w*1.2
	long, short := w, h
	if vertical {
		long, short = h, w
	}
	size := 0.5 * short
	if len(lines) > 1 {
		size = 0.2 * short
	}
	for _, l := range lines {
		if adv := font.Advance(l, font.Vector, size, labelRatio); adv > 0.9*long {
			size *= 0.9 * long / adv
		}
	}
	size = math.Min(size, 2.0)
	place := geom.Translate(bb.Center().X, bb.Center().Y)
	if vertical {
		place = geom.Rotate(90).Then(place)
	}
	layer := 17
	if !c.Through {
		layer = 1
		if c.Bottom {
			layer = 16
		}
	}
	sh, _ := s.text(TextSpec{Value: strings.Join(lines, "\n"), Font: "vector", Size: size, Ratio: labelRatio, Distance: 50,
		Align: "center", Place: place})
	s.add(Item{Layer: layer, Kind: Label, Shape: sh, Ref: c.Ref, TextSize: size})
}

// addTraceNames writes a signal's name along a straight trace, at 0.8 of
// its width: at the middle, or, on a trace longer than the name's pitch
// (four widths a character, Eagle's measured spacing), at each of the
// points dividing it into equal parts no longer than that. A name longer
// than the trace is left out.
func addTraceNames(s *Scene, w *eagle.Wire, sig *eagle.Signal) {
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	l := a.Dist(b)
	size := 0.8 * w.Width.MM()
	if l == 0 || font.Advance(sig.Name, font.Vector, size, labelRatio) > l {
		return
	}
	pitch := 4 * w.Width.MM() * float64(len([]rune(sig.Name)))
	n := max(2, int(math.Ceil(l/pitch-1e-9)))
	ang := math.Atan2(b.Y-a.Y, b.X-a.X) * 180 / math.Pi
	for i := 1; i < n; i++ {
		f := float64(i) / float64(n)
		p := geom.Pt{X: a.X + (b.X-a.X)*f, Y: a.Y + (b.Y-a.Y)*f}
		sh, _ := s.text(TextSpec{Value: sig.Name, Font: "vector", Size: size, Ratio: labelRatio, Distance: 50,
			Align: "center", Place: geom.Rotate(ang).Then(geom.Translate(p.X, p.Y))})
		s.add(Item{Layer: w.Layer, Kind: Name, Shape: sh, Ref: w, Owner: sig, TextSize: size})
	}
}

// addViaLength writes a via's layers ("1-16") across it, a third of its
// diameter (dia, mm) high and at most 0.85 of it wide.
func addViaLength(s *Scene, v *eagle.Via, sig *eagle.Signal, dia float64) {
	c := pt(v.X, v.Y)
	if dia == 0 {
		dia = v.Diameter.MM()
	}
	if dia <= 0 || v.Extent == "" {
		return
	}
	size := dia / 3
	if adv := font.Advance(v.Extent, font.Vector, size, labelRatio); adv > 0.85*dia {
		size *= 0.85 * dia / adv
	}
	sh, _ := s.text(TextSpec{Value: v.Extent, Font: "vector", Size: size, Ratio: labelRatio, Distance: 50,
		Align: "center", Place: geom.Translate(c.X, c.Y)})
	s.add(Item{Layer: 18, Kind: Label, Shape: sh, Ref: v, Owner: sig, TextSize: size})
}
