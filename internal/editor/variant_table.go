package editor

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"

	"beagle/internal/eagle"
)

// The data of Eagle's "Main assembly variants" dialog (VARIANT without
// parameters in a schematic).

// VariantUI is implemented by UIs with Eagle's variants dialog.
type VariantUI interface {
	ShowVariants()
}

// VariantState is a part's state in a variant: populated or not, and its
// value and technology there ("" where they are the part's own).
type VariantState struct {
	Populate          bool
	Value, Technology string
}

// VariantRow is a part as the dialog lists it: its sheet, value,
// technology and description, and its state in each variant.
type VariantRow struct {
	Part        string
	Sheet       int // 1-based
	Value       string
	Technology  string
	Description string
	States      map[string]VariantState
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// plainDescription is a description's first line without its HTML.
func plainDescription(d *eagle.Description) string {
	if d == nil {
		return ""
	}
	s := html.UnescapeString(tagRe.ReplaceAllString(d.Text, ""))
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s
}

// VariantTable returns the main schematic's variants and its parts (sorted
// by name) as the variants dialog shows them.
func (e *Editor) VariantTable() ([]string, []VariantRow) {
	s := e.File.Drawing.Schematic
	if s == nil {
		return nil, nil
	}
	var names []string
	if s.Variantdefs != nil {
		for _, d := range s.Variantdefs.Variantdefs {
			names = append(names, d.Name)
		}
	}
	sheetOf := map[string]int{}
	if s.Sheets != nil {
		for i, sh := range s.Sheets.Sheets {
			if sh.Instances == nil {
				continue
			}
			for _, in := range sh.Instances.Instances {
				if _, ok := sheetOf[in.Part]; !ok {
					sheetOf[in.Part] = i + 1
				}
			}
		}
	}
	var rows []VariantRow
	if s.Parts != nil {
		for _, p := range s.Parts.Parts {
			r := VariantRow{Part: p.Name, Sheet: sheetOf[p.Name], Value: e.elementValueIn(p, ""), Technology: p.Technology,
				States: map[string]VariantState{}}
			if _, ds, _ := e.partDeviceset(p); ds != nil {
				r.Description = plainDescription(ds.Description)
			}
			for _, n := range names {
				st := p.State(n)
				vs := VariantState{Populate: st.Populate}
				if v := e.elementValueIn(p, n); v != r.Value {
					vs.Value = v
				}
				if st.Technology != p.Technology {
					vs.Technology = st.Technology
				}
				r.States[n] = vs
			}
			rows = append(rows, r)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return lessName(rows[i].Part, rows[j].Part) })
	return names, rows
}

// lessName orders names as Eagle's lists do: letters, then numbers by
// value (C2 before C10).
func lessName(a, b string) bool {
	split := func(s string) (string, int, bool) {
		i := len(s)
		for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
			i--
		}
		n := 0
		for _, c := range s[i:] {
			n = n*10 + int(c-'0')
		}
		return strings.ToUpper(s[:i]), n, i < len(s)
	}
	pa, na, oka := split(a)
	pb, nb, okb := split(b)
	if pa != pb || !oka || !okb {
		return strings.ToUpper(a) < strings.ToUpper(b)
	}
	return na < nb
}

// RenameVariant gives a variant of the main schematic a new name, in the
// list and in the parts' states (the board follows on forward
// annotation).
func (e *Editor) RenameVariant(old, name string) error {
	if e.Kind != Schematic {
		return errVariantMain
	}
	s := e.File.Drawing.Schematic
	d := s.Variantdefs.Find(old)
	if d == nil {
		return errUnknownVariant(old)
	}
	if x := s.Variantdefs.Find(name); x != nil && x != d {
		return errVariantExists(name)
	}
	e.Change()
	d.Name = name
	if s.Parts != nil {
		for _, p := range s.Parts.Parts {
			for _, v := range p.Variants {
				if strings.EqualFold(v.Name, old) {
					v.Name = name
				}
			}
		}
	}
	return nil
}

func errUnknownVariant(name string) error { return fmt.Errorf("Unknown variant name: '%s'", name) }

func errVariantExists(name string) error { return fmt.Errorf("Variant '%s' already exists", name) }
