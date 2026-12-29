package cam

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// outlineWidth is the line width of what the Board outline and Milling
// options add (outline.go).
const outlineWidth = 0.254

// drillLineWidth is the line width of drill circles (layers 44 and 45).
const drillLineWidth = 0.0254

// gerberFile collects the artwork of one Gerber file: strokes and flashes
// with apertures, and regions.
type gerberFile struct {
	intDigits, decDigits int
	xf                   geom.Xform
	apertures            []string
	apIndex              map[string]int
	body                 bytes.Buffer
	cur                  int
	interp               int
	at                   geom.Pt
	atValid              bool
	symbols              *DrillSymbols
}

func newGerber(intDigits, decDigits int, xf geom.Xform) *gerberFile {
	if intDigits == 0 {
		intDigits = 3
	}
	if decDigits == 0 {
		decDigits = 4
	}
	return &gerberFile{intDigits: intDigits, decDigits: decDigits, xf: xf, apIndex: map[string]int{}}
}

func (g *gerberFile) coord(v float64) string {
	return strconv.FormatInt(fileCoord(v, g.decDigits), 10)
}

// fileCoord is v mm in units of 10^-dec mm. Where v falls exactly
// half-way, Eagle's choice is not reproducible: over thousands of such via
// coordinates it rounded down 58% of the time with
// no rule of parity, sign or binary value found; half a unit (0.5 um at
// three decimals) is far below any board house's tolerance.
func fileCoord(v float64, dec int) int64 {
	return int64(math.Round(v * math.Pow10(dec)))
}

func (g *gerberFile) xy(p geom.Pt) string {
	p = g.xf.Apply(p)
	return "X" + g.coord(p.X) + "Y" + g.coord(p.Y)
}

// aperture selects (defining if needed) an aperture.
func (g *gerberFile) aperture(def string) {
	n, ok := g.apIndex[def]
	if !ok {
		n = 10 + len(g.apertures)
		g.apIndex[def] = n
		g.apertures = append(g.apertures, def)
	}
	if g.cur != n {
		fmt.Fprintf(&g.body, "D%d*\n", n)
		g.cur = n
	}
}

func (g *gerberFile) setInterp(i int) {
	if g.interp != i {
		fmt.Fprintf(&g.body, "G0%d*\n", i)
		g.interp = i
	}
}

func (g *gerberFile) moveTo(p geom.Pt) {
	if g.atValid && g.at.Eq(p, 1e-9) {
		return
	}
	fmt.Fprintf(&g.body, "%sD02*\n", g.xy(p))
	g.at, g.atValid = p, true
}

func (g *gerberFile) lineTo(p geom.Pt) {
	g.setInterp(1)
	fmt.Fprintf(&g.body, "%sD01*\n", g.xy(p))
	g.at = p
}

// stroke draws a polyline with a round aperture.
func (g *gerberFile) stroke(path []geom.Pt, width float64) {
	if len(path) < 2 {
		return
	}
	g.aperture(fmt.Sprintf("C,%.6f", width))
	g.moveTo(path[0])
	for _, p := range path[1:] {
		g.lineTo(p)
	}
}

func (g *gerberFile) flash(def string, c geom.Pt) {
	g.aperture(def)
	fmt.Fprintf(&g.body, "%sD03*\n", g.xy(c))
	g.at, g.atValid = c, true
}

