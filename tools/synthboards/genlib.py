"""The synthetic parts library: gen.py's land patterns with generic
symbols and device sets of our own (no vendor or Eagle library content),
for the synthetic schematic and board pair (genpair.py) and the parity
cases on it.

    python tools/synthboards/genlib.py [-o testdata/parity/base/synth-parts.lbr]

Symbols are drawn on the 0.1 inch grid, pins at multiples of 2.54 mm.
Device sets with several packages name their devices with a leading
dash (R-0603, R-AX), the logic device set uses Eagle's technology
placeholder (74*00: 74HC00N, 74LV00D).
"""
import argparse
import os
import sys
from xml.sax.saxutils import escape

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import gen  # noqa: E402
from gen import Pkg, f  # noqa: E402

REPO = gen.REPO
TEMPLATE = os.path.join(REPO, "testdata", "parity", "base", "empty.lbr")
LIBNAME = "synth-parts"

# --- packages: gen.py's, a few more, each with >NAME and >VALUE ----------

PACKAGES = dict(gen.PACKAGES)


def dil(name, n, row=7.62):
    p = Pkg(name, "Dual in-line, %d pins, %s mm rows" % (n, f(row)))
    half = n // 2
    x0 = -(half - 1) * 2.54 / 2
    for i in range(half):
        p.pad(i + 1, x0 + i * 2.54, -row / 2, 0.8, 1.6, "square" if i == 0 else None)
    for i in range(half):
        p.pad(half + i + 1, -x0 - i * 2.54, row / 2, 0.8, 1.6)
    p.rect(half * 2.54, row - 2.4)
    p.label(row / 2 + 1.2)
    return p


def sod(name):
    p = gen.two_pad(name, 3.4, 1.0, 1.2, (2.7, 1.6))
    p.desc = "Two-terminal diode, %s" % name
    p.draw.append('<wire x1="-0.6" y1="-0.8" x2="-0.6" y2="0.8" width="0.2" layer="21"/>')
    return p


for p in (dil("DIL14", 14), dil("DIL16", 16), sod("SOD123")):
    PACKAGES[p.name] = p

for p in PACKAGES.values():
    if not any("&gt;VALUE" in d for d in p.draw) and p.pads:
        ys = [y for _, _, y, _ in p.pads]
        p.draw.append('<text x="0" y="%s" size="0.8" layer="27" align="center">&gt;VALUE</text>' % f(min(ys) - 1.6))
    if not any("&gt;NAME" in d for d in p.draw) and p.pads:
        ys = [y for _, _, y, _ in p.pads]
        p.label(max(ys) + 1.6)

# --- symbols ---------------------------------------------------------------


class Sym:
    def __init__(self, name):
        self.name = name
        self.items = []
        self.pins = {}  # name -> (x, y, rot)

    def line(self, *pts, width=0.254):
        for (a, b), (c, d) in zip(pts, pts[1:]):
            self.items.append('<wire x1="%s" y1="%s" x2="%s" y2="%s" width="%s" layer="94"/>' % (
                f(a), f(b), f(c), f(d), f(width)))

    def box(self, x1, y1, x2, y2, width=0.4064):
        self.line((x1, y1), (x2, y1), (x2, y2), (x1, y2), (x1, y1), width=width)

    def circle(self, x, y, r, width=0.254):
        self.items.append('<circle x="%s" y="%s" radius="%s" width="%s" layer="94"/>' % (f(x), f(y), f(r), f(width)))

    def text(self, x, y, s, layer=94, size=1.778, rot=None):
        r = ' rot="%s"' % rot if rot else ""
        self.items.append('<text x="%s" y="%s" size="%s" layer="%d"%s>%s</text>' % (
            f(x), f(y), f(size), layer, r, escape(s)))

    def names(self, x, y, vx=None, vy=None):
        self.text(x, y, ">NAME", 95)
        if vx is not None:
            self.text(vx, vy, ">VALUE", 96)

    def pin(self, name, x, y, rot=0, length="short", direction="pas", visible="off", swap=0, function=None):
        a = ""
        if visible != "both":
            a += ' visible="%s"' % visible
        if length != "long":
            a += ' length="%s"' % length
        if direction != "io":
            a += ' direction="%s"' % direction
        if function:
            a += ' function="%s"' % function
        if swap:
            a += ' swaplevel="%d"' % swap
        if rot:
            a += ' rot="R%d"' % rot
        self.items.append('<pin name="%s" x="%s" y="%s"%s/>' % (escape(name), f(x), f(y), a))
        self.pins[name] = (x, y, rot)

    def xml(self):
        return '<symbol name="%s">\n%s\n</symbol>' % (self.name, "\n".join(self.items))


