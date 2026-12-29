"""What Eagle 9.6.1's NETBREAKOUT, BREAKOUTSEL, BREAKOUTSNG, BUSFROMSEL and
REROUTE make (refharness ui, hidden desktop): each case types a fixture
into an empty drawing (or opens the pair's routed board), runs the
command with its dialog filled in and confirmed, clicks, and writes the
drawing. Also two errors (LINE @5, LAYER 100). Output under
eagle-ui/cmdgeo/<case>/; internal/editor cmdgeo_test.go
compares Beagle's results.

    python tools/refharness/uisteps/cmdgeo.py [case ...]
"""
import json
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

CMDLINE = objects.CMDLINE
BASE = objects.BASE
LIB = "%LIB%"
# CMDGEO_VISIBLE=1: on the visible desktop with real input (it takes over
# the mouse and keyboard; its own calibration).
VISIBLE = os.environ.get("CMDGEO_VISIBLE") == "1"
VIS = ["-visible"] if VISIBLE else []


def typed(cmd, ms=1200):
    return [CMDLINE, "type " + cmd, "key enter", "sleep %d" % ms]


def at(x, y):
    return "(%gmm %gmm)" % (x, y)


# The schematic fixture: IC1 (7400, gate A at (25.4 50.8): I0 (15.24 53.34),
# I1 (15.24 48.26), O (35.56 50.8)), R1 (pins (71.12 50.8), (81.28 50.8)), a
# bus D[0..3] and two nets A, B.
SCH = ["GRID INCH 0.1;", "USE '%s';" % LIB, "ADD 7400LSN@beagle-test 'IC1' (25.4mm 50.8mm);",
       "ADD R@beagle-test 'R1' (76.2mm 50.8mm);", "BUS 'D[0..3]' (25.4mm 25.4mm) (76.2mm 25.4mm);",
       "NET 'A' (25.4mm 76.2mm) (50.8mm 76.2mm);", "NET 'B' (25.4mm 81.28mm) (50.8mm 81.28mm);"]
I0, I1, O, R11, R12 = (15.24, 53.34), (15.24, 48.26), (35.56, 50.8), (71.12, 50.8), (81.28, 50.8)
# The board fixture: R1, R2 with a track the long way round between them.
BRD = ["GRID MM 0.05;", "USE '%s';" % LIB, "ADD R0805@beagle-test 'R1' (0 0);",
       "ADD R0805@beagle-test 'R2' (30 10);", "SIGNAL S1 R1 2 R2 1;",
       "WIRE 'S1' 0.254 (0.95 0) (0.95 20) (29.05 20) (29.05 10);"]

SW = "Schematic"
BW = "Board"


def nb_dialog(radio, label=None, autoincr=False, length=None):
    """NETBREAKOUT typed, its dialog filled, Enter."""
    s = [CMDLINE, "type NETBREAKOUT", "key enter", "sleep 2000", "wait Breakout Pins", "dump dialog.txt",
         "click RadioButton:" + radio, "sleep 300"]
    if label is not None:
        s += ["set Edit:#1 = " + label]
    if autoincr:
        s += ["click CheckBox:Auto-increment numeric suffix"]
    if length:
        s += ["click CheckBox:Min. Wire Length (# Grid Units)", "set Edit:#2 = %d" % length]
    return s + ["dump dialog2.txt", "key enter", "sleep 1500", "wait " + SW, "dump after-dialog.txt"]


def clicks(pts, title, ms=1500, dclick_last=False):
    """Mouse clicks on the canvas at drawing points (typed coordinates are
    not taken as clicks by these commands); run() turns "@click x y" into
    canvas fractions by the view's calibration."""
    s = []
    for k, (x, y) in enumerate(pts):
        verb = "@dclick" if dclick_last and k == len(pts) - 1 else "@click"
        s += ["%s %g %g" % (verb, x, y), "sleep %d" % ms, "snap k%d.png" % k, "windows", "trynew", "dump k%d-new.txt" % k,
              "wait " + title, "closenew k%d-opened.txt" % k, "dump k%d.txt" % k]
    return s


