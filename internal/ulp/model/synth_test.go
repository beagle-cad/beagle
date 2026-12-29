package model

import (
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/pour"
	"beagle/internal/scene"
)

func synthHost(t *testing.T, path string) *Host {
	t.Helper()
	f, err := eagle.ReadFile("../../../testdata/" + path)
	if err != nil {
		t.Skip(err)
	}
	return &Host{Kind: "board", Board: f, BoardPath: "C:/x/b.brd"}
}

// The User Language's view of the synthetic boards, whose contents are
// known: Eagle's routing of the crossover board (84 vias, 74 signals), the
// board area (75 x 50 mm), the polygons of a pour board and their copper.
func TestSynthBoards(t *testing.T) {
	h := synthHost(t, "golden/autoroute/synth-crossover/synth-crossover.brd")
	check(t, h, `board(B) { int v, s; B.signals(S) { s++; S.vias(V) v++; } printf("%d %d", s, v); }`, "74 84")
	check(t, h, `board(B) printf("%.1f %.1f", mm(B.area.x2 - B.area.x1), mm(B.area.y2 - B.area.y1));`, "75.0 50.0")
	check(t, h, `board(B) { int n; B.elements(E) if (E.name[0] == 'H') n++; printf("%d", n); }`, "4")
	// Vias span the whole stack on two layers.
	check(t, h, `board(B) { int bad; B.signals(S) S.vias(V) if (V.start != 1 || V.end != 16) bad++; printf("%d", bad); }`, "0")
	p := synthHost(t, "synth/synth-mcu-periph-pour.brd")
	// The polygons' copper as RATSNEST computes it.
	p.Fills = map[*eagle.Polygon]geom.Shape{}
	for _, r := range pour.Board(p.Board.Drawing.Board, scene.Board(p.Board.Eagle, scene.BoardOptions{}), nil) {
		p.Fills[r.Polygon] = r.Copper
	}
	// A DRC's messages as the host gives them.
	p.BoardChecked = true
	p.BoardErrors = []ErrorInfo{{Type: 1, Code: 21, Description: "Airwire", Layer: 19, X: eagle.FromMM(1), Y: eagle.FromMM(2)}}
	check(t, p, `board(B) { printf("%d ", B.checked); B.errors(E) printf("%s %d %.1f", E.description, E.layer, mm(E.y)); }`, "1 Airwire 19 2.0")
	out := run(t, p, `board(B) B.signals(S) if (S.name == "GND") { int n, f; S.polygons(P) { n++; P.fillings(W) f++; } printf("%d %d", n, f > 0); }`)
	if out != "2 1" {
		t.Errorf("GND polygons and fillings: %q", out)
	}
	out = run(t, p, `board(B) B.signals(S) if (S.name == "GND") S.polygons(P) { int c; P.contours(W) c++; printf("%d ", c > 0); }`)
	if strings.TrimSpace(out) != "1 1" {
		t.Errorf("contours: %q", out)
	}
}
