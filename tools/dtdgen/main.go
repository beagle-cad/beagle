// Command dtdgen generates Go types, a decoder, and an Eagle-compatible writer
// for the Eagle XML file format from Eagle's published DTD.
//
//	go run ./tools/dtdgen -dtd eagle-9.6.1/doc/eagle.dtd -out internal/eagle/zz_generated.go
//
// The DTD itself is not copied into the repository; it is read from a local
// Eagle installation at generation time. Writer conventions that the DTD does
// not express (which default-valued attributes Eagle still writes) live in
// writePolicy below and in internal/eagle/policy.go.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type attrDef struct {
	Name     string
	Entity   string   // entity name if the type was %Entity;
	Enum     []string // enumeration values, if any
	Raw      string   // raw type (CDATA, ID, IDREFS)
	Default  string
	Required bool
	Implied  bool
}

type cm struct { // content model node
	kind  byte // 'n' name, ',' seq, '|' choice
	name  string
	kids  []*cm
	occur byte // 0, '?', '*', '+'
}

type elemDef struct {
	Name    string
	Content string // raw
	Model   *cm
	Empty   bool
	PCData  bool
	Attrs   []*attrDef
}

var (
	reComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reEntity  = regexp.MustCompile(`<!ENTITY\s+%\s+(\w+)\s+"([^"]*)"\s*>`)
	reElement = regexp.MustCompile(`(?s)<!ELEMENT\s+([\w.-]+)\s+(.*?)>`)
	reAttlist = regexp.MustCompile(`(?s)<!ATTLIST\s+([\w.-]+)(.*?)>`)
	reAttr    = regexp.MustCompile(`([\w.-]+)\s+(%\w+;|\([^)]*\)|[A-Z]+)\s+(#REQUIRED|#IMPLIED|"[^"]*")`)
)

func parseDTD(src string) (map[string]*elemDef, []string, map[string]string) {
	src = reComment.ReplaceAllString(src, "")
	ents := map[string]string{}
	for _, m := range reEntity.FindAllStringSubmatch(src, -1) {
		ents[m[1]] = m[2]
	}
	elems := map[string]*elemDef{}
	var order []string
	for _, m := range reElement.FindAllStringSubmatch(src, -1) {
		e := &elemDef{Name: m[1], Content: strings.TrimSpace(m[2])}
		switch e.Content {
		case "EMPTY":
			e.Empty = true
		case "(#PCDATA)":
			e.PCData = true
		default:
			e.Model = parseModel(e.Content)
		}
		if _, dup := elems[e.Name]; !dup {
			order = append(order, e.Name)
		}
		elems[e.Name] = e
	}
	for _, m := range reAttlist.FindAllStringSubmatch(src, -1) {
		e := elems[m[1]]
		if e == nil {
			panic("ATTLIST for unknown element " + m[1])
		}
		for _, a := range reAttr.FindAllStringSubmatch(m[2], -1) {
			d := &attrDef{Name: a[1]}
			t := a[2]
			if strings.HasPrefix(t, "%") {
				d.Entity = strings.TrimSuffix(strings.TrimPrefix(t, "%"), ";")
				t = ents[d.Entity]
				// Resolve chained entities like %Coord; -> %Real; -> CDATA.
				for strings.HasPrefix(t, "%") {
					t = ents[strings.TrimSuffix(strings.TrimPrefix(t, "%"), ";")]
				}
			}
			if strings.HasPrefix(t, "(") {
				for _, v := range strings.Split(strings.Trim(t, "()"), "|") {
					d.Enum = append(d.Enum, strings.TrimSpace(v))
				}
			} else {
				d.Raw = t
			}
			switch a[3] {
			case "#REQUIRED":
				d.Required = true
			case "#IMPLIED":
				d.Implied = true
			default:
				d.Default = strings.Trim(a[3], `"`)
			}
			e.Attrs = append(e.Attrs, d)
		}
	}
	return elems, order, ents
}

func parseModel(s string) *cm {
	toks := tokenize(s)
	p := 0
	var parseGroup func() *cm
	parseItem := func() *cm {
		var n *cm
		if toks[p] == "(" {
			p++
			n = parseGroup()
			if toks[p] != ")" {
				panic("expected ) in " + s)
			}
			p++
		} else {
			n = &cm{kind: 'n', name: toks[p]}
			p++
		}
		if p < len(toks) && (toks[p] == "?" || toks[p] == "*" || toks[p] == "+") {
			n.occur = toks[p][0]
			p++
		}
		return n
	}
	parseGroup = func() *cm {
		g := &cm{kind: ','}
		g.kids = append(g.kids, parseItem())
		for p < len(toks) && (toks[p] == "," || toks[p] == "|") {
			g.kind = toks[p][0]
			p++
			g.kids = append(g.kids, parseItem())
		}
		return g
	}
	root := parseItem()
	return root
}

