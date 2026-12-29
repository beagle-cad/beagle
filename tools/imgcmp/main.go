// Command imgcmp compares two monochrome renderings of the same drawing
// (one from Eagle, one from Beagle) that may be framed differently. It
// finds the integer pixel offset that best aligns them, reports the
// fraction of lit pixels that disagree, and optionally writes a diff image:
// white where both agree, red where only the first image is lit, green
// where only the second is.
//
//	imgcmp [-search 40] [-tol 1] [-diff out.png] eagle.png beagle.png
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"

	"beagle/internal/imgdiff"
)

func main() {
	search := flag.Int("search", 40, "maximum offset to search, pixels")
	tol := flag.Int("tol", 0, "a lit pixel matches if the other image has a lit pixel within this many pixels")
	diff := flag.String("diff", "", "write a diff image here")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: imgcmp [-search n] [-tol n] [-diff out.png] a.png b.png")
		os.Exit(2)
	}
	a, err := imgdiff.Load(flag.Arg(0))
	if a != nil {
		imgdiff.Normalize(a)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	b, err := imgdiff.Load(flag.Arg(1))
	if b != nil {
		imgdiff.Normalize(b)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	r := imgdiff.Compare(a, b, *search, *tol)
	fmt.Printf("sizes %dx%d vs %dx%d, offset (%d,%d), %d mismatched px = %.2f%% of %d lit\n",
		a.W, a.H, b.W, b.H, r.DX, r.DY, r.Mismatch, 100*r.Fraction, r.Lit)
	if *diff == "" {
		return
	}
	out := image.NewRGBA(image.Rect(0, 0, a.W, a.H))
	for y := 0; y < a.H; y++ {
		for x := 0; x < a.W; x++ {
			pa, pb := a.At(x, y), b.At(x-r.DX, y-r.DY)
			c := color.RGBA{0, 0, 0, 255}
			switch {
			case pa && pb:
				c = color.RGBA{255, 255, 255, 255}
			case pa:
				c = color.RGBA{255, 40, 40, 255}
			case pb:
				c = color.RGBA{40, 255, 40, 255}
			}
			out.Set(x, y, c)
		}
	}
	if f, err := os.Create(*diff); err == nil {
		png.Encode(f, out)
		f.Close()
	}
}
