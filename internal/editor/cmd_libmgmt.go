package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
)

// Library management: COPY object@library [new_name] and RENAME.

func init() {
	register("RENAME", func(e *Editor) Command { return &renameCmd{} })
}

// openLibrary loads a library named in a command: a path, a name on the
// library path, or a file next to the edited drawing.
func (e *Editor) openLibrary(name string) (*eagle.Library, error) {
	if filepath.Ext(name) == "" {
		name += ".lbr"
	}
	path := e.settings().findLibraryFile(name)
	if _, err := os.Stat(path); err != nil && e.Path != "" {
		path = filepath.Join(filepath.Dir(e.Path), name)
	}
	return LoadLibrary(path)
}

// libObjectKind splits "name.ext" into a name and its library object kind
// (packages are .pac or .fpt, symbols .sym, devicesets .dev).
func libObjectKind(s string) (name, kind string) {
	ext := strings.ToLower(filepath.Ext(s))
	name = strings.TrimSuffix(s, filepath.Ext(s))
	switch ext {
	case ".pac", ".fpt":
		return name, "package"
	case ".sym":
		return name, "symbol"
	case ".dev":
		return name, "deviceset"
	}
	return s, ""
}

// newObjectName is the new name given to RENAME or COPY: Eagle drops only
// the extension of the object's own kind (.fpt for packages) and keeps any
// other text, ".pac" included.
func newObjectName(s, kind string) string {
	ext := strings.ToLower(filepath.Ext(s))
	if (kind == "package" && ext == ".fpt") || (kind == "symbol" && ext == ".sym") || (kind == "deviceset" && ext == ".dev") {
		s = strings.TrimSuffix(s, filepath.Ext(s))
	}
	return upper(s)
}

// copyFromLibrary is COPY object@library [new_name] in a library: the
// object is copied with the symbols and packages it uses (those already
// present are kept) and the source library's layers.
func (e *Editor) copyFromLibrary(args []string) error {
	spec, lib, ok := strings.Cut(args[0], "@")
	if !ok {
		return fmt.Errorf("COPY: object@library expected")
	}
	name, kind := libObjectKind(spec)
	if kind == "" {
		return fmt.Errorf("COPY: give %s with .pac, .sym or .dev", spec)
	}
	src, err := e.openLibrary(lib)
	if err != nil {
		return fmt.Errorf("COPY: %v", err)
	}
	newName := ""
	if len(args) > 1 {
		newName = newObjectName(args[1], kind)
	}
	e.Change()
	return e.copyLibObject(src, name, kind, newName)
}

// copyLibObject copies a package, symbol or device set (with the packages
// and symbols it uses that the edited library lacks) from src into the
// edited library, renamed to newName if given.
func (e *Editor) copyLibObject(src *eagle.Library, name, kind, newName string) error {
	dst := e.library()
	e.mergeLayers(src)
	switch kind {
	case "package":
		p := findLibPackage(src, name)
		if p == nil {
			return fmt.Errorf("COPY: package %s not found", name)
		}
		c := eagle.Clone(p)
		if newName != "" {
			c.Name = newName
		}
		putPackage(dst, c)
	case "symbol":
		s := findSymbol(src, name)
		if s == nil {
			return fmt.Errorf("COPY: symbol %s not found", name)
		}
		c := eagle.Clone(s)
		if newName != "" {
			c.Name = newName
		}
		putSymbol(dst, c)
	case "deviceset":
		var ds *eagle.Deviceset
		if src.Devicesets != nil {
			for _, d := range src.Devicesets.Devicesets {
				if strings.EqualFold(d.Name, name) {
					ds = d
				}
			}
		}
		if ds == nil {
			return fmt.Errorf("COPY: device %s not found", name)
		}
		// Packages in variant order, then symbols in gate order; existing
		// ones are kept.
		if ds.Devices != nil {
			for _, d := range ds.Devices.Devices {
				if p := findLibPackage(src, d.Package.V); d.Package.Set && p != nil && findLibPackage(dst, p.Name) == nil {
					putPackage(dst, eagle.Clone(p))
				}
			}
		}
		if ds.Gates != nil {
			for _, g := range ds.Gates.Gates {
				if s := findSymbol(src, g.Symbol); s != nil && findSymbol(dst, s.Name) == nil {
					putSymbol(dst, eagle.Clone(s))
				}
			}
		}
		c := eagle.Clone(ds)
		if newName != "" {
			c.Name = newName
		}
		if dst.Devicesets == nil {
			dst.Devicesets = eagle.NewDevicesets()
		}
		replaced := false
		for i, x := range dst.Devicesets.Devicesets {
			if strings.EqualFold(x.Name, c.Name) {
				dst.Devicesets.Devicesets[i], replaced = c, true
			}
		}
		if !replaced {
			dst.Devicesets.Devicesets = append(dst.Devicesets.Devicesets, c)
		}
		link3d(dst, src)
	}
	return nil
}

