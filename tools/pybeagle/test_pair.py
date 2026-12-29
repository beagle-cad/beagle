"""The pair rebuilt from scratch through the UI, as a user would do it.

Starting with File > New > Schematic, the test places every part of
the pair's schematic (testfix.py) from the ADD browser (rotating with the right button and
mirroring with the middle one), names them and sets their values with the
NAME and VALUE dialogs, invokes the power gates, draws every net wire with
NET, names the nets and places the labels, and draws the frame. Then
BOARD makes the board; each element is moved to its place (as in the
original board) with MOVE, the restrict areas are drawn with POLYGON, the
board is routed with the autorouter's dialogs and the CAM processor writes
the Gerber files.

Everything is done with real Windows clicks in Beagle's windows (each
drawing, dialog and menu a desktop window of its own, on the hidden
desktop). The command line is used only where an Eagle user types too:
GRID, WINDOW and the file name to save under.

The result is checked against the original files: the parts (library,
device, position, rotation, value), the netlist, the net names and labels
of the schematic, and the board's elements and signals.

    python test_pair.py            (bin/beagle.exe, about 15 minutes)
    set BEAGLE_EXE=...             (another build)
    set BEAGLE_PAIR_OUT=dir        (screenshots of each step)

The parts' libraries are the ones embedded in the original schematic,
written as library files for the library path (test input only).
"""

import os
import re
import shutil
import sys
import tempfile
import time
import unittest
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, BeagleError, REPO  # noqa: E402
import testfix  # noqa: E402
from testfix import NAME  # noqa: E402

SRC = os.path.join(REPO, "testdata", "parity", "base")
SCH = testfix.path(os.path.join(SRC, "{base}.sch"))
BRD = testfix.path(os.path.join(SRC, "{base}.brd"))


# --- the original ------------------------------------------------------------

def export_libraries(sch, outdir):
    """Write the libraries embedded in a schematic as library files."""
    root = ET.parse(sch).getroot()
    d = root.find("drawing")
    for lib in d.find("schematic/libraries"):
        e = ET.Element("eagle", version=root.get("version"))
        dd = ET.SubElement(e, "drawing")
        for tag in ("settings", "grid", "layers"):
            dd.append(d.find(tag))
        out = ET.SubElement(dd, "library")
        for c in lib:
            out.append(c)
        ET.ElementTree(e).write(os.path.join(outdir, lib.get("name") + ".lbr"),
                                encoding="utf-8", xml_declaration=True)


def rotation(rot):
    """'MR90' -> (mirror, angle)."""
    rot = rot or "R0"
    mirror = rot.startswith("M")
    return mirror, int(float(rot.lstrip("MSR") or 0)) % 360


def num(v):
    return round(float(v), 4)


class Schematic(object):
    """The parts, instances, nets and frame of a schematic file."""

    def __init__(self, path):
        root = ET.parse(path).getroot()
        s = root.find("drawing/schematic")
        libs = {}
        for l in s.find("libraries"):
            libs[l.get("name")] = l
        self.parts = {}
        for p in s.find("parts"):
            ds = libs[p.get("library")].find("devicesets/deviceset[@name='%s']" % p.get("deviceset"))
            dev = ds.find("devices/device[@name='%s']" % p.get("device"))
            self.parts[p.get("name")] = {
                "library": p.get("library"), "deviceset": p.get("deviceset"), "device": p.get("device"),
                "technology": p.get("technology") or "", "value": p.get("value"),
                "package": dev.get("package") or "",
                "gates": [g.get("name") for g in ds.find("gates")],
                "addlevels": dict((g.get("name"), g.get("addlevel") or "next") for g in ds.find("gates")),
            }
        self.classes = []
        for c in s.find("classes"):
            self.classes.append({
                "number": int(c.get("number")), "name": c.get("name"),
                "width": num(c.get("width") or 0), "drill": num(c.get("drill") or 0),
                "clearances": dict((int(x.get("class")), num(x.get("value"))) for x in c.findall("clearance")),
            })
        sh = s.find("sheets")[0]
        self.net_classes = dict((n.get("name"), int(n.get("class") or 0)) for n in sh.find("nets"))
        self.instances = []
        for i in sh.find("instances"):
            self.instances.append({"part": i.get("part"), "gate": i.get("gate"), "x": num(i.get("x")),
                                   "y": num(i.get("y")), "rot": rotation(i.get("rot"))})
        self.segments = []
        for n in sh.find("nets"):
            for seg in n:
                self.segments.append({
                    "net": n.get("name"),
                    "wires": [(num(w.get("x1")), num(w.get("y1")), num(w.get("x2")), num(w.get("y2")))
                              for w in seg.findall("wire")],
                    "labels": [(num(l.get("x")), num(l.get("y")), rotation(l.get("rot")))
                               for l in seg.findall("label")],
                    "pins": [(r.get("part"), r.get("gate"), r.get("pin")) for r in seg.findall("pinref")],
                })
        self.lines = [(num(w.get("x1")), num(w.get("y1")), num(w.get("x2")), num(w.get("y2")),
                       int(w.get("layer")), w.get("style") or "continuous")
                      for w in sh.find("plain").findall("wire")]
        self.texts = [(num(t.get("x")), num(t.get("y")), int(t.get("layer")), t.text)
                      for t in sh.find("plain").findall("text")]

    def netlist(self):
        """Each net as a set of (part, gate, pin), by net name."""
        nets = {}
        for seg in self.segments:
            nets.setdefault(seg["net"], set()).update(seg["pins"])
        return nets


