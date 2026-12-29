package ulp

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

// Host gives a ULP the drawing it runs in.
type Host interface {
	// Context returns the object of a builtin statement: "board",
	// "schematic", "library", "deviceset", "footprint", "symbol",
	// "sheet", "module", "project.board", "project.schematic". ok is
	// false when the editor has none (board(B) then stops the ULP, and
	// "if (board)" is 0).
	Context(name string) (o Object, ok bool)
}

// Builtin is a builtin function or statement. It gets the call (its
// argument expressions, evaluated on demand, and its statement, if any).
type Builtin func(c *CallCtx) (Value, error)

var (
	builtins  = map[string]Builtin{}
	constants = map[string]Value{}
)

// Register adds a builtin function or statement for all programs.
func Register(name string, f Builtin) { builtins[name] = f }

// RegisterConst adds a builtin constant.
func RegisterConst(name string, v Value) { constants[name] = v }

// ExitError ends a program: exit(code) or exit(command).
type ExitError struct {
	Code    int
	Command string
}

func (e *ExitError) Error() string {
	if e.Command != "" {
		return "exit: " + e.Command
	}
	return fmt.Sprintf("exit(%d)", e.Code)
}

// ErrStopped is returned when the program was stopped (Interp.Stop).
var ErrStopped = errors.New("the User Language Program was stopped")

// Interp runs one program.
type Interp struct {
	Host Host
	// Funcs are builtins of this run (the user interface's dialogs),
	// taking precedence over the registered ones.
	Funcs map[string]Builtin
	// Consts are constants of this run (paths, argc/argv are set by Run).
	Consts map[string]Value
	// Stdout receives printf() outside output() statements (nil: such a
	// printf is an error, as in Eagle).
	Stdout io.Writer
	// Dir is the directory output() writes relative names to.
	Dir string
	// Data is free for the host and the builtins (an output file stack,
	// the dialog state...).
	Data map[string]any

	prog   *Program
	global *env
	funcs  map[string]*FuncDecl
	out    []io.Writer
	stop   chan struct{}
	steps  int
	depth  int
}

// NewInterp prepares a program for running.
func NewInterp(prog *Program, host Host) *Interp {
	return &Interp{Host: host, prog: prog, Funcs: map[string]Builtin{}, Consts: map[string]Value{}, Data: map[string]any{},
		stop: make(chan struct{})}
}

// Program is the program being run.
func (in *Interp) Program() *Program { return in.prog }

// Stop stops the program at its next step (from another goroutine).
func (in *Interp) Stop() {
	select {
	case <-in.stop:
	default:
		close(in.stop)
	}
}

// Done is closed when the program is stopped (Interp.Stop).
func (in *Interp) Done() <-chan struct{} { return in.stop }

// Result is how a program ended.
type Result struct {
	Code    int
	Command string // exit("command"): to run in the editor
}

// Run runs the program with its arguments (argv[0] is the ULP's file).
func (in *Interp) Run(args []string) (res Result, err error) {
	in.global = &env{vars: map[string]*Var{}}
	in.Data[StartKey] = time.Now()
	in.funcs = map[string]*FuncDecl{}
	argv := &Array{Elem: "string"}
	for _, a := range args {
		argv.V = append(argv.V, Str(a))
	}
	in.global.vars["argc"] = &Var{T: Type{Base: "int"}, V: Int(int64(len(args)))}
	in.global.vars["argv"] = &Var{T: Type{Base: "string", Array: true}, V: Value{K: KArray, A: argv, T: "string"}}
	in.global.vars["usage"] = &Var{T: Type{Base: "string"}, V: Str(in.prog.Usage)}
	for _, it := range in.prog.Items {
		if f, ok := it.(*FuncDecl); ok && f.Body != nil {
			in.funcs[f.Name] = f
		}
	}
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(runtimePanic); ok {
				err = e.err
				return
			}
			panic(r)
		}
	}()
	code := 0
	for _, it := range in.prog.Items {
		if _, ok := it.(*FuncDecl); ok {
			continue
		}
		if _, err := in.exec(it, in.global); err != nil {
			return in.finish(err)
		}
	}
	if m := in.funcs["main"]; m != nil {
		v, err := in.callUser(m, nil, m.P)
		if err != nil {
			return in.finish(err)
		}
		code = int(v.AsInt())
	}
	return Result{Code: code}, nil
}

func (in *Interp) finish(err error) (Result, error) {
	var ex *ExitError
	if errors.As(err, &ex) {
		return Result{Code: ex.Code, Command: ex.Command}, nil
	}
	return Result{Code: -1}, err
}

type runtimePanic struct{ err error }

