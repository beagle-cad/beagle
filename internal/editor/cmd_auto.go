package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"beagle/internal/autoroute"
	"beagle/internal/command"
)

func init() {
	register("AUTO", func(e *Editor) Command { return &autoCmd{} })
}

// AutorouteProgress, if set, is told about each autorouter pass as it ends
// (the GUI shows them in the status bar).
var AutorouteProgress func(e *Editor, p autoroute.PassStats)

// LastAutoroute holds the statistics of the editor's last AUTO run.
var LastAutoroute *autoroute.Stats

// AutorouteStopAfter: AUTO calls off the remaining variants once this many
// have routed every connection.
var AutorouteStopAfter = 2

// AutorouteStrategies are the router variants AUTO runs in parallel, keeping
// the best result (nil: the default strategy).
var AutorouteStrategies []autoroute.Strategy

// autoCmd is AUTO [signal..] [!]: route the named signals (all if none;
// all but the named ones with !), AUTO LOAD file and AUTO SAVE file read
// and write the autorouter parameters (.ctl).
type autoCmd struct {
	signals   []string
	negate    bool
	op        string // "", "LOAD", "SAVE"
	file      string
	cancelled bool // the dialog was cancelled: a semicolon routes nothing
	followMe  bool // AUTO FOLLOWME: nothing happens
}

// Cancel is the autorouter dialog's Cancel (or Esc): AUTO is over, and
// the semicolon that ends it (choosing the next command) routes nothing.
func (c *autoCmd) Cancel(e *Editor) {
	*c = autoCmd{cancelled: true}
}

func (c *autoCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String || c.cancelled {
		// After Cancel, a word is the next command (a menu's "DRC;"),
		// not a signal to route.
		return false, nil
	}
	switch {
	case c.op == "BGA":
		c.signals = append(c.signals, t.Text)
	case c.op != "" && c.file == "":
		c.file = t.Text
	case t.Kind == command.Word && t.Text == "!":
		c.negate = true
	case t.Kind == command.Word && len(c.signals) == 0 && c.op == "" && (strings.EqualFold(t.Text, "LOAD") || strings.EqualFold(t.Text, "SAVE")):
		c.op = strings.ToUpper(t.Text)
	case t.Kind == command.Word && len(c.signals) == 0 && c.op == "" && strings.EqualFold(t.Text, "BGA"):
		// AUTO BGA [signal..]: the BGA router (escapes out of the ball
		// grids of the elements with a BGA attribute).
		c.op = "BGA"
	case t.Kind == command.Word && len(c.signals) == 0 && strings.EqualFold(t.Text, "FOLLOWME"):
		// Eagle 9.6.1 takes it and does nothing: it has no follow-me
		// router.
		c.followMe = true
		return true, nil
	default:
		c.signals = append(c.signals, t.Text)
	}
	return true, nil
}

// Click selects a signal to route (the dialog's Select button): its airwires
// or tracks are clicked, and the semicolon reopens the dialog.
func (c *autoCmd) Click(e *Editor, cl Click) error {
	c.cancelled = false
	if s := e.signalAt(cl.Pos); s != nil {
		for _, n := range c.signals {
			if strings.EqualFold(n, s.Name) {
				return nil
			}
		}
		c.signals = append(c.signals, s.Name)
		e.showName(s.Name) // the selection is highlighted
	}
	return nil
}

