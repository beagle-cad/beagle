package editor

import (
	"errors"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// FILTER RUN runs a Design Manager filter: the objects of the current
// sheet (or the board) that match its expression become the group.
//
//	FILTER RUN [G] name     a filter saved in the drawing (G: in the settings)
//	FILTER RUN '<expr>'     an expression given directly
//
// Expressions combine criteria in parentheses with AND (binding tighter)
// and OR: (Type op target) for binary criteria, (Type target) for unary
// ones and (Type) for keywords; "!" negates unary and keyword criteria
// (Eagle ignores it on binary ones). Keywords and names are compared
// ignoring case; "*" in a target is a wildcard. Lengths without a unit
// are in inch.

func init() {
	register("FILTER", func(e *Editor) Command { return &filterCmd{} })
}

type filterCmd struct{ args []command.Token }

func (c *filterCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.args = append(c.args, t)
	return true, nil
}

func (c *filterCmd) Click(e *Editor, cl Click) error { return nil }

func (c *filterCmd) End(e *Editor) error {
	args := c.args
	c.args = nil
	if len(args) == 0 || upper(args[0].Text) != "RUN" || args[0].Kind != command.Word {
		return nil // anything but RUN is ignored, as in Eagle
	}
	args = args[1:]
	if len(args) == 0 {
		return filterNotFound("")
	}
	if args[0].Kind == command.String {
		return e.RunFilter(args[0].Text)
	}
	global := false
	if len(args) > 1 && upper(args[0].Text) == "G" {
		global, args = true, args[1:]
	}
	expr, ok := e.savedFilter(args[0].Text, global)
	if !ok {
		return filterNotFound(args[0].Text)
	}
	return e.RunFilter(expr)
}

func filterNotFound(name string) error {
	return fmt.Errorf("Filter %s not found, operation cancelled. Supported formats:\n  FILTER RUN [G] <filtername>\n  FILTER RUN '<expression>'", name)
}

// GlobalFilters are the filters saved in the settings (FILTER RUN G),
// by name. Eagle keeps them in its settings file; Beagle does not store
// them.
var GlobalFilters = map[string]string{}

// savedFilter returns the expression of a filter saved in the drawing
// (or, with global set, in the settings).
func (e *Editor) savedFilter(name string, global bool) (string, bool) {
	if global {
		for n, x := range GlobalFilters {
			if strings.EqualFold(n, name) {
				return x, true
			}
		}
		return "", false
	}
	if fs := e.File.Drawing.Filters; fs != nil {
		for _, f := range fs.Filters {
			if strings.EqualFold(f.Name, name) {
				return f.Expression, true
			}
		}
	}
	return "", false
}

// RunFilter makes the objects matching a filter expression the group.
func (e *Editor) RunFilter(expr string) error {
	refs, err := e.MatchFilter(expr)
	if err != nil {
		return err
	}
	// Smashed attributes travel with their part: one whose part is in the
	// group too moves only once.
	parts := map[any]bool{}
	for _, r := range refs {
		if r.Kind == RInstance || r.Kind == RElement {
			parts[r.Obj] = true
		}
	}
	e.Group = nil
	for _, r := range refs {
		if r.Kind == RAttribute && parts[r.Owner] {
			continue
		}
		e.Group = append(e.Group, groupItem{Ref: r, end0: true, end1: true})
	}
	return nil
}

// MatchFilter reports which objects of the current sheet or board match
// an expression (for the Design Manager).
func (e *Editor) MatchFilter(expr string) ([]Ref, error) {
	n, err := e.parseFilter(expr)
	if err != nil {
		return nil, err
	}
	fc := &filterCtx{e: e}
	var out []Ref
	e.eachObject(func(r Ref) {
		if r.Kind != RGate && n.eval(fc, r) {
			out = append(out, r)
		}
	})
	return out, nil
}

// --- expressions ----------------------------------------------------------------

type filterNode interface {
	eval(c *filterCtx, r Ref) bool
}

type filterAnd struct{ a, b filterNode }
type filterOr struct{ a, b filterNode }
type filterNot struct{ a filterNode }

func (n filterAnd) eval(c *filterCtx, r Ref) bool { return n.a.eval(c, r) && n.b.eval(c, r) }
func (n filterOr) eval(c *filterCtx, r Ref) bool  { return n.a.eval(c, r) || n.b.eval(c, r) }
func (n filterNot) eval(c *filterCtx, r Ref) bool { return !n.a.eval(c, r) }

// criterion kinds
const (
	critBinary = iota
	critUnary
	critKeyword
)

// filterCriteria lists the criteria types: their form and the editors
// they apply to ("S" schematic, "B" board).
var filterCriteria = map[string]struct {
	form  int
	scope string
}{
	"OBJECTTYPE": {critBinary, "SB"}, "VALUE": {critBinary, "SB"}, "NAME": {critBinary, "SB"},
	"DEVICENAME": {critBinary, "S"}, "WIDTH": {critBinary, "SB"}, "LENGTH": {critBinary, "SB"},
	"POSITIONX": {critBinary, "SB"}, "POSITIONY": {critBinary, "SB"}, "ROTATION": {critBinary, "SB"},
	"PADCOUNT": {critBinary, "B"}, "VIASHAPE": {critBinary, "B"}, "PADSHAPE": {critBinary, "B"},
	"ISLOCKED": {critKeyword, "B"}, "ISMIRRORED": {critKeyword, "SB"},
	"INNETCLASS": {critUnary, "SB"}, "INFILTER": {critUnary, "SB"}, "INLIBRARY": {critUnary, "SB"},
	"ISMEMBEROFBUS": {critUnary, "SB"}, "ISSIMREADY": {critKeyword, "SB"},
	"REQUIRESSPICEMODEL": {critKeyword, "SB"}, "ONLAYER": {critUnary, "B"}, "INNET": {critUnary, "S"},
	"ONSIGNAL": {critUnary, "B"}, "ONSHEET": {critUnary, "S"}, "INMODULE": {critUnary, "SB"},
	"HASATTRIBUTE": {critUnary, "SB"}, "HASSPICEMODEL": {critUnary, "SB"}, "HASFOOTPRINT": {critUnary, "SB"},
	"HAS3DMODEL": {critKeyword, "SB"}, "HASPIN": {critUnary, "SB"}, "HASPAD": {critUnary, "SB"},
}

// Object types each editor accepts in ObjectType criteria (Eagle rejects
// the others as invalid expressions).
var filterObjectTypes = map[DrawingKind][]string{
	Schematic: {"Part", "Wire", "Text", "Label", "Junction", "Circle", "Rectangle", "Frame", "Attribute"},
	Board:     {"Device", "Wire", "Via", "Text", "Hole", "Circle", "Rectangle", "Dimension", "Frame", "Attribute"},
}

type filterCrit struct {
	typ, op, target string
	quoted          bool
}

type filterParser struct {
	e   *Editor
	s   string
	pos int
}

var errFilterSyntax = errors.New("syntax")

func (e *Editor) parseFilter(expr string) (filterNode, error) {
	p := &filterParser{e: e, s: expr}
	n, err := p.or()
	p.space()
	if err == nil && p.pos != len(p.s) {
		err = errFilterSyntax
	}
	if err != nil {
		return nil, fmt.Errorf("Invalid Filter expression %s", expr)
	}
	return n, nil
}

func (p *filterParser) space() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t') {
		p.pos++
	}
}

