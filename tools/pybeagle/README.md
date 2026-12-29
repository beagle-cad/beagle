# pybeagle

Drive Beagle from Python, as a user would, through its automation API.

Beagle serves JSON lines over TCP when started with `-api host:port`
(`cmd/beagle/api.go`). `beagle.py` starts Beagle and wraps the requests.
By default it runs Beagle on the hidden desktop of `bin/refharness.exe`,
so no window appears, and with private settings, so your own settings are
never touched.

Python 3 (2.7 works too), standard library only.

```python
import sys
sys.path.insert(0, "tools/pybeagle")
from beagle import Beagle

with Beagle.launch(["board.brd"], libpath=[r"C:\libs"]) as b:
    b.exec_("GRID MM; MOVE")            # as if typed on the command line
    b.click(10, 20)                     # mouse at a drawing point (mm)
    b.at(30, 20)                        # move it: MOVE drags live
    b.click(30, 20)
    print(b.window(kind="board"))       # command, dialogs, dirty, ...
    print(b.properties("U3"))           # INFO's Properties of an object
    b.canvas("board.png", window=1)     # one drawing's canvas
    b.screenshot("all.png")             # every window
```

## Requests

| Method | What it does |
|---|---|
| `state()`, `window(kind, number)` | Windows (title, kind, path, dirty, command, layer, grid, dialogs, autorouter progress), buttons on screen, frame number |
| `open(path)` | Open a drawing (a new one if the file doesn't exist) |
| `exec_(text, window)` | Run commands as typed; errors raise `BeagleError` |
| `click`, `drag`, `at` | Mouse at drawing coordinates (mm), with buttons and modifiers |
| `button(name)` | Click a toolbar or palette button (`"tb:GO"`, `"MOVE"`) or a dialog button (`"dlg:OK"`) |
| `key(name)`, `type(text)` | Press esc, enter, delete, tab, space, the arrows or a letter, with modifiers (`shift+enter`); type text (as given, spaces kept) |
| `front(window)` | Bring a drawing window on screen and to the front |
| `pins(name)` | A part's pins (or an element's pads) with positions |
| `properties(name)`, `properties_at(x, y)` | INFO's Properties fields |
| `layers()` | The drawing's layers |
| `canvas(path, window)`, `screenshot(path)` | Images (`screenshot` also saves each open dialog: `path-<title>.png`) |
| `events(list)` | Raw input events (the verbs of `beagle -events`) |
| `wait(frames)`, `wait_until(predicate)` | Let frames pass; poll the state |
| `native_click(name, x, y, button)` | A Windows click (`"l"`, `"r"`, `"m"`) on a button or a screen point, in the window there (needs `single=False`); like a real mouse it moves there first and clicks two frames later |
| `native_move(name, x, y)` | Rest the mouse there (tool tips, hover) |
| `native_close(title)` | The X of a desktop window |
| `zorder()` | Beagle's desktop windows, topmost first: title, hwnd, rectangle |
| `winfo(name)` | The same windows as windows: owner, topmost, active, focus, enabled, resizable, task bar button, client size; with a title, how small that one goes |
| `windows()` | imgui's windows (dialogs, dropdowns, menus, tool tips): name, rectangle, modal, popup, focused, and the desktop window each is in |
| `buttons()` | What scripted clicks can name, drawn in the last frame: buttons (`dlg:OK`), palette (`MOVE`), combos (`combo:##layer`), menus (`menu:File`), items (`item:Save`), check boxes (`check:Smds`), fields (`field:Search`), tree rows (`tree:lib`), tabs (`tab:Rules`), radio buttons, with window, rectangle, and whether disabled, cut off, in a scrolling region, open; fields also give their text (`value`) |
| `to_screen(x, y)`, `screen()` | A drawing point in screen pixels (with `inside`: whether it is on the canvas, and `scale`: pixels per mm); the screen's size |

Names repeat between windows (each drawing has a `menu:File`): `"menu:File@2 Board"`
picks the one in the window whose title starts so.

`launch(log=...)` keeps Beagle's output; a crash's trace goes to `crash.txt` in
the work directory, and a request that finds Beagle gone raises with it.

## Tests

`test_e2e.py` does a whole job through the GUI:
1. It makes a library with the library commands.
2. It draws a schematic with it (a 555 LED flasher with a 7400,
   resistors, capacitors, LEDs and a header).
3. It creates the board, places the parts, routes them, and runs the CAM
   processor.

```
python tools\pybeagle\test_e2e.py
```

