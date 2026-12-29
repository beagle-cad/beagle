package editor

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/hier"
)

// Hierarchical schematics: modules have their own parts and sheets. While
// a module is edited, its parts and sheets take the place of the main
// schematic's in the drawing (so that every sheet command works on the
// module); mainFile puts them back for whatever needs the whole drawing
// (saving, undo snapshots, annotation, exports).

// hierState is the hierarchy editing state of a schematic editor.
type hierState struct {
	// module is the module being edited ("" for the main schematic).
	module string
	// mainSheet, mainParts and mainSheets hold the main schematic's
	// current sheet, parts and sheets while a module is edited.
	mainSheet  int
	mainParts  *eagle.Parts
	mainSheets *eagle.Sheets
	// flat is set in flattened copies made for annotation (flatView).
	flat *hier.Flat
	// portDir is the direction of new ports (PORT).
	portDir string
	// erc is set in editors made to check one part of a hierarchical
	// schematic.
	erc *ercContext
	// printHier is PRINT's HIERARCHY option.
	printHier bool
}

// Module returns the name of the module being edited ("" for the main
// schematic).
func (e *Editor) Module() string { return e.hier.module }

// curModule returns the module being edited (nil for the main schematic).
func (e *Editor) curModule() *eagle.Module {
	if e.hier.module == "" || e.Kind != Schematic {
		return nil
	}
	return hier.FindModule(e.File.Drawing.Schematic, e.hier.module)
}

// storeModule writes the edited module's parts and sheets back to it.
func (e *Editor) storeModule() {
	s := e.File.Drawing.Schematic
	if m := e.curModule(); m != nil {
		m.Parts, m.Sheets = s.Parts, s.Sheets
	}
}

// enterModule makes a module's parts and sheets the edited ones.
func (e *Editor) enterModule(m *eagle.Module, sheet int) {
	s := e.File.Drawing.Schematic
	if e.hier.module == "" {
		e.hier.mainParts, e.hier.mainSheets, e.hier.mainSheet = s.Parts, s.Sheets, e.Sheet
	} else {
		e.storeModule()
	}
	if m.Parts == nil {
		m.Parts = eagle.NewParts()
	}
	if m.Sheets == nil {
		m.Sheets = eagle.NewSheets()
	}
	s.Parts, s.Sheets = m.Parts, m.Sheets
	e.hier.module = m.Name
	e.Sheet = sheet
	e.Group = nil
}

// leaveModule returns to the main schematic.
func (e *Editor) leaveModule() {
	if e.hier.module == "" {
		return
	}
	e.storeModule()
	s := e.File.Drawing.Schematic
	s.Parts, s.Sheets = e.hier.mainParts, e.hier.mainSheets
	e.hier.module = ""
	e.hier.mainParts, e.hier.mainSheets = nil, nil
	e.Sheet = e.hier.mainSheet
	e.Group = nil
}

// mainFile puts the main schematic back in place while a module is
// edited, so that the drawing is complete; the returned function goes
// back to the module:
//
//	defer e.mainFile()()
func (e *Editor) mainFile() func() {
	if e.hier.module == "" || e.Kind != Schematic || e.File == nil {
		return func() {}
	}
	m := e.curModule()
	if m == nil {
		return func() {}
	}
	s := e.File.Drawing.Schematic
	m.Parts, m.Sheets = s.Parts, s.Sheets
	s.Parts, s.Sheets = e.hier.mainParts, e.hier.mainSheets
	return func() {
		e.hier.mainParts, e.hier.mainSheets = s.Parts, s.Sheets
		s.Parts, s.Sheets = m.Parts, m.Sheets
	}
}

// reenterModule restores the module view after the drawing was replaced
// (UNDO, REDO): the new drawing is complete; its module takes the place
// of the main schematic again, if it still exists.
func (e *Editor) reenterModule() {
	if e.hier.module == "" || e.Kind != Schematic || e.File.Drawing.Schematic == nil {
		return
	}
	s := e.File.Drawing.Schematic
	name, sheet := e.hier.module, e.Sheet
	e.hier.module = ""
	e.Sheet = e.hier.mainSheet
	m := hier.FindModule(s, name)
	if m == nil {
		if s.Sheets != nil && e.Sheet >= len(s.Sheets.Sheets) {
			e.Sheet = 0
		}
		return
	}
	e.enterModule(m, 0)
	if sheet < len(m.Sheets.Sheets) {
		e.Sheet = sheet
	}
}

