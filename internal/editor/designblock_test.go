package editor

import (
	"beagle/internal/testfix"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// TestDesignBlockAttributes: the automatic attributes of the pair's
// board are Eagle 9.6.1's (its Generate Design Block dialog; the size is
// in the grid's unit, mm for the synthetic pair).
func TestDesignBlockAttributes(t *testing.T) {
	e := openBase(t, "{base}.brd")
	b, err := e.DesignBlock()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, a := range b.Attributes {
		got[a.Name] = a.Value
	}
	want := map[string]string{"AIRWIRES": "YES", "BOARDSIZE": testfix.Pick("TestDesignBlockAttributes/size", "100 x 80 mm"), "LAYERS": "2: 1, 16"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func names(e *Editor) (parts, elements map[string]bool) {
	parts, elements = map[string]bool{}, map[string]bool{}
	for _, x := range []*Editor{e, e.Pair} {
		d := x.File.Drawing
		if d.Schematic != nil && d.Schematic.Parts != nil {
			for _, p := range d.Schematic.Parts.Parts {
				parts[p.Name] = true
			}
		}
		if d.Board != nil && d.Board.Elements != nil {
			for _, el := range d.Board.Elements.Elements {
				elements[el.Name] = true
			}
		}
	}
	return
}

// TestDesignBlockWriteAndPaste: WRITE DBL writes a pair as a design block
// in the design block directory; PASTE DBL from the schematic adds its
// sheets and its board, under the same new names in both.
func TestDesignBlockWriteAndPaste(t *testing.T) {
	dir := t.TempDir()
	src := openPair(t)
	src.Settings.DblPath = []string{dir}
	if err := src.Exec("WRITE DBL amp;"); err != nil {
		t.Fatal(err)
	}
	b, err := eagle.ReadDesignBlockFile(filepath.Join(dir, "amp.dbl"))
	if err != nil {
		t.Fatal(err)
	}
	if b.Schematic() == nil || b.Board() == nil {
		t.Fatalf("drawings: %d", len(b.Drawings))
	}
	if _, ok := b.Attribute("LAYERS"); !ok {
		t.Error("no LAYERS attribute")
	}

	e := openPair(t)
	e.Settings.DblPath = []string{dir}
	parts0, els0 := names(e)
	sheets0 := len(e.File.Drawing.Schematic.Sheets.Sheets)
	if err := e.Exec("PASTE DBL amp;"); err != nil {
		t.Fatal(err)
	}
	parts, els := names(e)
	if len(parts) != 2*len(parts0) {
		t.Fatalf("parts %d, was %d", len(parts), len(parts0))
	}
	if got := len(e.File.Drawing.Schematic.Sheets.Sheets); got != 2*sheets0 {
		t.Errorf("sheets %d, was %d", got, sheets0)
	}
	if len(els) != 2*len(els0) {
		t.Fatalf("elements %d, was %d", len(els), len(els0))
	}
	for n := range els {
		if !parts[n] {
			t.Errorf("element %s has no part", n)
		}
	}
	if !e.Pair.Dirty() {
		t.Error("the board isn't modified")
	}

	// A one-sheet block clicked into the schematic: into the current
	// sheet.
	sheets1 := len(e.File.Drawing.Schematic.Sheets.Sheets)
	if err := e.Exec("PASTE DBL amp (50 50);"); err != nil {
		t.Fatal(err)
	}
	if p3, _ := names(e); len(p3) != 3*len(parts0) || len(e.File.Drawing.Schematic.Sheets.Sheets) != sheets1 {
		t.Fatalf("clicked: parts %d, sheets %d (was %d)", len(p3), len(e.File.Drawing.Schematic.Sheets.Sheets), sheets1)
	}
	_, els = names(e)

	// From the board: its board waits for the click.
	be := e.Pair
	if err := be.Exec("PASTE DBL amp"); err != nil {
		t.Fatal(err)
	}
	if _, els2 := names(e); len(els2) != len(els) {
		t.Fatal("pasted before the click")
	}
	if err := be.Exec("(50 50);"); err != nil {
		t.Fatal(err)
	}
	if _, els2 := names(e); len(els2) != 4*len(els0) {
		t.Fatalf("elements %d after the click", len(els2))
	}
	if err := e.Exec("PASTE DBL nosuch;"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("a missing block: %v", err)
	}
}

// TestSelectionBlock: Save Selection as Design Block's checks and block:
// a whole schematic group passes and carries its parts; the board side
// follows with GroupCounterparts; part of a net segment is refused with
// Eagle's message.
func TestSelectionBlock(t *testing.T) {
	e := openPair(t)
	if err := e.Exec("GROUP ALL;"); err != nil {
		t.Fatal(err)
	}
	if p := e.SelectionProblems(); len(p) > 0 {
		t.Fatalf("problems: %v", p)
	}
	e.GroupCounterparts()
	if len(e.Pair.Group) == 0 {
		t.Fatal("nothing selected in the board")
	}
	b, err := e.SelectionBlock()
	if err != nil {
		t.Fatal(err)
	}
	parts0, els0 := names(e)
	if b.Schematic() == nil || b.Board() == nil {
		t.Fatalf("drawings %d", len(b.Drawings))
	}
	if n := len(b.Schematic().Schematic.Parts.Parts); n != len(parts0) {
		t.Errorf("block parts %d, want %d", n, len(parts0))
	}
	if n := len(b.Board().Board.Elements.Elements); n != len(els0) {
		t.Errorf("block elements %d, want %d", n, len(els0))
	}
	// One wire of a net segment with more.
	var keep []groupItem
	for _, g := range e.Group {
		drawn := 0
		if g.Seg != nil {
			for _, it := range g.Seg.Items {
				if _, pin := it.(*eagle.Pinref); !pin {
					drawn++
				}
			}
		}
		if _, ok := g.Obj.(*eagle.Wire); ok && drawn > 1 {
			keep = append(keep, g)
			break
		}
	}
	if len(keep) == 0 {
		t.Skip("no net segment with several wires")
	}
	e.Group = keep
	p := e.SelectionProblems()
	if len(p) != 1 || !strings.Contains(p[0], "is only partially included in the selection.") {
		t.Errorf("problems %v", p)
	}
}

// TestEditDesignBlock: a design block opens as a linked pair of editors;
// WRITE name saves both back as a block with its description.
func TestEditDesignBlock(t *testing.T) {
	dir := t.TempDir()
	src := openPair(t)
	src.Settings.DblPath = []string{dir}
	path := filepath.Join(dir, "amp.dbl")
	if _, err := src.SaveDesignBlock(mustBlock(t, src), path, "<b>Amp</b>", []eagle.BlockAttribute{{Name: "FUNCTION", Value: "gain"}}); err != nil {
		t.Fatal(err)
	}
	e, err := OpenDesignBlock(path)
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = src.Settings
	if e.Kind != Board || e.Pair == nil || e.Pair.Block != e.Block {
		t.Fatalf("kind %v pair %v", e.Kind, e.Pair != nil)
	}
	if e.Block.Description != "<b>Amp</b>" || len(e.Block.Attributes) != 1 {
		t.Fatalf("info %+v", e.Block)
	}
	if err := e.Pair.Exec("GRID MM;"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "amp2.dbl")
	if err := e.Exec("WRITE '" + filepath.ToSlash(out) + "';"); err != nil {
		t.Fatal(err)
	}
	b, err := eagle.ReadDesignBlockFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if b.Schematic() == nil || b.Board() == nil || b.Description != "<b>Amp</b>" {
		t.Fatalf("saved: %d drawings, %q", len(b.Drawings), b.Description)
	}
	if v, _ := b.Attribute("FUNCTION"); v != "gain" {
		t.Errorf("FUNCTION %q", v)
	}
	if err := ModifyDesignBlock(out, "new", nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := eagle.ReadDesignBlockFile(out); b.Description != "new" || len(b.Drawings) != 2 {
		t.Errorf("modified: %q %d", b.Description, len(b.Drawings))
	}
}

func mustBlock(t *testing.T, e *Editor) *eagle.DesignBlock {
	t.Helper()
	b, err := e.DesignBlock()
	if err != nil {
		t.Fatal(err)
	}
	return b
}
