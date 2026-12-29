package project

import (
	"path/filepath"
	"testing"
)

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	p := &Project{Windows: []Window{
		{File: filepath.Join(dir, "a.sch"), Sheet: 2, X: 10, Y: 20, Scale: 3, Active: true},
		{File: filepath.Join(dir, "sub", "b.brd")},
	}}
	if Is(dir) {
		t.Fatal("no project file yet")
	}
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	if !Is(dir) {
		t.Fatal("project file not written")
	}
	q, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Windows) != 2 || q.Windows[0] != p.Windows[0] || q.Windows[1].File != p.Windows[1].File {
		t.Errorf("got %+v, want %+v", q.Windows, p.Windows)
	}
}
