package mcp

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/editor"
)

// Options configure a server.
type Options struct {
	// Roots are the directories tool arguments may name files in
	// (absolute, cleaned). None: the working directory.
	Roots []string
	// Settings give the library path; they are never saved.
	Settings *editor.Settings
	Version  string
	// Log receives diagnostics (default os.Stderr). Never stdout.
	Log io.Writer
}

// Server holds the open drawings. It handles one request at a time.
type Server struct {
	opt  Options
	docs map[string]*doc
	libs *libIndex
}

// doc is an open drawing.
type doc struct {
	path   string
	ed     *editor.Editor
	ui     *captureUI
	job    *editor.AutorouteJob // while the autorouter runs (boards)
	effort string               // the running job's Effort
}

// New makes a server.
func New(opt Options) *Server {
	if len(opt.Roots) == 0 {
		wd, _ := os.Getwd()
		opt.Roots = []string{wd}
	}
	for i, r := range opt.Roots {
		if a, err := filepath.Abs(r); err == nil {
			opt.Roots[i] = filepath.Clean(a)
		}
	}
	if opt.Settings == nil {
		opt.Settings = editor.NewSettings()
	}
	if opt.Version == "" {
		opt.Version = "dev"
	}
	if opt.Log == nil {
		opt.Log = os.Stderr
	}
	// Libraries made in the roots are found like the others: the roots
	// are on the library path, and in use even when USE chose libraries.
	s := &Server{opt: opt, docs: map[string]*doc{}}
	for _, r := range opt.Roots {
		on := false
		for _, l := range opt.Settings.LibraryPath {
			if strings.EqualFold(filepath.Clean(l), r) {
				on = true
			}
		}
		if !on {
			opt.Settings.LibraryPath = append(opt.Settings.LibraryPath, r)
		}
	}
	for _, f := range opt.Settings.LibraryFiles() {
		if s.inRoot(f) {
			s.useLibrary(f)
		}
	}
	return s
}

// inRoot reports whether a file lies in a root.
func (s *Server) inRoot(p string) bool {
	_, err := s.resolve(p)
	return err == nil
}

// useLibrary puts a library file in use (in memory: the settings are never
// saved) and has search_library read the libraries again.
func (s *Server) useLibrary(path string) {
	set := s.opt.Settings
	if (set.UsedExplicit || len(set.Used) > 0) && !set.IsUsed(path) {
		set.SetUsed(path, true)
	}
	s.libs = nil
}

func (s *Server) logf(format string, args ...any) {
	fmt.Fprintf(s.opt.Log, "beagle mcp: "+format+"\n", args...)
}

// shutdown stops routing and reports unsaved drawings (they are not
// saved).
func (s *Server) shutdown() {
	var dirty []string
	for _, d := range s.docs {
		if d.job != nil {
			d.job.Cancel()
			d.job = nil
		}
		if d.ed.Dirty() {
			dirty = append(dirty, d.path)
		}
	}
	sort.Strings(dirty)
	for _, p := range dirty {
		s.logf("not saved: %s", p)
	}
}

func docKey(p string) string { return strings.ToLower(filepath.Clean(p)) }

// resolve makes a tool's path absolute and checks it lies in a root.
func (s *Server) resolve(p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", errors.New("empty path")
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(s.opt.Roots[0], p)
	}
	p = filepath.Clean(p)
	lp := strings.ToLower(p)
	for _, r := range s.opt.Roots {
		lr := strings.ToLower(r)
		if lp == lr || strings.HasPrefix(lp, strings.TrimSuffix(lr, string(filepath.Separator))+string(filepath.Separator)) {
			return p, nil
		}
	}
	return "", fmt.Errorf("path is outside the allowed directories (%s): %s", strings.Join(s.opt.Roots, ", "), p)
}

// adopt registers an editor and its schematic or board partner.
func (s *Server) adopt(e *editor.Editor) {
	for _, x := range []*editor.Editor{e, e.Pair, e.Unlinked} {
		if x == nil || x.Path == "" || s.registered(x) {
			continue
		}
		k := docKey(x.Path)
		ui := &captureUI{}
		x.UI = ui
		x.Settings = s.opt.Settings
		s.docs[k] = &doc{path: x.Path, ed: x, ui: ui}
	}
}

