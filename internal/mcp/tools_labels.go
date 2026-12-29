package mcp

import (
	"strings"

	"beagle/internal/editor"
)

// --- labels / silkscreen ----------------------------------------------------------

type labelArg struct {
	Part     string   `json:"part"`
	Text     string   `json:"text"`
	X        *float64 `json:"x"`
	Y        *float64 `json:"y"`
	Rotation *float64 `json:"rotation"`
	Size     *float64 `json:"size"`
	Ratio    *int     `json:"ratio"`
	Align    *string  `json:"align"`
	Layer    *int     `json:"layer"`
	Visible  *bool    `json:"visible"`
}

type labelsArgs struct {
	Path      string     `json:"path"`
	Labels    []labelArg `json:"labels"`
	Clearance float64    `json:"clearance"`
}

var alignValues = []string{"bottom-left", "bottom-center", "bottom-right", "center-left", "center", "center-right",
	"top-left", "top-center", "top-right"}

var labelsTool = def("labels", "Set part labels on a board",
	"Places the name and value labels (and other attribute texts) of board parts: position, rotation, size, "+
		"ratio, alignment, layer and visibility, many in one call. Parts are smashed as needed (their texts become "+
		"separately placed, as Eagle's SMASH does); the whole call is one UNDO step, and nothing changes if any "+
		"label is wrong. x and y are the text's origin: the point its align names (bottom-left by default; use "+
		"center to place a label by its middle). Labels move with their part afterwards (place). Returns the "+
		"labels of the parts changed, as silkscreen lists them, with what each overlaps.",
	false,
	map[string]any{
		"path": str("An open board."),
		"labels": array("The labels to set.", object(map[string]any{
			"part":     str("The board part, e.g. R1."),
			"text":     str("NAME (default), VALUE, or another attribute the part shows."),
			"x":        number("X of the text's origin, mm (with y; default: keep)."),
			"y":        number("Y, mm."),
			"rotation": number("Rotation in degrees counterclockwise, absolute: 0, 90, 180, 270 (default: keep)."),
			"size":     number("Text height, mm (default: keep; parts usually use 1.27; 1.0 is about the smallest fabs print well)."),
			"ratio":    integer("Stroke width as % of the size, 0 to 31 (default: keep; Eagle's default 8; 12 to 15 prints more clearly)."),
			"align":    enum("Which point of the text x, y is (default: keep).", alignValues...),
			"layer":    integer("Layer (default: keep): 25 tNames and 21 tPlace are printed on the top silkscreen, 26 and 22 on the bottom; 27 tValues and 28 bValues are not printed by the default CAM job. Bottom layers read mirrored, as seen from below."),
			"visible":  boolean("Show or hide the label (default: keep)."),
		}, "part")),
		"clearance": number("For the overlaps returned: grow each label's box by this, mm (default 0)."),
	}, []string{"path", "labels"},
	func(s *Server, a *labelsArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		if e.Kind != editor.Board {
			return nil, &toolError{msg: "labels works in boards", hint: "a schematic's part texts are moved with run (SMASH, then MOVE 'R1>NAME' (x y);)"}
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		if len(a.Labels) == 0 {
			return nil, &toolError{msg: "no labels given"}
		}
		if a.Clearance < 0 || a.Clearance > 10 {
			return nil, &toolError{msg: "clearance is between 0 and 10 mm"}
		}
		var specs []editor.LabelSpec
		parts := []string{}
		seen := map[string]bool{}
		for _, l := range a.Labels {
			if l.X != nil && l.Y != nil {
				if err := checkCoords(*l.X, *l.Y); err != nil {
					return nil, err
				}
			}
			if l.Align != nil && !contains(alignValues, strings.ToLower(*l.Align)) {
				return nil, &toolError{msg: "align is one of " + strings.Join(alignValues, ", ")}
			}
			if _, ok := e.Element(l.Part); !ok {
				return nil, notFound("element", l.Part, names(e.Elements(), func(x editor.ElementInfo) string { return x.Name }))
			}
			specs = append(specs, editor.LabelSpec{Part: l.Part, Text: l.Text, X: l.X, Y: l.Y, Rotation: l.Rotation,
				Size: l.Size, Ratio: l.Ratio, Align: l.Align, Layer: l.Layer, Visible: l.Visible})
			if k := strings.ToUpper(l.Part); !seen[k] {
				seen[k] = true
				parts = append(parts, l.Part)
			}
		}
		if err := e.SetLabels(specs); err != nil {
			return nil, &toolError{msg: err.Error()}
		}
		s.adopt(e)
		d.ui.take()
		labels := e.Labels(parts, false, true, a.Clearance)
		return map[string]any{"labels": labels, "overlapping": overlapping(labels), "dirty": e.Dirty()}, nil
	})

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func overlapping(ls []editor.LabelInfo) int {
	n := 0
	for _, l := range ls {
		if len(l.Overlaps) > 0 {
			n++
		}
	}
	return n
}

type silkscreenArgs struct {
	Path         string   `json:"path"`
	Parts        []string `json:"parts"`
	Clearance    float64  `json:"clearance"`
	ProblemsOnly bool     `json:"problems_only"`
}

var silkscreenTool = def("silkscreen", "List labels and silkscreen overlaps",
	"Lists the labels of a board's parts (NAME, VALUE, other attribute texts) and the board's texts on "+
		"silkscreen layers, each with where it is, how it is drawn and its bounds: the box of its letters as the "+
		"manufacturing files draw them (vector font), in mm. Each visible label on a silkscreen layer (21, 22, "+
		"25 to 28) lists what that box overlaps on its side of the board: pads, smds and vias (exposed copper: "+
		"fabs clip the silkscreen there), holes, other parts' silkscreen outlines (outline), other labels and "+
		"texts, the board's edge (board_edge) and outside_board. printed says whether the default CAM job puts "+
		"the label in the silkscreen files (layers 21, 22, 25, 26). This is Beagle's check, not part of Eagle's "+
		"DRC. Changes nothing.",
	true,
	map[string]any{
		"path":          str("An open board."),
		"parts":         array("Only these parts' labels (default: every part and the board's texts).", str("part name")),
		"clearance":     number("Grow each label's box by this before testing, mm (default 0; 0.2 keeps text off pads with a margin)."),
		"problems_only": boolean("List only labels that overlap something (default false)."),
	}, []string{"path"},
	func(s *Server, a *silkscreenArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		e := d.ed
		if e.Kind != editor.Board {
			return nil, &toolError{msg: "silkscreen works in boards"}
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		if a.Clearance < 0 || a.Clearance > 10 {
			return nil, &toolError{msg: "clearance is between 0 and 10 mm"}
		}
		for _, p := range a.Parts {
			if _, ok := e.Element(p); !ok {
				return nil, notFound("element", p, names(e.Elements(), func(x editor.ElementInfo) string { return x.Name }))
			}
		}
		all := e.Labels(a.Parts, len(a.Parts) == 0, true, a.Clearance)
		out := all
		if a.ProblemsOnly {
			out = []editor.LabelInfo{}
			for _, l := range all {
				if len(l.Overlaps) > 0 {
					out = append(out, l)
				}
			}
		}
		if out == nil {
			out = []editor.LabelInfo{}
		}
		return map[string]any{"labels": out, "total": len(all), "overlapping": overlapping(all)}, nil
	})
