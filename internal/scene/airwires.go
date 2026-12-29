package scene

import (
	"math"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/poly"
)

// Airwire is an unrouted connection between two points of a signal.
type Airwire struct {
	Signal *eagle.Signal
	A, B   geom.Pt
	// Extent is the copper layer span Eagle stores with the airwire:
	// the first layer both ends share, or the span between their layers.
	Extent [2]int
}

// node is a connection point of a signal: a contact, a wire end or a via.
type node struct {
	at     geom.Pt
	top    bool // reachable from top copper
	bottom bool // reachable from bottom copper
	any    bool // through all layers (pads, vias)
	layer  int  // for wire ends
	shape  geom.Shape
	// joint marks a wire end shared with another wire end on the same
	// layer; Eagle does not anchor airwires there.
	joint bool
}

type dsu struct{ p []int }

func newDSU(n int) *dsu {
	d := &dsu{p: make([]int, n)}
	for i := range d.p {
		d.p[i] = i
	}
	return d
}
func (d *dsu) find(i int) int {
	for d.p[i] != i {
		d.p[i] = d.p[d.p[i]]
		i = d.p[i]
	}
	return i
}
func (d *dsu) union(a, b int) { d.p[d.find(a)] = d.find(b) }

const connEps = 1e-4 // mm; coincident wire ends

// onLayer reports whether a node exists on copper layer l.
func (n *node) onLayer(l int) bool {
	if n.any {
		return true
	}
	if n.layer != 0 {
		return n.layer == l
	}
	return (l == 1 && n.top) || (l == 16 && n.bottom)
}

// Airwires computes the ratsnest of a board: for every signal, the copper
// already present (wires, vias, pads) is grouped into connected pieces, and
// the pieces are joined by a minimum spanning tree of shortest airwires.
// Existing airwires stored in the file (wires on layer 19) are ignored and
// recomputed, as Eagle's RATSNEST does.
func Airwires(b *eagle.Board, sc *Scene) []Airwire { return AirwiresLoose(b, sc, nil) }

