"""What Eagle 9.6.1's View > Zoom select, View > Flip Board, Options > Reset
toolbars and Help > Documentation / Board Editor do (refharness ui): each
chosen from its menu on the pair's board, the window and what opened
pictured, the mouse used where the item waits for it. Output under
eagle-ui/viewitems/<case>/.

    python tools/refharness/uisteps/viewitems.py [case ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import prompts  # noqa: E402

OUT = os.path.join(objects.UI, "viewitems")
CMDLINE = objects.CMDLINE
C = "largest:Custom"


def item(top, n):
    return ["wait Board", "activate", "click MenuItem:" + top, "sleep 700"] + ["key down"] * n + \
        ["key enter", "sleep 1500", "windows"]


def look(p):
    return ["sleep 800", "dump %s.txt" % p, "snap %s.png" % p, "closenew %s-closed.txt" % p, "mark"]


CASES = {
    "zoomselect": item("View Alt+V", 10) + look("z1") +
                  ["wait Board", "mouse down %s 0.4 0.4" % C, "mouse drag %s 0.5 0.5" % C, "mouse drag %s 0.55 0.55" % C,
                   "sleep 500"] + look("z2") + ["mouse up %s 0.55 0.55" % C] + look("z3"),
    "zoomselect-click": item("View Alt+V", 10) + ["wait Board", "mouse click %s 0.4 0.4" % C] + look("c1") +
                        ["mouse move %s 0.5 0.5" % C] + look("c2") + ["mouse click %s 0.5 0.5" % C] + look("c3"),
    "flip": item("View Alt+V", 11) + look("f1") + item("View Alt+V", 11) + look("f2"),
    "reset": item("Options Alt+O", 4) + look("r1"),
    "documentation": item("Help Alt+H", 3) + ["sleep 3000"] + look("d1"),
    "editorhelp": item("Help Alt+H", 4) + ["sleep 3000"] + look("e1"),
}


def capture(case):
    d = os.path.join(OUT, case)
    os.makedirs(d, exist_ok=True)
    for n in os.listdir(d):
        os.remove(os.path.join(d, n))
    src = prompts.WINDOWS["brd"][0]
    f = os.path.join(d, os.path.basename(src))
    shutil.copy(src, f)
    steps = ["wait Board", "mark", "activate"]
    for c in ("GRID MM;", "WINDOW FIT;"):
        steps += [CMDLINE, "type " + c, "key enter", "sleep 1000"]
    steps += look("start") + CASES[case]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "200s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    import tools  # noqa: E402
    for c in sys.argv[1:] or list(CASES):
        capture(c)
        d = os.path.join(OUT, c)
        for f in sorted(os.listdir(d)):
            if f.endswith(".txt") and "-" not in f and f != "steps.txt":
                print("  ", f, tools.status(os.path.join(d, f))[0])
        for l in open(os.path.join(d, "run.log")):
            if "windows:" in l or "error" in l or "closed:" in l:
                print("  ", l.strip()[:200])
