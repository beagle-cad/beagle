package editor

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"beagle/internal/command"
	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

func init() {
	register("FANOUT", func(e *Editor) Command { return &fanoutCmd{signal: false, dir: "OUT"} })
}

// fanoutCmd is FANOUT [DEVICE|SIGNAL] [name] [OUT|IN|ALTERNATE] [•..]:
// every SMD of a device (or of a signal) that belongs to a signal and has
// no track yet gets a short wire to a via next to it. Eagle 9.6.1 places
// the via straight out from the pad (away from the device's center, or
// towards it with IN): at half the pad's larger side, plus the SMD-via
// clearance, plus the via's radius from the pad's center. Neighboring
// pads on a side alternate between that distance and a staggered one
// (OUT and IN), or between out and in (ALTERNATE). Wire width and via
// drill are the ROUTE width and the DRILL parameter (the drill only once
// set with CHANGE DRILL), raised to the net class's and the design
// rules' minimums. A fanout that would violate the design rules is left
// out.
type fanoutCmd struct {
	signal bool   // SIGNAL mode (DEVICE is the default)
	dir    string // OUT, IN or ALTERNATE
	names  []string
}

func (c *fanoutCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	if t.Kind == command.Word {
		if k, err := command.Match(t.Text, []string{"DEVICE", "SIGNAL"}); err == nil && e.namedFanout(c.signal, t.Text) == "" {
			c.signal = k == "SIGNAL"
			return true, nil
		}
		if k, err := command.Match(t.Text, []string{"OUT", "IN", "ALTERNATE"}); err == nil && e.namedFanout(c.signal, t.Text) == "" {
			c.dir = k
			return true, nil
		}
	}
	if n := e.namedFanout(c.signal, t.Text); n != "" {
		c.names = append(c.names, n)
		return true, nil
	}
	if t.Kind == command.Word {
		if _, err := lookupCommand(t.Text); err == nil {
			return false, nil
		}
	}
	if c.signal {
		return true, fmt.Errorf("FANOUT: signal %s not found", t.Text)
	}
	return true, fmt.Errorf("FANOUT: device %s not found", t.Text)
}

// namedFanout returns the name of the element (or signal) called n.
func (e *Editor) namedFanout(signal bool, n string) string {
	if e.Kind != Board {
		return ""
	}
	if signal {
		if s := e.signalNamed(n); s != nil {
			return s.Name
		}
		return ""
	}
	if el := e.elementByName(n); el != nil {
		return el.Name
	}
	return ""
}

func (c *fanoutCmd) Click(e *Editor, cl Click) error {
	if e.Kind != Board {
		return fmt.Errorf("FANOUT: only in a board")
	}
	if c.signal {
		s := e.signalAt(cl.Pos)
		if s == nil {
			return nil
		}
		return e.fanout(nil, s, c.dir)
	}
	h, ok := e.Pick(cl.Pos, func(r Ref) bool { return r.Kind == RElement })
	if !ok {
		// A click on a pad picks its element, too.
		ct, found := e.contactNear(cl.Pos)
		if !found {
			return nil
		}
		el := e.elementByName(ct.Element)
		if el == nil {
			return nil
		}
		return e.fanout(el, nil, c.dir)
	}
	return e.fanout(h.Obj.(*eagle.Element), nil, c.dir)
}

