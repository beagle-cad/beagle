package main

import (
	"flag"
	"fmt"
	"os"

	"beagle/internal/editor"
	"beagle/internal/mcp"
	"beagle/internal/starter"
)

type multiFlag []string

func (m *multiFlag) String() string     { return fmt.Sprint(*m) }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// mcpCmd is "beaglecon mcp [-root dir]... [-lib dir]... [-U settings]":
// Beagle's MCP server on stdin and stdout (docs/mcp.md).
func mcpCmd(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	var roots, libs multiFlag
	fs.Var(&roots, "root", "a directory tools may read and write (repeatable; default the working directory)")
	fs.Var(&libs, "lib", "a library directory, added to the settings' library path (repeatable)")
	settings := fs.String("U", "", "settings file to read (- for none; default Beagle's own)")
	eagleDirs := fs.Bool("eagle", false, "add the folders of an Eagle installation (Documents\\EAGLE, AppData\\Roaming\\Eagle\\lbr) for this run")
	fs.Parse(args)

	s := editor.NewSettings()
	switch *settings {
	case "-":
	case "":
		if l, err := editor.LoadSettings(editor.SettingsPath()); err == nil {
			s = l
		}
	default:
		l, err := editor.LoadSettings(*settings)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		s = l
	}
	if *settings != "-" {
		// As the GUI's start: Beagle's own libraries, CAM jobs and
		// design rules in the user's Beagle folder.
		starter.Setup(s)
	}
	if *eagleDirs {
		starter.AddEagleDirs(s)
	}
	s.LibraryPath = append(s.LibraryPath, libs...)

	// Only MCP messages may reach stdout: anything printed elsewhere goes
	// to stderr.
	out := os.Stdout
	os.Stdout = os.Stderr
	srv := mcp.New(mcp.Options{Roots: roots, Settings: s, Version: "0.1", Log: os.Stderr})
	if err := srv.Serve(os.Stdin, out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
