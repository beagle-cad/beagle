package autoroute

import (
	"math"
	"sort"

	"beagle/internal/geom"
)

// A Delaunay triangulation of points (incremental insertion with edge
// flips), for the topological TopRouter (topo.go). Triangles are counter
// clockwise; n[i] is the triangle across the edge opposite v[i] (-1: none).

type dtri struct {
	v    [3]int32
	n    [3]int32
	dead bool
}

type delaunay struct {
	pts   []geom.Pt
	tris  []dtri
	super int32 // the first of the three super triangle points
	last  int32 // where the next point location starts
}

func orient(a, b, c geom.Pt) float64 {
	return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)
}

// incircle > 0 when d lies inside the circle through a, b, c (counter
// clockwise).
func incircle(a, b, c, d geom.Pt) float64 {
	adx, ady := a.X-d.X, a.Y-d.Y
	bdx, bdy := b.X-d.X, b.Y-d.Y
	cdx, cdy := c.X-d.X, c.Y-d.Y
	ad := adx*adx + ady*ady
	bd := bdx*bdx + bdy*bdy
	cd := cdx*cdx + cdy*cdy
	return adx*(bdy*cd-bd*cdy) - ady*(bdx*cd-bd*cdx) + ad*(bdx*cdy-bdy*cdx)
}

// triangulate builds the Delaunay triangulation of pts (duplicates should
// be removed first). The triangles touching the super triangle's points
// (index >= super) are kept; callers skip them.
func triangulate(pts []geom.Pt) *delaunay {
	d := &delaunay{}
	bb := geom.EmptyRect()
	for _, p := range pts {
		bb = bb.Extend(p)
	}
	if bb.Empty() {
		bb = geom.Rect{Max: geom.Pt{X: 1, Y: 1}}
	}
	c := geom.Pt{X: (bb.Min.X + bb.Max.X) / 2, Y: (bb.Min.Y + bb.Max.Y) / 2}
	s := math.Max(bb.Max.X-bb.Min.X, bb.Max.Y-bb.Min.Y) + 1
	d.pts = append(d.pts, pts...)
	d.super = int32(len(d.pts))
	d.pts = append(d.pts,
		geom.Pt{X: c.X - 20*s, Y: c.Y - 20*s},
		geom.Pt{X: c.X + 20*s, Y: c.Y - 20*s},
		geom.Pt{X: c.X, Y: c.Y + 20*s})
	d.tris = append(d.tris, dtri{v: [3]int32{d.super, d.super + 1, d.super + 2}, n: [3]int32{-1, -1, -1}})
	// Insert in buckets, row by row and back again, so that each point is
	// found near the last.
	order := make([]int, len(pts))
	for i := range order {
		order[i] = i
	}
	cell := math.Max(s/math.Sqrt(float64(len(pts))+1), 1e-3)
	key := func(p geom.Pt) (int, int) {
		return int((p.Y - bb.Min.Y) / cell), int((p.X - bb.Min.X) / cell)
	}
	sort.Slice(order, func(i, j int) bool {
		ri, ci := key(pts[order[i]])
		rj, cj := key(pts[order[j]])
		if ri != rj {
			return ri < rj
		}
		if ri%2 == 1 {
			return ci > cj
		}
		return ci < cj
	})
	for _, i := range order {
		d.insert(int32(i))
	}
	return d
}

// locate finds the triangle holding p, and whether p lies on one of its
// edges (the index of the vertex opposite, else -1).
func (d *delaunay) locate(p geom.Pt) (int32, int) {
	t := d.last
	if d.tris[t].dead {
		for i := range d.tris {
			if !d.tris[i].dead {
				t = int32(i)
				break
			}
		}
	}
	prev := int32(-1)
	for steps := 0; steps < 4*len(d.tris)+16; steps++ {
		tr := &d.tris[t]
		moved := false
		on := -1
		// Start at a different edge each step, so that the walk can't
		// circle.
		for k := 0; k < 3; k++ {
			i := (k + steps) % 3
			a, b := d.pts[tr.v[(i+1)%3]], d.pts[tr.v[(i+2)%3]]
			o := orient(a, b, p)
			scale := math.Max(1e-9, a.Dist(b))
			if o < -1e-12*scale {
				if n := tr.n[i]; n >= 0 && n != prev {
					prev, t, moved = t, n, true
					break
				} else if n >= 0 {
					prev, t, moved = t, n, true
					break
				}
			} else if o <= 1e-12*scale {
				on = i
			}
		}
		if !moved {
			return t, on
		}
	}
	return t, -1
}

