"""ROUTE's Push Obstacles in Eagle 9.6.1, on the visible desktop with real
input (refharness ui -visible; it takes over the mouse and keyboard).

Fixture, typed into empty.brd: R1 and R2 (R0805@beagle-test) 30 mm apart,
S1 joining R1 pad 2 to R2 pad 1 (unrouted), and a track of signal S2 on
Top 0.35 mm beside S1's straight line, inside the clearance. ROUTE starts
at R1.2; the mouse moves in steps to R2.1 and clicks there: once with
Walkaround Obstacles (Eagle's default) and once with Push Obstacles.

    python tools/refharness/uisteps/pushobst.py calibrate
    python tools/refharness/uisteps/pushobst.py run
Output under eagle-ui/pushobst/<case>/.
"""
import json
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.COMMON, "pushobst")
CMDLINE = objects.CMDLINE
CANVAS = "largest:Custom"
BASE = objects.BASE
START, END = (0.95, 0.0), (29.05, 0.0)
S2_Y = 0.35


def typed(cmd, ms=1200):
    return [CMDLINE, "type " + cmd, "key enter", "sleep %d" % ms]


# The obstacles of each case, typed after the two parts and S1.
OBSTACLES = {
    "walkaround": ["WIRE 'S2' 0.254 (5 %g) (25 %g);" % (S2_Y, S2_Y)],
    "push": ["WIRE 'S2' 0.254 (5 %g) (25 %g);" % (S2_Y, S2_Y)],
    # A track with bends: its middle piece in the way.
    "push-bent": ["WIRE 'S2' 0.254 (2 3) (5 %g) (25 %g) (28 3);" % (S2_Y, S2_Y)],
    # A second track just behind the first.
    "push-cascade": ["WIRE 'S2' 0.254 (5 %g) (25 %g);" % (S2_Y, S2_Y),
                     "WIRE 'S3' 0.254 (5 0.75) (25 0.75);"],
    # A via of another signal just behind the track.
    "push-via": ["WIRE 'S2' 0.254 (5 %g) (25 %g);" % (S2_Y, S2_Y), "VIA 'S3' (15 0.9);"],
    # A track behind the first that can't move: its end on a via.
    "push-held": ["WIRE 'S2' 0.254 (5 %g) (25 %g);" % (S2_Y, S2_Y), "WIRE 'S3' 0.254 (5 0.75) (25 0.75);",
                  "VIA 'S3' (25 0.75);"],
    # A track behind the first at an angle.
    "push-angle": ["WIRE 'S2' 0.254 (5 %g) (25 %g);" % (S2_Y, S2_Y), "WIRE 'S3' 0.254 (10 0.7) (20 1.2);"],
}


def fixture(lib, case):
    s = (typed("GRID MM 0.05;") + typed("USE '%s';" % lib.replace("\\", "/")) +
         typed("ADD R0805@beagle-test 'R1' (0 0);") + typed("ADD R0805@beagle-test 'R2' (30 0);") +
         typed("SIGNAL S1 R1 2 R2 1;") + typed("LAYER 1;"))
    for c in OBSTACLES.get(case, OBSTACLES["push"]):
        s += typed(c)
    return s + typed("WINDOW (-2 -6) (32 6);", 1500)


def run(case, steps):
    d = os.path.join(OUT, case)
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    brd = os.path.join(d, "empty.brd")
    shutil.copy(os.path.join(BASE, "empty.brd"), brd)
    lib = os.path.join(d, "beagle-test.lbr")
    shutil.copy(os.path.join(BASE, "beagle-test.lbr"), lib)
    out = os.path.join(d, "out.brd").replace("\\", "/")
    s = ["wait Board", "activate", "sleep 1500"] + fixture(lib, case) + steps(d)
    s += ["activate", "key esc", "sleep 600", "key esc", "sleep 600"] + typed("WRITE @%s;" % out, 2000)
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(s) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-visible", "-steps", sf, "-out", d, "-timeout", "300s", "--", brd],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)
    return d


def coords(path):
    for line in open(path, encoding="utf-8", errors="replace"):
        m = re.match(r'^Text "[\d.]+ mm \((-?[\d.]+) (-?[\d.]+)\)"', line)
        if m:
            return float(m.group(1)), float(m.group(2))
    return None


def calibrate():
    pts = [(0.3, 0.4), (0.7, 0.6)]

    def steps(d):
        s = ["mouse move %s 0.5 0.5" % CANVAS, "sleep 800", "mouse move %s 0.45 0.45" % CANVAS, "sleep 800"]
        for i, p in enumerate(pts):
            s += ["mouse move %s %g %g" % (CANVAS, p[0] + 0.01, p[1]), "sleep 600",
                  "mouse move %s %g %g" % (CANVAS, p[0], p[1]), "sleep 1000", "dump c%d.txt" % i]
        return s
    d = run("calibrate", steps)
    a, b = coords(os.path.join(d, "c0.txt")), coords(os.path.join(d, "c1.txt"))
    if not a or not b:
        print("no coordinates read")
        return
    # x = x0 + kx*fx, y = y0 + ky*fy
    kx, ky = (b[0] - a[0]) / (pts[1][0] - pts[0][0]), (b[1] - a[1]) / (pts[1][1] - pts[0][1])
    cal = {"x0": a[0] - kx * pts[0][0], "kx": kx, "y0": a[1] - ky * pts[0][1], "ky": ky}
    json.dump(cal, open(os.path.join(OUT, "calibration.json"), "w"))
    print(cal)


def frac(cal, p):
    return (p[0] - cal["x0"]) / cal["kx"], (p[1] - cal["y0"]) / cal["ky"]


def route_cases(cases=None):
    cal = json.load(open(os.path.join(OUT, "calibration.json")))
    allc = [("walkaround", ""), ("push", "Push Obstacles"), ("push-bent", "Push Obstacles"),
            ("push-cascade", "Push Obstacles"), ("push-via", "Push Obstacles"),
            ("push-held", "Push Obstacles"), ("push-angle", "Push Obstacles")]
    for case, box in allc:
        if cases and case not in cases:
            continue
        def steps(d, box=box):
            s = typed("ROUTE (%gmm %gmm)" % START, 1500) + ["dump begun.txt"]
            if box:
                s += ["click CheckBox:" + box, "sleep 800", "dump toolbar.txt"]
            # The cursor in twelve steps along S1's line, then the click.
            for i in range(1, 13):
                x = START[0] + (END[0] - START[0]) * i / 12
                fx, fy = frac(cal, (x, 0.0))
                s += ["mouse move %s %g %g" % (CANVAS, fx, fy), "sleep 500"]
            fx, fy = frac(cal, END)
            s += ["snap moved.png", "dump moved.txt", "mouse click %s %g %g" % (CANVAS, fx, fy), "sleep 1500",
                  "snap clicked.png", "dump clicked.txt"]
            return s
        run(case, steps)


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    if sys.argv[1] == "calibrate":
        calibrate()
    else:
        route_cases(sys.argv[2:])
