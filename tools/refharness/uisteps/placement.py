"""Where Eagle 9.6.1 opens its dialogs, measured on the visible desktop
(refharness ui -visible): the board window put at two places and sizes,
each dialog opened and its frame recorded (winfo), then the part
dialogs (Properties, Name, Value) with the cursor and the part at
different places, and a dialog moved by hand then opened again. Only on
a desktop nobody is using. Output under
eagle-ui/visible/placement/<case>/.

    python tools/refharness/uisteps/placement.py [case ...]
"""
import os
import sys

os.environ["REFHARNESS_VISIBLE"] = "1"
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import route  # noqa: E402
import visible  # noqa: E402

typed, cm, BRD = route.typed, visible.cm, visible.BRD
SCH = visible.SCH
objects = visible.objects
CAP, C = objects.CAP  # a small part: its name, its origin
LARGE = objects.LARGE  # a larger one

# The commands that open a dialog, with how each is closed.
BOARD = [("display", "DISPLAY"), ("grid", "GRID"), ("add", "ADD"), ("drc", "DRC"), ("auto", "AUTO"),
         ("class", "CLASS"), ("set", "SET"), ("info", "INFO " + CAP), ("name", "NAME " + CAP), ("value", "VALUE " + CAP),
         ("text", "TEXT"), ("script", "SCRIPT nosuchfile.scr")]
SCHEMATIC = [("display", "DISPLAY"), ("add", "ADD"), ("erc", "ERC"), ("invoke", "INVOKE")]


def opened(name, cmd, title):
    s = ["wait " + title, "dump %s-board.txt" % name, "mark"] + typed(cmd) + ["trynew", "sleep 800", "winfo %s.txt" % name, "snap %s.png" % name,
                                                   "key esc", "sleep 800", "closenew", "sleep 400"]
    return s + ["wait " + title, "activate", "key esc", "sleep 400"]


def window_at(x, y, w, h, title):
    return ["wait " + title, "activate", "sleep 2000", "resize %d %d %d %d" % (x, y, w, h), "sleep 1000",
            "winfo window.txt", "dump board.txt"]


CASES = {
    # The board window left and high, then right and low, smaller.
    "board-a": (BRD, "Board", (40, 40, 1600, 1000), BOARD),
    "board-b": (BRD, "Board", (1900, 500, 1200, 800), BOARD),
    "sch-a": (SCH, "Schematic", (40, 40, 1600, 1000), SCHEMATIC),
    "sch-b": (SCH, "Schematic", (1900, 500, 1200, 800), SCHEMATIC),
}


def part_cases():
    """INFO of the small part with the cursor at three places, the part in
    the middle of the view; then with it out of the view; then INFO by a
    click on it."""
    s = window_at(40, 40, 1600, 1000, "Board") + typed("GRID MM 1.27;") + typed("WINDOW (%g %g) 4;" % C)
    for i, p in enumerate([(0.5, 0.5), (0.1, 0.1), (0.9, 0.85)]):
        s += cm("move", p, 600) + ["mark"] + typed("INFO " + CAP) + ["trynew", "sleep 800", "winfo info-cur%d.txt" % i,
                                                                 "key esc", "sleep 800", "wait Board"]
        s += cm("move", p, 300) + ["mark"] + typed("NAME " + CAP) + ["trynew", "sleep 800", "winfo name-cur%d.txt" % i,
                                                                 "key esc", "sleep 800", "wait Board", "activate",
                                                                 "key esc", "sleep 400"]
    s += typed("WINDOW (%g %g) 4;" % (C[0] + 60, C[1] + 40)) + cm("move", (0.5, 0.5), 600)
    s += ["mark"] + typed("INFO " + CAP) + ["trynew", "sleep 800", "winfo info-off.txt", "key esc", "sleep 800",
                                         "wait Board"]
    s += typed("WINDOW (%g %g) 4;" % C) + typed("INFO") + cm("move", (0.5, 0.5), 600) + ["mark"]
    s += cm("click", (0.5, 0.5), 600) + ["trynew", "sleep 800", "winfo info-click.txt", "snap info-click.png",
                                          "key esc", "sleep 800", "wait Board", "activate", "key esc"]
    visible.run("placement", "part", BRD, s)


