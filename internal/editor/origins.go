package editor

import (
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// OriginMark is the small cross Eagle draws at the origin of a part (the
// point by which it is picked and moved) and of texts that can be moved
// on their own (plain texts and smashed names and values).
type OriginMark struct {
	At    geom.Pt
	Layer int
}

// OriginSize is the width of an origin cross in mm (Eagle: 0.04 inch; it
// scales with the zoom).
const OriginSize = 1.016

// OriginMarks returns the origin crosses of the edited context on visible
// layers. Board elements show theirs on tOrigins or bOrigins.
func (e *Editor) OriginMarks() []OriginMark {
	var out []OriginMark
	add := func(p geom.Pt, layer int) {
		if l := e.layerByNumber(layer); l != nil && !l.Visible {
			return
		}
		out = append(out, OriginMark{At: p, Layer: layer})
	}
	e.eachObject(func(r Ref) {
		switch o := r.Obj.(type) {
		case *eagle.Instance:
			add(pt(o.X, o.Y), 94)
		case *eagle.Element:
			l := 23
			if o.Rot.Mirror {
				l = 24
			}
			add(pt(o.X, o.Y), l)
		case *eagle.Text:
			add(pt(o.X, o.Y), o.Layer)
		case *eagle.Attribute:
			if o.X.Set && o.Display != "off" {
				add(pt(o.X.V, o.Y.Or(0)), o.Layer.Or(0))
			}
		}
	})
	return out
}
