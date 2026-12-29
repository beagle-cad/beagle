package autoroute

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/poly"
	"beagle/internal/pour"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// forbidden is the zone owner for copper no signal may come near
// (outline, holes, restrict areas, copper of no signal).
const forbidden int32 = -2

// restricted owns the track zones of restrict areas (tRestrict,
// bRestrict): like forbidden, but told apart from the board's edge and
// holes (stubClear).
const restricted int32 = -3

// drilled owns the track zones round holes: like forbidden, but a stub
// into a pad beside a part's own mounting hole is fine (a USB
// socket's pins; stubClear).
const drilled int32 = -4

// edge owns the track zones along the board's outline (stubClear: copper
// of no signal, which forbidden also owns, doesn't count).
const edge int32 = -5

// wclass is the routing geometry shared by the signals of one net class:
// the clearance zones their track centerlines and vias must stay out of.
type wclass struct {
	number            int
	width, drill, dia float64
	fixed             []*zones      // copper that was there before (see rasterTrack)
	route             []*zones      // tracks and vias the router laid
	vfixed, vroute    *zones        // via centers
	exact             []*shapeIndex // per routed layer: fixed track zones as polygons
}

// term is a piece of a signal's copper that existed before routing: a
// contact, a wire or a via.
type term struct {
	sig     *signal
	index   int
	parent  int // static union of touching terminals (index into sig.terms)
	pad     bool
	through bool // a pad or via with copper on every layer
	at      geom.Pt
	shape   geom.Shape
	ends    []geom.Pt // wire ends
	layer   int       // a wire's copper layer (0: not a wire)
	smd     int       // an SMD contact's layer (1 or 16; 0: not an SMD)
}

// anchor is where a route ending in a cell meets a terminal (a contact's
// origin, a wire's end, a via's center): a stub runs from the cell to it.
type anchor struct {
	t    *term
	at   geom.Pt
	stub bool
}

// signal is a signal to route.
type signal struct {
	id     int32 // index+1, the zones' owner
	src    *eagle.Signal
	class  *wclass
	terms  []*term
	tcover []map[int]anchor // per routed layer: cells in terminal copper
	// inner: per routed layer, cells deep enough in one of the signal's
	// pads that a track centred there stays within its copper
	// (Strategy.PadInside).
	inner []map[int]bool
	// The pieces of the signal (see comps), valid while compsOK.
	tcomp   []int
	rcomp   map[*route]int
	compsOK bool
	routes  []*route         // laid routes
	rcover  []map[int]*route // per routed layer: route centerline cells
}

func (s *signal) termRoot(i int) int {
	for s.terms[i].parent != i {
		s.terms[i].parent = s.terms[s.terms[i].parent].parent
		i = s.terms[i].parent
	}
	return i
}

// connection is an airwire to route: two terminals of a signal.
type connection struct {
	sig    *signal
	a, b   *term
	length float64
}

// layerDir is a preferred direction: '-', '|', '/', '\\' or '*'.
type layerDir byte

