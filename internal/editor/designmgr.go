package editor

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/scene"
)

// The Design Manager's Browser (Eagle 9.6.1's): each view is a column of
// lists, each list's rows those of the objects selected in the lists above
// it.
//   - Board: Devices (Device Sets, Devices, Items), Signals (Net Classes,
//     Signals, Items), Groups (Groups, Items).
//   - Schematic: Parts (Project Documents, Parts, Items), Nets (Project
//     Documents, Net Classes/Busses, Nets, Items), Groups (Groups,
//     Items).
// Lengths are in the grid's unit, named in the headers ("Pos. (mm)").

// DMPane is one list of a view.
type DMPane struct {
	Title   string
	Columns []string
	Rows    []DMRow
	// Total is the number of objects the list stands for ("2 of 20
	// shown": a device's items are its pads among all its primitives).
	Total int
}

// DMRow is one row: its cells, the icon of its kind (a Selection Filter
// type, or ""), its indent in a tree, the objects it selects in the
// drawing.
type DMRow struct {
	Key     string
	Cells   []string
	Icon    string
	Depth   int
	Refs    []Ref
	Default bool // selected while nothing is
	obj     any  // the object the row stands for, for the lists below
}

// DMViews are the Browser's views of the drawing.
func (e *Editor) DMViews() []string {
	switch e.Kind {
	case Board:
		return []string{"Devices", "Signals", "Groups"}
	case Schematic:
		return []string{"Parts", "Nets", "Groups"}
	}
	return nil
}

// dmUnit is the grid's unit as the headers name it and a length in it.
func (e *Editor) dmUnit() (string, func(float64) string) {
	u := e.Unit()
	div := map[string]float64{"mm": 1, "in": 25.4, "mil": 0.0254, "mic": 0.001}[u]
	if div == 0 {
		div = 1
	}
	name := map[string]string{"in": "inch"}[u]
	if name == "" {
		name = u
	}
	return name, func(mm float64) string {
		s := strconv.FormatFloat(mm/div, 'f', 4, 64)
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		if s == "-0" {
			s = "0"
		}
		return s
	}
}

// DMPanes are a view's lists; sel holds the keys selected in each list
// (rows marked Default count as selected while their list has none).
func (e *Editor) DMPanes(view string, sel []map[string]bool) []DMPane {
	var panes []DMPane
	picked := func(i int) []DMRow {
		if i >= len(panes) {
			return nil
		}
		var out []DMRow
		var s map[string]bool
		if i < len(sel) {
			s = sel[i]
		}
		for _, r := range panes[i].Rows {
			if len(s) > 0 && s[r.Key] || len(s) == 0 && r.Default {
				out = append(out, r)
			}
		}
		return out
	}
	add := func(p DMPane) { panes = append(panes, p) }
	switch view {
	case "Devices":
		add(e.dmDeviceSets())
		add(e.dmDevices(picked(0)))
		add(e.dmItems(picked(1)))
	case "Signals":
		add(e.dmClasses())
		add(e.dmSignals(picked(0)))
		add(e.dmItems(picked(1)))
	case "Parts":
		add(e.dmDocuments())
		add(e.dmParts(picked(0)))
		add(e.dmPins(picked(1)))
	case "Nets":
		add(e.dmDocuments())
		add(e.dmNetClasses(picked(0)))
		add(e.dmNets(picked(0), picked(1)))
		add(e.dmNetItems(picked(2)))
	case "Groups":
		add(e.dmGroups())
		add(e.dmGroupItems(picked(0)))
	}
	return panes
}

func yn(b bool) string { return map[bool]string{true: "yes", false: "no"}[b] }

func angleText(r eagle.Rotation) string { return strconv.FormatFloat(r.Angle, 'f', -1, 64) }

// --- board ---------------------------------------------------------------------

