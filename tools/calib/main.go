// Command calib measures how Eagle draws schematic objects, to calibrate
// Beagle's schematic rendering.
//
//	calib gen -dir D            write D/calib.sch (test objects in a grid)
//	calib run -dir D            run Eagle to export one image per layer
//	calib measure -dir D        print Eagle's measured extents per object
//	                            next to Beagle's for the same objects
//	calib compare -dir D        write D/cmp: each object's cell from Eagle's
//	                            export beside Beagle's rendering
//	calib runs -dir D           print the lit and dark run lengths of the
//	                            dashed wires in Eagle's export
//
// Every object sits in its own grid cell. Marker squares on layer 98 at
// known coordinates map pixels to millimeters exactly, so measurements are
// independent of Eagle's image framing.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/imgdiff"
	"beagle/internal/raster"
	"beagle/internal/scene"
	"beagle/tools/refharness/eaglerun"
)

var dpi = func() float64 {
	if v := os.Getenv("CALIB_DPI"); v != "" {
		var f float64
		fmt.Sscanf(v, "%g", &f)
		return f
	}
	return dpiDefault
}()

const (
	cellW, cellH = 60.0, 40.0
	cols         = 8
	dpiDefault   = 508.0 // 20 px/mm
	markerLayer  = 98
)

// object is one calibration subject.
type object struct {
	name  string
	layer int // layer whose export holds the object
	xml   string
	// for symbol-based objects, the symbol definition
	symbol string
	// pad connected to the symbol's pin (empty: no package)
	pad string
}

func cellOrigin(i int) (float64, float64) {
	return float64(i%cols) * cellW, -float64(i/cols) * cellH
}

func f(v float64) string { return eagle.FromMM(v).String() }

