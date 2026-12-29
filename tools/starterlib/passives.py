"""beagle-passives: resistors, capacitors, inductors, crystals, fuses."""
import lands
from libxml import Lib, Pkg, Sym

CHIPS = ("0402", "0603", "0805", "1206")


# --- symbols ----------------------------------------------------------------

def two_pins(s, a="1", b="2", swap=1):
    s.pin(a, -5.08, 0, swap=swap)
    s.pin(b, 5.08, 0, 180, swap=swap)
    return s


def sym_r():
    s = Sym("R", "Resistor")
    s.rect(-2.54, -0.889, 2.54, 0.889)
    s.names(-3.81, 1.524, -3.81, -3.302)
    return two_pins(s)


def sym_rn(n):
    """Bussed network: n leads, lead 1 common to the n-1 resistors."""
    s = Sym("RN%d" % (n - 1), "%d resistors with a common lead" % (n - 1))
    top = (n - 2) // 2 * 2.54
    bot = top - (n - 2) * 2.54
    for i in range(n - 1):
        y = top - i * 2.54
        s.rect(-5.08, y - 0.635, 0, y + 0.635)
        s.line((0, y), (2.54, y), width=0.1524)
        s.pin(str(i + 2), -7.62, y, visible="pad", swap=1)
    s.line((2.54, top), (2.54, bot))
    s.pin("1", 5.08, top, 180, visible="pad")
    s.names(-5.08, top + 1.905, -5.08, bot - 3.81)
    return s


def sym_pot():
    s = Sym("POT", "Potentiometer, 2 is the wiper")
    s.rect(-2.54, -0.889, 2.54, 0.889)
    s.line((0, 2.54), (0, 1.8), width=0.1524)
    s.arrow(0, 2.54, 0, 0.965)
    s.pin("1", -5.08, 0, visible="pad")
    s.pin("3", 5.08, 0, 180, visible="pad")
    s.pin("2", 0, 5.08, 270, visible="pad")
    s.names(1.27, 2.54, -3.81, -3.302)
    return s


def sym_c():
    s = Sym("C", "Capacitor")
    for x in (-0.635, 0.635):
        s.line((x, -1.905), (x, 1.905), width=0.4064)
        s.line((x, 0), (4 * x, 0), width=0.1524)
    s.names(-3.81, 2.54, -3.81, -4.318)
    return two_pins(s)


def sym_cpol():
    s = Sym("CPOL", "Polarized capacitor")
    s.rect(-0.889, -1.905, -0.381, 1.905)
    s.line((0.635, -1.905), (0.635, 1.905), width=0.6096)
    s.line((-2.54, 0), (-0.889, 0), width=0.1524)
    s.line((0.635, 0), (2.54, 0), width=0.1524)
    s.line((-2.286, 1.27), (-1.27, 1.27), width=0.1524)
    s.line((-1.778, 0.762), (-1.778, 1.778), width=0.1524)
    s.names(-3.81, 2.54, -3.81, -4.318)
    return two_pins(s, "+", "-", None)


def sym_l():
    s = Sym("L", "Inductor")
    for i in range(4):
        s.arc(-2.54 + i * 1.27, 0, -1.27 + i * 1.27, 0, -180)
    s.names(-3.81, 1.524, -3.81, -2.794)
    return two_pins(s)


def sym_fb():
    s = Sym("FB", "Ferrite bead")
    s.line((-2.54, 0), (2.54, 0), width=0.1524)
    s.line((-1.778, -0.635), (0.762, 1.397), (1.778, 0.635), (-0.762, -1.397), (-1.778, -0.635))
    s.names(-3.81, 2.032, -3.81, -3.81)
    return two_pins(s)


def crystal_shape(s):
    for d in (-1, 1):
        s.line((d * 2.54, 0), (d * 1.27, 0), width=0.1524)
        s.line((d * 1.27, -1.524), (d * 1.27, 1.524))
    s.rect(-0.635, -1.524, 0.635, 1.524)


def sym_crystal():
    s = Sym("CRYSTAL", "Crystal")
    crystal_shape(s)
    s.names(-3.81, 2.159, -3.81, -3.937)
    return two_pins(s)


def sym_crystal_case():
    s = Sym("CRYSTAL-CASE", "Crystal with a case connection")
    crystal_shape(s)
    for d in (-1, 1):
        s.line((-1.905, d * 1.778), (-1.905, d * 2.54), (1.905, d * 2.54), (1.905, d * 1.778))
    s.pin("1", -5.08, 0, visible="pad", swap=1)
    s.pin("3", 5.08, 0, 180, visible="pad", swap=1)
    s.pin("CASE", 0, -5.08, 90)
    s.names(-3.81, 3.175, 1.27, -5.08)
    return s


