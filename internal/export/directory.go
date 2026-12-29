package export

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"beagle/internal/eagle"
)

// Directory is EXPORT DIRECTORY: a library's devices (each package variant
// and technology, with prefix, user value, package and gate symbols), then
// its packages and symbols, all in natural order.
func Directory(f *eagle.File, source string, now time.Time) []byte {
	var b bytes.Buffer
	header(&b, "Directory", source, now, "")
	l := f.Drawing.Library
	if l == nil {
		return b.Bytes()
	}
	type row struct{ set, tech, variant, line string }
	var rows []row
	if l.Devicesets != nil {
		for _, ds := range l.Devicesets.Devicesets {
			contents := gateContents(ds)
			value := "off"
			if ds.Uservalue {
				value = "on"
			}
			if ds.Devices == nil {
				continue
			}
			for _, d := range ds.Devices.Devices {
				techs := []string{""}
				if d.Technologies != nil && len(d.Technologies.Technologies) > 0 {
					techs = techs[:0]
					for _, t := range d.Technologies.Technologies {
						techs = append(techs, t.Name)
					}
				}
				for _, t := range techs {
					name := fullDeviceName(ds.Name, t, d.Name)
					pkg := d.Package.V
					if !d.Package.Set {
						pkg = "* none *"
					}
					line := fmt.Sprintf("%-10s %-7s %-5s %-8s", name, ds.Prefix, value, pkg)
					if contents != "" {
						line += " " + contents
					}
					rows = append(rows, row{sortKey(ds.Name, t, d.Name), t, d.Name, line})
				}
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return naturalLess(rows[i].set, rows[j].set)
	})
	// Sections without entries are left out.
	first := true
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		if !first {
			b.WriteString("\r\n")
		}
		first = false
		b.WriteString(title + "\r\n\r\n")
		for _, l := range lines {
			b.WriteString(l + "\r\n")
		}
	}
	var devs []string
	for _, r := range rows {
		devs = append(devs, r.line)
	}
	section("Device     Prefix  Value Package  Contents", devs)
	list := func(title string, names []string) {
		sort.SliceStable(names, func(i, j int) bool { return naturalLess(names[i], names[j]) })
		section(title+":", names)
	}
	var pkgs, syms []string
	if l.Packages != nil {
		for _, p := range l.Packages.Packages {
			pkgs = append(pkgs, p.Name)
		}
	}
	if l.Symbols != nil {
		for _, s := range l.Symbols.Symbols {
			syms = append(syms, s.Name)
		}
	}
	list("Packages", pkgs)
	list("Symbols", syms)
	b.WriteString("\r\n")
	return b.Bytes()
}

// sortKey is what Eagle sorts a device by: the device set's name with the
// technology in place of "*" (a name without one has it at the end) and the
// variant in place of "?" (or appended). An empty technology leaves the
// "*": "27*256" sorts with the 27s rather than as 27256, and "EVU*F2J"
// before "EVUE2A".
func sortKey(ds, tech, variant string) string {
	if !strings.Contains(ds, "*") {
		ds += "*"
	}
	if tech != "" {
		ds = strings.Replace(ds, "*", tech, 1)
	}
	if strings.Contains(ds, "?") {
		return strings.Replace(ds, "?", variant, 1)
	}
	return ds + variant
}

// gateContents lists a device set's gate symbols with their counts
// ("2*74240  1*PWRN    "), by symbol name.
func gateContents(ds *eagle.Deviceset) string {
	if ds.Gates == nil {
		return ""
	}
	var order []string
	count := map[string]int{}
	for _, g := range ds.Gates.Gates {
		if count[g.Symbol] == 0 {
			order = append(order, g.Symbol)
		}
		count[g.Symbol]++
	}
	sort.SliceStable(order, func(i, j int) bool { return naturalLess(order[i], order[j]) })
	var parts []string
	for _, s := range order {
		parts = append(parts, fmt.Sprintf("%-10s", fmt.Sprintf("%d*%s", count[s], s)))
	}
	return strings.Join(parts, " ")
}
