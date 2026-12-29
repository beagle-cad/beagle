package autoroute

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
)

// TestProbe reports the router's view of a point (BEAGLE_PROBE=board.brd,
// BEAGLE_PROBE_AT=x,y,layer): zone owners for a class-0 track and via.
func TestProbe(t *testing.T) {
	path := os.Getenv("BEAGLE_PROBE")
	if path == "" {
		t.Skip("BEAGLE_PROBE not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v [3]float64
	for i, s := range strings.Split(os.Getenv("BEAGLE_PROBE_AT"), ",") {
		v[i], _ = strconv.ParseFloat(s, 64)
	}
	if os.Getenv("BEAGLE_PROBE_RIPUP") != "" {
		ripupAll(f)
	}
	b := f.Drawing.Board
	r := &router{file: f, board: b, rules: rules.FromEagle(b.Designrules), params: FromBoard(b).WithDefaults(), strat: DefaultStrategy()}
	r.setup()
	li, ok := r.layerIdx[int(v[2])]
	if !ok {
		t.Fatalf("layer %v not routed (layers %v)", v[2], r.layers)
	}
	cell := r.g.nearest(geom.Pt{X: v[0], Y: v[1]})
	t.Logf("cell %d at %v (grid %.4f)", cell, r.g.pt(cell), r.g.step)
	for _, c := range r.classes {
		t.Logf("class %d: track zone cnt %d owner %d; via zone cnt %d owner %d", c.number,
			c.fixed[li].cnt[cell], c.fixed[li].sig[cell], c.vfixed.cnt[cell], c.vfixed.sig[cell])
	}
	for _, it := range r.scene.Items {
		if it.Layer >= 41 && it.Layer <= 43 && it.Shape.Bounds().Inflate(1).Contains(r.g.pt(cell)) {
			t.Logf("restrict item layer %d %T bounds %v", it.Layer, it.Ref, it.Shape.Bounds())
		}
		if (it.Layer == int(v[2]) || it.Layer == 17 || it.Layer == 20) && it.Shape.Bounds().Inflate(1.5).Contains(r.g.pt(cell)) {
			c0 := r.classes[0]
			for _, c := range r.classes {
				if fmt.Sprint(c.number) == os.Getenv("BEAGLE_PROBE_CLASS") || os.Getenv("BEAGLE_PROBE_CLASS") == "" && c.number == 0 {
					c0 = c
				}
			}
			kind := "wire"
			if _, ok := it.Ref.(*eagle.Pad); ok {
				kind = "pad"
			}
			onum := 0
			zone := grow(it.Shape, r.gap(c0, "wire", kind, onum)+c0.width/2)
			in := false
			r.g.raster(zone, func(i int) {
				if i == cell {
					in = true
				}
			})
			t.Logf("item layer %d %T kind %v owner %T bounds %v: class-0 zone covers the cell %v (gap %.3f width %.3f)",
				it.Layer, it.Ref, it.Kind, it.Owner, it.Shape.Bounds(), in, r.gap(c0, "wire", kind, 0), c0.width)
		}
	}
}
