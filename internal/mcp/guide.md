# Beagle: building boards through MCP

Beagle edits Eagle 9 drawings: schematics (.sch), boards (.brd) and
libraries (.lbr). This guide is for an agent using its MCP tools. Call
`guide` with a topic for one section; the topics are the section names
below (overview, coordinates, schematic, board, routing, manufacturing,
libraries, run, errors).

## overview

A design is a schematic and a board with the same name (`x.sch` and
`x.brd`). While both are open they are linked: every change in the
schematic (parts, values, names, nets) appears on the board at once, as
in Eagle. Parts and nets are made in the schematic; the board only
places and routes them.

The usual job, in order:

1. `search_library` to find each part, with one or two words: a part
   number ("NE555", "7805", "74HC14") or Eagle's naming (see
   schematic). Each hit's `add` is the name to give `add_part`.
   `describe_device` shows a device's gates, pins with their pads, and
   its package's size.
2. `open` a new `.sch` with `create: true`.
3. `add_part` for each part; place multi-gate parts' other gates with
   `gates`.
4. `connect` for each net: the pins by name (or by package pad).
5. `check` (ERC). Errors must go; warnings about unconnected pins you
   left unused on purpose are fine.
6. `save`. A linked schematic and board are always saved together.
7. `create_board`. The elements wait beside a 100 x 80 mm outline.
8. `set_outline` to the board's real size, `design_rules` for the
   manufacturer's limits, `net_class` for wide power tracks.
9. `place` every element inside the outline.
10. `autoroute`, called again until `running` is false.
11. `check` (DRC): `errors` 0 and `airwires` 0.
12. Ground pour, mounting holes, silkscreen text: see `run` recipes.
    Then tidy the part labels: `silkscreen` lists what each overlaps,
    `labels` moves them (topic silkscreen).
13. `save`, then `cam` for the Gerbers, drills and bill of material. It
    reads the files back and checks them against the board.

`render` shows a sheet or the board as a PNG: look at it after placing
parts and after routing. `layers: "top"` or `"bottom"` shows one side.
`drawings` lists what is open and what is unsaved.

Fixing mistakes: `run "UNDO;"` takes back the last command; `disconnect`
takes pins off their nets; `rename_net` renames a net; `run "DELETE
'R5';"` removes a part; `place` and `run "MOVE ..."` move things again.
To work on an existing design, `open` its `.sch` (the board opens with
it) and `describe` it before changing anything. Nothing is written to disk until `save`.

## coordinates

- Every tool argument and result is in millimetres and degrees. The only
  exception is command text in `run`, which uses the drawing's grid unit
  (`unit` in `describe`'s summary: often `in` for schematics). Write units
  in run text to be safe: `(10mm 5mm)`, `0.4mm`.
- y grows upwards. Rotation is counterclockwise: 0, 90, 180, 270 in
  schematics; any angle on boards.
- Schematic: put parts on the 2.54 mm (0.1 inch) grid, so that pins line
  up. Leave room: pins of different parts must not touch (touching pins
  are connected), and each pin needs 2.54 mm of free space outward for
  the stub `connect` draws, plus room for its label. About 10 mm between
  neighbouring symbols is comfortable. `add_part` returns each pin's
  position.
- Board: an element's x, y is its package's origin (usually its centre).
  `side: "bottom"` mirrors it to the bottom. The outline's extent is in
  the board summary (`outline`). Keep elements a few mm from the edge and
  from each other.

## schematic

- Finding parts: the libraries' descriptions are short ("RESISTOR",
  "CAPACITOR, American symbol"), so search for one or two words. Eagle's
  names: `R-US_` / `R-EU_` resistors, `C-US` / `C-EU` capacitors, `CPOL`
  electrolytics, `LED3MM`, `PINHD-1X2` pin headers, `DCJ` jacks, `W237`
  screw terminals, `78xx` regulators. Add a package to narrow it: `R-US
  0805`, `0207/10` (through-hole resistor), `TO220`. When nothing matches
  every word, the hits that match most come back with `partial: true`.
  A device with `value: "on"` (resistors, capacitors) wants a value:
  give `value` in `add_part`.
  Beagle's own libraries (`beagle-passives`, `beagle-semiconductors`,
  `beagle-ic`, `beagle-connectors`, `beagle-supply`, `beagle-frames`)
  are there when the user has no Eagle libraries, with plain names: `R`,
  `C`, `CPOL`, `L`, `D`, `LED`, `NPN`, `NMOS`, `VREG`, `74*00`,
  `OPAMP-DUAL`, `TIMER-555`, `IC14` (any 14-pin part), `PINHDR-1X04`,
  `TERM-2`, `DC-JACK`, `GND`, `+5V`. Their devices are named by package:
  `R-0805`, `R-AX10.16` (through-hole), `C-R5.08`, `LED-5MM`, `IC14-DIP`,
  `TIMER-555-SOIC`, `TERM-2-5.08`, `74HC00N`.