// Fail stops the program with a run time error from inside an object's
// member (Eagle's errors such as a deprecated member used where it can't
// work).
func Fail(format string, a ...any) { panic(runtimePanic{fmt.Errorf(format, a...)}) }

// --- variables and scopes ---------------------------------------------------

// Var is a variable.
type Var struct {
	T Type
	V Value
}

type env struct {
	vars   map[string]*Var
	parent *env
}

func (e *env) lookup(name string) *Var {
	for s := e; s != nil; s = s.parent {
		if v, ok := s.vars[name]; ok {
			return v
		}
	}
	return nil
}

func (e *env) child() *env { return &env{vars: map[string]*Var{}, parent: e} }

// Ref is an assignable place: a variable, an array element or a
// character of a string.
type Ref interface {
	Get() Value
	Set(Value) error
	// Type is the place's declared type.
	Type() Type
}

type varRef struct{ v *Var }

func (r varRef) Get() Value { return r.v.V }
func (r varRef) Type() Type { return r.v.T }
func (r varRef) Set(x Value) error {
	if r.v.T.Array {
		if x.K != KArray {
			return fmt.Errorf("an array needs an array")
		}
		r.v.V = x
		return nil
	}
	c, err := convert(x, r.v.T.Base)
	if err != nil {
		return err
	}
	r.v.V = c
	return nil
}

type elemRef struct {
	a *Array
	i int
}

func (r elemRef) Get() Value {
	if r.i < len(r.a.V) {
		return r.a.V[r.i]
	}
	return zero(r.a.Elem)
}
func (r elemRef) Type() Type { return Type{Base: r.a.Elem} }
func (r elemRef) Set(x Value) error {
	c, err := convert(x, r.a.Elem)
	if err != nil {
		return err
	}
	for len(r.a.V) <= r.i {
		r.a.V = append(r.a.V, zero(r.a.Elem))
	}
	r.a.V[r.i] = c
	return nil
}

// charRef is a character of a string place; setting it to 0 cuts the
// string there.
type charRef struct {
	base Ref
	i    int
}

func (r charRef) Get() Value {
	s := r.base.Get().S
	if r.i >= 0 && r.i < len(s) {
		return Char(int64(s[r.i]))
	}
	return Char(0)
}
func (r charRef) Type() Type { return Type{Base: "char"} }
func (r charRef) Set(x Value) error {
	if !isNumber(x) {
		return fmt.Errorf("a string's character needs a char")
	}
	s := r.base.Get().S
	if r.i < 0 || r.i > len(s) {
		return fmt.Errorf("index %d out of range", r.i)
	}
	c := byte(x.AsInt())
	if r.i == len(s) {
		// Just past the end: appended (ULPs build strings this way).
		if c != 0 {
			s += string([]byte{c})
		}
		return r.base.Set(Str(s))
	}
	if c == 0 {
		s = s[:r.i]
	} else {
		s = s[:r.i] + string([]byte{c}) + s[r.i+1:]
	}
	return r.base.Set(Str(s))
}

// --- statements --------------------------------------------------------------

type ctl int

const (
	ctlNone ctl = iota
	ctlBreak
	ctlContinue
	ctlReturn
)

func (in *Interp) tick(p Pos) error {
	in.steps++
	if in.steps&1023 == 0 {
		select {
		case <-in.stop:
			return ErrStopped
		default:
		}
	}
	return nil
}

