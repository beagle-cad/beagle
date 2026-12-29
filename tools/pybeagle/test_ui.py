"""UI tests in the real window setup: each drawing, dialog, dropdown and
menu is a desktop window of its own, as when you use Beagle, and the mouse
clicks are real Windows clicks.

Every dialog, menu and dropdown that can be opened is checked the same way
(see UITest.assert_dialog and assert_dropdown): it is on top, at its
window or field, fully on screen, nothing in it is cut off, its dropdowns
open above it, and Esc closes only what is on top.

    python test_ui.py            (bin/beagle.exe)
    set BEAGLE_EXE=...           (another build)
"""

import io
import json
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
from testfix import NAME, pick  # noqa: E402

# The drawings (testfix.py): the pair as it is opened together, and its
# routed board. What Eagle shows for the synthetic pair stands in the
# tests, the validation pair's values in the validation folder's
# testfix_picks.py.
PAIR = testfix.path(os.path.join(REPO, pick("test_ui/pair folder", "testdata/parity/base")))
BASE = os.path.join(REPO, "testdata", "parity", "base")
ROUTED = testfix.path(os.path.join(REPO, "testdata", "golden", "autoroute", "{base}", "{base}.brd"))
# A second library beside beagle-test.lbr and a package and a symbol in it
# that beagle-test.lbr has not.
SPARE = pick("test_ui/spare library", "synth-parts")
SPARE_LBR = testfix.data(os.path.join(BASE, SPARE + ".lbr"))
SPARE_PKG = pick("test_ui/spare package", "SO8")
SPARE_SYM = pick("test_ui/spare symbol", "CPOL")


# --- drawing contents ----------------------------------------------------------

def track_of(path, signal):
    """The middle of a track of a signal (mm)."""
    root = ET.parse(path).getroot()
    for s in root.iter("signal"):
        if s.get("name") == signal:
            for w in s.iter("wire"):
                if w.get("layer") in ("1", "16"):
                    return mid(w)
    raise AssertionError("no track of " + signal)


def mid(w):
    return ((float(w.get("x1")) + float(w.get("x2"))) / 2, (float(w.get("y1")) + float(w.get("y2"))) / 2)


def at(e):
    return float(e.get("x")), float(e.get("y"))


def board_objects(path):
    """A point on one object of each kind on a board: kind -> (x, y)."""
    root = ET.parse(path).getroot()
    out = {}
    for s in root.iter("signal"):
        for w in s.iter("wire"):
            if w.get("layer") in ("1", "16") and "Wire" not in out:
                out["Wire"] = mid(w)
        for v in s.iter("via"):
            out.setdefault("Via", at(v))
    plain = root.find(".//plain")
    for t in plain.iter("text"):
        out.setdefault("Text", at(t))
    for el in root.iter("element"):
        for a in el.iter("attribute"):
            if a.get("x") and a.get("display") != "off" and a.get("name") == "NAME":
                out.setdefault("Attribute", at(a))
    for p in plain.iter("polygon"):
        v = p.findall("vertex")
        out.setdefault("Polygon", ((float(v[0].get("x")) + float(v[1].get("x"))) / 2,
                                   (float(v[0].get("y")) + float(v[1].get("y"))) / 2))
    return out


def schematic_objects(path):
    """A point on one object of each kind in a schematic."""
    root = ET.parse(path).getroot()
    out = {}
    for n in root.iter("net"):
        for w in n.iter("wire"):
            out.setdefault("Net", mid(w))
        for lb in n.iter("label"):
            out.setdefault("Label", at(lb))
        for j in n.iter("junction"):
            out.setdefault("Junction", at(j))
    for i in root.iter("instance"):
        out.setdefault("Part", at(i))
        for a in i.iter("attribute"):
            if a.get("x") and a.get("display") != "off" and a.get("name") == "NAME":
                out.setdefault("Attribute", at(a))
    plain = root.find(".//sheet/plain")
    for t in plain.iter("text"):
        out.setdefault("Text", at(t))
    return out


# --- geometry ------------------------------------------------------------------

def os_rect(w):
    return w["X"], w["Y"], w["W"], w["H"]


def ui_rect(w):
    return w["x"], w["y"], w["w"], w["h"]


def inside(inner, outer, slack=1):
    ix, iy, iw, ih = inner
    ox, oy, ow, oh = outer
    return (ix >= ox - slack and iy >= oy - slack and
            ix + iw <= ox + ow + slack and iy + ih <= oy + oh + slack)


def center(r):
    return r[0] + r[2] / 2.0, r[1] + r[3] / 2.0


class UITest(unittest.TestCase):
    """Starts Beagle with separate desktop windows and checks UI rules."""

    def setUp(self):
        self.work = tempfile.mkdtemp(prefix="beagle-ui-")
        self.addCleanup(shutil.rmtree, self.work, True)

    def launch(self, *files, **kw):
        """Copy drawings to the work directory and open them (libraries:
        library files for the library path)."""
        paths = []
        for f in files:
            p = os.path.join(self.work, os.path.basename(f))
            shutil.copy(f, p)
            paths.append(p)
        libpath = None
        if kw.get("libraries"):
            libpath = [os.path.join(self.work, "lbr")]
            os.makedirs(libpath[0])
            for f in kw["libraries"]:
                shutil.copy(f, libpath[0])
        settings = None
        if kw.get("settings"):
            # Settings the run starts with (keys of Beagle's settings file).
            settings = os.path.join(self.work, "beaglerc.json")
            # Never a system printer to start with (see Beagle.launch).
            with open(settings, "w") as f:
                json.dump(dict({"Print": {"ToFile": True}}, **kw["settings"]), f)
        # native: the system's file dialogs (answered with file_dialog).
        extra = ("-nativedialogs",) if kw.get("native") else ()
        b = Beagle.launch(paths, single=False, exe=os.environ.get("BEAGLE_EXE"), libpath=libpath, settings=settings,
                          extra=extra, invisible=False if kw.get("native") else None)
        self.addCleanup(b.close)
        b.wait(3)
        return b

    # --- lookups ---

    def drawing(self, b, kind):
        for w in b.state()["windows"]:
            if w.get("kind") == kind:
                return w
        self.fail("no %s window" % kind)

    def front(self, b, w):
        """Bring a drawing's window to the front (as clicking it does) and
        return its state now."""
        z = b.zorder()
        if not (z and w["title"] and z[0]["title"].startswith(w["title"])):
            b.front(window=w["number"])
            b.wait(5)
        for x in b.state()["windows"]:
            if x["number"] == w["number"]:
                return x
        self.fail("window %d is gone" % w["number"])

    def os_window(self, b, title):
        """A desktop window by title (or its start)."""
        for w in b.zorder():
            if w["title"] == title or (title and w["title"].startswith(title)):
                return w
        self.fail("no desktop window %r in %s" % (title, [w["title"] for w in b.zorder()]))

    def ui_window(self, b, name):
        for w in b.windows():
            if w["name"] == name or w["name"].split("##")[0] == name:
                return w
        return None

    def new_popups(self, b, before):
        """imgui popups (dropdowns, menus) that were not open before."""
        return [w for w in b.windows() if w["popup"] and not w["modal"] and w["name"] not in before]

    def buttons_in(self, b, window):
        return [x for x in b.buttons() if x["window"] == window]

    def top(self, b):
        z = b.zorder()
        self.assertTrue(z, "no windows")
        return z[0]

    # --- the rules ---

    def assert_on_screen(self, b, r, what):
        s = b.screen()
        self.assertTrue(r[0] >= 0 and r[1] >= 0 and r[0] + r[2] <= s["w"] and r[1] + r[3] <= s["h"],
                        "%s is off screen: %s, screen %s" % (what, r, s))

    # Dialogs Eagle opens beside the object they are about.
    BESIDE = ("Properties", "Name", "Value")

    def assert_dialog(self, b, name, parent, esc=True, dropdowns=True, refocus=True):
        """A dialog is up: on top of everything, focused, where Eagle opens
        it (centred on the drawing window's command line, or on the window
        without one; kept on the screen; beside its object for BESIDE), on
        screen, with all its controls inside it. Each of its dropdowns
        opens above it at its field. Esc closes it and gives the focus back
        to the drawing."""
        d = self.ui_window(b, name)
        self.assertIsNotNone(d, "%s did not open: %s" % (name, [w["name"] for w in b.windows()]))
        self.assertTrue(d["modal"], "%s is not modal" % name)
        self.assertTrue(d["focused"], "%s has no focus" % name)
        top = self.top(b)
        self.assertEqual(top["hwnd"], d["hwnd"],
                         "%s is not on top: %s" % (name, [w["title"] for w in b.zorder()]))
        self.assertTrue(inside(ui_rect(d), os_rect(top), 2), "%s: %s is not in its window %s" % (name, ui_rect(d), os_rect(top)))
        self.assert_on_screen(b, ui_rect(d), name)
        p = self.os_window(b, parent)
        self.assert_dialog_window(b, name, d["hwnd"], p["hwnd"])
        (dx, dy), (px, py) = center(ui_rect(d)), center(os_rect(p))
        cmd = [x for x in b.buttons() if x["name"] == "field:Command" and x.get("window") == p["title"]]
        if cmd:
            # Eagle's: the frame's middle on the command line's, which
            # spans the window 40 right of its middle; at the screen's top
            # when it would reach above it.
            px, py = px + 40, center(ui_rect(cmd[0]))[1] + 11
            clamped = ui_rect(d)[1] <= 40
        else:
            clamped = False
        if name not in self.BESIDE:
            self.assertTrue(abs(dx - px) < 40 and (abs(dy - py) < 40 or clamped),
                            "%s is not centred on %r's command line: %s vs %s" % (name, parent, (dx, dy), (px, py)))
        mine = self.buttons_in(b, name)
        self.assertTrue(mine, "%s has no buttons" % name)
        for x in mine:
            # Buttons, fields, check boxes; what is in a list or other
            # scrolling region may be scrolled out of view.
            if not x["name"].startswith(("item:", "tree:")) and not x.get("scrolls"):
                self.assertTrue(inside(ui_rect(x), ui_rect(d)) and not x.get("clipped"),
                                "%s: %s is cut off: %s not in %s" % (name, x["name"], ui_rect(x), ui_rect(d)))
        if dropdowns:
            for x in mine:
                # (Not those scrolled out of view.)
                if x["name"].startswith(("combo:", "dlg:combo:", "dlg:arrow:")) and not x.get("clipped"):
                    self.assert_dropdown(b, x, d)
        if esc:
            b.key("esc")
            b.wait(5)
            self.assertIsNone(self.ui_window(b, name), "Esc did not close %s" % name)
            if refocus:
                self.assertEqual(self.top(b)["title"][:len(parent)], parent, "the focus did not go back to %r" % parent)
                w = {x["hwnd"]: x for x in b.winfo()["windows"]}[p["hwnd"]]
                self.assertTrue(w["enabled"] and w["active"], "%r is not enabled and active again after %s: %s" % (parent, name, w))

    def assert_dialog_window(self, b, name, hwnd, owner):
        """A dialog's desktop window is an Eagle dialog's: owned by its drawing's window and not above other
        programs, the active window, without minimize, maximize or task
        bar button, and every other window disabled while it is open."""
        ws = b.winfo()["windows"]
        me = [w for w in ws if w["hwnd"] == hwnd][0]
        self.assertEqual(me["owner"], owner, "%s is not owned by its window: %s" % (name, me))
        self.assertFalse(me["topmost"], "%s stays above other programs" % name)
        self.assertTrue(me["active"], "%s is not the active window" % name)
        self.assertFalse(me["minimize"] or me["maximize"] or me["taskbar"], "%s has a minimize, maximize or task bar button: %s" % (name, me))
        for w in ws:
            if w["hwnd"] != hwnd and not w["topmost"]:
                self.assertFalse(w["enabled"], "%r is enabled under %s" % (w["title"], name))

    def assert_visible_over(self, b, p, owner, what):
        """A popup is seen over its owner: in a desktop window of its own
        above the owner's, or drawn inside the owner's window."""
        z = b.zorder()
        hw = [w["hwnd"] for w in z]
        self.assertIn(p["hwnd"], hw, "%s: the popup is in no desktop window" % what)
        if p["hwnd"] == owner["hwnd"]:
            r = os_rect(z[hw.index(owner["hwnd"])])
            self.assertTrue(inside(ui_rect(p), r, 2), "%s: the popup %s is cut off by its window %s" % (what, ui_rect(p), r))
        else:
            self.assertLess(hw.index(p["hwnd"]), hw.index(owner["hwnd"]), "%s: the popup is under its window" % what)
        self.assert_on_screen(b, ui_rect(p), what)

    def assert_dropdown(self, b, field, owner):
        """A dropdown opens over its owner, right below (or above) its field
        and over all of it, and Esc closes only the dropdown."""
        what = "%s in %s" % (field["name"], owner["name"])
        before = set(w["name"] for w in b.windows())
        b.native_click(field["name"] + "@" + owner["name"])
        b.wait(6)
        pops = self.new_popups(b, before)
        if field.get("disabled"):
            self.assertEqual(pops, [], "%s: a grayed-out dropdown opened" % what)
            return
        self.assertEqual(len(pops), 1, "%s: the dropdown did not open (%s)" % (what, [w["name"] for w in b.windows()]))
        p = pops[0]
        self.assert_visible_over(b, p, owner, what)
        fx, fy, fw, fh = ui_rect(field)
        px, py, pw, ph = ui_rect(p)
        below = abs(py - (fy + fh)) <= 4
        above = abs(py + ph - fy) <= 4
        self.assertTrue(below or above, "%s: the dropdown %s is not at its field %s" % (what, ui_rect(p), ui_rect(field)))
        self.assertTrue(px <= fx + 4 and px + pw >= fx + fw - 4,
                        "%s: the dropdown %s does not span its field %s" % (what, ui_rect(p), ui_rect(field)))
        if p.get("hwnd") and p["hwnd"] != owner.get("hwnd"):
            # A desktop window of its own, as Eagle's (Qt's) lists: no
            # frame or title bar, on top, and the dialog stays active.
            ws = {w["hwnd"]: w for w in b.winfo()["windows"]}
            me = ws.get(p["hwnd"])
            if me:
                z = [w for w in b.zorder() if w["hwnd"] == p["hwnd"]][0]
                self.assertEqual((z["W"], z["H"]), (me["client_w"], me["client_h"]), "%s: the dropdown has a frame or title bar" % what)
                self.assertTrue(me["topmost"] and not me["active"], "%s: the dropdown is not on top or took the activation: %s" % (what, me))
                if owner.get("hwnd") in ws:
                    self.assertTrue(ws[owner["hwnd"]]["active"], "%s: %s is not active while its dropdown is open" % (what, owner["name"]))
                # Windows's drop shadow under it, as under Qt's lists: a
                # SysShadow window a few pixels larger.
                shadows = [w for w in ws.values() if w["class"] == "SysShadow" and
                           abs(w["x"] - me["x"]) <= 8 and abs(w["y"] - me["y"]) <= 8 and
                           abs(w["w"] - me["w"]) <= 12 and abs(w["h"] - me["h"]) <= 12]
                self.assertTrue(shadows, "%s: the dropdown has no shadow (%s)" % (what, [(w["class"], w["x"], w["y"], w["w"], w["h"]) for w in ws.values()]))
        b.key("esc")
        b.wait(5)
        self.assertEqual(self.new_popups(b, before), [], "%s: Esc did not close the dropdown" % what)
        self.assertIsNotNone(self.ui_window(b, owner["name"]), "%s: Esc closed the dialog too" % what)

    def assert_no_float_noise(self, props, what):
        self.assertTrue(props["properties"], "%s has no properties" % what)
        for q in props["properties"]:
            for n in re.findall(r"\d+\.(\d+)", q["value"] or ""):
                self.assertLessEqual(len(n), 6, "%s: %s = %s" % (what, q["name"], q["value"]))


# --- dialogs -----------------------------------------------------------------

# A GND via where a track ends, as clicked in Eagle (the point its status
# bar showed), the objects its selection question offers in turn (the
# nearest first, the via on a tie: the synthetic board's click is beside
# its track, a click beyond the tracks' ends offers the via first), and the
# drag: pressed and dropped where, and what Eagle's board has after it (the
# synthetic board: the track taken and bent; else the via moved, its tracks
# bent).
VIA_ASK = pick(
    "test_ui/via asked",
    ((38.06, 63.1), ("Signal: GND, Class: 2 ground", "Signal: GND, Class: 2 ground, Via: 1-16"),
     ((38.06, 63.1), (40.64, 62.23),
      ('<via x="38" y="63" extent="1-16" drill="0.6"/>',
       '<wire x1="38" y1="65.05" x2="39.025" y2="64.025" width="0.8" layer="1"/>',
       '<wire x1="39.025" y1="64.025" x2="38" y2="63" width="0.8" layer="1"/>'))))


