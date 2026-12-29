package editor

import (
	"beagle/internal/testfix"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// askUI answers questions with one choice and keeps their texts.
type askUI struct {
	nopUI
	choice int
	asked  []string
}

func (u *askUI) Ask(q Question) int {
	u.asked = append(u.asked, q.Text)
	return u.choice
}

// A pasted drawing's net class that differs from the drawing's asks
// Eagle's question: Yes takes the buffer's, No keeps the drawing's, Cancel pastes nothing.
func TestPasteConflictingClass(t *testing.T) {
	src, _ := filepath.Abs(testfix.Data("../../testdata/parity/base/adder.sch"))
	if _, err := os.Stat(src); err != nil {
		t.Skip(err)
	}
	for _, c := range []struct {
		choice int
		width  string
		sheets int
	}{{0, "0.0mil", 1}, {1, "10.0mil", 1}, {-1, "10.0mil", 0}} {
		e := openBase(t, "{base}.sch")
		u := &askUI{choice: c.choice}
		e.UI = u
		before := len(e.File.Drawing.Schematic.Sheets.Sheets)
		if err := e.Exec("PASTE '" + filepath.ToSlash(src) + "';"); err != nil {
			t.Fatal(err)
		}
		if len(u.asked) != 1 || !strings.HasPrefix(u.asked[0], "Conflicting net class 0!") ||
			!strings.Contains(u.asked[0], "Overwrite net class in drawing with net class from buffer?") {
			t.Fatalf("questions %q", u.asked)
		}
		var class0 *eagle.Class
		for _, cl := range e.File.Drawing.Schematic.Classes.Classes {
			if cl.Number == 0 {
				class0 = cl
			}
		}
		if got := classMil(class0.Width); got != c.width {
			t.Errorf("choice %d: class 0 %s, want %s", c.choice, got, c.width)
		}
		if got := len(e.File.Drawing.Schematic.Sheets.Sheets) - before; got < c.sheets || (c.sheets == 0 && got != 0) {
			t.Errorf("choice %d: %d sheets added", c.choice, got)
		}
	}
}
