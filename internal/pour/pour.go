// Package pour computes the copper of signal polygons ("polygon pour"),
// following Eagle's documented rules:
//
//   - The polygon outline is the centerline of the polygon's border; copper
//     reaches width/2 beyond it.
//   - Objects of other signals on the same layer are kept clear by the
//     larger of the polygon's isolate value and the design rule clearance
//     for that object type (wire, pad, via, SMD) and net classes.
//   - The board outline (Dimension layer) and holes are kept clear by the
//     copper/dimension distance; restrict layers are excluded.
//   - Polygons of other signals with a lower rank number take precedence.
//   - Pads and vias of the polygon's own signal connect through thermals
//     (an isolation gap crossed by four spokes) unless thermals are off.
//   - The remaining area is filled with the polygon's width as the minimum
//     feature size: it is shrunk and grown again by width/2.
//   - Islands not connected to the signal are removed unless orphans are
//     enabled. Hatched polygons keep a border of one width plus a grid.
package pour

import (
	"math"
	"runtime"
	"sort"
	"sync"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/poly"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// stripSlack is how much narrower than the polygon's width (plus the
// clearance margin) a strip between clearance zones may be and still be
// poured: Eagle pours strips of exactly its width.
const stripSlack = 2*0.002 + 0.0001

// outlineStroke is the width of the stroke that stands for a zero-width
// outline line; its clearance is measured from the line.
const outlineStroke = 0.001

// spokeLanding is the slack in where a thermal spoke's end meets the
// polygon's pen (the pen's area is cut a clearance margin short).
const spokeLanding = 0.01

// spokeSide is how much less than (tw-w)/2 the pen's area may be from a
// spoke's center line where it lands (fitted to the spokes beside copper
// Eagle keeps: on 0.152 mm polygons Eagle draws them 0.0638 from the line
// and not 0.0639 away).
const spokeSide = spokeLanding + 0.0025

// spokeEdge is how far inside the polygon's outline a spoke must land to
// join a piece of it on its own: a spoke along the outline (a DIL's
// pads centered on it) is drawn but only carries the join of the
// pad's other copper.
const spokeEdge = 0.001

// spokeWidth is the width of an object's thermal spokes, as Eagle's help
// gives it ("Thermal dimensions"): half the drill of a pad or via, half
// the smaller side of an SMD, at least the polygon's width w and at most
// twice it.
func spokeWidth(o object, w float64) float64 {
	tw := 2 * w
	switch x := o.ref.(type) {
	case *eagle.Pad:
		tw = x.Drill.MM() / 2
	case *eagle.Via:
		tw = x.Drill.MM() / 2
	case *eagle.Smd:
		tw = math.Min(x.Dx.MM(), x.Dy.MM()) / 2
	}
	return math.Min(math.Max(tw, w), 2*w)
}

// Result is the copper of one signal polygon.
type Result struct {
	Polygon *eagle.Polygon
	Signal  *eagle.Signal
	Layer   int
	Copper  geom.Shape
}

// object is a piece of copper (or keepout) relevant to pouring.
type object struct {
	layer    int // 1..16 for copper on one layer; 0 for all copper layers
	signal   *eagle.Signal
	kind     string // "wire", "pad", "via", "smd", "other"
	shape    geom.Shape
	center   geom.Pt
	ref      any
	thermals bool
	rot      float64
	// probes are points inside the object, for connectivity tests.
	probes []geom.Pt
}

// Board pours all signal polygons of a board. sc must be the scene built
// for the same board (it provides the geometry of pads, vias and wires).
func Board(b *eagle.Board, sc *scene.Scene, r *rules.Rules) []Result {
	if b == nil || b.Signals == nil {
		return nil
	}
	if r == nil {
		r = rules.FromEagle(b.Designrules)
	}
	// Map element pads to signals.
	padSig := map[[2]string]*eagle.Signal{}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if c, ok := it.(*eagle.Contactref); ok {
				padSig[[2]string{c.Element, c.Pad}] = s
			}
		}
	}
	classOf := map[*eagle.Signal]int{}
	for _, s := range b.Signals.Signals {
		classOf[s] = s.Class
	}
	classClear := classClearances(b)

	// Collect copper objects per layer from the scene.
	var objs []object
	var dimension, holes geom.Shape
	restrict := map[int]geom.Shape{}
	for i := range sc.Items {
		it := &sc.Items[i]
		var sig *eagle.Signal
		switch o := it.Owner.(type) {
		case *eagle.Signal:
			sig = o
		case *eagle.Element:
			switch p := it.Ref.(type) {
			case *eagle.Pad:
				sig = padSig[[2]string{o.Name, p.Name}]
			case *eagle.Smd:
				sig = padSig[[2]string{o.Name, p.Name}]
			}
		}
		switch {
		case it.Layer >= 1 && it.Layer <= 16 && it.Kind == scene.Fill:
			if _, isPoly := it.Ref.(*eagle.Polygon); isPoly && sig != nil {
				continue // signal polygons are poured, not obstacles
			}
			kind := "other"
			th := false
			switch o := it.Ref.(type) {
			case *eagle.Wire:
				if sig != nil {
					kind = "wire"
				}
			case *eagle.Smd:
				kind = "smd"
				th = o.Thermals
			}
			probes := []geom.Pt{it.At}
			if wr, ok := it.Ref.(*eagle.Wire); ok && sig != nil {
				probes = []geom.Pt{{X: wr.X1.MM(), Y: wr.Y1.MM()}, {X: wr.X2.MM(), Y: wr.Y2.MM()}}
			}
			objs = append(objs, object{layer: it.Layer, signal: sig, kind: kind, shape: it.Shape, ref: it.Ref,
				center: it.At, thermals: th, probes: probes, rot: padRot(it.Owner, it.Ref)})
		case (it.Layer == 17 || it.Layer == 18) && it.Kind == scene.Fill:
			// Pads and vias: one item per side; map sides to layers.
			kind := "pad"
			th := true
			switch o := it.Ref.(type) {
			case *eagle.Via:
				kind = "via"
				th = r.Get("slThermalsForVias").Int() != 0
			case *eagle.Pad:
				th = o.Thermals
			default:
				// Other copper on the Pads or Vias layer (a plain polygon):
				// on every copper layer, an obstacle like any other.
				kind, th = "other", false
			}
			var layers []int
			switch it.Side {
			case scene.TopSide:
				layers = []int{1}
			case scene.BottomSide:
				layers = []int{16}
			case scene.InnerSide:
				layers = []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
			case scene.AnySide:
				layers = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
			}
			for _, l := range layers {
				objs = append(objs, object{layer: l, signal: sig, kind: kind, shape: it.Shape, ref: it.Ref,
					center: it.At, thermals: th, probes: []geom.Pt{it.At}, rot: padRot(it.Owner, it.Ref)})
			}
		case it.Layer == 20:
			_, isWire := it.Ref.(*eagle.Wire)
			if _, isSpline := it.Ref.(*eagle.Spline); isSpline {
				isWire = true
			}
			if isWire && it.Kind == scene.Hairline {
				// Zero-width outline lines: a thin stroke along the path (the
				// out-and-back contour has no area to offset).
				for _, c := range it.Shape {
					dimension = append(dimension, geom.StrokePolyline(c, outlineStroke)...)
				}
			} else if it.Kind == scene.Hairline {
				holes = append(holes, it.Shape...) // hole outlines (filled disc contours)
			} else {
				dimension = append(dimension, it.Shape...)
			}
		case it.Layer == 41 || it.Layer == 42:
			restrict[it.Layer] = append(restrict[it.Layer], it.Shape...)
		}
	}
	dimClear := r.Get("mdCopperDimension").MM()

	// Gather signal polygons and sort by rank.
	type job struct {
		p   *eagle.Polygon
		sig *eagle.Signal
	}
	var jobs []job
	cutouts := map[int]geom.Shape{}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if p, ok := it.(*eagle.Polygon); ok && p.Layer >= 1 && p.Layer <= 16 {
				if p.Pour == "cutout" {
					cutouts[p.Layer] = append(cutouts[p.Layer], outline(p))
					continue
				}
				jobs = append(jobs, job{p, s})
			}
		}
	}
	sort.SliceStable(jobs, func(i, j int) bool { return rankOf(jobs[i].p) < rankOf(jobs[j].p) })

	// pourOne pours a polygon, given the polygons poured before it on its
	// layer.
	pourOne := func(jb job, done []Result) Result {
		p, sig := jb.p, jb.sig
		w := p.Width.MM()
		iso := p.Isolate.Or(0).MM()
		layer := p.Layer
		base := geom.Shape{outline(p)}
		bb := base.Bounds().Inflate(w + 10)

		// Obstacles are grouped by clearance and offset in batches. keep
		// lists obstacles that also block thermal spokes (everything but
		// the polygon's own thermal gaps).
		groups := map[float64][]geom.Shape{}
		var keep []*keepout
		var own []object
		addCutK := func(s geom.Shape, d float64, k bool) {
			if len(s) == 0 {
				return
			}
			if d < 0 {
				d = 0
			}
			groups[d] = append(groups[d], s)
			if k {
				keep = append(keep, &keepout{shape: s, d: d, bb: s.Bounds().Inflate(d)})
			}
		}
		addCut := func(s geom.Shape, d float64) { addCutK(s, d, true) }
		for _, o := range objs {
			if o.layer != layer || !o.shape.Bounds().Overlaps(bb) {
				continue
			}
			if o.signal == sig && sig != nil {
				own = append(own, o)
				if (o.kind == "pad" || o.kind == "via" || o.kind == "smd") && o.thermals && p.Thermals {
					addCutK(o.shape, r.ThermalIsolate(), false)
				}
				continue
			}
			c := iso
			switch o.kind {
			case "wire", "other":
				c = math.Max(c, r.Get("mdWireWire").MM())
			case "pad", "smd":
				c = math.Max(c, r.Get("mdWirePad").MM())
			case "via":
				c = math.Max(c, r.Get("mdWireVia").MM())
			}
			// Net class clearance; copper of no signal counts as class 0.
			c = math.Max(c, classClear(classOf[sig], classOf[o.signal]))
			addCut(eagleZone(o, c, w), 0)
		}
		// The polygon's isolation holds against the board's edge and holes
		// too (isolate 0.6096, copper 0.6097 from the edge
		// with a 20 mil dimension rule).
		edge := math.Max(dimClear, iso)
		addCut(dimension, edge-outlineStroke/2)
		for _, h := range holes {
			addCut(holeZone(h, edge, w), 0)
		}
		switch layer {
		case 1:
			addCut(restrict[41], 0)
		case 16:
			addCut(restrict[42], 0)
		}
		addCut(cutouts[layer], 0)
		// Higher-priority polygons of other signals.
		for _, prev := range done {
			if prev.Layer != layer || prev.Signal == sig || rankOf(prev.Polygon) >= rankOf(p) {
				continue
			}
			c := math.Max(iso, r.Get("mdWireWire").MM())
			c = math.Max(c, classClear(classOf[sig], classOf[prev.Signal]))
			addCut(prev.Copper, c)
		}
		// Offset arcs are inscribed: allow for their deviation so the copper
		// keeps the full distance. The centers are cut a little less, so
		// that a strip exactly the polygon's width between two clearance
		// zones is kept as Eagle keeps it (two long pads 1.016 mm
		// apart, 0.3048 mm clearance, width 0.4064); the copper is then held to
		// the full distance. The pen's center keeps off the clearance zones grown
		// with sharp corners (Eagle grows its polygons so); the copper, the
		// centers grown back by the pen, is the same, but a neck past a zone's
		// corner closes (an octagon pad's and a
		// round pad's zones 0.40896 apart, a 0.4064 pen, cut).
		margin := 2 * poly.ArcTolerance
		cut := offsetAll(groups, w/2+margin-stripSlack, true)

		centers := poly.Difference(base, cut)
		held := offsetAll(groups, margin, false)
		copper := poly.Difference(poly.Offset(centers, w/2), held)
		if p.Pour == "hatch" {
			copper = hatch(copper, w, p.Spacing.Or(eagle.FromMM(1.27)).MM())
		}
		// Thermal spokes.
		pen := poly.Offset(centers, spokeLanding)
		inner := poly.Intersection(pen, poly.Offset(base, -spokeEdge))
		var spokes geom.Shape
		joins := make([]geom.Shape, len(own))
		edges := make([]geom.Shape, len(own))
		if p.Thermals {
			// Boxed once: each pad's spokes are tested against them.
			bCopper, bCenters, bPen, bInner := poly.Box(copper), poly.Box(centers), poly.Box(pen), poly.Box(inner)
			for i, o := range own {
				if !o.thermals || (o.kind != "pad" && o.kind != "via" && o.kind != "smd") {
					continue
				}
				var graze geom.Shape
				joins[i], edges[i], graze = thermalSpokes(o, r.ThermalIsolate(), w, spokeWidth(o, w), bCopper, bCenters, bPen, bInner, keep)
				spokes = append(append(append(spokes, joins[i]...), edges[i]...), graze...)
			}
		}
		if len(spokes) > 0 {
			copper = poly.Union(copper, spokes)
		}
		// Orphans: keep the areas the polygon's pen reaches (pieces of its
		// centers' area: two pieces whose copper only overlaps across a
		// neck narrower than the pen are apart) where it reaches a
		// point of the own signal (a wire's end) or its copper (a spoke's
		// end, a pad). Copper the pen's edge only overlaps does not join (a
		// via below the polygon's edge), nor does a wire that
		// only crosses the area.
		if !p.Orphans {
			for i, o := range own {
				if o.kind != "wire" {
					joins[i] = append(joins[i], o.shape...)
				}
			}
			joined := func(rs geom.Shape) bool {
				rb := rs.Bounds()
				for i, o := range own {
					for _, q := range o.probes {
						if rb.Contains(q) && poly.Contains(rs, q) {
							return true
						}
					}
					// Thermal spokes reach pads whose centers lie in the gap.
					if rb.Overlaps(joins[i].Bounds()) && poly.Overlaps(rs, joins[i]) {
						return true
					}
				}
				return false
			}
			if p.Pour == "hatch" {
				var kept geom.Shape
				for _, isl := range poly.Islands(copper) {
					if is := isl.Shape(); joined(is) {
						kept = append(kept, is...)
					}
				}
				copper = kept
			} else {
				isls := poly.Islands(centers)
				areas := make([]geom.Shape, len(isls))
				in := make([]bool, len(isls))
				for k, isl := range isls {
					areas[k] = poly.Offset(isl.Shape(), spokeLanding)
					in[k] = joined(areas[k])
				}
				// A pad's spokes along the outline join nothing of their
				// own but carry the join of the pieces its own copper on
				// the layer reaches (its other spokes, tracks, other pads'
				// spokes): the GND pads of DILs on the
				// outline, the pieces beside them kept on the bottom, where
				// tracks or spokes reach the pour above, orphans on the
				// top; a resistor with a track to a connector's spokes.
				seen := make([]bool, len(own))
				type carry struct{ from, to []int }
				var carries []carry
				for e := range own {
					if len(edges[e]) == 0 || seen[e] {
						continue
					}
					grp := []int{e}
					seen[e] = true
					for q := 0; q < len(grp); q++ {
						a := own[grp[q]].shape
						ab := a.Bounds()
						for j, o := range own {
							if !seen[j] && ab.Overlaps(o.shape.Bounds()) && poly.Overlaps(a, o.shape) {
								seen[j] = true
								grp = append(grp, j)
							}
						}
					}
					hits := func(k int, s geom.Shape) bool {
						return len(s) > 0 && areas[k].Bounds().Overlaps(s.Bounds()) && poly.Overlaps(areas[k], s)
					}
					var c carry
					for k := range isls {
						ab := areas[k].Bounds()
						from, to := false, false
						for _, j := range grp {
							to = to || hits(k, edges[j])
							from = from || hits(k, joins[j])
							for _, q := range own[j].probes {
								from = from || ab.Contains(q) && poly.Contains(areas[k], q)
							}
						}
						if from {
							c.from = append(c.from, k)
						}
						if to {
							c.to = append(c.to, k)
						}
					}
					carries = append(carries, c)
				}
				for more := true; more; {
					more = false
					for _, c := range carries {
						on := false
						for _, k := range c.from {
							on = on || in[k]
						}
						for _, k := range c.to {
							if on && !in[k] {
								in[k], more = true, true
							}
						}
					}
				}
				var reached geom.Shape
				for k, isl := range isls {
					if in[k] {
						reached = append(reached, isl.Shape()...)
					}
				}
				copper = poly.Difference(poly.Offset(reached, w/2), held)
				var kept geom.Shape
				cb := copper.Bounds()
				for _, isl := range poly.Islands(spokes) {
					if is := isl.Shape(); cb.Overlaps(is.Bounds()) && poly.Overlaps(is, copper) {
						kept = append(kept, is...)
					}
				}
				if len(kept) > 0 {
					copper = poly.Union(copper, kept)
				}
			}
		}
		return Result{Polygon: p, Signal: sig, Layer: layer, Copper: copper}
	}

	// Layers are independent: pour them in parallel, each in rank order.
	byLayer := map[int][]int{}
	for i, jb := range jobs {
		byLayer[jb.p.Layer] = append(byLayer[jb.p.Layer], i)
	}
	results := make([]Result, len(jobs))
	var wg sync.WaitGroup
	for _, idx := range byLayer {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A polygon gives way only to those of lower ranks: the
			// polygons of one rank pour at once (idx is in rank order).
			var done []Result
			for k := 0; k < len(idx); {
				j := k
				for j < len(idx) && rankOf(jobs[idx[j]].p) == rankOf(jobs[idx[k]].p) {
					j++
				}
				var rw sync.WaitGroup
				for _, i := range idx[k:j] {
					rw.Add(1)
					go func() {
						defer rw.Done()
						results[i] = pourOne(jobs[i], done)
					}()
				}
				rw.Wait()
				for _, i := range idx[k:j] {
					done = append(done, results[i])
				}
				k = j
			}
		}()
	}
	wg.Wait()
	return results
}

