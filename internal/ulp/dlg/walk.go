package dlg

import "beagle/internal/ulp"

// callsSelectionChanged tells whether a list's statement calls
// dlgSelectionChanged, directly or in a function it calls: Eagle then
// also runs it when only the selection changes.
func callsSelectionChanged(prog *ulp.Program, body ulp.Stmt) bool {
	funcs := map[string]*ulp.FuncDecl{}
	if prog != nil {
		for _, it := range prog.Items {
			if f, ok := it.(*ulp.FuncDecl); ok && f.Body != nil {
				funcs[f.Name] = f
			}
		}
	}
	w := &walker{funcs: funcs, seen: map[string]bool{}}
	w.stmt(body)
	return w.found
}

type walker struct {
	funcs map[string]*ulp.FuncDecl
	seen  map[string]bool
	found bool
}

func (w *walker) stmt(s ulp.Stmt) {
	if s == nil || w.found {
		return
	}
	switch s := s.(type) {
	case *ulp.Block:
		for _, x := range s.List {
			w.stmt(x)
		}
	case *ulp.ExprStmt:
		w.expr(s.X)
	case *ulp.Decl:
		for _, v := range s.Vars {
			w.expr(v.Init)
			for _, x := range v.InitList {
				w.expr(x)
			}
		}
	case *ulp.If:
		w.expr(s.C)
		w.stmt(s.Then)
		w.stmt(s.Else)
	case *ulp.While:
		w.expr(s.C)
		w.stmt(s.Body)
	case *ulp.DoWhile:
		w.stmt(s.Body)
		w.expr(s.C)
	case *ulp.For:
		w.stmt(s.Init)
		w.expr(s.C)
		w.expr(s.Post)
		w.stmt(s.Body)
	case *ulp.Switch:
		w.expr(s.X)
		if s.Body != nil {
			w.stmt(s.Body)
		}
	case *ulp.Return:
		w.expr(s.X)
	}
}

func (w *walker) expr(x ulp.Expr) {
	if x == nil || w.found {
		return
	}
	switch x := x.(type) {
	case *ulp.Unary:
		w.expr(x.X)
	case *ulp.Postfix:
		w.expr(x.X)
	case *ulp.Binary:
		w.expr(x.X)
		w.expr(x.Y)
	case *ulp.Assign:
		w.expr(x.L)
		w.expr(x.R)
	case *ulp.Cond:
		w.expr(x.C)
		w.expr(x.A)
		w.expr(x.B)
	case *ulp.Comma:
		for _, y := range x.List {
			w.expr(y)
		}
	case *ulp.Index:
		w.expr(x.X)
		w.expr(x.I)
	case *ulp.Member:
		w.expr(x.X)
	case *ulp.Cast:
		w.expr(x.X)
	case *ulp.Ident:
		if x.Name == "dlgSelectionChanged" {
			w.found = true
		}
	case *ulp.Call:
		if id, ok := x.Fn.(*ulp.Ident); ok {
			if id.Name == "dlgSelectionChanged" {
				w.found = true
				return
			}
			if f := w.funcs[id.Name]; f != nil && !w.seen[id.Name] {
				w.seen[id.Name] = true
				w.stmt(f.Body)
			}
		} else {
			w.expr(x.Fn)
		}
		for _, a := range x.Args {
			w.expr(a)
		}
		w.stmt(x.Body)
	}
}
