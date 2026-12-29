// Package printing lays drawings out on pages as Eagle's PRINT command does
// (scale factor, page limit, paper, orientation, borders, alignment,
// mirror and rotation, black, caption) and writes them as PDF.
package printing

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"beagle/internal/geom"
	"beagle/internal/layers"
	"beagle/internal/pdf"
	"beagle/internal/scene"
)

// Options are PRINT's settings, kept in the user's settings between
// PRINT commands.
type Options struct {
	Factor     float64 // scale
	PageLimit  int     // most pages to use (0: any number; the factor shrinks to fit)
	Mirror     bool
	Rotate     bool // 90 degrees
	Upsidedown bool // 180 degrees (270 with Rotate)
	Black      bool // everything in black
	Solid      bool // fill patterns as solid (Beagle prints solid anyway)
	Caption    bool // date, factor, file and sheet at the bottom
	Paper      string
	Landscape  bool
	Align      string     // "C", "TL", "B", ... (vertical T/C/B, horizontal L/C/R)
	Border     [4]float64 // left, top, right, bottom in mm
	// Printer is the system printer PRINT prints to ("": a PDF file, Print
	// to File); PrinterSetup is that printer's setup from its own dialog
	// (Windows' DEVMODE), kept with it.
	Printer      string `json:",omitempty"`
	PrinterSetup []byte `json:",omitempty"`
	// ToFile: Print to File (PDF) was chosen (an empty Printer otherwise
	// means none yet: the Print dialog starts with the system's default
	// printer, as Eagle's).
	ToFile bool `json:",omitempty"`
}

// Defaults are the settings of a new installation.
func Defaults() Options {
	return Options{Factor: 1, PageLimit: 1, Black: true, Paper: "Letter", Landscape: true, Align: "C",
		Border: [4]float64{6.4, 4.2, 6.4, 4.2}}
}

// Papers are the named paper sizes in mm (portrait).
var Papers = []struct {
	Name string
	W, H float64
}{
	{"A3", 297, 420}, {"A4", 210, 297}, {"A5", 148, 210}, {"A2", 420, 594}, {"A1", 594, 841}, {"A0", 841, 1189},
	{"B4", 250, 353}, {"B5", 176, 250}, {"Letter", 215.9, 279.4}, {"Legal", 215.9, 355.6},
	{"Executive", 184.15, 266.7}, {"Tabloid", 279.4, 431.8}, {"Ledger", 431.8, 279.4},
}

// PaperSize returns a paper's size in mm (portrait): a name from Papers
// or "WxHmm", "WxHinch" ("in" for short).
func PaperSize(name string) (w, h float64, err error) {
	for _, p := range Papers {
		if strings.EqualFold(p.Name, name) {
			return p.W, p.H, nil
		}
	}
	s := strings.ToLower(name)
	unit := 1.0
	switch {
	case strings.HasSuffix(s, "mm"):
		s = strings.TrimSuffix(s, "mm")
	case strings.HasSuffix(s, "inch"):
		s, unit = strings.TrimSuffix(s, "inch"), 25.4
	case strings.HasSuffix(s, "in"):
		s, unit = strings.TrimSuffix(s, "in"), 25.4
	default:
		return 0, 0, fmt.Errorf("unknown paper %s", name)
	}
	ws, hs, ok := strings.Cut(s, "x")
	w, err1 := strconv.ParseFloat(ws, 64)
	h, err2 := strconv.ParseFloat(hs, 64)
	if !ok || err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("bad paper size %s", name)
	}
	return w * unit, h * unit, nil
}

// Sheet is one drawing (a schematic sheet, a board, a library object).
type Sheet struct {
	Scene  *scene.Scene
	Layers []layers.Info
	Board  bool      // board draw order (bottom first)
	Area   geom.Rect // what to print (WINDOW); zero: everything visible
	Label  string    // added to the caption, as "(Sheet: 2/5)"
}

// Job is a print to a PDF file.
type Job struct {
	Sheets  []Sheet
	Opt     Options
	Path    string // the drawing's file, for the caption
	Now     time.Time
	NoDrill bool // SET DISPLAY_MODE NODRILL: pads without holes
}

const pt = 72 / 25.4 // points per mm

