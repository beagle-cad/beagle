"""Drawing primitives and the XML writer for the starter libraries.

Everything is emitted exactly as Beagle's writer (internal/eagle) formats
it: one element per line, attributes in DTD order, defaults left out. So a
generated library reads and writes back byte for byte.
"""
import math
import os

REPO = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".."))
TEMPLATE = os.path.join(REPO, "internal", "editor", "templates", "new.lbr")

# The layers used.
TOP, SILK, NAMES, VALUES, STOP, KEEP, BKEEP, RESTRICT, DOCU = 1, 21, 25, 27, 29, 39, 40, 41, 51
SYM, SNAME, SVALUE = 94, 95, 96

SILK_W = 0.15
G = 2.54  # the 0.1 inch grid


def f(v):
    s = ("%.4f" % v).rstrip("0").rstrip(".")
    return "0" if s in ("-0", "") else s


def esc(s):
    """Text content: Beagle escapes only these three."""
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def esca(s):
    return esc(s).replace('"', "&quot;")


def el(name, *attrs):
    """An empty element. Attributes that are None are left out."""
    out = ["<" + name]
    for k, v in attrs:
        if v is not None:
            out.append(' %s="%s"' % (k, esca(v) if isinstance(v, str) else f(v)))
    return "".join(out) + "/>"


def on_grid(*vs):
    return all(abs(v / G - round(v / G)) < 1e-6 for v in vs)


class Drawing:
    """What packages and symbols have in common."""
    layer = SILK
    width = SILK_W

    def __init__(self, name, desc):
        self.name, self.desc = name, desc
        self.items = []
        self.box = None  # extent: x1, y1, x2, y2

    def grow(self, x1, y1, x2, y2):
        b = self.box or (x1, y1, x2, y2)
        self.box = (min(b[0], x1), min(b[1], y1), max(b[2], x2), max(b[3], y2))

    def line(self, *pts, width=None, layer=None):
        for (a, b), (c, d) in zip(pts, pts[1:]):
            self.arc(a, b, c, d, None, width, layer)

    def arc(self, x1, y1, x2, y2, curve, width=None, layer=None):
        """A wire; curve is in degrees, positive counterclockwise."""
        self.items.append(el("wire", ("x1", x1), ("y1", y1), ("x2", x2), ("y2", y2),
                             ("width", width or self.width), ("layer", layer or self.layer), ("curve", curve)))
        self.grow(min(x1, x2), min(y1, y2), max(x1, x2), max(y1, y2))

    def arc_at(self, x, y, r, a1, a2, width=None, layer=None):
        """A counterclockwise arc about (x, y) between two angles."""
        p = [(x + r * math.cos(math.radians(a)), y + r * math.sin(math.radians(a))) for a in (a1, a2)]
        self.arc(*p[0], *p[1], a2 - a1, width, layer)
        if a1 < 90 < a2:
            self.grow(x, y + r, x, y + r)
        if a1 < 270 < a2:
            self.grow(x, y - r, x, y - r)

    def rect(self, x1, y1, x2, y2, width=None, layer=None):
        self.line((x1, y1), (x2, y1), (x2, y2), (x1, y2), (x1, y1), width=width, layer=layer)

    def circle(self, x, y, r, width=None, layer=None):
        self.items.append(el("circle", ("x", x), ("y", y), ("radius", r), ("width", width or self.width),
                             ("layer", layer or self.layer)))
        self.grow(x - r, y - r, x + r, y + r)

    def text(self, x, y, s, size, layer, ratio=None, align=None):
        t = el("text", ("x", x), ("y", y), ("size", size), ("layer", layer), ("ratio", ratio), ("align", align))
        self.items.append(t[:-2] + ">" + esc(s) + "</text>")

    def xml(self, tag):
        return '<%s name="%s">\n<description>%s</description>\n%s\n</%s>' % (
            tag, esca(self.name), esc(self.desc), "\n".join(self.items), tag)


