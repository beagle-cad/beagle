"""beagle-ic: any IC in the common packages, 74-series logic, op-amps, the
555, serial memories.

A pinout is a table in pad order from pad 1, of "pin" or "gate.pin"
entries; its comment names the standard parts that have it. A "!" in a pin
name starts and ends an overbar.
"""
import math

import lands
from libxml import SNAME, SVALUE, Lib, Sym


# --- symbols ----------------------------------------------------------------

def plain(n):
    """Any IC: numbered pins down the left side and up the right."""
    s = Sym("IC%d" % n, "Any integrated circuit of %d pins" % n)
    left = (n + 1) // 2
    top = (left - 1) // 2 * 2.54
    bot = top - (left - 1) * 2.54
    s.rect(-7.62, bot - 2.54, 7.62, top + 2.54, 0.4064)
    for i in range(left):
        s.pin(str(i + 1), -12.7, top - i * 2.54, length="middle", visible="pad")
    for i in range(n - left):
        # A SOT-23-5 has leads 4 and 5 at the ends of their side.
        y = bot + i * 2.54 * (2 if n == 5 else 1)
        s.pin(str(left + i + 1), 12.7, y, 180, length="middle", visible="pad")
    s.names(-7.62, top + 3.175, -7.62, bot - 5.08)
    return s


def plain_quad(n):
    """Any quad IC: pin 1 at the top of the left side, counterclockwise."""
    s = Sym("IC%d" % n, "Any integrated circuit of %d pins on four sides" % n)
    side = n // 4
    a = (side - 1) // 2 * 2.54  # a side's pins are between b and a
    b = a - (side - 1) * 2.54
    lo, hi = b - 5.08, a + 5.08
    s.rect(lo, lo, hi, hi, 0.4064)
    for k, rot in enumerate((0, 90, 180, 270)):  # left, bottom, right, top
        for i in range(side):
            t = i * 2.54
            x, y = [(lo - 5.08, a - t), (b + t, lo - 5.08), (hi + 5.08, b + t), (a - t, hi + 5.08)][k]
            s.pin(str(k * side + i + 1), x, y, rot, length="middle", visible="pad")
    s.text(lo + 2.54, 0.635, ">NAME", 1.778, SNAME)
    s.text(lo + 2.54, -2.54, ">VALUE", 1.778, SVALUE)
    return s


def box(name, desc, left, right):
    """A box. left and right are lists of "pin:direction", None a gap; the
    direction may be followed by "/clk"."""
    s = Sym(name, desc)
    wide = [max(len(p.split(":")[0].replace("!", "")) for p in side if p) for side in (left, right)]
    half = max(3, math.ceil((1.35 * sum(wide) + 7.5) / 2 / 2.54)) * 2.54
    n = max(len(left), len(right))
    top = (n - 1) // 2 * 2.54
    bot = top - (n - 1) * 2.54
    s.rect(-half, bot - 2.54, half, top + 2.54, 0.4064)
    for side, x, rot in ((left, -half - 5.08, 0), (right, half + 5.08, 180)):
        for i, p in enumerate(side):
            if p:
                pin, d = p.split(":")
                d, _, function = d.partition("/")
                s.pin(pin, x, top - i * 2.54, rot, length="middle", direction=d, visible="both",
                      function=function or None)
    s.names(-half, top + 3.175, -half, bot - 5.08)
    return s


def power(name, plus, minus, desc):
    s = Sym(name, desc)
    s.text(1.27, -0.889, ">NAME", 1.778, SNAME)
    s.pin(plus, 0, 10.16, 270, length="middle", direction="pwr", visible="both")
    s.pin(minus, 0, -10.16, 90, length="middle", direction="pwr", visible="both")
    return s


