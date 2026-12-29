package command

import (
	"errors"
	"reflect"
	"testing"
)

// A token printed back is read again as the same token: coordinates with
// every modifier, units, the cursor, quoted strings with quotes.
func TestTokenStringRoundTrip(t *testing.T) {
	src := `MOVE 'it''s' (>ACSRP 1.5mm -2mil) (@) (R 0.1in 3) (>2 3mic) R90 ; WIRE 0.254 (1 2);`
	toks, err := Lex(src)
	if err != nil {
		t.Fatal(err)
	}
	var again string
	for _, tk := range toks {
		again += tk.String() + " "
	}
	toks2, err := Lex(again)
	if err != nil {
		t.Fatalf("%q: %v", again, err)
	}
	if len(toks) != len(toks2) {
		t.Fatalf("%d tokens, %d after printing: %q", len(toks), len(toks2), again)
	}
	for i := range toks {
		a, b := toks[i], toks2[i]
		a.Pos, b.Pos = 0, 0
		if !reflect.DeepEqual(a, b) {
			t.Errorf("token %d: %+v printed %q read %+v", i, a, toks[i].String(), b)
		}
	}
	if toks[1].Text != "it's" {
		t.Errorf("string %q", toks[1].Text)
	}
	c := toks[2].Coord
	if !(c.Right && c.Alt && c.Ctrl && c.Shift && c.Relative && c.Polar) || c.X != (Number{1.5, "mm"}) || c.Y != (Number{-2, "mil"}) {
		t.Errorf("modifiers %+v", c)
	}
	if !toks[3].Coord.Cursor {
		t.Error("(@)")
	}
}

func TestSplit(t *testing.T) {
	toks, _ := Lex("GRID MM; MOVE (1 2) (3 4); WIRE")
	st := Split(toks)
	if len(st) != 3 || !st[0].Terminated || !st[1].Terminated || st[2].Terminated {
		t.Fatalf("%+v", st)
	}
	if len(st[1].Tokens) != 3 || st[1].Tokens[0].Text != "MOVE" {
		t.Errorf("second statement %+v", st[1].Tokens)
	}
	if Split(nil) != nil {
		t.Error("nothing")
	}
}

func TestSyntaxErrors(t *testing.T) {
	for _, src := range []string{"MOVE (1 2", "TEXT 'open", "MOVE (1 x)"} {
		_, err := Lex(src)
		var se *SyntaxError
		if !errors.As(err, &se) || se.Error() == "" {
			t.Errorf("%q: %v", src, err)
		}
	}
	if _, err := Match("", []string{"A"}); err == nil {
		t.Error("empty keyword")
	}
	if _, err := Match("C", []string{"CHANGE", "CIRCLE"}); err == nil {
		t.Error("ambiguous")
	}
	if k, _ := Match("cir", []string{"CHANGE", "CIRCLE"}); k != "CIRCLE" {
		t.Error("abbreviation")
	}
}
