package eagle

import (
	"bytes"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// The conversion of a binary drawing's records to Eagle's XML tree, as
// Eagle 9.6.1 converts it when it opens the file.

// readBinary reads a drawing in Eagle's binary format.
func readBinary(data []byte) (*File, error) {
	f, err := parseBinary(data)
	if err != nil {
		return nil, err
	}
	c := &binConv{f: f}
	root, err := c.convert()
	if err != nil {
		return nil, err
	}
	d := &decoder{}
	e := decodeEagle(root, d)
	normalize(e)
	return &File{Eagle: e, Warnings: d.errs}, nil
}

type binConv struct {
	f     *binFile
	board bool
	libs  []*binLib   // in the drawing's order (1-based indices in records)
	other map[int]int // each layer's counterpart on the other side
}

// binLib is a library's records: its packages, symbols and devicesets.
type binLib struct {
	name       string
	packages   []*brec
	symbols    []*brec
	devicesets []*brec
}

func (c *binConv) convert() (*Node, error) {
	var grid, sch, brd *brec
	var layers []*brec
	for _, r := range c.f.top {
		switch r.typ() {
		case brGrid:
			grid = r
		case brLayer:
			layers = append(layers, r)
		case brSchematic:
			sch = r
		case brBoard:
			brd = r
		}
	}
	if sch == nil && brd == nil {
		return nil, fmt.Errorf("binary file holds neither a schematic nor a board (libraries are not supported)")
	}
	c.board = brd != nil
	c.other = map[int]int{}
	for _, l := range layers {
		c.other[l.u8(3)] = l.u8(4)
	}
	drawing := node("drawing")
	drawing.add(node("settings").add(
		node("setting", "alwaysvectorfont", "no"),
		node("setting", "keepoldvectorfont", "yes"),
		node("setting", "verticaltext", "up")))
	if grid != nil {
		drawing.add(c.grid(grid))
	}
	ls := node("layers")
	for _, l := range layers {
		ls.add(c.layer(l))
	}
	drawing.add(ls)
	if brd != nil {
		drawing.add(c.boardNode(brd))
	} else {
		drawing.add(c.schematicNode(sch))
	}
	return node("eagle", "version", "9.6.1").add(drawing), nil
}

// grid is the drawing's grid.
func (c *binConv) grid(r *brec) *Node {
	units := []string{"mic", "mm", "mil", "inch"}
	unit := func(v int) string {
		if v >= 0 && v < len(units) {
			return units[v]
		}
		return "inch"
	}
	flags := r.u8(2)
	dist := math.Float64frombits(leu64(r.b[8:]))
	alt := math.Float64frombits(leu64(r.b[16:]))
	style := "lines"
	if flags&0x02 != 0 {
		style = "dots"
	}
	// Two bits each: the unit of the distance, the unit shown, the same
	// for the alternate grid.
	u := r.u8(3)
	mult := r.u8(4)
	if mult == 0 {
		mult = 1
	}
	return node("grid", "distance", formatReal(dist), "unitdist", unit(u&3), "unit", unit(u>>2&3), "style", style,
		"multiple", strconv.Itoa(mult), "display", yesno(flags&0x01 != 0),
		"altdistance", formatReal(alt), "altunitdist", unit(u>>4&3), "altunit", unit(u>>6&3))
}

func leu64(b []byte) uint64 {
	var v uint64
	for i := 7; i >= 0; i-- {
		v = v<<8 | uint64(b[i])
	}
	return v
}

// schematicLayer reports a schematic layer (91 to 99), which a board
// keeps inactive.
func schematicLayer(n int) bool { return n >= 91 && n <= 99 }

func (c *binConv) layer(r *brec) *Node {
	flags, num := r.u8(2), r.u8(3)
	// A board keeps the schematic layers inactive, a schematic the board
	// layers (below 91).
	active := flags&0x02 != 0
	if c.board && schematicLayer(num) || !c.board && num < 91 {
		active = false
	}
	visible := active && flags&0x08 != 0
	return node("layer", "number", strconv.Itoa(num), "name", r.str(15),
		"color", strconv.Itoa(r.u8(6)), "fill", strconv.Itoa(r.u8(5)),
		"visible", yesno(visible), "active", yesno(active))
}

// Libraries.

func (c *binConv) addLibrary(pac, sym, dev *brec, name string) {
	l := &binLib{name: name}
	if pac != nil {
		l.packages = pac.kidsOf(brPackage)
	}
	if sym != nil {
		l.symbols = sym.kidsOf(brSymbol)
	}
	if dev != nil {
		l.devicesets = dev.kidsOf(brDeviceset)
	}
	c.libs = append(c.libs, l)
}

func (c *binConv) lib(i int) *binLib {
	if i >= 1 && i <= len(c.libs) {
		return c.libs[i-1]
	}
	return &binLib{}
}

func pick(rs []*brec, i int) *brec {
	if i >= 1 && i <= len(rs) {
		return rs[i-1]
	}
	return nil
}

func (c *binConv) libraryNode(l *binLib) *Node {
	n := node("library", "name", l.name)
	if c.board {
		ps := node("packages")
		for _, p := range l.packages {
			ps.add(c.packageNode(p))
		}
		return n.add(ps)
	}
	ps := node("packages")
	for _, p := range l.packages {
		ps.add(c.packageNode(p))
	}
	ss := node("symbols")
	for _, s := range l.symbols {
		ss.add(c.symbolNode(s))
	}
	ds := node("devicesets")
	for _, d := range l.devicesets {
		ds.add(c.devicesetNode(l, d))
	}
	return n.add(ps, ss, ds)
}

func description(s string) *Node {
	if s == "" {
		return nil
	}
	n := node("description")
	n.Text = s
	return n
}

// Eagle writes a container's objects grouped by kind in this order.
var packageOrder = []byte{brWire, brCircle, brPad, brSmd, brText, brRectangle, brHole, brPolygon}
var symbolOrder = []byte{brWire, brCircle, brText, brRectangle, brPin, brPolygon}
var plainOrder = []byte{brWire, brCircle, brText, brRectangle, brHole, brPolygon}

func ordered(kids []*brec, order []byte) []*brec {
	var out []*brec
	for _, t := range order {
		out = append(out, kidsOfType(kids, t)...)
	}
	return out
}

func kidsOfType(kids []*brec, t byte) []*brec {
	var out []*brec
	for _, k := range kids {
		if k.typ() == t {
			out = append(out, k)
		}
	}
	return out
}

func (c *binConv) packageNode(r *brec) *Node {
	n := node("package", "name", r.str(18))
	if d := description(r.str(13)); d != nil {
		n.add(d)
	}
	for _, k := range ordered(r.kids, packageOrder) {
		if o := c.object(k); o != nil {
			n.add(o)
		}
	}
	return n
}

func (c *binConv) symbolNode(r *brec) *Node {
	n := node("symbol", "name", r.str(16))
	for _, k := range ordered(r.kids, symbolOrder) {
		if o := c.object(k); o != nil {
			n.add(o)
		}
	}
	return n
}

// contacts are a package's pads and SMDs, in the order contact
// references number them.
func contacts(p *brec) []*brec {
	var out []*brec
	for _, k := range p.kids {
		if k.typ() == brPad || k.typ() == brSmd {
			out = append(out, k)
		}
	}
	return out
}

func (c *binConv) devicesetNode(l *binLib, r *brec) *Node {
	flags := r.u8(6)
	n := node("deviceset", "name", r.str(18), "prefix", opt(r.str(8), ""),
		"uservalue", opt(yesno(flags&0x01 != 0), "no"))
	if d := description(r.str(13)); d != nil {
		n.add(d)
	}
	gates := node("gates")
	gs := kidsOfType(r.kids, brGate)
	for _, g := range gs {
		sym := pick(l.symbols, g.u16(14))
		symName := ""
		if sym != nil {
			symName = sym.str(16)
		}
		gates.add(node("gate", "name", g.str(16), "symbol", symName,
			"x", mmv(g.i32(4)), "y", mmv(g.i32(8)),
			"addlevel", opt(addlevels[g.u8(12)&0x07], "next"),
			"swaplevel", opt(strconv.Itoa(g.u8(13)), "0")))
	}
	devs := node("devices")
	for _, d := range kidsOfType(r.kids, brDevice) {
		devs.add(c.deviceNode(l, gs, d))
	}
	return n.add(gates, devs)
}

var addlevels = []string{"must", "can", "next", "request", "always", "next", "next", "next"}

func (c *binConv) deviceNode(l *binLib, gates []*brec, r *brec) *Node {
	pac := pick(l.packages, r.u16(4))
	name := r.str(19)
	if name == "''" {
		name = ""
	}
	n := node("device", "name", name)
	if pac != nil {
		n.Attrs = append(n.Attrs, Attr{"package", pac.str(18)})
		// The pads' pins: each connects record maps contacts to (gate,
		// pin), packed in as few bits as the gates' pins need.
		var m []byte
		for _, k := range kidsOfType(r.kids, brConnects) {
			m = append(m, k.b[2:]...)
		}
		pins := 0
		for _, g := range gates {
			if s := pick(l.symbols, g.u16(14)); s != nil {
				pins = max(pins, len(kidsOfType(s.kids, brPin)))
			}
		}
		bits := 4
		for 1<<bits <= pins {
			bits++
		}
		type conn struct{ gate, pin, pad string }
		var cs []conn
		for i, ct := range contacts(pac) {
			v := 0
			if len(gates) > 0 && (pins > 0) {
				// Two bytes a contact when a byte can't hold the gates'
				// numbers (not seen in the files compared).
				if wide := len(gates)<<bits > 0xff; wide {
					if 2*i+1 < len(m) {
						v = int(m[2*i]) | int(m[2*i+1])<<8
					}
				} else if i < len(m) {
					v = int(m[i])
				}
			}
			if v == 0 {
				continue
			}
			gi, pi := v>>bits, v&(1<<bits-1)
			g := pick(gates, gi)
			if g == nil {
				continue
			}
			sym := pick(l.symbols, g.u16(14))
			if sym == nil {
				continue
			}
			pin := pick(kidsOfType(sym.kids, brPin), pi)
			if pin == nil {
				continue
			}
			cs = append(cs, conn{g.str(16), pin.str(14), ct.str(19)})
		}
		sort.SliceStable(cs, func(i, j int) bool {
			if cs[i].gate != cs[j].gate {
				return cs[i].gate < cs[j].gate
			}
			return cs[i].pin < cs[j].pin
		})
		if len(cs) > 0 {
			conns := node("connects")
			for _, cn := range cs {
				conns.add(node("connect", "gate", cn.gate, "pin", cn.pin, "pad", cn.pad))
			}
			n.add(conns)
		}
	}
	techs := node("technologies")
	ts := deviceTechs(r.raw(6))
	if len(ts) == 0 {
		ts = []binTech{{}}
	}
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].name < ts[j].name })
	for _, t := range ts {
		tn := node("technology", "name", t.name)
		sort.SliceStable(t.attrs, func(i, j int) bool { return t.attrs[i][0] < t.attrs[j][0] })
		for _, a := range t.attrs {
			tn.add(node("attribute", "name", a[0], "value", a[1], "constant", "no"))
		}
		techs.add(tn)
	}
	return n.add(techs)
}

