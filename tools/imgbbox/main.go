// Command imgbbox prints the size of PNG images and the bounding box of
// their non-black pixels, for checking image framing against Eagle.
package main

import (
	"fmt"
	"image"
	_ "image/png"
	"os"
)

func main() {
	for _, p := range os.Args[1:] {
		f, err := os.Open(p)
		if err != nil {
			fmt.Println(p, err)
			continue
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			fmt.Println(p, err)
			continue
		}
		b := img.Bounds()
		minX, minY, maxX, maxY := b.Max.X, b.Max.Y, -1, -1
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				if r+g+bl > 3*0x8000 {
					if x < minX {
						minX = x
					}
					if x > maxX {
						maxX = x
					}
					if y < minY {
						minY = y
					}
					if y > maxY {
						maxY = y
					}
				}
			}
		}
		fmt.Printf("%s: %dx%d, lit x %d..%d y %d..%d\n", p, b.Dx(), b.Dy(), minX, maxX, minY, maxY)
	}
}