func findLibPackage(l *eagle.Library, name string) *eagle.Package {
	if l.Packages == nil {
		return nil
	}
	for _, p := range l.Packages.Packages {
		if strings.EqualFold(p.Name, name) {
			return p
		}
	}
	return nil
}

func findSymbol(l *eagle.Library, name string) *eagle.Symbol {
	if l.Symbols == nil {
		return nil
	}
	for _, s := range l.Symbols.Symbols {
		if strings.EqualFold(s.Name, name) {
			return s
		}
	}
	return nil
}

// putPackage adds a package, replacing one of the same name.
func putPackage(l *eagle.Library, p *eagle.Package) {
	if l.Packages == nil {
		l.Packages = eagle.NewPackages()
	}
	for i, x := range l.Packages.Packages {
		if strings.EqualFold(x.Name, p.Name) {
			l.Packages.Packages[i] = p
			return
		}
	}
	l.Packages.Packages = append(l.Packages.Packages, p)
}

func putSymbol(l *eagle.Library, s *eagle.Symbol) {
	if l.Symbols == nil {
		l.Symbols = eagle.NewSymbols()
	}
	for i, x := range l.Symbols.Symbols {
		if strings.EqualFold(x.Name, s.Name) {
			l.Symbols.Symbols[i] = s
			return
		}
	}
	l.Symbols.Symbols = append(l.Symbols.Symbols, s)
}

// --- RENAME ------------------------------------------------------------------

// renameCmd is RENAME old_name.ext new_name: renames a package, symbol or
// device set and updates the references to it.
type renameCmd struct{ args []string }

func (c *renameCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.args = append(c.args, t.Text)
	return true, nil
}

func (c *renameCmd) Click(e *Editor, cl Click) error { return nil }

func (c *renameCmd) End(e *Editor) error {
	args := c.args
	c.args = nil
	if e.Kind == Schematic && len(args) == 2 {
		return e.renameModule(args[0], args[1])
	}
	if e.Kind != Library {
		return errors.New("RENAME: only in a library")
	}
	if len(args) != 2 {
		return errors.New("RENAME: old and new name expected")
	}
	old, kind := libObjectKind(args[0])
	if kind == "" {
		return fmt.Errorf("RENAME: give %s with .pac, .sym or .dev", args[0])
	}
	name := newObjectName(args[1], kind)
	l := e.library()
	e.Change()
	switch kind {
	case "package":
		p := findLibPackage(l, old)
		if p == nil {
			return fmt.Errorf("RENAME: package %s not found", old)
		}
		if l.Devicesets != nil {
			for _, ds := range l.Devicesets.Devicesets {
				if ds.Devices == nil {
					continue
				}
				for _, d := range ds.Devices.Devices {
					if d.Package.Set && d.Package.V == p.Name {
						d.Package.V = name
					}
				}
			}
		}
		old, p.Name = p.Name, name
	case "symbol":
		s := findSymbol(l, old)
		if s == nil {
			return fmt.Errorf("RENAME: symbol %s not found", old)
		}
		if l.Devicesets != nil {
			for _, ds := range l.Devicesets.Devicesets {
				if ds.Gates == nil {
					continue
				}
				for _, g := range ds.Gates.Gates {
					if g.Symbol == s.Name {
						g.Symbol = name
					}
				}
			}
		}
		old, s.Name = s.Name, name
	case "deviceset":
		found := false
		if l.Devicesets != nil {
			for _, ds := range l.Devicesets.Devicesets {
				if strings.EqualFold(ds.Name, old) {
					old, ds.Name, found = ds.Name, name, true
					break
				}
			}
		}
		if !found {
			return fmt.Errorf("RENAME: device %s not found", old)
		}
	}
	if e.LibKind == kind && e.LibObject == old {
		e.LibObject = name
	}
	return nil
}