// keyword consumes AND or OR (followed by a blank or a parenthesis).
func (p *filterParser) keyword(k string) bool {
	p.space()
	end := p.pos + len(k)
	if end > len(p.s) || !strings.EqualFold(p.s[p.pos:end], k) {
		return false
	}
	if end < len(p.s) && p.s[end] != ' ' && p.s[end] != '\t' && p.s[end] != '(' && p.s[end] != '!' {
		return false
	}
	p.pos = end
	return true
}

func (p *filterParser) or() (filterNode, error) {
	a, err := p.and()
	if err != nil {
		return nil, err
	}
	for p.keyword("OR") {
		b, err := p.and()
		if err != nil {
			return nil, err
		}
		a = filterOr{a, b}
	}
	return a, nil
}

func (p *filterParser) and() (filterNode, error) {
	a, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.keyword("AND") {
		b, err := p.unary()
		if err != nil {
			return nil, err
		}
		a = filterAnd{a, b}
	}
	return a, nil
}

func (p *filterParser) unary() (filterNode, error) {
	p.space()
	if p.pos < len(p.s) && p.s[p.pos] == '!' {
		p.pos++
		n, err := p.unary()
		if err != nil {
			return nil, err
		}
		if c, ok := n.(*filterCrit); ok && filterCriteria[c.typ].form == critBinary {
			return n, nil // Eagle ignores the negation of binary criteria
		}
		return filterNot{n}, nil
	}
	return p.primary()
}

