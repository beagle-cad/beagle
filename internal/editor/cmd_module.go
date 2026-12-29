package editor

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/hier"
)

func init() {
	register("MODULE", func(e *Editor) Command { return &moduleCmd{} })
	register("PORT", func(e *Editor) Command { return &portCmd{} })
}

// --- MODULE --------------------------------------------------------------------

// moduleCmd places module instances:
//
//	MODULE [width height] 'module' ['prefix*'|'instance'] [+offset] [orientation] ..
//
// A module that doesn't exist is created (with the given size); a size
// given for an existing module resizes it.
type moduleCmd struct {
	nums   []float64
	module string
	prefix string
	name   string
	offset int
	rot    eagle.Rotation
	// variant is the module's assembly variant the instances select
	// ('variant@module').
	variant string
}

func (c *moduleCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	s := t.Text
	if t.Kind == command.Word {
		if c.module == "" && command.IsNumber(s) && len(c.nums) < 2 {
			n, err := command.ParseNumber(s)
			if err != nil {
				return false, err
			}
			c.nums = append(c.nums, e.ToMM(n))
			return true, nil
		}
		if c.module != "" && strings.HasPrefix(s, "+") {
			n, err := strconv.Atoi(s[1:])
			if err != nil || n < 0 {
				return false, fmt.Errorf("MODULE: bad offset %s", s)
			}
			if n%100 != 0 {
				return false, fmt.Errorf("MODULE: the offset must be a multiple of 100")
			}
			c.offset = n
			return true, nil
		}
		if r, ok := rotationParam(t); ok && c.module != "" {
			c.rot = r
			return true, nil
		}
		if c.module != "" {
			if _, err := lookupCommand(s); err == nil {
				return false, nil
			}
		}
	}
	switch {
	case c.module == "":
		if len(c.nums) == 1 {
			return false, errors.New("MODULE: give width and height")
		}
		c.module = s
		return true, c.prepare(e)
	case strings.HasSuffix(s, "*"):
		c.prefix = strings.TrimSuffix(s, "*")
	default:
		c.name = s
	}
	return true, nil
}

// prepare finds (or creates) the module and applies a given size.
func (c *moduleCmd) prepare(e *Editor) error {
	if e.Kind != Schematic {
		return errors.New("MODULE: only in a schematic")
	}
	if !validName(c.module) {
		return fmt.Errorf("MODULE: invalid module name '%s'", c.module)
	}
	if err := e.requireDefaultVariant("Module"); err != nil {
		return err
	}
	s := e.File.Drawing.Schematic
	m := hier.FindModule(s, c.module)
	if m == nil {
		var err error
		if m, c.variant, err = moduleVariant(s, c.module); err != nil {
			return err
		}
	}
	if m == nil {
		e.Change()
		m = newModule(strings.ToUpper(c.module))
		if s.Modules == nil {
			s.Modules = eagle.NewModules()
		}
		s.Modules.Modules = append(s.Modules.Modules, m)
	}
	if len(c.nums) == 2 {
		if c.nums[0] <= 0 || c.nums[1] <= 0 {
			return errors.New("MODULE: invalid size")
		}
		e.Change()
		m.Dx, m.Dy = coord(c.nums[0]), coord(c.nums[1])
	}
	c.module = m.Name
	return nil
}

