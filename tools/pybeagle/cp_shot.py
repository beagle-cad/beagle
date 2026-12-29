"""Beagle's Control Panel pictured for the cases Eagle's were
(tools/refharness/uisteps/controlpanel.py), on the same fixtures (made
again by it): the tree opened, View > Sort by type, Search in tree.
Pictures under out/controlpanel/.

    python tools/pybeagle/cp_shot.py
"""
import json
import os
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, REPO  # noqa: E402

# (The step scripts at the end of the path: they have a menus.py too.)
sys.path.append(os.path.join(REPO, "tools", "refharness", "uisteps"))
import controlpanel  # noqa: E402

OUT = os.path.join(REPO, "out", "controlpanel")
FIX = controlpanel.FIX = os.path.join(OUT, "_fixtures")


def settings(extra=None):
    s = {"Print": {"ToFile": True}, "LibraryPath": [os.path.join(FIX, "libraries")],
         "CamPath": [os.path.join(FIX, "cam")], "ProjectPath": [os.path.join(FIX, "projects")],
         "ScriptPath": [os.path.join(FIX, "scripts")], "UlpPath": [os.path.join(FIX, "ulps")],
         "DruPath": [os.path.join(FIX, "dru")], "DblPath": [os.path.join(FIX, "dbl")]}
    s.update(extra or {})
    f = os.path.join(tempfile.mkdtemp(prefix="cpshot"), "beaglerc.json")
    json.dump(s, open(f, "w"))
    return f


def item(b, name):
    for x in b.buttons():
        if x["name"] == "item:" + name and x["window"].startswith("Control Panel"):
            return x
    raise KeyError(name)


def expand(b, *names):
    """Open rows by their arrows: (name, depth) pairs (20 pixels of indent
    a level)."""
    for n, depth in names:
        r = item(b, n)
        b.native_click(x=r["x"] + depth * 20 + 10, y=r["y"] + r["h"] // 2)
        b.wait(4)


TREE = [("Libraries", 0), ("libraries", 1), ("beagle-test.lbr", 2), ("Footprints", 3), ("Symbols", 3), ("CAM Jobs", 0), ("cam", 1),
        ("Projects", 0), ("projects", 1), ("mixed", 2), ("sub", 3)]


def menu(b, top, *path):
    b.native_click("menu:%s@##MainMenuBar" % top)
    b.wait(4)
    for p in path[:-1]:
        b.native_move("menu:" + p)
        b.wait(6)
    b.native_click("item:" + path[-1])
    b.wait(6)


def select(b, name):
    r = item(b, name)
    b.native_click(x=r["x"] + 140, y=r["y"] + r["h"] // 2)
    b.wait(4)


def launch(extra=None):
    return Beagle.launch([], single=False, exe=os.environ.get("BEAGLE_EXE"), invisible=False,
                         settings=settings(extra))


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    controlpanel.fixtures()
    with launch() as b:
        b.wait(10)
        b.screenshot(os.path.join(OUT, "start.png"))
        expand(b, *TREE)
        select(b, "beagle-test.lbr")
        b.screenshot(os.path.join(OUT, "tree.png"))
        menu(b, "View", "Sort", "by type")
        b.wait(10)
        b.screenshot(os.path.join(OUT, "bytype.png"))
        menu(b, "View", "Search in tree")
        b.type("r")
        b.native_click("dlg:> Next")
        b.wait(30)
        b.screenshot(os.path.join(OUT, "search1.png"))
        b.native_click("dlg:> Next")
        b.wait(30)
        b.native_click("dlg:> Next")
        b.wait(30)
        b.screenshot(os.path.join(OUT, "search3.png"))
        menu(b, "View", "Extended mode")
        b.wait(10)
        b.screenshot(os.path.join(OUT, "extended.png"))
