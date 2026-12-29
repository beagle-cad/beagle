package scene

import (
	"strings"

	"beagle/internal/font"
	"beagle/internal/geom"
)

// TextSpec describes a text object to lay out.
type TextSpec struct {
	Value    string
	Font     string  // Eagle font name: vector, proportional, fixed ("" = proportional)
	Size     float64 // mm
	Ratio    int     // stroke width percent (vector font)
	Distance int     // line distance percent
	Align    string  // Eagle align value; "" = bottom-left
	Spin     bool
	// VerticalDown flips the readability rule so vertical text reads top
	// to bottom.
	VerticalDown bool
	// ReadableMirror draws mirrored text unreflected in the mirrored area.
	ReadableMirror bool
	// Place is the full placement transform: the text's own position,
	// rotation and mirroring composed with any parent (element/instance)
	// transform.
	Place geom.Xform
}

// alignFactors returns the fraction of the block width and height at which
// the anchor sits for an Eagle align value.
func alignFactors(align string) (fx, fy float64) {
	switch align {
	case "bottom-center":
		return 0.5, 0
	case "bottom-right":
		return 1, 0
	case "center-left":
		return 0, 0.5
	case "center":
		return 0.5, 0.5
	case "center-right":
		return 1, 0.5
	case "top-left":
		return 0, 1
	case "top-center":
		return 0.5, 1
	case "top-right":
		return 1, 1
	}
	return 0, 0
}

// text lays out a text with the scene's font policy (drawings can force
// the vector font for all texts).
func (s *Scene) text(t TextSpec) (geom.Shape, [4]geom.Pt) {
	if s.VectorFont {
		t.Font = "vector"
	}
	t.VerticalDown = s.VerticalDown
	t.ReadableMirror = s.ReadableMirror
	return TextStrokes(t)
}

// TextStrokes lays out a text and returns its geometry in world
// coordinates (stroked glyphs as capsules, outline glyphs as filled
// contours) plus the transformed box corners: bottom-left, bottom-right,
// top-right, top-left.
func TextStrokes(t TextSpec) (geom.Shape, [4]geom.Pt) {
	sh, box, _ := textGeometry(t)
	return sh, box
}

// textGeometry is TextStrokes that also returns the strokes as paths (for
// CAM output, which draws texts with a round aperture).
func textGeometry(t TextSpec) (geom.Shape, [4]geom.Pt, *Prim) {
	if t.Distance == 0 {
		t.Distance = 50
	}
	l := font.LayoutText(t.Value, font.KindOf(t.Font), t.Size, t.Ratio, t.Distance)
	fx, fy := alignFactors(t.Align)
	frame := TextFrame(t)

	if t.ReadableMirror && t.Place.Mirrored() {
		// Undo the reflection; a mirrored box extends to the other side of
		// the anchor, which is the same as swapping horizontal alignment.
		t.Place = geom.MirrorX.Then(t.Place)
		fx = 1 - fx
	}

	// Readability: unless spinning, text whose effective direction points
	// left (angle in (90, 270]) is turned by 180 degrees and its anchor moved
	// to the opposite corner, so it still reads left-to-right or upward and
	// occupies the same area.
	place := t.Place
	if !t.Spin {
		ang := place.Angle()
		flip := ang > 90+1e-9 && ang <= 270+1e-9
		if t.VerticalDown {
			flip = ang >= 90-1e-9 && ang < 270-1e-9
		}
		if flip {
			place = geom.Rotate(180).Then(place)
			fx, fy = 1-fx, 1-fy
		}
	}

	// Block extents in layout coordinates: x in [0, W], y in [bottom, top].
	top := t.Size
	bottom := -float64(l.Lines-1) * l.LinePitch
	h := top - bottom
	ax := fx * l.Width
	ay := bottom + fy*h
	lineOffsets := make([]float64, len(l.LineWidths))
	for i, w := range l.LineWidths {
		lineOffsets[i] = fx * (l.Width - w)
	}
	tr := func(p font.Point, line int) geom.Pt {
		return place.Apply(geom.Pt{X: p.X + lineOffsets[line] - ax, Y: p.Y - ay})
	}
	prim := &Prim{Kind: "strokes", W: l.StrokeWidth}
	var shape geom.Shape
	for i, st := range l.Strokes {
		line := l.StrokeLine[i]
		path := make([]geom.Pt, len(st))
		for k, p := range st {
			path[k] = tr(p, line)
		}
		prim.Paths = append(prim.Paths, path)
		if len(st) == 1 {
			shape = append(shape, geom.Disc(tr(st[0], line), l.StrokeWidth/2))
			continue
		}
		for k := 0; k+1 < len(st); k++ {
			shape = append(shape, geom.Capsule(tr(st[k], line), tr(st[k+1], line), l.StrokeWidth))
		}
	}
	for i, c := range l.Fills {
		line := l.FillLine[i]
		ct := make(geom.Contour, len(c))
		for k, p := range c {
			ct[k] = tr(p, line)
		}
		shape = append(shape, ct)
	}
	prim.Fills = shape[len(shape)-len(l.Fills):]
	box := [4]geom.Pt{
		place.Apply(geom.Pt{X: -ax, Y: bottom - ay}),
		place.Apply(geom.Pt{X: l.Width - ax, Y: bottom - ay}),
		place.Apply(geom.Pt{X: l.Width - ax, Y: top - ay}),
		place.Apply(geom.Pt{X: -ax, Y: top - ay}),
	}
	prim.Frame = frame[:]
	return shape, box, prim
}

