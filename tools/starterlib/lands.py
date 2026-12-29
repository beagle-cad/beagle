"""Land patterns that more than one library uses, in millimetres. Dual rows
and quads have pin 1 at the lower left and count counterclockwise."""
from libxml import Pkg


def two_smd(name, desc, pitch, dx, dy, body, pads=("1", "2"), mark=False):
    """Two lands. mark: a bar closes the silkscreen at the first pad (the
    cathode of a diode, the plus side of a capacitor)."""
    p = Pkg(name, desc)
    p.smd(pads[0], -pitch / 2, 0, dx, dy)
    p.smd(pads[1], pitch / 2, 0, dx, dy)
    p.body(*body)
    y = max(dy / 2 + 0.25, body[1] / 2 + 0.1)
    if mark:
        x = -(pitch / 2 + dx / 2 + 0.3)
        p.line((pitch / 2, -y), (x, -y), (x, y), (pitch / 2, y))
    else:
        p.line((-pitch / 2, -y), (pitch / 2, -y))
        p.line((-pitch / 2, y), (pitch / 2, y))
    return p.labels()


# Chip sizes: land pitch, land length and width, body.
CHIP = {
    "0402": (1.0, 0.6, 0.65, (1.0, 0.5)),
    "0603": (1.6, 0.85, 0.95, (1.6, 0.8)),
    "0805": (1.9, 1.0, 1.45, (2.0, 1.25)),
    "1206": (2.95, 1.15, 1.8, (3.2, 1.6)),
}
METRIC = {"0402": "1005", "0603": "1608", "0805": "2012", "1206": "3216"}


def chip(prefix, size, what, **kw):
    return two_smd(prefix + size, "%s, chip size %s (metric %s)" % (what, size, METRIC[size]), *CHIP[size], **kw)


def axial(name, desc, pitch, length, dia, drill=0.8, pad=1.6, pads=("1", "2"), mark=False):
    p = Pkg(name, desc)
    p.pad(pads[0], -pitch / 2, 0, drill, pad, square=mark)
    p.pad(pads[1], pitch / 2, 0, drill, pad)
    edge = pitch / 2 - pad / 2 - 0.3  # as far out as the silkscreen may go
    x, y = min(length / 2, edge), dia / 2
    p.rect(-x, -y, x, y)
    if edge > x + 0.1:
        p.line((-edge, 0), (-x, 0))
        p.line((x, 0), (edge, 0))
    if mark:
        p.line((-x + 0.6, -y), (-x + 0.6, y), width=0.3)
    p.body(length, dia)
    return p.labels()


def dip(n, wide=False):
    row = 15.24 if wide else 7.62
    p = Pkg("DIP%d%s" % (n, "W" if wide else ""), "Dual in-line, %d pins, rows %s mm apart" % (n, row))
    half = n // 2
    x0 = -(half - 1) * 2.54 / 2
    for i in range(half):
        p.pad(i + 1, x0 + i * 2.54, -row / 2, 0.8, 1.6, square=i == 0)
    for i in range(half):
        p.pad(half + i + 1, -x0 - i * 2.54, row / 2, 0.8, 1.6)
    x, y = half * 1.27, row / 2 - 1.25
    # The outline with a notch at the pin 1 end.
    p.line((-x, -0.8), (-x, -y), (x, -y), (x, y), (-x, y), (-x, 0.8))
    p.arc(-x, 0.8, -x, -0.8, -180)
    return p.labels()


def dual(name, desc, n, pitch, span, dx, dy, length, width):
    """Gull-wing leads in two rows; span is between the lands' centres."""
    p = Pkg(name, desc)
    half = n // 2
    x0 = -(half - 1) * pitch / 2
    for i in range(half):
        p.smd(i + 1, x0 + i * pitch, -span / 2, dx, dy)
    for i in range(half):
        p.smd(half + i + 1, -x0 - i * pitch, span / 2, dx, dy)
    p.body(length, width)
    x, y = length / 2, min(span / 2 - dy / 2 - 0.3, width / 2)
    p.line((-x, -0.5), (-x, -y), (x, -y), (x, y), (-x, y), (-x, 0.5))
    p.arc(-x, 0.5, -x, -0.5, -180)
    p.dot(x0 - dx / 2 - 0.5, -span / 2)
    return p.labels()


SOIC_LEN = {8: 4.9, 14: 8.65, 16: 9.9}
SOICW_LEN = {16: 10.3, 20: 12.8, 24: 15.4, 28: 17.9}
TSSOP_LEN = {14: 5.0, 16: 5.0, 20: 6.5, 24: 7.8, 28: 9.7}


def soic(n):
    return dual("SOIC%d" % n, "Small outline, %d leads, 1.27 mm pitch, 3.9 mm body" % n,
                n, 1.27, 5.4, 0.6, 1.6, SOIC_LEN[n], 3.9)


def soicw(n):
    return dual("SOIC%dW" % n, "Small outline, %d leads, 1.27 mm pitch, 7.5 mm body" % n,
                n, 1.27, 9.4, 0.6, 1.9, SOICW_LEN[n], 7.5)