class Dialogs(UITest):
    """Each dialog a command opens, checked by assert_dialog."""

    def board(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        return b, self.drawing(b, "board")

    def schematic(self):
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        return b, self.drawing(b, "schematic")

    def check(self, kind, cmd, name):
        b, w = self.board() if kind == "board" else self.schematic()
        b.exec_(cmd, window=w["number"])
        b.wait(5)
        self.assert_dialog(b, name, w["title"])

    def test_board_class(self):
        self.check("board", "CLASS;", "Net classes")

    def test_board_display(self):
        self.check("board", "DISPLAY;", "Visible Layers")

    def test_board_drc(self):
        self.check("board", "DRC;", DRC_TITLE)

    def test_board_add(self):
        self.check("board", "ADD;", "ADD")

    def test_layer_sets(self):
        """Eagle's layer sets are DISPLAY aliases: Preset_Top shows the top
        side's layers; Visible Layers' New Set keeps the layers shown as a
        set."""
        b, w = self.board()
        b.exec_("DISPLAY Preset_Top;", window=w["number"])
        shown = sorted(l["number"] for l in b.layers(window=w["number"]) if l["visible"])
        self.assertEqual(shown, [1, 17, 18, 19, 20, 21, 23, 25, 39, 41, 51])
        b.exec_("DISPLAY;", window=w["number"])
        b.wait(5)
        b.native_click("dlg:New Set@Visible Layers")
        b.wait(3)
        b.native_click("field:Set name@Visible Layers")
        b.wait(3)
        b.type("mine")
        b.native_click("dlg:Add@Visible Layers")
        b.wait(3)
        b.native_click("dlg:OK@Visible Layers")
        b.wait(5)
        b.exec_("DISPLAY ALL; DISPLAY mine;", window=w["number"])
        self.assertEqual(sorted(l["number"] for l in b.layers(window=w["number"]) if l["visible"]), shown)

    def test_layers_live(self):
        """Eagle's Visible Layers shows each change on the drawing at once,
        the dialog still open; Cancel goes back to the layers shown before,
        OK keeps them."""
        b, w = self.board()
        def shown():
            return {l["number"] for l in b.layers(window=w["number"]) if l["visible"]}
        before = shown()
        self.assertIn(1, before)
        self.assertIn(16, before)
        b.exec_("DISPLAY;", window=w["number"])
        b.wait(5)
        b.native_click("eye:Top@Visible Layers")
        b.wait(3)
        self.assertIsNotNone(self.ui_window(b, "Visible Layers"))
        self.assertEqual(shown(), before - {1})
        b.native_click("eye:Bottom@Visible Layers")
        b.wait(3)
        self.assertEqual(shown(), before - {1, 16})
        b.native_click("dlg:Cancel@Visible Layers")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Visible Layers"))
        self.assertEqual(shown(), before)
        b.exec_("DISPLAY;", window=w["number"])
        b.wait(5)
        b.native_click("eye:Top@Visible Layers")
        b.wait(3)
        b.native_click("dlg:OK@Visible Layers")
        b.wait(5)
        self.assertEqual(shown(), before - {1})

    def test_info_highlight(self):
        """Eagle highlights the object while its Properties is open (INFO
        R1: the part; a polygon picked at an edge: that edge alone), and
        the highlight goes with the dialog."""
        from PIL import Image, ImageChops
        b, w = self.board()
        def shot(name):
            p = os.path.join(self.work, name + ".png")
            b.canvas(p, window=w["number"])
            return Image.open(p).convert("RGB")
        before = shot("before")
        b.exec_("INFO R1;", window=w["number"])
        b.wait(8)
        self.assertIsNotNone(self.ui_window(b, "Properties"))
        part = ImageChops.difference(before, shot("r1")).getbbox()
        self.assertIsNotNone(part, "R1 not highlighted")
        b.key("esc")
        b.wait(6)
        self.assertIsNone(ImageChops.difference(before, shot("after")).getbbox())
        # The edge (tRestrict, hatched, 0.15 mm) zoomed to a few pixels
        # wide: at about one its highlighted hatch can miss every pixel.
        ex, ey = pick("test_ui/polygon edge", (96, 73.5))  # a tRestrict / tKeepout polygon's edge
        b.exec_("GRID MM; WINDOW (%g %g) (%g %g);" % (ex - 10, ey - 5, ex + 10, ey + 5), window=w["number"])
        b.wait(6)
        before = shot("before-edge")
        b.exec_("INFO (%g %g);" % (ex, ey), window=w["number"])
        b.wait(8)
        edge = ImageChops.difference(before, shot("edge")).getbbox()
        self.assertIsNotNone(edge, "polygon edge not highlighted")
        # One edge: a thin box, not the polygon's area.
        self.assertLess(min(edge[2] - edge[0], edge[3] - edge[1]), 30, edge)
        b.key("esc")
        b.wait(6)

    def test_replace(self):
        """REPLACE opens the library browser, titled REPLACE."""
        self.check("schematic", "REPLACE;", "REPLACE")

    def test_board_auto(self):
        self.check("board", "AUTO", "Autorouter Main Setup")

    def test_set(self):
        """SET without parameters opens its dialog (Eagle's help)."""
        self.check("board", "SET;", "Settings")

    def test_assign(self):
        """ASSIGN without parameters opens the key assignments dialog."""
        self.check("schematic", "ASSIGN;", "Assign")

    def test_dialog_size_remembered(self):
        """A dialog the user resized opens at that size next time, and the
        size is kept in the settings, as Eagle's dialogs keep theirs in
        eaglerc (Dialog.Assign.Size)."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), settings={"Dialogs": {}})
        w = self.drawing(b, "schematic")
        b.exec_("ASSIGN;", window=w["number"])
        b.wait(10)
        before = self.ui_window(b, "Assign")
        self.assertIsNotNone(before, "no Assign dialog")
        b.native_resize("Assign", 80, 60)
        b.wait(10)
        grown = self.ui_window(b, "Assign")
        self.assertGreater(grown["w"], before["w"] + 40, "the dialog did not follow its window")
        b.native_click("dlg:Cancel@Assign")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Assign"), "Cancel did not close the dialog")
        b.exec_("ASSIGN;", window=w["number"])
        b.wait(10)
        again = self.ui_window(b, "Assign")
        self.assertAlmostEqual(again["w"], grown["w"], delta=2, msg="the dialog forgot its size")
        self.assertAlmostEqual(again["h"], grown["h"], delta=2, msg="the dialog forgot its size")
        b.native_click("dlg:Cancel@Assign")
        b.wait(5)
        b.close()
        with open(os.path.join(self.work, "beaglerc.json")) as f:
            kept = json.load(f).get("Dialogs", {}).get("Assign")
        self.assertIsNotNone(kept, "the size is not in the settings")
        self.assertAlmostEqual(kept["W"], grown["w"], delta=2)

    def test_schematic_display(self):
        self.check("schematic", "DISPLAY;", "Visible Layers")

    def test_schematic_add(self):
        self.check("schematic", "ADD;", "ADD")

    def test_schematic_class(self):
        self.check("schematic", "CLASS;", "Net classes")

    def test_name_prompt(self):
        b, w = self.schematic()
        x, y = schematic_objects(os.path.join(self.work, NAME + ".sch"))["Part"]
        b.exec_("NAME (%gmm %gmm)" % (x, y), window=w["number"])
        b.wait(5)
        self.assert_dialog(b, "Name", w["title"])

    def test_name_net(self):
        """NAME on a net opens Eagle's Name dialog for nets: "New name:",
        "Change Name of" this Segment / every Segment on this Sheet (the
        net has several), and "Place label" (on: the segment has none). OK
        renames the segment and the label hangs at the mouse; a click
        places it."""
        b, w = self.schematic()
        (x, y), net = self.NET
        b.exec_("NAME (%gmm %gmm)" % (x, y), window=w["number"])
        b.wait(5)
        items = dict((x["name"], x) for x in self.buttons_in(b, "Name"))
        self.assertEqual(items["field:New name:"]["value"], net)
        self.assertIn("radio:this Segment", items)
        self.assertIn("radio:every Segment on this Sheet", items)
        self.assertTrue(items["check:Place label"]["open"], "Place label is off")
        b.type("VX")
        b.native_click("dlg:OK@Name")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Name"), "OK did not close the Name dialog")
        self.assertEqual(self.front(b, w).get("command"), "LABEL", "no label hangs at the mouse")
        p = b.to_screen(x, y + 6.35, window=w["number"])
        b.native_click(x=p["x"], y=p["y"])
        b.wait(5)
        b.exec_("WRITE;", window=w["number"])
        with io.open(os.path.join(self.work, NAME + ".sch"), encoding="utf-8") as f:
            text = f.read()
        vx = text[text.index('<net name="VX"'):]
        vx = vx[:vx.index("</net>")]
        self.assertIn("<label", vx)
        self.assertIn('<net name="%s"' % net, text, "only this segment is renamed")

    # A segment of a net of several, without a label: where, and the net's
    # name.
    NET = pick("test_ui/net of several segments", ((114.3, 160.02), "+3V3"))

    def test_name_net_joins_a_net(self):
        """NAME typed with a name on a net of several segments opens the
        dialog with the name filled in; a name another net has asks
        "Connect <net> and GND?" (Eagle's Warning: Yes and No, no Cancel), and
        Yes joins them."""
        b, w = self.schematic()
        (x, y), _ = self.NET
        b.exec_("NAME 'GND' (%gmm %gmm)" % (x, y), window=w["number"])
        b.wait(5)
        items = dict((x["name"], x) for x in self.buttons_in(b, "Name"))
        self.assertEqual(items["field:New name:"]["value"], "GND")
        b.native_click("check:Place label@Name")
        b.wait(3)
        b.native_click("dlg:OK@Name")
        b.wait(5)
        self.assertEqual([x["name"] for x in sorted(self.buttons_in(b, "Warning"), key=lambda x: x["x"])], ["dlg:Yes", "dlg:No"])
        b.native_click("dlg:Yes@Warning")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Warning"))
        got = b.properties_at(x, y, window=w["number"])
        props = dict((x["name"], x["value"]) for x in got["properties"])
        self.assertEqual(props.get("Name"), "GND", props)

    def test_warning_box(self):
        """A question is Eagle's Warning box: an icon, the text, and the
        options then Cancel (BOARD: Yes, No, Cancel)."""
        b, w = self.schematic()
        b.exec_("BOARD;", window=w["number"])
        b.wait(5)
        self.assertEqual([x["name"] for x in sorted(self.buttons_in(b, "Warning"), key=lambda x: x["x"])], ["dlg:Yes", "dlg:No", "dlg:Cancel"])
        b.native_click("dlg:Cancel@Warning")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Warning"))
        self.assertEqual([x["kind"] for x in b.state()["windows"]], ["schematic"])

    def test_error_box(self):
        """An error is Eagle's Error box: an icon, the message, OK and
        Cancel."""
        b, w = self.board()
        w = self.front(b, w)
        b.native_click("field:Command@" + w["title"])
        b.wait(3)
        b.type("FOO")
        b.key("enter")
        b.wait(5)
        self.assertEqual([x["name"] for x in sorted(self.buttons_in(b, "Error"), key=lambda x: x["x"])], ["dlg:OK", "dlg:Cancel"])
        b.native_click("dlg:Cancel@Error")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Error"))

    def test_name_net_with_a_label(self):
        """A segment with a label: Place label is off, and a net of one
        segment has no "Change Name of". (The synthetic pair has RST's
        labelled segment, of two, and N$8, one segment without a label.)"""
        b, w = self.schematic()
        # (where, Place label off, the radios there)
        for (x, y), labelled, radios in pick("test_ui/net labels",
                                             [((130.81, 96.52), True, True), ((207, 132.08), False, False)]):
            b.exec_("NAME (%gmm %gmm)" % (x, y), window=w["number"])
            b.wait(5)
            items = dict((q["name"], q) for q in self.buttons_in(b, "Name"))
            if labelled:
                self.assertFalse(items["check:Place label"]["open"])
            self.assertEqual(bool([n for n in items if n.startswith("radio:")]), radios, (x, y))
            b.key("esc")
            b.wait(4)

    def test_description(self):
        """Edit > Description... (DESCRIPTION without a text): Eagle's
        "Description of <drawing>" dialog, a preview over the HTML; OK
        writes the text into the drawing."""
        b, w = self.board()
        b.exec_("DESCRIPTION;", window=w["number"])
        b.wait(5)
        name = "Description of " + NAME
        self.assert_dialog(b, name, w["title"])  # Esc closed it
        b.exec_("DESCRIPTION;", window=w["number"])
        b.wait(5)
        b.type("<b>Test</b> board")
        b.wait(3)
        b.native_click("dlg:OK@" + name)
        b.wait(5)
        out = os.path.join(self.work, "described.brd")
        b.exec_("WRITE '%s';" % out.replace("\\", "/"), window=w["number"])
        b.wait(5)
        self.assertIn("&lt;b&gt;Test&lt;/b&gt; board", open(out, encoding="utf-8").read())

    def test_file_locking(self):
        """File locking as Eagle 9.6.1's: a drawing locked by someone else
        ("." + NAME + ".brd.lck") asks "File locking" when loaded; after
        Ignore, WRITE warns and saves nothing; Delete lock in a second run
        removes the lock, and SET LOCKING ON makes Beagle's own."""
        lock = os.path.join(self.work, "." + NAME + ".brd.lck")
        with open(lock, "w", newline="") as f:
            f.write("someone\r\nfarhost\r\n31.01.2000 16:05.09\r\n")
        b, w = self.board()
        b.wait(5)
        self.assertIn("File locking", self.drawing(b, "board")["dialogs"] or [])
        b.native_click("dlg:Ignore@File locking")
        b.wait(5)
        brd = os.path.join(self.work, NAME + ".brd")
        before = os.path.getmtime(brd)
        b.exec_("GRID MM; MOVE R1 (30 30); WRITE;", window=w["number"])
        b.wait(5)
        self.assertIn("Warning", self.drawing(b, "board")["dialogs"] or [])
        b.native_click("dlg:Cancel@Warning")
        b.wait(5)
        self.assertEqual(os.path.getmtime(brd), before, "WRITE wrote a locked file")
        self.assertTrue(os.path.exists(lock))
        b.close()

        b, w = self.board()
        b.wait(5)
        b.native_click("dlg:Delete lock@File locking")
        b.wait(5)
        self.assertFalse(os.path.exists(lock), "Delete lock left the lock")
        b.exec_("SET LOCKING ON;", window=w["number"])
        b.wait(5)
        self.assertTrue(os.path.exists(lock), "SET LOCKING ON made no lock")
        self.assertEqual(open(lock).read().splitlines()[2][2], ".")
        b.exec_("SET LOCKING OFF;", window=w["number"])
        b.wait(5)
        self.assertFalse(os.path.exists(lock), "SET LOCKING OFF kept the lock")

    def test_text_file_locking(self):
        """The text editor's files are locked as drawings are (Eagle): a
        script someone else locked asks "File locking"; with SET LOCKING ON
        an opened script gets Beagle's lock, removed when its tab closes."""
        b, w = self.board()
        mine, theirs = os.path.join(self.work, "mine.scr"), os.path.join(self.work, "theirs.scr")
        for f in (mine, theirs):
            with open(f, "w") as fh:
                fh.write("GRID MM;" + chr(10))
        with open(os.path.join(self.work, ".theirs.scr.lck"), "w", newline="") as fh:
            fh.write("someone" + chr(13) + chr(10) + "farhost" + chr(13) + chr(10) + "31.01.2000 16:05.09" + chr(13) + chr(10))
        b.open(theirs)
        b.wait(8)
        self.assertIn("File locking", [q["name"] for q in b.windows()])
        b.native_click("dlg:Ignore@File locking")
        b.wait(5)
        b.exec_("SET LOCKING ON;", window=w["number"])
        b.wait(3)
        b.open(mine)
        b.wait(8)
        self.assertTrue(os.path.exists(os.path.join(self.work, ".mine.scr.lck")), "no lock for the script")
        self.assertTrue(os.path.exists(os.path.join(self.work, ".theirs.scr.lck")))
        b.exec_("SET LOCKING OFF;", window=w["number"])
        b.wait(8)
        self.assertFalse(os.path.exists(os.path.join(self.work, ".mine.scr.lck")), "SET LOCKING OFF kept the script's lock")
        self.assertTrue(os.path.exists(os.path.join(self.work, ".theirs.scr.lck")), "someone else's lock was removed")

    def test_undo_redo_list(self):
        """Edit > Undo/Redo list...: Eagle's list of operations ("Move (7s
        ago)"), the marker row, Undo and Redo applying at once, Cancel
        going back to where the dialog opened, OK keeping the result (all
        as driven in Eagle 9.6.1)."""
        b, w = self.board()
        n = w["number"]
        b.exec_("GRID MM; MOVE R1 (10 10); DELETE R3;", window=n)
        b.wait(5)

        def open_list():
            w2 = self.front(b, w)
            before = set(q["name"] for q in b.windows())
            b.native_click("menu:Edit@" + w2["title"])
            b.wait(5)
            p = [q for q in b.windows() if q["name"] not in before][0]["name"]
            b.native_click("item:Undo/Redo list...@" + p)
            b.wait(8)
            self.assertIn("Undo/Redo", b.state()["windows"][0]["dialogs"] or [])

        def row_buttons():
            xs = [x for x in b.buttons() if x["window"] == "Undo/Redo" and x["name"].startswith("item:")]
            return sorted(xs, key=lambda x: x["y"])

        def rows():
            return [x["name"][5:] for x in row_buttons()]

        def click_row(i):
            # By its place: a row's name has its age ("3s ago"), which can
            # tick over between reading it and clicking.
            x = row_buttons()[i]
            b.native_click(x=x["x"] + 10, y=x["y"] + x["h"] / 2)

        def board_state():
            out = os.path.join(self.work, "undo-check.brd")
            b.exec_("WRITE '%s';" % out.replace("\\", "/"), window=n)
            b.wait(5)
            with open(out, encoding="utf-8") as f:
                text = f.read()
            return 'name="R3"' in text, re.search(r'<element name="R1"[^>]*x="10" y="10"', text) is not None

        open_list()
        r = rows()
        self.assertEqual(len(r), 3, r)
        self.assertTrue(r[0].startswith("Move (") and r[1].startswith("Delete ("), r)
        self.assertEqual(r[2], "^  Undo")
        b.native_click("dlg:Undo@Undo/Redo")
        b.wait(5)
        self.assertEqual(rows()[1], "^  Undo    v  Redo")
        self.assertTrue(rows()[2].startswith("Delete ("))
        b.native_click("dlg:Cancel@Undo/Redo")
        b.wait(5)
        self.assertEqual(board_state(), (False, True), "Cancel did not go back")

        open_list()
        b.native_click("dlg:Undo@Undo/Redo")
        b.wait(5)
        b.native_click("dlg:OK@Undo/Redo")
        b.wait(5)
        self.assertEqual(board_state(), (True, True), "OK did not keep the undo")

        # A click on a row moves the marker to it (Eagle): on the first
        # step, everything is undone; on the last, redone up to it.
        open_list()
        click_row(0)
        b.wait(5)
        r = rows()
        self.assertEqual(r[0], "v  Redo", r)
        click_row(2)
        b.wait(5)
        self.assertEqual(rows()[2], "^  Undo", rows())
        b.native_click("dlg:OK@Undo/Redo")
        b.wait(5)
        self.assertEqual(board_state(), (False, True), "the row clicks did not redo both")

    def lib_menu(self, b, w, menu, item):
        """Click a menu item of a window by its menus (native clicks)."""
        before = set(q["name"] for q in b.windows())
        b.native_click("menu:%s@%s" % (menu, w["title"]))
        b.wait(5)
        pops = self.new_popups(b, before)
        self.assertEqual(len(pops), 1, "%s did not open" % menu)
        b.native_click("item:%s@%s" % (item, pops[0]["name"]))
        b.wait(8)

    def test_library_menus_and_dialogs(self):
        """The library editor's menus as Eagle's (Library > Manage ...,
        Rename..., Remove..., Table of contents, Edit > Prefix...) and
        their dialogs: Eagle's "Edit" dialog with Devices, Footprints and
        Symbols tabs; one-field Rename, Remove and Prefix dialogs. The
        window title names the object as Eagle's does: "(R0805.fpt)"."""
        b = self.launch(os.path.join(BASE, "beagle-test.lbr"))
        w = self.front(b, self.drawing(b, "library"))
        self.lib_menu(b, w, "Library", "Manage packages...")
        self.assert_dialog(b, "Edit", w["title"], esc=False)
        mine = {x["name"] for x in self.buttons_in(b, "Edit")}
        for n in ("tab:Devices", "tab:Footprints", "tab:Symbols", "dlg:OK", "dlg:Import...", "dlg:Cancel",
                  "field:New Footprint Name", "item:R0805", "item:DIP2"):
            self.assertIn(n, mine)
        b.native_click("item:R0805@Edit")
        b.wait(3)
        b.native_click("dlg:OK@Edit")
        b.wait(8)
        w = self.drawing(b, "library")
        self.assertTrue(w["title"].endswith("(R0805.fpt)"), w["title"])
        # Rename the footprint.
        self.lib_menu(b, w, "Library", "Rename...")
        self.assert_dialog(b, "Rename", w["title"], esc=False)
        f = {x["name"]: x for x in self.buttons_in(b, "Rename")}
        self.assertEqual(f["field:Enter new name for 'R0805'"]["value"], "R0805")
        b.type("R0805X")
        b.key("enter")
        b.wait(8)
        w = self.drawing(b, "library")
        self.assertTrue(w["title"].endswith("(R0805X.fpt)"), w["title"])
        # Remove an unused device set (a used footprint can't be removed).
        self.lib_menu(b, w, "Library", "Remove...")
        self.assert_dialog(b, "Remove", w["title"], esc=False)
        b.type("C.dev")
        b.key("enter")
        b.wait(8)
        self.lib_menu(b, w, "Library", "Manage packages...")
        mine = {x["name"] for x in self.buttons_in(b, "Edit")}
        self.assertIn("item:R0805X", mine)
        # The Devices tab: C removed; a device and its prefix.
        b.native_click("tab:Devices@Edit")
        b.wait(5)
        mine = {x["name"] for x in self.buttons_in(b, "Edit")}
        self.assertNotIn("item:C", mine)
        b.native_click("item:R@Edit")
        b.wait(3)
        b.native_click("dlg:OK@Edit")
        b.wait(8)
        w = self.drawing(b, "library")
        self.assertTrue(w["title"].endswith("(R.dev)"), w["title"])
        self.lib_menu(b, w, "Edit", "Prefix...")
        self.assert_dialog(b, "Prefix", w["title"], esc=False)
        f = {x["name"]: x for x in self.buttons_in(b, "Prefix")}
        self.assertEqual(f["field:New prefix"]["value"], "R")
        b.type("RX")
        b.key("enter")
        b.wait(8)
        self.lib_menu(b, w, "Edit", "Prefix...")
        f = {x["name"]: x for x in self.buttons_in(b, "Prefix")}
        self.assertEqual(f["field:New prefix"]["value"], "RX")
        b.key("esc")
        b.wait(5)
        # Back to the table of contents.
        self.lib_menu(b, w, "Library", "Table of contents")
        w = self.drawing(b, "library")
        self.assertTrue(w["title"].endswith(".lbr"), w["title"])

    def test_library_manager(self):
        """Library > Open library manager and ADD's Open Library Manager:
        Eagle's "Library Manager" with In Design, In Use and Available
        tabs; In Design lists the drawing's libraries."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"), libraries=[os.path.join(BASE, "beagle-test.lbr")])
        w = self.front(b, self.drawing(b, "board"))
        self.lib_menu(b, w, "Library", "Open library manager")
        self.assert_dialog(b, "Library Manager", w["title"], esc=False)
        mine = {x["name"]: x for x in self.buttons_in(b, "Library Manager")}
        for n in ("tab:In Design", "tab:In Use", "tab:Available", "dlg:Use", "dlg:Update", "dlg:Edit",
                  "dlg:Browse...", "field:Search for Library Name"):
            self.assertIn(n, mine)
        self.assertIn(pick("test_ui/library manager", "item:synth-parts"), mine)  # one of the drawing's libraries
        self.assertTrue(mine["dlg:Browse..."]["disabled"])  # as in Eagle's In Design
        b.native_click("tab:In Use@Library Manager")
        b.wait(5)
        mine = {x["name"]: x for x in self.buttons_in(b, "Library Manager")}
        self.assertIn("item:beagle-test", mine)
        self.assertIn("dlg:Remove", mine)
        b.key("esc")
        b.wait(5)
        # From ADD's dialog, over it.
        self.lib_menu(b, w, "Edit", "Add...")
        b.native_click("dlg:Open Library Manager@ADD")
        b.wait(8)
        self.assertIn("Library Manager", [q["name"] for q in b.windows()])
        self.assertIn("ADD", [q["name"] for q in b.windows()])
        b.key("esc")
        b.wait(5)
        b.key("esc")
        b.wait(5)

    def test_global_attributes(self):
        """Edit > Global attributes...: Eagle's "Global Attributes" (Name,
        Value; OK, New, Change, Del disabled until one is chosen, Cancel);
        New asks "New attribute" (Name, Value). OK stores them in the
        drawing (ATTRIBUTE *)."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        self.lib_menu(b, w, "Edit", "Global attributes...")
        self.assert_dialog(b, "Global Attributes", w["title"], esc=False)
        mine = {x["name"]: x for x in self.buttons_in(b, "Global Attributes")}
        for n in ("dlg:OK", "dlg:New", "dlg:Change", "dlg:Del", "dlg:Cancel"):
            self.assertIn(n, mine)
        self.assertTrue(mine["dlg:Del"]["disabled"])
        b.native_click("dlg:New@Global Attributes")
        b.wait(5)
        self.assertIn("New attribute", [q["name"] for q in b.windows()])
        b.type("rev")
        b.wait(2)
        b.native_click("field:Value@New attribute")
        b.wait(2)
        b.type("3")
        b.key("enter")
        b.wait(5)
        mine = {x["name"]: x for x in self.buttons_in(b, "Global Attributes")}
        self.assertIn("item:REV", mine)
        b.native_click("dlg:OK@Global Attributes")
        b.wait(5)
        out = os.path.join(self.work, "ga.sch")
        b.exec_("WRITE '%s';" % out)
        b.wait(5)
        self.assertIn('<attribute name="REV" value="3"/>', open(out, encoding="utf-8").read())

    def test_global_attribute_rename(self):
        """Global Attributes' Change: "Change attribute" with the Name
        editable and the Value focused, as Eagle's; a new name renames the
        attribute."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        b.exec_("ATTRIBUTE * REV '3';")
        b.wait(3)
        self.lib_menu(b, w, "Edit", "Global attributes...")
        self.assert_dialog(b, "Global Attributes", w["title"], esc=False)
        b.native_click("item:REV@Global Attributes")
        b.wait(3)
        b.native_click("dlg:Change@Global Attributes")
        b.wait(5)
        mine = {x["name"]: x for x in self.buttons_in(b, "Change attribute")}
        self.assertFalse(mine["field:Name"].get("disabled"))
        b.native_click("field:Name@Change attribute")
        b.key("ctrl+a")
        b.type("REVISION")
        b.key("enter")
        b.wait(5)
        mine = {x["name"] for x in self.buttons_in(b, "Global Attributes")}
        self.assertIn("item:REVISION", mine)
        self.assertNotIn("item:REV", mine)
        b.native_click("dlg:OK@Global Attributes")
        b.wait(5)
        out = os.path.join(self.work, "ga-rename.sch")
        b.exec_("WRITE '%s';" % out)
        b.wait(5)
        text = open(out, encoding="utf-8").read()
        self.assertIn('<attribute name="REVISION" value="3"/>', text)
        self.assertNotIn('<attribute name="REV" ', text)

    def test_module_select(self):
        """Draw > Module...: Eagle's "Select" dialog (Module list, New:,
        Prefix: enabled once a module is named); OK starts placing it."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        self.lib_menu(b, w, "Draw", "Module...")
        self.assert_dialog(b, "Select", w["title"], esc=False)
        mine = {x["name"]: x for x in self.buttons_in(b, "Select")}
        self.assertIn("field:New", mine)
        self.assertTrue(mine["field:Prefix"]["disabled"])
        b.native_click("field:New@Select")
        b.type("PSU")
        b.wait(3)
        mine = {x["name"]: x for x in self.buttons_in(b, "Select")}
        self.assertFalse(mine["field:Prefix"]["disabled"])
        b.native_click("dlg:OK@Select")
        b.wait(5)
        self.assertNotIn("Select", [q["name"] for q in b.windows()])

    def test_library_import_symbol(self):
        """The Edit dialog's Import... on the Symbols tab: the same browser
        as for footprints and devices, titled "Eagle", with the libraries'
        symbols and no Pads or Smds boxes (Eagle's); OK copies the symbol
        in."""
        b = self.launch(os.path.join(BASE, "beagle-test.lbr"),
                        libraries=[SPARE_LBR])
        w = self.front(b, self.drawing(b, "library"))
        self.lib_menu(b, w, "Library", "Manage symbols...")
        b.native_click("dlg:Import...@Edit")
        b.wait(8)
        self.assertIn("Eagle", [q["name"] for q in b.windows()])
        mine = {x["name"] for x in self.buttons_in(b, "Eagle")}
        self.assertNotIn("check:Pads", mine)
        self.assertNotIn("check:Smds", mine)
        b.native_click("tree:" + SPARE + "@Eagle")
        for _ in range(40):
            b.wait(5)
            sy = [x["name"] for x in self.buttons_in(b, "Eagle") if x["name"].endswith(":" + SPARE_SYM)]
            if sy:
                break
        self.assertTrue(sy, sorted(x["name"] for x in self.buttons_in(b, "Eagle")))
        b.native_click(sy[0] + "@Eagle")
        b.wait(3)
        b.native_click("dlg:OK@Eagle")
        b.wait(8)
        self.assertNotIn("Eagle", [q["name"] for q in b.windows()])
        mine = {x["name"] for x in self.buttons_in(b, "Edit")}
        self.assertIn("item:" + SPARE_SYM, mine)

    def test_library_import_and_value(self):
        """The Edit dialog's Import...: Eagle's ADD browser titled "Eagle"
        over the libraries in use (footprints here), OK copying the chosen
        one into the library. The device editor's Value...: a menu "off" /
        "on" (VALUE OFF / ON)."""
        b = self.launch(os.path.join(BASE, "beagle-test.lbr"),
                        libraries=[SPARE_LBR])
        w = self.front(b, self.drawing(b, "library"))
        self.lib_menu(b, w, "Library", "Manage packages...")
        b.native_click("dlg:Import...@Edit")
        b.wait(8)
        names = [q["name"] for q in b.windows()]
        self.assertIn("Eagle", names)
        self.assertIn("Edit", names)
        b.native_click("tree:" + SPARE + "@Eagle")
        # The library is read in the background ("reading..." until then).
        for _ in range(40):
            b.wait(5)
            pk = [x["name"] for x in self.buttons_in(b, "Eagle") if x["name"].endswith(":" + SPARE_PKG)]
            if pk:
                break
        self.assertTrue(pk, sorted(x["name"] for x in self.buttons_in(b, "Eagle")))
        b.native_click(pk[0] + "@Eagle")
        b.wait(3)
        b.native_click("dlg:OK@Eagle")
        b.wait(8)
        self.assertNotIn("Eagle", [q["name"] for q in b.windows()])
        mine = {x["name"] for x in self.buttons_in(b, "Edit")}
        self.assertIn("item:" + SPARE_PKG, mine)
        # A device's Value...
        b.native_click("tab:Devices@Edit")
        b.wait(5)
        b.native_click("item:R@Edit")
        b.wait(3)
        b.native_click("dlg:OK@Edit")
        b.wait(8)
        w = self.drawing(b, "library")
        before = set(q["name"] for q in b.windows())
        self.lib_menu(b, w, "Edit", "Value...")
        pops = self.new_popups(b, before)
        self.assertEqual(len(pops), 1, [q["name"] for q in b.windows()])
        items = sorted(x["name"] for x in self.buttons_in(b, pops[0]["name"]))
        self.assertEqual(items, ["item:off", "item:on"])
        b.native_click("item:on@" + pops[0]["name"])
        b.wait(5)
        out = os.path.join(self.work, "val.lbr")
        b.exec_("WRITE '%s';" % out)
        b.wait(5)
        with open(out, encoding="utf-8") as f:
            self.assertRegex(f.read(), r'<deviceset name="R"[^>]*uservalue="yes"')

    def test_selection_question(self):
        """Eagle's selection question in the GUI: DELETE clicked on a via
        where a wire ends asks "Select '...Via: 1-16'? (left=yes,
        right=next, ESC=cancel)"; right offers the next object, left takes
        it."""
        b = self.launch(ROUTED)
        w = self.front(b, self.drawing(b, "board"))
        (x, y), q, _ = VIA_ASK
        b.exec_("GRID MM; WINDOW (%g %g); WINDOW 4; DELETE" % (x, y), window=w["number"])
        b.wait(5)
        self.assertEqual(self.drawing(b, "board")["prompt"], "Left-click to select object to delete")
        p = b.to_screen(x, y, window=w["number"])
        b.native_click(x=p["x"], y=p["y"])
        b.wait(5)
        q = "Select '%s'? (left=yes, right=next, ESC=cancel)" % q[0]
        self.assertEqual(self.drawing(b, "board")["prompt"], q)
        b.native_click(x=p["x"], y=p["y"], button="r")
        b.wait(5)
        self.assertNotEqual(self.drawing(b, "board")["prompt"], q)
        b.key("esc")
        b.wait(5)
        self.assertEqual(self.drawing(b, "board")["prompt"], "Left-click to select object to delete")

    def test_idle_selection(self):
        """With no command, Eagle's click selects: on a via where wires end
        it asks first, right offers the next object, left selects it and
        Eagle is idle again; a press and drag on the via moves it without
        asking, the wires there keeping their angles (Preserve Angles)."""
        path = ROUTED
        b = self.launch(path)
        w = self.front(b, self.drawing(b, "board"))
        (x, y), (first, second), drag = VIA_ASK
        b.exec_("GRID MM; WINDOW 4; WINDOW (%g %g);" % (x, y), window=w["number"])
        b.wait(5)
        p = b.to_screen(x, y, window=w["number"])
        b.native_click(x=p["x"], y=p["y"])
        b.wait(5)
        q = "Select '%s'? (left=yes, right=next, ESC=cancel)" % first
        self.assertEqual(self.drawing(b, "board")["prompt"], q)
        b.native_click(x=p["x"], y=p["y"], button="r")
        b.wait(5)
        self.assertEqual(self.drawing(b, "board")["prompt"],
                         "Select '%s'? (left=yes, right=next, ESC=cancel)" % second)
        b.native_click(x=p["x"], y=p["y"])
        b.wait(5)
        self.assertNotIn("Select '", self.drawing(b, "board")["prompt"])
        self.assertEqual(self.front(b, w).get("command") or "", "")
        b.key("esc")
        b.wait(3)
        # A right click: the menu, the object named in the status bar.
        b.native_click(x=p["x"], y=p["y"], button="r")
        b.wait(5)
        self.assertEqual(self.drawing(b, "board")["prompt"],
                         first + " Left-click & drag to define group "
                         "(or left-click to start defining a group polygon)")
        b.key("esc")
        b.wait(3)
        self.assertNotIn("Signal:", self.drawing(b, "board")["prompt"])
        # (A via half way between grid points is pressed a hair off its
        # centre, and so is the drop then, for the snapping to be sure.)
        (fx, fy), (tx, ty), wants = drag
        f = b.to_screen(fx, fy, window=w["number"])
        t = b.to_screen(tx, ty, window=w["number"])
        b.native_drag(f["x"], f["y"], t["x"], t["y"])
        b.wait(5)
        self.assertEqual(self.front(b, w).get("command") or "", "", "not idle after the drag")
        out = os.path.join(self.work, "idle.brd")
        b.exec_("WRITE '%s';" % out, window=w["number"])
        b.wait(5)
        with open(out, encoding="utf-8") as f:
            s = f.read()
        # As Eagle's drag.
        for want in wants:
            self.assertIn(want, s, "\n".join(l for l in s.splitlines() if "<via" in l))

    def test_change_package(self):
        """CHANGE PACKAGE clicked on a part opens Eagle's "Change package of
        <part>": the device's variants with the current one selected; OK
        gives the part the one chosen, and its element the new
        footprint."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), os.path.join(PAIR, NAME + ".brd"))
        sch, brd = self.drawing(b, "schematic"), self.drawing(b, "board")
        w = self.front(b, sch)
        # The part (the synthetic pair's C2), where, its variant, the one
        # chosen and the package that has.
        part, (x, y), cur, new, dev, pac = pick(
            "test_ui/change package",
            ("C2", (81.28, 152.4), "C-0805", "C-1206", "-1206", "C1206"))
        b.exec_("GRID MM; WINDOW 4; WINDOW (%g %g); CHANGE PACKAGE" % (x, y), window=w["number"])
        b.wait(5)
        p = b.to_screen(x, y, window=w["number"])
        b.native_click(x=p["x"], y=p["y"])
        b.wait(5)
        dlg = "Change package of " + part
        self.assertIsNotNone(self.ui_window(b, dlg), [x["name"] for x in b.windows()])
        items = dict((x["name"], x) for x in self.buttons_in(b, dlg))
        self.assertIn("item:" + new, items)
        self.assertTrue(items["item:" + cur].get("open"), items["item:" + cur])
        b.native_click("item:" + new + "@" + dlg)
        b.wait(3)
        b.native_click("dlg:OK@" + dlg)
        b.wait(5)
        self.assertIsNone(self.ui_window(b, dlg), "OK did not close the dialog")
        outs = os.path.join(self.work, "pkg.sch"), os.path.join(self.work, "pkg.brd")
        b.exec_("WRITE '%s';" % outs[0], window=sch["number"])
        b.exec_("WRITE '%s';" % outs[1], window=brd["number"])
        b.wait(5)
        with open(outs[0], encoding="utf-8") as f:
            self.assertRegex(f.read(), r'<part name="%s" [^>]*device="%s"' % (part, re.escape(dev)))
        with open(outs[1], encoding="utf-8") as f:
            self.assertRegex(f.read(), r'<element name="%s" [^>]*package="%s"' % (part, re.escape(pac)))

    def test_change_technology(self):
        """TECHNOLOGY clicked on a part in a schematic opens Eagle's "Change
        technology of <part>": the device with each technology
        (74HC00N...), the current one selected; OK gives the part the one
        chosen, and its element the new value."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), os.path.join(PAIR, NAME + ".brd"))
        sch, brd = self.drawing(b, "schematic"), self.drawing(b, "board")
        w = self.front(b, sch)
        # The part (the synthetic pair's U3), where, its technology, the
        # variations with Show all, one of them, the one chosen.
        part, (x, y), cur, nall, other, new, tech = pick(
            "test_ui/change technology",
            ("U3", (172.72, 157.48), "74HC00N", 4, "74LV00D", "74LV00N", "LV"))
        b.exec_("GRID MM; WINDOW 4; WINDOW (%g %g); TECHNOLOGY" % (x, y), window=w["number"])
        b.wait(5)
        self.assertEqual(self.drawing(b, "schematic")["prompt"], "Left-click on object to change Technology")
        p = b.to_screen(x, y, window=w["number"])
        b.native_click(x=p["x"], y=p["y"])
        b.wait(5)
        dlg = "Change technology of " + part
        self.assertIsNotNone(self.ui_window(b, dlg), [x["name"] for x in b.windows()])
        items = dict((x["name"], x) for x in self.buttons_in(b, dlg))
        self.assertTrue(items["item:" + cur].get("open"), items.get("item:" + cur))
        # Show all device variations: every variant with every technology.
        b.native_click("check:Show all device variations@" + dlg)
        b.wait(3)
        items = [x["name"] for x in self.buttons_in(b, dlg) if x["name"].startswith("item:")]
        self.assertEqual(len(items), nall, items)
        self.assertIn("item:" + other, items)
        b.native_click("check:Show all device variations@" + dlg)
        b.wait(3)
        b.native_click("item:" + new + "@" + dlg)
        b.wait(3)
        b.native_click("dlg:OK@" + dlg)
        b.wait(5)
        outs = os.path.join(self.work, "tech.sch"), os.path.join(self.work, "tech.brd")
        b.exec_("WRITE '%s';" % outs[0], window=sch["number"])
        b.exec_("WRITE '%s';" % outs[1], window=brd["number"])
        b.wait(5)
        with open(outs[0], encoding="utf-8") as f:
            self.assertRegex(f.read(), r'<part name="%s" [^>]*technology="%s"' % (part, tech))
        with open(outs[1], encoding="utf-8") as f:
            self.assertRegex(f.read(), r'<element name="%s" [^>]*value="%s"' % (part, new))

    def test_parameter_toolbar_miter(self):
        """Radius: and Straight/Round miter wire as Eagle's: a radius of 1
        mm, round, rounds the corner LINE's bend makes (curve 90 from
        (159 150) to (160 151), as Eagle's MITER 1)."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("GRID MM; LAYER 21; SET WIRE_BEND 0; LINE", window=w["number"])
        b.wait(5)
        names = {x["name"]: x for x in self.buttons_in(b, w["title"])}
        for n in ("field:Radius:", "radio:Straight miter wire", "radio:Round miter wire"):
            self.assertIn(n, names)
        b.native_click("field:Radius:@" + w["title"])
        b.wait(2)
        b.type("1")
        b.key("enter")
        b.wait(3)
        b.native_click("radio:Round miter wire@" + w["title"])
        b.wait(3)
        b.exec_("(150 150) (160 160);", window=w["number"])
        b.wait(4)
        out = os.path.join(self.work, "miter.brd")
        b.exec_("WRITE '%s';" % out, window=w["number"])
        b.wait(4)
        with open(out, encoding="utf-8") as f:
            self.assertIn('<wire x1="159" y1="150" x2="160" y2="151" width="0.1524" layer="21" curve="90"/>', f.read())

    def test_bga_settings(self):
        """FANOUT's BGA Autorouter opens Eagle's "BGA Settings": U2 moved
        to the BGAs, its signal S1 kept off layer 1 in "Edit BGA signals
        of U2" > Edit > Layers, and OK stores "(LAYERS (-1 S1))" in U2's
        BGA attribute (not displayed) and routes U2's escapes (S6's and
        S7's, as Eagle's AUTO BGA)."""
        b = self.launch(os.path.join(BASE, "fanout.brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("FANOUT", window=w["number"])
        b.wait(5)
        b.native_click("check:BGA Autorouter@" + w["title"])
        b.wait(5)
        dlg = "BGA Settings"
        self.assertIsNotNone(self.ui_window(b, dlg), [x["name"] for x in b.windows()])
        names = [x["name"] for x in self.buttons_in(b, dlg)]
        self.assertIn("item:U2", names)
        self.assertNotIn("item:U1", names)  # an SO8: not enough SMDs
        b.native_click("dlg:>>@" + dlg)
        b.wait(3)
        b.native_click("dlg:Edit BGA@" + dlg)
        b.wait(5)
        edit = "Edit BGA signals of U2"
        self.assertIsNotNone(self.ui_window(b, edit), [x["name"] for x in b.windows()])
        b.native_click("item:S1@" + edit)
        b.wait(3)
        b.native_click("dlg:Edit@" + edit)
        b.wait(5)
        self.assertIsNotNone(self.ui_window(b, "Layers"), [x["name"] for x in b.windows()])
        b.native_click("item:16@Layers")
        b.wait(3)
        b.native_click("dlg:OK@Layers")
        b.wait(3)
        b.native_click("dlg:OK@" + edit)
        b.wait(3)
        b.native_click("dlg:OK@" + dlg)
        b.wait(5)
        self.assertIsNone(self.ui_window(b, dlg), "OK did not close the dialog")
        out = os.path.join(self.work, "bga.brd")
        b.exec_("WRITE '%s';" % out, window=w["number"])
        b.wait(4)
        with open(out, encoding="utf-8") as f:
            data = f.read()
        self.assertIn('<attribute name="BGA" value="(LAYERS (-1 S1))" x="60" y="50" size="1.778" layer="27" display="off"/>', data)
        self.assertIn('<wire x1="60.5" y1="50.5" x2="61" y2="51" width="0.1524" layer="1"/>', data)
        self.assertIn('<wire x1="59" y1="50" x2="59.5" y2="50.5" width="0.1524" layer="1"/>', data)

    def test_parameter_toolbar_net(self):
        """NET's parameter toolbar as Eagle's schematic NET: the bend,
        Style:, Net class:, Radius: and the miter; no Width:."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        b.exec_("NET", window=w["number"])
        b.wait(5)
        names = {x["name"]: x for x in self.buttons_in(b, w["title"])}
        for n in ("combo:##Style:", "combo:##Net class:", "field:Radius:", "radio:Straight miter wire"):
            self.assertIn(n, names)
        self.assertNotIn("field:Width:", names)

    def test_parameter_toolbar_disconnect_violations_breakout(self):
        """MOVE's Disconnect and FANOUT's Allow Violations are check boxes
        that keep their state; NET's Pin Breakout opens Breakout Pins
        (Eagle)."""
        b = self.launch(ROUTED)
        w = self.front(b, self.drawing(b, "board"))
        for cmd, box in (("MOVE", "check:Disconnect"), ("FANOUT", "check:Allow Violations")):
            b.native_click(cmd + "@" + w["title"])
            b.wait(4)
            names = {x["name"]: x for x in self.buttons_in(b, w["title"])}
            self.assertIn(box, names, cmd)
            self.assertFalse(names[box].get("open"), cmd)
            b.native_click(box + "@" + w["title"])
            b.wait(3)
            names = {x["name"]: x for x in self.buttons_in(b, w["title"])}
            self.assertTrue(names[box].get("open"), "%s: %s did not stay on" % (cmd, box))
        b.native_click("MOVE@" + w["title"])
        b.wait(3)
        # Disconnect: R1 moves alone, its tracks stay (airwires join them:
        # where to, the signal and its airwires then, as Eagle's).
        to, signal, nair = pick("test_ui/disconnect", ("(20 50)", "RST", 2))
        out = os.path.join(self.work, "disc.brd")
        b.exec_("GRID MM; MOVE R1 %s; WRITE '%s';" % (to, out), window=w["number"])
        b.wait(5)
        r = ET.parse(out).getroot().find("drawing/board")
        sig = [s for s in r.find("signals") if s.get("name") == signal][0]
        air = [x for x in sig if x.tag == "wire" and x.get("layer") == "19"]
        self.assertEqual(len(air), nair, "no airwire from the track left behind")
        self.front(b, self.drawing(b, "board"))
        b2 = self.launch(testfix.path(os.path.join(BASE, "{base}.sch")))
        sw = self.front(b2, self.drawing(b2, "schematic"))
        b2.native_click("NET@" + sw["title"])
        b2.wait(4)
        b2.native_click("check:Pin Breakout@" + sw["title"])
        b2.wait(4)
        self.assertTrue(any(q["name"].startswith("Breakout Pins") and q.get("modal") for q in b2.windows()),
                        "no Breakout Pins dialog")

    def test_parameter_toolbar_line(self):
        """LINE's parameter toolbar as Eagle's: the bend, Width: (in the
        grid's unit, with a list) and Style:; a line drawn after choosing
        longdash and 0.5mm has them."""  # (LAYER typed: not under test)
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        b.native_click("LINE@" + w["title"])
        b.wait(5)
        names = {x["name"]: x for x in self.buttons_in(b, w["title"])}
        for n in ("combo:##choice", "field:Width:", "combo:##Width:", "combo:##Style:"):
            self.assertIn(n, names)
        self.assertEqual(self.drawing(b, "schematic")["prompt"], "Left-click to start line")
        before = set(q["name"] for q in b.windows())
        b.native_click("combo:##Style:@" + w["title"])
        b.wait(4)
        pop = self.new_popups(b, before)[0]["name"]
        self.assertEqual(sorted(x["name"] for x in self.buttons_in(b, pop)),
                         ["item:continuous", "item:dashdot", "item:longdash", "item:shortdash"])
        b.native_click("item:longdash@" + pop)
        b.wait(4)
        # The width shown is the current layer's (a schematic's nets have
        # their own): the layer first.
        b.exec_("LAYER 94;", window=w["number"])
        b.wait(3)
        b.native_click("field:Width:@" + w["title"])
        b.wait(2)
        b.type("0.5mm")
        b.key("enter")
        b.wait(4)
        # (In the grid's unit: the synthetic schematic is on mm.)
        self.assertEqual({x["name"]: x for x in self.buttons_in(b, w["title"])}["field:Width:"]["value"],
                         pick("test_ui/line width", "0.5"))
        b.exec_("GRID MM; (300 300) (320 300);", window=w["number"])
        b.wait(4)
        out = os.path.join(self.work, "line.sch")
        b.exec_("WRITE '%s';" % out, window=w["number"])
        b.wait(4)
        with open(out, encoding="utf-8") as f:
            self.assertIn('<wire x1="300" y1="300" x2="320" y2="300" width="0.5" layer="94" style="longdash"/>', f.read())

    def test_parameter_toolbar_angle(self):
        """ROTATE's parameter toolbar: Angle: (90, Eagle's default; 45
        steps in a board), Without/With spin flag, Unmirrored/Mirrored;
        a click rotates by the angle chosen."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.native_click("ROTATE@" + w["title"])
        b.wait(5)
        names = {x["name"]: x for x in self.buttons_in(b, w["title"])}
        for n in ("field:Angle:", "combo:##Angle:", "radio:Without spin flag", "radio:With spin flag",
                  "radio:Unmirrored", "radio:Mirrored"):
            self.assertIn(n, names)
        self.assertEqual(names["field:Angle:"]["value"], "90")
        before = set(q["name"] for q in b.windows())
        b.native_click("combo:##Angle:@" + w["title"])
        b.wait(4)
        pop = self.new_popups(b, before)[0]["name"]
        self.assertIn("item:45", [x["name"] for x in self.buttons_in(b, pop)])
        b.native_click("item:45@" + pop)
        b.wait(4)
        self.assertEqual({x["name"]: x for x in self.buttons_in(b, w["title"])}["field:Angle:"]["value"], "45")
        got = b.properties("R1", window=w["number"])
        props = dict((x["name"], x["value"]) for x in got["properties"])
        a0 = float(props.get("Angle") or 0)
        x, y = [float(v) for v in props["Position"].split()]
        unit = {"in": 25.4, "mil": 0.0254, "mm": 1.0, "mic": 0.001}[self.drawing(b, "board")["unit"]]
        b.exec_("(%gmm %gmm)" % (x * unit, y * unit), window=w["number"])
        b.wait(4)
        got = b.properties("R1", window=w["number"])
        props = dict((x["name"], x["value"]) for x in got["properties"])
        self.assertEqual(float(props.get("Angle") or 0), (a0 + 45) % 360)

    def test_erc_from_board(self):
        """Tools > ERC in the board runs the schematic's ERC, as Eagle: the
        schematic's window comes forward with "ERC Errors". A board
        without a schematic: "The Erc command can only be used with a
        schematic!"."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"), os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "board"))
        self.lib_menu(b, w, "Tools", "ERC")
        self.assertEqual([z["title"].split(" - ")[0][2:] if z["title"][:1].isdigit() else z["title"]
                          for z in b.zorder()][:3], ["ERC Errors", "Schematic", "Board"])
        self.assertEqual(self.drawing(b, "board")["error"], "")
        alone = os.path.join(self.work, "alone")
        os.makedirs(alone, exist_ok=True)
        shutil.copy(os.path.join(PAIR, NAME + ".brd"), alone)
        b2 = Beagle.launch([os.path.join(alone, NAME + ".brd")], single=False, exe=os.environ.get("BEAGLE_EXE"))
        self.addCleanup(b2.close)
        b2.wait(8)
        with self.assertRaises(BeagleError) as got:
            b2.exec_("ERC;")
        self.assertEqual(str(got.exception), "The Erc command can only be used with a schematic!")

    def test_update_dialog(self):
        """Library > Update...: Eagle's "Update" dialog, the libraries
        listed, Update disabled until one is chosen. (One library folder:
        with Eagle's managed libraries the same names come twice.)"""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"), libraries=[os.path.join(BASE, "beagle-test.lbr")])
        w = self.front(b, self.drawing(b, "board"))
        before = set(q["name"] for q in b.windows())
        b.native_click("menu:Library@" + w["title"])
        b.wait(5)
        p = [q for q in b.windows() if q["name"] not in before][0]["name"]
        b.native_click("item:Update...@" + p)
        b.wait(8)
        self.assert_dialog(b, "Update", w["title"], esc=False)
        mine = {x["name"]: x for x in b.buttons() if x["window"] == "Update"}
        self.assertTrue(mine["dlg:Update"]["disabled"])
        libs = [n for n in mine if n.startswith("item:")]
        self.assertTrue(libs, "no libraries listed")
        # A click over the row's Description picks it too, as Eagle's.
        it = mine[libs[0]]
        dlg = [q for q in b.windows() if q["name"] == "Update"][0]
        b.native_click(x=dlg["x"] + dlg["w"] * 0.8, y=it["y"] + it["h"] / 2)
        b.wait(5)
        mine = {x["name"]: x for x in b.buttons() if x["window"] == "Update"}
        self.assertFalse(mine["dlg:Update"]["disabled"])
        b.key("esc")
        b.wait(5)

    def test_script_dialog(self):
        """File > Execute Script...: Eagle's "Script" dialog (not a file
        dialog): the scripts of a script directory with their leading
        comment as the description; OK runs the chosen one."""
        sdir = os.path.join(self.work, "scripts")
        os.makedirs(sdir, exist_ok=True)
        with open(os.path.join(sdir, "mark-it.scr"), "w") as f:
            f.write("# Mark it\n#\n# Adds a text.\nGRID MM; LAYER 21; TEXT 'SCRIPTED' (5 5);\n")
        b = self.launch(os.path.join(PAIR, NAME + ".brd"), settings={"ScriptPath": [sdir]})
        w = self.front(b, self.drawing(b, "board"))
        before = set(q["name"] for q in b.windows())
        b.native_click("menu:File@" + w["title"])
        b.wait(5)
        p = [q for q in b.windows() if q["name"] not in before][0]["name"]
        b.native_click("item:Execute Script...@" + p)
        b.wait(8)
        self.assert_dialog(b, "Script", w["title"], esc=False)
        b.native_click("item:mark-it@Script")
        b.wait(5)
        b.native_click("dlg:OK@Script")
        b.wait(8)
        out = os.path.join(self.work, "scripted.brd")
        b.exec_("WRITE '%s';" % out.replace("\\", "/"), window=w["number"])
        b.wait(5)
        with open(out, encoding="utf-8") as f:
            self.assertIn(">SCRIPTED<", f.read())

    def test_value_prompt(self):
        b, w = self.schematic()
        x, y = schematic_objects(os.path.join(self.work, NAME + ".sch"))["Part"]
        b.exec_("VALUE (%gmm %gmm)" % (x, y), window=w["number"])
        b.wait(5)
        self.assert_dialog(b, "Value", w["title"])

    def test_text_prompt(self):
        """TEXT without a text asks for it: Eagle's box of several lines."""
        b, w = self.schematic()
        b.exec_("TEXT", window=w["number"])
        b.wait(5)
        self.assert_dialog(b, "Text", w["title"])

    def test_supply_pin_on_a_net(self):
        """A supply symbol placed on a net's end asks whether the net takes
        the supply's name (Eagle: "Rename net segment 'N$1' by supply pin
        'GND'?"); Yes renames it, and the symbol is placed once."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), libraries=LIBS)
        w = self.front(b, self.drawing(b, "schematic"))
        # (On the drawing's 0.1 inch grid.)
        b.exec_("GRID MM; NET (299.72mm 0mm) (309.88mm 0mm); WINDOW (290mm -20mm) (320mm 20mm);", window=w["number"])
        b.exec_("ADD GND@beagle-test", window=w["number"])
        b.wait(5)
        p = b.to_screen(309.88, -2.54, window=w["number"])
        b.native_click(x=p["x"], y=p["y"])
        b.wait(5)
        self.assert_dialog(b, "Warning", w["title"], esc=False)
        self.assertEqual([x["name"] for x in sorted(self.buttons_in(b, "Warning"), key=lambda x: x["x"])], ["dlg:Yes", "dlg:No"], "Eagle's has no Cancel")
        b.native_click("dlg:Yes@Warning")
        b.wait(5)
        got = b.properties_at(305, 0, window=w["number"])
        props = dict((x["name"], x["value"]) for x in got["properties"])
        self.assertEqual(props.get("Name"), "GND", props)
        b.exec_("WRITE;", window=w["number"])
        with io.open(os.path.join(self.work, NAME + ".sch"), encoding="utf-8") as f:
            text = f.read()
            placed = text.count('x="309.88" y="-2.54"')
        self.assertEqual(placed, 1, "the GND symbol was placed %d times" % placed)

    def test_supply_pin_moved_onto_a_net(self):
        """A supply symbol moved so that its pin lands inside a net's wire
        asks, once it is moved, whether the net takes the supply's name
        (Eagle 9.6.1: "Rename net segment 'N$1' by supply pin 'GND'?" with
        Yes, No and Cancel); Yes renames the net, the pin joined to it."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), libraries=LIBS)
        w = self.front(b, self.drawing(b, "schematic"))
        n = w["number"]
        b.exec_("GRID MM; NET (299.72mm 0mm) (309.88mm 0mm); ADD GND@beagle-test (330.2mm -2.54mm);"
                " WINDOW (290mm -20mm) (340mm 20mm);", window=n)
        b.exec_("MOVE", window=n)
        b.wait(3)
        for x, y in [(330.2, -2.54), (304.8, -2.54)]:
            p = b.to_screen(x, y, window=n)
            b.native_click(x=p["x"], y=p["y"])
            b.wait(5)
        self.assert_dialog(b, "Warning", w["title"], esc=False)
        self.assertEqual([x["name"] for x in sorted(self.buttons_in(b, "Warning"), key=lambda x: x["x"])],
                         ["dlg:Yes", "dlg:No", "dlg:Cancel"])
        b.native_click("dlg:Yes@Warning")
        b.wait(5)
        got = b.properties_at(302, 0, window=n)
        props = dict((x["name"], x["value"]) for x in got["properties"])
        self.assertEqual(props.get("Name"), "GND", props)
        b.exec_("WRITE;", window=n)
        with io.open(os.path.join(self.work, NAME + ".sch"), encoding="utf-8") as f:
            text = f.read()
        self.assertEqual(text.count('x="304.8" y="-2.54"'), 1, "the GND symbol is not where it was dropped")

    # A part of NAND gates and a power gate: the synthetic U3 (gates A-D);
    # where its P is, where gate A is, a free spot.
    GATES = pick("test_ui/gates",
                 ("U3", (101.6, 132.08), (172.72, 157.48), ["item:A", "item:B", "item:C", "item:D", "item:P"],
                  (101.6, 121.92)))

    def invoke_gates(self):
        """INVOKE on GATES (gate A) after deleting its power gate P."""
        b, w = self.schematic()
        part, p, a, _, _ = self.GATES
        b.exec_("DELETE (%gmm %gmm); INVOKE (%gmm %gmm)" % (p + a), window=w["number"])
        b.wait(5)
        return b, w

    INVOKE = pick("test_ui/invoke title", "Invoke: U3  (N)")  # Eagle's title: the part and its device

    def test_invoke_dialog(self):
        """Clicking a gate with INVOKE asks which gate to place (Eagle's
        popup, "Invoke: U3  (N)")."""
        b, w = self.invoke_gates()
        self.assert_dialog(b, self.INVOKE, w["title"])

    def test_invoke_places_the_chosen_gate(self):
        """All the gates are listed (placed ones too: OK reads Show for
        them); the gate chosen hangs at the mouse and the next click places
        it (the right button rotates it)."""
        b, w = self.invoke_gates()
        items = dict((x["name"], x) for x in self.buttons_in(b, self.INVOKE))
        self.assertEqual(sorted(n for n in items if n.startswith("item:")), self.GATES[3])
        b.native_click("item:A@Invoke")
        b.wait(3)
        self.assertIn("dlg:Show", [x["name"] for x in self.buttons_in(b, self.INVOKE)])
        b.native_click("item:P@Invoke")
        b.wait(3)
        b.native_click("dlg:OK@Invoke")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, self.INVOKE), "OK did not close the Invoke dialog")
        fx, fy = self.GATES[4]
        p = b.to_screen(fx, fy, window=w["number"])
        b.native_click(x=p["x"], y=p["y"], button="r")
        b.wait(3)
        b.native_click(x=p["x"], y=p["y"])
        b.wait(5)
        got = b.properties_at(fx, fy, window=w["number"])
        props = dict((x["name"], x["value"]) for x in got["properties"])
        self.assertEqual((props.get("Name"), props.get("Gate", "").split()[0], props.get("Angle")),
                         (self.GATES[0], "P", "90"), props)

    def test_dialog_of_the_window_in_back(self):
        """A dialog of a drawing whose window is behind another opens on
        that drawing's window, in front of everything."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), os.path.join(PAIR, NAME + ".brd"))
        sch, brd = self.drawing(b, "schematic"), self.drawing(b, "board")
        b.front(window=brd["number"])
        b.wait(5)
        b.exec_("DISPLAY;", window=sch["number"])
        b.wait(5)
        self.assert_dialog(b, "Visible Layers", sch["title"], refocus=False)


# --- the Settings dialog (SET, as Eagle 9.6.1's) --------------------------------


class Settings(UITest):
    """SET opens Eagle's "Settings": tabs Colors, DRC, Drill and Misc; the
    Misc tab's controls are SET parameters."""

    def open(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        return b, w

    def items(self, b):
        return dict((x["name"], x) for x in self.buttons_in(b, "Settings"))

    def tab(self, b, name):
        b.native_click("tab:%s@Settings" % name)
        b.wait(5)
        return self.items(b)

    def test_tabs(self):
        b, w = self.open()
        b.exec_("SET;", window=w["number"])
        b.wait(5)
        tabs = sorted((x for x in self.buttons_in(b, "Settings") if x["name"].startswith("tab:")), key=lambda x: x["x"])
        self.assertEqual([x["name"] for x in tabs], ["tab:Colors", "tab:DRC", "tab:Drill", "tab:Misc"])
        drill = self.tab(b, "Drill")
        for n in ["dlg:New", "dlg:Change", "dlg:Delete", "dlg:Add", "dlg:Set"]:
            self.assertIn(n, drill)
        self.assertEqual(drill["field:Diameter"]["value"], "80mil")
        self.assertIn("check:Live DRC", self.tab(b, "DRC"))

    def test_misc_shows_and_sets_options(self):
        """A typed SET shows in the dialog; a box ticked off there is the
        SET parameter off (OK), and shows so when the dialog opens again."""
        b, w = self.open()
        b.exec_("SET OPTIMIZING OFF; SET CATCH_FACTOR 0.1;", window=w["number"])
        b.exec_("SET;", window=w["number"])
        b.wait(5)
        misc = self.tab(b, "Misc")
        self.assertFalse(misc["check:Optimizing"]["open"])
        self.assertTrue(misc["check:Beep"]["open"])
        self.assertEqual(misc["field:Catch factor"]["value"], "10")
        b.native_click("check:Display pad names@Settings")
        b.wait(3)
        b.native_click("dlg:OK@Settings")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Settings"))
        b.exec_("SET;", window=w["number"])
        b.wait(5)
        misc = self.tab(b, "Misc")
        self.assertFalse(misc["check:Display pad names"]["open"])
        self.assertFalse(misc["check:Optimizing"]["open"])

    def test_cancel_keeps_the_options(self):
        b, w = self.open()
        b.exec_("SET;", window=w["number"])
        b.wait(5)
        self.tab(b, "Misc")
        b.native_click("check:Beep@Settings")
        b.wait(3)
        b.native_click("dlg:Cancel@Settings")
        b.wait(5)
        b.exec_("SET;", window=w["number"])
        b.wait(5)
        self.assertTrue(self.tab(b, "Misc")["check:Beep"]["open"])


# --- the Net classes dialog (as Eagle 9.6.1's, driven with refharness ui) ----

# The board's classes on Eagle's Rules tab: name, width, drill, and the
# clearance matrix row (to classes 0..n).
EAGLE_RULES = pick("test_ui/class rules", [
    ("default", "10mil", "0mil", ["10mil"]),
    ("POWER", "0.6mm", "0mil", ["0.3mm", "0.3mm"]),
    ("ground", "0.8mm", "0.5mm", ["0mil", "0mil", "0.35mm"]),
    ("analog", "0mil", "0mil", ["0.5mm", "0.5mm", "0.5mm", "0.25mm"]),
])
# The Classes tab (as Eagle shows it): the No Member nets with default
# selected, the first members; the power class, its members, the net moved
# into it (where it lands), a search and a net it finds.
CLASS_TAB = pick("test_ui/class tab",
                 {"no": ["VRAW", "VIN", "GND", "VCC", "+3V3", "SENSE0", "SIG_A"],
                  "mem": ["RST", "CLK", "SENSE1", "IN2", "LIM"],
                  "power": "POWER", "members": ["VRAW", "VIN", "VCC", "+3V3"], "net": "CLK",
                  "moved": ["VRAW", "VIN", "VCC", "+3V3", "CLK"], "search": "SE", "found": "SENSE0"})


class NetClasses(UITest):
    """Eagle's Net classes dialog: Classes tab (nets moved between No
    Member and Member of the selected class) and Rules tab (values, the
    clearance matrix, folding it asks first)."""

    def open_classes(self, path=None):
        b = self.launch(path or os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board" if (path or "").endswith(".brd") or not path else "schematic"))
        b.exec_("CLASS;", window=w["number"])
        b.wait(5)
        self.assertIsNotNone(self.ui_window(b, "Net classes"), "CLASS; opened no Net classes dialog")
        return b, w

    def mine(self, b):
        return dict((x["name"], x) for x in self.buttons_in(b, "Net classes"))

    def lists(self, b):
        """The class list, the No Member and the Member list, top down."""
        mine = self.buttons_in(b, "Net classes")
        no_x = [x for x in mine if x["name"] == "field:No Member"][0]["x"]
        mem_x = [x for x in mine if x["name"] == "field:Member"][0]["x"]
        items = sorted((x for x in mine if x["name"].startswith("item:")), key=lambda x: x["y"])
        classes = [x["name"][5:] for x in items if x["x"] < no_x - 5]
        no = [x["name"][5:] for x in items if no_x - 5 <= x["x"] < mem_x - 5]
        mem = [x["name"][5:] for x in items if x["x"] >= mem_x - 5]
        return classes, no, mem

    def click(self, b, name):
        b.native_click(name + "@Net classes")
        b.wait(5)

    def test_dialog(self):
        b, w = self.open_classes()
        self.assert_dialog(b, "Net classes", w["title"])

    def test_classes_tab(self):
        """Tabs Classes and Rules; the classes in order; for the default
        class: nets in the board's order, Remove, > and < and << disabled,
        >> enabled (Eagle's states)."""
        b, w = self.open_classes()
        m = self.mine(b)
        for t in ("tab:Classes", "tab:Rules"):
            self.assertIn(t, m)
        classes, no, mem = self.lists(b)
        self.assertEqual(classes, [r[0] for r in EAGLE_RULES])
        self.assertEqual(no, CLASS_TAB["no"])
        self.assertEqual(mem[:5], CLASS_TAB["mem"])
        states = dict((n, m[n]["disabled"]) for n in ("dlg:Remove", "dlg:>", "dlg:>>", "dlg:<", "dlg:<<"))
        self.assertEqual(states, {"dlg:Remove": True, "dlg:>": True, "dlg:>>": False, "dlg:<": True, "dlg:<<": True})

    def test_move_a_net_into_a_class(self):
        """The power class selected, then a net of no class (CLASS_TAB): > is
        enabled; > moves the net into the class (in the board's order); OK
        and WRITE save it."""
        b, w = self.open_classes()
        t = CLASS_TAB
        self.click(b, "item:" + t["power"])
        classes, no, mem = self.lists(b)
        self.assertEqual(mem, t["members"])
        self.assertFalse(self.mine(b)["dlg:Remove"]["disabled"])
        self.click(b, "item:" + t["net"])
        self.assertFalse(self.mine(b)["dlg:>"]["disabled"])
        self.click(b, "dlg:>")
        classes, no, mem = self.lists(b)
        self.assertEqual(mem, t["moved"])
        self.assertNotIn(t["net"], no)
        self.click(b, "dlg:OK")
        self.assertIsNone(self.ui_window(b, "Net classes"))
        b.exec_("WRITE;", window=w["number"])
        with io.open(os.path.join(self.work, NAME + ".brd"), encoding="utf-8") as f:
            self.assertIn('<signal name="%s" class="1">' % t["net"], f.read())

    def test_search(self):
        """The search field keeps the nets containing the text."""
        b, w = self.open_classes()
        t = CLASS_TAB
        self.click(b, "item:" + t["power"])
        self.click(b, "field:No Member")
        b.type(t["search"])
        b.wait(5)
        classes, no, mem = self.lists(b)
        self.assertTrue(no)
        for n in no:
            self.assertIn(t["search"], n.upper())
        self.assertIn(t["found"], no)

    def test_add_and_remove(self):
        """Add makes "New Class" (selected); Remove takes it out again."""
        b, w = self.open_classes()
        self.click(b, "dlg:Add")
        classes, no, mem = self.lists(b)
        self.assertEqual(classes[-1], "New Class")
        self.assertFalse(self.mine(b)["dlg:Remove"]["disabled"])
        self.click(b, "dlg:Remove")
        classes, no, mem = self.lists(b)
        self.assertNotIn("New Class", classes)

    def rules(self, b):
        m = self.mine(b)
        out = []
        for n in range(len(EAGLE_RULES)):
            row = [m["field:name %d" % n]["value"], m["field:width %d" % n]["value"], m["field:drill %d" % n]["value"]]
            clr = []
            for k in range(n + 1):
                f = m.get("field:clearance %d %d" % (n, k))
                if f:
                    clr.append(f["value"])
            out.append((row[0], row[1], row[2], clr))
        return out

    def test_rules_tab(self):
        """Name, width, drill and the clearance matrix as Eagle shows them
        (mil or mm)."""
        b, w = self.open_classes()
        self.click(b, "tab:Rules")
        self.assertEqual(self.rules(b), EAGLE_RULES)
        for n in range(len(EAGLE_RULES)):
            self.assertIn("radio:%d" % n, self.mine(b))

    def test_fold_the_matrix(self):
        """<< asks first (Cancel keeps the matrix); OK keeps each class's
        own clearance only; >> shows the matrix again, the clearances
        between classes 0 (Eagle)."""
        b, w = self.open_classes()
        self.click(b, "tab:Rules")
        self.click(b, "dlg:<<")
        q = [x for x in b.windows() if x["modal"] and x["name"].startswith("Warning")]
        self.assertTrue(q, "<< did not ask")
        self.click_in(b, "dlg:Cancel", q[0]["name"])
        self.assertEqual(self.rules(b), EAGLE_RULES)
        self.click(b, "dlg:<<")
        q = [x for x in b.windows() if x["modal"] and x["name"].startswith("Warning")]
        self.click_in(b, "dlg:OK", q[0]["name"])
        own = [(n, wd, dr, [c[-1]]) for n, wd, dr, c in EAGLE_RULES]
        self.assertEqual(self.rules(b), own)
        self.assertIn("dlg:>>", self.mine(b))
        self.click(b, "dlg:>>")
        unfolded = [(n, wd, dr, ["0mil"] * (len(c) - 1) + [c[-1]]) for n, wd, dr, c in EAGLE_RULES]
        self.assertEqual(self.rules(b), unfolded)

    def click_in(self, b, name, window):
        b.native_click(name + "@" + window)
        b.wait(5)


# --- the design rules dialog and the DRC errors (as Eagle 9.6.1's) ----------

# The first Gerber file of Eagle's default CAM job: the synthetic board has
# two layers; with four the name has the layer's number.
TOP_GBR = pick("test_ui/top gerber", "copper_top.gbr")

DRC_TABS = ["File", "Layers", "Clearance", "Distance", "Sizes", "Annular Ring", "Shapes", "Supply", "Masks", "Misc"]

# The board's rules' name as Eagle's DRC title shows it: the synthetic pair
# has Eagle's own; rules that differ from the defaults read "default *".
DRC_TITLE = pick("test_ui/drc title", "DRC (default)")
# Eagle's DRC Errors groups after Check (the synthetic board: its unrouted
# connections only).
DRC_GROUPS = pick("test_ui/drc groups",
                  ["tree:Errors (52)", "tree:Airwire (52)", "tree:Approved (0)"])

# The board's values on Eagle's tabs (captured with refharness ui).
EAGLE_DRC_FIELDS = pick("test_ui/drc fields", {
    "Clearance": {"mdWireWire": "6mil", "mdWirePad": "6mil", "mdPadPad": "6mil", "mdWireVia": "6mil",
                  "mdPadVia": "6mil", "mdViaVia": "6mil", "mdSmdSmd": "6mil", "mdSmdPad": "6mil", "mdSmdVia": "6mil"},
    "Distance": {"mdCopperDimension": "40mil", "mdDrill": "6mil"},
    "Sizes": {"msWidth": "6mil", "msDrill": "0.35mm", "msMicroVia": "9.99mm", "msBlindViaRatio": "0.5"},
    "Annular Ring": {"rlMinPadTop": "10mil", "rvPadTop": "25", "rlMaxPadTop": "20mil", "rlMinViaOuter": "8mil",
                     "rvViaOuter": "25", "rlMaxViaOuter": "20mil", "rlMinMicroViaInner": "4mil",
                     "rvMicroViaInner": "25", "rlMaxMicroViaInner": "20mil"},
    "Shapes": {"srMinRoundness": "0mil", "srRoundness": "0", "srMaxRoundness": "0mil", "psElongationLong": "100",
               "psElongationOffset": "100"},
    "Supply": {"slThermalIsolate": "10mil"},
    "Masks": {"mlMinStopFrame": "4mil", "mvStopFrame": "100", "mlMaxStopFrame": "4mil", "mlMinCreamFrame": "0mil",
              "mvCreamFrame": "0", "mlMaxCreamFrame": "0mil", "mlViaStopLimit": "0mil"},
    "Misc": {"dpMaxLengthDifference": "10mm", "dpGapFactor": "2.5"},
})


class DesignRules(UITest):
    """Eagle's DRC dialog: title, tabs, fields and values, the layer stack,
    the buttons (Check, Select, Cancel, Apply; DRC *: OK), and what they
    do."""

    def open_drc(self, path=None, cmd="DRC;"):
        b = self.launch(path or os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_(cmd, window=w["number"])
        b.wait(5)
        dlg = [x["name"] for x in b.windows() if x["modal"]]
        self.assertTrue(dlg, "%s opened no dialog" % cmd)
        return b, w, dlg[0]

    def mine(self, b, dlg):
        return dict((x["name"], x) for x in self.buttons_in(b, dlg))

    def tab(self, b, dlg, name):
        b.native_click("tab:%s@%s" % (name, dlg))
        b.wait(5)

    def test_title_tabs_buttons(self):
        """The rules' name (DRC_TITLE), Eagle's tabs in order, and Check,
        Select, Cancel, Apply."""
        b, w, dlg = self.open_drc()
        self.assertEqual(dlg, DRC_TITLE)
        m = self.mine(b, dlg)
        tabs = sorted((x for x in self.buttons_in(b, dlg) if x["name"].startswith("tab:")), key=lambda x: x["x"])
        self.assertEqual([x["name"][4:] for x in tabs], DRC_TABS)
        for n in ("dlg:Check", "dlg:Select", "dlg:Cancel", "dlg:Apply"):
            self.assertIn(n, m)
        self.assert_dialog(b, dlg, w["title"])

    def test_title_of_stock_rules(self):
        """A board with the default rules: DRC (default); after a change
        and Apply: DRC (default *)."""
        b, w, dlg = self.open_drc(os.path.join(BASE, "empty.brd"))
        self.assertEqual(dlg, "DRC (default)")
        self.tab(b, dlg, "Sizes")
        b.native_click("field:msWidth@" + dlg)
        b.type("2")
        b.wait(3)
        b.native_click("dlg:Apply@" + dlg)
        b.wait(5)
        self.assertEqual([x["name"] for x in b.windows() if x["modal"]], ["DRC (default *)"])

    def test_edit_only(self):
        """DRC *: Design Rules (default), with OK, Cancel and Apply."""
        b, w, dlg = self.open_drc(os.path.join(BASE, "empty.brd"), "DRC *;")
        self.assertEqual(dlg, "Design Rules (default)")
        m = self.mine(b, dlg)
        self.assertIn("dlg:OK", m)
        self.assertNotIn("dlg:Check", m)
        self.assertNotIn("dlg:Select", m)

    def test_field_values(self):
        """Each tab's fields show Eagle's values (units as written, percent
        for fractions)."""
        b, w, dlg = self.open_drc()
        for tab, fields in EAGLE_DRC_FIELDS.items():
            self.tab(b, dlg, tab)
            m = self.mine(b, dlg)
            got = dict((k, m["field:" + k]["value"]) for k in fields if "field:" + k in m)
            self.assertEqual(got, fields, tab)

    def test_layers(self):
        """The layer table follows the setup; the layer count list and +
        give Eagle's standard setups."""
        b, w, dlg = self.open_drc()
        self.tab(b, dlg, "Layers")
        # Eagle's (the synthetic board has two layers).
        setup, plus, minus = pick("test_ui/drc layers",
                                  ("(1*16)", "(1+2*15+16)", "(1*16)"))
        self.assertEqual(self.mine(b, dlg)["field:layerSetup"]["value"], setup)
        b.native_click("dlg: + @" + dlg)
        b.wait(5)
        self.assertEqual(self.mine(b, dlg)["field:layerSetup"]["value"], plus)
        b.native_click("dlg: - @" + dlg)
        b.wait(5)
        self.assertEqual(self.mine(b, dlg)["field:layerSetup"]["value"], minus)

    def write(self, b, w):
        b.exec_("WRITE;", window=w["number"])
        with io.open(os.path.join(self.work, os.path.basename(w["path"])), encoding="utf-8") as f:
            return f.read()

    def test_apply_then_cancel_keeps_the_change(self):
        """Annular Ring's Diameter for pads (useDiameter 13 -> 15, as Eagle),
        Apply, Cancel: the change stays."""
        b, w, dlg = self.open_drc(os.path.join(BASE, "empty.brd"))
        self.tab(b, dlg, "Annular Ring")
        b.native_click("check:useDiameter 2@" + dlg)
        b.wait(3)
        b.native_click("dlg:Apply@" + dlg)
        b.wait(3)
        dlg2 = [x["name"] for x in b.windows() if x["modal"]][0]
        b.native_click("dlg:Cancel@" + dlg2)
        b.wait(5)
        self.assertEqual([x["name"] for x in b.windows() if x["modal"]], [])
        self.assertIn('name="useDiameter" value="15"', self.write(b, w))

    def test_check_opens_the_errors(self):
        """Check closes the dialog and opens DRC Errors with Eagle's groups
        and counts (DRC_GROUPS)."""
        b, w, dlg = self.open_drc()
        b.native_click("dlg:Check@" + dlg)
        b.wait(10)
        self.assertEqual([x["name"] for x in b.windows() if x["modal"]], [])
        names = set(x["name"] for x in b.buttons())
        for n in DRC_GROUPS:
            self.assertIn(n, names)

    def test_select_checks_an_area(self):
        """Select closes the dialog; two corners check only that rectangle
        (Eagle's help)."""
        b, w, dlg = self.open_drc()
        b.native_click("dlg:Select@" + dlg)
        b.wait(5)
        self.assertEqual([x["name"] for x in b.windows() if x["modal"]], [])
        self.assertEqual(self.drawing(b, "board")["command"], "DRC")
        # A corner of the board with no copper: no clearance errors there.
        for x, y in ((80, 5), (82, 3)):
            p = b.to_screen(x, y, window=w["number"])
            b.native_click(x=p["x"], y=p["y"])
            b.wait(5)
        names = set(x["name"] for x in b.buttons())
        self.assertNotIn("tree:Clearance (2)", names)


class IdleMouse(UITest):
    """With no command active, as Eagle (driven with refharness ui): a
    single click on a part leaves it in place; press, drag and release
    moves it, and the editor is idle again."""

    def position(self, b, w, name):
        b.exec_("WRITE;", window=w["number"])
        root = ET.parse(os.path.join(self.work, NAME + ".brd")).getroot()
        el = [e for e in root.iter("element") if e.get("name") == name][0]
        return float(el.get("x")), float(el.get("y"))

    # R1's origin, a grid it is on and a step of it, the view round it (the
    # synthetic R1 is on whole mm).
    R1, GRID, STEP, VIEW = pick("test_ui/drag",
                                ((20, 45), "GRID MM 1;", 2, "WINDOW (5 35) (35 55);"))

    def open(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_(self.GRID + " " + self.VIEW, window=w["number"])
        b.wait(5)
        return b, w

    def test_click_does_not_move(self):
        b, w = self.open()
        before = self.position(b, w, "R1")
        p = b.to_screen(self.R1[0], self.R1[1], window=w["number"])
        b.native_click(x=p["x"], y=p["y"])
        b.wait(3)
        q = b.to_screen(self.R1[0] + 6, self.R1[1] + 3, window=w["number"])
        b.native_click(x=q["x"], y=q["y"], button="move")
        b.wait(3)
        b.native_click(x=q["x"], y=q["y"])
        b.wait(3)
        self.assertNotEqual(self.front(b, w).get("command"), "MOVE")
        self.assertEqual(self.position(b, w, "R1"), before)

    def test_drag_moves(self):
        b, w = self.open()
        (x0, y0), d = self.R1, self.STEP
        p = b.to_screen(x0, y0, window=w["number"])
        q = b.to_screen(x0 + 2 * d, y0 + d, window=w["number"])
        b.native_drag(p["x"], p["y"], q["x"], q["y"])
        b.wait(5)
        self.assertEqual(self.front(b, w).get("command") or "", "", "not idle after the drag")
        x, y = self.position(b, w, "R1")
        self.assertAlmostEqual(x, x0 + 2 * d, places=2)
        self.assertAlmostEqual(y, y0 + d, places=2)


class Assign(UITest):
    """ASSIGN opens Eagle's Assign: keys and commands, OK, New, Change, Del,
    Cancel; Change opens "Change key assignment" with the key's modifiers
    and command."""

    def open(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("ASSIGN;", window=w["number"])
        b.wait(5)
        return b, w

    def items(self, b, win="Assign"):
        return dict((x["name"], x) for x in self.buttons_in(b, win))

    def test_window(self):
        b, w = self.open()
        names = [x["name"] for x in sorted(self.buttons_in(b, "Assign"), key=lambda x: (x["y"], x["x"]))]
        self.assertEqual([n for n in names if n.startswith("dlg:")], ["dlg:OK", "dlg:New", "dlg:Change", "dlg:Del", "dlg:Cancel"])
        self.assertIn("item:Alt+C", names)

    def test_change(self):
        b, w = self.open()
        b.native_click("item:Alt+C@Assign")
        b.wait(3)
        b.native_click("dlg:Change@Assign")
        b.wait(5)
        ch = self.items(b, "Change key assignment")
        self.assertEqual(ch["field:Assigned command"]["value"], "COPY")
        self.assertTrue(ch["check:Alt"]["open"])
        self.assertFalse(ch["check:Ctrl"]["open"])
        b.native_click("check:Ctrl@Change key assignment")
        b.wait(3)
        b.native_click("dlg:OK@Change key assignment")
        b.wait(5)
        names = self.items(b)
        self.assertIn("item:Ctrl+Alt+C", names)
        self.assertNotIn("item:Alt+C", names)

    def test_del_and_cancel(self):
        """Del takes the key out; Cancel keeps the assignments as they were."""
        b, w = self.open()
        b.native_click("item:Alt+C@Assign")
        b.wait(3)
        b.native_click("dlg:Del@Assign")
        b.wait(3)
        self.assertNotIn("item:Alt+C", self.items(b))
        b.native_click("dlg:Cancel@Assign")
        b.wait(5)
        b.exec_("ASSIGN;", window=w["number"])
        b.wait(5)
        self.assertIn("item:Alt+C", self.items(b))


class OptionsMenus(UITest):
    """Eagle's Options menus: Assign..., Set..., User interface..., Reset
    toolbars in the editors; Directories..., Backup / Locking..., User interface... in the
    Control Panel; and their dialogs."""

    def menu_items(self, b, menu_at):
        b.native_click(menu_at)
        b.wait(5)
        items = [x for x in b.buttons() if x["window"] == "Options" and x["name"].startswith("item:")]
        return [x["name"] for x in sorted(items, key=lambda x: x["y"])]

    def test_editor_menu(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        self.assertEqual(self.menu_items(b, "menu:Options@" + w["title"]),
                         ["item:Assign...", "item:Set...", "item:User interface...", "item:Reset toolbars"])

    def control_panel(self):
        b = Beagle.launch([], single=False, exe=os.environ.get("BEAGLE_EXE"), invisible=False)
        self.addCleanup(b.close)
        b.wait(5)
        return b

    def test_control_panel_menu(self):
        b = self.control_panel()
        self.assertEqual(self.menu_items(b, "menu:Options@##MainMenuBar"),
                         ["item:Directories...", "item:Backup / Locking...", "item:User interface..."])

    def test_backup_locking(self):
        b = self.control_panel()
        self.menu_items(b, "menu:Options@##MainMenuBar")
        b.native_click("item:Backup / Locking...")
        b.wait(5)
        items = dict((x["name"], x) for x in self.buttons_in(b, "Backup / Locking"))
        self.assertEqual(items["field:Maximum backup level"]["value"], "9")
        self.assertEqual(items["field:Auto save interval (minutes)"]["value"], "5")
        self.assertTrue(items["check:Automatically save project file"]["open"])
        self.assertFalse(items["check:Enable file locking"]["open"])

    def test_directories(self):
        b = self.control_panel()
        self.menu_items(b, "menu:Options@##MainMenuBar")
        b.native_click("item:Directories...")
        b.wait(5)
        names = [x["name"] for x in sorted(self.buttons_in(b, "Directories"), key=lambda x: (x["y"], x["x"]))]
        self.assertEqual([n for n in names if n.startswith("field:")],
                         ["field:Libraries", "field:Design Blocks", "field:Design Rules", "field:User Language Programs",
                          "field:Scripts", "field:CAM Jobs", "field:Projects", "field:Simulator Path", "field:SPICE Models"])
        self.assertEqual([n for n in names if n.startswith("dlg:")], ["dlg:Add EAGLE folders", "dlg:OK", "dlg:Browse...", "dlg:Set to defaults", "dlg:Cancel"])

    def test_user_interface(self):
        """User interface's settings stick (Group Annotations is SET
        GROUP_ANNOTATIONS)."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        self.menu_items(b, "menu:Options@" + w["title"])
        b.native_click("item:User interface...")
        b.wait(5)
        items = dict((x["name"], x) for x in self.buttons_in(b, "User interface"))
        self.assertTrue(items["radio:On"]["open"])
        self.assertTrue(items["check:Pulldown menu"]["open"])
        b.native_click("radio:Off@User interface")
        b.wait(3)
        b.native_click("dlg:OK@User interface")
        b.wait(5)
        self.menu_items(b, "menu:Options@" + w["title"])
        b.native_click("item:User interface...")
        b.wait(5)
        items = dict((x["name"], x) for x in self.buttons_in(b, "User interface"))
        self.assertTrue(items["radio:Off"]["open"])


class Variants(UITest):
    """VARIANT opens Eagle's "Main assembly variants" in a schematic: the
    parts, and per variant a populate box, Value and Technology; OK, New...,
    Rename..., Delete, Cancel. In a board it is an error."""

    WIN = "Main assembly variants"

    def open(self, setup="VARIANT +V1; VARIANT V1 C1 NOPOPULATE;"):
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        if setup:
            b.exec_(setup, window=w["number"])
        b.exec_("VARIANT;", window=w["number"])
        b.wait(5)
        return b, w

    def items(self, b, win=None):
        return dict((x["name"], x) for x in self.buttons_in(b, win or self.WIN))

    def saved(self, b, w):
        b.exec_("WRITE;", window=w["number"])
        with io.open(os.path.join(self.work, NAME + ".sch"), encoding="utf-8") as f:
            return f.read()

    def test_dialog(self):
        b, w = self.open()
        items = self.items(b)
        self.assertFalse(items["check:V1 C1"]["open"])
        self.assertTrue(items["check:V1 C2"]["open"])
        names = [x["name"] for x in sorted(self.buttons_in(b, self.WIN), key=lambda x: x["x"]) if x["name"].startswith("dlg:")]
        self.assertEqual(names, ["dlg:OK", "dlg:New...", "dlg:Rename...", "dlg:Delete", "dlg:Cancel"])

    def test_ok_applies(self):
        b, w = self.open()
        b.native_click("check:V1 C2@" + self.WIN)
        b.wait(3)
        b.native_click("dlg:OK@" + self.WIN)
        b.wait(5)
        self.assertIsNone(self.ui_window(b, self.WIN))
        text = self.saved(b, w)
        part = text[text.index('<part name="C2"'):]
        part = part[:part.index("</part>")]
        self.assertIn('<variant name="V1" populate="no"', part)

    def test_cancel_keeps(self):
        b, w = self.open()
        b.native_click("check:V1 C2@" + self.WIN)
        b.wait(3)
        b.native_click("dlg:Cancel@" + self.WIN)
        b.wait(5)
        root = ET.fromstring(self.saved(b, w).encode("utf-8"))
        part = [p for p in root.iter("part") if p.get("name") == "C2"][0]
        self.assertEqual(part.findall("variant"), [])

    def test_new(self):
        b, w = self.open(setup="")
        b.native_click("dlg:New...@" + self.WIN)
        b.wait(5)
        self.assertIn("field:Name:", self.items(b, "New assembly variant"))
        b.type("V2")
        b.native_click("dlg:OK@New assembly variant")
        b.wait(5)
        self.assertIn("check:V2 C1", self.items(b))
        b.native_click("dlg:OK@" + self.WIN)
        b.wait(5)
        self.assertIn('<variantdef name="V2"', self.saved(b, w))

    def test_rename_needs_a_variant(self):
        """Rename... with no variant selected: an Error box with OK only."""
        b, w = self.open()
        b.native_click("dlg:Rename...@" + self.WIN)
        b.wait(5)
        self.assertEqual([x["name"] for x in self.buttons_in(b, "Error")], ["dlg:OK"])

    def test_select_and_delete(self):
        """As Eagle 9.6.1: editing a variant's cells selects nothing (Rename
        still errs); its name in the header row selects it; Delete asks
        "Really delete variant 'V1'?" (Yes / No) and Yes removes it."""
        b, w = self.open()
        b.native_click("check:V1 C2@" + self.WIN)
        b.wait(3)
        b.native_click("dlg:Rename...@" + self.WIN)
        b.wait(5)
        self.assertIsNotNone(self.ui_window(b, "Error"))
        b.native_click("dlg:OK@Error")
        b.wait(3)
        b.native_click("item:V1@" + self.WIN)
        b.wait(3)
        b.native_click("dlg:Delete@" + self.WIN)
        b.wait(5)
        self.assertEqual([x["name"] for x in sorted(self.buttons_in(b, "Warning"), key=lambda x: x["x"])], ["dlg:Yes", "dlg:No"])
        b.native_click("dlg:Yes@Warning")
        b.wait(5)
        self.assertNotIn("check:V1 C1", self.items(b))

    def test_board(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.native_click("field:Command@" + w["title"])
        b.wait(3)
        b.type("VARIANT;")
        b.key("enter")
        b.wait(5)
        self.assertEqual(sorted(x["name"] for x in self.buttons_in(b, "Error")), ["dlg:Cancel", "dlg:OK"])


class LibraryDialogs(UITest):
    """The device editor's dialogs, as Eagle's: CONNECT's "Connect
    (R0805)", TECHNOLOGY's "Technologies of R ()", PACKAGE's "Create new
    package variant for R", ATTRIBUTE's "Attributes of R ()"."""

    LBR = os.path.join(BASE, "beagle-test.lbr")

    def open(self, cmd):
        b = self.launch(self.LBR)
        w = self.front(b, self.drawing(b, "library"))
        b.exec_("EDIT R.dev;", window=w["number"])
        b.exec_(cmd, window=w["number"])
        b.wait(5)
        return b, w

    def items(self, b, win):
        return dict((x["name"], x) for x in self.buttons_in(b, win))

    def saved(self, b, w):
        b.exec_("WRITE;", window=w["number"])
        root = ET.parse(os.path.join(self.work, "beagle-test.lbr")).getroot()
        return [ds for ds in root.iter("deviceset") if ds.get("name") == "R"][0]

    def test_connect(self):
        b, w = self.open("CONNECT;")
        names = [x["name"] for x in sorted(self.buttons_in(b, "Connect  (R0805)"), key=lambda x: (x["y"], x["x"]))]
        self.assertEqual([n for n in names if n.startswith("dlg:")],
                         ["dlg:Connect", "dlg:Append", "dlg:Disconnect", "dlg:OK", "dlg:Cancel"])

    def test_add_symbol(self):
        """ADD in the device editor opens "Add": the library's symbols; OK
        hangs the chosen one at the mouse."""
        b, w = self.open("ADD;")
        items = self.items(b, "Add")
        self.assertEqual(sorted(n for n in items if n.startswith("item:")),
                         ["item:C", "item:GND", "item:NAND", "item:PWRN", "item:R"])
        b.native_click("item:NAND@Add")
        b.wait(3)
        b.native_click("dlg:OK@Add")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Add"))
        self.assertEqual(self.front(b, w).get("command"), "ADD")

    def test_technologies(self):
        """The library's technologies, the variant's checked; New adds one,
        OK applies."""
        b, w = self.open("TECHNOLOGY;")
        win = "Technologies of R ()"
        items = self.items(b, win)
        self.assertTrue(items["check:''"]["open"])
        self.assertFalse(items["check:HC"]["open"])
        b.native_click("check:HC@" + win)
        b.wait(3)
        b.native_click("field:New@" + win)
        b.wait(3)
        b.type("XY")
        b.key("enter")
        b.wait(3)
        self.assertTrue(self.items(b, win)["check:XY"]["open"])
        b.native_click("dlg:OK@" + win)
        b.wait(5)
        ds = self.saved(b, w)
        techs = sorted(t.get("name") for t in ds.iter("technology"))
        self.assertEqual(techs, ["", "HC", "XY"])

    def test_package_variant(self):
        b, w = self.open("PACKAGE;")
        win = "Create new package variant for R"
        b.native_click("item:DIP2@" + win)
        b.wait(3)
        b.native_click("field:Variant name@" + win)
        b.wait(3)
        b.type("D")
        b.native_click("dlg:OK@" + win)
        b.wait(5)
        ds = self.saved(b, w)
        self.assertIn(("D", "DIP2"), [(d.get("name"), d.get("package")) for d in ds.iter("device")])

    def test_package_variant_import(self):
        """Import... in Create new package variant: Eagle's "Import Package"
        browser of footprints; OK copies the package into the library and
        the variant dialog lists it chosen."""
        b = self.launch(self.LBR, libraries=[SPARE_LBR])
        w = self.front(b, self.drawing(b, "library"))
        b.exec_("EDIT R.dev;", window=w["number"])
        b.exec_("PACKAGE;", window=w["number"])
        b.wait(5)
        win = "Create new package variant for R"
        b.native_click("dlg:Import...@" + win)
        b.wait(8)
        self.assertIn("Import Package", [q["name"] for q in b.windows()])
        self.assertIn("dlg:Open Library Manager", self.items(b, "Import Package"))
        b.native_click("tree:" + SPARE + "@Import Package")
        for _ in range(40):
            b.wait(5)
            pk = [x["name"] for x in self.buttons_in(b, "Import Package") if x["name"].endswith(":" + SPARE_PKG)]
            if pk:
                break
        self.assertTrue(pk)
        b.native_click(pk[0] + "@Import Package")
        b.wait(3)
        b.native_click("dlg:OK@Import Package")
        b.wait(8)
        self.assertNotIn("Import Package", [q["name"] for q in b.windows()])
        self.assertTrue(self.items(b, win)["item:" + SPARE_PKG]["open"], "the imported package is not chosen")

    def test_attributes(self):
        b, w = self.open("ATTRIBUTE;")
        win = "Attributes of R ()"
        names = [x["name"] for x in sorted(self.buttons_in(b, win), key=lambda x: x["x"]) if x["name"].startswith("dlg:")]
        self.assertEqual(names, ["dlg:OK", "dlg:New", "dlg:Change", "dlg:Del", "dlg:Cancel"])
        self.assertTrue(self.items(b, win)["dlg:Change"]["disabled"])
        b.native_click("dlg:New@" + win)
        b.wait(5)
        b.native_click("field:Name@New attribute")
        b.wait(3)
        b.type("MPN")
        b.native_click("field:Value@New attribute")
        b.wait(3)
        b.type("RC0805")
        b.native_click("dlg:OK@New attribute")
        b.wait(5)
        self.assertIn("cell:.MPN", self.items(b, win))
        b.native_click("dlg:OK@" + win)
        b.wait(5)
        ds = self.saved(b, w)
        attrs = [(a.get("name"), a.get("value")) for a in ds.iter("attribute")]
        self.assertIn(("MPN", "RC0805"), attrs)


class ULPs(UITest):
    """RUN: a User Language Program with a dialog; OK runs the command it
    exits with in the editor."""

    def test_dialog_and_exit(self):
        ulp = os.path.join(self.work, "ask.ulp")
        with open(ulp, "w") as f:
            f.write('#usage "Asks, then sets the grid."\n'
                    'int n = 0;\nboard(B) B.elements(E) n++;\n'
                    'string s;\nsprintf(s, "%d elements", n);\n'
                    'if (dlgDialog("Ask") { dlgLabel(s); dlgHBoxLayout { dlgPushButton("+OK") dlgAccept(); '
                    'dlgPushButton("-Cancel") dlgReject(); } })\n'
                    '  exit("GRID MM 1;");\n')
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("RUN '%s';" % ulp.replace("\\", "/"), window=w["number"])
        b.wait(10)
        self.assertIsNotNone(self.ui_window(b, "Beagle: Ask"))
        b.native_click("dlg:OK@Beagle: Ask")
        b.wait(10)
        self.assertIsNone(self.ui_window(b, "Beagle: Ask"))
        out = os.path.join(self.work, "after.brd")
        b.exec_("WRITE '%s';" % out.replace("\\", "/"), window=w["number"])
        b.wait(5)
        with open(out, encoding="utf-8") as f:
            self.assertIn('unit="mm"', f.read())


class ULPsInScripts(UITest):
    """A script's RUN waits for the ULP: its dialog shows, and the script
    goes on after the command the ULP exits with."""

    def test_script_waits(self):
        ulp = os.path.join(self.work, "ask.ulp")
        with open(ulp, "w") as f:
            f.write('if (dlgDialog("Ask") { dlgPushButton("+OK") dlgAccept(); }) exit("GRID MM 1;");' + chr(10))
        scr = os.path.join(self.work, "go.scr")
        with open(scr, "w") as f:
            f.write("RUN '%s';" % ulp.replace(chr(92), "/") + chr(10) + "GRID MIL 50;" + chr(10))
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("SCRIPT '%s';" % scr.replace(chr(92), "/"), window=w["number"])
        b.wait(10)
        self.assertIsNotNone(self.ui_window(b, "Beagle: Ask"))
        b.native_click("dlg:OK@Beagle: Ask")
        b.wait(10)
        out = os.path.join(self.work, "after.brd")
        b.exec_("WRITE '%s';" % out.replace(chr(92), "/"), window=w["number"])
        b.wait(5)
        with open(out, encoding="utf-8") as f:
            self.assertIn('unit="mil"', f.read())


class DesignBlocks(UITest):
    """Design blocks: WRITE DBL's "Generate Design Block" and the palette's
    "Add a Design Block" (PASTE DBL's "Paste Design Block")."""

    def test_save_selection(self):
        """File > Save Selection as Design Block...: GROUP with Eagle's
        prompt; Ctrl+right-click goes on in the board with the counterparts
        selected; a second one opens Generate Design Block for both."""
        ddir = os.path.join(self.work, "design blocks")
        os.makedirs(ddir, exist_ok=True)
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), os.path.join(PAIR, NAME + ".brd"),
                        settings={"DblPath": [ddir]})
        w = self.front(b, self.drawing(b, "schematic"))
        before = set(q["name"] for q in b.windows())
        b.native_click("menu:File@" + w["title"])
        b.wait(5)
        p = [q for q in b.windows() if q["name"] not in before][0]["name"]
        b.native_click("item:Save Selection as Design Block...@" + p)
        b.wait(5)
        self.assertTrue(self.drawing(b, "schematic")["prompt"].endswith(
            "Ctrl+right-click to continue selection in the other editor."))
        b.exec_("WINDOW FIT;", window=w["number"])
        b.wait(3)
        b.exec_("GROUP ALL;", window=w["number"])
        b.wait(5)
        b.click(10, 10, button="r", mods=["ctrl"], window=w["number"])
        b.wait(8)
        bw = self.drawing(b, "board")
        self.assertTrue(bw["prompt"].endswith("Ctrl+right-click to finish selection."), bw["prompt"])
        b.click(10, 10, button="r", mods=["ctrl"], window=bw["number"])
        b.wait(8)
        self.assertIsNotNone(self.ui_window(b, "Generate Design Block"))
        b.native_click("dlg:Save as...@Generate Design Block")
        b.wait(8)
        with open(os.path.join(ddir, "design-block.dbl"), encoding="utf-8") as f:
            text = f.read()
        self.assertIn("<schematic", text)
        self.assertIn("<board", text)

    def test_edit_block(self):
        """EDIT name.dbl typed without its semicolon: "Modify Design block"
        (Save rewrites the description); with it: the block's board and
        schematic editors ("1 Design Block Board - path"), whose WRITE
        saves the block."""
        ddir = os.path.join(self.work, "design blocks")
        os.makedirs(ddir, exist_ok=True)
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), os.path.join(PAIR, NAME + ".brd"),
                        settings={"DblPath": [ddir]})
        w = self.front(b, self.drawing(b, "schematic"))
        dbl = os.path.join(ddir, "pair.dbl").replace("\\", "/")
        b.exec_("WRITE DBL '%s';" % dbl, window=w["number"])
        b.wait(5)
        b.enter("EDIT '%s'" % dbl, window=w["number"])
        b.wait(8)
        self.assertIsNotNone(self.ui_window(b, "Modify Design block"))
        b.native_click("dlg:Cancel@Modify Design block")
        b.wait(5)
        b.exec_("EDIT '%s';" % dbl, window=w["number"])
        b.wait(10)
        wins = b.state()["windows"]
        titles = [q["title"] for q in wins]
        self.assertTrue(any("Design Block Board - " in t for t in titles), titles)
        self.assertTrue(any("Design Block Schematic - " in t for t in titles), titles)
        # Eagle loads the block into the window EDIT was typed in: the
        # schematic's window now holds the block's schematic.
        self.assertFalse(any(t.endswith(NAME + ".sch") for t in titles), titles)
        bs = [q for q in wins if "Design Block Schematic - " in q["title"]][0]
        self.assertEqual(bs["number"], w["number"], titles)

    def test_generate_and_paste(self):
        ddir = os.path.join(self.work, "design blocks")
        os.makedirs(ddir, exist_ok=True)
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), os.path.join(PAIR, NAME + ".brd"),
                        settings={"DblPath": [ddir]})
        w = self.front(b, self.drawing(b, "schematic"))
        b.enter("WRITE DBL", window=w["number"])
        b.wait(8)
        items = dict((x["name"], x) for x in self.buttons_in(b, "Generate Design Block"))
        for n in ("item:AIRWIRES", "item:BOARDSIZE", "item:LAYERS", "dlg:New", "dlg:Change", "dlg:Del",
                  "dlg:Save as...", "dlg:Cancel", "field:Description"):
            self.assertIn(n, items)
        self.assertEqual(items["field:File name"]["value"], NAME)
        b.native_click("dlg:Save as...@Generate Design Block")
        b.wait(8)
        self.assertIsNone(self.ui_window(b, "Generate Design Block"))
        self.assertTrue(os.path.exists(os.path.join(ddir, NAME + ".dbl")))

        b.native_click("DESIGNBLOCK")
        b.wait(8)
        self.assert_dialog(b, "Paste Design Block", w["title"], esc=False)
        b.native_click("item:" + NAME + "@Paste Design Block")
        b.wait(6)
        b.native_click("dlg:OK@Paste Design Block")
        b.wait(8)
        self.assertIsNone(self.ui_window(b, "Paste Design Block"))
        # A block of one sheet waits for its place in the sheet (Eagle).
        self.assertFalse(self.drawing(b, "schematic")["dirty"])
        b.click(300, 50, window=w["number"])
        b.wait(8)
        self.assertTrue(self.drawing(b, "schematic")["dirty"])
        self.assertTrue(self.drawing(b, "board")["dirty"])