// keepout is an obstacle with its clearance, for clipping thermal spokes.
type keepout struct {
	shape geom.Shape
	d     float64
	bb    geom.Rect
	off   geom.Shape // shape grown by d, computed on demand
}

// padRot is the angle a pad's or SMD's axes are turned by on the board,
// in degrees.
func padRot(owner, ref any) float64 {
	e, ok := owner.(*eagle.Element)
	if !ok {
		return 0
	}
	var pr eagle.Rotation
	switch p := ref.(type) {
	case *eagle.Pad:
		pr = p.Rot
	case *eagle.Smd:
		pr = p.Rot
	default:
		return 0
	}
	// A mirrored part turns the other way (MR330 parts:
	// spokes at 30 degrees).
	a := e.Rot.Angle + pr.Angle
	if e.Rot.Mirror != pr.Mirror {
		a = -a
	}
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	return a
}

func rankOf(p *eagle.Polygon) int {
	if p.Rank == 0 {
		return 1
	}
	return p.Rank
}

// outline converts a polygon's vertices (with curved edges) to a contour.
func outline(p *eagle.Polygon) geom.Contour {
	vs := p.Vertexes
	if len(vs) > 2 && vs[0].X == vs[len(vs)-1].X && vs[0].Y == vs[len(vs)-1].Y {
		vs = vs[:len(vs)-1]
	}
	pts := make([]geom.Pt, len(vs))
	curves := make([]float64, len(vs))
	for i, v := range vs {
		pts[i] = geom.Pt{X: v.X.MM(), Y: v.Y.MM()}
		curves[i] = v.Curve
	}
	return geom.PolygonOutline(pts, curves).CCW()
}