func (p *filterParser) primary() (filterNode, error) {
	p.space()
	if p.pos >= len(p.s) || p.s[p.pos] != '(' {
		return nil, errFilterSyntax
	}
	p.pos++
	p.space()
	// A criterion starts with its type name.
	i := p.pos
	for i < len(p.s) && (isAlnum(p.s[i])) {
		i++
	}
	typ := strings.ToUpper(p.s[p.pos:i])
	if def, ok := filterCriteria[typ]; ok && typ != "" {
		end := strings.IndexByte(p.s[i:], ')')
		if end < 0 {
			return nil, errFilterSyntax
		}
		rest := strings.TrimSpace(p.s[i : i+end])
		p.pos = i + end + 1
		if !strings.Contains(def.scope, map[DrawingKind]string{Schematic: "S", Board: "B", Library: "L"}[p.e.Kind]) {
			return nil, errFilterSyntax
		}
		c := &filterCrit{typ: typ}
		switch def.form {
		case critBinary:
			for _, op := range []string{"!=", "<=", ">=", "=", "<", ">"} {
				if strings.HasPrefix(rest, op) {
					c.op, rest = op, strings.TrimSpace(rest[len(op):])
					break
				}
			}
			if c.op == "" {
				return nil, errFilterSyntax
			}
		case critKeyword:
			if rest != "" {
				return nil, errFilterSyntax
			}
		}
		if len(rest) >= 2 && rest[0] == '\'' && rest[len(rest)-1] == '\'' {
			rest, c.quoted = rest[1:len(rest)-1], true
		}
		c.target = rest
		if typ == "OBJECTTYPE" {
			valid := false
			for _, t := range filterObjectTypes[p.e.Kind] {
				valid = valid || strings.EqualFold(t, c.target)
			}
			if !valid || (c.op != "=" && c.op != "!=") {
				return nil, errFilterSyntax
			}
		}
		return c, nil
	}
	n, err := p.or()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.pos >= len(p.s) || p.s[p.pos] != ')' {
		return nil, errFilterSyntax
	}
	p.pos++
	return n, nil
}

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// --- evaluation ------------------------------------------------------------------

type filterCtx struct {
	e     *Editor
	depth int // InFilter nesting
}

