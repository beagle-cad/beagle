package main

import (
	"strings"
	"unicode"
)

// The Design Manager's Filter composer as Eagle 9.6.1's: a list of rows, each a
// criterion indented to a level, its join (AND, OR) with the row before, and
// for keyword and unary criteria a NOT box. The rows and the expression are
// kept in step both ways.

// expression writes the rows as Eagle does: the top level's rows joined,
// without parentheses round them; a row followed by deeper rows as
// "((row) op (children))", the children again a level's rows joined; a
// NOT row as "(!(row))".
func (s *dmState) expression() string {
	out, _ := dmPrintRows(s.crits, 0, 0)
	return out
}

func dmPrintRows(rows []dmCrit, i, level int) (string, int) {
	var b strings.Builder
	first := true
	for i < len(rows) && rows[i].level >= level {
		if !first {
			b.WriteString(dmJoin(rows[i]))
		}
		item := dmRowText(rows[i])
		i++
		if i < len(rows) && rows[i].level > level {
			op := dmJoin(rows[i])
			var child string
			child, i = dmPrintRows(rows, i, level+1)
			item = "(" + item + op + "(" + child + "))"
		}
		b.WriteString(item)
		first = false
	}
	return b.String(), i
}

func dmJoin(c dmCrit) string {
	if c.or {
		return " OR "
	}
	return " AND "
}

func dmRowText(c dmCrit) string {
	var t string
	switch dmCriteria[c.typ] {
	case "K":
		t = "(" + c.typ + ")"
	case "U":
		t = "(" + c.typ + " " + c.target + ")"
	default:
		t = "(" + c.typ + " " + c.op + " " + c.target + ")"
	}
	if c.not && dmCriteria[c.typ] != "B" {
		t = "(!" + t + ")"
	}
	return t
}

// dmTerm is a parsed term of an expression: a criterion, a bare keyword
// or a group in parentheses, maybe negated.
type dmTerm struct {
	crit  *dmCrit // a criterion (binary, unary or keyword)
	group []dmJoined
	neg   bool
}

type dmJoined struct {
	or   bool // joined to the term before by OR
	term dmTerm
}

// parseCrits reads an expression into rows as Eagle does, reporting false
// for one Eagle calls invalid. Binary and unary criteria take their own
// parentheses ("(Name = R*)", "(OnLayer Top)"); a keyword stands bare, so
// "(IsLocked)" is a group round one. A group after a criterion holds its
// children, a level deeper; one after another group goes where that went;
// any other is taken apart into the level it is in. "!" before a
// parenthesis sets NOT on a keyword or unary criterion it holds alone and
// is dropped on anything else; before a bare keyword it is invalid.
func parseCrits(expr string) ([]dmCrit, bool) {
	p := &dmParser{toks: dmLex(expr)}
	if p.toks == nil {
		return nil, false
	}
	seq, ok := p.seq()
	if !ok || p.i != len(p.toks) || len(seq) == 0 {
		return nil, false
	}
	var rows []dmCrit
	dmEmit(seq, 0, false, &rows)
	return rows, len(rows) > 0
}

// dmEmit adds a level's terms to the rows; the first row made takes the
// join given (the one before the group it came from).
func dmEmit(seq []dmJoined, level int, firstOr bool, rows *[]dmCrit) {
	groupLevel := level
	for k, j := range seq {
		or := j.or
		if k == 0 {
			or = firstOr
		}
		t := j.term
		if t.crit != nil {
			c := *t.crit
			c.level, c.or = level, or && len(*rows) > 0
			c.not = t.neg && dmCriteria[c.typ] != "B"
			*rows = append(*rows, c)
			groupLevel = level + 1
			continue
		}
		// "!" round a group holding one keyword or unary criterion alone
		// negates it; otherwise it is dropped.
		if t.neg && len(t.group) == 1 && t.group[0].term.crit != nil && !t.group[0].term.neg {
			inner := t.group[0].term
			inner.neg = true
			dmEmit([]dmJoined{{term: inner}}, groupLevel, or, rows)
			continue
		}
		dmEmit(t.group, groupLevel, or, rows)
	}
}

type dmParser struct {
	toks []string
	i    int
}

func (p *dmParser) peek() string {
	if p.i < len(p.toks) {
		return p.toks[p.i]
	}
	return ""
}

