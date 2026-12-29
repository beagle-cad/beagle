"""An independent comparison of Gerber files: a small RS-274X interpreter
written apart from Beagle's writer (internal/cam) and reader
(internal/fabcheck), in another language, that draws two files as bitmaps
and counts where they differ. It reads what Eagle 9.6.1 and Beagle write:
FS (leading zeros omitted, absolute), MO, AD with C, R, O, P and Eagle's
OC8 macro, G01/G02/G03 with G75, D01/D02/D03, G36/G37 regions and LPD/LPC.

    python tools/gerbdiff.py [-res 0.02] [-png dir] eagle_dir beagle_dir

For each file name the two directories share: the area drawn by each
(mm2), the area only one of them draws, and that as a share of the
smaller drawing. Excellon drill files (.XLN) are compared as sets of
(tool diameter, x, y).
"""
import argparse
import math
import os
import re

from PIL import Image, ImageChops, ImageDraw


class Gerber:
    def __init__(self, text):
        self.ops = []  # ("flash", ap, x, y) ("line", ap, x1, y1, x2, y2) ("region", pts) ("pol", dark)
        self.aps = {}
        self.macros = {}
        self.scale = 1.0
        self.dec = 4
        self.parse(text)

    def num(self, s):
        return int(s) / (10 ** self.dec) * self.scale

    def parse(self, text):
        x = y = 0.0
        ap = None
        interp = 1
        region = None
        for blk in re.split(r"\*", text.replace("\r", "").replace("\n", "")):
            blk = blk.strip("%").strip()
            if not blk:
                continue
            if blk.startswith("G04"):
                continue
            if blk.startswith("FS"):
                m = re.search(r"X(\d)(\d)", blk)
                self.dec = int(m.group(2))
                continue
            if blk.startswith("MO"):
                self.scale = 25.4 if blk[2:4] == "IN" else 1.0
                continue
            if blk.startswith("AM"):
                self.cur_macro = blk[2:]
                self.macros[self.cur_macro] = []
                continue
            if getattr(self, "cur_macro", None) and re.match(r"^\d+,", blk):
                self.macros[self.cur_macro].append(blk)
                continue
            self.cur_macro = None
            if blk.startswith("AD"):
                m = re.match(r"ADD(\d+)([A-Za-z0-9_]+),?(.*)", blk)
                params = [float(v) for v in m.group(3).split("X") if v != ""]
                self.aps[int(m.group(1))] = (m.group(2), [p * self.scale if i < 2 or m.group(2) in "CRO" else p
                                                           for i, p in enumerate(params)] if m.group(2) != "P"
                                             else [params[0] * self.scale] + params[1:])
                continue
            if blk.startswith("LP"):
                self.ops.append(("pol", blk[2] == "D"))
                continue
            if blk.startswith(("IP", "IN", "TF", "TA", "TO", "TD", "OF", "SR", "MI", "AS", "IR")):
                continue
            if blk in ("G36",):
                region = []
                continue
            if blk in ("G37",):
                if region and len(region) >= 3:
                    self.ops.append(("region", region))
                region = None
                continue
            if blk in ("G74", "G75", "G70", "G71", "G90", "G91", "M02", "M00"):
                continue
            m = re.match(r"^(?:G54)?D(\d+)$", blk)
            if m and int(m.group(1)) >= 10:
                ap = int(m.group(1))
                continue
            g = re.match(r"^G0?([123])", blk)
            if g:
                interp = int(g.group(1))
                blk = blk[g.end():]
                if not blk:
                    continue
            m = re.match(r"^(?:X(-?\d+))?(?:Y(-?\d+))?(?:I(-?\d+))?(?:J(-?\d+))?(?:D0?([123]))?$", blk)
            if not m:
                raise ValueError("unknown block %r" % blk)
            nx = self.num(m.group(1)) if m.group(1) is not None else x
            ny = self.num(m.group(2)) if m.group(2) is not None else y
            i = self.num(m.group(3)) if m.group(3) is not None else 0.0
            j = self.num(m.group(4)) if m.group(4) is not None else 0.0
            d = int(m.group(5)) if m.group(5) else 1
            if d == 3:
                self.ops.append(("flash", ap, nx, ny))
            elif d == 2:
                if region is not None:
                    if len(region) >= 3:
                        self.ops.append(("region", region))
                    region = [(nx, ny)]
            else:
                pts = [(nx, ny)]
                if interp != 1:
                    pts = arc(x, y, nx, ny, x + i, y + j, interp == 3)
                if region is not None:
                    if not region:
                        region.append((x, y))
                    region.extend(pts)
                else:
                    px, py = x, y
                    for qx, qy in pts:
                        self.ops.append(("line", ap, px, py, qx, qy))
                        px, py = qx, qy
            x, y = nx, ny

    def bounds(self):
        xs, ys = [], []
        for op in self.ops:
            if op[0] == "flash":
                xs += [op[2]]
                ys += [op[3]]
            elif op[0] == "line":
                xs += [op[2], op[4]]
                ys += [op[3], op[5]]
            elif op[0] == "region":
                xs += [p[0] for p in op[1]]
                ys += [p[1] for p in op[1]]
        if not xs:
            return None
        return min(xs), min(ys), max(xs), max(ys)

    def draw(self, box, res):
        x0, y0, x1, y1 = box
        w, h = int((x1 - x0) / res) + 1, int((y1 - y0) / res) + 1
        im = Image.new("1", (w, h), 0)
        dr = ImageDraw.Draw(im)

        def P(x, y):
            return ((x - x0) / res, (y1 - y) / res)
        dark = 1
        for op in self.ops:
            if op[0] == "pol":
                dark = 1 if op[1] else 0
            elif op[0] == "region":
                dr.polygon([P(*p) for p in op[1]], fill=dark)
            elif op[0] == "flash":
                self.flash(dr, P, res, op[1], op[2], op[3], dark)
            else:
                kind, par = self.aps.get(op[1], ("C", [0.0]))
                wd = par[0] if par else 0.0
                a, b = P(op[2], op[3]), P(op[4], op[5])
                r = wd / res / 2
                if r >= 0.5:
                    dr.line([a, b], fill=dark, width=max(1, int(round(wd / res))))
                    for c in (a, b):
                        dr.ellipse([c[0] - r, c[1] - r, c[0] + r, c[1] + r], fill=dark)
                else:
                    dr.line([a, b], fill=dark, width=1)
        return im

    def flash(self, dr, P, res, ap, x, y, dark):
        kind, par = self.aps[ap]
        cx, cy = P(x, y)
        if kind == "C":
            r = par[0] / res / 2
            dr.ellipse([cx - r, cy - r, cx + r, cy + r], fill=dark)
        elif kind == "R":
            a, b = par[0] / res / 2, par[1] / res / 2
            dr.rectangle([cx - a, cy - b, cx + a, cy + b], fill=dark)
        elif kind == "O":
            a, b = par[0] / res / 2, par[1] / res / 2
            r = min(a, b)
            dr.rounded_rectangle([cx - a, cy - b, cx + a, cy + b], radius=r, fill=dark)
        elif kind == "P":
            d, n = par[0], int(par[1])
            rot = par[2] if len(par) > 2 else 0.0
            pts = [P(x + d / 2 * math.cos(math.radians(rot + 360.0 * k / n)),
                     y + d / 2 * math.sin(math.radians(rot + 360.0 * k / n))) for k in range(n)]
            dr.polygon(pts, fill=dark)
        elif kind in self.macros:
            # Eagle's OC8: "5,1,8,0,0,1.08239X$1,22.5", a regular polygon.
            for prim in self.macros[kind]:
                f = prim.split(",")
                if f[0] == "5":
                    n = int(f[2])
                    d = eval(f[5].replace("X", "*").replace("$1", repr(par[0])))
                    rot = float(f[6])
                    pts = [P(x + d / 2 * math.cos(math.radians(rot + 360.0 * k / n)),
                             y + d / 2 * math.sin(math.radians(rot + 360.0 * k / n))) for k in range(n)]
                    dr.polygon(pts, fill=dark)
                else:
                    raise ValueError("macro primitive %s" % prim)
        else:
            raise ValueError("aperture %s" % kind)


