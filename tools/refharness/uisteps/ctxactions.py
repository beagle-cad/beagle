"""What some of Eagle 9.6.1's context menu entries do (refharness ui): each
entry is clicked on its object in an Eagle of its own, then the windows it
opens, the status bar, one click on the canvas, the command line's history
(Up) and the drawing written after it are recorded. Output under
eagle-ui/ctxactions/<win>/.

    python tools/refharness/uisteps/ctxactions.py [brd|sch|report ...]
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
import objects2  # noqa: E402

OUT = os.path.join(objects.UI, "ctxactions")
CMDLINE = objects.CMDLINE
X0 = objects2.X0
# The part clicked (its name, its origin on the board), a net wire on the
# sheet, and a second part to click with Restore Position (its name moved).
PART, PARTAT, NET, NETAT, MOVED = objects.pick(
    "ctxactions", ("U2", (40, 40), "+3V3 net", (114.3, 160.02), (75, 68)))


def board():
    t = ET.parse(objects.SOURCES["brd"])
    b = t.getroot().find("drawing/board")
    plain = b.find("plain")
    objects2.add(plain, "circle", x=X0, y=0, radius=3, width=0.254, layer=21)
    objects2.add(plain, "wire", x1=X0 - 5, y1=40, x2=X0 + 5, y2=40, width=0.254, layer=21)
    p = objects2.add(plain, "polygon", width=0.254, layer=21)
    for x, y in ((X0 - 5, 60), (X0 + 5, 60), (X0 + 5, 70), (X0 - 5, 70)):
        objects2.add(p, "vertex", x=x, y=y)
    probes = [
        (PART,) + PARTAT + (["Restore Position", "Fanout Device", "New Group", "Open Footprint",
                             "Copy Footprint to Library"],),
        ("GND wire",) + objects.WIRE + (["Convert To Polygon", "Dimension", "Fanout Signal"],),
        ("circle", X0 + 3, 0, ["Dimension"]),
        ("plain wire", X0 + 2, 40, ["Convert To Polygon", "Dimension"]),
        ("plain polygon", X0 + 5, 65, ["Convert To Wires", "Dimension", "Delete: Polygon"]),
    ]
    return t, probes


def schematic():
    t, _ = objects2.schematic()
    sheet = t.getroot().find("drawing/schematic/sheets")[0]
    inst = objects2.part(sheet)
    probes = [
        (inst.get("part"), float(inst.get("x")), float(inst.get("y")),
         ["Breakout Pins", "Restore Position", "New Group", "Open Symbol", "Open Device",
          "Copy Symbol to Library", "Copy Device to Library"]),
        (NET,) + NETAT + (["Convert To Polygon", "Dimension", "Make Bus"],),
        ("bus", X0, -20, ["Breakout Bus", "Net", "Dimension"]),
    ]
    return t, probes


def capture(win):
    """One Eagle per entry, so that no command or dialog of one entry is
    left for the next."""
    drawing, title = objects.WINDOWS[win]
    d = os.path.join(OUT, win)
    only = os.environ.get("CTX_ONLY")
    if os.path.isdir(d) and not only:
        shutil.rmtree(d)
    os.makedirs(d, exist_ok=True)
    t, probes = board() if win == "brd" else schematic()
    ext = os.path.splitext(drawing)[1]
    index = []
    n = 0
    for label, x, y, entries in probes:
        for e in entries:
            p = "p%02d" % n
            n += 1
            index.append((p, label, x, y, e))
            if only and e not in only.split(","):
                continue
            pd = os.path.join(d, p)
            if os.path.isdir(pd):
                shutil.rmtree(pd)
            os.makedirs(pd)
            path = os.path.join(pd, drawing)
            t.write(path, encoding="utf-8", xml_declaration=True)
            out = os.path.join(pd, "out" + ext).replace("\\", "/")
            cx = "0.62" if e == "Dimension" else "0.5"
            spec = "MenuItem:" + e
            steps = ["wait " + title, "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000",
                     CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800",
                     CMDLINE, "type WINDOW 8;", "key enter", "sleep 1000",
                     CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1200", "mark",
                     "mouse rclick largest:Custom 0.5 0.5", "sleep 800", "menudump menu.txt",
                     "menuclick " + spec, "sleep 2500", "windows", "popupsnap popup",
                     "trynew", "dump new.txt", "snap new.png",
                     "wait " + title, "closenew opened.txt",
                     "dump after.txt", "snap after.png",
                     "mouse click largest:Custom %s 0.5" % cx, "sleep 1500", "windows",
                     "trynew", "dump click-new.txt", "snap click-new.png",
                     "wait " + title, "closenew click-opened.txt",
                     "dump click.txt", "snap click.png",
                     "mouse click largest:Custom 0.3 0.3", "sleep 1000", "dump click2.txt",
                     "trynew", "dump click2-new.txt", "wait " + title, "closenew click2-opened.txt",
                     CMDLINE, "key up", "sleep 300", "dump hist.txt", "key esc", "sleep 300",
                     CMDLINE, "type WRITE @%s;" % out, "key enter", "sleep 1500",
                     "trynew", "dump write-new.txt", "wait " + title, "closenew write-opened.txt"]
            sf = os.path.join(pd, "steps.txt")
            open(sf, "w").write("\n".join(steps) + "\n")
            r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", pd, "-timeout", "300s", "--", path],
                               capture_output=True, text=True)
            open(os.path.join(pd, "run.log"), "w").write(r.stdout + r.stderr)
            print(win, p, label, e, "rc", r.returncode, flush=True)
    json.dump(index, open(os.path.join(d, "index.json"), "w"))


def edits(dump):
    """The Edit controls' texts of a dump."""
    if not os.path.exists(dump):
        return []
    return re.findall(r'^Edit "[^"]*" value="([^"]*)"', open(dump, encoding="utf-8", errors="replace").read(), re.M)