func (in *Interp) exec(s Stmt, e *env) (ctl, error) {
	switch s := s.(type) {
	case *Empty:
		return ctlNone, nil
	case *Block:
		inner := e.child()
		for _, x := range s.List {
			c, err := in.exec(x, inner)
			if err != nil || c != ctlNone {
				return c, err
			}
		}
		return ctlNone, nil
	case *ExprStmt:
		if err := in.tick(s.P); err != nil {
			return ctlNone, err
		}
		if c, ok := s.X.(*Call); ok && c.Body != nil {
			return in.bodyCall(c, e)
		}
		_, err := in.eval(s.X, e)
		return ctlNone, err
	case *Decl:
		return ctlNone, in.declare(s, e)
	case *EnumDecl:
		next := int64(0)
		for i, n := range s.Names {
			if s.Values[i] != nil {
				v, err := in.eval(s.Values[i], e)
				if err != nil {
					return ctlNone, err
				}
				next = v.AsInt()
			}
			e.vars[n] = &Var{T: Type{Base: "int"}, V: Int(next)}
			next++
		}
		return ctlNone, nil
	case *If:
		v, err := in.eval(s.C, e)
		if err != nil {
			return ctlNone, err
		}
		if v.Truth() {
			return in.exec(s.Then, e)
		}
		if s.Else != nil {
			return in.exec(s.Else, e)
		}
		return ctlNone, nil
	case *While:
		for {
			if err := in.tick(s.P); err != nil {
				return ctlNone, err
			}
			v, err := in.eval(s.C, e)
			if err != nil {
				return ctlNone, err
			}
			if !v.Truth() {
				return ctlNone, nil
			}
			c, err := in.exec(s.Body, e)
			if err != nil || c == ctlReturn {
				return c, err
			}
			if c == ctlBreak {
				return ctlNone, nil
			}
		}
	case *DoWhile:
		for {
			if err := in.tick(s.P); err != nil {
				return ctlNone, err
			}
			c, err := in.exec(s.Body, e)
			if err != nil || c == ctlReturn {
				return c, err
			}
			if c == ctlBreak {
				return ctlNone, nil
			}
			v, err := in.eval(s.C, e)
			if err != nil {
				return ctlNone, err
			}
			if !v.Truth() {
				return ctlNone, nil
			}
		}
	case *For:
		// A variable defined in the init lives on in the enclosing block
		// (Eagle's rule).
		if s.Init != nil {
			if _, err := in.exec(s.Init, e); err != nil {
				return ctlNone, err
			}
		}
		for {
			if err := in.tick(s.P); err != nil {
				return ctlNone, err
			}
			if s.C != nil {
				v, err := in.eval(s.C, e)
				if err != nil {
					return ctlNone, err
				}
				if !v.Truth() {
					return ctlNone, nil
				}
			}
			c, err := in.exec(s.Body, e)
			if err != nil || c == ctlReturn {
				return c, err
			}
			if c == ctlBreak {
				return ctlNone, nil
			}
			if s.Post != nil {
				if _, err := in.eval(s.Post, e); err != nil {
					return ctlNone, err
				}
			}
		}
	case *Switch:
		v, err := in.eval(s.X, e)
		if err != nil {
			return ctlNone, err
		}
		start, def := -1, -1
		for i, x := range s.Body.List {
			cl, ok := x.(*CaseLabel)
			if !ok {
				continue
			}
			if cl.Default {
				def = i
				continue
			}
			cv, err := in.eval(cl.X, e)
			if err != nil {
				return ctlNone, err
			}
			if equal(v, cv) {
				start = i
				break
			}
		}
		if start < 0 {
			start = def
		}
		if start < 0 {
			return ctlNone, nil
		}
		inner := e.child()
		for _, x := range s.Body.List[start:] {
			c, err := in.exec(x, inner)
			if err != nil || c == ctlReturn || c == ctlContinue {
				return c, err
			}
			if c == ctlBreak {
				return ctlNone, nil
			}
		}
		return ctlNone, nil
	case *CaseLabel:
		return ctlNone, nil
	case *Break:
		return ctlBreak, nil
	case *Continue:
		return ctlContinue, nil
	case *Return:
		var v Value
		if s.X != nil {
			x, err := in.eval(s.X, e)
			if err != nil {
				return ctlNone, err
			}
			v = x
		}
		e.retSet(v)
		return ctlReturn, nil
	case *FuncDecl:
		if s.Body != nil {
			in.funcs[s.Name] = s
		}
		return ctlNone, nil
	}
	return ctlNone, errAt(s.at(), "unknown statement")
}

// retSet stores a return value in the function's scope chain.
func (e *env) retSet(v Value) {
	for s := e; s != nil; s = s.parent {
		if r, ok := s.vars["\x00ret"]; ok {
			r.V = v
			return
		}
	}
}

func (in *Interp) declare(d *Decl, e *env) error {
	for _, vs := range d.Vars {
		t := d.Type
		t.Array = vs.Array
		v := &Var{T: t}
		if t.Array {
			a := &Array{Elem: t.Base, Numeric: t.Numeric}
			for _, x := range vs.InitList {
				xv, err := in.eval(x, e)
				if err != nil {
					return err
				}
				c, err := convert(xv, t.Base)
				if err != nil {
					return errAt(x.At(), "%v", err)
				}
				a.V = append(a.V, c)
			}
			v.V = Value{K: KArray, A: a, T: t.Base}
			if vs.Init != nil {
				xv, err := in.eval(vs.Init, e)
				if err != nil {
					return err
				}
				if xv.K == KArray {
					v.V = copyArray(xv)
				}
			}
		} else {
			v.V = zero(t.Base)
			if vs.Init != nil {
				xv, err := in.eval(vs.Init, e)
				if err != nil {
					return err
				}
				c, err := convert(xv, t.Base)
				if err != nil {
					return errAt(vs.Init.At(), "%v", err)
				}
				v.V = c
			}
		}
		e.vars[vs.Name] = v
	}
	return nil
}

