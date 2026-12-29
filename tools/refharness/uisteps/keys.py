"""Eagle 9.6.1's keyboard in the board editor (refharness ui): each of the
F-keys, Alt+F2 and Ctrl+L pressed over the canvas (the view reset with
WINDOW FIT; between them), Esc inside MOVE, and the alternate grid while
Alt is held. After each step the window's controls (status bar, command
line, coordinates) and its picture are saved, and the windows a key
opened are listed and closed. Output under eagle-ui/keys/, keys.md.

    python tools/refharness/uisteps/keys.py [run|report]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "keys")
CMDLINE = objects.CMDLINE
CANVAS = "largest:Custom"
KEYS = ["f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12",
        "alt+f2", "alt+f3", "shift+f2", "ctrl+l", "ctrl+z", "ctrl+y", "alt+backspace"]


def typed(cmd):
    return [CMDLINE, "type " + cmd, "key enter", "sleep 1200"]


def safe(k):
    return k.replace("+", "-")


def steps():
    s = ["wait Board", "activate", "sleep 1000"] + typed("WINDOW FIT;")
    s += ["mouse move %s 0.4 0.4" % CANVAS, "sleep 500", "dump k-base.txt", "snap k-base.png"]
    for k in KEYS:
        n = safe(k)
        s += ["mark", "activate", "mouse move %s 0.4 0.4" % CANVAS, "sleep 300", "key " + k, "sleep 2000",
              "windows", "dump k-%s.txt" % n, "snap k-%s.png" % n,
              # A dialog or help window the key opened.
              "trynew", "sleep 500", "dump k-%s-new.txt" % n, "snap k-%s-new.png" % n, "wait Board",
              "closenew k-%s-closed.txt" % n, "activate", "key esc", "key esc", "sleep 500"]
        # Undo what F7/F8 (MOVE, SPLIT...) or an undo may have done: back
        # to the view, no command.
        s += typed("WINDOW FIT;")
    # Esc in MOVE: an element picked, Esc, then Esc again.
    s += typed("GRID MM 1;") + typed("MOVE")
    s += ["mouse move %s 0.5 0.5" % CANVAS, "sleep 300", "dump esc-0.txt"]
    s += ["mouse click %s 0.5 0.5" % CANVAS, "sleep 800", "mouse move %s 0.55 0.55" % CANVAS, "sleep 800",
          "dump esc-1-picked.txt", "snap esc-1-picked.png", "activate", "key esc", "sleep 800",
          "dump esc-2.txt", "snap esc-2.png", "key esc", "sleep 800", "dump esc-3.txt", "key esc", "sleep 800",
          "dump esc-4.txt"]
    # The alternate grid: a plain move, then the same with Alt held.
    s += typed("GRID MM 1 ALT MM 0.1;") + typed("MOVE")
    for i, (fx, fy) in enumerate([(0.413, 0.377), (0.437, 0.391)]):
        s += ["mouse move %s %g %g" % (CANVAS, fx, fy), "sleep 600", "dump alt-%d-plain.txt" % i,
              "mouse alt+move %s %g %g" % (CANVAS, fx, fy), "sleep 600", "dump alt-%d-alt.txt" % i]
    s += ["activate", "key esc", "key esc"]
    # Ctrl+L, then typed text: where does it go?
    s += ["activate", "mouse move %s 0.4 0.4" % CANVAS, "key ctrl+l", "sleep 600", "type GRID", "sleep 600",
          "dump ctrll-typed.txt", "snap ctrll-typed.png"]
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


def info(path):
    """The status bar text, the command line (the widest edit box) and the
    coordinates of a dump."""
    if not os.path.exists(path):
        return None
    status, cmd, coords, in_status, widest = "", "", "", False, 0
    for line in open(path, encoding="utf-8", errors="replace"):
        if line.startswith("StatusBar"):
            in_status = True
            continue
        m = re.match(r'^Text "(.*)" at', line)
        if m and in_status and not status:
            status = m.group(1).strip()
        m = re.match(r'^Edit "[^"]*" value="([^"]*)" at -?\d+,-?\d+ (\d+)x', line)
        if m and int(m.group(2)) > widest:
            cmd, widest = m.group(1), int(m.group(2))
        m = re.search(r'"([\d.]+ (mm|inch|mil|mic) \(-?[\d.]+ -?[\d.]+\))"', line)
        if m and not coords:
            coords = m.group(1)
    return status, cmd, coords


def report():
    out = ["# Eagle 9.6.1's keyboard in the board editor (tools/refharness/uisteps/keys.py)", ""]
    for n in ["base"] + [safe(k) for k in KEYS]:
        i = info(os.path.join(OUT, "k-%s.txt" % n))
        closed = os.path.join(OUT, "k-%s-closed.txt" % n)
        new = open(closed).read().strip().replace("\n", "; ") if os.path.exists(closed) else ""
        out.append("- %s: status %r, command line %r, coords %r%s" % (n, *(i or ("?", "?", "?")),
                                                                      ", opened: " + new if new else ""))
    out.append("")
    for n in ["esc-0", "esc-1-picked", "esc-2", "esc-3", "esc-4", "alt-0-plain", "alt-0-alt", "alt-1-plain",
              "alt-1-alt", "ctrll-typed"]:
        i = info(os.path.join(OUT, n + ".txt"))
        out.append("- %s: status %r, command line %r, coords %r" % (n, *(i or ("?", "?", "?"))))
    open(os.path.join(OUT, "keys.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    what = sys.argv[1] if len(sys.argv) > 1 else "run"
    if what == "run":
        run()
        report()
    else:
        report()
