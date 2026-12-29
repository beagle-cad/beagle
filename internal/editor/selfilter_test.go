package editor

import (
	"strings"
	"testing"

	"beagle/internal/geom"
)

// TestSelectFilterSet checks SET SELECTTYPES and SELECTLAYERS as Eagle's
// panel shows them.
func TestSelectFilterSet(t *testing.T) {
	e := openBase(t, "{base}.brd")
	types := func() string {
		var on []string
		for _, n := range e.SelectTypes() {
			if e.TypeSelectable(n) {
				on = append(on, n)
			}
		}
		return strings.Join(on, ",")
	}
	if got := types(); got != strings.Join(e.SelectTypes(), ",") {
		t.Fatalf("at first: %s", got)
	}
	for _, c := range []struct{ cmd, want string }{
		{"SET SELECTTYPES HOLE WIRE VIA;", "Hole,Via,Wire"},
		{"SET SELECTTYPES ALL -AIRWIRE;", "Attribute,Circle,Device,Dimension,Frame,Group,Hole,Line,Polygon Edge,Rectangle,Spline,Text,Via,Wire"},
		{"SET SELECTTYPES POLYGON_EDGE;", "Polygon Edge"},
		{"SET SELECTTYPES;", ""},
	} {
		if err := e.Exec(c.cmd); err != nil {
			t.Fatal(err)
		}
		if got := types(); got != c.want {
			t.Errorf("%s: %s, want %s", c.cmd, got, c.want)
		}
	}
	layers := func() string {
		var on []string
		for _, l := range e.SelectLayers() {
			if e.LayerSelectable(l.Number) {
				on = append(on, l.Name)
			}
		}
		return strings.Join(on, ",")
	}
	for _, c := range []struct{ cmd, want string }{
		{"SET SELECTLAYERS NONE TOP 20;", "Top,Dimension"},
		{"SET SELECTLAYERS NONE PRESET_TOP;", "Top,Pads,Vias,Unrouted,Dimension,tPlace,tNames,tKeepout,tRestrict,tDocu"},
		{"SET SELECTLAYERS ALL -BOTTOM;", ""},
	} {
		if err := e.Exec(c.cmd); err != nil {
			t.Fatal(err)
		}
		got := layers()
		if c.want == "" {
			if strings.Contains(got, "Bottom") || !strings.Contains(got, "Top") {
				t.Errorf("%s: %s", c.cmd, got)
			}
			continue
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.cmd, got, c.want)
		}
	}
	e.ResetSelectFilter()
	if types() != strings.Join(e.SelectTypes(), ",") || strings.Contains(e.SelectFilterState(), "-") {
		t.Errorf("Reset: %s", e.SelectFilterState())
	}
}

// TestSelectFilterPick checks that clicks and GROUP skip what the filter
// takes out.
func TestSelectFilterPick(t *testing.T) {
	e := openBase(t, "{base}.brd")
	el := e.elementByName("R1")
	at := geom.Pt{X: el.X.MM(), Y: el.Y.MM()}
	if h, ok := e.Pick(at, nil); !ok || h.Kind != RElement {
		t.Fatalf("R1 not picked: %v %v", ok, h.Kind)
	}
	if err := e.Exec("SET SELECTTYPES ALL -DEVICE;"); err != nil {
		t.Fatal(err)
	}
	if h, ok := e.Pick(at, func(r Ref) bool { return r.Kind == RElement }); ok {
		t.Fatalf("an element picked with Device off: %v", h.Obj)
	}
	if err := e.Exec("GROUP ALL;"); err != nil {
		t.Fatal(err)
	}
	for _, g := range e.Group {
		if g.Kind == RElement {
			t.Fatal("GROUP ALL took an element with Device off")
		}
	}
	if err := e.Exec("SET SELECTTYPES ALL; SET SELECTLAYERS NONE BOTTOM;"); err != nil {
		t.Fatal(err)
	}
	if h, ok := e.Pick(at, func(r Ref) bool { return r.Kind == RElement }); ok && !el.Rot.Mirror {
		t.Fatalf("a top element picked with only Bottom selectable: %v", h.Obj)
	}
}