func (c *filterCrit) eval(fc *filterCtx, r Ref) bool {
	e := fc.e
	switch c.typ {
	case "OBJECTTYPE":
		return compareMatch(strings.EqualFold(filterObjectType(e, r), c.target), c.op)
	case "NAME":
		return c.cmpString(filterName(e, r))
	case "VALUE":
		v, ok := filterValue(e, r)
		return ok && c.cmpValue(v)
	case "DEVICENAME":
		p := filterPart(e, r)
		if p == nil {
			return false
		}
		_, ds, dev := e.partDeviceset(p)
		if ds == nil || dev == nil {
			return false
		}
		return c.cmpString(deviceName(ds.Name, p.Technology, dev.Name))
	case "WIDTH", "LENGTH", "POSITIONX", "POSITIONY":
		v, ok := filterLength(r, c.typ)
		return ok && c.cmpNumber(v, true)
	case "ROTATION":
		v, ok := filterRotation(r)
		return ok && c.cmpNumber(v, false)
	case "PADCOUNT":
		el, ok := r.Obj.(*eagle.Element)
		return ok && c.cmpNumber(float64(len(e.elementPads(el))), false)
	case "VIASHAPE":
		v, ok := r.Obj.(*eagle.Via)
		return ok && c.cmpString(v.Shape)
	case "PADSHAPE":
		el, ok := r.Obj.(*eagle.Element)
		if !ok {
			return false
		}
		if pkg := e.elementPackage(el); pkg != nil {
			for _, it := range pkg.Items {
				if pd, ok := it.(*eagle.Pad); ok && c.cmpString(pd.Shape) {
					return true
				}
			}
		}
		return false
	case "ISLOCKED":
		el, ok := r.Obj.(*eagle.Element)
		return ok && el.Locked
	case "ISMIRRORED":
		switch o := r.Obj.(type) {
		case *eagle.Instance:
			return o.Rot.Mirror
		case *eagle.Element:
			return o.Rot.Mirror
		case *eagle.Text:
			return o.Rot.Mirror
		case *eagle.Attribute:
			return o.Rot.Mirror
		}
		return false
	case "INNETCLASS":
		cl, ok := filterClass(e, r)
		return ok && c.matchName(cl)
	case "INFILTER":
		if fc.depth > 8 {
			return false
		}
		x, ok := e.savedFilter(c.target, false)
		if !ok {
			return false
		}
		n, err := e.parseFilter(x)
		if err != nil {
			return false
		}
		return n.eval(&filterCtx{e: e, depth: fc.depth + 1}, r)
	case "INLIBRARY":
		switch o := r.Obj.(type) {
		case *eagle.Element:
			return c.matchName(o.Library)
		}
		if p := filterPart(e, r); p != nil {
			return c.matchName(p.Library)
		}
		return false
	case "HAS3DMODEL":
		switch o := r.Obj.(type) {
		case *eagle.Element:
			return o.Package3dUrn != ""
		}
		if p := filterPart(e, r); p != nil {
			return p.Package3dUrn != ""
		}
		return false
	case "ONLAYER":
		l, ok := filterLayer(r)
		if !ok {
			return false
		}
		if n, err := strconv.Atoi(c.target); err == nil {
			return n == l
		}
		if want, err := e.resolveLayer(c.target); err == nil {
			return want == l
		}
		return false
	case "INNET", "ONSIGNAL":
		for _, n := range filterNets(e, r) {
			if c.matchName(n) {
				return true
			}
		}
		return false
	case "ONSHEET":
		n, err := strconv.Atoi(c.target)
		return err == nil && e.Kind == Schematic && n == e.Sheet+1
	case "HASATTRIBUTE":
		for _, a := range filterAttributes(e, r) {
			if c.matchName(a) {
				return true
			}
		}
		return false
	case "HASFOOTPRINT":
		switch o := r.Obj.(type) {
		case *eagle.Element:
			return c.matchName(o.Package)
		}
		if p := filterPart(e, r); p != nil {
			if _, _, dev := e.partDeviceset(p); dev != nil && dev.Package.Set {
				return c.matchName(dev.Package.V)
			}
		}
		return false
	case "HASPIN":
		for _, n := range filterPins(e, r) {
			if c.matchName(n) {
				return true
			}
		}
		return false
	case "HASPAD":
		for _, n := range filterPads(e, r) {
			if c.matchName(n) {
				return true
			}
		}
		return false
	}
	// ISMEMBEROFBUS, ISSIMREADY, REQUIRESSPICEMODEL, HASSPICEMODEL,
	// INMODULE: not modeled; nothing matches.
	return false
}

func compareMatch(eq bool, op string) bool {
	if op == "!=" {
		return !eq
	}
	return eq
}

// globMatch matches a name against a pattern with "*" wildcards,
// ignoring case.
func globMatch(pattern, s string) bool {
	ok, err := path.Match(strings.ReplaceAll(strings.ReplaceAll(strings.ToUpper(pattern), "[", "\\["), "?", "\\?"), strings.ToUpper(s))
	return err == nil && ok
}

func (c *filterCrit) matchName(s string) bool { return globMatch(c.target, s) }

func (c *filterCrit) cmpString(s string) bool {
	switch c.op {
	case "=", "!=":
		return compareMatch(globMatch(c.target, s), c.op)
	}
	a, b := strings.ToUpper(s), strings.ToUpper(c.target)
	switch c.op {
	case "<":
		return a < b
	case ">":
		return a > b
	case "<=":
		return a <= b
	case ">=":
		return a >= b
	}
	return false
}