class Board(object):
    """The elements, signals and drawn objects of a board file."""

    def __init__(self, path):
        root = ET.parse(path).getroot()
        b = root.find("drawing/board")
        self.elements = {}
        for e in b.find("elements"):
            self.elements[e.get("name")] = {"x": num(e.get("x")), "y": num(e.get("y")),
                                            "rot": rotation(e.get("rot")), "package": e.get("package"),
                                            "value": e.get("value")}
        self.signals = {}
        self.wires = 0
        self.vias = 0
        for s in b.find("signals"):
            self.signals[s.get("name")] = set((c.get("element"), c.get("pad")) for c in s.findall("contactref"))
            self.wires += len([w for w in s.findall("wire") if int(w.get("layer")) in (1, 16)])
            self.vias += len(s.findall("via"))
        self.polygons = [(int(p.get("layer")), [(num(v.get("x")), num(v.get("y"))) for v in p.findall("vertex")])
                         for p in b.find("plain").findall("polygon")]
        self.texts = [(num(t.get("x")), num(t.get("y")), int(t.get("layer")), t.text)
                      for t in b.find("plain").findall("text")]


def device_name(p):
    """A part's full device name, as the ADD browser lists it."""
    ds = p["deviceset"].replace("*", p["technology"])
    if "?" in ds:
        return ds.replace("?", p["device"])
    return ds + p["device"]


def item_label(p):
    label = device_name(p)
    if p["package"]:
        label += "   (" + p["package"] + ")"
    return label


def name_order(name):
    """Parts in the order of their names' numbers (R1, R2, ..., R10), so
    that ADD's automatic names mostly are the original ones."""
    head = name.rstrip("0123456789")
    tail = name[len(head):]
    return (head, int(tail) if tail else 0)


def wire_paths(seg, pins):
    """The order to draw a segment's wires in: each starts where the drawn
    ones (or a pin) are, so it joins them. Returns [(a, b)]."""
    wires = [((x1, y1), (x2, y2)) for x1, y1, x2, y2 in seg["wires"]]
    done = []
    reached = set()
    # Start at a pin of the segment (or anywhere).
    for a, b in wires:
        for p in (a, b):
            if p in pins:
                reached.add(p)
    if not reached and wires:
        reached.add(wires[0][0])
    left = list(wires)
    while left:
        for i, (a, b) in enumerate(left):
            if a in reached or b in reached:
                if b in reached and a not in reached:
                    a, b = b, a
                done.append((a, b))
                reached.update((a, b))
                del left[i]
                break
        else:
            # Not connected to what is drawn (a segment joined by a wire
            # crossing): start anew.
            a, b = left.pop(0)
            done.append((a, b))
            reached.update((a, b))
    return done


def on_wire(p, w):
    """Whether p lies on the wire w ((a, b)), ends included."""
    (x1, y1), (x2, y2) = w
    x, y = p
    if abs((x2 - x1) * (y - y1) - (y2 - y1) * (x - x1)) > 1e-6:
        return False
    return min(x1, x2) - 1e-6 <= x <= max(x1, x2) + 1e-6 and min(y1, y2) - 1e-6 <= y <= max(y1, y2) + 1e-6


# --- driving the UI ----------------------------------------------------------

