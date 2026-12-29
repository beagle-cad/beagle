// Package layers holds Eagle's standard layer numbering and Beagle's
// color palette.
//
// Layer numbers and names are part of the file format. Colors in files are
// palette indices; indices 0..15 follow the classic 16-color VGA palette
// that these indices traditionally denote, and higher indices (user
// palette entries in Eagle) get generated colors.
package layers

import (
	"image/color"
	"sort"

	"beagle/internal/eagle"
)

// Info describes a layer.
type Info struct {
	Number  int
	Name    string
	Color   int // palette index
	Fill    int // fill pattern 1..16 (1 = solid)
	Visible bool
	Active  bool
}

// Standard returns the standard layer set for a new board or schematic.
// The values are the ones Eagle files carry for these layers.
func Standard() []Info {
	l := []Info{
		{1, "Top", 4, 1, true, true},
		{16, "Bottom", 1, 1, true, true},
		{17, "Pads", 2, 1, true, true},
		{18, "Vias", 2, 1, true, true},
		{19, "Unrouted", 6, 1, true, true},
		{20, "Dimension", 24, 1, true, true},
		{21, "tPlace", 7, 1, true, true},
		{22, "bPlace", 7, 1, true, true},
		{23, "tOrigins", 15, 1, true, true},
		{24, "bOrigins", 15, 1, true, true},
		{25, "tNames", 7, 1, true, true},
		{26, "bNames", 7, 1, true, true},
		{27, "tValues", 7, 1, true, true},
		{28, "bValues", 7, 1, true, true},
		{29, "tStop", 7, 3, false, true},
		{30, "bStop", 7, 6, false, true},
		{31, "tCream", 7, 4, false, true},
		{32, "bCream", 7, 5, false, true},
		{33, "tFinish", 6, 3, false, true},
		{34, "bFinish", 6, 6, false, true},
		{35, "tGlue", 7, 4, false, true},
		{36, "bGlue", 7, 5, false, true},
		{37, "tTest", 7, 1, false, true},
		{38, "bTest", 7, 1, false, true},
		{39, "tKeepout", 4, 11, true, true},
		{40, "bKeepout", 1, 11, true, true},
		{41, "tRestrict", 4, 10, true, true},
		{42, "bRestrict", 1, 10, true, true},
		{43, "vRestrict", 2, 10, true, true},
		{44, "Drills", 7, 1, false, true},
		{45, "Holes", 7, 1, false, true},
		{46, "Milling", 3, 1, false, true},
		{47, "Measures", 7, 1, false, true},
		{48, "Document", 7, 1, true, true},
		{49, "Reference", 7, 1, true, true},
		{51, "tDocu", 7, 1, true, true},
		{52, "bDocu", 7, 1, true, true},
		{88, "SimResults", 9, 1, true, true},
		{89, "SimProbes", 9, 1, true, true},
		{90, "Modules", 5, 1, true, true},
		{91, "Nets", 2, 1, true, true},
		{92, "Busses", 1, 1, true, true},
		{93, "Pins", 2, 1, false, true},
		{94, "Symbols", 4, 1, true, true},
		{95, "Names", 7, 1, true, true},
		{96, "Values", 7, 1, true, true},
		{97, "Info", 7, 1, true, true},
		{98, "Guide", 6, 1, true, true},
	}
	// The inner layers' colors as Eagle 9 writes them (each its own).
	inner := map[int]int{2: 16, 3: 17, 4: 18, 5: 19, 6: 25, 7: 26, 8: 27, 9: 28, 10: 29, 11: 30, 12: 20, 13: 21, 14: 22, 15: 23}
	for n := 2; n <= 15; n++ {
		l = append(l, Info{n, "Route" + itoa(n), inner[n], 1, true, true})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Number < l[j].Number })
	return l
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// FromDrawing reads the layer table of a drawing.
func FromDrawing(d *eagle.Drawing) []Info {
	if d == nil || d.Layers == nil {
		return Standard()
	}
	var out []Info
	for _, l := range d.Layers.Layers {
		out = append(out, Info{l.Number, l.Name, l.Color, l.Fill, l.Visible, l.Active})
	}
	return out
}

// vga is the classic 16-color palette.
var vga = [16]color.RGBA{
	{0, 0, 0, 255}, {0, 0, 170, 255}, {0, 170, 0, 255}, {0, 170, 170, 255},
	{170, 0, 0, 255}, {170, 0, 170, 255}, {170, 85, 0, 255}, {170, 170, 170, 255},
	{85, 85, 85, 255}, {85, 85, 255, 255}, {85, 255, 85, 255}, {85, 255, 255, 255},
	{255, 85, 85, 255}, {255, 85, 255, 255}, {255, 255, 85, 255}, {255, 255, 255, 255},
}

// Palette maps color indices to RGB for one background (Eagle keeps
// separate palettes for black-, white- and colored-background views).
type Palette struct {
	Background color.RGBA
	Colors     [128]color.RGBA
}

// DarkPalette is used for boards (black background).
func DarkPalette() *Palette {
	p := &Palette{Background: color.RGBA{0, 0, 0, 255}}
	copy(p.Colors[:16], vga[:])
	// On black, index 0 stands for the background; use it as such.
	for i := 16; i < 64; i++ {
		p.Colors[i] = generated(i, false)
	}
	return p
}

