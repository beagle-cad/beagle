// Package render draws scenes with OpenGL into an offscreen framebuffer
// that the UI displays as an image.
//
// Filled shapes use the stencil-then-cover technique: every contour is
// drawn as a triangle fan into the stencil buffer, incrementing for
// counterclockwise triangles and decrementing for clockwise ones, which
// yields the nonzero winding number per pixel. A quad over the batch's
// bounds is then drawn where the stencil is nonzero, in the layer color.
// This handles concave outlines, holes and overlaps exactly as the CPU
// rasterizer does, without tessellation.
package render

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/go-gl/gl/v3.3-core/gl"

	"beagle/internal/geom"
	"beagle/internal/layers"
	"beagle/internal/scene"
)

const vertexShader = `#version 130
in vec2 pos;
uniform vec4 xf; // world -> NDC: ndc = pos * xf.xy + xf.zw
void main() { gl_Position = vec4(pos * xf.xy + xf.zw, 0.0, 1.0); }
` + "\x00"

const fragmentShader = `#version 130
uniform vec4 color;
uniform int pattern;
uniform int viewH;
out vec4 frag;
// Eagle's sixteen fill patterns, 8x8 pixels each, a row's bits from the
// left (read from Eagle's screen: tools/refharness/uisteps/fillpat.py).
const int tiles[128] = int[128](
		0, 0, 0, 0, 0, 0, 0, 0,
		255, 255, 255, 255, 255, 255, 255, 255,
		0, 255, 255, 0, 0, 255, 255, 0,
		16, 32, 64, 128, 1, 2, 4, 8,
		131, 7, 14, 28, 56, 112, 224, 193,
		7, 131, 193, 224, 112, 56, 28, 14,
		32, 16, 8, 4, 2, 1, 128, 64,
		17, 255, 17, 17, 17, 255, 17, 17,
		3, 3, 132, 72, 48, 48, 72, 132,
		170, 85, 170, 85, 170, 85, 170, 85,
		0, 1, 0, 16, 0, 1, 0, 16,
		0, 17, 0, 68, 0, 17, 0, 68,
		0, 170, 0, 170, 0, 170, 0, 170,
		0, 85, 0, 85, 0, 85, 0, 85,
		85, 0, 85, 0, 85, 0, 85, 0,
		170, 0, 170, 0, 170, 0, 170, 0
);
void main() {
	// In screen pixels like Eagle's, counted from the canvas's top left.
	int x = int(gl_FragCoord.x);
	int y = viewH - 1 - int(gl_FragCoord.y);
	if (pattern != 1 && pattern >= 0 && pattern < 16) {
		int row = tiles[pattern * 8 + y % 8];
		if (((row >> (7 - x % 8)) & 1) == 0) discard;
	}
	frag = color;
}
` + "\x00"

type batch struct {
	layer  int
	side   scene.Side
	kind   scene.Kind
	first  int32 // first vertex in the shared buffer
	count  int32
	bounds geom.Rect
	// size is the text size of a batch of labels (mm; 0 otherwise).
	size float64
	// hi marks a batch of highlighted items.
	hi bool
}

// Canvas renders a scene.
type Canvas struct {
	fbo, tex, rb   uint32
	msFBO, msColor uint32
	w, h           int

	prog        uint32
	uXf, uColor int32
	uPattern    int32
	uViewH      int32
	vao, vbo    uint32
	batches     []batch
	quadFirst   int32
	vertCount   int32

	// View: center of the view in world mm and pixels per mm.
	Center geom.Pt
	Scale  float64

	Palette *layers.Palette
	// Surround, when set, is the color around the board (the board area is
	// filled with the palette background on scene.LayerBoardArea).
	Surround *color.RGBA
	Layers   map[int]layers.Info
	// Visible selects which layers to draw.
	Visible map[int]bool
	// ShowInner shows the pad and via shapes of the inner layers.
	ShowInner bool

	World geom.Rect

	// DrawOrder orders layers for painting (default: board order).
	DrawOrder func([]int) []int
	// Alpha is the layer opacity (boards blend layers; schematics do not).
	Alpha float32
	// MinText is the minimum visible text size (pixels, SET
	// MIN_TEXT_SIZE): smaller labels are not drawn.
	MinText float64
	// Highlighted, when set before Upload, picks the items SHOW
	// highlights: they are drawn opaque, over the others, in their layer's
	// highlight color (HighlightColor).
	Highlighted func(*scene.Item) bool
	// Highlight is the highlight style (Settings > Colors).
	Highlight HighlightStyle
	// DimLayer, when set, is the one layer drawn in its color (Single
	// Layer Mode): the others take DimColor, but for pads, vias and
	// airwires (as Eagle 9.6.1).
	DimLayer int
	DimColor color.RGBA
	// Flip is Eagle's View > Flip Board: the board seen from below,
	// mirrored left to right with the bottom layers drawn over the top.
	Flip bool
}