class Print(UITest):
    """PRINT opens Eagle's Print dialog; OK prints (Beagle: to a PDF file)."""

    def test_typed_print(self):
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        b.exec_("PRINT;", window=w["number"])
        b.wait(5)
        items = dict((x["name"], x) for x in self.buttons_in(b, "Print"))
        self.assertEqual(items["field:Output file:"]["value"], NAME + ".pdf")
        self.assertEqual(items["field:Scale factor:"]["value"], "1")
        self.assertEqual(items["field:Left"]["value"], "6.4mm")
        for n in ("check:Mirror", "check:Black", "check:Caption", "radio:All", "radio:This (1/1)", "check:Preview"):
            self.assertIn(n, items)
        self.assertTrue(items["check:Black"]["open"])
        b.native_click("dlg:OK@Print")
        b.wait(10)
        self.assertIsNone(self.ui_window(b, "Print"))
        self.assertTrue(os.path.exists(os.path.join(self.work, NAME + ".pdf")), "no PDF")

    def test_printers(self):
        """The Printer list: the system's printers, then Print to File (PDF)
        (Eagle's order), where Beagle starts. A printer shows its setup
        ("Setup: monochrome, 1 copy"). Never OK with a printer chosen."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("PRINT;", window=w["number"])
        b.wait(5)
        items = dict((x["name"], x) for x in self.buttons_in(b, "Print"))
        self.assertEqual(items["field:Setup"]["value"], "Setup: PDF file")
        b.native_click("combo:##printer@Print")
        b.wait(4)
        names = [x["name"] for x in b.buttons() if x["name"].startswith("item:")]
        if "item:Microsoft Print to PDF" not in names:
            b.key("esc")
            self.skipTest("no Microsoft Print to PDF printer")
        self.assertIn("item:Print to File (PDF)", names)
        b.native_click("item:Microsoft Print to PDF")
        b.wait(5)
        items = dict((x["name"], x) for x in self.buttons_in(b, "Print"))
        self.assertRegex(items["field:Setup"]["value"], r"^Setup: (color|monochrome), \d+ cop(y|ies)$")
        b.native_click("dlg:Cancel@Print")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Print"))

    def test_print_setup(self):
        """File > Print setup...: Eagle's same dialog titled "Print setup":
        All chosen, This off, OK keeps the settings and prints nothing."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        before = set(q["name"] for q in b.windows())
        b.native_click("menu:File@" + w["title"])
        b.wait(5)
        p = [q for q in b.windows() if q["name"] not in before][0]["name"]
        b.native_click("item:Print setup...@" + p)
        b.wait(8)
        self.assert_dialog(b, "Print setup", w["title"], esc=False)
        items = dict((x["name"], x) for x in self.buttons_in(b, "Print setup"))
        self.assertTrue(items["radio:This"]["disabled"])
        self.assertTrue(items["radio:All"]["open"])
        b.native_click("dlg:OK@Print setup")
        b.wait(8)
        self.assertIsNone(self.ui_window(b, "Print setup"))
        self.assertFalse(os.path.exists(os.path.join(self.work, NAME + ".pdf")), "Print setup printed")

    def test_board_has_no_sheets(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("PRINT;", window=w["number"])
        b.wait(5)
        names = [x["name"] for x in self.buttons_in(b, "Print")]
        self.assertIn("dlg:OK", names)
        self.assertNotIn("radio:All", names)


class CAMProcessor(UITest):
    """Eagle's CAM Processor: Output Files (Gerber, Drill, Assembly,
    Drawings, Legacy) with each output's settings at the right, Export File
    for one output, Process Job for all."""

    WIN = "CAM Processor"

    def open(self, native=False):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"), native=native)
        w = self.front(b, self.drawing(b, "board"))
        b.native_click("tb:CAM@" + w["title"])
        b.wait(10)
        self.assertTrue(self.buttons_in(b, self.WIN), "no CAM Processor")
        return b, w

    def names(self, b):
        return [x["name"] for x in sorted(self.buttons_in(b, self.WIN), key=lambda x: (x["y"], x["x"]))]

    def click(self, b, name):
        b.native_click("%s@%s" % (name, self.WIN))
        b.wait(5)
        return dict((x["name"], x) for x in self.buttons_in(b, self.WIN))

    def test_window(self):
        b, w = self.open()
        names = self.names(b)
        self.assertEqual([n for n in names if n.startswith("tree:") and n != "tree:Advanced"],
                         ["tree:Gerber", "tree:Drill", "tree:Assembly", "tree:Drawings", "tree:Legacy"])
        for n in ("check:Export as ZIP", "check:Export to Project Directory", "dlg:Select Board...",
                  "dlg:Process Job", "dlg:Cancel", "dlg:Edit Description...", "dlg:+", "dlg:-"):
            self.assertIn(n, names)
        # The first Gerber file is selected: Gerber File, Layers, Output.
        items = dict((x["name"], x) for x in self.buttons_in(b, self.WIN))
        self.assertEqual(items["field:Resolved file path:"]["value"], "CAMOutputs/GerberFiles/" + TOP_GBR)
        self.assertIn("check:Board Shape", items)
        self.assertIn("dlg:Export File", items)

    def test_new_outputs(self):
        """The + menu as Eagle 9.6.1's: New Gerber / Excellon / Auto Excellon /
        BOM / Pick And Place / DXF output (Open Legacy CAM job disabled),
        each adding Eagle's default output to its section."""
        b, w = self.open()

        def add(label):
            b.native_click("dlg:+@" + self.WIN)
            b.wait(5)
            pop = [x["window"] for x in b.buttons() if x["name"] == "item:New Gerber output"][0]
            items = [x["name"] for x in sorted(self.buttons_in(b, pop), key=lambda x: x["y"]) if x["name"].startswith("item:")]
            b.native_click("item:%s@%s" % (label, pop))
            b.wait(5)
            return items

        items = add("New Excellon output")
        self.assertEqual(items, ["item:New Gerber output", "item:New Excellon output", "item:New Auto Excellon output",
                                 "item:New BOM output", "item:New Pick And Place output", "item:New DXF output",
                                 "item:Open Legacy CAM job"])
        got = dict((x["name"], x) for x in self.buttons_in(b, self.WIN))
        self.assertIn("item:Excellon 1 - 16", got)
        self.assertEqual(got["field:Resolved file path:"]["value"], "CAMOutputs/DrillFiles/drills_1_16.xln")
        add("New DXF output")
        got = dict((x["name"], x) for x in self.buttons_in(b, self.WIN))
        self.assertIn("item:dxf (DXF)", got)
        self.assertEqual(got["field:Resolved Filepath:"]["value"], "CAMOutputs/DrawingFiles/" + NAME + ".dxf")

    def test_context_menus(self):
        """A right click on a row: Eagle's menus (a section's new outputs,
        Delete all, Export; Drill also Generate Excellon outputs based on
        PCB stackup; an output's Delete, Duplicate, Export). The Drill row's
        gear opens its menu too."""
        b, w = self.open()

        def menu(name, button="r"):
            x = [q for q in self.buttons_in(b, self.WIN) if q["name"] == name][0]
            b.native_click(x=x["x"] + 20, y=x["y"] + x["h"] / 2, button=button)
            b.wait(5)
            pops = [q["window"] for q in b.buttons() if q["name"] in ("item:Export", "item:Delete", "item:Delete all")]
            items = [q["name"] for q in sorted(self.buttons_in(b, pops[0]), key=lambda q: q["y"]) if q["name"].startswith("item:")]
            b.key("esc")
            b.wait(3)
            return items

        self.assertEqual(menu("tree:Drill"), ["item:New Excellon output", "item:New Auto Excellon output", "item:Delete all",
                                              "item:Generate Excellon outputs based on PCB stackup", "item:Export"])
        self.assertEqual(menu("tree:Gerber"), ["item:New Gerber output", "item:Delete all", "item:Export"])
        self.assertEqual(menu("item:Auto Drill"), ["item:Delete", "item:Duplicate", "item:Export"])
        self.assertEqual(menu("item:Bill of Material"), ["item:Delete", "item:Duplicate"])
        g = [q for q in self.buttons_in(b, self.WIN) if q["name"] == "dlg:gear"][0]
        b.native_click(x=g["x"] + g["w"] / 2, y=g["y"] + g["h"] / 2)
        b.wait(5)
        self.assertTrue([q for q in b.buttons() if q["name"] == "item:Generate Excellon outputs based on PCB stackup"])

    def test_panels(self):
        b, w = self.open()
        g = self.click(b, "tree:Gerber")
        self.assertEqual(g["field:Gerber prefix:"]["value"], "CAMOutputs/GerberFiles")
        self.assertTrue(g["check:Export Gerber Job file"]["open"])
        bom = self.click(b, "item:Bill of Material")
        self.assertTrue(bom["radio:Values"]["open"])
        self.assertTrue(bom["radio:Text"]["open"])
        self.assertEqual(bom["field:Filename Resolution"]["value"], "CAMOutputs/Assembly/" + NAME + ".txt")
        pnp = self.click(b, "item:Pick and Place")
        self.assertEqual(pnp["field:Front Filename"]["value"], "CAMOutputs/Assembly/PnP_" + NAME + "_front.txt")
        self.assertEqual(pnp["field:Back Filename"]["value"], "CAMOutputs/Assembly/PnP_" + NAME + "_back.txt")
        drill = self.click(b, "tree:Drill")
        self.assertEqual(drill["field:Drill prefix:"]["value"], "CAMOutputs/DrillFiles")

    def test_export_file(self):
        """Export File writes the selected output only."""
        b, w = self.open()
        self.click(b, "dlg:Export File")
        out = os.path.join(self.work, "CAMOutputs")
        got = sorted(os.path.relpath(os.path.join(r, f), out).replace("\\", "/")
                     for r, _, fs in os.walk(out) for f in fs)
        self.assertEqual(got, ["GerberFiles/" + TOP_GBR])

    def cam_dialogs(self, b):
        return [w for w in b.state()["windows"] if w.get("kind") == "cam"][0].get("dialogs") or []

    def done(self, b):
        """Eagle's "Job processed successfully!" box, closed with OK."""
        self.assertEqual(self.cam_dialogs(b), ["CAM Exporter: process completed"])
        names = [x["name"] for x in b.buttons() if x["window"].startswith("CAM Exporter")]
        self.assertIn("dlg:Open folder", names)
        b.native_click("dlg:OK@CAM Exporter")
        b.wait(5)
        self.assertEqual(self.cam_dialogs(b), [])

    def written(self, out):
        return set(os.path.relpath(os.path.join(r, f), out).replace("\\", "/")
                   for r, _, fs in os.walk(out) for f in fs)

    def assert_job(self, got):
        for f in ("GerberFiles/" + TOP_GBR, "GerberFiles/profile.gbr", "DrillFiles/drill_1_16.xln",
                  "Assembly/PnP_" + NAME + "_front.txt"):
            self.assertIn(f, got)

    def test_process_job(self):
        """Export to Project Directory: no question, the board's folder
        (Eagle 9.6.1's)."""
        b, w = self.open()
        self.click(b, "check:Export to Project Directory")
        self.click(b, "dlg:Process Job")
        self.done(b)
        self.assert_job(self.written(os.path.join(self.work, "CAMOutputs")))

    def test_process_job_asks_folder(self):
        """Neither box: Process Job asks "Select output directory"."""
        b, w = self.open(native=True)
        pick_dir = os.path.join(self.work, "picked")
        os.makedirs(pick_dir)
        t = b.answer_file_dialog(pick_dir, "Select output directory")
        b.native_click("dlg:Process Job@" + self.WIN)
        t.join(30)
        b.wait(5)
        self.assertNotIn("error", t.result, t.result)
        self.done(b)
        self.assert_job(self.written(os.path.join(pick_dir, "CAMOutputs")))
        self.assertFalse(os.path.exists(os.path.join(self.work, "CAMOutputs")))

    def test_process_job_typed(self):
        """Without system dialogs the folder is typed: the question has
        the board's folder, Cancel writes nothing."""
        b, w = self.open()
        self.click(b, "dlg:Process Job")
        self.assertEqual(self.cam_dialogs(b), ["Select output directory"])
        b.native_click("dlg:Cancel@Select output directory")
        b.wait(5)
        self.assertEqual(self.cam_dialogs(b), [])
        self.assertFalse(os.path.exists(os.path.join(self.work, "CAMOutputs")))
        self.click(b, "dlg:Process Job")
        b.native_click("dlg:Select Folder@Select output directory")
        b.wait(5)
        self.done(b)
        self.assert_job(self.written(os.path.join(self.work, "CAMOutputs")))

    def test_open_job(self):
        """A job opened by itself takes the only open board; Open Job asks
        "Select CAM file" (*.cam) and loads the job into the same window,
        which keeps its board."""
        b, w = self.open(native=True)
        job = os.path.join(self.work, "saved.cam")
        t = b.answer_file_dialog(job, "Save CAM job")
        b.native_click("dlg:Save Job...@" + self.WIN)
        t.join(30)
        self.assertNotIn("error", t.result, t.result)
        b.close()
        other = os.path.join(self.work, "other.cam")
        shutil.copy(job, other)
        b = Beagle.launch([os.path.join(self.work, NAME + ".brd"), job], single=False, exe=os.environ.get("BEAGLE_EXE"),
                          invisible=False, extra=("-nativedialogs",))
        self.addCleanup(b.close)
        b.wait(10)
        pj = [x for x in b.buttons() if x["name"] == "dlg:Process Job"]
        self.assertTrue(pj and not pj[0].get("disabled"), "no board chosen for the job")
        t = b.answer_file_dialog(other, "Select CAM file")
        b.native_click("dlg:Open Job...")
        t.join(30)
        b.wait(5)
        self.assertNotIn("error", t.result, t.result)
        cams = [x for x in b.state()["windows"] if x.get("kind") == "cam"]
        self.assertEqual([os.path.basename(x["path"]) for x in cams], ["other.cam"])
        pj = [x for x in b.buttons() if x["name"] == "dlg:Process Job"]
        self.assertFalse(pj[0].get("disabled"), "the board was lost")

    def test_process_job_zip(self):
        """Export as ZIP: Export to Project Directory off and disabled;
        Process Job asks "Create ZIP archive"."""
        import zipfile
        b, w = self.open(native=True)
        self.click(b, "check:Export to Project Directory")
        items = self.click(b, "check:Export as ZIP")
        self.assertTrue(items["check:Export to Project Directory"].get("disabled"))
        target = os.path.join(self.work, "mine.zip")
        t = b.answer_file_dialog(target, "Create ZIP archive")
        b.native_click("dlg:Process Job@" + self.WIN)
        t.join(30)
        b.wait(5)
        self.assertNotIn("error", t.result, t.result)
        self.done(b)
        names = zipfile.ZipFile(target).namelist()
        self.assert_job(set(n[len("CAMOutputs/"):] for n in names if n.startswith("CAMOutputs/")))


class ERCErrors(UITest):
    """Eagle's ERC Errors window: a tree of the consistency note, Errors
    (n) and Warnings (n), each sorted by text, with Sheet and Module
    columns; Centered, Clear all and Approve."""

    def test_window(self):
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        b.exec_("ERC;", window=w["number"])
        b.wait(10)
        self.assertIsNotNone(self.ui_window(b, "ERC Errors"), "no ERC Errors window")
        names = [x["name"] for x in sorted(self.buttons_in(b, "ERC Errors"), key=lambda x: x["y"])]
        # Eagle's (the synthetic pair has no errors).
        errors, nwarn, first = pick(
            "test_ui/erc",
            (0, 6, ["POWER pin J4 +V connected to VCC", "POWER pin U1 IN connected to VIN",
                    "POWER pin U1 OUT connected to VCC"]))
        self.assertEqual([n for n in names if n.startswith("tree:")],
                         ["tree:Consistency not checked (no board loaded)", "tree:Errors (%d)" % errors,
                          "tree:Warnings (%d)" % nwarn])
        warnings = names[names.index("tree:Warnings (%d)" % nwarn) + 1:]
        warnings = [n for n in warnings if n.startswith("item:")]
        self.assertEqual(warnings[:3], ["item:" + x for x in first])
        self.assertEqual(warnings, sorted(warnings))
        for n in ("check:Centered", "dlg:Clear all", "dlg:Approve"):
            self.assertIn(n, names)

    def test_approve(self):
        """Approve as Eagle 9.6.1's (tools/refharness/uisteps/ercapprove.py):
        the message moves to Approved (n), stored in the schematic with
        Eagle's own hash; a group selected reads Approve all."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        b.exec_("ERC;", window=w["number"])
        b.wait(10)
        win = [x["name"] for x in b.windows() if x["name"].startswith("ERC Errors")][0]

        def names():
            return [x["name"] for x in sorted(self.buttons_in(b, win), key=lambda x: x["y"])]

        # The two approved (a warning and an error; the synthetic pair has
        # no errors: two warnings), the groups after, the group selected
        # for Approve all and Eagle's hashes (ercapprove.py).
        first, second, trees, group, hashes = pick(
            "test_ui/erc approve",
            ("POWER pin U1 IN connected to VIN", "POWER pin U2 VSS connected to GND",
             ["tree:Consistency not checked (no board loaded)", "tree:Errors (0)", "tree:Warnings (4)",
              "tree:Approved (2)"], "tree:Warnings (4)",
             (lambda hs: "104,1,58.42,160.02,U1,IN,VIN,,," in hs and "104,1,139.7,81.28,U2,VSS,GND,,," in hs)))
        b.native_click("item:" + first + "@" + win)
        b.wait(3)
        b.native_click("dlg:Approve@" + win)
        b.wait(5)
        b.native_click("item:" + second + "@" + win)
        b.wait(3)
        b.native_click("dlg:Approve@" + win)
        b.wait(5)
        got = [n for n in names() if n.startswith("tree:")]
        self.assertEqual(got, trees)
        b.native_click(group + "@" + win)
        b.wait(3)
        self.assertIn("dlg:Approve all", names())
        out = os.path.join(self.work, "approved.sch")
        b.exec_("WRITE '%s';" % out.replace("\\", "/"), window=w["number"])
        b.wait(5)
        with open(out, encoding="utf-8") as f:
            found = re.findall(r'<approved hash="([^"]*)"', f.read())
        self.assertTrue(hashes(found), found)


class DRCErrors(UITest):
    """Eagle's DRC Errors window: groups by error type, Approve moves an
    error to Approved (the button reads Disapprove there), Clear all."""

    def open_errors(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("DRC;", window=w["number"])
        b.wait(5)
        dlg = [x["name"] for x in b.windows() if x["modal"]][0]
        b.native_click("dlg:Check@" + dlg)
        b.wait(10)
        win = [x for x in b.windows() if x["name"].startswith("DRC Errors")]
        self.assertTrue(win, "no DRC Errors window")
        return b, w, win[0]["name"]

    def names(self, b, win):
        return [x["name"] for x in sorted(self.buttons_in(b, win), key=lambda x: x["y"])]

    def test_live_drc(self):
        """Live DRC checks the board after a change, in the background, but
        not after a command that changes nothing, such as choosing SIGNAL:
        a check of a large board takes seconds."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))

        def board():
            return [x for x in b.state()["windows"] if x["number"] == w["number"]][0]
        b.wait(10)
        self.assertEqual(board()["drc_errors"], 0, "the board as opened is checked")
        b.exec_("SIGNAL", window=w["number"])
        b.wait(10)
        time.sleep(0.5)  # past Live DRC's quarter second
        b.wait(10)
        s = board()
        self.assertEqual((s["drc_errors"], s["live_drc_busy"]), (0, False), "a Live DRC after choosing a tool")
        b.exec_("MOVE C1 (10 10);", window=w["number"])
        b.wait_until(lambda st: [x for x in st["windows"] if x["number"] == w["number"]][0]["drc_errors"] > 0,
                     timeout=60)

    def test_window(self):
        b, w, win = self.open_errors()
        names = self.names(b, win)
        self.assertEqual([n for n in names if n.startswith("tree:")], DRC_GROUPS)
        for n in ("check:Centered", "dlg:Clear all", "dlg:Approve"):
            self.assertIn(n, names)
        approve = [x for x in self.buttons_in(b, win) if x["name"] == "dlg:Approve"][0]
        self.assertTrue(approve["disabled"], "Approve with nothing selected")

    def test_approve_and_disapprove(self):
        """A group opened, one of its errors, Approve: Errors and the group
        one less, Approved (1); the approved group selected: Disapprove."""
        b, w, win = self.open_errors()
        # The group opened, its error approved, the groups after and the
        # approved one (the synthetic board has airwires only).
        group, item, after, done = pick(
            "test_ui/drc approve",
            ("tree:Airwire (52)", "item:Airwire",
             ("tree:Errors (51)", "tree:Airwire (51)", "tree:Approved (1)"), "tree:Airwire (1)"))
        b.native_click(group + "@" + win)
        b.wait(3)
        b.key("right")
        b.wait(3)
        # The first of the group's items (sorted by place: a long group
        # scrolls, its later items below the window).
        items = sorted([x for x in self.buttons_in(b, win) if x["name"] == item], key=lambda x: x["y"])
        self.assertTrue(items, self.names(b, win))
        b.native_click(x=items[0]["x"] + 10, y=items[0]["y"] + items[0]["h"] / 2)
        b.wait(3)
        b.native_click("dlg:Approve@" + win)
        b.wait(5)
        names = self.names(b, win)
        for n in after:
            self.assertIn(n, names)
        approved = [x for x in self.buttons_in(b, win) if x["name"] == done]
        b.native_click(x=approved[-1]["x"] + 30, y=approved[-1]["y"] + approved[-1]["h"] / 2)
        b.wait(3)
        self.assertIn("dlg:Disapprove", self.names(b, win))


# --- the autorouter's dialogs (as Eagle 9.6.1's) ------------------------------

class Autorouter(UITest):
    """Eagle's Autorouter Main Setup and Routing Variants Dialog:
    Continue... lists the variants waiting, Start routes them, End Job puts
    one on the board, Evaluate leaves it there and AUTO offers to continue
    the job."""

    MAIN = "Autorouter Main Setup"
    VARIANTS = "Routing Variants Dialog"

    def open_main(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("AUTO", window=w["number"])
        b.wait(5)
        self.assertIsNotNone(self.ui_window(b, self.MAIN))
        return b, w

    def mine(self, b, win):
        return dict((x["name"], x) for x in self.buttons_in(b, win))

    def low_without_toprouter(self, b):
        """Effort Low, TopRouter off."""
        b.native_click("check:Variant with TopRouter@" + self.MAIN)
        b.wait(3)
        b.native_click("combo:##effort@" + self.MAIN)
        b.wait(3)
        b.native_click("item:Low")
        b.wait(3)

    def rows(self, b):
        return [x["name"][5:] for x in sorted(self.buttons_in(b, self.VARIANTS), key=lambda x: x["y"])
                if x["name"].startswith("item:")]

    def open_variants(self):
        b, w = self.open_main()
        self.low_without_toprouter(b)
        b.native_click("dlg:Continue...@" + self.MAIN)
        b.wait(10)
        return b, w

    def test_more_shows_the_variants_parameters(self):
        """>> does not start anything (Eagle): it shows the selected
        variant's parameters (General, Busses, Route, Optimize1-4), with
        Duplicate and Delete under the list, and reads <<."""
        b, w = self.open_variants()
        b.native_click("dlg:>>@" + self.VARIANTS)
        b.wait(5)
        m = self.mine(b, self.VARIANTS)
        self.assertEqual(self.rows(b), ["%d waiting    0.0%%  Vias: 0" % i for i in range(1, 5)], "something started")
        tabs = [x["name"] for x in sorted(self.buttons_in(b, self.VARIANTS), key=lambda x: x["x"]) if x["name"].startswith("tab:")]
        self.assertEqual(tabs, ["tab:General", "tab:Busses", "tab:Route", "tab:Optimize1", "tab:Optimize2",
                                "tab:Optimize3", "tab:Optimize4"])
        for n in ("dlg:Duplicate", "dlg:Delete", "dlg:<<", "dlg:Load...", "dlg:Save as..."):
            self.assertIn(n, m)
        # Variant 1's grid as Eagle shows it: on the synthetic board (grid
        # unit mm) 0.5 mm.
        self.assertEqual(m["field:Routing Grid"]["value"], pick("test_ui/routing grid", "0.5"))
        b.native_click("tab:Route@" + self.VARIANTS)
        b.wait(5)
        m = self.mine(b, self.VARIANTS)
        self.assertEqual(m["field:Route Via"]["value"], "8")
        self.assertEqual(m["field:Route max RipupLevel"]["value"], "10")
        b.native_click("dlg:Duplicate@" + self.VARIANTS)
        b.wait(5)
        self.assertEqual(len(self.rows(b)), 5)
        b.native_click("dlg:<<@" + self.VARIANTS)
        b.wait(5)
        self.assertNotIn("dlg:Duplicate", self.mine(b, self.VARIANTS))

    def test_main_setup(self):
        """Preferred directions of 16 layers (choices in Eagle's order),
        the effort, the check boxes, and the buttons."""
        b, w = self.open_main()
        m = self.mine(b, self.MAIN)
        for l in range(1, 17):
            self.assertIn("combo:##pd%d" % l, m)
        for n in ("combo:##effort", "check:Auto grid selection", "check:Variant with TopRouter",
                  "dlg:Load...", "dlg:Save as...", "dlg:Continue...", "dlg:Select", "dlg:Cancel"):
            self.assertIn(n, m)
        self.assertNotIn("field:Routing Grid", m)
        b.native_click("combo:##pd1@" + self.MAIN)
        b.wait(5)
        pops = [x for x in b.windows() if x["popup"] and not x["modal"]]
        items = [x["name"][5:] for x in sorted(b.buttons(), key=lambda x: x["y"])
                 if x["name"].startswith("item:") and x["window"] == pops[-1]["name"]]
        self.assertEqual(items, ["-", "|", "/", "\\", "*", "N/A", "Auto"])
        b.key("esc")
        b.wait(3)
        self.assert_dialog(b, self.MAIN, w["title"])

    def test_routing_grid(self):
        """Without Auto grid selection the Routing Grid (50 mil) appears."""
        b, w = self.open_main()
        b.native_click("check:Auto grid selection@" + self.MAIN)
        b.wait(5)
        self.assertEqual(self.mine(b, self.MAIN)["field:Routing Grid"]["value"], "50")

    def test_continue_lists_the_variants_waiting(self):
        """Low without TopRouter: 4 variants waiting; End Job disabled,
        Start, >> and Cancel (Eagle)."""
        b, w = self.open_main()
        self.low_without_toprouter(b)
        b.native_click("dlg:Continue...@" + self.MAIN)
        b.wait(10)
        self.assertIsNone(self.ui_window(b, self.MAIN))
        self.assertIsNotNone(self.ui_window(b, self.VARIANTS), [x["name"] for x in b.windows()])
        self.assertEqual(self.rows(b), ["%d waiting    0.0%%  Vias: 0" % i for i in range(1, 5)])
        m = self.mine(b, self.VARIANTS)
        self.assertTrue(m["dlg:End Job"]["disabled"])
        for n in ("dlg:Start", "dlg:>>", "dlg:Cancel"):
            self.assertIn(n, m)
        self.assertNotIn("dlg:Evaluate", m)
        self.assert_dialog(b, self.VARIANTS, w["title"], esc=False)

    def start(self, b):
        b.native_click("dlg:Start@" + self.VARIANTS)
        b.wait(5)
        deadline = time.time() + 900
        while time.time() < deadline:
            auto = self.drawing(b, "board").get("autorouter") or {}
            if any(v["state"] == "completed" for v in auto.get("variants") or []):
                break
            time.sleep(3)
        b.native_click("dlg:>>@" + self.VARIANTS)  # stop the rest
        b.wait(20)

    def test_start_and_end_job(self):
        """Start: End Job and Evaluate; rows "N completed <pass>: ...";
        End Job puts the selected variant on the board."""
        b, w = self.open_main()
        self.low_without_toprouter(b)
        b.native_click("dlg:Continue...@" + self.MAIN)
        b.wait(10)
        self.start(b)
        m = self.mine(b, self.VARIANTS)
        self.assertFalse(m["dlg:End Job"]["disabled"])
        self.assertIn("dlg:Evaluate", m)
        done = [r for r in self.rows(b) if " completed " in r]
        self.assertTrue(done, self.rows(b))
        self.assertTrue(re.match(r"^\d+ completed \w+: +\d+\.\d%  Vias: \d+$", done[0]), done[0])
        b.native_click("item:%s@%s" % (done[0], self.VARIANTS))
        b.wait(3)
        b.native_click("dlg:End Job@" + self.VARIANTS)
        b.wait(10)
        self.assertIsNone(self.ui_window(b, self.VARIANTS))
        b.exec_("WRITE;", window=w["number"])
        root = ET.parse(os.path.join(self.work, NAME + ".brd")).getroot()
        tracks = [x for x in root.iter("wire") if x.get("layer") in ("1", "16")]
        self.assertGreater(len(tracks), 0, "End Job put no tracks on the board")

    def test_evaluate_then_continue(self):
        """Evaluate closes the dialog (no progress in the title); AUTO offers
        "Continue existing job (Best of 4: ...)" with Select disabled;
        Continue... shows the variants again."""
        b, w = self.open_main()
        self.low_without_toprouter(b)
        b.native_click("dlg:Continue...@" + self.MAIN)
        b.wait(10)
        self.start(b)
        before = self.rows(b)
        b.native_click("dlg:Evaluate@" + self.VARIANTS)
        b.wait(5)
        self.assertIsNone(self.ui_window(b, self.VARIANTS))
        self.assertNotIn("%)", self.drawing(b, "board")["title"])
        b.exec_("AUTO", window=w["number"])
        b.wait(5)
        m = self.mine(b, self.MAIN)
        cont = [n for n in m if n.startswith("check:Continue existing job (Best of 4: Route: ")]
        self.assertTrue(cont, sorted(m))
        self.assertTrue(m["dlg:Select"]["disabled"])
        b.native_click("dlg:Continue...@" + self.MAIN)
        b.wait(10)
        # The same variants, carried on (Evaluate leaves them running):
        # none restarted, each at the same pass or a later one. (The
        # percentage is of connections routed, which an Optimize pass's
        # ripups lower for a while: 100.0 then 99.3.)
        passes = ["General", "Busses", "Route", "Optimize1", "Optimize2", "Optimize3", "Optimize4"]
        def parse(rows):
            out = {}
            for r in rows:
                m = re.match(r"(\d+) (\w+) (?:(\w+): )?.*?([\d.]+)%", r)
                self.assertTrue(m, r)
                out[m.group(1)] = (m.group(2), passes.index(m.group(3)) if m.group(3) in passes else -1)
            return out

        was, now = parse(before), parse(self.rows(b))
        self.assertEqual(sorted(now), sorted(was))
        for k, (state, pas) in was.items():
            self.assertNotEqual(now[k][0], "waiting", (k, was[k], now[k]))
            self.assertGreaterEqual(now[k][1], pas, (k, was[k], now[k]))
            if state == "completed":
                self.assertEqual(now[k][0], "completed", (k, was[k], now[k]))


class ParameterlessDialogs(UITest):
    """Dialogs that commands without parameters open."""

    board = Dialogs.__dict__["board"]
    schematic = Dialogs.__dict__["schematic"]

    def test_replace(self):
        """REPLACE without parameters: a device chooser of all libraries
        in use."""
        b, w = self.board()
        before = set(q["name"] for q in b.windows())
        b.exec_("REPLACE;", window=w["number"])
        b.wait(5)
        self.assertTrue([q for q in b.windows() if q["modal"] and q["name"] not in before], "REPLACE; opened no dialog")

    def test_variant(self):
        """VARIANT without parameters: the assembly variants dialog."""
        b, w = self.schematic()
        before = set(q["name"] for q in b.windows())
        b.exec_("VARIANT;", window=w["number"])
        b.wait(5)
        self.assertTrue([q for q in b.windows() if q["modal"] and q["name"] not in before], "VARIANT; opened no dialog")


class Properties(UITest):
    """INFO's Properties dialog for each kind of object."""

    def info(self, b, w, xy):
        x, y = xy
        b.exec_("INFO (%gmm %gmm);" % (x, y), window=w["number"])
        b.wait(5)

    def mm(self, b, w):
        b.exec_("GRID MM;", window=w["number"])

    def test_keyboard(self):
        """Eagle's keyboard in Properties: it opens on OK,
        Tab goes to Cancel, Apply, then the first field; Enter presses the
        button the keyboard is on (Apply keeps the dialog), Esc cancels."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "schematic"))
        b.exec_(pick("test_ui/info part", "INFO U2;"), window=w["number"])
        b.wait(10)
        def on():
            return [x["name"] for x in self.buttons_in(b, "Properties") if x.get("focused")]
        self.assertEqual(on(), ["dlg:OK"])
        for want in (["dlg:Cancel"], ["dlg:Apply"], []):
            b.key("tab")
            b.wait(4)
            self.assertEqual(on(), want)
        b.key("shift+tab")
        b.wait(4)
        self.assertEqual(on(), ["dlg:Apply"])
        b.key("enter")
        b.wait(5)
        self.assertIsNotNone(self.ui_window(b, "Properties"), "Enter on Apply closed the dialog")
        b.key("esc")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Properties"))

    def test_list_keyboard(self):
        """Eagle's list dialogs open with the keyboard on the
        list: Visible Layers on its first row, none selected; Space selects
        it, the arrows move the selection; Enter is OK. ADD on its first
        library; Space selects it without opening it, Down selects the
        next, and Enter with a library selected
        is Eagle's Error over the browser."""
        b = self.launch(ROUTED)
        w = self.front(b, self.drawing(b, "board"))
        def on(name):
            return [(x["name"], bool(x.get("open"))) for x in self.buttons_in(b, name) if x.get("focused")]
        b.exec_("DISPLAY;", window=w["number"])
        b.wait(10)
        self.assertEqual(on("Visible Layers"), [("item:Top", False)])
        b.key("space")
        b.wait(4)
        self.assertEqual(on("Visible Layers"), [("item:Top", True)])
        b.key("down")
        b.wait(5)
        (name, sel), = on("Visible Layers")
        self.assertNotEqual(name, "item:Top")
        self.assertTrue(sel)
        b.key("enter")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Visible Layers"))
        b.exec_("ADD;", window=w["number"])
        b.wait(30)
        first = on("ADD")
        self.assertEqual(len(first), 1, first)
        self.assertTrue(first[0][0].startswith("tree:"), first)
        b.key("space")
        b.wait(5)
        self.assertEqual(on("ADD"), first, "Space opened the library (Eagle's selects it)")
        b.key("down")
        b.wait(5)
        b.key("enter")
        b.wait(6)
        self.assertIsNotNone(self.ui_window(b, "Error"))
        self.assertIsNotNone(self.ui_window(b, "ADD"))
        b.key("enter")
        b.wait(6)
        self.assertIsNone(self.ui_window(b, "Error"))
        self.assertIsNotNone(self.ui_window(b, "ADD"))
        b.key("esc")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "ADD"))

    def check_objects(self, path, kind, objects, titles, draw=""):
        b = self.launch(path)
        w = self.drawing(b, kind)
        self.mm(b, w)
        if draw:
            b.exec_(draw, window=w["number"])
            b.exec_("INFO;", window=w["number"])
        for k, xy in sorted(objects.items()):
            p = b.properties_at(xy[0], xy[1], window=w["number"])
            self.assertIn(p["title"], titles[k], "%s at %s picked %s" % (k, xy, p["title"]))
            self.assert_no_float_noise(p, k)
            self.info(b, w, xy)
            self.assert_dialog(b, "Properties", w["title"])

    def test_board_objects(self):
        objs = board_objects(ROUTED)
        for k in ("Wire", "Via", "Text", "Polygon", "Attribute"):
            self.assertIn(k, objs)
        self.check_objects(ROUTED, "board", objs, {
            "Wire": ("Wire",), "Via": ("Via",), "Text": ("Text",), "Polygon": ("Polygon Edge",),
            "Attribute": ("Attribute",)})

    def test_schematic_objects(self):
        path = os.path.join(PAIR, NAME + ".sch")
        objs = schematic_objects(path)
        self.check_objects(path, "schematic", objs, {
            "Net": ("Net Wire", "Wire"), "Label": ("Label",), "Junction": ("Junction",),
            "Part": ("Part", "Instance"), "Text": ("Text",), "Attribute": ("Attribute",)})

    def test_drawn_board_objects(self):
        """Objects drawn here (the files have none): circle, rectangle,
        hole, frame, dimension; and a board element."""
        root = ET.parse(ROUTED).getroot()
        el = [e for e in root.iter("element") if e.get("name") == "U3"][0]
        self.check_objects(ROUTED, "board", {
            "Circle": (-93.0, -100.0), "Rectangle": (-80.0, -101.0), "Hole": (-60.0, -100.0),
            "Frame": (-35.0, -120.0), "Dimension": (-100.0, -140.0), "Device": at(el),
        }, {
            "Circle": ("Circle",), "Rectangle": ("Rectangle",), "Hole": ("Hole",), "Frame": ("Frame",),
            "Dimension": ("Dimension",), "Device": ("Device",),
        }, draw="LAYER 21; CIRCLE (-95 -100) (-93 -100); RECT (-82 -101) (-78 -99); HOLE 1 (-60 -100); "
                "FRAME (-50 -120) (-20 -105); DIMENSION (-100 -140) (-90 -140) (-95 -135);")

    def test_drawn_schematic_objects(self):
        """A bus, a circle and a frame drawn in the schematic."""
        path = os.path.join(PAIR, NAME + ".sch")
        self.check_objects(path, "schematic", {
            "Bus": (-90.0, -100.0), "Circle": (-68.0, -100.0), "Frame": (-35.0, -120.0),
        }, {
            "Bus": ("Bus Wire",), "Circle": ("Circle",), "Frame": ("Frame",),
        }, draw="BUS (-100 -100) (-80 -100); LAYER 94; CIRCLE (-70 -100) (-68 -100); "
                "FRAME (-50 -120) (-20 -105);")

    def test_dropdowns_and_esc(self):
        """Every dropdown of a track's Properties opens above the dialog
        at its field, not underneath it, and Esc closes only the
        dropdown."""
        b = self.launch(ROUTED)
        w = self.drawing(b, "board")
        self.info(b, w, track_of(ROUTED, "GND"))
        names = [x["name"] for x in self.buttons_in(b, "Properties")]
        for n in ("dlg:arrow:Width", "dlg:combo:Style", "dlg:combo:Cap", "dlg:combo:Layer", "dlg:combo:Net Class"):
            self.assertIn(n, names)
        self.assert_dialog(b, "Properties", w["title"])

    def pick_width(self, b, value):
        b.native_click("dlg:arrow:Width@Properties")
        b.wait(5)
        b.native_click("item:" + value)
        b.wait(5)

    def width(self, b, w, xy):
        p = b.properties_at(xy[0], xy[1], window=w["number"])
        return dict((q["name"], q["value"]) for q in p["properties"])["Width"]

    def test_pick_from_dropdown_then_ok(self):
        b = self.launch(ROUTED)
        w = self.drawing(b, "board")
        self.mm(b, w)
        xy = track_of(ROUTED, "GND")
        old = self.width(b, w, xy)
        self.info(b, w, xy)
        p = b.properties_at(xy[0], xy[1], window=w["number"])
        choices = [c for c in dict((q["name"], q["choices"]) for q in p["properties"])["Width"] if c != old]
        self.assertTrue(choices, "Width has no other choices")
        self.pick_width(b, choices[0])
        self.assertIsNotNone(self.ui_window(b, "Properties"), "picking a width closed the dialog")
        self.assertEqual(self.width(b, w, xy), old, "the width changed before OK")
        b.native_click("dlg:OK@Properties")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Properties"))
        self.assertEqual(float(self.width(b, w, xy)), float(choices[0]))
        self.assertTrue(self.drawing(b, "board")["dirty"])

    def test_cancel_changes_nothing(self):
        b = self.launch(ROUTED)
        w = self.drawing(b, "board")
        self.mm(b, w)
        xy = track_of(ROUTED, "GND")
        old = self.width(b, w, xy)
        self.info(b, w, xy)
        p = b.properties_at(xy[0], xy[1], window=w["number"])
        choices = [c for c in dict((q["name"], q["choices"]) for q in p["properties"])["Width"] if c != old]
        self.pick_width(b, choices[0])
        b.native_click("dlg:Cancel@Properties")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Properties"))
        self.assertEqual(self.width(b, w, xy), old)
        self.assertFalse(self.drawing(b, "board")["dirty"])

    def test_apply_keeps_the_dialog(self):
        b = self.launch(ROUTED)
        w = self.drawing(b, "board")
        self.mm(b, w)
        xy = track_of(ROUTED, "GND")
        old = self.width(b, w, xy)
        self.info(b, w, xy)
        p = b.properties_at(xy[0], xy[1], window=w["number"])
        choices = [c for c in dict((q["name"], q["choices"]) for q in p["properties"])["Width"] if c != old]
        self.pick_width(b, choices[0])
        b.native_click("dlg:Apply@Properties")
        b.wait(5)
        self.assertIsNotNone(self.ui_window(b, "Properties"), "Apply closed the dialog")
        self.assertEqual(float(self.width(b, w, xy)), float(choices[0]))


