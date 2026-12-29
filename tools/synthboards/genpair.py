"""The synthetic schematic and board pair for the parity cases
(testdata/parity/base/synth-base.sch/.brd), built by Eagle from scripts
written here, so the files are Eagle's own and consistent:

    python tools/synthboards/genpair.py [--script-only]

1. genlib.py's library (synth-parts.lbr).
2. A schematic script: parts from that library on one A4 sheet, nets
   drawn pin to pin, named stubs with labels, supply symbols, T joints
   with junctions, a bus, plain text. Eagle runs it on empty.sch.
3. A board script: BOARD, then the elements placed, some names smashed
   and moved, tracks on both sides with vias, a ground polygon, text.
   Eagle runs it on the schematic and writes both.

The circuit is generic (a supply, a controller with a data header, an
input amplifier, logic gates and two drivers); names are generic. Pin
positions come from genlib's symbols and packages, so a change there
moves the nets with it.

Also written: synth-base-bare.brd (the board without its tracks, vias
and polygons) for cases that route on it.
"""
import argparse
import math
import os
import shutil
import subprocess
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import genlib  # noqa: E402
from gen import f  # noqa: E402

REPO = genlib.REPO
BASE = os.path.join(REPO, "testdata", "parity", "base")
LIB = "synth-parts"
U = 2.54


def rot(x, y, r, mirror=False):
    if mirror:
        x = -x
    a = math.radians(r)
    c, s = round(math.cos(a)), round(math.sin(a))
    return x * c - y * s, x * s + y * c


class Sch:
    def __init__(self):
        self.lines = []
        self.pins = {}  # (part, pin) -> (x, y) in grid units
        self.origins = []  # (part, gate, x, y): each placed instance

    def cmd(self, s):
        self.lines.append(s)

    def add(self, dev, name, x, y, r=0, mirror=False, gate=None, value=None):
        """Place a part (or, with gate, invoke one more gate of it) at grid
        position x, y; record its pins' grid positions."""
        dsname = dev.split("@")[0]
        ds = self.deviceset(dsname)
        g = gate or ds.gates[0][0]
        symname = [s for n, s, *_ in ds.gates if n == g][0]
        sym = genlib.SYMBOLS[symname]
        o = ("M" if mirror else "") + "R%d" % r
        if gate:
            self.cmd("INVOKE '%s' '%s' %s (%s %s);" % (name, gate, o, f(x * U), f(y * U)))
        else:
            self.cmd("ADD '%s@%s' '%s' %s (%s %s);" % (dev, LIB, name, o, f(x * U), f(y * U)))
        if value:
            self.cmd("VALUE '%s' '%s';" % (name, value))
        self.origins.append((name, g, x, y))
        for pn, (px, py, _) in sym.pins.items():
            rx, ry = rot(px / U, py / U, r, mirror)
            at = (round(x + rx, 3), round(y + ry, 3))
            self.pins[(name, pn)] = at
            self.pins[(name + "." + g, pn)] = at

    @staticmethod
    def deviceset(spec):
        for d in genlib.DEVICESETS:
            names = []
            for dn, _, _, techs in d.devices:
                for tn, _ in techs:
                    names.append(d.name.replace("*", tn) + dn if "*" in d.name else d.name + dn)
            if spec in names:
                return d
        raise KeyError(spec)

    def p(self, part, pin):
        return self.pins[(part, pin)]

    def net(self, *pts, name=None):
        pts = [self.p(*q) if isinstance(q[0], str) else q for q in pts]
        n = "'%s' " % name if name else ""
        self.cmd("NET %s%s;" % (n, " ".join("(%s %s)" % (f(x * U), f(y * U)) for x, y in pts)))
        return pts

    def stub(self, part, pin, dx, dy, name, label=True):
        """A named net from a pin out to a label."""
        x, y = self.p(part, pin)
        e = (x + dx, y + dy)
        self.net((part, pin), e, name=name)
        if label:
            self.cmd("LABEL (%s %s) (%s %s);" % (f((x + dx / 2) * U), f((y + dy / 2) * U), f(e[0] * U), f(e[1] * U)))
        return e


