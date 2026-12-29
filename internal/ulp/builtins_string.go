package ulp

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// The character and string functions. Strings are byte strings, as in
// Eagle; case conversions and character classes are ASCII.

func init() {
	charClass := func(name string, f func(b byte) bool) {
		Register(name, func(c *CallCtx) (Value, error) {
			b, err := argChar(c, 0)
			if err != nil {
				return Int(0), err
			}
			return Bool(f(b)), nil
		})
	}
	charClass("isalnum", func(b byte) bool { return isAlpha(b) || isDigit(b) })
	charClass("isalpha", isAlpha)
	charClass("iscntrl", func(b byte) bool { return b < 0x20 || b == 0x7f })
	charClass("isdigit", isDigit)
	charClass("isgraph", func(b byte) bool { return b > 0x20 && b < 0x7f })
	charClass("islower", func(b byte) bool { return b >= 'a' && b <= 'z' })
	charClass("isprint", func(b byte) bool { return b >= 0x20 && b < 0x7f })
	charClass("ispunct", func(b byte) bool { return b > 0x20 && b < 0x7f && !isAlpha(b) && !isDigit(b) })
	charClass("isspace", func(b byte) bool { return b == ' ' || (b >= 0x09 && b <= 0x0d) })
	charClass("isupper", func(b byte) bool { return b >= 'A' && b <= 'Z' })
	charClass("isxdigit", func(b byte) bool {
		return isDigit(b) || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
	})
	Register("tolower", func(c *CallCtx) (Value, error) {
		b, err := argChar(c, 0)
		if err != nil {
			return Char(0), err
		}
		return Char(int64(lower(b))), nil
	})
	Register("toupper", func(c *CallCtx) (Value, error) {
		b, err := argChar(c, 0)
		if err != nil {
			return Char(0), err
		}
		return Char(int64(upper(b))), nil
	})

	Register("strlwr", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		return Str(mapBytes(s, lower)), err
	})
	Register("strupr", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		return Str(mapBytes(s, upper)), err
	})
	Register("strchr", func(c *CallCtx) (Value, error) { return findCall(c, true, false) })
	Register("strrchr", func(c *CallCtx) (Value, error) { return findCall(c, true, true) })
	Register("strstr", func(c *CallCtx) (Value, error) { return findCall(c, false, false) })
	Register("strrstr", func(c *CallCtx) (Value, error) { return findCall(c, false, true) })
	Register("strxstr", strxstr)
	Register("strsub", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		if err != nil {
			return Str(""), err
		}
		start, err := argInt(c, 1)
		if err != nil {
			return Str(""), err
		}
		n := int64(len(s))
		if c.N() > 2 {
			if n, err = argInt(c, 2); err != nil {
				return Str(""), err
			}
		}
		// A start outside the string or a length that isn't positive
		// gives an empty string.
		if start < 0 || start >= int64(len(s)) || n <= 0 {
			return Str(""), nil
		}
		end := start + n
		if end > int64(len(s)) {
			end = int64(len(s))
		}
		return Str(s[start:end]), nil
	})
	Register("strtol", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		return Int(strtol(s)), err
	})
	Register("strtod", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		return Real(strtod(s)), err
	})
	Register("strjoin", func(c *CallCtx) (Value, error) {
		a, err := arrayArg(c, 0)
		if err != nil {
			return Str(""), err
		}
		sep, err := argChar(c, 1)
		if err != nil {
			return Str(""), err
		}
		parts := make([]string, len(a.V))
		for i, v := range a.V {
			parts[i] = elemText(v)
		}
		s := strings.Join(parts, string([]byte{sep}))
		// Joining lines ends the text with a newline, so that a file read
		// with fileread and split with strsplit joins to what it was.
		if sep == '\n' && len(parts) > 0 {
			s += "\n"
		}
		return Str(s), nil
	})
	Register("strsplit", func(c *CallCtx) (Value, error) {
		a, err := arrayRef(c, 0)
		if err != nil {
			return Int(0), err
		}
		s, err := argStr(c, 1)
		if err != nil {
			return Int(0), err
		}
		sep, err := argChar(c, 2)
		if err != nil {
			return Int(0), err
		}
		fields := strings.Split(s, string([]byte{sep}))
		// Splitting lines drops an empty last field (the text's final
		// newline); with any other separator it counts.
		if sep == '\n' && fields[len(fields)-1] == "" {
			fields = fields[:len(fields)-1]
		}
		if err := fillStrings(a, fields); err != nil {
			return Int(0), err
		}
		return Int(int64(len(fields))), nil
	})
}

// elemText is an array element as text (a number in decimal).
func elemText(v Value) string {
	switch v.K {
	case KInt, KReal:
		return v.String()
	}
	return v.AsString()
}

func isAlpha(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }
func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func lower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}

func upper(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - 'a' + 'A'
	}
	return b
}

func mapBytes(s string, f func(byte) byte) string {
	b := []byte(s)
	for i := range b {
		b[i] = f(b[i])
	}
	return string(b)
}

// startIndex applies a search's optional index argument (argument argi):
// negative values count from the end of the string. ok is false for an
// index before the start of the string.
func startIndex(c *CallCtx, argi int, n int, def int) (int, bool, error) {
	if c.N() <= argi {
		return def, true, nil
	}
	i64, err := argInt(c, argi)
	if err != nil {
		return 0, false, err
	}
	i := int(i64)
	if i < 0 {
		i += n
		if i < 0 {
			return 0, false, nil
		}
	}
	return i, true, nil
}

