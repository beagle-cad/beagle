// Command beaglecon is Beagle's command-line tool.
//
//	beaglecon roundtrip [-v] [-golden dir] paths...
//
// roundtrip reads each .sch/.brd/.lbr file and writes it back. For files
// already in Eagle 9.6.1 format the output must match the input byte for
// byte. With -golden, each input is compared instead against Eagle's own
// re-save of that file found under dir (as produced by refharness resave).
// Binary (Eagle 5) drawings are read and, without -golden, only counted.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/upgrade"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	// Eagle's command line (-X for CAM jobs, -C, -S, -U, -N).
	if strings.HasPrefix(os.Args[1], "-") {
		os.Exit(eagleMain(os.Args[1:]))
	}
	switch os.Args[1] {
	case "roundtrip":
		os.Exit(roundtrip(os.Args[2:]))
	case "export-image":
		os.Exit(exportImage(os.Args[2:]))
	case "cam":
		os.Exit(camCmd(os.Args[2:]))
	case "autoroute":
		os.Exit(autorouteCmd(os.Args[2:]))
	case "mcp":
		os.Exit(mcpCmd(os.Args[2:]))
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: beaglecon roundtrip [-v] [-golden dir] paths...")
	fmt.Fprintln(os.Stderr, "       beaglecon mcp [-root dir]... [-lib dir]... [-U settings.json]")
	os.Exit(2)
}

func collect(roots []string) []string {
	var files []string
	for _, root := range roots {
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
	return files
}

func roundtrip(args []string) int {
	fs := flag.NewFlagSet("roundtrip", flag.ExitOnError)
	verbose := fs.Bool("v", false, "print every file")
	golden := fs.String("golden", "", "directory holding Eagle re-saves of the inputs")
	maxShow := fs.Int("show", 3, "differences to show per failing file")
	outDir := fs.String("out", "", "write Beagle's output of differing files here")
	fs.Parse(args)
	files := collect(fs.Args())
	pass, fail, skipped, binary := 0, 0, 0, 0
	for _, path := range files {
		want, err := os.ReadFile(path)
		if err != nil {
			fmt.Println("ERROR", path, err)
			fail++
			continue
		}
		if *golden != "" {
			g := filepath.Join(*golden, filepath.ToSlash(path))
			want, err = os.ReadFile(g)
			if err != nil {
				skipped++
				continue
			}
		}
		// ReadFile: Eagle 5's binary drawings too.
		f, err := eagle.ReadFile(path)
		if err != nil {
			fmt.Println("PARSE", path, err)
			fail++
			continue
		}
		if eagle.IsBinary(mustRead(path)) && *golden == "" {
			// Written back as XML: nothing to compare byte for byte.
			binary++
			if *verbose {
				fmt.Println("BIN ", path)
			}
			continue
		}
		if *golden != "" {
			// Eagle's re-saves are upgraded to its version.
			upgrade.Upgrade(f)
		}
		var got bytes.Buffer
		if err := eagle.Write(&got, f.Eagle); err != nil {
			fmt.Println("WRITE", path, err)
			fail++
			continue
		}
		if bytes.Equal(got.Bytes(), want) {
			pass++
			if *verbose {
				fmt.Println("OK  ", path)
			}
			continue
		}
		fail++
		fmt.Println("DIFF", path)
		if *outDir != "" {
			o := filepath.Join(*outDir, filepath.ToSlash(path))
			os.MkdirAll(filepath.Dir(o), 0o755)
			os.WriteFile(o, got.Bytes(), 0o644)
		}
		showDiff(want, got.Bytes(), *maxShow)
		for _, w := range f.Warnings {
			fmt.Println("     warning:", w)
		}
	}
	fmt.Printf("%d identical, %d different, %d without golden", pass, fail, skipped)
	if binary > 0 {
		fmt.Printf(", %d binary read (not compared without -golden)", binary)
	}
	fmt.Println()
	if fail > 0 {
		return 1
	}
	return 0
}

func mustRead(p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		panic(err)
	}
	return b
}

// showDiff prints the first few differing lines with line numbers. It does a
// simple line-by-line comparison with resynchronization on a short window.
func showDiff(want, got []byte, max int) {
	wl := strings.Split(string(want), "\n")
	gl := strings.Split(string(got), "\n")
	i, j, shown := 0, 0, 0
	for i < len(wl) && j < len(gl) && shown < max {
		if wl[i] == gl[j] {
			i++
			j++
			continue
		}
		fmt.Printf("     line %d:\n       want: %s\n       got:  %s\n", i+1, clip(wl[i]), clip(gl[j]))
		shown++
		// Try to resync: look ahead a little in either stream.
		synced := false
		for k := 1; k < 8 && !synced; k++ {
			if i+k < len(wl) && wl[i+k] == gl[j] {
				i += k
				synced = true
			} else if j+k < len(gl) && gl[j+k] == wl[i] {
				j += k
				synced = true
			}
		}
		if !synced {
			i++
			j++
		}
	}
	if len(wl) != len(gl) {
		fmt.Printf("     lines: want %d, got %d\n", len(wl), len(gl))
	}
}

func clip(s string) string {
	if len(s) > 160 {
		return s[:160] + "..."
	}
	return s
}
