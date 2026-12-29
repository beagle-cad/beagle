package ulp

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// The XML functions. A tag is a path of element names from the document's
// root element ("root/body"); names
// are matched with their prefixes as written ("ns1:products"), without
// namespace processing. Where a path step matches several elements, all
// of them are followed. As in Eagle (which reads XML with a DOM parser),
// text nodes that hold only whitespace are dropped, and xmlelement writes
// an element back the way that DOM does: one space of indentation per
// level (the element itself at level one), a line end after each tag that
// isn't next to text, and each attribute followed by a space. If the XML
// code has an error, the functions give an empty result and a warning.

func init() {
	Register("xmlattribute", func(c *CallCtx) (Value, error) {
		doc, path, err := xmlArgs(c, 0)
		if err != nil || doc == nil {
			return Str(""), err
		}
		name, err := argStr(c, 2)
		if err != nil {
			return Str(""), err
		}
		e := doc.first(path)
		if e == nil {
			return Str(""), nil
		}
		v := ""
		for _, a := range e.attrs {
			if a.name == name {
				v = a.value // the last occurrence counts
			}
		}
		return Str(v), nil
	})
	Register("xmlattributes", func(c *CallCtx) (Value, error) {
		a, err := arrayRef(c, 0)
		if err != nil {
			return Int(0), err
		}
		doc, path, err := xmlArgs(c, 1)
		if err != nil {
			return Int(0), err
		}
		var names []string
		if doc != nil {
			if e := doc.first(path); e != nil {
				seen := map[string]bool{}
				for _, at := range e.attrs {
					if !seen[at.name] {
						seen[at.name] = true
						names = append(names, at.name)
					}
				}
			}
		}
		return Int(int64(len(names))), fillStrings(a, names)
	})
	Register("xmlelement", func(c *CallCtx) (Value, error) {
		doc, path, err := xmlArgs(c, 0)
		if err != nil || doc == nil {
			return Str(""), err
		}
		e := doc.first(path)
		if e == nil || e == doc {
			return Str(""), nil
		}
		var b strings.Builder
		e.save(&b, 1, nil, nil)
		return Str(b.String()), nil
	})
	Register("xmlelements", func(c *CallCtx) (Value, error) {
		a, err := arrayRef(c, 0)
		if err != nil {
			return Int(0), err
		}
		doc, path, err := xmlArgs(c, 1)
		if err != nil {
			return Int(0), err
		}
		var out []string
		if doc != nil {
			for _, e := range doc.find(path) {
				if e == doc {
					continue
				}
				var b strings.Builder
				e.save(&b, 1, nil, nil)
				out = append(out, b.String())
			}
		}
		return Int(int64(len(out))), fillStrings(a, out)
	})
	Register("xmltags", func(c *CallCtx) (Value, error) {
		a, err := arrayRef(c, 0)
		if err != nil {
			return Int(0), err
		}
		doc, path, err := xmlArgs(c, 1)
		if err != nil {
			return Int(0), err
		}
		var names []string
		if doc != nil {
			if e := doc.first(path); e != nil {
				seen := map[string]bool{}
				for _, k := range e.kids {
					if k.elem != nil && !seen[k.elem.name] {
						seen[k.elem.name] = true
						names = append(names, k.elem.name)
					}
				}
			}
		}
		return Int(int64(len(names))), fillStrings(a, names)
	})
	Register("xmltext", func(c *CallCtx) (Value, error) {
		doc, path, err := xmlArgs(c, 0)
		if err != nil || doc == nil {
			return Str(""), err
		}
		e := doc.first(path)
		if e == nil {
			return Str(""), nil
		}
		var b strings.Builder
		e.text(&b)
		return Str(b.String()), nil
	})
}

// xmlNode is an element; the document itself is a nameless element whose
// child is the root element.
type xmlNode struct {
	name  string
	attrs []xmlAttr
	kids  []xmlKid
}

type xmlAttr struct{ name, value string }

// xmlKid is a child: an element or a text (a CDATA section when cdata).
type xmlKid struct {
	elem  *xmlNode
	text  string
	cdata bool
}

// xmlArgs evaluates the xml and tag arguments at first and first+1 and
// parses the XML. A nil document (and no error) means the XML had an
// error, which has been reported as a warning.
func xmlArgs(c *CallCtx, first int) (*xmlNode, []string, error) {
	src, err := argStr(c, first)
	if err != nil {
		return nil, nil, err
	}
	tag, err := argStr(c, first+1)
	if err != nil {
		return nil, nil, err
	}
	doc, perr := parseXML(src)
	if perr != nil {
		warn(c.In, fmt.Sprintf("%v: XML error: %v", c.Pos(), perr))
		return nil, nil, nil
	}
	var path []string
	for _, p := range strings.Split(strings.Trim(tag, "/"), "/") {
		if p != "" {
			path = append(path, p)
		}
	}
	return doc, path, nil
}

func qname(n xml.Name) string {
	if n.Space != "" {
		return n.Space + ":" + n.Local
	}
	return n.Local
}