func (d *delaunay) setNeighbor(t, old, nw int32) {
	if t < 0 {
		return
	}
	tr := &d.tris[t]
	for i := range tr.n {
		if tr.n[i] == old {
			tr.n[i] = nw
			return
		}
	}
}

func (d *delaunay) insert(pi int32) {
	p := d.pts[pi]
	t, on := d.locate(p)
	tr := d.tris[t]
	// A point already there.
	for _, v := range tr.v {
		if d.pts[v].Dist(p) < 1e-7 {
			return
		}
	}
	var stack [][2]int32
	if on < 0 {
		a, b, c := tr.v[0], tr.v[1], tr.v[2]
		na, nb, nc := tr.n[0], tr.n[1], tr.n[2]
		t1, t2 := int32(len(d.tris)), int32(len(d.tris)+1)
		d.tris[t] = dtri{v: [3]int32{pi, b, c}, n: [3]int32{na, t1, t2}}
		d.tris = append(d.tris,
			dtri{v: [3]int32{pi, c, a}, n: [3]int32{nb, t2, t}},
			dtri{v: [3]int32{pi, a, b}, n: [3]int32{nc, t, t1}})
		d.setNeighbor(nb, t, t1)
		d.setNeighbor(nc, t, t2)
		stack = append(stack, [2]int32{t, 0}, [2]int32{t1, 0}, [2]int32{t2, 0})
		d.last = t
	} else {
		i := on
		a, b, c := tr.v[i], tr.v[(i+1)%3], tr.v[(i+2)%3]
		ab, ac := tr.n[(i+1)%3], tr.n[(i+2)%3] // across c-a, across a-b
		u := tr.n[i]
		t1 := int32(len(d.tris))
		if u < 0 {
			d.tris[t] = dtri{v: [3]int32{a, b, pi}, n: [3]int32{-1, t1, ac}}
			d.tris = append(d.tris, dtri{v: [3]int32{a, pi, c}, n: [3]int32{-1, ab, t}})
			d.setNeighbor(ab, t, t1)
			stack = append(stack, [2]int32{t, 2}, [2]int32{t1, 1})
		} else {
			ur := d.tris[u]
			j := 0
			for ur.n[j] != t {
				j++
			}
			dv := ur.v[j]
			bc, bb := ur.n[(j+1)%3], ur.n[(j+2)%3] // across b-d, across d-c
			u1 := t1 + 1
			d.tris[t] = dtri{v: [3]int32{a, b, pi}, n: [3]int32{u1, t1, ac}}
			d.tris[u] = dtri{v: [3]int32{dv, c, pi}, n: [3]int32{t1, u1, bb}}
			d.tris = append(d.tris,
				dtri{v: [3]int32{a, pi, c}, n: [3]int32{u, ab, t}},
				dtri{v: [3]int32{dv, pi, b}, n: [3]int32{t, bc, u}})
			d.setNeighbor(ab, t, t1)
			d.setNeighbor(bc, u, u1)
			stack = append(stack, [2]int32{t, 2}, [2]int32{t1, 1}, [2]int32{u, 2}, [2]int32{u1, 1})
		}
		d.last = t
	}
	for len(stack) > 0 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		t, i := e[0], int(e[1])
		tr := d.tris[t]
		u := tr.n[i]
		if u < 0 {
			continue
		}
		ur := d.tris[u]
		j := 0
		for j < 3 && ur.n[j] != t {
			j++
		}
		if j == 3 {
			continue
		}
		pv, b, c := tr.v[i], tr.v[(i+1)%3], tr.v[(i+2)%3]
		dv := ur.v[j]
		if incircle(d.pts[pv], d.pts[b], d.pts[c], d.pts[dv]) <= 0 {
			continue
		}
		// The flipped edge p-d must lie inside the quadrilateral.
		if orient(d.pts[pv], d.pts[b], d.pts[dv]) <= 0 || orient(d.pts[pv], d.pts[dv], d.pts[c]) <= 0 {
			continue
		}
		a1, a2 := tr.n[(i+1)%3], tr.n[(i+2)%3] // across c-p, across p-b
		b1, b2 := ur.n[(j+1)%3], ur.n[(j+2)%3] // across b-d, across d-c
		d.tris[t] = dtri{v: [3]int32{pv, b, dv}, n: [3]int32{b1, u, a2}}
		d.tris[u] = dtri{v: [3]int32{pv, dv, c}, n: [3]int32{b2, a1, t}}
		d.setNeighbor(b1, u, t)
		d.setNeighbor(a1, t, u)
		stack = append(stack, [2]int32{t, 0}, [2]int32{u, 0})
	}
}