def schematic():
    s = Sch()
    s.cmd("USE '%WORK%/synth-parts.lbr';")
    s.cmd("GRID MM;")
    s.cmd("SET WIRE_BEND 2;")
    s.cmd("SET CONFIRM YES;")
    s.add("FRAME-A4", "FRAME1", 0, 0)
    # Power: terminal, diode, regulator, input and output capacitors, an
    # inductor to a second rail.
    s.add("CONN2", "J1", 8, 62, 0, mirror=True)
    s.add("D", "D2", 16, 63, value="SD1")
    s.add("REG", "U1", 26, 63, value="LDO")
    s.add("CPOL", "C1", 20, 60, 270, value="10u")
    s.add("C-0805", "C2", 32, 60, 270, value="1u")
    s.add("L", "L1", 42, 63, value="10u")
    s.add("C-0603", "C5", 48, 60, 270, value="1u")
    # Controller, its reset network.
    s.add("CTRL16", "U2", 60, 35)
    s.add("R-AX", "R1", 45, 40, 90, value="10k")
    s.add("C-0603", "C3", 48, 36, 270, value="100n")
    # Logic.
    s.add("74HC00N", "U3", 68, 62)
    s.add("74HC00N", "U3", 82, 62, gate="B")
    s.add("74HC00N", "U3", 68, 52, gate="C")
    s.add("74HC00N", "U3", 80, 46, mirror=True, gate="D")
    s.add("74HC00N", "U3", 40, 52, gate="P")
    # Drivers.
    s.add("R-0603", "R6", 93, 52, value="4k7")
    s.add("NPN", "Q1", 98, 52, value="NPN")
    s.add("LED", "D1", 99, 57, 270, value="RED")
    s.add("R-0603", "R8", 99, 61, 90, value="470")
    s.add("R-0603", "R9", 93, 30, value="100")
    s.add("R-0603", "R10", 96, 27, 90, value="100k")
    s.add("NMOS", "Q2", 98, 30, value="NMOS")
    # Headers.
    s.add("CONN20", "J2", 85, 20)
    s.add("CONN6", "J3", 8, 38, 0, mirror=True)
    # A spare expansion header: power and ground wired, its I/O pins free.
    s.add("EXP6", "J4", 8, 48, 0, mirror=True)
    # Input amplifier.
    s.add("OPAMP2", "U4", 34, 20, value="OPAMP2")
    s.add("OPAMP2", "U4", 50, 10, gate="B")
    s.add("OPAMP2", "U4", 22, 8, gate="P")
    s.add("R-0603", "R2", 25, 21, value="1k")
    s.add("C-0603", "C4", 29, 18, 270, value="10n")
    s.add("R-0603", "R3", 34, 15, value="10k")
    s.add("R-0603", "R7", 43, 11, value="1k")
    # Decoupling.
    for i, x in enumerate((10, 14, 18)):
        s.add("C-0603", "C%d" % (6 + i), x, 20, 270, value="100n")
    s.add("MH", "H1", 5, 70)
    s.add("MH", "H2", 12, 70)
    # Supply symbols: placed so their pin is at the given point.
    sup = {"GND": (0, -1), "VCC": (0, 1), "+3V3": (0, 1)}
    count = {}

    def supply(kind, x, y):
        count[kind] = count.get(kind, 0) + 1
        nm = {"GND": "GND", "VCC": "P", "+3V3": "P3"}[kind] + "%d" % count[kind]
        dx, dy = sup[kind]
        s.add(kind, nm, x + dx, y + dy)
        return (x, y)

    gnds = [(20, 57), (12, 57), (26, 57), (32, 57), (48, 57), (53, 29), (48, 30), (99, 48), (99, 23),
            (96, 23), (80, 13), (91, 13), (40, 48), (12, 34), (29, 15), (22, 4), (7, 17), (13, 44)]
    for g in gnds:
        supply("GND", *g)
    for v in [(35, 63), (53, 40), (45, 43), (99, 65), (40, 56), (7, 23)]:
        supply("VCC", *v)
    for v in [(46, 63), (22, 12)]:
        supply("+3V3", *v)

    # --- nets ---
    s.net(("J1", "1"), ("D2", "A"), name="VRAW")
    s.net(("D2", "C"), ("U1", "IN"), name="VIN")
    s.net((20, 63), ("C1", "+"))
    s.net(("C1", "-"), (20, 57))
    s.net(("J1", "2"), (12, 62), (12, 57))
    s.net(("U1", "GND"), (26, 57))
    s.net(("U1", "OUT"), (35, 63))
    s.net((32, 63), ("C2", "1"))
    s.net(("C2", "2"), (32, 57))
    s.net((35, 63), ("L1", "1"))
    s.net(("L1", "2"), (46, 63))
    s.net((46, 63), (48, 63), ("C5", "1"))
    s.net(("C5", "2"), (48, 57))
    # Controller.
    s.net(("U2", "VDD"), (53, 39), (53, 40))
    s.net(("U2", "VSS"), (53, 32), (53, 29))
    s.net(("U2", "RST"), ("R1", "1"), name="RST")
    s.net(("R1", "2"), (45, 43))
    s.net((48, 38), ("C3", "1"))
    s.net(("C3", "2"), (48, 30))
    s.cmd("LABEL (%s %s) (%s %s);" % (f(51 * U), f(38 * U), f(51 * U), f(38 * U)))
    s.stub("U2", "CLK", -4, 0, "CLK")
    s.stub("U2", "A0", -4, 0, "SENSE0")
    s.stub("U2", "A1", -4, 0, "SENSE1")
    s.stub("U2", "A2", -4, 0, "IN2")
    s.stub("U2", "A3", -4, 0, "LIM")
    # The data bus: U2's port to the bus, the bus to J2.
    s.cmd("BUS 'D[0..7]' (%s %s) (%s %s);" % (f(70 * U), f(41 * U), f(70 * U), f(17 * U)))
    s.cmd("LABEL (%s %s) (%s %s);" % (f(70 * U), f(40.5 * U), f(70 * U), f(42 * U)))
    for i in range(8):
        x, y = s.p("U2", "P%d" % i)
        s.net((x, y), (70, y), name="D%d" % i)
        jx, jy = s.p("J2", str(2 * i + 1))
        s.net((jx, jy), (70, jy), name="D%d" % i)
    s.stub("J2", "17", -4, 0, "VCC")
    s.net(("J2", "19"), (80, 15), (80, 13))
    s.stub("J2", "2", 4, 0, "CLK")
    s.stub("J2", "4", 4, 0, "IRQ")
    s.stub("J2", "6", 4, 0, "EN")
    x8, y8 = s.p("J2", "8")
    s.net(("J2", "8"), (91, y8), (91, 13))
    for k in (10, 12, 14, 16, 18, 20):
        x, y = s.p("J2", str(k))
        s.net((x, y), (91, y))
    # Logic: A and B in series (B an inverter), C an inverter driving
    # Q1, D the enable.
    s.stub("U3.A", "I0", -4, 0, "CLK")
    s.stub("U3.A", "I1", -4, 0, "EN")
    s.net(("U3.A", "O"), (76, 62), (76, 63), ("U3.B", "I0"))
    s.net(("U3.B", "I1"), (76, 61), (76, 62))
    s.stub("U3.B", "O", 4, 0, "IRQ")
    s.net(("U3.C", "I0"), (62, 53), (62, 51), ("U3.C", "I1"), name="LIM")
    s.net((62, 52), (59, 52))
    s.cmd("LABEL (%s %s) (%s %s);" % (f(60 * U), f(52 * U), f(59 * U), f(52 * U)))
    s.net(("U3.C", "O"), ("R6", "1"))
    s.net(("R6", "2"), ("Q1", "B"))
    s.net(("Q1", "E"), (99, 48))
    s.net(("D1", "C"), ("Q1", "C"))
    s.net(("D1", "A"), ("R8", "1"))
    s.net(("R8", "2"), (99, 65))
    s.stub("U3.D", "I0", 3, 0, "IRQ")
    s.stub("U3.D", "I1", 3, 0, "RST")
    s.stub("U3.D", "O", -4, 0, "EN")
    s.net(("U3.P", "VCC"), (40, 56))
    s.net(("U3.P", "GND"), (40, 48))
    # Q2 and its gate network.
    s.stub("R9", "1", -3, 0, "EN")
    s.net(("R9", "2"), ("Q2", "G"))
    s.net((96, 30), ("R10", "2"))
    s.net(("R10", "1"), (96, 23))
    s.net(("Q2", "S"), (99, 23))
    s.stub("Q2", "D", 0, 3, "LOAD")
    # J3.
    s.stub("J3", "1", 3, 0, "SIG_A")
    s.stub("J3", "2", 3, 0, "SIG_B")
    s.stub("J3", "3", 3, 0, "CLK")
    s.stub("J3", "4", 3, 0, "LOAD")
    s.stub("J3", "5", 3, 0, "IN2")
    s.net(("J3", "6"), (12, 36), (12, 34))
    s.stub("J4", "+V", 4, 0, "VCC")
    s.net(("J4", "GND"), (13, 46), (13, 44))
    # Amplifier A: an RC input, feedback to -IN.
    s.stub("R2", "1", -2, 0, "SIG_A")
    s.net(("R2", "2"), ("U4.A", "+IN"))
    s.net((29, 21), ("C4", "1"))
    s.net(("C4", "2"), (29, 15))
    s.stub("U4.A", "OUT", 3, 0, "SENSE0")
    s.net(("U4.A", "-IN"), (31, 15), ("R3", "1"))
    s.net(("R3", "2"), (38, 15), (38, 20))
    # Amplifier B: a buffer.
    s.stub("R7", "1", -2, 0, "SIG_B")
    s.net(("R7", "2"), ("U4.B", "+IN"))
    s.stub("U4.B", "OUT", 4, 0, "SENSE1")
    s.net(("U4.B", "-IN"), (46, 9), (46, 6), (55, 6), (55, 10))
    s.net(("U4.P", "VCC"), (22, 12))
    s.net(("U4.P", "GND"), (22, 4))
    # Decoupling rails.
    s.net(("C6", "1"), (10, 23), (18, 23), ("C8", "1"))
    s.net(("C7", "1"), (14, 23))
    s.net(("C6", "2"), (10, 17), (18, 17), ("C8", "2"))
    s.net(("C7", "2"), (14, 17))
    s.net((10, 23), (7, 23))
    s.net((10, 17), (7, 17))
    # Net classes: wider power and ground, an analog class kept apart
    # from the others.
    s.cmd("CLASS 0 default 0.254 0.254 0;")
    s.cmd("CLASS 1 POWER 0.6 0.3 0 0:0.3;")
    s.cmd("CLASS 2 ground 0.8 0.35 0.5;")
    s.cmd("CLASS 3 analog 0 0.5 0 0:0.5 1:0.5 2:0.5 3:0.25;")
    s.cmd("CLASS 0;")
    for cls, pts in (("POWER", [(13, 63), (18, 63), (30, 63), (45, 63)]), ("ground", [(12, 60)]),
                     ("analog", [(12.5, 41), (39, 20)])):
        for x, y in pts:
            s.cmd("CHANGE CLASS %s (%s %s);" % (cls, f(x * U), f(y * U)))
    # Every part's instances smashed (supplies and the frame not), as
    # schematics converted from older versions have them.
    for name, g, x, y in s.origins:
        if name[0] in "RCDLQUJ":
            s.cmd("SMASH (%s %s);" % (f(x * U), f(y * U)))
    # Plain text.
    s.cmd("LAYER 97;")
    s.cmd("TEXT 'Synthetic test circuit' R0 (%s %s);" % (f(20 * U), f(71 * U)))
    s.cmd("CHANGE SIZE 2.54 (%s %s);" % (f(20 * U), f(71 * U)))
    return s


