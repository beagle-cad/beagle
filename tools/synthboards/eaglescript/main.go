// Command eaglescript runs an Eagle script on a drawing in Eagle 9.6.1 on
// the hidden desktop, from the parity tests' pristine settings, and lets
// Eagle write the drawing (and any it opened, with the script's own WRITE
// commands): what genpair.py builds the synthetic pair with.
//
//	eaglescript [-accept Title]... [-timeout 120s] drawing script
//
// The drawing is changed in place.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"beagle/tools/refharness/eaglerun"
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func main() {
	var accept list
	flag.Var(&accept, "accept", "answer this dialog title with its default button (repeatable)")
	timeout := flag.Duration("timeout", 120*time.Second, "kill Eagle after this long")
	snaps := flag.String("dialogs", "", "save pictures of unexpected dialogs here")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: eaglescript [-accept Title] drawing script")
		os.Exit(2)
	}
	drawing, _ := filepath.Abs(flag.Arg(0))
	script, _ := filepath.Abs(flag.Arg(1))
	if *snaps != "" {
		eaglerun.SnapshotDir = *snaps
	}
	if err := eaglerun.ResetSettings(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	eaglerun.AcceptTitles = accept
	ws := filepath.ToSlash
	res, err := eaglerun.Run("eagle.exe", []string{"-C", fmt.Sprintf("SCRIPT '%s'; WRITE; QUIT;", ws(script)), ws(drawing)}, *timeout)
	if res != nil {
		fmt.Printf("exit=%d elapsed=%s dialogs=%v\n", res.ExitCode, res.Elapsed.Round(time.Millisecond), res.Dialogs)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