def view(c, dx=0, dy=0, w=40):
    """WINDOW of a region w mm wide round c + (dx, dy), as high as the
    canvas's shape."""
    x, y, h = c[0] + dx, c[1] + dy, w * 770 / 1498
    return typed("WINDOW (%g %g) (%g %g);" % (x - w / 2, y - h / 2, x + w / 2, y + h / 2))


def shown(name, title):
    """The dialog's frame, then the board with it open."""
    return ["trynew", "sleep 800", "winfo %s.txt" % name, "wait Board", "snap %s.png" % name, "wait " + title,
            "key esc", "sleep 800", "wait Board", "activate", "key esc", "sleep 400"]


def near():
    """INFO of the small part typed, with it in the middle, at the left,
    right, top and bottom of the view and out of it; INFO, NAME and VALUE
    by a click on it in the middle; INFO of a larger part in the middle."""
    s = window_at(40, 40, 1600, 1000, "Board") + typed("GRID MM 1.27;")
    for name, dx, dy in [("mid", 0, 0), ("left", 12, 0), ("right", -12, 0), ("top", 0, -7), ("bottom", 0, 7),
                         ("off", 40, 0), ("offtop", 0, -25)]:
        s += view(C, dx, dy) + ["mark"] + typed("INFO " + CAP) + shown("info-" + name, "Properties")
    s += view(C, w=40) + cm("move", (0.5, 0.5), 400)
    for cmd, title in [("INFO", "Properties"), ("NAME", "Name"), ("VALUE", "Value")]:
        # A track near the part's origin: Eagle asks, the right button goes
        # on to the part, the left takes it. (The synthetic pair's C1 has
        # none: there the first click may take it at once.)
        s += typed(cmd) + cm("move", (0.5, 0.5), 400) + cm("click", (0.5, 0.5), 800) + cm("rclick", (0.5, 0.5), 800)
        s += ["mark"] + cm("click", (0.5, 0.5), 800)
        s += shown("click-" + cmd.lower(), title)
    s += view(C, w=10) + ["mark"] + typed("INFO " + CAP) + shown("info-zoom", "Properties")
    s += view(LARGE[1]) + ["mark"] + typed("INFO " + LARGE[0]) + shown("info-u3", "Properties")
    visible.run("placement", "near", BRD, s)


TEXT = objects.TEXT


def text():
    """INFO by a click on the board's text (its origin in the middle of
    the view): the Properties frame beside the text's box shows how high
    and wide Eagle takes the box."""
    s = window_at(40, 40, 1600, 1000, "Board") + typed("GRID MM 1.27;") + view(TEXT)
    s += typed("INFO") + cm("move", (0.5, 0.5), 400) + ["mark"] + cm("click", (0.5, 0.5), 800)
    s += ["dump prompt.txt"] + shown("info-text", "Properties")
    s += view(TEXT, w=10) + typed("INFO") + cm("move", (0.5, 0.5), 400) + ["mark"] + cm("click", (0.5, 0.5), 800)
    s += shown("info-text-zoom", "Properties")
    visible.run("placement", "text", BRD, s)


def drcerr():
    """The DRC Errors window after DRC's Check, the board window at two
    places."""
    s = []
    for i, (x, y, w, h) in enumerate([(1900, 500, 1200, 800), (40, 40, 1600, 1000)]):
        s += ["wait Board", "activate", "sleep 1500", "resize %d %d %d %d" % (x, y, w, h), "sleep 1000",
              "winfo window%d.txt" % i, "mark"] + typed("DRC") + ["waitnew", "sleep 800", "mark", "click Button:Check",
                                                                  "sleep 4000", "trynew", "sleep 800",
                                                                  "winfo errors%d.txt" % i, "close", "sleep 800"]
    visible.run("placement", "drcerr", BRD, s)


SCH_PAIR = os.path.join(objects.PAIRDIR, objects.WINDOWS["sch"][0])
# A ground symbol of the schematic, and a point inside a net wire.
SUPPLY, ONNET = objects.pick("placement supply", ("GND1", "(207 132.08)"))


