package model

import (
	"beagle/internal/eagle"
	"beagle/internal/ulp"
)

// ErrorInfo is a DRC or ERC message as UL_ERROR shows it (the host fills
// them from the editor's last check).
type ErrorInfo struct {
	Type, State, Code int // ERROR_TYPE_..., ERROR_STATE_..., Eagle's error code
	Description       string
	Layer             int         // DRC
	X, Y              eagle.Coord // the center
	Signature         string
	Contour           [][2]eagle.Coord // DRC: the error polygon's corners
	Sheet             int              // ERC: 1-based
	Module            string           // ERC
	S                 [6]string        // ERC: s1..s6
}

// errorsLoop is B.errors() / S.errors(): the host's messages of the
// drawing's kind.
func errorsLoop(w *world, f func(ulp.Object) bool) {
	list := w.h.BoardErrors
	if w.kind == "schematic" {
		list = w.h.SchematicErrors
	}
	for i := range list {
		if !f(newError(w, &list[i])) {
			return
		}
	}
}

// checked is B.checked / S.checked: whether the check ran.
func (w *world) checked() bool {
	if w.kind == "schematic" {
		return w.h.SchematicChecked
	}
	return w.h.BoardChecked
}

func newError(w *world, ei *ErrorInfo) *object {
	o := &object{typ: "UL_ERROR", ref: ei}
	var box bbox
	for _, p := range ei.Contour {
		box.add(p[0], p[1])
	}
	if !box.set {
		box.add(ei.X, ei.Y)
	}
	o.mem = func(n string) (ulp.Value, bool) {
		switch n {
		case "area":
			return ulp.Obj(newArea(box)), true
		case "area2":
			return invalid("UL_AREA"), true
		case "code":
			return ival(ei.Code), true
		case "description":
			return sval(ei.Description), true
		case "layer":
			return ival(ei.Layer), true
		case "modulename":
			return sval(ei.Module), true
		case "s1", "s2", "s3", "s4", "s5", "s6":
			return sval(ei.S[n[1]-'1']), true
		case "sheet":
			return ival(ei.Sheet), true
		case "signature":
			return sval(ei.Signature), true
		case "state":
			return ival(ei.State), true
		case "type":
			return ival(ei.Type), true
		case "x":
			return cval(ei.X), true
		case "y":
			return cval(ei.Y), true
		}
		return ulp.Value{}, false
	}
	o.loop = func(n string, _ []ulp.Value, f func(ulp.Object) bool) bool {
		if n != "contours" {
			return false
		}
		c := ei.Contour
		for i := range c {
			j := (i + 1) % len(c)
			wi := &eagle.Wire{X1: c[i][0], Y1: c[i][1], X2: c[j][0], Y2: c[j][1], Layer: ei.Layer}
			if !f(newWire(w, wi, ident)) {
				break
			}
		}
		return true
	}
	return o
}
