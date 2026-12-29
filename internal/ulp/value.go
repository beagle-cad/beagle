package ulp

import (
	"fmt"
	"math"
	"strconv"
)

// Kind is a value's kind.
type Kind int

const (
	KVoid Kind = iota
	KChar
	KInt
	KReal
	KString
	KObject
	KArray
)

// Value is a ULP value. Objects carry their type name (T) so that an
// invalid (unset) object variable still has a type.
type Value struct {
	K Kind
	I int64
	R float64
	S string
	O Object
	T string // the object type name (KObject) or the element type (KArray)
	A *Array
}

// Array is a ULP array: it grows when an element past its end is set.
type Array struct {
	Elem    string // the element type: char, int, real, string or an object type
	Numeric bool   // "numeric string": sort() sorts alphanumerically
	V       []Value
}

// Object is an Eagle object (UL_BOARD, UL_ELEMENT...): data members,
// loop members and, for some, an index ("E.attribute["NAME"]").
type Object interface {
	// Type is the object type name ("UL_ELEMENT").
	Type() string
	// Member returns a data member. ok is false for a name the type does
	// not have.
	Member(name string) (v Value, ok bool)
	// Loop calls f for each object of a loop member in order; f returning
	// false stops the loop (break). ok is false for a name the type does
	// not have.
	Loop(name string, f func(Object) bool) (ok bool)
}

// ArgLooper is an object with loop members that take arguments after
// the loop variable ("D.attributes(A, "TECH")", "P.contours(W, i)").
type ArgLooper interface {
	LoopArgs(name string, args []Value, f func(Object) bool) (ok bool)
}

// Indexer is an object member used with [] ("E.attribute["VALUE"]").
type Indexer interface {
	Index(key Value) (Value, error)
}

// Constructors.
func Int(i int64) Value    { return Value{K: KInt, I: int64(int32(i))} }
func Char(c int64) Value   { return Value{K: KChar, I: c & 0xff} }
func Real(r float64) Value { return Value{K: KReal, R: r} }
func Str(s string) Value   { return Value{K: KString, S: s} }
func Obj(o Object) Value {
	if o == nil {
		return Value{K: KObject}
	}
	return Value{K: KObject, O: o, T: o.Type()}
}

// Bool is a ULP truth value (int 1 or 0).
func Bool(b bool) Value {
	if b {
		return Int(1)
	}
	return Int(0)
}

// Truth is a value's truth: nonzero numbers, non-empty strings, valid
// objects.
func (v Value) Truth() bool {
	switch v.K {
	case KChar, KInt:
		return v.I != 0
	case KReal:
		return v.R != 0
	case KString:
		return v.S != ""
	case KObject:
		return v.O != nil
	case KArray:
		return v.A != nil && len(v.A.V) > 0
	}
	return false
}

// AsInt converts a number to an int (reals are truncated).
func (v Value) AsInt() int64 {
	switch v.K {
	case KChar, KInt:
		return v.I
	case KReal:
		if math.IsNaN(v.R) || math.IsInf(v.R, 0) {
			return 0
		}
		return int64(int32(int64(v.R)))
	case KString:
		n, _ := strconv.ParseInt(v.S, 10, 64)
		return n
	}
	return 0
}

// AsReal converts a number to a real.
func (v Value) AsReal() float64 {
	switch v.K {
	case KChar, KInt:
		return float64(v.I)
	case KReal:
		return v.R
	case KString:
		f, _ := strconv.ParseFloat(v.S, 64)
		return f
	}
	return 0
}

// AsString is a string value's text; a char or int is that character.
func (v Value) AsString() string {
	switch v.K {
	case KString:
		return v.S
	case KChar, KInt:
		if v.I == 0 {
			return ""
		}
		return string([]byte{byte(v.I)})
	case KReal:
		return strconv.FormatFloat(v.R, 'g', -1, 64)
	}
	return ""
}

func (v Value) String() string {
	switch v.K {
	case KChar:
		return fmt.Sprintf("'%c'", rune(v.I))
	case KInt:
		return strconv.FormatInt(v.I, 10)
	case KReal:
		return strconv.FormatFloat(v.R, 'g', -1, 64)
	case KString:
		return strconv.Quote(v.S)
	case KObject:
		if v.O == nil {
			return v.T + "(invalid)"
		}
		return v.T
	case KArray:
		return fmt.Sprintf("%s[%d]", v.A.Elem, len(v.A.V))
	}
	return "void"
}

// zero is the initial value of a type.
func zero(base string) Value {
	switch base {
	case "char":
		return Char(0)
	case "int":
		return Int(0)
	case "real":
		return Real(0)
	case "string":
		return Str("")
	case "void":
		return Value{}
	}
	return Value{K: KObject, T: base}
}

// convert converts a value for a variable of a basic or object type.
func convert(v Value, base string) (Value, error) {
	switch base {
	case "char":
		if v.K == KString {
			if v.S == "" {
				return Char(0), nil
			}
			return Char(int64(v.S[0])), nil
		}
		if !isNumber(v) {
			return Value{}, fmt.Errorf("a %s can't be a char", kindName(v))
		}
		return Char(v.AsInt()), nil
	case "int":
		if !isNumber(v) {
			return Value{}, fmt.Errorf("a %s can't be an int", kindName(v))
		}
		if v.K == KReal {
			return Int(int64(v.R)), nil
		}
		return Int(v.I), nil
	case "real":
		if !isNumber(v) {
			return Value{}, fmt.Errorf("a %s can't be a real", kindName(v))
		}
		return Real(v.AsReal()), nil
	case "string":
		switch v.K {
		case KString:
			return v, nil
		case KChar, KInt:
			return Str(v.AsString()), nil
		}
		return Value{}, fmt.Errorf("a %s can't be a string", kindName(v))
	case "void":
		return Value{}, nil
	}
	if v.K != KObject {
		return Value{}, fmt.Errorf("a %s can't be a %s", kindName(v), base)
	}
	if v.O != nil && v.O.Type() != base && !compatibleTypes(v.O.Type(), base) {
		return Value{}, fmt.Errorf("a %s can't be a %s", v.O.Type(), base)
	}
	return Value{K: KObject, O: v.O, T: base}, nil
}

// compatibleTypes are the object type aliases (UL_PACKAGE is
// UL_FOOTPRINT since Eagle 9.1).
func compatibleTypes(a, b string) bool {
	alias := func(s string) string {
		if s == "UL_PACKAGE" {
			return "UL_FOOTPRINT"
		}
		return s
	}
	return alias(a) == alias(b)
}

func isNumber(v Value) bool { return v.K == KChar || v.K == KInt || v.K == KReal }

func kindName(v Value) string {
	switch v.K {
	case KChar:
		return "char"
	case KInt:
		return "int"
	case KReal:
		return "real"
	case KString:
		return "string"
	case KObject:
		return v.T
	case KArray:
		return "array"
	}
	return "void"
}
