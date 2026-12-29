package autoroute

import (
	"os"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
)

// TestEagleFits checks how much of Eagle's routing of a board Beagle's
// clearance zones would allow (BEAGLE_FIT=board.brd).
func TestEagleFits(t *testing.T) {
	path := os.Getenv("BEAGLE_FIT")
	if path == "" {
		t.Skip("BEAGLE_FIT not set")
	}
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b := f.Drawing.Board
	r := &router{file: f, board: b, rules: rules.FromEagle(b.Designrules), params: FromBoard(b)}
	r.setup()
	bad, total := 0, 0
	for _, s := range r.signals {
		for _, it := range s.src.Items {
			w, ok := it.(*eagle.Wire)
			if !ok {
				continue
			}
			li, ok := r.layerIdx[w.Layer]
			if !ok {
				continue
			}
			a, c := geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}, geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()}
			n := int(a.Dist(c)/r.g.step) + 1
			for k := 0; k <= n; k++ {
				p := a.Add(c.Sub(a).Scale(float64(k) / float64(n)))
				cell := r.g.nearest(p)
				if !r.g.pt(cell).Eq(p, 1e-4) {
					continue
				}
				total++
				z := s.class.fixed[li]
				if z.blocks(cell, s.id) {
					bad++
					if bad < 10 {
						t.Logf("%s L%d at %.4f %.4f blocked (owner %d)", s.src.Name, w.Layer, p.X, p.Y, z.sig[cell])
					}
				}
			}
		}
	}
	t.Logf("grid %.4f: %d of %d on-grid wire points blocked", r.g.step, bad, total)
	side, vbad, vtotal := 0, 0, 0
	for _, s := range r.signals {
		for _, it := range s.src.Items {
			switch w := it.(type) {
			case *eagle.Via:
				vtotal++
				cell := r.g.nearest(geom.Pt{X: w.X.MM(), Y: w.Y.MM()})
				if s.class.vfixed.blocks(cell, s.id) {
					vbad++
				}
			case *eagle.Wire:
				li, ok := r.layerIdx[w.Layer]
				if !ok || w.X1 == w.X2 || w.Y1 == w.Y2 {
					continue
				}
				a, c := geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}, geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()}
				ca, cc := r.g.nearest(a), r.g.nearest(c)
				x0, y0 := r.g.xy(ca)
				x1, y1 := r.g.xy(cc)
				dx, dy := sign(x1-x0), sign(y1-y0)
				for x, y := x0, y0; x != x1 && y != y1; x, y = x+dx, y+dy {
					if s.class.fixed[len(r.layers)+li].blocks(r.mid(r.g.index(x, y), r.g.index(x+dx, y+dy)), s.id) {
						side++
					}
				}
			}
		}
	}
	t.Logf("diagonal steps with a blocked midpoint: %d; vias blocked: %d of %d", side, vbad, vtotal)
}
