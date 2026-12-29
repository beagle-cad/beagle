"""beagle-semiconductors: diodes, LEDs, transistors, regulators.

Diode packages name their pads A and C, so that the polarity doesn't hang
on a pin number; the cathode is left, its through-hole pad square."""
import math

import lands
from libxml import Lib, Pkg, Sym


# --- symbols ----------------------------------------------------------------

def sym_diode(name, desc, kind):
    s = Sym(name, desc)
    s.line((-1.27, -1.27), (1.27, 0), (-1.27, 1.27), (-1.27, -1.27))
    s.line((1.27, -1.27), (1.27, 1.27))
    s.line((-2.54, 0), (-1.27, 0), width=0.1524)
    s.line((1.27, 0), (2.54, 0), width=0.1524)
    top = 1.905
    if kind == "zener":
        s.line((1.27, 1.27), (1.905, 1.27))
        s.line((1.27, -1.27), (0.635, -1.27))
    elif kind == "schottky":
        s.line((1.27, 1.27), (1.905, 1.27), (1.905, 0.762))
        s.line((1.27, -1.27), (0.635, -1.27), (0.635, -0.762))
    elif kind == "led":
        for x in (-0.254, 1.016):
            s.line((x, 1.524), (x + 0.889, 2.6352), width=0.1524)
            s.arrow(x, 1.524, x + 1.27, 3.1115, 0.9)
        top = 3.81
    s.names(-3.81, top, -3.81, -3.683)
    s.pin("A", -5.08, 0)
    s.pin("C", 5.08, 0, 180)
    return s


def sym_bjt(name, desc, npn):
    s = Sym(name, desc)
    s.line((0, -2.032), (0, 2.032), width=0.508)
    k = 1 if npn else -1  # the emitter is at the bottom of an NPN, at the top of a PNP
    s.line((0, 0.889), (2.54, 2.54), width=0.1524)
    s.line((0, -0.889), (2.54, -2.54), width=0.1524)
    if npn:
        s.arrow(0, -0.889, 2.286, -2.3749, 1.2)
    else:
        s.arrow(2.54, 2.54, 0.4, 1.149, 1.2)
    s.pin("B", -2.54, 0)
    s.pin("C", 2.54, k * 5.08, 270 if npn else 90)
    s.pin("E", 2.54, -k * 5.08, 90 if npn else 270)
    s.names(5.08, 0.635, 5.08, -1.905)
    return s


def sym_mos(name, desc, n):
    s = Sym(name, desc)
    k = 1 if n else -1  # the source is at the bottom of an N, at the top of a P
    s.line((-2.54, 0), (-1.27, 0), width=0.1524)
    s.line((-1.27, -2.032), (-1.27, 2.032))
    for y in (-1.778, 0, 1.778):
        s.line((-0.508, y - 0.635), (-0.508, y + 0.635), width=0.4064)
    s.line((-0.508, k * 1.778), (2.54, k * 1.778), (2.54, k * 2.54), width=0.1524)
    s.line((-0.508, -k * 1.778), (2.54, -k * 1.778), (2.54, -k * 2.54), width=0.1524)
    s.line((-0.508, 0), (2.54, 0), (2.54, -k * 1.778), width=0.1524)
    # The body's arrow points to the channel of an N, away from a P's.
    if n:
        s.arrow(2.54, 0, -0.2, 0, 1.1)
    else:
        s.arrow(-0.508, 0, 1.778, 0, 1.1)
    s.circle(2.54, -k * 1.778, 0.127)
    s.pin("G", -5.08, 0)
    s.pin("D", 2.54, k * 5.08, 270 if n else 90)
    s.pin("S", 2.54, -k * 5.08, 90 if n else 270)
    s.names(5.08, 0.635, 5.08, -1.905)
    return s