// HighlightStyle is how highlighted objects are colored (Settings >
// Colors > Highlight, as Eagle 9.6.1 shows them: tools/refharness/uisteps/
// settings.py). Value 128 gives each color's highlight (highlightOf), 0
// black and 255 white, in between mixed.
// High Contrast instead turns each layer's color by Hue degrees, at full
// saturation and brightness (red at -175: cyan).
type HighlightStyle struct {
	Value    int
	Contrast bool
	Hue      int
}

// DefaultHighlight is Eagle's default style.
var DefaultHighlight = HighlightStyle{Value: 128, Hue: -175}

// HighlightColor is the highlight color for a palette index.
func (c *Canvas) HighlightColor(idx int) [4]float32 {
	h := c.Highlight
	if h.Contrast {
		n := c.Palette.Color(idx)
		hue := rgbHue(n) + float64(h.Hue)
		r, g, b := hsvRGB(hue, 1, 1)
		return [4]float32{r, g, b, 1}
	}
	col := highlightOf(c.Palette.Color(idx))
	v := float32(h.Value)
	for k := 0; k < 3; k++ {
		if v < 128 {
			col[k] *= v / 128
		} else {
			col[k] += (1 - col[k]) * (v - 128) / 127
		}
	}
	col[3] = 1
	return col
}

// highlightOf is Eagle 9.6.1's highlight of a color, which is not the
// palette's highlight entry (its index plus 8) but made from the color:
// measured on a board, top (201,13,12) gives (255,44,2), bottom
// (6,150,215) (20,145,255), pads (61,220,151) (26,255,191) and the
// Unrouted layer's (200,200,50) (213,255,1). Beagle's fit: the hue turned
// 10 degrees, fully saturated, at least half light (HSL). A gray has no
// hue and stays gray, lighter: tPlace's (160,160,160) gives (236,236,236),
// (192,192,192) (252,252,252) (INFO R1's highlight).
func highlightOf(c color.RGBA) [4]float32 {
	if c.R == c.G && c.G == c.B {
		v := float32(min(255, 156+int(c.R)/2)) / 255
		return [4]float32{v, v, v, 1}
	}
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	l := (math.Max(r, math.Max(g, b)) + math.Min(r, math.Min(g, b))) / 2
	l = math.Max(l, 0.5)
	// HSL with saturation 1: chroma 1-|2l-1| around l.
	ch := 1 - math.Abs(2*l-1)
	hr, hg, hb := hsvRGB(rgbHue(c)+10, 1, 1) // the hue's pure color
	mix := func(p float32) float32 { return float32(l - ch/2 + float64(p)*ch) }
	return [4]float32{mix(hr), mix(hg), mix(hb), 1}
}

// rgbHue is a color's hue in degrees.
func rgbHue(c color.RGBA) float64 {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	d := mx - mn
	if d == 0 {
		return 0
	}
	var h float64
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60
}

// hsvRGB converts hue (degrees), saturation and value to RGB.
func hsvRGB(h, s, v float64) (r, g, b float32) {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 60
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h, 2)-1))
	var rr, gg, bb float64
	switch int(h) {
	case 0:
		rr, gg = c, x
	case 1:
		rr, gg = x, c
	case 2:
		gg, bb = c, x
	case 3:
		gg, bb = x, c
	case 4:
		rr, bb = x, c
	default:
		rr, bb = c, x
	}
	m := v - c
	return float32(rr + m), float32(gg + m), float32(bb + m)
}

// New creates a canvas. A GL context must be current.
func New() (*Canvas, error) {
	c := &Canvas{Scale: 10, Visible: map[int]bool{}, Layers: map[int]layers.Info{}, DrawOrder: layers.BoardDrawOrder, Alpha: 0.8}
	prog, err := program(vertexShader, fragmentShader)
	if err != nil {
		return nil, err
	}
	c.prog = prog
	c.uXf = gl.GetUniformLocation(prog, gl.Str("xf\x00"))
	c.uColor = gl.GetUniformLocation(prog, gl.Str("color\x00"))
	c.uPattern = gl.GetUniformLocation(prog, gl.Str("pattern\x00"))
	gl.GenVertexArrays(1, &c.vao)
	gl.GenBuffers(1, &c.vbo)
	return c, nil
}

