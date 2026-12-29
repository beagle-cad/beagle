package editor

import (
	"errors"
	"fmt"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
)

// Assembly variants (VARIANT). The schematic holds the variant list and
// each part's deviations from its default state; a consistent board gets a
// copy of the list and the current variant's populate flags and values on
// its elements (forward annotation). The current variant is part of the
// file (variantdef current="yes"), so Eagle keeps it across save and load.

func init() {
	register("VARIANT", func(e *Editor) Command { return &variantCmd{} })
}

type variantCmd struct{ args []command.Token }

func (c *variantCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.args = append(c.args, t)
	return true, nil
}

func (c *variantCmd) Click(e *Editor, cl Click) error { return nil }

func (c *variantCmd) End(e *Editor) error {
	args := c.args
	c.args = nil
	if len(args) == 0 {
		// Eagle's "Main assembly variants" dialog, in a schematic's main
		// sheets.
		if e.Kind != Schematic {
			return errVariantMain
		}
		if v, ok := e.UI.(VariantUI); ok {
			v.ShowVariants()
		}
		return nil
	}
	return e.variant(args)
}

// errVariantMain is Eagle's message for VARIANT outside a schematic.
var errVariantMain = errors.New("Changing the assembly variant is only possible\nin the corresponding schematic's main sheets!")

// variant runs VARIANT with parameters.
func (e *Editor) variant(args []command.Token) error {
	if e.Kind != Schematic {
		return errVariantMain
	}
	if m := e.curModule(); m != nil {
		return e.moduleVariantCmd(m, args) // the module's own variants
	}
	s := e.File.Drawing.Schematic
	first := args[0]
	if first.Kind == command.Word && (strings.HasPrefix(first.Text, "+") || strings.HasPrefix(first.Text, "-")) {
		op, name := first.Text[:1], first.Text[1:]
		if name == "" && len(args) > 1 {
			name = args[1].Text
		}
		e.Change()
		if op == "+" {
			if s.Variantdefs.Find(name) == nil {
				if s.Variantdefs == nil {
					s.Variantdefs = eagle.NewVariantdefs()
				}
				d := eagle.NewVariantdef()
				d.Name = name
				s.Variantdefs.Variantdefs = append(s.Variantdefs.Variantdefs, d)
			}
			return nil
		}
		return e.deleteVariant(name)
	}
	name := first.Text
	if len(args) == 1 {
		return e.SetAssemblyVariant(name)
	}
	def := s.Variantdefs.Find(name)
	if def == nil {
		return fmt.Errorf("Unknown variant name: '%s'", name)
	}
	return e.variantPart(def, args)
}

// variantPart is VARIANT name part [NO]POPULATE [value [technology]], for
// a variant found (of the main schematic or of the edited module).
func (e *Editor) variantPart(def *eagle.Variantdef, args []command.Token) error {
	p := e.partByName(args[1].Text)
	if p == nil {
		return fmt.Errorf("Unknown part name: '%s'", args[1].Text)
	}
	if len(args) < 3 {
		return fmt.Errorf("Invalid option: ")
	}
	var populate bool
	switch upper(args[2].Text) {
	case "POPULATE":
		populate = true
	case "NOPOPULATE":
	default:
		return fmt.Errorf("Invalid option: %s", args[2].Text)
	}
	if !e.partHasPackage(p) {
		return fmt.Errorf("Part '%s' has no package", p.Name)
	}
	_, ds, dev := e.partDeviceset(p)
	var value, tech *string
	if len(args) > 3 {
		value = &args[3].Text
	}
	if len(args) > 4 {
		tech = &args[4].Text
	}
	if value != nil && *value != "" && !ds.Uservalue {
		return fmt.Errorf("Part '%s' has no user definable value", p.Name)
	}
	if tech != nil && !deviceHasTechnology(dev, *tech) {
		return fmt.Errorf("Unknown technology '%s' in device '%s'", *tech, deviceName(ds.Name, p.Technology, dev.Name))
	}
	e.Change()
	e.setPartVariant(p, def.Name, populate, value, tech)
	return nil
}