func copyArray(v Value) Value {
	a := &Array{Elem: v.A.Elem, Numeric: v.A.Numeric, V: append([]Value(nil), v.A.V...)}
	return Value{K: KArray, A: a, T: a.Elem}
}

// bodyCall runs a call with a statement: a loop member, a builtin
// statement (board(B) ..., output() ...) or a dialog object.
func (in *Interp) bodyCall(c *Call, e *env) (ctl, error) {
	switch f := c.Fn.(type) {
	case *Member:
		if id, ok := f.X.(*Ident); ok && id.Name == "project" && e.lookup("project") == nil {
			return in.contextStmt("project."+f.Name, c, e)
		}
		return in.loop(c, f, e)
	case *Ident:
		if contextNames[f.Name] {
			return in.contextStmt(f.Name, c, e)
		}
	}
	// A builtin with a statement (output, dlg*): its own handling.
	_, err := in.eval(c, e)
	return ctlNone, err
}

// contextNames are the builtin statements opening a drawing context.
var contextNames = map[string]bool{"board": true, "schematic": true, "library": true, "deviceset": true,
	"footprint": true, "package": true, "symbol": true, "sheet": true, "module": true}

func (in *Interp) contextStmt(name string, c *Call, e *env) (ctl, error) {
	if len(c.Args) != 1 {
		return ctlNone, errAt(c.P, "%s needs a variable", name)
	}
	id, ok := c.Args[0].(*Ident)
	if !ok {
		return ctlNone, errAt(c.P, "%s needs a variable", name)
	}
	key := name
	if key == "package" {
		key = "footprint"
	}
	var o Object
	if in.Host != nil {
		o, ok = in.Host.Context(key)
	}
	if !ok || o == nil {
		what := strings.TrimPrefix(name, "project.")
		return ctlNone, errAt(c.P, "no %s", what)
	}
	inner := e.child()
	inner.vars[id.Name] = &Var{T: Type{Base: o.Type()}, V: Obj(o)}
	cc, err := in.exec(c.Body, inner)
	if cc == ctlBreak || cc == ctlContinue {
		cc = ctlNone
	}
	return cc, err
}

func (in *Interp) loop(c *Call, f *Member, e *env) (ctl, error) {
	xv, err := in.eval(f.X, e)
	if err != nil {
		return ctlNone, err
	}
	if xv.K != KObject {
		return ctlNone, errAt(c.P, "%s is not an object", kindName(xv))
	}
	if xv.O == nil {
		return ctlNone, errAt(c.P, "invalid %s object", xv.T)
	}
	if len(c.Args) < 1 {
		return ctlNone, errAt(c.P, "%s needs a variable", f.Name)
	}
	id, ok := c.Args[0].(*Ident)
	if !ok {
		return ctlNone, errAt(c.P, "%s needs a variable", f.Name)
	}
	var result ctl
	var loopErr error
	body := func(o Object) bool {
		if err := in.tick(c.P); err != nil {
			loopErr = err
			return false
		}
		inner := e.child()
		inner.vars[id.Name] = &Var{T: Type{Base: typeOf(o)}, V: Obj(o)}
		cc, err := in.exec(c.Body, inner)
		if err != nil {
			loopErr = err
			return false
		}
		switch cc {
		case ctlBreak:
			return false
		case ctlReturn:
			result = ctlReturn
			return false
		}
		return true
	}
	var found bool
	if len(c.Args) > 1 {
		// A loop member with arguments ("D.attributes(A, "TECH")").
		al, ok := xv.O.(ArgLooper)
		if !ok {
			return ctlNone, errAt(c.P, "%s.%s takes no arguments", xv.T, f.Name)
		}
		var args []Value
		for _, a := range c.Args[1:] {
			v, err := in.eval(a, e)
			if err != nil {
				return ctlNone, err
			}
			args = append(args, v)
		}
		found = al.LoopArgs(f.Name, args, body)
	} else {
		found = xv.O.Loop(f.Name, body)
	}
	if !found {
		return ctlNone, errAt(c.P, "%s has no loop member %s", xv.T, f.Name)
	}
	return result, loopErr
}

func typeOf(o Object) string {
	if o == nil {
		return ""
	}
	return o.Type()
}

// --- expressions --------------------------------------------------------------

func (in *Interp) fail(p Pos, format string, a ...any) (Value, error) {
	return Value{}, errAt(p, format, a...)
}

