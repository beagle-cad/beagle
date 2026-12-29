package editor

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"beagle/internal/eagle"
)

// LibInfo is what the ADD browser lists of a library: its devices (or
// footprints) with names, descriptions and attributes. It is built from
// the file without keeping the whole library in memory.
type LibInfo struct {
	Path, Name  string
	Description string
	Devices     []DeviceInfo
	Packages    []PackageInfo
	Symbols     []SymbolInfo
	Err         error
}

// SymbolInfo is one symbol of a library (the library Edit dialog's
// Import... on its Symbols tab).
type SymbolInfo struct {
	Name, Description string
	Version           int // library_version (0: none)
}

// DeviceInfo is one device of a library, as ADD names it.
type DeviceInfo struct {
	Deviceset   string
	Name        string // full name: deviceset, technology and device
	Description string
	Package     string
	Pads, Smds  bool
	Attributes  [][2]string
	// Popularity is the POPULARITY attribute of Eagle's managed
	// libraries (-1: none).
	Popularity int
}

// PackageInfo is one footprint of a library.
type PackageInfo struct {
	Name, Description string
	Pads, Smds        bool
}

// IndexLibrary reads a library file for the browser.
func IndexLibrary(path string) *LibInfo {
	li := &LibInfo{Path: path, Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))}
	f, err := eagle.ReadFile(path)
	if err != nil {
		li.Err = err
		return li
	}
	if f.Drawing == nil || f.Drawing.Library == nil {
		li.Err = errNotLibrary(path)
		return li
	}
	lib := f.Drawing.Library
	if lib.Name.Set && lib.Name.V != "" {
		li.Name = lib.Name.V
	}
	if lib.Description != nil {
		li.Description = lib.Description.Text
	}
	contacts := map[string][2]bool{}
	if lib.Packages != nil {
		for _, p := range lib.Packages.Packages {
			var pads, smds bool
			for _, it := range p.Items {
				switch it.(type) {
				case *eagle.Pad:
					pads = true
				case *eagle.Smd:
					smds = true
				}
			}
			contacts[p.Name] = [2]bool{pads, smds}
			desc := ""
			if p.Description != nil {
				desc = p.Description.Text
			}
			li.Packages = append(li.Packages, PackageInfo{Name: p.Name, Description: desc, Pads: pads, Smds: smds})
		}
	}
	if lib.Symbols != nil {
		for _, sy := range lib.Symbols.Symbols {
			si := SymbolInfo{Name: sy.Name, Version: sy.LibraryVersion.Or(0)}
			if sy.Description != nil {
				si.Description = sy.Description.Text
			}
			li.Symbols = append(li.Symbols, si)
		}
	}
	for _, r := range LibraryDevices(lib) {
		di := DeviceInfo{Deviceset: r.Deviceset.Name, Name: r.FullName(), Package: r.Device.Package.Or("")}
		di.Popularity = -1
		if r.Deviceset.Description != nil {
			di.Description = r.Deviceset.Description.Text
		}
		c := contacts[di.Package]
		di.Pads, di.Smds = c[0], c[1]
		if r.Device.Technologies != nil {
			for _, t := range r.Device.Technologies.Technologies {
				if t.Name != r.Tech {
					continue
				}
				for _, a := range t.Attributes {
					di.Attributes = append(di.Attributes, [2]string{a.Name, a.Value.Or("")})
					if strings.EqualFold(a.Name, "POPULARITY") {
						di.Popularity, _ = strconv.Atoi(a.Value.Or("0"))
					}
				}
			}
		}
		li.Devices = append(li.Devices, di)
	}
	return li
}

type errNotLibrary string

func (e errNotLibrary) Error() string { return filepath.Base(string(e)) + " is not a library" }

// SearchWords splits an ADD search pattern into lower-case words.
func SearchWords(s string) []string { return strings.Fields(strings.ToLower(s)) }

// MatchWords reports whether every word matches the name or, with desc,
// a word of the description, as Eagle 9.6.1's ADD search: each word is a
// pattern ('*' any characters, '?' one) for the whole name ("LM358" does
// not find LM358N, "R-EU" not R-EU_0207/10) or a whole word of the
// description, its words the runs of letters and digits ("CA" finds a
// description holding "-CA,").
func MatchWords(words []string, name, description string, desc bool) bool {
	return MatchWordsGlob(words, name, description, desc)
}

// MatchAttributes checks "name=value" patterns (wildcards allowed) against
// a device's attributes; a pattern without '=' matches a name or a value.
func MatchAttributes(patterns []string, attrs [][2]string) bool {
	for _, p := range patterns {
		n, v, hasValue := strings.Cut(p, "=")
		ok := false
		for _, a := range attrs {
			an, av := strings.ToLower(a[0]), strings.ToLower(a[1])
			if hasValue {
				m1, _ := filepath.Match(n, an)
				m2, _ := filepath.Match(v, av)
				ok = m1 && m2
			} else {
				m1, _ := filepath.Match(p, an)
				m2, _ := filepath.Match(p, av)
				ok = m1 || m2 || strings.Contains(an, p) || strings.Contains(av, p)
			}
			if ok {
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// stripMarkup removes HTML tags from a description.
func stripMarkup(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
			b.WriteByte(' ')
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// MatchWordsGlob is MatchWords with every word a pattern against the
// whole name or a whole word of the description (no match within a word);
// the description's words are its runs of letters and digits.
func MatchWordsGlob(words []string, name, description string, desc bool) bool {
	name = strings.ToLower(name)
	var dwords []string
	if desc {
		dwords = strings.FieldsFunc(strings.ToLower(stripMarkup(description)), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		})
	}
	for _, w := range words {
		ok, _ := filepath.Match(w, name)
		for _, d := range dwords {
			if ok {
				break
			}
			ok, _ = filepath.Match(w, d)
		}
		if !ok {
			return false
		}
	}
	return true
}