// classClearances returns the clearance between two net classes.
func classClearances(b *eagle.Board) func(a, c int) float64 {
	return func(a, c int) float64 { return rules.ClassClearance(b, a, c) }
}

// thermalSpokes returns the four spokes connecting a pad or via across its
// isolation gap to the surrounding copper, keeping only spokes that reach
// copper and land where the polygon's pen reaches (pen): those that land
// inside the polygon's outline (inner), which join a piece of it on their
// own, those along the outline (edge), which carry a join, and those whose
// center line only meets a corner of the pen's area (centers; graze),
// which join nothing.
func thermalSpokes(o object, gap, w, tw float64, copper, centers, pen, inner *poly.Boxed, keep []*keepout) (join, edge, graze geom.Shape) {
	c := o.center
	// Spokes turn with the pad (parts at any angle):
	// measure the pad in its own axes.
	rot := math.Mod(o.rot, 90)
	ux := geom.Pt{X: 1}
	b := o.shape.Bounds()
	if rot != 0 {
		ux = geom.Pt{X: math.Cos(rot * math.Pi / 180), Y: math.Sin(rot * math.Pi / 180)}
		uy := geom.Pt{X: -ux.Y, Y: ux.X}
		b = geom.Rect{Min: geom.Pt{X: math.Inf(1), Y: math.Inf(1)}, Max: geom.Pt{X: math.Inf(-1), Y: math.Inf(-1)}}
		for _, ct := range o.shape {
			for _, q := range ct {
				q = q.Sub(c)
				l := geom.Pt{X: q.Dot(ux), Y: q.Dot(uy)}.Add(c)
				b.Min.X, b.Min.Y = math.Min(b.Min.X, l.X), math.Min(b.Min.Y, l.Y)
				b.Max.X, b.Max.Y = math.Max(b.Max.X, l.X), math.Max(b.Max.Y, l.Y)
			}
		}
	}
	for _, a := range []geom.Pt{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
		d := geom.Pt{X: a.X*ux.X - a.Y*ux.Y, Y: a.X*ux.Y + a.Y*ux.X}
		// Spokes run from the pad center across the gap from the pad's
		// edge on their side (a long pad's side spokes are short), are
		// clipped by other signals' clearance zones, and exist where
		// their part beyond the gap reaches the poured copper (two pads'
		// spokes meet at a sliver of copper between them; a spoke cut
		// short by another signal's clearance has no part beyond the gap). Its
		// end must be where the polygon's pen can draw: a spoke that only grazes
		// copper the pen fills from beside it (a pad below the polygon's edge, an
		// island reached obliquely by a spoke no wider than the pen) is not
		// drawn, and an island only it joined is an orphan.
		var half float64
		switch {
		case a.X > 0:
			half = b.Max.X - c.X
		case a.X < 0:
			half = c.X - b.Min.X
		case a.Y > 0:
			half = b.Max.Y - c.Y
		default:
			half = c.Y - b.Min.Y
		}
		reach := half + gap + w
		stroke := geom.Shape{geom.FlatStroke(c, c.Add(d.Scale(reach)), tw)}
		sb := stroke.Bounds()
		var near geom.Shape
		for _, k := range keep {
			if k.bb.Overlaps(sb) {
				if k.off == nil {
					k.off = poly.Offset(k.shape, k.d+2*poly.ArcTolerance)
				}
				near = append(near, k.off...)
			}
		}
		spoke := poly.Difference(stroke, near)
		// The piece that leaves the pad, if its end reaches copper.
		root := c.Add(d.Scale(math.Max(half-w/4, 0)))
		end := geom.Shape{geom.FlatStroke(c.Add(d.Scale(half+gap)), c.Add(d.Scale(reach)), tw)}
		// The pen's center, w/2 beyond the gap, within (tw-w)/2 less
		// spokeSide of the spoke's center line (on it, for a spoke as
		// wide as the pen), must be one the polygon's pen reaches, as in
		// Eagle's Gerbers.
		land := c.Add(d.Scale(half + gap + w/2))
		side := geom.Pt{X: -d.Y, Y: d.X}.Scale(math.Max((tw-w)/2-spokeSide, 0) + 1e-4)
		ls := geom.Shape{geom.FlatStroke(land.Sub(side), land.Add(side), 1e-3)}
		if !pen.Overlaps(ls) {
			continue
		}
		in, on := inner.Overlaps(ls), true
		if tw-w < 1e-6 {
			// A spoke as wide as the pen joins where its center line runs
			// on into the pen's area, not where it only meets a corner of
			// it on the gap (seen at a pad by a slanted edge: the spoke is
			// drawn, the piece beyond the edge is an orphan), however
			// thin the area (slivers between round
			// pads 2.54 apart).
			on = centers.Overlaps(geom.Shape{geom.FlatStroke(land, land.Add(d.Scale(spokeLanding)), 1e-4)})
		}
		for _, isl := range poly.Islands(spoke) {
			is := isl.Shape()
			if poly.Contains(is, root) && copper.Overlaps(poly.Intersection(is, end)) {
				switch {
				case !on:
					graze = append(graze, is...)
				case in:
					join = append(join, is...)
				default:
					edge = append(edge, is...)
				}
			}
		}
	}
	return join, edge, graze
}