// Upload converts a scene into GPU buffers, grouped by layer, side and kind.
func (c *Canvas) Upload(sc *scene.Scene) {
	type key struct {
		layer int
		side  scene.Side
		kind  scene.Kind
		size  float64
		hi    bool
	}
	groups := map[key][]*scene.Item{}
	var order []key
	for i := range sc.Items {
		it := &sc.Items[i]
		k := key{it.Layer, it.Side, it.Kind, 0, c.Highlighted != nil && c.Highlighted(it)}
		if it.Kind == scene.Label || it.Kind == scene.Name {
			// Labels by size (5% steps), to leave out the small ones.
			k.size = math.Pow(1.05, math.Floor(math.Log(it.TextSize)/math.Log(1.05)))
		}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], it)
	}
	var verts []float32
	c.batches = c.batches[:0]
	for _, k := range order {
		b := batch{layer: k.layer, side: k.side, kind: k.kind, size: k.size, hi: k.hi, first: int32(len(verts) / 2), bounds: geom.EmptyRect()}
		for _, it := range groups[k] {
			for _, ct := range it.Shape {
				if len(ct) < 2 || (len(ct) < 3 && k.kind != scene.Hairline) {
					continue
				}
				if k.kind == scene.Hairline {
					// Line segments around the contour.
					for i := range ct {
						a, bb := ct[i], ct[(i+1)%len(ct)]
						verts = append(verts, float32(a.X), float32(a.Y), float32(bb.X), float32(bb.Y))
					}
				} else {
					// Triangle fan as explicit triangles.
					p0 := ct[0]
					for i := 1; i+1 < len(ct); i++ {
						verts = append(verts,
							float32(p0.X), float32(p0.Y),
							float32(ct[i].X), float32(ct[i].Y),
							float32(ct[i+1].X), float32(ct[i+1].Y))
					}
				}
				for _, p := range ct {
					b.bounds = b.bounds.Extend(p)
				}
			}
		}
		b.count = int32(len(verts)/2) - b.first
		if b.count > 0 {
			c.batches = append(c.batches, b)
		}
	}
	// One cover quad per batch, appended after the geometry.
	c.quadFirst = int32(len(verts) / 2)
	for _, b := range c.batches {
		r := b.bounds.Inflate(0.01)
		verts = append(verts,
			float32(r.Min.X), float32(r.Min.Y), float32(r.Max.X), float32(r.Min.Y), float32(r.Max.X), float32(r.Max.Y),
			float32(r.Min.X), float32(r.Min.Y), float32(r.Max.X), float32(r.Max.Y), float32(r.Min.X), float32(r.Max.Y))
	}
	c.vertCount = int32(len(verts) / 2)
	gl.BindVertexArray(c.vao)
	gl.BindBuffer(gl.ARRAY_BUFFER, c.vbo)
	if len(verts) > 0 {
		gl.BufferData(gl.ARRAY_BUFFER, len(verts)*4, gl.Ptr(verts), gl.STATIC_DRAW)
	}
	loc := uint32(gl.GetAttribLocation(c.prog, gl.Str("pos\x00")))
	gl.EnableVertexAttribArray(loc)
	gl.VertexAttribPointer(loc, 2, gl.FLOAT, false, 8, nil)
	gl.BindVertexArray(0)
	c.World = sc.Bounds
}

// Fit sets the view to show r in a w by h pixel area.
func (c *Canvas) Fit(r geom.Rect, w, h int) {
	if r.Empty() || w <= 0 || h <= 0 {
		return
	}
	c.Center = r.Center()
	c.Scale = 0.95 * math.Min(float64(w)/r.W(), float64(h)/r.H())
}

// ScreenToWorld converts canvas pixel coordinates (origin top-left).
func (c *Canvas) ScreenToWorld(x, y float64) geom.Pt {
	return geom.Pt{
		X: c.Center.X + c.xSign()*(x-float64(c.w)/2)/c.Scale,
		Y: c.Center.Y - (y-float64(c.h)/2)/c.Scale,
	}
}

