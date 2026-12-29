package scene_test

import (
	"math"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

func read(t *testing.T, p string) *eagle.File {
	t.Helper()
	f, err := eagle.ReadFile(p)
	if err != nil {
		t.Skip(err)
	}
	return f
}

// Airwires on the synthetic crossover board: all 105 connections before
// routing, Eagle's 2 left after its autorouter; recomputing after the
// tracks are put in gives the same.
func TestAirwiresSynth(t *testing.T) {
	f := read(t, "../../testdata/synth/synth-crossover.brd")
	b := f.Drawing.Board
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	if n := len(scene.Airwires(b, sc)); n != 105 {
		t.Errorf("unrouted: %d airwires, want 105", n)
	}
	g := read(t, "../../testdata/golden/autoroute/synth-crossover/synth-crossover.brd")
	gsc := scene.Board(g.Eagle, scene.BoardOptions{})
	if n := len(scene.Airwires(g.Drawing.Board, gsc)); n != 2 {
		t.Errorf("routed: %d airwires, want 2", n)
	}
	// (The airwires Eagle stored on layer 19 are wires of the file; the
	// computed ones are items of their own.)
	computed := func() int {
		n := 0
		for _, it := range gsc.Items {
			if _, ok := it.Ref.(scene.Airwire); ok {
				n++
			}
		}
		return n
	}
	before := computed()
	scene.RecomputeAirwires(g.Drawing.Board, gsc)
	scene.RecomputeAirwires(g.Drawing.Board, gsc)
	if n := computed(); n != 2 || before != 2 {
		t.Errorf("computed airwire items %d, after recomputing twice %d", before, n)
	}
	// A routed signal hangs together; an unrouted one of n pads is n pieces.
	for _, s := range g.Drawing.Board.Signals.Signals {
		if s.Name == "LA0" {
			if p := scene.SignalPieces(gsc, s); len(p) != 1 {
				t.Errorf("routed LA0: %d pieces", len(p))
			}
		}
	}
	for _, s := range b.Signals.Signals {
		if s.Name == "GND" {
			n := 0
			for _, it := range s.Items {
				if _, ok := it.(*eagle.Contactref); ok {
					n++
				}
			}
			if p := scene.SignalPieces(sc, s); len(p) != n {
				t.Errorf("unrouted GND: %d pieces, %d pads", len(p), n)
			}
		}
	}
}

// The outline: the four dimension lines make one closed path, the board
// area its rectangle.
func TestOutline(t *testing.T) {
	f := read(t, "../../testdata/synth/synth-sensor-hub.brd")
	sc := scene.Board(f.Eagle, scene.BoardOptions{})
	paths := scene.OutlinePaths(sc)
	if len(paths) != 1 || len(paths[0]) != 5 || !paths[0][0].Eq(paths[0][4], 1e-9) {
		t.Fatalf("outline %v", paths)
	}
	if !scene.AddBoardArea(sc) {
		t.Fatal("no board area")
	}
	if r := sc.LayerBounds(map[int]bool{20: true}); math.Abs(r.W()-60) > 0.01 || math.Abs(r.H()-52) > 0.01 {
		t.Errorf("dimension bounds %v", r)
	}
	// An element's placement: U1 (QFN32 at 30, 22).
	for _, el := range f.Drawing.Board.Elements.Elements {
		if el.Name == "U1" {
			if p := scene.ElementPlacement(el).Apply(geom.Pt{}); !p.Eq(geom.Pt{X: 30, Y: 22}, 1e-9) {
				t.Errorf("U1 at %v", p)
			}
		}
	}
}

// Library objects: a package's pads and SMDs, a symbol's pins, a device
// set's gates.
func TestLibraryScenes(t *testing.T) {
	f := read(t, "../../testdata/parity/base/beagle-test.lbr")
	lib := f.Drawing.Library
	for _, p := range lib.Packages.Packages {
		sc := scene.Package(p, nil)
		if len(sc.Items) == 0 || sc.Bounds.Empty() {
			t.Errorf("package %s: empty scene", p.Name)
		}
	}
	for _, s := range lib.Symbols.Symbols {
		if sc := scene.Symbol(s); len(sc.Items) == 0 {
			t.Errorf("symbol %s: empty scene", s.Name)
		}
	}
	for _, d := range lib.Devicesets.Devicesets {
		if sc := scene.Deviceset(lib, d); len(sc.Items) == 0 {
			t.Errorf("device set %s: empty scene", d.Name)
		}
	}
}

// The vector font's strokes: wider with the ratio, longer with more text.
func TestTextPaths(t *testing.T) {
	p1, w1 := scene.TextPaths(scene.TextSpec{Value: "A", Font: "vector", Size: 2, Ratio: 8})
	p2, w2 := scene.TextPaths(scene.TextSpec{Value: "AB", Font: "vector", Size: 2, Ratio: 16})
	if len(p1) == 0 || len(p2) <= len(p1) || !(w2 > w1) || math.Abs(w1-0.16) > 1e-9 {
		t.Errorf("A: %d strokes width %v; AB: %d width %v", len(p1), w1, len(p2), w2)
	}
}