// hatchRoundRect writes a rectangle w by h at c (output axes) with corners
// rounded by ap/2 as Eagle 9.6.1 does (its CAM output of arduino, every
// rounded SMD, mask and paste opening): a round aperture of the corners'
// diameter traces the rectangle inset by its radius and fills it with
// horizontal lines 0.95 apertures apart. All in the file's units: the
// aperture rounded to them, the radius half of that (the odd unit
// dropped), the pitch 0.95 of it rounded. The edges go clockwise from the
// pad's own bottom right corner (pl: the pad's transform to the output, so
// a pad at R90 starts with the right edge), then the lines from one pitch
// above the bottom edge while below the top one; each edge and line from
// its end nearer the pen.
func (g *gerberFile) hatchRoundRect(c geom.Pt, w, h, ap float64, pl geom.Xform) {
	g.aperture(fmt.Sprintf("C,%.6f", eagleAperture(ap)))
	scale := math.Pow10(g.decDigits)
	apI := int64(math.Round(eagleAperture(ap) * scale))
	rI := apI / 2
	// Half a unit rounds down (arduino: 1050 units 997, 990 units 940;
	// 509 units 484): all 33 of its apertures.
	pitch := int64(math.Ceil(0.95*float64(apI) - 0.5))
	oc := g.xf.Apply(c)
	cx, cy := fileCoord(oc.X, g.decDigits), fileCoord(oc.Y, g.decDigits)
	hx := int64(math.Round(w/2*scale)) - rI
	hy := int64(math.Round(h/2*scale)) - rI
	x0, x1, y0, y1 := cx-hx, cx+hx, cy-hy, cy+hy
	if hx < 0 || hy < 0 || pitch <= 0 {
		g.region(geom.Shape{geom.RoundRect(w, h, ap/2)}.Transform(geom.Translate(c.X, c.Y)))
		return
	}
	corner := func(lx, ly float64) [2]int64 {
		if pl.Mirrored() {
			// A bottom SMD's corners as its placement takes them with the
			// pad's own y mirrored: a rotation by 180 degrees less the
			// part's (arduino: UBOOT at MR90 from its top right corner,
			// GROUND at MR180 from its bottom right), still clockwise.
			ly = -ly
		}
		v := pl.ApplyVec(geom.Pt{X: lx, Y: ly})
		p := [2]int64{x0, y0}
		if v.X > 0 {
			p[0] = x1
		}
		if v.Y > 0 {
			p[1] = y1
		}
		return p
	}
	seg := func(a, b [2]int64) {
		if g.atValid {
			p := g.fileAt()
			switch {
			case p == a:
			case p == b:
				a, b = b, a
			case abs64(p[0]-b[0])+abs64(p[1]-b[1]) < abs64(p[0]-a[0])+abs64(p[1]-a[1]):
				a, b = b, a
			}
		}
		g.moveToFile(a)
		g.lineToFile(b)
	}
	cs := [4][2]int64{corner(1, -1), corner(-1, -1), corner(-1, 1), corner(1, 1)}
	for i := range cs {
		seg(cs[i], cs[(i+1)%4])
	}
	for y := y0 + pitch; y < y1; y += pitch {
		seg([2]int64{x0, y}, [2]int64{x1, y})
	}
}