// AirwiresLoose is Airwires where wire ends at the points loose gives
// (coordinates in Eagle's units) are no joints: the corners an editing
// session's MOVE made, where Eagle anchors airwires.
func AirwiresLoose(b *eagle.Board, sc *Scene, loose map[[2]eagle.Coord]bool) []Airwire {
	if b == nil || b.Signals == nil {
		return nil
	}
	contacts := map[[2]string]*Contact{}
	for i := range sc.Contacts {
		c := &sc.Contacts[i]
		contacts[[2]string{c.Element, c.Pad}] = c
	}
	var out []Airwire
	for _, sig := range b.Signals.Signals {
		var nodes []node
		for _, it := range sig.Items {
			switch o := it.(type) {
			case *eagle.Contactref:
				if c := contacts[[2]string{o.Element, o.Pad}]; c != nil {
					nodes = append(nodes, node{at: c.At, top: c.Top, bottom: c.Bottom, any: c.Through, shape: c.Shape})
				}
			}
		}
		nContacts := len(nodes)
		type seg struct{ a, b int }
		var segs []seg
		for _, it := range sig.Items {
			switch o := it.(type) {
			case *eagle.Wire:
				if o.Layer < 1 || o.Layer > 16 {
					continue
				}
				i := len(nodes)
				nodes = append(nodes,
					node{at: pt(o.X1, o.Y1), layer: o.Layer},
					node{at: pt(o.X2, o.Y2), layer: o.Layer})
				segs = append(segs, seg{i, i + 1})
			case *eagle.Via:
				nodes = append(nodes, node{at: pt(o.X, o.Y), any: true})
			}
		}
		ends := map[[2]float64]int{}
		key := func(n *node) [2]float64 {
			return [2]float64{math.Round(n.at.X*320000) + float64(n.layer)*1e12, math.Round(n.at.Y * 320000)}
		}
		for i := nContacts; i < len(nodes); i++ {
			if nodes[i].layer != 0 {
				ends[key(&nodes[i])]++
			}
		}
		for i := nContacts; i < len(nodes); i++ {
			if nodes[i].layer == 0 || ends[key(&nodes[i])] < 2 {
				continue
			}
			if !loose[[2]eagle.Coord{eagle.Coord(math.Round(nodes[i].at.X * eagle.UnitsPerMM)), eagle.Coord(math.Round(nodes[i].at.Y * eagle.UnitsPerMM))}] {
				nodes[i].joint = true
			}
		}
		if nContacts < 2 && len(nodes) < 2 {
			continue
		}
		d := newDSU(len(nodes))
		for _, s := range segs {
			d.union(s.a, s.b)
		}
		// Poured polygon copper connects everything inside each island.
		for i := range sc.Items {
			it := &sc.Items[i]
			if it.Owner != sig || it.Unpoured || it.Layer < 1 || it.Layer > 16 {
				continue
			}
			if _, ok := it.Ref.(*eagle.Polygon); !ok {
				continue
			}
			for _, isl := range poly.Islands(it.Shape) {
				first := -1
				for k := range nodes {
					if nodes[k].onLayer(it.Layer) && inside(nodes[k].at, isl.Shape()) {
						if first < 0 {
							first = k
						} else {
							d.union(first, k)
						}
					}
				}
			}
		}
		// Connect coincident points on shared layers, and wire ends that
		// land inside a contact's copper (spatial buckets keep this fast on
		// signals with thousands of points).
		joinNearby(nodes, nContacts, d)
		// Group nodes into pieces; only pieces with a contact or that
		// connect to one matter, but Eagle also draws airwires to stray
		// copper, so every piece takes part.
		pieces := map[int][]int{}
		for i := range nodes {
			r := d.find(i)
			pieces[r] = append(pieces[r], i)
		}
		if len(pieces) < 2 {
			continue
		}
		// Pieces in order of their first node, which keeps results stable.
		var roots []int
		seen := map[int]bool{}
		for i := range nodes {
			if r := d.find(i); !seen[r] {
				seen[r] = true
				roots = append(roots, r)
			}
		}
		// Eagle grows the tree from the node with the largest x+y.
		start := 0
		for i := range nodes {
			a, s := nodes[i].at, nodes[start].at
			if a.X+a.Y > s.X+s.Y+1e-9 || (math.Abs(a.X+a.Y-s.X-s.Y) <= 1e-9 && a.Y > s.Y) {
				start = i
			}
		}
		// Prim's algorithm over pieces with the shortest point distance.
		// Each piece outside the tree keeps its shortest link to the tree,
		// updated as pieces join; ties go to the earliest tree piece, then
		// the earliest piece, then the earliest points, as a full scan in
		// that order would find them.
		type link struct {
			dist  float64
			tree  int // position in the tree of the piece linked to
			i, j  int // the points: in the tree, in the piece
			found bool
		}
		order := map[int]int{} // piece root -> position in roots
		for k, r := range roots {
			order[r] = k
		}
		best := make([]link, len(roots))
		inTree := make([]bool, len(roots))
		joinTree := func(r, pos int) {
			inTree[order[r]] = true
			for k, o := range roots {
				if inTree[k] {
					continue
				}
				for _, i := range pieces[r] {
					if nodes[i].joint {
						continue
					}
					for _, j := range pieces[o] {
						if nodes[j].joint {
							continue
						}
						dd := nodes[i].at.Dist(nodes[j].at)
						if !best[k].found || dd < best[k].dist {
							best[k] = link{dd, pos, i, j, true}
						}
					}
				}
			}
		}
		joinTree(d.find(start), 0)
		for pos := 1; pos < len(roots); pos++ {
			pick := -1
			for k := range roots {
				if inTree[k] || !best[k].found {
					continue
				}
				if b := best[k]; pick < 0 || b.dist < best[pick].dist || b.dist == best[pick].dist && b.tree < best[pick].tree {
					pick = k
				}
			}
			if pick < 0 {
				break // a piece without anchors (a loose wire loop)
			}
			b := best[pick]
			// A wire end on a via (or contact) spans the via's layers.
			widest := func(k int) *node {
				if nodes[k].layer == 0 {
					return &nodes[k]
				}
				for _, o := range pieces[d.find(k)] {
					if nodes[o].layer == 0 && nodes[o].at.Dist(nodes[k].at) <= connEps {
						return &nodes[o]
					}
				}
				return &nodes[k]
			}
			out = append(out, Airwire{Signal: sig, A: nodes[b.i].at, B: nodes[b.j].at, Extent: extent(widest(b.i), widest(b.j))})
			joinTree(roots[pick], pos)
		}
	}
	return out
}

