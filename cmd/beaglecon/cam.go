package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"beagle/internal/cam"
	"beagle/internal/cmdline"
	"beagle/internal/eagle"
	"beagle/internal/upgrade"
)

// camCmd runs a CAM job on a board:
//
//	beaglecon cam -job job.cam [-o dir] board.brd
//
// The schematic next to the board, if any, supplies the bill of material.
func camCmd(args []string) int {
	fs := flag.NewFlagSet("cam", flag.ExitOnError)
	job := fs.String("job", "", "CAM job file (.cam)")
	out := fs.String("o", ".", "output directory")
	fs.Parse(args)
	if *job == "" || fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: beaglecon cam -job job.cam [-o dir] board.brd")
		return 2
	}
	j, err := cam.LoadJob(*job)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	path := fs.Arg(0)
	f, err := eagle.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	upgrade.Upgrade(f)
	in := cam.Input{Board: f, Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))}
	if s, err := eagle.ReadFile(strings.TrimSuffix(path, filepath.Ext(path)) + ".sch"); err == nil {
		upgrade.Upgrade(s)
		in.Schematic = s
		in.SchematicPath, _ = filepath.Abs(strings.TrimSuffix(path, filepath.Ext(path)) + ".sch")
	}
	files, err := cam.Run(j, in, *out)
	for _, f := range files {
		fmt.Println(f)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// eagleCAM accepts Eagle's command line for CAM jobs: -X -dCAMJOB
// -jjob.cam -ooutdir board.brd (the device must be CAMJOB).
func eagleCAM(o cmdline.Options) int {
	device, _ := o.Value('d')
	job, _ := o.Value('j')
	out, _ := o.Value('o')
	if len(o.Files) == 0 {
		fmt.Fprintln(os.Stderr, "beaglecon -X: give a board")
		return 2
	}
	board := o.Files[0]
	if strings.ToUpper(device) != "CAMJOB" {
		fmt.Fprintln(os.Stderr, "only -dCAMJOB is supported (legacy CAM devices are not)")
		return 2
	}
	if out == "" {
		out = filepath.Dir(board)
	}
	return camCmd([]string{"-job", job, "-o", out, board})
}
