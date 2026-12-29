package fabcheck

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"beagle/internal/cam"
	"beagle/internal/geom"
	"beagle/internal/pour"
	"beagle/internal/scene"
)

// Region is a place where two files' artwork differs.
type Region struct {
	At   geom.Pt // middle of its box
	Box  geom.Rect
	Area float64 // mm²
	Text bool    // inside a text's box (Beagle's vector font is its own)
	// Extra is true where only the checked files have artwork, false
	// where only the reference has it.
	Extra bool
}

// FileDiff is the comparison of one file.
type FileDiff struct {
	Path        string
	Missing     bool // not written (the reference has it)
	Unexpected  bool // written, the reference does not have it
	Regions     []Region
	TextRegions int
	Holes       []string // drill differences
}

// Diff compares two output directories of the same job.
type Diff struct {
	Files []FileDiff
	// MinArea is the smallest region that counts (mm²).
	MinArea float64
}

// Same reports whether the files agree but for texts.
func (d *Diff) Same() bool {
	for _, f := range d.Files {
		if f.Missing || f.Unexpected || len(f.Holes) > 0 {
			return false
		}
		for _, r := range f.Regions {
			if !r.Text && r.Area >= d.MinArea {
				return false
			}
		}
	}
	return true
}

func (d *Diff) String() string {
	var b strings.Builder
	for _, f := range d.Files {
		switch {
		case f.Missing:
			fmt.Fprintf(&b, "%s: not written\n", f.Path)
			continue
		case f.Unexpected:
			fmt.Fprintf(&b, "%s: written, the reference has no such file\n", f.Path)
			continue
		}
		n := 0
		for _, r := range f.Regions {
			if !r.Text && r.Area >= d.MinArea {
				n++
			}
		}
		if n == 0 && len(f.Holes) == 0 {
			fmt.Fprintf(&b, "%s: same (%d differences in texts)\n", f.Path, f.TextRegions)
			continue
		}
		fmt.Fprintf(&b, "%s: %d differences outside texts (%d in texts)\n", f.Path, n, f.TextRegions)
		k := 0
		for _, r := range f.Regions {
			if r.Text || r.Area < d.MinArea {
				continue
			}
			if k++; k > 20 {
				fmt.Fprintf(&b, "   ...\n")
				break
			}
			what := "missing"
			if r.Extra {
				what = "extra"
			}
			fmt.Fprintf(&b, "   %s %.4f mm² at (%.3f %.3f), %.3f x %.3f\n", what, r.Area, r.At.X, r.At.Y, r.Box.W(), r.Box.H())
		}
		for _, h := range f.Holes {
			fmt.Fprintf(&b, "   %s\n", h)
		}
	}
	return b.String()
}

// Compare compares the files job wrote for in under got with those under
// ref (Eagle's), at opt.Res.
func Compare(j *cam.Job, in cam.Input, ref, got string, opt Options) (*Diff, error) {
	if opt.Res == 0 {
		opt.Res = 0.01
	}
	d := &Diff{MinArea: 4 * opt.Res * opt.Res}
	b := in.Board.Drawing.Board
	sc := scene.Board(in.Board.Eagle, scene.BoardOptions{VectorFont: true})
	pour.Apply(sc, b, pour.Board(b, sc, nil))
	// Every file either side has.
	names := map[string]bool{}
	for _, dir := range []string{ref, got} {
		filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				rel, _ := filepath.Rel(dir, p)
				names[filepath.ToSlash(rel)] = true
			}
			return nil
		})
	}
	outputs := map[string]cam.File{}
	for _, f := range cam.Files(j, in) {
		outputs[f.Path] = f
	}
	var paths []string
	for p := range names {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		rp, gp := filepath.Join(ref, filepath.FromSlash(p)), filepath.Join(got, filepath.FromSlash(p))
		_, re := os.Stat(rp)
		_, ge := os.Stat(gp)
		fd := FileDiff{Path: p, Missing: ge != nil, Unexpected: re != nil}
		if fd.Missing || fd.Unexpected {
			d.Files = append(d.Files, fd)
			continue
		}
		o, known := outputs[p]
		switch {
		case known && o.Drill:
			fd.Holes = compareDrills(rp, gp)
		case known:
			regions, err := compareGerbers(rp, gp, opt.Res, textBoxes(sc, o.Output.Layers))
			if err != nil {
				return nil, err
			}
			for _, r := range regions {
				if r.Text {
					fd.TextRegions++
				}
			}
			fd.Regions = regions
		default:
			continue // job files, assembly lists: compared elsewhere
		}
		d.Files = append(d.Files, fd)
	}
	return d, nil
}

