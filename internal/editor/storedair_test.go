package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/scene"
	"beagle/internal/testfix"
)

// A board saved after RATSNEST with a ground pour keeps no airwires where
// the pour joins. Eagle's window shows the airwires stored in the file
// until a signal changes or RATSNEST runs; worked out again with the
// polygons unpoured they would join the vias, which Eagle doesn't show.
// RATSNEST pours, the vias join, and
// Eagle says "Ratsnest: Nothing to do!".
func TestStoredAirwires(t *testing.T) {
	src, err := os.ReadFile(testfix.Data("../../testdata/parity/base/empty.brd"))
	if err != nil {
		t.Skip(err)
	}
	sig := `<signal name="GND">
<via x="5" y="5" extent="1-16" drill="0.4"/>
<via x="25" y="5" extent="1-16" drill="0.4"/>
<polygon width="0.3" layer="16">
<vertex x="0" y="0"/><vertex x="30" y="0"/><vertex x="30" y="10"/><vertex x="0" y="10"/>
</polygon>
</signal>
`
	s := string(src)
	if strings.Contains(s, "<signals/>") {
		s = strings.Replace(s, "<signals/>", "<signals>\n"+sig+"</signals>", 1)
	} else {
		s = strings.Replace(s, "<signals>", "<signals>\n"+sig, 1)
	}
	p := filepath.Join(t.TempDir(), "stored.brd")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := eagle.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(f, p)
	if err != nil {
		t.Fatal(err)
	}
	count := func(opt scene.BoardOptions) int {
		n := 0
		for _, it := range scene.Board(e.File.Eagle, opt).Items {
			if _, ok := it.Ref.(scene.Airwire); ok {
				n++
			}
		}
		return n
	}
	if n := count(scene.BoardOptions{}); n != 1 {
		t.Fatalf("worked out, unpoured: %d airwires, want 1", n)
	}
	if n := count(scene.BoardOptions{StoredAirwires: true}); n != 0 {
		t.Errorf("as Eagle shows it on open: %d airwires, want 0", n)
	}
	// An edit of the signal works its airwires out again (unpoured).
	if err := e.Exec("VIA 'GND' (15 5);"); err != nil {
		t.Fatal(err)
	}
	if n := count(scene.BoardOptions{StoredAirwires: true}); n != 2 {
		t.Errorf("after VIA: %d airwires shown, want 2", n)
	}
	ui := &msgUI{}
	e.UI = ui
	if err := e.Exec("RATSNEST;"); err != nil {
		t.Fatal(err)
	}
	if n := count(scene.BoardOptions{StoredAirwires: true}); n != 0 || !e.AnyPoured() {
		t.Errorf("after RATSNEST: %d airwires shown, poured %v", n, e.AnyPoured())
	}
	if len(ui.msgs) == 0 || ui.msgs[len(ui.msgs)-1] != "Ratsnest: Nothing to do!" {
		t.Errorf("RATSNEST's message: %q", ui.msgs)
	}
}
