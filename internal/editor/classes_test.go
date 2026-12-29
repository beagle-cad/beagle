package editor

import (
	"testing"
)

// The Net classes dialog shows lengths as Eagle 9.6.1 does: mil for whole
// or tenth mils, otherwise mm.
func TestFormatClassValue(t *testing.T) {
	for mm, want := range map[float64]string{
		0: "0mil", 0.254: "10mil", 0.9144: "36mil", 0.3048: "12mil", 0.29210: "11.5mil",
		1.27: "50mil", 0.127: "5mil", 0.3: "0.3mm", 0.6: "0.6mm", 0.25: "0.25mm", 0.1: "0.1mm", 1: "1mm",
	} {
		if got := FormatClassValue(mm); got != want {
			t.Errorf("FormatClassValue(%g) = %q, want %q", mm, got, want)
		}
	}
}

// SetClasses writes what the CLASS and CHANGE CLASS commands write (those
// are checked against Eagle by the parity cases).
func TestSetClassesLikeCommands(t *testing.T) {
	a := openBase(t, "{base}.brd")
	if err := a.Exec("CLASS 5 'hv' 0.5mm 0.4mm 0.6mm 0:0.3mm 1:0mm 2:0.25mm;"); err != nil {
		t.Fatal(err)
	}
	b := openBase(t, "{base}.brd")
	defs := b.ClassDefs()
	defs = append(defs, ClassDef{Number: 5, Name: "hv", Width: 0.5, Drill: 0.6,
		Clearance: map[int]float64{5: 0.4, 0: 0.3, 1: 0, 2: 0.25}})
	b.SetClasses(defs, map[string]int{})
	if drawingBytes(a) != drawingBytes(b) {
		t.Fatal("SetClasses and CLASS differ")
	}
	// Membership: a net to class 1, and removing a class sends its nets to
	// the default class.
	b.SetClasses(b.ClassDefs(), map[string]int{"CD0": 1})
	for _, n := range b.NetClasses() {
		if n.Name == "CD0" && n.Class != 1 {
			t.Fatalf("CD0 is in class %d", n.Class)
		}
	}
	var kept []ClassDef
	for _, d := range b.ClassDefs() {
		if d.Number != 1 {
			kept = append(kept, d)
		}
	}
	b.SetClasses(kept, nil)
	for _, n := range b.NetClasses() {
		if n.Class == 1 {
			t.Fatalf("%s is still in the removed class 1", n.Name)
		}
	}
	if !b.Undo() {
		t.Fatal("no undo step")
	}
}
