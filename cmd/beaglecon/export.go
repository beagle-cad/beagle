package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strconv"
	"strings"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/pour"
	"beagle/internal/raster"
	"beagle/internal/scene"
)

// exportImage renders selected layers of a board to a PNG.
//
//	beaglecon export-image [-layers 1,16,17,18,20] [-dpi 300] [-area x1,y1,x2,y2] [-margin mm] in.brd out.png
//
// The output is monochrome: objects white on black, drill holes black, like
// Eagle's EXPORT IMAGE ... MONOCHROME.
func exportImage(args []string) int {
	fs := flag.NewFlagSet("export-image", flag.ExitOnError)
	layersFlag := fs.String("layers", "1,16,17,18,20", "comma-separated layer numbers")
	dpi := fs.Float64("dpi", 300, "resolution")
	area := fs.String("area", "", "world area x1,y1,x2,y2 in mm (default: extent of shown layers)")
	margin := fs.Float64("margin", 0, "extra margin around the extent, mm")
	printBounds := fs.Bool("bounds", false, "print the extent of the shown layers and exit")
	allLayers := fs.Bool("frame-all", true, "frame the image to the extent of all layers, like Eagle")
	sheetNum := fs.Int("sheet", 1, "schematic sheet (1-based)")
	doPour := fs.Bool("pour", false, "compute signal polygon copper (like Eagle's RATSNEST)")
	fs.Parse(args)
	if fs.NArg() < 1 || (!*printBounds && fs.NArg() < 2) {
		fmt.Fprintln(os.Stderr, "usage: beaglecon export-image [flags] in.brd out.png")
		return 2
	}
	f, err := eagle.ReadFile(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	layers := map[int]bool{}
	for _, s := range strings.Split(*layersFlag, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err == nil {
			layers[n] = true
		}
	}
	var sc *scene.Scene
	if f.Drawing != nil && f.Drawing.Schematic != nil {
		sc = scene.Schematic(f.Eagle, *sheetNum-1)
	} else {
		sc = scene.Board(f.Eagle, scene.BoardOptions{})
		if *doPour {
			t0 := time.Now()
			res := pour.Board(f.Drawing.Board, sc, nil)
			pour.Apply(sc, f.Drawing.Board, res)
			fmt.Fprintf(os.Stderr, "poured %d polygons in %s\n", len(res), time.Since(t0).Round(time.Millisecond))
		}
	}
	keep := func(it *scene.Item) bool {
		if !layers[it.Layer] {
			return false
		}
		if it.Layer == 17 || it.Layer == 18 {
			switch it.Side {
			case scene.TopSide:
				return layers[1] || !layers[16]
			case scene.BottomSide:
				return layers[16]
			case scene.InnerSide:
				return false
			}
		}
		return true
	}
	fill := func(it *scene.Item) bool { return it.Kind != scene.Drill && it.Kind != scene.Label && keep(it) }
	holes := func(it *scene.Item) bool { return it.Kind == scene.Drill && layers[it.Layer] }

	ext := geom.EmptyRect()
	for i := range sc.Items {
		if *allLayers || fill(&sc.Items[i]) {
			ext = ext.Union(sc.Items[i].Shape.Bounds())
		}
	}
	if *printBounds {
		fmt.Printf("%.6f %.6f %.6f %.6f (%.4f x %.4f mm)\n", ext.Min.X, ext.Min.Y, ext.Max.X, ext.Max.Y, ext.W(), ext.H())
		return 0
	}
	if *area != "" {
		var x1, y1, x2, y2 float64
		if _, err := fmt.Sscanf(*area, "%g,%g,%g,%g", &x1, &y1, &x2, &y2); err != nil {
			fmt.Fprintln(os.Stderr, "bad -area:", err)
			return 2
		}
		ext = geom.Rect{Min: geom.Pt{X: x1, Y: y1}, Max: geom.Pt{X: x2, Y: y2}}
	} else {
		ext = ext.Inflate(*margin)
	}
	v := raster.View{Area: ext, DPI: *dpi}
	w, h := v.Size()
	img := image.NewGray(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
	raster.Composite(img, raster.Mask(sc, v, fill), color.White)
	raster.Composite(img, raster.Mask(sc, v, holes), color.Black)
	out, err := os.Create(fs.Arg(1))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer out.Close()
	if err := png.Encode(out, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("%dx%d px, area %.4f,%.4f .. %.4f,%.4f mm\n", w, h, ext.Min.X, ext.Min.Y, ext.Max.X, ext.Max.Y)
	return 0
}
