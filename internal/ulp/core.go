package ulp

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The builtins the language itself needs: printf, sprintf, output, exit
// and strlen.

func init() {
	Register("printf", func(c *CallCtx) (Value, error) {
		if !c.In.HasOutput() {
			// Eagle stops a printf outside output() with an Error.
			return Int(-1), fmt.Errorf("no output file (printf needs an output() statement)")
		}
		s, err := formatCall(c, 0)
		if err != nil {
			return Int(-1), err
		}
		c.In.Write(s)
		return Int(int64(len(s))), nil
	})
	Register("sprintf", func(c *CallCtx) (Value, error) {
		r, err := c.Ref(0)
		if err != nil {
			return Int(-1), err
		}
		s, err := formatCall(c, 1)
		if err != nil {
			return Int(-1), err
		}
		if i := strings.IndexByte(s, 0); i >= 0 {
			s = s[:i] // sprintf drops what follows a binary zero
		}
		if err := r.Set(Str(s)); err != nil {
			return Int(-1), err
		}
		return Int(int64(len(s))), nil
	})
	Register("exit", func(c *CallCtx) (Value, error) {
		if c.N() == 0 {
			return Value{}, Exit(0, "")
		}
		v, err := c.Arg(0)
		if err != nil {
			return Value{}, err
		}
		if v.K == KString {
			return Value{}, Exit(0, v.S)
		}
		return Value{}, Exit(int(v.AsInt()), "")
	})
	Register("output", output)
	Register("strlen", func(c *CallCtx) (Value, error) {
		v, err := c.Arg(0)
		if err != nil {
			return Value{}, err
		}
		return Int(int64(len(v.AsString()))), nil
	})
}

// output is the output(file[, mode]) statement: printf in its statement
// writes to the file (relative names in the interpreter's Dir).
func output(c *CallCtx) (Value, error) {
	nv, err := c.Arg(0)
	if err != nil {
		return Value{}, err
	}
	name := nv.AsString()
	mode := "wt"
	if c.N() > 1 {
		mv, err := c.Arg(1)
		if err != nil {
			return Value{}, err
		}
		mode = mv.AsString()
	}
	ext := strings.ToLower(filepath.Ext(name))
	if (ext == ".brd" || ext == ".sch" || ext == ".lbr") && !strings.Contains(mode, "F") {
		return Value{}, fmt.Errorf("output: won't write a drawing file (%s)", filepath.Base(name))
	}
	if !filepath.IsAbs(name) && c.In.Dir != "" {
		name = filepath.Join(c.In.Dir, name)
	}
	flag := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	// The last of a and w counts.
	if i, j := strings.LastIndexByte(mode, 'a'), strings.LastIndexByte(mode, 'w'); i > j {
		flag = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	f, err := os.OpenFile(name, flag, 0o644)
	if err != nil {
		// After fileerror() a failed open only warns and skips the
		// statement.
		return Value{}, FileError(c.In, fmt.Errorf("output: %v", err))
	}
	text := !(strings.LastIndexByte(mode, 'b') > strings.LastIndexByte(mode, 't'))
	w := bufio.NewWriter(f)
	var dst interface{ Write([]byte) (int, error) } = w
	if text {
		dst = crlfWriter{w}
	}
	c.In.PushOutput(dst)
	runErr := c.RunBody()
	c.In.PopOutput()
	w.Flush()
	f.Close()
	return Value{}, runErr
}

// crlfWriter writes text mode files: Eagle on Windows ends lines with
// CR LF.
type crlfWriter struct{ w *bufio.Writer }

func (c crlfWriter) Write(p []byte) (int, error) {
	if os.PathSeparator != '\\' {
		return c.w.Write(p)
	}
	for _, b := range p {
		if b == '\n' {
			c.w.WriteByte('\r')
		}
		c.w.WriteByte(b)
	}
	return len(p), nil
}

// formatCall formats a printf-style call whose format is argument first.
func formatCall(c *CallCtx, first int) (string, error) {
	fv, err := c.Arg(first)
	if err != nil {
		return "", err
	}
	var args []Value
	for i := first + 1; i < c.N(); i++ {
		v, err := c.Arg(i)
		if err != nil {
			return "", err
		}
		args = append(args, v)
	}
	return Format(fv.AsString(), args)
}

// Format applies a printf format: %[flags][width][.prec]type with types d
// o u x X f e E g G c s and %%; width and precision may be * (taken from
// the arguments).
func Format(format string, args []Value) (string, error) {
	var b strings.Builder
	ai := 0
	next := func() (Value, error) {
		if ai >= len(args) {
			return Value{}, fmt.Errorf("too few arguments for %q", format)
		}
		v := args[ai]
		ai++
		return v, nil
	}
	for i := 0; i < len(format); i++ {
		ch := format[i]
		if ch != '%' {
			b.WriteByte(ch)
			continue
		}
		i++
		if i >= len(format) {
			b.WriteByte('%')
			break
		}
		if format[i] == '%' {
			b.WriteByte('%')
			continue
		}
		spec := "%"
		for i < len(format) && strings.IndexByte("-+ #0", format[i]) >= 0 {
			spec += string(format[i])
			i++
		}
		if i < len(format) && format[i] == '*' {
			v, err := next()
			if err != nil {
				return "", err
			}
			spec += strconv.Itoa(int(v.AsInt()))
			i++
		} else {
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				spec += string(format[i])
				i++
			}
		}
		if i < len(format) && format[i] == '.' {
			spec += "."
			i++
			if i < len(format) && format[i] == '*' {
				v, err := next()
				if err != nil {
					return "", err
				}
				spec += strconv.Itoa(int(v.AsInt()))
				i++
			} else {
				for i < len(format) && format[i] >= '0' && format[i] <= '9' {
					spec += string(format[i])
					i++
				}
			}
		}
		// Length modifiers (l, h) are accepted and ignored.
		for i < len(format) && (format[i] == 'l' || format[i] == 'h' || format[i] == 'L') {
			i++
		}
		if i >= len(format) {
			b.WriteString(spec)
			break
		}
		t := format[i]
		v, err := next()
		if err != nil {
			return "", err
		}
		switch t {
		case 'd', 'i':
			b.WriteString(fmtInt(spec, v.AsInt()))
		case 'o', 'u', 'x', 'X':
			u := uint64(uint32(int32(v.AsInt())))
			verb := string(t)
			if t == 'u' {
				verb = "d"
			}
			b.WriteString(fmtUint(spec, verb, u))
		case 'f', 'e', 'E', 'g', 'G':
			b.WriteString(fmt.Sprintf(spec+string(t), v.AsReal()))
		case 'c':
			ch := byte(v.AsInt())
			if v.K == KString {
				ch = 0
				if v.S != "" {
					ch = v.S[0]
				}
			}
			s := string([]byte{ch})
			b.WriteString(fmt.Sprintf(strings.Split(spec, ".")[0]+"s", s))
		case 's':
			s := v.AsString()
			if v.K == KReal || v.K == KInt {
				s = v.String()
			}
			b.WriteString(fmt.Sprintf(spec+"s", s))
		default:
			return "", fmt.Errorf("unknown format %%%c", t)
		}
	}
	return b.String(), nil
}

