"""How Eagle 9.6.1 shows some of the Settings it keeps as preferences
(refharness ui): signal names on pads and traces, via lengths, pad names,
the highlight brightness (SHOW), Auto set route width and drill (ROUTE on
an airwire), and file locking (the lock file). Each case runs in its own
Eagle on the pair's routed board, zoomed in on a via, and snaps the canvas
at three zooms. Output under eagle-ui/settings/<case>/.

    python tools/refharness/uisteps/settings.py [case ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "settings")
EXE = objects.EXE
SRC = objects.SOURCES["brd"]
CMDLINE = objects.CMDLINE
AT = objects.VIA  # a GND via with a wire ending on it, near pads
ONVIA = "(%gmm %gmm)" % AT
# The points of the routing cases: a routed signal, a pad of it where its
# route starts once it is ripped up and a view beside that; a pad of R1 with
# an airwire on the unrouted board; the middle wire of a routed signal; the
# start on a GND pad and the end of a route.
SIG, SIGPAD, SIGVIEW, R1PAD, MIDWIRE, GNDROUTE = objects.pick("settings points", (
    "D0", "(35.555mm 42.7mm)", "(35.555mm 44.5mm)", "(25.08mm 45mm)", "(22.25mm 37.5mm)", "(38mm 65.05mm) (39.2mm 66.8mm)"))
UNROUTED = objects.ref(objects.pick("settings unrouted", "{base}-bare.brd"))


def typed(*cmds):
    out = []
    for c in cmds:
        out += [CMDLINE, "type " + c, "key enter", "sleep 1000"]
    return out


def zooms(p):
    """The canvas at the start zoom and two, four times closer."""
    out = []
    for i, z in enumerate(("", "WINDOW 2;", "WINDOW 2;")):
        if z:
            out += typed(z)
        out += ["sleep 800", "snap %s-z%d.png" % (p, i)]
    return out


def misc(*toggles):
    """Toggle Misc check boxes of the Settings dialog, then OK."""
    out = ["mark"] + typed("SET")[:-1] + ["sleep 1500", "waitnew", "sleep 500", "click TabItem:Misc", "sleep 500"]
    for t in toggles:
        out += ["click CheckBox:" + t, "sleep 300"]
    out += ["dump misc.txt", "click Button:OK", "sleep 1000", "closenew", "wait Board", "activate"]
    return out


def highlight(key):
    """Set the Highlight slider to its end (key end) or start (key home)."""
    return ["mark"] + typed("SET")[:-1] + ["sleep 1500", "waitnew", "sleep 500", "click TabItem:Colors", "sleep 500",
                                 "click Slider:Highlight", "key " + key, "sleep 300", "dump colors.txt",
                                 "click Button:OK", "sleep 1000", "closenew", "wait Board", "activate"]


def colors(*steps):
    """Steps on the Settings dialog's Colors tab, then OK."""
    return ["mark"] + typed("SET")[:-1] + ["sleep 1500", "waitnew", "sleep 500", "click TabItem:Colors", "sleep 500"] +         list(steps) + ["dump colors.txt", "click Button:OK", "sleep 1000", "closenew", "wait Board", "activate"]