func (c *filterCrit) cmpValue(v string) bool {
	if !c.quoted && !strings.Contains(c.target, "*") {
		a, ok1 := spiceNumber(v)
		b, ok2 := spiceNumber(c.target)
		if ok1 && ok2 {
			return cmpFloat(a, b, c.op)
		}
	}
	if c.quoted && (c.op == "=" || c.op == "!=") {
		return compareMatch(strings.EqualFold(v, c.target), c.op)
	}
	return c.cmpString(v)
}

// cmpNumber compares a number (lengths in mm with length set) with the
// target.
func (c *filterCrit) cmpNumber(v float64, length bool) bool {
	t := strings.ToLower(strings.TrimSpace(c.target))
	scale := 1.0
	if length {
		scale = 25.4 // inch by default
		if strings.HasSuffix(t, "cm") {
			t, scale = t[:len(t)-2], 10
		} else if n, err := command.ParseNumber(t); err == nil && n.Unit != "" {
			t, scale = strconv.FormatFloat(n.Value, 'g', -1, 64), command.UnitMM(n.Unit)
		}
	}
	b, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return false
	}
	return cmpFloat(v, b*scale, c.op)
}

func cmpFloat(a, b float64, op string) bool {
	const eps = 1e-9
	eq := math.Abs(a-b) <= eps*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
	switch op {
	case "=":
		return eq
	case "!=":
		return !eq
	case "<":
		return a < b && !eq
	case ">":
		return a > b && !eq
	case "<=":
		return a < b || eq
	case ">=":
		return a > b || eq
	}
	return false
}

// spiceNumber parses a value as SPICE does: a number with an optional
// scale factor (T, G, Meg, k, m, u, n, p, f) and unit (V, A, F, Hz, H, s).
func spiceNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.' || s[i] == '-' || s[i] == '+' ||
		(s[i] == 'e' || s[i] == 'E') && i > 0 && i+1 < len(s) && (s[i+1] >= '0' && s[i+1] <= '9' || s[i+1] == '-' || s[i+1] == '+')) {
		i++
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0, false
	}
	rest := strings.ToLower(s[i:])
	scales := []struct {
		p string
		f float64
	}{{"meg", 1e6}, {"t", 1e12}, {"g", 1e9}, {"k", 1e3}, {"m", 1e-3}, {"u", 1e-6}, {"µ", 1e-6}, {"n", 1e-9}, {"p", 1e-12}, {"f", 1e-15}}
	for _, sc := range scales {
		if strings.HasPrefix(rest, sc.p) {
			// "f" alone is femto; "F" after a number could also be farad.
			v *= sc.f
			rest = rest[len(sc.p):]
			break
		}
	}
	switch rest {
	case "", "v", "a", "f", "hz", "h", "s", "ohm", "Ω":
		return v, true
	}
	return 0, false
}

// --- object properties ------------------------------------------------------------

func filterObjectType(e *Editor, r Ref) string {
	switch r.Kind {
	case RInstance:
		return "Part"
	case RElement:
		return "Device"
	case RWire:
		return "Wire"
	case RText:
		return "Text"
	case RLabel:
		return "Label"
	case RJunction:
		return "Junction"
	case RCircle:
		return "Circle"
	case RRect:
		return "Rectangle"
	case RFrame:
		return "Frame"
	case RAttribute:
		return "Attribute"
	case RVia:
		return "Via"
	case RHole:
		return "Hole"
	case RDimension:
		return "Dimension"
	case RPolygon:
		return "Polygon"
	}
	return ""
}

// filterPart returns the schematic part of an instance (or the part of a
// board element in a consistent pair).
func filterPart(e *Editor, r Ref) *eagle.Part {
	se := e.schematicEditor()
	if se == nil {
		return nil
	}
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		return se.partByName(o.Part)
	case *eagle.Element:
		return se.partByName(o.Name)
	}
	return nil
}

