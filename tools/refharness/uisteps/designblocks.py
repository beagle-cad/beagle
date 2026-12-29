"""What Eagle 9.6.1 shows for design blocks (refharness ui): WRITE DBL
without a name (the "Generate Design Block" dialog) in a board alone and
in a schematic with its board, PASTE DBL without a name (the design block
chooser), and the Control Panel's Design Blocks tree. Nothing is saved:
every dialog is closed unanswered. Output under
eagle-ui/designblocks/<case>/.

    python tools/refharness/uisteps/designblocks.py [case ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "designblocks")
CMDLINE = objects.CMDLINE
# A copy of the example block in the case's directory (edit-save writes it).
COPY = "led.dbl"
COPYPATH = os.path.join(OUT, "edit-save", COPY).replace(os.sep, "/")
# One of Eagle's own example design blocks, opened in Eagle only.
EXAMPLE = os.path.join(objects.REPO, "eagle-9.6.1", "examples", "design blocks", "examples",
                       "LED-Indicator-VCC.dbl").replace(os.sep, "/")


def typed(win, text):
    return ["wait " + win, "activate", CMDLINE, "type " + text, "key enter", "sleep 2500", "windows"]


def look(p):
    return ["sleep 1000", "dump %s.txt" % p, "snap %s.png" % p, "closenew %s-closed.txt" % p, "mark"]


def menu_item(win, n):
    """The File menu's n-th item (counted with Down from the first)."""
    return ["wait " + win, "activate", "click MenuItem:File Alt+F", "sleep 700"] + ["key down"] * n +         ["key enter", "sleep 2000", "windows"]


def look_open(p):
    """Picture what opened, leaving it open."""
    return ["sleep 1000", "dump %s.txt" % p, "snap %s.png" % p]


def dialog(title, p):
    """Picture a dialog by itself, then the window and what opened."""
    return ["wait " + title, "snap %s-dialog.png" % p, "dump %s-dialog.txt" % p]


# case: (files copied, the first opened; the window to wait for; steps).
# A schematic with its board beside it opens as Eagle's consistent pair.
CASES = {
    "write-brd": (["{base}.brd"], "Board", typed("Board", "WRITE DBL") + dialog("Generate Design Block", "w1") +
                  ["wait Board"] + look("w1")),
    "add-brd": (["{base}.brd"], "Board", ["wait Board", "activate", "click CheckBox:Add a Design Block", "sleep 3000",
                                              "windows"] + look("a1")),
    "add-sch": (["{base}.sch", "{base}.brd"], "Schematic",
                ["wait Schematic", "activate", "click CheckBox:Add a Design Block", "sleep 3000", "windows"] + look("a1")),
    "paste-brd": (["{base}.brd"], "Board", typed("Board", "PASTE DBL") + look("p1")),
    "write-file": (["{base}.brd"], "Board", typed("Board", "WRITE DBL;") + look("w1")),
    "add-pick": (["{base}.brd"], "Board",
                 ["wait Board", "activate", "click CheckBox:Add a Design Block", "sleep 3000", "wait Paste Design Block",
                  "mouse dclick TreeItem:examples 0.2 0.5", "sleep 1500", "dump x1.txt", "mouse click TreeItem:LED-Indicator-VCC 0.5 0.5", "sleep 2500",
                  "snap x2-dialog.png", "dump x2-dialog.txt", "click Button:OK Enter", "sleep 3000", "windows", "wait Board"] +
                 look("x3") + ["mouse move largest:Custom 0.5 0.5", "sleep 800"] + look("x4") +
                 ["mouse click largest:Custom 0.5 0.5", "sleep 2500", "windows"] + look("x5")),
    "selection-brd": (["{base}.brd"], "Board", menu_item("Board", 9) + look_open("s1") +
                      ["mouse down largest:Custom 0.25 0.2", "mouse drag largest:Custom 0.4 0.4",
                       "mouse drag largest:Custom 0.75 0.8", "mouse up largest:Custom 0.75 0.8", "sleep 1000"] + look_open("s2") +
                      ["mouse ctrl+rclick largest:Custom 0.45 0.45", "sleep 3000", "windows"] + dialog("Generate Design Block", "s3") +
                      ["wait Board"] + look("s3")),
    "selection-sch": (["{base}.sch", "{base}.brd"], "Schematic", menu_item("Schematic", 9) + look_open("s1") +
                      ["mouse down largest:Custom 0.25 0.2", "mouse drag largest:Custom 0.4 0.4",
                       "mouse drag largest:Custom 0.6 0.6", "mouse up largest:Custom 0.6 0.6", "sleep 1000"] + look_open("s2") +
                      ["mouse ctrl+rclick largest:Custom 0.45 0.45", "sleep 3000", "windows"] + look_open("s3") +
                      ["wait Board", "activate", "sleep 1000", "dump s4.txt", "snap s4.png",
                       "mouse ctrl+rclick largest:Custom 0.5 0.5", "sleep 3000", "windows"] +
                      dialog("Generate Design Block", "s5") + ["wait Board"] + look("s5")),
    "edit-preview": (["{base}.brd"], "Board", typed("Board", "EDIT '" + EXAMPLE + "'") + look("e1")),
    "edit-load": (["{base}.brd"], "Board", typed("Board", "EDIT '" + EXAMPLE + "';") + ["sleep 4000", "windows"] +
                  look_open("e1") + ["wait Schematic", "activate", "sleep 1000", "dump e2.txt", "snap e2.png",
                                     "mouse click MenuItem:Edit 0.5 0.5", "sleep 1000", "menudump e2-edit.txt", "key esc",
                                     "sleep 500", "mouse click MenuItem:File 0.5 0.5", "sleep 1000", "menudump e2-file.txt",
                                     "key esc", "sleep 500", "wait Design Block Board", "activate",
                                     "mouse click MenuItem:Edit 0.5 0.5", "sleep 1000", "menudump e3-edit.txt", "key esc"]),
    "edit-save": (["{base}.brd"], "Board", typed("Board", "EDIT '" + COPYPATH + "';") + ["sleep 4000", "windows", "mark"] +
                  typed("Design Block Schematic", "GRID MM;") + typed("Design Block Schematic", "WRITE;") + ["sleep 2000"] +
                  look("w1")),
    "write-sch": (["{base}.sch", "{base}.brd"], "Schematic", typed("Schematic", "WRITE DBL") +
                  dialog("Generate Design Block", "w1") + ["wait Schematic"] + look("w1")),
    "paste-sch": (["{base}.sch", "{base}.brd"], "Schematic", typed("Schematic", "PASTE DBL") + look("p1")),
}


def capture(case):
    files, win, body = CASES[case]
    files = [objects.ref(f) for f in files]
    d = os.path.join(OUT, case)
    os.makedirs(d, exist_ok=True)
    for n in os.listdir(d):
        os.remove(os.path.join(d, n))
    for f in files:
        shutil.copy(f, d)
    if case == "edit-save":
        shutil.copy(EXAMPLE, os.path.join(d, COPY))
        shutil.copy(EXAMPLE, os.path.join(d, COPY + ".orig"))
    steps = ["wait " + win, "mark", "activate"] + look("start") + body
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "200s", "--", os.path.join(d, os.path.basename(files[0]))], capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    for c in sys.argv[1:] or list(CASES):
        capture(c)
        d = os.path.join(OUT, c)
        for l in open(os.path.join(d, "run.log")):
            if "windows:" in l or "error" in l or "closed:" in l:
                print("  ", l.strip()[:300])