func (e *Editor) dmDeviceSets() DMPane {
	return DMPane{Title: "Device Sets", Columns: []string{"Device Set"}, Total: 3, Rows: []DMRow{
		{Key: "all", Cells: []string{"<All Devices>"}, Default: true},
		{Key: "bottom", Cells: []string{"<Bottom Side Devices>"}},
		{Key: "top", Cells: []string{"<Top Side Devices>"}},
	}}
}

func (e *Editor) dmDevices(sets []DMRow) DMPane {
	u, f := e.dmUnit()
	p := DMPane{Title: "Devices", Columns: []string{"Name", "Footprint", "Value", "Side", "Pins", "Locked", "Pos. (" + u + ")", "Angle"}}
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return p
	}
	want := map[string]bool{}
	for _, s := range sets {
		want[s.Key] = true
	}
	els := append([]*eagle.Element(nil), b.Elements.Elements...)
	sort.SliceStable(els, func(i, j int) bool { return NaturalLess(els[i].Name, els[j].Name) })
	p.Total = len(els)
	for _, el := range els {
		side := "Top"
		if el.Rot.Mirror {
			side = "Bottom"
		}
		if !want["all"] && !(want["top"] && side == "Top") && !(want["bottom"] && side == "Bottom") {
			continue
		}
		pins := 0
		if pk := e.elementPackage(el); pk != nil {
			for _, it := range pk.Items {
				switch it.(type) {
				case *eagle.Pad, *eagle.Smd:
					pins++
				}
			}
		}
		p.Rows = append(p.Rows, DMRow{Key: "el:" + el.Name, Refs: []Ref{{Kind: RElement, Obj: el}},
			Cells: []string{el.Name, el.Package, el.Value, side, strconv.Itoa(pins), yn(el.Locked),
				f(el.X.MM()) + " " + f(el.Y.MM()), angleText(el.Rot)}})
	}
	return p
}

// dmItems are the pads and SMDs of the devices picked, or the copper of
// the signals picked.
func (e *Editor) dmItems(from []DMRow) DMPane {
	u, f := e.dmUnit()
	p := DMPane{Title: "Items", Columns: []string{"Type", "Device", "Name", "Signal", "Layer", "Size (" + u + ")",
		"Pos. (" + u + ")", "Angle", "Length (" + u + ")"}}
	sigOf := e.contactSignals()
	for _, row := range from {
		for _, r := range row.Refs {
			switch o := r.Obj.(type) {
			case *eagle.Element:
				pk := e.elementPackage(o)
				if pk == nil {
					continue
				}
				p.Total += len(pk.Items)
				t := scene.ElementPlacement(o)
				for _, it := range pk.Items {
					switch c := it.(type) {
					case *eagle.Pad:
						at := t.Apply(pt(c.X, c.Y))
						shape := strings.ToUpper(c.Shape)
						if len(shape) > 3 {
							shape = shape[:3]
						}
						dia := "auto"
						if c.Diameter.MM() > 0 {
							dia = f(c.Diameter.MM())
						}
						p.Rows = append(p.Rows, DMRow{Key: fmt.Sprintf("pad:%s:%s", o.Name, c.Name), Icon: "Pad",
							Refs:  []Ref{{Kind: RElement, Obj: o}},
							Cells: []string{"", o.Name, c.Name, sigOf[o.Name+"/"+c.Name], "Pads", shape + "[" + dia + "]:" + f(c.Drill.MM()), f(at.X) + " " + f(at.Y), angleText(c.Rot), ""}})
					case *eagle.Smd:
						at := t.Apply(pt(c.X, c.Y))
						layer := e.layerName(c.Layer)
						if o.Rot.Mirror {
							layer = e.layerName(mirrorLayer(c.Layer))
						}
						p.Rows = append(p.Rows, DMRow{Key: fmt.Sprintf("smd:%s:%s", o.Name, c.Name), Icon: "Smd",
							Refs:  []Ref{{Kind: RElement, Obj: o}},
							Cells: []string{"", o.Name, c.Name, sigOf[o.Name+"/"+c.Name], layer, f(c.Dx.MM()) + " x " + f(c.Dy.MM()), f(at.X) + " " + f(at.Y), angleText(c.Rot), ""}})
					}
				}
			case *eagle.Signal:
				p.Total += len(o.Items)
				for i, it := range o.Items {
					key := fmt.Sprintf("sig:%s:%d", o.Name, i)
					switch c := it.(type) {
					case *eagle.Contactref:
						p.Rows = append(p.Rows, DMRow{Key: key, Icon: "Pad", Cells: []string{"", c.Element, c.Pad, o.Name, "Pads", "", "", "", ""}})
					case *eagle.Wire:
						kind := "Wire"
						if c.Layer == 19 {
							kind = "Airwire"
						}
						l := pt(c.X1, c.Y1).Dist(pt(c.X2, c.Y2))
						p.Rows = append(p.Rows, DMRow{Key: key, Icon: kind, Refs: []Ref{{Kind: RWire, Obj: c, Owner: o, Items: &o.Items}},
							Cells: []string{"", "", "", o.Name, e.layerName(c.Layer), f(c.Width.MM()),
								f(c.X1.MM()) + " " + f(c.Y1.MM()), "", f(l)}})
					case *eagle.Via:
						p.Rows = append(p.Rows, DMRow{Key: key, Icon: "Via", Refs: []Ref{{Kind: RVia, Obj: c, Owner: o, Items: &o.Items}},
							Cells: []string{"", "", "", o.Name, c.Extent, f(c.Drill.MM()), f(c.X.MM()) + " " + f(c.Y.MM()), "", ""}})
					case *eagle.Polygon:
						p.Rows = append(p.Rows, DMRow{Key: key, Icon: "Polygon Edge", Refs: []Ref{{Kind: RPolygon, Obj: c, Owner: o, Items: &o.Items}},
							Cells: []string{"", "", "", o.Name, e.layerName(c.Layer), f(c.Width.MM()), "", "", ""}})
					}
				}
			}
		}
	}
	return p
}