// Objects.

func (c *binConv) object(r *brec) *Node {
	switch r.typ() {
	case brWire:
		return c.wire(r)
	case brCircle:
		return node("circle", "x", mmv(r.i32(4)), "y", mmv(r.i32(8)),
			"radius", mmv(r.i32(12)), "width", mmv(2*r.u16(20)), "layer", strconv.Itoa(r.u8(3)))
	case brRectangle:
		return node("rectangle", "x1", mmv(r.i32(4)), "y1", mmv(r.i32(8)),
			"x2", mmv(r.i32(12)), "y2", mmv(r.i32(16)), "layer", strconv.Itoa(r.u8(3)),
			"rot", opt(rotOf(r.u16(20)), ""))
	case brHole:
		return node("hole", "x", mmv(r.i32(4)), "y", mmv(r.i32(8)), "drill", mmv(2*r.u16(12)))
	case brPad:
		return c.pad(r)
	case brSmd:
		return c.smd(r)
	case brText:
		return c.textNode(r)
	case brPin:
		return c.pin(r)
	case brPolygon:
		return c.polygon(r)
	case brVia:
		return c.via(r)
	}
	return nil
}

// wireEnds are a wire's ends and curve. A general arc (type 0x81)
// packs its ends in 24 bits and keeps one coordinate of its centre in the
// remaining bytes; the other follows from the ends.
func wireEnds(r *brec) (x1, y1, x2, y2 int, curve float64) {
	kind := r.u8(23)
	ccw := r.u8(22)&0x20 != 0
	if kind == 0x81 {
		s24 := func(o int) int {
			v := int(r.b[o]) | int(r.b[o+1])<<8 | int(r.b[o+2])<<16
			if v&0x800000 != 0 {
				v -= 1 << 24
			}
			return v
		}
		x1, y1, x2, y2 = s24(4), s24(8), s24(12), s24(16)
		cv := int(r.b[7]) | int(r.b[11])<<8 | int(r.b[15])<<16
		if cv&0x800000 != 0 {
			cv -= 1 << 24
		}
		fx1, fy1, fx2, fy2 := float64(x1), float64(y1), float64(x2), float64(y2)
		mx, my := (fx1+fx2)/2, (fy1+fy2)/2
		dx, dy := fx2-fx1, fy2-fy1
		var cx, cy float64
		if math.Abs(dx) >= math.Abs(dy) {
			// The centre's y is kept; x is on the ends' bisector.
			cy = float64(cv)
			cx = mx - (cy-my)*dy/dx
		} else {
			cx = float64(cv)
			cy = my - (cx-mx)*dx/dy
		}
		a1 := math.Atan2(fy1-cy, fx1-cx)
		a2 := math.Atan2(fy2-cy, fx2-cx)
		sweep := (a2 - a1) * 180 / math.Pi
		if ccw {
			for sweep <= 0 {
				sweep += 360
			}
		} else {
			for sweep >= 0 {
				sweep -= 360
			}
		}
		return x1, y1, x2, y2, sweep
	}
	x1, y1, x2, y2 = r.i32(4), r.i32(8), r.i32(12), r.i32(16)
	switch {
	case kind >= 0x78 && kind <= 0x7b:
		curve = 90
	case kind >= 0x7c && kind <= 0x7f:
		curve = 180
	}
	if curve != 0 && !ccw {
		curve = -curve
	}
	return
}

