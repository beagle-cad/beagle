// Package gerber reads Gerber RS-274X and Excellon drill files into
// polygons and renders them, to compare Beagle's CAM output with Eagle's.
// It covers what CAM tools write: standard and macro apertures, linear and
// circular interpolation, regions, polarity and drill tools.
package gerber

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"beagle/internal/geom"
)

// Object is one piece of artwork with its polarity.
type Object struct {
	Shape geom.Shape
	Clear bool
}

// Image is a parsed file: its objects in drawing order.
type Image struct {
	Objects []Object
	// Apertures lists the aperture definitions as written ("C,0.5").
	Apertures map[int]string
	// Stats counts the operations by kind: "flash C", "stroke C", "arc C",
	// "region" (aperture types, not sizes).
	Stats map[string]int
}

// Bounds returns the extent of the dark objects.
func (im *Image) Bounds() geom.Rect {
	r := geom.EmptyRect()
	for _, o := range im.Objects {
		if !o.Clear {
			r = r.Union(o.Shape.Bounds())
		}
	}
	return r
}

type aperture struct {
	kind   string // C, R, O, P or macro name
	params []float64
}

type macroPrim struct {
	code  int
	exprs []string
}

type parser struct {
	im        *Image
	unit      float64 // mm per file unit
	intDigits int
	decDigits int
	leading   bool // leading zeros omitted (L), else trailing (T)
	macros    map[string][]macroPrim
	aps       map[int]aperture
	cur       int
	x, y      float64
	interp    int // 1 linear, 2 cw, 3 ccw
	region    bool
	contour   geom.Contour
	contours  geom.Shape
	clear     bool
}

// ParseGerber reads an RS-274X file.
func ParseGerber(r io.Reader) (*Image, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	p := &parser{im: &Image{Apertures: map[int]string{}, Stats: map[string]int{}}, unit: 1, intDigits: 3, decDigits: 4, leading: true,
		macros: map[string][]macroPrim{}, aps: map[int]aperture{}, interp: 1}
	s := string(data)
	for len(s) > 0 {
		s = strings.TrimLeft(s, " \r\n\t")
		if s == "" {
			break
		}
		if s[0] == '%' {
			end := strings.IndexByte(s[1:], '%')
			if end < 0 {
				return nil, fmt.Errorf("unterminated extended command")
			}
			if err := p.extended(s[1 : end+1]); err != nil {
				return nil, err
			}
			s = s[end+2:]
			continue
		}
		end := strings.IndexByte(s, '*')
		if end < 0 {
			break
		}
		if err := p.word(strings.TrimSpace(s[:end])); err != nil {
			return nil, err
		}
		s = s[end+1:]
	}
	return p.im, nil
}

func (p *parser) extended(body string) error {
	cmds := strings.Split(body, "*")
	head := strings.TrimSpace(cmds[0])
	switch {
	case strings.HasPrefix(head, "FS"):
		p.leading = !strings.Contains(head, "T")
		i := strings.Index(head, "X")
		if i >= 0 && i+2 < len(head) {
			p.intDigits = int(head[i+1] - '0')
			p.decDigits = int(head[i+2] - '0')
		}
	case strings.HasPrefix(head, "MO"):
		if strings.Contains(head, "IN") {
			p.unit = 25.4
		} else {
			p.unit = 1
		}
	case strings.HasPrefix(head, "LP"):
		p.clear = strings.HasPrefix(head, "LPC")
	case strings.HasPrefix(head, "AM"):
		name := head[2:]
		var prims []macroPrim
		for _, c := range cmds[1:] {
			c = strings.TrimSpace(c)
			if c == "" || strings.HasPrefix(c, "0 ") || c == "0" {
				continue
			}
			parts := strings.Split(c, ",")
			code, err := strconv.Atoi(strings.TrimSpace(parts[0]))
			if err != nil {
				continue // variable definitions are not supported
			}
			prims = append(prims, macroPrim{code, parts[1:]})
		}
		p.macros[name] = prims
	case strings.HasPrefix(head, "AD"):
		// ADD10C,0.5X0.2
		rest := head[3:]
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		code, _ := strconv.Atoi(rest[:i])
		def := rest[i:]
		p.im.Apertures[code] = def
		name, args, _ := strings.Cut(def, ",")
		var ps []float64
		if args != "" {
			for _, a := range strings.Split(args, "X") {
				v, _ := strconv.ParseFloat(a, 64)
				ps = append(ps, v)
			}
		}
		p.aps[code] = aperture{name, ps}
	}
	return nil
}

