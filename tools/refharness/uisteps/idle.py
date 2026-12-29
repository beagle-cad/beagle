"""Eagle 9.6.1's mouse with no command active, where several objects are
within the select radius (refharness ui): the pair's routed board, zoomed
in on a via where a wire ends (the selection question's case) and on a
wire alone. Each case runs in its own Eagle and ends with WRITE to a new
file, so what moved can be read from the drawing. Output under
eagle-ui/idle/<case>/.

    python tools/refharness/uisteps/idle.py [case ...]
    python tools/refharness/uisteps/idle.py report        (idle.md)
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import tools  # noqa: E402

REPO = objects.REPO
OUT = os.path.join(objects.UI, "idle")
EXE = objects.EXE
SRC = objects.SOURCES["brd"]
CMDLINE = objects.CMDLINE
# A GND via with a wire ending on it; the middle of a wire, alone.
VIA = objects.VIA
WIRE = objects.pick("wire", (15.42, 72))
NAME = os.path.basename(SRC)


def look(p):
    return ["sleep 700", "dump %s.txt" % p, "snap %s.png" % p, "menudump %s-menu.txt" % p,
            "closenew %s-closed.txt" % p, "mark"]


C = "largest:Custom"
CASES = {
    # A click, right clicks (next), a left click (yes), then the mouse.
    "ask": (VIA, ["mouse click %s 0.5 0.5" % C] + look("a1") +
            ["mouse rclick %s 0.5 0.5" % C] + look("a2") +
            ["mouse rclick %s 0.5 0.5" % C] + look("a3") +
            ["mouse click %s 0.5 0.5" % C] + look("a4") +
            ["mouse move %s 0.6 0.6" % C] + look("a5") +
            ["mouse click %s 0.6 0.6" % C] + look("a6") +
            ["key esc"] + look("a7")),
    # Yes, then Esc: what stays selected.
    "yes-esc": (VIA, ["mouse click %s 0.5 0.5" % C] + look("y1") +
                ["mouse click %s 0.5 0.5" % C] + look("y2") +
                ["key esc"] + look("y3") +
                ["mouse rclick %s 0.5 0.5" % C] + look("y4") + ["key esc"]),
    # Press, drag and release on the via: a question first, or a move?
    "drag": (VIA, ["mouse down %s 0.5 0.5" % C, "sleep 500", "snap d1.png",
                   "mouse drag %s 0.55 0.55" % C, "mouse drag %s 0.6 0.6" % C, "sleep 500", "snap d2.png",
                   "mouse up %s 0.6 0.6" % C] + look("d3")),
    # The question asked by a click, then a drag from the via.
    "ask-drag": (VIA, ["mouse click %s 0.5 0.5" % C] + look("k1") +
                 ["mouse down %s 0.5 0.5" % C, "sleep 500", "snap k2.png",
                  "mouse drag %s 0.55 0.55" % C, "mouse drag %s 0.6 0.6" % C, "sleep 500", "snap k3.png",
                  "mouse up %s 0.6 0.6" % C] + look("k4")),
    # A wire alone: a click, then a right click.
    "single": (WIRE, ["mouse click %s 0.5 0.5" % C] + look("s1") +
               ["mouse move %s 0.6 0.6" % C] + look("s2") +
               ["key esc"] + look("s3")),
}


def capture(case):
    (x, y), acts = CASES[case]
    d = os.path.join(OUT, case)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    shutil.copy(SRC, os.path.join(d, NAME))
    steps = ["wait Board", "mark", "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000",
             CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800",
             CMDLINE, "type WINDOW 8;", "key enter", "sleep 1000",
             CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1200"] + look("start") + acts
    steps += ["key esc", "key esc", "sleep 300", CMDLINE, "type WRITE after.brd;", "key enter", "sleep 1500",
              "closenew write-closed.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", os.path.join(d, NAME)],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


def report():
    out = ["# Eagle 9.6.1 idle mouse where objects are close (tools/refharness/uisteps/idle.py)", ""]
    for case in CASES:
        d = os.path.join(OUT, case)
        if not os.path.exists(d):
            continue
        out += ["## " + case, ""]
        for f in sorted(os.listdir(d)):
            if not f.endswith(".txt") or "-" in f or f in ("steps.txt", "run.log"):
                continue
            p = f[:-4]
            st, _ = tools.status(os.path.join(d, f))
            extra = []
            for suffix in ("-menu.txt", "-closed.txt"):
                q = os.path.join(d, p + suffix)
                if os.path.exists(q) and os.path.getsize(q):
                    txt = open(q, encoding="utf-8", errors="replace").read()
                    if suffix == "-menu.txt":
                        import re
                        items = re.findall(r'^MenuItem "([^"]*)"', txt, re.M)
                        if items:
                            extra.append("menu: " + ", ".join(items))
                    else:
                        extra.append("opened: " + ", ".join(t for t in txt.split("\n") if t))
            out.append("- %s: %s%s" % (p, st, (" [" + "; ".join(extra) + "]") if extra else ""))
        out.append("")
    open(os.path.join(OUT, "idle.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


if __name__ == "__main__":
    if sys.argv[1:] == ["report"]:
        report()
    else:
        for c in sys.argv[1:] or list(CASES):
            capture(c)
        report()
