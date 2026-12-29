"""ROUTE by mouse and keys in Beagle against Eagle
(tools/refharness/uisteps/route2.py, eagle-ui/route2/<case>): the
same board, ROUTE clicked at the drawing points Eagle showed for its two
clicks, the case's buttons and keys between them, then the wires and vias
each added compared. The result goes to out/gui/route.md.

    python tools/pybeagle/route_compare.py [case ...]
"""
import os
import shutil
import sys
import tempfile
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, REPO  # noqa: E402

sys.path.insert(0, os.path.join(REPO, "tools", "refharness", "uisteps"))
import route2  # noqa: E402

# ROUTE2_DIR: the Eagle results to compare with (visible.py's, with real
# input, eagle-ui/visible/route2).
HIDDEN = route2.OUT
route2.OUT = os.environ.get("ROUTE2_DIR", route2.OUT)

OUT = os.path.join(REPO, "out", "gui")
BRD = route2.objects.WINDOWS["brd"][0]


def items(path):
    """The signal wires and vias of a board, rounded to 0.001 mm."""
    r = lambda v: round(float(v), 3)
    out = set()
    for sig in ET.parse(path).getroot().find("drawing/board/signals"):
        for c in sig:
            if c.tag == "wire":
                a, b = (r(c.get("x1")), r(c.get("y1"))), (r(c.get("x2")), r(c.get("y2")))
                out.add(("wire", sig.get("name"), c.get("layer"), min(a, b), max(a, b), r(c.get("width")),
                         c.get("curve") or ""))
            if c.tag == "via":
                out.add(("via", sig.get("name"), c.get("extent"), (r(c.get("x")), r(c.get("y"))), r(c.get("drill"))))
    return out


def beagle_case(case, start, end, work):
    src = os.path.join(route2.OUT, case, BRD)
    brd = os.path.join(work, case + ".brd")
    shutil.copy(src, brd)
    out = os.path.join(work, case + "-out.brd")
    b = Beagle.launch([brd])
    try:
        n = b.state()["windows"][0]["number"]
        # The harness Eagle's bend (its toolbar showed 1 in every case).
        b.exec_("GRID MM 1.27; SET WIRE_BEND 1;", window=n)
        b.exec_("WINDOW (%gmm %gmm) 4;" % route2.route.PAD, window=n)
        b.exec_("ROUTE", window=n)
        b.wait(3)
        b.click(*start, window=n)
        b.wait(3)
        # enter0: Enter right after the first click, the mouse not moved.
        b.at(*(start if case == "enter0" else end), window=n)
        b.wait(3)
        body = route2.CASES.get(case, [])
        if case.startswith("right") or case.endswith("right1"):
            k = int(case[-1])
            mods = [case.split("-")[0]] if "-" in case else []
            for _ in range(k):
                b.click(*end, button="r", mods=mods, window=n)
                b.wait(3)
        elif case == "middle":
            b.click(*end, button="m", window=n)
            b.wait(5)
        elif case in ("space", "enter"):
            b.key(case)
            b.wait(10)
        elif case == "space2":
            for _ in range(4):
                b.key("space")
                b.wait(3)
        elif case == "space-seg":
            # Space, the via's click, a second segment 2.54 mm up.
            b.key("space")
            b.wait(3)
            b.click(*end, window=n)
            b.wait(3)
            b.click(end[0], end[1] + 2.54, window=n)
            b.wait(3)
        elif case in ("middle-pick", "middle-esc"):
            b.click(*end, button="m", window=n)
            b.wait(5)
            keys = ["down", "down", "down", "enter"] if case == "middle-pick" else ["esc"]
            for k in keys:
                b.key(k)
                b.wait(3)
        elif case == "enter0":
            b.key("enter")
            b.wait(10)
        elif case in ("ignore", "push"):
            name = "radio:%s Obstacles" % case.capitalize()
            try:
                b.button(name)
            except Exception as e:
                return None, "no %s: %s" % (name, e)
            b.wait(3)
            b.at(*end, window=n)
            b.wait(3)
        if case == "enter0":
            pass
        elif body == ["DCLICK"]:
            b.click(*end, window=n)
            b.click(*end, window=n)
        else:
            b.click(*end, window=n)
        b.wait(5)
        st = b.state()["windows"][0]
        b.key("esc")
        b.key("esc")
        b.wait(3)
        b.exec_("WRITE '%s';" % out.replace("\\", "/"), window=n)
        b.wait(3)
        return out, "prompt %r, layer %s" % (st["prompt"], st["layer"])
    finally:
        b.close()


def main(cases):
    work = tempfile.mkdtemp(prefix="beagle-route-")
    report = ["# ROUTE by mouse and keys: Beagle against Eagle (tools/pybeagle/route_compare.py)", ""]
    for case in cases:
        d = os.path.join(route2.OUT, case)
        if not os.path.exists(os.path.join(d, "out.brd")):
            report.append("- %s: no Eagle result" % case)
            continue
        # The points of the hidden runs: the visible ones' first dump may
        # come before the view is in place (same clicks, same board).
        at = os.path.join(HIDDEN, "plain")
        start, end = route2.coords(os.path.join(at, "start.txt")), route2.coords(os.path.join(at, "end.txt"))
        base = items(os.path.join(d, BRD))
        eagle = items(os.path.join(d, "out.brd")) - base
        out, note = beagle_case(case, start, end, work)
        if out is None or not os.path.exists(out):
            report.append("- %s: Beagle failed: %s" % (case, note))
            continue
        beagle = items(out) - base
        same = eagle == beagle
        first = len(report)
        report.append("- %s: %s (Eagle %d new, Beagle %d new; %s)" % (case, "same" if same else "DIFFERENT",
                                                                     len(eagle), len(beagle), note))
        if not same:
            for x in sorted(eagle - beagle):
                report.append("    - Eagle only: %s" % (x,))
            for x in sorted(beagle - eagle):
                report.append("    - Beagle only: %s" % (x,))
        print(chr(10).join(report[first:]), flush=True)
    os.makedirs(OUT, exist_ok=True)
    open(os.path.join(OUT, "route.md"), "w", encoding="utf-8").write("\n".join(report) + "\n")
    print("\n".join(report))


if __name__ == "__main__":
    main(sys.argv[1:] or list(route2.CASES))
