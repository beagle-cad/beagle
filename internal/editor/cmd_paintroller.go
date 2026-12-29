package editor

import (
	"fmt"
	"reflect"
	"strings"

	"beagle/internal/command"
)

func init() {
	register("PAINTROLLER", func(e *Editor) Command { return &paintCmd{} })
}

// unpaintable are properties PAINTROLLER doesn't carry over: identities
// and wire curves.
var unpaintable = map[string]bool{"Name": true, "Text": true, "Value": true, "Part": true, "Package": true,
	"Device": true, "Gate": true, "Curve": true, "Layers": true, "Position": true, "Footprint": true, "Library": true}

// paintCmd is PAINTROLLER (source) [property..] (target)..: the first click
// picks the object whose properties are copied, later clicks the objects
// of the same type that get them; without property names, all of them.
type paintCmd struct {
	src   *Ref
	props []string // property names (upper case, spaces as "_"); nil: all
}

func propKey(name string) string { return strings.ToUpper(strings.ReplaceAll(name, " ", "_")) }

func (c *paintCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word || c.src == nil {
		return false, nil
	}
	known := false
	for _, p := range e.Properties(*c.src) {
		if !p.ReadOnly && !unpaintable[p.Name] && p.Widget != "xy" && p.Widget != "section" && strings.HasPrefix(propKey(p.Name), strings.ToUpper(t.Text)) {
			known = true
		}
	}
	if !known {
		return false, fmt.Errorf("PAINTROLLER: unknown property %s", t.Text)
	}
	c.props = append(c.props, strings.ToUpper(t.Text))
	return true, nil
}

func (c *paintCmd) Click(e *Editor, cl Click) error {
	h, ok := e.selectAt(cl)
	if !ok {
		return nil
	}
	if c.src == nil {
		r := h.Ref
		c.src = &r
		return nil
	}
	if reflect.TypeOf(h.Ref.Obj) != reflect.TypeOf(c.src.Obj) {
		return fmt.Errorf("PAINTROLLER: the target isn't the same kind of object")
	}
	values := map[string]string{}
	for _, p := range e.Properties(*c.src) {
		if p.ReadOnly || unpaintable[p.Name] || p.Widget == "xy" || p.Widget == "section" || !c.wants(p.Name) {
			continue
		}
		values[p.ID()] = p.Value
	}
	if err := e.setProperties(h.Ref, values); err != nil {
		return err
	}
	e.ratsDirty = true
	return nil
}

// wants tells whether a property was named (or none were).
func (c *paintCmd) wants(name string) bool {
	if c.props == nil {
		return true
	}
	for _, p := range c.props {
		if strings.HasPrefix(propKey(name), p) {
			return true
		}
	}
	return false
}

func (c *paintCmd) End(e *Editor) error { *c = paintCmd{}; return nil }
func (c *paintCmd) Cancel(e *Editor)    { *c = paintCmd{} }