CASES = {
    "default": zooms("d"),
    "names-off": misc("Display signal names on pads", "Display signal names on traces") + zooms("n"),
    "all-off": misc("Display pad names", "Display signal names on pads", "Display signal names on traces",
                    "Display via lengths") + zooms("o"),
    "pads-only": misc("Display signal names on pads", "Display signal names on traces",
                      "Display via lengths") + zooms("p"),
    "show": typed("SHOW GND") + ["sleep 800", "snap s-128.png", "key esc", "key esc"] + highlight("home") + typed("SHOW GND") +
            ["sleep 800", "snap s-0.png", "key esc", "key esc"] + highlight("end") + typed("SHOW GND") + ["sleep 800", "snap s-255.png"],
    # High Contrast at the default hue, then hue at its start (key home).
    "contrast": colors("click CheckBox:High Contrast", "sleep 300") + typed("SHOW GND") +
                ["sleep 800", "snap h-on.png", "key esc", "key esc"] +
                colors("click Slider:Highlight#2", "key home", "sleep 300") + typed("SHOW GND") +
                ["sleep 800", "snap h-hue.png"],
    # The Hue slider's range (High Contrast on): its end, then its start.
    "hue-range": colors("click CheckBox:High Contrast", "sleep 300", "click Slider:Highlight#2", "key end",
                        "sleep 300", "dump hue-end.txt", "key home", "sleep 300", "dump hue-home.txt",
                        "click CheckBox:High Contrast", "sleep 300"),
    # Live DRC (on by default): R1 moved onto the via; then SET LIVE_DRC
    # OFF and R2 moved there too.
    "livedrc": typed("MOVE R1 %s;" % ONVIA) + ["sleep 3000", "snap l-on.png"] +
               ["mark", "click Button:DRC Errors", "sleep 1500", "trynew", "dump l-errors.txt", "snap l-errors.png",
                "closenew", "wait Board", "activate"] +
               typed("UNDO;", "SET LIVE_DRC OFF;", "MOVE R2 %s;" % ONVIA) + ["sleep 3000", "snap l-off.png"],
    # User interface > Detect Board Shape off: how the board's surroundings
    # look (WINDOW FIT shows them).
    "boardshape": typed("WINDOW FIT;") + ["sleep 800", "snap b-on.png", "mark", "click MenuItem:Options Alt+O",
                  "sleep 700", "key down", "key down", "key down", "key enter", "sleep 1500", "waitnew", "sleep 500",
                  "click CheckBox:Detect Board Shape", "sleep 300", "dump ui.txt", "click Button:OK", "sleep 1500",
                  "closenew", "wait Board", "activate", "sleep 800", "snap b-off.png"],
    # ROUTE started with a click on a ripped up signal's pad, the mouse moved:
    # the route being drawn, with the unfinished routes fill style on
    # (Eagle's default) and off.
    "routing2": typed("RIPUP %s;" % SIG, "WINDOW %s;" % SIGPAD, "ROUTE") +
                ["mouse click largest:Custom 0.5 0.5", "sleep 500", "mouse move largest:Custom 0.55 0.4", "sleep 300",
                 "mouse move largest:Custom 0.6 0.3", "sleep 800", "snap r2-on.png", "key esc", "key esc", "key esc"] +
                colors("click CheckBox:Use different fill style for unfinished routes", "sleep 300") +
                typed("ROUTE") +
                ["mouse click largest:Custom 0.5 0.5", "sleep 500", "mouse move largest:Custom 0.55 0.4", "sleep 300",
                 "mouse move largest:Custom 0.6 0.3", "sleep 800", "snap r2-off.png", "key esc", "key esc", "key esc"],
    # On the unrouted board: ROUTE started with a click on a pad of R1, the
    # mouse moved away; with the unfinished routes fill style on (Eagle's
    # default) and off.
    "routing3": ("base", typed("WINDOW %s;" % R1PAD, "ROUTE") +
                 ["mouse click largest:Custom 0.5 0.5", "sleep 600", "mouse move largest:Custom 0.6 0.4",
                  "sleep 300", "mouse move largest:Custom 0.7 0.3", "sleep 800", "dump r3-on.txt", "snap r3-on.png",
                  "key esc", "key esc", "key esc"] +
                 colors("click CheckBox:Use different fill style for unfinished routes", "sleep 300") +
                 typed("ROUTE") +
                 ["mouse click largest:Custom 0.5 0.5", "sleep 600", "mouse move largest:Custom 0.6 0.4",
                  "sleep 300", "mouse move largest:Custom 0.7 0.3", "sleep 800", "dump r3-off.txt", "snap r3-off.png"]),
    # The status bar's mark: the routed board, R1 moved onto the via (a
    # live DRC error), the mark clicked; and the unrouted board after a
    # move (airwires only).
    "livemark": typed("MOVE R1 %s;" % ONVIA) + ["sleep 3000", "dump m-on.txt", "snap m-on.png", "mark",
                "mouse click largest:Custom 0.99 0.99", "sleep 300"] + ["windows"],
    "livemark-base": ("base", typed("MOVE R1 (20mm 20mm);") + ["sleep 3000", "dump b-on.txt", "snap b-on.png"]),
    # ROUTE from a ripped up signal's airwire, the mouse moved
    # away: the route being drawn, with the fill style for unfinished
    # routes on (Eagle's default) and off.
    "routing": typed("RIPUP %s;" % SIG, "WINDOW 2;", "WINDOW %s;" % SIGVIEW, "ROUTE " + SIGPAD) +
               ["mouse move largest:Custom 0.6 0.3", "sleep 500", "mouse move largest:Custom 0.65 0.3",
                "sleep 800", "snap r-on.png", "key esc", "key esc", "key esc"] +
               colors("click CheckBox:Use different fill style for unfinished routes", "sleep 300") +
               typed("ROUTE " + SIGPAD) +
               ["mouse move largest:Custom 0.6 0.3", "sleep 500", "mouse move largest:Custom 0.65 0.3",
                "sleep 800", "snap r-off.png", "key esc", "key esc", "key esc"],
    # ROUTE on GND's airwire (its class has a width) with Auto set route
    # width and drill on, and off; the wires are read from the files.
    "autowidth": misc("Auto set route width and drill") +
                 typed("RIPUP GND;", "CHANGE WIDTH 0.3;", "ROUTE %s;" % GNDROUTE,
                       "WRITE on.brd;"),
    "autowidth-off": typed("RIPUP GND;", "CHANGE WIDTH 0.3;", "ROUTE %s;" % GNDROUTE,
                           "WRITE off.brd;"),
    # A signal's middle wire deleted: its other wires are an unfinished route.
    "pending": typed("DELETE %s;" % MIDWIRE, "WINDOW 2;") + ["sleep 800", "snap u-on.png"] +
               colors("click CheckBox:Use different fill style for unfinished routes", "sleep 300") +
               ["sleep 800", "snap u-off.png"],
}


