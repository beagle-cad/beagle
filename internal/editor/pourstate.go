package editor

import "strings"

// Polygon pour is a display state, as in Eagle: RATSNEST pours the
// board's polygons and RIPUP @ shows them as outlines again. The poured
// copper isn't stored in the file.

// Poured reports whether a signal's polygons are shown poured.
func (e *Editor) Poured(signal string) bool {
	return e.poured && !e.unpoured[strings.ToUpper(signal)]
}

// AnyPoured reports whether polygons of any signal are shown poured.
func (e *Editor) AnyPoured() bool { return e.poured }

// SetPoured pours all polygons (or shows all as outlines).
func (e *Editor) SetPoured(v bool) {
	e.poured, e.unpoured = v, nil
	e.pourRev++
	e.rev++
}

// unpour shows the polygons of the named signals as outlines: all without
// names, all but the named ones with negate ("RIPUP @ ! GND").
func (e *Editor) unpour(names []string, negate bool) {
	defer func() { e.rev++ }()
	if len(names) == 0 {
		e.poured, e.unpoured = false, nil
		return
	}
	if e.unpoured == nil {
		e.unpoured = map[string]bool{}
	}
	named := map[string]bool{}
	for _, n := range names {
		if k, ok := strings.CutPrefix(n, "!"); ok {
			n, negate = k, true
		}
		named[strings.ToUpper(n)] = true
	}
	if !negate {
		for n := range named {
			e.unpoured[n] = true
		}
		return
	}
	if b := e.File.Drawing.Board; b != nil && b.Signals != nil {
		for _, s := range b.Signals.Signals {
			if n := strings.ToUpper(s.Name); !named[n] {
				e.unpoured[n] = true
			}
		}
	}
}

// PourRev changes whenever the polygons are to be poured again (RATSNEST):
// as in Eagle, edits don't recompute the pour until then.
func (e *Editor) PourRev() int { return e.pourRev }
