package editor

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"beagle/internal/eagle"
)

// propList builds an object's Properties the way Eagle's dialog shows
// them: its fields in Eagle's order and with Eagle's names, sections
// ("Signal", "Net") and widgets (two coordinates, check boxes, a layer
// combo, multi-line text).
type propList struct {
	e  *Editor
	ps []Property
}

func (l *propList) add(p Property) { l.ps = append(l.ps, p) }

// section starts a section of the dialog ("Signal").
func (l *propList) section(name string) {
	l.add(Property{Name: name, Widget: "section", ReadOnly: true})
}

// ro is a read-only field.
func (l *propList) ro(name, value string) { l.add(Property{Name: name, Value: value, ReadOnly: true}) }

// xy is a point as two fields.
func (l *propList) xy(name string, x, y *eagle.Coord) {
	e := l.e
	l.add(Property{Name: name, Value: e.length(*x) + " " + e.length(*y), Widget: "xy", set: func(e *Editor, v string) error {
		f := strings.Fields(v)
		if len(f) != 2 {
			return fmt.Errorf("%s: %q is not two coordinates", name, v)
		}
		nx, err := e.parseLength(f[0])
		if err != nil {
			return err
		}
		ny, err := e.parseLength(f[1])
		if err != nil {
			return err
		}
		*x, *y = nx, ny
		return nil
	}})
}

// length is a length in the grid unit, offered with choices (Eagle's
// combos); 0 shows as "auto" when auto is set.
func (l *propList) length(name string, p *eagle.Coord, auto bool, choices ...string) {
	v := l.e.length(*p)
	if auto && *p == 0 {
		v = "auto"
	}
	l.add(Property{Name: name, Value: v, Choices: choices, Widget: "combo", set: func(e *Editor, s string) error {
		if auto && strings.EqualFold(strings.TrimSpace(s), "auto") {
			*p = 0
			return nil
		}
		c, err := e.parseLength(s)
		if err == nil {
			*p = c
		}
		return err
	}})
}

// number is an integer field with a range.
func (l *propList) number(name string, p *int, lo, hi int, suffix string, choices ...string) {
	l.add(Property{Name: name, Value: strconv.Itoa(*p) + suffix, Choices: choices, Widget: "combo", set: func(e *Editor, s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), strings.TrimSpace(suffix))))
		if err != nil || n < lo || n > hi {
			return fmt.Errorf("%s: %q is not a number from %d to %d", name, s, lo, hi)
		}
		*p = n
		return nil
	}})
}

// choice is a fixed list.
func (l *propList) choice(name string, p *string, choices []string) {
	l.add(Property{Name: name, Value: *p, Choices: choices, set: func(e *Editor, v string) error { *p = v; return nil }})
}

// check is a check box.
func (l *propList) check(name string, get func() bool, set func(bool)) {
	l.add(Property{Name: name, Value: yes(get()), Choices: yesNo, Widget: "check", set: func(e *Editor, v string) error {
		set(v == "yes")
		return nil
	}})
}

func yes(b bool) string { return map[bool]string{true: "yes", false: "no"}[b] }

// layer is the layer combo ("1 Top").
func (l *propList) layer(p *int) {
	e := l.e
	var choices []string
	cur := strconv.Itoa(*p)
	if ls := e.File.Drawing.Layers; ls != nil {
		for _, x := range ls.Layers {
			s := fmt.Sprintf("%d %s", x.Number, x.Name)
			if x.Number == *p {
				cur = s
			}
			if x.Active {
				choices = append(choices, s)
			}
		}
	}
	l.add(Property{Name: "Layer", Value: cur, Choices: choices, Widget: "layer", set: func(e *Editor, v string) error {
		n, err := strconv.Atoi(strings.Fields(v + " x")[0])
		if err != nil || n < 1 || n > 255 {
			return fmt.Errorf("Layer: %q is not a layer", v)
		}
		*p = n
		return nil
	}})
}