func curveStr(v float64) string {
	if v == 0 {
		return "\x00"
	}
	return strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', -1, 64)
}

var wireStyles = []string{"continuous", "longdash", "shortdash", "dashdot"}

func (c *binConv) wire(r *brec) *Node {
	x1, y1, x2, y2, curve := wireEnds(r)
	fl := r.u8(22)
	cap := "round"
	if fl&0x10 != 0 {
		cap = "flat"
	}
	return node("wire", "x1", mmv(x1), "y1", mmv(y1), "x2", mmv(x2), "y2", mmv(y2),
		"width", mmv(2*r.u16(20)), "layer", strconv.Itoa(r.u8(3)),
		"style", opt(wireStyles[fl&0x03], "continuous"), "curve", curveStr(curve), "cap", opt(cap, "round"))
}

var padShapes = []string{"square", "round", "octagon", "long", "offset"}

func (c *binConv) pad(r *brec) *Node {
	shape := "round"
	if s := r.u8(2); s < len(padShapes) {
		shape = padShapes[s]
	}
	fl := r.u8(18)
	return node("pad", "name", r.str(19), "x", mmv(r.i32(4)), "y", mmv(r.i32(8)),
		"drill", mmv(2*r.u16(12)), "diameter", opt(mmv(2*r.u16(14)), "0"),
		"shape", opt(shape, "round"), "rot", opt(rotOf(r.u16(16)), ""),
		"stop", opt(yesno(fl&0x01 == 0), "yes"), "thermals", opt(yesno(fl&0x04 == 0), "yes"),
		"first", opt(yesno(fl&0x08 != 0), "no"))
}

