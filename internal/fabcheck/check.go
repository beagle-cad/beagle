package fabcheck

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/gerber"
	"beagle/internal/pour"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// Files are the manufacturing files of one board.
type Files struct {
	// Copper maps a board copper layer (1..16) to its Gerber file.
	Copper  map[int]string
	Profile string
	// Mask, Legend and Paste per side ("top", "bottom"); any may be empty.
	Mask, Legend, Paste map[string]string
	Drills              []string
}

// Options tune the check.
type Options struct {
	Res float64 // mm per pixel (default 0.01)
	// GapLimit is the widest gap between nets that is reported (default
	// the board's wire-to-wire clearance plus 0.1 mm).
	GapLimit float64
}

// Finding is one problem found.
type Finding struct {
	Kind  string // open, short, gap, drill, ring, mask, outline, copper, file
	Error bool   // an error (else a warning)
	Layer int
	At    geom.Pt
	Value float64 // the measured width, ring, distance (mm)
	Msg   string
}

func (f Finding) String() string {
	sev := "warning"
	if f.Error {
		sev = "ERROR"
	}
	loc := ""
	if f.Layer != 0 {
		loc = fmt.Sprintf(" layer %d", f.Layer)
	}
	return fmt.Sprintf("%s %s%s at (%.3f %.3f): %s", sev, f.Kind, loc, f.At.X, f.At.Y, f.Msg)
}

// Report is the result of a check.
type Report struct {
	Findings []Finding
	// Pieces is, per signal with two or more contacts, how many separate
	// pieces of copper its contacts are on (1: fully connected).
	Pieces map[string]int
	// Unrouted is, per signal, the board's own count of unrouted
	// connections (the ratsnest of its copper), for comparison with Pieces.
	Unrouted map[string]int
	// Shorts lists the signals found joined, each set sorted.
	Shorts [][]string
	// MinGap is the narrowest gap between different nets per layer (mm;
	// absent when no two nets come within GapLimit).
	MinGap map[int]Gap
	// GapsBy is the narrowest gap per pair of signals ("A|B", sorted).
	GapsBy map[string]Gap
	// MinRing is the narrowest annular ring per kind ("pad", "via").
	MinRing map[string]float64
	// Holes counts the drill hits matched with the board's holes.
	Holes, Extra, Missing int
	// Clearance is the board's wire-to-wire clearance (mm).
	Clearance float64
	// Floating lists the copper islands of 1 mm2 or more joined to no
	// pad on any layer (a pour island left over, copper texts and logos).
	Floating []Island
	nets     []string
}

// Errors returns the error findings.
func (r *Report) Errors() []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if f.Error {
			out = append(out, f)
		}
	}
	return out
}

func (r *Report) add(f Finding) { r.Findings = append(r.Findings, f) }

// Island is a piece of copper on a layer.
type Island struct {
	Layer int
	At    geom.Pt // a point of it
	Area  float64 // mm2
}

// layerData is one copper layer read back.
type layerData struct {
	layer  int
	bits   *Bits
	labels *Labels
	base   int32 // first global node of its islands
}

