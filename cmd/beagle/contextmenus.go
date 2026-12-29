package main

import (
	"fmt"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/editor"
	"beagle/internal/geom"

	"github.com/AllenDang/cimgui-go/imgui"
)

// The object context menus (a right click on an object with no command
// active), as Eagle 9.6.1 shows them for each kind of object
// (tools/refharness/uisteps/objects.py). An entry runs its command at the
// clicked object. Eagle's cloud entries (Add Custom 3D Package) and its
// SPICE entries (Add Model, Phase Probe, Voltage Probe) are left out.

// ctxEntry is one entry: the command run at the object, or run, an
// action of its own on the object.
type ctxEntry struct {
	label, cmd string
	run        func(d *drawingTab, h editor.Hit)
	sub        []ctxEntry               // a submenu
	enabled    func(d *drawingTab) bool // nil: always
}

func ctxSub(label string, sub ...ctxEntry) ctxEntry { return ctxEntry{label: label, sub: sub} }

// ctxAt runs a command at the menu's point: cmd "(" mods at ")".
func ctxAt(label, cmd, mods string, open bool) ctxEntry {
	return ctxRun(label, func(d *drawingTab, h editor.Hit) {
		t := fmt.Sprintf("%s (%s%gmm %gmm)", cmd, mods, d.contextAt.X, d.contextAt.Y)
		if open {
			d.startCommand(t)
			return
		}
		d.contextExec(";" + t + ";")
	})
}

func ctxRun(label string, run func(d *drawingTab, h editor.Hit)) ctxEntry {
	return ctxEntry{label: label, run: run}
}

func ctx(label, cmd string) ctxEntry { return ctxEntry{label: label, cmd: cmd} }

// ctxLib opens the object's footprint, symbol or device set in its library
// from the library path; Eagle, when the library is not there:
// "Library <name>.lbr was not found in current library path(s)...".
func ctxLib(label string) ctxEntry {
	kind := map[string]string{"Open Footprint": "pac", "Open Symbol": "sym", "Open Device": "dev"}[label]
	return ctxRun(label, func(d *drawingTab, h editor.Hit) {
		lib, name, ok := d.ed.LibraryObject(h, kind)
		if !ok {
			return
		}
		file := libFileNamed(editor.SharedSettings.LibraryFiles(), lib)
		if file == "" {
			d.errMsg = "Library " + lib + ".lbr was not found in current library path(s).\nPlease adjust the library paths or download or export the drawing libraries first!"
			return
		}
		d.a.open(file)
		for _, t := range d.a.tabs {
			if l, ok := t.(*drawingTab); ok && l.ed.Kind == editor.Library && strings.EqualFold(l.ed.Path, file) {
				l.exec("EDIT '" + strings.ReplaceAll(name, "'", "''") + "." + kind + "';")
				d.a.selectNext = l
			}
		}
	})
}

// ctxCopyToLib copies the object's footprint, symbol or device set into the
// open library and edits it there; disabled while no library is open, as
// Eagle's.
func ctxCopyToLib(label string) ctxEntry {
	kind := map[string]string{"Copy Footprint to Library": "pac", "Copy Symbol to Library": "sym",
		"Copy Device to Library": "dev"}[label]
	c := ctxRun(label, func(d *drawingTab, h editor.Hit) {
		lib := d.a.cpEditor(editor.Library)
		if lib == nil {
			return
		}
		name, obj, ok := d.ed.LibraryObject(h, kind)
		if !ok {
			return
		}
		src := d.ed.DrawingLibrary(name)
		if src == nil {
			return
		}
		lib.input(func() error { return lib.ed.CopyIntoLibrary(src, kind, obj) })
		d.a.selectNext = lib
	})
	c.enabled = func(d *drawingTab) bool { return d.a.cpEditor(editor.Library) != nil }
	return c
}

