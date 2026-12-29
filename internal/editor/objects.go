package editor

import (
	"math"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// RefKind is the type of a selectable object.
type RefKind int

const (
	RWire RefKind = iota
	RText
	RCircle
	RRect
	RPolygon
	RFrame
	RHole
	RDimension
	RPad
	RSmd
	RPin
	RInstance // schematic part gate
	RElement  // board part
	RVia
	RJunction
	RLabel
	RAttribute  // smashed attribute of a part
	RGate       // gate of a deviceset (device editing)
	RModuleinst // module instance (hierarchical schematics)
	RSpline     // spline (board Dimension layer)
)

// Ref identifies an object in the drawing and where it lives.
type Ref struct {
	Kind RefKind
	Obj  any // *eagle.Wire, *eagle.Text, ...
	// Owner is the containing net, bus, signal, part instance or element
	// (nil for plain objects).
	Owner any
	// Seg is the net or bus segment of schematic net objects.
	Seg *eagle.Segment
	// Items is the slice holding the object, for deletion.
	Items *[]eagle.Elem
}

// Hit is a picked object with the selected point.
type Hit struct {
	Ref
	// Point is where the object was grabbed (its selection point).
	Point geom.Pt
	// End is 0 or 1 when a wire was grabbed at an end, -1 in between.
	End  int
	Dist float64
}

// plainItems returns the item list objects are added to and picked from in
// the current context.
func (e *Editor) plainItems() *[]eagle.Elem {
	d := e.File.Drawing
	switch e.Kind {
	case Schematic:
		sh := e.sheet()
		if sh == nil {
			return nil
		}
		if sh.Plain == nil {
			sh.Plain = eagle.NewPlain()
		}
		return &sh.Plain.Items
	case Board:
		if d.Board.Plain == nil {
			d.Board.Plain = eagle.NewPlain()
		}
		return &d.Board.Plain.Items
	case Library:
		switch e.LibKind {
		case "package":
			if p := e.libPackage(); p != nil {
				return &p.Items
			}
		case "symbol":
			if s := e.libSymbol(); s != nil {
				return &s.Items
			}
		}
	}
	return nil
}

func (e *Editor) sheet() *eagle.Sheet {
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil || e.Sheet < 0 || e.Sheet >= len(s.Sheets.Sheets) {
		return nil
	}
	return s.Sheets.Sheets[e.Sheet]
}

func (e *Editor) library() *eagle.Library { return e.File.Drawing.Library }

func (e *Editor) libPackage() *eagle.Package {
	l := e.library()
	if l == nil || l.Packages == nil {
		return nil
	}
	for _, p := range l.Packages.Packages {
		if p.Name == e.LibObject {
			return p
		}
	}
	return nil
}

func (e *Editor) libSymbol() *eagle.Symbol {
	l := e.library()
	if l == nil || l.Symbols == nil {
		return nil
	}
	for _, s := range l.Symbols.Symbols {
		if s.Name == e.LibObject {
			return s
		}
	}
	return nil
}

// --- Geometry helpers for picking -------------------------------------------

func distToSeg(p, a, b geom.Pt) float64 {
	d := b.Sub(a)
	l2 := d.Dot(d)
	if l2 == 0 {
		return p.Dist(a)
	}
	t := p.Sub(a).Dot(d) / l2
	t = math.Max(0, math.Min(1, t))
	return p.Dist(a.Add(d.Scale(t)))
}

func wireDist(w *eagle.Wire, p geom.Pt) float64 {
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	if w.Curve == 0 {
		return distToSeg(p, a, b)
	}
	arc := geom.ArcFromChord(a, b, w.Curve)
	pts := arc.Points()
	d := math.Inf(1)
	for i := 0; i+1 < len(pts); i++ {
		d = math.Min(d, distToSeg(p, pts[i], pts[i+1]))
	}
	return d
}

// pickWire returns the hit for a wire. A click within endRadius of an end
// grabs that end; otherwise the wire is grabbed at its midpoint.
func pickWire(w *eagle.Wire, p geom.Pt, endRadius float64) (float64, int, geom.Pt) {
	d := wireDist(w, p)
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	da, db := p.Dist(a), p.Dist(b)
	switch {
	case da <= endRadius && da <= db:
		return d, 0, a
	case db <= endRadius:
		return d, 1, b
	}
	return d, -1, wireMid(w)
}

// wireMid returns the midpoint of a wire (on the arc for curved wires).
func wireMid(w *eagle.Wire) geom.Pt {
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	if w.Curve == 0 {
		return a.Add(b).Scale(0.5)
	}
	arc := geom.ArcFromChord(a, b, w.Curve)
	s, c := geom.SinCosDeg(arc.Start + arc.Sweep/2)
	return geom.Pt{X: arc.C.X + arc.R*c, Y: arc.C.Y + arc.R*s}
}

// Pick finds the object nearest to p within the pick tolerance among the
// objects of the current context, filtered by accept (nil accepts all).
// During a GUI click of a command that asks (see pickask.go), several
// objects there raise the selection question instead: nothing is picked
// until it is answered; the answer then picks the chosen object.
func (e *Editor) Pick(p geom.Pt, accept func(Ref) bool) (Hit, bool) {
	hits := e.pickAll(p, accept)
	if len(hits) == 0 {
		return Hit{Dist: math.Inf(1)}, false
	}
	if e.forced != nil {
		for _, h := range hits {
			if h.Obj == e.forced.Obj {
				return h, true
			}
		}
	}
	if h, ok := e.hubPick(hits); ok {
		return h, true
	}
	if e.askPick && len(hits) > 1 && e.question == nil && e.asksAmong(hits) {
		e.question = &pickQuestion{cands: hits}
		return Hit{Dist: math.Inf(1)}, false
	}
	// Without the question: the closest; on ties, the more specific
	// object (higher kind values: parts, pins, junctions, labels).
	best := hits[0]
	for _, h := range hits[1:] {
		if h.Dist < best.Dist-1e-9 || (math.Abs(h.Dist-best.Dist) <= 1e-9 && h.Kind > best.Kind) {
			best = h
		}
	}
	if i := e.padTrackAt(best, hits); i >= 0 && math.Abs(hits[i].Dist-best.Dist) <= 1e-9 {
		return hits[i], true
	}
	return best, true
}

// PickTolerance is the selection radius for typed coordinates, in mm. The
// GUI sets it from the zoom level.
var PickTolerance = 1.0

func (e *Editor) pickTolerance() float64 {
	if e.PickTol > 0 {
		return e.PickTol
	}
	return PickTolerance
}

// hitTest returns the distance from p to an object and its grab point.
func (e *Editor) hitTest(r Ref, p geom.Pt) (Hit, bool) {
	h := Hit{Ref: r, End: -1}
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		h.Dist, h.End, h.Point = pickWire(o, p, e.GridStep(false)/2)
	case *eagle.Text:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Circle:
		c := pt(o.X, o.Y)
		h.Point = c
		h.Dist = math.Min(p.Dist(c), math.Abs(p.Dist(c)-o.Radius.MM()))
	case *eagle.Rectangle:
		x1, y1, x2, y2 := o.X1.MM(), o.Y1.MM(), o.X2.MM(), o.Y2.MM()
		h.Point = geom.Pt{X: (x1 + x2) / 2, Y: (y1 + y2) / 2}
		corners := []geom.Pt{{X: x1, Y: y1}, {X: x2, Y: y1}, {X: x2, Y: y2}, {X: x1, Y: y2}}
		h.Dist = math.Inf(1)
		for i := range corners {
			h.Dist = math.Min(h.Dist, distToSeg(p, corners[i], corners[(i+1)%4]))
		}
		h.Dist = math.Min(h.Dist, p.Dist(h.Point))
	case *eagle.Polygon:
		h.Dist = math.Inf(1)
		vs := o.Vertexes
		for i := range vs {
			a, b := pt(vs[i].X, vs[i].Y), pt(vs[(i+1)%len(vs)].X, vs[(i+1)%len(vs)].Y)
			if d := distToSeg(p, a, b); d < h.Dist {
				h.Dist, h.Point = d, p
			}
		}
	case *eagle.Frame:
		x1, y1, x2, y2 := o.X1.MM(), o.Y1.MM(), o.X2.MM(), o.Y2.MM()
		corners := []geom.Pt{{X: x1, Y: y1}, {X: x2, Y: y1}, {X: x2, Y: y2}, {X: x1, Y: y2}}
		h.Dist = math.Inf(1)
		for i := range corners {
			h.Dist = math.Min(h.Dist, distToSeg(p, corners[i], corners[(i+1)%4]))
		}
		h.Point = geom.Pt{X: x1, Y: y1}
	case *eagle.Hole:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Pad:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Smd:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Pin:
		// A pin is picked anywhere along its line.
		h.Point = pt(o.X, o.Y)
		a := o.Rot.Angle * math.Pi / 180
		l := pinLengthMM(o.Length)
		h.Dist = distToSeg(p, h.Point, h.Point.Add(geom.Pt{X: l * math.Cos(a), Y: l * math.Sin(a)}))
	case *eagle.Instance:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Moduleinst:
		return e.hitModuleinst(h, o, p)
	case *eagle.Gate:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Element:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Via:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Junction:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Label:
		h.Point = pt(o.X, o.Y)
		h.Dist = p.Dist(h.Point)
	case *eagle.Attribute:
		if !o.X.Set {
			return h, false
		}
		h.Point = pt(o.X.V, o.Y.Or(0))
		h.Dist = p.Dist(h.Point)
	case *eagle.Dimension:
		h.Point = pt(o.X1, o.Y1)
		h.Dist = distToSeg(p, pt(o.X1, o.Y1), pt(o.X2, o.Y2))
		// The dimension line picks too (Eagle: CHANGE at a point on it).
		a, b, q := pt(o.X1, o.Y1), pt(o.X2, o.Y2), pt(o.X3, o.Y3)
		switch o.Dtype {
		case "horizontal":
			a.Y, b.Y = q.Y, q.Y
		case "vertical":
			a.X, b.X = q.X, q.X
		case "", "parallel", "diameter":
			if d := b.Sub(a); d.Len() > 0 {
				u := d.Scale(1 / d.Len())
				n := geom.Pt{X: -u.Y, Y: u.X}
				off := n.Scale(q.Sub(a).Dot(n))
				a, b = a.Add(off), b.Add(off)
			}
		default:
			b = a
		}
		if a != b {
			h.Dist = math.Min(h.Dist, distToSeg(p, a, b))
		}
	case *eagle.Spline:
		pts := scene.SplinePoints(o, geom.Identity)
		if len(pts) == 0 {
			return h, false
		}
		h.Point, h.Dist = pts[0], p.Dist(pts[0])
		for i := 0; i+1 < len(pts); i++ {
			h.Dist = math.Min(h.Dist, distToSeg(p, pts[i], pts[i+1]))
		}
	default:
		return h, false
	}
	return h, true
}

