package layers

import (
	"image/color"
	"reflect"
	"testing"

	"beagle/internal/eagle"
)

// Beagle's new-drawing templates carry the standard layer table: the same
// numbers, names, colors, fills and visibility (the templates' inner
// layers are hidden until a stackup uses them).
func TestStandardMatchesTemplates(t *testing.T) {
	std := map[int]Info{}
	for _, l := range Standard() {
		std[l.Number] = l
	}
	if len(std) != len(Standard()) {
		t.Fatal("duplicate layer numbers")
	}
	for _, tpl := range []string{"../editor/templates/new.brd", "../editor/templates/new.sch"} {
		f, err := eagle.ReadFile(tpl)
		if err != nil {
			t.Skip(err)
		}
		got := FromDrawing(f.Drawing)
		if len(got) == 0 {
			t.Fatalf("%s: no layers", tpl)
		}
		for _, l := range got {
			s, ok := std[l.Number]
			if !ok {
				t.Errorf("%s: layer %d %s not standard", tpl, l.Number, l.Name)
				continue
			}
			if l.Name != s.Name || l.Color != s.Color || l.Fill != s.Fill {
				t.Errorf("%s: layer %d is %+v, standard %+v", tpl, l.Number, l, s)
			}
			if l.Visible != s.Visible && !(l.Number >= 2 && l.Number <= 15) {
				t.Errorf("%s: layer %d visible %v, standard %v", tpl, l.Number, l.Visible, s.Visible)
			}
		}
	}
	if !reflect.DeepEqual(FromDrawing(nil), Standard()) || !reflect.DeepEqual(FromDrawing(&eagle.Drawing{}), Standard()) {
		t.Error("no layer table: the standard one")
	}
}

func TestDrawOrders(t *testing.T) {
	pos := func(order []int) map[int]int {
		m := map[int]int{}
		for i, n := range order {
			m[n] = i
		}
		return m
	}
	all := []int{1000, 1, 2, 15, 16, 17, 18, 19, 20, 21, 22, 51, 52}
	f := pos(FlippedBoardDrawOrder(all))
	// Seen from below: Top first, Bottom over the inner layers, pads and
	// vias over Bottom, the airwires last.
	if !(f[1000] < f[1] && f[1] < f[2] && f[2] < f[15] && f[15] < f[16] && f[16] < f[18] && f[18] < f[17] &&
		f[17] < f[20] && f[20] < f[19]) {
		t.Errorf("flipped order %v", FlippedBoardDrawOrder(all))
	}
	if !(f[21] < f[16] && f[16] < f[22]) {
		t.Errorf("flipped: top documentation under Bottom, bottom documentation over it: %v", FlippedBoardDrawOrder(all))
	}
	b := pos(BoardDrawOrder(all))
	if !(b[1000] < b[16] && b[16] < b[15] && b[15] < b[2] && b[2] < b[22] && b[22] < b[1] && b[19] == len(all)-1) {
		t.Errorf("board order %v", BoardDrawOrder(all))
	}
	s := pos(SchematicDrawOrder([]int{91, 92, 93, 94, 95, 97}))
	if !(s[94] < s[95] && s[95] < s[91] && s[91] < s[92] && s[92] < s[93]) {
		t.Errorf("schematic order %v", SchematicDrawOrder([]int{91, 92, 93, 94, 95, 97}))
	}
}

func TestPalettes(t *testing.T) {
	d := DarkPalette()
	if d.Background != (color.RGBA{0, 0, 0, 255}) || d.Colors[4] != (color.RGBA{170, 0, 0, 255}) {
		t.Errorf("dark: background %v red %v", d.Background, d.Colors[4])
	}
	if d.Colors[20] == (color.RGBA{}) || d.Colors[20] == d.Colors[21] {
		t.Error("generated colors beyond 16")
	}
	l := LightPalette()
	if l.Background != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("light background %v", l.Background)
	}
	c := ColoredPalette()
	if c.Colors[0] != c.Background || c.Background == l.Background {
		t.Errorf("colored background %v", c.Background)
	}
	for bg, want := range map[string]*Palette{"black": d, "white": l, "colored": c, "": d} {
		if got := PaletteFor(bg); got.Background != want.Background {
			t.Errorf("PaletteFor(%q): %v", bg, got.Background)
		}
	}
	// Eagle's screen palettes: the background is the first color, opaque;
	// the three differ.
	seen := map[color.RGBA]bool{}
	for _, bg := range []string{"black", "white", "colored"} {
		p := ScreenPalette(bg)
		if p.Background.A != 255 || p.Background.R != p.Colors[0].R {
			t.Errorf("%s: background %v, color 0 %v", bg, p.Background, p.Colors[0])
		}
		seen[p.Background] = true
	}
	if len(seen) != 3 {
		t.Error("the screen palettes share a background")
	}
	if itoa(7) != "7" || itoa(15) != "15" {
		t.Error("itoa")
	}
}
