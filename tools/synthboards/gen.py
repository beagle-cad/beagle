"""Synthetic autorouter test boards: dense, detailed boards built from a
library of our own (land patterns drawn here from generic JEDEC-style
dimensions), placed and wired by rule with fixed seeds, so the set is
reproducible and independent of any real design.

    python tools/synthboards/gen.py [-o testdata/synth] [name ...]

Each board is Beagle's new-board template (internal/editor/templates/
new.brd: layers, design rules) with an outline, the parts, the signals
(unrouted: airwires only, no planes) and the autorouter's settings with
TopRouter off. Power nets are signals of a wider net class, routed as
tracks. Names are generic (U, R, C, D, J; nets by function or N###).
"""
import argparse
import math
import os
import random
import re
import sys
from xml.sax.saxutils import escape

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
TEMPLATE = os.path.join(REPO, "internal", "editor", "templates", "new.brd")
LIB = "synth"


def f(v):
    s = "%.4f" % v
    s = s.rstrip("0").rstrip(".")
    return "0" if s in ("-0", "") else s


# --- packages -------------------------------------------------------------


class Pkg:
    def __init__(self, name, desc):
        self.name, self.desc = name, desc
        self.pads = []  # (name, x, y, xml)
        self.draw = []

    def smd(self, name, x, y, dx, dy, rot=0, round_=0):
        a = ' rot="R%d"' % rot if rot else ""
        r = ' roundness="%d"' % round_ if round_ else ""
        self.pads.append((str(name), x, y, '<smd name="%s" x="%s" y="%s" dx="%s" dy="%s" layer="1"%s%s/>' % (
            name, f(x), f(y), f(dx), f(dy), r, a)))

    def pad(self, name, x, y, drill, dia, shape=None):
        s = ' shape="%s"' % shape if shape else ""
        self.pads.append((str(name), x, y, '<pad name="%s" x="%s" y="%s" drill="%s" diameter="%s"%s/>' % (
            name, f(x), f(y), f(drill), f(dia), s)))

    def rect(self, w, h, layer=21, width=0.127):
        x, y = w / 2, h / 2
        pts = [(-x, -y), (x, -y), (x, y), (-x, y), (-x, -y)]
        for (a, b), (c, d) in zip(pts, pts[1:]):
            self.draw.append('<wire x1="%s" y1="%s" x2="%s" y2="%s" width="%s" layer="%d"/>' % (
                f(a), f(b), f(c), f(d), f(width), layer))

    def dot(self, x, y, r=0.2):
        self.draw.append('<circle x="%s" y="%s" radius="%s" width="0.2" layer="21"/>' % (f(x), f(y), f(r)))

    def label(self, y):
        self.draw.append('<text x="0" y="%s" size="0.8" layer="25" align="center">&gt;NAME</text>' % f(y))

    def xml(self):
        body = [p[3] for p in self.pads] + self.draw
        return ('<package name="%s">\n<description>%s</description>\n' % (self.name, escape(self.desc)) +
                "\n".join(body) + "\n</package>")


def two_pad(name, pitch, dx, dy, body):
    p = Pkg(name, "Two-terminal chip, %s mm pad pitch" % f(pitch))
    p.smd(1, -pitch / 2, 0, dx, dy)
    p.smd(2, pitch / 2, 0, dx, dy)
    p.rect(body[0], body[1], 51)
    return p


def sot23(name, n):
    p = Pkg(name, "Small outline transistor, %d leads" % n)
    if n == 3:
        p.smd(1, -0.95, -1.1, 0.6, 0.9)
        p.smd(2, 0.95, -1.1, 0.6, 0.9)
        p.smd(3, 0, 1.1, 0.6, 0.9)
    else:
        for i, x in enumerate((-0.95, 0, 0.95)):
            p.smd(i + 1, x, -1.25, 0.55, 1.0)
        p.smd(4, 0.95, 1.25, 0.55, 1.0)
        p.smd(5, -0.95, 1.25, 0.55, 1.0)
    p.rect(2.9, 1.5, 51)
    return p


def dual_row(name, n, pitch, span, dx, dy, desc):
    """Gull-wing dual row: pin 1 bottom left, counterclockwise."""
    p = Pkg(name, desc)
    half = n // 2
    x0 = -(half - 1) * pitch / 2
    for i in range(half):
        p.smd(i + 1, x0 + i * pitch, -span / 2, dx, dy)
    for i in range(half):
        p.smd(half + i + 1, -x0 - i * pitch, span / 2, dx, dy)
    p.rect((half - 1) * pitch + 1.2, span - dy - 0.6)
    p.dot(x0, -span / 2 + dy / 2 + 0.6)
    p.label(span / 2 + dy / 2 + 0.6)
    return p


def quad(name, n, pitch, span, dx, dy, desc):
    """Quad flat: pin 1 at the left of the bottom side, counterclockwise."""
    p = Pkg(name, desc)
    side = n // 4
    x0 = -(side - 1) * pitch / 2
    k = 1
    for i in range(side):  # bottom, left to right
        p.smd(k, x0 + i * pitch, -span / 2, dx, dy)
        k += 1
    for i in range(side):  # right, bottom to top
        p.smd(k, span / 2, x0 + i * pitch, dy, dx)
        k += 1
    for i in range(side):  # top, right to left
        p.smd(k, -x0 - i * pitch, span / 2, dx, dy)
        k += 1
    for i in range(side):  # left, top to bottom
        p.smd(k, -span / 2, -x0 - i * pitch, dy, dx)
        k += 1
    body = span - dy - 0.4
    p.rect(body, body)
    p.dot(x0 - 0.8, -span / 2 + dy / 2 + 0.8)
    p.label(span / 2 + dy / 2 + 0.8)
    return p


def bga(name, rows, pitch, ball):
    p = Pkg(name, "Ball grid array, %dx%d, %s mm pitch" % (rows, rows, f(pitch)))
    letters = "ABCDEFGHJKLMNPRTUVWY"
    o = (rows - 1) * pitch / 2
    for r in range(rows):
        for c in range(rows):
            p.smd("%s%d" % (letters[r], c + 1), -o + c * pitch, o - r * pitch, ball, ball, round_=100)
    p.rect(rows * pitch + 1, rows * pitch + 1)
    p.dot(-o - 1, o + 1)
    p.label(o + 1.6)
    return p


