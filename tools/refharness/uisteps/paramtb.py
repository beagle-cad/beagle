"""Eagle 9.6.1's parameter toolbar for each command (refharness ui): the
command typed in the board and the schematic editor, then the window's
controls and its picture, from which paramtb.md lists the toolbar's
controls and toolbar-<window>-<command>.png is the toolbar cut out (the
icons are Autodesk's: reference only, never in the repository).

    python tools/refharness/uisteps/paramtb.py [brd|sch|report ...]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "paramtb")
CMDLINE = objects.CMDLINE
COMMANDS = {
    "brd": ["LINE", "ROUTE", "MOVE", "ROTATE", "RIPUP", "POLYGON", "RECT", "CIRCLE", "ARC", "VIA",
            "HOLE", "SPLIT", "MITER", "SMASH", "DIMENSION", "FANOUT", "MEANDER", "GROUP", "SLICE", "MARK", "TEXT"],
    "sch": ["NET", "BUS", "LABEL", "JUNCTION", "LINE", "MOVE", "ROTATE", "SPLIT", "MITER", "ARC",
            "INVOKE", "ATTRIBUTE", "TEXT"],
}


def typed(cmd):
    return [CMDLINE, "type " + cmd, "key enter", "sleep 1200"]


def steps(win):
    title = objects.WINDOWS[win][1]
    s = ["wait " + title, "activate", "sleep 1000"]
    for c in COMMANDS[win]:
        s += typed(c) + ["dump p-%s.txt" % c, "snap p-%s.png" % c, "activate", "key esc", "key esc", "sleep 500"]
    return s


def run(win):
    d = os.path.join(OUT, win)
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    drawing, _ = objects.WINDOWS[win]
    src = objects.SOURCES.get(win) or objects.ref(drawing)
    shutil.copy(src, os.path.join(d, drawing))
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps(win)) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "900s", "--", os.path.join(d, drawing)],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(win, "rc", r.returncode)


def toolbar(path):
    """The Parameters toolbar's place and controls in a dump."""
    place, ctrls, inside = None, [], False
    for line in open(path, encoding="utf-8", errors="replace"):
        line = line.rstrip("\n")
        m = re.match(r'^ToolBar "([^"]*)" at (-?\d+),(-?\d+) (\d+)x(\d+)', line)
        if m:
            inside = m.group(1) == "Parameters"
            if inside:
                place = tuple(int(v) for v in m.groups()[1:])
            continue
        if not inside:
            continue
        if re.match(r'^(ToolBar|StatusBar|window)', line):
            inside = False
            continue
        if line.startswith(("ListItem", "List ")):
            continue
        ctrls.append(line)
    return place, ctrls


def report():
    from PIL import Image
    out = ["# Eagle 9.6.1's parameter toolbar by command (tools/refharness/uisteps/paramtb.py)", ""]
    for win in COMMANDS:
        d = os.path.join(OUT, win)
        if not os.path.isdir(d):
            continue
        out += ["## " + win, ""]
        for c in COMMANDS[win]:
            p = os.path.join(d, "p-%s.txt" % c)
            if not os.path.exists(p):
                continue
            place, ctrls = toolbar(p)
            out += ["### " + c, ""] + ["    " + x for x in ctrls] + [""]
            png = os.path.join(d, "p-%s.png" % c)
            win_line = open(p, encoding="utf-8", errors="replace").readline()
            tb = None
            for line in open(p, encoding="utf-8", errors="replace"):
                m = re.match(r'^TitleBar "" value=".*" at (-?\d+),(-?\d+)', line)
                if m:
                    tb = (int(m.group(1)), int(m.group(2)))
                    break
            if place and os.path.exists(png):
                # The picture is of the window; the dump's places are on the
                # screen, the picture's left edge 24 pixels left of the title
                # bar's place and its top 4 above it.
                im = Image.open(png)
                wx, wy = (tb[0] - 24, tb[1] - 4) if tb else (0, 0)
                x, y, w, h = place
                box = (max(x - wx, 0), max(y - wy, 0), min(x - wx + min(w, 900), im.width), min(y - wy + h, im.height))
                if box[2] > box[0] and box[3] > box[1]:
                    im.crop(box).save(os.path.join(OUT, "toolbar-%s-%s.png" % (win, c)))
    open(os.path.join(OUT, "paramtb.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out[:80]))


if __name__ == "__main__":
    args = sys.argv[1:] or ["brd", "sch", "report"]
    for a in args:
        if a == "report":
            report()
        else:
            run(a)