// captionHeight is the room the caption takes at the bottom, in mm.
const captionHeight = 6

// Surface is a page being drawn, in points from its lower left corner: a
// PDF page or a system printer's page.
type Surface interface {
	Fill(c color.RGBA)                 // the fill color
	Path(pts [][2]float64)             // adds a closed contour
	FillPath()                         // fills the contours (nonzero winding)
	Clip(x, y, w, h float64)           // until Restore
	Restore()                          // ends a Clip
	Text(x, y, size float64, s string) // a line at a baseline
}

// Device makes the pages (sizes in points).
type Device interface {
	NewPage(w, h float64) Surface
}

type pdfDevice struct{ doc *pdf.Doc }

func (d pdfDevice) NewPage(w, h float64) Surface { return d.doc.NewPage(w, h) }

// PDF lays the sheets out and returns the document.
func (j *Job) PDF() (*pdf.Doc, error) {
	doc := &pdf.Doc{Title: j.Path, Creator: "Beagle", Created: j.Now}
	if err := j.Render(pdfDevice{doc}); err != nil {
		return nil, err
	}
	return doc, nil
}

// PaperPoints is the page size of the job's paper and orientation in
// points.
func (j *Job) PaperPoints() (w, h float64, err error) {
	pw, ph, err := PaperSize(j.Opt.Paper)
	if err != nil {
		return 0, 0, err
	}
	if j.Opt.Landscape {
		pw, ph = ph, pw
	}
	return pw * pt, ph * pt, nil
}

// Render lays the sheets out on the device's pages.
func (j *Job) Render(dev Device) error {
	pw, ph, err := PaperSize(j.Opt.Paper)
	if err != nil {
		return err
	}
	if j.Opt.Landscape {
		pw, ph = ph, pw
	}
	b := j.Opt.Border
	// The printable area in mm, from the lower left corner of the page.
	ax, ay := b[0], b[3]
	aw, ah := pw-b[0]-b[2], ph-b[1]-b[3]
	if j.Opt.Caption {
		ay += captionHeight
		ah -= captionHeight
	}
	if aw <= 0 || ah <= 0 {
		return fmt.Errorf("the borders leave no room on %s paper", j.Opt.Paper)
	}
	for _, s := range j.Sheets {
		ext := s.Area
		if ext == (geom.Rect{}) {
			ext = visibleExtent(s)
		}
		if ext.Empty() {
			continue
		}
		xf := j.orient(ext)
		w, h := xf.size()
		f := fitFactor(j.Opt.Factor, j.Opt.PageLimit, w, h, aw, ah)
		nx := max(1, int(math.Ceil(w*f/aw-1e-9)))
		ny := max(1, int(math.Ceil(h*f/ah-1e-9)))
		// Where the drawing's lower left corner goes, relative to the
		// printable area's (the whole tiled area when several pages).
		ox, oy := 0.0, 0.0
		if nx == 1 {
			ox = align(j.Opt.Align, "L", "R", aw-w*f)
		}
		if ny == 1 {
			oy = align(j.Opt.Align, "B", "T", ah-h*f)
		} else {
			oy = float64(ny)*ah - h*f // start at the top of the first page
		}
		for row := 0; row < ny; row++ {
			for col := 0; col < nx; col++ {
				p := dev.NewPage(pw*pt, ph*pt)
				p.Clip(ax*pt, ay*pt, aw*pt, ah*pt)
				// The page shows the tile (col, ny-1-row) of the drawing.
				dx := ax + ox - float64(col)*aw
				dy := ay + oy - float64(ny-1-row)*ah
				j.draw(p, s, xf, f, dx, dy)
				p.Restore()
				if j.Opt.Caption {
					p.Fill(color.RGBA{0, 0, 0, 255})
					p.Text(b[0]*pt, (b[3]+1.5)*pt, 8, j.caption(f, s.Label))
				}
			}
		}
	}
	return nil
}

// caption is the line PRINT CAPTION writes: date and time, the factor (if
// not 1), the file and the sheet.
func (j *Job) caption(f float64, label string) string {
	parts := []string{j.Now.Format("1/2/2006 3:04 PM")}
	if math.Abs(f-1) > 1e-9 {
		parts = append(parts, fmt.Sprintf("f=%.2f", f))
	}
	path := j.Path
	if label != "" {
		path += " " + label
	}
	return strings.Join(append(parts, path), "  ")
}

