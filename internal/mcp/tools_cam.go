package mcp

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"beagle/internal/cam"
	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/fabcheck"
	"beagle/internal/upgrade"
)

type camArgs struct {
	Path   string `json:"path"`
	Job    string `json:"job"`
	Output string `json:"output"`
	Verify *bool  `json:"verify"`
	Force  bool   `json:"force"`
}

var camTool = def("cam", "Write manufacturing files",
	"Writes a saved board's manufacturing files: Gerbers (copper, masks, paste, silkscreen, outline), drill files, "+
		"pick and place and a bill of material (from the schematic beside it). Uses Beagle's default job unless job "+
		"names an Eagle .cam file. With verify (default true) the files are read back and checked against the board: "+
		"opens, shorts, missing drills, rings and gaps. The board must be saved first (the files are made from the "+
		"saved file).",
	false,
	map[string]any{
		"path":   str("An open board, saved."),
		"job":    str("An Eagle CAM job (.cam) to run instead of Beagle's default job."),
		"output": str("The directory to write into (default: <board name>_cam beside the board)."),
		"verify": boolean("Read the files back and check them against the board (default true)."),
		"force":  boolean("Write the files even though connections are not routed yet (default false)."),
	}, []string{"path"},
	func(s *Server, a *camArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		if d.ed.Kind != editor.Board {
			return nil, &toolError{msg: "cam needs a board"}
		}
		if d.ed.Dirty() {
			return nil, &toolError{msg: "the board has unsaved changes", hint: "save it first: the files are made from the saved board"}
		}
		if n := d.ed.Summary().Airwires; n > 0 && !a.Force {
			return nil, &toolError{msg: fmt.Sprintf("%d connections are not routed (airwires): the board would not work", n),
				hint: "route them (autoroute), check, save, then cam; force: true writes the files anyway"}
		}
		base := strings.TrimSuffix(d.path, filepath.Ext(d.path))
		out := base + "_cam"
		if a.Output != "" {
			if out, err = s.resolve(a.Output); err != nil {
				return nil, err
			}
		}
		f, err := eagle.ReadFile(d.path)
		if err != nil {
			return nil, err
		}
		upgrade.Upgrade(f)
		in := cam.Input{Board: f, Name: filepath.Base(base)}
		if sch, err := eagle.ReadFile(base + ".sch"); err == nil {
			upgrade.Upgrade(sch)
			in.Schematic, in.SchematicPath = sch, base+".sch"
		}
		var job *cam.Job
		if a.Job != "" {
			jp, err := s.resolve(a.Job)
			if err != nil {
				return nil, err
			}
			if job, err = cam.LoadJob(jp); err != nil {
				return nil, err
			}
		} else {
			job = cam.DefaultJob(cam.CopperLayers(in))
		}
		files, err := cam.Run(job, in, out)
		if err != nil {
			return nil, &toolError{msg: "CAM: " + err.Error(), extra: map[string]any{"files": nonNil(files)}}
		}
		r := map[string]any{"directory": out, "files": nonNil(files)}
		if a.Verify != nil && !*a.Verify {
			return r, nil
		}
		rep, err := fabcheck.Check(f, fabcheck.FilesOf(job, in, out), fabcheck.Options{})
		if err != nil {
			r["verify_error"] = err.Error()
			return r, nil
		}
		v := map[string]any{}
		errs := []string{}
		warns := 0
		for _, x := range rep.Findings {
			if x.Error {
				if len(errs) < 50 {
					errs = append(errs, x.String())
				}
			} else {
				warns++
			}
		}
		var opens []string
		for sig, n := range rep.Pieces {
			if n > 1 {
				opens = append(opens, sig)
			}
		}
		sort.Strings(opens)
		var shorts []string
		for _, sh := range rep.Shorts {
			shorts = append(shorts, strings.Join(sh, "+"))
		}
		v["ok"] = len(errs) == 0 && len(opens) == 0 && len(shorts) == 0
		v["errors"] = errs
		v["warnings"] = warns
		v["open_signals"] = nonNil(opens)
		v["shorts"] = nonNil(shorts)
		v["drill_holes"] = rep.Holes
		v["missing_holes"] = rep.Missing
		r["verify"] = v
		return r, nil
	})