// setup builds the routing problem for a board.
func (r *router) setup() {
	b := r.board
	sc := scene.Board(r.file.Eagle, scene.BoardOptions{})
	r.scene = sc
	r.layerIdx = map[int]int{}
	for _, l := range copperLayers(r.rules) {
		d := r.params.Get("Default", "PrefDir."+strconv.Itoa(l))
		if d == "0" || d == "" {
			continue
		}
		r.layerIdx[l] = len(r.layers)
		r.layers = append(r.layers, l)
		r.prefRaw = append(r.prefRaw, d)
	}
	r.resolveDirections()
	planes := r.pourPlanes(b, sc)
	area := geom.EmptyRect()
	for i := range sc.Items {
		if it := &sc.Items[i]; it.Layer == 20 {
			// Holes draw on Dimension too but are no outline: a board
			// whose only Dimension items are its mounting holes
			// is routed over the whole drawing, as Eagle does.
			if _, hole := it.Ref.(*eagle.Hole); hole {
				continue
			}
			area = area.Union(it.Shape.Bounds())
		}
	}
	if area.Empty() {
		area = sc.Bounds
	}
	step := r.chooseGrid()
	if r.strat.GridMM > 0 {
		step = r.strat.GridMM
	}
	if r.strat.TopRouter {
		step = r.topRouterGrid()
		if r.strat.TopHalf {
			step *= 2
		}
	}
	if r.strat.GridDiv > 1 {
		step /= float64(r.strat.GridDiv)
	}
	if r.strat.GridMul > 1 {
		step *= float64(r.strat.GridMul)
	}
	r.g = grid{step: step}
	r.g.origin = geom.Pt{X: math.Floor(area.Min.X/step) * step, Y: math.Floor(area.Min.Y/step) * step}
	r.g.nx = int(math.Ceil((area.Max.X-r.g.origin.X)/step)) + 1
	r.g.ny = int(math.Ceil((area.Max.Y-r.g.origin.Y)/step)) + 1
	r.mg = grid{origin: r.g.origin.Add(geom.Pt{X: step / 2, Y: step / 2}), step: step, nx: r.g.nx, ny: r.g.ny}
	if r.gate != nil {
		classes := 1
		if b.Classes != nil {
			classes = max(1, len(b.Classes.Classes))
		}
		w := memEstimate(r.g.cells(), len(r.layers), classes)
		if !r.gate.acquire(w, r.stop) {
			return // called off while waiting
		}
		r.held = w
	}
	r.mdDrill = r.rules.Get("mdDrill").MM()
	r.vdrill = make([]uint16, r.g.cells())
	r.vdrillFixed = make([]uint16, r.g.cells())
	n := r.g.cells()
	for range r.layers {
		r.nearPad = append(r.nearPad, make([]bool, n))
		r.nearSmd = append(r.nearSmd, make([]bool, n))
		r.padAlong = append(r.padAlong, make([]bool, n))
		if r.strat.PadExitFree {
			r.padOf = append(r.padOf, make([]int32, n))
		}
		r.inPoly = append(r.inPoly, make([]bool, n))
	}

	// Signals with their net classes.
	bySig := map[*eagle.Signal]*signal{}
	contactSig := map[[2]string]*signal{}
	for _, s := range b.Signals.Signals {
		sg := &signal{id: int32(len(r.signals) + 1), src: s, class: r.classFor(s.Class)}
		sg.tcover = make([]map[int]anchor, len(r.layers))
		sg.rcover = make([]map[int]*route, len(r.layers))
		sg.inner = make([]map[int]bool, len(r.layers))
		for i := range sg.tcover {
			sg.tcover[i], sg.rcover[i] = map[int]anchor{}, map[int]*route{}
			sg.inner[i] = map[int]bool{}
		}
		r.signals = append(r.signals, sg)
		bySig[s] = sg
		if r.strat.TopNarrow && r.topRouter() {
			r.classFor(0) // the TopRouter pass's class (Strategy.TopNarrow)
		}
		for _, it := range s.Items {
			if c, ok := it.(*eagle.Contactref); ok {
				contactSig[[2]string{c.Element, c.Pad}] = sg
			}
		}
	}
	mdDim := r.rules.Get("mdCopperDimension").MM()
	// The board outline and holes keep all copper away.
	r.markOutside()
	for i := range sc.Items {
		it := &sc.Items[i]
		if it.Layer != 20 || it.Kind == scene.Label {
			continue
		}
		d := mdDim
		if w, ok := it.Ref.(*eagle.Wire); ok && w.Curve == 0 {
			// A zero-width outline line is stroked 0.001 mm wide to give
			// it an area: take that half width off, so that a clearance
			// met exactly is met (Eagle runs tracks under
			// a header with 0.508 mm of copper to the edge, mdCopperDimension
			// 20 mil, on a grid line).
			d -= 0.0005
		}
		owner := edge
		if _, isHole := it.Ref.(*eagle.Hole); isHole {
			owner = drilled
		} else if _, inPackage := it.Owner.(*eagle.Element); inPackage {
			owner = drilled // a part's own slots and outline (a USB socket's)
		}
		r.addForbidden(outlineShape(it), d, owner)
	}
	for _, d := range sc.Drills {
		if _, isVia := d.Ref.(*eagle.Via); isVia {
			continue
		}
		hole := geom.Shape{geom.Disc(d.At, d.Dia/2)}
		for _, c := range r.classes {
			r.g.raster(grow(hole, r.rules.Get("mdDrill").MM()+c.drill/2), func(i int) { c.vfixed.add(i, forbidden) })
		}
		if _, isHole := d.Ref.(*eagle.Hole); isHole {
			r.addForbidden(hole, mdDim, drilled)
		}
	}
	// Copper: obstacles for other signals, terminals for their own.
	for i := range sc.Items {
		it := &sc.Items[i]
		restrict := it.Layer >= 41 && it.Layer <= 43 // restrict areas count whatever their kind
		if (it.Unpoured && !restrict) || it.Kind == scene.Drill || it.Kind == scene.Label || len(it.Shape) == 0 {
			continue
		}
		switch it.Layer {
		case 41, 42:
			l := 1
			if it.Layer == 42 {
				l = 16
			}
			if li, ok := r.layerIdx[l]; ok {
				r.recordTopo(topoObs{li: li, shape: it.Shape, owner: restricted})
				for _, c := range r.classes {
					r.addFixedTrack(c, li, grow(it.Shape, c.width/2), restricted)
				}
			}
			// Through vias have copper on the outer layers, too.
			for _, c := range r.classes {
				r.g.raster(grow(it.Shape, c.dia/2), func(i int) { c.vfixed.add(i, forbidden) })
			}
			continue
		case 43:
			for _, c := range r.classes {
				r.g.raster(grow(it.Shape, c.dia/2), func(i int) { c.vfixed.add(i, forbidden) })
			}
			continue
		}
		var owner *signal
		kind := "wire"
		var layers []int
		switch ref := it.Ref.(type) {
		case *eagle.Polygon:
			el, ok := it.Owner.(*eagle.Element)
			if !ok || it.Layer < 1 || it.Layer > 16 {
				continue // signal polygons are poured around the tracks afterwards
			}
			// A package's copper polygon is solid copper (as a USB-C
			// socket's shield slots round small pads): other signals keep
			// their clearance from it, as Eagle's tracks do; it belongs to
			// the signal of a contact it covers.
			for k := range sc.Contacts {
				c := &sc.Contacts[k]
				if c.Element == el.Name && poly.Contains(it.Shape, c.At) {
					owner = contactSig[[2]string{c.Element, c.Pad}]
					break
				}
			}
			layers = []int{it.Layer}
		case *eagle.Pad:
			if it.Layer != 17 {
				continue
			}
			kind = "pad"
			if el, ok := it.Owner.(*eagle.Element); ok {
				owner = contactSig[[2]string{el.Name, ref.Name}]
			}
			layers = sideLayers(it.Side)
		case *eagle.Via:
			if it.Layer != 18 {
				continue
			}
			kind = "via"
			owner = bySig[sigOf(it.Owner)]
			layers = sideLayers(it.Side)
		case *eagle.Smd:
			if it.Layer != 1 && it.Layer != 16 {
				continue
			}
			kind = "smd"
			if el, ok := it.Owner.(*eagle.Element); ok {
				owner = contactSig[[2]string{el.Name, ref.Name}]
			}
			layers = []int{it.Layer}
		default:
			if it.Layer < 1 || it.Layer > 16 {
				continue
			}
			owner = bySig[sigOf(it.Owner)]
			layers = []int{it.Layer}
		}
		viaDone := false // the via zone is the same for every unrouted layer
		for _, l := range layers {
			if li, ok := r.layerIdx[l]; ok {
				r.addObstacle(li, it.Shape, it.Prim, owner, kind)
			} else if !viaDone {
				r.addViaObstacle(it.Shape, owner, kind)
				viaDone = true
			}
		}
	}
	// Terminals: contacts, then the signals' own wires and vias. Contacts
	// go in the order of each signal's contactrefs, not of the parts:
	// reordering a board's <element> items doesn't change Eagle's result
	// (tools/arperturb.py), but the order of a signal's pads breaks ties.
	contacts := map[[2]string][]int{}
	for i := range sc.Contacts {
		c := &sc.Contacts[i]
		k := [2]string{c.Element, c.Pad}
		if contactSig[k] != nil {
			contacts[k] = append(contacts[k], i)
		}
	}
	var order []int
	for _, s := range r.signals {
		for _, it := range s.src.Items {
			if c, ok := it.(*eagle.Contactref); ok {
				k := [2]string{c.Element, c.Pad}
				order = append(order, contacts[k]...)
				delete(contacts, k)
			}
		}
	}
	for _, i := range order {
		c := &sc.Contacts[i]
		s := contactSig[[2]string{c.Element, c.Pad}]
		t := s.addTerm(c.At, c.Shape, true)
		t.through = c.Through
		var ls []int
		if c.Through {
			ls = r.layers
		} else if c.Top {
			ls = []int{1}
			t.smd = 1
		} else if c.Bottom {
			ls = []int{16}
			t.smd = 16
		}
		for _, l := range ls {
			if li, ok := r.layerIdx[l]; ok {
				r.coverTerm(s, li, t)
			}
		}
	}
	for _, s := range r.signals {
		for _, it := range s.src.Items {
			switch o := it.(type) {
			case *eagle.Wire:
				li, ok := r.layerIdx[o.Layer]
				if !ok {
					continue
				}
				a, c := geom.Pt{X: o.X1.MM(), Y: o.Y1.MM()}, geom.Pt{X: o.X2.MM(), Y: o.Y2.MM()}
				t := s.addTerm(a, geom.Wire(a, c, o.Width.MM(), o.Curve, o.Cap == "flat"), false)
				t.ends = []geom.Pt{a, c}
				t.layer = o.Layer
				r.coverTerm(s, li, t)
			case *eagle.Via:
				at := geom.Pt{X: o.X.MM(), Y: o.Y.MM()}
				dia := r.rules.ViaDiameter(o.Drill.MM(), o.Diameter.MM(), false)
				t := s.addTerm(at, geom.Shape{geom.Disc(at, dia/2)}, false)
				r.g.capsule(at, at, o.Drill.MM()/2+r.mdDrill+r.maxDrill/2, func(i int) { r.vdrill[i]++; r.vdrillFixed[i]++ })
				t.ends = []geom.Pt{at}
				for li := range r.layers {
					r.coverTerm(s, li, t)
				}
			}
		}
	}
	r.joinByPlanes(planes)
	// Polygons cost (cfPolygon) to cross.
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			p, ok := it.(*eagle.Polygon)
			if !ok || len(p.Vertexes) < 3 {
				continue
			}
			li, ok := r.layerIdx[p.Layer]
			if !ok {
				continue
			}
			var pts []geom.Pt
			var curves []float64
			for _, v := range p.Vertexes {
				pts = append(pts, geom.Pt{X: v.X.MM(), Y: v.Y.MM()})
				curves = append(curves, v.Curve)
			}
			r.g.raster(geom.Shape{geom.PolygonOutline(pts, curves)}, func(i int) { r.inPoly[li][i] = true })
		}
	}
	// The airwires are the connections to route.
	for _, a := range scene.Airwires(b, sc) {
		s := bySig[a.Signal]
		if s == nil {
			continue
		}
		if a.A.Dist(a.B) < 1e-6 {
			// Zero length, but two pieces all the same: a two-sided edge
			// connector's top and bottom contacts (two fingers back
			// to back, both GND), or a top and a bottom wire
			// ending at one point (RIPUP took their via).
			// Eagle routes them.
			if ta, tb := r.splitAt(s, a.A); ta != nil {
				r.conns = append(r.conns, &connection{sig: s, a: ta, b: tb})
				continue
			}
			r.trivial++
			continue
		}
		ta, tb := r.termAt(s, a.A), r.termAt(s, a.B)
		if ta == nil || tb == nil || ta == tb {
			continue
		}
		r.conns = append(r.conns, &connection{sig: s, a: ta, b: tb, length: a.A.Dist(a.B)})
	}
	r.stats.Connections = len(r.conns) + r.trivial
}

