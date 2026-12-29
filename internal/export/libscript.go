package export

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"beagle/internal/eagle"
)

// LibraryScript is EXPORT SCRIPT for a library: a script that rebuilds it
// (layers, then each symbol, package and device set in file order, written
// in millimeters).
func LibraryScript(f *eagle.File, source string, now time.Time) []byte {
	s := &libScript{layer: -1, ratio: -1}
	header(&s.b, "Library script", source, now, "# ")
	s.line("Set Wire_Bend 2;")
	unit := "mm"
	if g := f.Drawing.Grid; g != nil {
		unit = g.Unit.Or("mm")
	}
	if unit != "mm" {
		s.line("# Grid changed to 'mm' to avoid loss of precision!")
	}
	s.line("Grid mm;")
	if ls := f.Drawing.Layers; ls != nil {
		for _, l := range ls.Layers {
			s.line(fmt.Sprintf("Layer %3d %s;", l.Number, l.Name))
		}
	}
	l := f.Drawing.Library
	if l == nil {
		return s.b.Bytes()
	}
	s.line("Description " + description(l.Description) + ";")
	if l.Symbols != nil {
		for _, sym := range l.Symbols.Symbols {
			s.edit(sym.Name + ".sym")
			s.items(sym.Items)
		}
	}
	if l.Packages != nil {
		for _, p := range l.Packages.Packages {
			s.edit(p.Name + ".pac")
			s.line("Description " + description(p.Description) + ";")
			s.items(p.Items)
		}
	}
	if l.Devicesets != nil {
		for _, ds := range l.Devicesets.Devicesets {
			s.deviceset(ds)
		}
	}
	if unit != "mm" {
		s.line("Grid " + unit + ";")
	}
	s.line("Edit ;")
	return s.b.Bytes()
}

// libScript writes the script, remembering the settings (layer, wire style,
// text ratio and font) earlier commands left, which Eagle doesn't repeat.
type libScript struct {
	b     bytes.Buffer
	layer int
	style string
	ratio int
	font  string
	n     int // points written by the current Wire or Polygon command
}

func (s *libScript) line(l string) { s.b.WriteString(l + "\r\n") }

func (s *libScript) edit(name string) {
	s.line("")
	s.line("Edit " + quote(name) + ";")
	s.layer = -1
}

// forceLayer writes a Layer command even when n is the current layer.
func (s *libScript) forceLayer(n int) {
	s.layer = -1
	s.setLayer(n)
}

func (s *libScript) setLayer(n int) {
	if n != s.layer {
		s.line(fmt.Sprintf("Layer %d;", n))
		s.layer = n
	}
}

// point writes a coordinate pair, starting a new line after every fourth.
func (s *libScript) point(x, y eagle.Coord) {
	if s.n > 0 && s.n%4 == 0 {
		s.b.WriteString(" \\\r\n      ")
	} else {
		s.b.WriteString(" ")
	}
	s.b.WriteString("(" + x.String() + " " + y.String() + ")")
	s.n++
}

// signedCurve is a curve angle with its sign and six significant digits.
func signedCurve(c float64) string {
	s := strconv.FormatFloat(c, 'g', 6, 64)
	if c > 0 {
		s = "+" + s
	}
	return " " + s
}

func (s *libScript) items(items []eagle.Elem) {
	for i := 0; i < len(items); i++ {
		switch v := items[i].(type) {
		case *eagle.Wire:
			chain := []*eagle.Wire{v}
			for i+1 < len(items) {
				w, ok := items[i+1].(*eagle.Wire)
				if !ok || !continues(chain[len(chain)-1], w) {
					break
				}
				chain = append(chain, w)
				i++
			}
			s.wire(chain)
			continue
		case *eagle.Polygon:
			s.polygon(v)
		case *eagle.Circle:
			s.forceLayer(v.Layer)
			s.line(fmt.Sprintf("Circle %s (%s %s) (%s %s);", v.Width, v.X, v.Y, v.X+v.Radius, v.Y))
		case *eagle.Rectangle:
			s.forceLayer(v.Layer)
			s.line(fmt.Sprintf("Rect %s (%s %s) (%s %s);", v.Rot, v.X1, v.Y1, v.X2, v.Y2))
		case *eagle.Text:
			s.text(v)
		case *eagle.Hole:
			s.line(fmt.Sprintf("Hole %s (%s %s);", v.Drill, v.X, v.Y))
		case *eagle.Pad:
			s.pad(v)
		case *eagle.Smd:
			s.smd(v)
		case *eagle.Pin:
			s.line(fmt.Sprintf("Pin %s %s %s %s %s %s %d (%s %s);", quote(v.Name), v.Direction,
				pinFunction(v.Function), v.Length, v.Rot, v.Visible, v.Swaplevel, v.X, v.Y))
		case *eagle.Frame:
			s.frame(v)
		}
		s.layer = -1 // only wires leave their layer set
	}
}