// eachObject calls f for every selectable object in the current context.
func (e *Editor) eachObject(f func(Ref)) {
	plain := e.plainItems()
	eachItems := func(items *[]eagle.Elem, owner any, seg *eagle.Segment) {
		if items == nil {
			return
		}
		for _, it := range *items {
			r := Ref{Obj: it, Owner: owner, Seg: seg, Items: items}
			switch it.(type) {
			case *eagle.Wire:
				r.Kind = RWire
			case *eagle.Text:
				r.Kind = RText
			case *eagle.Circle:
				r.Kind = RCircle
			case *eagle.Rectangle:
				r.Kind = RRect
			case *eagle.Polygon:
				r.Kind = RPolygon
			case *eagle.Frame:
				r.Kind = RFrame
			case *eagle.Hole:
				r.Kind = RHole
			case *eagle.Dimension:
				r.Kind = RDimension
			case *eagle.Pad:
				r.Kind = RPad
			case *eagle.Smd:
				r.Kind = RSmd
			case *eagle.Pin:
				r.Kind = RPin
			case *eagle.Via:
				r.Kind = RVia
			case *eagle.Junction:
				r.Kind = RJunction
			case *eagle.Label:
				r.Kind = RLabel
			case *eagle.Spline:
				r.Kind = RSpline
			default:
				continue
			}
			f(r)
		}
	}
	eachItems(plain, nil, nil)
	switch e.Kind {
	case Schematic:
		sh := e.sheet()
		if sh == nil {
			return
		}
		if sh.Instances != nil {
			for _, in := range sh.Instances.Instances {
				f(Ref{Kind: RInstance, Obj: in})
				for _, a := range in.Attributes {
					f(Ref{Kind: RAttribute, Obj: a, Owner: in})
				}
			}
		}
		if sh.Moduleinsts != nil {
			for _, mi := range sh.Moduleinsts.Moduleinsts {
				f(Ref{Kind: RModuleinst, Obj: mi})
				for _, a := range mi.Attributes {
					f(Ref{Kind: RAttribute, Obj: a, Owner: mi})
				}
			}
		}
		if sh.Nets != nil {
			for _, n := range sh.Nets.Nets {
				for _, s := range n.Segments {
					eachItems(&s.Items, n, s)
				}
			}
		}
		if sh.Busses != nil {
			for _, b := range sh.Busses.Buses {
				for _, s := range b.Segments {
					eachItems(&s.Items, b, s)
				}
			}
		}
	case Board:
		b := e.File.Drawing.Board
		if b.Elements != nil {
			for _, el := range b.Elements.Elements {
				f(Ref{Kind: RElement, Obj: el})
				for _, a := range el.Attributes {
					f(Ref{Kind: RAttribute, Obj: a, Owner: el})
				}
			}
		}
		if b.Signals != nil {
			for _, s := range b.Signals.Signals {
				eachItems(&s.Items, s, nil)
			}
		}
	case Library:
		if ds := e.libDeviceset(); ds != nil && ds.Gates != nil {
			for _, g := range ds.Gates.Gates {
				f(Ref{Kind: RGate, Obj: g, Owner: ds})
			}
		}
	}
}

