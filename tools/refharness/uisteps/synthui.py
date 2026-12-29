"""What tools/pybeagle/test_ui.py expects of Eagle 9.6.1, on the synthetic
pair (testdata/parity/base/synth-base.sch/.brd; refharness ui on the
hidden desktop): the Name dialog on nets, CHANGE PACKAGE and TECHNOLOGY's
dialogs, INVOKE's, DELETE's selection question, the ERC and DRC windows
with an approval each, and the step files of the dialogs (Net classes,
DRC, the autorouter). Output under eagle-ui-synth/testui/<case>/ (the
step files' under eagle-ui-synth/<name>/).

    python tools/refharness/uisteps/synthui.py [case ...]
"""
import os
import shutil
import subprocess
import sys

os.environ["BEAGLE_TESTDATA"] = "synth"
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "testui")
HERE = os.path.dirname(os.path.abspath(__file__))
CMDLINE = objects.CMDLINE
SCH = os.path.join(objects.BASE, "synth-base.sch")
BRD = os.path.join(objects.BASE, "synth-base.brd")
C = "largest:Custom"


def typed(cmd, wait=1200):
    return [CMDLINE, "type " + cmd, "key enter", "sleep %d" % wait]


def at(x, y, button="click"):
    """Centre the view on (x y) mm and click there."""
    return typed("WINDOW (%gmm %gmm);" % (x, y), 1000) + ["mouse %s %s 0.5 0.5" % (button, C), "sleep 1500"]


def look(p):
    """The window, the new window (a dialog) by itself and as a picture."""
    return ["sleep 800", "windows", "dump %s.txt" % p, "trynew", "dump %s-new.txt" % p, "snap %s-new.png" % p]


def back(title):
    return ["wait " + title, "activate", "sleep 500"]


