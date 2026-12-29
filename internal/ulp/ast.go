package ulp

// Type is a declared type: a basic type (char, int, real, string, void)
// or an object type (UL_BOARD...), possibly an array.
type Type struct {
	Base    string
	Array   bool
	Numeric bool // "numeric string a[]": sort() sorts alphanumerically
}

// Expr is an expression.
type Expr interface{ At() Pos }

type (
	IntLit struct {
		P Pos
		V int64
	}
	RealLit struct {
		P Pos
		V float64
	}
	CharLit struct {
		P Pos
		V int64
	}
	StrLit struct {
		P Pos
		V string
	}
	Ident struct {
		P    Pos
		Name string
	}
	Unary struct {
		P  Pos
		Op string // ! ~ - + ++ -- (prefix)
		X  Expr
	}
	Postfix struct {
		P  Pos
		Op string // ++ --
		X  Expr
	}
	Binary struct {
		P    Pos
		Op   string
		X, Y Expr
	}
	Assign struct {
		P    Pos
		Op   string // = += -= ...
		L, R Expr
	}
	Cond struct {
		P       Pos
		C, A, B Expr
	}
	Comma struct {
		P    Pos
		List []Expr
	}
	Index struct {
		P    Pos
		X, I Expr
	}
	Member struct {
		P    Pos
		X    Expr
		Name string
	}
	// Call is a function call, a builtin statement (board(B) stmt,
	// output("f") stmt, dlgDialog("t") { }) or a loop member
	// (B.elements(E) stmt) when Body is set.
	Call struct {
		P    Pos
		Fn   Expr // *Ident or *Member
		Args []Expr
		Body Stmt
	}
	Cast struct {
		P    Pos
		Type string
		X    Expr
	}
)

func (e *IntLit) At() Pos  { return e.P }
func (e *RealLit) At() Pos { return e.P }
func (e *CharLit) At() Pos { return e.P }
func (e *StrLit) At() Pos  { return e.P }
func (e *Ident) At() Pos   { return e.P }
func (e *Unary) At() Pos   { return e.P }
func (e *Postfix) At() Pos { return e.P }
func (e *Binary) At() Pos  { return e.P }
func (e *Assign) At() Pos  { return e.P }
func (e *Cond) At() Pos    { return e.P }
func (e *Comma) At() Pos   { return e.P }
func (e *Index) At() Pos   { return e.P }
func (e *Member) At() Pos  { return e.P }
func (e *Call) At() Pos    { return e.P }
func (e *Cast) At() Pos    { return e.P }

// Stmt is a statement.
type Stmt interface{ at() Pos }

// VarSpec is one variable of a definition.
type VarSpec struct {
	Name     string
	Array    bool
	Init     Expr
	InitList []Expr // "= { 1, 2, 3 }"
	HasList  bool
}

// Param is a function parameter.
type Param struct {
	Type Type
	Name string
}

type (
	Block struct {
		P    Pos
		List []Stmt
	}
	ExprStmt struct {
		P Pos
		X Expr
	}
	Decl struct {
		P    Pos
		Type Type
		Vars []VarSpec
	}
	EnumDecl struct {
		P      Pos
		Names  []string
		Values []Expr // nil: the previous value plus one
	}
	If struct {
		P          Pos
		C          Expr
		Then, Else Stmt
	}
	While struct {
		P    Pos
		C    Expr
		Body Stmt
	}
	DoWhile struct {
		P    Pos
		Body Stmt
		C    Expr
	}
	For struct {
		P    Pos
		Init Stmt // *Decl or *ExprStmt, or nil
		C    Expr
		Post Expr
		Body Stmt
	}
	Switch struct {
		P    Pos
		X    Expr
		Body *Block
	}
	CaseLabel struct {
		P       Pos
		X       Expr // nil: default
		Default bool
	}
	Break    struct{ P Pos }
	Continue struct{ P Pos }
	Return   struct {
		P Pos
		X Expr
	}
	FuncDecl struct {
		P      Pos
		Type   Type
		Name   string
		Params []Param
		Body   *Block // nil: a prototype
	}
	Empty struct{ P Pos }
)

func (s *Block) at() Pos     { return s.P }
func (s *ExprStmt) at() Pos  { return s.P }
func (s *Decl) at() Pos      { return s.P }
func (s *EnumDecl) at() Pos  { return s.P }
func (s *If) at() Pos        { return s.P }
func (s *While) at() Pos     { return s.P }
func (s *DoWhile) at() Pos   { return s.P }
func (s *For) at() Pos       { return s.P }
func (s *Switch) at() Pos    { return s.P }
func (s *CaseLabel) at() Pos { return s.P }
func (s *Break) at() Pos     { return s.P }
func (s *Continue) at() Pos  { return s.P }
func (s *Return) at() Pos    { return s.P }
func (s *FuncDecl) at() Pos  { return s.P }
func (s *Empty) at() Pos     { return s.P }

// Program is a parsed ULP with its includes.
type Program struct {
	File  string
	Usage string
	Items []Stmt // top level definitions and statements in order
}
