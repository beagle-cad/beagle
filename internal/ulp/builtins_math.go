package ulp

import (
	"fmt"
	"math"
	"strconv"
)

// The mathematical functions. An argument outside a function's domain
// stops the program with a message showing the actual argument values, as
// Eagle does ("Invalid argument in call to 'sqrt(-2)'").

func init() {
	real1 := func(name string, f func(float64) float64, ok func(float64) bool) {
		Register(name, func(c *CallCtx) (Value, error) {
			x, err := argReal(c, 0)
			if err != nil {
				return Real(0), err
			}
			if ok != nil && !ok(x) {
				return Real(0), domainError(c, name, x)
			}
			return Real(f(x)), nil
		})
	}
	real1("acos", math.Acos, func(x float64) bool { return x >= -1 && x <= 1 })
	real1("asin", math.Asin, func(x float64) bool { return x >= -1 && x <= 1 })
	real1("atan", math.Atan, nil)
	real1("cos", math.Cos, nil)
	real1("sin", math.Sin, nil)
	real1("tan", math.Tan, nil)
	real1("exp", math.Exp, nil)
	real1("log", math.Log, func(x float64) bool { return x > 0 })
	real1("log10", math.Log10, func(x float64) bool { return x > 0 })
	real1("sqrt", math.Sqrt, func(x float64) bool { return x >= 0 })
	real1("ceil", math.Ceil, nil)
	real1("floor", math.Floor, nil)
	real1("round", math.Round, nil) // halves away from zero, like C
	real1("trunc", math.Trunc, nil)
	real1("frac", func(x float64) float64 { return x - math.Trunc(x) }, nil)
	Register("pow", func(c *CallCtx) (Value, error) {
		x, err := argReal(c, 0)
		if err != nil {
			return Real(0), err
		}
		y, err := argReal(c, 1)
		if err != nil {
			return Real(0), err
		}
		if (x < 0 && y != math.Trunc(y)) || (x == 0 && y < 0) {
			return Real(0), domainError(c, "pow", x, y)
		}
		return Real(math.Pow(x, y)), nil
	})

	// abs, max and min keep their arguments' (larger) type: char, int or
	// real.
	Register("abs", func(c *CallCtx) (Value, error) {
		v, err := numArg(c, 0)
		if err != nil {
			return Int(0), err
		}
		switch v.K {
		case KReal:
			return Real(math.Abs(v.R)), nil
		case KChar:
			return v, nil // chars are unsigned
		}
		if v.I < 0 {
			return Int(-v.I), nil
		}
		return v, nil
	})
	minmax := func(name string, isMax bool) {
		Register(name, func(c *CallCtx) (Value, error) {
			a, err := numArg(c, 0)
			if err != nil {
				return Int(0), err
			}
			b, err := numArg(c, 1)
			if err != nil {
				return Int(0), err
			}
			k := a.K
			if b.K > k {
				k = b.K // KChar < KInt < KReal
			}
			cmp, _ := compare(a, b)
			r := a
			if (isMax && cmp < 0) || (!isMax && cmp > 0) {
				r = b
			}
			switch k {
			case KReal:
				return Real(r.AsReal()), nil
			case KInt:
				return Int(r.AsInt()), nil
			}
			return Char(r.AsInt()), nil
		})
	}
	minmax("max", true)
	minmax("min", false)
}

// numArg evaluates argument i, which must be a char, an int or a real.
func numArg(c *CallCtx, i int) (Value, error) {
	v, err := c.Arg(i)
	if err != nil {
		return Value{}, err
	}
	if !isNumber(v) {
		return Value{}, fmt.Errorf("argument %d must be a char, an int or a real, not a %s", i+1, kindName(v))
	}
	return v, nil
}

// domainError is the message of a math function called outside its
// domain.
func domainError(c *CallCtx, name string, args ...float64) error {
	s := ""
	for i, a := range args {
		if i > 0 {
			s += ", "
		}
		s += strconv.FormatFloat(a, 'g', -1, 64)
	}
	return errAt(c.Pos(), "Invalid argument in call to '%s(%s)'", name, s)
}