// joinNearby unites points that coincide on a shared layer, and wire ends
// and vias inside a contact's copper (contacts are the first nContacts
// nodes). Points are bucketed by position so that only neighbors are
// compared.
func joinNearby(nodes []node, nContacts int, d *dsu) {
	const cell = 0.5 // mm
	type key [2]int64
	at := func(x, y float64) key { return key{int64(math.Floor(x / cell)), int64(math.Floor(y / cell))} }
	grid := map[key][]int{}
	for i := range nodes {
		k := at(nodes[i].at.X, nodes[i].at.Y)
		grid[k] = append(grid[k], i)
	}
	for i := range nodes {
		k := at(nodes[i].at.X, nodes[i].at.Y)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for _, j := range grid[key{k[0] + dx, k[1] + dy}] {
					if j > i && sharesLayer(&nodes[i], &nodes[j]) && nodes[i].at.Dist(nodes[j].at) <= connEps {
						d.union(i, j)
					}
				}
			}
		}
	}
	for i := 0; i < nContacts; i++ {
		a := &nodes[i]
		if len(a.shape) == 0 {
			continue
		}
		b := a.shape.Bounds()
		lo, hi := at(b.Min.X, b.Min.Y), at(b.Max.X, b.Max.Y)
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for _, j := range grid[key{x, y}] {
					if j >= nContacts && sharesLayer(a, &nodes[j]) && inside(nodes[j].at, a.shape) {
						d.union(i, j)
					}
				}
			}
		}
	}
}

func sharesLayer(a, b *node) bool {
	if a.any || b.any {
		return true
	}
	for l := 1; l <= 16; l++ {
		if a.onLayer(l) && b.onLayer(l) {
			return true
		}
	}
	return false
}

// inside reports whether p lies inside the shape (nonzero rule).
func inside(p geom.Pt, s geom.Shape) bool {
	w := 0
	for _, c := range s {
		for i := range c {
			a, b := c[i], c[(i+1)%len(c)]
			if a.Y <= p.Y {
				if b.Y > p.Y && (b.Sub(a)).Cross(p.Sub(a)) > 0 {
					w++
				}
			} else if b.Y <= p.Y && (b.Sub(a)).Cross(p.Sub(a)) < 0 {
				w--
			}
		}
	}
	return w != 0
}

// AddAirwires appends airwires to the scene on the Unrouted layer (19) as
// one-pixel lines.
func AddAirwires(sc *Scene, aws []Airwire) {
	for _, a := range aws {
		sc.add(Item{Layer: 19, Kind: Hairline, Shape: geom.Shape{geom.Contour{a.A, a.B}}, Ref: a, Owner: a.Signal})
	}
}

// storedAirwire is the item of an airwire stored in a signal (a wire on
// layer 19), drawn as AddAirwires draws those worked out.
func storedAirwire(sig *eagle.Signal, w *eagle.Wire) Item {
	a := Airwire{Signal: sig, A: pt(w.X2, w.Y2), B: pt(w.X1, w.Y1), Extent: [2]int{1, 1}}
	if w.Extent.Set {
		if lo, hi, ok := strings.Cut(w.Extent.V, "-"); ok {
			l, err1 := strconv.Atoi(lo)
			h, err2 := strconv.Atoi(hi)
			if err1 == nil && err2 == nil {
				a.Extent = [2]int{l, h}
			}
		}
	}
	return Item{Layer: 19, Kind: Hairline, Shape: geom.Shape{geom.Contour{a.A, a.B}}, Ref: a, Owner: sig}
}

