package editor

import (
	"beagle/internal/testfix"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// A net's Allocation, as Eagle 9.6.1 shows it: the sheet and the frame's
// rows and columns, or the sheet alone where there is no frame.
func TestNetAllocation(t *testing.T) {
	c := openBase(t, "{base}.sch")
	// The synthetic sheet's frame has 6 columns and 4 rows, GND everywhere
	// on it.
	want := testfix.Pick("TestNetAllocation/GND", [3]string{"1", "A..D", "1..6"})
	if got := c.NetAllocation("GND"); len(got) != 1 || got[0] != want {
		t.Errorf("GND: %q, want [%q]", got, want)
	}
	if testfix.Synth() {
		if got := c.NetAllocation("D0"); len(got) != 1 || got[0] != [3]string{"1", "B..C", "4..5"} {
			t.Errorf("D0: %q, want [1 B..C 4..5]", got)
		}
	}
}

// A polygon picked at an edge shows Eagle's "Polygon Edge": that edge's
// ends.
func TestPolygonEdgeProperties(t *testing.T) {
	e := openBase(t, "{base}.brd")
	if err := e.Exec("GRID MM;"); err != nil {
		t.Fatal(err)
	}
	var poly *eagle.Polygon
	for _, it := range e.File.Drawing.Board.Plain.Items {
		if p, ok := it.(*eagle.Polygon); ok {
			poly = p
			break
		}
	}
	if poly == nil {
		t.Skip("no polygon")
	}
	// The synthetic keep-out's right edge.
	e.setPropPoint(testfix.Pick("TestPolygonEdgeProperties/at", geom.Pt{X: 96, Y: 73}))
	r := Ref{Obj: poly}
	if got := e.PropertiesTitle(r); got != "Polygon Edge" {
		t.Errorf("title %q, want Polygon Edge", got)
	}
	vals := map[string]string{}
	for _, p := range e.Properties(r) {
		vals[p.Name] = p.Value
	}
	from, to := testfix.Pick("TestPolygonEdgeProperties/from", "96 70"), testfix.Pick("TestPolygonEdgeProperties/to", "96 77")
	if vals["From"] != from || vals["To"] != to || vals["Spacing"] != "1.27" {
		t.Errorf("From %q To %q Spacing %q", vals["From"], vals["To"], vals["Spacing"])
	}
}

// A bus's alias and specification, and Prefix Nets.
func TestBusParts(t *testing.T) {
	a, s := BusParts("SPI1:MISO,MOSI,CLK")
	if a != "SPI1" || s != "MISO,MOSI,CLK" {
		t.Fatalf("parts %q %q", a, s)
	}
	on := BusSetPrefix(a, s, true)
	if on != "SPI1_MISO,SPI1_MOSI,SPI1_CLK" || !BusPrefixed(a, on) {
		t.Errorf("prefixed %q", on)
	}
	if off := BusSetPrefix(a, on, false); off != s {
		t.Errorf("unprefixed %q", off)
	}
	if BusName("", "D[0..3]") != "D[0..3]" || BusName("DATA", "D[0..3]") != "DATA:D[0..3]" {
		t.Error("BusName")
	}
	if got := BusMembers("D[0..2],!RESET"); len(got) != 4 || got[3] != "!RESET" {
		t.Errorf("members %q", got)
	}
}
