// Package rules interprets Eagle design rules (the <designrules> block of a
// board or a .dru file) and computes the derived geometry they control:
// pad and via diameters (annular ring), pad shapes and elongation, SMD
// roundness, and solder stop and cream mask sizes.
//
// The default values below are Eagle's documented defaults, needed so that
// boards without explicit rules produce the same geometry as in Eagle.
package rules

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"beagle/internal/eagle"
)

// Value is a design rule parameter value as written: a number with an
// optional unit ("8mil", "0.2mm", "0.25", "-1").
type Value string

// MM returns the value as a length in millimeters; unitless numbers are
// taken as mm.
func (v Value) MM() float64 {
	s := strings.TrimSpace(string(v))
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "mil"):
		s, mult = strings.TrimSuffix(s, "mil"), 0.0254
	case strings.HasSuffix(s, "mm"):
		s = strings.TrimSuffix(s, "mm")
	case strings.HasSuffix(s, "mic"):
		s, mult = strings.TrimSuffix(s, "mic"), 0.001
	case strings.HasSuffix(s, "inch"):
		s, mult = strings.TrimSuffix(s, "inch"), 25.4
	case strings.HasSuffix(s, "in"):
		s, mult = strings.TrimSuffix(s, "in"), 25.4
	}
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f * mult
}

// Float returns the value as a plain number.
func (v Value) Float() float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
	return f
}

// Int returns the value as an integer.
func (v Value) Int() int { return int(math.Round(v.Float())) }

// Defaults holds Eagle's default design rule values. Multi-valued
// parameters (mtCopper, mtIsolate) are space-separated lists.
var Defaults = map[string]Value{
	"layerSetup":            "(1*16)",
	"mtCopper":              "0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm 0.035mm",
	"mtIsolate":             "1.5mm 0.15mm 0.2mm 0.15mm 0.2mm 0.15mm 0.2mm 0.15mm 0.2mm 0.15mm 0.2mm 0.15mm 0.2mm 0.15mm 0.2mm",
	"mdWireWire":            "8mil",
	"mdWirePad":             "8mil",
	"mdWireVia":             "8mil",
	"mdPadPad":              "8mil",
	"mdPadVia":              "8mil",
	"mdViaVia":              "8mil",
	"mdSmdPad":              "8mil",
	"mdSmdVia":              "8mil",
	"mdSmdSmd":              "8mil",
	"mdViaViaSameLayer":     "8mil",
	"mnLayersViaInSmd":      "2",
	"mdCopperDimension":     "40mil",
	"mdDrill":               "8mil",
	"mdSmdStop":             "0mil",
	"msWidth":               "10mil",
	"msDrill":               "24mil",
	"msMicroVia":            "9.99mm",
	"msBlindViaRatio":       "0.5",
	"rvPadTop":              "0.25",
	"rvPadInner":            "0.25",
	"rvPadBottom":           "0.25",
	"rvViaOuter":            "0.25",
	"rvViaInner":            "0.25",
	"rvMicroViaOuter":       "0.25",
	"rvMicroViaInner":       "0.25",
	"rlMinPadTop":           "10mil",
	"rlMaxPadTop":           "20mil",
	"rlMinPadInner":         "10mil",
	"rlMaxPadInner":         "20mil",
	"rlMinPadBottom":        "10mil",
	"rlMaxPadBottom":        "20mil",
	"rlMinViaOuter":         "8mil",
	"rlMaxViaOuter":         "20mil",
	"rlMinViaInner":         "8mil",
	"rlMaxViaInner":         "20mil",
	"rlMinMicroViaOuter":    "4mil",
	"rlMaxMicroViaOuter":    "20mil",
	"rlMinMicroViaInner":    "4mil",
	"rlMaxMicroViaInner":    "20mil",
	"psTop":                 "-1",
	"psBottom":              "-1",
	"psFirst":               "-1",
	"psElongationLong":      "100",
	"psElongationOffset":    "100",
	"mvStopFrame":           "1",
	"mvCreamFrame":          "0",
	"mlMinStopFrame":        "4mil",
	"mlMaxStopFrame":        "4mil",
	"mlMinCreamFrame":       "0mil",
	"mlMaxCreamFrame":       "0mil",
	"mlViaStopLimit":        "0mil",
	"srRoundness":           "0",
	"srMinRoundness":        "0mil",
	"srMaxRoundness":        "0mil",
	"slThermalIsolate":      "10mil",
	"slThermalsForVias":     "0",
	"dpMaxLengthDifference": "10mm",
	"dpGapFactor":           "2.5",
	"checkAngle":            "0",
	"checkFont":             "1",
	"checkRestrict":         "1",
	"checkStop":             "0",
	"checkValues":           "0",
	"checkNames":            "1",
	"checkWireStubs":        "1",
	"checkPolygonWidth":     "0",
	"useDiameter":           "13",
	"maxErrors":             "50",
}