// eval evaluates an expression.
func (in *Interp) eval(x Expr, e *env) (Value, error) {
	switch x := x.(type) {
	case *IntLit:
		return Int(x.V), nil
	case *RealLit:
		return Real(x.V), nil
	case *CharLit:
		return Char(x.V), nil
	case *StrLit:
		return Str(x.V), nil
	case *Ident:
		if v := e.lookup(x.Name); v != nil {
			return v.V, nil
		}
		if v, ok := in.Consts[x.Name]; ok {
			return v, nil
		}
		if v, ok := constants[x.Name]; ok {
			return v, nil
		}
		if contextNames[x.Name] {
			// "if (board)": whether the editor has one.
			key := x.Name
			if key == "package" {
				key = "footprint"
			}
			ok := false
			if in.Host != nil {
				_, ok = in.Host.Context(key)
			}
			return Bool(ok), nil
		}
		if f := in.builtin(x.Name); f != nil {
			// A builtin used without parentheses: called without
			// arguments.
			return f(&CallCtx{In: in, Call: &Call{P: x.P, Fn: x}, env: e})
		}
		return in.fail(x.P, "unknown identifier %s", x.Name)
	case *Unary:
		return in.unary(x, e)
	case *Postfix:
		r, err := in.ref(x.X, e)
		if err != nil {
			return Value{}, err
		}
		old := r.Get()
		d := int64(1)
		if x.Op == "--" {
			d = -1
		}
		nv, err := addNum(old, d)
		if err != nil {
			return in.fail(x.P, "%v", err)
		}
		if err := r.Set(nv); err != nil {
			return in.fail(x.P, "%v", err)
		}
		return old, nil
	case *Binary:
		return in.binary(x, e)
	case *Assign:
		return in.assign(x, e)
	case *Cond:
		c, err := in.eval(x.C, e)
		if err != nil {
			return Value{}, err
		}
		if c.Truth() {
			return in.eval(x.A, e)
		}
		return in.eval(x.B, e)
	case *Comma:
		var v Value
		for _, y := range x.List {
			var err error
			if v, err = in.eval(y, e); err != nil {
				return Value{}, err
			}
		}
		return v, nil
	case *Index:
		return in.index(x, e)
	case *Member:
		if id, ok := x.X.(*Ident); ok && id.Name == "project" && e.lookup("project") == nil {
			// "if (project.board)": whether the pair's drawing is there.
			ok := false
			if in.Host != nil {
				_, ok = in.Host.Context("project." + x.Name)
			}
			return Bool(ok), nil
		}
		xv, err := in.eval(x.X, e)
		if err != nil {
			return Value{}, err
		}
		if xv.K != KObject {
			return in.fail(x.P, "%s has no member %s", kindName(xv), x.Name)
		}
		if xv.O == nil {
			return in.fail(x.P, "invalid %s object (member %s)", xv.T, x.Name)
		}
		v, ok := xv.O.Member(x.Name)
		if !ok {
			return in.fail(x.P, "%s has no member %s", xv.T, x.Name)
		}
		return v, nil
	case *Call:
		return in.call(x, e)
	case *Cast:
		v, err := in.eval(x.X, e)
		if err != nil {
			return Value{}, err
		}
		c, err := convert(v, x.Type)
		if err != nil {
			return in.fail(x.P, "%v", err)
		}
		return c, nil
	}
	return in.fail(x.At(), "unknown expression")
}

// ref evaluates an assignable expression.
func (in *Interp) ref(x Expr, e *env) (Ref, error) {
	switch x := x.(type) {
	case *Ident:
		v := e.lookup(x.Name)
		if v == nil {
			return nil, errAt(x.P, "unknown variable %s", x.Name)
		}
		return varRef{v}, nil
	case *Index:
		base, err := in.ref(x.X, e)
		if err != nil {
			return nil, err
		}
		iv, err := in.eval(x.I, e)
		if err != nil {
			return nil, err
		}
		i := int(iv.AsInt())
		bv := base.Get()
		switch bv.K {
		case KArray:
			if i < 0 {
				return nil, errAt(x.P, "negative index %d", i)
			}
			return elemRef{bv.A, i}, nil
		case KString:
			return charRef{base, i}, nil
		}
		return nil, errAt(x.P, "a %s can't be indexed", kindName(bv))
	}
	return nil, errAt(x.At(), "not assignable")
}