func sigOf(o any) *eagle.Signal {
	s, _ := o.(*eagle.Signal)
	return s
}

// sideLayers returns the copper layers of one side of a pad or via.
func sideLayers(s scene.Side) []int {
	switch s {
	case scene.TopSide:
		return []int{1}
	case scene.BottomSide:
		return []int{16}
	}
	return []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
}

// outlineShape is the area of a Dimension item; lines are taken as their
// path (zero width wires have no area).
func outlineShape(it *scene.Item) geom.Shape {
	if poly.Area(it.Shape) > 1e-6 {
		return it.Shape
	}
	var s geom.Shape
	for _, c := range it.Shape {
		s = append(s, geom.StrokePolyline(append(append([]geom.Pt{}, c...), c[0]), 0.001)...)
	}
	return s
}

func (s *signal) addTerm(at geom.Pt, shape geom.Shape, pad bool) *term {
	t := &term{sig: s, index: len(s.terms), parent: len(s.terms), pad: pad, at: at, shape: shape}
	s.terms = append(s.terms, t)
	return t
}

// coverTerm records the cells where a route can end in a terminal's
// copper on a layer; terminals sharing a cell are joined. A terminal too
// small to hold a cell gets its nearest cell, with a stub.
func (r *router) coverTerm(s *signal, li int, t *term) {
	cov := s.tcover[li]
	found := false
	if t.pad && r.strat.PadInside {
		r.g.raster(poly.Offset(t.shape, -s.class.width/2-1e-4), func(i int) { s.inner[li][i] = true })
	}
	if t.pad && r.padOf != nil {
		r.g.raster(t.shape, func(i int) {
			switch r.padOf[li][i] {
			case 0:
				r.padOf[li][i] = s.id
			case s.id:
			default:
				r.padOf[li][i] = -1
			}
		})
	}
	r.g.raster(t.shape, func(i int) {
		found = true
		if a, ok := cov[i]; ok {
			// Overlapping pads aren't connected (Eagle routes between them);
			// wires and vias touching are.
			if touches(a.t, t) {
				s.terms[s.termRoot(a.t.index)].parent = s.termRoot(t.index)
			}
			if a.t.pad && t.pad && r.strat.PadOverlapNearest {
				// Two pads sharing copper split it by their centres, so
				// that each keeps its own (a castellated module pin's
				// smd covers its hole's centre; otherwise the one listed
				// first takes it all).
				if p := r.g.pt(i); p.Dist(t.at) >= p.Dist(a.t.at) {
					return
				}
			} else if a.t.pad || !t.pad {
				return
			}
		}
		at := r.g.pt(i)
		stub := false
		if len(t.ends) > 0 {
			// Routes meet wires and vias at their ends.
			best := t.ends[0]
			for _, e := range t.ends[1:] {
				if e.Dist(at) < best.Dist(at) {
					best = e
				}
			}
			at, stub = best, !best.Eq(at, 1e-6)
		} else if t.pad {
			// Wires end at a contact's origin (elsewhere in the pad Eagle
			// takes them for stubs).
			at, stub = t.at, !t.at.Eq(at, 1e-6)
		}
		cov[i] = anchor{t: t, at: at, stub: stub}
	})
	if len(t.ends) == 2 {
		// Only cells near the ends of wires (tees need the wire split).
		for i, a := range cov {
			if a.t == t && a.at.Dist(r.g.pt(i)) > r.g.step*1.5 {
				delete(cov, i)
			}
		}
		for _, e := range t.ends {
			i := r.g.nearest(e)
			if _, ok := cov[i]; !ok {
				cov[i] = anchor{t: t, at: e, stub: !r.g.pt(i).Eq(e, 1e-6)}
			}
		}
		found = true
	}
	if !found {
		i := r.g.nearest(t.at)
		if a, ok := cov[i]; ok {
			if touches(a.t, t) {
				s.terms[s.termRoot(a.t.index)].parent = s.termRoot(t.index)
			}
		} else {
			cov[i] = anchor{t: t, at: t.at, stub: true}
		}
	}
}

