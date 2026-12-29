package fabcheck

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/cam"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
	"beagle/internal/testfix"
	"beagle/internal/upgrade"
)

// The checker must find what a board house would reject: each test damages
// one file of a clean CAM output (Beagle's two-layer job on a
// routed board) and expects the matching error, and the clean output has
// none.

// The board is Eagle's nRF52832 example, or a synthetic one where that is
// missing.
const (
	faultBoard      = "../../testdata/golden/cam/nrf/in/nRF52832_MCU.brd"
	faultBoardSynth = "../../testdata/golden/camjobs/synth-crossover-beagle-2layer/in/synth-crossover.brd"
)

type faultSetup struct {
	board *eagle.File
	in    cam.Input
	job   *cam.Job
	dir   string
	files Files
	sc    *scene.Scene
}

func newFaultSetup(t *testing.T) *faultSetup {
	t.Helper()
	board := testfix.Data(faultBoard)
	if !testfix.Have(faultBoard) {
		board = faultBoardSynth
	}
	f, err := eagle.ReadFile(board)
	if err != nil {
		t.Skip(err)
	}
	upgrade.Upgrade(f)
	job, err := cam.LoadJob(testfix.Data("../../testdata/camjobs/" + testfix.Pick("newFaultSetup/job", "beagle-2layer.cam")))
	if err != nil {
		t.Fatal(err)
	}
	in := cam.Input{Board: f, Name: strings.TrimSuffix(filepath.Base(board), ".brd")}
	dir := t.TempDir()
	if _, err := cam.Run(job, in, dir); err != nil {
		t.Fatal(err)
	}
	return &faultSetup{board: f, in: in, job: job, dir: dir, files: FilesOf(job, in, dir),
		sc: scene.Board(f.Eagle, scene.BoardOptions{VectorFont: true})}
}