def sym_fuse():
    s = Sym("FUSE", "Fuse")
    s.rect(-2.54, -0.889, 2.54, 0.889)
    s.line((-2.54, 0), (2.54, 0), width=0.1524)
    s.names(-3.81, 1.524, -3.81, -3.302)
    return two_pins(s)


# --- packages ---------------------------------------------------------------

def r_vertical():
    p = Pkg("R-VERT-2.54", "Axial resistor standing upright, leads 2.54 mm apart")
    p.pad(1, -1.27, 0, 0.8, 1.6)
    p.pad(2, 1.27, 0, 0.8, 1.6)
    p.circle(-1.27, 0, 1.25)
    return p.labels()


def sip(n):
    p = lands.row("SIP%d" % n, "Single in-line, %d leads, 2.54 mm pitch" % n, n, 2.54, 0.8, 1.6, 2.6)
    x = -n * 1.27 + 2.54  # a line after lead 1
    p.line((x, -1.3), (x, 1.3))
    return p.labels()


def disc(pitch, w):
    p = Pkg("C-RADIAL-%s" % pitch, "Radial capacitor, leads %s mm apart" % pitch)
    p.pad(1, -pitch / 2, 0, 0.8, 1.6)
    p.pad(2, pitch / 2, 0, 0.8, 1.6)
    p.rect(-w / 2, -1.3, w / 2, 1.3)
    return p.labels()


def can(dia, pitch, pad):
    """A radial electrolytic, the plus lead left and square."""
    p = Pkg("CP-D%s" % dia, "Radial electrolytic, %s mm diameter, leads %s mm apart" % (dia, pitch))
    p.pad("+", -pitch / 2, 0, 0.8, pad, square=True)
    p.pad("-", pitch / 2, 0, 0.8, pad)
    r = dia / 2 + 0.15
    p.circle(0, 0, r)
    p.plus(-r - 0.9, 0)
    return p.labels()


def radial_l():
    p = Pkg("L-RADIAL-5.08", "Radial inductor, 8 mm diameter, leads 5.08 mm apart")
    p.pad(1, -2.54, 0, 0.9, 1.7)
    p.pad(2, 2.54, 0, 0.9, 1.7)
    p.circle(0, 0, 4.15)
    return p.labels()


def hc49():
    p = Pkg("HC49", "HC-49 crystal, upright, leads 4.88 mm apart")
    p.pad(1, -2.44, 0, 0.8, 1.6)
    p.pad(2, 2.44, 0, 0.8, 1.6)
    x, y = 3.2, 2.4
    p.line((-x, -y), (x, -y))
    p.line((-x, y), (x, y))
    p.arc(x, -y, x, y, 180)
    p.arc(-x, y, -x, -y, 180)
    return p.labels()


def hc49_smd():
    p = Pkg("HC49-SMD", "HC-49/S crystal on a surface-mount base, 11.4 x 4.7 mm")
    p.smd(1, -4.25, 0, 4.5, 2)
    p.smd(2, 4.25, 0, 4.5, 2)
    p.body(11.4, 4.7)
    for d in (-1, 1):
        p.line((-5.75, d * 1.4), (-5.75, d * 2.45), (5.75, d * 2.45), (5.75, d * 1.4))
    return p.labels()


def xtal3225():
    p = Pkg("XTAL-3225", "Crystal in a 3.2 x 2.5 mm case, 4 lands; 2 and 4 are the case")
    for n, x, y in ((1, -1.1, -0.85), (2, 1.1, -0.85), (3, 1.1, 0.85), (4, -1.1, 0.85)):
        p.smd(n, x, y, 1.4, 1.2)
    p.body(3.2, 2.5)
    p.line((-2.1, 1.45), (-2.1, -1.75), (1.8, -1.75))  # the corner is lead 1's
    return p.labels()


def fuse5x20():
    p = Pkg("FUSE-5X20", "Open holder for a 5 x 20 mm fuse, leads 22.5 mm apart")
    p.pad(1, -11.25, 0, 1.3, 2.6)
    p.pad(2, 11.25, 0, 1.3, 2.6)
    p.rect(-14, -4.8, 14, 4.8)
    p.rect(-9.4, -2.6, 9.4, 2.6)
    return p.labels()


