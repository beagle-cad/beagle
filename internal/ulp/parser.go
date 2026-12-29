package ulp

import (
	"os"
	"path/filepath"
	"strings"
)

// basicTypes are the data type keywords.
var basicTypes = map[string]bool{"char": true, "int": true, "real": true, "string": true, "void": true}

func isTypeName(s string) bool { return basicTypes[s] || strings.HasPrefix(s, "UL_") }

// bodyCalls are the builtins that take a statement after their
// parameters: the builtin statements and the dialog objects with an action
// or contents.
var bodyCalls = map[string]bool{
	"board": true, "schematic": true, "library": true, "deviceset": true, "footprint": true, "package": true,
	"symbol": true, "sheet": true, "module": true, "output": true,
	"dlgDialog": true, "dlgHBoxLayout": true, "dlgVBoxLayout": true, "dlgGridLayout": true, "dlgGroup": true,
	"dlgCell": true, "dlgTabWidget": true, "dlgTabPage": true, "dlgPushButton": true, "dlgCheckBox": true,
	"dlgRadioButton": true, "dlgComboBox": true, "dlgListBox": true, "dlgListView": true, "dlgSpinBox": true,
	"dlgIntEdit": true, "dlgRealEdit": true, "dlgStringEdit": true, "dlgTextEdit": true, "dlgTextView": true,
}

// Options control parsing: where #include looks beside the including
// file's directory.
type Options struct {
	IncludePath []string
	ReadFile    func(string) ([]byte, error) // nil: os.ReadFile
}

type parser struct {
	toks     []token
	i        int
	opt      Options
	included map[string]bool
	depth    int
	prog     *Program
	main     bool
}

// ParseFile parses a ULP and the files it includes.
func ParseFile(path string, opt Options) (*Program, error) {
	if opt.ReadFile == nil {
		opt.ReadFile = os.ReadFile
	}
	b, err := opt.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, string(b), opt)
}

// Parse parses ULP source text (file names its file for errors and
// includes).
func Parse(file, src string, opt Options) (*Program, error) {
	if opt.ReadFile == nil {
		opt.ReadFile = os.ReadFile
	}
	prog := &Program{File: file}
	abs, _ := filepath.Abs(file)
	p := &parser{opt: opt, included: map[string]bool{strings.ToLower(abs): true}, prog: prog, main: true}
	items, err := p.parseSource(file, src)
	if err != nil {
		return nil, err
	}
	prog.Items = items
	return prog, nil
}

func (p *parser) parseSource(file, src string) ([]Stmt, error) {
	toks, err := lex(file, src)
	if err != nil {
		return nil, err
	}
	sub := &parser{toks: toks, opt: p.opt, included: p.included, depth: p.depth, prog: p.prog, main: p.main}
	return sub.items()
}

// bail is a parse error (panicked inside the parser, recovered in items).
type bail struct{ err *Error }

func (p *parser) fail(format string, a ...any) {
	panic(bail{errAt(p.tok().pos, format, a...)})
}

func (p *parser) items() (out []Stmt, err error) {
	defer func() {
		if r := recover(); r != nil {
			b, ok := r.(bail)
			if !ok {
				panic(r)
			}
			err = b.err
		}
	}()
	for p.tok().kind != tEOF {
		if p.tok().kind == tDirective {
			inc, err := p.directive()
			if err != nil {
				return nil, err
			}
			out = append(out, inc...)
			continue
		}
		out = append(out, p.stmt(true))
	}
	return out, nil
}

func (p *parser) directive() ([]Stmt, error) {
	t := p.next()
	switch t.text {
	case "include":
		name := strings.TrimSpace(t.raw)
		name = strings.Trim(name, "\"<>")
		if p.depth >= 10 {
			return nil, errAt(t.pos, "#include nested too deeply")
		}
		path := p.findInclude(filepath.Dir(t.pos.File), name)
		if path == "" {
			return nil, errAt(t.pos, "#include file %s not found", name)
		}
		abs, _ := filepath.Abs(path)
		if p.included[strings.ToLower(abs)] {
			return nil, nil // each file once
		}
		p.included[strings.ToLower(abs)] = true
		b, err := p.opt.ReadFile(path)
		if err != nil {
			return nil, errAt(t.pos, "%v", err)
		}
		sub := &parser{opt: p.opt, included: p.included, depth: p.depth + 1, prog: p.prog}
		return sub.parseSource(path, string(b))
	case "usage":
		if p.main && p.prog.Usage == "" {
			p.prog.Usage = usageText(t.raw)
		}
	}
	return nil, nil // #require and others
}

