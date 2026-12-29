package editor

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// Properties Eagle 9.6.1 shows that need more than a field: a net's Allocation (where it lies in the sheets' frames), a polygon's
// edge, a bus's alias and nets.

// frameGrid is a drawing frame's grid of columns and rows, inside its
// borders.
type frameGrid struct {
	area       geom.Rect
	cols, rows int
}

// cell is the grid cell of a point: its row letter (A at the top) and
// column number (1 at the left).
func (g frameGrid) cell(p geom.Pt) (row, col int, ok bool) {
	if !g.area.Contains(p) || g.cols < 1 || g.rows < 1 {
		return 0, 0, false
	}
	col = int((p.X-g.area.Min.X)/(g.area.W()/float64(g.cols))) + 1
	row = int((g.area.Max.Y-p.Y)/(g.area.H()/float64(g.rows))) + 1
	return min(row, g.rows), min(col, g.cols), true
}

// sheetFrames are the frames of a sheet: its own and those of the parts
// placed on it (a frame symbol).
func (e *Editor) sheetFrames(sh *eagle.Sheet) []frameGrid {
	var out []frameGrid
	add := func(f *eagle.Frame, t geom.Xform) {
		a, b := t.Apply(pt(f.X1, f.Y1)), t.Apply(pt(f.X2, f.Y2))
		r := geom.Rect{Min: geom.Pt{X: math.Min(a.X, b.X), Y: math.Min(a.Y, b.Y)}, Max: geom.Pt{X: math.Max(a.X, b.X), Y: math.Max(a.Y, b.Y)}}
		bd := scene.FrameBorder
		if f.BorderLeft {
			r.Min.X += bd
		}
		if f.BorderRight {
			r.Max.X -= bd
		}
		if f.BorderBottom {
			r.Min.Y += bd
		}
		if f.BorderTop {
			r.Max.Y -= bd
		}
		out = append(out, frameGrid{area: r, cols: f.Columns, rows: f.Rows})
	}
	if sh.Plain != nil {
		for _, it := range sh.Plain.Items {
			if f, ok := it.(*eagle.Frame); ok {
				add(f, geom.Identity)
			}
		}
	}
	if sh.Instances != nil {
		for _, in := range sh.Instances.Instances {
			sym := e.instanceSymbol(in)
			if sym == nil {
				continue
			}
			for _, it := range sym.Items {
				if f, ok := it.(*eagle.Frame); ok {
					add(f, geom.Placement(in.X.MM(), in.Y.MM(), in.Rot.Mirror, in.Rot.Angle))
				}
			}
		}
	}
	return out
}

// rangeText is Eagle's "B..C", "B" or "".
func rangeText(lo, hi int, letter bool) string {
	s := func(n int) string {
		if letter {
			return string(rune('A' + n - 1))
		}
		return strconv.Itoa(n)
	}
	switch {
	case lo == 0:
		return ""
	case lo == hi:
		return s(lo)
	}
	return s(lo) + ".." + s(hi)
}

// NetAllocation is a net's Allocation in the Properties dialog: for each
// sheet holding it, the sheet's number and the rows and columns of its
// frame the net's wires reach ("1", "B..C", "3..7"; no frame: empty).
func (e *Editor) NetAllocation(name string) [][3]string {
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return nil
	}
	var out [][3]string
	for i, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		var pts []geom.Pt
		for _, n := range sh.Nets.Nets {
			if n.Name != name {
				continue
			}
			for _, seg := range n.Segments {
				for _, it := range seg.Items {
					if w, ok := it.(*eagle.Wire); ok {
						pts = append(pts, pt(w.X1, w.Y1), pt(w.X2, w.Y2))
					}
				}
			}
		}
		if len(pts) == 0 {
			continue
		}
		row := [3]string{strconv.Itoa(i + 1)}
		frames := e.sheetFrames(sh)
		// The frame the net lies in (the first that holds one of its
		// points).
		for _, g := range frames {
			r0, r1, c0, c1 := 0, 0, 0, 0
			for _, p := range pts {
				r, c, ok := g.cell(p)
				if !ok {
					continue
				}
				if r0 == 0 || r < r0 {
					r0 = r
				}
				r1 = max(r1, r)
				if c0 == 0 || c < c0 {
					c0 = c
				}
				c1 = max(c1, c)
			}
			if r0 != 0 {
				row[1], row[2] = rangeText(r0, r1, true), rangeText(c0, c1, false)
				break
			}
		}
		out = append(out, row)
	}
	return out
}

// setPropPoint notes where INFO picked the object whose Properties are
// shown (a polygon's edge is the one nearest it).
func (e *Editor) setPropPoint(p geom.Pt) { e.propPoint, e.propPointSet = p, true }