// viewKey stores the edited module and sheet in undo entries: undoing
// goes back to where the change was made, and entering or leaving a
// module is a step of its own (as in Eagle).
const viewKey DrawingKind = -1

func (e *Editor) captureView(h histEntry) {
	if e.Kind != Schematic || e.File == nil || e.File.Drawing.Schematic == nil || e.File.Drawing.Schematic.Modules == nil {
		return
	}
	h[viewKey] = []byte(e.hier.module + "\x00" + strconv.Itoa(e.Sheet))
}

func (e *Editor) applyView(h histEntry) {
	v, ok := h[viewKey]
	if !ok || e.Kind != Schematic {
		return
	}
	name, n, _ := strings.Cut(string(v), "\x00")
	sheet, _ := strconv.Atoi(n)
	s := e.File.Drawing.Schematic
	if !strings.EqualFold(name, e.hier.module) {
		e.leaveModule()
		if m := hier.FindModule(s, name); m != nil {
			e.enterModule(m, 0)
		}
	}
	if s.Sheets != nil && sheet >= 0 && sheet < len(s.Sheets.Sheets) {
		e.Sheet = sheet
	}
}

// flatView returns an editor on the schematic with all module instances
// expanded (see package hier), as the board sees it; e itself when the
// schematic has no modules in use and no module is edited.
func (e *Editor) flatView() *Editor {
	if e.Kind != Schematic || e.File == nil || e.File.Drawing.Schematic == nil {
		return e
	}
	if e.hier.module == "" && !hier.IsHierarchical(e.File.Drawing.Schematic) {
		return e
	}
	defer e.mainFile()()
	fl := hier.Flatten(e.File)
	f := fl.File
	if f == e.File {
		f = hier.Shallow(f) // keeps the main parts and sheets
	}
	fe := &Editor{File: f, Path: e.Path, Kind: Schematic, UI: nopUI{}, hist: &history{}, Settings: e.Settings, newStmt: true}
	fe.Params = e.Params
	fe.hier.flat = fl
	return fe
}

// --- EDIT name.mod, name.mN, .mN ------------------------------------------------

// editHier handles the EDIT forms of hierarchical schematics: a module
// (created if needed) or a sheet of one, and main sheets (.sN) while a
// module is edited. It reports whether name was such a form.
func (e *Editor) editHier(name, to string) (bool, error) {
	if e.Kind != Schematic {
		return false, nil
	}
	low := strings.ToLower(name)
	if to != "" {
		return e.moveSheetHier(name, to)
	}
	if strings.HasPrefix(low, ".s") {
		if e.hier.module == "" {
			return false, nil
		}
		n, err := strconv.Atoi(low[2:])
		if err != nil {
			return true, fmt.Errorf("EDIT: bad sheet %q", name)
		}
		e.Change() // leaving a module can be undone
		e.leaveModule()
		return true, e.editSheet(n - 1)
	}
	dot := strings.LastIndex(low, ".")
	if dot < 0 {
		return false, nil
	}
	base, ext := name[:dot], low[dot+1:]
	sheet := 1
	switch {
	case ext == "mod":
	case len(ext) > 1 && ext[0] == 'm':
		n, err := strconv.Atoi(ext[1:])
		if err != nil {
			return false, nil
		}
		sheet = n
	default:
		return false, nil
	}
	s := e.File.Drawing.Schematic
	var m *eagle.Module
	if base == "" {
		m = e.curModule()
		if m == nil {
			return true, fmt.Errorf("EDIT %s: no module is being edited", name)
		}
	} else {
		if !validName(base) {
			return true, fmt.Errorf("EDIT: invalid module name '%s'", base)
		}
		m = hier.FindModule(s, base)
		if m == nil {
			e.Change()
			m = newModule(strings.ToUpper(base))
			if s.Modules == nil {
				s.Modules = eagle.NewModules()
			}
			s.Modules.Modules = append(s.Modules.Modules, m)
		}
	}
	if m.Name != e.hier.module {
		e.Change() // entering a module can be undone
		e.enterModule(m, 0)
	}
	return true, e.editSheet(sheet - 1)
}