def header(name, cols, rows, pitch=2.54, drill=1.0, dia=1.7):
    p = Pkg(name, "Pin header, %dx%d, %s mm" % (rows, cols, f(pitch)))
    x0 = -(cols - 1) * pitch / 2
    y0 = -(rows - 1) * pitch / 2
    k = 1
    for c in range(cols):
        for r in range(rows):
            p.pad(k, x0 + c * pitch, y0 + r * pitch, drill, dia, "square" if k == 1 else None)
            k += 1
    p.rect(cols * pitch, rows * pitch)
    p.label(rows * pitch / 2 + 0.8)
    return p


def fpc(name, n, pitch=0.5):
    p = Pkg(name, "Flat flex connector, %d contacts, %s mm" % (n, f(pitch)))
    x0 = -(n - 1) * pitch / 2
    for i in range(n):
        p.smd(i + 1, x0 + i * pitch, 0, 0.3, 1.3)
    p.smd("M1", x0 - 2.0, -2.6, 1.8, 2.2)
    p.smd("M2", -x0 + 2.0, -2.6, 1.8, 2.2)
    p.rect((n - 1) * pitch + 6, 5.4, 51)
    p.label(1.6)
    return p


def to220(name):
    p = Pkg(name, "Three-lead power package, upright")
    for i in range(3):
        p.pad(i + 1, (i - 1) * 2.54, 0, 1.1, 1.9)
    p.rect(10.2, 4.6)
    p.label(3.2)
    return p


def terminal(name, n, pitch=5.08):
    p = Pkg(name, "Screw terminal, %d ways, %s mm" % (n, f(pitch)))
    x0 = -(n - 1) * pitch / 2
    for i in range(n):
        p.pad(i + 1, x0 + i * pitch, 0, 1.3, 2.6)
    p.rect(n * pitch, 7.6)
    p.label(4.4)
    return p


def axial(name, span=10.16):
    p = Pkg(name, "Axial lead, %s mm lead spacing" % f(span))
    p.pad(1, -span / 2, 0, 0.8, 1.6)
    p.pad(2, span / 2, 0, 0.8, 1.6)
    p.rect(span - 3.4, 2.4)
    p.label(1.8)
    return p


def radial(name, span=2.54):
    p = Pkg(name, "Radial lead, %s mm lead spacing" % f(span))
    p.pad(1, -span / 2, 0, 0.8, 1.6, "square")
    p.pad(2, span / 2, 0, 0.8, 1.6)
    p.draw.append('<circle x="0" y="0" radius="2.6" width="0.127" layer="21"/>')
    p.label(3.2)
    return p


def sip(name, n, pitch=2.54):
    p = Pkg(name, "Single in-line, %d leads, %s mm" % (n, f(pitch)))
    x0 = -(n - 1) * pitch / 2
    for i in range(n):
        p.pad(i + 1, x0 + i * pitch, 0, 0.8, 1.6, "square" if i == 0 else None)
    p.rect(n * pitch, 2.6)
    p.label(2.0)
    return p


def mount_hole(name):
    p = Pkg(name, "Mounting hole, 3.2 mm")
    p.draw.append('<hole x="0" y="0" drill="3.2"/>')
    return p


PACKAGES = {}


def pk(p):
    PACKAGES[p.name] = p
    return p


pk(two_pad("C0402", 1.0, 0.6, 0.6, (1.0, 0.5)))
pk(two_pad("R0402", 1.0, 0.6, 0.6, (1.0, 0.5)))
pk(two_pad("R0603", 1.6, 0.9, 0.9, (1.6, 0.8)))
pk(two_pad("C0603", 1.6, 0.9, 0.9, (1.6, 0.8)))
pk(two_pad("LED0603", 1.6, 0.9, 0.9, (1.6, 0.8)))
pk(two_pad("C0805", 1.9, 1.1, 1.4, (2.0, 1.25)))
pk(two_pad("C1206", 3.0, 1.2, 1.8, (3.2, 1.6)))
pk(sot23("SOT23", 3))
pk(sot23("SOT23-5", 5))
pk(dual_row("SO8", 8, 1.27, 5.4, 0.6, 1.5, "Small outline, 8 leads, 1.27 mm"))
pk(dual_row("SO14", 14, 1.27, 5.4, 0.6, 1.5, "Small outline, 14 leads, 1.27 mm"))
pk(dual_row("SO16", 16, 1.27, 5.4, 0.6, 1.5, "Small outline, 16 leads, 1.27 mm"))
pk(dual_row("SSOP20", 20, 0.65, 5.8, 0.4, 1.5, "Shrink small outline, 20 leads, 0.65 mm"))
pk(dual_row("SSOP24", 24, 0.65, 5.8, 0.4, 1.5, "Shrink small outline, 24 leads, 0.65 mm"))
pk(dual_row("TSOP54", 54, 0.8, 11.6, 0.45, 1.6, "Thin small outline, 54 leads, 0.8 mm"))
pk(quad("QFN32", 32, 0.5, 4.9, 0.25, 0.8, "Quad no-lead, 32 pads, 0.5 mm, no exposed pad"))
pk(quad("QFP48", 48, 0.5, 8.4, 0.28, 1.4, "Quad flat, 48 leads, 0.5 mm"))
pk(quad("QFP64", 64, 0.5, 11.4, 0.28, 1.5, "Quad flat, 64 leads, 0.5 mm"))
pk(quad("QFP100", 100, 0.5, 15.4, 0.28, 1.5, "Quad flat, 100 leads, 0.5 mm"))
pk(quad("QFP144", 144, 0.5, 21.4, 0.28, 1.5, "Quad flat, 144 leads, 0.5 mm"))
pk(bga("BGA100", 10, 1.0, 0.45))
pk(header("HDR1X6", 6, 1))
pk(header("HDR2X10", 10, 2))
pk(header("HDR2X20", 20, 2))
pk(fpc("FPC30", 30))
pk(to220("TO220"))
pk(terminal("TERM2", 2))
pk(terminal("TERM4", 4))
pk(mount_hole("MH3"))
pk(axial("AXIAL10"))
pk(radial("RADIAL2"))
pk(sip("SIP9", 9))


# --- boards ---------------------------------------------------------------