func tokenize(s string) []string {
	var toks []string
	cur := ""
	flush := func() {
		if cur != "" {
			toks = append(toks, cur)
			cur = ""
		}
	}
	for _, r := range s {
		switch {
		case strings.ContainsRune("(),|?*+", r):
			flush()
			toks = append(toks, string(r))
		case unicode.IsSpace(r):
			flush()
		default:
			cur += string(r)
		}
	}
	flush()
	return toks
}

// slot is one field in a generated struct that holds child elements.
type slot struct {
	Field string
	Kind  byte     // '1' single (pointer), '*' slice of one type, 'c' choice list ([]Elem)
	Names []string // accepted element names
	Index int
}

func slotsFor(e *elemDef) []*slot {
	if e.Model == nil {
		return nil
	}
	var items []*cm
	root := e.Model
	if root.kind == 'n' || root.kind == '|' && root.occur != 0 {
		items = []*cm{root}
	} else if root.kind == ',' && root.occur == 0 {
		items = root.kids
	} else if root.kind == ',' {
		items = []*cm{root}
	} else { // choice without occurrence: (library | schematic | board)
		items = []*cm{root}
	}
	var out []*slot
	add := func(s *slot) {
		s.Index = len(out)
		out = append(out, s)
	}
	for _, it := range items {
		switch {
		case it.kind == 'n' && (it.occur == '*' || it.occur == '+'):
			add(&slot{Field: plural(goName(it.name)), Kind: '*', Names: []string{it.name}})
		case it.kind == 'n':
			add(&slot{Field: goName(it.name), Kind: '1', Names: []string{it.name}})
		case it.kind == '|' && it.occur != 0:
			var names []string
			for _, k := range it.kids {
				names = append(names, k.name)
			}
			add(&slot{Field: "Items", Kind: 'c', Names: names})
		case it.kind == '|':
			for _, k := range it.kids {
				add(&slot{Field: goName(k.name), Kind: '1', Names: []string{k.name}})
			}
		case it.kind == ',' && len(it.kids) == 1 && it.kids[0].kind == 'n':
			// (note)* style
			add(&slot{Field: plural(goName(it.kids[0].name)), Kind: '*', Names: []string{it.kids[0].name}})
		default:
			panic(fmt.Sprintf("unsupported content model in %s: %s", e.Name, e.Content))
		}
	}
	// Disambiguate duplicate field names (eagle has compatibility twice).
	seen := map[string]int{}
	for _, s := range out {
		seen[s.Field]++
		if seen[s.Field] > 1 {
			s.Field = fmt.Sprintf("%s%d", s.Field, seen[s.Field])
		}
	}
	return out
}

