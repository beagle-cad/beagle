package editor

import (
	"fmt"
	"strings"

	"beagle/internal/command"
)

func init() {
	register("HELP", func(e *Editor) Command { return &helpCmd{} })
}

// helpText describes each command in a line (Beagle's own words); the
// syntax comes from helpSyntax.
var helpText = map[string]string{
	"ADD":           "Places a device, package or symbol from a library.",
	"ALIGN":         "Lines up the selected objects of a board.",
	"ARC":           "Draws an arc from a start point, a diameter point and an end angle.",
	"ASSIGN":        "Binds keys to commands, or lists the bindings.",
	"ATTRIBUTE":     "Adds, changes or deletes attributes of parts, elements and the drawing.",
	"AUTO":          "Runs the autorouter, or loads and saves its settings.",
	"BOARD":         "Creates the board of a schematic.",
	"BREAKOUTBUS":   "Draws labeled nets for members of a bus.",
	"BREAKOUTSEL":   "Breaks out nets chosen from a bus.",
	"BREAKOUTSNG":   "Breaks out a single net from a bus.",
	"BUSFROMSEL":    "Makes a bus from the selected nets.",
	"NETBREAKOUT":   "Breaks out nets from pins.",
	"REROUTE":       "Reroutes a device's or signal's tracks on the same layer.",
	"BUS":           "Draws busses in a schematic.",
	"CHANGE":        "Sets a property for new objects and changes it on objects clicked.",
	"CIRCLE":        "Draws circles (width 0 fills them).",
	"CLASS":         "Selects or defines net classes.",
	"CLOSE":         "Closes the editor window.",
	"CONNECT":       "Connects a device's pins with the pads of its package.",
	"COPY":          "Copies objects, or library objects between libraries.",
	"CUT":           "Puts the group into the paste buffer.",
	"DELETE":        "Deletes objects, the group, or (with SIGNALS) all signals.",
	"DESCRIPTION":   "Edits the description of a drawing or library object.",
	"DIMENSION":     "Draws dimension lines.",
	"DISPLAY":       "Shows and hides layers.",
	"DRC":           "Checks a board against the design rules.",
	"EDIT":          "Loads a drawing, sheet or library object.",
	"EDITGROUP":     "Adds objects to persistent groups or removes them.",
	"ERC":           "Checks a schematic electrically and against its board.",
	"ERRORS":        "Shows the results of DRC or ERC.",
	"EXPORT":        "Writes netlists, part and pin lists, net scripts, library scripts and images.",
	"EXPORTSTEP":    "Writes the board as a STEP model (made by Beagle; Eagle has a cloud service make it).",
	"FANOUT":        "Routes short tracks with vias out of SMD and BGA pads.",
	"FILTER":        "Runs a filter of the design manager.",
	"FRAME":         "Draws a drawing frame.",
	"GATESWAP":      "Swaps equivalent gates.",
	"GRID":          "Sets the grid.",
	"GROUP":         "Selects objects for group operations.",
	"HELP":          "Shows the syntax of a command.",
	"HOLE":          "Places drill holes.",
	"INFO":          "Shows the properties of an object.",
	"INVOKE":        "Places gates of a part that aren't placed yet.",
	"JUNCTION":      "Places net junctions.",
	"LABEL":         "Places net and bus labels.",
	"LAYER":         "Selects the layer or defines layers.",
	"LINE":          "Draws lines (tracks in boards).",
	"LOCK":          "Locks or unlocks parts and elements in place.",
	"MARK":          "Sets the mark for relative coordinates.",
	"MEANDER":       "Lengthens tracks to a target length.",
	"MENU":          "Defines the text command menu.",
	"MIRROR":        "Mirrors objects.",
	"MITER":         "Rounds or cuts the corners where lines meet.",
	"MODULE":        "Creates modules and places module instances.",
	"MOVE":          "Moves objects.",
	"NAME":          "Names objects.",
	"NET":           "Draws nets in a schematic.",
	"NEWGROUP":      "Makes a persistent group of the selected objects.",
	"OPEN":          "Opens a library.",
	"OPTIMIZE":      "Joins lines that continue each other.",
	"PACKAGE":       "Defines the package variants of a device.",
	"PAD":           "Places through-hole pads.",
	"PADARRAY":      "Places rows of pads.",
	"PAINTROLLER":   "Copies properties of an object to other objects.",
	"PASTE":         "Pastes the paste buffer or a drawing.",
	"PATTERN":       "Copies objects in rows or around a circle.",
	"PIN":           "Places symbol pins.",
	"PINARRAY":      "Places rows of pins.",
	"PINBREAKOUT":   "Draws nets out of all pins of a part.",
	"PINSWAP":       "Swaps equivalent pins or pads.",
	"PINTOBUS":      "Connects a part's pins to busses with labeled nets.",
	"POLYGON":       "Draws polygons.",
	"POLYGONIZE":    "Turns closed lines into a polygon, or a polygon into lines.",
	"PORT":          "Adds ports to modules.",
	"PREFIX":        "Sets a device's name prefix.",
	"PRINT":         "Prints the drawing to a PDF file.",
	"QROUTEAIRWIRE": "Routes an airwire right away.",
	"QROUTEMULTI":   "Routes the airwires of several signals right away.",
	"QROUTESIGNAL":  "Routes all airwires of a signal right away.",
	"QROUTESMOOTH":  "Removes bends from a routed track.",
	"QUIT":          "Ends the program.",
	"RATSNEST":      "Computes airwires and pours polygons.",
	"RECT":          "Draws rectangles.",
	"REDO":          "Redoes what UNDO undid.",
	"REMOVE":        "Removes files, sheets or library objects.",
	"RENAME":        "Renames library objects.",
	"REPLACE":       "Replaces parts with other devices or packages.",
	"REPOSITION":    "Puts smashed texts back in their default places.",
	"RIPUP":         "Turns tracks into airwires and polygons into outlines.",
	"ROTATE":        "Rotates objects.",
	"ROUTE":         "Routes airwires into tracks.",
	"ROUTEDIFF":     "Routes the two signals of a differential pair together.",
	"ROUTEMULTI":    "Routes several airwires at once.",
	"RUN":           "Runs a User Language program (RUN name [arguments]).",
	"SCRIPT":        "Runs a script file.",
	"SET":           "Sets options of the editor.",
	"SHOW":          "Highlights objects.",
	"SIGNAL":        "Defines signals in a board.",
	"SLICE":         "Cuts lines in two.",
	"SMASH":         "Makes the name and value texts of parts movable.",
	"SMD":           "Places SMD pads.",
	"SMDARRAY":      "Places rows of SMD pads.",
	"SPLINE":        "Draws splines on the dimension layer.",
	"SPLIT":         "Bends lines into two segments.",
	"TECHNOLOGY":    "Defines the technologies of a device.",
	"TEXT":          "Places texts.",
	"UNDO":          "Undoes the last command.",
	"UNGROUP":       "Removes objects from persistent groups.",
	"UPDATE":        "Updates library objects from their libraries.",
	"USE":           "Marks libraries for use with ADD.",
	"VALUE":         "Sets the values of parts.",
	"VARIANT":       "Manages assembly variants.",
	"VIA":           "Places vias.",
	"WINDOW":        "Zooms and pans the view.",
	"WIRE":          "Draws lines (an older name of LINE).",
	"WRITE":         "Saves the drawing.",
}