// angle, mirror and spin edit a rotation.
func (l *propList) angle(rot *eagle.Rotation) {
	l.add(Property{Name: "Angle", Value: formatNumber(rot.Angle), Choices: []string{"0", "90", "180", "270"},
		Widget: "combo", set: func(e *Editor, v string) error {
			a, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || a < 0 || a >= 360 {
				return fmt.Errorf("Angle: %q is not an angle from 0 to 359.9", v)
			}
			rot.Angle = a
			return nil
		}})
}

func (l *propList) mirror(rot *eagle.Rotation) {
	l.check("Mirror", func() bool { return rot.Mirror }, func(b bool) { rot.Mirror = b })
}

func (l *propList) spin(rot *eagle.Rotation) {
	l.check("Spin", func() bool { return rot.Spin }, func(b bool) { rot.Spin = b })
}

// locked is Eagle's Locked check box (kept as the object's "locked"
// attribute).
func (l *propList) locked(extra *[]eagle.Attr) {
	l.check("Locked", func() bool { return attrOf(*extra, "locked") == "yes" }, func(b bool) { setExtraAttr(extra, "locked", yes(b)) })
}

func attrOf(as []eagle.Attr, name string) string {
	for _, a := range as {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

func setExtraAttr(as *[]eagle.Attr, name, value string) {
	for i, a := range *as {
		if a.Name == name {
			if value == "no" {
				*as = append((*as)[:i], (*as)[i+1:]...)
			} else {
				(*as)[i].Value = value
			}
			return
		}
	}
	if value != "no" {
		*as = append(*as, eagle.Attr{Name: name, Value: value})
	}
}

// netClass is the Net Class combo ("0 default").
func (l *propList) netClass(p *int) {
	var choices []string
	cur := strconv.Itoa(*p)
	for _, c := range l.e.netClasses() {
		s := fmt.Sprintf("%d %s", c.Number, c.Name)
		if c.Number == *p {
			cur = s
		}
		choices = append(choices, s)
	}
	// "netclass": the combo with Eagle's "..." button (the Net classes
	// dialog) beside it.
	l.add(Property{Name: "Net Class", Value: cur, Choices: choices, Widget: "netclass", set: func(e *Editor, v string) error {
		n, err := strconv.Atoi(strings.Fields(v + " x")[0])
		if err != nil {
			return fmt.Errorf("Net Class: %q is not a class", v)
		}
		*p = n
		return nil
	}})
}

// wireGeometry adds the read-only Length and Angle of a wire.
func (l *propList) wireGeometry(w *eagle.Wire) {
	a, b := pt(w.X1, w.Y1), pt(w.X2, w.Y2)
	d := b.Sub(a)
	n := command1(l.e)
	l.ro("Length", formatNumber(math.Hypot(d.X, d.Y)/n))
	ang := math.Atan2(d.Y, d.X) * 180 / math.Pi
	if ang < 0 {
		ang += 360
	}
	l.ro("Angle", formatNumber(ang))
}

// command1 is the length of one grid unit in mm.
func command1(e *Editor) float64 {
	c, _ := e.parseLength("1")
	return c.MM()
}

// netClasses lists the drawing's net classes (class 0 "default" if none).
func (e *Editor) netClasses() []*eagle.Class {
	if cp := e.classes(); cp != nil && *cp != nil && len((*cp).Classes) > 0 {
		return (*cp).Classes
	}
	return []*eagle.Class{{Number: 0, Name: "default"}}
}

// optLength is a length that may be unset.
func (l *propList) optLength(name string, p *eagle.Opt[eagle.Coord]) {
	l.optLengthOr(name, p, 0)
}

// optLengthOr is optLength showing def while the value is unset.
func (l *propList) optLengthOr(name string, p *eagle.Opt[eagle.Coord], def eagle.Coord) {
	c := p.Or(def)
	l.length(name, &c, false)
	l.ps[len(l.ps)-1].set = func(e *Editor, v string) error {
		n, err := e.parseLength(v)
		if err == nil {
			*p = eagle.Some(n)
		}
		return err
	}
}

// formatNumber writes a value as Eagle's dialogs do: no float noise
// (0.006, not 0.006000000000000001), at most six decimals.
func formatNumber(v float64) string {
	s := strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', 6, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	if s == "-0" || s == "" {
		s = "0"
	}
	return s
}
