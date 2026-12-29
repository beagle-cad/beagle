package editor

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/font"
	"beagle/internal/rules"
)

func init() {
	register("PADARRAY", func(e *Editor) Command { return &arrayCmd{kind: "PADARRAY"} })
	register("SMDARRAY", func(e *Editor) Command { return &arrayCmd{kind: "SMDARRAY"} })
	register("PINARRAY", func(e *Editor) Command { return &arrayCmd{kind: "PINARRAY"} })
}

// arrayCmd is PADARRAY and SMDARRAY (sides base start count dx dy unit
// drawrect includename includevalue deleteobjs) and PINARRAY (sides base
// start count drawrect includename includevalue deleteobjs). The array is
// created as soon as the last parameter is given; without parameters Eagle
// opens a dialog.
type arrayCmd struct {
	kind string
	args []command.Token
}

func (c *arrayCmd) nargs() int {
	if c.kind == "PINARRAY" {
		return 8
	}
	return 11
}

func (c *arrayCmd) Param(e *Editor, t command.Token) (bool, error) {
	if (t.Kind != command.Word && t.Kind != command.String) || len(c.args) >= c.nargs() {
		return false, nil
	}
	c.args = append(c.args, t)
	if len(c.args) < c.nargs() {
		return true, nil
	}
	err := c.run(e)
	c.args = nil
	return true, err
}

func (c *arrayCmd) Click(e *Editor, cl Click) error {
	return fmt.Errorf("%s: unexpected coordinate", c.kind)
}

func (c *arrayCmd) End(e *Editor) error {
	n := len(c.args)
	c.args = nil
	switch {
	case n == 0:
		if u, ok := e.UI.(ArrayUI); ok {
			u.ArrayDialog(e, c.kind)
		}
		return nil
	case n < c.nargs():
		return fmt.Errorf("%s: all %d parameters are needed", c.kind, c.nargs())
	}
	return nil
}

// ArrayUI is implemented by user interfaces that show the PADARRAY,
// SMDARRAY and PINARRAY dialog (the command without parameters).
type ArrayUI interface {
	ArrayDialog(e *Editor, kind string)
}

// arrayOpts are the parsed array parameters.
type arrayOpts struct {
	sides                          string
	base                           string
	start, count                   int
	dx, dy                         float64 // mm
	rect, name, value, deleteFirst bool
}

func (c *arrayCmd) parse(e *Editor) (arrayOpts, error) {
	var o arrayOpts
	a := c.args
	o.sides = upper(a[0].Text)
	if strings.Trim(o.sides, "LRTB") != "" || o.sides == "" {
		return o, fmt.Errorf("%s: bad sides %q", c.kind, a[0].Text)
	}
	o.base = upper(a[1].Text) // names are upper case, as in Eagle
	var err error
	if o.start, err = strconv.Atoi(a[2].Text); err != nil {
		return o, fmt.Errorf("%s: bad start %q", c.kind, a[2].Text)
	}
	if o.count, err = strconv.Atoi(a[3].Text); err != nil || o.count < 0 {
		return o, fmt.Errorf("%s: bad count %q", c.kind, a[3].Text)
	}
	flags := a[4:]
	if c.kind != "PINARRAY" {
		var v [2]float64
		for i := range v {
			n, err := command.ParseNumber(a[4+i].Text)
			if err != nil {
				return o, fmt.Errorf("%s: bad distance %q", c.kind, a[4+i].Text)
			}
			v[i] = n.Value
		}
		u, err := command.Match(a[6].Text, []string{"MIC", "MM", "MIL", "INCH"})
		if err != nil {
			return o, fmt.Errorf("%s: bad unit %q", c.kind, a[6].Text)
		}
		f := command.UnitMM(u)
		o.dx, o.dy = v[0]*f, v[1]*f
		flags = a[7:]
	}
	var on [4]bool
	for i := range on {
		w, err := command.Match(flags[i].Text, []string{"ON", "OFF"})
		if err != nil {
			return o, fmt.Errorf("%s: expected ON or OFF, got %q", c.kind, flags[i].Text)
		}
		on[i] = w == "ON"
	}
	o.rect, o.name, o.value, o.deleteFirst = on[0], on[1], on[2], on[3]
	return o, nil
}

