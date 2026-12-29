package editor

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/export"
	"beagle/internal/pour"
	"beagle/internal/scene"
)

func init() {
	register("EXPORT", func(e *Editor) Command { return &exportCmd{} })
	register("EXPORTSTEP", func(e *Editor) Command { return &exportStepCmd{} })
}

// --- EXPORTSTEP -----------------------------------------------------------------

// exportStepCmd is EXPORTSTEP [filename]: the board as a STEP model, made
// by Beagle (export.STEP; Eagle has Autodesk's cloud make it). Without a
// name the UI asks where to write it (StepPathUI), or it goes beside the
// board as name.step.
type exportStepCmd struct{ name string }

// StepPathUI is implemented by UIs that ask where to write a STEP file.
type StepPathUI interface {
	AskStepPath(e *Editor) (string, bool)
}

func (c *exportStepCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord || c.name != "" {
		return false, nil
	}
	c.name = t.Text
	return true, nil
}
func (c *exportStepCmd) Click(e *Editor, cl Click) error { return nil }
func (c *exportStepCmd) End(e *Editor) error {
	name := c.name
	c.name = ""
	if e.Kind != Board {
		return errors.New("EXPORTSTEP needs a board")
	}
	if name == "" {
		if u, ok := e.UI.(StepPathUI); ok {
			p, ok := u.AskStepPath(e)
			if !ok {
				return nil
			}
			name = p
		} else if e.Path != "" {
			name = strings.TrimSuffix(e.Path, filepath.Ext(e.Path)) + ".step"
		} else {
			return errors.New("EXPORTSTEP: give the file's name")
		}
	}
	if !filepath.IsAbs(name) && e.Path != "" {
		name = filepath.Join(filepath.Dir(e.Path), name)
	}
	if filepath.Ext(name) == "" {
		name += ".step"
	}
	base := strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path))
	if base == "" {
		base = "untitled"
	}
	b, err := export.STEP(e.File.Eagle, base, time.Now())
	if err != nil {
		return err
	}
	if err := os.WriteFile(name, b, 0o644); err != nil {
		return err
	}
	e.UI.Message("STEP model written to " + name)
	return nil
}

// --- EXPORT -------------------------------------------------------------------

// exportCmd is EXPORT kind filename, and for images [MONOCHROME|WINDOW]
// resolution.
type exportCmd struct {
	kind, name   string
	mono, window bool
	dpi          float64
}

var exportKinds = []string{"SCRIPT", "NETLIST", "SPICENETLIST", "NETSCRIPT", "PARTLIST", "PINLIST", "DIRECTORY", "IMAGE"}

func (c *exportCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord {
		return false, nil
	}
	switch {
	case c.kind == "":
		k, err := command.Match(t.Text, exportKinds)
		if err != nil {
			return false, fmt.Errorf("EXPORT: unknown type %s", t.Text)
		}
		c.kind = k
	case c.name == "":
		c.name = t.Text
	case c.kind == "IMAGE" && t.Kind == command.Word:
		if k, err := command.Match(t.Text, []string{"MONOCHROME", "WINDOW"}); err == nil {
			c.mono = c.mono || k == "MONOCHROME"
			c.window = c.window || k == "WINDOW"
			return true, nil
		}
		v, err := strconv.ParseFloat(t.Text, 64)
		if err != nil || v <= 0 {
			return false, fmt.Errorf("EXPORT IMAGE: bad resolution %s", t.Text)
		}
		c.dpi = v
	default:
		return false, nil
	}
	return true, nil
}

func (c *exportCmd) Click(e *Editor, cl Click) error { return nil }

func (c *exportCmd) End(e *Editor) error {
	cmd := *c
	*c = exportCmd{}
	if cmd.kind == "" {
		return nil
	}
	if cmd.name == "" {
		return fmt.Errorf("EXPORT %s: no file name", cmd.kind)
	}
	if strings.EqualFold(cmd.name, "CLIPBOARD") {
		return errors.New("EXPORT: copying to the clipboard isn't supported; give a file name")
	}
	data, err := e.exportData(cmd)
	if err != nil {
		return err
	}
	name := cmd.name
	if !filepath.IsAbs(name) && e.Path != "" {
		name = filepath.Join(filepath.Dir(e.Path), name)
	}
	if _, err := os.Stat(name); err == nil {
		q := fmt.Sprintf("File '%s' already exists.\n\nOverwrite?", filepath.FromSlash(name))
		// (Eagle's Enter is No.)
		if e.ask(Question{Text: q, Options: []string{"Yes", "No"}, Enter: 1, Cancel: true}, 0) != 0 {
			return nil
		}
	}
	return os.WriteFile(name, data, 0o644)
}

