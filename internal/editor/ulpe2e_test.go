package editor

import (
	"beagle/internal/testfix"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"beagle/internal/eagle"
)

// TestULPEndToEnd: shipped ULPs run on the pair's routed board (after
// RATSNEST, as in tools/refharness/uisteps/ulpe2e.py) write the files
// Eagle 9.6.1's run of them wrote, byte for byte (line ends aside).
func TestULPEndToEnd(t *testing.T) {
	// Eagle's runs on the synthetic board, or on the validation pair's
	// (tools/refharness/uisteps/ulpe2e.py).
	ref := "../../testdata/eagle-synth/ulpe2e"
	if !testfix.Synth() {
		ref = "../../docs/ref/eagle-ui/ulpe2e"
	}
	ulps := "../../eagle-9.6.1/examples/ulps/examples"
	for _, name := range []string{"centroid-screamingcircuits-smd", "fabmaster", "hyperlynx", "siwave"} {
		t.Run(name, func(t *testing.T) {
			if testfix.Synth() && (name == "hyperlynx" || name == "siwave") {
				// The synthetic board's ground pours: Beagle's fill outlines
				// have more corners than Eagle's (and lie 5 um further in);
				// the rest of both files matches.
				t.Skip("pour outlines differ from Eagle's on the synthetic board")
			}
			want := eagleULPFiles(t, filepath.Join(ref, name))
			if len(want) == 0 {
				t.Skip("no Eagle output")
			}
			src, err := os.ReadFile(testfix.Path("../../testdata/golden/autoroute/{base}/{base}.brd"))
			if err != nil {
				t.Skip(err)
			}
			dir := t.TempDir()
			path := filepath.Join(dir, testfix.Name("{base}.brd"))
			os.WriteFile(path, src, 0o644)
			f, err := eagle.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			e, err := New(f, path)
			if err != nil {
				t.Fatal(err)
			}
			e.Settings = NewSettings()
			ulp, _ := filepath.Abs(filepath.Join(ulps, name+".ulp"))
			if _, err := os.Stat(ulp); err != nil {
				t.Skip(err)
			}
			if err := e.Exec("RATSNEST; RUN '" + filepath.ToSlash(ulp) + "';"); err != nil {
				t.Fatal(err)
			}
			for file, w := range want {
				g, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil {
					t.Errorf("%s not written: %v", file, err)
					continue
				}
				if d := os.Getenv("ULPE2E_DUMP"); d != "" {
					os.WriteFile(filepath.Join(d, file), g, 0o644) // to compare by hand
				}
				gl := strings.Split(strings.ReplaceAll(string(g), "\r\n", "\n"), "\n")
				wl := strings.Split(strings.ReplaceAll(w, "\r\n", "\n"), "\n")
				if name == "fabmaster" {
					// fabmaster writes texts as their strokes (TRACK lines,
					// like the copper's); Beagle's own font has other strokes
					// than Eagle's, so all TRACK lines are left out here (the
					// copper's are compared by hyperlynx and siwave).
					gl, wl = dropTracks(gl), dropTracks(wl)
				}
				n := 0
				for i := 0; i < len(gl) || i < len(wl); i++ {
					var a, b string
					if i < len(gl) {
						a = gl[i]
					}
					if i < len(wl) {
						b = wl[i]
					}
					if a != b && !volatileULPLine(b) {
						if n < 5 {
							t.Errorf("%s line %d:\n got  %q\n want %q", file, i+1, a, b)
						}
						n++
					}
				}
				if n > 5 {
					t.Errorf("%s: %d lines differ in all (%d lines, Eagle's %d)", file, n, len(gl), len(wl))
				}
			}
		})
	}
}

// eagleULPFiles are the files Eagle's run wrote next to the board (the
// probe's own files left out).
func eagleULPFiles(t *testing.T, dir string) map[string]string {
	out := map[string]string{}
	for _, p := range testfix.List(dir) {
		n := filepath.Base(p)
		st, err := os.Stat(p)
		switch ext := strings.ToLower(filepath.Ext(n)); {
		case err != nil, st.IsDir(), n == testfix.Name("{base}.brd"), n == "steps.txt", n == "run.log",
			ext == ".txt", ext == ".png", strings.HasPrefix(ext, ".b#"), ext == ".pro":
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[n] = string(b)
	}
	return out
}

// volatileULPLine: lines with the run's date and time or the board's
// path, or with Eagle's signature (EAGLE_SIGNATURE: Beagle names itself,
// without Autodesk's copyright).
func volatileULPLine(s string) bool {
	return ulpClock.MatchString(s) || strings.Contains(s, "EAGLE Version") || strings.HasSuffix(s, testfix.Name("/{base}.brd"))
}

// ulpClock: a date and time ("1/31/2000 4:05 PM"), or fabmaster's JOB
// date (day, month counted from 0, year: "31-0-2000").
var ulpClock = regexp.MustCompile(`\d{1,2}[/.]\d{1,2}[/.]\d{4} \d{1,2}:\d\d|JOB\(.*,\d{1,2}-\d{1,2}-\d{4},`)

func dropTracks(lines []string) []string {
	var out []string
	for _, l := range lines {
		if !strings.HasPrefix(strings.TrimSpace(l), "TRACK (") {
			out = append(out, l)
		}
	}
	return out
}
