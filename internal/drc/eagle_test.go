package drc

import (
	"beagle/internal/testfix"
	"bufio"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// TestAgainstEagle compares the DRC with Eagle's results cached by
// tools/drccheck (skipped where they are missing). Known differences are
// allowed per board.
func TestAgainstEagle(t *testing.T) {
	ex := "../../eagle-9.6.1/examples/projects/examples/"
	cases := []struct {
		board          string
		missing, extra int
	}{
		{testfix.Path("../../testdata/parity/base/{base}.brd"), 0, 0},
		{ex + "bga/bga_example.brd", 0, 0},
		{ex + "hexapod/hexapod.brd", 0, 0},
		{ex + "singlesided/singlesided.brd", 0, 0},
		{ex + "ti-launchpad/MSP-EXP430F5529LP.brd", 0, 0},
		{ex + "BeagleBoneWireless/BeagleBone_Black_Wireless.brd", 0, 0},
		// Wire stubs: ends lying in pads or wide wires.
		{ex + "nordic/nRF52832_MCU.brd", 0, 2},
		{ex + "arduino/Arduino_MEGA2560_ref.brd", 0, 1},
		{ex + "BeagleBoneBlue/BeagleBone_Blue.brd", 1, 0},
	}
	n := 0
	for _, tc := range cases {
		name := filepath.Base(tc.board)
		want, err := loadEagle(testfix.Data("../../testdata/drc/eagle/" + name + ".txt"))
		if err != nil {
			t.Logf("%s: no Eagle results", name)
			continue
		}
		f, err := eagle.ReadFile(testfix.Data(tc.board))
		if err != nil {
			t.Logf("%s: %v", name, err)
			continue
		}
		n++
		missing, extra := compare(want, Check(f))
		if missing > tc.missing || extra > tc.extra {
			t.Errorf("%s: missing %d extra %d, want at most %d and %d", name, missing, extra, tc.missing, tc.extra)
		}
	}
	if n == 0 {
		t.Skip("no boards with Eagle results")
	}
}

type eagleErr struct {
	code, layer int
	at          geom.Pt
	box         geom.Rect // bounds of the error contour
	points      int       // contour points (4 for text boxes)
}

func loadEagle(p string) ([]eagleErr, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []eagleErr
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Split(sc.Text(), "\t")
		if parts[0] == "C" && len(out) > 0 && len(parts) >= 3 {
			x, _ := strconv.ParseFloat(parts[1], 64)
			y, _ := strconv.ParseFloat(parts[2], 64)
			l := &out[len(out)-1]
			l.box = l.box.Extend(geom.Pt{X: x / 320000, Y: y / 320000})
			l.points++
			continue
		}
		if parts[0] != "E" || len(parts) < 8 {
			continue
		}
		code, _ := strconv.Atoi(parts[3])
		layer, _ := strconv.Atoi(parts[5])
		x, _ := strconv.ParseFloat(parts[6], 64)
		y, _ := strconv.ParseFloat(parts[7], 64)
		out = append(out, eagleErr{code: code, layer: layer, at: geom.Pt{X: x / 320000, Y: y / 320000}, box: geom.EmptyRect()})
	}
	return out, nil
}

// compare matches errors by code, layer and position (within 0.1 mm), then
// text boxes by containment (Beagle's text metrics differ).
func compare(want []eagleErr, got []Error) (missing, extra int) {
	used := make([]bool, len(got))
	matched := make([]bool, len(want))
	for pass := 0; pass < 2; pass++ {
		for wi, w := range want {
			if matched[wi] {
				continue
			}
			best, bd := -1, 0.1
			for i, g := range got {
				if used[i] || g.Code != w.code || g.Layer != w.layer {
					continue
				}
				d := g.At.Dist(w.at)
				if pass == 1 && w.points == 4 && w.box.Inflate(0.1).Contains(g.At) {
					d = 0
				}
				if d <= bd && !math.IsNaN(d) {
					best, bd = i, d
				}
			}
			if best >= 0 {
				used[best], matched[wi] = true, true
			}
		}
	}
	for _, m := range matched {
		if !m {
			missing++
		}
	}
	for _, u := range used {
		if !u {
			extra++
		}
	}
	return missing, extra
}