// coord converts a coordinate string to mm.
func (p *parser) coord(s string) float64 {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimLeft(s, "+-")
	if strings.Contains(s, ".") {
		v, _ := strconv.ParseFloat(s, 64)
		if neg {
			v = -v
		}
		return v * p.unit
	}
	n := p.intDigits + p.decDigits
	if !p.leading {
		for len(s) < n {
			s += "0"
		}
	}
	v, _ := strconv.ParseFloat(s, 64)
	v /= math.Pow(10, float64(p.decDigits))
	if neg {
		v = -v
	}
	return v * p.unit
}

func (p *parser) word(w string) error {
	if w == "" {
		return nil
	}
	// Function codes possibly followed by coordinates.
	for len(w) > 0 && w[0] == 'G' {
		i := 1
		for i < len(w) && w[i] >= '0' && w[i] <= '9' {
			i++
		}
		g, _ := strconv.Atoi(w[1:i])
		switch g {
		case 1, 2, 3:
			p.interp = g
		case 36:
			p.region, p.contour, p.contours = true, nil, nil
		case 37:
			p.endContour()
			if len(p.contours) > 0 {
				p.add(p.contours)
				p.im.Stats["region"]++
			}
			p.region = false
		case 4:
			return nil // comment
		}
		w = w[i:]
	}
	if strings.HasPrefix(w, "M02") || strings.HasPrefix(w, "M00") {
		return nil
	}
	if w == "" {
		return nil
	}
	if w[0] == 'D' && !strings.ContainsAny(w, "XYIJ") {
		n, _ := strconv.Atoi(w[1:])
		if n >= 10 {
			p.cur = n
			return nil
		}
	}
	nx, ny, i, j := p.x, p.y, 0.0, 0.0
	op := 0
	rest := w
	for len(rest) > 0 {
		c := rest[0]
		k := 1
		for k < len(rest) && (rest[k] == '-' || rest[k] == '+' || rest[k] == '.' || (rest[k] >= '0' && rest[k] <= '9')) {
			k++
		}
		val := rest[1:k]
		switch c {
		case 'X':
			nx = p.coord(val)
		case 'Y':
			ny = p.coord(val)
		case 'I':
			i = p.coord(val)
		case 'J':
			j = p.coord(val)
		case 'D':
			op, _ = strconv.Atoi(val)
		}
		rest = rest[k:]
	}
	from := geom.Pt{X: p.x, Y: p.y}
	to := geom.Pt{X: nx, Y: ny}
	switch op {
	case 1:
		path := []geom.Pt{from, to}
		if p.interp != 1 {
			path = arcPath(from, to, geom.Pt{X: from.X + i, Y: from.Y + j}, p.interp == 2)
		}
		if p.region {
			if len(p.contour) == 0 {
				p.contour = append(p.contour, from)
			}
			p.contour = append(p.contour, path[1:]...)
		} else {
			p.stroke(path)
		}
	case 2:
		if p.region {
			p.endContour()
		}
	case 3:
		p.flash(to)
	}
	p.x, p.y = nx, ny
	return nil
}

func (p *parser) endContour() {
	if len(p.contour) >= 3 {
		p.contours = append(p.contours, p.contour)
	}
	p.contour = nil
}

func (p *parser) add(s geom.Shape) {
	if len(s) > 0 {
		p.im.Objects = append(p.im.Objects, Object{Shape: s, Clear: p.clear})
	}
}

// arcPath approximates a circular arc from a to b around c.
func arcPath(a, b, c geom.Pt, cw bool) []geom.Pt {
	r := a.Dist(c)
	a0 := math.Atan2(a.Y-c.Y, a.X-c.X)
	a1 := math.Atan2(b.Y-c.Y, b.X-c.X)
	sweep := a1 - a0
	if cw {
		for sweep >= -1e-12 {
			sweep -= 2 * math.Pi
		}
		if a.Eq(b, 1e-9) {
			sweep = -2 * math.Pi
		}
	} else {
		for sweep <= 1e-12 {
			sweep += 2 * math.Pi
		}
		if a.Eq(b, 1e-9) {
			sweep = 2 * math.Pi
		}
	}
	n := int(math.Ceil(math.Abs(sweep) / (math.Pi / 90)))
	if n < 2 {
		n = 2
	}
	out := []geom.Pt{a}
	for k := 1; k < n; k++ {
		t := a0 + sweep*float64(k)/float64(n)
		out = append(out, geom.Pt{X: c.X + r*math.Cos(t), Y: c.Y + r*math.Sin(t)})
	}
	return append(out, b)
}