func goName(s string) string {
	var b strings.Builder
	up := true
	for _, r := range s {
		if r == '_' || r == '-' || r == '.' {
			up = true
			continue
		}
		if up {
			b.WriteRune(unicode.ToUpper(r))
			up = false
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func plural(s string) string {
	switch {
	case strings.HasSuffix(s, "s"), strings.HasSuffix(s, "x"):
		return s + "es"
	case strings.HasSuffix(s, "y"):
		return s[:len(s)-1] + "ies"
	}
	return s + "s"
}

type goAttr struct {
	*attrDef
	Field  string
	GoType string // Coord, int, float64, bool, string, Rotation
	Opt    bool   // stored as Opt[T]
	DefLit string // Go literal for the default (when not Opt)
}

// preserve lists attributes whose presence must be kept exactly as read,
// because Eagle writes them in some contexts and omits them in others in a
// way that is not a function of the value.
var preserve = map[string]bool{
	"library.name":              true, // absent in standalone .lbr files
	"attribute.constant":        true, // written in some technology attributes only
	"setting.alwaysvectorfont":  true,
	"setting.verticaltext":      true,
	"setting.keepoldvectorfont": true,
}

func typeAttr(e *elemDef, a *attrDef) *goAttr {
	g := &goAttr{attrDef: a, Field: goName(a.Name)}
	switch a.Entity {
	case "Coord", "Dimension":
		g.GoType = "Coord"
	case "Int", "Layer", "Class":
		g.GoType = "int"
	case "Real", "WireCurve":
		g.GoType = "float64"
	case "Bool":
		g.GoType = "bool"
	case "Rotation":
		g.GoType = "Rotation"
	default:
		g.GoType = "string"
	}
	if t, ok := typeOverride[e.Name+"."+a.Name]; ok {
		g.GoType = t
	}
	if a.Name == "version" { // "9.6.1" is not a real number
		g.GoType = "string"
	}
	if a.Implied || preserve[e.Name+"."+a.Name] || (a.Default == "" && !a.Required && g.GoType != "string") {
		g.Opt = true
	}
	if !g.Opt && !a.Required {
		switch g.GoType {
		case "Coord":
			g.DefLit = fmt.Sprintf("MustCoord(%q)", a.Default)
		case "int":
			g.DefLit = a.Default
		case "float64":
			g.DefLit = a.Default
		case "bool":
			g.DefLit = fmt.Sprint(a.Default == "yes")
		case "Rotation":
			g.DefLit = fmt.Sprintf("MustRotation(%q)", a.Default)
		default:
			g.DefLit = fmt.Sprintf("%q", a.Default)
		}
	}
	return g
}

func main() {
	dtd := flag.String("dtd", "eagle-9.6.1/doc/eagle.dtd", "path to eagle.dtd")
	out := flag.String("out", "internal/eagle/zz_generated.go", "output file")
	flag.Parse()
	src, err := os.ReadFile(*dtd)
	if err != nil {
		panic(err)
	}
	elems, order, _ := parseDTD(string(src))
	sort.Strings(order)
	// Attributes Eagle 9.6.1 writes that the DTD does not declare, inserted
	// after the named attribute so they are written in Eagle's order.
	for _, x := range undeclared {
		e := elems[x.elem]
		for i, a := range e.Attrs {
			if a.Name == x.after {
				na := &attrDef{Name: x.name, Raw: "CDATA", Implied: true}
				e.Attrs = append(e.Attrs[:i+1], append([]*attrDef{na}, e.Attrs[i+1:]...)...)
				break
			}
		}
	}
	for _, e := range elems {
		reorder(e)
	}

	var b bytes.Buffer
	p := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	p("// Code generated by tools/dtdgen from the Eagle 9.6.1 DTD; DO NOT EDIT.\n\n")
	p("package eagle\n\n")
	p("// ElementNames lists every element defined by the DTD.\n")
	p("var ElementNames = []string{")
	for _, n := range order {
		p("%q,", n)
	}
	p("}\n\n")

	for _, n := range order {
		e := elems[n]
		tn := goName(n)
		slots := slotsFor(e)
		var attrs []*goAttr
		fieldNames := map[string]bool{}
		for _, a := range e.Attrs {
			ga := typeAttr(e, a)
			attrs = append(attrs, ga)
			fieldNames[ga.Field] = true
		}
		for _, s := range slots {
			if fieldNames[s.Field] {
				// Attribute and child share a name; suffix the child field.
				s.Field += "Elem"
			}
			fieldNames[s.Field] = true
		}

		// Struct.
		p("// %s is the <%s> element.\ntype %s struct {\n", tn, n, tn)
		for _, a := range attrs {
			t := a.GoType
			if a.Opt {
				t = "Opt[" + t + "]"
			}
			p("\t%s %s // %s", a.Field, t, a.Name)
			if a.Required {
				p(" (required)")
			} else if !a.Opt {
				p(" default %q", a.Default)
			}
			p("\n")
		}
		if e.PCData {
			p("\tText string\n")
		}
		for _, s := range slots {
			switch s.Kind {
			case '1':
				p("\t%s *%s\n", s.Field, goName(s.Names[0]))
			case '*':
				p("\t%s []*%s\n", s.Field, goName(s.Names[0]))
			case 'c':
				p("\t%s []Elem // one of: %s\n", s.Field, strings.Join(s.Names, ", "))
			}
		}
		p("\tExtra []Attr // attributes not in the DTD, preserved\n")
		p("\tUnknown []*Node // child elements not in the DTD, preserved\n")
		p("}\n\n")
		p("func (*%s) ElemName() string { return %q }\n\n", tn, n)

		// New with defaults.
		p("// New%s returns a <%s> with DTD default attribute values.\n", tn, n)
		p("func New%s() *%s {\n\tv := &%s{}\n", tn, tn, tn)
		for _, a := range attrs {
			if a.DefLit != "" && a.DefLit != `""` && a.DefLit != "0" && a.DefLit != "false" {
				p("\tv.%s = %s\n", a.Field, a.DefLit)
			}
		}
		p("\treturn v\n}\n\n")

		// Decode.
		p("func decode%s(n *Node, d *decoder) *%s {\n\tv := New%s()\n", tn, tn, tn)
		p("\tfor _, a := range n.Attrs {\n\t\tswitch a.Name {\n")
		for _, a := range attrs {
			p("\t\tcase %q:\n", a.Name)
			parse := map[string]string{
				"Coord": "d.coord", "int": "d.int", "float64": "d.real", "bool": "d.bool",
				"Rotation": "d.rot", "string": "",
			}[a.GoType]
			val := "a.Value"
			if parse != "" {
				val = fmt.Sprintf("%s(n, a)", parse)
			}
			if a.Opt {
				p("\t\t\tv.%s = Some(%s)\n", a.Field, val)
			} else {
				p("\t\t\tv.%s = %s\n", a.Field, val)
			}
		}
		p("\t\tdefault:\n\t\t\tv.Extra = append(v.Extra, a)\n\t\t}\n\t}\n")
		for _, a := range attrs {
			if a.Required {
				p("\tif !n.Has(%q) { d.missing(n, %q) }\n", a.Name, a.Name)
			}
		}
		if e.PCData {
			p("\tv.Text = n.Text\n")
		}
		if len(slots) > 0 {
			// Names that occur in more than one slot need positional assignment.
			count := map[string]int{}
			for _, s := range slots {
				for _, nm := range s.Names {
					count[nm]++
				}
			}
			needPos := false
			for _, c := range count {
				if c > 1 {
					needPos = true
				}
			}
			if needPos {
				p("\tpos := 0\n")
			}
			p("\tfor _, c := range n.Children {\n\t\tswitch c.Name {\n")
			byName := map[string][]*slot{}
			var names []string
			for _, s := range slots {
				for _, nm := range s.Names {
					if byName[nm] == nil {
						names = append(names, nm)
					}
					byName[nm] = append(byName[nm], s)
				}
			}
			for _, nm := range names {
				ss := byName[nm]
				p("\t\tcase %q:\n", nm)
				x := fmt.Sprintf("decode%s(c, d)", goName(nm))
				if len(ss) == 1 {
					s := ss[0]
					switch s.Kind {
					case '1':
						p("\t\t\tv.%s = %s\n", s.Field, x)
					case '*':
						p("\t\t\tv.%s = append(v.%s, %s)\n", s.Field, s.Field, x)
					case 'c':
						p("\t\t\tv.%s = append(v.%s, %s)\n", s.Field, s.Field, x)
					}
					if needPos {
						p("\t\t\tpos = %d\n", s.Index+1)
					}
				} else {
					for i, s := range ss {
						if i < len(ss)-1 {
							p("\t\t\tif pos <= %d {\n\t\t\t\tv.%s = %s\n\t\t\t\tpos = %d\n\t\t\t\tcontinue\n\t\t\t}\n", s.Index, s.Field, x, s.Index+1)
						} else {
							p("\t\t\tv.%s = %s\n\t\t\tpos = %d\n", s.Field, x, s.Index+1)
						}
					}
				}
			}
			p("\t\tdefault:\n\t\t\tv.Unknown = append(v.Unknown, c)\n\t\t}\n\t}\n")
		} else if !e.PCData {
			p("\tv.Unknown = append(v.Unknown, n.Children...)\n")
		}
		p("\treturn v\n}\n\n")

		// Encode.
		p("func (v *%s) encode(w *writer, parent string) {\n", tn)
		p("\tw.open(%q)\n", n)
		for _, a := range attrs {
			emit := map[string]string{
				"Coord": "w.coord", "int": "w.int", "float64": "w.real", "bool": "w.bool",
				"Rotation": "w.rot", "string": "w.str",
			}[a.GoType]
			key := n + "." + a.Name
			switch {
			case a.Opt:
				p("\tif v.%s.Set {\n\t\t%s(%q, v.%s.V)\n\t}\n", a.Field, emit, a.Name, a.Field)
			case a.Required:
				p("\t%s(%q, v.%s)\n", emit, a.Name, v(a))
			default:
				p("\tif v.%s != %s || alwaysWrite(%q, parent, v) {\n\t\t%s(%q, v.%s)\n\t}\n", a.Field, a.DefLit, key, emit, a.Name, a.Field)
			}
		}
		p("\tw.extra(v.Extra)\n")
		hasAttrs := len(attrs) > 0
		switch {
		case e.PCData:
			p("\tw.textClose(%q, v.Text)\n", n)
		case len(slots) == 0:
			p("\tif len(v.Unknown) == 0 {\n\t\tw.selfClose()\n\t\treturn\n\t}\n\tw.endOpen()\n\tfor _, c := range v.Unknown {\n\t\tc.encode(w)\n\t}\n\tw.close(%q)\n", n)
		default:
			// Empty elements that carry attributes self-close; pure containers
			// are written as an open/close pair.
			var conds []string
			for _, s := range slots {
				switch s.Kind {
				case '1':
					conds = append(conds, fmt.Sprintf("v.%s == nil", s.Field))
				default:
					conds = append(conds, fmt.Sprintf("len(v.%s) == 0", s.Field))
				}
			}
			conds = append(conds, "len(v.Unknown) == 0")
			if hasAttrs {
				p("\tif %s && w.selfClosing(%q) {\n\t\tw.selfClose()\n\t\treturn\n\t}\n", strings.Join(conds, " && "), n)
			}
			p("\tw.endOpen()\n")
			for _, s := range encodeOrder(e, slots) {
				switch s.Kind {
				case '1':
					p("\tif v.%s != nil {\n\t\tv.%s.encode(w, %q)\n\t}\n", s.Field, s.Field, n)
				case '*':
					p("\tfor _, c := range v.%s {\n\t\tc.encode(w, %q)\n\t}\n", s.Field, n)
				case 'c':
					p("\tfor _, c := range v.%s {\n\t\tc.encode(w, %q)\n\t}\n", s.Field, n)
				}
			}
			p("\tfor _, c := range v.Unknown {\n\t\tc.encode(w)\n\t}\n")
			p("\tw.close(%q)\n", n)
		}
		p("}\n\n")
	}

	// Choice-list decoder for Elem values (used by callers that build lists).
	p("// DecodeElem decodes any DTD element from a node, or returns nil.\n")
	p("func decodeElem(n *Node, d *decoder) Elem {\n\tswitch n.Name {\n")
	for _, n := range order {
		p("\tcase %q:\n\t\treturn decode%s(n, d)\n", n, goName(n))
	}
	p("\t}\n\treturn nil\n}\n")

	formatted, err := format.Source(b.Bytes())
	if err != nil {
		os.WriteFile(*out+".broken", b.Bytes(), 0o644)
		panic(err)
	}
	if err := os.WriteFile(*out, formatted, 0o644); err != nil {
		panic(err)
	}
	fmt.Printf("generated %d element types into %s\n", len(order), *out)
}

func v(a *goAttr) string { return a.Field }

// undeclared lists attributes found in Eagle-written files but missing from
// the DTD.
var undeclared = []struct{ elem, name, after string }{
	{"note", "minversion", "version"},
	{"pinmapping", "isdevicewide", "isusermap"}, // the DTD misspells it "iddevicewide"
	{"probe", "probetype", "xref"},
	{"attribute", "locked", "y"}, // attributes of locked elements
}

// attrOrder overrides the DTD declaration order where Eagle writes
// attributes in a different order. Attributes not listed keep DTD order
// after the listed ones.
var attrOrder = map[string][]string{
	"dimension": {"x1", "y1", "x2", "y2", "x3", "y3", "textsize", "textratio", "layer", "dtype"},
	"variant":   {"name", "populate", "technology", "value"},
	// Eagle writes a text's line distance before its rotation
	// (tools/parity sch-text).
	"text": {"x", "y", "size", "layer", "font", "ratio", "distance", "rot", "align"},
}

// childOrder overrides the order in which child slots are written, by
// element name. Slots not listed keep DTD order after the listed ones.
var childOrder = map[string][]string{
	"drawing": {"settings", "grid", "layers", "library", "schematic", "board", "filters"},
	"part":    {"spice", "attribute", "variant"},
}

// typeOverride replaces the DTD type of an attribute where Eagle's files
// disagree with the DTD.
var typeOverride = map[string]string{
	"port.side": "string", // written as top/bottom/left/right
}

func encodeOrder(e *elemDef, slots []*slot) []*slot {
	ord, ok := childOrder[e.Name]
	if !ok {
		return slots
	}
	var out []*slot
	used := map[*slot]bool{}
	for _, n := range ord {
		for _, s := range slots {
			if !used[s] && s.Names[0] == n {
				out = append(out, s)
				used[s] = true
			}
		}
	}
	for _, s := range slots {
		if !used[s] {
			out = append(out, s)
		}
	}
	return out
}

func reorder(e *elemDef) {
	ord, ok := attrOrder[e.Name]
	if !ok {
		return
	}
	var out []*attrDef
	used := map[string]bool{}
	for _, n := range ord {
		for _, a := range e.Attrs {
			if a.Name == n {
				out = append(out, a)
				used[n] = true
			}
		}
	}
	for _, a := range e.Attrs {
		if !used[a.Name] {
			out = append(out, a)
		}
	}
	e.Attrs = out
}