// parseXML parses XML code into its document node.
func parseXML(src string) (*xmlNode, error) {
	d := xml.NewDecoder(strings.NewReader(src))
	d.Strict = true
	doc := &xmlNode{}
	stack := []*xmlNode{doc}
	for {
		tok, err := d.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			if top == doc && len(doc.kids) > 0 {
				return nil, fmt.Errorf("line %d: more than one root element", lineOf(src, d.InputOffset()))
			}
			e := &xmlNode{name: qname(t.Name)}
			for _, a := range t.Attr {
				e.attrs = append(e.attrs, xmlAttr{qname(a.Name), a.Value})
			}
			top.kids = append(top.kids, xmlKid{elem: e})
			stack = append(stack, e)
		case xml.EndElement:
			if top == doc || qname(t.Name) != top.name {
				return nil, fmt.Errorf("line %d: unexpected end tag </%s>", lineOf(src, d.InputOffset()), qname(t.Name))
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			s := string(t)
			if top == doc {
				if strings.TrimSpace(s) != "" {
					return nil, fmt.Errorf("line %d: text outside the root element", lineOf(src, d.InputOffset()))
				}
				continue
			}
			if strings.TrimSpace(s) == "" {
				continue // whitespace only text is dropped
			}
			// The decoder doesn't tell CDATA sections from text; the
			// source does.
			cdata := false
			if start := int(d.InputOffset()) - len(s) - len("<![CDATA[]]>"); start >= 0 {
				cdata = strings.HasPrefix(src[start:], "<![CDATA[")
			}
			top.kids = append(top.kids, xmlKid{text: s, cdata: cdata})
		}
	}
	if len(stack) > 1 {
		return nil, fmt.Errorf("unclosed element <%s>", stack[len(stack)-1].name)
	}
	if len(doc.kids) == 0 {
		return nil, fmt.Errorf("no root element")
	}
	return doc, nil
}

func lineOf(src string, off int64) int {
	if off > int64(len(src)) {
		off = int64(len(src))
	}
	return strings.Count(src[:off], "\n") + 1
}

// find returns the elements a path leads to from the document, in
// document order.
func (n *xmlNode) find(path []string) []*xmlNode {
	cur := []*xmlNode{n}
	for _, step := range path {
		var next []*xmlNode
		for _, e := range cur {
			for _, k := range e.kids {
				if k.elem != nil && k.elem.name == step {
					next = append(next, k.elem)
				}
			}
		}
		cur = next
	}
	return cur
}

// first returns the first element a path leads to, or nil.
func (n *xmlNode) first(path []string) *xmlNode {
	if r := n.find(path); len(r) > 0 {
		return r[0]
	}
	return nil
}

// text writes an element's text: all its text, with the tags left out.
func (n *xmlNode) text(b *strings.Builder) {
	for _, k := range n.kids {
		if k.elem != nil {
			k.elem.text(b)
		} else {
			b.WriteString(k.text)
		}
	}
}

// save writes an element as XML at a depth (in the DOM's style); prev and
// next are its siblings (nil when none or when not text).
func (n *xmlNode) save(b *strings.Builder, depth int, prev, next *xmlKid) {
	if prev == nil || prev.elem != nil {
		b.WriteString(strings.Repeat(" ", depth))
	}
	b.WriteString("<" + n.name)
	if len(n.attrs) > 0 {
		b.WriteByte(' ')
		for _, a := range n.attrs {
			b.WriteString(a.name + `="` + xmlEscape(a.value, true) + `" `)
		}
	}
	if len(n.kids) == 0 {
		b.WriteString("/>")
	} else {
		b.WriteByte('>')
		if n.kids[0].elem != nil {
			b.WriteByte('\n')
		}
		for i := range n.kids {
			k := &n.kids[i]
			if k.elem == nil {
				if k.cdata {
					b.WriteString("<![CDATA[" + k.text + "]]>")
				} else {
					b.WriteString(xmlEscape(k.text, false))
				}
				continue
			}
			var p, x *xmlKid
			if i > 0 {
				p = &n.kids[i-1]
			}
			if i+1 < len(n.kids) {
				x = &n.kids[i+1]
			}
			k.elem.save(b, depth+1, p, x)
		}
		if n.kids[len(n.kids)-1].elem != nil {
			b.WriteString(strings.Repeat(" ", depth))
		}
		b.WriteString("</" + n.name + ">")
	}
	if next == nil || next.elem != nil {
		b.WriteByte('\n')
	}
}

// xmlEscape escapes text for XML: & and < always, > after ]], and in an
// attribute value " and the line end and tab characters.
func xmlEscape(s string, attr bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '&':
			b.WriteString("&amp;")
		case ch == '<':
			b.WriteString("&lt;")
		case ch == '>' && i >= 2 && s[i-1] == ']' && s[i-2] == ']':
			b.WriteString("&gt;")
		case attr && ch == '"':
			b.WriteString("&quot;")
		case attr && ch == '\n':
			b.WriteString("&#xa;")
		case attr && ch == '\r':
			b.WriteString("&#xd;")
		case attr && ch == '\t':
			b.WriteString("&#x9;")
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}