// hatch replaces a solid area by a border of width w plus a grid of lines
// of width w at the given spacing.
func hatch(copper geom.Shape, w, spacing float64) geom.Shape {
	if len(copper) == 0 || spacing <= 0 {
		return copper
	}
	inner := poly.Offset(copper, -w)
	border := poly.Difference(copper, inner)
	bb := copper.Bounds()
	var grid geom.Shape
	x0 := math.Floor(bb.Min.X/spacing) * spacing
	for x := x0; x <= bb.Max.X; x += spacing {
		grid = append(grid, geom.RectShape(x-w/2, bb.Min.Y, x+w/2, bb.Max.Y))
	}
	y0 := math.Floor(bb.Min.Y/spacing) * spacing
	for y := y0; y <= bb.Max.Y; y += spacing {
		grid = append(grid, geom.RectShape(bb.Min.X, y-w/2, bb.Max.X, y+w/2))
	}
	return poly.Union(border, poly.Intersection(copper, grid))
}

// Apply replaces the outline items of poured polygons in the scene with
// their copper.
func Apply(sc *scene.Scene, b *eagle.Board, res []Result) {
	poured := map[*eagle.Polygon]bool{}
	for _, r := range res {
		poured[r.Polygon] = true
	}
	items := sc.Items[:0]
	for _, it := range sc.Items {
		if p, ok := it.Ref.(*eagle.Polygon); ok && poured[p] {
			continue
		}
		items = append(items, it)
	}
	sc.Items = items
	for _, r := range res {
		if len(r.Copper) == 0 {
			continue
		}
		sc.Items = append(sc.Items, scene.Item{Layer: r.Layer, Shape: r.Copper, Ref: r.Polygon, Owner: r.Signal})
	}
	scene.RecomputeAirwires(b, sc)
}