// PropertiesEdge is the edge of a polygon whose Properties are shown (the
// one nearest where INFO picked it), from vertex i to the next.
func (e *Editor) PropertiesEdge(o *eagle.Polygon) (int, bool) { return e.polygonEdge(o) }

// polygonEdge is the index of the polygon's edge nearest the point INFO
// picked it at (its vertex and the next).
func (e *Editor) polygonEdge(o *eagle.Polygon) (int, bool) {
	n := len(o.Vertexes)
	if !e.propPointSet || n < 2 {
		return 0, false
	}
	best, bd := -1, math.Inf(1)
	for i, v := range o.Vertexes {
		w := o.Vertexes[(i+1)%n]
		if d := geom.SegmentDist(e.propPoint, pt(v.X, v.Y), pt(w.X, w.Y)); d < bd {
			best, bd = i, d
		}
	}
	return best, best >= 0
}

// polygonEdgeProperties are a polygon's properties picked at an edge, as
// Eagle's "Polygon Edge": the edge's ends, length and angle, the
// polygon's width, style and cap (fixed), layer, the edge's curve, Locked.
func (l *propList) polygonEdge(o *eagle.Polygon, i int) {
	n := len(o.Vertexes)
	a, b := o.Vertexes[i], o.Vertexes[(i+1)%n]
	l.xy("From", &a.X, &a.Y)
	l.xy("To", &b.X, &b.Y)
	l.wireGeometry(&eagle.Wire{X1: a.X, Y1: a.Y, X2: b.X, Y2: b.Y})
	l.length("Width", &o.Width, false, l.e.UnitLengths(WidthsMM)...)
	l.add(Property{Name: "Style", Value: "continuous", ReadOnly: true, Choices: wireStyles})
	l.add(Property{Name: "Cap", Value: "round", ReadOnly: true, Choices: wireCaps})
	l.layer(&o.Layer)
	l.add(Property{Name: "Curve", Value: formatNumber(a.Curve), set: func(e *Editor, v string) error {
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil || f <= -360 || f >= 360 {
			return fmt.Errorf("Curve: %q is not an angle between -360 and 360", v)
		}
		a.Curve = f
		return nil
	}})
}

// BusParts splits a bus name into its alias and specification
// ("DATA:D[0..7]": "DATA", "D[0..7]").
func BusParts(name string) (alias, spec string) {
	if i := strings.IndexByte(name, ':'); i >= 0 {
		return name[:i], name[i+1:]
	}
	return "", name
}

// BusName joins an alias and a specification.
func BusName(alias, spec string) string {
	if alias = strings.TrimSpace(alias); alias != "" {
		return alias + ":" + strings.TrimSpace(spec)
	}
	return strings.TrimSpace(spec)
}

// BusMembers are the nets a bus specification holds, in order.
func BusMembers(spec string) []string { return busMembers(spec) }

// BusPrefixed reports whether every part of a specification starts with
// the alias and "_" (Eagle's Prefix Nets).
func BusPrefixed(alias, spec string) bool {
	if alias == "" {
		return false
	}
	for _, p := range strings.Split(spec, ",") {
		if p = strings.TrimSpace(p); p != "" && !strings.HasPrefix(strings.TrimPrefix(p, "!"), alias+"_") {
			return false
		}
	}
	return true
}

// BusSetPrefix puts the alias and "_" before each part of a
// specification, or takes it away (Prefix Nets checked or not).
func BusSetPrefix(alias, spec string, on bool) string {
	var parts []string
	for _, p := range strings.Split(spec, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		bang := strings.HasPrefix(p, "!")
		p = strings.TrimPrefix(p, "!")
		if on && alias != "" && !strings.HasPrefix(p, alias+"_") {
			p = alias + "_" + p
		}
		if !on && alias != "" {
			p = strings.TrimPrefix(p, alias+"_")
		}
		if bang {
			p = "!" + p
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, ",")
}

// SchematicNets are the names of the schematic's nets in the drawing's
// order (sheet by sheet, each once), as Eagle's bus Properties list them
// (K1, K2, ... K10 as in the file).
func (e *Editor) SchematicNets() []string {
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			if !seen[n.Name] {
				seen[n.Name] = true
				out = append(out, n.Name)
			}
		}
	}
	return out
}

// NaturalLess compares names with their numbers as numbers (Eagle's
// lists: K2 before K10, 7401N before 74132N).
func NaturalLess(a, b string) bool {
	for a != "" && b != "" {
		da, db := digits(a), digits(b)
		if da > 0 && db > 0 {
			na, _ := strconv.Atoi(a[:da])
			nb, _ := strconv.Atoi(b[:db])
			if na != nb {
				return na < nb
			}
			a, b = a[da:], b[db:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}