// Check reads files and checks them against board.
func Check(board *eagle.File, files Files, opt Options) (*Report, error) {
	b := board.Drawing.Board
	if b == nil {
		return nil, fmt.Errorf("no board")
	}
	if opt.Res == 0 {
		opt.Res = 0.01
	}
	sc := scene.Board(board.Eagle, scene.BoardOptions{VectorFont: true})
	pour.Apply(sc, b, pour.Board(b, sc, nil))
	r := rules.New()
	if b.Designrules != nil {
		r = rules.FromEagle(b.Designrules)
	}
	rep := &Report{Pieces: map[string]int{}, Unrouted: map[string]int{}, MinGap: map[int]Gap{}, GapsBy: map[string]Gap{},
		MinRing: map[string]float64{}, Clearance: r.Get("mdWireWire").MM()}
	if opt.GapLimit == 0 {
		opt.GapLimit = rep.Clearance + 0.1
	}
	for _, aw := range scene.Airwires(b, sc) {
		rep.Unrouted[aw.Signal.Name]++
	}

	// The area: the board's items and the files' artwork.
	area := geom.EmptyRect()
	for _, it := range sc.Items {
		if it.Layer >= 1 && it.Layer <= 20 {
			area = area.Union(it.Shape.Bounds())
		}
	}
	images := map[string]*gerber.Image{}
	read := func(p string) *gerber.Image {
		if p == "" {
			return nil
		}
		if im, ok := images[p]; ok {
			return im
		}
		im, err := ReadGerber(p)
		if err != nil {
			rep.add(Finding{Kind: "file", Error: true, Msg: err.Error()})
		}
		images[p] = im
		if im != nil {
			area = area.Union(im.Bounds())
		}
		return im
	}
	var layers []int
	for l := range files.Copper {
		layers = append(layers, l)
	}
	sort.Ints(layers)
	if len(layers) == 0 {
		return nil, fmt.Errorf("no copper files")
	}
	for _, l := range layers {
		read(files.Copper[l])
	}
	profile := read(files.Profile)
	for _, m := range []map[string]string{files.Mask, files.Legend, files.Paste} {
		for _, p := range m {
			read(p)
		}
	}
	var drills []gerber.Hole
	for _, p := range files.Drills {
		d, err := ReadDrill(p)
		if err != nil {
			rep.add(Finding{Kind: "file", Error: true, Msg: err.Error()})
			continue
		}
		drills = append(drills, d.Holes...)
	}
	if area.Empty() {
		return rep, fmt.Errorf("nothing to check")
	}
	g := NewGrid(area.Inflate(1), opt.Res)

	// Copper islands, numbered across the layers.
	var cu []*layerData
	var nodes int32
	for _, l := range layers {
		im := images[files.Copper[l]]
		if im == nil {
			continue
		}
		bits := Rasterize(im, g)
		lb := Label(bits)
		cu = append(cu, &layerData{layer: l, bits: bits, labels: lb, base: nodes})
		nodes += int32(lb.N)
	}
	uf := make(unionFind, nodes)
	for i := range uf {
		uf[i] = int32(i)
	}
	byLayer := map[int]*layerData{}
	for _, ld := range cu {
		byLayer[ld.layer] = ld
	}
	outer := map[int]bool{}
	if len(layers) > 0 {
		outer[layers[0]], outer[layers[len(layers)-1]] = true, true
	}

	// The board's holes against the drill files.
	matched := matchDrills(sc.Drills, drills, rep)
	ringMin := map[string]float64{}
	for i, dh := range sc.Drills {
		h := matched[i]
		if h == nil || !dh.Plated {
			if h != nil && !dh.Plated {
				// No copper may be left inside a hole that is not plated.
				for _, ld := range cu {
					if n := copperInDisc(ld.bits, g, h.At, h.Dia/2-2*g.Res); n > 0 {
						rep.add(Finding{Kind: "drill", Error: false, Layer: ld.layer, At: h.At,
							Msg: fmt.Sprintf("copper inside the unplated %.3f mm hole", h.Dia)})
					}
				}
			}
			continue
		}
		kind, span := "pad", [2]int{1, 16}
		if v, ok := dh.Ref.(*eagle.Via); ok {
			kind = "via"
			span = viaSpan(v.Extent)
		}
		// The barrel joins the copper round the hole on each layer of its
		// span; the ring is measured there.
		var first int32 = -1
		for _, ld := range cu {
			if ld.layer < span[0] || ld.layer > span[1] {
				continue
			}
			ids, ring := around(ld, g, h.At, h.Dia/2)
			if len(ids) == 0 {
				rep.add(Finding{Kind: "ring", Error: outer[ld.layer], Layer: ld.layer, At: h.At,
					Msg: fmt.Sprintf("no copper round the %.3f mm %s hole", h.Dia, kind)})
				continue
			}
			if v, ok := ringMin[kind]; !ok || ring < v {
				ringMin[kind] = ring
			}
			if ring < 0.05 {
				rep.add(Finding{Kind: "ring", Error: true, Layer: ld.layer, At: h.At, Value: ring,
					Msg: fmt.Sprintf("the %s's copper ring is %.3f mm (breaks out)", kind, ring)})
			}
			for _, id := range ids {
				n := ld.base + id
				if first < 0 {
					first = n
				} else {
					uf.union(first, n)
				}
			}
		}
	}
	rep.MinRing = ringMin

	// The contacts: which island each is on.
	sigOf := map[[2]string]string{}
	if b.Signals != nil {
		for _, s := range b.Signals.Signals {
			for _, it := range s.Items {
				if c, ok := it.(*eagle.Contactref); ok {
					sigOf[[2]string{c.Element, c.Pad}] = s.Name
				}
			}
		}
	}
	type contactNode struct {
		sig  string
		node int32
		at   geom.Pt
		name string
	}
	var contacts []contactNode
	for _, c := range sc.Contacts {
		name := c.Element + "." + c.Pad
		sig := sigOf[[2]string{c.Element, c.Pad}]
		var ls []int
		switch {
		case c.Through:
			ls = layers
		case c.Top:
			ls = []int{layers[0]}
		case c.Bottom:
			ls = []int{layers[len(layers)-1]}
		}
		node := int32(-1)
		for _, l := range ls {
			ld := byLayer[l]
			if ld == nil {
				continue
			}
			x, y := g.Px(c.At)
			id := ld.labels.At(x, y)
			if id < 0 && c.Through {
				// The pad's middle is the hole; any copper of the pad.
				ids, _ := around(ld, g, c.At, 0)
				if len(ids) > 0 {
					id = ids[0]
				}
			}
			if id < 0 {
				if !c.Through || outer[l] {
					rep.add(Finding{Kind: "copper", Error: true, Layer: l, At: c.At, Msg: "no copper at pad " + name})
				}
				continue
			}
			n := ld.base + id
			if node < 0 {
				node = n
			} else {
				uf.union(node, n)
			}
		}
		if node >= 0 {
			contacts = append(contacts, contactNode{sig, node, c.At, name})
		}
	}

	// Nets of the joined copper: a piece with contacts of two signals is a
	// short; a signal on two pieces is open.
	sigsOn := map[int32]map[string]bool{}
	for _, c := range contacts {
		if c.sig == "" {
			continue
		}
		root := uf.find(c.node)
		if sigsOn[root] == nil {
			sigsOn[root] = map[string]bool{}
		}
		sigsOn[root][c.sig] = true
	}
	piecesOf := map[string]map[int32]geom.Pt{}
	for _, c := range contacts {
		if c.sig == "" {
			continue
		}
		if piecesOf[c.sig] == nil {
			piecesOf[c.sig] = map[int32]geom.Pt{}
		}
		piecesOf[c.sig][uf.find(c.node)] = c.at
	}
	for sig, ps := range piecesOf {
		rep.Pieces[sig] = len(ps)
	}
	seenShort := map[string]bool{}
	for root, ss := range sigsOn {
		if len(ss) < 2 {
			continue
		}
		var names []string
		for s := range ss {
			names = append(names, s)
		}
		sort.Strings(names)
		key := strings.Join(names, "|")
		if seenShort[key] {
			continue
		}
		seenShort[key] = true
		rep.Shorts = append(rep.Shorts, names)
		at := geom.Pt{}
		for _, c := range contacts {
			if uf.find(c.node) == root {
				at = c.at
				break
			}
		}
		rep.add(Finding{Kind: "short", Error: true, At: at, Msg: "signals joined: " + strings.Join(names, ", ")})
	}
	sort.Slice(rep.Shorts, func(i, j int) bool { return strings.Join(rep.Shorts[i], "|") < strings.Join(rep.Shorts[j], "|") })
	for sig, ps := range piecesOf {
		if len(ps) <= 1+rep.Unrouted[sig] {
			continue
		}
		var at geom.Pt
		for _, p := range ps {
			at = p
			break
		}
		rep.add(Finding{Kind: "open", Error: true, At: at,
			Msg: fmt.Sprintf("signal %s is in %d pieces, the board has %d unrouted connections", sig, len(ps), rep.Unrouted[sig])})
	}

	// Copper joined to no pad.
	withContact := map[int32]bool{}
	for _, c := range contacts {
		withContact[uf.find(c.node)] = true
	}
	for _, ld := range cu {
		for id := 0; id < ld.labels.N; id++ {
			if withContact[uf.find(ld.base+int32(id))] {
				continue
			}
			area := float64(ld.labels.Size[id]) * g.Res * g.Res
			if area < 1 {
				continue
			}
			bx := ld.labels.Box[id]
			at := g.Pt(bx[0], bx[1])
			for x := bx[0]; x <= bx[2]; x++ {
				if ld.labels.At(x, bx[1]) == int32(id) {
					at = g.Pt(x, bx[1])
					break
				}
			}
			rep.Floating = append(rep.Floating, Island{Layer: ld.layer, At: at, Area: area})
			rep.add(Finding{Kind: "floating", Layer: ld.layer, At: at, Value: area,
				Msg: fmt.Sprintf("%.2f mm2 of copper joined to no pad", area)})
		}
	}

	// Gaps: each island's net (its signal, or its own piece number).
	netNames := map[string]int32{}
	netOfRoot := map[int32]int32{}
	var names []string
	netFor := func(root int32) int32 {
		if n, ok := netOfRoot[root]; ok {
			return n
		}
		key := fmt.Sprintf("#%d", root)
		if ss := sigsOn[root]; len(ss) == 1 {
			for s := range ss {
				key = s
			}
		}
		n, ok := netNames[key]
		if !ok {
			n = int32(len(names))
			netNames[key] = n
			names = append(names, key)
		}
		netOfRoot[root] = n
		return n
	}
	for _, ld := range cu {
		net := make([]int32, ld.labels.N)
		for id := range net {
			net[id] = netFor(uf.find(ld.base + int32(id)))
		}
		for _, gp := range Gaps(ld.labels, g, ld.layer, net, opt.GapLimit) {
			a, bb := names[gp.A], names[gp.B]
			if a > bb {
				a, bb = bb, a
			}
			key := a + "|" + bb
			if old, ok := rep.GapsBy[key]; !ok || gp.Width < old.Width {
				rep.GapsBy[key] = gp
			}
			if old, ok := rep.MinGap[ld.layer]; !ok || gp.Width < old.Width {
				rep.MinGap[ld.layer] = gp
			}
			if gp.Width < rep.Clearance-0.03 {
				rep.add(Finding{Kind: "gap", Error: gp.Width < 0.05, Layer: ld.layer, At: gp.At, Value: gp.Width,
					Msg: fmt.Sprintf("%.3f mm between %s and %s (clearance %.3f)", gp.Width, a, bb, rep.Clearance)})
			}
		}
	}
	rep.nets = names

	// Mask openings over the pads.
	for side, p := range files.Mask {
		im := images[p]
		if im == nil {
			continue
		}
		mask := Rasterize(im, g)
		for _, c := range sc.Contacts {
			if !(c.Through || (side == "top" && c.Top) || (side == "bottom" && c.Bottom)) || !wantsStop(c.Ref) {
				continue
			}
			x, y := g.Px(c.At)
			if !mask.At(x, y) {
				rep.add(Finding{Kind: "mask", Error: true, At: c.At, Msg: fmt.Sprintf("no %s mask opening over pad %s.%s", side, c.Element, c.Pad)})
			}
		}
	}

	// Copper and holes inside the outline.
	if profile != nil {
		out := outside(profile, g)
		if out.Count() > g.W*g.H*95/100 {
			rep.add(Finding{Kind: "outline", Error: true, Msg: "the profile is not a closed outline"})
		} else {
			for _, ld := range cu {
				if n, at := overlap(ld.bits, out, g); n > 0 {
					rep.add(Finding{Kind: "outline", Error: true, Layer: ld.layer, At: at,
						Msg: fmt.Sprintf("%.3f mm² of copper outside the outline", float64(n)*g.Res*g.Res)})
				}
			}
			for _, h := range drills {
				x, y := g.Px(h.At)
				if out.At(x, y) {
					rep.add(Finding{Kind: "outline", Error: true, At: h.At, Msg: fmt.Sprintf("a %.3f mm hole outside the outline", h.Dia)})
				}
			}
		}
	}
	sort.SliceStable(rep.Findings, func(i, j int) bool { return rep.Findings[i].Error && !rep.Findings[j].Error })
	return rep, nil
}