// continues reports whether w goes on from p's end in p's layer and style,
// so one Wire command draws both (changing width and cap on the way).
func continues(p, w *eagle.Wire) bool {
	return w.Layer == p.Layer && w.Style == p.Style &&
		w.X1 == p.X2 && w.Y1 == p.Y2
}

func (s *libScript) wire(chain []*eagle.Wire) {
	w := chain[0]
	s.setLayer(w.Layer)
	if w.Style != s.style {
		s.line("Change Style " + w.Style + ";")
		s.style = w.Style
	}
	s.b.WriteString("Wire  " + w.Width.String())
	s.point(w.X1, w.Y1)
	width, capStyle := w.Width, "round"
	for _, w := range chain {
		if w.Width != width {
			s.b.WriteString(" " + w.Width.String())
			width = w.Width
		}
		if w.Curve != 0 {
			if w.Cap != capStyle {
				s.b.WriteString(" " + w.Cap)
				capStyle = w.Cap
			}
			s.b.WriteString(signedCurve(w.Curve))
		}
		s.point(w.X2, w.Y2)
	}
	s.line(";")
	s.n = 0
}

// polygon always writes its layer, spacing and pour, then the outline back
// to its first vertex. Eagle doesn't reset the point count after it, so a
// Wire command right after one breaks its line where the polygon's would.
func (s *libScript) polygon(p *eagle.Polygon) {
	s.forceLayer(p.Layer)
	s.line("Change Spacing " + p.Spacing.Or(eagle.MustCoord("1.27")).String() + ";")
	s.line("Change Pour " + p.Pour + ";")
	s.b.WriteString("Polygon " + p.Width.String() + " ")
	s.n = 0
	for i, v := range p.Vertexes {
		s.point(v.X, v.Y)
		if v.Curve != 0 {
			s.b.WriteString(signedCurve(v.Curve))
		}
		if i == len(p.Vertexes)-1 {
			s.point(p.Vertexes[0].X, p.Vertexes[0].Y)
		}
	}
	s.line(";")
}

func (s *libScript) text(t *eagle.Text) {
	s.forceLayer(t.Layer)
	s.line("Change Size " + t.Size.String() + ";")
	if t.Ratio != s.ratio {
		s.line(fmt.Sprintf("Change Ratio %d;", t.Ratio))
		s.ratio = t.Ratio
	}
	s.line("Change Align " + strings.ReplaceAll(t.Align, "-", " ") + ";")
	if t.Font != s.font {
		s.line("Change Font " + t.Font + ";")
		s.font = t.Font
	}
	s.line(fmt.Sprintf("Text %s %s (%s %s);", quote(t.Text), t.Rot, t.X, t.Y))
}

func (s *libScript) pad(p *eagle.Pad) {
	flags := ""
	if !p.Thermals {
		flags += " NOTHERMAL"
	}
	if !p.Stop {
		flags += " NOSTOP"
	}
	if p.First {
		flags += " FIRST"
	}
	s.line(fmt.Sprintf("Change Drill %s;Pad %s %s %s %s%s (%s %s);", p.Drill, quote(p.Name),
		p.Shape, p.Diameter, p.Rot, flags, p.X, p.Y))
}

func (s *libScript) smd(p *eagle.Smd) {
	s.forceLayer(p.Layer)
	flags := ""
	if !p.Thermals {
		flags += " NOTHERMAL"
	}
	if !p.Cream {
		flags += " NOCREAM"
	}
	if !p.Stop {
		flags += " NOSTOP"
	}
	s.line(fmt.Sprintf("Smd %s %s %s -%d %s%s (%s %s);", quote(p.Name), p.Dx, p.Dy,
		p.Roundness, p.Rot, flags, p.X, p.Y))
}

