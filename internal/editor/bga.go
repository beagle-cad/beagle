package editor

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// The BGA router (AUTO BGA, FANOUT's BGA Autorouter): escape routes out of
// the ball grids of the elements with a BGA attribute.
//
// Eagle's BgaRouter (tools/parity brd-auto-bga*) leaves the outer ring of
// balls alone. A ball of the next ring goes diagonally to a channel point
// (between four balls) and from there straight out on top, ending half a
// pitch beyond the outer ring. A ball further in gets a via at its channel
// point and goes out on another layer. Only balls whose signal reaches
// another part are routed. Eagle's choice of channel depends on a search
// whose order it does not show; this follows the 4×4 case: the shortest
// way out, of equal ones the diagonals down-left, up-right, up-left,
// down-right, and across before up or down. Bigger grids route alike but
// not track for track.

// bgaSettings is a BGA attribute's value, as the BGA Settings dialog
// writes it: "(LAYERS (-16 S1))(MICROVIAS OFF)" keeps S1 off layer 16;
// the bga example's "(LAYERS (2)(15))" keeps all signals off layers 2
// and 15 (Eagle routes it on 1 and 16, and its Edit BGA dialog lists the
// layers as "1 16").
type bgaSettings struct {
	groups    []bgaGroup
	microVias bool
}

// bgaGroup is one of LAYERS' groups: layers (negative: not that one) and
// the signals they apply to (none: all).
type bgaGroup struct {
	layers []int
	sigs   []string
}

func parseBGASettings(v string) bgaSettings {
	s := bgaSettings{microVias: true}
	toks := strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(v))
	depth, section := 0, ""
	var g *bgaGroup
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch {
		case t == "(":
			depth++
			if depth == 1 && i+1 < len(toks) {
				section = strings.ToUpper(toks[i+1])
				i++
			} else if depth == 2 && section == "LAYERS" {
				g = &bgaGroup{}
			}
		case t == ")":
			if depth == 2 && g != nil {
				s.groups = append(s.groups, *g)
				g = nil
			}
			depth--
		case depth == 1 && section == "MICROVIAS":
			s.microVias = !strings.EqualFold(t, "OFF")
		case depth == 2 && g != nil:
			if n, err := strconv.Atoi(t); err == nil {
				g.layers = append(g.layers, n)
			} else {
				g.sigs = append(g.sigs, t)
			}
		}
	}
	return s
}

// allowed tells whether a signal may go out on a layer: not if a group
// for all signals names it, unless one of the signal's own adds it back;
// not if one of its own takes it away.
func (s bgaSettings) allowed(sig string, layer int) bool {
	ok := true
	for _, g := range s.groups {
		mine := false
		for _, n := range g.sigs {
			mine = mine || strings.EqualFold(n, sig)
		}
		for _, l := range g.layers {
			switch {
			case len(g.sigs) == 0 && (l == layer || l == -layer):
				ok = false
			case mine && l == -layer:
				return false
			case mine && l == layer:
				ok = true
			}
		}
	}
	return ok
}

// layersText lists the copper layers a signal may go out on, as Edit BGA
// does ("ALL" when none is excluded).
func (s bgaSettings) layersText(sig string, stack []int) string {
	var b strings.Builder
	all := true
	for _, l := range stack {
		if s.allowed(sig, l) {
			b.WriteString(strconv.Itoa(l) + " ")
		} else {
			all = false
		}
	}
	if all {
		return "ALL"
	}
	return b.String()
}

// setExcluded keeps a signal off the given layers (and only those).
func (s *bgaSettings) setExcluded(sig string, layers []int) {
	var keep []bgaGroup
	for _, g := range s.groups {
		var sigs []string
		for _, n := range g.sigs {
			if !strings.EqualFold(n, sig) {
				sigs = append(sigs, n)
			}
		}
		if len(g.sigs) > 0 && len(sigs) == 0 {
			continue
		}
		g.sigs = sigs
		keep = append(keep, g)
	}
	if len(layers) > 0 {
		g := bgaGroup{sigs: []string{sig}}
		for _, l := range layers {
			g.layers = append(g.layers, -l)
		}
		keep = append(keep, g)
	}
	s.groups = keep
}