class Board:
    def __init__(self, name, w, h, layers=2, seed=1):
        self.name, self.w, self.h, self.layers = name, w, h, layers
        self.rng = random.Random(seed)
        self.parts = []  # (ref, pkg, value, x, y, rot)
        self.nets = {}  # name -> [(ref, pad)]
        self.cls = {}
        self.used = set()
        self.count = {}
        self.rules = {}  # design rule overrides: name -> value
        self.setup = None  # "bottom": single sided

    def add(self, prefix, pkg, x, y, rot=0, value=None):
        n = self.count.get(prefix, 0) + 1
        self.count[prefix] = n
        ref = "%s%d" % (prefix, n)
        self.parts.append((ref, PACKAGES[pkg], value or pkg, x, y, rot))
        return ref

    def connect(self, net, *pins, power=False):
        lst = self.nets.setdefault(net, [])
        for p in pins:
            if p in self.used:
                raise ValueError("%s: %s %s already connected" % (self.name, p, net))
            self.used.add(p)
            lst.append(p)
        if power:
            self.cls[net] = 1

    def pads(self, ref):
        for r, p, *_ in self.parts:
            if r == ref:
                return [x[0] for x in p.pads]
        raise KeyError(ref)

    def pad_xy(self, ref, pad):
        for r, p, _, x, y, rot in self.parts:
            if r != ref:
                continue
            for n, px, py, _ in p.pads:
                if n == pad:
                    a = math.radians(rot)
                    return (x + px * math.cos(a) - py * math.sin(a), y + px * math.sin(a) + py * math.cos(a))
        raise KeyError((ref, pad))

    def free(self, ref):
        return [p for p in self.pads(ref) if (ref, p) not in self.used]

    def nn(self):
        self.count["N"] = self.count.get("N", 0) + 1
        return "N%03d" % self.count["N"]

    def decouple(self, ref, vcc_pads, gnd_pads, pkg="C0402", dist=1.6, vnet="+3V3"):
        """A cap beside each power pin, its other end on ground."""
        for vp, gp in zip(vcc_pads, gnd_pads):
            x, y = self.pad_xy(ref, vp)
            cx, cy = self.center(ref)
            dx, dy = x - cx, y - cy
            ln = math.hypot(dx, dy) or 1
            px, py = x + dx / ln * dist, y + dy / ln * dist
            rot = 0 if abs(dx) > abs(dy) else 90
            c = self.add("C", pkg, round(px, 2), round(py, 2), 90 - rot, "100n")
            self.connect(vnet, (ref, vp), (c, "1"), power=True)
            self.connect("GND", (ref, gp), (c, "2"), power=True)

    def center(self, ref):
        for r, _, _, x, y, _ in self.parts:
            if r == ref:
                return x, y

    def link(self, a, b, scramble=0.0, prefix=None):
        """One net per pair of pins a[i], b[j]: in order, with a share of
        them swapped at random (crossings to untangle)."""
        b = list(b)
        k = int(len(b) * scramble)
        for _ in range(k):
            i, j = self.rng.randrange(len(b)), self.rng.randrange(len(b))
            b[i], b[j] = b[j], b[i]
        for i, (p, q) in enumerate(zip(a, b)):
            self.connect("%s%d" % (prefix, i) if prefix else self.nn(), p, q)

    # --- output ---

    def xml(self):
        t = open(TEMPLATE, encoding="utf-8").read()
        plain = []
        pts = [(0, 0), (self.w, 0), (self.w, self.h), (0, self.h), (0, 0)]
        for (a, b), (c, d) in zip(pts, pts[1:]):
            plain.append('<wire x1="%s" y1="%s" x2="%s" y2="%s" width="0" layer="20"/>' % (f(a), f(b), f(c), f(d)))
        plain.append('<text x="1.5" y="1.5" size="1.2" layer="21">%s</text>' % escape(self.name))
        used = sorted({p.name for _, p, *_ in self.parts})
        lib = ('<library name="%s">\n<description>Synthetic test parts (Beagle)</description>\n<packages>\n' % LIB +
               "\n".join(PACKAGES[n].xml() for n in used) + "\n</packages>\n</library>")
        els = []
        for ref, p, val, x, y, rot in self.parts:
            r = ' rot="R%d"' % (rot % 360) if rot % 360 else ""
            els.append('<element name="%s" library="%s" package="%s" value="%s" x="%s" y="%s"%s/>' % (
                ref, LIB, p.name, escape(val), f(x), f(y), r))
        sigs = []
        for net in sorted(self.nets):
            pins = self.nets[net]
            if len(pins) < 2:
                continue
            c = ' class="1"' if self.cls.get(net) else ""
            sigs.append('<signal name="%s"%s>\n' % (escape(net), c) +
                        "\n".join('<contactref element="%s" pad="%s"/>' % (r, p) for r, p in pins) + "\n</signal>")
        t = t.replace("<plain>\n</plain>", "<plain>\n" + "\n".join(plain) + "\n</plain>")
        t = t.replace("<libraries>\n</libraries>", "<libraries>\n" + lib + "\n</libraries>")
        t = t.replace("<elements>\n</elements>", "<elements>\n" + "\n".join(els) + "\n</elements>")
        t = t.replace("<signals>\n</signals>", "<signals>\n" + "\n".join(sigs) + "\n</signals>")
        t = t.replace('<class number="0" name="default" width="0" drill="0">\n</class>',
                      '<class number="0" name="default" width="0" drill="0">\n</class>\n'
                      '<class number="1" name="power" width="0.4064" drill="0">\n</class>')
        t = re.sub(r'(<param name="TopRouterVariant" value=")1(")', r"\g<1>0\2", t)
        for k, v in self.rules.items():
            t, n = re.subn(r'(<param name="%s" value=")[^"]*(")' % re.escape(k), r"\g<1>%s\2" % v, t, count=1)
            assert n == 1, k
        if self.setup == "bottom":
            # Single sided: Top not routed (Eagle's PrefDir 0).
            t = t.replace('<param name="PrefDir.1" value="a"/>', '<param name="PrefDir.1" value="0"/>')
        if self.layers == 4:
            t = t.replace('<param name="layerSetup" value="(1*16)"/>', '<param name="layerSetup" value="(1*2*15*16)"/>')
            t = t.replace('<param name="PrefDir.2" value="0"/>', '<param name="PrefDir.2" value="|"/>')
            t = t.replace('<param name="PrefDir.15" value="0"/>', '<param name="PrefDir.15" value="-"/>')
            t = t.replace('<param name="PrefDir.1" value="a"/>', '<param name="PrefDir.1" value="-"/>')
            t = t.replace('<param name="PrefDir.16" value="a"/>', '<param name="PrefDir.16" value="|"/>')
            for n, nm in ((2, "Route2"), (15, "Route15")):
                t = t.replace('<layer number="%d" name="%s" color="%s" fill="1" visible="no" active="no"/>' % (
                    n, nm, {2: "16", 15: "23"}[n]),
                    '<layer number="%d" name="%s" color="%s" fill="1" visible="yes" active="yes"/>' % (
                        n, nm, {2: "16", 15: "23"}[n]))
        return t

    def stats(self):
        conns = sum(len(v) - 1 for v in self.nets.values() if len(v) > 1)
        pads = sum(len(p.pads) for _, p, *_ in self.parts)
        return "%s: %d parts, %d pads, %d signals, %d connections, %gx%g mm, %d layers" % (
            self.name, len(self.parts), pads, len([v for v in self.nets.values() if len(v) > 1]), conns,
            self.w, self.h, self.layers)


