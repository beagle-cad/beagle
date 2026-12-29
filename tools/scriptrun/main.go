// scriptrun runs an Eagle script in Beagle's editor on a copy of a drawing
// and prints the first error, or writes the result: what tools/parity does
// for Beagle's side, alone, for scripts Eagle rejects (is the error the
// same?) and for quick checks.
//
//	scriptrun [-o out] base.brd|.sch|.lbr script.scr
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"beagle/internal/editor"
)

func main() {
	out := flag.String("o", "", "write the drawing here")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: scriptrun [-o out] drawing script")
		os.Exit(2)
	}
	tmp, _ := os.MkdirTemp("", "scriptrun-")
	defer os.RemoveAll(tmp)
	b, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	in := filepath.Join(tmp, filepath.Base(flag.Arg(0)))
	os.WriteFile(in, b, 0o644)
	e, err := editor.OpenProject(in)
	if err != nil {
		fmt.Println("open:", err)
		os.Exit(1)
	}
	e.Settings = editor.NewSettings()
	if e.Pair != nil {
		e.Pair.Settings = e.Settings
	}
	if err := e.RunScript(flag.Arg(1), os.ReadFile); err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
	fmt.Println("ok")
	if *out != "" {
		if err := e.Save(in); err != nil {
			fmt.Println("save:", err)
			os.Exit(1)
		}
		b, _ := os.ReadFile(in)
		os.WriteFile(*out, b, 0o644)
	}
}
