package editor

import (
	"strings"

	"beagle/internal/command"
	"beagle/internal/eagle"
)

// Highlight is what SHOW highlights: drawing objects (instances, elements,
// wires, labels...) and board contacts (element and pad names).
type Highlight struct {
	Objs     []any
	Contacts [][2]string
}

// Empty reports whether nothing is highlighted.
func (h Highlight) Empty() bool { return len(h.Objs) == 0 && len(h.Contacts) == 0 }

type showCmd struct {
	started bool
	label   string // the object shown last, named before the prompt
}

func (c *showCmd) begin(e *Editor) {
	if !c.started {
		c.started = true
		e.clearHighlight()
	}
}

func (e *Editor) clearHighlight() {
	for _, x := range e.editors() {
		x.Highlight = Highlight{}
		x.rev++
	}
}

func (c *showCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.begin(e)
	if !e.showName(t.Text) {
		e.msg("SHOW: %s not found", t.Text)
	}
	return true, nil
}

func (c *showCmd) Click(e *Editor, cl Click) error {
	c.started = true
	if cl.Right {
		c.label = "" // Eagle's right click leaves the plain prompt
		return nil
	}
	h, ok := e.selectAt(cl)
	if !ok {
		return nil
	}
	// As in Eagle: a click shows the object alone (in the schematic and
	// the board); Ctrl+click adds it, or takes it away if it is shown.
	if !cl.Ctrl {
		e.clearHighlight()
		e.showHit(h)
	} else {
		e.toggleShow(func() { e.showHit(h) })
	}
	e.msg("%s", describe(h.Ref))
	c.label = e.ObjectLabel(h.Ref)
	return nil
}

// StatusPrompt names the object shown last before SHOW's prompt, as
// Eagle's ("Element: P1, ... Left-click to select object to show (or type
// object name)").
func (c *showCmd) StatusPrompt(e *Editor) string {
	if c.label == "" {
		return ""
	}
	return c.label + " " + firstPrompts["SHOW"]
}

// showHit highlights a clicked object: a part, a net or signal (in both
// drawings), a bus, or the object alone.
func (e *Editor) showHit(h Hit) {
	switch o := h.Obj.(type) {
	case *eagle.Instance:
		e.showPart(o.Part)
	case *eagle.Element:
		e.showPart(o.Name)
	default:
		switch ow := h.Owner.(type) {
		case *eagle.Net:
			e.showNet(ow.Name)
		case *eagle.Signal:
			e.showNet(ow.Name)
		case *eagle.Bus:
			e.addHighlight(ow)
		default:
			e.Highlight.Objs = append(e.Highlight.Objs, h.Obj)
		}
	}
}

func (c *showCmd) End(e *Editor) error { c.started = false; return nil }

// showName highlights a part, element, net or signal by name.
func (e *Editor) showName(name string) bool {
	if e.partByName(name) != nil || e.elementByName(name) != nil {
		e.showPart(name)
		return true
	}
	if e.netNamed(name) || e.signalNamed(name) != nil {
		e.showNet(name)
		return true
	}
	return false
}

// showPart highlights a part's gates and, cross-probing, its element.
func (e *Editor) showPart(name string) {
	for _, x := range e.editors() {
		switch x.Kind {
		case Schematic:
			for _, sh := range x.File.Drawing.Schematic.Sheets.Sheets {
				if sh.Instances == nil {
					continue
				}
				for _, in := range sh.Instances.Instances {
					if strings.EqualFold(in.Part, name) {
						x.Highlight.Objs = append(x.Highlight.Objs, in)
					}
				}
			}
		case Board:
			if el := x.elementByName(name); el != nil {
				x.Highlight.Objs = append(x.Highlight.Objs, el)
			}
		}
		x.rev++
	}
}

// showNet highlights a net (its wires, labels and junctions on all
// sheets) and, cross-probing, the signal of the same name.
func (e *Editor) showNet(name string) {
	for _, x := range e.editors() {
		switch x.Kind {
		case Schematic:
			for _, sh := range x.File.Drawing.Schematic.Sheets.Sheets {
				if sh.Nets == nil {
					continue
				}
				for _, n := range sh.Nets.Nets {
					if strings.EqualFold(n.Name, name) {
						x.addHighlight(n)
					}
				}
			}
		case Board:
			if s := x.signalNamed(name); s != nil {
				x.addHighlight(s)
			}
		}
		x.rev++
	}
}

// addHighlight adds the drawn objects of a net, bus or signal.
func (e *Editor) addHighlight(owner any) {
	add := func(items []eagle.Elem) {
		for _, it := range items {
			switch o := it.(type) {
			case *eagle.Contactref:
				e.Highlight.Contacts = append(e.Highlight.Contacts, [2]string{o.Element, o.Pad})
			case *eagle.Pinref:
			default:
				e.Highlight.Objs = append(e.Highlight.Objs, it)
			}
		}
	}
	switch o := owner.(type) {
	case *eagle.Net:
		for _, s := range o.Segments {
			add(s.Items)
		}
	case *eagle.Bus:
		for _, s := range o.Segments {
			add(s.Items)
		}
	case *eagle.Signal:
		add(o.Items)
	}
}

func (e *Editor) netNamed(name string) bool {
	s := e.File.Drawing.Schematic
	if s == nil || s.Sheets == nil {
		return false
	}
	for _, sh := range s.Sheets.Sheets {
		if netOnSheet(sh, name) != nil {
			return true
		}
	}
	return false
}

func (e *Editor) signalNamed(name string) *eagle.Signal {
	b := e.File.Drawing.Board
	if b == nil || b.Signals == nil {
		return nil
	}
	for _, s := range b.Signals.Signals {
		if strings.EqualFold(s.Name, name) {
			return s
		}
	}
	return nil
}

// toggleShow applies a show to the highlights of both drawings: its
// objects are added, or taken away if they are all shown already
// (Ctrl+click).
func (e *Editor) toggleShow(show func()) {
	eds := e.editors()
	old := make([]Highlight, len(eds))
	for i, x := range eds {
		old[i] = x.Highlight
		x.Highlight = Highlight{}
	}
	show()
	shown := true
	for i, x := range eds {
		in := map[any]bool{}
		for _, o := range old[i].Objs {
			in[o] = true
		}
		for _, o := range x.Highlight.Objs {
			shown = shown && in[o]
		}
	}
	for i, x := range eds {
		add := x.Highlight
		if shown {
			drop := map[any]bool{}
			for _, o := range add.Objs {
				drop[o] = true
			}
			var keep []any
			for _, o := range old[i].Objs {
				if !drop[o] {
					keep = append(keep, o)
				}
			}
			x.Highlight = Highlight{Objs: keep, Contacts: old[i].Contacts}
		} else {
			x.Highlight = Highlight{Objs: append(old[i].Objs, add.Objs...), Contacts: append(old[i].Contacts, add.Contacts...)}
		}
		x.rev++
	}
}