// splitAt finds two terminals of a signal at a point that aren't joined
// (on different layers).
func (r *router) splitAt(s *signal, p geom.Pt) (*term, *term) {
	var first *term
	for _, t := range s.terms {
		at := t.at.Dist(p) < 1e-6
		for _, e := range t.ends {
			at = at || e.Dist(p) < 1e-6
		}
		if !at {
			continue
		}
		if first == nil {
			first = t
		} else if s.termRoot(t.index) != s.termRoot(first.index) {
			return first, t
		}
	}
	return nil, nil
}

// touches tells whether two terminals sharing a cell are connected, as
// Eagle's ratsnest (scene.Airwires) takes them: a wire at its ends only,
// where they meet another wire's or a via's end or lie in a contact's
// copper (a bottom wire running past a part's pads isn't joined to them:
// taken as joined, its open junction with a top wire would never be
// routed); overlapping pads not at all.
func touches(a, b *term) bool {
	if a.pad && b.pad {
		return false
	}
	if a.layer == 0 && b.layer == 0 {
		return true // a via and a pad or via
	}
	if a.layer == 0 {
		a, b = b, a
	}
	// a is a wire.
	for _, e := range a.ends {
		if b.pad && poly.Contains(b.shape, e) {
			return true
		}
		if b.at.Dist(e) < 1e-6 {
			return true
		}
		for _, f := range b.ends {
			if f.Dist(e) < 1e-6 {
				return true
			}
		}
	}
	return false
}