# The view of each base drawing (mm), the same in its calibration.
VIEWS = {"empty.sch": (0, 0, 100, 100), "empty.brd": (-10, -10, 40, 40),
         "routed": objects.pick("cmdgeo view", (0, -10, 100, 90))}
# REROUTE on the routed board: a part and the middle of a track.
REROUTE = objects.pick("cmdgeo reroute", ((40, 40), (22.25, 37.5)))


def out(base):
    """Where a base drawing's cases go."""
    return objects.outdir("{base}" if base == "routed" else base, "cmdgeo")


def window(base):
    x1, y1, x2, y2 = VIEWS[base]
    return "WINDOW (%gmm %gmm) (%gmm %gmm);" % (x1, y1, x2, y2)


def source(base, d):
    if base == "routed":
        p = os.path.join(d, os.path.basename(objects.SOURCES["brd"]))
        shutil.copy(objects.SOURCES["brd"], p)
    else:
        p = os.path.join(d, base)
        shutil.copy(os.path.join(BASE, base), p)
    return p


def calibration(base, title):
    """Canvas fraction to drawing mm for the view: two mouse moves, the
    coordinates Eagle shows."""
    cf = os.path.join(out(base), "cal-%s%s.json" % (base, "-vis" if VISIBLE else ""))
    if os.path.exists(cf):
        return json.load(open(cf))
    d = os.path.join(out(base), "cal-" + base + ("-vis" if VISIBLE else ""))
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    path = source(base, d)
    pts = [(0.3, 0.4), (0.7, 0.6)]
    s = ["wait " + title, "activate", "sleep 1000"] + typed("GRID MM 0.1;") + typed(window(base), 1500)
    s += ["mouse move largest:Custom 0.5 0.5", "sleep 600"]
    for i, (fx, fy) in enumerate(pts):
        s += ["mouse move largest:Custom %g %g" % (fx + 0.01, fy), "sleep 600",
              "mouse move largest:Custom %g %g" % (fx, fy), "sleep 1000", "dump c%d.txt" % i]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(s) + "\n")
    subprocess.run([objects.EXE, "ui"] + VIS + ["-steps", sf, "-out", d, "-timeout", "200s", "--", path],
                   capture_output=True, text=True)
    got = []
    for i in range(2):
        m = re.search(r'^Text "[\d.]+ mm \((-?[\d.]+) (-?[\d.]+)\)"', open(os.path.join(d, "c%d.txt" % i)).read(), re.M)
        got.append((float(m.group(1)), float(m.group(2))))
    (a, b) = got
    kx, ky = (b[0] - a[0]) / (pts[1][0] - pts[0][0]), (b[1] - a[1]) / (pts[1][1] - pts[0][1])
    cal = {"x0": a[0] - kx * pts[0][0], "kx": kx, "y0": a[1] - ky * pts[0][1], "ky": ky}
    json.dump(cal, open(cf, "w"))
    print("calibration", base, cal, flush=True)
    return cal


def bus_dialog(picks):
    s = ["wait Breakout Bus", "dump dialog.txt"]
    for p in picks:
        s += ["click " + p, "sleep 300"]
    # OK clicked: after ">>" that button is the default, and Enter would
    # press it again.
    return s + ["dump dialog2.txt", "click Button:  Ok", "sleep 1500", "wait " + SW, "dump after-dialog.txt"]


def error(cmd, title):
    return typed(cmd, 1500) + ["windows", "trynew", "dump err-new.txt", "wait " + title, "closenew err-opened.txt",
                               "dump err.txt"]


