package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"beagle/internal/cmdline"
	"beagle/internal/editor"
)

// eagleMain runs beaglecon with Eagle's command line:
//
//	beaglecon -X -dCAMJOB -jjob.cam [-ooutput] board.brd   CAM processor
//	beaglecon [-Ccommands | -Sscript] [-Usettings] [-N-] drawing
//
// The drawing (".brd" if no extension is given; a new one if it doesn't
// exist) is loaded with its schematic or board, then the commands or the
// script run. Unlike Eagle, beaglecon has no window: it exits when they
// are done (or at QUIT), without saving what wasn't written.
//
// -A (assembly variant) is accepted and ignored, as Eagle 9.6.1 does:
// neither CAM jobs nor editor commands see the variant it names; a
// drawing opens in the variant saved as current, which VARIANT changes.
func eagleMain(args []string) int {
	o := cmdline.Parse(args)
	if o.Flag('X', false) {
		return eagleCAM(o)
	}
	cmd, hasCmd := o.Value('C')
	script, hasScript := o.Value('S')
	if hasCmd && len(o.Files) == 0 && cmd == "" {
		return 0 // -C "": nothing to load or run
	}
	if len(o.Files) == 0 {
		fmt.Fprintln(os.Stderr, "beaglecon: give a drawing to load")
		return 2
	}
	if !hasCmd && !hasScript {
		fmt.Fprintln(os.Stderr, "beaglecon: give commands (-C) or a script (-S) to run")
		return 2
	}
	settings := editor.NewSettings()
	switch u, ok := o.Value('U'); {
	case ok && u == "-":
		// No settings file.
	case ok:
		s, err := editor.LoadSettings(u)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		settings = s
	default:
		if s, err := editor.LoadSettings(editor.SettingsPath()); err == nil {
			settings = s
		}
	}
	editor.SharedSettings = settings
	e, err := openOrCreate(o.Files[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	e.UI = consoleUI{}
	if hasCmd {
		// -C runs the commands and ignores -S.
		err = e.Exec(cmd)
	} else {
		err = e.RunScript(script, os.ReadFile)
	}
	if err != nil && !errors.Is(err, editor.ErrQuit) {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// openOrCreate loads a drawing with its partner, or starts a new one.
func openOrCreate(path string) (*editor.Editor, error) {
	if filepath.Ext(path) == "" {
		path += ".brd"
	}
	if _, err := os.Stat(path); err == nil {
		return editor.OpenProject(path)
	}
	kind, ok := map[string]editor.DrawingKind{".sch": editor.Schematic, ".brd": editor.Board, ".lbr": editor.Library}[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return nil, fmt.Errorf("%s: not a schematic, board or library", path)
	}
	return editor.New(editor.NewDrawing(kind), path)
}

// consoleUI prints what commands show in windows (INFO, HELP, messages).
type consoleUI struct{}

func (consoleUI) Message(msg string)       { fmt.Println(msg) }
func (consoleUI) Window(string, []float64) {}
func (consoleUI) Info(text string)         { fmt.Println(text) }
