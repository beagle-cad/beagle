// Package fabcheck checks a set of manufacturing files (Gerber copper,
// mask, legend and profile files and Excellon drill files) against the
// board they were made from, the way a board house's front end would:
// the copper read back from the files is labelled into islands, joined
// through the plated holes, and compared with the board's nets (opens and
// shorts); gaps between different nets, annular rings, drill positions
// and sizes, mask openings over pads and copper outside the outline are
// measured. It reads only the files and the board's netlist and holes, so
// it checks Beagle's CAM output independently of how it was made, and
// runs the same way on Eagle's output as a reference.
package fabcheck

import (
	"fmt"
	"math"
	"os"

	"beagle/internal/geom"
	"beagle/internal/gerber"
)

// Grid maps board millimetres to pixels: pixel (x, y) covers
// [Min.X+x*Res, Min.X+(x+1)*Res] and counts y down from Max.Y, as
// gerber.Render draws.
type Grid struct {
	Area geom.Rect
	Res  float64 // mm per pixel
	W, H int
}

// NewGrid covers area (grown to whole pixels) at res mm per pixel.
func NewGrid(area geom.Rect, res float64) Grid {
	w := int(math.Ceil(area.W() / res))
	h := int(math.Ceil(area.H() / res))
	area.Max.X = area.Min.X + float64(w)*res
	area.Max.Y = area.Min.Y + float64(h)*res
	return Grid{Area: area, Res: res, W: w, H: h}
}

// Px is the pixel holding p.
func (g Grid) Px(p geom.Pt) (int, int) {
	return int(math.Floor((p.X - g.Area.Min.X) / g.Res)), int(math.Floor((g.Area.Max.Y - p.Y) / g.Res))
}

// Pt is the middle of pixel (x, y).
func (g Grid) Pt(x, y int) geom.Pt {
	return geom.Pt{X: g.Area.Min.X + (float64(x)+0.5)*g.Res, Y: g.Area.Max.Y - (float64(y)+0.5)*g.Res}
}

// Bits is a one-byte-per-pixel mask (0 or 1).
type Bits struct {
	W, H int
	Pix  []byte
}

func newBits(w, h int) *Bits { return &Bits{W: w, H: h, Pix: make([]byte, w*h)} }

// At reports whether (x, y) is set; outside the mask it is not.
func (b *Bits) At(x, y int) bool {
	return x >= 0 && y >= 0 && x < b.W && y < b.H && b.Pix[y*b.W+x] != 0
}

// Count is the number of set pixels.
func (b *Bits) Count() int {
	n := 0
	for _, v := range b.Pix {
		n += int(v)
	}
	return n
}

// ReadGerber parses a Gerber file.
func ReadGerber(path string) (*gerber.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	im, err := gerber.ParseGerber(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return im, nil
}

// ReadDrill parses an Excellon file.
func ReadDrill(path string) (*gerber.Drill, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d, err := gerber.ParseExcellon(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return d, nil
}

// Rasterize draws im on g: a pixel is set where the artwork covers its
// middle (coverage of at least half).
func Rasterize(im *gerber.Image, g Grid) *Bits {
	a := gerber.Render(im, g.Area, 25.4/g.Res)
	b := newBits(g.W, g.H)
	w := min(g.W, a.Rect.Dx())
	for y := 0; y < g.H && y < a.Rect.Dy(); y++ {
		row := a.Pix[y*a.Stride:]
		out := b.Pix[y*g.W:]
		for x := 0; x < w; x++ {
			if row[x] >= 128 {
				out[x] = 1
			}
		}
	}
	return b
}
