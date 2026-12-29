// Package font lays out text the way Eagle sizes and places it.
//
// Eagle has three text fonts:
//
//   - vector: Beagle uses the public-domain Hershey Roman Simplex strokes,
//     fitted to Eagle's vector text conventions: capitals run from the
//     baseline to size (outer stroke edge), the stroke width is
//     size*ratio/100, the text starts exactly at its anchor, and the overall
//     width is narrowed to Eagle's proportions.
//   - proportional and fixed: Beagle uses Liberation Sans and Liberation
//     Mono (metric-compatible with Arial and Courier New), scaled so that
//     capitals are 0.97 of the text size, with the baseline at the anchor.
//
// Lines of multi-line text are size*(1+distance/100) apart.
package font

import "strings"

// Point is a position in text-local coordinates: x grows to the right from
// the anchor, y grows up from the baseline of the first line.
type Point struct{ X, Y float64 }

// Polyline is a connected run of stroke segments.
type Polyline []Point

// Kind selects a font.
type Kind int

const (
	Vector Kind = iota
	Proportional
	Fixed
)

// KindOf maps Eagle's font attribute value to a Kind.
func KindOf(s string) Kind {
	switch s {
	case "vector":
		return Vector
	case "fixed":
		return Fixed
	}
	return Proportional
}

type hp struct{ X, Y int8 }

type hersheyGlyph struct {
	Left, Right int8
	Strokes     [][]hp
}

// Hershey Roman Simplex vertical metrics, in Hershey units (y grows down).
const (
	hersheyCapTop   = -12
	hersheyBaseline = 9
	hersheyCap      = hersheyBaseline - hersheyCapTop // 21
)

// VectorWidthFactor narrows Hershey glyphs horizontally so that vector
// text occupies the width Eagle's vector text does (measured on Eagle's
// output).
var VectorWidthFactor = 0.83

// Layout is the result of laying out a text string.
type Layout struct {
	// Strokes holds stroke centerlines (vector font), drawn with
	// StrokeWidth and round ends.
	Strokes     []Polyline
	StrokeWidth float64
	// Fills holds filled outlines (proportional and fixed fonts), using
	// the nonzero rule.
	Fills []Polyline
	// Width is the box width of the widest line; LineWidths per line.
	Width      float64
	LineWidths []float64
	// StrokeLine and FillLine give the line number of each stroke or fill.
	StrokeLine, FillLine []int
	Lines                int
	// LinePitch is the baseline-to-baseline distance.
	LinePitch float64
}

func glyphFor(r rune) *hersheyGlyph {
	if r == 0xB0 && len(hersheyGlyphs) > 95 {
		// The 96th Roman Simplex glyph is a small raised circle: the degree sign.
		return &hersheyGlyphs[95]
	}
	i := int(r) - hersheyFirst
	if i >= 95 {
		i = -1
	}
	if i < 0 || i >= len(hersheyGlyphs) {
		i = int('?') - hersheyFirst
	}
	return &hersheyGlyphs[i]
}

// bodyExtent returns the horizontal extent of a glyph's strokes relative to
// its left bound, in Hershey units (zero for blank glyphs).
func bodyExtent(g *hersheyGlyph) (lo, hi int) {
	first := true
	for _, s := range g.Strokes {
		for _, p := range s {
			x := int(p.X) - int(g.Left)
			if first || x < lo {
				lo = x
			}
			if first || x > hi {
				hi = x
			}
			first = false
		}
	}
	if first {
		return 0, int(g.Right) - int(g.Left)
	}
	return lo, hi
}

