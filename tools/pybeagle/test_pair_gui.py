"""The pair rebuilt through the GUI only: no command is typed.

The same rebuild as test_pair.py (which types GRID, WINDOW, WRITE, CLASS,
CHANGE, LAYER and a label's orientation where an Eagle user may type
too), with each of those done the way a user does it with the mouse:

- GRID: View > Grid... (Size, the unit, OK);
- WINDOW: Zoom to fit and the mouse wheel over the point to work at;
- WRITE: File > Save as... and the system's file dialog;
- CLASS and CHANGE CLASS: Edit > Net classes... (Rules: the classes'
  names, widths, drills and clearances; Classes: the nets of each class);
- LAYER, CHANGE STYLE and CHANGE WIDTH: the parameter toolbar's Layer,
  Style and Width;
- a mirrored label: placed, then MIRROR (answering the selection question
  when the label lies on its wire).

The result is checked against the original files as in test_pair.py.

    python test_pair_gui.py        (bin/beagle.exe, about 20 minutes)
"""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import test_pair  # noqa: E402  (as a module: its test is not run here)
from test_pair import UI, Board, Beagle, NAME  # noqa: E402


class GuiUI(UI):
    """Real clicks in one drawing window, and nothing typed in its command
    line."""

    def command(self, text):
        self.t.fail("typed a command (GUI only): %s" % text)

    # --- the mouse wheel instead of WINDOW ---

    def screen_point(self, x, y):
        """The screen pixel of a drawing point: Zoom to fit when it is off
        the canvas (and the wheel out if it is still off), then mouse
        wheel notches over it until a grid step is at least 6 pixels (the
        wheel zooms about the mouse)."""
        p = self.b.to_screen(x, y, window=self.number)
        if not p["inside"]:
            self.button("tb:ZOOMFIT", 3)
            p = self.b.to_screen(x, y, window=self.number)
        for _ in range(40):
            if p["inside"]:
                break
            # Out with the wheel about the canvas's middle.
            cx, cy, cw, ch = p["canvas"]
            self.b.native_click(x=cx + cw / 2, y=cy + ch / 2, button="wheeldown")
            self.b.wait(2)
            p = self.b.to_screen(x, y, window=self.number)
        self.t.assertTrue(p["inside"], "(%g %g) is not on the canvas" % (x, y))
        grid = self.state()["grid_mm"]
        for _ in range(40):
            if p["scale"] * grid >= 6:
                break
            self.b.native_click(x=p["x"], y=p["y"], button="wheelup")
            self.b.wait(2)
            p = self.b.to_screen(x, y, window=self.number)
        if p["scale"] * grid < 6:
            self.b.screenshot(os.path.join(self.t.out, "wheel-failed.png"))
            self.t.fail("the wheel did not zoom in at (%g %g): %r; z-order %r; state %r" % (
                x, y, p, [z["title"] for z in self.b.zorder()], self.state()))
        self.t.assertTrue(p["inside"])
        return p["x"], p["y"]

    # --- menus, dialogs and the parameter toolbar ---

    def menu(self, top, item):
        """A menu bar entry, then an item of the menu it opened."""
        before = set(w["name"] for w in self.b.windows())
        self.button("menu:" + top, 5)
        pops = [w for w in self.b.windows() if w["popup"] and w["name"] not in before]
        self.t.assertTrue(pops, "the %s menu did not open" % top)
        items = [x["name"] for x in self.b.buttons() if x["window"] == pops[-1]["name"]]
        self.t.assertIn("item:" + item, items, "%s > %s: the menu has %s" % (top, item, items))
        self.b.native_click("item:%s@%s" % (item, pops[-1]["name"]))
        self.b.wait(5)

    def choose(self, combo, item, window=None):
        """Open a combo box and click one of its entries (by name, or the
        first starting with item when it ends in a space)."""
        window = window or self.title
        before = set(w["name"] for w in self.b.windows())
        self.b.native_click("%s@%s" % (combo, window))
        self.b.wait(4)
        pops = [w for w in self.b.windows() if w["popup"] and w["name"] not in before]
        self.t.assertTrue(pops, "%s did not open" % combo)
        pop = pops[-1]
        entries = dict((x["name"], x) for x in self.b.buttons() if x["window"] == pop["name"])
        pick = "item:" + item
        if item.endswith(" "):
            pick = [n for n in entries if n.startswith("item:" + item)][0]
        self.t.assertIn(pick, entries)
        # A long list: the wheel over it until the entry is in view.
        for _ in range(30):
            e = entries[pick]
            mid = e["y"] + e["h"] / 2
            if pop["y"] + 2 < mid < pop["y"] + pop["h"] - 2:
                break
            self.b.native_click(x=pop["x"] + pop["w"] / 2, y=pop["y"] + pop["h"] / 2,
                                button="wheeldown" if mid > pop["y"] else "wheelup")
            self.b.wait(2)
            entries = dict((x["name"], x) for x in self.b.buttons() if x["window"] == pop["name"])
        if entries[pick]["open"]:
            # Already the one chosen: close the list.
            self.b.key("esc")
        else:
            self.b.native_click("%s@%s" % (pick, pops[-1]["name"]))
        self.b.wait(4)

    def field(self, name, text, window=None):
        """Type into a field (its old text replaced); Enter in the
        parameter toolbar (in a dialog Enter would be OK)."""
        window = window or self.title
        self.b.native_click("%s@%s" % (name, window))
        self.b.wait(2)
        self.b.key("ctrl+a")
        self.b.type(text)
        if window == self.title:
            self.b.key("enter")
        self.b.wait(3)

    def grid(self, size, unit):
        """View > Grid...: the unit and the Size, OK."""
        self.menu("View", "Grid...")
        self.dialog("Grid")
        # The unit first: a size typed in the old unit may be invalid (its
        # error tooltip then covers the unit list).
        self.choose("combo:##sizeunit", unit, "Grid")
        self.field("field:Size:", size, "Grid")
        self.b.native_click("dlg:OK@Grid")
        self.b.wait(4)
        self.closed("Grid")

    def layer(self, number):
        """The parameter toolbar's Layer."""
        self.choose("combo:##layer", "%d " % number)
        self.t.assertEqual(self.state()["layer"], number)

    def save_as(self, path):
        """File > Save as..., answering the system's file dialog."""
        answer = self.b.answer_file_dialog(path)
        self.menu("File", "Save as...")
        answer.join(30)
        self.t.assertNotIn("error", answer.result, answer.result.get("error"))
        self.b.wait(5)


