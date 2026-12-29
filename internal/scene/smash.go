package scene

import (
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
)

// SmashTexts creates positioned attributes from the placeholder texts
// (>NAME, >VALUE, >ATTR) of a symbol or package placed with t: what SMASH
// does to an instance or element.
func SmashTexts(items []eagle.Elem, t geom.Xform) []*eagle.Attribute {
	var out []*eagle.Attribute
	for _, it := range items {
		tx, ok := it.(*eagle.Text)
		if !ok || !strings.HasPrefix(tx.Text, ">") {
			continue
		}
		a := eagle.NewAttribute()
		a.Name = strings.ToUpper(strings.TrimSpace(tx.Text[1:]))
		p := t.Apply(geom.Pt{X: tx.X.MM(), Y: tx.Y.MM()})
		a.X, a.Y = eagle.Some(eagle.FromMM(p.X)), eagle.Some(eagle.FromMM(p.Y))
		a.Size = eagle.Some(tx.Size)
		// A mirrored part's texts are on the other side's layers (Eagle
		// stores bNames 26 for a mirrored part's NAME).
		l := tx.Layer
		if t.Mirrored() {
			l = mirrorLayer(l)
		}
		a.Layer = eagle.Some(l)
		if tx.Font != "proportional" {
			a.Font = eagle.Some(tx.Font)
		}
		if tx.Ratio != 8 {
			a.Ratio = eagle.Some(tx.Ratio)
		}
		a.Rot = XformRot(t, tx.Rot)
		a.Align = tx.Align
		out = append(out, a)
	}
	return out
}

// XformRot returns an object's orientation after the transformation t.
func XformRot(t geom.Xform, r eagle.Rotation) eagle.Rotation {
	// Orientations are M^m R(theta); applying M^f R(phi) gives
	// M^(f xor m) R(theta + phi) for unmirrored objects and
	// R(theta - phi) for mirrored ones.
	f, phi := t.Orientation()
	if r.Mirror {
		r.Angle = geom.NormDeg(r.Angle - phi)
	} else {
		r.Angle = geom.NormDeg(r.Angle + phi)
	}
	r.Mirror = r.Mirror != f
	return r
}
