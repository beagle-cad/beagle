// Package model exposes Beagle's drawings to User Language Programs as
// Eagle's object types (UL_BOARD, UL_ELEMENT, UL_WIRE...), with their data
// members, loop members and constants.
package model

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/ulp"
)

// object is the implementation shared by all object types: the type name,
// the Eagle object it stands for (for ingroup) and its members.
type object struct {
	typ string
	ref any // the eagle object (ingroup)
	// mem returns a data member; ok is false for an unknown name.
	mem func(name string) (ulp.Value, bool)
	// loop runs a loop member; ok is false for an unknown name.
	loop func(name string, args []ulp.Value, f func(ulp.Object) bool) bool
	// sub lists the contained objects of a higher ranking object (a net, a
	// signal, a sheet) for ingroup.
	sub func() []any
}

func (o *object) Type() string { return o.typ }

func (o *object) Member(name string) (ulp.Value, bool) {
	if o.mem == nil {
		return ulp.Value{}, false
	}
	return o.mem(name)
}

func (o *object) Loop(name string, f func(ulp.Object) bool) bool {
	return o.LoopArgs(name, nil, f)
}

// LoopArgs runs a loop member with the extra arguments of its call
// ("D.attributes(A, "TECH")", "P.contours(W, 1)").
func (o *object) LoopArgs(name string, args []ulp.Value, f func(ulp.Object) bool) bool {
	if o.loop == nil {
		return false
	}
	return o.loop(name, args, f)
}

// object implements loop members with arguments.
var _ ulp.ArgLooper = (*object)(nil)

// invalid is an unset object of a type ("if (W.arc)" is false).
func invalid(typ string) ulp.Value { return ulp.Value{K: ulp.KObject, T: typ} }

// objv returns an object value, or an invalid one of the type for nil.
func objv(o *object, typ string) ulp.Value {
	if o == nil {
		return invalid(typ)
	}
	return ulp.Obj(o)
}

// Value helpers.
func ival(i int) ulp.Value         { return ulp.Int(int64(i)) }
func cval(c eagle.Coord) ulp.Value { return ulp.Int(int64(c)) }
func rval(r float64) ulp.Value     { return ulp.Real(r) }
func sval(s string) ulp.Value      { return ulp.Str(s) }
func bval(b bool) ulp.Value        { return ulp.Bool(b) }

// indexer is the object behind an indexed member ("E.attribute["NAME"]").
type indexer struct {
	typ string
	f   func(key ulp.Value) (ulp.Value, error)
}

func (x *indexer) Type() string                            { return x.typ }
func (x *indexer) Member(string) (ulp.Value, bool)         { return ulp.Value{}, false }
func (x *indexer) Loop(string, func(ulp.Object) bool) bool { return false }

// Index returns the member's value for a key.
func (x *indexer) Index(key ulp.Value) (ulp.Value, error) { return x.f(key) }

// indexed is a member that is a value by itself and takes an optional
// index ("P.diameter[LAYER_TOP]", "E.smashed", "E.smashed["VALUE"]"): the
// value carries the indexer in O, where the interpreter looks for it
// whatever the value's kind.
func indexed(v ulp.Value, typ string, f func(key ulp.Value) (ulp.Value, error)) ulp.Value {
	v.O = &indexer{typ: typ, f: f}
	return v
}

// strIndex is an indexed member returning strings by name.
func strIndex(typ string, f func(name string) string) ulp.Value {
	return ulp.Obj(&indexer{typ: typ, f: func(k ulp.Value) (ulp.Value, error) {
		return sval(f(k.AsString())), nil
	}})
}

// layerIndex is an int member indexed by a layer number.
func layerIndex(def int64, f func(layer int) int64) ulp.Value {
	return indexed(ulp.Int(def), "int[layer]", func(k ulp.Value) (ulp.Value, error) {
		if !isNum(k) {
			return ulp.Value{}, fmt.Errorf("a layer index must be a number")
		}
		return ulp.Int(f(int(k.AsInt()))), nil
	})
}

func isNum(v ulp.Value) bool { return v.K == ulp.KInt || v.K == ulp.KChar || v.K == ulp.KReal }

// each runs f over objects made by mk, stopping when f returns false.
func each[T any](items []T, mk func(T) *object, f func(ulp.Object) bool) {
	for _, it := range items {
		o := mk(it)
		if o == nil {
			continue
		}
		if !f(o) {
			return
		}
	}
}

