// Command fabcheck checks a board's manufacturing files (as a CAM job
// wrote them) against the board: opens and shorts read back from the
// copper and the drills, gaps between nets, annular rings, drill
// positions and sizes, mask openings and the outline (internal/fabcheck).
// With -ref, a second set of files (Eagle's, from the same job) is
// checked too and the two are compared layer by layer.
//
//	fabcheck [-res 0.01] [-ref eagle_dir] [-v] job.cam board.brd dir
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"beagle/internal/cam"
	"beagle/internal/eagle"
	"beagle/internal/fabcheck"
	"beagle/internal/upgrade"
)

func main() {
	res := flag.Float64("res", 0.01, "mm per pixel")
	ref := flag.String("ref", "", "a reference output directory (Eagle's) to compare with")
	verbose := flag.Bool("v", false, "list the warnings too")
	jsonOut := flag.String("json", "", "also write a summary as JSON to this file")
	flag.Parse()
	if flag.NArg() != 3 {
		fmt.Fprintln(os.Stderr, "usage: fabcheck [-res mm] [-ref dir] [-v] job.cam board.brd dir")
		os.Exit(2)
	}
	job, err := cam.LoadJob(flag.Arg(0))
	if err != nil {
		fail(err)
	}
	f, err := eagle.ReadFile(flag.Arg(1))
	if err != nil {
		fail(err)
	}
	upgrade.Upgrade(f)
	in := cam.Input{Board: f, Name: strings.TrimSuffix(filepath.Base(flag.Arg(1)), filepath.Ext(flag.Arg(1)))}
	opt := fabcheck.Options{Res: *res}
	sum := map[string]any{}
	rep, bad := report("files", fabcheck.FilesOf(job, in, flag.Arg(2)), f, opt, *verbose)
	sum["files"] = summary(rep)
	if *ref != "" {
		// The reference's own errors are reported but do not fail the run:
		// only the files checked and their difference from it do.
		rrep, _ := report("reference", fabcheck.FilesOf(job, in, *ref), f, opt, *verbose)
		sum["reference"] = summary(rrep)
		d, err := fabcheck.Compare(job, in, *ref, flag.Arg(2), opt)
		if err != nil {
			fail(err)
		}
		fmt.Print(d.String())
		sum["same"] = d.Same()
		sum["diff"] = d.Files
		sum["min_area"] = d.MinArea
		bad = bad || !d.Same()
	}
	if *jsonOut != "" {
		data, _ := json.MarshalIndent(sum, "", " ")
		if err := os.WriteFile(*jsonOut, data, 0o644); err != nil {
			fail(err)
		}
	}
	if bad {
		os.Exit(1)
	}
}

func summary(r *fabcheck.Report) map[string]any {
	var errs, warns []string
	for _, x := range r.Findings {
		if x.Error {
			errs = append(errs, x.String())
		} else {
			warns = append(warns, x.String())
		}
	}
	gaps := map[string]float64{}
	for l, g := range r.MinGap {
		gaps[fmt.Sprint(l)] = g.Width
	}
	open := 0
	for _, n := range r.Pieces {
		open += n - 1
	}
	unrouted := 0
	for _, n := range r.Unrouted {
		unrouted += n
	}
	floating := 0.0
	for _, i := range r.Floating {
		floating += i.Area
	}
	return map[string]any{"errors": errs, "warnings": warns, "floating": floating, "floating_n": len(r.Floating), "holes": r.Holes, "missing": r.Missing, "extra": r.Extra,
		"shorts": r.Shorts, "pieces": r.Pieces, "open": open, "unrouted": unrouted, "min_gap": gaps, "min_ring": r.MinRing,
		"clearance": r.Clearance}
}

func report(label string, fs fabcheck.Files, f *eagle.File, opt fabcheck.Options, verbose bool) (*fabcheck.Report, bool) {
	rep, err := fabcheck.Check(f, fs, opt)
	if err != nil {
		fail(err)
	}
	fmt.Printf("== %s: %d holes matched, %d missing, %d extra; clearance %.3f\n", label, rep.Holes, rep.Missing, rep.Extra, rep.Clearance)
	var ls []int
	for l := range rep.MinGap {
		ls = append(ls, l)
	}
	sort.Ints(ls)
	for _, l := range ls {
		g := rep.MinGap[l]
		fmt.Printf("   layer %d narrowest gap %.3f mm at (%.3f %.3f)\n", l, g.Width, g.At.X, g.At.Y)
	}
	for _, k := range []string{"pad", "via"} {
		if v, ok := rep.MinRing[k]; ok {
			fmt.Printf("   narrowest %s ring %.3f mm\n", k, v)
		}
	}
	open := 0
	for _, n := range rep.Pieces {
		if n > 1 {
			open += n - 1
		}
	}
	fmt.Printf("   %d signals, %d unrouted connections read back, %d shorts\n", len(rep.Pieces), open, len(rep.Shorts))
	errs := 0
	for _, x := range rep.Findings {
		if x.Error {
			errs++
		}
		if x.Error || verbose {
			fmt.Println("   " + x.String())
		}
	}
	return rep, errs > 0
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "fabcheck:", err)
	os.Exit(2)
}
