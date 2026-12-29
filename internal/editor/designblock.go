package editor

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
	"beagle/internal/ulp/model"
)

// Design blocks (.dbl): a schematic and/or a board kept for reuse, with a
// description and attributes. WRITE DBL name writes the edited drawing
// (with its board or schematic) as one; PASTE DBL name pastes one.

// DesignBlockUI is implemented by UIs with Eagle's "Generate Design
// Block" dialog: WRITE DBL without a name opens it.
type DesignBlockUI interface {
	GenerateDesignBlock(e *Editor)
}

// DesignBlockChooser is implemented by UIs with Eagle's "Paste Design
// Block" dialog: PASTE DBL without a name opens it.
type DesignBlockChooser interface {
	ChooseDesignBlock(e *Editor)
}

// DesignBlockDirs are the directories of design blocks (Options >
// Directories > Design Blocks).
func (e *Editor) DesignBlockDirs() []string { return e.settings().DblPath }

// blockPath finds a design block by name: a path as given, beside the
// drawing, or in the design block directories (".dbl" added).
func (e *Editor) blockPath(name string) (string, error) {
	if !strings.EqualFold(filepath.Ext(name), ".dbl") {
		name += ".dbl"
	}
	try := []string{name}
	if !filepath.IsAbs(name) {
		try = nil
		if e.Path != "" {
			try = append(try, filepath.Join(filepath.Dir(e.Path), name))
		}
		for _, d := range e.DesignBlockDirs() {
			try = append(try, filepath.Join(d, name))
		}
		try = append(try, name)
	}
	for _, p := range try {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("design block %s not found", name)
}

// blockSavePath is where WRITE DBL name writes: a path as given, else in
// the first design block directory.
func (e *Editor) blockSavePath(name string) string {
	if !strings.EqualFold(filepath.Ext(name), ".dbl") {
		name += ".dbl"
	}
	if filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) {
		return name
	}
	if dirs := e.DesignBlockDirs(); len(dirs) > 0 {
		return filepath.Join(dirs[0], name)
	}
	if e.Path != "" {
		return filepath.Join(filepath.Dir(e.Path), name)
	}
	return name
}

// DesignBlock returns the design block of the edited drawing: the
// schematic and the board of a pair (the schematic first), or the one
// drawing; its attributes are the automatic ones (AutoBlockAttributes).
func (e *Editor) DesignBlock() (*eagle.DesignBlock, error) {
	if e.Kind == Library {
		return nil, errors.New("WRITE DBL: a design block holds a schematic or a board, not a library")
	}
	b := &eagle.DesignBlock{Version: e.File.Version}
	if s := e.schematicEditor(); s != nil {
		b.Drawings = append(b.Drawings, eagle.Clone(s.File.Drawing))
	}
	if br := e.boardEditor(); br != nil {
		b.Drawings = append(b.Drawings, eagle.Clone(br.File.Drawing))
	}
	b.Attributes = AutoBlockAttributes(b)
	return b, nil
}

