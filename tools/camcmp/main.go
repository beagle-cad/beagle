// Command camcmp compares CAM outputs: each Gerber and Excellon file in
// Eagle's output directory is rendered together with Beagle's file of the
// same relative path, and the lit pixels that differ are counted. Drill
// files are also compared tool by tool.
//
//	camcmp [-dpi 1000] [-tol 1] [-png dir] [-crop x1,y1,x2,y2] eagle_dir beagle_dir
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"beagle/internal/geom"
	"beagle/internal/gerber"
	"beagle/internal/imgdiff"
)

func main() {
	dpi := flag.Float64("dpi", 1000, "render resolution")
	tol := flag.Int("tol", 1, "pixel tolerance")
	pngDir := flag.String("png", "", "write difference images here")
	stats := flag.Bool("stats", false, "compare the Gerber operations (flashes, strokes, regions by aperture type)")
	render := flag.String("render", "", "render this Gerber file to the PNG given as argument and exit")
	crop := flag.String("crop", "", "compare only this area: x1,y1,x2,y2 (mm)")
	flag.Parse()
	if *render != "" {
		im := readGerber(*render)
		if im == nil {
			os.Exit(1)
		}
		m := gerber.Render(im, cropArea(*crop, im.Bounds().Inflate(1)), *dpi)
		f, _ := os.Create(flag.Arg(0))
		png.Encode(f, threshold(m))
		f.Close()
		return
	}
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: camcmp [-dpi n] [-tol n] [-png dir] eagle_dir beagle_dir")
		os.Exit(2)
	}
	eDir, bDir := flag.Arg(0), flag.Arg(1)
	var files []string
	filepath.WalkDir(eDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(eDir, p)
			files = append(files, rel)
		}
		return nil
	})
	sort.Strings(files)
	bad := 0
	for _, rel := range files {
		ext := strings.ToLower(filepath.Ext(rel))
		ep, bp := filepath.Join(eDir, rel), filepath.Join(bDir, rel)
		if _, err := os.Stat(bp); err != nil {
			fmt.Printf("%-50s MISSING\n", rel)
			bad++
			continue
		}
		var ei, bi *gerber.Image
		var note string
		switch ext {
		case ".gbr", ".ger", ".gtl", ".gbl", ".gts", ".gbs", ".gto", ".gbo", ".gtp", ".gbp", ".gko", ".g2", ".g15":
			ei, bi = readGerber(ep), readGerber(bp)
		case ".dxf":
			note = compareDXF(ep, bp)
			fmt.Printf("%-50s %s\n", rel, note)
			if note != "same" {
				bad++
			}
			continue
		case ".xln", ".drl", ".txt":
			if ext == ".txt" && !strings.Contains(rel, "Drill") {
				note = compareText(ep, bp)
				fmt.Printf("%-50s %s\n", rel, note)
				if note != "same" {
					bad++
				}
				continue
			}
			ed, bd := readDrill(ep), readDrill(bp)
			if ed == nil || bd == nil {
				fmt.Printf("%-50s UNREADABLE\n", rel)
				bad++
				continue
			}
			note = compareTools(ed, bd)
			ei, bi = ed.Image(), bd.Image()
		default:
			continue
		}
		if ei == nil || bi == nil {
			fmt.Printf("%-50s UNREADABLE\n", rel)
			bad++
			continue
		}
		area := cropArea(*crop, ei.Bounds().Union(bi.Bounds()).Inflate(1))
		if area.Empty() {
			fmt.Printf("%-50s empty (both)\n", rel)
			continue
		}
		em, bm := gerber.Render(ei, area, *dpi), gerber.Render(bi, area, *dpi)
		a, b := imgdiff.FromImage(threshold(em)), imgdiff.FromImage(threshold(bm))
		r := imgdiff.Compare(a, b, 0, *tol)
		status := "ok"
		if r.Fraction > 0.001 {
			status = "DIFF"
			bad++
		}
		fmt.Printf("%-50s %-4s %7.4f%% of %d px %s\n", rel, status, 100*r.Fraction, r.Lit, note)
		if *stats && ei.Stats != nil {
			fmt.Printf("    %s\n", statLine(ei.Stats, bi.Stats))
		}
		if *pngDir != "" && status != "ok" {
			writeDiff(filepath.Join(*pngDir, strings.ReplaceAll(rel, string(filepath.Separator), "_")+".png"), a, b)
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
}

func readGerber(p string) *gerber.Image {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	im, err := gerber.ParseGerber(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, p, err)
		return nil
	}
	return im
}