// removeHier handles REMOVE of modules (name.mod) and of module sheets
// (name.mN, .mN), and of main sheets (.sN) while a module is edited. It
// reports whether name was such a form.
func (e *Editor) removeHier(name string) (bool, error) {
	if e.Kind != Schematic {
		return false, nil
	}
	low := strings.ToLower(name)
	dot := strings.LastIndex(low, ".")
	if dot < 0 {
		return false, nil
	}
	base, ext := name[:dot], low[dot+1:]
	s := e.File.Drawing.Schematic
	switch {
	case strings.HasPrefix(ext, "s") && base == "" && e.hier.module != "":
		n, err := strconv.Atoi(ext[1:])
		if err != nil {
			return false, nil
		}
		if e.confirmChoice(fmt.Sprintf("Remove sheet .s%d?", n), []string{"Yes", "No"}, 0) != 0 {
			return true, nil
		}
		m, sheet := e.curModule(), e.Sheet
		e.leaveModule()
		err = e.removeSheet(n - 1)
		e.enterModule(m, sheet)
		return true, err
	case ext == "mod":
		m := hier.FindModule(s, base)
		if m == nil {
			return true, fmt.Errorf("REMOVE: no module %s", base)
		}
		e.Change()
		if strings.EqualFold(e.hier.module, m.Name) {
			e.leaveModule()
		}
		// Its instances go with it.
		e.removeInstancesOf(m)
		for i, x := range s.Modules.Modules {
			if x == m {
				s.Modules.Modules = append(s.Modules.Modules[:i], s.Modules.Modules[i+1:]...)
				break
			}
		}
		if len(s.Modules.Modules) == 0 {
			s.Modules = nil
		}
		return true, nil
	case len(ext) > 1 && ext[0] == 'm':
		n, err := strconv.Atoi(ext[1:])
		if err != nil {
			return false, nil
		}
		m := e.curModule()
		if base != "" {
			m = hier.FindModule(s, base)
		}
		if m == nil {
			return true, fmt.Errorf("REMOVE: no module %s", base)
		}
		if e.confirmChoice(fmt.Sprintf("Remove sheet .m%d?", n), []string{"Yes", "No"}, 0) != 0 {
			return true, nil
		}
		if strings.EqualFold(m.Name, e.hier.module) {
			return true, e.removeSheet(n - 1)
		}
		cur, sheet := e.curModule(), e.Sheet
		e.enterModule(m, 0)
		err = e.removeSheet(n - 1)
		if cur != nil {
			e.enterModule(cur, sheet)
		} else {
			e.leaveModule()
		}
		return true, err
	}
	return false, nil
}

// removeInstancesOf deletes the instances of module m (in the main
// schematic and in modules) and the references to their ports.
func (e *Editor) removeInstancesOf(m *eagle.Module) {
	defer e.mainFile()()
	s := e.File.Drawing.Schematic
	clean := func(sheets *eagle.Sheets) {
		if sheets == nil {
			return
		}
		for _, sh := range sheets.Sheets {
			if sh.Moduleinsts == nil {
				continue
			}
			gone := map[string]bool{}
			keep := sh.Moduleinsts.Moduleinsts[:0]
			for _, mi := range sh.Moduleinsts.Moduleinsts {
				if strings.EqualFold(mi.Module, m.Name) {
					gone[mi.Name] = true
					continue
				}
				keep = append(keep, mi)
			}
			sh.Moduleinsts.Moduleinsts = keep
			if len(keep) == 0 {
				sh.Moduleinsts = nil
			}
			if len(gone) == 0 {
				continue
			}
			dropPortrefsIn(sh, func(pr *eagle.Portref) bool { return gone[pr.Moduleinst] })
		}
	}
	clean(s.Sheets)
	for _, x := range s.Modules.Modules {
		clean(x.Sheets)
	}
}

// renameModule is RENAME old.mod new[.mod] in a schematic: the module and
// its instances get the new name.
func (e *Editor) renameModule(old, name string) error {
	if !strings.HasSuffix(strings.ToLower(old), ".mod") {
		return errors.New("RENAME: give the module as name.mod")
	}
	old = old[:len(old)-4]
	if strings.HasSuffix(strings.ToLower(name), ".mod") {
		name = name[:len(name)-4]
	}
	name = strings.ToUpper(name)
	if !validName(name) {
		return fmt.Errorf("RENAME: invalid module name '%s'", name)
	}
	s := e.File.Drawing.Schematic
	m := hier.FindModule(s, old)
	if m == nil {
		return fmt.Errorf("RENAME: no module %s", old)
	}
	if x := hier.FindModule(s, name); x != nil && x != m {
		return fmt.Errorf("RENAME: module %s already exists", name)
	}
	e.Change()
	restore := e.mainFile()
	rename := func(sheets *eagle.Sheets) {
		if sheets == nil {
			return
		}
		for _, sh := range sheets.Sheets {
			if sh.Moduleinsts == nil {
				continue
			}
			for _, mi := range sh.Moduleinsts.Moduleinsts {
				if strings.EqualFold(mi.Module, m.Name) {
					mi.Module = name
				}
			}
		}
	}
	rename(s.Sheets)
	for _, x := range s.Modules.Modules {
		rename(x.Sheets)
	}
	restore()
	if strings.EqualFold(e.hier.module, m.Name) {
		e.hier.module = name
	}
	m.Name = name
	return nil
}

