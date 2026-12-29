package ulp

import (
	"fmt"
	"path/filepath"
)

// Helpers shared by the builtin function files.

// argStr evaluates argument i as a string.
func argStr(c *CallCtx, i int) (string, error) {
	v, err := c.Arg(i)
	if err != nil {
		return "", err
	}
	return v.AsString(), nil
}

// argInt evaluates argument i as an int.
func argInt(c *CallCtx, i int) (int64, error) {
	v, err := c.Arg(i)
	if err != nil {
		return 0, err
	}
	if !isNumber(v) {
		return 0, fmt.Errorf("argument %d must be a number, not a %s", i+1, kindName(v))
	}
	return v.AsInt(), nil
}

// argReal evaluates argument i as a real.
func argReal(c *CallCtx, i int) (float64, error) {
	v, err := c.Arg(i)
	if err != nil {
		return 0, err
	}
	if !isNumber(v) {
		return 0, fmt.Errorf("argument %d must be a number, not a %s", i+1, kindName(v))
	}
	return v.AsReal(), nil
}

// argChar evaluates argument i as a character (a string gives its first
// character).
func argChar(c *CallCtx, i int) (byte, error) {
	v, err := c.Arg(i)
	if err != nil {
		return 0, err
	}
	if v.K == KString {
		if v.S == "" {
			return 0, nil
		}
		return v.S[0], nil
	}
	return byte(v.AsInt()), nil
}

// arrayRef evaluates argument i as an array variable a builtin writes
// into (fileglob, strsplit, xmltags...).
func arrayRef(c *CallCtx, i int) (*Array, error) {
	r, err := c.Ref(i)
	if err != nil {
		return nil, err
	}
	v := r.Get()
	if v.K != KArray || v.A == nil {
		return nil, fmt.Errorf("argument %d must be an array", i+1)
	}
	return v.A, nil
}

// arrayArg evaluates argument i as an array the builtin reads (or sorts in
// place).
func arrayArg(c *CallCtx, i int) (*Array, error) {
	v, err := c.Arg(i)
	if err != nil {
		return nil, err
	}
	if v.K != KArray || v.A == nil {
		return nil, fmt.Errorf("argument %d must be an array", i+1)
	}
	return v.A, nil
}

// fillArray replaces an array's contents, converting each value to the
// array's element type.
func fillArray(a *Array, vals []Value) error {
	out := make([]Value, 0, len(vals))
	for _, v := range vals {
		cv, err := convert(v, a.Elem)
		if err != nil {
			return err
		}
		out = append(out, cv)
	}
	a.V = out
	return nil
}

// fillStrings replaces an array's contents with strings.
func fillStrings(a *Array, ss []string) error {
	vals := make([]Value, len(ss))
	for i, s := range ss {
		vals[i] = Str(s)
	}
	return fillArray(a, vals)
}

// StringArray makes a string array value (the host puts path_lbr[],
// used_libraries[]... in Interp.Consts with it).
func StringArray(ss []string) Value {
	a := &Array{Elem: "string"}
	for _, s := range ss {
		a.V = append(a.V, Str(s))
	}
	return Value{K: KArray, A: a, T: "string"}
}

// resolve makes a relative file name relative to the interpreter's Dir.
func resolve(c *CallCtx, name string) string {
	if name == "" || filepath.IsAbs(name) || c.In.Dir == "" {
		return name
	}
	if name[0] == '/' || name[0] == '\\' {
		return name // rooted on the current drive
	}
	return filepath.Join(c.In.Dir, name)
}
