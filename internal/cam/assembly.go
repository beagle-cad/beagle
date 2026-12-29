package cam

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// pickAndPlace lists the parts with SMDs on one board side: name, x, y,
// rotation, value and package, tab separated, sorted by name, with CR LF
// line ends. The position is the center of the box around the centers of
// the SMDs on the package's own top side (all SMDs if there are none);
// a part with SMDs on both sides is listed on both.
func pickAndPlace(b *eagle.Board, sc *scene.Scene, back bool, values map[string]string) []byte {
	type smds struct {
		top, bottom geom.Rect // board sides
	}
	parts := map[string]*smds{}
	for _, c := range sc.Contacts {
		if _, ok := c.Ref.(*eagle.Smd); !ok {
			continue
		}
		s := parts[c.Element]
		if s == nil {
			s = &smds{geom.EmptyRect(), geom.EmptyRect()}
			parts[c.Element] = s
		}
		if c.Bottom {
			s.bottom = s.bottom.Extend(c.At)
		} else {
			s.top = s.top.Extend(c.At)
		}
	}
	type row struct {
		name, line string
	}
	var rows []row
	if b.Elements != nil {
		for _, el := range b.Elements.Elements {
			s := parts[el.Name]
			value, listed := placedValue(el, values) // see variant.go
			if s == nil || !listed {
				continue
			}
			side, own, other := s.top, s.top, s.bottom
			if back {
				side = s.bottom
			}
			if el.Rot.Mirror {
				own, other = s.bottom, s.top
			}
			if side.Empty() {
				continue
			}
			box := own
			if box.Empty() {
				box = other
			}
			c := box.Center()
			x, y := eagle.FromMM(c.X), eagle.FromMM(c.Y)
			line := fmt.Sprintf("%s\t%s\t%s\t%.2f\t%s\t%s", el.Name, hundredths(x), hundredths(y), el.Rot.Angle, value, el.Package)
			rows = append(rows, row{el.Name, line})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].name < rows[j].name })
	var out bytes.Buffer
	for _, r := range rows {
		out.WriteString(r.line + "\r\n")
	}
	return out.Bytes()
}

// hundredths formats a coordinate in mm with two decimals. Eagle converts
// with the reciprocal of its unit, which decides the rounding of halves.
func hundredths(c eagle.Coord) string {
	return fmt.Sprintf("%.2f", float64(c)*(1.0/eagle.UnitsPerMM))
}

// bomPart is one schematic part as the bill of material lists it.
type bomPart struct {
	name, value, device, pkg, desc string
	attrs                          map[string]string
}

// bomParts collects the schematic's parts that have a package.
func bomParts(s *eagle.Schematic) ([]bomPart, []string) {
	var parts []bomPart
	attrNames := map[string]bool{}
	if s.Parts == nil {
		return nil, nil
	}
	for _, p := range s.Parts.Parts {
		ds, dev := findDevice(s, p)
		if ds == nil || dev == nil || !dev.Package.Set {
			continue // supply symbols, frames
		}
		bp := bomPart{name: p.Name, pkg: dev.Package.V, attrs: map[string]string{}}
		bp.device = scene.DefaultValue(ds, dev.Name, p.Technology)
		switch {
		case p.Value.Set:
			bp.value = p.Value.V
		case !ds.Uservalue:
			bp.value = bp.device
		}
		if ds.Description != nil {
			bp.desc = firstLine(ds.Description.Text)
		}
		if dev.Technologies != nil {
			for _, t := range dev.Technologies.Technologies {
				if t.Name != p.Technology {
					continue
				}
				for _, a := range t.Attributes {
					bp.attrs[strings.ToUpper(a.Name)] = a.Value.V
					attrNames[strings.ToUpper(a.Name)] = true
				}
			}
		}
		for _, a := range p.Attributes {
			bp.attrs[strings.ToUpper(a.Name)] = a.Value.V
			attrNames[strings.ToUpper(a.Name)] = true
		}
		parts = append(parts, bp)
	}
	var names []string
	for n := range attrNames {
		names = append(names, n)
	}
	sort.Strings(names)
	return parts, names
}

