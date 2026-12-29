"""Where Beagle opens its dialogs, against Eagle's measured on the
visible desktop (tools/refharness/uisteps/placement.py, the frames under
eagle-ui/visible/placement, see captures.py): the board window put where
Eagle's was, the same dialogs opened, their frames compared. Real windows
on the visible desktop (the cursor is not touched).

    python tools/pybeagle/placement_compare.py
"""
import ctypes
import os
import re
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, REPO  # noqa: E402

# (The step scripts at the end of the path: they have a menus.py too.)
sys.path.append(os.path.join(REPO, "tools", "refharness", "uisteps"))
import objects  # noqa: E402

BRD = objects.SOURCES["brd"]
PART, AT = objects.CAP  # the small part placement.py uses: its name, its origin
LARGE, LARGEAT = objects.LARGE
user32 = ctypes.windll.user32


def eagle_rect(case, name):
    line = open(objects.find("visible", "placement", case, name + ".txt"), encoding="utf-8").readline()
    m = re.search(r"rect=(-?\d+),(-?\d+) (\d+)x(\d+)", line)
    return tuple(map(int, m.groups()))


class RECT(ctypes.Structure):
    _fields_ = [("l", ctypes.c_long), ("t", ctypes.c_long), ("r", ctypes.c_long), ("b", ctypes.c_long)]


def rect(hwnd):
    r = RECT()
    user32.GetWindowRect(hwnd, ctypes.byref(r))
    return r.l, r.t, r.r - r.l, r.b - r.t


def find(b, prefix):
    for w in b.zorder():
        if w["title"].startswith(prefix):
            return w["hwnd"]
    return None


def opened(b, title, timeout=10):
    end = time.time() + timeout
    while time.time() < end:
        h = find(b, title)
        if h:
            b.wait(6)
            return h
        b.wait(2)
    return None


def view(b, c, dx=0, dy=0, w=40):
    x, y, h = c[0] + dx, c[1] + dy, w * 770 / 1498
    b.exec_("WINDOW (%g %g) (%g %g);" % (x - w / 2, y - h / 2, x + w / 2, y + h / 2), window=W)
    b.wait(4)


rows = []
W = 0  # the board's window number


def compare(label, case, name, hwnd):
    e = eagle_rect(case, name)
    g = rect(hwnd)
    rows.append((label, e, g))
    print("%-22s eagle %-22s beagle %-22s  dx %+d dy %+d" % (label, e, g, g[0] - e[0], g[1] - e[1]), flush=True)


def main():
    b = Beagle.launch([BRD], hidden=False, single=False, invisible=False)
    try:
        b.wait(30)
        board = find(b, "1 Board")
        global W
        W = b.window("board")["number"]
        out = []
        for case, (x, y, w, h) in [("board-a", (40, 40, 1600, 1000)), ("board-b", (1900, 500, 1200, 800))]:
            user32.MoveWindow(board, x, y, w, h, True)
            b.wait(20)
            for name, cmd, title in [("display", "DISPLAY", "Visible Layers"), ("grid", "GRID", "Grid"),
                                     ("add", "ADD", "ADD"), ("drc", "DRC", "DRC"),
                                     ("auto", "AUTO", "Autorouter"), ("class", "CLASS", "Net classes"),
                                     ("set", "SET", "Settings"), ("text", "TEXT", "Text")]:
                (b.enter(cmd, window=W) if cmd in ("GRID", "AUTO") else b.exec_(cmd + ";", window=W))
                hw = opened(b, title)
                if not hw:
                    print(case, name, "did not open", flush=True)
                else:
                    compare(case + " " + name, case, name, hw)
                b.key("esc")
                b.wait(6)
                b.key("esc")
                b.wait(4)
        # DRC's Check: the DRC Errors window (Eagle's left of the board
        # window), at 1900 500; then where it was, the board moved.
        for i, (x, y, w, h) in enumerate([(1900, 500, 1200, 800), (40, 40, 1600, 1000)]):
            user32.MoveWindow(board, x, y, w, h, True)
            b.wait(20)
            b.exec_("DRC;", window=W)
            if opened(b, "DRC"):
                b.native_click("dlg:Check")
                hw = opened(b, "DRC Errors", 30)
                if hw:
                    compare("drc errors %d" % i, "drcerr", "errors%d" % i, hw)
                    b.native_close("DRC Errors")
                    b.wait(6)
                else:
                    print("DRC Errors did not open")
        b.exec_("GRID MM 1.27;", window=W)
        for name, dx, dy in [("mid", 0, 0), ("left", 12, 0), ("right", -12, 0), ("top", 0, -7), ("bottom", 0, 7),
                             ("off", 40, 0), ("offtop", 0, -25)]:
            view(b, AT, dx, dy)
            b.exec_("INFO %s;" % PART, window=W)
            hw = opened(b, "Properties")
            if hw:
                compare("info " + name, "near", "info-" + name, hw)
            b.key("esc")
            b.wait(6)
            b.key("esc")
            b.wait(4)
        view(b, AT, w=10)
        b.exec_("INFO %s;" % PART, window=W)
        hw = opened(b, "Properties")
        if hw:
            compare("info zoom", "near", "info-zoom", hw)
        b.key("esc")
        b.wait(6)
        view(b, LARGEAT)
        b.exec_("INFO %s;" % LARGE, window=W)
        hw = opened(b, "Properties")
        if hw:
            compare("info large", "near", "info-u3", hw)
        b.key("esc")
        b.wait(6)
        b.key("esc")
        view(b, AT)
        b.exec_("NAME", window=W)
        b.click(*AT, window=W)
        b.wait(4)
        for _ in range(6):
            p = b.state().get("prompt", "")
            if not p.startswith("Select '"):
                break
            b.click(*AT, window=W, button="l" if p.startswith(("Select 'Element: " + PART, "Select '" + PART)) else "r")
            b.wait(4)
        hw = opened(b, "Name")
        if hw:
            compare("name click", "near", "click-name", hw)
        else:
            print("Name did not open:", b.state().get("prompt"))
    finally:
        b.close()
    bad = [r for r in rows if abs(r[1][0] - r[2][0]) > 6 or abs(r[1][1] - r[2][1]) > 6]
    print("%d of %d within 6 pixels" % (len(rows) - len(bad), len(rows)))


if __name__ == "__main__":
    main()