// termAt finds the terminal of a signal at an airwire end.
func (r *router) termAt(s *signal, p geom.Pt) *term {
	var best *term
	bd := math.Inf(1)
	for _, t := range s.terms {
		d := t.at.Dist(p)
		for _, e := range t.ends {
			d = math.Min(d, e.Dist(p))
		}
		if d < bd {
			best, bd = t, d
		}
	}
	return best
}

// copperLayers lists the copper layers of the layer setup.
func copperLayers(r *rules.Rules) []int {
	seen := map[int]bool{}
	var out []int
	for _, m := range regexp.MustCompile(`\d+`).FindAllString(string(r.Get("layerSetup")), -1) {
		n, _ := strconv.Atoi(m)
		if n >= 1 && n <= 16 && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		out = []int{1, 16}
	}
	sort.Ints(out)
	return out
}

// classFor returns the routing class of a net class: wire width and via
// drill from the class, at least the design rules' minimum.
func (r *router) classFor(number int) *wclass {
	for _, c := range r.classes {
		if c.number == number {
			return c
		}
	}
	width := r.rules.Get("msWidth").MM()
	drill := r.rules.Get("msDrill").MM()
	if r.board.Classes != nil {
		for _, c := range r.board.Classes.Classes {
			if c.Number == number {
				width = math.Max(width, c.Width.MM())
				drill = math.Max(drill, c.Drill.MM())
			}
		}
	}
	c := &wclass{number: number, width: width, drill: drill, dia: r.rules.ViaDiameter(drill, 0, false)}
	r.maxDrill = math.Max(r.maxDrill, drill)
	n := r.g.cells()
	// Zones for each routed layer, then for the midpoints of diagonal
	// steps on each layer.
	for range 2 * len(r.layers) {
		c.fixed = append(c.fixed, newZones(n, false))
		c.route = append(c.route, newZones(n, true))
	}
	c.vfixed, c.vroute = newZones(n, false), newZones(n, true)
	r.classes = append(r.classes, c)
	return c
}

// gap returns the clearance between copper of class c and copper of a
// kind ("wire", "pad", "smd", "via") belonging to another signal, for a
// track ("wire") or a via ("via") of c.
func (r *router) gap(c *wclass, mine, kind string, other int) float64 {
	pair := map[[2]string]string{
		{"wire", "wire"}: "mdWireWire", {"wire", "pad"}: "mdWirePad", {"wire", "smd"}: "mdWirePad", {"wire", "via"}: "mdWireVia",
		{"via", "wire"}: "mdWireVia", {"via", "pad"}: "mdPadVia", {"via", "smd"}: "mdPadVia", {"via", "via"}: "mdViaVia",
	}
	d := r.rules.Get(pair[[2]string{mine, kind}]).MM()
	if other >= 0 {
		d = math.Max(d, r.classClearance(c.number, other))
	}
	return d
}

func (r *router) classClearance(a, b int) float64 { return rules.ClassClearance(r.board, a, b) }

