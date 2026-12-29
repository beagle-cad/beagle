// Package upgrade brings drawings written by older Eagle versions to the
// form Eagle 9.6.1 gives them when it loads them, so that saving them
// writes what Eagle would write.
//
// Libraries are upgraded completely (all corpus libraries match Eagle's
// re-saves). Schematics and boards get the same treatment plus Eagle's
// design rule list and preview colors, and their instances and elements are
// smashed.
package upgrade

import (
	"reflect"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/autoroute"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
	"beagle/internal/scene"
)

// Version is the Eagle version Beagle writes.
const Version = "9.6.1"

// Upgrade updates a drawing read from a file of an older version. It
// reports whether anything changed.
func Upgrade(f *eagle.File) bool {
	e := f.Eagle
	if e == nil || e.Version == Version || e.Drawing == nil {
		return false
	}
	old := e.Version
	e.Version = Version
	settings(e.Drawing, old)
	// Text read by Eagle has XML's line ends.
	visitStrings(reflect.ValueOf(e))
	for _, c := range []*eagle.Compatibility{e.Compatibility, e.Compatibility2} {
		dedupeNotes(c)
	}
	visit(reflect.ValueOf(e.Drawing), func(o any) {
		// Only arcs have a cap.
		if w, ok := o.(*eagle.Wire); ok && w.Curve == 0 {
			w.Cap = "round"
		}
		// SPICE pin maps are kept sorted by gate and pin.
		if m, ok := o.(*eagle.Pinmapping); ok {
			sort.SliceStable(m.Pinmaps, func(i, j int) bool {
				a, b := m.Pinmaps[i], m.Pinmaps[j]
				if a.Gate != b.Gate {
					return a.Gate < b.Gate
				}
				return a.Pin < b.Pin
			})
		}
		// Technology attributes are kept sorted by name.
		if t, ok := o.(*eagle.Technology); ok {
			sort.SliceStable(t.Attributes, func(i, j int) bool { return t.Attributes[i].Name < t.Attributes[j].Name })
		}
	})
	if l := e.Drawing.Library; l != nil {
		libraryUrns(l)
		packageInstances(l)
		if l.Packages3d != nil && len(l.Packages3d.Package3ds) == 0 {
			l.Packages3d = nil
		}
	}
	smashAll(e.Drawing)
	layerStates(e.Drawing)
	notesFor(e)
	if b := e.Drawing.Board; b != nil {
		if b.Designrules != nil {
			if b.Designrules.Name == "" {
				b.Designrules.Name = "default"
			}
			canonicalRules(b.Designrules)
		}
		completeAutorouter(b)
		if b.Mfgpreviewcolors == nil {
			b.Mfgpreviewcolors = defaultPreviewColors()
		}
	}
	return true
}

// before reports whether version v is older than major.minor.
func before(v string, major, minor int) bool {
	parts := strings.SplitN(v, ".", 3)
	ma, _ := strconv.Atoi(parts[0])
	mi := 0
	if len(parts) > 1 {
		mi, _ = strconv.Atoi(parts[1])
	}
	return ma < major || (ma == major && mi < minor)
}

// settings: files before 8.2 get keepoldvectorfont (after the
// alwaysvectorfont setting), and "always vector font" is turned off.
func settings(d *eagle.Drawing, old string) {
	if d.Settings == nil {
		d.Settings = eagle.NewSettings()
	}
	ss := d.Settings.Settings
	at, keep := -1, false
	for i, s := range ss {
		if s.Alwaysvectorfont.Set {
			s.Alwaysvectorfont = eagle.Some(false)
			at = i
		}
		keep = keep || s.Keepoldvectorfont.Set
	}
	if keep || !before(old, 8, 2) {
		return
	}
	k := eagle.NewSetting()
	k.Keepoldvectorfont = eagle.Some(true)
	ss = append(ss[:at+1], append([]*eagle.Setting{k}, ss[at+1:]...)...)
	d.Settings.Settings = ss
}

