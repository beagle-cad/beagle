"""beagle-connectors: headers, terminals, switches, test points, holes."""
import lands
from libxml import BKEEP, KEEP, RESTRICT, SNAME, STOP, Lib, Pkg, Sym


# --- symbols ----------------------------------------------------------------

def sym_row(n):
    s = Sym("CONN-1X%02d" % n, "Connector, one row of %d" % n)
    top = (n - 1) // 2 * 2.54
    bot = top - (n - 1) * 2.54
    s.rect(-2.54, bot - 2.54, 2.54, top + 2.54, 0.4064)
    for i in range(n):
        y = top - i * 2.54
        s.line((-1.27, y), (0.635, y), width=0.6096)
        s.pin(str(i + 1), -7.62, y, length="middle", visible="pad")
    s.names(-2.54, top + 3.175, -2.54, bot - 5.08)
    return s


def sym_double(n):
    """Two rows: the odd pins left, the even ones right."""
    s = Sym("CONN-2X%02d" % n, "Connector, two rows of %d" % n)
    top = (n - 1) // 2 * 2.54
    bot = top - (n - 1) * 2.54
    s.rect(-5.08, bot - 2.54, 5.08, top + 2.54, 0.4064)
    for i in range(n):
        y = top - i * 2.54
        for d in (-1, 1):
            s.line((d * 3.81, y), (d * 1.905, y), width=0.6096)
        s.pin(str(2 * i + 1), -10.16, y, length="middle", visible="pad")
        s.pin(str(2 * i + 2), 10.16, y, 180, length="middle", visible="pad")
    s.names(-5.08, top + 3.175, -5.08, bot - 5.08)
    return s


def sym_dcjack():
    s = Sym("DC-JACK", "DC power jack with a switch contact")
    s.rect(-7.62, -5.08, 7.62, 5.08, 0.4064)
    for i, n in enumerate(("TIP", "SWITCH", "SLEEVE")):
        s.pin(n, 12.7, 2.54 - i * 2.54, 180, length="middle", visible="both")
    s.names(-7.62, 5.715, -7.62, -7.62)
    return s


def sym_jumper(n):
    s = Sym("JUMPER%d" % n, "Jumper, %d posts" % n)
    xs = (-2.54, 0) if n == 2 else (-2.54, 0, 2.54)
    for i, x in enumerate(xs):
        s.circle(x, 0.635, 0.635)
        s.pin(str(i + 1), x, -2.54, 90, visible="pad")
    s.rect(xs[0] - 1.27, -0.635, xs[-1] + 1.27, 1.905)
    s.names(xs[-1] + 1.905, 1.27, xs[-1] + 1.905, -1.27)
    return s


def sym_button():
    s = Sym("SW-PUSH", "Push button, normally open")
    s.circle(-2.032, 0, 0.508)
    s.circle(2.032, 0, 0.508)
    s.line((-2.54, 1.27), (2.54, 1.27))
    s.line((0, 1.27), (0, 2.54))
    s.line((-0.889, 2.54), (0.889, 2.54))
    s.pin("1", -5.08, 0, swap=1)
    s.pin("2", 5.08, 0, 180, swap=1)
    s.names(-3.81, 3.175, -3.81, -2.794)
    return s


def sym_spdt():
    s = Sym("SW-SPDT", "Changeover switch, 2 is the common contact")
    s.circle(-2.032, 0, 0.508)
    s.circle(2.032, 2.54, 0.508)
    s.circle(2.032, -2.54, 0.508)
    s.line((-1.6, 0.27), (1.905, 1.905))
    s.pin("2", -5.08, 0, visible="pad")
    s.pin("1", 5.08, 2.54, 180, visible="pad")
    s.pin("3", 5.08, -2.54, 180, visible="pad")
    s.names(-3.81, 3.81, -3.81, -5.715)
    return s


def sym_tp():
    s = Sym("TESTPOINT", "Test point")
    s.circle(0, 1.27, 1.27)
    s.pin("TP", 0, -2.54, 90)
    s.names(2.032, 1.905, 2.032, -0.635)
    return s


def sym_hole():
    s = Sym("HOLE", "Mounting hole, not connected")
    s.circle(0, 0, 1.905)
    s.circle(0, 0, 0.889)
    s.text(2.54, -0.889, ">NAME", 1.778, SNAME)
    return s


def sym_hole_pad():
    s = Sym("HOLE-PAD", "Mounting hole with a pad")
    s.circle(0, 1.905, 1.905)
    s.circle(0, 1.905, 0.889)
    s.pin("1", 0, -2.54, 90)
    s.text(2.54, 1.016, ">NAME", 1.778, SNAME)
    return s