func objects() []object {
	var objs []object
	add := func(o object) { objs = append(objs, o) }
	// Texts. Each text is placed at the cell origin + (5, 10).
	type tx struct {
		name, font, rot, align, value string
		size                          float64
	}
	texts := []tx{
		{"vec", "vector", "R0", "", "HHHHH", 5},
		{"prop", "proportional", "R0", "", "HHHHH", 5},
		{"fixed", "fixed", "R0", "", "HHHHH", 5},
		{"prop-desc", "proportional", "R0", "", "Hxgy", 5},
		{"vec-desc", "vector", "R0", "", "Hxgy", 5},
		{"vec-ml", "vector", "R0", "", "H\nH\nH", 5},
		{"prop-ml", "proportional", "R0", "", "H\nH\nH", 5},
		{"vec-r90", "vector", "R90", "", "HHH", 5},
		{"vec-r180", "vector", "R180", "", "HHH", 5},
		{"vec-r270", "vector", "R270", "", "HHH", 5},
		{"vec-sr180", "vector", "SR180", "", "HHH", 5},
		{"vec-mr0", "vector", "MR0", "", "HHH", 5},
		{"vec-center", "vector", "R0", "center", "HHH", 5},
		{"vec-tr", "vector", "R0", "top-right", "HHH", 5},
		{"prop-center", "proportional", "R0", "center", "HHH", 5},
		{"prop-r180", "proportional", "R180", "", "HHH", 5},
		{"prop-i", "proportional", "R0", "", "iiiii", 5},
		{"prop-W", "proportional", "R0", "", "WWWWW", 5},
		{"prop-small", "proportional", "R0", "", "HHHHH", 1.778},
		{"vec-bar", "vector", "R0", "", "A!BCD!E", 5},
		{"prop-HH", "proportional", "R0", "", "HH", 5},
		{"prop-H_H", "proportional", "R0", "", "H H", 5},
		{"prop-H__H", "proportional", "R0", "", "H  H", 5},
		{"prop-HcH", "proportional", "R0", "", "H,H", 5},
		{"vec-H_H", "vector", "R0", "", "H H", 5},
		{"vec-HH", "vector", "R0", "", "HH", 5},
		{"prop-bar", "proportional", "R0", "", "A!BCD!E", 5},
		{"prop-bar-open", "proportional", "R0", "", "!RST", 5},
		{"prop-escape", "proportional", "R0", "", `A\!B`, 5},
	}
	for _, t := range texts {
		attrs := ""
		if t.rot != "R0" {
			attrs += fmt.Sprintf(` rot="%s"`, t.rot)
		}
		if t.align != "" {
			attrs += fmt.Sprintf(` align="%s"`, t.align)
		}
		add(object{name: "text-" + t.name, layer: 97, xml: fmt.Sprintf(
			`<text x="{X30}" y="{Y20}" size="%s" layer="97" font="%s"%s>%s</text>`, f(t.size), t.font, attrs, t.value)})
	}
	// Pins: one symbol per configuration, instance at cell origin + (10, 15).
	type pn struct {
		name, length, visible, function, rot string
	}
	pins := []pn{
		{"point", "point", "both", "none", "R0"},
		{"short", "short", "both", "none", "R0"},
		{"middle", "middle", "both", "none", "R0"},
		{"long", "long", "both", "none", "R0"},
		{"vis-pin", "middle", "pin", "none", "R0"},
		{"vis-pad", "middle", "pad", "none", "R0"},
		{"vis-off", "middle", "off", "none", "R0"},
		{"dot", "middle", "both", "dot", "R0"},
		{"clk", "middle", "both", "clk", "R0"},
		{"dotclk", "middle", "both", "dotclk", "R0"},
		{"r90", "middle", "both", "none", "R90"},
		{"r180", "middle", "both", "none", "R180"},
		{"r270", "middle", "both", "none", "R270"},
	}
	for _, p := range pins {
		sym := fmt.Sprintf(`<symbol name="P-%s">
<pin name="PNAME" x="0" y="0" visible="%s" length="%s" function="%s" rot="%s"/>
</symbol>`, p.name, p.visible, p.length, p.function, p.rot)
		add(object{name: "pin-" + p.name, layer: 94, symbol: sym})
	}
	for _, pc := range []struct{ name, length, rot, pad string }{
		{"pad-short", "short", "R0", "12"},
		{"pad-middle", "middle", "R0", "12"},
		{"pad-long", "long", "R0", "12"},
		{"pad-r180", "middle", "R180", "12"},
		{"pad-r90", "middle", "R90", "12"},
		{"pad-multi", "middle", "R0", "1 2 3"},
	} {
		sym := fmt.Sprintf(`<symbol name="P-%s">
<pin name="PNAME" x="0" y="0" length="%s" rot="%s"/>
</symbol>`, pc.name, pc.length, pc.rot)
		add(object{name: "pin-" + pc.name, layer: 95, symbol: sym, pad: pc.pad})
	}
	// Net pieces on layer 91, all in one net per cell.
	add(object{name: "net-wire", layer: 91, xml: `<net name="N1" class="0"><segment>
<wire x1="{X10}" y1="{Y20}" x2="{X50}" y2="{Y20}" width="0.1524" layer="91"/>
</segment></net>`})
	add(object{name: "net-junction", layer: 91, xml: `<net name="N2" class="0"><segment>
<junction x="{X30}" y="{Y20}"/>
</segment></net>`})
	add(object{name: "net-label", layer: 95, xml: `<net name="LABELNET" class="0"><segment>
<label x="{X20}" y="{Y20}" size="1.778" layer="95"/>
</segment></net>`})
	add(object{name: "net-xref", layer: 95, xml: `<net name="XREF" class="0"><segment>
<label x="{X20}" y="{Y20}" size="1.778" layer="95" xref="yes"/>
</segment></net>`})
	add(object{name: "frame", layer: 94, xml: `<frame x1="{X2}" y1="{Y2}" x2="{X58}" y2="{Y38}" columns="4" rows="3" layer="94"/>`})
	add(object{name: "wire-longdash", layer: 94, xml: `<wire x1="{X2}" y1="{Y20}" x2="{X58}" y2="{Y20}" width="0.254" layer="94" style="longdash"/>`})
	add(object{name: "wire-shortdash", layer: 94, xml: `<wire x1="{X2}" y1="{Y20}" x2="{X58}" y2="{Y20}" width="0.254" layer="94" style="shortdash"/>`})
	add(object{name: "wire-dashdot", layer: 94, xml: `<wire x1="{X2}" y1="{Y20}" x2="{X58}" y2="{Y20}" width="0.254" layer="94" style="dashdot"/>`})
	add(object{name: "wire-longdash-w0.1", layer: 94, xml: `<wire x1="{X2}" y1="{Y20}" x2="{X58}" y2="{Y20}" width="0.1" layer="94" style="longdash"/>`})
	add(object{name: "wire-longdash-w0.6", layer: 94, xml: `<wire x1="{X2}" y1="{Y20}" x2="{X58}" y2="{Y20}" width="0.6" layer="94" style="longdash"/>`})
	for _, st := range []string{"shortdash", "dashdot"} {
		for _, w := range []string{"0.6", "1.0"} {
			add(object{name: "wire-" + st + "-w" + w, layer: 94, xml: `<wire x1="{X2}" y1="{Y20}" x2="{X58}" y2="{Y20}" width="` + w + `" layer="94" style="` + st + `"/>`})
		}
	}
	add(object{name: "wire-longdash-w1.0", layer: 94, xml: `<wire x1="{X2}" y1="{Y20}" x2="{X58}" y2="{Y20}" width="1.0" layer="94" style="longdash"/>`})
	return objs
}

