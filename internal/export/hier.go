package export

import (
	"strconv"

	"beagle/internal/eagle"
	"beagle/internal/hier"
)

// unused marks a pad whose pin belongs to a gate that isn't placed.
const unused = "         ***   unused    ***"

// noSheet is the sheet of pins of gates that aren't placed.
const noSheet = "* none *"

// flatten expands a hierarchical schematic's module instances (part and
// net names get the instance's prefix, see package hier) and returns the
// schematic with a label for each sheet ("1", or "MODULE:1" for module
// sheets).
func flatten(f *eagle.File) (*eagle.Schematic, []string) {
	fl := hier.Flatten(f)
	return fl.File.Drawing.Schematic, fl.SheetLabels
}

// sheetLabel names a sheet (0-based) as the exports show it.
func sheetLabel(labels []string, si int) string {
	if si >= 0 && si < len(labels) {
		return labels[si]
	}
	return strconv.Itoa(si + 1)
}

// longestNet is the length of the longest net name: the Net column of a
// netlist is as wide as that, rows or not.
func longestNet(s *eagle.Schematic) int {
	n := 0
	if s.Sheets == nil {
		return 0
	}
	for _, sh := range s.Sheets.Sheets {
		if sh.Nets == nil {
			continue
		}
		for _, net := range sh.Nets.Nets {
			n = max(n, len(net.Name))
		}
	}
	return n
}

// placedGates lists the gates (part, gate) placed on some sheet.
func placedGates(s *eagle.Schematic) map[[2]string]int {
	m := map[[2]string]int{}
	if s.Sheets == nil {
		return m
	}
	for si, sh := range s.Sheets.Sheets {
		if sh.Instances == nil {
			continue
		}
		for _, in := range sh.Instances.Instances {
			if _, ok := m[[2]string{in.Part, in.Gate}]; !ok {
				m[[2]string{in.Part, in.Gate}] = si
			}
		}
	}
	return m
}