// stroke draws a path with the current aperture.
func (p *parser) stroke(path []geom.Pt) {
	ap, ok := p.aps[p.cur]
	if !ok {
		return
	}
	if len(path) > 2 {
		p.im.Stats["arc "+ap.kind]++
	} else {
		p.im.Stats["stroke "+ap.kind]++
	}
	var s geom.Shape
	switch ap.kind {
	case "C":
		w := 0.0
		if len(ap.params) > 0 {
			w = ap.params[0]
		}
		w *= p.unit
		if w <= 0 {
			w = 0.001
		}
		for k := 0; k+1 < len(path); k++ {
			s = append(s, geom.Capsule(path[k], path[k+1], w))
		}
	default:
		// Other apertures: the swept area of the flashed shape.
		for k := 0; k+1 < len(path); k++ {
			a := p.apertureShape(ap, path[k])
			b := p.apertureShape(ap, path[k+1])
			var pts []geom.Pt
			for _, c := range append(a, b...) {
				pts = append(pts, c...)
			}
			s = append(s, convexHull(pts))
		}
	}
	p.add(s)
}

func (p *parser) flash(at geom.Pt) {
	ap, ok := p.aps[p.cur]
	if !ok {
		return
	}
	p.im.Stats["flash "+ap.kind]++
	p.add(p.apertureShape(ap, at))
}

// apertureShape returns an aperture flashed at a point.
func (p *parser) apertureShape(ap aperture, at geom.Pt) geom.Shape {
	u := p.unit
	par := func(i int) float64 {
		if i < len(ap.params) {
			return ap.params[i] * u
		}
		return 0
	}
	switch ap.kind {
	case "C":
		return geom.Shape{geom.Disc(at, par(0)/2)}
	case "R":
		w, h := par(0), par(1)
		return geom.Shape{rectAt(at, w, h, 0)}
	case "O":
		w, h := par(0), par(1)
		if w > h {
			d := geom.Pt{X: (w - h) / 2}
			return geom.Shape{geom.Capsule(at.Sub(d), at.Add(d), h)}
		}
		d := geom.Pt{Y: (h - w) / 2}
		return geom.Shape{geom.Capsule(at.Sub(d), at.Add(d), w)}
	case "P":
		return geom.Shape{regularPolygon(at, par(0)/2, int(ap.params[1]), paramOr(ap.params, 2, 0))}
	}
	prims, ok := p.macros[ap.kind]
	if !ok {
		return nil
	}
	vars := map[int]float64{}
	for i, v := range ap.params {
		vars[i+1] = v
	}
	var out geom.Shape
	for _, pr := range prims {
		vals := make([]float64, len(pr.exprs))
		for i, e := range pr.exprs {
			vals[i] = evalExpr(e, vars)
		}
		v := func(i int) float64 {
			if i < len(vals) {
				return vals[i]
			}
			return 0
		}
		switch pr.code {
		case 1: // circle: exposure, diameter, x, y
			if v(0) == 0 {
				continue
			}
			out = append(out, geom.Disc(at.Add(geom.Pt{X: v(2) * u, Y: v(3) * u}), v(1)*u/2))
		case 4: // outline: exposure, n, x0, y0, ..., rotation
			n := int(v(1))
			var c geom.Contour
			rot := v(2*n+4) * math.Pi / 180
			for k := 0; k <= n; k++ {
				q := rotatePt(geom.Pt{X: v(2+2*k) * u, Y: v(3+2*k) * u}, rot)
				c = append(c, at.Add(q))
			}
			out = append(out, c)
		case 5: // polygon: exposure, vertices, x, y, diameter, rotation
			c := at.Add(geom.Pt{X: v(2) * u, Y: v(3) * u})
			out = append(out, regularPolygon(c, v(4)*u/2, int(v(1)), v(5)))
		case 20: // vector line: exposure, width, x1, y1, x2, y2, rotation
			rot := v(6) * math.Pi / 180
			a := rotatePt(geom.Pt{X: v(2) * u, Y: v(3) * u}, rot)
			b := rotatePt(geom.Pt{X: v(4) * u, Y: v(5) * u}, rot)
			out = append(out, lineRect(at.Add(a), at.Add(b), v(1)*u))
		case 21: // center line: exposure, width, height, x, y, rotation
			c := rectAt(geom.Pt{X: v(3) * u, Y: v(4) * u}, v(1)*u, v(2)*u, 0)
			rot := v(5) * math.Pi / 180
			for k := range c {
				c[k] = at.Add(rotatePt(c[k], rot))
			}
			out = append(out, c)
		}
	}
	return out
}