func findDevice(s *eagle.Schematic, p *eagle.Part) (*eagle.Deviceset, *eagle.Device) {
	if s.Libraries == nil {
		return nil, nil
	}
	for _, l := range s.Libraries.Libraries {
		if l.Name.V != p.Library || l.Devicesets == nil {
			continue
		}
		for _, ds := range l.Devicesets.Devicesets {
			if ds.Name != p.Deviceset || ds.Devices == nil {
				continue
			}
			for _, d := range ds.Devices.Devices {
				if d.Name == p.Device {
					return ds, d
				}
			}
		}
	}
	return nil, nil
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// naturalLess compares names with numbers by value ("R5" < "R10").
func naturalLess(a, b string) bool {
	for a != "" && b != "" {
		da, db := digitsPrefix(a), digitsPrefix(b)
		if da != "" && db != "" {
			x, _ := strconv.Atoi(da)
			y, _ := strconv.Atoi(db)
			if x != y {
				return x < y
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func digitsPrefix(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// billOfMaterials writes Eagle's partlist: a header line naming the
// schematic and the time, then columns as wide as their longest entry
// separated by a space, one line per value (with the parts listed) or per
// part, CR LF line ends.
func billOfMaterials(s *eagle.Schematic, schPath string, perPart, withAttrs bool, now time.Time) []byte {
	parts, attrNames := bomParts(s)
	if !withAttrs {
		attrNames = nil
	}
	var head []string
	var rows [][]string
	if perPart {
		sort.SliceStable(parts, func(i, j int) bool { return naturalLess(parts[i].name, parts[j].name) })
		head = append([]string{"Part", "Value", "Device", "Package", "Description"}, attrNames...)
		for _, p := range parts {
			row := []string{p.name, p.value, p.device, p.pkg, p.desc}
			for _, n := range attrNames {
				row = append(row, p.attrs[n])
			}
			rows = append(rows, row)
		}
	} else {
		type group struct {
			key   []string
			names []string
		}
		var groups []*group
		index := map[string]*group{}
		for _, p := range parts {
			key := []string{p.value, p.device, p.pkg, p.desc}
			for _, n := range attrNames {
				key = append(key, p.attrs[n])
			}
			k := strings.Join(key, "\x00")
			g := index[k]
			if g == nil {
				g = &group{key: key}
				index[k] = g
				groups = append(groups, g)
			}
			g.names = append(g.names, p.name)
		}
		sort.SliceStable(groups, func(i, j int) bool {
			a, b := groups[i].key, groups[j].key
			for k := range a {
				if a[k] != b[k] {
					return a[k] < b[k]
				}
			}
			return false
		})
		head = append([]string{"Qty", "Value", "Device", "Package", "Parts", "Description"}, attrNames...)
		for _, g := range groups {
			sort.SliceStable(g.names, func(i, j int) bool { return naturalLess(g.names[i], g.names[j]) })
			row := []string{strconv.Itoa(len(g.names)), g.key[0], g.key[1], g.key[2], strings.Join(g.names, ", "), g.key[3]}
			row = append(row, g.key[4:]...)
			rows = append(rows, row)
		}
	}
	width := make([]int, len(head))
	for _, r := range append([][]string{head}, rows...) {
		for i, c := range r {
			width[i] = max(width[i], len(c))
		}
	}
	line := func(r []string) string {
		var b strings.Builder
		for i, c := range r {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(c + strings.Repeat(" ", width[i]-len(c)))
		}
		return b.String() + "\r\n"
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "Partlist exported from %s at %s\r\n\r\n", filepath.ToSlash(schPath), now.Format("1/2/2006 3:04 PM"))
	b.WriteString(line(head))
	for _, r := range rows {
		b.WriteString(line(r))
	}
	return b.Bytes()
}

// firstLine returns the first non-empty line of a description with its
// HTML tags removed.
func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		l = htmlTag.ReplaceAllString(l, "")
		l = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&", "&nbsp;", " ").Replace(l)
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}