func (p *parser) findInclude(dir, name string) string {
	try := []string{filepath.Join(dir, name)}
	if filepath.IsAbs(name) {
		try = []string{name}
	}
	for _, d := range p.opt.IncludePath {
		try = append(try, filepath.Join(d, name))
	}
	for _, f := range try {
		if _, err := p.opt.ReadFile(f); err == nil {
			return f
		}
	}
	return ""
}

// usageText is the text of a #usage directive for English: the
// comma-separated texts may each start with a language code ("en: ");
// the English one, else the first.
func usageText(raw string) string {
	toks, err := lex("", raw)
	if err != nil {
		return ""
	}
	var texts []string
	cur, have := "", false
	for _, t := range toks {
		switch {
		case t.kind == tString:
			cur += t.text
			have = true
		case t.kind == tPunct && t.text == ",":
			if have {
				texts = append(texts, cur)
			}
			cur, have = "", false
		}
	}
	if have {
		texts = append(texts, cur)
	}
	if len(texts) == 0 {
		return ""
	}
	pick := texts[0]
	for _, s := range texts {
		if strings.HasPrefix(s, "en:") {
			pick = s
			break
		}
	}
	if len(pick) > 3 && pick[2] == ':' && pick[0] >= 'a' && pick[0] <= 'z' && pick[1] >= 'a' && pick[1] <= 'z' {
		pick = strings.TrimLeft(pick[3:], " ")
	}
	return pick
}

// --- tokens ----------------------------------------------------------------

func (p *parser) tok() token { return p.toks[p.i] }
func (p *parser) peek(k int) token {
	if p.i+k < len(p.toks) {
		return p.toks[p.i+k]
	}
	return p.toks[len(p.toks)-1]
}
func (p *parser) next() token {
	t := p.toks[p.i]
	if p.i < len(p.toks)-1 {
		p.i++
	}
	return t
}
func (p *parser) is(s string) bool {
	t := p.tok()
	return t.kind == tPunct && t.text == s
}
func (p *parser) isWord(s string) bool {
	t := p.tok()
	return t.kind == tIdent && t.text == s
}
func (p *parser) accept(s string) bool {
	if p.is(s) {
		p.next()
		return true
	}
	return false
}
func (p *parser) expect(s string) token {
	if !p.is(s) {
		p.fail("expected %q, found %s", s, describe(p.tok()))
	}
	return p.next()
}
func (p *parser) ident() token {
	if p.tok().kind != tIdent {
		p.fail("expected a name, found %s", describe(p.tok()))
	}
	return p.next()
}

func describe(t token) string {
	switch t.kind {
	case tEOF:
		return "the end of the file"
	case tString:
		return "a string"
	case tInt, tReal, tChar:
		return "a number"
	case tDirective:
		return "#" + t.text
	}
	return "'" + t.text + "'"
}

// --- statements ------------------------------------------------------------

// startsDecl reports whether a definition starts here.
func (p *parser) startsDecl() bool {
	t := p.tok()
	if t.kind != tIdent {
		return false
	}
	if t.text == "numeric" || t.text == "enum" {
		return true
	}
	if !isTypeName(t.text) {
		return false
	}
	// "int(x)" is a cast.
	n := p.peek(1)
	return !(n.kind == tPunct && n.text == "(")
}

func (p *parser) parseType() Type {
	var ty Type
	if p.isWord("numeric") {
		p.next()
		ty.Numeric = true
	}
	ty.Base = p.ident().text
	return ty
}

