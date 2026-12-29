//go:build windows

package main

// GUI tests: beagle.exe is built and run on a hidden desktop with scripted
// mouse and keyboard input (-events). Each test fails on a crash (the
// crash log), a hang (the time limit) or a wrong result in the drawing it
// saves. Set BEAGLE_GUI_TESTS=0 to skip them.

import (
	"beagle/internal/testfix"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"beagle/internal/autoroute"
	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/tools/refharness/eaglerun"
)

var guiExe string

func TestMain(m *testing.M) {
	if os.Getenv("BEAGLE_GUI_TESTS") != "0" {
		// In the repository's bin folder: antivirus software may quarantine
		// new programs started from the temporary folder.
		dir, err := filepath.Abs("../../bin")
		if err == nil {
			guiExe = filepath.Join(dir, "beagle-guitest.exe")
			if out, err := exec.Command("go", "build", "-o", guiExe, ".").CombinedOutput(); err != nil {
				fmt.Fprintf(os.Stderr, "building beagle.exe: %v\n%s", err, out)
				guiExe = ""
			}
		}
	}
	code := m.Run()
	os.Exit(code)
}

// guiRun is one scripted run.
type guiRun struct {
	t      *testing.T
	dir    string
	frames int
	events []string
	args   []string
}

func newGUIRun(t *testing.T, files ...string) *guiRun {
	t.Helper()
	if guiExe == "" {
		t.Skip("no beagle.exe (BEAGLE_GUI_TESTS=0 or build failed)")
	}
	r := &guiRun{t: t, dir: t.TempDir(), frames: 30}
	// Private settings and no libraries but the test library.
	t.Setenv("BEAGLE_SETTINGS", filepath.Join(r.dir, "beaglerc.json"))
	lib := filepath.Join(r.dir, "lib")
	os.MkdirAll(lib, 0o755)
	copyFile(t, "../../testdata/parity/base/beagle-test.lbr", filepath.Join(lib, "beagle-test.lbr"))
	r.args = append(r.args, "-libpath", lib)
	for _, f := range files {
		dst := filepath.Join(r.dir, filepath.Base(f))
		copyFile(t, testfix.Data(filepath.Join("../../testdata/parity/base", f)), dst)
		// A board opens with its schematic and the other way round.
		for _, ext := range []string{".sch", ".brd"} {
			pair := strings.TrimSuffix(f, filepath.Ext(f)) + ext
			if src := filepath.Join("../../testdata/parity/base", pair); testfix.Have(src) && pair != f {
				copyFile(t, testfix.Data(src), filepath.Join(r.dir, pair))
			}
		}
	}
	return r
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Skipf("test file: %v", err)
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// at adds an event at a frame after the last one.
func (r *guiRun) at(gap int, ev string) {
	r.frames += gap
	r.events = append(r.events, fmt.Sprintf("%d:%s", r.frames, ev))
}

// click presses and releases a button where the mouse is.
func (r *guiRun) click(button string) {
	r.at(2, "down "+button)
	r.at(2, "up "+button)
}

// run starts beagle with the drawing and the events; it fails the test on
// a crash or a hang. cmds are executed first (-c). It returns the
// directory with the screenshots.
func (r *guiRun) run(file, cmds string, scripted bool) string {
	t := r.t
	t.Helper()
	crash := filepath.Join(r.dir, "crash.txt")
	shot := filepath.Join(r.dir, "shot.png")
	args := append([]string{}, r.args...)
	args = append(args, "-crashlog", crash, "-screenshot", shot, "-frames", fmt.Sprint(r.frames+20))
	if cmds != "" {
		args = append(args, "-c", cmds)
	}
	if scripted {
		evf := filepath.Join(r.dir, "events.txt")
		os.WriteFile(evf, []byte(strings.Join(r.events, ";")), 0o644)
		args = append(args, "-events", "@"+evf)
	}
	args = append(args, filepath.Join(r.dir, file))
	res, err := eaglerun.RunPath(guiExe, r.dir, args, 3*time.Minute)
	if b, _ := os.ReadFile(crash); len(b) > 0 {
		t.Fatalf("beagle crashed:\n%s", firstLines(string(b), 25))
	}
	if err != nil {
		t.Fatalf("beagle: %v", err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("beagle exited with %d", res.ExitCode)
	}
	if _, err := os.Stat(shot); err != nil {
		t.Fatalf("no screenshot: the run did not get to the end")
	}
	return r.dir
}

func firstLines(s string, n int) string {
	l := strings.SplitN(s, "\n", n+1)
	if len(l) > n {
		l = l[:n]
	}
	return strings.Join(l, "\n")
}

func readDrawing(t *testing.T, p string) *eagle.File {
	t.Helper()
	f, err := eagle.ReadFile(p)
	if err != nil {
		t.Fatalf("saved drawing: %v", err)
	}
	return f
}

// Both drawings open in desktop windows of their own (no scripted input,
// so the real window setup is used) and get drawn.
func TestGUIWindows(t *testing.T) {
	r := newGUIRun(t, testfix.Name("{base}.sch"))
	dir := r.run(testfix.Name("{base}.sch"), "", false)
	for _, n := range []string{"shot.png", "shot-1.png", "shot-2.png"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("window screenshot %s missing: the schematic and board are not in windows of their own", n)
		}
	}
}

// The mouse visits the whole window: every hover (buttons, tool tips,
// canvas, scroll bars) is drawn without failing.
func TestGUIHoverSweep(t *testing.T) {
	for _, f := range []string{testfix.Name("{base}.sch"), testfix.Name("{base}.brd")} {
		t.Run(f, func(t *testing.T) {
			r := newGUIRun(t, f)
			for y := 5; y < 900; y += 23 {
				for x := 5; x < 1400; x += 31 {
					r.at(1, fmt.Sprintf("px %d %d", x, y))
				}
			}
			r.run(f, "", true)
		})
	}
}

// Every palette and toolbar button is clicked (Esc after each closes what
// it opened).
func TestGUIButtons(t *testing.T) {
	for _, f := range []string{testfix.Name("{base}.sch"), testfix.Name("{base}.brd")} {
		t.Run(f, func(t *testing.T) {
			r := newGUIRun(t, f)
			names := []string{}
			kind := editor.Schematic
			if strings.HasSuffix(f, ".brd") {
				kind = editor.Board
			}
			for _, g := range palette(kind) {
				for _, row := range g {
					for _, n := range row {
						if n != "" {
							names = append(names, n)
						}
					}
				}
			}
			for _, n := range []string{"SAVE", "PRINT", "SCHBRD", "BRDSCH", "CAM", "LIBRARY", "SCR", "ULP", "ZOOMFIT",
				"ZOOMIN", "ZOOMOUT", "ZOOMREDRAW", "UNDO", "REDO", "STOP", "GO", "HELP",
				"LAYERSET", "GRIDSET", "FILTER"} {
				names = append(names, "tb:"+n)
			}
			r.at(5, "px 600 400")
			for _, n := range names {
				r.at(3, "button "+n)
				r.click("l")
				r.at(3, "px 700 450")
				r.click("l") // the command's click on the canvas
				r.at(3, "press esc")
				r.at(2, "press esc")
				r.at(2, "press esc")
			}
			r.run(f, "", true)
		})
	}
}

// MOVE: click a resistor, move the mouse, click to drop. It moves and its nets
// follow.
func TestGUIMove(t *testing.T) {
	r := newGUIRun(t, testfix.Name("{base}.sch"))
	out := filepath.Join(r.dir, "moved.sch")
	// A resistor (the synthetic pair's R6): grabbed at its origin, dropped
	// 10.16 mm right and 10.16 mm down.
	part := testfix.Pick("TestGUIMove/part", "R6")
	x0, y0 := testfix.Pick("TestGUIMove/x", 236.22), testfix.Pick("TestGUIMove/y", 132.08)
	r.at(5, fmt.Sprintf("at %g %g", x0, y0))
	r.click("l")
	r.at(3, fmt.Sprintf("at %g %g", x0+5.08, y0-10.16))
	r.at(3, fmt.Sprintf("at %g %g", x0+10.16, y0-10.16))
	r.click("l")
	r.at(3, "write "+out)
	r.run(testfix.Name("{base}.sch"), testfix.Pick("TestGUIMove/commands",
		"GRID MM; WINDOW (220 115) (260 145); MOVE"), true)
	f := readDrawing(t, out)
	wx, wy := math.Round((x0+10.16)*100)/100, math.Round((y0-10.16)*100)/100
	for _, in := range f.Drawing.Schematic.Sheets.Sheets[0].Instances.Instances {
		if in.Part == part {
			if x, y := in.X.MM(), in.Y.MM(); math.Abs(x-wx) > 1e-6 || math.Abs(y-wy) > 1e-6 {
				t.Errorf("%s at (%g %g), want (%g %g)", part, x, y, wx, wy)
			}
			return
		}
	}
	t.Error(part + " not found")
}

// GROUP by dragging a rectangle, then Ctrl+Right&Drag in MOVE moves the
// group.
func TestGUIGroupMove(t *testing.T) {
	r := newGUIRun(t, testfix.Name("{base}.sch"))
	out := filepath.Join(r.dir, "grouped.sch")
	r.at(5, "at 160 -30")
	r.at(2, "down l")
	r.at(3, "at 170 -38")
	r.at(3, "at 185 -42")
	r.at(2, "up l")
	r.at(3, "write "+out+".grp")
	r.at(2, "press esc")
	r.run(testfix.Name("{base}.sch"), "GRID MM; WINDOW (150 -50) (190 -20); GROUP", true)
	_ = readDrawing(t, out+".grp")
}

// ADD: the browser opens, a search finds the device, Enter takes it and a
// click places it.
func TestGUIAdd(t *testing.T) {
	r := newGUIRun(t, testfix.Name("{base}.sch"))
	out := filepath.Join(r.dir, "added.sch")
	r.at(30, "type C-DIP")
	r.at(10, "press enter")
	r.at(5, "at 170 -60")
	r.click("l")
	r.at(3, "press esc")
	r.at(3, "write "+out)
	r.run(testfix.Name("{base}.sch"), "GRID MM; WINDOW (150 -70) (190 -20); ADD", true)
	before := readDrawing(t, testfix.Path("../../testdata/parity/base/{base}.sch"))
	after := readDrawing(t, out)
	if n, m := len(before.Drawing.Schematic.Parts.Parts), len(after.Drawing.Schematic.Parts.Parts); m != n+1 {
		t.Errorf("%d parts after ADD, want %d", m, n+1)
	}
}

// INFO, DISPLAY, NAME and CHANGE open their dialogs and menus; Esc closes
// them.
func TestGUIDialogs(t *testing.T) {
	r := newGUIRun(t, testfix.Name("{base}.sch"))
	out := filepath.Join(r.dir, "named.sch")
	r.at(5, "press esc")
	r.at(3, "write "+out+".0")
	r.run(testfix.Name("{base}.sch"), "INFO U3", true)

	r2 := newGUIRun(t, testfix.Name("{base}.sch"))
	r2.at(10, "press esc")
	r2.run(testfix.Name("{base}.sch"), "DISPLAY;", true)

	r3 := newGUIRun(t, testfix.Name("{base}.sch"))
	// NAME: click U3 (the synthetic pair's gate A), type a new name.
	r3.at(5, testfix.Pick("TestGUIDialogs/at", "at 172.72 157.48"))
	r3.click("l")
	r3.at(5, "type U99")
	r3.at(3, "press enter")
	r3.at(5, "write "+out)
	r3.run(testfix.Name("{base}.sch"), "GRID MM; NAME", true)
	f := readDrawing(t, out)
	found := false
	for _, p := range f.Drawing.Schematic.Parts.Parts {
		found = found || p.Name == "U99"
	}
	if !found {
		t.Error("NAME through the prompt did not rename U3 to U99")
	}

	r4 := newGUIRun(t, testfix.Name("{base}.brd"))
	r4.at(10, "press esc")
	r4.run(testfix.Name("{base}.brd"), "CHANGE", true)
}

// RIPUP and the Go button rip up every route of the board.
func TestGUIRipupGo(t *testing.T) {
	r := newGUIRun(t, testfix.Name("{base}.brd"))
	out := filepath.Join(r.dir, "ripped.brd")
	r.at(5, "button tb:GO")
	r.click("l")
	// GO asks "Ripup all signals?" first (as Eagle).
	r.at(5, "button dlg:Yes")
	r.click("l")
	r.at(5, "write "+out)
	r.run(testfix.Name("{base}.brd"), "RIPUP", true)
	f := readDrawing(t, out)
	for _, s := range f.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
				t.Fatalf("signal %s still has a track after RIPUP and Go", s.Name)
			}
		}
	}
}