// LightPalette is used for schematics (white background). Index 0 and the
// light colors are darkened so they remain visible on white.
func LightPalette() *Palette {
	p := &Palette{Background: color.RGBA{255, 255, 255, 255}}
	copy(p.Colors[:16], vga[:])
	p.Colors[0] = color.RGBA{255, 255, 255, 255}
	p.Colors[7] = color.RGBA{96, 96, 96, 255}
	p.Colors[15] = color.RGBA{0, 0, 0, 255}
	p.Colors[14] = color.RGBA{170, 150, 0, 255}
	for i := 16; i < 64; i++ {
		p.Colors[i] = generated(i, true)
	}
	return p
}

// generated gives the palette slots above 15 Beagle's colors. As in Eagle's
// palette scheme, slots come in groups of eight "normal" colors followed
// by their eight brighter "highlight" variants; the first color of each
// group is a gray. light is true for the white-background palette.
func generated(i int, light bool) color.RGBA {
	hues := [8]float64{0, 210, 120, 180, 0, 300, 35, 55}
	k := i % 8
	highlight := (i/8)%2 == 1
	sat := 0.6
	if k == 0 {
		sat = 0
	}
	shift := float64((i-16)/16) * 12 // later groups differ slightly in hue
	var l float64
	switch {
	case light && highlight:
		l = 0.5
	case light:
		l = 0.32
	case highlight:
		l = 0.78
	default:
		l = 0.5
	}
	return hsl((hues[k]+shift)/360, sat, l)
}

func hsl(h, s, l float64) color.RGBA {
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	f := func(t float64) uint8 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		var v float64
		switch {
		case t < 1.0/6:
			v = p + (q-p)*6*t
		case t < 0.5:
			v = q
		case t < 2.0/3:
			v = p + (q-p)*(2.0/3-t)*6
		default:
			v = p
		}
		return uint8(v*255 + 0.5)
	}
	return color.RGBA{f(h + 1.0/3), f(h), f(h - 1.0/3), 255}
}

// Color returns the color for a palette index.
func (p *Palette) Color(i int) color.RGBA {
	if i < 0 || i >= len(p.Colors) {
		return p.Colors[7]
	}
	return p.Colors[i]
}

// BoardDrawOrder returns layer numbers in the order they are painted in the
// board editor: bottom side first, then inner layers, then top side, so
// that the top is visible above the bottom.
func BoardDrawOrder(present []int) []int {
	rank := func(n int) int {
		switch {
		case n == 1000:
			return -1 // the board area, under everything
		case n == 16:
			return 0
		case n >= 2 && n <= 15:
			return 100 - n
		case n%2 == 0 && n >= 22 && n <= 52:
			return 200 + n // bottom-side documentation layers
		case n == 1:
			return 300
		case n == 18:
			return 320
		case n == 17:
			return 330
		case n == 19:
			return 900 // airwires on top of everything
		case n == 20:
			return 850
		default:
			return 400 + n
		}
	}
	out := append([]int(nil), present...)
	sort.Slice(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out
}

// FlippedBoardDrawOrder is BoardDrawOrder seen from below (View > Flip
// Board): Top first, the inner layers from 2, Top's documentation, then
// Bottom, the pads and vias, Bottom's documentation, the dimension and
// the airwires (as Eagle 9.6.1).
func FlippedBoardDrawOrder(present []int) []int {
	rank := func(n int) int {
		switch {
		case n == 1000:
			return -1
		case n == 1:
			return 0
		case n >= 2 && n <= 15:
			return n
		case n%2 == 0 && n >= 22 && n <= 52:
			return 400 + n
		case n == 16:
			return 300
		case n == 18:
			return 320
		case n == 17:
			return 330
		case n == 19:
			return 900
		case n == 20:
			return 850
		default:
			return 200 + n
		}
	}
	out := append([]int(nil), present...)
	sort.Slice(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out
}

// SchematicDrawOrder paints symbols and texts first and nets, busses and
// pin markers on top.
func SchematicDrawOrder(present []int) []int {
	rank := func(n int) int {
		switch n {
		case 91:
			return 900
		case 92:
			return 910
		case 93:
			return 920
		case 94:
			return 100
		}
		return 200 + n
	}
	out := append([]int(nil), present...)
	sort.Slice(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out
}

// ColoredPalette is for a colored background: Beagle's light gray-blue,
// with the white-background colors.
func ColoredPalette() *Palette {
	p := LightPalette()
	p.Background = color.RGBA{214, 220, 228, 255}
	p.Colors[0] = p.Background
	return p
}

// PaletteFor returns the palette for a background setting ("black",
// "white" or "colored").
func PaletteFor(background string) *Palette {
	switch background {
	case "white":
		return LightPalette()
	case "colored":
		return ColoredPalette()
	}
	return DarkPalette()
}

// ScreenPalette returns Eagle's default editor colors for a background
// ("black", "white" or "colored"), with Eagle's per-color alpha.
func ScreenPalette(background string) *Palette {
	k := 0
	switch background {
	case "white":
		k = 1
	case "colored":
		k = 2
	}
	p := &Palette{}
	for i, c := range eaglePalettes[k] {
		p.Colors[i] = color.RGBA{c.R, c.G, c.B, c.A}
	}
	b := eaglePalettes[k][0]
	p.Background = color.RGBA{b.R, b.G, b.B, 255}
	return p
}