func wantsStop(ref any) bool {
	switch o := ref.(type) {
	case *eagle.Pad:
		return o.Stop
	case *eagle.Smd:
		return o.Stop
	}
	return true
}

func viaSpan(extent string) [2]int {
	var a, b int
	if _, err := fmt.Sscanf(extent, "%d-%d", &a, &b); err != nil || a == 0 {
		return [2]int{1, 16}
	}
	return [2]int{min(a, b), max(a, b)}
}

// matchDrills pairs each board hole with the drill hit at its place
// (within 5 µm) and reports holes without a hit, hits of the wrong size
// and hits the board does not have.
func matchDrills(want []scene.DrillHit, got []gerber.Hole, rep *Report) []*gerber.Hole {
	key := func(p geom.Pt) [2]int64 { return [2]int64{int64(math.Round(p.X * 100)), int64(math.Round(p.Y * 100))} }
	grid := map[[2]int64][]int{}
	for i, h := range got {
		k := key(h.At)
		grid[k] = append(grid[k], i)
	}
	used := make([]bool, len(got))
	out := make([]*gerber.Hole, len(want))
	for i, w := range want {
		k := key(w.At)
		best, bd := -1, 0.005
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for _, j := range grid[[2]int64{k[0] + dx, k[1] + dy}] {
					if used[j] {
						continue
					}
					if d := got[j].At.Dist(w.At); d <= bd && math.Abs(got[j].Dia-w.Dia) < 0.0015 {
						best, bd = j, d
					}
				}
			}
		}
		if best < 0 {
			// A hit of another size there?
			msg := fmt.Sprintf("no %.3f mm drill hit", w.Dia)
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for _, j := range grid[[2]int64{k[0] + dx, k[1] + dy}] {
						if got[j].At.Dist(w.At) <= 0.005 {
							msg = fmt.Sprintf("drilled %.3f mm, the board's hole is %.3f mm", got[j].Dia, w.Dia)
							used[j] = true
						}
					}
				}
			}
			rep.Missing++
			rep.add(Finding{Kind: "drill", Error: true, At: w.At, Msg: msg})
			continue
		}
		used[best] = true
		out[i] = &got[best]
		rep.Holes++
	}
	for j, u := range used {
		if !u {
			rep.Extra++
			rep.add(Finding{Kind: "drill", Error: true, At: got[j].At, Msg: fmt.Sprintf("a %.3f mm drill hit the board has no hole for", got[j].Dia)})
		}
	}
	return out
}