// expand replaces {Xn}/{Yn} with cell-relative coordinates.
func expand(s string, ox, oy float64) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '{')
		if i < 0 {
			b.WriteString(s)
			break
		}
		j := strings.IndexByte(s[i:], '}')
		b.WriteString(s[:i])
		tok := s[i+1 : i+j]
		var v float64
		fmt.Sscanf(tok[1:], "%g", &v)
		if tok[0] == 'X' {
			b.WriteString(f(ox + v))
		} else {
			b.WriteString(f(oy - v))
		}
		s = s[i+j+1:]
	}
	return b.String()
}

func gen(dir string) {
	objs := objects()
	var plain, nets, symbols, devsets, parts, insts strings.Builder
	n := len(objs)
	rows := (n + cols - 1) / cols
	// Markers: 2 mm squares just outside opposite corners of the grid.
	x2 := float64(cols) * cellW
	y2 := -float64(rows) * cellH
	fmt.Fprintf(&plain, `<rectangle x1="-4" y1="2" x2="-2" y2="4" layer="%d"/>`+"\n", markerLayer)
	fmt.Fprintf(&plain, `<rectangle x1="%s" y1="%s" x2="%s" y2="%s" layer="%d"/>`+"\n", f(x2+2), f(y2-4), f(x2+4), f(y2-2), markerLayer)
	for i, o := range objs {
		ox, oy := cellOrigin(i)
		if o.symbol != "" {
			sname := strings.SplitN(o.symbol, `"`, 3)[1]
			symbols.WriteString(o.symbol + "\n")
			devAttr, connects := "", ""
			if o.pad != "" {
				devAttr = ` package="PKG"`
				connects = `<connects>
<connect gate="G$1" pin="PNAME" pad="` + o.pad + `"/>
</connects>
`
			}
			fmt.Fprintf(&devsets, `<deviceset name="D-%s">
<gates>
<gate name="G$1" symbol="%s" x="0" y="0"/>
</gates>
<devices>
<device name=""`+devAttr+`>
`+connects+`<technologies>
<technology name=""/>
</technologies>
</device>
</devices>
</deviceset>
`, sname, sname)
			fmt.Fprintf(&parts, `<part name="U%d" library="calib" deviceset="D-%s" device=""/>`+"\n", i, sname)
			fmt.Fprintf(&insts, `<instance part="U%d" gate="G$1" x="%s" y="%s"/>`+"\n", i, f(ox+20), f(oy-20))
			continue
		}
		x := expand(o.xml, ox, oy)
		if strings.HasPrefix(x, "<net") {
			nets.WriteString(x + "\n")
		} else {
			plain.WriteString(x + "\n")
		}
	}
	doc := `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE eagle SYSTEM "eagle.dtd">
<eagle version="9.6.1">
<drawing>
<settings>
<setting alwaysvectorfont="no"/>
<setting verticaltext="up"/>
</settings>
<grid distance="0.1" unitdist="inch" unit="inch" style="lines" multiple="1" display="no" altdistance="0.01" altunitdist="inch" altunit="inch"/>
<layers>
<layer number="91" name="Nets" color="2" fill="1" visible="yes" active="yes"/>
<layer number="92" name="Busses" color="1" fill="1" visible="yes" active="yes"/>
<layer number="93" name="Pins" color="2" fill="1" visible="no" active="yes"/>
<layer number="94" name="Symbols" color="4" fill="1" visible="yes" active="yes"/>
<layer number="95" name="Names" color="7" fill="1" visible="yes" active="yes"/>
<layer number="96" name="Values" color="7" fill="1" visible="yes" active="yes"/>
<layer number="97" name="Info" color="7" fill="1" visible="yes" active="yes"/>
<layer number="98" name="Guide" color="6" fill="1" visible="yes" active="yes"/>
</layers>
<schematic>
<libraries>
<library name="calib">
<packages>
<package name="PKG">
<pad name="1" x="0" y="0" drill="0.8"/>
<pad name="2" x="2.54" y="0" drill="0.8"/>
<pad name="3" x="5.08" y="0" drill="0.8"/>
<pad name="12" x="7.62" y="0" drill="0.8"/>
</package>
</packages>
<symbols>
` + symbols.String() + `</symbols>
<devicesets>
` + devsets.String() + `</devicesets>
</library>
</libraries>
<parts>
` + parts.String() + `</parts>
<sheets>
<sheet>
<plain>
` + plain.String() + `</plain>
<instances>
` + insts.String() + `</instances>
<nets>
` + nets.String() + `</nets>
</sheet>
</sheets>
</schematic>
</drawing>
</eagle>
`
	must(os.WriteFile(filepath.Join(dir, "calib.sch"), []byte(doc), 0o644))
	fmt.Printf("%d objects\n", n)
}