func (c *binConv) smd(r *brec) *Node {
	fl := r.u8(18)
	return node("smd", "name", r.str(19), "x", mmv(r.i32(4)), "y", mmv(r.i32(8)),
		"dx", mmv(2*r.u16(12)), "dy", mmv(2*r.u16(14)), "layer", strconv.Itoa(r.u8(3)),
		"roundness", opt(strconv.Itoa(r.u8(2)), "0"), "rot", opt(rotOf(r.u16(16)), ""),
		"stop", opt(yesno(fl&0x01 == 0), "yes"), "thermals", opt(yesno(fl&0x04 == 0), "yes"),
		"cream", opt(yesno(fl&0x02 == 0), "yes"))
}

var fonts = []string{"vector", "proportional", "fixed"}

func fontOf(v int) string {
	if v < len(fonts) {
		return fonts[v]
	}
	return "proportional"
}

func (c *binConv) textNode(r *brec) *Node {
	n := node("text", "x", mmv(r.i32(4)), "y", mmv(r.i32(8)), "size", mmv(2*r.u16(12)),
		"layer", strconv.Itoa(r.u8(3)), "font", opt(fontOf(r.u8(2)), "proportional"),
		"ratio", opt(strconv.Itoa(r.u8(14)>>2&0x1f), "8"), "rot", opt(rotOf(r.u16(16)), ""))
	n.Text = r.str(18)
	return n
}

var pinDirections = []string{"nc", "in", "out", "io", "oc", "pwr", "pas", "hiz", "sup"}
var pinLengths = []string{"point", "short", "middle", "long"}
var pinFunctions = []string{"none", "dot", "clk", "dotclk"}
var pinVisible = []string{"off", "pad", "pin", "both"}

func (c *binConv) pin(r *brec) *Node {
	f, d := r.u8(2), r.u8(12)
	dir := "io"
	if d&0x0f < len(pinDirections) {
		dir = pinDirections[d&0x0f]
	}
	vis := pinVisible[(f>>6)&1|((f>>7)&1)<<1]
	return node("pin", "name", r.str(14), "x", mmv(r.i32(4)), "y", mmv(r.i32(8)),
		"visible", opt(vis, "both"), "length", opt(pinLengths[(d>>4)&3], "long"),
		"direction", opt(dir, "io"), "function", opt(pinFunctions[f&3], "none"),
		"swaplevel", opt(strconv.Itoa(r.u8(13)), "0"),
		"rot", opt([]string{"", "R90", "R180", "R270"}[d>>6], ""))
}

func (c *binConv) polygon(r *brec) *Node {
	// The flags' other bits changed nothing Eagle wrote in the files
	// compared; hatch is assumed to be bit 0 (no hatched polygon seen).
	fl := r.u8(19)
	pour := "solid"
	if fl&0x01 != 0 {
		pour = "hatch"
	}
	n := node("polygon", "width", mmv(2*r.u16(12)), "layer", strconv.Itoa(r.u8(18)),
		"spacing", opt(mmv(2*r.u16(14)), "1.27"), "pour", opt(pour, "solid"),
		"isolate", opt(mmv(2*r.u16(16)), "0"))
	for _, w := range kidsOfType(r.kids, brWire) {
		x1, y1, _, _, curve := wireEnds(w)
		n.add(node("vertex", "x", mmv(x1), "y", mmv(y1), "curve", curveStr(curve)))
	}
	return n
}

