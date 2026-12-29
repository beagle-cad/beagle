package editor

import (
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// Enter in the command line finishes commands that take no clicks (with
// their parameters, or alone for those that act then); commands that take
// clicks stay active.
func TestEnterEnds(t *testing.T) {
	for text, want := range map[string]bool{
		"WRITE 'x.sch'":         true,
		"GRID MM":               true,
		"grid inch 0.1":         true,
		"LAYER 97":              true,
		"ERC":                   true,
		"WRITE":                 true,
		"DISPLAY":               false, // opens its dialog
		"GRID":                  false,
		"MOVE":                  false,
		"MOVE R1":               false,
		"CHANGE STYLE LONGDASH": false,
		"LINE 0.254":            false,
		"":                      false,
	} {
		if got := EnterEnds(text); got != want {
			t.Errorf("EnterEnds(%q) = %v, want %v", text, got, want)
		}
	}
}

// A command typed while CHANGE waits for clicks starts that command.
func TestChangeThenAnotherCommand(t *testing.T) {
	e := openBase(t, "empty.sch")
	if err := e.Exec("CHANGE STYLE LONGDASH"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("CHANGE WIDTH 0.006"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("MOVE"); err != nil {
		t.Fatal(err)
	}
	if e.Active() != "MOVE" {
		t.Fatalf("active command %q, want MOVE", e.Active())
	}
}

// Stop ends the active command (Esc in the ADD browser).
func TestStop(t *testing.T) {
	e := openBase(t, "empty.sch")
	if err := e.Exec("ADD"); err != nil {
		t.Fatal(err)
	}
	e.Stop()
	if e.Active() != "" {
		t.Fatalf("active command %q after Stop", e.Active())
	}
}

// Zooming, the grid and the layer do not end the active command (the
// toolbar's zoom buttons send "WINDOW FIT;" while MIRROR is active).
func TestTransparentKeepsTheCommand(t *testing.T) {
	e := openBase(t, "{base}.sch")
	for _, cmd := range []string{"WINDOW FIT;", "WINDOW (10mm 10mm);", "GRID MM;", "LAYER 94;"} {
		if err := e.Exec("MIRROR"); err != nil {
			t.Fatal(err)
		}
		if err := e.Exec(cmd); err != nil {
			t.Fatal(err)
		}
		if e.Active() != "MIRROR" {
			t.Errorf("after %s the active command is %q, want MIRROR", cmd, e.Active())
		}
	}
}

// MOVE does not pick airwires (they cannot be moved): a click on a part's
// origin that an airwire crosses takes the part.
func TestMovePicksThePartUnderAnAirwire(t *testing.T) {
	e := openBase(t, "{base}.brd")
	if err := e.Exec("RIPUP;"); err != nil {
		t.Fatal(err)
	}
	b := e.File.Drawing.Board

	for _, el := range b.Elements.Elements {
		o := pt(el.X, el.Y)
		if !o.Eq(e.Snap(o, false), 1e-6) {
			continue // a mouse click is on the grid: parts off it are not picked so
		}
		crossed := false
		for _, s := range b.Signals.Signals {
			for _, it := range s.Items {
				if w, ok := it.(*eagle.Wire); ok && w.Layer == 19 && distToSeg(o, pt(w.X1, w.Y1), pt(w.X2, w.Y2)) < 1e-6 {
					crossed = true
				}
			}
		}
		if !crossed {
			continue
		}
		if err := e.Exec("MOVE"); err != nil {
			t.Fatal(err)
		}
		if err := e.MouseClick(o, false, false, false, false); err != nil {
			t.Fatal(err)
		}
		to := o.Add(geom.Pt{X: 2.54, Y: 0})
		if err := e.MouseClick(to, false, false, false, false); err != nil {
			t.Fatal(err)
		}
		if got := pt(el.X, el.Y); !got.Eq(e.Snap(to, false), 1e-6) {
			t.Fatalf("%s is at %v after MOVE, want %v", el.Name, got, e.Snap(to, false))
		}
		return
	}
	t.Skip("no part origin on an airwire")
}

// A line typed while another command waits starts a new command when it
// begins with a command (not WINDOW, GRID, LAYER or DISPLAY, which leave
// the active command active).
func TestStartsCommand(t *testing.T) {
	for line, want := range map[string]bool{
		"CLASS 0 'default'":  true,
		"CHANGE CLASS 'PWR'": true,
		"WRITE 'x.sch'":      true,
		"WINDOW (1mm 2mm)":   false,
		"GRID MM":            false,
		"LAYER 97":           false,
		"MR0":                false,
		"R1":                 false,
		"":                   false,
	} {
		if got := StartsCommand(line); got != want {
			t.Errorf("StartsCommand(%q) = %v, want %v", line, got, want)
		}
	}
}

type classDialogUI struct {
	nopUI
	shown int
}

func (u *classDialogUI) ShowClasses(*Editor) { u.shown++ }

// A palette button's ";LABEL" after "CLASS 0;" starts LABEL; CLASS, which
// ended already, does not end again as a bare CLASS (its dialog).
func TestSemicolonAfterAnEndedCommand(t *testing.T) {
	e := openBase(t, "empty.sch")
	u := &classDialogUI{}
	e.UI = u
	if err := e.Exec("CLASS 0;"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec(";LABEL"); err != nil {
		t.Fatal(err)
	}
	if u.shown != 0 || e.Active() != "LABEL" {
		t.Fatalf("dialog shown %d times, active %q", u.shown, e.Active())
	}
	if err := e.Exec(";CLASS;"); err != nil {
		t.Fatal(err)
	}
	if u.shown != 1 {
		t.Fatalf("CLASS; showed the dialog %d times, want 1", u.shown)
	}
}
