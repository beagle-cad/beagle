// Package command implements Eagle's command language: tokenizing command
// text, coordinates with modifiers and units, numbers with units, and
// abbreviated keywords.
//
// Syntax summary (from Eagle's help, "Command Syntax"):
//
//	COMMAND param.. (x y).. ;
//
// Keywords may be abbreviated as long as they are unambiguous and are case
// insensitive. Coordinates are written (x y) in the current grid unit unless
// a unit is appended (mm, mic, mil, in). Modifiers may follow the opening
// parenthesis: > right button, A Alt, C Ctrl, S Shift, R relative to the
// mark, P polar relative to the mark (x = radius, y = angle). (@) is the
// current cursor position. Strings are enclosed in single quotes; a quote
// inside is doubled. A semicolon ends a command.
package command

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Kind is a token kind.
type Kind int

const (
	Word   Kind = iota // keyword, name, or number (classified later)
	String             // 'quoted'
	Coord              // (x y) with modifiers
	Semi               // ;
)

// Token is one lexical element of command text.
type Token struct {
	Kind  Kind
	Text  string // word or string contents
	Coord CoordSpec
	Pos   int // byte offset in the source
}

// CoordSpec is a parsed coordinate before conversion to millimeters.
type CoordSpec struct {
	Right, Alt, Ctrl, Shift bool
	Relative, Polar         bool
	Cursor                  bool // (@)
	X, Y                    Number
}

// Number is a numeric value with an optional unit.
type Number struct {
	Value float64
	Unit  string // "", "mm", "mic", "mil", "in"
}

func (t Token) String() string {
	switch t.Kind {
	case String:
		return "'" + strings.ReplaceAll(t.Text, "'", "''") + "'"
	case Coord:
		return t.Coord.String()
	case Semi:
		return ";"
	}
	return t.Text
}

func (n Number) String() string {
	return strconv.FormatFloat(n.Value, 'g', -1, 64) + n.Unit
}

func (c CoordSpec) String() string {
	var b strings.Builder
	b.WriteByte('(')
	if c.Right {
		b.WriteByte('>')
	}
	for _, m := range []struct {
		on bool
		ch byte
	}{{c.Alt, 'A'}, {c.Ctrl, 'C'}, {c.Shift, 'S'}, {c.Relative, 'R'}, {c.Polar, 'P'}} {
		if m.on {
			b.WriteByte(m.ch)
		}
	}
	if c.Cursor {
		b.WriteString("@)")
		return b.String()
	}
	if b.Len() > 1 {
		b.WriteByte(' ')
	}
	b.WriteString(c.X.String())
	b.WriteByte(' ')
	b.WriteString(c.Y.String())
	b.WriteByte(')')
	return b.String()
}

// SyntaxError reports a problem in command text.
type SyntaxError struct {
	Pos int
	Msg string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("at %d: %s", e.Pos, e.Msg) }

// Lex splits command text into tokens. Text after "#" up to the end of the
// line is a comment (as in Eagle script files).
func Lex(src string) ([]Token, error) {
	var toks []Token
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '\\' && lineEnd(src, i+1) > 0:
			// A backslash at the end of a line continues the command.
			i += 1 + lineEnd(src, i+1)
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == ';':
			toks = append(toks, Token{Kind: Semi, Pos: i})
			i++
		case c == '\'':
			start := i
			i++
			var b strings.Builder
			closed := false
			for i < len(src) {
				if src[i] == '\'' {
					if i+1 < len(src) && src[i+1] == '\'' {
						b.WriteByte('\'')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				if src[i] == '\\' && lineEnd(src, i+1) > 0 {
					i += 1 + lineEnd(src, i+1)
					continue
				}
				b.WriteByte(src[i])
				i++
			}
			if !closed {
				return toks, &SyntaxError{start, "unterminated string"}
			}
			toks = append(toks, Token{Kind: String, Text: b.String(), Pos: start})
		case c == '(':
			start := i
			j := strings.IndexByte(src[i:], ')')
			if j < 0 {
				return toks, &SyntaxError{start, "missing )"}
			}
			cs, err := parseCoord(src[i+1 : i+j])
			if err != nil {
				return toks, &SyntaxError{start, err.Error()}
			}
			toks = append(toks, Token{Kind: Coord, Coord: cs, Pos: start})
			i += j + 1
		default:
			start := i
			for i < len(src) {
				ch := src[i]
				if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == ';' || ch == '(' || ch == '\'' {
					break
				}
				i++
			}
			toks = append(toks, Token{Kind: Word, Text: src[start:i], Pos: start})
		}
	}
	return toks, nil
}