// TextFrame is a text's box as Eagle 9.6.1 takes it for opening Properties
// beside the text (measured on Eagle's screen): not its letters but a
// cell for each character (frameCell), the lines from the last's baseline to
// the first's top, with a third of the size round it, at least 0.508 mm at
// the start and the bottom, and at the top 2.05 times the stroke and 0.02 mm
// when that is more. It turns with the text's own rotation (no turn for
// reading) and is aligned as the text.
func TextFrame(t TextSpec) [4]geom.Pt {
	if t.Distance == 0 {
		t.Distance = 50
	}
	s := t.Size
	lines := strings.Split(t.Value, "\n")
	w := 0.0
	for _, l := range lines {
		lw := 0.0
		for _, r := range l {
			lw += frameCell(r) * s
		}
		w = max(w, lw)
	}
	pitch := s * (1 + float64(t.Distance)/100)
	h := s + float64(len(lines)-1)*pitch
	fx, fy := alignFactors(t.Align)
	lo := max(s/3, 0.508)
	hi := max(s/3, 2.05*s*float64(t.Ratio)/100+0.02)
	x0, x1 := -fx*w-lo, (1-fx)*w+s/3
	y0, y1 := -fy*h-lo, (1-fy)*h+hi
	p := t.Place
	return [4]geom.Pt{p.Apply(geom.Pt{X: x0, Y: y0}), p.Apply(geom.Pt{X: x1, Y: y0}),
		p.Apply(geom.Pt{X: x1, Y: y1}), p.Apply(geom.Pt{X: x0, Y: y1})}
}

// frameCell is the width of r's cell in TextFrame, relative to the size:
// a whole number of sixths of 0.92, six for most characters (the space
// too; measured for ASCII 32 to 126, and six for Ä µ é ° past it).
func frameCell(r rune) float64 {
	n, ok := frameCells[r]
	if !ok {
		n = 6
	}
	return 0.92 * float64(n) / 6
}

// frameCells are the cells not six sixths wide.
var frameCells = map[rune]int{
	'!': 2, '|': 2,
	'.': 3, ':': 3, '`': 3, '\'': 3,
	'(': 4, ')': 4, ',': 4, ';': 4, 'I': 4, '[': 4, ']': 4, 'f': 4, 'i': 4, 'j': 4, 'l': 4, 't': 4,
	'"': 5, 'k': 5, 'r': 5, '{': 5, '}': 5,
	'%': 7,
}

// Substitute replaces Eagle's text placeholders (>NAME, >VALUE, >PART,
// >GATE, and >ATTRIBUTE names) using lookup. Unknown placeholders are left
// as written.
func Substitute(s string, lookup func(key string) (string, bool)) string {
	if !strings.HasPrefix(s, ">") {
		return s
	}
	key := strings.ToUpper(strings.TrimSpace(s[1:]))
	if v, ok := lookup(key); ok {
		return v
	}
	return s
}

// textPrim is text with the stroke paths kept (board texts, for CAM).
func (s *Scene) textPrim(t TextSpec) (geom.Shape, *Prim) {
	if s.VectorFont {
		t.Font = "vector"
	}
	t.VerticalDown = s.VerticalDown
	t.ReadableMirror = s.ReadableMirror
	sh, _, p := textGeometry(t)
	return sh, p
}
