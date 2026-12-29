# Synthetic test boards

Boards made by `tools/synthboards/gen.py` for testing the autorouter (and
anything else that reads boards) without depending on real designs. Every
part, land pattern, placement and net comes from the generator: the
library (`synth`) is drawn in the script from generic JEDEC-style
dimensions, placements are by rule and the netlists come from fixed random
seeds. Rerunning the generator gives the same files.

Each board starts from Beagle's own new-board template
(`internal/editor/templates/new.brd`: layers and 6 mil design rules), with
an outline, the parts, the signals unrouted, power nets in a wider net
class (0.4064 mm) routed as tracks (no planes), and the autorouter's
settings with TopRouter off.

| Board | Layers | Parts | Connections | What it stresses |
|---|---|---|---|---|
| synth-mcu-periph | 2 | 53 | 164 | 0.5 mm QFP-100 fan-out to SO8 memories, a 40-pin header (crossed lines), a driver and LEDs |
| synth-led-matrix | 2 | 136 | 266 | a 10x10 LED matrix: long row and column nets, row switches and column sinks |
| synth-sensor-hub | 2 | 26 | 102 | a 0.5 mm QFN-32 with a shared I2C bus to ten small parts and a scrambled FPC |
| synth-qfp-memory | 4 | 26 | 219 | a QFP-144 with two TSOP-54 memories on a shared address bus, shuffled data lines |
| synth-qfp-memory-2l | 2 | 26 | 219 | the same on two layers |
| synth-bga-fanout | 4 | 9 | 109 | a 10x10 1.0 mm BGA escaped to four FPCs (0.2 mm vias) |
| synth-crossover | 2 | 21 | 105 | two 40-pin headers through four level shifters with permuted pinouts |
| synth-passive-array | 2 | 193 | 230 | a dense 0402 array with nets among neighbours |
| synth-power-control | 2 | 70 | 140 | a QFP-64 at 45 degrees, eight output channels, terminals and wide power nets |
| synth-logic-grid | 2 | 86 | 599 | forty SO14/SO16/SSOP20 parts: multi-drop groups and local nets, two headers |
| synth-logic-grid-4l | 4 | 86 | 599 | the same on four layers |
| synth-logic-grid-xl | 2 | 160 | 1096 | seventy of them on a larger board |
| synth-single-sided | 1 (Bottom) | 20 | 37 | through-hole parts routed on one side |

Derived from Eagle's routed goldens by `tools/synthboards/derive.py`:

| Board | What it tests |
|---|---|
| synth-logic-grid-pre, synth-mcu-periph-pre, synth-qfp-memory-pre | the autorouter on a board routed in part: the power nets and every third other signal keep Eagle's tracks (predefined, no RIPUP) |
| synth-logic-grid-pour, synth-mcu-periph-pour, synth-qfp-memory-pour | polygon pour: Eagle's routing with GND polygons over the board on every copper layer, compared through the CAM output (`tools/camfab.py pour-`) |

## Files

- `testdata/synth/<board>.brd`: the generated boards (unrouted).
- `testdata/golden/autoroute/<board>/`: Eagle 9.6.1's autorouter on each
  (`tools/synthboards/eaglegold.sh`, hidden desktop): `<board>.b#1` is the
  board before, `<board>.brd` after, `<board>.pro` Eagle's statistics.
- `testdata/synth/baseline.txt`: Beagle's results beside Eagle's.
- `testdata/golden/camjobs/synth-*-beagle-*`: Eagle's CAM output (Gerbers
  and drills) for seven of the routed boards, made with Beagle's own
  generic jobs (`testdata/camjobs/beagle-2layer.cam`, `beagle-4layer.cam`),
  checked by internal/fabcheck's tests. All sixteen routed boards
  come out of Beagle's CAM processor the same as Eagle's (`tools/camfab.py
  -j 1 synth-`).
- The -pour boards differ from Eagle in one known way: where a thermal
  spoke of an SMD pin of a 0.5 mm QFP is pinched by its neighbours'
  clearance, Eagle leaves the island inside the pin ring an orphan and
  Beagle joins it (synth-mcu-periph-pour: Eagle 21 open, Beagle 20). A
  rule that fixed this made the CAM output of another board
  worse, so it was not kept.

