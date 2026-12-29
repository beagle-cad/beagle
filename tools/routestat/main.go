// Command routestat summarizes the routing of boards: signals, airwires
// left (unrouted connections), vias, and the length of copper wires per
// layer, for comparing autorouter results. Polygons are poured first, as
// Eagle's RATSNEST does.
//
//	routestat [-drc] board.brd ...
package main

import (
	"fmt"
	"math"
	"os"
	"sort"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/pour"
	"beagle/internal/scene"
)

func main() {
	args := os.Args[1:]
	withDRC := len(args) > 0 && args[0] == "-drc"
	if withDRC {
		args = args[1:]
	}
	for _, p := range args {
		f, err := eagle.ReadFile(p)
		if err != nil {
			fmt.Println(p, err)
			continue
		}
		s := Measure(f)
		fmt.Printf("%-40s signals %4d  airwires %4d  vias %4d  length %9.1f mm %s\n", p, s.Signals, s.Airwires, s.Vias, s.Length, s.layers())
		if withDRC {
			fmt.Println("    DRC:", drc.Summary(drc.Check(f)))
		}
	}
}

// Stats are routing figures of a board.
type Stats struct {
	Signals, Airwires, Vias int
	Length                  float64
	PerLayer                map[int]float64
}

func (s Stats) layers() string {
	var ls []int
	for l := range s.PerLayer {
		ls = append(ls, l)
	}
	sort.Ints(ls)
	out := ""
	for _, l := range ls {
		out += fmt.Sprintf(" L%d %.0f", l, s.PerLayer[l])
	}
	return out
}

// Measure counts a board's routing; airwires are recomputed from its
// copper so that stale airwires in the file don't count.
func Measure(f *eagle.File) Stats {
	st := Stats{PerLayer: map[int]float64{}}
	b := f.Drawing.Board
	if b == nil || b.Signals == nil {
		return st
	}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	// Polygons connect what they reach, as after Eagle's RATSNEST.
	pour.Apply(sc, b, pour.Board(b, sc, nil))
	air := scene.Airwires(b, sc)
	for _, s := range b.Signals.Signals {
		st.Signals++
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Via:
				st.Vias++
			case *eagle.Wire:
				if o.Layer >= 1 && o.Layer <= 16 {
					a, c := geom.Pt{X: o.X1.MM(), Y: o.Y1.MM()}, geom.Pt{X: o.X2.MM(), Y: o.Y2.MM()}
					l := a.Dist(c)
					if o.Curve != 0 {
						arc := geom.ArcFromChord(a, c, o.Curve)
						l = arc.R * math.Abs(arc.Sweep) * math.Pi / 180
					}
					st.Length += l
					st.PerLayer[o.Layer] += l
				}
			}
		}
	}
	st.Airwires = len(air)
	return st
}