func (in *Interp) index(x *Index, e *env) (Value, error) {
	bv, err := in.eval(x.X, e)
	if err != nil {
		return Value{}, err
	}
	iv, err := in.eval(x.I, e)
	if err != nil {
		return Value{}, err
	}
	if bv.K != KObject && bv.O != nil {
		// A member that is a value and also takes an index
		// ("P.diameter[LAYER_TOP]", "E.smashed["VALUE"]").
		if ix, ok := bv.O.(Indexer); ok {
			v, err := ix.Index(iv)
			if err != nil {
				return in.fail(x.P, "%v", err)
			}
			return v, nil
		}
	}
	switch bv.K {
	case KArray:
		i := int(iv.AsInt())
		if i < 0 || i >= len(bv.A.V) {
			return zero(bv.A.Elem), nil
		}
		return bv.A.V[i], nil
	case KString:
		i := int(iv.AsInt())
		if i < 0 || i >= len(bv.S) {
			return Char(0), nil
		}
		return Char(int64(bv.S[i])), nil
	case KObject:
		if ix, ok := bv.O.(Indexer); ok && bv.O != nil {
			v, err := ix.Index(iv)
			if err != nil {
				return in.fail(x.P, "%v", err)
			}
			return v, nil
		}
	}
	return in.fail(x.P, "a %s can't be indexed", kindName(bv))
}

func (in *Interp) unary(x *Unary, e *env) (Value, error) {
	if x.Op == "++" || x.Op == "--" {
		r, err := in.ref(x.X, e)
		if err != nil {
			return Value{}, err
		}
		d := int64(1)
		if x.Op == "--" {
			d = -1
		}
		nv, err := addNum(r.Get(), d)
		if err != nil {
			return in.fail(x.P, "%v", err)
		}
		if err := r.Set(nv); err != nil {
			return in.fail(x.P, "%v", err)
		}
		return r.Get(), nil
	}
	v, err := in.eval(x.X, e)
	if err != nil {
		return Value{}, err
	}
	switch x.Op {
	case "!":
		return Bool(!v.Truth()), nil
	case "~":
		if v.K != KInt && v.K != KChar {
			return in.fail(x.P, "~ needs an int")
		}
		if v.K == KChar {
			return Char(^v.I), nil
		}
		return Int(^v.I), nil
	case "-":
		switch v.K {
		case KReal:
			return Real(-v.R), nil
		case KInt, KChar:
			return Int(-v.I), nil
		}
		return in.fail(x.P, "- needs a number")
	case "+":
		if !isNumber(v) {
			return in.fail(x.P, "+ needs a number")
		}
		return v, nil
	}
	return in.fail(x.P, "unknown operator %s", x.Op)
}

// addNum adds d to a char, int or real (++ and --).
func addNum(v Value, d int64) (Value, error) {
	switch v.K {
	case KChar:
		return Char(v.I + d), nil
	case KInt:
		return Int(v.I + d), nil
	case KReal:
		return Real(v.R + float64(d)), nil
	}
	return Value{}, fmt.Errorf("++ and -- need a number")
}

func (in *Interp) binary(x *Binary, e *env) (Value, error) {
	if x.Op == "&&" || x.Op == "||" {
		a, err := in.eval(x.X, e)
		if err != nil {
			return Value{}, err
		}
		if x.Op == "&&" && !a.Truth() {
			return Int(0), nil
		}
		if x.Op == "||" && a.Truth() {
			return Int(1), nil
		}
		b, err := in.eval(x.Y, e)
		if err != nil {
			return Value{}, err
		}
		return Bool(b.Truth()), nil
	}
	a, err := in.eval(x.X, e)
	if err != nil {
		return Value{}, err
	}
	b, err := in.eval(x.Y, e)
	if err != nil {
		return Value{}, err
	}
	v, err := binop(x.Op, a, b)
	if err != nil {
		return in.fail(x.P, "%v", err)
	}
	return v, nil
}