// addObstacle marks the cells where each class's track centerlines and
// vias would come too close to a piece of copper (pr: its scene primitive,
// or nil).
func (r *router) addObstacle(li int, s geom.Shape, pr *scene.Prim, owner *signal, kind string) {
	// Copper of no signal counts as net class 0 (as in Eagle's DRC).
	id, num := forbidden, 0
	if owner != nil {
		id, num = owner.id, owner.class.number
	}
	ca, cb, rad, round := capsuleOf(s, pr, kind)
	r.recordTopo(topoObs{li: li, shape: s, isCap: round, ca: ca, cb: cb, rad: rad, owner: id, num: num, kind: kind})
	for _, c := range r.classes {
		d := r.gap(c, "wire", kind, num) + c.width/2
		if round {
			// A round, long or offset pad's polygon cuts inside its arcs by
			// up to geom.Tolerance between its vertices (seen: a track
			// 1 um too close to a header pin for Eagle's DRC, a
			// diagonal 1.5 um too close to a long pad's end); its zones are
			// the true circle's or stadium's, in the exact diagonal checks
			// too.
			r.g.capsule(ca, cb, rad+d+margin, func(i int) { c.fixed[li].add(i, id) })
			r.mg.capsule(ca, cb, rad+d+margin, func(i int) { c.fixed[len(r.layers)+li].add(i, id) })
			for len(c.exact) <= li {
				c.exact = append(c.exact, &shapeIndex{})
			}
			c.exact[li].addCapsule(ca, cb, rad+d+margin, id)
			r.g.capsule(ca, cb, rad+r.gap(c, "via", kind, num)+c.dia/2+margin, func(i int) { c.vfixed.add(i, id) })
		} else {
			r.addFixedTrack(c, li, grow(s, d), id)
			r.g.raster(grow(s, r.gap(c, "via", kind, num)+c.dia/2), func(i int) { c.vfixed.add(i, id) })
		}
		if kind == "smd" {
			// Vias keep mdSmdVia from SMDs of their own signal too (the
			// Smd rules are Eagle's Same Signals clearances; between
			// signals an SMD is a pad).
			r.g.raster(grow(s, r.rules.Get("mdSmdVia").MM()+c.dia/2), func(i int) { c.vfixed.add(i, forbidden) })
		}
	}
	switch kind {
	case "pad", "smd":
		near := r.nearPad[li]
		if kind == "smd" {
			near = r.nearSmd[li]
		}
		if d := r.pref[li]; r.strat.PadAlong > 0 && (d == '|' || d == '-') {
			// Eagle (tools/arboard.py padnear): crossing a pad's column on
			// a "|" layer is cheaper a few steps from the pad than far
			// from it; beside it costs nothing. The band in line with
			// the pad along the layer's direction gets the bonus.
			b, k := s.Bounds(), r.g.step*r.strat.PadAlong
			band := geom.RectShape(b.Min.X, b.Min.Y-k, b.Max.X, b.Max.Y+k)
			if d == '-' {
				band = geom.RectShape(b.Min.X-k, b.Min.Y, b.Max.X+k, b.Max.Y)
			}
			r.g.raster(geom.Shape{band}, func(i int) { r.padAlong[li][i] = true })
		}
		if r.strat.PadAlong > 0 {
			break
		}
		if d := r.pref[li]; r.strat.PadAcross > 0 && (d == '|' || d == '-') {
			// The manual: pads make good areas around them in the
			// preferred direction and bad areas across it. Only the band
			// beside the pad, across the layer's direction, costs.
			b, k := s.Bounds(), r.g.step*r.strat.PadAcross
			band := geom.RectShape(b.Min.X-k, b.Min.Y, b.Max.X+k, b.Max.Y)
			if (d == '-') != (r.strat.PadBand == 1) {
				band = geom.RectShape(b.Min.X, b.Min.Y-k, b.Max.X, b.Max.Y+k)
			}
			if r.strat.PadBand == 2 {
				// The corners: around the pad, but not in line with it.
				sq := geom.Shape{geom.RectShape(b.Min.X-k, b.Min.Y-k, b.Max.X+k, b.Max.Y+k)}
				h := geom.RectShape(b.Min.X-k, b.Min.Y, b.Max.X+k, b.Max.Y)
				v := geom.RectShape(b.Min.X, b.Min.Y-k, b.Max.X, b.Max.Y+k)
				in := map[int]bool{}
				r.g.raster(geom.Shape{h}, func(i int) { in[i] = true })
				r.g.raster(geom.Shape{v}, func(i int) { in[i] = true })
				r.g.raster(sq, func(i int) {
					if !in[i] {
						near[i] = true
					}
				})
				break
			}
			r.g.raster(geom.Shape{band}, func(i int) { near[i] = true })
			break
		}
		if r.strat.PadAcross > 0 && r.strat.PadAcrossAny == 0 {
			break // no direction, nothing across it
		}
		r.g.raster(poly.Offset(s, r.g.step*r.strat.PadImpact), func(i int) { near[i] = true })
	}
}

// capsuleOf gives a piece of copper as a segment and a radius where it is
// one: a disc (its centre twice), a long or offset pad.
func capsuleOf(s geom.Shape, pr *scene.Prim, kind string) (a, b geom.Pt, rad float64, ok bool) {
	if kind == "pad" && pr != nil && (pr.Kind == "long" || pr.Kind == "offset") {
		half := (pr.W - pr.H) / 2
		a, b = geom.Pt{X: -half}, geom.Pt{X: half}
		if pr.Kind == "offset" {
			a, b = geom.Pt{}, geom.Pt{X: 2 * half}
		}
		return pr.Xf.Apply(a), pr.Xf.Apply(b), pr.H / 2, true
	}
	at, rad, ok := discOf(s)
	return at, at, rad, ok
}

// discOf tells whether a shape is a polygon of a circle (geom.Disc: a
// dozen or more vertices all at one distance from their centre; octagons
// and rounded rectangles are not) and gives the circle.
func discOf(s geom.Shape) (geom.Pt, float64, bool) {
	if len(s) != 1 || len(s[0]) < 12 {
		return geom.Pt{}, 0, false
	}
	var c geom.Pt
	for _, p := range s[0] {
		c.X += p.X
		c.Y += p.Y
	}
	c = c.Scale(1 / float64(len(s[0])))
	rad := s[0][0].Dist(c)
	for _, p := range s[0] {
		if math.Abs(p.Dist(c)-rad) > 1e-6 {
			return geom.Pt{}, 0, false
		}
	}
	return c, rad, true
}

// addViaObstacle marks copper on a layer that isn't routed, which the
// router's through vias still meet.
func (r *router) addViaObstacle(s geom.Shape, owner *signal, kind string) {
	id, num := forbidden, 0
	if owner != nil {
		id, num = owner.id, owner.class.number
	}
	for _, c := range r.classes {
		r.g.raster(grow(s, r.gap(c, "via", kind, num)+c.dia/2), func(i int) { c.vfixed.add(i, id) })
	}
}

