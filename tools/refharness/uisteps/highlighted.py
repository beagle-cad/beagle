"""When Eagle 9.6.1 asks "Select highlighted object? (left=yes, right=next,
ESC=cancel)" (refharness ui): after PASTE (the capture's click on the
pasted objects), and with no command after a GROUP, an idle click on a
grouped part alone and on one in a crowd; then what right (next) and left
(yes) do. Each case ends with WRITE to after.brd. Output under
eagle-ui/highlighted/<case>/.

    python tools/refharness/uisteps/highlighted.py [case ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import prompts  # noqa: E402

OUT = os.path.join(objects.UI, "highlighted")
SRC = prompts.WINDOWS["brd"][0]
CMDLINE = objects.CMDLINE
C = "largest:Custom"


def typed(*cmds):
    out = []
    for c in cmds:
        out += [CMDLINE, "type " + c, "key enter", "sleep 1000"]
    return out


def look(p):
    return ["sleep 700", "dump %s.txt" % p, "snap %s.png" % p, "closenew %s-closed.txt" % p, "mark"]


# R1's origin, and a group round it alone.
R1, R1GROUP = objects.pick("highlighted", ((20, 45), "(18.6 43.3) (21.4 43.3) (21.4 46.7) (18.6 46.7) (18.6 43.3)"))
CASES = {
    "paste": ("fit", typed("GROUP ALL;", "CUT (0 0);", "WINDOW FIT;", "PASTE") +
              ["mouse click %s 0.5 0.5" % C] + look("p1") + ["mouse move %s 0.62 0.4" % C] + look("p2") +
              ["mouse click %s 0.62 0.4" % C] + look("p3") + ["mouse rclick %s 0.62 0.4" % C] + look("p4") +
              ["mouse rclick %s 0.62 0.4" % C] + look("p5") + ["mouse click %s 0.62 0.4" % C] + look("p6") +
              ["mouse move %s 0.7 0.55" % C] + look("p7")),
    # After PASTE, the question's first answer: yes; then the mouse moved
    # and a click (does the pasted set move?).
    "paste-yes": ("fit", typed("GROUP ALL;", "CUT (0 0);", "WINDOW FIT;", "PASTE") +
                  ["mouse click %s 0.5 0.5" % C, "sleep 500", "mouse move %s 0.62 0.4" % C, "sleep 500",
                   "mouse click %s 0.62 0.4" % C] + look("y1") + ["mouse click %s 0.62 0.4" % C] + look("y2") +
                  ["mouse move %s 0.7 0.55" % C] + look("y3") + ["mouse click %s 0.7 0.55" % C] + look("y4") +
                  ["mouse move %s 0.75 0.6" % C] + look("y5")),
    # R1 grouped alone, then an idle click on its origin.
    "group-one": (R1, typed("GROUP %s;" % R1GROUP) + ["key esc", "key esc"] +
                  look("g0") + ["mouse click %s 0.5 0.5" % C] + look("g1") + ["mouse click %s 0.5 0.5" % C] + look("g2")),
    # GROUP drawn with the mouse (no Esc after it), then a click on R1.
    "group-drag": (R1, ["mouse down %s 0.3 0.3" % C, "mouse drag %s 0.5 0.5" % C, "mouse drag %s 0.7 0.7" % C,
                        "mouse up %s 0.7 0.7" % C] + look("d0") + ["mouse click %s 0.5 0.5" % C] + look("d1") +
                   ["mouse rclick %s 0.5 0.5" % C] + look("d2") + ["mouse click %s 0.5 0.5" % C] + look("d3")),
    # The same click with nothing grouped.
    "plain-one": (R1, ["mouse click %s 0.5 0.5" % C] + look("n1") + ["mouse click %s 0.5 0.5" % C] + look("n2")),
}


def capture(case):
    at, acts = CASES[case]
    d = os.path.join(OUT, case)
    os.makedirs(d, exist_ok=True)
    for n in os.listdir(d):
        os.remove(os.path.join(d, n))
    f = os.path.join(d, os.path.basename(SRC))
    shutil.copy(SRC, f)
    steps = ["wait Board", "mark", "activate"] + typed("GRID MM;", "WINDOW FIT;")
    if at != "fit":
        steps += typed("WINDOW 8;")
    if at == "fit":
        pass
    elif at:
        steps += typed("WINDOW (%gmm %gmm);" % at)
    else:
        x, y = prompts.targets("brd", SRC)["empty"][1:]
        steps += typed("WINDOW (%gmm %gmm);" % (x, y))
    steps += look("start") + acts
    steps += ["key esc", "key esc", "sleep 300", "closenew"] + typed("WRITE after.brd;") + ["closenew write-closed.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
    import tools  # noqa: E402
    for c in sys.argv[1:] or list(CASES):
        capture(c)
        d = os.path.join(OUT, c)
        for f in sorted(os.listdir(d)):
            if f.endswith(".txt") and "-" not in f and f not in ("steps.txt",):
                print("  ", f, tools.status(os.path.join(d, f))[0])
