package mcp

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"testing"
)

// labelOf finds a label in a labels or silkscreen result.
func labelOf(t *testing.T, r map[string]any, part, text string) map[string]any {
	t.Helper()
	for _, x := range r["labels"].([]any) {
		l := x.(map[string]any)
		if l["part"] == part && l["text"] == text {
			return l
		}
	}
	t.Fatalf("no label %s %s in %v", part, text, r["labels"])
	return nil
}

func hits(l map[string]any) map[string]bool {
	out := map[string]bool{}
	ov, _ := l["overlaps"].([]any)
	for _, x := range ov {
		h := x.(map[string]any)
		name, _ := h["name"].(string)
		part, _ := h["part"].(string)
		out[h["kind"].(string)] = true
		out[h["kind"].(string)+" "+part+" "+name] = true
	}
	return out
}

func box(l map[string]any) (x1, y1, x2, y2 float64) {
	b := l["bounds"].([]any)
	return b[0].(float64), b[1].(float64), b[2].(float64), b[3].(float64)
}

func labelBoard(t *testing.T) (*client, string, string) {
	c := newTestServer(t)
	c.testLibrary()
	sch, brd := boardPair(t, c, "lab")
	c.must("set_outline", map[string]any{"path": brd, "width": 100, "height": 80})
	c.must("place", map[string]any{"path": brd, "moves": []any{
		map[string]any{"name": "U1", "x": 30, "y": 40},
		map[string]any{"name": "R1", "x": 60, "y": 50},
		map[string]any{"name": "R2", "x": 60, "y": 30},
	}})
	return c, sch, brd
}

func TestSilkscreenListsLabels(t *testing.T) {
	c, _, brd := labelBoard(t)
	r := c.must("silkscreen", map[string]any{"path": brd})
	name := labelOf(t, r, "U1", "NAME")
	if name["shows"] != "U1" || name["layer"].(float64) != 25 || name["printed"] != true || name["side"] != "top" {
		t.Errorf("U1 NAME: %v", name)
	}
	// The package's >NAME is at (-0.2 0.2) inch: (24.92 45.08) on the board.
	if math.Abs(name["x"].(float64)-24.92) > 0.01 || math.Abs(name["y"].(float64)-45.08) > 0.01 {
		t.Errorf("U1 NAME at %v %v", name["x"], name["y"])
	}
	x1, y1, x2, y2 := box(name)
	// Two letters 1.778 mm high (the default size): about 2.5 by 1.8 mm, from the origin up and right.
	if x1 < 24.8 || y1 < 45 || x2-x1 < 1.5 || x2-x1 > 4 || y2-y1 < 1.2 || y2-y1 > 2.5 {
		t.Errorf("U1 NAME bounds %v", name["bounds"])
	}
	value := labelOf(t, r, "U1", "VALUE")
	if value["layer"].(float64) != 27 || value["printed"] != false {
		t.Errorf("U1 VALUE on tValues is not printed by the default CAM job: %v", value)
	}
	// U1's NAME and VALUE; the resistors' package has only a NAME.
	if r["total"].(float64) != 4 {
		t.Errorf("total %v", r["total"])
	}
	// Only some parts; a part that does not exist.
	r = c.must("silkscreen", map[string]any{"path": brd, "parts": []any{"R1"}})
	for _, x := range r["labels"].([]any) {
		if x.(map[string]any)["part"] != "R1" {
			t.Errorf("not R1: %v", x)
		}
	}
	c.fails("silkscreen", map[string]any{"path": brd, "parts": []any{"R99"}})
	c.fails("silkscreen", map[string]any{"path": brd, "clearance": -1})
}

func TestLabelsSet(t *testing.T) {
	c, _, brd := labelBoard(t)
	r := c.must("labels", map[string]any{"path": brd, "labels": []any{
		map[string]any{"part": "R1", "x": 70, "y": 60, "align": "center", "size": 1.0, "ratio": 15, "rotation": 90},
		map[string]any{"part": "R1", "text": "VALUE", "layer": 25, "x": 70, "y": 40, "align": "center"},
	}})
	l := labelOf(t, r, "R1", "NAME")
	if l["smashed"] != true || l["x"].(float64) != 70 || l["y"].(float64) != 60 || l["rotation"].(float64) != 90 ||
		l["size"].(float64) != 1 || l["ratio"].(float64) != 15 || l["align"] != "center" {
		t.Errorf("R1 NAME: %v", l)
	}
	// Centered and turned: the box is around (70 60) and taller than wide.
	x1, y1, x2, y2 := box(l)
	if math.Abs((x1+x2)/2-70) > 0.3 || math.Abs((y1+y2)/2-60) > 0.3 || y2-y1 <= x2-x1 {
		t.Errorf("R1 NAME bounds %v", l["bounds"])
	}
	v := labelOf(t, r, "R1", "VALUE")
	if v["layer"].(float64) != 25 || v["printed"] != true || v["shows"] != "1k" {
		t.Errorf("R1 VALUE: %v", v)
	}
	// Only the parts changed are returned.
	for _, x := range r["labels"].([]any) {
		if x.(map[string]any)["part"] != "R1" {
			t.Errorf("not R1: %v", x)
		}
	}
	// One UNDO step takes it all back.
	c.must("run", map[string]any{"path": brd, "commands": "UNDO;"})
	l = labelOf(t, c.must("silkscreen", map[string]any{"path": brd, "parts": []any{"R1"}}), "R1", "NAME")
	if l["x"].(float64) == 70 || l["size"].(float64) == 1 {
		t.Errorf("after UNDO: %v", l)
	}
}