var viaShapes = []string{"square", "round", "octagon"}

func (c *binConv) via(r *brec) *Node {
	shape := "round"
	if s := r.u8(2); s < len(viaShapes) {
		shape = viaShapes[s]
	}
	l := r.u8(16)
	return node("via", "x", mmv(r.i32(4)), "y", mmv(r.i32(8)),
		"extent", fmt.Sprintf("%d-%d", l&0x0f+1, l>>4+1),
		"drill", mmv(2*r.u16(12)), "diameter", opt(mmv(2*r.u16(14)), "0"),
		"shape", opt(shape, "round"))
}

// The board.

func (c *binConv) boardNode(r *brec) *Node {
	var libs, plain, elements, signals []*brec
	for _, k := range r.kids {
		switch k.typ() {
		case brPacTable:
			libs = append(libs, k)
		case brElement:
			elements = append(elements, k)
		case brSignal:
			signals = append(signals, k)
		default:
			plain = append(plain, k)
		}
	}
	for _, l := range libs {
		c.addLibrary(l, nil, nil, l.str(16))
	}
	b := node("board")
	pl := node("plain")
	for _, k := range ordered(plain, plainOrder) {
		if o := c.object(k); o != nil {
			pl.add(o)
		}
	}
	b.add(pl)
	ln := node("libraries")
	for _, l := range c.libs {
		if len(l.packages) > 0 {
			ln.add(c.libraryNode(l))
		}
	}
	b.add(ln, node("attributes"), node("variantdefs"), c.classes(), c.designRules(), c.autorouter())
	en := node("elements")
	type elem struct {
		r   *brec
		pac *brec
	}
	var els []elem
	for _, e := range elements {
		l := c.lib(e.u16(12))
		els = append(els, elem{e, pick(l.packages, e.u16(14))})
		en.add(c.elementNode(e, l))
	}
	b.add(en)
	sn := node("signals")
	for _, s := range signals {
		if len(s.kids) == 0 {
			continue // Eagle drops an empty signal
		}
		n := node("signal", "name", s.str(16), "class", opt(strconv.Itoa(s.u8(13)), "0"))
		for _, k := range kidsOfType(s.kids, brContactref) {
			ei := k.u16(4)
			if ei < 1 || ei > len(els) {
				continue
			}
			el := els[ei-1]
			name := ""
			if n2 := kidsOfType(el.r.kids, brElement2); len(n2) > 0 {
				name = n2[0].str(2)
			}
			pad := ""
			if el.pac != nil {
				if p := pick(contacts(el.pac), k.u16(6)); p != nil {
					pad = p.str(19)
				}
			}
			n.add(node("contactref", "element", name, "pad", pad))
		}
		for _, t := range []byte{brWire, brVia, brPolygon} {
			for _, k := range kidsOfType(s.kids, t) {
				if o := c.object(k); o != nil {
					n.add(o)
				}
			}
		}
		sn.add(n)
	}
	// Eagle adds its manufacturing preview's colours.
	mc := node("mfgpreviewcolors")
	for _, kv := range [][2]string{{"soldermaskcolor", "0xC8008000"}, {"silkscreencolor", "0xFFFEFEFE"},
		{"backgroundcolor", "0xFF282828"}, {"coppercolor", "0xFFFFBF00"}, {"substratecolor", "0xFF786E46"}} {
		mc.add(node("mfgpreviewcolor", "name", kv[0], "color", kv[1]))
	}
	return b.add(sn, mc)
}

func (c *binConv) elementNode(e *brec, l *binLib) *Node {
	pac := pick(l.packages, e.u16(14))
	name, value := "", ""
	if n2 := kidsOfType(e.kids, brElement2); len(n2) > 0 {
		name, value = n2[0].str(2), n2[0].str(10)
	}
	pacName := ""
	if pac != nil {
		pacName = pac.str(18)
	}
	rv := e.u16(16)
	n := node("element", "name", name, "library", l.name, "package", pacName, "value", value,
		"x", mmv(e.i32(4)), "y", mmv(e.i32(8)), "smashed", "yes", "rot", opt(rotOf(rv), ""))
	// Eagle smashes the element: its package's >NAME and >VALUE texts
	// become attributes where they show.
	shown := map[string]bool{}
	if pac != nil {
		t := binPlacement(e.i32(4), e.i32(8), rv)
		for _, k := range kidsOfType(pac.kids, brText) {
			if attr := smashName(k.str(18)); attr != "" {
				sm := c.smashed(attr, k, t)
				// The element's own value of the attribute shows here.
				for _, a := range kidsOfType(e.kids, brAttribute) {
					if an, av, _ := elementAttr(a.str(18)); an == attr {
						sm.Attrs = append(sm.Attrs[:1], append([]Attr{{"value", av}}, sm.Attrs[1:]...)...)
						shown[an] = true
						break
					}
				}
				n.add(sm)
			}
		}
	}
	for _, a := range kidsOfType(e.kids, brAttribute) {
		name, val, display := elementAttr(a.str(18))
		if shown[name] {
			continue
		}
		n.add(node("attribute", "name", name, "value", val, "x", mmv(a.i32(4)), "y", mmv(a.i32(8)),
			"size", mmv(2*a.u16(12)), "layer", strconv.Itoa(a.u8(3)),
			"font", opt(fontOf(a.u8(2)), "proportional"), "ratio", opt(strconv.Itoa(a.u8(14)>>2&0x1f), "8"),
			"rot", opt(rotOf(a.u16(16)), ""), "display", opt(display, "value")))
	}
	// Eagle lists an element's attributes by name.
	sort.SliceStable(n.Children, func(i, j int) bool { return n.Children[i].Attrs[0].Value < n.Children[j].Attrs[0].Value })
	return n
}