def quad_sides(b, ref, n):
    """The pads of a quad package per side: bottom, right, top, left."""
    s = n // 4
    pads = [str(i + 1) for i in range(n)]
    return [pads[i * s:(i + 1) * s] for i in range(4)]


def power_pins(side, every, offset=0):
    return [p for i, p in enumerate(side) if i % every == offset]


# --- 1: a microcontroller with peripherals --------------------------------


def mcu_periph():
    b = Board("synth-mcu-periph", 80, 60, seed=11)
    u = b.add("U", "QFP100", 40, 32, 0, "MCU100")
    sides = quad_sides(b, u, 100)
    # Power: pins 6, 19 of each side VDD, 7, 20 GND.
    vdd = [s[5] for s in sides] + [s[18] for s in sides]
    gnd = [s[6] for s in sides] + [s[19] for s in sides]
    b.decouple(u, vdd, gnd, dist=1.5)
    # Four serial memories left and right, SO8: CS, SO, WP, GND, SI, SCK, HOLD, VCC.
    mems = [b.add("U", "SO8", x, y, 90, "SFLASH") for x, y in ((14, 18), (14, 44), (66, 18), (66, 44))]
    for m in mems:
        b.connect("GND", (m, "4"), power=True)
        b.connect("+3V3", (m, "8"), power=True)
        c = b.add("C", "C0402", b.center(m)[0] + (4 if b.center(m)[0] < 40 else -4), b.center(m)[1], 90, "100n")
        b.connect("+3V3", (c, "1"), power=True)
        b.connect("GND", (c, "2"), power=True)
        r = b.add("R", "R0402", b.center(m)[0], b.center(m)[1] + 5.5, 0, "10k")
        b.connect(b.nn(), (m, "3"), (r, "1"))
        b.connect("+3V3", (r, "2"), power=True)
        r = b.add("R", "R0402", b.center(m)[0], b.center(m)[1] - 5.5, 0, "10k")
        b.connect(b.nn(), (m, "7"), (r, "1"))
        b.connect("+3V3", (r, "2"), power=True)
    left, right = sides[3], sides[1]
    for i, m in enumerate(mems):
        side = left if i < 2 else right
        k = 2 + (i % 2) * 8
        b.connect("SPI_SCK" if i < 2 else "SPI2_SCK", (m, "6"))
        b.connect("SPI_MOSI" if i < 2 else "SPI2_MOSI", (m, "5"))
        b.connect("SPI_MISO" if i < 2 else "SPI2_MISO", (m, "2"))
        b.connect("CS%d" % i, (m, "1"), (u, side[k]))
    b.connect("SPI_SCK", (u, left[12]))
    b.connect("SPI_MOSI", (u, left[13]))
    b.connect("SPI_MISO", (u, left[14]))
    b.connect("SPI2_SCK", (u, right[12]))
    b.connect("SPI2_MOSI", (u, right[13]))
    b.connect("SPI2_MISO", (u, right[14]))
    # A 40-pin header along the bottom: 24 lines from the bottom and top
    # sides, partly crossed.
    j = b.add("J", "HDR2X20", 40, 6, 0, "IO40")
    jp = b.pads(j)
    b.connect("GND", (j, jp[0]), (j, jp[39]), power=True)
    b.connect("+3V3", (j, jp[1]), power=True)
    bot = [p for p in sides[0] if (u, p) not in b.used][:20]
    b.link([(u, p) for p in bot], [(j, p) for p in jp[2:22]], scramble=0.3, prefix="IO")
    top = [p for p in sides[2] if (u, p) not in b.used][:12]
    b.link([(u, p) for p in top], [(j, p) for p in jp[22:34]], scramble=0.5, prefix="PB")
    # A 20-lead driver at the top, its outputs to a 6-pin header and LEDs.
    d = b.add("U", "SSOP20", 40, 52, 0, "DRV8")
    b.connect("GND", (d, "10"), power=True)
    b.connect("+3V3", (d, "20"), power=True)
    c = b.add("C", "C0402", 46, 52, 90, "100n")
    b.connect("+3V3", (c, "1"), power=True)
    b.connect("GND", (c, "2"), power=True)
    rest = [p for p in sides[2] if (u, p) not in b.used]
    for i in range(8):
        b.connect("DIN%d" % i, (u, rest[i]), (d, str(2 + i)))
    for i in range(8):
        led = b.add("D", "LED0603", 22 + i * 4.5 if i < 4 else 40 + (i - 4) * 4.5 + 5, 57.5, 0, "LED")
        r = b.add("R", "R0402", b.center(led)[0], 55, 0, "330")
        b.connect("DOUT%d" % i, (d, str(19 - i)), (r, "1"))
        b.connect(b.nn(), (r, "2"), (led, "1"))
        b.connect("GND", (led, "2"), power=True)
    # Debug header on the right.
    h = b.add("J", "HDR1X6", 74, 32, 90, "DBG")
    b.connect("GND", (h, "1"), power=True)
    b.connect("+3V3", (h, "2"), power=True)
    rest = [p for p in right if (u, p) not in b.used]
    for i in range(4):
        b.connect("DBG%d" % i, (u, rest[i]), (h, str(3 + i)))
    # Regulator: power in from a terminal.
    t = b.add("J", "TERM2", 8, 54, 0, "PWR")
    v = b.add("U", "SOT23-5", 16, 54, 0, "LDO")
    b.connect("VIN", (t, "1"), (v, "1"), (v, "3"), power=True)
    b.connect("GND", (t, "2"), (v, "2"), power=True)
    b.connect("+3V3", (v, "5"), power=True)
    for x in (12, 20):
        c = b.add("C", "C0805", x, 49, 90, "10u")
        b.connect("VIN" if x == 12 else "+3V3", (c, "1"), power=True)
        b.connect("GND", (c, "2"), power=True)
    for x, y in ((3.5, 3.5), (76.5, 3.5), (3.5, 46), (76.5, 56.5)):
        b.add("H", "MH3", x, y, 0, "MH")
    return b


