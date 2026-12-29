"""The checks posted input cannot make in Eagle 9.6.1, run on the visible
desktop with real input (refharness ui -visible): keys and the middle
button while ROUTE is begun, the alternate grid with Alt held, scroll bar
clicks, a schematic's sheet thumbnails, the Control Panel. Only on a
desktop nobody is using: the cursor and keyboard are taken over. Output
under eagle-ui/visible/<group>/<case>/.

    python tools/refharness/uisteps/visible.py [group[:case,...] ...]
"""
import os
import shutil
import subprocess
import sys

os.environ["REFHARNESS_VISIBLE"] = "1"
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import route  # noqa: E402
import route2  # noqa: E402

OUT = os.path.join(objects.UI, "visible")
CANVAS = "canvas:Custom"
m, typed = route2.m, route.typed
END = route2.END
END2 = (0.62, 0.30)

# More ROUTE cases: the steps between the first click and the last.
route2.CASES.update({
    "space2": ["activate", "key space", "sleep 800", "snap space-1.png", "key space", "sleep 800",
               "snap space-2.png", "key space", "sleep 800", "snap space-3.png", "key space", "sleep 800",
               "snap space-4.png"],
    # Space, a click (the via), then a second segment.
    "space-seg": ["activate", "key space", "sleep 800"] + m("click", END, 1000) + m("move", END2, 800)
    + ["snap seg2.png"] + m("click", END2, 1000) + m("move", (END2[0] + 0.05, END2[1]), 800),
    # The middle button's Layer dialog: the third row down (16 Bottom), OK.
    "middle-pick": ["mark"] + m("mclick", END, 1500) + ["waitnew", "dump layer.txt", "snap layer.png",
                                            "key down", "key down", "key down", "sleep 300", "snap layer-16.png",
                                            "key enter", "sleep 800", "wait Board", "snap picked.png"]
    + m("move", (END[0] + 0.001, END[1]), 400) + m("move", END, 600),
    # Enter right after the first click: Quick Route of the whole airwire.
    "enter0": ["ENTER0"],
    # Esc in the Layer dialog.
    "middle-esc": ["mark"] + m("mclick", END, 1500) + ["waitnew", "key esc", "sleep 800", "wait Board"]
    + m("move", END, 600),
})

_steps = route2.steps


def steps(case):
    if route2.CASES[case] == ["ENTER0"]:
        s = ["wait Board", "activate", "sleep 1000"] + typed("GRID MM 1.27;")
        s += typed("WINDOW (%gmm %gmm) 4;" % route.PAD)
        s += typed("ROUTE") + m("click", route2.START) + ["activate", "key enter", "sleep 4000", "snap enter0.png",
                                                          "dump after.txt"]
        s += ["activate", "key esc", "sleep 600", "key esc", "sleep 600"]
        s += typed("WRITE '%s';" % os.path.join(route2.OUT, case, "out.brd").replace(os.sep, "/"))
        return s
    return _steps(case)


route2.steps = steps


def enter_short(cases=None):
    """Enter while routing a short vertical airwire: ROUTE typed from its
    end, the cursor at two points further along it, Enter."""
    # x, where it starts, the cursor's two heights.
    x, start, *ys = objects.pick("visible short airwire", (92, 57.2, 59.69, 62.23))
    for case, y in zip(("enter-short", "enter-short2"), ys):
        if cases and case not in cases:
            continue
        s = ["wait Board", "activate", "sleep 1000"] + typed("GRID MM 1.27;") + typed("WINDOW (%g %g) 4;" % (x, y))
        s += typed("ROUTE (%g %g)" % (x, start)) + cm("move", (0.501, 0.5), 400) + cm("move", (0.5, 0.5), 800)
        s += ["dump before.txt", "snap before.png", "activate", "key enter", "sleep 4000", "snap enter.png",
              "dump after.txt", "activate", "key esc", "sleep 600", "key esc", "sleep 600"]
        s += typed("WRITE '%s';" % os.path.join(OUT, "enter", case, "out.brd").replace(os.sep, "/"))
        route.OUT = os.path.join(OUT, "enter")
        os.makedirs(route.OUT, exist_ok=True)
        run("enter", case, route.board(), s)


