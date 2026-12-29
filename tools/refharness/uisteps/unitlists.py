"""The value lists Eagle offers for lengths by grid unit (refharness ui,
the hidden desktop): on an empty board with a text and a line, its grid in
mm, inch, mil and mic (set in the file), the TEXT and LINE parameter
toolbars (Size, Width), the Properties of the text and of the line, and
the Change button's menu with its Size and Width submenus. One Eagle run
each (after a first typed command and Esc, typed commands do not reach
Eagle). Output under eagle-ui/unitlists/; report lists
the numeric lists found.

    python tools/refharness/uisteps/unitlists.py [run] [report] [pick]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.COMMON, "unitlists")
CMDLINE = objects.CMDLINE
TITLE = "Board"
# The Change button's menu: the place of Size and Width in it (an empty
# board's), reached with the keyboard (menuclick doesn't open a submenu).
CHANGE_ITEMS = {"size": 20, "width": 27}

# The board: a text and a line at (10.16 10.16) mm, whole in every unit.
OBJECTS = ('<text x="10.16" y="10.16" size="1.778" layer="21">ABC</text>\n'
           '<wire x1="20.32" y1="0" x2="20.32" y2="20.32" width="0.254" layer="21"/>\n')
UNITS = {"mm": ("mm", "10.16", "20.32"), "inch": ("inch", "0.4", "0.8"), "mil": ("mil", "400", "800"),
         "mic": ("mic", "10160", "20320")}


def board(unit, path):
    """empty.brd with the grid in unit and the two objects."""
    s = open(os.path.join(objects.BASE, "empty.brd"), encoding="utf-8").read()
    s = re.sub(r'<grid [^>]*/>', '<grid distance="1" unitdist="%s" unit="%s" style="lines" multiple="1" '
               'display="no" altdistance="1" altunitdist="%s" altunit="%s"/>' % ((unit,) * 4), s, count=1)
    s = s.replace("<plain>", "<plain>\n" + OBJECTS, 1) if "<plain>" in s else s.replace("<plain/>", "<plain>\n" + OBJECTS + "</plain>", 1)
    open(path, "w", encoding="utf-8").write(s)


def cases(unit):
    """One typed command a run (after the first, typed commands go
    nowhere): the TEXT and LINE toolbars, INFO on the text and the line."""
    _, at, line = UNITS[unit]
    return {"tb-text": "TEXT 'X'", "tb-line": "LINE",
            "props-text": "INFO (%s %s);" % (at, at), "props-line": "INFO (%s %s);" % (line, at)}


def run():
    if os.path.isdir(OUT):
        shutil.rmtree(OUT)
    os.makedirs(OUT)
    for unit in UNITS:
        brd = os.path.join(OUT, "empty-%s.brd" % unit)
        board(unit, brd)
        for name, cmd in cases(unit).items():
            tag = "%s-%s" % (name, unit)
            s = ["wait " + TITLE, "activate", "sleep 1000", "dump %s-before.txt" % tag, CMDLINE, "mark",
                 "type " + cmd, "key enter", "sleep 2000", "dump %s.txt" % tag, "snap %s.png" % tag,
                 "trynew", "dump %s-new.txt" % tag, "snap %s-new.png" % tag]
            sf = os.path.join(OUT, "steps-%s.txt" % tag)
            open(sf, "w").write("\n".join(s) + "\n")
            r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", OUT, "-timeout", "120s", "--", brd],
                               capture_output=True, text=True)
            open(os.path.join(OUT, "run-%s.log" % tag), "w").write(r.stdout + r.stderr)
            print(tag, "rc", r.returncode)
        for sub, n in CHANGE_ITEMS.items():
            tag = "change-%s-%s" % (sub, unit)
            s = ["wait " + TITLE, "activate", "sleep 1000", "mouse click CheckBox:Change 0.5 0.5", "sleep 1500",
                 "menudump change-%s.txt" % unit] + ["key down", "sleep 100"] * n + [
                 "key right", "sleep 1500", "menudump %s.txt" % tag, "snap %s.png" % tag]
            sf = os.path.join(OUT, "steps-%s.txt" % tag)
            open(sf, "w").write("\n".join(s) + "\n")
            r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", OUT, "-timeout", "120s", "--", brd],
                               capture_output=True, text=True)
            open(os.path.join(OUT, "run-%s.log" % tag), "w").write(r.stdout + r.stderr)
            print(tag, "rc", r.returncode)


def pick():
    """What a pick in the Change button's Size submenu does (ui -visible:
    real input, on a desktop nobody is using): in an mm and an inch grid,
    the text centred, "100" picked (the 13th item, the first is focused),
    a click on the text's origin, WRITE; the sizes are in pick-<unit>.brd."""
    for unit in ("mm", "inch"):
        brd = os.path.join(OUT, "pickin-%s.brd" % unit)
        board(unit, brd)
        _, at, _ = UNITS[unit]
        out = os.path.join(OUT, "pick-%s.brd" % unit).replace(os.sep, "/")
        if os.path.exists(out):
            os.remove(out)
        typed = lambda c: [CMDLINE, "type " + c, "key enter", "sleep 1200"]  # noqa: E731
        s = (["wait " + TITLE, "activate", "sleep 1000"] + typed("WINDOW (%s %s);" % (at, at)) +
             ["activate", "mouse click CheckBox:Change 0.5 0.5", "sleep 1500"] + ["key down", "sleep 150"] *
             CHANGE_ITEMS["size"] + ["key right", "sleep 1200"] + ["key down", "sleep 150"] * 12 +
             ["snap pick-%s-menu.png" % unit, "key enter", "sleep 1000",
              "mouse click canvas:Custom 0.5 0.5", "sleep 1000", "snap pick-%s.png" % unit] +
             typed("WRITE '%s';" % out))
        sf = os.path.join(OUT, "steps-pick-%s.txt" % unit)
        open(sf, "w").write("\n".join(s) + "\n")
        env = dict(os.environ, REFHARNESS_VISIBLE="1")
        r = subprocess.run([objects.EXE, "ui", "-visible", "-steps", sf, "-out", OUT, "-timeout", "180s", "--", brd],
                           capture_output=True, text=True, env=env)
        open(os.path.join(OUT, "run-pick-%s.log" % unit), "w").write(r.stdout + r.stderr)
        got = re.findall(r'<text [^>]*size="([^"]*)"', open(out).read()) if os.path.exists(out) else "no file"
        print("pick", unit, "rc", r.returncode, "text size:", got)