class UI(object):
    """Real clicks in one drawing window."""

    def __init__(self, test, b, number):
        self.t = test
        self.b = b
        self.number = number

    def state(self):
        for w in self.b.state()["windows"]:
            if w["number"] == self.number:
                if w.get("question") and not getattr(self, "expect_question", False) and not getattr(self, "answering", False):
                    # A Warning nobody expected (the harness would end the
                    # run): say what it asks.
                    self.b.screenshot(os.path.join(self.t.out, "warning.png"))
                    self.t.fail("unexpected Warning: %s" % w["question"])
                return w
        self.t.fail("window %d is gone" % self.number)

    @property
    def title(self):
        return self.state()["title"]

    def front(self):
        z = self.b.zorder()
        if not (z and z[0]["title"].startswith(self.title)):
            self.b.front(window=self.number)
            self.b.wait(3)

    def check(self, what):
        """No error box or message after a step."""
        st = self.state()
        if "Error" in (st.get("dialogs") or []) or st.get("error"):
            self.b.screenshot(os.path.join(self.t.out, "error.png"))
            self.t.fail("%s: %s" % (what, st.get("error") or st.get("status")))
        return st

    # --- the mouse ---

    def screen_point(self, x, y):
        """The screen pixel of a drawing point (mm), zooming in until a grid
        step is at least 6 pixels (the grid snaps a click to the nearest
        point), and scrolling the view there when it is not on the canvas
        (WINDOW does not end the active command)."""
        p = self.b.to_screen(x, y, window=self.number)
        grid = self.state()["grid_mm"]
        for _ in range(6):
            if p["scale"] * grid >= 6:
                break
            self.command("WINDOW 4")
            self.command("WINDOW (%gmm %gmm)" % (x, y))
            p = self.b.to_screen(x, y, window=self.number)
        if not p["inside"]:
            self.command("WINDOW (%gmm %gmm)" % (x, y))
            p = self.b.to_screen(x, y, window=self.number)
            self.t.assertTrue(p["inside"], "(%g %g) is not on the canvas after WINDOW" % (x, y))
        return p["x"], p["y"]

    def click(self, x, y, button="l", frames=2):
        sx, sy = self.screen_point(x, y)
        self.b.native_click(x=sx, y=sy, button=button)
        self.b.wait(frames)
        self.state()  # (fails on an unexpected Warning)

    def answer_select(self, x, y, want):
        """Answer Eagle's selection question if the last click asked it
        ("Select 'Net: N$3'? (left=yes, right=next, ESC=cancel)", with
        several objects there): right clicks until the object whose name
        starts with want is offered, then a left click takes it."""
        for _ in range(12):
            p = self.state().get("prompt", "")
            if not p.startswith("Select '"):
                return
            if p.startswith("Select '" + want):
                self.click(x, y)
                return
            self.click(x, y, "r")
        self.t.fail("the selection question never offered %s at (%g %g)" % (want, x, y))

    def button(self, name, frames=3):
        """A button of this window (palette, toolbar, menu)."""
        self.b.native_click(name + "@" + self.title)
        self.b.wait(frames)

    def tool(self, name):
        """A palette button; from the palette's extension when the window is
        too low to show it."""
        title = self.title
        names = set(x["name"] for x in self.b.buttons() if x["window"] == title)
        if name in names:
            self.button(name)
        else:
            self.t.assertIn("palette:more", names, "no palette button %s" % name)
            self.button("palette:more", 5)
            pops = [w for w in self.b.windows() if w["popup"]]
            self.b.native_click(name + "@" + pops[-1]["name"])
            self.b.wait(3)
        st = self.state()
        self.t.assertEqual(st["command"], name, "the %s button did not start %s (dialogs %s, prompt %r, error %r, status %r)" % (
            name, name, st.get("dialogs"), st.get("prompt"), st.get("error"), st.get("status")))

    # --- the keyboard ---

    def command(self, text):
        """Type a command into the command line."""
        self.button("field:Command", 2)
        self.b.type(text)
        self.b.key("enter")
        self.b.wait(3)
        self.check(text)

    # --- dialogs ---

    def dialog(self, name, timeout=10):
        deadline = time.time() + timeout
        while time.time() < deadline:
            if name in (self.state().get("dialogs") or []):
                return
            self.b.wait(2)
        st = self.state()
        self.t.fail("the %s dialog did not open (prompt %r, dialogs %r, command %r)" % (
            name, st.get("prompt"), st.get("dialogs"), st.get("command")))

    def closed(self, name, timeout=10):
        deadline = time.time() + timeout
        while time.time() < deadline:
            if name not in (self.state().get("dialogs") or []):
                return
            self.b.wait(2)
        self.t.fail("the %s dialog did not close" % name)

    def prompt(self, title, text, label=None):
        """Type into the Name/Value dialog (its old text is selected) and
        click OK; a question that follows is answered with its first
        option. label: tick or untick a net's "Place label"."""
        self.dialog(title)
        for i, line in enumerate(text.split("\n")):
            if i:
                self.b.key("shift+enter")  # a new line (TEXT)
            self.b.type(line)
        # The name first: clicking the box takes the keyboard from the field.
        if label is not None:
            for x in self.b.buttons():
                if x["window"] == title and x["name"] == "check:Place label" and x["open"] != label:
                    self.b.native_click("check:Place label@" + title)
                    self.b.wait(3)
        self.b.native_click("dlg:OK@" + title)
        self.b.wait(3)
        self.answering = True  # (a question may follow: answered next)
        try:
            self.closed(title)
        finally:
            self.answering = False
        self.answer()

    def answer(self, choice=None):
        """Answer a question, if one is open (by button label or the first
        button)."""
        self.answering = True
        try:
            st = self.state()
        finally:
            self.answering = False
        if "Warning" not in (st.get("dialogs") or []):
            return None
        names = [x["name"] for x in sorted(self.b.buttons(), key=lambda x: x["x"])
                 if x["window"] == "Warning" and x["name"].startswith("dlg:")]
        pick = "dlg:" + choice if choice else names[0]
        self.b.native_click(pick + "@Warning")
        self.b.wait(3)
        return pick


