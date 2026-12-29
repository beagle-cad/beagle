package editor

import (
	"beagle/internal/testfix"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

func TestProperties(t *testing.T) {
	dir := t.TempDir()
	b, err := os.ReadFile(testfix.Path(testfix.Pick("TestProperties/board", "../../sample/{base}.brd")))
	if err != nil {
		t.Skip("no sample drawings")
	}
	p := filepath.Join(dir, "x.brd")
	os.WriteFile(p, b, 0o644)
	e, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	e.Exec("GRID MM;")
	var w *eagle.Wire
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if x, ok := it.(*eagle.Wire); ok && x.Layer == 1 {
				w = x
				break
			}
		}
		if w != nil {
			break
		}
	}
	if w == nil {
		t.Skip("no top wire")
	}
	old := w.Width
	r := Ref{Obj: w}
	if err := e.SetProperties(r, map[string]string{"Width": "0.5", "Layer": "16"}); err != nil {
		t.Fatal(err)
	}
	if w.Width.MM() != 0.5 || w.Layer != 16 {
		t.Fatalf("width %v layer %d", w.Width, w.Layer)
	}
	if err := e.Exec("UNDO;"); err != nil {
		t.Fatal(err)
	}
	// UNDO restores a snapshot: find the wire again by its old state.
	found := false
	for _, s := range e.File.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if x, ok := it.(*eagle.Wire); ok && x.X1 == w.X1 && x.Y1 == w.Y1 && x.X2 == w.X2 && x.Y2 == w.Y2 {
				found = x.Width == old && x.Layer == 1
			}
		}
	}
	if !found {
		t.Error("UNDO didn't restore the wire")
	}
	// Names go through NAME.
	var el *eagle.Element
	for _, x := range e.File.Drawing.Board.Elements.Elements {
		if x.Name == "R1" {
			el = x
		}
	}
	if el == nil {
		t.Skip("no R1")
	}
	if err := e.SetProperties(Ref{Obj: el}, map[string]string{"Name": "R99"}); err != nil {
		t.Fatal(err)
	}
	if el.Name != "R99" {
		t.Errorf("name %s", el.Name)
	}
	if err := e.SetProperties(Ref{Obj: el}, map[string]string{"Layer": "x"}); err != nil {
		t.Errorf("unknown property should be ignored: %v", err)
	}
	if err := e.SetProperties(Ref{Obj: w}, map[string]string{"Width": "abc"}); err == nil {
		t.Error("bad width accepted")
	}
}

// A part's Position, Angle and Mirror change it as MOVE, ROTATE and
// MIRROR would: the nets on its pins follow.
func TestPartPlacementProperties(t *testing.T) {
	e := openBase(t, "{base}.sch")
	in := e.File.Drawing.Schematic.Sheets.Sheets[0].Instances.Instances[0]
	r, ok := e.findByName(in.Part)
	if !ok {
		t.Fatal("part not found")
	}
	var names []string
	for _, p := range e.Properties(r) {
		names = append(names, p.Name)
	}
	if got := strings.Join(names[:1], ","); got != "Name" {
		t.Errorf("properties start %v", names)
	}
	// The grid first: undo does not take it back.
	if err := e.Exec("GRID INCH 0.1;"); err != nil {
		t.Fatal(err)
	}
	ref := drawingBytes(e)
	x := in.X.MM()/25.4 + 0.5
	pos := strconv.FormatFloat(x, 'f', -1, 64) + " " + strconv.FormatFloat(in.Y.MM()/25.4, 'f', -1, 64)
	if err := e.Exec("MOVE " + in.Part + " (" + pos + ");"); err != nil {
		t.Fatal(err)
	}
	moved := drawingBytes(e)
	e.Undo()
	if drawingBytes(e) != ref {
		t.Fatal("undo")
	}
	r, _ = e.findByName(in.Part)
	if err := e.SetProperties(r, map[string]string{"Position": pos}); err != nil {
		t.Fatal(err)
	}
	if drawingBytes(e) != moved {
		t.Error("Position differs from MOVE")
	}
}