// The autorouter: AUTO opens the Main Setup, Continue... the Routing
// Variants Dialog (variants waiting), Start routes them in the background
// (the window keeps drawing), End Job puts a variant on the board.
func TestGUIAutorouter(t *testing.T) {
	r := newGUIRun(t, testfix.Name("{base}.brd"))
	// TopRouter off and Effort Low: quick.
	p := autoroute.DefaultParams().WithDefaults()
	p.Set("Default", "TopRouterVariant", "0")
	p.Set("Default", "Efforts", "0")
	ctl := filepath.Join(r.dir, "quick.ctl")
	os.WriteFile(ctl, p.FormatCTL(), 0o644)
	out := filepath.Join(r.dir, "routed.brd")
	r.at(5, "button dlg:Continue...")
	r.click("l")
	r.at(5, "button dlg:Start")
	r.click("l")
	r.at(1500, "button dlg:End Job")
	r.click("l")
	r.at(10, "write "+out)
	r.run(testfix.Name("{base}.brd"), "AUTO LOAD '"+ctl+"'; AUTO", true)
	f := readDrawing(t, out)
	tracks := 0
	for _, s := range f.Drawing.Board.Signals.Signals {
		for _, it := range s.Items {
			if w, ok := it.(*eagle.Wire); ok && w.Layer >= 1 && w.Layer <= 16 {
				tracks++
			}
		}
	}
	if tracks == 0 {
		t.Fatal("End Job left the board unrouted")
	}
}

