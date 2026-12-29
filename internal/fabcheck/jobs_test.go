package fabcheck

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"beagle/internal/cam"
	"beagle/internal/eagle"
	"beagle/internal/testfix"
	"beagle/internal/upgrade"
)

// TestJobsMatchEagle runs Beagle's jobs (testdata/camjobs) on routed boards
// and holds the files to Eagle 9.6.1's from the same job
// (testdata/golden/camjobs/<case>/eagle): the
// same files and drill holes; masks, paste, outline and legends the same
// but for texts; copper differing only in small same-net pour details;
// the same connectivity read back, no narrower gap than Eagle's and no
// error Eagle's files do not have too; the same Gerber job file but for
// the software's name.
func TestJobsMatchEagle(t *testing.T) {
	if testing.Short() {
		t.Skip("two minutes")
	}
	cases := testfix.List("../../testdata/golden/camjobs")
	if len(cases) == 0 {
		t.Skip("no golden CAM jobs")
	}
	for _, dir := range cases {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			jobName, err := os.ReadFile(filepath.Join(dir, "job.txt"))
			if err != nil {
				t.Fatal(err)
			}
			job, err := cam.LoadJob(testfix.Data(filepath.Join("../../testdata/camjobs", strings.TrimSpace(string(jobName)))))
			if err != nil {
				t.Fatal(err)
			}
			boards, _ := filepath.Glob(filepath.Join(dir, "in", "*.brd"))
			if len(boards) != 1 {
				t.Fatalf("%d boards", len(boards))
			}
			f, err := eagle.ReadFile(boards[0])
			if err != nil {
				t.Fatal(err)
			}
			upgrade.Upgrade(f)
			in := cam.Input{Board: f, Name: strings.TrimSuffix(filepath.Base(boards[0]), ".brd")}
			got := t.TempDir()
			if _, err := cam.Run(job, in, got); err != nil {
				t.Fatal(err)
			}
			ref := filepath.Join(dir, "eagle")
			checkJobOutput(t, job, in, f, ref, got)
		})
	}
}

// The largest difference one region of copper may have from Eagle's, and
// all of a file's together (mm²): pour necks and tips.
const (
	maxCopperRegion = 0.5
	maxCopperTotal  = 3.0
	// Legends differ in their texts' glyphs (Beagle's vector font), a
	// little beyond the texts' boxes; a whole text missing is more.
	maxLegendRegion = 1.0
	maxLegendTotal  = 5.0
)

func checkJobOutput(t *testing.T, job *cam.Job, in cam.Input, f *eagle.File, ref, got string) {
	t.Helper()
	opt := Options{Res: 0.01}
	d, err := Compare(job, in, ref, got, opt)
	if err != nil {
		t.Fatal(err)
	}
	copper, legend := map[string]bool{}, map[string]bool{}
	for _, o := range cam.Files(job, in) {
		switch {
		case o.Drill:
		case o.Output.Function == "Copper":
			copper[o.Path] = true
		case o.Output.Function == "Legend":
			legend[o.Path] = true
		}
	}
	for _, fd := range d.Files {
		switch {
		case fd.Missing:
			t.Errorf("%s: not written", fd.Path)
			continue
		case fd.Unexpected:
			t.Errorf("%s: written, Eagle does not write it", fd.Path)
			continue
		}
		for _, h := range fd.Holes {
			t.Errorf("%s: %s", fd.Path, h)
		}
		total := 0.0
		for _, r := range fd.Regions {
			if r.Text || r.Area < d.MinArea {
				continue
			}
			total += r.Area
			limit := 0.0
			switch {
			case copper[fd.Path]:
				limit = maxCopperRegion
			case legend[fd.Path]:
				limit = maxLegendRegion
			}
			if r.Area > limit {
				what := "missing"
				if r.Extra {
					what = "extra"
				}
				t.Errorf("%s: %s %.4f mm² at (%.3f %.3f)", fd.Path, what, r.Area, r.At.X, r.At.Y)
			}
		}
		if (copper[fd.Path] && total > maxCopperTotal) || (legend[fd.Path] && total > maxLegendTotal) {
			t.Errorf("%s: %.3f mm² differ outside texts", fd.Path, total)
		}
	}
	mine, err := Check(f, FilesOf(job, in, got), opt)
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := Check(f, FilesOf(job, in, ref), opt)
	if err != nil {
		t.Fatal(err)
	}
	for sig, n := range theirs.Pieces {
		if mine.Pieces[sig] != n {
			t.Errorf("signal %s: %d pieces of copper, Eagle's files %d", sig, mine.Pieces[sig], n)
		}
	}
	if a, b := shortsKey(mine), shortsKey(theirs); a != b {
		t.Errorf("shorts %s, Eagle's files %s", a, b)
	}
	for l, g := range mine.MinGap {
		if e, ok := theirs.MinGap[l]; ok && g.Width < e.Width-0.015 {
			t.Errorf("layer %d: narrowest gap %.3f at (%.3f %.3f), Eagle's %.3f", l, g.Width, g.At.X, g.At.Y, e.Width)
		}
	}
	kinds := map[string]int{}
	for _, x := range theirs.Errors() {
		kinds[x.Kind]++
	}
	for _, x := range mine.Errors() {
		if kinds[x.Kind] == 0 {
			t.Errorf("%s (not in Eagle's files)", x)
		}
		kinds[x.Kind]--
	}
	// The Gerber job file, but for the software that wrote it and when.
	var jobFile string
	for _, o := range cam.Files(job, in) {
		if !o.Drill {
			jobFile = filepath.Join(filepath.Dir(o.Path), "gerber_job.gbrjob")
			break
		}
	}
	if jobFile != "" {
		a, ea := os.ReadFile(filepath.Join(ref, jobFile))
		b, eb := os.ReadFile(filepath.Join(got, jobFile))
		if ea == nil && (eb != nil || !bytes.Equal(jobLines(a), jobLines(b))) {
			t.Errorf("%s differs:\n%s\n---\n%s", jobFile, jobLines(a), jobLines(b))
		}
	}
}

var identity = regexp.MustCompile(`(?m)^.*"(CreationDate|Application|Vendor)".*\r?\n|^\s*"Version": "(9\.6\.1|0\.1)"\r?\n`)

func jobLines(b []byte) []byte {
	return bytes.ReplaceAll(identity.ReplaceAll(b, nil), []byte("\r\n"), []byte("\n"))
}

func shortsKey(r *Report) string {
	var s []string
	for _, sh := range r.Shorts {
		s = append(s, strings.Join(sh, "+"))
	}
	sort.Strings(s)
	return strings.Join(s, " ")
}