SYMBOLS = {}


def sym(s):
    SYMBOLS[s.name] = s
    return s


s = sym(Sym("R"))
s.box(-2.54, -0.889, 2.54, 0.889, 0.254)
s.names(-3.81, 1.4986, -3.81, -3.302)
s.pin("1", -5.08, 0, swap=1)
s.pin("2", 5.08, 0, 180, swap=1)

s = sym(Sym("C"))
s.line((-0.635, -1.524), (-0.635, 1.524))
s.line((0.635, -1.524), (0.635, 1.524))
s.names(-2.54, 2.159, -2.54, -3.81)
s.pin("1", -2.54, 0, length="point", swap=1)
s.pin("2", 2.54, 0, 180, length="point", swap=1)

s = sym(Sym("CPOL"))
s.line((-0.635, -1.524), (-0.635, 1.524))
s.line((0.635, -1.524), (0.635, 1.524), width=0.6)
s.text(-2.2, 0.6, "+", size=1.27)
s.names(-2.54, 2.159, -2.54, -3.81)
s.pin("+", -2.54, 0, length="point")
s.pin("-", 2.54, 0, 180, length="point")

s = sym(Sym("L"))
for i in range(4):
    s.items.append('<wire x1="%s" y1="0" x2="%s" y2="0" width="0.254" layer="94" curve="-180"/>' % (
        f(-2.54 + i * 1.27), f(-2.54 + (i + 1) * 1.27)))
s.names(-3.81, 1.4986, -3.81, -3.302)
s.pin("1", -5.08, 0, swap=1)
s.pin("2", 5.08, 0, 180, swap=1)

s = sym(Sym("D"))
s.line((-1.27, -1.27), (1.27, 0), (-1.27, 1.27), (-1.27, -1.27))
s.line((1.27, -1.27), (1.27, 1.27))
s.names(-2.54, 1.905, -2.54, -3.81)
s.pin("A", -2.54, 0, length="point")
s.pin("C", 2.54, 0, 180, length="point")

s = sym(Sym("LED"))
s.line((-1.27, -1.27), (1.27, 0), (-1.27, 1.27), (-1.27, -1.27))
s.line((1.27, -1.27), (1.27, 1.27))
s.line((0, 1.6), (0.8, 2.6))
s.line((0.9, 1.6), (1.7, 2.6))
s.names(-2.54, 3.175, -2.54, -3.81)
s.pin("A", -2.54, 0, length="point")
s.pin("C", 2.54, 0, 180, length="point")

s = sym(Sym("NPN"))
s.line((-0.254, -2.54), (-0.254, 2.54), width=0.4)
s.line((-0.254, 1.0), (2.54, 2.54))
s.line((-0.254, -1.0), (2.54, -2.54))
s.line((1.6, -2.4), (2.54, -2.54), (2.2, -1.6))
s.names(3.81, 0.635, 3.81, -1.905)
s.pin("B", -2.54, 0, length="point", direction="in")
s.pin("C", 2.54, 5.08, 270, length="short")
s.pin("E", 2.54, -5.08, 90, length="short")

