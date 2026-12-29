package editor

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// ERC approvals, as Eagle 9.6.1 stores them (tools/refharness/uisteps/
// ercapprove.py): <errors><approved hash="..."/> in the schematic, the hash
// being the message's signature with commas: its code, sheet (from 1),
// position in mm and six fields (UL_ERROR's s1..s6), as
// "104,1,25.4,50.8,IC1P,VCC,+5V,,,". The codes and fields of each
// message are Eagle's (tools/drccheck -erc results in testdata/erc and
// testdata/drc/eagle).

type ercKind struct {
	re   *regexp.Regexp
	code int
	// fields picks s1..s6 from the submatches (nil: the submatches in
	// order).
	fields func(m []string) []string
}

func ercRe(s string) *regexp.Regexp { return regexp.MustCompile("^" + s + "$") }

var ercKinds = []ercKind{
	{ercRe(`Unconnected INPUT pin (\S+) (\S+)`), 202, nil},
	{ercRe(`Unconnected pin (\S+) (\S+)`), 101, nil},
	{ercRe(`SUPPLY pin (\S+) overwritten with more than one signal \((.*)\)`), 201, nil},
	{ercRe(`SUPPLY pin (\S+) overwritten with (\S+)`), 102, nil},
	{ercRe(`NC pin (\S+) (\S+) connected to (\S+)`), 103, nil},
	{ercRe(`POWER pin (\S+) (\S+) connected to (\S+)`), 104, nil},
	{ercRe(`No pins on net (\S+)`), 105, nil},
	{ercRe(`Only one pin on net (\S+)`), 106, nil},
	{ercRe(`Missing junction in net (\S+)`), 108, nil},
	{ercRe(`Close but unconnected wires in nets (\S+) and (\S+)`), 110, nil},
	{ercRe(`Close but unconnected wires in net (\S+)`), 109, nil},
	{ercRe(`Net (\S+) overlaps pin`), 111, nil},
	{ercRe(`Pins overlap`), 112, nil},
	{ercRe(`Part (\S+) has no value`), 113, nil},
	{ercRe(`Part (\S+) has uninvoked gate (\S+) with unconnected input pin (\S+)`), 114, nil},
	{ercRe(`Segment of net (\S+) has no visual connection .*`), 115, nil},
	{ercRe(`Pin (\S+) (\S+) connected to (\S+) without any net wire, junction or other pin`), 116, nil},
	// Eagle's first field is the word itself ("Bus").
	{ercRe(`(\S+) referenced by port (\S+) has no label`), 118, nil},
	{ercRe(`No module bus existing for port (\S+)`), 119, func(m []string) []string { return []string{"bus", m[0]} }},
	{ercRe(`No SUPPLY for implicit POWER pin (\S+) (\S+)`), 205, nil},
	{ercRe(`No SUPPLY for POWER pin (\S+) (\S+)`), 204, nil},
	{ercRe(`More than one OUTPUT pin on net (\S+)`), 206, nil},
	{ercRe(`OUTPUT and OC pins mixed on net (\S+) \((\w+)\)`), 207, nil},
	{ercRe(`OUTPUT and SUPPLY pins mixed on net (\S+) \((\w+)\)`), 208, nil},
	{ercRe(`Only INPUT pins on net (\S+)`), 209, nil},
	{ercRe(`Segment of net (\S+) has fallen apart`), 212, nil},
	{ercRe(`Direction '(\w+)' of port (\S+) not compatible with pins on net within module`), 213,
		func(m []string) []string { return []string{m[1], m[0]} }},
	{ercRe(`Bus (\S+) is not compatible with port (\S+)`), 214, nil},
	// Eagle's code for this message is unknown; 215 is Beagle's own.
	{ercRe(`Module instance (\S+) has unconnected INPUT port (\S+)`), 215, nil},
}

// ercSignature is a message's signature, Eagle's approval hash ("" for
// messages that cannot be approved).
func ercSignature(m Message) string {
	if m.Severity == SevConsistency {
		return ""
	}
	for _, k := range ercKinds {
		sub := k.re.FindStringSubmatch(m.Text)
		if sub == nil {
			continue
		}
		f := sub[1:]
		if k.fields != nil {
			f = k.fields(f)
		}
		parts := []string{strconv.Itoa(k.code), strconv.Itoa(m.Sheet + 1), ercCoord(m.At.X), ercCoord(m.At.Y)}
		for i := 0; i < 6; i++ {
			v := ""
			if i < len(f) {
				v = f[i]
			}
			parts = append(parts, v)
		}
		return strings.Join(parts, ",")
	}
	return ""
}

// ercCoord writes a coordinate in mm as Eagle does in signatures ("25.4",
// "-10.16", "431.8"): Eagle's units (1/320000 mm) in mm, no trailing
// zeros.
func ercCoord(v float64) string {
	u := math.Round(v * 320000)
	return strconv.FormatFloat(u/320000, 'f', -1, 64)
}

// markERCApprovals gives the messages their signatures and marks those the
// schematic approves. "Part has no value" sits at the middle of the part's
// gate with its texts, which Eagle measures with its own font metrics:
// Beagle's position is close, not the same, so these match an approval by
// their code, sheet and part alone (keeping Eagle's hash).
func (e *Editor) markERCApprovals(msgs []Message) []Message {
	approved := map[string]bool{}
	loose := map[string]string{}
	if s := e.File.Drawing.Schematic; s != nil && s.Errors != nil {
		for _, a := range s.Errors.Approveds {
			approved[a.Hash] = true
			if k, ok := looseSignature(a.Hash); ok {
				loose[k] = a.Hash
			}
		}
	}
	for i := range msgs {
		sig := ercSignature(msgs[i])
		if k, ok := looseSignature(sig); ok && loose[k] != "" {
			sig = loose[k]
		}
		msgs[i].Sig = sig
		msgs[i].Approved = sig != "" && approved[sig]
	}
	return msgs
}

// looseSignature is a "Part has no value" signature without its position.
func looseSignature(sig string) (string, bool) {
	f := strings.Split(sig, ",")
	if len(f) != 10 || f[0] != "113" {
		return "", false
	}
	return strings.Join(append(f[:2:2], f[4:]...), ","), true
}

// instanceCenter is the middle of an instance's drawing with its texts.
func (e *Editor) instanceCenter(sheet int, in *eagle.Instance) geom.Pt {
	if e.ercScenes == nil {
		e.ercScenes = map[int]*scene.Scene{}
	}
	sc := e.ercScenes[sheet]
	if sc == nil {
		sc = scene.Schematic(e.File.Eagle, sheet)
		e.ercScenes[sheet] = sc
	}
	b := geom.EmptyRect()
	for _, it := range sc.Items {
		if it.Owner == any(in) {
			bb := it.Shape.Bounds()
			if !bb.Empty() {
				b = b.Extend(bb.Min).Extend(bb.Max)
			}
		}
	}
	if b.Empty() {
		return pt(in.X, in.Y)
	}
	return b.Center()
}

// errorsList is where the drawing stores its approvals: the board's or the
// schematic's <errors> (created when create is set).
func (e *Editor) errorsList(create bool) **eagle.Errors {
	d := e.File.Drawing
	var p **eagle.Errors
	switch {
	case d.Board != nil:
		p = &d.Board.Errors
	case d.Schematic != nil:
		p = &d.Schematic.Errors
	default:
		return nil
	}
	if create && *p == nil {
		*p = &eagle.Errors{}
	}
	return p
}
