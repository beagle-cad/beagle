package fabcheck

import "sort"

// run is a horizontal stretch of set pixels [X0, X1] in one row.
type run struct {
	X0, X1 int32
	ID     int32
}

// Labels are the connected islands of a mask (4-connected: copper that
// meets only at a pixel's corner is not counted as joined; the gap check
// reports it instead).
type Labels struct {
	W, H int
	rows [][]run
	N    int // number of islands, IDs 0..N-1
	// Size is each island's pixel count; Box its pixel bounds.
	Size []int
	Box  [][4]int // x0, y0, x1, y1
}

type unionFind []int32

func (u unionFind) find(i int32) int32 {
	for u[i] != i {
		u[i] = u[u[i]]
		i = u[i]
	}
	return i
}

func (u unionFind) union(a, b int32) {
	a, b = u.find(a), u.find(b)
	if a != b {
		if a < b {
			u[b] = a
		} else {
			u[a] = b
		}
	}
}

// Label finds the islands of b.
func Label(b *Bits) *Labels {
	l := &Labels{W: b.W, H: b.H, rows: make([][]run, b.H)}
	var uf unionFind
	for y := 0; y < b.H; y++ {
		row := b.Pix[y*b.W : (y+1)*b.W]
		var rs []run
		for x := 0; x < b.W; {
			if row[x] == 0 {
				x++
				continue
			}
			x0 := x
			for x < b.W && row[x] != 0 {
				x++
			}
			id := int32(len(uf))
			uf = append(uf, id)
			rs = append(rs, run{int32(x0), int32(x - 1), id})
		}
		if y > 0 {
			// Join the runs that overlap a run of the row above.
			prev := l.rows[y-1]
			j := 0
			for i := range rs {
				for j < len(prev) && prev[j].X1 < rs[i].X0 {
					j++
				}
				for k := j; k < len(prev) && prev[k].X0 <= rs[i].X1; k++ {
					uf.union(rs[i].ID, prev[k].ID)
				}
			}
		}
		l.rows[y] = rs
	}
	// Number the islands densely.
	dense := make([]int32, len(uf))
	for i := range dense {
		dense[i] = -1
	}
	for y, rs := range l.rows {
		for i := range rs {
			r := uf.find(rs[i].ID)
			if dense[r] < 0 {
				dense[r] = int32(l.N)
				l.N++
				l.Size = append(l.Size, 0)
				l.Box = append(l.Box, [4]int{int(rs[i].X0), y, int(rs[i].X1), y})
			}
			id := dense[r]
			rs[i].ID = id
			l.Size[id] += int(rs[i].X1-rs[i].X0) + 1
			bx := &l.Box[id]
			bx[0] = min(bx[0], int(rs[i].X0))
			bx[2] = max(bx[2], int(rs[i].X1))
			bx[3] = y
		}
	}
	return l
}

// At is the island at (x, y), or -1.
func (l *Labels) At(x, y int) int32 {
	if y < 0 || y >= l.H || x < 0 || x >= l.W {
		return -1
	}
	rs := l.rows[y]
	i := sort.Search(len(rs), func(i int) bool { return rs[i].X1 >= int32(x) })
	if i < len(rs) && rs[i].X0 <= int32(x) {
		return rs[i].ID
	}
	return -1
}

// Fill writes the island IDs of the window [x0, x0+w) x [y0, y0+h) into
// out (row by row; -1 for no copper).
func (l *Labels) Fill(x0, y0, w, h int, out []int32) {
	for i := range out[:w*h] {
		out[i] = -1
	}
	for y := max(y0, 0); y < min(y0+h, l.H); y++ {
		base := (y - y0) * w
		for _, r := range l.rows[y] {
			a, b := max(int(r.X0), x0), min(int(r.X1), x0+w-1)
			for x := a; x <= b; x++ {
				out[base+x-x0] = r.ID
			}
		}
	}
}