// Rules is a resolved set of design rules.
type Rules struct {
	Name   string
	params map[string]Value
}

// New returns rules with Eagle's defaults.
func New() *Rules {
	return &Rules{Name: "default", params: map[string]Value{}}
}

// FromEagle builds rules from a <designrules> element (nil gives defaults).
func FromEagle(d *eagle.Designrules) *Rules {
	r := New()
	if d == nil {
		return r
	}
	r.Name = d.Name
	for _, p := range d.Params {
		r.params[p.Name] = Value(p.Value)
	}
	return r
}

// Get returns a parameter, falling back to the default.
func (r *Rules) Get(name string) Value {
	if v, ok := r.params[name]; ok {
		return v
	}
	return Defaults[name]
}

// Set changes a parameter.
func (r *Rules) Set(name string, v Value) { r.params[name] = v }

// LayerKind distinguishes where a pad or via diameter applies.
type LayerKind int

const (
	Top LayerKind = iota
	Inner
	Bottom
)

// useDiameter bits: which pad/via classes honor the library or user
// diameter when it exceeds the computed one.
const (
	useDiaPadTop    = 1
	useDiaPadInner  = 2
	useDiaPadBottom = 4
	useDiaViaOuter  = 8
	useDiaViaInner  = 16
)

func clamp(v, lo, hi float64) float64 {
	if hi > 0 && v > hi {
		v = hi
	}
	if v < lo {
		v = lo
	}
	return v
}

// PadDiameter returns the copper diameter of a through-hole pad with the
// given drill and library diameter (0 = not set) on a layer kind, in mm.
func (r *Rules) PadDiameter(drill, libDia float64, k LayerKind) float64 {
	var rv, lo, hi string
	var bit int
	switch k {
	case Top:
		rv, lo, hi, bit = "rvPadTop", "rlMinPadTop", "rlMaxPadTop", useDiaPadTop
	case Inner:
		rv, lo, hi, bit = "rvPadInner", "rlMinPadInner", "rlMaxPadInner", useDiaPadInner
	default:
		rv, lo, hi, bit = "rvPadBottom", "rlMinPadBottom", "rlMaxPadBottom", useDiaPadBottom
	}
	ring := clamp(r.Get(rv).Float()*drill, r.Get(lo).MM(), r.Get(hi).MM())
	d := drill + 2*ring
	if r.Get("useDiameter").Int()&bit != 0 && libDia > d {
		d = libDia
	}
	return d
}

// ViaDiameter returns the copper diameter of a via on outer or inner layers.
func (r *Rules) ViaDiameter(drill, userDia float64, inner bool) float64 {
	micro := drill < r.Get("msMicroVia").MM() && drill < r.Get("msDrill").MM()
	rv, lo, hi, bit := "rvViaOuter", "rlMinViaOuter", "rlMaxViaOuter", useDiaViaOuter
	if inner {
		rv, lo, hi, bit = "rvViaInner", "rlMinViaInner", "rlMaxViaInner", useDiaViaInner
	}
	if micro {
		rv, lo, hi = "rvMicroViaOuter", "rlMinMicroViaOuter", "rlMaxMicroViaOuter"
		if inner {
			rv, lo, hi = "rvMicroViaInner", "rlMinMicroViaInner", "rlMaxMicroViaInner"
		}
	}
	ring := clamp(r.Get(rv).Float()*drill, r.Get(lo).MM(), r.Get(hi).MM())
	d := drill + 2*ring
	if r.Get("useDiameter").Int()&bit != 0 && userDia > d {
		d = userDia
	}
	return d
}

// Pad shape codes as used by psTop, psBottom and psFirst.
const (
	ShapeAsLibrary = -1
	ShapeSquare    = 0
	ShapeRound     = 1
	ShapeOctagon   = 2
)

// PadShape returns the effective shape name of a pad on the top or bottom
// layer, applying the psTop/psBottom/psFirst overrides. Inner layers are
// always round.
func (r *Rules) PadShape(libShape string, first bool, k LayerKind) string {
	if k == Inner {
		return "round"
	}
	code := r.Get("psTop").Int()
	if k == Bottom {
		code = r.Get("psBottom").Int()
	}
	if first {
		if f := r.Get("psFirst").Int(); f != ShapeAsLibrary {
			code = f
		}
	}
	if code == ShapeAsLibrary {
		return libShape
	}
	// The override changes square/round/octagon but keeps long and offset
	// pads' elongation with the new end shape.
	switch libShape {
	case "long", "offset":
		return libShape
	}
	switch code {
	case ShapeSquare:
		return "square"
	case ShapeRound:
		return "round"
	case ShapeOctagon:
		return "octagon"
	}
	return libShape
}

