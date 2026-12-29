package fabcheck

import (
	"math"
	"runtime"
	"sync"

	"beagle/internal/geom"
)

// Gap is the narrowest place between copper of two different nets on a
// layer (net numbers as Check assigns them).
type Gap struct {
	Layer int
	A, B  int32   // nets, A < B
	Width float64 // mm, edge to edge
	At    geom.Pt // between the two
}

const inf = 1e30

// edt1d is Felzenszwalb and Huttenlocher's distance transform of a sampled
// function in one dimension, keeping where each minimum comes from:
// d[q] = min over p of (q-p)^2 + f[p], arg[q] = that p (-1 when f is all
// infinite).
func edt1d(f, d []float64, arg []int32, v []int32, z []float64) {
	n := len(f)
	k := -1
	for q := 0; q < n; q++ {
		if f[q] >= inf {
			continue
		}
		fq := f[q] + float64(q*q)
		for k >= 0 {
			p := int(v[k])
			s := (fq - (f[p] + float64(p*p))) / float64(2*(q-p))
			if s <= z[k] {
				k--
				continue
			}
			k++
			v[k], z[k] = int32(q), s
			break
		}
		if k < 0 {
			k = 0
			v[0], z[0] = int32(q), -inf
		}
		z[k+1] = inf
	}
	if k < 0 {
		for q := 0; q < n; q++ {
			d[q], arg[q] = inf, -1
		}
		return
	}
	j := 0
	for q := 0; q < n; q++ {
		for z[j+1] < float64(q) {
			j++
		}
		p := int(v[j])
		d[q] = float64((q-p)*(q-p)) + f[p]
		arg[q] = int32(p)
	}
}

// Gaps finds, on one layer's islands, the narrowest gap between each pair
// of different nets that is at most limit mm wide. net gives each island's
// net; islands of the same net are never compared.
func Gaps(l *Labels, g Grid, layer int, net []int32, limit float64) []Gap {
	margin := int(math.Ceil(limit/g.Res)) + 2
	const tile = 1024
	type job struct{ x0, y0 int }
	jobs := make(chan job)
	var mu sync.Mutex
	best := map[[2]int32]Gap{}
	var wg sync.WaitGroup
	for w := 0; w < runtime.GOMAXPROCS(0); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				found := tileGaps(l, g, layer, net, limit, j.x0, j.y0, tile, margin)
				mu.Lock()
				for k, v := range found {
					if b, ok := best[k]; !ok || v.Width < b.Width {
						best[k] = v
					}
				}
				mu.Unlock()
			}
		}()
	}
	for y := 0; y < l.H; y += tile {
		for x := 0; x < l.W; x += tile {
			jobs <- job{x, y}
		}
	}
	close(jobs)
	wg.Wait()
	out := make([]Gap, 0, len(best))
	for _, v := range best {
		out = append(out, v)
	}
	return out
}

func tileGaps(l *Labels, g Grid, layer int, net []int32, limit float64, cx, cy, tile, margin int) map[[2]int32]Gap {
	x0, y0 := cx-margin, cy-margin
	w, h := tile+2*margin, tile+2*margin
	ids := make([]int32, w*h)
	l.Fill(x0, y0, w, h, ids)
	n := max(w, h)
	f, d := make([]float64, n), make([]float64, n)
	arg := make([]int32, n)
	v, z := make([]int32, n+1), make([]float64, n+2)
	// Columns: the nearest copper row in each column.
	col := make([]float64, w*h) // squared distance, column-major
	ay := make([]int32, w*h)
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			if ids[y*w+x] >= 0 {
				f[y] = 0
			} else {
				f[y] = inf
			}
		}
		edt1d(f[:h], d[:h], arg[:h], v, z)
		for y := 0; y < h; y++ {
			col[x*h+y], ay[x*h+y] = d[y], arg[y]
		}
	}
	// Rows: the nearest copper pixel (fx, fy) of each pixel.
	fx := make([]int32, w*h)
	fy := make([]int32, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			f[x] = col[x*h+y]
		}
		edt1d(f[:w], d[:w], arg[:w], v, z)
		for x := 0; x < w; x++ {
			i := y*w + x
			if d[x] >= inf || arg[x] < 0 {
				fx[i], fy[i] = -1, -1
				continue
			}
			fx[i] = arg[x]
			fy[i] = ay[int(arg[x])*h+y]
		}
	}
	lim := limit/g.Res + 1
	found := map[[2]int32]Gap{}
	netAt := func(i int) int32 {
		if fx[i] < 0 {
			return -1 << 30
		}
		id := ids[int(fy[i])*w+int(fx[i])]
		return net[id]
	}
	for y := margin; y < margin+tile && y0+y < l.H; y++ {
		for x := margin; x < margin+tile && x0+x < l.W; x++ {
			i := y*w + x
			if fx[i] < 0 {
				continue
			}
			na := netAt(i)
			for _, j := range [2]int{i + 1, i + w} {
				if fx[j] < 0 {
					continue
				}
				nb := netAt(j)
				if na == nb || na == -1<<30 || nb == -1<<30 {
					continue
				}
				dx, dy := float64(fx[i]-fx[j]), float64(fy[i]-fy[j])
				dist := math.Hypot(dx, dy)
				if dist > lim {
					continue
				}
				width := math.Max(0, dist-1) * g.Res
				key := [2]int32{min(na, nb), max(na, nb)}
				if b, ok := found[key]; ok && b.Width <= width {
					continue
				}
				mx := float64(x0) + float64(fx[i]+fx[j])/2
				my := float64(y0) + float64(fy[i]+fy[j])/2
				found[key] = Gap{Layer: layer, A: key[0], B: key[1], Width: width,
					At: geom.Pt{X: g.Area.Min.X + (mx+0.5)*g.Res, Y: g.Area.Max.Y - (my+0.5)*g.Res}}
			}
		}
	}
	return found
}