class Pkg(Drawing):
    def __init__(self, name, desc):
        super().__init__(name, desc)
        self.pads = []

    def smd(self, name, x, y, dx, dy, round_=None, stop=None, cream=None):
        self.pads.append(str(name))
        self.items.append(el("smd", ("name", str(name)), ("x", x), ("y", y), ("dx", dx), ("dy", dy),
                             ("layer", TOP), ("roundness", round_), ("stop", stop), ("cream", cream)))
        self.grow(x - dx / 2, y - dy / 2, x + dx / 2, y + dy / 2)

    def pad(self, name, x, y, drill, dia, square=False):
        self.pads.append(str(name))
        self.items.append(el("pad", ("name", str(name)), ("x", x), ("y", y), ("drill", drill), ("diameter", dia),
                             ("shape", "square" if square else None)))
        self.grow(x - dia / 2, y - dia / 2, x + dia / 2, y + dia / 2)

    def hole(self, x, y, drill):
        self.items.append(el("hole", ("x", x), ("y", y), ("drill", drill)))

    def body(self, w, h, x=0, y=0):
        """The part's real body, on tDocu (not printed)."""
        self.rect(x - w / 2, y - h / 2, x + w / 2, y + h / 2, 0.1, DOCU)

    def dot(self, x, y):
        """The pin 1 mark: a solid spot of 0.4 mm."""
        self.circle(x, y, 0.1, 0.2)

    def plus(self, x, y, s=0.5):
        self.line((x - s, y), (x + s, y))
        self.line((x, y - s), (x, y + s))

    def labels(self, value=True):
        """>NAME above and >VALUE below everything drawn."""
        x1, y1, x2, y2 = self.box
        x = (x1 + x2) / 2
        self.text(x, y2 + 0.9, ">NAME", 1, NAMES, 12, "center")
        if value:
            self.text(x, y1 - 0.9, ">VALUE", 1, VALUES, 12, "center")
        return self


class Sym(Drawing):
    layer = SYM
    width = 0.254

    def __init__(self, name, desc):
        super().__init__(name, desc)
        self.pins = []

    def fill(self, *pts):
        """A solid shape (arrow heads)."""
        v = "\n".join(el("vertex", ("x", x), ("y", y)) for x, y in pts)
        self.items.append('<polygon width="0.1524" layer="94">\n%s\n</polygon>' % v)

    def arrow(self, x1, y1, x2, y2, size=1.0):
        """A solid arrow head with its tip at (x2, y2), coming from (x1, y1)."""
        n = math.hypot(x2 - x1, y2 - y1)
        ux, uy = (x2 - x1) / n * size, (y2 - y1) / n * size
        self.fill((x2, y2), (x2 - ux - uy * 0.4, y2 - uy + ux * 0.4), (x2 - ux + uy * 0.4, y2 - uy - ux * 0.4))

    def names(self, x, y, vx=None, vy=None):
        self.text(x, y, ">NAME", 1.778, SNAME)
        if vx is not None:
            self.text(vx, vy, ">VALUE", 1.778, SVALUE)

    def pin(self, name, x, y, rot=0, length="short", direction="pas", visible="off", swap=None, function=None):
        assert on_grid(x, y), (self.name, name, "off the grid")
        assert name not in self.pins, (self.name, name, "twice")
        self.pins.append(name)
        self.items.append(el(
            "pin", ("name", name), ("x", x), ("y", y),
            ("visible", None if visible == "both" else visible),
            ("length", None if length == "long" else length),
            ("direction", None if direction == "io" else direction),
            ("function", function), ("swaplevel", swap), ("rot", "R%d" % rot if rot else None)))


