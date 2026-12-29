package model

import (
	"path/filepath"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
	"beagle/internal/ulp"
)

// Host is the editor a User Language Program runs in: the drawings it
// sees and the editor state its object functions need. It implements
// ulp.Host.
type Host struct {
	// Board, Schematic and Library are the drawings the ULP sees (any may
	// be nil). The caller passes clones: the objects are read live.
	Board, Schematic, Library *eagle.File
	// BoardPath, SchematicPath and LibraryPath are the file names (the
	// name members return the full file names).
	BoardPath, SchematicPath, LibraryPath string
	// Kind is the editor the ULP runs in: "board", "schematic" or
	// "library".
	Kind string
	// LibKind and LibObject are what the library editor edits:
	// "package", "symbol" or "deviceset", and its name ("" = none).
	LibKind, LibObject string
	// Sheet is the schematic's current sheet (0-based).
	Sheet int
	// Module is the module being edited ("" = the main schematic).
	Module string
	// InGroup reports the editor's GROUP membership of an eagle object
	// (nil: nothing is grouped).
	InGroup func(obj any) bool
	// SetGroup adds an eagle object to the group or takes it out
	// (setgroup(), clrgroup()); nil: they fail.
	SetGroup func(obj any, on bool)
	// The messages of the last DRC (board) and ERC (schematic), and
	// whether the check ran (UL_BOARD.errors, .checked).
	BoardErrors, SchematicErrors   []ErrorInfo
	BoardChecked, SchematicChecked bool
	// Fills are the board's calculated signal polygons (after RATSNEST):
	// their copper in mm; contours() and fillings() draw them.
	Fills map[*eagle.Polygon]geom.Shape
	// Background is the editor window's palette: "black", "white" or
	// "colored" ("" = black for boards, white otherwise).
	Background string

	worlds     map[*eagle.File]*world
	variant    string
	variantSet bool
}

// world is one drawing as the objects see it, with lazily built lookups.
type world struct {
	h    *Host
	f    *eagle.File
	d    *eagle.Drawing
	path string
	kind string // "board", "schematic" or "library"

	rules  *rules.Rules
	sigOf  map[string]string // element + "\x00" + pad -> signal (boards)
	used   map[int]bool
	pinNet map[string]string // part, gate, pin -> net (schematics)
	flat   *flatInfo
}

func (h *Host) world(f *eagle.File, path, kind string) *world {
	if f == nil || f.Eagle == nil || f.Drawing == nil {
		return nil
	}
	if h.worlds == nil {
		h.worlds = map[*eagle.File]*world{}
	}
	if w := h.worlds[f]; w != nil {
		return w
	}
	w := &world{h: h, f: f, d: f.Drawing, path: filepath.ToSlash(path), kind: kind}
	h.worlds[f] = w
	return w
}

func (h *Host) boardWorld() *world { return h.world(h.Board, h.BoardPath, "board") }
func (h *Host) schWorld() *world   { return h.world(h.Schematic, h.SchematicPath, "schematic") }
func (h *Host) libWorld() *world   { return h.world(h.Library, h.LibraryPath, "library") }

// Context returns the object of a builtin statement (board(B), sheet(S),
// project.board(B)...) when the editor has one.
func (h *Host) Context(name string) (ulp.Object, bool) {
	o := h.context(name)
	if o == nil {
		return nil, false
	}
	return o, true
}

func (h *Host) context(name string) *object {
	switch name {
	case "board":
		if h.Kind == "board" {
			return newBoard(h.boardWorld())
		}
	case "project.board":
		return newBoard(h.boardWorld())
	case "schematic":
		if h.Kind == "schematic" {
			return newSchematic(h.schWorld())
		}
	case "project.schematic":
		return newSchematic(h.schWorld())
	case "sheet":
		if h.Kind == "schematic" {
			return h.currentSheet()
		}
	case "module":
		if h.Kind == "schematic" && h.Module != "" {
			if w := h.schWorld(); w != nil {
				return newModule(w, w.findModule(h.Module))
			}
		}
	case "library":
		if h.Kind == "library" {
			if w := h.libWorld(); w != nil && w.d.Library != nil {
				return newLibrary(w, w.d.Library, true)
			}
		}
	case "deviceset", "footprint", "symbol":
		return h.libObject(name)
	}
	return nil
}

