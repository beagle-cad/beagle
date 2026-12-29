package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
)

// openBase opens a copy of a drawing of testdata/parity/base; "{base}.brd"
// and "{base}.sch" are the pair's (see testfix.Path).
func openBase(t *testing.T, name string) *Editor {
	t.Helper()
	f, err := eagle.ReadFile(testfix.Path("../../testdata/parity/base/" + name))
	if err != nil {
		t.Skipf("base file: %v", err)
	}
	// In a temp folder: what the editor writes next to the drawing (AUTO's
	// .pro, backups) stays out of the repo.
	e, err := New(f, filepath.Join(t.TempDir(), testfix.Name(name)))
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	return e
}

func TestNormalizeKey(t *testing.T) {
	for in, want := range map[string]string{"f7": "F7", "a+f7": "A+F7", "ac+r": "CA+R", "cs+z": "SC+Z", "A+BS": "A+BS"} {
		got, err := NormalizeKey(in)
		if err != nil || got != want {
			t.Errorf("NormalizeKey(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"R", "S+R", "F13", "X+F1", "F07"} {
		if _, err := NormalizeKey(bad); err == nil {
			t.Errorf("NormalizeKey(%q) should fail", bad)
		}
	}
}

func TestAssign(t *testing.T) {
	e := openBase(t, "{base}.brd")
	if err := e.Exec("ASSIGN A+F7 'change layer top; route';"); err != nil {
		t.Fatal(err)
	}
	if c, _ := e.Settings.KeyCommand("a+F7"); c != "change layer top; route" {
		t.Errorf("A+F7 = %q", c)
	}
	if err := e.Exec("ASSIGN CA+R route;"); err != nil {
		t.Fatal(err)
	}
	if c, _ := e.Settings.KeyCommand("AC+R"); c != "route" {
		t.Errorf("CA+R = %q", c)
	}
	if err := e.Exec("ASSIGN A+F7;"); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.Settings.KeyCommand("A+F7"); ok {
		t.Error("A+F7 still assigned")
	}
	if err := e.Exec("ASSIGN R 'move';"); err == nil {
		t.Error("a letter key without modifier should fail")
	}
}

func TestGridAlias(t *testing.T) {
	e := openBase(t, "{base}.brd")
	if err := e.Exec("GRID = Fine mm 0.1 on;"); err != nil {
		t.Fatal(err)
	}
	if got := e.Settings.Aliases["GRID"]["FINE"]; got != "mm 0.1 on" {
		t.Fatalf("alias = %q", got)
	}
	if err := e.Exec("GRID fi;"); err != nil {
		t.Fatal(err)
	}
	g := e.File.Drawing.Grid
	if g.Distance.V != 0.1 || g.Unitdist.V != "mm" {
		t.Errorf("grid after alias: %v %v", g.Distance.V, g.Unitdist.V)
	}
	if err := e.Exec("GRID = fine;"); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.Settings.Aliases["GRID"]["FINE"]; ok {
		t.Error("alias not deleted")
	}
}

func TestBackups(t *testing.T) {
	dir := t.TempDir()
	e := openBase(t, "{base}.brd")
	path := filepath.Join(dir, "x.brd")
	for i := 0; i < 3; i++ {
		if err := e.Save(path); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"x.brd", "x.b#1", "x.b#2"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("missing %s", n)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "x.b#3")); err == nil {
		t.Error("unexpected x.b#3")
	}
	// Safety backup after the interval.
	if err := e.Exec("LAYER 21; LINE (0 0) (10 0);"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	e.AutoBackup(now)
	e.AutoBackup(now.Add(6 * time.Minute))
	safety := filepath.Join(dir, "x.b##")
	if _, err := os.Stat(safety); err != nil {
		t.Fatal("no safety backup")
	}
	if err := e.Save(""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(safety); err == nil {
		t.Error("safety backup not removed after WRITE")
	}
}

func TestPasteTwice(t *testing.T) {
	e := openBase(t, "{base}.sch")
	script := `GRID MM; LAYER 94; LINE (200 200) (210 200);
GROUP (199 199) (211 199) (211 201) (>199 201);
CUT (200 200); PASTE (300 300) (300 310);`
	if err := e.Exec(script); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range e.sheet().Plain.Items {
		if w, ok := it.(*eagle.Wire); ok && w.Layer == 94 && w.X1 == eagle.FromMM(300) {
			n++
		}
	}
	if n != 2 {
		t.Errorf("pasted %d copies, want 2", n)
	}
	if !strings.Contains(strings.Join(CommandNames(), " "), "PASTE") {
		t.Error("PASTE not registered")
	}
}

func TestUse(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"demo.lbr", "trans1.lbr", "trans2.lbr", "other.lbr"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o644)
	}
	e := openBase(t, "{base}.brd")
	e.Settings.LibraryPath = []string{dir}
	if got := e.Settings.UsedLibraryFiles(); len(got) != 4 {
		t.Fatalf("all libraries in the path are in use by default, got %v", got)
	}
	if err := e.Exec("USE -*;"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("USE demo trans*;"); err != nil {
		t.Fatal(err)
	}
	if len(e.Settings.Used) != 3 {
		t.Fatalf("used %v", e.Settings.Used)
	}
	if err := e.Exec("USE -trans1;"); err != nil {
		t.Fatal(err)
	}
	if len(e.Settings.Used) != 2 {
		t.Fatalf("after drop: %v", e.Settings.Used)
	}
	if err := e.Exec("USE -* " + dir + ";"); err != nil {
		t.Fatal(err)
	}
	if len(e.Settings.Used) != 4 {
		t.Fatalf("directory: %v", e.Settings.Used)
	}
	if err := e.Exec("USE nothere;"); err == nil {
		t.Error("missing library should fail")
	}
}

func TestNewDrawing(t *testing.T) {
	for _, k := range []DrawingKind{Schematic, Board, Library} {
		f := NewDrawing(k)
		e, err := New(f, "")
		if err != nil {
			t.Fatal(err)
		}
		e.Settings = NewSettings()
		var script string
		switch k {
		case Library:
			script = "EDIT X.pac; LAYER 21; LINE (0 0) (1 1);"
		default:
			script = "LAYER 94; LINE (0 0) (10 0);"
			if k == Board {
				script = "LAYER 21; LINE (0 0) (10 0);"
			}
		}
		if err := e.Exec(script); err != nil {
			t.Fatalf("%v: %v", k, err)
		}
		var b strings.Builder
		if err := eagle.Write(&b, f.Eagle); err != nil {
			t.Fatal(err)
		}
		g, err := eagle.Read(strings.NewReader(b.String()))
		if err != nil || g.Drawing == nil {
			t.Fatalf("%v: reread: %v", k, err)
		}
	}
}

func TestSettingsSaveLoad(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rc.json")
	s := NewSettings()
	s.Assign["CA+R"] = "route"
	s.Aliases["GRID"] = map[string]string{"FINE": "mm 0.1"}
	s.Used = []string{"x.lbr"}
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	g, err := LoadSettings(p)
	if err != nil {
		t.Fatal(err)
	}
	if g.Assign["CA+R"] != "route" || g.Aliases["GRID"]["FINE"] != "mm 0.1" || len(g.Used) != 1 || g.AutoBackup != s.AutoBackup {
		t.Errorf("round trip: %+v", g)
	}
	if m, _ := LoadSettings(filepath.Join(t.TempDir(), "none.json")); m == nil || m.BackupLevel != 9 {
		t.Error("defaults for a missing file")
	}
}

func TestAliasCurrent(t *testing.T) {
	e := openBase(t, "{base}.brd")
	if err := e.Exec("GRID MM 0.5 2 ON DOTS; GRID = half @; GRID INCH 0.1 1 OFF LINES; GRID half;"); err != nil {
		t.Fatal(err)
	}
	g := e.Grid()
	if g.Distance.V != 0.5 || g.Unitdist.V != "mm" || !g.Display || g.Style != "dots" || g.Multiple != 2 {
		t.Errorf("grid from alias: %+v", g)
	}
	if err := e.Exec("DISPLAY NONE 1 21; DISPLAY = two @; DISPLAY ALL; DISPLAY two;"); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range e.File.Drawing.Layers.Layers {
		if l.Visible {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d layers visible, want 2", n)
	}
}

func TestMiddleClickMirror(t *testing.T) {
	e := openBase(t, "{base}.brd")
	if err := e.Exec("GRID MM; MOVE 'R1'"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.MiddleClick(); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("(30 30);"); err != nil {
		t.Fatal(err)
	}
	var el *eagle.Element
	for _, x := range e.File.Drawing.Board.Elements.Elements {
		if x.Name == "R1" {
			el = x
		}
	}
	if el == nil || el.X != eagle.FromMM(30) {
		t.Fatalf("R1 not moved: %+v", el)
	}
	e2 := openBase(t, "{base}.brd")
	var orig *eagle.Element
	for _, x := range e2.File.Drawing.Board.Elements.Elements {
		if x.Name == "R1" {
			orig = x
		}
	}
	if el.Rot.Mirror == orig.Rot.Mirror {
		t.Errorf("R1 mirror flag not toggled: %v", el.Rot)
	}
	e.Exec("LINE")
	if menu, _ := e.MiddleClick(); !menu {
		t.Error("LINE should offer the layer menu")
	}
}

func TestStartupAndMenu(t *testing.T) {
	e := openBase(t, "beagle-test.lbr")
	e.StartupScript = "ASSIGN F7 'GRID;';\nPAC:\nMENU 'Grid { Fine : GRID MM 0.1; | Coarse : GRID MM 1; }' --- Move 'Show all : DISPLAY ALL;';\nSYM:\nASSIGN F8 'MOVE';\n"
	if err := e.RunStartup(); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.Settings.KeyCommand("F7"); !ok {
		t.Error("global section not run")
	}
	if _, ok := e.Settings.KeyCommand("F8"); ok {
		t.Error("SYM section run in LBR")
	}
	if err := e.Exec("EDIT DIP2.pac;"); err != nil {
		t.Fatal(err)
	}
	m := e.Menu()
	if len(m) != 4 || len(m[0].Sub) != 2 || m[0].Sub[1].Command != "GRID MM 1;" || !m[1].Sep || m[2].MenuCommand() != "Move" || m[3].Text != "Show all" {
		t.Fatalf("menu: %+v", m)
	}
	if e.Active() != "EDIT" {
		t.Errorf("active command after EDIT: %q", e.Active())
	}
	if err := e.Exec("EDIT R.sym;"); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.Settings.KeyCommand("F8"); !ok {
		t.Error("SYM section not run after switching to the symbol editor")
	}
	if e.Dirty() {
		t.Error("startup script made the drawing dirty")
	}
	// The default script parses and runs.
	e2 := openBase(t, "{base}.brd")
	e2.StartupScript = DefaultStartupScript
	if err := e2.RunStartup(); err != nil {
		t.Fatal(err)
	}
	if c, _ := e2.Settings.KeyCommand("C+Z"); c != "UNDO;" {
		t.Errorf("default C+Z = %q", c)
	}
}

func useTestLibrary(t *testing.T, e *Editor) string {
	t.Helper()
	p, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/beagle-test.lbr"))
	if _, err := os.Stat(p); err != nil {
		t.Skip("test library not present")
	}
	e.Settings.Used = []string{p}
	return p
}

func TestBoardReplaceUpdate(t *testing.T) {
	e := openBase(t, "empty.brd")
	useTestLibrary(t, e)
	if err := e.Exec("GRID MM; ADD R0805@beagle-test (10 10); LAYER 1; LINE (11 10) (20 10);"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("REPLACE E$1 DIP2@beagle-test;"); err != nil {
		t.Fatal(err)
	}
	el := e.elementByName("E$1")
	if el == nil || el.Package != "DIP2" {
		t.Fatalf("element after REPLACE: %+v", el)
	}
	// Only DIP2 remains in the board's copy of the library.
	l := e.File.Drawing.Board.Libraries.Libraries[0]
	if len(l.Packages.Packages) != 1 || l.Packages.Packages[0].Name != "DIP2" {
		t.Errorf("library not purged: %d packages", len(l.Packages.Packages))
	}
	upd, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/upd/beagle-test.lbr"))
	if _, err := os.Stat(upd); err != nil {
		t.Skip("updated library not present")
	}
	if err := e.Exec("REPLACE E$1 R0805@beagle-test; UPDATE '" + filepath.ToSlash(upd) + "';"); err != nil {
		t.Fatal(err)
	}
	for _, it := range e.File.Drawing.Board.Libraries.Libraries[0].Packages.Packages[0].Items {
		if s, ok := it.(*eagle.Smd); ok && s.Name == "1" && s.Dx != eagle.FromMM(1.2) {
			t.Errorf("SMD 1 not updated: dx %v", s.Dx)
		}
	}
}

func openPair(t *testing.T) *Editor {
	t.Helper()
	dir := t.TempDir()
	for _, n := range []string{"pair.sch", "pair.brd"} {
		b, err := os.ReadFile(testfix.Data(filepath.Join("../../testdata/parity/base", n)))
		if err != nil {
			t.Skip("pair not present")
		}
		os.WriteFile(filepath.Join(dir, n), b, 0o644)
	}
	e, err := OpenProject(filepath.Join(dir, "pair.sch"))
	if err != nil {
		t.Fatal(err)
	}
	if e.Pair == nil {
		t.Fatal("pair not linked")
	}
	e.Settings = NewSettings()
	e.Pair.Settings = e.Settings
	return e
}

func TestPairAnnotation(t *testing.T) {
	e := openPair(t)
	useTestLibrary(t, e)
	b := e.Pair
	// Board deletions and additions must be done in the schematic.
	if err := b.Exec("GRID MM; DELETE (40 20);"); err == nil || !strings.Contains(err.Error(), "backannotate") {
		t.Errorf("board DELETE: %v", err)
	}
	if err := b.Exec("ADD R0805@beagle-test (60 60);"); err == nil {
		t.Error("board ADD should be refused")
	}
	// REPLACE in the schematic changes the element's package.
	if err := e.Exec("REPLACE R1 C-DIP@beagle-test;"); err != nil {
		t.Fatal(err)
	}
	if el := b.elementByName("R1"); el == nil || el.Package != "DIP2" {
		t.Errorf("element after REPLACE: %+v", el)
	}
	if msgs := Consistency(e, b); len(msgs) > 0 {
		t.Errorf("inconsistent after REPLACE: %v", msgs)
	}
	// Undo restores both drawings.
	if !e.Undo() {
		t.Fatal("undo failed")
	}
	if el := b.elementByName("R1"); el == nil || el.Package != "R0805" {
		t.Errorf("element after UNDO: %+v", el)
	}
}

func TestERCAndShow(t *testing.T) {
	e := openPair(t)
	useTestLibrary(t, e)
	msgs := e.ERC()
	has := func(s string) bool {
		for _, m := range msgs {
			if strings.Contains(m.Text, s) {
				return true
			}
		}
		return false
	}
	for _, want := range []string{"Unconnected INPUT pin IC1A I0", "Part R1 has no value", "consistent"} {
		if !has(want) {
			t.Errorf("ERC misses %q in %v", want, msgs)
		}
	}
	// Two outputs on one net.
	if err := e.Exec("GRID MM; SET WIRE_BEND 2; INVOKE 'IC1' B (0 101.6); NET (10.16 101.6) (10.16 50.8);"); err != nil {
		t.Fatal(err)
	}
	msgs = e.ERC()
	if !has("More than one OUTPUT pin on net") {
		t.Errorf("ERC misses the output conflict: %v", msgs)
	}
	// SHOW highlights the part in the schematic and the element in the board.
	if err := e.Exec("SHOW R1;"); err != nil {
		t.Fatal(err)
	}
	if len(e.Highlight.Objs) != 1 || len(e.Pair.Highlight.Objs) != 1 {
		t.Errorf("SHOW R1: %d schematic, %d board objects", len(e.Highlight.Objs), len(e.Pair.Highlight.Objs))
	}
	if err := e.Exec("SHOW N$1;"); err != nil {
		t.Fatal(err)
	}
	if len(e.Pair.Highlight.Contacts) != 2 {
		t.Errorf("SHOW N$1: board contacts %v", e.Pair.Highlight.Contacts)
	}
}

func TestInconsistentPair(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"pair.sch", "pair.brd"} {
		b, err := os.ReadFile(testfix.Data(filepath.Join("../../testdata/parity/base", n)))
		if err != nil {
			t.Skip("pair not present")
		}
		if n == "pair.brd" {
			// Rename an element so the two no longer match.
			b = []byte(strings.Replace(string(b), `element name="R1"`, `element name="RX"`, 1))
		}
		os.WriteFile(filepath.Join(dir, n), b, 0o644)
	}
	e, err := OpenProject(filepath.Join(dir, "pair.sch"))
	if err != nil {
		t.Fatal(err)
	}
	if e.Pair != nil || e.Unlinked == nil {
		t.Fatal("an inconsistent pair must not be linked")
	}
	n := 0
	for _, m := range e.ERC() {
		if m.Severity == SevConsistency {
			n++
		}
	}
	if n == 0 {
		t.Error("ERC reports no consistency errors")
	}
}
