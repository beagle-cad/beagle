// Package pdf writes simple vector PDF files: pages of filled paths in RGB
// and lines of text in the standard Helvetica font (which PDF viewers
// supply, so nothing is embedded).
package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image/color"
	"io"
	"strconv"
	"strings"
	"time"
)

// Doc is a PDF document.
type Doc struct {
	Title, Creator string
	Created        time.Time
	pages          []*Page
}

// Page is one page; coordinates are points (1/72 inch) from the lower left
// corner.
type Page struct {
	W, H float64
	buf  bytes.Buffer
	font bool
}

// NewPage adds a page of the given size in points.
func (d *Doc) NewPage(w, h float64) *Page {
	p := &Page{W: w, H: h}
	d.pages = append(d.pages, p)
	return p
}

func num(v float64) string {
	s := strconv.FormatFloat(v, 'f', 3, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

// Fill sets the fill color.
func (p *Page) Fill(c color.RGBA) {
	fmt.Fprintf(&p.buf, "%s %s %s rg\n", num(float64(c.R)/255), num(float64(c.G)/255), num(float64(c.B)/255))
}

// Path adds a closed contour to the current path.
func (p *Page) Path(pts [][2]float64) {
	if len(pts) == 0 {
		return
	}
	fmt.Fprintf(&p.buf, "%s %s m\n", num(pts[0][0]), num(pts[0][1]))
	for _, q := range pts[1:] {
		fmt.Fprintf(&p.buf, "%s %s l\n", num(q[0]), num(q[1]))
	}
	p.buf.WriteString("h\n")
}

// FillPath fills the current path (nonzero winding) and starts a new one.
func (p *Page) FillPath() { p.buf.WriteString("f\n") }

// Clip restricts drawing to a rectangle until Restore.
func (p *Page) Clip(x, y, w, h float64) {
	fmt.Fprintf(&p.buf, "q %s %s %s %s re W n\n", num(x), num(y), num(w), num(h))
}

// Restore ends a Clip.
func (p *Page) Restore() { p.buf.WriteString("Q\n") }

// Text writes a line of text in Helvetica at a baseline position.
func (p *Page) Text(x, y, size float64, s string) {
	p.font = true
	fmt.Fprintf(&p.buf, "BT /F1 %s Tf %s %s Td (%s) Tj ET\n", num(size), num(x), num(y), escape(s))
}

func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 32 || r > 255:
			b.WriteByte('?')
		default:
			b.WriteByte(byte(r)) // Latin-1 (WinAnsi for the common range)
		}
	}
	return b.String()
}

// Write writes the document.
func (d *Doc) Write(w io.Writer) error {
	var out bytes.Buffer
	var offsets []int
	obj := func(body string) int {
		offsets = append(offsets, out.Len())
		n := len(offsets)
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", n, body)
		return n
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	// Objects 1 and 2 are the catalog and the page tree; the pages refer
	// to the tree before it is written, so reserve the numbers.
	offsets = append(offsets, 0, 0)
	font := obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	var kids []string
	for _, p := range d.pages {
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		zw.Write(p.buf.Bytes())
		zw.Close()
		content := obj(fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", z.Len(), z.Bytes()))
		res := "<< >>"
		if p.font {
			res = fmt.Sprintf("<< /Font << /F1 %d 0 R >> >>", font)
		}
		page := obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources %s /Contents %d 0 R >>", num(p.W), num(p.H), res, content))
		kids = append(kids, fmt.Sprintf("%d 0 R", page))
	}
	set := func(n int, body string) {
		// Append the reserved object at the end; its offset is recorded.
		offsets[n-1] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	set(1, "<< /Type /Catalog /Pages 2 0 R >>")
	set(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(kids)))
	info := obj(fmt.Sprintf("<< /Title (%s) /Creator (%s) /Producer (Beagle) /CreationDate (D:%s) >>",
		escape(d.Title), escape(d.Creator), d.Created.Format("20060102150405")))
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, info, xref)
	_, err := w.Write(out.Bytes())
	return err
}

// Pages returns the number of pages.
func (d *Doc) Pages() int { return len(d.pages) }