s = sym(Sym("NMOS"))
s.line((-1.27, -2.0), (-1.27, 2.0), width=0.3)
s.line((-0.635, -2.54), (-0.635, -1.27))
s.line((-0.635, -0.635), (-0.635, 0.635))
s.line((-0.635, 1.27), (-0.635, 2.54))
s.line((-0.635, 1.9), (2.54, 1.9), (2.54, 2.54))
s.line((-0.635, -1.9), (2.54, -1.9), (2.54, -2.54))
s.line((-0.635, 0), (2.54, 0), (2.54, -1.9))
s.line((-2.54, 0), (-1.27, 0))
s.names(3.81, 0.635, 3.81, -1.905)
s.pin("G", -2.54, 0, length="point", direction="in")
s.pin("D", 2.54, 5.08, 270, length="short")
s.pin("S", 2.54, -5.08, 90, length="short")

s = sym(Sym("NAND"))
s.line((-5.08, 5.08), (0, 5.08), width=0.4064)
s.items.append('<wire x1="0" y1="5.08" x2="0" y2="-5.08" width="0.4064" layer="94" curve="-180"/>')
s.line((0, -5.08), (-5.08, -5.08), (-5.08, 5.08), width=0.4064)
s.names(-5.08, 5.715, -5.08, -7.62)
s.pin("I0", -10.16, 2.54, length="middle", direction="in", visible="pad", swap=1)
s.pin("I1", -10.16, -2.54, length="middle", direction="in", visible="pad", swap=1)
s.pin("O", 10.16, 0, 180, length="middle", direction="out", visible="pad", function="dot")

s = sym(Sym("PWR2"))
s.text(-1.27, -1.27, ">NAME", 95)
s.pin("VCC", 0, 7.62, 270, length="middle", direction="pwr", visible="pad")
s.pin("GND", 0, -7.62, 90, length="middle", direction="pwr", visible="pad")

s = sym(Sym("OPAMP"))
s.line((-5.08, 5.08), (5.08, 0), (-5.08, -5.08), (-5.08, 5.08), width=0.4064)
s.text(-4.2, 1.6, "+", size=1.27)
s.text(-4.2, -2.8, "-", size=1.27)
s.names(2.54, 3.81, 2.54, -5.08)
s.pin("+IN", -7.62, 2.54, length="short", direction="in", visible="pad")
s.pin("-IN", -7.62, -2.54, length="short", direction="in", visible="pad")
s.pin("OUT", 7.62, 0, 180, length="short", direction="out", visible="pad")

s = sym(Sym("REG"))
s.box(-5.08, -2.54, 5.08, 2.54)
s.names(-5.08, 3.175, -5.08, -5.715)
s.pin("IN", -7.62, 0, length="short", direction="pwr", visible="pin")
s.pin("OUT", 7.62, 0, 180, length="short", direction="pwr", visible="pin")
s.pin("GND", 0, -5.08, 90, length="short", direction="pwr", visible="pin")


def ic(name, left, right, w=15.24):
    """A box with pins down both sides, 2.54 mm apart."""
    s = Sym(name)
    n = max(len(left), len(right))
    top = (n - 1) * 2.54 / 2 + 2.54
    # Pins on the 0.1 inch grid with the origin on it too (an even count:
    # all half a step up).
    up = 1.27 if n % 2 == 0 else 0
    s.box(-w / 2, -top + up, w / 2, top + up)
    s.names(-w / 2, top + up + 0.635, -w / 2, -top + up - 2.54)
    for i, (pn, d) in enumerate(left):
        s.pin(pn, -w / 2 - 5.08, top + up - 2.54 - i * 2.54, length="short", direction=d, visible="pin")
    for i, (pn, d) in enumerate(right):
        s.pin(pn, w / 2 + 5.08, top + up - 2.54 - i * 2.54, 180, length="short", direction=d, visible="pin")
    return sym(s)


CTRL_LEFT = [("VDD", "pwr"), ("RST", "in"), ("CLK", "in"), ("A0", "in"), ("A1", "in"), ("A2", "in"),
             ("A3", "io"), ("VSS", "pwr")]
CTRL_RIGHT = [("P0", "io"), ("P1", "io"), ("P2", "io"), ("P3", "io"), ("P4", "io"), ("P5", "io"),
              ("P6", "io"), ("P7", "io")]
