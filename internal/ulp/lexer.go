// Package ulp runs Eagle User Language Programs: a C-like language with
// Eagle's object types (UL_BOARD, UL_ELEMENT...), loop members
// (B.elements(E) { ... }), builtin statements (board(B), output(file))
// and dialogs (dlgDialog). The reference is Eagle's own help on the User
// Language.
package ulp

import (
	"fmt"
	"strconv"
	"strings"
)

// tokKind is a token's kind.
type tokKind int

const (
	tEOF tokKind = iota
	tIdent
	tInt
	tReal
	tChar
	tString
	tPunct // operators and punctuators
	tDirective
)

type token struct {
	kind tokKind
	text string // identifier, punctuator, directive name; a string's value
	raw  string // a directive's argument text
	i    int64
	r    float64
	pos  Pos
}

// Pos is a place in a source file.
type Pos struct {
	File string
	Line int
}

func (p Pos) String() string { return fmt.Sprintf("%s:%d", p.File, p.Line) }

// Error is a syntax or run time error with its place.
type Error struct {
	Pos Pos
	Msg string
}

func (e *Error) Error() string {
	if e.Pos.File == "" {
		return e.Msg
	}
	return e.Pos.String() + ": " + e.Msg
}

func errAt(p Pos, format string, a ...any) *Error {
	return &Error{Pos: p, Msg: fmt.Sprintf(format, a...)}
}

// puncts are the operators and punctuators, longest first.
var puncts = []string{
	"<<=", ">>=",
	"++", "--", "<<", ">>", "<=", ">=", "==", "!=", "&&", "||",
	"+=", "-=", "*=", "/=", "%=", "&=", "^=", "|=", "::",
	"+", "-", "*", "/", "%", "<", ">", "=", "!", "~", "&", "|", "^",
	"?", ":", ",", ";", ".", "(", ")", "[", "]", "{", "}",
}

// lex splits a source file into tokens. Directives (#usage, #require,
// #include) become one token each with their raw argument text.
func lex(file, src string) ([]token, error) {
	var out []token
	line := 1
	i := 0
	n := len(src)
	atLineStart := true
	for i < n {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
			atLineStart = true
			continue
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			i++
			continue
		case c == '\\' && i+1 < n && (src[i+1] == '\n' || src[i+1] == '\r'):
			// A line continuation outside strings.
			i++
			continue
		case c == '/' && i+1 < n && src[i+1] == '/':
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		case c == '/' && i+1 < n && src[i+1] == '*':
			j := strings.Index(src[i+2:], "*/")
			if j < 0 {
				return nil, errAt(Pos{file, line}, "unterminated comment")
			}
			line += strings.Count(src[i:i+2+j+2], "\n")
			i += 2 + j + 2
			continue
		case c == '#' && atLineStart:
			// A directive: its name, then everything up to the end of the
			// statement. #usage's text may span lines (string constants);
			// it ends at the first line break outside a string that is not
			// followed by a continuation of strings.
			start := line
			j := i + 1
			for j < n && (isIdentChar(src[j])) {
				j++
			}
			name := src[i+1 : j]
			k := j
			inStr := false
			for k < n {
				ch := src[k]
				if inStr {
					if ch == '\\' && k+1 < n {
						if src[k+1] == '\n' {
							line++
						}
						k += 2
						continue
					}
					if ch == '"' {
						inStr = false
					}
					if ch == '\n' {
						line++
					}
					k++
					continue
				}
				if ch == '"' {
					inStr = true
					k++
					continue
				}
				if ch == '/' && k+1 < n && src[k+1] == '/' {
					for k < n && src[k] != '\n' {
						k++
					}
					continue
				}
				if ch == '\n' {
					// Continued when the next non-blank text is a string
					// or a comma (a multi-line #usage).
					m := k + 1
					for m < n {
						if src[m] == ' ' || src[m] == '\t' || src[m] == '\r' || src[m] == '\n' {
							m++
							continue
						}
						if src[m] == '/' && m+1 < n && src[m+1] == '/' {
							// A comment line within a #usage.
							for m < n && src[m] != '\n' {
								m++
							}
							continue
						}
						break
					}
					trimmed := strings.TrimRight(src[j:k], " \t\r")
					if m < n && (src[m] == '"' || src[m] == ',') && name == "usage" ||
						strings.HasSuffix(trimmed, ",") && name == "usage" {
						line += strings.Count(src[k:m], "\n")
						k = m
						continue
					}
					break
				}
				k++
			}
			out = append(out, token{kind: tDirective, text: name, raw: src[j:k], pos: Pos{file, start}})
			i = k
			continue
		}
		atLineStart = false
		p := Pos{file, line}
		switch {
		case isIdentStart(c):
			j := i + 1
			for j < n && isIdentChar(src[j]) {
				j++
			}
			out = append(out, token{kind: tIdent, text: src[i:j], pos: p})
			i = j
		case c >= '0' && c <= '9' || c == '.' && i+1 < n && src[i+1] >= '0' && src[i+1] <= '9':
			t, j, err := lexNumber(src, i)
			if err != nil {
				return nil, errAt(p, "%v", err)
			}
			t.pos = p
			out = append(out, t)
			i = j
		case c == '\'':
			s, j, nl, err := lexQuoted(src, i, '\'')
			if err != nil {
				return nil, errAt(p, "%v", err)
			}
			line += nl
			var v int64
			if len(s) > 0 {
				v = int64(s[0])
			}
			out = append(out, token{kind: tChar, i: v, pos: p})
			i = j
		case c == '"':
			s, j, nl, err := lexQuoted(src, i, '"')
			if err != nil {
				return nil, errAt(p, "%v", err)
			}
			line += nl
			out = append(out, token{kind: tString, text: s, pos: p})
			i = j
		default:
			found := false
			for _, pu := range puncts {
				if strings.HasPrefix(src[i:], pu) {
					out = append(out, token{kind: tPunct, text: pu, pos: p})
					i += len(pu)
					found = true
					break
				}
			}
			if !found {
				if c >= 0x80 || c < 0x20 {
					// Stray bytes outside strings (a byte order mark, Latin-1
					// in comments cut by a stray */): ignored.
					i++
					continue
				}
				return nil, errAt(p, "unexpected character %q", c)
			}
		}
	}
	out = append(out, token{kind: tEOF, pos: Pos{file, line}})
	return out, nil
}

func isIdentStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isIdentChar(c byte) bool  { return isIdentStart(c) || c >= '0' && c <= '9' }

func lexNumber(src string, i int) (token, int, error) {
	n := len(src)
	j := i
	if src[j] == '0' && j+1 < n && (src[j+1] == 'x' || src[j+1] == 'X') {
		j += 2
		for j < n && strings.IndexByte("0123456789abcdefABCDEF", src[j]) >= 0 {
			j++
		}
		v, err := strconv.ParseUint(src[i+2:j], 16, 64)
		if err != nil {
			return token{}, j, err
		}
		return token{kind: tInt, i: int64(int32(uint32(v)))}, j, nil
	}
	real := false
	for j < n && src[j] >= '0' && src[j] <= '9' {
		j++
	}
	if j < n && src[j] == '.' {
		real = true
		j++
		for j < n && src[j] >= '0' && src[j] <= '9' {
			j++
		}
	}
	if j < n && (src[j] == 'e' || src[j] == 'E') {
		k := j + 1
		if k < n && (src[k] == '+' || src[k] == '-') {
			k++
		}
		if k < n && src[k] >= '0' && src[k] <= '9' {
			real = true
			j = k
			for j < n && src[j] >= '0' && src[j] <= '9' {
				j++
			}
		}
	}
	text := src[i:j]
	if real {
		v, err := strconv.ParseFloat(text, 64)
		return token{kind: tReal, r: v}, j, err
	}
	if len(text) > 1 && text[0] == '0' {
		v, err := strconv.ParseInt(text[1:], 8, 64)
		if err != nil {
			// Not octal digits ("09"): decimal.
			v, err = strconv.ParseInt(text, 10, 64)
		}
		return token{kind: tInt, i: v}, j, err
	}
	v, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		f, _ := strconv.ParseFloat(text, 64)
		return token{kind: tReal, r: f}, j, nil
	}
	return token{kind: tInt, i: v}, j, nil
}

// lexQuoted reads a character or string constant starting at the quote
// at i; it returns its value, the index after it and the line breaks in
// it.
func lexQuoted(src string, i int, q byte) (string, int, int, error) {
	var b strings.Builder
	n := len(src)
	j := i + 1
	nl := 0
	for {
		if j >= n {
			return "", j, nl, fmt.Errorf("unterminated %c constant", q)
		}
		c := src[j]
		if c == q {
			return b.String(), j + 1, nl, nil
		}
		if c == '\n' || c == '\r' {
			// Eagle stops at a raw line break in a string constant (a
			// backslash before it continues the constant).
			return "", j, nl, fmt.Errorf("line break in a %c constant", q)
		}
		if c != '\\' {
			b.WriteByte(c)
			j++
			continue
		}
		j++
		if j >= n {
			return "", j, nl, fmt.Errorf("unterminated %c constant", q)
		}
		e := src[j]
		switch e {
		case 'a':
			b.WriteByte(7)
		case 'b':
			b.WriteByte(8)
		case 'f':
			b.WriteByte(12)
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'v':
			b.WriteByte(11)
		case '\r':
			// Backslash, CR LF: a continuation.
			if j+1 < n && src[j+1] == '\n' {
				j++
			}
			nl++
		case '\n':
			nl++
		case 'x':
			k := j + 1
			for k < n && k < j+3 && strings.IndexByte("0123456789abcdefABCDEF", src[k]) >= 0 {
				k++
			}
			v, _ := strconv.ParseUint(src[j+1:k], 16, 8)
			b.WriteByte(byte(v))
			j = k
			continue
		default:
			if e >= '0' && e <= '7' {
				k := j
				for k < n && k < j+3 && src[k] >= '0' && src[k] <= '7' {
					k++
				}
				v, _ := strconv.ParseUint(src[j:k], 8, 16)
				b.WriteByte(byte(v))
				j = k
				continue
			}
			b.WriteByte(e)
		}
		j++
	}
}