## Use

    python tools/synthboards/gen.py              # regenerate the boards
    sh tools/synthboards/eaglegold.sh [board...]  # Eagle's goldens (one Eagle at a time)
    sh tools/synthboards/check.sh [board...]      # Beagle against the baseline: fails on a regression
    sh tools/autoroutebench.sh synth-...          # side by side with Eagle's figures
    python tools/kicadcheck.py board.brd ...      # KiCad's DRC as an independent check
    sh tools/synthboards/kicadgerb.sh [board...]  # Beagle's Gerbers against KiCad's
    python tools/synthboards/derive.py board ...  # the -pre and -pour boards
    python tools/camfab.py -j 1 synth- pour-      # Eagle's CAM against Beagle's

KiCad's import gives through-hole pads their library diameter on inner
layers, where Eagle uses the design rules' smaller one; on the 4-layer
boards KiCad therefore reports a few inner-layer tracks beside header pads
under 6 mil that Eagle's rules allow (both Eagle's and Beagle's routes).
It also checks with its own 0.2 mm default clearance: only distances under
the boards' 6 mil count.

## The synthetic schematic and board (parity, Go and GUI tests)

The boards above test routing and CAM. For everything else (editing, the
GUI, printing, ERC, DRC, exports) there is a schematic and board pair, made
by Eagle itself from scripts:

- `testdata/parity/base/synth-parts.lbr`: the library (gen.py's land
  patterns, symbols and device sets made for it: R, C, L, diodes, LED,
  transistors, a quad NAND with a power gate and technologies, a dual
  op-amp, a regulator, a 16-pin controller, headers, supplies, an A4
  frame). `tools/synthboards/genlib.py`.
- `synth-base.sch` / `synth-base.brd`: one A4 sheet, 58 parts, 33 nets
  (named stubs and labels, T joints with junctions, the bus D[0..7], a
  mirrored and smashed gate, every part smashed, four net classes, a
  spare header with free pins); the board 100 x 80 mm, 31 elements, part
  routed on both sides with vias, a GND pour on each side, a keep-out
  polygon, an element and a header on the bottom. Eagle's DRC: only the
  52 connections left unrouted; ERC: only its power-pin notes.
- `synth-base-bare.brd`: the same board placed but unrouted, no polygons.
- `synth-edit/synth-parts.lbr`: the library edited (pads, a drill, a
  symbol's text, a device's prefix and attribute), for UPDATE.

    python tools/synthboards/genpair.py --install   # rebuild all four with Eagle
    python tools/synthboards/gencases.py            # the parity cases that click its objects
    go run ./tools/parity -run '^synth-'            # run them (Eagle results cached)

Tests on the pair:

- `testdata/parity/cases/synth-*.scr`: 126 parity cases that click its
  parts, nets, tracks, texts and pads, among them airwires with ground
  pours and MOVE at vias and track middles. 123 match Eagle; three are
  known differences (`# known:` lines).
- `go test ./...`: every Go test that needs a schematic and board opens
  the pair (internal/testfix; with a validation folder, `BEAGLE_PRIVATE`,
  the same tests can run on its drawings, or with `BEAGLE_TESTDATA=synth`
  on this pair with the references kept there). Eagle's references for it: testdata/drc/eagle/synth-base.*.txt (tools/drccheck),
  testdata/eagle-synth/ulpe2e
  (tools/refharness/uisteps/ulpe2e.py), testdata/golden/synth
  (`sh tools/goldens.sh synth`), and Eagle's UI captured on the pair (the
  uisteps scripts), which is Autodesk's and only in the validation folder
  (autodesk/docs/ref/eagle-ui-synth/; testfix.UIRef). Skipped on the pair:
  the raster comparisons (Eagle's images show unpoured polygons dotted and
  signal names in pads) and two ULPs whose pour outlines differ.
- `python -m unittest test_ui` (tools/pybeagle): the GUI tests on the
  pair, against those captures where they are at hand (synthui.py made
  what test_ui needs that the other scripts do not: the Name, CHANGE
  PACKAGE, TECHNOLOGY and INVOKE dialogs, DELETE's question, the ERC and
  DRC windows).
- `python -m unittest test_pair` (tools/pybeagle): the pair rebuilt
  through the GUI: every part, net,
  label and class drawn, BOARD, each element moved to its place, the
  autorouter (all four variants 100%), the CAM job. About 10 minutes.
