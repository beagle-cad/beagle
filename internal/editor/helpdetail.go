package editor

// The help's detail: how to read the syntax, and for the commands typed
// most, what their parameters mean, with examples. Beagle's own words.
// Every example runs in internal/mcp's TestHelpExamples (in the drawing
// its Where names), so the help cannot drift from what works.

// helpNotation explains the syntax lines.
const helpNotation = `Reading the syntax:
  *          a point: (x y), in the grid's unit or with units, (10mm 5mm),
             (100mil 50mil). A point after the command acts as a click
             there: it picks the object nearest to it (a wire, a pin, a
             part's origin, a text, a label) or places something.
  (>x y)     a right click (turns or changes the mode); (Sx y) shift,
             (Cx y) ctrl, (Ax y) alt; (Rx y) relative to the last point.
  ..         the item before may repeat.
  [ ]        optional; a | b: one of them.
  name       a part, element, pad, net or signal by name; quote names with
             unusual characters: 'R$1', '+5V'.
  orientation
             R0, R90, R180, R270; MR90 mirrored; on boards any angle (R45).
             ROTATE =R90 sets it, ROTATE R90 turns by it.
  ;          ends the command. Without it the command waits for more
             points.
Commands can be abbreviated (MOV for MOVE) and several go on one line,
separated by semicolons.`

// helpPage is a command's help beyond its syntax.
type helpPage struct {
	Text     string
	Examples []HelpExample
}

// HelpExample is an example of a command, the drawing kind it works in
// (sch, brd, lbr, or solo: a board without a schematic) and what it does.
type HelpExample struct {
	Cmd, Where, Note string
}

// HelpExamples lists every command's examples (for tests).
func HelpExamples() map[string][]HelpExample {
	out := map[string][]HelpExample{}
	for n, p := range helpPages {
		out[n] = p.Examples
	}
	return out
}

