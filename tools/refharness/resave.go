package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"beagle/tools/refharness/eaglerun"
)

// resave opens every .sch/.brd/.lbr under the given roots in Eagle and writes
// it back out as a 9.6.1 file. The originals are copied to a work directory
// first so the source tree is never touched. Output mirrors the input tree.
func resave(args []string) {
	fs := flag.NewFlagSet("resave", flag.ExitOnError)
	out := fs.String("out", "testdata/golden/resave", "output directory")
	work := fs.String("work", os.TempDir(), "scratch directory")
	timeout := fs.Duration("timeout", 300*time.Second, "per-file timeout")
	skipExisting := fs.Bool("skip-existing", true, "skip files already re-saved")
	write7 := fs.Bool("write7", false, "save for EAGLE 7.x (WRITE 7)")
	fs.Parse(args)
	var files []string
	for _, root := range fs.Args() {
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".sch", ".brd", ".lbr":
				files = append(files, p)
			}
			return nil
		})
	}
	snap := filepath.Join(*out, "_dialogs")
	eaglerun.SnapshotDir = snap
	ok, failed := 0, 0
	log, _ := os.OpenFile(filepath.Join(*out, "resave.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if log == nil {
		os.MkdirAll(*out, 0o755)
		log, _ = os.OpenFile(filepath.Join(*out, "resave.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	}
	defer log.Close()
	for i, src := range files {
		rel := filepath.ToSlash(src)
		dst, _ := filepath.Abs(filepath.Join(*out, rel))
		if *skipExisting {
			if _, err := os.Stat(dst); err == nil {
				continue
			}
		}
		os.MkdirAll(filepath.Dir(dst), 0o755)
		wd, _ := os.MkdirTemp(*work, "resave-")
		in := filepath.Join(wd, filepath.Base(src))
		if err := copyFile(src, in); err != nil {
			fmt.Fprintln(log, "FAIL", rel, err)
			failed++
			continue
		}
		cmd := fmt.Sprintf("WRITE '%s'; QUIT;", dst)
		if *write7 {
			cmd = fmt.Sprintf("WRITE 7 '%s'; QUIT;", dst)
		}
		res, err := eaglerun.Run("eagle.exe", []string{"-C", cmd, in}, *timeout)
		os.RemoveAll(wd)
		status := "OK"
		if err != nil {
			status = "FAIL " + err.Error()
			failed++
		} else if _, serr := os.Stat(dst); serr != nil {
			status = "FAIL no output"
			failed++
		} else {
			ok++
		}
		el := time.Duration(0)
		if res != nil {
			el = res.Elapsed.Round(time.Millisecond)
		}
		line := fmt.Sprintf("[%d/%d] %s %s %s", i+1, len(files), status, el, rel)
		fmt.Println(line)
		fmt.Fprintln(log, line)
	}
	fmt.Printf("done: %d ok, %d failed\n", ok, failed)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