// offsetAll grows each obstacle by its clearance plus extra and returns
// the grown shapes together, those of no clearance of their own (the
// zones) with sharp corners if sharp. Obstacles are offset one by one, in
// parallel: that is much faster than offsetting their union.
func offsetAll(groups map[float64][]geom.Shape, extra float64, sharp bool) geom.Shape {
	type job struct {
		s     geom.Shape
		d     float64
		sharp bool
	}
	// In order of clearance: map order changes from run to run, and the
	// clipper's result with the order of its input (copper differing in
	// the last bit, Gerbers not reproducible).
	ds := make([]float64, 0, len(groups))
	for d := range groups {
		ds = append(ds, d)
	}
	sort.Float64s(ds)
	var jobs []job
	for _, d := range ds {
		for _, s := range groups[d] {
			jobs = append(jobs, job{s, d + extra, sharp && d == 0})
		}
	}
	out := make([]geom.Shape, len(jobs))
	var wg sync.WaitGroup
	next := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				if jobs[i].sharp {
					out[i] = poly.OffsetMiter(jobs[i].s, jobs[i].d, 1.2)
				} else {
					out[i] = poly.Offset(jobs[i].s, jobs[i].d)
				}
			}
		}()
	}
	for i := range jobs {
		next <- i
	}
	close(next)
	wg.Wait()
	var cut geom.Shape
	for _, s := range out {
		cut = append(cut, s...)
	}
	return cut
}