func (p *parser) stmt(top bool) Stmt {
	t := p.tok()
	pos := t.pos
	if t.kind == tDirective {
		// A directive inside a block (rare): handled as at the top.
		inc, err := p.directive()
		if err != nil {
			panic(bail{err.(*Error)})
		}
		return &Block{P: pos, List: inc}
	}
	if t.kind == tPunct {
		switch t.text {
		case "{":
			return p.block()
		case ";":
			p.next()
			return &Empty{P: pos}
		}
	}
	if t.kind == tIdent {
		switch t.text {
		case "if":
			p.next()
			p.expect("(")
			c := p.expr()
			p.expect(")")
			s := &If{P: pos, C: c, Then: p.stmt(false)}
			if p.isWord("else") {
				p.next()
				s.Else = p.stmt(false)
			}
			return s
		case "while":
			p.next()
			p.expect("(")
			c := p.expr()
			p.expect(")")
			return &While{P: pos, C: c, Body: p.stmt(false)}
		case "do":
			p.next()
			body := p.stmt(false)
			if !p.isWord("while") {
				p.fail("expected 'while' after do")
			}
			p.next()
			p.expect("(")
			c := p.expr()
			p.expect(")")
			p.expect(";")
			return &DoWhile{P: pos, Body: body, C: c}
		case "for":
			p.next()
			p.expect("(")
			f := &For{P: pos}
			if !p.is(";") {
				if p.startsDecl() {
					f.Init = p.decl()
				} else {
					f.Init = &ExprStmt{P: p.tok().pos, X: p.expr()}
					p.expect(";")
				}
			} else {
				p.next()
			}
			if !p.is(";") {
				f.C = p.expr()
			}
			p.expect(";")
			if !p.is(")") {
				f.Post = p.expr()
			}
			p.expect(")")
			f.Body = p.stmt(false)
			return f
		case "switch":
			p.next()
			p.expect("(")
			x := p.expr()
			p.expect(")")
			b, ok := p.stmt(false).(*Block)
			if !ok {
				p.fail("switch needs a block")
			}
			return &Switch{P: pos, X: x, Body: b}
		case "case":
			p.next()
			x := p.cond()
			p.expect(":")
			return &CaseLabel{P: pos, X: x}
		case "default":
			if n := p.peek(1); n.kind == tPunct && n.text == ":" {
				p.next()
				p.next()
				return &CaseLabel{P: pos, Default: true}
			}
		case "break":
			p.next()
			p.expect(";")
			return &Break{P: pos}
		case "continue":
			p.next()
			p.expect(";")
			return &Continue{P: pos}
		case "return":
			p.next()
			r := &Return{P: pos}
			if !p.is(";") {
				r.X = p.expr()
			}
			p.expect(";")
			return r
		case "enum":
			return p.enum()
		}
		if p.startsDecl() {
			// A function definition: type name (.
			if p.peek(1).kind == tIdent && p.peek(2).kind == tPunct && p.peek(2).text == "(" && !p.isWord("numeric") {
				return p.funcDecl()
			}
			return p.decl()
		}
	}
	x := p.expr()
	if c, ok := x.(*Call); ok && c.Body != nil {
		// A builtin statement or loop member: its statement ends it.
		if p.is(";") {
			p.next()
		}
		return &ExprStmt{P: pos, X: x}
	}
	p.expect(";")
	return &ExprStmt{P: pos, X: x}
}

func (p *parser) block() *Block {
	b := &Block{P: p.expect("{").pos}
	for !p.is("}") {
		if p.tok().kind == tEOF {
			p.fail("missing '}'")
		}
		b.List = append(b.List, p.stmt(false))
	}
	p.next()
	return b
}

func (p *parser) enum() Stmt {
	pos := p.next().pos
	e := &EnumDecl{P: pos}
	p.expect("{")
	for !p.is("}") {
		e.Names = append(e.Names, p.ident().text)
		var v Expr
		if p.accept("=") {
			v = p.cond()
		}
		e.Values = append(e.Values, v)
		if !p.accept(",") {
			break
		}
	}
	p.expect("}")
	p.accept(";") // Eagle accepts an enum without it
	return e
}

func (p *parser) decl() *Decl {
	d := &Decl{P: p.tok().pos, Type: p.parseType()}
	for {
		v := VarSpec{Name: p.ident().text}
		if p.accept("[") {
			// "int a[]" (sizes, when given, are ignored: arrays grow).
			if !p.is("]") {
				p.cond()
			}
			p.expect("]")
			v.Array = true
		}
		if p.accept("=") {
			if p.is("{") {
				p.next()
				v.HasList = true
				for !p.is("}") {
					v.InitList = append(v.InitList, p.assign())
					if !p.accept(",") {
						break
					}
				}
				p.expect("}")
			} else {
				v.Init = p.assign()
			}
		}
		d.Vars = append(d.Vars, v)
		if !p.accept(",") {
			break
		}
	}
	p.expect(";")
	return d
}

func (p *parser) funcDecl() Stmt {
	pos := p.tok().pos
	ty := p.parseType()
	name := p.ident().text
	p.expect("(")
	f := &FuncDecl{P: pos, Type: ty, Name: name}
	if p.isWord("void") && p.peek(1).kind == tPunct && p.peek(1).text == ")" {
		p.next()
	}
	for !p.is(")") {
		pt := p.parseType()
		pr := Param{Type: pt}
		if p.tok().kind == tIdent {
			pr.Name = p.next().text
		}
		if p.accept("[") {
			p.expect("]")
			pr.Type.Array = true
		}
		f.Params = append(f.Params, pr)
		if !p.accept(",") {
			break
		}
	}
	p.expect(")")
	if p.accept(";") {
		return f // a prototype
	}
	f.Body = p.block()
	return f
}

// --- expressions -----------------------------------------------------------

func (p *parser) expr() Expr {
	x := p.assign()
	if !p.is(",") {
		return x
	}
	c := &Comma{P: x.At(), List: []Expr{x}}
	for p.accept(",") {
		c.List = append(c.List, p.assign())
	}
	return c
}

