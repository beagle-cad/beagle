package eagle

import "strings"

// Assembly variants: a drawing lists its variants in <variantdefs>, one of
// which may be current; each part stores how it differs from its default
// state in a variant (not populated, another value or technology). A board
// that is consistent with a schematic carries a copy of the variant list
// and the current variant's populate flags and values on its elements.

// Current returns the name of the current assembly variant ("" when the
// default assembly variant is active).
func (v *Variantdefs) Current() string {
	if v == nil {
		return ""
	}
	for _, d := range v.Variantdefs {
		if d.Current {
			return d.Name
		}
	}
	return ""
}

// Find returns the variant definition with the given name (compared
// ignoring case, as Eagle does).
func (v *Variantdefs) Find(name string) *Variantdef {
	if v == nil {
		return nil
	}
	for _, d := range v.Variantdefs {
		if strings.EqualFold(d.Name, name) {
			return d
		}
	}
	return nil
}

// AssemblyVariant returns the current assembly variant of a schematic or
// board drawing.
func (d *Drawing) AssemblyVariant() string {
	switch {
	case d == nil:
		return ""
	case d.Schematic != nil:
		return d.Schematic.Variantdefs.Current()
	case d.Board != nil:
		return d.Board.Variantdefs.Current()
	}
	return ""
}

// FindVariant returns the variant of the given name in a part's or
// element's variant list (nil if the part has none, meaning it is in its
// default state in that variant).
func FindVariant(vs []*Variant, name string) *Variant {
	if name == "" {
		return nil
	}
	for _, v := range vs {
		if strings.EqualFold(v.Name, name) {
			return v
		}
	}
	return nil
}

// PartState is a part as it appears in an assembly variant.
type PartState struct {
	Populate   bool
	Value      Opt[string] // set when the variant gives the part a value
	Technology string
}

// State returns how a part appears in the named assembly variant ("" is
// the default variant).
//
// A variant without a name (which Eagle never writes) is the part's base
// state in every variant: flattened hierarchical schematics use it for
// the parts of module instances that select an assembly variant of
// their module (see package hier).
func (p *Part) State(variant string) PartState {
	st := PartState{Populate: true, Value: p.Value, Technology: p.Technology}
	for _, v := range p.Variants {
		if v.Name == "" {
			st.Populate = v.Populate
		}
	}
	if v := FindVariant(p.Variants, variant); v != nil {
		st.Populate = v.Populate
		if v.Value.Set {
			st.Value = v.Value
		}
		if v.Technology.Set {
			st.Technology = v.Technology.V
		}
	}
	return st
}
