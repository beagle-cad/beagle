// Package drc implements the design rule check of boards: clearance and
// overlap between signals, wire width, drill size and distance, distance
// to the board outline, restrict and keepout areas, text fonts, wire stubs
// and remaining airwires, with Eagle's error codes and descriptions.
package drc

import (
	"fmt"
	"hash/fnv"
	"math"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/poly"
	"beagle/internal/pour"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

var debug = os.Getenv("BEAGLE_DRC_DEBUG") != ""

// Error codes as Eagle numbers them.
const (
	CodeDrillSize     = 1
	CodeDrillDistance = 2
	CodeWidth         = 3
	CodeDimension     = 4
	CodeClearance     = 5
	CodeRestrict      = 6
	CodeKeepout       = 7
	CodeNoVectorFont  = 11
	CodeOverlap       = 19
	CodeAirwire       = 21
	CodeWireStub      = 23
)

// Error types as the ULP reports them.
const (
	TypeWarning = 1
	TypeError   = 2
	TypeAirwire = 4
)

// Error is one DRC finding.
type Error struct {
	Code   int
	Type   int
	Desc   string
	Layer  int
	At     geom.Pt // center of the error area
	Shape  geom.Shape
	Sig    string // signature for approvals: "code,layer,hash"
	Approv bool
}

// object is a piece of copper (or a drill) taking part in the checks.
type object struct {
	layer  int
	kind   byte // 'W' wire/polygon/text, 'P' pad, 'S' smd, 'V' via
	signal string
	class  int
	shape  geom.Shape
	bounds geom.Rect
	ref    any
	owner  any
	at     geom.Pt
	sprim  *scene.Prim // the scene's primitive (pads: their shape)
	edges  []edge
	// prim: the exact copper of round, long and offset pads, vias and
	// round-ended wires.
	prim             prim
	primOK, primDone bool
	egrid            map[[2]int][]int
}

// Check runs the DRC on a board file.
func Check(f *eagle.File) []Error {
	b := f.Drawing.Board
	if b == nil {
		return nil
	}
	r := rules.New()
	if b.Designrules != nil {
		r = rules.FromEagle(b.Designrules)
	}
	t0 := time.Now()
	phase := func(name string) {
		if os.Getenv("BEAGLE_DRC_TIMING") != "" {
			fmt.Fprintln(os.Stderr, "drc", name, time.Since(t0).Round(time.Millisecond))
		}
		t0 = time.Now()
	}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	phase("scene")
	pour.Apply(sc, b, pour.Board(b, sc, r))
	phase("pour")
	c := &checker{b: b, r: r, sc: sc, layers: copperLayers(string(r.Get("layerSetup")))}
	c.collect()
	phase("collect")
	c.clearance()
	phase("clearance")
	c.width()
	c.drills()
	phase("drills")
	c.dimension()
	phase("dimension")
	c.restrict()
	phase("restrict")
	c.keepout()
	c.fonts()
	c.stubs()
	phase("stubs")
	c.airwires()
	approved := map[string]bool{}
	if b.Errors != nil {
		for _, a := range b.Errors.Approveds {
			approved[a.Hash] = true
		}
	}
	for i := range c.errs {
		e := &c.errs[i]
		e.Sig = signature(e)
		e.Approv = approved[e.Sig]
	}
	sort.SliceStable(c.errs, func(i, j int) bool {
		a, b := c.errs[i], c.errs[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.At.Y != b.At.Y {
			return a.At.Y > b.At.Y
		}
		return a.At.X < b.At.X
	})
	return c.errs
}

// copperLayers lists the signal layers of a layer setup such as
// "(1*16)" or "(1*2*15*16)".
func copperLayers(setup string) []int {
	seen := map[int]bool{}
	var out []int
	for _, m := range regexp.MustCompile(`\d+`).FindAllString(setup, -1) {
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

type checker struct {
	b      *eagle.Board
	r      *rules.Rules
	sc     *scene.Scene
	layers []int
	objs   []*object
	errs   []Error
	class  map[string]int      // signal -> class
	fine   map[*object]*object // curved package polygons traced finely (fineObject)
}

func (c *checker) add(code, typ, layer int, desc string, s geom.Shape) {
	at := s.Bounds().Center()
	c.errs = append(c.errs, Error{Code: code, Type: typ, Desc: desc, Layer: layer, At: at, Shape: s})
}

// collect builds the copper objects from the scene.
func (c *checker) collect() {
	c.class = map[string]int{}
	contact := map[[2]string]string{}
	if c.b.Signals != nil {
		for _, s := range c.b.Signals.Signals {
			c.class[s.Name] = s.Class
			for _, it := range s.Items {
				if cr, ok := it.(*eagle.Contactref); ok {
					contact[[2]string{cr.Element, cr.Pad}] = s.Name
				}
			}
		}
	}
	inner := []int{}
	for _, l := range c.layers {
		if l != 1 && l != 16 {
			inner = append(inner, l)
		}
	}
	origin := map[contactKey]geom.Pt{}
	for _, ct := range c.sc.Contacts {
		origin[contactKey{ct.Element, ct.Ref}] = ct.At
	}
	unique := 0
	ownSignal := func() string {
		unique++
		return fmt.Sprintf("\x00%d", unique)
	}
	for i := range c.sc.Items {
		it := &c.sc.Items[i]
		if it.Kind == scene.Drill || it.Kind == scene.Hairline || it.Unpoured || len(it.Shape) == 0 {
			continue
		}
		var layers []int
		kind := byte('W')
		sig := ""
		switch ref := it.Ref.(type) {
		case *eagle.Pad:
			if it.Layer != 17 {
				continue
			}
			kind = 'P'
			if el, ok := it.Owner.(*eagle.Element); ok {
				sig = contact[[2]string{el.Name, ref.Name}]
			}
			switch it.Side {
			case scene.TopSide:
				layers = []int{1}
			case scene.BottomSide:
				layers = []int{16}
			default:
				layers = inner
			}
		case *eagle.Via:
			if it.Layer != 18 {
				continue
			}
			kind = 'V'
			if s, ok := it.Owner.(*eagle.Signal); ok {
				sig = s.Name
			}
			switch it.Side {
			case scene.TopSide:
				layers = []int{1}
			case scene.BottomSide:
				layers = []int{16}
			default:
				layers = inner
			}
		case *eagle.Smd:
			if it.Layer != 1 && it.Layer != 16 {
				continue
			}
			kind = 'S'
			if el, ok := it.Owner.(*eagle.Element); ok {
				sig = contact[[2]string{el.Name, ref.Name}]
			}
			layers = []int{it.Layer}
		default:
			if it.Layer < 1 || it.Layer > 16 {
				continue
			}
			if s, ok := it.Owner.(*eagle.Signal); ok {
				sig = s.Name
			}
			layers = []int{it.Layer}
		}
		if sig == "" {
			sig = ownSignal()
		}
		at := it.At
		if el, ok := it.Owner.(*eagle.Element); ok && (kind == 'P' || kind == 'S') {
			at = origin[contactKey{el.Name, it.Ref}]
		}
		for _, l := range layers {
			c.objs = append(c.objs, &object{layer: l, kind: kind, signal: sig, class: c.class[sig],
				shape: it.Shape, bounds: it.Shape.Bounds(), ref: it.Ref, owner: it.Owner, at: at, sprim: it.Prim})
		}
	}
	c.inheritSignals()
}

// inheritSignals gives package copper that touches a pad of its element
// (directly or through other package copper) the pad's signal, as Eagle
// does. Copper touching pads of several signals (a net tie) belongs to
// each: a net tie part, a 0.127 mm wire between two pads, is two
// Width errors, an Overlap with each pad and one of the wire with itself.
func (c *checker) inheritSignals() {
	byOwner := map[*eagle.Element][]*object{}
	var owners []*eagle.Element
	for _, o := range c.objs {
		if el, ok := o.owner.(*eagle.Element); ok {
			if byOwner[el] == nil {
				owners = append(owners, el)
			}
			byOwner[el] = append(byOwner[el], o)
		}
	}
	touch := func(a, b *object) bool {
		if a.layer != b.layer || !a.bounds.Overlaps(b.bounds) {
			return false
		}
		_, overlap := shapeDist(a, b, 0)
		return overlap
	}
	for _, el := range owners {
		objs := byOwner[el]
		// The package copper without a signal, in groups that touch.
		var wires []*object
		for _, o := range objs {
			if o.kind == 'W' && strings.HasPrefix(o.signal, "\x00") {
				wires = append(wires, o)
			}
		}
		group := make([]int, len(wires))
		for i := range group {
			group[i] = i
		}
		find := func(i int) int {
			for group[i] != i {
				group[i] = group[group[i]]
				i = group[i]
			}
			return i
		}
		for i := range wires {
			for j := i + 1; j < len(wires); j++ {
				if touch(wires[i], wires[j]) {
					group[find(i)] = find(j)
				}
			}
		}
		// The pads (of a signal) each group touches, one per signal.
		pads := map[int][]*object{}
		for i, w := range wires {
			for _, p := range objs {
				if strings.HasPrefix(p.signal, "\x00") || !touch(w, p) {
					continue
				}
				g := find(i)
				if !slices.ContainsFunc(pads[g], func(q *object) bool { return q.signal == p.signal }) {
					pads[g] = append(pads[g], p)
				}
			}
		}
		for i, w := range wires {
			ps := pads[find(i)]
			if len(ps) == 0 {
				continue
			}
			w.signal, w.class = ps[0].signal, ps[0].class
			for _, p := range ps[1:] {
				cp := *w
				cp.signal, cp.class = p.signal, p.class
				c.objs = append(c.objs, &cp)
			}
		}
	}
}

// required returns the clearance between two objects and whether a net
// class (and which) asks for more than the design rules.
func (c *checker) required(a, b *object) (float64, string) {
	ka, kb := a.kind, b.kind
	if a.signal != b.signal {
		// The Smd rules are for copper of one signal (Eagle's dialog:
		// Same Signals); between signals an SMD is a pad (Eagle reports a
		// via 0.21 mm from another signal's SMD under mdPadVia 12 mil,
		// mdSmdVia 8 mil).
		if ka == 'S' {
			ka = 'P'
		}
		if kb == 'S' {
			kb = 'P'
		}
	}
	pair := string(sortedKinds(ka, kb))
	name := map[string]string{
		"WW": "mdWireWire", "PW": "mdWirePad", "SW": "mdWirePad", "VW": "mdWireVia",
		"PP": "mdPadPad", "PV": "mdPadVia", "VV": "mdViaVia",
		"PS": "mdSmdPad", "SV": "mdSmdVia", "SS": "mdSmdSmd",
	}[pair]
	req := c.r.Get(name).MM()
	if a.signal == b.signal {
		// Same Signals rules have no net class part (a class-1
		// GND via 0.29 mm from a jumper's GND pad, class clearance 0.3048,
		// mdSmdVia 8 mil, passes Eagle's DRC).
		return req, ""
	}
	cls, desc := c.classClearance(a.class, b.class)
	if cls > req {
		return cls, desc
	}
	return req, ""
}

func sortedKinds(a, b byte) []byte {
	order := map[byte]int{'P': 0, 'S': 1, 'V': 2, 'W': 3}
	if order[a] > order[b] {
		a, b = b, a
	}
	return []byte{a, b}
}

// classClearance is the clearance between two net classes (see
// rules.ClassClearance) and the description naming the class it comes
// from.
func (c *checker) classClearance(a, b int) (float64, string) {
	v := rules.ClassClearance(c.b, a, b)
	if v == 0 {
		return 0, ""
	}
	for _, cl := range c.b.Classes.Classes {
		if cl.Number != a && cl.Number != b {
			continue
		}
		for _, x := range cl.Clearances {
			if (x.Class == a || x.Class == b) && x.Value.MM() == v {
				return v, fmt.Sprintf("Clearance - Net Class: %d %s", cl.Number, cl.Name)
			}
		}
	}
	return v, ""
}

// clearance checks copper of different signals on each layer.
func (c *checker) clearance() {
	byLayer := map[int][]*object{}
	for _, o := range c.objs {
		byLayer[o.layer] = append(byLayer[o.layer], o)
	}
	maxReq := 0.0
	for _, n := range []string{"mdWireWire", "mdWirePad", "mdWireVia", "mdPadPad", "mdPadVia", "mdViaVia", "mdSmdPad", "mdSmdVia", "mdSmdSmd"} {
		maxReq = math.Max(maxReq, c.r.Get(n).MM())
	}
	if c.b.Classes != nil {
		for _, cl := range c.b.Classes.Classes {
			for _, x := range cl.Clearances {
				maxReq = math.Max(maxReq, x.Value.MM())
			}
		}
	}
	// A through via in an SMD is an overlap (only blind and buried vias
	// may sit in SMDs).
	throughVia := func(o *object) bool {
		v, ok := o.ref.(*eagle.Via)
		return ok && (v.Extent == "1-16" || v.Extent == "16-1")
	}
	for _, l := range c.layers {
		objs := byLayer[l]
		grid := newGrid(objs, maxReq)
		for i, a := range objs {
			for _, j := range grid.near(a.bounds.Inflate(maxReq)) {
				if j <= i {
					continue
				}
				b := objs[j]
				// Vias keep their distance from SMDs of their own signal too.
				smdVia := a.signal == b.signal && string(sortedKinds(a.kind, b.kind)) == "SV"
				// Contacts of different elements mustn't overlap, even on the
				// same signal, when one is an SMD (through-hole pads of one
				// signal may overlap).
				contacts := a.signal == b.signal && isContact(a) && isContact(b) && a.owner != b.owner &&
					(a.kind == 'S' || b.kind == 'S')
				if (a.signal == b.signal && !smdVia && !contacts) || sameElementCopper(a, b) {
					continue
				}
				req, desc := c.required(a, b)
				if !a.bounds.Inflate(req).Overlaps(b.bounds) {
					continue
				}
				// Measured a little beyond req: shapeDist gives its limit
				// for anything further, and with a required distance of 0
				// that would read as coinciding outlines (a via 0.14 mm
				// from a ball of its own signal, an Overlap at no
				// position).
				lim := math.Max(req, 1e-3)
				d, overlap := shapeDist(a, b, lim)
				tol := pairTolerance(a, b)
				if !overlap && d >= req-tol && d < req+0.003 {
					// A near-tie: measure curved package polygons exactly.
					if fa, fb := c.fineObject(a), c.fineObject(b); fa != a || fb != b {
						d, overlap = shapeDist(fa, fb, lim)
					}
				}
				overlap = overlap || d < 1e-9 // coinciding outlines
				// Contacts of one signal keep the Same Signals distances
				// (mdSmdPad, mdSmdSmd): a GND SMD
				// 0.185 mm from a GND test point, mdSmdPad 8 mil.
				if !overlap && d >= req-tol {
					continue
				}
				// Work on the copper near the violation only (poured polygons
				// are large).
				region := intersectRect(a.bounds.Inflate(req), b.bounds.Inflate(req))
				sa, sb := clipTo(a, region), clipTo(b, region)
				if overlap {
					if smdVia && !throughVia(a) && !throughVia(b) {
						continue // blind and buried vias may sit in SMDs
					}
					// The area is where both, grown by half the distance,
					// meet, as for a clearance (a 45-degree
					// wire across a wider one, the error's edges 0.1524 mm
					// out from both, mdWireWire 12 mil).
					ov := poly.Intersection(poly.Offset(sa, req/2), poly.Offset(sb, req/2))
					if len(ov) == 0 {
						ov = poly.Intersection(poly.Offset(sa, req/2+1e-3), poly.Offset(sb, req/2+1e-3))
					}
					c.add(CodeOverlap, TypeError, l, "Overlap", ov)
					continue
				}
				if debug {
					fmt.Fprintf(os.Stderr, "clr L%d d=%.4f req=%.4f %c %q %T %v | %c %q %T %v\n", l, d, req, a.kind, a.signal, a.ref, a.bounds, b.kind, b.signal, b.ref, b.bounds)
				}
				zone := poly.Intersection(poly.Offset(sa, req/2), poly.Offset(sb, req/2))
				if len(zone) == 0 {
					// Measured exactly, the copper is closer than its
					// polygons (round pads, wire ends: up to geom.Tolerance).
					zone = poly.Intersection(poly.Offset(sa, req/2+geom.Tolerance), poly.Offset(sb, req/2+geom.Tolerance))
				}
				if desc == "" {
					desc = "Clearance"
				}
				c.add(CodeClearance, TypeError, l, desc, zone)
			}
		}
	}
}

// width checks wires against the minimum width (or their class's width).
func (c *checker) width() {
	min := c.r.Get("msWidth").MM()
	classWidth := map[int]float64{}
	if c.b.Classes != nil {
		for _, cl := range c.b.Classes.Classes {
			classWidth[cl.Number] = cl.Width.MM()
		}
	}
	for _, o := range c.objs {
		if sm, ok := o.ref.(*eagle.Smd); ok && o.kind == 'S' {
			// An SMD narrower than the minimum width is a Width error,
			// the whole pad (0.3048 mm SMDs, msWidth 14 mil).
			if math.Min(sm.Dx.MM(), sm.Dy.MM()) < min-1e-9 {
				c.add(CodeWidth, TypeError, o.layer, "Width", o.shape)
			}
			continue
		}
		if o.kind != 'W' {
			continue
		}
		// Signal wires and package wires and circles (Eagle checks
		// package copper too).
		var width float64
		switch x := o.ref.(type) {
		case *eagle.Wire:
			if _, sig := o.owner.(*eagle.Signal); !sig {
				if _, el := o.owner.(*eagle.Element); !el {
					continue
				}
			}
			width = x.Width.MM()
		case *eagle.Circle:
			if x.Width == 0 {
				continue
			}
			width = x.Width.MM()
		default:
			continue
		}
		need := math.Max(min, classWidth[o.class])
		if width < need-1e-9 {
			c.add(CodeWidth, TypeError, o.layer, "Width", o.shape)
		}
	}
	// Vector texts on signal layers: their stroke is a wire too.
	for i := range c.sc.Items {
		it := &c.sc.Items[i]
		if it.Layer < 1 || it.Layer > 16 || len(it.Shape) == 0 {
			continue
		}
		var size float64
		var ratio int
		font := ""
		switch t := it.Ref.(type) {
		case *eagle.Text:
			size, ratio, font = t.Size.MM(), t.Ratio, t.Font
		case *eagle.Attribute:
			size, ratio, font = t.Size.V.MM(), t.Ratio.Or(8), t.Font.Or("proportional")
		default:
			continue
		}
		if font == "vector" && size*float64(ratio)/100 < min-1e-9 {
			c.add(CodeWidth, TypeError, it.Layer, "Width", geom.Shape{rectContour(it.Shape.Bounds())})
		}
	}
}

// drill is a drilled hole for the drill checks.
type drill struct {
	at  geom.Pt
	dia float64
}

// drills checks drill sizes and the distance between drills.
func (c *checker) drills() {
	minDrill := c.r.Get("msDrill").MM()
	minDist := c.r.Get("mdDrill").MM()
	var ds []drill
	for _, d := range c.sc.Drills {
		ds = append(ds, drill{d.At, d.Dia})
		if d.Dia < minDrill-1e-9 {
			// Eagle reports drill sizes on the Dimension layer (a pad's
			// too small drill, a test point's).
			c.add(CodeDrillSize, TypeError, 20, "Drill Size", geom.Shape{geom.Disc(d.At, d.Dia/2)})
		}
	}
	for i := range ds {
		for j := i + 1; j < len(ds); j++ {
			gap := ds[i].at.Dist(ds[j].at) - (ds[i].dia+ds[j].dia)/2
			if gap < minDist-1e-9 {
				zone := poly.Intersection(geom.Shape{geom.Disc(ds[i].at, ds[i].dia/2+minDist/2)},
					geom.Shape{geom.Disc(ds[j].at, ds[j].dia/2+minDist/2)})
				// Eagle reports drill distances on the Dimension layer, two
				// pads' drills too (two parts, alternative
				// footprints with their drills on one spot).
				c.add(CodeDrillDistance, TypeError, 20, "Drill Distance", zone)
			}
		}
	}
}

// outline returns the board outline objects: layer 20 shapes and holes.
func (c *checker) outline() []outlineObj {
	var out []outlineObj
	for i := range c.sc.Items {
		it := &c.sc.Items[i]
		if it.Layer == 20 && len(it.Shape) > 0 {
			ol := outlineObj{shape: it.Shape, owner: it.Owner}
			if it.Kind == scene.Hairline {
				ol.shape, ol.line = hairlineShape(it.Shape), it.Shape
			} else if path := packageHairline(it); path != nil {
				// A package's zero-width outline wire is stroked 0.001 mm
				// wide in the scene; the distance is to the line itself
				// (tracks 20 mil from such an outline,
				// mdCopperDimension 20 mil, which Eagle passes).
				ol.shape, ol.line = hairlineShape(geom.Shape{path}), geom.Shape{path}
			}
			out = append(out, ol)
		}
	}
	return out
}

// packageHairline returns the path of a zero-width wire of a package, or
// nil.
func packageHairline(it *scene.Item) geom.Contour {
	w, ok := it.Ref.(*eagle.Wire)
	el, isEl := it.Owner.(*eagle.Element)
	if !ok || !isEl || w.Width != 0 {
		return nil
	}
	t := scene.ElementPlacement(el)
	a, b := t.Apply(geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}), t.Apply(geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()})
	curve := w.Curve
	if t.Mirrored() {
		curve = -curve
	}
	if curve != 0 {
		return geom.ArcFromChord(a, b, curve).Points()
	}
	return geom.Contour{a, b}
}

// outlineObj is a board outline shape and the element it belongs to.
type outlineObj struct {
	shape geom.Shape
	owner any
	line  geom.Shape // the hairline's path, if it is one
}

// grow returns the outline object grown by d.
func (o outlineObj) grow(d float64) geom.Shape {
	if o.line == nil {
		return poly.Offset(o.shape, d)
	}
	var out geom.Shape
	for _, ct := range o.line {
		for i := 0; i+1 < len(ct); i++ {
			out = append(out, geom.Capsule(ct[i], ct[i+1], 2*d))
		}
	}
	return out
}

// hairlineShape turns a hairline contour into a thin filled shape.
func hairlineShape(s geom.Shape) geom.Shape {
	var out geom.Shape
	for _, ct := range s {
		for i := 0; i+1 < len(ct); i++ {
			out = append(out, geom.Capsule(ct[i], ct[i+1], 1e-6))
		}
	}
	return out
}

// dimension checks the distance of copper to the board outline.
func (c *checker) dimension() {
	md := c.r.Get("mdCopperDimension").MM()
	if md <= 0 {
		return
	}
	outs := c.outline()
	oobjs := make([]*object, len(outs))
	for i, ol := range outs {
		oobjs[i] = &object{shape: ol.shape, bounds: ol.shape.Bounds()}
	}
	for _, o := range c.objs {
		if _, isPoly := o.ref.(*eagle.Polygon); isPoly {
			continue // polygons keep their distance when poured
		}
		gb := o.bounds.Inflate(md)
		for k, ol := range outs {
			s := ol.shape
			if o.kind == 'W' && ol.owner != nil && ol.owner == o.owner {
				continue // package copper vs its own outline lines (pads are checked)
			}
			if !gb.Overlaps(s.Bounds()) {
				continue
			}
			if d, _ := shapeDist(o, oobjs[k], md); d < md-1e-6 {
				c.add(CodeDimension, TypeError, o.layer, "Dimension", poly.Intersection(poly.Offset(o.shape, md/2), ol.grow(md/2)))
			}
		}
	}
}

// layerShapes returns the scene shapes on a layer, by owner.
func (c *checker) layerShapes(layer int) []*scene.Item {
	var out []*scene.Item
	for i := range c.sc.Items {
		if c.sc.Items[i].Layer == layer && len(c.sc.Items[i].Shape) > 0 {
			out = append(out, &c.sc.Items[i])
		}
	}
	return out
}

// restrict checks copper in restricted areas: top copper in tRestrict,
// bottom copper in bRestrict, vias in vRestrict. Areas of an element's
// own package do not restrict its copper.
func (c *checker) restrict() {
	if c.r.Get("checkRestrict").Int() == 0 {
		return
	}
	areas := map[int][]*scene.Item{1: c.layerShapes(41), 16: c.layerShapes(42)}
	vAreas := c.layerShapes(43)
	for _, o := range c.objs {
		if _, isPoly := o.ref.(*eagle.Polygon); isPoly {
			continue
		}
		list := areas[o.layer]
		if o.kind == 'V' {
			list = append(append([]*scene.Item{}, list...), vAreas...)
		}
		for _, a := range list {
			if a.Owner != nil && a.Owner == o.owner {
				continue
			}
			if !a.Shape.Bounds().Overlaps(o.bounds) {
				continue
			}
			if z := poly.Intersection(o.shape, a.Shape); poly.Area(z) > 1e-9 {
				c.add(CodeRestrict, TypeError, o.layer, "Restrict", z)
			}
		}
	}
}

// keepout checks overlapping keepout areas of different elements.
func (c *checker) keepout() {
	for _, l := range []int{39, 40} {
		items := c.layerShapes(l)
		for i, a := range items {
			for _, b := range items[i+1:] {
				if a.Owner == b.Owner || a.Owner == nil || b.Owner == nil {
					continue
				}
				if !a.Shape.Bounds().Overlaps(b.Shape.Bounds()) {
					continue
				}
				if z := poly.Intersection(a.Shape, b.Shape); poly.Area(z) > 1e-9 {
					c.add(CodeKeepout, TypeError, l, "Keepout", z)
				}
			}
		}
	}
}

// fonts checks that texts on signal layers use the vector font.
func (c *checker) fonts() {
	if c.r.Get("checkFont").Int() == 0 {
		return
	}
	for i := range c.sc.Items {
		it := &c.sc.Items[i]
		if it.Layer < 1 || it.Layer > 16 || len(it.Shape) == 0 {
			continue
		}
		font := ""
		switch t := it.Ref.(type) {
		case *eagle.Text:
			font = t.Font
		case *eagle.Attribute:
			font = t.Font.Or("proportional")
		default:
			continue
		}
		if font != "vector" {
			c.add(CodeNoVectorFont, TypeError, it.Layer, "No Vector Font", geom.Shape{rectContour(it.Shape.Bounds())})
		}
	}
}

func rectContour(r geom.Rect) geom.Contour {
	return geom.Contour{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}}
}

// How far below a required distance copper may come before Eagle reports
// it: between round shapes (round pads, vias, wires) 8 of its units pass
// and 9 are an error; where one is an SMD or a square, octagon, long or
// offset pad, about 360 units (1.125 um) pass, whatever its size. One
// 0.001 mm for all would hide real errors (a wire 0.6 um too close to a
// round pad).
const (
	tolerance     = 8.5 * unit
	polyTolerance = 360 * unit
)

// pairTolerance is the tolerance for two pieces of copper: the round
// shapes' where both are, else the polygons'.
func pairTolerance(a, b *object) float64 {
	if a.round() && b.round() {
		return tolerance
	}
	return polyTolerance
}

// round tells whether an object's copper is a round shape for Eagle's
// tolerance: a disc or a round-ended wire (long and offset pads, measured
// exactly too, take the polygons' tolerance).
func (o *object) round() bool {
	if _, ok := o.primOf(); !ok {
		return false
	}
	return o.kind != 'P' || o.sprim == nil || o.sprim.Kind == "disc"
}

// unit is Eagle's internal resolution in mm.
const unit = 1.0 / 320000

// stubs reports wire stubs: signal wires with one end connected and the
// other dangling. An end is connected where it meets another wire's end
// (airwires included), a contact's origin or a polygon without thermals
// that covers its cap; Eagle doesn't count an end that merely lies in a
// pad or on other copper.
func (c *checker) stubs() {
	if c.r.Get("checkWireStubs").Int() == 0 {
		return
	}
	byLayer := map[int][]*object{}
	for _, o := range c.objs {
		byLayer[o.layer] = append(byLayer[o.layer], o)
	}
	grids := map[int]*grid{}
	for l, objs := range byLayer {
		grids[l] = newGrid(objs, 0)
	}
	type end struct {
		signal string
		at     geom.Pt
	}
	airEnds := map[end]bool{}
	// A signal not routed through (an airwire in it) gets no Wire Stub
	// warnings from Eagle.
	unrouted := map[string]bool{}
	if c.b.Signals != nil {
		for _, s := range c.b.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
					airEnds[end{s.Name, pt(w.X1, w.Y1)}] = true
					airEnds[end{s.Name, pt(w.X2, w.Y2)}] = true
					unrouted[s.Name] = true
				}
			}
		}
	}
	// A wire end is connected where another wire of its signal ends, or at
	// a pad's, SMD's or via's centre. A loose end inside a pad, a wider
	// wire or a polygon is a stub all the same.
	connected := func(w *object, p geom.Pt) bool {
		if airEnds[end{w.signal, p}] {
			return true
		}
		objs := byLayer[w.layer]
		for _, j := range grids[w.layer].near(geom.EmptyRect().Extend(p)) {
			o := objs[j]
			if o == w || o.ref == w.ref || o.signal != w.signal || !o.bounds.Contains(p) {
				continue
			}
			switch x := o.ref.(type) {
			case *eagle.Wire:
				if pt(x.X1, x.Y1).Dist(p) < unit || pt(x.X2, x.Y2).Dist(p) < unit {
					return true
				}
			case *eagle.Pad, *eagle.Smd, *eagle.Via:
				if o.at.Dist(p) < unit {
					return true
				}
			}
		}
		return false
	}
	for _, o := range c.objs {
		w, ok := o.ref.(*eagle.Wire)
		if !ok || w.Layer < 1 || w.Layer > 16 {
			continue
		}
		if s, ok := o.owner.(*eagle.Signal); !ok || unrouted[s.Name] {
			continue
		}
		a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
		if connected(o, a) != connected(o, b) {
			c.add(CodeWireStub, TypeWarning, w.Layer, "Wire Stub", geom.Shape{geom.Capsule(a, b, math.Max(w.Width.MM(), 0.01))})
		}
	}
}

