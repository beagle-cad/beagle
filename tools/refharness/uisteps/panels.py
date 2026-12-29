"""Eagle 9.6.1's dockable panels and the remaining menu items (refharness
ui): the Design Manager (each view of the Browser, a part and a signal
picked, the "..." menus and the right button, the Filter tab), the
Inspector (nothing selected, one part, a wire, a group of everything),
the Selection Filter (its lists scrolled, picked, SET SELECTTYPES and
SELECTLAYERS, Reset, the parameter toolbar's funnel), in a board, a
schematic and the library editor; then File > New on a changed drawing,
Library > Open library..., File > Save Copy for EAGLE 7.x... and File >
Import > EAGLE drawing.... Output under eagle-ui/panels/<case>/.

    python tools/refharness/uisteps/panels.py [case ...]
"""
import os
import shutil
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import prompts  # noqa: E402

OUT = os.path.join(objects.UI, "panels")
CMDLINE = objects.CMDLINE
BRD = prompts.WINDOWS["brd"][0]
SCH = prompts.WINDOWS["sch"][0]
LBR = os.path.join(objects.BASE, "beagle-test.lbr")
SMALL_BRD = os.path.join(objects.BASE, "bgastudy-5.brd")
SMALL_SCH = objects.SMALL_SCH


def typed(*cmds):
    s = []
    for c in cmds:
        s += ["activate", CMDLINE, "type " + c, "key enter", "sleep 1200"]
    return s


def look(p):
    return ["sleep 900", "windows", "dump %s.txt" % p, "snap %s.png" % p]


def wheel(spec, n, p):
    return ["mouse wheeldown %s 0.5 0.5" % spec] * n + look(p)


def menu(top, downs, p, right=False, close=True):
    """A menu bar item, Down so many times (Right into its submenu) and
    Enter; what opened is closed again unless the steps go on in it."""
    s = ["click MenuItem:" + top, "sleep 700"] + ["key down"] * downs
    if right:
        s += ["key right", "sleep 500"]
    s += ["key enter", "sleep 2000"] + look(p)
    return s + (["closenew %s-closed.txt" % p, "mark"] if close else [])


def filename(path, button):
    """A file dialog's name given (UI Automation's value: typed keys do not
    reach its field) and its button pressed: Open or Save, the dialog's
    IDOK (a Button or a SplitButton by the dialog's style; "Button:Open"
    may be the arrow of the file name's dropdown)."""
    return ["set Edit:File name: = " + path, "sleep 400", "invoke id=1", "sleep 3000"]


def view_combo(downs, kind="brd"):
    # The Browser's View combo is right of its "View" label ("View:" in a
    # schematic).
    label = "View:" if kind.startswith("sch") else "View"
    return ["mouse click Text:%s 2.5 0.5" % label, "sleep 600"] + ["key down"] * downs + ["key enter", "sleep 1200"]


def dots(n, p):
    """The n-th "..." menu of the Design Manager's lists."""
    return ["click MenuItem:#%d" % n, "sleep 800", "menudump %s-menu.txt" % p, "key esc", "sleep 400"]


def viewsub(n, p):
    """The View submenu of the n-th "..." menu (Select all, Select none,
    View)."""
    return ["click MenuItem:#%d" % n, "sleep 800", "key down", "key down", "key down", "key right", "sleep 800",
            "menudump %s-menu.txt" % p, "key esc", "key esc", "sleep 400"]