// Elongation returns the length-to-width extra of long or offset pads as a
// fraction (1.0 = 100% = 2:1).
func (r *Rules) Elongation(shape string) float64 {
	if shape == "offset" {
		return r.Get("psElongationOffset").Float() / 100
	}
	return r.Get("psElongationLong").Float() / 100
}

// StopFrame returns the solder stop mask oversize for an object whose
// smaller dimension is dim (mm).
func (r *Rules) StopFrame(dim float64) float64 {
	return clamp(r.Get("mvStopFrame").Float()*dim, r.Get("mlMinStopFrame").MM(), r.Get("mlMaxStopFrame").MM())
}

// CreamFrame returns the solder cream mask reduction for an SMD whose
// smaller dimension is dim (mm).
func (r *Rules) CreamFrame(dim float64) float64 {
	return clamp(r.Get("mvCreamFrame").Float()*dim, r.Get("mlMinCreamFrame").MM(), r.Get("mlMaxCreamFrame").MM())
}

// ViaHasStop reports whether a via with the given drill gets a solder stop
// opening.
func (r *Rules) ViaHasStop(drill float64, alwaysStop bool) bool {
	return alwaysStop || drill > r.Get("mlViaStopLimit").MM()
}

// SmdRoundness returns the roundness Eagle gives an SMD with the library
// roundness (percent) and size dx by dy: a whole percent of half the
// smaller side, the larger of the library's and the rules' (srRoundness,
// a fraction: 0.1 is 10%), within the limits srMinRoundness and
// srMaxRoundness taken as whole percents too (Eagle's CAM output of
// arduino: a 0.35 mm wide SMD under a 2 mil minimum is 29% round, its
// hatch aperture 0.1015 mm, not 0.1016).
func (r *Rules) SmdRoundness(roundness int, dx, dy float64) int {
	side := math.Min(dx, dy)
	pct := roundness
	if g := int(math.Round(r.Get("srRoundness").Float() * 100)); g > pct {
		pct = g
	}
	if side <= 0 {
		return pct
	}
	lo, hi := r.Get("srMinRoundness").MM(), r.Get("srMaxRoundness").MM()
	if p := int(math.Round(200 * lo / side)); lo > 0 && pct < p {
		pct = p
	}
	if p := int(math.Round(200 * hi / side)); hi > 0 && pct > p {
		pct = p
	}
	return max(0, min(pct, 100))
}

// SmdCornerRadius returns the corner radius of an SMD with the library
// roundness (percent) and size dx by dy (SmdRoundness).
func (r *Rules) SmdCornerRadius(roundness int, dx, dy float64) float64 {
	return float64(r.SmdRoundness(roundness, dx, dy)) / 200 * math.Min(dx, dy)
}

// RoundedTo is the corner radius Eagle gives a shape derived from an SMD
// (its stop mask or paste opening, dx by dy) for the radius it should
// have: again a whole percent of half its smaller side (arduino's masks
// 45%, pastes 17%).
func RoundedTo(rad, dx, dy float64) float64 {
	side := math.Min(dx, dy)
	if side <= 0 || rad <= 0 {
		return 0
	}
	pct := max(0, min(math.Round(200*rad/side), 100))
	return pct / 200 * side
}

// ThermalIsolate returns the polygon-to-pad gap at thermals (mm).
func (r *Rules) ThermalIsolate() float64 { return r.Get("slThermalIsolate").MM() }

// String summarizes the rules for debugging.
func (r *Rules) String() string {
	return fmt.Sprintf("rules %q (%d params set)", r.Name, len(r.params))
}

// ClassClearance is the clearance between copper of net classes a and b:
// the value either class gives for the other or, when neither does, the
// larger of the values the classes give for themselves. Copper of no
// signal counts as class 0. Eagle's DRC and polygon pour both work this
// way (verified on boards whose classes have only their own entries).
func ClassClearance(b *eagle.Board, a, c int) float64 {
	if b == nil || b.Classes == nil {
		return 0
	}
	entry := func(x, y int) (float64, bool) {
		best, ok := 0.0, false
		for _, cl := range b.Classes.Classes {
			for _, e := range cl.Clearances {
				if (cl.Number == x && e.Class == y) || (cl.Number == y && e.Class == x) {
					best, ok = math.Max(best, e.Value.MM()), true
				}
			}
		}
		return best, ok
	}
	if v, ok := entry(a, c); ok {
		return v
	}
	sa, _ := entry(a, a)
	sc, _ := entry(c, c)
	return math.Max(sa, sc)
}