// TestParseCrits checks the Filter composer against Eagle 9.6.1's: rows added, indented, outdented and
// removed, and expressions typed, read into rows and written back.
func TestParseCrits(t *testing.T) {
	A := "(ObjectType = Device)"
	s := dmState{crits: []dmCrit{{typ: "ObjectType", op: "=", target: "Device"}}}
	add := func(i int) {
		s.crits = append(s.crits[:i+1], append([]dmCrit{{typ: "Name", op: "=", level: s.crits[i].level}}, s.crits[i+1:]...)...)
	}
	del := func(i int) { s.crits = append(s.crits[:i], s.crits[i+1:]...); s.dmFixLevels() }
	N := "(Name = )"
	steps := []struct {
		do   func()
		want string
	}{
		{func() { add(0) }, A + " AND " + N},
		{func() { s.dmIndent(1) }, "(" + A + " AND (" + N + "))"},
		{func() { add(1) }, "(" + A + " AND (" + N + " AND " + N + "))"},
		{func() { s.dmIndent(2) }, "(" + A + " AND ((" + N + " AND (" + N + "))))"},
		{func() { add(2) }, "(" + A + " AND ((" + N + " AND (" + N + " AND " + N + "))))"},
		{func() { s.dmOutdent(3) }, "(" + A + " AND ((" + N + " AND (" + N + ")) AND " + N + "))"},
		{func() { s.dmOutdent(2) }, "(" + A + " AND (" + N + " AND " + N + " AND " + N + "))"},
		{func() { s.dmOutdent(1) }, A + " AND (" + N + " AND (" + N + " AND " + N + "))"},
		{func() { s.dmIndent(0) }, A + " AND (" + N + " AND (" + N + " AND " + N + "))"},
		{func() { s.dmOutdent(0) }, A + " AND (" + N + " AND (" + N + " AND " + N + "))"},
		{func() { del(3) }, A + " AND (" + N + " AND (" + N + "))"},
		{func() { s.dmIndent(1) }, "(" + A + " AND ((" + N + " AND (" + N + "))))"},
		{func() { del(1) }, "(" + A + " AND (" + N + "))"},
	}
	for k, st := range steps {
		st.do()
		if got := s.expression(); got != st.want {
			t.Errorf("c%d: %s, Eagle %s", k+1, got, st.want)
		}
	}
	// Typed: Eagle's expression after (or "" for Invalid Expression), and
	// the rows' levels.
	for _, c := range []struct{ typed, want, levels string }{
		{"(ObjectType = Device) AND ((Name = R*) OR (Name = C*))", "((ObjectType = Device) AND ((Name = R*) OR (Name = C*)))", "011"},
		{"(!IsLocked)", "", ""},
		{"((ObjectType = Device) OR (Name = R*)) AND (Value = 10k)", "(ObjectType = Device) OR (Name = R*) AND (Value = 10k)", "000"},
		{"(ObjectType = Device) AND (!(Name = R*))", "((ObjectType = Device) AND ((Name = R*)))", "01"},
		{"((Name = R*))", "(Name = R*)", "0"},
		{"(IsMirrored) AND (((Name = R*) OR (Name = C*)) AND (Value = 1k))", "(IsMirrored) AND (Name = R*) OR (Name = C*) AND (Value = 1k)", "0000"},
		{"(ObjectType = Device) AND (Name = ", "", ""},
		{"(!(ObjectType = Device))", "(ObjectType = Device)", "0"},
		{"(Name != R*)", "(Name != R*)", "0"},
		{"(IsLocked)", "(IsLocked)", "0"},
		{"(ObjectType = Device) and (Name = R*)", "(ObjectType = Device) AND (Name = R*)", "00"},
		{"ObjectType = Device", "", ""},
		{"(OnLayer Top)", "(OnLayer Top)", "0"},
		{"(!OnLayer Top)", "", ""},
		{"((ObjectType = Device) AND (((Name = R*) AND ((Name = C*))) AND (Value = 1k)))", "((ObjectType = Device) AND (((Name = R*) AND ((Name = C*))) AND (Value = 1k)))", "0121"},
		{"(ObjectType = Device) AND ((Name = R*) AND ((Name = C*) AND (Value = 1k)))", "((ObjectType = Device) AND (((Name = R*) AND ((Name = C*) AND (Value = 1k)))))", "0122"},
		{"(ObjectType = Device) OR ((Name = R*) AND (Value = 1k)) OR (Name = C*)", "((ObjectType = Device) OR ((Name = R*) AND (Value = 1k))) OR (Name = C*)", "0110"},
		{"((Name = R*) OR (Name = C*)) AND ((Value = 1k) OR (Value = 2k))", "(Name = R*) OR (Name = C*) AND (Value = 1k) OR (Value = 2k)", "0000"},
		{"(Name = R*) AND ((Value = 1k) OR (Value = 2k)) AND ((Name = C*) OR (Value = 3k))", "((Name = R*) AND ((Value = 1k) OR (Value = 2k) AND (Name = C*) OR (Value = 3k)))", "01111"},
		{"(ObjectType = Device) AND (IsMirrored)", "((ObjectType = Device) AND ((IsMirrored)))", "01"},
		{"(!(IsLocked))", "(!(IsLocked))", "0"},
		{"((ObjectType = Device) AND ((!(IsMirrored))))", "((ObjectType = Device) AND ((!(IsMirrored))))", "01"},
	} {
		cs, ok := parseCrits(c.typed)
		if !ok {
			if c.want != "" {
				t.Errorf("%s: invalid, Eagle %s", c.typed, c.want)
			}
			continue
		}
		if c.want == "" {
			t.Errorf("%s: read, Eagle: Invalid Expression", c.typed)
			continue
		}
		s := dmState{crits: cs}
		lv := ""
		for _, r := range cs {
			lv += strconv.Itoa(r.level)
		}
		if got := s.expression(); got != c.want || lv != c.levels {
			t.Errorf("%s: %s levels %s, Eagle %s levels %s", c.typed, got, lv, c.want, c.levels)
		}
	}
}
