package editor

import (
	"beagle/internal/testfix"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func drawingBytes(e *Editor) string {
	var b bytes.Buffer
	eagle.Write(&b, e.File.Eagle)
	return b.String()
}

// A live MOVE shows the element and its tracks where the drop puts them,
// and Esc brings the drawing back unchanged.
func TestLiveMove(t *testing.T) {
	for _, name := range []string{testfix.Name("{base}.brd"), testfix.Name("{base}.sch")} {
		e := openBase(t, name)
		orig := drawingBytes(e)
		var part string
		var at geom.Pt
		if b := e.File.Drawing.Board; b != nil {
			el := b.Elements.Elements[0]
			part, at = el.Name, pt(el.X, el.Y)
		} else {
			in := e.File.Drawing.Schematic.Sheets.Sheets[0].Instances.Instances[0]
			part, at = in.Part+in.Gate, pt(in.X, in.Y)
			if len(e.File.Drawing.Schematic.Parts.Parts) > 0 {
				part = in.Part
			}
		}
		if err := e.Exec("MOVE " + part); err != nil {
			t.Fatal(err)
		}
		to := at.Add(geom.Pt{X: 5.08, Y: 2.54})
		e.Hover(to, false)
		if drawingBytes(e) == orig {
			t.Fatalf("%s: hover did not move %s", name, part)
		}
		e.Cancel()
		if drawingBytes(e) != orig {
			t.Fatalf("%s: Esc did not restore the drawing", name)
		}

		if err := e.Exec("MOVE " + part); err != nil {
			t.Fatal(err)
		}
		e.Hover(to.Add(geom.Pt{X: 2.54}), false)
		e.Hover(to, false)
		live := drawingBytes(e)
		if err := e.MouseClick(to, false, false, false, false); err != nil {
			t.Fatal(err)
		}
		if got := drawingBytes(e); got != live {
			t.Errorf("%s: the drop differs from the live view", name)
		}
		if !e.Undo() || drawingBytes(e) != orig {
			t.Errorf("%s: undo did not restore the drawing", name)
		}
	}
}

// GROUP: Left&Drag defines a rectangular group, Shift adds, Ctrl+Left
// toggles one object; MOVE: Ctrl+Right&Drag moves the group at once.
func TestGroupDrag(t *testing.T) {
	e := openBase(t, "{base}.brd")
	el := e.File.Drawing.Board.Elements.Elements[0]
	p := pt(el.X, el.Y)
	if err := e.Exec("GROUP"); err != nil {
		t.Fatal(err)
	}
	a, b := p.Add(geom.Pt{X: -0.3, Y: -0.3}), p.Add(geom.Pt{X: 0.3, Y: 0.3})
	e.MouseClick(a, false, false, false, false)
	if err := e.MouseDrag(a, b, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	inGroup := func() bool {
		for _, g := range e.Group {
			if g.Obj == any(el) {
				return true
			}
		}
		return false
	}
	if !inGroup() {
		t.Fatalf("drag rectangle did not group %s (%d objects)", el.Name, len(e.Group))
	}
	n := len(e.Group)
	if err := e.Exec(";"); err != nil {
		t.Fatal(err)
	}
	if len(e.Group) != n {
		t.Fatal("the semicolon after a drag cleared the group")
	}
	// Ctrl+Left toggles the element out and back in.
	e.MouseClick(p, false, false, true, false)
	if inGroup() {
		t.Fatal("ctrl+click did not take the element out of the group")
	}
	e.MouseClick(p, false, false, true, false)
	if !inGroup() {
		t.Fatal("ctrl+click did not put the element back")
	}

	// Ctrl+Right&Drag in MOVE moves the group.
	if err := e.Exec("MOVE"); err != nil {
		t.Fatal(err)
	}
	to := p.Add(geom.Pt{X: 2.54, Y: 0})
	e.MouseClick(p, true, false, true, false)
	e.Hover(to, false)
	if err := e.MouseDrag(p, to, true, false, true, false); err != nil {
		t.Fatal(err)
	}
	if got := pt(e.File.Drawing.Board.Elements.Elements[0].X, e.File.Drawing.Board.Elements.Elements[0].Y); !got.Eq(e.Snap(to, false).Sub(e.Snap(p, false)).Add(p), 1e-6) {
		t.Errorf("group moved to %v, want %v", got, to)
	}
	if e.Attached() {
		t.Error("the group is still attached after the drag")
	}
}

// Picks use the mouse position, so an off-grid object can be clicked.
func TestPickOffGrid(t *testing.T) {
	e := openBase(t, "{base}.brd")
	if err := e.Exec("GRID MM 5; MOVE"); err != nil {
		t.Fatal(err)
	}
	el := e.File.Drawing.Board.Elements.Elements[0]
	p := pt(el.X, el.Y).Add(geom.Pt{X: 0.01})
	e.PickTol = 0.2
	e.MouseClick(p, false, false, false, false)
	if !e.Attached() {
		t.Fatalf("clicking %s at %v did not pick it on a 5 mm grid", el.Name, p)
	}
}

// All libraries in the library path are in use without USE, including
// those one folder down (Eagle's managed libraries), and ADD x@lib reads
// only that library.
func TestLibrariesInPath(t *testing.T) {
	src, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/beagle-test.lbr"))
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skip("test library not present")
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "lib_1"), 0o755)
	os.WriteFile(filepath.Join(dir, "lib_1", "beagle-test.lbr"), data, 0o644)
	e := openBase(t, "empty.brd")
	e.Settings.LibraryPath = []string{dir}
	if got := e.Settings.UsedLibraryFiles(); len(got) != 1 {
		t.Fatalf("libraries in use: %v", got)
	}
	if err := e.Exec("GRID MM; ADD R0805@beagle-test (10 10);"); err != nil {
		t.Fatal(err)
	}
	if n := len(e.File.Drawing.Board.Elements.Elements); n != 1 {
		t.Fatalf("%d elements after ADD", n)
	}
	li := IndexLibrary(filepath.Join(dir, "lib_1", "beagle-test.lbr"))
	if li.Err != nil || len(li.Packages) == 0 {
		t.Fatalf("index: %v, %d packages", li.Err, len(li.Packages))
	}
}