S, B = "Schematic", "Board"
# case: (drawing, window title, steps after GRID MM; WINDOW FIT; WINDOW 8)
CASES = {
    # NAME on a segment of +3V3 (three segments, no label); typed with a
    # name another net has; on RST's labelled segment; on N$8 (one
    # segment).
    "name-net": (SCH, S, typed("NAME (114.3mm 160.02mm)", 2000) + look("n1") + ["key esc", "sleep 800"]),
    "name-join": (SCH, S, typed("NAME 'GND' (114.3mm 160.02mm)", 2000) + look("n1") +
                  ["click CheckBox:Place label", "sleep 600", "dump n2.txt", "click Button:OK", "sleep 1500"] +
                  look("n3") + ["click Button:Yes", "sleep 1500"] + back(S) + typed("WRITE;", 2000)),
    "name-label": (SCH, S, typed("NAME (130.81mm 96.52mm)", 2000) + look("n1") + ["key esc", "sleep 800"]),
    "name-one": (SCH, S, typed("NAME (207mm 132.08mm)", 2000) + look("n1") + ["key esc", "sleep 800"]),
    # CHANGE PACKAGE on C2 (C-0805: C's -0603, -0805, -1206); C-1206 and OK.
    "chgpkg": (SCH, S, typed("CHANGE PACKAGE") + at(81.28, 152.4) + look("c1") +
               ["click CheckBox:Show all device variations", "sleep 1200", "dump c2.txt",
                "click CheckBox:Show all device variations", "sleep 1200",
                "click TreeItem:C-1206", "sleep 800", "dump c3.txt", "click Button:OK", "sleep 2000"] +
               back(S) + typed("WRITE;", 2000)),
    # TECHNOLOGY on U3's gate A (74*00: N and D, HC and LV); 74LV00N, OK.
    "technology": (SCH, S, typed("TECHNOLOGY") + at(172.72, 157.48) + look("t1") +
                   ["click CheckBox:Show all device variations", "sleep 1200", "dump t2.txt",
                    "click CheckBox:Show all device variations", "sleep 1200",
                    "click TreeItem:74LV00N", "sleep 800", "dump t3.txt", "click Button:OK", "sleep 2000"] +
                   back(S) + typed("WRITE;", 2000)),
    # INVOKE on U3's gate A after deleting its power gate P.
    "invoke": (SCH, S, typed("DELETE (101.6mm 132.08mm);") + typed("INVOKE (172.72mm 157.48mm)", 2000) + look("i1") +
               ["key esc", "sleep 800"]),
    # DELETE clicked on the GND via by C2, where a track ends: the question;
    # right (next) twice, Esc.
    "select-delete": (BRD, B, typed("WINDOW 4;") + typed("DELETE") + at(38, 63) + look("q1") + back(B) +
                      ["mouse rclick %s 0.5 0.5" % C, "sleep 1200", "dump q2.txt",
                       "mouse rclick %s 0.5 0.5" % C, "sleep 1200", "dump q3.txt", "key esc", "sleep 800",
                       "dump q4.txt"]),
    # The same, right to the via and Yes: deleted, or an error?
    "delete-via": (BRD, B, typed("WINDOW 4;") + typed("DELETE") + at(38, 63) + ["dump v1.txt",
                   "mouse rclick %s 0.5 0.5" % C, "sleep 1200", "dump v2.txt", "mark",
                   "mouse click %s 0.5 0.5" % C, "sleep 2000", "windows", "trynew", "dump v3-new.txt",
                   "snap v3-new.png", "key enter", "sleep 1000"] + back(B) + ["dump v4.txt", "key esc", "sleep 500"] +
                  typed("WRITE;", 2000)),
    # ERC: the window; two warnings approved, the hashes in the file.
    "erc": (SCH, S, typed("ERC;", 4000) + ["windows", "wait ERC", "activate", "sleep 800", "dump e1.txt", "snap e1.png",
                                           "tabs e1"]),
    # DRC's Check: the DRC Errors window.
    "drc": (BRD, B, typed("DRC", 2500) + ["wait DRC", "activate", "dump d1.txt", "click Button:Check", "sleep 6000",
                                          "windows", "wait DRC Errors", "activate", "sleep 800", "dump d2.txt",
                                          "snap d2.png", "click TreeItem:Airwire (52)", "key right", "sleep 800",
                                          "click TreeItem:Airwire#2", "sleep 800", "click Button:Approve",
                                          "sleep 1000", "dump d3.txt", "snap d3.png"]),
    # DRC; typed (with the semicolon): what opens.
    "drc-semicolon": (BRD, B, ["mark"] + typed("DRC;", 5000) + ["windows", "trynew", "dump s1.txt", "snap s1.png"]),
    # INFO on a GND net wire and a D0 net wire (their Allocation: the
    # frame's rows and columns), and on the keep-out polygon's right edge
    # (Polygon Edge: From, To, Spacing).
    "info-gnd": (SCH, S, typed("INFO (50.8mm 147.32mm)", 3000) + ["trynew", "dump p1.txt", "snap p1.png",
                                                                 "tabs p1", "key esc", "sleep 800"]),
    "info-d0": (SCH, S, typed("INFO (171.45mm 99.06mm)", 3000) + ["trynew", "dump p1.txt", "snap p1.png",
                                                                 "tabs p1", "key esc", "sleep 800"]),
    "info-polyedge": (BRD, B, typed("INFO (96mm 73mm)", 3000) + ["trynew", "dump p1.txt", "snap p1.png",
                                                                "key esc", "sleep 800"]),
    # ATTRIBUTE typed over U2's library attribute MPN: what opens.
    "attr-override": (BRD, B, ["mark"] + typed("ATTRIBUTE U2 MPN '7';", 3000) + ["windows", "trynew", "dump a1.txt",
                                                                          "snap a1.png"]),
    # The DRC's Layers tab: the layer count's first + then its -.
    "drc-layers": (BRD, B, typed("DRC", 2500) + ["wait DRC", "activate", "click TabItem:Layers", "sleep 800",
                                                 "dump l1.txt", "click Button: + #1", "sleep 1000", "dump l2.txt",
                                                 "click Button: - #1", "sleep 1000", "dump l3.txt"]),
}

# Step files run as they are on the synthetic board: (file, drawing, output).
STEPFILES = [
    ("classes.txt", BRD, "classes-brd"),
    ("classes-members.txt", BRD, "classes-members"),
    ("drc.txt", BRD, "drc"),
    ("drc-check.txt", BRD, "drc-check"),
    ("auto.txt", BRD, "auto"),
    ("auto-more.txt", BRD, "auto-more"),
]


def capture(case):
    path, title, acts = CASES[case]
    d = os.path.join(OUT, case)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    f = os.path.join(d, os.path.basename(path))
    shutil.copy(path, f)
    steps = ["wait " + title, "mark", "activate"] + typed("GRID MM;", 800) + typed("WINDOW FIT;", 800) + \
        typed("WINDOW 8;", 800) + ["dump start.txt"] + acts
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


def stepfile(name, path, out):
    d = os.path.join(objects.UI, out)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    f = os.path.join(d, os.path.basename(path))
    shutil.copy(path, f)
    r = subprocess.run([objects.EXE, "ui", "-steps", os.path.join(HERE, name), "-out", d, "-timeout", "400s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(out, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    want = sys.argv[1:]
    for c in CASES:
        if not want or c in want:
            capture(c)
    for name, path, out in STEPFILES:
        if not want or out in want:
            stepfile(name, path, out)