// xSign is -1 when the view is flipped.
func (c *Canvas) xSign() float64 {
	if c.Flip {
		return -1
	}
	return 1
}

// WorldX is the canvas pixel column of world x.
func (c *Canvas) WorldX(x float64) float64 {
	return c.xSign()*(x-c.Center.X)*c.Scale + float64(c.w)/2
}

// ZoomAt multiplies the scale by f keeping the world point under (x, y)
// fixed on screen.
func (c *Canvas) ZoomAt(x, y, f float64) {
	before := c.ScreenToWorld(x, y)
	c.Scale *= f
	after := c.ScreenToWorld(x, y)
	c.Center = c.Center.Add(before.Sub(after))
}

// Pan moves the view by a pixel delta.
func (c *Canvas) Pan(dx, dy float64) {
	c.Center.X -= c.xSign() * dx / c.Scale
	c.Center.Y += dy / c.Scale
}

// Samples is the multisampling level of the canvas.
const Samples = 4

func (c *Canvas) resize(w, h int) {
	if w == c.w && h == c.h && c.fbo != 0 {
		return
	}
	if c.fbo != 0 {
		gl.DeleteFramebuffers(1, &c.fbo)
		gl.DeleteTextures(1, &c.tex)
		gl.DeleteFramebuffers(1, &c.msFBO)
		gl.DeleteRenderbuffers(1, &c.msColor)
		gl.DeleteRenderbuffers(1, &c.rb)
	}
	c.w, c.h = w, h
	// Resolve target: a plain texture the UI displays.
	gl.GenTextures(1, &c.tex)
	gl.BindTexture(gl.TEXTURE_2D, c.tex)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, int32(w), int32(h), 0, gl.RGBA, gl.UNSIGNED_BYTE, nil)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	gl.GenFramebuffers(1, &c.fbo)
	gl.BindFramebuffer(gl.FRAMEBUFFER, c.fbo)
	gl.FramebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, c.tex, 0)
	// Multisampled drawing target with stencil.
	gl.GenRenderbuffers(1, &c.msColor)
	gl.BindRenderbuffer(gl.RENDERBUFFER, c.msColor)
	gl.RenderbufferStorageMultisample(gl.RENDERBUFFER, Samples, gl.RGBA8, int32(w), int32(h))
	gl.GenRenderbuffers(1, &c.rb)
	gl.BindRenderbuffer(gl.RENDERBUFFER, c.rb)
	gl.RenderbufferStorageMultisample(gl.RENDERBUFFER, Samples, gl.DEPTH24_STENCIL8, int32(w), int32(h))
	gl.GenFramebuffers(1, &c.msFBO)
	gl.BindFramebuffer(gl.FRAMEBUFFER, c.msFBO)
	gl.FramebufferRenderbuffer(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.RENDERBUFFER, c.msColor)
	gl.FramebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_STENCIL_ATTACHMENT, gl.RENDERBUFFER, c.rb)
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
}

// resolve copies the multisampled rendering into the display texture.
func (c *Canvas) resolve() {
	gl.BindFramebuffer(gl.READ_FRAMEBUFFER, c.msFBO)
	gl.BindFramebuffer(gl.DRAW_FRAMEBUFFER, c.fbo)
	gl.BlitFramebuffer(0, 0, int32(c.w), int32(c.h), 0, 0, int32(c.w), int32(c.h), gl.COLOR_BUFFER_BIT, gl.NEAREST)
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
}

// Texture returns the GL texture holding the last rendering.
func (c *Canvas) Texture() uint32 { return c.tex }

func rgba(col color.RGBA, alpha float32) [4]float32 {
	// Palettes may carry their own alpha (Eagle's do); 0 means opaque.
	if col.A != 0 {
		alpha *= float32(col.A) / 255
	}
	return [4]float32{float32(col.R) / 255, float32(col.G) / 255, float32(col.B) / 255, alpha}
}

