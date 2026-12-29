"""Eagle 9.6.1's Control Panel: View > Extended mode, Search in tree and
Sort, and File > New / Open > CAM Job without a board (refharness ui,
Eagle started with no drawing). Each case runs with settings of its own
(BEAGLE_EAGLE_SETTINGS_DIR): the libraries and CAM jobs folders point at
fixtures of Beagle's (two libraries, a CAM job), Extended and Sort as the
case needs. Output under eagle-ui/controlpanel/<case>/, with the
eaglerc Eagle left behind (eaglerc.after).

    python tools/refharness/uisteps/controlpanel.py [case ...]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import testfix  # noqa: E402
from eaglesettings import pristine  # noqa: E402

OUT = os.path.join(objects.UI, "controlpanel")
FIX = os.path.join(OUT, "_fixtures")
# The fixtures' CAM jobs (beagle-job.cam, another.cam).
JOBS = [objects.ref(p) for p in objects.pick(
    "controlpanel jobs", ("testdata/camjobs/beagle-2layer.cam", "testdata/camjobs/beagle-4layer.cam"))]


def look(p):
    return ["sleep 900", "windows", "dump %s.txt" % p, "snap %s.png" % p]


def menu(top, downs, p, right=None):
    """A menu bar item, Down so many times, Right into its submenu and Down
    there (right: a count), Enter."""
    s = ["click MenuItem:" + top, "sleep 700"] + ["key down"] * downs
    if right is not None:
        s += ["key right", "sleep 500"] + ["key down"] * right
    return s + ["menudump %s-menu.txt" % p, "popupsnap %s-menu" % p, "key enter", "sleep 2000"] + look(p)


def expand(*items):
    s = []
    for it in items:
        s += ["mouse click TreeItem:%s -0.07 0.5" % it, "sleep 900"]
    return s


LIBS = expand("Libraries", "libraries", "beagle-test.lbr")
CAMS = expand("CAM Jobs", "cam")
PROJ = expand("Projects", "projects", "mixed", "sub")


def extended():
    s = PROJ + LIBS + look("a1")
    s += ["mouse click TreeItem:beagle-test.lbr 0.5 0.5", "sleep 1200"] + look("a2")
    s += menu("View Alt+V", 1, "b1") + PROJ + LIBS + look("b2")
    s += ["mouse click TreeItem:beagle-test.lbr 0.5 0.5", "sleep 1200"] + look("b3")
    s += menu("View Alt+V", 1, "c1") + PROJ + look("c2")
    return s


def sort():
    s = PROJ + CAMS + look("a1")
    for i, k in enumerate((0, 1, 0)):
        p = "bcd"[i]
        s += ["click MenuItem:View Alt+V", "sleep 700", "key down", "key down", "key down", "key down", "key right",
              "sleep 700", "menudump %s1-menu.txt" % p] + ["key down"] * k + ["key enter", "sleep 2000"]
        s += look(p + "1")
    return s


def ext_once():
    s = menu("View Alt+V", 1, "a1") + PROJ + look("a2")
    s += ["mouse dclick TreeItem:aaa.txt 0.5 0.5", "sleep 2500", "windows"] + look("a3")
    return s + ["close", "sleep 4000"]


def search():
    s = ["mouse click TreeItem:Libraries 0.5 0.5", "sleep 600"]
    s += menu("View Alt+V", 3, "a1")
    s += query("r", "e1") + query("r08*", "e2") + query("nand", "e3") + query("dual", "e4") + query("Footprints", "e5")
    s += query("R0805", "e6") + query("beagle-test.lbr", "e7") + query("beagle-test", "e8") + query("parity", "e9")
    s += query("Test dual", "e10") + query("*", "e11")
    s += ["mouse click Edit: 0.5 0.5", "key esc", "sleep 1200"] + look("g1")
    s += ["mouse click Tree: 0.5 0.06", "key home", "sleep 500", "mouse click TreeItem:Libraries -0.07 0.5", "sleep 700"]
    for item in ("CAM Jobs", "Projects", "Libraries"):
        s += ["mouse rclick TreeItem:%s 0.5 0.5" % item, "sleep 900", "menudump c-%s-menu.txt" % item.replace(" ", ""),
              "key esc", "sleep 500"]
    s += ["mouse rclick TreeItem:Libraries 0.5 0.5", "sleep 900", "key up", "key enter", "sleep 1500"] + look("h1")
    return s


def query(text, p, wait=8000):
    """A new search from the top of the tree: the first item picked, the
    field set, > Next."""
    return ["mouse click Tree: 0.5 0.06", "key home", "sleep 500", "mouse click TreeItem:Libraries 0.5 0.5", "sleep 500",
            "set Edit: = " + text, "click Button:> Next Alt+N", "sleep %d" % wait] + look(p)


def cam_new():
    s = ["mark"] + menu("File Alt+F", 1, "a1", right=5) + ["waitnew"] + look("a2")
    s += ["menudump a2-menus.txt", "close", "wait Control Panel", "mark"]
    s += menu("File Alt+F", 1, "b1", right=5) + ["waitnew"] + look("b2")
    s += ["click Button:Process Job", "sleep 2500"] + ["windows"] + look("b3")
    s += ["mark", "closenew b3-closed.txt"]
    return s


def cam_open():
    job = os.path.join(FIX, "cam", "beagle-job.cam")
    s = ["mark"] + menu("File Alt+F", 2, "a1", right=5)
    s += ["waitnew"] + look("a2") + ["set Edit:File name: = " + job, "sleep 400", "dump a2b.txt", "invoke id=1", "sleep 3000"]
    s += ["wait CAM"] + look("a3")
    s += ["wait Control Panel", "mark"] + expand("CAM Jobs", "cam") + look("b1")
    s += ["mouse dclick TreeItem:beagle-job.cam 0.5 0.5", "sleep 3000", "windows", "trynew"] + look("b2")
    s += ["wait Control Panel", "mouse rclick TreeItem:beagle-job.cam 0.5 0.5", "sleep 900", "menudump b3-menu.txt", "key esc"]
    return s


def search2():
    """Closing the search bar, Search in folder."""
    s = ["mouse click TreeItem:Libraries 0.5 0.5", "sleep 600"] + menu("View Alt+V", 3, "a1")
    s += menu("View Alt+V", 3, "a2")
    s += ["mouse click Tree: 0.5 0.06", "key home", "sleep 500"] + expand("Projects")
    s += ["mouse rclick TreeItem:projects 0.5 0.5", "sleep 900", "menudump b0-menu.txt", "key up", "key enter", "sleep 1500"] + look("b1")
    s += ["set Edit: = *.txt", "click Button:> Next Alt+N", "sleep 6000"] + look("b2")
    s += ["click Button:> Next Alt+N", "sleep 6000"] + look("b3")
    s += ["click Button:> Next Alt+N", "sleep 15000"] + look("b4")
    s += ["mouse rclick TreeItem:mixed 0.5 0.5", "sleep 900", "menudump b5-menu.txt", "key esc"]
    s += ["mouse rclick TreeItem:aaa.txt 0.5 0.5", "sleep 900", "menudump b6-menu.txt", "key esc"]
    s += ["mouse rclick TreeItem:alpha.brd 0.5 0.5", "sleep 900", "menudump b7-menu.txt", "key esc"]
    s += ["mouse click Button:> Next Alt+N -2.5 0.5", "sleep 1200"] + look("c1")
    s += ["mouse click Text:Search -0.3 0.5", "sleep 1200"] + look("c2")
    return s


def rmenu(row, p, downs=None):
    """A row's context menu dumped; with downs, that many Downs and Enter
    (Down skips separators and disabled items), then the window it opened
    dumped and closed (closing answers Cancel)."""
    s = ["mark", "mouse rclick TreeItem:%s 0.5 0.5" % row, "sleep 900", "menudump %s-menu.txt" % p]
    if downs is None:
        return s + ["key esc", "sleep 500"]
    s += ["key down"] * downs + ["key enter", "sleep 2000", "trynew"] + look(p) + \
        ["closenew %s-closed.txt" % p, "wait Control Panel", "sleep 800"]
    return s + look(p + "-after")


def menus():
    s = LIBS + expand("Footprints")
    for row, p in (("Libraries", "m-libraries"), ("libraries", "m-libdir"), ("beagle-test.lbr", "m-lbr"),
                   ("7400", "m-devset"), ("Footprints", "m-footprints"), ("R0805", "m-package")):
        s += rmenu(row, p)
    s += ["mouse click TreeItem:Libraries -0.07 0.5", "sleep 800"] + CAMS
    s += rmenu("cam", "m-camdir") + rmenu("beagle-job.cam", "m-camfile") + rmenu("CAM Jobs", "m-cam")
    s += ["mouse click TreeItem:CAM Jobs -0.07 0.5", "sleep 800"] + PROJ
    for row, p in (("Projects", "m-projsec"), ("sub", "m-subdir"), ("aaa.txt", "m-txt"), ("mid.lbr", "m-projlbr"),
                   ("gamma.ulp", "m-ulp"), ("omega.scr", "m-scr")):
        s += rmenu(row, p)
    s += rmenu("projects", "d-newfolder", 1) + rmenu("projects", "d-editdesc", 3)
    s += rmenu("mixed", "d-rename", 2) + rmenu("mixed", "d-copy", 3) + rmenu("mixed", "d-delete", 4)
    s += rmenu("mixed", "d-projdesc", 5)
    s += rmenu("alpha.brd", "d-frename", 3) + rmenu("alpha.brd", "d-fdelete", 4) + rmenu("alpha.brd", "d-fcopy", 5)
    s += rmenu("alpha.brd", "d-fprint", 6) + rmenu("aaa.txt", "d-tprint", 6)
    s += rmenu("projects", "d-newproject", 2)
    return s


def action(row, downs):
    """One context menu action alone: what it opened (a window or an edit
    in the tree), then "renamed" typed and Enter, then the tree."""
    def steps():
        s = PROJ + ["mark", "mouse rclick TreeItem:%s 0.5 0.5" % row, "sleep 900"]
        s += ["key down"] * downs + ["key enter", "sleep 2000", "windows", "dump a1.txt", "snap a1.png", "trynew"]
        s += look("a2") + ["wait Control Panel", "mark", "type renamed", "key enter", "sleep 2000", "trynew"]
        s += look("a3") + ["key esc", "sleep 1000", "wait Control Panel"] + look("a4")
        return s
    return steps


def projnew():
    """New Project (the project opened), then its menu's New submenu."""
    s = PROJ + ["mouse rclick TreeItem:projects 0.5 0.5", "sleep 900", "key down", "key down", "key enter", "sleep 2000",
                "key enter", "sleep 1500"] + look("a1")
    s += ["mouse rclick TreeItem:New_Project 0.5 0.5", "sleep 900", "menudump a2-menu.txt", "key down", "key down",
          "key right", "sleep 900", "menudump a3-menu.txt", "key esc", "key esc", "sleep 500"]
    s += ["mouse rclick TreeItem:Empty Project 0.5 0.5", "sleep 900", "menudump a4-menu.txt", "key esc"]
    s += ["mouse rclick TreeItem:mixed 0.5 0.5", "sleep 900", "key down", "key down", "key right", "sleep 900",
          "menudump a5-menu.txt", "key esc", "key esc"]
    return s