// around returns the islands touching the circle of radius r round c
// (just outside it) and the narrowest copper ring from that circle out:
// the copper a plated barrel joins and its annular ring.
func around(ld *layerData, g Grid, c geom.Pt, r float64) ([]int32, float64) {
	const n = 48
	seen := map[int32]bool{}
	var ids []int32
	ring := math.Inf(1)
	start := r + 1.5*g.Res
	for k := 0; k < n; k++ {
		a := 2 * math.Pi * float64(k) / n
		dir := geom.Pt{X: math.Cos(a), Y: math.Sin(a)}
		p := c.Add(dir.Scale(start))
		x, y := g.Px(p)
		id := ld.labels.At(x, y)
		if id < 0 {
			ring = 0
			continue
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
		// Walk out to the copper's edge (up to 5 mm).
		d := start
		for ; d < r+5; d += g.Res / 2 {
			q := c.Add(dir.Scale(d))
			qx, qy := g.Px(q)
			if !ld.bits.At(qx, qy) {
				break
			}
		}
		ring = math.Min(ring, d-r)
	}
	if len(ids) == 0 {
		return nil, 0
	}
	return ids, ring
}

func copperInDisc(b *Bits, g Grid, c geom.Pt, r float64) int {
	if r <= 0 {
		return 0
	}
	x0, y0 := g.Px(geom.Pt{X: c.X - r, Y: c.Y + r})
	x1, y1 := g.Px(geom.Pt{X: c.X + r, Y: c.Y - r})
	n := 0
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if b.At(x, y) && g.Pt(x, y).Dist(c) <= r {
				n++
			}
		}
	}
	return n
}

