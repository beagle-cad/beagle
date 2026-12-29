package editor

import (
	"beagle/internal/testfix"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestExportPrintQuit runs EXPORT, PRINT and QUIT on a copy of the sample
// schematic and board.
func TestExportPrintQuit(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"{base}.sch", "{base}.brd"} {
		b, err := os.ReadFile(testfix.Path("../../sample/" + n))
		if err != nil {
			t.Skip("no sample drawings")
		}
		os.WriteFile(filepath.Join(dir, testfix.Name(n)), b, 0o644)
	}
	e, err := OpenProject(filepath.Join(dir, testfix.Name("{base}.sch")))
	if err != nil {
		t.Fatal(err)
	}
	e.Settings = NewSettings()
	err = e.Exec("EXPORT NETLIST net.txt; EXPORT PARTLIST parts.txt; PRINT CAPTION SHEETS ALL FILE %N-%E.pdf; EXPORT IMAGE img.png MONOCHROME 50; QUIT; EXPORT PINLIST never.txt;")
	if !errors.Is(err, ErrQuit) {
		t.Fatalf("QUIT: %v", err)
	}
	for _, n := range []string{"net.txt", "parts.txt", testfix.Name("{base}-sch.pdf"), "img.png"} {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil || len(b) == 0 {
			t.Errorf("%s not written: %v", n, err)
		}
		if n == "net.txt" && !bytes.HasPrefix(b, []byte("Netlist\r\n")) {
			t.Errorf("net.txt: %q", b[:20])
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "never.txt")); err == nil {
		t.Error("commands after QUIT ran")
	}
	if err := e.Exec("PRINT;"); err == nil {
		t.Error("PRINT without FILE should fail (no printer)")
	}
	if err := e.Exec("EXPORT DIRECTORY d.txt;"); err == nil {
		t.Error("EXPORT DIRECTORY in a schematic should fail")
	}
}
