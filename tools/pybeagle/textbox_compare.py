"""Where Beagle opens Properties beside a text, against Eagle's measured on
the visible desktop (tools/refharness/uisteps/textbox.py -visible, the
frames under eagle-ui/textbox-visible*; placement.py's board text,
eagle-ui/visible/placement/text; see captures.py): the board window put
where Eagle's was, the same texts placed and seen the same way, INFO, the
frames' left and middle compared (Beagle's Properties is not Eagle's
height). Real windows on the visible desktop (the cursor is not touched).

    python tools/pybeagle/textbox_compare.py [set ...]

A set is a folder name under eagle-ui (textbox-visible-more);
one ending in -sch is compared in the schematic.
"""
import json
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle  # noqa: E402
import testfix  # noqa: E402
import placement_compare as pc  # noqa: E402

objects = pc.objects
SETS = sys.argv[1:] or ["textbox-visible", "textbox-visible-scale", "textbox-visible-sizes",
                        "textbox-visible-cells", "textbox-visible-chars"]
SCH = all(x.endswith("-sch") for x in SETS)
DRAWING = os.path.join(objects.PAIRDIR, testfix.NAME + (".sch" if SCH else ".brd"))
rows = []


def frame(path):
    m = re.search(r"rect=(-?\d+),(-?\d+) (\d+)x(\d+)", open(path, encoding="utf-8").readline())
    return tuple(map(int, m.groups()))


def compare(label, e, g):
    # The left, and the middle (the frame's top plus half its height).
    d = (g[0] - e[0], (g[1] + g[3] / 2) - (e[1] + e[3] / 2))
    rows.append((label, e, g, d))
    print("%-28s eagle %-22s beagle %-22s  left %+d middle %+.1f" % (label, e, g, d[0], d[1]), flush=True)


def info(b, w, cmd, label, e):
    b.exec_(cmd, window=w)
    hw = pc.opened(b, "Properties")
    if hw:
        compare(label, e, pc.rect(hw))
    else:
        print(label, "did not open", flush=True)
    b.key("esc")
    b.wait(6)
    b.key("esc")
    b.wait(4)


def main():
    b = Beagle.launch([DRAWING], hidden=False, single=False, invisible=False)
    try:
        b.wait(30)
        board = pc.find(b, "1 Schematic" if SCH else "1 Board")
        w = b.window("schematic" if SCH else "board")["number"]
        pc.user32.MoveWindow(board, 40, 40, 1600, 1000, True)
        b.wait(20)
        # placement.py's board text, 40 and 10 mm across.
        pc.W = w
        for case, width in (() if SCH else (("info-text", 40), ("info-text-zoom", 10))):
            pc.view(b, objects.TEXT, w=width)
            info(b, w, "INFO (%g %g);" % objects.TEXT, "board text " + case,
                 frame(objects.find("visible", "placement", "text", case + ".txt")))
        b.exec_("GRID MM; CHANGE FONT VECTOR; CHANGE LAYER %d;" % (97 if SCH else 21), window=w)
        for s in SETS:
            d = objects.find(s)
            if not os.path.isdir(d):
                continue
            cs = json.load(open(os.path.join(d, "textbox.json")))
            # Away from the other sets' texts.
            dy = 200 * SETS.index(s)
            for c in cs:
                if "rect" in c:
                    r = c["rect"]
                    b.exec_("RECT (%g %g) (%g %g);" % (r[0], r[1] + dy, r[2], r[3] + dy), window=w)
                else:
                    rot = c["rot"] if isinstance(c["rot"], str) else "R%d" % c["rot"]
                    if "layer" in c:
                        b.exec_("CHANGE LAYER %d;" % c["layer"], window=w)
                    b.exec_("CHANGE SIZE %g; CHANGE RATIO %d; CHANGE ALIGN %s; TEXT '%s' %s (%g %g);" % (
                        c["size"], c.get("ratio", 8), c.get("align", "bottom-left"), c["text"], rot, c["x"],
                        c["y"] + dy), window=w)
                b.wait(2)
                b.key("esc")
                b.wait(2)
            for c in cs:
                f = os.path.join(d, c["name"] + ".txt")
                if not os.path.exists(f):
                    continue
                v = c["view"]
                b.exec_("WINDOW (%g %g) (%g %g);" % (v[0], v[1] + dy, v[2], v[3] + dy), window=w)
                b.wait(4)
                label = "%s %s" % (s[len("textbox-visible"):] or "-", c["name"])
                if "text" in c:
                    label += " %s %g r%d %s %s" % (c["text"], c["size"], c.get("ratio", 8), c["rot"],
                                                    c.get("align", ""))
                info(b, w, "INFO (%g %g);" % (c["pick"][0], c["pick"][1] + dy), label, frame(f))
    finally:
        b.close()
    bad = [r for r in rows if abs(r[3][0]) > 2 or abs(r[3][1]) > 2]
    print("%d of %d within 2 pixels" % (len(rows) - len(bad), len(rows)))
    for r in bad:
        print("  off:", r[0], r[3])


if __name__ == "__main__":
    main()
