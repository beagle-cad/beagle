package export

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// STEP writes a board as a STEP file (ISO 10303-21, AP214), Beagle's own
// EXPORTSTEP: Eagle 9.6.1 sends the board to Autodesk's cloud for this,
// which Beagle leaves out, so the model is made here. The board is its
// outline (the closed Dimension paths: the outer ones solid, those inside
// them cut out) extruded to the layer setup's thickness, with its drilled
// holes (pads, vias, holes) as cylinders; each part is a box over its
// footprint (its pads and its Place and Docu drawings), as high as its
// HEIGHT attribute says (mm) or else 1 mm for an SMD part and 3 mm for a
// through-hole one, on the board's top or under its bottom. Holes that
// would touch the outline or another hole are left out, so every solid is
// valid. Lengths are in mm, the board's bottom at z = 0.
func STEP(e *eagle.Eagle, name string, now time.Time) ([]byte, error) {
	d := e.Drawing
	if d == nil || d.Board == nil {
		return nil, errors.New("EXPORTSTEP: not a board")
	}
	sc := scene.Board(e, scene.BoardOptions{})
	var loops []geom.Contour
	for _, p := range scene.OutlinePaths(sc) {
		if len(p) < 4 || !p[0].Eq(p[len(p)-1], 1e-6) {
			continue
		}
		c := geom.Contour(append([]geom.Pt(nil), p[:len(p)-1]...))
		if math.Abs(c.Area()) > 1e-6 {
			loops = append(loops, c)
		}
	}
	if len(loops) == 0 {
		return nil, errors.New("EXPORTSTEP: the board has no closed outline in the Dimension layer")
	}
	r := rules.New()
	if d.Board.Designrules != nil {
		r = rules.FromEagle(d.Board.Designrules)
	}
	rows, _ := rules.Stack(string(r.Get("layerSetup")), string(r.Get("mtCopper")), string(r.Get("mtIsolate")))
	thick := rules.Thickness(rows)
	if thick <= 0 {
		thick = 1.6
	}
	w := newStepWriter()
	// The board: each outline at an even depth of nesting is a solid,
	// those directly inside it its cut-outs.
	depth := make([]int, len(loops))
	parent := make([]int, len(loops))
	for i := range loops {
		parent[i] = -1
		for j := range loops {
			if i != j && pointIn(loops[i][0], loops[j]) && math.Abs(loops[j].Area()) > math.Abs(loops[i].Area()) {
				depth[i]++
				if parent[i] < 0 || math.Abs(loops[j].Area()) < math.Abs(loops[parent[i]].Area()) {
					parent[i] = j
				}
			}
		}
	}
	var placed []circle
	for i, outer := range loops {
		if depth[i]%2 != 0 {
			continue
		}
		var cuts []geom.Contour
		for j := range loops {
			if parent[j] == i && depth[j] == depth[i]+1 {
				cuts = append(cuts, ccw(loops[j], false))
			}
		}
		outer = ccw(outer, true)
		var holes []circle
		for _, h := range sc.Drills {
			c := circle{h.At, h.Dia / 2}
			if c.r > 0 && c.fits(outer, cuts, placed) {
				holes = append(holes, c)
				placed = append(placed, c)
			}
		}
		w.prism("Board", outer, cuts, holes, 0, thick, boardColor)
	}
	// The parts.
	if d.Board.Elements != nil {
		for _, el := range d.Board.Elements.Elements {
			box, smdOnly, ok := partBox(sc, el)
			if !ok {
				continue
			}
			h := 3.0
			if smdOnly {
				h = 1.0
			}
			for _, a := range el.Attributes {
				if strings.EqualFold(a.Name, "HEIGHT") {
					if v, err := strconv.ParseFloat(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(a.Value.Or(""))), "mm"), 64); err == nil && v > 0 {
						h = v
					}
				}
			}
			z0, z1 := thick, thick+h
			if el.Rot.Mirror {
				z0, z1 = -h, 0
			}
			rect := geom.Contour{box.Min, {X: box.Max.X, Y: box.Min.Y}, box.Max, {X: box.Min.X, Y: box.Max.Y}}
			w.prism(el.Name, rect, nil, nil, z0, z1, partColor)
		}
	}
	return w.finish(name, now), nil
}