// ExportTo writes an EXPORT file (kind as EXPORT takes it) without asking
// about an existing file: the UI's own save dialog has asked.
func (e *Editor) ExportTo(kind, path string, dpi float64) error {
	data, err := e.exportData(exportCmd{kind: kind, name: path, dpi: dpi})
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// exportData produces an EXPORT file's contents.
func (e *Editor) exportData(c exportCmd) ([]byte, error) {
	f := e.File
	now := time.Now()
	source := filepath.Base(e.Path)
	need := func(k DrawingKind, what string) error {
		if e.Kind != k {
			return fmt.Errorf("EXPORT %s needs %s", c.kind, what)
		}
		return nil
	}
	switch c.kind {
	case "NETLIST", "PARTLIST", "PINLIST":
		if e.Kind == Library {
			return nil, fmt.Errorf("EXPORT %s needs a schematic or a board", c.kind)
		}
		defer e.mainFile()() // the whole design, also while a module is edited
		fn := map[string]func(*eagle.File, string, time.Time) []byte{
			"NETLIST": export.Netlist, "PARTLIST": export.Partlist, "PINLIST": export.Pinlist,
		}[c.kind]
		return fn(f, source, now), nil
	case "NETSCRIPT":
		if err := need(Schematic, "a schematic"); err != nil {
			return nil, err
		}
		defer e.mainFile()()
		return export.NetScript(f, source, now), nil
	case "SPICENETLIST":
		return nil, errors.New("EXPORT SPICENETLIST: SPICE isn't supported")
	case "DIRECTORY":
		if err := need(Library, "a library"); err != nil {
			return nil, err
		}
		return export.Directory(f, source, now), nil
	case "SCRIPT":
		if err := need(Library, "a library"); err != nil {
			return nil, err
		}
		return export.LibraryScript(f, filepath.ToSlash(e.Path), now), nil
	case "IMAGE":
		sc, board := e.exportScene()
		opt := export.ImageOptions{DPI: c.dpi, Monochrome: c.mono}
		if c.window {
			v, ok := e.UI.(Viewer)
			if !ok {
				return nil, errors.New("EXPORT IMAGE WINDOW needs an editor window")
			}
			opt.Area = v.ViewRect()
		}
		var b bytes.Buffer
		if err := export.EncodeImage(&b, c.name, export.Image(sc, f.Drawing, board, opt)); err != nil {
			return nil, err
		}
		return b.Bytes(), nil
	}
	return nil, nil
}

// exportScene builds what the editor window shows: the sheet, the board
// (poured where it is shown poured) or the library object; board tells
// whether it is drawn as a board (black background).
func (e *Editor) exportScene() (*scene.Scene, bool) {
	f := e.File
	switch e.Kind {
	case Schematic:
		return scene.Schematic(f.Eagle, e.Sheet), false
	case Board:
		sc := scene.Board(f.Eagle, scene.BoardOptions{StoredAirwires: true})
		if e.AnyPoured() {
			var res []pour.Result
			for _, r := range pour.Board(f.Drawing.Board, sc, nil) {
				if r.Signal == nil || e.Poured(r.Signal.Name) {
					res = append(res, r)
				}
			}
			pour.Apply(sc, f.Drawing.Board, res)
		}
		return sc, true
	}
	lib := f.Drawing.Library
	if lib != nil {
		switch e.LibKind {
		case "package":
			if lib.Packages != nil {
				for _, p := range lib.Packages.Packages {
					if strings.EqualFold(p.Name, e.LibObject) {
						return scene.Package(p, nil), true
					}
				}
			}
		case "symbol":
			if lib.Symbols != nil {
				for _, s := range lib.Symbols.Symbols {
					if strings.EqualFold(s.Name, e.LibObject) {
						return scene.Symbol(s), false
					}
				}
			}
		case "deviceset":
			if lib.Devicesets != nil {
				for _, ds := range lib.Devicesets.Devicesets {
					if strings.EqualFold(ds.Name, e.LibObject) {
						return scene.Deviceset(lib, ds), false
					}
				}
			}
		}
	}
	return &scene.Scene{}, true
}