def gaps():
    """A supply pin moved onto another net; the editors' Options menu and
    EDIT; in a board."""
    out = os.path.join(visible.OUT, "placement", "supply", "after.sch").replace(os.sep, "/")
    s = ["wait Schematic", "activate", "sleep 3000"] + typed("GRID MM;") + ["mark"] + typed("MOVE %s %s;" % (SUPPLY, ONNET))
    s += ["sleep 1500", "trynew", "dump question.txt", "snap question.png", "key enter", "sleep 1500"]
    s += ["wait Schematic", "activate"] + typed("WRITE '%s';" % out)
    visible.run("placement", "supply", SCH_PAIR, s)
    s = ["wait Board", "activate", "sleep 2000", "key alt+o", "sleep 1200", "menudump options.txt", "snap options.png",
         "key esc", "sleep 400", "key esc", "sleep 400", "mark"] + typed("EDIT;") + ["sleep 1500", "trynew",
                                                                               "winfo edit.txt", "dump edit-dialog.txt",
                                                                               "snap edit.png", "key esc"]
    visible.run("placement", "menus", BRD, s)


def supply_answers():
    """The supply pin question answered No (Alt+N) and Cancel (Esc)."""
    for case, key in [("supply-no", "alt+n"), ("supply-cancel", "esc")]:
        out = os.path.join(visible.OUT, "placement", case, "after.sch").replace(os.sep, "/")
        s = ["wait Schematic", "activate", "sleep 3000"] + typed("GRID MM;") + typed("ADD GND@supply1 (-50 50);")
        s += ["mark"] + typed("MOVE (-50 50) %s;" % ONNET) + ["sleep 1500", "trynew", "key " + key, "sleep 1500"]
        s += ["wait Schematic", "activate", "snap after.png"] + typed("WRITE '%s';" % out)
        visible.run("placement", case, SCH_PAIR, s)


def gaps2():
    """A GND placed alone, then moved so its pin lands inside a net's wire;
    EDIT typed without its semicolon in a board."""
    out = os.path.join(visible.OUT, "placement", "supply2", "after.sch").replace(os.sep, "/")
    s = ["wait Schematic", "activate", "sleep 3000"] + typed("GRID MM;") + typed("ADD GND@supply1 (-50 50);")
    s += ["mark"] + typed("MOVE (-50 50) %s;" % ONNET) + ["sleep 1500", "trynew", "dump question.txt",
                                                             "snap question.png", "key enter", "sleep 1500"]
    s += ["wait Schematic", "activate"] + typed("WRITE '%s';" % out)
    visible.run("placement", "supply2", SCH_PAIR, s)
    s = ["wait Board", "activate", "sleep 2000", "mark"] + typed("EDIT") + ["sleep 2500", "trynew", "winfo edit.txt",
                                                                       "dump edit-dialog.txt", "snap edit.png",
                                                                       "key esc"]
    visible.run("placement", "edit", BRD, s)


def moved():
    """Visible Layers moved by hand, closed, opened again; and Grid."""
    s = window_at(40, 40, 1600, 1000, "Board")
    for name, cmd in [("display", "DISPLAY"), ("grid", "GRID")]:
        s += ["mark"] + typed(cmd) + ["trynew", "sleep 800", "winfo %s-0.txt" % name, "resize 2400 300 500 700",
                                       "winfo %s-moved.txt" % name, "key esc", "sleep 800", "wait Board"]
        s += ["mark"] + typed(cmd) + ["trynew", "sleep 800", "winfo %s-1.txt" % name, "key esc", "sleep 800",
                                       "wait Board", "activate", "key esc", "sleep 400"]
    visible.run("placement", "moved", BRD, s)


def main(want):
    for case in want or list(CASES) + ["part", "near", "moved"]:
        if case == "part":
            part_cases()
        elif case == "near":
            near()
        elif case == "text":
            text()
        elif case == "drcerr":
            drcerr()
        elif case == "supply-answers":
            supply_answers()
        elif case == "gaps2":
            gaps2()
        elif case == "gaps":
            gaps()
        elif case == "moved":
            moved()
        else:
            drawing, title, (x, y, w, h), cmds = CASES[case]
            s = window_at(x, y, w, h, title)
            for name, cmd in cmds:
                s += opened(name, cmd, title)
            visible.run("placement", case, drawing, s)


if __name__ == "__main__":
    main(sys.argv[1:])