- Connector pins have plain numbers; `describe_device` says which pads
  they are, not what they do. When it matters (a DC jack's centre pin),
  `render` the library's symbol (`open` the .lbr, `run "EDIT name.sym;"`,
  `render`) or choose a part whose pins are obvious, like a two-pin
  terminal.
- `add_part` places a device's first gate. A part with several gates
  (a 74HC00, a dual op amp) has its other gates placed with `gates`, or
  later with `run "INVOKE 'IC1' 'B' (x y);"`. `describe_device` lists
  the gates; the power gate (often `P`) must be placed too. `add_part`
  returns `unplaced_gates`: place each one whose pins you use.
- A part whose pins would land on other pins or net wires is not added;
  the error says what it would touch. Move it.
- A warning says when a symbol's body overlaps another. It works, but
  move one of them so a person can read the drawing.
- `connect` puts pins on a named net. Each pin gets a short wire (stub)
  with a label carrying the net's name; wires with the same name are the
  same net, so nothing crosses the drawing. A stub is 2.54 mm long, or
  longer where the symbol's frame reaches past its pins (pin headers).
  Name a pin by `pin` (the
  symbol's pin name, with `gate` when several gates have it) or by `pad`
  (the package's pin number: "pin 8 of the chip"). Calling it again with
  more pins adds them; pins already on the net are skipped. Each
  connected pin's `label` is where its label sits (the stub's outer end):
  to move a label that collides with another, `run` `MOVE` from that
  point to the new one (in mm, with units), then draw a net wire with
  the net's name from the stub's end to it; or move the part instead.
- A wrong connection: `disconnect` the pin (its stub and label go; the
  board follows), then `connect` it where it belongs. A whole net under
  the wrong name: `rename_net` (renaming onto another net's name joins
  the two).
- A pin already on another net makes `connect` fail before it draws
  anything. A stub that would touch something else is taken back, and
  that pin is reported in `failed`.
- Power: name nets plainly (`GND`, `VCC`, `+5V`, `3V3`), and connect
  every power pin, the chips' own included (often on a gate `P`).
- `check` gives ERC errors (e.g. two outputs on one net) and warnings
  (unconnected pins, power pins). Read them.
- Several sheets: `add_part` with `sheet: 2` makes sheet 2 if needed.
  A net with the same name on two sheets is one net.
- Values: `value` in `add_part`, or `run "VALUE 'R1' '4k7';"`. Rename:
  `run "NAME 'R1' 'R10';"`. Remove: `run "DELETE 'R5';"` (the board
  follows).

## board

- `create_board` needs the schematic saved. It makes the board, linked;
  its path is in the result.
- `set_outline` with `width` and `height` (lower left at 0, 0), or with
  `points` for any shape. It replaces the old outline.
- `place` moves elements; `rotation` is absolute; `side` top or bottom.
  Warnings say when packages overlap or leave the outline. Put
  decoupling capacitors next to their chip's power pins and connectors at
  the edge; then routing is easy.
- `describe` `what: "part"` on the board gives each pad's position and
  signal, and `bounds`, the package's extent: keep bounds apart.
  `describe_device` gives a package's size before placing. `airwires` in the summary counts connections not yet routed.
- `design_rules` reads and sets the rules DRC and the autorouter use, by
  Eagle's names: `mdWireWire` (track to track), `mdWirePad`,
  `mdWireVia`, `mdPadPad`, `mdCopperDimension` (copper to edge),
  `msWidth` (minimum track), `msDrill` (minimum drill, also the router's
  via), `rlMinViaOuter` (via ring). Values carry units: `"0.15mm"`,
  `"6mil"`. For a common fab: `{"mdWireWire": "0.15mm", "mdWirePad":
  "0.15mm", "mdWireVia": "0.15mm", "mdPadPad": "0.15mm", "mdPadVia":
  "0.15mm", "mdViaVia": "0.15mm", "mdSmdPad": "0.15mm", "mdSmdVia":
  "0.15mm", "mdSmdSmd": "0.15mm", "msWidth": "0.15mm", "msDrill":
  "0.3mm"}`. A four-layer board: `{"layerSetup": "(1*2*15*16)"}`.
- Eagle checks the clearances before every DRC and asks "Use these
  settings anyway?" when one between different signals is 0, or when a
  same-signal one is larger than its counterpart: `mdSmdPad` or
  `mdSmdSmd` above `mdPadPad`, `mdSmdVia` above `mdPadVia` (new boards
  have 6 mil there, so lowering `mdPadPad` or `mdPadVia` below 6 mil
  trips it). `design_rules` and `check` list these as "rule_warnings";
  set the same-signal values with the others, as above.
- `net_class` makes power tracks wider: `{"number": 1, "name": "power",
  "width": 0.5, "nets": ["GND", "VCC"]}`. Do it in the schematic, before
  routing.

## routing

- `autoroute` routes the connections not yet routed (airwires), with the
  board's own settings; tracks already on the board stay. To route a
  signal again, `run "RIPUP 'NAME';"` first. Each call waits up
  to `wait_seconds` (default 45) and returns `running: true` while it
  works: call it again, with the same path, until `running` is false.
  Small boards take seconds; a board of a few dozen parts some tens of seconds. `RIPUP` and
  `RATSNEST` also fill copper pours (in the drawing and in `render`).
- `effort` (`low`, `medium`, `high`) is Eagle's Effort: how many variants
  are tried. Higher is slower but finds a route on harder boards. It is
  stored in the board, as Eagle's autorouter dialog does, and later calls
  use it; without it the board's setting is used (`medium` for a new
  board). The result's `effort` says which was used. Routing stops once
  `stop_when_complete` variants (default 2; 0: all) have routed
  everything; the best of those finished goes on the board.