def middle_line(cases=None):
    """The center button in LINE (board and schematic) and in a board
    with no command: the dialog or menu it opens."""
    for case, drawing, title in [("line-brd", BRD, "Board"), ("line-sch", SCH, "Schematic")]:
        s = ["wait " + title, "activate", "sleep 2000"] + typed("LINE") + cm("move", (0.5, 0.5), 600)
        s += ["mark"] + cm("mclick", (0.5, 0.5), 1500) + ["menudump menu.txt", "snap middle.png", "trynew",
                                                           "dump dialog.txt", "snap dialog.png", "key esc", "sleep 600"]
        run("middle", case, drawing, s)
    s = ["wait Board", "activate", "sleep 2000", "mark"] + cm("mclick", (0.5, 0.5), 1500)
    s += ["menudump menu.txt", "snap middle.png", "trynew", "dump dialog.txt", "snap dialog.png", "key esc"]
    run("middle", "idle-brd", BRD, s)


def route_cases(cases=None):
    route2.OUT = os.path.join(OUT, "route2")
    for c in cases or ["plain", "space", "enter", "middle", "push", "space2", "space-seg", "middle-pick",
                       "enter0", "middle-esc"]:
        route2.run(c)


def run(group, case, drawing, steps, timeout="300s"):
    d = os.path.join(OUT, group, case)
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    args = []
    if drawing:
        dst = os.path.join(d, os.path.basename(drawing))
        shutil.copy(drawing, dst)
        args = [dst]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", timeout, "--"] + args,
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(group, case, "rc", r.returncode, flush=True)


BRD = objects.SOURCES["brd"]
P = (0.437, 0.551)  # a canvas point off the grid


def cm(what, p, ms=600):
    return ["mouse %s %s %g %g" % (what, CANVAS, p[0], p[1]), "sleep %d" % ms]


def altgrid(cases=None):
    """The coordinate display with and without Alt held, no command and
    in LINE, for the grid 1.27 mm with an alternate of 0.1 mm."""
    base = ["wait Board", "activate", "sleep 1000"] + typed("GRID MM 1.27 ALT MM 0.1;") + typed("WINDOW FIT;")
    want = cases or ["idle", "line"]
    for case in want:
        s = list(base)
        if case == "line":
            s += typed("LINE")
        for i, p in enumerate([P, (P[0] + 0.013, P[1] + 0.007)]):
            s += cm("move", p) + ["dump plain%d.txt" % i, "hold alt", "sleep 300"] + cm("move", (p[0] + 0.001, p[1]), 300)
            s += cm("move", p) + ["dump alt%d.txt" % i, "snap alt%d.png" % i, "release", "sleep 400", "key esc",
                                  "sleep 300"] + cm("move", (p[0] + 0.001, p[1]), 300) + cm("move", p)
            s += ["dump after%d.txt" % i]
        if case == "line":
            # A click with Alt held: where the wire starts.
            s += ["hold alt"] + cm("click", P) + ["release", "key esc", "sleep 300"] + cm("move", (0.6, 0.6))
            s += ["snap line.png", "key esc", "key esc", "sleep 400"]
            s += typed("WRITE '%s';" % os.path.join(OUT, "altgrid", case, "out.brd").replace(os.sep, "/"))
        run("altgrid", case, BRD, s)


def scrollbars(cases=None):
    """The coordinates at the canvas's middle before and after a click on
    each scroll bar's arrows and track."""
    s = ["wait Board", "activate", "sleep 1000"] + typed("GRID MM 1;") + typed("WINDOW FIT;") + typed("WINDOW 4;")
    s += ["dump controls.txt"] + cm("move", (0.5, 0.5)) + ["dump c0.txt"]
    clicks = [("hright", "ScrollBar:#1", 0.995, 0.5), ("hleft", "ScrollBar:#1", 0.005, 0.5),
              ("htrack", "ScrollBar:#1", 0.85, 0.5), ("vdown", "ScrollBar:#2", 0.5, 0.995),
              ("vup", "ScrollBar:#2", 0.5, 0.005), ("vtrack", "ScrollBar:#2", 0.5, 0.9)]
    for name, sb, fx, fy in clicks:
        s += ["snap %s-before.png" % name, "mouse click %s %g %g" % (sb, fx, fy), "sleep 800"]
        s += cm("move", (0.501, 0.5), 300) + cm("move", (0.5, 0.5)) + ["dump %s.txt" % name, "snap %s.png" % name]
    run("scroll", "board", BRD, s)