# --- 2: an LED matrix -----------------------------------------------------


def led_matrix():
    b = Board("synth-led-matrix", 70, 76, seed=22)
    n = 10
    pitch = 5.0
    x0, y0 = 12, 16
    leds = {}
    for r in range(n):
        for c in range(n):
            leds[r, c] = b.add("D", "LED0603", x0 + c * pitch, y0 + r * pitch, 0, "LED")
    # Rows: anodes; columns: cathodes.
    for r in range(n):
        b.connect("ROW%d" % r, *[(leds[r, c], "1") for c in range(n)])
    for c in range(n):
        b.connect("COL%d" % c, *[(leds[r, c], "2") for r in range(n)])
    # Row drivers left (SOT23 switches with base resistors), column sinks
    # in an SSOP24 at the top.
    drv = b.add("U", "SSOP24", 36, 70, 0, "SINK16")
    b.connect("GND", (drv, "12"), power=True)
    b.connect("+5V", (drv, "24"), power=True)
    c = b.add("C", "C0402", 44, 70, 90, "100n")
    b.connect("+5V", (c, "1"), power=True)
    b.connect("GND", (c, "2"), power=True)
    outs = [str(p) for p in range(13, 23)]
    b.rng.shuffle(outs)
    for col in range(n):
        r = b.add("R", "R0402", x0 + col * pitch, 64, 90, "47")
        b.connect("COL%d" % col, (r, "1"))
        b.connect(b.nn(), (r, "2"), (drv, outs[col]))
    mcu = b.add("U", "QFP48", 36, 7.5, 0, "MCU48")
    sides = quad_sides(b, mcu, 48)
    b.decouple(mcu, [sides[1][3], sides[3][3]], [sides[1][4], sides[3][4]], vnet="+5V")
    ins = [str(p) for p in range(2, 12)]
    for i, p in enumerate(ins):
        pin = sides[2][(i + 5) % 12] if (mcu, sides[2][(i + 5) % 12]) not in b.used else None
        pin = pin or [q for q in sides[1] + sides[3] if (mcu, q) not in b.used][0]
        b.connect("CDRV%d" % i, (mcu, pin), (drv, p))
    for r in range(n):
        q = b.add("Q", "SOT23", 4, y0 + r * pitch, 270, "PMOS")
        rb = b.add("R", "R0402", 8, y0 + r * pitch + 1.6, 0, "1k")
        b.connect("ROW%d" % r, (q, "3"))
        b.connect("+5V", (q, "2"), power=True)
        b.connect(b.nn(), (q, "1"), (rb, "1"))
        pin = [q2 for q2 in sides[3] + sides[0] + sides[1] if (mcu, q2) not in b.used][0]
        b.connect("RDRV%d" % r, (rb, "2"), (mcu, pin))
    j = b.add("J", "HDR1X6", 65, 36, 90, "IN")
    b.connect("GND", (j, "1"), power=True)
    b.connect("+5V", (j, "2"), power=True)
    for i in range(4):
        pin = [q2 for q2 in sides[1] + sides[0] if (mcu, q2) not in b.used][0]
        b.connect("CTL%d" % i, (j, str(3 + i)), (mcu, pin))
    return b


# --- 3: a sensor hub of many small parts ---------------------------------


def sensor_hub():
    b = Board("synth-sensor-hub", 60, 52, seed=33)
    mcu = b.add("U", "QFN32", 30, 22, 0, "MCU32")
    sides = quad_sides(b, mcu, 32)
    b.decouple(mcu, [sides[0][2], sides[2][2]], [sides[0][3], sides[2][3]], dist=1.4)
    free = lambda: [p for s in sides for p in s if (mcu, p) not in b.used]  # noqa: E731
    scl, sda = free()[0], free()[1]
    b.connect("I2C_SCL", (mcu, scl))
    b.connect("I2C_SDA", (mcu, sda))
    for i, nm in enumerate(("I2C_SCL", "I2C_SDA")):
        r = b.add("R", "R0402", 30 + (i * 2 - 1) * 2.5, 28.5, 90, "4k7")
        b.connect(nm, (r, "1"))
        b.connect("+3V3", (r, "2"), power=True)
    # Ten small sensors around (SOT23-5: VDD, GND, INT, SCL, SDA) each with
    # a cap and an interrupt line to the MCU.
    spots = [(8, 8), (8, 22), (8, 36), (20, 40), (40, 40), (52, 36), (52, 22), (52, 8), (40, 4), (20, 4)]
    for i, (x, y) in enumerate(spots):
        s = b.add("U", "SOT23-5", x, y, (i * 90) % 360, "SENS")
        b.connect("+3V3", (s, "1"), power=True)
        b.connect("GND", (s, "2"), power=True)
        b.connect("I2C_SCL", (s, "4"))
        b.connect("I2C_SDA", (s, "5"))
        c = b.add("C", "C0402", x + 3, y + (1.5 if y < 22 else -1.5), 0, "100n")
        b.connect("+3V3", (c, "1"), power=True)
        b.connect("GND", (c, "2"), power=True)
        b.connect("INT%d" % i, (s, "3"), (mcu, free()[b.rng.randrange(len(free()))]))
    j = b.add("J", "FPC30", 30, 47, 180, "FPC")
    jp = [p for p in b.pads(j) if not p.startswith("M")]
    b.connect("GND", (j, jp[0]), (j, jp[-1]), (j, "M1"), (j, "M2"), power=True)
    b.connect("+3V3", (j, jp[1]), (j, jp[-2]), power=True)
    rest = free()
    b.link([(mcu, p) for p in rest], [(j, p) for p in jp[2:2 + len(rest)]], scramble=0.6, prefix="X")
    return b


# --- 4: a large QFP with two parallel memories (4 layers) ----------------