// addForbidden keeps all copper a distance away from a shape.
func (r *router) addForbidden(s geom.Shape, d float64, owner int32) {
	r.recordTopo(topoObs{li: -1, shape: s, owner: owner, d: d})
	for _, c := range r.classes {
		for li := range r.layers {
			r.addFixedTrack(c, li, grow(s, d+c.width/2), owner)
		}
		r.g.raster(grow(s, d+c.dia/2), func(i int) { c.vfixed.add(i, forbidden) })
	}
}

// markOutside forbids the cells outside the board outline.
func (r *router) markOutside() {
	var paths [][]geom.Pt
	for i := range r.scene.Items {
		it := &r.scene.Items[i]
		if it.Layer != 20 {
			continue
		}
		t := geom.Identity
		if el, ok := it.Owner.(*eagle.Element); ok {
			t = scene.ElementPlacement(el)
		}
		switch o := it.Ref.(type) {
		case *eagle.Wire:
			a, b := t.Apply(geom.Pt{X: o.X1.MM(), Y: o.Y1.MM()}), t.Apply(geom.Pt{X: o.X2.MM(), Y: o.Y2.MM()})
			pts := []geom.Pt{a, b}
			curve := o.Curve
			if t.Mirrored() {
				curve = -curve
			}
			if curve != 0 {
				pts = geom.ArcFromChord(a, b, curve).Points()
			}
			paths = append(paths, pts)
		case *eagle.Spline:
			paths = append(paths, scene.SplinePoints(o, t))
		case *eagle.Circle:
			// Circles on Dimension cut out round holes.
			p := geom.Disc(t.Apply(geom.Pt{X: o.X.MM(), Y: o.Y.MM()}), o.Radius.MM())
			paths = append(paths, append(append([]geom.Pt{}, p...), p[0]))
		}
	}
	outline := chain(paths)
	if len(outline) == 0 {
		return
	}
	r.outline = outline
	// Even-odd: a cell is on the board inside an odd number of contours.
	nl := len(r.layers)
	for k, g := range []*grid{&r.g, &r.mg} {
		in := make([]bool, g.cells())
		for _, c := range outline {
			g.raster(geom.Shape{c}, func(i int) { in[i] = !in[i] })
		}
		for i, ok := range in {
			if ok {
				continue
			}
			for _, c := range r.classes {
				for li := range r.layers {
					c.fixed[k*nl+li].add(i, forbidden)
				}
				if k == 0 {
					c.vfixed.add(i, forbidden)
				}
			}
		}
	}
}

// chain joins paths into closed contours.
func chain(paths [][]geom.Pt) geom.Shape {
	used := make([]bool, len(paths))
	var out geom.Shape
	for i := range paths {
		if used[i] {
			continue
		}
		used[i] = true
		c := append(geom.Contour{}, paths[i]...)
		for grown := true; grown; {
			grown = false
			end := c[len(c)-1]
			for j := range paths {
				if used[j] {
					continue
				}
				p := paths[j]
				switch {
				case p[0].Eq(end, 1e-4):
					c = append(c, p[1:]...)
				case p[len(p)-1].Eq(end, 1e-4):
					for k := len(p) - 2; k >= 0; k-- {
						c = append(c, p[k])
					}
				default:
					continue
				}
				used[j], grown = true, true
				break
			}
		}
		if len(c) >= 4 && c[0].Eq(c[len(c)-1], 1e-4) {
			out = append(out, c[:len(c)-1])
		}
	}
	return out
}

// resolveDirections turns automatic preferred directions ("a") into
// alternating vertical and horizontal ones, starting vertical on top.
func (r *router) resolveDirections() {
	r.pref = make([]layerDir, len(r.layers))
	n := 0
	for i, d := range r.prefRaw {
		switch d {
		case "a", "A":
			r.pref[i] = []layerDir{'|', '-'}[n%2]
			n++
		default:
			r.pref[i] = layerDir(d[0])
		}
	}
	// A variant sets the directions of the outer layers that are on Auto,
	// in order: the first of them takes the first direction (Eagle: on
	// singlesided, Bottom alone on Auto, variant 1 routes it |). Layers with
	// a direction of their own keep it.
	if d := r.strat.OuterDirs; len(d) == 2 {
		k := 0
		for _, l := range []int{1, 16} {
			li, ok := r.layerIdx[l]
			if !ok || (r.prefRaw[li] != "a" && r.prefRaw[li] != "A") {
				continue
			}
			r.pref[li] = layerDir(d[k])
			k++
		}
	}
}

// chooseGrid returns the routing grid of a strategy without one of its
// own: the RoutingGrid parameter, or with AutoGrid the first grid of
// Eagle's variants, 25 mil (0.5 mm when the drawing's grid unit is
// metric). Eagle's AutoGrid chooses no grid from the board: it routes the
// variants on 25 and 12.5 mil and keeps the best (Evaluation.Best), so the
// grid its .pro file reports is the kept variant's.
func (r *router) chooseGrid() float64 {
	g := r.params.Grid()
	if g <= 0 {
		g = 1.27
	}
	if r.params.Get("Default", "AutoGrid") == "0" {
		return g
	}
	if r.file != nil && r.file.Drawing != nil && r.file.Drawing.Grid != nil {
		gr := r.file.Drawing.Grid
		if u := strings.ToLower(gr.Unit.Or("")); u == "mm" || u == "mic" {
			return 0.5
		}
	}
	return 25 * 0.0254
}