// AutoBlockAttributes are the attributes Eagle gives a design block with a
// board, which its dialog shows but does not let change: AIRWIRES "YES" while airwires are left; BOARDSIZE, the extent of the
// whole board in the grid's unit ("3.5 x 2.75 inch", "500 x 400 mil",
// "12 x 5 mm"); LAYERS, the copper layers the signals use (wires,
// polygons, the smds they connect; not pads or vias) as "2: 1, 16", "0:"
// without signals.
func AutoBlockAttributes(b *eagle.DesignBlock) []eagle.BlockAttribute {
	d := b.Board()
	if d == nil {
		return nil
	}
	var out []eagle.BlockAttribute
	used := map[int]bool{}
	airwires := false
	pkgs := map[string]*eagle.Package{}
	if d.Board.Libraries != nil {
		for _, l := range d.Board.Libraries.Libraries {
			if l.Packages != nil {
				for _, p := range l.Packages.Packages {
					pkgs[l.Name.Or("")+"\x00"+p.Name] = p
				}
			}
		}
	}
	els := map[string]*eagle.Element{}
	if d.Board.Elements != nil {
		for _, el := range d.Board.Elements.Elements {
			els[el.Name] = el
		}
	}
	if d.Board.Signals != nil {
		for _, s := range d.Board.Signals.Signals {
			for _, it := range s.Items {
				switch o := it.(type) {
				case *eagle.Wire:
					if o.Layer == 19 {
						airwires = true
					} else if o.Layer >= 1 && o.Layer <= 16 {
						used[o.Layer] = true
					}
				case *eagle.Polygon:
					if o.Layer >= 1 && o.Layer <= 16 {
						used[o.Layer] = true
					}
				case *eagle.Contactref:
					el := els[o.Element]
					if el == nil {
						continue
					}
					pkg := pkgs[el.Library+"\x00"+el.Package]
					if pkg == nil {
						continue
					}
					for _, pi := range pkg.Items {
						switch c := pi.(type) {
						case *eagle.Smd:
							if c.Name == o.Pad {
								l := c.Layer
								if el.Rot.Mirror {
									l = 17 - l
								}
								used[l] = true
							}
						}
					}
				}
			}
		}
	}
	if airwires {
		out = append(out, eagle.BlockAttribute{Name: "AIRWIRES", Value: "YES"})
	}
	if size, ok := boardSize(b.File(d), d); ok {
		out = append(out, eagle.BlockAttribute{Name: "BOARDSIZE", Value: size})
	}
	var layers []string
	for l := 1; l <= 16; l++ {
		if used[l] {
			layers = append(layers, strconv.Itoa(l))
		}
	}
	out = append(out, eagle.BlockAttribute{Name: "LAYERS", Value: strings.TrimSpace(fmt.Sprintf("%d: %s", len(layers), strings.Join(layers, ", ")))})
	return out
}

// IsAutoBlockAttribute reports whether a design block attribute is one of
// the automatic ones.
func IsAutoBlockAttribute(name string) bool {
	return name == "AIRWIRES" || name == "BOARDSIZE" || name == "LAYERS"
}

// boardSize is the board's area (UL_BOARD.area: Eagle's extent of the
// whole board) after the drawing's grid unit.
func boardSize(f *eagle.File, d *eagle.Drawing) (string, bool) {
	x1, y1, x2, y2, ok := model.BoardArea(f)
	if !ok {
		return "", false
	}
	w, h := (x2 - x1).MM(), (y2 - y1).MM()
	num := func(v float64, dec int) string {
		p := math.Pow(10, float64(dec))
		return strconv.FormatFloat(math.Round(v*p)/p, 'f', -1, 64)
	}
	unit := ""
	if d.Grid != nil {
		unit = d.Grid.Unit.Or("")
	}
	switch unit {
	case "inch":
		return num(w/25.4, 3) + " x " + num(h/25.4, 3) + " inch", true
	case "mil":
		return num(w/0.0254, 0) + " x " + num(h/0.0254, 0) + " mil", true
	}
	return num(w, 1) + " x " + num(h, 1) + " mm", true
}

// WriteDesignBlock writes the drawing (with its pair) as a design block:
// the description, the attributes given (the automatic ones are added) in
// name order.
func (e *Editor) WriteDesignBlock(name, description string, attrs []eagle.BlockAttribute) (string, error) {
	b, err := e.DesignBlock()
	if err != nil {
		return "", err
	}
	return e.SaveDesignBlock(b, name, description, attrs)
}

// SaveDesignBlock writes a design block (the drawing's or a selection's)
// with a description and the user's attributes (its automatic ones kept).
func (e *Editor) SaveDesignBlock(b *eagle.DesignBlock, name, description string, attrs []eagle.BlockAttribute) (string, error) {
	b = &eagle.DesignBlock{Version: b.Version, Drawings: b.Drawings, Attributes: AutoBlockAttributes(b)}
	b.Description = description
	all := append([]eagle.BlockAttribute(nil), b.Attributes...)
	for _, a := range attrs {
		if !IsAutoBlockAttribute(a.Name) {
			all = append(all, a)
		}
	}
	sortAttributes(all)
	b.Attributes = all
	path := e.blockSavePath(name)
	if dir := filepath.Dir(path); dir != "" {
		os.MkdirAll(dir, 0o755)
	}
	if err := eagle.WriteDesignBlockFile(path, b); err != nil {
		return "", fmt.Errorf("WRITE DBL: %v", err)
	}
	return path, nil
}