func (s *Server) registered(e *editor.Editor) bool {
	for _, d := range s.docs {
		if d.ed == e {
			return true
		}
	}
	return false
}

// rekey follows drawings that were saved under new names (a linked
// schematic and board are saved, and renamed, together).
func (s *Server) rekey() {
	m := map[string]*doc{}
	for _, d := range s.docs {
		d.path = d.ed.Path
		m[docKey(d.path)] = d
	}
	s.docs = m
}

// docFor finds an open drawing by a tool's path.
func (s *Server) docFor(p string) (*doc, error) {
	a, err := s.resolve(p)
	if err != nil {
		return nil, err
	}
	d := s.docs[docKey(a)]
	if d == nil {
		return nil, &toolError{msg: "not open: " + a + ". Call open first."}
	}
	return d, nil
}

// partner is the open schematic of a board or board of a schematic.
func (s *Server) partner(d *doc) *doc {
	for _, x := range []*editor.Editor{d.ed.Pair, d.ed.Unlinked} {
		if x != nil {
			if p := s.docs[docKey(x.Path)]; p != nil {
				return p
			}
		}
	}
	return nil
}

var errBusy = &toolError{msg: "the autorouter is running on this board; call autoroute to wait for it or cancel it"}

// busy fails while the autorouter works on d or its partner.
func (s *Server) busy(d *doc) error {
	if d.job != nil {
		return errBusy
	}
	if p := s.partner(d); p != nil && p.job != nil {
		return errBusy
	}
	return nil
}

// exec runs command text in d and returns what the editors printed.
func (s *Server) exec(d *doc, text string) ([]string, error) {
	if err := s.busy(d); err != nil {
		return nil, err
	}
	err := d.ed.Exec(text)
	if editor.IsPaused(err) || errors.Is(err, editor.ErrQuit) {
		err = nil
	}
	s.adopt(d.ed)
	s.rekey() // WRITE name renames
	if d.ed.Kind == editor.Library && strings.Contains(strings.ToUpper(text), "WRITE") {
		s.useLibrary(d.ed.Path)
	}
	out := d.ui.take()
	if p := s.partner(d); p != nil {
		out = append(out, p.ui.take()...)
	}
	return out, err
}

// maxCoord bounds coordinates given to tools (mm): Eagle's drawing area
// is far smaller than what a float can say.
const maxCoord = 1500

// checkCoords fails for a coordinate that is not a number in range.
func checkCoords(vs ...float64) error {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > maxCoord {
			return &toolError{msg: fmt.Sprintf("coordinate %g out of range (at most %d mm from the origin)", v, maxCoord)}
		}
	}
	return nil
}

// --- Command text ---------------------------------------------------------------

// num writes a number for command text.
func num(v float64) string {
	return strconv.FormatFloat(math.Round(v*1e9)/1e9, 'f', -1, 64)
}

// at writes a point given in mm as a command coordinate in e's unit.
func at(e *editor.Editor, x, y float64) string {
	u := command.UnitMM(e.Unit())
	return "(" + num(x/u) + " " + num(y/u) + ")"
}

// quote writes a name or value as a single-quoted string.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// rotWord writes an orientation as Eagle does: R90, MR180.
func rotWord(deg float64, mirror bool) string {
	d := math.Mod(deg, 360)
	if d < 0 {
		d += 360
	}
	w := "R" + num(d)
	if mirror {
		w = "M" + w
	}
	return w
}

// --- The capturing UI -----------------------------------------------------------

// captureUI keeps what commands print. It does not implement
// editor.Asker: questions take their defaults, as in beaglecon -C.
type captureUI struct{ out []string }

func (u *captureUI) Message(msg string)       { u.out = append(u.out, msg) }
func (u *captureUI) Window(string, []float64) {}
func (u *captureUI) Info(text string)         { u.out = append(u.out, text) }

// errAutoInRun is what AUTO gets when a command reaches it.
var errAutoInRun = errors.New("AUTO would route here and block until it is done")

// RunAutoroute makes captureUI the editor's AutorouteJobUI: AUTO typed as
// a command does not route (it would block the server, with no way to
// wait or cancel); the autoroute tool does.
func (u *captureUI) RunAutoroute(e *editor.Editor, signals []string) error { return errAutoInRun }

func (u *captureUI) take() []string {
	o := u.out
	u.out = nil
	if o == nil {
		return []string{}
	}
	return o
}
