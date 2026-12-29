package mcp

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"beagle/internal/editor"
	"beagle/internal/geom"
)

// --- describe -------------------------------------------------------------------

type describeArgs struct {
	Path   string `json:"path"`
	What   string `json:"what"`
	Name   string `json:"name"`
	Filter string `json:"filter"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

var describeTool = def("describe", "Describe a drawing",
	"Reads what is in an open drawing; changes nothing. what: summary (default), parts (a schematic's parts or a "+
		"board's elements), part (one, with its pins or pads, their positions and nets; needs name), nets (a "+
		"schematic's nets or a board's signals), net (one; needs name), layers, library (a .lbr's packages, "+
		"symbols and device sets). Lists are paged with offset and limit and can be filtered by a name pattern "+
		"(* and ?). Positions are in mm, angles in degrees.",
	true,
	map[string]any{
		"path":   str("An open drawing."),
		"what":   enum("What to describe (default summary).", "summary", "parts", "part", "nets", "net", "layers", "library"),
		"name":   str("The part, element, net or signal for what: part or net."),
		"filter": str("Only names matching this pattern (* and ?, case-insensitive)."),
		"offset": integer("Skip this many list items (default 0)."),
		"limit":  integer("At most this many list items (default 200, at most 1000)."),
	}, []string{"path"},
	func(s *Server, a *describeArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		e := d.ed
		board := e.Kind == editor.Board
		if e.Kind == editor.Library {
			switch a.What {
			case "parts", "part", "nets", "net":
				return nil, &toolError{msg: "a library has no parts or nets", hint: "use what: library for its packages, symbols and devices; describe_device for one device"}
			}
		}
		switch a.What {
		case "", "summary":
			return e.Summary(), nil
		case "layers":
			return page(e.LayerList(), a, func(l editor.LayerInfo) string { return l.Name })
		case "library":
			if e.Kind != editor.Library {
				return nil, &toolError{msg: "what: library needs a .lbr"}
			}
			return page(e.LibraryContents(), a, func(l editor.LibEntry) string { return l.Name })
		case "parts":
			if board {
				return page(e.Elements(), a, func(x editor.ElementInfo) string { return x.Name })
			}
			if e.Kind != editor.Schematic {
				return nil, &toolError{msg: "parts: only in a schematic or board"}
			}
			return page(e.Parts(), a, func(x editor.PartInfo) string { return x.Name })
		case "nets":
			if board {
				return page(e.Signals(), a, func(x editor.SignalInfo) string { return x.Name })
			}
			if e.Kind != editor.Schematic {
				return nil, &toolError{msg: "nets: only in a schematic or board"}
			}
			return page(e.Nets(), a, func(x editor.NetInfo) string { return x.Name })
		case "part":
			if a.Name == "" {
				return nil, &toolError{msg: "what: part needs name"}
			}
			if board {
				if x, ok := e.Element(a.Name); ok {
					return x, nil
				}
				return nil, notFound("element", a.Name, names(e.Elements(), func(x editor.ElementInfo) string { return x.Name }))
			}
			if x, ok := e.Part(a.Name); ok {
				return x, nil
			}
			return nil, notFound("part", a.Name, names(e.Parts(), func(x editor.PartInfo) string { return x.Name }))
		case "net":
			if a.Name == "" {
				return nil, &toolError{msg: "what: net needs name"}
			}
			if board {
				if x, ok := e.Signal(a.Name); ok {
					return x, nil
				}
				return nil, notFound("signal", a.Name, names(e.Signals(), func(x editor.SignalInfo) string { return x.Name }))
			}
			if x, ok := e.Net(a.Name); ok {
				return x, nil
			}
			return nil, notFound("net", a.Name, names(e.Nets(), func(x editor.NetInfo) string { return x.Name }))
		}
		return nil, &toolError{msg: "unknown what: " + a.What}
	})

func notFound(kind, name string, all []string) error {
	return &toolError{msg: kind + " not found: " + name, hint: nearest(name, all)}
}

func names[T any](xs []T, name func(T) string) []string {
	var out []string
	for _, x := range xs {
		out = append(out, name(x))
	}
	return out
}

// page filters and pages a list.
func page[T any](xs []T, a *describeArgs, name func(T) string) (any, error) {
	if a.Filter != "" {
		var keep []T
		for _, x := range xs {
			if ok, _ := filepath.Match(strings.ToLower(a.Filter), strings.ToLower(name(x))); ok {
				keep = append(keep, x)
			}
		}
		xs = keep
	}
	limit := a.Limit
	if limit <= 0 {
		limit = 200
	}
	limit = min(limit, 1000)
	off := max(a.Offset, 0)
	total := len(xs)
	if off > total {
		off = total
	}
	end := min(off+limit, total)
	items := xs[off:end]
	if items == nil {
		items = []T{}
	}
	return map[string]any{"total": total, "offset": off, "items": items}, nil
}

// --- help -----------------------------------------------------------------------

type helpArgs struct {
	Command string `json:"command"`
}

var helpTool = def("help", "Command help",
	"Beagle's help for an Eagle command, as used in run: its syntax, what its parameters mean, examples that "+
		"work, and how to read the syntax (points, clicks, names, orientations). Without a command: the list of "+
		"commands.",
	true,
	map[string]any{"command": str("A command name (abbreviations allowed), e.g. NET, ADD, ROUTE.")}, nil,
	func(s *Server, a *helpArgs) (any, error) {
		h := editor.Help(a.Command)
		if strings.HasPrefix(h, "HELP: unknown") {
			return nil, &toolError{msg: h, hint: "help without a command lists them"}
		}
		return map[string]any{"help": h}, nil
	})

// --- render ---------------------------------------------------------------------

type renderArgs struct {
	Path      string    `json:"path"`
	Sheet     int       `json:"sheet"`
	Area      []float64 `json:"area"`
	MaxPixels int       `json:"max_pixels"`
	File      string    `json:"file"`
	Layers    any       `json:"layers"`
}

// layerSets are render's named layer choices.
var layerSets = map[string][]int{
	"top":    {1, 17, 18, 19, 20, 21, 23, 25, 27, 29, 31, 39, 41, 45, 51},
	"bottom": {16, 17, 18, 19, 20, 22, 24, 26, 28, 30, 32, 40, 42, 45, 52},
	"copper": {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20},
	"silk":   {20, 21, 22, 25, 26, 27, 28},
}

// renderLayers reads render's layers: nil (the drawing's own), a name of
// layerSets, or a list of numbers.
func renderLayers(v any) ([]int, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		if l, ok := layerSets[strings.ToLower(x)]; ok {
			return l, nil
		}
	case []any:
		var out []int
		for _, n := range x {
			f, ok := n.(float64)
			if !ok || f != math.Trunc(f) || f < 1 || f > 255 {
				return nil, &toolError{msg: "layers: numbers 1 to 255"}
			}
			out = append(out, int(f))
		}
		return out, nil
	}
	return nil, &toolError{msg: "layers is top, bottom, copper, silk, or a list of layer numbers"}
}

var renderTool = def("render", "Render a drawing",
	"An image of a schematic sheet, a board or the library object being edited, as EXPORT IMAGE draws it: the "+
		"visible layers in their colors, or the layers given in layers (top, bottom, copper, silk, or numbers; the "+
		"drawing is not changed). Returns a PNG.",
	true,
	map[string]any{
		"path":       str("An open drawing."),
		"sheet":      integer("Schematic sheet, 1-based (default the current one); switches to it."),
		"area":       array("The part shown, [x1, y1, x2, y2] in mm (default everything).", number("mm")),
		"max_pixels": integer("Length of the image's longer side in pixels (default 1400, at most 2400)."),
		"file":       str("Also write the PNG to this file."),
		"layers": map[string]any{"description": "Layers to show instead of the drawing's visible ones (the drawing is not changed): " +
			"top, bottom, copper, silk, or a list of layer numbers (e.g. [1, 16, 20]).",
			"anyOf": []any{map[string]any{"type": "string", "enum": []string{"top", "bottom", "copper", "silk"}},
				map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}}},
	}, []string{"path"},
	func(s *Server, a *renderArgs) (any, error) {
		d, err := s.docFor(a.Path)
		if err != nil {
			return nil, err
		}
		if err := s.busy(d); err != nil {
			return nil, err
		}
		e := d.ed
		if a.Sheet > 0 && e.Kind == editor.Schematic && a.Sheet != e.Sheet+1 {
			if _, err := s.exec(d, fmt.Sprintf("EDIT .s%d;", a.Sheet)); err != nil {
				return nil, err
			}
		}
		if err := checkCoords(a.Area...); err != nil {
			return nil, err
		}
		var area geom.Rect
		switch len(a.Area) {
		case 0:
			area = e.DrawnBounds()
			if area.Empty() {
				hint := ""
				if e.Kind == editor.Library {
					hint = "choose the package, symbol or device to show first: run EDIT name.pac; (or .sym, .dev)"
				}
				return nil, &toolError{msg: "nothing is drawn", hint: hint}
			}
		case 4:
			area = geom.Rect{Min: geom.Pt{X: math.Min(a.Area[0], a.Area[2]), Y: math.Min(a.Area[1], a.Area[3])},
				Max: geom.Pt{X: math.Max(a.Area[0], a.Area[2]), Y: math.Max(a.Area[1], a.Area[3])}}
		default:
			return nil, &toolError{msg: "area needs four numbers: x1, y1, x2, y2"}
		}
		side := math.Max(area.Max.X-area.Min.X, area.Max.Y-area.Min.Y)
		if side <= 0 {
			return nil, &toolError{msg: "the area is empty"}
		}
		px := a.MaxPixels
		if px <= 0 {
			px = 1400
		}
		px = min(max(px, 16), 2400)
		dpi := float64(px) / (side / 25.4)
		dpi = math.Min(math.Max(dpi, 10), 2400)
		layers, err := renderLayers(a.Layers)
		if err != nil {
			return nil, err
		}
		img := e.RenderLayers(area, dpi, layers)
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			return nil, err
		}
		meta := map[string]any{"width": img.Bounds().Dx(), "height": img.Bounds().Dy(), "dpi": math.Round(dpi*100) / 100,
			"area": []float64{area.Min.X, area.Min.Y, area.Max.X, area.Max.Y}}
		if a.File != "" {
			f, err := s.resolve(a.File)
			if err != nil {
				return nil, err
			}
			if err := os.WriteFile(f, b.Bytes(), 0o644); err != nil {
				return nil, err
			}
			meta["file"] = f
		}
		return imageResult{meta: meta, png: b.Bytes()}, nil
	})