func (s *faultSetup) check(t *testing.T) *Report {
	t.Helper()
	r, err := Check(s.board, s.files, Options{Res: 0.01})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// gerberAppend adds artwork at the end of a Gerber file (before M02):
// an aperture of its own, then the commands.
func gerberAppend(t *testing.T, path string, dia float64, clear bool, cmds ...string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	i := strings.LastIndex(s, "M02*")
	if i < 0 {
		t.Fatalf("%s: no M02", path)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%%ADD999C,%.4f*%%\nD999*\n", dia)
	if clear {
		b.WriteString("%LPC*%\n")
	}
	for _, c := range cmds {
		b.WriteString(c + "\n")
	}
	if clear {
		b.WriteString("%LPD*%\n")
	}
	if err := os.WriteFile(path, []byte(s[:i]+b.String()+s[i:]), 0o644); err != nil {
		t.Fatal(err)
	}
}

// xy is a coordinate in the files' 3.4 millimetre format.
func xy(p geom.Pt) string {
	return fmt.Sprintf("X%dY%d", int64(math.Round(p.X*1e4)), int64(math.Round(p.Y*1e4)))
}

func stroke(a, b geom.Pt) []string { return []string{xy(a) + "D02*", xy(b) + "D01*"} }
func flash(p geom.Pt) []string     { return []string{xy(p) + "D03*"} }

func has(r *Report, kind, text string) bool {
	for _, f := range r.Findings {
		if f.Error && f.Kind == kind && strings.Contains(f.Msg, text) {
			return true
		}
	}
	return false
}

func listErrors(r *Report) string {
	var b strings.Builder
	for _, f := range r.Errors() {
		b.WriteString("\n  " + f.String())
	}
	return b.String()
}

func TestFabCheckClean(t *testing.T) {
	s := newFaultSetup(t)
	r := s.check(t)
	if errs := r.Errors(); len(errs) > 0 {
		t.Fatalf("clean output has errors:%s", listErrors(r))
	}
	if r.Holes == 0 || r.Missing != 0 || r.Extra != 0 {
		t.Errorf("holes %d, missing %d, extra %d", r.Holes, r.Missing, r.Extra)
	}
	if len(r.Shorts) != 0 {
		t.Errorf("shorts %v", r.Shorts)
	}
}

// twoPointSignal is a routed signal of two contacts on one wire path (no
// polygon): cutting any of its wires opens it.
func twoPointSignal(t *testing.T, b *eagle.Board) (*eagle.Signal, *eagle.Wire) {
	for _, sig := range b.Signals.Signals {
		contacts, polys, vias := 0, 0, 0
		var longest *eagle.Wire
		for _, it := range sig.Items {
			switch o := it.(type) {
			case *eagle.Contactref:
				contacts++
			case *eagle.Polygon:
				polys++
			case *eagle.Via:
				vias++
			case *eagle.Wire:
				if o.Layer != 1 || o.Curve != 0 {
					continue
				}
				l := math.Hypot(o.X2.MM()-o.X1.MM(), o.Y2.MM()-o.Y1.MM())
				if longest == nil || l > math.Hypot(longest.X2.MM()-longest.X1.MM(), longest.Y2.MM()-longest.Y1.MM()) {
					longest = o
				}
			}
		}
		if contacts == 2 && polys == 0 && vias == 0 && longest != nil &&
			math.Hypot(longest.X2.MM()-longest.X1.MM(), longest.Y2.MM()-longest.Y1.MM()) > 1 {
			return sig, longest
		}
	}
	t.Skip("no two-point signal routed on top")
	return nil, nil
}

func TestFabCheckCutTrace(t *testing.T) {
	s := newFaultSetup(t)
	sig, w := twoPointSignal(t, s.board.Drawing.Board)
	a, b := geom.Pt{X: w.X1.MM(), Y: w.Y1.MM()}, geom.Pt{X: w.X2.MM(), Y: w.Y2.MM()}
	mid := a.Add(b).Scale(0.5)
	n := b.Sub(a).Norm().Perp().Scale(w.Width.MM()/2 + 0.3)
	// A clear stroke across the trace, 0.1 mm wide.
	gerberAppend(t, s.files.Copper[1], 0.1, true, stroke(mid.Add(n), mid.Sub(n))...)
	r := s.check(t)
	if !has(r, "open", "signal "+sig.Name+" ") {
		t.Fatalf("cutting %s at %v is not found:%s", sig.Name, mid, listErrors(r))
	}
}

// nearPads are the two nearest top contacts of different signals.
func nearPads(t *testing.T, s *faultSetup) (scene.Contact, scene.Contact, string, string) {
	sigOf := map[[2]string]string{}
	for _, sg := range s.board.Drawing.Board.Signals.Signals {
		for _, it := range sg.Items {
			if c, ok := it.(*eagle.Contactref); ok {
				sigOf[[2]string{c.Element, c.Pad}] = sg.Name
			}
		}
	}
	best := math.Inf(1)
	var p, q scene.Contact
	cs := s.sc.Contacts
	for i := range cs {
		for j := i + 1; j < len(cs); j++ {
			si, sj := sigOf[[2]string{cs[i].Element, cs[i].Pad}], sigOf[[2]string{cs[j].Element, cs[j].Pad}]
			if si == "" || sj == "" || si == sj || !(cs[i].Top || cs[i].Through) || !(cs[j].Top || cs[j].Through) {
				continue
			}
			if d := cs[i].At.Dist(cs[j].At); d < best {
				best, p, q = d, cs[i], cs[j]
			}
		}
	}
	if math.IsInf(best, 1) {
		t.Skip("no two pads")
	}
	return p, q, sigOf[[2]string{p.Element, p.Pad}], sigOf[[2]string{q.Element, q.Pad}]
}

func TestFabCheckShort(t *testing.T) {
	s := newFaultSetup(t)
	p, q, a, b := nearPads(t, s)
	gerberAppend(t, s.files.Copper[1], 0.15, false, stroke(p.At, q.At)...)
	r := s.check(t)
	if !has(r, "short", a) || !has(r, "short", b) {
		t.Fatalf("joining %s and %s is not found:%s", a, b, listErrors(r))
	}
}

func TestFabCheckNarrowGap(t *testing.T) {
	s := newFaultSetup(t)
	p, _, _, _ := nearPads(t, s)
	// A dot of copper 0.05 mm from the pad's edge, beside it.
	box := p.Shape.Bounds()
	at := geom.Pt{X: box.Max.X + 0.05 + 0.1, Y: box.Center().Y}
	gerberAppend(t, s.files.Copper[1], 0.2, false, flash(at)...)
	r := s.check(t)
	found := false
	for _, f := range r.Findings {
		if f.Kind == "gap" && f.At.Dist(at) < 0.5 && f.Value < 0.08 {
			found = true
		}
	}
	if !found {
		t.Fatalf("a 0.05 mm gap at %v is not found:%s", at, listErrors(r))
	}
}

func TestFabCheckMissingPad(t *testing.T) {
	s := newFaultSetup(t)
	var c scene.Contact
	for _, x := range s.sc.Contacts {
		if x.Top && !x.Through {
			c = x
			break
		}
	}
	if c.Element == "" {
		t.Skip("no SMD on top")
	}
	b := c.Shape.Bounds()
	gerberAppend(t, s.files.Copper[1], math.Max(b.W(), b.H())+0.3, true, flash(c.At)...)
	r := s.check(t)
	if !has(r, "copper", c.Element+"."+c.Pad) {
		t.Fatalf("erasing pad %s.%s is not found:%s", c.Element, c.Pad, listErrors(r))
	}
}

func TestFabCheckMask(t *testing.T) {
	s := newFaultSetup(t)
	var c scene.Contact
	for _, x := range s.sc.Contacts {
		if x.Top && !x.Through {
			c = x
			break
		}
	}
	if c.Element == "" {
		t.Skip("no SMD on top")
	}
	b := c.Shape.Bounds()
	gerberAppend(t, s.files.Mask["top"], math.Max(b.W(), b.H())+0.3, true, flash(c.At)...)
	r := s.check(t)
	if !has(r, "mask", c.Element+"."+c.Pad) {
		t.Fatalf("covering pad %s.%s with mask is not found:%s", c.Element, c.Pad, listErrors(r))
	}
}

var drillLine = regexp.MustCompile(`(?m)^X(-?\d+)Y(-?\d+)\r?$`)

func TestFabCheckShiftedDrill(t *testing.T) {
	s := newFaultSetup(t)
	p := s.files.Drills[0]
	data, _ := os.ReadFile(p)
	m := drillLine.FindSubmatchIndex(data)
	if m == nil {
		t.Fatal("no drill coordinates")
	}
	x, _ := strconv.Atoi(string(data[m[2]:m[3]]))
	// 0.1 mm to the right (3.3 format).
	out := append(append(append([]byte{}, data[:m[2]]...), []byte(strconv.Itoa(x+100))...), data[m[3]:]...)
	os.WriteFile(p, out, 0o644)
	r := s.check(t)
	if r.Missing != 1 || r.Extra != 1 {
		t.Fatalf("a drill moved by 0.1 mm: missing %d, extra %d:%s", r.Missing, r.Extra, listErrors(r))
	}
}

func TestFabCheckDrillSize(t *testing.T) {
	s := newFaultSetup(t)
	p := s.files.Drills[0]
	data, _ := os.ReadFile(p)
	re := regexp.MustCompile(`(?m)^T1C(\d+\.\d+)`)
	m := re.FindSubmatchIndex(data)
	if m == nil {
		t.Fatal("no tool 1")
	}
	d, _ := strconv.ParseFloat(string(data[m[2]:m[3]]), 64)
	out := append(append(append([]byte{}, data[:m[2]]...), []byte(fmt.Sprintf("%.3f", d+0.1))...), data[m[3]:]...)
	os.WriteFile(p, out, 0o644)
	r := s.check(t)
	if r.Missing == 0 || !has(r, "drill", "drilled") {
		t.Fatalf("tool 1 drilled 0.1 mm larger is not found:%s", listErrors(r))
	}
}

func TestFabCheckExtraDrill(t *testing.T) {
	s := newFaultSetup(t)
	p := s.files.Drills[0]
	data, _ := os.ReadFile(p)
	s2 := string(data)
	i := strings.LastIndex(s2, "M30")
	os.WriteFile(p, []byte(s2[:i]+"X1000Y1000\n"+s2[i:]), 0o644)
	r := s.check(t)
	if r.Extra != 1 {
		t.Fatalf("an extra drill hit: extra %d:%s", r.Extra, listErrors(r))
	}
}

func TestFabCheckOpenOutline(t *testing.T) {
	s := newFaultSetup(t)
	im, err := ReadGerber(s.files.Profile)
	if err != nil {
		t.Fatal(err)
	}
	// A clear stroke across the bottom edge in the middle: the outline
	// opens there (all its draws).
	b := im.Bounds()
	c := geom.Pt{X: b.Center().X, Y: b.Min.Y}
	gerberAppend(t, s.files.Profile, 0.5, true, stroke(c.Sub(geom.Pt{Y: 1}), c.Add(geom.Pt{Y: 1}))...)
	r := s.check(t)
	if !has(r, "outline", "not a closed outline") {
		t.Fatalf("an open outline is not found:%s", listErrors(r))
	}
}

func TestFabCheckCopperOutside(t *testing.T) {
	s := newFaultSetup(t)
	im, err := ReadGerber(s.files.Profile)
	if err != nil {
		t.Fatal(err)
	}
	b := im.Bounds()
	at := geom.Pt{X: b.Max.X + 2, Y: b.Center().Y}
	gerberAppend(t, s.files.Copper[16], 0.5, false, stroke(at, at.Add(geom.Pt{X: 1}))...)
	r := s.check(t)
	if !has(r, "outline", "outside the outline") {
		t.Fatalf("copper outside the board is not found:%s", listErrors(r))
	}
}

func TestFabCheckThinRing(t *testing.T) {
	s := newFaultSetup(t)
	// Erase the copper round one plated hole but a thin crescent: the
	// ring check must see less than 0.05 mm.
	for _, d := range s.sc.Drills {
		if !d.Plated {
			continue
		}
		off := d.At.Add(geom.Pt{X: d.Dia/2 + 0.02})
		gerberAppend(t, s.files.Copper[16], 0.5, true, flash(off.Add(geom.Pt{X: 0.25}))...)
		r := s.check(t)
		if !has(r, "ring", "") {
			t.Fatalf("a broken-out ring at %v is not found:%s", d.At, listErrors(r))
		}
		return
	}
	t.Skip("no plated hole")
}