// contactSignals maps "element/pad" to its signal.
func (e *Editor) contactSignals() map[string]string {
	out := map[string]string{}
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return out
	}
	for _, s := range b.Signals.Signals {
		for _, it := range s.Items {
			if c, ok := it.(*eagle.Contactref); ok {
				out[c.Element+"/"+c.Pad] = s.Name
			}
		}
	}
	return out
}

func mirrorLayer(l int) int {
	switch {
	case l == 1:
		return 16
	case l == 16:
		return 1
	case l >= 21 && l <= 52 && l%2 == 1:
		return l + 1
	case l >= 22 && l <= 52 && l%2 == 0:
		return l - 1
	}
	return l
}

func (e *Editor) layerName(n int) string {
	if l := e.layerByNumber(n); l != nil {
		return l.Name
	}
	return strconv.Itoa(n)
}

func (e *Editor) dmClasses() DMPane {
	u, f := e.dmUnit()
	p := DMPane{Title: "Net Classes", Columns: []string{"Name", "Min Width \n (" + u + ")", "Min Via Drill \n (" + u + ")", "Clearance \n (" + u + ")"}}
	b := e.File.Drawing.Board
	if b == nil || b.Classes == nil {
		return p
	}
	cs := append([]*eagle.Class(nil), b.Classes.Classes...)
	sort.SliceStable(cs, func(i, j int) bool { return strings.ToLower(cs[i].Name) < strings.ToLower(cs[j].Name) })
	p.Total = len(cs)
	for _, c := range cs {
		clear := 0.0
		for _, cl := range c.Clearances {
			if cl.Class == c.Number {
				clear = cl.Value.MM()
			}
		}
		p.Rows = append(p.Rows, DMRow{Key: "class:" + strconv.Itoa(c.Number), Default: c.Number == 0,
			Cells: []string{c.Name, fmt.Sprintf("%.3f", toUnit(c.Width.MM(), f)), fmt.Sprintf("%.3f", toUnit(c.Drill.MM(), f)), fmt.Sprintf("%.3f", toUnit(clear, f))}})
	}
	return p
}

