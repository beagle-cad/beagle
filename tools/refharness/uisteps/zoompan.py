"""Eagle 9.6.1's zoom and pan in the board editor (refharness ui): the
mouse wheel (plain, with Shift, Ctrl and Alt), a middle button drag and
clicks in the scroll bars. The view is measured after each step by the
coordinates Eagle shows for the cursor at two points of the canvas
(a fine grid, so that they are the cursor's own): the scale is their
distance over the pixels between them, the offset where the first one
lies. Output under eagle-ui/zoompan/, zoompan.md.

    python tools/refharness/uisteps/zoompan.py [run|report]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "zoompan")
CMDLINE = objects.CMDLINE
CANVAS = "largest:Custom"
A, B = (0.25, 0.25), (0.75, 0.75)


def typed(cmd):
    return [CMDLINE, "type " + cmd, "key enter", "sleep 1200"]


def measure(name):
    return ["mouse move %s %g %g" % (CANVAS, A[0], A[1]), "sleep 600", "dump %s-a.txt" % name,
            "mouse move %s %g %g" % (CANVAS, B[0], B[1]), "sleep 600", "dump %s-b.txt" % name]


# (name, steps); each starts from WINDOW FIT.
CASES = [
    ("wheelup", ["mouse wheelup %s 0.3 0.6" % CANVAS, "sleep 1000"]),
    ("wheelup2", ["mouse wheelup %s 0.3 0.6" % CANVAS, "sleep 800", "mouse wheelup %s 0.3 0.6" % CANVAS,
                  "sleep 1000"]),
    ("wheeldown", ["mouse wheeldown %s 0.3 0.6" % CANVAS, "sleep 1000"]),
    ("shift-wheelup", ["mouse shift+wheelup %s 0.3 0.6" % CANVAS, "sleep 1000"]),
    ("ctrl-wheelup", ["mouse ctrl+wheelup %s 0.3 0.6" % CANVAS, "sleep 1000"]),
    ("alt-wheelup", ["mouse alt+wheelup %s 0.3 0.6" % CANVAS, "sleep 1000"]),
    ("mdrag", ["mouse mdown %s 0.5 0.5" % CANVAS, "sleep 300", "mouse mdrag %s 0.55 0.52" % CANVAS, "sleep 300",
               "mouse mdrag %s 0.6 0.55" % CANVAS, "sleep 300", "mouse mup %s 0.6 0.55" % CANVAS, "sleep 1000"]),
    ("hscroll-page", ["mouse click ScrollBar:#1 0.95 0.5", "sleep 1000"]),
    ("vscroll-page", ["mouse click ScrollBar:#2 0.5 0.95", "sleep 1000"]),
    ("f5", ["activate", "mouse move %s 0.3 0.6" % CANVAS, "sleep 300", "key f5", "sleep 1000"]),
    ("f3", ["activate", "mouse move %s 0.3 0.6" % CANVAS, "sleep 300", "key f3", "sleep 1000"]),
    ("f4", ["activate", "mouse move %s 0.3 0.6" % CANVAS, "sleep 300", "key f4", "sleep 1000"]),
    ("window2", typed("WINDOW 2;")),
]


def steps():
    s = ["wait Board", "activate", "sleep 1000"] + typed("GRID MM 0.001;")
    for name, st in [("fit", [])] + CASES:
        s += typed("WINDOW FIT;") + st + measure(name)
        s += ["dump %s-scroll.txt" % name]
    return s


def run():
    if os.path.isdir(OUT):
        shutil.rmtree(OUT)
    os.makedirs(OUT)
    brd = os.path.join(OUT, objects.WINDOWS["brd"][0])
    shutil.copy(objects.SOURCES["brd"], brd)
    sf = os.path.join(OUT, "steps.txt")
    open(sf, "w").write("\n".join(steps()) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", OUT, "-timeout", "900s", "--", brd],
                       capture_output=True, text=True)
    open(os.path.join(OUT, "run.log"), "w").write(r.stdout + r.stderr)
    print("rc", r.returncode)


def coords(path):
    """The cursor's coordinates (mm) in a dump, and the canvas's place."""
    xy, canvas = None, None
    for line in open(path, encoding="utf-8", errors="replace"):
        m = re.match(r'^Text "[\d.]+ mm \((-?[\d.]+) (-?[\d.]+)\)"', line)
        if m:
            xy = (float(m.group(1)), float(m.group(2)))
        m = re.match(r'^Custom "" at (-?\d+),(-?\d+) (\d+)x(\d+)', line)
        if m:
            c = tuple(int(v) for v in m.groups())
            if canvas is None or c[2] * c[3] > canvas[2] * canvas[3]:
                canvas = c
    return xy, canvas


def view(name):
    """(mm per pixel, the mm at the canvas's top left corner)."""
    pa, ca = coords(os.path.join(OUT, name + "-a.txt"))
    pb, _ = coords(os.path.join(OUT, name + "-b.txt"))
    if not pa or not pb or not ca:
        return None
    dx = int(B[0] * ca[2]) - int(A[0] * ca[2])
    scale = (pb[0] - pa[0]) / dx
    left = pa[0] - int(A[0] * ca[2]) * scale
    top = pa[1] + int(A[1] * ca[3]) * scale
    return scale, (left, top), pa, pb


def report():
    out = ["# Eagle 9.6.1's zoom and pan (tools/refharness/uisteps/zoompan.py)", "",
           "mm per pixel, the top left corner in mm, relative to WINDOW FIT:", ""]
    fit = view("fit")
    for name, _ in [("fit", [])] + CASES:
        v = view(name)
        if not v:
            out.append("- %s: (no coordinates)" % name)
            continue
        rel = ""
        if fit:
            rel = " zoom x%.4f, corner moved (%.2f %.2f) mm" % (fit[0] / v[0], v[1][0] - fit[1][0], v[1][1] - fit[1][1])
        out.append("- %s: %.5f mm/px, corner (%.2f %.2f);%s; a=%s b=%s" % (name, v[0], v[1][0], v[1][1], rel, v[2], v[3]))
    open(os.path.join(OUT, "zoompan.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    what = sys.argv[1] if len(sys.argv) > 1 else "run"
    if what == "run":
        run()
    report()