// binop applies a binary operator.
func binop(op string, a, b Value) (Value, error) {
	switch op {
	case "==", "!=", "<", "<=", ">", ">=":
		c, err := compare(a, b)
		if err != nil {
			return Value{}, err
		}
		switch op {
		case "==":
			return Bool(c == 0), nil
		case "!=":
			return Bool(c != 0), nil
		case "<":
			return Bool(c < 0), nil
		case "<=":
			return Bool(c <= 0), nil
		case ">":
			return Bool(c > 0), nil
		}
		return Bool(c >= 0), nil
	}
	if a.K == KString {
		if op != "+" {
			return Value{}, fmt.Errorf("operator %s on a string", op)
		}
		switch b.K {
		case KString:
			return Str(a.S + b.S), nil
		case KChar, KInt:
			return Str(a.S + b.AsString()), nil
		}
		return Value{}, fmt.Errorf("can't add a %s to a string", kindName(b))
	}
	if !isNumber(a) || !isNumber(b) {
		if b.K == KString && op == "+" && isNumber(a) {
			// char + string (rare): as a string.
			return Str(a.AsString() + b.S), nil
		}
		return Value{}, fmt.Errorf("operator %s on a %s and a %s", op, kindName(a), kindName(b))
	}
	switch op {
	case "<<", ">>", "&", "|", "^":
		if a.K == KReal || b.K == KReal {
			return Value{}, fmt.Errorf("operator %s on a real", op)
		}
		var r int64
		switch op {
		case "<<":
			r = int64(int32(a.I) << uint(b.I&31))
		case ">>":
			r = int64(int32(a.I) >> uint(b.I&31))
		case "&":
			r = a.I & b.I
		case "|":
			r = a.I | b.I
		case "^":
			r = a.I ^ b.I
		}
		if a.K == KChar && b.K == KChar {
			return Char(r), nil
		}
		return Int(r), nil
	}
	if a.K == KReal || b.K == KReal {
		x, y := a.AsReal(), b.AsReal()
		switch op {
		case "+":
			return Real(x + y), nil
		case "-":
			return Real(x - y), nil
		case "*":
			return Real(x * y), nil
		case "/":
			return Real(x / y), nil
		case "%":
			return Real(math.Mod(x, y)), nil
		}
		return Value{}, fmt.Errorf("unknown operator %s", op)
	}
	x, y := a.I, b.I
	var r int64
	switch op {
	case "+":
		r = x + y
	case "-":
		r = x - y
	case "*":
		r = x * y
	case "/":
		if y == 0 {
			return Value{}, fmt.Errorf("division by zero")
		}
		r = x / y
	case "%":
		if y == 0 {
			return Value{}, fmt.Errorf("division by zero")
		}
		r = x % y
	default:
		return Value{}, fmt.Errorf("unknown operator %s", op)
	}
	if a.K == KChar && b.K == KChar {
		return Char(r), nil
	}
	return Int(r), nil
}

// compare orders two values: strings by their bytes, numbers by value.
func compare(a, b Value) (int, error) {
	if a.K == KString || b.K == KString {
		if a.K == KString && b.K == KString {
			return strings.Compare(a.S, b.S), nil
		}
		// A string and a character: as strings ("" == 0).
		return strings.Compare(a.AsString(), b.AsString()), nil
	}
	if a.K == KObject || b.K == KObject {
		if a.K == KObject && b.K == KObject {
			if a.O == b.O {
				return 0, nil
			}
			return 1, nil
		}
		return 0, fmt.Errorf("objects can't be compared")
	}
	if a.K == KReal || b.K == KReal {
		x, y := a.AsReal(), b.AsReal()
		switch {
		case x < y:
			return -1, nil
		case x > y:
			return 1, nil
		}
		return 0, nil
	}
	switch {
	case a.I < b.I:
		return -1, nil
	case a.I > b.I:
		return 1, nil
	}
	return 0, nil
}

func equal(a, b Value) bool {
	c, err := compare(a, b)
	return err == nil && c == 0
}

func (in *Interp) assign(x *Assign, e *env) (Value, error) {
	r, err := in.ref(x.L, e)
	if err != nil {
		return Value{}, err
	}
	v, err := in.eval(x.R, e)
	if err != nil {
		return Value{}, err
	}
	if x.Op != "=" {
		op := strings.TrimSuffix(x.Op, "=")
		if v, err = binop(op, r.Get(), v); err != nil {
			return in.fail(x.P, "%v", err)
		}
	} else if r.Type().Array && v.K == KArray {
		v = copyArray(v)
	}
	if err := r.Set(v); err != nil {
		return in.fail(x.P, "%v", err)
	}
	return r.Get(), nil
}

// --- calls ---------------------------------------------------------------------

func (in *Interp) builtin(name string) Builtin {
	if f, ok := in.Funcs[name]; ok {
		return f
	}
	return builtins[name]
}

func (in *Interp) call(c *Call, e *env) (Value, error) {
	switch f := c.Fn.(type) {
	case *Ident:
		if fd := in.funcs[f.Name]; fd != nil && e.lookup(f.Name) == nil {
			args := make([]Value, len(c.Args))
			for i, a := range c.Args {
				v, err := in.eval(a, e)
				if err != nil {
					return Value{}, err
				}
				args[i] = v
			}
			return in.callUser(fd, args, c.P)
		}
		if b := in.builtin(f.Name); b != nil {
			v, err := b(&CallCtx{In: in, Call: c, env: e})
			if err != nil {
				var ex *ExitError
				if errors.As(err, &ex) || errors.Is(err, ErrStopped) {
					return Value{}, err
				}
				var pe *Error
				if !errors.As(err, &pe) {
					err = errAt(c.P, "%s: %v", f.Name, err)
				}
			}
			return v, err
		}
		if contextNames[f.Name] && c.Body != nil {
			_, err := in.contextStmt(f.Name, c, e)
			return Value{}, err
		}
		return in.fail(c.P, "unknown function %s", f.Name)
	case *Member:
		if c.Body != nil {
			_, err := in.bodyCall(c, e)
			return Value{}, err
		}
		return in.fail(c.P, "%s is not a function", f.Name)
	}
	return in.fail(c.P, "not a function")
}