# --- the ADD browser ----------------------------------------------------------

LIBS = [os.path.join(BASE, "beagle-test.lbr"), SPARE_LBR]


class AddBrowser(UITest):

    def open_add(self):
        b = self.launch(os.path.join(PAIR, NAME + ".sch"), libraries=LIBS)
        w = self.front(b, self.drawing(b, "schematic"))
        b.exec_("ADD;", window=w["number"])
        b.wait(5)
        self.assertIsNotNone(self.ui_window(b, "ADD"), "ADD; opened no browser")
        for _ in range(50):
            if len(self.trees(b, libs_only=True)) == len(LIBS):
                break
            b.wait(5)
        self.assertEqual(sorted(t["name"] for t in self.trees(b, libs_only=True)),
                         sorted(["tree:beagle-test", "tree:" + SPARE]))
        return b, w

    def trees(self, b, libs_only=False):
        out = [x for x in self.buttons_in(b, "ADD") if x["name"].startswith("tree:")]
        if libs_only:
            out = [x for x in out if x["name"] in ("tree:beagle-test", "tree:" + SPARE)]
        return out

    def items(self, b):
        return [x["name"][5:] for x in self.buttons_in(b, "ADD") if x["name"].startswith("item:")]

    def test_filters_keep_the_tree_shut(self):
        """Pads and Smds filter; they do not open every library."""
        b, w = self.open_add()
        self.assertEqual([t["name"] for t in self.trees(b) if t["open"]], [])
        for c in ("check:Smds", "check:Pads", "check:Smds", "check:Pads"):
            b.native_click(c + "@ADD")
            b.wait(5)
            self.assertEqual([t["name"] for t in self.trees(b) if t["open"]], [], "%s opened libraries" % c)

    def test_search_opens_the_matches(self):
        """A search word opens the libraries with matches and lists only
        the matching devices (Eagle's words match whole names: 7400*)."""
        b, w = self.open_add()
        b.native_click("field:Search@ADD")
        b.type("7400*")
        b.wait(5)
        opened = [t["name"] for t in self.trees(b, libs_only=True) if t["open"]]
        self.assertEqual(opened, ["tree:beagle-test"])
        items = self.items(b)
        self.assertTrue(items, "no devices listed")
        for it in items:
            self.assertIn("7400", it.upper())

    def test_enter_takes_the_first_match(self):
        b, w = self.open_add()
        b.native_click("field:Search@ADD")
        b.type("7400*")
        b.wait(5)
        b.key("enter")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "ADD"), "Enter did not take the match")
        st = self.drawing(b, "schematic")
        self.assertEqual(st["command"], "ADD")
        self.assertNotIn("ADD", st["dialogs"] or [])

    def test_pads_and_smds_filters(self):
        """Both start checked, as in Eagle. Without Smds only footprints
        with pads show (DIL14, not R0805); without Pads only those with
        SMDs."""
        b, w = self.open_add()
        b.native_click("field:Search@ADD")
        b.type("*")
        b.wait(5)
        every = " ".join(self.items(b))
        self.assertIn("R0805", every)
        self.assertIn("DIL14", every)
        b.native_click("check:Smds@ADD")
        b.wait(5)
        pads = " ".join(self.items(b))
        self.assertIn("DIL14", pads)
        self.assertNotIn("R0805", pads)
        b.native_click("check:Smds@ADD")
        b.wait(3)
        b.native_click("check:Pads@ADD")
        b.wait(5)
        smds = " ".join(self.items(b))
        self.assertIn("R0805", smds)
        self.assertNotIn("DIL14", smds)


