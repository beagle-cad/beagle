package editor

import (
	"beagle/internal/command"
	"beagle/internal/eagle"
)

func init() {
	register("POLYGONIZE", func(e *Editor) Command { return &polygonizeCmd{} })
}

// polygonizeCmd turns a closed chain of wires into a polygon, or a
// polygon into wires. With Alt the originals are kept (Eagle then asks
// for the layer of the new object; Beagle keeps the layer).
type polygonizeCmd struct{}

func (c *polygonizeCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }

func (c *polygonizeCmd) Click(e *Editor, cl Click) error {
	h, ok := e.Pick(cl.Pos, func(r Ref) bool {
		switch o := r.Obj.(type) {
		case *eagle.Wire:
			return o.Layer != 19 && r.Items != nil && e.refVisible(r)
		case *eagle.Polygon:
			return r.Items != nil && e.refVisible(r)
		}
		return false
	})
	if !ok {
		return nil
	}
	switch o := h.Obj.(type) {
	case *eagle.Wire:
		e.wiresToPolygon(h.Ref, o, cl.Alt)
	case *eagle.Polygon:
		e.polygonToWires(h.Ref, o, cl.Alt)
	}
	return nil
}

func (c *polygonizeCmd) End(e *Editor) error { return nil }

// wiresToPolygon replaces the closed chain of wires through w (in the
// same net segment, signal or plain list, on the same layer) by a
// polygon. Wires hanging off the loop are left alone; anything else
// (open chains, branching loops) is not converted.
func (e *Editor) wiresToPolygon(r Ref, w *eagle.Wire, keep bool) {
	type end struct{ x, y eagle.Coord }
	var wires []*eagle.Wire
	for _, it := range *r.Items {
		if v, ok := it.(*eagle.Wire); ok && v.Layer == w.Layer {
			wires = append(wires, v)
		}
	}
	ends := func(v *eagle.Wire) [2]end { return [2]end{{v.X1, v.Y1}, {v.X2, v.Y2}} }
	at := map[end][]*eagle.Wire{}
	for _, v := range wires {
		for _, p := range ends(v) {
			at[p] = append(at[p], v)
		}
	}
	// The wires connected to w.
	in := map[*eagle.Wire]bool{w: true}
	for queue := []*eagle.Wire{w}; len(queue) > 0; queue = queue[1:] {
		for _, p := range ends(queue[0]) {
			for _, v := range at[p] {
				if !in[v] {
					in[v] = true
					queue = append(queue, v)
				}
			}
		}
	}
	// Prune dangling wires until only loops remain.
	degree := func(p end) int {
		n := 0
		for _, v := range at[p] {
			if in[v] {
				n++
			}
		}
		return n
	}
	for changed := true; changed; {
		changed = false
		for v := range in {
			e0 := ends(v)
			if e0[0] == e0[1] || degree(e0[0]) < 2 || degree(e0[1]) < 2 {
				delete(in, v)
				changed = true
			}
		}
	}
	if !in[w] {
		return
	}
	for v := range in {
		for _, p := range ends(v) {
			if degree(p) != 2 {
				return
			}
		}
	}
	// Walk the loop starting with w in its direction.
	var verts []*eagle.Vertex
	cur, from := w, end{w.X1, w.Y1}
	for {
		e0 := ends(cur)
		to, curve := e0[1], cur.Curve
		if from != e0[0] {
			to, curve = e0[0], -cur.Curve
		}
		v := eagle.NewVertex()
		v.X, v.Y, v.Curve = from.x, from.y, curve
		verts = append(verts, v)
		var next *eagle.Wire
		for _, x := range at[to] {
			if in[x] && x != cur {
				next = x
			}
		}
		if next == nil || next == w {
			break
		}
		cur, from = next, to
	}
	if len(verts) != len(in) || len(verts) < 3 {
		return
	}
	// Eagle starts the vertex list one before the lowest-leftmost vertex.
	low := 0
	for i, v := range verts {
		if v.X < verts[low].X || (v.X == verts[low].X && v.Y < verts[low].Y) {
			low = i
		}
	}
	n := len(verts)
	start := (low + n - 1) % n
	verts = append(verts[start:], verts[:start]...)

	e.Change()
	p := eagle.NewPolygon()
	p.Width, p.Layer, p.Vertexes = w.Width, w.Layer, verts
	if _, ok := r.Owner.(*eagle.Signal); ok {
		// Eagle gives the new signal polygon rank 0 and writes it, unlike
		// the usual rank 1, which a missing attribute (Rank 0 in Beagle's
		// model) stands for in signals.
		p.Extra = append(p.Extra, eagle.Attr{Name: "rank", Value: "0"})
	}
	if !keep {
		for v := range in {
			removeItem(r.Items, v)
		}
	}
	*r.Items = append(*r.Items, p)
	if _, ok := r.Owner.(*eagle.Signal); ok {
		e.ratsDirty = true
	}
}

// polygonToWires replaces a polygon by wires along its outline, one per
// edge, with the polygon's width and layer.
func (e *Editor) polygonToWires(r Ref, p *eagle.Polygon, keep bool) {
	vs := p.Vertexes
	if len(vs) < 2 {
		return
	}
	e.Change()
	if !keep {
		removeItem(r.Items, p)
	}
	for i, v := range vs {
		n := vs[(i+1)%len(vs)]
		w := eagle.NewWire()
		w.X1, w.Y1, w.X2, w.Y2 = v.X, v.Y, n.X, n.Y
		w.Width, w.Layer, w.Curve = p.Width, p.Layer, v.Curve
		*r.Items = append(*r.Items, w)
	}
	if _, ok := r.Owner.(*eagle.Signal); ok {
		e.ratsDirty = true
	}
}