// partBox is the footprint of a part: the extent of its pads, SMDs and
// Place and Docu drawings, without its texts.
func partBox(sc *scene.Scene, el *eagle.Element) (geom.Rect, bool, bool) {
	r := geom.EmptyRect()
	pads, smds := 0, 0
	for i := range sc.Items {
		it := &sc.Items[i]
		if it.Owner != el || it.TextSize > 0 {
			continue
		}
		switch it.Ref.(type) {
		case *eagle.Pad:
			pads++
		case *eagle.Smd:
			smds++
		default:
			switch it.Layer {
			case 21, 22, 51, 52:
			default:
				continue
			}
		}
		if b := it.Shape.Bounds(); !b.Empty() {
			r = r.Union(b)
		}
	}
	if r.Empty() || r.Max.X-r.Min.X < 1e-3 || r.Max.Y-r.Min.Y < 1e-3 {
		return r, false, false
	}
	return r, pads == 0 && smds > 0, true
}

// ccw orients a contour counterclockwise (outer) or clockwise (a hole),
// seen from above.
func ccw(c geom.Contour, outer bool) geom.Contour {
	if (c.Area() > 0) != outer {
		return c.Reversed()
	}
	return c
}

// pointIn reports whether p is inside a contour (even-odd).
func pointIn(p geom.Pt, c geom.Contour) bool {
	in := false
	for i, j := 0, len(c)-1; i < len(c); j, i = i, i+1 {
		a, b := c[i], c[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// edgeDist is the distance from p to a contour's nearest edge.
func edgeDist(c geom.Contour, p geom.Pt) float64 {
	d := math.Inf(1)
	for i := range c {
		a, b := c[i], c[(i+1)%len(c)]
		dx, dy := b.X-a.X, b.Y-a.Y
		t := 0.0
		if l := dx*dx + dy*dy; l > 0 {
			t = math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l))
		}
		d = math.Min(d, math.Hypot(p.X-a.X-t*dx, p.Y-a.Y-t*dy))
	}
	return d
}

type circle struct {
	at geom.Pt
	r  float64
}

// fits reports whether a hole lies inside the outline, clear of its
// cut-outs, its edges and the holes taken already.
func (c circle) fits(outer geom.Contour, cuts []geom.Contour, taken []circle) bool {
	const gap = 0.01
	if !pointIn(c.at, outer) {
		return false
	}
	for _, k := range append([]geom.Contour{outer}, cuts...) {
		if edgeDist(k, c.at) <= c.r+gap {
			return false
		}
	}
	for _, k := range cuts {
		if pointIn(c.at, k) {
			return false
		}
	}
	for _, t := range taken {
		if t.at.Dist(c.at) <= t.r+c.r+gap {
			return false
		}
	}
	return true
}

var (
	boardColor = [3]float64{0.08, 0.38, 0.16}
	partColor  = [3]float64{0.2, 0.2, 0.22}
)

// stepWriter collects a STEP file's entities.
type stepWriter struct {
	b      bytes.Buffer
	n      int
	solids []int
	styles []int
	ctx    int
}

func newStepWriter() *stepWriter {
	w := &stepWriter{}
	mm := w.add("(LENGTH_UNIT() NAMED_UNIT(*) SI_UNIT(.MILLI.,.METRE.))")
	rad := w.add("(NAMED_UNIT(*) PLANE_ANGLE_UNIT() SI_UNIT($,.RADIAN.))")
	sr := w.add("(NAMED_UNIT(*) SI_UNIT($,.STERADIAN.) SOLID_ANGLE_UNIT())")
	unc := w.add(fmt.Sprintf("UNCERTAINTY_MEASURE_WITH_UNIT(LENGTH_MEASURE(1.E-07),#%d,'distance_accuracy_value','confusion accuracy')", mm))
	w.ctx = w.add(fmt.Sprintf("(GEOMETRIC_REPRESENTATION_CONTEXT(3) GLOBAL_UNCERTAINTY_ASSIGNED_CONTEXT((#%d)) GLOBAL_UNIT_ASSIGNED_CONTEXT((#%d,#%d,#%d)) REPRESENTATION_CONTEXT('Context #1','3D Context with UNIT and UNCERTAINTY'))", unc, mm, rad, sr))
	return w
}

func (w *stepWriter) add(s string) int {
	w.n++
	fmt.Fprintf(&w.b, "#%d=%s;\n", w.n, s)
	return w.n
}

// num writes a real as STEP wants it (always with a point).
func num(v float64) string {
	if math.Abs(v) < 1e-12 {
		v = 0
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.ContainsAny(s, ".") {
		s += "."
	}
	return s
}

func stepString(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\'':
			b.WriteString("''")
		case r == '\\':
			b.WriteString(`\\`)
		case r < 32 || r > 126:
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (w *stepWriter) point(x, y, z float64) int {
	return w.add(fmt.Sprintf("CARTESIAN_POINT('',(%s,%s,%s))", num(x), num(y), num(z)))
}

func (w *stepWriter) dir(x, y, z float64) int {
	return w.add(fmt.Sprintf("DIRECTION('',(%s,%s,%s))", num(x), num(y), num(z)))
}

func (w *stepWriter) axis(x, y, z, nx, ny, nz, rx, ry, rz float64) int {
	return w.add(fmt.Sprintf("AXIS2_PLACEMENT_3D('',#%d,#%d,#%d)", w.point(x, y, z), w.dir(nx, ny, nz), w.dir(rx, ry, rz)))
}

func (w *stepWriter) vertex(p [3]float64) int {
	return w.add(fmt.Sprintf("VERTEX_POINT('',#%d)", w.point(p[0], p[1], p[2])))
}

// lineEdge is a straight edge from vertex a (at pa) to b (at pb).
func (w *stepWriter) lineEdge(a, b int, pa, pb [3]float64) int {
	dx, dy, dz := pb[0]-pa[0], pb[1]-pa[1], pb[2]-pa[2]
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	v := w.add(fmt.Sprintf("VECTOR('',#%d,%s)", w.dir(dx/l, dy/l, dz/l), num(l)))
	line := w.add(fmt.Sprintf("LINE('',#%d,#%d)", w.point(pa[0], pa[1], pa[2]), v))
	return w.add(fmt.Sprintf("EDGE_CURVE('',#%d,#%d,#%d,.T.)", a, b, line))
}

func oriented(e int, fwd bool) string {
	return fmt.Sprintf("ORIENTED_EDGE('',*,*,#%d,%s)", e, map[bool]string{true: ".T.", false: ".F."}[fwd])
}

func (w *stepWriter) loop(edges []string) int {
	ids := make([]string, len(edges))
	for i, e := range edges {
		ids[i] = fmt.Sprintf("#%d", w.add(e))
	}
	return w.add(fmt.Sprintf("EDGE_LOOP('',(%s))", strings.Join(ids, ",")))
}

func (w *stepWriter) face(surface int, sense bool, outer int, inner ...int) int {
	bounds := []string{fmt.Sprintf("#%d", w.add(fmt.Sprintf("FACE_OUTER_BOUND('',#%d,.T.)", outer)))}
	for _, l := range inner {
		bounds = append(bounds, fmt.Sprintf("#%d", w.add(fmt.Sprintf("FACE_BOUND('',#%d,.T.)", l))))
	}
	return w.add(fmt.Sprintf("ADVANCED_FACE('',(%s),#%d,%s)", strings.Join(bounds, ","), surface, map[bool]string{true: ".T.", false: ".F."}[sense]))
}

// side is one contour's edges at the bottom and the top, and the
// vertical edges at its corners.
type side struct {
	c            geom.Contour
	bot, top, up []int
	pbot, ptop   [][3]float64
	vbot, vtop   []int
}

func (w *stepWriter) contourEdges(c geom.Contour, z0, z1 float64) side {
	n := len(c)
	s := side{c: c}
	for _, p := range c {
		pb, pt := [3]float64{p.X, p.Y, z0}, [3]float64{p.X, p.Y, z1}
		s.pbot, s.ptop = append(s.pbot, pb), append(s.ptop, pt)
		s.vbot, s.vtop = append(s.vbot, w.vertex(pb)), append(s.vtop, w.vertex(pt))
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		s.bot = append(s.bot, w.lineEdge(s.vbot[i], s.vbot[j], s.pbot[i], s.pbot[j]))
		s.top = append(s.top, w.lineEdge(s.vtop[i], s.vtop[j], s.ptop[i], s.ptop[j]))
		s.up = append(s.up, w.lineEdge(s.vbot[i], s.vtop[i], s.pbot[i], s.ptop[i]))
	}
	return s
}

// holeEdges are a cylinder hole's circles at the bottom and the top (each
// starting and ending at its point at +x) and its seam.
type holeEdges struct {
	c              circle
	bot, top, seam int
}

func (w *stepWriter) hole(c circle, z0, z1 float64) holeEdges {
	pb, pt := [3]float64{c.at.X + c.r, c.at.Y, z0}, [3]float64{c.at.X + c.r, c.at.Y, z1}
	vb, vt := w.vertex(pb), w.vertex(pt)
	circ := func(z float64, v int) int {
		cc := w.add(fmt.Sprintf("CIRCLE('',#%d,%s)", w.axis(c.at.X, c.at.Y, z, 0, 0, 1, 1, 0, 0), num(c.r)))
		return w.add(fmt.Sprintf("EDGE_CURVE('',#%d,#%d,#%d,.T.)", v, v, cc))
	}
	return holeEdges{c: c, bot: circ(z0, vb), top: circ(z1, vt), seam: w.lineEdge(vb, vt, pb, pt)}
}

// prism adds a solid: a counterclockwise outline with clockwise cut-outs
// and round holes, from z0 to z1.
func (w *stepWriter) prism(name string, outer geom.Contour, cuts []geom.Contour, holes []circle, z0, z1 float64, color [3]float64) {
	sides := []side{w.contourEdges(outer, z0, z1)}
	for _, c := range cuts {
		sides = append(sides, w.contourEdges(c, z0, z1))
	}
	var hs []holeEdges
	for _, h := range holes {
		hs = append(hs, w.hole(h, z0, z1))
	}
	var faces []int
	// Top (normal up) and bottom (normal down).
	topPlane := w.add(fmt.Sprintf("PLANE('',#%d)", w.axis(0, 0, z1, 0, 0, 1, 1, 0, 0)))
	botPlane := w.add(fmt.Sprintf("PLANE('',#%d)", w.axis(0, 0, z0, 0, 0, -1, 1, 0, 0)))
	var topLoops, botLoops []int
	for _, s := range sides {
		var t, b []string
		for i := range s.top {
			t = append(t, oriented(s.top[i], true))
		}
		for i := len(s.bot) - 1; i >= 0; i-- {
			b = append(b, oriented(s.bot[i], false))
		}
		topLoops, botLoops = append(topLoops, w.loop(t)), append(botLoops, w.loop(b))
	}
	for _, h := range hs {
		topLoops = append(topLoops, w.loop([]string{oriented(h.top, false)}))
		botLoops = append(botLoops, w.loop([]string{oriented(h.bot, true)}))
	}
	faces = append(faces, w.face(topPlane, true, topLoops[0], topLoops[1:]...))
	faces = append(faces, w.face(botPlane, true, botLoops[0], botLoops[1:]...))
	// The sides: a plane each, its normal out of the solid (right of the
	// edge's direction, for either orientation of contour).
	for _, s := range sides {
		n := len(s.c)
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			a, b := s.c[i], s.c[j]
			dx, dy := b.X-a.X, b.Y-a.Y
			l := math.Hypot(dx, dy)
			pl := w.add(fmt.Sprintf("PLANE('',#%d)", w.axis(a.X, a.Y, z0, dy/l, -dx/l, 0, dx/l, dy/l, 0)))
			lp := w.loop([]string{oriented(s.bot[i], true), oriented(s.up[j], true), oriented(s.top[i], false), oriented(s.up[i], false)})
			faces = append(faces, w.face(pl, true, lp))
		}
	}
	// The holes: a cylinder each, the solid's outside towards its axis
	// (against the surface's own normal).
	for _, h := range hs {
		cyl := w.add(fmt.Sprintf("CYLINDRICAL_SURFACE('',#%d,%s)", w.axis(h.c.at.X, h.c.at.Y, z0, 0, 0, 1, 1, 0, 0), num(h.c.r)))
		lp := w.loop([]string{oriented(h.bot, true), oriented(h.seam, true), oriented(h.top, false), oriented(h.seam, false)})
		faces = append(faces, w.face(cyl, false, lp))
	}
	ids := make([]string, len(faces))
	for i, f := range faces {
		ids[i] = fmt.Sprintf("#%d", f)
	}
	shell := w.add(fmt.Sprintf("CLOSED_SHELL('',(%s))", strings.Join(ids, ",")))
	solid := w.add(fmt.Sprintf("MANIFOLD_SOLID_BREP('%s',#%d)", stepString(name), shell))
	w.solids = append(w.solids, solid)
	rgb := w.add(fmt.Sprintf("COLOUR_RGB('',%s,%s,%s)", num(color[0]), num(color[1]), num(color[2])))
	fill := w.add(fmt.Sprintf("FILL_AREA_STYLE_COLOUR('',#%d)", rgb))
	fa := w.add(fmt.Sprintf("FILL_AREA_STYLE('',(#%d))", fill))
	ssf := w.add(fmt.Sprintf("SURFACE_STYLE_FILL_AREA(#%d)", fa))
	ssu := w.add(fmt.Sprintf("SURFACE_SIDE_STYLE('',(#%d))", ssf))
	usage := w.add(fmt.Sprintf("SURFACE_STYLE_USAGE(.BOTH.,#%d)", ssu))
	psa := w.add(fmt.Sprintf("PRESENTATION_STYLE_ASSIGNMENT((#%d))", usage))
	w.styles = append(w.styles, w.add(fmt.Sprintf("STYLED_ITEM('color',(#%d),#%d)", psa, solid)))
}

func (w *stepWriter) finish(name string, now time.Time) []byte {
	app := w.add("APPLICATION_CONTEXT('core data for automotive mechanical design processes')")
	w.add(fmt.Sprintf("APPLICATION_PROTOCOL_DEFINITION('international standard','automotive_design',2000,#%d)", app))
	pc := w.add(fmt.Sprintf("PRODUCT_CONTEXT('',#%d,'mechanical')", app))
	pdc := w.add(fmt.Sprintf("PRODUCT_DEFINITION_CONTEXT('part definition',#%d,'design')", app))
	prod := w.add(fmt.Sprintf("PRODUCT('%s','%s','',(#%d))", stepString(name), stepString(name), pc))
	w.add(fmt.Sprintf("PRODUCT_RELATED_PRODUCT_CATEGORY('part',$,(#%d))", prod))
	pdf := w.add(fmt.Sprintf("PRODUCT_DEFINITION_FORMATION('','',#%d)", prod))
	pd := w.add(fmt.Sprintf("PRODUCT_DEFINITION('design','',#%d,#%d)", pdf, pdc))
	pds := w.add(fmt.Sprintf("PRODUCT_DEFINITION_SHAPE('','',#%d)", pd))
	items := []string{fmt.Sprintf("#%d", w.axis(0, 0, 0, 0, 0, 1, 1, 0, 0))}
	for _, s := range w.solids {
		items = append(items, fmt.Sprintf("#%d", s))
	}
	rep := w.add(fmt.Sprintf("ADVANCED_BREP_SHAPE_REPRESENTATION('%s',(%s),#%d)", stepString(name), strings.Join(items, ","), w.ctx))
	w.add(fmt.Sprintf("SHAPE_DEFINITION_REPRESENTATION(#%d,#%d)", pds, rep))
	var st []string
	for _, s := range w.styles {
		st = append(st, fmt.Sprintf("#%d", s))
	}
	w.add(fmt.Sprintf("MECHANICAL_DESIGN_GEOMETRIC_PRESENTATION_REPRESENTATION('',(%s),#%d)", strings.Join(st, ","), w.ctx))
	var out bytes.Buffer
	out.WriteString("ISO-10303-21;\nHEADER;\n")
	fmt.Fprintf(&out, "FILE_DESCRIPTION(('%s'),'2;1');\n", stepString("Board "+name+", exported by "+Signature))
	fmt.Fprintf(&out, "FILE_NAME('%s.step','%s',(''),(''),'Beagle','Beagle','');\n", stepString(name), now.Format("2006-01-02T15:04:05"))
	out.WriteString("FILE_SCHEMA(('AUTOMOTIVE_DESIGN { 1 0 10303 214 1 1 1 1 }'));\nENDSEC;\nDATA;\n")
	out.Write(w.b.Bytes())
	out.WriteString("ENDSEC;\nEND-ISO-10303-21;\n")
	return out.Bytes()
}