def lists(path):
    """The combo boxes (or menu items) in a dump and their items."""
    out, cur = [], None
    for line in open(path, encoding="utf-8", errors="replace"):
        m = re.match(r'^(ComboBox|MenuItem) "([^"]*)"(?: value="([^"]*)")?', line)
        if m and m.group(1) == "ComboBox":
            cur = [m.group(2).replace(" Down", "") or "?", m.group(3) or "", []]
            out.append(cur)
            continue
        if m and m.group(1) == "MenuItem":
            out.append(["menu", m.group(2), []])
            cur = None
            continue
        m = re.match(r'^ListItem "([^"]*)"', line)
        if m and cur is not None:
            cur[2].append(m.group(1))
    return out


def report():
    for f in sorted(os.listdir(OUT)):
        if not f.endswith(".txt") or f.startswith(("steps", "run")) or f.endswith("-before.txt"):
            continue
        print("==", f)
        menu = []
        for name, value, items in lists(os.path.join(OUT, f)):
            if name == "menu":
                if re.match(r"^[0-9.]+$", value):
                    menu.append(value)
            elif items and re.match(r"^[0-9.]+$", items[0]):
                print("   %s [%s]: %s" % (name, value, " ".join(items)))
        if menu:
            print("   menu: " + " ".join(menu))


if __name__ == "__main__":
    for a in sys.argv[1:] or ["run", "report"]:
        {"report": report, "pick": pick}.get(a, run)()
