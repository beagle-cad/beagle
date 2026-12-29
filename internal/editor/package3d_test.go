package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// A library whose device names a 3D package, as Eagle's managed libraries
// do, and one 3D package no device uses.
const lib3d = `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE eagle SYSTEM "eagle.dtd">
<eagle version="9.6.2">
<drawing>
<settings><setting alwaysvectorfont="no"/></settings>
<grid distance="0.1" unitdist="inch" unit="inch"/>
<layers>
<layer number="1" name="Top" color="4" fill="1" visible="yes" active="yes"/>
<layer number="21" name="tPlace" color="7" fill="1" visible="yes" active="yes"/>
<layer number="94" name="Symbols" color="4" fill="1" visible="yes" active="yes"/>
</layers>
<library>
<packages>
<package name="P2"><smd name="1" x="-1" y="0" dx="1" dy="1" layer="1"/><smd name="2" x="1" y="0" dx="1" dy="1" layer="1"/></package>
</packages>
<packages3d>
<package3d name="P2" urn="urn:adsk.eagle:package:900/1" type="box">
<packageinstances><packageinstance name="P2"/></packageinstances>
</package3d>
<package3d name="UNUSED" urn="urn:adsk.eagle:package:901/1" type="box"/>
</packages3d>
<symbols>
<symbol name="S2"><pin name="A" x="-5.08" y="0" length="short"/><pin name="B" x="5.08" y="0" length="short" rot="R180"/></symbol>
</symbols>
<devicesets>
<deviceset name="D2" prefix="X">
<gates><gate name="G$1" symbol="S2" x="0" y="0"/></gates>
<devices>
<device name="" package="P2">
<connects><connect gate="G$1" pin="A" pad="1"/><connect gate="G$1" pin="B" pad="2"/></connects>
<package3dinstances><package3dinstance package3d_urn="urn:adsk.eagle:package:900/1"/></package3dinstances>
<technologies><technology name=""/></technologies>
</device>
</devices>
</deviceset>
</devicesets>
</library>
</drawing>
</eagle>
`

// ADD copies the 3D packages a device names into the drawing's library;
// without them Eagle refuses the file ("references undefined object").
func TestAddCopiesPackage3d(t *testing.T) {
	dir := t.TempDir()
	lib := filepath.Join(dir, "three.lbr")
	if err := os.WriteFile(lib, []byte(lib3d), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := New(NewDrawing(Schematic), filepath.Join(dir, "a.sch"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"GRID MM;", "USE '" + filepath.ToSlash(lib) + "';", "ADD D2@three 'X1' (10 10);", "ADD D2@three 'X2' (30 10);"} {
		if err := e.Exec(s); err != nil {
			t.Fatal(s, err)
		}
	}
	l := e.File.Drawing.Schematic.Libraries.Libraries[0]
	if l.Packages3d == nil || len(l.Packages3d.Package3ds) != 1 || l.Packages3d.Package3ds[0].Urn != "urn:adsk.eagle:package:900/1" {
		t.Fatalf("drawing's 3D packages: %+v", l.Packages3d)
	}
	if err := e.Save(""); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "a.sch"))
	if n := strings.Count(string(b), "<package3d "); n != 1 {
		t.Errorf("saved %d <package3d>, want 1", n)
	}
	assertNo3dDangling(t, filepath.Join(dir, "a.sch"))
}

// A drawing with 3D references but no 3D packages is repaired on save:
// from the library in use, else by dropping the reference.
func TestSaveRepairsDangling3d(t *testing.T) {
	dir := t.TempDir()
	lib := filepath.Join(dir, "three.lbr")
	if err := os.WriteFile(lib, []byte(lib3d), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := New(NewDrawing(Schematic), filepath.Join(dir, "a.sch"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"GRID MM;", "USE '" + filepath.ToSlash(lib) + "';", "ADD D2@three 'X1' (10 10);"} {
		if err := e.Exec(s); err != nil {
			t.Fatal(s, err)
		}
	}
	l := e.File.Drawing.Schematic.Libraries.Libraries[0]
	// The reference without its definition, plus one no library defines.
	l.Packages3d = nil
	dev := l.Devicesets.Devicesets[0].Devices.Devices[0]
	x := eagle.NewPackage3dinstance()
	x.Package3dUrn = "urn:adsk.eagle:package:999/9"
	dev.Package3dinstances.Package3dinstances = append(dev.Package3dinstances.Package3dinstances, x)
	if err := e.Save(""); err != nil {
		t.Fatal(err)
	}
	assertNo3dDangling(t, filepath.Join(dir, "a.sch"))
	b, _ := os.ReadFile(filepath.Join(dir, "a.sch"))
	s := string(b)
	if !strings.Contains(s, `urn="urn:adsk.eagle:package:900/1"`) || strings.Contains(s, "999/9") {
		t.Errorf("not repaired:\n%s", s)
	}

	// Without the library, the dangling reference goes.
	l.Packages3d = nil
	e.Exec("USE -*;")
	if err := e.Save(""); err != nil {
		t.Fatal(err)
	}
	assertNo3dDangling(t, filepath.Join(dir, "a.sch"))
}

func assertNo3dDangling(t *testing.T, path string) {
	t.Helper()
	f, err := eagle.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var libs []*eagle.Library
	if ls := schLibs(f.Drawing); ls != nil {
		libs = append(libs, ls.Libraries...)
	}
	if ls := brdLibs(f.Drawing); ls != nil {
		libs = append(libs, ls.Libraries...)
	}
	for _, l := range libs {
		if dangling3d(l) {
			t.Errorf("%s: library %s has 3D references it does not define", path, l.Name.Or(""))
		}
	}
}