func (h *Host) currentSheet() *object {
	w := h.schWorld()
	if w == nil || w.d.Schematic == nil {
		return nil
	}
	sheets := w.d.Schematic.Sheets
	var m *eagle.Module
	if h.Module != "" {
		if m = w.findModule(h.Module); m == nil {
			return nil
		}
		sheets = m.Sheets
	}
	if sheets == nil || h.Sheet < 0 || h.Sheet >= len(sheets.Sheets) {
		return nil
	}
	return newSheet(w, m, sheets.Sheets[h.Sheet], h.Sheet+1)
}

// libObject is the deviceset, footprint or symbol the library editor
// edits.
func (h *Host) libObject(name string) *object {
	if h.Kind != "library" || h.LibObject == "" {
		return nil
	}
	w := h.libWorld()
	if w == nil || w.d.Library == nil {
		return nil
	}
	lib := w.d.Library
	switch {
	case name == "deviceset" && h.LibKind == "deviceset" && lib.Devicesets != nil:
		for _, ds := range lib.Devicesets.Devicesets {
			if strings.EqualFold(ds.Name, h.LibObject) {
				return newDeviceset(w, lib, ds)
			}
		}
	case name == "footprint" && h.LibKind == "package" && lib.Packages != nil:
		for _, p := range lib.Packages.Packages {
			if strings.EqualFold(p.Name, h.LibObject) {
				return newFootprint(w, lib, p, nil, ident)
			}
		}
	case name == "symbol" && h.LibKind == "symbol" && lib.Symbols != nil:
		for _, s := range lib.Symbols.Symbols {
			if strings.EqualFold(s.Name, h.LibObject) {
				return newSymbol(w, lib, s, nil)
			}
		}
	}
	return nil
}

// currentVariant is the assembly variant the ULP sees: the drawing's
// current one until setvariant() changes it.
func (h *Host) currentVariant() string {
	if h.variantSet {
		return h.variant
	}
	if vs := h.variantdefs(); vs == nil || len(vs.Variantdefs) == 0 {
		return noVariant
	}
	switch {
	case h.Kind == "board" && h.Board != nil && h.Board.Drawing != nil:
		return h.Board.Drawing.AssemblyVariant()
	case h.Schematic != nil && h.Schematic.Drawing != nil:
		return h.Schematic.Drawing.AssemblyVariant()
	case h.Board != nil && h.Board.Drawing != nil:
		return h.Board.Drawing.AssemblyVariant()
	}
	return ""
}

// variantdefs are the assembly variants of the drawing in the editor.
func (h *Host) variantdefs() *eagle.Variantdefs {
	switch {
	case h.Kind == "board" && h.Board != nil && h.Board.Drawing != nil && h.Board.Drawing.Board != nil:
		return h.Board.Drawing.Board.Variantdefs
	case h.Schematic != nil && h.Schematic.Drawing != nil && h.Schematic.Drawing.Schematic != nil:
		return h.Schematic.Drawing.Schematic.Variantdefs
	}
	return nil
}

func (w *world) findModule(name string) *eagle.Module {
	s := w.d.Schematic
	if s == nil || s.Modules == nil {
		return nil
	}
	for _, m := range s.Modules.Modules {
		if strings.EqualFold(m.Name, name) {
			return m
		}
	}
	return nil
}

// boardRules are the board's design rules (Eagle's defaults when it has
// none).
func (w *world) boardRules() *rules.Rules {
	if w.rules == nil {
		var dr *eagle.Designrules
		if w.d.Board != nil {
			dr = w.d.Board.Designrules
		}
		w.rules = rules.FromEagle(dr)
	}
	return w.rules
}