def qfp_memory(layers=4):
    b = Board("synth-qfp-memory%s" % ("" if layers == 4 else "-2l"), 90, 70, layers=layers, seed=44)
    u = b.add("U", "QFP144", 30, 35, 0, "LOGIC144")
    sides = quad_sides(b, u, 144)
    vdd = [s[i] for s in sides for i in (8, 26)]
    gnd = [s[i] for s in sides for i in (9, 27)]
    b.decouple(u, vdd, gnd, dist=1.5, vnet="+1V8")
    m1 = b.add("U", "TSOP54", 70, 50, 90, "SDR16")
    m2 = b.add("U", "TSOP54", 70, 20, 90, "SDR16")
    # Memory pinout (generic x16 SDR-like): VDD 1, 14, 27; VSS 28, 41, 54;
    # VDDQ 3, 9, 43, 49; VSSQ 6, 12, 46, 52; DQ 2,4,5,7,8,10,11,13,42,44,45,47,48,50,51,53;
    # A 23-26, 29-35, 22, 36; BA 20, 21; control 15-19, 37-39.
    dq = [2, 4, 5, 7, 8, 10, 11, 13, 42, 44, 45, 47, 48, 50, 51, 53]
    addr = [23, 24, 25, 26, 29, 30, 31, 32, 33, 34, 22, 35, 36]
    ctl = [15, 16, 17, 18, 19, 20, 21, 37, 38, 39]
    for m in (m1, m2):
        for p in (1, 14, 27, 3, 9, 43, 49):
            b.connect("+1V8", (m, str(p)), power=True)
        for p in (28, 41, 54, 6, 12, 46, 52):
            b.connect("GND", (m, str(p)), power=True)
        mx, my = b.center(m)
        for k, dy in enumerate((-9, -3, 3, 9)):
            c = b.add("C", "C0402", mx - 8.5, my + dy, 90, "100n")
            b.connect("+1V8", (c, "1"), power=True)
            b.connect("GND", (c, "2"), power=True)
    right, top, bottom = sides[1], sides[2], sides[0]
    pool = [p for p in right + top + bottom if (u, p) not in b.used]
    # Shared address and control, separate data.
    k = 0
    for i, a in enumerate(addr + ctl[:7]):
        b.connect("A%d" % i if i < len(addr) else "C%d" % (i - len(addr)), (u, pool[k]), (m1, str(a)), (m2, str(a)))
        k += 1
    for mi, m in enumerate((m1, m2)):
        for i, p in enumerate(ctl[7:]):
            b.connect("M%dC%d" % (mi, i), (u, pool[k]), (m, str(p)))
            k += 1
        order = list(dq)
        b.rng.shuffle(order)
        for i, p in enumerate(order):
            b.connect("M%dD%d" % (mi, i), (u, pool[k]), (m, str(p)))
            k += 1
    # The left side to a 2x20 header and a 2x10 header.
    j1 = b.add("J", "HDR2X20", 6, 35, 90, "EXP40")
    j2 = b.add("J", "HDR2X10", 30, 64, 0, "EXP20")
    left = [p for p in sides[3] if (u, p) not in b.used]
    jp = b.pads(j1)
    b.connect("GND", (j1, jp[0]), (j1, jp[39]), (j2, "1"), power=True)
    b.connect("+3V3", (j1, jp[1]), (j2, "2"), power=True)
    b.link([(u, p) for p in left], [(j1, p) for p in jp[2:2 + len(left)]], scramble=0.25, prefix="L")
    rest = [p for p in top + bottom + right if (u, p) not in b.used]
    b.link([(u, p) for p in rest[:18]], [(j2, p) for p in b.pads(j2)[2:20]], scramble=0.4, prefix="T")
    # Two regulators.
    t = b.add("J", "TERM2", 47.5, 65, 0, "5V")
    b.connect("+5V", (t, "1"), power=True)
    b.connect("GND", (t, "2"), power=True)
    for i, (x, out) in enumerate(((56, "+3V3"), (64, "+1V8"))):
        v = b.add("U", "SOT23-5", x, 66, 0, "LDO")
        b.connect("+5V", (v, "1"), (v, "3"), power=True)
        b.connect("GND", (v, "2"), power=True)
        b.connect(out, (v, "5"), power=True)
        c = b.add("C", "C0805", x + 4, 66, 90, "10u")
        b.connect(out, (c, "1"), power=True)
        b.connect("GND", (c, "2"), power=True)
    return b


# --- 5: a BGA fanned out to connectors (4 layers) --------------------------


def bga_fanout():
    b = Board("synth-bga-fanout", 60, 60, layers=4, seed=55)
    # Vias small enough to stand between the balls (0.2 mm drill, 0.6 mm
    # with the minimum restring).
    b.rules["msDrill"] = "0.2mm"
    u = b.add("U", "BGA100", 30, 30, 0, "BGA100")
    balls = b.pads(u)
    letters = "ABCDEFGHJK"
    # Ring 0 and the centre: power.
    for bl in balls:
        r, c = letters.index(bl[0]), int(bl[1:]) - 1
        if 3 <= r <= 6 and 3 <= c <= 6:
            b.connect("GND" if (r + c) % 2 else "+1V2", (u, bl), power=True)
    for i, (x, y, rot) in enumerate(((30, 6, 0), (54, 30, 90), (30, 54, 180), (6, 30, 270))):
        j = b.add("J", "FPC30", x, y, rot, "FPC")
        jp = [p for p in b.pads(j) if not p.startswith("M")]
        b.connect("GND", (j, jp[0]), (j, jp[-1]), (j, "M1"), (j, "M2"), power=True)
        # The balls nearest this connector's side, outer rings first.
        def key(bl, i=i):
            r, c = letters.index(bl[0]), int(bl[1:]) - 1
            d = (9 - r, c, r, 9 - c)[i]  # distance from the side
            along = (c, r, 9 - c, 9 - r)[i]
            return (d, along)
        side = sorted([bl for bl in balls if (u, bl) not in b.used], key=key)
        side = [bl for bl in side if key(bl)[0] <= 2][:18]
        side.sort(key=lambda bl: key(bl)[1])
        b.link([(u, bl) for bl in side], [(j, p) for p in jp[3:3 + len(side)]], scramble=0.2, prefix="F%d_" % i)
    for k, (x, y) in enumerate(((22, 22), (38, 22), (22, 38), (38, 38))):
        c = b.add("C", "C0402", x, y, 0, "100n")
        b.connect("+1V2", (c, "1"), power=True)
        b.connect("GND", (c, "2"), power=True)
    return b


# --- 6: two headers with permuted pinouts and level shifters ---------------