def dm(kind):
    # Rows are clicked with the mouse where they show (a row scrolled out
    # of the list is not picked): the first rows of the middle and bottom
    # lists (Tree #2, #3; their header is 22 high).
    part = "C5" if kind.startswith("brd") else "R1"
    s = typed("SET DESIGN_MANAGER ON;") + look("a1")
    s += ["mouse click TreeItem:%s 0.5 0.5" % part] + look("a2") + dots(2, "a3") + dots(3, "a4")
    s += ["mouse rclick TreeItem:%s 0.5 0.5" % part, "sleep 800", "menudump a5-menu.txt", "key esc", "sleep 400"]
    s += ["mouse ctrl+click Tree:#2 0.3 0.1"] + look("a6")
    s += ["mouse click Tree:#3 0.3 0.1"] + look("a7")
    s += ["mouse dclick TreeItem:%s 0.5 0.5" % part, "sleep 1500"] + look("a8") + ["closenew a8-closed.txt", "mark"]
    s += ["mouse click Tree:#1 0.3 0.15"] + look("a9")
    s += view_combo(1, kind) + look("b1")
    s += ["mouse click Tree:#1 0.3 0.15"] + look("b2")
    s += ["mouse click Tree:#2 0.3 0.1"] + look("b3")
    s += ["mouse click Tree:#3 0.3 0.1"] + look("b4")
    s += ["mouse rclick Tree:#2 0.3 0.1", "sleep 800", "menudump b5-menu.txt", "key esc", "sleep 400"]
    s += viewsub(2, "b6") + viewsub(3, "b7")
    s += view_combo(1, kind) + look("c1") + dots(1, "c2")
    s += ["mouse rclick Tree:#1 0.3 0.1", "sleep 800", "menudump c3-menu.txt", "key esc", "sleep 400"]
    s += ["click CheckBox:Filter"] + look("d1")
    s += ["mouse click ComboBox:#2 0.5 0.5", "sleep 800", "dump d2.txt", "snap d2.png", "key esc", "sleep 400"]
    s += ["click CheckBox:Browser", "sleep 600"] + view_combo(1, kind) + look("e1")
    return s


def insp(kind):
    part = "C5" if kind.startswith("brd") else "R1"
    s = typed("SET INSPECTOR ON;") + look("a1") + wheel("Window:Inspector", 8, "a2")
    s += typed("SET DESIGN_MANAGER ON;") + ["click TabItem:Design Manager", "sleep 600",
                                            "mouse click TreeItem:%s 0.5 0.5" % part, "click TabItem:Inspector"] + look("b1")
    s += wheel("Window:Inspector", 6, "b2") + wheel("Window:Inspector", 10, "b3")
    s += typed("GROUP ALL;") + ["click TabItem:Inspector"] + look("c1") + wheel("Window:Inspector", 8, "c2")
    s += wheel("Window:Inspector", 12, "c3")
    return s


def selfilter(kind):
    s = typed("SET SELECTION_FILTER ON;") + look("a1")
    s += wheel("ListItem:Attribute", 3, "a2") + wheel("ListItem:Attribute", 10, "a3")
    s += typed("SET SELECTTYPES HOLE WIRE VIA;") + look("b1")
    s += typed("SET SELECTTYPES ALL -AIRWIRE;") + look("b2")
    s += typed("SET SELECTLAYERS NONE TOP 20;") + look("b3")
    s += typed("SET SELECTLAYERS NONE PRESET_TOP;") + look("b4")
    s += ["click Button:Reset"] + look("b5")
    s += ["mouse click ListItem:Circle 0.5 0.5"] + look("c1")
    s += ["mouse ctrl+click ListItem:Wire 0.5 0.5"] + look("c2")
    if kind.startswith("brd"):
        s += ["mouse click ListItem:<All> 0.5 0.5"] + look("c3")
    s += typed("SET SELECTTYPES;") + look("c4")
    s += ["click CheckBox:Selection Filter"] + look("d1") + ["click CheckBox:Selection Filter"] + look("d2")
    return s


def lbr_panels(kind):
    s = typed("EDIT R0805.pac;", "SET INSPECTOR ON;", "SET SELECTION_FILTER ON;") + look("a1")
    s += ["click TabItem:Inspector"] + look("a2") + typed("GROUP ALL;") + ["click TabItem:Inspector"] + look("a3")
    s += ["click TabItem:Selection Filter"] + look("a4")
    s += typed("EDIT R.sym;") + look("b1") + ["click TabItem:Selection Filter"] + look("b2")
    s += typed("EDIT R.dev;") + ["click MenuItem:View Alt+V", "sleep 700", "menudump b3-menu.txt", "key esc"]
    s += typed("SET DESIGN_MANAGER ON;") + look("b4")
    return s


