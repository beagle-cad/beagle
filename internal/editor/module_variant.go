package editor

import (
	"fmt"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/hier"
)

// Assembly variants of modules: each module has its own variant list
// (VARIANT +name, -name and name part ... while the module is edited), and
// each module instance selects one of them ('variant@module' in MODULE;
// the moduleinst's modulevariant), or the module's default. The main
// schematic's variants don't reach into modules: an instance's parts are
// as its selected variant has them, whatever variant is current (see
// package hier). Making a main variant current also marks the modules'
// variants of the same name current, which is how a module being edited
// shows its parts.

// moduleVariant resolves MODULE's 'variant@module' form: the module and
// the variant's name. It returns a nil module when the name is no such
// form (or names no module), and an error for a variant the module
// doesn't have.
func moduleVariant(s *eagle.Schematic, spec string) (*eagle.Module, string, error) {
	v, name, ok := strings.Cut(spec, "@")
	if !ok {
		return nil, "", nil
	}
	m := hier.FindModule(s, name)
	if m == nil {
		return nil, "", nil // a new module named "v@name"
	}
	d := m.Variantdefs.Find(v)
	if d == nil {
		return nil, "", fmt.Errorf("There is no assembly variant '%s' in module '%s'.", v, m.Name)
	}
	return m, d.Name, nil
}

// setModulesCurrent marks the variants named name current in every
// module (and no others; "" clears them).
func setModulesCurrent(s *eagle.Schematic, name string) {
	if s == nil || s.Modules == nil {
		return
	}
	for _, m := range s.Modules.Modules {
		if m.Variantdefs == nil {
			continue
		}
		for _, d := range m.Variantdefs.Variantdefs {
			d.Current = name != "" && strings.EqualFold(d.Name, name)
		}
	}
}

// moduleVariantCmd is VARIANT while a module is edited: it manages the
// module's variants. Selecting a variant does nothing there (only the
// main schematic switches variants).
func (e *Editor) moduleVariantCmd(m *eagle.Module, args []command.Token) error {
	first := args[0]
	if first.Kind == command.Word && (strings.HasPrefix(first.Text, "+") || strings.HasPrefix(first.Text, "-")) {
		op, name := first.Text[:1], first.Text[1:]
		if name == "" && len(args) > 1 {
			name = args[1].Text
		}
		if op == "+" {
			if m.Variantdefs.Find(name) == nil {
				e.Change()
				if m.Variantdefs == nil {
					m.Variantdefs = eagle.NewVariantdefs()
				}
				d := eagle.NewVariantdef()
				d.Name = name
				// It is current if the main schematic's current variant
				// has its name.
				d.Current = name != "" && strings.EqualFold(name, e.File.Drawing.Schematic.Variantdefs.Current())
				m.Variantdefs.Variantdefs = append(m.Variantdefs.Variantdefs, d)
			}
			return nil
		}
		return e.deleteModuleVariant(m, name)
	}
	if len(args) == 1 {
		return nil
	}
	def := m.Variantdefs.Find(first.Text)
	if def == nil {
		return fmt.Errorf("Unknown variant name: '%s'", first.Text)
	}
	return e.variantPart(def, args)
}

// deleteModuleVariant removes a module's variant ("*": all of them), the
// states of the module's parts in it and its selection by instances.
func (e *Editor) deleteModuleVariant(m *eagle.Module, name string) error {
	var drop func(string) bool
	if name == "*" {
		drop = func(string) bool { return true }
	} else {
		d := m.Variantdefs.Find(name)
		if d == nil {
			return fmt.Errorf("Unknown variant name: '%s'", name)
		}
		drop = func(n string) bool { return strings.EqualFold(n, d.Name) }
	}
	e.Change()
	if m.Variantdefs != nil {
		var keep []*eagle.Variantdef
		for _, d := range m.Variantdefs.Variantdefs {
			if !drop(d.Name) {
				keep = append(keep, d)
			}
		}
		m.Variantdefs.Variantdefs = keep
	}
	// The module's parts are the edited ones.
	if s := e.File.Drawing.Schematic; s.Parts != nil {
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
	e.eachModuleinst(func(mi *eagle.Moduleinst) {
		if strings.EqualFold(mi.Module, m.Name) && mi.Modulevariant != "" && drop(mi.Modulevariant) {
			mi.Modulevariant = ""
		}
	})
	return nil
}

// eachModuleinst calls f for every module instance of the schematic (main
// sheets and module sheets).
func (e *Editor) eachModuleinst(f func(*eagle.Moduleinst)) {
	defer e.mainFile()()
	s := e.File.Drawing.Schematic
	visit := func(sheets *eagle.Sheets) {
		if sheets == nil {
			return
		}
		for _, sh := range sheets.Sheets {
			if sh.Moduleinsts == nil {
				continue
			}
			for _, mi := range sh.Moduleinsts.Moduleinsts {
				f(mi)
			}
		}
	}
	visit(s.Sheets)
	if s.Modules != nil {
		for _, m := range s.Modules.Modules {
			visit(m.Sheets)
		}
	}
}