func filterName(e *Editor, r Ref) string {
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		if p := e.partByName(o.Part); p != nil {
			_, ds, _ := e.partDeviceset(p)
			return scene.InstanceName(o.Part, ds, o.Gate)
		}
		return o.Part
	case *eagle.Element:
		return o.Name
	case *eagle.Attribute:
		return o.Name
	}
	switch ow := r.Owner.(type) {
	case *eagle.Net:
		return ow.Name
	case *eagle.Bus:
		return ow.Name
	case *eagle.Signal:
		return ow.Name
	}
	return ""
}

func filterValue(e *Editor, r Ref) (string, bool) {
	switch o := r.Obj.(type) {
	case *eagle.Element:
		return o.Value, true
	case *eagle.Instance:
		if p := e.partByName(o.Part); p != nil {
			return e.elementValueIn(p, e.AssemblyVariant()), true
		}
	}
	return "", false
}

func filterLength(r Ref, typ string) (float64, bool) {
	var at geom.Pt
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		switch typ {
		case "WIDTH":
			return o.Width.MM(), true
		case "LENGTH":
			return wireLength(o), true
		}
		at = pt(o.X1, o.Y1)
	case *eagle.Instance:
		at = pt(o.X, o.Y)
	case *eagle.Element:
		at = pt(o.X, o.Y)
	case *eagle.Via:
		at = pt(o.X, o.Y)
	case *eagle.Hole:
		at = pt(o.X, o.Y)
	case *eagle.Text:
		at = pt(o.X, o.Y)
	case *eagle.Circle:
		if typ == "WIDTH" {
			return o.Width.MM(), true
		}
		at = pt(o.X, o.Y)
	case *eagle.Junction:
		at = pt(o.X, o.Y)
	case *eagle.Label:
		at = pt(o.X, o.Y)
	case *eagle.Attribute:
		if !o.X.Set {
			return 0, false
		}
		at = pt(o.X.V, o.Y.Or(0))
	case *eagle.Polygon:
		if typ == "WIDTH" {
			return o.Width.MM(), true
		}
		return 0, false
	default:
		return 0, false
	}
	switch typ {
	case "POSITIONX":
		return at.X, true
	case "POSITIONY":
		return at.Y, true
	}
	return 0, false
}

func wireLength(w *eagle.Wire) float64 {
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	d := math.Hypot(b.X-a.X, b.Y-a.Y)
	if w.Curve != 0 {
		th := math.Abs(w.Curve) * math.Pi / 180
		return d / (2 * math.Sin(th/2)) * th
	}
	return d
}

func filterRotation(r Ref) (float64, bool) {
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		return o.Rot.Angle, true
	case *eagle.Element:
		return o.Rot.Angle, true
	case *eagle.Text:
		return o.Rot.Angle, true
	case *eagle.Attribute:
		return o.Rot.Angle, true
	case *eagle.Label:
		return o.Rot.Angle, true
	}
	return 0, false
}

func filterLayer(r Ref) (int, bool) {
	switch o := r.Obj.(type) {
	case *eagle.Wire:
		return o.Layer, true
	case *eagle.Text:
		return o.Layer, true
	case *eagle.Circle:
		return o.Layer, true
	case *eagle.Rectangle:
		return o.Layer, true
	case *eagle.Polygon:
		return o.Layer, true
	case *eagle.Smd:
		return o.Layer, true
	case *eagle.Attribute:
		if o.Layer.Set {
			return o.Layer.V, true
		}
	case *eagle.Element:
		if o.Rot.Mirror {
			return 16, true
		}
		return 1, true
	}
	return 0, false
}

func filterClass(e *Editor, r Ref) (string, bool) {
	num := -1
	switch ow := r.Owner.(type) {
	case *eagle.Net:
		num = ow.Class
	case *eagle.Signal:
		num = ow.Class
	}
	if num < 0 {
		return "", false
	}
	var cls *eagle.Classes
	if s := e.File.Drawing.Schematic; s != nil {
		cls = s.Classes
	} else if b := e.File.Drawing.Board; b != nil {
		cls = b.Classes
	}
	if cls != nil {
		for _, c := range cls.Classes {
			if c.Number == num {
				return c.Name, true
			}
		}
	}
	return "", false
}