// format writes the settings as Eagle stores them.
func (s bgaSettings) format() string {
	var b strings.Builder
	if len(s.groups) > 0 {
		b.WriteString("(LAYERS ")
		for _, g := range s.groups {
			var parts []string
			for _, l := range g.layers {
				parts = append(parts, strconv.Itoa(l))
			}
			b.WriteString("(" + strings.Join(append(parts, g.sigs...), " ") + ")")
		}
		b.WriteString(")")
	}
	if !s.microVias {
		b.WriteString("(MICROVIAS OFF)")
	}
	return b.String()
}

// BGAAttr is an element's BGA attribute (nil: none).
func BGAAttr(el *eagle.Element) *eagle.Attribute {
	for _, a := range el.Attributes {
		if strings.EqualFold(a.Name, "BGA") {
			return a
		}
	}
	return nil
}

// BGAElements are the board's elements whose package is a ball grid.
func (e *Editor) BGAElements() []*eagle.Element {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return nil
	}
	var out []*eagle.Element
	for _, el := range b.Elements.Elements {
		if pkg := e.elementPackage(el); pkg != nil && isBGA(packageSmds(pkg)) {
			out = append(out, el)
		}
	}
	return out
}

func packageSmds(pkg *eagle.Package) []*eagle.Smd {
	var out []*eagle.Smd
	for _, it := range pkg.Items {
		if s, ok := it.(*eagle.Smd); ok {
			out = append(out, s)
		}
	}
	return out
}

// bgaRoute routes the escapes of every element with a BGA attribute
// (only, if given, of the named signals).
func (e *Editor) bgaRoute(only []string) error {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return nil
	}
	want := map[string]bool{}
	for _, n := range only {
		if e.signalNamed(n) == nil {
			return fmt.Errorf("Signal not found: %s", n)
		}
		want[strings.ToUpper(n)] = true
	}
	need, routed, any := 0, 0, false
	for _, el := range b.Elements.Elements {
		a := BGAAttr(el)
		if a == nil {
			continue
		}
		any = true
		n, r := e.bgaEscape(el, parseBGASettings(a.Value.V), want)
		need, routed = need+n, routed+r
	}
	if any {
		// The airwires are worked out again, routed or not (Eagle).
		e.Change()
		e.updateAllAirwires()
	}
	pc := 100.0
	if need > 0 {
		pc = 100 * float64(routed) / float64(need)
	}
	// Eagle's status after the BGA router ("BgaRouter: 0.0% finished").
	e.msg("BgaRouter: %.1f%% finished", pc)
	return nil
}

// bgaBall is a ball of the grid, in grid units (one per pitch, from the
// lower left ball as placed).
type bgaBall struct {
	smd  *eagle.Smd
	sig  *eagle.Signal
	i, j int // column, row
	ring int
}

