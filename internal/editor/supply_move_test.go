package editor

import (
	"path/filepath"
	"testing"

	"beagle/internal/eagle"
)

type laterUI struct {
	nopUI
	asked  []string
	choice int
}

func (u *laterUI) AskLater(q Question, done func(int) error) {
	u.asked = append(u.asked, q.Text)
	done(u.choice)
}

// A supply symbol moved so that its pin lands inside a net's wire asks,
// once moved, whether the net takes the supply's name (Eagle 9.6.1): Yes
// renames it, No keeps the name; the pin is joined either way.
func TestSupplyPinMovedOntoANet(t *testing.T) {
	for _, c := range []struct {
		choice int
		want   string
	}{{0, "GND"}, {1, "N$1"}, {-1, "N$1"}} {
		e := openBase(t, "empty.sch")
		e.Settings.LibraryPath = []string{mustAbs(t, "../../testdata/parity/base")}
		u := &laterUI{choice: c.choice}
		e.UI = u
		if err := e.Exec("GRID MM; NET (0 0) (10.16 0); ADD GND@beagle-test (30 -2.54);"); err != nil {
			t.Fatal(err)
		}
		if err := e.Exec("MOVE (30 -2.54) (5.08 -2.54);"); err != nil {
			t.Fatal(err)
		}
		if len(u.asked) != 1 || u.asked[0] != "Rename net segment 'N$1' by supply pin 'GND'?" {
			t.Fatalf("asked %q", u.asked)
		}
		var names []string
		joined := false
		for _, n := range e.sheet().Nets.Nets {
			names = append(names, n.Name)
			for _, s := range n.Segments {
				for _, it := range s.Items {
					if pr, ok := it.(*eagle.Pinref); ok && pr.Pin == "GND" {
						joined = n.Name == c.want
					}
				}
			}
		}
		if !joined {
			t.Errorf("choice %d: nets %v, the GND pin not in %s", c.choice, names, c.want)
		}
	}
}

func mustAbs(t *testing.T, p string) string {
	t.Helper()
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