def sym_fiducial():
    s = Sym("FIDUCIAL", "Fiducial mark")
    s.circle(0, 0, 0.4445, 0.889)
    s.circle(0, 0, 1.905)
    s.text(2.54, -0.889, ">NAME", 1.778, SNAME)
    return s


# --- packages ---------------------------------------------------------------

def header(n):
    p = lands.row("PINHDR-1X%02d" % n, "Pin header, 1 x %d, 2.54 mm pitch" % n, n, 2.54, 1, 1.7, 2.54)
    p.dot(-n * 1.27 - 0.45, 0)
    return p.labels()


def two_rows(name, desc, n):
    """The odd pads in the lower row, pad 1 at the left."""
    p = Pkg(name, desc)
    for i in range(n):
        x = (i - (n - 1) / 2) * 2.54
        p.pad(2 * i + 1, x, -1.27, 1, 1.7, square=i == 0)
        p.pad(2 * i + 2, x, 1.27, 1, 1.7)
    return p


def header2(n):
    p = two_rows("PINHDR-2X%02d" % n, "Pin header, 2 x %d, 2.54 mm pitch, numbered across the rows" % n, n)
    p.rect(-n * 1.27, -2.54, n * 1.27, 2.54)
    p.dot(-n * 1.27 - 0.45, -1.27)
    return p.labels()


def idc(n):
    p = two_rows("IDC-2X%02d" % n, "Box header for ribbon cable, 2 x %d, 2.54 mm pitch, "
                 "key slot on the side of pin 1" % n, n)
    x, y = n * 1.27 + 3.81, 4.45
    p.line((-2.25, -y + 1.1), (-2.25, -y), (-x, -y), (-x, y), (x, y), (x, -y), (2.25, -y), (2.25, -y + 1.1))
    p.dot(-n * 1.27 - 0.45, -1.27)
    return p.labels()


def terminal(n, pitch):
    p = Pkg("TERM-%dX%s" % (n, pitch), "Screw terminal, %d ways, %s mm pitch; the wires enter at the bottom edge" % (
        n, pitch))
    drill, dia, y1, y2, step = {5.08: (1.3, 2.6, -4.6, 4, -2.6), 3.5: (1.2, 2.2, -3.7, 3.4, -2.2)}[pitch]
    x = n * pitch / 2
    for i in range(n):
        p.pad(i + 1, (i - (n - 1) / 2) * pitch, 0, drill, dia, square=i == 0)
    p.rect(-x, y1, x, y2)
    p.line((-x, step), (x, step))
    return p.labels()


def dcjack():
    # The common jack: the centre pin's lead at the back, the sleeve's 6 mm
    # in front of it, the switch's 4.7 mm to the side, halfway. The leads
    # are flat, up to 3 mm wide; Eagle has no slots, so the holes are round.
    p = Pkg("DC-JACK-5.5", "DC power jack for a 5.5 mm plug, 14.5 x 9 mm, round 3 mm holes; "
            "the plug enters at the left edge")
    p.pad(1, 6, 0, 3, 4, square=True)
    p.pad(2, 0, 0, 3, 4)
    p.pad(3, 3, -4.7, 3, 4)
    p.line((6.8, 2.35), (6.8, 4.5), (-7.7, 4.5), (-7.7, -4.5), (0.65, -4.5))
    p.line((5.35, -4.5), (6.8, -4.5), (6.8, -2.35))
    p.line((-4.2, -4.5), (-4.2, 4.5))
    return p.labels()


def tact():
    p = Pkg("TACT-6X6", "Tactile switch, 6 x 6 mm, 4 leads; 1 and 2 are one contact, 3 and 4 the other")
    for n, x, y in ((1, -3.25, 2.25), (2, 3.25, 2.25), (3, -3.25, -2.25), (4, 3.25, -2.25)):
        p.pad(n, x, y, 1, 1.8)
    for d in (-1, 1):
        p.line((-2, d * 3.1), (2, d * 3.1))
        p.line((d * 3.1, -0.95), (d * 3.1, 0.95))
    p.circle(0, 0, 1.75)
    return p.labels()


def tp_th():
    p = Pkg("TP-TH1.0", "Test point, 1 mm hole")
    p.pad(1, 0, 0, 1, 1.8)
    p.circle(0, 0, 1.3)
    return p.labels()


def tp_smd():
    p = Pkg("TP-SMD1.5", "Test point, 1.5 mm round land without solder paste")
    p.smd(1, 0, 0, 1.5, 1.5, round_=100, cream="no")
    p.circle(0, 0, 1.15)
    return p.labels()


# Screw, hole, head (kept free of parts).
HOLES = (("M2", 2.2, 4.4), ("M3", 3.2, 6.4), ("M4", 4.3, 8.6))


