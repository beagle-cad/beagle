package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"time"

	"beagle/internal/autoroute"
	"beagle/internal/editor"
)

// autorouteCmd is "beaglecon autoroute [-pre commands] [-o out.brd]
// board.brd": it runs the commands (for instance "SET CONFIRM YES;
// RIPUP;"), then AUTO, and writes the board.
func autorouteCmd(args []string) int {
	fs := flag.NewFlagSet("autoroute", flag.ExitOnError)
	pre := fs.String("pre", "", "commands to run before AUTO")
	sigs := fs.String("signals", "", "signals to route (default: all)")
	strat := fs.String("strategy", "", "router strategy, as for tools/arexp (default: the portfolio)")
	out := fs.String("o", "", "output board (default: overwrite the input)")
	effort := fs.String("effort", "", "Eagle's Effort: low, medium or high, stored in the board as the autorouter dialog does (default: the board's setting)")
	stop := fs.Int("stop", editor.AutorouteStopAfter, "stop once this many variants have routed everything (0: run all)")
	retries := fs.Int("retries", 0, "extra attempts per variant while connections are left (SET AUTOROUTE_RETRIES; 0: one, as Eagle)")
	prof := fs.String("cpuprofile", "", "write a CPU profile here")
	mprof := fs.String("memprofile", "", "write a heap profile here, -memafter into the run")
	mafter := fs.Duration("memafter", time.Minute, "when to write the heap profile")
	quit := fs.Duration("profquit", 0, "stop the CPU profile and exit after this long")
	fs.Parse(args)
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: beaglecon autoroute [-pre commands] [-effort low|medium|high] [-stop n] [-o out.brd] board.brd")
		return 2
	}
	in := fs.Arg(0)
	if *prof != "" {
		pf, err := os.Create(*prof)
		if err == nil {
			pprof.StartCPUProfile(pf)
			defer pprof.StopCPUProfile()
			if *quit > 0 {
				time.AfterFunc(*quit, func() {
					pprof.StopCPUProfile()
					fmt.Fprintf(os.Stderr, "searches ok %d (%d pops) failed %d (%d pops)\n", autoroute.StatOK.Load(), autoroute.PopsOK.Load(), autoroute.StatFail.Load(), autoroute.PopsFail.Load())
					os.Exit(3)
				})
			}
		}
	}
	if *mprof != "" {
		time.AfterFunc(*mafter, func() {
			if mf, err := os.Create(*mprof); err == nil {
				pprof.WriteHeapProfile(mf)
				mf.Close()
			}
		})
	}
	e, err := editor.OpenProject(in)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	e.Settings = editor.NewSettings()
	if *out != "" {
		e.Path = *out
	}
	if *strat != "" {
		st, err := autoroute.ParseStrategy(*strat)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		editor.AutorouteStrategies = []autoroute.Strategy{st}
	}
	editor.AutorouteStopAfter = *stop
	if *effort != "" {
		i := slices.Index([]string{"low", "medium", "high"}, strings.ToLower(*effort))
		if i < 0 {
			fmt.Fprintln(os.Stderr, "-effort is low, medium or high")
			return 2
		}
		p := e.AutorouterParams()
		if p == nil {
			fmt.Fprintln(os.Stderr, "autoroute works in boards")
			return 1
		}
		p.Set("Default", "Efforts", strconv.Itoa(i))
		e.SetAutorouterParams(p)
	}
	if *retries > 0 {
		e.SetAutorouteRetries(*retries)
	}
	if err := e.Exec(*pre + " AUTO " + *sigs + ";"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := e.Save(e.Path); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if s := editor.LastAutoroute; s != nil {
		fmt.Print(s.Report(e.Path))
		fmt.Println("\nVariants:")
		for _, v := range s.Variants {
			fmt.Println("  ", v)
		}
	}
	return 0
}
