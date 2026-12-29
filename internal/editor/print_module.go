package editor

import (
	"fmt"

	"beagle/internal/eagle"
	"beagle/internal/hier"
	"beagle/internal/layers"
	"beagle/internal/printing"
	"beagle/internal/scene"
)

// printHierSheets is PRINT SHEETS ALL of a schematic with modules: the
// main schematic's sheets, then each module's sheets as drawn, or with
// HIERARCHY each module's sheets once for every instance, with the
// instance's part and net names. It reports false for schematics without
// modules.
func (e *Editor) printHierSheets(area func() (printing.Sheet, error), ls []layers.Info, hierarchy bool) ([]printing.Sheet, bool, error) {
	s := e.File.Drawing.Schematic
	if s == nil || s.Modules == nil || len(s.Modules.Modules) == 0 {
		return nil, false, nil
	}
	defer e.mainFile()()
	type page struct {
		f     *eagle.File
		sheet int
		label string
	}
	var pages []page
	if s.Sheets != nil {
		for i := range s.Sheets.Sheets {
			pages = append(pages, page{e.File, i, ""})
		}
	}
	if hierarchy {
		fl := hier.Flatten(e.File)
		for _, in := range fl.Insts[1:] {
			for _, si := range in.Sheets {
				pages = append(pages, page{fl.File, si, fl.SheetLabels[si] + " " + in.Path[:len(in.Path)-1]})
			}
		}
		// Module sheets show the module instances they contain.
		for i := range pages {
			if pages[i].f == fl.File {
				pages[i].f = withModuleinsts(fl, pages[i].sheet)
			}
		}
	} else {
		for _, m := range s.Modules.Modules {
			if m.Sheets == nil {
				continue
			}
			f := hier.Shallow(e.File)
			f.Drawing.Schematic.Parts, f.Drawing.Schematic.Sheets = m.Parts, m.Sheets
			for i := range m.Sheets.Sheets {
				pages = append(pages, page{f, i, fmt.Sprintf("%s:%d", m.Name, i+1)})
			}
		}
	}
	var out []printing.Sheet
	for i, p := range pages {
		ps, err := area()
		if err != nil {
			return nil, true, err
		}
		ps.Scene = scene.Schematic(p.f.Eagle, p.sheet)
		ps.Layers = ls
		ps.Label = fmt.Sprintf("(Sheet: %d/%d)", i+1, len(pages))
		if p.label != "" {
			ps.Label = fmt.Sprintf("(Sheet: %d/%d, %s)", i+1, len(pages), p.label)
		}
		out = append(out, ps)
	}
	return out, true, nil
}

// withModuleinsts returns the flattened file with the module instances of
// one of its instance sheets put back (Flatten drops them), so that the
// printed sheet shows them.
func withModuleinsts(fl *hier.Flat, sheet int) *eagle.File {
	for _, in := range fl.Insts {
		for k, si := range in.Sheets {
			if si != sheet || in.Def == nil || k >= len(in.Def.Sheets) {
				continue
			}
			orig := in.Def.Sheets[k]
			if orig.Moduleinsts == nil {
				return fl.File
			}
			f := hier.Shallow(fl.File)
			cs := f.Drawing.Schematic
			cs.Modules = fl.Modules
			sheets := eagle.NewSheets()
			sheets.Sheets = append(sheets.Sheets, fl.File.Drawing.Schematic.Sheets.Sheets...)
			c := *sheets.Sheets[sheet]
			c.Moduleinsts = orig.Moduleinsts
			sheets.Sheets[sheet] = &c
			cs.Sheets = sheets
			return f
		}
	}
	return fl.File
}