func (p *dmParser) seq() ([]dmJoined, bool) {
	var out []dmJoined
	or := false
	for {
		t, ok := p.term()
		if !ok {
			return nil, false
		}
		out = append(out, dmJoined{or: or, term: t})
		switch strings.ToUpper(p.peek()) {
		case "AND":
			p.i++
			or = false
		case "OR":
			p.i++
			or = true
		default:
			return out, true
		}
	}
}

func (p *dmParser) term() (dmTerm, bool) {
	switch tok := p.peek(); {
	case tok == "!":
		p.i++
		if p.peek() != "(" {
			return dmTerm{}, false // "!IsLocked": Eagle's Invalid Expression
		}
		t, ok := p.term()
		t.neg = !t.neg
		return t, ok
	case tok == "(":
		p.i++
		if typ := dmCriterionNamed(p.peek()); typ != "" && dmCriteria[typ] != "K" {
			// A binary or unary criterion: its words up to the parenthesis.
			p.i++
			c := dmCrit{typ: typ, op: "="}
			var words []string
			for p.peek() != ")" {
				if p.peek() == "" || p.peek() == "(" {
					return dmTerm{}, false
				}
				words = append(words, p.peek())
				p.i++
			}
			p.i++
			if dmCriteria[typ] == "B" {
				if len(words) < 1 || !dmIsOp(words[0]) {
					return dmTerm{}, false
				}
				c.op, c.target = words[0], strings.Join(words[1:], " ")
			} else {
				if len(words) == 0 {
					return dmTerm{}, false
				}
				c.target = strings.Join(words, " ")
			}
			return dmTerm{crit: &c}, true
		}
		g, ok := p.seq()
		if !ok || p.peek() != ")" {
			return dmTerm{}, false
		}
		p.i++
		return dmTerm{group: g}, true
	default:
		if typ := dmCriterionNamed(tok); typ != "" && dmCriteria[typ] == "K" {
			p.i++
			return dmTerm{crit: &dmCrit{typ: typ, op: "="}}, true
		}
	}
	return dmTerm{}, false
}

func dmIsOp(s string) bool {
	switch s {
	case "=", "!=", "<", ">", "<=", ">=":
		return true
	}
	return false
}

func dmCriterionNamed(s string) string {
	for _, t := range dmCriteriaOrder {
		if strings.EqualFold(t, s) {
			return t
		}
	}
	return ""
}

// dmLex splits an expression into parentheses, "!", operators and words
// (a quoted target is one word, quotes kept off).
func dmLex(s string) []string {
	var out []string
	r := []rune(s)
	for i := 0; i < len(r); {
		c := r[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '(' || c == ')':
			out = append(out, string(c))
			i++
		case c == '!' && (i+1 >= len(r) || r[i+1] != '='):
			out = append(out, "!")
			i++
		case c == '<' || c == '>' || c == '=' || c == '!':
			j := i + 1
			if j < len(r) && r[j] == '=' {
				j++
			}
			out = append(out, string(r[i:j]))
			i = j
		case c == '\'' || c == '"':
			j := i + 1
			for j < len(r) && r[j] != c {
				j++
			}
			if j >= len(r) {
				return nil
			}
			out = append(out, string(r[i+1:j]))
			i = j + 1
		default:
			j := i
			for j < len(r) && !unicode.IsSpace(r[j]) && !strings.ContainsRune("()=<>!", r[j]) {
				j++
			}
			out = append(out, string(r[i:j]))
			i = j
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// dmIndent and dmOutdent are the rows' buttons: indent takes the row and
// the rows under it one level deeper, no deeper than one past the row
// before (the first row stays); outdent takes the row alone one level up.
func (s *dmState) dmIndent(i int) {
	if i <= 0 || i >= len(s.crits) || s.crits[i].level > s.crits[i-1].level {
		return
	}
	lv := s.crits[i].level
	s.crits[i].level++
	for k := i + 1; k < len(s.crits) && s.crits[k].level > lv; k++ {
		s.crits[k].level++
	}
}

func (s *dmState) dmOutdent(i int) {
	if i < 0 || i >= len(s.crits) || s.crits[i].level == 0 {
		return
	}
	s.crits[i].level--
	s.dmFixLevels()
}

// dmFixLevels keeps every row at most one level past the row before (the
// first at 0): after a row is removed, the rows under it come up.
func (s *dmState) dmFixLevels() {
	for i := range s.crits {
		lim := 0
		if i > 0 {
			lim = s.crits[i-1].level + 1
		}
		s.crits[i].level = max(0, min(s.crits[i].level, lim))
	}
}
