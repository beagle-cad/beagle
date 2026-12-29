"""Eagle's Routing Variants list (refharness ui): the pair's board at Low effort
without TopRouter. A right click on a row with the dialog narrow and wide
(">>"), before Start and after the variants finished, the menus dumped;
the board window snapped while routing (how live tracks and vias look).
Output under eagle-ui/variantmenu/.

    python tools/refharness/uisteps/variantmenu.py
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import eaglesettings  # noqa: E402
import objects  # noqa: E402
import variants  # noqa: E402

OUT = os.path.join(objects.UI, "variantmenu")
BOARD = objects.SOURCES["brd"]


def probe(row, name):
    """Right click a row and dump the menu it opens."""
    return ["mouse rclick ListItem:%s 0.3 0.5" % row, "sleep 800", "menudump %s-menu.txt" % name,
            "snap %s-menu.png" % name, "mouse click ListItem:%s 0.9 0.5" % row, "sleep 500"]


def steps():
    s = ["wait  - ", "activate", "click Edit:", "type SET CONFIRM YES; RIPUP; SET CONFIRM OFF;", "key enter",
         "sleep 2000", "mark", "click Edit:", "type AUTO", "key enter", "wait Autorouter Main Setup", "activate",
         "toggle CheckBox:Variant with TopRouter", "click ComboBox: Down", "sleep 800", "key up", "key enter",
         "sleep 500", "click Button:Continue...", "wait Routing Variants", "activate", "dump before.txt",
         "snap before.png"]
    s += probe("1", "w-narrow")
    s += ["click Button:>>", "sleep 1000"] + probe("1", "w-wide") + ["click Button:<<", "sleep 800"]
    s += ["click Button:Start", "sleep 1200", "wait Board -", "snap routing1.png", "sleep 800", "snap routing2.png",
          "wait Routing Variants", "activate", "waitdone 120", "dump done.txt", "snap done.png"]
    s += probe("1", "c-narrow")
    s += ["click Button:>>", "sleep 1000"] + probe("1", "c-wide")
    return "\n".join(s) + "\n"


def main():
    if os.path.isdir(OUT):
        shutil.rmtree(OUT)
    os.makedirs(OUT)
    f = os.path.join(OUT, os.path.basename(BOARD))
    shutil.copy(BOARD, f)
    variants.normalize(f)
    sf = os.path.join(OUT, "steps.txt")
    open(sf, "w").write(steps())
    eaglesettings.reset()
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", OUT,
                        "-timeout", "400s", "--", f], capture_output=True, text=True)
    open(os.path.join(OUT, "run.log"), "w").write(r.stdout + r.stderr)
    for j in os.listdir(OUT):
        if j.endswith(".job"):
            os.remove(os.path.join(OUT, j))
    print("rc", r.returncode)


if __name__ == "__main__":
    main()