func (c *autoCmd) End(e *Editor) error {
	cmd := *c
	*c = autoCmd{}
	if cmd.cancelled || cmd.followMe {
		return nil
	}
	if e.Kind != Board {
		return errors.New("AUTO: only in a board")
	}
	b := e.File.Drawing.Board
	switch cmd.op {
	case "BGA":
		return e.bgaRoute(cmd.signals)
	case "LOAD", "SAVE":
		if cmd.file == "" {
			return errors.New("AUTO " + cmd.op + ": file name missing")
		}
		f := cmd.file
		if filepath.Ext(f) == "" {
			f += ".ctl"
		}
		if !filepath.IsAbs(f) && e.Path != "" {
			f = filepath.Join(filepath.Dir(e.Path), f)
		}
		if cmd.op == "SAVE" {
			return os.WriteFile(f, autoroute.FromBoard(b).FormatCTL(), 0o644)
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		e.Change()
		autoroute.ParseCTL(data, autoroute.FromBoard(b)).ToBoard(b)
		return nil
	}
	var signals []string
	if cmd.negate && b.Signals != nil {
		skip := map[string]bool{}
		for _, n := range cmd.signals {
			skip[strings.ToUpper(n)] = true
		}
		for _, s := range b.Signals.Signals {
			if !skip[strings.ToUpper(s.Name)] {
				signals = append(signals, s.Name)
			}
		}
		if len(signals) == 0 {
			return nil
		}
	} else {
		signals = cmd.signals
	}
	if u, ok := e.UI.(AutorouteJobUI); ok && e.Interactive() {
		// AUTO; routes at once, the variants in the background (Eagle's
		// Routing Variants dialog follows them).
		return u.RunAutoroute(e, signals)
	}
	e.Change()
	return e.autoroute(signals)
}

// AutorouterUI is implemented by UIs with an autorouter dialog, which AUTO
// without a semicolon opens.
type AutorouterUI interface {
	ShowAutorouter(e *Editor, signals []string)
}

// AutorouteJobUI is implemented by UIs that follow a routing job while it
// runs (AUTO; in the GUI); scripts route at once.
type AutorouteJobUI interface {
	RunAutoroute(e *Editor, signals []string) error
}

// Autoroute routes the named signals (all if none) with the board's
// autorouter parameters, as one undo step (the autorouter dialog's
// start button).
func (e *Editor) Autoroute(signals []string) error {
	if e.File == nil || e.File.Drawing.Board == nil {
		return errors.New("AUTO: only in a board")
	}
	e.Change()
	err := e.autoroute(signals)
	e.endOp()
	return err
}

// AutorouterParams returns a copy of the board's autorouter parameters
// (Eagle's defaults when it has none; nil outside boards).
func (e *Editor) AutorouterParams() *autoroute.Params {
	if e.File == nil || e.File.Drawing.Board == nil {
		return nil
	}
	return autoroute.FromBoard(e.File.Drawing.Board).Clone()
}

// SetAutorouterParams stores autorouter parameters in the board (one undo
// step).
func (e *Editor) SetAutorouterParams(p *autoroute.Params) {
	if e.File == nil || e.File.Drawing.Board == nil {
		return
	}
	e.Change()
	p.ToBoard(e.File.Drawing.Board)
	e.endOp()
}

func (e *Editor) autoroute(signals []string) error {
	ev, err := e.EvaluateAutoroute(signals)
	if err != nil || ev == nil {
		return err
	}
	e.applyAutoroute(ev, ev.Best())
	return nil
}

// EvaluateAutoroute routes the named signals (all if none) with each of
// the router's variants without changing the board (the autorouter
// dialog lists the results; ApplyAutoroute takes one).
func (e *Editor) EvaluateAutoroute(signals []string) (*autoroute.Evaluation, error) {
	return autoroute.Evaluate(e.File, autoroute.Options{Signals: signals, Strategies: AutorouteStrategies, StopAfter: AutorouteStopAfter,
		Retries: e.AutorouteRetries(),
		Progress: func(p autoroute.PassStats) {
			if AutorouteProgress != nil {
				AutorouteProgress(e, p)
			}
		}})
}

// AutorouteRetries is the extra attempts each variant gets while
// connections are left (SET AUTOROUTE_RETRIES; 0: one attempt, as Eagle).
func (e *Editor) AutorouteRetries() int { return e.settings().AutorouteRetries() }

// SetAutorouteRetries sets SET AUTOROUTE_RETRIES (the autorouter dialog).
func (e *Editor) SetAutorouteRetries(n int) { e.settings().SetAutorouteRetries(n) }

// ApplyAutoroute puts variant i of an evaluation on the board, as one undo
// step.
func (e *Editor) ApplyAutoroute(ev *autoroute.Evaluation, i int) {
	e.Change()
	e.applyAutoroute(ev, i)
	e.endOp()
}

func (e *Editor) applyAutoroute(ev *autoroute.Evaluation, i int) {
	if b := e.File.Drawing.Board; b.Autorouter == nil {
		// Eagle stores the parameters used with the board.
		autoroute.DefaultParams().ToBoard(b)
	}
	e.ratsDirty = true
	stats := ev.Apply(i)
	// Eagle ends with a ratsnest: polygons are poured around the new tracks,
	// every signal's airwires worked out again.
	e.SetPoured(true)
	e.allAirwiresNext()
	LastAutoroute = stats
	if e.Path != "" {
		// The statistics go to a .pro file next to the board, as in Eagle.
		job := strings.TrimSuffix(e.Path, filepath.Ext(e.Path))
		os.WriteFile(job+".pro", []byte(stats.Report(filepath.ToSlash(e.Path))), 0o644)
	}
}
