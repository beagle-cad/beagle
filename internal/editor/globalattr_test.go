package editor

import "testing"

func TestGlobalAttribute(t *testing.T) {
	e, err := New(NewDrawing(Schematic), "")
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	if err := e.Exec("ATTRIBUTE * AUTHOR 'Someone';"); err != nil {
		t.Fatal(err)
	}
	if err := e.Exec("ATTRIBUTE * rev '2';"); err != nil {
		t.Fatal(err)
	}
	ga := e.GlobalAttributes()
	if len(ga) != 2 || ga[0].Name != "AUTHOR" || ga[0].Value.V != "Someone" || ga[1].Name != "REV" {
		t.Fatalf("got %v", ga)
	}
	if err := e.Exec("ATTRIBUTE * AUTHOR DELETE;"); err != nil {
		t.Fatal(err)
	}
	if ga := e.GlobalAttributes(); len(ga) != 1 || ga[0].Name != "REV" {
		t.Fatalf("after DELETE: %v", ga)
	}
	if err := e.Exec("UNDO;"); err != nil {
		t.Fatal(err)
	}
	if ga := e.GlobalAttributes(); len(ga) != 2 {
		t.Fatalf("after UNDO: %d", len(ga))
	}
}