def gate(name, desc, shape, invert, inputs=2):
    """A logic gate of the distinctive shape, inputs left, output right."""
    s = Sym(name, desc)
    w = 0.4064
    if shape == "and":
        s.line((0, 5.08), (-5.08, 5.08), (-5.08, -5.08), (0, -5.08), width=w)
        s.arc(0, -5.08, 0, 5.08, 180, w)
    elif shape in ("or", "xor"):
        s.line((-5.08, 5.08), (-1.27, 5.08), width=w)
        s.line((-5.08, -5.08), (-1.27, -5.08), width=w)
        s.arc(-1.27, 5.08, 5.08, 0, -77.32, w)
        s.arc(5.08, 0, -1.27, -5.08, -77.32, w)
        s.arc(-5.08, -5.08, -5.08, 5.08, 60, w)
        if shape == "xor":
            s.arc(-6.35, -5.08, -6.35, 5.08, 60, w)
        else:
            for y in (-2.54, 2.54):  # the input leads end at the curve
                s.line((-5.08, y), (-4.04, y), width=0.1524)
    else:
        s.line((-5.08, 5.08), (5.08, 0), (-5.08, -5.08), (-5.08, 5.08), width=w)
        if shape == "schmitt":
            s.line((-4.064, -1.016), (-2.032, -1.016), (-2.032, 1.016), (-0.762, 1.016), width=0.1524)
            s.line((-3.048, -1.016), (-3.048, 1.016), (-2.032, 1.016), width=0.1524)
    if inputs == 2:
        s.pin("A", -10.16, 2.54, length="middle", direction="in", visible="pad", swap=1)
        s.pin("B", -10.16, -2.54, length="middle", direction="in", visible="pad", swap=1)
        s.names(-5.08, 5.715, -5.08, -7.62)
    else:
        s.pin("A", -10.16, 0, length="middle", direction="in", visible="pad")
        s.names(0, 3.81, 0, -5.715)
    s.pin("Y", 10.16, 0, 180, length="middle", direction="out", visible="pad", function="dot" if invert else None)
    return s


def opamp(name, desc, out="out"):
    s = Sym(name, desc)
    s.line((-5.08, 5.08), (5.08, 0), (-5.08, -5.08), (-5.08, 5.08), width=0.4064)
    for y in (2.54, -2.54):
        s.line((-4.445, y), (-3.175, y), width=0.1524)
    s.line((-3.81, 1.905), (-3.81, 3.175), width=0.1524)
    s.pin("+IN", -7.62, 2.54, direction="in", visible="pad")
    s.pin("-IN", -7.62, -2.54, direction="in", visible="pad")
    s.pin("OUT", 7.62, 0, 180, direction=out, visible="pad")
    s.names(1.27, 3.81, 1.27, -5.715)
    return s


# --- 74-series logic ----------------------------------------------------------

LS, HC, HCT = "LS", "HC", "HCT"

# 74x00, 74x08, 74x32, 74x86: quad two-input gates.
QUAD = "A.A A.B A.Y B.A B.B B.Y P.GND C.Y C.A C.B D.Y D.A D.B P.VCC".split()
# 74x02: a gate's output comes before its inputs.
QUAD_NOR = "A.Y A.A A.B B.Y B.A B.B P.GND C.A C.B C.Y D.A D.B D.Y P.VCC".split()
# 74x04, 74x14: hex inverters.
HEX = "A.A A.Y B.A B.Y C.A C.Y P.GND D.Y D.A E.Y E.A F.Y F.A P.VCC".split()
# 74x74: dual D flip-flop.
DFF = "A.!CLR A.D A.CLK A.!PRE A.Q A.!Q P.GND B.!Q B.Q B.!PRE B.CLK B.D B.!CLR P.VCC".split()
# 74x138: 3 to 8 line decoder.
DEC138 = "A B C !G2A !G2B G1 !Y7 GND !Y6 !Y5 !Y4 !Y3 !Y2 !Y1 !Y0 VCC".split()
# 74x139: dual 2 to 4 line decoder.
DEC139 = ("A.!G A.A A.B A.!Y0 A.!Y1 A.!Y2 A.!Y3 P.GND "
          "B.!Y3 B.!Y2 B.!Y1 B.!Y0 B.B B.A B.!G P.VCC").split()
