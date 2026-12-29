package editor

import (
	"fmt"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/hier"
)

// Moving sheets between the main schematic and modules (EDIT .s2 modY.m1,
// EDIT modX.m3 modY.m1, EDIT modX.m1 .s1 ...): the sheet is inserted
// before the target sheet (or last, if that doesn't exist) and becomes the
// edited one. Its parts and module instances go with it into the target's
// name space; names taken there are replaced by the name without its
// trailing number followed by the lowest free number (R1 becomes R2, XYZ
// becomes XYZ1). A context left without sheets gets an empty one. A sheet
// with an instance of the target module (or of a module using it) can't
// move into it.

// sheetRef is a sheet of the main schematic (module "") or of a module.
type sheetRef struct {
	module string // "" for the main schematic
	index  int    // 0-based
}

// isSheetSpec reports whether an EDIT parameter names a sheet: .sN, .mN
// or module.mN.
func isSheetSpec(s string) bool {
	low := strings.ToLower(s)
	if strings.HasPrefix(low, ".s") {
		return true
	}
	dot := strings.LastIndex(low, ".")
	if dot < 0 || len(low) < dot+3 || low[dot+1] != 'm' {
		return false
	}
	_, err := strconv.Atoi(low[dot+2:])
	return err == nil
}

// parseSheetSpec resolves .sN, .mN (the edited module) and module.mN.
func (e *Editor) parseSheetSpec(spec string) (sheetRef, error) {
	low := strings.ToLower(spec)
	dot := strings.LastIndex(low, ".")
	if dot < 0 || len(low) < dot+3 {
		return sheetRef{}, fmt.Errorf("EDIT: bad sheet %q", spec)
	}
	n, err := strconv.Atoi(low[dot+2:])
	if err != nil || n < 1 {
		return sheetRef{}, fmt.Errorf("EDIT: bad sheet %q", spec)
	}
	switch {
	case low[dot+1] == 's' && dot == 0:
		return sheetRef{"", n - 1}, nil
	case low[dot+1] != 'm':
		return sheetRef{}, fmt.Errorf("EDIT: bad sheet %q", spec)
	case dot == 0:
		if e.hier.module == "" {
			return sheetRef{}, fmt.Errorf("EDIT %s: no module is being edited", spec)
		}
		return sheetRef{e.hier.module, n - 1}, nil
	}
	m := hier.FindModule(e.File.Drawing.Schematic, spec[:dot])
	if m == nil {
		return sheetRef{}, fmt.Errorf("EDIT: no module %s", spec[:dot])
	}
	return sheetRef{m.Name, n - 1}, nil
}

// moveSheetHier is EDIT with two sheets in a schematic. It reports false
// for a move within the main schematic while it is edited (left to
// moveSheet).
func (e *Editor) moveSheetHier(from, to string) (bool, error) {
	if !isSheetSpec(from) || !isSheetSpec(to) {
		return true, fmt.Errorf("EDIT: give two sheets (.sN, .mN or module.mN)")
	}
	src, err := e.parseSheetSpec(from)
	if err != nil {
		return true, err
	}
	dst, err := e.parseSheetSpec(to)
	if err != nil {
		return true, err
	}
	if src.module == "" && dst.module == "" && e.hier.module == "" {
		return false, nil
	}
	if strings.EqualFold(src.module, dst.module) {
		// Within one context: reorder there.
		if !strings.EqualFold(e.hier.module, src.module) {
			e.Change()
			e.leaveModule()
			if src.module != "" {
				e.enterModule(hier.FindModule(e.File.Drawing.Schematic, src.module), 0)
			}
		}
		return true, e.moveSheet(fmt.Sprintf(".s%d", src.index+1), fmt.Sprintf(".s%d", dst.index+1))
	}
	return true, e.moveSheetTo(src, dst)
}

// hierContext is the parts and sheets of the main schematic or a module.
type hierContext struct {
	module *eagle.Module // nil for the main schematic
	parts  **eagle.Parts
	sheets **eagle.Sheets
}

func (e *Editor) hierContext(name string) hierContext {
	s := e.File.Drawing.Schematic
	if name == "" {
		return hierContext{nil, &s.Parts, &s.Sheets}
	}
	m := hier.FindModule(s, name)
	return hierContext{m, &m.Parts, &m.Sheets}
}