// toUnit is a length in the unit f writes, as a number.
func toUnit(mm float64, f func(float64) string) float64 {
	v, _ := strconv.ParseFloat(f(mm), 64)
	return v
}

func (e *Editor) dmSignals(classes []DMRow) DMPane {
	u, f := e.dmUnit()
	p := DMPane{Title: "Signals", Columns: []string{"Name", "Pins", "Trace (" + u + ")", "Airwire (" + u + ")", "Vias"}}
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return p
	}
	want := map[int]bool{}
	for _, c := range classes {
		n, _ := strconv.Atoi(strings.TrimPrefix(c.Key, "class:"))
		want[n] = true
	}
	ss := append([]*eagle.Signal(nil), b.Signals.Signals...)
	sort.SliceStable(ss, func(i, j int) bool { return strings.ToLower(ss[i].Name) < strings.ToLower(ss[j].Name) })
	defer func() { p.Total = len(p.Rows) }()
	for _, s := range ss {
		if !want[s.Class] {
			continue
		}
		var pins, vias int
		var trace, air float64
		for _, it := range s.Items {
			switch o := it.(type) {
			case *eagle.Contactref:
				pins++
			case *eagle.Via:
				vias++
			case *eagle.Wire:
				l := pt(o.X1, o.Y1).Dist(pt(o.X2, o.Y2))
				if o.Layer == 19 {
					air += l
				} else if o.Layer >= 1 && o.Layer <= 16 {
					trace += l
				}
			}
		}
		p.Rows = append(p.Rows, DMRow{Key: "sig:" + s.Name, Refs: []Ref{{Obj: s}},
			Cells: []string{s.Name, strconv.Itoa(pins), fmt.Sprintf("%.3f", toUnit(trace, f)), fmt.Sprintf("%.3f", toUnit(air, f)), strconv.Itoa(vias)}})
	}
	p.Total = len(p.Rows)
	return p
}

// --- schematic -------------------------------------------------------------------

func (e *Editor) dmDocuments() DMPane {
	p := DMPane{Title: "Project Documents", Columns: []string{"Name", "Type"}, Total: 1}
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return p
	}
	n := len(s.Sheets.Sheets)
	p.Rows = append(p.Rows, DMRow{Key: "all", Cells: []string{"All Sheets", ""}})
	for i := range s.Sheets.Sheets {
		p.Rows = append(p.Rows, DMRow{Key: "sheet:" + strconv.Itoa(i), Depth: 1, Default: i == e.Sheet,
			Cells: []string{fmt.Sprintf("Sheet %d/%d", i+1, n), "Sheet"}})
	}
	return p
}

// dmSheets are the sheets of the documents picked.
func (e *Editor) dmSheets(docs []DMRow) []int {
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return nil
	}
	var out []int
	seen := map[int]bool{}
	for _, d := range docs {
		if d.Key == "all" {
			out = nil
			for i := range s.Sheets.Sheets {
				out = append(out, i)
			}
			return out
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(d.Key, "sheet:")); err == nil && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func (e *Editor) dmParts(docs []DMRow) DMPane {
	p := DMPane{Title: "Parts", Columns: []string{"Type", "Name", "Value", "Library", "Device", "Gate", "Footprint", "Sheet", "Module"}}
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return p
	}
	for _, sh := range s.Sheets.Sheets {
		if sh.Instances != nil {
			p.Total += len(sh.Instances.Instances)
		}
	}
	for _, i := range e.dmSheets(docs) {
		sh := s.Sheets.Sheets[i]
		if sh.Instances == nil {
			continue
		}
		for _, in := range sh.Instances.Instances {
			part := e.partNamed(in.Part)
			name, value, lib, dev, pkg := in.Part, "", "", "", ""
			if part != nil {
				value, lib = part.Value.Or(""), part.Library
				dev = part.Deviceset + part.Device
				if _, ds, dv := e.partDeviceset(part); ds != nil {
					if g := ds.Gates; g != nil && len(g.Gates) > 1 {
						name = in.Part + in.Gate
					}
					if dv != nil {
						pkg = dv.Package.Or("")
					}
				}
			}
			ref := Ref{Kind: RInstance, Obj: in}
			if i != e.Sheet {
				ref = Ref{} // only the current sheet's objects are selected
			}
			row := DMRow{Key: fmt.Sprintf("inst:%d:%s:%s", i, in.Part, in.Gate), Icon: "Part", obj: in,
				Cells: []string{"Part", name, value, lib, dev, in.Gate, pkg, strconv.Itoa(i + 1), ""}}
			if ref.Obj != nil {
				row.Refs = []Ref{ref}
			}
			p.Rows = append(p.Rows, row)
		}
	}
	return p
}