def crossover():
    b = Board("synth-crossover", 75, 50, seed=66)
    j1 = b.add("J", "HDR2X20", 37.5, 6, 0, "A40")
    j2 = b.add("J", "HDR2X20", 37.5, 44, 0, "B40")
    p1, p2 = b.pads(j1), b.pads(j2)
    shifters = [b.add("U", "SSOP20", 12 + i * 17, 25, 0, "LVL8") for i in range(4)]
    # Shifter pinout: VCCA 1, A1-A8 2-9, GND 10, OE 11, B8-B1 12-19, VCCB 20.
    for s in shifters:
        b.connect("+1V8", (s, "1"), power=True)
        b.connect("GND", (s, "10"), power=True)
        b.connect("+3V3", (s, "20"), power=True)
        b.connect("OE", (s, "11"))
        x, y = b.center(s)
        for dx, net in ((-5, "+1V8"), (5, "+3V3")):
            c = b.add("C", "C0402", x + dx, y + 4.5, 90, "100n")
            b.connect(net, (c, "1"), power=True)
            b.connect("GND", (c, "2"), power=True)
    b.connect("GND", (j1, p1[0]), (j2, p2[0]), (j1, p1[39]), (j2, p2[39]), power=True)
    b.connect("+1V8", (j1, p1[1]), power=True)
    b.connect("+3V3", (j2, p2[1]), power=True)
    b.connect("OE", (j1, p1[2]))
    a_side = [(s, str(k)) for s in shifters for k in range(2, 10)]
    b_side = [(s, str(k)) for s in shifters for k in range(19, 11, -1)]
    b.link([(j1, p) for p in p1[4:36]], a_side, scramble=0.35, prefix="LA")
    b.link(b_side, [(j2, p) for p in p2[4:36]], scramble=0.6, prefix="LB")
    # Straight-through lines with series resistors around the shifters.
    for i, (a, c) in enumerate(zip(p1[36:39], p2[36:39])):
        r = b.add("R", "R0402", 70, 18 + i * 3, 90, "33")
        b.connect("S%da" % i, (j1, a), (r, "1"))
        b.connect("S%db" % i, (r, "2"), (j2, c))
    for x, y in ((3.5, 3.5), (71.5, 3.5), (3.5, 46.5), (71.5, 46.5)):
        b.add("H", "MH3", x, y, 0, "MH")
    return b


# --- 7: a dense passive array --------------------------------------------


def passive_array():
    b = Board("synth-passive-array", 50, 40, seed=77)
    grid = {}
    nx, ny = 16, 12
    for r in range(ny):
        for c in range(nx):
            grid[r, c] = b.add("R", "R0402", 5 + c * 2.6, 5 + r * 2.6, 90 if (r + c) % 3 == 0 else 0, "1k")
    # Nets of 2 to 4 pins among near neighbours (within 3 cells), each pin
    # used once.
    pins = [(grid[r, c], p) for r in range(ny) for c in range(nx) for p in ("1", "2")]
    where = {}
    for r in range(ny):
        for c in range(nx):
            for p in ("1", "2"):
                where[grid[r, c], p] = (r, c)
    b.rng.shuffle(pins)
    free = set(pins)
    for p in pins:
        if p not in free:
            continue
        r, c = where[p]
        k = b.rng.choice((2, 2, 2, 3, 4))
        near = [q for q in free if q != p and abs(where[q][0] - r) <= 3 and abs(where[q][1] - c) <= 3
                and q[0] != p[0]]
        near.sort()
        b.rng.shuffle(near)
        group = [p] + near[:k - 1]
        if len(group) < 2:
            continue
        for q in group:
            free.discard(q)
        b.connect(b.nn(), *group)
    j = b.add("J", "HDR1X6", 25, 37, 0, "TEST")
    left = sorted(free)[:6]
    for i, q in enumerate(left):
        b.connect(b.nn(), q, (j, str(i + 1)))
    return b


# --- 8: a through-hole power and control board ------------------------------


def power_control():
    b = Board("synth-power-control", 100, 70, seed=88)
    t_in = b.add("J", "TERM2", 8, 62, 0, "24V")
    b.connect("VIN", (t_in, "1"), power=True)
    b.connect("GND", (t_in, "2"), power=True)
    regs = []
    for i, (x, out) in enumerate(((22, "+12V"), (38, "+5V"))):
        v = b.add("U", "TO220", x, 62, 0, "REG")
        b.connect("VIN" if i == 0 else "+12V", (v, "1"), power=True)
        b.connect("GND", (v, "2"), power=True)
        b.connect(out, (v, "3"), power=True)
        for dx, net in ((-5, "VIN" if i == 0 else "+12V"), (5, out)):
            c = b.add("C", "C1206", x + dx, 55, 90, "22u")
            b.connect(net, (c, "1"), power=True)
            b.connect("GND", (c, "2"), power=True)
        regs.append(v)
    mcu = b.add("U", "QFP64", 50, 32, 45, "MCU64")
    sides = quad_sides(b, mcu, 64)
    b.decouple(mcu, [s[4] for s in sides], [s[5] for s in sides], vnet="+5V", dist=2.6)
    free = lambda: [p for s in sides for p in s if (mcu, p) not in b.used]  # noqa: E731
    # Eight output channels: SOT23 switch, gate resistor, flyback diode
    # (SOT23), a 4-way terminal per pair.
    for ch in range(8):
        x = 12 + ch * 11
        y = 10
        q = b.add("Q", "SOT23", x, y + 8, 0, "NMOS")
        rg = b.add("R", "R0603", x - 3, y + 12, 90, "100")
        dd = b.add("D", "SOT23", x + 3, y + 12, 180, "DIODE")
        if ch % 2 == 0:
            term = b.add("J", "TERM4", x + 5.5, y - 4, 0, "OUT")
        b.connect("G%d" % ch, (q, "1"), (rg, "1"))
        b.connect("CH%d" % ch, (rg, "2"), (mcu, free()[b.rng.randrange(len(free()))]))
        b.connect("GND", (q, "2"), power=True)
        b.connect("OUT%d" % ch, (q, "3"), (dd, "1"), (term, str(1 + (ch % 2) * 2)), power=True)
        b.connect("+12V", (dd, "3"), (term, str(2 + (ch % 2) * 2)), power=True)
    # Inputs: a 2x10 header with RC filters.
    j = b.add("J", "HDR2X10", 85, 45, 90, "IN20")
    jp = b.pads(j)
    b.connect("GND", (j, jp[0]), (j, jp[1]), power=True)
    for i in range(12):
        r = b.add("R", "R0603", 74, 32 + i * 2.4, 0, "10k")
        c = b.add("C", "C0603", 69, 32 + i * 2.4, 0, "1n")
        b.connect("IN%d" % i, (j, jp[2 + i]), (r, "1"))
        b.connect("INF%d" % i, (r, "2"), (c, "1"), (mcu, free()[0]))
        b.connect("GND", (c, "2"), power=True)
    h = b.add("J", "HDR1X6", 25, 40, 90, "UART")
    b.connect("GND", (h, "1"), power=True)
    b.connect("+5V", (h, "2"), power=True)
    for i in range(4):
        b.connect("U%d" % i, (h, str(3 + i)), (mcu, free()[-1]))
    for x, y in ((4, 4), (96, 4), (4, 66), (96, 66)):
        b.add("H", "MH3", x, y, 0, "MH")
    return b


