// Command ulpcmp runs Beagle's probe ULPs (tools/ulpcmp/probes: each
// prints a drawing's objects with their members) in Eagle on the hidden
// desktop and caches what they print in testdata/ulp/eagle (for a drawing
// outside testdata/, in the same place of the validation folder:
// tools/valdir), for internal/ulp/model's comparison test (TestEagleProbes).
//
//	ulpcmp [-out dir] [drawing ...]
//
// Without drawings, the default set of the base drawings is run: the pair
// tests run on (internal/testfix) and the others of testdata/parity/base.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"beagle/internal/testfix"
	"beagle/tools/refharness/eaglerun"
	"beagle/tools/valdir"
)

// Drawings are the base drawings the probes run on (adder.sch is one of
// Eagle's examples, found in the validation folder only).
var Drawings = []string{
	"testdata/parity/base/{base}.brd", "testdata/parity/base/pair.brd", "testdata/parity/base/filter.brd",
	"testdata/parity/base/spline.brd", "testdata/parity/base/{base}.sch", "testdata/parity/base/pair.sch",
	"testdata/parity/base/filter.sch", "testdata/parity/base/adder.sch", "testdata/parity/base/{lib}.lbr",
	"testdata/parity/base/beagle-test.lbr",
}

// Probe is the probe ULP of a drawing.
func Probe(drawing string) string {
	switch strings.ToLower(filepath.Ext(drawing)) {
	case ".brd":
		return "board"
	case ".sch":
		return "schematic"
	}
	return "library"
}

func main() {
	out := flag.String("out", "", "output directory (default testdata/ulp/eagle, see above)")
	flag.Parse()
	files := flag.Args()
	if len(files) == 0 {
		for _, d := range Drawings {
			if p := testfix.Path(d); testfix.Have(p) {
				files = append(files, p)
			}
		}
	}
	for _, in := range files {
		dir := *out
		if dir == "" {
			dir = valdir.For(in, "testdata/ulp/eagle")
		}
		os.MkdirAll(dir, 0o755)
		if err := run(in, dir); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", in, err)
			continue
		}
		fmt.Println("ok", in)
	}
}

func run(in, outDir string) error {
	probe := Probe(in)
	ulp, _ := filepath.Abs(filepath.Join("tools", "ulpcmp", "probes", probe+".ulp"))
	work, _ := os.MkdirTemp("", "ulpcmp-")
	defer os.RemoveAll(work)
	data, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	name := filepath.Base(in)
	p := filepath.Join(work, name)
	os.WriteFile(p, data, 0o644)
	res := filepath.Join(work, "probe.txt")
	eaglerun.SnapshotDir = filepath.Join("out", "ulpcmp", "dialogs")
	if err := eaglerun.ResetSettings(); err != nil {
		return err
	}
	ws := filepath.ToSlash
	cmd := fmt.Sprintf("RUN '%s' '%s'; QUIT;", ws(ulp), ws(res))
	if _, err := eaglerun.Run("eagle.exe", []string{"-C", cmd, ws(p)}, 180*time.Second); err != nil {
		return err
	}
	b, err := os.ReadFile(res)
	if err != nil {
		return fmt.Errorf("the probe wrote nothing: %v", err)
	}
	// The library probe prints its file's path: without the scratch folder.
	b = bytes.ReplaceAll(b, []byte(ws(work)+"/"), nil)
	return os.WriteFile(filepath.Join(outDir, name+"."+probe+".txt"), b, 0o644)
}
