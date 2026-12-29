package printing

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"beagle/internal/pdf"
)

// TextJob prints a text file (the Control Panel's Print of a file, Eagle's
// text Print dialog): its lines from the top of each page within the
// borders, 10 points high; long lines cut at the border or, with Wrap,
// continued on the next line; the caption (date, file, page) at the bottom
// with Opt.Caption.
type TextJob struct {
	Lines []string
	Opt   Options
	Path  string
	Now   time.Time
	Wrap  bool
}

// TextSize is the text's size in points; lines are 1.2 of it apart.
const TextSize = 10

// textAdvance is Helvetica's mean advance, for the wrap width.
const textAdvance = 0.52

// Pages returns the lines of each page.
func (j *TextJob) Pages() ([][]string, error) {
	_, ah, aw, err := j.area()
	if err != nil {
		return nil, err
	}
	perPage := max(1, int(ah*pt/(TextSize*1.2)))
	cols := max(8, int(aw*pt/(TextSize*textAdvance)))
	var lines []string
	for _, l := range j.Lines {
		l = strings.ReplaceAll(strings.TrimRight(l, "\r"), "\t", "        ")
		if !j.Wrap {
			lines = append(lines, l)
			continue
		}
		r := []rune(l)
		for len(r) > cols {
			lines = append(lines, string(r[:cols]))
			r = r[cols:]
		}
		lines = append(lines, string(r))
	}
	var pages [][]string
	for len(lines) > perPage {
		pages = append(pages, lines[:perPage])
		lines = lines[perPage:]
	}
	return append(pages, lines), nil
}

// area is the printable area in mm: its top (from the page's bottom), its
// height and width.
func (j *TextJob) area() (top, h, w float64, err error) {
	pw, ph, err := PaperSize(j.Opt.Paper)
	if err != nil {
		return 0, 0, 0, err
	}
	if j.Opt.Landscape {
		pw, ph = ph, pw
	}
	b := j.Opt.Border
	bottom := b[3]
	if j.Opt.Caption {
		bottom += captionHeight
	}
	h, w = ph-b[1]-bottom, pw-b[0]-b[2]
	if h <= 0 || w <= 0 {
		return 0, 0, 0, fmt.Errorf("the borders leave no room on %s paper", j.Opt.Paper)
	}
	return ph - b[1], h, w, nil
}

// Render draws the pages on a device.
func (j *TextJob) Render(dev Device) error {
	pages, err := j.Pages()
	if err != nil {
		return err
	}
	pw, ph, err := PaperSize(j.Opt.Paper)
	if err != nil {
		return err
	}
	if j.Opt.Landscape {
		pw, ph = ph, pw
	}
	top, h, w, _ := j.area()
	b := j.Opt.Border
	for i, lines := range pages {
		p := dev.NewPage(pw*pt, ph*pt)
		p.Fill(color.RGBA{0, 0, 0, 255})
		p.Clip(b[0]*pt, (top-h)*pt, w*pt, h*pt)
		for k, l := range lines {
			p.Text(b[0]*pt, top*pt-TextSize*(1.2*float64(k)+1), TextSize, l)
		}
		p.Restore()
		if j.Opt.Caption {
			c := fmt.Sprintf("%s  %s  (Page: %d/%d)", j.Now.Format("1/2/2006 3:04 PM"), j.Path, i+1, len(pages))
			p.Text(b[0]*pt, (b[3]+1.5)*pt, 8, c)
		}
	}
	return nil
}

// PDF lays the text out as a PDF document.
func (j *TextJob) PDF() (*pdf.Doc, error) {
	doc := &pdf.Doc{Title: j.Path, Creator: "Beagle", Created: j.Now}
	if err := j.Render(pdfDevice{doc}); err != nil {
		return nil, err
	}
	return doc, nil
}
