package eagle

import "sort"

// Normalize applies the orderings Eagle keeps internally, so that files
// Beagle writes match what Eagle would write after loading them: the
// technologies of each device are sorted by name.
func Normalize(e *Eagle) { normalize(e) }

func normalize(e *Eagle) {
	if e == nil || e.Drawing == nil {
		return
	}
	d := e.Drawing
	sortLib := func(l *Library) {
		if l == nil || l.Devicesets == nil {
			return
		}
		for _, ds := range l.Devicesets.Devicesets {
			if ds.Devices == nil {
				continue
			}
			for _, dev := range ds.Devices.Devices {
				if dev.Technologies != nil {
					ts := dev.Technologies.Technologies
					sort.SliceStable(ts, func(i, j int) bool { return ts[i].Name < ts[j].Name })
				}
			}
		}
	}
	sortLibs := func(ls *Libraries) {
		if ls == nil {
			return
		}
		for _, l := range ls.Libraries {
			sortLib(l)
		}
	}
	sortLib(d.Library)
	if d.Schematic != nil {
		sortLibs(d.Schematic.Libraries)
	}
	if d.Board != nil {
		sortLibs(d.Board.Libraries)
	}
}