# case: (Extended, Sort, steps)
CASES = {
    "menus": ("1", "0", menus), "a-projnew": ("1", "0", projnew),
    "a-newfolder": ("1", "0", action("projects", 1)), "a-newproject": ("1", "0", action("projects", 2)),
    "a-rename": ("1", "0", action("mixed", 2)), "a-copy": ("1", "0", action("mixed", 3)),
    "a-delete": ("1", "0", action("mixed", 4)), "a-projdesc": ("1", "0", action("mixed", 5)),
    "a-frename": ("1", "0", action("alpha.brd", 3)), "a-fdelete": ("1", "0", action("alpha.brd", 4)),
    "a-fcopy": ("1", "0", action("alpha.brd", 5)), "a-fprint": ("1", "0", action("alpha.brd", 6)),
    "ext-on": ("1", "0", extended), "ext-off": ("0", "0", extended),
    "sort-off": ("1", "0", sort), "sort-on": ("1", "1", sort),
    "ext-once-on": ("1", "0", ext_once), "ext-once-off": ("0", "0", ext_once),
    "search": ("1", "0", search), "search2": ("1", "0", search2),
    "cam-new": ("1", "0", cam_new), "cam-open": ("1", "0", cam_open),
}


def fixtures():
    if os.path.isdir(FIX):
        shutil.rmtree(FIX)
    os.makedirs(os.path.join(FIX, "libraries"))
    os.makedirs(os.path.join(FIX, "cam"))
    for l in ("beagle-test.lbr", testfix.name("{lib}.lbr"), "empty.lbr"):
        shutil.copy(objects.ref(l), os.path.join(FIX, "libraries", l))
    for job, name in zip(JOBS, ("beagle-job.cam", "another.cam")):
        shutil.copy(job, os.path.join(FIX, "cam", name))
    # A project folder of mixed files (names chosen so that name and type
    # orders differ), a subfolder in it.
    pj = os.path.join(FIX, "projects", "mixed")
    os.makedirs(os.path.join(pj, "sub"))
    shutil.copy(objects.SMALL_SCH, os.path.join(pj, "zeta.sch"))
    shutil.copy(os.path.join(objects.BASE, "bgastudy-5.brd"), os.path.join(pj, "alpha.brd"))
    shutil.copy(os.path.join(objects.BASE, "empty.lbr"), os.path.join(pj, "mid.lbr"))
    shutil.copy(os.path.join(FIX, "cam", "another.cam"), os.path.join(pj, "beta.cam"))
    for name, text in [("aaa.txt", "notes\n"), ("omega.scr", "GRID MM;\n"), ("gamma.ulp", "#usage \"A test ULP\"\n"),
                       ("delta.png", ""), ("readme.md", "# readme\n"), ("kappa.dru", ""), ("sub/inner.txt", "x\n"),
                       ("eagle.epf", "")]:
        open(os.path.join(pj, name), "w", newline="").write(text)


