"""The context menus objects.py does not reach (refharness ui): signal
polygons, pads and smds of elements, holes, circles, rectangles, plain
wires and frames in a board, and busses, frames, circles, rectangles,
plain wires and pins in a schematic. The pair's drawings are used with
their tracks removed (so that a pad is not covered by a wire) and the
plain objects added left of the drawing. Output under
eagle-ui/objects2/<window>/, objects2.md.

    python tools/refharness/uisteps/objects2.py [brd|sch|report ...]
"""
import json
import os
import re
import shutil
import subprocess
import sys
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "objects2")
CMDLINE = objects.CMDLINE
X0 = -70.0  # the added objects' column (mm), left of the drawings


def add(parent, tag, **attrs):
    e = ET.SubElement(parent, tag)
    for k, v in attrs.items():
        e.set(k.rstrip("_"), str(v))
    return e


def plain_objects(plain, layer):
    """Adds a circle, a rectangle, a wire and a frame to plain; returns
    their (kind, label, x, y) click points."""
    add(plain, "circle", x=X0, y=0, radius=3, width=0.254, layer=layer)
    add(plain, "rectangle", x1=X0 - 3, y1=20, x2=X0 + 3, y2=26, layer=layer)
    add(plain, "wire", x1=X0 - 5, y1=40, x2=X0 + 5, y2=40, width=0.254, layer=layer)
    add(plain, "frame", x1=X0 - 15, y1=60, x2=X0 + 15, y2=90, columns=2, rows=2, layer=layer)
    return [("circle", "", X0 + 3, 0), ("rectangle", "", X0, 23), ("plain-wire", "", X0 + 2, 40),
            ("frame", "", X0 - 15, 75)]


def part(sheet):
    """The first instance on a sheet that is not its frame."""
    return next(i for i in sheet.find("instances") if not i.get("part").startswith("FRAME"))


def board():
    t = ET.parse(objects.SOURCES["brd"])
    b = t.getroot().find("drawing/board")
    out = []
    for sig in b.find("signals"):
        for c in list(sig):
            if c.tag == "polygon" and c.get("layer") in ("1", "16") and not any(k == "signal-polygon" for k, *_ in out):
                v = c.find("vertex")
                out.append(("signal-polygon", sig.get("name"), float(v.get("x")), float(v.get("y"))))
            if c.tag in ("wire", "via"):
                sig.remove(c)
    # A pad and an smd of an unrotated element.
    pkgs = {}
    for lib in b.find("libraries"):
        for pk in (lib.find("packages") if lib.find("packages") is not None else []):
            pkgs[(lib.get("name"), pk.get("name"))] = pk
    for e in b.find("elements"):
        if e.get("rot", "R0") != "R0":
            continue
        pk = pkgs.get((e.get("library"), e.get("package")))
        if pk is None:
            continue
        for tag in ("pad", "smd"):
            c = pk.find(tag)
            if c is not None and not any(k == tag for k, *_ in out):
                out.append((tag, "%s.%s" % (e.get("name"), c.get("name")),
                            float(e.get("x")) + float(c.get("x")), float(e.get("y")) + float(c.get("y"))))
    plain = b.find("plain")
    add(plain, "hole", x=X0, y=-20, drill=3.2)
    out.append(("hole", "", X0, -20))
    out += plain_objects(plain, 21)
    return t, out


def schematic():
    t = ET.parse(objects.ref("{base}.sch"))
    sheet = t.getroot().find("drawing/schematic/sheets")[0]
    out = []
    # A bus of its own (a schematic may have none).
    busses = sheet.find("busses")
    if busses is None:
        busses = ET.Element("busses")
        sheet.insert(list(sheet).index(sheet.find("nets")), busses)
    seg = add(add(busses, "bus", name="B$1"), "segment")
    add(seg, "wire", x1=X0 - 5, y1=-20, x2=X0 + 5, y2=-20, width=0.762, layer=92)
    out.append(("bus", "B$1", X0, -20))
    out += plain_objects(sheet.find("plain"), 94)
    # A pin: the first instance's first pin end is found by Eagle's own
    # coordinates (the instance's origin, which for a connector may
    # be on its pin 1).
    inst = part(sheet)
    out.append(("instance-origin", inst.get("part"), float(inst.get("x")), float(inst.get("y"))))
    return t, out


def capture(win):
    drawing, title = objects.WINDOWS[win]
    d = os.path.join(OUT, win)
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    t, objs = board() if win == "brd" else schematic()
    path = os.path.join(d, drawing)
    t.write(path, encoding="utf-8", xml_declaration=True)
    json.dump(objs, open(os.path.join(d, "objects.json"), "w"))
    steps = ["wait " + title, "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000",
             CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800",
             CMDLINE, "type WINDOW 8;", "key enter", "sleep 1000"]
    for i, (kind, label, x, y) in enumerate(objs):
        p = "o%02d" % i
        steps += [CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1200",
                  "mouse rclick largest:Custom 0.5 0.5", "sleep 800", "menudump %s-menu.txt" % p,
                  "snap %s-menu.png" % p, "key esc", "sleep 400", "mouse click largest:Custom 0.5 0.5", "sleep 800",
                  "dump %s-click.txt" % p, "key esc", "key esc", "sleep 400"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "900s", "--", path],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(win, len(objs), "objects", flush=True)


def report():
    import tools
    out = ["# Eagle 9.6.1 context menus by object, the rest (tools/refharness/uisteps/objects2.py)", ""]
    for win in objects.WINDOWS:
        p = os.path.join(OUT, win, "objects.json")
        if not os.path.exists(p):
            continue
        out += ["## " + win, ""]
        for i, (kind, label, x, y) in enumerate(json.load(open(p))):
            base = os.path.join(OUT, win, "o%02d" % i)
            menu = []
            if os.path.exists(base + "-menu.txt"):
                menu = re.findall(r'^MenuItem "([^"]*)"', open(base + "-menu.txt", errors="replace").read(), re.M)
            st = tools.status(base + "-click.txt")[0] if os.path.exists(base + "-click.txt") else "?"
            out += ["- %s %s (%g %g): menu [%s]; left click: %s" % (kind, label, x, y, ", ".join(menu), st)]
        out.append("")
    open(os.path.join(OUT, "objects2.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


if __name__ == "__main__":
    for a in sys.argv[1:] or ["brd", "sch", "report"]:
        if a == "report":
            report()
        else:
            capture(a)