// fmtInt formats a signed int; a precision is a minimum digit count.
func fmtInt(spec string, n int64) string {
	flags, width, prec, hasPrec := splitSpec(spec)
	if !hasPrec {
		return fmt.Sprintf("%"+flags+width+"d", n)
	}
	digits := strconv.FormatInt(abs64(n), 10)
	for len(digits) < prec {
		digits = "0" + digits
	}
	sign := ""
	switch {
	case n < 0:
		sign = "-"
	case strings.Contains(flags, "+"):
		sign = "+"
	case strings.Contains(flags, " "):
		sign = " "
	}
	return pad(sign+digits, flags, width)
}

func fmtUint(spec, verb string, u uint64) string {
	flags, width, prec, hasPrec := splitSpec(spec)
	if !hasPrec {
		return fmt.Sprintf("%"+flags+width+verb, u)
	}
	digits := fmt.Sprintf("%"+verb, u)
	for len(digits) < prec {
		digits = "0" + digits
	}
	return pad(digits, flags, width)
}

func splitSpec(spec string) (flags, width string, prec int, hasPrec bool) {
	s := spec[1:]
	i := 0
	for i < len(s) && strings.IndexByte("-+ #0", s[i]) >= 0 {
		i++
	}
	flags = s[:i]
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	width = s[i:j]
	if j < len(s) && s[j] == '.' {
		hasPrec = true
		prec, _ = strconv.Atoi(s[j+1:])
	}
	return
}

func pad(s, flags, width string) string {
	w, _ := strconv.Atoi(width)
	for len(s) < w {
		if strings.Contains(flags, "-") {
			s += " "
		} else {
			s = " " + s
		}
	}
	return s
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