// LayoutText lays out s (which may contain newlines) at the given size in
// mm, stroke ratio (percent, vector font only) and line distance (percent).
// Lines are left-aligned at x=0; the first line's baseline is at y=0 and
// later lines go downward. Alignment and rotation are applied by the caller.
func LayoutText(s string, kind Kind, size float64, ratio int, distance int) Layout {
	if kind != Vector {
		return layoutTTF(s, kind, size, ratio, distance)
	}
	w := size * float64(ratio) / 100
	sy := (size - w) / hersheyCap
	sx := sy * VectorWidthFactor
	inset := w / 2
	lines := strings.Split(s, "\n")
	l := Layout{
		StrokeWidth: w,
		Lines:       len(lines),
		LinePitch:   size * (1 + float64(distance)/100),
	}
	for li, line := range lines {
		rs, bars := markup(line)
		y0 := -float64(li) * l.LinePitch
		x := 0.0
		pen := make([]float64, len(rs)+1)
		lead := 0.0
		if len(rs) > 0 {
			lo, _ := bodyExtent(glyphFor(rs[0]))
			lead = float64(lo) * sx
		}
		for ri, r := range rs {
			pen[ri] = x
			g := glyphFor(r)
			for _, st := range g.Strokes {
				pl := make(Polyline, len(st))
				for k, p := range st {
					pl[k] = Point{
						X: x - lead + inset + float64(int(p.X)-int(g.Left))*sx,
						Y: y0 + inset + float64(hersheyBaseline-int(p.Y))*sy,
					}
				}
				l.Strokes = append(l.Strokes, pl)
				l.StrokeLine = append(l.StrokeLine, li)
			}
			x += vectorAdvance(r, g) * sx
		}
		pen[len(rs)] = x
		for _, run := range barRuns(bars) {
			lo, _ := bodyExtent(glyphFor(rs[run[0]]))
			last := glyphFor(rs[run[1]-1])
			_, hi := bodyExtent(last)
			x0 := pen[run[0]] - lead + inset + float64(lo)*sx
			x1 := pen[run[1]-1] - lead + inset + float64(hi)*sx
			yb := y0 + BarHeight*size
			l.Strokes = append(l.Strokes, Polyline{{x0, yb}, {x1, yb}})
			l.StrokeLine = append(l.StrokeLine, li)
		}
		// Box width: from the first glyph's body to the last glyph's body,
		// outer stroke edges included.
		lw := 0.0
		if len(rs) > 0 {
			last := glyphFor(rs[len(rs)-1])
			_, hi := bodyExtent(last)
			lw = x - float64(int(last.Right)-int(last.Left))*sx + float64(hi)*sx - lead + w
		}
		l.LineWidths = append(l.LineWidths, lw)
		if lw > l.Width {
			l.Width = lw
		}
	}
	return l
}

// Advance returns the box width of a single line of text.
func Advance(s string, kind Kind, size float64, ratio int) float64 {
	return LayoutText(s, kind, size, ratio, 50).Width
}

// BarHeight is the height of an overbar's centerline above the baseline,
// relative to the text size.
var BarHeight = 1.12

// markup splits a line into displayed runes and whether each is under an
// overbar. In Eagle text an exclamation mark starts or ends a bar, and a
// backslash makes the next character literal.
func markup(line string) ([]rune, []bool) {
	var rs []rune
	var bars []bool
	bar := false
	esc := false
	for _, r := range line {
		switch {
		case esc:
			rs = append(rs, r)
			bars = append(bars, bar)
			esc = false
		case r == '\\':
			esc = true
		case r == '!':
			bar = !bar
		default:
			rs = append(rs, r)
			bars = append(bars, bar)
		}
	}
	return rs, bars
}

// barRuns returns [start, end) rune index ranges of barred runs.
func barRuns(bars []bool) [][2]int {
	var out [][2]int
	for i := 0; i < len(bars); {
		if !bars[i] {
			i++
			continue
		}
		j := i
		for j < len(bars) && bars[j] {
			j++
		}
		out = append(out, [2]int{i, j})
		i = j
	}
	return out
}

// VectorSpaceAdvance is the advance of a space in the vector font, in
// Hershey units (Eagle's space is narrower than Hershey's).
var VectorSpaceAdvance = 11.0

func vectorAdvance(r rune, g *hersheyGlyph) float64 {
	if r == ' ' {
		return VectorSpaceAdvance
	}
	return float64(int(g.Right) - int(g.Left))
}