func deviceHasTechnology(dev *eagle.Device, tech string) bool {
	if dev == nil || dev.Technologies == nil {
		return tech == ""
	}
	for _, t := range dev.Technologies.Technologies {
		if strings.EqualFold(t.Name, tech) {
			return true
		}
	}
	return false
}

// setPartVariant records a part's state in a variant. A value or
// technology not given keeps what the variant had; an empty value means
// the part's own value (or the device name of the technology). A state
// equal to the part's default is not stored at all.
func (e *Editor) setPartVariant(p *eagle.Part, variant string, populate bool, value, tech *string) {
	_, ds, dev := e.partDeviceset(p)
	idx := -1
	v := eagle.NewVariant()
	v.Name = variant
	for i, x := range p.Variants {
		if strings.EqualFold(x.Name, variant) {
			idx = i
			v = eagle.Clone(x)
		}
	}
	v.Populate = populate
	if tech != nil {
		t := *tech
		if dev != nil && dev.Technologies != nil {
			for _, x := range dev.Technologies.Technologies {
				if strings.EqualFold(x.Name, t) {
					t = x.Name
				}
			}
		}
		v.Technology = eagle.Opt[string]{}
		if t != p.Technology {
			v.Technology = eagle.Some(t)
		}
	}
	if value != nil {
		switch {
		case *value != "":
			v.Value = eagle.Some(*value)
		case p.Value.Set || ds == nil || ds.Uservalue || dev == nil:
			v.Value = p.Value
		default:
			v.Value = eagle.Some(deviceName(ds.Name, v.Technology.Or(p.Technology), dev.Name))
		}
	}
	if v.Value.Set && v.Value.V == e.elementValueIn(p, "") {
		v.Value = eagle.Opt[string]{}
	}
	keep := !v.Populate || v.Value.Set || v.Technology.Set
	switch {
	case idx >= 0 && keep:
		p.Variants[idx] = v
	case idx >= 0:
		p.Variants = append(p.Variants[:idx], p.Variants[idx+1:]...)
	case keep:
		p.Variants = append(p.Variants, v)
	}
}

// deleteVariant removes a variant ("*": all of them) and the parts'
// states in it. Deleting the current variant activates the default.
func (e *Editor) deleteVariant(name string) error {
	s := e.File.Drawing.Schematic
	var drop func(string) bool
	if name == "*" {
		drop = func(string) bool { return true }
	} else {
		d := s.Variantdefs.Find(name)
		if d == nil {
			return fmt.Errorf("Unknown variant name: '%s'", name)
		}
		drop = func(n string) bool { return strings.EqualFold(n, d.Name) }
	}
	if s.Variantdefs != nil {
		var keep []*eagle.Variantdef
		for _, d := range s.Variantdefs.Variantdefs {
			if !drop(d.Name) {
				keep = append(keep, d)
			}
		}
		s.Variantdefs.Variantdefs = keep
	}
	if s.Parts != nil {
		for _, p := range s.Parts.Parts {
			var keep []*eagle.Variant
			for _, v := range p.Variants {
				if !drop(v.Name) {
					keep = append(keep, v)
				}
			}
			p.Variants = keep
		}
	}
	return nil
}

// SetAssemblyVariant makes a variant current ("" selects the default
// variant), as VARIANT name does.
func (e *Editor) SetAssemblyVariant(name string) error {
	se := e.schematicEditor()
	if se == nil {
		return errVariantMain
	}
	s := se.File.Drawing.Schematic
	var cur *eagle.Variantdef
	if name != "" {
		if cur = s.Variantdefs.Find(name); cur == nil {
			return fmt.Errorf("Unknown variant name: '%s'", name)
		}
	}
	se.Change()
	if s.Variantdefs != nil {
		for _, d := range s.Variantdefs.Variantdefs {
			d.Current = d == cur
		}
	}
	setModulesCurrent(s, name)
	return nil
}