ic("CTRL16", CTRL_LEFT, CTRL_RIGHT)


def conn(name, n):
    s = Sym(name)
    top = (n - 1) * 2.54 / 2 + 2.54
    up = 1.27 if n % 2 == 0 else 0  # pins and origin on the 0.1 inch grid
    s.box(-2.54, -top + up, 2.54, top + up)
    s.names(-2.54, top + up + 0.635, -2.54, -top + up - 2.54)
    for i in range(n):
        s.pin(str(i + 1), -7.62, top + up - 2.54 - i * 2.54, length="middle", visible="pad")
    return sym(s)


conn("CONN6", 6)
conn("CONN2", 2)

# An expansion header with named pins.
EXP6_PINS = ["+V", "IO1", "IO2", "IO3", "IO4", "GND"]
s = sym(Sym("EXP6"))
s.box(-2.54, -7.62, 2.54, 10.16)
s.names(-2.54, 10.795, -2.54, -10.16)
for i, pn in enumerate(EXP6_PINS):
    s.pin(pn, -7.62, 7.62 - i * 2.54, length="middle", visible="pin", direction="pwr" if pn in ("+V", "GND") else "io")

# A 2x10 connector drawn as two columns (odd pins left, even right).
s = sym(Sym("CONN20"))
s.box(-5.08, -15.24, 5.08, 12.7)
s.names(-5.08, 13.335, -5.08, -17.78)
for i in range(10):
    s.pin(str(2 * i + 1), -10.16, 10.16 - i * 2.54, length="middle", visible="pad")
    s.pin(str(2 * i + 2), 10.16, 10.16 - i * 2.54, 180, length="middle", visible="pad")


def supply(name, label_y, bar):
    s = Sym(name)
    if bar:
        s.line((-1.905, 0), (1.905, 0))
        s.text(-2.54, -2.54, ">VALUE", 96)
        s.pin(name, 0, 2.54, 270, length="short", direction="sup", visible="off")
    else:
        s.line((-1.27, 0), (0, 1.27), (1.27, 0))
        s.text(-1.905, 1.905, ">VALUE", 96)
        s.pin(name, 0, -2.54, 90, length="short", direction="sup", visible="off")
    return sym(s)


supply("GND", 0, True)
supply("VCC", 0, False)
supply("+3V3", 0, False)

s = sym(Sym("MH"))
s.circle(0, 0, 1.6)
s.text(-2.54, 2.54, ">NAME", 95)

# A drawing frame of our own: border, zones and a title block.
s = sym(Sym("FRAME-A4"))
W, H = 279.4, 190.5
s.items.append('<frame x1="0" y1="0" x2="%s" y2="%s" columns="6" rows="4" layer="94"/>' % (f(W), f(H)))
s.line((W - 101.6, 0), (W - 101.6, 20.32), (W, 20.32), width=0.1016)
s.line((W - 101.6, 10.16), (W, 10.16), width=0.1016)
s.text(W - 99.06, 12.7, ">DRAWING_NAME", 94, 2.54)
s.text(W - 99.06, 2.54, ">SHEET", 94, 2.54)
s.text(W - 50.8, 2.54, ">LAST_DATE_TIME", 94, 2.54)

# --- device sets -------------------------------------------------------------