# --- menus and popups --------------------------------------------------------

class Menus(UITest):

    def check_menus(self, kind, path):
        b = self.launch(path)
        w = self.front(b, self.drawing(b, kind))
        win = self.os_window(b, w["title"])
        menus = [x for x in b.buttons() if x["name"].startswith("menu:") and x["window"] == w["title"]]
        self.assertGreaterEqual(len(menus), 8, "menus of %s: %s" % (kind, [x["name"] for x in b.buttons() if x["name"].startswith("menu:")]))
        for m in menus:
            before = set(x["name"] for x in b.windows())
            b.native_click(m["name"] + "@" + w["title"])
            b.wait(6)
            pops = self.new_popups(b, before)
            self.assertEqual(len(pops), 1, "%s did not open: %s" % (m["name"], [x["name"] for x in b.windows()]))
            p = pops[0]
            self.assert_visible_over(b, p, win, m["name"])
            mx, my, mw, mh = ui_rect(m)
            px, py = p["x"], p["y"]
            self.assertTrue(abs(py - (my + mh)) <= 6 and mx - 6 <= px <= mx + mw,
                            "%s opened at %s, not below its label %s" % (m["name"], ui_rect(p), ui_rect(m)))
            items = self.buttons_in(b, p["name"])
            self.assertTrue(items, "%s has no items" % m["name"])
            for it in items:
                self.assertTrue(inside(ui_rect(it), ui_rect(p)), "%s: %s is cut off" % (m["name"], it["name"]))
            b.key("esc")
            b.wait(5)
            self.assertEqual(self.new_popups(b, before), [], "Esc did not close %s" % m["name"])

    def test_board_menus(self):
        self.check_menus("board", os.path.join(PAIR, NAME + ".brd"))

    def test_schematic_menus(self):
        self.check_menus("schematic", os.path.join(PAIR, NAME + ".sch"))

    def toolbar_list(self, b, w, icon):
        """The items of a toolbar button's list (opened at its arrow, under
        the button), closed again: name, disabled."""
        before = set(x["name"] for x in b.windows())
        b.native_click("tblist:%s@%s" % (icon, w["title"]))
        b.wait(6)
        pops = self.new_popups(b, before)
        self.assertEqual(len(pops), 1, "%s's list did not open" % icon)
        btn = [x for x in b.buttons() if x["name"] == "tb:" + icon and x["window"] == w["title"]][0]
        self.assertLessEqual(abs(pops[0]["x"] - btn["x"]), 2)
        self.assertLessEqual(abs(pops[0]["y"] - (btn["y"] + btn["h"])), 2)
        items = [(x["name"][5:], x["disabled"]) for x in self.buttons_in(b, pops[0]["name"]) if x["name"].startswith("item:")]
        b.key("esc")
        b.wait(4)
        return dict(items)

    def test_toolbar_lists(self):
        """Eagle's toolbar buttons with a list: Layer Settings the board's
        layer presets, Last (on once the layers shown change) and New...;
        Grid and Zoom select Last and New...; the schematic's Layer
        Settings no presets; Open the drawings opened lately."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"), os.path.join(PAIR, NAME + ".sch"))
        w = self.front(b, self.drawing(b, "board"))
        layers = self.toolbar_list(b, w, "LAYERSET")
        for p in ("Preset_Bottom", "Preset_Standard", "Preset_Top"):
            self.assertIn(p, layers)
        self.assertTrue(layers["Last"], "Last on before a change")
        self.assertIn("New...", layers)
        self.assertEqual(self.toolbar_list(b, w, "GRIDSET"), {"Last": True, "New...": False})
        self.assertEqual(self.toolbar_list(b, w, "ZOOMSELECT"), {"Last": True, "New...": False})
        b.exec_("DISPLAY -21;", window=w["number"])
        b.wait(4)
        self.assertFalse(self.toolbar_list(b, w, "LAYERSET")["Last"], "Last off after DISPLAY -21")
        self.assertTrue(any(n.endswith(NAME + ".brd") for n in self.toolbar_list(b, w, "OPEN")))
        s = self.front(b, self.drawing(b, "schematic"))
        self.assertEqual(self.toolbar_list(b, s, "LAYERSET"), {"Last": True, "New...": False})

    def test_generate_cam_data(self):
        """Generate CAM data lists the files of the board's CAM job in
        "CAM Export File List" (Eagle's One-Click Manufacturing Export);
        Cancel closes it."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.native_click("tb:GENCAM@" + w["title"])
        files = []
        for _ in range(60):
            b.wait(10)
            items = [x for x in self.buttons_in(b, "CAM Export File List") if x["name"].startswith("item:")]
            files = [x["name"][5:] for x in sorted(items, key=lambda x: x["y"])]
            if files:
                break
        # Eagle's list for this board (the synthetic board has two copper
        # layers).
        g = "CAMOutputs/GerberFiles/"
        copper = pick("test_ui/gencam copper",
                      ["copper_top.gbr", "copper_bottom.gbr"])
        self.assertEqual(files, [g + "gerber_job.gbrjob"] + [g + c for c in copper] + [g + "profile.gbr",
                                 g + "soldermask_top.gbr", g + "soldermask_bottom.gbr", g + "solderpaste_top.gbr",
                                 g + "solderpaste_bottom.gbr", g + "silkscreen_top.gbr", g + "silkscreen_bottom.gbr",
                                 "CAMOutputs/DrillFiles/drill_1_16.xln", "CAMOutputs/Assembly/" + NAME + ".txt",
                                 "CAMOutputs/Assembly/PnP_" + NAME + "_front.txt", "CAMOutputs/Assembly/PnP_" + NAME + "_back.txt"])
        b.native_click("dlg:Cancel@CAM Export File List")
        b.wait(6)
        self.assertIsNone(self.ui_window(b, "CAM Export File List"))

    def test_toolbar_combos(self):
        """The layer (and sheet) combos of the parameter toolbar drop down
        below themselves, above the drawing window."""
        for kind, path in (("board", os.path.join(PAIR, NAME + ".brd")), ("schematic", os.path.join(PAIR, NAME + ".sch"))):
            b = self.launch(path)
            w = self.front(b, self.drawing(b, kind))
            win = self.ui_window(b, w["title"])
            combos = [x for x in self.buttons_in(b, w["title"]) if x["name"].startswith("combo:")]
            self.assertTrue(combos, "no combos in the %s window" % kind)
            for c in combos:
                self.assert_dropdown(b, c, win)
            b.close()

    def test_change_menu_at_the_drawing(self):
        """CHANGE; opens its menu in the drawing window, on top."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        before = set(x["name"] for x in b.windows())
        b.exec_("CHANGE;", window=w["number"])
        b.wait(5)
        pops = self.new_popups(b, before)
        self.assertEqual(len(pops), 1, "CHANGE; opened no menu")
        p = pops[0]
        self.assert_visible_over(b, p, self.os_window(b, w["title"]), "the CHANGE menu")
        self.assertTrue(inside(ui_rect(p), os_rect(self.os_window(b, w["title"]))),
                        "the CHANGE menu %s is not in the drawing window %s" % (ui_rect(p), os_rect(self.os_window(b, w["title"]))))
        b.key("esc")
        b.wait(5)
        self.assertEqual(self.new_popups(b, before), [])

    def test_context_menu(self):
        """A right click on a part opens its context menu at the mouse, on
        top."""
        b = self.launch(ROUTED)
        w = self.front(b, self.drawing(b, "board"))
        x, y = track_of(ROUTED, "GND")
        before = set(q["name"] for q in b.windows())
        # The mouse's screen position over the track.
        sx, sy = self.screen_of(b, w, x, y)
        b.native_click(x=sx, y=sy, button="r")
        b.wait(6)
        pops = self.new_popups(b, before)
        self.assertEqual(len(pops), 1, "no context menu: %s" % [q["name"] for q in b.windows()])
        p = pops[0]
        self.assert_visible_over(b, p, self.os_window(b, w["title"]), "the context menu")
        self.assertTrue(abs(p["x"] - sx) <= 8 and abs(p["y"] - sy) <= 8, "the context menu %s is not at the mouse %s" % (ui_rect(p), (sx, sy)))
        b.key("esc")
        b.wait(5)
        self.assertEqual(self.new_popups(b, before), [])

    def context_items(self, b, w, x, y):
        """The entries of the context menu a right click at (x, y) mm opens."""
        before = set(q["name"] for q in b.windows())
        sx, sy = self.screen_of(b, w, x, y)
        b.native_click(x=sx, y=sy, button="r")
        b.wait(6)
        pops = self.new_popups(b, before)
        self.assertEqual(len(pops), 1, "no context menu")
        # Entries and submenus (Eagle's Convert To Polygon, Breakout Bus...).
        xs = [q for q in b.buttons() if q["window"] == pops[0]["name"] and q["name"].startswith(("item:", "menu:"))]
        items = [q["name"][5:] for q in sorted(xs, key=lambda q: q["y"])]
        b.key("esc")
        b.wait(5)
        return items

    def test_context_menus_by_object(self):
        """The context menu of a track and of an element has Eagle's
        entries in Eagle's order (an airwire's has Route instead of Copy,
        Lock, Miter, Move and Split)."""
        b = self.launch(ROUTED)
        w = self.front(b, self.drawing(b, "board"))
        x, y = track_of(ROUTED, "GND")
        # Zoomed in as Eagle's menus were captured (objects.py), so that
        # only the object is in reach (several would add Next).
        b.exec_("GRID MM; WINDOW FIT; WINDOW 8; WINDOW (%g %g);" % (x, y), window=w["number"])
        b.wait(4)
        self.assertEqual(self.context_items(b, w, x, y),
                         ["Convert To Polygon", "Copy", "Delete", "Dimension", "Fanout Signal", "Lock", "Miter",
                          "Move", "Name", "Optimize", "Ratsnest", "Ripup", "Show", "Split", "New Group",
                          "Properties"])
        root = ET.parse(ROUTED).getroot()
        el = root.find("drawing/board/elements")[0]
        b.exec_("WINDOW (%s %s);" % (el.get("x"), el.get("y")), window=w["number"])
        b.wait(4)
        self.assertEqual(self.context_items(b, w, float(el.get("x")), float(el.get("y"))),
                         ["Attribute", "Copy", "Delete", "Fanout Device", "Lock", "Mirror", "Move", "Name", "Replace",
                          "Rotate", "Show", "Restore Position", "Value", "New Group", "Open Footprint",
                          "Copy Footprint to Library", "Properties"])

    def test_context_menus_plain_objects(self):
        """Holes, circles, plain wires, frames and rectangles (at a corner)
        have Eagle's menus, with Lock in a board."""
        src = os.path.join(tempfile.mkdtemp(prefix="beagle-ui-src-"), "plain.brd")
        self.addCleanup(shutil.rmtree, os.path.dirname(src), True)
        t = ET.parse(ROUTED)
        plain = t.getroot().find("drawing/board/plain")
        X0 = -70.0
        ET.SubElement(plain, "hole", x=str(X0), y="-20", drill="3.2")
        ET.SubElement(plain, "circle", x=str(X0), y="0", radius="3", width="0.254", layer="21")
        ET.SubElement(plain, "wire", x1=str(X0 - 5), y1="40", x2=str(X0 + 5), y2="40", width="0.254", layer="21")
        ET.SubElement(plain, "frame", x1=str(X0 - 15), y1="60", x2=str(X0 + 15), y2="90", columns="2", rows="2",
                      layer="21")
        ET.SubElement(plain, "rectangle", x1=str(X0 - 3), y1="-40", x2=str(X0 + 3), y2="-34", layer="21")
        t.write(src, encoding="utf-8", xml_declaration=True)
        b = self.launch(src)
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("GRID MM; WINDOW FIT; WINDOW 8;", window=w["number"])
        cases = [
            ((X0, -20), ["Copy", "Delete", "Lock", "Move", "Show", "New Group", "Properties"]),
            ((X0 + 3, 0), ["Copy", "Delete", "Dimension", "Lock", "Move", "Show", "New Group", "Properties"]),
            ((X0 + 2, 40), ["Convert To Polygon", "Copy", "Delete", "Dimension", "Lock", "Miter", "Move", "Show",
                            "Split", "New Group", "Properties"]),
            ((X0 - 15, 75), ["Copy", "Delete", "Lock", "Move", "Show", "New Group", "Properties"]),
            ((X0 - 3, -40), ["Copy", "Delete", "Lock", "Mirror", "Move", "Rotate", "Show", "New Group",
                             "Properties"]),
        ]
        for (x, y), want in cases:
            b.exec_("WINDOW (%g %g);" % (x, y), window=w["number"])
            b.wait(4)
            self.assertEqual(self.context_items(b, w, x, y), want, "at (%g %g)" % (x, y))

    def test_context_menus_library_objects(self):
        """A pad, an smd and a pin in the library editors have Eagle's
        menus: no New Group; Lock for a pad and an
        smd, Mirror for an smd and a pin."""
        b = self.launch(os.path.join(BASE, "beagle-test.lbr"))
        w = self.front(b, self.drawing(b, "library"))
        n = w["number"]
        for obj, (x, y), want in [
                ("DIP2.pac", (-1.27, 0), ["Copy", "Delete", "Lock", "Move", "Name", "Rotate", "Show", "Properties"]),
                ("R0805.pac", (-0.95, 0), ["Copy", "Delete", "Lock", "Mirror", "Move", "Name", "Rotate", "Show",
                                           "Properties"]),
                ("R.sym", (-5.08, 0), ["Copy", "Delete", "Mirror", "Move", "Name", "Rotate", "Show", "Properties"])]:
            b.exec_("EDIT %s; GRID MM; WINDOW FIT; WINDOW (%g %g);" % (obj, x, y), window=n)
            b.wait(5)
            self.assertEqual(self.context_items(b, w, x, y), want, obj)

    def context_pick(self, b, w, x, y, *path):
        """Right click at (x, y) mm and choose path[0] (then path[1] in its
        submenu)."""
        before = set(q["name"] for q in b.windows())
        sx, sy = self.screen_of(b, w, x, y)
        b.native_click(x=sx, y=sy, button="r")
        b.wait(6)
        pops = self.new_popups(b, before)
        self.assertTrue(pops, "no context menu at (%g %g): windows %s, prompt %r" % (
            x, y, [q["name"] for q in b.windows()], self.front(b, w).get("prompt")))
        pop = pops[0]["name"]
        if len(path) == 1:
            b.native_click("item:%s@%s" % (path[0], pop))
            b.wait(5)
            return
        b.native_click("menu:%s@%s" % (path[0], pop))
        b.wait(5)
        subs = [q for q in self.new_popups(b, before) if q["name"] != pop]
        self.assertTrue(subs, "no submenu for " + path[0])
        b.native_click("item:%s@%s" % (path[1], subs[0]["name"]))
        b.wait(5)

    def test_context_new_group_and_convert(self):
        """Eagle's context entries (tools/refharness/uisteps/ctxactions.py):
        New Group opens the New Group dialog and makes a group of the
        object; Convert To Polygon > Replace turns a closed loop of lines
        into a polygon."""
        src = os.path.join(tempfile.mkdtemp(prefix="beagle-ui-src-"), "ctx.brd")
        self.addCleanup(shutil.rmtree, os.path.dirname(src), True)
        t = ET.parse(ROUTED)
        plain = t.getroot().find("drawing/board/plain")
        X0 = -70.0
        loop = [(X0 - 5, 80), (X0 + 5, 80), (X0 + 5, 90), (X0 - 5, 90)]
        for i in range(4):
            (x1, y1), (x2, y2) = loop[i], loop[(i + 1) % 4]
            ET.SubElement(plain, "wire", x1=str(x1), y1=str(y1), x2=str(x2), y2=str(y2), width="0.254", layer="21")
        t.write(src, encoding="utf-8", xml_declaration=True)
        b = self.launch(src)
        w = self.front(b, self.drawing(b, "board"))
        n = w["number"]
        root = t.getroot()
        el = root.find("drawing/board/elements")[0]
        ex, ey = float(el.get("x")), float(el.get("y"))
        b.exec_("GRID MM; WINDOW FIT; WINDOW 8; WINDOW (%g %g);" % (ex, ey), window=n)
        b.wait(4)
        self.context_pick(b, w, ex, ey, "New Group")
        self.assertTrue(any(q["name"].startswith("New Group") and q.get("modal") for q in b.windows()),
                        "no New Group dialog")
        b.type("G1")
        b.key("enter")
        b.wait(5)
        b.exec_("WINDOW (%g 80);" % X0, window=n)
        b.wait(4)
        self.context_pick(b, w, X0, 80, "Convert To Polygon", "Replace")
        out = os.path.join(self.work, "ctx.brd")
        b.exec_("WRITE '%s';" % out, window=n)
        b.wait(4)
        r = ET.parse(out).getroot().find("drawing/board")
        polys = [p for p in r.find("plain") if p.tag == "polygon" and p.get("layer") == "21"]
        self.assertEqual(len(polys), 1, "the loop was not converted")
        groups = r.find("groups")
        self.assertIsNotNone(groups, "no group made")
        self.assertEqual([g.get("name") for g in groups], ["G1"])

    def test_context_copy_to_library(self):
        """Copy Footprint / Symbol / Device to Library copy into the open
        library and edit the copy there; a device set of the same name asks
        for a new one (Eagle)."""
        lib = os.path.join(tempfile.mkdtemp(prefix="beagle-ui-src-"), "alpha.lbr")
        self.addCleanup(shutil.rmtree, os.path.dirname(lib), True)
        shutil.copy(os.path.join(BASE, "empty.lbr"), lib)
        b = self.launch(ROUTED, testfix.path(os.path.join(BASE, "{base}.sch")), lib)
        lw = self.drawing(b, "library")
        out = os.path.join(self.work, "out.lbr")

        def library():
            b.exec_("WRITE @'%s';" % out, window=lw["number"])
            b.wait(4)
            r = ET.parse(out).getroot().find("drawing/library")
            return {t: [x.get("name") for x in (r.find(t) if r.find(t) is not None else [])]
                    for t in ("packages", "symbols", "devicesets")}

        # A part (the synthetic U2): where it is on the board and the
        # sheet, its package, symbol and device set, and how many
        # packages the device set has (as Eagle copies them).
        (bx, by), (sx, sy), pac, dev, npac = pick("test_ui/copy to library",
                                                   ((40, 40), (152.4, 88.9), "SO16", "CTRL16", 1))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("GRID MM; WINDOW FIT; WINDOW 8; WINDOW (%g %g);" % (bx, by), window=w["number"])
        b.wait(4)
        self.context_pick(b, w, bx, by, "Copy Footprint to Library")
        self.assertEqual(library()["packages"], [pac])
        s = self.front(b, self.drawing(b, "schematic"))
        b.exec_("GRID MM; WINDOW FIT; WINDOW 8; WINDOW (%g %g);" % (sx, sy), window=s["number"])
        b.wait(4)
        self.context_pick(b, s, sx, sy, "Copy Symbol to Library")
        self.assertEqual(library()["symbols"], [dev])
        s = self.front(b, self.drawing(b, "schematic"))
        self.context_pick(b, s, sx, sy, "Copy Device to Library")
        got = library()
        self.assertEqual(got["devicesets"], [dev])
        self.assertEqual(len(got["packages"]), npac)
        # Again: Copy Device Set asks for a new name.
        s = self.front(b, self.drawing(b, "schematic"))
        self.context_pick(b, s, sx, sy, "Copy Device to Library")
        self.assertTrue(any(q["name"].startswith("Copy Device Set") and q.get("modal") for q in b.windows()),
                        "no Copy Device Set question")
        b.type(dev + "2")
        b.key("enter")
        b.wait(5)
        self.assertEqual(library()["devicesets"], [dev, dev + "2"])

    def screen_of(self, b, w, x, y):
        r = b.to_screen(x, y, window=w["number"])
        return r["x"], r["y"]