# 74x244: octal buffer, two halves.
BUF244 = "!1G 1A1 2Y4 1A2 2Y3 1A3 2Y2 1A4 2Y1 GND 2A1 1Y4 2A2 1Y3 2A3 1Y2 2A4 1Y1 !2G VCC".split()
# 74x245: octal transceiver.
BUF245 = "DIR A1 A2 A3 A4 A5 A6 A7 A8 GND B8 B7 B6 B5 B4 B3 B2 B1 !OE VCC".split()
# 74x273: octal D flip-flop with clear.
REG273 = "!CLR 1Q 1D 2D 2Q 3Q 3D 4D 4Q GND CLK 5Q 5D 6D 6Q 7Q 7D 8D 8Q VCC".split()
# 74x373: octal latch; 74x374: octal D flip-flop. Data as the 273.
LAT373 = "!OE 1Q 1D 2D 2Q 3Q 3D 4D 4Q GND LE 5Q 5D 6D 6Q 7Q 7D 8D 8Q VCC".split()
REG374 = "!OE 1Q 1D 2D 2Q 3Q 3D 4D 4Q GND CLK 5Q 5D 6D 6Q 7Q 7D 8D 8Q VCC".split()
# 74x573: octal latch; 74x574: octal D flip-flop. Inputs left, outputs right.
LAT573 = "!OE 1D 2D 3D 4D 5D 6D 7D 8D GND LE 8Q 7Q 6Q 5Q 4Q 3Q 2Q 1Q VCC".split()
REG574 = "!OE 1D 2D 3D 4D 5D 6D 7D 8D GND CLK 8Q 7Q 6Q 5Q 4Q 3Q 2Q 1Q VCC".split()
# 74x595: shift register with output register. QHS is the serial output (QH').
SR595 = "QB QC QD QE QF QG QH GND QHS !SRCLR SRCLK RCLK !OE SER QA VCC".split()
# 74x165: parallel in, serial out. SH/!LD shifts when high, loads when low.
SR165 = "SH/!LD CLK E F G H !QH GND QH SER A B C D CLKINH VCC".split()
# 74x164: serial in, parallel out.
SR164 = "A B QA QB QC QD GND CLK !CLR QE QF QG QH VCC".split()

PWR = ["VCC:pwr", "GND:pwr"]


def seq(fmt, items, d):
    return ["%s:%s" % (fmt % i, d) for i in items]


def octal(name, desc, control, out):
    """Eight D inputs left and Q outputs right, with control pins."""
    n = range(1, 9)
    return box(name, desc, seq("%dD", n, "in") + [None] + control, seq("%dQ", n, out) + [None] + PWR)