// Draw renders the scene at w by h pixels into the canvas texture.
func (c *Canvas) Draw(w, h int) {
	if w < 1 || h < 1 {
		return
	}
	c.resize(w, h)
	gl.BindFramebuffer(gl.FRAMEBUFFER, c.msFBO)
	gl.Viewport(0, 0, int32(w), int32(h))
	bg := c.Palette.Background
	if c.Surround != nil {
		bg = *c.Surround
	}
	gl.ClearColor(float32(bg.R)/255, float32(bg.G)/255, float32(bg.B)/255, 1)
	gl.ClearStencil(0)
	gl.Clear(gl.COLOR_BUFFER_BIT | gl.STENCIL_BUFFER_BIT)
	gl.Disable(gl.DEPTH_TEST)
	gl.Disable(gl.CULL_FACE)
	gl.Disable(gl.SCISSOR_TEST)
	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
	gl.UseProgram(c.prog)
	gl.Uniform1i(c.uViewH, int32(h))
	sx := float32(c.xSign() * 2 * c.Scale / float64(w))
	sy := float32(2 * c.Scale / float64(h))
	gl.Uniform4f(c.uXf, sx, sy, float32(-c.Center.X)*sx, float32(-c.Center.Y)*sy)
	gl.BindVertexArray(c.vao)

	present := map[int]bool{}
	for _, b := range c.batches {
		present[b.layer] = true
	}
	var nums []int
	for n := range present {
		nums = append(nums, n)
	}
	order := c.DrawOrder(nums)
	if c.Flip {
		order = layers.FlippedBoardDrawOrder(nums)
	}
	showTop, showBottom := c.Visible[1], c.Visible[16]

	drawFill := func(i int, col [4]float32, pattern int32) {
		b := c.batches[i]
		// Stencil pass.
		gl.Enable(gl.STENCIL_TEST)
		gl.ColorMask(false, false, false, false)
		gl.StencilFunc(gl.ALWAYS, 0, 0xff)
		gl.StencilOpSeparate(gl.FRONT, gl.KEEP, gl.KEEP, gl.INCR_WRAP)
		gl.StencilOpSeparate(gl.BACK, gl.KEEP, gl.KEEP, gl.DECR_WRAP)
		// The fragment shader runs during the stencil pass too; a pattern
		// would discard fragments and corrupt the winding count.
		gl.Uniform1i(c.uPattern, 1)
		gl.DrawArrays(gl.TRIANGLES, b.first, b.count)
		// Cover pass: color where the winding number is nonzero, which
		// also resets the stencil to zero.
		gl.ColorMask(true, true, true, true)
		gl.StencilFunc(gl.NOTEQUAL, 0, 0xff)
		gl.StencilOp(gl.ZERO, gl.ZERO, gl.ZERO)
		gl.Uniform4f(c.uColor, col[0], col[1], col[2], col[3])
		gl.Uniform1i(c.uPattern, pattern)
		gl.DrawArrays(gl.TRIANGLES, c.quadFirst+int32(i)*6, 6)
		gl.Disable(gl.STENCIL_TEST)
		if pattern != 1 {
			// Pattern fills discard fragments, and discarded fragments do not
			// reset the stencil; clear it so the next batch starts at zero.
			gl.Clear(gl.STENCIL_BUFFER_BIT)
		}
	}
	// The normal items, then the highlighted ones over them.
	for _, hi := range []bool{false, true} {
		for _, ln := range order {
			if !c.Visible[ln] {
				continue
			}
			info, ok := c.Layers[ln]
			if !ok {
				info = layers.Info{Number: ln, Color: 7, Fill: 1}
			}
			col := rgba(c.Palette.Color(info.Color), c.Alpha)
			if c.DimLayer > 0 && ln != c.DimLayer && ln != 17 && ln != 18 && ln != 19 && ln != scene.LayerBoardArea {
				// Eagle's dimmed layers show at about 27% over black
				// (Dimmed 200,200,200 as 55,55,55; red 255 as 70).
				col = rgba(c.DimColor, c.Alpha)
				col[3] *= 0.344
			}
			if hi {
				// Opaque in the highlight color; patterned layers keep
				// their pattern (Eagle's highlighted stop masks stay thin
				// rings round the pads, INFO R1).
				col = c.HighlightColor(info.Color)
			}
			for i, b := range c.batches {
				if b.layer != ln || b.hi != hi || b.kind == scene.Drill || b.kind == scene.Label || b.kind == scene.Name {
					continue
				}
				if ln == 17 || ln == 18 {
					switch b.side {
					case scene.TopSide:
						if !showTop && showBottom {
							continue
						}
					case scene.BottomSide:
						if !showBottom {
							continue
						}
					case scene.InnerSide:
						if !c.ShowInner {
							continue
						}
					}
				}
				if b.kind == scene.Hairline {
					gl.Uniform4f(c.uColor, col[0], col[1], col[2], 1)
					gl.Uniform1i(c.uPattern, 1)
					gl.DrawArrays(gl.LINES, b.first, b.count)
					continue
				}
				drawFill(i, col, int32(info.Fill))
			}
		}
	}
	// Drill holes in the background color over pads and vias.
	bgc := rgba(bg, 1)
	for i, b := range c.batches {
		if b.kind == scene.Drill && c.Visible[b.layer] {
			drawFill(i, bgc, 1)
		}
	}
	// Labels (pad names, via lengths) on top, contrasting with the
	// background (Eagle: light gray, a little transparent), then signal
	// names in the Unrouted layer's color.
	label := [4]float32{0.75, 0.75, 0.75, 0.83}
	if int(bg.R)+int(bg.G)+int(bg.B) > 384 {
		label = [4]float32{0, 0, 0, 1}
	}
	name := rgba(c.Palette.Color(c.Layers[19].Color), 1)
	for _, k := range []scene.Kind{scene.Label, scene.Name} {
		for i, b := range c.batches {
			if b.kind == k && c.Visible[b.layer] && b.size*c.Scale >= c.MinText {
				switch {
				case k == scene.Label:
					drawFill(i, label, 1)
				case b.hi:
					drawFill(i, c.HighlightColor(c.Layers[19].Color), 1)
				default:
					drawFill(i, name, 1)
				}
			}
		}
	}
	gl.BindVertexArray(0)
	gl.UseProgram(0)
	c.resolve()
}