// textBoxes are the boxes of the texts on the given layers (their letters
// and Eagle's cell box, grown by 0.4 mm).
func textBoxes(sc *scene.Scene, layers []int) []geom.Rect {
	want := map[int]bool{}
	for _, l := range layers {
		want[l] = true
	}
	var out []geom.Rect
	for _, it := range sc.Items {
		if !want[it.Layer] || it.Prim == nil || len(it.Prim.Frame) == 0 {
			continue
		}
		r := it.Shape.Bounds()
		for _, p := range it.Prim.Frame {
			r = r.Extend(p)
		}
		out = append(out, r.Inflate(0.4))
	}
	return out
}

func compareGerbers(a, b string, res float64, texts []geom.Rect) ([]Region, error) {
	ia, err := ReadGerber(a)
	if err != nil {
		return nil, err
	}
	ib, err := ReadGerber(b)
	if err != nil {
		return nil, err
	}
	area := ia.Bounds().Union(ib.Bounds())
	if area.Empty() {
		return nil, nil
	}
	g := NewGrid(area.Inflate(0.5), res)
	// Both at once: the largest boards' layers take a minute each.
	var ba, bb *Bits
	done := make(chan struct{})
	go func() { ba = Rasterize(ia, g); close(done) }()
	bb = Rasterize(ib, g)
	<-done
	var out []Region
	for pass := 0; pass < 2; pass++ {
		x, y := ba, bb // pixels of x with nothing of y within a pixel
		if pass == 1 {
			x, y = bb, ba
		}
		diff := newBits(g.W, g.H)
		for py := 0; py < g.H; py++ {
			for px := 0; px < g.W; px++ {
				i := py*g.W + px
				if x.Pix[i] == 0 {
					continue
				}
				near := false
				for dy := -1; dy <= 1 && !near; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if y.At(px+dx, py+dy) {
							near = true
							break
						}
					}
				}
				if !near {
					diff.Pix[i] = 1
				}
			}
		}
		l := Label(diff)
		for id := 0; id < l.N; id++ {
			bx := l.Box[id]
			r := geom.Rect{Min: g.Pt(bx[0], bx[3]), Max: g.Pt(bx[2], bx[1])}.Inflate(res / 2)
			reg := Region{At: r.Center(), Box: r, Area: float64(l.Size[id]) * res * res, Extra: pass == 1}
			for _, t := range texts {
				if t.Min.X <= r.Min.X && t.Min.Y <= r.Min.Y && t.Max.X >= r.Max.X && t.Max.Y >= r.Max.Y {
					reg.Text = true
					break
				}
			}
			out = append(out, reg)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Area > out[j].Area })
	return out, nil
}

func compareDrills(a, b string) []string {
	da, err := ReadDrill(a)
	if err != nil {
		return []string{err.Error()}
	}
	db, err := ReadDrill(b)
	if err != nil {
		return []string{err.Error()}
	}
	type key struct{ x, y, d int64 }
	k := func(p geom.Pt, dia float64) key {
		return key{int64(math.Round(p.X * 1000)), int64(math.Round(p.Y * 1000)), int64(math.Round(dia * 1000))}
	}
	count := map[key]int{}
	for _, h := range da.Holes {
		count[k(h.At, h.Dia)]++
	}
	for _, h := range db.Holes {
		count[k(h.At, h.Dia)]--
	}
	// A coordinate exactly half-way between two file units is rounded
	// either way by Eagle (cam.fileCoord): pair holes a unit apart.
	for kk, n := range count {
		for n > 0 {
			paired := false
			for dx := int64(-1); dx <= 1 && !paired; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					o := key{kk.x + dx, kk.y + dy, kk.d}
					if count[o] < 0 {
						count[o]++
						n--
						count[kk] = n
						paired = true
						break
					}
				}
			}
			if !paired {
				break
			}
		}
	}
	var out []string
	var keys []key
	for kk, n := range count {
		if n != 0 {
			keys = append(keys, kk)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].x != keys[j].x {
			return keys[i].x < keys[j].x
		}
		return keys[i].y < keys[j].y
	})
	for _, kk := range keys {
		n := count[kk]
		what := "missing"
		if n < 0 {
			what, n = "extra", -n
		}
		out = append(out, fmt.Sprintf("%s %d x %.3f mm hole at (%.3f %.3f)", what, n, float64(kk.d)/1000, float64(kk.x)/1000, float64(kk.y)/1000))
	}
	if len(da.Holes) != len(db.Holes) {
		out = append(out, fmt.Sprintf("%d holes, the reference has %d", len(db.Holes), len(da.Holes)))
	}
	return out
}
