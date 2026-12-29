"""Where Eagle 9.6.1 uses the Dimmed and Indicator colors of Settings >
Colors (refharness ui): the harness's settings file is given vivid ones
(Dimmed red 12, Indicator magenta 13; restored afterwards), and a board and
a schematic are pictured in several states, once with them and once with
Eagle's (7 and 24), to compare. Output under eagle-ui/dimind/.

    python tools/refharness/uisteps/dimind.py
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import prompts  # noqa: E402
from eaglesettings import settings_file  # noqa: E402

OUT = os.path.join(objects.UI, "dimind")
CMDLINE = objects.CMDLINE
C = "largest:Custom"


def typed(*cmds):
    out = []
    for c in cmds:
        out += [CMDLINE, "type " + c, "key enter", "sleep 1200"]
    return out


def snap(p):
    return ["sleep 800", "snap %s.png" % p]


STATES = {
    "single": (prompts.WINDOWS["brd"][0], "Board",
               typed("GRID MM;", "WINDOW FIT;") + ["sleep 2000"] + snap("idle") +
               typed("SET SINGLE_LAYER_MODE ON;") + ["sleep 3000"] + snap("single") +
               typed("LAYER 16;") + ["sleep 3000"] + snap("single16")),
    "ask": (prompts.WINDOWS["brd"][0], "Board",
            typed("GRID MM;", "WINDOW FIT;", "WINDOW 8;", "WINDOW (%gmm %gmm);" % objects.VIA) +
            ["mouse move %s 0.5 0.5" % C, "sleep 1000"] + snap("hover") +
            ["mouse click %s 0.5 0.5" % C, "sleep 1000"] + snap("question") +
            ["mouse rclick %s 0.5 0.5" % C, "sleep 1000"] + snap("question2") +
            ["key esc", "sleep 500"] + typed("MOVE") + ["mouse click %s 0.5 0.5" % C, "sleep 1000"] + snap("movequestion") +
            ["key esc", "key esc"] + typed("SHOW GND") + snap("show")),
    "brd": (prompts.WINDOWS["brd"][0], "Board",
            typed("GRID MM;", "WINDOW FIT;") + snap("idle") +
            typed("SET SINGLE_LAYER_MODE ON;") + snap("single") + typed("SET SINGLE_LAYER_MODE OFF;") +
            typed("GROUP ALL;") + ["key esc"] + snap("group") +
            typed("MOVE R1") + ["mouse move %s 0.55 0.5" % C, "sleep 300", "mouse move %s 0.6 0.5" % C] + snap("move") +
            ["key esc", "key esc"] + typed("ROUTE") + ["mouse click %s 0.5 0.5" % C, "mouse move %s 0.6 0.4" % C] +
            snap("route") + ["key esc", "key esc"]),
    "sch": (prompts.WINDOWS["sch"][0], "Schematic",
            typed("GRID MM;", "WINDOW FIT;") + snap("idle") + typed("GROUP ALL;") + ["key esc"] + snap("group") +
            typed("MOVE R1") + ["mouse move %s 0.55 0.5" % C, "sleep 300", "mouse move %s 0.6 0.5" % C] + snap("move")),
}


def run(tag, dim, ind):
    rc = settings_file()
    orig = open(rc, encoding="utf-8").read()
    try:
        s = orig
        for bg in ("Black", "White", "Colored"):
            s = re.sub(r'(Option\.Color%sBgDim = ")[^"]*' % bg, r"\g<1>%d" % dim, s)
            s = re.sub(r'(Option\.Color%sBgIndicator = ")[^"]*' % bg, r"\g<1>%d" % ind, s)
        open(rc, "w", encoding="utf-8").write(s)
        for win, (src, title, steps) in STATES.items():
            d = os.path.join(OUT, tag, win)
            os.makedirs(d, exist_ok=True)
            f = os.path.join(d, os.path.basename(src))
            shutil.copy(src, f)
            sf = os.path.join(d, "steps.txt")
            open(sf, "w").write("\n".join(["wait " + title, "activate"] + steps) + "\n")
            r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", f],
                               capture_output=True, text=True)
            open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
            print(tag, win, "rc", r.returncode, flush=True)
    finally:
        open(rc, "w", encoding="utf-8").write(orig)


if __name__ == "__main__":
    only = sys.argv[1:]
    if only:
        STATES = {k: v for k, v in STATES.items() if k in only}
    run("vivid", 12, 13)
    run("default", 7, 24)
