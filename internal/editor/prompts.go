package editor

import (
	"fmt"

	"beagle/internal/eagle"
)

// StatusPrompter is implemented by commands whose status bar prompt depends on
// their state (MOVE with an object attached, ROUTE while routing).
// StatusPrompt returns "" for the command's first prompt.
type StatusPrompter interface {
	StatusPrompt(e *Editor) string
}

// Prompt is the status bar's guidance for the active command, as Eagle
// words it: the command's own for its state,
// else its first prompt, else its description.
func (e *Editor) Prompt() string {
	if q := e.questionPrompt(); q != "" {
		return q
	}
	if e.promptCleared {
		return "" // after an error, as Eagle's status line
	}
	return e.rawPrompt()
}

// rawPrompt is the prompt for the command's state (Prompt without the
// question and the empty status after an error).
func (e *Editor) rawPrompt() string {
	name := e.Active()
	if name == "" {
		// No command: Eagle's idle mouse groups ("Left-click & drag to
		// define group ...").
		if e.Kind == Board || e.Kind == Schematic {
			return firstPrompts["GROUP"]
		}
		return ""
	}
	if p, ok := e.active.(StatusPrompter); ok {
		if s := p.StatusPrompt(e); s != "" {
			return s
		}
	}
	if s := firstPrompt(name, e.Kind); s != "" {
		return s
	}
	return Describe(name)
}

// ObjectLabel names an object as Eagle's status bar does: "Element: R1,
// AXIAL10, synth-parts, Value: 10k", "Part: " and its name, device,
// library and package, "Signal: GND, Class: 2 ground, Via: 1-16",
// "Signal: GND, Class: 2 ground" for a signal's wire, "Net: GND, Class: 2
// ground" for a net's wire, label or junction.
func (e *Editor) ObjectLabel(r Ref) string {
	switch o := r.Obj.(type) {
	case *eagle.Element:
		return fmt.Sprintf("Element: %s, %s, %s, Value: %s", o.Name, o.Package, o.Library, o.Value)
	case *eagle.Smd:
		if el, ok := r.Owner.(*eagle.Element); ok {
			return fmt.Sprintf("Element: %s, Smd: %s", el.Name, o.Name)
		}
	case *eagle.Pad:
		if el, ok := r.Owner.(*eagle.Element); ok {
			return fmt.Sprintf("Element: %s, Pad: %s", el.Name, o.Name) // worded after the SMD's
		}
	case *eagle.Instance:
		if p := e.partByName(o.Part); p != nil {
			pkg := ""
			if _, _, dv := e.partDeviceset(p); dv != nil {
				pkg = dv.Package.V
			}
			return fmt.Sprintf("Part: %s, %s, %s, %s", p.Name, p.Device, p.Library, pkg)
		}
	}
	if s, ok := r.Owner.(*eagle.Signal); ok {
		label := fmt.Sprintf("Signal: %s, Class: %s", s.Name, e.classLabel(s.Class))
		if v, ok := r.Obj.(*eagle.Via); ok {
			label += ", Via: " + v.Extent
		}
		return label
	}
	if n, ok := r.Owner.(*eagle.Net); ok {
		return fmt.Sprintf("Net: %s, Class: %s", n.Name, e.classLabel(n.Class))
	}
	return ""
}

// classLabel is a net class as Eagle names it in the status bar: "1 PWR".
func (e *Editor) classLabel(n int) string {
	for _, c := range e.netClasses() {
		if c.Number == n {
			return fmt.Sprintf("%d %s", n, c.Name)
		}
	}
	return fmt.Sprintf("%d", n)
}
