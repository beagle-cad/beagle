package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"beagle/internal/command"
	"beagle/internal/layers"
	"beagle/internal/printing"
	"beagle/internal/sysprint"
)

func init() {
	register("PRINT", func(e *Editor) Command { return &printCmd{} })
}

// printCmd is PRINT [factor] [-limit] [options]: to a PDF file (FILE
// name.pdf) or a system printer (PRINTER name).
type printCmd struct {
	opt     *printing.Options // the session's options, changed by the parameters
	file    string
	printer string
	sheets  string
	window  bool
	pending string // an option waiting for its value (FILE, PAPER, ...)
	off     bool   // a "-" before the next option
}

var printOptions = []string{"MIRROR", "ROTATE", "UPSIDEDOWN", "BLACK", "SOLID", "CAPTION", "FILE", "PRINTER",
	"PAPER", "SHEETS", "ALIGN", "WINDOW", "PORTRAIT", "LANDSCAPE", "HIERARCHY"}

func (c *printCmd) options(e *Editor) *printing.Options {
	if c.opt == nil {
		s := e.settings()
		if s.print == nil {
			o := s.Print
			s.print = &o
		}
		c.opt = s.print
	}
	return c.opt
}

func (c *printCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord {
		return false, nil
	}
	o := c.options(e)
	if c.pending != "" {
		v := t.Text
		switch c.pending {
		case "FILE":
			c.file, c.printer = v, "" // the last of FILE and PRINTER counts
		case "PRINTER":
			c.printer, c.file = v, ""
		case "PAPER":
			if _, _, err := printing.PaperSize(v); err != nil {
				return false, fmt.Errorf("PRINT: %v", err)
			}
			o.Paper = v
		case "SHEETS":
			c.sheets = v
		case "ALIGN":
			o.Align = strings.ToUpper(v)
		}
		c.pending = ""
		return true, nil
	}
	w := t.Text
	if t.Kind == command.Word {
		if w == "-" {
			// A "-" alone turns all options off; before an option, that one.
			o.Mirror, o.Rotate, o.Upsidedown, o.Black, o.Solid, o.Caption = false, false, false, false, false, false
			c.off = true
			return true, nil
		}
		if v, err := strconv.ParseFloat(w, 64); err == nil {
			if strings.HasPrefix(w, "-") {
				o.PageLimit = int(-v)
			} else if v > 0 {
				o.Factor = v
			}
			return true, nil
		}
	}
	off := c.off
	c.off = false
	if strings.HasPrefix(w, "-") && len(w) > 1 {
		w, off = w[1:], true
	}
	k, err := command.Match(w, printOptions)
	if err != nil {
		return false, nil
	}
	switch k {
	case "MIRROR":
		o.Mirror = !off
	case "ROTATE":
		o.Rotate = !off
	case "UPSIDEDOWN":
		o.Upsidedown = !off
	case "BLACK":
		o.Black = !off
	case "SOLID":
		o.Solid = !off
	case "CAPTION":
		o.Caption = !off
	case "WINDOW":
		c.window = true
	case "PORTRAIT":
		o.Landscape = false
	case "LANDSCAPE":
		o.Landscape = true
	case "HIERARCHY":
		// Module sheets print once per instance (with SHEETS ALL).
		e.hier.printHier = !off
	default:
		c.pending = k
	}
	return true, nil
}

func (c *printCmd) Click(e *Editor, cl Click) error { return nil }