// elementAttr splits an element attribute's text: "NAME!VALUE" (not
// displayed) or "NAME=VALUE".
func elementAttr(s string) (name, val, display string) {
	name, display = s, "value"
	if i := strings.IndexAny(s, "!="); i >= 0 {
		name, val = s[:i], s[i+1:]
		if s[i] == '!' {
			display = "off"
		}
	}
	return
}

// smashName is the attribute a placeholder text shows (">NAME": NAME,
// ">PART", ">TP_SIGNAL_NAME"); the drawing's own variables stay texts.
func smashName(s string) string {
	if len(s) < 2 || s[0] != '>' {
		return ""
	}
	n := strings.ToUpper(s[1:])
	for i, c := range n {
		if !(c == '_' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
			return ""
		}
	}
	switch n {
	case "DRAWING_NAME", "LAST_DATE_TIME", "PLOT_DATE_TIME", "SHEET", "SHEETNR", "SHEETS",
		"SHEET_TOTAL", "SHEET_HEADLINE", "DRAWING_HEADLINE":
		return ""
	}
	return n
}

// binXform places a package's or symbol's objects: rotation (12-bit),
// mirror, then translation, in the binary unit.
type binXform struct {
	x, y   float64
	rot    float64 // degrees
	mirror bool
	spin   bool
}

func binPlacement(x, y, rv int) binXform {
	return binXform{x: float64(x), y: float64(y), rot: float64(rv&0x0fff) * 360 / 4096,
		mirror: rv&0x1000 != 0, spin: rv&0x4000 != 0}
}

func (t binXform) apply(x, y float64) (float64, float64) {
	a := t.rot * math.Pi / 180
	s, c := math.Sin(a), math.Cos(a)
	if t.rot == 90 {
		s, c = 1, 0
	} else if t.rot == 180 {
		s, c = 0, -1
	} else if t.rot == 270 {
		s, c = -1, 0
	}
	x, y = x*c-y*s, x*s+y*c
	if t.mirror {
		// Eagle mirrors after rotating.
		x = -x
	}
	return t.x + x, t.y + y
}

// smashed is the attribute a smashed placeholder text becomes: the text
// placed with its part.
func (c *binConv) smashed(name string, k *brec, t binXform) *Node {
	x, y := t.apply(float64(k.i32(4)), float64(k.i32(8)))
	tr := k.u16(16)
	ta := float64(tr&0x0fff) * 360 / 4096
	r := Rotation{Spin: tr&0x4000 != 0 || t.spin, Mirror: (tr&0x1000 != 0) != t.mirror}
	r.Angle = math.Mod(t.rot+ta, 360)
	rot := ""
	if r.Angle != 0 || r.Mirror || r.Spin {
		rot = r.String()
	}
	layer := k.u8(3)
	if t.mirror {
		if o, ok := c.other[layer]; ok && o != 0 {
			layer = o
		}
	}
	return node("attribute", "name", name, "x", mmv(int(math.Round(x))), "y", mmv(int(math.Round(y))),
		"size", mmv(2*k.u16(12)), "layer", strconv.Itoa(layer),
		"font", opt(fontOf(k.u8(2)), "proportional"), "ratio", opt(strconv.Itoa(k.u8(14)>>2&0x1f), "8"),
		"rot", opt(rot, ""))
}

// The schematic.