// updateLibrary is UPDATE in a library: the packages of the edited library
// are replaced by the same-named packages of the given libraries (all, or
// only "package@library").
func (e *Editor) updateLibrary(args []string) error {
	if len(args) == 0 {
		return errors.New("UPDATE: give the libraries to update packages from")
	}
	l := e.library()
	e.Change()
	for _, a := range args {
		only, lib, named := strings.Cut(a, "@")
		if !named {
			lib, only = a, ""
		}
		src, err := e.openLibrary(lib)
		if err != nil {
			return fmt.Errorf("UPDATE: %v", err)
		}
		if l.Packages == nil {
			continue
		}
		for i, p := range l.Packages.Packages {
			if only != "" && !strings.EqualFold(p.Name, only) {
				continue
			}
			if s := findLibPackage(src, p.Name); s != nil {
				c := eagle.Clone(s)
				c.Name = p.Name
				l.Packages.Packages[i] = c
				e.mergeLayers(src)
			}
		}
	}
	return nil
}

// DrawingLibrary is the library a board's element or a schematic's part
// comes from, as the drawing holds it (nil if there is none).
func (e *Editor) DrawingLibrary(name string) *eagle.Library {
	d := e.File.Drawing
	var libs *eagle.Libraries
	switch {
	case d.Board != nil:
		libs = d.Board.Libraries
	case d.Schematic != nil:
		libs = d.Schematic.Libraries
	}
	if libs == nil {
		return nil
	}
	for _, l := range libs.Libraries {
		if strings.EqualFold(l.Name.Or(""), name) {
			return l
		}
	}
	return nil
}

// PadMapper is implemented by UIs with Eagle's Map Pads of Footprint
// dialog: a copied footprint differs from the library's of the same name;
// done gets each current pad's new pad ("" for NC). Cancel leaves the
// library as it was.
type PadMapper interface {
	MapPads(name string, current, incoming *eagle.Package, done func(mapping map[string]string) error)
}

// padNames are a package's pads and smds in their order.
func padNames(p *eagle.Package) []string {
	var out []string
	for _, it := range p.Items {
		switch o := it.(type) {
		case *eagle.Pad:
			out = append(out, o.Name)
		case *eagle.Smd:
			out = append(out, o.Name)
		}
	}
	return out
}

// PadsByName maps each of current's pads to incoming's pad of the same
// name (Eagle's "Auto connect pad by: Name"; NC, "", where there is none).
func PadsByName(current, incoming *eagle.Package) map[string]string {
	have := map[string]string{}
	for _, n := range padNames(incoming) {
		have[strings.ToUpper(n)] = n
	}
	m := map[string]string{}
	for _, n := range padNames(current) {
		m[n] = have[strings.ToUpper(n)]
	}
	return m
}

// PadNames is padNames for the UI.
func PadNames(p *eagle.Package) []string { return padNames(p) }