// The example drawings (internal/mcp's test fixture): a schematic with U1
// (a 555 at 50.8 50.8), R1 (at 20.32 76.2) and R2 (at 20.32 25.4), nets
// OUT, VCC and GND; its board with U1 at (30 40), R1 at (60 50), R2 at
// (60 30) in a 100 x 80 mm outline; an empty library; a board without a
// schematic. The library test.lbr has R, C, NE555N, LED3MM, HDR6P, INV2N
// and the packages DIL8, AX4, LED3, HDR6.
var helpPages = map[string]helpPage{
	"ADD": {Text: `Places a part. In a schematic, a device from a library: NAME@library as
the library browser shows it, an optional name for the part (otherwise
the next free one from the device's prefix), an orientation, and the
point for its first gate. In a board without a schematic, a package
(footprint) the same way. In a board made from a schematic, add parts in
the schematic; they appear on the board. In a device of a library, ADD
places a symbol as a gate: ADD symbol 'gate' (x y).`,
		Examples: []HelpExample{
			{"ADD 'R@test' 'R10' R90 (101.6mm 50.8mm);", "sch", "a resistor named R10, turned 90 degrees"},
			{"ADD 'DIL8@test' 'U5' (20mm 20mm);", "solo", "a package on a board without a schematic"},
		}},
	"ARC": {Text: `Draws an arc: its start point, a point across the circle (the diameter),
then the end (the arc's angle). CW or CCW sets the direction, the width
the line's width.`,
		Examples: []HelpExample{
			{"LAYER 21; ARC CCW 0.2mm (10mm 10mm) (20mm 10mm) (15mm 15mm);", "brd", "a half circle on the silkscreen"},
		}},
	"ATTRIBUTE": {Text: `Gives a part (or element) an attribute: a name and a value, such as a
part number. ATTRIBUTE part name DELETE removes it; ATTRIBUTE * name
'value' sets one for the whole drawing.`,
		Examples: []HelpExample{
			{"ATTRIBUTE 'R1' 'MPN' 'RC0805FR-0710KL';", "sch", "a manufacturer part number on R1"},
			{"ATTRIBUTE 'R1' 'MPN' DELETE;", "sch", "removes it again"},
		}},
	"AUTO": {Text: `Runs the autorouter on the board's unrouted connections (all, or the
signals named; ! before names routes all but them). AUTO SAVE and AUTO
LOAD write and read its settings (a .ctl file). Through the MCP server
use the autoroute tool instead: AUTO there would block until done.`,
		Examples: []HelpExample{
			{"AUTO SAVE 'router.ctl';", "brd", "writes the autorouter's settings to a file"},
		}},
	"CHANGE": {Text: `Sets a property: for objects drawn from now on, and for each object
clicked after it. CHANGE WIDTH 0.4mm sets the width of new lines; with a
point it also changes the line there. Properties include WIDTH, SIZE
(text height), RATIO, LAYER, FONT, DRILL, DIAMETER, SHAPE, STYLE, CLASS,
ISOLATE, POUR, RANK, ALIGN and the pins' DIRECTION, LENGTH, VISIBLE.`,
		Examples: []HelpExample{
			{"LAYER 1; WIRE 0.3mm (10mm 10mm) (20mm 10mm); CHANGE WIDTH 0.5mm (15mm 10mm);", "brd", "draws a line, then widens it"},
			{"CHANGE SIZE 1mm; CHANGE RATIO 10;", "lbr", "small texts from now on"},
		}},
	"CIRCLE": {Text: `Draws a circle: its centre, then a point on it. Width 0 fills it.`,
		Examples: []HelpExample{
			{"LAYER 21; CIRCLE 0.2mm (50mm 70mm) (52mm 70mm);", "brd", "a 2 mm radius circle on the silkscreen"},
		}},
	"CLASS": {Text: `Defines a net class (number 0 to 7): name, track width, clearance and
via drill. New nets get the current class; CHANGE CLASS n with a point
on a net puts that net in the class. Class 0 is the default.`,
		Examples: []HelpExample{
			{"CLASS 1 'power' 0.5mm 0.3mm 0.4mm;", "sch", "class 1: 0.5 mm tracks, 0.3 mm clearance"},
		}},
	"CONNECT": {Text: `In a device of a library: joins each gate's pin to its pads, as
gate.pin pad pairs. One pin may go to several pads: 'G$1.GND' '1 5'.`,
		Examples: []HelpExample{
			{"EDIT S.sym; PIN 'A' pas short R0 (-7.62mm 0); PIN 'B' pas short R180 (7.62mm 0); EDIT S.pac; SMD 1mm 1mm '1' (-1mm 0); SMD 1mm 1mm '2' (1mm 0); EDIT S.dev; ADD S 'G$1' (0 0); PACKAGE S ''; CONNECT G$1.A 1 G$1.B 2;", "lbr", "a two-pin device"},
		}},
	"COPY": {Text: `Copies an object: click it, then where the copy goes. Copies of parts
get new names.`,
		Examples: []HelpExample{
			{"COPY (20.32mm 76.2mm) (101.6mm 76.2mm);", "sch", "copies R1"},
		}},
	"DELETE": {Text: `Deletes the object at a point, or parts and elements by name. In a
schematic, deleting a part also removes it from the board. DELETE
SIGNALS deletes all of a board's signals (no schematic). A right click,
(>x y), deletes the group.`,
		Examples: []HelpExample{
			{"DELETE 'R2';", "sch", "removes R2 from schematic and board"},
			{"LAYER 21; WIRE 0.2mm (5mm 5mm) (15mm 5mm); DELETE (10mm 5mm);", "brd", "draws a line and deletes it"},
		}},
	"DESCRIPTION": {Text: `Sets the description of the drawing, or in a library of the package,
symbol or device being edited (what the library search finds).`,
		Examples: []HelpExample{
			{"EDIT X.pac; DESCRIPTION 'A test footprint';", "lbr", "describes package X"},
		}},
	"DISPLAY": {Text: `Shows and hides layers, by number or name: DISPLAY NONE 1 16 shows
only those; -21 hides one; ALL shows all. The choice is saved with the
drawing.`,
		Examples: []HelpExample{
			{"DISPLAY NONE 1 16 17 18 20;", "brd", "copper, pads and vias and the outline only"},
			{"DISPLAY ALL;", "brd", "everything again"},
		}},
	"DRC": {Text: `Checks the board against its design rules. DRC LOAD file.dru replaces
the rules with a file's; DRC MERGE file.dru changes only the parameters
the file names; DRC SAVE file.dru writes them.`,
		Examples: []HelpExample{
			{"DRC SAVE 'rules.dru';", "brd", "writes the board's design rules"},
		}},
	"EDIT": {Text: `In a library, opens the package (name.pac), symbol (name.sym) or device
(name.dev) to edit, making it when new. In a schematic, EDIT .s2 goes to
sheet 2 (making it when new). Opening other drawings is the MCP server's
open tool.`,
		Examples: []HelpExample{
			{"EDIT DIODE.sym;", "lbr", "makes or opens symbol DIODE"},
			{"EDIT .s2;", "sch", "goes to sheet 2"},
		}},
	"ERC": {Text: `Checks the schematic's electrical rules: unconnected pins, outputs
joined together, power pins without supply, and the board's agreement
with the schematic.`,
		Examples: []HelpExample{{"ERC;", "sch", "checks"}}},
	"EXPORT": {Text: `Writes a file about the drawing: NETLIST, PARTLIST, PINLIST, NETSCRIPT
(a schematic's nets as a script), IMAGE (a picture: EXPORT IMAGE
'file.png' MONOCHROME 300), SCRIPT and DIRECTORY (libraries).`,
		Examples: []HelpExample{
			{"EXPORT PARTLIST 'parts.txt';", "sch", "the part list"},
			{"EXPORT IMAGE 'board.png' 300;", "brd", "a 300 dpi picture"},
		}},
	"FRAME": {Text: `Draws a drawing frame with numbered columns and rows: their counts, then
two corners.`,
		Examples: []HelpExample{
			{"LAYER 94; FRAME 6 4 (0 0) (279.4mm 215.9mm);", "sch", "a frame 6 columns by 4 rows"},
		}},
	"GRID": {Text: `Sets the grid: its unit (MM, MIL, INCH, MIC) and step. Points typed in
commands are in this unit unless they carry units. GRID LAST goes back to
the grid before.`,
		Examples: []HelpExample{
			{"GRID MM 0.5;", "brd", "half-millimetre grid"},
			{"GRID INCH 0.1;", "sch", "the usual schematic grid"},
		}},
	"GROUP": {Text: `Selects objects as a group, by a rectangle (two corners), a polygon
(more points) or ALL. MOVE, COPY, ROTATE, DELETE and CUT act on the group
with a right click, (>x y).`,
		Examples: []HelpExample{
			{"GROUP ALL; MOVE (>0 0) (5mm 0);", "brd", "moves everything 5 mm right"},
			{"GROUP (0 0) (30mm 30mm); DELETE (>10mm 10mm);", "sch", "deletes what lies in the corner"},
		}},
	"HOLE": {Text: `Places mounting holes (no copper): the drill, then each hole's centre.`,
		Examples: []HelpExample{
			{"HOLE 3.2mm (4mm 4mm) (96mm 4mm) (96mm 76mm) (4mm 76mm);", "brd", "a hole in each corner"},
		}},
	"INFO": {Text: `Shows an object's properties: by name or at a point.`,
		Examples: []HelpExample{{"INFO 'U1';", "brd", "U1's properties"}}},
	"INVOKE": {Text: `Places a gate of a part that is not placed yet (the other gates of a
multi-gate chip, a chip's power gate): part, gate, orientation, point.`,
		Examples: []HelpExample{
			{"ADD 'INV2N@test' 'IC5' (101.6mm 101.6mm); INVOKE 'IC5' 'B' (127mm 101.6mm); INVOKE 'IC5' 'P' (152.4mm 101.6mm);", "sch", "a two-inverter chip with both gates and its power gate"},
		}},
	"JUNCTION": {Text: `Places the dot that joins net wires crossing at a point.`,
		Examples: []HelpExample{
			{"NET 'X' (101.6mm 0) (127mm 0); NET 'X' (114.3mm 0) (114.3mm 12.7mm); JUNCTION (114.3mm 0);", "sch", "a T-junction"},
		}},
	"LABEL": {Text: `Shows a net's name: click a net wire, then where the label goes.`,
		Examples: []HelpExample{
			{"NET 'DATA' (101.6mm 25.4mm) (127mm 25.4mm); LABEL (127mm 25.4mm) (127mm 25.4mm);", "sch", "a net with its name at its end"},
		}},
	"LAYER": {Text: `Chooses the layer that lines, texts, polygons and so on are drawn on:
by number or name. Boards: 1 top copper, 16 bottom, 20 outline, 21 and
22 silkscreen, 25 and 26 names, 27 and 28 values, 29 and 30 solder mask.
Schematics: 91 nets, 94 symbols, 95 names, 96 values, 97 info.`,
		Examples: []HelpExample{{"LAYER 21;", "brd", "top silkscreen"}, {"LAYER tPlace;", "brd", "the same by name"}}},
	"LINE": {Text: `Draws lines: a width, then points (each point after the first ends a
segment). In a board on copper layers, with a signal name first, the
line is a track of that signal. The bend style (SET WIRE_BEND) decides
how two points are joined.`,
		Examples: []HelpExample{
			{"LAYER 20; LINE 0 (0 0) (100mm 0) (100mm 80mm) (0 80mm) (0 0);", "solo", "a board outline"},
			{"LAYER 1; LINE 'OUT' 0.3mm (26.19mm 43.81mm) (40mm 43.81mm);", "brd", "a track of signal OUT"},
		}},
	"LOCK": {Text: `Locks elements in place (MOVE, ROTATE and the autorouter leave them):
by name or by clicking them. LOCK -name unlocks.`,
		Examples: []HelpExample{{"LOCK 'R1';", "brd", "locks R1"}, {"LOCK -R1;", "brd", "unlocks it"}}},
	"MIRROR": {Text: `Mirrors objects: on a board, an element goes to the other side
(bottom). By name or by clicking.`,
		Examples: []HelpExample{{"MIRROR 'R1';", "brd", "puts R1 on the bottom"}}},
	"MITER": {Text: `Rounds (positive radius) or cuts (negative) the corner where two lines
meet: the radius, then the corner.`,
		Examples: []HelpExample{
			{"LAYER 21; LINE 0.2mm (10mm 70mm) (20mm 70mm) (20mm 60mm); MITER 2mm (20mm 70mm);", "brd", "a rounded corner"},
		}},
	"MOVE": {Text: `Moves an object: by name (parts, elements), or by clicking it, then
where it goes. Net wires and tracks attached follow. A right click,
(>x y), moves the group. In a schematic, keep pins on the 2.54 mm grid.`,
		Examples: []HelpExample{
			{"MOVE 'R1' (60mm 60mm);", "brd", "puts R1's origin at 60, 60"},
			{"MOVE (20.32mm 76.2mm) (25.4mm 101.6mm);", "sch", "moves R1 by clicking its origin"},
		}},
	"NAME": {Text: `Renames: NAME old new for parts and elements, or NAME new with a point
on the object (a net wire renames its net segment).`,
		Examples: []HelpExample{{"NAME 'R1' 'RLOAD';", "sch", "renames R1 in schematic and board"}}},
	"NET": {Text: `Draws net wires in a schematic: an optional name, then points. A wire
that starts or ends on a pin connects it. Wires with the same name are
one net, even when not joined.`,
		Examples: []HelpExample{
			{"NET 'CLK' (35.56mm 55.88mm) (30.48mm 55.88mm);", "sch", "a short wire from U1's TRIG pin, net CLK"},
		}},
	"OPTIMIZE": {Text: `Joins a line's segments that lie on one straight line: all, by signal
name, or by clicking a line.`,
		Examples: []HelpExample{{"OPTIMIZE;", "brd", "tidies all tracks"}}},
	"PACKAGE": {Text: `In a device: adds a package (footprint) as a variant, PACKAGE name
'variant'. The variant's name is added to the device's in the library
browser ('' keeps the device's name).`,
		Examples: []HelpExample{
			{"EDIT P2.pac; PAD 1.6mm round '1' (-1.27mm 0); PAD 1.6mm round '2' (1.27mm 0); EDIT P2.sym; PIN '1' pas short R0 (-7.62mm 0); PIN '2' pas short R180 (7.62mm 0); EDIT P2.dev; ADD P2 'G$1' (0 0); PACKAGE P2 'TH'; CONNECT G$1.1 1 G$1.2 2;", "lbr", "device P2TH with a through-hole package"},
		}},
	"PAD": {Text: `In a package: places through-hole pads. Diameter, shape (round,
square, octagon, long, offset), orientation, name, point. The drill is
CHANGE DRILL's.`,
		Examples: []HelpExample{
			{"EDIT TH.pac; CHANGE DRILL 0.8mm; PAD 1.6mm square '1' (0 0); PAD 1.6mm round '2' (2.54mm 0);", "lbr", "two pads, pin 1 square"},
		}},
	"PASTE": {Text: `Places what CUT took (a group): at the point given.`,
		Examples: []HelpExample{
			{"GROUP (10mm 60mm) (40mm 90mm); CUT (>20.32mm 76.2mm); PASTE (101.6mm 101.6mm);", "sch", "copies the group around R1"},
		}},
	"PIN": {Text: `In a symbol: places pins. Name, direction (in, out, io, oc, pwr, pas,
hiz, sup), length (point, short, middle, long), orientation (from the
pin's end into the symbol: R0 has the symbol on the right), what it shows
(both, pin, pad, off), then the point. Keep pins on the 2.54 mm grid.`,
		Examples: []HelpExample{
			{"EDIT AMP.sym; PIN 'IN' in short R0 (-7.62mm 0); PIN 'OUT' out short R180 (7.62mm 0); PIN 'V+' pwr short R270 pad (0 5.08mm);", "lbr", "input, output and a power pin"},
		}},
	"POLYGON": {Text: `Draws a polygon: in a board on a copper layer with a signal name, a
copper pour (RATSNEST fills it, keeping its clearance to other signals);
otherwise a filled shape. Width of its outline, then the corners; it
closes on its first point.`,
		Examples: []HelpExample{
			{"LAYER 16; POLYGON 'GND' 0.4mm (1mm 1mm) (99mm 1mm) (99mm 79mm) (1mm 79mm) (1mm 1mm); RATSNEST;", "brd", "a ground pour on the bottom"},
		}},
	"PREFIX": {Text: `In a device: the letters its parts are named with (U, R, C, LED).`,
		Examples: []HelpExample{{"EDIT Q.dev; PREFIX 'Q';", "lbr", "parts named Q1, Q2 ..."}}},
	"RATSNEST": {Text: `Works out the board's airwires (the shortest unrouted connections) and
fills copper pours.`,
		Examples: []HelpExample{{"RATSNEST;", "brd", "airwires and pours up to date"}}},
	"RECT": {Text: `Draws a filled rectangle: two corners.`,
		Examples: []HelpExample{{"LAYER 41; RECT (10mm 10mm) (20mm 20mm);", "brd", "a keep-out on tRestrict"}}},
	"REDO": {Text: `Does again what UNDO took back.`,
		Examples: []HelpExample{{"VALUE 'R1' '2k'; UNDO; REDO;", "sch", "R1 is 2k again"}}},
	"REMOVE": {Text: `In a library: deletes a package, symbol or device no device uses (by
name with its extension). In a schematic, REMOVE .s2 deletes sheet 2.`,
		Examples: []HelpExample{{"EDIT JUNK.sym; LAYER 94; LINE 0.254 (0 0) (5mm 0); REMOVE JUNK.sym;", "lbr", "makes a symbol and deletes it"}}},
	"REPLACE": {Text: `Gives a part another device, or an element another package, keeping
its connections where the pins match: part name, then the new device.`,
		Examples: []HelpExample{{"REPLACE 'R1' 'C@test';", "sch", "R1 becomes a capacitor"}}},
	"RIPUP": {Text: `Turns tracks back into airwires: all (RIPUP;), of signals named, or at
a point. RIPUP @ also empties copper pours.`,
		Examples: []HelpExample{{"RIPUP;", "brd", "all tracks"}, {"RIPUP 'GND';", "brd", "only GND's"}}},
	"ROTATE": {Text: `Turns objects: by name or by clicking. =R90 sets the orientation, R90
turns by 90 degrees more; boards take any angle, MR mirrors.`,
		Examples: []HelpExample{
			{"ROTATE =R90 'U1';", "brd", "U1 at 90 degrees"},
			{"ROTATE R90 (20.32mm 76.2mm);", "sch", "turns R1 by 90 degrees"},
		}},
	"ROUTE": {Text: `Routes an airwire by hand: click the airwire, then the points of the
track, ending on the other pad. The width comes first (or CHANGE
WIDTH's).`,
		Examples: []HelpExample{{"ROUTE 0.3mm (26.19mm 43.81mm) (40mm 43.81mm);", "brd", "starts a track from U1's pad 8"}}},
	"SET": {Text: `Sets options: SET WIRE_BEND n (how lines bend: 0..4), SET CONFIRM YES
(answers questions yes), SET UNDO_LOG OFF, and many more.`,
		Examples: []HelpExample{{"SET WIRE_BEND 2;", "brd", "straight lines between points"}}},
	"SHOW": {Text: `Highlights objects by name (nets, parts) or at a point.`,
		Examples: []HelpExample{{"SHOW 'GND';", "brd", "highlights GND"}}},
	"SIGNAL": {Text: `On a board without a schematic: joins pads into a signal, as element
pad pairs. In a board made from a schematic, nets come from the
schematic.`,
		Examples: []HelpExample{{"ADD 'AX4@test' 'R7' (20mm 20mm); ADD 'AX4@test' 'R8' (20mm 30mm); SIGNAL 'N1' 'R7' '1' 'R8' '1';", "solo", "two resistors on signal N1"}}},
	"SMASH": {Text: `Frees a part's name and value texts so they can be moved on their own:
click the part (its origin). MOVE then moves a text by clicking it.`,
		Examples: []HelpExample{{"SMASH (20.32mm 76.2mm);", "sch", "R1's texts can move"}}},
	"SMD": {Text: `In a package: places surface-mount pads. Width and height, a negative
number for corner roundness (-100 round), orientation, name, point.`,
		Examples: []HelpExample{{"EDIT C0805.pac; SMD 1.0mm 1.3mm '1' (-0.95mm 0); SMD 1.0mm 1.3mm '2' (0.95mm 0);", "lbr", "an 0805 footprint"}}},
	"SPLIT": {Text: `Puts a bend into a line: click it where it should bend, then where the
bend goes.`,
		Examples: []HelpExample{{"LAYER 21; LINE 0.2mm (10mm 70mm) (30mm 70mm); SPLIT (20mm 70mm) (20mm 75mm);", "brd", "bends a line"}}},
	"TECHNOLOGY": {Text: `In a device: the technologies (LS, HC, HCT ...) whose names fill the *
in the device's name.`,
		Examples: []HelpExample{{"EDIT T.sym; PIN 'A' pas short R0 (-7.62mm 0); EDIT T.pac; SMD 1mm 1mm '1' (0 0); EDIT 74*00.dev; ADD T 'A' (0 0); PACKAGE T 'N'; CONNECT A.A 1; TECHNOLOGY LS HC;", "lbr", "74LS00N and 74HC00N"}}},
	"TEXT": {Text: `Places a text on the current layer: the text, an orientation, the
point. CHANGE SIZE and RATIO set its height and stroke.`,
		Examples: []HelpExample{{"LAYER 21; TEXT 'Rev B' R0 (5mm 75mm);", "brd", "silkscreen text"}}},
	"UNDO": {Text: `Takes back the last command (one at a time); REDO does it again. BOARD
starts the history afresh.`,
		Examples: []HelpExample{{"VALUE 'R1' '2k'; UNDO;", "sch", "R1 keeps its value"}}},
	"USE": {Text: `Chooses the libraries the library browser and ADD use: file names or
patterns; -name drops one, -* all.`,
		Examples: []HelpExample{{"USE 'test';", "sch", "uses test.lbr"}}},
	"VALUE": {Text: `Sets a part's value (10k, 100n, NE555): VALUE part value, or VALUE
value with a point on the part.`,
		Examples: []HelpExample{{"VALUE 'R1' '4k7';", "sch", "R1 is 4k7"}}},
	"VIA": {Text: `Places a via: an optional signal name, diameter, shape, then the
point.`,
		Examples: []HelpExample{{"VIA 'GND' (50mm 10mm);", "brd", "a GND via"}}},
	"WINDOW": {Text: `Zooms and pans: FIT shows everything, a factor zooms, two points show
an area.`,
		Examples: []HelpExample{{"WINDOW FIT;", "brd", "everything in view"}}},
	"WRITE": {Text: `Saves the drawing; with a name, under that name (the drawing takes it).`,
		Examples: []HelpExample{{"WRITE 'copy.brd';", "solo", "saves under a new name"}}},
}

func init() {
	// LINE and WIRE are the same command.
	helpPages["WIRE"] = helpPage{Text: helpPages["LINE"].Text + "\nWIRE is an older name of LINE.",
		Examples: []HelpExample{{"LAYER 21; WIRE 0.2mm (5mm 75mm) (25mm 75mm);", "brd", "a silkscreen line"}}}
}