def trimmer():
    return lands.row("TRIM-INLINE", "Multi-turn trimmer, 9.5 x 4.8 mm, 3 leads in line of 2.54 mm pitch; "
                     "2 is the wiper", 3, 2.54, 0.8, 1.6, 4.8, 9.5).labels()


# --- the library --------------------------------------------------------------

def two(a="1", b="2"):
    """Two pins on the pads of the same names."""
    return [("G$1", a, a), ("G$1", b, b)]


def library():
    lib = Lib("beagle-passives", "Passive parts: resistors, capacitors, inductors, crystals and fuses.")
    ax10 = lands.axial("AXIAL-10.16", "Axial part, leads 10.16 mm apart, body to 6.5 x 2.5 mm", 10.16, 6.5, 2.5)
    lchips = {c: lands.chip("L", c, "Inductor or ferrite bead") for c in CHIPS}

    d = lib.set("R", "R", "Resistor", True).gate("G$1", sym_r())
    for c in CHIPS:
        d.device("-" + c, lands.chip("R", c, "Resistor"), two())
    d.device("-AX7.62", lands.axial("AXIAL-7.62", "Axial part, leads 7.62 mm apart, body to 6.3 x 2.5 mm",
                                    7.62, 6.3, 2.5), two())
    d.device("-AX10.16", ax10, two())
    d.device("-V2.54", r_vertical(), two())

    for n in range(5, 11):
        d = lib.set("RN%d" % (n - 1), "RN", "Resistor network, %d resistors, lead 1 common, "
                    "single in-line" % (n - 1), True)
        d.gate("G$1", sym_rn(n)).device("-SIP%d" % n, sip(n), [("G$1", str(i), str(i)) for i in range(1, n + 1)])

    d = lib.set("POT", "R", "Potentiometer or trimmer, 2 is the wiper", True).gate("G$1", sym_pot())
    d.device("-INLINE", trimmer(), [("G$1", p, p) for p in "123"])

    d = lib.set("C", "C", "Capacitor", True).gate("G$1", sym_c())
    for c in CHIPS:
        d.device("-" + c, lands.chip("C", c, "Capacitor"), two())
    d.device("-R2.54", disc(2.54, 5), two())
    d.device("-R5.08", disc(5.08, 7.6), two())

    d = lib.set("CPOL", "C", "Polarized capacitor: radial electrolytic (D and the diameter in mm) "
                "or tantalum (case A, B)", True).gate("G$1", sym_cpol())
    for dia, pitch, pad in ((5, 2, 1.4), (6.3, 2.5, 1.6), (8, 3.5, 1.6), (10, 5, 1.8)):
        d.device("-D%s" % dia, can(dia, pitch, pad), two("+", "-"))
    for case, metric, dims in (("A", "3216-18", (2.8, 2, 1.4, (3.2, 1.6))),
                               ("B", "3528-21", (3, 2, 2.4, (3.5, 2.8)))):
        d.device("-" + case, lands.two_smd(
            "CP-" + case, "Molded tantalum, case %s (metric %s); the bar is the plus side" % (case, metric),
            *dims, pads=("+", "-"), mark=True), two("+", "-"))

    d = lib.set("L", "L", "Inductor", True).gate("G$1", sym_l())
    for c in CHIPS[1:]:
        d.device("-" + c, lchips[c], two())
    d.device("-R5.08", radial_l(), two())
    d.device("-AX10.16", ax10, two())

    d = lib.set("FERRITE", "FB", "Ferrite bead", True).gate("G$1", sym_fb())
    for c in CHIPS:
        d.device("-" + c, lchips[c], two())

    d = lib.set("CRYSTAL", "Y", "Crystal, two leads", True).gate("G$1", sym_crystal())
    d.device("-HC49", hc49(), two()).device("-HC49-SMD", hc49_smd(), two())
    # The usual four-land crystal: 1 and 3 the crystal, 2 and 4 the case.
    d = lib.set("CRYSTAL-4PAD", "Y", "Crystal, four lands, two of them the case", True)
    d.gate("G$1", sym_crystal_case())
    d.device("-3225", xtal3225(), [("G$1", "1", "1"), ("G$1", "3", "3"), ("G$1", "CASE", "2 4")])

    d = lib.set("FUSE", "F", "Fuse", True).gate("G$1", sym_fuse())
    d.device("-5X20", fuse5x20(), two()).device("-1206", lands.chip("F", "1206", "Fuse"), two())
    return lib