# --- board -----------------------------------------------------------------

PLACE = {  # name: (package, x, y, orientation)
    "J1": ("TERM2", 10, 72, "R180"), "D2": ("SOD123", 20, 72, "R0"), "U1": ("TO220", 31, 72, "R0"),
    "C1": ("RADIAL2", 20, 65, "R0"), "C2": ("C0805", 38, 66, "R270"), "L1": ("C1206", 46, 72, "R0"),
    "C5": ("C0603", 54, 70, "R270"), "U3": ("DIL14", 75, 68, "R0"), "U2": ("SO16", 40, 40, "R0"),
    "R1": ("AXIAL10", 20, 45, "R0"), "C3": ("C0603", 28, 40, "R90"), "C6": ("C0603", 33, 44, "R90"),
    "C7": ("C0603", 75, 59, "R0"), "C8": ("C0603", 20, 32, "MR0"), "J2": ("HDR2X10", 60, 10, "MR180"),
    "J3": ("HDR1X6", 6, 40, "R90"), "J4": ("HDR1X6", 6, 56, "R90"), "U4": ("SO8", 25, 25, "R0"), "R2": ("R0603", 14, 28, "R0"),
    "C4": ("C0603", 14, 22, "R90"), "R3": ("R0603", 25, 17, "R0"), "R7": ("R0603", 36, 25, "R0"),
    "Q1": ("SOT23", 88, 50, "R0"), "R6": ("R0603", 80, 50, "R0"), "D1": ("LED0603", 92, 58, "R90"),
    "R8": ("R0603", 92, 65, "R90"), "Q2": ("SOT23", 88, 30, "R0"), "R9": ("R0603", 80, 30, "R0"),
    "R10": ("R0603", 84, 25, "R90"), "H1": ("MH3", 4, 76, "R0"), "H2": ("MH3", 96, 4, "R0"),
}


