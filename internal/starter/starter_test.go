package starter

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"beagle/internal/cam"
	"beagle/internal/editor"
)

func TestSetup(t *testing.T) {
	base := filepath.Join(t.TempDir(), "Beagle")
	t.Setenv("BEAGLE_HOME", base)
	s := editor.NewSettings()
	s.ScriptPath = []string{"elsewhere"}
	Setup(s)
	if got, want := s.LibraryPath, []string{filepath.Join(base, "libraries")}; !reflect.DeepEqual(got, want) {
		t.Errorf("library path %v, want %v", got, want)
	}
	if got := s.ScriptPath; !reflect.DeepEqual(got, []string{"elsewhere"}) {
		t.Errorf("a set path changed: %v", got)
	}
	for _, sub := range Subfolders {
		if !isDir(filepath.Join(base, sub)) {
			t.Errorf("no folder %s", sub)
		}
	}
	job := filepath.Join(base, Cam, "beagle-2layer.cam")
	if _, err := cam.LoadJob(job); err != nil {
		t.Fatal(err)
	}
	if len(s.LibraryFiles()) == 0 {
		t.Error("no starter libraries on the library path")
	}

	// A file the user changed or deleted stays that way.
	os.WriteFile(job, []byte("mine"), 0o644)
	os.Remove(filepath.Join(base, Cam, "beagle-4layer.cam"))
	Setup(editor.NewSettings())
	if b, _ := os.ReadFile(job); string(b) != "mine" {
		t.Error("a changed file was replaced")
	}
	if _, err := os.Stat(filepath.Join(base, Cam, "beagle-4layer.cam")); err == nil {
		t.Error("a deleted file came back")
	}

	// With every path set, nothing is written.
	other := filepath.Join(t.TempDir(), "Beagle")
	t.Setenv("BEAGLE_HOME", other)
	Setup(s)
	if isDir(other) {
		t.Error("a folder was made though every path was set")
	}
}

func TestBase(t *testing.T) {
	t.Setenv("BEAGLE_HOME", "")
	t.Setenv("BEAGLE_SETTINGS", filepath.Join("x", "beaglerc.json"))
	if got, want := Base(), filepath.Join("x", "Beagle"); got != want {
		t.Errorf("Base() = %q, want %q", got, want)
	}
}

// TestJobsAsTested: the CAM jobs installed are the ones the CAM tests
// run (testdata/camjobs), but for author and description.
func TestJobsAsTested(t *testing.T) {
	for _, name := range []string{"beagle-2layer.cam", "beagle-4layer.cam"} {
		var a, b map[string]any
		for p, m := range map[string]*map[string]any{
			filepath.Join("files", Cam, name):                      &a,
			filepath.Join("..", "..", "testdata", "camjobs", name): &b,
		} {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, m); err != nil {
				t.Fatal(p, err)
			}
			delete(*m, "author")
			delete(*m, "description")
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s differs from testdata/camjobs", name)
		}
	}
}

func TestEagleDirs(t *testing.T) {
	home, appdata := t.TempDir(), t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", appdata)
	s := editor.NewSettings()
	if m, found := MissingEagleDirs(s); found || len(m) != 0 {
		t.Fatalf("Eagle folders without an installation: %v", m)
	}
	lbr := filepath.Join(home, "Documents", "EAGLE", Libraries)
	managed := filepath.Join(appdata, "Eagle", "lbr")
	cam := filepath.Join(home, "Documents", "EAGLE", Cam)
	for _, d := range []string{lbr, managed, cam} {
		os.MkdirAll(d, 0o755)
	}
	s.LibraryPath = []string{"mine", lbr}
	m, found := MissingEagleDirs(s)
	if want := map[string][]string{Libraries: {managed}, Cam: {cam}}; !found || !reflect.DeepEqual(m, want) {
		t.Fatalf("missing %v, want %v", m, want)
	}
	if n := AddEagleDirs(s); n != 2 {
		t.Errorf("added %d folders, want 2", n)
	}
	if want := []string{"mine", lbr, managed}; !reflect.DeepEqual(s.LibraryPath, want) {
		t.Errorf("library path %v, want %v", s.LibraryPath, want)
	}
	if m, _ := MissingEagleDirs(s); len(m) != 0 {
		t.Errorf("still missing: %v", m)
	}
}
