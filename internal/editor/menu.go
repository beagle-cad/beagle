package editor

import (
	"fmt"
	"strings"

	"beagle/internal/command"
)

func init() {
	register("MENU", func(e *Editor) Command { return &menuCmd{} })
}

// MenuItem is an entry of the user text menu defined with MENU.
type MenuItem struct {
	Text    string     `json:",omitempty"`
	Command string     `json:",omitempty"` // commands to execute ("" = Text)
	Icon    string     `json:",omitempty"`
	Sub     []MenuItem `json:",omitempty"`
	Sep     bool       `json:",omitempty"` // a "---" delimiter
}

// ScriptLabel is the editor type label used by startup script sections
// and per-editor menus: SCH, BRD, LBR, or PAC, SYM and DEV while editing a
// library object.
func (e *Editor) ScriptLabel() string {
	switch e.Kind {
	case Schematic:
		return "SCH"
	case Board:
		return "BRD"
	}
	switch e.LibKind {
	case "package":
		return "PAC"
	case "symbol":
		return "SYM"
	case "deviceset":
		return "DEV"
	}
	return "LBR"
}

// Menu returns the user text menu of this editor type (nil if none).
func (e *Editor) Menu() []MenuItem { return e.settings().Menus[e.ScriptLabel()] }

type menuCmd struct{ opts []string }

func (c *menuCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind != command.Word && t.Kind != command.String {
		return false, nil
	}
	c.opts = append(c.opts, t.Text)
	return true, nil
}

func (c *menuCmd) Click(e *Editor, cl Click) error { return nil }

func (c *menuCmd) End(e *Editor) error {
	opts := c.opts
	c.opts = nil
	s := e.settings()
	if s.Menus == nil {
		s.Menus = map[string][]MenuItem{}
	}
	label := e.ScriptLabel()
	if len(opts) == 0 {
		// MENU; restores the default (no user menu).
		delete(s.Menus, label)
		return nil
	}
	var items []MenuItem
	for _, o := range opts {
		it, err := ParseMenuOption(o)
		if err != nil {
			return fmt.Errorf("MENU: %v", err)
		}
		items = append(items, it)
	}
	s.Menus[label] = items
	return nil
}

// ParseMenuOption parses one MENU option:
//
//	option    := command | submenu | delimiter
//	command   := [ icon ] text1 [ ':' text2 ]
//	submenu   := [ icon ] text '{' option [ '|' option ] '}'
//	icon      := '[' filename ']'
//	delimiter := '---'
func ParseMenuOption(s string) (MenuItem, error) {
	p := &menuParser{s: s}
	it, err := p.option()
	if err != nil {
		return it, err
	}
	if strings.TrimSpace(p.s[p.i:]) != "" {
		return it, fmt.Errorf("unexpected %q", p.s[p.i:])
	}
	return it, nil
}

type menuParser struct {
	s string
	i int
}

func (p *menuParser) skip() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n' || p.s[p.i] == '\r') {
		p.i++
	}
}

// until returns the text up to (not including) the first of the stop
// characters at nesting level 0.
func (p *menuParser) until(stops string) string {
	start := p.i
	depth := 0
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case depth == 0 && strings.IndexByte(stops, c) >= 0:
			return p.s[start:p.i]
		case c == '{':
			depth++
		case c == '}' && depth > 0:
			depth--
		}
		p.i++
	}
	return p.s[start:p.i]
}

func (p *menuParser) option() (MenuItem, error) {
	var it MenuItem
	p.skip()
	if strings.HasPrefix(p.s[p.i:], "---") {
		p.i += 3
		it.Sep = true
		return it, nil
	}
	if p.i < len(p.s) && p.s[p.i] == '[' {
		j := strings.IndexByte(p.s[p.i:], ']')
		if j < 0 {
			return it, fmt.Errorf("missing ] in icon")
		}
		it.Icon = strings.TrimSpace(p.s[p.i+1 : p.i+j])
		p.i += j + 1
	}
	it.Text = strings.TrimSpace(p.until(":{|}"))
	if p.i >= len(p.s) {
		return it, nil
	}
	switch p.s[p.i] {
	case ':':
		p.i++
		it.Command = strings.TrimSpace(p.until("|}"))
	case '{':
		p.i++
		for {
			sub, err := p.option()
			if err != nil {
				return it, err
			}
			it.Sub = append(it.Sub, sub)
			p.skip()
			if p.i >= len(p.s) {
				return it, fmt.Errorf("missing } in submenu %q", it.Text)
			}
			if p.s[p.i] == '|' {
				p.i++
				continue
			}
			if p.s[p.i] == '}' {
				p.i++
				break
			}
			return it, fmt.Errorf("unexpected %q in submenu", p.s[p.i:])
		}
	}
	if it.Text == "" && it.Icon == "" {
		return it, fmt.Errorf("empty menu option")
	}
	return it, nil
}

// MenuCommand returns the command text a menu item executes.
func (it MenuItem) MenuCommand() string {
	if it.Command != "" {
		return it.Command
	}
	return it.Text
}