// moveSheetTo moves a sheet into another context (main or module).
func (e *Editor) moveSheetTo(src, dst sheetRef) error {
	s := e.File.Drawing.Schematic
	// Work on the complete drawing.
	restore := e.mainFile()
	sc, dc := e.hierContext(src.module), e.hierContext(dst.module)
	fail := func(err error) error { restore(); return err }
	if *sc.sheets == nil || src.index >= len((*sc.sheets).Sheets) {
		return fail(fmt.Errorf("EDIT: no sheet %d", src.index+1))
	}
	sh := (*sc.sheets).Sheets[src.index]
	if dc.module != nil && sh.Moduleinsts != nil {
		for _, mi := range sh.Moduleinsts.Moduleinsts {
			if strings.EqualFold(mi.Module, dc.module.Name) || moduleUses(s, hier.FindModule(s, mi.Module), dc.module.Name, 0) {
				return fail(fmt.Errorf("Can't move to module %s. This would lead to cyclic dependency:\nModule %s, which is instantiated by %s, depends on this module.", dc.module.Name, mi.Module, mi.Name))
			}
		}
	}
	// The sheet's parts: those placed on it. A part with gates on other
	// sheets too can't be split.
	onSheet := map[string]bool{}
	if sh.Instances != nil {
		for _, in := range sh.Instances.Instances {
			onSheet[in.Part] = true
		}
	}
	for i, x := range (*sc.sheets).Sheets {
		if i == src.index || x.Instances == nil {
			continue
		}
		for _, in := range x.Instances.Instances {
			if onSheet[in.Part] {
				return fail(fmt.Errorf("EDIT: part %s has gates on other sheets", in.Part))
			}
		}
	}
	restore()
	e.Change()
	e.leaveModule()
	// Take the sheet out of its context (which keeps at least one sheet).
	ss := (*sc.sheets).Sheets
	(*sc.sheets).Sheets = append(append([]*eagle.Sheet{}, ss[:src.index]...), ss[src.index+1:]...)
	if len((*sc.sheets).Sheets) == 0 {
		(*sc.sheets).Sheets = append((*sc.sheets).Sheets, newSheet())
	}
	// Its parts move along, renamed where the name is taken.
	if *dc.parts == nil {
		*dc.parts = eagle.NewParts()
	}
	if *dc.sheets == nil {
		*dc.sheets = eagle.NewSheets()
	}
	taken := map[string]bool{}
	for _, p := range (*dc.parts).Parts {
		taken[strings.ToUpper(p.Name)] = true
	}
	partNames := map[string]string{}
	if *sc.parts != nil {
		keep := (*sc.parts).Parts[:0]
		for _, p := range (*sc.parts).Parts {
			if !onSheet[p.Name] {
				keep = append(keep, p)
				continue
			}
			name := freeName(p.Name, taken)
			taken[strings.ToUpper(name)] = true
			partNames[p.Name] = name
			p.Name = name
			(*dc.parts).Parts = append((*dc.parts).Parts, p)
		}
		(*sc.parts).Parts = keep
	}
	// Module instances too.
	instNames := map[string]string{}
	if sh.Moduleinsts != nil {
		used := map[string]bool{}
		for _, x := range (*dc.sheets).Sheets {
			if x.Moduleinsts == nil {
				continue
			}
			for _, mi := range x.Moduleinsts.Moduleinsts {
				used[strings.ToUpper(mi.Name)] = true
			}
		}
		for _, mi := range sh.Moduleinsts.Moduleinsts {
			name := freeName(mi.Name, used)
			used[strings.ToUpper(name)] = true
			if name != mi.Name {
				instNames[mi.Name] = name
				mi.Name = name
			}
			if dc.module != nil {
				mi.Offset = 0 // offsets are for the main schematic only
			}
		}
	}
	if sh.Instances != nil {
		for _, in := range sh.Instances.Instances {
			if n, ok := partNames[in.Part]; ok {
				in.Part = n
			}
		}
	}
	for _, seg := range sheetSegments(sh) {
		for _, it := range seg.Items {
			switch o := it.(type) {
			case *eagle.Pinref:
				if n, ok := partNames[o.Part]; ok {
					o.Part = n
				}
			case *eagle.Portref:
				if n, ok := instNames[o.Moduleinst]; ok {
					o.Moduleinst = n
				}
			}
		}
	}
	// Insert it before the target sheet (last if there is none).
	ds := (*dc.sheets).Sheets
	at := min(dst.index, len(ds))
	(*dc.sheets).Sheets = append(append(append([]*eagle.Sheet{}, ds[:at]...), sh), ds[at:]...)
	// And edit it.
	if dc.module != nil {
		e.enterModule(dc.module, at)
	} else {
		e.Sheet = at
	}
	return nil
}

// freeName returns name if it isn't taken, else the name without its
// trailing number followed by the lowest number that is free.
func freeName(name string, taken map[string]bool) string {
	if !taken[strings.ToUpper(name)] {
		return name
	}
	prefix := strings.TrimRight(name, "0123456789")
	for i := 1; ; i++ {
		n := prefix + strconv.Itoa(i)
		if !taken[strings.ToUpper(n)] {
			return n
		}
	}
}
