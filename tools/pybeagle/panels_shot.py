"""Beagle's docked panels pictured for the cases Eagle's were
(tools/refharness/uisteps/panels.py): each case's commands run in the
drawing, then every window is saved under out/panels/<case>/.

    python tools/pybeagle/panels_shot.py [case ...]
"""
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, REPO  # noqa: E402
import testfix  # noqa: E402

OUT = os.path.join(REPO, "out", "panels")
BRD = testfix.path(os.path.join(REPO, "testdata", "golden", "autoroute", "{base}", "{base}.brd"))
SCH = testfix.path(os.path.join(REPO, "testdata", "parity", "base", "{base}.sch"))
# A group of one object (the synthetic board's text).
ONE = testfix.pick("panels_shot one", "(54.8 75.8) (55.2 76.2)")

CASES = {
    "sf-brd": (BRD, ["SET SELECTION_FILTER ON;", "SET SELECTTYPES ALL -AIRWIRE;",
                     "SET SELECTLAYERS NONE TOP 20;"]),
    "sf-sch": (SCH, ["SET SELECTION_FILTER ON;"]),
    "tabs-brd": (BRD, ["SET DESIGN_MANAGER ON;", "SET INSPECTOR ON;", "SET SELECTION_FILTER ON;"]),
    "insp-brd": (BRD, ["SET INSPECTOR ON;"]),
    "insp-one": (BRD, ["SET INSPECTOR ON;", "GRID MM;", "GROUP %s;" % ONE]),
    "insp-all": (BRD, ["SET INSPECTOR ON;", "GROUP ALL;"]),
    "insp-sch": (SCH, ["SET INSPECTOR ON;", "GROUP ALL;"]),
    "sheets": (SCH, ["SET SHEETS ON;"]),
    "sheets-tabs": (SCH, ["SET SHEETS ON;", "SET DESIGN_MANAGER ON;"]),
    "dm-brd": (BRD, ["SET DESIGN_MANAGER ON;"]),
    "dm-sch": (SCH, ["SET DESIGN_MANAGER ON;"]),
}


def shoot(case):
    f, cmds = CASES[case]
    d = os.path.join(OUT, case)
    os.makedirs(d, exist_ok=True)
    with Beagle.launch([f]) as b:
        b.wait(10)
        w = [x for x in b.state()["windows"] if x.get("kind") in ("board", "schematic")][0]
        b.front(window=w["number"])
        for c in cmds:
            b.exec_(c, window=w["number"])
        b.exec_("WINDOW FIT;", window=w["number"])
        b.wait(10)
        print(case, b.screenshot(os.path.join(d, "shot.png")))


if __name__ == "__main__":
    for c in sys.argv[1:] or list(CASES):
        shoot(c)