def pad(el, name):
    pk, x, y, o = PLACE[el]
    mirror = o.startswith("M")
    r = int(o.lstrip("MR"))
    for n, px, py, _ in genlib.PACKAGES[pk].pads:
        if n == name:
            rx, ry = rot(px, py, r, mirror)
            return (round(x + rx, 4), round(y + ry, 4))
    raise KeyError((el, name))


class Brd:
    def __init__(self):
        self.lines = []

    def cmd(self, s):
        self.lines.append(s)

    def pts(self, pts):
        out = []
        for q in pts:
            if isinstance(q[0], str):
                q = pad(*q)
            out.append("(%s %s)" % (f(q[0]), f(q[1])))
        return " ".join(out)

    def track(self, sig, layer, width, *pts):
        self.cmd("LAYER %d;" % layer)
        self.cmd("WIRE '%s' %s %s;" % (sig, f(width), self.pts(pts)))

    def via(self, sig, x, y):
        self.cmd("VIA '%s' (%s %s);" % (sig, f(x), f(y)))


def board(full=True):
    b = Brd()
    b.cmd("GRID MM;")
    b.cmd("SET WIRE_BEND 2;")
    b.cmd("DISPLAY ALL;")
    for el, (_, x, y, o) in PLACE.items():
        b.cmd("MOVE '%s' (%s %s);" % (el, f(x), f(y)))
        if o != "R0":
            b.cmd("ROTATE =%s '%s';" % (o, el))
    # U3's name smashed and moved above the package.
    b.cmd("SMASH U3;")
    b.cmd("LAYER 21;")
    b.cmd("TEXT 'SYNTH-BASE' R0 (55 76);")
    b.cmd("CHANGE SIZE 1.6 (55 76);")
    # A keep-out area in the top right corner (tRestrict).
    b.cmd("LAYER 41;")
    b.cmd("POLYGON 0.254 (84 70) (96 70) (96 77) (84 77) (84 70);")
    if not full:
        b.cmd("RATSNEST;")
        return b
    # Power.
    b.track("VRAW", 1, 0.6, ("J1", "1"), ("D2", "1"))
    b.track("VIN", 1, 0.6, ("D2", "2"), ("U1", "1"))
    b.track("VIN", 16, 0.6, ("C1", "1"), (18.73, 68), (27, 68), (28.46, 69.46), ("U1", "1"))
    b.track("VCC", 1, 0.6, ("U1", "3"), ("L1", "1"))
    b.track("VCC", 1, 0.6, ("C2", "1"), (38, 72))
    b.track("+3V3", 1, 0.6, ("L1", "2"), (52.8, 72), ("C5", "1"))
    b.cmd("CHANGE DRILL 0.6;")
    for el, (x, y) in (("C2", (38, 63)), ("C5", (54, 67))):
        b.via("GND", x, y)
        b.track("GND", 1, 0.8, (el, "2"), (x, y))
    # Reset: the controller, the capacitor, the pull-up.
    b.track("RST", 1, 0.254, ("U2", "2"), (36.825, 35), (30.5, 35), (28, 37.5), ("C3", "1"))
    b.track("RST", 1, 0.254, (28, 37.5), (16.5, 37.5), (14.92, 39.08), ("R1", "1"))
    b.via("GND", 28, 43)
    b.track("GND", 1, 0.8, ("C3", "2"), (28, 43))
    # Clock to the side header.
    b.track("CLK", 1, 0.254, ("U2", "3"), (38.095, 33.5), (13, 33.5), (10, 36.5), (8.23, 38.27), ("J3", "3"))
    # D0..D3: up to a via, down the bottom to the header.
    for i in range(4):
        x0, y0 = pad("U2", str(16 - i))
        vy = 44.5 if i % 2 == 0 else 46
        jx, jy = pad("J2", str(2 * i + 1))
        d = jx - x0
        b.track("D%d" % i, 1, 0.254, (x0, y0), (x0, vy))
        b.via("D%d" % i, x0, vy)
        b.track("D%d" % i, 16, 0.254, (x0, vy), (x0, 30), (jx, 30 - d), (jx, jy))
    # Ground: the bottom side, a corner of the top.
    b.cmd("LAYER 16;")
    b.cmd("POLYGON 'GND' 0.3 (1 1) (99 1) (99 79) (1 79) (1 1);")
    b.cmd("LAYER 1;")
    b.cmd("POLYGON 'GND' 0.3 (75 2) (98 2) (98 20) (75 20) (75 2);")
    b.cmd("RATSNEST;")
    return b