def arc(x0, y0, x1, y1, cx, cy, ccw):
    r = math.hypot(x0 - cx, y0 - cy)
    a0 = math.atan2(y0 - cy, x0 - cx)
    a1 = math.atan2(y1 - cy, x1 - cx)
    if ccw:
        while a1 <= a0 + 1e-12:
            a1 += 2 * math.pi
    else:
        while a1 >= a0 - 1e-12:
            a1 -= 2 * math.pi
    n = max(4, int(abs(a1 - a0) * r / 0.02))
    return [(cx + r * math.cos(a0 + (a1 - a0) * k / n), cy + r * math.sin(a0 + (a1 - a0) * k / n)) for k in range(1, n)] + [(x1, y1)]


def excellon(text):
    """The hits of an Excellon file as a set of (diameter mm, x, y),
    rounded to a micron."""
    tools, cur, hits = {}, None, set()
    inch, dec, lz = False, 3, False
    for line in text.replace("\r", "").split("\n"):
        line = line.strip()
        if line.startswith("INCH"):
            inch = True
            dec = 4
            lz = "LZ" in line
        elif line.startswith("METRIC"):
            inch = False
            dec = 3
            lz = "LZ" in line
        m = re.match(r"^T(\d+)C([\d.]+)", line)
        if m:
            tools[int(m.group(1))] = float(m.group(2)) * (25.4 if inch else 1)
            continue
        m = re.match(r"^T(\d+)$", line)
        if m:
            cur = int(m.group(1))
            continue
        m = re.match(r"^X(-?[\d.]+)Y(-?[\d.]+)", line)
        if m and cur:
            def val(s):
                if "." in s:
                    v = float(s)
                else:
                    v = int(s) / (10 ** dec)
                return v * (25.4 if inch else 1)
            hits.add((round(tools.get(cur, 0), 3), round(val(m.group(1)), 3), round(val(m.group(2)), 3)))
    return hits


