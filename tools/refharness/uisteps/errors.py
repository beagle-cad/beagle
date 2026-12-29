"""Eagle 9.6.1's error messages for commands used where they cannot work
(refharness ui): each case types a command and clicks where the prompts
capture saw an "Error" dialog open, then dumps the dialog (its text) and
closes it. Output under eagle-ui/errors/<window>/, errors.md.

    python tools/refharness/uisteps/errors.py [sch|brd]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import prompts  # noqa: E402

OUT = os.path.join(objects.UI, "errors")
CMDLINE = objects.CMDLINE
C = "largest:Custom"
# name: (command, [clicks as targets or canvas fractions])
CASES = {
    "sch": [
        ("invoke", "INVOKE", ["instance"]),
        ("gateswap", "GATESWAP", ["instance"]),
        ("pinswap", "PINSWAP", ["instance"]),
        ("junction", "JUNCTION", ["empty"]),
        ("bus-on-net", "BUS", ["net", (0.62, 0.4)]),
        ("bus-empty", "BUS", ["empty", (0.62, 0.4)]),
        ("label-empty", "LABEL", ["empty"]),
        ("spline", "SPLINE", []),
    ],
    "brd": [
        ("pad", "PAD", []),
        ("smd", "SMD", []),
        ("pin", "PIN", []),
        ("net", "NET", []),
        ("invoke", "INVOKE", []),
    ],
}


def capture(win):
    path, title = prompts.WINDOWS[win]
    d = os.path.join(OUT, win)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    drawing = os.path.basename(path)
    shutil.copy(path, os.path.join(d, drawing))
    t = prompts.targets(win, path)
    steps = ["wait " + title, "mark", "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 800",
             CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800", CMDLINE, "type WINDOW 8;", "key enter", "sleep 800"]
    for name, cmd, clicks in CASES[win]:
        first = clicks[0] if clicks and isinstance(clicks[0], str) else "empty"
        _, x, y = t[first]
        steps += [CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1000",
                  CMDLINE, "type " + cmd, "key enter", "sleep 1000"]
        for c in clicks:
            fx, fy = (0.5, 0.5) if isinstance(c, str) else c
            steps += ["mouse click %s %g %g" % (C, fx, fy), "sleep 1000"]
        steps += ["trynew Error", "dump %s.txt" % name, "snap %s.png" % name, "closenew %s-closed.txt" % name,
                  "wait " + title, "mark", "key esc", "key esc", "sleep 400"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", os.path.join(d, drawing)],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(win, "rc", r.returncode, flush=True)


def report():
    out = ["# Eagle 9.6.1 error messages (tools/refharness/uisteps/errors.py)", ""]
    for win in CASES:
        d = os.path.join(OUT, win)
        if not os.path.isdir(d):
            continue
        out += ["## " + win, ""]
        for name, cmd, clicks in CASES[win]:
            f = os.path.join(d, name + ".txt")
            if not os.path.exists(f):
                out.append("- %s (%s): no dialog" % (name, cmd))
                continue
            txt = open(f, encoding="utf-8", errors="replace").read()
            first = txt.split("\n", 1)[0]
            texts = [m for m in re.findall(r'^Text "(.*)" ', txt, re.M) if m.strip()]
            out.append("- %s (%s): %s: %s" % (name, cmd, first, " / ".join(texts)))
        out.append("")
    open(os.path.join(OUT, "errors.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


if __name__ == "__main__":
    for w in sys.argv[1:] or list(CASES):
        capture(w)
    report()
