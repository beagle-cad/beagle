package export

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/testfix"
	"beagle/internal/upgrade"
)

// exporters maps the golden files (tools/exportgold.sh) to Beagle's.
var exporters = map[string]func(f *eagle.File, source string, now time.Time) []byte{
	"netlist.txt":   Netlist,
	"partlist.txt":  Partlist,
	"pinlist.txt":   Pinlist,
	"netscript.scr": NetScript,
	"directory.txt": Directory,
	"script.scr":    LibraryScript,
}

// The date and the version line differ by design.
var (
	dateLine    = regexp.MustCompile(`at \d+/\d+/\d+ \d+:\d+ [AP]M`)
	versionLine = regexp.MustCompile(`(?m)^([#*] )?(EAGLE Version 9\.6\.1 Copyright.*|` + regexp.QuoteMeta(Signature) + `)\r$`)
	// Library scripts name the library by its full path: keep the base name.
	sourceDir = regexp.MustCompile(`(?m)^(# Exported from )[^\r\n]*/([^/\r\n]+ at )`)
)

func normalize(s string) string {
	s = sourceDir.ReplaceAllString(s, "$1$2")
	s = dateLine.ReplaceAllString(s, "at DATE")
	return versionLine.ReplaceAllString(s, "${1}VERSION\r")
}

// sortAttributes sorts each run of a library script's Attribute lines:
// Eagle writes a technology's attributes in hash order, which changes from
// one Eagle session to the next (two exports of con-lstb.lbr differ).
func sortAttributes(s string) string {
	lines := strings.Split(s, "\n")
	for i := 0; i < len(lines); {
		j := i
		for j < len(lines) && strings.HasPrefix(lines[j], "Attribute ") {
			j++
		}
		sort.Strings(lines[i:j])
		i = j + 1
	}
	return strings.Join(lines, "\n")
}

func TestGolden(t *testing.T) {
	dirs := append(testfix.Glob("../../testdata/golden/export/*"), testfix.Glob("../../testdata/golden/autodesk/export/*")...)
	if len(dirs) == 0 {
		t.Skip("no goldens (tools/exportgold.sh)")
	}
	for _, dir := range dirs {
		name := filepath.Base(dir)
		f, err := eagle.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		upgrade.Upgrade(f)
		for file, fn := range exporters {
			want, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil {
				continue
			}
			got := normalize(string(fn(f, name, time.Now())))
			w := normalize(string(want))
			if file == "script.scr" {
				got, w = sortAttributes(got), sortAttributes(w)
			}
			if got == w {
				continue
			}
			gl, wl := strings.Split(got, "\n"), strings.Split(w, "\n")
			for i := 0; i < max(len(gl), len(wl)); i++ {
				var g, x string
				if i < len(gl) {
					g = gl[i]
				}
				if i < len(wl) {
					x = wl[i]
				}
				if g != x {
					t.Errorf("%s/%s line %d:\n got  %q\n want %q", name, file, i+1, g, x)
					break
				}
			}
		}
	}
}