func readDrill(p string) *gerber.Drill {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	d, err := gerber.ParseExcellon(f)
	if err != nil {
		return nil
	}
	return d
}

// compareTools reports differences in the hole counts per diameter.
func compareTools(a, b *gerber.Drill) string {
	count := func(d *gerber.Drill) map[string]int {
		m := map[string]int{}
		for _, h := range d.Holes {
			m[fmt.Sprintf("%.3f", h.Dia)]++
		}
		return m
	}
	ca, cb := count(a), count(b)
	var diffs []string
	for k, n := range ca {
		if cb[k] != n {
			diffs = append(diffs, fmt.Sprintf("%smm %d/%d", k, n, cb[k]))
		}
	}
	for k, n := range cb {
		if _, ok := ca[k]; !ok {
			diffs = append(diffs, fmt.Sprintf("%smm 0/%d", k, n))
		}
	}
	sort.Strings(diffs)
	if len(diffs) == 0 {
		return fmt.Sprintf("tools same (%d holes)", len(a.Holes))
	}
	return "tools: " + strings.Join(diffs, ", ")
}

func compareText(a, b string) string {
	x, _ := os.ReadFile(a)
	y, _ := os.ReadFile(b)
	if string(x) == string(y) {
		return "same"
	}
	return "TEXT DIFFERS"
}

func threshold(m *image.Alpha) image.Image {
	g := image.NewGray(m.Bounds())
	for i, a := range m.Pix {
		if a >= 128 {
			g.Pix[i] = 255
		}
	}
	return g
}

// writeDiff writes Eagle-only pixels red, Beagle-only blue, common gray.
func writeDiff(p string, a, b *imgdiff.Bitmap) {
	img := image.NewRGBA(image.Rect(0, 0, a.W, a.H))
	for y := 0; y < a.H; y++ {
		for x := 0; x < a.W; x++ {
			ea, eb := a.At(x, y), b.At(x, y)
			c := color.RGBA{255, 255, 255, 255}
			switch {
			case ea && eb:
				c = color.RGBA{160, 160, 160, 255}
			case ea:
				c = color.RGBA{220, 0, 0, 255}
			case eb:
				c = color.RGBA{0, 0, 220, 255}
			}
			img.Set(x, y, c)
		}
	}
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.Create(p)
	if err != nil {
		return
	}
	png.Encode(f, img)
	f.Close()
}

// compareDXF compares two DXF files as sorted entity lines, ignoring the
// creation date.
func compareDXF(a, b string) string {
	lines := func(p string) []string {
		data, _ := os.ReadFile(p)
		ls := strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n")
		for i := range ls {
			if i > 0 && ls[i-1] == "$TDCREATE" && i+1 < len(ls) {
				ls[i+1] = ""
			}
		}
		sort.Strings(ls)
		return ls
	}
	x, y := lines(a), lines(b)
	if strings.Join(x, "\n") == strings.Join(y, "\n") {
		return "same"
	}
	return fmt.Sprintf("DXF DIFFERS (%d/%d lines)", len(x), len(y))
}

// statLine lists operation counts as eagle/beagle, marking differences.
func statLine(a, b map[string]int) string {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	var ks []string
	for k := range keys {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var out []string
	for _, k := range ks {
		mark := ""
		if a[k] != b[k] {
			mark = "*"
		}
		out = append(out, fmt.Sprintf("%s %d/%d%s", k, a[k], b[k], mark))
	}
	return strings.Join(out, ", ")
}

// cropArea is the -crop area, or area when there is none.
func cropArea(crop string, area geom.Rect) geom.Rect {
	if crop == "" {
		return area
	}
	var x1, y1, x2, y2 float64
	if _, err := fmt.Sscanf(crop, "%g,%g,%g,%g", &x1, &y1, &x2, &y2); err != nil {
		fmt.Fprintln(os.Stderr, "camcmp: -crop:", err)
		os.Exit(2)
	}
	return geom.Rect{Min: geom.Pt{X: x1, Y: y1}, Max: geom.Pt{X: x2, Y: y2}}
}