func (s *libScript) frame(f *eagle.Frame) {
	s.forceLayer(f.Layer)
	var borders []string
	for _, b := range []struct {
		on   bool
		name string
	}{{f.BorderLeft, "LEFT"}, {f.BorderTop, "TOP"}, {f.BorderRight, "RIGHT"}, {f.BorderBottom, "BOTTOM"}} {
		if b.on {
			borders = append(borders, b.name)
		}
	}
	if len(borders) == 0 {
		borders = []string{"NONE"}
	}
	s.line(fmt.Sprintf("Frame %d %d %s (%s %s) (%s %s);", f.Columns, f.Rows,
		strings.Join(borders, " "), f.X1, f.Y1, f.X2, f.Y2))
}

// pinFunction is a pin function as the PIN command names it.
func pinFunction(f string) string {
	if f == "none" {
		return "None"
	}
	return f
}

func (s *libScript) deviceset(ds *eagle.Deviceset) {
	s.edit(ds.Name + ".dev")
	s.line("Prefix " + quote(ds.Prefix) + ";")
	s.line("Description " + description(ds.Description) + ";")
	if ds.Uservalue {
		s.line("Value on;")
	} else {
		s.line("Value off;")
	}
	var gates []*eagle.Gate
	if ds.Gates != nil {
		gates = ds.Gates.Gates
	}
	for _, g := range gates {
		s.line(fmt.Sprintf("Add %s %s %s %d (%s %s);", g.Symbol, quote(g.Name), g.Addlevel, g.Swaplevel, g.X, g.Y))
	}
	if ds.Devices == nil {
		return
	}
	for _, d := range ds.Devices.Devices {
		if d.Package.Set {
			s.line("Package " + quote(d.Package.V) + " " + quote(d.Name) + ";")
		}
		s.technologies(d)
		if d.Connects != nil && len(d.Connects.Connects) > 0 {
			s.connects(d.Connects.Connects)
		}
	}
}

func (s *libScript) technologies(d *eagle.Device) {
	var techs []*eagle.Technology
	if d.Technologies != nil {
		techs = append(techs, d.Technologies.Technologies...)
	}
	sort.SliceStable(techs, func(i, j int) bool { return naturalLess(techs[i].Name, techs[j].Name) })
	l := "Technology"
	if len(techs) == 0 || techs[0].Name != "" {
		l += " -''"
	}
	for _, t := range techs {
		l += " " + quote(t.Name)
	}
	s.line(l + ";")
	for _, t := range techs {
		if len(t.Attributes) == 0 {
			continue
		}
		s.line("Technology " + quote(t.Name) + ";")
		for _, a := range t.Attributes {
			kind := "constant"
			if !a.Constant.Or(true) {
				kind = "variable"
			}
			s.line(fmt.Sprintf("Attribute %s %s %s;", a.Name, quote(a.Value.V), kind))
		}
	}
}

// connects writes a device's pin to pad connections sorted by gate and
// pin, five on the first line and six on each further one.
func (s *libScript) connects(cs []*eagle.Connect) {
	cs = append([]*eagle.Connect(nil), cs...)
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].Gate != cs[j].Gate {
			return naturalLess(cs[i].Gate, cs[j].Gate)
		}
		return naturalLess(cs[i].Pin, cs[j].Pin)
	})
	s.b.WriteString("Connect")
	route := "all"
	for i, c := range cs {
		if i > 0 && (i+1)%6 == 0 {
			s.b.WriteString(" \\\r\n       ")
		}
		if c.Route != route {
			s.b.WriteString(" " + c.Route + " ")
			route = c.Route
		} else {
			s.b.WriteString("  ")
		}
		s.b.WriteString(quote(c.Gate+"."+c.Pin) + " " + quote(c.Pad))
	}
	s.line(";")
}

// description is a description as a quoted script string: lines after the
// first each follow an escaped line end (carriage returns stay as they are).
func description(d *eagle.Description) string {
	if d == nil {
		return "''"
	}
	lines := strings.Split(d.Text, "\n")
	if len(lines) == 1 {
		return quote(lines[0])
	}
	for i, l := range lines {
		lines[i] = strings.ReplaceAll(l, "'", "''")
	}
	return "'\\\r\n" + strings.Join(lines, "\\n\\\r\n") + "'"
}
