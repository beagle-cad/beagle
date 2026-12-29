"""Eagle 9.6.1's context menu and selection question for each kind of
object (refharness ui): for representative objects of the pair's board and
schematic, WINDOW (x y) centres the view on the object, then a right click
at the canvas centre opens its context menu (menudump) and, after Esc, a
left click in the default mode shows how the status bar names it
("Select 'Signal: GND, Class: 2 ground'? ..."). Output under
eagle-ui/objects/<window>/.

    python tools/refharness/uisteps/objects.py [brd|sch]
    python tools/refharness/uisteps/objects.py report        (objects.md)

The other step scripts take from here what they share: the drawings (ref,
WINDOWS, SOURCES), the points they click on them (pick), and where the
captures go (UI, COMMON; tools/pybeagle/captures.py).
"""
import importlib.util
import json
import os
import re
import shutil
import subprocess
import sys
import xml.etree.ElementTree as ET

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
BASE = os.path.join(REPO, "testdata", "parity", "base")
# tools/pybeagle at the end: it has a menus.py too.
sys.path.append(os.path.join(REPO, "tools", "pybeagle"))
import captures  # noqa: E402
import testfix  # noqa: E402

# The captures are made on the synthetic pair (testdata/parity/base/
# synth-base.sch/.brd, tools/synthboards/genpair.py), or with a validation
# folder (BEAGLE_PRIVATE) on its pair, unless BEAGLE_TESTDATA=synth. The
# drawings are written "{base}.brd"/"{base}.sch"; the captures go under UI,
# those that need no pair under COMMON.
SYNTH = testfix.SYNTH
UI, COMMON = captures.PAIR, captures.COMMON
outdir, find = captures.outdir, captures.find
# The harness's Eagle settings file (eaglerun.SettingsFile), which starts as
# a copy of the user's own: never in the repository's testdata.
os.environ.setdefault("BEAGLE_EAGLE_SETTINGS_DIR", os.path.normpath(
    os.path.join(testfix.PRIVATE, "owner", "testdata", "eagle-settings") if testfix.PRIVATE else
    os.path.join(REPO, "out", "eagle-settings")))


def ref(p):
    """The file of a drawing or other fixture: its name ("{base}.brd",
    "fanout.brd"), in testdata/parity/base, or its path in the repository
    (as testfix.path finds it)."""
    return testfix.path(os.path.join(REPO if os.path.dirname(p) else BASE, p))


_private = None


def pick(key, synth):
    """synth on the synthetic pair, else the value for key in PICKS of the
    validation folder's tools/uisteps_private.py (points on its pair,
    names in it)."""
    global _private
    if SYNTH:
        return synth
    if _private is None:
        spec = importlib.util.spec_from_file_location(
            "uisteps_private", os.path.join(testfix.PRIVATE, "tools", "uisteps_private.py"))
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)
        _private = mod.PICKS
    return _private[key]


OUT = os.path.join(UI, "objects")
EXE = os.environ.get("REFHARNESS", os.path.join(REPO, "bin", "refharness.exe"))
WINDOWS = {"brd": (testfix.name("{base}.brd"), "Board"), "sch": (testfix.name("{base}.sch"), "Schematic")}
# The routed board (vias, signal wires, polygons) where there is one.
SOURCES = {"brd": ref("testdata/golden/autoroute/{base}/{base}.brd")}
# The folder with the pair as it is opened together (consistent).
PAIRDIR = os.path.dirname(ref(pick("paired schematic", "{base}.sch")))
# A small schematic to import and to list: Eagle's example where it is.
SMALL_SCH = ref("adder.sch" if os.path.exists(ref("adder.sch")) else "filter.sch")
# Points several scripts click: the middle of a GND track, a GND via where
# tracks end, a small part and two larger ones (name, origin), the origin of a
# text on the board (R0).
WIRE = pick("wire", (38, 64))
VIA = pick("via", (38, 63))
CAP = pick("cap", ("C1", (20, 65)))
BIG = pick("big", ("U3", (75, 68)))
LARGE = pick("large", ("U1", (31, 72)))
TEXT = pick("text", (55, 76))
# A click in the command line: the widest edit box ("click Edit:" takes the
# first one, which is a parameter toolbar's field while one shows, such as
# POLYGON's Width).
CMDLINE = "mouse click largest:Edit 0.5 0.5"