// topRouterGrid is the TopRouter variant's grid: a quarter of the pitch,
// track width plus clearance, net class 0's own where wider (Eagle's .pro
// files: 10+8 mil -> 4.5 mil, 12+10 -> 5.5,
// class 0 at 10 mil clearance with 8 mil in the rules -> 5; demo2 0.3 mm
// + 8 mil -> 4.95276 mil). Eagle took half the pitch instead on some
// boards (18 mil -> 9) for reasons not found.
func (r *router) topRouterGrid() float64 {
	width := r.rules.Get("msWidth").MM()
	clear := r.rules.Get("mdWireWire").MM()
	if r.board.Classes != nil {
		for _, c := range r.board.Classes.Classes {
			if c.Number != 0 {
				continue
			}
			width = max(width, c.Width.MM())
			for _, cl := range c.Clearances {
				if cl.Class == 0 {
					clear = max(clear, cl.Value.MM())
				}
			}
		}
	}
	return (width + clear) / 4
}

// rasterTrack calls f for the zones a shape covers on a routed layer:
// the cells (track centerlines, zs[li]) and the centers of the grid
// squares (midpoints of diagonal steps, zs[len(r.layers)+li]).
func (r *router) rasterTrack(s geom.Shape, zs []*zones, li int, f func(z *zones, i int)) {
	r.g.raster(s, func(i int) { f(zs[li], i) })
	r.mg.raster(s, func(i int) { f(zs[len(r.layers)+li], i) })
}

// mid returns the index of the square center between two diagonal
// neighbor cells (in the grid of square centers).
func (r *router) mid(a, b int) int {
	ax, ay := r.g.xy(a)
	bx, by := r.g.xy(b)
	return r.g.index(min(ax, bx), min(ay, by))
}

// margin is added to every clearance zone around existing copper. A
// positive one would cover the polygons' error on round shapes (edges cut
// inside the true arcs by up to geom.Tolerance and the offsets' arc
// tolerance), but Eagle routes with clearances met EXACTLY (a 0.3556 mm
// power track 0.2032 mm from two header pins, mdWirePad 8 mil;
// tracks 0.508 mm from the board edge, mdCopperDimension
// 20 mil). The zones' offsets use a finer arc tolerance (growTol); the
// pads' own polygons are exact at their vertices (the axis directions).
// Eagle's DRC lets round copper come only 8 of its units (0.025 um) short
// (internal/drc), so the margin stays under that.
const margin = -0.00002 // a tie passes: a cell centre on a zone's edge counts as inside it

// growTol is the arc tolerance of the clearance zones' offsets.
const growTol = 0.0002

// grow is the area within d (plus the margin) of a shape.
func grow(s geom.Shape, d float64) geom.Shape { return poly.OffsetTol(s, d+margin, growTol) }

// pourPlanes pours the signal polygons on inner layers (the ground and
// power planes of 4-layer boards) into the scene: the pads and vias they
// reach are connected already, as Eagle counts them ("predefined"), so
// their airwires and the router leave them alone. Tracks may still run on
// those layers (the planes are poured around them). Pours on the outer
// layers stay unpoured: they are added after routing.
func (r *router) pourPlanes(b *eagle.Board, sc *scene.Scene) []pour.Result {
	// Only the inner polygons are poured (on a copy of the signals): the
	// outer ones are not used, and pouring large ones takes seconds.
	nb := *b
	nb.Signals = eagle.NewSignals()
	orig := map[*eagle.Signal]*eagle.Signal{}
	inner := false
	if b.Signals != nil {
		for _, s := range b.Signals.Signals {
			c := new(eagle.Signal)
			*c = *s
			c.Items = nil
			for _, it := range s.Items {
				if p, ok := it.(*eagle.Polygon); ok {
					if p.Layer < 2 || p.Layer > 15 {
						continue
					}
					inner = true
				}
				c.Items = append(c.Items, it)
			}
			orig[c] = s
			nb.Signals.Signals = append(nb.Signals.Signals, c)
		}
	}
	if !inner {
		return nil
	}
	var planes []pour.Result
	for _, res := range pour.Board(&nb, sc, r.rules) {
		if res.Layer >= 2 && res.Layer <= 15 && res.Signal != nil {
			res.Signal = orig[res.Signal]
			planes = append(planes, res)
		}
	}
	if len(planes) > 0 {
		pour.Apply(sc, b, planes)
	}
	return planes
}

// joinByPlanes joins the terminals that a poured plane connects: through
// pads and vias inside the same island.
func (r *router) joinByPlanes(planes []pour.Result) {
	bySig := map[*eagle.Signal]*signal{}
	for _, s := range r.signals {
		bySig[s.src] = s
	}
	for _, res := range planes {
		s := bySig[res.Signal]
		if s == nil {
			continue
		}
		for _, isl := range poly.Islands(res.Copper) {
			is := isl.Shape()
			first := -1
			for _, t := range s.terms {
				via := !t.pad && len(t.ends) == 1
				if !(t.through || via) || !poly.Contains(is, t.at) {
					continue
				}
				if first < 0 {
					first = s.termRoot(t.index)
				} else {
					s.terms[s.termRoot(t.index)].parent = first
				}
			}
		}
	}
}
