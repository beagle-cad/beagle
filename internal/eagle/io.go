// Package eagle reads and writes Eagle 9.6.1 XML files (.sch, .brd, .lbr).
//
// The types in zz_generated.go mirror the Eagle DTD one-to-one. Reading is
// lossless: attributes and elements outside the DTD are preserved in Extra
// and Unknown fields and written back. Writing reproduces Eagle's own output
// formatting so that a file Eagle wrote round-trips byte for byte.
package eagle

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Node is a generic XML element, used while parsing and to preserve
// elements that are not in the DTD.
type Node struct {
	Name     string
	Attrs    []Attr
	Children []*Node
	Text     string
	Line     int
}

// Has reports whether the node has the named attribute.
func (n *Node) Has(name string) bool {
	for _, a := range n.Attrs {
		if a.Name == name {
			return true
		}
	}
	return false
}

func (n *Node) encode(w *writer) {
	w.open(n.Name)
	w.extra(n.Attrs)
	switch {
	case len(n.Children) > 0:
		w.endOpen()
		for _, c := range n.Children {
			c.encode(w)
		}
		w.close(n.Name)
	case n.Text != "" || textElems[n.Name]:
		w.textClose(n.Name, n.Text)
	default:
		w.selfClose()
	}
}

// textElems are the elements holding text, which Eagle writes as
// <x ...></x> when the text is empty.
var textElems = map[string]bool{"text": true, "description": true, "note": true}

// parseTree reads an XML document into a Node tree.
func parseTree(r io.Reader) (*Node, error) {
	cr := &countingReader{r: bufio.NewReaderSize(&crPreserver{r: r}, 1<<16)}
	d := xml.NewDecoder(cr)
	d.Strict = true
	var root *Node
	var stack []*Node
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &Node{Name: t.Name.Local, Line: cr.line}
			if len(t.Attr) > 0 {
				n.Attrs = make([]Attr, len(t.Attr))
				for i, a := range t.Attr {
					n.Attrs[i] = Attr{a.Name.Local, a.Value}
				}
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
				p.Text = "" // mixed whitespace between children is not content
			} else if root == nil {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				if len(p.Children) == 0 {
					p.Text += string(t)
				}
			}
		}
	}
	if root == nil {
		return nil, errors.New("empty document")
	}
	return root, nil
}

type countingReader struct {
	r    *bufio.Reader
	line int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.line += bytes.Count(p[:n], []byte{'\n'})
	return n, err
}

// decoder converts attribute strings, collecting errors instead of failing
// on the first one so that slightly malformed files still load.
type decoder struct {
	errs []error
}

func (d *decoder) fail(n *Node, a Attr, err error) {
	d.errs = append(d.errs, fmt.Errorf("<%s> %s=%q: %v", n.Name, a.Name, a.Value, err))
}

func (d *decoder) missing(n *Node, name string) {
	if n.Name == "library" && name == "name" {
		return // only required for libraries embedded in a design
	}
	d.errs = append(d.errs, fmt.Errorf("<%s> missing required attribute %s", n.Name, name))
}

func (d *decoder) coord(n *Node, a Attr) Coord {
	c, err := ParseCoord(a.Value)
	if err != nil {
		d.fail(n, a, err)
	}
	return c
}

func (d *decoder) int(n *Node, a Attr) int {
	v, err := strconv.Atoi(strings.TrimSpace(a.Value))
	if err != nil {
		// Some files carry integers with a fractional part; accept them.
		f, ferr := strconv.ParseFloat(strings.TrimSpace(a.Value), 64)
		if ferr != nil {
			d.fail(n, a, err)
		}
		return int(f)
	}
	return v
}

func (d *decoder) real(n *Node, a Attr) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(a.Value), 64)
	if err != nil {
		d.fail(n, a, err)
	}
	return v
}

func (d *decoder) bool(n *Node, a Attr) bool {
	switch a.Value {
	case "yes":
		return true
	case "no":
		return false
	}
	d.fail(n, a, errors.New("expected yes or no"))
	return false
}

func (d *decoder) rot(n *Node, a Attr) Rotation {
	r, err := ParseRotation(a.Value)
	if err != nil {
		d.fail(n, a, err)
	}
	return r
}

// File is a parsed Eagle document plus any non-fatal problems found.
type File struct {
	*Eagle
	// Warnings lists recoverable problems (bad numbers, missing attributes).
	Warnings []error
}

// Read parses an Eagle XML document.
func Read(r io.Reader) (*File, error) {
	root, err := parseTree(r)
	if err != nil {
		return nil, err
	}
	if root.Name != "eagle" {
		return nil, fmt.Errorf("root element is <%s>, not <eagle>", root.Name)
	}
	d := &decoder{}
	e := decodeEagle(root, d)
	normalize(e)
	return &File{Eagle: e, Warnings: d.errs}, nil
}