// bgaEscape routes one element's balls; it reports how many wanted
// routing and how many it routed.
func (e *Editor) bgaEscape(el *eagle.Element, set bgaSettings, want map[string]bool) (int, int) {
	pkg := e.elementPackage(el)
	if pkg == nil {
		return 0, 0
	}
	smds := packageSmds(pkg)
	if !isBGA(smds) {
		return 0, 0
	}
	xf := scene.ElementPlacement(el)
	world := make([]geom.Pt, len(smds))
	xs, ys := []float64{}, []float64{}
	for k, s := range smds {
		world[k] = xf.Apply(pt(s.X, s.Y))
		xs, ys = append(xs, world[k].X), append(ys, world[k].Y)
	}
	sort.Float64s(xs)
	sort.Float64s(ys)
	pitch := math.Inf(1)
	for _, v := range [][]float64{xs, ys} {
		for k := 1; k < len(v); k++ {
			if d := v[k] - v[k-1]; d > 1e-4 && d < pitch {
				pitch = d
			}
		}
	}
	if math.IsInf(pitch, 1) {
		return 0, 0
	}
	x0, y0 := xs[0], ys[0]
	nx := int(math.Round((xs[len(xs)-1]-x0)/pitch)) + 1
	ny := int(math.Round((ys[len(ys)-1]-y0)/pitch)) + 1
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	var balls []bgaBall
	for k, s := range smds {
		sig := e.signalOfContact(el.Name, s.Name)
		if sig == nil || len(want) > 0 && !want[strings.ToUpper(sig.Name)] || !e.reachesOther(sig, el.Name) {
			continue
		}
		if ct, ok := contactOf(sc, el.Name, s.Name); ok && e.padConnected(sig, ct) {
			continue
		}
		i := int(math.Round((world[k].X - x0) / pitch))
		j := int(math.Round((world[k].Y - y0) / pitch))
		ring := min(i, j, nx-1-i, ny-1-j)
		if ring == 0 {
			continue
		}
		balls = append(balls, bgaBall{s, sig, i, j, ring})
	}
	if len(balls) == 0 {
		return 0, 0
	}
	sort.SliceStable(balls, func(a, b int) bool { return balls[a].ring < balls[b].ring })

	// The half-grid points in use, in doubled grid units, per layer (0:
	// a via, on all of them).
	used := map[[3]int]bool{}
	free := func(layer, x, y int) bool { return !used[[3]int{layer, x, y}] && !used[[3]int{0, x, y}] }
	stack := e.copperStack()
	if len(stack) == 0 {
		stack = []int{1, 16}
	}
	var others []int // the layers deeper balls go out on: inner ones first
	for _, l := range stack[1:] {
		if l != 16 {
			others = append(others, l)
		}
	}
	if stack[len(stack)-1] == 16 {
		others = append(others, 16)
	}
	ext := strconv.Itoa(stack[0]) + "-" + strconv.Itoa(stack[len(stack)-1])
	rl := e.boardRules()
	toWorld := func(x2, y2 int) geom.Pt {
		return geom.Pt{X: x0 + float64(x2)/2*pitch, Y: y0 + float64(y2)/2*pitch}
	}
	// The diagonals and the ways out, in the order they are tried.
	diags := [][2]int{{-1, -1}, {1, 1}, {-1, 1}, {1, -1}}
	dirs := [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	// way returns the points a straight run from (x, y) in direction d
	// takes to the edge (half a pitch beyond the outer balls).
	way := func(x, y int, d [2]int) [][2]int {
		var pts [][2]int
		for {
			x, y = x+d[0], y+d[1]
			pts = append(pts, [2]int{x, y})
			if x <= -1 || y <= -1 || x >= 2*nx-1 || y >= 2*ny-1 {
				return pts
			}
		}
	}
	// A via goes at a channel point only where it clears the four balls
	// round it (fanout.brd's 0.756 mm vias between 1 mm balls do not:
	// Eagle routes no 6x6 grid there; the bga example's 0.45 mm ones do).
	ballR := math.Max(smds[0].Dx.MM(), smds[0].Dy.MM()) / 2
	viaFits := func(drill float64) bool {
		dia := rl.ViaDiameter(drill, 0, false)
		return pitch*math.Sqrt2/2-ballR-dia/2 >= rl.Get("mdSmdVia").MM()-1e-6
	}
	type plan struct {
		bl    bgaBall
		w     float64
		dg, d [2]int
		layer int
		via   bool
		drill float64
		pts   [][2]int
	}
	var plans []plan
	for _, bl := range balls {
		cw, cd := e.classWidthDrill(bl.sig.Class)
		w := math.Max(cw, rl.Get("msWidth").MM())
		drill := math.Max(cd, rl.Get("msDrill").MM())
		ok := func(l int) bool { return set.allowed(bl.sig.Name, l) }
		if !ok(stack[0]) {
			continue
		}
		bx, by := 2*bl.i, 2*bl.j
		// best finds the shortest way out on one of the layers: out on
		// top from the channel point, or through a via there.
		best := func(layers []int, via bool) (plan, bool) {
			var pl plan
			bestLen := math.MaxInt
			for _, dg := range diags {
				cx, cy := bx+dg[0], by+dg[1]
				if !free(stack[0], cx, cy) {
					continue
				}
				for _, l := range layers {
					if !ok(l) || via && !free(l, cx, cy) {
						continue
					}
					for _, d := range dirs {
						pts := way(cx, cy, d)
						clear := true
						for _, p := range pts {
							if !free(l, p[0], p[1]) {
								clear = false
								break
							}
						}
						if clear && len(pts) < bestLen {
							pl, bestLen = plan{bl, w, dg, d, l, via, drill, pts}, len(pts)
						}
					}
				}
			}
			return pl, bestLen < math.MaxInt
		}
		// Every ball goes out on top if it can (Eagle: a 5x5 grid's
		// center ball and all of an 8x8 checkerboard's), else through a
		// via.
		pl, found := best([]int{stack[0]}, false)
		if !found && bl.ring > 1 && viaFits(drill) {
			pl, found = best(others, true)
		}
		if !found {
			// Eagle's BGA router routes all of an element's balls or none
			// ("BgaRouter: 0.0% finished").
			return len(balls), 0
		}
		cx, cy := bx+pl.dg[0], by+pl.dg[1]
		used[[3]int{stack[0], cx, cy}] = true
		for _, p := range pl.pts {
			used[[3]int{pl.layer, p[0], p[1]}] = true
		}
		if pl.via {
			used[[3]int{0, cx, cy}] = true
		}
		plans = append(plans, pl)
	}
	if len(plans) == 0 {
		return len(balls), 0
	}
	// local takes a board point into the package's coordinates.
	det := xf.A*xf.E - xf.B*xf.D
	local := func(p geom.Pt) geom.Pt {
		x, y := p.X-xf.C, p.Y-xf.F
		return geom.Pt{X: (xf.E*x - xf.B*y) / det, Y: (xf.A*y - xf.D*x) / det}
	}
	e.Change()
	for _, pl := range plans {
		bx, by := 2*pl.bl.i, 2*pl.bl.j
		cx, cy := bx+pl.dg[0], by+pl.dg[1]
		end := pl.pts[len(pl.pts)-1]
		sig := pl.bl.sig
		wire := func(a, b geom.Pt, layer int) {
			// Each wire runs from its end lower in the package, of two
			// as low the one further left (Eagle's 4x4 and 5x5 wires;
			// the bga example's, turned R180, the other way round).
			la, lb := local(a), local(b)
			if lb.Y < la.Y-1e-9 || math.Abs(lb.Y-la.Y) < 1e-9 && lb.X < la.X {
				a, b = b, a
			}
			o := eagle.NewWire()
			o.X1, o.Y1, o.X2, o.Y2 = coord(a.X), coord(a.Y), coord(b.X), coord(b.Y)
			o.Width = coord(pl.w)
			o.Layer = layer
			sig.Items = append(sig.Items, o)
		}
		mid := toWorld(cx, cy)
		wire(toWorld(bx, by), mid, stack[0])
		wire(mid, toWorld(end[0], end[1]), pl.layer)
		// The router shows the layers it routes on.
		if ly := e.layerByNumber(pl.layer); ly != nil {
			ly.Visible = true
		}
		if pl.via {
			via := eagle.NewVia()
			via.X, via.Y = coord(mid.X), coord(mid.Y)
			via.Extent = ext
			via.Drill = coord(pl.drill)
			via.Shape = e.Params.ViaShape
			sig.Items = append(sig.Items, via)
		}
	}
	return len(balls), len(plans)
}

// reachesOther tells whether a signal has a contact on another element.
func (e *Editor) reachesOther(s *eagle.Signal, el string) bool {
	for _, it := range s.Items {
		if cr, ok := it.(*eagle.Contactref); ok && cr.Element != el {
			return true
		}
	}
	return false
}

// contactOf finds an element pad's contact in a scene.
func contactOf(sc *scene.Scene, el, pad string) (scene.Contact, bool) {
	for _, c := range sc.Contacts {
		if c.Element == el && c.Pad == pad {
			return c, true
		}
	}
	return scene.Contact{}, false
}

// --- BGA Settings (FANOUT's BGA Autorouter, Tools > BGA Autorouter...) ---

// BGAChoices are the BGA Settings dialog's lists: the elements with more
// than eight SMDs (Eagle lists a connector of many SMDs and the
// bga example's 9-SMD X2, not an SO8) and those already set up as BGAs (a
// BGA attribute), each by name.
func (e *Editor) BGAChoices() (elements, bgas []string) {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return nil, nil
	}
	for _, el := range b.Elements.Elements {
		if BGAAttr(el) != nil {
			bgas = append(bgas, el.Name)
			continue
		}
		if pkg := e.elementPackage(el); pkg != nil && len(packageSmds(pkg)) > 8 {
			elements = append(elements, el.Name)
		}
	}
	sort.Strings(elements)
	sort.Strings(bgas)
	return elements, bgas
}

