// Command drcwhy lists Beagle's DRC errors of one kind with the objects
// around each: their layer, kind, signal and net class.
//
//	drcwhy [-n 5] [-r 0.5] board.brd "Clearance"
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/scene"
)

func main() {
	max := flag.Int("n", 5, "errors to show")
	reach := flag.Float64("r", 0.5, "how far around an error to list objects (mm)")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: drcwhy [-n 5] [-r 0.5] board.brd description")
		os.Exit(2)
	}
	f, err := eagle.ReadFile(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	n := 0
	for _, e := range drc.Check(f) {
		if !strings.HasPrefix(e.Desc, flag.Arg(1)) || n >= *max {
			continue
		}
		n++
		b := e.Shape.Bounds()
		fmt.Printf("%s L%d at %.3f %.3f\n", e.Desc, e.Layer, e.At.X, e.At.Y)
		for _, it := range sc.Items {
			if it.Kind == scene.Drill || !it.Shape.Bounds().Inflate(*reach).Overlaps(b) {
				continue
			}
			if it.Layer != e.Layer && it.Layer != 17 && it.Layer != 18 && !(it.Layer >= 41 && it.Layer <= 43) {
				continue
			}
			o := ""
			switch s := it.Owner.(type) {
			case *eagle.Signal:
				o = fmt.Sprintf("signal %s class %d", s.Name, s.Class)
			case *eagle.Element:
				o = "element " + s.Name
			}
			d := fmt.Sprintf("%T", it.Ref)
			if w, ok := it.Ref.(*eagle.Wire); ok {
				d = fmt.Sprintf("wire (%.3f %.3f)-(%.3f %.3f) width %.3f", w.X1.MM(), w.Y1.MM(), w.X2.MM(), w.Y2.MM(), w.Width.MM())
			}
			fmt.Printf("   L%d %s %s\n", it.Layer, d, o)
		}
	}
}