// removeItem deletes an object from its item list.
func removeItem(items *[]eagle.Elem, obj any) bool {
	for i, it := range *items {
		if any(it) == obj {
			*items = append((*items)[:i], (*items)[i+1:]...)
			return true
		}
	}
	return false
}

// FindByName finds an object by name as INFO name and MOVE name do: parts,
// elements, pads, pins, nets and signals.
func (e *Editor) FindByName(name string) (Ref, bool) { return e.findByName(name) }

// PinPos is a pin of a placed part (or a pad of an element) and where it
// is.
type PinPos struct {
	Gate string  `json:"gate,omitempty"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// PartPins lists the pins of a part's gates on the current sheet, or the
// pads of a board element, with their positions in mm.
func (e *Editor) PartPins(name string) []PinPos {
	var out []PinPos
	if b := e.File.Drawing.Board; b != nil && b.Elements != nil {
		for _, el := range b.Elements.Elements {
			if strings.EqualFold(el.Name, name) {
				for _, c := range e.elementPads(el) {
					out = append(out, PinPos{Name: c.name, X: c.at.X, Y: c.at.Y})
				}
			}
		}
		return out
	}
	if s := e.sheet(); s != nil && s.Instances != nil {
		for _, in := range s.Instances.Instances {
			if strings.EqualFold(in.Part, name) {
				for _, c := range e.instancePins(in) {
					out = append(out, PinPos{Gate: in.Gate, Name: c.name, X: c.at.X, Y: c.at.Y})
				}
			}
		}
	}
	return out
}