// ReadFile parses the Eagle file at path.
func ReadFile(path string) (*File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	br := bufio.NewReader(f)
	if head, _ := br.Peek(binRecord); len(head) == binRecord && head[0] == brStart {
		// Eagle's binary format (before 6.0).
		data, err := io.ReadAll(br)
		if err != nil {
			return nil, err
		}
		if IsBinary(data) {
			ef, err := readBinary(data)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			return ef, nil
		}
		ef, err := Read(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return ef, nil
	}
	ef, err := Read(br)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return ef, nil
}

const prolog = "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<!DOCTYPE eagle SYSTEM \"eagle.dtd\">\n"

// Write writes e in Eagle's file format.
func Write(w io.Writer, e *Eagle) error {
	bw := bufio.NewWriterSize(w, 1<<16)
	wr := &writer{w: bw}
	bw.WriteString(prolog)
	e.encode(wr, "")
	if wr.err != nil {
		return wr.err
	}
	return bw.Flush()
}

// WriteFile writes e to path.
func WriteFile(path string, e *Eagle) error {
	var buf bytes.Buffer
	if err := Write(&buf, e); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// writer emits Eagle-formatted XML: one element per line, no indentation.
type writer struct {
	w   *bufio.Writer
	err error
}

func (w *writer) open(name string) {
	w.w.WriteByte('<')
	w.w.WriteString(name)
}

func (w *writer) attr(name, value string) {
	w.w.WriteByte(' ')
	w.w.WriteString(name)
	w.w.WriteString(`="`)
	escapeAttr(w.w, value)
	w.w.WriteByte('"')
}

func (w *writer) str(name, v string)         { w.attr(name, v) }
func (w *writer) coord(name string, v Coord) { w.attr(name, v.String()) }
func (w *writer) int(name string, v int)     { w.attr(name, strconv.Itoa(v)) }
func (w *writer) real(name string, v float64) {
	w.attr(name, formatReal(v))
}
func (w *writer) rot(name string, v Rotation) { w.attr(name, v.String()) }
func (w *writer) bool(name string, v bool) {
	if v {
		w.attr(name, "yes")
	} else {
		w.attr(name, "no")
	}
}

func (w *writer) extra(as []Attr) {
	for _, a := range as {
		w.attr(a.Name, a.Value)
	}
}

func (w *writer) endOpen()   { w.w.WriteString(">\n") }
func (w *writer) selfClose() { w.w.WriteString("/>\n") }
func (w *writer) close(name string) {
	w.w.WriteString("</")
	w.w.WriteString(name)
	w.w.WriteString(">\n")
}

// textClose writes the content of a PCDATA element and closes it. The element
// name is recovered by the caller's open; Eagle writes <x ...>text</x>.
func (w *writer) textClose(name, s string) {
	w.w.WriteByte('>')
	escapeText(w.w, s)
	w.close(name)
}

func escapeAttr(w *bufio.Writer, s string) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '&':
			w.WriteString("&amp;")
		case '<':
			w.WriteString("&lt;")
		case '>':
			w.WriteString("&gt;")
		case '"':
			w.WriteString("&quot;")
		default:
			w.WriteByte(c)
		}
	}
}

func escapeText(w *bufio.Writer, s string) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '&':
			w.WriteString("&amp;")
		case '<':
			w.WriteString("&lt;")
		case '>':
			w.WriteString("&gt;")
		default:
			w.WriteByte(c)
		}
	}
}

// crPreserver replaces raw carriage returns with the character reference
// &#13;. XML parsers normalize CRLF to LF, but Eagle keeps CR characters
// inside descriptions and texts, so they must survive parsing to round-trip.
type crPreserver struct {
	r       io.Reader
	pending []byte
	buf     []byte
}

func (c *crPreserver) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(c.pending) > 0 {
			k := copy(p[n:], c.pending)
			c.pending = c.pending[k:]
			n += k
			continue
		}
		if n > 0 {
			return n, nil
		}
		if c.buf == nil {
			c.buf = make([]byte, 32*1024)
		}
		m, err := c.r.Read(c.buf)
		if m > 0 {
			chunk := c.buf[:m]
			if bytes.IndexByte(chunk, '\r') >= 0 {
				chunk = bytes.ReplaceAll(chunk, []byte{'\r'}, []byte("&#13;"))
			} else {
				chunk = append([]byte(nil), chunk...)
			}
			c.pending = chunk
		}
		if err != nil {
			if len(c.pending) > 0 {
				continue
			}
			return n, err
		}
	}
	return n, nil
}