# --- the test ----------------------------------------------------------------

class PairRebuild(unittest.TestCase):

    @classmethod
    def setUpClass(cls):
        cls.out = os.environ.get("BEAGLE_PAIR_OUT") or tempfile.mkdtemp(prefix="beagle-pair-")
        cls.work = tempfile.mkdtemp(prefix="beagle-pair-work-")
        cls.lbr = os.path.join(cls.work, "lbr")
        os.makedirs(cls.lbr)
        export_libraries(SCH, cls.lbr)
        cls.sch = Schematic(SCH)
        cls.brd = Board(BRD)
        print("screenshots in", cls.out)

    def shot(self, b, name, ui=None):
        b.screenshot(os.path.join(self.out, name + "-screen.png"))
        if ui:
            ui.button("tb:ZOOMFIT")
            b.canvas(os.path.join(self.out, name + ".png"), window=ui.number)

    def test_rebuild(self):
        b = Beagle.launch([], single=False, exe=os.environ.get("BEAGLE_EXE"), libpath=[self.lbr],
                          invisible=False)
        self.addCleanup(b.close)
        b.wait(5)
        sch = os.path.join(self.work, NAME + ".sch")

        # 1. A new schematic, from the Control Panel's File menu.
        for n in ("menu:File", "menu:New", "item:Schematic"):
            b.native_click(n)
            b.wait(5)
        wins = [w for w in b.state()["windows"] or [] if w.get("kind") == "schematic"]
        self.assertEqual(len(wins), 1, "File > New > Schematic opened no schematic")
        ui = UI(self, b, wins[0]["number"])
        ui.front()
        ui.command("GRID INCH 0.1")
        ui.command("WINDOW (-20mm -70mm) (285mm 125mm)")

        self.add_parts(ui)
        self.shot(b, "1-parts", ui)
        self.invoke_gates(ui)
        self.draw_nets(ui)
        self.shot(b, "2-nets", ui)
        self.name_nets(ui)
        self.set_classes(ui)
        self.place_labels(ui)
        self.draw_frame(ui)
        self.shot(b, "3-schematic", ui)
        ui.command("WRITE '%s'" % sch)
        self.assertTrue(os.path.exists(sch), "the schematic was not written")
        self.check_schematic(sch)

        # 2. The board.
        board = self.make_board(ui)
        self.delete_default_outline(board)
        self.place_elements(board)
        self.draw_restricts(board)
        self.place_texts(board, self.brd.texts)
        board.button("tb:SAVE")
        board.check("saving the board")
        brd = os.path.join(self.work, NAME + ".brd")
        self.shot(b, "4-placed", board)
        self.check_board(brd)
        problems = []
        percent = self.autoroute(board)
        if percent < 100:
            problems.append("routing finished at %.1f%%" % percent)
        board.button("tb:SAVE")
        board.check("saving the routed board")
        self.shot(b, "5-routed", board)
        routed = Board(brd)
        self.assertGreater(routed.wires, 0, "the autorouter put no tracks on the board")
        self.cam(board)
        if problems:
            print("\n".join(problems))

    # --- the schematic ---

    def add_parts(self, ui):
        """Each part from the ADD browser: search, pick, OK, place its
        gates (rotated and mirrored), then NAME and VALUE it."""
        b = ui.b
        by_part = {}
        for i in self.sch.instances:
            by_part.setdefault(i["part"], {})[i["gate"]] = i
        first = True
        for name in sorted(self.sch.parts, key=name_order):
            p = self.sch.parts[name]
            insts = [by_part[name][g] for g in p["gates"]
                     if g in by_part[name] and p["addlevels"][g] in ("next", "must", "always")]
            self.assertTrue(insts, "%s has no gate ADD places" % name)
            ui.tool("ADD")
            ui.dialog("ADD")
            self.wait_libraries(b)
            b.native_click("field:Search@ADD")
            b.type(device_name(p))
            b.wait(5)
            label = item_label(p)
            items = [x for x in b.buttons() if x["window"] == "ADD" and x["name"] == "item:" + label]
            self.assertTrue(items, "searching %s does not list %r: %s" % (
                device_name(p), label, [x["name"] for x in b.buttons() if x["window"] == "ADD"]))
            b.native_click("item:%s@ADD" % label)
            b.wait(3)
            b.native_click("dlg:OK@ADD")
            b.wait(3)
            ui.closed("ADD")
            mirror, angle = False, 0
            for inst in insts:
                want_m, want_a = inst["rot"]
                while angle != want_a:
                    ui.click(inst["x"], inst["y"], "r")
                    angle = (angle + 90) % 360
                if mirror != want_m:
                    ui.click(inst["x"], inst["y"], "m")
                    mirror = want_m
                ui.click(inst["x"], inst["y"])
                ui.check("placing %s %s" % (name, inst["gate"]))
            if first:
                # Esc goes back to the browser, and Esc there ends ADD (as
                # in Eagle).
                b.key("esc")
                b.wait(5)
                self.assertIn("ADD", ui.state().get("dialogs") or [], "Esc after placing did not go back to ADD")
                b.key("esc")
                b.wait(5)
                st = ui.state()
                self.assertNotIn("ADD", st.get("dialogs") or [])
                self.assertEqual(st["command"], "", "Esc in the ADD browser did not end ADD")
                first = False
            got = b.properties_at(insts[0]["x"], insts[0]["y"], window=ui.number)
            props = dict((x["name"], x["value"]) for x in got["properties"])
            # (Eagle adds a managed library's version: "rcl (Version 11)".)
            lib = re.sub(r" \(Version \d+\)$", "", props.get("Library", ""))
            self.assertEqual(lib, p["library"], "%s: %s" % (name, props))
            # Other parts may lie within Eagle's select radius of the
            # click: the question offers them in turn.
            this = "Part: %s," % props.get("Name")
            if props.get("Name") != name:
                ui.tool("NAME")
                ui.click(insts[0]["x"], insts[0]["y"])
                ui.answer_select(insts[0]["x"], insts[0]["y"], this)
                ui.prompt("Name", name)
                ui.check("naming %s" % name)
                this = "Part: %s," % name
            if p["value"] is not None and props.get("Value") != p["value"]:
                ui.tool("VALUE")
                ui.expect_question = True  # (a value of a device without one)
                ui.click(insts[0]["x"], insts[0]["y"])
                ui.answer_select(insts[0]["x"], insts[0]["y"], this)
                ui.expect_question = False
                ui.answer("Yes")
                ui.prompt("Value", p["value"])
                ui.check("the value of %s" % name)

    def wait_libraries(self, b):
        """The ADD browser lists every library (they are read in the
        background)."""
        n = len(os.listdir(self.lbr))
        for _ in range(100):
            if len([x for x in b.buttons() if x["window"] == "ADD" and x["name"].startswith("tree:")]) >= n:
                return
            b.wait(5)
        self.fail("the ADD browser does not list the %d libraries" % n)

    def invoke_gates(self, ui):
        """The power gates (addlevel request) with INVOKE: click a placed
        gate, choose the gate in the Invoke dialog, click where it goes."""
        placed = {}
        for i in self.sch.instances:
            p = self.sch.parts[i["part"]]
            if p["addlevels"][i["gate"]] in ("next", "must", "always"):
                placed.setdefault(i["part"], i)
        for i in self.sch.instances:
            p = self.sch.parts[i["part"]]
            if p["addlevels"][i["gate"]] not in ("request", "can"):
                continue
            ui.tool("INVOKE")
            at = placed[i["part"]]
            ui.click(at["x"], at["y"])
            ui.dialog("Invoke")
            ui.b.native_click("item:%s@Invoke" % i["gate"])
            ui.b.wait(3)
            ui.b.native_click("dlg:OK@Invoke")
            ui.b.wait(3)
            ui.closed("Invoke")
            ui.click(i["x"], i["y"])
            ui.check("invoking %s %s" % (i["part"], i["gate"]))

    def pin_points(self, ui):
        pts = set()
        for name in self.sch.parts:
            for p in ui.b.pins(name, window=ui.number) or []:  # (a frame, a hole: none)
                pts.add((num(p["x"]), num(p["y"])))
        return pts

    def draw_nets(self, ui):
        """Every wire with NET: click its start (a pin or a drawn wire),
        then its end; a click on a pin or wire ends the net, otherwise a
        second click on the same point does."""
        pins = self.pin_points(ui)
        drawn = []
        ui.tool("NET")
        for seg in self.sch.segments:
            for a, c in wire_paths(seg, pins):
                ui.click(*a)
                ui.click(*c)
                if c not in pins and not any(on_wire(c, w) for w in drawn):
                    ui.click(*c)
                drawn.append((a, c))
            ui.check("drawing net %s" % seg["net"])

    def net_at(self, ui, p):
        got = ui.b.properties_at(p[0], p[1], window=ui.number)
        props = dict((x["name"], x["value"]) for x in got["properties"])
        return got.get("title"), props.get("Name") or props.get("Net")

    def name_nets(self, ui):
        """NAME on each segment whose net has a name of its own (the
        others keep their N$ names). Joining a net of that name is
        confirmed."""
        for seg in self.sch.segments:
            if seg["net"].startswith("N$") or not seg["wires"]:
                continue  # (pins on pins: named by the supply pin)
            w = seg["wires"][0]
            mid = ((w[0] + w[2]) / 2, (w[1] + w[3]) / 2)
            title, cur = self.net_at(ui, mid)
            if cur == seg["net"]:
                continue
            ui.tool("NAME")
            ui.click(*mid)
            ui.answer_select(mid[0], mid[1], "Net: ")
            ui.prompt("Name", seg["net"], label=False)
            ui.check("naming net %s" % seg["net"])
            title, cur = self.net_at(ui, mid)
            self.assertEqual(cur, seg["net"], "NAME did not name the segment at %s" % (mid,))

    def set_classes(self, ui):
        """The net classes (width, drill, clearances between classes) with
        CLASS, and the nets' classes with CHANGE CLASS and a click on a
        wire of the net. (test_pair_gui.py does it with the Net classes
        dialog.)"""
        for c in self.sch.classes:
            own = c["clearances"].get(c["number"], 0)
            others = " ".join("%d:%gmm" % (k, v) for k, v in sorted(c["clearances"].items()) if k != c["number"])
            ui.command("CLASS %d '%s' %gmm %gmm %gmm %s" % (c["number"], c["name"], c["width"], own, c["drill"], others))
        ui.command("CLASS 0")
        names = dict((c["number"], c["name"]) for c in self.sch.classes)
        for seg in self.sch.segments:
            cls = self.sch.net_classes[seg["net"]]
            if cls == 0 or not seg["wires"]:
                continue
            w = seg["wires"][0]
            ui.command("CHANGE CLASS '%s'" % names[cls])
            ui.click((w[0] + w[2]) / 2, (w[1] + w[3]) / 2)
            ui.check("the class of %s" % seg["net"])

    def place_labels(self, ui):
        """LABEL: click the segment, rotate with the right button, click the
        place. LABEL's middle button selects the layer, so a mirrored label
        gets its orientation typed ("MR0", as Eagle's help says).
        (test_pair_gui.py uses MIRROR.)"""
        for seg in self.sch.segments:
            for (x, y, (m, angle)) in seg["labels"]:
                # The wire the label is next to.
                w = min(seg["wires"], key=lambda w: min(abs(w[0] - x) + abs(w[1] - y), abs(w[2] - x) + abs(w[3] - y)))
                ui.tool("LABEL")
                ui.click((w[0] + w[2]) / 2, (w[1] + w[3]) / 2)
                if m:
                    ui.command("MR%d" % angle)
                else:
                    for _ in range(angle // 90):
                        ui.click(x, y, "r")
                ui.click(x, y)
                ui.check("label of %s" % seg["net"])

    def draw_frame(self, ui):
        """The frame's lines (layer 97, long dashes) and its text."""
        ui.tool("LINE")
        ui.command("LAYER 97")
        ui.command("CHANGE STYLE LONGDASH")
        ui.command("CHANGE WIDTH 0.006")
        ui.tool("LINE")
        for x1, y1, x2, y2, layer, style in self.sch.lines:
            ui.click(x1, y1)
            ui.click(x2, y2)
            ui.click(x2, y2)
        ui.check("drawing the frame")
        self.place_texts(ui, self.sch.texts)

    def place_texts(self, ui, texts):
        """TEXT: type it in the Text dialog (Shift+Enter between lines),
        choose the layer, click its place."""
        for x, y, layer, text in texts:
            ui.tool("TEXT")
            ui.prompt("Text", text)
            ui.command("LAYER %d" % layer)
            ui.click(x, y)
            ui.check("text %r" % text)

    # --- the board ---

    def make_board(self, ui):
        """BOARD from the toolbar (Yes to creating it)."""
        b = ui.b
        ui.button("tb:SCHBRD", 10)
        ui.answer("Yes")
        wins = []
        for _ in range(50):
            wins = [w for w in b.state()["windows"] if w.get("kind") == "board"]
            if wins:
                break
            b.wait(5)
        self.assertTrue(wins, "BOARD made no board window")
        board = UI(self, b, wins[0]["number"])
        board.front()
        board.check("BOARD")
        # A grid the elements' positions are on: the synthetic board's are on
        # whole mm, BOARD having put the elements on 0.05 inch: 0.01 mm takes
        # both.
        board.command(testfix.pick("test_pair/grid", "GRID MM 0.01"))
        board.button("tb:ZOOMFIT")
        return board

    def delete_default_outline(self, board):
        """BOARD draws a 100 x 80 mm outline (as Eagle does), which
        the original may not have: DELETE its four lines."""
        for x, y in ((50, 0), (100, 40), (50, 80), (0, 40)):
            board.tool("DELETE")
            board.click(x, y)
            board.answer_select(x, y, "Wire: layer 20")
            board.check("deleting the outline at (%g %g)" % (x, y))

    def element(self, board, name):
        """An element's position (mm), angle and mirror, from INFO."""
        got = board.b.properties(name, window=board.number)
        props = dict((x["name"], x["value"]) for x in got["properties"])
        unit = {"in": 25.4, "mil": 0.0254, "mm": 1.0, "mic": 0.001}[board.state()["unit"]]
        x, y = [float(v) * unit for v in props["Position"].split()]
        return (num(x), num(y)), (props.get("Mirror") == "yes", int(float(props.get("Angle") or 0)) % 360)

    def place_elements(self, board):
        """MOVE each element from where BOARD put it to its place: click it,
        mirror (middle button) and rotate (right button), click the place."""
        for name in sorted(self.brd.elements, key=name_order):
            want = self.brd.elements[name]
            (x, y), (m, a) = self.element(board, name)
            board.tool("MOVE")
            board.click(x, y)
            board.answer_select(x, y, "Element: %s," % name)
            tx, ty = want["x"], want["y"]
            want_m, want_a = want["rot"]
            if m != want_m:
                board.click(tx, ty, "m")
            else:
                for _ in range((want_a - a) // 90 % 4):
                    board.click(tx, ty, "r")
            board.click(tx, ty)
            # Mirroring turns the angle too: ROTATE turns it the rest.
            for _ in range(4):
                (gx, gy), (gm, ga) = self.element(board, name)
                if ga == want_a:
                    break
                board.tool("ROTATE")
                board.click(tx, ty)
                board.answer_select(tx, ty, "Element: %s," % name)
            board.check("moving %s" % name)
            (gx, gy), rot = self.element(board, name)
            if ((gx, gy), rot) != ((tx, ty), want["rot"]):
                self.shot(board.b, "place-" + name, board)
            self.assertEqual(((gx, gy), rot), ((tx, ty), want["rot"]),
                             "%s is at %s, not at %s" % (name, ((gx, gy), rot), ((tx, ty), want["rot"])))

    def draw_restricts(self, board):
        """The restrict areas: layer 41 and POLYGON, closed by clicking the
        first corner again."""
        for layer, pts in self.brd.polygons:
            # The width first: CHANGE then waits for clicks of its own.
            board.command("CHANGE WIDTH 0.006")
            board.tool("POLYGON")
            board.command("LAYER %d" % layer)
            for x, y in pts + pts[:1]:
                board.click(x, y)
            board.check("restrict polygon")

    def autoroute(self, board):
        """AUTO's dialogs: TopRouter off, Low effort, Continue..., Start; the
        variants run; the best one goes on the board (End Job). Returns its
        routed percentage."""
        b = board.b
        board.tool("AUTO")
        board.dialog("Autorouter Main Setup")
        b.native_click("check:Variant with TopRouter@Autorouter Main Setup")
        b.wait(3)
        b.native_click("combo:##effort@Autorouter Main Setup")
        b.wait(3)
        b.native_click("item:Low")
        b.wait(3)
        b.native_click("dlg:Continue...@Autorouter Main Setup")
        board.dialog("Routing Variants")
        b.native_click("dlg:Start@Routing Variants Dialog")
        deadline = time.time() + 1800
        while True:
            auto = board.state().get("autorouter") or {}
            # Finished variants (all their passes): End Job stops the
            # others, and one stopped in a pass is not on offer. (100%
            # routed comes before the Optimize passes.)
            done = [v for v in auto.get("variants") or [] if v["state"] == "completed"]
            if not auto.get("running") or len(done) >= 2 or time.time() > deadline:
                break
            time.sleep(5)
        auto = board.state().get("autorouter") or {}
        variants = auto.get("variants") or []
        self.assertTrue(variants, "no routing variants ran")
        print("variants:", ", ".join("%s %s %.1f%%" % (v["name"], v["state"], v["percent"]) for v in variants))
        done = [v for v in variants if v["state"] == "completed"]
        self.assertTrue(done, "no routing variant finished")
        best = max(done, key=lambda v: (v["percent"], -v["vias"]))
        rows = [x["name"] for x in b.buttons() if x["window"] == "Routing Variants Dialog" and x["name"].startswith("item:")]
        row = [r for r in rows if r[5:].startswith(best["name"])]
        if row:
            b.native_click(row[0] + "@Routing Variants Dialog")
            b.wait(3)
        b.native_click("dlg:End Job@Routing Variants Dialog")
        board.closed("Routing Variants", 60)
        board.check("End Job")
        return best["percent"]

    def cam(self, board):
        """The CAM Processor with Beagle's default job: Process Job."""
        b = board.b
        board.button("tb:CAM", 10)
        cams = [w for w in b.state()["windows"] if w.get("kind") == "cam"]
        self.assertTrue(cams, "the CAM button opened no CAM processor")
        # Eagle's Export to Project Directory: no question, then "Job
        # processed successfully!".
        b.native_click("check:Export to Project Directory")
        b.wait(5)
        b.native_click("dlg:Process Job")
        b.wait(20)
        b.native_click("dlg:OK@CAM Exporter")
        b.wait(5)
        self.shot(b, "6-cam")
        cams = [w for w in b.state()["windows"] if w.get("kind") == "cam"]
        self.assertTrue(cams[0]["files"] > 0, "CAM wrote nothing: %s" % cams[0]["message"])
        out = []
        for root, _, files in os.walk(self.work):
            out += [f for f in files if f.lower().endswith((".gbr", ".gtl", ".gbl", ".xln", ".drl"))]
        self.assertTrue(out, "no Gerber or drill files in %s" % self.work)
        print("CAM wrote", len(out), "files")

    def check_board(self, path):
        got = Board(path)
        self.assertEqual(sorted(got.elements), sorted(self.brd.elements))
        for name, e in self.brd.elements.items():
            g = got.elements[name]
            self.assertEqual((g["x"], g["y"], g["rot"], g["package"]), (e["x"], e["y"], e["rot"], e["package"]), name)
        # The same pads connected (signal names as in the schematic).
        want = dict((n, c) for n, c in self.brd.signals.items() if c)
        have = dict((n, c) for n, c in got.signals.items() if c)
        self.assertEqual(sorted(sorted(c) for c in have.values()), sorted(sorted(c) for c in want.values()))
        for n, c in want.items():
            if not n.startswith("N$"):
                self.assertEqual(have.get(n), c, "signal %s" % n)
        self.assertEqual(sorted(got.polygons), sorted(self.brd.polygons))
        self.assertEqual(got.texts, self.brd.texts)

    def check_schematic(self, path):
        got = Schematic(path)
        for name, p in self.sch.parts.items():
            self.assertIn(name, got.parts)
            q = got.parts[name]
            for k in ("library", "deviceset", "device", "technology", "value"):
                self.assertEqual(q[k], p[k], "%s: %s %r, original %r" % (name, k, q[k], p[k]))
        self.assertEqual(sorted(got.parts), sorted(self.sch.parts))
        key = lambda i: (i["part"], i["gate"])
        self.assertEqual(sorted(got.instances, key=key), sorted(self.sch.instances, key=key))
        # The netlist: the same pins connected, named nets by name.
        want, have = self.sch.netlist(), got.netlist()
        self.assertEqual(sorted(sorted(s) for s in have.values()), sorted(sorted(s) for s in want.values()))
        for n, pins in want.items():
            if not n.startswith("N$"):
                self.assertEqual(have.get(n), pins, "net %s" % n)
        labels = lambda s: sorted((seg["net"], l) for seg in s.segments for l in seg["labels"]
                                  if not seg["net"].startswith("N$"))
        self.assertEqual(labels(got), labels(self.sch))
        wires = lambda s: sorted(tuple(sorted([(w[0], w[1]), (w[2], w[3])])) for seg in s.segments for w in seg["wires"])
        self.assertEqual(wires(got), wires(self.sch))
        self.assertEqual(got.classes, self.sch.classes)
        # Each net's class (nets by their pins: N$ numbers differ).
        by_pins = lambda s: dict((frozenset(pins), s.net_classes[n]) for n, pins in s.netlist().items())
        self.assertEqual(by_pins(got), by_pins(self.sch))
        self.assertEqual(sorted(got.lines), sorted(self.sch.lines))
        self.assertEqual(got.texts, self.sch.texts)


if __name__ == "__main__":
    unittest.main()