# A schematic: one of several sheets shows more of the Sheets panel (the
# synthetic one has a single sheet).
SCH = objects.ref(objects.pick("visible schematic", "{base}.sch"))


def sheets(cases=None):
    """A schematic of several sheets: the window (its sheet thumbnails), a
    thumbnail's hover and its context menu, a click on another sheet."""
    if objects.SYNTH and "panel" in (cases or []):
        raise SystemExit("sheets:panel needs a schematic of several sheets")
    want = cases or ["window", "viewmenu"]
    if "window" in want:
        s = ["wait Schematic", "activate", "sleep 3000", "snap window.png", "dump controls.txt"]
        run("sheets", "window", SCH, s)
    if "viewmenu" in want:
        s = ["wait Schematic", "activate", "sleep 3000", "key alt+v", "sleep 1000", "menudump view.txt",
             "snap view.png", "key esc", "sleep 300", "key esc"]
        run("sheets", "viewmenu", SCH, s)
    if "on" in want:
        # View > Sheets.
        s = ["wait Schematic", "activate", "sleep 3000", "key alt+v", "sleep 800"]
        s += ["menuclick MenuItem:Sheets", "sleep 2000", "snap on.png", "dump on.txt"]
        s += cm("move", (-0.5, 0.5), 1500) + ["snap hover.png"]
        run("sheets", "on", SCH, s)
    if "panel" in want:
        # The panel's thumbnails: hover, right click (its menu), a click on
        # sheet 3, a double click on sheet 2; the panel's two buttons.
        s = ["wait Schematic", "activate", "sleep 3000", "key alt+v", "sleep 800", "menuclick MenuItem:Sheets",
             "sleep 2000", "mouse move ListItem:2 0.5 0.5", "sleep 1500", "snap hover2.png",
             "mouse rclick ListItem:2 0.5 0.5", "sleep 1200", "menudump menu2.txt", "snap menu2.png", "key esc",
             "sleep 500", "mouse click ListItem:3 0.5 0.5", "sleep 2000", "snap click3.png", "dump click3.txt",
             "mouse dclick ListItem:2 0.5 0.5", "sleep 2000", "snap dclick2.png", "dump dclick2.txt",
             "mouse rclick ListItem:2 0.5 1.2", "sleep 1200", "menudump menu-empty.txt", "snap menu-empty.png",
             "key esc", "sleep 500", "mouse move Button:#2 0.5 0.5", "sleep 1500", "snap button2.png"]
        run("sheets", "panel", SCH, s)


def control(cases=None):
    """The Control Panel, Eagle started with no drawing."""
    s = ["wait Control Panel", "sleep 4000", "snap panel.png", "dump panel.txt"]
    # The arrows left of the items, from the bottom up (the rows above
    # stay in place); then a click on the first library (its preview).
    for item in ["Projects", "CAM Jobs", "Scripts", "User Language Programs", "Design Rules", "Design Blocks",
                 "Libraries"]:
        s += ["mouse click TreeItem:%s -0.07 0.5" % item, "sleep 700"]
    s += ["sleep 800", "snap expanded.png", "dump expanded.txt", "mouse click TreeItem:Libraries 0.5 1.5",
          "sleep 1500", "snap library.png", "dump library.txt"]
    run("control", "panel", None, s)


GROUPS = {"route": route_cases, "enter": enter_short, "middle": middle_line, "altgrid": altgrid, "scroll": scrollbars, "sheets": sheets, "control": control}

if __name__ == "__main__":
    for g in sys.argv[1:] or list(GROUPS):
        name, _, cases = g.partition(":")
        GROUPS[name](cases.split(",") if cases else None)
