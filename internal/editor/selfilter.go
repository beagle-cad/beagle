package editor

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
)

// The Selection Filter (Eagle 9's panel and SET SELECTTYPES /
// SELECTLAYERS): the kinds of objects and the layers clicks and groups may take. All are selectable at first;
// "SET SELECTTYPES HOLE WIRE VIA;" makes those the only ones, "ALL" and
// "NONE" take or drop every one, "-WIRE" drops one, and SET SELECTTYPES
// alone drops all. SELECTLAYERS takes layer names, numbers and layer sets
// (the DISPLAY aliases, PRESET_TOP...) the same way. Each editor (board,
// schematic, footprint, symbol) has its own filter, kept for the window.

// SelectTypes are the Selection Filter's types of the current editor, in
// Eagle's order.
func (e *Editor) SelectTypes() []string {
	switch e.selectContext() {
	case "brd":
		return []string{"Airwire", "Attribute", "Circle", "Device", "Dimension", "Frame", "Group", "Hole", "Line",
			"Polygon Edge", "Rectangle", "Spline", "Text", "Via", "Wire"}
	case "sch":
		// Eagle lists Probe too (SPICE probes, left out of Beagle).
		return []string{"Attribute", "Bus Wire", "Circle", "Dimension", "Frame", "Group", "Junction", "Label", "Line",
			"Module Instance", "Part", "Polygon Edge", "Rectangle", "Text", "Wire"}
	case "pac":
		return []string{"Attribute", "Circle", "Dimension", "Frame", "Hole", "Line", "Pad", "Polygon Edge",
			"Rectangle", "Smd", "Text"}
	case "sym":
		return []string{"Circle", "Dimension", "Frame", "Line", "Pin", "Polygon Edge", "Rectangle", "Text"}
	}
	return nil
}

// SelectHasLayers reports whether the filter has a layer list (not in a
// schematic or a symbol, as Eagle's).
func (e *Editor) SelectHasLayers() bool {
	c := e.selectContext()
	return c == "brd" || c == "pac"
}

func (e *Editor) selectContext() string {
	switch e.Kind {
	case Board:
		return "brd"
	case Schematic:
		return "sch"
	case Library:
		if e.libPackage() != nil {
			return "pac"
		}
		if e.libSymbol() != nil {
			return "sym"
		}
	}
	return ""
}

// selFilter is one editor's filter: the types and layers taken out.
type selFilter struct {
	offTypes  map[string]bool
	offLayers map[int]bool
}

func (e *Editor) selFilter() *selFilter {
	if e.selFilters == nil {
		e.selFilters = map[string]*selFilter{}
	}
	c := e.selectContext()
	f := e.selFilters[c]
	if f == nil {
		f = &selFilter{offTypes: map[string]bool{}, offLayers: map[int]bool{}}
		e.selFilters[c] = f
	}
	return f
}

// TypeSelectable reports whether objects of a Selection Filter type can be
// selected.
func (e *Editor) TypeSelectable(name string) bool { return !e.selFilter().offTypes[name] }

// LayerSelectable reports whether objects on a layer can be selected.
func (e *Editor) LayerSelectable(n int) bool { return !e.selFilter().offLayers[n] }

// SetTypeSelectable and SetLayerSelectable change one entry (the panel's
// clicks).
func (e *Editor) SetTypeSelectable(name string, on bool) {
	f := e.selFilter()
	if on {
		delete(f.offTypes, name)
	} else {
		f.offTypes[name] = true
	}
}

func (e *Editor) SetLayerSelectable(n int, on bool) {
	f := e.selFilter()
	if on {
		delete(f.offLayers, n)
	} else {
		f.offLayers[n] = true
	}
}

// ResetSelectFilter is the panel's Reset: everything selectable again.
func (e *Editor) ResetSelectFilter() {
	f := e.selFilter()
	f.offTypes, f.offLayers = map[string]bool{}, map[int]bool{}
}