// validName reports whether a module, instance or port name is
// acceptable (no blanks, semicolons or colons).
func validName(s string) bool {
	return s != "" && !strings.ContainsAny(s, " \t;:")
}

// newModule makes an empty module with one sheet, in Eagle's default
// size.
func newModule(name string) *eagle.Module {
	m := eagle.NewModule()
	m.Name = name
	m.Dx, m.Dy = eagle.FromMM(30.48), eagle.FromMM(20.32)
	m.Ports = eagle.NewPorts()
	m.Variantdefs = eagle.NewVariantdefs()
	m.Parts = eagle.NewParts()
	m.Sheets = eagle.NewSheets()
	m.Sheets.Sheets = append(m.Sheets.Sheets, newSheet())
	return m
}

func newSheet() *eagle.Sheet {
	sh := eagle.NewSheet()
	sh.Plain = eagle.NewPlain()
	sh.Instances = eagle.NewInstances()
	sh.Busses = eagle.NewBusses()
	sh.Nets = eagle.NewNets()
	return sh
}

// --- Module instance geometry --------------------------------------------------

// PortLength is how far a port's connection point lies outside the
// module instance's border.
const PortLength = 5.08

// moduleOf returns the module of an instance.
func (e *Editor) moduleOf(mi *eagle.Moduleinst) *eagle.Module {
	return hier.FindModule(e.File.Drawing.Schematic, mi.Module)
}

func moduleinstXform(mi *eagle.Moduleinst) geom.Xform {
	return geom.Placement(mi.X.MM(), mi.Y.MM(), mi.Rot.Mirror, mi.Rot.Angle)
}

// invert returns the inverse of an affine transform.
func invert(t geom.Xform) geom.Xform {
	d := t.Det()
	if d == 0 {
		return geom.Identity
	}
	a, b, dd, ee := t.E/d, -t.B/d, -t.D/d, t.A/d
	return geom.Xform{A: a, B: b, C: -(a*t.C + b*t.F), D: dd, E: ee, F: -(dd*t.C + ee*t.F)}
}

// PortPoint is a port's connection point relative to the instance origin
// (unrotated): PortLength outside the border, at coord from the side's
// middle.
func PortPoint(m *eagle.Module, p *eagle.Port) geom.Pt {
	hw, hh, c := m.Dx.MM()/2, m.Dy.MM()/2, p.Coord.MM()
	switch strings.ToLower(p.Side) {
	case "left":
		return geom.Pt{X: -hw - PortLength, Y: c}
	case "right":
		return geom.Pt{X: hw + PortLength, Y: c}
	case "top":
		return geom.Pt{X: c, Y: hh + PortLength}
	default:
		return geom.Pt{X: c, Y: -hh - PortLength}
	}
}

// portSide picks the side of a module symbol nearest to a point (relative
// to its center) and the position along it, as PORT places ports.
func portSide(m *eagle.Module, p geom.Pt) (string, float64) {
	hw, hh := m.Dx.MM()/2, m.Dy.MM()/2
	clamp := func(v, lim float64) float64 { return math.Max(-lim, math.Min(lim, v)) }
	if math.Abs(p.X) > math.Abs(p.Y) {
		if p.X > 0 {
			return "right", clamp(p.Y, hh)
		}
		return "left", clamp(p.Y, hh)
	}
	if p.Y > 0 {
		return "top", clamp(p.X, hw)
	}
	return "bottom", clamp(p.X, hw)
}

