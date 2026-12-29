"""Shipped ULPs run end to end in Eagle 9.6.1 (refharness ui, hidden
desktop): the pair's routed board, RATSNEST (the polygons filled, which
hyperlynx and siwave want), RUN the ULP, its closing message box
dismissed; the files it writes next to the board are kept under
eagle-ui/ulpe2e/<ulp>/ (on the synthetic pair testdata/eagle-synth/
ulpe2e/<ulp>/ of the validation folder) for internal/editor
TestULPEndToEnd.

    python tools/refharness/uisteps/ulpe2e.py [ulp ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import testfix  # noqa: E402

OUT = os.path.join(objects.UI, "ulpe2e")
if objects.SYNTH and testfix.PRIVATE:
    OUT = os.path.join(testfix.PRIVATE, "autodesk", "testdata", "eagle-synth", "ulpe2e")
BOARD, SOURCE = objects.WINDOWS["brd"][0], objects.SOURCES["brd"]
ULPS = os.path.join(objects.REPO, "eagle-9.6.1", "examples", "ulps", "examples")
CMDLINE = objects.CMDLINE
NAMES = ["centroid-screamingcircuits-smd", "fabmaster", "hyperlynx", "siwave"]


def typed(cmd, ms=1200):
    return [CMDLINE, "type " + cmd, "key enter", "sleep %d" % ms]


def run(name):
    d = os.path.join(OUT, name)
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    brd = os.path.join(d, BOARD)
    shutil.copy(SOURCE, brd)
    ulp = os.path.join(ULPS, name + ".ulp").replace("\\", "/")
    s = ["wait Board", "activate", "sleep 1000"] + typed("RATSNEST;", 4000) + typed("RUN '%s';" % ulp, 8000)
    # Up to two message boxes (a warning, then "written").
    for k in range(2):
        s += ["windows", "trynew", "dump msg%d.txt" % k, "wait Board", "closenew msg%d-opened.txt" % k, "sleep 1500"]
    s += ["dump after.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(s) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", brd],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(name, "rc", r.returncode, sorted(os.listdir(d)), flush=True)


if __name__ == "__main__":
    for n in sys.argv[1:] or NAMES:
        run(n)
