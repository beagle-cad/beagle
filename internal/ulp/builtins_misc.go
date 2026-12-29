package ulp

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The miscellaneous functions, the URN functions and the builtin
// constants.

func init() {
	RegisterConst("EAGLE_VERSION", Int(9))
	RegisterConst("EAGLE_RELEASE", Int(6))
	RegisterConst("EAGLE_SIGNATURE", Str("Beagle (Eagle 9.6 compatible)"))
	exe, _ := os.Executable()
	exe = filepath.ToSlash(exe)
	home, _ := os.UserHomeDir()
	RegisterConst("EAGLE_PATH", Str(exe))
	RegisterConst("EAGLE_DIR", Str(strings.TrimSuffix(exe[:lastSep(exe)+1], "/")))
	RegisterConst("EAGLE_HOME", Str(filepath.ToSlash(home)))
	RegisterConst("eagle_epf", Str(""))
	RegisterConst("OS_SIGNATURE", Str(osSignature()))
	RegisterConst("REAL_EPSILON", Real(2.220446049250313e-16))
	RegisterConst("REAL_MAX", Real(math.MaxFloat64))
	RegisterConst("REAL_MIN", Real(2.2250738585072014e-308)) // the smallest normalized double
	RegisterConst("INT_MAX", Int(math.MaxInt32))
	RegisterConst("INT_MIN", Int(math.MinInt32))
	RegisterConst("PI", Real(math.Pi))
	RegisterConst("EXIT_SUCCESS", Int(0))
	RegisterConst("EXIT_FAILURE", Int(-1))

	Register("cfgget", func(c *CallCtx) (Value, error) {
		name, err := argStr(c, 0)
		if err != nil {
			return Str(""), err
		}
		def := ""
		if c.N() > 1 {
			if def, err = argStr(c, 1); err != nil {
				return Str(""), err
			}
		}
		if v, ok := cfgGet(c.In, cfgKey(name)); ok {
			return Str(v), nil
		}
		return Str(def), nil
	})
	Register("cfgset", func(c *CallCtx) (Value, error) {
		name, err := argStr(c, 0)
		if err != nil {
			return Value{}, err
		}
		value, err := argStr(c, 1)
		if err != nil {
			return Value{}, err
		}
		key := cfgKey(name)
		for _, r := range key[strings.IndexByte(key, ':')+1:] {
			if !(r == '.' || r == '_' || r < 128 && (isAlpha(byte(r)) || isDigit(byte(r)))) {
				return Value{}, fmt.Errorf("invalid parameter name %q", name)
			}
		}
		if h, ok := c.In.Host.(ConfigHost); ok {
			h.CfgSet(key, value)
		} else {
			cfgMemory(c.In)[key] = value
		}
		return Value{}, nil
	})
	// Beagle doesn't localize ULPs: the country and language are those
	// Eagle falls back to.
	Register("country", func(c *CallCtx) (Value, error) { return Str("US"), nil })
	Register("language", func(c *CallCtx) (Value, error) { return Str("en"), nil })
	Register("fdlsignature", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		if err != nil {
			return Str(""), err
		}
		key, err := argStr(c, 1)
		if err != nil {
			return Str(""), err
		}
		// Farnell's web service signs a request with the Base64 coded
		// HMAC-SHA1 of the operation name and time stamp under the
		// customer's key.
		m := hmac.New(sha1.New, []byte(key))
		m.Write([]byte(s))
		return Str(base64.StdEncoding.EncodeToString(m.Sum(nil))), nil
	})
	Register("lookup", lookup)
	Register("sort", sortArrays)
	Register("status", func(c *CallCtx) (Value, error) {
		msg, err := argStr(c, 0)
		if err != nil {
			return Value{}, err
		}
		if h, ok := c.In.Host.(StatusHost); ok {
			h.Status(msg)
		}
		return Value{}, nil
	})
	Register("system", func(c *CallCtx) (Value, error) {
		cmd, err := argStr(c, 0)
		if err != nil {
			return Int(-1), err
		}
		if h, ok := c.In.Host.(SystemHost); ok {
			return Int(int64(h.System(cmd))), nil
		}
		// Without a host that can ask the user, no command runs: the
		// call fails like an I/O error (a warning and fileerror()).
		if st := fileStateOf(c.In); st.armed {
			st.failed = true
		}
		warn(c.In, "system(): can't run external programs here: "+cmd)
		return Int(-1), nil
	})
	Register("sleep", func(c *CallCtx) (Value, error) {
		s, err := argInt(c, 0)
		if err != nil || s <= 0 {
			return Value{}, err
		}
		t := time.NewTimer(time.Duration(s) * time.Second)
		defer t.Stop()
		select {
		case <-t.C:
			return Value{}, nil
		case <-c.In.stop:
			return Value{}, ErrStopped
		}
	})

	// Unit conversions: Eagle's internal unit is 1/320000 mm.
	fromU := func(name string, perUnit float64) {
		Register(name, func(c *CallCtx) (Value, error) {
			n, err := argInt(c, 0)
			return Real(float64(n) / perUnit), err
		})
	}
	toU := func(name string, perUnit float64) {
		Register(name, func(c *CallCtx) (Value, error) {
			x, err := argReal(c, 0)
			return Int(int64(math.Round(x * perUnit))), err
		})
	}
	fromU("u2mm", 320000)
	fromU("u2mic", 320)
	fromU("u2inch", 8128000)
	fromU("u2mil", 8128)
	toU("mm2u", 320000)
	toU("mic2u", 320)
	toU("inch2u", 8128000)
	toU("mil2u", 8128)

	Register("urnbase", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		if err != nil {
			return Str(""), err
		}
		base, _ := splitURN(s)
		return Str(base), nil
	})
	Register("urnversion", func(c *CallCtx) (Value, error) {
		s, err := argStr(c, 0)
		if err != nil {
			return Int(-1), err
		}
		_, v := splitURN(s)
		return Int(int64(v)), nil
	})
}