// moduleinstPorts returns the world positions of an instance's ports.
func (e *Editor) moduleinstPorts(mi *eagle.Moduleinst) []connPoint {
	m := e.moduleOf(mi)
	if m == nil || m.Ports == nil {
		return nil
	}
	t := moduleinstXform(mi)
	var out []connPoint
	for _, p := range m.Ports.Ports {
		out = append(out, connPoint{p.Name, t.Apply(PortPoint(m, p))})
	}
	return out
}

// hitModuleinst picks a module instance: anywhere inside its frame or
// near it. Its attributes, which sit at the origin, win over it.
func (e *Editor) hitModuleinst(h Hit, mi *eagle.Moduleinst, p geom.Pt) (Hit, bool) {
	m := e.moduleOf(mi)
	if m == nil {
		return h, false
	}
	h.Point = pt(mi.X, mi.Y)
	l := invert(moduleinstXform(mi)).Apply(p)
	hw, hh := m.Dx.MM()/2, m.Dy.MM()/2
	dx := math.Max(math.Abs(l.X)-hw, 0)
	dy := math.Max(math.Abs(l.Y)-hh, 0)
	h.Dist = math.Hypot(dx, dy) + 1e-6
	return h, true
}

// sheetModuleinsts are the module instances on the current sheet.
func (e *Editor) sheetModuleinsts() []*eagle.Moduleinst {
	sh := e.sheet()
	if sh == nil || sh.Moduleinsts == nil {
		return nil
	}
	return sh.Moduleinsts.Moduleinsts
}

// moduleinstByName finds a module instance of the current context (any
// sheet) by name.
func (e *Editor) moduleinstByName(name string) (*eagle.Moduleinst, int) {
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return nil, -1
	}
	for si, sh := range s.Sheets.Sheets {
		if sh.Moduleinsts == nil {
			continue
		}
		for _, mi := range sh.Moduleinsts.Moduleinsts {
			if strings.EqualFold(mi.Name, name) {
				return mi, si
			}
		}
	}
	return nil, -1
}

// portMark tags pinHits that are module instance ports (part is the mark
// followed by the instance name, pin the port).
const portMark = "\x00port:"

// portAt finds a (net) port's connection point within tol of p on the
// current sheet. Bus ports don't connect to nets (see busPortAt).
func (e *Editor) portAt(p geom.Pt, tol float64) (pinHit, bool) {
	best, bd := pinHit{}, math.Inf(1)
	for _, mi := range e.sheetModuleinsts() {
		for _, c := range e.moduleinstPorts(mi) {
			if hier.IsBusPort(c.name) {
				continue
			}
			if d := c.at.Dist(p); d <= tol+1e-9 && d < bd {
				best, bd = pinHit{portMark + mi.Name, "", c.name, c.at}, d
			}
		}
	}
	return best, !math.IsInf(bd, 1)
}

// portsOnSegment are the ports whose connection points lie strictly
// inside the line a-b.
func (e *Editor) portsOnSegment(a, b geom.Pt) []pinHit {
	w := &eagle.Wire{X1: coord(a.X), Y1: coord(a.Y), X2: coord(b.X), Y2: coord(b.Y)}
	var out []pinHit
	for _, mi := range e.sheetModuleinsts() {
		for _, c := range e.moduleinstPorts(mi) {
			if hit, end := onWire(w, c.at); hit && !end && !hier.IsBusPort(c.name) {
				out = append(out, pinHit{portMark + mi.Name, "", c.name, c.at})
			}
		}
	}
	return out
}

// isPortHit reports whether a pinHit is a port, with its instance name.
func isPortHit(h pinHit) (string, bool) {
	return strings.CutPrefix(h.part, portMark)
}

// addPortref adds a port reference to a segment (once).
func addPortref(s *eagle.Segment, inst, port string) {
	for _, it := range s.Items {
		if pr, ok := it.(*eagle.Portref); ok && pr.Moduleinst == inst && pr.Port == port {
			return
		}
	}
	pr := eagle.NewPortref()
	pr.Moduleinst, pr.Port = inst, port
	s.Items = append(s.Items, pr)
}

// portrefPos is the position of a port reference on the current sheet.
func (e *Editor) portrefPos(pr *eagle.Portref) (geom.Pt, bool) {
	for _, mi := range e.sheetModuleinsts() {
		if mi.Name != pr.Moduleinst {
			continue
		}
		for _, c := range e.moduleinstPorts(mi) {
			if c.name == pr.Port {
				return c.at, true
			}
		}
	}
	return geom.Pt{}, false
}

// --- Editing module instances ------------------------------------------------

