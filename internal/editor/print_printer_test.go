package editor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"beagle/internal/sysprint"
)

// TestPrintPrinter: PRINT PRINTER prints on a system printer. The test
// prints only with Microsoft Print to PDF, whose driver writes the file
// PrintOutput names instead of printing on paper.
func TestPrintPrinter(t *testing.T) {
	const printer = "Microsoft Print to PDF"
	if !slices.Contains(sysprint.Printers(), printer) {
		t.Skip("no " + printer + " printer here")
	}
	out := filepath.Join(t.TempDir(), "board.pdf")
	PrintOutput = out
	defer func() { PrintOutput = "" }()
	e := openBase(t, "{base}.brd")
	if err := e.Exec("PRINT 1 -1 BLACK PAPER A4 PRINTER '" + printer + "';"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 1000 || string(b[:5]) != "%PDF-" {
		t.Fatalf("%d bytes", len(b))
	}
	if err := e.Exec("PRINT PRINTER 'No such printer';"); err == nil || !strings.Contains(err.Error(), "no printer") {
		t.Fatalf("an unknown printer: %v", err)
	}
}