var exportLayers = []int{91, 94, 95, 96, 97}

func run(dir string) {
	abs, _ := filepath.Abs(dir)
	w := strings.ReplaceAll(abs, "/", `\`)
	for _, l := range exportLayers {
		os.Remove(filepath.Join(abs, fmt.Sprintf("L%d.png", l)))
	}
	var cmd strings.Builder
	cmd.WriteString("SET PAD_NAMES OFF; ")
	for _, l := range exportLayers {
		fmt.Fprintf(&cmd, "DISPLAY NONE %d %d; EXPORT IMAGE '%s\\L%d.png' MONOCHROME %d; ", l, markerLayer, w, l, int(dpi))
	}
	cmd.WriteString("WRITE; QUIT;")
	eaglerun.SnapshotDir = filepath.Join(abs, "dialogs")
	res, err := eaglerun.Run("eagle.exe", []string{"-C", cmd.String(), w + `\calib.sch`}, 180*time.Second)
	if err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
	fmt.Println("exported in", res.Elapsed)
}

// pxMap converts pixel coordinates to millimeters using the two markers.
type pxMap struct{ sx, sy, ox, oy float64 }

func (m pxMap) mm(px, py float64) geom.Pt { return geom.Pt{X: m.ox + px*m.sx, Y: m.oy + py*m.sy} }
func (m pxMap) px(p geom.Pt) (float64, float64) {
	return (p.X - m.ox) / m.sx, (p.Y - m.oy) / m.sy
}

// findMarkers locates the two marker squares (the lit blobs nearest the
// top-left and bottom-right corners) and derives the pixel mapping.
func findMarkers(b *imgdiff.Bitmap, nObjs int) pxMap {
	rows := (nObjs + cols - 1) / cols
	x2 := float64(cols) * cellW
	y2 := -float64(rows) * cellH
	// Top-left marker: lit pixels in the top-left 6% corner region.
	bbox := func(x0, y0, x1, y1 int) (float64, float64, float64, float64) {
		minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if b.At(x, y) {
					minX = math.Min(minX, float64(x))
					maxX = math.Max(maxX, float64(x+1))
					minY = math.Min(minY, float64(y))
					maxY = math.Max(maxY, float64(y+1))
				}
			}
		}
		return minX, minY, maxX, maxY
	}
	s := dpi / 25.4
	r := int(10 * s)
	ax0, ay0, _, _ := bbox(0, 0, r, r)
	_, _, bx1, by1 := bbox(b.W-r, b.H-r, b.W, b.H)
	// ax0 is world x=-4, ay0 (top) is world y=4; bx1 is x2+4, by1 is y2-4.
	sx := ((x2 + 4) - (-4)) / (bx1 - ax0)
	sy := ((y2 - 4) - 4) / (by1 - ay0)
	return pxMap{sx: sx, sy: sy, ox: -4 - ax0*sx, oy: 4 - ay0*sy}
}

func measure(dir string) {
	objs := objects()
	imgs := map[int]*imgdiff.Bitmap{}
	maps := map[int]pxMap{}
	for _, l := range exportLayers {
		b, err := imgdiff.Load(filepath.Join(dir, fmt.Sprintf("L%d.png", l)))
		if err != nil {
			fmt.Println(err)
			return
		}
		// Schematic exports are black on white; make objects the lit pixels.
		if b.Lit() > len(b.Px)/2 {
			for i := range b.Px {
				b.Px[i] = !b.Px[i]
			}
		}
		imgs[l] = b
		maps[l] = findMarkers(b, len(objs))
	}
	f, err := eagle.ReadFile(filepath.Join(dir, "calib.sch"))
	if err != nil {
		fmt.Println(err)
		return
	}
	sc := scene.Schematic(f.Eagle, 0)
	fmt.Printf("%-18s %-5s %-40s %-40s\n", "object", "layer", "eagle bbox (mm, cell-relative)", "beagle bbox")
	for i, o := range objs {
		ox, oy := cellOrigin(i)
		cell := geom.Rect{Min: geom.Pt{X: ox, Y: oy - cellH}, Max: geom.Pt{X: ox + cellW, Y: oy}}
		for _, l := range exportLayers {
			b, m := imgs[l], maps[l]
			// Eagle extent inside the cell (shrunk by 0.5 mm to avoid neighbors).
			x0, y0 := m.px(geom.Pt{X: cell.Min.X + 0.5, Y: cell.Max.Y - 0.5})
			x1, y1 := m.px(geom.Pt{X: cell.Max.X - 0.5, Y: cell.Min.Y + 0.5})
			e := geom.EmptyRect()
			for y := int(y0); y < int(y1); y++ {
				for x := int(x0); x < int(x1); x++ {
					if b.At(x, y) {
						e = e.Extend(m.mm(float64(x), float64(y)))
						e = e.Extend(m.mm(float64(x+1), float64(y+1)))
					}
				}
			}
			bg := geom.EmptyRect()
			for _, it := range sc.Items {
				if it.Layer != l {
					continue
				}
				bb := it.Shape.Bounds()
				if cell.Contains(bb.Center()) {
					bg = bg.Union(bb)
				}
			}
			if e.Empty() && bg.Empty() {
				continue
			}
			fmt.Printf("%-18s %-5d %-40s %-40s\n", o.name, l, rel(e, ox, oy), rel(bg, ox, oy))
		}
	}
}

func rel(r geom.Rect, ox, oy float64) string {
	if r.Empty() {
		return "-"
	}
	return fmt.Sprintf("x %.2f..%.2f y %.2f..%.2f", r.Min.X-ox, r.Max.X-ox, r.Min.Y-oy, r.Max.Y-oy)
}

func main() {
	const usage = "usage: calib gen|run|measure|compare|runs -dir D"
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	dir := fs.String("dir", ".", "work directory")
	fs.Parse(os.Args[2:])
	os.MkdirAll(*dir, 0o755)
	switch os.Args[1] {
	case "gen":
		gen(*dir)
	case "run":
		run(*dir)
	case "measure":
		measure(*dir)
	case "compare":
		compare(*dir)
	case "runs":
		runs(*dir)
	default:
		fmt.Fprintf(os.Stderr, "calib: unknown command %q\n%s\n", os.Args[1], usage)
		os.Exit(2)
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// compare writes, for every object, its cell from Eagle's export (left)
// and Beagle's rendering (right) side by side into dir/cmp.
func compare(dir string) {
	objs := objects()
	f, err := eagle.ReadFile(filepath.Join(dir, "calib.sch"))
	if err != nil {
		fmt.Println(err)
		return
	}
	sc := scene.Schematic(f.Eagle, 0)
	os.MkdirAll(filepath.Join(dir, "cmp"), 0o755)
	for _, l := range exportLayers {
		b, err := imgdiff.Load(filepath.Join(dir, fmt.Sprintf("L%d.png", l)))
		if err != nil {
			fmt.Println(err)
			return
		}
		if b.Lit() > len(b.Px)/2 {
			for i := range b.Px {
				b.Px[i] = !b.Px[i]
			}
		}
		m := findMarkers(b, len(objs))
		for i, o := range objs {
			if o.layer != l && !(l == 95 && strings.HasPrefix(o.name, "pin-")) {
				continue
			}
			ox, oy := cellOrigin(i)
			cell := geom.Rect{Min: geom.Pt{X: ox, Y: oy - cellH}, Max: geom.Pt{X: ox + cellW, Y: oy}}
			s := dpi / 25.4
			w, h := int(cellW*s), int(cellH*s)
			out := image.NewRGBA(image.Rect(0, 0, 2*w+4, h))
			draw.Draw(out, out.Bounds(), image.NewUniform(color.RGBA{60, 60, 60, 255}), image.Point{}, draw.Src)
			x0, y0 := m.px(geom.Pt{X: cell.Min.X, Y: cell.Max.Y})
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					c := color.RGBA{0, 0, 0, 255}
					if b.At(int(x0)+x, int(y0)+y) {
						c = color.RGBA{255, 255, 255, 255}
					}
					out.Set(x, y, c)
				}
			}
			mask := raster.Mask(sc, raster.View{Area: cell, DPI: dpi}, func(it *scene.Item) bool { return it.Layer == l })
			for y := 0; y < h && y < mask.Bounds().Dy(); y++ {
				for x := 0; x < w && x < mask.Bounds().Dx(); x++ {
					a := mask.AlphaAt(x, y).A
					out.Set(w+4+x, y, color.RGBA{a, a, a, 255})
				}
			}
			p := filepath.Join(dir, "cmp", fmt.Sprintf("%s-L%d.png", o.name, l))
			if fh, err := os.Create(p); err == nil {
				png.Encode(fh, out)
				fh.Close()
			}
		}
	}
	fmt.Println("wrote", filepath.Join(dir, "cmp"))
}

// runs prints the lit/dark run lengths (mm) along the centerline of the
// dashed-wire objects in Eagle's export.
func runs(dir string) {
	objs := objects()
	b, err := imgdiff.Load(filepath.Join(dir, "L94.png"))
	if err != nil {
		fmt.Println(err)
		return
	}
	if b.Lit() > len(b.Px)/2 {
		for i := range b.Px {
			b.Px[i] = !b.Px[i]
		}
	}
	m := findMarkers(b, len(objs))
	for i, o := range objs {
		if !strings.HasPrefix(o.name, "wire-") {
			continue
		}
		ox, oy := cellOrigin(i)
		px0, py := m.px(geom.Pt{X: ox + 1, Y: oy - 20})
		px1, _ := m.px(geom.Pt{X: ox + 59, Y: oy - 20})
		var out []string
		cur, n := false, 0
		for x := int(px0); x <= int(px1); x++ {
			v := b.At(x, int(py)) || b.At(x, int(py)-1) || b.At(x, int(py)+1)
			if v != cur {
				tag := "off"
				if cur {
					tag = "ON"
				}
				out = append(out, fmt.Sprintf("%s %.2f", tag, float64(n)*m.sx))
				cur, n = v, 0
			}
			n++
		}
		fmt.Println(o.name, strings.Join(out, ", "))
	}
}