// canonicalRules gives design rules exactly Eagle's parameters in its
// order (defaults for missing ones; unknown ones are dropped).
func canonicalRules(d *eagle.Designrules) {
	have := map[string]*eagle.Param{}
	for _, p := range d.Params {
		have[p.Name] = p
	}
	var out []*eagle.Param
	for _, n := range rules.Order {
		if p, ok := have[n]; ok {
			out = append(out, p)
			continue
		}
		out = append(out, &eagle.Param{Name: n, Value: string(rules.Defaults[n])})
	}
	d.Params = out
}

func defaultPreviewColors() *eagle.Mfgpreviewcolors {
	m := eagle.NewMfgpreviewcolors()
	for _, c := range [][2]string{
		{"soldermaskcolor", "0xC8008000"},
		{"silkscreencolor", "0xFFFEFEFE"},
		{"backgroundcolor", "0xFF282828"},
		{"coppercolor", "0xFFFFBF00"},
		{"substratecolor", "0xFF786E46"},
	} {
		p := eagle.NewMfgpreviewcolor()
		p.Name, p.Color = c[0], c[1]
		m.Mfgpreviewcolors = append(m.Mfgpreviewcolors, p)
	}
	return m
}

// libraryUrns: a library file keeps its packages' urns but drops those of
// symbols and device sets.
func libraryUrns(l *eagle.Library) {
	if l.Symbols != nil {
		for _, s := range l.Symbols.Symbols {
			s.Urn = ""
		}
	}
	if l.Devicesets != nil {
		for _, d := range l.Devicesets.Devicesets {
			d.Urn = ""
		}
	}
}

// visit calls f for every element struct (pointer) reachable from v.
func visit(v reflect.Value, f func(any)) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		if v.Elem().Kind() == reflect.Struct {
			f(v.Interface())
		}
		visit(v.Elem(), f)
	case reflect.Interface:
		if !v.IsNil() {
			visit(v.Elem(), f)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				visit(v.Field(i), f)
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			visit(v.Index(i), f)
		}
	}
}

// visitStrings turns CR LF into LF in every string reachable from v (the
// reader keeps raw carriage returns; Eagle keeps only those written as
// character references).
func visitStrings(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			visitStrings(v.Elem())
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				visitStrings(v.Field(i))
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			visitStrings(v.Index(i))
		}
	case reflect.String:
		if s := v.String(); strings.Contains(s, "\r") && v.CanSet() {
			v.SetString(strings.ReplaceAll(s, "\r\n", "\n"))
		}
	}
}

// packageInstances lists, for 3D packages without the list, the packages
// whose devices use them.
func packageInstances(l *eagle.Library) {
	if l.Packages3d == nil || l.Devicesets == nil {
		return
	}
	uses := map[string][]string{}
	for _, ds := range l.Devicesets.Devicesets {
		if ds.Devices == nil {
			continue
		}
		for _, d := range ds.Devices.Devices {
			if d.Package3dinstances == nil || !d.Package.Set {
				continue
			}
			for _, pi := range d.Package3dinstances.Package3dinstances {
				u := pi.Package3dUrn
				found := false
				for _, n := range uses[u] {
					found = found || n == d.Package.V
				}
				if !found {
					uses[u] = append(uses[u], d.Package.V)
				}
			}
		}
	}
	for _, p := range l.Packages3d.Package3ds {
		if p.Packageinstances != nil || len(uses[p.Urn]) == 0 {
			continue
		}
		p.Packageinstances = eagle.NewPackageinstances()
		for _, n := range uses[p.Urn] {
			pi := eagle.NewPackageinstance()
			pi.Name = n
			p.Packageinstances.Packageinstances = append(p.Packageinstances.Packageinstances, pi)
		}
	}
}