var (
	ctxProperties = ctx("Properties", "INFO")
	// Eagle (tools/refharness/uisteps/ctxactions.py): New Group opens the
	// New Group dialog for the object; Fanout Device and Fanout Signal
	// start FANOUT (its prompt, the device or signal then clicked);
	// Dimension starts DIMENSION on the object's own points, the
	// alignment point then clicked.
	ctxGroupEntry = ctxRun("New Group", func(d *drawingTab, h editor.Hit) {
		d.ed.SelectRefs([]editor.Ref{h.Ref})
		d.startCommand("NEWGROUP;")
	})
	ctxFanoutDevice = ctxRun("Fanout Device", func(d *drawingTab, h editor.Hit) { d.startCommand("FANOUT DEVICE") })
	ctxFanoutSignal = ctxRun("Fanout Signal", func(d *drawingTab, h editor.Hit) { d.startCommand("FANOUT SIGNAL") })
	ctxDimension    = ctxRun("Dimension", func(d *drawingTab, h editor.Hit) {
		if t := dimensionOf(h); t != "" {
			d.startCommand(t)
		}
	})
	// Restore Position starts REPOSITION (its prompt).
	ctxRestorePosition = ctxRun("Restore Position", func(d *drawingTab, h editor.Hit) { d.startCommand("REPOSITION") })
	// Convert To Polygon / Wires: a submenu, Copy (the originals kept:
	// POLYGONIZE with Alt) and Replace.
	ctxConvertToPolygon = ctxSub("Convert To Polygon", ctxAt("Copy", "POLYGONIZE", "A ", false),
		ctxAt("Replace", "POLYGONIZE", "", false))
	ctxConvertToWires = ctxSub("Convert To Wires", ctxAt("Copy", "POLYGONIZE", "A ", false),
		ctxAt("Replace", "POLYGONIZE", "", false))
	// Breakout Pins: Select pins ... (NETBREAKOUT's dialog, then the pins
	// clicked) and All Pins (the dialog, then every free pin of the gate).
	ctxBreakoutPins = ctxSub("Breakout Pins",
		ctxRun("Select pins ...", func(d *drawingTab, h editor.Hit) { d.startCommand("NETBREAKOUT;") }),
		ctxRun("All Pins", func(d *drawingTab, h editor.Hit) {
			gate, _ := d.ed.ContextBreakout(h)
			if gate == "" {
				return
			}
			d.PromptNetBreakout(func(o editor.NetBreakoutOptions) error {
				d.exec(";NETBREAKOUT " + o.Text() + " '" + gate + "';")
				return nil
			})
		}))
	// Breakout Bus: All Nets (BREAKOUTBUS), Selected Nets (BREAKOUTSEL: the
	// Breakout Bus dialog), Single Net (BREAKOUTSNG); the nets then placed.
	ctxBreakoutBus = ctxSub("Breakout Bus", ctxAt("All Nets", "BREAKOUTBUS", "", true),
		ctxAt("Selected Nets", "BREAKOUTSEL", "", true), ctxAt("Single Net", "BREAKOUTSNG", "", true))
	ctxShow   = ctx("Show", "SHOW")
	ctxDelete = ctx("Delete", "DELETE")
	ctxName   = ctx("Name", "NAME")
	ctxValue  = ctx("Value", "VALUE")
)

