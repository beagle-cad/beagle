package command

import "testing"

func TestLexBasic(t *testing.T) {
	toks, err := Lex("MOVE IC1>VALUE (2.50 1.75) ;\nVIA 'GND' 0.070 round (2.0 3.0);")
	if err != nil {
		t.Fatal(err)
	}
	want := []Kind{Word, Word, Coord, Semi, Word, String, Word, Word, Coord, Semi}
	if len(toks) != len(want) {
		t.Fatalf("got %d tokens: %v", len(toks), toks)
	}
	for i, k := range want {
		if toks[i].Kind != k {
			t.Errorf("token %d: kind %v want %v (%v)", i, toks[i].Kind, k, toks[i])
		}
	}
	if toks[1].Text != "IC1>VALUE" || toks[5].Text != "GND" {
		t.Errorf("texts %q %q", toks[1].Text, toks[5].Text)
	}
	if c := toks[2].Coord; c.X.Value != 2.5 || c.Y.Value != 1.75 {
		t.Errorf("coord %+v", c)
	}
}

func TestCoordModifiers(t *testing.T) {
	toks, err := Lex("(CR> 1 2) (@) (P 40 120) (100mil 2.5mm) (>0 0)")
	if err != nil {
		t.Fatal(err)
	}
	c := toks[0].Coord
	if !c.Ctrl || !c.Relative || !c.Right || c.Alt || c.X.Value != 1 || c.Y.Value != 2 {
		t.Errorf("modifiers %+v", c)
	}
	if !toks[1].Coord.Cursor {
		t.Error("cursor")
	}
	if p := toks[2].Coord; !p.Polar || p.X.Value != 40 || p.Y.Value != 120 {
		t.Errorf("polar %+v", p)
	}
	if u := toks[3].Coord; u.X.Unit != "mil" || u.Y.Unit != "mm" {
		t.Errorf("units %+v", u)
	}
	if r := toks[4].Coord; !r.Right || r.X.Value != 0 {
		t.Errorf("right %+v", r)
	}
}

func TestStringEscapes(t *testing.T) {
	toks, err := Lex("TEXT 'it''s' # comment\n;")
	if err != nil {
		t.Fatal(err)
	}
	if toks[1].Text != "it's" || len(toks) != 3 {
		t.Fatalf("%v", toks)
	}
}

func TestNumbers(t *testing.T) {
	cases := map[string]float64{"0.6MM": 0.6, "24mil": 24 * 0.0254, "1in": 25.4, "2inch": 50.8, "100mic": 0.1, "1,5": 1.5}
	for s, want := range cases {
		n, err := ParseNumber(s)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if got := n.ToMM("mm"); got < want-1e-9 || got > want+1e-9 {
			t.Errorf("%s: %g", s, got)
		}
	}
	if IsNumber("R90") || !IsNumber("-1.5") || IsNumber("MR0") {
		t.Error("IsNumber")
	}
}

func TestMatch(t *testing.T) {
	kw := []string{"CHANGE", "CIRCLE", "CLASS", "COPY", "MOVE", "MITER", "MIRROR"}
	if k, err := Match("cha", kw); err != nil || k != "CHANGE" {
		t.Errorf("cha: %q %v", k, err)
	}
	if _, err := Match("c", kw); err == nil {
		t.Error("c should be ambiguous")
	}
	if k, _ := Match("mov", kw); k != "MOVE" {
		t.Error("mov")
	}
	if _, err := Match("mi", kw); err == nil {
		t.Error("mi should be ambiguous")
	}
}

func TestLexContinuation(t *testing.T) {
	toks, err := Lex("MENU 'Grid {\\\r\n  Fine : GRID MM 0.1; }';\nLINE \\\n0.2;")
	if err != nil {
		t.Fatal(err)
	}
	if len(toks) != 6 || toks[1].Text != "Grid {  Fine : GRID MM 0.1; }" || toks[4].Text != "0.2" {
		t.Errorf("tokens: %q", toks)
	}
}
