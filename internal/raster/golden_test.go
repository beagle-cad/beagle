package raster

import (
	"beagle/internal/testfix"
	"image"
	"image/color"
	"image/draw"
	"os"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/imgdiff"
	"beagle/internal/pour"
	"beagle/internal/scene"
)

// renderLayers renders a board's layers the way Eagle's EXPORT IMAGE ...
// MONOCHROME does: framed to the whole drawing, objects white, drill
// holes black.
func renderLayers(sc *scene.Scene, layers map[int]bool, dpi float64) *imgdiff.Bitmap {
	keep := func(it *scene.Item) bool {
		if !layers[it.Layer] || it.Kind == scene.Drill {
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
	holes := func(it *scene.Item) bool { return it.Kind == scene.Drill && layers[it.Layer] }
	ext := geom.EmptyRect()
	for i := range sc.Items {
		ext = ext.Union(sc.Items[i].Shape.Bounds())
	}
	v := View{Area: ext, DPI: dpi}
	w, h := v.Size()
	img := image.NewGray(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
	Composite(img, Mask(sc, v, keep), color.White)
	Composite(img, Mask(sc, v, holes), color.Black)
	return imgdiff.FromImage(img)
}

// TestBoardMatchesEagle compares Beagle's rendering of the sample board's
// copper layers with Eagle's own exports (testdata/golden/sample).
func TestBoardMatchesEagle(t *testing.T) {
	if testfix.Synth() {
		// Eagle's images of the synthetic pair (tools/goldens.sh synth)
		// show what these renderings leave out: an unpoured polygon as a
		// dotted outline, signal names in pads and vias, the outline at
		// the image's edge.
		t.Skip("Eagle's synthetic-pair images: polygon outlines and pad signal names not rendered here")
	}
	f, err := eagle.ReadFile(testfix.Path("../../sample/{base}.brd"))
	if err != nil {
		t.Skip("sample board not present")
	}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	cases := []struct {
		name   string
		layers []int
		limit  float64
		tol    int
	}{
		{"top", []int{1, 17, 18}, 0.005, 1},
		{"bottom", []int{16, 17, 18}, 0.005, 1},
		// The outline and the non-plated holes' outlines (a connector's
		// 1.2 mm holes among them). Eagle draws these width-0 lines two
		// pixels wide, Beagle one.
		{"dimension", []int{20}, 0.01, 2},
	}
	for _, c := range cases {
		golden := pairGolden("{base}." + c.name + ".png")
		if _, err := os.Stat(golden); err != nil {
			t.Logf("no golden %s", golden)
			continue
		}
		want, err := imgdiff.Load(golden)
		if err != nil {
			t.Fatal(err)
		}
		ls := map[int]bool{}
		for _, l := range c.layers {
			ls[l] = true
		}
		got := renderLayers(sc, ls, 300)
		r := imgdiff.Compare(want, got, 40, c.tol)
		t.Logf("%s: offset (%d,%d), %.3f%% of %d lit pixels differ", c.name, r.DX, r.DY, 100*r.Fraction, r.Lit)
		if r.Fraction > c.limit {
			t.Errorf("%s: %.3f%% mismatch exceeds %.3f%%", c.name, 100*r.Fraction, 100*c.limit)
		}
	}
}

// pairGolden is Eagle's image of the pair, named with "{base}".
func pairGolden(name string) string {
	dir := "../../testdata/golden/sample/"
	if testfix.Synth() {
		dir = "../../testdata/golden/synth/"
	}
	return testfix.Data(dir + testfix.Name(name))
}

// compareGolden renders layers of a scene and compares with an Eagle export.
func compareGolden(t *testing.T, sc *scene.Scene, golden string, layers []int, limit float64, tol int) {
	t.Helper()
	if _, err := os.Stat(golden); err != nil {
		t.Logf("no golden %s", golden)
		return
	}
	want, err := imgdiff.Load(golden)
	if err != nil {
		t.Fatal(err)
	}
	imgdiff.Normalize(want)
	ls := map[int]bool{}
	for _, l := range layers {
		ls[l] = true
	}
	got := renderLayers(sc, ls, 300)
	r := imgdiff.Compare(want, got, 6, tol)
	t.Logf("%s: offset (%d,%d), %.3f%% of %d lit pixels differ", golden, r.DX, r.DY, 100*r.Fraction, r.Lit)
	if r.Fraction > limit {
		t.Errorf("%s: %.3f%% mismatch exceeds %.3f%%", golden, 100*r.Fraction, 100*limit)
	}
}

// TestSchematicMatchesEagle compares the sample schematic layer by layer.
// Layer 97 (dashed sheet border) is excluded: Eagle's dash phase depends on
// export resolution. Text differs from Eagle's by glyph hinting, hence the
// two-pixel tolerance.
func TestSchematicMatchesEagle(t *testing.T) {
	if testfix.Synth() {
		// Eagle's images of the synthetic pair (tools/goldens.sh synth)
		// show what these renderings leave out: an unpoured polygon as a
		// dotted outline, signal names in pads and vias, the outline at
		// the image's edge.
		t.Skip("Eagle's synthetic-pair images: polygon outlines and pad signal names not rendered here")
	}
	f, err := eagle.ReadFile(testfix.Path("../../sample/{base}.sch"))
	if err != nil {
		t.Skip("sample schematic not present")
	}
	sc := scene.Schematic(f.Eagle, 0)
	for _, c := range []struct {
		layer int
		limit float64
	}{{91, 0.04}, {94, 0.005}, {95, 0.045}, {96, 0.015}} {
		compareGolden(t, sc, pairGolden("{base}.sch."+itoa(c.layer)+".png"), []int{c.layer}, c.limit, 2)
	}
}

// TestPourMatchesEagle compares poured copper of example boards with
// Eagle's RATSNEST results. The goldens come from Autodesk example files
// and are generated locally (not committed).
func TestPourMatchesEagle(t *testing.T) {
	dir := testfix.Data("../../testdata/golden/autodesk/pour") + "/"
	if _, err := os.Stat(dir); err != nil {
		t.Skip("pour goldens not present")
	}
	for _, c := range []struct {
		name       string
		top, bottm float64
	}{
		{"Base-Shield-v2", 0.01, 0.01},
		{"Arduino_MEGA2560_ref", 0.04, 0.01},
		{"Seeeduino-v4.2", 0.07, 0.01}, // top has large vector-font texts
	} {
		f, err := eagle.ReadFile(dir + c.name + ".brd")
		if err != nil {
			t.Fatal(err)
		}
		sc := scene.Board(f.Eagle, scene.BoardOptions{})
		pour.Apply(sc, f.Drawing.Board, pour.Board(f.Drawing.Board, sc, nil))
		compareGolden(t, sc, dir+c.name+".L1.png", []int{1}, c.top, 1)
		compareGolden(t, sc, dir+c.name+".L16.png", []int{16}, c.bottm, 1)
	}
}

func itoa(n int) string {
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