def sym_reg(name, desc):
    s = Sym(name, desc)
    s.rect(-7.62, -5.08, 7.62, 2.54, 0.4064)
    s.names(-7.62, 3.175, 2.54, -7.62)
    s.pin("IN", -12.7, 0, length="middle", direction="pwr", visible="both")
    s.pin("OUT", 12.7, 0, 180, length="middle", visible="both")
    s.pin("GND", 0, -10.16, 90, length="middle", direction="pwr", visible="both")
    return s


def sym_ldo5():
    s = Sym("LDO-EN", "Voltage regulator with an enable input")
    s.rect(-10.16, -7.62, 10.16, 5.08, 0.4064)
    s.names(-10.16, 5.715, 2.54, -10.16)
    s.pin("IN", -15.24, 2.54, length="middle", direction="pwr", visible="both")
    s.pin("EN", -15.24, -2.54, length="middle", direction="in", visible="both")
    s.pin("OUT", 15.24, 2.54, 180, length="middle", visible="both")
    s.pin("NC/BP", 15.24, -2.54, 180, length="middle", visible="both")
    s.pin("GND", 0, -12.7, 90, length="middle", direction="pwr", visible="both")
    return s


# --- packages ---------------------------------------------------------------

CA = ("C", "A")


def do35():
    return lands.axial("DO35", "Axial glass diode DO-35, leads 7.62 mm apart; the band is the cathode",
                       7.62, 3.9, 1.9, pads=CA, mark=True)


def do41():
    return lands.axial("DO41", "Axial diode DO-41, leads 10.16 mm apart; the band is the cathode",
                       10.16, 5.2, 2.7, 1.1, 2.1, CA, True)


def sod123():
    return lands.two_smd("SOD123", "Small outline diode SOD-123, 2.7 x 1.6 mm; the bar is the cathode",
                         3.3, 1, 1.2, (2.7, 1.6), CA, True)


def sod323():
    return lands.two_smd("SOD323", "Small outline diode SOD-323, 1.7 x 1.25 mm; the bar is the cathode",
                         2.2, 0.7, 0.6, (1.7, 1.25), CA, True)


def sma():
    return lands.two_smd("SMA", "Molded diode SMA (DO-214AC), 4.3 x 2.6 mm; the bar is the cathode",
                         4, 2.5, 1.8, (4.3, 2.6), CA, True)


def led3():
    p = Pkg("LED-3MM", "Round 3 mm LED, leads 2.54 mm apart; the bar is the cathode side")
    p.pad("C", -1.27, 0, 0.9, 1.6, square=True)
    p.pad("A", 1.27, 0, 0.9, 1.6)
    p.arc_at(0, 0, 2.1, 50, 130)
    p.arc_at(0, 0, 2.1, 230, 310)
    p.line((-2.45, -0.8), (-2.45, 0.8))
    return p.labels()


def led5():
    p = Pkg("LED-5MM", "Round 5 mm LED, leads 2.54 mm apart; the flat is the cathode side")
    p.pad("C", -1.27, 0, 0.9, 1.7, square=True)
    p.pad("A", 1.27, 0, 0.9, 1.7)
    r, flat = 2.95, 2.5
    a = math.degrees(math.acos(flat / r))
    p.arc_at(0, 0, r, a - 180, 180 - a)
    y = math.sqrt(r * r - flat * flat)
    p.line((-flat, -y), (-flat, y))
    p.grow(0, -r, 0, r)
    return p.labels()


# --- the library --------------------------------------------------------------

def by_name(**kw):
    return [("G$1", k, v) for k, v in kw.items()]


def by_order(order):
    """The pins on leads 1, 2, 3..."""
    return [("G$1", n, str(i + 1)) for i, n in enumerate(order)]