class DS:
    def __init__(self, name, prefix, uservalue=False, desc=None):
        self.name, self.prefix, self.uservalue, self.desc = name, prefix, uservalue, desc
        self.gates = []  # (name, sym, x, y, extra)
        self.devices = []  # (name, pkg, connects[(gate, pin, pad)], techs[(name, attrs)])

    def gate(self, name, symbol, x=0, y=0, swaplevel=0, addlevel=None):
        e = ""
        if addlevel:
            e += ' addlevel="%s"' % addlevel
        if swaplevel:
            e += ' swaplevel="%d"' % swaplevel
        self.gates.append((name, symbol, x, y, e))
        return self

    def device(self, name, pkg=None, connects=(), techs=(("", ()),)):
        self.devices.append((name, pkg, list(connects), list(techs)))
        return self

    def xml(self):
        a = ' prefix="%s"' % self.prefix
        if self.uservalue:
            a += ' uservalue="yes"'
        out = ['<deviceset name="%s"%s>' % (escape(self.name), a)]
        if self.desc:
            out.append("<description>%s</description>" % escape(self.desc))
        out.append("<gates>")
        for n, sy, x, y, e in self.gates:
            out.append('<gate name="%s" symbol="%s" x="%s" y="%s"%s/>' % (n, sy, f(x), f(y), e))
        out.append("</gates>\n<devices>")
        for n, pkg, cons, techs in self.devices:
            p = ' package="%s"' % pkg if pkg else ""
            out.append('<device name="%s"%s>' % (escape(n), p))
            if cons:
                # Sorted by gate and pin, as Eagle writes them once a library
                # has been edited (unedited, it keeps the order it read).
                out.append("<connects>")
                for g, pin, pad in sorted(cons, key=lambda c: (c[0], c[1])):
                    out.append('<connect gate="%s" pin="%s" pad="%s"/>' % (g, escape(pin), pad))
                out.append("</connects>")
            out.append("<technologies>")
            for tn, attrs in techs:
                if attrs:
                    out.append('<technology name="%s">' % tn)
                    for k, v in attrs:
                        out.append('<attribute name="%s" value="%s"/>' % (k, escape(v)))
                    out.append("</technology>")
                else:
                    out.append('<technology name="%s"/>' % tn)
            out.append("</technologies>\n</device>")
        out.append("</devices>\n</deviceset>")
        return "\n".join(out)


DEVICESETS = []


def ds(d):
    DEVICESETS.append(d)
    return d


def two(g="G$1", a="1", b="2"):
    return [(g, a, "1"), (g, b, "2")]


d = ds(DS("R", "R", True, "Resistor")).gate("G$1", "R")
for n, p in (("-0603", "R0603"), ("-0402", "R0402"), ("-AX", "AXIAL10")):
    d.device(n, p, two())
d = ds(DS("C", "C", True, "Capacitor")).gate("G$1", "C")
for n, p in (("-0603", "C0603"), ("-0805", "C0805"), ("-1206", "C1206")):
    d.device(n, p, two())
ds(DS("CPOL", "C", True, "Polarized capacitor")).gate("G$1", "CPOL").device("", "RADIAL2", two(a="+", b="-"))
ds(DS("L", "L", True, "Inductor")).gate("G$1", "L").device("", "C1206", two())
ds(DS("D", "D", True, "Diode")).gate("G$1", "D").device("", "SOD123", two(a="A", b="C"))
ds(DS("LED", "D", True, "Light emitting diode")).gate("G$1", "LED").device("", "LED0603", two(a="A", b="C"))
ds(DS("NPN", "Q", True, "NPN transistor")).gate("G$1", "NPN").device(
    "", "SOT23", [("G$1", "B", "1"), ("G$1", "E", "2"), ("G$1", "C", "3")])
ds(DS("NMOS", "Q", True, "N-channel MOSFET")).gate("G$1", "NMOS").device(
    "", "SOT23", [("G$1", "G", "1"), ("G$1", "S", "2"), ("G$1", "D", "3")])

nand = ds(DS("74*00", "U", False, "Quad two-input NAND"))
for i, g in enumerate("ABCD"):
    nand.gate(g, "NAND", 0, 30.48 - i * 20.32, swaplevel=1)
nand.gate("P", "PWR2", 30.48, 0, addlevel="request")
pins = []
for i, g in enumerate("ABCD"):
    base = [1, 4, 9, 12][i]
    pins += [(g, "I0", str(base)), (g, "I1", str(base + 1)), (g, "O", str(base + 2 if i < 2 else base - 1))]
pins += [("P", "GND", "7"), ("P", "VCC", "14")]
techs = [("HC", (("FAMILY", "high-speed CMOS"),)), ("LV", (("FAMILY", "low-voltage CMOS"),))]
nand.device("N", "DIL14", pins, techs).device("D", "SO14", pins, techs)