// airwires reports each remaining airwire.
func (c *checker) airwires() {
	if c.b.Signals == nil {
		return
	}
	for _, s := range c.b.Signals.Signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
				a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
				c.add(CodeAirwire, TypeAirwire, 19, "Airwire", geom.Shape{geom.Contour{a, b}})
			}
		}
	}
}

func pt(x, y eagle.Coord) geom.Pt { return geom.Pt{X: x.MM(), Y: y.MM()} }

// signature identifies an error for approvals: code, layer and a hash of
// its position and area (Beagle's own hash).
func signature(e *Error) string {
	h := fnv.New64a()
	r := e.Shape.Bounds()
	fmt.Fprintf(h, "%d/%d/%.4f/%.4f/%.4f/%.4f", e.Code, e.Layer, r.Min.X, r.Min.Y, r.Max.X, r.Max.Y)
	return fmt.Sprintf("%d,%d,%016x", e.Code, e.Layer, h.Sum64())
}

// The spatial grid.

type grid struct {
	cell  float64
	cells map[[2]int][]int
}

func newGrid(objs []*object, pad float64) *grid {
	g := &grid{cell: 2, cells: map[[2]int][]int{}}
	for i, o := range objs {
		b := o.bounds.Inflate(pad)
		for x := int(math.Floor(b.Min.X / g.cell)); x <= int(math.Floor(b.Max.X/g.cell)); x++ {
			for y := int(math.Floor(b.Min.Y / g.cell)); y <= int(math.Floor(b.Max.Y/g.cell)); y++ {
				g.cells[[2]int{x, y}] = append(g.cells[[2]int{x, y}], i)
			}
		}
	}
	return g
}

