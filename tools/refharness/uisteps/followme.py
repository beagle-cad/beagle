"""Eagle 9.6.1's follow-me routing (ROUTE with wire bend 8 or 9; refharness
ui, hidden desktop) on the synthetic board: an airwire clicked, the mouse
moved to a point, clicked; the board written. Output under
eagle-ui-synth/followme/<case>/.

    python tools/refharness/uisteps/followme.py [case ...]
"""
import os
import shutil
import subprocess
import sys

os.environ["BEAGLE_TESTDATA"] = "synth"
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "followme")
CMDLINE = objects.CMDLINE
BRD = os.path.join(objects.BASE, "synth-base.brd")
C = "largest:Custom"


def typed(cmd, wait=1200):
    return [CMDLINE, "type " + cmd, "key enter", "sleep %d" % wait]


def at(x, y, button="click", wait=1500):
    """Centre the view on (x y) mm, move the mouse there and click."""
    return typed("WINDOW (%gmm %gmm);" % (x, y), 1000) + ["mouse move %s 0.5 0.5" % C, "sleep 1500",
                                                         "mouse %s %s 0.5 0.5" % (button, C), "sleep %d" % wait]


def look(p):
    return ["sleep 800", "dump %s.txt" % p, "snap %s.png" % p]


def route(bend, start, end, extra=()):
    s = typed("SET WIRE_BEND %d;" % bend) + typed("ROUTE") + at(*start) + look("r1")
    s += typed("WINDOW (%gmm %gmm);" % end, 1000) + ["mouse move %s 0.5 0.5" % C, "sleep 4000"] + look("r2")
    s += ["mouse click %s 0.5 0.5" % C, "sleep 4000"] + look("r3") + list(extra)
    return s + ["key esc", "sleep 800", "key esc", "sleep 800"] + typed("WRITE;", 2500)


EN = (72.46, 68.0)  # the middle of EN's airwire (75 71.81)-(69.92 64.19)
CASES = {
    # Bend 8, follow-me short: EN's airwire clicked, the mouse half-way to
    # its far end, clicked.
    "short-half": route(8, EN, (71.2, 66.1)),
    # The mouse at the far end itself.
    "short-end": route(8, EN, (69.92, 64.19)),
    # Bend 9, follow-me long: the mouse half-way, clicked.
    "long-half": route(9, EN, (71.2, 66.1)),
    # Bend 9, the mouse off the airwire's line.
    "long-off": route(9, EN, (66, 70)),
    # Bend 2 (straight), for comparison: the same clicks.
    "straight-half": route(2, EN, (71.2, 66.1)),
    # Bend 8 on IRQ's airwire (72.46 71.81)-(80.08 64.19), the mouse at the
    # far end.
    "short-irq": route(8, (76.27, 68.0), (80.08, 64.19)),
    # ROUTE's toolbar: the bend combo opened (its list), and AUTO FOLLOWME
    # typed alone and with ROUTE active.
    "bendlist": typed("ROUTE") + ["mouse click ComboBox:#2 0.5 0.5", "sleep 1200", "popupsnap b1", "key esc",
                                  "sleep 800"] +
    ["wait Board", "activate"] + ["mark"] + typed("AUTO FOLLOWME;", 3000) + ["windows", "trynew", "dump f1-new.txt",
                                                                            "snap f1-new.png", "key esc", "sleep 800"] +
    ["wait Board", "activate", "dump f2.txt"],
    # ROUTE's bend combo: Home, then Down 8 (9) times and Enter: the ninth
    # (tenth) entry; then EN's airwire clicked, the mouse half-way, clicked.
    "combo8": typed("ROUTE") + ["mouse click ComboBox:#2 0.5 0.5", "sleep 1000", "key home", "sleep 300"] +
    ["key down", "sleep 200"] * 8 + ["key enter", "sleep 1000"] + look("c0") + at(*EN) + look("c1") +
    typed("WINDOW (71.2mm 66.1mm);", 1000) + ["mouse move %s 0.5 0.5" % C, "sleep 5000"] + look("c2") +
    ["mouse click %s 0.5 0.5" % C, "sleep 5000"] + look("c3") + ["key esc", "sleep 800", "key esc", "sleep 800"] +
    typed("WRITE;", 2500),
    "combo9": typed("ROUTE") + ["mouse click ComboBox:#2 0.5 0.5", "sleep 1000", "key home", "sleep 300"] +
    ["key down", "sleep 200"] * 9 + ["key enter", "sleep 1000"] + look("c0") + at(*EN) + look("c1") +
    typed("WINDOW (71.2mm 66.1mm);", 1000) + ["mouse move %s 0.5 0.5" % C, "sleep 5000"] + look("c2") +
    ["mouse click %s 0.5 0.5" % C, "sleep 5000"] + look("c3") + ["key esc", "sleep 800", "key esc", "sleep 800"] +
    typed("WRITE;", 2500),
    # AUTO FOLLOWME, then EN's airwire clicked, the mouse half-way, clicked.
    "auto-fm": typed("AUTO FOLLOWME;", 2000) + at(*EN) + look("a1") + typed("WINDOW (71.2mm 66.1mm);", 1000) +
    ["mouse move %s 0.5 0.5" % C, "sleep 4000"] + look("a2") + ["mouse click %s 0.5 0.5" % C, "sleep 4000"] + look("a3") +
    ["key esc", "sleep 800", "key esc", "sleep 800"] + typed("WRITE;", 2500),
}


def capture(case):
    d = os.path.join(OUT, case)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    f = os.path.join(d, os.path.basename(BRD))
    shutil.copy(BRD, f)
    steps = ["wait Board", "mark", "activate"] + typed("GRID MM;", 800) + typed("WINDOW FIT;", 800) + \
        typed("WINDOW 8;", 800) + CASES[case]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    want = sys.argv[1:]
    for c in CASES:
        if not want or c in want:
            capture(c)
