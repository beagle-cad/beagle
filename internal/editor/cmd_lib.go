package editor

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
	"beagle/internal/geom"
)

func init() {
	register("PAD", func(e *Editor) Command { return &padCmd{} })
	register("SMD", func(e *Editor) Command { return &smdCmd{} })
	register("PIN", func(e *Editor) Command { return &pinCmd{} })
}

// nextName returns the name after s, as Eagle numbers new pads and pins:
// trailing digits count up ("X1" -> "X2"), a trailing letter goes to the
// next letter ("B" -> "C"), anything else gets "1" appended.
func nextName(s string) string {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	if i < len(s) {
		n, _ := strconv.Atoi(s[i:])
		return s[:i] + strconv.Itoa(n+1)
	}
	if i > 0 {
		c := s[i-1]
		if (c >= 'A' && c < 'Z') || (c >= 'a' && c < 'z') {
			return s[:i-1] + string(c+1)
		}
	}
	return s + "1"
}

// uniqueName picks the name for a new pad, SMD or pin: the given one, or
// one derived from the last name used, skipping names that exist. As in
// Eagle, a last name ending in digits restarts at the lowest free number
// ("X5" -> "X1"), one ending in a letter is tried itself and then counts
// on ("A" -> "B"), and anything else falls back to "P$1".
func (e *Editor) uniqueName(given string, last *string, exists func(string) bool) string {
	name := given
	if name == "" {
		name = "P$1"
		if l := *last; l != "" {
			i := len(l)
			for i > 0 && l[i-1] >= '0' && l[i-1] <= '9' {
				i--
			}
			switch c := l[len(l)-1]; {
			case i < len(l):
				name = l[:i] + "1"
			case (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z'):
				name = l
			}
		}
		for exists(name) {
			name = nextName(name)
		}
	}
	*last = name
	return name
}

// contactExists reports whether the edited package has a pad or SMD of
// that name.
func (e *Editor) contactExists(name string) bool {
	p := e.libPackage()
	if p == nil {
		return false
	}
	for _, it := range p.Items {
		switch o := it.(type) {
		case *eagle.Pad:
			if strings.EqualFold(o.Name, name) {
				return true
			}
		case *eagle.Smd:
			if strings.EqualFold(o.Name, name) {
				return true
			}
		}
	}
	return false
}

func (e *Editor) pinExists(name string) bool {
	s := e.libSymbol()
	if s == nil {
		return false
	}
	for _, it := range s.Items {
		if p, ok := it.(*eagle.Pin); ok && strings.EqualFold(p.Name, name) {
			return true
		}
	}
	return false
}

// --- PAD ---------------------------------------------------------------------

// padCmd is PAD [diameter] [shape] [orientation] [flags] ['name'] •..
type padCmd struct {
	rot                    eagle.Rotation
	name                   string
	noStop, noTherm, first bool
}

func (c *padCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.String {
		c.name = t.Text
		return true, nil
	}
	if t.Kind != command.Word {
		return false, nil
	}
	if command.IsNumber(t.Text) {
		n, err := command.ParseNumber(t.Text)
		if err != nil {
			return true, err
		}
		e.Params.Diameter = coord(e.ToMM(n))
		return true, nil
	}
	if r, ok := rotationParam(t); ok {
		c.rot = r
		return true, nil
	}
	w, err := command.Match(t.Text, []string{"SQUARE", "ROUND", "OCTAGON", "LONG", "OFFSET", "NOSTOP", "NOTHERMALS", "FIRST"})
	if err != nil {
		return false, nil
	}
	switch w {
	case "NOSTOP":
		c.noStop = true
	case "NOTHERMALS":
		c.noTherm = true
	case "FIRST":
		c.first = true
	default:
		e.Params.PadShape = strings.ToLower(w)
	}
	return true, nil
}

func (c *padCmd) Click(e *Editor, cl Click) error {
	p := e.libPackage()
	if p == nil {
		return errors.New("PAD: only in a package")
	}
	if n, ok := blockingContact(p, cl.At, false); ok {
		return fmt.Errorf("Can't place pad %s on pad %s!", c.name, n)
	}
	e.Change()
	pad := eagle.NewPad()
	pad.Name = e.uniqueName(c.name, &e.Params.lastContact, e.contactExists)
	pad.X, pad.Y = coord(cl.At.X), coord(cl.At.Y)
	pad.Drill = e.Params.Drill
	pad.Diameter = e.Params.Diameter
	pad.Shape = e.Params.PadShape
	pad.Rot = c.rot
	e.Params.padRot = c.rot
	pad.Stop, pad.Thermals, pad.First = !c.noStop, !c.noTherm, c.first
	p.Items = append(p.Items, pad)
	c.name, c.noStop, c.noTherm, c.first = "", false, false, false
	return nil
}

func (c *padCmd) End(e *Editor) error {
	*c = padCmd{}
	return nil
}

// --- SMD ---------------------------------------------------------------------

// smdCmd is SMD [x_width y_width] [-roundness] [orientation] [flags]
// ['name'] •..
type smdCmd struct {
	rot                      eagle.Rotation
	name                     string
	sizes                    int
	noStop, noTherm, noCream bool
}

func (c *smdCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.String {
		c.name = t.Text
		return true, nil
	}
	if t.Kind != command.Word {
		return false, nil
	}
	if command.IsNumber(t.Text) {
		n, err := command.ParseNumber(t.Text)
		if err != nil {
			return true, err
		}
		if strings.HasPrefix(t.Text, "-") {
			e.Params.Roundness = int(-n.Value)
			return true, nil
		}
		v := coord(e.ToMM(n))
		if c.sizes%2 == 0 {
			e.Params.SmdDx, e.Params.SmdDy = v, v
		} else {
			e.Params.SmdDy = v
		}
		c.sizes++
		return true, nil
	}
	if r, ok := rotationParam(t); ok {
		c.rot = r
		return true, nil
	}
	w, err := command.Match(t.Text, []string{"NOSTOP", "NOTHERMALS", "NOCREAM"})
	if err != nil {
		return false, nil
	}
	switch w {
	case "NOSTOP":
		c.noStop = true
	case "NOTHERMALS":
		c.noTherm = true
	case "NOCREAM":
		c.noCream = true
	}
	return true, nil
}

func (c *smdCmd) Click(e *Editor, cl Click) error {
	p := e.libPackage()
	if p == nil {
		return errors.New("SMD: only in a package")
	}
	if n, ok := blockingContact(p, cl.At, true); ok {
		return fmt.Errorf("Can't place smd %s on pad %s!", c.name, n)
	}
	e.Change()
	s := eagle.NewSmd()
	s.Name = e.uniqueName(c.name, &e.Params.lastContact, e.contactExists)
	s.X, s.Y = coord(cl.At.X), coord(cl.At.Y)
	s.Dx, s.Dy = e.Params.SmdDx, e.Params.SmdDy
	s.Layer = 1
	if e.Layer == 16 {
		s.Layer = 16
	}
	s.Roundness = e.Params.Roundness
	s.Rot = c.rot
	e.Params.smdRot = c.rot
	s.Stop, s.Thermals, s.Cream = !c.noStop, !c.noTherm, !c.noCream
	p.Items = append(p.Items, s)
	c.name, c.noStop, c.noTherm, c.noCream = "", false, false, false
	return nil
}

func (c *smdCmd) End(e *Editor) error {
	*c = smdCmd{}
	return nil
}

// blockingContact is the contact a new pad (or smd) may not be placed on:
// one at the same point. Eagle refuses a pad on a pad and an smd on a pad
// or an smd ("Can't place smd  on pad P$1!", the existing one called a pad
// either way); a pad on an smd is placed (tools/parity research-lbr-*).
func blockingContact(p *eagle.Package, at geom.Pt, smd bool) (string, bool) {
	for _, it := range p.Items {
		switch o := it.(type) {
		case *eagle.Pad:
			if pt(o.X, o.Y).Eq(at, 1e-9) {
				return o.Name, true
			}
		case *eagle.Smd:
			if smd && pt(o.X, o.Y).Eq(at, 1e-9) {
				return o.Name, true
			}
		}
	}
	return "", false
}

// --- PIN ---------------------------------------------------------------------

// pinCmd is PIN ['name'] [direction] [function] [length] [orientation]
// [visible] [swaplevel] •..
type pinCmd struct {
	rot  eagle.Rotation
	name string
}

var (
	pinDirections = []string{"NC", "IN", "OUT", "IO", "OC", "PWR", "PAS", "HIZ", "SUP"}
	pinFunctions  = []string{"NONE", "DOT", "CLK", "DOTCLK"}
	pinLengths    = []string{"POINT", "SHORT", "MIDDLE", "LONG"}
	pinVisibles   = []string{"OFF", "PAD", "PIN", "BOTH"}
)

func (c *pinCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.String {
		c.name = t.Text
		return true, nil
	}
	if t.Kind != command.Word {
		return false, nil
	}
	if n, err := strconv.Atoi(t.Text); err == nil {
		e.Params.PinSwap = n
		return true, nil
	}
	if r, ok := rotationParam(t); ok {
		c.rot = r
		return true, nil
	}
	for _, set := range []struct {
		words []string
		dst   *string
	}{{pinDirections, &e.Params.PinDir}, {pinFunctions, &e.Params.PinFunc}, {pinLengths, &e.Params.PinLength}, {pinVisibles, &e.Params.PinVis}} {
		for _, w := range set.words {
			if strings.EqualFold(t.Text, w) {
				*set.dst = strings.ToLower(w)
				return true, nil
			}
		}
	}
	return false, nil
}

func (c *pinCmd) Click(e *Editor, cl Click) error {
	s := e.libSymbol()
	if s == nil {
		return errors.New("PIN: only in a symbol")
	}
	e.Change()
	p := eagle.NewPin()
	p.Name = e.uniqueName(c.name, &e.Params.lastPin, e.pinExists)
	p.X, p.Y = coord(cl.At.X), coord(cl.At.Y)
	p.Direction = e.Params.PinDir
	p.Function = e.Params.PinFunc
	p.Length = e.Params.PinLength
	p.Visible = e.Params.PinVis
	p.Swaplevel = e.Params.PinSwap
	p.Rot = c.rot
	s.Items = append(s.Items, p)
	c.name = ""
	// Placing pins shows the Pins layer.
	if l := e.layerByNumber(93); l != nil {
		l.Visible = true
	}
	return nil
}

func (c *pinCmd) End(e *Editor) error {
	*c = pinCmd{}
	return nil
}
