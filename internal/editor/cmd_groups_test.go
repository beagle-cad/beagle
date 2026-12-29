package editor

import (
	"strings"
	"testing"
)

func TestGroupErrors(t *testing.T) {
	for script, want := range map[string]string{
		"NEWGROUP FOO; NEWGROUP FOO;":                         "Name 'FOO' already exists",
		"NEWGROUP R1;":                                        "Name 'R1' already exists",
		"NEWGROUP;":                                           "name missing",
		"NEWGROUP FOO; UNGROUP R1;":                           "Object is not a group!",
		"NEWGROUP FOO; UNGROUP NOPE;":                         "Unknown part: NOPE",
		"EDITGROUP ADD R1 TO FOO;":                            "No groups exist",
		"NEWGROUP FOO; EDITGROUP ADD TO FOO;":                 "Objects not found",
		"NEWGROUP FOO; EDITGROUP ADD GND TO FOO;":             "Unknown part: GND",
		"NEWGROUP FOO 0; NEWGROUP B; EDITGROUP ADD FOO TO B;": "Cannot add non-selectable group FOO to selectable group B.",
	} {
		e := openBase(t, "pair.sch")
		err := e.Exec(script)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", script, err, want)
		}
	}
}

func TestUngroupClick(t *testing.T) {
	e := openBase(t, "pair.brd")
	// R1 and R2 at (40 20) and (50 20): the group's origin is between them.
	if err := e.Exec("GRID MM; GROUP (35 15) (55 15) (55 25) (>35 25); NEWGROUP FOO;"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("UNGROUP (40 20);"); err == nil || !strings.Contains(err.Error(), "not a group") {
		t.Errorf("clicking a member: %v", err)
	}
	if err := e.Exec("UNGROUP (45 20);"); err != nil {
		t.Fatal(err)
	}
	if len(e.persistentGroups()) != 0 || e.elementByName("R1").Grouprefs.Set {
		t.Error("group not removed")
	}
	if e.File.Eagle.Compatibility2 != nil {
		t.Error("compatibility note kept without groups")
	}
}

func TestGroupUndo(t *testing.T) {
	e := openBase(t, "pair.brd")
	if err := e.Exec("GROUP ALL; NEWGROUP FOO; DELETE FOO; UNDO;"); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.findGroup("FOO"); !ok || e.elementByName("R1") == nil {
		t.Error("UNDO did not restore the group and its members")
	}
}