// BGAValue is an element's BGA settings as stored ("" if none).
func (e *Editor) BGAValue(el string) string {
	if x := e.elementByName(el); x != nil {
		if a := BGAAttr(x); a != nil {
			return a.Value.V
		}
	}
	return ""
}

// BGARow is a row of "Edit BGA signals of <element>": a signal, how many
// of the element's pads it has, and the layers it may go out on.
type BGARow struct {
	Signal string
	Count  int
	Layers string
}

// BGASignals are the rows for an element with settings value, by signal
// name.
func (e *Editor) BGASignals(el, value string) []BGARow {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return nil
	}
	set := parseBGASettings(value)
	stack := e.copperStack()
	var rows []BGARow
	for _, s := range b.Signals.Signals {
		n := 0
		for _, it := range s.Items {
			if cr, ok := it.(*eagle.Contactref); ok && cr.Element == el {
				n++
			}
		}
		if n > 0 {
			rows = append(rows, BGARow{s.Name, n, set.layersText(s.Name, stack)})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Signal < rows[j].Signal })
	return rows
}

// BGALayer is a copper layer as the Layers dialog lists it.
type BGALayer struct {
	Number int
	Name   string
}

// BGALayers are the board's copper layers.
func (e *Editor) BGALayers() []BGALayer {
	var out []BGALayer
	for _, n := range e.copperStack() {
		name := strconv.Itoa(n)
		if l := e.layerByNumber(n); l != nil {
			name = l.Name
		}
		out = append(out, BGALayer{n, name})
	}
	return out
}