// deleteModuleinst removes a module instance and its port references.
func (e *Editor) deleteModuleinst(mi *eagle.Moduleinst) {
	sh := e.sheet()
	if sh == nil || sh.Moduleinsts == nil {
		return
	}
	for i, x := range sh.Moduleinsts.Moduleinsts {
		if x == mi {
			sh.Moduleinsts.Moduleinsts = append(sh.Moduleinsts.Moduleinsts[:i], sh.Moduleinsts.Moduleinsts[i+1:]...)
			break
		}
	}
	if len(sh.Moduleinsts.Moduleinsts) == 0 {
		sh.Moduleinsts = nil
	}
	e.removePortrefs(func(pr *eagle.Portref) bool { return pr.Moduleinst == mi.Name })
}

// removePortrefs deletes the port references for which drop is true from
// the current context's sheets.
func (e *Editor) removePortrefs(drop func(*eagle.Portref) bool) {
	s := e.File.Drawing.Schematic
	if s.Sheets == nil {
		return
	}
	for _, x := range s.Sheets.Sheets {
		dropPortrefsIn(x, drop)
	}
}

// renameModuleinst renames a module instance and its port references.
func (e *Editor) renameModuleinst(mi *eagle.Moduleinst, name string) error {
	name = strings.ToUpper(name)
	if !validName(name) {
		return fmt.Errorf("NAME: invalid name '%s'", name)
	}
	if x, _ := e.moduleinstByName(name); x != nil && x != mi {
		return fmt.Errorf("NAME: module instance %s already exists", name)
	}
	old := mi.Name
	s := e.File.Drawing.Schematic
	for _, x := range s.Sheets.Sheets {
		for _, seg := range sheetSegments(x) {
			for _, it := range seg.Items {
				if pr, ok := it.(*eagle.Portref); ok && pr.Moduleinst == old {
					pr.Moduleinst = name
				}
			}
		}
	}
	mi.Name = name
	// The smashed name shows the new name.
	for _, a := range mi.Attributes {
		if strings.EqualFold(a.Name, "NAME") {
			a.Value = eagle.Some(name)
		}
	}
	return nil
}

// copyModuleinst places a copy of a module instance, unconnected, named
// after it: its name without the trailing number, followed by the first
// free number (CC gives CC1, AMP5 gives AMP1 if that is free). Its
// attributes are copied as they are.
func (e *Editor) copyModuleinst(mi *eagle.Moduleinst, t geom.Xform) {
	c := eagle.Clone(mi)
	prefix := strings.TrimRight(mi.Name, "0123456789")
	for i := 1; ; i++ {
		name := prefix + strconv.Itoa(i)
		if x, _ := e.moduleinstByName(name); x == nil {
			c.Name = name
			break
		}
	}
	c.Offset = 0
	applyXform(c, t)
	sh := e.sheet()
	if sh.Moduleinsts == nil {
		sh.Moduleinsts = eagle.NewModuleinsts()
	}
	sh.Moduleinsts.Moduleinsts = append(sh.Moduleinsts.Moduleinsts, c)
}

// nextModuleinstName is the first free name for an instance of m: the
// given prefix, else the module's prefix, else its name, followed by a
// number ("-" in between when the prefix ends in a digit).
func (e *Editor) nextModuleinstName(m *eagle.Module, prefix string) string {
	if prefix == "" && m != nil {
		prefix = m.Prefix
		if prefix == "" {
			prefix = m.Name
		}
	}
	prefix = strings.ToUpper(prefix)
	if n := len(prefix); n > 0 && prefix[n-1] >= '0' && prefix[n-1] <= '9' {
		prefix += "-"
	}
	for i := 1; ; i++ {
		name := prefix + strconv.Itoa(i)
		if x, _ := e.moduleinstByName(name); x == nil {
			return name
		}
	}
}

// moduleUses reports whether module m contains (directly or deeper) an
// instance of module target.
func moduleUses(s *eagle.Schematic, m *eagle.Module, target string, depth int) bool {
	if m == nil || m.Sheets == nil || depth > 32 {
		return false
	}
	for _, sh := range m.Sheets.Sheets {
		if sh.Moduleinsts == nil {
			continue
		}
		for _, mi := range sh.Moduleinsts.Moduleinsts {
			if strings.EqualFold(mi.Module, target) || moduleUses(s, hier.FindModule(s, mi.Module), target, depth+1) {
				return true
			}
		}
	}
	return false
}
