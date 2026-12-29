"""Eagle's box of a text, as Properties shows it (refharness ui, the hidden
desktop): Properties opens with its frame's left at the right of the
object's box on the canvas and its middle level with the box's
(placement.py), so texts placed alone (vector font, ratio 8: "HH" and
"HHHH" at R0, R90, R180 and R270, 1.27 and 2.54 high),
each zoomed to 10 mm across with a two-corner WINDOW and opened with
INFO, give the box's right side and middle in each direction. Output
under eagle-ui/textbox/: per case the board window's dump (the
canvas) and the windows' frames (winfo); textbox.json lists the cases.

    python tools/refharness/uisteps/textbox.py [-visible] [scale|sizes|cells|chars]

With -visible Eagle runs on the visible desktop with real input (the
board window at 40,40, 1600 x 1000), output under textbox-visible/; it
takes over the mouse and keyboard.
"""
import json
import os
import shutil
import subprocess
import sys

VISIBLE = "-visible" in sys.argv[1:]
# "scale": HH at 1.27, 2.54 and 5.08 (ratio 8, and 2.54 at ratio 20) seen
# 20 mm across, for which of the box's margins follow the size, the
# stroke or the zoom.
SCALE = "scale" in sys.argv[1:]
# "sizes": HH at 0.635, 1.0, 1.778 and 3.81; "cells": HH at 2.54 with
# ratio 0 and 31, at 1.27 with ratio 20, and "iii" and "WWW" at 2.54
# (whether each letter takes the same cell).
SIZES = "sizes" in sys.argv[1:]
CELLS = "cells" in sys.argv[1:]
# "chars": each printable character doubled ("AA"), 2.54, R0 (the box's
# right: two of its cells), and "H H" for the space.
CHARS = "chars" in sys.argv[1:]
# "more": aligned texts (center, top-right, center-left, bottom-right),
# mirrored ones (MR0, MR90, MR180), the quote and characters past ASCII;
# "sch": texts in the schematic (layers 97 Info and 94 Symbols).
MORE = "more" in sys.argv[1:]
SCH = "sch" in sys.argv[1:]
SCALE = SCALE or SIZES or CELLS or CHARS or MORE or SCH
if VISIBLE:
    os.environ["REFHARNESS_VISIBLE"] = "1"
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, ("textbox-visible" if VISIBLE else "textbox")
                   + ("-sizes" if SIZES else "-cells" if CELLS else "-chars" if CHARS else "-more" if MORE else
                                    "-sch" if SCH else "-scale" if SCALE else ""))
CMD = "mouse click largest:Edit 0.5 0.5"


WIN = "Schematic" if SCH else "Board"


def typed(text):
    return ["wait " + WIN, "activate", CMD, "type " + text, "key enter", "sleep 1200"]


