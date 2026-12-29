"""Capture the dialog each command opens in Eagle 9.6.1 (refharness ui):
its controls (every tab) and pictures, under eagle-ui/all/<name>/ (see
tools/pybeagle/captures.py).

    python tools/refharness/uisteps/capture.py [name ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

BASE = objects.BASE
OUT = os.path.join(objects.UI, "all")

DIALOG = ["waitnew", "dump dialog.txt", "snap dialog.png", "tabs tab"]

# Points on the drawings (mm): a net wire; a bus of a schematic; an edge of
# a polygon; the board's R1; a power gate to delete and a gate of its part;
# a segment of a net of several, without a label; a net of one segment.
P = objects.pick("capture points", {
    "net": (171.45, 99.06), "bus": ("{base}.sch", (177.8, 71.12)), "polyedge": (96, 73.5), "r1": (20, 45),
    "power gate": (101.6, 132.08), "gate": (172.72, 157.48), "segment": (114.3, 160.02), "one segment": (207, 132.08)})


def at(name):
    x, y = P[name][1] if name == "bus" else P[name]
    return "(%g %g)" % (x, y)


# name: (drawing, commands typed in turn, the last one opening the dialog;
# or a list of raw steps, "@dialog" capturing the next new window)
CASES = {
    # Properties of a net wire (its Net Class "..." and Allocation), a
    # bus wire (Alias, the nets), a polygon's edge.
    "sch-info-net": ("{base}.sch", ["GRID MM", "INFO " + at("net")]),
    "sch-info-bus": (P["bus"][0], ["GRID MM", "INFO " + at("bus")]),
    "sch-info-netclass": ("{base}.sch", ["mark", "click Edit:", "type GRID MM;", "key enter", "sleep 1500",
                                             "click Edit:", "type INFO " + at("net"), "key enter", "waitnew",
                                             "sleep 800", "mark", "click Button:...", "@dialog"]),
    "brd-info-polyedge": ("{base}.brd", ["GRID MM", "INFO " + at("polyedge")]),
    # Global Attributes' Change on an attribute (ATTRIBUTE * typed first),
    # and the library Edit dialog's Import... on its Symbols tab.
    "sch-globalattr-change": ("{base}.sch", ["mark", "click Edit:", "type ATTRIBUTE * REV '3';", "key enter",
                                                 "sleep 1500", "mark", "click MenuItem:Edit Alt+E", "sleep 700"]
                              + ["key down"] * 26 + ["key enter", "sleep 2000", "trynew", "dump ga.txt",
                                                     "snap ga.png", "click TreeItem:REV", "sleep 500", "mark",
                                                     "click Button:Change Alt+C", "sleep 1500", "@dialog"]),
    "lbr-edit-import-sym": ("beagle-test.lbr", ["mark", "click Edit:", "type EDIT", "key enter", "sleep 2000",
                                                "trynew", "dump edit.txt", "click TabItem:Symbols", "sleep 700",
                                                "dump edit-sym.txt", "mark", "click Button:Import...",
                                                "sleep 1500", "@dialog"]),
    # The same, a library opened in the browser and its first entry picked.
    "lbr-edit-import-sym2": ("beagle-test.lbr", ["mark", "click Edit:", "type EDIT", "key enter", "sleep 2000",
                                                 "trynew", "click TabItem:Symbols", "sleep 700", "mark",
                                                 "click Button:Import...", "sleep 2500", "trynew",
                                                 "click TreeItem:74xx-us", "sleep 500", "key right", "sleep 1500",
                                                 "key down", "sleep 1500", "dump open.txt", "snap open.png"]),
    "brd-display": ("{base}.brd", ["DISPLAY"]),
    "brd-set": ("{base}.brd", ["SET"]),
    "brd-assign": ("{base}.brd", ["ASSIGN"]),
    "brd-print": ("{base}.brd", ["PRINT"]),
    "brd-add": ("{base}.brd", ["ADD"]),
    "brd-replace": ("{base}.brd", ["REPLACE"]),
    "brd-variant": ("{base}.brd", ["VARIANT"]),
    "brd-info": ("{base}.brd", ["INFO R1"]),
    "brd-error": ("{base}.brd", ["FOO"]),
    "brd-name": ("{base}.brd", ["GRID MM", "NAME " + at("r1")]),
    "brd-value": ("{base}.brd", ["GRID MM", "VALUE " + at("r1")]),
    "sch-display": ("{base}.sch", ["DISPLAY"]),
    "sch-add": ("{base}.sch", ["ADD"]),
    "sch-erc": ("{base}.sch", ["ERC"]),
    "sch-info": ("{base}.sch", ["INFO R1"]),
    "sch-replace": ("{base}.sch", ["REPLACE"]),
    "sch-print": ("{base}.sch", ["PRINT"]),
    "sch-variant": ("{base}.sch", ["VARIANT"]),
    "sch-invoke": ("{base}.sch", ["GRID MM", "DELETE " + at("power gate"), "INVOKE " + at("gate")]),
    "sch-text": ("{base}.sch", ["TEXT"]),
    "lbr-connect": ("beagle-test.lbr", ["EDIT R.dev", "CONNECT"]),
    "lbr-add": ("beagle-test.lbr", ["EDIT R.dev", "ADD"]),
    "lbr-technology": ("beagle-test.lbr", ["EDIT R.dev", "TECHNOLOGY"]),
    "lbr-package": ("beagle-test.lbr", ["EDIT R.dev", "PACKAGE"]),
    "lbr-smdarray": ("beagle-test.lbr", ["EDIT R0805.pac", "SMDARRAY"]),
    "lbr-padarray": ("beagle-test.lbr", ["EDIT R0805.pac", "PADARRAY"]),
    "lbr-pinarray": ("beagle-test.lbr", ["EDIT R.sym", "PINARRAY"]),
    # Import... in Create new package variant: what it opens.
    "lbr-package-import": ("beagle-test.lbr", ["mark", "click Edit:", "type EDIT R.dev;", "key enter", "sleep 1500",
                                               "click Edit:", "type PACKAGE", "key enter", "waitnew", "sleep 1000",
                                               "mark", "click Button:Import...", "@dialog"]),
    "lbr-attribute": ("beagle-test.lbr", ["EDIT R.dev", "ATTRIBUTE"]),
    "sch-board": ("{base}.sch", ["BOARD"]),
    "sch-name-net": ("{base}.sch", ["GRID MM", "NAME " + at("segment")]),
    "sch-name-net1": ("{base}.sch", ["GRID MM", "NAME " + at("one segment")]),
    "sch-supply": ("{base}.sch", ["GRID MM", "NET (299.72 0) (309.88 0)",
                                      "USE '%s'" % os.path.join(BASE, "beagle-test.lbr").replace("\\", "/"),
                                      "ADD GND@beagle-test (309.88 -2.54)"]),
    "sch-name-join": ("{base}.sch", ["GRID MM", "NAME 'GND' " + at("segment")]),
    "sch-name-join-ok": ("{base}.sch", ["mark", "click Edit:", "type GRID MM;", "key enter", "sleep 1500",
                                            "click Edit:", "type NAME 'GND' " + at("segment"), "key enter", "waitnew",
                                            "mark", "click Button:OK", "@dialog"]),
    "sch-name-net1-typed": ("{base}.sch", ["GRID MM", "NAME 'FOO' " + at("one segment")]),
    "sch-export-again": ("{base}.sch", ["EXPORT NETLIST %s" % os.path.join(OUT, "sch-export-again", "net.txt").replace("\\", "/")] * 2),
    "sch-remove-sheet": ("{base}.sch", ["REMOVE .s1"]),
    "brd-cam": ("{base}.brd", ["mark", "click Button:CAM Processor", "@dialog"]),
    "brd-cam-gerber": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                          "click TreeItem:Top Copper", "sleep 1000", "dump dialog.txt", "snap dialog.png"]),
    "brd-cam-gerber-group": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                                "click TreeItem:Gerber", "sleep 1000", "dump dialog.txt", "snap dialog.png"]),
    "brd-cam-drill": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                         "click TreeItem:Auto Drill", "sleep 1000", "dump dialog.txt", "snap dialog.png"]),
    "brd-cam-pnp": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                       "click TreeItem:Pick and Place", "sleep 1000", "dump dialog.txt", "snap dialog.png"]),
    "brd-cam-profile": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                           "click TreeItem:Profile", "sleep 1000", "dump dialog.txt", "snap dialog.png"]),
    "brd-cam-legacy": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                          "click TreeItem:Legacy", "sleep 1000", "dump dialog.txt", "snap dialog.png"]),
    "brd-cam-drawings": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                            "click TreeItem:Drawings", "sleep 1000", "dump dialog.txt", "snap dialog.png"]),
    "brd-cam-drill-group": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                               "click TreeItem:Drill", "sleep 1000", "dump dialog.txt", "snap dialog.png"]),
    "brd-cam-assembly": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                            "click TreeItem:Assembly", "sleep 1000", "dump dialog.txt", "snap dialog.png"]),
    "brd-assign-new": ("{base}.brd", ["mark", "click Edit:", "type ASSIGN", "key enter", "waitnew", "sleep 1000",
                                          "mark", "click Button:New", "@dialog"]),
    "brd-assign-change": ("{base}.brd", ["mark", "click Edit:", "type ASSIGN", "key enter", "waitnew", "sleep 1000",
                                             "mark", "click Button:Change", "@dialog"]),
    "sch-variant2": ("{base}.sch", ["VARIANT +V1", "VARIANT V1 C1 NOPOPULATE", "VARIANT"]),
    "sch-variant-new": ("{base}.sch", ["mark", "click Edit:", "type VARIANT", "key enter", "waitnew", "sleep 1000",
                                           "mark", "click Button:New...", "@dialog"]),
    "sch-variant-rename": ("{base}.sch", ["mark", "click Edit:", "type VARIANT +V1;", "key enter", "sleep 1500",
                                              "click Edit:", "type VARIANT", "key enter", "waitnew", "sleep 1000",
                                              "click DataItem:1#2", "sleep 500", "mark", "click Button:Rename...", "@dialog"]),
    "lbr-attribute-new": ("beagle-test.lbr", ["mark", "click Edit:", "type EDIT R.dev;", "key enter", "sleep 1500",
                                             "click Edit:", "type ATTRIBUTE", "key enter", "waitnew", "sleep 1000",
                                             "mark", "click Button:New", "@dialog"]),
    "brd-grid": ("{base}.brd", ["mark", "click MenuItem:Grid", "@dialog"]),
    # Output type "Gerber RS-274X with comments" (the third), then Save
    # Job...: its value in the job file.
    "brd-cam-comments": ("{base}.brd", ["mark", "click Button:CAM Processor", "waitnew", "sleep 1500",
                                            "click TreeItem:Gerber", "sleep 1000", "click ComboBox:Options Down",
                                            "sleep 700", "key down", "key enter", "sleep 800", "dump dialog.txt",
                                            "snap dialog.png", "click TreeItem:Gerber", "sleep 800", "mark", "mouse click MenuItem:Save 0.5 0.5", "sleep 1500",
                                            "menudump menu.txt", "key down", "key enter", "sleep 1500", "wait Eagle",
                                            "sleep 800", "dump save.txt",
                                            "set Edit:File name: = " + os.path.join(OUT, "brd-cam-comments", "comments.cam"),
                                            "key enter", "sleep 2000", "closenew"]),
}


def steps(cmds):
    out = ["wait  - ", "activate"]
    if cmds and cmds[0] == "mark":
        for c in cmds:
            out += DIALOG if c == "@dialog" else [c]
        return "\n".join(out) + "\n"
    for c in cmds[:-1]:
        out += ["click Edit:", "type %s;" % c, "key enter", "sleep 1500"]
    out += ["click Edit:", "mark", "type " + cmds[-1], "key enter"] + DIALOG
    return "\n".join(out) + "\n"


def main(names):
    for name in names or sorted(CASES):
        drawing, cmds = CASES[name]
        drawing = objects.ref(drawing)
        d = objects.outdir(drawing, "all", name)
        os.makedirs(d, exist_ok=True)
        f = os.path.join(d, os.path.basename(drawing))
        shutil.copy(drawing, f)
        sf = os.path.join(d, "steps.txt")
        with open(sf, "w") as fh:
            fh.write(steps(cmds))
        r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d,
                            "-timeout", "90s", "--", f], capture_output=True, text=True)
        lines = [l for l in (r.stdout + r.stderr).splitlines() if "new window" in l or "error" in l]
        print(name, "|", "; ".join(lines))


if __name__ == "__main__":
    main(sys.argv[1:])
