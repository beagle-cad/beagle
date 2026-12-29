package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"beagle/internal/command"
)

// Application is implemented by a UI that manages several drawings. The
// editor asks it to open files for EDIT (other drawings), OPEN and CLOSE.
type Application interface {
	// OpenDrawing opens (or creates) a drawing file in an editor window.
	OpenDrawing(path string) error
	// CloseDrawing closes the editor of e.
	CloseDrawing(e *Editor) error
}

func (e *Editor) app() (Application, error) {
	if a, ok := e.UI.(Application); ok {
		return a, nil
	}
	return nil, errors.New("this command needs the application")
}

func init() {
	register("OPEN", func(e *Editor) Command { return &openCmd{} })
	register("CLOSE", func(e *Editor) Command { return &closeCmd{} })
	register("USE", func(e *Editor) Command { return &useCmd{} })
	register("QUIT", func(e *Editor) Command { return &quitCmd{} })
}

// --- OPEN / CLOSE --------------------------------------------------------------

type openCmd struct{ name string }

func (c *openCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.name = t.Text
	return true, nil
}
func (c *openCmd) Click(e *Editor, cl Click) error { return nil }
func (c *openCmd) End(e *Editor) error {
	name := c.name
	c.name = ""
	if name == "" {
		return nil
	}
	a, err := e.app()
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(name), ".lbr") {
		name += ".lbr"
	}
	return a.OpenDrawing(e.settings().findLibraryFile(name))
}

type closeCmd struct{}

func (c *closeCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }
func (c *closeCmd) Click(e *Editor, cl Click) error                { return nil }
func (c *closeCmd) End(e *Editor) error {
	a, err := e.app()
	if err != nil {
		return err
	}
	return a.CloseDrawing(e)
}

// --- USE ---------------------------------------------------------------------

type useCmd struct{ any bool }

func (c *useCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.any = true
	return true, e.settings().use(t.Text)
}
func (c *useCmd) Click(e *Editor, cl Click) error { return nil }
func (c *useCmd) End(e *Editor) error {
	if !c.any {
		e.UI.Info("Libraries in use:\n" + strings.Join(e.settings().Used, "\n"))
	}
	c.any = false
	return nil
}

// use applies one USE parameter: "-*" drops all libraries, "-name" drops
// matching ones, a directory marks all its libraries, and a name (with
// wildcards, ".lbr" optional) marks matching libraries in the library path.
func (s *Settings) use(arg string) error {
	if arg == "-*" {
		s.Used, s.UsedExplicit = nil, true
		return nil
	}
	if strings.HasPrefix(arg, "-") {
		s.explicitUse()
		pat := libPattern(arg[1:])
		var keep []string
		for _, u := range s.Used {
			if ok, _ := filepath.Match(strings.ToLower(pat), strings.ToLower(filepath.Base(u))); !ok {
				keep = append(keep, u)
			}
		}
		s.Used = keep
		return nil
	}
	if strings.HasPrefix(strings.ToLower(arg), "urn:") {
		s.addUsed(arg)
		return nil
	}
	s.explicitUse()
	if st, err := os.Stat(arg); err == nil && st.IsDir() {
		m, _ := filepath.Glob(filepath.Join(arg, "*.lbr"))
		sort.Strings(m)
		for _, p := range m {
			s.addUsed(p)
		}
		return nil
	}
	pat := libPattern(arg)
	var found []string
	if filepath.IsAbs(pat) || strings.ContainsAny(pat, `/\`) {
		found, _ = filepath.Glob(pat)
	} else {
		for _, p := range s.LibraryFiles() {
			if ok, _ := filepath.Match(strings.ToLower(pat), strings.ToLower(filepath.Base(p))); ok {
				found = append(found, p)
			}
		}
	}
	if len(found) == 0 {
		return fmt.Errorf("USE: library %s not found", arg)
	}
	sort.Strings(found)
	for _, p := range found {
		s.addUsed(p)
	}
	return nil
}

func libPattern(name string) string {
	if !strings.EqualFold(filepath.Ext(name), ".lbr") && !strings.HasSuffix(name, "*") {
		return name + ".lbr"
	}
	return name
}

func (s *Settings) addUsed(p string) {
	for _, u := range s.Used {
		if strings.EqualFold(u, p) {
			return
		}
	}
	s.Used = append(s.Used, p)
}

// findLibraryFile resolves a library file name against the library path;
// unknown names resolve to the first library directory (a new library).
func (s *Settings) findLibraryFile(name string) string {
	if filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) {
		return name
	}
	for _, dir := range s.LibraryPath {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if len(s.LibraryPath) > 0 {
		return filepath.Join(s.LibraryPath[0], name)
	}
	return name
}

// --- QUIT --------------------------------------------------------------------

// ErrQuit ends a script or command line run without a UI (QUIT).
var ErrQuit = errors.New("QUIT")

// Quitter is implemented by UIs that can end the program (asking about
// unsaved drawings).
type Quitter interface {
	Quit()
}

type quitCmd struct{}

func (c *quitCmd) Param(e *Editor, t command.Token) (bool, error) { return false, nil }
func (c *quitCmd) Click(e *Editor, cl Click) error                { return nil }
func (c *quitCmd) End(e *Editor) error {
	if q, ok := e.UI.(Quitter); ok {
		q.Quit()
		return nil
	}
	return ErrQuit
}