// findCall is strchr, strrchr, strstr and strrstr: the first (or the last)
// place of a character (or a substring), starting at the optional index
// (searching backwards from it for the last place).
func findCall(c *CallCtx, char, last bool) (Value, error) {
	s, err := argStr(c, 0)
	if err != nil {
		return Int(-1), err
	}
	var sub string
	if char {
		b, err := argChar(c, 1)
		if err != nil {
			return Int(-1), err
		}
		if b == 0 {
			return Int(-1), nil
		}
		sub = string([]byte{b})
	} else if sub, err = argStr(c, 1); err != nil {
		return Int(-1), err
	}
	def := 0
	if last {
		def = len(s)
	}
	start, ok, err := startIndex(c, 2, len(s), def)
	if err != nil || !ok {
		return Int(-1), err
	}
	if last {
		end := start + len(sub)
		if end > len(s) {
			end = len(s)
		}
		return Int(int64(strings.LastIndex(s[:end], sub))), nil
	}
	if start > len(s) {
		return Int(-1), nil
	}
	i := strings.Index(s[start:], sub)
	if i < 0 {
		return Int(-1), nil
	}
	return Int(int64(start + i)), nil
}

var (
	regexMu    sync.Mutex
	regexCache = map[string]*regexp.Regexp{}
)

// compileRegex compiles a regular expression for strxstr. Eagle's are
// POSIX extended regular expressions: they compile with Go's POSIX syntax
// (leftmost-longest matching). An expression only Go's Perl-like syntax
// takes (\d, \w, non-greedy repeats...) is accepted too, still matching
// leftmost-longest. POSIX bracket classes ([[:alpha:]]) work in both;
// back-references (\1) aren't supported.
func compileRegex(expr string) (*regexp.Regexp, error) {
	regexMu.Lock()
	defer regexMu.Unlock()
	if re, ok := regexCache[expr]; ok {
		return re, nil
	}
	re, err := regexp.CompilePOSIX(expr)
	if err != nil {
		var err2 error
		if re, err2 = regexp.Compile(expr); err2 != nil {
			return nil, err
		}
		re.Longest()
	}
	regexCache[expr] = re
	return re, nil
}

// strxstr is strxstr(s, regex[, index[, &length]]): where the regular
// expression first matches, from the optional index on; length gets the
// match's length.
func strxstr(c *CallCtx) (Value, error) {
	s, err := argStr(c, 0)
	if err != nil {
		return Int(-1), err
	}
	expr, err := argStr(c, 1)
	if err != nil {
		return Int(-1), err
	}
	start, ok, err := startIndex(c, 2, len(s), 0)
	if err != nil {
		return Int(-1), err
	}
	re, rerr := compileRegex(expr)
	if rerr != nil {
		return Int(-1), fmt.Errorf("invalid regular expression %q: %v", expr, rerr)
	}
	pos, n := -1, 0
	if ok && start <= len(s) {
		if m := re.FindStringIndex(s[start:]); m != nil {
			pos, n = start+m[0], m[1]-m[0]
		}
	}
	if c.N() > 3 && pos >= 0 {
		r, err := c.Ref(3)
		if err != nil {
			return Int(-1), err
		}
		if err := r.Set(Int(int64(n))); err != nil {
			return Int(-1), err
		}
	}
	return Int(int64(pos)), nil
}

// strtol converts the start of a string like C's strtol with base 0, as
// the reference describes it ("the format of an integer constant"):
// leading blanks, a sign, then 0x... hexadecimal, 0... octal or decimal
// digits; it stops at the first character that doesn't fit, and clamps
// to the int range.
func strtol(s string) int64 {
	i := 0
	for i < len(s) && isBlank(s[i]) {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	base := int64(10)
	if i+2 < len(s) && s[i] == '0' && (s[i+1] == 'x' || s[i+1] == 'X') && hexVal(s[i+2]) >= 0 {
		base = 16
		i += 2
	} else if i < len(s) && s[i] == '0' {
		base = 8
	}
	var n int64
	for ; i < len(s); i++ {
		d := int64(hexVal(s[i]))
		if d < 0 || d >= base {
			break
		}
		if n = n*base + d; n > 1<<31 {
			n = 1 << 31
		}
	}
	if neg {
		n = -n
	}
	if n > 1<<31-1 {
		n = 1<<31 - 1
	}
	return n
}

func isBlank(b byte) bool { return b == ' ' || (b >= 0x09 && b <= 0x0d) }

func hexVal(b byte) int {
	switch {
	case b >= '0' && b <= '9':
		return int(b - '0')
	case b >= 'a' && b <= 'f':
		return int(b-'a') + 10
	case b >= 'A' && b <= 'F':
		return int(b-'A') + 10
	}
	return -1
}

// strtod converts the start of a string to a real: leading blanks, a
// sign, digits with an optional decimal point and an optional exponent.
// It stops at the first character that doesn't fit; nothing that fits
// gives 0.0.
func strtod(s string) float64 {
	i := 0
	for i < len(s) && isBlank(s[i]) {
		i++
	}
	start := i
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && isDigit(s[i]) {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && isDigit(s[i]) {
			i++
			digits++
		}
	}
	if digits == 0 {
		return 0
	}
	end := i
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		if j < len(s) && isDigit(s[j]) {
			for j < len(s) && isDigit(s[j]) {
				j++
			}
			end = j
		}
	}
	f, err := strconv.ParseFloat(s[start:end], 64)
	if err != nil && f == 0 {
		return 0
	}
	return f
}