func (c *binConv) schematicNode(r *brec) *Node {
	xl, xp := "%F%N/%S.%C%R", "/%S.%C%R"
	if s := r.str(19); s != "" {
		if i := strings.IndexByte(s, '\t'); i >= 0 {
			xl, xp = s[:i], s[i+1:]
		} else {
			xl = s
		}
	}
	var sheets []*brec
	for _, k := range r.kids {
		switch k.typ() {
		case brSchLibrary:
			var pac, sym, dev *brec
			for _, t := range k.kids {
				switch t.typ() {
				case brPacTable:
					pac = t
				case brSymTable:
					sym = t
				case brDevTable:
					dev = t
				}
			}
			c.addLibrary(pac, sym, dev, k.str(16))
		case brSheet:
			sheets = append(sheets, k)
		}
	}
	s := node("schematic", "xreflabel", xl, "xrefpart", xp)
	ln := node("libraries")
	for _, l := range c.libs {
		ln.add(c.libraryNode(l))
	}
	s.add(ln, node("attributes"), node("variantdefs"), c.classes())
	// Parts are kept with the sheets that hold their gates; the drawing
	// lists them once.
	parts := node("parts")
	var ps []binPart
	for _, sh := range sheets {
		for _, p := range kidsOfType(sh.kids, brPart) {
			l := c.lib(p.u16(4))
			ds := pick(l.devicesets, p.u16(6))
			ps = append(ps, binPart{p, ds, l})
			parts.add(c.partNode(p, l, ds))
		}
	}
	s.add(parts)
	shs := node("sheets")
	for _, sh := range sheets {
		n := node("sheet")
		pl := node("plain")
		var objs []*brec
		for _, k := range sh.kids {
			switch k.typ() {
			case brPart, brNet, brBus, brSegment:
			default:
				objs = append(objs, k)
			}
		}
		for _, k := range ordered(objs, plainOrder) {
			if o := c.object(k); o != nil {
				pl.add(o)
			}
		}
		n.add(pl)
		insts := node("instances")
		for _, p := range kidsOfType(sh.kids, brPart) {
			l := c.lib(p.u16(4))
			ds := pick(l.devicesets, p.u16(6))
			for _, in := range kidsOfType(p.kids, brInstance) {
				insts.add(c.instanceNode(p, in, l, ds))
			}
		}
		n.add(insts)
		// Nets and busses, with their segments.
		busses := node("busses")
		nets := node("nets")
		var cur *Node
		for _, k := range sh.kids {
			switch k.typ() {
			case brBus:
				cur = node("bus", "name", k.str(4))
				busses.add(cur)
				for _, sg := range kidsOfType(k.kids, brSegment) {
					cur.add(c.segment(sg, ps))
				}
			case brNet:
				sgs := kidsOfType(k.kids, brSegment)
				if len(sgs) == 0 {
					continue // Eagle drops a net without segments
				}
				cur = node("net", "name", k.str(16), "class", strconv.Itoa(k.u8(13)))
				nets.add(cur)
				for _, sg := range sgs {
					cur.add(c.segment(sg, ps))
				}
			}
		}
		n.add(busses, nets)
		shs.add(n)
	}
	return s.add(shs)
}

func (c *binConv) partNode(p *brec, l *binLib, ds *brec) *Node {
	dsName, devName, tech, uservalue := "", "", "", false
	if ds != nil {
		dsName = ds.str(18)
		uservalue = ds.u8(6)&0x01 != 0
		if d := pick(kidsOfType(ds.kids, brDevice), p.u8(8)); d != nil {
			devName = d.str(19)
			if devName == "''" {
				devName = ""
			}
			if ts := technologies(d.raw(6)); p.u8(9) >= 1 && p.u8(9) <= len(ts) {
				tech = ts[p.u8(9)-1]
			}
		}
	}
	val := p.str(16)
	if val == "" || !uservalue && val == partValue(dsName, devName, tech) {
		val = "\x00"
	}
	return node("part", "name", p.str(11), "library", l.name, "deviceset", dsName, "device", devName,
		"technology", opt(tech, ""), "value", val)
}

// partValue is a part's value when the user gave it none: the
// deviceset's name with the technology for '*' and the device for '?'
// (or after it).
func partValue(ds, dev, tech string) string {
	v := strings.Replace(ds, "*", tech, 1)
	if strings.Contains(v, "?") {
		return strings.Replace(v, "?", dev, 1)
	}
	return v + dev
}

// technologies are a device's technology names.
func technologies(s string) []string {
	var out []string
	for _, t := range deviceTechs(s) {
		out = append(out, t.name)
	}
	return out
}

// binTech is a technology and its attributes' values.
type binTech struct {
	name  string
	attrs [][2]string // name, value
}

// deviceTechs reads a device's technologies as the binary format keeps
// them: either each name's last character has its top bit set, or, with
// attributes, 0x01 introduces an attribute's name, 0x04 a technology and
// 0x02 the value of the next attribute in it.
func deviceTechs(s string) []binTech {
	if strings.ContainsAny(s, "\x01\x02\x04") {
		var names []string
		var out []binTech
		ai := 0
		i := 0
		for i < len(s) {
			c := s[i]
			j := i + 1
			for j < len(s) && s[j] != 0x01 && s[j] != 0x02 && s[j] != 0x04 {
				j++
			}
			v := text(s[i+1 : j])
			switch c {
			case 0x01:
				names = append(names, v)
			case 0x04:
				out = append(out, binTech{name: v})
				ai = 0
			case 0x02:
				if len(out) > 0 && ai < len(names) {
					out[len(out)-1].attrs = append(out[len(out)-1].attrs, [2]string{names[ai], v})
				}
				ai++
			}
			i = j
		}
		return out
	}
	var out []binTech
	var cur []byte
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch&0x80 != 0 {
			cur = append(cur, ch&0x7f)
			out = append(out, binTech{name: string(cur)})
			cur = nil
			continue
		}
		cur = append(cur, ch)
	}
	for _, f := range strings.Fields(string(cur)) {
		out = append(out, binTech{name: f})
	}
	return out
}