// RecomputeAirwires replaces the scene's airwires, for example after
// polygons were poured.
func RecomputeAirwires(b *eagle.Board, sc *Scene) {
	if sc.storedAirwires {
		return
	}
	items := sc.Items[:0]
	for _, it := range sc.Items {
		if _, ok := it.Ref.(Airwire); ok {
			continue
		}
		items = append(items, it)
	}
	sc.Items = items
	AddAirwires(sc, Airwires(b, sc))
}

// span returns the lowest and highest copper layer a node exists on.
func (n *node) span() (int, int) {
	switch {
	case n.layer != 0:
		return n.layer, n.layer
	case n.any || (n.top && n.bottom):
		return 1, 16
	case n.bottom:
		return 16, 16
	}
	return 1, 1
}

// extent is the layer span of an airwire between two nodes.
func extent(a, b *node) [2]int {
	a1, a2 := a.span()
	b1, b2 := b.span()
	lo, hi := max(a1, b1), min(a2, b2)
	if lo <= hi {
		return [2]int{lo, lo}
	}
	return [2]int{min(a1, b1), max(a1, b1)}
}

// SignalPieces groups a signal's contact references, tracks and vias into
// the pieces that hang together: by their copper and by the airwires
// stored in the signal (wires on layer 19), which Eagle counts as
// connections when a DELETE splits a signal. The pieces come in the order
// of their first item; polygons and the airwires are in none.
func SignalPieces(sc *Scene, sig *eagle.Signal) [][]eagle.Elem {
	contacts := map[[2]string]*Contact{}
	for i := range sc.Contacts {
		c := &sc.Contacts[i]
		contacts[[2]string{c.Element, c.Pad}] = c
	}
	var nodes []node
	var owner []eagle.Elem
	for _, it := range sig.Items {
		if o, ok := it.(*eagle.Contactref); ok {
			n := node{any: true}
			if c := contacts[[2]string{o.Element, o.Pad}]; c != nil {
				n = node{at: c.At, top: c.Top, bottom: c.Bottom, any: c.Through, shape: c.Shape}
			} else {
				n.at = geom.Pt{X: math.Inf(1), Y: float64(len(nodes))}
			}
			nodes, owner = append(nodes, n), append(owner, it)
		}
	}
	nContacts := len(nodes)
	d := newDSU(2*len(sig.Items) + nContacts)
	for _, it := range sig.Items {
		switch o := it.(type) {
		case *eagle.Wire:
			if o.Layer < 1 || o.Layer > 16 {
				continue
			}
			i := len(nodes)
			nodes = append(nodes, node{at: pt(o.X1, o.Y1), layer: o.Layer}, node{at: pt(o.X2, o.Y2), layer: o.Layer})
			owner = append(owner, it, it)
			d.union(i, i+1)
		case *eagle.Via:
			nodes, owner = append(nodes, node{at: pt(o.X, o.Y), any: true}), append(owner, it)
		}
	}
	joinNearby(nodes, nContacts, d)
	// An airwire joins what lies at its two ends.
	at := func(p geom.Pt) int {
		for i := range nodes {
			if nodes[i].at.Dist(p) <= 1e-3 {
				return i
			}
		}
		return -1
	}
	for _, it := range sig.Items {
		if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 {
			if a, b := at(pt(w.X1, w.Y1)), at(pt(w.X2, w.Y2)); a >= 0 && b >= 0 {
				d.union(a, b)
			}
		}
	}
	index := map[int]int{}
	var out [][]eagle.Elem
	// In the order of the signal's items.
	for _, it := range sig.Items {
		for i := range nodes {
			if owner[i] != it {
				continue
			}
			r := d.find(i)
			k, ok := index[r]
			if !ok {
				k = len(out)
				index[r] = k
				out = append(out, nil)
			}
			out[k] = append(out[k], it)
			break
		}
	}
	return out
}