def board_objects(path):
    """(kind, label, x, y) of representative objects of a board."""
    d = ET.parse(path).getroot().find("drawing/board")
    out = []
    els = d.find("elements")
    e = els[0]
    out.append(("element", e.get("name"), float(e.get("x")), float(e.get("y"))))
    for s in d.find("signals"):
        ws = [w for w in s if w.tag == "wire" and w.get("layer") in ("1", "16")]
        if ws and not any(k == "wire" for k, *_ in out):
            w = ws[0]
            out.append(("wire", s.get("name"), (float(w.get("x1")) + float(w.get("x2"))) / 2,
                        (float(w.get("y1")) + float(w.get("y2"))) / 2))
        vs = [v for v in s if v.tag == "via"]
        if vs and not any(k == "via" for k, *_ in out):
            out.append(("via", s.get("name"), float(vs[0].get("x")), float(vs[0].get("y"))))
        ps = [p for p in s if p.tag == "polygon"]
        if ps and not any(k == "polygon" for k, *_ in out):
            v = ps[0].find("vertex")
            out.append(("polygon", s.get("name"), float(v.get("x")), float(v.get("y"))))
    # A pad and an smd of unrotated elements (their package's first).
    pkgs = {}
    for lib in d.find("libraries"):
        for pk in (lib.find("packages") if lib.find("packages") is not None else []):
            pkgs[(lib.get("name"), pk.get("name"))] = pk
    for e in els:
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
    for it in d.find("plain"):
        if it.tag == "polygon" and not any(k == "plain-polygon" for k, *_ in out):
            v = it.find("vertex")
            out.append(("plain-polygon", it.get("layer"), float(v.get("x")), float(v.get("y"))))
        if it.tag == "text" and not any(k == "text" for k, *_ in out):
            out.append(("text", it.text or "", float(it.get("x")), float(it.get("y"))))
        if it.tag == "hole" and not any(k == "hole" for k, *_ in out):
            out.append(("hole", "", float(it.get("x")), float(it.get("y"))))
        if it.tag == "wire" and it.get("layer") == "20" and not any(k == "dimension" for k, *_ in out):
            out.append(("dimension", "", (float(it.get("x1")) + float(it.get("x2"))) / 2,
                        (float(it.get("y1")) + float(it.get("y2"))) / 2))
    return out


def schematic_objects(path):
    d = ET.parse(path).getroot().find("drawing/schematic")
    sheet = d.find("sheets")[0]
    out = []
    inst = sheet.find("instances")[0]
    out.append(("instance", inst.get("part"), float(inst.get("x")), float(inst.get("y"))))
    for n in sheet.find("nets"):
        seg = n.find("segment")
        for it in seg:
            if it.tag == "wire" and not any(k == "net" for k, *_ in out):
                out.append(("net", n.get("name"), (float(it.get("x1")) + float(it.get("x2"))) / 2,
                            (float(it.get("y1")) + float(it.get("y2"))) / 2))
            if it.tag == "label" and not any(k == "label" for k, *_ in out):
                out.append(("label", n.get("name"), float(it.get("x")), float(it.get("y"))))
            if it.tag == "junction" and not any(k == "junction" for k, *_ in out):
                out.append(("junction", n.get("name"), float(it.get("x")), float(it.get("y"))))
    busses = sheet.find("busses")
    if busses is not None and len(busses):
        w = busses[0].find("segment/wire")
        if w is not None:
            out.append(("bus", busses[0].get("name"), (float(w.get("x1")) + float(w.get("x2"))) / 2,
                        (float(w.get("y1")) + float(w.get("y2"))) / 2))
    for it in sheet.find("plain"):
        if it.tag == "text" and not any(k == "text" for k, *_ in out):
            out.append(("text", it.text or "", float(it.get("x")), float(it.get("y"))))
        if it.tag == "frame" and not any(k == "frame" for k, *_ in out):
            out.append(("frame", "", float(it.get("x1")), (float(it.get("y1")) + float(it.get("y2"))) / 2))
    return out


def capture(win):
    drawing, title = WINDOWS[win]
    d = os.path.join(OUT, win)
    os.makedirs(d, exist_ok=True)
    src = SOURCES.get(win) or ref(drawing)
    shutil.copy(src, os.path.join(d, drawing))
    objs = (board_objects if win == "brd" else schematic_objects)(src)
    json.dump(objs, open(os.path.join(d, "objects.json"), "w"))
    # Zoomed in, so that a click at the centre finds the object alone.
    steps = ["wait " + title, "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000",
             CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800",
             CMDLINE, "type WINDOW 8;", "key enter", "sleep 1000"]
    first = int(os.environ.get("OBJ_FROM", "0"))  # resume after a failed run
    for i, (kind, label, x, y) in enumerate(objs):
        if i < first:
            continue
        p = "o%02d" % i
        steps += [CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1200",
                  "mouse rclick largest:Custom 0.5 0.5", "sleep 800", "menudump %s-menu.txt" % p, "key esc",
                  "sleep 400", "mouse click largest:Custom 0.5 0.5", "sleep 800", "dump %s-click.txt" % p,
                  "key esc", "key esc", "sleep 400"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([EXE, "ui", "-steps", sf, "-out", d, "-timeout", "900s", "--", os.path.join(d, drawing)],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(win, len(objs), "objects", flush=True)


def report():
    sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
    import tools
    out = ["# Eagle 9.6.1 context menus and selection by object (tools/refharness/uisteps/objects.py)", ""]
    for win in WINDOWS:
        p = os.path.join(OUT, win, "objects.json")
        if not os.path.exists(p):
            continue
        out += ["## " + win, ""]
        for i, (kind, label, x, y) in enumerate(json.load(open(p))):
            base = os.path.join(OUT, win, "o%02d" % i)
            menu = []
            if os.path.exists(base + "-menu.txt"):
                menu = re.findall(r'^MenuItem "([^"]*)"', open(base + "-menu.txt", errors="replace").read(), re.M)
            st, _ = tools.status(base + "-click.txt")
            out += ["- %s %s (%g %g): menu [%s]; left click: %s" % (kind, label, x, y, ", ".join(menu), st)]
        out.append("")
    open(os.path.join(OUT, "objects.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


if __name__ == "__main__":
    if sys.argv[1:] == ["report"]:
        report()
    else:
        for w in sys.argv[1:] or list(WINDOWS):
            capture(w)