func (c *arrayCmd) run(e *Editor) error {
	o, err := c.parse(e)
	if err != nil {
		return err
	}
	if o.base == "" || o.count == 0 {
		return nil // Eagle does nothing
	}
	if c.kind == "PINARRAY" {
		return c.pinArray(e, o)
	}
	return c.contactArray(e, o)
}

func (o arrayOpts) names() []string {
	n := make([]string, o.count)
	for i := range n {
		n[i] = o.base + strconv.Itoa(o.start+i)
	}
	return n
}

// arrayText makes the >NAME or >VALUE text of an array.
func (e *Editor) arrayText(x, y eagle.Coord, layer int, s string) *eagle.Text {
	t := eagle.NewText()
	t.X, t.Y = x, y
	t.Size = e.Params.TextSize
	t.Layer = layer
	t.Font = e.Params.Font
	t.Ratio = e.Params.Ratio
	t.Text = s
	return t
}

// arrayRect returns the four wires of a rectangle drawn clockwise from its
// top left corner.
func (e *Editor) arrayRect(x1, y1, x2, y2 eagle.Coord, layer int) []eagle.Elem {
	pts := [][2]eagle.Coord{{x1, y1}, {x2, y1}, {x2, y2}, {x1, y2}, {x1, y1}}
	var out []eagle.Elem
	for i := 0; i < 4; i++ {
		w := eagle.NewWire()
		w.X1, w.Y1, w.X2, w.Y2 = pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1]
		w.Width = e.Params.Width
		w.Layer = layer
		out = append(out, w)
	}
	return out
}

// --- PADARRAY / SMDARRAY ------------------------------------------------------