func (c *binConv) instanceNode(p, in *brec, l *binLib, ds *brec) *Node {
	gateName := ""
	var sym *brec
	if ds != nil {
		if g := pick(kidsOfType(ds.kids, brGate), in.u16(14)); g != nil {
			gateName = g.str(16)
			sym = pick(l.symbols, g.u16(14))
		}
	}
	rv := in.u16(16)
	n := node("instance", "part", p.str(11), "gate", gateName, "x", mmv(in.i32(4)), "y", mmv(in.i32(8)),
		"smashed", "yes", "rot", opt(rotOf(rv), ""))
	if sym != nil {
		t := binPlacement(in.i32(4), in.i32(8), rv)
		for _, k := range kidsOfType(sym.kids, brText) {
			if attr := smashName(k.str(18)); attr != "" {
				n.add(c.smashed(attr, k, t))
			}
		}
	}
	return n
}

// binPart is a part's record, its deviceset and library.
type binPart struct {
	r  *brec
	ds *brec
	l  *binLib
}

func (c *binConv) segment(sg *brec, ps []binPart) *Node {
	n := node("segment")
	for _, t := range []byte{brWire, brJunction, brLabel, brPinref} {
		for _, k := range kidsOfType(sg.kids, t) {
			switch t {
			case brWire:
				n.add(c.wire(k))
			case brJunction:
				n.add(node("junction", "x", mmv(k.i32(4)), "y", mmv(k.i32(8))))
			case brLabel:
				n.add(node("label", "x", mmv(k.i32(4)), "y", mmv(k.i32(8)), "size", mmv(2*k.u16(12)),
					"layer", strconv.Itoa(k.u8(3)), "font", opt(fontOf(k.u8(2)), "proportional"),
					"ratio", opt(strconv.Itoa(k.u8(14)>>2&0x1f), "8"), "rot", opt(rotOf(k.u16(16)), ""),
					"xref", opt(yesno(k.u8(18)&0x01 != 0), "no")))
			case brPinref:
				pi := k.u16(4)
				if pi < 1 || pi > len(ps) {
					continue
				}
				p := ps[pi-1]
				gate, pin := "", ""
				if p.ds != nil {
					if g := pick(kidsOfType(p.ds.kids, brGate), k.u16(6)); g != nil {
						gate = g.str(16)
						if sym := pick(p.l.symbols, g.u16(14)); sym != nil {
							if pn := pick(kidsOfType(sym.kids, brPin), k.u16(8)); pn != nil {
								pin = pn.str(14)
							}
						}
					}
				}
				n.add(node("pinref", "part", p.r.str(11), "gate", gate, "pin", pin))
			}
		}
	}
	return n
}

// The blocks after the records.

func (c *binConv) classes() *Node {
	n := node("classes")
	found := false
	for _, b := range c.f.blocks {
		if b.magic != bbNetClass {
			continue
		}
		d := b.data
		// number (first block: none), name, 0x87654321, values, 0x89abcdef
		// name, number, 0x87654321, width, drill, clearances, 0x89abcdef
		i := bytes.Index(d, []byte{0x21, 0x43, 0x65, 0x87})
		if i < 0 {
			continue
		}
		head := d[:i]
		name := cstr(head)
		num := 0
		if z := bytes.IndexByte(head, 0); z >= 0 && z+5 <= len(head) {
			num = int(head[z+1]) | int(head[z+2])<<8
		}
		if name == "" && found {
			continue
		}
		found = true
		vals := d[i+4:]
		v := func(k int) int {
			if 4*k+4 > len(vals) {
				return 0
			}
			return int(int32(uint32(vals[4*k]) | uint32(vals[4*k+1])<<8 | uint32(vals[4*k+2])<<16 | uint32(vals[4*k+3])<<24))
		}
		cl := node("class", "number", strconv.Itoa(num), "name", name, "width", mmv(v(0)), "drill", mmv(v(1)))
		for j := 0; j <= num && j < 8; j++ {
			if cv := v(2 + j); cv != 0 {
				cl.add(node("clearance", "class", strconv.Itoa(j), "value", mmv(cv)))
			}
		}
		n.add(cl)
	}
	if len(n.Children) == 0 {
		n.add(node("class", "number", "0", "name", "default", "width", "0", "drill", "0"))
	}
	return n
}

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return text(string(b))
}

// designRules and autorouter are in binrules.go.
