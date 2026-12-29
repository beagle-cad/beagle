package eagle

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Eagle before 6.0 wrote drawings in a binary format: 24-byte records
// forming a tree (a section record gives the number of records under
// it), the strings that don't fit their record's field in a table after
// the records, then blocks of design rules, net classes and autorouter
// passes. readBinary builds the XML tree Eagle 9.6.1 converts such a file
// to and decodes it as usual.

const binRecord = 24

// Record types.
const (
	brStart      = 0x10
	brUnknown11  = 0x11
	brGrid       = 0x12
	brLayer      = 0x13
	brSchematic  = 0x14
	brSchLibrary = 0x15
	brDevTable   = 0x17
	brSymTable   = 0x18
	brPacTable   = 0x19
	brSheet      = 0x1a
	brBoard      = 0x1b
	brSignal     = 0x1c
	brSymbol     = 0x1d
	brPackage    = 0x1e
	brNet        = 0x1f
	brSegment    = 0x20
	brPolygon    = 0x21
	brWire       = 0x22
	brCircle     = 0x25
	brRectangle  = 0x26
	brJunction   = 0x27
	brHole       = 0x28
	brVia        = 0x29
	brPad        = 0x2a
	brSmd        = 0x2b
	brPin        = 0x2c
	brGate       = 0x2d
	brElement    = 0x2e
	brElement2   = 0x2f
	brInstance   = 0x30
	brText       = 0x31
	brLabel      = 0x33
	brDevice     = 0x36
	brDeviceset  = 0x37
	brPart       = 0x38
	brBus        = 0x3a
	brConnects   = 0x3c
	brPinref     = 0x3d
	brContactref = 0x3e
	brAttribute  = 0x41
)

// Block magics after the string table.
const (
	bbStrings   = 0x19991213
	bbRules     = 0x20000410
	bbNetClass  = 0x20000425
	bbAutoroute = 0x20000523
	bbEnd       = 0x99999999
)

// IsBinary reports whether data is a drawing in Eagle's binary format.
func IsBinary(data []byte) bool {
	if len(data) < binRecord || data[0] != brStart {
		return false
	}
	n := int(binary.LittleEndian.Uint32(data[4:]))
	return n > 0 && n*binRecord <= len(data) && data[8] >= 3 && data[8] <= 5
}

// brec is a record and the records under it.
type brec struct {
	b    []byte
	kids []*brec
	strs map[int]string // string fields, by offset
}

func (r *brec) typ() byte        { return r.b[0] }
func (r *brec) u8(o int) int     { return int(r.b[o]) }
func (r *brec) u16(o int) int    { return int(binary.LittleEndian.Uint16(r.b[o:])) }
func (r *brec) u32(o int) int    { return int(binary.LittleEndian.Uint32(r.b[o:])) }
func (r *brec) i32(o int) int    { return int(int32(binary.LittleEndian.Uint32(r.b[o:]))) }
func (r *brec) str(o int) string { return text(r.strs[o]) }
func (r *brec) raw(o int) string { return r.strs[o] }
func (r *brec) kidsOf(t byte) []*brec {
	var out []*brec
	for _, k := range r.kids {
		if k.typ() == t {
			out = append(out, k)
		}
	}
	return out
}

// stringFields are each record type's string fields, offset and length,
// in the order their long strings appear in the string table.
var stringFields = map[byte][][2]int{
	brLayer:      {{15, 9}},
	brSchematic:  {{19, 5}},
	brSchLibrary: {{16, 8}},
	brDevTable:   {{16, 8}},
	brSymTable:   {{16, 8}},
	brPacTable:   {{16, 8}},
	brSignal:     {{16, 8}},
	brSymbol:     {{16, 8}},
	brPackage:    {{18, 6}, {13, 5}},
	brNet:        {{16, 8}},
	brPad:        {{19, 5}},
	brSmd:        {{19, 5}},
	brPin:        {{14, 10}},
	brGate:       {{16, 8}},
	brElement2:   {{2, 8}, {10, 14}},
	brText:       {{18, 6}},
	brDevice:     {{19, 5}, {6, 13}},
	brDeviceset:  {{18, 6}, {13, 5}, {8, 5}},
	brPart:       {{11, 5}, {16, 8}},
	brBus:        {{4, 20}},
	brAttribute:  {{18, 6}},
}

// binFile is a parsed binary drawing.
type binFile struct {
	recs   []*brec // in file order
	top    []*brec // the records under the start record
	blocks []binBlock
	major  int
	minor  int
}

type binBlock struct {
	magic uint32
	data  []byte
}