// fitFactor reduces the factor until the drawing (w x h mm) fits on at most
// limit pages of aw x ah mm (limit 0: any number).
func fitFactor(f float64, limit int, w, h, aw, ah float64) float64 {
	if f <= 0 {
		f = 1
	}
	if limit <= 0 {
		return f
	}
	pages := func(f float64) int {
		return max(1, int(math.Ceil(w*f/aw-1e-9))) * max(1, int(math.Ceil(h*f/ah-1e-9)))
	}
	if pages(f) <= limit {
		return f
	}
	best := 0.0
	for nx := 1; nx <= limit; nx++ {
		ny := limit / nx
		c := math.Min(aw*float64(nx)/w, ah*float64(ny)/h)
		best = math.Max(best, math.Min(c, f))
	}
	return best
}

// align places a span of free room: at the low side for lo ("L" or "B"),
// the high side for hi, centered otherwise.
func align(a, lo, hi string, room float64) float64 {
	a = strings.ToUpper(a)
	switch {
	case strings.Contains(a, lo):
		return 0
	case strings.Contains(a, hi):
		return room
	}
	return room / 2
}

// orientation maps drawing coordinates (mm) to an unscaled page frame
// whose lower left corner is the origin.
type orientation struct {
	ext     geom.Rect
	mirror  bool
	quarter int // quarter turns counterclockwise
}

func (j *Job) orient(ext geom.Rect) orientation {
	q := 0
	if j.Opt.Rotate {
		q++
	}
	if j.Opt.Upsidedown {
		q += 2
	}
	return orientation{ext: ext, mirror: j.Opt.Mirror, quarter: q % 4}
}

func (o orientation) size() (float64, float64) {
	if o.quarter%2 == 1 {
		return o.ext.H(), o.ext.W()
	}
	return o.ext.W(), o.ext.H()
}

// apply maps a drawing point to the frame.
func (o orientation) apply(p geom.Pt) (float64, float64) {
	x, y := p.X-o.ext.Min.X, p.Y-o.ext.Min.Y
	w, h := o.ext.W(), o.ext.H()
	if o.mirror {
		x = w - x
	}
	switch o.quarter {
	case 1:
		return h - y, x
	case 2:
		return w - x, h - y
	case 3:
		return y, w - x
	}
	return x, y
}

// visibleExtent is the extent of the items on visible layers.
func visibleExtent(s Sheet) geom.Rect {
	vis := visibleLayers(s)
	r := geom.EmptyRect()
	for i := range s.Scene.Items {
		if it := &s.Scene.Items[i]; vis[it.Layer] && it.Kind != scene.Label {
			r = r.Union(it.Shape.Bounds())
		}
	}
	return r
}

func visibleLayers(s Sheet) map[int]bool {
	vis := map[int]bool{}
	for _, l := range s.Layers {
		if l.Visible {
			vis[l.Number] = true
		}
	}
	return vis
}

// draw paints a sheet scaled by f with its frame's origin at (dx, dy) mm on
// the page.
func (j *Job) draw(p Surface, s Sheet, o orientation, f, dx, dy float64) {
	pal := layers.LightPalette() // prints always use the white-background colors
	vis := visibleLayers(s)
	col := map[int]color.RGBA{}
	var present []int
	for _, l := range s.Layers {
		if l.Visible {
			col[l.Number] = pal.Color(l.Color)
			present = append(present, l.Number)
		}
	}
	order := layers.SchematicDrawOrder(present)
	if s.Board {
		order = layers.BoardDrawOrder(present)
	}
	pts := func(c geom.Contour) [][2]float64 {
		out := make([][2]float64, len(c))
		for i, q := range c {
			x, y := o.apply(q)
			out[i] = [2]float64{(dx + x*f) * pt, (dy + y*f) * pt}
		}
		return out
	}
	byLayer := map[int][]*scene.Item{}
	var drills []*scene.Item
	for i := range s.Scene.Items {
		it := &s.Scene.Items[i]
		switch {
		case !vis[it.Layer] || it.Kind == scene.Label:
		case it.Kind == scene.Drill:
			drills = append(drills, it)
		default:
			byLayer[it.Layer] = append(byLayer[it.Layer], it)
		}
	}
	for _, n := range order {
		c := col[n]
		if j.Opt.Black {
			c = color.RGBA{0, 0, 0, 255}
		}
		p.Fill(c)
		for _, it := range byLayer[n] {
			for _, ct := range it.Shape {
				if it.Kind == scene.Hairline {
					for _, q := range hairline(ct, 0.1/f) {
						p.Path(pts(q))
					}
					continue
				}
				if len(ct) >= 3 {
					p.Path(pts(ct))
				}
			}
			p.FillPath()
		}
	}
	if !j.NoDrill && len(drills) > 0 {
		p.Fill(pal.Background)
		for _, it := range drills {
			for _, ct := range it.Shape {
				if len(ct) >= 3 {
					p.Path(pts(ct))
				}
			}
		}
		p.FillPath()
	}
}