// sortedBy returns items sorted alpha-numerically by name, as Eagle's loop
// members deliver named objects.
func sortedBy[T any](items []T, name func(T) string) []T {
	out := append([]T(nil), items...)
	sort.SliceStable(out, func(i, j int) bool { return natLess(name(out[i]), name(out[j])) })
	return out
}

// natLess compares names alpha-numerically: runs of digits by their value
// ("R2" before "R10"), other characters by their codes.
func natLess(a, b string) bool {
	lz := 0 // the first difference in leading zeros
	for a != "" && b != "" {
		da, db := digitRun(a), digitRun(b)
		if da != "" && db != "" {
			x, y := strings.TrimLeft(da, "0"), strings.TrimLeft(db, "0")
			if len(x) != len(y) {
				return len(x) < len(y)
			}
			if x != y {
				return x < y
			}
			// Equal numbers ("08" and "8"): the rest decides (Eagle lists
			// DIL08 before DIL8A), the leading zeros only at the end.
			if lz == 0 {
				lz = len(da) - len(db)
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return lz < 0
}

func digitRun(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// --- placement ------------------------------------------------------------

// xf is the placement of an object inside an element, instance or gate
// (identity in a library or for plain objects). It works in internal
// units.
type xf struct{ t geom.Xform }

var ident = xf{geom.Identity}

func placeOf(x, y eagle.Coord, r eagle.Rotation) xf {
	return xf{geom.Placement(float64(x), float64(y), r.Mirror, r.Angle)}
}

func translate(x, y eagle.Coord) xf { return xf{geom.Translate(float64(x), float64(y))} }

// pt transforms a point, rounding to internal units.
func (x xf) pt(px, py eagle.Coord) (eagle.Coord, eagle.Coord) {
	p := x.t.Apply(geom.Pt{X: float64(px), Y: float64(py)})
	return eagle.Coord(math.Round(p.X)), eagle.Coord(math.Round(p.Y))
}

func (x xf) mirrored() bool { return x.t.Mirrored() }

// rot returns an object's orientation after the placement.
func (x xf) rot(r eagle.Rotation) eagle.Rotation {
	f, phi := x.t.Orientation()
	if r.Mirror {
		r.Angle = geom.NormDeg(r.Angle - phi)
	} else {
		r.Angle = geom.NormDeg(r.Angle + phi)
	}
	r.Mirror = r.Mirror != f
	return r
}

// contactAngle is a pad's or SMD's angle as UL_PAD and UL_SMD give it: in
// a mirrored element 180 less the sum of its own angle and the element's
// (as Eagle's hyperlynx and siwave ULPs write it: 0 for the pads of an
// MR180 element, 180 for the SMDs of an MR0 one).
func (x xf) contactAngle(r eagle.Rotation) float64 {
	f, phi := x.t.Orientation()
	if f && !r.Mirror {
		return geom.NormDeg(180 - (r.Angle + phi))
	}
	return x.rot(r).Angle
}

// layer maps a layer to the other side when the placement mirrors (an
// element on the bottom side).
func (x xf) layer(l int) int {
	if !x.mirrored() {
		return l
	}
	return mirrorLayer(l)
}

func mirrorLayer(l int) int {
	switch {
	case l >= 1 && l <= 16:
		return 17 - l
	case l >= 21 && l <= 42:
		if l%2 == 1 {
			return l + 1
		}
		return l - 1
	case l == 51:
		return 52
	case l == 52:
		return 51
	}
	return l
}

// angle maps an angle into [0, 360).
func angle(a float64) float64 {
	a = geom.NormDeg(a)
	if a > 359.999999 {
		a = 0
	}
	return math.Round(a*1e6) / 1e6
}

// headline is the first line of a description without HTML tags.
func headline(d *eagle.Description) string {
	if d == nil {
		return ""
	}
	return headlineOf(d.Text)
}

func headlineOf(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>' && in:
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	for _, l := range strings.Split(html.UnescapeString(b.String()), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

func descText(d *eagle.Description) string {
	if d == nil {
		return ""
	}
	return d.Text
}

// libVersion is a managed library's version, -1 for others.
func libVersion(v eagle.Opt[int]) int {
	if v.Set {
		return v.V
	}
	return -1
}
