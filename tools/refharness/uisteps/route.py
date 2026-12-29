"""Eagle 9.6.1's ROUTE interaction (refharness ui), on the pair's board
with its tracks removed: ROUTE started at a pad, then the right button
(the bend), Shift+right, the middle button (the layer) and the parameter
toolbar's obstacle modes. After each step the window's controls
(parameter toolbar, status bar) and its picture are saved; a popup menu
a button opened is listed. Output under eagle-ui/route/, route.md.

    python tools/refharness/uisteps/route.py [run|report]
"""
import os
import re
import shutil
import subprocess
import sys
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "route")
CMDLINE = objects.CMDLINE
CANVAS = "largest:Custom"
PAD = objects.pick("route pad", (67.38, 64.19))  # a pad where an airwire starts (U3.1)


def typed(cmd):
    return [CMDLINE, "type " + cmd, "key enter", "sleep 1200"]


def mouse(what, fx, fy, ms=800):
    return ["mouse %s %s %g %g" % (what, CANVAS, fx, fy), "sleep %d" % ms]


def state(name):
    return ["dump %s.txt" % name, "snap %s.png" % name]


def steps():
    s = ["wait Board", "activate", "sleep 1000"] + typed("GRID MM 1.27;")
    s += typed("WINDOW (%gmm %gmm) 4;" % PAD) + typed("ROUTE")
    s += state("r0-started")
    s += mouse("click", 0.5, 0.5) + mouse("move", 0.62, 0.42) + state("r1-routing")
    # The right button: the next bend.
    for i in range(1, 9):
        s += mouse("rclick", 0.62, 0.42) + mouse("move", 0.621, 0.421, 400) + state("r2-bend%d" % i)
    s += mouse("shift+rclick", 0.62, 0.42) + mouse("move", 0.62, 0.42, 400) + state("r3-shift-right")
    s += mouse("ctrl+rclick", 0.62, 0.42) + mouse("move", 0.621, 0.42, 400) + state("r3-ctrl-right")
    # The middle button: the layer (a via at the end).
    s += mouse("mclick", 0.62, 0.42, 1200) + ["menudump r4-middle-menu.txt"] + state("r4-middle")
    s += ["activate", "key esc", "sleep 800"] + state("r4-middle-esc")
    s += mouse("move", 0.66, 0.40) + state("r5-after-middle")
    s += ["activate", "key esc", "sleep 800"] + state("r6-esc1")
    s += ["key esc", "sleep 800"] + state("r6-esc2")
    return s


def board():
    """The pair's board without its signal wires and vias."""
    src = objects.SOURCES["brd"]
    t = ET.parse(src)
    for sig in t.getroot().find("drawing/board/signals"):
        for c in list(sig):
            if c.tag in ("wire", "via"):
                sig.remove(c)
    dst = os.path.join(OUT, objects.WINDOWS["brd"][0])
    t.write(dst, encoding="utf-8", xml_declaration=True)
    return dst


def run():
    if os.path.isdir(OUT):
        shutil.rmtree(OUT)
    os.makedirs(OUT)
    brd = board()
    sf = os.path.join(OUT, "steps.txt")
    open(sf, "w").write("\n".join(steps()) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", OUT, "-timeout", "900s", "--", brd],
                       capture_output=True, text=True)
    open(os.path.join(OUT, "run.log"), "w").write(r.stdout + r.stderr)
    print("rc", r.returncode)


def toolbar(path):
    """The parameter toolbar's checked controls and values, and the status
    text, of a dump."""
    on, vals, status = [], [], ""
    in_params, in_status = False, False
    for line in open(path, encoding="utf-8", errors="replace"):
        if line.startswith("ToolBar "):
            in_params = '"Parameters"' in line or '"Parameter' in line
        if line.startswith("StatusBar"):
            in_status = True
            continue
        m = re.match(r'^(CheckBox|RadioButton) "([^"]*)" on', line)
        if m and in_params:
            on.append(m.group(2))
        m = re.match(r'^(ComboBox|Edit) "([^"]*)" value="([^"]*)"', line)
        if m and in_params:
            vals.append("%s=%s" % (m.group(2), m.group(3)))
        m = re.match(r'^Text "(.*)" at', line)
        if m and in_status and not status:
            status = m.group(1).strip()
    return on, vals, status


def report():
    out = ["# Eagle 9.6.1's ROUTE (tools/refharness/uisteps/route.py)", ""]
    names = sorted(n[:-4] for n in os.listdir(OUT) if re.match(r"r\d.*\.txt$", n) and "menu" not in n)
    for n in names:
        on, vals, status = toolbar(os.path.join(OUT, n + ".txt"))
        out.append("- %s: on %s; %s; status %r" % (n, on, ", ".join(vals), status))
    m = os.path.join(OUT, "r4-middle-menu.txt")
    if os.path.exists(m):
        out += ["", "Middle button menu:", "", open(m, encoding="utf-8", errors="replace").read()]
    open(os.path.join(OUT, "route.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    what = sys.argv[1] if len(sys.argv) > 1 else "run"
    if what == "run":
        run()
    report()
