//go:build !windows

package sysprint

import "beagle/internal/printing"

// Printers lists the system's printers.
func Printers() []string { return nil }

// Default is the system's default printer.
func Default() string { return "" }

// Describe reads a printer's setup.
func Describe(printer string, setup []byte) (Info, error) { return Info{}, ErrUnsupported }

// Configure shows the printer's own setup dialog.
func Configure(printer string, setup []byte, owner uintptr) ([]byte, error) {
	return nil, ErrUnsupported
}

func printJob(j Job, layout func(printing.Device) error) error { return ErrUnsupported }
