"""The parity cases on the synthetic pair (testdata/parity/base/
synth-base.sch/.brd, synth-parts.lbr; built by genpair.py) that click its
objects: a smashed part, a rotated one, a junction, a net's middle, an
element's pad, a smashed name, an airwire past a pad...

    python tools/synthboards/gencases.py [dir]

Writes testdata/parity/cases/synth-<case>.scr. The pair's other cases there
(synth-brd-miter-*, synth-sch-line-* and so on), which only draw in empty
space or set things, are written by hand.
"""
import os
import sys

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
CASES = sys.argv[1] if len(sys.argv) > 1 else os.path.join(REPO, "testdata", "parity", "cases")

BRD = "# base: synth-base.brd"
SCH = "# base: synth-base.sch"

# Objects clicked (board, mm): R1 is an axial resistor at (20 45), its pad
# 2 at (25.08 45) (signal VCC, not routed); U3 a DIL14 at (75 68) with its
# name at (75 73.01); U2 an SO16 at (40 40).
# Schematic (mm): R1 at (114.3 101.6) R90; R6 at (236.22 132.08) R0; R8 at
# (251.46 154.94) R90; U3 gate D at (203.2 116.84) MR0, its name at
# (208.28 122.555); supply P1 at (88.9 162.56); a junction at (35.56 58.42);
# the RST net's wire along y=96.52 from x=114.3 to 139.7; the CLK stub
# from (139.7 93.98) to (129.54 93.98); U4B's feedback loop, corner at
# (116.84 15.24), bottom wire y=15.24 from 116.84 to 139.7.
SYN = {
    # --- board ---
    "brd-copy-element": [BRD, "GRID MM;", "COPY (20 45) (60 45);"],
    "brd-cut-paste": [BRD, "GRID MM;", "GROUP (18 44) (22 44) (22 46) (>18 46);", "CUT (20 45);", "PASTE (60 45);"],
    "brd-delete-element": [BRD, "GRID MM;", "DELETE 'R1';"],
    "brd-drc-run": [BRD, "DRC;"],
    "brd-grid-default": [BRD, "# GRID DEFAULT in a board: 50 mil, alt 5 mil (Eagle 9.6.1).",
                         "GRID MM 1 ALT MM 0.1;", "GRID DEFAULT;"],
    "brd-line-chain": [BRD, "GRID MM;", "LAYER 1;", "SET WIRE_BEND 2;", "LINE (25.08 45) (30 45) (30 50);"],
    "brd-line-from-pad": [BRD, "GRID MM;", "LAYER 1;", "SET WIRE_BEND 2;", "LINE (25.08 45) (30 45);"],
    "brd-mirror": [BRD, "GRID MM;", "MIRROR 'R1';"],
    "brd-move-element": [BRD, "GRID MM;", "MOVE 'R1' (30 30);"],
    "brd-move-element-track": [BRD, "GRID MM;", "LAYER 1;", "SET WIRE_BEND 2;", "LINE (25.08 45) (30 45);",
                               "MOVE 'R1' (20 48);"],
    "brd-move-track-chain": [BRD, "GRID MM;", "LAYER 1;", "SET WIRE_BEND 2;", "LINE (25.08 45) (30 45) (30 50);",
                             "MOVE 'R1' (20 48);"],
    "brd-move-track-diag": [BRD, "GRID MM;", "LAYER 1;", "SET WIRE_BEND 2;", "LINE (25.08 45) (30 50);",
                            "MOVE 'R1' (21 48);"],
    "brd-paste-file": [BRD, "GRID MM;", "PASTE 100 '%WORK%/synth-base.brd' (150 0);"],
    "brd-reposition": [BRD, "GRID MM;", "MOVE (75 73.01) (70 76);", "REPOSITION (75 68);"],
    "brd-ripup-poly": [BRD, "RATSNEST;", "RIPUP @;"],
    "brd-rotate45": [BRD, "GRID MM;", "ROTATE R45 'R1';"],
    # The airwire from R1's pad 1 routed past its pad 2: the route walks
    # round the pad.
    "brd-route-walk-hug": ["# base: synth-base-bare.brd", "GRID MM;", "RATSNEST;", "RIPUP RST;",
                           "SET WIRE_BEND 2;", "ROUTE (14.92 45) (27 45.6);"],
    "brd-smash-mirrored": [BRD, "GRID MM;", "SMASH R1;", "MIRROR R1;", "SMASH R1;"],
    "brd-text": [BRD, "GRID MM;", "LAYER 21;", "TEXT 'hi' (5 5);", "CIRCLE (10 10) (12 10);"],
    # A group round U2: its tracks, vias, the reset capacitor and
    # decoupling capacitor, tracks leaving the group stretched.
    "group-mirror": [BRD, "GRID MM;", "DISPLAY ALL;", "GROUP (30 30) (50 30) (50 50) (30 50) (>30 30);",
                           "MIRROR (>40 40);", "GROUP ALL;", "MOVE (>50 50) (55 55);"],
    "group-move": [BRD, "GRID MM;", "DISPLAY ALL;", "GROUP (30 30) (50 30) (50 50) (30 50) (>30 30);",
                         "MOVE (>40 40) (45 42);"],
    "group-ops": [BRD, "GRID MM;", "DISPLAY ALL;", "GROUP (30 30) (50 30) (50 50) (30 50) (>30 30);",
                        "MOVE (>40 40) (45 42);", "GROUP ALL;", "ROTATE R90 (>50 50);", "GROUP;"],
    "pattern-element": [BRD, "GRID MM;", "PATTERN LINEAR 2 10 mm 0 mm (40 40) (50 100);"],
    "pattern-element-rotate": [BRD, "GRID MM;", "PATTERN CIRCULAR 2 30 ROTATE (40 40) (0 100) (40 100);"],
    "slice-signal": [BRD, "GRID MM;", "LAYER 1;", "SET WIRE_BEND 2;",
                     "LINE 0.4 (25.08 45) (25.08 52) (10 52) (10 48);", "SLICE (18 50) (18 54);"],
    # --- schematic ---
    "fix-pair-copy-place": [SCH, "# known: where Eagle places the board element of a part added in the schematic",
                            "# file: synth-base.brd", "# also: synth-base.brd", "GRID MM;",
                            "COPY (236.22 132.08) (101.6 101.6);"],
    "fix-sch-group-delete": [SCH, "GRID MM;", "GROUP (20 20) (80 20) (80 80) (20 80) (20 20);", "DELETE (> 50 50);"],
    "fix-sch-group-move-smashed": [SCH, "GRID MM;", "SMASH R6;",
                                   "GROUP (-200 -200) (300 -200) (300 300) (-200 300) (-200 -200);",
                                   "MOVE (> 0 0) (5.08 5.08);"],
    "pattern-part": [SCH, "GRID MM;", "PATTERN LINEAR 2 10 mm 0 mm (88.9 162.56) (60 120);"],
    "sch-copy-group": [SCH, "GRID MM;", "GROUP (112 100) (117 100) (117 103) (>112 103);",
                       "COPY (>114.3 101.6) (152.4 50.8);"],
    "sch-copy-part": [SCH, "GRID MM;", "COPY (114.3 101.6) (152.4 55.88);"],
    "sch-cut-paste": [SCH, "GRID MM;", "GROUP (112 100) (117 100) (117 103) (>112 103);", "CUT (114.3 101.6);",
                      "PASTE (152.4 50.8);"],
    "sch-delete": [SCH, "GRID MM;", "DELETE R7;", "DELETE (31.75 104.14);"],
    "sch-group-move": [SCH, "GRID MM;", "GROUP (105 70) (145 70) (145 110) (>105 110);",
                       "MOVE (>120 90) (125 90);"],
    "sch-label-two": [SCH, "GRID MM;", "LABEL (119.38 96.52) (116.84 101.6) (121.92 101.6);"],
    "sch-mirror": [SCH, "GRID MM;", "MIRROR R1;"],
    "sch-miter-net": [SCH, "GRID MM;", "MITER 2.54;", "SET WIRE_BEND 0;", "NET (300 150) (310 160);"],
    "sch-move-click": [SCH, "GRID MM;", "MOVE (114.3 101.6) (114.3 96.52);"],
    "sch-move-junction": [SCH, "GRID MM;", "MOVE (35.56 58.42) (38.1 60.96);"],
    "sch-move-name": [SCH, "GRID MM;", "MOVE R1 (101.6 101.6);"],
    "sch-move-netwire-end": [SCH, "GRID MM;", "MOVE (116.84 15.24) (116.84 12.7);"],
    "sch-move-netwire-mid": [SCH, "GRID MM;", "MOVE (127 15.24) (127 12.7);"],
    "sch-name-net-opt1": [SCH, "GRID MM;", "SET CONFIRM OPT1;", "NAME 'XCLK' (134.62 93.98);"],
    "sch-name-net-opt2": [SCH, "GRID MM;", "SET CONFIRM OPT2;", "NAME 'XCLK' (134.62 93.98);"],
    "sch-name-net-yes": [SCH, "GRID MM;", "SET CONFIRM YES;", "NAME 'XCLK' (134.62 93.98);"],
    "sch-name-part": [SCH, "GRID MM;", "NAME 'R1' 'RX1';"],
    "sch-net-cross-own": [SCH, "# known: a NET leg along a wire of its own net, Eagle merges the overlap",
                          "GRID MM;", "NET (127 15.24) (132.08 20.32) (134.62 12.7);"],
    "sch-paste-file": [SCH, "GRID MM;", "PASTE '%WORK%/synth-base.sch';"],
    "sch-paste-file-offset": [SCH, "# file: beagle-test.lbr", "GRID MM;", "PASTE 100 '%WORK%/synth-base.sch';"],
    "sch-reposition": [SCH, "GRID MM;", "MOVE (208.28 122.555) (215 130);", "REPOSITION (203.2 116.84);"],
    "sch-reposition-moved": [SCH, "GRID MM;", "MOVE (208.28 122.555) (215 130);"],
    "sch-rotate": [SCH, "GRID MM;", "ROTATE 'R1';", "ROTATE R90 (251.46 154.94);"],
    "sch-smash": [SCH, "GRID MM;", "SMASH (S 114.3 101.6);", "SMASH (114.3 101.6);"],
    "sch-smash-rot": [SCH, "GRID MM;", "SMASH (S 251.46 154.94);", "SMASH (251.46 154.94);"],
    "sch-update-synth": [SCH, "# file: synth-edit/synth-parts.lbr", "UPDATE '%WORK%/synth-edit/synth-parts.lbr';"],
    "sch-value": [SCH, "GRID MM;", "VALUE 'R1' '22k';", "VALUE 47k (251.46 154.94);"],
    # --- airwires with ground pours ---
    "air-delvia": [BRD, "# accept: Error",
                   "# error: Deleting this object might cause the signal to be split into more than two segments.",
                   "# A ground via under the pour: Eagle refuses to split GND (polygons do not",
                   "# hold it together until RATSNEST).", "GRID MM;", "DELETE (38 63);"],
    "air-linegnd": [BRD, "GRID MM;", "LAYER 1;", "SET WIRE_BEND 2;", "LINE (75.8 59) (78 56);"],
    "air-movegnd": [BRD, "GRID MM;", "MOVE C7 (70 55);"],
    "air-ripup-linegnd": [BRD, "GRID MM;", "RIPUP @;", "LAYER 1;", "SET WIRE_BEND 2;", "LINE (75.8 59) (78 56);"],
    "air-ripup-linevcc": [BRD, "GRID MM;", "RIPUP @;", "LAYER 1;", "SET WIRE_BEND 2;", "LINE (25.08 45) (30 45);"],
    # --- library ---
    "lbr-synth-edit": ["# base: synth-parts.lbr", "GRID MM;", "EDIT CTRL16.sym;", "MOVE (-12.7 0) (-15.24 0);",
                       "CHANGE DIRECTION OUT (12.7 10.16);", "EDIT DIL14.pac;", "CHANGE DRILL 1 (-7.62 -3.81);",
                       "MOVE (-5.08 -3.81) (-5.08 -5.08);", "EDIT CTRL16.dev;", "PREFIX 'IC';",
                       "ATTRIBUTE MPN 'CTRL-16B';"],
}

def main():
    n = 0
    for name, lines in SYN.items():
        write("synth-" + name, lines)
        n += 1
    print("%d cases" % n)


def write(name, lines):
    with open(os.path.join(CASES, name + ".scr"), "w", encoding="utf-8", newline="\n") as fp:
        fp.write("\n".join(lines) + "\n")


if __name__ == "__main__":
    main()