// sortAttributes orders a block's attributes by name (as Eagle writes
// them).
func sortAttributes(as []eagle.BlockAttribute) {
	sort.SliceStable(as, func(i, j int) bool { return as[i].Name < as[j].Name })
}

// blockWaitsForClick reports whether a design block pasted here is placed
// by a click: in a board, its board is attached to the cursor; in a
// schematic, a block of one sheet (Eagle places it into the current
// sheet; more sheets are added as new sheets at once).
func (e *Editor) blockWaitsForClick(name string) bool {
	if e.Kind == Board {
		return true
	}
	if e.Kind != Schematic {
		return false
	}
	path, err := e.blockPath(name)
	if err != nil {
		return false
	}
	b, err := eagle.ReadDesignBlockFile(path)
	if err != nil || b.Schematic() == nil || b.Schematic().Schematic.Sheets == nil {
		return false
	}
	return len(b.Schematic().Schematic.Sheets.Sheets) == 1
}

// pasteDesignBlock pastes a design block: its schematic's sheets are added
// to the schematic (a single sheet placed at at in the current sheet when
// clicked), its board to the board (at at in a board editor; in a
// schematic below the board's content), with the same new names in both
// so that a pair stays consistent (Eagle's PASTE DBL).
func (e *Editor) pasteDesignBlock(name string, offset int, hasOffset bool, rot eagle.Rotation, at geom.Pt, clicked bool) error {
	path, err := e.blockPath(name)
	if err != nil {
		return fmt.Errorf("PASTE: %v", err)
	}
	b, err := eagle.ReadDesignBlockFile(path)
	if err != nil {
		return fmt.Errorf("PASTE: %v", err)
	}
	sch, brd := b.Schematic(), b.Board()
	se, be := e.schematicEditor(), e.boardEditor()
	if se == nil {
		sch = nil
	}
	if be == nil {
		brd = nil
	}
	if sch == nil && brd == nil {
		return fmt.Errorf("PASTE: %s has nothing for this drawing", filepath.Base(path))
	}
	var eds []*Editor
	for _, x := range []*Editor{se, be} {
		if x != nil {
			eds = append(eds, x)
		}
	}
	r := pasteRenames(sch, brd, offset, hasOffset, eds)
	if brd != nil && !be.askClasses(be.File.Drawing.Board.Classes, brd.Board.Classes) {
		return nil
	}
	if sch != nil && !se.askClasses(se.File.Drawing.Schematic.Classes, sch.Schematic.Classes) {
		return nil
	}
	e.Change()
	if brd != nil {
		if e.Kind != Board {
			at = belowContent(be, brd)
		}
		be.pasteBoardAs(eagle.Clone(brd), rot, at, r)
		be.modified()
		be.ratsDirty = true
		if be != e {
			be.rev++
		}
	}
	if sch != nil {
		var into *eagle.Sheet
		t := geom.Identity
		if clicked && e.Kind == Schematic && se == e {
			into = e.sheet()
			t = geom.Placement(at.X, at.Y, rot.Mirror, rot.Angle)
		}
		se.pasteSchematicAs(eagle.Clone(sch), r, into, t)
		se.modified()
		if se != e {
			se.rev++
		}
	}
	return nil
}

// belowContent is where a design block's board goes when pasted from the
// schematic: below what the board holds, left aligned, 5 mm apart.
func belowContent(be *Editor, brd *eagle.Drawing) geom.Pt {
	have := scene.Board(be.File.Eagle, scene.BoardOptions{}).Bounds
	add := scene.Board((&eagle.DesignBlock{}).File(brd).Eagle, scene.BoardOptions{}).Bounds
	if have.Empty() || add.Empty() {
		return geom.Pt{}
	}
	x := have.Min.X - add.Min.X
	y := have.Min.Y - 5 - add.Max.Y
	return geom.Pt{X: math.Round(x*10) / 10, Y: math.Round(y*10) / 10}
}