func (c *printCmd) End(e *Editor) error {
	cmd := *c
	*c = printCmd{}
	if cmd.opt == nil && cmd.file == "" {
		cmd.options(e)
	}
	if cmd.file == "" && cmd.printer == "" {
		// Eagle's Print dialog, where the UI has one. (Eagle's "PRINT;"
		// prints to the printer at once; Beagle asks first, so that a
		// script does not print on paper by surprise.)
		if p, ok := e.UI.(PrintUI); ok {
			p.ShowPrint()
			return nil
		}
		return errors.New("PRINT: give FILE name.pdf or PRINTER name")
	}
	job := &printing.Job{Opt: *cmd.opt, Path: filepath.FromSlash(e.Path), Now: time.Now(),
		NoDrill: strings.EqualFold(e.settings().Option("DISPLAY_MODE"), "NODRILL")}
	sheets, err := e.printSheets(cmd.sheets, cmd.window)
	if err != nil {
		return err
	}
	job.Sheets = sheets
	if cmd.printer != "" {
		return e.printToPrinter(job, cmd.printer)
	}
	name, err := e.printFileName(cmd.file)
	if err != nil {
		return err
	}
	doc, err := job.PDF()
	if err != nil {
		return fmt.Errorf("PRINT: %v", err)
	}
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	if err := doc.Write(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// PrintOutput, when set (tests), is the file a system printer's driver
// writes instead of printing on paper (Microsoft Print to PDF does).
var PrintOutput string

// printToPrinter prints the job on a system printer.
func (e *Editor) printToPrinter(job *printing.Job, printer string) error {
	found := ""
	for _, p := range sysprint.Printers() {
		if strings.EqualFold(p, printer) {
			found = p
		}
	}
	if found == "" {
		return fmt.Errorf("PRINT: no printer %s", printer)
	}
	var setup []byte
	if strings.EqualFold(job.Opt.Printer, found) {
		setup = job.Opt.PrinterSetup
	}
	title := filepath.Base(e.Path)
	if title == "." || title == "" {
		title = "Beagle"
	}
	err := sysprint.Print(sysprint.Job{Printer: found, Setup: setup, Title: title, Output: PrintOutput,
		Paper: job.Opt.Paper, Landscape: job.Opt.Landscape}, job.Render)
	if err != nil {
		return fmt.Errorf("PRINT: %v", err)
	}
	return nil
}

// PrintUI is implemented by UIs with Eagle's Print dialog: PRINT without a
// file opens it.
type PrintUI interface {
	ShowPrint()
}

// PrintSheets returns what PRINT prints (see printSheets), for the Print
// dialog's preview.
func (e *Editor) PrintSheets(spec string, window bool) ([]printing.Sheet, error) {
	return e.printSheets(spec, window)
}

// printFileName expands FILE's name: %N, %E, %P and %% stand for the
// drawing's name, extension and directory and "%"; a name that is just an
// extension (".pdf") gets the drawing's name.
func (e *Editor) printFileName(name string) (string, error) {
	base := filepath.Base(e.Path)
	ext := filepath.Ext(base)
	dir := filepath.Dir(e.Path)
	if strings.HasPrefix(name, "*") {
		return "", errors.New("PRINT: give the file name (a file dialog isn't available here)")
	}
	if strings.HasPrefix(name, ".") && !strings.ContainsAny(name[1:], `./\`) {
		name = strings.TrimSuffix(base, ext) + name
	}
	r := strings.NewReplacer("%%", "%", "%N", strings.TrimSuffix(base, ext), "%E", strings.TrimPrefix(ext, "."), "%P", dir)
	name = r.Replace(name)
	if !filepath.IsAbs(name) {
		name = filepath.Join(dir, name)
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
	case ".ps":
		return "", errors.New("PRINT: PostScript isn't supported; use a .pdf file")
	default:
		name += ".pdf"
	}
	return name, nil
}

// printSheets returns what PRINT prints: the current sheet or the SHEETS
// range of a schematic ("2-15", "4", "ALL"), the board, or the library
// object; with WINDOW only the visible area.
func (e *Editor) printSheets(spec string, window bool) ([]printing.Sheet, error) {
	ls := layers.FromDrawing(e.File.Drawing)
	area := func() (s printing.Sheet, err error) {
		if window {
			v, ok := e.UI.(Viewer)
			if !ok {
				return s, errors.New("PRINT WINDOW needs an editor window")
			}
			s.Area = v.ViewRect()
		}
		return s, nil
	}
	if e.Kind != Schematic {
		s, err := area()
		if err != nil {
			return nil, err
		}
		s.Scene, s.Board = e.exportScene()
		s.Layers = ls
		return []printing.Sheet{s}, nil
	}
	hierarchy := e.hier.printHier
	e.hier.printHier = false
	if strings.EqualFold(spec, "ALL") {
		if out, ok, err := e.printHierSheets(area, ls, hierarchy); ok {
			return out, err // the main schematic's and the modules' sheets
		}
	}
	n := len(e.File.Drawing.Schematic.Sheets.Sheets)
	from, to := e.Sheet, e.Sheet
	switch {
	case strings.EqualFold(spec, "ALL"):
		from, to = 0, n-1
	case spec != "":
		a, b, isRange := strings.Cut(spec, "-")
		x, err1 := strconv.Atoi(a)
		y, err2 := x, error(nil)
		if isRange {
			y, err2 = strconv.Atoi(b)
		}
		if err1 != nil || err2 != nil || x < 1 || y < x || y > n {
			return nil, fmt.Errorf("PRINT SHEETS: bad range %s (the schematic has %d sheets)", spec, n)
		}
		from, to = x-1, y-1
	}
	var out []printing.Sheet
	for i := from; i <= to; i++ {
		s, err := area()
		if err != nil {
			return nil, err
		}
		saved := e.Sheet
		e.Sheet = i
		s.Scene, _ = e.exportScene()
		e.Sheet = saved
		s.Layers = ls
		s.Label = fmt.Sprintf("(Sheet: %d/%d)", i+1, n)
		out = append(out, s)
	}
	return out, nil
}
