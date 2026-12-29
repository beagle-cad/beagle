package editor

import "beagle/internal/eagle"

// Prompter is implemented by UIs that can ask for a line of text (Eagle's
// small Name, Value and Text dialogs). The UI calls done with the text
// when the user confirms; nothing happens on Cancel.
type Prompter interface {
	Prompt(title, label, initial string, done func(string) error)
}

// prompt asks through the UI; it reports false without one.
func (e *Editor) prompt(title, label, initial string, done func(string) error) bool {
	p, ok := e.UI.(Prompter)
	if !ok {
		return false
	}
	p.Prompt(title, label, initial, func(v string) error {
		defer e.endOp()
		return done(v)
	})
	return true
}

// GroupNamer is implemented by UIs with Eagle's New Group dialog (Name,
// Selectable): NEWGROUP without a name opens it (Eagle's context menu entry
// New Group and the Design Manager's).
type GroupNamer interface {
	PromptNewGroup(done func(name string, selectable bool) error)
}

// nameOf is the name NAME shows for an object ("" if it has none).
func nameOf(r Ref) string {
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		return o.Part
	case *eagle.Element:
		return o.Name
	case *eagle.Pad:
		return o.Name
	case *eagle.Smd:
		return o.Name
	case *eagle.Pin:
		return o.Name
	case *eagle.Gate:
		return o.Name
	}
	switch o := r.Owner.(type) {
	case *eagle.Net:
		return o.Name
	case *eagle.Bus:
		return o.Name
	case *eagle.Signal:
		return o.Name
	}
	return ""
}

// valueOf is a part's or element's value.
func (e *Editor) valueOf(r Ref) string {
	switch o := r.Obj.(type) {
	case *eagle.Instance:
		if p := e.partNamed(o.Part); p != nil {
			return p.Value.Or("")
		}
	case *eagle.Element:
		return o.Value
	}
	return ""
}
