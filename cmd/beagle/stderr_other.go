//go:build !windows

package main

import "os"

// redirectStderr is for Windows programs started without a console.
func redirectStderr(f *os.File) {}