func (c *moduleCmd) Click(e *Editor, cl Click) error {
	if c.module == "" {
		return errors.New("MODULE: no module given")
	}
	if cl.Right {
		if cl.Shift {
			c.rot.Angle = geom.NormDeg(c.rot.Angle - 90)
		} else {
			c.rot.Angle = geom.NormDeg(c.rot.Angle + 90)
		}
		return nil
	}
	s := e.File.Drawing.Schematic
	m := hier.FindModule(s, c.module)
	if m == nil {
		return fmt.Errorf("MODULE: no module %s", c.module)
	}
	if cur := e.curModule(); cur != nil {
		if strings.EqualFold(cur.Name, m.Name) || moduleUses(s, m, cur.Name, 0) {
			return fmt.Errorf("Can't create module instance of %s in current module %s.\nThis would lead to a cyclic dependency!", m.Name, cur.Name)
		}
		if c.offset != 0 {
			return errors.New("MODULE: offsets are only supported in the main schematic")
		}
	}
	if c.offset != 0 && e.offsetUsed(c.offset) {
		return fmt.Errorf("MODULE: offset %d is already used", c.offset)
	}
	name := strings.ToUpper(c.name)
	if name == "" {
		name = e.nextModuleinstName(m, c.prefix)
	} else if !validName(name) {
		return fmt.Errorf("MODULE: invalid name '%s'", name)
	} else if x, _ := e.moduleinstByName(name); x != nil {
		return fmt.Errorf("MODULE: module instance %s already exists", name)
	}
	e.Change()
	mi := eagle.NewModuleinst()
	mi.Name, mi.Module = name, m.Name
	mi.X, mi.Y = coord(cl.At.X), coord(cl.At.Y)
	mi.Rot = c.rot
	mi.Offset = c.offset
	mi.Modulevariant = c.variant
	a := eagle.NewAttribute()
	a.Name = "NAME"
	a.X, a.Y = eagle.Some(mi.X), eagle.Some(mi.Y)
	a.Size, a.Layer = eagle.Some(eagle.FromMM(2.032)), eagle.Some(95)
	a.Rot = c.rot
	a.Align = "bottom-center"
	mi.Attributes = append(mi.Attributes, a)
	sh := e.sheet()
	if sh == nil {
		return errors.New("MODULE: no sheet")
	}
	if sh.Moduleinsts == nil {
		sh.Moduleinsts = eagle.NewModuleinsts()
	}
	sh.Moduleinsts.Moduleinsts = append(sh.Moduleinsts.Moduleinsts, mi)
	c.name, c.offset = "", 0
	return nil
}

// Middle mirrors the instance being placed.
func (c *moduleCmd) Middle(e *Editor) error { c.rot.Mirror = !c.rot.Mirror; return nil }

func (c *moduleCmd) End(e *Editor) error {
	*c = moduleCmd{}
	return nil
}

// offsetUsed reports whether an offset is taken by an instance of the main
// schematic (each offset may be used once).
func (e *Editor) offsetUsed(off int) bool {
	defer e.mainFile()()
	s := e.File.Drawing.Schematic
	if s.Sheets == nil {
		return false
	}
	for _, sh := range s.Sheets.Sheets {
		if sh.Moduleinsts == nil {
			continue
		}
		for _, mi := range sh.Moduleinsts.Moduleinsts {
			if mi.Offset == off {
				return true
			}
		}
	}
	return false
}

// --- PORT ------------------------------------------------------------------------

// portCmd adds ports to modules:
//
//	PORT 'instance' 'net' [direction] ..   (click on the instance's symbol)
//	PORT 'module' 'net' [direction] ..     (click relative to the symbol's center)
//	PORT 'module' 'net' direction|DELETE   (changes or deletes a port)
type portCmd struct {
	target, net string
	dir         string
	del         bool
}

// portDirections are the directions a port can have.
var portDirections = map[string]bool{"nc": true, "in": true, "out": true, "io": true, "oc": true, "hiz": true, "pas": true, "pwr": true}

func (c *portCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	low := strings.ToLower(t.Text)
	if t.Kind == command.Word && c.net != "" {
		switch {
		case portDirections[low]:
			c.dir = low
			e.hier.portDir = low
			return true, nil
		case low == "delete":
			c.del = true
			return true, nil
		}
		if _, err := lookupCommand(t.Text); err == nil {
			return false, nil
		}
	}
	switch {
	case c.target == "":
		c.target = t.Text
	case c.net == "":
		c.net = strings.ToUpper(t.Text)
	default:
		return false, fmt.Errorf("PORT: unexpected parameter %s", t.Text)
	}
	return true, nil
}