func (g *grid) near(b geom.Rect) []int {
	seen := map[int]bool{}
	var out []int
	for x := int(math.Floor(b.Min.X / g.cell)); x <= int(math.Floor(b.Max.X/g.cell)); x++ {
		for y := int(math.Floor(b.Min.Y / g.cell)); y <= int(math.Floor(b.Max.Y/g.cell)); y++ {
			for _, i := range g.cells[[2]int{x, y}] {
				if !seen[i] {
					seen[i] = true
					out = append(out, i)
				}
			}
		}
	}
	sort.Ints(out)
	return out
}

// Summary counts errors by description.
func Summary(errs []Error) string {
	m := map[string]int{}
	for _, e := range errs {
		m[e.Desc]++
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%d %s; ", m[k], k)
	}
	return b.String()
}

// sameElementCopper reports whether two objects belong to the same element
// and one of them is package copper that is not a pad: Eagle doesn't check
// a package's own copper against itself.
func sameElementCopper(a, b *object) bool {
	el, ok := a.owner.(*eagle.Element)
	if !ok || b.owner != a.owner || el == nil {
		return false
	}
	// Package copper of a signal (inheritSignals) is checked like the
	// signal's copper (a net tie's wire against the other pad).
	free := func(o *object) bool { return o.kind == 'W' && strings.HasPrefix(o.signal, "\x00") }
	return free(a) || free(b)
}

// contactKey identifies a pad of an element (packages share their pads).
type contactKey struct {
	element string
	ref     any
}

func isContact(o *object) bool { return o.kind == 'P' || o.kind == 'S' }