func paramOr(ps []float64, i int, d float64) float64 {
	if i < len(ps) {
		return ps[i]
	}
	return d
}

func rotatePt(p geom.Pt, a float64) geom.Pt {
	s, c := math.Sincos(a)
	return geom.Pt{X: p.X*c - p.Y*s, Y: p.X*s + p.Y*c}
}

func rectAt(c geom.Pt, w, h, rot float64) geom.Contour {
	pts := geom.Contour{{X: -w / 2, Y: -h / 2}, {X: w / 2, Y: -h / 2}, {X: w / 2, Y: h / 2}, {X: -w / 2, Y: h / 2}}
	for i := range pts {
		pts[i] = c.Add(rotatePt(pts[i], rot))
	}
	return pts
}

func lineRect(a, b geom.Pt, w float64) geom.Contour {
	d := b.Sub(a)
	l := d.Len()
	if l == 0 {
		return nil
	}
	n := geom.Pt{X: -d.Y / l * w / 2, Y: d.X / l * w / 2}
	return geom.Contour{a.Add(n), b.Add(n), b.Sub(n), a.Sub(n)}
}

func regularPolygon(c geom.Pt, r float64, n int, rotDeg float64) geom.Contour {
	if n < 3 {
		n = 3
	}
	var out geom.Contour
	for k := 0; k < n; k++ {
		a := rotDeg*math.Pi/180 + 2*math.Pi*float64(k)/float64(n)
		out = append(out, geom.Pt{X: c.X + r*math.Cos(a), Y: c.Y + r*math.Sin(a)})
	}
	return out
}

// convexHull returns the convex hull of points (monotone chain).
func convexHull(pts []geom.Pt) geom.Contour {
	if len(pts) < 3 {
		return nil
	}
	ps := append([]geom.Pt(nil), pts...)
	sortPts(ps)
	cross := func(o, a, b geom.Pt) float64 { return a.Sub(o).Cross(b.Sub(o)) }
	var lower, upper []geom.Pt
	for _, p := range ps {
		for len(lower) >= 2 && cross(lower[len(lower)-2], lower[len(lower)-1], p) <= 0 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, p)
	}
	for i := len(ps) - 1; i >= 0; i-- {
		p := ps[i]
		for len(upper) >= 2 && cross(upper[len(upper)-2], upper[len(upper)-1], p) <= 0 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, p)
	}
	return append(lower[:len(lower)-1], upper[:len(upper)-1]...)
}

func sortPts(ps []geom.Pt) {
	for i := 1; i < len(ps); i++ {
		for j := i; j > 0 && (ps[j].X < ps[j-1].X || (ps[j].X == ps[j-1].X && ps[j].Y < ps[j-1].Y)); j-- {
			ps[j], ps[j-1] = ps[j-1], ps[j]
		}
	}
}

// evalExpr evaluates a macro expression with $n variables and + - x /.
func evalExpr(e string, vars map[int]float64) float64 {
	e = strings.TrimSpace(e)
	// Lowest precedence first: + and - (not leading signs).
	for i := len(e) - 1; i > 0; i-- {
		if (e[i] == '+' || e[i] == '-') && !strings.ContainsRune("xX/+-", rune(e[i-1])) {
			l, r := evalExpr(e[:i], vars), evalExpr(e[i+1:], vars)
			if e[i] == '+' {
				return l + r
			}
			return l - r
		}
	}
	for i := len(e) - 1; i > 0; i-- {
		if e[i] == 'x' || e[i] == 'X' || e[i] == '/' {
			l, r := evalExpr(e[:i], vars), evalExpr(e[i+1:], vars)
			if e[i] == '/' {
				return l / r
			}
			return l * r
		}
	}
	if strings.HasPrefix(e, "$") {
		n, _ := strconv.Atoi(e[1:])
		return vars[n]
	}
	if strings.HasPrefix(e, "-$") {
		n, _ := strconv.Atoi(e[2:])
		return -vars[n]
	}
	v, _ := strconv.ParseFloat(e, 64)
	return v
}

