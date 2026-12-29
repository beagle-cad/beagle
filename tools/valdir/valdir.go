// Package valdir says where the tools keep Eagle's results for a drawing.
// The repository holds results for its own synthetic drawings only: those
// for a drawing of the validation folder (BEAGLE_PRIVATE, see
// internal/testfix) stay in that folder, and without one everything else
// goes to the untracked out/.
package valdir

import (
	"path/filepath"
	"strings"

	"beagle/internal/testfix"
)

// For is the folder that takes the place of dir (a path in the repository,
// "testdata/drc/eagle") for results made from drawing: dir itself for a
// drawing under testdata/, else dir's place under the validation folder's
// owner/ or autodesk/ (the latter for its own drawings and for those of an
// Eagle installation), else dir's place under out/.
func For(drawing, dir string) string {
	if under(drawing, filepath.Join(testfix.Root(), "testdata")) {
		return dir
	}
	r := relRoot(dir)
	if !testfix.Private() {
		return filepath.Join(testfix.Root(), "out", r)
	}
	part := "owner"
	if under(drawing, filepath.Join(testfix.PrivateDir(), "autodesk")) || strings.Contains(slash(drawing), "/eagle-9.6.1/") {
		part = "autodesk"
	}
	return filepath.Join(testfix.PrivateDir(), part, r)
}

func slash(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		p = a
	}
	return strings.ToLower(filepath.ToSlash(p))
}

func under(p, dir string) bool {
	return strings.HasPrefix(slash(p), strings.TrimSuffix(slash(dir), "/")+"/")
}

// relRoot is dir relative to the repository's top folder.
func relRoot(dir string) string {
	a, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	r, err := filepath.Rel(testfix.Root(), a)
	if err != nil {
		return dir
	}
	return r
}