// ReadImage returns the current canvas contents.
func (c *Canvas) ReadImage() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.w, c.h))
	gl.BindFramebuffer(gl.FRAMEBUFFER, c.fbo)
	gl.ReadPixels(0, 0, int32(c.w), int32(c.h), gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(img.Pix))
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
	flipRows(img)
	return img
}

func flipRows(img *image.RGBA) {
	h := img.Bounds().Dy()
	row := make([]byte, img.Stride)
	for y := 0; y < h/2; y++ {
		a := img.Pix[y*img.Stride : (y+1)*img.Stride]
		b := img.Pix[(h-1-y)*img.Stride : (h-y)*img.Stride]
		copy(row, a)
		copy(a, b)
		copy(b, row)
	}
}

func compile(src string, kind uint32) (uint32, error) {
	s := gl.CreateShader(kind)
	cs, free := gl.Strs(src)
	gl.ShaderSource(s, 1, cs, nil)
	free()
	gl.CompileShader(s)
	var ok int32
	gl.GetShaderiv(s, gl.COMPILE_STATUS, &ok)
	if ok == gl.FALSE {
		var n int32
		gl.GetShaderiv(s, gl.INFO_LOG_LENGTH, &n)
		log := strings.Repeat("\x00", int(n+1))
		gl.GetShaderInfoLog(s, n, nil, gl.Str(log))
		return 0, fmt.Errorf("shader: %s", log)
	}
	return s, nil
}

func program(vs, fs string) (uint32, error) {
	v, err := compile(vs, gl.VERTEX_SHADER)
	if err != nil {
		return 0, err
	}
	f, err := compile(fs, gl.FRAGMENT_SHADER)
	if err != nil {
		return 0, err
	}
	p := gl.CreateProgram()
	gl.AttachShader(p, v)
	gl.AttachShader(p, f)
	gl.LinkProgram(p)
	var ok int32
	gl.GetProgramiv(p, gl.LINK_STATUS, &ok)
	if ok == gl.FALSE {
		return 0, errors.New("link failed")
	}
	gl.DeleteShader(v)
	gl.DeleteShader(f)
	return p, nil
}

// Image reads back the last drawn canvas (top row first).
func (c *Canvas) Image() *image.RGBA {
	if c.fbo == 0 || c.w <= 0 || c.h <= 0 {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, c.w, c.h))
	gl.BindFramebuffer(gl.READ_FRAMEBUFFER, c.fbo)
	gl.ReadPixels(0, 0, int32(c.w), int32(c.h), gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(img.Pix))
	gl.BindFramebuffer(gl.READ_FRAMEBUFFER, 0)
	row := make([]byte, img.Stride)
	for y := 0; y < c.h/2; y++ {
		a := img.Pix[y*img.Stride : (y+1)*img.Stride]
		b := img.Pix[(c.h-1-y)*img.Stride : (c.h-y)*img.Stride]
		copy(row, a)
		copy(a, b)
		copy(b, row)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	return img
}