class PairRebuildGUI(test_pair.PairRebuild):

    def ui(self, b, number):
        return GuiUI(self, b, number)

    def test_rebuild(self):
        # -nativedialogs: Save as... opens the system's file dialog, which
        # the API answers.
        b = Beagle.launch([], single=False, exe=os.environ.get("BEAGLE_EXE"), libpath=[self.lbr],
                          invisible=False, extra=("-nativedialogs",))
        self.addCleanup(b.close)
        b.wait(5)
        sch = os.path.join(self.work, NAME + ".sch")

        # 1. A new schematic, from the Control Panel's File menu.
        for n in ("menu:File", "menu:New", "item:Schematic"):
            b.native_click(n)
            b.wait(5)
        wins = [w for w in b.state()["windows"] or [] if w.get("kind") == "schematic"]
        self.assertEqual(len(wins), 1, "File > New > Schematic opened no schematic")
        ui = self.ui(b, wins[0]["number"])
        ui.front()
        ui.grid("0.1", "inch")
        ui.button("tb:ZOOMFIT")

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
        ui.save_as(sch)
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
        routed = Board(brd)
        self.assertGreater(routed.wires, 0, "the autorouter put no tracks on the board")
        self.cam(board)
        if problems:
            print("\n".join(problems))

    # --- the schematic ---

    def set_classes(self, ui):
        """Edit > Net classes...: Add a class for each of the original's,
        its name, width, drill and clearances on the Rules tab, then on the
        Classes tab the nets of each class (selected in No Member, >)."""
        b = ui.b
        dlg = "Net classes"
        ui.menu("Edit", "Net classes...")
        ui.dialog(dlg)
        for c in self.sch.classes:
            if c["number"] > 0:
                b.native_click("dlg:Add@" + dlg)
                b.wait(4)
        b.native_click("tab:Rules@" + dlg)
        b.wait(4)
        if "field:clearance 1 0" not in [x["name"] for x in b.buttons() if x["window"] == dlg]:
            # The matrix is folded (each class's own clearance): >> shows
            # the clearances between classes.
            b.native_click("dlg:>>@" + dlg)
            b.wait(4)
        for c in self.sch.classes:
            n = c["number"]
            ui.field("field:name %d" % n, c["name"], dlg)
            ui.field("field:width %d" % n, "%gmm" % c["width"], dlg)
            ui.field("field:drill %d" % n, "%gmm" % c["drill"], dlg)
            for k in range(n + 1):
                # Between classes the higher class holds the clearance.
                ui.field("field:clearance %d %d" % (n, k), "%gmm" % c["clearances"].get(k, 0), dlg)
        b.native_click("tab:Classes@" + dlg)
        b.wait(4)
        for c in self.sch.classes:
            nets = [n for n, k in sorted(self.sch.net_classes.items()) if k == c["number"] and c["number"] > 0]
            if not nets:
                continue
            self.click_class_item(b, dlg, c["name"], 0)
            for net in nets:
                # The list is long: its search field finds the net.
                ui.field("field:No Member", net, dlg)
                self.click_class_item(b, dlg, net, 1)
                b.native_click("dlg:>@" + dlg)
                b.wait(3)
            ui.field("field:No Member", "", dlg)
        b.native_click("dlg:OK@" + dlg)
        b.wait(5)
        ui.closed(dlg)
        ui.check("the net classes")

    def click_class_item(self, b, dlg, name, column):
        """Click a name in the dialog's class list (column 0) or No Member
        list (column 1)."""
        mine = [x for x in b.buttons() if x["window"] == dlg]
        no_x = [x for x in mine if x["name"] == "field:No Member"][0]["x"]
        hits = [x for x in mine if x["name"] == "item:" + name and (x["x"] < no_x - 5) == (column == 0)]
        self.assertTrue(hits, "%s is not in the %s list" % (name, ["class", "No Member"][column]))
        h = hits[0]
        b.native_click(x=h["x"] + 5, y=h["y"] + h["h"] / 2)
        b.wait(3)

    def place_labels(self, ui):
        """LABEL: click the segment, rotate with the right button, click the
        place; a mirrored label then gets MIRROR (whose click may ask which
        object is meant: the label's turn is taken)."""
        for seg in self.sch.segments:
            for (x, y, (m, angle)) in seg["labels"]:
                w = min(seg["wires"], key=lambda w: min(abs(w[0] - x) + abs(w[1] - y), abs(w[2] - x) + abs(w[3] - y)))
                ui.tool("LABEL")
                ui.click((w[0] + w[2]) / 2, (w[1] + w[3]) / 2)
                for _ in range(angle // 90):
                    ui.click(x, y, "r")
                ui.click(x, y)
                ui.check("label of %s" % seg["net"])
                if m:
                    self.mirror_label(ui, x, y, seg["net"])

    def mirror_label(self, ui, x, y, net):
        ui.tool("MIRROR")
        ui.click(x, y)
        ui.answer_select(x, y, "Label: %s" % net)
        ui.check("mirroring the label of %s" % net)

    def draw_frame(self, ui):
        """The frame's lines: LINE, then Layer 97, Style longdash and
        Width 0.006 in the parameter toolbar."""
        ui.tool("LINE")
        ui.layer(97)
        ui.choose("combo:##Style:", "longdash")
        ui.field("field:Width:", "0.006")
        for x1, y1, x2, y2, layer, style in self.sch.lines:
            ui.click(x1, y1)
            ui.click(x2, y2)
            ui.click(x2, y2)
        ui.check("drawing the frame")
        self.place_texts(ui, self.sch.texts)

    def place_texts(self, ui, texts):
        """TEXT: type it in the Text dialog, choose the layer in the
        parameter toolbar, click its place."""
        for x, y, layer, text in texts:
            ui.tool("TEXT")
            ui.prompt("Text", text)
            ui.layer(layer)
            ui.click(x, y)
            ui.check("text %r" % text)

    # --- the board ---

    def make_board(self, ui):
        """BOARD from the toolbar (Yes to creating it); the grid with the
        Grid dialog."""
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
        board = self.ui(b, wins[0]["number"])
        board.front()
        board.check("BOARD")
        # The grid test_pair sets by command (one the elements' positions
        # are on), here with the dialog.
        _, unit, size = test_pair.testfix.pick("test_pair/grid", "GRID MM 0.01").split()
        board.grid(size, unit.lower())
        board.button("tb:ZOOMFIT")
        return board

    def draw_restricts(self, board):
        """The restrict areas: POLYGON, Width 0.006 and the layer in the
        parameter toolbar, closed by clicking the first corner again."""
        for layer, pts in self.brd.polygons:
            board.tool("POLYGON")
            board.field("field:Width:", "0.006")
            board.layer(layer)
            for x, y in pts + pts[:1]:
                board.click(x, y)
            board.check("restrict polygon")


if __name__ == "__main__":
    unittest.main()
