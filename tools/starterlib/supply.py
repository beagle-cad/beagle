"""beagle-supply: supply symbols. The pin's name is the net it makes."""
from libxml import SVALUE, Lib, Sym


def symbol(name, desc, shape):
    s = Sym(name, desc)
    if shape == "up":
        s.line((-1.27, 0), (0, 1.27), (1.27, 0))
        s.line((0, 0), (0, 1.27), width=0.1524)
        s.text(0, 1.905, ">VALUE", 1.778, SVALUE, None, "bottom-center")
        s.pin(name, 0, -2.54, 90, direction="sup")
        return s
    y = -1.905  # the top of the text
    if shape == "down":
        s.line((-1.27, 0), (0, -1.27), (1.27, 0))
        s.line((0, 0), (0, -1.27), width=0.1524)
    elif shape == "ground":
        s.line((-1.905, 0), (1.905, 0), width=0.4064)
        y = -0.889
    elif shape == "analog":
        s.line((-1.905, 0), (1.905, 0), (0, -1.905), (-1.905, 0))
        y = -2.54
    elif shape == "digital":
        s.line((-1.905, 0), (1.905, 0))
        s.line((-1.27, -0.635), (1.27, -0.635))
        s.line((-0.635, -1.27), (0.635, -1.27))
    elif shape == "chassis":
        s.line((-1.905, 0), (1.905, 0))
        for x in (-1.905, 0, 1.905):
            s.line((x, 0), (x - 0.889, -1.27))
    s.text(0, y, ">VALUE", 1.778, SVALUE, None, "top-center")
    s.pin(name, 0, 2.54, 270, direction="sup")
    return s


SUPPLIES = [
    ("GND", "ground", "Ground"),
    ("AGND", "analog", "Analog ground"),
    ("DGND", "digital", "Digital ground"),
    ("PE", "chassis", "Protective earth, chassis"),
    ("VCC", "up", "Positive supply VCC"),
    ("VDD", "up", "Positive supply VDD"),
    ("VSS", "down", "Negative supply or ground VSS"),
    ("VEE", "down", "Negative supply VEE"),
    ("VBAT", "up", "Battery supply"),
    ("VIN", "up", "Input supply, before the regulators"),
]
SUPPLIES += [(n, "up", "%s V supply" % v) for n, v in (
    ("+1V8", "+1.8"), ("+2V5", "+2.5"), ("+3V3", "+3.3"), ("+5V", "+5"), ("+9V", "+9"),
    ("+12V", "+12"), ("+15V", "+15"), ("+24V", "+24"))]
SUPPLIES += [("-%dV" % v, "down", "-%d V supply" % v) for v in (5, 12, 15)]


def library():
    lib = Lib("beagle-supply", "Supply symbols: grounds and supply voltages. "
              "Each connects its net to the net of the symbol's name.")
    for name, shape, desc in SUPPLIES:
        lib.set(name, "SUPPLY", desc).gate("G$1", symbol(name, desc, shape)).device("")
    return lib
