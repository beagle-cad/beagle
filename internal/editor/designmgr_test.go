package editor

import (
	"beagle/internal/testfix"
	"testing"

	"beagle/internal/eagle"
)

// dmCounts are the lengths of the Browser's lists and two names in them.
type dmCounts struct {
	elements, c5, classes, signals int
	first                          string
	parts                          int
	r1net                          string
	netClasses                     int
}

// TestDesignManagerCounts checks the Browser's lists against Eagle's on
// the pair ("N of M shown").
func TestDesignManagerCounts(t *testing.T) {
	// Eagle's: the elements, C5's items, the signal classes and signals of
	// the class selected (default) and the first of them; the parts, R1's
	// first pin's net, the net classes.
	n := testfix.Pick("TestDesignManagerCounts/counts", dmCounts{31, 8, 4, 26, "CLK", 64, "RST", 5})
	f, err := eagle.ReadFile(testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"))
	if err != nil {
		t.Skip(err)
	}
	b, err := New(f, testfix.Name("{base}.brd"))
	if err != nil {
		t.Fatal(err)
	}
	b.Exec("GRID MM;")
	count := func(p DMPane) [2]int { return [2]int{len(p.Rows), p.Total} }
	ps := b.DMPanes("Devices", nil)
	if count(ps[0]) != [2]int{3, 3} || count(ps[1]) != [2]int{n.elements, n.elements} || count(ps[2]) != [2]int{0, 0} {
		t.Errorf("Devices: %v %v %v", count(ps[0]), count(ps[1]), count(ps[2]))
	}
	ps = b.DMPanes("Devices", []map[string]bool{nil, {"el:C5": true}})
	if count(ps[2]) != [2]int{2, n.c5} {
		t.Errorf("C5's items: %v, want 2 of %d", count(ps[2]), n.c5)
	}
	ps = b.DMPanes("Signals", nil)
	if count(ps[0]) != [2]int{n.classes, n.classes} || count(ps[1]) != [2]int{n.signals, n.signals} {
		t.Errorf("Signals: %v %v", count(ps[0]), count(ps[1]))
	}
	if ps[1].Columns[2] != "Trace (mm)" || ps[1].Rows[0].Cells[0] != n.first {
		t.Errorf("signals: %v, first %v", ps[1].Columns, ps[1].Rows[0].Cells)
	}
	s := openBase(t, "{base}.sch")
	ps = s.DMPanes("Parts", nil)
	if count(ps[0]) != [2]int{2, 1} || count(ps[1]) != [2]int{n.parts, n.parts} {
		t.Errorf("Parts: %v %v", count(ps[0]), count(ps[1]))
	}
	var r1 string
	for _, r := range ps[1].Rows {
		if r.Cells[1] == "R1" {
			r1 = r.Key
		}
	}
	ps = s.DMPanes("Parts", []map[string]bool{nil, {r1: true}})
	if count(ps[2]) != [2]int{2, 2} || ps[2].Rows[0].Cells[4] != n.r1net {
		t.Errorf("R1's pins: %v %v", count(ps[2]), ps[2].Rows)
	}
	ps = s.DMPanes("Nets", nil)
	if len(ps) != 4 || count(ps[1]) != [2]int{n.netClasses, n.netClasses} || len(ps[2].Rows) != 0 {
		t.Errorf("Nets: %d lists, classes %v, nets %v", len(ps), count(ps[1]), count(ps[2]))
	}
}

// TestDesignManagerGroups checks the Groups view's rows and its Add To,
// Remove From and Clear Group.
func TestDesignManagerGroups(t *testing.T) {
	f, err := eagle.ReadFile(testfix.Data("../../testdata/parity/eagle/grp-brd/pair.brd"))
	if err != nil {
		t.Skip(err)
	}
	e, err := New(f, "pair.brd")
	if err != nil {
		t.Fatal(err)
	}
	names := e.GroupNames()
	if len(names) == 0 {
		t.Skip("no groups")
	}
	g := names[0]
	before := len(e.GroupRefs(g))
	ps := e.DMPanes("Groups", nil)
	if ps[0].Rows[0].Cells[0] != "[Ungrouped]" || len(ps[0].Rows) != 1+len(names) {
		t.Fatalf("groups rows: %v", ps[0].Rows)
	}
	var other Ref
	e.eachObject(func(r Ref) {
		if other.Obj == nil && grouprefsOf(r.Obj) != nil {
			in := false
			for _, m := range e.GroupRefs(g) {
				in = in || m.Obj == r.Obj
			}
			if !in {
				other = r
			}
		}
	})
	if other.Obj == nil {
		t.Skip("every object is in the group")
	}
	if err := e.EditGroupRefs([]Ref{other}, g, true); err != nil || len(e.GroupRefs(g)) != before+1 {
		t.Fatalf("Add To: %v, %d members, had %d", err, len(e.GroupRefs(g)), before)
	}
	if err := e.EditGroupRefs([]Ref{other}, g, false); err != nil || len(e.GroupRefs(g)) != before {
		t.Fatalf("Remove From: %v", err)
	}
	if err := e.ClearGroup(g); err != nil || len(e.GroupRefs(g)) != 0 {
		t.Fatalf("Clear Group: %v, %d left", err, len(e.GroupRefs(g)))
	}
}