def logic(lib, pk):
    pwr = power("PWR-VCC-GND", "VCC", "GND", "Supply pins of a logic IC")

    def add(d, table):
        # Device names as in the parts' own: 74HC00N, 74HC00D, 74HC00PW.
        n = len(table)
        d.pinout("N", pk["DIP%d" % n], table, (LS, HC, HCT))
        if n <= 16:
            d.pinout("D", pk["SOIC%d" % n], table, (LS, HC, HCT))
        else:
            d.pinout("DW", pk["SOIC%dW" % n], table, (LS, HC, HCT))
        d.pinout("PW", pk["TSSOP%d" % n], table, (HC, HCT))

    def gates(name, desc, sym, table, count):
        d = lib.set(name, "U", desc)
        for i in range(count):
            d.gate("ABCDEF"[i], sym, 25.4 * (i // 2), -20.32 * (i % 2), swap=1)
        d.gate("P", pwr, 25.4 * ((count + 1) // 2), -10.16, addlevel="request")
        add(d, table)

    def one(name, desc, sym, table):
        add(lib.set(name, "U", desc).gate("G$1", sym), table)

    gates("74*00", "Quad two-input NAND gate", gate("NAND2", "Two-input NAND gate", "and", True), QUAD, 4)
    gates("74*02", "Quad two-input NOR gate", gate("NOR2", "Two-input NOR gate", "or", True), QUAD_NOR, 4)
    gates("74*04", "Hex inverter", gate("INV", "Inverter", "inv", True, 1), HEX, 6)
    gates("74*08", "Quad two-input AND gate", gate("AND2", "Two-input AND gate", "and", False), QUAD, 4)
    gates("74*14", "Hex inverter with Schmitt-trigger inputs",
          gate("INV-SCHMITT", "Inverter with a Schmitt-trigger input", "schmitt", True, 1), HEX, 6)
    gates("74*32", "Quad two-input OR gate", gate("OR2", "Two-input OR gate", "or", False), QUAD, 4)
    gates("74*74", "Dual D flip-flop with preset and clear", box(
        "DFF", "D flip-flop with preset and clear",
        ["!PRE:in", "D:in", "CLK:in/clk", "!CLR:in"], ["Q:out", None, None, "!Q:out"]), DFF, 2)
    gates("74*86", "Quad two-input exclusive-OR gate",
          gate("XOR2", "Two-input exclusive-OR gate", "xor", False), QUAD, 4)
    one("74*138", "3 to 8 line decoder, outputs active low", box(
        "74138", "3 to 8 line decoder",
        ["A:in", "B:in", "C:in", None, "G1:in", "!G2A:in", "!G2B:in", None] + PWR,
        seq("!Y%d", range(8), "out")), DEC138)
    gates("74*139", "Dual 2 to 4 line decoder, outputs active low", box(
        "74139", "2 to 4 line decoder", ["A:in", "B:in", None, "!G:in"],
        seq("!Y%d", range(4), "out")), DEC139, 2)
    one("74*164", "8-bit shift register, serial in, parallel out, with clear", box(
        "74164", "Shift register, serial in, parallel out",
        ["A:in", "B:in", None, "CLK:in/clk", "!CLR:in", None] + PWR, seq("Q%s", "ABCDEFGH", "out")), SR164)
    one("74*165", "8-bit shift register, parallel in, serial out", box(
        "74165", "Shift register, parallel in, serial out",
        seq("%s", "ABCDEFGH", "in") + [None, "SER:in", "SH/!LD:in", "CLK:in/clk", "CLKINH:in"],
        ["QH:out", "!QH:out"] + [None] * 9 + PWR), SR165)
    one("74*244", "Octal buffer with three-state outputs, two halves of four", box(
        "74244", "Octal buffer, two halves",
        seq("1A%d", range(1, 5), "in") + ["!1G:in", None] + seq("2A%d", range(1, 5), "in") + ["!2G:in", None] + PWR,
        seq("1Y%d", range(1, 5), "hiz") + [None, None] + seq("2Y%d", range(1, 5), "hiz")), BUF244)
    one("74*245", "Octal bus transceiver; DIR high drives from A to B", box(
        "74245", "Octal bus transceiver", seq("A%d", range(1, 9), "io") + [None, "DIR:in", "!OE:in"],
        seq("B%d", range(1, 9), "io") + [None] + PWR), BUF245)
    one("74*273", "Octal D flip-flop with clear", octal(
        "74273", "Octal D flip-flop with clear", ["CLK:in/clk", "!CLR:in"], "out"), REG273)
    latch = octal("OCTAL-LATCH", "Octal transparent latch, three-state outputs", ["LE:in", "!OE:in"], "hiz")
    dreg = octal("OCTAL-DFF", "Octal D flip-flop, three-state outputs", ["CLK:in/clk", "!OE:in"], "hiz")
    one("74*373", "Octal transparent latch with three-state outputs", latch, LAT373)
    one("74*374", "Octal D flip-flop with three-state outputs", dreg, REG374)
    one("74*573", "Octal transparent latch with three-state outputs, inputs and outputs on opposite sides",
        latch, LAT573)
    one("74*574", "Octal D flip-flop with three-state outputs, inputs and outputs on opposite sides", dreg, REG574)
    one("74*595", "8-bit shift register with output register, three-state; QHS is the serial output", box(
        "74595", "Shift register with output register",
        ["SER:in", "SRCLK:in/clk", "!SRCLR:in", None, "RCLK:in/clk", "!OE:in", None] + PWR,
        seq("Q%s", "ABCDEFGH", "hiz") + ["QHS:out"]), SR595)


# --- analog and memories --------------------------------------------------------

# UA741, TL071, TL081, LF356, OP07. Pads 1, 5 (offset or not used) and 8
# differ between them and stay open.
OPAMP1 = [None, "A.-IN", "A.+IN", "P.V-", None, "A.OUT", "P.V+", None]
# LM358, TL072, NE5532; the comparators LM393 and LM2903.
OPAMP2 = "A.OUT A.-IN A.+IN P.V- B.+IN B.-IN B.OUT P.V+".split()
# LM324, TL074.
OPAMP4 = ("A.OUT A.-IN A.+IN P.V+ B.+IN B.-IN B.OUT "
          "C.OUT C.-IN C.+IN P.V- D.+IN D.-IN D.OUT").split()
# NE555, TLC555, LMC555.
T555 = "GND TRIG OUT !RESET CONT THRES DISCH VCC".split()
# 24C02 to 24C512.
I2C24 = "A0 A1 A2 GND SDA SCL WP VCC".split()
# W25Q32 and other serial flash, single, dual and quad.
SPI25 = "!CS DO/IO1 !WP!/IO2 GND DI/IO0 CLK !HOLD!/IO3 VCC".split()


def library():
    lib = Lib("beagle-ic", "Integrated circuits: any IC in the common packages, 74-series logic, "
              "operational amplifiers, a comparator, the 555 timer and serial memories.")
    pk = {p.name: p for p in (
        [lands.dip(n) for n in (8, 14, 16, 18, 20, 24, 28)] + [lands.dip(n, True) for n in (24, 28, 40)] +
        [lands.soic(n) for n in (8, 14, 16)] + [lands.soicw(n) for n in (16, 20, 24, 28)] +
        [lands.tssop(n) for n in (14, 16, 20, 24, 28)] +
        [lands.tqfp(32, 0.8, 7), lands.tqfp(44, 0.8, 10), lands.tqfp(64, 0.5, 10), lands.tqfp(100, 0.5, 14)] +
        [lands.sot23(5), lands.sot23(6), lands.soic8_208()])}

    def numbers(n):
        return [str(i + 1) for i in range(n)]

    for n in (5, 6, 8, 14, 16, 18, 20, 24, 28, 40):
        d = lib.set("IC%d" % n, "U", "Any integrated circuit of %d pins, to draw a connection to pin numbers" % n, True)
        d.gate("G$1", plain(n))
        for dev, name in (("-SOT23", "SOT23-%d"), ("-DIP", "DIP%d"), ("-DIPW", "DIP%dW"), ("-SOIC", "SOIC%d"),
                          ("-SOICW", "SOIC%dW"), ("-TSSOP", "TSSOP%d")):
            if name % n in pk:
                d.pinout(dev, pk[name % n], numbers(n))
    for n in (32, 44, 64, 100):
        d = lib.set("IC%d" % n, "U", "Any integrated circuit of %d pins on four sides, to draw a connection "
                    "to pin numbers" % n, True)
        d.gate("G$1", plain_quad(n)).pinout("-TQFP", pk["TQFP%d" % n], numbers(n))

    logic(lib, pk)

    amp = opamp("OPAMP", "Operational amplifier")
    comparator = opamp("COMPARATOR", "Comparator, open-collector output", "oc")
    pwr = power("PWR-V+V-", "V+", "V-", "Supply pins of an amplifier")
    for name, desc, sym, table, n in (
            ("OPAMP-SINGLE", "Single operational amplifier, standard 8-pin pinout; pads 1, 5 and 8 are not connected",
             amp, OPAMP1, 1),
            ("OPAMP-DUAL", "Dual operational amplifier, standard 8-pin pinout", amp, OPAMP2, 2),
            ("OPAMP-QUAD", "Quad operational amplifier, standard 14-pin pinout", amp, OPAMP4, 4),
            ("COMPARATOR-DUAL", "Dual comparator with open-collector outputs, standard 8-pin pinout",
             comparator, OPAMP2, 2)):
        d = lib.set(name, "U", desc, True)
        for i in range(n):
            d.gate("ABCD"[i], sym, 25.4 * (i // 2), -20.32 * (i % 2), swap=1 if n > 1 else None)
        # Not on request, as the logic's: no net is called V+ by itself.
        d.gate("P", pwr, 25.4 * ((n + 1) // 2), 0)
        for dev in ("DIP", "SOIC") + (("TSSOP",) if n == 4 else ()):
            d.pinout("-" + dev, pk["%s%d" % (dev, len(table))], table)

    def eight(name, desc, sym, table, *more):
        d = lib.set(name, "U", desc, True).gate("G$1", sym)
        for dev, p in (("-DIP", "DIP8"), ("-SOIC", "SOIC8")) + more:
            d.pinout(dev, pk[p], table)

    eight("TIMER-555", "555 timer", box(
        "TIMER-555", "555 timer", ["!RESET:in", "TRIG:in", "THRES:in", None, "CONT:pas"],
        ["VCC:pwr", "OUT:out", "DISCH:oc", None, "GND:pwr"]), T555)
    eight("EEPROM-I2C", "Serial EEPROM, two-wire bus, 24Cxx pinout", box(
        "EEPROM-I2C", "Serial EEPROM, two-wire bus", ["A0:in", "A1:in", "A2:in", "GND:pwr"],
        ["VCC:pwr", "WP:in", "SCL:in", "SDA:io"]), I2C24)
    eight("FLASH-SPI", "Serial flash memory, SPI bus, 25xx pinout; many come in the 208 mil body", box(
        "FLASH-SPI", "Serial flash memory, SPI bus", ["!CS:in", "CLK:in", "DI/IO0:io", "GND:pwr"],
        ["VCC:pwr", "!HOLD!/IO3:io", "!WP!/IO2:io", "DO/IO1:io"]), SPI25, ("-SOIC208", "SOIC8-208"))
    return lib
