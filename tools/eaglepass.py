"""Run Eagle's autorouter on a board with chosen settings and passes, on
the hidden desktop (tools/refharness), and keep its result and statistics:
one variant (Efforts 0, Auto grid off, TopRouter off) on a given grid with
given outer-layer directions, and only the passes asked for active. With
"Busses" alone the board shows exactly what the Busses pass lays.

    python tools/eaglepass.py board.brd outdir [-grid 12.5mil] [-dirs "|-"]
        [-passes Busses,Route,Optimize1,...] [-set pass.param=value,...]
        [-ctl file.ctl]

The board's signals are ripped up first (RIPUP;).
"""
import argparse
import os
import re
import shutil
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import eaglefiles  # noqa: E402

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
ALL = ["Busses", "Route", "Optimize1", "Optimize2", "Optimize3", "Optimize4"]


def configure(path, grid, dirs, passes, sets, vdirs=""):
    text = open(path, encoding="utf-8").read()
    root = ET.fromstring(text.encode("utf-8"))
    ar = root.find("./drawing/board/autorouter")
    if ar is None:
        raise SystemExit("the board has no <autorouter> block")
    byname = dict((p.get("name"), p) for p in ar.findall("pass"))

    def param(pass_, name, value):
        p = byname[pass_]
        for x in p.findall("param"):
            if x.get("name") == name:
                x.set("value", value)
                return
        ET.SubElement(p, "param", name=name, value=value)

    param("Default", "Efforts", "0")
    param("Default", "AutoGrid", "0")
    param("Default", "TopRouterVariant", "0")
    param("Default", "RoutingGrid", grid)
    if dirs:
        param("Default", "PrefDir.1", dirs[0])
        param("Default", "PrefDir.16", dirs[1])
    if vdirs:
        # As Eagle's variants: the directions go to the outer layers set to
        # Auto, in order (the first Auto layer takes the first one).
        cur = dict((x.get("name"), x.get("value")) for x in byname["Default"].findall("param"))
        k = 0
        for layer in ("1", "16"):
            if cur.get("PrefDir." + layer, "a").lower() == "a" and k < len(vdirs):
                param("Default", "PrefDir." + layer, vdirs[k])
                k += 1
    for k, v in sets:
        pass_, name = k.split(".", 1)
        param(pass_, name, v)
    if passes is None:
        # -keep: the board's own passes, as its variants run them.
        head = text[:text.index("<eagle")]
        open(path, "w", encoding="utf-8").write(head + ET.tostring(root, encoding="unicode"))
        return
    for name, p in byname.items():
        if name in ALL:
            p.set("active", "yes" if name in passes else "no")
    # Passes missing from a board's block don't run in Eagle (arduino and
    # demo2 have no Optimize passes; their variants end "completed Route"):
    # add the ones asked for (with Eagle's defaults) and the rest inactive.
    for name in ALL:
        if name not in byname and name not in passes:
            prev = "Default" if name in ("Busses", "Route", "Optimize1") else ALL[ALL.index(name) - 1]
            ET.SubElement(ar, "pass", name=name, refer=prev, active="no")
    head = text[:text.index("<eagle")]
    open(path, "w", encoding="utf-8").write(head + ET.tostring(root, encoding="unicode"))


