//go:build !windows

package main

// Without native dialogs, file names are typed (the Open popup or the
// command line).
var nativeDialogs = false

func openFileDialog(title string, filters []fileFilter, dir string) (string, bool) { return "", false }

func saveFileDialog(title string, filters []fileFilter, dir, name, defExt string) (string, bool) {
	return "", false
}

func folderDialog(title string) (string, bool) { return "", false }

// ownerWindow is the window a system dialog belongs to.
func ownerWindow() uintptr { return 0 }

func pickFolderDialog(title, dir string) (string, bool) { return "", false }