// contextEntries are Eagle's context menu entries for an object (nil:
// Beagle's generic menu is used).
func contextEntries(e *editor.Editor, h editor.Hit) []ctxEntry {
	brd := e.Kind == editor.Board
	switch h.Obj.(type) {
	case *eagle.Element:
		return []ctxEntry{
			ctx("Attribute", "ATTRIBUTE"), ctx("Copy", "COPY"), ctxDelete, ctxFanoutDevice,
			ctx("Lock", "LOCK"), ctx("Mirror", "MIRROR"), ctx("Move", "MOVE"), ctxName, ctx("Replace", "REPLACE"),
			ctx("Rotate", "ROTATE"), ctxShow, ctxRestorePosition, ctxValue, ctxGroupEntry,
			ctxLib("Open Footprint"), ctxCopyToLib("Copy Footprint to Library"), ctxProperties,
		}
	case *eagle.Instance:
		return []ctxEntry{
			ctx("Attribute", "ATTRIBUTE"), ctx("Copy", "COPY"), ctx("Pattern", "PATTERN"), ctxDelete,
			ctx("Gateswap", "GATESWAP"), ctx("Invoke", "INVOKE"), ctx("Mirror", "MIRROR"), ctx("Move", "MOVE"),
			ctxName, ctx("Package", "CHANGE PACKAGE"), ctxBreakoutPins, ctx("Replace", "REPLACE"),
			ctx("Rotate", "ROTATE"), ctxShow, ctxRestorePosition, ctx("Technology", "CHANGE TECHNOLOGY"), ctxValue,
			ctxGroupEntry, ctxLib("Open Symbol"), ctxLib("Open Device"),
			ctxCopyToLib("Copy Symbol to Library"), ctxCopyToLib("Copy Device to Library"), ctxProperties,
		}
	case *eagle.Text:
		if h.Owner != nil {
			return nil // an element's text (smashed)
		}
		out := []ctxEntry{ctx("Copy", "COPY"), ctxDelete}
		if brd {
			out = append(out, ctx("Lock", "LOCK"))
		}
		return append(out, ctx("Mirror", "MIRROR"), ctx("Move", "MOVE"), ctx("Rotate", "ROTATE"), ctxShow,
			ctxGroupEntry, ctxProperties)
	case *eagle.Via:
		if _, ok := h.Owner.(*eagle.Signal); ok {
			return []ctxEntry{
				ctx("Copy", "COPY"), ctxDelete, ctx("Lock", "LOCK"), ctx("Move", "MOVE"), ctxName,
				ctx("Ratsnest", "RATSNEST"), ctx("Ripup", "RIPUP"), ctxShow, ctxGroupEntry, ctxProperties,
			}
		}
	case *eagle.Wire:
		switch h.Owner.(type) {
		case *eagle.Signal:
			if o, _ := h.Obj.(*eagle.Wire); o != nil && o.Layer == 19 {
				// An airwire.
				return []ctxEntry{
					ctxConvertToPolygon, ctxDelete, ctxDimension, ctxFanoutSignal, ctxName,
					ctx("Optimize", "OPTIMIZE"), ctx("Ratsnest", "RATSNEST"), ctx("Ripup", "RIPUP"), ctx("Route", "ROUTE"),
					ctxShow, ctxProperties,
				}
			}
			// A routed wire.
			return []ctxEntry{
				ctxConvertToPolygon, ctx("Copy", "COPY"), ctxDelete, ctxDimension, ctxFanoutSignal,
				ctx("Lock", "LOCK"), ctx("Miter", "MITER"), ctx("Move", "MOVE"), ctxName, ctx("Optimize", "OPTIMIZE"),
				ctx("Ratsnest", "RATSNEST"), ctx("Ripup", "RIPUP"), ctxShow, ctx("Split", "SPLIT"), ctxGroupEntry,
				ctxProperties,
			}
		case *eagle.Net:
			return netEntries()
		}
	case *eagle.Label, *eagle.Junction:
		if _, ok := h.Owner.(*eagle.Net); ok {
			return netEntries()
		}
	}
	// The rest (tools/refharness/uisteps/objects2.py): plain objects, holes
	// and busses. Lock is in a board's menus only.
	lock := []ctxEntry{}
	if brd {
		lock = []ctxEntry{ctx("Lock", "LOCK")}
	}
	switch h.Obj.(type) {
	case *eagle.Hole:
		return joinEntries([]ctxEntry{ctx("Copy", "COPY"), ctxDelete}, lock,
			ctx("Move", "MOVE"), ctxShow, ctxGroupEntry, ctxProperties)
	case *eagle.Circle:
		if h.Owner == nil {
			return joinEntries([]ctxEntry{ctx("Copy", "COPY"), ctxDelete, ctxDimension}, lock,
				ctx("Move", "MOVE"), ctxShow, ctxGroupEntry, ctxProperties)
		}
	case *eagle.Frame:
		if h.Owner == nil {
			return joinEntries([]ctxEntry{ctx("Copy", "COPY"), ctxDelete}, lock,
				ctx("Move", "MOVE"), ctxShow, ctxGroupEntry, ctxProperties)
		}
	case *eagle.Rectangle:
		// Picked at its corners and edges, as Eagle's; the schematic's menu
		// is the board's without Lock, as every other plain object's.
		if h.Owner == nil {
			return joinEntries([]ctxEntry{ctx("Copy", "COPY"), ctxDelete}, lock,
				ctx("Mirror", "MIRROR"), ctx("Move", "MOVE"), ctx("Rotate", "ROTATE"), ctxShow, ctxGroupEntry,
				ctxProperties)
		}
	case *eagle.Pad, *eagle.Smd, *eagle.Pin:
		// The library editors': no New Group; Mirror for an
		// smd and a pin, Lock for a pad and an smd.
		if e.Kind != editor.Library {
			break
		}
		out := []ctxEntry{ctx("Copy", "COPY"), ctxDelete}
		if _, pin := h.Obj.(*eagle.Pin); !pin {
			out = append(out, ctx("Lock", "LOCK"))
		}
		if _, pad := h.Obj.(*eagle.Pad); !pad {
			out = append(out, ctx("Mirror", "MIRROR"))
		}
		return append(out, ctx("Move", "MOVE"), ctxName, ctx("Rotate", "ROTATE"), ctxShow, ctxProperties)
	case *eagle.Polygon:
		if h.Owner == nil {
			return joinEntries([]ctxEntry{ctxConvertToWires, ctx("Copy", "COPY"), ctxDelete,
				ctxDimension}, lock, ctx("Miter", "MITER"), ctx("Move", "MOVE"), ctx("Ripup", "RIPUP"),
				ctxShow, ctx("Split", "SPLIT"), ctxGroupEntry, ctxRun("Delete: Polygon", func(d *drawingTab, h editor.Hit) {
					d.input(func() error { return d.ed.DeleteWhole(h.Ref) })
					d.startCommand("DELETE")
				}), ctxProperties)
		}
	case *eagle.Wire:
		switch h.Owner.(type) {
		case nil:
			return joinEntries([]ctxEntry{ctxConvertToPolygon, ctx("Copy", "COPY"), ctxDelete,
				ctxDimension}, lock, ctx("Miter", "MITER"), ctx("Move", "MOVE"), ctxShow,
				ctx("Split", "SPLIT"), ctxGroupEntry, ctxProperties)
		case *eagle.Bus:
			return []ctxEntry{ctxBreakoutBus, ctxConvertToPolygon, ctx("Copy", "COPY"), ctxDelete,
				ctxDimension, ctx("Label", "LABEL"), ctx("Miter", "MITER"), ctx("Move", "MOVE"), ctxName,
				ctxRun("Net", func(d *drawingTab, h editor.Hit) {
					// A net wire from the clicked point.
					d.startCommand(fmt.Sprintf("NET (%gmm %gmm)", d.contextAt.X, d.contextAt.Y))
				}), ctx("Rotate", "ROTATE"), ctxShow, ctx("Split", "SPLIT"), ctxGroupEntry, ctxProperties}
		}
	}
	return nil
}