- While it runs, every other tool on that board and its schematic fails
  with "the autorouter is running". `cancel: true` stops it and leaves the
  board as it was.
- When it ends, the best variant goes on the board as one step:
  `run "UNDO;"` takes it all back. The result names the variant and the
  `airwires` left.
- `describe` `what: "net"` on the board gives a signal's `min_width`
  and `max_width`: check net classes took effect.
- `airwires` above 0 means some connections did not fit. Spread the
  elements, give the board more room or a smaller `mdWireWire`, then
  `run "RIPUP;"` and route again. Route one signal with `signals`.
- Route first, pour after: a ground pour made before routing gets in the
  router's way.

## silkscreen

Each board part shows labels: its NAME (R1) and usually its VALUE (10k),
drawn where its package puts them until you move them.

- `silkscreen` lists every label: what it `shows`, its position, size,
  rotation, `align`, `layer`, and `bounds`, the box of its letters as the
  manufacturing files draw them (x1 y1 x2 y2, mm). For each label it also
  lists `overlaps`: pads, smds and vias (exposed copper; fabs cut the
  silkscreen away there, so the text is lost), holes, other parts'
  silkscreen outlines (`outline`), other labels and texts, "board_edge"
  and "outside_board". `problems_only: true` lists only the labels that
  overlap something; `clearance` (mm) grows each box first, to keep a
  margin. `parts` limits it to some parts. It changes nothing.
- `printed` says whether the label reaches the silkscreen files: layers
  25 tNames and 21 tPlace (top), 26 and 22 (bottom). Values sit on 27
  tValues, which the default `cam` job does not print. To print a value,
  put it on layer 25.
- `labels` sets labels, many in one call, as one UNDO step. Give each
  `part` and `text` (NAME by default, or VALUE); then any of `x`, `y`,
  `rotation`, `size`, `ratio`, `align`, `layer`, `visible`. `x`, `y` is
  the point `align` names: with `"align": "center"` a label is placed by
  its middle. The result lists those parts' labels with their overlaps,
  so place, read, and move again until nothing overlaps. For example:
  `{"labels": [{"part": "R1", "x": 70, "y": 56, "align": "center", "size": 1.0, "ratio": 15}]}`
  and, to print a value on the bottom side, mirrored as seen from below:
  `{"labels": [{"part": "U1", "text": "VALUE", "layer": 26, "x": 30, "y": 30, "align": "center"}]}`.
- Sizes: 1.0 mm with ratio 12 to 15 is about the smallest that prints
  well; 1.27 mm is common. Hide a label with `"visible": false`.
- Labels move with their part when it is placed again, so set them after
  `place`. Routing does not move them, but vias can land under them:
  check `silkscreen` again after `autoroute`.