NL = chr(10)


def capture_lock():
    """SET LOCKING ON in one Eagle (killed at the end, so its lock stays),
    then the same file opened by a second Eagle: its question."""
    d = os.path.join(OUT, "lock")
    os.makedirs(d, exist_ok=True)
    for n in os.listdir(d):
        os.remove(os.path.join(d, n))
    f = os.path.join(d, os.path.basename(SRC))
    shutil.copy(SRC, f)
    runs = [["wait Board", "activate"] + typed("SET LOCKING ON;") + ["sleep 1500"],
            ["wait File locking", "sleep 800", "dump locked.txt", "snap locked.png"],
            # Ignore, then WRITE to the same file and to another.
            ["wait File locking", "sleep 800", "click Button:Ignore", "sleep 1000", "wait Board", "activate",
             "mark"] + typed("WRITE;") + ["sleep 1000", "trynew", "dump write.txt", "snap write.png", "key esc",
                                          "sleep 500", "closenew", "wait Board", "activate", "mark"] +
            typed("WRITE other.brd;") + ["sleep 1000", "trynew", "dump write-other.txt", "closenew"],
            # Ignore, an edit, WRITE and OK on its warning: is the file written?
            ["wait File locking", "sleep 800", "click Button:Ignore", "sleep 1000", "wait Board", "activate"] +
            typed("GRID MM;", "MOVE R1 (30 30);") + ["mark"] + typed("WRITE;") +
            ["sleep 1000", "trynew", "click Button:OK", "sleep 1500", "trynew", "dump after-ok.txt", "snap after-ok.png",
             "closenew"],
            # Delete lock: the lock file after it.
            ["wait File locking", "sleep 800", "click Button:Delete lock", "sleep 1500", "windows"]]
    for i, steps in enumerate(runs):
        sf = os.path.join(d, "steps%d.txt" % i)
        open(sf, "w").write(NL.join(steps) + NL)
        r = subprocess.run([EXE, "ui", "-steps", sf, "-out", d, "-timeout", "120s", "--", f], capture_output=True, text=True)
        open(os.path.join(d, "run%d.log" % i), "w").write(r.stdout + r.stderr)
        print("lock run", i, "rc", r.returncode, sorted(os.listdir(d)), flush=True)
        for n in os.listdir(d):
            if n.endswith(".lck"):
                shutil.copy(os.path.join(d, n), os.path.join(d, "lock-content%d.txt" % i))


def capture(case):
    acts = CASES[case]
    src = SRC
    if isinstance(acts, tuple):
        src, acts = UNROUTED, acts[1]
    d = os.path.join(OUT, case)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    f = os.path.join(d, os.path.basename(SRC))
    shutil.copy(src, f)
    x, y = AT
    steps = ["wait Board", "mark", "activate"] + typed("GRID MM;", "WINDOW FIT;", "WINDOW 4;",
                                                       "WINDOW (%gmm %gmm);" % (x, y)) + acts
    steps += ["key esc", "sleep 300", "closenew", "dir"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(s for s in steps if s != "dir") + "\n")
    r = subprocess.run([EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    for c in sys.argv[1:] or list(CASES):
        capture_lock() if c == "lock" else capture(c)
