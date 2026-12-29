"""Eagle 9.6.1's parameter toolbar modes that no typed command reaches
(refharness ui): each case starts a command on the pair's routed board,
clicks a mode in the parameter toolbar, clicks an object and saves; what
the mode did is the difference to the drawing before. Output under
eagle-ui/modes/<case>/ (after.brd), modes.md.

    python tools/refharness/uisteps/modes.py [case ...]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import tools  # noqa: E402

OUT = os.path.join(objects.UI, "modes")
SRC = objects.SOURCES["brd"]
CMDLINE = objects.CMDLINE
# A GND track, a GND via where tracks end.
WIRE, VIA = objects.WIRE, objects.VIA
NAME = os.path.basename(SRC)
# The parts the cases click: a large one, a resistor, a small one, one with
# many pads, another; two parts with tracks between them; in the schematic
# a part with technologies and one with package variants. (Of the cases,
# repos-r5-* click RES, repos-c9-* CAP, repos-p1 MANY, repos-u3 OTHER.)
BIG, CAP = objects.BIG[1], objects.CAP[1]
RES, MANY, OTHER, FROM, TO, TECH, PACK = objects.pick("modes parts", (
    (20, 45), (40, 40), (31, 72), (40, 40), (60, 10), (172.72, 157.48), (81.28, 152.4)))
# name: (command, toolbar control or None, where, clicks)
CASES = {
    "ripup-trace": ("RIPUP", "CheckBox:Trace, via, or polygon", WIRE, 1),
    "ripup-trace-via": ("RIPUP", "CheckBox:Trace, via, or polygon", VIA, 1),
    "ripup-connected": ("RIPUP", "CheckBox:Connected copper", WIRE, 1),
    "ripup-connected-layer": ("RIPUP", "CheckBox:Connected copper On Same Layer", WIRE, 1),
    "ripup-signal": ("RIPUP", "CheckBox:Signal", WIRE, 1),
    "ripup-between": ("RIPUP", "CheckBox:Between components", WIRE, 1),
    "ripup-all": ("RIPUP", "CheckBox:All signal", WIRE, 1),
    "ripup-polygons": ("RIPUP", "CheckBox:All visible polygons", WIRE, 1),
    "fanout": ("FANOUT", None, BIG, 1),
    "fanout-violations": ("FANOUT", "CheckBox:Allow Violations", BIG, 1),
}


# Eagle's nRF example.
NRF = objects.ref("testdata/golden/autodesk/eagle-9.6.1/examples/projects/examples/nordic/nRF52832_MCU.brd")
PAIRBRD = objects.ref("pair.brd")
FANOUTBRD = objects.ref("fanout.brd")
BGA180 = objects.ref("bga180.brd")
SCH = objects.ref("{base}.sch")


def at(x, y, button="click"):
    """Centre the view on (x y) mm and click there."""
    return [CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1000",
            "mouse %s largest:Custom 0.5 0.5" % button, "sleep 1500"]


def typed(cmd):
    return [CMDLINE, "type " + cmd, "key enter", "sleep 1000"]


# RIPUP; with its question answered Yes (SET CONFIRM does not answer it for
# commands typed in the GUI).
RIPALL = typed("RIPUP;") + ["trynew Warning", "click Button:Yes", "sleep 2000", "wait Board", "mark"]

def frac(x, y):
    """Canvas fractions of a point with the view WINDOW (39.915 17.5)
    (50.085 22.5) (the canvas's aspect)."""
    return (x - 39.915) / 10.17, (22.5 - y) / 5


def mouse_route(path, clicks):
    """Mouse moves along path, clicking at the points in clicks."""
    out = []
    for x, y in path:
        fx, fy = frac(x, y)
        out += ["mouse move largest:Custom %.4f %.4f" % (fx, fy), "sleep 300"]
        if (x, y) in clicks:
            out += ["mouse click largest:Custom %.4f %.4f" % (fx, fy), "sleep 600"]
    return out


# Cases as step lists: name: (drawing, window title, steps after the
# setup, whether to WRITE).
STEPCASES = {
    "ripup-between": (SRC, "Board", typed("RIPUP") + ["click CheckBox:Between components", "sleep 800",
                                                       "dump mode.txt"] + at(*FROM) + ["dump click1.txt"]
                      + at(*TO) + ["dump click2.txt"], True),
    "ripup-polygons": (NRF, "Board", typed("RIPUP") + ["click CheckBox:All visible polygons", "sleep 1500",
                                                       "dump mode.txt"] + at(37.34, 11.4) + ["dump click1.txt"], True),
    "fanout-smd": (NRF, "Board", typed("FANOUT") + at(37.34, 11.4) + ["dump click1.txt"], True),
    "fanout-smd-violations": (NRF, "Board", typed("FANOUT") + ["click CheckBox:Allow Violations", "sleep 800",
                                                               "dump mode.txt"] + at(37.34, 11.4)
                              + ["dump click1.txt"], True),
    "fanout-free": (NRF, "Board", RIPALL + typed("FANOUT U1;") + ["sleep 3000", "dump click1.txt"], True),
    "fanout-free-violations": (NRF, "Board", RIPALL + typed("FANOUT")
                               + ["click CheckBox:Allow Violations", "sleep 800", "dump mode.txt"]
                               + typed("U1;") + ["sleep 3000", "dump click1.txt"], True),
    "fanout-c9": (NRF, "Board", RIPALL + typed("FANOUT C9;") + ["sleep 3000", "dump click1.txt"], True),
    "fanout-c9-violations": (NRF, "Board", RIPALL + typed("FANOUT")
                             + ["click CheckBox:Allow Violations", "sleep 800", "dump mode.txt"]
                             + typed("C9;") + ["sleep 3000", "dump click1.txt"], True),
    "repos-name-tl": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Name",
                                                         "sleep 800", "click CheckBox:Top-left", "sleep 800",
                                                         "dump mode.txt"] + at(*BIG) + ["dump click1.txt"], True),
    "repos-value-br": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Value",
                                                          "sleep 800", "click CheckBox:Bottom-right", "sleep 800",
                                                          "dump mode.txt"] + at(*BIG) + ["dump click1.txt"],
                       True),
    "repos-both-mc": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800",
                                                         "click ListItem:Name & Value", "sleep 800",
                                                         "click CheckBox:Middle-center", "sleep 800", "dump mode.txt"]
                      + at(*BIG) + ["dump click1.txt"], True),
    "repos-both-tl": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Name & Value",
                    "sleep 800", "click CheckBox:Top-left", "sleep 800", "dump mode.txt"] + at(*BIG)
                    + ["dump click1.txt"], True),
    "repos-both-br": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Name & Value",
                    "sleep 800", "click CheckBox:Bottom-right", "sleep 800", "dump mode.txt"] + at(*BIG)
                    + ["dump click1.txt"], True),
    "repos-name-ml": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Name",
                    "sleep 800", "click CheckBox:Middle-left", "sleep 800", "dump mode.txt"] + at(*BIG)
                    + ["dump click1.txt"], True),
    "repos-value-mc": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Value",
                    "sleep 800", "click CheckBox:Middle-center", "sleep 800", "dump mode.txt"] + at(*BIG)
                    + ["dump click1.txt"], True),
    "repos-name-tm": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Name",
                    "sleep 800", "click CheckBox:Top-middle", "sleep 800", "dump mode.txt"] + at(*BIG)
                    + ["dump click1.txt"], True),
    "repos-value-mr": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Value",
                    "sleep 800", "click CheckBox:Middle-right", "sleep 800", "dump mode.txt"] + at(*BIG)
                    + ["dump click1.txt"], True),
    "repos-both-ml": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Name & Value",
                    "sleep 800", "click CheckBox:Middle-left", "sleep 800", "dump mode.txt"] + at(*BIG)
                    + ["dump click1.txt"], True),
    "repos-r5-tl": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Name",
                    "sleep 800", "click CheckBox:Top-left", "sleep 800", "dump mode.txt"] + at(*RES)
                    + ["dump click1.txt"], True),
    "repos-r5-br": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Value",
                    "sleep 800", "click CheckBox:Bottom-right", "sleep 800", "dump mode.txt"] + at(*RES)
                    + ["dump click1.txt"], True),
    "repos-c9-tl": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Name",
                    "sleep 800", "click CheckBox:Top-left", "sleep 800", "dump mode.txt"] + at(*CAP)
                    + ["dump click1.txt"], True),
    "repos-c9-br": (SRC, "Board", typed("REPOSITION") + ["click ComboBox:#2", "sleep 800", "click ListItem:Value",
                    "sleep 800", "click CheckBox:Bottom-right", "sleep 800", "dump mode.txt"] + at(*CAP)
                    + ["dump click1.txt"], True),
    "repos-p1": (SRC, "Board", typed("REPOSITION") + at(*MANY) + ["dump click1.txt"], True),
    "repos-u3": (SRC, "Board", typed("REPOSITION") + at(*OTHER) + ["dump click1.txt"], True),
    "fanout-bga": (NRF, "Board", typed("FANOUT") + ["click CheckBox:BGA Autorouter", "sleep 800", "dump mode.txt"]
                   + at(37.34, 11.4) + ["dump click1.txt"], True),
    "repos-default": (SRC, "Board", typed("REPOSITION") + at(*BIG) + ["dump click1.txt"], True),
    "repos-topleft": (SRC, "Board", typed("REPOSITION") + ["click CheckBox:Top-left", "sleep 800", "dump mode.txt"]
                      + at(*BIG) + ["dump click1.txt"], True),
    "lock-layer": (SRC, "Board", typed("LAYER 1;") + typed("LOCK") + ["click Button:Lock current layer", "sleep 1500",
                                                                     "dump mode.txt"], True),
    "route-radius": (PAIRBRD, "Board", typed("SET WIRE_BEND 1;") + typed("ROUTE")
                     + ["set Edit:#4 = 1", "key enter", "sleep 800", "dump mode.txt"]
                     + typed("(40.95 20) (45 25) (49.05 20);"), True),
    "variations-pkg": (SCH, "Schematic", typed("CHANGE PACKAGE") + at(*PACK)
                       + ["trynew Change", "dump before.txt", "click CheckBox:Show all device variations", "sleep 1500",
                          "dump after.txt", "snap after.png", "closenew dialog-closed.txt", "wait Schematic", "mark"],
                       False),
    "variations-tech": (SCH, "Schematic", typed("TECHNOLOGY") + at(*TECH)
                        + ["trynew Change", "dump before.txt", "click CheckBox:Show all device variations",
                           "sleep 1500", "dump after.txt", "snap after.png", "closenew dialog-closed.txt",
                           "wait Schematic", "mark"], False),
    "push-track": (PAIRBRD, "Board", typed("SET WIRE_BEND 2;") + typed("LAYER 1;") + typed("LINE 'TR' 0.1524 (45 18) (45 22);") + typed("ROUTE")
                    + ["click CheckBox:Push Obstacles", "sleep 800", "dump mode.txt"]
                    + typed("(40.95 20) (49.05 20);") + ["sleep 2000", "dump click1.txt"], True),
    "push-parallel": (PAIRBRD, "Board", typed("SET WIRE_BEND 2;") + typed("LAYER 1;") + typed("LINE 'TR' 0.1524 (42 20.3) (48 20.3);") + typed("ROUTE")
                    + ["click CheckBox:Push Obstacles", "sleep 800", "dump mode.txt"]
                    + typed("(40.95 20) (49.05 20);") + ["sleep 2000", "dump click1.txt"], True),
    "push-via": (PAIRBRD, "Board", typed("SET WIRE_BEND 2;") + typed("VIA 'OBST' (45 20);") + typed("ROUTE")
                    + ["click CheckBox:Push Obstacles", "sleep 800", "dump mode.txt"]
                    + typed("(40.95 20) (49.05 20);") + ["sleep 2000", "dump click1.txt"], True),
    "push-longtrack": (PAIRBRD, "Board", typed("SET WIRE_BEND 2;") + typed("LAYER 1;") + typed("LINE 'TR' 0.1524 (45 5) (45 35);") + typed("ROUTE")
                    + ["click CheckBox:Push Obstacles", "sleep 800", "dump mode.txt"]
                    + typed("(40.95 20) (49.05 20);") + ["sleep 2000", "dump click1.txt"], True),
    "pushm-track": (PAIRBRD, "Board", typed("SET WIRE_BEND 2;") + typed("LAYER 1;") + typed("LINE 'TR' 0.1524 (45 18) (45 22);") + typed("WINDOW (45mm 20mm);") + typed("ROUTE")
                    + ["click CheckBox:Push Obstacles", "sleep 800", "dump mode.txt"] + ["mouse click largest:Custom 0.36 0.5", "sleep 800",
                    "mouse move largest:Custom 0.43 0.5", "sleep 300", "mouse move largest:Custom 0.5 0.5", "sleep 300",
                    "mouse move largest:Custom 0.57 0.5", "sleep 300", "mouse move largest:Custom 0.64 0.5", "sleep 800",
                    "mouse click largest:Custom 0.64 0.5", "sleep 1500", "dump click1.txt", "snap route.png"], True),
    "walkm-track": (PAIRBRD, "Board", typed("SET WIRE_BEND 2;") + typed("LAYER 1;") + typed("LINE 'TR' 0.1524 (45 18) (45 22);") + typed("WINDOW (45mm 20mm);") + typed("ROUTE")
                    + ["click CheckBox:Walkaround Obstacles", "sleep 800", "dump mode.txt"] + ["mouse click largest:Custom 0.36 0.5", "sleep 800",
                    "mouse move largest:Custom 0.43 0.5", "sleep 300", "mouse move largest:Custom 0.5 0.5", "sleep 300",
                    "mouse move largest:Custom 0.57 0.5", "sleep 300", "mouse move largest:Custom 0.64 0.5", "sleep 800",
                    "mouse click largest:Custom 0.64 0.5", "sleep 1500", "dump click1.txt", "snap route.png"], True),
    "pushm-parallel": (PAIRBRD, "Board", typed("SET WIRE_BEND 2;") + typed("LAYER 1;") + typed("LINE 'TR' 0.1524 (42 20.3) (48 20.3);") + typed("WINDOW (45mm 20mm);") + typed("ROUTE")
                    + ["click CheckBox:Push Obstacles", "sleep 800", "dump mode.txt"] + ["mouse click largest:Custom 0.36 0.5", "sleep 800",
                    "mouse move largest:Custom 0.43 0.5", "sleep 300", "mouse move largest:Custom 0.5 0.5", "sleep 300",
                    "mouse move largest:Custom 0.57 0.5", "sleep 300", "mouse move largest:Custom 0.64 0.5", "sleep 800",
                    "mouse click largest:Custom 0.64 0.5", "sleep 1500", "dump click1.txt", "snap route.png"], True),
    "push-signal": (PAIRBRD, "Board", typed("SET WIRE_BEND 2;") + typed("LAYER 1;")
                    + typed("ROUTE (27.62 16.19) (27.62 21.5) (52 21.5) (50.95 20);") + typed("ROUTE")
                    + ["click CheckBox:Push Obstacles", "sleep 800", "dump mode.txt"]
                    + typed("(40.95 20) (45 21.5) (49.05 20);") + ["sleep 2000", "dump click1.txt"], True),
    "pushm-signal": (PAIRBRD, "Board", typed("SET WIRE_BEND 2;") + typed("LAYER 1;")
                     + typed("ROUTE (27.62 16.19) (27.62 21.5) (52 21.5) (50.95 20);")
                     + typed("WINDOW (39.915mm 17.5mm) (50.085mm 22.5mm);") + typed("ROUTE")
                     + ["click CheckBox:Push Obstacles", "sleep 800", "dump mode.txt"]
                     + mouse_route([(40.95, 20), (42, 20.5), (43.5, 21.2), (44.45, 21.59), (45.72, 21.9),
                                    (46.99, 21.9)], [(40.95, 20), (46.99, 21.9)])
                     + ["sleep 2000", "dump click1.txt", "snap route.png"], True),
    "bga-u2": (FANOUTBRD, "Board", typed("FANOUT")
               + ["click CheckBox:BGA Autorouter", "sleep 1500", "trynew BGA", "dump bga.txt", "snap bga.png",
                  "tabs bgatab", "click Button:OK", "sleep 1500", "wait Board", "mark", "dump mode.txt"]
               + at(60, 50) + ["sleep 5000", "dump click1.txt", "snap after.png"], True),
    "bga-edit": (FANOUTBRD, "Board", typed("FANOUT")
                + ["dump mode.txt", "click CheckBox:BGA Autorouter", "sleep 1500", "trynew BGA", "click Button:>>", "sleep 800",
                   "dump bga.txt", "snap bga.png", "mark", "click Button:Edit BGA", "sleep 2000", "trynew Edit",
                   "dump edit.txt", "snap edit.png"], True),
    "bga-edit2": (FANOUTBRD, "Board", typed("FANOUT")
                 + ["click CheckBox:BGA Autorouter", "sleep 1500", "trynew BGA", "click Button:>>", "sleep 800",
                    "mark", "click Button:Edit BGA", "sleep 2000", "trynew Edit", "click TreeItem:S1", "mark",
                    "click Button:Edit", "sleep 2000", "trynew Edit", "dump row.txt", "snap row.png"], True),
    "bga-layers": (FANOUTBRD, "Board", typed("FANOUT")
                   + ["click CheckBox:BGA Autorouter", "sleep 1500", "trynew BGA", "click Button:>>", "sleep 800",
                      "mark", "click Button:Edit BGA", "sleep 2000", "trynew Edit", "click TreeItem:S1",
                      "click CheckBox:Micro vias enabled", "sleep 500", "mark", "click Button:Edit", "sleep 2000",
                      "trynew Layers", "click TreeItem:Top", "sleep 500", "dump layers.txt", "click Button:OK",
                      "sleep 1500", "wait Edit", "dump edited.txt", "snap edited.png", "click Button:OK",
                      "sleep 1500", "wait BGA", "dump settings.txt", "click Button:OK", "sleep 5000",
                      "wait Board", "dump mode.txt"], True),
    "bga-180": (BGA180, "Board", typed("FANOUT")
                + ["click CheckBox:BGA Autorouter", "sleep 1500", "trynew BGA", "dump bga.txt", "snap bga.png",
                   "mark", "click Button:Edit BGA", "sleep 2000", "trynew Edit", "dump edit.txt", "snap edit.png"],
                False),
    "bga-run": (FANOUTBRD, "Board", typed("FANOUT")
                + ["click CheckBox:BGA Autorouter", "sleep 1500", "trynew BGA", "click Button:>>", "sleep 800",
                   "click Button:OK", "sleep 30000", "wait Board", "dump mode.txt", "sleep 60000", "dump mode2.txt", "snap after.png"], True),
    "technology": (SCH, "Schematic", typed("TECHNOLOGY") + at(*TECH)
                   + ["dump click1.txt", "trynew Change", "dump dialog.txt", "snap dialog.png",
                      "closenew dialog-closed.txt", "wait Schematic", "mark"], False),
}