class Keyboard(UITest):
    """The keys as Eagle 9.6.1's: Esc ends a command with nothing begun
    and first cancels what was begun; F1 opens the help at the active
    command; F3 and F4 zoom about the centre."""

    def open(self):
        b = self.launch(ROUTED)
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("GRID MM 1.27; WINDOW FIT;", window=w["number"])
        b.wait(4)
        return b, w

    def command(self, b, w):
        return self.front(b, w).get("command") or ""

    def test_esc_ends_command(self):
        b, w = self.open()
        for c in ("MOVE", "LINE", "ROUTE", "DELETE", "POLYGONIZE"):
            b.exec_(c, window=w["number"])
            b.wait(3)
            self.assertEqual(self.command(b, w), c)
            b.key("esc")
            b.wait(3)
            self.assertEqual(self.command(b, w), "", "%s: Esc did not end it" % c)

    def test_esc_cancels_begun_line(self):
        b, w = self.open()
        b.exec_("LINE", window=w["number"])
        b.wait(3)
        r = b.to_screen(30, 30, window=w["number"])
        b.native_click(x=r["x"], y=r["y"])
        b.wait(3)
        r = b.to_screen(35, 32, window=w["number"])
        b.native_click(x=r["x"], y=r["y"], button="move")
        b.wait(3)
        self.assertNotEqual(self.front(b, w).get("prompt"), "Left-click to start line", "the line did not start")
        b.key("esc")
        b.wait(3)
        st = self.front(b, w)
        self.assertEqual(st.get("command"), "LINE")
        self.assertEqual(st.get("prompt"), "Left-click to start line")
        b.key("esc")
        b.wait(3)
        self.assertEqual(self.command(b, w), "")

    def test_f1_opens_help_at_command(self):
        b, w = self.open()
        b.exec_("MOVE", window=w["number"])
        b.wait(3)
        b.key("f1")
        b.wait(8)
        self.os_window(b, "Beagle Help")
        shown = [x for x in b.buttons() if x["name"] == "item:MOVE" and x.get("open")]
        self.assertTrue(shown, "the help is not at MOVE")

    def test_f3_f4_zoom_about_centre(self):
        b, w = self.open()
        n = w["number"]
        for k, f in (("f3", 2.0), ("f4", 0.5)):
            b.exec_("WINDOW FIT;", window=n)
            b.wait(4)
            r0 = b.to_screen(0, 0, window=n)
            c = r0["canvas"]
            cx, cy = c[0] + c[2] / 2.0, c[1] + c[3] / 2.0
            # The drawing point at the canvas's centre stays there.
            wx, wy = (cx - r0["x"]) / r0["scale"], (r0["y"] - cy) / r0["scale"]
            b.key(k)
            b.wait(5)
            r1 = b.to_screen(wx, wy, window=n)
            self.assertAlmostEqual(r1["scale"] / r0["scale"], f, places=3)
            self.assertAlmostEqual(r1["x"], cx, delta=1.5)
            self.assertAlmostEqual(r1["y"], cy, delta=1.5)


