// Command drccheck runs Eagle's DRC (or ERC) on a drawing on the hidden
// desktop and saves the errors Eagle reports, using Beagle's own
// export-errors.ulp. The results are cached under the drawing's name in
// testdata/drc/eagle, or for a drawing outside testdata/ in the same place
// of the validation folder (tools/valdir).
//
//	drccheck [-erc] [-out dir] drawing.brd ...
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"beagle/tools/refharness/eaglerun"
	"beagle/tools/valdir"
)

func main() {
	erc := flag.Bool("erc", false, "run ERC (schematics) instead of DRC")
	out := flag.String("out", "", "output directory (default testdata/drc/eagle, see above)")
	flag.Parse()
	ulp, _ := filepath.Abs("tools/drccheck/export-errors.ulp")
	for _, in := range flag.Args() {
		dir := *out
		if dir == "" {
			dir = valdir.For(in, "testdata/drc/eagle")
		}
		os.MkdirAll(dir, 0o755)
		if err := run(in, ulp, dir, *erc); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", in, err)
			continue
		}
		fmt.Println("ok", in)
	}
}

func run(in, ulp, outDir string, erc bool) error {
	work, _ := os.MkdirTemp("", "drccheck-")
	defer os.RemoveAll(work)
	data, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	name := filepath.Base(in)
	p := filepath.Join(work, name)
	os.WriteFile(p, data, 0o644)
	res := filepath.Join(work, "errors.txt")
	check := "DRC;"
	if erc {
		check = "ERC;"
	}
	eaglerun.SnapshotDir = filepath.Join("out", "drccheck", "dialogs")
	if err := eaglerun.ResetSettings(); err != nil {
		return err
	}
	ws := filepath.ToSlash
	cmd := fmt.Sprintf("%s RUN '%s' '%s'; QUIT;", check, ws(ulp), ws(res))
	if _, err := eaglerun.Run("eagle.exe", []string{"-C", cmd, ws(p)}, 180*time.Second); err != nil {
		return err
	}
	b, err := os.ReadFile(res)
	if err != nil {
		return fmt.Errorf("no error list written: %v", err)
	}
	return os.WriteFile(filepath.Join(outDir, name+".txt"), b, 0o644)
}