def capture_steps(case):
    path, title, acts, write = STEPCASES[case]
    if not os.path.exists(path):
        print(case, "skipped: no", path)
        return
    d = objects.outdir(path, "modes", case)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    name = os.path.basename(path)
    shutil.copy(path, os.path.join(d, name))
    steps = ["wait " + title, "mark", "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 800",
             CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800", CMDLINE, "type WINDOW 8;", "key enter",
             "sleep 800", "dump sel.txt"] + acts
    steps += ["trynew Error", "dump dialog.txt", "snap dialog.png", "closenew dialog-closed.txt",
              "wait " + title, "mark", "key esc", "key esc", "sleep 400"]
    if write:
        steps += [CMDLINE, "type WRITE;", "key enter", "sleep 2000", "closenew write-closed.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "400s", "--", os.path.join(d, name)],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


def capture(case):
    cmd, control, (x, y), clicks = CASES[case]
    d = os.path.join(OUT, case)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    shutil.copy(SRC, os.path.join(d, NAME))
    steps = ["wait Board", "mark", "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 800",
             CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800", CMDLINE, "type WINDOW 8;", "key enter", "sleep 800",
             CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1000",
             CMDLINE, "type " + cmd, "key enter", "sleep 1000", "dump sel.txt"]
    if control:
        steps += ["click " + control, "sleep 800", "dump mode.txt"]
    for i in range(clicks):
        steps += ["mouse click largest:Custom 0.5 0.5", "sleep 2000", "dump click%d.txt" % (i + 1)]
    steps += ["trynew Error", "dump dialog.txt", "snap dialog.png", "closenew dialog-closed.txt",
              "wait Board", "mark", "key esc", "key esc", "sleep 400",
              CMDLINE, "type WRITE;", "key enter", "sleep 2000", "closenew write-closed.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--",
                        os.path.join(d, NAME)], capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


def counts(path):
    s = open(path, encoding="utf-8").read()
    sig = s[s.find("<signals>"):s.find("</signals>")]
    return (len(re.findall(r'<wire [^>]*layer="(?:[1-9]|1[0-6])"', sig)), sig.count("<via "),
            len(re.findall(r'<wire [^>]*layer="19"', sig)), sig.count("<polygon"))


def report():
    out = ["# Eagle 9.6.1 parameter toolbar modes (tools/refharness/uisteps/modes.py)", "",
           "Tracks, vias, airwires and polygons in the board's signals before: %s." % (counts(SRC),), ""]
    for case in CASES:
        d = os.path.join(OUT, case)
        f = os.path.join(d, NAME)
        if not os.path.exists(f):
            continue
        st = [tools.status(os.path.join(d, n))[0] for n in ("sel.txt", "mode.txt", "click1.txt")]
        dlg = ""
        if os.path.exists(os.path.join(d, "dialog.txt")):
            dlg = " / ".join(m for m in re.findall(r'^Text "(.*)" ', open(os.path.join(d, "dialog.txt"),
                                                                           encoding="utf-8", errors="replace").read(), re.M) if m.strip())
        out.append("- %s: after %s; prompts %s%s" % (case, counts(f), [s.strip() if s else s for s in st],
                                                   ("; dialog: " + dlg) if dlg else ""))
    open(os.path.join(OUT, "modes.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    for c in sys.argv[1:] or list(CASES) + list(STEPCASES):
        if c in STEPCASES:
            capture_steps(c)
        else:
            capture(c)
    report()