op = ds(DS("OPAMP2", "U", True, "Dual operational amplifier"))
op.gate("A", "OPAMP", 0, 10.16, swaplevel=1).gate("B", "OPAMP", 0, -10.16, swaplevel=1)
op.gate("P", "PWR2", 20.32, 0, addlevel="request")
op.device("", "SO8", [("A", "OUT", "1"), ("A", "-IN", "2"), ("A", "+IN", "3"), ("P", "GND", "4"),
                      ("B", "+IN", "5"), ("B", "-IN", "6"), ("B", "OUT", "7"), ("P", "VCC", "8")])

ds(DS("REG", "U", True, "Fixed linear regulator")).gate("G$1", "REG").device(
    "", "TO220", [("G$1", "IN", "1"), ("G$1", "GND", "2"), ("G$1", "OUT", "3")])

ctrl = ds(DS("CTRL16", "U", False, "Generic 16-pin controller"))
ctrl.gate("G$1", "CTRL16")
order = ["VDD", "RST", "CLK", "A0", "A1", "A2", "A3", "VSS", "P7", "P6", "P5", "P4", "P3", "P2", "P1", "P0"]
ctrl.device("", "SO16", [("G$1", n, str(i + 1)) for i, n in enumerate(order)],
            [("", (("MPN", "CTRL-16"),))])

ds(DS("CONN6", "J", False, "Six-way header")).gate("G$1", "CONN6").device(
    "", "HDR1X6", [("G$1", str(i), str(i)) for i in range(1, 7)])
ds(DS("EXP6", "J", False, "Expansion header")).gate("G$1", "EXP6").device(
    "", "HDR1X6", [("G$1", n, str(i + 1)) for i, n in enumerate(EXP6_PINS)])
ds(DS("CONN2", "J", False, "Two-way terminal")).gate("G$1", "CONN2").device(
    "", "TERM2", [("G$1", "1", "1"), ("G$1", "2", "2")])
# HDR2X10's pads go down each column: 1,2 the first column's two rows.
ds(DS("CONN20", "J", False, "Twenty-way header")).gate("G$1", "CONN20").device(
    "", "HDR2X10", [("G$1", str(i), str(i)) for i in range(1, 21)])
for n in ("GND", "VCC", "+3V3"):
    ds(DS(n, "SUPPLY", False, "Supply symbol")).gate("G$1", n).device("")
ds(DS("MH", "H", False, "Mounting hole")).gate("G$1", "MH").device("", "MH3")
ds(DS("FRAME-A4", "FRAME", False, "A4 landscape drawing frame")).gate("G$1", "FRAME-A4").device("")


def xml():
    t = open(TEMPLATE, encoding="utf-8").read()
    used = set()
    for d in DEVICESETS:
        for _, p, _, _ in d.devices:
            if p:
                used.add(p)
    pk = "\n".join(PACKAGES[n].xml() for n in sorted(used))
    sy = "\n".join(s.xml() for s in SYMBOLS.values())
    dv = "\n".join(d.xml() for d in DEVICESETS)
    t = t.replace("<library>\n", "<library>\n<description>Synthetic test parts (Beagle).</description>\n")
    t = t.replace("<packages>\n</packages>", "<packages>\n" + pk + "\n</packages>")
    t = t.replace("<symbols>\n</symbols>", "<symbols>\n" + sy + "\n</symbols>")
    t = t.replace("<devicesets>\n</devicesets>", "<devicesets>\n" + dv + "\n</devicesets>")
    return t


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("-o", default=os.path.join(REPO, "testdata", "parity", "base", "synth-parts.lbr"))
    a = ap.parse_args()
    with open(a.o, "w", encoding="utf-8", newline="\n") as fp:
        fp.write(xml())
    print("%s: %d packages, %d symbols, %d device sets" % (
        a.o, xml().count("<package "), len(SYMBOLS), len(DEVICESETS)))


if __name__ == "__main__":
    main()