// AssemblyVariant returns the current assembly variant ("" for the
// default), taken from the schematic when one is open.
func (e *Editor) AssemblyVariant() string {
	if se := e.schematicEditor(); se != nil {
		return se.File.Drawing.Schematic.Variantdefs.Current()
	}
	if e.File == nil {
		return ""
	}
	return e.File.Drawing.AssemblyVariant()
}

// AssemblyVariants lists the names of the drawing's assembly variants.
func (e *Editor) AssemblyVariants() []string {
	var defs *eagle.Variantdefs
	if se := e.schematicEditor(); se != nil {
		defs = se.File.Drawing.Schematic.Variantdefs
	} else if e.File != nil && e.File.Drawing.Board != nil {
		defs = e.File.Drawing.Board.Variantdefs
	}
	var out []string
	if defs != nil {
		for _, d := range defs.Variantdefs {
			out = append(out, d.Name)
		}
	}
	return out
}

// requireDefaultVariant returns Eagle's error for commands that only work
// while no assembly variant is active (ADD, VALUE, ...).
func (e *Editor) requireDefaultVariant(cmd string) error {
	if e.Kind == Library || e.AssemblyVariant() == "" {
		return nil
	}
	return fmt.Errorf("The %s command can only be used in the default assembly variant!", cmd)
}

// elementValueIn is the value of a part's element in an assembly variant.
func (e *Editor) elementValueIn(p *eagle.Part, variant string) string {
	st := p.State(variant)
	if st.Value.Set {
		return st.Value.V
	}
	_, ds, dev := e.partDeviceset(p)
	if ds == nil || ds.Uservalue || dev == nil {
		return ""
	}
	return deviceName(ds.Name, st.Technology, dev.Name)
}

// syncVariants forward-annotates the assembly variants to the board: its
// copy of the variant list and its elements' populate flags. It reports
// whether the board changed.
func (e *Editor) syncVariants(b *eagle.Board) bool {
	s := e.File.Drawing.Schematic
	changed := false
	if variantdefsKey(s.Variantdefs) != variantdefsKey(b.Variantdefs) {
		if s.Variantdefs == nil {
			b.Variantdefs = nil
		} else {
			b.Variantdefs = eagle.Clone(s.Variantdefs)
		}
		changed = true
	}
	cur := s.Variantdefs.Current()
	if b.Elements != nil {
		for _, el := range b.Elements.Elements {
			p := e.partByName(el.Name)
			if p == nil {
				continue
			}
			if pop := p.State(cur).Populate; pop != el.Populate {
				el.Populate = pop
				changed = true
			}
		}
	}
	return changed
}

func variantdefsKey(v *eagle.Variantdefs) string {
	if v == nil {
		return "-"
	}
	var b strings.Builder
	for _, d := range v.Variantdefs {
		fmt.Fprintf(&b, "%s\x00%v\x00", d.Name, d.Current)
	}
	return b.String()
}

// dropVariants removes the assembly variants of copied parts: COPY does
// not copy them.
func (cd *clipData) dropVariants() {
	if cd == nil {
		return
	}
	for _, p := range cd.parts {
		p.Variants = nil
	}
	for _, el := range cd.elements {
		el.Variants = nil
	}
}

// errPopulatePaired is Eagle's message for CHANGE POPULATE where the
// schematic controls the variants.
var errPopulatePaired = errors.New("This operation is only possible in a board without active f/b annotation!\n\nThe VARIANT command has to be used in the schematic instead.")

// setPopulate is CHANGE POPULATE: only for elements of a board without a
// schematic.
func (e *Editor) setPopulate(obj any, on bool) bool {
	el, ok := obj.(*eagle.Element)
	if !ok || e.Kind != Board || e.schematicEditor() != nil {
		return false
	}
	el.Populate = on
	return true
}
