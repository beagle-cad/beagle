"""Eagle 9.6.1's sixteen fill patterns (refharness ui): a board with
layers 101-116 filled with patterns 0-15, a white rectangle on each,
pictured; each pattern's repeating tile is read from the picture (on
pixels: brighter than the background). Output under
eagle-ui/fillpat/, fillpat.md (the tiles as text).

    python tools/refharness/uisteps/fillpat.py [run|report]
"""
import os
import shutil
import subprocess
import sys
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.COMMON, "fillpat")
CMDLINE = objects.CMDLINE
SIZE, STEP = 8.0, 10.0  # each rectangle (mm) and their pitch


def board():
    t = ET.parse(os.path.join(objects.BASE, "empty.brd"))
    d = t.getroot().find("drawing")
    layers = d.find("layers")
    plain = d.find("board/plain")
    for i in range(16):
        n = 101 + i
        ET.SubElement(layers, "layer", number=str(n), name="Fill%d" % i, color="15", fill=str(i),
                      visible="yes", active="yes")
        x = (i % 8) * STEP
        y = -(i // 8) * STEP
        ET.SubElement(plain, "rectangle", x1=str(x), y1=str(y), x2=str(x + SIZE), y2=str(y + SIZE), layer=str(n))
    p = os.path.join(OUT, "fill.brd")
    t.write(p, encoding="utf-8", xml_declaration=True)
    return p


def run():
    if os.path.isdir(OUT):
        shutil.rmtree(OUT)
    os.makedirs(OUT)
    brd = board()
    steps = ["wait Board", "activate", "sleep 1000", CMDLINE, "type DISPLAY NONE 101 102 103 104 105 106 107 108 "
             "109 110 111 112 113 114 115 116;", "key enter", "sleep 1000", CMDLINE, "type WINDOW FIT;", "key enter",
             "sleep 1500", "dump fill.txt", "snap fill.png"]
    sf = os.path.join(OUT, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", OUT, "-timeout", "300s", "--", brd],
                       capture_output=True, text=True)
    open(os.path.join(OUT, "run.log"), "w").write(r.stdout + r.stderr)
    print("rc", r.returncode)


def canvas_box():
    """The canvas's place in the picture (the largest Custom control of
    the dump; the picture starts 24 left of and 4 above the title bar)."""
    import re
    txt = open(os.path.join(OUT, "fill.txt"), encoding="utf-8", errors="replace").read()
    tb = re.search(r'^TitleBar "" value=".*" at (-?\d+),(-?\d+)', txt, re.M)
    wx, wy = int(tb.group(1)) - 24, int(tb.group(2)) - 4
    best = None
    for m in re.finditer(r'^Custom "" at (-?\d+),(-?\d+) (\d+)x(\d+)', txt, re.M):
        c = tuple(int(v) for v in m.groups())
        if best is None or c[2] * c[3] > best[2] * best[3]:
            best = c
    return best[0] - wx, best[1] - wy, best[0] - wx + best[2], best[1] - wy + best[3]


def tiles(png):
    """The rectangles' on/off masks, left to right, top to bottom (on: the
    layer's color, brighter than the black background)."""
    from PIL import Image
    x0, y0, x1, y1 = canvas_box()
    im = Image.open(png).convert("RGB").crop((x0 + 4, y0 + 44, x1 - 80, y1 - 30))  # clear of the command line, the side tabs and the scroll bar
    w, h = im.size
    px = im.load()
    lit = [[max(px[x, y]) > 40 for x in range(w)] for y in range(h)]
    cols = [any(lit[y][x] for y in range(h)) for x in range(w)]
    rows = [any(lit[y][x] for x in range(w)) for y in range(h)]

    def runs(v, minlen):
        out, start = [], None
        for i, on in enumerate(v + [False] * 21):
            if on and start is None:
                start = i
            if not on and start is not None and not any(v[i:i + 20]):
                if i - start >= minlen:
                    out.append((start, i))
                start = None
        return out
    out = []
    for (ya, yb) in runs(rows, 30):
        for (xa, xb) in runs(cols, 30):
            m = 12  # clear of the outline
            out.append([[lit[y][x] for x in range(xa + m, xb - m)] for y in range(ya + m, yb - m)])
    return out


def period(mask):
    """The smallest (px, py) the mask repeats by, and the tile."""
    h, w = len(mask), len(mask[0])
    for py in range(1, 17):
        for px in range(1, 17):
            if all(mask[y][x] == mask[y % py][x % px] for y in range(min(h, 48)) for x in range(min(w, 48))):
                return px, py, [row[:px] for row in mask[:py]]
    return None, None, None


def report():
    masks = tiles(os.path.join(OUT, "fill.png"))
    out = ["# Eagle 9.6.1's fill patterns (tools/refharness/uisteps/fillpat.py)", "",
           "Each tile from the picture's pixel grid; '#' is drawn (the tile's origin is where the",
           "rectangle's inside starts in the picture, not the screen's).", ""]
    for i, m in enumerate(masks):
        px, py, t = period(m)
        cov = sum(map(sum, m)) / float(len(m) * len(m[0])) if m and m[0] else 0
        out.append("## fill %d: tile %sx%s, coverage %.2f" % (i, px, py, cov))
        out.append("")
        if t:
            out += ["    " + "".join("#" if v else "." for v in row) for row in t]
        out.append("")
    open(os.path.join(OUT, "fillpat.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    what = sys.argv[1] if len(sys.argv) > 1 else "run"
    if what == "run":
        run()
    report()