func TestLabelsOverlaps(t *testing.T) {
	c, _, brd := labelBoard(t)
	// R1's name right on U1's pad 1 (26.19 36.19).
	r := c.must("labels", map[string]any{"path": brd, "labels": []any{
		map[string]any{"part": "R1", "x": 26.19, "y": 36.19, "align": "center"}}})
	h := hits(labelOf(t, r, "R1", "NAME"))
	if !h["pad U1 1"] || r["overlapping"].(float64) < 1 {
		t.Errorf("on U1's pad 1: %v", h)
	}
	// Across U1's outline, between its pads.
	r = c.must("labels", map[string]any{"path": brd, "labels": []any{
		map[string]any{"part": "R1", "x": 30, "y": 42.54, "align": "center", "size": 1}}})
	if h := hits(labelOf(t, r, "R1", "NAME")); !h["outline U1 "] || h["pad"] {
		t.Errorf("on U1's outline: %v", h)
	}
	// On U1's name: label against label.
	r = c.must("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "R1", "x": 25, "y": 45.2}}})
	if h := hits(labelOf(t, r, "R1", "NAME")); !h["label U1 NAME"] {
		t.Errorf("on U1's name: %v", h)
	}
	// Over the board's edge, and outside the board.
	r = c.must("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "R1", "x": 99, "y": 40, "align": "bottom-left"}}})
	if h := hits(labelOf(t, r, "R1", "NAME")); !h["board_edge"] || !h["outside_board"] {
		t.Errorf("on the edge: %v", h)
	}
	r = c.must("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "R1", "x": 120, "y": 40}}})
	if h := hits(labelOf(t, r, "R1", "NAME")); !h["outside_board"] {
		t.Errorf("outside: %v", h)
	}
	// A via under it.
	c.must("run", map[string]any{"path": brd, "commands": "VIA 'GND' (80mm 20mm);"})
	r = c.must("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "R1", "x": 80, "y": 20, "align": "center"}}})
	if h := hits(labelOf(t, r, "R1", "NAME")); !h["via  GND"] {
		t.Errorf("on a via: %v", h)
	}
	// In the clear; then a clearance reaches the via 2.7 mm away.
	r = c.must("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "R1", "x": 80, "y": 23, "align": "bottom-center", "size": 1}}})
	if l := labelOf(t, r, "R1", "NAME"); l["overlaps"] != nil {
		t.Errorf("in the clear: %v", l["overlaps"])
	}
	l := labelOf(t, c.must("silkscreen", map[string]any{"path": brd, "parts": []any{"R1"}, "clearance": 3}), "R1", "NAME")
	if h := hits(l); !h["via"] {
		t.Errorf("with clearance 3: %v", h)
	}
	// problems_only lists only labels that overlap something.
	s := c.must("silkscreen", map[string]any{"path": brd, "problems_only": true})
	for _, x := range s["labels"].([]any) {
		if x.(map[string]any)["overlaps"] == nil {
			t.Errorf("no overlaps: %v", x)
		}
	}
	if len(s["labels"].([]any)) != int(s["overlapping"].(float64)) {
		t.Errorf("problems_only %d labels, overlapping %v", len(s["labels"].([]any)), s["overlapping"])
	}
}

func TestLabelsBottomHiddenAndMoves(t *testing.T) {
	c, sch, brd := labelBoard(t)
	r := c.must("labels", map[string]any{"path": brd, "labels": []any{
		map[string]any{"part": "R2", "layer": 26, "x": 60, "y": 20},
		map[string]any{"part": "U1", "text": "VALUE", "visible": false},
	}})
	l := labelOf(t, r, "R2", "NAME")
	if l["side"] != "bottom" || l["mirror"] != true || l["printed"] != true {
		t.Errorf("R2 NAME on bNames: %v", l)
	}
	v := labelOf(t, r, "U1", "VALUE")
	if v["visible"] != false || v["printed"] != false || v["bounds"] != nil {
		t.Errorf("U1 VALUE hidden: %v", v)
	}
	// A pad of the top side does not count for a bottom label, but a
	// through-hole pad is on both sides.
	r = c.must("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "R2", "x": 26.19, "y": 36.19, "align": "center"}}})
	if h := hits(labelOf(t, r, "R2", "NAME")); !h["pad U1 1"] || h["outline"] || h["label"] {
		t.Errorf("bottom label on a through-hole pad: %v", h)
	}
	// Shown again.
	r = c.must("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "U1", "text": "VALUE", "visible": true}}})
	if v := labelOf(t, r, "U1", "VALUE"); v["visible"] != true || v["bounds"] == nil {
		t.Errorf("U1 VALUE shown: %v", v)
	}
	// Labels move with their part.
	c.must("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "R1", "x": 65, "y": 55}}})
	c.must("place", map[string]any{"path": brd, "moves": []any{map[string]any{"name": "R1", "x": 70, "y": 50}}})
	l = labelOf(t, c.must("silkscreen", map[string]any{"path": brd, "parts": []any{"R1"}}), "R1", "NAME")
	if l["x"].(float64) != 75 || l["y"].(float64) != 55 {
		t.Errorf("R1 NAME after place: %v %v", l["x"], l["y"])
	}
	// Saved and opened again: the same.
	c.must("save", map[string]any{"path": sch})
	c.must("close", map[string]any{"path": sch})
	c.must("open", map[string]any{"path": sch})
	l = labelOf(t, c.must("silkscreen", map[string]any{"path": brd, "parts": []any{"R1"}}), "R1", "NAME")
	if l["x"].(float64) != 75 || l["y"].(float64) != 55 || l["smashed"] != true {
		t.Errorf("R1 NAME after save and open: %v", l)
	}
}

func TestLabelsRefused(t *testing.T) {
	c, _, brd := labelBoard(t)
	for _, bad := range []map[string]any{
		{"part": "R99"},
		{"part": "R1", "ratio": 50},
		{"part": "R1", "size": 0},
		{"part": "R1", "size": 500},
		{"part": "R1", "align": "middle"},
		{"part": "R1", "layer": 77},
		{"part": "R1", "x": 10},
		{"part": "R1", "x": 1e9, "y": 0},
		{"part": "R1", "text": "PARTNUMBER"},
	} {
		// The first label is fine: nothing changes when another is wrong.
		c.fails("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "U1", "x": 1, "y": 1}, bad}})
	}
	if l := labelOf(t, c.must("silkscreen", map[string]any{"path": brd, "parts": []any{"U1"}}), "U1", "NAME"); l["x"].(float64) == 1 {
		t.Errorf("U1 changed by a refused call: %v", l)
	}
	c.fails("labels", map[string]any{"path": brd, "labels": []any{}})
	sch := c.path("lab.sch")
	c.fails("labels", map[string]any{"path": sch, "labels": []any{map[string]any{"part": "R1"}}})
	c.fails("silkscreen", map[string]any{"path": sch})
	// An attribute the package has no text for is added where asked.
	r := c.must("labels", map[string]any{"path": brd, "labels": []any{map[string]any{"part": "R1", "text": "PACKAGE", "x": 70, "y": 70}}})
	if l := labelOf(t, r, "R1", "PACKAGE"); l["shows"] == "" || l["bounds"] == nil {
		t.Errorf("R1 PACKAGE: %v", l)
	}
}

// The guide's silkscreen examples work as written.
func TestGuideSilkscreenExamples(t *testing.T) {
	c, _, brd := labelBoard(t)
	_, _, text := guideSections()
	sec := strings.ReplaceAll(text["silkscreen"], "\n  ", " ")
	exs := regexp.MustCompile("`(\\{[^`]*\\})`").FindAllStringSubmatch(sec, -1)
	if len(exs) < 2 {
		t.Fatalf("%d examples", len(exs))
	}
	for _, m := range exs {
		var args map[string]any
		if err := json.Unmarshal([]byte(m[1]), &args); err != nil {
			t.Fatalf("%s: %v", m[1], err)
		}
		args["path"] = brd
		r := c.must("labels", args)
		for _, l := range args["labels"].([]any) {
			want := l.(map[string]any)
			text, _ := want["text"].(string)
			if text == "" {
				text = "NAME"
			}
			got := labelOf(t, r, want["part"].(string), text)
			if got["x"] != want["x"] || got["y"] != want["y"] {
				t.Errorf("%s: %v", m[1], got)
			}
		}
	}
	if s := c.must("silkscreen", map[string]any{"path": brd, "problems_only": true}); s["overlapping"].(float64) != 0 {
		t.Errorf("the guide's examples overlap: %v", s["labels"])
	}
}
