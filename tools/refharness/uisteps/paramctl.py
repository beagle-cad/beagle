"""Three of Eagle 9.6.1's parameter toolbar check boxes (refharness ui):
MOVE's Disconnect, NET's Pin Breakout, FANOUT's Allow Violations. Each
case: the command typed, the check box clicked (or not, for the
baseline), points typed, the drawing written. Output under
eagle-ui/paramctl/<case>/.

When adding cases: clicking a part at its origin picks the track there (so
move-name moves it by name); a typed FANOUT DEVICE <names> does nothing in
Eagle, and several FANOUT clicks in one run mix the parts' results (so the
fo-* cases click once).

    python tools/refharness/uisteps/paramctl.py [case ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "paramctl")
CMDLINE = objects.CMDLINE
ROUTED = objects.SOURCES["brd"]
NRF = objects.ref("testdata/golden/autoroute/nrf-noplanes/nrf-noplanes.b#1")

SCH = objects.ref("{base}.sch")
# Points on the pair (typed): a track and where it goes; a part's origin in
# the schematic and where it goes; a pin and a point the net goes to; the
# place R1 is moved to by name (tracks end on its pads); a via and where it
# goes.
MOVES = objects.pick("paramctl", {
    "wire": "(22.25mm 37.5mm) (24.79mm 40.04mm)",
    "sch": "(152.4mm 88.9mm) (162.56mm 88.9mm)",
    "pin": ("(139.7mm 81.28mm)", "(129.54mm 81.28mm)"),
    "name": "R1 (20mm 50mm)",
    "via": "(38mm 63mm) (40.54mm 63mm)",
})

# (case, drawing file, window, command, check box or "", typed points).
CASES = [
    ("move-wire", ROUTED, "brd", "MOVE", "", MOVES["wire"]),
    ("move-wire-disc", ROUTED, "brd", "MOVE", "Disconnect", MOVES["wire"]),
    ("move-sch", SCH, "sch", "MOVE", "", MOVES["sch"]),
    ("move-sch-disc", SCH, "sch", "MOVE", "Disconnect", MOVES["sch"]),
    ("net-pin", SCH, "sch", "NET", "", " ".join(MOVES["pin"])),
    ("net-pin-brk", SCH, "sch", "NET", "Pin Breakout", MOVES["pin"][0]),
    ("net-pin-brk2", SCH, "sch", "NET", "Pin Breakout", " ".join(MOVES["pin"])),
    ("move-name", ROUTED, "brd", "MOVE", "", MOVES["name"]),
    ("move-name-disc", ROUTED, "brd", "MOVE", "Disconnect", MOVES["name"]),
    ("move-via", ROUTED, "brd", "MOVE", "", MOVES["via"]),
    ("move-via-disc", ROUTED, "brd", "MOVE", "Disconnect", MOVES["via"]),
    # Eagle's nRF example (its polygons removed).
    ("fo-u2", NRF, "brd", "FANOUT", "", "(24.9mm 11.4mm)"),
    ("fo-u2-viol", NRF, "brd", "FANOUT", "Allow Violations", "(24.9mm 11.4mm)"),
    ("fo-c9", NRF, "brd", "FANOUT", "", "(32.54mm 15.1mm)"),
    ("fo-c9-viol", NRF, "brd", "FANOUT", "Allow Violations", "(32.54mm 15.1mm)"),
    ("fo-x1", NRF, "brd", "FANOUT", "", "(43.14mm 16.6mm)"),
    ("fo-x1-viol", NRF, "brd", "FANOUT", "Allow Violations", "(43.14mm 16.6mm)"),
]


def run(case):
    name, src, win, cmd, box, pts = case
    if not os.path.exists(src):
        print(name, "skipped: no", src)
        return
    d = os.path.join(OUT, name)
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    drawing, title = objects.WINDOWS[win]
    path = os.path.join(d, drawing)
    shutil.copy(src, path)
    out = os.path.join(d, "out" + os.path.splitext(drawing)[1]).replace("\\", "/")
    steps = ["wait " + title, "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000",
             CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800", "mark"]
    if box:
        # The command first, so that its toolbar shows, then the box.
        first = cmd.split()[0]
        steps += [CMDLINE, "type " + first, "key enter", "sleep 1500", "dump toolbar.txt",
                  "click CheckBox:" + box, "sleep 800", "dump toolbar2.txt"]
        rest = cmd[len(first):].strip()
        if rest:
            steps += [CMDLINE, "type " + rest + ";", "key enter", "sleep 5000"]
    else:
        steps += [CMDLINE, "type " + cmd + (";" if not pts else ""), "key enter", "sleep 3000"]
    if pts:
        steps += [CMDLINE, "type " + pts + ";", "key enter", "sleep 2500", "windows", "trynew", "dump new.txt",
                  "snap new.png", "wait " + title, "closenew opened.txt"]
    steps += ["dump after.txt", "snap after.png", "key esc", "sleep 300",
              CMDLINE, "type WRITE @%s;" % out, "key enter", "sleep 2000",
              "trynew", "dump write-new.txt", "wait " + title, "closenew write-opened.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", path],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(name, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    for c in CASES:
        if not sys.argv[1:] or c[0] in sys.argv[1:]:
            run(c)