// CopyIntoLibrary copies a package ("pac"), symbol ("sym") or device set
// ("dev", with its packages and symbols the library lacks) from src, a
// drawing's library, into the edited library, and edits it there: Eagle's
// context menu entries Copy Footprint / Symbol / Device to Library. A
// symbol or device set of that name already there: Eagle asks for a new name ("A symbol with the name X already
// exists.\nPlease enter a new name"). A footprint: the same one changes
// nothing; a different one goes through the Map Pads of Footprint dialog,
// replacing the library's and moving the devices' connects to the new pads.
func (e *Editor) CopyIntoLibrary(src *eagle.Library, kind, name string) error {
	if e.Kind != Library {
		return fmt.Errorf("no library is open")
	}
	dst := e.library()
	edit := func(n string) error {
		e.endOp()
		return e.Exec("EDIT '" + strings.ReplaceAll(n, "'", "''") + "." + kind + "';")
	}
	switch kind {
	case "pac":
		in := findLibPackage(src, name)
		if in == nil {
			return fmt.Errorf("COPY: package %s not found", name)
		}
		cur := findLibPackage(dst, name)
		if cur == nil {
			e.Change()
			if err := e.copyLibObject(src, name, "package", ""); err != nil {
				return err
			}
			return edit(name)
		}
		if reflect.DeepEqual(eagle.Clone(cur), eagle.Clone(in)) {
			return edit(name)
		}
		pm, ok := e.UI.(PadMapper)
		if !ok {
			e.Change()
			e.replacePackage(dst, in, PadsByName(cur, in))
			return edit(name)
		}
		pm.MapPads(name, cur, in, func(m map[string]string) error {
			e.Change()
			e.replacePackage(dst, in, m)
			return edit(name)
		})
		return nil
	case "sym", "dev":
		k, what := "symbol", "symbol"
		exists := false
		if kind == "sym" {
			exists = findSymbol(dst, name) != nil
		} else {
			k, what = "deviceset", "device set"
			if dst.Devicesets != nil {
				for _, d := range dst.Devicesets.Devicesets {
					exists = exists || strings.EqualFold(d.Name, name)
				}
			}
		}
		if !exists {
			e.Change()
			if err := e.copyLibObject(src, name, k, ""); err != nil {
				return err
			}
			return edit(name)
		}
		title := map[string]string{"sym": "Copy Symbol", "dev": "Copy Device Set"}[kind]
		var ask func(cur string) bool
		ask = func(cur string) bool {
			return e.prompt(title, fmt.Sprintf("A %s with the name %s already exists.\nPlease enter a new name", what, cur), cur,
				func(v string) error {
					v = strings.ToUpper(strings.TrimSpace(v))
					if v == "" {
						return nil
					}
					taken := false
					if kind == "sym" {
						taken = findSymbol(dst, v) != nil
					} else if dst.Devicesets != nil {
						for _, d := range dst.Devicesets.Devicesets {
							taken = taken || strings.EqualFold(d.Name, v)
						}
					}
					if taken {
						ask(v)
						return nil
					}
					e.Change()
					if err := e.copyLibObject(src, name, k, v); err != nil {
						return err
					}
					return edit(v)
				})
		}
		if !ask(name) {
			return fmt.Errorf("A %s with the name %s already exists", what, name)
		}
		return nil
	}
	return fmt.Errorf("COPY: unknown kind %s", kind)
}

// replacePackage puts in in the place of the library's package of its name
// and moves the connects of the devices using it to the mapped pads (a pad
// mapped to none loses its connect).
func (e *Editor) replacePackage(dst *eagle.Library, in *eagle.Package, m map[string]string) {
	putPackage(dst, eagle.Clone(in))
	if dst.Devicesets == nil {
		return
	}
	for _, ds := range dst.Devicesets.Devicesets {
		if ds.Devices == nil {
			continue
		}
		for _, d := range ds.Devices.Devices {
			if !d.Package.Set || !strings.EqualFold(d.Package.V, in.Name) || d.Connects == nil {
				continue
			}
			var keep []*eagle.Connect
			for _, c := range d.Connects.Connects {
				var pads []string
				for _, p := range strings.Fields(c.Pad) {
					if n := m[p]; n != "" {
						pads = append(pads, n)
					}
				}
				if len(pads) > 0 {
					c.Pad = strings.Join(pads, " ")
					keep = append(keep, c)
				}
			}
			d.Connects.Connects = keep
		}
	}
}