def settings(d, ext, srt):
    rc = open(pristine(), encoding="latin-1").read()
    put = {"ControlPanel.View.Extended": ext, "ControlPanel.View.Sort": srt,
           "Directories.Lbr": os.path.join(FIX, "libraries").replace("\\", "/"),
           "Directories.Cam": os.path.join(FIX, "cam").replace("\\", "/"),
           "Directories.Epf": os.path.join(FIX, "projects").replace("\\", "/")}
    for k, v in put.items():
        line = '%s = "%s"' % (k, v)
        rc, n = re.subn(r"^%s = .*$" % re.escape(k), lambda m: line, rc, flags=re.M)
        if not n:
            rc += line + "\n"
    sd = os.path.join(d, "_settings")
    os.makedirs(sd)
    for name in ("eaglerc", "eaglerc.pristine"):
        open(os.path.join(sd, name), "w", encoding="latin-1", newline="").write(rc)
    return sd


def capture(case):
    ext, srt, fn = CASES[case]
    d = os.path.join(OUT, case)
    # Emptied, not removed (an open window may hold the folder).
    os.makedirs(d, exist_ok=True)
    for f in os.listdir(d):
        f = os.path.join(d, f)
        shutil.rmtree(f) if os.path.isdir(f) else os.remove(f)
    sd = settings(d, ext, srt)
    steps = ["wait Control Panel", "sleep 6000", "mark", "activate"] + look("start") + fn()
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    env = dict(os.environ, BEAGLE_EAGLE_SETTINGS_DIR=sd)
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--"],
                       capture_output=True, text=True, env=env)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    shutil.copy(os.path.join(sd, "eaglerc"), os.path.join(d, "eaglerc.after"))
    shutil.rmtree(sd, ignore_errors=True)
    errs = [l.strip()[:200] for l in (r.stdout + r.stderr).splitlines() if "error" in l.lower()]
    return case, r.returncode, errs


if __name__ == "__main__":
    for case in sys.argv[1:] or list(CASES):
        fixtures()  # afresh: the actions change them
        c, rc, errs = capture(case)
        print(c, "rc", rc, *errs[:3], flush=True)
