package editor

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/poly"
	"beagle/internal/scene"
)

// Labels are the texts a board element shows: its NAME, VALUE and other
// placeholder texts (>NAME in the package; positioned attributes once the
// element is smashed). Board texts on silkscreen layers are listed with
// them (Part ""), since they are printed alike.

// silkLayers are the layers whose texts and lines can end up in the
// silkscreen: tPlace, tNames, tValues and their bottom twins. printed are
// the ones Beagle's default CAM job (and Eagle's) puts in the silkscreen
// files.
var (
	silkLayers = map[int]bool{21: true, 25: true, 27: true, 22: true, 26: true, 28: true}
	printed    = map[int]bool{21: true, 25: true, 22: true, 26: true}
)

// bottomLayer tells whether a layer belongs to the bottom side.
func bottomLayer(l int) bool {
	switch l {
	case 16, 22, 24, 26, 28, 30, 32, 34, 36, 38, 40, 42, 52:
		return true
	}
	return false
}

// LabelInfo is a label as drawn.
type LabelInfo struct {
	Part     string  `json:"part"` // "" for a board text
	Text     string  `json:"text"` // NAME, VALUE, another attribute, or the board text
	Shows    string  `json:"shows"`
	Smashed  bool    `json:"smashed,omitempty"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Rotation float64 `json:"rotation"`
	Mirror   bool    `json:"mirror,omitempty"`
	Size     float64 `json:"size"`
	Ratio    int     `json:"ratio"`
	Align    string  `json:"align"`
	Layer    int     `json:"layer"`
	LayerNm  string  `json:"layer_name"`
	Side     string  `json:"side"`
	Visible  bool    `json:"visible"`
	// Printed: on a layer the default CAM job puts in the silkscreen.
	Printed bool `json:"printed"`
	// Bounds is the drawn extent of the letters (x1 y1 x2 y2, mm), as the
	// CAM job draws them (vector font).
	Bounds   []float64  `json:"bounds,omitempty"`
	Overlaps []LabelHit `json:"overlaps,omitempty"`

	box  geom.Rect
	item *scene.Item
}

// LabelHit is something a label overlaps.
type LabelHit struct {
	// Kind is pad, smd, via, hole, outline (a part's silkscreen lines),
	// label, text (board text), board_edge or outside_board.
	Kind string `json:"kind"`
	Part string `json:"part,omitempty"`
	Name string `json:"name,omitempty"` // pad name, label text (NAME, VALUE), board text
	// At is where a pad, SMD, via or hole is (mm).
	At []float64 `json:"at,omitempty"`
}

func (h LabelHit) key() string { return fmt.Sprintf("%s|%s|%s|%v", h.Kind, h.Part, h.Name, h.At) }

// labelKey names an attribute or placeholder text: ">NAME" -> "NAME".
func labelKey(s string) string { return strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(s, ">"))) }

// Labels lists the labels of the named elements (all when none are named)
// and, with all, the board texts on silkscreen layers. With check, each
// label on a silkscreen layer lists what its box, grown by clearance mm,
// overlaps on its side.
func (e *Editor) Labels(parts []string, all bool, check bool, clearance float64) []LabelInfo {
	b := e.File.Drawing.Board
	if b == nil {
		return nil
	}
	want := map[string]bool{}
	for _, p := range parts {
		want[strings.ToUpper(p)] = true
	}
	sc := scene.Board(e.File.Eagle, scene.BoardOptions{VectorFont: true})
	var out []LabelInfo
	for i := range sc.Items {
		it := &sc.Items[i]
		el, _ := it.Owner.(*eagle.Element)
		var l LabelInfo
		switch o := it.Ref.(type) {
		case *eagle.Attribute:
			if el == nil {
				continue
			}
			l = LabelInfo{Part: el.Name, Text: labelKey(o.Name), Smashed: true, X: o.X.V.MM(), Y: o.Y.Or(0).MM(),
				Rotation: o.Rot.Angle, Mirror: o.Rot.Mirror, Size: o.Size.Or(0).MM(), Ratio: o.Ratio.Or(8),
				Align: o.Align, Layer: it.Layer, Visible: true}
		case *eagle.Text:
			if el != nil {
				if !strings.HasPrefix(o.Text, ">") {
					continue // the package's own fixed texts
				}
				t := scene.ElementPlacement(el)
				p := t.Apply(geom.Pt{X: o.X.MM(), Y: o.Y.MM()})
				r := scene.XformRot(t, o.Rot)
				l = LabelInfo{Part: el.Name, Text: labelKey(o.Text), X: p.X, Y: p.Y, Rotation: r.Angle, Mirror: r.Mirror,
					Size: o.Size.MM(), Ratio: o.Ratio, Align: o.Align, Layer: it.Layer, Visible: true}
			} else {
				if !silkLayers[it.Layer] || !all {
					continue
				}
				l = LabelInfo{Text: o.Text, X: o.X.MM(), Y: o.Y.MM(), Rotation: o.Rot.Angle, Mirror: o.Rot.Mirror,
					Size: o.Size.MM(), Ratio: o.Ratio, Align: o.Align, Layer: it.Layer, Visible: true}
			}
		default:
			continue
		}
		if l.Part != "" && len(want) > 0 && !want[strings.ToUpper(l.Part)] {
			continue
		}
		if l.Part == "" && len(want) > 0 {
			continue
		}
		l.item = it
		l.box = it.Shape.Bounds()
		out = append(out, l)
	}
	// Smashed labels that are hidden are not drawn: list them too.
	if b.Elements != nil {
		for _, el := range b.Elements.Elements {
			if !el.Smashed || len(want) > 0 && !want[strings.ToUpper(el.Name)] {
				continue
			}
			for _, a := range el.Attributes {
				if !a.X.Set || !a.Layer.Set || a.Display != "off" {
					continue
				}
				out = append(out, LabelInfo{Part: el.Name, Text: labelKey(a.Name), Smashed: true, X: a.X.V.MM(), Y: a.Y.Or(0).MM(),
					Rotation: a.Rot.Angle, Mirror: a.Rot.Mirror, Size: a.Size.Or(0).MM(), Ratio: a.Ratio.Or(8),
					Align: a.Align, Layer: a.Layer.V, box: geom.EmptyRect()})
			}
		}
	}
	for i := range out {
		l := &out[i]
		l.Shows = labelShows(e, l)
		if l.Align == "" {
			l.Align = "bottom-left"
		}
		l.LayerNm = e.layerName(l.Layer)
		l.Side = "top"
		if bottomLayer(l.Layer) {
			l.Side = "bottom"
		}
		l.Printed = l.Visible && printed[l.Layer]
		if l.Visible && !l.box.Empty() {
			l.Bounds = []float64{round3(l.box.Min.X), round3(l.box.Min.Y), round3(l.box.Max.X), round3(l.box.Max.Y)}
		}
		l.X, l.Y, l.Size = round3(l.X), round3(l.Y), round3(l.Size)
	}
	if check {
		e.labelOverlaps(sc, out, clearance)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Part != out[j].Part {
			return out[i].Part < out[j].Part
		}
		return out[i].Text < out[j].Text
	})
	return out
}

// labelShows is the string a label draws.
func labelShows(e *Editor, l *LabelInfo) string {
	if l.Part == "" {
		return l.Text
	}
	el := e.findElement(l.Part)
	if el == nil {
		return ""
	}
	switch l.Text {
	case "NAME":
		return el.Name
	case "VALUE":
		return el.Value
	case "PACKAGE":
		return el.Package
	}
	for _, a := range el.Attributes {
		if labelKey(a.Name) == l.Text {
			return a.Value.Or("")
		}
	}
	return ""
}

func (e *Editor) findElement(name string) *eagle.Element {
	b := e.File.Drawing.Board
	if b == nil || b.Elements == nil {
		return nil
	}
	for _, el := range b.Elements.Elements {
		if strings.EqualFold(el.Name, name) {
			return el
		}
	}
	return nil
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

func rectShape(r geom.Rect) geom.Shape {
	return geom.Shape{geom.RectShape(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y)}
}

// labelOverlaps fills in what each visible label on a silkscreen layer
// overlaps on its side: exposed copper (pads, SMDs, vias), holes, other
// parts' silkscreen lines, other labels and texts on silkscreen layers,
// and the board's edge.
func (e *Editor) labelOverlaps(sc *scene.Scene, labels []LabelInfo, clearance float64) {
	type target struct {
		it  *scene.Item
		box geom.Rect
		hit LabelHit
		top bool
		bot bool
	}
	var targets []target
	// Labels are targets of each other: by their own items.
	isLabel := map[*scene.Item]LabelHit{}
	for _, l := range labels {
		if l.item != nil {
			h := LabelHit{Kind: "label", Part: l.Part, Name: l.Text}
			if l.Part == "" {
				h = LabelHit{Kind: "text", Name: l.Text}
			}
			isLabel[l.item] = h
		}
	}
	for i := range sc.Items {
		it := &sc.Items[i]
		el, _ := it.Owner.(*eagle.Element)
		part := ""
		if el != nil {
			part = el.Name
		}
		t := target{it: it}
		switch o := it.Ref.(type) {
		case *eagle.Pad:
			if it.Layer != 17 {
				continue
			}
			t.hit = LabelHit{Kind: "pad", Part: part, Name: o.Name, At: []float64{round3(it.At.X), round3(it.At.Y)}}
			t.top, t.bot = it.Side == scene.TopSide, it.Side == scene.BottomSide
		case *eagle.Smd:
			if it.Layer != 1 && it.Layer != 16 {
				continue
			}
			c := it.Shape.Bounds().Center()
			t.hit = LabelHit{Kind: "smd", Part: part, Name: o.Name, At: []float64{round3(c.X), round3(c.Y)}}
			t.top, t.bot = it.Layer == 1, it.Layer == 16
		case *eagle.Via:
			if it.Layer != 18 || it.Kind == scene.Drill {
				continue
			}
			t.hit = LabelHit{Kind: "via", Name: viaSignal(it), At: []float64{round3(it.At.X), round3(it.At.Y)}}
			t.top, t.bot = true, true
		case *eagle.Hole:
			if it.Layer != 45 {
				continue
			}
			c := it.Shape.Bounds().Center()
			t.hit = LabelHit{Kind: "hole", Part: part, At: []float64{round3(c.X), round3(c.Y)}}
			t.top, t.bot = true, true
		case *eagle.Text, *eagle.Attribute:
			h, ok := isLabel[it]
			if !ok {
				// A text not listed (a package's own text, or a board text
				// outside the labels asked for): still silkscreen.
				if !silkLayers[it.Layer] {
					continue
				}
				h = LabelHit{Kind: "text", Part: part}
				switch x := o.(type) {
				case *eagle.Text:
					h.Name = x.Text
					if el != nil && strings.HasPrefix(x.Text, ">") {
						h = LabelHit{Kind: "label", Part: part, Name: labelKey(x.Text)}
					}
				case *eagle.Attribute:
					h = LabelHit{Kind: "label", Part: part, Name: labelKey(x.Name)}
				}
			}
			if !silkLayers[it.Layer] {
				continue
			}
			t.hit = h
			t.top, t.bot = !bottomLayer(it.Layer), bottomLayer(it.Layer)
		default:
			switch {
			case it.Layer == 20:
				t.hit = LabelHit{Kind: "board_edge"}
				t.top, t.bot = true, true
			case (it.Layer == 21 || it.Layer == 22) && el != nil:
				t.hit = LabelHit{Kind: "outline", Part: part}
				t.top, t.bot = it.Layer == 21, it.Layer == 22
			default:
				continue
			}
		}
		t.box = it.Shape.Bounds()
		if t.box.Empty() {
			continue
		}
		targets = append(targets, t)
	}
	edge, hasEdge := e.OutlineBounds()
	for i := range labels {
		l := &labels[i]
		if !l.Visible || l.item == nil || !silkLayers[l.Layer] || l.box.Empty() {
			continue
		}
		box := l.box.Inflate(clearance)
		shape := rectShape(box)
		bottom := bottomLayer(l.Layer)
		seen := map[string]bool{}
		for _, t := range targets {
			if t.it == l.item || bottom && !t.bot || !bottom && !t.top || !box.Overlaps(t.box) {
				continue
			}
			if seen[t.hit.key()] {
				continue
			}
			if !touches(box, shape, t.it) {
				continue
			}
			seen[t.hit.key()] = true
			l.Overlaps = append(l.Overlaps, t.hit)
		}
		if hasEdge && (box.Min.X < edge.Min.X || box.Min.Y < edge.Min.Y || box.Max.X > edge.Max.X || box.Max.Y > edge.Max.Y) {
			l.Overlaps = append(l.Overlaps, LabelHit{Kind: "outside_board"})
		}
	}
}

func viaSignal(it *scene.Item) string {
	if s, ok := it.Owner.(*eagle.Signal); ok {
		return s.Name
	}
	return ""
}

// LabelSpec changes one label of a board element; nil fields stay.
type LabelSpec struct {
	Part     string
	Text     string // NAME (default), VALUE or another attribute
	X, Y     *float64
	Rotation *float64
	Size     *float64
	Ratio    *int
	Align    *string
	Layer    *int
	Visible  *bool
}

// SetLabels changes element labels, as one UNDO step: each element is
// smashed first (its texts become attributes placed where they were
// drawn), then the label's properties are set. A label the package has no
// text for is added (it needs x and y). Nothing changes when a spec is
// wrong. A label put on a bottom layer reads mirrored (from below), on a
// top layer unmirrored.
func (e *Editor) SetLabels(specs []LabelSpec) error {
	b := e.File.Drawing.Board
	if e.Kind != Board || b == nil {
		return fmt.Errorf("labels are set in boards")
	}
	type job struct {
		s  LabelSpec
		el *eagle.Element
	}
	var jobs []job
	for i, s := range specs {
		el := e.findElement(s.Part)
		if el == nil {
			return fmt.Errorf("label %d: no element %q", i+1, s.Part)
		}
		if s.Text == "" {
			s.Text = "NAME"
		}
		s.Text = labelKey(s.Text)
		if s.Size != nil && (*s.Size <= 0 || *s.Size > 100) {
			return fmt.Errorf("label %d: size %g mm is not between 0 and 100", i+1, *s.Size)
		}
		if s.Ratio != nil && (*s.Ratio < 0 || *s.Ratio > 31) {
			return fmt.Errorf("label %d: ratio %d is not between 0 and 31 (%%)", i+1, *s.Ratio)
		}
		if s.Align != nil {
			a := strings.ToLower(strings.TrimSpace(*s.Align))
			found := false
			for _, x := range aligns {
				found = found || x == a
			}
			if !found {
				return fmt.Errorf("label %d: align %q is not one of %s", i+1, *s.Align, strings.Join(aligns, ", "))
			}
			s.Align = &a
		}
		if s.Layer != nil && e.layerByNumber(*s.Layer) == nil {
			return fmt.Errorf("label %d: the board has no layer %d", i+1, *s.Layer)
		}
		if s.Rotation != nil && (math.IsNaN(*s.Rotation) || math.IsInf(*s.Rotation, 0)) {
			return fmt.Errorf("label %d: rotation is not a number", i+1)
		}
		if (s.X == nil) != (s.Y == nil) {
			return fmt.Errorf("label %d: give both x and y", i+1)
		}
		if e.elementPackage(el) == nil {
			return fmt.Errorf("label %d: %s has no package", i+1, el.Name)
		}
		if !hasLabel(e, el, s.Text) && s.X == nil {
			return fmt.Errorf("label %d: %s has no %s text to start from: give x and y to add one", i+1, el.Name, s.Text)
		}
		jobs = append(jobs, job{s, el})
	}
	e.Change()
	for _, j := range jobs {
		s, el := j.s, j.el
		e.smash(Ref{Kind: RElement, Obj: el}, true)
		var a *eagle.Attribute
		for _, x := range el.Attributes {
			if labelKey(x.Name) == s.Text && x.X.Set {
				a = x
				break
			}
		}
		if a == nil {
			// An attribute without a position (or none): give it one.
			for _, x := range el.Attributes {
				if labelKey(x.Name) == s.Text {
					a = x
					break
				}
			}
			if a == nil {
				a = eagle.NewAttribute()
				a.Name = s.Text
				el.Attributes = append(el.Attributes, a)
			}
			layer := 25
			if s.Text == "VALUE" {
				layer = 27
			}
			if el.Rot.Mirror {
				layer++
				a.Rot.Mirror = true
			}
			a.X, a.Y = eagle.Some(eagle.FromMM(*s.X)), eagle.Some(eagle.FromMM(*s.Y))
			a.Layer = eagle.Some(layer)
			a.Size = eagle.Some(eagle.FromMM(1.27))
			if s.Text != "NAME" && s.Text != "VALUE" {
				a.Display = "value"
			}
		}
		if s.X != nil {
			a.X, a.Y = eagle.Some(eagle.FromMM(*s.X)), eagle.Some(eagle.FromMM(*s.Y))
		}
		if s.Rotation != nil {
			a.Rot.Angle = geom.NormDeg(*s.Rotation)
		}
		if s.Size != nil {
			a.Size = eagle.Some(eagle.FromMM(*s.Size))
		}
		if s.Ratio != nil {
			if *s.Ratio == 8 {
				a.Ratio = eagle.Opt[int]{}
			} else {
				a.Ratio = eagle.Some(*s.Ratio)
			}
		}
		if s.Align != nil {
			a.Align = *s.Align
		}
		if s.Layer != nil {
			a.Layer = eagle.Some(*s.Layer)
			a.Rot.Mirror = bottomLayer(*s.Layer)
		}
		if s.Visible != nil {
			switch {
			case !*s.Visible:
				a.Display = "off"
			case a.Display == "off":
				a.Display = "value"
			}
		}
	}
	e.endOp()
	return nil
}

// hasLabel tells whether an element has a text for a label: a positioned
// attribute, or a placeholder text in its package.
func hasLabel(e *Editor, el *eagle.Element, key string) bool {
	for _, a := range el.Attributes {
		if labelKey(a.Name) == key && a.X.Set {
			return true
		}
	}
	if el.Smashed {
		return false
	}
	if pkg := e.elementPackage(el); pkg != nil {
		for _, it := range pkg.Items {
			if t, ok := it.(*eagle.Text); ok && strings.HasPrefix(t.Text, ">") && labelKey(t.Text) == key {
				return true
			}
		}
	}
	return false
}

// touches tells whether a box meets an item: its area, or for hairlines
// (outline lines of width 0, which have none) its line.
func touches(box geom.Rect, shape geom.Shape, it *scene.Item) bool {
	if it.Kind != scene.Hairline && poly.Overlaps(shape, it.Shape) {
		return true
	}
	for _, c := range it.Shape {
		n := len(c)
		if n == 1 && box.Contains(c[0]) {
			return true
		}
		for i := 0; i+1 < n || it.Kind != scene.Hairline && i < n && n > 2; i++ {
			if segmentMeetsRect(c[i], c[(i+1)%n], box) {
				return true
			}
		}
	}
	return false
}

// segmentMeetsRect tells whether the segment a-b has a point in r.
func segmentMeetsRect(a, b geom.Pt, r geom.Rect) bool {
	if r.Contains(a) || r.Contains(b) {
		return true
	}
	// Clip the segment to the rectangle (Liang-Barsky).
	t0, t1 := 0.0, 1.0
	d := b.Sub(a)
	for _, e := range [][2]float64{{-d.X, a.X - r.Min.X}, {d.X, r.Max.X - a.X}, {-d.Y, a.Y - r.Min.Y}, {d.Y, r.Max.Y - a.Y}} {
		p, q := e[0], e[1]
		if p == 0 {
			if q < 0 {
				return false
			}
			continue
		}
		u := q / p
		if p < 0 {
			t0 = math.Max(t0, u)
		} else {
			t1 = math.Min(t1, u)
		}
		if t0 > t1 {
			return false
		}
	}
	return true
}
