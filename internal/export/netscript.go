package export

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"beagle/internal/eagle"
)

// NetScript is EXPORT NETSCRIPT: a script that makes a board's signals
// from a schematic's nets (CHANGE CLASS, then SIGNAL with each part and
// pad), for boards without a consistent schematic.
func NetScript(f *eagle.File, source string, now time.Time) []byte {
	var b bytes.Buffer
	header(&b, "NetScript", source, now, "# ")
	s := f.Drawing.Schematic
	if s == nil {
		return b.Bytes()
	}
	s, labels := flatten(f)
	nets := schematicNets(s, labels)
	class := netClasses(s)
	indent := strings.Repeat(" ", 18)
	for _, n := range sortedNets(nets) {
		fmt.Fprintf(&b, "Change Class %d;\r\n", class[n])
		for i, r := range nets[n] {
			lead := indent
			if i == 0 {
				lead = fmt.Sprintf("Signal %-10s ", quote(n))
			}
			fmt.Fprintf(&b, "%s%-10s %s \\\r\n", lead, quote(r.part), quote(r.pad))
		}
		b.WriteString(indent + ";\r\n")
	}
	return b.Bytes()
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// netClasses maps net names to their class (that of the first sheet the
// net is on).
func netClasses(s *eagle.Schematic) map[string]int {
	m := map[string]int{}
	if s.Sheets == nil {
		return m
	}
	for _, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			if _, ok := m[n.Name]; !ok {
				m[n.Name] = n.Class
			}
		}
	}
	return m
}