// dedupeNotes drops repeated compatibility notes.
func dedupeNotes(c *eagle.Compatibility) {
	if c == nil {
		return
	}
	seen := map[[4]string]bool{}
	out := c.Notes[:0]
	for _, n := range c.Notes {
		// Eagle writes its own note texts.
		n.Text = strings.ReplaceAll(n.Text, "\r", "")
		k := [4]string{n.Version, n.Minversion.V, n.Severity, strings.TrimSpace(n.Text)}
		if !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	c.Notes = out
}

// notesFor keeps only the compatibility notes about features the drawing
// uses (Eagle writes them anew): URNs, 3D packages and SPICE data.
func notesFor(e *eagle.Eagle) {
	var urns, pkg3d, spice bool
	visit(reflect.ValueOf(e.Drawing), func(o any) {
		switch x := o.(type) {
		case *eagle.Packages3d:
			pkg3d = pkg3d || len(x.Package3ds) > 0
		case *eagle.Package3dinstances:
			pkg3d = pkg3d || len(x.Package3dinstances) > 0
		case *eagle.Spice, *eagle.Pinmapping:
			spice = true
		}
		v := reflect.ValueOf(o).Elem()
		for _, n := range []string{"Urn", "LibraryUrn"} {
			if f := v.FieldByName(n); f.IsValid() && f.Kind() == reflect.String && f.String() != "" {
				urns = true
			}
		}
	})
	for _, p := range []**eagle.Compatibility{&e.Compatibility, &e.Compatibility2} {
		c := *p
		if c == nil {
			continue
		}
		out := c.Notes[:0]
		for _, n := range c.Notes {
			t := strings.TrimSpace(n.Text)
			switch {
			case strings.HasPrefix(t, "Since Version 8.3, EAGLE supports URNs"):
				if !urns {
					continue
				}
			case strings.HasPrefix(t, "Since Version 8.3, EAGLE supports the association of 3D"):
				if !pkg3d {
					continue
				}
			case strings.HasPrefix(t, "Since Version 8.4, EAGLE supports properties for SPICE"):
				if !spice {
					continue
				}
			}
			out = append(out, n)
		}
		c.Notes = out
		if len(out) == 0 && len(c.Unknown) == 0 {
			*p = nil
		}
	}
}

// smashAll smashes every element and instance that isn't yet, as Eagle
// does when it upgrades a drawing: their name and value texts become
// attributes where the library placed them (seen for files from 6.0 to
// 9.2.0, every element and instance of each).
func smashAll(d *eagle.Drawing) {
	if b := d.Board; b != nil && b.Elements != nil {
		for _, el := range b.Elements.Elements {
			// Eagle writes every element's attributes sorted by name.
			sortAttributes(el.Attributes)
			if el.Smashed {
				continue
			}
			pkg := findPackage(b.Libraries, el.Library, el.LibraryUrn, el.Package)
			if pkg == nil {
				continue
			}
			t := geom.Placement(el.X.MM(), el.Y.MM(), el.Rot.Mirror, el.Rot.Angle)
			el.Attributes = replaceSmashed(el.Attributes, scene.SmashTexts(pkg.Items, t))
			sortAttributes(el.Attributes)
			el.Smashed = true
		}
	}
	s := d.Schematic
	if s == nil {
		return
	}
	smashSheets(s.Libraries, s.Parts, s.Sheets)
	if s.Modules != nil {
		for _, m := range s.Modules.Modules {
			smashSheets(s.Libraries, m.Parts, m.Sheets)
		}
	}
}

// smashSheets smashes the instances on schematic sheets (of the top level
// or a module).
func smashSheets(libs *eagle.Libraries, ps *eagle.Parts, sheets *eagle.Sheets) {
	if sheets == nil || ps == nil {
		return
	}
	parts := map[string]*eagle.Part{}
	for _, p := range ps.Parts {
		parts[p.Name] = p
	}
	for _, sh := range sheets.Sheets {
		if sh.Instances == nil {
			continue
		}
		for _, in := range sh.Instances.Instances {
			if in.Smashed {
				continue
			}
			if placedAny(in.Attributes) {
				in.Smashed = true // smashed the old way: the attributes stay
				continue
			}
			sym := instanceSymbol(libs, parts[in.Part], in.Gate)
			if sym == nil {
				in.Smashed = true // module instances and the like: nothing to place
				continue
			}
			t := geom.Placement(in.X.MM(), in.Y.MM(), in.Rot.Mirror, in.Rot.Angle)
			in.Attributes = addSmashed(in.Attributes, scene.SmashTexts(sym.Items, t))
			in.Smashed = true
		}
	}
}

func findLibrary(ls *eagle.Libraries, name, urn string) *eagle.Library {
	if ls == nil {
		return nil
	}
	for _, l := range ls.Libraries {
		if l.Name.V == name && l.Urn == urn {
			return l
		}
	}
	for _, l := range ls.Libraries {
		if l.Name.V == name {
			return l
		}
	}
	return nil
}

func findPackage(ls *eagle.Libraries, lib, urn, name string) *eagle.Package {
	l := findLibrary(ls, lib, urn)
	if l == nil || l.Packages == nil {
		return nil
	}
	for _, p := range l.Packages.Packages {
		if p.Name == name {
			return p
		}
	}
	return nil
}

func instanceSymbol(ls *eagle.Libraries, p *eagle.Part, gate string) *eagle.Symbol {
	if p == nil {
		return nil
	}
	l := findLibrary(ls, p.Library, p.LibraryUrn)
	if l == nil || l.Devicesets == nil || l.Symbols == nil {
		return nil
	}
	for _, ds := range l.Devicesets.Devicesets {
		if ds.Name != p.Deviceset || ds.Gates == nil {
			continue
		}
		for _, g := range ds.Gates.Gates {
			if g.Name != gate {
				continue
			}
			for _, sym := range l.Symbols.Symbols {
				if sym.Name == g.Symbol {
					return sym
				}
			}
		}
	}
	return nil
}

// sortAttributes orders an element's attributes by name, as Eagle writes them
// after an upgrade (an instance's keep the order of the symbol's texts).
func sortAttributes(as []*eagle.Attribute) {
	sort.SliceStable(as, func(i, j int) bool { return as[i].Name < as[j].Name })
}

// addSmashed adds the attributes of smashed texts, except those placed
// already (older files store smashed parts that way, without the smashed
// flag).
func addSmashed(as, texts []*eagle.Attribute) []*eagle.Attribute {
	placed := map[string]bool{}
	for _, a := range as {
		if a.X.Set {
			placed[a.Name] = true
		}
	}
	for _, t := range texts {
		if !placed[t.Name] {
			as = append(as, t)
		}
	}
	return as
}

// placedAny tells whether attributes include placed texts.
func placedAny(as []*eagle.Attribute) bool {
	for _, a := range as {
		if a.X.Set {
			return true
		}
	}
	return false
}

// completeAutorouter gives the Default autorouter pass Eagle's full list
// of parameters in its order, keeping the values given. Eagle fills in
// Efforts 0 for upgraded boards (a new board gets 1).
func completeAutorouter(b *eagle.Board) {
	if b.Autorouter == nil {
		return
	}
	defaults := autoroute.DefaultParams().Pass("Default").Values
	for _, p := range b.Autorouter.Passes {
		if p.Name != "Default" {
			continue
		}
		have := map[string]*eagle.Param{}
		for _, x := range p.Params {
			have[x.Name] = x
		}
		var out []*eagle.Param
		for _, n := range autoroute.DefaultOrder {
			if x := have[n]; x != nil {
				out = append(out, x)
				delete(have, n)
				continue
			}
			v := defaults[n]
			if n == "Efforts" {
				v = "0"
			}
			out = append(out, &eagle.Param{Name: n, Value: v})
		}
		for _, x := range p.Params {
			if have[x.Name] != nil {
				out = append(out, x) // parameters Eagle doesn't list stay at the end
			}
		}
		p.Params = out
	}
}

// layerStates sets the layer flags Eagle corrects on upgrade: a board's
// schematic layers (90 to 99) are inactive, and a schematic's inactive
// layers are hidden.
func layerStates(d *eagle.Drawing) {
	if d.Layers == nil {
		return
	}
	for _, l := range d.Layers.Layers {
		switch {
		case d.Board != nil && l.Number >= 90 && l.Number <= 99:
			l.Active = false
		case d.Schematic != nil && !l.Active:
			l.Visible = false
		}
	}
}

// replaceSmashed adds the attributes of an element's smashed texts; one
// that exists already (placed or not) takes the text's placement and
// keeps its value.
func replaceSmashed(as, texts []*eagle.Attribute) []*eagle.Attribute {
	for _, t := range texts {
		found := false
		for i, a := range as {
			if a.Name == t.Name {
				t.Value = a.Value
				as[i] = t
				found = true
				break
			}
		}
		if !found {
			as = append(as, t)
		}
	}
	return as
}