// eagleZone returns an obstacle grown by the clearance c as Eagle grows it
// for a polygon of width w: a circle (a round
// via or pad) becomes the polygon about it, its sides (zoneSides) on the
// grown circle and one facing along x; a straight wire is the hull of two
// such polygons about its ends, turned to the wire; other shapes are grown
// with mitred corners, squared off where sharper than an octagon's.
func eagleZone(o object, c, w float64) geom.Shape {
	if wi, ok := o.ref.(*eagle.Wire); ok && o.kind == "wire" && wi.Curve == 0 {
		p1, p2 := geom.Pt{X: wi.X1.MM(), Y: wi.Y1.MM()}, geom.Pt{X: wi.X2.MM(), Y: wi.Y2.MM()}
		r := wi.Width.MM()/2 + c
		return zoneHull(p1, p2, r, wireSides(r+w/2))
	}
	if len(o.shape) == 1 && len(o.shape[0]) > 16 {
		if r, ok := circleRadius(o.shape[0], o.center); ok {
			n := zoneSides(r + c + w/2)
			rv := (r + c) / math.Cos(math.Pi/float64(n))
			ct := make(geom.Contour, n)
			for k := range ct {
				a := math.Pi/float64(n) + float64(k)*2*math.Pi/float64(n)
				ct[k] = o.center.Add(geom.Pt{X: math.Cos(a), Y: math.Sin(a)}.Scale(rv))
			}
			return geom.Shape{ct}
		}
		// A long pad is grown as a wire is.
		if p1, p2, r, ok := stadium(o.shape[0]); ok {
			return zoneHull(p1, p2, r+c, zoneSides(r+c+w/2))
		}
	}
	if c <= 0 {
		return o.shape
	}
	return poly.OffsetMiter(o.shape, c, 1.2)
}