// contactArray places pads or SMDs: one column (L or R) or row (T or B)
// from the origin, or two (LR, TB) numbered counterclockwise like a DIP.
func (c *arrayCmd) contactArray(e *Editor, o arrayOpts) error {
	p := e.libPackage()
	if p == nil {
		return fmt.Errorf("%s: only in a package", c.kind)
	}
	names := o.names()
	if o.deleteFirst {
		for _, it := range p.Items {
			var n string
			switch x := it.(type) {
			case *eagle.Pad:
				n = x.Name
			case *eagle.Smd:
				n = x.Name
			default:
				continue
			}
			if dev := e.padUsedBy(p.Name, n); dev != "" {
				return fmt.Errorf("%s: pad %s is connected in device %s", c.kind, n, dev)
			}
		}
	} else {
		for _, n := range names {
			if e.contactExists(n) {
				return fmt.Errorf("%s: pad %s exists; delete it first or use the delete option", c.kind, n)
			}
		}
	}
	// Positions.
	has := func(s string) bool { return strings.Contains(o.sides, s) }
	dx, dy := o.dx, o.dy
	pos := make([][2]float64, o.count)
	two := func(first int, at func(i int) [2]float64, mirror func([2]float64) [2]float64) {
		for i := 0; i < first; i++ {
			pos[i] = at(i)
		}
		for j := 0; first+j < o.count; j++ {
			pos[first+j] = mirror(pos[first-1-j])
		}
	}
	first := (o.count + 1) / 2
	switch {
	case has("L") && has("R"):
		two(first, func(i int) [2]float64 { return [2]float64{0, -float64(i) * dy} },
			func(q [2]float64) [2]float64 { return [2]float64{dx, q[1]} })
	case has("T") && has("B"):
		two(first, func(i int) [2]float64 { return [2]float64{float64(i) * dx, -dy} },
			func(q [2]float64) [2]float64 { return [2]float64{q[0], 0} })
	case has("T") || has("B"):
		for i := range pos {
			pos[i] = [2]float64{float64(i) * dx, 0}
		}
	default:
		for i := range pos {
			pos[i] = [2]float64{0, -float64(i) * dy}
		}
	}
	e.Change()
	if o.deleteFirst {
		p.Items = arrayClear(p.Items)
	}
	var taken [][2]eagle.Coord
	for _, it := range p.Items {
		switch x := it.(type) {
		case *eagle.Pad:
			if c.kind == "PADARRAY" {
				taken = append(taken, [2]eagle.Coord{x.X, x.Y})
			}
		case *eagle.Smd:
			if c.kind == "SMDARRAY" {
				taken = append(taken, [2]eagle.Coord{x.X, x.Y})
			}
		}
	}
	e.shiftArray(pos, taken)
	// Margins of the outline: one contact size around the contacts, a
	// long or offset pad's full length on the right.
	var left, right, vert eagle.Coord
	for i, n := range names {
		x, y := coord(pos[i][0]), coord(pos[i][1])
		if c.kind == "PADARRAY" {
			pad := eagle.NewPad()
			pad.Name = n
			pad.X, pad.Y = x, y
			pad.Drill = e.Params.Drill
			pad.Diameter = e.Params.Diameter
			pad.Shape = e.Params.PadShape
			pad.Rot = arrayRot(e.Params.padRot)
			p.Items = append(p.Items, pad)
			r := rules.New()
			d := r.PadDiameter(pad.Drill.MM(), pad.Diameter.MM(), rules.Top)
			w := d
			switch pad.Shape {
			case "long":
				w = d * (1 + r.Get("psElongationLong").Float()/100)
			case "offset":
				w = d * (1 + r.Get("psElongationOffset").Float()/100)
			}
			left, vert, right = coord(d), coord(d), coord(w)
		} else {
			s := eagle.NewSmd()
			s.Name = n
			s.X, s.Y = x, y
			s.Dx, s.Dy = e.Params.SmdDx, e.Params.SmdDy
			s.Layer = 1
			s.Roundness = e.Params.Roundness
			s.Rot = arrayRot(e.Params.smdRot)
			p.Items = append(p.Items, s)
			left, right, vert = s.Dx, s.Dx, s.Dy
		}
	}
	e.Params.lastContact = names[0]
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, q := range pos {
		minX, maxX = math.Min(minX, q[0]), math.Max(maxX, q[0])
		minY, maxY = math.Min(minY, q[1]), math.Max(maxY, q[1])
	}
	x1, x2 := coord(minX)-left, coord(maxX)+right
	y1, y2 := coord(maxY)+vert, coord(minY)-vert
	if o.rect {
		p.Items = append(p.Items, e.arrayRect(x1, y1, x2, y2, 21)...)
	}
	off := e.Params.TextSize / 6
	if o.name && !hasText(p.Items, ">NAME") {
		p.Items = append(p.Items, e.arrayText(x1, y1+off, 25, ">NAME"))
	}
	if o.value && !hasText(p.Items, ">VALUE") {
		p.Items = append(p.Items, e.arrayText(x1, y2-e.Params.TextSize-off, 27, ">VALUE"))
	}
	if o.rect || o.name || o.value {
		// Eagle draws these with its WIRE and TEXT commands, which
		// forget the orientation.
		e.resetContactRot("")
	}
	return nil
}

// shiftArray moves array positions right by whole grid steps until none
// falls on an existing contact (or pin) of the same kind.
func (e *Editor) shiftArray(pos [][2]float64, taken [][2]eagle.Coord) {
	g := e.GridStep(false)
	for k := 0; k < 10000; k++ {
		clash := false
		for _, q := range pos {
			x, y := coord(q[0]+float64(k)*g), coord(q[1])
			for _, t := range taken {
				if t[0] == x && t[1] == y {
					clash = true
					break
				}
			}
			if clash {
				break
			}
		}
		if !clash {
			for i := range pos {
				pos[i][0] += float64(k) * g
			}
			return
		}
	}
}

// resetContactRot forgets the orientation of the last pad and SMD when a
// command other than these (or one that does not draw) starts; Eagle's
// arrays then use R0.
func (e *Editor) resetContactRot(cmd string) {
	switch cmd {
	case "PAD", "SMD", "PADARRAY", "SMDARRAY", "PINARRAY", "EDIT", "LAYER", "CHANGE", "GRID",
		"DISPLAY", "WINDOW", "SET", "INFO", "SHOW", "MARK", "UNDO", "REDO", "SCRIPT", "RUN", "WRITE":
		return
	}
	e.Params.padRot, e.Params.smdRot = eagle.Rotation{}, eagle.Rotation{}
}

