// Command refharness runs the reference Eagle 9.6.1 installation invisibly
// (on a private Win32 desktop) to produce golden outputs for comparison.
//
//	refharness eagle [-timeout 120s] -- <eagle.exe args...>
//	refharness con   [-timeout 120s] -- <eaglecon.exe args...>
//	refharness resave [-out dir] roots...   (re-save corpus files as 9.6.1)
//	refharness hidden [-timeout 60s] -- program args...   (run any program on the hidden desktop)
//	refharness ui -steps f -out dir -- <eagle.exe args...>   (drive Eagle's windows; see ui.go)
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"beagle/tools/refharness/eaglerun"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: refharness eagle|con [-timeout d] -- args...")
		fmt.Fprintln(os.Stderr, "       refharness resave [-out dir] roots...")
		fmt.Fprintln(os.Stderr, "       refharness hidden [-timeout d] -- program args...")
		fmt.Fprintln(os.Stderr, "       refharness ui -steps f [-out dir] [-timeout d] -- args...")
		os.Exit(2)
	}
	if os.Args[1] == "resave" {
		resave(os.Args[2:])
		return
	}
	if os.Args[1] == "hidden" {
		hidden(os.Args[2:])
		return
	}
	if os.Args[1] == "ui" {
		ui(os.Args[2:])
		return
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	timeout := fs.Duration("timeout", 120*time.Second, "kill Eagle after this long")
	fs.Parse(os.Args[2:])
	exe := map[string]string{"eagle": "eagle.exe", "con": "eaglecon.exe"}[os.Args[1]]
	if exe == "" {
		fmt.Fprintln(os.Stderr, "unknown subcommand", os.Args[1])
		os.Exit(2)
	}
	res, err := eaglerun.Run(exe, fs.Args(), *timeout)
	if res != nil {
		fmt.Printf("exit=%d elapsed=%s\n", res.ExitCode, res.Elapsed.Round(time.Millisecond))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// hidden runs an arbitrary program on the hidden desktop (used to exercise
// Beagle's own GUI without showing windows):
//
//	refharness hidden [-timeout 60s] -- program args...
func hidden(args []string) {
	fs := flag.NewFlagSet("hidden", flag.ExitOnError)
	timeout := fs.Duration("timeout", 60*time.Second, "kill the program after this long")
	fs.Parse(args)
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: refharness hidden [-timeout d] -- program args...")
		os.Exit(2)
	}
	prog, _ := filepath.Abs(fs.Arg(0))
	wd, _ := os.Getwd()
	// The program's own message boxes are part of the run.
	eaglerun.StopOnDialog = false
	res, err := eaglerun.RunPath(prog, wd, fs.Args()[1:], *timeout)
	if res != nil {
		fmt.Printf("exit=%d elapsed=%s\n", res.ExitCode, res.Elapsed.Round(time.Millisecond))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