// BGAAllowed tells whether settings value lets a signal use a layer.
func BGAAllowed(value, sig string, layer int) bool {
	return parseBGASettings(value).allowed(sig, layer)
}

// BGAMicroVias is settings value's "Micro vias enabled".
func BGAMicroVias(value string) bool { return parseBGASettings(value).microVias }

// BGAEdit returns settings value with signals kept off the layers given
// (Edit BGA's Edit: the layers not selected) and micro vias on or off.
func BGAEdit(value string, sigs []string, excluded []int, microVias bool) string {
	set := parseBGASettings(value)
	for _, s := range sigs {
		set.setExcluded(s, excluded)
	}
	set.microVias = microVias
	return set.format()
}

// ApplyBGA is BGA Settings' OK: the elements given become the BGAs, with
// their settings (a BGA attribute, not displayed); the others lose theirs.
// Then the BGA router runs.
func (e *Editor) ApplyBGA(bgas map[string]string) error {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return nil
	}
	e.Change()
	for _, el := range b.Elements.Elements {
		v, want := bgas[el.Name]
		a := BGAAttr(el)
		switch {
		case want && a == nil:
			setElementAttr(el, "BGA", v).Display = "off"
		case want:
			a.Value = eagle.Some(v)
		case a != nil:
			removeItemFunc(&el.Attributes, func(x *eagle.Attribute) bool { return x == a })
		}
	}
	return e.bgaRoute(nil)
}

func removeItemFunc[T any](s *[]T, f func(T) bool) {
	out := (*s)[:0]
	for _, x := range *s {
		if !f(x) {
			out = append(out, x)
		}
	}
	*s = out
}
