// Command perf times Beagle's main operations on drawings: reading (with
// the upgrade of older files), opening in the editor, building the scene,
// airwires, polygon pour and DRC for boards, ERC for schematics, library
// scenes for libraries.
//
//	go run ./tools/perf file...
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"beagle/internal/drc"
	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/pour"
	"beagle/internal/scene"
	"beagle/internal/upgrade"
)

func main() {
	for _, p := range os.Args[1:] {
		fmt.Printf("== %s\n", filepath.Base(p))
		timed := func(what string, f func()) {
			t0 := time.Now()
			f()
			fmt.Printf("   %-12s %8.1f ms\n", what, float64(time.Since(t0).Microseconds())/1000)
		}
		var f *eagle.File
		var err error
		timed("read", func() { f, err = eagle.ReadFile(p) })
		if err != nil {
			fmt.Println("  ", err)
			continue
		}
		timed("upgrade", func() { upgrade.Upgrade(f) })
		timed("open", func() { _, err = editor.Open(p) })
		switch strings.ToLower(filepath.Ext(p)) {
		case ".brd":
			var sc *scene.Scene
			timed("scene", func() { sc = scene.Board(f.Eagle, scene.BoardOptions{}) })
			timed("airwires", func() { scene.Airwires(f.Drawing.Board, sc) })
			timed("pour", func() { pour.Board(f.Drawing.Board, sc, nil) })
			timed("drc", func() { drc.Check(f) })
		case ".sch":
			n := 0
			if f.Drawing.Schematic.Sheets != nil {
				n = len(f.Drawing.Schematic.Sheets.Sheets)
			}
			timed(fmt.Sprintf("scene x%d", n), func() {
				for i := 0; i < n; i++ {
					scene.Schematic(f.Eagle, i)
				}
			})
			e, _ := editor.OpenProject(p)
			if e != nil {
				timed("erc", func() { e.Exec("ERC;") })
			}
		case ".lbr":
			l := f.Drawing.Library
			timed("packages", func() {
				if l.Packages != nil {
					for _, pk := range l.Packages.Packages {
						scene.Package(pk, nil)
					}
				}
			})
			timed("devices", func() {
				if l.Devicesets != nil {
					for _, ds := range l.Devicesets.Devicesets {
						scene.Deviceset(l, ds)
					}
				}
			})
		}
	}
}
