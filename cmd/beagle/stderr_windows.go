package main

import (
	"os"
	"syscall"
)

var procSetStdHandle = syscall.NewLazyDLL("kernel32.dll").NewProc("SetStdHandle")

// redirectStderr sends the process's standard error to f: a program
// started without one (on the hidden test desktop) keeps the runtime's
// last words, as an exception in C code.
func redirectStderr(f *os.File) {
	const stdErrorHandle = ^uintptr(11) // STD_ERROR_HANDLE (-12)
	procSetStdHandle.Call(stdErrorHandle, f.Fd())
	os.Stderr = f
}