def report():
    import difflib
    import tools

    def rd(f):
        return open(f, encoding="utf-8", errors="replace").read().strip().replace("\n", " | ") if os.path.exists(f) else ""

    def texts(f):
        if not os.path.exists(f):
            return []
        return [a + ("=" + b if b else "") for a, b in re.findall(
            r'^(?:Text|Button|CheckBox|RadioButton|Edit|ComboBox) "([^"]*)"(?: value="([^"]*)")?',
            open(f, encoding="utf-8", errors="replace").read(), re.M) if a or b]

    out = ["# Eagle 9.6.1 context menu entries clicked (tools/refharness/uisteps/ctxactions.py)", ""]
    for win in objects.WINDOWS:
        p = os.path.join(OUT, win, "index.json")
        if not os.path.exists(p):
            continue
        drawing = objects.WINDOWS[win][0]
        ext = os.path.splitext(drawing)[1]
        out += ["## " + win, ""]
        for tag, label, x, y, e in json.load(open(p)):
            b = os.path.join(OUT, win, tag)
            out.append("### %s %s: %s" % (tag, label, e))
            for k in ("opened", "click-opened", "click2-opened", "write-opened"):
                if rd(os.path.join(b, k + ".txt")):
                    out.append("- %s: %s; %s" % (k, rd(os.path.join(b, k + ".txt")),
                                                  texts(os.path.join(b, k.replace("opened", "new") + ".txt"))[:30]))
            for k in ("after", "click", "click2"):
                out.append("- status %s: %r" % (k, tools.status(os.path.join(b, k + ".txt"))[0]))
            out.append("- history: %s" % re.findall(r'^Edit "" value="([^"]*)"', rd(os.path.join(b, "hist.txt")).replace(" | ", "\n"), re.M))
            src, res = os.path.join(b, drawing), os.path.join(b, "out" + ext)
            if os.path.exists(res):
                a = [l.strip() for l in open(src, encoding="utf-8").read().replace("/>", " />").splitlines()]
                c = [l.strip() for l in open(res, encoding="utf-8").read().replace("/>", " />").splitlines()]
                d = [l for l in difflib.unified_diff(a, c, lineterm="", n=0) if not l.startswith(("---", "+++", "@@"))]
                out.append("- file: %d lines differ" % len(d))
                out += ["    " + l for l in d[:30]]
            out.append("")
    open(os.path.join(OUT, "ctxactions.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


def capture_msg():
    """The message windows titled "Eagle" some entries open (their text,
    then Enter for the converting ones, Esc for the copying one), and
    Restore Position clicked on a part whose name was moved."""
    drawing, title = objects.WINDOWS["brd"]
    d = os.path.join(OUT, "msg")
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    t, _ = board()
    plain = t.getroot().find("drawing/board/plain")
    loop = [(X0 - 5, 80), (X0 + 5, 80), (X0 + 5, 90), (X0 - 5, 90)]
    for i in range(4):
        (x1, y1), (x2, y2) = loop[i], loop[(i + 1) % 4]
        objects2.add(plain, "wire", x1=x1, y1=y1, x2=x2, y2=y2, width=0.254, layer=21)
    probes = [("loop", X0, 80, "Convert To Polygon", "enter", None),
              ("plain wire", X0 + 2, 40, "Convert To Polygon", "enter", None),
              ("plain polygon", X0 + 5, 65, "Convert To Wires", "enter", None),
              (PART,) + PARTAT + ("Copy Footprint to Library", "esc", None),
              (PART,) + PARTAT + ("Restore Position", None, MOVED)]
    for n, (label, x, y, e, answer, then) in enumerate(probes):
        p = "m%02d" % n
        pd = os.path.join(d, p)
        os.makedirs(pd)
        path = os.path.join(pd, drawing)
        t.write(path, encoding="utf-8", xml_declaration=True)
        out = os.path.join(pd, "out.brd").replace("\\", "/")
        steps = ["wait " + title, "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000",
                 CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800",
                 CMDLINE, "type WINDOW 8;", "key enter", "sleep 1000",
                 CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1200", "mark",
                 "mouse rclick largest:Custom 0.5 0.5", "sleep 800", "menudump menu.txt",
                 "menuclick MenuItem:" + e, "sleep 2500", "windows"]
        if answer:
            steps += ["trynew", "wait Eagle", "dump msg.txt", "snap msg.png", "key " + answer, "sleep 1500",
                      "windows", "wait " + title, "closenew opened.txt"]
        steps += ["dump after.txt", "snap after.png"]
        if then:
            steps += [CMDLINE, "type (%gmm %gmm);" % then, "key enter", "sleep 1500", "windows",
                      "trynew", "dump then-new.txt", "snap then-new.png", "wait " + title, "closenew then-opened.txt",
                      "dump then.txt", "snap then.png"]
        steps += ["key esc", "sleep 300", CMDLINE, "type WRITE @%s;" % out, "key enter", "sleep 1500",
                  "trynew", "dump write-new.txt", "wait " + title, "closenew write-opened.txt"]
        sf = os.path.join(pd, "steps.txt")
        open(sf, "w").write("\n".join(steps) + "\n")
        r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", pd, "-timeout", "300s", "--", path],
                           capture_output=True, text=True)
        open(os.path.join(pd, "run.log"), "w").write(r.stdout + r.stderr)
        print("msg", p, label, e, "rc", r.returncode, flush=True)


def capture_cmds():
    """The commands behind some entries, typed alone and then clicked on an
    object: their prompts, dialogs (contents) and the drawing written."""
    d = os.path.join(OUT, "cmds")
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    ts, _ = objects2.schematic()
    sheet = ts.getroot().find("drawing/schematic/sheets")[0]
    bus = sheet.find("busses")[-1]
    bus.set("name", "D[0..3]")
    inst = objects2.part(sheet)
    ix, iy = float(inst.get("x")), float(inst.get("y"))
    tb, _ = board()
    cases = [
        ("sch", "NETBREAKOUT", [(ix, iy), (ix + 20, iy)]),
        ("sch", "BREAKOUTSNG", [(X0, -20), (X0 + 10, -10)]),
        ("sch", "BREAKOUTSEL", [(X0, -20), (X0 + 10, -10)]),
        ("sch", "GROUP (0 30) (40 30) (40 50) (0 50) (>0 30); BUSFROMSEL", [(X0 + 10, 10), (X0 + 20, 10)]),
        ("brd", "REROUTE", [PARTAT, objects.WIRE]),
    ]
    for n, (win, cmd, clicks) in enumerate(cases):
        drawing, title = objects.WINDOWS[win]
        p = "c%02d" % n
        pd = os.path.join(d, p)
        os.makedirs(pd)
        path = os.path.join(pd, drawing)
        (ts if win == "sch" else tb).write(path, encoding="utf-8", xml_declaration=True)
        out = os.path.join(pd, "out" + os.path.splitext(drawing)[1]).replace("\\", "/")
        steps = ["wait " + title, "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000",
                 CMDLINE, "type WINDOW FIT;", "key enter", "sleep 1000", "mark",
                 CMDLINE, "type " + cmd, "key enter", "sleep 2500", "windows",
                 "trynew", "dump typed-new.txt", "snap typed-new.png", "wait " + title, "closenew typed-opened.txt",
                 "dump typed.txt", "snap typed.png"]
        for k, (x, y) in enumerate(clicks):
            steps += [CMDLINE, "type (%gmm %gmm);" % (x, y), "key enter", "sleep 2000", "windows",
                      "trynew", "dump k%d-new.txt" % k, "snap k%d-new.png" % k, "wait " + title,
                      "closenew k%d-opened.txt" % k, "dump k%d.txt" % k, "snap k%d.png" % k]
        steps += ["key esc", "sleep 300", CMDLINE, "type WRITE @%s;" % out, "key enter", "sleep 1500",
                  "trynew", "dump write-new.txt", "wait " + title, "closenew write-opened.txt"]
        sf = os.path.join(pd, "steps.txt")
        open(sf, "w").write("\n".join(steps) + "\n")
        r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", pd, "-timeout", "300s", "--", path],
                           capture_output=True, text=True)
        open(os.path.join(pd, "run.log"), "w").write(r.stdout + r.stderr)
        print("cmds", p, cmd, "rc", r.returncode, flush=True)


