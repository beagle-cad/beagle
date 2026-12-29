"""Compare where Beagle's dialog controls are with where Eagle's are:
Eagle's from tools/refharness captures (eagle-ui/all/<name>/dialog.txt,
see captures.py; screen coordinates: the title bar's text starts 24, 4 from
the window's corner, the inside 8, 31), Beagle's from capture_dialogs.py
(<out>/<name>/beagle-pos.txt, inside coordinates). Controls are matched
by label: Eagle's Edit "Name Alt+N" with Beagle's field:Name, CheckBox
with check:, RadioButton with radio:, Button with dlg:.

    python tools/pybeagle/dialog_layout.py <out> [name ...]
"""
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import captures  # noqa: E402

KINDS = {"Edit": "field:", "CheckBox": "check:", "RadioButton": "radio:", "Button": "dlg:"}
ACCEL = re.compile(r" (Alt\+.|Enter|Esc|Down)$")
CONTROL = re.compile(r'^(\w+) "([^"]*)"[^\n]*? at (-?\d+),(-?\d+) (\d+)x(\d+)', re.M)


def eagle_controls(name):
    """Eagle's controls in inside coordinates, and the dialog's title."""
    p = captures.find("all", name, "dialog.txt")
    out = {}
    if not os.path.exists(p):
        return out, ""
    t = open(p, encoding="utf-8").read()
    m = re.search(r'^window "([^"]*)"', t, re.M)
    title = m.group(1) if m else ""
    ox, oy = 0, 0
    m = re.search(r'^TitleBar "[^"]*"[^\n]*? at (-?\d+),(-?\d+)', t, re.M)
    if m:
        ox, oy = int(m.group(1)) - 24, int(m.group(2)) - 4
    for m in CONTROL.finditer(t):
        kind, label = m.group(1), ACCEL.sub("", m.group(2)).strip()
        if kind in KINDS and label and label not in ("Close", "System"):
            x, y, w, h = (int(m.group(i)) for i in range(3, 7))
            out.setdefault(KINDS[kind] + label, (x - ox - 8, y - oy - 31, w, h))
    return out, title


def beagle_controls(out, name, title):
    """Beagle's controls of the dialog titled as Eagle's (else of any)."""
    p = os.path.join(out, name, "beagle-pos.txt")
    res, other = {}, {}
    if not os.path.exists(p):
        return res
    for line in open(p, encoding="utf-8"):
        win, n, x, y, w, h = line.rstrip("\n").split("\t")
        v = (int(x), int(y), int(w), int(h))
        if win.split("##")[0] == title:
            res.setdefault(n, v)
        else:
            other.setdefault(n, v)
    return res or other


def main(args):
    out, names = args[0], args[1:]
    names = names or sorted(os.listdir(out))
    for name in names:
        e, title = eagle_controls(name)
        b = beagle_controls(out, name, title)
        common = [k for k in e if k in b]
        if not common:
            continue
        bad = [(k, e[k][0] - b[k][0], e[k][1] - b[k][1], e[k][2] - b[k][2]) for k in common
               if abs(e[k][0] - b[k][0]) > 3 or abs(e[k][1] - b[k][1]) > 3]
        print("%s: %d of %d controls within 3 pixels" % (name, len(common) - len(bad), len(common)))
        for k, dx, dy, dw in bad:
            print("   %-32s Eagle-Beagle dx %+d dy %+d dw %+d" % (k, dx, dy, dw))


if __name__ == "__main__":
    main(sys.argv[1:])
