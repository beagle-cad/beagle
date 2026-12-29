"""More of Eagle 9.6.1's keyboard (refharness ui), on the pair's routed
board: Esc in each of several commands, with nothing begun (does Esc
end the command?) and after a first click (does it only undo the
click?); and the alternate grid while Alt is held down (the coordinates
shown for the same cursor place with and without it). Output under
eagle-ui/keys2/, keys2.md.

    python tools/refharness/uisteps/keys2.py [run|report]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "keys2")
CMDLINE = objects.CMDLINE
CANVAS = "largest:Custom"
# Commands and whether a first click begins something (a wire, a
# rectangle, the group's area...).
COMMANDS = ["MOVE", "LINE", "ROUTE", "COPY", "DELETE", "INFO", "GROUP", "RECT", "POLYGON", "ROTATE", "SPLIT",
            "SHOW", "TEXT"]


def typed(cmd):
    return [CMDLINE, "type " + cmd, "key enter", "sleep 1200"]


def steps():
    s = ["wait Board", "activate", "sleep 1000"] + typed("GRID MM 1;") + typed("WINDOW FIT;")
    for c in COMMANDS:
        n = c.lower()
        # Nothing begun: one Esc.
        s += typed(c) + ["mouse move %s 0.4 0.4" % CANVAS, "sleep 500", "dump %s-0.txt" % n,
                         "activate", "key esc", "sleep 800", "mouse move %s 0.41 0.41" % CANVAS, "sleep 500",
                         "dump %s-1esc.txt" % n]
        # A first click, then Esc, then Esc again (TEXT asks for its text
        # first: typed into the command line).
        s += ["activate", "key esc", "key esc", "sleep 500"] + typed(c if c != "TEXT" else "TEXT abc")
        s += ["mouse click %s 0.45 0.45" % CANVAS, "sleep 800", "mouse move %s 0.5 0.5" % CANVAS, "sleep 800",
              "dump %s-click.txt" % n, "snap %s-click.png" % n, "activate", "key esc", "sleep 800",
              "mouse move %s 0.51 0.51" % CANVAS, "sleep 600", "dump %s-click-esc.txt" % n,
              "snap %s-click-esc.png" % n, "key esc", "sleep 800", "mouse move %s 0.52 0.52" % CANVAS, "sleep 600",
              "dump %s-click-esc2.txt" % n, "activate", "key esc", "key esc", "sleep 500"]
    # The alternate grid, Alt held down across the moves.
    s += typed("GRID MM 1 ALT MM 0.1;")
    for i, (fx, fy) in enumerate([(0.413, 0.377), (0.437, 0.391)]):
        s += ["mouse move %s %g %g" % (CANVAS, fx, fy), "sleep 600", "dump alt-%d-plain.txt" % i,
              "hold alt", "mouse move %s %g %g" % (CANVAS, fx + 0.0005, fy), "sleep 300",
              "mouse move %s %g %g" % (CANVAS, fx, fy), "sleep 600", "dump alt-%d-alt.txt" % i, "release",
              "sleep 300"]
    return s


def run():
    if os.path.isdir(OUT):
        shutil.rmtree(OUT)
    os.makedirs(OUT)
    brd = os.path.join(OUT, objects.WINDOWS["brd"][0])
    shutil.copy(objects.SOURCES["brd"], brd)
    sf = os.path.join(OUT, "steps.txt")
    open(sf, "w").write("\n".join(steps()) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", OUT, "-timeout", "1500s", "--", brd],
                       capture_output=True, text=True)
    open(os.path.join(OUT, "run.log"), "w").write(r.stdout + r.stderr)
    print("rc", r.returncode)


def info(path):
    if not os.path.exists(path):
        return "?", "?"
    status, coords, in_status = "", "", False
    for line in open(path, encoding="utf-8", errors="replace"):
        if line.startswith("StatusBar"):
            in_status = True
            continue
        m = re.match(r'^Text "(.*)" at', line)
        if m and in_status and not status:
            status = m.group(1).strip()
        m = re.search(r'"([\d.]+ (mm|inch|mil|mic) \(-?[\d.]+ -?[\d.]+\))"', line)
        if m and not coords:
            coords = m.group(1)
    return status, coords


def report():
    out = ["# More of Eagle 9.6.1's keyboard (tools/refharness/uisteps/keys2.py)", ""]
    for c in COMMANDS:
        n = c.lower()
        out.append("## " + c)
        out.append("")
        for k in ("0", "1esc", "click", "click-esc", "click-esc2"):
            out.append("- %s: %r" % (k, info(os.path.join(OUT, "%s-%s.txt" % (n, k)))[0]))
        out.append("")
    out.append("## Alternate grid")
    out.append("")
    for i in range(2):
        for k in ("plain", "alt"):
            out.append("- %d %s: %s" % (i, k, info(os.path.join(OUT, "alt-%d-%s.txt" % (i, k)))[1]))
    open(os.path.join(OUT, "keys2.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    what = sys.argv[1] if len(sys.argv) > 1 else "run"
    if what == "run":
        run()
    report()