def soic8_208():
    return dual("SOIC8-208", "Small outline, 8 leads, 1.27 mm pitch, 5.3 mm (208 mil) body",
                8, 1.27, 7.3, 0.6, 1.7, 5.25, 5.25)


def tssop(n):
    return dual("TSSOP%d" % n, "Thin shrink small outline, %d leads, 0.65 mm pitch, 4.4 mm body" % n,
                n, 0.65, 5.75, 0.4, 1.45, TSSOP_LEN[n], 4.4)


def tqfp(n, pitch, body):
    p = Pkg("TQFP%d" % n, "Thin quad flat, %d leads, %s mm pitch, %d mm body" % (n, pitch, body))
    span, dy = body + 1.4, 1.5
    dx = {0.8: 0.5, 0.5: 0.3}[pitch]
    side = n // 4
    x0 = -(side - 1) * pitch / 2
    k = 1
    for a in range(4):  # bottom, right, top, left
        for i in range(side):
            t = x0 + i * pitch
            x, y = [(t, -span / 2), (span / 2, t), (-t, span / 2), (-span / 2, -t)][a]
            p.smd(k, x, y, *((dx, dy) if a % 2 == 0 else (dy, dx)))
            k += 1
    p.body(body, body)
    b = span / 2 - dy / 2 - 0.3
    p.line((-b, -b + 1), (-b, b), (b, b), (b, -b), (-b + 1, -b), (-b, -b + 1))  # pin 1's corner is cut
    p.dot(x0 - dx / 2 - 0.5, -span / 2)
    return p.labels()


def sot23(n):
    """SOT-23 with 3, 5 or 6 leads."""
    p = Pkg("SOT23" if n == 3 else "SOT23-%d" % n, "Small outline transistor, %d leads, 0.95 mm pitch" % n)
    if n == 3:
        p.smd(1, -0.95, -1.1, 0.6, 1.1)
        p.smd(2, 0.95, -1.1, 0.6, 1.1)
        p.smd(3, 0, 1.1, 0.6, 1.1)
        p.body(2.9, 1.3)
        p.line((-0.55, 0.65), (-1.5, 0.65), (-1.5, -0.65))
        p.line((0.55, 0.65), (1.5, 0.65), (1.5, -0.65))
        p.line((-0.35, -0.65), (0.35, -0.65))
    else:
        for i in range(3):
            p.smd(i + 1, (i - 1) * 0.95, -1.3, 0.6, 1.1)
        for i, x in enumerate((0.95, 0, -0.95) if n == 6 else (0.95, -0.95)):
            p.smd(4 + i, x, 1.3, 0.6, 1.1)
        p.body(2.9, 1.6)
        p.line((-1.5, -0.8), (-1.5, 0.8))
        p.line((1.5, -0.8), (1.5, 0.8))
        if n == 5:
            p.line((-0.35, 0.8), (0.35, 0.8))
        p.dot(-1.75, -1.3)
    return p.labels()


def to220():
    p = Pkg("TO220", "Three-lead power package TO-220, upright, leads 2.54 mm apart; the tab is at the top edge")
    for i in range(3):
        p.pad(i + 1, (i - 1) * 2.54, 0, 1.2, 1.9, square=i == 0)
    p.rect(-5.1, -1.9, 5.1, 2.7)
    p.line((-5.1, 1.4), (5.1, 1.4))
    return p.labels()


def to92():
    p = Pkg("TO92", "Three-lead package TO-92, leads formed to 2.54 mm in line; the flat face is at the bottom edge")
    for i in range(3):
        p.pad(i + 1, (i - 1) * 2.54, 0, 0.8, 1.6, square=i == 0)
    p.arc_at(0, 0, 2.6, 35, 145)
    p.line((-2.1, -1.5), (2.1, -1.5))
    return p.labels()


def sot223():
    p = Pkg("SOT223", "Small outline power transistor SOT-223, 3 leads of 2.3 mm pitch and a tab (4)")
    for i in range(3):
        p.smd(i + 1, (i - 1) * 2.3, -3.15, 1.4, 2)
    p.smd(4, 0, 3.15, 3.8, 2)
    p.body(6.5, 3.5)
    p.rect(-3.25, -1.75, 3.25, 1.75)
    p.dot(-3.5, -3.15)
    return p.labels()


def to252():
    p = Pkg("TO252", "Power package TO-252 (DPAK), 2 leads (1, 3) and a tab, which is the middle lead (2)")
    p.smd(1, -2.28, -5.04, 1.3, 2.2)
    p.smd(3, 2.28, -5.04, 1.3, 2.2)
    p.smd(2, 0, 1.26, 5.8, 6.4)
    p.body(6.6, 6.1, 0, 0.15)
    p.line((-3.3, 3.2), (-3.3, -2.9), (3.3, -2.9), (3.3, 3.2))
    p.dot(-3.5, -5.04)
    return p.labels()


def row(name, desc, n, pitch, drill, dia, depth, width=None):
    """n leads in a line in a box, pad 1 square. Without labels yet."""
    p = Pkg(name, desc)
    for i in range(n):
        p.pad(i + 1, (i - (n - 1) / 2) * pitch, 0, drill, dia, square=i == 0)
    x = (width or n * pitch) / 2
    p.rect(-x, -depth / 2, x, depth / 2)
    return p
