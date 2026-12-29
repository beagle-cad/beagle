package scene

import (
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/hier"
)

// Module instance drawing (hierarchical schematics), measured against
// Eagle's exports: the instance is a frame of the module's size centered
// on its origin, with each port a line from the frame out to its
// connection point, arrows showing the direction of in, out and io
// ports, and the port's name inside the frame.
var (
	// LayerModules is the layer of module instance frames and ports.
	LayerModules = 90
	// ModuleFrameWidth is the line width of a module instance's frame.
	ModuleFrameWidth = 0.8128
	// PortLength is the length of a port line outside the frame.
	PortLength = 5.08
	// PortWidth is the line width of ports and their arrows.
	PortWidth = 0.1524
	// BusPortWidth is the line width of bus ports (their arrows are
	// PortWidth wide).
	BusPortWidth = 0.762
	// PortNameSize is the text size of port names; PortNameInset is the
	// distance of the names from the frame.
	PortNameSize  = 1.524
	PortNameInset = 0.635
	// PortArrowTip is the distance of an arrow's tip from the end it
	// points to (the frame for inputs, the connection point for outputs);
	// PortArrowLength and PortArrowHalf size its wings.
	PortArrowTip    = 0.762
	PortArrowLength = 1.27
	PortArrowHalf   = 0.508
)

// findModule returns a schematic's module by name.
func findModule(sch *eagle.Schematic, name string) *eagle.Module {
	if sch == nil || sch.Modules == nil {
		return nil
	}
	for _, m := range sch.Modules.Modules {
		if strings.EqualFold(m.Name, name) {
			return m
		}
	}
	return nil
}

// addModuleinsts draws the module instances of a sheet.
func addModuleinsts(s *Scene, sch *eagle.Schematic, sh *eagle.Sheet) {
	if sh.Moduleinsts == nil {
		return
	}
	for _, mi := range sh.Moduleinsts.Moduleinsts {
		if m := findModule(sch, mi.Module); m != nil {
			addModuleinst(s, mi, m)
		}
	}
}

// ModulePortPoint is a port's connection point in the frame of an
// instance (origin at the frame's center, unrotated).
func ModulePortPoint(m *eagle.Module, p *eagle.Port) geom.Pt {
	hw, hh, c := m.Dx.MM()/2, m.Dy.MM()/2, p.Coord.MM()
	switch strings.ToLower(p.Side) {
	case "left":
		return geom.Pt{X: -hw - PortLength, Y: c}
	case "right":
		return geom.Pt{X: hw + PortLength, Y: c}
	case "top":
		return geom.Pt{X: c, Y: hh + PortLength}
	default:
		return geom.Pt{X: c, Y: -hh - PortLength}
	}
}

func addModuleinst(s *Scene, mi *eagle.Moduleinst, m *eagle.Module) {
	t := placement(mi.X, mi.Y, mi.Rot)
	hw, hh := m.Dx.MM()/2, m.Dy.MM()/2
	p := func(x, y float64) geom.Pt { return t.Apply(geom.Pt{X: x, Y: y}) }
	c := []geom.Pt{p(-hw, -hh), p(hw, -hh), p(hw, hh), p(-hw, hh)}
	var frame geom.Shape
	for i := range c {
		frame = append(frame, geom.Capsule(c[i], c[(i+1)%4], ModuleFrameWidth))
	}
	s.add(Item{Layer: LayerModules, Shape: frame, Ref: mi, Owner: mi})
	if m.Ports != nil {
		for _, port := range m.Ports.Ports {
			addPort(s, mi, m, port, t)
		}
	}
	for _, a := range mi.Attributes {
		if !a.X.Set || !a.Layer.Set || a.Display == "off" {
			continue
		}
		val := a.Value.Or("")
		if strings.EqualFold(a.Name, "NAME") {
			val = mi.Name
		}
		switch a.Display {
		case "name":
			val = a.Name
		case "both":
			val = a.Name + "=" + val
		}
		spec := TextSpec{
			Value: val, Font: a.Font.Or("proportional"), Size: a.Size.Or(0).MM(),
			Ratio: a.Ratio.Or(8), Distance: 50, Align: a.Align, Spin: a.Rot.Spin,
			Place: placement(a.X.V, a.Y.Or(0), a.Rot),
		}
		sh, _ := s.text(spec)
		s.add(Item{Layer: a.Layer.V, Shape: sh, Ref: a, Owner: mi})
	}
}

// addPort draws a port of an instance: its line, direction arrows,
// connection point marker and name.
func addPort(s *Scene, mi *eagle.Moduleinst, m *eagle.Module, port *eagle.Port, t geom.Xform) {
	hw, hh, c := m.Dx.MM()/2, m.Dy.MM()/2, port.Coord.MM()
	// The port in its own frame: x runs from the frame (0) outward to the
	// connection point (PortLength), y along the side.
	var local geom.Xform
	var nameAt geom.Pt
	var align string
	var rot float64
	switch strings.ToLower(port.Side) {
	case "left":
		local = geom.Placement(-hw, c, false, 180)
		nameAt, align = geom.Pt{X: -hw + PortNameInset, Y: c}, "center-left"
	case "right":
		local = geom.Placement(hw, c, false, 0)
		nameAt, align = geom.Pt{X: hw - PortNameInset, Y: c}, "center-right"
	case "top":
		local = geom.Placement(c, hh, false, 90)
		nameAt, align, rot = geom.Pt{X: c, Y: hh - PortNameInset}, "center-right", 90
	default:
		local = geom.Placement(c, -hh, false, 270)
		nameAt, align, rot = geom.Pt{X: c, Y: -hh + PortNameInset}, "center-left", 90
	}
	pl := local.Then(t)
	q := func(x, y float64) geom.Pt { return pl.Apply(geom.Pt{X: x, Y: y}) }
	// Bus ports are drawn as wide as a bus; their (thin) arrow wings are
	// moved apart by half that width, so that they end on the line's edges.
	line, off := PortWidth, 0.0
	if hier.IsBusPort(port.Name) {
		line, off = BusPortWidth, BusPortWidth/2
	}
	shape := geom.Shape{geom.Capsule(q(0, 0), q(PortLength, 0), line)}
	// An arrow pointing inward (tip near the frame) or outward (tip near
	// the connection point).
	arrow := func(tip, dir float64) {
		back := tip - dir*PortArrowLength
		shape = append(shape,
			geom.Capsule(q(back, PortArrowHalf+off), q(tip, off), PortWidth),
			geom.Capsule(q(back, -PortArrowHalf-off), q(tip, -off), PortWidth))
	}
	switch port.Direction {
	case "in":
		arrow(PortArrowTip, -1)
	case "out":
		arrow(PortLength-PortArrowTip, 1)
	case "io", "":
		arrow(PortArrowTip, -1)
		arrow(PortLength-PortArrowTip, 1)
	}
	s.add(Item{Layer: LayerModules, Shape: shape, Ref: port, Owner: mi})
	// Connection point marker on the Pins layer.
	s.add(Item{Layer: LayerPins, Shape: geom.Ring(q(PortLength, 0), 0.4, 0.1), Ref: port, Owner: mi})
	spec := TextSpec{
		Value: port.Name, Font: "proportional", Size: PortNameSize, Ratio: 8, Distance: 50,
		Align: align,
		Place: geom.Placement(nameAt.X, nameAt.Y, false, rot).Then(t),
	}
	sh, _ := s.text(spec)
	s.add(Item{Layer: LayerNames, Shape: sh, Ref: port, Owner: mi})
}
