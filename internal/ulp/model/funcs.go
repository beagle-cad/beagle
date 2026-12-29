package model

import (
	"errors"
	"fmt"

	"beagle/internal/layers"
	"beagle/internal/ulp"
)

// The object functions (ingroup, setgroup, clrgroup, setvariant, variant)
// and palette().

func init() {
	ulp.Register("ingroup", ingroup)
	ulp.Register("setgroup", groupFunc(true))
	ulp.Register("clrgroup", groupFunc(false))
	ulp.Register("setvariant", setvariant)
	ulp.Register("variant", func(c *ulp.CallCtx) (ulp.Value, error) {
		h, _ := c.In.Host.(*Host)
		if h == nil {
			return sval(""), nil
		}
		return sval(h.currentVariant()), nil
	})
	ulp.Register("palette", palette)
}

// groupFunc is setgroup(object[, flags]) and clrgroup(object): the object
// and, for one containing others (a board, a net, an element...), what it
// contains join or leave the group. Wire end flags count as the whole
// wire. Libraries and schematics as a whole are not grouped (Eagle).
func groupFunc(on bool) ulp.Builtin {
	name := map[bool]string{true: "setgroup", false: "clrgroup"}[on]
	return func(c *ulp.CallCtx) (ulp.Value, error) {
		v, err := c.Arg(0)
		if err != nil {
			return ulp.Value{}, err
		}
		if v.K != ulp.KObject {
			return ulp.Value{}, fmt.Errorf("%s needs an object", name)
		}
		h, _ := c.In.Host.(*Host)
		if h == nil || h.SetGroup == nil {
			return ulp.Value{}, fmt.Errorf("%s: no group here", name)
		}
		o, _ := v.O.(*object)
		if o == nil || o.typ == "UL_LIBRARY" || o.typ == "UL_SCHEMATIC" {
			return ulp.Value{}, nil
		}
		if o.ref != nil {
			h.SetGroup(o.ref, on)
		}
		if o.sub != nil {
			for _, s := range o.sub() {
				h.SetGroup(s, on)
			}
		}
		return ulp.Value{}, nil
	}
}

// ingroup tells whether an object is in the editor's group: objects by
// themselves (a wire with both ends: 3), higher ranking ones when any
// object they contain is.
func ingroup(c *ulp.CallCtx) (ulp.Value, error) {
	v, err := c.Arg(0)
	if err != nil {
		return ulp.Value{}, err
	}
	if v.K != ulp.KObject {
		return ulp.Value{}, errors.New("ingroup needs an object")
	}
	h, _ := c.In.Host.(*Host)
	o, _ := v.O.(*object)
	if h == nil || h.InGroup == nil || o == nil {
		return ival(0), nil
	}
	if o.ref != nil && h.InGroup(o.ref) {
		if o.typ == "UL_WIRE" {
			return ival(3), nil
		}
		return ival(1), nil
	}
	if o.sub != nil {
		for _, s := range o.sub() {
			if h.InGroup(s) {
				return ival(1), nil
			}
		}
	}
	return ival(0), nil
}

// setvariant makes an assembly variant of the drawing current for the
// rest of the ULP.
func setvariant(c *ulp.CallCtx) (ulp.Value, error) {
	v, err := c.Arg(0)
	if err != nil {
		return ulp.Value{}, err
	}
	h, _ := c.In.Host.(*Host)
	if h == nil {
		return ival(0), nil
	}
	name := v.AsString()
	if name != "" {
		d := h.variantdefs().Find(name)
		if d == nil {
			return ival(0), nil
		}
		name = d.Name
	}
	h.variant, h.variantSet = name, true
	return ival(1), nil
}

var paletteNames = []string{"black", "white", "colored"}

// palette returns a palette color as ARGB, or with index -1 the type of
// the editor's palette.
func palette(c *ulp.CallCtx) (ulp.Value, error) {
	iv, err := c.Arg(0)
	if err != nil {
		return ulp.Value{}, err
	}
	h, _ := c.In.Host.(*Host)
	typ := 0
	if h != nil {
		typ = h.paletteType()
	}
	if c.N() > 1 {
		tv, err := c.Arg(1)
		if err != nil {
			return ulp.Value{}, err
		}
		if t := int(tv.AsInt()); t != -1 {
			if t < 0 || t >= len(paletteNames) {
				return ulp.Value{}, fmt.Errorf("palette type %d out of range", t)
			}
			typ = t
		}
	}
	i := int(iv.AsInt())
	if i == -1 {
		return ival(typ), nil
	}
	if i < 0 || i >= 64 {
		return ulp.Value{}, fmt.Errorf("palette index %d out of range", i)
	}
	col := layers.ScreenPalette(paletteNames[typ]).Color(i)
	argb := int64(col.A)<<24 | int64(col.R)<<16 | int64(col.G)<<8 | int64(col.B)
	return ulp.Int(argb), nil
}

func (h *Host) paletteType() int {
	switch h.Background {
	case "black":
		return 0
	case "white":
		return 1
	case "colored":
		return 2
	}
	if h.Kind == "board" {
		return 0
	}
	return 1
}
