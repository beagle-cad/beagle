package editor

import (
	"sort"

	"beagle/internal/eagle"
)

// The data of Eagle's device editor dialogs (Attributes of, Technologies
// of).

// AttrValue is an attribute's value in a technology, and whether it is
// constant.
type AttrValue struct {
	Value    string
	Constant bool
}

// DeviceAttributeTable returns the edited variant's technologies, the
// current one, and the attributes of each (technology, then name).
func (e *Editor) DeviceAttributeTable() ([]string, string, map[string]map[string]AttrValue, error) {
	dev, err := e.currentDevice("ATTRIBUTE")
	if err != nil {
		return nil, "", nil, err
	}
	attrs := map[string]map[string]AttrValue{}
	var techs []string
	if dev.Technologies != nil {
		for _, t := range dev.Technologies.Technologies {
			techs = append(techs, t.Name)
			m := map[string]AttrValue{}
			for _, a := range t.Attributes {
				m[a.Name] = AttrValue{Value: a.Value.V, Constant: a.Constant.Or(true)}
			}
			attrs[t.Name] = m
		}
	}
	return techs, e.dev.tech, attrs, nil
}

// SetDeviceAttributeTable replaces the attributes of the edited variant's
// technologies (the Attributes dialog's OK), as one undo step.
func (e *Editor) SetDeviceAttributeTable(attrs map[string]map[string]AttrValue) error {
	dev, err := e.currentDevice("ATTRIBUTE")
	if err != nil {
		return err
	}
	if dev.Technologies == nil {
		return nil
	}
	e.Change()
	for _, t := range dev.Technologies.Technologies {
		var names []string
		for n := range attrs[t.Name] {
			names = append(names, n)
		}
		sort.Strings(names)
		t.Attributes = nil
		for _, n := range names {
			v := attrs[t.Name][n]
			a := eagle.NewAttribute()
			a.Name, a.Value = n, eagle.Some(v.Value)
			if !v.Constant {
				a.Constant = eagle.Some(false)
			}
			t.Attributes = append(t.Attributes, a)
		}
	}
	e.endOp()
	return nil
}

// DeviceTechnologies are the edited variant's technologies.
func (e *Editor) DeviceTechnologies() ([]string, error) {
	techs, _, _, err := e.DeviceAttributeTable()
	return techs, err
}