Screenshots of each step go to `BEAGLE_E2E_OUT` (default: a temporary
directory).

`test_ui.py` checks the UI with each window and dialog a desktop window of its
own, as you use Beagle. The same rules apply to every dialog, menu and dropdown
(`UITest.assert_dialog`, `assert_dropdown`):
- A dialog is on top, focused, centred on its drawing's window, on screen, with
  no control cut off; Esc closes it and gives the drawing the focus back.
- Each dropdown opens over its owner, at its field and as wide; Esc closes only
  it.

It runs on the synthetic pair (`testfix.py`: testdata/parity/base/
synth-base.sch and .brd, `synth-parts.lbr` as the second library), with
Eagle's values for it as captured by tools/refharness/uisteps. With a
validation folder (`BEAGLE_PRIVATE`) it runs on that folder's pair, unless
`BEAGLE_TESTDATA=synth`; its values are in the folder's `testfix_picks.py`.
`test_pair.py` does the same.

The tests:
- `Dialogs`: the dialogs commands open (CLASS, DISPLAY, DRC, ADD, AUTO, SET,
  ASSIGN, NAME, VALUE, INVOKE), in a board and a schematic, and for a window
  in the back.
- `Properties`: INFO on every kind of object (those of the pair and some
  drawn by the test): no float noise; picking a width from the dropdown, then
  OK, Cancel or Apply.
- `AddBrowser`: the Pads and Smds filters keep the tree shut; a search opens
  the matching libraries only; Enter takes the first match.
- `Menus`: every menu, the toolbar combos, the CHANGE menu, the context menu.
- `MenuItems`: every item of every menu but File.
- `Windows`: closing a changed drawing asks in front of it; BOARD from a
  schematic; every palette button (and the extension button when the window
  is too low for all); tool tips.
- `NetClasses`, `DesignRules`, `DRCErrors`, `Autorouter`: those dialogs
  checked against what Eagle 9.6.1 showed when driven with `refharness ui`
  (tools/refharness/uisteps/): tabs, controls and their states, values and
  units, and what the buttons do (folding the clearance matrix, Apply,
  Check, Select, Approve, Continue..., Start, End Job, Evaluate).
- `ParameterlessDialogs`: REPLACE and VARIANT without parameters.

Set `BEAGLE_EXE` to test another build than `bin/beagle.exe`.

`test_pair.py` rebuilds the pair from nothing with real clicks, as a user
would:
1. File > New > Schematic from the Control Panel (launched with
   `invisible=False`, so the Control Panel can be clicked).
2. Every part from the ADD browser (search, pick, OK), placed with clicks,
   rotated with the right button and mirrored with the middle one; NAME and
   VALUE through their dialogs; the power gates with INVOKE and its dialog.
3. Every net wire with NET, the nets named with NAME, the labels with LABEL
   (and MIRROR), the frame with LINE and TEXT.
4. BOARD, every element moved to its place with MOVE (and ROTATE), the
   restrict areas with POLYGON.
5. The autorouter through its dialogs (TopRouter off, Low effort; it stops
   once two variants route everything), End Job with the best variant.
6. The CAM Processor's Process Job.

The schematic and board are checked against the original files (parts,
gates, positions, values, netlist, net names, labels, wires, elements,
signals, restrict areas). The command line is used only where an Eagle user
types too: GRID, WINDOW, LAYER, CHANGE STYLE/WIDTH and the file name to save
under. Routing below 100% is reported, not failed. The
parts' libraries are written from the ones embedded in the original
schematic (test input only). It takes about 15 minutes; screenshots of each
step go to `BEAGLE_PAIR_OUT`.

```
python tools\pybeagle\test_pair.py
```

`capture_dialogs.py` captures Beagle's dialogs as
tools/refharness/uisteps/capture.py captures Eagle's: each case's dialog,
its controls (with check box states and field values) and every tab.
Commands run in the drawing; `@tb:NAME` clicks a toolbar button,
`@type:TEXT` types into the command line, `@menu:Menu/Item...` and
`@cpmenu:Menu/Item...` open a menu item of the drawing's window or of the
Control Panel.

```
python tools\pybeagle\capture_dialogs.py -out shots brd-set sch-erc
```

`placement_compare.py` opens Beagle's dialogs with its board window where
Eagle's was (eagle-ui/visible/placement) and compares their frames with
Eagle's. It uses real windows on the visible desktop.

```
python tools\pybeagle\placement_compare.py
```