func (e *Editor) dmPins(parts []DMRow) DMPane {
	p := DMPane{Title: "Items", Columns: []string{"Type", "Name", "Parent", "Value", "On Net"}}
	s := e.File.Drawing.Schematic
	if s == nil {
		return p
	}
	netOf := map[string]string{}
	if s.Sheets != nil {
		for _, sh := range s.Sheets.Sheets {
			if sh.Nets == nil {
				continue
			}
			for _, n := range sh.Nets.Nets {
				for _, sg := range n.Segments {
					for _, it := range sg.Items {
						if r, ok := it.(*eagle.Pinref); ok {
							netOf[r.Part+"/"+r.Gate+"/"+r.Pin] = n.Name
						}
					}
				}
			}
		}
	}
	for _, row := range parts {
		in, ok := row.obj.(*eagle.Instance)
		if !ok {
			continue
		}
		part := e.partNamed(in.Part)
		sym := e.instanceSymbol(in)
		if part == nil || sym == nil {
			continue
		}
		var pins []*eagle.Pin
		for _, it := range sym.Items {
			if pin, ok := it.(*eagle.Pin); ok {
				pins = append(pins, pin)
			}
		}
		sort.SliceStable(pins, func(i, j int) bool { return NaturalLess(pins[i].Name, pins[j].Name) })
		for _, pin := range pins {
			p.Total++
			p.Rows = append(p.Rows, DMRow{Key: fmt.Sprintf("pin:%s:%s:%s", in.Part, in.Gate, pin.Name), Icon: "Pin",
				Cells: []string{"Pin", pin.Name, in.Part, part.Value.Or(""), netOf[in.Part+"/"+in.Gate+"/"+pin.Name]}})
		}
	}
	return p
}

func (e *Editor) dmNetClasses(docs []DMRow) DMPane {
	p := DMPane{Title: "Net Classes/Busses", Columns: []string{"Type", "Name"}}
	s := e.File.Drawing.Schematic
	if s == nil || len(docs) == 0 {
		return p
	}
	// The classes the sheets' nets are in, as they come.
	byNum := map[int]*eagle.Class{}
	if s.Classes != nil {
		for _, c := range s.Classes.Classes {
			byNum[c.Number] = c
		}
	}
	seen := map[int]bool{}
	for _, i := range e.dmSheets(docs) {
		sh := s.Sheets.Sheets[i]
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			if c := byNum[n.Class]; c != nil && !seen[n.Class] {
				seen[n.Class] = true
				p.Rows = append(p.Rows, DMRow{Key: "class:" + strconv.Itoa(c.Number), Cells: []string{"Net Class", c.Name}})
			}
		}
	}
	for _, i := range e.dmSheets(docs) {
		sh := s.Sheets.Sheets[i]
		if sh.Busses == nil {
			continue
		}
		for _, b := range sh.Busses.Buses {
			p.Rows = append(p.Rows, DMRow{Key: "bus:" + b.Name, Icon: "Bus Wire", Cells: []string{"Bus", b.Name}})
		}
	}
	p.Total = len(p.Rows)
	return p
}