// SelectLayers are the layers the filter lists: those of the drawing in
// its layer setup, without the origins layers (nothing lies on them).
func (e *Editor) SelectLayers() []*eagle.Layer {
	if e.File.Drawing.Layers == nil {
		return nil
	}
	var out []*eagle.Layer
	for _, l := range e.File.Drawing.Layers.Layers {
		if l.Number == 23 || l.Number == 24 || l.Number >= 1 && l.Number <= 16 && !e.signalLayerUsed(l.Number) {
			continue
		}
		if e.Kind == Board && l.Number >= 91 && l.Number <= 97 {
			continue // the schematic's layers
		}
		out = append(out, l)
	}
	return out
}

// signalLayerUsed reports whether a signal layer is in the board's layer
// setup (every one in a library).
func (e *Editor) signalLayerUsed(n int) bool {
	if e.Kind != Board {
		return true
	}
	if n == 1 || n == 16 {
		return true
	}
	for _, m := range regexp.MustCompile(`\d+`).FindAllString(string(e.boardRules().Get("layerSetup")), -1) {
		if v, _ := strconv.Atoi(m); v == n {
			return true
		}
	}
	return false
}

// LayerSets are the layer sets the filter lists after <All>: the DISPLAY
// aliases, by name.
func (e *Editor) LayerSets() []string {
	var names []string
	for n := range e.settings().Aliases["DISPLAY"] {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToUpper(names[i]) < strings.ToUpper(names[j]) })
	return names
}

// layerSet returns a DISPLAY alias's layers.
func (e *Editor) layerSet(name string) ([]int, bool) {
	for n, v := range e.settings().Aliases["DISPLAY"] {
		if !strings.EqualFold(n, name) {
			continue
		}
		var out []int
		for _, w := range strings.Fields(v) {
			if l, err := e.resolveLayer(w); err == nil {
				out = append(out, l)
			}
		}
		return out, true
	}
	return nil, false
}

// SelectLayerSet makes a layer set the only selectable layers (a click on
// it in the panel; <All>: all of them).
func (e *Editor) SelectLayerSet(name string) {
	f := e.selFilter()
	f.offLayers = map[int]bool{}
	if name == "" {
		return
	}
	ls, _ := e.layerSet(name)
	on := map[int]bool{}
	for _, l := range ls {
		on[l] = true
	}
	for _, l := range e.SelectLayers() {
		if !on[l.Number] {
			f.offLayers[l.Number] = true
		}
	}
}

// setSelectTypes is SET SELECTTYPES.
func (e *Editor) setSelectTypes(vals []string) error {
	types := e.SelectTypes()
	if types == nil {
		return fmt.Errorf("SET SELECTTYPES: no selection filter here")
	}
	words := make([]string, len(types))
	for i, t := range types {
		words[i] = strings.ReplaceAll(strings.ToUpper(t), " ", "_")
	}
	off := map[string]bool{}
	for _, t := range types {
		off[t] = true
	}
	for _, v := range vals {
		neg := strings.HasPrefix(v, "-")
		w := strings.ToUpper(strings.TrimPrefix(v, "-"))
		switch w {
		case "ALL", "NONE":
			for _, t := range types {
				off[t] = w == "NONE" != neg
			}
			continue
		}
		k, err := command.Match(w, words)
		if err != nil {
			return fmt.Errorf("SET SELECTTYPES: unknown type %s", v)
		}
		for i := range words {
			if words[i] == k {
				off[types[i]] = neg
			}
		}
	}
	f := e.selFilter()
	f.offTypes = map[string]bool{}
	for t, o := range off {
		if o {
			f.offTypes[t] = true
		}
	}
	return nil
}

