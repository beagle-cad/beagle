package cam

import (
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"beagle/internal/eagle"
	"beagle/internal/gerber"
	"beagle/internal/imgdiff"
	"beagle/internal/testfix"
	"beagle/internal/upgrade"
)

// TestAgainstEagle runs the CAM jobs of testdata/golden/cam/*/in on their
// boards and compares the files with Eagle's (out). Gerber files are
// rendered and compared pixel by pixel; silkscreens are skipped (Beagle's
// vector font differs by design) and copper may differ by its texts.
func TestAgainstEagle(t *testing.T) {
	cases := testfix.List("../../testdata/golden/cam")
	if len(cases) == 0 {
		t.Skip("no CAM goldens")
	}
	for _, dir := range cases {
		job, err := LoadJob(filepath.Join(dir, "in", "job.cam"))
		if err != nil {
			continue
		}
		boards, _ := filepath.Glob(filepath.Join(dir, "in", "*.brd"))
		if len(boards) != 1 {
			continue
		}
		t.Run(filepath.Base(dir), func(t *testing.T) {
			f, err := eagle.ReadFile(boards[0])
			if err != nil {
				t.Fatal(err)
			}
			upgrade.Upgrade(f)
			name := strings.TrimSuffix(filepath.Base(boards[0]), ".brd")
			in := Input{Board: f, Name: name}
			sch := strings.TrimSuffix(boards[0], ".brd") + ".sch"
			if s, err := eagle.ReadFile(sch); err == nil {
				in.Schematic, in.SchematicPath = s, sch
			}
			out := t.TempDir()
			if _, err := Run(job, in, out); err != nil {
				t.Fatal(err)
			}
			compareDir(t, filepath.Join(dir, "out"), out)
		})
	}
}

func compareDir(t *testing.T, want, got string) {
	filepath.WalkDir(want, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(want, p)
		gp := filepath.Join(got, rel)
		if _, err := os.Stat(gp); err != nil {
			t.Errorf("%s: not written", rel)
			return nil
		}
		low := strings.ToLower(rel)
		switch ext := filepath.Ext(low); ext {
		case ".gbr", ".ger":
			if strings.Contains(low, "silkscreen") {
				return nil
			}
			limit := 0.002
			if strings.Contains(low, "copper") || strings.Contains(low, "layer") || strings.Contains(low, "plane") {
				limit = 0.05 // texts and small pour differences
			}
			if r := renderDiff(p, gp); r > limit {
				t.Errorf("%s: %.3f%% of pixels differ (limit %.1f%%)", rel, 100*r, 100*limit)
			}
		case ".xln":
			a, b := drillCounts(p), drillCounts(gp)
			if a != b {
				t.Errorf("%s: drills %s, want %s", rel, b, a)
			}
		case ".txt":
			a, b := textLines(p), textLines(gp)
			if strings.HasPrefix(a, "Partlist exported") {
				// The first line names the file and the time.
				a, b = a[strings.Index(a, "\n"):], b[strings.Index(b, "\n"):]
			}
			if a != b {
				t.Errorf("%s: differs", rel)
			}
		case ".dxf":
			if sortedDXF(p) != sortedDXF(gp) {
				t.Errorf("%s: differs", rel)
			}
		}
		return nil
	})
}

func renderDiff(a, b string) float64 {
	read := func(p string) *gerber.Image {
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		im, _ := gerber.ParseGerber(f)
		return im
	}
	ia, ib := read(a), read(b)
	if ia == nil || ib == nil {
		return 1
	}
	area := ia.Bounds().Union(ib.Bounds()).Inflate(1)
	if area.Empty() {
		return 0
	}
	bit := func(im *gerber.Image) *imgdiff.Bitmap {
		m := gerber.Render(im, area, 400)
		g := image.NewGray(m.Bounds())
		for i, v := range m.Pix {
			if v >= 128 {
				g.Pix[i] = 255
			}
		}
		return imgdiff.FromImage(g)
	}
	return imgdiff.Compare(bit(ia), bit(ib), 0, 1).Fraction
}

func drillCounts(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	d, _ := gerber.ParseExcellon(f)
	m := map[string]int{}
	for _, h := range d.Holes {
		m[fmt.Sprintf("%.3f", h.Dia)]++
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var s []string
	for _, k := range keys {
		s = append(s, k+":"+strconv.Itoa(m[k]))
	}
	return strings.Join(s, " ")
}

func textLines(p string) string {
	data, _ := os.ReadFile(p)
	return string(data)
}

func sortedDXF(p string) string {
	data, _ := os.ReadFile(p)
	ls := strings.Split(string(data), "\n")
	for i := range ls {
		if i > 0 && ls[i-1] == "$TDCREATE" && i+1 < len(ls) {
			ls[i+1] = ""
		}
	}
	sort.Strings(ls)
	return strings.Join(ls, "\n")
}
