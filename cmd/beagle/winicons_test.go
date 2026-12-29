package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

// TestWindowIcons draws every kind's icon; WINICONS_PNG saves them side by
// side to look at.
func TestWindowIcons(t *testing.T) {
	kinds := []string{"cp", "sch", "brd", "lbr", "cam", "txt"}
	sheet := image.NewRGBA(image.Rect(0, 0, 48*len(kinds), 80))
	for i, k := range kinds {
		for j, n := range []int{16, 32} {
			img := windowIcon(k, n)
			if img.Bounds().Dx() != n || img.RGBAAt(n/2, 1).A == 0 {
				t.Fatalf("%s %d: no icon", k, n)
			}
			draw.Draw(sheet, image.Rect(i*48+4, j*24+4+j*16, i*48+4+n, j*24+4+j*16+n), img, image.Point{}, draw.Over)
		}
	}
	if p := os.Getenv("WINICONS_PNG"); p != "" {
		f, _ := os.Create(p)
		png.Encode(f, sheet)
		f.Close()
	}
}