class ParameterIcons(UITest):
    """The parameter toolbar's choices are icon buttons, as Eagle's, found
    by their names."""

    def test_route_icons(self):
        b = self.launch(ROUTED)
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("ROUTE", window=w["number"])
        b.wait(5)
        items = dict((x["name"], x) for x in b.buttons() if x["window"] == w["title"])
        for n in ("radio:Ignore Obstacles", "radio:Walkaround Obstacles", "combo:##choice"):
            self.assertIn(n, items)
        self.assertTrue(items["radio:Walkaround Obstacles"]["open"])
        # A square button, not a labelled radio button.
        r = items["radio:Ignore Obstacles"]
        self.assertLess(r["w"], 2 * r["h"])
        b.native_click("radio:Ignore Obstacles@" + w["title"])
        b.wait(4)
        items = dict((x["name"], x) for x in b.buttons() if x["window"] == w["title"])
        self.assertTrue(items["radio:Ignore Obstacles"]["open"])
        self.assertFalse(items["radio:Walkaround Obstacles"]["open"])
        # Push Obstacles is the third of the three.
        b.native_click("radio:Push Obstacles@" + w["title"])
        b.wait(4)
        items = dict((x["name"], x) for x in b.buttons() if x["window"] == w["title"])
        self.assertTrue(items["radio:Push Obstacles"]["open"])
        self.assertFalse(items["radio:Ignore Obstacles"]["open"])
        self.assertFalse(items["radio:Walkaround Obstacles"]["open"])
        self.assertFalse(items["radio:Push Obstacles"]["disabled"])