// joinEntries is a menu with Lock (in a board) between two parts.
func joinEntries(a, lock []ctxEntry, b ...ctxEntry) []ctxEntry {
	return append(append(append([]ctxEntry(nil), a...), lock...), b...)
}

// netEntries: a net's wire, its labels and junctions.
func netEntries() []ctxEntry {
	return []ctxEntry{
		ctxConvertToPolygon, ctx("Copy", "COPY"), ctxDelete, ctxDimension, ctx("Label", "LABEL"),
		ctxRun("Make Bus", func(d *drawingTab, h editor.Hit) {
			// A bus named after the net, drawn next.
			if n, ok := h.Owner.(*eagle.Net); ok {
				d.startCommand("BUS '" + strings.ReplaceAll(n.Name, "'", "''") + "'")
			}
		}), ctx("Miter", "MITER"), ctx("Move", "MOVE"), ctxName, ctxShow, ctx("Split", "SPLIT"),
		ctxGroupEntry, ctxProperties,
	}
}

// contextExec runs a context menu entry on the menu's object: the one
// Next chose rather than the nearest.
func (d *drawingTab) contextExec(text string) {
	h := d.context
	if h == nil || len(d.contextCands) < 2 {
		d.exec(text)
		return
	}
	d.input(func() error { return d.ed.WithPick(h.Ref, func() error { return d.ed.Exec(text) }) })
}

// dimensionOf is the DIMENSION Eagle's Dimension entry starts on an object:
// a wire's two ends (parallel), a circle's diameter from its top to its
// bottom.
func dimensionOf(h editor.Hit) string {
	mm := func(v eagle.Coord) float64 { return v.MM() }
	switch o := h.Obj.(type) {
	case *eagle.Wire:
		return fmt.Sprintf("DIMENSION PARALLEL (%gmm %gmm) (%gmm %gmm)", mm(o.X1), mm(o.Y1), mm(o.X2), mm(o.Y2))
	case *eagle.Polygon:
		// The edge clicked (its two corners in order).
		n := len(o.Vertexes)
		best, bd := -1, 0.0
		for i, v := range o.Vertexes {
			w := o.Vertexes[(i+1)%n]
			if dd := geom.SegmentDist(h.Point, geom.Pt{X: mm(v.X), Y: mm(v.Y)}, geom.Pt{X: mm(w.X), Y: mm(w.Y)}); best < 0 || dd < bd {
				best, bd = i, dd
			}
		}
		if best < 0 {
			return ""
		}
		v, w := o.Vertexes[best], o.Vertexes[(best+1)%n]
		return fmt.Sprintf("DIMENSION PARALLEL (%gmm %gmm) (%gmm %gmm)", mm(v.X), mm(v.Y), mm(w.X), mm(w.Y))
	case *eagle.Circle:
		x, y, r := mm(o.X), mm(o.Y), o.Radius.MM()
		return fmt.Sprintf("DIMENSION DIAMETER (%gmm %gmm) (%gmm %gmm)", x, y+r, x, y-r)
	}
	return ""
}

// drawContextEntries draws a context menu's entries; at is the clicked
// point, as command text.
func (d *drawingTab) drawContextEntries(es []ctxEntry, at string) {
	for _, c := range es {
		if c.sub != nil {
			if beginMenu(c.label) {
				d.drawContextEntries(c.sub, at)
				imgui.EndMenu()
			}
			continue
		}
		if c.run != nil {
			if c.enabled != nil && !c.enabled(d) {
				menuItemV(c.label, "", false, false)
				continue
			}
			if menuItem(c.label) && d.context != nil {
				c.run(d, *d.context)
			}
			continue
		}
		if menuItem(c.label) {
			d.contextExec(";" + c.cmd + " " + at + ";")
		}
	}
}