func (e *Editor) dmNets(docs, classes []DMRow) DMPane {
	p := DMPane{Title: "Nets", Columns: []string{"Type", "Name", "Sheet", "Row", "Column"}}
	s := e.File.Drawing.Schematic
	if s == nil || len(classes) == 0 {
		return p
	}
	wantClass := map[int]bool{}
	var busNets []string
	for _, c := range classes {
		if n, err := strconv.Atoi(strings.TrimPrefix(c.Key, "class:")); err == nil && strings.HasPrefix(c.Key, "class:") {
			wantClass[n] = true
		}
		if b, ok := strings.CutPrefix(c.Key, "bus:"); ok {
			busNets = append(busNets, BusMembers(b)...)
		}
	}
	inBus := map[string]bool{}
	for _, n := range busNets {
		inBus[n] = true
	}
	for _, i := range e.dmSheets(docs) {
		sh := s.Sheets.Sheets[i]
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			p.Total++
			if !wantClass[n.Class] && !inBus[n.Name] {
				continue
			}
			row := DMRow{Key: fmt.Sprintf("net:%d:%s", i, n.Name), Icon: "Wire", Cells: []string{"Net", n.Name, strconv.Itoa(i + 1), "", ""}}
			if i == e.Sheet {
				for _, sg := range n.Segments {
					for _, it := range sg.Items {
						if w, ok := it.(*eagle.Wire); ok {
							row.Refs = append(row.Refs, Ref{Kind: RWire, Obj: w, Owner: n, Seg: sg, Items: &sg.Items})
						}
					}
				}
			}
			p.Rows = append(p.Rows, row)
		}
	}
	return p
}

func (e *Editor) dmNetItems(nets []DMRow) DMPane {
	_, f := e.dmUnit()
	p := DMPane{Title: "Items", Columns: []string{"Type", "Name", "Net", "Location", "Length", "Part"}}
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return p
	}
	for _, row := range nets {
		var sheet int
		var name string
		fmt.Sscanf(strings.Replace(strings.Replace(row.Key, ":", " ", 1), ":", " ", 1), "net %d %s", &sheet, &name)
		sh := s.Sheets.Sheets[sheet]
		if sh.Nets == nil {
			continue
		}
		for _, n := range sh.Nets.Nets {
			if n.Name != name {
				continue
			}
			for si, sg := range n.Segments {
				for k, it := range sg.Items {
					key := fmt.Sprintf("%s:%d:%d", row.Key, si, k)
					p.Total++
					switch o := it.(type) {
					case *eagle.Wire:
						p.Rows = append(p.Rows, DMRow{Key: key, Icon: "Wire", Refs: []Ref{{Kind: RWire, Obj: o, Owner: n, Seg: sg, Items: &sg.Items}},
							Cells: []string{"Wire", "", n.Name, f(o.X1.MM()) + " " + f(o.Y1.MM()), f(pt(o.X1, o.Y1).Dist(pt(o.X2, o.Y2))), ""}})
					case *eagle.Label:
						p.Rows = append(p.Rows, DMRow{Key: key, Icon: "Label", Cells: []string{"Label", n.Name, n.Name, f(o.X.MM()) + " " + f(o.Y.MM()), "", ""}})
					case *eagle.Junction:
						p.Rows = append(p.Rows, DMRow{Key: key, Icon: "Junction", Cells: []string{"Junction", "", n.Name, f(o.X.MM()) + " " + f(o.Y.MM()), "", ""}})
					case *eagle.Pinref:
						p.Rows = append(p.Rows, DMRow{Key: key, Icon: "Pin", Cells: []string{"Pin", o.Pin, n.Name, "", "", o.Part}})
					}
				}
			}
		}
	}
	return p
}