var assignOps = map[string]bool{"=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true,
	"&=": true, "|=": true, "^=": true, "<<=": true, ">>=": true}

func (p *parser) assign() Expr {
	x := p.cond()
	if t := p.tok(); t.kind == tPunct && assignOps[t.text] {
		p.next()
		return &Assign{P: t.pos, Op: t.text, L: x, R: p.assign()}
	}
	return x
}

func (p *parser) cond() Expr {
	c := p.binary(0)
	if t := p.tok(); t.kind == tPunct && t.text == "?" {
		p.next()
		a := p.assign()
		p.expect(":")
		b := p.assign()
		return &Cond{P: t.pos, C: c, A: a, B: b}
	}
	return c
}

var binLevels = [][]string{
	{"||"}, {"&&"}, {"|"}, {"^"}, {"&"}, {"==", "!="}, {"<", "<=", ">", ">="}, {"<<", ">>"}, {"+", "-"}, {"*", "/", "%"},
}

func (p *parser) binary(level int) Expr {
	if level == len(binLevels) {
		return p.unary()
	}
	x := p.binary(level + 1)
	for {
		t := p.tok()
		if t.kind != tPunct {
			return x
		}
		found := false
		for _, op := range binLevels[level] {
			if t.text == op {
				found = true
			}
		}
		if !found {
			return x
		}
		p.next()
		x = &Binary{P: t.pos, Op: t.text, X: x, Y: p.binary(level + 1)}
	}
}

func (p *parser) unary() Expr {
	t := p.tok()
	if t.kind == tPunct {
		switch t.text {
		case "!", "~", "-", "+", "++", "--":
			p.next()
			return &Unary{P: t.pos, Op: t.text, X: p.unary()}
		}
	}
	return p.postfix()
}

func (p *parser) postfix() Expr {
	x := p.primary()
	for {
		t := p.tok()
		if t.kind != tPunct {
			return x
		}
		switch t.text {
		case "[":
			p.next()
			i := p.expr()
			p.expect("]")
			x = &Index{P: t.pos, X: x, I: i}
		case ".":
			p.next()
			x = &Member{P: t.pos, X: x, Name: p.ident().text}
		case "(":
			p.next()
			c := &Call{P: t.pos, Fn: x}
			for !p.is(")") {
				c.Args = append(c.Args, p.assign())
				if !p.accept(",") {
					break
				}
			}
			p.expect(")")
			if p.takesBody(c) {
				c.Body = p.stmt(false)
				return c // the statement ends it
			}
			x = c
		case "++", "--":
			p.next()
			x = &Postfix{P: t.pos, Op: t.text, X: x}
		default:
			return x
		}
	}
}

// takesBody reports whether a call has a statement after it: a loop
// member always, a builtin statement or dialog object when a statement
// follows (not a ';' or an operator).
func (p *parser) takesBody(c *Call) bool {
	t := p.tok()
	startsStmt := t.kind == tIdent || t.kind == tPunct && t.text == "{"
	if t.kind == tIdent && (t.text == "else" || t.text == "case" || t.text == "default") {
		startsStmt = false
	}
	switch f := c.Fn.(type) {
	case *Member:
		if id, ok := f.X.(*Ident); ok && id.Name == "project" {
			return startsStmt
		}
		return startsStmt
	case *Ident:
		return bodyCalls[f.Name] && startsStmt
	}
	return false
}

func (p *parser) primary() Expr {
	t := p.next()
	switch t.kind {
	case tInt:
		return &IntLit{P: t.pos, V: t.i}
	case tReal:
		return &RealLit{P: t.pos, V: t.r}
	case tChar:
		return &CharLit{P: t.pos, V: t.i}
	case tString:
		s := t.text
		for p.tok().kind == tString {
			s += p.next().text
		}
		return &StrLit{P: t.pos, V: s}
	case tIdent:
		if basicTypes[t.text] && p.is("(") {
			p.next()
			x := p.expr()
			p.expect(")")
			return &Cast{P: t.pos, Type: t.text, X: x}
		}
		id := &Ident{P: t.pos, Name: t.text}
		if bodyCalls[t.text] && !p.is("(") {
			// A layout object without parentheses: "dlgHBoxLayout { }",
			// "dlgVBoxLayout dlgSpacing(5);".
			c := &Call{P: t.pos, Fn: id}
			if p.takesBody(c) {
				c.Body = p.stmt(false)
				return c
			}
		}
		return id
	case tPunct:
		if t.text == "(" {
			x := p.expr()
			p.expect(")")
			return x
		}
	}
	p.i--
	p.fail("unexpected %s", describe(t))
	return nil
}
