package editor

import "strings"

// HelpTopic is a page of Beagle's help window (Help > Documentation and
// Help > <editor>): Beagle's own text.
type HelpTopic struct {
	Title, Text string
}

// HelpTopics are the help window's pages before the commands.
var HelpTopics = []HelpTopic{
	{"Overview", `Beagle edits Eagle drawings: schematics (.sch), boards (.brd) and libraries (.lbr).

The Control Panel lists the libraries, design rules, ULPs, scripts, CAM jobs and projects of the directories set in Options > Directories. Double click a drawing to open it in an editor window of its own.

Every action is a command. Type commands in the command line of an editor window, or use the buttons, menus and the parameter toolbar, which type them for you. A command ends with a semicolon or when another one starts; Esc cancels it. Commands take their abbreviations (MOV for MOVE) and can be put together in scripts (.scr), run with SCRIPT.

The mouse: the left button picks and places, the right button turns or changes the mode of the active command, the middle button changes the layer (or pans with a drag), the wheel zooms.

HELP <command> in a command line shows a command's syntax, and F1 the help of the active command.`},
	{"Board Editor", `The board editor places the parts of a board and connects them with copper.

A board opened with its schematic is kept consistent with it (forward and back annotation): parts and nets are added, renamed and deleted in both, and the board's airwires show the connections still to be routed.

Arrange the parts with MOVE, ROTATE and MIRROR (MIRROR puts a part on the bottom side). Route with ROUTE, which follows an airwire, or WIRE; RIPUP turns a trace back into an airwire. VIA, POLYGON and RATSNEST make vias and copper areas, and RATSNEST computes the polygons' fill and the shortest airwires.

AUTO is the autorouter; DRC checks the board against the design rules and ERRORS lists what it found. Tools > CAM Processor writes the Gerber, drill and assembly files.

View > Flip Board shows the board from below.`},
	{"Schematic Editor", `The schematic editor draws the circuit: parts from libraries placed with ADD, connected with NET, grouped in BUSes and named with NAME and LABEL.

A schematic can have several sheets (Sheets in the View menu, or EDIT .s2). ERC checks it for electrical errors, and Board (or BOARD) makes the board from it, after which the two are kept consistent.

GATESWAP and PINSWAP exchange equivalent gates and pins; VALUE sets the parts' values; INVOKE adds the gates that ADD did not place.`},
	{"Library Editor", `A library holds packages (footprints), symbols and devices.

Open one with EDIT name.pac, name.sym or name.dev. A package is drawn with PAD, SMD and the drawing commands, a symbol with PIN. A device puts gates (symbols) together with ADD and assigns their pins to a package's pads with CONNECT; each package variant (PACKAGE) has its own assignments and technologies (TECHNOLOGY).

PADARRAY, SMDARRAY and PINARRAY place rows of contacts. Library > Update in a drawing brings its parts up to date with their libraries.`},
}

// HelpPages are the help window's pages: the topics, then each command's
// HELP text.
func HelpPages() []HelpTopic {
	pages := append([]HelpTopic(nil), HelpTopics...)
	for _, n := range CommandNames() {
		if _, ok := unsupported[n]; ok {
			continue
		}
		pages = append(pages, HelpTopic{n, strings.TrimSpace(Help(n))})
	}
	return pages
}