# (case, base, window title, fixture, steps)
CASES = [
    ("nb-pin", "empty.sch", SW, SCH, nb_dialog("Pin names (<pin>)") + clicks([I0], SW)),
    ("nb-body", "empty.sch", SW, SCH, nb_dialog("Pin names (<pin>)") + clicks([(25.4, 50.8)], SW)),
    ("nb-unique", "empty.sch", SW, SCH, nb_dialog("Unique (<part>_<gate>_<pin>)") + clicks([O, R11], SW)),
    ("nb-label", "empty.sch", SW, SCH, nb_dialog("Custom Label", "SIG1", True) + clicks([I0, I1, R12], SW)),
    ("nb-len", "empty.sch", SW, SCH, nb_dialog("Pin names (<pin>)", length=5) + clicks([I1], SW)),
    # The wire's length against the name.
    ("nb-len3", "empty.sch", SW, SCH, nb_dialog("Pin names (<pin>)", length=3) + clicks([I1], SW)),
    ("nb-len-unique", "empty.sch", SW, SCH, nb_dialog("Unique (<part>_<gate>_<pin>)", length=5) + clicks([O], SW)),
    ("nb-label-noinc", "empty.sch", SW, SCH, nb_dialog("Custom Label", "SIG1") + clicks([I0], SW)),
    ("nb-label-x", "empty.sch", SW, SCH, nb_dialog("Custom Label", "X") + clicks([I0], SW)),
    ("nb-label-x1", "empty.sch", SW, SCH, nb_dialog("Custom Label", "X1", True) + clicks([I0, I1], SW)),
    ("nb-label-long", "empty.sch", SW, SCH, nb_dialog("Custom Label", "DATABUS1") + clicks([I0], SW)),
    ("nb-typed", "empty.sch", SW, SCH,
     [CMDLINE, "type NETBREAKOUT UNIQUE LENGTH=5", "key enter", "sleep 2000", "windows", "trynew",
      "dump typed-new.txt", "wait " + SW, "closenew typed-opened.txt"] + clicks([I1], SW)),
    ("bs-all", "empty.sch", SW, SCH,
     typed("BREAKOUTSEL", 1500) + ["@click 50.8 25.4", "sleep 2500"] + bus_dialog(["Button: >>"]) +
     clicks([(50.8, 12.7), (63.5, 12.7)], SW)),
    ("bs-two", "empty.sch", SW, SCH,
     typed("BREAKOUTSEL", 1500) + ["@click 50.8 25.4", "sleep 2500"] +
     bus_dialog(["TreeItem:D1", "Button: >", "TreeItem:D2", "Button: >"]) +
     clicks([(50.8, 12.7), (63.5, 12.7)], SW)),
    ("bs-single", "empty.sch", SW, SCH,
     typed("BREAKOUTSNG", 1500) + clicks([(50.8, 25.4), (50.8, 12.7), (63.5, 12.7)], SW)),
    ("busfromsel", "empty.sch", SW, SCH,
     typed("GROUP (20mm 70mm) (55mm 70mm) (55mm 85mm) (20mm 85mm) (>20mm 70mm);", 1500) +
     typed("BUSFROMSEL", 1500) + clicks([(60.96, 76.2), (91.44, 76.2)], SW)),
    ("rr-wire", "empty.brd", BW, BRD, typed("REROUTE", 1500) + clicks([(10, 20)], BW)),
    ("rr-part", "empty.brd", BW, BRD, typed("REROUTE", 1500) + clicks([(0, 0)], BW)),
    ("rr-pair-p1", "routed", BW, ["GRID MM;"], typed("REROUTE", 1500) + clicks([REROUTE[0]], BW)),
    ("rr-pair-wire", "routed", BW, ["GRID MM;"], typed("REROUTE", 1500) + clicks([REROUTE[1]], BW)),
    # The bus ended with a double-click; REROUTE given time; the
    # single-net breakout clicked elsewhere on the bus.
    ("busfromsel2", "empty.sch", SW, SCH,
     typed("GROUP (20mm 70mm) (55mm 70mm) (55mm 85mm) (20mm 85mm) (>20mm 70mm);", 1500) +
     typed("BUSFROMSEL", 1500) + clicks([(60.96, 76.2), (91.44, 76.2)], SW, dclick_last=True)),
    ("bs-single2", "empty.sch", SW, SCH,
     typed("BREAKOUTSNG", 1500) + clicks([(30.48, 25.4), (30.48, 12.7)], SW, 3000)),
    ("rr-wire2", "empty.brd", BW, BRD, typed("REROUTE", 1500) + clicks([(10, 20)], BW, 10000)),
    ("rr-part2", "empty.brd", BW, BRD, typed("REROUTE", 1500) + clicks([(0, 0)], BW, 10000)),
    # Eagle opens Breakout Bus on the second click (where the
    # nets go), not on the bus; BREAKOUTBUS alone; BREAKOUTSNG clicked
    # beside the bus; BUSFROMSEL after GROUP ALL.
    ("bs-all3", "empty.sch", SW, SCH,
     typed("BREAKOUTSEL", 1500) + ["@click 50.8 25.4", "sleep 1500", "dump b0.txt", "@click 50.8 12.7", "sleep 2500"] +
     bus_dialog(["Button: >>"]) + ["snap placed.png"] + clicks([(63.5, 12.7)], SW)),
    ("bs-two3", "empty.sch", SW, SCH,
     typed("BREAKOUTSEL", 1500) + ["@click 50.8 25.4", "sleep 1500", "@click 50.8 12.7", "sleep 2500"] +
     bus_dialog(["TreeItem:D1", "Button: >", "TreeItem:D2", "Button: >"]) + ["snap placed.png"]),
    ("bbus", "empty.sch", SW, SCH,
     typed("BREAKOUTBUS", 1500) + clicks([(50.8, 25.4), (50.8, 12.7)], SW, 2500)),
    ("bsng-below", "empty.sch", SW, SCH,
     typed("BREAKOUTSNG", 1500) + clicks([(50.8, 22.86), (50.8, 12.7)], SW, 2500)),
    ("bsng-on", "empty.sch", SW, SCH,
     typed("BREAKOUTSNG", 1500) + clicks([(63.5, 25.4)], SW, 2500) +
     ["windows", "trynew", "dump sng-new.txt", "wait " + SW, "closenew sng-opened.txt"]),
    ("busfromsel3", "empty.sch", SW, SCH,
     typed("GROUP ALL;", 1500) + typed("BUSFROMSEL", 1500) +
     clicks([(60.96, 76.2), (91.44, 76.2)], SW, 2000, dclick_last=True)),
    # From the context menus (on the visible desktop).
    ("bsng-ctx", "empty.sch", SW, SCH,
     ["@rclick 50.8 25.4", "sleep 1000", "menudump menu.txt", "menuclick MenuItem:Breakout Bus", "sleep 1000",
      "menudump menu2.txt", "menuclick MenuItem:Single Net", "sleep 2000", "windows", "trynew", "dump sng-new.txt",
      "snap sng-new.png", "menudump menu3.txt", "wait " + SW, "closenew sng-opened.txt", "dump sng.txt"] +
     clicks([(50.8, 12.7), (63.5, 12.7)], SW, 2000)),
    ("bsel-ctx", "empty.sch", SW, SCH,
     ["@rclick 50.8 25.4", "sleep 1000", "menuclick MenuItem:Breakout Bus", "sleep 1000",
      "menuclick MenuItem:Selected Nets", "sleep 2000", "windows", "trynew", "dump sel-new.txt", "snap sel-new.png",
      "wait " + SW, "closenew sel-opened.txt", "dump sel.txt"] + clicks([(50.8, 12.7)], SW, 2000)),
    ("bsng-ctx2", "empty.sch", SW, SCH,
     ["@rclick 50.8 25.4", "sleep 1000", "menuclick MenuItem:Breakout Bus", "sleep 1000",
      "menuclick MenuItem:Single Net", "sleep 2500", "windows", "trynew", "dump sng-new.txt", "snap sng-new.png",
      "wait " + SW, "closenew sng-opened.txt", "dump sng.txt", "snap sng.png"] +
     clicks([(50.8, 12.7), (63.5, 12.7)], SW, 2000)),
    # BUSFROMSEL from the group's context menu (Ctrl+right-click with a
    # group): Make Bus.
    ("busfromsel-ctx2", "empty.sch", SW, SCH,
     typed("GROUP (20mm 70mm) (55mm 70mm) (55mm 85mm) (20mm 85mm) (>20mm 70mm);", 1500) +
     ["@ctrl+rclick 38.1 76.2", "sleep 1000", "menudump menu.txt", "snap menu.png", "menuclick MenuItem:Make Bus",
      "sleep 2000", "dump made.txt"] + clicks([(60.96, 76.2), (91.44, 76.2)], SW, 2000, dclick_last=True)),
    ("busfromsel-ctx", "empty.sch", SW, SCH,
     typed("GROUP ALL;", 1500) + ["@rclick 38.1 76.2", "sleep 1000", "menudump menu.txt", "key esc", "sleep 500",
                                  "@ctrl+rclick 38.1 76.2", "sleep 1000", "menudump menu2.txt", "snap menu2.png",
                                  "key esc", "sleep 500"]),
    ("p16-line", "empty.brd", BW, ["GRID MM;", "LAYER 21;"], error("LINE 0.254 @5 (0 0) (10 0);", BW)),
    ("p16-wire", "empty.brd", BW, ["GRID MM;", "LAYER 21;"], error("WIRE 0.254 @5 (0 0) (10 0);", BW)),
    ("p16-layer", "empty.brd", BW, ["GRID MM;"], error("LAYER 100;", BW)),
    ("p16-layer-sch", "empty.sch", SW, ["GRID MM;"], error("LAYER 100;", SW)),
]


