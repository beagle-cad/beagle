"""Eagle 9.6.1's Undo/Redo list (Edit > Undo/Redo list...) driven with
edits (refharness ui): what a click and a double click on a row do, the
buttons after them, and how times past a minute read. Each case runs in its
own Eagle on the pair's board (four MOVEs typed) and ends with WRITE to
after.brd, so what was undone can be read from the drawing. Output under
eagle-ui/undo/<case>/.

    python tools/refharness/uisteps/undo.py [case ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "undo")
EXE = objects.EXE
SRC = objects.ref("{base}.brd")
CMDLINE = objects.CMDLINE

EDITS = ["MOVE %s (%d 30);" % (p, 30 + 5 * i) for i, p in enumerate(objects.pick("undo parts", ("R1", "R2", "R3", "R6")))]
# Edit menu, Undo/Redo list... is the third entry (dialogs.py's items).
OPEN = ["wait Board", "activate", "mark", "click MenuItem:Edit Alt+E", "sleep 700",
        "key down", "key down", "key down", "key enter", "sleep 1500", "waitnew"]


def row(n, how="click"):
    """A click on the n-th row (18 pixels each in a 192 pixel list)."""
    return "mouse %s List: 0.5 %.3f" % (how, (2 + 18 * (n - 1) + 9) / 192)


def look(p):
    return ["sleep 700", "dump %s.txt" % p, "snap %s.png" % p]


CASES = {
    # A click on the first row, then OK.
    "click": OPEN + look("c0") + [row(1)] + look("c1") +
             ["click Button:OK Enter", "sleep 800"],
    # A double click on the second row, then OK.
    "dclick": OPEN + look("d0") + [row(2, "dclick")] + look("d1") +
              ["trynew"] + look("d2") + ["click Button:OK Enter", "sleep 800"],
    # Undo twice, a click on the last row (now redoable), Enter.
    "redo-row": OPEN + ["sleep 700", "click Button:Undo", "sleep 500", "click Button:Undo"] + look("r0") +
                [row(5)] + look("r1") + [row(5, "dclick")] + look("r2") +
                ["click Button:OK Enter", "sleep 800"],
    # The list after a minute and a bit, and after two.
    "minutes": ["sleep 65000"] + OPEN + look("m1") + ["click Button:Cancel", "sleep 800", "closenew",
                "sleep 60000"] + OPEN + look("m2") + ["click Button:Cancel", "sleep 800"],
}


def capture(case):
    d = os.path.join(OUT, case)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    f = os.path.join(d, os.path.basename(SRC))
    shutil.copy(SRC, f)
    steps = ["wait Board", "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000"]
    for c in EDITS:
        steps += [CMDLINE, "type " + c, "key enter", "sleep 1200"]
    steps += CASES[case]
    steps += ["closenew", "wait Board", "activate", CMDLINE, "type WRITE after.brd;", "key enter", "sleep 1500",
              "closenew write-closed.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([EXE, "ui", "-steps", sf, "-out", d, "-timeout", "400s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    for c in sys.argv[1:] or list(CASES):
        capture(c)