// outside marks the pixels outside the profile: its artwork's edges are
// drawn one pixel wide (a zero-width outline still closes), and the area
// reached from the grid's border without crossing them is outside.
func outside(im *gerber.Image, g Grid) *Bits {
	wall := Rasterize(im, g)
	for _, o := range im.Objects {
		if o.Clear {
			continue
		}
		for _, c := range o.Shape {
			for i := range c {
				drawLine(wall, g, c[i], c[(i+1)%len(c)])
			}
		}
	}
	// What clear objects erase is no wall.
	var clears []gerber.Object
	for _, o := range im.Objects {
		if o.Clear {
			clears = append(clears, gerber.Object{Shape: o.Shape})
		}
	}
	if len(clears) > 0 {
		erased := Rasterize(&gerber.Image{Objects: clears}, g)
		for i, v := range erased.Pix {
			if v != 0 {
				wall.Pix[i] = 0
			}
		}
	}
	out := newBits(g.W, g.H)
	var stack []int
	push := func(x, y int) {
		if x < 0 || y < 0 || x >= g.W || y >= g.H {
			return
		}
		i := y*g.W + x
		if wall.Pix[i] != 0 || out.Pix[i] != 0 {
			return
		}
		out.Pix[i] = 1
		stack = append(stack, i)
	}
	for x := 0; x < g.W; x++ {
		push(x, 0)
		push(x, g.H-1)
	}
	for y := 0; y < g.H; y++ {
		push(0, y)
		push(g.W-1, y)
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := i%g.W, i/g.W
		push(x+1, y)
		push(x-1, y)
		push(x, y+1)
		push(x, y-1)
	}
	return out
}

func drawLine(b *Bits, g Grid, p, q geom.Pt) {
	n := int(math.Ceil(p.Dist(q)/(g.Res/2))) + 1
	for k := 0; k <= n; k++ {
		t := float64(k) / float64(n)
		x, y := g.Px(geom.Pt{X: p.X + (q.X-p.X)*t, Y: p.Y + (q.Y-p.Y)*t})
		if x >= 0 && y >= 0 && x < b.W && y < b.H {
			b.Pix[y*b.W+x] = 1
		}
	}
}

// overlap counts the pixels set in both, ignoring those next to the
// boundary of out (the outline's own width), and returns one of them.
func overlap(a, out *Bits, g Grid) (int, geom.Pt) {
	n := 0
	var at geom.Pt
	for y := 1; y < g.H-1; y++ {
		for x := 1; x < g.W-1; x++ {
			i := y*g.W + x
			if a.Pix[i] == 0 || out.Pix[i] == 0 {
				continue
			}
			if out.Pix[i-1] == 0 || out.Pix[i+1] == 0 || out.Pix[i-g.W] == 0 || out.Pix[i+g.W] == 0 {
				continue
			}
			if n == 0 {
				at = g.Pt(x, y)
			}
			n++
		}
	}
	return n, at
}
