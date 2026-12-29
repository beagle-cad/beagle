package cam

import (
	"beagle/internal/eagle"
	"beagle/internal/scene"
)

// Assembly variants in CAM output, as Eagle 9.6.1's CAM processor treats
// them (the -A command line option has no effect on CAM jobs):
//   - Gerber layers draw the board as saved: elements not populated in its
//     current variant lose their placement layers, solder paste included
//     (see scene.PlacementLayers).
//   - The bill of material always lists the schematic's default variant.
//   - Pick and place: with the schematic next to the board every element
//     is listed with its value in the default variant; a board alone
//     leaves out the elements not populated and uses their saved values.

// defaultValues maps the schematic's parts to their element values in the
// default assembly variant (nil without a schematic).
func defaultValues(sch *eagle.File) map[string]string {
	if sch == nil || sch.Drawing == nil || sch.Drawing.Schematic == nil || sch.Drawing.Schematic.Parts == nil {
		return nil
	}
	s := sch.Drawing.Schematic
	m := map[string]string{}
	for _, p := range s.Parts.Parts {
		ds, dev := findDevice(s, p)
		switch {
		case p.Value.Set:
			m[p.Name] = p.Value.V
		case ds != nil && dev != nil && !ds.Uservalue:
			m[p.Name] = scene.DefaultValue(ds, dev.Name, p.Technology)
		default:
			m[p.Name] = ""
		}
	}
	return m
}

// placedValue returns the value pick and place lists for an element, and
// whether it is listed at all.
func placedValue(el *eagle.Element, values map[string]string) (string, bool) {
	if values == nil {
		return el.Value, el.Populate
	}
	if v, ok := values[el.Name]; ok {
		return v, true
	}
	return el.Value, true
}