// filterNets lists the nets (signals) an object is on: its own, or those
// its part's pins (element's pads) connect to.
func filterNets(e *Editor, r Ref) []string {
	switch ow := r.Owner.(type) {
	case *eagle.Net:
		return []string{ow.Name}
	case *eagle.Signal:
		return []string{ow.Name}
	}
	var out []string
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		s := e.File.Drawing.Schematic
		for _, sh := range s.Sheets.Sheets {
			if sh.Nets == nil {
				continue
			}
			for _, n := range sh.Nets.Nets {
				for _, seg := range n.Segments {
					for _, it := range seg.Items {
						if pr, ok := it.(*eagle.Pinref); ok && pr.Part == o.Part {
							out = append(out, n.Name)
						}
					}
				}
			}
		}
	case *eagle.Element:
		if sg := e.File.Drawing.Board.Signals; sg != nil {
			for _, s := range sg.Signals {
				for _, it := range s.Items {
					if cr, ok := it.(*eagle.Contactref); ok && cr.Element == o.Name {
						out = append(out, s.Name)
					}
				}
			}
		}
	}
	return out
}

func filterAttributes(e *Editor, r Ref) []string {
	var out []string
	switch o := r.Obj.(type) {
	case *eagle.Element:
		for _, a := range o.Attributes {
			out = append(out, a.Name)
		}
	case *eagle.Instance:
		if p := e.partByName(o.Part); p != nil {
			for _, a := range p.Attributes {
				out = append(out, a.Name)
			}
			if _, _, dev := e.partDeviceset(p); dev != nil && dev.Technologies != nil {
				for _, t := range dev.Technologies.Technologies {
					if t.Name == p.Technology {
						for _, a := range t.Attributes {
							out = append(out, a.Name)
						}
					}
				}
			}
		}
	}
	return out
}

func filterPins(e *Editor, r Ref) []string {
	in, ok := r.Obj.(*eagle.Instance)
	if !ok {
		return nil
	}
	p := e.partByName(in.Part)
	if p == nil {
		return nil
	}
	lib, ds, _ := e.partDeviceset(p)
	if lib == nil || ds == nil || ds.Gates == nil || lib.Symbols == nil {
		return nil
	}
	var out []string
	for _, g := range ds.Gates.Gates {
		for _, s := range lib.Symbols.Symbols {
			if s.Name != g.Symbol {
				continue
			}
			for _, it := range s.Items {
				if pin, ok := it.(*eagle.Pin); ok {
					out = append(out, pin.Name)
				}
			}
		}
	}
	return out
}

func filterPads(e *Editor, r Ref) []string {
	var out []string
	switch o := r.Obj.(type) {
	case *eagle.Element:
		for _, c := range e.elementPads(o) {
			out = append(out, c.name)
		}
	case *eagle.Instance:
		if p := e.partByName(o.Part); p != nil {
			if _, _, dev := e.partDeviceset(p); dev != nil && dev.Connects != nil {
				for _, c := range dev.Connects.Connects {
					out = append(out, strings.Fields(c.Pad)...)
				}
			}
		}
	}
	return out
}

// --- compatibility note -------------------------------------------------------------

// filterNoteText is the compatibility note Eagle writes into drawings
// with saved filters.
const filterNoteText = "\nSince Version 9.5, EAGLE supports Filter expressions saved in design. \nFilters found in the design will not be understood with this version. Update EAGLE to the latest version\nfor full support of Filters and Filter expressions. \n"

// syncFilterNote adds the compatibility note about saved filters when the
// drawing has filters (Eagle adds it when writing such a drawing).
func (e *Editor) syncFilterNote() {
	if e.File == nil || e.File.Drawing == nil || e.File.Drawing.Filters == nil || len(e.File.Drawing.Filters.Filters) == 0 {
		return
	}
	x := e.File.Eagle
	for _, c := range []*eagle.Compatibility{x.Compatibility, x.Compatibility2} {
		if c == nil {
			continue
		}
		for _, n := range c.Notes {
			if strings.Contains(n.Text, "Filter expressions") {
				return
			}
		}
	}
	if x.Compatibility2 == nil {
		x.Compatibility2 = eagle.NewCompatibility()
	}
	x.Compatibility2.Notes = append(x.Compatibility2.Notes, &eagle.Note{Version: "9.5", Severity: "warning", Text: filterNoteText})
}