// arrayRot is the orientation of arrayed pads and SMDs: that of the last
// one placed, where angles other than 0, 90 and 180 become 270.
func arrayRot(r eagle.Rotation) eagle.Rotation {
	switch r.Angle {
	case 0, 90, 180:
		return eagle.Rotation{Angle: r.Angle}
	}
	return eagle.Rotation{Angle: 270}
}

// arrayClear removes what an array replaces: pads, SMDs and pins, wires,
// and the >NAME and >VALUE texts.
func arrayClear(items []eagle.Elem) []eagle.Elem {
	out := items[:0]
	for _, it := range items {
		switch x := it.(type) {
		case *eagle.Pad, *eagle.Smd, *eagle.Pin, *eagle.Wire:
			continue
		case *eagle.Text:
			if isNameValue(x.Text) {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func isNameValue(s string) bool {
	return strings.EqualFold(s, ">NAME") || strings.EqualFold(s, ">VALUE")
}

// hasText reports whether items hold a text s (an array adds no second
// >NAME or >VALUE).
func hasText(items []eagle.Elem, s string) bool {
	for _, it := range items {
		if t, ok := it.(*eagle.Text); ok && strings.EqualFold(t.Text, s) {
			return true
		}
	}
	return false
}

// padUsedBy returns the device that connects a pad of a package ("" if
// none).
func (e *Editor) padUsedBy(pkg, pad string) string {
	l := e.library()
	if l == nil || l.Devicesets == nil {
		return ""
	}
	for _, ds := range l.Devicesets.Devicesets {
		if ds.Devices == nil {
			continue
		}
		for _, d := range ds.Devices.Devices {
			if d.Package.Or("") != pkg || d.Connects == nil {
				continue
			}
			for _, cn := range d.Connects.Connects {
				for _, f := range strings.Fields(cn.Pad) {
					if f == pad {
						return ds.Name + d.Name
					}
				}
			}
		}
	}
	return ""
}

// pinUsedBy returns the device set whose connects use a pin of a symbol
// ("" if none).
func (e *Editor) pinUsedBy(sym, pin string) string {
	l := e.library()
	if l == nil || l.Devicesets == nil {
		return ""
	}
	for _, ds := range l.Devicesets.Devicesets {
		if ds.Gates == nil || ds.Devices == nil {
			continue
		}
		for _, g := range ds.Gates.Gates {
			if g.Symbol != sym {
				continue
			}
			for _, d := range ds.Devices.Devices {
				if d.Connects == nil {
					continue
				}
				for _, cn := range d.Connects.Connects {
					if cn.Gate == g.Name && cn.Pin == pin {
						return ds.Name
					}
				}
			}
		}
	}
	return ""
}

// --- PINARRAY -------------------------------------------------------------------

// nameCells is the number of grid steps Eagle reserves for a pin or net
// name: the text width plus a little room, rounded up (at least one).
// Beagle measures with its own proportional font, fitted to Eagle's
// choices; very narrow or wide names may come out one step off.
func nameCells(name string, size, grid float64) int {
	w := font.Advance(name, font.Proportional, size, 8) + 0.875*size
	n := int(math.Ceil(w/grid - 1e-9))
	if n < 1 {
		n = 1
	}
	return n
}

// pinArray places pins around a rectangle from the origin to the right
// and down, counterclockwise from the top left: left side top to bottom,
// bottom left to right, right side bottom to top, top right to left. A
// single side runs top to bottom or left to right.
func (c *arrayCmd) pinArray(e *Editor, o arrayOpts) error {
	s := e.libSymbol()
	if s == nil {
		return errors.New("PINARRAY: only in a symbol")
	}
	names := o.names()
	if o.deleteFirst {
		for _, it := range s.Items {
			if p, ok := it.(*eagle.Pin); ok {
				if ds := e.pinUsedBy(s.Name, p.Name); ds != "" {
					return fmt.Errorf("PINARRAY: pin %s is used in device %s", p.Name, ds)
				}
			}
		}
	} else {
		for _, n := range names {
			if e.pinExists(n) {
				return fmt.Errorf("PINARRAY: pin %s exists; delete it first or use the delete option", n)
			}
		}
	}
	g := e.GridStep(false)
	size := e.Params.TextSize.MM()
	w := 0
	for _, n := range names {
		w = max(w, nameCells(n, size, g))
	}
	var sides []byte
	for _, s := range []byte("LBRT") {
		if strings.IndexByte(o.sides, s) >= 0 {
			sides = append(sides, s)
		}
	}
	k := len(sides)
	m := (o.count + k - 1) / k
	plen := pinLengthMM(e.Params.PinLength)
	type pinPos struct {
		x, y float64
		rot  float64
	}
	var pins []pinPos
	var width, height float64 // in grid steps
	if k == 1 {
		n := float64(o.count)
		for i := 0; i < o.count; i++ {
			a := float64(i + 1)
			switch sides[0] {
			case 'L':
				pins = append(pins, pinPos{-plen, -a * g, 0})
			case 'R':
				pins = append(pins, pinPos{float64(2+w)*g + plen, -a * g, 180})
			case 'T':
				pins = append(pins, pinPos{a * g, plen, 270})
			case 'B':
				pins = append(pins, pinPos{a * g, -float64(2+w)*g - plen, 90})
			}
		}
		if sides[0] == 'L' || sides[0] == 'R' {
			width, height = float64(2+w), n+1
		} else {
			width, height = n+1, float64(2+w)
		}
	} else {
		sq := float64(m + 1 + 2*w)
		width, height = sq, sq
		at := func(i int) float64 { return float64(1+w+i) * g }
		left := o.count
		for _, sd := range sides {
			cnt := min(m, left)
			left -= cnt
			for i := 0; i < cnt; i++ {
				switch sd {
				case 'L':
					pins = append(pins, pinPos{-plen, -at(i), 0})
				case 'B':
					pins = append(pins, pinPos{at(i), -sq*g - plen, 90})
				case 'R':
					pins = append(pins, pinPos{sq*g + plen, -at(m - 1 - i), 180})
				case 'T':
					pins = append(pins, pinPos{at(m - 1 - i), plen, 270})
				}
			}
		}
	}
	e.Change()
	if o.deleteFirst {
		s.Items = arrayClear(s.Items)
	}
	var taken [][2]eagle.Coord
	for _, it := range s.Items {
		if p, ok := it.(*eagle.Pin); ok {
			taken = append(taken, [2]eagle.Coord{p.X, p.Y})
		}
	}
	pos := make([][2]float64, len(pins))
	for i, q := range pins {
		pos[i] = [2]float64{q.x, q.y}
	}
	e.shiftArray(pos, taken)
	shift := coord(pos[0][0] - pins[0].x)
	for i, q := range pins {
		p := eagle.NewPin()
		p.Name = names[i]
		p.X, p.Y = coord(pos[i][0]), coord(q.y)
		p.Direction = e.Params.PinDir
		p.Function = e.Params.PinFunc
		p.Length = e.Params.PinLength
		p.Visible = e.Params.PinVis
		p.Swaplevel = e.Params.PinSwap
		p.Rot = eagle.Rotation{Angle: q.rot}
		s.Items = append(s.Items, p)
	}
	e.Params.lastPin = names[0]
	if l := e.layerByNumber(93); l != nil {
		l.Visible = true
	}
	W, H := coord(width*g), coord(height*g)
	if o.rect {
		// Pins without a line keep half a grid step off the outline.
		var in eagle.Coord
		if plen == 0 {
			in = coord(g / 2)
		}
		s.Items = append(s.Items, e.arrayRect(shift+in, -in, shift+W-in, -H+in, 94)...)
	}
	if o.name && !hasText(s.Items, ">NAME") {
		s.Items = append(s.Items, e.arrayText(shift, coord(g/10), 95, ">NAME"))
	}
	if o.value && !hasText(s.Items, ">VALUE") {
		s.Items = append(s.Items, e.arrayText(shift, -H-coord(g), 96, ">VALUE"))
	}
	return nil
}
