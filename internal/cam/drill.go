package cam

import (
	"bytes"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// drillSet is the holes of one layer span (drill_1_16 and so on).
type drillSet struct {
	from, to int
	holes    []scene.DrillHit
}

// drillSets groups a board's drill hits by the layers they connect: pads
// and holes go through, vias span their extent.
func drillSets(sc *scene.Scene, first, last int) []*drillSet {
	sets := map[[2]int]*drillSet{}
	var order [][2]int
	for _, h := range sc.Drills {
		from, to := first, last
		if v, ok := h.Ref.(*eagle.Via); ok {
			a, b, ok := strings.Cut(v.Extent, "-")
			if ok {
				x, _ := strconv.Atoi(a)
				y, _ := strconv.Atoi(b)
				if x > y {
					x, y = y, x
				}
				from, to = x, y
			}
		}
		k := [2]int{from, to}
		s, ok := sets[k]
		if !ok {
			s = &drillSet{from: from, to: to}
			sets[k] = s
			order = append(order, k)
		}
		s.holes = append(s.holes, h)
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i][0] != order[j][0] {
			return order[i][0] < order[j][0]
		}
		return order[i][1] < order[j][1]
	})
	var out []*drillSet
	for _, k := range order {
		out = append(out, sets[k])
	}
	return out
}

// excellon writes a drill file: tools numbered from the largest
// diameter, listed smallest first, metric with trailing zeros.
func excellon(holes []scene.DrillHit, intDigits, decDigits int, xf geom.Xform) []byte {
	if intDigits == 0 {
		intDigits = 3
	}
	if decDigits == 0 {
		decDigits = 3
	}
	dias := map[string]float64{}
	for _, h := range holes {
		dias[toolSize(h.Dia, decDigits)] = h.Dia
	}
	var keys []string
	for k := range dias {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return dias[keys[i]] > dias[keys[j]] })
	tool := map[string]int{}
	for i, k := range keys {
		tool[k] = i + 1
	}
	var b bytes.Buffer
	b.WriteString("M48\n")
	b.WriteString(";GenerationSoftware,Beagle,Beagle,0.1*%\n")
	fmt.Fprintf(&b, ";CreationDate,%s*%%\n", time.Now().UTC().Format("2006-01-02T15:04:05Z"))
	b.WriteString("FMAT,2\nICI,OFF\n")
	fmt.Fprintf(&b, "METRIC,TZ,%s.%s\n", strings.Repeat("0", intDigits), strings.Repeat("0", decDigits))
	for i := len(keys) - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "T%dC%s\n", tool[keys[i]], keys[i])
	}
	b.WriteString("%\nG90\nM71\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "T%d\n", tool[k])
		for _, h := range holes {
			if toolSize(h.Dia, decDigits) != k {
				continue
			}
			p := xf.Apply(h.At)
			fmt.Fprintf(&b, "X%dY%d\n", fileCoord(p.X, decDigits), fileCoord(p.Y, decDigits))
		}
	}
	b.WriteString("M30")
	return b.Bytes()
}

// toolSize is a drill diameter as Eagle lists it: rounded half away from
// zero at the format's decimals (1.5875 mm is 1.588 at three; printf
// would round the binary value down).
func toolSize(d float64, dec int) string {
	s := math.Pow10(dec)
	return strconv.FormatFloat(math.Round(d*s)/s, 'f', dec, 64)
}