- This is Beagle's own check; Eagle's DRC does not look at the
  silkscreen, so `check` does not report these.

## manufacturing

- `save` the board, then `cam`. It writes into `<board>_cam`:
  Gerbers (copper, solder mask, paste, silkscreen, outline), Excellon
  drills, pick and place files and a bill of material. `job` runs an
  Eagle `.cam` file instead of Beagle's default job.
- `verify` (on by default) reads the files back: `ok` true means no
  opens, no shorts, every hole drilled. Anything else is listed.
- Before `cam`: `check` with no errors and `airwires` 0. `cam` refuses a
  board with airwires unless `force: true`.

## libraries

When no library has a part, make one: `open` a new `.lbr` (with
`create: true`) in the server's working folder (or a folder just below
it), draw it with `run`, and `save` it. It can be used at once:
`search_library` finds it and `add_part` takes `NAME@library` (the file's
name without `.lbr`). No USE or refresh is needed. A library holds
packages (footprints), symbols and devices (a symbol joined to a
package). In a millimetre grid:

```
GRID MM 0.05;
EDIT SOT23.pac;
SMD 1.0 1.4 '1' (-0.95 -1.1);
SMD 1.0 1.4 '2' (0.95 -1.1);
SMD 1.0 1.4 '3' (0 1.1);
LAYER 21;
WIRE 0.15 (-1.5 -0.4) (1.5 -0.4) (1.5 0.4) (-1.5 0.4) (-1.5 -0.4);
CHANGE SIZE 1mm;
CHANGE RATIO 10;
LAYER 25;
TEXT '>NAME' (-1.5 2.2);
LAYER 27;
TEXT '>VALUE' (-1.5 -2.8);
CHANGE SIZE 1.778mm;
EDIT LDO.sym;
LAYER 94;
WIRE 0.254 (-5.08 -2.54) (5.08 -2.54) (5.08 2.54) (-5.08 2.54) (-5.08 -2.54);
PIN 'IN' in short R0 (-7.62 0);
PIN 'OUT' out short R180 (7.62 0);
PIN 'GND' pwr short R90 (0 -5.08);
LAYER 95;
TEXT '>NAME' (-5.08 3.3);
LAYER 96;
TEXT '>VALUE' (-5.08 -4.5);
EDIT LDO.dev;
DESCRIPTION 'Low dropout regulator, SOT-23';
ADD LDO 'G$1' (0 0);
PREFIX 'U';
PACKAGE SOT23 '';
CONNECT G$1.GND 1 G$1.OUT 2 G$1.IN 3;
```

- Package: `SMD width height 'name' (x y)` for surface pads, `PAD
  diameter shape 'name' (x y)` after `CHANGE DRILL d;` for through-hole
  pads (shape round, square, octagon, long). Outline on layer 21
  (silkscreen), `>NAME` on 25, `>VALUE` on 27; `CHANGE SIZE 1mm;` before
  them keeps small parts' texts small (the default is 1.778 mm). Mark
  pin 1 (a dot or a short line on 21).
- Symbol: pins on the 2.54 mm grid. `PIN 'name' direction length
  orientation (x y)`: direction in, out, io, oc, pwr, pas, hiz, sup;
  length point, short, middle, long. The orientation points from the
  pin's end into the body (R0: the body is to the right). After the
  orientation, `off`, `pad` or `pin` shows no name, the pad number only
  or the pin name only (default both). Pin names are drawn 1.778 mm high
  inside the body: leave about 5 mm between pins on opposite sides and
  make the body wide enough for the longest names, or hide them. Body
  lines on layer 94, `>NAME` on 95, `>VALUE` on 96. Check the result:
  `run "EDIT LDO.sym;"` and `render`.
- Device: `ADD symbol 'gate' (x y)` per gate, `PREFIX`, `PACKAGE pkg
  'variant'` (the variant's name is added to the device's: `''` keeps it
  plain), `CONNECT gate.pin pad ...` for every pin, `VALUE ON;` when the
  user sets the value (resistors), `DESCRIPTION '...'` for the search.
- The device's add name is the device set's name plus the variant
  (`LDO@mine` here; `PACKAGE DIL8 N` on NE555 gives `NE555N`).
- To redo a package or symbol, empty it and draw it again:
  `EDIT LDO.sym; GROUP ALL; DELETE (>0 0);` (the `>` makes the click
  delete the whole group). `REMOVE NAME.sym;` deletes a symbol no device
  uses (`.pac` for a package, `.dev` for a device).

## run