// --- groups ---------------------------------------------------------------------

func (e *Editor) dmGroups() DMPane {
	p := DMPane{Title: "Groups", Columns: []string{"Name", "Selectable", "Items"}}
	sch := e.Kind == Schematic
	if sch {
		p.Columns = append(p.Columns, "Sheet(s)", "Annotations")
	}
	depth := 0
	if sch {
		p.Rows = append(p.Rows, DMRow{Key: "main", Cells: []string{"Main", "", "", "", ""}})
		depth = 1
	}
	grouped := map[any]bool{}
	for _, g := range e.persistentGroups() {
		for _, o := range e.groupMembers(*g.Name) {
			grouped[o] = true
		}
	}
	ungrouped := 0
	e.eachAllObjects(func(o any) {
		if !grouped[o] {
			ungrouped++
		}
	})
	cells := []string{"[Ungrouped]", "no", strconv.Itoa(ungrouped)}
	if sch {
		cells = append(cells, "--", "--")
	}
	p.Rows = append(p.Rows, DMRow{Key: "ungrouped", Depth: depth, Cells: cells})
	for _, g := range e.persistentGroups() {
		n := len(e.groupMembers(*g.Name))
		c := []string{*g.Name, yn(g.Selectable.Or(true)), strconv.Itoa(n)}
		if sch {
			c = append(c, "", "")
		}
		p.Rows = append(p.Rows, DMRow{Key: "group:" + *g.Name, Depth: depth, Cells: c, Refs: e.GroupRefs(*g.Name)})
	}
	p.Total = len(p.Rows)
	if sch {
		p.Total = 1
	}
	return p
}

func (e *Editor) dmGroupItems(groups []DMRow) DMPane {
	p := DMPane{Title: "Items", Columns: []string{"Type", "Name"}}
	members := map[any]bool{}
	for _, g := range groups {
		if name, ok := strings.CutPrefix(g.Key, "group:"); ok {
			for _, o := range e.groupMembers(name) {
				members[o] = true
			}
		}
	}
	e.eachObject(func(r Ref) {
		if !members[r.Obj] {
			return
		}
		p.Total++
		p.Rows = append(p.Rows, DMRow{Key: fmt.Sprintf("gi:%p", r.Obj), Icon: e.selectType(r), Refs: []Ref{r},
			Cells: []string{e.PropertiesTitle(r), e.RefName(r)}})
	})
	return p
}

// eachAllObjects calls f for the drawing's objects (the sheet's or the
// board's) a group can hold.
func (e *Editor) eachAllObjects(f func(any)) {
	e.eachObject(func(r Ref) {
		if _, attr := r.Obj.(*eagle.Attribute); !attr {
			f(r.Obj)
		}
	})
}

// RefsBounds is the extent of objects (the Design Manager's Zoom to
// selection).
func (e *Editor) RefsBounds(refs []Ref) (geom.Rect, bool) {
	r := geom.EmptyRect()
	for _, x := range refs {
		switch o := x.Obj.(type) {
		case *eagle.Signal:
			for _, it := range o.Items {
				switch c := it.(type) {
				case *eagle.Wire:
					r = r.Extend(pt(c.X1, c.Y1)).Extend(pt(c.X2, c.Y2))
				case *eagle.Via:
					r = r.Extend(pt(c.X, c.Y))
				}
			}
		case *eagle.Wire:
			r = r.Extend(pt(o.X1, o.Y1)).Extend(pt(o.X2, o.Y2))
		default:
			r = r.Extend(refOrigin(x))
		}
	}
	if r.Empty() {
		return r, false
	}
	if r.Max.X-r.Min.X < 2 {
		c := (r.Min.X + r.Max.X) / 2
		r.Min.X, r.Max.X = c-1, c+1
	}
	if r.Max.Y-r.Min.Y < 2 {
		c := (r.Min.Y + r.Max.Y) / 2
		r.Min.Y, r.Max.Y = c-1, c+1
	}
	return r, true
}