def read_ctl(path):
    """An autorouter control file's settings as (pass.param, value) pairs."""
    out, sect = [], None
    for line in open(path, encoding="utf-8", errors="replace"):
        line = line.split(";", 1)[0].strip()
        if not line:
            continue
        if line.startswith("[") and line.endswith("]"):
            sect = line[1:-1]
        elif "=" in line and sect:
            k, v = (x.strip() for x in line.split("=", 1))
            if k != "Active":
                out.append(["%s.%s" % (sect, k), v])
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("board")
    ap.add_argument("out")
    ap.add_argument("-grid", default="12.5mil")
    ap.add_argument("-dirs", default="|-")
    ap.add_argument("-passes", default=",".join(ALL))
    ap.add_argument("-set", default="")
    ap.add_argument("-ctl", default="", help="an autorouter control file whose settings the variant takes (before -set)")
    ap.add_argument("-vdirs", default="", help="variant directions for the outer Auto layers, in order")
    ap.add_argument("-rc", default="",
                    help="settings file to run Eagle with, made a fresh copy of eaglerc.pristine (default: tools/eaglefiles.py's)")
    ap.add_argument("-timeout", default="900", help="seconds Eagle may take")
    ap.add_argument("-keep", action="store_true", help="keep the board's own passes (ignore -passes)")
    ap.add_argument("-repeat", type=int, default=1, help="route this many times in one Eagle session (RIPUP; AUTO; each), keeping the last")
    a = ap.parse_args()
    a.rc = os.path.abspath(a.rc or eaglefiles.rc())  # Eagle runs in another directory
    os.makedirs(a.out, exist_ok=True)
    name = os.path.splitext(os.path.basename(a.board))[0].replace(".b#1", "")
    f = os.path.join(os.path.abspath(a.out), name + ".brd")
    shutil.copy(a.board, f)
    for j in os.listdir(a.out):
        if j.endswith(".job") or j.endswith(".pro"):
            os.remove(os.path.join(a.out, j))
    sets = (read_ctl(a.ctl) if a.ctl else []) + [kv.split("=", 1) for kv in a.set.split(",") if "=" in kv]
    configure(f, a.grid, a.dirs, None if a.keep else a.passes.split(","), sets, a.vdirs)
    pro = os.path.join(a.out, name + ".pro")
    configured = open(f, "rb").read()
    # -repeat: each run but the last also written as <name>-rK.brd (WRITE
    # with a name; the drawing keeps its own name).
    route = "".join("RIPUP; AUTO; WRITE '%s'; " % os.path.join(os.path.abspath(a.out), "%s-r%d.brd" % (name, k)).replace("\\", "/")
                    for k in range(1, a.repeat)) + "RIPUP; AUTO; "
    # QUIT given on the command line right after WRITE now and then makes
    # Eagle show an "Error" window (some boards, most runs): the harness types
    # QUIT into the command line instead, which Eagle takes once the job
    # is done; the last step waits for a window that never comes, until
    # Eagle exits. The plain run (QUIT in -C) is the fallback.
    eaglefiles.fresh(a.rc)
    steps = os.path.join(os.path.abspath(a.out), "steps.txt")
    open(steps, "w").write("wait  - \nactivate\nclick Edit:\ntype QUIT;\nkey enter\nwait NO-SUCH-WINDOW\n")
    # With -repeat the typed QUIT cuts the commands short (Eagle takes it
    # between them): QUIT goes in -C.
    if a.repeat == 1:
        r = subprocess.run([os.path.join(REPO, "bin", "refharness.exe"), "ui", "-steps", steps, "-out", os.path.abspath(a.out),
                            "-timeout", a.timeout + "s", "--", "-U", a.rc, "-C", "SET CONFIRM YES; " + route + "WRITE;", f],
                           capture_output=True, text=True)
    # Now and then the typed QUIT ends Eagle after the statistics but before
    # WRITE (the board keeps its own tracks): a board left as configured
    # counts as no result.
    # Eagle may still be writing the board (name.~~~ until done).
    for _ in range(100):
        if os.path.exists(f):
            break
        time.sleep(0.1)
    if os.path.exists(pro) and (not os.path.exists(f) or open(f, "rb").read() == configured):
        os.remove(pro)
    if not os.path.exists(pro):
        eaglefiles.fresh(a.rc)
        r = subprocess.run([os.path.join(REPO, "bin", "refharness.exe"), "eagle", "-timeout", a.timeout + "s", "--",
                            "-U", a.rc, "-C", "SET CONFIRM YES; " + route + "WRITE; QUIT;", f], capture_output=True, text=True)
    if os.path.exists(pro) and open(f, "rb").read() == configured:
        print("Eagle did not save the board")
        os.remove(pro)
    if os.path.exists(pro):
        eaglefiles.scrub(pro)
        body = open(pro, encoding="utf-8", errors="replace").read()
        print(re.sub(r"(?s).*?(Signals)", r"\1", body, count=1))
    else:
        print("no statistics:", r.stdout[-500:], r.stderr[-500:])


if __name__ == "__main__":
    main()
