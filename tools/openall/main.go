// Command openall opens every drawing under the given paths as Beagle's
// GUI does (the drawing and its schematic or board, linked when
// consistent) and builds its scenes, reporting the files that fail.
//
//	go run ./tools/openall [-v] paths...
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"beagle/internal/editor"
	"beagle/internal/scene"
)

func main() {
	verbose := flag.Bool("v", false, "list every file")
	flag.Parse()
	var files []string
	for _, root := range flag.Args() {
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				switch strings.ToLower(filepath.Ext(p)) {
				case ".sch", ".brd", ".lbr":
					files = append(files, p)
				}
			}
			return nil
		})
	}
	bad := 0
	for _, f := range files {
		if err := open(f); err != nil {
			bad++
			fmt.Printf("FAIL %s: %v\n", f, err)
		} else if *verbose {
			fmt.Printf("ok   %s\n", f)
		}
	}
	fmt.Printf("%d of %d files open\n", len(files)-bad, len(files))
	if bad > 0 {
		os.Exit(1)
	}
}

func open(path string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
		}
	}()
	e, err := editor.OpenProject(path)
	if err != nil {
		return err
	}
	for _, ed := range []*editor.Editor{e, e.Pair} {
		if ed == nil {
			continue
		}
		d := ed.File.Drawing
		switch {
		case d.Board != nil:
			scene.Board(ed.File.Eagle, scene.BoardOptions{})
		case d.Schematic != nil && d.Schematic.Sheets != nil:
			for i := range d.Schematic.Sheets.Sheets {
				scene.Schematic(ed.File.Eagle, i)
			}
		case d.Library != nil:
			lib := d.Library
			if lib.Symbols != nil {
				for _, s := range lib.Symbols.Symbols {
					scene.Symbol(s)
				}
			}
			if lib.Devicesets != nil {
				for _, ds := range lib.Devicesets.Devicesets {
					scene.Deviceset(lib, ds)
				}
			}
		}
	}
	return nil
}