def capture_keys():
    """Entries a posted click does not take (the menu stays open and Eagle
    shows GROUP's prompt): chosen with Down and Enter instead."""
    d = os.path.join(OUT, "keys" + ("-sub" if os.environ.get("CTX_SUB") else ""))
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    tb, _ = board()
    plain = tb.getroot().find("drawing/board/plain")
    loop = [(X0 - 5, 80), (X0 + 5, 80), (X0 + 5, 90), (X0 - 5, 90)]
    for i in range(4):
        (x1, y1), (x2, y2) = loop[i], loop[(i + 1) % 4]
        objects2.add(plain, "wire", x1=x1, y1=y1, x2=x2, y2=y2, width=0.254, layer=21)
    ts, _ = objects2.schematic()
    sheet = ts.getroot().find("drawing/schematic/sheets")[0]
    sheet.find("busses")[-1].set("name", "D[0..3]")
    inst = objects2.part(sheet)
    ix, iy = float(inst.get("x")), float(inst.get("y"))
    # (window, object, x, y, entry, Down count from the menu's top).
    probes = [("brd", "loop", X0, 80, "Convert To Polygon", 1),
              ("brd", "plain polygon", X0 + 5, 65, "Convert To Wires", 1),
              ("sch", inst.get("part"), ix, iy, "Breakout Pins", 11),
              ("sch", "bus", X0, -20, "Breakout Bus", 1),
              ("sch", NET) + NETAT + ("Convert To Polygon", 1)]
    for n, (win, label, x, y, e, downs) in enumerate(probes):
        drawing, title = objects.WINDOWS[win]
        p = "k%02d" % n
        pd = os.path.join(d, p)
        os.makedirs(pd)
        path = os.path.join(pd, drawing)
        (tb if win == "brd" else ts).write(path, encoding="utf-8", xml_declaration=True)
        out = os.path.join(pd, "out" + os.path.splitext(drawing)[1]).replace("\\", "/")
        steps = ["wait " + title, "activate", CMDLINE, "type GRID MM;", "key enter", "sleep 1000",
                 CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800",
                 CMDLINE, "type WINDOW 8;", "key enter", "sleep 1000",
                 CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1200", "mark",
                 "mouse rclick largest:Custom 0.5 0.5", "sleep 800", "menudump menu.txt"]
        steps += ["key down"] * downs
        if os.environ.get("CTX_SUB"):
            steps += ["sleep 300", "key right", "sleep 1000", "menudump sub.txt", "popupsnap sub",
                      "key esc", "key esc", "key esc", "sleep 300", CMDLINE, "type QUIT;", "key enter"]
            sf = os.path.join(pd, "steps.txt")
            open(sf, "w").write(chr(10).join(steps) + chr(10))
            r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", pd, "-timeout", "120s", "--", path],
                               capture_output=True, text=True)
            open(os.path.join(pd, "run.log"), "w").write(r.stdout + r.stderr)
            print("sub", p, label, e, "rc", r.returncode, flush=True)
            continue
        steps += ["sleep 300", "menudump menu2.txt", "key enter", "sleep 2500", "windows",
                  "trynew", "dump new.txt", "snap new.png", "wait " + title, "closenew opened.txt",
                  "dump after.txt", "snap after.png",
                  "mouse click largest:Custom 0.62 0.5", "sleep 1500", "windows",
                  "trynew", "dump click-new.txt", "snap click-new.png", "wait " + title, "closenew click-opened.txt",
                  "dump click.txt", "snap click.png",
                  "key esc", "sleep 300", CMDLINE, "type WRITE @%s;" % out, "key enter", "sleep 1500",
                  "trynew", "dump write-new.txt", "wait " + title, "closenew write-opened.txt"]
        sf = os.path.join(pd, "steps.txt")
        open(sf, "w").write("\n".join(steps) + "\n")
        r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", pd, "-timeout", "300s", "--", path],
                           capture_output=True, text=True)
        open(os.path.join(pd, "run.log"), "w").write(r.stdout + r.stderr)
        print("keys", p, label, e, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    for a in sys.argv[1:] or ["brd", "sch", "report"]:
        if a == "report":
            report()
        elif a == "msg":
            capture_msg()
        elif a == "cmds":
            capture_cmds()
        elif a == "keys":
            capture_keys()
        else:
            capture(a)