`run` executes Eagle command text, like Eagle's command line. `help`
gives a command's syntax, what its parameters mean and tested examples;
`help` without a command lists them all. In the syntax `*` stands for a
point, `(x y)`, which picks
the object nearest to it (a wire, a label, a part's origin, a text);
`>` before it, `(>x y)`, is a right click. A board part's name and
value texts are best set with `labels` (topic silkscreen). In a
schematic, `SMASH 'R1';` frees a part's texts and `MOVE 'R1>NAME'
(40mm 40mm);` moves its name. Coordinates in run text are in the drawing's grid
unit unless they carry units, so write them: `(12.5mm 3mm)`. Recipes,
all tested:

- Ground pour on the bottom, after routing:
  `LAYER 16; POLYGON 'GND' 0.4mm (1mm 1mm) (59mm 1mm) (59mm 39mm) (1mm 39mm) (1mm 1mm); RATSNEST;`
  (draw it 1 mm inside the outline; RATSNEST fills it). A bottom pour
  reaches only through-hole pads and vias: on a board of SMD parts routed
  on top, pour the top too:
  `LAYER 1; POLYGON 'GND' 0.4mm (1mm 1mm) (59mm 1mm) (59mm 39mm) (1mm 39mm) (1mm 1mm); RATSNEST;`
  and add vias joining the two near GND pads: `VIA 'GND' (30mm 20mm);`.
  `describe` `what: "net"` on the board shows GND's polygons and their
  layers (`polygon_layers`).
- Mounting holes: `HOLE 3.2mm (4mm 4mm) (56mm 4mm);`
- Silkscreen text: `LAYER 21; TEXT 'Rev A' R0 (5mm 30mm); LAYER 1;`
- Rip up: `RIPUP;` (all) or `RIPUP 'CLK';` (one signal).
- A via or a track by hand: `VIA 'GND' (10mm 10mm);`,
  `LAYER 1; WIRE 'CLK' 0.3mm (10mm 10mm) (20mm 10mm);`
- Value, name, delete, by name: `VALUE 'R1' '10k';`,
  `NAME 'R1' 'R10';`, `DELETE 'R5';`
- Move in a schematic: `MOVE 'R2' (25.4mm 50.8mm);`
- Rotate on a board: `ROTATE =R90 'U1';` (or use `place`).
- Lock an element so it cannot be moved: `LOCK 'J1';` and unlock it:
  `LOCK -J1;`
- Layers shown in the drawing (saved with it): `DISPLAY NONE 1 16 17 18 20 21;`
  (for a picture only, use `render`'s `layers` instead).
- Netlist or part list: `EXPORT NETLIST 'net.txt';`,
  `EXPORT PARTLIST 'parts.txt';`
- Take back: `UNDO;` (one command each time), `REDO;`.

Commands that open, close or switch drawings (`EDIT file`, `EDIT .brd`,
`OPEN`, `CLOSE`) are refused: use `open`, `close` and `save`, and give
each tool the drawing's path. `AUTO` is refused too (it would block until
the board is routed): use `autoroute`; `AUTO LOAD` and `AUTO SAVE` work. `WRITE 'name'` works and renames the
drawing. Questions Eagle would ask take their default answer. A failing
command stops the text there; the commands before it stay done.

## errors

| Message | What to do |
|---|---|
| not open: ... Call open first. | `open` the file; check the path (tools see only their roots). |
| path is outside the allowed directories | Use a path inside the server's root. |
| Device not found | Use `search_library`'s `add` exactly (NAME@library). |
| not added: at this position pin ... would join net ... | Pins would touch: pick another position. |
| pin ... is on gates A, B; give gate | Add `gate` to that pin. |
| place the gate first | `add_part` `gates`, or `run INVOKE`. |
| ... is on net X | The pin is already on another net: `disconnect` it first, or use that net. |
| ... is locked and was not moved | `run "LOCK -U1;"`, then `place` again. |
| the file exists (save as) | Another name, or `overwrite: true`. |
| a schematic of this name exists | Make the board with `create_board`. |
| its stub would also touch ... | Move a part so the pin has 2.54 mm free outward. |
| this board belongs to a schematic | Add parts and connect nets in the schematic. |
| the autorouter is running | Call `autoroute` until `running` is false, or cancel it. |
| save the schematic first | `save` before `create_board`. |
| the board has unsaved changes (cam) | `save` before `cam`. |
| unknown design rule | Use the names `design_rules` returns. |

DRC on a large board with copper pours can take a minute or more.