func TestMatchWords(t *testing.T) {
	for _, c := range []struct {
		pat, name, desc string
		want            bool
	}{
		{"74* nand", "7400N", "Quad 2-input NAND gate", true},
		{"74* nand", "4011", "Quad 2-input NAND gate", false},
		{"nand", "7400N", "Quad 2-input <b>NAND</b> gate", true},
		// Eagle's: a word is the whole name, or a whole word.
		{"7400", "SN7400N", "", false},
		{"*7400*", "SN7400N", "", true},
		{"r-us", "R-US_0207/10", "RESISTOR", false},
		{"r-us*", "R-US_0207/10", "RESISTOR", true},
		{"ca", "L-59EGW-CA", "LED, common anode (L-59EGW-CA)", true},
	} {
		if got := MatchWords(SearchWords(c.pat), c.name, c.desc, true); got != c.want {
			t.Errorf("%q on %q: %v", c.pat, c.name, got)
		}
	}
}

// ADD shows the part at the cursor before it is placed; Esc takes the
// preview away and a click places it for real.
func TestAddPreview(t *testing.T) {
	e := openBase(t, "{base}.sch")
	useTestLibrary(t, e)
	e.Exec("GRID MM;")
	orig := drawingBytes(e)
	parts := func() int { return len(e.File.Drawing.Schematic.Parts.Parts) }
	n := parts()
	if err := e.Exec("ADD R@beagle-test"); err != nil {
		t.Fatal(err)
	}
	e.Hover(geom.Pt{X: 20, Y: 20}, false)
	if parts() != n+1 {
		t.Fatalf("no part shown at the cursor (%d parts)", parts())
	}
	e.Cancel()
	if drawingBytes(e) != orig {
		t.Fatal("Esc left the preview in the drawing")
	}
	e.Hover(geom.Pt{X: 20, Y: 20}, false)
	if err := e.MouseClick(geom.Pt{X: 20, Y: 20}, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	if parts() != n+1 {
		t.Fatalf("%d parts after the click, want %d", parts(), n+1)
	}
	e.Hover(geom.Pt{X: 30, Y: 20}, false)
	if parts() != n+2 {
		t.Fatalf("the next part is not shown (%d parts)", parts())
	}
	e.Cancel()
	if parts() != n+1 {
		t.Fatalf("%d parts after Esc, want %d", parts(), n+1)
	}
}

// SHOW: a click shows the net alone, in the schematic and the board; the
// net shown before goes dark in both. Ctrl+click adds, and takes away.
func TestShowReplaces(t *testing.T) {
	e := openPair(t)
	b := e.Pair
	// The first wire of two different nets.
	var nets []*eagle.Net
	var at []geom.Pt
	for _, n := range e.File.Drawing.Schematic.Sheets.Sheets[0].Nets.Nets {
		for _, s := range n.Segments {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && len(nets) < 2 && (len(nets) == 0 || nets[0] != n) {
					nets = append(nets, n)
					at = append(at, pt(w.X1, w.Y1).Add(pt(w.X2, w.Y2)).Scale(0.5))
				}
			}
		}
	}
	if len(nets) < 2 {
		t.Skip("pair.sch has fewer than two nets")
	}
	shown := func(x *Editor, name string) bool {
		if s := x.signalNamed(name); s != nil {
			for _, o := range x.Highlight.Objs {
				for _, it := range s.Items {
					if any(it) == o {
						return true
					}
				}
			}
			return false
		}
		for _, o := range x.Highlight.Objs {
			for _, sg := range nets[0].Segments {
				for _, it := range sg.Items {
					if any(it) == o && name == nets[0].Name {
						return true
					}
				}
			}
			for _, sg := range nets[1].Segments {
				for _, it := range sg.Items {
					if any(it) == o && name == nets[1].Name {
						return true
					}
				}
			}
		}
		return false
	}
	e.PickTol = 0.5
	if err := e.Exec("SHOW"); err != nil {
		t.Fatal(err)
	}
	e.MouseClick(at[0], false, false, false, false)
	e.MouseClick(at[1], false, false, false, false)
	for _, x := range []*Editor{e, b} {
		if shown(x, nets[0].Name) {
			t.Errorf("%s: %s still shown after showing %s", x.Kind, nets[0].Name, nets[1].Name)
		}
		if !shown(x, nets[1].Name) && (x == e || b.signalNamed(nets[1].Name) != nil) {
			t.Errorf("%s: %s not shown", x.Kind, nets[1].Name)
		}
	}
	// Ctrl+click adds the first net, and a second Ctrl+click takes it away.
	e.MouseClick(at[0], false, false, true, false)
	if !shown(e, nets[0].Name) || !shown(e, nets[1].Name) {
		t.Error("ctrl+click did not add the net")
	}
	e.MouseClick(at[0], false, false, true, false)
	if shown(e, nets[0].Name) || !shown(e, nets[1].Name) {
		t.Error("ctrl+click did not take the net away")
	}
}