class MenuItems(UITest):
    """Every item of every menu (but File: native file dialogs, saving,
    closing): what it opens is on top (dialogs centred on the window,
    dropdowns and menus over it), Esc closes it, and nothing crashes."""

    def open_menu(self, b, w, menu):
        before = set(q["name"] for q in b.windows())
        b.native_click(menu + "@" + w["title"])
        b.wait(5)
        pops = self.new_popups(b, before)
        self.assertEqual(len(pops), 1, "%s did not open" % menu)
        return pops[0]

    def sweep(self, kind, path):
        b = self.launch(path)
        w = self.front(b, self.drawing(b, kind))
        menus = sorted(set(x["name"] for x in self.buttons_in(b, w["title"])
                           if x["name"].startswith("menu:") and x["name"] != "menu:File"))
        self.assertGreaterEqual(len(menus), 7, menus)
        done = 0
        for m in menus:
            p = self.open_menu(b, w, m)
            items = [x["name"] for x in self.buttons_in(b, p["name"])
                     if x["name"].startswith("item:") and not x["disabled"]]
            b.key("esc")
            b.wait(3)
            for it in items:
                w = self.front(b, self.drawing(b, kind))
                p = self.open_menu(b, w, m)
                before = set(q["name"] for q in b.windows())
                tabs = len(b.state()["windows"])
                b.native_click(it + "@" + p["name"])
                b.wait(8)
                what = "%s > %s" % (m[5:], it[5:])
                self.assertIsNone(self.ui_window(b, p["name"]), "%s: the menu stays open" % what)
                for q in [q for q in b.windows() if q["name"] not in before and not q["tooltip"]]:
                    if q["modal"]:
                        self.assert_dialog(b, q["name"], w["title"], esc=False, dropdowns=False)
                    elif q["popup"]:
                        self.assert_visible_over(b, q, self.os_window(b, w["title"]), what)
                    else:
                        z = [x["hwnd"] for x in b.zorder()]
                        self.assertIn(q["hwnd"], z, "%s: %s is not on screen" % (what, q["name"]))
                for _ in range(4):
                    if not [q for q in b.windows() if q["name"] not in before and not q["tooltip"]]:
                        break
                    b.key("esc")
                    b.wait(5)
                left = [q["name"] for q in b.windows() if q["name"] not in before and not q["tooltip"]]
                # New drawings and the CAM processor are windows of their own.
                if len(b.state()["windows"]) == tabs:
                    self.assertEqual(left, [], "%s: Esc does not close %s" % (what, left))
                done += 1
        self.assertGreater(done, 30)
        b.close()

    def test_board_menu_items(self):
        self.sweep("board", ROUTED)

    def test_schematic_menu_items(self):
        self.sweep("schematic", os.path.join(PAIR, NAME + ".sch"))


# --- windows -------------------------------------------------------------------

class Windows(UITest):

    def test_close_asks_on_top_of_the_window(self):
        """Closing a changed drawing asks to save, in front of its window;
        Esc and Cancel keep the drawing, No closes it."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("LAYER 21; LINE (1mm 1mm) (5mm 5mm);", window=w["number"])
        self.assertTrue(self.drawing(b, "board")["dirty"])
        kinds = sorted(x["kind"] for x in b.state()["windows"])
        b.native_close(w["title"])
        b.wait(5)
        self.assert_dialog(b, "Save changes?", w["title"], esc=False)
        b.key("esc")
        b.wait(5)
        self.assertIsNone(self.ui_window(b, "Save changes?"), "Esc did not cancel")
        self.assertEqual(sorted(x["kind"] for x in b.state()["windows"]), kinds)
        b.native_close(w["title"])
        b.wait(5)
        b.native_click("dlg:Cancel@Save changes?")
        b.wait(5)
        self.assertEqual(sorted(x["kind"] for x in b.state()["windows"]), kinds, "Cancel closed the drawing")
        b.native_close(w["title"])
        b.wait(5)
        b.native_click("dlg:No@Save changes?")
        b.wait(5)
        self.assertEqual(sorted(x["kind"] for x in b.state()["windows"] or []), [k for k in kinds if k != "board"], "No did not close the board")

    def test_board_from_schematic(self):
        """BOARD in a saved schematic without a board asks once, in front of
        the schematic, and opens the new board (it does not ask to save the
        schematic first). BOARD again shows the board without asking."""
        b = self.launch(os.path.join(PAIR, NAME + ".sch"))
        self.assertEqual([x["kind"] for x in b.state()["windows"]], ["schematic"])
        w = self.front(b, self.drawing(b, "schematic"))
        b.exec_("BOARD;", window=w["number"])
        b.wait(5)
        self.assert_dialog(b, "Warning", w["title"], esc=False)
        b.native_click("dlg:Yes@Warning")
        b.wait(10)
        self.assertIsNone(self.ui_window(b, "Warning"))
        kinds = sorted(x["kind"] for x in b.state()["windows"])
        self.assertEqual(kinds, ["board", "schematic"], "no board window")
        self.assertFalse(self.drawing(b, "schematic")["dirty"], "the schematic needs saving now")
        brd = self.drawing(b, "board")
        self.assertTrue(self.top(b)["title"].startswith(brd["title"]), "the new board is not in front")
        w = self.front(b, self.drawing(b, "schematic"))
        b.exec_("BOARD;", window=w["number"])
        b.wait(5)
        self.assertEqual([q["name"] for q in b.windows() if q["modal"]], [], "BOARD asked again")
        self.assertTrue(self.top(b)["title"].startswith(brd["title"]), "BOARD did not show the board")

    def run_palette_button(self, b, kind, w, n, more=False):
        """Click a palette button (from the extension popup when more): it
        starts its command, or opens a dialog or menu over the window, which
        Esc closes."""
        w = self.front(b, w)
        if more:
            b.native_click("palette:more@" + w["title"])
            b.wait(5)
            pops = [q for q in b.windows() if q["popup"] and q["name"] not in (w["title"],)]
            self.assertTrue(pops, "the palette's extension did not open after %s: %s %s" % (n, [q["name"] for q in b.windows()], [q["title"][:20] for q in b.zorder()]))
            self.assert_visible_over(b, pops[-1], self.os_window(b, w["title"]), "the palette's extension")
            owner = pops[-1]["name"]
        else:
            owner = w["title"]
        before = set(q["name"] for q in b.windows())
        b.native_click(n + "@" + owner)
        b.wait(5)
        opened = [q for q in b.windows() if q["name"] not in before and not q["tooltip"]]
        for q in opened:
            if q["modal"]:
                self.assertEqual(self.top(b)["hwnd"], q["hwnd"], "%s: %s is not on top" % (n, q["name"]))
            else:
                self.assert_visible_over(b, q, self.os_window(b, w["title"]), n)
        if more:
            self.assertIsNone(self.ui_window(b, owner), "%s: the extension stays open" % n)
        if not opened:
            # As in Eagle, the command stays active (after Esc too).
            self.assertEqual(self.drawing(b, kind)["command"], n, "%s did not start" % n)
        for _ in range(4):
            if not [q for q in b.windows() if q["name"] not in before and not q["tooltip"]]:
                break
            b.key("esc")
            b.wait(5)
        left = [q["name"] for q in b.windows() if q["name"] not in before and not q["tooltip"]]
        self.assertEqual(left, [], "%s: Esc does not close %s" % (n, left))

    def test_palette_buttons(self):
        """Every palette button is fully in view (or behind the extension
        button when the window is too low) and starts its command, or opens
        its dialog or menu on top. Nothing crashes."""
        for kind, path in (("board", ROUTED), ("schematic", os.path.join(PAIR, NAME + ".sch"))):
            b = self.launch(path)
            w = self.front(b, self.drawing(b, kind))
            mine = [x for x in self.buttons_in(b, w["title"]) if re.match(r"^[A-Z]+$", x["name"])]
            for x in mine:
                self.assertFalse(x["clipped"], "%s: %s is cut off at %s" % (kind, x["name"], ui_rect(x)))
            names = [x["name"] for x in mine]
            self.assertGreater(len(names), 20, "palette of %s: %s" % (kind, names))
            for n in names:
                self.run_palette_button(b, kind, w, n)
            hidden = []
            if [x for x in self.buttons_in(b, w["title"]) if x["name"] == "palette:more"]:
                b.native_click("palette:more@" + w["title"])
                b.wait(5)
                pops = [q for q in b.windows() if q["popup"]]
                hidden = [x["name"] for x in self.buttons_in(b, pops[-1]["name"]) if re.match(r"^[A-Z]+$", x["name"])]
                for x in self.buttons_in(b, pops[-1]["name"]):
                    self.assertFalse(x["clipped"], "%s: %s is cut off in the extension" % (kind, x["name"]))
                self.assertTrue(hidden, "the extension is empty")
                b.key("esc")
                b.wait(5)
                for n in hidden:
                    self.run_palette_button(b, kind, w, n, more=True)
            self.assertFalse(set(names) & set(hidden), "commands both in view and in the extension")
            b.close()

    def test_many_window_lookups(self):
        """Thousands of clicks in one session (test_pair.py) do not exhaust
        Windows callbacks (Go allows about 2000, so a lookup of the windows
        must not make a new one each time)."""
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        for _ in range(2500):
            b.zorder()
        self.assertTrue(b.zorder())

    def test_tooltips_on_top(self):
        b = self.launch(os.path.join(PAIR, NAME + ".brd"))
        w = self.front(b, self.drawing(b, "board"))
        for n in ("MOVE", "ROUTE", "INFO"):
            b.native_move(n + "@" + w["title"])
            b.wait(40)
            tips = [q for q in b.windows() if q["tooltip"]]
            self.assertTrue(tips, "%s has no tooltip" % n)
            self.assertEqual(self.top(b)["hwnd"], tips[0]["hwnd"], "the tooltip of %s is not on top" % n)
            self.assert_on_screen(b, ui_rect(tips[0]), "the tooltip of " + n)


class Panels(UITest):
    """The dock's panels (Eagle 9.6.1's): the Selection Filter,
    the Inspector and the Design Manager, alone under a header or as
    tabs."""

    def board(self):
        b = self.launch(ROUTED)
        w = self.front(b, self.drawing(b, "board"))
        b.exec_("GRID MM;", window=w["number"])
        return b, w

    def names(self, b, prefix):
        return sorted(x["name"] for x in b.buttons() if x["name"].startswith(prefix))

    def test_tabs(self):
        """One panel under its header (close, float); several as tabs in the
        order they were opened."""
        b, w = self.board()
        b.exec_("SET SELECTION_FILTER ON;", window=w["number"])
        b.wait(12)
        self.assertTrue(self.names(b, "button:Close Selection Filter"))
        b.exec_("SET INSPECTOR ON;", window=w["number"])
        b.wait(12)
        self.assertEqual(self.names(b, "tab:"), ["tab:Inspector", "tab:Selection Filter"])
        b.native_click("tab:Inspector" + "@" + w["title"])
        b.wait(12)
        self.assertTrue(self.names(b, "section:"), "the Inspector did not show")
        b.exec_("SET SELECTION_FILTER OFF; SET INSPECTOR TOGGLE;", window=w["number"])
        b.wait(12)
        self.assertFalse(self.names(b, "tab:") + self.names(b, "button:Close "))

    def test_selection_filter(self):
        """SET SELECTTYPES shows in the panel; a click on a row keeps it
        alone; the toolbar's funnel hides and shows the panel."""
        b, w = self.board()
        b.exec_("SET SELECTION_FILTER ON; SET SELECTTYPES HOLE WIRE VIA;", window=w["number"])
        b.wait(12)
        on = [n for n in self.names(b, "item:sftype:") if n.endswith(":true")]
        self.assertEqual(on, ["item:sftype:Hole:true", "item:sftype:Via:true", "item:sftype:Wire:true"])
        b.native_click("item:sftype:Circle:false" + "@" + w["title"])
        b.wait(12)
        on = [n for n in self.names(b, "item:sftype:") if n.endswith(":true")]
        self.assertEqual(on, ["item:sftype:Circle:true"])
        b.native_click("tb:FILTER" + "@" + w["title"])
        b.wait(12)
        self.assertFalse(self.names(b, "item:sftype:"))
        b.native_click("tb:FILTER" + "@" + w["title"])
        b.wait(12)
        self.assertTrue(self.names(b, "item:sftype:Circle:true"), "the panel came back without its settings")

    def test_inspector(self):
        """Nothing selected: the board's information; GROUP ALL: the kinds,
        the common properties and the objects."""
        b, w = self.board()
        b.exec_("SET INSPECTOR ON;", window=w["number"])
        b.wait(12)
        # As Eagle's Inspector shows it.
        self.assertIn(pick("test_ui/inspector total", "item:info:Elements Total: 31"), self.names(b, "item:info:"))
        b.exec_("GROUP ALL;", window=w["number"])
        b.wait(12)
        self.assertEqual(self.names(b, "section:"), ["section:Properties of Assorted Objects", "section:Quick Actions",
                                                    "section:Selected Objects", "section:Shown Types"])

    def test_design_manager(self):
        """A device picked in the Devices list becomes the selection and
        its pads fill Items (C1's two)."""
        b, w = self.board()
        b.exec_("SET DESIGN_MANAGER ON;", window=w["number"])
        b.wait(12)
        # C1, the first row (a row scrolled out of the list takes no click).
        rows = [n for n in self.names(b, "item:dmrow:Devices:") if n.startswith("item:dmrow:Devices:C1|")]
        self.assertTrue(rows, "no C1 in Devices")
        b.native_click(rows[0] + "@" + w["title"])
        b.wait(10)
        st = [x for x in b.state()["windows"] if x["number"] == w["number"]][0]
        self.assertEqual(st["group"], 1)
        self.assertEqual(len(self.names(b, "item:dmrow:Items:")), 2)


class ControlPanelTree(UITest):
    """The Control Panel's tree as Eagle 9.6.1's: a library opens into its
    device sets, Footprints and Symbols; View > Sort by name or by type; View >
    Extended mode closes every branch; Search in tree finds rows in the
    tree's order; File > New > CAM Job opens the CAM Processor without a
    board."""

    def control_panel(self):
        d = self.dir = tempfile.mkdtemp(prefix="cptree")
        self.addCleanup(shutil.rmtree, d, True)
        libs = os.path.join(d, "libraries")
        proj = os.path.join(d, "projects", "mixed")
        os.makedirs(libs)
        os.makedirs(proj)
        for f in LIBS:
            shutil.copy(f, libs)
        for n in ("zeta.sch", "alpha.brd", "aaa.txt", "beta.cam"):
            open(os.path.join(proj, n), "w").close()
        settings = os.path.join(d, "beaglerc.json")
        with open(settings, "w") as fh:
            json.dump({"Print": {"ToFile": True}, "LibraryPath": [libs], "ProjectPath": [os.path.join(d, "projects")],
                       "CamPath": [os.path.join(d, "cam")]}, fh)
        b = Beagle.launch([], single=False, exe=os.environ.get("BEAGLE_EXE"), invisible=False, settings=settings)
        self.addCleanup(b.close)
        b.wait(8)
        return b

    def rows(self, b):
        r = [x for x in b.buttons() if x["window"] == "Control Panel" and x["name"].startswith("item:")]
        return [x["name"][5:] for x in sorted(r, key=lambda x: x["y"])]

    def row(self, b, name):
        return [x for x in b.buttons() if x["window"] == "Control Panel" and x["name"] == "item:" + name][0]

    def expand(self, b, *rows):
        for name, depth in rows:
            r = self.row(b, name)
            b.native_click(x=r["x"] + depth * 20 + 10, y=r["y"] + r["h"] // 2)
            b.wait(5)

    def menu(self, b, top, *path):
        b.native_click("menu:%s@##MainMenuBar" % top)
        b.wait(5)
        for p in path[:-1]:
            b.native_move("menu:" + p)
            b.wait(6)
        items = dict((x["name"], x) for x in b.buttons() if x["name"].startswith("item:"))
        b.native_click("item:" + path[-1])
        b.wait(8)
        return items

    def status(self, b):
        return [x for x in b.buttons() if x["name"] == "field:Control Panel status"][0]["value"]

    def test_library_rows_and_sort(self):
        b = self.control_panel()
        self.expand(b, ("Libraries", 0), ("libraries", 1), ("beagle-test.lbr", 2))
        rows = self.rows(b)
        i = rows.index("beagle-test.lbr")
        self.assertEqual(rows[i + 1:i + 7], ["7400", "C", "GND", "R", "Footprints", "Symbols"])
        self.expand(b, ("Projects", 0), ("projects", 1), ("mixed", 2))
        rows = self.rows(b)
        i = rows.index("mixed")
        self.assertEqual(rows[i + 1:i + 5], ["aaa.txt", "alpha.brd", "beta.cam", "zeta.sch"])
        items = self.menu(b, "View", "Sort", "by type")
        self.assertTrue(items["item:by name"]["open"], "by name is not checked at first")
        rows = self.rows(b)
        i = rows.index("mixed")
        self.assertEqual(rows[i + 1:i + 5], ["alpha.brd", "beta.cam", "zeta.sch", "aaa.txt"], "the branches did not stay open")
        items = self.menu(b, "View", "Sort", "by type")
        self.assertTrue(items["item:by type"]["open"] and not items["item:by name"]["open"], "by type is not checked")
        items = self.menu(b, "View", "Extended mode")
        self.assertTrue(items["item:Extended mode"]["open"], "Extended mode is not on at first")
        self.assertNotIn("libraries", self.rows(b), "Extended mode did not close the branches")

    def searched(self, b):
        """Waits for the search in the tree to end (it runs in the
        background: "Searching ..." until then; slower on a busy machine)."""
        b.wait(30)
        for _ in range(120):
            if not self.status(b).startswith("Searching"):
                return
            b.wait(5)

    def test_search(self):
        b = self.control_panel()
        self.menu(b, "View", "Search in tree")
        b.type("r")
        b.wait(3)
        b.native_click("dlg:> Next")
        self.searched(b)
        self.assertTrue(self.status(b).startswith("R@") and self.status(b).endswith("beagle-test.lbr"), self.status(b))
        self.assertIn("7400", self.rows(b), "the found row's branches did not open")
        b.native_click("dlg:> Next")
        self.searched(b)
        b.native_click("dlg:> Next")
        self.searched(b)
        # The third hit is in the second library (synth-parts.lbr: its R).
        third = pick("test_ui/third hit", ("R@", "synth-parts.lbr"))
        self.assertTrue(self.status(b).startswith(third[0]) and self.status(b).endswith(third[1]), self.status(b))
        b.native_click("dlg:< Prev")
        self.searched(b)
        self.assertTrue(self.status(b).startswith("R@"), self.status(b))
        b.native_click("dlg:clear##cpsearch")
        b.wait(3)
        b.type("zzzq")
        b.native_click("dlg:> Next")
        self.searched(b)
        self.assertEqual(self.status(b), "No match for search!")
        # The field is an editable combo, as Eagle's: its arrow lists the
        # searches made; one picked goes into the field.
        b.native_click("combo:##Search")
        b.wait(4)
        self.assertIn("r", self.popup(b))
        b.native_click("item:r")
        b.wait(4)
        field = [x for x in b.buttons() if x["name"] == "field:Search"][0]
        self.assertEqual(field["value"], "r")

    def popup(self, b):
        r = [x for x in b.buttons() if x["name"].split(":")[0] in ("item", "menu") and
             x["window"] not in ("Control Panel", "##MainMenuBar")]
        return [x["name"].split(":", 1)[1] for x in sorted(r, key=lambda x: x["y"])]

    def rmenu(self, b, name):
        r = self.row(b, name)
        b.native_click(x=r["x"] + 140, y=r["y"] + r["h"] // 2, button="r")
        b.wait(6)
        return self.popup(b)

    def close_menu(self, b):
        b.key("esc")
        b.wait(4)

    def test_context_menus(self):
        """Each kind of row's menu, Eagle's entries in Eagle's order."""
        b = self.control_panel()
        self.expand(b, ("Libraries", 0), ("libraries", 1), ("beagle-test.lbr", 2), ("Projects", 0), ("projects", 1),
                    ("mixed", 2))
        for row, want in [
            ("Libraries", ["Open library manager", "Use all", "Use none", "Search in folder"]),
            ("libraries", ["New Folder", "Edit Description", "Use all", "Use none", "Search in folder"]),
            ("beagle-test.lbr", ["Open", "Show in Explorer", "Rename", "Delete", "Copy", "Use", "Update", "Update in Library"]),
            ("7400", ["Add to Schematic", "Open in Library", "Copy to Library"]),
            ("projects", ["New Folder", "New Project", "Edit Description", "Use all", "Use none", "Search in folder"]),
            ("mixed", ["Open Project", "New", "Rename", "Copy", "Delete", "Edit Description", "Use all", "Use none",
                       "Search in folder"]),
            ("aaa.txt", ["Open", "Show in Explorer", "Rename", "Delete", "Copy", "Print"]),
            ("alpha.brd", ["Open", "Show in Explorer", "Rename", "Delete", "Copy", "Print..."]),
            ("beta.cam", ["Open", "Show in Explorer", "Rename", "Delete", "Copy"]),
        ]:
            got = self.rmenu(b, row)
            self.assertEqual([n for n in got if n in want], want, row)
            self.assertEqual(len(got), len(want), "%s: %s" % (row, got))
            self.close_menu(b)

    def test_print_without_window(self):
        """A drawing's Print... prints from the Control Panel: the Print
        dialog opens and the drawing gets no window, as Eagle's."""
        b = self.control_panel()
        shutil.copy(os.path.join(PAIR, NAME + ".brd"), os.path.join(self.dir, "projects", "mixed", "alpha.brd"))
        self.expand(b, ("Projects", 0), ("projects", 1), ("mixed", 2))
        self.rmenu(b, "alpha.brd")
        b.native_click("item:Print...")
        b.wait(10)
        self.assertIn("Print", [q["name"] for q in b.windows()])
        self.assertEqual([w["title"] for w in b.state()["windows"] or [] if w["title"].endswith("alpha.brd")], [])
        b.key("esc")
        b.wait(5)

    def test_file_actions(self):
        """New Folder and Rename edit the name in the tree; Delete asks
        first; Copy asks for the name."""
        b = self.control_panel()
        self.expand(b, ("Projects", 0), ("projects", 1), ("mixed", 2))
        projects = os.path.join(self.dir, "projects")
        self.rmenu(b, "projects")
        b.native_click("item:New Folder")
        b.wait(8)
        self.assertTrue(os.path.isdir(os.path.join(projects, "New_Folder")))
        b.type("made")
        b.key("enter")
        b.wait(8)
        self.assertTrue(os.path.isdir(os.path.join(projects, "made")), os.listdir(projects))
        self.rmenu(b, "aaa.txt")
        b.native_click("item:Rename")
        b.wait(8)
        b.type("bbb.txt")
        b.key("enter")
        b.wait(8)
        self.assertTrue(os.path.exists(os.path.join(projects, "mixed", "bbb.txt")), os.listdir(os.path.join(projects, "mixed")))
        self.rmenu(b, "zeta.sch")
        b.native_click("item:Delete")
        b.wait(8)
        self.assertTrue(os.path.exists(os.path.join(projects, "mixed", "zeta.sch")), "deleted before the question")
        b.native_click("dlg:Yes")
        b.wait(8)
        self.assertFalse(os.path.exists(os.path.join(projects, "mixed", "zeta.sch")))
        copy = os.path.join(projects, "mixed", "copied.brd")
        self.rmenu(b, "alpha.brd")
        t = b.answer_file_dialog(copy, "Copy")
        b.native_click("item:Copy")
        t.join(30)
        b.wait(8)
        self.assertTrue(os.path.exists(copy), t.result)

    def test_new_cam_job(self):
        b = self.control_panel()
        self.menu(b, "File", "New", "CAM Job")
        b.wait(10)
        cam = [x for x in b.buttons() if x["name"] == "dlg:Process Job"]
        self.assertTrue(cam, "no CAM Processor")
        self.assertTrue(cam[0]["disabled"], "Process Job is on without a board")


if __name__ == "__main__":
    unittest.main()