// Excellon drill files.

// Hole is a drill hit (or slot).
type Hole struct {
	At, To geom.Pt // To equals At except for slots
	Dia    float64
	Tool   int
}

// Drill is a parsed Excellon file.
type Drill struct {
	Tools map[int]float64 // tool number -> diameter in mm
	Holes []Hole
}

// ParseExcellon reads an Excellon drill file.
func ParseExcellon(r io.Reader) (*Drill, error) {
	d := &Drill{Tools: map[int]float64{}}
	unit := 1.0
	intDigits, decDigits := 3, 3
	leadingKept := true // "TZ": trailing zeros kept, leading omitted
	tool := 0
	header := true
	sc := bufio.NewScanner(r)
	var last geom.Pt
	coord := func(s string) float64 {
		if strings.Contains(s, ".") {
			v, _ := strconv.ParseFloat(s, 64)
			return v * unit
		}
		neg := strings.HasPrefix(s, "-")
		s = strings.TrimLeft(s, "+-")
		if !leadingKept {
			for len(s) < intDigits+decDigits {
				s += "0"
			}
		}
		v, _ := strconv.ParseFloat(s, 64)
		v /= math.Pow(10, float64(decDigits))
		if neg {
			v = -v
		}
		return v * unit
	}
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, ";") {
			continue
		}
		switch {
		case strings.HasPrefix(l, "METRIC") || strings.HasPrefix(l, "INCH"):
			if strings.HasPrefix(l, "INCH") {
				unit = 25.4
				intDigits, decDigits = 2, 4
			}
			parts := strings.Split(l, ",")
			for _, p := range parts[1:] {
				switch {
				case p == "LZ":
					leadingKept = false
				case p == "TZ":
					leadingKept = true
				case strings.Contains(p, "."):
					a, b, _ := strings.Cut(p, ".")
					intDigits, decDigits = len(a), len(b)
				}
			}
			continue
		case l == "%" || l == "M95":
			header = false
			continue
		case l == "M71":
			unit = 1
			continue
		case l == "M72":
			unit = 25.4
			continue
		}
		if l[0] == 'T' {
			i := 1
			for i < len(l) && l[i] >= '0' && l[i] <= '9' {
				i++
			}
			n, _ := strconv.Atoi(l[1:i])
			if c := strings.Index(l, "C"); c > 0 && header {
				v, _ := strconv.ParseFloat(l[c+1:], 64)
				d.Tools[n] = v * unit
			} else if c > 0 {
				v, _ := strconv.ParseFloat(l[c+1:], 64)
				d.Tools[n] = v * unit
				tool = n
			} else {
				tool = n
			}
			continue
		}
		if l[0] == 'X' || l[0] == 'Y' {
			p := last
			rest := l
			slot := false
			var to geom.Pt
			if a, b, ok := strings.Cut(rest, "G85"); ok {
				rest, slot = a, true
				to = parseXY(b, last, coord)
			}
			p = parseXY(rest, last, coord)
			if !slot {
				to = p
			}
			d.Holes = append(d.Holes, Hole{At: p, To: to, Dia: d.Tools[tool], Tool: tool})
			last = to
		}
	}
	return d, sc.Err()
}

func parseXY(s string, last geom.Pt, coord func(string) float64) geom.Pt {
	p := last
	for len(s) > 0 {
		c := s[0]
		k := 1
		for k < len(s) && (s[k] == '-' || s[k] == '+' || s[k] == '.' || (s[k] >= '0' && s[k] <= '9')) {
			k++
		}
		switch c {
		case 'X':
			p.X = coord(s[1:k])
		case 'Y':
			p.Y = coord(s[1:k])
		}
		s = s[k:]
	}
	return p
}

// Image renders the holes as artwork.
func (d *Drill) Image() *Image {
	im := &Image{}
	for _, h := range d.Holes {
		s := geom.Shape{geom.Disc(h.At, h.Dia/2)}
		if !h.To.Eq(h.At, 1e-9) {
			s = geom.Shape{geom.Capsule(h.At, h.To, h.Dia)}
		}
		im.Objects = append(im.Objects, Object{Shape: s})
	}
	return im
}