// setSelectLayers is SET SELECTLAYERS.
func (e *Editor) setSelectLayers(vals []string) error {
	if !e.SelectHasLayers() {
		return fmt.Errorf("SET SELECTLAYERS: no layers to select here")
	}
	all := e.SelectLayers()
	f := e.selFilter()
	off := map[int]bool{}
	for k, v := range f.offLayers {
		off[k] = v
	}
	for _, v := range vals {
		neg := strings.HasPrefix(v, "-")
		w := strings.TrimPrefix(v, "-")
		switch strings.ToUpper(w) {
		case "ALL", "NONE":
			for _, l := range all {
				off[l.Number] = strings.EqualFold(w, "NONE") != neg
			}
			continue
		}
		var ls []int
		if set, ok := e.layerSet(w); ok {
			ls = set
		} else if n, err := e.resolveLayer(w); err == nil {
			ls = []int{n}
		} else {
			return fmt.Errorf("SET SELECTLAYERS: unknown layer %s", v)
		}
		for _, l := range ls {
			off[l] = neg
		}
	}
	f.offLayers = map[int]bool{}
	for l, o := range off {
		if o {
			f.offLayers[l] = true
		}
	}
	return nil
}

// selectType is the Selection Filter type of an object.
func (e *Editor) selectType(r Ref) string {
	switch r.Kind {
	case RWire:
		w, _ := r.Obj.(*eagle.Wire)
		switch {
		case e.Kind == Board && r.Owner != nil && w != nil && w.Layer == 19:
			return "Airwire"
		case r.Owner != nil:
			if _, bus := r.Owner.(*eagle.Bus); bus {
				return "Bus Wire"
			}
			return "Wire"
		}
		return "Line"
	case RText:
		return "Text"
	case RCircle:
		return "Circle"
	case RRect:
		return "Rectangle"
	case RPolygon:
		return "Polygon Edge"
	case RFrame:
		return "Frame"
	case RHole:
		return "Hole"
	case RDimension:
		return "Dimension"
	case RPad:
		return "Pad"
	case RSmd:
		return "Smd"
	case RPin:
		return "Pin"
	case RInstance:
		return "Part"
	case RElement:
		return "Device"
	case RVia:
		return "Via"
	case RJunction:
		return "Junction"
	case RLabel:
		return "Label"
	case RAttribute:
		return "Attribute"
	case RModuleinst:
		return "Module Instance"
	case RSpline:
		return "Spline"
	}
	return ""
}

// selectableByFilter reports whether the Selection Filter lets an object
// be picked or grouped.
func (e *Editor) selectableByFilter(r Ref) bool {
	if e.selFilters == nil {
		return true
	}
	f := e.selFilters[e.selectContext()]
	if f == nil || len(f.offTypes) == 0 && len(f.offLayers) == 0 {
		return true
	}
	if t := e.selectType(r); t != "" && f.offTypes[t] {
		return false
	}
	if len(f.offLayers) > 0 {
		l := refLayer(r)
		switch o := r.Obj.(type) {
		case *eagle.Element:
			l = 1
			if o.Rot.Mirror {
				l = 16
			}
		case *eagle.Via:
			l = 18
		case *eagle.Pad:
			l = 17
		}
		if l != 0 && f.offLayers[l] {
			return false
		}
	}
	return true
}

// SelectFilterState is the filter as SET commands (for scripts and tests).
func (e *Editor) SelectFilterState() string {
	var b strings.Builder
	b.WriteString("SET SELECTTYPES NONE")
	for _, t := range e.SelectTypes() {
		if e.TypeSelectable(t) {
			b.WriteString(" " + strings.ReplaceAll(strings.ToUpper(t), " ", "_"))
		}
	}
	b.WriteString(";")
	if e.SelectHasLayers() {
		b.WriteString(" SET SELECTLAYERS NONE")
		for _, l := range e.SelectLayers() {
			if e.LayerSelectable(l.Number) {
				b.WriteString(" " + strconv.Itoa(l.Number))
			}
		}
		b.WriteString(";")
	}
	return b.String()
}
