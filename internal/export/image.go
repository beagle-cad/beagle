package export

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"path/filepath"
	"strings"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/layers"
	"beagle/internal/raster"
	"beagle/internal/scene"
)

// ImageOptions are EXPORT IMAGE's parameters.
type ImageOptions struct {
	DPI        float64
	Monochrome bool      // black and white
	Area       geom.Rect // the part of the drawing shown (WINDOW); zero: all of it
}

// Image renders a drawing's scene as EXPORT IMAGE does: the visible layers
// in their colors on the editor's background (black for boards and
// packages, white for schematics and symbols), drill holes in the
// background color. Monochrome images show everything in white on black
// for boards, black on white for schematics.
func Image(sc *scene.Scene, d *eagle.Drawing, board bool, opt ImageOptions) image.Image {
	pal := layers.LightPalette()
	if board {
		pal = layers.DarkPalette()
	}
	visible := map[int]bool{}
	col := map[int]color.RGBA{}
	var present []int
	for _, l := range layers.FromDrawing(d) {
		if l.Visible {
			visible[l.Number] = true
			col[l.Number] = pal.Color(l.Color)
			present = append(present, l.Number)
		}
	}
	area := opt.Area
	if area == (geom.Rect{}) {
		area = geom.EmptyRect()
		for i := range sc.Items {
			area = area.Union(sc.Items[i].Shape.Bounds())
		}
	}
	dpi := opt.DPI
	if dpi <= 0 {
		dpi = 300
	}
	v := raster.View{Area: area, DPI: dpi}
	w, h := v.Size()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg, fg := pal.Background, pal.Background
	if opt.Monochrome {
		bg, fg = colorOf(255), colorOf(0)
		if board {
			bg, fg = fg, bg
		}
	}
	draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	order := layers.SchematicDrawOrder(present)
	if board {
		order = layers.BoardDrawOrder(present)
	}
	for _, n := range order {
		c := col[n]
		if opt.Monochrome {
			c = fg
		}
		on := func(it *scene.Item) bool { return it.Layer == n && it.Kind != scene.Drill && it.Kind != scene.Label }
		raster.Composite(img, raster.Mask(sc, v, on), c)
	}
	holes := func(it *scene.Item) bool { return it.Kind == scene.Drill && visible[it.Layer] }
	raster.Composite(img, raster.Mask(sc, v, holes), bg)
	return img
}

func colorOf(g uint8) color.RGBA { return color.RGBA{g, g, g, 255} }

// ImageFormats are the file extensions EXPORT IMAGE writes.
var ImageFormats = []string{".bmp", ".png", ".pbm", ".pgm", ".ppm", ".tif", ".xbm", ".xpm"}

// EncodeImage writes an image in the format its file name's extension
// names.
func EncodeImage(w io.Writer, name string, img image.Image) error {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return png.Encode(w, img)
	case ".bmp":
		return bmp.Encode(w, img)
	case ".tif", ".tiff":
		return tiff.Encode(w, img, &tiff.Options{Compression: tiff.Deflate})
	case ".pbm", ".pgm", ".ppm":
		return netpbm(w, strings.ToLower(filepath.Ext(name)), img)
	case ".xbm":
		return xbm(w, name, img)
	case ".xpm":
		return xpm(w, name, img)
	}
	return errors.New("unknown image format " + filepath.Ext(name) + " (use " + strings.Join(ImageFormats, ", ") + ")")
}

// netpbm writes binary PBM (black where the pixel is dark), PGM or PPM.
func netpbm(w io.Writer, ext string, img image.Image) error {
	b := img.Bounds()
	bw := bufio.NewWriter(w)
	magic := map[string]string{".pbm": "P4", ".pgm": "P5", ".ppm": "P6"}[ext]
	fmt.Fprintf(bw, "%s\n%d %d\n", magic, b.Dx(), b.Dy())
	if ext != ".pbm" {
		fmt.Fprint(bw, "255\n")
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		var bits, n byte
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			g := color.GrayModel.Convert(c).(color.Gray).Y
			switch ext {
			case ".pbm":
				bits <<= 1
				if g < 128 {
					bits |= 1
				}
				if n++; n == 8 {
					bw.WriteByte(bits)
					bits, n = 0, 0
				}
			case ".pgm":
				bw.WriteByte(g)
			default:
				bw.Write([]byte{c.R, c.G, c.B})
			}
		}
		if n > 0 {
			bw.WriteByte(bits << (8 - n))
		}
	}
	return bw.Flush()
}

// xbm writes an X bitmap (set bits where the pixel is dark).
func xbm(w io.Writer, name string, img image.Image) error {
	id := cIdent(name)
	b := img.Bounds()
	bw := bufio.NewWriter(w)
	fmt.Fprintf(bw, "#define %s_width %d\n#define %s_height %d\nstatic unsigned char %s_bits[] = {\n", id, b.Dx(), id, b.Dy(), id)
	count := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x0 := b.Min.X; x0 < b.Max.X; x0 += 8 {
			var v byte
			for i := 0; i < 8 && x0+i < b.Max.X; i++ {
				if color.GrayModel.Convert(img.At(x0+i, y)).(color.Gray).Y < 128 {
					v |= 1 << i
				}
			}
			if count > 0 {
				bw.WriteString(",")
				if count%12 == 0 {
					bw.WriteString("\n")
				}
			}
			fmt.Fprintf(bw, " 0x%02x", v)
			count++
		}
	}
	bw.WriteString("\n};\n")
	return bw.Flush()
}

// xpm writes an X pixmap, with as many characters per pixel as its colors
// need.
func xpm(w io.Writer, name string, img image.Image) error {
	b := img.Bounds()
	index := map[color.RGBA]int{}
	var colors []color.RGBA
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if _, ok := index[c]; !ok {
				index[c] = len(colors)
				colors = append(colors, c)
			}
		}
	}
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	cpp := 1
	for n := len(chars); n < len(colors); n *= len(chars) {
		cpp++
	}
	code := func(i int) string {
		s := make([]byte, cpp)
		for k := cpp - 1; k >= 0; k-- {
			s[k] = chars[i%len(chars)]
			i /= len(chars)
		}
		return string(s)
	}
	bw := bufio.NewWriter(w)
	fmt.Fprintf(bw, "/* XPM */\nstatic char *%s[] = {\n\"%d %d %d %d\",\n", cIdent(name), b.Dx(), b.Dy(), len(colors), cpp)
	for i, c := range colors {
		fmt.Fprintf(bw, "\"%s c #%02X%02X%02X\",\n", code(i), c.R, c.G, c.B)
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		bw.WriteString("\"")
		for x := b.Min.X; x < b.Max.X; x++ {
			bw.WriteString(code(index[color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)]))
		}
		if y < b.Max.Y-1 {
			bw.WriteString("\",\n")
		} else {
			bw.WriteString("\"\n")
		}
	}
	bw.WriteString("};\n")
	return bw.Flush()
}

// cIdent makes a C identifier of a file's base name.
func cIdent(name string) string {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	var b strings.Builder
	for i, r := range base {
		ok := r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9'
		if !ok {
			r = '_'
		}
		b.WriteRune(r)
	}
	return b.String()
}