// osSignature names the operating system the way Eagle's OS_SIGNATURE
// starts (Windows..., Linux..., Mac...).
func osSignature() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows (" + runtime.GOARCH + ")"
	case "darwin":
		return "Mac OS X (" + runtime.GOARCH + ")"
	case "linux":
		return "Linux (" + runtime.GOARCH + ")"
	}
	return runtime.GOOS + " (" + runtime.GOARCH + ")"
}

// cfgKey is a configuration parameter's full name: Eagle keeps a ULP's
// parameters under "ULP:name" ("ULP:" is optional in the call) and its
// own under "EAGLE:name".
func cfgKey(name string) string {
	if strings.HasPrefix(name, "ULP:") || strings.HasPrefix(name, "EAGLE:") {
		return name
	}
	return "ULP:" + name
}

// cfgMemory keeps cfgset values for the run when the host has no
// settings.
func cfgMemory(in *Interp) map[string]string {
	if m, ok := in.Data["ulp.cfg"].(map[string]string); ok {
		return m
	}
	m := map[string]string{}
	in.Data["ulp.cfg"] = m
	return m
}

func cfgGet(in *Interp, key string) (string, bool) {
	if h, ok := in.Host.(ConfigHost); ok {
		return h.CfgGet(key)
	}
	v, ok := cfgMemory(in)[key]
	return v, ok
}

// splitURN splits "urn:...:123/4" into its base and version (-1 when it
// has none).
func splitURN(s string) (string, int) {
	i := strings.LastIndexByte(s, '/')
	if i < 0 {
		return s, -1
	}
	v, err := strconv.Atoi(s[i+1:])
	if err != nil {
		if s[i+1:] == "" {
			return s[:i], -1 // a trailing '/' alone
		}
		return s, -1
	}
	return s[:i], v
}

// lookup is lookup(array, key, field[, separator]): the field (by index,
// or by name through the header record in array[0]) of the record whose
// first field is key; an empty key means the first record. Fields are
// separated by separator (a tab by default); a field holding the
// separator or a double quote is quoted, with inner quotes doubled.
func lookup(c *CallCtx) (Value, error) {
	a, err := arrayArg(c, 0)
	if err != nil {
		return Str(""), err
	}
	key, err := argStr(c, 1)
	if err != nil {
		return Str(""), err
	}
	fv, err := c.Arg(2)
	if err != nil {
		return Str(""), err
	}
	sep := byte('\t')
	if c.N() > 3 {
		if sep, err = argChar(c, 3); err != nil {
			return Str(""), err
		}
	}
	if len(a.V) == 0 {
		return Str(""), nil
	}
	index := -1
	if fv.K == KString {
		for i, f := range splitRecord(a.V[0].AsString(), sep) {
			if f == fv.S {
				index = i
				break
			}
		}
	} else {
		index = int(fv.AsInt())
	}
	if index < 0 {
		return Str(""), nil
	}
	var rec []string
	if key == "" {
		rec = splitRecord(a.V[0].AsString(), sep)
	} else {
		for _, v := range a.V {
			s := v.AsString()
			if !strings.HasPrefix(s, key) && !strings.HasPrefix(s, `"`) {
				continue // quick reject
			}
			if r := splitRecord(s, sep); len(r) > 0 && r[0] == key {
				rec = r
				break
			}
		}
	}
	if index >= len(rec) {
		return Str(""), nil
	}
	return Str(rec[index]), nil
}