def new_changed(kind):
    return typed("MOVE R1 (1 1);") + look("a0") + menu("File Alt+F", 1, "a1") + ["key esc", "sleep 800"] + look("a2") + \
        menu("File Alt+F", 1, "a3") + ["key n", "sleep 1500"] + look("a4")


def open_library(kind):
    return menu("Library Alt+L", 2, "a1", close=False) + filename(LBR, "Open") + look("a2") + ["wait .lbr"] + look("a3")


def write7(kind):
    d = os.path.join(OUT, kind)
    ext = os.path.splitext(SOURCES[kind][0])[1]
    name = os.path.join(d, "copy7" + ext)
    s = menu("File Alt+F", 6, "a1", close=False) + filename(name, "Save") + look("a2")
    s += ["key enter", "sleep 2000"] + look("a3")
    s += typed("WRITE 7 '%s';" % os.path.join(d, "typed7" + ext)) + look("a4") + ["key enter", "sleep 1500"] + look("a5")
    return s


def import_drawing(kind):
    src = SMALL_BRD if kind.endswith("brd") else SMALL_SCH
    # The Warning windows on the way (a conflicting net class) dumped by
    # themselves (w1, w2).
    title = "Board" if kind.endswith("brd") else "Schematic"
    return ["mark"] + menu("File Alt+F", 15 if kind.endswith("brd") else 13, "a1", right=True, close=False) + \
        filename(src, "Open") + look("a2") + ["trynew", "dump w1.txt", "wait " + title, "mark"] + \
        ["mouse move largest:Custom 0.5 0.5", "sleep 800"] + look("a3") + \
        ["mouse click largest:Custom 0.5 0.5", "sleep 1500"] + look("a4") + ["trynew", "dump w2.txt", "wait " + title] + \
        ["key esc", "sleep 800"] + look("a5")


# case: (drawing, title to wait for, steps)
SOURCES = {
    "brd-dm": (BRD, "Board", dm), "brd-insp": (BRD, "Board", insp), "brd-sf": (BRD, "Board", selfilter),
    "sch-dm": (SCH, "Schematic", dm), "sch-insp": (SCH, "Schematic", insp), "sch-sf": (SCH, "Schematic", selfilter),
    "lbr": (LBR, ".lbr", lbr_panels),
    "new-brd": (BRD, "Board", new_changed), "new-sch": (SCH, "Schematic", new_changed),
    "openlib": (BRD, "Board", open_library),
    "w7-brd": (BRD, "Board", write7), "w7-sch": (SCH, "Schematic", write7), "w7-lbr": (LBR, ".lbr", write7),
    "import-brd": (BRD, "Board", import_drawing), "import-sch": (SCH, "Schematic", import_drawing),
}


def capture(case):
    src, title, fn = SOURCES[case]
    d = os.path.join(OUT, case)
    # Emptied, not removed (an open window may hold the folder).
    os.makedirs(d, exist_ok=True)
    for x in os.listdir(d):
        x = os.path.join(d, x)
        shutil.rmtree(x) if os.path.isdir(x) else os.remove(x)
    f = os.path.join(d, os.path.basename(src))
    shutil.copy(src, f)
    steps = ["wait " + title, "mark", "activate"]
    if title != ".lbr":
        steps += typed("GRID MM;", "WINDOW FIT;")
    steps += look("start") + fn(case)
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "420s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    errs = [l.strip()[:200] for l in (r.stdout + r.stderr).splitlines() if "error" in l.lower()]
    return case, r.returncode, errs


if __name__ == "__main__":
    cases = sys.argv[1:] or list(SOURCES)
    with ThreadPoolExecutor(1) as ex:
        for case, rc, errs in ex.map(capture, cases):
            print(case, "rc", rc, *errs[:3], flush=True)