// resolve finds the module the port is for and the instance clicked on
// (nil for the module form).
func (c *portCmd) resolve(e *Editor) (*eagle.Module, *eagle.Moduleinst, error) {
	if e.Kind != Schematic {
		return nil, nil, errors.New("PORT: only in a schematic")
	}
	if c.target == "" || c.net == "" {
		return nil, nil, errors.New("PORT: give the module (or module instance) and the net")
	}
	for _, mi := range e.sheetModuleinsts() {
		if strings.EqualFold(mi.Name, c.target) {
			m := e.moduleOf(mi)
			if m == nil {
				return nil, nil, fmt.Errorf("PORT: no module %s", mi.Module)
			}
			return m, mi, nil
		}
	}
	if m := hier.FindModule(e.File.Drawing.Schematic, c.target); m != nil {
		return m, nil, nil
	}
	return nil, nil, fmt.Errorf("PORT: no module or module instance '%s'", c.target)
}

func (c *portCmd) Click(e *Editor, cl Click) error {
	m, mi, err := c.resolve(e)
	if err != nil {
		return err
	}
	if c.del {
		return c.End(e)
	}
	if !hier.ValidPortName(c.net) {
		return fmt.Errorf("Invalid port name: '%s'", c.net)
	}
	if hier.FindPort(m, c.net) != nil {
		return fmt.Errorf("A Port for '%s' already exists in module '%s'!", c.net, m.Name)
	}
	local := cl.At
	if mi != nil {
		local = invert(moduleinstXform(mi)).Apply(cl.At)
	}
	side, at := portSide(m, local)
	dir := c.dir
	if dir == "" {
		dir = e.hier.portDir
	}
	if dir == "" {
		dir = "io"
	}
	e.Change()
	p := eagle.NewPort()
	p.Name, p.Side, p.Coord, p.Direction = c.net, side, coord(at), dir
	if m.Ports == nil {
		m.Ports = eagle.NewPorts()
	}
	m.Ports.Ports = append(m.Ports.Ports, p)
	return nil
}

// End changes the direction of an existing port or deletes it.
func (c *portCmd) End(e *Editor) error {
	defer func() { *c = portCmd{} }()
	if c.target == "" || c.net == "" || (c.dir == "" && !c.del) {
		return nil
	}
	m, _, err := c.resolve(e)
	if err != nil {
		return err
	}
	p := hier.FindPort(m, c.net)
	if p == nil {
		if c.del {
			return fmt.Errorf("PORT: no port '%s' in module '%s'", c.net, m.Name)
		}
		return nil
	}
	e.Change()
	if c.del {
		for i, x := range m.Ports.Ports {
			if x == p {
				m.Ports.Ports = append(m.Ports.Ports[:i], m.Ports.Ports[i+1:]...)
				break
			}
		}
		e.dropPortrefs(m, p.Name)
		return nil
	}
	p.Direction = c.dir
	return nil
}

// dropPortrefs removes the references to a deleted port of module m from
// every sheet that has an instance of m.
func (e *Editor) dropPortrefs(m *eagle.Module, port string) {
	defer e.mainFile()()
	s := e.File.Drawing.Schematic
	visit := func(sheets *eagle.Sheets) {
		if sheets == nil {
			return
		}
		for _, sh := range sheets.Sheets {
			if sh.Moduleinsts == nil {
				continue
			}
			insts := map[string]bool{}
			for _, mi := range sh.Moduleinsts.Moduleinsts {
				if strings.EqualFold(mi.Module, m.Name) {
					insts[mi.Name] = true
				}
			}
			dropPortrefsIn(sh, func(pr *eagle.Portref) bool {
				return insts[pr.Moduleinst] && strings.EqualFold(pr.Port, port)
			})
		}
	}
	visit(s.Sheets)
	if s.Modules != nil {
		for _, x := range s.Modules.Modules {
			visit(x.Sheets)
		}
	}
}