func (in *Interp) callUser(fd *FuncDecl, args []Value, at Pos) (Value, error) {
	if len(args) != len(fd.Params) {
		return in.fail(at, "%s takes %d arguments, not %d", fd.Name, len(fd.Params), len(args))
	}
	in.depth++
	defer func() { in.depth-- }()
	if in.depth > 2000 {
		return in.fail(at, "%s: too deep", fd.Name)
	}
	fe := in.global.child()
	ret := &Var{T: fd.Type, V: zero(fd.Type.Base)}
	fe.vars["\x00ret"] = ret
	for i, p := range fd.Params {
		v := args[i]
		if p.Type.Array {
			if v.K != KArray {
				return in.fail(at, "%s: argument %d must be an array", fd.Name, i+1)
			}
			v = copyArray(v)
		} else {
			c, err := convert(v, p.Type.Base)
			if err != nil {
				return in.fail(at, "%s: argument %d: %v", fd.Name, i+1, err)
			}
			v = c
		}
		fe.vars[p.Name] = &Var{T: p.Type, V: v}
	}
	if _, err := in.exec(fd.Body, fe); err != nil {
		return Value{}, err
	}
	if fd.Type.Base == "void" {
		return Value{}, nil
	}
	v, err := convert(ret.V, fd.Type.Base)
	if err != nil {
		return ret.V, nil
	}
	return v, nil
}

// CallCtx is a builtin's view of its call.
type CallCtx struct {
	In   *Interp
	Call *Call
	env  *env
}

// N is the number of arguments.
func (c *CallCtx) N() int { return len(c.Call.Args) }

// Pos is the call's place.
func (c *CallCtx) Pos() Pos { return c.Call.P }

// Arg evaluates argument i.
func (c *CallCtx) Arg(i int) (Value, error) {
	if i >= len(c.Call.Args) {
		return Value{}, errAt(c.Call.P, "missing argument %d", i+1)
	}
	return c.In.eval(c.Call.Args[i], c.env)
}

// Ref evaluates argument i as a place (a variable, an array or an
// element of one).
func (c *CallCtx) Ref(i int) (Ref, error) {
	if i >= len(c.Call.Args) {
		return nil, errAt(c.Call.P, "missing argument %d", i+1)
	}
	return c.In.ref(c.Call.Args[i], c.env)
}

// ArgExpr is argument i's expression.
func (c *CallCtx) ArgExpr(i int) Expr { return c.Call.Args[i] }

// Body is the call's statement (nil when none).
func (c *CallCtx) Body() Stmt { return c.Call.Body }

// RunBody runs the call's statement in the caller's scope; break and
// continue end it.
func (c *CallCtx) RunBody() error {
	if c.Call.Body == nil {
		return nil
	}
	_, err := c.In.exec(c.Call.Body, c.env.child())
	return err
}

// Closure returns the statement as a function to run later (a button's
// action), in the scope it was given in.
func (c *CallCtx) Closure() func() error {
	body, e, in := c.Call.Body, c.env, c.In
	if body == nil {
		return nil
	}
	return func() error {
		_, err := in.exec(body, e.child())
		return err
	}
}

// Eval evaluates an expression in the call's scope (a later re-read of a
// bound variable).
func (c *CallCtx) Eval(x Expr) (Value, error) { return c.In.eval(x, c.env) }

// RefOf evaluates an expression as a place in the call's scope.
func (c *CallCtx) RefOf(x Expr) (Ref, error) { return c.In.ref(x, c.env) }

// HasOutput reports whether printf has somewhere to write: an output()
// statement, or Stdout.
func (in *Interp) HasOutput() bool { return len(in.out) > 0 || in.Stdout != nil }

// Write sends printf output to the current output (output() or Stdout).
func (in *Interp) Write(s string) {
	w := in.Stdout
	if n := len(in.out); n > 0 {
		w = in.out[n-1]
	}
	if w != nil {
		io.WriteString(w, s)
	}
}

// PushOutput and PopOutput nest output() statements.
func (in *Interp) PushOutput(w io.Writer) { in.out = append(in.out, w) }
func (in *Interp) PopOutput()             { in.out = in.out[:len(in.out)-1] }

// Exit ends the program (exit()).
func Exit(code int, command string) error { return &ExitError{Code: code, Command: command} }
