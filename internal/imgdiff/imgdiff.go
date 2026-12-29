// Package imgdiff compares monochrome renderings that may be framed
// differently, as produced by Eagle's EXPORT IMAGE and by Beagle.
package imgdiff

import (
	"image"
	"image/png"
	"os"
)

// Bitmap is a binary image: true pixels are lit.
type Bitmap struct {
	W, H int
	Px   []bool
}

// FromImage thresholds an image at 50% brightness.
func FromImage(img image.Image) *Bitmap {
	b := img.Bounds()
	bm := &Bitmap{W: b.Dx(), H: b.Dy(), Px: make([]bool, b.Dx()*b.Dy())}
	for y := 0; y < bm.H; y++ {
		for x := 0; x < bm.W; x++ {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			bm.Px[y*bm.W+x] = r+g+bl > 3*0x8000
		}
	}
	return bm
}

// Load reads a PNG file as a bitmap.
func Load(path string) (*Bitmap, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	return FromImage(img), nil
}

// At reports whether (x, y) is lit; outside pixels are dark.
func (b *Bitmap) At(x, y int) bool {
	if x < 0 || y < 0 || x >= b.W || y >= b.H {
		return false
	}
	return b.Px[y*b.W+x]
}

// Lit counts lit pixels.
func (b *Bitmap) Lit() int {
	n := 0
	for _, p := range b.Px {
		if p {
			n++
		}
	}
	return n
}

func mismatch(a, b *Bitmap, dx, dy, step int) int {
	n := 0
	for y := 0; y < a.H; y += step {
		for x := 0; x < a.W; x += step {
			if a.At(x, y) != b.At(x-dx, y-dy) {
				n++
			}
		}
	}
	for y := 0; y < b.H; y += step {
		for x := 0; x < b.W; x += step {
			ax, ay := x+dx, y+dy
			if b.Px[y*b.W+x] && (ax < 0 || ay < 0 || ax >= a.W || ay >= a.H) {
				n++
			}
		}
	}
	return n
}

// Align finds the offset (dx, dy) of b relative to a, within ±search
// pixels, that minimizes disagreeing pixels.
func Align(a, b *Bitmap, search int) (int, int) {
	// Start from the offset that matches the lit bounding boxes, then
	// search around it.
	gx, gy := 0, 0
	if ax0, ay0, ok := a.litMin(); ok {
		if bx0, by0, ok := b.litMin(); ok {
			gx, gy = ax0-bx0, ay0-by0
		}
	}
	best, bdx, bdy := -1, gx, gy
	for dy := gy - search; dy <= gy+search; dy += 2 {
		for dx := gx - search; dx <= gx+search; dx += 2 {
			if m := mismatch(a, b, dx, dy, 3); best < 0 || m < best {
				best, bdx, bdy = m, dx, dy
			}
		}
	}
	best = -1
	cx, cy := bdx, bdy
	for dy := cy - 2; dy <= cy+2; dy++ {
		for dx := cx - 2; dx <= cx+2; dx++ {
			if m := mismatch(a, b, dx, dy, 1); best < 0 || m < best {
				best, bdx, bdy = m, dx, dy
			}
		}
	}
	return bdx, bdy
}

// near reports whether a pixel within r of (x, y) is lit. The point may
// lie outside the image (an object at one image's edge can be a pixel
// beyond the other's).
func (b *Bitmap) near(x, y, r int) bool {
	for yy := y - r; yy <= y+r; yy++ {
		for xx := x - r; xx <= x+r; xx++ {
			if b.At(xx, yy) {
				return true
			}
		}
	}
	return false
}

// Result summarizes a comparison.
type Result struct {
	DX, DY   int
	Mismatch int     // lit pixels of either image unmatched within tolerance
	Lit      int     // lit pixels of a
	Fraction float64 // Mismatch / Lit
}

// Compare aligns b to a and counts lit pixels that have no lit pixel in
// the other image within tol pixels.
func Compare(a, b *Bitmap, search, tol int) Result {
	dx, dy := Align(a, b, search)
	n := 0
	for y := 0; y < a.H; y++ {
		for x := 0; x < a.W; x++ {
			if a.Px[y*a.W+x] && !b.near(x-dx, y-dy, tol) {
				n++
			}
		}
	}
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			if b.Px[y*b.W+x] && !a.near(x+dx, y+dy, tol) {
				n++
			}
		}
	}
	lit := a.Lit()
	return Result{DX: dx, DY: dy, Mismatch: n, Lit: lit, Fraction: float64(n) / float64(max(lit, 1))}
}

// Normalize inverts b if most pixels are lit, so that objects are always
// the lit pixels (Eagle exports schematics black on white).
func Normalize(b *Bitmap) *Bitmap {
	if b.Lit() > len(b.Px)/2 {
		for i := range b.Px {
			b.Px[i] = !b.Px[i]
		}
	}
	return b
}

// litMin returns the top-left corner of the lit pixels' bounding box.
func (b *Bitmap) litMin() (int, int, bool) {
	minX, minY := b.W, b.H
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			if b.Px[y*b.W+x] {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
			}
		}
	}
	return minX, minY, minX < b.W
}
