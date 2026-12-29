package eagle

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// UnitsPerMM is Eagle's internal resolution: 1/320000 mm. Storing
// coordinates as integers in this unit means every grid Eagle offers (mm,
// mil, inch, micron) lands on exact values, and files round-trip exactly.
const UnitsPerMM = 320000

// Coord is a length or position in Eagle internal units (1/320000 mm).
type Coord int64

// MM returns c in millimeters.
func (c Coord) MM() float64 { return float64(c) / UnitsPerMM }

// Mil returns c in mils (thousandths of an inch).
func (c Coord) Mil() float64 { return float64(c) / UnitsPerMM / 0.0254 }

// FromMM converts millimeters to a Coord, rounding to the nearest unit.
func FromMM(mm float64) Coord { return Coord(math.Round(mm * UnitsPerMM)) }

// FromMil converts mils to a Coord.
func FromMil(mil float64) Coord { return FromMM(mil * 0.0254) }

// ParseCoord parses a millimeter value as written in Eagle files.
func ParseCoord(s string) (Coord, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, err
	}
	return FromMM(f), nil
}

// MustCoord is ParseCoord for constants; it panics on error.
func MustCoord(s string) Coord {
	c, err := ParseCoord(s)
	if err != nil {
		panic(err)
	}
	return c
}

// String formats c in millimeters the way Eagle writes it: the exact
// decimal value (one unit is 0.000003125 mm, so at most nine decimals) with
// trailing zeros removed.
func (c Coord) String() string {
	u := int64(c)
	neg := u < 0
	if neg {
		u = -u
	}
	// u / 320000 mm == u * 3125 / 1e9 mm, exactly.
	n := u * 3125
	whole, frac := n/1_000_000_000, n%1_000_000_000
	var b []byte
	if neg && n != 0 {
		b = append(b, '-')
	}
	b = strconv.AppendInt(b, whole, 10)
	if frac != 0 {
		f := []byte(fmt.Sprintf("%09d", frac))
		for len(f) > 0 && f[len(f)-1] == '0' {
			f = f[:len(f)-1]
		}
		b = append(b, '.')
		b = append(b, f...)
	}
	return string(b)
}

func formatReal(f float64) string {
	s := strconv.FormatFloat(f, 'f', 6, 64)
	if strings.ContainsRune(s, '.') {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

// Rotation is Eagle's orientation attribute, written like "R90", "MR180",
// "SR0" or "SMR45": optional Spin (text keeps reading direction disabled),
// optional Mirror, then R and the angle in degrees.
type Rotation struct {
	Spin   bool
	Mirror bool
	Angle  float64
}

// ParseRotation parses an Eagle rotation string.
func ParseRotation(s string) (Rotation, error) {
	var r Rotation
	i := 0
	for i < len(s) {
		switch s[i] {
		case 'S':
			r.Spin = true
		case 'M':
			r.Mirror = true
		case 'R':
			i++
			a, err := strconv.ParseFloat(s[i:], 64)
			if err != nil {
				return r, fmt.Errorf("bad rotation %q", s)
			}
			r.Angle = a
			return r, nil
		default:
			return r, fmt.Errorf("bad rotation %q", s)
		}
		i++
	}
	return r, fmt.Errorf("bad rotation %q", s)
}

// MustRotation is ParseRotation for constants.
func MustRotation(s string) Rotation {
	r, err := ParseRotation(s)
	if err != nil {
		panic(err)
	}
	return r
}

func (r Rotation) String() string {
	var b strings.Builder
	if r.Spin {
		b.WriteByte('S')
	}
	if r.Mirror {
		b.WriteByte('M')
	}
	b.WriteByte('R')
	b.WriteString(formatReal(r.Angle))
	return b.String()
}

// Opt is an optional attribute value: Set reports whether the attribute is
// present.
type Opt[T any] struct {
	V   T
	Set bool
}

// Some returns a present optional value.
func Some[T any](v T) Opt[T] { return Opt[T]{V: v, Set: true} }

// Or returns the value if present, otherwise def.
func (o Opt[T]) Or(def T) T {
	if o.Set {
		return o.V
	}
	return def
}

// Attr is a raw XML attribute.
type Attr struct {
	Name, Value string
}

// Elem is implemented by every generated element type.
type Elem interface {
	ElemName() string
	encode(w *writer, parent string)
}