def library():
    lib = Lib("beagle-semiconductors", "Discrete semiconductors: diodes, LEDs, transistors and "
              "voltage regulators. Compare the lead order with the data sheet of the part you use.")
    sot23, to92, to220 = lands.sot23(3), lands.to92(), lands.to220()

    # Diodes.
    ac = by_name(A="A", C="C")
    packages = [("-DO35", do35()), ("-DO41", do41()), ("-SOD123", sod123()), ("-SOD323", sod323()), ("-SMA", sma())]
    for name, desc, kind in (("D", "Diode", "plain"), ("ZENER", "Zener diode", "zener"),
                             ("SCHOTTKY", "Schottky diode", "schottky")):
        d = lib.set(name, "D", desc, True).gate("G$1", sym_diode(name, desc, kind))
        for n, p in packages:
            d.device(n, p, ac)
    d = lib.set("LED", "LED", "Light-emitting diode", True)
    d.gate("G$1", sym_diode("LED", "Light-emitting diode", "led"))
    d.device("-3MM", led3(), ac).device("-5MM", led5(), ac)
    for c in ("0603", "0805", "1206"):
        d.device("-" + c, lands.chip("LED", c, "LED, the bar is the cathode side", pads=CA, mark=True), ac)

    # Bipolar transistors. TO-92 leads are counted left to right with the
    # flat face towards you; on SOT-23, 3 is the lead alone on its side.
    for name, npn, ebc, cbe in (("NPN", True, "2N3904", "BC547"), ("PNP", False, "2N3906", "BC557")):
        d = lib.set(name, "Q", "%s transistor. TO-92 lead order E-B-C (as %s) or C-B-E (as %s)" % (name, ebc, cbe), True)
        d.gate("G$1", sym_bjt(name, name + " transistor", npn))
        d.device("-TO92-EBC", to92, by_order("EBC"))  # 2N3904, 2N3906
        d.device("-TO92-CBE", to92, by_order("CBE"))  # BC547, BC557
        d.device("-SOT23", sot23, by_order("BEC"))  # MMBT3904, MMBT3906, BC847, BC857

    # MOSFETs.
    to252 = lands.to252()
    for name, n in (("NMOS", True), ("PMOS", False)):
        desc = "%s-channel enhancement MOSFET" % name[0]
        d = lib.set(name, "Q", desc, True).gate("G$1", sym_mos(name, desc, n))
        d.device("-SOT23", sot23, by_order("GSD"))  # 2N7002, BSS138, BSS84
        d.device("-TO220", to220, by_order("GDS"))  # IRFZ44N, IRF9540N
        d.device("-TO252", to252, by_order("GDS"))  # IRLR024N, IRFR9024N: the tab is the drain

    # Regulators. The letters of a device's name are its leads from 1:
    # I input, G ground (or adjust), O output.
    d = lib.set("VREG", "U", "Positive three-terminal regulator. The letters give the leads in order: "
                "I input, G ground or adjust, O output", True)
    d.gate("G$1", sym_reg("VREG", "Voltage regulator"))
    d.device("-TO220-IGO", to220, by_order(("IN", "GND", "OUT")))  # 7805
    d.device("-TO220-GOI", to220, by_order(("GND", "OUT", "IN")))  # LM1117T, LM317T (adjust)
    d.device("-SOT223-GOI", lands.sot223(), by_name(GND="1", OUT="2 4", IN="3"))  # LM1117: the tab is the output
    d.device("-TO92-OGI", to92, by_order(("OUT", "GND", "IN")))  # 78L05, LP2950
    d = lib.set("VREG-NEG", "U", "Negative three-terminal regulator. The letters give the leads in order: "
                "G ground, I input, O output", True)
    d.gate("G$1", sym_reg("VREG-NEG", "Negative voltage regulator"))
    d.device("-TO220-GIO", to220, by_order(("GND", "IN", "OUT")))  # 7905
    d.device("-TO92-GIO", to92, by_order(("GND", "IN", "OUT")))  # 79L05
    d = lib.set("LDO-EN", "U", "Low-dropout regulator with enable, five leads; lead 4 is a bypass or unused", True)
    d.gate("G$1", sym_ldo5())
    d.device("-SOT23-5", lands.sot23(5), by_order(("IN", "GND", "EN", "NC/BP", "OUT")))  # LP2985, MIC5205, AP2112K
    return lib
