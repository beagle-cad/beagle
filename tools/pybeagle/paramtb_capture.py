"""Beagle's parameter toolbar for each command, as
tools/refharness/uisteps/paramtb.py captures Eagle's: the command typed in
the board and the schematic, the window pictured and the toolbar cut out
(out/gui/paramtb/toolbar-<window>-<command>.png), with a sheet of all of
them beside Eagle's (sheet-<window>.png).

    python tools/pybeagle/paramtb_capture.py
"""
import os
import shutil
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, REPO  # noqa: E402

sys.path.insert(0, os.path.join(REPO, "tools", "refharness", "uisteps"))
import paramtb  # noqa: E402

OUT = os.path.join(REPO, "out", "gui", "paramtb")
SOURCES = {"brd": paramtb.objects.SOURCES["brd"], "sch": paramtb.objects.ref("{base}.sch")}


def capture(win):
    from PIL import Image
    work = tempfile.mkdtemp(prefix="beagle-paramtb-")
    path = os.path.join(work, os.path.basename(SOURCES[win]))
    shutil.copy(SOURCES[win], path)
    b = Beagle.launch([path])
    try:
        w = b.state()["windows"][0]
        n = w["number"]
        for c in paramtb.COMMANDS[win]:
            b.exec_(c, window=n)
            b.wait(6)
            shot = os.path.join(work, "p-%s.png" % c)
            b.screenshot(shot)
            # The toolbar's row, as Eagle's capture: 40 high from its left
            # edge, its first button (Layer settings) 17 in and 2 down.
            lb = [x for x in b.buttons() if x["window"] == w["title"] and x["name"] == "tb:LAYERSET"][0]
            im = Image.open(shot)
            left, top = int(lb["x"]) - 17, int(lb["y"]) - 2
            im.crop((left, top, left + 900, top + 40)).save(
                os.path.join(OUT, "toolbar-%s-%s.png" % (win, c)))
            b.key("esc")
            b.key("esc")
            b.wait(3)
    finally:
        b.close()


def sheet(win):
    from PIL import Image, ImageDraw
    rows = []
    for c in paramtb.COMMANDS[win]:
        e = paramtb.objects.find("paramtb", "toolbar-%s-%s.png" % (win, c))
        g = os.path.join(OUT, "toolbar-%s-%s.png" % (win, c))
        if os.path.exists(e) and os.path.exists(g):
            rows.append((c, Image.open(e), Image.open(g)))
    W = 90 + max(max(e.width, g.width) for _, e, g in rows)
    H = sum(e.height + g.height + 20 for _, e, g in rows)
    s = Image.new("RGB", (W, H), "white")
    d = ImageDraw.Draw(s)
    y = 0
    for c, e, g in rows:
        d.text((2, y + 8), c + " Eagle", fill="black")
        s.paste(e, (90, y))
        y += e.height + 2
        d.text((2, y + 8), "Beagle", fill="black")
        s.paste(g, (90, y))
        y += g.height + 18
    s.save(os.path.join(OUT, "sheet-%s.png" % win))


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    for win in sys.argv[1:] or ["brd", "sch"]:
        capture(win)
        sheet(win)
        print(win, "done")
