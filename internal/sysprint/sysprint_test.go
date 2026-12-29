package sysprint

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"beagle/internal/printing"
)

// pdfPrinter is the system printer the tests print with: its driver
// writes the file DOCINFO names instead of printing on paper. Tests never
// print to any other printer.
const pdfPrinter = "Microsoft Print to PDF"

// TestPrintToPDFPrinter prints two pages through GDI to Microsoft Print
// to PDF and checks the file it wrote.
func TestPrintToPDFPrinter(t *testing.T) {
	if !slices.Contains(Printers(), pdfPrinter) {
		t.Skip("no " + pdfPrinter + " printer here")
	}
	if _, err := Describe(pdfPrinter, nil); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out.pdf")
	if d := os.Getenv("SYSPRINT_OUT"); d != "" {
		out = d
	}
	err := Print(Job{Printer: pdfPrinter, Title: "Beagle test", Output: out, Paper: "A4"}, func(dev printing.Device) error {
		for i := 0; i < 2; i++ {
			p := dev.NewPage(595, 842)
			p.Clip(20, 20, 555, 802)
			p.Fill(color.RGBA{200, 0, 0, 255})
			p.Path([][2]float64{{50, 50}, {300, 50}, {300, 300}, {50, 300}})
			p.Path([][2]float64{{100, 100}, {100, 200}, {200, 200}, {200, 100}}) // a hole (reversed)
			p.FillPath()
			p.Restore()
			p.Fill(color.RGBA{0, 0, 0, 255})
			p.Text(40, 30, 8, "Beagle")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 500 || string(b[:5]) != "%PDF-" {
		t.Fatalf("%d bytes: %q", len(b), b[:min(len(b), 20)])
	}
}
