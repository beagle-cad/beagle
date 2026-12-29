package editor

// Eagle 9.6.1's status bar prompts (captured by
// tools/refharness/uisteps/tools.py and prompts.py): the first prompt
// of each command, by command; boardPrompts and schematicPrompts hold the
// ones that differ between the editors.
var firstPrompts = map[string]string{
	"INFO":        "Left-click to select object to get info for",
	"SHOW":        "Left-click to select object to show (or type object name)",
	"GROUP":       "Left-click & drag to define group (or left-click to start defining a group polygon)",
	"MOVE":        "Left-click to select object to move",
	"MIRROR":      "Left-click to select object to mirror",
	"ROTATE":      "Left-click to select object to rotate",
	"COPY":        "Left-click to select object to copy",
	"DELETE":      "Left-click to select object to delete",
	"ROUTE":       "Left-click to select signal object to route",
	"RIPUP":       "Left-click to select signal to ripup or click GO to ripup all signals",
	"FANOUT":      "Left-Click on device to fanout the device's pins.",
	"REROUTE":     "Left-click on device, wire, or pad to reroute connected wire paths on same layer",
	"NETBREAKOUT": "Left-click to select pins to breakout.",
	"VIA":         "Left-click to place via",
	"HOLE":        "Left-click to place hole",
	"POLYGON":     "Left-click to start polygon",
	"SIGNAL":      "Left-click on pad to start signal",
	"SPLIT":       "Left-click to select wire to split",
	"MITER":       "Left-click on a wire joint to miter (or in the middle of a wire to re-miter)",
	"MEANDER":     "Left-click to select wire to meander",
	"NAME":        "Left-click to select object to change name",
	"VALUE":       "Left-click to select object to change value",
	"SMASH":       "Left-click to select part to reposition attribute. (Ctrl+left-click to cycle position)",
	"REPOSITION":  "Left-click to select part to reposition attribute. (Ctrl+left-click to cycle position)",
	"PAINTROLLER": "Click source object to copy attributes, then click additional objects of the same type to apply them.",
	"PATTERN":     "Left-click to select object to pattern",
	"LOCK":        "Left-click to select part to lock. Hold shift to unlock.",
	"PINSWAP":     "Left-click to select first pin to swap",
	"OPTIMIZE":    "Left-click to select signal to optimize or click GO to optimize all",
	"LINE":        "Left-click to start line",
	"WIRE":        "Left-click to start line",
	"RECT":        "Left-click to start rectangle",
	"JUNCTION":    "Left-click to place junction",
	"LABEL":       "Left-click to select net or bus",
	"TEXT":        "Left-click to place text (or type in new text)",
	"ARC":         "Left-click to define arc's starting point",
	"CIRCLE":      "Left-click to define circle's center",
	"SPLINE":      "Left-click to define spline start point",
	"MARK":        "Left-click to set reference point or click GO to toggle",
	"DIMENSION":   "Left-click to start dimension",
	"BUS":         "Left-click to start bus wire",
	"SLICE":       "Left-click to start defining a slice line",
	"NET":         "Left-click to start net wire",
	"GATESWAP":    "Left-click to select first gate to swap",
	"INVOKE":      "Left-click to select part to invoke from",
	"FRAME":       "Left-click to start frame",
	"PORT":        "Left-click (or type name) to select module instance",
	"PAD":         "Left-click to place pad",
	"SMD":         "Left-click to place smd",
	"PIN":         "Left-click to place pin",
	"PASTE":       "Left-click to place objects",
}

// Prompts that differ between a board and a schematic.
var boardPrompts = map[string]string{
	"ATTRIBUTE": "Left-click to select element",
}

var schematicPrompts = map[string]string{
	"ATTRIBUTE": "Left-click to select part",
	"OPTIMIZE":  "Left-click to select net or bus segment to optimize or click GO to optimize all",
}

// firstPrompt is a command's first prompt in an editor ("" if not known).
func firstPrompt(name string, k DrawingKind) string {
	switch k {
	case Board:
		if s, ok := boardPrompts[name]; ok {
			return s
		}
	case Schematic:
		if s, ok := schematicPrompts[name]; ok {
			return s
		}
	}
	return firstPrompts[name]
}
