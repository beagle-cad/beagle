// Package sysprint prints to the system's printers (Windows GDI) for
// PRINT's PRINTER option and the Print dialog's printer list.
package sysprint

import (
	"errors"

	"beagle/internal/printing"
)

// ErrUnsupported is returned where the system has no printing here.
var ErrUnsupported = errors.New("printing to a system printer isn't supported on this system")

// Job is one print: the document's name in the print queue, the printer,
// its setup (nil: the printer's defaults) and, for tests, a file the
// printer's driver writes instead of printing (Microsoft Print to PDF).
type Job struct {
	Printer string
	Setup   []byte
	Title   string
	Output  string
	// Paper and Landscape ask the printer for the layout's paper (Eagle
	// sets them on the printer).
	Paper     string
	Landscape bool
}

// Info is what the Print dialog's "Setup:" line shows of a printer.
type Info struct {
	Color  bool
	Copies int
}

// Print runs the layout on the printer's pages.
func Print(j Job, layout func(printing.Device) error) error { return printJob(j, layout) }
