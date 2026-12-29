package font

import (
	_ "embed"
	"strings"
	"sync"

	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

//go:embed LiberationSans-Regular.ttf
var sansTTF []byte

//go:embed LiberationMono-Regular.ttf
var monoTTF []byte

// CapRatio is the height of capital letters relative to the text size for
// the proportional and fixed fonts, as Eagle draws them.
var CapRatio = 0.97

// outline font data in font units, y up.
type ttfGlyph struct {
	adv      float64
	contours []Polyline
}

type ttfFont struct {
	once   sync.Once
	data   []byte
	f      *sfnt.Font
	upem   float64
	capH   float64
	mu     sync.Mutex
	glyphs map[rune]*ttfGlyph
}

var (
	sans = &ttfFont{data: sansTTF}
	mono = &ttfFont{data: monoTTF}
)

func (t *ttfFont) init() {
	t.once.Do(func() {
		f, err := sfnt.Parse(t.data)
		if err != nil {
			panic("font: " + err.Error())
		}
		t.f = f
		t.upem = float64(f.UnitsPerEm())
		t.glyphs = map[rune]*ttfGlyph{}
		h := t.glyph('H')
		top := 0.0
		for _, c := range h.contours {
			for _, p := range c {
				if p.Y > top {
					top = p.Y
				}
			}
		}
		t.capH = top
	})
}

// glyph returns the outline of r in font units with y up.
func (t *ttfFont) glyph(r rune) *ttfGlyph {
	t.mu.Lock()
	defer t.mu.Unlock()
	if g, ok := t.glyphs[r]; ok {
		return g
	}
	var b sfnt.Buffer
	ppem := fixed.Int26_6(int(t.upem) << 6)
	idx, err := t.f.GlyphIndex(&b, r)
	if err != nil || idx == 0 {
		idx, _ = t.f.GlyphIndex(&b, '?')
	}
	g := &ttfGlyph{}
	if adv, err := t.f.GlyphAdvance(&b, idx, ppem, xfont.HintingNone); err == nil {
		g.adv = float64(adv) / 64
	}
	segs, err := t.f.LoadGlyph(&b, idx, ppem, nil)
	if err == nil {
		var cur Polyline
		var last Point
		pt := func(p fixed.Point26_6) Point { return Point{float64(p.X) / 64, -float64(p.Y) / 64} }
		flush := func() {
			if len(cur) > 2 {
				g.contours = append(g.contours, cur)
			}
			cur = nil
		}
		for _, s := range segs {
			switch s.Op {
			case sfnt.SegmentOpMoveTo:
				flush()
				last = pt(s.Args[0])
				cur = Polyline{last}
			case sfnt.SegmentOpLineTo:
				last = pt(s.Args[0])
				cur = append(cur, last)
			case sfnt.SegmentOpQuadTo:
				c, e := pt(s.Args[0]), pt(s.Args[1])
				const n = 8
				for i := 1; i <= n; i++ {
					u := float64(i) / n
					a := (1 - u) * (1 - u)
					bb := 2 * (1 - u) * u
					cc := u * u
					cur = append(cur, Point{a*last.X + bb*c.X + cc*e.X, a*last.Y + bb*c.Y + cc*e.Y})
				}
				last = e
			case sfnt.SegmentOpCubeTo:
				c1, c2, e := pt(s.Args[0]), pt(s.Args[1]), pt(s.Args[2])
				const n = 10
				for i := 1; i <= n; i++ {
					u := float64(i) / n
					v := 1 - u
					a, bb, cc, d := v*v*v, 3*v*v*u, 3*v*u*u, u*u*u
					cur = append(cur, Point{a*last.X + bb*c1.X + cc*c2.X + d*e.X, a*last.Y + bb*c1.Y + cc*c2.Y + d*e.Y})
				}
				last = e
			}
		}
		flush()
	}
	t.glyphs[r] = g
	return g
}

func layoutTTF(s string, kind Kind, size float64, ratio int, distance int) Layout {
	t := sans
	if kind == Fixed {
		t = mono
	}
	t.init()
	scale := size * CapRatio / t.capH
	lines := strings.Split(s, "\n")
	l := Layout{Lines: len(lines), LinePitch: size * (1 + float64(distance)/100)}
	for li, line := range lines {
		y0 := -float64(li) * l.LinePitch
		x := 0.0
		rs, bars := markup(line)
		pen := make([]float64, len(rs)+1)
		for ri, r := range rs {
			pen[ri] = x
			g := t.glyph(r)
			for _, c := range g.contours {
				pl := make(Polyline, len(c))
				for k, p := range c {
					pl[k] = Point{x + p.X*scale, y0 + p.Y*scale}
				}
				l.Fills = append(l.Fills, pl)
				l.FillLine = append(l.FillLine, li)
			}
			x += g.adv * scale
		}
		pen[len(rs)] = x
		th := size * float64(ratio) / 100
		for _, run := range barRuns(bars) {
			x0, x1 := pen[run[0]], pen[run[1]]
			yc := y0 + BarHeight*size
			l.Fills = append(l.Fills, Polyline{{x0, yc - th/2}, {x1, yc - th/2}, {x1, yc + th/2}, {x0, yc + th/2}})
			l.FillLine = append(l.FillLine, li)
		}
		l.LineWidths = append(l.LineWidths, x)
		if x > l.Width {
			l.Width = x
		}
	}
	return l
}