// eagleAperture is a hatch aperture as Eagle writes it: whole units of its
// 1/320000 mm (arduino's 17% of a 0.2992 mm paste opening: 16276 units,
// 0.050863 mm).
func eagleAperture(ap float64) float64 {
	// Printed (%.6f) from u times 1/320000 as a double: 16276 units
	// 0.050863, 96076 units 0.300237 (all eleven of arduino's sizes; u
	// divided by 320000 rounds two of them the other way).
	u := math.Floor(ap*320000 + 1e-6)
	v, _ := strconv.ParseFloat(fmt.Sprintf("%.6f", u*(1.0/320000)), 64)
	return v
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// fileAt is the pen in the file's units.
func (g *gerberFile) fileAt() [2]int64 {
	p := g.xf.Apply(g.at)
	return [2]int64{fileCoord(p.X, g.decDigits), fileCoord(p.Y, g.decDigits)}
}

// moveToFile and lineToFile move and draw to a point given in the file's
// units; the pen is kept in drawing coordinates as well.
func (g *gerberFile) moveToFile(p [2]int64) {
	if g.atValid && g.fileAt() == p {
		return
	}
	fmt.Fprintf(&g.body, "X%dY%dD02*\n", p[0], p[1])
	g.setAtFile(p)
}

func (g *gerberFile) lineToFile(p [2]int64) {
	g.setInterp(1)
	fmt.Fprintf(&g.body, "X%dY%dD01*\n", p[0], p[1])
	g.setAtFile(p)
}

func (g *gerberFile) setAtFile(p [2]int64) {
	scale := math.Pow10(g.decDigits)
	q := geom.Pt{X: float64(p[0]) / scale, Y: float64(p[1]) / scale}
	t := g.xf
	if d := t.Det(); d != 0 {
		// The inverse of the output transform.
		x, y := q.X-t.C, q.Y-t.F
		q = geom.Pt{X: (t.E*x - t.B*y) / d, Y: (-t.D*x + t.A*y) / d}
	}
	g.at, g.atValid = q, true
}

// region fills a shape.
func (g *gerberFile) region(s geom.Shape) {
	for _, c := range regions(s) {
		if len(c) < 3 {
			continue
		}
		g.body.WriteString("G36*\n")
		g.atValid = false
		g.moveTo(c[0])
		for _, p := range c[1:] {
			g.lineTo(p)
		}
		g.lineTo(c[0])
		g.body.WriteString("G37*\n")
		g.atValid = false
	}
}

// fileAttributes are the X2 header lines of a Gerber file.
type fileAttributes struct {
	function string // "Copper,L1,Top"
	polarity string // Positive or Negative
	version  string // the section's output type (Section.Version)
}

// bytes writes the complete file. The header follows the output type as
// Eagle 9.6.1 writes it (the same job run with each type): Gerber X2 has
// the file attributes (%TF...*%); RS-274X has none, and %IPPOS*%; RS-274X
// with comments has them as comments ("G04 #@! %TF...*").
func (g *gerberFile) bytes(attr fileAttributes, negative bool, area geom.Rect) []byte {
	var b bytes.Buffer
	x2 := attr.version == "" || attr.version == "X2"
	if x2 {
		b.WriteString("G04 Beagle Gerber X2 export*\n")
	} else {
		b.WriteString("G04 Beagle Gerber RS-274X export*\n")
	}
	tf := []string{"Part,Single"}
	if attr.function != "" {
		tf = append(tf, "FileFunction,"+attr.function)
	}
	tf = append(tf, "FilePolarity,"+attr.polarity, "GenerationSoftware,Beagle,Beagle,0.1",
		"CreationDate,"+time.Now().UTC().Format("2006-01-02T15:04:05Z"))
	for _, a := range tf {
		switch {
		case x2:
			fmt.Fprintf(&b, "%%TF.%s*%%\n", a)
		case attr.version == "RS274X_X2COMMENTS":
			fmt.Fprintf(&b, "G04 #@! %%TF.%s*\n", a)
		}
	}
	if !x2 {
		b.WriteString("%IPPOS*%\n")
	}
	fmt.Fprintf(&b, "%%FSLAX%d%dY%d%d*%%\n", g.intDigits, g.decDigits, g.intDigits, g.decDigits)
	b.WriteString("%MOMM*%\n")
	b.WriteString("G75*\n")
	for i, a := range g.apertures {
		kind, params, _ := strings.Cut(a, ",")
		fmt.Fprintf(&b, "%%ADD%d%s,%s*%%\n", 10+i, kind, params)
	}
	if negative && !area.Empty() {
		// Negative output: the board area dark, the artwork cleared.
		b.WriteString("%LPD*%\nG36*\n")
		c := g.xf
		corners := []geom.Pt{area.Min, {X: area.Max.X, Y: area.Min.Y}, area.Max, {X: area.Min.X, Y: area.Max.Y}, area.Min}
		for i, p := range corners {
			q := c.Apply(p)
			op := "D01"
			if i == 0 {
				op = "D02"
			}
			fmt.Fprintf(&b, "X%sY%s%s*\n", g.coord(q.X), g.coord(q.Y), op)
		}
		b.WriteString("G37*\n%LPC*%\n")
	} else {
		b.WriteString("%LPD*%\n")
	}
	b.Write(g.body.Bytes())
	b.WriteString("M02*\n")
	return b.Bytes()
}

// layerSelection says which scene items go into an output.
type layerSelection struct {
	layers map[int]bool
	side   scene.Side // for pads (17) and vias (18)
	copper bool
}

func selectLayers(o Output) layerSelection {
	s := layerSelection{layers: map[int]bool{}}
	copperLayer := 0
	for _, l := range o.Layers {
		s.layers[l] = true
		if l >= 1 && l <= 16 && copperLayer == 0 {
			copperLayer = l
		}
	}
	switch {
	case copperLayer == 1:
		s.side = scene.TopSide
	case copperLayer == 16:
		s.side = scene.BottomSide
	case copperLayer != 0:
		s.side = scene.InnerSide
	default:
		// Pads or vias alone (no copper layer): the top side.
		s.side = scene.TopSide
	}
	s.copper = copperLayer != 0
	return s
}

func (s layerSelection) wants(it *scene.Item) bool {
	if !s.layers[it.Layer] || len(it.Shape) == 0 || it.Unpoured {
		return false
	}
	// What the screen draws over the copper is no artwork: a pad's or
	// via's drill hole (the flash is solid, as Eagle's; a region inside it
	// would make copper files ten times Eagle's size), pad names, via
	// lengths and signal names.
	if it.Kind == scene.Label || it.Kind == scene.Name || (it.Kind == scene.Drill && (it.Layer == 17 || it.Layer == 18)) {
		return false
	}
	if it.Layer == 17 || it.Layer == 18 {
		// Pads and vias have an item per side; other copper drawn on the
		// Pads or Vias layer (a plain polygon) is on every copper layer,
		// as Eagle writes it.
		return it.Side == s.side || it.Side == scene.AnySide
	}
	return true
}

// drawItem adds a scene item to a Gerber file the way Eagle does: lines
// and arcs (as short lines) stroked with round apertures, round pads
// flashed with C, rectangles at right angles with R, octagons with P,
// long and offset pads stroked, texts stroked; anything else as regions.
func drawItem(g *gerberFile, it *scene.Item) {
	// The Drills and Holes layers show each drill as its symbol.
	if it.Layer == 44 || it.Layer == 45 {
		b := it.Shape.Bounds()
		drawDrillSymbol(g, b.Center(), g.symbols.symbolFor(b.W()), g.symbols.Diameter)
		return
	}
	if it.Kind == scene.Hairline {
		// Holes on the Dimension layer: zero-width circles.
		for _, c := range it.Shape {
			path := append(append([]geom.Pt{}, c...), c[0])
			g.stroke(path, 0)
		}
		return
	}
	t := geom.Identity
	if el, ok := it.Owner.(*eagle.Element); ok {
		t = scene.ElementPlacement(el)
	}
	switch o := it.Ref.(type) {
	case *eagle.Wire:
		// Eagle strokes flat-capped arcs with round apertures too.
		a, b := t.Apply(geom.Pt{X: o.X1.MM(), Y: o.Y1.MM()}), t.Apply(geom.Pt{X: o.X2.MM(), Y: o.Y2.MM()})
		width := max(o.Width.MM(), 0)
		curve := o.Curve
		if t.Mirrored() {
			curve = -curve
		}
		path := []geom.Pt{a, b}
		if curve != 0 {
			path = geom.ArcFromChord(a, b, curve).Points()
		}
		if o.Style != "" && o.Style != "continuous" {
			for _, d := range geom.DashedPolyline(path, o.Style, width) {
				g.stroke(d, width)
			}
			return
		}
		g.stroke(path, width)
		return
	case *eagle.Circle:
		c := t.Apply(geom.Pt{X: o.X.MM(), Y: o.Y.MM()})
		r := o.Radius.MM()
		if o.Width == 0 {
			g.flash(fmt.Sprintf("C,%.6f", 2*r), c)
			return
		}
		ring := geom.Disc(c, r)
		g.stroke(append(append([]geom.Pt{}, ring...), ring[0]), o.Width.MM())
		return
	}
	if p := it.Prim; p != nil && drawPrim(g, p) {
		return
	}
	g.region(it.Shape)
}

// drawPrim writes a primitive with Eagle's apertures; it reports false
// for shapes that need a region.
func drawPrim(g *gerberFile, p *scene.Prim) bool {
	center := p.Xf.Apply(geom.Pt{})
	// The direction of the primitive's x axis in the output.
	full := p.Xf.Then(g.xf)
	ang := geom.NormDeg(math.Atan2(full.D, full.A) * 180 / math.Pi)
	right := math.Abs(ang-90*math.Round(ang/90)) < 1e-6
	switch p.Kind {
	case "disc":
		g.flash(fmt.Sprintf("C,%.6f", p.W), center)
	case "rect":
		if !right {
			return false
		}
		w, h := p.W, p.H
		if int(math.Round(ang/90))%2 != 0 {
			w, h = h, w
		}
		g.flash(fmt.Sprintf("R,%.6fX%.6f", w, h), center)
	case "octagon":
		// A regular octagon: circumscribed diameter, rotated so that its
		// sides are parallel to the pad's.
		d := p.W / math.Cos(math.Pi/8)
		g.flash(fmt.Sprintf("P,%.6fX8X%.6f", d, geom.NormDeg(22.5+ang)), center)
	case "roundrect":
		if !right {
			return false
		}
		w, h := p.W, p.H
		if int(math.Round(ang/90))%2 != 0 {
			w, h = h, w
		}
		g.hatchRoundRect(center, w, h, 2*p.R, full)
	case "long", "offset":
		l := p.W - p.H
		a, b := geom.Pt{X: -l / 2}, geom.Pt{X: l / 2}
		if p.Kind == "offset" {
			a, b = geom.Pt{}, geom.Pt{X: l}
		}
		g.stroke([]geom.Pt{p.Xf.Apply(a), p.Xf.Apply(b)}, p.H)
	case "strokes":
		for _, path := range p.Paths {
			if len(path) == 1 {
				g.flash(fmt.Sprintf("C,%.6f", p.W), path[0])
				continue
			}
			g.stroke(path, p.W)
		}
		if len(p.Fills) > 0 {
			g.region(p.Fills)
		}
	default:
		return false
	}
	return true
}

// fileFunction returns the X2 file function of an output.
func fileFunction(o Output, copperLayers []int) string {
	side := fileSide(o)
	switch o.Function {
	case "Copper":
		n := o.Copper
		if n == 0 {
			n = 1
		}
		f := fmt.Sprintf("Copper,L%d,%s", n, side)
		if d := o.Details; d != "" {
			f += "," + strings.ToUpper(d[:1]) + d[1:]
		}
		return f
	case "Profile":
		if o.Plating == "plated" {
			return "Profile,P"
		}
		return "Profile,NP"
	case "Soldermask", "Legend", "Carbonmask", "Goldmask", "Silvermask", "Tinmask":
		return fmt.Sprintf("%s,%s,%d", o.Function, side, max(o.Index, 1))
	case "Paste", "Glue", "Heatsinkmask", "AssemblyDrawing", "Pads":
		return o.Function + "," + side
	case "Keepout":
		return "Keep-out," + side
	}
	return o.Function
}

// fileSide is an output's side as Eagle writes it in file functions and
// names: Top, Bot, else Inr.
func fileSide(o Output) string {
	switch o.LayerType {
	case "top":
		return "Top"
	case "bottom":
		return "Bot"
	}
	return "Inr"
}

// FileFunctionName is what %FF stands for in the file name of a Gerber
// output as a job holds it (its JSON object).
func FileFunctionName(raw map[string]any) string {
	var o Output
	if c, ok := raw["config"].(map[string]any); ok {
		o.Function, o.LayerType, o.Plating = str(c, "file_function"), strings.ToLower(str(c, "layer_type")), str(c, "plating")
		o.Copper = int(num(c, "layer"))
	}
	return fileFunctionName(o)
}

// fileFunctionName is what %FF stands for in an output's file name, as
// Eagle 9.6.1 expands it (each file function run alone): copper_l<N>,
// Profile_NP / Profile_P, <Function>_<Top|Bot> for the sided functions,
// KeepOut_<side>, drillmap, the function itself for the others.
func fileFunctionName(o Output) string {
	switch o.Function {
	case "Copper":
		return fmt.Sprintf("copper_l%d", max(o.Copper, 1))
	case "Profile":
		if o.Plating == "plated" {
			return "Profile_P"
		}
		return "Profile_NP"
	case "Soldermask", "Legend", "Carbonmask", "Goldmask", "Silvermask", "Tinmask", "Paste", "Glue", "Heatsinkmask",
		"AssemblyDrawing", "Pads":
		return o.Function + "_" + fileSide(o)
	case "Keepout":
		return "KeepOut_" + fileSide(o)
	case "Drillmap":
		return "drillmap"
	}
	return o.Function
}