// DMSelect makes the objects of rows the selection; a signal's are its
// wires, vias and polygons.
func (e *Editor) DMSelect(rows []DMRow) {
	var refs []Ref
	for _, row := range rows {
		for _, r := range row.Refs {
			if s, ok := r.Obj.(*eagle.Signal); ok {
				for _, it := range s.Items {
					switch c := it.(type) {
					case *eagle.Wire:
						refs = append(refs, Ref{Kind: RWire, Obj: c, Owner: s, Items: &s.Items})
					case *eagle.Via:
						refs = append(refs, Ref{Kind: RVia, Obj: c, Owner: s, Items: &s.Items})
					case *eagle.Polygon:
						refs = append(refs, Ref{Kind: RPolygon, Obj: c, Owner: s, Items: &s.Items})
					}
				}
				continue
			}
			refs = append(refs, r)
		}
	}
	e.SelectRefs(refs)
}

// SavedFilters are the drawing's saved filters (name, expression), then
// those saved in the settings.
func (e *Editor) SavedFilters() [][2]string {
	var out [][2]string
	if fs := e.File.Drawing.Filters; fs != nil {
		for _, f := range fs.Filters {
			out = append(out, [2]string{f.Name, f.Expression})
		}
	}
	names := make([]string, 0, len(GlobalFilters))
	for n := range GlobalFilters {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		out = append(out, [2]string{n, GlobalFilters[n]})
	}
	return out
}

// SaveFilter keeps a filter in the drawing (In Design) or the settings
// (Globally); one of the same name is replaced. The expression must be
// valid.
func (e *Editor) SaveFilter(name, expr string, global bool) error {
	if _, err := e.parseFilter(expr); err != nil {
		return fmt.Errorf("Invalid Expression")
	}
	if global {
		GlobalFilters[name] = expr
		return nil
	}
	e.Change()
	d := e.File.Drawing
	if d.Filters == nil {
		d.Filters = eagle.NewFilters()
	}
	for _, f := range d.Filters.Filters {
		if strings.EqualFold(f.Name, name) {
			f.Expression = expr
			return nil
		}
	}
	f := eagle.NewFilter()
	f.Name, f.Expression = name, expr
	d.Filters.Filters = append(d.Filters.Filters, f)
	return nil
}

// GroupNames are the drawing's persistent groups.
func (e *Editor) GroupNames() []string {
	var out []string
	for _, g := range e.persistentGroups() {
		out = append(out, *g.Name)
	}
	return out
}

// EditGroupRefs adds objects to a persistent group or takes them out
// (the Groups view's Add To and Remove From; EDITGROUP by objects).
func (e *Editor) EditGroupRefs(refs []Ref, group string, add bool) error {
	g, err := e.namedGroup(group)
	if err != nil {
		return err
	}
	e.Change()
	defer e.endOp()
	for _, r := range refs {
		if r.Obj == g.Obj {
			continue
		}
		gr := grouprefsOf(r.Obj)
		if gr == nil {
			continue
		}
		if add {
			addRef(gr, group)
		} else {
			removeRef(gr, group)
		}
	}
	return nil
}

// ClearGroup takes every member out of a group (the group stays).
func (e *Editor) ClearGroup(group string) error {
	if _, err := e.namedGroup(group); err != nil {
		return err
	}
	e.Change()
	defer e.endOp()
	for _, m := range e.groupMembers(group) {
		if gr := grouprefsOf(m); gr != nil {
			removeRef(gr, group)
		}
	}
	return nil
}

// GroupRefs are a group's members on the current sheet (or the board).
func (e *Editor) GroupRefs(group string) []Ref {
	members := map[any]bool{}
	for _, o := range e.groupMembers(group) {
		members[o] = true
	}
	var out []Ref
	e.eachObject(func(r Ref) {
		if members[r.Obj] {
			out = append(out, r)
		}
	})
	return out
}