func parseBinary(data []byte) (*binFile, error) {
	if !IsBinary(data) {
		return nil, fmt.Errorf("not an Eagle binary file")
	}
	n := int(binary.LittleEndian.Uint32(data[4:]))
	f := &binFile{major: int(data[8]), minor: int(data[9])}
	for i := 0; i < n; i++ {
		f.recs = append(f.recs, &brec{b: data[i*binRecord : (i+1)*binRecord]})
	}
	// The blocks after the records: the string table first.
	p := n * binRecord
	if p+8 > len(data) || binary.LittleEndian.Uint32(data[p:]) != bbStrings {
		return nil, fmt.Errorf("no string table at %d", p)
	}
	l := int(binary.LittleEndian.Uint32(data[p+4:]))
	if p+8+l > len(data) {
		return nil, fmt.Errorf("string table overruns the file")
	}
	table := strings.Split(string(data[p+8:p+8+l]), "\x00")
	p += 8 + l
	for p+12 <= len(data) {
		magic := binary.LittleEndian.Uint32(data[p+4:])
		bl := int(binary.LittleEndian.Uint32(data[p+8:]))
		if p+12+bl > len(data) {
			break
		}
		f.blocks = append(f.blocks, binBlock{magic, data[p+12 : p+12+bl]})
		p += 12 + bl
		if magic == bbEnd {
			break
		}
	}
	// String fields: a field starting with 0x7f takes the table's next
	// string.
	next := 0
	for _, r := range f.recs {
		for _, fl := range stringFields[r.typ()] {
			o, ln := fl[0], fl[1]
			if r.strs == nil {
				r.strs = map[int]string{}
			}
			if r.b[o] == 0x7f {
				if next < len(table) {
					r.strs[o] = table[next]
				}
				next++
				continue
			}
			s := r.b[o : o+ln]
			if i := bytes.IndexByte(s, 0); i >= 0 {
				s = s[:i]
			}
			r.strs[o] = string(s)
		}
	}
	// The tree.
	pos := 1
	var node func() (*brec, error)
	node = func() (*brec, error) {
		r := f.recs[pos]
		pos++
		desc := 0
		switch r.typ() {
		case brSchematic:
			desc = r.u32(4) + r.u32(8)
		case brSchLibrary:
			desc = r.u32(4) + r.u32(8) + r.u32(12)
		case brDevTable, brSymTable, brPacTable:
			desc = r.u32(4)
		case brSheet, brBoard:
			desc = r.u16(2) + r.u32(12) + r.u32(16) + r.u32(20)
		case brDeviceset:
			desc = r.u16(2) + r.u16(4)
		case brSignal, brSymbol, brPackage, brNet, brSegment, brPolygon,
			brElement, brDevice, brPart, brBus:
			desc = r.u16(2)
		}
		end := pos + desc
		if end > len(f.recs) {
			return nil, fmt.Errorf("record %d (type %#x) claims %d records past the end", pos-1, r.typ(), end-len(f.recs))
		}
		for pos < end {
			k, err := node()
			if err != nil {
				return nil, err
			}
			r.kids = append(r.kids, k)
		}
		if pos != end {
			return nil, fmt.Errorf("record %d (type %#x) overruns its section", pos-1, r.typ())
		}
		return r, nil
	}
	for pos < len(f.recs) {
		r, err := node()
		if err != nil {
			return nil, err
		}
		f.top = append(f.top, r)
	}
	return f, nil
}

// text makes a string valid UTF-8 (Eagle's old files may hold Latin-1).
func text(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		b.WriteRune(rune(s[i]))
	}
	return b.String()
}

// Number formatting for the XML attributes.

// mmv formats a length in the binary unit (0.1 µm) as millimetres.
func mmv(v int) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.Itoa(v / 10000)
	if f := v % 10000; f != 0 {
		fs := fmt.Sprintf("%04d", f)
		s += "." + strings.TrimRight(fs, "0")
	}
	if neg && s != "0" {
		s = "-" + s
	}
	return s
}

// rotOf formats a 12-bit angle (4096 = 360°) and its mirror and spin bits.
func rotOf(v int) string {
	a := float64(v&0x0fff) * 360 / 4096
	r := Rotation{Angle: a, Mirror: v&0x1000 != 0, Spin: v&0x4000 != 0}
	if r.Angle == 0 && !r.Mirror && !r.Spin {
		return ""
	}
	return r.String()
}

func node(name string, attrs ...string) *Node {
	n := &Node{Name: name}
	for i := 0; i+1 < len(attrs); i += 2 {
		if attrs[i+1] != "\x00" {
			n.Attrs = append(n.Attrs, Attr{Name: attrs[i], Value: attrs[i+1]})
		}
	}
	return n
}

// opt is an attribute left out when it has its default value.
func opt(v, def string) string {
	if v == def {
		return "\x00"
	}
	return v
}

func (n *Node) add(kids ...*Node) *Node {
	for _, k := range kids {
		if k != nil {
			n.Children = append(n.Children, k)
		}
	}
	return n
}

func yesno(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