EAGLESCRIPT = os.path.join(REPO, "bin", "eaglescript.exe")


def run_eagle(work, drawing, script_lines, accept=()):
    sp = os.path.join(work, os.path.splitext(drawing)[0] + "-build.scr")
    text = "\n".join(script_lines).replace("%WORK%", work.replace("\\", "/")) + "\n"
    open(sp, "w", encoding="utf-8", newline="\n").write(text)
    args = [EAGLESCRIPT]
    for t in accept:
        args += ["-accept", t]
    args += ["-dialogs", os.path.join(work, "dialogs"), os.path.join(work, drawing), sp]
    r = subprocess.run(args, capture_output=True, text=True)
    print(r.stdout.strip(), r.stderr.strip())
    if r.returncode:
        sys.exit("eagle failed on %s" % drawing)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--script-only", action="store_true")
    ap.add_argument("--work", default=None)
    ap.add_argument("--install", action="store_true", help="copy the results into testdata/parity/base")
    a = ap.parse_args()
    s = schematic()
    if a.script_only:
        print("\n".join(s.lines))
        return
    subprocess.run(["go", "build", "-o", EAGLESCRIPT, "./tools/synthboards/eaglescript"], cwd=REPO, check=True)
    work = a.work or tempfile.mkdtemp(prefix="synthpair-")
    os.makedirs(work, exist_ok=True)
    # The library as Eagle writes it (connects sorted, spacing), so that
    # the parity cases start from Eagle's own file.
    lib = os.path.join(work, "lib")
    os.makedirs(lib, exist_ok=True)
    subprocess.run([sys.executable, os.path.join(os.path.dirname(os.path.abspath(__file__)), "genlib.py"),
                    "-o", os.path.join(lib, "synth-parts.lbr")], check=True)
    run_eagle(lib, "synth-parts.lbr", [])
    shutil.copy(os.path.join(lib, "synth-parts.lbr"), work)
    shutil.copy(os.path.join(BASE, "empty.sch"), os.path.join(work, "synth-base.sch"))
    run_eagle(work, "synth-base.sch", s.lines)
    bare = os.path.join(work, "bare")
    os.makedirs(bare, exist_ok=True)
    shutil.copy(os.path.join(work, "synth-base.sch"), bare)
    for d, full in ((work, True), (bare, False)):
        lines = ["BOARD;"] + board(full).lines + ["WRITE;", "EDIT .sch;"]
        run_eagle(d, "synth-base.sch", lines, accept=["Warning"])
    # The library edited, for UPDATE: a package's pads, a symbol's text, a
    # drill, a device's prefix and attribute.
    edit = os.path.join(work, "synth-edit")
    os.makedirs(edit, exist_ok=True)
    shutil.copy(os.path.join(work, "synth-parts.lbr"), edit)
    run_eagle(edit, "synth-parts.lbr", [
        "GRID MM;",
        "EDIT R0603.pac;", "CHANGE SMD 1.1 1.0 (-0.8 0) (0.8 0);",
        "EDIT R.sym;", "MOVE (-3.81 -3.302) (-3.81 -4.572);",
        "EDIT DIL14.pac;", "CHANGE DRILL 0.9 (-7.62 -3.81) (7.62 3.81);",
        "EDIT CTRL16.dev;", "PREFIX 'IC';", "ATTRIBUTE MPN 'CTRL-16B';",
        "WRITE;"])
    if a.install:
        for src, dst in (("synth-parts.lbr", "synth-parts.lbr"), ("synth-base.sch", "synth-base.sch"), ("synth-base.brd", "synth-base.brd"),
                         (os.path.join("bare", "synth-base.brd"), "synth-base-bare.brd"),
                         (os.path.join("synth-edit", "synth-parts.lbr"), os.path.join("synth-edit", "synth-parts.lbr"))):
            os.makedirs(os.path.dirname(os.path.join(BASE, dst)), exist_ok=True)
            shutil.copy(os.path.join(work, src), os.path.join(BASE, dst))
            print("installed", dst)
    print("work:", work)


if __name__ == "__main__":
    main()