// zoneHull is the clearance zone of a stroke from p1 to p2 with round
// ends of radius r: the hull of two halves of an n-sided polygon about
// its ends, turned to the stroke, its sides on the circles.
func zoneHull(p1, p2 geom.Pt, r float64, n int) geom.Shape {
	th := math.Atan2(p2.Y-p1.Y, p2.X-p1.X)
	rv := r / math.Cos(math.Pi/float64(n))
	var ct geom.Contour
	for k := -n / 4; k < n/4; k++ {
		a := th + math.Pi/float64(n) + float64(k)*2*math.Pi/float64(n)
		ct = append(ct, p2.Add(geom.Pt{X: math.Cos(a), Y: math.Sin(a)}.Scale(rv)))
	}
	for k := n / 4; k < 3*n/4; k++ {
		a := th + math.Pi/float64(n) + float64(k)*2*math.Pi/float64(n)
		ct = append(ct, p1.Add(geom.Pt{X: math.Cos(a), Y: math.Sin(a)}.Scale(rv)))
	}
	return geom.Shape{ct}
}

// stadium reports whether a contour is a stroke with round ends (a long
// pad), and its ends and radius.
func stadium(ct geom.Contour) (p1, p2 geom.Pt, r float64, ok bool) {
	// Its straight sides are its longest edges, along the stroke.
	var u, a geom.Pt
	long := 0.0
	for i := range ct {
		if d := ct[(i+1)%len(ct)].Sub(ct[i]); d.Len() > long {
			long, u, a = d.Len(), d.Norm(), ct[i]
		}
	}
	if long == 0 {
		return p1, p2, 0, false
	}
	v := u.Perp()
	ulo, uhi, vlo, vhi := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, p := range ct {
		ulo, uhi = math.Min(ulo, p.Dot(u)), math.Max(uhi, p.Dot(u))
		vlo, vhi = math.Min(vlo, p.Dot(v)), math.Max(vhi, p.Dot(v))
	}
	r = (vhi - vlo) / 2
	if uhi-ulo < 2*r+0.01 {
		return p1, p2, 0, false
	}
	// The ends' centers are across from the straight sides' ends.
	vm := v.Scale((vlo + vhi) / 2)
	p1 = u.Scale(a.Dot(u)).Add(vm)
	p2 = p1.Add(u.Scale(long))
	for _, p := range ct {
		if d := geom.SegmentDist(p, p1, p2); math.Abs(d-r) > 0.005 {
			return p1, p2, 0, false
		}
	}
	return p1, p2, r, true
}