# --- 9: a large grid of small-outline logic (2 and 4 layers) --------------


def logic_grid(layers=2, cols=8, rows=5, name=None):
    w, h = cols * 17 + 24, rows * 16 + 20
    b = Board(name or "synth-logic-grid%s" % ("" if layers == 2 else "-4l"), w, h, layers=layers, seed=99)
    ics = []
    for r in range(rows):
        for c in range(cols):
            pkg = ("SO16", "SO14", "SO16", "SSOP20")[(r * cols + c) % 4]
            ref = b.add("U", pkg, 22 + c * 17, 20 + r * 16, 0, "LOGIC")
            ics.append(ref)
            n = len(b.pads(ref))
            b.connect("GND", (ref, str(n // 2)), power=True)
            b.connect("+3V3", (ref, str(n)), power=True)
            x, y = b.center(ref)
            cap = b.add("C", "C0603", x + 6.5, y, 90, "100n")
            b.connect("+3V3", (cap, "1"), power=True)
            b.connect("GND", (cap, "2"), power=True)
    free = lambda ref: [p for p in b.pads(ref) if (ref, p) not in b.used]  # noqa: E731
    # Two edge headers.
    j1 = b.add("J", "HDR2X20", w / 2, 4.5, 0, "A40")
    j2 = b.add("J", "HDR2X20", 6, h / 2 + 2, 90, "B40")
    for j in (j1, j2):
        jp = b.pads(j)
        b.connect("GND", (j, jp[0]), (j, jp[39]), power=True)
        b.connect("+3V3", (j, jp[1]), power=True)
    # Multi-drop groups: eight 8-line groups, each to 3 to 5 ICs and a
    # header.
    jfree = {j1: b.pads(j1)[2:39], j2: b.pads(j2)[2:39]}
    for g in range(max(8, cols * rows // 5)):
        members = b.rng.sample(ics, b.rng.randint(3, 5))
        hdr = j1 if g % 2 == 0 else j2
        for k in range(8):
            pins = []
            for m in members:
                fp = free(m)
                if fp:
                    pins.append((m, fp[b.rng.randrange(len(fp))]))
            if jfree[hdr]:
                pins.append((hdr, jfree[hdr].pop(0)))
            if len(pins) >= 2:
                b.connect("G%d_%d" % (g, k), *pins)
    # The rest: local nets between neighbouring ICs (2 or 3 pins).
    pos = {ref: b.center(ref) for ref in ics}
    for ref in ics:
        for p in free(ref):
            if (ref, p) in b.used:
                continue
            x, y = pos[ref]
            near = [o for o in ics if o != ref and abs(pos[o][0] - x) <= 34 and abs(pos[o][1] - y) <= 32 and free(o)]
            if not near:
                continue
            pins = [(ref, p)]
            for o in b.rng.sample(near, min(len(near), b.rng.choice((1, 1, 2)))):
                fo = free(o)
                pins.append((o, fo[b.rng.randrange(len(fo))]))
            b.connect(b.nn(), *pins)
    for x, y in ((4, 4), (w - 4, 4), (4, h - 4), (w - 4, h - 4)):
        b.add("H", "MH3", x, y, 0, "MH")
    return b


# --- 10: a single-sided through-hole board ---------------------------------


def single_sided():
    b = Board("synth-single-sided", 80, 55, seed=101)
    b.setup = "bottom"
    t = b.add("J", "TERM2", 8, 47, 0, "IN")
    v = b.add("U", "TO220", 24, 47, 0, "REG")
    b.connect("VIN", (t, "1"), (v, "1"), power=True)
    b.connect("GND", (t, "2"), (v, "2"), power=True)
    b.connect("+5V", (v, "3"), power=True)
    for x, net in ((16, "VIN"), (32, "+5V")):
        c = b.add("C", "RADIAL2", x, 40, 0, "10u")
        b.connect(net, (c, "1"), power=True)
        b.connect("GND", (c, "2"), power=True)
    rn = b.add("R", "SIP9", 50, 47, 0, "8x10k")
    b.connect("+5V", (rn, "1"), power=True)
    h = b.add("J", "HDR2X10", 70, 28, 90, "IO20")
    hp = b.pads(h)
    b.connect("GND", (h, hp[0]), power=True)
    b.connect("+5V", (h, hp[1]), power=True)
    # Eight channels: an axial resistor each, between the header, the
    # resistor network and the output headers.
    out = [b.add("J", "HDR1X6", 14 + i * 20, 6, 0, "OUT") for i in range(3)]
    outp = [(o, str(k)) for o in out for k in range(1, 7)]
    for i in range(8):
        r1 = b.add("R", "AXIAL10", 14 + (i % 4) * 13.5, 17 + (i // 4) * 8, 0, "1k")
        b.connect("IN%d" % i, (h, hp[2 + i]), (r1, "1"))
        b.connect("PU%d" % i, (r1, "2"), (rn, str(2 + i)), outp[i])
    b.connect("GND", *outp[8:12], power=True)
    for x, y in ((4, 4), (76, 4), (76, 51)):
        b.add("H", "MH3", x, y, 0, "MH")
    return b


BOARDS = {
    "synth-logic-grid": logic_grid,
    "synth-logic-grid-4l": lambda: logic_grid(4),
    # A large board: about 1000 connections.
    "synth-logic-grid-xl": lambda: logic_grid(2, 11, 7, "synth-logic-grid-xl"),
    "synth-single-sided": single_sided,
    "synth-mcu-periph": mcu_periph,
    "synth-led-matrix": led_matrix,
    "synth-sensor-hub": sensor_hub,
    "synth-qfp-memory": qfp_memory,
    "synth-qfp-memory-2l": lambda: qfp_memory(2),
    "synth-bga-fanout": bga_fanout,
    "synth-crossover": crossover,
    "synth-passive-array": passive_array,
    "synth-power-control": power_control,
}


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("-o", default=os.path.join(REPO, "testdata", "synth"))
    ap.add_argument("names", nargs="*")
    a = ap.parse_args()
    os.makedirs(a.o, exist_ok=True)
    for name, fn in BOARDS.items():
        if a.names and name not in a.names:
            continue
        b = fn()
        open(os.path.join(a.o, name + ".brd"), "w", encoding="utf-8", newline="\n").write(b.xml())
        print(b.stats())
    sys.exit(0)