def hole(m, drill, head, pad):
    p = Pkg("HOLE-%s%s" % (m, "-PAD" if pad else ""), "Mounting hole for %s, %s mm%s" % (
        m, drill, ", with a pad" if pad else ""))
    if pad:
        p.pad(1, 0, 0, drill, head)
    else:
        p.hole(0, 0, drill)
    r = head / 2 + 0.3
    p.circle(0, 0, r)
    p.circle(0, 0, r, None, KEEP)
    p.circle(0, 0, r, None, BKEEP)
    return p.labels(value=False)


def fiducial():
    p = Pkg("FIDUCIAL-1", "Fiducial mark, 1 mm, in a 2 mm opening of the solder mask")
    p.smd(1, 0, 0, 1, 1, round_=100, stop="no", cream="no")
    p.circle(0, 0, 0.5, 1, STOP)  # solid, 2 mm across
    p.circle(0, 0, 0.8, 0.4, RESTRICT)  # no other copper in the opening
    return p.labels(value=False)


# --- the library --------------------------------------------------------------

def straight(n):
    return [("G$1", str(i), str(i)) for i in range(1, n + 1)]


def library():
    lib = Lib("beagle-connectors", "Connectors, jumpers, switches, test points, mounting holes and fiducials.")
    rows = {n: sym_row(n) for n in list(range(1, 21)) + [40]}
    doubles = {n: sym_double(n) for n in range(2, 21)}
    headers = {n: header(n) for n in rows}
    for n in rows:
        lib.set("PINHDR-1X%02d" % n, "J", "Pin header, 1 x %d, 2.54 mm" % n).gate("G$1", rows[n]).device(
            "", headers[n], straight(n))
    for n in doubles:
        lib.set("PINHDR-2X%02d" % n, "J", "Pin header, 2 x %d, 2.54 mm" % n).gate("G$1", doubles[n]).device(
            "", header2(n), straight(2 * n))
    for n in (5, 7, 8, 10, 13, 17, 20):
        lib.set("IDC-2X%02d" % n, "J", "Box header for a %d-way ribbon cable" % (2 * n)).gate(
            "G$1", doubles[n]).device("", idc(n), straight(2 * n))
    for n in (2, 3):
        d = lib.set("TERM-%d" % n, "J", "Screw terminal, %d ways" % n).gate("G$1", rows[n])
        d.device("-5.08", terminal(n, 5.08), straight(n)).device("-3.5", terminal(n, 3.5), straight(n))
    # PJ-102A and the like: 1 centre pin, 2 sleeve, 3 a contact that rests on
    # the sleeve until a plug opens it.
    lib.set("DC-JACK", "J", "DC power jack, 5.5 mm. The switch contact touches the sleeve while no plug is in").gate(
        "G$1", sym_dcjack()).device("", dcjack(), [("G$1", "TIP", "1"), ("G$1", "SLEEVE", "2"), ("G$1", "SWITCH", "3")])

    for n in (2, 3):
        lib.set("JUMPER-%d" % n, "JP", "Jumper, %d posts of 2.54 mm" % n).gate("G$1", sym_jumper(n)).device(
            "", headers[n], straight(n))
    # The leads of one contact are joined inside the switch: any one will do.
    lib.set("SW-TACT", "SW", "Push button, tactile, normally open").gate("G$1", sym_button()).device(
        "-6X6", tact(), [("G$1", "1", "1 2"), ("G$1", "2", "3 4")], route="any")
    slide = lands.row("SLIDE-3", "Slide switch, 3 leads in line of 2.54 mm pitch; 2 is the common contact",
                      3, 2.54, 0.9, 1.7, 3.8, 8.6).labels()
    lib.set("SW-SLIDE", "SW", "Slide switch, one pole, changeover").gate("G$1", sym_spdt()).device(
        "", slide, straight(3))

    d = lib.set("TESTPOINT", "TP", "Test point", True).gate("G$1", sym_tp())
    d.device("-TH1.0", tp_th(), [("G$1", "TP", "1")]).device("-SMD1.5", tp_smd(), [("G$1", "TP", "1")])
    d = lib.set("HOLE", "H", "Mounting hole, not plated").gate("G$1", sym_hole())
    for h in HOLES:
        d.device("-" + h[0], hole(*h, False))
    d = lib.set("HOLE-PAD", "H", "Mounting hole with a plated pad").gate("G$1", sym_hole_pad())
    for h in HOLES:
        d.device("-" + h[0], hole(*h, True), [("G$1", "1", "1")])
    lib.set("FIDUCIAL", "FID", "Fiducial mark for assembly machines").gate("G$1", sym_fiducial()).device("", fiducial())
    return lib