// --- HELP ---------------------------------------------------------------------

type helpCmd struct{ topic string }

func (c *helpCmd) Param(e *Editor, t command.Token) (bool, error) {
	if t.Kind == command.Coord || c.topic != "" {
		return false, nil
	}
	c.topic = t.Text
	return true, nil
}

func (c *helpCmd) Click(e *Editor, cl Click) error { return nil }

// HelpShower is a UI with a help window (Eagle's HELP and F1 open its help
// browser): ShowHelp shows a command's page, or the general one for "".
type HelpShower interface {
	ShowHelp(command string)
}

func (c *helpCmd) End(e *Editor) error {
	topic := c.topic
	c.topic = ""
	if h, ok := e.UI.(HelpShower); ok {
		name := ""
		if topic != "" {
			n, err := command.Match(topic, CommandNames())
			if err != nil {
				return fmt.Errorf("HELP: %v", err)
			}
			name = n
		}
		h.ShowHelp(name)
		return nil
	}
	e.UI.Info(Help(topic))
	return nil
}

// Help returns the help for a command (abbreviations allowed), or the list
// of commands when topic is empty.
func Help(topic string) string {
	names := CommandNames()
	if topic == "" {
		var b strings.Builder
		b.WriteString("Commands (HELP command for its syntax, what its parameters mean and examples):\n\n")
		for _, n := range names {
			if _, ok := unsupported[n]; ok {
				continue
			}
			fmt.Fprintf(&b, "%-14s %s\n", n, helpText[n])
		}
		b.WriteString("\n" + helpNotation + "\n")
		return b.String()
	}
	name, err := command.Match(topic, names)
	if err != nil {
		return fmt.Sprintf("HELP: %v", err)
	}
	var b strings.Builder
	b.WriteString(name + "\n\n")
	if what, ok := unsupported[name]; ok {
		fmt.Fprintf(&b, "%s isn't supported by Beagle.\n", what)
		return b.String()
	}
	if t := helpText[name]; t != "" {
		b.WriteString(t + "\n\n")
	}
	syn := helpSyntax[name]
	if len(syn) == 0 {
		syn = []string{name}
	}
	for _, s := range syn {
		b.WriteString("    " + s + "\n")
	}
	if p, ok := helpPages[name]; ok {
		b.WriteString("\n" + p.Text + "\n")
		if len(p.Examples) > 0 {
			b.WriteString("\nExamples:\n")
			for _, x := range p.Examples {
				fmt.Fprintf(&b, "    %s\n        %s.\n", x.Cmd, x.Note)
			}
		}
	}
	b.WriteString("\n" + helpNotation + "\n")
	return b.String()
}

// Describe returns a command's one-line description (for user guidance).
func Describe(name string) string { return helpText[name] }