// hairline turns a contour's edges into thin quadrilaterals (w mm wide).
func hairline(c geom.Contour, w float64) []geom.Contour {
	var out []geom.Contour
	for i := range c {
		a, b := c[i], c[(i+1)%len(c)]
		dx, dy := b.X-a.X, b.Y-a.Y
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		nx, ny := -dy/l*w/2, dx/l*w/2
		out = append(out, geom.Contour{
			{X: a.X + nx, Y: a.Y + ny}, {X: b.X + nx, Y: b.Y + ny},
			{X: b.X - nx, Y: b.Y - ny}, {X: a.X - nx, Y: a.Y - ny},
		})
	}
	return out
}

// PageLayout is where a sheet lands on the first page, for a preview: the
// paper (mm, as oriented), the printable area, the factor, the pages it
// takes and the mapping of drawing points.
type PageLayout struct {
	PW, PH         float64 // the paper
	AX, AY, AW, AH float64 // the printable area, from the lower left
	F              float64 // the factor ("Actual scaling")
	Pages          int
	o              orientation
	dx, dy         float64
}

// Layout lays out a sheet as PDF does and returns its first page.
func (j *Job) Layout(s Sheet) (PageLayout, error) {
	pw, ph, err := PaperSize(j.Opt.Paper)
	if err != nil {
		return PageLayout{}, err
	}
	if j.Opt.Landscape {
		pw, ph = ph, pw
	}
	b := j.Opt.Border
	l := PageLayout{PW: pw, PH: ph, AX: b[0], AY: b[3], AW: pw - b[0] - b[2], AH: ph - b[1] - b[3]}
	if j.Opt.Caption {
		l.AY += captionHeight
		l.AH -= captionHeight
	}
	if l.AW <= 0 || l.AH <= 0 {
		return l, fmt.Errorf("the borders leave no room on %s paper", j.Opt.Paper)
	}
	ext := s.Area
	if ext == (geom.Rect{}) {
		ext = visibleExtent(s)
	}
	if ext.Empty() {
		return l, nil
	}
	l.o = j.orient(ext)
	w, h := l.o.size()
	l.F = fitFactor(j.Opt.Factor, j.Opt.PageLimit, w, h, l.AW, l.AH)
	nx := max(1, int(math.Ceil(w*l.F/l.AW-1e-9)))
	ny := max(1, int(math.Ceil(h*l.F/l.AH-1e-9)))
	l.Pages = nx * ny
	ox, oy := 0.0, 0.0
	if nx == 1 {
		ox = align(j.Opt.Align, "L", "R", l.AW-w*l.F)
	}
	if ny == 1 {
		oy = align(j.Opt.Align, "B", "T", l.AH-h*l.F)
	} else {
		oy = float64(ny)*l.AH - h*l.F
	}
	l.dx, l.dy = l.AX+ox, l.AY+oy-float64(ny-1)*l.AH
	return l, nil
}

// Map is where a drawing point lands on the page, in mm from its lower
// left corner.
func (l PageLayout) Map(p geom.Pt) (x, y float64) {
	fx, fy := l.o.apply(p)
	return l.dx + fx*l.F, l.dy + fy*l.F
}
