package export

import (
	"bytes"
	"sort"
	"strconv"
	"strings"
	"time"

	"beagle/internal/eagle"
)

// Partlist is EXPORT PARTLIST: the parts with a package (schematic: value,
// device, package, library and sheet; board: value, package, library,
// position in inch and orientation), in natural order.
func Partlist(f *eagle.File, source string, now time.Time) []byte {
	var b bytes.Buffer
	header(&b, "Partlist", source, now, "")
	variant := f.Drawing.AssemblyVariant()
	b.WriteString("Assembly variant: " + variant + "\r\n\r\n")
	t := &table{min: []int{8, 14, 8, 8, 8}}
	if s := f.Drawing.Schematic; s != nil {
		t.min = []int{8, 14, 10, 8, 8} // the Device column is at least 10 wide
		t.add("Part", "Value", "Device", "Package", "Library", "Sheet")
		t.add()
		s, labels := flatten(f)
		sheets := firstSheets(s, labels)
		var rows [][]string
		if s.Parts != nil {
			for _, p := range s.Parts.Parts {
				ds, d := findDevice(s, p)
				if d == nil || !d.Package.Set {
					continue
				}
				if d.Connects == nil || len(d.Connects.Connects) == 0 {
					continue // no pins on pads (fiducials)
				}
				// Parts show as in the current assembly variant; those not
				// populated are left out.
				st := p.State(variant)
				if !st.Populate {
					continue
				}
				dev := fullDeviceName(ds.Name, st.Technology, d.Name)
				value := st.Value.V
				if !st.Value.Set && !ds.Uservalue {
					value = dev // the device name stands for the value
				}
				rows = append(rows, []string{p.Name, value, dev, d.Package.V, p.Library, sheets[p.Name]})
			}
		}
		sortRows(rows)
		for _, r := range rows {
			t.add(r...)
		}
	} else if bd := f.Drawing.Board; bd != nil {
		t.min, t.fixed = []int{8, 14, 8, 8, 21}, []bool{false, false, false, false, true}
		unit := "inch"
		if g := f.Drawing.Grid; g != nil && g.Unit.Set {
			unit = g.Unit.V
		}
		t.add("Part", "Value", "Package", "Library", "Position ("+unit+")", "Orientation")
		t.add()
		var rows [][]string
		if bd.Elements != nil {
			for _, e := range bd.Elements.Elements {
				if !hasContacts(bd, e) || !e.Populate {
					continue
				}
				pos := "(" + inUnit(e.X, unit) + " " + inUnit(e.Y, unit) + ")"
				rows = append(rows, []string{e.Name, e.Value, e.Package, e.Library, pos, e.Rot.String()})
			}
		}
		sortRows(rows)
		for _, r := range rows {
			t.add(r...)
		}
	}
	t.write(&b)
	return b.Bytes()
}

func sortRows(rows [][]string) {
	sort.SliceStable(rows, func(i, j int) bool { return naturalLess(rows[i][0], rows[j][0]) })
}

// firstSheets maps parts to the sheet (labeled) of their first instance.
func firstSheets(s *eagle.Schematic, labels []string) map[string]string {
	m := map[string]string{}
	if s.Sheets == nil {
		return m
	}
	for i, sh := range s.Sheets.Sheets {
		if sh.Instances == nil {
			continue
		}
		for _, in := range sh.Instances.Instances {
			if m[in.Part] == "" {
				m[in.Part] = sheetLabel(labels, i)
			}
		}
	}
	return m
}

// hasContacts tells whether an element's package has pads or SMDs.
func hasContacts(b *eagle.Board, e *eagle.Element) bool {
	p := findPackage(b, e)
	if p == nil {
		return false
	}
	for _, it := range p.Items {
		switch it.(type) {
		case *eagle.Pad, *eagle.Smd:
			return true
		}
	}
	return false
}

func findPackage(b *eagle.Board, e *eagle.Element) *eagle.Package {
	if b.Libraries == nil {
		return nil
	}
	for _, l := range b.Libraries.Libraries {
		if l.Name.V != e.Library || l.Urn != e.LibraryUrn || l.Packages == nil {
			continue
		}
		for _, p := range l.Packages.Packages {
			if p.Name == e.Package {
				return p
			}
		}
	}
	return nil
}

// inUnit formats a coordinate in a grid unit (mic, mm, mil or inch),
// to 5 decimals without trailing zeros.
func inUnit(c eagle.Coord, unit string) string {
	per := 25.4 // mm per unit
	switch unit {
	case "mic":
		per = 0.001
	case "mm":
		per = 1
	case "mil":
		per = 0.0254
	}
	v := c.MM() / per
	return strconv.FormatFloat(float64(int64(v*100000+copysign(0.5, v)))/100000, 'f', -1, 64)
}

func copysign(x, y float64) float64 {
	if y < 0 {
		return -x
	}
	return x
}

// fullDeviceName puts the technology in place of "*" and the package
// variant in place of "?" in a device set's name, appending them where
// they have no place.
func fullDeviceName(ds, tech, variant string) string {
	if strings.Contains(ds, "*") {
		ds = strings.Replace(ds, "*", tech, 1)
	} else {
		ds += tech
	}
	if strings.Contains(ds, "?") {
		return strings.Replace(ds, "?", variant, 1)
	}
	return ds + variant
}
