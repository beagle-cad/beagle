"""Eagle 9.6.1's context menu entries Copy Footprint / Symbol / Device to
Library (refharness ui). They are disabled until a library is open; with
one open in a library editor they copy the object of the drawing into it.
Every run uses an eaglerc of its own whose library path is a folder of
made-up libraries (alpha.lbr empty, beta.lbr a copy of beagle-test.lbr),
so no real library can be written. Each case: open the drawing, OPEN the
library, the entry on an object, the windows it opens, then WRITE of the
library. Output under eagle-ui/copylib/<case>/.

    python tools/refharness/uisteps/copylib.py [case ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
from eaglesettings import pristine  # noqa: E402

OUT = os.path.join(objects.UI, "copylib")
CMDLINE = objects.CMDLINE
BASE = objects.BASE

# The part copied (the synthetic pair's U2): its package, its symbol and
# device set, its origin on the board and the sheet.
PAC, DEV, (BX, BY), (SX, SY) = objects.pick("copylib part", ("SO16", "CTRL16", (40, 40), (152.4, 88.9)))

# (case, drawing, object x, y (mm), entry, library, repeat): repeat runs the
# entry a second time (the same object again).
CASES = [
    ("brd-pac-alpha", "brd", BX, BY, "Copy Footprint to Library", "alpha", False),
    ("brd-pac-beta", "brd", BX, BY, "Copy Footprint to Library", "beta", False),
    ("brd-pac-twice", "brd", BX, BY, "Copy Footprint to Library", "alpha", True),
    ("sch-sym-alpha", "sch", SX, SY, "Copy Symbol to Library", "alpha", False),
    ("sch-dev-alpha", "sch", SX, SY, "Copy Device to Library", "alpha", False),
    ("sch-dev-twice", "sch", SX, SY, "Copy Device to Library", "alpha", True),
    ("sch-dev-nolib", "sch", SX, SY, "Copy Device to Library", "", False),
    # The second copy's Copy Device Set dialog answered with a new name.
    ("sch-dev-rename", "sch", SX, SY, "Copy Device to Library", "alpha", DEV + "2"),
    ("sch-sym-twice", "sch", SX, SY, "Copy Symbol to Library", "alpha", True),
    ("brd-pac-conflict", "brd", BX, BY, "Copy Footprint to Library", "gamma", False),
    # The Map Pads of Footprint dialog accepted as it opens (OK).
    ("brd-pac-conflict-ok", "brd", BX, BY, "Copy Footprint to Library", "gamma", "<enter>"),
]


def run(case):
    name, win, x, y, entry, lib, repeat = case
    d = os.path.join(OUT, name)
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    libs = os.path.join(d, "libs")
    os.makedirs(libs)
    shutil.copy(os.path.join(BASE, "empty.lbr"), os.path.join(libs, "alpha.lbr"))
    shutil.copy(os.path.join(BASE, "beagle-test.lbr"), os.path.join(libs, "beta.lbr"))
    # gamma.lbr: beagle-test.lbr with its DIP2 package named as the
    # part's footprint (a different package of the same name).
    g = open(os.path.join(BASE, "beagle-test.lbr"), encoding="utf-8").read()
    g = g.replace('<package name="DIP2"', '<package name="%s"' % PAC).replace('package="DIP2"', 'package="%s"' % PAC)
    open(os.path.join(libs, "gamma.lbr"), "w", encoding="utf-8").write(g)
    # The eaglerc: the library path is this case's libs folder.
    sd = os.path.join(d, "settings")
    os.makedirs(sd)
    rc = open(pristine(), encoding="utf-8").read().splitlines()
    rc = [('Directories.Lbr = "%s"' % libs.replace("\\", "/")) if l.startswith("Directories.Lbr =") else l for l in rc]
    open(os.path.join(sd, "eaglerc.pristine"), "w", encoding="utf-8").write("\n".join(rc) + "\n")
    drawing, title = objects.WINDOWS[win]
    src = objects.SOURCES.get(win) or objects.ref(drawing)
    path = os.path.join(d, drawing)
    shutil.copy(src, path)
    steps = ["wait " + title, "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000"]
    if lib:
        lp = os.path.join(libs, lib + ".lbr").replace("\\", "/")
        steps += [CMDLINE, "type OPEN '%s';" % lp, "key enter", "sleep 3000", "windows",
                  "trynew", "dump open-new.txt", "snap open-new.png", "wait " + title, "activate"]
    steps += ["mark", CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800",
              CMDLINE, "type WINDOW 8;", "key enter", "sleep 800",
              CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1200"]
    for k in range(2 if repeat and repeat != "<enter>" else 1):
        steps += ["mouse rclick largest:Custom 0.5 0.5", "sleep 800", "menudump menu%d.txt" % k,
                  "menuclick MenuItem:" + entry, "sleep 3000", "windows",
                  "trynew", "dump new%d.txt" % k, "snap new%d.png" % k]
        if repeat == "<enter>":
            steps += ["key enter", "sleep 2500", "windows", "trynew", "dump answer.txt", "snap answer.png"]
        elif k == 1 and isinstance(repeat, str):
            steps += ["type " + repeat, "key enter", "sleep 2500", "windows", "trynew", "dump answer.txt",
                      "snap answer.png"]
        steps += ["wait " + title, "closenew opened%d.txt" % k, "dump after%d.txt" % k, "activate"]
    if lib:
        out = os.path.join(d, "out-" + lib + ".lbr").replace("\\", "/")
        steps += ["wait .lbr", "activate", "dump lib.txt", "snap lib.png",
                  CMDLINE, "type WRITE @%s;" % out, "key enter", "sleep 2000",
                  "trynew", "dump write-new.txt", "wait .lbr", "closenew write-opened.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    env = dict(os.environ, BEAGLE_EAGLE_SETTINGS_DIR=sd)
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", path],
                       capture_output=True, text=True, env=env)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(name, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    want = sys.argv[1:]
    for c in CASES:
        if not want or c[0] in want:
            run(c)