func parseCoord(s string) (CoordSpec, error) {
	var c CoordSpec
	s = strings.TrimSpace(s)
	// Leading modifier letters (any order), possibly attached to the
	// first number: (R1 2), (>0 0), (CR> 1 2).
	i := 0
	for i < len(s) {
		switch s[i] {
		case '>':
			c.Right = true
		case 'A', 'a':
			c.Alt = true
		case 'C', 'c':
			c.Ctrl = true
		case 'S', 's':
			c.Shift = true
		case 'R', 'r':
			c.Relative = true
		case 'P', 'p':
			c.Polar = true
		case '@':
			c.Cursor = true
		case ' ', '\t':
		default:
			goto nums
		}
		i++
	}
nums:
	rest := strings.Fields(s[i:])
	if c.Cursor {
		if len(rest) != 0 {
			return c, fmt.Errorf("unexpected text after @")
		}
		return c, nil
	}
	if len(rest) != 2 {
		return c, fmt.Errorf("coordinate needs two numbers: (%s)", s)
	}
	var err error
	if c.X, err = ParseNumber(rest[0]); err != nil {
		return c, err
	}
	if c.Y, err = ParseNumber(rest[1]); err != nil {
		return c, err
	}
	return c, nil
}

// ParseNumber parses a number with an optional unit suffix (mm, mic, mil,
// in, inch). A comma is accepted as the decimal separator.
func ParseNumber(s string) (Number, error) {
	t := strings.ToLower(strings.TrimSpace(s))
	n := Number{}
	for _, u := range []struct{ suffix, unit string }{
		{"inch", "in"}, {"mic", "mic"}, {"mil", "mil"}, {"mm", "mm"}, {"in", "in"},
	} {
		if strings.HasSuffix(t, u.suffix) && len(t) > len(u.suffix) {
			t = t[:len(t)-len(u.suffix)]
			n.Unit = u.unit
			break
		}
	}
	t = strings.ReplaceAll(t, ",", ".")
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return n, fmt.Errorf("not a number: %q", s)
	}
	n.Value = v
	return n, nil
}

// IsNumber reports whether a word is a number (with optional unit).
func IsNumber(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	if !(unicode.IsDigit(rune(c)) || c == '.' || c == '-' || c == '+') {
		return false
	}
	_, err := ParseNumber(s)
	return err == nil
}

// ToMM converts a number to millimeters; unitless numbers use defUnit.
func (n Number) ToMM(defUnit string) float64 {
	u := n.Unit
	if u == "" {
		u = defUnit
	}
	return n.Value * UnitMM(u)
}

// UnitMM returns the length of one unit in millimeters.
func UnitMM(u string) float64 {
	switch strings.ToLower(u) {
	case "mic":
		return 0.001
	case "mil":
		return 0.0254
	case "in", "inch":
		return 25.4
	}
	return 1
}

// lineEnd returns the length of the line break at src[i] ("\n" or
// "\r\n"), or 0.
func lineEnd(src string, i int) int {
	switch {
	case strings.HasPrefix(src[i:], "\r\n"):
		return 2
	case strings.HasPrefix(src[i:], "\n"):
		return 1
	}
	return 0
}