// holeZone is a hole's clearance, a polygon as a via's (a
// mounting hole's).
func holeZone(h geom.Contour, c, w float64) geom.Shape {
	var ctr geom.Pt
	for _, p := range h {
		ctr = ctr.Add(p)
	}
	ctr = ctr.Scale(1 / float64(len(h)))
	r, ok := circleRadius(h, ctr)
	if !ok || len(h) <= 16 {
		return poly.Offset(geom.Shape{h}, c)
	}
	n := zoneSides(r + c + w/2)
	rv := (r + c) / math.Cos(math.Pi/float64(n))
	ct := make(geom.Contour, n)
	for k := range ct {
		a := math.Pi/float64(n) + float64(k)*2*math.Pi/float64(n)
		ct[k] = ctr.Add(geom.Pt{X: math.Cos(a), Y: math.Sin(a)}.Scale(rv))
	}
	return geom.Shape{ct}
}

// wireSides is the number of sides of the polygon about a wire's ends
// whose pen center runs rp from the wire's line: an octagon up to about
// 0.6 mm (0.254 tracks, a corner at 1/cos 22.5 on the
// bisector of a 45-degree bend), zoneSides' from 0.61 (1.016
// tracks).
func wireSides(rp float64) int {
	if rp < 0.597 {
		return 8
	}
	return zoneSides(rp)
}

// zoneSides is the number of sides of the polygon Eagle cuts around a
// round obstacle whose clearance edge the polygon's pen center follows at
// radius rp: 16, or 24 beyond about 2.53 mm (Eagle's Gerbers: 16 sides up
// to 2.515, 24 from 2.553 to 4.394).
func zoneSides(rp float64) int {
	if rp > 2.53 {
		return 24
	}
	return 16
}

// circleRadius reports whether a contour is a circle about c, and its
// radius.
func circleRadius(ct geom.Contour, c geom.Pt) (float64, bool) {
	lo, hi := math.Inf(1), 0.0
	for _, p := range ct {
		d := p.Sub(c).Len()
		lo, hi = math.Min(lo, d), math.Max(hi, d)
	}
	return hi, hi-lo < 0.005
}