func (c *fanoutCmd) End(e *Editor) error {
	names := c.names
	c.names = nil
	for _, n := range names {
		var err error
		if c.signal {
			err = e.fanout(nil, e.signalNamed(n), c.dir)
		} else {
			err = e.fanout(e.elementByName(n), nil, c.dir)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// fanoutPad is one planned fanout.
type fanoutPad struct {
	el    *eagle.Element
	smd   *eagle.Smd
	ct    scene.Contact
	sig   *eagle.Signal
	at    geom.Pt // pad center (world)
	dir   geom.Pt // unit direction (world)
	far   bool    // staggered
	prev  float64 // distance to the previous pad on the side (for the stagger)
	layer int
	// connected: the pad has a track already (it is not fanned out).
	connected bool
}

// fanout fans out an element's SMDs, or a signal's SMDs on every element.
func (e *Editor) fanout(el *eagle.Element, sig *eagle.Signal, dir string) error {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return nil
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{})
	var plan, skipped []fanoutPad
	for _, x := range b.Elements.Elements {
		if el != nil && x != el {
			continue
		}
		for _, p := range e.fanoutPlan(x, sc, dir) {
			switch {
			case sig != nil && p.sig != sig:
			case p.connected:
				skipped = append(skipped, p)
			default:
				plan = append(plan, p)
			}
		}
	}
	// Eagle takes the pads it leaves alone (other signals' pads with
	// SIGNAL, pads with a track) out of their signals and puts them back:
	// their contactrefs move to the end of the signals.
	relink := func() {
		if sig != nil {
			e.relinkContacts(sig)
		}
		for _, p := range skipped {
			e.relinkContact(p.el.Name, p.smd.Name)
		}
	}
	if len(plan) == 0 {
		if sig != nil || len(skipped) > 0 {
			e.Change()
			relink()
		}
		return nil
	}
	rl := e.boardRules()
	// The widest clearance: how far from a fanout a DRC error it causes
	// can lie.
	maxGap := 0.05
	for _, n := range []string{"mdWireWire", "mdWirePad", "mdWireVia", "mdPadVia", "mdViaVia", "mdSmdVia",
		"mdSmdPad", "mdCopperDimension", "mdDrill"} {
		maxGap = math.Max(maxGap, rl.Get(n).MM()+0.05)
	}
	type placed struct {
		sig      *eagle.Signal
		wire     *eagle.Wire
		via      *eagle.Via
		box      geom.Rect
		from, at geom.Pt
		w, dia   float64
	}
	var all []placed
	ext := "1-16"
	if ls := e.copperStack(); len(ls) > 0 {
		ext = strconv.Itoa(ls[0]) + "-" + strconv.Itoa(ls[len(ls)-1])
	}
	for _, p := range plan {
		cw, cd := e.classWidthDrill(p.sig.Class)
		w := math.Max(math.Max(e.Params.Width.MM(), cw), rl.Get("msWidth").MM())
		drill := math.Max(cd, rl.Get("msDrill").MM())
		if e.Params.drillSet {
			drill = math.Max(drill, e.Params.Drill.MM())
		}
		dia := rl.ViaDiameter(drill, e.Params.Diameter.MM(), false)
		pr := math.Max(p.smd.Dx.MM(), p.smd.Dy.MM()) / 2
		d := pr + rl.Get("mdSmdVia").MM() + dia/2
		if p.far {
			// The staggered via clears its neighbor's via with room for a
			// track between them.
			need := dia + 1.16505*(w+2*rl.Get("mdWireVia").MM())
			d += math.Sqrt(math.Max(0, need*need-p.prev*p.prev))
		}
		at := p.at.Add(p.dir.Scale(d))
		wire := eagle.NewWire()
		wire.X1, wire.Y1 = coord(p.at.X), coord(p.at.Y)
		wire.X2, wire.Y2 = coord(at.X), coord(at.Y)
		wire.Width = coord(w)
		wire.Layer = p.layer
		via := eagle.NewVia()
		via.X, via.Y = wire.X2, wire.Y2
		via.Extent = ext
		via.Drill = coord(drill)
		if e.Params.Diameter > 0 {
			via.Diameter = e.Params.Diameter
		}
		via.Shape = e.Params.ViaShape
		box := geom.EmptyRect().Extend(p.at).Extend(at).Inflate(dia/2 + w/2 + 0.01)
		all = append(all, placed{p.sig, wire, via, box, p.at, at, w, dia})
	}
	// Add them all, then take out those the DRC finds fault with (the
	// later of two fanouts in conflict) until the board is as clean as
	// it was.
	before := drcSignatures(e.File)
	old := signalItems(b)
	keep := make([]bool, len(all))
	for i := range keep {
		keep[i] = true
	}
	apply := func() {
		putItems(old)
		// A signal gets its new wires first, then the vias (as in Eagle).
		for i, p := range all {
			if keep[i] {
				p.sig.Items = append(p.sig.Items, p.wire)
			}
		}
		for i, p := range all {
			if keep[i] {
				p.sig.Items = append(p.sig.Items, p.via)
			}
		}
	}
	for round := 0; round <= len(all); round++ {
		apply()
		if e.Params.FanoutViolations {
			break // Allow Violations: all of them stay
		}
		var bad []drc.Error
		for _, er := range trackDRC(e.File) {
			if !before[er.Sig] {
				bad = append(bad, er)
			}
		}
		if len(bad) == 0 {
			break
		}
		// Each error is blamed on the fanout nearest to it (of two about
		// as near, the later one: Eagle places them one after the other).
		removed := false
		for _, er := range bad {
			area := er.Shape.Bounds()
			if area.Empty() {
				area = geom.EmptyRect().Extend(er.At)
			}
			c := area.Center()
			dist := func(p placed) float64 {
				d := math.Min(geom.SegmentDist(c, p.from, p.at)-p.w/2, c.Dist(p.at)-p.dia/2)
				return math.Max(d, 0)
			}
			best, bd := -1, math.Inf(1)
			for i, p := range all {
				if !keep[i] || !p.box.Inflate(maxGap).Overlaps(area) {
					continue
				}
				if d := dist(p); d < bd-0.02 || (d <= bd+0.02 && best >= 0) {
					if d < bd {
						bd = d
					}
					best = i
				}
			}
			if best >= 0 {
				keep[best] = false
				removed = true
			}
		}
		if !removed {
			// Not to be placed: drop the last one still in.
			for i := len(all) - 1; i >= 0; i-- {
				if keep[i] {
					keep[i] = false
					removed = true
					break
				}
			}
		}
		if !removed {
			break
		}
	}
	n := 0
	for _, k := range keep {
		if k {
			n++
		}
	}
	putItems(old)
	if n == 0 && sig == nil && len(skipped) == 0 {
		return nil
	}
	e.Change()
	apply()
	if n > 0 {
		// The airwires are recomputed before the contacts are relinked
		// (Eagle leaves the airwires of the relinked signals in place).
		e.updateAirwires()
	}
	relink()
	return nil
}

// relinkContact moves a pad's contactref to the end of its signal.
func (e *Editor) relinkContact(el, pad string) {
	o := e.signalOfContact(el, pad)
	if o == nil {
		return
	}
	for _, x := range o.Items {
		if cr, ok := x.(*eagle.Contactref); ok && cr.Element == el && cr.Pad == pad {
			removeItem(&o.Items, cr)
			o.Items = append(o.Items, cr)
			return
		}
	}
}

// relinkContacts imitates a side effect of Eagle's FANOUT SIGNAL: the
// other pads of the elements the signal reaches are taken out of their
// signals and put back, so their contactrefs move to the end of those
// signals.
func (e *Editor) relinkContacts(sig *eagle.Signal) {
	b := e.File.Drawing.Board
	in := map[string]bool{}
	for _, it := range sig.Items {
		if cr, ok := it.(*eagle.Contactref); ok {
			in[cr.Element] = true
		}
	}
	for _, el := range b.Elements.Elements {
		if !in[el.Name] {
			continue
		}
		pkg := e.elementPackage(el)
		if pkg == nil {
			continue
		}
		for _, it := range pkg.Items {
			var name string
			switch o := it.(type) {
			case *eagle.Pad:
				name = o.Name
			case *eagle.Smd:
				name = o.Name
			default:
				continue
			}
			if o := e.signalOfContact(el.Name, name); o != nil && o != sig {
				e.relinkContact(el.Name, name)
			}
		}
	}
}

// copperStack returns the copper layers of the layer setup.
func (e *Editor) copperStack() []int {
	var out []int
	seen := map[int]bool{}
	setup := string(e.boardRules().Get("layerSetup"))
	num := ""
	flush := func() {
		if n, err := strconv.Atoi(num); err == nil && n >= 1 && n <= 16 && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
		num = ""
	}
	for _, r := range setup {
		if r >= '0' && r <= '9' {
			num += string(r)
		} else {
			flush()
		}
	}
	flush()
	sort.Ints(out)
	return out
}

// classWidthDrill returns a net class's track width and via drill (mm).
func (e *Editor) classWidthDrill(n int) (float64, float64) {
	b := e.File.Drawing.Board
	if b.Classes != nil {
		for _, c := range b.Classes.Classes {
			if c.Number == n {
				return c.Width.MM(), c.Drill.MM()
			}
		}
	}
	return 0, 0
}

// fanoutPlan returns the fanouts of an element's SMDs in placing order.
func (e *Editor) fanoutPlan(el *eagle.Element, sc *scene.Scene, dir string) []fanoutPad {
	pkg := e.elementPackage(el)
	if pkg == nil {
		return nil
	}
	var smds []*eagle.Smd
	for _, it := range pkg.Items {
		if s, ok := it.(*eagle.Smd); ok {
			smds = append(smds, s)
		}
	}
	if len(smds) == 0 {
		return nil
	}
	xf := scene.ElementPlacement(el)
	contacts := map[string]scene.Contact{}
	for _, ct := range sc.Contacts {
		if ct.Element == el.Name {
			contacts[ct.Pad] = ct
		}
	}
	mk := func(s *eagle.Smd, d geom.Pt) (fanoutPad, bool) {
		ct, ok := contacts[s.Name]
		sig := e.signalOfContact(el.Name, s.Name)
		if !ok || sig == nil {
			return fanoutPad{}, false
		}
		layer := 1
		if ct.Bottom && !ct.Top {
			layer = 16
		}
		return fanoutPad{el: el, smd: s, ct: ct, sig: sig, at: ct.At, dir: d.Norm(), layer: layer,
			connected: e.padConnected(sig, ct)}, true
	}
	var plan []fanoutPad
	// A side's pads in order: rows left to right, columns top to bottom
	// (package coordinates); every other one is staggered or turned.
	side := func(pads []*eagle.Smd, row bool, out func(*eagle.Smd) geom.Pt) {
		sort.SliceStable(pads, func(i, j int) bool {
			if row {
				return pads[i].X < pads[j].X
			}
			return pads[i].Y > pads[j].Y
		})
		for i, s := range pads {
			d := out(s)
			far := false
			switch dir {
			case "IN":
				d = d.Scale(-1)
				far = i%2 == 1
			case "ALTERNATE":
				if i%2 == 1 {
					d = d.Scale(-1)
				}
			default:
				far = i%2 == 1
			}
			p, ok := mk(s, d)
			if !ok {
				continue
			}
			if i > 0 {
				p.prev = pt(s.X, s.Y).Dist(pt(pads[i-1].X, pads[i-1].Y))
			}
			p.far = far
			plan = append(plan, p)
		}
	}
	if isBGA(smds) {
		// Eagle 9.6.1 fans out only the column at the left and the row at
		// the bottom of a ball grid (as placed on the board), to the left
		// and downwards; a corner ball gets both.
		minX, minY := math.Inf(1), math.Inf(1)
		world := map[*eagle.Smd]geom.Pt{}
		for _, s := range smds {
			p := xf.Apply(pt(s.X, s.Y))
			world[s] = p
			minX, minY = math.Min(minX, p.X), math.Min(minY, p.Y)
		}
		var col, row []*eagle.Smd
		for _, s := range smds {
			if math.Abs(world[s].X-minX) < 1e-4 {
				col = append(col, s)
			}
			if math.Abs(world[s].Y-minY) < 1e-4 {
				row = append(row, s)
			}
		}
		pkgRow := func(ss []*eagle.Smd) bool {
			for _, s := range ss[1:] {
				if s.Y != ss[0].Y {
					return false
				}
			}
			return true
		}
		if len(col) > 0 {
			side(col, pkgRow(col), func(*eagle.Smd) geom.Pt { return geom.Pt{X: -1} })
		}
		if len(row) > 0 {
			side(row, pkgRow(row), func(*eagle.Smd) geom.Pt { return geom.Pt{Y: -1} })
		}
		return plan
	}
	// Other packages: each pad goes out on the side of the pads' center it
	// lies on.
	box := geom.EmptyRect()
	for _, s := range smds {
		box = box.Extend(pt(s.X, s.Y))
	}
	c := box.Center()
	sides := map[int][]*eagle.Smd{}
	for _, s := range smds {
		d := pt(s.X, s.Y).Sub(c)
		k := 0 // right
		switch {
		case math.Abs(d.X) >= math.Abs(d.Y) && d.X < 0:
			k = 1 // left
		case math.Abs(d.X) < math.Abs(d.Y) && d.Y < 0:
			k = 2 // bottom
		case math.Abs(d.X) < math.Abs(d.Y):
			k = 3 // top
		}
		sides[k] = append(sides[k], s)
	}
	outs := [4]geom.Pt{{X: 1}, {X: -1}, {Y: -1}, {Y: 1}}
	for _, k := range []int{1, 2, 0, 3} {
		v := xf.ApplyVec(outs[k])
		side(sides[k], k >= 2, func(*eagle.Smd) geom.Pt { return v })
	}
	return plan
}

// isBGA tells whether a package's SMDs are round balls in a grid.
func isBGA(smds []*eagle.Smd) bool {
	if len(smds) < 4 {
		return false
	}
	xs, ys := map[eagle.Coord]bool{}, map[eagle.Coord]bool{}
	for _, s := range smds {
		if s.Roundness < 100 || s.Dx != s.Dy {
			return false
		}
		xs[s.X], ys[s.Y] = true, true
	}
	return len(xs) >= 2 && len(ys) >= 2
}

// padConnected tells whether a contact already has a track or via of its
// signal on it.
func (e *Editor) padConnected(s *eagle.Signal, ct scene.Contact) bool {
	in := func(p geom.Pt) bool {
		for _, c := range ct.Shape {
			if pointInContour(c, p) {
				return true
			}
		}
		return p.Eq(ct.At, 1e-6)
	}
	for _, it := range s.Items {
		switch o := it.(type) {
		case *eagle.Via:
			if in(pt(o.X, o.Y)) {
				return true
			}
		case *eagle.Wire:
			if o.Layer < 1 || o.Layer > 16 {
				continue
			}
			if (ct.Top && o.Layer != 1 || ct.Bottom && o.Layer != 16) && !ct.Through {
				continue
			}
			if in(pt(o.X1, o.Y1)) || in(pt(o.X2, o.Y2)) {
				return true
			}
		}
	}
	return false
}
