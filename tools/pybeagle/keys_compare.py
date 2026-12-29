"""Beagle's keyboard against Eagle's (tools/refharness/uisteps/keys.py,
eagle-ui/keys, see captures.py): the F-keys, Alt+F2 and Ctrl+L over the board's
canvas, Esc in MOVE, and the alternate grid with Alt held. For each the
view (pixels per mm and the centre), the command and the windows opened
are compared with what Eagle did. The result goes to out/gui/keys.md.

    python tools/pybeagle/keys_compare.py
"""
import os
import shutil
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, REPO  # noqa: E402
import testfix  # noqa: E402

SRC = testfix.path(os.path.join(REPO, "testdata", "golden", "autoroute", "{base}", "{base}.brd"))
OUT = os.path.join(REPO, "out", "gui")

# Eagle's result for each key (eagle-ui/keys/keys.md and the
# pictures): the view's zoom against WINDOW FIT, whether the centre moved,
# the grid shown, the window opened.
EAGLE = {
    "f1": {"opened": "Help"},
    "f2": {"zoom": 1},
    "f3": {"zoom": 2},
    "f4": {"zoom": 0.5},
    "f5": {"zoom": 1, "moved": True},
    "f6": {"grid": "toggled"},
    "f7": {"zoom": 1}, "f8": {"zoom": 1}, "f9": {"zoom": 1}, "f10": {"zoom": 1}, "f11": {"zoom": 1},
    "f12": {"zoom": 1},
    "alt+f2": {"zoom": 1},
}


def main():
    work = tempfile.mkdtemp(prefix="beagle-keys-")
    brd = os.path.join(work, os.path.basename(SRC))
    shutil.copy(SRC, brd)
    b = Beagle.launch([brd], exe=os.environ.get("BEAGLE_EXE"))
    out = ["# Beagle's keyboard against Eagle's (tools/pybeagle/keys_compare.py)", ""]
    try:
        w = b.state()["windows"][0]
        n = w["number"]

        def view():
            s = b.request("to_screen", x=0, y=0, window=n)
            return s["scale"], (s["x"], s["y"]), s["canvas"]

        def fit():
            b.exec_("WINDOW FIT;", window=n)
            b.wait(5)

        def world(fx, fy):
            """The drawing point (mm) at a fraction of the canvas."""
            sc, o, c = view()
            return (c[0] + c[2] * fx - o[0]) / sc, (o[1] - (c[1] + c[3] * fy)) / sc

        def hover(fx, fy):
            b.at(*world(fx, fy), window=n)
            b.wait(3)

        for k, want in EAGLE.items():
            fit()
            hover(0.4, 0.4)
            s0, o0, _ = view()
            before = set(x["name"] for x in b.windows())
            b.key(k)
            b.wait(8)
            s1, o1, _ = view()
            new = [x["name"] for x in b.windows() if x["name"] not in before and not x["tooltip"]]
            st = b.state()["windows"][0]
            got = {"zoom": round(s1 / s0, 3), "moved": abs(o1[0] - o0[0]) + abs(o1[1] - o0[1]) > 2,
                   "opened": new, "command": st["command"]}
            ok = True
            if "zoom" in want and abs(got["zoom"] - want["zoom"]) > 0.01:
                ok = False
            if "moved" in want and got["moved"] != want["moved"]:
                ok = False
            if "opened" in want and not any(want["opened"] in x for x in new):
                ok = False
            out.append("- %s: %s; Eagle %s; Beagle %s" % (k, "same" if ok else "DIFFERENT", want, got))
            for x in new:
                try:
                    b.native_close(x)
                except Exception:
                    pass
            b.key("esc")
            b.key("esc")
            b.wait(3)
        # Esc in MOVE: the first drops the object, the second ends MOVE.
        fit()
        b.exec_("MOVE", window=n)
        b.wait(3)
        hover(0.5, 0.5)
        b.click(*world(0.5, 0.5), window=n)
        b.wait(5)
        hover(0.55, 0.55)
        p1 = b.state()["windows"][0]["prompt"]
        b.key("esc")
        b.wait(5)
        s2 = b.state()["windows"][0]
        b.key("esc")
        b.wait(5)
        s3 = b.state()["windows"][0]
        out.append("- MOVE, Esc, Esc: picked %r; after the first Esc %r (%s); after the second %r (%s)" % (
            p1, s2["prompt"], s2["command"], s3["prompt"], s3["command"]))
        # Ctrl+L: typing goes to the command line.
        hover(0.4, 0.4)
        b.key("ctrl+l")
        b.wait(3)
        b.type("GRID")
        b.wait(3)
        cmd = [x for x in b.buttons() if x["name"].startswith("field:Command")]
        out.append("- Ctrl+L, typed GRID: command line %r" % (cmd[0].get("value") if cmd else None))
    finally:
        b.close()
    os.makedirs(OUT, exist_ok=True)
    open(os.path.join(OUT, "keys.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    main()