def scale_cases():
    out = []
    i = 0
    texts = [("HH", 1.27, 8), ("HH", 2.54, 8), ("HH", 5.08, 8), ("HH", 2.54, 20)]
    if SIZES:
        texts = [("HH", 0.635, 8), ("HH", 1.0, 8), ("HH", 1.778, 8), ("HH", 3.81, 8)]
    if CELLS:
        texts = [("HH", 2.54, 0), ("HH", 2.54, 31), ("HH", 1.27, 20), ("iii", 2.54, 8), ("WWW", 2.54, 8)]
    rots = (0, 90, 180, 270)
    if CHARS:
        texts = [(chr(c) * 2, 2.54, 8) for c in range(33, 127) if chr(c) != "'"] + [("H H", 2.54, 8)]
        rots = (0,)
    extra = []
    if MORE:
        texts, rots = [], ()
        for align in ("center", "top-right", "center-left", "bottom-right"):
            for rot in (0, 90):
                extra.append({"text": "HH", "size": 2.54, "ratio": 8, "rot": rot, "align": align})
        for rot in ("MR0", "MR90", "MR180"):
            extra.append({"text": "HH", "size": 2.54, "ratio": 8, "rot": rot})
        # The quote doubled inside the quoted text: two of them.
        for t in ("\x27" * 4, "\u00c4\u00c4", "\u00b5\u00b5", "\u00e9\u00e9", "HH\u00b0"):
            extra.append({"text": t, "size": 2.54, "ratio": 8, "rot": 0})
    if SCH:
        texts, rots = [], ()
        for layer in (97, 94):
            for rot in (0, 90, 180):
                extra.append({"text": "HH", "size": 2.54, "ratio": 8, "rot": rot, "layer": layer})
        extra.append({"text": "HHHH", "size": 1.778, "ratio": 8, "rot": 0, "layer": 97})
        extra.append({"text": "iii", "size": 2.54, "ratio": 8, "rot": 0, "layer": 97})
    for text, size, ratio in texts:
        for rot in rots:
            extra.append({"text": text, "size": size, "ratio": ratio, "rot": rot})
    for e in extra:
        x0, y0 = 300 + 30 * (i % 8), 100 + 30 * (i // 8)
        if SCH:
            x0, y0 = 20 + 15 * (i % 8), 20 + 15 * (i // 8)
        e.update({"name": "t%02d" % i, "x": x0, "y": y0, "pick": [x0, y0],
                  "view": [x0 - 10, y0 - 10, x0 + 10, y0 + 10]})
        out.append(e)
        i += 1
    y = 100 + 30 * ((i + 7) // 8)
    if SCH:
        y = 20 + 15 * ((i + 7) // 8)
        out.append({"name": "rect", "rect": [20, y, 22, y + 1], "x": 20, "y": y, "pick": [21, y],
                    "view": [11, y - 9.5, 31, y + 10.5]})
        return out
    out.append({"name": "rect", "rect": [300, y, 302, y + 1], "x": 300, "y": y, "pick": [301, y],
                "view": [291, y - 9.5, 311, y + 10.5]})
    return out


def cases():
    if SCALE:
        return scale_cases()
    out = []
    i = 0
    for size in (1.27, 2.54):
        for text in ("HH", "HHHH"):
            for rot in (0, 90, 180, 270):
                x0, y0 = 300 + 20 * (i % 8), 100 + 20 * (i // 8)
                # Picked at its origin (INFO finds no 2.54 text 1.3 mm up
                # its stem).
                out.append({"name": "t%02d" % i, "text": text, "size": size, "rot": rot, "x": x0, "y": y0,
                            "pick": [x0, y0], "view": [x0 - 5, y0 - 5, x0 + 5, y0 + 5]})
                i += 1
    # The reference: a rectangle, its box its corners (the frame's offset
    # from the box on this desktop).
    out.append({"name": "rect", "rect": [300, 140, 302, 141], "x": 300, "y": 140, "pick": [301, 140],
                "view": [296, 135.5, 306, 145.5]})
    return out


def steps(cs):
    s = ["wait " + WIN, "activate"]
    if VISIBLE:
        s += ["sleep 2000", "resize 40 40 1600 1000", "sleep 1000", "winfo window.txt"]
    s += typed("GRID MM; CHANGE FONT VECTOR; CHANGE RATIO 8; SET WIRE_BEND 2;")
    s += typed("CHANGE LAYER %d;" % (97 if SCH else 21))
    for c in cs:
        if "rect" in c:
            s += typed("RECT (%g %g) (%g %g);" % tuple(c["rect"]))
        else:
            if "layer" in c:
                s += typed("CHANGE LAYER %d;" % c["layer"])
            s += typed("CHANGE SIZE %g; CHANGE RATIO %d; CHANGE ALIGN %s;" % (c["size"], c.get("ratio", 8),
                                                                              c.get("align", "bottom-left")))
            rot = c["rot"] if isinstance(c["rot"], str) else "R%d" % c["rot"]
            s += typed("TEXT '%s' %s (%g %g);" % (c["text"], rot, c["x"], c["y"]))
        s += ["key esc", "sleep 300", "key esc", "sleep 300"]
    for c in cs:
        s += typed("WINDOW (%g %g) (%g %g);" % tuple(c["view"]))
        s += ["dump %s-board.txt" % c["name"], "mark"] + typed("INFO (%g %g);" % tuple(c["pick"]))
        s += ["trynew", "sleep 800", "winfo %s.txt" % c["name"], "dump %s-props.txt" % c["name"],
              "click Button:Cancel", "sleep 800"]
    return "\n".join(s) + "\n"


def main():
    if os.path.isdir(OUT):
        shutil.rmtree(OUT)
    os.makedirs(OUT)
    for win in ("brd", "sch"):
        shutil.copy(objects.ref(objects.WINDOWS[win][0]), OUT)
    base = objects.WINDOWS["sch" if SCH else "brd"][0]
    cs = cases()
    json.dump(cs, open(os.path.join(OUT, "textbox.json"), "w"), indent=1)
    sf = os.path.join(OUT, "steps.txt")
    open(sf, "w").write(steps(cs))
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", OUT, "-timeout", "3000s", "--",
                        os.path.join(OUT, base)], capture_output=True, text=True)
    open(os.path.join(OUT, "run.log"), "w").write(r.stdout + r.stderr)
    print("rc", r.returncode)


if __name__ == "__main__":
    main()
