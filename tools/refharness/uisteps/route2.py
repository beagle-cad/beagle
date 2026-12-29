"""Eagle 9.6.1's ROUTE driven by the mouse and keys (refharness ui), each
case in a run of its own on the pair's board without its tracks:
ROUTE, a click on a pad (route.PAD), the case's buttons or keys, a click at a
second point, Esc twice, WRITE. The board written holds what the case
made (its wires and vias); the coordinates shown at the two points are
kept, so that Beagle can be clicked at the same places
(tools/pybeagle/route_compare.py). Output under
eagle-ui/route2/<case>/.

    python tools/refharness/uisteps/route2.py [case ...]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import route  # noqa: E402

OUT = os.path.join(objects.UI, "route2")
CMDLINE = objects.CMDLINE
CANVAS = "largest:Custom"
START, END = (0.5, 0.5), (0.62, 0.43)


def m(what, p, ms=800):
    return ["mouse %s %s %g %g" % (what, CANVAS, p[0], p[1]), "sleep %d" % ms]


def rights(n, mod=""):
    out = []
    for _ in range(n):
        out += m(mod + "rclick", END, 600) + m("move", (END[0] + 0.001, END[1]), 300) + m("move", END, 300)
    return out


# case: the steps between the first click and the second.
CASES = {
    "plain": [],
    "right1": rights(1),
    "right2": rights(2),
    "right3": rights(3),
    "right4": rights(4),
    "right5": rights(5),
    "shift-right1": rights(1, "shift+"),
    "ctrl-right1": rights(1, "ctrl+"),
    "middle": m("mclick", END, 1200) + ["menudump middle-menu.txt", "snap middle.png"],
    "space": ["activate", "key space", "sleep 1000", "snap space.png"],
    "enter": ["activate", "key enter", "sleep 3000", "snap enter.png"],
    "ignore": ["click CheckBox:Ignore Obstacles", "sleep 800"] + m("move", END, 500),
    "push": ["click CheckBox:Push Obstacles", "sleep 800"] + m("move", END, 500),
    "dclick": ["DCLICK"],
}


def steps(case):
    s = ["wait Board", "activate", "sleep 1000"] + route.typed("GRID MM 1.27;")
    s += route.typed("WINDOW (%gmm %gmm) 4;" % route.PAD)
    s += m("move", START, 500) + ["dump start.txt"] + m("move", END, 500) + ["dump end.txt"]
    s += route.typed("ROUTE") + m("click", START) + m("move", END)
    body = CASES[case]
    if body == ["DCLICK"]:
        s += m("dclick", END, 1200)
    else:
        s += body + m("click", END, 1200)
    s += ["dump after.txt", "snap after.png", "activate", "key esc", "sleep 600", "key esc", "sleep 600"]
    s += route.typed("WRITE '%s';" % os.path.join(OUT, case, "out.brd").replace(os.sep, "/"))
    return s


def run(case):
    d = os.path.join(OUT, case)
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    route.OUT = d
    brd = route.board()
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps(case)) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", brd],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


def coords(path):
    for line in open(path, encoding="utf-8", errors="replace"):
        mm = re.match(r'^Text "[\d.]+ mm \((-?[\d.]+) (-?[\d.]+)\)"', line)
        if mm:
            return float(mm.group(1)), float(mm.group(2))
    return None


if __name__ == "__main__":
    for c in sys.argv[1:] or list(CASES):
        run(c)
