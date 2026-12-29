# refharness ui step files

Each file drives Eagle 9.6.1's windows on the hidden desktop through
Windows UI Automation, to record how a dialog looks and what its controls
do (see tools/refharness/ui.go for the steps):

    refharness ui -steps tools/refharness/uisteps/classes.txt -out out/ref/eagle-ui/classes -- board.brd

The output (control lists and pictures of Eagle) is Autodesk material, for
reference only, and never goes into the repository: the scripts write it
under out/ref/, or into the validation folder when BEAGLE_PRIVATE names one
(tools/pybeagle/captures.py; "eagle-ui/" below is either). The tests and
comparison tools read it from the validation folder.

Eagle runs with a settings file of its own: `eaglerc` in
BEAGLE_EAGLE_SETTINGS_DIR (the scripts set it to the validation folder's
testdata/eagle-settings, or to out/eagle-settings), at first the user's
without their recent files, command history, printer and folders.
`addsearch.py`, `controlpanel.py`, `copylib.py`, `variants.py` and
`variantmenu.py` start from `eaglerc.pristine` there and stop without it.
Folders named in the settings show in some captures.

- `classes.txt`: Net classes, both tabs, folding the clearance matrix.
- `classes-members.txt`: moving nets between classes, search, Add, Remove,
  OK and WRITE.
- `drc.txt`: the DRC dialog, every tab.
- `drc-check.txt`: Apply, Check, the DRC Errors window, Approve.
- `auto.txt`: Autorouter Main Setup, Continue..., Start.
- `auto-end.txt`: selecting a variant, End Job, WRITE.
- `capture.py`: the dialog each command opens, every tab, for a list of
  cases (board, schematic and library commands, the CAM Processor's
  panels, menus, the questions and errors), under
  eagle-ui/all/<case>/. tools/pybeagle/capture_dialogs.py
  captures Beagle's dialogs for the same cases, to compare side by side.
- `visible.py`: what Eagle ignores when the input is posted (ROUTE's
  Space, Enter and center button, the Alt grid, scroll bar clicks, the
  Sheets panel, the Control Panel), with `ui -visible`: Eagle on the
  visible desktop and real input. It takes over the mouse and keyboard;
  run it only on a desktop nobody is using.
- `tbmenus.py`: the toolbar buttons with a list (their lists, New...,
  Last), File > Generate CAM data and its save dialog, and the icons of
  Properties' Attributes list (an attribute of the library, the board,
  the schematic); parts by name (`tbmenus.py attributes`).
- `textbox.py`: texts alone at each rotation opened with INFO, for the
  box Properties opens beside (the middles; with `-visible` the edges;
  sets `scale`, `sizes`, `cells` and `chars` for the sizes, strokes and
  each character's cell). tools/pybeagle/textbox_compare.py compares
  Beagle's frames.
- `placement.py`: where Eagle opens its dialogs (the board and schematic
  windows put at two places, then the part dialogs, the error windows and
  a dialog moved by hand), MOVE's supply pin question, the Options menu
  and EDIT typed alone; also with `ui -visible`, on a desktop nobody is
  using. tools/pybeagle/placement_compare.py compares Beagle's frames.
- `panels.py`: the dock's panels (Design Manager views, lists, menus and
  Filter tab; the Inspector with nothing, one part and a group selected;
  the Selection Filter's lists, SET SELECTTYPES / SELECTLAYERS, Reset
  and the funnel) in a board, a schematic and the library editor, and
  File > New, Library > Open library, Save Copy for EAGLE 7.x and Import
  > EAGLE drawing; one Eagle at a time (they share the eaglerc).
  tools/pybeagle/panels_shot.py pictures Beagle's.
- `controlpanel.py`: the Control Panel with settings of its own
  (fixtures: two libraries, CAM jobs, a project of mixed files): View >
  Extended mode, Sort by name / by type, Search in tree (its bar, words,
  wildcards, Prev and Next, Search in folder, the context menus) and File
  > New / Open > CAM Job. tools/pybeagle/cp_shot.py pictures Beagle's.
- `unitlists.py`: the lists of sizes and widths Eagle offers (the TEXT
  and LINE toolbars, Properties, the Change button's Size and Width
  submenus) on an empty board in each grid unit; `report` prints them;
  `pick` (with `ui -visible`, on a desktop nobody is using) picks a size
  from the Change menu and writes the board, for what the pick means.

## The drawings

The scripts work on one schematic and board pair, written `{base}` in them
(`objects.ref`, `objects.WINDOWS`, `objects.SOURCES`): the synthetic pair
testdata/parity/base/synth-base.sch/.brd, or the validation folder's pair
when BEAGLE_PRIVATE is set, unless BEAGLE_TESTDATA=synth. What a script
clicks on it is chosen with `objects.pick(key, synth)`: the synthetic
pair's points stand in the script, the validation pair's in the validation
folder's tools/uisteps_private.py. Captures on the synthetic pair go under
eagle-ui-synth/, those that show neither pair (empty drawings, the library
fixtures, Eagle's examples) under eagle-ui/ of the common material.
internal/testfix.UIRef and tools/pybeagle/testfix.py find them there.

Captured on the synthetic pair: copylib, designblocks, panels, idle,
paramctl, cmdgeo (rr-pair-*), modes (repos-*, ripup-between, variations,
technology), ercapprove, capture (brd-cam, brd-cam-gerber), objects,
tbmenus, prompts (first, the pairs), dmfilter, followme, and the two below.
The other scripts' points on it are chosen from the drawing and have not
been run in Eagle.

- `synthui.py`: what tools/pybeagle/test_ui.py expects of Eagle on the
  pair (the Name dialog on nets, CHANGE PACKAGE, TECHNOLOGY, INVOKE,
  DELETE's question and a refused delete, the ERC and DRC windows, DRC;
  typed, the DRC's layer count, INFO on nets and a polygon edge), under
  eagle-ui-synth/testui/<case>/, and the step files above run on the
  synthetic board (classes-members.txt and drc-check.txt name its classes,
  nets and errors).