def run(case):
    name, base, title, fixture, steps = case
    d = os.path.join(out(base), name)
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    drawing = source(base, d)
    lib = os.path.join(d, "beagle-test.lbr")
    shutil.copy(os.path.join(BASE, "beagle-test.lbr"), lib)
    written = os.path.join(d, "out" + os.path.splitext(drawing)[1]).replace("\\", "/")
    s = ["wait " + title, "activate", "sleep 1000"]
    for c in fixture:
        s += typed(c.replace(LIB, lib.replace("\\", "/")))
    s += typed(window(base), 1500) + ["mark", "dump before.txt"]
    cal = None
    for st in steps:
        if not st.startswith(("@click ", "@dclick ", "@rclick ", "@ctrl+rclick ")):
            s.append(st)
            continue
        cal = cal or calibration(base, title)
        x, y = map(float, st.split()[1:])
        fx, fy = (x - cal["x0"]) / cal["kx"], (y - cal["y0"]) / cal["ky"]
        s += ["mouse move largest:Custom %.4f %.4f" % (fx + 0.005, fy), "sleep 300",
              "mouse move largest:Custom %.4f %.4f" % (fx, fy), "sleep 500",
              "mouse %s largest:Custom %.4f %.4f" % (st.split()[0][1:], fx, fy)]
    s += ["dump after.txt", "snap after.png", "key esc", "sleep 400", "key esc", "sleep 400",
          CMDLINE, "type WRITE @%s;" % written, "key enter", "sleep 2000",
          "trynew", "dump write-new.txt", "wait " + title, "closenew write-opened.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(s) + "\n")
    r = subprocess.run([objects.EXE, "ui"] + VIS + ["-steps", sf, "-out", d, "-timeout", "300s", "--", drawing],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(name, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    for c in CASES:
        if not sys.argv[1:] or c[0] in sys.argv[1:]:
            run(c)
