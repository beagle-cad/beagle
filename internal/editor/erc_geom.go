package editor

import (
	"math"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// ercEps is the tolerance for coinciding points (well below Eagle's
// resolution of 1/320000 mm times the grid).
const ercEps = 1e-4

// ercCloseDist is how near a wire end may come to a wire of another
// segment before Eagle reports them as close but unconnected (0.018 inch,
// regardless of the wire widths).
const ercCloseDist = 0.4572

func ercEq(a, b geom.Pt) bool { return a.Eq(b, ercEps) }

// ercPinLine is a pin with its connection point and the other end of its
// line.
type ercPinLine struct {
	name    string
	at, end geom.Pt
}

// ercInstancePins returns the pins of an instance with their lines.
func (e *Editor) ercInstancePins(in *eagle.Instance) []ercPinLine {
	sym := e.instanceSymbol(in)
	if sym == nil {
		return nil
	}
	t := geom.Placement(in.X.MM(), in.Y.MM(), in.Rot.Mirror, in.Rot.Angle)
	var out []ercPinLine
	for _, it := range sym.Items {
		if p, ok := it.(*eagle.Pin); ok {
			l := pinLengthMM(p.Length)
			s, c := geom.SinCosDeg(p.Rot.Angle)
			if p.Rot.Mirror {
				c = -c
			}
			at := pt(p.X, p.Y)
			out = append(out, ercPinLine{p.Name, t.Apply(at), t.Apply(at.Add(geom.Pt{X: c * l, Y: s * l}))})
		}
	}
	return out
}

// ercUnplacedPower returns the power pins of the gates that aren't placed,
// for parts with at least one placed gate.
func (e *Editor) ercUnplacedPower(placed map[[2]string]bool) []ercPin {
	s := e.File.Drawing.Schematic
	if s.Parts == nil {
		return nil
	}
	var out []ercPin
	for _, p := range s.Parts.Parts {
		lib, ds, _ := e.partDeviceset(p)
		if ds == nil || ds.Gates == nil || lib.Symbols == nil {
			continue
		}
		found := false
		for _, g := range ds.Gates.Gates {
			found = found || placed[[2]string{p.Name, g.Name}]
		}
		if !found {
			continue
		}
		for _, g := range ds.Gates.Gates {
			if placed[[2]string{p.Name, g.Name}] {
				continue
			}
			for _, sym := range lib.Symbols.Symbols {
				if sym.Name != g.Symbol {
					continue
				}
				for _, it := range sym.Items {
					pin, ok := it.(*eagle.Pin)
					if !ok {
						continue
					}
					switch {
					case strings.EqualFold(pin.Direction, "pwr"):
						out = append(out, ercPin{part: p.Name, gate: g.Name, pin: pin.Name, dir: "pwr", inst: e.ercInstanceName(p, g.Name)})
					case strings.EqualFold(pin.Direction, "in"):
						// An input of a gate left in the library (the
						// "uninvoked gate" warning).
						out = append(out, ercPin{part: p.Name, gate: g.Name, pin: pin.Name, dir: "in", inst: e.ercInstanceName(p, g.Name)})
					}
				}
				break
			}
		}
	}
	return out
}

// ercCrowdedPoints returns the points where three or more of pts meet, in
// the order of their first occurrence.
func ercCrowdedPoints(pts []geom.Pt) []geom.Pt {
	var out []geom.Pt
	used := make([]bool, len(pts))
	for i, p := range pts {
		if used[i] {
			continue
		}
		n := 1
		for j := i + 1; j < len(pts); j++ {
			if !used[j] && ercEq(p, pts[j]) {
				used[j] = true
				n++
			}
		}
		if n >= 3 {
			out = append(out, p)
		}
	}
	return out
}

func ercHasPoint(pts []geom.Pt, p geom.Pt) bool {
	for _, q := range pts {
		if ercEq(p, q) {
			return true
		}
	}
	return false
}

// ercClose is a wire end close to a wire of another segment: net1 is the
// wire's net, net2 the net of the wire end at.
type ercClose struct {
	net1, net2 string
	at         geom.Pt
}

// ercCloseWires finds the wire ends that come within ercCloseDist of a
// wire of another segment, once for each wire end and wire. Wire ends on
// a bus are left out.
func ercCloseWires(ws []ercWire, buses [][2]geom.Pt) []ercClose {
	type box struct{ minX, minY, maxX, maxY float64 }
	boxes := make([]box, len(ws))
	for i, w := range ws {
		boxes[i] = box{math.Min(w.a.X, w.b.X) - ercCloseDist, math.Min(w.a.Y, w.b.Y) - ercCloseDist, math.Max(w.a.X, w.b.X) + ercCloseDist, math.Max(w.a.Y, w.b.Y) + ercCloseDist}
	}
	in := func(b box, p geom.Pt) bool { return p.X >= b.minX && p.X <= b.maxX && p.Y >= b.minY && p.Y <= b.maxY }
	var out []ercClose
	for _, w := range ws {
		for _, end := range [2]geom.Pt{w.a, w.b} {
			if ercOnBus(end, buses) {
				continue // the wire ends at a bus it joins
			}
			for j, v := range ws {
				if v.seg == w.seg || !in(boxes[j], end) {
					continue
				}
				if geom.SegmentDist(end, v.a, v.b) <= ercCloseDist+ercEps {
					out = append(out, ercClose{net1: v.net, net2: w.net, at: end})
				}
			}
		}
	}
	return out
}

// ercSegIntersect returns the middle of where segments a1-a2 and b1-b2
// meet: their crossing point, or the middle of their common part.
func ercSegIntersect(a1, a2, b1, b2 geom.Pt) (geom.Pt, bool) {
	if math.Max(a1.X, a2.X) < math.Min(b1.X, b2.X)-ercEps || math.Max(b1.X, b2.X) < math.Min(a1.X, a2.X)-ercEps ||
		math.Max(a1.Y, a2.Y) < math.Min(b1.Y, b2.Y)-ercEps || math.Max(b1.Y, b2.Y) < math.Min(a1.Y, a2.Y)-ercEps {
		return geom.Pt{}, false
	}
	da, db := a2.Sub(a1), b2.Sub(b1)
	la, lb := da.Len(), db.Len()
	switch {
	case lb < ercEps:
		if geom.SegmentDist(b1, a1, a2) < ercEps {
			return b1, true
		}
		return geom.Pt{}, false
	case la < ercEps:
		if geom.SegmentDist(a1, b1, b2) < ercEps {
			return a1, true
		}
		return geom.Pt{}, false
	}
	cross := da.Cross(db)
	if math.Abs(cross) < ercEps*la*lb {
		// Parallel: only collinear segments meet.
		if math.Abs(b1.Sub(a1).Cross(da))/la > ercEps {
			return geom.Pt{}, false
		}
		u := da.Scale(1 / la)
		t1, t2 := b1.Sub(a1).Dot(u), b2.Sub(a1).Dot(u)
		lo, hi := math.Max(0, math.Min(t1, t2)), math.Min(la, math.Max(t1, t2))
		if lo > hi+ercEps {
			return geom.Pt{}, false
		}
		return a1.Add(u.Scale((lo + hi) / 2)), true
	}
	d := b1.Sub(a1)
	t := d.Cross(db) / cross
	v := d.Cross(da) / cross
	ta, tb := ercEps/la, ercEps/lb
	if t < -ta || t > 1+ta || v < -tb || v > 1+tb {
		return geom.Pt{}, false
	}
	return a1.Add(da.Scale(t)), true
}

// ercBusWires returns the bus wires of sheet si.
func (e *Editor) ercBusWires(si int) [][2]geom.Pt {
	s := e.File.Drawing.Schematic
	if s.Sheets == nil || si >= len(s.Sheets.Sheets) {
		return nil
	}
	sh := s.Sheets.Sheets[si]
	if sh.Busses == nil {
		return nil
	}
	var out [][2]geom.Pt
	for _, b := range sh.Busses.Buses {
		for _, seg := range b.Segments {
			for _, it := range seg.Items {
				if w, ok := it.(*eagle.Wire); ok {
					out = append(out, [2]geom.Pt{pt(w.X1, w.Y1), pt(w.X2, w.Y2)})
				}
			}
		}
	}
	return out
}

func ercOnBus(p geom.Pt, buses [][2]geom.Pt) bool {
	for _, b := range buses {
		if geom.SegmentDist(p, b[0], b[1]) < ercEps {
			return true
		}
	}
	return false
}

// ercSegPieces returns, for each piece of a segment's wires after the
// first (wires join only end to end), the middle of the piece's first
// wire.
func ercSegPieces(ws []ercWire) []geom.Pt {
	parent := make([]int, len(ws))
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i, a := range ws {
		for j := i + 1; j < len(ws); j++ {
			b := ws[j]
			if ercEq(a.a, b.a) || ercEq(a.a, b.b) || ercEq(a.b, b.a) || ercEq(a.b, b.b) {
				parent[find(j)] = find(i)
			}
		}
	}
	var out []geom.Pt
	seen := map[int]bool{}
	for i, w := range ws {
		r := find(i)
		if seen[r] {
			continue
		}
		if len(seen) > 0 {
			out = append(out, w.a.Add(w.b).Scale(0.5))
		}
		seen[r] = true
	}
	return out
}

// ercPinTouches tells whether a pin of a segment touches one of its wires,
// junctions or other pins.
func ercPinTouches(p ercPin, cs *ercSeg) bool {
	for _, w := range cs.wires {
		if geom.SegmentDist(p.at, w.a, w.b) < ercEps {
			return true
		}
	}
	if ercHasPoint(cs.juncs, p.at) {
		return true
	}
	for _, q := range cs.pins {
		if (q.part != p.part || q.gate != p.gate || q.pin != p.pin) && ercEq(q.at, p.at) {
			return true
		}
	}
	return false
}

// ercSegOnBus tells whether a wire of the segment ends on a bus.
func ercSegOnBus(cs *ercSeg, buses [][2]geom.Pt) bool {
	for _, w := range cs.wires {
		if ercOnBus(w.a, buses) || ercOnBus(w.b, buses) {
			return true
		}
	}
	return false
}