// splitRecord splits a lookup record into its fields.
func splitRecord(s string, sep byte) []string {
	var fields []string
	i := 0
	for {
		var f strings.Builder
		if i < len(s) && s[i] == '"' {
			i++
			for i < len(s) {
				if s[i] == '"' {
					if i+1 < len(s) && s[i+1] == '"' {
						f.WriteByte('"')
						i += 2
						continue
					}
					i++
					break
				}
				f.WriteByte(s[i])
				i++
			}
		}
		for i < len(s) && s[i] != sep {
			f.WriteByte(s[i])
			i++
		}
		fields = append(fields, f.String())
		if i >= len(s) {
			return fields
		}
		i++ // the separator
	}
}

// sortArrays is sort(n, array1[, array2...]). With one array it sorts its
// first n elements. With more, array1 is an int array that gets the index
// order of the others' first n elements: sorted by array2, then array3 for
// equal ones and so on. A "numeric string" array sorts names with a
// number at the end by that number (IC2 before IC10).
func sortArrays(c *CallCtx) (Value, error) {
	n64, err := argInt(c, 0)
	if err != nil {
		return Value{}, err
	}
	n := int(n64)
	if n < 0 {
		n = 0
	}
	if c.N() < 2 {
		return Value{}, fmt.Errorf("sort needs an array")
	}
	var arrays []*Array
	for i := 1; i < c.N(); i++ {
		a, err := arrayArg(c, i)
		if err != nil {
			return Value{}, err
		}
		arrays = append(arrays, a)
	}
	elem := func(a *Array, i int) Value {
		if i < len(a.V) {
			return a.V[i]
		}
		return zero(a.Elem)
	}
	if len(arrays) == 1 {
		a := arrays[0]
		for len(a.V) < n {
			a.V = append(a.V, zero(a.Elem))
		}
		part := a.V[:n]
		sort.SliceStable(part, func(i, j int) bool { return sortCompare(a, part[i], part[j]) < 0 })
		return Value{}, nil
	}
	index := arrays[0]
	if index.Elem != "int" {
		return Value{}, fmt.Errorf("sort: the index array must be an int array")
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool {
		for _, a := range arrays[1:] {
			if d := sortCompare(a, elem(a, idx[i]), elem(a, idx[j])); d != 0 {
				return d < 0
			}
		}
		return false
	})
	for len(index.V) < n {
		index.V = append(index.V, Int(0))
	}
	for i, k := range idx {
		index.V[i] = Int(int64(k))
	}
	return Value{}, nil
}

// sortCompare orders two elements of an array for sort().
func sortCompare(a *Array, x, y Value) int {
	if a.Numeric && x.K == KString && y.K == KString {
		return numericCompare(x.S, y.S)
	}
	d, err := compare(x, y)
	if err != nil {
		return 0
	}
	return d
}

// numericCompare orders "numeric string" values: by the text before a
// trailing number, then by that number's value, then as plain strings.
func numericCompare(a, b string) int {
	pa, na := splitTrailingNumber(a)
	pb, nb := splitTrailingNumber(b)
	if d := strings.Compare(pa, pb); d != 0 {
		return d
	}
	// Compare the digit strings by value without overflowing.
	ta, tb := strings.TrimLeft(na, "0"), strings.TrimLeft(nb, "0")
	switch {
	case na == "" && nb != "":
		return -1
	case na != "" && nb == "":
		return 1
	case len(ta) != len(tb):
		if len(ta) < len(tb) {
			return -1
		}
		return 1
	}
	if d := strings.Compare(ta, tb); d != 0 {
		return d
	}
	return strings.Compare(a, b)
}

func splitTrailingNumber(s string) (prefix, digits string) {
	i := len(s)
	for i > 0 && isDigit(s[i-1]) {
		i--
	}
	return s[:i], s[i:]
}