def compare(a, b, res, png=None):
    ga, gb = Gerber(open(a, encoding="latin-1").read()), Gerber(open(b, encoding="latin-1").read())
    ba, bb = ga.bounds(), gb.bounds()
    if ba is None and bb is None:
        return 0.0, 0.0, 0.0
    boxes = [x for x in (ba, bb) if x]
    box = (min(x[0] for x in boxes) - 3, min(x[1] for x in boxes) - 3, max(x[2] for x in boxes) + 3, max(x[3] for x in boxes) + 3)
    ia, ib = ga.draw(box, res), gb.draw(box, res)
    px = res * res
    area_a = sum(ia.histogram()[1:]) * px
    area_b = sum(ib.histogram()[1:]) * px
    xor = ImageChops.logical_xor(ia, ib)
    diff = sum(xor.histogram()[1:]) * px
    if png and diff > 0:
        os.makedirs(png, exist_ok=True)
        rgb = Image.merge("RGB", (ia.convert("L"), ib.convert("L"), ImageChops.logical_and(ia, ib).convert("L")))
        rgb.save(os.path.join(png, os.path.basename(a) + ".png"))
    return area_a, area_b, diff


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("-res", type=float, default=0.02)
    ap.add_argument("-png", default="")
    ap.add_argument("eagle")
    ap.add_argument("beagle")
    a = ap.parse_args()
    names = sorted(set(os.listdir(a.eagle)) & set(os.listdir(a.beagle)))
    worst = 0.0
    for n in names:
        pa, pb = os.path.join(a.eagle, n), os.path.join(a.beagle, n)
        if not os.path.isfile(pa):
            continue
        ext = os.path.splitext(n)[1].upper()
        if ext == ".XLN":
            ha, hb = excellon(open(pa).read()), excellon(open(pb).read())
            print("%-40s drill hits eagle %d beagle %d only-eagle %d only-beagle %d" % (n, len(ha), len(hb), len(ha - hb), len(hb - ha)))
            continue
        if not ext.startswith(".G"):
            continue
        try:
            ea, eb, d = compare(pa, pb, a.res, a.png or None)
        except Exception as e:  # noqa: BLE001
            print("%-40s ERROR %s" % (n, e))
            continue
        share = 100 * d / max(min(ea, eb), 1e-9) if (ea or eb) else 0.0
        print("%-40s eagle %9.2f mm2 beagle %9.2f mm2 differ %8.3f mm2 (%.3f%%)" % (n, ea, eb, d, share))