class DevSet:
    def __init__(self, name, prefix, desc, uservalue=False):
        self.name, self.prefix, self.desc, self.uservalue = name, prefix, desc, uservalue
        self.gates = []
        self.devices = []

    def gate(self, name, sym, x=0, y=0, swap=None, addlevel=None):
        assert on_grid(x, y), (self.name, name, "off the grid")
        self.gates.append((name, sym, x, y, swap, addlevel))
        return self

    def device(self, name, pkg=None, connects=(), techs=("",), route=None):
        """connects: (gate, pin, pads); pads may be several, "2 4"."""
        self.devices.append((name, pkg, list(connects), techs, route))
        return self

    def pinout(self, name, pkg, table, techs=("",)):
        """A device from its pinout, the pins in pad order from pad 1.

        An entry is "pin" (with one gate) or "gate.pin"; None is a pad with
        no connection."""
        assert pkg.pads == [str(i + 1) for i in range(len(table))], (self.name, name, "table and pads differ")
        cons = []
        for i, p in enumerate(table):
            if p is None:
                continue
            g, pin = (self.gates[0][0], p) if len(self.gates) == 1 else p.split(".", 1)
            cons.append((g, pin, str(i + 1)))
        return self.device(name, pkg, cons, techs)

    def check(self):
        want = sorted((g[0], p) for g in self.gates for p in g[1].pins)
        for name, pkg, cons, _, _ in self.devices:
            assert want == sorted((g, p) for g, p, _ in cons) or not pkg, (self.name, name, "pins and connects differ")
            pads = " ".join(c[2] for c in cons).split()
            assert len(set(pads)) == len(pads), (self.name, name, "pad connected twice")
            assert set(pads) <= set(pkg.pads if pkg else ()), (self.name, name, "no such pad")

    def xml(self):
        out = [el("deviceset", ("name", self.name), ("prefix", self.prefix),
                  ("uservalue", "yes" if self.uservalue else None))[:-2] + ">",
               "<description>%s</description>" % esc(self.desc), "<gates>"]
        for n, s, x, y, swap, lvl in self.gates:
            out.append(el("gate", ("name", n), ("symbol", s.name), ("x", x), ("y", y),
                          ("addlevel", lvl), ("swaplevel", swap)))
        out += ["</gates>", "<devices>"]
        for n, pkg, cons, techs, route in self.devices:
            out.append(el("device", ("name", n), ("package", pkg.name if pkg else None))[:-2] + ">")
            if cons:
                out.append("<connects>")
                for g, pin, pad in sorted(cons):
                    out.append(el("connect", ("gate", g), ("pin", pin), ("pad", pad),
                                  ("route", route if " " in pad else None)))
                out.append("</connects>")
            out.append("<technologies>")
            out += [el("technology", ("name", t)) for t in sorted(techs)]
            out += ["</technologies>", "</device>"]
        return "\n".join(out + ["</devices>", "</deviceset>"])


class Lib:
    """A library: its device sets; the packages and symbols follow from them."""

    def __init__(self, name, desc):
        self.name, self.desc = name, desc
        self.sets = []

    def set(self, *args, **kw):
        d = DevSet(*args, **kw)
        self.sets.append(d)
        return d

    def _used(self, objs):
        by = {}
        for o in objs:
            assert by.setdefault(o.name, o) is o, (self.name, o.name, "two different ones of this name")
        return [by[n] for n in sorted(by)]

    def packages(self):
        return self._used(d[1] for s in self.sets for d in s.devices if d[1])

    def symbols(self):
        return self._used(g[1] for s in self.sets for g in s.gates)

    def xml(self):
        for s in self.sets:
            s.check()
        names = [s.name for s in self.sets]
        assert len(set(names)) == len(names), (self.name, "a device set name used twice")
        with open(TEMPLATE, encoding="utf-8") as fp:
            t = fp.read()

        def put(t, old, new):
            assert t.count(old) == 1, old
            return t.replace(old, new)

        t = put(t, "<library>\n", "<library>\n<description>%s</description>\n" % esc(self.desc))
        for tag, body in (("packages", [p.xml("package") for p in self.packages()]),
                          ("symbols", [s.xml("symbol") for s in self.symbols()]),
                          ("devicesets", [s.xml() for s in self.sets])):
            t = put(t, "<%s>\n</%s>" % (tag, tag), "\n".join(["<%s>" % tag] + body + ["</%s>" % tag]))
        return t
