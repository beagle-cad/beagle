"""Eagle's toolbar dropdown buttons, File > Generate CAM data and the icons
of Properties' Attributes list (refharness ui, the hidden desktop):

- each dropdown button (Open, Execute script, Run ULP, Zoom select,
  Layer Settings, Grid) clicked at its arrow and at its middle, the menu
  or window it opens dumped;
- Generate CAM data on the board (the window it opens);
- INFO of a part with its attributes as they come, then with one of its
  own (ATTRIBUTE <part> MYATTR), a library value overridden, a global
  attribute and an attribute placed with a position (displayed), the icon in the
  third column hovered, clicked and double clicked.

Board and schematic each in a run of their own. Output under
eagle-ui/tbmenus/<brd|sch>/.

    python tools/refharness/uisteps/tbmenus.py [part...]

With parts named (dropdowns, gencam, gencam-ok, aliases, attributes,
zoomlast: when Zoom select's Last turns on, board only) only
those, under tbmenus/<brd|sch>/<parts>/.
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "tbmenus")
# The part whose attributes are shown, and one of its technology's.
PART, LIBATTR = objects.pick("tbmenus part", ("U2", "MPN"))
BRD, SCH = objects.WINDOWS["brd"][0], objects.WINDOWS["sch"][0]
CMD = "mouse click largest:Edit 0.5 0.5"  # the command line (not the sheet combo)

DROPDOWNS = {"brd": ["Open", "Execute script", "Run ULP", "Zoom select", "Layer Settings", "Grid"],
             "sch": ["Open", "Execute script", "Run ULP", "Zoom select", "Layer Settings", "Grid"]}


def typed(title, text):
    return ["wait " + title, "activate", CMD, "type " + text, "key enter", "sleep 1500"]


def dropdowns(win, title):
    s = []
    for i, name in enumerate(DROPDOWNS[win]):
        for where, fx, fy in [("arrow", 0.86, 0.86), ("body", 0.4, 0.4)]:
            tag = "dd%d-%s" % (i, where)
            s += ["wait " + title, "activate", "mark", "mouse click MenuItem:%s %g %g" % (name, fx, fy), "sleep 1200",
                  "menudump %s-menu.txt" % tag, "windows", "dump %s-main.txt" % tag, "snap %s-main.png" % tag,
                  "trynew", "dump %s-new.txt" % tag, "snap %s-new.png" % tag,
                  "wait " + title, "closenew %s-opened.txt" % tag, "key esc", "sleep 300", "key esc", "sleep 500"]
    return s


def gencam(title):
    return ["wait " + title, "activate", "mark", "click MenuItem:File Alt+F", "sleep 800", "menudump file-menu.txt",
            "menuclick Generate CAM data", "sleep 4000", "windows", "trynew", "dump gencam.txt", "snap gencam.png",
            "wait " + title, "closenew gencam-opened.txt", "key esc", "sleep 500"]


def attributes(title, case):
    """INFO of the part, its Properties dumped, the first row's icon hovered,
    clicked and double clicked."""
    t = "attr-" + case
    return ["wait " + title, "activate", "mark", CMD, "type INFO " + PART, "key enter", "sleep 1500"] + [
        "waitnew", "dump %s.txt" % t, "snap %s.png" % t,
        "mouse move TreeItem:#1 0.5 0.5", "sleep 2000", "windows", "snap %s-hover.png" % t,
        "mouse click TreeItem:#1 0.5 0.5", "sleep 800", "dump %s-click.txt" % t, "snap %s-click.png" % t,
        "mouse dclick TreeItem:#1 0.5 0.5", "sleep 800", "windows", "dump %s-dclick.txt" % t,
        "snap %s-dclick.png" % t, "wait Properties", "click Button:Cancel", "sleep 800",
        "wait " + title, "closenew", "sleep 300"]


def gencam_ok(title):
    """Generate CAM data's OK: the window it opens next (answered with
    Cancel / Esc, nothing written)."""
    return ["wait " + title, "activate", "mark", "click MenuItem:File Alt+F", "sleep 800",
            "menuclick Generate CAM data", "sleep 4000", "trynew", "click Button:OK", "sleep 3000", "windows",
            "wait Create ZIP CAM archive", "activate", "dump gencam-ok.txt", "snap gencam-ok.png", "key esc",
            "sleep 1500", "windows", "wait " + title, "closenew gencam-ok-opened.txt", "sleep 500"]


def aliases(win, title):
    """The Zoom select, Layer Settings and Grid dropdowns' New... (the
    window it opens, cancelled), their Last after a change, and in the
    board a preset picked from the list, then Last."""
    s = []
    for i, name, change in [(3, "Zoom select", "WINDOW 2;"), (4, "Layer Settings", "DISPLAY -21;"),
                            (5, "Grid", "GRID MM 1;")]:
        tag = "al%d" % i
        s += ["wait " + title, "activate", "mark", "mouse click MenuItem:%s 0.86 0.86" % name, "sleep 1200",
              "menudump %s-menu.txt" % tag, "menuclick New...", "sleep 1500", "windows", "trynew",
              "dump %s-new.txt" % tag, "snap %s-new.png" % tag, "click Button:Cancel", "sleep 800",
              "wait " + title, "closenew %s-opened.txt" % tag, "sleep 500"]
        s += typed(title, change)
        s += ["wait " + title, "activate", "mouse click MenuItem:%s 0.86 0.86" % name, "sleep 1200",
              "menudump %s-after-menu.txt" % tag, "key esc", "sleep 500"]
        if win == "brd" and i == 4:
            for k, item in enumerate(["Preset_Top", "Last"]):
                s += ["wait " + title, "activate", "mouse click MenuItem:%s 0.86 0.86" % name, "sleep 1200",
                      "menuclick " + item, "sleep 1500", "snap %s-pick%d.png" % (tag, k),
                      "mouse click MenuItem:%s 0.86 0.86" % name, "sleep 1200",
                      "menudump %s-pick%d-menu.txt" % (tag, k), "key esc", "sleep 500"]
    return s


def zoomlast(title):
    """When Zoom select's Last turns on: a WINDOW alias defined, picked
    from the list, then a typed zoom, WINDOW FIT and Last picked."""
    def menu(tag):
        return ["wait " + title, "activate", "mouse click MenuItem:Zoom select 0.86 0.86", "sleep 1200",
                "menudump zl-%s.txt" % tag]

    s = typed(title, "WINDOW = V1 (0 0) (20 20);")
    s += menu("defined") + ["menuclick V1", "sleep 1500"]
    s += menu("picked") + ["key esc", "sleep 500"]
    s += typed(title, "WINDOW 2;")
    s += menu("zoomed") + ["key esc", "sleep 500"]
    s += typed(title, "WINDOW FIT;")
    s += menu("fit") + ["menuclick Last", "sleep 1500"]
    s += menu("last") + ["key esc", "sleep 500"]
    return s


def steps(win, title, parts):
    s = ["wait " + title, "activate", "dump window.txt", "snap window.png"]
    if "dropdowns" in parts:
        s += dropdowns(win, title)
    if win == "brd" and "gencam" in parts:
        s += gencam(title)
    if win == "brd" and "gencam-ok" in parts:
        s += gencam_ok(title)
    if "aliases" in parts:
        s += aliases(win, title)
    if win == "brd" and "zoomlast" in parts:
        s += zoomlast(title)
    if "attributes" not in parts:
        return "\n".join(s) + "\n"
    s += attributes(title, "plain")
    s += typed(title, "ATTRIBUTE %s MYATTR 'mine';" % PART)
    s += attributes(title, "own")
    s += typed(title, "ATTRIBUTE %s %s '7';" % (PART, LIBATTR))
    s += attributes(title, "overridden")
    s += typed(title, "ATTRIBUTE * GLOBALX 'global';")
    s += attributes(title, "global")
    s += typed(title, "ATTRIBUTE %s SHOWN 'shown' R0 (0 0);" % PART)
    s += attributes(title, "shown")
    return "\n".join(s) + "\n"


def main():
    # Which parts to capture: all by default, else those named.
    parts = sys.argv[1:] or ["dropdowns", "gencam", "gencam-ok", "aliases", "attributes"]
    for win, drawing, title in [("brd", BRD, "Board"), ("sch", SCH, "Schematic")]:
        out = os.path.join(OUT, win, "-".join(parts)) if sys.argv[1:] else os.path.join(OUT, win)
        if os.path.isdir(out):
            shutil.rmtree(out)
        os.makedirs(out)
        for f in (BRD, SCH):
            shutil.copy(objects.ref(f), out)
        sf = os.path.join(out, "steps.txt")
        open(sf, "w").write(steps(win, title, parts))
        r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", out, "-timeout", "600s", "--",
                            os.path.join(out, drawing)], capture_output=True, text=True)
        open(os.path.join(out, "run.log"), "w").write(r.stdout + r.stderr)
        print(win, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    main()
